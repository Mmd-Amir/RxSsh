// Package terminal is the terminal manager: interactive PTY shells over the
// terminal lane. Output is coalesced into small batches and flow-controlled
// by acknowledgements from the frontend (bounded buffers + backpressure), so
// a command printing gigabytes cannot freeze the UI. Input is applied in
// sequence order. After a real disconnect the shell is reopened with
// exponential backoff; previous commands are never re-executed. Optional
// tmux/screen integration reattaches the same remote session.
package terminal

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"log/slog"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/crypto/ssh"

	"rxssh/internal/conn"
	"rxssh/internal/errs"
	"rxssh/internal/events"
	"rxssh/internal/netq"
	"rxssh/internal/retry"
	"rxssh/internal/settings"
	"rxssh/internal/shellq"
)

const (
	highWater    = 2 << 20  // stop reading when this much output is unacknowledged
	maxBatch     = 64 << 10 // largest single event payload
	batchWindow  = 4 * time.Millisecond
	readBufSize  = 32 << 10
	chunkQueue   = 64
)

type OpenOptions struct {
	Cols     int    `json:"cols"`
	Rows     int    `json:"rows"`
	Persist  string `json:"persist"` // "", tmux, screen
	Cwd      string `json:"cwd"`
	TermType string `json:"termType"`
}

type Info struct {
	ID       string `json:"id"`
	ServerID int64  `json:"serverId"`
	State    string `json:"state"`
	Persist  string `json:"persist"`
	Logging  bool   `json:"logging"`
}

// StateEvent is emitted on "term:state:<id>".
type StateEvent struct {
	State       string `json:"state"` // connecting | connected | reconnecting | disconnected | exited | failed | closed
	Attempt     int    `json:"attempt,omitempty"`
	MaxAttempts int    `json:"maxAttempts,omitempty"`
	NextInMs    int64  `json:"nextInMs,omitempty"`
	Error       string `json:"error,omitempty"`
	ExitCode    int    `json:"exitCode,omitempty"`
	Reconnected bool   `json:"reconnected,omitempty"`
}

type Manager struct {
	conns    *conn.Manager
	bus      *events.Bus
	settings *settings.Manager
	ctl      *netq.Controller
	log      *slog.Logger

	mu    sync.Mutex
	terms map[string]*term
}

func NewManager(c *conn.Manager, bus *events.Bus, s *settings.Manager, ctl *netq.Controller, log *slog.Logger) *Manager {
	return &Manager{conns: c, bus: bus, settings: s, ctl: ctl, log: log, terms: map[string]*term{}}
}

type term struct {
	id     string
	server int64
	m      *Manager
	opts   OpenOptions
	pname  string

	ctx    context.Context
	cancel context.CancelFunc

	mu      sync.Mutex
	cols    int
	rows    int
	state   string
	lease   *conn.Lease
	session *ssh.Session
	stdin   io.WriteCloser
	gen     int // incremented per (re)connection

	unacked atomic.Int64
	ackCh   chan struct{}
	kick    chan struct{}

	inMu    sync.Mutex
	nextSeq int64
	pending map[int64]string

	logMu   sync.Mutex
	logFile *os.File
}

var idRe = regexp.MustCompile(`^[A-Za-z0-9_-]{6,64}$`)

// Open starts a terminal with a frontend-chosen id (the frontend subscribes
// to the id's events before calling Open, so no output is lost). It returns
// once the first connection is established or has failed.
func (m *Manager) Open(ctx context.Context, id string, server int64, opts OpenOptions) error {
	if !idRe.MatchString(id) {
		return errs.New(errs.CodeInvalid, "invalid terminal id")
	}
	if opts.Cols < 10 || opts.Cols > 1000 {
		opts.Cols = 120
	}
	if opts.Rows < 3 || opts.Rows > 500 {
		opts.Rows = 32
	}
	st := m.settings.Get()
	if opts.TermType == "" {
		opts.TermType = st.Terminal.TermType
	}
	if opts.Persist != "tmux" && opts.Persist != "screen" {
		opts.Persist = ""
	}
	m.mu.Lock()
	if _, exists := m.terms[id]; exists {
		m.mu.Unlock()
		return errs.New(errs.CodeExists, "terminal already open")
	}
	tctx, cancel := context.WithCancel(context.Background())
	t := &term{
		id: id, server: server, m: m, opts: opts,
		ctx: tctx, cancel: cancel,
		cols: opts.Cols, rows: opts.Rows,
		ackCh: make(chan struct{}, 1), kick: make(chan struct{}, 1),
		pending: map[int64]string{},
		pname:   "rx-" + strconv.FormatInt(server, 10) + "-" + id[:6],
	}
	m.terms[id] = t
	m.mu.Unlock()

	t.setState(StateEvent{State: "connecting"})
	if err := t.connect(ctx); err != nil {
		m.remove(id)
		cancel()
		t.setState(StateEvent{State: "failed", Error: errs.Wire(err).Error()})
		return err
	}
	t.setState(StateEvent{State: "connected"})
	return nil
}

func (m *Manager) get(id string) (*term, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.terms[id]
	if !ok {
		return nil, errs.New(errs.CodeNotFound, "terminal not found")
	}
	return t, nil
}

func (m *Manager) remove(id string) {
	m.mu.Lock()
	delete(m.terms, id)
	m.mu.Unlock()
}

func (t *term) context() context.Context {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.ctx
}

func (t *term) setState(ev StateEvent) {
	t.mu.Lock()
	t.state = ev.State
	t.mu.Unlock()
	t.m.bus.Emit("term:state:"+t.id, ev)
}

// shellCommand builds the remote command (nil = plain login shell).
func (t *term) shellCommand() string {
	var b strings.Builder
	if cwd := strings.TrimSpace(t.opts.Cwd); cwd != "" && cwd != "~" {
		if strings.HasPrefix(cwd, "~/") {
			b.WriteString(`cd "$HOME"/` + shellq.Quote(strings.TrimPrefix(cwd, "~/")) + ` 2>/dev/null; `)
		} else {
			b.WriteString("cd " + shellq.Quote(cwd) + " 2>/dev/null; ")
		}
	}
	shell := `exec "${SHELL:-/bin/sh}" -l`
	switch t.opts.Persist {
	case "tmux":
		b.WriteString("if command -v tmux >/dev/null 2>&1; then exec tmux new-session -A -s " + shellq.Quote(t.pname) + "; else " + shell + "; fi")
	case "screen":
		b.WriteString("if command -v screen >/dev/null 2>&1; then exec screen -D -R -S " + shellq.Quote(t.pname) + "; else " + shell + "; fi")
	default:
		if b.Len() == 0 {
			return ""
		}
		b.WriteString(shell)
	}
	return b.String()
}

// connect opens a fresh session and starts the output pump.
func (t *term) connect(ctx context.Context) error {
	lease, err := t.m.conns.Acquire(ctx, t.server, conn.LaneTerminal)
	if err != nil {
		return err
	}
	s, err := lease.Client.NewSession()
	if err != nil {
		lease.Release()
		return errs.Classify(err)
	}
	t.mu.Lock()
	cols, rows := t.cols, t.rows
	t.mu.Unlock()
	modes := ssh.TerminalModes{
		ssh.ECHO:          1,
		ssh.TTY_OP_ISPEED: 115200,
		ssh.TTY_OP_OSPEED: 115200,
		ssh.IUTF8:         1,
	}
	if err := s.RequestPty(t.opts.TermType, rows, cols, modes); err != nil {
		s.Close()
		lease.Release()
		return errs.Classify(err)
	}
	_ = s.Setenv("LANG", "en_US.UTF-8")
	_ = s.Setenv("COLORTERM", "truecolor")
	stdin, err := s.StdinPipe()
	if err != nil {
		s.Close()
		lease.Release()
		return err
	}
	stdout, err := s.StdoutPipe()
	if err != nil {
		s.Close()
		lease.Release()
		return err
	}
	if cmd := t.shellCommand(); cmd != "" {
		err = s.Start(cmd)
	} else {
		err = s.Shell()
	}
	if err != nil {
		s.Close()
		lease.Release()
		return errs.Classify(err)
	}
	t.mu.Lock()
	t.lease = lease
	t.session = s
	t.stdin = stdin
	t.gen++
	gen := t.gen
	t.mu.Unlock()
	t.unacked.Store(0)
	// The input sequence deliberately continues across reconnects: keys typed
	// while disconnected were consumed (dropped) and are never replayed.

	go t.pump(gen, stdout)
	go t.supervise(gen, s, lease)
	return nil
}

// pump reads PTY output, coalesces it and emits base64 batches.
func (t *term) pump(gen int, r io.Reader) {
	ctx := t.context()
	chunks := make(chan []byte, chunkQueue)
	go func() {
		defer close(chunks)
		buf := make([]byte, readBufSize)
		for {
			for t.unacked.Load() > highWater {
				select {
				case <-t.ackCh:
				case <-ctx.Done():
					return
				case <-time.After(3 * time.Second):
					// The view may have been torn down without acking;
					// never deadlock the session on a missing ack.
					t.unacked.Store(highWater / 2)
				}
			}
			n, err := r.Read(buf)
			if n > 0 {
				c := make([]byte, n)
				copy(c, buf[:n])
				select {
				case chunks <- c:
				case <-ctx.Done():
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()
	event := "term:data:" + t.id
	batch := make([]byte, 0, maxBatch)
	flush := func() {
		if len(batch) == 0 {
			return
		}
		t.unacked.Add(int64(len(batch)))
		t.writeLog(batch)
		t.m.bus.Emit(event, base64.StdEncoding.EncodeToString(batch))
		batch = batch[:0]
	}
	for c := range chunks {
		batch = append(batch, c...)
		timer := time.NewTimer(batchWindow)
	gather:
		for len(batch) < maxBatch {
			select {
			case more, ok := <-chunks:
				if !ok {
					break gather
				}
				batch = append(batch, more...)
			case <-timer.C:
				break gather
			}
		}
		timer.Stop()
		flush()
	}
	flush()
}

// supervise waits for the session to end and decides whether to reconnect.
func (t *term) supervise(gen int, s *ssh.Session, lease *conn.Lease) {
	werr := s.Wait()
	client := lease.Client
	// Give the connection watcher a moment to notice a dead transport.
	select {
	case <-client.Done():
	case <-time.After(400 * time.Millisecond):
	}
	t.mu.Lock()
	current := t.gen == gen
	if current {
		t.session = nil
		t.stdin = nil
		t.lease = nil
	}
	t.mu.Unlock()
	s.Close()
	lease.Release()
	if !current || t.context().Err() != nil {
		return
	}
	if client.Alive() {
		code := 0
		var ee *ssh.ExitError
		if errors.As(werr, &ee) {
			code = ee.ExitStatus()
		}
		t.setState(StateEvent{State: "exited", ExitCode: code})
		return
	}
	reason := client.Err()
	if t.m.log != nil {
		t.m.log.Warn("terminal connection lost", "server", t.server, "term", t.id)
	}
	if !t.m.settings.Get().Network.AutoReconnect {
		t.setState(StateEvent{State: "disconnected", Error: wireErr(reason)})
		return
	}
	go t.reconnectLoop(reason)
}

func wireErr(err error) string {
	if err == nil {
		return ""
	}
	return errs.Wire(err).Error()
}

func permanent(err error) bool {
	switch errs.CodeOf(err) {
	case errs.CodeAuth, errs.CodeHostKeyMismatch, errs.CodeHostKeyRejected, errs.CodeNotFound, errs.CodeDecryptFailed, errs.CodeSecretMissing, errs.CodeCancelled:
		return true
	}
	return false
}

func (t *term) reconnectLoop(reason error) {
	lctx := t.context()
	st := t.m.settings.Get()
	eff := t.m.conns.Effective()
	maxAttempts := st.Network.ReconnectMaxAttempts
	b := retry.Backoff{Base: eff.ReconnectBase, Max: eff.ReconnectMax, Factor: 2}
	lastErr := reason
	for attempt := 1; maxAttempts == 0 || attempt <= maxAttempts; attempt++ {
		d := b.Delay(attempt)
		if attempt == 1 {
			d = d / 2
		}
		t.setState(StateEvent{State: "reconnecting", Attempt: attempt, MaxAttempts: maxAttempts, NextInMs: d.Milliseconds(), Error: wireErr(lastErr)})
		timer := time.NewTimer(d)
		select {
		case <-lctx.Done():
			timer.Stop()
			return
		case <-t.kick:
			timer.Stop()
		case <-timer.C:
		}
		t.setState(StateEvent{State: "connecting", Attempt: attempt, MaxAttempts: maxAttempts})
		cctx, cancel := context.WithTimeout(lctx, eff.ConnectTimeout+eff.AuthTimeout+2*time.Minute)
		err := t.connect(cctx)
		cancel()
		if err == nil {
			t.setState(StateEvent{State: "connected", Reconnected: true})
			return
		}
		if lctx.Err() != nil {
			return
		}
		lastErr = err
		if permanent(err) {
			t.setState(StateEvent{State: "failed", Error: wireErr(err)})
			return
		}
	}
	t.setState(StateEvent{State: "disconnected", Error: wireErr(lastErr)})
}

// Write sends input. seq orders writes that may arrive concurrently.
func (m *Manager) Write(id string, seq int64, data string) error {
	t, err := m.get(id)
	if err != nil {
		return err
	}
	m.ctl.MarkInteractive()
	t.inMu.Lock()
	defer t.inMu.Unlock()
	if seq < t.nextSeq {
		return nil // duplicate or stale after reconnect
	}
	t.pending[seq] = data
	if len(t.pending) > 4096 {
		// A gap that never fills; resynchronise instead of growing forever.
		t.nextSeq = seq
	}
	for {
		d, ok := t.pending[t.nextSeq]
		if !ok {
			break
		}
		delete(t.pending, t.nextSeq)
		t.nextSeq++
		t.mu.Lock()
		w := t.stdin
		t.mu.Unlock()
		if w == nil {
			continue // not connected: input is dropped, never replayed later
		}
		if _, err := io.WriteString(w, d); err != nil {
			return errs.Classify(err)
		}
	}
	return nil
}

// ResetInput realigns the input sequence (the frontend calls this after a
// reconnect so numbering restarts at zero on both sides).
func (m *Manager) ResetInput(id string) error {
	t, err := m.get(id)
	if err != nil {
		return err
	}
	t.inMu.Lock()
	t.nextSeq = 0
	t.pending = map[int64]string{}
	t.inMu.Unlock()
	return nil
}

// Ack acknowledges n bytes rendered by the frontend.
func (m *Manager) Ack(id string, n int64) {
	t, err := m.get(id)
	if err != nil {
		return
	}
	if v := t.unacked.Add(-n); v < 0 {
		t.unacked.Store(0)
	}
	select {
	case t.ackCh <- struct{}{}:
	default:
	}
}

func (m *Manager) Resize(id string, cols, rows int) error {
	t, err := m.get(id)
	if err != nil {
		return err
	}
	if cols < 2 || rows < 1 || cols > 1000 || rows > 500 {
		return nil
	}
	t.mu.Lock()
	t.cols, t.rows = cols, rows
	s := t.session
	t.mu.Unlock()
	if s != nil {
		return s.WindowChange(rows, cols)
	}
	return nil
}

// Reconnect forces an immediate reconnect attempt.
func (m *Manager) Reconnect(id string) error {
	t, err := m.get(id)
	if err != nil {
		return err
	}
	t.mu.Lock()
	state := t.state
	t.mu.Unlock()
	switch state {
	case "reconnecting":
		select {
		case t.kick <- struct{}{}:
		default:
		}
		return nil
	case "connected", "connecting":
		return nil
	}
	go t.reconnectLoop(nil)
	select {
	case t.kick <- struct{}{}:
	default:
	}
	return nil
}

// CancelReconnect stops the retry loop and leaves the tab disconnected.
func (m *Manager) CancelReconnect(id string) error {
	t, err := m.get(id)
	if err != nil {
		return err
	}
	// Recreate the lifetime context so loops stop but the tab stays.
	t.mu.Lock()
	oldCancel := t.cancel
	t.ctx, t.cancel = context.WithCancel(context.Background())
	t.mu.Unlock()
	oldCancel()
	t.setState(StateEvent{State: "disconnected"})
	return nil
}

// Close ends a terminal.
func (m *Manager) Close(id string) {
	t, err := m.get(id)
	if err != nil {
		return
	}
	m.remove(id)
	t.mu.Lock()
	cancel := t.cancel
	t.mu.Unlock()
	cancel()
	t.mu.Lock()
	s, l := t.session, t.lease
	t.session, t.stdin, t.lease = nil, nil, nil
	t.gen++
	t.mu.Unlock()
	if s != nil {
		s.Close()
	}
	if l != nil {
		l.Release()
	}
	t.stopLog()
	m.bus.Emit("term:state:"+id, StateEvent{State: "closed"})
}

// CloseServer closes every terminal of a server.
func (m *Manager) CloseServer(server int64) {
	m.mu.Lock()
	var ids []string
	for id, t := range m.terms {
		if t.server == server {
			ids = append(ids, id)
		}
	}
	m.mu.Unlock()
	for _, id := range ids {
		m.Close(id)
	}
}

func (m *Manager) CloseAll() {
	m.mu.Lock()
	var ids []string
	for id := range m.terms {
		ids = append(ids, id)
	}
	m.mu.Unlock()
	for _, id := range ids {
		m.Close(id)
	}
}

func (m *Manager) List() []Info {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []Info{}
	for _, t := range m.terms {
		t.mu.Lock()
		st := t.state
		t.mu.Unlock()
		t.logMu.Lock()
		logging := t.logFile != nil
		t.logMu.Unlock()
		out = append(out, Info{ID: t.id, ServerID: t.server, State: st, Persist: t.opts.Persist, Logging: logging})
	}
	return out
}

// ActiveCount returns how many terminals are open for server.
func (m *Manager) ActiveCount(server int64) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, t := range m.terms {
		if t.server == server {
			n++
		}
	}
	return n
}

// Session logging (optional, output only; typed input is never recorded).

var ansiRe = regexp.MustCompile(`\x1b\[[0-9;?<=>!]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(\x07|\x1b\\)|\x1b[()][A-Za-z0-9]|\x1b[=>78DEHMNOZc]`)

func (m *Manager) StartLog(id, path string) error {
	t, err := m.get(id)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return errs.Classify(err)
	}
	t.logMu.Lock()
	if t.logFile != nil {
		t.logFile.Close()
	}
	t.logFile = f
	t.logMu.Unlock()
	return nil
}

func (m *Manager) StopLog(id string) error {
	t, err := m.get(id)
	if err != nil {
		return err
	}
	t.stopLog()
	return nil
}

func (t *term) stopLog() {
	t.logMu.Lock()
	if t.logFile != nil {
		t.logFile.Close()
		t.logFile = nil
	}
	t.logMu.Unlock()
}

func (t *term) writeLog(b []byte) {
	t.logMu.Lock()
	defer t.logMu.Unlock()
	if t.logFile == nil {
		return
	}
	clean := ansiRe.ReplaceAll(b, nil)
	clean = []byte(strings.ReplaceAll(string(clean), "\r\n", "\n"))
	if _, err := t.logFile.Write(clean); err != nil {
		t.logFile.Close()
		t.logFile = nil
	}
}
