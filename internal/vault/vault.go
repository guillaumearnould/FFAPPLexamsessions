// Package vault encrypts data with a password, in a format that the page opens
// with the Web Crypto API (site/vault.js): a salt, a nonce, then the gzipped
// data sealed with AES-256-GCM under a PBKDF2 key.
package vault

import (
	"bytes"
	"compress/gzip"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

const (
	iterations = 600_000
	saltSize   = 16
	keySize    = 32

	// MinLength matters because anyone can download the encrypted file and try
	// passwords offline.
	MinLength = 12
)

var ErrPassword = errors.New("mot de passe incorrect ou données altérées")

// Password is normalized so that the same text typed on another device gives
// the same key.
type Password string

func NewPassword(text string) (Password, error) {
	p := norm.NFC.String(strings.TrimSpace(text))
	if utf8.RuneCountInString(p) < MinLength {
		return "", fmt.Errorf("%d caractères minimum", MinLength)
	}
	return Password(p), nil
}

func (p Password) cipher(salt []byte) (cipher.AEAD, error) {
	key, err := pbkdf2.Key(sha256.New, string(p), salt, iterations, keySize)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func (p Password) Seal(data []byte) ([]byte, error) {
	var packed bytes.Buffer
	w := gzip.NewWriter(&packed)
	if _, err := w.Write(data); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	out := make([]byte, saltSize)
	rand.Read(out)
	aead, err := p.cipher(out)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, aead.NonceSize())
	rand.Read(nonce)
	return aead.Seal(append(out, nonce...), nonce, packed.Bytes(), nil), nil
}

func (p Password) Open(sealed []byte) ([]byte, error) {
	if len(sealed) < saltSize {
		return nil, ErrPassword
	}
	salt, rest := sealed[:saltSize], sealed[saltSize:]
	aead, err := p.cipher(salt)
	if err != nil {
		return nil, err
	}
	if len(rest) < aead.NonceSize() {
		return nil, ErrPassword
	}
	packed, err := aead.Open(nil, rest[:aead.NonceSize()], rest[aead.NonceSize():], nil)
	if err != nil {
		return nil, ErrPassword
	}
	r, err := gzip.NewReader(bytes.NewReader(packed))
	if err != nil {
		return nil, err
	}
	return io.ReadAll(r)
}
