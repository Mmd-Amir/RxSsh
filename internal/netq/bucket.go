// Package netq is the bandwidth controller. It rate-limits transfers with
// token buckets and, in smart mode, adapts the upload rate to measured
// latency (a delay-based controller in the spirit of LEDBAT): when queueing
// delay grows the rate backs off multiplicatively, when the link is calm it
// probes upward. Interactive terminal activity temporarily reserves a share
// of the estimated bandwidth so keystrokes are not stuck behind file data.
package netq

import (
	"context"
	"sync"
	"time"
)

// Bucket is a token bucket whose rate can change at any time.
// A rate of 0 means unlimited.
type Bucket struct {
	mu     sync.Mutex
	rate   float64 // bytes per second
	burst  float64
	tokens float64
	last   time.Time
}

func NewBucket(bytesPerSec int64) *Bucket {
	b := &Bucket{last: time.Now()}
	b.SetRate(bytesPerSec)
	return b
}

// SetRate changes the refill rate. Burst is kept small (~150 ms of data) so
// the limiter never lets a large block flood the uplink buffer at once.
func (b *Bucket) SetRate(bytesPerSec int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.refill(time.Now())
	b.rate = float64(bytesPerSec)
	if b.rate <= 0 {
		b.rate = 0
		b.tokens = 0
		return
	}
	b.burst = b.rate * 0.15
	if b.burst < 8*1024 {
		b.burst = 8 * 1024
	}
	if b.tokens > b.burst {
		b.tokens = b.burst
	}
}

func (b *Bucket) Rate() int64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return int64(b.rate)
}

func (b *Bucket) refill(now time.Time) {
	if b.rate > 0 {
		b.tokens += now.Sub(b.last).Seconds() * b.rate
		if b.tokens > b.burst {
			b.tokens = b.burst
		}
	}
	b.last = now
}

// Wait blocks until n bytes may be sent. Large requests are paid for by
// going into debt and sleeping it off, which keeps the long-run rate exact.
func (b *Bucket) Wait(ctx context.Context, n int) error {
	if n <= 0 {
		return nil
	}
	b.mu.Lock()
	now := time.Now()
	b.refill(now)
	if b.rate <= 0 {
		b.mu.Unlock()
		return ctx.Err()
	}
	b.tokens -= float64(n)
	if b.tokens >= 0 {
		b.mu.Unlock()
		return nil
	}
	wait := time.Duration(-b.tokens / b.rate * float64(time.Second))
	b.mu.Unlock()
	if wait > 30*time.Second {
		wait = 30 * time.Second
	}
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
