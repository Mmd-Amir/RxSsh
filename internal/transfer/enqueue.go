package transfer

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/pkg/sftp"

	"rxssh/internal/errs"
	"rxssh/internal/shellq"
)

type EnqueueOptions struct {
	Conflict string `json:"conflict"` // overwrite | rename | skip
	Verify   bool   `json:"verify"`
	Priority int    `json:"priority"`
}

type EnqueueResult struct {
	BatchID string `json:"batchId"`
	Files   int    `json:"files"`
	Folders int    `json:"folders"`
	Bytes   int64  `json:"bytes"`
	Skipped int    `json:"skipped"`
}

const maxItemsPerBatch = 200000

func newBatchID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func normalizeOpts(o *EnqueueOptions) {
	switch o.Conflict {
	case "overwrite", "rename", "skip":
	default:
		o.Conflict = "rename"
	}
	if o.Priority < -10 || o.Priority > 10 {
		o.Priority = 0
	}
}

var winReserved = map[string]bool{
	"CON": true, "PRN": true, "AUX": true, "NUL": true,
	"COM1": true, "COM2": true, "COM3": true, "COM4": true, "COM5": true, "COM6": true, "COM7": true, "COM8": true, "COM9": true,
	"LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true, "LPT5": true, "LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true,
}

// WinSafeName makes a remote file name valid on Windows.
func WinSafeName(name string) string {
	var b strings.Builder
	for _, r := range name {
		switch {
		case r < 32, strings.ContainsRune(`<>:"/\|?*`, r):
			b.WriteRune('_')
		default:
			b.WriteRune(r)
		}
	}
	out := strings.TrimRight(b.String(), ". ")
	if out == "" {
		out = "_"
	}
	stem := strings.ToUpper(strings.SplitN(out, ".", 2)[0])
	if winReserved[stem] {
		out = "_" + out
	}
	return out
}

// EnqueueUpload queues local files/folders for upload into remoteDir.
func (e *Engine) EnqueueUpload(ctx context.Context, server int64, localPaths []string, remoteDir string, opt EnqueueOptions) (EnqueueResult, error) {
	normalizeOpts(&opt)
	remoteDir, err := shellq.CleanRemote(remoteDir)
	if err != nil {
		return EnqueueResult{}, errs.Wrap(errs.CodeInvalid, err)
	}
	res := EnqueueResult{BatchID: newBatchID()}
	var items []Item
	label := ""
	add := func(it Item) error {
		if len(items) >= maxItemsPerBatch {
			return errs.New(errs.CodeLimitReached, "too many files in one operation")
		}
		it.BatchID, it.ServerID, it.Direction, it.Verify, it.Conflict, it.Priority = res.BatchID, server, "upload", opt.Verify, opt.Conflict, opt.Priority
		items = append(items, it)
		return nil
	}
	for _, lp := range localPaths {
		lp = filepath.Clean(lp)
		if !filepath.IsAbs(lp) {
			return res, errs.New(errs.CodeInvalid, "local path must be absolute")
		}
		st, err := os.Stat(lp)
		if err != nil {
			return res, errs.Classify(err)
		}
		base := filepath.Base(lp)
		if label == "" {
			label = base
		}
		if !st.IsDir() {
			if err := add(Item{Src: lp, Dst: path.Join(remoteDir, base), Size: st.Size()}); err != nil {
				return res, err
			}
			res.Files++
			res.Bytes += st.Size()
			continue
		}
		root := path.Join(remoteDir, base)
		werr := filepath.WalkDir(lp, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				res.Skipped++
				if d != nil && d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if cerr := ctx.Err(); cerr != nil {
				return cerr
			}
			rel, rerr := filepath.Rel(lp, p)
			if rerr != nil || strings.HasPrefix(rel, "..") {
				return nil
			}
			dst := root
			if rel != "." {
				dst = path.Join(root, filepath.ToSlash(rel))
			}
			switch {
			case d.IsDir():
				res.Folders++
				return add(Item{Src: p, Dst: dst, IsDir: true})
			case d.Type().IsRegular():
				info, ierr := d.Info()
				if ierr != nil {
					res.Skipped++
					return nil
				}
				res.Files++
				res.Bytes += info.Size()
				return add(Item{Src: p, Dst: dst, Size: info.Size()})
			default:
				res.Skipped++ // symlinks, devices, sockets
				return nil
			}
		})
		if werr != nil {
			return res, errs.Norm(werr)
		}
	}
	if len(localPaths) > 1 {
		label = filepath.Base(filepath.Dir(filepath.Clean(localPaths[0])))
	}
	for i := range items {
		items[i].BatchLabel = label
	}
	if err := e.store.Insert(ctx, items); err != nil {
		return res, err
	}
	e.bus.Emit("transfer:reload")
	e.Wake()
	return res, nil
}

// walkRemote expands remote paths through the browse SFTP session.
func (e *Engine) walkRemote(ctx context.Context, server int64, remotePaths []string, visit func(src, rel string, fi os.FileInfo, isDir bool) error) (int, error) {
	skipped := 0
	err := e.sftp.Do(ctx, server, 30*time.Minute, func(c *sftp.Client) error {
		var walk func(p, rel string, depth int) error
		walk = func(p, rel string, depth int) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			if depth > 64 {
				skipped++
				return nil
			}
			entries, err := c.ReadDir(p)
			if err != nil {
				skipped++
				return nil
			}
			for _, fi := range entries {
				child := path.Join(p, fi.Name())
				crel := rel + "/" + fi.Name()
				switch {
				case fi.IsDir():
					if err := visit(child, crel, fi, true); err != nil {
						return err
					}
					if err := walk(child, crel, depth+1); err != nil {
						return err
					}
				case fi.Mode().IsRegular():
					if err := visit(child, crel, fi, false); err != nil {
						return err
					}
				default:
					skipped++
				}
			}
			return nil
		}
		for _, rp := range remotePaths {
			cp, err := shellq.CleanRemote(rp)
			if err != nil {
				return errs.Wrap(errs.CodeInvalid, err)
			}
			fi, err := c.Stat(cp)
			if err != nil {
				return err
			}
			base := path.Base(cp)
			if fi.IsDir() {
				if err := visit(cp, base, fi, true); err != nil {
					return err
				}
				if err := walk(cp, base, 0); err != nil {
					return err
				}
			} else {
				if err := visit(cp, base, fi, false); err != nil {
					return err
				}
			}
		}
		return nil
	})
	return skipped, err
}

// EnqueueDownload queues remote files/folders for download into localDir.
func (e *Engine) EnqueueDownload(ctx context.Context, server int64, remotePaths []string, localDir string, opt EnqueueOptions) (EnqueueResult, error) {
	normalizeOpts(&opt)
	localDir = filepath.Clean(localDir)
	if !filepath.IsAbs(localDir) {
		return EnqueueResult{}, errs.New(errs.CodeInvalid, "download folder must be absolute")
	}
	res := EnqueueResult{BatchID: newBatchID()}
	var items []Item
	label := ""
	skipped, err := e.walkRemote(ctx, server, remotePaths, func(src, rel string, fi os.FileInfo, isDir bool) error {
		if len(items) >= maxItemsPerBatch {
			return errs.New(errs.CodeLimitReached, "too many files in one operation")
		}
		parts := strings.Split(rel, "/")
		for i, p := range parts {
			parts[i] = WinSafeName(p)
		}
		dst := filepath.Join(append([]string{localDir}, parts...)...)
		if label == "" {
			label = parts[0]
		}
		it := Item{BatchID: res.BatchID, ServerID: server, Direction: "download", Src: src, Dst: dst, IsDir: isDir,
			Verify: opt.Verify, Conflict: opt.Conflict, Priority: opt.Priority}
		if isDir {
			res.Folders++
		} else {
			it.Size = fi.Size()
			res.Files++
			res.Bytes += fi.Size()
		}
		items = append(items, it)
		return nil
	})
	res.Skipped = skipped
	if err != nil {
		return res, errs.Norm(err)
	}
	for i := range items {
		items[i].BatchLabel = label
	}
	if err := e.store.Insert(ctx, items); err != nil {
		return res, err
	}
	e.bus.Emit("transfer:reload")
	e.Wake()
	return res, nil
}

// EnqueueRelay queues a server-to-server copy (streamed through this PC).
func (e *Engine) EnqueueRelay(ctx context.Context, srcServer int64, remotePaths []string, dstServer int64, dstDir string, opt EnqueueOptions) (EnqueueResult, error) {
	normalizeOpts(&opt)
	dstDir, err := shellq.CleanRemote(dstDir)
	if err != nil {
		return EnqueueResult{}, errs.Wrap(errs.CodeInvalid, err)
	}
	if srcServer == dstServer {
		return EnqueueResult{}, errs.New(errs.CodeInvalid, "source and destination servers are the same")
	}
	res := EnqueueResult{BatchID: newBatchID()}
	var items []Item
	label := ""
	skipped, err := e.walkRemote(ctx, srcServer, remotePaths, func(src, rel string, fi os.FileInfo, isDir bool) error {
		if len(items) >= maxItemsPerBatch {
			return errs.New(errs.CodeLimitReached, "too many files in one operation")
		}
		if label == "" {
			label = strings.SplitN(rel, "/", 2)[0]
		}
		it := Item{BatchID: res.BatchID, ServerID: srcServer, DestServerID: dstServer, Direction: "relay", Src: src, Dst: path.Join(dstDir, rel),
			IsDir: isDir, Verify: opt.Verify, Conflict: opt.Conflict, Priority: opt.Priority}
		if isDir {
			res.Folders++
		} else {
			it.Size = fi.Size()
			res.Files++
			res.Bytes += fi.Size()
		}
		items = append(items, it)
		return nil
	})
	res.Skipped = skipped
	if err != nil {
		return res, errs.Norm(err)
	}
	for i := range items {
		items[i].BatchLabel = label
	}
	if err := e.store.Insert(ctx, items); err != nil {
		return res, err
	}
	e.bus.Emit("transfer:reload")
	e.Wake()
	return res, nil
}
