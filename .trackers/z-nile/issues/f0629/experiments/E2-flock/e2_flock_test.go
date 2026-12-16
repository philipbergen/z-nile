package e2

// E2 (f0629 prep): does a second flock(LOCK_EX|LOCK_NB) on a new descriptor of the same file, in the same process, fail
// while the first descriptor holds it? If it does, f0529's sweep, run by a Measure call inside the optimize loop's own
// process, sees the loop's .owner as locked and keeps the loop's folder. Writes only t.TempDir().
//   ./zn run --time 120 -- bash -c 'cd .trackers/z-nile/issues/f0629/experiments/E2-flock && GOTELEMETRY=off GOFLAGS=-mod=mod go test -count=1 -v .'

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestE2SameProcessFlockConflicts(t *testing.T) {
	p := filepath.Join(t.TempDir(), ".owner")
	a, err := os.OpenFile(p, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if err := syscall.Flock(int(a.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	b, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	err = syscall.Flock(int(b.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if err == nil {
		t.Fatal("E2 FAIL: a second descriptor of the same process took the lock")
	}
	t.Logf("E2 PASS: the second descriptor is refused: %v", err)
}
