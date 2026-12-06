package app

import (
	"context"
	"sync"
	"time"

	"rxssh/internal/conn"
	"rxssh/internal/core"
	"rxssh/internal/servers"
	"rxssh/internal/sshx"
)

type Servers struct{ c *core.Core }

func NewServers(c *core.Core) *Servers { return &Servers{c: c} }

func (s *Servers) List() ([]servers.Server, error) {
	out, err := s.c.Servers.List(s.c.Ctx())
	return out, wire(err)
}

func (s *Servers) Get(id int64) (servers.Server, error) {
	out, err := s.c.Servers.Get(s.c.Ctx(), id)
	return out, wire(err)
}

func (s *Servers) Save(in servers.ServerInput) (servers.Server, error) {
	out, err := s.c.Servers.Save(s.c.Ctx(), in)
	return out, wire(err)
}

func (s *Servers) Delete(id int64) error {
	s.c.DisconnectServer(id)
	return wire(s.c.Servers.Delete(s.c.Ctx(), id))
}

func (s *Servers) Duplicate(id int64, suffix string) (servers.Server, error) {
	out, err := s.c.Servers.Duplicate(s.c.Ctx(), id, suffix)
	return out, wire(err)
}

func (s *Servers) SetFavorite(id int64, fav bool) error {
	return wire(s.c.Servers.SetFavorite(s.c.Ctx(), id, fav))
}

func (s *Servers) Move(id, groupID int64, sort int) error {
	return wire(s.c.Servers.Move(s.c.Ctx(), id, groupID, sort))
}

func (s *Servers) Groups() ([]servers.Group, error) {
	out, err := s.c.Servers.Groups(s.c.Ctx())
	return out, wire(err)
}

func (s *Servers) SaveGroup(g servers.Group) (servers.Group, error) {
	out, err := s.c.Servers.SaveGroup(s.c.Ctx(), g)
	return out, wire(err)
}

func (s *Servers) DeleteGroup(id int64) error {
	return wire(s.c.Servers.DeleteGroup(s.c.Ctx(), id))
}

// Connect establishes (or reuses) the terminal-lane connection and reports
// its handshake latency. Used by "quick connect" and to test a profile.
func (s *Servers) Connect(id int64) (map[string]any, error) {
	ctx, cancel := context.WithTimeout(s.c.Ctx(), 10*time.Minute)
	defer cancel()
	lease, err := s.c.Conns.Acquire(ctx, id, conn.LaneBrowse)
	if err != nil {
		return nil, wire(err)
	}
	defer lease.Release()
	rtt, _ := lease.Client.Ping(ctx, 15*time.Second)
	return map[string]any{"latencyMs": lease.Client.Latency.Milliseconds(), "rttMs": rtt.Milliseconds()}, nil
}

func (s *Servers) Disconnect(id int64) { s.c.DisconnectServer(id) }

func (s *Servers) IsConnected(id int64) bool { return s.c.Conns.Connected(id) }

func (s *Servers) Lanes() []conn.LaneInfo { return s.c.Conns.Lanes() }

// Probe result for the online/offline indicator.
type Probe struct {
	ID     int64  `json:"id"`
	Online bool   `json:"online"`
	Ms     int64  `json:"ms"`
	Error  string `json:"error,omitempty"`
}

// Check measures TCP reachability for several servers concurrently
// (bounded), without authenticating.
func (s *Servers) Check(ids []int64) ([]Probe, error) {
	list, err := s.c.Servers.List(s.c.Ctx())
	if err != nil {
		return nil, wire(err)
	}
	byID := map[int64]servers.Server{}
	for _, sv := range list {
		byID[sv.ID] = sv
	}
	out := make([]Probe, len(ids))
	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup
	timeout := s.c.Conns.Effective().ConnectTimeout
	if timeout > 10*time.Second {
		timeout = 10 * time.Second
	}
	for i, id := range ids {
		sv, ok := byID[id]
		if !ok {
			out[i] = Probe{ID: id}
			continue
		}
		wg.Add(1)
		go func(i int, sv servers.Server) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			if sv.JumpServerID != 0 {
				// Reachable only through the jump host; report via that host.
				if j, ok := byID[sv.JumpServerID]; ok {
					sv = j
				}
			}
			d, err := sshx.ProbeTCP(s.c.Ctx(), sv.Host, sv.Port, timeout)
			p := Probe{ID: id, Online: err == nil, Ms: d.Milliseconds()}
			if err != nil {
				p.Error = wire(err).Error()
			}
			out[i] = p
		}(i, sv)
	}
	wg.Wait()
	return out, nil
}

func (s *Servers) History(limit int) ([]servers.HistoryEntry, error) {
	out, err := s.c.Servers.History(s.c.Ctx(), limit)
	return out, wire(err)
}

func (s *Servers) ClearHistory() error { return wire(s.c.Servers.ClearHistory(s.c.Ctx())) }

func (s *Servers) Export(path string, ids []int64, includeSecrets bool, passphrase string) (int, error) {
	n, err := s.c.Servers.Export(s.c.Ctx(), path, ids, includeSecrets, passphrase)
	return n, wire(err)
}

func (s *Servers) Import(path, passphrase string) (int, error) {
	n, err := s.c.Servers.Import(s.c.Ctx(), path, passphrase)
	return n, wire(err)
}

func (s *Servers) ImportSSHConfig(path string) (int, error) {
	n, err := s.c.Servers.ImportSSHConfig(s.c.Ctx(), path)
	return n, wire(err)
}

// Known hosts

func (s *Servers) KnownHosts() ([]servers.KnownHost, error) {
	out, err := s.c.Known.List(s.c.Ctx())
	return out, wire(err)
}

func (s *Servers) DeleteKnownHost(id int64) error {
	h, err := s.c.Known.Get(s.c.Ctx(), id)
	if err != nil {
		return wire(err)
	}
	s.c.Dialer.ForgetHost(h.Host, h.Port)
	return wire(s.c.Known.Delete(s.c.Ctx(), id))
}

func (s *Servers) ImportKnownHosts(path string) (int, error) {
	n, err := s.c.Known.ImportOpenSSH(path)
	return n, wire(err)
}

// PublicKey derives the public key line from a profile's stored key or key
// file, so the user can copy it into authorized_keys.
func (s *Servers) PublicKey(id int64) (string, error) {
	t, err := s.c.Servers.Target(s.c.Ctx(), id, 0)
	if err != nil {
		return "", wire(err)
	}
	defer servers.WipeTarget(t)
	pem := t.Auth.PrivateKey
	if len(pem) == 0 && t.Auth.KeyPath != "" {
		b, err := readFileLimited(t.Auth.KeyPath, 1<<20)
		if err != nil {
			return "", wire(err)
		}
		pem = b
	}
	line, err := sshx.PublicKeyFromPrivate(pem, t.Auth.Passphrase)
	return line, wire(err)
}
