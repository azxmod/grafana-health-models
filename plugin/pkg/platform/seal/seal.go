package seal

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
)

// Prefix starts every sealed value; the rest is base64(nonce|ciphertext).
const Prefix = "enc:v1:"

// KeySize is the key's length in bytes (AES-256).
const KeySize = 32

var (
	// ErrNoKey: the value is sealed and there is no key to open it with.
	ErrNoKey = errors.New("the value is sealed and no state encryption key is set")
	// ErrCantOpen: the key doesn't open the value (another key, or the value was changed).
	ErrCantOpen = errors.New("the state encryption key doesn't open the value")
)

// Key is a state encryption key; nil: none.
type Key []byte

// ParseKey reads the setting's value: 32 random bytes, base64 (openssl rand -base64 32). "" gives no key and no error.
func ParseKey(s string) (Key, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, errors.New("the state encryption key isn't base64 (make one with: openssl rand -base64 32)")
	}
	if len(b) != KeySize {
		return nil, fmt.Errorf("the state encryption key is %d bytes, not %d (make one with: openssl rand -base64 32)", len(b), KeySize)
	}
	return Key(b), nil
}

// IsSealed says whether v is a sealed value.
func IsSealed(v string) bool { return strings.HasPrefix(v, Prefix) }

func (k Key) gcm() (cipher.AEAD, error) {
	blk, err := aes.NewCipher(k)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(blk)
}

// Seal encrypts plain with a fresh nonce. aad (associated data) is bound to the value: Open opens it only with the same
// aad, so a value can't be moved to another place that holds the same kind of secret.
func (k Key) Seal(plain, aad string) (string, error) {
	if len(k) != KeySize {
		return "", ErrNoKey
	}
	g, err := k.gcm()
	if err != nil {
		return "", err
	}
	nonce := make([]byte, g.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	return Prefix + base64.StdEncoding.EncodeToString(g.Seal(nonce, nonce, []byte(plain), []byte(aad))), nil
}

// Open returns the value in plain: a sealed one decrypted (with the aad it was sealed with), a plain one as it is
// (sealed false).
func (k Key) Open(v, aad string) (plain string, sealed bool, err error) {
	if !IsSealed(v) {
		return v, false, nil
	}
	if len(k) != KeySize {
		return "", true, ErrNoKey
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(v, Prefix))
	if err != nil {
		return "", true, ErrCantOpen
	}
	g, err := k.gcm()
	if err != nil {
		return "", true, err
	}
	if len(raw) < g.NonceSize() {
		return "", true, ErrCantOpen
	}
	out, err := g.Open(nil, raw[:g.NonceSize()], raw[g.NonceSize():], []byte(aad))
	if err != nil {
		return "", true, ErrCantOpen
	}
	return string(out), true, nil
}
