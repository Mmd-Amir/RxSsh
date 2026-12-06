package core

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"sync"
	"time"

	"rxssh/internal/errs"
	"rxssh/internal/events"
	"rxssh/internal/sshx"
)

// Prompts implements sshx.Prompter by asking the frontend through events
// and waiting for ResolvePrompt. Answers live only in memory for the
// duration of one handshake.
type Prompts struct {
	bus     *events.Bus
	mu      sync.Mutex
	pending map[string]chan string
}

func NewPrompts(bus *events.Bus) *Prompts {
	return &Prompts{bus: bus, pending: map[string]chan string{}}
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (p *Prompts) ask(ctx context.Context, event string, payload map[string]any) (string, error) {
	id := newID()
	ch := make(chan string, 1)
	p.mu.Lock()
	p.pending[id] = ch
	p.mu.Unlock()
	defer func() {
		p.mu.Lock()
		delete(p.pending, id)
		p.mu.Unlock()
	}()
	payload["id"] = id
	p.bus.Emit(event, payload)
	t := time.NewTimer(5 * time.Minute)
	defer t.Stop()
	select {
	case ans := <-ch:
		if ans == "" {
			return "", errs.New(errs.CodeCancelled, "prompt cancelled")
		}
		return ans, nil
	case <-ctx.Done():
		p.bus.Emit("prompt:closed", map[string]any{"id": id})
		return "", errs.Wrap(errs.CodeCancelled, ctx.Err())
	case <-t.C:
		p.bus.Emit("prompt:closed", map[string]any{"id": id})
		return "", errs.New(errs.CodeTimeout, "no answer from user")
	}
}

// Resolve delivers the frontend's answer (JSON) for prompt id. An empty
// payload cancels the prompt.
func (p *Prompts) Resolve(id, payload string) {
	p.mu.Lock()
	ch, ok := p.pending[id]
	p.mu.Unlock()
	if ok {
		select {
		case ch <- payload:
		default:
		}
	}
}

func (p *Prompts) HostKey(ctx context.Context, req sshx.HostKeyRequest) (sshx.HostKeyDecision, error) {
	b, _ := json.Marshal(req)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	ans, err := p.ask(ctx, "prompt:hostkey", m)
	if err != nil {
		return sshx.HostKeyDecision{}, err
	}
	var d sshx.HostKeyDecision
	if err := json.Unmarshal([]byte(ans), &d); err != nil {
		return sshx.HostKeyDecision{}, errs.Wrap(errs.CodeInvalid, err)
	}
	return d, nil
}

func (p *Prompts) Secret(ctx context.Context, req sshx.SecretRequest) (sshx.SecretAnswer, error) {
	b, _ := json.Marshal(req)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	ans, err := p.ask(ctx, "prompt:secret", m)
	if err != nil {
		return sshx.SecretAnswer{}, err
	}
	var a sshx.SecretAnswer
	if err := json.Unmarshal([]byte(ans), &a); err != nil {
		return sshx.SecretAnswer{}, errs.Wrap(errs.CodeInvalid, err)
	}
	return a, nil
}
