package chaos

import (
	"path/filepath"
	"testing"
	"time"
)

func newTestChaos(t *testing.T) *Chaos {
	t.Helper()
	return New(filepath.Join(t.TempDir(), "slow-start"))
}

func TestLatencySetAndReset(t *testing.T) {
	c := newTestChaos(t)

	c.SetLatency(250 * time.Millisecond)
	if got := c.Latency(); got != 250*time.Millisecond {
		t.Fatalf("latency = %v, want 250ms", got)
	}

	c.ResetTarget("latency")
	if got := c.Latency(); got != 0 {
		t.Fatalf("after reset latency = %v, want 0", got)
	}
}

func TestFailRateClampedAndReset(t *testing.T) {
	c := newTestChaos(t)

	c.SetFailRate(1.5)
	if got := c.FailRate(); got != 1.0 {
		t.Fatalf("clamped rate = %v, want 1.0", got)
	}

	c.SetFailRate(0.25)
	if got := c.FailRate(); got != 0.25 {
		t.Fatalf("rate = %v, want 0.25", got)
	}

	c.ResetTarget("500")
	if got := c.FailRate(); got != 0 {
		t.Fatalf("after reset rate = %v, want 0", got)
	}
}

func TestSlowStartArmAndReset(t *testing.T) {
	c := newTestChaos(t)

	if c.SlowStartArmed() {
		t.Fatal("slow start should not be armed initially")
	}
	if err := c.ArmSlowStart(); err != nil {
		t.Fatalf("ArmSlowStart: %v", err)
	}
	if !c.SlowStartArmed() {
		t.Fatal("slow start should be armed after ArmSlowStart")
	}

	c.ResetTarget("slow-start")
	if c.SlowStartArmed() {
		t.Fatal("slow start should be disarmed after reset")
	}
}
