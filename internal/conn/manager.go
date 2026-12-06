// Package conn is the connection manager and session manager. Each server
// gets independent SSH connections ("lanes") for the terminal, file browsing,
// bulk transfers, monitoring, long file operations and tunnels, so a stalled
// or saturated transfer connection cannot take the terminal down with it.
// Connections are created lazily, shared by reference count, closed when
// idle, and capped per server.
package conn

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"rxssh/internal/errs"
	"rxssh/internal/events"
	"rxssh/internal/netq"
	"rxssh/internal/settings"
	"rxssh/internal/sshx"
)

type Lane string

const (
	LaneTerminal Lane = "terminal"
	LaneBrowse   Lane = "browse"
	LaneTransfer Lane = "transfer"
	LaneMonitor  Lane = "monitor"
	LaneOps      Lane = "ops"
	LaneTunnel   Lane = "tunnel"
)

// TargetSource resolves server profiles into dial targets.
type TargetSource interface {
	Target(ctx context.Context, id int64, depth int) (*sshx.Target, error)
}

// Recorder stores connection history.
type Recorder interface {
	RecordConnect(ctx context.Context, id int64, latency time.Duration, status, errText string)
}

// Status is pushed to the UI on every lane state change.
type Status struct {
	ServerID  int64  `json:"serverId"`
	Lane      Lane   `json:"lane"`
	State     string `json:"state"` // connecting | connected | lost | closed | failed
	Error     string `json:"error,omitempty"`
	LatencyMs int64  `json:"latencyMs"`
	RTTMs     int64  `json:"rttMs"`
}

type dialCall struct {
	done   chan struct{}
	client *sshx.Client
	err    error
}

type slot struct {
	server  int64
	lane    Lane
	client  *sshx.Client
	refs    int
	dialing *dialCall
	idle    *time.Timer
	closing bool
}

type Manager struct {
	dialer   *sshx.Dialer
	src      TargetSource
	rec      Recorder
	settings *settings.Manager
	ctl      *netq.Controller
	bus      *events.Bus
	log      *slog.Logger
	wipe     func(*sshx.Target)

	mu    sync.Mutex
	slots map[int64]map[Lane]*slot

	weakMu       sync.Mutex
	weakActive   bool
	weakSince    time.Time
	calmSince    time.Time
	onWeakChange []func(bool)

	hookMu sync.Mutex
	hooks  []func(Status)

	stop chan struct{}
}

func NewManager(d *sshx.Dialer, src TargetSource, rec Recorder, s *settings.Manager, ctl *netq.Controller, bus *events.Bus, log *slog.Logger, wipe func(*sshx.Target)) *Manager {
	m := &Manager{
		dialer: d, src: src, rec: rec, settings: s, ctl: ctl, bus: bus, log: log, wipe: wipe,
		slots: map[int64]map[Lane]*slot{},
		stop:  make(chan struct{}),
	}
	m.weakActive = s.Get().Network.WeakMode
	go m.probeLoop()
	return m
}

// Effective returns runtime network values with weak mode applied.
func (m *Manager) Effective() settings.Effective {
	return m.settings.Get().Effective(m.WeakActive())
}

// WeakActive reports whether weak-internet behaviour is in force (manual or
// detected adaptively).
func (m *Manager) WeakActive() bool {
	if m.settings.Get().Network.WeakMode {
		return true
	}
	m.weakMu.Lock()
	defer m.weakMu.Unlock()
	return m.weakActive
}

// OnWeakChange registers a callback for adaptive mode switches.
func (m *Manager) OnWeakChange(fn func(bool)) {
	m.weakMu.Lock()
	m.onWeakChange = append(m.onWeakChange, fn)
	m.weakMu.Unlock()
}

// mapLane folds lanes together when the per-server connection cap is low.
// The terminal and transfer lanes always stay separate.
func (m *Manager) mapLane(l Lane) Lane {
	max := m.settings.Get().Network.MaxConnsPerServer
	switch {
	case max >= 6:
		return l
	case max >= 4:
		if l == LaneOps || l == LaneMonitor {
			return LaneBrowse
		}
		return l
	default:
		switch l {
		case LaneTransfer:
			return LaneTransfer
		default:
			return LaneTerminal
		}
	}
}

func idleFor(l Lane, s settings.Settings) time.Duration {
	switch l {
	case LaneTerminal, LaneTunnel:
		return 2 * time.Second
	case LaneTransfer, LaneOps, LaneMonitor:
		return 60 * time.Second
	default:
		return time.Duration(s.Network.IdleCloseSec) * time.Second
	}
}

// Lease is a reference to a shared connection. Release it when done.
type Lease struct {
	Client *sshx.Client
	m      *Manager
	s      *slot
	once   sync.Once
}

func (l *Lease) Release() {
	l.once.Do(func() { l.m.release(l.s) })
}

func (m *Manager) getSlot(server int64, lane Lane) *slot {
	ls, ok := m.slots[server]
	if !ok {
		ls = map[Lane]*slot{}
		m.slots[server] = ls
	}
	s, ok := ls[lane]
	if !ok {
		s = &slot{server: server, lane: lane}
		ls[lane] = s
	}
	return s
}

// Acquire returns a live connection for server on lane, dialing if needed.
// Concurrent callers share one dial.
func (m *Manager) Acquire(ctx context.Context, server int64, lane Lane) (*Lease, error) {
	lane = m.mapLane(lane)
	for {
		m.mu.Lock()
		s := m.getSlot(server, lane)
		if s.client != nil && s.client.Alive() {
			s.refs++
			if s.idle != nil {
				s.idle.Stop()
				s.idle = nil
			}
			c := s.client
			m.mu.Unlock()
			return &Lease{Client: c, m: m, s: s}, nil
		}
		if s.dialing != nil {
			call := s.dialing
			m.mu.Unlock()
			select {
			case <-call.done:
				if call.err != nil {
					return nil, call.err
				}
				continue
			case <-ctx.Done():
				return nil, errs.Wrap(errs.CodeCancelled, ctx.Err())
			}
		}
		call := &dialCall{done: make(chan struct{})}
		s.dialing = call
		s.client = nil
		m.mu.Unlock()

		m.emit(Status{ServerID: server, Lane: lane, State: "connecting"})
		client, err := m.dial(ctx, server, lane)

		m.mu.Lock()
		s.dialing = nil
		if err != nil {
			call.err = err
			m.mu.Unlock()
			close(call.done)
			m.emit(Status{ServerID: server, Lane: lane, State: "failed", Error: errs.Wire(err).Error()})
			if m.rec != nil {
				m.rec.RecordConnect(context.Background(), server, 0, "failed", err.Error())
			}
			return nil, err
		}
		s.client = client
		s.closing = false
		m.mu.Unlock()
		call.client = client
		close(call.done)
		m.watch(s, client)
		if m.rec != nil && lane == LaneTerminal {
			m.rec.RecordConnect(context.Background(), server, client.Latency, "connected", "")
		}
		m.emit(Status{ServerID: server, Lane: lane, State: "connected", LatencyMs: client.Latency.Milliseconds()})
	}
}

func (m *Manager) dial(ctx context.Context, server int64, lane Lane) (*sshx.Client, error) {
	eff := m.Effective()
	t, err := m.src.Target(ctx, server, 0)
	if err != nil {
		return nil, err
	}
	defer func() {
		if m.wipe != nil {
			m.wipe(t)
		}
	}()
	opt := sshx.DialOptions{
		Lane:           string(lane),
		ConnectTimeout: eff.ConnectTimeout,
		AuthTimeout:    eff.AuthTimeout,
		TCPKeepAlive:   eff.TCPKeepAlive,
	}
	if lane == LaneTransfer {
		// A small local send buffer keeps the OS from queueing megabytes of
		// file data ahead of everything else (local bufferbloat).
		opt.SendBuffer = eff.TransferSockBuf
	}
	// Prompts (host key, password) can take a while; give the whole
	// attempt a generous bound independent of short caller deadlines.
	dctx, cancel := context.WithTimeout(ctx, eff.ConnectTimeout+eff.AuthTimeout+5*time.Minute)
	defer cancel()
	c, err := m.dialer.Dial(dctx, t, opt)
	if err != nil {
		return nil, err
	}
	keep := t.KeepAlive
	c.StartKeepAlive(sshx.KeepAliveOptions{
		Interval2: func() (time.Duration, int) {
			e := m.Effective()
			iv := e.KeepAlive
			if keep > 0 {
				iv = keep
			}
			return iv, e.KeepAliveMax
		},
		OnRTT: func(d time.Duration) {
			if lane == LaneTerminal || lane == LaneBrowse {
				m.ctl.ObserveRTT(d)
			}
			m.emit(Status{ServerID: server, Lane: lane, State: "connected", RTTMs: d.Milliseconds(), LatencyMs: c.Latency.Milliseconds()})
		},
		OnMiss: func(n int) {
			m.ctl.ObserveFailure()
			if m.log != nil {
				m.log.Warn("keepalive missed", "server", server, "lane", lane, "count", n)
			}
		},
	})
	return c, nil
}

func (m *Manager) watch(s *slot, c *sshx.Client) {
	go func() {
		<-c.Done()
		m.mu.Lock()
		deliberate := s.closing
		if s.client == c {
			s.client = nil
		}
		if s.idle != nil {
			s.idle.Stop()
			s.idle = nil
		}
		m.mu.Unlock()
		state := "lost"
		detail := ""
		if deliberate {
			state = "closed"
		} else if err := c.Err(); err != nil {
			detail = errs.Wire(err).Error()
			if m.log != nil {
				m.log.Warn("connection lost", "server", s.server, "lane", s.lane, "err", err.Error())
			}
		}
		m.emit(Status{ServerID: s.server, Lane: s.lane, State: state, Error: detail})
	}()
}

func (m *Manager) release(s *slot) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if s.refs > 0 {
		s.refs--
	}
	if s.refs > 0 || s.client == nil {
		return
	}
	if s.idle != nil {
		s.idle.Stop()
	}
	c := s.client
	s.idle = time.AfterFunc(idleFor(s.lane, m.settings.Get()), func() {
		m.mu.Lock()
		if s.refs == 0 && s.client == c {
			s.closing = true
			s.client = nil
			s.idle = nil
			m.mu.Unlock()
			c.Close()
			return
		}
		m.mu.Unlock()
	})
}

// Peek returns a live client on lane without taking a reference.
func (m *Manager) Peek(server int64, lane Lane) *sshx.Client {
	lane = m.mapLane(lane)
	m.mu.Lock()
	defer m.mu.Unlock()
	if ls, ok := m.slots[server]; ok {
		if s, ok := ls[lane]; ok && s.client != nil && s.client.Alive() {
			return s.client
		}
	}
	return nil
}

// Connected reports whether any lane of server is up.
func (m *Manager) Connected(server int64) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, s := range m.slots[server] {
		if s.client != nil && s.client.Alive() {
			return true
		}
	}
	return false
}

// Disconnect closes every lane of server. Consumers notice through Done().
func (m *Manager) Disconnect(server int64) {
	m.mu.Lock()
	var toClose []*sshx.Client
	for _, s := range m.slots[server] {
		if s.client != nil {
			s.closing = true
			toClose = append(toClose, s.client)
		}
	}
	m.mu.Unlock()
	for _, c := range toClose {
		c.Close()
	}
}

// CloseLane forcibly closes one lane (used to unstick a frozen transfer
// connection without touching the terminal).
func (m *Manager) CloseLane(server int64, lane Lane) {
	lane = m.mapLane(lane)
	m.mu.Lock()
	var c *sshx.Client
	if ls, ok := m.slots[server]; ok {
		if s, ok := ls[lane]; ok && s.client != nil {
			c = s.client
		}
	}
	m.mu.Unlock()
	if c != nil {
		c.Close()
	}
}

// CloseAll shuts everything down (application exit).
func (m *Manager) CloseAll() {
	select {
	case <-m.stop:
	default:
		close(m.stop)
	}
	m.mu.Lock()
	var all []*sshx.Client
	for _, ls := range m.slots {
		for _, s := range ls {
			if s.client != nil {
				s.closing = true
				all = append(all, s.client)
			}
		}
	}
	m.mu.Unlock()
	for _, c := range all {
		c.Close()
	}
}

// LaneInfo is used by the connections panel.
type LaneInfo struct {
	ServerID  int64  `json:"serverId"`
	Lane      Lane   `json:"lane"`
	Connected bool   `json:"connected"`
	Refs      int    `json:"refs"`
	RTTMs     int64  `json:"rttMs"`
	LatencyMs int64  `json:"latencyMs"`
}

func (m *Manager) Lanes() []LaneInfo {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []LaneInfo{}
	for sid, ls := range m.slots {
		for l, s := range ls {
			if s.client == nil {
				continue
			}
			out = append(out, LaneInfo{ServerID: sid, Lane: l, Connected: s.client.Alive(), Refs: s.refs, RTTMs: s.client.RTT().Milliseconds(), LatencyMs: s.client.Latency.Milliseconds()})
		}
	}
	return out
}

// OnStatus registers a callback for lane state changes.
func (m *Manager) OnStatus(fn func(Status)) {
	m.hookMu.Lock()
	m.hooks = append(m.hooks, fn)
	m.hookMu.Unlock()
}

func (m *Manager) emit(st Status) {
	if m.bus != nil {
		m.bus.Emit("conn:status", st)
	}
	m.hookMu.Lock()
	hooks := append([]func(Status){}, m.hooks...)
	m.hookMu.Unlock()
	for _, h := range hooks {
		h(st)
	}
}

// probeLoop measures latency frequently while transfers run (so the smart
// limiter reacts within seconds) and drives adaptive weak-mode detection.
func (m *Manager) probeLoop() {
	tk := time.NewTicker(2 * time.Second)
	defer tk.Stop()
	var lastProbe time.Time
	for {
		select {
		case <-m.stop:
			return
		case now := <-tk.C:
			interval := 10 * time.Second
			if m.ctl.Busy() {
				interval = 2 * time.Second
			}
			if now.Sub(lastProbe) >= interval {
				lastProbe = now
				if c := m.probeClient(); c != nil {
					d, err := c.Ping(context.Background(), 8*time.Second)
					if err == nil {
						m.ctl.ObserveRTT(d)
					} else if !errors.Is(err, context.Canceled) && c.Alive() {
						m.ctl.ObserveFailure()
					}
				}
			}
			m.updateWeak(now)
			if m.bus != nil {
				snap := m.ctl.Snapshot()
				m.bus.Emit("net:stats", map[string]any{"stats": snap, "weak": m.WeakActive()})
			}
		}
	}
}

func (m *Manager) probeClient() *sshx.Client {
	m.mu.Lock()
	defer m.mu.Unlock()
	order := []Lane{LaneTerminal, LaneBrowse, LaneMonitor, LaneTransfer}
	for _, l := range order {
		for _, ls := range m.slots {
			if s, ok := ls[l]; ok && s.client != nil && s.client.Alive() {
				return s.client
			}
		}
	}
	return nil
}

func (m *Manager) updateWeak(now time.Time) {
	st := m.settings.Get()
	if !st.Network.AdaptiveWeak || st.Network.WeakMode {
		m.setWeak(false, st.Network.WeakMode)
		return
	}
	snap := m.ctl.Snapshot()
	m.weakMu.Lock()
	active := m.weakActive
	if snap.WeakSuggested {
		m.calmSince = time.Time{}
		if m.weakSince.IsZero() {
			m.weakSince = now
		}
		if !active && now.Sub(m.weakSince) >= 20*time.Second {
			active = true
		}
	} else {
		m.weakSince = time.Time{}
		if m.calmSince.IsZero() {
			m.calmSince = now
		}
		if active && now.Sub(m.calmSince) >= 90*time.Second {
			active = false
		}
	}
	m.weakMu.Unlock()
	m.setWeak(active, false)
}

func (m *Manager) setWeak(active, manual bool) {
	m.weakMu.Lock()
	changed := m.weakActive != active
	m.weakActive = active
	subs := append([]func(bool){}, m.onWeakChange...)
	m.weakMu.Unlock()
	if changed {
		for _, fn := range subs {
			fn(active || manual)
		}
		if m.bus != nil {
			m.bus.Emit("net:weak", map[string]any{"active": active || manual, "adaptive": !manual})
		}
	}
}
