package testsem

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
)

type fakeProbe struct {
	mu   sync.Mutex
	ids  map[int]string
	errs map[int]error
}

func (p *fakeProbe) StartID(pid int) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err, ok := p.errs[pid]; ok {
		return "", err
	}
	if id, ok := p.ids[pid]; ok {
		return id, nil
	}
	return "", proc.ErrNoSuchProcess
}

func TestResolveLimit(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		raw  string
		want int
		bad  bool
	}{
		{"", DefaultLimit, false},
		{"   ", DefaultLimit, false},
		{"1", 1, false},
		{"4", 4, false},
		{" 2 ", 2, false},
		{"0", 0, true},
		{"-1", 0, true},
		{"abc", 0, true},
		{"1.5", 0, true},
	} {
		got, err := ResolveLimit(tc.raw)
		if tc.bad {
			if !errors.Is(err, ErrBadLimit) || !strings.Contains(err.Error(), EnvLimit) {
				t.Fatalf("ResolveLimit(%q) = (%d, %v), want ErrBadLimit naming %s", tc.raw, got, err, EnvLimit)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Fatalf("ResolveLimit(%q) = (%d, %v), want (%d, nil)", tc.raw, got, err, tc.want)
		}
	}
}

func TestResolveDir(t *testing.T) {
	t.Parallel()
	dir, err := ResolveDir([]string{"HOME=/tmp/h", "ZN_HEAVY_TEST_SLOTS_DIR=/tmp/custom/slots"})
	if err != nil || dir != "/tmp/custom/slots" {
		t.Fatalf("explicit dir = (%q, %v)", dir, err)
	}
	if _, err := ResolveDir([]string{"ZN_HEAVY_TEST_SLOTS_DIR=relative/slots"}); !errors.Is(err, ErrBadDir) || !strings.Contains(err.Error(), EnvDir) {
		t.Fatalf("relative dir err = %v, want ErrBadDir naming %s", err, EnvDir)
	}
	if got, err := ResolveDir([]string{"HOME=/tmp/h", "PICKMAN_TEST_JAIL=1"}); err != nil || got != "" {
		t.Fatalf("jailed without override = (%q, %v), want (\"\", nil)", got, err)
	}
	if got, err := ResolveDir([]string{"HOME=/tmp/h", "PICKMAN_TEST_JAIL=1", "ZN_HEAVY_TEST_SLOTS_DIR=/tmp/override"}); err != nil || got != "/tmp/override" {
		t.Fatalf("jailed with override = (%q, %v), want (/tmp/override, nil)", got, err)
	}
	if got, err := ResolveDir([]string{"HOME=/tmp/h", "XDG_CACHE_HOME=/tmp/xdg"}); err != nil || got != "/tmp/xdg/zn/heavy-test-slots" {
		t.Fatalf("xdg dir = (%q, %v)", got, err)
	}
	if got, err := ResolveDir([]string{"HOME=/tmp/h"}); err != nil || got != "/tmp/h/.cache/zn/heavy-test-slots" {
		t.Fatalf("home fallback = (%q, %v)", got, err)
	}
}

func TestIsHolderAlive(t *testing.T) {
	t.Parallel()
	p := &fakeProbe{
		ids:  map[int]string{100: "100.1", 200: "200.2"},
		errs: map[int]error{300: errors.New("permission denied")},
	}
	if IsHolderAlive(Holder{PID: 0, StartID: "1.1"}, p) {
		t.Fatal("PID 0 must be dead")
	}
	if IsHolderAlive(Holder{PID: -5, StartID: "1.1"}, p) {
		t.Fatal("negative PID must be dead")
	}
	if !IsHolderAlive(Holder{PID: 100, StartID: "100.1"}, p) {
		t.Fatal("matching PID and StartID must be alive")
	}
	if IsHolderAlive(Holder{PID: 999, StartID: "999.1"}, p) {
		t.Fatal("ErrNoSuchProcess must be dead")
	}
	if IsHolderAlive(Holder{PID: 200, StartID: "200.old"}, p) {
		t.Fatal("mismatched StartID (reused PID) must be dead")
	}
	if !IsHolderAlive(Holder{PID: 300, StartID: "300.1"}, p) {
		t.Fatal("non-ESRCH error must fail closed (alive)")
	}
}

func TestFormatWaiting(t *testing.T) {
	t.Parallel()
	got := FormatWaiting([]Holder{
		{Label: "R0002", PID: 2},
		{Label: "R0001", PID: 1},
		{Label: "R0002", PID: 3},
	})
	want := "waiting for local test slot (held by R0001, R0002)"
	if got != want {
		t.Fatalf("FormatWaiting = %q, want %q", got, want)
	}
	if got := FormatWaiting([]Holder{{PID: 42}}); got != "waiting for local test slot (held by pid 42)" {
		t.Fatalf("empty label fallback = %q", got)
	}
	if got := FormatWaiting(nil); got != "waiting for local test slot (held by starting)" {
		t.Fatalf("empty holders fallback = %q", got)
	}
}

func TestAcquireUnownedGraceAndReleaseSafety(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "slots")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	slot0 := filepath.Join(dir, "slot-0.json")
	if err := os.WriteFile(slot0, []byte("{corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	probe := &fakeProbe{ids: map[int]string{10: "10.1", 20: "20.1"}}

	// While corrupt file is younger than UnownedGrace, Acquire treats it as occupied.
	ctxShort, cancelShort := context.WithTimeout(context.Background(), 60*time.Millisecond)
	defer cancelShort()
	var waits []string
	_, err := Acquire(ctxShort, Config{
		Dir:          dir,
		Limit:        1,
		PollInterval: 10 * time.Millisecond,
		UnownedGrace: 5 * time.Second,
		Probe:        probe,
		Now:          func() time.Time { return now },
		PID:          10,
		StartID:      "10.1",
	}, "c0001", func(line string) { waits = append(waits, line) })
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected timeout on young corrupt slot, got %v", err)
	}
	if len(waits) != 1 || waits[0] != "waiting for local test slot (held by starting)" {
		t.Fatalf("waits = %v, want single starting line", waits)
	}

	// Once file age reaches UnownedGrace, Acquire reclaims it.
	lease, err := Acquire(context.Background(), Config{
		Dir:          dir,
		Limit:        1,
		PollInterval: 10 * time.Millisecond,
		UnownedGrace: 5 * time.Second,
		Probe:        probe,
		Now:          func() time.Time { return now.Add(6 * time.Second) },
		PID:          10,
		StartID:      "10.1",
	}, "c0001", nil)
	if err != nil {
		t.Fatalf("Acquire after grace: %v", err)
	}
	if lease.Holder().Label != "c0001" || lease.Holder().PID != 10 {
		t.Fatalf("unexpected holder: %+v", lease.Holder())
	}

	// Overwrite slot-0.json with a different holder; releasing the old lease must NOT delete it.
	otherRaw, err := MarshalHolder(Holder{Slot: 0, Label: "c0002", PID: 20, StartID: "20.1", AcquiredAt: now.UTC().Format(time.RFC3339)})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(slot0, otherRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := lease.Release(); err != nil {
		t.Fatalf("Release on mismatched holder: %v", err)
	}
	if _, err := os.Stat(slot0); err != nil {
		t.Fatalf("Release deleted another holder's slot file: %v", err)
	}
	// Release is idempotent.
	if err := lease.Release(); err != nil {
		t.Fatalf("second Release: %v", err)
	}
}

func TestAcquireMutualExclusionAndSymlinkRefusal(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "slots")
	probe := &fakeProbe{ids: map[int]string{101: "101.1", 102: "102.1"}}
	cfg1 := Config{Dir: dir, Limit: 1, PollInterval: 10 * time.Millisecond, Probe: probe, PID: 101, StartID: "101.1"}
	cfg2 := Config{Dir: dir, Limit: 1, PollInterval: 10 * time.Millisecond, Probe: probe, PID: 102, StartID: "102.1"}

	l1, err := Acquire(context.Background(), cfg1, "R0001", nil)
	if err != nil {
		t.Fatalf("Acquire l1: %v", err)
	}

	var waitCount atomic.Int32
	var waitLine atomic.Value
	acquired2 := make(chan *Lease, 1)
	go func() {
		l2, err := Acquire(context.Background(), cfg2, "R0002", func(line string) {
			waitCount.Add(1)
			waitLine.Store(line)
		})
		if err == nil {
			acquired2 <- l2
		}
	}()

	time.Sleep(50 * time.Millisecond)
	select {
	case <-acquired2:
		t.Fatal("second acquirer entered while first held slot")
	default:
	}
	if waitCount.Load() != 1 {
		t.Fatalf("want onWait called once while holder unchanged, got %d", waitCount.Load())
	}
	if got, _ := waitLine.Load().(string); got != "waiting for local test slot (held by R0001)" {
		t.Fatalf("waitLine = %q", got)
	}

	if err := l1.Release(); err != nil {
		t.Fatalf("l1.Release: %v", err)
	}
	select {
	case l2 := <-acquired2:
		if err := l2.Release(); err != nil {
			t.Fatalf("l2.Release: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("second acquirer did not proceed after release")
	}

	// Symlinked directory must be refused.
	target := t.TempDir()
	link := filepath.Join(t.TempDir(), "slots-link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if _, err := Acquire(context.Background(), Config{Dir: link, Limit: 1, Probe: probe, PID: 101, StartID: "101.1"}, "R0003", nil); err == nil {
		t.Fatal("expected symlinked slots dir to be refused")
	}
}
