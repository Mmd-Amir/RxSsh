// Package logger provides a size-rotated file logger with secret redaction.
package logger

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

const maxFileSize = 8 << 20 // 8 MiB per file

// Rotating is an io.Writer that rotates the active log file by size.
type Rotating struct {
	mu   sync.Mutex
	dir  string
	f    *os.File
	size int64
	keep int
}

func NewRotating(dir string, keepDays int) (*Rotating, error) {
	if keepDays <= 0 {
		keepDays = 7
	}
	r := &Rotating{dir: dir, keep: keepDays}
	if err := r.open(); err != nil {
		return nil, err
	}
	r.prune()
	return r, nil
}

func (r *Rotating) path() string { return filepath.Join(r.dir, "rxssh.log") }

func (r *Rotating) open() error {
	f, err := os.OpenFile(r.path(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return err
	}
	r.f, r.size = f, st.Size()
	return nil
}

func (r *Rotating) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.f == nil {
		return 0, os.ErrClosed
	}
	if r.size+int64(len(p)) > maxFileSize {
		r.f.Close()
		stamp := time.Now().Format("20060102-150405")
		_ = os.Rename(r.path(), filepath.Join(r.dir, "rxssh-"+stamp+".log"))
		if err := r.open(); err != nil {
			return 0, err
		}
		go r.prune()
	}
	n, err := r.f.Write(p)
	r.size += int64(n)
	return n, err
}

func (r *Rotating) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.f == nil {
		return nil
	}
	err := r.f.Close()
	r.f = nil
	return err
}

func (r *Rotating) prune() {
	entries, err := os.ReadDir(r.dir)
	if err != nil {
		return
	}
	cutoff := time.Now().AddDate(0, 0, -r.keep)
	var old []string
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, "rxssh-") || !strings.HasSuffix(name, ".log") {
			continue
		}
		info, err := e.Info()
		if err == nil && info.ModTime().Before(cutoff) {
			old = append(old, name)
		}
	}
	sort.Strings(old)
	for _, name := range old {
		_ = os.Remove(filepath.Join(r.dir, name))
	}
}

// Dir returns the folder holding log files.
func (r *Rotating) Dir() string { return r.dir }

var secretPattern = regexp.MustCompile(`(?i)(password|passphrase|secret|token|private[_-]?key)(["']?\s*[:=]\s*)("[^"]*"|'[^']*'|\S+)`)

// Redact masks anything that looks like a credential assignment.
func Redact(s string) string {
	return secretPattern.ReplaceAllString(s, "$1$2***")
}

type redactHandler struct{ inner slog.Handler }

func (h redactHandler) Enabled(ctx context.Context, l slog.Level) bool {
	return h.inner.Enabled(ctx, l)
}

func (h redactHandler) Handle(ctx context.Context, rec slog.Record) error {
	clean := slog.NewRecord(rec.Time, rec.Level, Redact(rec.Message), rec.PC)
	rec.Attrs(func(a slog.Attr) bool {
		clean.AddAttrs(redactAttr(a))
		return true
	})
	return h.inner.Handle(ctx, clean)
}

func redactAttr(a slog.Attr) slog.Attr {
	key := strings.ToLower(a.Key)
	if strings.Contains(key, "password") || strings.Contains(key, "passphrase") || strings.Contains(key, "secret") || strings.Contains(key, "privatekey") {
		return slog.String(a.Key, "***")
	}
	if a.Value.Kind() == slog.KindString {
		return slog.String(a.Key, Redact(a.Value.String()))
	}
	return a
}

func (h redactHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	out := make([]slog.Attr, 0, len(attrs))
	for _, a := range attrs {
		out = append(out, redactAttr(a))
	}
	return redactHandler{h.inner.WithAttrs(out)}
}

func (h redactHandler) WithGroup(name string) slog.Handler {
	return redactHandler{h.inner.WithGroup(name)}
}

// New creates the application logger. Level is one of debug, info, warn, error.
func New(dir string, level string, keepDays int) (*slog.Logger, *Rotating, error) {
	rot, err := NewRotating(dir, keepDays)
	if err != nil {
		return nil, nil, err
	}
	var lv slog.LevelVar
	lv.Set(ParseLevel(level))
	var w io.Writer = rot
	h := slog.NewTextHandler(w, &slog.HandlerOptions{Level: &lv})
	return slog.New(redactHandler{h}), rot, nil
}

func ParseLevel(s string) slog.Level {
	switch strings.ToLower(s) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// Tail returns the last n lines of the active log file.
func Tail(dir string, n int) (string, error) {
	data, err := os.ReadFile(filepath.Join(dir, "rxssh.log"))
	if err != nil {
		return "", err
	}
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n"), nil
}

// Clear deletes rotated log files and truncates the active one.
func (r *Rotating) Clear() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	entries, _ := os.ReadDir(r.dir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "rxssh-") {
			_ = os.Remove(filepath.Join(r.dir, e.Name()))
		}
	}
	if r.f != nil {
		if err := r.f.Truncate(0); err != nil {
			return fmt.Errorf("truncate log: %w", err)
		}
		if _, err := r.f.Seek(0, io.SeekStart); err != nil {
			return err
		}
		r.size = 0
	}
	return nil
}
