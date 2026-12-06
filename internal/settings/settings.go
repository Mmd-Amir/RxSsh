// Package settings is the settings manager. Settings are stored as one JSON
// document in SQLite, merged over defaults on load (so new fields get sane
// values), validated/clamped on save, and broadcast to subscribers.
package settings

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"rxssh/internal/db"
)

type Terminal struct {
	FontFamily         string  `json:"fontFamily"`
	FontSize           int     `json:"fontSize"`
	LineHeight         float64 `json:"lineHeight"`
	CursorStyle        string  `json:"cursorStyle"`
	CursorBlink        bool    `json:"cursorBlink"`
	Scrollback         int     `json:"scrollback"`
	ColorScheme        string  `json:"colorScheme"`
	CopyOnSelect       bool    `json:"copyOnSelect"`
	RightClickPaste    bool    `json:"rightClickPaste"`
	BracketedPaste     bool    `json:"bracketedPaste"`
	MultilinePasteWarn bool    `json:"multilinePasteWarn"`
	TermType           string  `json:"termType"`
	PersistSession     string  `json:"persistSession"`
	WebGL              bool    `json:"webgl"`
	Bell               bool    `json:"bell"`
}

type Editor struct {
	FontFamily   string `json:"fontFamily"`
	FontSize     int    `json:"fontSize"`
	WordWrap     bool   `json:"wordWrap"`
	BackupOnSave bool   `json:"backupOnSave"`
	MaxFileMB    int    `json:"maxFileMB"`
	Minimap      bool   `json:"minimap"`
}

type Network struct {
	ConnectTimeoutSec    int  `json:"connectTimeoutSec"`
	AuthTimeoutSec       int  `json:"authTimeoutSec"`
	KeepAliveSec         int  `json:"keepAliveSec"`
	KeepAliveMax         int  `json:"keepAliveMax"`
	TCPKeepAliveSec      int  `json:"tcpKeepAliveSec"`
	SFTPTimeoutSec       int  `json:"sftpTimeoutSec"`
	AutoReconnect        bool `json:"autoReconnect"`
	ReconnectMaxAttempts int  `json:"reconnectMaxAttempts"` // 0 = unlimited
	ReconnectBaseSec     int  `json:"reconnectBaseSec"`
	ReconnectMaxSec      int  `json:"reconnectMaxSec"`
	WeakMode             bool `json:"weakMode"`
	AdaptiveWeak         bool `json:"adaptiveWeak"`
	MaxConnsPerServer    int  `json:"maxConnsPerServer"`
	IdleCloseSec         int  `json:"idleCloseSec"`
}

type Transfer struct {
	UploadMode         string `json:"uploadMode"` // unlimited | fixed | smart
	UploadLimitKB      int    `json:"uploadLimitKB"`
	DownloadMode       string `json:"downloadMode"`
	DownloadLimitKB    int    `json:"downloadLimitKB"`
	MaxConcurrent      int    `json:"maxConcurrent"`
	ChunkKB            int    `json:"chunkKB"`
	PipelineDepth      int    `json:"pipelineDepth"`
	StallTimeoutSec    int    `json:"stallTimeoutSec"`
	VerifySHA256       bool   `json:"verifySha256"`
	AutoResumeOnStart  bool   `json:"autoResumeOnStart"`
	ReservePercent     int    `json:"reservePercent"`
	TerminalPriority   bool   `json:"terminalPriority"`
	DefaultDownloadDir string `json:"defaultDownloadDir"`
	ConflictPolicy     string `json:"conflictPolicy"` // ask | overwrite | rename | skip
	MaxRetries         int    `json:"maxRetries"`     // 0 = unlimited (temporary errors only)
	ResumeVerifyKB     int    `json:"resumeVerifyKB"`
}

type Monitor struct {
	IntervalSec     int  `json:"intervalSec"`
	WeakIntervalSec int  `json:"weakIntervalSec"`
	PauseInWeak     bool `json:"pauseInWeak"`
}

type Notifications struct {
	TransferComplete bool `json:"transferComplete"`
	TransferFailed   bool `json:"transferFailed"`
	Disconnect       bool `json:"disconnect"`
	Reconnect        bool `json:"reconnect"`
}

type Security struct {
	ConfirmDestructive bool `json:"confirmDestructive"`
	ConfirmDelete      bool `json:"confirmDelete"`
	ConfirmMultiline   bool `json:"confirmMultiline"`
}

type Logs struct {
	Level    string `json:"level"`
	KeepDays int    `json:"keepDays"`
}

type App struct {
	MinimizeToTray   bool `json:"minimizeToTray"`
	CloseToTray      bool `json:"closeToTray"`
	RestoreWorkspace bool `json:"restoreWorkspace"`
	ConfirmOnExit    bool `json:"confirmOnExit"`
	ShowHidden       bool `json:"showHidden"`
	SyncTerminalPath bool `json:"syncTerminalPath"`
}

type Settings struct {
	Language      string            `json:"language"`
	Theme         string            `json:"theme"`
	UIFont        string            `json:"uiFont"`
	UIFontSize    int               `json:"uiFontSize"`
	Terminal      Terminal          `json:"terminal"`
	Editor        Editor            `json:"editor"`
	Network       Network           `json:"network"`
	Transfer      Transfer          `json:"transfer"`
	Monitor       Monitor           `json:"monitor"`
	Notifications Notifications     `json:"notifications"`
	Security      Security          `json:"security"`
	Logs          Logs              `json:"logs"`
	App           App               `json:"app"`
	Shortcuts     map[string]string `json:"shortcuts"`
}

// Defaults returns factory settings.
func Defaults() Settings {
	return Settings{
		Language:   "fa",
		Theme:      "dark",
		UIFont:     "Vazirmatn",
		UIFontSize: 14,
		Terminal: Terminal{
			FontFamily:         "Cascadia Mono, Consolas, 'Courier New', monospace",
			FontSize:           14,
			LineHeight:         1.15,
			CursorStyle:        "block",
			CursorBlink:        true,
			Scrollback:         10000,
			ColorScheme:        "rx-dark",
			CopyOnSelect:       false,
			RightClickPaste:    false,
			BracketedPaste:     true,
			MultilinePasteWarn: true,
			TermType:           "xterm-256color",
			PersistSession:     "",
			WebGL:              true,
			Bell:               false,
		},
		Editor: Editor{
			FontFamily:   "Cascadia Mono, Consolas, 'Courier New', monospace",
			FontSize:     14,
			WordWrap:     false,
			BackupOnSave: false,
			MaxFileMB:    10,
			Minimap:      true,
		},
		Network: Network{
			ConnectTimeoutSec:    20,
			AuthTimeoutSec:       45,
			KeepAliveSec:         30,
			KeepAliveMax:         4,
			TCPKeepAliveSec:      30,
			SFTPTimeoutSec:       60,
			AutoReconnect:        true,
			ReconnectMaxAttempts: 0,
			ReconnectBaseSec:     2,
			ReconnectMaxSec:      60,
			WeakMode:             false,
			AdaptiveWeak:         true,
			MaxConnsPerServer:    6,
			IdleCloseSec:         180,
		},
		Transfer: Transfer{
			UploadMode:         "smart",
			UploadLimitKB:      512,
			DownloadMode:       "unlimited",
			DownloadLimitKB:    2048,
			MaxConcurrent:      2,
			ChunkKB:            256,
			PipelineDepth:      32,
			StallTimeoutSec:    90,
			VerifySHA256:       false,
			AutoResumeOnStart:  false,
			ReservePercent:     25,
			TerminalPriority:   true,
			DefaultDownloadDir: "",
			ConflictPolicy:     "ask",
			MaxRetries:         0,
			ResumeVerifyKB:     64,
		},
		Monitor: Monitor{IntervalSec: 3, WeakIntervalSec: 15, PauseInWeak: false},
		Notifications: Notifications{
			TransferComplete: true,
			TransferFailed:   true,
			Disconnect:       true,
			Reconnect:        true,
		},
		Security: Security{ConfirmDestructive: true, ConfirmDelete: true, ConfirmMultiline: true},
		Logs:     Logs{Level: "info", KeepDays: 14},
		App: App{
			MinimizeToTray:   false,
			CloseToTray:      false,
			RestoreWorkspace: true,
			ConfirmOnExit:    true,
			ShowHidden:       false,
			SyncTerminalPath: false,
		},
		Shortcuts: DefaultShortcuts(),
	}
}

// DefaultShortcuts lists the customizable application shortcuts.
func DefaultShortcuts() map[string]string {
	return map[string]string{
		"tab.new":         "Ctrl+T",
		"tab.close":       "Ctrl+W",
		"tab.next":        "Ctrl+Tab",
		"tab.prev":        "Ctrl+Shift+Tab",
		"term.copy":       "Ctrl+Shift+C",
		"term.paste":      "Ctrl+Shift+V",
		"term.find":       "Ctrl+Shift+F",
		"term.zoomIn":     "Ctrl+=",
		"term.zoomOut":    "Ctrl+-",
		"term.zoomReset":  "Ctrl+0",
		"term.clear":      "Ctrl+Shift+K",
		"editor.save":     "Ctrl+S",
		"files.refresh":   "Ctrl+R",
		"files.address":   "Ctrl+L",
		"files.rename":    "F2",
		"files.reload":    "F5",
		"files.delete":    "Delete",
		"files.selectAll": "Ctrl+A",
		"files.copy":      "Ctrl+C",
		"files.cut":       "Ctrl+X",
		"files.paste":     "Ctrl+V",
		"files.find":      "Ctrl+F",
		"app.sidebar":     "Ctrl+B",
		"app.fullscreen":  "F11",
		"app.commands":    "Ctrl+Shift+P",
	}
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func oneOf(v string, def string, allowed ...string) string {
	for _, a := range allowed {
		if v == a {
			return v
		}
	}
	return def
}

// Normalize clamps every value into its supported range.
func (s *Settings) Normalize() {
	d := Defaults()
	s.Language = oneOf(s.Language, "fa", "fa", "en")
	s.Theme = oneOf(s.Theme, "dark", "dark", "light", "system")
	if s.UIFont == "" {
		s.UIFont = d.UIFont
	}
	s.UIFontSize = clampInt(s.UIFontSize, 12, 20)

	t := &s.Terminal
	if t.FontFamily == "" {
		t.FontFamily = d.Terminal.FontFamily
	}
	t.FontSize = clampInt(t.FontSize, 8, 36)
	if t.LineHeight < 1 || t.LineHeight > 2 {
		t.LineHeight = d.Terminal.LineHeight
	}
	t.CursorStyle = oneOf(t.CursorStyle, "block", "block", "bar", "underline")
	t.Scrollback = clampInt(t.Scrollback, 500, 200000)
	if t.ColorScheme == "" {
		t.ColorScheme = d.Terminal.ColorScheme
	}
	t.TermType = oneOf(t.TermType, "xterm-256color", "xterm-256color", "xterm", "screen-256color", "tmux-256color", "vt100")
	t.PersistSession = oneOf(t.PersistSession, "", "", "tmux", "screen")

	e := &s.Editor
	if e.FontFamily == "" {
		e.FontFamily = d.Editor.FontFamily
	}
	e.FontSize = clampInt(e.FontSize, 8, 36)
	e.MaxFileMB = clampInt(e.MaxFileMB, 1, 100)

	n := &s.Network
	n.ConnectTimeoutSec = clampInt(n.ConnectTimeoutSec, 5, 300)
	n.AuthTimeoutSec = clampInt(n.AuthTimeoutSec, 10, 600)
	n.KeepAliveSec = clampInt(n.KeepAliveSec, 5, 600)
	n.KeepAliveMax = clampInt(n.KeepAliveMax, 1, 30)
	n.TCPKeepAliveSec = clampInt(n.TCPKeepAliveSec, 5, 600)
	n.SFTPTimeoutSec = clampInt(n.SFTPTimeoutSec, 10, 900)
	n.ReconnectMaxAttempts = clampInt(n.ReconnectMaxAttempts, 0, 1000)
	n.ReconnectBaseSec = clampInt(n.ReconnectBaseSec, 1, 60)
	n.ReconnectMaxSec = clampInt(n.ReconnectMaxSec, n.ReconnectBaseSec, 900)
	n.MaxConnsPerServer = clampInt(n.MaxConnsPerServer, 2, 16)
	n.IdleCloseSec = clampInt(n.IdleCloseSec, 30, 3600)

	tr := &s.Transfer
	tr.UploadMode = oneOf(tr.UploadMode, "smart", "unlimited", "fixed", "smart")
	tr.DownloadMode = oneOf(tr.DownloadMode, "unlimited", "unlimited", "fixed", "smart")
	tr.UploadLimitKB = clampInt(tr.UploadLimitKB, 8, 1<<20)
	tr.DownloadLimitKB = clampInt(tr.DownloadLimitKB, 8, 1<<20)
	tr.MaxConcurrent = clampInt(tr.MaxConcurrent, 1, 8)
	tr.ChunkKB = clampInt(tr.ChunkKB, 16, 4096)
	tr.PipelineDepth = clampInt(tr.PipelineDepth, 1, 128)
	tr.StallTimeoutSec = clampInt(tr.StallTimeoutSec, 20, 1800)
	tr.ReservePercent = clampInt(tr.ReservePercent, 0, 80)
	tr.ConflictPolicy = oneOf(tr.ConflictPolicy, "ask", "ask", "overwrite", "rename", "skip")
	tr.MaxRetries = clampInt(tr.MaxRetries, 0, 10000)
	tr.ResumeVerifyKB = clampInt(tr.ResumeVerifyKB, 0, 4096)

	s.Monitor.IntervalSec = clampInt(s.Monitor.IntervalSec, 1, 300)
	s.Monitor.WeakIntervalSec = clampInt(s.Monitor.WeakIntervalSec, 2, 900)

	s.Logs.Level = oneOf(s.Logs.Level, "info", "debug", "info", "warn", "error")
	s.Logs.KeepDays = clampInt(s.Logs.KeepDays, 1, 365)

	if s.Shortcuts == nil {
		s.Shortcuts = map[string]string{}
	}
	for k, v := range DefaultShortcuts() {
		if _, ok := s.Shortcuts[k]; !ok {
			s.Shortcuts[k] = v
		}
	}
}

// Effective describes runtime values after applying weak-internet mode.
type Effective struct {
	Weak             bool
	KeepAlive        time.Duration
	KeepAliveMax     int
	ConnectTimeout   time.Duration
	AuthTimeout      time.Duration
	SFTPTimeout      time.Duration
	StallTimeout     time.Duration
	MaxConcurrent    int
	ChunkSize        int
	PipelineDepth    int
	MonitorInterval  time.Duration
	MonitorPaused    bool
	ReconnectBase    time.Duration
	ReconnectMax     time.Duration
	TCPKeepAlive     time.Duration
	TransferSockBuf  int
}

// Effective computes the values the engine should use right now. weakActive
// is true when the user enabled weak mode or the adaptive detector did.
func (s Settings) Effective(weakActive bool) Effective {
	n, t := s.Network, s.Transfer
	e := Effective{
		Weak:            weakActive,
		KeepAlive:       time.Duration(n.KeepAliveSec) * time.Second,
		KeepAliveMax:    n.KeepAliveMax,
		ConnectTimeout:  time.Duration(n.ConnectTimeoutSec) * time.Second,
		AuthTimeout:     time.Duration(n.AuthTimeoutSec) * time.Second,
		SFTPTimeout:     time.Duration(n.SFTPTimeoutSec) * time.Second,
		StallTimeout:    time.Duration(t.StallTimeoutSec) * time.Second,
		MaxConcurrent:   t.MaxConcurrent,
		ChunkSize:       t.ChunkKB * 1024,
		PipelineDepth:   t.PipelineDepth,
		MonitorInterval: time.Duration(s.Monitor.IntervalSec) * time.Second,
		ReconnectBase:   time.Duration(n.ReconnectBaseSec) * time.Second,
		ReconnectMax:    time.Duration(n.ReconnectMaxSec) * time.Second,
		TCPKeepAlive:    time.Duration(n.TCPKeepAliveSec) * time.Second,
		TransferSockBuf: 512 * 1024,
	}
	if weakActive {
		// Tolerate long silences, keep fewer bytes in flight and fewer
		// parallel streams so the terminal keeps some uplink for itself.
		if e.KeepAliveMax < 6 {
			e.KeepAliveMax = 6
		}
		e.ConnectTimeout = maxDur(e.ConnectTimeout, 45*time.Second)
		e.AuthTimeout = maxDur(e.AuthTimeout, 90*time.Second)
		e.SFTPTimeout = maxDur(e.SFTPTimeout, 180*time.Second)
		e.StallTimeout = maxDur(e.StallTimeout, 180*time.Second)
		e.MaxConcurrent = 1
		if e.ChunkSize > 64*1024 {
			e.ChunkSize = 64 * 1024
		}
		if e.PipelineDepth > 4 {
			e.PipelineDepth = 4
		}
		e.MonitorInterval = time.Duration(s.Monitor.WeakIntervalSec) * time.Second
		e.MonitorPaused = s.Monitor.PauseInWeak
		e.ReconnectBase = maxDur(e.ReconnectBase, 3*time.Second)
		e.TransferSockBuf = 64 * 1024
	}
	return e
}

func maxDur(a, b time.Duration) time.Duration {
	if a > b {
		return a
	}
	return b
}

// Manager loads, saves and broadcasts settings.
type Manager struct {
	db   *db.DB
	mu   sync.RWMutex
	cur  Settings
	subs []func(Settings)
}

const settingsKey = "app"

func NewManager(d *db.DB) (*Manager, error) {
	m := &Manager{db: d, cur: Defaults()}
	var raw string
	err := d.QueryRow(`SELECT value FROM settings WHERE key = ?`, settingsKey).Scan(&raw)
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return nil, err
	default:
		s := Defaults()
		if jerr := json.Unmarshal([]byte(raw), &s); jerr == nil {
			s.Normalize()
			m.cur = s
		}
	}
	return m, nil
}

func (m *Manager) Get() Settings {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.cur
}

// Save validates and persists s, then notifies subscribers.
func (m *Manager) Save(s Settings) (Settings, error) {
	s.Normalize()
	b, err := json.Marshal(s)
	if err != nil {
		return s, err
	}
	if _, err := m.db.Exec(`INSERT INTO settings(key, value, updated_at) VALUES(?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`, settingsKey, string(b), db.Now()); err != nil {
		return s, err
	}
	m.mu.Lock()
	m.cur = s
	subs := append([]func(Settings){}, m.subs...)
	m.mu.Unlock()
	for _, fn := range subs {
		fn(s)
	}
	return s, nil
}

// Reset restores factory defaults (keeping nothing).
func (m *Manager) Reset() (Settings, error) { return m.Save(Defaults()) }

// Subscribe registers fn to be called after every save.
func (m *Manager) Subscribe(fn func(Settings)) {
	m.mu.Lock()
	m.subs = append(m.subs, fn)
	m.mu.Unlock()
}

// KV helpers for small UI documents such as the workspace layout.

func (m *Manager) GetKV(ctx context.Context, key string) (string, error) {
	var v string
	err := m.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, "kv:"+key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

func (m *Manager) SetKV(ctx context.Context, key, value string) error {
	_, err := m.db.ExecContext(ctx, `INSERT INTO settings(key, value, updated_at) VALUES(?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`, "kv:"+key, value, db.Now())
	return err
}
