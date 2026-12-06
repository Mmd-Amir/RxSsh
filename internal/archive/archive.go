// Package archive is the archive manager: it extracts and creates archives
// directly on the server using tools already installed there. It never
// installs packages.
//
// Extraction is a server-side job in three steps:
//  1. the full member list is streamed and every member validated (Zip Slip,
//     absolute paths, unsafe symlinks), with no output cap and no time limit;
//  2. the total uncompressed size is compared with the free space at the
//     destination;
//  3. the extractor runs detached from the SSH connection (see job.go), so a
//     dropped connection does not interrupt it; progress is reported by bytes,
//     overall and for the member being written;
//  4. it extracts into a hidden staging folder inside the destination and
//     only then moves the result into place, so a cancel or failure leaves
//     nothing behind: everything the job added is removed again.
//
// All arguments are shell-quoted.
package archive

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"rxssh/internal/conn"
	"rxssh/internal/errs"
	"rxssh/internal/events"
	"rxssh/internal/shellq"
	"rxssh/internal/sshx"
)

type Format string

const (
	FZip   Format = "zip"
	FTar   Format = "tar"
	FTarGz Format = "tar.gz"
	FTgz   Format = "tgz"
	FTarBz Format = "tar.bz2"
	FTarXz Format = "tar.xz"
	FGz    Format = "gz"
	F7z    Format = "7z"
	FRar   Format = "rar"
)

// Tools reports which archive utilities exist on the server.
type Tools struct {
	Tar     bool     `json:"tar"`
	Gzip    bool     `json:"gzip"`
	Bzip2   bool     `json:"bzip2"`
	Xz      bool     `json:"xz"`
	Zip     bool     `json:"zip"`
	Unzip   bool     `json:"unzip"`
	SevenZ  string   `json:"sevenZ"` // binary name: 7z, 7za, 7zz or ""
	Unrar   bool     `json:"unrar"`
	Rar     bool     `json:"rar"`
	Bsdtar  bool     `json:"bsdtar"`
	Extract []string `json:"extract"` // formats that can be extracted
	Create  []string `json:"create"`  // formats that can be created
}

type Entry struct {
	Name  string `json:"name"`
	Size  int64  `json:"size"`
	IsDir bool   `json:"isDir"`
	Link  string `json:"link,omitempty"`
}

// Preview is the first part of an archive's contents, for display.
type Preview struct {
	Entries   []Entry `json:"entries"`
	Count     int     `json:"count"`     // entries in Entries
	Size      int64   `json:"size"`      // uncompressed size of those entries
	SizeKnown bool    `json:"sizeKnown"` // the listing tool reports sizes
	Truncated bool    `json:"truncated"` // more entries exist than shown
}

const previewLimit = 1000

// maxTrackedEntries bounds the per-entry size table used for byte progress
// (8 bytes each); larger archives fall back to progress by entry count.
const maxTrackedEntries = 5_000_000

type Manager struct {
	conns *conn.Manager
	bus   *events.Bus

	mu    sync.Mutex
	tools map[int64]cachedTools
	jobs  map[string]*jobState
}

type cachedTools struct {
	t  Tools
	at time.Time
}

func New(c *conn.Manager, bus *events.Bus) *Manager {
	return &Manager{conns: c, bus: bus, tools: map[int64]cachedTools{}, jobs: map[string]*jobState{}}
}

func (m *Manager) exec(ctx context.Context, server int64, cmd string) (*sshx.ExecResult, error) {
	return m.remoteExec(ctx, server, cmd, "")
}

// DetectFormat infers the archive format from a file name.
func DetectFormat(name string) Format {
	n := strings.ToLower(name)
	switch {
	case strings.HasSuffix(n, ".tar.gz"):
		return FTarGz
	case strings.HasSuffix(n, ".tgz"):
		return FTgz
	case strings.HasSuffix(n, ".tar.bz2"), strings.HasSuffix(n, ".tbz2"), strings.HasSuffix(n, ".tbz"):
		return FTarBz
	case strings.HasSuffix(n, ".tar.xz"), strings.HasSuffix(n, ".txz"):
		return FTarXz
	case strings.HasSuffix(n, ".tar"):
		return FTar
	case strings.HasSuffix(n, ".zip"):
		return FZip
	case strings.HasSuffix(n, ".gz"):
		return FGz
	case strings.HasSuffix(n, ".7z"):
		return F7z
	case strings.HasSuffix(n, ".rar"):
		return FRar
	}
	return ""
}

// Tools detects installed utilities (cached for 10 minutes).
func (m *Manager) Tools(ctx context.Context, server int64, refresh bool) (Tools, error) {
	m.mu.Lock()
	if c, ok := m.tools[server]; ok && !refresh && time.Since(c.at) < 10*time.Minute {
		m.mu.Unlock()
		return c.t, nil
	}
	m.mu.Unlock()
	names := []string{"tar", "gzip", "bzip2", "xz", "zip", "unzip", "7z", "7za", "7zz", "unrar", "rar", "bsdtar"}
	var b strings.Builder
	for _, n := range names {
		fmt.Fprintf(&b, "command -v %s >/dev/null 2>&1 && echo %s; ", n, n)
	}
	res, err := m.exec(ctx, server, b.String()+"true")
	if err != nil {
		return Tools{}, err
	}
	have := map[string]bool{}
	for _, l := range strings.Fields(string(res.Stdout)) {
		have[l] = true
	}
	t := Tools{Tar: have["tar"], Gzip: have["gzip"], Bzip2: have["bzip2"], Xz: have["xz"], Zip: have["zip"], Unzip: have["unzip"],
		Unrar: have["unrar"], Rar: have["rar"], Bsdtar: have["bsdtar"]}
	for _, n := range []string{"7zz", "7z", "7za"} {
		if have[n] {
			t.SevenZ = n
			break
		}
	}
	add := func(list *[]string, ok bool, f ...Format) {
		if ok {
			for _, x := range f {
				*list = append(*list, string(x))
			}
		}
	}
	add(&t.Extract, t.Unzip || t.SevenZ != "" || t.Bsdtar, FZip)
	add(&t.Extract, t.Tar, FTar)
	add(&t.Extract, t.Tar && t.Gzip, FTarGz, FTgz)
	add(&t.Extract, t.Tar && t.Bzip2, FTarBz)
	add(&t.Extract, t.Tar && t.Xz, FTarXz)
	add(&t.Extract, t.Gzip, FGz)
	add(&t.Extract, t.SevenZ != "", F7z)
	add(&t.Extract, t.Unrar || t.SevenZ != "" || t.Bsdtar, FRar)
	add(&t.Create, t.Zip || t.SevenZ != "", FZip)
	add(&t.Create, t.Tar, FTar)
	add(&t.Create, t.Tar && t.Gzip, FTarGz, FTgz)
	add(&t.Create, t.Tar && t.Bzip2, FTarBz)
	add(&t.Create, t.Tar && t.Xz, FTarXz)
	add(&t.Create, t.Gzip, FGz)
	add(&t.Create, t.SevenZ != "", F7z)
	add(&t.Create, t.Rar, FRar)
	m.mu.Lock()
	m.tools[server] = cachedTools{t, time.Now()}
	m.mu.Unlock()
	return t, nil
}

func has(list []string, f Format) bool {
	for _, x := range list {
		if x == string(f) {
			return true
		}
	}
	return false
}

func toolMissing(f Format) error {
	return errs.New(errs.CodeToolMissing, "no tool available on the server for "+string(f)).WithParam("format", string(f))
}

// List returns the first entries of an archive for display. It stops
// reading after previewLimit entries, so it is quick even for huge archives.
func (m *Manager) List(ctx context.Context, server int64, archivePath string) (Preview, error) {
	p, err := shellq.CleanRemote(archivePath)
	if err != nil {
		return Preview{}, errs.Wrap(errs.CodeInvalid, err)
	}
	f := DetectFormat(p)
	if f == "" {
		return Preview{}, errs.New(errs.CodeUnsupported, "unknown archive format")
	}
	t, err := m.Tools(ctx, server, false)
	if err != nil {
		return Preview{}, err
	}
	if !has(t.Extract, f) {
		return Preview{}, toolMissing(f)
	}
	if f == FGz {
		name := strings.TrimSuffix(path.Base(p), path.Ext(p))
		return Preview{Entries: []Entry{{Name: name}}, Count: 1}, nil
	}
	pv := Preview{Entries: []Entry{}}
	sized, err := m.scan(ctx, server, p, f, t, func(e Entry) error {
		if pv.Count >= previewLimit {
			pv.Truncated = true
			return errStopScan
		}
		pv.Entries = append(pv.Entries, e)
		pv.Count++
		if !e.IsDir {
			pv.Size += e.Size
		}
		return nil
	})
	pv.SizeKnown = sized
	if err != nil {
		return Preview{}, err
	}
	return pv, nil
}

// validateEntry rejects a member that would escape the extraction folder or
// a symlink pointing outside it.
func validateEntry(e Entry) error {
	if !shellq.SafeArchiveEntry(e.Name) {
		return errs.New(errs.CodeUnsafeArchive, "unsafe path in archive: "+e.Name).WithParam("entry", e.Name)
	}
	if e.Link != "" {
		if e.Link == "?" {
			return errs.New(errs.CodeUnsafeArchive, "archive contains a symlink whose target cannot be verified: "+e.Name).WithParam("entry", e.Name)
		}
		target := e.Link
		if strings.HasPrefix(target, "/") {
			return errs.New(errs.CodeUnsafeArchive, "absolute symlink in archive: "+e.Name+" -> "+target).WithParam("entry", e.Name)
		}
		joined := path.Clean(path.Join(path.Dir(strings.TrimSuffix(e.Name, "/")), target))
		if joined == ".." || strings.HasPrefix(joined, "../") {
			return errs.New(errs.CodeUnsafeArchive, "symlink escapes archive: "+e.Name+" -> "+target).WithParam("entry", e.Name)
		}
	}
	return nil
}

// Validate checks a list of members (see validateEntry).
func Validate(entries []Entry) error {
	for _, e := range entries {
		if err := validateEntry(e); err != nil {
			return err
		}
	}
	return nil
}

type ExtractRequest struct {
	ServerID  int64  `json:"serverId"`
	Archive   string `json:"archive"`
	Dest      string `json:"dest"`
	Mode      string `json:"mode"` // here | folder | custom
	Overwrite bool   `json:"overwrite"`
}

type CompressRequest struct {
	ServerID int64    `json:"serverId"`
	Paths    []string `json:"paths"`
	Output   string   `json:"output"` // full remote path of the archive
	Format   string   `json:"format"`
	Level    int      `json:"level"` // 1..9, 0 = default
}

func newJobID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (m *Manager) newJob() (string, *jobState) {
	id := newJobID()
	j := &jobState{cancel: make(chan struct{})}
	m.mu.Lock()
	m.jobs[id] = j
	m.mu.Unlock()
	return id, j
}

func (m *Manager) endJob(id string) {
	m.mu.Lock()
	delete(m.jobs, id)
	m.mu.Unlock()
}

// Cancel stops a running archive job (and its process on the server).
func (m *Manager) Cancel(id string) {
	m.mu.Lock()
	j, ok := m.jobs[id]
	m.mu.Unlock()
	if ok {
		j.stop()
	}
}

// emitter throttles progress events of one job.
type emitter struct {
	m     *Manager
	id    string
	last  time.Time
	phase string
}

func (e *emitter) progress(pct int, phase, line string, force bool) {
	if !force && phase == e.phase && time.Since(e.last) < 150*time.Millisecond {
		return
	}
	e.last = time.Now()
	e.phase = phase
	payload := map[string]any{"jobId": e.id, "percent": pct, "phase": phase}
	if line != "" {
		payload["line"] = line
	}
	e.m.bus.Emit("archive:progress", payload)
}

// checked reports how many members have been validated so far.
func (e *emitter) checked(n int) {
	if time.Since(e.last) < 250*time.Millisecond {
		return
	}
	e.last = time.Now()
	e.phase = "checking"
	e.m.bus.Emit("archive:progress", map[string]any{"jobId": e.id, "percent": -1, "phase": "checking", "checked": n})
}

// tick reports overall progress plus the member being written and how far
// it has got.
func (e *emitter) tick(pct int, current string, currentPct int) {
	if time.Since(e.last) < 150*time.Millisecond {
		return
	}
	e.last = time.Now()
	e.phase = "running"
	payload := map[string]any{"jobId": e.id, "percent": pct, "phase": "running"}
	if current != "" {
		payload["current"] = current
		payload["currentPct"] = currentPct
	}
	e.m.bus.Emit("archive:progress", payload)
}

type doneInfo struct {
	err       error
	cancelled bool
	output    []string
	// cleaned: after a cancel or failure, everything this job wrote was
	// removed again.
	cleaned bool
}

func (e *emitter) done(d doneInfo) {
	payload := map[string]any{"jobId": e.id, "percent": 100, "done": true}
	if len(d.output) > 0 {
		payload["output"] = strings.Join(lastN(d.output, 30), "\n")
	}
	if d.cancelled {
		payload["cancelled"] = true
	}
	if d.err != nil {
		payload["error"] = errs.Wire(d.err).Error()
		if errs.CodeOf(d.err) == errs.CodeCancelled {
			payload["cancelled"] = true
		}
	}
	if d.cleaned {
		payload["cleaned"] = true
	}
	e.m.bus.Emit("archive:progress", payload)
}

// failure turns a non-zero exit into a classified error using the log tail.
func failure(code int, tail []string) error {
	msg := strings.Join(lastN(tail, 8), "\n")
	low := strings.ToLower(msg)
	switch {
	case strings.Contains(low, "no space left"):
		return errs.New(errs.CodeDiskFull, msg)
	case strings.Contains(low, "permission denied"):
		return errs.New(errs.CodePermission, msg)
	case code == 17 && strings.Contains(low, "output exists"):
		return errs.New(errs.CodeExists, msg)
	}
	return errs.New(errs.CodeCommandFailed, fmt.Sprintf("exit code %d\n%s", code, msg))
}

func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for v := n / unit; v >= unit; v /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}

// ---------------------------------------------------------------- extract

// extractTool names the program that will run, for log parsing.
func extractTool(f Format, t Tools) string {
	switch f {
	case FTar, FTarGz, FTgz, FTarBz, FTarXz:
		return "tar"
	case FZip:
		switch {
		case t.Unzip:
			return "unzip"
		case t.SevenZ != "":
			return "7z"
		}
		return "bsdtar"
	case F7z:
		return "7z"
	case FRar:
		switch {
		case t.Unrar:
			return "unrar"
		case t.SevenZ != "":
			return "7z"
		}
		return "bsdtar"
	case FGz:
		return "gzip"
	}
	return ""
}

// extractCommand builds the command that extracts archive p into the empty
// staging folder out. unzipNoBombCheck disables Info-ZIP's overlap
// heuristic (used only for the retry described in extractJob).
func extractCommand(tool string, f Format, t Tools, p, out string, unzipNoBombCheck bool) string {
	q, oq := shellq.Quote(p), shellq.Quote(out)
	switch tool {
	case "tar":
		flag := map[Format]string{FTar: "", FTarGz: "-z ", FTgz: "-z ", FTarBz: "-j ", FTarXz: "-J "}[f]
		return "tar " + flag + "-xvf " + q + " -C " + oq + " --no-same-owner"
	case "unzip":
		env := ""
		if unzipNoBombCheck {
			env = "UNZIP_DISABLE_ZIPBOMB_DETECTION=TRUE "
		}
		return env + "unzip -o " + q + " -d " + oq
	case "7z":
		return t.SevenZ + " x -bb1 -y -aoa -o" + oq + " -- " + q
	case "unrar":
		return "unrar x -o+ -- " + q + " " + shellq.Quote(out+"/")
	case "bsdtar":
		return "bsdtar -xvf " + q + " -C " + oq
	case "gzip":
		name := gzTargetName(p)
		return "gzip -dc -- " + q + " > " + shellq.Quote(path.Join(out, name)) + " && echo " + shellq.Quote(name)
	}
	return ""
}

// mergeScript moves everything from staging folder $1 into destination $2.
// New files and folders are moved whole (a rename on the same disk); an
// existing folder is merged into; an existing file is replaced only when
// $ow is 1. Every path it creates in the destination is appended
// (NUL-separated) to "$d/moved", so a cancelled job can remove exactly what
// it added. $d is the job folder set by run.sh.
const mergeScript = `merge() {
  for e in "$1"/* "$1"/.[!.]* "$1"/..?*; do
    [ -e "$e" ] || [ -L "$e" ] || continue
    t="$2/${e##*/}"
    if [ -d "$e" ] && [ ! -L "$e" ] && [ -d "$t" ] && [ ! -L "$t" ]; then
      merge "$e" "$t" || return 1
    elif [ -e "$t" ] || [ -L "$t" ]; then
      if [ "$ow" = 1 ] && [ ! -d "$t" ] && [ ! -d "$e" ]; then
        mv -f -- "$e" "$t" || return 1
        printf '%s\000' "$t" >> "$d/moved"
      fi
    else
      mv -- "$e" "$t" || return 1
      printf '%s\000' "$t" >> "$d/moved"
    fi
  done
}
`

func gzTargetName(p string) string {
	name := strings.TrimSuffix(path.Base(p), path.Ext(p))
	if err := shellq.SafeName(name); err != nil {
		return "extracted"
	}
	return name
}

var (
	unzipLogRe  = regexp.MustCompile(`^\s*(?:inflating|extracting|creating|linking):\s+(.+?)\s*(?:\s->\s.*)?$`)
	sevenZLogRe = regexp.MustCompile(`^- (.+)$`)
	bsdtarLogRe = regexp.MustCompile(`^x (.+)$`)
	unrarLogRe  = regexp.MustCompile(`^(?:Extracting|Creating)\s+(.+?)(?:\s+OK)?\s*$`)
	unrarPctRe  = regexp.MustCompile(`[\x08]+\s*\d+%`)
)

// memberFromLog returns the member a log line refers to, as printed.
func memberFromLog(tool, line string) (string, bool) {
	line = strings.TrimRight(line, "\r")
	switch tool {
	case "unzip":
		if m := unzipLogRe.FindStringSubmatch(line); m != nil {
			return m[1], true
		}
	case "tar":
		if line == "" || strings.HasPrefix(line, "tar: ") {
			return "", false
		}
		return line, true
	case "7z":
		if m := sevenZLogRe.FindStringSubmatch(line); m != nil {
			return m[1], true
		}
	case "bsdtar":
		if m := bsdtarLogRe.FindStringSubmatch(line); m != nil {
			return m[1], true
		}
	case "unrar":
		line = strings.ReplaceAll(unrarPctRe.ReplaceAllString(line, ""), "\x08", "")
		if m := unrarLogRe.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
			return m[1], true
		}
	}
	return "", false
}

// Extract checks the request and starts the extraction job; validation,
// the disk-space check and extraction then run in the background and report
// through "archive:progress". Returns the job id.
func (m *Manager) Extract(ctx context.Context, req ExtractRequest) (string, error) {
	p, err := shellq.CleanRemote(req.Archive)
	if err != nil {
		return "", errs.Wrap(errs.CodeInvalid, err)
	}
	f := DetectFormat(p)
	if f == "" {
		return "", errs.New(errs.CodeUnsupported, "unknown archive format")
	}
	t, err := m.Tools(ctx, req.ServerID, false)
	if err != nil {
		return "", err
	}
	if !has(t.Extract, f) {
		return "", toolMissing(f)
	}
	dir := path.Dir(p)
	var dest string
	switch req.Mode {
	case "folder":
		base := path.Base(p)
		for _, suf := range []string{".tar.gz", ".tar.bz2", ".tar.xz", ".tgz", ".tbz2", ".txz", ".tar", ".zip", ".7z", ".rar", ".gz"} {
			if strings.HasSuffix(strings.ToLower(base), suf) {
				base = base[:len(base)-len(suf)]
				break
			}
		}
		if base == "" {
			base = "extracted"
		}
		dest = path.Join(dir, base)
	case "custom":
		dest, err = shellq.CleanRemote(req.Dest)
		if err != nil {
			return "", errs.Wrap(errs.CodeInvalid, err)
		}
	default:
		dest = dir
	}
	id, job := m.newJob()
	go m.extractJob(id, job, req, p, f, t, dest)
	return id, nil
}

func (m *Manager) extractJob(id string, job *jobState, req ExtractRequest, p string, f Format, t Tools, dest string) {
	defer m.endJob(id)
	em := &emitter{m: m, id: id}
	server := req.ServerID

	// 1. Validate every member (streamed, no cap, no time limit).
	em.progress(-1, "checking", "", true)
	var (
		count int
		total int64
		cum   []int64 // cum[i] = bytes of the members before member i
		sized bool
	)
	track := true
	if f == FGz {
		count = 1
	} else {
		ctx, cancel := context.WithCancel(context.Background())
		go func() {
			select {
			case <-job.cancel:
				cancel()
			case <-ctx.Done():
			}
		}()
		var err error
		sized, err = m.scanRetry(ctx, job, server, p, f, t, func(e Entry) error {
			if err := validateEntry(e); err != nil {
				return err
			}
			if track {
				if len(cum) >= maxTrackedEntries {
					track, cum = false, nil
				} else {
					cum = append(cum, total)
				}
			}
			count++
			if !e.IsDir {
				total += e.Size
			}
			em.checked(count)
			return nil
		}, func() { cum, count, total, track = nil, 0, 0, true })
		cancel()
		if job.stopped() {
			em.done(doneInfo{cancelled: true})
			return
		}
		if err != nil {
			em.done(doneInfo{err: err})
			return
		}
		if count == 0 {
			em.done(doneInfo{err: errs.New(errs.CodeUnsafeArchive, "archive contents could not be read for validation")})
			return
		}
	}

	// 2. Enough free space at the destination?
	if sized && total > 0 {
		if free, err := m.freeSpace(job, server, dest); err == nil {
			need := total + int64(count)*4096 // block rounding / metadata
			if need > free {
				em.done(doneInfo{err: errs.New(errs.CodeInsufficientSpace, fmt.Sprintf("need %d bytes, %d free at %s", need, free, dest)).
					WithParam("need", humanBytes(need)).WithParam("free", humanBytes(free))})
				return
			}
		}
	}

	// 3. Extract into a hidden staging folder inside the destination, then
	// move the result into place. Nothing reaches the destination unless
	// extraction finished; a cancel or failure removes everything this job
	// added (the staging folder, anything already moved, and the destination
	// folder itself if this job created it).
	dq := shellq.Quote(dest)
	pre, err := m.retryExec(job, true, server, "if [ -d "+dq+" ]; then echo dir; elif [ -e "+dq+" ] || [ -L "+dq+" ]; then echo file; else echo none; fi", "", 5*time.Minute, nil)
	if err != nil {
		em.done(doneInfo{err: err, cancelled: job.stopped()})
		return
	}
	switch strings.TrimSpace(string(pre.Stdout)) {
	case "file":
		em.done(doneInfo{err: errs.New(errs.CodeExists, "the destination exists and is not a folder: "+dest)})
		return
	case "dir", "none":
	default:
		em.done(doneInfo{err: errs.New(errs.CodeCommandFailed, "could not check the destination folder")})
		return
	}
	created := strings.TrimSpace(string(pre.Stdout)) == "none"
	staging := path.Join(dest, ".rxssh-extract-"+id)
	sq := shellq.Quote(staging)
	// undo builds the rollback; movedList is the (already quoted) path of the
	// job's NUL-separated list of paths moved into the destination.
	undo := func(movedList string) string {
		u := "rm -rf -- " + sq + "; "
		if movedList != "" {
			u += "[ -f " + movedList + " ] && xargs -0 rm -rf -- < " + movedList + "; "
		}
		if created {
			u += "rmdir -- " + dq + " 2>/dev/null; "
		}
		return u + "true"
	}
	const mergeMarker = "__RX_MERGE__"
	script := func(extract string) string {
		ow := "0"
		if req.Overwrite {
			ow = "1"
		}
		var b strings.Builder
		b.WriteString("ow=" + ow + "\n")
		b.WriteString(mergeScript)
		b.WriteString(`undo() { ` + undo(`"$d/moved"`) + `; }` + "\n")
		b.WriteString("rm -rf -- " + sq + "\n")
		b.WriteString("mkdir -p -- " + dq + " && mkdir -- " + sq + " || { undo; exit 1; }\n")
		b.WriteString(extract + "\n")
		b.WriteString("rc=$?\n")
		b.WriteString("if [ $rc != 0 ]; then undo; exit $rc; fi\n")
		b.WriteString("echo " + mergeMarker + "\n")
		b.WriteString("merge " + sq + " " + dq + " || { undo; exit 1; }\n")
		b.WriteString("rm -rf -- " + sq + "\n")
		return b.String()
	}

	tool := extractTool(f, t)
	var (
		mu      sync.Mutex
		seen    int    // members reported in the log
		curPath string // member being written now (inside staging)
		merging bool
	)
	inStaging := func(name string) string {
		var full string
		if strings.HasPrefix(name, "/") {
			full = path.Clean(name)
		} else {
			full = path.Join(staging, name)
		}
		if !shellq.Within(staging, full) || full == staging {
			return ""
		}
		return full
	}
	if tool == "gzip" {
		curPath = path.Join(staging, gzTargetName(p))
	}
	// progressNow returns overall percent, the current member (relative) and
	// its own percent (-1 when unknown). Caller holds mu.
	progressNow := func(curSize int64, inProgress bool) (int, string, int) {
		idx := seen // index of the member being written
		if !inProgress && idx > 0 {
			idx-- // tar/7z print a member when they start it
		}
		rel := ""
		if curPath != "" {
			rel = strings.TrimPrefix(curPath, staging+"/")
		}
		if sized && total > 0 && cum != nil {
			var before, size int64
			if idx < len(cum) {
				before = cum[idx]
				if idx+1 < len(cum) {
					size = cum[idx+1] - before
				} else {
					size = total - before
				}
			} else {
				before = total
			}
			b := before
			cpct := -1
			if curSize > 0 {
				if size > 0 && curSize > size {
					curSize = size
				}
				b += curSize
			}
			if size > 0 && curSize >= 0 {
				cpct = int(curSize * 100 / size)
			}
			return clampPct(b * 100 / total), rel, cpct
		}
		if count > 1 {
			return clampPct(int64(idx) * 100 / int64(count)), rel, -1
		}
		return -1, rel, -1
	}
	reconnect := func(on bool) {
		if on {
			em.progress(-1, "reconnecting", "", true)
		}
	}
	runOnce := func(cmd string) (runResult, error) {
		mu.Lock()
		seen, merging = 0, false
		mu.Unlock()
		return m.run(job, remoteRun{
			server: server,
			cmd:    cmd,
			onLine: func(line string) {
				mu.Lock()
				if strings.TrimSpace(line) == mergeMarker {
					merging = true
					mu.Unlock()
					em.progress(99, "finishing", "", true)
					return
				}
				if name, ok := memberFromLog(tool, line); ok {
					seen++
					curPath = inStaging(name)
				}
				mu.Unlock()
				em.progress(-1, "running", line, false)
			},
			current: func() string {
				mu.Lock()
				defer mu.Unlock()
				if merging {
					return ""
				}
				return curPath
			},
			onTick: func(curSize int64, partial string) {
				mu.Lock()
				if merging {
					mu.Unlock()
					return
				}
				inProgress := false
				if name, ok := memberFromLog(tool, partial); ok && strings.TrimSpace(partial) != "" {
					// unzip/unrar print the name first and finish the line
					// when the member is done: the partial line is current.
					curPath = inStaging(name)
					inProgress = true
				}
				pct, rel, cpct := progressNow(curSize, inProgress)
				mu.Unlock()
				em.tick(pct, rel, cpct)
			},
		}, reconnect)
	}

	res, err := runOnce(script(extractCommand(tool, f, t, p, staging, false)))
	// Info-ZIP on some Ubuntu/Debian releases rejects valid large ZIP64 files
	// as "possible zip bomb". Every member was validated and the declared
	// size fits on disk, so retry once with 7-Zip, or with the heuristic off.
	if err == nil && !res.cancelled && res.code != 0 && tool == "unzip" && strings.Contains(strings.ToLower(strings.Join(res.tail, "\n")), "zip bomb") {
		retryTool, retryCmd := "unzip", extractCommand("unzip", f, t, p, staging, true)
		if t.SevenZ != "" {
			retryTool, retryCmd = "7z", extractCommand("7z", f, t, p, staging, false)
		}
		em.progress(-1, "retrying", "→ "+retryTool, true)
		if res.dir != "" {
			m.cleanupDir(job, server, res.dir)
		}
		mu.Lock()
		tool = retryTool
		mu.Unlock()
		res, err = runOnce(script(retryCmd))
	}

	info := doneInfo{err: err, output: res.tail, cancelled: res.cancelled}
	if err == nil && res.code != 0 && !res.cancelled {
		info.err = failure(res.code, res.tail)
	}
	// 4. On cancel or failure, remove everything this job added. The script
	// already does this for failures; after a cancel (the script was killed)
	// it is done from here. Running it twice is harmless.
	if info.err != nil || info.cancelled {
		moved := ""
		if res.dir != "" {
			moved = shellq.Quote(res.dir + "/moved")
		}
		_, cerr := m.retryExec(job, false, server, undo(moved), "", 10*time.Minute, nil)
		info.cleaned = cerr == nil
	}
	if res.dir != "" {
		m.cleanupDir(job, server, res.dir)
	}
	em.done(info)
}

func clampPct(v int64) int {
	if v < 0 {
		return 0
	}
	if v > 99 {
		return 99
	}
	return int(v)
}

// scanRetry runs scan, starting over after a lost connection (the listing
// restarts from the beginning; reset clears what the callback collected).
func (m *Manager) scanRetry(ctx context.Context, job *jobState, server int64, p string, f Format, t Tools, fn func(Entry) error, reset func()) (bool, error) {
	for attempt := 1; ; attempt++ {
		sized, err := m.scan(ctx, server, p, f, t, fn)
		if err == nil || job.stopped() || !errs.IsTemporary(err) || attempt >= 20 {
			return sized, err
		}
		reset()
		if serr := sleepOrStop(job, time.Duration(attempt)*2*time.Second); serr != nil {
			return sized, serr
		}
	}
}

func sleepOrStop(job *jobState, d time.Duration) error {
	if d > 30*time.Second {
		d = 30 * time.Second
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-job.cancel:
		return errs.New(errs.CodeCancelled, "cancelled")
	}
}

// freeSpace returns the bytes available on the filesystem that will hold
// dest (its nearest existing parent).
func (m *Manager) freeSpace(job *jobState, server int64, dest string) (int64, error) {
	cmd := "p=" + shellq.Quote(dest) + `; while [ ! -d "$p" ]; do p=$(dirname -- "$p"); done; df -Pk -- "$p" | awk 'NR==2 {print $4}'`
	res, err := m.retryExec(job, true, server, cmd, "", 5*time.Minute, nil)
	if err != nil {
		return 0, err
	}
	kb, err := strconv.ParseInt(strings.TrimSpace(string(res.Stdout)), 10, 64)
	if err != nil {
		return 0, errs.New(errs.CodeCommandFailed, "could not read free space")
	}
	return kb * 1024, nil
}

// ---------------------------------------------------------------- compress

// Compress creates an archive from paths that share one parent folder. It
// runs detached like extraction; a failed or cancelled run removes the
// incomplete archive.
func (m *Manager) Compress(ctx context.Context, req CompressRequest) (string, error) {
	if len(req.Paths) == 0 {
		return "", errs.New(errs.CodeInvalid, "nothing selected")
	}
	out, err := shellq.CleanRemote(req.Output)
	if err != nil {
		return "", errs.Wrap(errs.CodeInvalid, err)
	}
	f := Format(req.Format)
	t, err := m.Tools(ctx, req.ServerID, false)
	if err != nil {
		return "", err
	}
	if !has(t.Create, f) {
		return "", toolMissing(f)
	}
	parent := ""
	names := make([]string, 0, len(req.Paths))
	for _, raw := range req.Paths {
		p, err := shellq.CleanRemote(raw)
		if err != nil || p == "/" {
			return "", errs.New(errs.CodeInvalid, "invalid path")
		}
		d := path.Dir(p)
		if parent == "" {
			parent = d
		} else if parent != d {
			return "", errs.New(errs.CodeInvalid, "all items must be in the same folder")
		}
		names = append(names, shellq.Quote("./"+path.Base(p)))
	}
	lvl := req.Level
	if lvl < 1 || lvl > 9 {
		lvl = 6
	}
	exists := "[ -e " + shellq.Quote(out) + " ] && { echo 'output exists' >&2; exit 17; }; "
	cd := "cd -- " + shellq.Quote(parent) + " && "
	o := shellq.Quote(out)
	list := strings.Join(names, " ")
	var cmd string
	switch f {
	case FZip:
		if t.Zip {
			cmd = exists + cd + fmt.Sprintf("zip -r -%d %s %s", lvl, o, list)
		} else {
			cmd = exists + cd + fmt.Sprintf("%s a -bb1 -tzip -mx=%d %s -- %s", t.SevenZ, lvl, o, list)
		}
	case FTar:
		cmd = exists + cd + "tar -cvf " + o + " " + list
	case FTarGz, FTgz:
		cmd = exists + cd + fmt.Sprintf("{ { tar -cvf - %s 2>&3 || echo rx_tar_failed >&3; } | gzip -%d > %s; } 3>&1", list, lvl, o)
	case FTarBz:
		cmd = exists + cd + fmt.Sprintf("{ { tar -cvf - %s 2>&3 || echo rx_tar_failed >&3; } | bzip2 -%d > %s; } 3>&1", list, lvl, o)
	case FTarXz:
		cmd = exists + cd + fmt.Sprintf("{ { tar -cvf - %s 2>&3 || echo rx_tar_failed >&3; } | xz -%d > %s; } 3>&1", list, lvl, o)
	case FGz:
		if len(req.Paths) != 1 {
			return "", errs.New(errs.CodeInvalid, "gzip compresses a single file")
		}
		cmd = exists + cd + fmt.Sprintf("gzip -%d -c %s > %s && echo done", lvl, list, o)
	case F7z:
		cmd = exists + cd + fmt.Sprintf("%s a -bb1 -mx=%d %s -- %s", t.SevenZ, lvl, o, list)
	case FRar:
		cmd = exists + cd + fmt.Sprintf("rar a -r -m%d %s -- %s", (lvl+1)/2, o, list)
	default:
		return "", errs.New(errs.CodeUnsupported, "unsupported format")
	}
	if f == FTarGz || f == FTgz || f == FTarBz || f == FTarXz {
		// Detect tar failures hidden by the pipe.
		cmd = "( " + cmd + " ) 2>&1 | { fail=0; while IFS= read -r l; do case \"$l\" in rx_tar_failed|gzip:*|bzip2:*|xz:*|*'No space left'*) fail=1;; esac; printf '%s\\n' \"$l\"; done; [ $fail = 0 ]; }"
	}
	countCmd := cd + "find " + list + " 2>/dev/null | head -n 1000000 | wc -l"
	id, job := m.newJob()
	go m.compressJob(id, job, req.ServerID, cmd, countCmd, out)
	return id, nil
}

func (m *Manager) compressJob(id string, job *jobState, server int64, cmd, countCmd, out string) {
	defer m.endJob(id)
	em := &emitter{m: m, id: id}
	em.progress(-1, "checking", "", true)
	total := 0
	if res, err := m.retryExec(job, true, server, countCmd, "", 5*time.Minute, nil); err == nil {
		total, _ = strconv.Atoi(strings.TrimSpace(string(res.Stdout)))
	}
	if job.stopped() {
		em.done(doneInfo{cancelled: true})
		return
	}
	var mu sync.Mutex
	lines := 0
	res, err := m.run(job, remoteRun{
		server: server,
		cmd:    cmd,
		onLine: func(line string) {
			mu.Lock()
			lines++
			n := lines
			mu.Unlock()
			pct := -1
			if total > 0 {
				pct = clampPct(int64(n) * 100 / int64(total))
			}
			em.progress(pct, "running", line, false)
		},
	}, func(on bool) {
		if on {
			em.progress(-1, "reconnecting", "", true)
		}
	})
	info := doneInfo{err: err, output: res.tail, cancelled: res.cancelled}
	if err == nil && res.code != 0 && !res.cancelled {
		info.err = failure(res.code, res.tail)
	}
	if (info.err != nil || info.cancelled) && res.dir != "" && errs.CodeOf(info.err) != errs.CodeExists {
		// The archive was created by this job (an existing file stops it
		// before anything is written), so an incomplete one is removed.
		m.removeIfNew(job, server, res.dir, out)
	}
	if res.dir != "" {
		m.cleanupDir(job, server, res.dir)
	}
	em.done(info)
}
