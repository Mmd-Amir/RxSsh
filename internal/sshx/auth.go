package sshx

import (
	"context"
	"errors"
	"os"
	"strings"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"

	"rxssh/internal/errs"
)

// buildAuth returns the ordered auth methods for t. The returned cleanup
// closes an agent connection if one was opened.
func (d *Dialer) buildAuth(ctx context.Context, t *Target) ([]ssh.AuthMethod, func(), error) {
	var methods []ssh.AuthMethod
	cleanup := func() {}
	method := t.Auth.Method
	if method == "" {
		method = "auto"
	}

	wantAgent := method == "agent" || method == "auto"
	wantKey := method == "key" || (method == "auto" && (len(t.Auth.PrivateKey) > 0 || t.Auth.KeyPath != ""))
	wantPassword := method == "password" || method == "auto"
	wantKeyboard := method == "keyboard" || method == "password" || method == "auto"

	if wantAgent {
		if conn, err := dialAgent(ctx); err == nil {
			ag := agent.NewClient(conn)
			cleanup = func() { conn.Close() }
			methods = append(methods, ssh.PublicKeysCallback(ag.Signers))
		} else if method == "agent" {
			return nil, cleanup, errs.Wrap(errs.CodeAuth, errors.New("SSH agent is not available: "+err.Error()))
		}
	}

	if wantKey {
		signer, err := d.loadSigner(ctx, t)
		if err != nil {
			if method == "key" {
				cleanup()
				return nil, func() {}, err
			}
		} else {
			methods = append(methods, ssh.PublicKeys(signer))
		}
	}

	if wantPassword {
		methods = append(methods, ssh.PasswordCallback(func() (string, error) {
			if len(t.Auth.Password) > 0 {
				return string(t.Auth.Password), nil
			}
			ans, err := d.askSecret(ctx, SecretRequest{ServerID: t.ServerID, Kind: "password", Host: t.Host, User: t.User})
			if err != nil {
				return "", err
			}
			if len(ans.Answers) == 0 {
				return "", errors.New("no password provided")
			}
			pw := ans.Answers[0]
			if ans.Save && d.saver != nil {
				_ = d.saver.SavePassword(t.ServerID, []byte(pw))
			}
			t.Auth.Password = []byte(pw)
			return pw, nil
		}))
	}

	if wantKeyboard {
		methods = append(methods, ssh.KeyboardInteractive(func(name, instruction string, questions []string, echos []bool) ([]string, error) {
			if len(questions) == 0 {
				return []string{}, nil
			}
			// A single hidden prompt is almost always the account password.
			if len(questions) == 1 && !echos[0] && len(t.Auth.Password) > 0 && looksLikePassword(questions[0]) {
				return []string{string(t.Auth.Password)}, nil
			}
			ans, err := d.askSecret(ctx, SecretRequest{
				ServerID: t.ServerID, Kind: "keyboard", Host: t.Host, User: t.User,
				Name: name, Instruction: instruction, Questions: questions, Echo: echos,
			})
			if err != nil {
				return nil, err
			}
			if len(ans.Answers) != len(questions) {
				return nil, errors.New("incomplete answers")
			}
			return ans.Answers, nil
		}))
	}

	if len(methods) == 0 {
		cleanup()
		return nil, func() {}, errs.New(errs.CodeAuth, "no usable authentication method")
	}
	return methods, cleanup, nil
}

func looksLikePassword(q string) bool {
	q = strings.ToLower(q)
	return strings.Contains(q, "password") || strings.Contains(q, "passwort") || strings.Contains(q, "contraseña")
}

func (d *Dialer) askSecret(ctx context.Context, req SecretRequest) (SecretAnswer, error) {
	if d.prompter == nil {
		return SecretAnswer{}, errs.New(errs.CodeSecretMissing, "credential required")
	}
	return d.prompter.Secret(ctx, req)
}

// loadSigner parses the private key (stored in the vault or read from a
// file), asking for a passphrase when needed.
func (d *Dialer) loadSigner(ctx context.Context, t *Target) (ssh.Signer, error) {
	pem := t.Auth.PrivateKey
	if len(pem) == 0 && t.Auth.KeyPath != "" {
		b, err := os.ReadFile(t.Auth.KeyPath)
		if err != nil {
			return nil, errs.Wrap(errs.CodeNotFound, err)
		}
		pem = b
	}
	if len(pem) == 0 {
		return nil, errs.New(errs.CodeAuth, "no private key configured")
	}
	if len(t.Auth.Passphrase) > 0 {
		s, err := ssh.ParsePrivateKeyWithPassphrase(pem, t.Auth.Passphrase)
		if err == nil {
			return s, nil
		}
		if !strings.Contains(strings.ToLower(err.Error()), "decryption") && !strings.Contains(strings.ToLower(err.Error()), "passphrase") {
			return nil, errs.Wrap(errs.CodeAuth, err)
		}
	}
	s, err := ssh.ParsePrivateKey(pem)
	if err == nil {
		return s, nil
	}
	var missing *ssh.PassphraseMissingError
	if !errors.As(err, &missing) && len(t.Auth.Passphrase) == 0 {
		return nil, errs.Wrap(errs.CodeAuth, err)
	}
	for attempt := 0; attempt < 3; attempt++ {
		ans, perr := d.askSecret(ctx, SecretRequest{ServerID: t.ServerID, Kind: "passphrase", Host: t.Host, User: t.User})
		if perr != nil {
			return nil, perr
		}
		if len(ans.Answers) == 0 {
			return nil, errs.New(errs.CodeAuth, "passphrase required")
		}
		pass := []byte(ans.Answers[0])
		s, err = ssh.ParsePrivateKeyWithPassphrase(pem, pass)
		if err == nil {
			if ans.Save && d.saver != nil {
				_ = d.saver.SavePassphrase(t.ServerID, pass)
			}
			t.Auth.Passphrase = pass
			return s, nil
		}
	}
	return nil, errs.Wrap(errs.CodeAuth, err)
}

// PublicKeyFromPrivate returns the authorized_keys line for a key file or
// PEM, used by the UI to help users install their key.
func PublicKeyFromPrivate(pem, passphrase []byte) (string, error) {
	var s ssh.Signer
	var err error
	if len(passphrase) > 0 {
		s, err = ssh.ParsePrivateKeyWithPassphrase(pem, passphrase)
	} else {
		s, err = ssh.ParsePrivateKey(pem)
	}
	if err != nil {
		return "", err
	}
	return AuthorizedLine(s.PublicKey()), nil
}
