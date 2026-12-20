package f0533_acceptance_test

// AC1: the window is the N days ending at the run's clock, both ends included: 7d by default, 1d with --since 1d.

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestF0533WindowEndsAndDays(t *testing.T) {
	f := newFixture(t)
	now := f.now
	week := 7 * 24 * time.Hour
	entries := map[string][3]string{
		"f0130": {isoUTC(now.Add(-week)), "G1", "no, boundary in"},
		"f0131": {isoUTC(now.Add(-time.Hour)), "G1", "no, boundary in"},
		"f0132": {isoUTC(now.Add(-week - time.Second)), "G1", "no, boundary out"},
		"f0133": {isoUTC(now.Add(-time.Hour)), "G1", "no, boundary out"},
		"f0134": {isoUTC(now.Add(-3 * 24 * time.Hour)), "G1", "no, three days"},
		"f0135": {isoUTC(now.Add(-time.Hour)), "G1", "no, three days"},
		"f0136": {isoUTC(now.Add(-24 * time.Hour)), "G1", "no, one day exactly"},
		"f0137": {isoUTC(now.Add(-time.Hour)), "G1", "no, one day exactly"},
		"f0138": {isoUTC(now.Add(-24*time.Hour - time.Second)), "G1", "no, a day and a second"},
		"f0139": {isoUTC(now.Add(-time.Hour)), "G1", "no, a day and a second"},
	}
	for id, e := range entries {
		f.seedItem(id, false, "", map[string]string{"rework.md": reworkText(e)})
	}
	// two done items three days old share a cause: new under 7d, not under 1d
	for _, id := range []string{"c0140", "c0141"} {
		f.seedItem(id, false, "", nil)
	}
	f.commitPushAt("backlog", now.Add(-4*24*time.Hour))
	for _, id := range []string{"c0140", "c0141"} {
		f.moveToDone(id)
		f.write(f.main, itemDir(id, true)+"/harvest.md", "- review-001 F1 (erred zz-demo): one-off: three days ago cause\n", 0o644)
	}
	f.commitPushAt("land c0140 and c0141", now.Add(-3*24*time.Hour))
	f.commitPush("rework entries")
	// two sessions three days old share a correction: a candidate under 7d, not under 1d
	f.session(f.main, "99999999-7777", userTurn(now.Add(-3*24*time.Hour), "No, a three-day session", nil))
	f.session(f.main, "88888888-8888", userTurn(now.Add(-3*24*time.Hour-time.Minute), "no, a three-day session", nil))
	// two session files last written ten days ago are not opened, whatever their turns say
	for _, name := range []string{"eeeeeeee-5555", "ffffffff-6666"} {
		p := f.session(f.main, name, userTurn(now.Add(-time.Hour), "No, stale mtime", nil))
		old := now.Add(-10 * 24 * time.Hour)
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}

	def := f.mustDream(nil)
	if seven := f.mustDream(nil, "--since", "7d"); section(seven, "Taste candidates") != section(def, "Taste candidates") ||
		section(seven, "Lesson candidates") != section(def, "Lesson candidates") || !strings.Contains(def, "(7d)") {
		t.Error("the default window is not 7d")
	}
	taste := section(def, "Taste candidates")
	for _, want := range []string{"boundary in", "three days", "one day exactly", "a day and a second", "a three-day session"} {
		if !strings.Contains(taste, want) {
			t.Errorf("under 7d Taste candidates lacks %q:\n%s", want, taste)
		}
	}
	for _, never := range []string{"boundary out", "stale mtime"} {
		if strings.Contains(taste, never) {
			t.Errorf("under 7d Taste candidates holds %q (older than the window, or a file last written before it):\n%s", never, taste)
		}
	}
	if !strings.Contains(section(def, "Lesson candidates"), "zz-demo/three-days-ago-cause (2 items, new)") {
		t.Errorf("under 7d items that entered done/ three days ago are not new:\n%s", section(def, "Lesson candidates"))
	}

	day := f.mustDream(nil, "--since", "1d")
	taste = section(day, "Taste candidates")
	if !strings.Contains(taste, "one day exactly") {
		t.Errorf("under 1d an entry exactly 24 hours old is not in the window:\n%s", taste)
	}
	for _, never := range []string{"boundary in", "three days", "boundary out", "a day and a second", "a three-day session"} {
		if strings.Contains(taste, never) {
			t.Errorf("under 1d Taste candidates holds %q:\n%s", never, taste)
		}
	}
	lessons := section(day, "Lesson candidates")
	if !strings.Contains(lessons, "zz-demo/three-days-ago-cause (2 items)") || strings.Contains(lessons, "three-days-ago-cause (2 items, new)") {
		t.Errorf("under 1d the three-day-old items are not listed, or are marked new:\n%s", lessons)
	}
}
