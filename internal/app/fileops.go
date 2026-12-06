package app

import (
	"crypto/rand"
	"encoding/hex"
	"sync/atomic"
	"time"

	"rxssh/internal/errs"
	"rxssh/internal/remotefs"
)

// Background file operations: delete, copy, move and permission changes on
// many items (or big folders) can take minutes on a slow link. StartOp runs
// one in the background, item by item, and reports "fileop:progress":
//
//	{id, op, serverId, total, done, failed, current?, finished?, cancelled?, errors?}
//
// done counts finished items; failed counts items with an error; errors (on
// the final event only) holds up to maxOpErrors failed results. CancelOp
// stops before the next item: the item being processed is always finished,
// so a folder is never left half-copied by a cancel.

// FileOpRequest describes one background operation.
type FileOpRequest struct {
	ServerID int64    `json:"serverId"`
	Op       string   `json:"op"` // delete | copy | move | perm
	Paths    []string `json:"paths"`
	// copy / move
	DestDir string `json:"destDir,omitempty"`
	Policy  string `json:"policy,omitempty"` // overwrite | rename | skip
	// perm: either or both; empty leaves that part unchanged
	Mode  string `json:"mode,omitempty"`
	Owner string `json:"owner,omitempty"`
	// delete / perm: include folder contents
	Recursive bool `json:"recursive,omitempty"`
}

type fileOp struct{ stop atomic.Bool }

const maxOpErrors = 50

// StartOp starts a background file operation and returns its id.
func (f *Files) StartOp(req FileOpRequest) (string, error) {
	switch req.Op {
	case "delete", "copy", "move", "perm":
	default:
		return "", wire(errs.New(errs.CodeInvalid, "unknown operation"))
	}
	if len(req.Paths) == 0 {
		return "", wire(errs.New(errs.CodeInvalid, "nothing selected"))
	}
	if req.Op == "perm" && req.Mode == "" && req.Owner == "" {
		return "", wire(errs.New(errs.CodeInvalid, "nothing to change"))
	}
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	id := hex.EncodeToString(b)
	op := &fileOp{}
	f.opsMu.Lock()
	f.ops[id] = op
	f.opsMu.Unlock()
	go f.runOp(id, op, req)
	return id, nil
}

// CancelOp stops an operation after the item it is working on.
func (f *Files) CancelOp(id string) {
	f.opsMu.Lock()
	op := f.ops[id]
	f.opsMu.Unlock()
	if op != nil {
		op.stop.Store(true)
	}
}

func (f *Files) runOp(id string, op *fileOp, req FileOpRequest) {
	defer func() {
		f.opsMu.Lock()
		delete(f.ops, id)
		f.opsMu.Unlock()
	}()
	ctx := f.c.Ctx()
	total := len(req.Paths)
	done, failed := 0, 0
	var errList []remotefs.ItemResult
	var last time.Time
	emit := func(current string, force bool) {
		if !force && time.Since(last) < 150*time.Millisecond {
			return
		}
		last = time.Now()
		f.c.Bus.Emit("fileop:progress", map[string]any{
			"id": id, "op": req.Op, "serverId": req.ServerID,
			"total": total, "done": done, "failed": failed, "current": current,
		})
	}
	cancelled := false
	for i, p := range req.Paths {
		if op.stop.Load() || ctx.Err() != nil {
			cancelled = true
			break
		}
		emit(p, i == 0)
		var bad *remotefs.ItemResult
		for _, r := range f.opItem(req, p) {
			if !r.OK && bad == nil {
				r := r
				bad = &r
			}
		}
		done++
		if bad != nil {
			failed++
			if len(errList) < maxOpErrors {
				errList = append(errList, *bad)
			}
		}
	}
	payload := map[string]any{
		"id": id, "op": req.Op, "serverId": req.ServerID,
		"total": total, "done": done, "failed": failed, "finished": true,
	}
	if cancelled {
		payload["cancelled"] = true
	}
	if len(errList) > 0 {
		payload["errors"] = errList
	}
	f.c.Bus.Emit("fileop:progress", payload)
}

// opItem runs the operation on one item, using the same code (and safety
// checks) as the direct Delete/Copy/Move/Chmod/Chown calls.
func (f *Files) opItem(req FileOpRequest, p string) []remotefs.ItemResult {
	ctx := f.c.Ctx()
	one := []string{p}
	switch req.Op {
	case "delete":
		return f.c.FS.Delete(ctx, req.ServerID, one, req.Recursive)
	case "copy":
		return f.c.FS.Copy(ctx, req.ServerID, one, req.DestDir, req.Policy)
	case "move":
		return f.c.FS.Move(ctx, req.ServerID, one, req.DestDir, req.Policy)
	default: // perm
		var out []remotefs.ItemResult
		if req.Mode != "" {
			out = append(out, f.c.FS.Chmod(ctx, req.ServerID, one, req.Mode, req.Recursive)...)
		}
		if req.Owner != "" {
			out = append(out, f.c.FS.Chown(ctx, req.ServerID, one, req.Owner, req.Recursive)...)
		}
		return out
	}
}
