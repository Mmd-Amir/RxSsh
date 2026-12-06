package sshx

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"strings"

	"golang.org/x/crypto/ssh"

	"rxssh/internal/errs"
)

// ExecResult is the outcome of a non-interactive remote command.
type ExecResult struct {
	Stdout   []byte
	Stderr   []byte
	ExitCode int
}

const maxExecOutput = 32 << 20

type limitedBuffer struct {
	bytes.Buffer
	max int
}

func (l *limitedBuffer) Write(p []byte) (int, error) {
	if l.Len()+len(p) > l.max {
		room := l.max - l.Len()
		if room > 0 {
			l.Buffer.Write(p[:room])
		}
		return len(p), nil
	}
	return l.Buffer.Write(p)
}

// Exec runs cmd (already safely quoted) without a PTY and collects output.
// Cancelling ctx closes the channel, which terminates the remote process
// (SIGPIPE/SIGHUP) and returns immediately.
func Exec(ctx context.Context, c *ssh.Client, cmd string, stdin io.Reader) (*ExecResult, error) {
	s, err := c.NewSession()
	if err != nil {
		return nil, errs.Classify(err)
	}
	defer s.Close()
	out := &limitedBuffer{max: maxExecOutput}
	er := &limitedBuffer{max: 1 << 20}
	s.Stdout = out
	s.Stderr = er
	if stdin != nil {
		s.Stdin = stdin
	}
	done := make(chan error, 1)
	if err := s.Start(cmd); err != nil {
		return nil, errs.Classify(err)
	}
	go func() { done <- s.Wait() }()
	select {
	case <-ctx.Done():
		_ = s.Signal(ssh.SIGKILL)
		_ = s.Close()
		return nil, ctx.Err()
	case err := <-done:
		res := &ExecResult{Stdout: out.Bytes(), Stderr: er.Bytes()}
		if err != nil {
			var ee *ssh.ExitError
			if errors.As(err, &ee) {
				res.ExitCode = ee.ExitStatus()
				return res, nil
			}
			var missing *ssh.ExitMissingError
			if errors.As(err, &missing) {
				res.ExitCode = -1
				return res, nil
			}
			return res, errs.Classify(err)
		}
		return res, nil
	}
}

// ExecStream runs cmd and calls onLine for every stdout/stderr line until the
// command exits or ctx is cancelled.
func ExecStream(ctx context.Context, c *ssh.Client, cmd string, stdin io.Reader, onLine func(stream string, line string)) (int, error) {
	s, err := c.NewSession()
	if err != nil {
		return -1, errs.Classify(err)
	}
	defer s.Close()
	stdout, err := s.StdoutPipe()
	if err != nil {
		return -1, err
	}
	stderr, err := s.StderrPipe()
	if err != nil {
		return -1, err
	}
	if stdin != nil {
		s.Stdin = stdin
	}
	if err := s.Start(cmd); err != nil {
		return -1, errs.Classify(err)
	}
	pump := func(r io.Reader, name string, done chan<- struct{}) {
		sc := bufio.NewScanner(r)
		sc.Buffer(make([]byte, 64*1024), 1024*1024)
		sc.Split(scanLinesCR)
		for sc.Scan() {
			onLine(name, sc.Text())
		}
		close(done)
	}
	d1, d2 := make(chan struct{}), make(chan struct{})
	go pump(stdout, "stdout", d1)
	go pump(stderr, "stderr", d2)
	waitCh := make(chan error, 1)
	go func() {
		<-d1
		<-d2
		waitCh <- s.Wait()
	}()
	select {
	case <-ctx.Done():
		_ = s.Signal(ssh.SIGTERM)
		_ = s.Close()
		return -1, ctx.Err()
	case err := <-waitCh:
		if err != nil {
			var ee *ssh.ExitError
			if errors.As(err, &ee) {
				return ee.ExitStatus(), nil
			}
			var missing *ssh.ExitMissingError
			if errors.As(err, &missing) {
				return -1, nil
			}
			return -1, errs.Classify(err)
		}
		return 0, nil
	}
}

// scanLinesCR splits on \n and on bare \r (progress output).
func scanLinesCR(data []byte, atEOF bool) (advance int, token []byte, err error) {
	if atEOF && len(data) == 0 {
		return 0, nil, nil
	}
	for i, b := range data {
		if b == '\n' {
			return i + 1, bytes.TrimRight(data[:i], "\r"), nil
		}
		if b == '\r' && i+1 < len(data) && data[i+1] != '\n' {
			return i + 1, data[:i], nil
		}
	}
	if atEOF {
		return len(data), data, nil
	}
	return 0, nil, nil
}

// Trim returns trimmed stdout as string.
func (r *ExecResult) Trim() string { return strings.TrimSpace(string(r.Stdout)) }
