package f0533_acceptance_test

// AC2: Lesson candidates, by equal normalized text and by a cited existing lesson, in two or more done items, new first.

import (
	"strings"
	"testing"
	"time"
)

// lessonFixture: c0201 and c0202 (done now) share a cause written two ways; c0203 and R0204 (done 30 days ago, c0203 under
// an older tracker layout and moved to today's inside the window) cite the existing lesson zz-demo/demo-lesson in different
// words, and c0211 (done 30 days ago) cites it too; c0212 to c0215 (done 30 days ago) share a cause whose key sorts last, and
// c0216 to c0218 one whose key sorts first; c0205 holds one cause twice; c0206 cites a lesson that does not exist, once, and c0207 cites it too.
func lessonFixture(t *testing.T) *fixture {
	f := newFixture(t)
	old := f.now.Add(-30 * 24 * time.Hour)
	f.write(f.main, "z-nile/.tracker/issues/c0203/c0203.md", itemDoc("c0203", ""), 0o644)
	f.seedItem("R0204", false, "", nil)
	for _, id := range []string{"c0211", "c0212", "c0213", "c0214", "c0215", "c0216", "c0217", "c0218"} {
		f.seedItem(id, false, "", nil)
	}
	f.commitPushAt("backlog", old.Add(-time.Hour))
	f.moveTree("z-nile/.tracker/issues/c0203", "z-nile/.tracker/issues/done/c0203")
	f.moveToDone("R0204")
	for _, id := range []string{"c0211", "c0212", "c0213", "c0214", "c0215", "c0216", "c0217", "c0218"} {
		f.moveToDone(id)
	}
	f.write(f.main, itemDir("c0211", true)+"/harvest.md", "- review-001 F1 (erred zz-demo): one-off: zz-demo/demo-lesson again\n", 0o644)
	for _, id := range []string{"c0212", "c0213", "c0214", "c0215"} {
		f.write(f.main, itemDir(id, true)+"/harvest.md", "- review-001 F1 (erred zz-demo): one-off: Zero padding is lost\n", 0o644)
	}
	for _, id := range []string{"c0216", "c0217", "c0218"} {
		f.write(f.main, itemDir(id, true)+"/harvest.md", "- review-001 F1 (erred zz-demo): one-off: basename collides\n", 0o644)
	}
	f.write(f.main, "z-nile/.tracker/issues/done/c0203/harvest.md",
		"- final-review-001 F2 (erred none): one-off: restacked, as zz-demo/demo-lesson says\n", 0o644)
	f.write(f.main, itemDir("R0204", true)+"/harvest.md",
		"- note restack replayed only the tip (erred zz-demo): one-off: see zz-demo/demo-lesson\n", 0o644)
	f.commitPushAt("land c0203 and R0204", old)
	// the tracker's layout moves inside the window: c0203 is not new
	f.moveTree("z-nile/.tracker/issues/done/c0203", itemDir("c0203", true))
	f.commitPushAt("tracker: move the root", f.now.Add(-3*time.Hour))

	for _, id := range []string{"c0201", "c0202", "c0205", "c0206", "c0207"} {
		f.seedItem(id, false, "", nil)
	}
	f.commitPushAt("backlog 2", f.now.Add(-2*time.Hour))
	for _, id := range []string{"c0201", "c0202", "c0205", "c0206", "c0207"} {
		f.moveToDone(id)
	}
	f.write(f.main, itemDir("c0201", true)+"/harvest.md", "- final-review-001 F1 (erred zz-demo): one-off: The gate ran   TWICE\n", 0o644)
	f.write(f.main, itemDir("c0202", true)+"/harvest.md", "- review-001 F1 (erred zz-demo): one-off: the gate ran twice\n", 0o644)
	f.write(f.main, itemDir("c0205", true)+"/harvest.md",
		"- review-001 F1 (erred zz-demo): one-off: the same cause here\n- review-001 F2 (erred zz-demo): one-off: the same cause here\n", 0o644)
	f.write(f.main, itemDir("c0206", true)+"/harvest.md", "- review-001 F1 (erred zz-demo): one-off: as zz-demo/no-such-lesson says, first\n", 0o644)
	f.write(f.main, itemDir("c0207", true)+"/harvest.md", "- review-001 F1 (erred zz-demo): one-off: as zz-demo/no-such-lesson says, second\n", 0o644)
	f.commitPushAt("land the rest", f.now.Add(-time.Hour))
	return f
}

func TestF0533LessonCandidateByNormalizedText(t *testing.T) {
	f := lessonFixture(t)
	sec := section(f.mustDream(nil), "Lesson candidates")
	for _, want := range []string{
		"zz-demo/the-gate-ran-twice (2 items, new)",
		"Note: `z-nile/skills/zz-demo/lessons/the-gate-ran-twice/" + f.today() + "-dream-c0201-c0202.md`",
		"No lesson `zz-demo/the-gate-ran-twice.md` yet",
		"Recurs as a one-off in 2 done items (zn dream, " + f.today() + "):",
		"- c0201 final-review-001 F1 (erred zz-demo): The gate ran   TWICE",
		"- c0202 review-001 F1 (erred zz-demo): the gate ran twice",
	} {
		if !strings.Contains(sec, want) {
			t.Errorf("Lesson candidates lacks %q:\n%s", want, sec)
		}
	}
}

func TestF0533LessonCandidateByCitedLesson(t *testing.T) {
	f := lessonFixture(t)
	sec := section(f.mustDream(nil), "Lesson candidates")
	for _, want := range []string{
		"zz-demo/demo-lesson (3 items)",
		"Note: `z-nile/skills/zz-demo/lessons/demo-lesson/" + f.today() + "-dream-r0204-c0203-c0211.md`",
		"- R0204 note",
		"- c0203 final-review-001 F2: restacked, as zz-demo/demo-lesson says",
	} {
		if !strings.Contains(sec, want) {
			t.Errorf("Lesson candidates lacks %q:\n%s", want, sec)
		}
	}
	if strings.Contains(sec, "demo-lesson (3 items, new)") {
		t.Error("a group whose items entered done/ 30 days ago is marked new")
	}
	if strings.Contains(sec, "No lesson `zz-demo/demo-lesson.md` yet") {
		t.Error("an existing lesson is reported as missing")
	}
	if strings.Contains(sec, "zz-demo/no-such-lesson (") {
		t.Error("a cited id that is no lesson made a candidate")
	}
}

func TestF0533OneItemIsNoCandidate(t *testing.T) {
	f := lessonFixture(t)
	sec := section(f.mustDream(nil), "Lesson candidates")
	if strings.Contains(sec, "the-same-cause-here") {
		t.Errorf("a cause found twice in one item is a candidate:\n%s", sec)
	}
	if !strings.Contains(sec, "4 candidates, 1 new in the window") {
		t.Errorf("Lesson candidates does not count 4 candidates, 1 new:\n%s", sec)
	}
}

func TestF0533NewInTheWindowComesFirst(t *testing.T) {
	f := lessonFixture(t)
	sec := section(f.mustDream(nil), "Lesson candidates")
	// new first, though it has the fewest deliveries and its key is not the first; then more deliveries first (4 before 3,
	// though the key sorts last); then by key (two of 3: basename-collides before demo-lesson)
	for _, want := range []string{"### 1. zz-demo/the-gate-ran-twice (2 items, new)", "### 2. zz-demo/zero-padding-is-lost (4 items)",
		"### 3. zz-demo/basename-collides (3 items)", "### 4. zz-demo/demo-lesson (3 items)"} {
		if !strings.Contains(sec, want) {
			t.Errorf("the candidates are not numbered new first, then more deliveries, then by key (%q):\n%s", want, sec)
		}
	}
	empty := newFixture(t)
	if got := section(empty.mustDream(nil), "Lesson candidates"); !strings.Contains(got, "none") {
		t.Errorf("with no done item Lesson candidates does not say none:\n%s", got)
	}
}

func TestF0533RaftAndMemberAreOneDelivery(t *testing.T) {
	f := newFixture(t)
	f.seedItem("R0208", false, "issues: [c0209]", nil)
	f.seedItem("c0209", false, "", nil)
	f.commitPushAt("backlog", f.now.Add(-3*time.Hour))
	f.moveToDone("R0208")
	f.moveToDone("c0209")
	f.write(f.main, itemDir("R0208", true)+"/harvest.md", "- final-review-001 F1 (erred zz-demo): one-off: one delivery twice\n", 0o644)
	f.write(f.main, itemDir("c0209", true)+"/harvest.md", "- review-001 F1 (erred zz-demo): one-off: one delivery twice\n", 0o644)
	f.commitPushAt("R0208: bind c0209", f.now.Add(-2*time.Hour))
	if sec := section(f.mustDream(nil), "Lesson candidates"); strings.Contains(sec, "one-delivery-twice") {
		t.Errorf("a raft and its only member, one delivery, made a candidate:\n%s", sec)
	}
	f.seedItem("c0210", true, "", map[string]string{"harvest.md": "- review-001 F1 (erred zz-demo): one-off: one delivery twice\n"})
	f.commitPushAt("c0210: land", f.now.Add(-time.Hour))
	sec := section(f.mustDream(nil), "Lesson candidates")
	if !strings.Contains(sec, "zz-demo/one-delivery-twice (2 items, new)") {
		t.Errorf("the raft, its member and another delivery are not one candidate of 2 items:\n%s", sec)
	}
	for _, src := range []string{"- R0208 final-review-001 F1", "- c0209 review-001 F1", "- c0210 review-001 F1"} {
		if !strings.Contains(sec, src) {
			t.Errorf("the candidate lacks the source line %q:\n%s", src, sec)
		}
	}
}
