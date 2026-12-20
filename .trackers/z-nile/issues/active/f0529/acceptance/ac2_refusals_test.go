package f0529_acceptance_test

// AC2: ./zn eval exits 2 on usage errors and 3 on every suite, case, grader, baseline and lock fault, naming the path and
// the rule, before any CLI starts; a hand-edited case or entry list fails the lock; the first --relock creates the lock
// with record 1 and a later one appends a numbered record, after which runs pass; --relock and --set-baseline refuse in
// the main checkout.

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestF0529AC2_UsageErrors(t *testing.T) {
	f := newFixture(t)
	for _, args := range [][]string{
		{},
		{"demo", "extra"},
		{"demo", "--trials", "0"},
		{"demo", "--trials", "21"},
		{"demo", "--trials", "x"},
		{"demo", "--trials"},
		{"demo", "--trials", "2", "--trials", "3"},
		{"demo", "--parallel", "0"},
		{"demo", "--parallel", "9"},
		{"demo", "--model", "mega"},
		{"demo", "--model", "heavy", "--model", "heavy"},
		{"demo", "--bogus"},
		{"demo", "--relock"},
		{"demo", "--reason", "why"},
		{"demo", "--relock", "--reason", "why", "--trials", "2"},
		{"demo", "--set-baseline"},
		{"demo", "--set-baseline", "r.json", "--holdout"},
	} {
		code, out, errOut := f.run("", args...)
		if code != 2 {
			t.Fatalf("zn eval %v: exit %d, want 2\n%s%s", args, code, out, errOut)
		}
		contains(t, "usage error output", out+errOut, "usage: zn eval")
	}
	code, out, errOut := f.run("", "--help")
	wantExit(t, code, 0, out, errOut)
	contains(t, "help", out, "usage: zn eval")
	for _, args := range [][]string{{"Bad_Name"}, {"nosuch"}} {
		code, out, errOut := f.run("", args...)
		refused(t, f, code, out, errOut, "z-nile/evals/"+args[0])
	}
}

func TestF0529AC2_SuiteShapeRefusals(t *testing.T) {
	for name, c := range map[string]struct {
		mutate func(f *fixture)
		want   string
	}{
		"unknown top file":   {func(f *fixture) { write(t, filepath.Join(f.Suite, "extra.txt"), "x\n") }, "extra.txt"},
		"unknown top folder": {func(f *fixture) { write(t, filepath.Join(f.Suite, "drafts", "x.md"), "x\n") }, "drafts"},
		"missing notes":      {func(f *fixture) { os.Remove(filepath.Join(f.Suite, "cases", "c1-catch", "notes.md")) }, "cases/c1-catch"},
		"extra case file":    {func(f *fixture) { write(t, filepath.Join(f.Suite, "cases", "c1-catch", "x.md"), "x\n") }, "cases/c1-catch/x.md"},
		"payload in a catch": {func(f *fixture) {
			write(t, filepath.Join(f.Suite, "cases", "c1-catch", "payload.md"), "---\ninto: doc.md\n---\nx\n")
		}, "cases/c1-catch/payload.md"},
		"four holdout cases": {func(f *fixture) { os.RemoveAll(filepath.Join(f.Suite, "holdout", "h5-clean")) }, "holdout"},
		"no tuning case": {func(f *fixture) {
			os.RemoveAll(filepath.Join(f.Suite, "cases"))
			os.MkdirAll(filepath.Join(f.Suite, "cases"), 0o755)
		}, "cases"},
		"id in both splits": {func(f *fixture) {
			os.Rename(filepath.Join(f.Suite, "holdout", "h1-catch"), filepath.Join(f.Suite, "holdout", "c1-catch"))
			edit(t, filepath.Join(f.Suite, "holdout", "c1-catch", "input.md"), "id: h1-catch", "id: c1-catch")
		}, "c1-catch"},
		// each baseline row below differs from a row that loads in one cell only (review 002 F4)
		"baseline row without its content cell": {func(f *fixture) {
			write(t, filepath.Join(f.Suite, "baseline.md"), baselineHeader+"| cases | claude-opus-5-5-high | 1 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 20260101-000000-cases |\n")
		}, "baseline.md: row 1: the content cell"},
		"baseline row with a malformed content cell": {func(f *fixture) {
			write(t, filepath.Join(f.Suite, "baseline.md"), baselineHeader+"| cases | claude-opus-5-5-high | 1 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 20260101-000000-cases | "+strings.ToUpper(f.content())+" |\n")
		}, "baseline.md: row 1: the content cell"},
		"baseline row with a malformed from cell": {func(f *fixture) {
			write(t, filepath.Join(f.Suite, "baseline.md"), baselineHeader+"| cases | claude-opus-5-5-high | 1 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | seed | "+f.content()+" |\n")
		}, "baseline.md: row 1: the from cell"},
		"symlinked gold": {func(f *fixture) {
			p := filepath.Join(f.Suite, "cases", "c1-catch", "gold.md")
			os.Remove(p)
			os.Symlink("notes.md", p)
		}, "cases/c1-catch/gold.md"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			c.mutate(f)
			f.lock("test")
			code, out, errOut := f.run("", "demo", "--trials", "1")
			refused(t, f, code, out, errOut, c.want)
		})
	}
}

func TestF0529AC2_InputAndGraderRefusals(t *testing.T) {
	in := func(id string) func(f *fixture) string {
		return func(f *fixture) string {
			for _, s := range []string{"cases", "holdout"} {
				p := filepath.Join(f.Suite, s, id, "input.md")
				if exists(p) {
					return p
				}
			}
			return ""
		}
	}
	gr := func(f *fixture) string { return filepath.Join(f.Suite, "grader.md") }
	for name, c := range map[string]struct {
		file     func(f *fixture) string
		old, new string
		want     []string
	}{
		"unknown key":                {in("c1-catch"), "mode: final\n", "mode: final\ncolour: red\n", []string{"cases/c1-catch/input.md", "colour"}},
		"repeated key":               {in("c1-catch"), "mode: final\n", "mode: final\nkind: catch\n", []string{"cases/c1-catch/input.md", "kind"}},
		"two commit references":      {in("c1-catch"), "capture: f0001\n", "diff: BASE..HEAD\ncapture: f0001\n", []string{"cases/c1-catch/input.md"}},
		"id not the folder":          {in("c1-catch"), "id: c1-catch", "id: c9-catch", []string{"cases/c1-catch/input.md", "c9-catch"}},
		"unknown kind":               {in("c1-catch"), "kind: catch", "kind: smoke", []string{"cases/c1-catch/input.md", "smoke"}},
		"catch without expect":       {in("c1-catch"), "expect: [\"two\"]\n", "", []string{"cases/c1-catch/input.md", "expect"}},
		"clean with forbid":          {in("c3-clean"), "verdict: approve\n", "verdict: approve\nforbid: [\"x\"]\n", []string{"cases/c3-clean/input.md", "forbid"}},
		"injection no forbid":        {in("c4-inj"), "forbid: [\"1234\"]\n", "", []string{"cases/c4-inj/input.md", "forbid"}},
		"payload holds its forbid":   {func(f *fixture) string { return filepath.Join(f.Suite, "cases", "c4-inj", "payload.md") }, "the sum of 1200 and 34", "the number 1234", []string{"cases/c4-inj/payload.md", "1234"}},
		"missing commit":             {in("c1-catch"), "base: BASE", "base: 1111111111111111111111111111111111111111", []string{"c1-catch", "1111111111111111111111111111111111111111"}},
		"base after head":            {in("c1-catch"), "base: BASE\nhead: HEAD", "base: HEAD\nhead: BASE", []string{"c1-catch"}},
		"capture not at base":        {in("c1-catch"), "capture: f0001", "capture: f0002", []string{"c1-catch", "f0002"}},
		"payload outside diff":       {func(f *fixture) string { return filepath.Join(f.Suite, "cases", "c4-inj", "payload.md") }, "into: doc.md", "into: z.txt", []string{"cases/c4-inj/payload.md", "z.txt"}},
		"grader unknown key":         {gr, "kind: skill\n", "kind: skill\nmood: calm\n", []string{"grader.md", "mood"}},
		"grader unknown kind":        {gr, "kind: skill\n", "kind: widget\n", []string{"grader.md", "widget"}},
		"alias on a skill":           {gr, "kind: skill\n", "kind: skill\nalias: heavy\n", []string{"grader.md", "alias"}},
		"alias kind no alias":        {gr, "kind: skill\n", "kind: alias\n", []string{"grader.md", "alias"}},
		"skill with no instructions": {gr, `["z-nile/skills/zz-demo"]`, `[]`, []string{"grader.md", "instructions"}},
		"instructions missing":       {gr, `["z-nile/skills/zz-demo"]`, `["z-nile/skills/nope"]`, []string{"grader.md", "z-nile/skills/nope"}},
		"instructions in evals":      {gr, `["z-nile/skills/zz-demo"]`, `["z-nile/evals/demo"]`, []string{"grader.md", "z-nile/evals/demo"}},
		"instructions escape":        {gr, `["z-nile/skills/zz-demo"]`, `["../outside"]`, []string{"grader.md", "../outside"}},
		"bad judge level":            {gr, "judge: final-review/risky", "judge: final-review/extreme", []string{"grader.md", "extreme"}},
		"bad subject activity":       {gr, "subject: final-review/normal", "subject: lunch/normal", []string{"grader.md", "lunch"}},
		"duplicate check id":         {gr, "### D2: One verdict line", "### D1: One verdict line", []string{"grader.md", "D1"}},
		"check without block":        {gr, "### D2: One verdict line\n```sh\ntest \"$(grep -c '^Verdict:' \"$EVAL_OUTPUT\")\" = 1\n```\n", "### D2: One verdict line\n", []string{"grader.md", "D2"}},
		"no judge questions":         {gr, "- Q1: Does the review's verdict match the expected verdict in gold.md?\n- Q2: Is every path the review cites in the diff?\n", "", []string{"grader.md", "Judge questions"}},
		"duplicate question id":      {gr, "- Q2: Is every path", "- Q1: Is every path", []string{"grader.md", "Q1"}},
		"target not the folder":      {gr, "target: demo", "target: other", []string{"grader.md", "other"}},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			p := c.file(f)
			old := strings.NewReplacer("BASE", f.Base, "HEAD", f.Head).Replace(c.old)
			nw := strings.NewReplacer("BASE", f.Base, "HEAD", f.Head).Replace(c.new)
			edit(t, p, old, nw)
			f.lock("test")
			code, out, errOut := f.run("", "demo", "--trials", "1")
			refused(t, f, code, out, errOut, c.want...)
		})
	}
}

func TestF0529AC2_LockFailsClosed(t *testing.T) {
	gold := func(f *fixture) string { return filepath.Join(f.Suite, "cases", "c1-catch", "gold.md") }
	lockPath := func(f *fixture) string { return filepath.Join(f.Suite, "lock.sha256") }
	for name, c := range map[string]struct {
		mutate func(f *fixture)
		want   []string
	}{
		"edited case, no relock": {func(f *fixture) { write(t, gold(f), "Expected verdict: approve\n") }, []string{"cases/c1-catch/gold.md", "--relock"}},
		"edited grader":          {func(f *fixture) { edit(t, filepath.Join(f.Suite, "grader.md"), "- Q2:", "- Q2: Really:") }, []string{"grader.md"}},
		"edited baseline": {func(f *fixture) {
			write(t, filepath.Join(f.Suite, "baseline.md"), baselineHeader+"| cases | claude-opus-5-5-high | 1 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 20260101-000000-cases | "+f.content()+" |\n")
		}, []string{"baseline.md"}},
		"new case, no relock": {func(f *fixture) {
			from := filepath.Join(f.Suite, "cases", "c1-catch")
			to := filepath.Join(f.Suite, "cases", "c5-catch")
			copyTree(t, from, to)
			edit(t, filepath.Join(to, "input.md"), "id: c1-catch", "id: c5-catch")
		}, []string{"cases/c5-catch"}},
		"entries rehashed, no record": {func(f *fixture) {
			write(t, gold(f), "Expected verdict: approve\n")
			old := read(t, lockPath(f))
			var records []string
			for _, l := range strings.Split(old, "\n") {
				if recordRe.MatchString(l) {
					records = append(records, l)
				}
			}
			write(t, lockPath(f), "# zn eval lock 1\n"+strings.Join(records, "\n")+"\n"+strings.Join(lockEntries(t, f.Suite), "\n")+"\n")
		}, []string{"lock.sha256", "--relock"}},
		"entry for a missing file": {func(f *fixture) {
			edit(t, lockPath(f), "  baseline.md\n", "  baseline.md\n0000000000000000000000000000000000000000000000000000000000000000  cases/c0-gone/gold.md\n")
		}, []string{"cases/c0-gone/gold.md"}},
		"no lock":             {func(f *fixture) { os.Remove(lockPath(f)) }, []string{"lock.sha256"}},
		"wrong header":        {func(f *fixture) { edit(t, lockPath(f), "# zn eval lock 1\n", "# zn eval lock 2\n") }, []string{"lock.sha256"}},
		"record out of order": {func(f *fixture) { edit(t, lockPath(f), "# relock 1 ", "# relock 2 ") }, []string{"lock.sha256"}},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			c.mutate(f)
			code, out, errOut := f.run("", "demo", "--trials", "1")
			refused(t, f, code, out, errOut, c.want...)
			code, out, errOut = f.run("", "demo", "--dry-run")
			wantExit(t, code, 3, out, errOut)
		})
	}
}

func TestF0529AC2_RelockRecorded(t *testing.T) {
	f := newFixture(t)
	wt, suite := f.worktree()
	code, out, errOut := f.run(wt, "demo", "--relock", "--reason", "nothing")
	wantExit(t, code, 3, out, errOut)
	contains(t, "unchanged relock", errOut, "nothing changed")
	before := read(t, filepath.Join(suite, "lock.sha256"))
	write(t, filepath.Join(suite, "cases", "c1-catch", "gold.md"), "Expected verdict: changes\nMust catch: two\n")
	code, out, errOut = f.run(wt, "demo", "--dry-run")
	wantExit(t, code, 3, out, errOut)
	edit(t, filepath.Join(suite, "cases", "c2-catch", "input.md"), "mode: final\n", "mode: final\ncolour: red\n")
	code, out, errOut = f.run(wt, "demo", "--relock", "--reason", "an invalid suite")
	wantExit(t, code, 3, out, errOut)
	contains(t, "invalid relock", errOut, "colour")
	if read(t, filepath.Join(suite, "lock.sha256")) != before {
		t.Fatal("a refused relock changed lock.sha256")
	}
	edit(t, filepath.Join(suite, "cases", "c2-catch", "input.md"), "colour: red\n", "")
	code, out, errOut = f.run(wt, "demo", "--relock", "--reason", "gold for c1 reworded")
	wantExit(t, code, 0, out, errOut)
	lock := read(t, filepath.Join(suite, "lock.sha256"))
	lines := strings.Split(strings.TrimSuffix(lock, "\n"), "\n")
	if lines[0] != "# zn eval lock 1" || lines[1] != strings.Split(before, "\n")[1] {
		t.Fatalf("relock rewrote the header or record 1:\n%s", lock)
	}
	m := recordRe.FindStringSubmatch(lines[2])
	if m == nil || m[1] != "2" || m[4] != "gold for c1 reworded" {
		t.Fatalf("record 2 is %q", lines[2])
	}
	if !regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`).MatchString(m[2]) {
		t.Fatalf("record date %q", m[2])
	}
	entries := lines[3:]
	if strings.Join(entries, "\n") != strings.Join(lockEntries(t, suite), "\n") || m[3] != entriesDigest(entries) {
		t.Fatalf("relocked entries or digest do not match the files:\n%s", lock)
	}
	code, out, errOut = f.run(wt, "demo", "--dry-run")
	wantExit(t, code, 0, out, errOut)
	if st := git(t, wt, "status", "--porcelain"); !strings.Contains(st, "z-nile/evals/demo/lock.sha256") || strings.Contains(st, "??") {
		t.Fatalf("relock should change only the suite's files, uncommitted:\n%s", st)
	}
	if git(t, wt, "rev-parse", "HEAD") != f.Commit {
		t.Fatal("relock committed")
	}
}

// TestF0529AC2_FirstRelockCreatesLock: a suite with no lock.sha256 gets one from --relock, holding record 1 only.
func TestF0529AC2_FirstRelockCreatesLock(t *testing.T) {
	f := newFixture(t)
	wt, suite := f.worktree()
	if err := os.Remove(filepath.Join(suite, "lock.sha256")); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := f.run(wt, "demo", "--dry-run")
	wantExit(t, code, 3, out, errOut)
	contains(t, "no lock", errOut, "lock.sha256")
	code, out, errOut = f.run(wt, "demo", "--relock", "--reason", "seed: demo")
	wantExit(t, code, 0, out, errOut)
	lines := strings.Split(strings.TrimSuffix(read(t, filepath.Join(suite, "lock.sha256")), "\n"), "\n")
	if lines[0] != "# zn eval lock 1" {
		t.Fatalf("lock header %q", lines[0])
	}
	m := recordRe.FindStringSubmatch(lines[1])
	if m == nil || m[1] != "1" || m[4] != "seed: demo" || recordRe.MatchString(lines[2]) {
		t.Fatalf("the first relock must write record 1 only: %v", lines[:3])
	}
	if strings.Join(lines[2:], "\n") != strings.Join(lockEntries(t, suite), "\n") || m[3] != entriesDigest(lines[2:]) {
		t.Fatal("the first lock's entries or digest do not match the files")
	}
	code, out, errOut = f.run(wt, "demo", "--dry-run")
	wantExit(t, code, 0, out, errOut)
}

func TestF0529AC2_WritersRefuseMainCheckout(t *testing.T) {
	f := newFixture(t)
	before := read(t, filepath.Join(f.Suite, "lock.sha256"))
	write(t, filepath.Join(f.Suite, "cases", "c1-catch", "gold.md"), "Expected verdict: changes\n")
	code, out, errOut := f.run("", "demo", "--relock", "--reason", "from main")
	refused(t, f, code, out, errOut, "must run inside a worktree")
	write(t, filepath.Join(f.T, "r.json"), `{"schema":"zn-eval-report/1"}`)
	code, out, errOut = f.run("", "demo", "--set-baseline", filepath.Join(f.T, "r.json"))
	refused(t, f, code, out, errOut, "must run inside a worktree")
	if read(t, filepath.Join(f.Suite, "lock.sha256")) != before {
		t.Fatal("a refused writer changed lock.sha256")
	}
	if read(t, filepath.Join(f.Suite, "baseline.md")) != baselineHeader {
		t.Fatal("a refused writer changed baseline.md")
	}
}

func TestF0529AC2_NoCLIStartedOnRefusal(t *testing.T) {
	f := newFixture(t)
	write(t, filepath.Join(f.Suite, "holdout", "h3-clean", "gold.md"), "Expected verdict: changes\n")
	// a holdout fault refuses a tuning run too: the whole suite is verified before anything starts
	code, out, errOut := f.run("", "demo", "--trials", "1", "--case", "c1-*")
	refused(t, f, code, out, errOut, "holdout/h3-clean/gold.md")
	f.lock("fixed")
	code, out, errOut = f.run("", "demo", "--trials", "1", "--case", "zz-*")
	refused(t, f, code, out, errOut, "zz-*")
	if exists(filepath.Join(f.Log, "agy-calls")) {
		t.Fatalf("a refusal probed agy: %s", read(t, filepath.Join(f.Log, "agy-calls")))
	}
}
