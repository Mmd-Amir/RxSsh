//go:build !windows

package cloudsync

import (
	"testing"

	"rxssh/internal/vault"
)

func initTestVault(t *testing.T) {
	t.Helper()
	if err := vault.SetKey(make([]byte, 32)); err != nil {
		t.Fatal(err)
	}
}
