// Package tunnel is the tunnel manager: local (-L), remote (-R) and dynamic
// SOCKS5 (-D) port forwarding over the dedicated tunnel lane. Local
// listeners bind to loopback by default. Profiles are stored in SQLite;
// running tunnels can reconnect automatically.
package tunnel

import (
	"context"
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"rxssh/internal/conn"
	"rxssh/internal/db"
	"rxssh/internal/errs"
	"rxssh/internal/events"
	"rxssh/internal/retry"
)

type Profile struct {
	ID            int64  `json:"id"`
	ServerID      int64  `json:"serverId"`
	Name          string `json:"name"`
	Kind          string `json:"kind"` // local | remote | dynamic
	BindHost      string `json:"bindHost"`
	BindPort      int    `json:"bindPort"`
	TargetHost    string `json:"targetHost"`
	TargetPort    int    `json:"targetPort"`
	AutoStart     bool   `json:"autoStart"`
	AutoReconnect bool   `json:"autoReconnect"`
}

type Status struct {
	ID          int64  `json:"id"`
	State       string `json:"state"` // stopped | starting | running | reconnecting | error
	Error       string `json:"error,omitempty"`
	Connections int64  `json:"connections"`
	BytesIn     int64  `json:"bytesIn"`
	BytesOut    int64  `json:"bytesOut"`
}

type running struct {
	p       Profile
	cancel  context.CancelFunc
	state   atomic.Value
	errText atomic.Value
	conns   atomic.Int64
	in      atomic.Int64
	out     atomic.Int64
}

type Manager struct {
	db    *db.DB
	conns *conn.Manager
	bus   *events.Bus
	log   *slog.Logger

	mu  sync.Mutex
	run map[int64]*running
}

func New(d *db.DB, c *conn.Manager, bus *events.Bus, log *slog.Logger) *Manager {
	return &Manager{db: d, conns: c, bus: bus, log: log, run: map[int64]*running{}}
}

// Profiles

func (m *Manager) List(ctx context.Context) ([]Profile, error) {
	rows, err := m.db.QueryContext(ctx, `SELECT id, server_id, name, kind, bind_host, bind_port, target_host, target_port, auto_start, auto_reconnect FROM tunnels ORDER BY name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Profile{}
	for rows.Next() {
		var p Profile
		if err := rows.Scan(&p.ID, &p.ServerID, &p.Name, &p.Kind, &p.BindHost, &p.BindPort, &p.TargetHost, &p.TargetPort, &p.AutoStart, &p.AutoReconnect); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (m *Manager) get(ctx context.Context, id int64) (Profile, error) {
	var p Profile
	err := m.db.QueryRowContext(ctx, `SELECT id, server_id, name, kind, bind_host, bind_port, target_host, target_port, auto_start, auto_reconnect FROM tunnels WHERE id=?`, id).
		Scan(&p.ID, &p.ServerID, &p.Name, &p.Kind, &p.BindHost, &p.BindPort, &p.TargetHost, &p.TargetPort, &p.AutoStart, &p.AutoReconnect)
	if errors.Is(err, sql.ErrNoRows) {
		return p, errs.New(errs.CodeNotFound, "tunnel not found")
	}
	return p, err
}

func validate(p *Profile) error {
	p.Name = strings.TrimSpace(p.Name)
	switch p.Kind {
	case "local", "remote", "dynamic":
	default:
		return errs.New(errs.CodeInvalid, "invalid tunnel type").WithParam("field", "kind")
	}
	if p.BindHost == "" {
		if p.Kind == "remote" {
			p.BindHost = "localhost"
		} else {
			p.BindHost = "127.0.0.1"
		}
	}
	if p.BindPort < 0 || p.BindPort > 65535 || (p.BindPort == 0 && p.Kind != "remote") {
		return errs.New(errs.CodeInvalid, "invalid port").WithParam("field", "bindPort")
	}
	if p.Kind != "dynamic" {
		if strings.TrimSpace(p.TargetHost) == "" {
			return errs.New(errs.CodeInvalid, "target host is required").WithParam("field", "targetHost")
		}
		if p.TargetPort < 1 || p.TargetPort > 65535 {
			return errs.New(errs.CodeInvalid, "invalid target port").WithParam("field", "targetPort")
		}
	}
	if p.Name == "" {
		p.Name = fmt.Sprintf("%s %d", p.Kind, p.BindPort)
	}
	return nil
}

func (m *Manager) Save(ctx context.Context, p Profile) (Profile, error) {
	if err := validate(&p); err != nil {
		return p, err
	}
	now := db.Now()
	if p.ID == 0 {
		res, err := m.db.ExecContext(ctx, `INSERT INTO tunnels(server_id, name, kind, bind_host, bind_port, target_host, target_port, auto_start, auto_reconnect, created_at, updated_at)
			VALUES(?,?,?,?,?,?,?,?,?,?,?)`, p.ServerID, p.Name, p.Kind, p.BindHost, p.BindPort, p.TargetHost, p.TargetPort, p.AutoStart, p.AutoReconnect, now, now)
		if err != nil {
			return p, err
		}
		p.ID, _ = res.LastInsertId()
		return p, nil
	}
	_, err := m.db.ExecContext(ctx, `UPDATE tunnels SET server_id=?, name=?, kind=?, bind_host=?, bind_port=?, target_host=?, target_port=?, auto_start=?, auto_reconnect=?, updated_at=? WHERE id=?`,
		p.ServerID, p.Name, p.Kind, p.BindHost, p.BindPort, p.TargetHost, p.TargetPort, p.AutoStart, p.AutoReconnect, now, p.ID)
	return p, err
}

func (m *Manager) Delete(ctx context.Context, id int64) error {
	m.Stop(id)
	_, err := m.db.ExecContext(ctx, `DELETE FROM tunnels WHERE id=?`, id)
	return err
}

// CheckPort reports whether a local port is free.
func CheckPort(host string, port int) error {
	l, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return errs.New(errs.CodePortInUse, err.Error()).WithParam("port", strconv.Itoa(port))
	}
	return l.Close()
}

// Runtime

func (m *Manager) Statuses() []Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []Status{}
	for id, r := range m.run {
		out = append(out, r.status(id))
	}
	return out
}

func (r *running) status(id int64) Status {
	st, _ := r.state.Load().(string)
	e, _ := r.errText.Load().(string)
	return Status{ID: id, State: st, Error: e, Connections: r.conns.Load(), BytesIn: r.in.Load(), BytesOut: r.out.Load()}
}

func (m *Manager) setState(r *running, state string, err error) {
	r.state.Store(state)
	if err != nil {
		r.errText.Store(errs.Wire(err).Error())
	} else {
		r.errText.Store("")
	}
	m.bus.Emit("tunnel:status", r.status(r.p.ID))
}

// Start launches a tunnel profile.
func (m *Manager) Start(ctx context.Context, id int64) error {
	p, err := m.get(ctx, id)
	if err != nil {
		return err
	}
	m.mu.Lock()
	if _, ok := m.run[id]; ok {
		m.mu.Unlock()
		return nil
	}
	// Detect clashes with other running tunnels before touching the OS.
	for _, r := range m.run {
		if p.Kind != "remote" && r.p.Kind != "remote" && r.p.BindPort == p.BindPort {
			m.mu.Unlock()
			return errs.New(errs.CodePortInUse, "port used by tunnel "+r.p.Name).WithParam("port", strconv.Itoa(p.BindPort))
		}
	}
	if p.Kind != "remote" {
		if err := CheckPort(p.BindHost, p.BindPort); err != nil {
			m.mu.Unlock()
			return err
		}
	}
	rctx, cancel := context.WithCancel(context.Background())
	r := &running{p: p, cancel: cancel}
	r.state.Store("starting")
	m.run[id] = r
	m.mu.Unlock()

	ready := make(chan error, 1)
	go m.supervise(rctx, r, ready)
	select {
	case err := <-ready:
		if err != nil {
			m.Stop(id)
			return err
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (m *Manager) Stop(id int64) {
	m.mu.Lock()
	r, ok := m.run[id]
	delete(m.run, id)
	m.mu.Unlock()
	if ok {
		r.cancel()
		r.state.Store("stopped")
		m.bus.Emit("tunnel:status", r.status(id))
	}
}

func (m *Manager) StopAll() {
	m.mu.Lock()
	ids := make([]int64, 0, len(m.run))
	for id := range m.run {
		ids = append(ids, id)
	}
	m.mu.Unlock()
	for _, id := range ids {
		m.Stop(id)
	}
}

// StopServer stops tunnels of one server.
func (m *Manager) StopServer(server int64) {
	m.mu.Lock()
	var ids []int64
	for id, r := range m.run {
		if r.p.ServerID == server {
			ids = append(ids, id)
		}
	}
	m.mu.Unlock()
	for _, id := range ids {
		m.Stop(id)
	}
}

// AutoStart starts all profiles marked auto-start (at application start).
func (m *Manager) AutoStart(ctx context.Context) {
	list, err := m.List(ctx)
	if err != nil {
		return
	}
	for _, p := range list {
		if p.AutoStart {
			go func(id int64) {
				sctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
				defer cancel()
				if err := m.Start(sctx, id); err != nil && m.log != nil {
					m.log.Warn("tunnel auto-start failed", "id", id, "err", err.Error())
				}
			}(p.ID)
		}
	}
}

func (m *Manager) supervise(ctx context.Context, r *running, ready chan<- error) {
	first := true
	attempt := 0
	for {
		err := m.runOnce(ctx, r, func(e error) {
			if first {
				first = false
				ready <- e
			}
			if e == nil {
				attempt = 0
				m.setState(r, "running", nil)
			}
		})
		if ctx.Err() != nil {
			return
		}
		if first {
			first = false
			ready <- err
			return
		}
		if !r.p.AutoReconnect || errs.CodeOf(err) == errs.CodePortInUse || errs.CodeOf(err) == errs.CodeAuth {
			m.setState(r, "error", err)
			return
		}
		attempt++
		eff := m.conns.Effective()
		d := retry.Backoff{Base: eff.ReconnectBase, Max: eff.ReconnectMax, Factor: 2}.Delay(attempt)
		m.setState(r, "reconnecting", err)
		if retry.Sleep(ctx, d) != nil {
			return
		}
	}
}

// runOnce holds one SSH connection and serves the tunnel until it fails.
func (m *Manager) runOnce(ctx context.Context, r *running, onReady func(error)) error {
	lease, err := m.conns.Acquire(ctx, r.p.ServerID, conn.LaneTunnel)
	if err != nil {
		return err
	}
	defer lease.Release()
	client := lease.Client
	var ln net.Listener
	switch r.p.Kind {
	case "remote":
		ln, err = client.Listen("tcp", net.JoinHostPort(r.p.BindHost, strconv.Itoa(r.p.BindPort)))
		if err != nil {
			return errs.New(errs.CodePortInUse, "server refused remote forward: "+err.Error()).WithParam("port", strconv.Itoa(r.p.BindPort))
		}
	default:
		ln, err = net.Listen("tcp", net.JoinHostPort(r.p.BindHost, strconv.Itoa(r.p.BindPort)))
		if err != nil {
			return errs.New(errs.CodePortInUse, err.Error()).WithParam("port", strconv.Itoa(r.p.BindPort))
		}
	}
	onReady(nil)
	var wg sync.WaitGroup
	stop := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
		case <-client.Done():
		case <-stop:
		}
		ln.Close()
	}()
	defer func() {
		close(stop)
		wg.Wait()
	}()
	for {
		c, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if !client.Alive() {
				return errs.New(errs.CodeConnectionLost, "tunnel connection lost")
			}
			return err
		}
		wg.Add(1)
		r.conns.Add(1)
		go func(c net.Conn) {
			defer wg.Done()
			defer r.conns.Add(-1)
			defer c.Close()
			var remote net.Conn
			var derr error
			switch r.p.Kind {
			case "local":
				remote, derr = client.Dial("tcp", net.JoinHostPort(r.p.TargetHost, strconv.Itoa(r.p.TargetPort)))
			case "remote":
				var d net.Dialer
				dctx, cancel := context.WithTimeout(ctx, 15*time.Second)
				remote, derr = d.DialContext(dctx, "tcp", net.JoinHostPort(r.p.TargetHost, strconv.Itoa(r.p.TargetPort)))
				cancel()
			case "dynamic":
				remote, derr = socks5(c, func(addr string) (net.Conn, error) { return client.Dial("tcp", addr) })
			}
			if derr != nil || remote == nil {
				return
			}
			defer remote.Close()
			pipe(c, remote, &r.in, &r.out)
		}(c)
	}
}

func pipe(a, b net.Conn, in, out *atomic.Int64) {
	done := make(chan struct{}, 2)
	cp := func(dst, src net.Conn, counter *atomic.Int64) {
		n, _ := io.Copy(dst, src)
		counter.Add(n)
		if tc, ok := dst.(interface{ CloseWrite() error }); ok {
			_ = tc.CloseWrite()
		}
		done <- struct{}{}
	}
	go cp(b, a, out)
	go cp(a, b, in)
	<-done
	_ = a.SetDeadline(time.Now().Add(5 * time.Second))
	_ = b.SetDeadline(time.Now().Add(5 * time.Second))
	<-done
}

// socks5 performs a minimal SOCKS5 server handshake (no auth, CONNECT) and
// returns the upstream connection dialed through SSH.
func socks5(c net.Conn, dial func(addr string) (net.Conn, error)) (net.Conn, error) {
	_ = c.SetDeadline(time.Now().Add(30 * time.Second))
	defer c.SetDeadline(time.Time{})
	hdr := make([]byte, 2)
	if _, err := io.ReadFull(c, hdr); err != nil || hdr[0] != 5 {
		return nil, errors.New("not socks5")
	}
	methods := make([]byte, hdr[1])
	if _, err := io.ReadFull(c, methods); err != nil {
		return nil, err
	}
	ok := false
	for _, mth := range methods {
		if mth == 0 {
			ok = true
		}
	}
	if !ok {
		_, _ = c.Write([]byte{5, 0xff})
		return nil, errors.New("no acceptable auth")
	}
	if _, err := c.Write([]byte{5, 0}); err != nil {
		return nil, err
	}
	req := make([]byte, 4)
	if _, err := io.ReadFull(c, req); err != nil {
		return nil, err
	}
	reply := func(code byte) { _, _ = c.Write([]byte{5, code, 0, 1, 0, 0, 0, 0, 0, 0}) }
	if req[0] != 5 || req[1] != 1 {
		reply(7) // command not supported
		return nil, errors.New("unsupported command")
	}
	var host string
	switch req[3] {
	case 1:
		b := make([]byte, 4)
		if _, err := io.ReadFull(c, b); err != nil {
			return nil, err
		}
		host = net.IP(b).String()
	case 3:
		l := make([]byte, 1)
		if _, err := io.ReadFull(c, l); err != nil {
			return nil, err
		}
		b := make([]byte, l[0])
		if _, err := io.ReadFull(c, b); err != nil {
			return nil, err
		}
		host = string(b)
	case 4:
		b := make([]byte, 16)
		if _, err := io.ReadFull(c, b); err != nil {
			return nil, err
		}
		host = net.IP(b).String()
	default:
		reply(8)
		return nil, errors.New("bad address type")
	}
	pb := make([]byte, 2)
	if _, err := io.ReadFull(c, pb); err != nil {
		return nil, err
	}
	port := binary.BigEndian.Uint16(pb)
	up, err := dial(net.JoinHostPort(host, strconv.Itoa(int(port))))
	if err != nil {
		reply(5) // connection refused
		return nil, err
	}
	reply(0)
	return up, nil
}
