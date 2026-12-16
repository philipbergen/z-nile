package f0531_acceptance_test

// AC1: `./zn taste mine [--last N]` reads the owner rulings on origin/main (every registered root, every state, raft documents and
// rework.md entries), prints the latest N (default 30) newest first as candidate lines with their source, and writes nothing.

import (
	"fmt"
	"strings"
	"testing"
)

const fence = "```"

// f0101Body holds every shape the scan reads (T2, T3) and every shape it must not (T1, T2's start rule, a placeholder, a date that is
// not a calendar date, a marker with no words).
var f0101Body = strings.Join([]string{
	"## Problem",
	"- The demo is missing.",
	`Scope decision (user, 2026-12-01): "keep it small"`,
	"",
	"## Design",
	fence + "text",
	"Ruled (user, 2026-12-09): fenced",
	fence,
	"<!-- Ruled (user, 2026-12-09): commented -->",
	"<!--",
	"Decided with the user (2026-12-09): commented across lines",
	"-->",
	"The design keeps the `Ruled (user, 2026-12-09): quoted` line as prose.",
	"Ruled (user, YYYY-MM-DD): placeholder",
	"Ruled (user, 2026-02-30): not a real date",
	"Ruled (user, 2026-12-09)",
	"- **G2. Decided with the user (2026-12-02): accepted as recommended.**",
	`9. **G9** (Decided with the user (2026-11-30): "Keep pasting skills")`,
	`Ruled (user, 2026-12-04, "Accept as written")`,
	"",
	"- F1: the finding. Answer: the answer. Decision: what to do.",
	"  Ruled (user, 2026-12-03): fold it in",
}, "\n")

const reworkF0102 = "# rework\n\n## W1 (design, 2026-12-05T10:00:00Z)\n- guess: G1\n" +
	"- rejected: 0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef\n- owner: use another file\n"

// lineOf is the 1-based line of the first line of doc that contains needle.
func lineOf(t *testing.T, doc, needle string) int {
	t.Helper()
	for n, line := range strings.Split(doc, "\n") {
		if strings.Contains(line, needle) {
			return n + 1
		}
	}
	t.Fatalf("no line holds %q", needle)
	return 0
}

// mineFixture seeds rulings in two registered roots, in backlog, done and raft documents and a rework.md, pushes them, then makes a
// commit that is not pushed and a file that is not committed (neither is on origin/main). It returns the lines `taste mine` must print,
// newest first.
func mineFixture(t *testing.T) (*fixture, []string) {
	t.Helper()
	f := newFixture(t)
	f.write(f.main, "z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n\n"+
		"[[project]]\nname = \"snake\"\nroot = \".trackers/snake\"\n", 0o644)
	f.seedItem(".trackers/z-nile/issues/f0101", "f0101", f0101Body)
	f.seedItem(".trackers/z-nile/issues/f0102", "f0102", `## Problem
- Another demo.
Scope decision (user, 2026-12-01): "keep it small"`)
	f.write(f.main, ".trackers/z-nile/issues/f0102/rework.md", reworkF0102, 0o644)
	f.seedItem(".trackers/z-nile/rafts/R0101", "R0101", "## Theme\nDecided with the user (2026-12-06): one raft for both")
	f.seedItem(".trackers/z-nile/issues/done/f0103", "f0103", "## Problem\n- Done.\nRuled (user, 2026-12-07): done work still counts")
	f.seedItem(".trackers/snake/issues/f0106", "f0106", "## Problem\n- Snake.\n- Ruled (user, 2026-12-08): the other project counts too")
	f.commitPush("seed rulings")
	f.seedItem(".trackers/z-nile/issues/f0105", "f0105", "## Problem\n- Local.\nRuled (user, 2026-12-11): committed but not pushed")
	f.must(f.main, "git", "add", "-A")
	f.must(f.main, "git", "commit", "-q", "-m", "local only")
	f.seedItem(".trackers/z-nile/issues/f0104", "f0104", "## Problem\n- Untracked.\nRuled (user, 2026-12-10): not committed")

	d101 := itemDoc("f0101", f0101Body)
	want := []string{
		fmt.Sprintf("- 2026-12-08, f0106 Ruled line %d: the other project counts too",
			lineOf(t, itemDoc("f0106", "## Problem\n- Snake.\n- Ruled (user, 2026-12-08): x"), "Ruled (user")),
		fmt.Sprintf("- 2026-12-07, f0103 Ruled line %d: done work still counts",
			lineOf(t, itemDoc("f0103", "## Problem\n- Done.\nRuled (user, 2026-12-07): x"), "Ruled (user")),
		fmt.Sprintf("- 2026-12-06, R0101 Decided line %d: one raft for both", lineOf(t, itemDoc("R0101", "## Theme\nDecided with the user (x"), "Decided")),
		"- 2026-12-05, f0102 rework W1: use another file",
		fmt.Sprintf(`- 2026-12-04, f0101 Ruled line %d: "Accept as written"`, lineOf(t, d101, "Accept as written")),
		fmt.Sprintf("- 2026-12-03, f0101 Ruled line %d: fold it in", lineOf(t, d101, "fold it in")),
		fmt.Sprintf("- 2026-12-02, f0101 Decided line %d: accepted as recommended.", lineOf(t, d101, "accepted as recommended")),
		fmt.Sprintf(`- 2026-12-01, f0102 Scope decision line %d: "keep it small"`,
			lineOf(t, itemDoc("f0102", "## Problem\n- Another demo.\nScope decision (user"), "Scope decision")),
		fmt.Sprintf(`- 2026-11-30, f0101 Decided line %d: "Keep pasting skills"`, lineOf(t, d101, "Keep pasting skills")),
	}
	return f, want
}

func TestAC1_MinePrintsTheLatestRulingsNewestFirstWithTheirSource(t *testing.T) {
	f, want := mineFixture(t)
	before, origin := f.tree(), f.originMain()
	status := f.must(f.main, "git", "status", "--porcelain")
	out, errOut, code := f.run(f.main, nil, "zn", "taste", "mine")
	if code != 0 {
		t.Fatalf("taste mine exited %d:\n%s\n%s", code, out, errOut)
	}
	if got := strings.TrimRight(out, "\n"); got != strings.Join(want, "\n") {
		t.Errorf("taste mine printed:\n%s\nwant:\n%s", got, strings.Join(want, "\n"))
	}
	if !strings.Contains(errOut, "taste mine: 9 of 9 owner rulings on origin/main, newest first") {
		t.Errorf("taste mine's summary on stderr is missing or wrong: %q", errOut)
	}
	for _, never := range []string{"fenced", "commented", "quoted", "placeholder", "not a real date", "not committed", "not pushed"} {
		if strings.Contains(out, never) {
			t.Errorf("taste mine printed %q, which is not an owner ruling on origin/main", never)
		}
	}
	if f.tree() != before || f.originMain() != origin || f.must(f.main, "git", "status", "--porcelain") != status {
		t.Error("taste mine changed a file, the index or origin/main: it must write nothing")
	}
}

func TestAC1_MineLastKeepsTheNewestN(t *testing.T) {
	f, want := mineFixture(t)
	out, errOut, code := f.run(f.main, nil, "zn", "taste", "mine", "--last", "3")
	if code != 0 {
		t.Fatalf("taste mine --last 3 exited %d:\n%s\n%s", code, out, errOut)
	}
	if got := strings.TrimRight(out, "\n"); got != strings.Join(want[:3], "\n") {
		t.Errorf("taste mine --last 3 printed:\n%s\nwant:\n%s", got, strings.Join(want[:3], "\n"))
	}
	if !strings.Contains(errOut, "taste mine: 3 of 9 owner rulings on origin/main, newest first") {
		t.Errorf("summary: %q", errOut)
	}
}

func TestAC1_MineDefaultsToThirty(t *testing.T) {
	f := newFixture(t)
	var body strings.Builder
	body.WriteString("## Problem\n- Many rulings.\n")
	for n := 1; n <= 31; n++ {
		fmt.Fprintf(&body, "Ruled (user, 2026-10-%02d): rule number %d\n", n, n)
	}
	f.seedItem(".trackers/z-nile/issues/f0101", "f0101", body.String())
	f.commitPush("seed 31 rulings")
	out, errOut, code := f.run(f.main, nil, "zn", "taste", "mine")
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if code != 0 || len(lines) != 30 || !strings.Contains(lines[0], "2026-10-31, f0101 Ruled line") ||
		!strings.HasSuffix(lines[29], ": rule number 2") {
		t.Fatalf("taste mine with 31 rulings: exit %d, %d lines, first %q, last %q\n%s", code, len(lines), lines[0], lines[len(lines)-1], errOut)
	}
	if !strings.Contains(errOut, "taste mine: 30 of 31 owner rulings on origin/main, newest first") {
		t.Errorf("summary: %q", errOut)
	}
}

func TestAC1_MineWithNoRulingsPrintsNothing(t *testing.T) {
	f := newFixture(t)
	out, errOut, code := f.run(f.main, nil, "zn", "taste", "mine")
	if code != 0 || out != "" || !strings.Contains(errOut, "taste mine: 0 of 0 owner rulings on origin/main, newest first") {
		t.Errorf("taste mine on a tracker with no ruling: exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}

func TestAC1_MineRefusesABadCommandLine(t *testing.T) {
	f := newFixture(t)
	for _, args := range [][]string{
		{"taste"}, {"taste", "dream"}, {"taste", "mine", "extra"}, {"taste", "mine", "--since", "7d"},
		{"taste", "mine", "--last", "0"}, {"taste", "mine", "--last", "-2"}, {"taste", "mine", "--last", "x"}, {"taste", "mine", "--last"},
		{"taste", "mine", "--last", "3", "--last", "4"},
	} {
		out, errOut, code := f.run(f.main, nil, "zn", args...)
		if code == 0 || out != "" || !strings.Contains(errOut, "usage: taste mine [--last N]") {
			t.Errorf("zn %s: exit %d, stdout %q, stderr %q; want a refusal naming the usage", strings.Join(args, " "), code, out, errOut)
		}
	}
}

func TestAC1_MineNamesAnUnreadableReworkFile(t *testing.T) {
	f := newFixture(t)
	f.seedItem(".trackers/z-nile/issues/f0101", "f0101", "## Problem\n- Demo.\nRuled (user, 2026-12-01): still printed")
	f.write(f.main, ".trackers/z-nile/issues/f0101/rework.md", "# not a rework file\n", 0o644)
	f.commitPush("seed a broken rework.md")
	out, errOut, code := f.run(f.main, nil, "zn", "taste", "mine")
	if code != 1 || !strings.Contains(out, "still printed") ||
		!strings.Contains(errOut, ".trackers/z-nile/issues/f0101/rework.md") || !strings.Contains(errOut, "not read") {
		t.Errorf("a rework.md that does not parse: exit %d (want 1), stdout %q, stderr %q", code, out, errOut)
	}
}
