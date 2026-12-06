// Package retry is the retry manager: exponential backoff with jitter and a
// context-aware sleep. It never busy-loops.
package retry

import (
	"context"
	"math"
	"math/rand/v2"
	"time"
)

type Backoff struct {
	Base   time.Duration
	Max    time.Duration
	Factor float64
}

// Delay returns the wait before attempt n (n starts at 1), using
// "equal jitter": half fixed, half random, so retries from many sessions do
// not synchronize and the minimum gap never collapses to zero.
func (b Backoff) Delay(n int) time.Duration {
	if n < 1 {
		n = 1
	}
	base := b.Base
	if base <= 0 {
		base = time.Second
	}
	maxd := b.Max
	if maxd < base {
		maxd = base
	}
	f := b.Factor
	if f < 1.1 {
		f = 2
	}
	d := float64(base) * math.Pow(f, float64(n-1))
	if d > float64(maxd) || math.IsInf(d, 0) {
		d = float64(maxd)
	}
	half := d / 2
	return time.Duration(half + rand.Float64()*half)
}

// Sleep waits for d or until ctx is done.
func Sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
