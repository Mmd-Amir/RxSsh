package sshx

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/crypto/ssh"

	"rxssh/internal/errs"
)

// Client wraps an established SSH connection with liveness tracking.
type Client struct {
	*ssh.Client
	ServerID int64
	Lane     string
	Latency  time.Duration // handshake + auth time

	conn    net.Conn
	jump    *Client
	done    chan struct{}
	once    sync.Once
	errMu   sync.Mutex
	err     error
	rttNano atomic.Int64
	missed  atomic.Int32
}

func newClient(c *ssh.Client, conn net.Conn, serverID int64, lane string) *Client {
	cl := &Client{Client: c, conn: conn, ServerID: serverID, Lane: lane, done: make(chan struct{})}
	go func() {
		err := c.Wait()
		cl.markDead(err)
	}()
	return cl
}

func (c *Client) markDead(err error) {
	c.once.Do(func() {
		c.errMu.Lock()
		if err == nil {
			err = errs.New(errs.CodeConnectionLost, "connection closed")
		}
		c.err = err
		c.errMu.Unlock()
		close(c.done)
		_ = c.Client.Close()
		if c.jump != nil {
			_ = c.jump.Close()
		}
	})
}

// Done is closed when the connection is gone.
func (c *Client) Done() <-chan struct{} { return c.done }

// Alive reports whether the connection is still usable.
func (c *Client) Alive() bool {
	select {
	case <-c.done:
		return false
	default:
		return true
	}
}

// Err returns why the connection ended.
func (c *Client) Err() error {
	c.errMu.Lock()
	defer c.errMu.Unlock()
	return c.err
}

// Close tears the connection down (and its jump chain).
func (c *Client) Close() error {
	c.markDead(errs.New(errs.CodeCancelled, "closed"))
	return nil
}

// RTT returns the last measured keepalive round-trip time.
func (c *Client) RTT() time.Duration { return time.Duration(c.rttNano.Load()) }

// Ping sends an SSH-level keepalive request and measures the round trip.
// OpenSSH answers keepalive@openssh.com with a failure reply, which still
// proves the peer is alive.
func (c *Client) Ping(ctx context.Context, timeout time.Duration) (time.Duration, error) {
	type res struct {
		d   time.Duration
		err error
	}
	ch := make(chan res, 1)
	start := time.Now()
	go func() {
		_, _, err := c.SendRequest("keepalive@openssh.com", true, nil)
		ch <- res{time.Since(start), err}
	}()
	t := time.NewTimer(timeout)
	defer t.Stop()
	select {
	case r := <-ch:
		if r.err != nil {
			return 0, r.err
		}
		c.rttNano.Store(int64(r.d))
		return r.d, nil
	case <-t.C:
		return 0, errs.New(errs.CodeTimeout, "keepalive timeout")
	case <-ctx.Done():
		return 0, ctx.Err()
	case <-c.done:
		return 0, c.Err()
	}
}

// KeepAliveOptions controls the SSH-level keepalive loop.
type KeepAliveOptions struct {
	Interval time.Duration
	MaxMiss  int
	// Timeout for a single reply; defaults to max(15s, interval).
	Timeout  time.Duration
	OnRTT    func(time.Duration)
	OnMiss   func(missed int)
	Interval2 func() (time.Duration, int) // live settings lookup (optional)
}

// StartKeepAlive sends keepalives until the client dies. A connection is
// declared dead only after MaxMiss consecutive unanswered requests, so a
// slow, saturated upload never kills a session on its own.
func (c *Client) StartKeepAlive(opt KeepAliveOptions) {
	go func() {
		for {
			interval, maxMiss := opt.Interval, opt.MaxMiss
			if opt.Interval2 != nil {
				interval, maxMiss = opt.Interval2()
			}
			if interval <= 0 {
				interval = 30 * time.Second
			}
			if maxMiss <= 0 {
				maxMiss = 4
			}
			t := time.NewTimer(interval)
			select {
			case <-c.done:
				t.Stop()
				return
			case <-t.C:
			}
			timeout := opt.Timeout
			if timeout <= 0 {
				timeout = interval
				if timeout < 15*time.Second {
					timeout = 15 * time.Second
				}
				if rtt := c.RTT(); rtt*6 > timeout {
					timeout = rtt * 6
				}
			}
			d, err := c.Ping(context.Background(), timeout)
			if err != nil {
				if !c.Alive() {
					return
				}
				n := int(c.missed.Add(1))
				if opt.OnMiss != nil {
					opt.OnMiss(n)
				}
				if n >= maxMiss {
					c.markDead(errs.New(errs.CodeConnectionLost, fmt.Sprintf("no keepalive reply after %d attempts", n)))
					return
				}
				continue
			}
			c.missed.Store(0)
			if opt.OnRTT != nil {
				opt.OnRTT(d)
			}
		}
	}()
}

// DialOptions are per-dial network parameters.
type DialOptions struct {
	Lane           string
	ConnectTimeout time.Duration
	AuthTimeout    time.Duration
	TCPKeepAlive   time.Duration
	SendBuffer     int // limits local socket buffering (bufferbloat); 0 = OS default
}

// Dialer creates authenticated SSH clients.
type Dialer struct {
	hosts    HostKeyStore
	prompter Prompter
	saver    SecretSaver
	gate     *hostKeyGate
	log      *slog.Logger
}

func NewDialer(hosts HostKeyStore, prompter Prompter, saver SecretSaver, log *slog.Logger) *Dialer {
	return &Dialer{hosts: hosts, prompter: prompter, saver: saver, gate: newHostKeyGate(), log: log}
}

// ForgetHost clears session-only host key acceptances.
func (d *Dialer) ForgetHost(host string, port int) { d.gate.Forget(host, port) }

// Dial connects to t, through t.Jump if set. ctx bounds the whole attempt,
// including user prompts.
func (d *Dialer) Dial(ctx context.Context, t *Target, opt DialOptions) (*Client, error) {
	start := time.Now()
	var jump *Client
	var raw net.Conn
	var err error
	addr := net.JoinHostPort(t.Host, strconv.Itoa(t.Port))

	if t.Jump != nil {
		jopt := opt
		jopt.Lane = opt.Lane + "/jump"
		jump, err = d.Dial(ctx, t.Jump, jopt)
		if err != nil {
			return nil, fmt.Errorf("jump host %s: %w", t.Jump.Host, err)
		}
		type dres struct {
			c   net.Conn
			err error
		}
		ch := make(chan dres, 1)
		go func() {
			c, e := jump.Dial("tcp", addr)
			ch <- dres{c, e}
		}()
		select {
		case r := <-ch:
			raw, err = r.c, r.err
		case <-time.After(opt.ConnectTimeout):
			err = errs.New(errs.CodeTimeout, "connect through jump host timed out")
		case <-ctx.Done():
			err = ctx.Err()
		}
		if err != nil {
			jump.Close()
			return nil, errs.Classify(err)
		}
	} else {
		nd := net.Dialer{
			Timeout: opt.ConnectTimeout,
			KeepAliveConfig: net.KeepAliveConfig{
				Enable:   true,
				Idle:     opt.TCPKeepAlive,
				Interval: opt.TCPKeepAlive / 3,
				Count:    9,
			},
		}
		raw, err = nd.DialContext(ctx, "tcp", addr)
		if err != nil {
			return nil, errs.Classify(err)
		}
		if tc, ok := raw.(*net.TCPConn); ok {
			_ = tc.SetNoDelay(true)
			if opt.SendBuffer > 0 {
				_ = tc.SetWriteBuffer(opt.SendBuffer)
			}
		}
	}

	auth, cleanup, err := d.buildAuth(ctx, t)
	if err != nil {
		raw.Close()
		if jump != nil {
			jump.Close()
		}
		return nil, err
	}
	defer cleanup()

	known, _ := d.hosts.Lookup(t.Host, t.Port)
	cfg := &ssh.ClientConfig{
		User:              t.User,
		Auth:              auth,
		HostKeyCallback:   d.hostKeyCallback(ctx, t),
		HostKeyAlgorithms: hostKeyAlgorithmsFor(known),
		ClientVersion:     "SSH-2.0-RXSSH_1.0",
		Timeout:           opt.ConnectTimeout,
	}

	// The handshake can block on user prompts (host key, passwords); the
	// deadline covers the network part, the context covers everything.
	handshakeDone := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			raw.Close()
		case <-handshakeDone:
		}
	}()
	_ = raw.SetDeadline(time.Now().Add(opt.AuthTimeout + 5*time.Minute))
	sc, chans, reqs, err := ssh.NewClientConn(&promptAwareConn{Conn: raw}, addr, cfg)
	close(handshakeDone)
	if err != nil {
		raw.Close()
		if jump != nil {
			jump.Close()
		}
		if ctx.Err() != nil {
			return nil, errs.Wrap(errs.CodeCancelled, ctx.Err())
		}
		var e *errs.Error
		if errors.As(err, &e) {
			return nil, e
		}
		return nil, errs.Classify(err)
	}
	_ = raw.SetDeadline(time.Time{})
	cl := newClient(ssh.NewClient(sc, chans, reqs), raw, t.ServerID, opt.Lane)
	cl.jump = jump
	cl.Latency = time.Since(start)
	if d.log != nil {
		d.log.Info("ssh connected", "server", t.ServerID, "lane", opt.Lane, "host", t.Host, "ms", cl.Latency.Milliseconds())
	}
	return cl, nil
}

// promptAwareConn exists so the handshake deadline can be tuned in one
// place; it is a plain passthrough today.
type promptAwareConn struct{ net.Conn }

// ProbeTCP measures TCP connect latency (a "ping" that works without
// administrator rights on Windows, unlike ICMP).
func ProbeTCP(ctx context.Context, host string, port int, timeout time.Duration) (time.Duration, error) {
	nd := net.Dialer{Timeout: timeout}
	start := time.Now()
	c, err := nd.DialContext(ctx, "tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return 0, errs.Classify(err)
	}
	d := time.Since(start)
	c.Close()
	return d, nil
}
