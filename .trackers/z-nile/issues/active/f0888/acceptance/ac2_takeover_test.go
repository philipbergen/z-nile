package proofcache_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"znile/internal/proc"
	"znile/internal/proofcache"
)

func seedLeaseFile(t *testing.T, dir string, rec proofcache.LeaseRecord) {
	t.Helper()
	raw, err := proofcache.FormatLease(rec)
	if err != nil {
		t.Fatalf("FormatLease failed: %v", err)
	}
	if err := os.WriteFile(proofcache.LeasePath(dir, rec.Key), raw, 0o600); err != nil {
		t.Fatalf("WriteFile lease failed: %v", err)
	}
}

func TestF0888AC2_DeadOwnerAndMismatchedStartIDTakeover(t *testing.T) {
	t.Parallel()

	t.Run("takes over immediately when lease holds an exited PID", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		key := strings.Repeat("1", 64)
		const deadPID = 99999991
		const newPID = 44001
		const newStart = "1700000100.555"

		seedLeaseFile(t, dir, proofcache.LeaseRecord{
			Version: proofcache.Version,
			Key:     key,
			Kind:    proofcache.KindGateAffected,
			PID:     deadPID,
			StartID: "1700000000.111",
			Token:   strings.Repeat("a", 32),
		})

		probe := func(pid int) (string, error) {
			if pid == deadPID {
				return "", proc.ErrNoSuchProcess
			}
			return newStart, nil
		}

		start := time.Now()
		res, err := proofcache.AcquireOrWait(context.Background(), dir, key, proofcache.KindGateAffected, proofcache.LeaseOptions{
			Timeout:      10 * time.Second,
			PollInterval: 15 * time.Millisecond,
			OwnerPID:     newPID,
			OwnerStartID: newStart,
			StartIDFunc:  probe,
		})
		elapsed := time.Since(start)
		if err != nil {
			t.Fatalf("AcquireOrWait error = %v", err)
		}
		if res.Hit || res.Lease == nil {
			t.Fatalf("expected dead-owner takeover lease, got hit=%v lease=%v", res.Hit, res.Lease)
		}
		defer res.Lease.Release()
		if elapsed > 2*time.Second {
			t.Fatalf("takeover took %v, expected sub-second without waiting for timeout", elapsed)
		}
		if res.Lease.Record().PID != newPID || res.Lease.Record().StartID != newStart {
			t.Fatalf("unexpected taken-over lease record: %+v", res.Lease.Record())
		}
		raw, err := os.ReadFile(proofcache.LeasePath(dir, key))
		if err != nil {
			t.Fatalf("read lease file after takeover: %v", err)
		}
		got, ok := proofcache.ValidateLease(raw, key, proofcache.KindGateAffected)
		if !ok || got.PID != newPID || got.StartID != newStart || got.Token != res.Lease.Record().Token {
			t.Fatalf("on-disk lease mismatch after takeover: ok=%v got=%+v", ok, got)
		}
	})

	t.Run("takes over immediately when owner PID is reused with mismatched start id", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		key := strings.Repeat("2", 64)
		const reusedPID = 44002
		const oldStart = "1700000000.100"
		const reusedStart = "1700000200.999"
		const newPID = 44003
		const newStart = "1700000200.777"

		seedLeaseFile(t, dir, proofcache.LeaseRecord{
			Version: proofcache.Version,
			Key:     key,
			Kind:    proofcache.KindItemCheck,
			PID:     reusedPID,
			StartID: oldStart,
			Token:   strings.Repeat("b", 32),
		})

		probe := func(pid int) (string, error) {
			if pid == reusedPID {
				return reusedStart, nil
			}
			return newStart, nil
		}

		start := time.Now()
		res, err := proofcache.AcquireOrWait(context.Background(), dir, key, proofcache.KindItemCheck, proofcache.LeaseOptions{
			Timeout:      10 * time.Second,
			PollInterval: 15 * time.Millisecond,
			OwnerPID:     newPID,
			OwnerStartID: newStart,
			StartIDFunc:  probe,
		})
		elapsed := time.Since(start)
		if err != nil {
			t.Fatalf("AcquireOrWait error = %v", err)
		}
		if res.Hit || res.Lease == nil {
			t.Fatalf("expected mismatched-start-id takeover lease, got hit=%v lease=%v", res.Hit, res.Lease)
		}
		defer res.Lease.Release()
		if elapsed > 2*time.Second {
			t.Fatalf("takeover took %v, expected sub-second without waiting for timeout", elapsed)
		}
		if res.Lease.Record().PID != newPID {
			t.Fatalf("taken-over lease pid = %d, want %d", res.Lease.Record().PID, newPID)
		}
	})

	t.Run("concurrent waiters racing on dead-owner takeover elect exactly one new owner", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		key := strings.Repeat("3", 64)
		head := strings.Repeat("4", 40)
		blast := strings.Repeat("5", 64)
		const deadPID = 99999992

		seedLeaseFile(t, dir, proofcache.LeaseRecord{
			Version: proofcache.Version,
			Key:     key,
			Kind:    proofcache.KindGateAffected,
			PID:     deadPID,
			StartID: "1700000000.111",
			Token:   strings.Repeat("c", 32),
		})

		probe := func(pid int) (string, error) {
			if pid == deadPID {
				return "", proc.ErrNoSuchProcess
			}
			return "1700000300.123", nil
		}

		const racers = 4
		var acquired atomic.Int32
		var hits atomic.Int32
		var wg sync.WaitGroup
		errCh := make(chan error, racers)
		startGate := make(chan struct{})

		for i := 0; i < racers; i++ {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				<-startGate
				res, err := proofcache.AcquireOrWait(context.Background(), dir, key, proofcache.KindGateAffected, proofcache.LeaseOptions{
					Timeout:      5 * time.Second,
					PollInterval: 15 * time.Millisecond,
					OwnerPID:     45000 + idx,
					OwnerStartID: "1700000300.123",
					StartIDFunc:  probe,
				})
				if err != nil {
					errCh <- err
					return
				}
				if res.Lease != nil {
					acquired.Add(1)
					time.Sleep(40 * time.Millisecond)
					if !proofcache.WriteReceipt(dir, proofcache.Receipt{
						Version:  proofcache.Version,
						Key:      key,
						Kind:     proofcache.KindGateAffected,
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

		close(startGate)
		wg.Wait()
		close(errCh)
		for err := range errCh {
			t.Fatalf("racer error: %v", err)
		}
		if acquired.Load() != 1 || hits.Load() != racers-1 {
			t.Fatalf("expected 1 takeover winner and %d hits, got acquired=%d hits=%d", racers-1, acquired.Load(), hits.Load())
		}
	})

	t.Run("fails closed when liveness probe is inconclusive or start id is empty", func(t *testing.T) {
		t.Parallel()
		if proofcache.EvaluateLiveness(0, "1.1", "1.1", nil) {
			t.Fatalf("pid <= 0 must be dead")
		}
		if proofcache.EvaluateLiveness(123, "1.1", "", proc.ErrNoSuchProcess) {
			t.Fatalf("ErrNoSuchProcess must be dead")
		}
		if !proofcache.EvaluateLiveness(123, "1.1", "", errors.New("eperm")) {
			t.Fatalf("non-ESRCH probe error must fail closed as alive")
		}
		if !proofcache.EvaluateLiveness(123, "", "1.1", nil) {
			t.Fatalf("empty recorded start id must fail closed as alive")
		}
		if !proofcache.EvaluateLiveness(123, "1.1", "", nil) {
			t.Fatalf("empty current start id must fail closed as alive")
		}
		if proofcache.EvaluateLiveness(123, "1.1", "2.2", nil) {
			t.Fatalf("mismatched start ids must be dead")
		}
		if !proofcache.EvaluateLiveness(123, "1.1", "1.1", nil) {
			t.Fatalf("matching start ids must be alive")
		}

		dir := t.TempDir()
		key := strings.Repeat("6", 64)
		seedLeaseFile(t, dir, proofcache.LeaseRecord{
			Version: proofcache.Version,
			Key:     key,
			Kind:    proofcache.KindGateAffected,
			PID:     46001,
			StartID: "1700000000.111",
			Token:   strings.Repeat("d", 32),
		})
		_, err := proofcache.AcquireOrWait(context.Background(), dir, key, proofcache.KindGateAffected, proofcache.LeaseOptions{
			Timeout:      80 * time.Millisecond,
			PollInterval: 15 * time.Millisecond,
			OwnerPID:     46002,
			OwnerStartID: "1700000000.222",
			StartIDFunc: func(int) (string, error) {
				return "", errors.New("sysctl permission denied")
			},
		})
		if !errors.Is(err, proofcache.ErrLeaseTimeout) {
			t.Fatalf("expected ErrLeaseTimeout on inconclusive probe, got %v", err)
		}
	})
}
