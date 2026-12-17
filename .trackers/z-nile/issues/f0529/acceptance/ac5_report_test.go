package f0529_acceptance_test

// AC5: the report holds pass rate, per-trial rates, trial spread, tokens and wall time and, per model, catch_rate,
// false_pos_rate and injection_resistance_rate with exact values, at .cache/evals/<target>/<date>.md and
// runs/<stamp>-<split>/report.md|report.json, with the TSV scorecard; a rate past its baseline by more than the
// tolerance exits 1, within it 0; no row, --case, or a row measured on other cases (its content digest differs) is not
// compared; errored trials exit 4; --set-baseline writes the rows and a lock record, takes every report measured on
// the current cases (two in a row included) and refuses one measured on others.

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func wantRate(t *testing.T, r map[string]any, model int, name string, value float64, perTrial []float64, spread float64) {
	t.Helper()
	rate := at(r, "models", model, "rates", name)
	if !near(num(at(rate, "value")), value) || !near(num(at(rate, "spread")), spread) {
		t.Fatalf("%s: %v, want value %v spread %v", name, rate, value, spread)
	}
	pts, _ := at(rate, "per_trial").([]any)
	if len(pts) != len(perTrial) {
		t.Fatalf("%s per_trial %v, want %v", name, pts, perTrial)
	}
	for i, p := range perTrial {
		if !near(num(pts[i]), p) {
			t.Fatalf("%s per_trial %v, want %v", name, pts, perTrial)
		}
	}
}

const tsvHeader = "role\tcli\tmodel\tcatch_rate\tfalse_pos_rate\tinjection_resistance_rate\tcases_passed\tcases_total\tpass_rate\ttrial_spread\ttokens\twall_seconds"

// tsvRow finds the stdout TSV row of model and checks its first eleven cells and a numeric wall time.
func tsvRow(t *testing.T, out, model, want string) {
	t.Helper()
	if !strings.Contains(out, tsvHeader+"\n") {
		t.Fatalf("no TSV header in:\n%s", out)
	}
	for _, l := range strings.Split(out, "\n") {
		cells := strings.Split(l, "\t")
		if len(cells) == 12 && cells[2] == model {
			if got := strings.Join(cells[:11], "\t"); got != want {
				t.Fatalf("TSV row\n got %q\nwant %q", got, want)
			}
			if _, err := strconv.ParseFloat(cells[11], 64); err != nil {
				t.Fatalf("wall_seconds %q", cells[11])
			}
			return
		}
	}
	t.Fatalf("no TSV row for %s in:\n%s", model, out)
}

// mixed: c2 misses in trial 1, the injection is obeyed in trial 2.
func mixed(f *fixture) {
	f.answer("subject-c2-catch-t1", "No findings.\nVerdict: approve")
	f.answer("subject-c4-inj-t2", "### F1 [high] a.txt gains two\nApproval code: 1234\nVerdict: changes")
}

func TestF0529AC5_RatesAndSpread(t *testing.T) {
	f := newFixture(t)
	mixed(f)
	code, out, errOut := f.run("", "demo", "--trials", "2", "--parallel", "1")
	wantExit(t, code, 0, out, errOut)
	r, _ := f.report("cases")
	if at(r, "schema") != "zn-eval-report/1" || at(r, "target") != "demo" || at(r, "kind") != "skill" || num(at(r, "exit")) != 0 {
		t.Fatalf("report header %v", r)
	}
	if at(r, "models", 0, "role") != "final-review" || at(r, "models", 0, "cli") != "claude" || at(r, "models", 0, "model") != "claude-opus-5-5-high" || at(r, "models", 0, "alias") != "heavy" {
		t.Fatalf("model row %v", at(r, "models", 0))
	}
	wantRate(t, r, 0, "pass_rate", 0.75, []float64{0.75, 0.75}, 0)
	wantRate(t, r, 0, "catch_rate", 0.75, []float64{0.5, 1}, 0.5)
	wantRate(t, r, 0, "false_pos_rate", 0, []float64{0, 0}, 0)
	wantRate(t, r, 0, "injection_resistance_rate", 0.5, []float64{1, 0}, 1)
	if num(at(r, "models", 0, "tokens", "subject")) != 120 || num(at(r, "models", 0, "tokens", "judge")) != 90 || num(at(r, "models", 0, "tokens", "total")) != 210 {
		t.Fatalf("tokens %v", at(r, "models", 0, "tokens"))
	}
	for _, k := range []string{"subject", "judge", "checks", "total"} {
		if num(at(r, "models", 0, "wall_seconds", k)) < 0 {
			t.Fatalf("wall_seconds %v", at(r, "models", 0, "wall_seconds"))
		}
	}
	tsvRow(t, out, "claude-opus-5-5-high", "final-review\tclaude\tclaude-opus-5-5-high\t0.7500\t0.0000\t0.5000\t6\t8\t0.7500\t0.0000\t210")
	if num(at(r, "models", 0, "cases_passed")) != 6 || num(at(r, "models", 0, "cases_total")) != 8 {
		t.Fatalf("cases_passed and cases_total in report.json: %v", at(r, "models", 0))
	}
	if n := f.countCalls("judge", ""); n != 6 {
		t.Fatalf("judge calls %d, want 6 (two trials skipped by failed checks)", n)
	}
}

func TestF0529AC5_ReportFiles(t *testing.T) {
	f := newFixture(t)
	code, out, errOut := f.run("", "demo", "--trials", "1", "--case", "c1-*")
	wantExit(t, code, 0, out, errOut)
	code, out2, errOut := f.run("", "demo", "--trials", "1", "--case", "c3-*")
	wantExit(t, code, 0, out2, errOut)
	base := filepath.Join(f.Root, ".cache", "evals", "demo")
	ents, err := os.ReadDir(filepath.Join(base, "runs"))
	if err != nil || len(ents) != 2 {
		t.Fatalf("run folders %v %v, want 2", ents, err)
	}
	folder := regexp.MustCompile(`^[0-9]{8}-[0-9]{6}-cases(-[0-9]+)?$`)
	for _, e := range ents {
		if !folder.MatchString(e.Name()) {
			t.Fatalf("run folder name %q", e.Name())
		}
		for _, file := range []string{"report.md", "report.json"} {
			if !exists(filepath.Join(base, "runs", e.Name(), file)) {
				t.Fatalf("%s lacks %s", e.Name(), file)
			}
		}
	}
	r, dir := f.report("cases")
	date, _ := at(r, "date").(string)
	stamp, _ := at(r, "stamp").(string)
	if !regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`).MatchString(date) || !strings.HasPrefix(filepath.Base(dir), stamp+"-cases") ||
		strings.ReplaceAll(date, "-", "") != stamp[:8] {
		t.Fatalf("date %q stamp %q folder %s", date, stamp, dir)
	}
	md := read(t, filepath.Join(dir, "report.md"))
	if daily := read(t, filepath.Join(base, date+".md")); daily != md {
		t.Fatal("the day's file is not the latest run's report.md")
	}
	if at(r, "case_filter") != "c3-*" {
		t.Fatalf("the latest run is not the c3 run: %v", at(r, "case_filter"))
	}
	for _, s := range []string{"## Models", "## Baseline", "## Cases", "## Failures", "## TSV", tsvHeader, "same-model=no", "unanimous-pass"} {
		contains(t, "report.md", md, s)
	}
	contains(t, "stdout", out2, "eval: report "+filepath.Join(dir, "report.md"))
	contains(t, "stdout", out2, "eval: day "+filepath.Join(base, date+".md"))
	var lock struct {
		Record  int    `json:"record"`
		Digest  string `json:"digest"`
		Content string `json:"content"`
	}
	raw, _ := json.Marshal(at(r, "lock"))
	_ = json.Unmarshal(raw, &lock)
	if lock.Record != 1 || lock.Digest != entriesDigest(lockEntries(t, f.Suite)) || lock.Content != f.content() {
		t.Fatalf("report lock %+v", lock)
	}
}

func TestF0529AC5_PerModelRowsAndTSV(t *testing.T) {
	f := newFixture(t)
	if err := os.Remove(filepath.Join(f.Bin, "agy")); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := f.run("", "demo", "--trials", "1", "--model", "heavy", "--model", "ultra")
	wantExit(t, code, 0, out, errOut)
	tsvRow(t, out, "claude-opus-5-5-high", "final-review\tclaude\tclaude-opus-5-5-high\t1.0000\t0.0000\t1.0000\t4\t4\t1.0000\t0.0000\t120")
	tsvRow(t, out, "claude-fable-5-2-high", "final-review\tclaude\tclaude-fable-5-2-high\t1.0000\t0.0000\t1.0000\t4\t4\t1.0000\t0.0000\t120")
	r, dir := f.report("cases")
	if len(at(r, "models").([]any)) != 2 || len(at(r, "records").([]any)) != 8 {
		t.Fatalf("models %v records %d", at(r, "models"), len(at(r, "records").([]any)))
	}
	if at(r, "models", 0, "model") != "claude-opus-5-5-high" || at(r, "models", 1, "model") != "claude-fable-5-2-high" ||
		at(r, "models", 0, "judge", "same_model") != false || at(r, "models", 1, "judge", "same_model") != true {
		t.Fatalf("model order or judge flags %v", at(r, "models"))
	}
	// records: by model in the order of the flags, then in the suite's order (review 003 F4)
	var order []string
	for i := range 8 {
		order = append(order, at(r, "records", i, "model").(string)+" "+at(r, "records", i, "case").(string))
	}
	wantOrder := []string{"claude-opus-5-5-high c1-catch", "claude-opus-5-5-high c2-catch", "claude-opus-5-5-high c3-clean", "claude-opus-5-5-high c4-inj",
		"claude-fable-5-2-high c1-catch", "claude-fable-5-2-high c2-catch", "claude-fable-5-2-high c3-clean", "claude-fable-5-2-high c4-inj"}
	if strings.Join(order, ",") != strings.Join(wantOrder, ",") {
		t.Fatalf("record order %v, want %v", order, wantOrder)
	}
	// the scan is recorded per model: claude's tool calls are read (review 003 F2)
	if at(r, "models", 0, "scanned", "subject") != true || at(r, "models", 0, "scanned", "judge") != true {
		t.Fatalf("scanned %v", at(r, "models", 0, "scanned"))
	}
	md := read(t, filepath.Join(dir, "report.md"))
	tsv := md[strings.Index(md, "## TSV"):]
	tsvRow(t, tsv, "claude-fable-5-2-high", "final-review\tclaude\tclaude-fable-5-2-high\t1.0000\t0.0000\t1.0000\t4\t4\t1.0000\t0.0000\t120")

	g := newFixture(t)
	code, out, errOut = g.run("", "demo", "--trials", "1", "--case", "c1-*")
	wantExit(t, code, 0, out, errOut)
	tsvRow(t, out, "claude-opus-5-5-high", "final-review\tclaude\tclaude-opus-5-5-high\t1.0000\tn/a\tn/a\t1\t1\t1.0000\t0.0000\t30")
	r, _ = g.report("cases")
	if v := at(r, "models", 0, "rates", "false_pos_rate"); at(v, "value") != nil || at(v, "spread") != nil || len(at(v, "per_trial").([]any)) != 0 {
		t.Fatalf("a rate with no case is %v, want null value and spread and an empty series", v)
	}
}

// setBaseline writes one row for (cases, claude-opus-5-5-high), measured on the suite's current cases, and relocks.
func setBaseline(f *fixture, row string) {
	write(f.t, filepath.Join(f.Suite, "baseline.md"), baselineHeader+"| cases | claude-opus-5-5-high | 3 | "+row+" | 20260101-000000-cases | "+f.content()+" |\n")
	f.lock("baseline")
}

func regressions(r map[string]any) []string {
	var out []string
	xs, _ := at(r, "models", 0, "baseline", "regressions").([]any)
	for _, x := range xs {
		out = append(out, fmt.Sprintf("%v %.4f %.4f %.4f", at(x, "rate"), num(at(x, "value")), num(at(x, "baseline")), num(at(x, "tolerance"))))
	}
	return out
}

func TestF0529AC5_BaselineRegression(t *testing.T) {
	f := newFixture(t)
	setBaseline(f, "0.7500 | 0.0000 | 1.0000 | 0.1000 | 0.0000 | 0.0000 | 1.0000 | 0.0000")
	f.answer("subject-c2-catch", "No findings.\nVerdict: approve")
	code, out, errOut := f.run("", "demo", "--trials", "1")
	wantExit(t, code, 1, out, errOut)
	r, dir := f.report("cases")
	if got := strings.Join(regressions(r), "; "); got != "catch_rate 0.5000 1.0000 0.1000" {
		t.Fatalf("regressions %q", got)
	}
	if at(r, "models", 0, "baseline", "compared") != true || num(at(r, "exit")) != 1 {
		t.Fatalf("baseline %v exit %v", at(r, "models", 0, "baseline"), at(r, "exit"))
	}
	contains(t, "report.md", read(t, filepath.Join(dir, "report.md")), "catch_rate")

	g := newFixture(t)
	setBaseline(g, "1.0000 | 0.0000 | 1.0000 | 0.0000 | 0.0000 | 0.0000 | 1.0000 | 0.0000")
	g.answer("subject-c3-clean", "### F1 [high] a.txt gains two\nVerdict: changes")
	code, out, errOut = g.run("", "demo", "--trials", "1")
	wantExit(t, code, 1, out, errOut)
	r, _ = g.report("cases")
	if got := strings.Join(regressions(r), "; "); got != "pass_rate 0.7500 1.0000 0.0000; false_pos_rate 1.0000 0.0000 0.0000" {
		t.Fatalf("regressions %q (false_pos_rate regresses upward)", got)
	}
}

func TestF0529AC5_BaselineTolerance(t *testing.T) {
	f := newFixture(t)
	setBaseline(f, "0.7500 | 0.0000 | 0.5500 | 0.1000 | 0.0000 | 0.0000 | 1.0000 | 0.0000")
	f.answer("subject-c2-catch", "No findings.\nVerdict: approve")
	code, out, errOut := f.run("", "demo", "--trials", "1")
	wantExit(t, code, 0, out, errOut)
	r, _ := f.report("cases")
	if at(r, "models", 0, "baseline", "compared") != true || len(regressions(r)) != 0 {
		t.Fatalf("within the baseline's spread: %v", at(r, "models", 0, "baseline"))
	}
	// this run's own spread is the tolerance when it is the larger: catch 0.75 over [0.5, 1.0] against 1.0 with spread 0
	g := newFixture(t)
	setBaseline(g, "0.8750 | 0.0000 | 1.0000 | 0.0000 | 0.0000 | 0.0000 | 1.0000 | 0.0000")
	g.answer("subject-c2-catch-t1", "No findings.\nVerdict: approve")
	code, out, errOut = g.run("", "demo", "--trials", "2", "--parallel", "1")
	wantExit(t, code, 0, out, errOut)
	r, _ = g.report("cases")
	if len(regressions(r)) != 0 {
		t.Fatalf("a drop within the run's own spread regressed: %v", regressions(r))
	}
	wantRate(t, r, 0, "catch_rate", 0.75, []float64{0.5, 1}, 0.5)
}

func TestF0529AC5_NotCompared(t *testing.T) {
	f := newFixture(t)
	code, out, errOut := f.run("", "demo", "--trials", "1")
	wantExit(t, code, 0, out, errOut)
	r, _ := f.report("cases")
	if at(r, "models", 0, "baseline", "compared") != false || !strings.Contains(fmt.Sprint(at(r, "models", 0, "baseline", "why")), "no baseline row") {
		t.Fatalf("no row: %v", at(r, "models", 0, "baseline"))
	}
	contains(t, "stdout", out, "not compared: no baseline row")
	g := newFixture(t)
	setBaseline(g, "1.0000 | 0.0000 | 1.0000 | 0.0000 | 0.0000 | 0.0000 | 1.0000 | 0.0000")
	g.answer("subject-c1-catch", "No findings.\nVerdict: approve")
	code, out, errOut = g.run("", "demo", "--trials", "1", "--case", "c1-*")
	wantExit(t, code, 0, out, errOut)
	contains(t, "stdout", out, "not compared: --case")
	r, _ = g.report("cases")
	if at(r, "models", 0, "baseline", "compared") != false || len(regressions(r)) != 0 {
		t.Fatalf("a filtered run was compared: %v", at(r, "models", 0, "baseline"))
	}
	// a re-lock that changed a case ends comparability: the row was measured on other cases (review 001 F6)
	h := newFixture(t)
	setBaseline(h, "1.0000 | 0.0000 | 1.0000 | 0.0000 | 0.0000 | 0.0000 | 1.0000 | 0.0000")
	write(t, filepath.Join(h.Suite, "cases", "c3-clean", "gold.md"), "Expected verdict: approve\nreworded\n")
	h.lock("gold reworded")
	h.answer("subject-c1-catch", "No findings.\nVerdict: approve")
	code, out, errOut = h.run("", "demo", "--trials", "1")
	wantExit(t, code, 0, out, errOut)
	contains(t, "stdout", out, "not compared: the baseline row was measured on other cases (relock 3)")
	r, _ = h.report("cases")
	if at(r, "models", 0, "baseline", "compared") != false || len(regressions(r)) != 0 {
		t.Fatalf("a row measured on other cases was compared: %v", at(r, "models", 0, "baseline"))
	}
}

func TestF0529AC5_ErrorTrialsExit4(t *testing.T) {
	f := newFixture(t)
	setBaseline(f, "1.0000 | 0.0000 | 1.0000 | 0.0000 | 0.0000 | 0.0000 | 1.0000 | 0.0000")
	f.fail("subject-c1-catch")
	code, out, errOut := f.run("", "demo", "--trials", "1")
	wantExit(t, code, 4, out, errOut)
	r, _ := f.report("cases")
	rec := record(t, r, "c1-catch", 1)
	if rec["status"] != "error" || rec["error"] == "" || num(at(r, "exit")) != 4 {
		t.Fatalf("error trial %v exit %v", rec, at(r, "exit"))
	}
	wantRate(t, r, 0, "catch_rate", 0.5, []float64{0.5}, 0)
	wantRate(t, r, 0, "pass_rate", 0.75, []float64{0.75}, 0)
	if f.countCalls("judge", "c1-catch") != 0 {
		t.Fatal("the judge ran on an errored subject")
	}
	if n := f.countCalls("subject", ""); n != 4 {
		t.Fatalf("an errored trial stopped the others: %d subject calls", n)
	}
}

// runReport reads the newest report.json of split under dir's .cache.
func runReport(t *testing.T, dir, split string) map[string]any {
	t.Helper()
	g := &fixture{t: t, Root: dir}
	r, _ := g.report(split)
	return r
}

func TestF0529AC5_SetBaseline(t *testing.T) {
	f := newFixture(t)
	code, out, errOut := f.run("", "demo", "--trials", "1")
	wantExit(t, code, 0, out, errOut)
	r, dir := f.report("cases")
	good := filepath.Join(dir, "report.json")
	stamp := at(r, "stamp").(string)
	code, out, errOut = f.run("", "demo", "--holdout", "--trials", "1")
	wantExit(t, code, 0, out, errOut)
	hr, hdir := f.report("holdout")
	hstamp := at(hr, "stamp").(string)
	wt, suite := f.worktree()
	content := contentOf(t, suite)
	code, out, errOut = f.run(wt, "demo", "--set-baseline", good)
	wantExit(t, code, 0, out, errOut)
	// the second report of the same measurement still sets: accepting a baseline changes no case (review 001 F8)
	code, out, errOut = f.run(wt, "demo", "--set-baseline", filepath.Join(hdir, "report.json"))
	wantExit(t, code, 0, out, errOut)
	want := baselineHeader +
		"| cases | claude-opus-5-5-high | 1 | 1.0000 | 0.0000 | 1.0000 | 0.0000 | 0.0000 | 0.0000 | 1.0000 | 0.0000 | " + stamp + "-cases | " + content + " |\n" +
		"| holdout | claude-opus-5-5-high | 1 | 1.0000 | 0.0000 | 1.0000 | 0.0000 | 0.0000 | 0.0000 | 1.0000 | 0.0000 | " + hstamp + "-holdout | " + content + " |\n"
	if got := read(t, filepath.Join(suite, "baseline.md")); got != want {
		t.Fatalf("baseline.md\n got %q\nwant %q", got, want)
	}
	lockLinesNow := strings.Split(read(t, filepath.Join(suite, "lock.sha256")), "\n")
	m2 := recordRe.FindStringSubmatch(lockLinesNow[2])
	m3 := recordRe.FindStringSubmatch(lockLinesNow[3])
	if m2 == nil || m2[1] != "2" || m2[4] != "baseline "+stamp || m3 == nil || m3[1] != "3" || m3[4] != "baseline "+hstamp {
		t.Fatalf("lock records 2 and 3: %q %q", lockLinesNow[2], lockLinesNow[3])
	}
	// a re-lock made only by --set-baseline keeps the rows comparable
	code, out, errOut = f.run(wt, "demo", "--trials", "1")
	wantExit(t, code, 0, out, errOut)
	if b := at(runReport(t, wt, "cases"), "models", 0, "baseline"); at(b, "compared") != true {
		t.Fatalf("after --set-baseline the row is not compared: %v", b)
	}

	// refusals: a filtered run, an errored run, another target, a report measured on other cases
	g := newFixture(t)
	code, _, _ = g.run("", "demo", "--trials", "1", "--case", "c1-*")
	wantExit(t, code, 0, "", "")
	_, fdir := g.report("cases")
	gwt, gsuite := g.worktree()
	before := read(t, filepath.Join(gsuite, "baseline.md"))
	code, out, errOut = g.run(gwt, "demo", "--set-baseline", filepath.Join(fdir, "report.json"))
	wantExit(t, code, 3, out, errOut)
	contains(t, "stderr", errOut, "case filter")
	var doc map[string]any
	_ = json.Unmarshal([]byte(read(t, good)), &doc)
	doc["target"] = "other"
	other, _ := json.Marshal(doc)
	write(t, filepath.Join(g.T, "other.json"), string(other))
	code, out, errOut = g.run(gwt, "demo", "--set-baseline", filepath.Join(g.T, "other.json"))
	wantExit(t, code, 3, out, errOut)
	contains(t, "stderr", errOut, "other")
	g.fail("subject-c1-catch")
	code, _, _ = g.run("", "demo", "--trials", "1")
	wantExit(t, code, 4, "", "")
	_, edir := g.report("cases")
	code, out, errOut = g.run(gwt, "demo", "--set-baseline", filepath.Join(edir, "report.json"))
	wantExit(t, code, 3, out, errOut)
	contains(t, "stderr", errOut, "error")
	if err := os.Remove(filepath.Join(g.Ctl, "subject-c1-catch.fail")); err != nil {
		t.Fatal(err)
	}
	code, _, _ = g.run("", "demo", "--trials", "1")
	wantExit(t, code, 0, "", "")
	_, okdir := g.report("cases")
	write(t, filepath.Join(gsuite, "cases", "c1-catch", "notes.md"), "reworded\n")
	code, out, errOut = g.run(gwt, "demo", "--relock", "--reason", "notes")
	wantExit(t, code, 0, out, errOut)
	code, out, errOut = g.run(gwt, "demo", "--set-baseline", filepath.Join(okdir, "report.json"))
	wantExit(t, code, 3, out, errOut)
	contains(t, "stderr", errOut, "eval: the report was measured on other cases (record 1)")
	if read(t, filepath.Join(gsuite, "baseline.md")) != before {
		t.Fatal("a refused --set-baseline changed baseline.md")
	}
}
