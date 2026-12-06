// Package errs is the error handler: it classifies low-level failures into
// stable codes the UI translates, and separates temporary network failures
// (retry) from permanent ones (report to the user, never retry forever).
package errs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"strings"
	"syscall"
)

type Code string

const (
	CodeInternal          Code = "internal"
	CodeInvalid           Code = "invalid_input"
	CodeNetwork           Code = "network"
	CodeTimeout           Code = "timeout"
	CodeConnReset         Code = "connection_reset"
	CodeConnRefused       Code = "connection_refused"
	CodeHostUnreachable   Code = "host_unreachable"
	CodeDNS               Code = "dns"
	CodeStalled           Code = "stalled"
	CodeAuth              Code = "auth_failed"
	CodeHostKeyMismatch   Code = "host_key_mismatch"
	CodeHostKeyRejected   Code = "host_key_rejected"
	CodePermission        Code = "permission_denied"
	CodeNotFound          Code = "not_found"
	CodeExists            Code = "already_exists"
	CodeDiskFull          Code = "disk_full"
	CodeInsufficientSpace Code = "insufficient_space"
	CodeSourceChanged     Code = "source_changed"
	CodeResumeUnverified  Code = "resume_unverified"
	CodeVerifyFailed      Code = "verify_failed"
	CodeCancelled         Code = "cancelled"
	CodeToolMissing       Code = "tool_missing"
	CodeUnsupported       Code = "unsupported"
	CodeUnsafeArchive     Code = "unsafe_archive"
	CodeConflict          Code = "conflict"
	CodeNotConnected      Code = "not_connected"
	CodeTooLarge          Code = "too_large"
	CodePortInUse         Code = "port_in_use"
	CodeSudoRequired      Code = "sudo_required"
	CodeCommandFailed     Code = "command_failed"
	CodeVaultUnavailable  Code = "vault_unavailable"
	CodeSecretMissing     Code = "secret_missing"
	CodeBinaryFile        Code = "binary_file"
	CodeLimitReached      Code = "limit_reached"
	CodeDecryptFailed     Code = "decrypt_failed"
	CodeConnectionLost    Code = "connection_lost"
	CodeProtocol          Code = "protocol"
)

// Error is a classified error.
type Error struct {
	Code      Code              `json:"code"`
	Detail    string            `json:"detail,omitempty"`
	Params    map[string]string `json:"params,omitempty"`
	Temporary bool              `json:"temporary"`
	Err       error             `json:"-"`
}

func (e *Error) Error() string {
	if e.Detail != "" {
		return string(e.Code) + ": " + e.Detail
	}
	if e.Err != nil {
		return string(e.Code) + ": " + e.Err.Error()
	}
	return string(e.Code)
}

func (e *Error) Unwrap() error { return e.Err }

// New builds an error with a code and a technical detail.
func New(code Code, detail string) *Error {
	return &Error{Code: code, Detail: detail, Temporary: isTemporaryCode(code)}
}

func Newf(code Code, format string, a ...any) *Error {
	return New(code, fmt.Sprintf(format, a...))
}

// Wrap attaches a code to err.
func Wrap(code Code, err error) *Error {
	if err == nil {
		return nil
	}
	return &Error{Code: code, Err: err, Detail: err.Error(), Temporary: isTemporaryCode(code)}
}

// WithParam returns e with an added message parameter.
func (e *Error) WithParam(k, v string) *Error {
	if e.Params == nil {
		e.Params = map[string]string{}
	}
	e.Params[k] = v
	return e
}

func isTemporaryCode(c Code) bool {
	switch c {
	case CodeNetwork, CodeTimeout, CodeConnReset, CodeStalled, CodeHostUnreachable, CodeConnectionLost, CodeNotConnected, CodeConnRefused, CodeDNS:
		return true
	}
	return false
}

// Classify maps any error to an *Error with a stable code.
func Classify(err error) *Error {
	if err == nil {
		return nil
	}
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	msg := err.Error()
	lower := strings.ToLower(msg)
	mk := func(c Code) *Error { return &Error{Code: c, Err: err, Detail: msg, Temporary: isTemporaryCode(c)} }

	switch {
	case errors.Is(err, context.Canceled):
		return mk(CodeCancelled)
	case errors.Is(err, context.DeadlineExceeded):
		return mk(CodeTimeout)
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, os.ErrNotExist):
		return mk(CodeNotFound)
	case errors.Is(err, fs.ErrPermission):
		return mk(CodePermission)
	case errors.Is(err, fs.ErrExist):
		return mk(CodeExists)
	}

	// Disk full: local ENOSPC / Windows ERROR_DISK_FULL / remote messages.
	if errors.Is(err, syscall.Errno(28)) || errors.Is(err, syscall.Errno(112)) || errors.Is(err, syscall.Errno(39)) ||
		strings.Contains(lower, "no space left") || strings.Contains(lower, "disk full") || strings.Contains(lower, "quota exceeded") ||
		strings.Contains(lower, "ssh_fx_no_space") || strings.Contains(lower, "not enough space") {
		return mk(CodeDiskFull)
	}

	if strings.Contains(lower, "unable to authenticate") || strings.Contains(lower, "no supported methods remain") || strings.Contains(lower, "authentication failed") {
		return mk(CodeAuth)
	}
	if strings.Contains(lower, "permission denied") || strings.Contains(lower, "access denied") || strings.Contains(lower, "operation not permitted") || strings.Contains(lower, "ssh_fx_permission_denied") {
		return mk(CodePermission)
	}
	if strings.Contains(lower, "no such file") || strings.Contains(lower, "ssh_fx_no_such_file") || strings.Contains(lower, "file does not exist") {
		return mk(CodeNotFound)
	}

	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		if dnsErr.IsNotFound {
			return &Error{Code: CodeDNS, Err: err, Detail: msg, Temporary: false}
		}
		return mk(CodeDNS)
	}

	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, net.ErrClosed) || errors.Is(err, io.ErrClosedPipe) {
		return mk(CodeConnectionLost)
	}

	// Windows socket errors and POSIX errnos.
	var errno syscall.Errno
	if errors.As(err, &errno) {
		switch uintptr(errno) {
		case 10054, 104, 10053, 103: // WSAECONNRESET, ECONNRESET, WSAECONNABORTED, ECONNABORTED
			return mk(CodeConnReset)
		case 10061, 111: // connection refused
			return mk(CodeConnRefused)
		case 10060, 110: // timed out
			return mk(CodeTimeout)
		case 10051, 101, 10065, 113, 10050, 100: // network/host unreachable, network down
			return mk(CodeHostUnreachable)
		case 32, 232: // EPIPE, ERROR_NO_DATA (pipe closing)
			return mk(CodeConnReset)
		}
	}

	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return mk(CodeTimeout)
	}
	switch {
	case strings.Contains(lower, "connection reset"), strings.Contains(lower, "broken pipe"), strings.Contains(lower, "forcibly closed"), strings.Contains(lower, "connection aborted"):
		return mk(CodeConnReset)
	case strings.Contains(lower, "connection refused"), strings.Contains(lower, "actively refused"):
		return mk(CodeConnRefused)
	case strings.Contains(lower, "i/o timeout"), strings.Contains(lower, "timed out"), strings.Contains(lower, "timeout"):
		return mk(CodeTimeout)
	case strings.Contains(lower, "network is unreachable"), strings.Contains(lower, "no route to host"), strings.Contains(lower, "host is down"), strings.Contains(lower, "unreachable"):
		return mk(CodeHostUnreachable)
	case strings.Contains(lower, "connection lost"), strings.Contains(lower, "use of closed network connection"), strings.Contains(lower, "eof"):
		return mk(CodeConnectionLost)
	case strings.Contains(lower, "file exists"), strings.Contains(lower, "already exists"):
		return mk(CodeExists)
	}
	var opErr *net.OpError
	if errors.As(err, &opErr) {
		return mk(CodeNetwork)
	}
	return mk(CodeInternal)
}

// IsTemporary reports whether retrying may succeed.
func IsTemporary(err error) bool {
	c := Classify(err)
	return c != nil && c.Temporary
}

// CodeOf returns the code of err.
func CodeOf(err error) Code {
	if c := Classify(err); c != nil {
		return c.Code
	}
	return ""
}

// Wire converts an error into a JSON string so the frontend can show a
// translated message plus the raw technical detail.
func Wire(err error) error {
	if err == nil {
		return nil
	}
	c := Classify(err)
	b, merr := json.Marshal(c)
	if merr != nil {
		return err
	}
	return errors.New(string(b))
}

// Norm classifies err but keeps nil as a nil interface (returning a typed
// nil *Error as error would make callers see a non-nil error).
func Norm(err error) error {
	if err == nil {
		return nil
	}
	return Classify(err)
}
