// Package app holds the frontend bindings. Only the methods on these
// structs are reachable from the UI; each validates its input and returns
// classified errors (JSON with a stable code and the technical detail).
// There is deliberately no generic "run any command" binding.
package app

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"rxssh/internal/backup"
	"rxssh/internal/config"
	"rxssh/internal/core"
	"rxssh/internal/db"
	"rxssh/internal/errs"
	"rxssh/internal/logger"
	"rxssh/internal/settings"
	"rxssh/internal/winint"
)

func wire(err error) error { return errs.Wire(err) }

// App exposes application-level operations.
type App struct {
	c          *core.Core
	tray       *winint.Tray
	allowClose atomic.Bool
	trayMu     sync.Mutex
}

func NewApp(c *core.Core, trayIcon []byte) *App {
	a := &App{c: c}
	a.tray = winint.NewTray(trayIcon, a.showWindow, func() {
		a.allowClose.Store(true)
		if ctx := c.Bus.Context(); ctx != nil {
			wruntime.Quit(ctx)
		}
	})
	return a
}

func (a *App) wctx() context.Context { return a.c.Bus.Context() }

func (a *App) showWindow() {
	if ctx := a.wctx(); ctx != nil {
		wruntime.WindowShow(ctx)
		wruntime.WindowUnminimise(ctx)
	}
}

// Lifecycle hooks are kept on a separate, unbound type so the frontend can
// never call them.
type Lifecycle struct{ a *App }

func NewLifecycle(a *App) *Lifecycle { return &Lifecycle{a: a} }

func (l *Lifecycle) Startup(ctx context.Context) {
	l.a.c.Startup(ctx)
	l.a.syncTray(l.a.c.Settings.Get())
	l.a.c.Settings.Subscribe(l.a.syncTray)
}

func (l *Lifecycle) Shutdown(ctx context.Context) {
	l.a.tray.Disable()
	l.a.c.Shutdown()
}

// BeforeClose returns true to prevent closing.
func (l *Lifecycle) BeforeClose(ctx context.Context) bool {
	a := l.a
	if a.allowClose.Load() {
		return false
	}
	s := a.c.Settings.Get()
	if s.App.CloseToTray && a.tray.Running() {
		wruntime.WindowHide(ctx)
		return true
	}
	if n := a.c.Transfers.ActiveCount(); n > 0 && s.App.ConfirmOnExit {
		a.c.Bus.Emit("app:confirm-quit", map[string]any{"transfers": n})
		return true
	}
	return false
}

// SecondInstance focuses the existing window.
func (l *Lifecycle) SecondInstance() { l.a.showWindow() }

func (a *App) syncTray(s settings.Settings) {
	a.trayMu.Lock()
	defer a.trayMu.Unlock()
	if s.App.MinimizeToTray || s.App.CloseToTray {
		labels := winint.Labels{Tooltip: "RX SSH", Show: "نمایش RX SSH", Quit: "خروج"}
		if s.Language == "en" {
			labels = winint.Labels{Tooltip: "RX SSH", Show: "Show RX SSH", Quit: "Quit"}
		}
		a.tray.Enable(labels)
	}
}

// Bootstrap is everything the UI needs on load.
type Bootstrap struct {
	Version   string            `json:"version"`
	Settings  settings.Settings `json:"settings"`
	Paths     *config.Paths     `json:"paths"`
	Portable  bool              `json:"portable"`
	Platform  string            `json:"platform"`
	Weak      bool              `json:"weak"`
	Schema    int               `json:"schema"`
	Restored  bool              `json:"restored"`
	Workspace string            `json:"workspace"`
}

func (a *App) GetBootstrap() (Bootstrap, error) {
	ws, _ := a.c.Settings.GetKV(a.c.Ctx(), "workspace")
	return Bootstrap{
		Version: config.Version, Settings: a.c.Settings.Get(), Paths: a.c.Paths, Portable: a.c.Paths.Portable,
		Platform: runtime.GOOS, Weak: a.c.Conns.WeakActive(), Schema: db.SchemaVersion(), Restored: a.c.Restored, Workspace: ws,
	}, nil
}

func (a *App) SaveSettings(s settings.Settings) (settings.Settings, error) {
	out, err := a.c.Settings.Save(s)
	return out, wire(err)
}

func (a *App) ResetSettings() (settings.Settings, error) {
	out, err := a.c.Settings.Reset()
	return out, wire(err)
}

func (a *App) SaveWorkspace(doc string) error {
	if len(doc) > 2<<20 {
		return wire(errs.New(errs.CodeTooLarge, "workspace too large"))
	}
	return wire(a.c.Settings.SetKV(a.c.Ctx(), "workspace", doc))
}

// ResolvePrompt answers a host key / secret prompt. Empty payload cancels.
func (a *App) ResolvePrompt(id, payload string) { a.c.Prompts.Resolve(id, payload) }

// NetStats returns the bandwidth controller state.
func (a *App) NetStats() map[string]any {
	return map[string]any{"stats": a.c.Ctl.Snapshot(), "weak": a.c.Conns.WeakActive()}
}

// SetWeakMode toggles manual weak-internet mode.
func (a *App) SetWeakMode(on bool) (settings.Settings, error) {
	s := a.c.Settings.Get()
	s.Network.WeakMode = on
	out, err := a.c.Settings.Save(s)
	a.c.Bus.Emit("net:weak", map[string]any{"active": a.c.Conns.WeakActive(), "adaptive": false})
	return out, wire(err)
}

// Dialogs

type FileFilter struct {
	Name    string `json:"name"`
	Pattern string `json:"pattern"`
}

func toFilters(f []FileFilter) []wruntime.FileFilter {
	out := make([]wruntime.FileFilter, 0, len(f))
	for _, x := range f {
		out = append(out, wruntime.FileFilter{DisplayName: x.Name, Pattern: x.Pattern})
	}
	return out
}

func (a *App) PickFiles(title string) ([]string, error) {
	files, err := wruntime.OpenMultipleFilesDialog(a.wctx(), wruntime.OpenDialogOptions{Title: title})
	return files, wire(err)
}

func (a *App) PickFile(title string, filters []FileFilter) (string, error) {
	f, err := wruntime.OpenFileDialog(a.wctx(), wruntime.OpenDialogOptions{Title: title, Filters: toFilters(filters)})
	return f, wire(err)
}

func (a *App) PickFolder(title string) (string, error) {
	f, err := wruntime.OpenDirectoryDialog(a.wctx(), wruntime.OpenDialogOptions{Title: title, CanCreateDirectories: true})
	return f, wire(err)
}

// PickFolderFrom is PickFolder starting in start (when it is an existing folder).
func (a *App) PickFolderFrom(title, start string) (string, error) {
	opts := wruntime.OpenDialogOptions{Title: title, CanCreateDirectories: true}
	if start != "" && filepath.IsAbs(start) {
		if st, err := os.Stat(start); err == nil && st.IsDir() {
			opts.DefaultDirectory = start
		}
	}
	f, err := wruntime.OpenDirectoryDialog(a.wctx(), opts)
	return f, wire(err)
}

func (a *App) PickSaveFile(title, defaultName string, filters []FileFilter) (string, error) {
	f, err := wruntime.SaveFileDialog(a.wctx(), wruntime.SaveDialogOptions{Title: title, DefaultFilename: defaultName, Filters: toFilters(filters)})
	return f, wire(err)
}

// SaveTextFile writes text (terminal output export) to a user-picked path.
func (a *App) SaveTextFile(path, content string) error {
	if path == "" || !filepath.IsAbs(path) {
		return wire(errs.New(errs.CodeInvalid, "invalid path"))
	}
	return wire(os.WriteFile(path, []byte(content), 0o600))
}

// Window helpers

func (a *App) HideToTray() bool {
	if !a.tray.Running() {
		return false
	}
	wruntime.WindowHide(a.wctx())
	return true
}

// ConfirmQuit is called after the user accepted quitting with active transfers.
func (a *App) ConfirmQuit() {
	a.allowClose.Store(true)
	wruntime.Quit(a.wctx())
}

func (a *App) ActiveTransfers() int { return a.c.Transfers.ActiveCount() }

// Backup & restore

func (a *App) BackupCreate(path string) error {
	if path == "" {
		path = filepath.Join(a.c.Paths.Backups, "rxssh-backup-"+time.Now().Format("20060102-150405")+".db")
	}
	return wire(backup.Create(a.c.DB, path))
}

// BackupRestore stages a backup; it is applied on the next start.
func (a *App) BackupRestore(path string) error {
	return wire(backup.Stage(path, a.c.Paths.Root))
}

func (a *App) ExportSettings(path string) error {
	b, err := json.MarshalIndent(a.c.Settings.Get(), "", "  ")
	if err != nil {
		return wire(err)
	}
	return wire(os.WriteFile(path, b, 0o600))
}

func (a *App) ImportSettings(path string) (settings.Settings, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return settings.Settings{}, wire(err)
	}
	s := settings.Defaults()
	if err := json.Unmarshal(b, &s); err != nil {
		return settings.Settings{}, wire(errs.New(errs.CodeInvalid, "not a settings file"))
	}
	out, err := a.c.Settings.Save(s)
	return out, wire(err)
}

// Logs

func (a *App) LogsTail(lines int) (string, error) {
	if lines <= 0 || lines > 5000 {
		lines = 500
	}
	s, err := logger.Tail(a.c.Paths.Logs, lines)
	return s, wire(err)
}

func (a *App) LogsClear() error { return wire(a.c.LogFile.Clear()) }

func (a *App) OpenFolder(kind string) error {
	dir := a.c.Paths.Root
	switch kind {
	case "logs":
		dir = a.c.Paths.Logs
	case "backups":
		dir = a.c.Paths.Backups
	}
	if runtime.GOOS != "windows" {
		return nil
	}
	cmd := exec.Command("explorer.exe", dir)
	return wire(cmd.Start())
}
