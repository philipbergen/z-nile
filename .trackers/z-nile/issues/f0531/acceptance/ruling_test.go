package f0531_acceptance_test

// AC2: `./zn approve --ruling <run> <issue> approve|change ... --taste "<rule>"` writes its ruling as before and appends one candidate
// line to the ignored <main checkout>/.cache/taste-candidates.md, and nothing else; the hook reads --taste's value as data.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	tasteRun     = "20261215T000000Z-0a1b"
	rulingsEmpty = "ticket\tguess\taction\tstage\tnote\tlesson\task\tinto\n"
)

// runFixture seeds f0101 and f0102 on origin/main and writes an approval run by hand in which both wait, as `./zn approve --queue`
// leaves it.
func runFixture(t *testing.T) *fixture {
	t.Helper()
	f := newFixture(t)
	f.seedItem(".trackers/z-nile/issues/f0101", "f0101", "## Problem\n- Demo one.")
	f.write(f.main, ".trackers/z-nile/issues/f0101/guesses.md", "# guesses\n- G1 (design, 2026-12-01): Which file holds it Chose: x.sh Why: it is there\n", 0o644)
	f.seedItem(".trackers/z-nile/issues/f0102", "f0102", "## Problem\n- Demo two.")
	f.commitPush("seed two waiting tickets")
	dir := ".cache/approve/" + tasteRun + "/"
	f.write(f.main, dir+"queue.tsv", "id\tplace\thash\tstate\tparts\twhy\n"+
		"f0101\torigin/main\t-\twaits\t-\thas guesses\nf0102\torigin/main\t-\twaits\t-\tno approval\n", 0o644)
	f.write(f.main, dir+"brief.md", "# brief\n", 0o644)
	f.write(f.main, dir+"rulings.tsv", rulingsEmpty, 0o644)
	f.write(f.main, dir+"applied.tsv", "ticket\tguess\toutcome\twhen\n", 0o644)
	return f
}

func (f *fixture) candidates() (string, bool) {
	raw, err := os.ReadFile(filepath.Join(f.main, ".cache", "taste-candidates.md"))
	if os.IsNotExist(err) {
		return "", false
	}
	if err != nil {
		f.t.Fatal(err)
	}
	return string(raw), true
}

func (f *fixture) rulings() string {
	raw, err := os.ReadFile(filepath.Join(f.main, ".cache", "approve", tasteRun, "rulings.tsv"))
	if err != nil {
		f.t.Fatal(err)
	}
	return string(raw)
}

// today is the UTC date now, and the one before it (a run that crosses midnight may write either).
func today() (string, string) {
	now := time.Now().UTC()
	return now.Format("2006-01-02"), now.Add(-time.Minute).Format("2006-01-02")
}

func dated(text string) string {
	a, b := today()
	return strings.ReplaceAll(strings.ReplaceAll(text, a, "DATE"), b, "DATE")
}

func TestAC2_TasteAppendsOneCandidateLinePerRuling(t *testing.T) {
	f := runFixture(t)
	status := f.must(f.main, "git", "status", "--porcelain")
	origin := f.originMain()
	out, errOut, code := f.run(f.main, nil, "zn", "approve", "--ruling", tasteRun, "f0101", "change", "--stage", "design", "--guess", "G1",
		"--note", "use another file", "--taste", "Name the file a design reads,\tnot\nthe folder")
	if code != 0 {
		t.Fatalf("approve --ruling ... --taste exited %d:\n%s\n%s", code, out, errOut)
	}
	cand := "- DATE, f0101 G1 run " + tasteRun + ": Name the file a design reads, not the folder"
	got, ok := f.candidates()
	if !ok || dated(got) != "# Taste candidates\n"+cand+"\n" {
		t.Fatalf(".cache/taste-candidates.md after the first --taste:\n%q\nwant:\n%q", dated(got), "# Taste candidates\n"+cand+"\n")
	}
	if !strings.Contains(out, "ruling written for f0101 in "+tasteRun+": change G1.") ||
		!strings.Contains(dated(out), "taste candidate added to "+filepath.Join(f.main, ".cache", "taste-candidates.md")+": "+cand) {
		t.Errorf("approve --ruling output: %q", out)
	}
	if want := rulingsEmpty + "f0101\tG1\tchange\tdesign\tuse another file\t-\t-\t-\n"; f.rulings() != want {
		t.Errorf("rulings.tsv:\n%q\nwant (its format unchanged):\n%q", f.rulings(), want)
	}

	// an approval may carry a taste too; a file that lost its last line break gets one before the new line
	path := filepath.Join(f.main, ".cache", "taste-candidates.md")
	if err := os.WriteFile(path, []byte(strings.TrimSuffix(got, "\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	out, errOut, code = f.run(f.main, nil, "zn", "approve", "--ruling", tasteRun, "f0102", "approve", "--taste", "Keep approvals short")
	if code != 0 {
		t.Fatalf("approve --ruling f0102 approve --taste exited %d:\n%s\n%s", code, out, errOut)
	}
	got, _ = f.candidates()
	if want := "# Taste candidates\n" + cand + "\n- DATE, f0102 run " + tasteRun + ": Keep approvals short\n"; dated(got) != want {
		t.Errorf(".cache/taste-candidates.md after the second --taste:\n%q\nwant:\n%q", dated(got), want)
	}
	if f.must(f.main, "git", "status", "--porcelain") != status || f.originMain() != origin {
		t.Error("--taste changed a tracked file or origin/main: it writes only the ignored .cache/taste-candidates.md")
	}
}

func TestAC2_ARulingWithoutTasteWritesNoCandidate(t *testing.T) {
	f := runFixture(t)
	out, errOut, code := f.run(f.main, nil, "zn", "approve", "--ruling", tasteRun, "f0102", "approve")
	if code != 0 {
		t.Fatalf("approve --ruling f0102 approve exited %d:\n%s\n%s", code, out, errOut)
	}
	if _, ok := f.candidates(); ok || strings.Contains(out, "taste candidate") {
		t.Errorf("a ruling with no --taste wrote a candidate (stdout %q)", out)
	}
}

func TestAC2_RefusedRulingsWriteNoCandidate(t *testing.T) {
	f := runFixture(t)
	for name, c := range map[string]struct {
		env  []string
		args []string
		says string
	}{
		"an empty rule":           {nil, []string{"f0101", "change", "--stage", "design", "--note", "x", "--taste", " \t "}, "--taste"},
		"a ticket not in the run": {nil, []string{"f0109", "change", "--stage", "design", "--note", "x", "--taste", "a rule"}, "not in this run's queue"},
		"a repeated ruling":       {nil, []string{"f0102", "approve", "--taste", "second"}, "already has a ruling"},
		"under the dispatcher":    {[]string{"ZN_DISPATCH=1"}, []string{"f0101", "approve", "--taste", "a rule"}, "ZN_DISPATCH"},
	} {
		if name == "a repeated ruling" {
			if _, errOut, code := f.run(f.main, nil, "zn", "approve", "--ruling", tasteRun, "f0102", "approve"); code != 0 {
				t.Fatalf("seeding the first ruling: %s", errOut)
			}
		}
		before := f.rulings()
		out, errOut, code := f.run(f.main, c.env, "zn", append([]string{"approve", "--ruling", tasteRun}, c.args...)...)
		if code == 0 || !strings.Contains(errOut, c.says) {
			t.Errorf("%s: exit %d, stdout %q, stderr %q; want a refusal naming %q", name, code, out, errOut, c.says)
		}
		if _, ok := f.candidates(); ok || f.rulings() != before {
			t.Errorf("%s: a refused ruling wrote a candidate or a ruling", name)
		}
	}
}

func TestAC2_ACandidatesPathThatIsNotAFileIsRefusedBeforeTheRuling(t *testing.T) {
	f := runFixture(t)
	if err := os.MkdirAll(filepath.Join(f.main, ".cache", "taste-candidates.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	out, errOut, code := f.run(f.main, nil, "zn", "approve", "--ruling", tasteRun, "f0102", "approve", "--taste", "a rule")
	if code == 0 || !strings.Contains(errOut, "taste-candidates.md") || f.rulings() != rulingsEmpty {
		t.Errorf("a directory at the candidates path: exit %d, stdout %q, stderr %q, rulings %q; want a refusal before the ruling is written",
			code, out, errOut, f.rulings())
	}
}

func TestAC2_TasteIsOnlyARulingsOption(t *testing.T) {
	f := runFixture(t)
	for _, args := range [][]string{
		{"approve", "--queue", "--taste", "a rule"},
		{"approve", "--apply", tasteRun, "--taste", "a rule"},
		{"approve", "f0101", "--check", "--taste", "a rule"},
	} {
		out, errOut, code := f.run(f.main, nil, "zn", args...)
		if code == 0 || !strings.Contains(errOut+out, "--taste") {
			t.Errorf("zn %s: exit %d, stdout %q, stderr %q; want --taste refused as an unknown option", strings.Join(args, " "), code, out, errOut)
		}
	}
	if _, ok := f.candidates(); ok {
		t.Error("a form that is not --ruling wrote a candidate")
	}
}

func TestAC2_TheHookReadsTastesValueAsData(t *testing.T) {
	f := runFixture(t)
	call := func(command string) string {
		return `{"tool_name":"Bash","cwd":"` + f.main + `","tool_input":{"command":"` + command + `"}}`
	}
	hook := func(command string) (string, int) {
		out, errOut, code := f.runStdin(f.main, []string{"ZN_CHECKOUT=" + f.main}, call(command), "zn", "guard-bash")
		return out + errOut, code
	}
	if says, code := hook("./zn approve --ruling " + tasteRun + " f0101 change --stage design --note x --taste --apply"); code != 0 {
		t.Errorf("the hook refused a ruling whose --taste value is the word --apply (exit %d): %s", code, says)
	}
	if _, code := hook("./zn approve --apply " + tasteRun); code == 0 {
		t.Error("the hook let an agent run ./zn approve --apply: the fixture does not reach the hook's refusal")
	}
}
