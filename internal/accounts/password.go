package accounts

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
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
	}
	return nil
}
