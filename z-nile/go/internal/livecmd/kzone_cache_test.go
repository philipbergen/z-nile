package livecmd

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"znile/internal/kzone"
)

func TestKzoneCacheTTL(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	now := time.Unix(1700000000, 0)
	c := newKzoneCache(5*time.Second, func() time.Time { return now }, func(context.Context) kzone.Status {
		n := calls.Add(1)
		return kzone.Status{
			Zone:      kzone.ZoneName,
			Available: true,
			Count:     int64(1000 + n),
			Warn:      kzone.DefaultWarn,
			Refuse:    kzone.DefaultRefuse,
			State:     "ok",
		}
	})

	s1 := c.get(context.Background())
	if s1 == nil || s1.Count != 1001 || calls.Load() != 1 {
		t.Fatalf("first call: s=%+v calls=%d", s1, calls.Load())
	}
	// Within TTL: cached value returned without re-reading.
	now = now.Add(4 * time.Second)
	s2 := c.get(context.Background())
	if s2 == nil || s2.Count != 1001 || calls.Load() != 1 {
		t.Fatalf("within TTL: s=%+v calls=%d", s2, calls.Load())
	}
	// At/after TTL: refreshed.
	now = now.Add(1 * time.Second)
	s3 := c.get(context.Background())
	if s3 == nil || s3.Count != 1002 || calls.Load() != 2 {
		t.Fatalf("after TTL: s=%+v calls=%d", s3, calls.Load())
	}
	// Returned pointer is a copy so callers cannot mutate cached state.
	s3.Count = 999999
	s4 := c.get(context.Background())
	if s4 == nil || s4.Count != 1002 {
		t.Fatalf("mutation leaked into cache: s=%+v", s4)
	}
}

func TestKzoneCacheUnavailableReturnsNil(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	now := time.Unix(1700000000, 0)
	c := newKzoneCache(5*time.Second, func() time.Time { return now }, func(context.Context) kzone.Status {
		calls.Add(1)
		return kzone.Status{Zone: kzone.ZoneName, Available: false, State: "unavailable"}
	})
	if got := c.get(context.Background()); got != nil {
		t.Fatalf("expected nil when unavailable, got %+v", got)
	}
	// Unavailable result is still cached within TTL to avoid hammering zprint.
	now = now.Add(2 * time.Second)
	if got := c.get(context.Background()); got != nil || calls.Load() != 1 {
		t.Fatalf("expected cached nil with 1 call, got %+v calls=%d", got, calls.Load())
	}
}

func TestKzoneCacheCanceledContextDoesNotPoison(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	now := time.Unix(1700000000, 0)
	c := newKzoneCache(5*time.Second, func() time.Time { return now }, func(ctx context.Context) kzone.Status {
		n := calls.Add(1)
		if ctx.Err() != nil {
			return kzone.Status{Zone: kzone.ZoneName, Available: false, State: "unavailable"}
		}
		return kzone.Status{
			Zone:      kzone.ZoneName,
			Available: true,
			Count:     int64(2000 + n),
			Warn:      kzone.DefaultWarn,
			Refuse:    kzone.DefaultRefuse,
			State:     "ok",
		}
	})

	// 1. First call with already-canceled context must not cache unavailable.
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if got := c.get(canceled); got != nil {
		t.Fatalf("canceled cold call = %+v, want nil", got)
	}
	// Immediate next valid call must still read and succeed.
	s1 := c.get(context.Background())
	if s1 == nil || !s1.Available {
		t.Fatalf("valid call after canceled cold call = %+v, want available", s1)
	}

	// 2. After TTL expires, a context canceled during read must not overwrite prior cached value.
	prev := s1.Count
	now = now.Add(6 * time.Second)
	var duringReadCancel context.CancelFunc
	c2 := newKzoneCache(5*time.Second, func() time.Time { return now }, func(ctx context.Context) kzone.Status {
		if duringReadCancel != nil {
			duringReadCancel()
			duringReadCancel = nil
			return kzone.Status{Zone: kzone.ZoneName, Available: false, State: "unavailable"}
		}
		return kzone.Status{
			Zone:      kzone.ZoneName,
			Available: true,
			Count:     prev,
			Warn:      kzone.DefaultWarn,
			Refuse:    kzone.DefaultRefuse,
			State:     "ok",
		}
	})
	seed := c2.get(context.Background())
	if seed == nil || seed.Count != prev {
		t.Fatalf("seed = %+v, want count %d", seed, prev)
	}
	now = now.Add(6 * time.Second)
	midCtx, midCancel := context.WithCancel(context.Background())
	duringReadCancel = midCancel
	afterMid := c2.get(midCtx)
	if afterMid == nil || afterMid.Count != prev {
		t.Fatalf("mid-read cancel overwrote cached value: got %+v, want count %d", afterMid, prev)
	}
}
