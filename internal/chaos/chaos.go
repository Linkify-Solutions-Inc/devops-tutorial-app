// Package chaos implements the four failure-injection endpoints that Part 7's
// incident drills are built on. Every effect is in-memory (plus one marker file
// for slow-start), so it is cheap to reset and safe to run repeatedly. The
// package is inert unless the API registers its handlers, which only happens
// when CHAOS_ENABLED is true.
package chaos

import (
	"context"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"os"
	"sync"
	"sync/atomic"
	"time"
)

// Chaos is a small controller holding the current state of every effect.
type Chaos struct {
	latencyMs    atomic.Int64 // injected latency while > 0
	failPerMille atomic.Int64 // chance (0..1000) a request 500s

	mu      sync.Mutex
	leakers []*leaker

	slowStartFile string
}

type leaker struct {
	cancel context.CancelFunc
}

func New(slowStartFile string) *Chaos {
	return &Chaos{slowStartFile: slowStartFile}
}

// --- latency ---------------------------------------------------------

func (c *Chaos) SetLatency(d time.Duration) { c.latencyMs.Store(d.Milliseconds()) }
func (c *Chaos) Latency() time.Duration     { return time.Duration(c.latencyMs.Load()) * time.Millisecond }

// --- 500 rate (0..1) -------------------------------------------------

func (c *Chaos) SetFailRate(rate float64) {
	if rate < 0 {
		rate = 0
	}
	if rate > 1 {
		rate = 1
	}
	c.failPerMille.Store(int64(rate * 1000))
}

func (c *Chaos) FailRate() float64 { return float64(c.failPerMille.Load()) / 1000 }

// --- memory leak -----------------------------------------------------

// StartLeak spawns a goroutine that pins memory until cancelled. It is
// deliberately aggressive so a container with a memory limit is OOMKilled
// quickly (that is the whole point of the drill).
func (c *Chaos) StartLeak() {
	ctx, cancel := context.WithCancel(context.Background())
	l := &leaker{cancel: cancel}
	c.mu.Lock()
	c.leakers = append(c.leakers, l)
	c.mu.Unlock()

	go func() {
		// Each iteration appends a fresh 10 MiB buffer that nothing can reclaim
		// until this goroutine returns. A small sleep keeps the climb observable
		// on a dashboard before the kernel kills the process.
		var pinned [][]byte
		for {
			select {
			case <-ctx.Done():
				return // returning drops "pinned" and the GC reclaims it
			default:
				pinned = append(pinned, make([]byte, 10<<20))
				time.Sleep(50 * time.Millisecond)
			}
		}
	}()
}

func (c *Chaos) Leaking() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.leakers) > 0
}

func (c *Chaos) stopLeakers() {
	c.mu.Lock()
	leakers := c.leakers
	c.leakers = nil
	c.mu.Unlock()
	for _, l := range leakers {
		l.cancel()
	}
}

// --- slow start ------------------------------------------------------

// ArmSlowStart writes the marker file that makes the NEXT boot take 90s.
func (c *Chaos) ArmSlowStart() error {
	return os.WriteFile(c.slowStartFile, []byte("slow-start\n"), 0o644)
}

func (c *Chaos) SlowStartArmed() bool {
	_, err := os.Stat(c.slowStartFile)
	return err == nil
}

func (c *Chaos) DisarmSlowStart() { _ = os.Remove(c.slowStartFile) }

// WaitSlowStart blocks for the slow-start delay, logging progress, then removes
// the marker so the following boot is fast again. Called once at startup while
// the marker is armed — before the listener opens, so the readiness probe fails
// for the whole delay (the readiness-probe lesson).
func (c *Chaos) WaitSlowStart(ctx context.Context) {
	const (
		total = 90 * time.Second
		step  = 10 * time.Second
	)
	remaining := total
	for remaining > 0 {
		slog.Warn("chaos slow start in progress", "seconds_remaining", remaining/time.Second)
		select {
		case <-ctx.Done():
			return
		case <-time.After(step):
		}
		remaining -= step
	}
	c.DisarmSlowStart()
	slog.Info("chaos slow start complete")
}

// --- reset -----------------------------------------------------------

// Reset clears every effect at once. Individual effects are resettable too, via
// ResetTarget.
func (c *Chaos) Reset() {
	c.latencyMs.Store(0)
	c.failPerMille.Store(0)
	c.stopLeakers()
	c.DisarmSlowStart()
}

// ResetTarget clears a single effect named "latency", "500", "leak" or
// "slow-start".
func (c *Chaos) ResetTarget(target string) {
	switch target {
	case "latency":
		c.latencyMs.Store(0)
	case "500":
		c.failPerMille.Store(0)
	case "leak":
		c.stopLeakers()
	case "slow-start":
		c.DisarmSlowStart()
	}
}

// --- middleware ------------------------------------------------------

// Middleware applies the latency and 500 effects to subsequent requests. It
// deliberately skips the probe and scrape endpoints, so chaos never hides the
// very thing you use to observe it.
func (c *Chaos) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isProtected(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		if d := c.Latency(); d > 0 {
			time.Sleep(d)
		}
		if c.FailRate() > 0 && rand.Float64() < c.FailRate() {
			http.Error(w, "chaos: injected failure", http.StatusInternalServerError)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func isProtected(path string) bool {
	switch path {
	case "/healthz", "/readyz", "/metrics":
		return true
	}
	return false
}
