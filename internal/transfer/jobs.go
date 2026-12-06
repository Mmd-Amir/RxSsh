package transfer

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/pkg/sftp"

	"rxssh/internal/conn"
	"rxssh/internal/errs"
	"rxssh/internal/settings"
	"rxssh/internal/sftpx"
	"rxssh/internal/shellq"
	"rxssh/internal/sshx"
)

const partSuffix = ".rxpart"

const persistEvery = time.Second

func (e *Engine) openSFTP(j *job, server int64, eff settings.Effective) (*sftpx.Handle, error) {
	h, err := e.sftp.Open(j.ctx, server, conn.LaneTransfer, sftpx.Options{MaxPacket: 32 * 1024, Concurrency: eff.PipelineDepth})
	if err != nil {
		return nil, err
	}
	j.onCancel(h.Close)
	return h, nil
}

// execute performs one attempt of a job.
func (e *Engine) execute(j *job) error {
	eff := e.conns.Effective()
	switch j.item.Direction {
	case "upload":
		if j.item.IsDir {
			return e.mkdirRemote(j, eff)
		}
		return e.upload(j, eff)
	case "download":
		if j.item.IsDir {
			if err := os.MkdirAll(j.item.Dst, 0o755); err != nil {
				return errs.Classify(err)
			}
			return e.store.Complete(context.Background(), j.id, StatusCompleted, 0, "", "", 0)
		}
		return e.download(j, eff)
	case "relay":
		if j.item.IsDir {
			return e.mkdirRelay(j, eff)
		}
		return e.relay(j, eff)
	}
	return errs.New(errs.CodeInvalid, "unknown transfer direction")
}

func (e *Engine) ctxErr(j *job) error {
	if err := j.ctx.Err(); err != nil {
		if c := context.Cause(j.ctx); c != nil {
			return c
		}
		return err
	}
	return nil
}

// wrapIO turns I/O errors after a cancellation into the cancellation cause
// (closing the SFTP handle makes in-flight requests fail with odd errors).
func (e *Engine) wrapIO(j *job, err error) error {
	if err == nil {
		return nil
	}
	if cerr := e.ctxErr(j); cerr != nil {
		return cerr
	}
	return err
}

func (e *Engine) mkdirRemote(j *job, eff settings.Effective) error {
	h, err := e.openSFTP(j, j.item.ServerID, eff)
	if err != nil {
		return err
	}
	defer h.Close()
	if err := h.SFTP.MkdirAll(j.item.Dst); err != nil {
		return e.wrapIO(j, err)
	}
	return e.store.Complete(context.Background(), j.id, StatusCompleted, 0, "", "", 0)
}

func (e *Engine) mkdirRelay(j *job, eff settings.Effective) error {
	h, err := e.openSFTP(j, j.item.DestServerID, eff)
	if err != nil {
		return err
	}
	defer h.Close()
	if err := h.SFTP.MkdirAll(j.item.Dst); err != nil {
		return e.wrapIO(j, err)
	}
	return e.store.Complete(context.Background(), j.id, StatusCompleted, 0, "", "", 0)
}

// checkSource records the source identity on first run and detects changes
// on resume.
func (e *Engine) checkSource(j *job, size, mtime int64) error {
	it := &j.item
	if it.SrcSize >= 0 && it.Confirmed > 0 && (it.SrcSize != size || it.SrcMtime != mtime) {
		return errs.New(errs.CodeSourceChanged, fmt.Sprintf("source changed since the transfer started (size %d→%d)", it.SrcSize, size))
	}
	if it.SrcSize != size || it.SrcMtime != mtime || it.Size != size {
		if err := e.store.SetSource(context.Background(), j.id, size, mtime); err != nil {
			return err
		}
		it.SrcSize, it.SrcMtime, it.Size = size, mtime, size
	}
	return nil
}

func remoteExists(c *sftp.Client, p string) bool {
	_, err := c.Lstat(p)
	return err == nil
}

func remoteFreeName(c *sftp.Client, p string) string {
	dir, base := path.Split(p)
	ext := path.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	for i := 1; i < 10000; i++ {
		cand := path.Join(dir, fmt.Sprintf("%s (%d)%s", stem, i, ext))
		if !remoteExists(c, cand) && !remoteExists(c, cand+partSuffix) {
			return cand
		}
	}
	return path.Join(dir, fmt.Sprintf("%s-%d%s", stem, time.Now().UnixNano(), ext))
}

func localExists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

func localFreeName(p string) string {
	dir, base := filepath.Split(p)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	for i := 1; i < 10000; i++ {
		cand := filepath.Join(dir, fmt.Sprintf("%s (%d)%s", stem, i, ext))
		if !localExists(cand) && !localExists(cand+partSuffix) {
			return cand
		}
	}
	return filepath.Join(dir, fmt.Sprintf("%s-%d%s", stem, time.Now().UnixNano(), ext))
}

// resolveConflict applies the conflict policy before a fresh transfer.
func (e *Engine) resolveConflict(j *job, exists func(string) bool, free func(string) string) error {
	it := &j.item
	if it.Confirmed > 0 || !exists(it.Dst) {
		return nil
	}
	switch it.Conflict {
	case "overwrite":
		return nil
	case "skip":
		return errSkipped
	default:
		nd := free(it.Dst)
		if err := e.store.SetDst(context.Background(), j.id, nd); err != nil {
			return err
		}
		it.Dst = nd
		return nil
	}
}

func readFullAt(r io.ReaderAt, buf []byte, off int64) error {
	n, err := r.ReadAt(buf, off)
	if n == len(buf) {
		return nil
	}
	if err == nil {
		err = io.ErrUnexpectedEOF
	}
	return err
}

// verifyTail compares the window of bytes just before offset.
func verifyTail(src io.ReaderAt, dst io.ReaderAt, offset int64, window int) error {
	n := int64(window)
	if offset < n {
		n = offset
	}
	if n <= 0 {
		return nil
	}
	a := make([]byte, n)
	b := make([]byte, n)
	if err := readFullAt(src, a, offset-n); err != nil {
		return err
	}
	if err := readFullAt(dst, b, offset-n); err != nil {
		return err
	}
	if !bytes.Equal(a, b) {
		return errs.New(errs.CodeResumeUnverified, "partial data does not match the source")
	}
	return nil
}

func (e *Engine) upload(j *job, eff settings.Effective) error {
	it := &j.item
	bg := context.Background()
	st, err := os.Stat(it.Src)
	if err != nil {
		return errs.Classify(err)
	}
	if st.IsDir() {
		return errs.New(errs.CodeInvalid, "source is a folder")
	}
	if err := e.checkSource(j, st.Size(), st.ModTime().Unix()); err != nil {
		return err
	}
	size := st.Size()

	h, err := e.openSFTP(j, it.ServerID, eff)
	if err != nil {
		return err
	}
	defer h.Close()
	c := h.SFTP
	j.setPhase("preparing")
	if err := c.MkdirAll(path.Dir(it.Dst)); err != nil {
		return e.wrapIO(j, err)
	}
	if err := e.resolveConflict(j, func(p string) bool { return remoteExists(c, p) }, func(p string) string { return remoteFreeName(c, p) }); err != nil {
		return err
	}
	temp := it.Dst + partSuffix

	local, err := os.Open(it.Src)
	if err != nil {
		return errs.Classify(err)
	}
	defer local.Close()

	offset := it.Confirmed
	if offset > size {
		return errs.New(errs.CodeResumeUnverified, "confirmed offset is beyond the source size")
	}
	if offset > 0 {
		rst, err := c.Stat(temp)
		switch {
		case err != nil && errors.Is(err, os.ErrNotExist):
			offset = 0 // the partial file vanished: start over safely
		case err != nil:
			return e.wrapIO(j, err)
		case rst.Size() < offset:
			return errs.New(errs.CodeResumeUnverified, fmt.Sprintf("partial file is shorter (%d) than the confirmed offset (%d)", rst.Size(), offset))
		default:
			rf, err := c.Open(temp)
			if err != nil {
				return e.wrapIO(j, err)
			}
			j.setPhase("verifying-resume")
			verr := verifyTail(local, rf, offset, e.settings.Get().Transfer.ResumeVerifyKB*1024)
			rf.Close()
			if verr != nil {
				if errs.CodeOf(verr) == errs.CodeResumeUnverified {
					return verr
				}
				return e.wrapIO(j, verr)
			}
		}
	}
	j.progress(offset)

	var rf *sftp.File
	if offset == 0 {
		rf, err = c.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)
	} else {
		rf, err = c.OpenFile(temp, os.O_WRONLY)
		if err == nil {
			err = rf.Truncate(offset)
		}
	}
	if err != nil {
		return e.wrapIO(j, err)
	}
	defer rf.Close()

	j.setPhase("transferring")
	buf := make([]byte, eff.ChunkSize)
	pos := offset
	lastPersist := time.Now()
	for pos < size {
		if err := e.ctxErr(j); err != nil {
			return err
		}
		want := int64(len(buf))
		if rem := size - pos; rem < want {
			want = rem
		}
		n, rerr := local.ReadAt(buf[:want], pos)
		if n > 0 {
			if err := e.ctl.WaitUp(j.ctx, n); err != nil {
				return e.wrapIO(j, err)
			}
			if _, werr := rf.WriteAt(buf[:n], pos); werr != nil {
				return e.wrapIO(j, werr)
			}
			pos += int64(n)
			j.progress(pos)
			if time.Since(lastPersist) >= persistEvery {
				_ = e.store.SetConfirmed(bg, j.id, pos)
				lastPersist = time.Now()
			}
		}
		if rerr != nil && rerr != io.EOF {
			return errs.Classify(rerr)
		}
		if rerr == io.EOF && pos < size {
			return errs.New(errs.CodeSourceChanged, "source file shrank during upload")
		}
	}
	if err := rf.Close(); err != nil {
		return e.wrapIO(j, err)
	}
	_ = e.store.SetConfirmed(bg, j.id, pos)
	if cur, err := os.Stat(it.Src); err == nil && (cur.Size() != size || cur.ModTime().Unix() != it.SrcMtime) {
		return errs.New(errs.CodeSourceChanged, "source file changed during upload")
	}

	j.setPhase("verifying")
	rst, err := c.Stat(temp)
	if err != nil {
		return e.wrapIO(j, err)
	}
	if rst.Size() != size {
		return errs.New(errs.CodeVerifyFailed, fmt.Sprintf("size mismatch after upload: %d != %d", rst.Size(), size))
	}
	sum := ""
	if it.Verify {
		lh, err := hashLocal(j.ctx, it.Src)
		if err != nil {
			return e.wrapIO(j, err)
		}
		rh, err := e.hashRemote(j, it.ServerID, h, temp)
		if err != nil {
			return e.wrapIO(j, err)
		}
		if lh != rh {
			return errs.New(errs.CodeVerifyFailed, "SHA-256 mismatch: "+lh+" != "+rh)
		}
		sum = lh
	}

	j.setPhase("finalizing")
	final := it.Dst
	if remoteExists(c, final) {
		switch it.Conflict {
		case "overwrite":
		case "skip":
			_ = c.Remove(temp)
			return errSkipped
		default:
			final = remoteFreeName(c, final)
			_ = e.store.SetDst(bg, j.id, final)
		}
	}
	if err := c.PosixRename(temp, final); err != nil {
		if remoteExists(c, final) && it.Conflict == "overwrite" {
			if rerr := c.Remove(final); rerr != nil {
				return e.wrapIO(j, rerr)
			}
		}
		if err2 := c.Rename(temp, final); err2 != nil {
			return e.wrapIO(j, err2)
		}
	}
	_ = c.Chtimes(final, time.Now(), st.ModTime())
	return e.finish(j, size, sum)
}

func (e *Engine) finish(j *job, size int64, sum string) error {
	elapsed := time.Since(j.start).Seconds()
	avg := int64(0)
	if elapsed > 0 {
		avg = int64(float64(j.pos.Load()-j.startPos) / elapsed)
	}
	return e.store.Complete(context.Background(), j.id, StatusCompleted, size, sum, "", avg)
}

func (e *Engine) download(j *job, eff settings.Effective) error {
	it := &j.item
	bg := context.Background()
	h, err := e.openSFTP(j, it.ServerID, eff)
	if err != nil {
		return err
	}
	defer h.Close()
	c := h.SFTP
	j.setPhase("preparing")
	rst, err := c.Stat(it.Src)
	if err != nil {
		return e.wrapIO(j, err)
	}
	if rst.IsDir() {
		return errs.New(errs.CodeInvalid, "source is a folder")
	}
	if err := e.checkSource(j, rst.Size(), rst.ModTime().Unix()); err != nil {
		return err
	}
	size := rst.Size()
	if err := os.MkdirAll(filepath.Dir(it.Dst), 0o755); err != nil {
		return errs.Classify(err)
	}
	if err := e.resolveConflict(j, localExists, localFreeName); err != nil {
		return err
	}
	temp := it.Dst + partSuffix
	rf, err := c.Open(it.Src)
	if err != nil {
		return e.wrapIO(j, err)
	}
	defer rf.Close()

	offset := it.Confirmed
	if offset > size {
		return errs.New(errs.CodeResumeUnverified, "confirmed offset is beyond the source size")
	}
	if offset > 0 {
		lst, err := os.Stat(temp)
		switch {
		case err != nil && errors.Is(err, os.ErrNotExist):
			offset = 0
		case err != nil:
			return errs.Classify(err)
		case lst.Size() < offset:
			return errs.New(errs.CodeResumeUnverified, fmt.Sprintf("partial file is shorter (%d) than the confirmed offset (%d)", lst.Size(), offset))
		default:
			lf, err := os.Open(temp)
			if err != nil {
				return errs.Classify(err)
			}
			j.setPhase("verifying-resume")
			verr := verifyTail(rf, lf, offset, e.settings.Get().Transfer.ResumeVerifyKB*1024)
			lf.Close()
			if verr != nil {
				if errs.CodeOf(verr) == errs.CodeResumeUnverified {
					return verr
				}
				return e.wrapIO(j, verr)
			}
		}
	}
	j.progress(offset)

	flags := os.O_WRONLY | os.O_CREATE
	if offset == 0 {
		flags |= os.O_TRUNC
	}
	lf, err := os.OpenFile(temp, flags, 0o644)
	if err != nil {
		return errs.Classify(err)
	}
	defer lf.Close()
	if offset > 0 {
		if err := lf.Truncate(offset); err != nil {
			return errs.Classify(err)
		}
	}

	j.setPhase("transferring")
	buf := make([]byte, eff.ChunkSize)
	pos := offset
	lastPersist := time.Now()
	for pos < size {
		if err := e.ctxErr(j); err != nil {
			return err
		}
		want := int64(len(buf))
		if rem := size - pos; rem < want {
			want = rem
		}
		if err := e.ctl.WaitDown(j.ctx, int(want)); err != nil {
			return e.wrapIO(j, err)
		}
		n, rerr := rf.ReadAt(buf[:want], pos)
		if n > 0 {
			if _, werr := lf.WriteAt(buf[:n], pos); werr != nil {
				return errs.Classify(werr)
			}
			pos += int64(n)
			j.progress(pos)
			if time.Since(lastPersist) >= persistEvery {
				if err := lf.Sync(); err == nil {
					_ = e.store.SetConfirmed(bg, j.id, pos)
				}
				lastPersist = time.Now()
			}
		}
		if rerr != nil && rerr != io.EOF {
			return e.wrapIO(j, rerr)
		}
		if rerr == io.EOF && pos < size {
			return errs.New(errs.CodeSourceChanged, "remote file shrank during download")
		}
	}
	if err := lf.Sync(); err != nil {
		return errs.Classify(err)
	}
	if err := lf.Close(); err != nil {
		return errs.Classify(err)
	}
	_ = e.store.SetConfirmed(bg, j.id, pos)

	j.setPhase("verifying")
	lst, err := os.Stat(temp)
	if err != nil {
		return errs.Classify(err)
	}
	if lst.Size() != size {
		return errs.New(errs.CodeVerifyFailed, fmt.Sprintf("size mismatch after download: %d != %d", lst.Size(), size))
	}
	if cur, err := c.Stat(it.Src); err == nil && (cur.Size() != size || cur.ModTime().Unix() != it.SrcMtime) {
		return errs.New(errs.CodeSourceChanged, "remote file changed during download")
	}
	sum := ""
	if it.Verify {
		lh, err := hashLocal(j.ctx, temp)
		if err != nil {
			return e.wrapIO(j, err)
		}
		rh, err := e.hashRemote(j, it.ServerID, h, it.Src)
		if err != nil {
			return e.wrapIO(j, err)
		}
		if lh != rh {
			return errs.New(errs.CodeVerifyFailed, "SHA-256 mismatch: "+lh+" != "+rh)
		}
		sum = lh
	}
	j.setPhase("finalizing")
	final := it.Dst
	if localExists(final) {
		switch it.Conflict {
		case "overwrite":
		case "skip":
			_ = os.Remove(temp)
			return errSkipped
		default:
			final = localFreeName(final)
			_ = e.store.SetDst(bg, j.id, final)
		}
	}
	if err := os.Rename(temp, final); err != nil {
		return errs.Classify(err)
	}
	_ = os.Chtimes(final, time.Now(), rst.ModTime())
	return e.finish(j, size, sum)
}

// relay copies a file from one server to another through this computer.
// Each side uses its own transfer connection; credentials are never shared
// between servers.
func (e *Engine) relay(j *job, eff settings.Effective) error {
	it := &j.item
	bg := context.Background()
	hs, err := e.openSFTP(j, it.ServerID, eff)
	if err != nil {
		return err
	}
	defer hs.Close()
	hd, err := e.openSFTP(j, it.DestServerID, eff)
	if err != nil {
		return err
	}
	defer hd.Close()
	src, dst := hs.SFTP, hd.SFTP
	j.setPhase("preparing")
	rst, err := src.Stat(it.Src)
	if err != nil {
		return e.wrapIO(j, err)
	}
	if rst.IsDir() {
		return errs.New(errs.CodeInvalid, "source is a folder")
	}
	if err := e.checkSource(j, rst.Size(), rst.ModTime().Unix()); err != nil {
		return err
	}
	size := rst.Size()
	if it.Confirmed > size {
		return errs.New(errs.CodeResumeUnverified, "confirmed offset is beyond the source size")
	}
	if err := dst.MkdirAll(path.Dir(it.Dst)); err != nil {
		return e.wrapIO(j, err)
	}
	if err := e.resolveConflict(j, func(p string) bool { return remoteExists(dst, p) }, func(p string) string { return remoteFreeName(dst, p) }); err != nil {
		return err
	}
	temp := it.Dst + partSuffix
	sf, err := src.Open(it.Src)
	if err != nil {
		return e.wrapIO(j, err)
	}
	defer sf.Close()
	offset := it.Confirmed
	if offset > 0 {
		dstStat, err := dst.Stat(temp)
		switch {
		case err != nil && errors.Is(err, os.ErrNotExist):
			offset = 0
		case err != nil:
			return e.wrapIO(j, err)
		case dstStat.Size() < offset:
			return errs.New(errs.CodeResumeUnverified, "partial file is shorter than the confirmed offset")
		default:
			df, err := dst.Open(temp)
			if err != nil {
				return e.wrapIO(j, err)
			}
			verr := verifyTail(sf, df, offset, e.settings.Get().Transfer.ResumeVerifyKB*1024)
			df.Close()
			if verr != nil {
				if errs.CodeOf(verr) == errs.CodeResumeUnverified {
					return verr
				}
				return e.wrapIO(j, verr)
			}
		}
	}
	j.progress(offset)
	var df *sftp.File
	if offset == 0 {
		df, err = dst.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)
	} else {
		df, err = dst.OpenFile(temp, os.O_WRONLY)
		if err == nil {
			err = df.Truncate(offset)
		}
	}
	if err != nil {
		return e.wrapIO(j, err)
	}
	defer df.Close()
	j.setPhase("transferring")
	buf := make([]byte, eff.ChunkSize)
	pos := offset
	lastPersist := time.Now()
	for pos < size {
		if err := e.ctxErr(j); err != nil {
			return err
		}
		want := int64(len(buf))
		if rem := size - pos; rem < want {
			want = rem
		}
		if err := e.ctl.WaitDown(j.ctx, int(want)); err != nil {
			return e.wrapIO(j, err)
		}
		n, rerr := sf.ReadAt(buf[:want], pos)
		if n > 0 {
			if err := e.ctl.WaitUp(j.ctx, n); err != nil {
				return e.wrapIO(j, err)
			}
			if _, werr := df.WriteAt(buf[:n], pos); werr != nil {
				return e.wrapIO(j, werr)
			}
			pos += int64(n)
			j.progress(pos)
			if time.Since(lastPersist) >= persistEvery {
				_ = e.store.SetConfirmed(bg, j.id, pos)
				lastPersist = time.Now()
			}
		}
		if rerr != nil && rerr != io.EOF {
			return e.wrapIO(j, rerr)
		}
		if rerr == io.EOF && pos < size {
			return errs.New(errs.CodeSourceChanged, "source file shrank during copy")
		}
	}
	if err := df.Close(); err != nil {
		return e.wrapIO(j, err)
	}
	_ = e.store.SetConfirmed(bg, j.id, pos)
	// Like upload/download: a source rewritten during the copy must not be
	// reported as a good copy.
	if cur, err := src.Stat(it.Src); err != nil {
		return e.wrapIO(j, err)
	} else if cur.Size() != size || cur.ModTime().Unix() != it.SrcMtime {
		return errs.New(errs.CodeSourceChanged, "source file changed during copy")
	}
	j.setPhase("verifying")
	dstStat, err := dst.Stat(temp)
	if err != nil {
		return e.wrapIO(j, err)
	}
	if dstStat.Size() != size {
		return errs.New(errs.CodeVerifyFailed, "size mismatch after copy")
	}
	sum := ""
	if it.Verify {
		sh, err := e.hashRemote(j, it.ServerID, hs, it.Src)
		if err != nil {
			return e.wrapIO(j, err)
		}
		dh, err := e.hashRemote(j, it.DestServerID, hd, temp)
		if err != nil {
			return e.wrapIO(j, err)
		}
		if sh != dh {
			return errs.New(errs.CodeVerifyFailed, "SHA-256 mismatch")
		}
		sum = sh
	}
	j.setPhase("finalizing")
	final := it.Dst
	if remoteExists(dst, final) {
		switch it.Conflict {
		case "overwrite":
		case "skip":
			_ = dst.Remove(temp)
			return errSkipped
		default:
			final = remoteFreeName(dst, final)
			_ = e.store.SetDst(bg, j.id, final)
		}
	}
	if err := dst.PosixRename(temp, final); err != nil {
		if remoteExists(dst, final) && it.Conflict == "overwrite" {
			if rerr := dst.Remove(final); rerr != nil {
				return e.wrapIO(j, rerr)
			}
		}
		if err2 := dst.Rename(temp, final); err2 != nil {
			return e.wrapIO(j, err2)
		}
	}
	_ = dst.Chtimes(final, time.Now(), rst.ModTime())
	return e.finish(j, size, sum)
}

// hashLocal computes SHA-256 of a local file.
func hashLocal(ctx context.Context, p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", errs.Classify(err)
	}
	defer f.Close()
	h := sha256.New()
	buf := make([]byte, 1<<20)
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		n, err := f.Read(buf)
		if n > 0 {
			h.Write(buf[:n])
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", errs.Classify(err)
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

var hexRe = regexp.MustCompile(`(?i)\b([0-9a-f]{64})\b`)

// hashRemote asks the server to hash the file (sha256sum, shasum or
// openssl) so the data does not have to travel back over a slow link; if
// none is available it streams the file through SFTP.
func (e *Engine) hashRemote(j *job, server int64, h *sftpx.Handle, p string) (string, error) {
	q := shellq.Quote(p)
	cmd := "sha256sum -- " + q + " 2>/dev/null || shasum -a 256 -- " + q + " 2>/dev/null || openssl dgst -sha256 -r " + q + " 2>/dev/null"
	if res, err := sshx.Exec(j.ctx, h.SSH.Client, cmd, nil); err == nil && res.ExitCode == 0 {
		if m := hexRe.FindStringSubmatch(string(res.Stdout)); m != nil {
			return strings.ToLower(m[1]), nil
		}
	}
	f, err := h.SFTP.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	hh := sha256.New()
	buf := make([]byte, 256*1024)
	var off int64
	for {
		if err := e.ctxErr(j); err != nil {
			return "", err
		}
		if err := e.ctl.WaitDown(j.ctx, len(buf)); err != nil {
			return "", err
		}
		n, err := f.ReadAt(buf, off)
		if n > 0 {
			hh.Write(buf[:n])
			off += int64(n)
			j.lastMove.Store(time.Now().UnixNano())
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(hh.Sum(nil)), nil
}

// cleanupPartial removes the .rxpart of a cancelled transfer, so a
// cancelled upload or server-to-server copy leaves nothing behind. It
// connects if needed (the destination of a relay usually has no open
// browse connection) and retries in the background while the server is
// unreachable.
func (e *Engine) cleanupPartial(it Item) {
	if it.IsDir {
		return
	}
	temp := it.Dst + partSuffix
	switch it.Direction {
	case "download":
		_ = os.Remove(temp)
	case "upload", "relay":
		server := it.ServerID
		if it.Direction == "relay" {
			server = it.DestServerID
		}
		remove := func() error {
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()
			err := e.sftp.Do(ctx, server, 30*time.Second, func(c *sftp.Client) error { return c.Remove(temp) })
			if err == nil || errors.Is(err, os.ErrNotExist) || errs.CodeOf(err) == errs.CodeNotFound {
				return nil
			}
			return err
		}
		if err := remove(); err == nil || !errs.IsTemporary(err) {
			return
		}
		go func() {
			for _, wait := range []time.Duration{30 * time.Second, 2 * time.Minute, 10 * time.Minute} {
				time.Sleep(wait)
				if err := remove(); err == nil || !errs.IsTemporary(err) {
					return
				}
			}
		}()
	}
}
