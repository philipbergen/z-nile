package proofcache_test

import (
	"context"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"znile/internal/proofcache"
)

func TestF0888AC1_ConcurrentWaitersShareRun(t *testing.T) {
	t.Parallel()

	t.Run("concurrent waiters reuse winner passing receipt without duplicate run", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		key := strings.Repeat("a", 64)
		head := strings.Repeat("b", 40)
		blast := strings.Repeat("c", 64)
		const ownerPID = 42001
		const ownerStart = "1700000000.111"

		probe := func(pid int) (string, error) {
			if pid == ownerPID {
				return ownerStart, nil
			}
			return "1700000000.222", nil
		}

		ctx := context.Background()
		winnerRes, err := proofcache.AcquireOrWait(ctx, dir, key, proofcache.KindGateAffected, proofcache.LeaseOptions{
			Timeout:      5 * time.Second,
			PollInterval: 15 * time.Millisecond,
			OwnerPID:     ownerPID,
			OwnerStartID: ownerStart,
			StartIDFunc:  probe,
		})
		if err != nil {
			t.Fatalf("winner AcquireOrWait error = %v", err)
		}
		if winnerRes.Hit || winnerRes.Lease == nil {
			t.Fatalf("winner expected lease acquisition, got hit=%v lease=%v", winnerRes.Hit, winnerRes.Lease)
		}
		if _, err := os.Stat(proofcache.LeasePath(dir, key)); err != nil {
			t.Fatalf("expected active lease file at %s: %v", proofcache.LeasePath(dir, key), err)
		}

		const numWaiters = 3
		var runs atomic.Int32
		runs.Add(1)
		var waited atomic.Int32
		var wg sync.WaitGroup
		waiterHits := make(chan proofcache.AcquireResult, numWaiters)
		waiterErrs := make(chan error, numWaiters)

		for i := 0; i < numWaiters; i++ {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				res, werr := proofcache.AcquireOrWait(ctx, dir, key, proofcache.KindGateAffected, proofcache.LeaseOptions{
					Timeout:      5 * time.Second,
					PollInterval: 15 * time.Millisecond,
					OwnerPID:     ownerPID + 1 + idx,
					OwnerStartID: "1700000000.222",
					StartIDFunc:  probe,
					OnWait: func(owner proofcache.LeaseRecord) {
						if owner.PID == ownerPID {
							waited.Add(1)
						}
					},
				})
				if werr != nil {
					waiterErrs <- werr
					return
				}
				if res.Lease != nil {
					runs.Add(1)
					_ = res.Lease.Release()
				}
				waiterHits <- res
			}(i)
		}

		// Wait until all waiters have observed the active lease before completing the winner's run.
		deadline := time.Now().Add(2 * time.Second)
		for waited.Load() < numWaiters && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
		}
		if got := waited.Load(); got != numWaiters {
			t.Fatalf("expected %d waiters to observe active lease via OnWait, got %d", numWaiters, got)
		}

		ok := proofcache.WriteReceipt(dir, proofcache.Receipt{
			Version:  proofcache.Version,
			Key:      key,
			Kind:     proofcache.KindGateAffected,
			OK:       true,
			Head:     head,
			BlastSHA: blast,
		})
		if !ok {
			t.Fatalf("WriteReceipt failed")
		}
		if err := winnerRes.Lease.Release(); err != nil {
			t.Fatalf("winner Release error = %v", err)
		}

		wg.Wait()
		close(waiterErrs)
		close(waiterHits)
		for werr := range waiterErrs {
			t.Fatalf("waiter returned error: %v", werr)
		}
		if got := runs.Load(); got != 1 {
			t.Fatalf("expected exactly 1 proof run, got %d", got)
		}
		count := 0
		for res := range waiterHits {
			count++
			if !res.Hit || res.Lease != nil {
				t.Fatalf("waiter %d expected hit without lease, got hit=%v lease=%v", count, res.Hit, res.Lease)
			}
			if res.Receipt.Key != key || res.Receipt.Head != head || res.Receipt.BlastSHA != blast {
				t.Fatalf("waiter %d got unexpected receipt %+v", count, res.Receipt)
			}
		}
		if count != numWaiters {
			t.Fatalf("expected %d waiter results, got %d", numWaiters, count)
		}
	})

	t.Run("waiter takes over cleanly when winner fails and releases without receipt", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		key := strings.Repeat("d", 64)
		const pidA = 43001
		const pidB = 43002
		probe := func(pid int) (string, error) { return "1700000000.333", nil }

		resA, err := proofcache.AcquireOrWait(context.Background(), dir, key, proofcache.KindItemCheck, proofcache.LeaseOptions{
			Timeout:      5 * time.Second,
			PollInterval: 15 * time.Millisecond,
			OwnerPID:     pidA,
			OwnerStartID: "1700000000.333",
			StartIDFunc:  probe,
		})
		if err != nil || resA.Lease == nil {
			t.Fatalf("owner A acquire failed: res=%+v err=%v", resA, err)
		}

		waitStarted := make(chan struct{}, 1)
		resBCh := make(chan proofcache.AcquireResult, 1)
		errBCh := make(chan error, 1)
		go func() {
			res, werr := proofcache.AcquireOrWait(context.Background(), dir, key, proofcache.KindItemCheck, proofcache.LeaseOptions{
				Timeout:      5 * time.Second,
				PollInterval: 15 * time.Millisecond,
				OwnerPID:     pidB,
				OwnerStartID: "1700000000.333",
				StartIDFunc:  probe,
				OnWait: func(proofcache.LeaseRecord) {
					select {
					case waitStarted <- struct{}{}:
					default:
					}
				},
			})
			if werr != nil {
				errBCh <- werr
				return
			}
			resBCh <- res
		}()

		select {
		case <-waitStarted:
		case <-time.After(2 * time.Second):
			t.Fatalf("waiter B did not enter wait state")
		}

		// Owner A fails without writing a receipt and releases.
		if err := resA.Lease.Release(); err != nil {
			t.Fatalf("owner A release error = %v", err)
		}

		select {
		case werr := <-errBCh:
			t.Fatalf("waiter B error = %v", werr)
		case resB := <-resBCh:
			if resB.Hit || resB.Lease == nil {
				t.Fatalf("waiter B expected lease acquisition after winner failure, got hit=%v lease=%v", resB.Hit, resB.Lease)
			}
			if resB.Lease.Record().PID != pidB {
				t.Fatalf("waiter B lease pid = %d, want %d", resB.Lease.Record().PID, pidB)
			}
			_ = resB.Lease.Release()
		case <-time.After(2 * time.Second):
			t.Fatalf("waiter B did not acquire lease after owner A released")
		}
	})

	t.Run("existing receipt returns fast-path hit without creating lock file", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		key := strings.Repeat("e", 64)
		head := strings.Repeat("1", 40)
		blast := strings.Repeat("2", 64)
		if !proofcache.WriteReceipt(dir, proofcache.Receipt{
			Version:  proofcache.Version,
			Key:      key,
			Kind:     proofcache.KindPromoteCheck,
			OK:       true,
			Head:     head,
			BlastSHA: blast,
		}) {
			t.Fatalf("WriteReceipt failed")
		}
		res, err := proofcache.AcquireOrWait(context.Background(), dir, key, proofcache.KindPromoteCheck, proofcache.LeaseOptions{
			Timeout:      time.Second,
			PollInterval: 10 * time.Millisecond,
		})
		if err != nil {
			t.Fatalf("AcquireOrWait error = %v", err)
		}
		if !res.Hit || res.Lease != nil || res.Receipt.Key != key {
			t.Fatalf("expected fast-path hit without lease, got %+v", res)
		}
		if _, err := os.Stat(proofcache.LeasePath(dir, key)); !os.IsNotExist(err) {
			t.Fatalf("expected no lock file on fast-path hit, stat err = %v", err)
		}
	})
}
