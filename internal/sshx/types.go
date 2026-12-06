// Package sshx is the SSH manager: dialing (direct or through jump hosts),
// authentication, host key verification, keepalives and remote exec.
package sshx

import (
	"context"
	"time"
)

// AuthSpec holds the credentials for one connection attempt. Secret slices
// are decrypted from the vault just before dialing and wiped afterwards.
type AuthSpec struct {
	Method     string // auto | password | key | agent | keyboard
	Password   []byte
	PrivateKey []byte
	Passphrase []byte
	KeyPath    string
}

// Target describes how to reach a server.
type Target struct {
	ServerID   int64
	Name       string
	Host       string
	Port       int
	User       string
	Auth       AuthSpec
	Jump       *Target
	KeepAlive  time.Duration
	KeepMax    int
}

// HostKeyRequest is sent to the user when a host key is unknown.
type HostKeyRequest struct {
	ServerID    int64  `json:"serverId"`
	Host        string `json:"host"`
	Port        int    `json:"port"`
	KeyType     string `json:"keyType"`
	Fingerprint string `json:"fingerprint"`
	MD5         string `json:"md5"`
	OtherKnown  bool   `json:"otherKnown"`
}

// SecretRequest asks the user for a password, passphrase or
// keyboard-interactive answers. Answers are never persisted unless the user
// ticks "save" for a password/passphrase.
type SecretRequest struct {
	ServerID    int64    `json:"serverId"`
	Kind        string   `json:"kind"` // password | passphrase | keyboard
	Host        string   `json:"host"`
	User        string   `json:"user"`
	Name        string   `json:"name"`
	Instruction string   `json:"instruction"`
	Questions   []string `json:"questions"`
	Echo        []bool   `json:"echo"`
}

type HostKeyDecision struct {
	Accept bool `json:"accept"`
	Save   bool `json:"save"`
}

type SecretAnswer struct {
	Answers []string `json:"answers"`
	Save    bool     `json:"save"`
}

// Prompter asks the user interactively (implemented by the app layer via
// frontend events).
type Prompter interface {
	HostKey(ctx context.Context, req HostKeyRequest) (HostKeyDecision, error)
	Secret(ctx context.Context, req SecretRequest) (SecretAnswer, error)
}

// KnownKey is a stored host key.
type KnownKey struct {
	Host        string
	Port        int
	KeyType     string
	Fingerprint string
	PublicKey   string // authorized_keys format
}

// HostKeyStore persists known hosts.
type HostKeyStore interface {
	Lookup(host string, port int) ([]KnownKey, error)
	Add(k KnownKey) error
	Touch(host string, port int, keyType string)
}

// SecretSaver persists a secret the user chose to save during a prompt.
type SecretSaver interface {
	SavePassword(serverID int64, password []byte) error
	SavePassphrase(serverID int64, passphrase []byte) error
}
