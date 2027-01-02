package proofcache_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"znile/internal/proofcache"
)

func TestF0888AC3_LeaseSafetyTimeoutAndCallerWiring(t *testing.T) {
	t.Parallel()

	t.Run("refuses symlink at lease path without modifying target", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		key := strings.Repeat("7", 64)
		outside := filepath.Join(t.TempDir(), "victim.txt")
		if err := os.WriteFile(outside, []byte("keep-me"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, proofcache.LeasePath(dir, key)); err != nil {
			t.Fatal(err)
		}

		res, err := proofcache.AcquireOrWait(context.Background(), dir, key, proofcache.KindGateAffected, proofcache.LeaseOptions{
			Timeout:      200 * time.Millisecond,
			PollInterval: 15 * time.Millisecond,
		})
		if err == nil || res.Lease != nil || res.Hit {
			t.Fatalf("expected error on symlink lease path, got res=%+v err=%v", res, err)
		}
		got, rerr := os.ReadFile(outside)
		if rerr != nil || string(got) != "keep-me" {
			t.Fatalf("outside symlink target was modified: err=%v content=%q", rerr, string(got))
		}
		st, lerr := os.Lstat(proofcache.LeasePath(dir, key))
		if lerr != nil || st.Mode()&os.ModeSymlink == 0 {
			t.Fatalf("expected symlink to remain untouched, lstat err=%v mode=%v", lerr, st)
		}
	})

	t.Run("release is idempotent and never removes a successor lease with different token", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		key := strings.Repeat("8", 64)
		probe := func(int) (string, error) { return "1700000400.111", nil }

		resA, err := proofcache.AcquireOrWait(context.Background(), dir, key, proofcache.KindItemCheck, proofcache.LeaseOptions{
			Timeout:      time.Second,
			PollInterval: 15 * time.Millisecond,
			OwnerPID:     47001,
			OwnerStartID: "1700000400.111",
			StartIDFunc:  probe,
		})
		if err != nil || resA.Lease == nil {
			t.Fatalf("owner A acquire failed: res=%+v err=%v", resA, err)
		}

		// Simulate successor B having replaced the lease file with a new token.
		recB := proofcache.LeaseRecord{
			Version: proofcache.Version,
			Key:     key,
			Kind:    proofcache.KindItemCheck,
			PID:     47002,
			StartID: "1700000400.222",
			Token:   strings.Repeat("f", 32),
		}
		rawB, err := proofcache.FormatLease(recB)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(proofcache.LeasePath(dir, key), rawB, 0o600); err != nil {
			t.Fatal(err)
		}

		// Owner A's late Release must not delete Owner B's lease.
		if err := resA.Lease.Release(); err != nil {
			t.Fatalf("owner A Release error = %v", err)
		}
		if err := resA.Lease.Release(); err != nil {
			t.Fatalf("owner A second Release error = %v", err)
		}
		stillRaw, err := os.ReadFile(proofcache.LeasePath(dir, key))
		if err != nil {
			t.Fatalf("owner B lease file was deleted by owner A release: %v", err)
		}
		gotB, ok := proofcache.ValidateLease(stillRaw, key, proofcache.KindItemCheck)
		if !ok || gotB.Token != recB.Token {
			t.Fatalf("owner B lease was corrupted: ok=%v got=%+v", ok, gotB)
		}
	})

	t.Run("honors context cancellation and wait timeout", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		key := strings.Repeat("9", 64)
		probe := func(int) (string, error) { return "1700000500.111", nil }

		ownerRes, err := proofcache.AcquireOrWait(context.Background(), dir, key, proofcache.KindGateAffected, proofcache.LeaseOptions{
			Timeout:      time.Second,
			PollInterval: 15 * time.Millisecond,
			OwnerPID:     48001,
			OwnerStartID: "1700000500.111",
			StartIDFunc:  probe,
		})
		if err != nil || ownerRes.Lease == nil {
			t.Fatalf("owner acquire failed: %v", err)
		}
		defer ownerRes.Lease.Release()

		cancelCtx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err := proofcache.AcquireOrWait(cancelCtx, dir, key, proofcache.KindGateAffected, proofcache.LeaseOptions{
			Timeout:      time.Second,
			PollInterval: 15 * time.Millisecond,
			OwnerPID:     48002,
			OwnerStartID: "1700000500.222",
			StartIDFunc:  probe,
		}); !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context.Canceled, got %v", err)
		}

		if _, err := proofcache.AcquireOrWait(context.Background(), dir, key, proofcache.KindGateAffected, proofcache.LeaseOptions{
			Timeout:      60 * time.Millisecond,
			PollInterval: 15 * time.Millisecond,
			OwnerPID:     48003,
			OwnerStartID: "1700000500.333",
			StartIDFunc:  probe,
		}); !errors.Is(err, proofcache.ErrLeaseTimeout) {
			t.Fatalf("expected ErrLeaseTimeout, got %v", err)
		}
	})

	t.Run("in-process Go callers wire AcquireOrWait and Release", func(t *testing.T) {
		t.Parallel()
		top := os.Getenv("F0888_TOP")
		if top == "" {
			t.Fatalf("F0888_TOP not set")
		}
		for _, rel := range []string{
			"z-nile/go/internal/cmd/deliveryutil/checks.go",
			"z-nile/go/internal/cmd/check/promotecheck.go",
		} {
			raw, err := os.ReadFile(filepath.Join(top, filepath.FromSlash(rel)))
			if err != nil {
				t.Fatalf("read %s: %v", rel, err)
			}
			src := string(raw)
			if !strings.Contains(src, "proofcache.AcquireOrWait(") || !strings.Contains(src, ".Release()") {
				t.Fatalf("%s must wire proofcache.AcquireOrWait and Release", rel)
			}
		}
	})
}
