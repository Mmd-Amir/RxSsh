package sshx

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/crypto/ssh"

	"rxssh/internal/errs"
)

// hostKeyGate serializes prompts per host so several lanes dialing at once
// ask the user only one time, and remembers "accept once" decisions for the
// lifetime of the process.
type hostKeyGate struct {
	mu       sync.Mutex
	locks    map[string]*sync.Mutex
	accepted map[string][]byte // host:port|type -> key (session-only)
}

func newHostKeyGate() *hostKeyGate {
	return &hostKeyGate{locks: map[string]*sync.Mutex{}, accepted: map[string][]byte{}}
}

func (g *hostKeyGate) lock(key string) *sync.Mutex {
	g.mu.Lock()
	defer g.mu.Unlock()
	l, ok := g.locks[key]
	if !ok {
		l = &sync.Mutex{}
		g.locks[key] = l
	}
	return l
}

func (g *hostKeyGate) sessionAccepted(k string, key []byte) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	v, ok := g.accepted[k]
	return ok && bytes.Equal(v, key)
}

func (g *hostKeyGate) acceptSession(k string, key []byte) {
	g.mu.Lock()
	g.accepted[k] = append([]byte{}, key...)
	g.mu.Unlock()
}

// Forget drops session-only acceptances for host:port (after the user
// deletes a known host).
func (g *hostKeyGate) Forget(host string, port int) {
	prefix := hostPortKey(host, port) + "|"
	g.mu.Lock()
	for k := range g.accepted {
		if strings.HasPrefix(k, prefix) {
			delete(g.accepted, k)
		}
	}
	g.mu.Unlock()
}

func hostPortKey(host string, port int) string {
	return strings.ToLower(host) + ":" + strconv.Itoa(port)
}

// Fingerprint returns the SHA256 fingerprint of a key.
func Fingerprint(k ssh.PublicKey) string { return ssh.FingerprintSHA256(k) }

// AuthorizedLine renders a public key in authorized_keys format.
func AuthorizedLine(k ssh.PublicKey) string {
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(k)))
}

// ParseAuthorizedLine decodes a stored key.
func ParseAuthorizedLine(s string) (ssh.PublicKey, error) {
	fields := strings.Fields(s)
	if len(fields) < 2 {
		return nil, fmt.Errorf("invalid key")
	}
	raw, err := base64.StdEncoding.DecodeString(fields[1])
	if err != nil {
		return nil, err
	}
	return ssh.ParsePublicKey(raw)
}

// hostKeyAlgorithmsFor prefers algorithms for key types we already trust,
// so the server presents a key we can verify instead of a new type.
func hostKeyAlgorithmsFor(known []KnownKey) []string {
	var algs []string
	seen := map[string]bool{}
	add := func(a ...string) {
		for _, x := range a {
			if !seen[x] {
				seen[x] = true
				algs = append(algs, x)
			}
		}
	}
	for _, k := range known {
		switch k.KeyType {
		case ssh.KeyAlgoRSA:
			add(ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256, ssh.KeyAlgoRSA)
		default:
			add(k.KeyType)
		}
	}
	return algs
}

// callback builds the ssh.HostKeyCallback for target t.
func (d *Dialer) hostKeyCallback(ctx context.Context, t *Target) ssh.HostKeyCallback {
	return func(hostname string, remote net.Addr, key ssh.PublicKey) error {
		hp := hostPortKey(t.Host, t.Port)
		lk := d.gate.lock(hp)
		lk.Lock()
		defer lk.Unlock()

		known, err := d.hosts.Lookup(t.Host, t.Port)
		if err != nil {
			return errs.Wrap(errs.CodeInternal, err)
		}
		keyType := key.Type()
		marshaled := key.Marshal()
		for _, k := range known {
			if k.KeyType != keyType {
				continue
			}
			stored, perr := ParseAuthorizedLine(k.PublicKey)
			if perr == nil && bytes.Equal(stored.Marshal(), marshaled) {
				d.hosts.Touch(t.Host, t.Port, keyType)
				return nil
			}
			e := errs.New(errs.CodeHostKeyMismatch, fmt.Sprintf("host key for %s changed: expected %s, got %s", hp, k.Fingerprint, Fingerprint(key)))
			return e.WithParam("expected", k.Fingerprint).WithParam("actual", Fingerprint(key)).WithParam("host", hp).WithParam("keyType", keyType)
		}
		sessKey := hp + "|" + keyType
		if d.gate.sessionAccepted(sessKey, marshaled) {
			return nil
		}
		if d.prompter == nil {
			return errs.New(errs.CodeHostKeyRejected, "no prompt available for unknown host key")
		}
		dec, err := d.prompter.HostKey(ctx, HostKeyRequest{
			ServerID:    t.ServerID,
			Host:        t.Host,
			Port:        t.Port,
			KeyType:     keyType,
			Fingerprint: Fingerprint(key),
			MD5:         ssh.FingerprintLegacyMD5(key),
			OtherKnown:  len(known) > 0,
		})
		if err != nil {
			return errs.Wrap(errs.CodeHostKeyRejected, err)
		}
		if !dec.Accept {
			return errs.New(errs.CodeHostKeyRejected, "host key rejected by user")
		}
		if dec.Save {
			if err := d.hosts.Add(KnownKey{Host: t.Host, Port: t.Port, KeyType: keyType, Fingerprint: Fingerprint(key), PublicKey: AuthorizedLine(key)}); err != nil {
				return errs.Wrap(errs.CodeInternal, err)
			}
		} else {
			d.gate.acceptSession(sessKey, marshaled)
		}
		return nil
	}
}
