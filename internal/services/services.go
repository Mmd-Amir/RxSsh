// Package services is the service manager for systemd hosts: list units,
// start/stop/restart/reload (after user confirmation in the UI), read logs
// and follow journalctl live. When the account lacks permission the caller
// may supply a sudo password for that one action; it is passed on stdin and
// never stored or logged.
package services

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"strings"
	"sync"
	"time"

	"rxssh/internal/conn"
	"rxssh/internal/errs"
	"rxssh/internal/events"
	"rxssh/internal/shellq"
	"rxssh/internal/sshx"
)

type Unit struct {
	Name        string `json:"name"`
	Load        string `json:"load"`
	Active      string `json:"active"`
	Sub         string `json:"sub"`
	Description string `json:"description"`
	Enabled     string `json:"enabled"`
}

type Manager struct {
	conns *conn.Manager
	bus   *events.Bus

	mu      sync.Mutex
	streams map[string]context.CancelFunc
}

func New(c *conn.Manager, bus *events.Bus) *Manager {
	return &Manager{conns: c, bus: bus, streams: map[string]context.CancelFunc{}}
}

func (m *Manager) exec(ctx context.Context, server int64, cmd string, stdin string) (*sshx.ExecResult, error) {
	lease, err := m.conns.Acquire(ctx, server, conn.LaneMonitor)
	if err != nil {
		return nil, err
	}
	defer lease.Release()
	var in *strings.Reader
	if stdin != "" {
		in = strings.NewReader(stdin)
	}
	if in == nil {
		return sshx.Exec(ctx, lease.Client.Client, cmd, nil)
	}
	return sshx.Exec(ctx, lease.Client.Client, cmd, in)
}

// Available reports whether systemd is present.
func (m *Manager) Available(ctx context.Context, server int64) (bool, error) {
	res, err := m.exec(ctx, server, "command -v systemctl >/dev/null 2>&1 && [ -d /run/systemd/system ] && echo yes", "")
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(string(res.Stdout)) == "yes", nil
}

// List returns all service units with their state.
func (m *Manager) List(ctx context.Context, server int64) ([]Unit, error) {
	cctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	res, err := m.exec(cctx, server, "systemctl list-units --type=service --all --no-legend --no-pager --plain 2>/dev/null; echo '--RX--'; systemctl list-unit-files --type=service --no-legend --no-pager 2>/dev/null", "")
	if err != nil {
		return nil, err
	}
	parts := strings.SplitN(string(res.Stdout), "--RX--\n", 2)
	units := []Unit{}
	idx := map[string]int{}
	for _, line := range strings.Split(parts[0], "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "●"))
		f := strings.Fields(line)
		if len(f) < 4 || !strings.HasSuffix(f[0], ".service") {
			continue
		}
		u := Unit{Name: f[0], Load: f[1], Active: f[2], Sub: f[3]}
		if len(f) > 4 {
			u.Description = strings.Join(f[4:], " ")
		}
		idx[u.Name] = len(units)
		units = append(units, u)
	}
	if len(parts) == 2 {
		for _, line := range strings.Split(parts[1], "\n") {
			f := strings.Fields(line)
			if len(f) < 2 || !strings.HasSuffix(f[0], ".service") {
				continue
			}
			if i, ok := idx[f[0]]; ok {
				units[i].Enabled = f[1]
			} else if !strings.Contains(f[0], "@.") {
				units = append(units, Unit{Name: f[0], Load: "loaded", Active: "inactive", Sub: "dead", Enabled: f[1]})
			}
		}
	}
	return units, nil
}

var allowedActions = map[string]bool{"start": true, "stop": true, "restart": true, "reload": true, "enable": true, "disable": true}

// Action runs systemctl <action> <unit>. sudoPassword is optional.
func (m *Manager) Action(ctx context.Context, server int64, unit, action, sudoPassword string) (string, error) {
	if !shellq.ValidUnit(unit) {
		return "", errs.New(errs.CodeInvalid, "invalid unit name")
	}
	if !allowedActions[action] {
		return "", errs.New(errs.CodeInvalid, "invalid action")
	}
	cctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	base := "systemctl " + action + " -- " + shellq.Quote(unit)
	cmd := base
	stdin := ""
	if sudoPassword != "" {
		cmd = "sudo -S -p '' " + base
		stdin = sudoPassword + "\n"
	} else {
		// Try non-interactive sudo first when not root; harmless if root.
		cmd = "if [ \"$(id -u)\" = 0 ]; then " + base + "; else sudo -n " + base + " 2>/dev/null || " + base + "; fi"
	}
	res, err := m.exec(cctx, server, cmd, stdin)
	if err != nil {
		return "", err
	}
	out := strings.TrimSpace(string(res.Stdout) + "\n" + string(res.Stderr))
	if res.ExitCode != 0 {
		low := strings.ToLower(out)
		switch {
		case strings.Contains(low, "interactive authentication required"), strings.Contains(low, "access denied"),
			strings.Contains(low, "a password is required"), strings.Contains(low, "permission denied"), strings.Contains(low, "not in the sudoers"):
			if sudoPassword != "" && strings.Contains(low, "incorrect password") {
				return out, errs.New(errs.CodeAuth, out)
			}
			return out, errs.New(errs.CodeSudoRequired, out)
		case strings.Contains(low, "incorrect password"), strings.Contains(low, "sorry, try again"):
			return out, errs.New(errs.CodeAuth, out)
		}
		return out, errs.New(errs.CodeCommandFailed, out)
	}
	return out, nil
}

// Status returns `systemctl status` text.
func (m *Manager) Status(ctx context.Context, server int64, unit string) (string, error) {
	if !shellq.ValidUnit(unit) {
		return "", errs.New(errs.CodeInvalid, "invalid unit name")
	}
	res, err := m.exec(ctx, server, "systemctl status --no-pager -l -- "+shellq.Quote(unit)+" 2>&1", "")
	if err != nil {
		return "", err
	}
	return string(res.Stdout), nil
}

// Logs returns the last n journal lines for a unit ("" = whole journal).
func (m *Manager) Logs(ctx context.Context, server int64, unit string, lines int) (string, error) {
	if lines <= 0 || lines > 5000 {
		lines = 300
	}
	cmd := "journalctl --no-pager -o short-iso -n " + itoa(lines)
	if unit != "" {
		if !shellq.ValidUnit(unit) {
			return "", errs.New(errs.CodeInvalid, "invalid unit name")
		}
		cmd += " -u " + shellq.Quote(unit)
	}
	res, err := m.exec(ctx, server, cmd+" 2>&1", "")
	if err != nil {
		return "", err
	}
	return string(res.Stdout), nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

// Follow streams journal lines on "journal:<streamId>" until StopFollow.
func (m *Manager) Follow(server int64, unit string) (string, error) {
	cmd := "journalctl --no-pager -o short-iso -f -n 50"
	if unit != "" {
		if !shellq.ValidUnit(unit) {
			return "", errs.New(errs.CodeInvalid, "invalid unit name")
		}
		cmd += " -u " + shellq.Quote(unit)
	}
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	id := hex.EncodeToString(b)
	ctx, cancel := context.WithCancel(context.Background())
	m.mu.Lock()
	m.streams[id] = cancel
	m.mu.Unlock()
	go func() {
		defer func() {
			m.mu.Lock()
			delete(m.streams, id)
			m.mu.Unlock()
			cancel()
		}()
		lease, err := m.conns.Acquire(ctx, server, conn.LaneMonitor)
		if err != nil {
			m.bus.Emit("journal:"+id, map[string]any{"done": true, "error": errs.Wire(err).Error()})
			return
		}
		defer lease.Release()
		var mu sync.Mutex
		var batch []string
		flushStop := make(chan struct{})
		go func() {
			tk := time.NewTicker(200 * time.Millisecond)
			defer tk.Stop()
			for {
				select {
				case <-flushStop:
					return
				case <-tk.C:
					mu.Lock()
					if len(batch) > 0 {
						m.bus.Emit("journal:"+id, map[string]any{"lines": batch})
						batch = nil
					}
					mu.Unlock()
				}
			}
		}()
		_, err = sshx.ExecStream(ctx, lease.Client.Client, cmd+" 2>&1", nil, func(_ string, line string) {
			mu.Lock()
			if len(batch) < 2000 {
				batch = append(batch, line)
			}
			mu.Unlock()
		})
		close(flushStop)
		mu.Lock()
		if len(batch) > 0 {
			m.bus.Emit("journal:"+id, map[string]any{"lines": batch})
		}
		mu.Unlock()
		payload := map[string]any{"done": true}
		if err != nil && errs.CodeOf(err) != errs.CodeCancelled {
			payload["error"] = errs.Wire(err).Error()
		}
		m.bus.Emit("journal:"+id, payload)
	}()
	return id, nil
}

func (m *Manager) StopFollow(id string) {
	m.mu.Lock()
	c, ok := m.streams[id]
	m.mu.Unlock()
	if ok {
		c()
	}
}

func (m *Manager) StopAll() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, c := range m.streams {
		c()
	}
}
