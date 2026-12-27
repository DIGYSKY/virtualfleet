// Package vault encrypts the secrets that the state holds (ENF-04), with a key
// that is never in the state: a copy of the database gives none of them away.
package vault

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"errors"
	"strings"
)

// KeySize is the size of a key, in bytes.
const KeySize = 32

const prefix = "sealed:v1:"

// ErrKey means that a secret was sealed with another key, or damaged.
var ErrKey = errors.New("the secret cannot be read with this key")

// Vault seals and opens secrets.
type Vault struct{ aead cipher.AEAD }

// New returns a vault for a key.
func New(key []byte) (*Vault, error) {
	if len(key) != KeySize {
		return nil, errors.New("the key of the secrets must have 32 bytes")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	return &Vault{aead}, err
}

// Seal encrypts a secret. use says what it is for: a sealed secret that is moved
// elsewhere in the state no longer opens.
func (v *Vault) Seal(use string, secret []byte) string {
	return prefix + base64.StdEncoding.EncodeToString(v.aead.Seal(nil, nil, secret, []byte(use))) //nolint:gosec // the nonce is random: see New
}

// Open decrypts what Seal returned.
func (v *Vault) Open(use, sealed string) ([]byte, error) {
	text, ok := strings.CutPrefix(sealed, prefix)
	if !ok {
		return nil, ErrKey
	}
	data, err := base64.StdEncoding.DecodeString(text)
	if err != nil {
		return nil, ErrKey
	}
	out, err := v.aead.Open(nil, nil, data, []byte(use))
	if err != nil {
		return nil, ErrKey
	}
	return out, nil
}

// Sealed tells whether a text comes from Seal.
func Sealed(text string) bool { return strings.HasPrefix(text, prefix) }
