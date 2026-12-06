package netq

import (
	"context"
	"math"
	"sync"
	"sync/atomic"
	"time"
)

type Mode string

const (
	ModeUnlimited Mode = "unlimited"
	ModeFixed     Mode = "fixed"
	ModeSmart     Mode = "smart"
)

// Config is applied from settings.
type Config struct {
	UploadMode       Mode
	UploadLimit      int64 // bytes/s for fixed mode
	DownloadMode     Mode
	DownloadLimit    int64
	ReservePercent   int
	TerminalPriority bool
	Weak             bool
}

// Snapshot is reported to the UI.
type Snapshot struct {
	UploadRate     int64   `json:"uploadRate"`     // current allowance, 0 = unlimited
	DownloadRate   int64   `json:"downloadRate"`
	UploadSpeed    int64   `json:"uploadSpeed"`    // measured bytes/s
	DownloadSpeed  int64   `json:"downloadSpeed"`
	CapacityUp     int64   `json:"capacityUp"`     // estimated link capacity
	RTTMs          int64   `json:"rttMs"`
	BaseRTTMs      int64   `json:"baseRttMs"`
	JitterMs       int64   `json:"jitterMs"`
	Congested      bool    `json:"congested"`
	Interactive    bool    `json:"interactive"`
	WeakSuggested  bool    `json:"weakSuggested"`
	LossScore      float64 `json:"lossScore"`
	UploadMode     string  `json:"uploadMode"`
	DownloadMode   string  `json:"downloadMode"`
}

const (
	minRate       = 16 * 1024
	smartStartUp  = 256 * 1024
	smartStartWk  = 32 * 1024
	interactiveFor = 3 * time.Second
)

type Controller struct {
	up   *Bucket
	down *Bucket

	mu        sync.Mutex
	cfg       Config
	smartUp   float64
	smartDown float64
	capUp     float64
	capDown   float64
	lastDecr  time.Time

	upBytes   atomic.Int64
	downBytes atomic.Int64
	upSpeed   float64
	downSpeed float64

	rttMu    sync.Mutex
	rtts     []rttSample
	rttEWMA  float64
	jitter   float64
	failures float64 // decaying count of missed keepalives

	lastInteractive atomic.Int64
	activeTransfers atomic.Int32

	stop chan struct{}
}

type rttSample struct {
	at time.Time
	d  time.Duration
}

func NewController(cfg Config) *Controller {
	c := &Controller{up: NewBucket(0), down: NewBucket(0), stop: make(chan struct{})}
	c.Apply(cfg)
	go c.loop()
	return c
}

func (c *Controller) Close() { close(c.stop) }

// Apply updates configuration (called when settings change).
func (c *Controller) Apply(cfg Config) {
	c.mu.Lock()
	prevWeak := c.cfg.Weak
	c.cfg = cfg
	if c.smartUp == 0 || prevWeak != cfg.Weak {
		if cfg.Weak {
			c.smartUp = smartStartWk
			c.smartDown = 128 * 1024
		} else {
			c.smartUp = smartStartUp
			c.smartDown = 1024 * 1024
		}
	}
	c.mu.Unlock()
	c.recompute(time.Now())
}

// WaitUp reserves n bytes of upload allowance.
func (c *Controller) WaitUp(ctx context.Context, n int) error {
	if err := c.up.Wait(ctx, n); err != nil {
		return err
	}
	c.upBytes.Add(int64(n))
	return nil
}

// WaitDown reserves n bytes of download allowance.
func (c *Controller) WaitDown(ctx context.Context, n int) error {
	if err := c.down.Wait(ctx, n); err != nil {
		return err
	}
	c.downBytes.Add(int64(n))
	return nil
}

// MarkInteractive is called on every terminal keystroke.
func (c *Controller) MarkInteractive() { c.lastInteractive.Store(time.Now().UnixNano()) }

func (c *Controller) interactive(now time.Time) bool {
	return now.Sub(time.Unix(0, c.lastInteractive.Load())) < interactiveFor
}

// TransferStarted/TransferDone track whether bulk data is moving.
func (c *Controller) TransferStarted() { c.activeTransfers.Add(1) }
func (c *Controller) TransferDone()    { c.activeTransfers.Add(-1) }
func (c *Controller) Busy() bool       { return c.activeTransfers.Load() > 0 }

// ObserveRTT feeds a round-trip measurement (keepalive/ping replies).
func (c *Controller) ObserveRTT(d time.Duration) {
	if d <= 0 {
		return
	}
	now := time.Now()
	c.rttMu.Lock()
	defer c.rttMu.Unlock()
	c.rtts = append(c.rtts, rttSample{now, d})
	cut := now.Add(-3 * time.Minute)
	i := 0
	for i < len(c.rtts) && c.rtts[i].at.Before(cut) {
		i++
	}
	if i > 0 {
		c.rtts = append(c.rtts[:0], c.rtts[i:]...)
	}
	ms := float64(d.Milliseconds())
	if c.rttEWMA == 0 {
		c.rttEWMA = ms
	} else {
		dev := math.Abs(ms - c.rttEWMA)
		c.jitter = 0.75*c.jitter + 0.25*dev
		c.rttEWMA = 0.7*c.rttEWMA + 0.3*ms
	}
	c.failures *= 0.9
}

// ObserveFailure records a missed keepalive (possible packet loss).
func (c *Controller) ObserveFailure() {
	c.rttMu.Lock()
	c.failures += 1
	c.rttMu.Unlock()
}

func (c *Controller) rttStats() (cur, base, jitter, loss float64) {
	c.rttMu.Lock()
	defer c.rttMu.Unlock()
	if len(c.rtts) == 0 {
		return 0, 0, 0, c.failures
	}
	base = math.MaxFloat64
	for _, s := range c.rtts {
		if v := float64(s.d.Milliseconds()); v < base {
			base = v
		}
	}
	return c.rttEWMA, base, c.jitter, c.failures
}

func (c *Controller) loop() {
	tk := time.NewTicker(500 * time.Millisecond)
	defer tk.Stop()
	lastUp, lastDown := int64(0), int64(0)
	lastT := time.Now()
	for {
		select {
		case <-c.stop:
			return
		case now := <-tk.C:
			upTotal, downTotal := c.upBytes.Load(), c.downBytes.Load()
			dt := now.Sub(lastT).Seconds()
			if dt <= 0 {
				continue
			}
			upRate := float64(upTotal-lastUp) / dt
			downRate := float64(downTotal-lastDown) / dt
			lastUp, lastDown, lastT = upTotal, downTotal, now
			c.mu.Lock()
			c.upSpeed = 0.6*c.upSpeed + 0.4*upRate
			c.downSpeed = 0.6*c.downSpeed + 0.4*downRate
			if upRate > c.capUp {
				c.capUp = upRate
			} else {
				c.capUp *= 0.999 // slowly forget stale peaks
			}
			if downRate > c.capDown {
				c.capDown = downRate
			} else {
				c.capDown *= 0.999
			}
			c.adaptSmart(now, upRate, downRate)
			c.mu.Unlock()
			c.recompute(now)
		}
	}
}

// congested reports queueing delay: current RTT well above the baseline.
func congested(cur, base, jitter float64) bool {
	if cur == 0 || base == 0 {
		return false
	}
	threshold := base*1.6 + 60 + jitter
	return cur > threshold
}

// adaptSmart implements AIMD on queueing delay. Caller holds c.mu.
func (c *Controller) adaptSmart(now time.Time, upRate, downRate float64) {
	cur, base, jitter, loss := c.rttStats()
	cong := congested(cur, base, jitter) || loss > 1.5
	if c.cfg.UploadMode == ModeSmart && c.activeTransfers.Load() > 0 {
		switch {
		case cong:
			if now.Sub(c.lastDecr) > 2*time.Second {
				c.smartUp *= 0.7
				c.lastDecr = now
			}
		case upRate >= c.smartUp*0.8:
			step := c.smartUp * 0.06
			if c.cfg.Weak {
				step = c.smartUp * 0.03
			}
			if step < 4*1024 {
				step = 4 * 1024
			}
			c.smartUp += step
		}
		if c.smartUp < minRate {
			c.smartUp = minRate
		}
		if c.capUp > 0 && c.smartUp > c.capUp*1.25 {
			c.smartUp = c.capUp * 1.25
		}
	}
	if c.cfg.DownloadMode == ModeSmart && c.activeTransfers.Load() > 0 {
		switch {
		case cong:
			if now.Sub(c.lastDecr) > 2*time.Second {
				c.smartDown *= 0.75
				c.lastDecr = now
			}
		case downRate >= c.smartDown*0.8:
			c.smartDown += math.Max(16*1024, c.smartDown*0.08)
		}
		if c.smartDown < minRate {
			c.smartDown = minRate
		}
	}
}

// recompute derives the effective bucket rates.
func (c *Controller) recompute(now time.Time) {
	c.mu.Lock()
	cfg := c.cfg
	smartUp, smartDown := c.smartUp, c.smartDown
	capUp, capDown := c.capUp, c.capDown
	c.mu.Unlock()

	inter := cfg.TerminalPriority && c.interactive(now)
	reserve := float64(cfg.ReservePercent) / 100
	cur, base, jitter, _ := c.rttStats()
	cong := congested(cur, base, jitter)

	var upRate float64
	switch cfg.UploadMode {
	case ModeFixed:
		upRate = float64(cfg.UploadLimit)
		if inter {
			upRate *= 1 - reserve
		}
	case ModeSmart:
		upRate = smartUp
		if inter {
			upRate *= 1 - reserve
		}
	default:
		// Unlimited, but when the user is typing and the link shows queueing
		// delay, briefly cap transfers below the measured capacity.
		if inter && cong && capUp > 0 {
			upRate = capUp * (1 - math.Max(reserve, 0.3))
		}
	}
	var downRate float64
	switch cfg.DownloadMode {
	case ModeFixed:
		downRate = float64(cfg.DownloadLimit)
	case ModeSmart:
		downRate = smartDown
		if inter {
			downRate *= 1 - reserve/2
		}
	default:
		if inter && cong && capDown > 0 {
			downRate = capDown * 0.7
		}
	}
	if upRate > 0 && upRate < minRate/2 {
		upRate = minRate / 2
	}
	if downRate > 0 && downRate < minRate/2 {
		downRate = minRate / 2
	}
	c.up.SetRate(int64(upRate))
	c.down.SetRate(int64(downRate))
}

// Snapshot returns the current state for the status bar.
func (c *Controller) Snapshot() Snapshot {
	now := time.Now()
	cur, base, jitter, loss := c.rttStats()
	c.mu.Lock()
	defer c.mu.Unlock()
	return Snapshot{
		UploadRate:    c.up.Rate(),
		DownloadRate:  c.down.Rate(),
		UploadSpeed:   int64(c.upSpeed),
		DownloadSpeed: int64(c.downSpeed),
		CapacityUp:    int64(c.capUp),
		RTTMs:         int64(cur),
		BaseRTTMs:     int64(base),
		JitterMs:      int64(jitter),
		Congested:     congested(cur, base, jitter),
		Interactive:   c.interactive(now),
		WeakSuggested: SuggestWeak(cur, jitter, loss),
		LossScore:     loss,
		UploadMode:    string(c.cfg.UploadMode),
		DownloadMode:  string(c.cfg.DownloadMode),
	}
}

// SuggestWeak is the adaptive weak-mode heuristic: high latency, heavy
// jitter or repeated missed keepalives.
func SuggestWeak(rttMs, jitterMs, loss float64) bool {
	return rttMs > 450 || jitterMs > 150 || loss > 2.5
}
