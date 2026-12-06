package app

import (
	"context"
	"io"
	"os"
	"sync"
	"time"

	"rxssh/internal/archive"
	"rxssh/internal/core"
	"rxssh/internal/editor"
	"rxssh/internal/errs"
	"rxssh/internal/localfs"
	"rxssh/internal/monitor"
	"rxssh/internal/remotefs"
	"rxssh/internal/services"
	"rxssh/internal/terminal"
	"rxssh/internal/transfer"
	"rxssh/internal/tunnel"
)

func readFileLimited(p string, max int64) ([]byte, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, max))
}

// ---------------------------------------------------------------- Terminal

type Terminal struct{ c *core.Core }

func NewTerminal(c *core.Core) *Terminal { return &Terminal{c: c} }

func (t *Terminal) Open(id string, serverID int64, opts terminal.OpenOptions) error {
	ctx, cancel := context.WithTimeout(t.c.Ctx(), 10*time.Minute)
	defer cancel()
	return wire(t.c.Terms.Open(ctx, id, serverID, opts))
}

func (t *Terminal) Write(id string, seq int64, data string) error {
	return wire(t.c.Terms.Write(id, seq, data))
}

func (t *Terminal) Ack(id string, n int64) { t.c.Terms.Ack(id, n) }

func (t *Terminal) Resize(id string, cols, rows int) error {
	return wire(t.c.Terms.Resize(id, cols, rows))
}

func (t *Terminal) Close(id string) { t.c.Terms.Close(id) }

func (t *Terminal) Reconnect(id string) error { return wire(t.c.Terms.Reconnect(id)) }

func (t *Terminal) CancelReconnect(id string) error { return wire(t.c.Terms.CancelReconnect(id)) }

func (t *Terminal) ResetInput(id string) error { return wire(t.c.Terms.ResetInput(id)) }

func (t *Terminal) StartLog(id, path string) error { return wire(t.c.Terms.StartLog(id, path)) }

func (t *Terminal) StopLog(id string) error { return wire(t.c.Terms.StopLog(id)) }

func (t *Terminal) List() []terminal.Info { return t.c.Terms.List() }

// ---------------------------------------------------------------- Files

type Files struct {
	c *core.Core

	opsMu sync.Mutex
	ops   map[string]*fileOp // running background operations (fileops.go)
}

func NewFiles(c *core.Core) *Files { return &Files{c: c, ops: map[string]*fileOp{}} }

func (f *Files) ctx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(f.c.Ctx(), 30*time.Minute)
}

func (f *Files) Home(server int64) (string, error) {
	ctx, cancel := f.ctx()
	defer cancel()
	h, err := f.c.FS.Home(ctx, server)
	return h, wire(err)
}

func (f *Files) List(server int64, dir string, showHidden bool) (remotefs.Listing, error) {
	ctx, cancel := f.ctx()
	defer cancel()
	out, err := f.c.FS.List(ctx, server, dir, showHidden)
	return out, wire(err)
}

// CompleteDirs lists folder names in dir for the address-bar autocomplete.
func (f *Files) CompleteDirs(server int64, dir string, showHidden bool) ([]string, error) {
	ctx, cancel := f.ctx()
	defer cancel()
	out, err := f.c.FS.CompleteDirs(ctx, server, dir, showHidden)
	return out, wire(err)
}

func (f *Files) Stat(server int64, p string) (remotefs.Entry, error) {
	ctx, cancel := f.ctx()
	defer cancel()
	out, err := f.c.FS.Stat(ctx, server, p)
	return out, wire(err)
}

func (f *Files) Exists(server int64, paths []string) (map[string]bool, error) {
	ctx, cancel := f.ctx()
	defer cancel()
	out, err := f.c.FS.Exists(ctx, server, paths)
	return out, wire(err)
}

func (f *Files) Mkdir(server int64, parent, name string) (string, error) {
	ctx, cancel := f.ctx()
	defer cancel()
	out, err := f.c.FS.Mkdir(ctx, server, parent, name)
	return out, wire(err)
}

func (f *Files) CreateFile(server int64, parent, name string) (string, error) {
	ctx, cancel := f.ctx()
	defer cancel()
	out, err := f.c.FS.CreateFile(ctx, server, parent, name)
	return out, wire(err)
}

func (f *Files) Rename(server int64, p, newName string) (string, error) {
	ctx, cancel := f.ctx()
	defer cancel()
	out, err := f.c.FS.Rename(ctx, server, p, newName)
	return out, wire(err)
}

func (f *Files) Delete(server int64, paths []string, recursive bool) []remotefs.ItemResult {
	ctx, cancel := f.ctx()
	defer cancel()
	return f.c.FS.Delete(ctx, server, paths, recursive)
}

func (f *Files) Copy(server int64, paths []string, destDir, policy string) []remotefs.ItemResult {
	ctx, cancel := f.ctx()
	defer cancel()
	return f.c.FS.Copy(ctx, server, paths, destDir, policy)
}

func (f *Files) Move(server int64, paths []string, destDir, policy string) []remotefs.ItemResult {
	ctx, cancel := f.ctx()
	defer cancel()
	return f.c.FS.Move(ctx, server, paths, destDir, policy)
}

func (f *Files) Chmod(server int64, paths []string, mode string, recursive bool) []remotefs.ItemResult {
	ctx, cancel := f.ctx()
	defer cancel()
	return f.c.FS.Chmod(ctx, server, paths, mode, recursive)
}

func (f *Files) Chown(server int64, paths []string, owner string, recursive bool) []remotefs.ItemResult {
	ctx, cancel := f.ctx()
	defer cancel()
	return f.c.FS.Chown(ctx, server, paths, owner, recursive)
}

func (f *Files) Symlink(server int64, target, linkPath string) error {
	ctx, cancel := f.ctx()
	defer cancel()
	return wire(f.c.FS.Symlink(ctx, server, target, linkPath))
}

func (f *Files) DirSize(server int64, p string) (int64, error) {
	ctx, cancel := f.ctx()
	defer cancel()
	n, err := f.c.FS.DirSize(ctx, server, p)
	return n, wire(err)
}

func (f *Files) Search(server int64, root, pattern string, recursive bool) ([]remotefs.SearchHit, error) {
	ctx, cancel := f.ctx()
	defer cancel()
	out, err := f.c.FS.Search(ctx, server, root, pattern, recursive, 2000)
	return out, wire(err)
}

func (f *Files) Properties(server int64, p string) (remotefs.Properties, error) {
	ctx, cancel := f.ctx()
	defer cancel()
	out, err := f.c.FS.Properties(ctx, server, p)
	return out, wire(err)
}

func (f *Files) Bookmarks(server int64) ([]remotefs.Bookmark, error) {
	out, err := f.c.FS.Bookmarks(f.c.Ctx(), server)
	return out, wire(err)
}

func (f *Files) AddBookmark(server int64, p, name string) error {
	return wire(f.c.FS.AddBookmark(f.c.Ctx(), server, p, name))
}

func (f *Files) RemoveBookmark(id int64) error { return wire(f.c.FS.RemoveBookmark(f.c.Ctx(), id)) }

func (f *Files) PathHistory(server int64) ([]string, error) {
	out, err := f.c.FS.PathHistory(f.c.Ctx(), server, 40)
	return out, wire(err)
}

// ---------------------------------------------------------------- Transfers

type Transfers struct{ c *core.Core }

func NewTransfers(c *core.Core) *Transfers { return &Transfers{c: c} }

func (t *Transfers) List() ([]transfer.Item, error) {
	out, err := t.c.Transfers.List(t.c.Ctx())
	return out, wire(err)
}

func (t *Transfers) Upload(server int64, localPaths []string, remoteDir string, opts transfer.EnqueueOptions) (transfer.EnqueueResult, error) {
	ctx, cancel := context.WithTimeout(t.c.Ctx(), 30*time.Minute)
	defer cancel()
	out, err := t.c.Transfers.EnqueueUpload(ctx, server, localPaths, remoteDir, opts)
	return out, wire(err)
}

func (t *Transfers) Download(server int64, remotePaths []string, localDir string, opts transfer.EnqueueOptions) (transfer.EnqueueResult, error) {
	if localDir == "" {
		localDir = t.DefaultDownloadDir()
	}
	ctx, cancel := context.WithTimeout(t.c.Ctx(), 30*time.Minute)
	defer cancel()
	out, err := t.c.Transfers.EnqueueDownload(ctx, server, remotePaths, localDir, opts)
	return out, wire(err)
}

func (t *Transfers) Relay(srcServer int64, remotePaths []string, dstServer int64, dstDir string, opts transfer.EnqueueOptions) (transfer.EnqueueResult, error) {
	ctx, cancel := context.WithTimeout(t.c.Ctx(), 30*time.Minute)
	defer cancel()
	out, err := t.c.Transfers.EnqueueRelay(ctx, srcServer, remotePaths, dstServer, dstDir, opts)
	return out, wire(err)
}

func (t *Transfers) DefaultDownloadDir() string {
	if d := t.c.Settings.Get().Transfer.DefaultDownloadDir; d != "" {
		return d
	}
	if home, err := os.UserHomeDir(); err == nil {
		return home + string(os.PathSeparator) + "Downloads"
	}
	return t.c.Paths.Root
}

func (t *Transfers) Pause(id int64) error  { return wire(t.c.Transfers.Pause(t.c.Ctx(), id)) }
func (t *Transfers) Resume(id int64) error { return wire(t.c.Transfers.Resume(t.c.Ctx(), id)) }
func (t *Transfers) Cancel(id int64) error { return wire(t.c.Transfers.Cancel(t.c.Ctx(), id)) }
func (t *Transfers) Retry(id int64) error  { return wire(t.c.Transfers.Retry(t.c.Ctx(), id)) }
func (t *Transfers) Remove(id int64) error { return wire(t.c.Transfers.Remove(t.c.Ctx(), id)) }

func (t *Transfers) RestartFromZero(id int64) error {
	return wire(t.c.Transfers.RestartFromZero(t.c.Ctx(), id))
}

func (t *Transfers) SetPriority(id int64, p int) error {
	return wire(t.c.Transfers.SetPriority(t.c.Ctx(), id, p))
}

func (t *Transfers) PauseAll() error      { return wire(t.c.Transfers.PauseAll(t.c.Ctx())) }
func (t *Transfers) ResumeAll() error     { return wire(t.c.Transfers.ResumeAll(t.c.Ctx())) }
func (t *Transfers) ClearFinished() error { return wire(t.c.Transfers.ClearFinished(t.c.Ctx())) }

// RevealLocal shows a downloaded file in Explorer.
func (t *Transfers) RevealLocal(p string) error { return wire(localfs.Reveal(p)) }

// ---------------------------------------------------------------- Archive

type Archive struct{ c *core.Core }

func NewArchive(c *core.Core) *Archive { return &Archive{c: c} }

func (a *Archive) Tools(server int64, refresh bool) (archive.Tools, error) {
	ctx, cancel := context.WithTimeout(a.c.Ctx(), 2*time.Minute)
	defer cancel()
	out, err := a.c.Archive.Tools(ctx, server, refresh)
	return out, wire(err)
}

// List returns the first entries of an archive for the extract dialog.
func (a *Archive) List(server int64, p string) (archive.Preview, error) {
	ctx, cancel := context.WithTimeout(a.c.Ctx(), 10*time.Minute)
	defer cancel()
	out, err := a.c.Archive.List(ctx, server, p)
	return out, wire(err)
}

// Extract starts a background job; validation, the disk-space check and the
// extraction itself report through "archive:progress".
func (a *Archive) Extract(req archive.ExtractRequest) (string, error) {
	ctx, cancel := context.WithTimeout(a.c.Ctx(), 2*time.Minute)
	defer cancel()
	id, err := a.c.Archive.Extract(ctx, req)
	return id, wire(err)
}

func (a *Archive) Compress(req archive.CompressRequest) (string, error) {
	ctx, cancel := context.WithTimeout(a.c.Ctx(), 2*time.Minute)
	defer cancel()
	id, err := a.c.Archive.Compress(ctx, req)
	return id, wire(err)
}

func (a *Archive) Cancel(jobID string) { a.c.Archive.Cancel(jobID) }

// ---------------------------------------------------------------- Editor

type Editor struct{ c *core.Core }

func NewEditor(c *core.Core) *Editor { return &Editor{c: c} }

func (e *Editor) Open(server int64, p string, force bool) (editor.Document, error) {
	ctx, cancel := context.WithTimeout(e.c.Ctx(), 15*time.Minute)
	defer cancel()
	out, err := e.c.Editor.Open(ctx, server, p, force)
	return out, wire(err)
}

func (e *Editor) Save(req editor.SaveRequest) (editor.SaveResult, error) {
	ctx, cancel := context.WithTimeout(e.c.Ctx(), 15*time.Minute)
	defer cancel()
	out, err := e.c.Editor.Save(ctx, req)
	return out, wire(err)
}

func (e *Editor) Preview(server int64, p string) (string, error) {
	ctx, cancel := context.WithTimeout(e.c.Ctx(), 15*time.Minute)
	defer cancel()
	out, err := e.c.Editor.Preview(ctx, server, p)
	return out, wire(err)
}

func (e *Editor) Stat(server int64, p string) (map[string]any, error) {
	ctx, cancel := context.WithTimeout(e.c.Ctx(), 2*time.Minute)
	defer cancel()
	out, err := e.c.Editor.Stat(ctx, server, p)
	return out, wire(err)
}

// ---------------------------------------------------------------- Monitor

type Monitor struct{ c *core.Core }

func NewMonitor(c *core.Core) *Monitor { return &Monitor{c: c} }

func (m *Monitor) Start(server int64)                    { m.c.Monitor.Start(server) }
func (m *Monitor) Stop(server int64)                     { m.c.Monitor.Stop(server) }
func (m *Monitor) Last(server int64) *monitor.Snapshot   { return m.c.Monitor.Last(server) }

func (m *Monitor) Processes(server int64) ([]monitor.Process, error) {
	out, err := m.c.Monitor.Processes(m.c.Ctx(), server)
	return out, wire(err)
}

func (m *Monitor) Kill(server int64, pid int, signal string) error {
	ctx, cancel := context.WithTimeout(m.c.Ctx(), time.Minute)
	defer cancel()
	return wire(m.c.Monitor.Kill(ctx, server, pid, signal))
}

// ---------------------------------------------------------------- Services

type Services struct{ c *core.Core }

func NewServices(c *core.Core) *Services { return &Services{c: c} }

func (s *Services) Available(server int64) (bool, error) {
	ctx, cancel := context.WithTimeout(s.c.Ctx(), 2*time.Minute)
	defer cancel()
	ok, err := s.c.Services.Available(ctx, server)
	return ok, wire(err)
}

func (s *Services) List(server int64) ([]services.Unit, error) {
	out, err := s.c.Services.List(s.c.Ctx(), server)
	return out, wire(err)
}

func (s *Services) Action(server int64, unit, action, sudoPassword string) (string, error) {
	out, err := s.c.Services.Action(s.c.Ctx(), server, unit, action, sudoPassword)
	return out, wire(err)
}

func (s *Services) Status(server int64, unit string) (string, error) {
	ctx, cancel := context.WithTimeout(s.c.Ctx(), 2*time.Minute)
	defer cancel()
	out, err := s.c.Services.Status(ctx, server, unit)
	return out, wire(err)
}

func (s *Services) Logs(server int64, unit string, lines int) (string, error) {
	ctx, cancel := context.WithTimeout(s.c.Ctx(), 3*time.Minute)
	defer cancel()
	out, err := s.c.Services.Logs(ctx, server, unit, lines)
	return out, wire(err)
}

func (s *Services) Follow(server int64, unit string) (string, error) {
	id, err := s.c.Services.Follow(server, unit)
	return id, wire(err)
}

func (s *Services) StopFollow(id string) { s.c.Services.StopFollow(id) }

// ---------------------------------------------------------------- Tunnels

type Tunnels struct{ c *core.Core }

func NewTunnels(c *core.Core) *Tunnels { return &Tunnels{c: c} }

func (t *Tunnels) List() ([]tunnel.Profile, error) {
	out, err := t.c.Tunnels.List(t.c.Ctx())
	return out, wire(err)
}

func (t *Tunnels) Save(p tunnel.Profile) (tunnel.Profile, error) {
	out, err := t.c.Tunnels.Save(t.c.Ctx(), p)
	return out, wire(err)
}

func (t *Tunnels) Delete(id int64) error { return wire(t.c.Tunnels.Delete(t.c.Ctx(), id)) }

func (t *Tunnels) Start(id int64) error {
	ctx, cancel := context.WithTimeout(t.c.Ctx(), 10*time.Minute)
	defer cancel()
	return wire(t.c.Tunnels.Start(ctx, id))
}

func (t *Tunnels) Stop(id int64) { t.c.Tunnels.Stop(id) }

func (t *Tunnels) Statuses() []tunnel.Status { return t.c.Tunnels.Statuses() }

func (t *Tunnels) CheckPort(host string, port int) error {
	if host == "" {
		host = "127.0.0.1"
	}
	if port < 1 || port > 65535 {
		return wire(errs.New(errs.CodeInvalid, "invalid port"))
	}
	return wire(tunnel.CheckPort(host, port))
}

// ---------------------------------------------------------------- Local files

type Local struct{ c *core.Core }

func NewLocal(c *core.Core) *Local { return &Local{c: c} }

func (l *Local) Home() string     { return localfs.Home() }
func (l *Local) Drives() []string { return localfs.Drives() }

func (l *Local) List(p string, showHidden bool) (localfs.Listing, error) {
	out, err := localfs.List(p, showHidden)
	if err == nil {
		l.c.FS.RecordLocalPath(l.c.Ctx(), out.Path)
	}
	return out, wire(err)
}

func (l *Local) Mkdir(parent, name string) (string, error) {
	out, err := localfs.Mkdir(parent, name)
	return out, wire(err)
}

func (l *Local) Rename(p, newName string) (string, error) {
	out, err := localfs.Rename(p, newName)
	return out, wire(err)
}

func (l *Local) Delete(paths []string) error { return wire(localfs.Delete(paths)) }
func (l *Local) Reveal(p string) error       { return wire(localfs.Reveal(p)) }
func (l *Local) Open(p string) error         { return wire(localfs.Open(p)) }
