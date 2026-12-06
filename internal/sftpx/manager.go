// Package sftpx is the SFTP manager. It keeps one SFTP session per server
// for browsing (on the browse lane) and opens short-lived SFTP sessions for
// individual transfers (on the transfer lane), so closing a stuck transfer
// never disturbs browsing or the terminal.
package sftpx

import (
	"context"
	"sync"
	"time"

	"github.com/pkg/sftp"

	"rxssh/internal/conn"
	"rxssh/internal/errs"
	"rxssh/internal/sshx"
)

type entry struct {
	lease    *conn.Lease
	client   *sftp.Client
	ssh      *sshx.Client
	lastUsed time.Time
	home     string
}

type Manager struct {
	conns *conn.Manager

	mu     sync.Mutex
	browse map[int64]*entry
	dialMu map[int64]*sync.Mutex
	stop   chan struct{}
}

func NewManager(c *conn.Manager) *Manager {
	m := &Manager{conns: c, browse: map[int64]*entry{}, dialMu: map[int64]*sync.Mutex{}, stop: make(chan struct{})}
	go m.janitor()
	return m
}

func (m *Manager) lockFor(server int64) *sync.Mutex {
	m.mu.Lock()
	defer m.mu.Unlock()
	l, ok := m.dialMu[server]
	if !ok {
		l = &sync.Mutex{}
		m.dialMu[server] = l
	}
	return l
}

// Options for a new SFTP session.
type Options struct {
	MaxPacket   int
	Concurrency int
}

func newSFTP(ctx context.Context, c *sshx.Client, opt Options) (*sftp.Client, error) {
	var opts []sftp.ClientOption
	if opt.MaxPacket > 0 {
		opts = append(opts, sftp.MaxPacketUnchecked(opt.MaxPacket))
	}
	if opt.Concurrency > 0 {
		opts = append(opts, sftp.MaxConcurrentRequestsPerFile(opt.Concurrency))
	}
	opts = append(opts, sftp.UseConcurrentWrites(true), sftp.UseConcurrentReads(true))
	type res struct {
		c   *sftp.Client
		err error
	}
	ch := make(chan res, 1)
	go func() {
		sc, err := sftp.NewClient(c.Client, opts...)
		ch <- res{sc, err}
	}()
	select {
	case r := <-ch:
		if r.err != nil {
			return nil, errs.Classify(r.err)
		}
		return r.c, nil
	case <-ctx.Done():
		go func() {
			if r := <-ch; r.c != nil {
				r.c.Close()
			}
		}()
		return nil, errs.Wrap(errs.CodeTimeout, ctx.Err())
	case <-c.Done():
		return nil, errs.New(errs.CodeConnectionLost, "connection closed while starting SFTP")
	}
}

// Browse returns the shared browsing session for server.
func (m *Manager) Browse(ctx context.Context, server int64) (*sftp.Client, error) {
	l := m.lockFor(server)
	l.Lock()
	defer l.Unlock()
	m.mu.Lock()
	e := m.browse[server]
	if e != nil && e.ssh.Alive() {
		e.lastUsed = time.Now()
		c := e.client
		m.mu.Unlock()
		return c, nil
	}
	m.mu.Unlock()
	if e != nil {
		m.drop(server, e)
	}
	lease, err := m.conns.Acquire(ctx, server, conn.LaneBrowse)
	if err != nil {
		return nil, err
	}
	sc, err := newSFTP(ctx, lease.Client, Options{})
	if err != nil {
		lease.Release()
		return nil, err
	}
	e = &entry{lease: lease, client: sc, ssh: lease.Client, lastUsed: time.Now()}
	m.mu.Lock()
	m.browse[server] = e
	m.mu.Unlock()
	go func(e *entry) {
		select {
		case <-e.ssh.Done():
		case <-m.stop:
		}
		m.drop(server, e)
	}(e)
	go func(e *entry) {
		// The SFTP subsystem can exit while SSH stays up.
		_ = e.client.Wait()
		m.drop(server, e)
	}(e)
	return sc, nil
}

func (m *Manager) drop(server int64, e *entry) {
	m.mu.Lock()
	if m.browse[server] == e {
		delete(m.browse, server)
	}
	m.mu.Unlock()
	e.client.Close()
	e.lease.Release()
}

// Invalidate discards the browse session (after a timeout, for example).
func (m *Manager) Invalidate(server int64) {
	m.mu.Lock()
	e := m.browse[server]
	m.mu.Unlock()
	if e != nil {
		m.drop(server, e)
	}
}

// Do runs fn against the browse session with a request timeout. A request
// that exceeds the timeout invalidates the session so the next call starts
// fresh instead of queueing behind a dead channel.
func (m *Manager) Do(ctx context.Context, server int64, timeout time.Duration, fn func(c *sftp.Client) error) error {
	c, err := m.Browse(ctx, server)
	if err != nil {
		return err
	}
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	done := make(chan error, 1)
	go func() { done <- fn(c) }()
	t := time.NewTimer(timeout)
	defer t.Stop()
	select {
	case err := <-done:
		if err != nil && errs.IsTemporary(err) {
			m.Invalidate(server)
		}
		return err
	case <-t.C:
		m.Invalidate(server)
		return errs.New(errs.CodeTimeout, "SFTP request timed out")
	case <-ctx.Done():
		return errs.Wrap(errs.CodeCancelled, ctx.Err())
	}
}

// Home returns (and caches) the remote home directory.
func (m *Manager) Home(ctx context.Context, server int64, timeout time.Duration) (string, error) {
	m.mu.Lock()
	if e := m.browse[server]; e != nil && e.home != "" {
		h := e.home
		m.mu.Unlock()
		return h, nil
	}
	m.mu.Unlock()
	var home string
	err := m.Do(ctx, server, timeout, func(c *sftp.Client) error {
		h, err := c.Getwd()
		if err != nil {
			h, err = c.RealPath(".")
		}
		home = h
		return err
	})
	if err != nil {
		return "", err
	}
	if home == "" {
		home = "/"
	}
	m.mu.Lock()
	if e := m.browse[server]; e != nil {
		e.home = home
	}
	m.mu.Unlock()
	return home, nil
}

// Handle is a dedicated SFTP session (one per transfer job).
type Handle struct {
	SFTP  *sftp.Client
	SSH   *sshx.Client
	lease *conn.Lease
	once  sync.Once
}

// Close ends the SFTP channel; this unblocks any request in flight.
func (h *Handle) Close() {
	h.once.Do(func() {
		h.SFTP.Close()
		h.lease.Release()
	})
}

// Open creates a dedicated SFTP session on lane.
func (m *Manager) Open(ctx context.Context, server int64, lane conn.Lane, opt Options) (*Handle, error) {
	lease, err := m.conns.Acquire(ctx, server, lane)
	if err != nil {
		return nil, err
	}
	sc, err := newSFTP(ctx, lease.Client, opt)
	if err != nil {
		lease.Release()
		return nil, err
	}
	return &Handle{SFTP: sc, SSH: lease.Client, lease: lease}, nil
}

func (m *Manager) janitor() {
	tk := time.NewTicker(30 * time.Second)
	defer tk.Stop()
	for {
		select {
		case <-m.stop:
			return
		case now := <-tk.C:
			limit := 5 * time.Minute
			m.mu.Lock()
			var stale []struct {
				id int64
				e  *entry
			}
			for id, e := range m.browse {
				if now.Sub(e.lastUsed) > limit {
					stale = append(stale, struct {
						id int64
						e  *entry
					}{id, e})
				}
			}
			m.mu.Unlock()
			for _, s := range stale {
				m.drop(s.id, s.e)
			}
		}
	}
}

// Close shuts all browse sessions.
func (m *Manager) Close() {
	select {
	case <-m.stop:
	default:
		close(m.stop)
	}
}
