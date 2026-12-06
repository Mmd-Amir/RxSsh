// Package remotefs is the remote file manager. Simple operations use the
// shared SFTP browse session; heavy ones (recursive delete/copy/chmod,
// search, folder size) run as safely-quoted commands on the ops lane so they
// never block browsing.
package remotefs

import (
	"context"
	"fmt"
	"io"
	"os"
	"path"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pkg/sftp"

	"rxssh/internal/conn"
	"rxssh/internal/db"
	"rxssh/internal/errs"
	"rxssh/internal/sftpx"
	"rxssh/internal/shellq"
	"rxssh/internal/sshx"
)

type Entry struct {
	Name       string `json:"name"`
	Path       string `json:"path"`
	Size       int64  `json:"size"`
	Mode       uint32 `json:"mode"`
	Perm       string `json:"perm"`
	ModeString string `json:"modeString"`
	IsDir      bool   `json:"isDir"`
	IsLink     bool   `json:"isLink"`
	LinkTarget string `json:"linkTarget,omitempty"`
	LinkBroken bool   `json:"linkBroken,omitempty"`
	ModTime    int64  `json:"modTime"`
	UID        uint32 `json:"uid"`
	GID        uint32 `json:"gid"`
	Owner      string `json:"owner"`
	Group      string `json:"group"`
	Hidden     bool   `json:"hidden"`
}

type Listing struct {
	Path      string  `json:"path"`
	Parent    string  `json:"parent"`
	Entries   []Entry `json:"entries"`
	Truncated bool    `json:"truncated"`
}

// ItemResult reports per-item failures of a multi-item operation.
type ItemResult struct {
	Path  string `json:"path"`
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
	Dest  string `json:"dest,omitempty"`
}

type FS struct {
	sftp  *sftpx.Manager
	conns *conn.Manager
	db    *db.DB

	idMu    sync.Mutex
	idCache map[int64]*idMap
}

type idMap struct {
	users  map[uint32]string
	groups map[uint32]string
	at     time.Time
}

func New(s *sftpx.Manager, c *conn.Manager, d *db.DB) *FS {
	return &FS{sftp: s, conns: c, db: d, idCache: map[int64]*idMap{}}
}

const maxEntries = 100000

func (f *FS) timeout() time.Duration { return f.conns.Effective().SFTPTimeout }

// Exec runs a command on the ops lane.
func (f *FS) Exec(ctx context.Context, server int64, cmd string) (*sshx.ExecResult, error) {
	lease, err := f.conns.Acquire(ctx, server, conn.LaneOps)
	if err != nil {
		return nil, err
	}
	defer lease.Release()
	return sshx.Exec(ctx, lease.Client.Client, cmd, nil)
}

func (f *FS) Home(ctx context.Context, server int64) (string, error) {
	return f.sftp.Home(ctx, server, f.timeout())
}

func permString(m os.FileMode) string {
	p := uint32(m.Perm())
	if m&os.ModeSetuid != 0 {
		p |= 0o4000
	}
	if m&os.ModeSetgid != 0 {
		p |= 0o2000
	}
	if m&os.ModeSticky != 0 {
		p |= 0o1000
	}
	return fmt.Sprintf("%04o", p)
}

func (f *FS) toEntry(server int64, dir string, fi os.FileInfo, ids *idMap) Entry {
	e := Entry{
		Name:       fi.Name(),
		Path:       path.Join(dir, fi.Name()),
		Size:       fi.Size(),
		Mode:       uint32(fi.Mode()),
		Perm:       permString(fi.Mode()),
		ModeString: fi.Mode().String(),
		IsDir:      fi.IsDir(),
		IsLink:     fi.Mode()&os.ModeSymlink != 0,
		ModTime:    fi.ModTime().Unix(),
		Hidden:     strings.HasPrefix(fi.Name(), "."),
	}
	if st, ok := fi.Sys().(*sftp.FileStat); ok {
		e.UID, e.GID = st.UID, st.GID
		e.Owner = strconv.FormatUint(uint64(st.UID), 10)
		e.Group = strconv.FormatUint(uint64(st.GID), 10)
		if ids != nil {
			if n, ok := ids.users[st.UID]; ok {
				e.Owner = n
			}
			if n, ok := ids.groups[st.GID]; ok {
				e.Group = n
			}
		}
	}
	return e
}

// List returns the entries of dir. Symlinks are resolved so the UI knows
// whether they point at folders.
// CompleteDirs returns the names of the folders inside dir, for address-bar
// completion. It is lighter than List (no owner lookup, at most a few stats
// for symlinks) and does not record path history.
func (f *FS) CompleteDirs(ctx context.Context, server int64, dir string, showHidden bool) ([]string, error) {
	dir, err := shellq.CleanRemote(dir)
	if err != nil {
		return nil, errs.Wrap(errs.CodeInvalid, err)
	}
	const maxNames = 500
	const maxLinkStats = 24
	out := []string{}
	err = f.sftp.Do(ctx, server, f.timeout(), func(c *sftp.Client) error {
		infos, err := c.ReadDir(dir)
		if err != nil {
			return err
		}
		links := 0
		for _, fi := range infos {
			name := fi.Name()
			if !showHidden && strings.HasPrefix(name, ".") {
				continue
			}
			isDir := fi.IsDir()
			if !isDir && fi.Mode()&os.ModeSymlink != 0 && links < maxLinkStats {
				links++
				if st, serr := c.Stat(path.Join(dir, name)); serr == nil {
					isDir = st.IsDir()
				}
			}
			if isDir {
				out = append(out, name)
				if len(out) >= maxNames {
					break
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, errs.Norm(err)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i]) < strings.ToLower(out[j]) })
	return out, nil
}

func (f *FS) List(ctx context.Context, server int64, dir string, showHidden bool) (Listing, error) {
	dir, err := shellq.CleanRemote(dir)
	if err != nil {
		return Listing{}, errs.Wrap(errs.CodeInvalid, err)
	}
	ids := f.ids(ctx, server)
	var out Listing
	err = f.sftp.Do(ctx, server, f.timeout(), func(c *sftp.Client) error {
		infos, err := c.ReadDir(dir)
		if err != nil {
			return err
		}
		out = Listing{Path: dir, Parent: path.Dir(dir), Entries: make([]Entry, 0, len(infos))}
		for _, fi := range infos {
			if !showHidden && strings.HasPrefix(fi.Name(), ".") {
				continue
			}
			if len(out.Entries) >= maxEntries {
				out.Truncated = true
				break
			}
			e := f.toEntry(server, dir, fi, ids)
			if e.IsLink {
				if target, lerr := c.ReadLink(e.Path); lerr == nil {
					e.LinkTarget = target
				}
				if st, serr := c.Stat(e.Path); serr == nil {
					e.IsDir = st.IsDir()
					if !e.IsDir {
						e.Size = st.Size()
					}
				} else {
					e.LinkBroken = true
				}
			}
			out.Entries = append(out.Entries, e)
		}
		return nil
	})
	if err != nil {
		return Listing{}, errs.Norm(err)
	}
	sort.SliceStable(out.Entries, func(i, j int) bool {
		a, b := out.Entries[i], out.Entries[j]
		if a.IsDir != b.IsDir {
			return a.IsDir
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
	f.recordPath(ctx, server, dir)
	return out, nil
}

// Stat returns one entry (following links for type information).
func (f *FS) Stat(ctx context.Context, server int64, p string) (Entry, error) {
	p, err := shellq.CleanRemote(p)
	if err != nil {
		return Entry{}, errs.Wrap(errs.CodeInvalid, err)
	}
	ids := f.ids(ctx, server)
	var e Entry
	err = f.sftp.Do(ctx, server, f.timeout(), func(c *sftp.Client) error {
		fi, err := c.Lstat(p)
		if err != nil {
			return err
		}
		e = f.toEntry(server, path.Dir(p), fi, ids)
		e.Path = p
		if e.IsLink {
			e.LinkTarget, _ = c.ReadLink(p)
			if st, serr := c.Stat(p); serr == nil {
				e.IsDir = st.IsDir()
			} else {
				e.LinkBroken = true
			}
		}
		return nil
	})
	return e, errs.Norm(err)
}

// Exists checks several paths at once.
func (f *FS) Exists(ctx context.Context, server int64, paths []string) (map[string]bool, error) {
	out := map[string]bool{}
	err := f.sftp.Do(ctx, server, f.timeout(), func(c *sftp.Client) error {
		for _, p := range paths {
			cp, err := shellq.CleanRemote(p)
			if err != nil {
				continue
			}
			_, err = c.Lstat(cp)
			out[p] = err == nil
		}
		return nil
	})
	return out, err
}

func (f *FS) Mkdir(ctx context.Context, server int64, parent, name string) (string, error) {
	if err := shellq.SafeName(name); err != nil {
		return "", errs.Wrap(errs.CodeInvalid, err)
	}
	parent, err := shellq.CleanRemote(parent)
	if err != nil {
		return "", errs.Wrap(errs.CodeInvalid, err)
	}
	p := path.Join(parent, name)
	err = f.sftp.Do(ctx, server, f.timeout(), func(c *sftp.Client) error {
		if _, err := c.Lstat(p); err == nil {
			return errs.New(errs.CodeExists, p)
		}
		return c.Mkdir(p)
	})
	return p, errs.Norm(err)
}

func (f *FS) CreateFile(ctx context.Context, server int64, parent, name string) (string, error) {
	if err := shellq.SafeName(name); err != nil {
		return "", errs.Wrap(errs.CodeInvalid, err)
	}
	parent, err := shellq.CleanRemote(parent)
	if err != nil {
		return "", errs.Wrap(errs.CodeInvalid, err)
	}
	p := path.Join(parent, name)
	err = f.sftp.Do(ctx, server, f.timeout(), func(c *sftp.Client) error {
		fh, err := c.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
		if err != nil {
			if _, serr := c.Lstat(p); serr == nil {
				return errs.New(errs.CodeExists, p)
			}
			return err
		}
		return fh.Close()
	})
	return p, errs.Norm(err)
}

func (f *FS) Rename(ctx context.Context, server int64, p, newName string) (string, error) {
	if err := shellq.SafeName(newName); err != nil {
		return "", errs.Wrap(errs.CodeInvalid, err)
	}
	p, err := shellq.CleanRemote(p)
	if err != nil || p == "/" {
		return "", errs.New(errs.CodeInvalid, "invalid path")
	}
	dst := path.Join(path.Dir(p), newName)
	if dst == p {
		return p, nil
	}
	err = f.sftp.Do(ctx, server, f.timeout(), func(c *sftp.Client) error {
		if _, err := c.Lstat(dst); err == nil {
			return errs.New(errs.CodeExists, dst)
		}
		return c.Rename(p, dst)
	})
	return dst, errs.Norm(err)
}

var protectedPaths = map[string]bool{
	"/": true, "/bin": true, "/boot": true, "/dev": true, "/etc": true, "/home": true, "/lib": true, "/lib64": true,
	"/proc": true, "/root": true, "/run": true, "/sbin": true, "/sys": true, "/usr": true, "/var": true, "/opt": true, "/srv": true, "/tmp": true,
}

// Delete removes files and folders. Folders are removed recursively only
// when recursive is true. Critical system folders are always refused.
func (f *FS) Delete(ctx context.Context, server int64, paths []string, recursive bool) []ItemResult {
	results := make([]ItemResult, 0, len(paths))
	for _, raw := range paths {
		p, err := shellq.CleanRemote(raw)
		if err != nil || protectedPaths[p] {
			results = append(results, ItemResult{Path: raw, Error: errs.Wire(errs.New(errs.CodeInvalid, "refusing to delete a protected path")).Error()})
			continue
		}
		var isDir bool
		err = f.sftp.Do(ctx, server, f.timeout(), func(c *sftp.Client) error {
			fi, err := c.Lstat(p)
			if err != nil {
				return err
			}
			isDir = fi.IsDir()
			if !isDir {
				return c.Remove(p)
			}
			if !recursive {
				return c.RemoveDirectory(p)
			}
			return nil
		})
		if err == nil && isDir && recursive {
			res, xerr := f.Exec(ctx, server, "rm -rf -- "+shellq.Quote(p))
			switch {
			case xerr != nil:
				err = xerr
			case res.ExitCode != 0:
				err = errs.Classify(fmt.Errorf("%s", strings.TrimSpace(string(res.Stderr))))
				if errs.CodeOf(err) == errs.CodeInternal {
					err = errs.New(errs.CodeCommandFailed, strings.TrimSpace(string(res.Stderr)))
				}
			}
		}
		if err != nil {
			results = append(results, ItemResult{Path: raw, Error: errs.Wire(err).Error()})
		} else {
			results = append(results, ItemResult{Path: raw, OK: true})
		}
	}
	return results
}

// freeName finds "name (n).ext" that does not exist in dir.
func freeName(c *sftp.Client, dir, base string) string {
	ext := path.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	if strings.HasSuffix(stem, ".tar") {
		ext = ".tar" + ext
		stem = strings.TrimSuffix(stem, ".tar")
	}
	for i := 1; i < 10000; i++ {
		cand := path.Join(dir, fmt.Sprintf("%s (%d)%s", stem, i, ext))
		if _, err := c.Lstat(cand); err != nil {
			return cand
		}
	}
	return path.Join(dir, fmt.Sprintf("%s-%d%s", stem, time.Now().UnixNano(), ext))
}

// resolveTarget applies a conflict policy (overwrite | rename | skip).
func (f *FS) resolveTarget(ctx context.Context, server int64, src, destDir, policy string) (target string, skip bool, err error) {
	base := path.Base(src)
	target = path.Join(destDir, base)
	err = f.sftp.Do(ctx, server, f.timeout(), func(c *sftp.Client) error {
		if _, err := c.Lstat(target); err != nil {
			return nil
		}
		switch policy {
		case "overwrite":
		case "skip":
			skip = true
		default:
			target = freeName(c, destDir, base)
		}
		return nil
	})
	return target, skip, err
}

func (f *FS) execOK(ctx context.Context, server int64, cmd string) error {
	res, err := f.Exec(ctx, server, cmd)
	if err != nil {
		return err
	}
	if res.ExitCode != 0 {
		msg := strings.TrimSpace(string(res.Stderr))
		if msg == "" {
			msg = fmt.Sprintf("command exited with code %d", res.ExitCode)
		}
		e := errs.Classify(fmt.Errorf("%s", msg))
		if e.Code == errs.CodeInternal {
			return errs.New(errs.CodeCommandFailed, msg)
		}
		return e
	}
	return nil
}

// Copy copies items into destDir on the same server.
func (f *FS) Copy(ctx context.Context, server int64, paths []string, destDir, policy string) []ItemResult {
	results := []ItemResult{}
	destDir, derr := shellq.CleanRemote(destDir)
	for _, raw := range paths {
		src, err := shellq.CleanRemote(raw)
		if err != nil || derr != nil {
			results = append(results, ItemResult{Path: raw, Error: errs.Wire(errs.New(errs.CodeInvalid, "invalid path")).Error()})
			continue
		}
		if shellq.Within(src, destDir) && src != path.Dir(destDir) && src != destDir {
			results = append(results, ItemResult{Path: raw, Error: errs.Wire(errs.New(errs.CodeInvalid, "cannot copy a folder into itself")).Error()})
			continue
		}
		if src == destDir {
			results = append(results, ItemResult{Path: raw, Error: errs.Wire(errs.New(errs.CodeInvalid, "cannot copy a folder into itself")).Error()})
			continue
		}
		pol := policy
		if path.Dir(src) == destDir {
			pol = "rename" // duplicating in place
		}
		target, skip, err := f.resolveTarget(ctx, server, src, destDir, pol)
		if err == nil && !skip {
			err = f.execOK(ctx, server, "cp -a -- "+shellq.Quote(src)+" "+shellq.Quote(target))
		}
		if err != nil {
			results = append(results, ItemResult{Path: raw, Error: errs.Wire(err).Error()})
		} else {
			results = append(results, ItemResult{Path: raw, OK: true, Dest: target})
		}
	}
	return results
}

// Move moves items into destDir (rename, falling back to mv across devices).
func (f *FS) Move(ctx context.Context, server int64, paths []string, destDir, policy string) []ItemResult {
	results := []ItemResult{}
	destDir, derr := shellq.CleanRemote(destDir)
	for _, raw := range paths {
		src, err := shellq.CleanRemote(raw)
		if err != nil || derr != nil || protectedPaths[src] {
			results = append(results, ItemResult{Path: raw, Error: errs.Wire(errs.New(errs.CodeInvalid, "invalid path")).Error()})
			continue
		}
		if path.Dir(src) == destDir {
			results = append(results, ItemResult{Path: raw, OK: true, Dest: src})
			continue
		}
		if shellq.Within(src, destDir) {
			results = append(results, ItemResult{Path: raw, Error: errs.Wire(errs.New(errs.CodeInvalid, "cannot move a folder into itself")).Error()})
			continue
		}
		target, skip, err := f.resolveTarget(ctx, server, src, destDir, policy)
		if err == nil && !skip {
			err = f.sftp.Do(ctx, server, f.timeout(), func(c *sftp.Client) error {
				if policy == "overwrite" {
					return c.PosixRename(src, target)
				}
				return c.Rename(src, target)
			})
			if err != nil && errs.CodeOf(err) != errs.CodePermission && errs.CodeOf(err) != errs.CodeNotFound {
				err = f.execOK(ctx, server, "mv -f -- "+shellq.Quote(src)+" "+shellq.Quote(target))
			}
		}
		if err != nil {
			results = append(results, ItemResult{Path: raw, Error: errs.Wire(err).Error()})
		} else {
			results = append(results, ItemResult{Path: raw, OK: true, Dest: target})
		}
	}
	return results
}

func (f *FS) Chmod(ctx context.Context, server int64, paths []string, mode string, recursive bool) []ItemResult {
	results := []ItemResult{}
	m, err := shellq.ParseMode(mode)
	if err != nil {
		for _, p := range paths {
			results = append(results, ItemResult{Path: p, Error: errs.Wire(errs.Wrap(errs.CodeInvalid, err)).Error()})
		}
		return results
	}
	for _, raw := range paths {
		p, err := shellq.CleanRemote(raw)
		if err == nil {
			if recursive {
				err = f.execOK(ctx, server, fmt.Sprintf("chmod -R %04o -- %s", m, shellq.Quote(p)))
			} else {
				err = f.sftp.Do(ctx, server, f.timeout(), func(c *sftp.Client) error {
					return c.Chmod(p, os.FileMode(m&0o777)|modeBits(m))
				})
			}
		}
		if err != nil {
			results = append(results, ItemResult{Path: raw, Error: errs.Wire(err).Error()})
		} else {
			results = append(results, ItemResult{Path: raw, OK: true})
		}
	}
	return results
}

func modeBits(m uint32) os.FileMode {
	var fm os.FileMode
	if m&0o4000 != 0 {
		fm |= os.ModeSetuid
	}
	if m&0o2000 != 0 {
		fm |= os.ModeSetgid
	}
	if m&0o1000 != 0 {
		fm |= os.ModeSticky
	}
	return fm
}

func (f *FS) Chown(ctx context.Context, server int64, paths []string, owner string, recursive bool) []ItemResult {
	results := []ItemResult{}
	if !shellq.ValidOwner(owner) {
		for _, p := range paths {
			results = append(results, ItemResult{Path: p, Error: errs.Wire(errs.New(errs.CodeInvalid, "invalid owner")).Error()})
		}
		return results
	}
	flag := ""
	if recursive {
		flag = "-R "
	}
	for _, raw := range paths {
		p, err := shellq.CleanRemote(raw)
		if err == nil {
			err = f.execOK(ctx, server, "chown "+flag+"-- "+shellq.Quote(owner)+" "+shellq.Quote(p))
		}
		if err != nil {
			results = append(results, ItemResult{Path: raw, Error: errs.Wire(err).Error()})
		} else {
			results = append(results, ItemResult{Path: raw, OK: true})
		}
	}
	return results
}

// Symlink creates linkPath pointing at target.
func (f *FS) Symlink(ctx context.Context, server int64, target, linkPath string) error {
	lp, err := shellq.CleanRemote(linkPath)
	if err != nil || target == "" || strings.ContainsRune(target, 0) {
		return errs.New(errs.CodeInvalid, "invalid link")
	}
	return errs.Norm(f.sftp.Do(ctx, server, f.timeout(), func(c *sftp.Client) error {
		if _, err := c.Lstat(lp); err == nil {
			return errs.New(errs.CodeExists, lp)
		}
		return c.Symlink(target, lp)
	}))
}

// DirSize returns the disk usage of a folder in bytes.
func (f *FS) DirSize(ctx context.Context, server int64, p string) (int64, error) {
	p, err := shellq.CleanRemote(p)
	if err != nil {
		return 0, errs.Wrap(errs.CodeInvalid, err)
	}
	q := shellq.Quote(p)
	cmd := "if du -sb /dev/null >/dev/null 2>&1; then du -sb -- " + q + " 2>/dev/null; echo B; else du -sk -- " + q + " 2>/dev/null; echo K; fi"
	res, err := f.Exec(ctx, server, cmd)
	if err != nil {
		return 0, err
	}
	lines := strings.Split(strings.TrimSpace(string(res.Stdout)), "\n")
	if len(lines) < 2 {
		return 0, errs.New(errs.CodeCommandFailed, strings.TrimSpace(string(res.Stderr)))
	}
	unit := strings.TrimSpace(lines[len(lines)-1])
	fields := strings.Fields(lines[0])
	if len(fields) == 0 {
		return 0, errs.New(errs.CodeCommandFailed, "unexpected du output")
	}
	n, err := strconv.ParseInt(fields[0], 10, 64)
	if err != nil {
		return 0, errs.New(errs.CodeCommandFailed, "unexpected du output")
	}
	if unit == "K" {
		n *= 1024
	}
	return n, nil
}

type SearchHit struct {
	Path    string `json:"path"`
	Name    string `json:"name"`
	IsDir   bool   `json:"isDir"`
	Size    int64  `json:"size"`
	ModTime int64  `json:"modTime"`
}

// Search finds names matching pattern (glob, case-insensitive) under root.
func (f *FS) Search(ctx context.Context, server int64, root, pattern string, recursive bool, limit int) ([]SearchHit, error) {
	root, err := shellq.CleanRemote(root)
	if err != nil {
		return nil, errs.Wrap(errs.CodeInvalid, err)
	}
	pattern = strings.TrimSpace(pattern)
	if pattern == "" || strings.ContainsRune(pattern, 0) || len(pattern) > 256 {
		return nil, errs.New(errs.CodeInvalid, "invalid search pattern")
	}
	if !strings.ContainsAny(pattern, "*?[") {
		pattern = "*" + pattern + "*"
	}
	if limit <= 0 || limit > 5000 {
		limit = 1000
	}
	depth := ""
	if !recursive {
		depth = "-maxdepth 1 "
	}
	q := shellq.Quote(root)
	cmd := fmt.Sprintf(`find %s -mindepth 1 %s-iname %s -printf '%%y\t%%s\t%%T@\t%%p\n' 2>/dev/null | head -n %d`, q, depth, shellq.Quote(pattern), limit)
	res, err := f.Exec(ctx, server, cmd)
	if err != nil {
		return nil, err
	}
	hits := []SearchHit{}
	out := strings.TrimSpace(string(res.Stdout))
	if out != "" && strings.Contains(strings.SplitN(out, "\n", 2)[0], "\t") {
		for _, line := range strings.Split(out, "\n") {
			parts := strings.SplitN(line, "\t", 4)
			if len(parts) != 4 {
				continue
			}
			size, _ := strconv.ParseInt(parts[1], 10, 64)
			mt, _ := strconv.ParseFloat(parts[2], 64)
			hits = append(hits, SearchHit{Path: parts[3], Name: path.Base(parts[3]), IsDir: parts[0] == "d", Size: size, ModTime: int64(mt)})
		}
		return hits, nil
	}
	// BusyBox/BSD find without -printf.
	cmd = fmt.Sprintf(`find %s -mindepth 1 %s-iname %s 2>/dev/null | head -n %d`, q, depth, shellq.Quote(pattern), limit)
	res, err = f.Exec(ctx, server, cmd)
	if err != nil {
		return nil, err
	}
	for _, line := range strings.Split(strings.TrimSpace(string(res.Stdout)), "\n") {
		if line == "" {
			continue
		}
		hits = append(hits, SearchHit{Path: line, Name: path.Base(line)})
	}
	if len(hits) > 0 && len(hits) <= 500 {
		_ = f.sftp.Do(ctx, server, f.timeout(), func(c *sftp.Client) error {
			for i := range hits {
				if fi, err := c.Stat(hits[i].Path); err == nil {
					hits[i].IsDir, hits[i].Size, hits[i].ModTime = fi.IsDir(), fi.Size(), fi.ModTime().Unix()
				}
			}
			return nil
		})
	}
	return hits, nil
}

// Properties returns extended details for the properties dialog.
type Properties struct {
	Entry
	RealPath    string `json:"realPath"`
	Description string `json:"description"`
	Mime        string `json:"mime"`
}

func (f *FS) Properties(ctx context.Context, server int64, p string) (Properties, error) {
	e, err := f.Stat(ctx, server, p)
	if err != nil {
		return Properties{}, err
	}
	props := Properties{Entry: e}
	_ = f.sftp.Do(ctx, server, f.timeout(), func(c *sftp.Client) error {
		props.RealPath, _ = c.RealPath(e.Path)
		return nil
	})
	q := shellq.Quote(e.Path)
	if res, err := f.Exec(ctx, server, "file -b -- "+q+" 2>/dev/null; echo '--'; file -b --mime-type -- "+q+" 2>/dev/null"); err == nil {
		parts := strings.SplitN(string(res.Stdout), "--\n", 2)
		props.Description = strings.TrimSpace(parts[0])
		if len(parts) == 2 {
			props.Mime = strings.TrimSpace(parts[1])
		}
	}
	return props, nil
}

// ids resolves uid/gid to names, cached for 10 minutes per server.
func (f *FS) ids(ctx context.Context, server int64) *idMap {
	f.idMu.Lock()
	m, ok := f.idCache[server]
	f.idMu.Unlock()
	if ok && time.Since(m.at) < 10*time.Minute {
		return m
	}
	cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	res, err := f.Exec(cctx, server, `(getent passwd 2>/dev/null || cat /etc/passwd) | head -n 5000; echo '--RXGROUP--'; (getent group 2>/dev/null || cat /etc/group) | head -n 5000`)
	m = &idMap{users: map[uint32]string{}, groups: map[uint32]string{}, at: time.Now()}
	if err == nil {
		section := m.users
		for _, line := range strings.Split(string(res.Stdout), "\n") {
			if strings.TrimSpace(line) == "--RXGROUP--" {
				section = m.groups
				continue
			}
			parts := strings.Split(line, ":")
			if len(parts) < 3 {
				continue
			}
			if id, err := strconv.ParseUint(parts[2], 10, 32); err == nil {
				if _, exists := section[uint32(id)]; !exists {
					section[uint32(id)] = parts[0]
				}
			}
		}
	} else if ok {
		return m
	}
	f.idMu.Lock()
	f.idCache[server] = m
	f.idMu.Unlock()
	return m
}

// ReadSmall reads up to max bytes of a remote file (used by the editor's
// conflict view and image preview).
func (f *FS) ReadSmall(ctx context.Context, server int64, p string, max int64) ([]byte, os.FileInfo, error) {
	var data []byte
	var info os.FileInfo
	err := f.sftp.Do(ctx, server, f.timeout()*3, func(c *sftp.Client) error {
		fh, err := c.Open(p)
		if err != nil {
			return err
		}
		defer fh.Close()
		info, err = fh.Stat()
		if err != nil {
			return err
		}
		if info.Size() > max {
			return errs.New(errs.CodeTooLarge, fmt.Sprintf("%d bytes", info.Size()))
		}
		data, err = io.ReadAll(io.LimitReader(fh, max+1))
		return err
	})
	return data, info, errs.Norm(err)
}
