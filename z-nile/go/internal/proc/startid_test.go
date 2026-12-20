package proc

import (
	"errors"
	"os"
	"runtime"
	"strings"
	"testing"
)

func TestStartIDSelfAndMissing(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		_, err := StartID(os.Getpid())
		if err == nil || errors.Is(err, ErrNoSuchProcess) {
			t.Fatalf("unsupported platform err = %v, want non-nil non-ESRCH", err)
		}
		return
	}
	id, err := StartID(os.Getpid())
	if err != nil {
		t.Fatalf("StartID(self) error = %v", err)
	}
	if runtime.GOOS == "darwin" {
		parts := strings.Split(id, ".")
		if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
			t.Fatalf("darwin StartID(self) = %q, want <sec>.<usec>", id)
		}
	} else {
		parts := strings.Split(id, ":")
		if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
			t.Fatalf("linux StartID(self) = %q, want <boot>:<ticks>", id)
		}
	}
	_, err = StartID(99999999)
	if !errors.Is(err, ErrNoSuchProcess) {
		t.Fatalf("StartID(99999999) err = %v, want ErrNoSuchProcess", err)
	}
	_, err = StartID(0)
	if !errors.Is(err, ErrNoSuchProcess) {
		t.Fatalf("StartID(0) err = %v, want ErrNoSuchProcess", err)
	}
}

func TestParseLinuxStartID(t *testing.T) {
	t.Parallel()
	stat := "42 (my proc) S 1 42 42 0 -1 4194560 100 0 0 0 1 2 0 0 20 0 1 0 123456 999\n"
	got, err := ParseLinuxStartID("abc-def\n", stat)
	if err != nil {
		t.Fatalf("ParseLinuxStartID error = %v", err)
	}
	if got != "abc-def:123456" {
		t.Fatalf("got %q, want abc-def:123456", got)
	}
	if _, err := ParseLinuxStartID("", stat); err == nil {
		t.Fatal("expected error for empty boot id")
	}
	if _, err := ParseLinuxStartID("boot", "42 (bad"); err == nil {
		t.Fatal("expected error for malformed stat")
	}
	if _, err := ParseLinuxStartID("boot", "42 (short) S 1 2 3"); err == nil {
		t.Fatal("expected error for short stat")
	}
	if _, err := ParseLinuxStartID("boot", "42 (x) S 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 xyz"); err == nil {
		t.Fatal("expected error for non-numeric ticks")
	}
}
