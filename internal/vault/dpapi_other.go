//go:build !windows

package vault

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"io"
	"sync"
)

// Outside Windows there is no DPAPI. The host app supplies a 256-bit key that
// it keeps in the platform keystore (on Android: generated once and stored
// wrapped by the Android Keystore), and secrets are sealed with AES-256-GCM
// under that key. Without a key the vault refuses to store secrets instead of
// silently writing them in plain text.

var (
	keyMu sync.RWMutex
	key   []byte
)

// SetKey installs the 32-byte key used to seal secrets on this platform.
func SetKey(k []byte) error {
	if len(k) != 32 {
		return errors.New("vault key must be 32 bytes")
	}
	keyMu.Lock()
	key = append([]byte(nil), k...)
	keyMu.Unlock()
	return nil
}

func gcm() (cipher.AEAD, error) {
	keyMu.RLock()
	k := key
	keyMu.RUnlock()
	if len(k) != 32 {
		return nil, ErrUnavailable
	}
	block, err := aes.NewCipher(k)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func protect(plain, ent []byte) ([]byte, error) {
	g, err := gcm()
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, g.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	return g.Seal(nonce, nonce, plain, ent), nil
}

func unprotect(sealed, ent []byte) ([]byte, error) {
	g, err := gcm()
	if err != nil {
		return nil, err
	}
	ns := g.NonceSize()
	if len(sealed) < ns {
		return nil, errors.New("sealed secret is too short")
	}
	return g.Open(nil, sealed[:ns], sealed[ns:], ent)
}
