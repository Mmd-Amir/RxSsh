package archive

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"rxssh/internal/conn"
	"rxssh/internal/errs"
	"rxssh/internal/retry"
	"rxssh/internal/shellq"
	"rxssh/internal/sshx"
)

// Long archive commands run detached on the server: output goes to a log
// file and the exit status to a status file, inside a private folder
// (${TMPDIR:-/tmp}/rxssh-<id>, mode 700). A dropped SSH connection therefore
// does not stop an extraction half-way. The app follows the folder with short
// polls over whatever connection is available, reconnecting with backoff, and
// resumes reading the log from the last byte it received.

// Job progress events: "archive:progress"
//   {jobId, percent, line?, phase?, checked?, current?, currentPct?, done?, error?, cancelled?, output?, cleaned?}
// phase: checking | running | finishing | reconnecting | retrying

var remoteDirRe = regexp.MustCompile(`^/[^\x00\n]*/rxssh-[0-9a-f]{12}$`)

// runScript is the detached wrapper. $1 is the job folder. TERM/INT stop the
// whole process group (the extractor and any pipeline) and record status 143.
const runScript = `d="$1"
echo $$ > "$d/pid.tmp" && mv -f "$d/pid.tmp" "$d/pid"
trap 'trap "" TERM INT; kill -TERM 0 2>/dev/null; wait; echo 143 > "$d/status.tmp"; mv -f "$d/status.tmp" "$d/status"; exit 143' TERM INT
trap '' HUP
cd / || exit 1
(
%s
) >> "$d/log" 2>&1 < /dev/null &
wait $!
rc=$?
echo "$rc" > "$d/status.tmp"; mv -f "$d/status.tmp" "$d/status"
`

// startScript creates the job folder and starts run.sh (read from stdin)
// exactly once: the "startlock" mkdir is atomic, so a retried start after a
// lost reply never launches a second copy. It also removes finished job
// folders older than two days that an earlier session never cleaned up.
const startScript = `base="${TMPDIR:-/tmp}"; d="$base/rxssh-%s"
for x in "$base"/rxssh-*; do
  [ -d "$x" ] && [ -O "$x" ] && [ ! -L "$x" ] && [ -f "$x/status" ] && [ -n "$(find "$x/status" -mtime +2 2>/dev/null)" ] && rm -rf -- "$x"
done
if [ -d "$d" ]; then { [ -O "$d" ] && [ ! -L "$d" ]; } || exit 3; else mkdir -m 700 -- "$d" || exit 3; fi
if mkdir -- "$d/startlock" 2>/dev/null; then
  cat > "$d/run.sh" || exit 3
  : > "$d/log"
  touch "$d/start"
  if command -v setsid >/dev/null 2>&1; then setsid sh "$d/run.sh" "$d" </dev/null >/dev/null 2>&1 &
  else nohup sh "$d/run.sh" "$d" </dev/null >/dev/null 2>&1 & fi
  i=0; while [ ! -e "$d/pid" ] && [ $i -lt 10 ]; do sleep 1; i=$((i+1)); done
else
  cat > /dev/null
fi
printf 'RXDIR %%s\n' "$d"
`

// pollScript prints "RXJOB <status|-> <logsize> <cursize>" and then up to
// 256 KB of log starting at the given offset.
const pollScript = `d=%s; off=%d; cur=%s
[ -d "$d" ] || { echo "RXJOB gone 0 -1"; exit 0; }
st=-; [ -f "$d/status" ] && st=$(cat "$d/status")
sz=$(wc -c < "$d/log" | tr -d ' ')
cs=-1; if [ -n "$cur" ] && [ -f "$cur" ]; then cs=$(stat -c %%s -- "$cur" 2>/dev/null || wc -c < "$cur" | tr -d ' '); fi
printf 'RXJOB %%s %%s %%s\n' "${st:--}" "$sz" "$cs"
tail -c +$((off+1)) "$d/log" 2>/dev/null | head -c 262144
`

const maxLogChunk = 262144

// remoteRun describes one detached command.
type remoteRun struct {
	server int64
	cmd    string
	// onLine receives every complete log line.
	onLine func(line string)
	// current returns the path of the file being written right now (for
	// byte progress), or "".
	current func() string
	// onTick is called after each poll with the size of current() (-1 if
	// unknown) and the trailing partial line.
	onTick func(curSize int64, partial string)
}

type runResult struct {
	code      int
	tail      []string // last log lines
	partial   string   // trailing line without newline
	cancelled bool
	dir       string
}

// jobState is shared between a job's goroutine and Cancel.
type jobState struct {
	once   sync.Once
	cancel chan struct{}
}

func (j *jobState) stop() { j.once.Do(func() { close(j.cancel) }) }

func (j *jobState) stopped() bool {
	select {
	case <-j.cancel:
		return true
	default:
		return false
	}
}

func newRemoteID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// remoteExec runs a short command on the ops lane.
func (m *Manager) remoteExec(ctx context.Context, server int64, cmd string, stdin string) (*sshx.ExecResult, error) {
	lease, err := m.conns.Acquire(ctx, server, conn.LaneOps)
	if err != nil {
		return nil, err
	}
	defer lease.Release()
	var in *strings.Reader
	if stdin != "" {
		in = strings.NewReader(stdin)
	}
	if in == nil {
		return sshx.Exec(ctx, lease.Client.Client, cmd, nil)
	}
	return sshx.Exec(ctx, lease.Client.Client, cmd, in)
}

// retryExec runs a short command, retrying temporary failures (lost
// connection, timeouts) with backoff until it succeeds, a permanent error
// occurs, giveUp passes, or the job is stopped (when stoppable).
func (m *Manager) retryExec(job *jobState, stoppable bool, server int64, cmd, stdin string, giveUp time.Duration, onRetry func()) (*sshx.ExecResult, error) {
	b := retry.Backoff{Base: 2 * time.Second, Max: 30 * time.Second, Factor: 2}
	deadline := time.Now().Add(giveUp)
	for attempt := 1; ; attempt++ {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		res, err := m.remoteExec(ctx, server, cmd, stdin)
		cancel()
		if err == nil {
			return res, nil
		}
		if !errs.IsTemporary(err) && errs.CodeOf(err) != errs.CodeTimeout && errs.CodeOf(err) != errs.CodeCancelled {
			return nil, err
		}
		if time.Now().After(deadline) {
			return nil, err
		}
		if onRetry != nil {
			onRetry()
		}
		wait := time.NewTimer(b.Delay(attempt))
		var stopCh <-chan struct{}
		if stoppable {
			stopCh = job.cancel
		}
		select {
		case <-wait.C:
		case <-stopCh:
			wait.Stop()
			return nil, errs.New(errs.CodeCancelled, "cancelled")
		}
	}
}

// run starts r detached and follows it until it exits. A user cancel stops
// the remote process group; the result then has cancelled set.
func (m *Manager) run(job *jobState, r remoteRun, onReconnect func(bool)) (runResult, error) {
	id := newRemoteID()
	res, err := m.retryExec(job, true, r.server, fmt.Sprintf(startScript, id), fmt.Sprintf(runScript, r.cmd), 10*time.Minute, func() { onReconnect(true) })
	if err != nil {
		return runResult{}, err
	}
	dir := ""
	for _, l := range strings.Split(string(res.Stdout), "\n") {
		if strings.HasPrefix(l, "RXDIR ") {
			dir = strings.TrimSpace(strings.TrimPrefix(l, "RXDIR "))
		}
	}
	if res.ExitCode != 0 || !remoteDirRe.MatchString(dir) {
		return runResult{}, errs.New(errs.CodeCommandFailed, "could not start the job on the server: "+strings.TrimSpace(string(res.Stderr)))
	}
	out := runResult{dir: dir}
	var (
		off     int64
		pending string
		tail    []string
		killed  bool
	)
	interval := time.Second
	for {
		cur := ""
		if r.current != nil {
			cur = r.current()
		}
		cmd := fmt.Sprintf(pollScript, shellq.Quote(dir), off, shellq.Quote(cur))
		pr, err := m.retryExec(job, false, r.server, cmd, "", 24*time.Hour, func() { onReconnect(true) })
		if err != nil {
			return out, err
		}
		onReconnect(false)
		header, body, _ := strings.Cut(string(pr.Stdout), "\n")
		f := strings.Fields(header)
		if len(f) != 4 || f[0] != "RXJOB" {
			return out, errs.New(errs.CodeCommandFailed, "unexpected job status from the server")
		}
		if f[1] == "gone" {
			return out, errs.New(errs.CodeNotFound, "the job folder on the server disappeared")
		}
		logSize, _ := strconv.ParseInt(f[2], 10, 64)
		curSize, err := strconv.ParseInt(f[3], 10, 64)
		if err != nil {
			curSize = -1
		}
		off += int64(len(body))
		// Split into lines; \r (progress redraws) also ends a line.
		data := pending + body
		pending = ""
		start := 0
		for i := 0; i < len(data); i++ {
			if data[i] == '\n' || data[i] == '\r' {
				line := data[start:i]
				start = i + 1
				if strings.TrimSpace(line) == "" {
					continue
				}
				tail = append(lastN(tail, 199), line)
				if r.onLine != nil {
					r.onLine(line)
				}
			}
		}
		pending = data[start:]
		if r.onTick != nil {
			r.onTick(curSize, pending)
		}
		if job.stopped() && !killed {
			killed = true
			out.cancelled = true
			kill := "p=$(cat " + shellq.Quote(dir+"/pid") + " 2>/dev/null) && [ -n \"$p\" ] && kill -TERM \"$p\" 2>/dev/null; true"
			_, _ = m.retryExec(job, false, r.server, kill, "", 5*time.Minute, nil)
			interval = time.Second
		}
		if f[1] != "-" && off >= logSize {
			out.code, _ = strconv.Atoi(f[1])
			if strings.TrimSpace(pending) != "" {
				tail = append(lastN(tail, 199), pending)
				if r.onLine != nil {
					r.onLine(pending)
				}
			}
			out.tail = tail
			out.partial = pending
			return out, nil
		}
		if int64(len(body)) >= maxLogChunk {
			continue // more log waiting: read it right away
		}
		var stopCh <-chan struct{}
		if !killed {
			stopCh = job.cancel // wake early to send the stop request
		}
		wait := time.NewTimer(interval)
		select {
		case <-wait.C:
		case <-stopCh:
			wait.Stop()
		}
		if interval < 2*time.Second {
			interval += 250 * time.Millisecond
		}
	}
}

// cleanupDir removes a finished job folder (best effort).
func (m *Manager) cleanupDir(job *jobState, server int64, dir string) {
	if !remoteDirRe.MatchString(dir) {
		return
	}
	_, _ = m.retryExec(job, false, server, "rm -rf -- "+shellq.Quote(dir), "", 2*time.Minute, nil)
}

// removeIfNew deletes path only if it is a regular file written after the
// job started (so a file that existed before is never touched). Reports
// whether it was removed.
func (m *Manager) removeIfNew(job *jobState, server int64, dir, p string) bool {
	if !remoteDirRe.MatchString(dir) || p == "" {
		return false
	}
	q := shellq.Quote(p)
	cmd := "[ -f " + q + " ] && [ ! -L " + q + " ] && [ " + q + " -nt " + shellq.Quote(dir+"/start") + " ] && rm -f -- " + q + " && echo removed; true"
	res, err := m.retryExec(job, false, server, cmd, "", 2*time.Minute, nil)
	return err == nil && strings.Contains(string(res.Stdout), "removed")
}
