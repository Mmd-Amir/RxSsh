// Package vault is the credential vault. Secrets are sealed with Windows
// DPAPI (bound to the current Windows user account) before they touch the
// database, so passwords, passphrases and private keys are never stored as
// plain text.
package vault

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"io"

	"golang.org/x/crypto/scrypt"
)

// prefix marks the blob format so it can evolve later.
var prefix = []byte("RXD1")

// entropy is mixed into DPAPI so other applications running as the same
// user cannot trivially unprotect RX SSH secrets with a default call.
var entropy = []byte("RX-SSH/credential-vault/v1")

var ErrUnavailable = errors.New("secure storage is not available on this system")

// Seal protects plain. An empty input yields an empty (nil) blob.
func Seal(plain []byte) ([]byte, error) {
	if len(plain) == 0 {
		return nil, nil
	}
	out, err := protect(plain, entropy)
	if err != nil {
		return nil, err
	}
	return append(append([]byte{}, prefix...), out...), nil
}

// Open reverses Seal.
func Open(blob []byte) ([]byte, error) {
	if len(blob) == 0 {
		return nil, nil
	}
	if len(blob) < len(prefix) || string(blob[:len(prefix)]) != string(prefix) {
		return nil, errors.New("unknown secret format")
	}
	return unprotect(blob[len(prefix):], entropy)
}

// Wipe overwrites a secret buffer.
func Wipe(b []byte) {
	for i := range b {
		b[i] = 0
	}
}

// Passphrase-based encryption, used only for exports the user explicitly
// asks to include secrets in (DPAPI blobs are useless on other machines).

const (
	scryptN = 1 << 15
	scryptR = 8
	scryptP = 1
)

// EncryptWithPassphrase seals data with AES-256-GCM using a scrypt key.
func EncryptWithPassphrase(data []byte, passphrase string) ([]byte, error) {
	salt := make([]byte, 16)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return nil, err
	}
	key, err := scrypt.Key([]byte(passphrase), salt, scryptN, scryptR, scryptP, 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	out := append([]byte("RXE1"), salt...)
	out = append(out, nonce...)
	return gcm.Seal(out, nonce, data, []byte("RXE1")), nil
}

// DecryptWithPassphrase reverses EncryptWithPassphrase.
func DecryptWithPassphrase(blob []byte, passphrase string) ([]byte, error) {
	if len(blob) < 4+16+12 || string(blob[:4]) != "RXE1" {
		return nil, errors.New("invalid encrypted payload")
	}
	salt := blob[4:20]
	key, err := scrypt.Key([]byte(passphrase), salt, scryptN, scryptR, scryptP, 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	ns := gcm.NonceSize()
	if len(blob) < 20+ns {
		return nil, errors.New("invalid encrypted payload")
	}
	nonce := blob[20 : 20+ns]
	return gcm.Open(nil, nonce, blob[20+ns:], []byte("RXE1"))
}
