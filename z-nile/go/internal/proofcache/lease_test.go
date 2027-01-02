package proofcache_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"znile/internal/proc"
	"znile/internal/proofcache"
)

func TestLeaseFormatAndValidate(t *testing.T) {
	t.Parallel()

	key := strings.Repeat("a", 64)
	tok := strings.Repeat("b", 32)

	t.Run("round-trip valid record", func(t *testing.T) {
		t.Parallel()
		in := proofcache.LeaseRecord{
			Version: proofcache.Version,
			Key:     key,
			Kind:    proofcache.KindGateAffected,
			PID:     1234,
			StartID: "1735700000.123456",
			Token:   tok,
		}
		raw, err := proofcache.FormatLease(in)
		if err != nil {
			t.Fatalf("FormatLease error = %v", err)
		}
		got, ok := proofcache.ValidateLease(raw, key, proofcache.KindGateAffected)
		if !ok {
			t.Fatalf("ValidateLease failed for %s", string(raw))
		}
		if got != in {
			t.Fatalf("got %+v, want %+v", got, in)
		}
	})

	t.Run("rejects malformed or mismatched records", func(t *testing.T) {
		t.Parallel()
		badRecs := []proofcache.LeaseRecord{
			{Version: 99, Key: key, Kind: proofcache.KindGateAffected, PID: 1, Token: tok},
			{Version: proofcache.Version, Key: "short", Kind: proofcache.KindGateAffected, PID: 1, Token: tok},
			{Version: proofcache.Version, Key: key, Kind: "", PID: 1, Token: tok},
			{Version: proofcache.Version, Key: key, Kind: "unknown", PID: 1, Token: tok},
			{Version: proofcache.Version, Key: key, Kind: proofcache.KindGateAffected, PID: 0, Token: tok},
			{Version: proofcache.Version, Key: key, Kind: proofcache.KindGateAffected, PID: 1, Token: "short"},
		}
		for i, rec := range badRecs {
			if _, err := proofcache.FormatLease(rec); err == nil {
				t.Errorf("case %d: expected FormatLease error for %+v", i, rec)
			}
		}

		validRaw, err := proofcache.FormatLease(proofcache.LeaseRecord{
			Version: proofcache.Version,
			Key:     key,
			Kind:    proofcache.KindItemCheck,
			PID:     55,
			StartID: "1.2",
			Token:   tok,
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := proofcache.ValidateLease(validRaw, strings.Repeat("f", 64), proofcache.KindItemCheck); ok {
			t.Error("expected ValidateLease false on key mismatch")
		}
		if _, ok := proofcache.ValidateLease(validRaw, key, proofcache.KindFinish); ok {
			t.Error("expected ValidateLease false on kind mismatch")
		}
		if _, ok := proofcache.ValidateLease([]byte("{bad json"), key, proofcache.KindItemCheck); ok {
			t.Error("expected ValidateLease false on bad JSON")
		}
		if _, ok := proofcache.ValidateLease(make([]byte, proofcache.MaxLeaseBytes+1), key, proofcache.KindItemCheck); ok {
			t.Error("expected ValidateLease false on oversized payload")
		}
	})
}

func TestEvaluateLiveness(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		pid      int
		recorded string
		current  string
		err      error
		want     bool
	}{
		{"zero pid is dead", 0, "1.1", "1.1", nil, false},
		{"negative pid is dead", -5, "1.1", "1.1", nil, false},
		{"ESRCH is dead", 42, "1.1", "", proc.ErrNoSuchProcess, false},
		{"wrapped ESRCH is dead", 42, "1.1", "", errors.Join(errors.New("probe"), proc.ErrNoSuchProcess), false},
		{"non-ESRCH error fails closed alive", 42, "1.1", "", errors.New("eperm"), true},
		{"empty recorded start id fails closed alive", 42, "", "1.1", nil, true},
		{"empty current start id fails closed alive", 42, "1.1", "", nil, true},
		{"mismatched start ids is dead", 42, "1.1", "2.2", nil, false},
		{"matching start ids is alive", 42, "1.1", "1.1", nil, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := proofcache.EvaluateLiveness(tc.pid, tc.recorded, tc.current, tc.err)
			if got != tc.want {
				t.Fatalf("EvaluateLiveness(%d, %q, %q, %v) = %v, want %v", tc.pid, tc.recorded, tc.current, tc.err, got, tc.want)
			}
		})
	}
}

func TestAcquireOrWaitInvalidArgs(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	key := strings.Repeat("a", 64)
	if _, err := proofcache.AcquireOrWait(context.Background(), "", key, proofcache.KindItemCheck, proofcache.LeaseOptions{}); err == nil {
		t.Error("expected error for empty dir")
	}
	if _, err := proofcache.AcquireOrWait(context.Background(), dir, "not-a-key", proofcache.KindItemCheck, proofcache.LeaseOptions{}); err == nil {
		t.Error("expected error for invalid key")
	}
	if _, err := proofcache.AcquireOrWait(context.Background(), dir, key, "", proofcache.LeaseOptions{}); err == nil {
		t.Error("expected error for empty kind")
	}
	if _, err := proofcache.AcquireOrWait(context.Background(), dir, key, "bogus", proofcache.LeaseOptions{}); err == nil {
		t.Error("expected error for unknown kind")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("invalid AcquireOrWait touched directory: %v", entries)
	}
}

func TestAcquireOrWaitCorruptLeaseTakeover(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	key := strings.Repeat("c", 64)
	if err := os.WriteFile(proofcache.LeasePath(dir, key), []byte("corrupt-not-json"), 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := proofcache.AcquireOrWait(context.Background(), dir, key, proofcache.KindItemCheck, proofcache.LeaseOptions{
		Timeout:      2 * time.Second,
		PollInterval: 10 * time.Millisecond,
		OwnerPID:     51001,
		OwnerStartID: "1700000900.111",
		StartIDFunc:  func(int) (string, error) { return "1700000900.111", nil },
	})
	if err != nil {
		t.Fatalf("AcquireOrWait on corrupt lease error = %v", err)
	}
	if res.Hit || res.Lease == nil {
		t.Fatalf("expected takeover lease on corrupt file, got %+v", res)
	}
	defer res.Lease.Release()
	if res.Lease.Record().PID != 51001 {
		t.Fatalf("lease pid = %d, want 51001", res.Lease.Record().PID)
	}
}

func TestAcquireOrWaitSymlinkTakeoverLockRefused(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	key := strings.Repeat("d", 64)
	raw, err := proofcache.FormatLease(proofcache.LeaseRecord{
		Version: proofcache.Version,
		Key:     key,
		Kind:    proofcache.KindGateAffected,
		PID:     99999995,
		StartID: "1.1",
		Token:   strings.Repeat("e", 32),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(proofcache.LeasePath(dir, key), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	victim := filepath.Join(t.TempDir(), "victim")
	if err := os.WriteFile(victim, []byte("intact"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(victim, proofcache.TakeoverLockPath(dir)); err != nil {
		t.Fatal(err)
	}

	_, err = proofcache.AcquireOrWait(context.Background(), dir, key, proofcache.KindGateAffected, proofcache.LeaseOptions{
		Timeout:      200 * time.Millisecond,
		PollInterval: 10 * time.Millisecond,
		OwnerPID:     51002,
		OwnerStartID: "2.2",
		StartIDFunc:  func(int) (string, error) { return "", proc.ErrNoSuchProcess },
	})
	if err == nil {
		t.Fatal("expected error when .takeover.lock is a symlink")
	}
	if !strings.Contains(err.Error(), ".takeover.lock") {
		t.Fatalf("error %q should name .takeover.lock path", err.Error())
	}
	got, rerr := os.ReadFile(victim)
	if rerr != nil || string(got) != "intact" {
		t.Fatalf("victim file altered: err=%v content=%q", rerr, string(got))
	}
}

func TestAcquireOrWaitOnWaitInvokedOnce(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	key := strings.Repeat("f", 64)
	probe := func(int) (string, error) { return "1700001000.111", nil }

	ownerRes, err := proofcache.AcquireOrWait(context.Background(), dir, key, proofcache.KindFinish, proofcache.LeaseOptions{
		Timeout:      time.Second,
		PollInterval: 10 * time.Millisecond,
		OwnerPID:     52001,
		OwnerStartID: "1700001000.111",
		StartIDFunc:  probe,
	})
	if err != nil || ownerRes.Lease == nil {
		t.Fatalf("owner acquire failed: %v", err)
	}
	defer ownerRes.Lease.Release()

	var calls atomic.Int32
	_, err = proofcache.AcquireOrWait(context.Background(), dir, key, proofcache.KindFinish, proofcache.LeaseOptions{
		Timeout:      90 * time.Millisecond,
		PollInterval: 10 * time.Millisecond,
		OwnerPID:     52002,
		OwnerStartID: "1700001000.111",
		StartIDFunc:  probe,
		OnWait: func(owner proofcache.LeaseRecord) {
			calls.Add(1)
		},
	})
	if !errors.Is(err, proofcache.ErrLeaseTimeout) {
		t.Fatalf("expected ErrLeaseTimeout, got %v", err)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("OnWait called %d times, want 1", got)
	}
}

func TestAcquireOrWaitConcurrentFreshRace(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	key := strings.Repeat("1", 64)
	head := strings.Repeat("2", 40)
	blast := strings.Repeat("3", 64)
	probe := func(int) (string, error) { return "1700002000.111", nil }

	const n = 5
	var winners atomic.Int32
	var hits atomic.Int32
	var wg sync.WaitGroup
	errCh := make(chan error, n)
	gate := make(chan struct{})

	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-gate
			res, err := proofcache.AcquireOrWait(context.Background(), dir, key, proofcache.KindPromoteCheck, proofcache.LeaseOptions{
				Timeout:      5 * time.Second,
				PollInterval: 10 * time.Millisecond,
				OwnerPID:     53000 + idx,
				OwnerStartID: "1700002000.111",
				StartIDFunc:  probe,
			})
			if err != nil {
				errCh <- err
				return
			}
			if res.Lease != nil {
				winners.Add(1)
				time.Sleep(30 * time.Millisecond)
				if !proofcache.WriteReceipt(dir, proofcache.Receipt{
					Version:  proofcache.Version,
					Key:      key,
					Kind:     proofcache.KindPromoteCheck,
					OK:       true,
					Head:     head,
					BlastSHA: blast,
				}) {
					errCh <- errors.New("WriteReceipt failed")
				}
				_ = res.Lease.Release()
			} else if res.Hit {
				hits.Add(1)
			}
		}(i)
	}
	close(gate)
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatalf("worker error: %v", err)
	}
	if winners.Load() != 1 || hits.Load() != n-1 {
		t.Fatalf("expected 1 winner and %d hits, got winners=%d hits=%d", n-1, winners.Load(), hits.Load())
	}
	if _, err := os.Stat(proofcache.LeasePath(dir, key)); !os.IsNotExist(err) {
		t.Fatalf("expected zero leftover lease files, stat err = %v", err)
	}
}

func TestAcquireOrWaitContendedPollAndSymlinkNoTempFiles(t *testing.T) {
	t.Parallel()

	t.Run("contended polling creates zero temp files", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		key := strings.Repeat("5", 64)
		probe := func(int) (string, error) { return "1700003000.111", nil }

		ownerRes, err := proofcache.AcquireOrWait(context.Background(), dir, key, proofcache.KindGateAffected, proofcache.LeaseOptions{
			Timeout:      time.Second,
			PollInterval: 10 * time.Millisecond,
			OwnerPID:     54001,
			OwnerStartID: "1700003000.111",
			StartIDFunc:  probe,
		})
		if err != nil || ownerRes.Lease == nil {
			t.Fatalf("owner acquire failed: %v", err)
		}
		defer ownerRes.Lease.Release()

		if err := os.Chmod(dir, 0o500); err != nil {
			t.Fatal(err)
		}
		defer os.Chmod(dir, 0o700)

		_, err = proofcache.AcquireOrWait(context.Background(), dir, key, proofcache.KindGateAffected, proofcache.LeaseOptions{
			Timeout:      70 * time.Millisecond,
			PollInterval: 10 * time.Millisecond,
			OwnerPID:     54002,
			OwnerStartID: "1700003000.111",
			StartIDFunc:  probe,
		})
		if !errors.Is(err, proofcache.ErrLeaseTimeout) {
			t.Fatalf("expected ErrLeaseTimeout during read-only contended poll, got %v", err)
		}
		entries, rerr := os.ReadDir(dir)
		if rerr != nil {
			t.Fatal(rerr)
		}
		if len(entries) != 1 || entries[0].Name() != key+".running.lock" {
			t.Fatalf("unexpected files in dir after contended poll: %v", entries)
		}
	})

	t.Run("symlink at lease path is refused without creating temp files", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		key := strings.Repeat("6", 64)
		target := filepath.Join(t.TempDir(), "target")
		if err := os.WriteFile(target, []byte("keep"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, proofcache.LeasePath(dir, key)); err != nil {
			t.Fatal(err)
		}

		if err := os.Chmod(dir, 0o500); err != nil {
			t.Fatal(err)
		}
		defer os.Chmod(dir, 0o700)

		_, err := proofcache.AcquireOrWait(context.Background(), dir, key, proofcache.KindItemCheck, proofcache.LeaseOptions{
			Timeout:      100 * time.Millisecond,
			PollInterval: 10 * time.Millisecond,
		})
		if err == nil {
			t.Fatal("expected error for symlink lease path")
		}
		if !strings.Contains(err.Error(), key+".running.lock") {
			t.Fatalf("error %q should name lease path", err.Error())
		}
		entries, rerr := os.ReadDir(dir)
		if rerr != nil {
			t.Fatal(rerr)
		}
		if len(entries) != 1 || entries[0].Name() != key+".running.lock" {
			t.Fatalf("unexpected files in dir after symlink refusal: %v", entries)
		}
	})
}
