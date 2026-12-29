package accounts

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// MinPassword is the fewest characters of a password.
const MinPassword = 12

const (
	maxPassword = 1024 // bytes
	fewestKinds = 5    // of different characters

	// The second choice of RFC 9106: 64 MiB, three passes.
	hashMemory  = 64 << 10 // KiB
	hashPasses  = 3
	hashThreads = 4
	saltSize    = 16
	hashSize    = 32

	// hashesAtOnce bounds the memory that logins can take.
	hashesAtOnce = 2
)

// hasher hashes passwords, a few at a time.
type hasher struct {
	slots chan struct{}
	decoy string // stands for the password of an account that does not exist
}

func newHasher() *hasher {
	h := &hasher{slots: make(chan struct{}, hashesAtOnce)}
	h.decoy = encode(newSalt(), make([]byte, hashSize)) // nobody finds a password with this hash
	return h
}

func newSalt() []byte {
	salt := make([]byte, saltSize)
	_, _ = rand.Read(salt) // never fails
	return salt
}

// hash returns the password as Argon2id, in the usual text form.
func (h *hasher) hash(ctx context.Context, password string) (string, error) {
	salt := newSalt()
	key, err := h.key(ctx, password, salt)
	if err != nil {
		return "", err
	}
	return encode(salt, key), nil
}

func encode(salt, key []byte) string {
	b64 := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, hashMemory, hashPasses, hashThreads,
		b64.EncodeToString(salt), b64.EncodeToString(key))
}

func (h *hasher) key(ctx context.Context, password string, salt []byte) ([]byte, error) {
	select {
	case h.slots <- struct{}{}:
		defer func() { <-h.slots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return argon2.IDKey([]byte(password), salt, hashPasses, hashMemory, hashThreads, hashSize), nil
}

// matches compares a password with a hash. An empty hash matches nothing, and
// takes as long to say so.
func (h *hasher) matches(ctx context.Context, hash, password string) (bool, error) {
	known := hash != ""
	if !known {
		hash = h.decoy
	}
	parts := strings.Split(hash, "$")
	if len(parts) != 6 || strings.Join(parts[:4], "$") != strings.Join(strings.Split(h.decoy, "$")[:4], "$") {
		return false, errors.New("a password was hashed in an unknown way")
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false, err
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false, err
	}
	got := []byte(nil)
	if len(password) <= maxPassword {
		if got, err = h.key(ctx, password, salt); err != nil {
			return false, err
		}
	}
	return subtle.ConstantTimeCompare(got, want) == 1 && known, nil
}

// checkPassword refuses the passwords that are too easy to find.
func checkPassword(password, name string) error {
	weak := func(format string, args ...any) error {
		return instance.Errorf(instance.CodeWeakPassword, format, args...)
	}
	kinds := map[rune]bool{}
	for _, r := range password {
		kinds[r] = true
	}
	switch n := utf8.RuneCountInString(password); {
	case !utf8.ValidString(password) || len(password) > maxPassword:
		return weak("the password must be text of %d bytes at most", maxPassword)
	case n < MinPassword:
		return weak("the password must have at least %d characters, it has %d", MinPassword, n)
	case len(kinds) < fewestKinds:
		return weak("the password repeats the same few characters")
	case strings.ReplaceAll(strings.ToLower(password), name, "") == "":
		return weak("the password is the name of the account")
	case common(password, name):
		return weak("the password is made of what everyone tries first: common words, or keys that follow each other")
	}
	return nil
}

const (
	ownWeight = 8 // of what a password must have besides what is common in it: 2 for a letter, 1 for a digit
	shortWalk = 4 // keys that follow each other
	shortName = 4 // a shorter one is in many good passwords
)

// commonWords are in most of the passwords that leak, in French and in English.
var commonWords = []string{
	"motdepasse", "password", "passw", "passe", "secret", "azerty", "qwerty", "qwertz", "admin", "administrateur", "administrator", "root", "user",
	"utilisateur", "login", "welcome", "bienvenue", "bonjour", "hello", "letmein", "changeme", "changezmoi", "iloveyou", "jetaime", "monkey", "dragon",
	"sunshine", "princess", "football", "baseball", "superman", "batman", "master", "shadow", "soleil", "doudou", "chocolat", "loulou", "marseille",
	"summer", "winter", "spring", "autumn", "printemps", "automne", "hiver", "server", "serveur", "docker", "homelab", "proxmox", "raspberry", "debian", "ubuntu", "linux", "virtualfleet", "virtual", "fleet", "test", "demo",
}

// walks are the keys that follow each other, on the keyboards and in the alphabet.
var walks = func() []string {
	out := []string{
		"abcdefghijklmnopqrstuvwxyz", "01234567890", "azertyuiop", "qsdfghjklm", "wxcvbn", "qwertyuiop", "asdfghjkl", "zxcvbnm", "qwertzuiop", "yxcvbnm",
		"1qaz2wsx3edc4rfv5tgb6yhn7ujm", "1aqw2zsx3edc4rfv5tgb6yhn7ujp",
		"1q2w3e4r5t6y7u8i9o0p", "1a2z3e4r5t6y7u8i9o0p", "q1w2e3r4t5y6u7i8o9p0", "a1z2e3r4t5y6u7i8o9p0", "qazwsxedcrfvtgbyhnujm", "aqwzsxedcrfvtgbyhnuj", "147258369",
	}
	for _, walk := range out {
		back := []rune(walk)
		slices.Reverse(back)
		out = append(out, string(back))
	}
	return out
}()

var disguises = strings.NewReplacer("0", "o", "1", "i", "3", "e", "4", "a", "5", "s", "7", "t", "@", "a", "$", "s", "!", "i")

// common says whether a password holds little more than common words, walks on the
// keyboard and the name of its account: "Password2026!" or "4zerty123456".
func common(password, name string) bool {
	lower := strings.ToLower(password)
	joined := strings.Map(func(r rune) rune { // "mot-de-passe"
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}
		return -1
	}, lower)
	var once []rune // "112233445566"
	for _, r := range joined {
		if len(once) == 0 || once[len(once)-1] != r {
			once = append(once, r)
		}
	}
	return mostlyCommon(lower, name) || mostlyCommon(joined, name) || mostlyCommon(string(once), name)
}

func mostlyCommon(lower, name string) bool {
	kept := []byte(lower)
	hide := func(from, length int) {
		for i := from; i < from+length; i++ {
			kept[i] = ' '
		}
	}
	for from := range lower {
		for to := len(lower); to-from >= shortWalk; to-- {
			if slices.ContainsFunc(walks, func(walk string) bool { return strings.Contains(walk, lower[from:to]) }) {
				hide(from, to-from)
				break
			}
		}
	}
	plain := disguises.Replace(lower) // as many bytes
	for _, text := range []string{lower, plain} {
		for _, word := range append([]string{strings.ToLower(name)}, commonWords...) {
			for from := 0; len(word) >= shortName; {
				at := strings.Index(text[from:], word)
				if at < 0 {
					break
				}
				hide(from+at, len(word))
				from += at + len(word)
			}
		}
	}
	if string(kept) == lower {
		return false
	}
	own := 0
	for _, r := range string(kept) {
		switch {
		case unicode.IsLetter(r):
			own += 2
		case unicode.IsDigit(r):
			own++
		}
	}
	return own < ownWeight
}
