package watchmap

import (
	"strings"
	"testing"
)

func TestNoPassLine(t *testing.T) {
	t.Parallel()
	const day, limit = 1796000000, 24 * 3600
	if got := NoPassLine(day, day+limit, limit); got != "" {
		t.Errorf("a pass at the limit is stale: %q", got)
	}
	if got := NoPassLine(day, day+limit+1, limit); got != "watch-net: no pass since 2026-11-30" {
		t.Errorf("line = %q", got)
	}
	for _, unknown := range [][2]int64{{0, day}, {day, 0}} {
		if got := NoPassLine(unknown[0], unknown[1], -1); got != "" {
			t.Errorf("%v has an unknown time and gave %q", unknown, got)
		}
	}
}

func TestPassLogs(t *testing.T) {
	t.Parallel()
	at, sha, ok := LastPass("30\tcc\twatch-net: the suite passed again\n20\tbb\twatch-net: the suite passed\n10\taa\twatch-net: the suite passed\n")
	if !ok || at != 20 || sha != "bb" {
		t.Errorf("last pass = %d %q %v", at, sha, ok)
	}
	tracker := func(path string) bool { return strings.HasPrefix(path, ".trackers/") }
	log := "\x0150\n\n.trackers/p/issues/c0001/c0001.md\n.trackers/next\n\x0140\n\nz-nile/zn.luau\n\x0130\n\nREADME.md\n"
	if got, ok := NewestSource(log, tracker); !ok || got != 40 {
		t.Errorf("newest source commit = %d %v, want the one that changes more than the tracker", got, ok)
	}
	if got, ok := NewestSource("\x0150\n\n.trackers/p/x\n", tracker); ok {
		t.Errorf("a tracker commit was taken for a source commit: %d", got)
	}
}

func TestNetLock(t *testing.T) {
	t.Parallel()
	text := LockText(12, "Sun Dec 13")
	if held, ok := ParseLock(text); !ok || held.PID != 12 || held.Start != "Sun Dec 13" {
		t.Errorf("lock = %+v %v", held, ok)
	}
	if !LockHeld(text, "Sun Dec 13") || LockHeld(text, "Mon Dec 14") || LockHeld(text, "") || LockHeld("12", "") {
		t.Error("a lock holds only while its own process runs")
	}
}

func TestAgain(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		requested   bool
		round, left int
		want        bool
	}{{true, 1, 400, true}, {true, 1, 399, false}, {false, 1, 4000, false}, {true, 4, 4000, false}} {
		if got := Again(c.requested, c.round, 4, []int{100, 50}, c.left); got != c.want {
			t.Errorf("Again(%+v) = %v", c, got)
		}
	}
}

func TestStartState(t *testing.T) {
	t.Parallel()
	code := 0
	for _, c := range []struct {
		ready bool
		code  *int
		alive bool
		want  string
	}{{true, nil, true, "ready"}, {false, &code, false, "exited"}, {false, nil, false, "gone"}, {false, nil, true, "waiting"}} {
		if got := StartState(c.ready, c.code, c.alive); got != c.want {
			t.Errorf("StartState(%+v) = %s", c, got)
		}
	}
}

func TestStepKick(t *testing.T) {
	t.Parallel()
	for _, env := range []map[string]string{{"ZN_DISPATCH": "1"}, {"ZN_PUBLISH_BROKER": "/b"}} {
		if StepKick(env) == "" {
			t.Errorf("a kick under %v is let through", env)
		}
	}
	if got := StepKick(map[string]string{}); got != "" {
		t.Errorf("a person's kick is refused: %s", got)
	}
}

// The exempt list is read whole or not at all: ids in order, each once.
func TestParseExempt(t *testing.T) {
	t.Parallel()
	if list, ok := ParseExempt("# ids\nc0001\r\n\nc0002\n"); !ok || len(list) != 2 || !list["c0001"] {
		t.Errorf("a sound list: %v %v", list, ok)
	}
	for _, text := range []string{"", "# none\n", "c0002\nc0001\n", "c0001\nc0001\n", "c0001 c0002\n", "x\n"} {
		if list, ok := ParseExempt(text); ok {
			t.Errorf("ParseExempt(%q) = %v", text, list)
		}
	}
}
