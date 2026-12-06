// Package transfer is the transfer engine and transfer queue: chunked,
// streaming, rate-limited, resumable transfers with a persistent queue.
//
// Resume model: data is written to "<name>.rxpart". The confirmed offset in
// SQLite only advances after the destination acknowledged the bytes, so it
// never runs ahead of reality. On resume the engine checks that the source
// is unchanged (size + mtime), that the partial file is at least as long as
// the confirmed offset, and that the last bytes before the offset match the
// source; otherwise it refuses to continue and asks the user. Finished
// files are size-checked, optionally SHA-256 verified, then atomically
// renamed into place.
package transfer

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"rxssh/internal/conn"
	"rxssh/internal/db"
	"rxssh/internal/errs"
	"rxssh/internal/events"
	"rxssh/internal/netq"
	"rxssh/internal/retry"
	"rxssh/internal/settings"
	"rxssh/internal/sftpx"
)

var (
	errPaused    = errors.New("paused")
	errCancelled = errors.New("cancelled")
	errStalled   = errs.New(errs.CodeStalled, "no progress within the stall timeout")
	errSkipped   = errors.New("skipped")
)

type job struct {
	id       int64
	item     Item
	ctx      context.Context
	cancel   context.CancelCauseFunc
	done     chan struct{}
	pos      atomic.Int64 // current position (bytes on destination)
	lastMove atomic.Int64 // unix nano of last progress
	phase    atomic.Value // string
	start    time.Time
	startPos int64

	speedMu   sync.Mutex
	speed     float64
	lastPos   int64
	lastTick  time.Time
	closersMu sync.Mutex
	closers   []func()
}

func (j *job) progress(pos int64) {
	j.pos.Store(pos)
	j.lastMove.Store(time.Now().UnixNano())
}

func (j *job) setPhase(p string) { j.phase.Store(p) }

func (j *job) getPhase() string {
	if v, ok := j.phase.Load().(string); ok {
		return v
	}
	return ""
}

// onCancel registers cleanup that unblocks in-flight I/O when the job is
// paused, cancelled or declared stalled.
func (j *job) onCancel(fn func()) {
	j.closersMu.Lock()
	j.closers = append(j.closers, fn)
	j.closersMu.Unlock()
}

func (j *job) runClosers() {
	j.closersMu.Lock()
	cs := j.closers
	j.closers = nil
	j.closersMu.Unlock()
	for _, c := range cs {
		c()
	}
}

type Engine struct {
	store    *Store
	conns    *conn.Manager
	sftp     *sftpx.Manager
	ctl      *netq.Controller
	bus      *events.Bus
	settings *settings.Manager
	log      *slog.Logger

	mu      sync.Mutex
	running map[int64]*job
	retryAt map[int64]time.Time
	wake    chan struct{}
	stop    chan struct{}
	started bool
}

func NewEngine(d *db.DB, c *conn.Manager, s *sftpx.Manager, ctl *netq.Controller, bus *events.Bus, st *settings.Manager, log *slog.Logger) *Engine {
	return &Engine{
		store: &Store{db: d}, conns: c, sftp: s, ctl: ctl, bus: bus, settings: st, log: log,
		running: map[int64]*job{}, retryAt: map[int64]time.Time{},
		wake: make(chan struct{}, 1), stop: make(chan struct{}),
	}
}

func (e *Engine) Store() *Store { return e.store }

// Start recovers the persisted queue and launches the scheduler.
func (e *Engine) Start(ctx context.Context) error {
	if err := e.store.RecoverOnStart(ctx, e.settings.Get().Transfer.AutoResumeOnStart); err != nil {
		return err
	}
	e.mu.Lock()
	e.started = true
	e.mu.Unlock()
	go e.loop()
	go e.progressLoop()
	return nil
}

func (e *Engine) Stop() {
	select {
	case <-e.stop:
		return
	default:
		close(e.stop)
	}
	e.mu.Lock()
	jobs := make([]*job, 0, len(e.running))
	for _, j := range e.running {
		jobs = append(jobs, j)
	}
	e.mu.Unlock()
	for _, j := range jobs {
		j.cancel(errPaused)
		j.runClosers()
	}
	for _, j := range jobs {
		select {
		case <-j.done:
		case <-time.After(3 * time.Second):
		}
	}
}

func (e *Engine) Wake() {
	select {
	case e.wake <- struct{}{}:
	default:
	}
}

func (e *Engine) loop() {
	tk := time.NewTicker(time.Second)
	defer tk.Stop()
	for {
		select {
		case <-e.stop:
			return
		case <-e.wake:
		case <-tk.C:
		}
		e.schedule()
	}
}

func (e *Engine) schedule() {
	eff := e.conns.Effective()
	e.mu.Lock()
	free := eff.MaxConcurrent - len(e.running)
	e.mu.Unlock()
	if free <= 0 {
		return
	}
	items, err := e.store.Runnable(context.Background(), 64)
	if err != nil {
		return
	}
	now := time.Now()
	for _, it := range items {
		if free <= 0 {
			return
		}
		e.mu.Lock()
		_, busy := e.running[it.ID]
		at, waiting := e.retryAt[it.ID]
		e.mu.Unlock()
		if busy || (waiting && now.Before(at)) {
			continue
		}
		e.launch(it)
		free--
	}
}

func (e *Engine) launch(it Item) {
	ctx, cancel := context.WithCancelCause(context.Background())
	j := &job{id: it.ID, item: it, ctx: ctx, cancel: cancel, done: make(chan struct{}), start: time.Now(), startPos: it.Confirmed}
	j.pos.Store(it.Confirmed)
	j.lastMove.Store(time.Now().UnixNano())
	j.lastPos, j.lastTick = it.Confirmed, time.Now()
	j.setPhase("connecting")
	e.mu.Lock()
	e.running[it.ID] = j
	delete(e.retryAt, it.ID)
	e.mu.Unlock()
	_ = e.store.MarkStarted(context.Background(), it.ID)
	it.Status = StatusRunning
	e.emitUpdate(it.ID)
	go e.run(j)
}

func (e *Engine) run(j *job) {
	e.ctl.TransferStarted()
	defer e.ctl.TransferDone()
	defer close(j.done)
	stopWatch := make(chan struct{})
	go e.watchdog(j, stopWatch)
	go func() {
		<-j.ctx.Done()
		j.runClosers()
	}()

	err := e.execute(j)
	close(stopWatch)
	cause := context.Cause(j.ctx)
	j.cancel(nil)

	e.mu.Lock()
	delete(e.running, j.id)
	e.mu.Unlock()

	bg := context.Background()
	elapsed := time.Since(j.start).Seconds()
	avg := int64(0)
	if elapsed > 0 {
		avg = int64(float64(j.pos.Load()-j.startPos) / elapsed)
	}
	switch {
	case err == nil:
		e.notify(j.id, "completed")
	case errors.Is(err, errSkipped):
		_ = e.store.Complete(bg, j.id, StatusSkipped, j.item.Size, "", "exists", avg)
		e.notify(j.id, "skipped")
	case errors.Is(cause, errPaused):
		_ = e.store.SetConfirmed(bg, j.id, j.pos.Load())
		_ = e.store.SetStatus(bg, j.id, StatusPaused)
	case errors.Is(cause, errCancelled):
		_ = e.store.SetStatus(bg, j.id, StatusCancelled)
		go e.cleanupPartial(j.item)
	default:
		if errors.Is(cause, errStalled) {
			err = errStalled
		}
		e.handleFailure(j, err)
	}
	e.emitUpdate(j.id)
	e.Wake()
}

func (e *Engine) handleFailure(j *job, err error) {
	bg := context.Background()
	ce := errs.Classify(err)
	// j.pos only advances after the destination acknowledged the bytes.
	_ = e.store.SetConfirmed(bg, j.id, j.pos.Load())
	it, gerr := e.store.Get(bg, j.id)
	if gerr != nil {
		return
	}
	attempts := it.Attempts + 1
	st := e.settings.Get()
	if ce.Temporary && (st.Transfer.MaxRetries == 0 || attempts < st.Transfer.MaxRetries) {
		eff := e.conns.Effective()
		b := retry.Backoff{Base: eff.ReconnectBase, Max: eff.ReconnectMax, Factor: 2}
		// Progress made in this attempt resets the backoff ladder.
		n := attempts
		if j.pos.Load() > j.startPos {
			n = 1
		}
		at := time.Now().Add(b.Delay(n))
		e.mu.Lock()
		e.retryAt[j.id] = at
		e.mu.Unlock()
		_ = e.store.Fail(bg, j.id, StatusWaiting, ce, attempts)
		if e.log != nil {
			e.log.Info("transfer waiting for network", "id", j.id, "attempt", attempts, "err", ce.Error())
		}
		// Drop a possibly wedged transfer connection so the retry dials fresh.
		if ce.Code == errs.CodeStalled || ce.Code == errs.CodeTimeout {
			e.conns.CloseLane(j.item.ServerID, conn.LaneTransfer)
			if j.item.DestServerID != 0 {
				e.conns.CloseLane(j.item.DestServerID, conn.LaneTransfer)
			}
		}
		return
	}
	_ = e.store.Fail(bg, j.id, StatusFailed, ce, attempts)
	if e.log != nil {
		e.log.Warn("transfer failed", "id", j.id, "err", ce.Error())
	}
	e.notify(j.id, "failed")
}

// watchdog cancels a job whose position has not moved for the adaptive
// stall timeout. Slow-but-moving transfers are never stopped for taking long.
func (e *Engine) watchdog(j *job, stop <-chan struct{}) {
	tk := time.NewTicker(2 * time.Second)
	defer tk.Stop()
	for {
		select {
		case <-stop:
			return
		case <-tk.C:
			phase := j.getPhase()
			if phase == "verifying" || phase == "finalizing" {
				j.lastMove.Store(time.Now().UnixNano())
				continue
			}
			eff := e.conns.Effective()
			limit := eff.StallTimeout
			// A chunk at a very low limited rate can legitimately take long.
			if rate := e.ctl.Snapshot().UploadRate; rate > 0 {
				if need := time.Duration(float64(eff.ChunkSize)/float64(rate)*6) * time.Second; need > limit {
					limit = need
				}
			}
			if phase == "connecting" {
				limit += eff.ConnectTimeout + eff.AuthTimeout
			}
			last := time.Unix(0, j.lastMove.Load())
			if time.Since(last) > limit {
				j.cancel(errStalled)
				return
			}
		}
	}
}

func (e *Engine) progressLoop() {
	tk := time.NewTicker(300 * time.Millisecond)
	defer tk.Stop()
	for {
		select {
		case <-e.stop:
			return
		case now := <-tk.C:
			e.mu.Lock()
			jobs := make([]*job, 0, len(e.running))
			for _, j := range e.running {
				jobs = append(jobs, j)
			}
			e.mu.Unlock()
			if len(jobs) == 0 {
				continue
			}
			out := make([]map[string]any, 0, len(jobs))
			for _, j := range jobs {
				pos := j.pos.Load()
				j.speedMu.Lock()
				dt := now.Sub(j.lastTick).Seconds()
				if dt > 0 {
					inst := float64(pos-j.lastPos) / dt
					if inst < 0 {
						inst = 0
					}
					if j.speed == 0 {
						j.speed = inst
					} else {
						j.speed = 0.75*j.speed + 0.25*inst
					}
				}
				j.lastPos, j.lastTick = pos, now
				speed := j.speed
				j.speedMu.Unlock()
				eta := int64(-1)
				if speed > 1 && j.item.Size > 0 {
					eta = int64(float64(j.item.Size-pos) / speed)
				}
				elapsed := now.Sub(j.start).Seconds()
				avg := int64(0)
				if elapsed > 0 {
					avg = int64(float64(pos-j.startPos) / elapsed)
				}
				out = append(out, map[string]any{
					"id": j.id, "transferred": pos, "size": j.item.Size, "speed": int64(speed),
					"avgSpeed": avg, "eta": eta, "phase": j.getPhase(),
				})
			}
			e.bus.Emit("transfer:progress", out)
		}
	}
}

func (e *Engine) emitUpdate(id int64) {
	it, err := e.store.Get(context.Background(), id)
	if err != nil {
		return
	}
	e.decorate(&it)
	e.bus.Emit("transfer:update", it)
}

func (e *Engine) notify(id int64, kind string) {
	it, err := e.store.Get(context.Background(), id)
	if err != nil {
		return
	}
	e.bus.Emit("transfer:done", map[string]any{"kind": kind, "item": it})
}

func (e *Engine) decorate(it *Item) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if j, ok := e.running[it.ID]; ok {
		it.Transferred = j.pos.Load()
		it.Phase = j.getPhase()
		it.Status = StatusRunning
	}
	if at, ok := e.retryAt[it.ID]; ok && it.Status == StatusWaiting {
		it.NextRetryAt = at.Unix()
	}
}

// Public queue controls.

func (e *Engine) List(ctx context.Context) ([]Item, error) {
	items, err := e.store.List(ctx, 500)
	if err != nil {
		return nil, err
	}
	for i := range items {
		e.decorate(&items[i])
	}
	return items, nil
}

func (e *Engine) Pause(ctx context.Context, id int64) error {
	e.mu.Lock()
	j, ok := e.running[id]
	e.mu.Unlock()
	if ok {
		j.cancel(errPaused)
		return nil
	}
	it, err := e.store.Get(ctx, id)
	if err != nil {
		return err
	}
	if it.Status == StatusQueued || it.Status == StatusWaiting {
		e.mu.Lock()
		delete(e.retryAt, id)
		e.mu.Unlock()
		if err := e.store.SetStatus(ctx, id, StatusPaused); err != nil {
			return err
		}
		e.emitUpdate(id)
	}
	return nil
}

func (e *Engine) Resume(ctx context.Context, id int64) error {
	it, err := e.store.Get(ctx, id)
	if err != nil {
		return err
	}
	switch it.Status {
	case StatusPaused, StatusFailed, StatusWaiting, StatusCancelled:
		e.mu.Lock()
		delete(e.retryAt, id)
		e.mu.Unlock()
		if err := e.store.Requeue(ctx, id, it.Status != StatusWaiting); err != nil {
			return err
		}
		e.emitUpdate(id)
		e.Wake()
	}
	return nil
}

// Retry retries immediately (resuming from the confirmed offset).
func (e *Engine) Retry(ctx context.Context, id int64) error { return e.Resume(ctx, id) }

// RestartFromZero discards partial data and starts over (offered when a
// resume could not be verified or the source changed).
func (e *Engine) RestartFromZero(ctx context.Context, id int64) error {
	e.mu.Lock()
	_, running := e.running[id]
	e.mu.Unlock()
	if running {
		return errs.New(errs.CodeInvalid, "pause the transfer first")
	}
	it, err := e.store.Get(ctx, id)
	if err != nil {
		return err
	}
	e.cleanupPartial(it)
	if err := e.store.ResetToZero(ctx, id); err != nil {
		return err
	}
	e.emitUpdate(id)
	e.Wake()
	return nil
}

func (e *Engine) Cancel(ctx context.Context, id int64) error {
	e.mu.Lock()
	j, ok := e.running[id]
	delete(e.retryAt, id)
	e.mu.Unlock()
	if ok {
		j.cancel(errCancelled)
		return nil
	}
	it, err := e.store.Get(ctx, id)
	if err != nil {
		return err
	}
	if isActive(it.Status) || it.Status == StatusFailed {
		if err := e.store.SetStatus(ctx, id, StatusCancelled); err != nil {
			return err
		}
		go e.cleanupPartial(it)
		e.emitUpdate(id)
	}
	return nil
}

func (e *Engine) SetPriority(ctx context.Context, id int64, p int) error {
	if p < -10 {
		p = -10
	}
	if p > 10 {
		p = 10
	}
	if err := e.store.SetPriority(ctx, id, p); err != nil {
		return err
	}
	e.emitUpdate(id)
	e.Wake()
	return nil
}

func (e *Engine) Remove(ctx context.Context, id int64) error {
	e.mu.Lock()
	_, running := e.running[id]
	e.mu.Unlock()
	if running {
		return errs.New(errs.CodeInvalid, "cannot remove a running transfer")
	}
	return e.store.Delete(ctx, id)
}

func (e *Engine) PauseAll(ctx context.Context) error {
	e.mu.Lock()
	for _, j := range e.running {
		j.cancel(errPaused)
	}
	e.retryAt = map[int64]time.Time{}
	e.mu.Unlock()
	_, err := e.store.BulkStatus(ctx, []string{StatusQueued, StatusWaiting}, StatusPaused)
	e.bus.Emit("transfer:reload")
	return err
}

func (e *Engine) ResumeAll(ctx context.Context) error {
	_, err := e.store.BulkStatus(ctx, []string{StatusPaused, StatusWaiting}, StatusQueued)
	e.mu.Lock()
	e.retryAt = map[int64]time.Time{}
	e.mu.Unlock()
	e.bus.Emit("transfer:reload")
	e.Wake()
	return err
}

func (e *Engine) ClearFinished(ctx context.Context) error {
	err := e.store.ClearFinished(ctx)
	e.bus.Emit("transfer:reload")
	return err
}

// ActiveCount is used to warn before quitting.
func (e *Engine) ActiveCount() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.running)
}

// RetryNowForServer makes waiting items of server eligible immediately
// (called when a connection to that server is re-established).
func (e *Engine) RetryNowForServer(server int64) {
	items, err := e.store.Runnable(context.Background(), 500)
	if err != nil {
		return
	}
	e.mu.Lock()
	for _, it := range items {
		if it.Status == StatusWaiting && (it.ServerID == server || it.DestServerID == server) {
			delete(e.retryAt, it.ID)
		}
	}
	e.mu.Unlock()
	e.Wake()
}
