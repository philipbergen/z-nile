package dispatch

// f0532 AC2 (sequestered): the dispatcher logs every attempt it records with its start, its end and whether it left questions.md, in
// attempts.tsv beside the run's state.json, and marks once, in the dispatch home, since when this machine logs every attempt; the
// state.json it writes keeps the shape it had (c0594's goldens pin its bytes). check.sh runs this file from a copy of z-nile/go under
// the home's .cache, placed in internal/cmd/dispatch beside the package's own tests, whose rig it uses.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"znile/internal/modelstep"
)

// f0532Clock is a clock that moves on one second each time it is read, from a fixed start.
func f0532Clock(r *rig) func() time.Time {
	var mu sync.Mutex
	at := time.Date(2026, 12, 20, 8, 0, 0, 0, time.FixedZone("PST", -8*3600))
	r.now = func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		at = at.Add(time.Second)
		return at
	}
	return r.now
}

var f0532Row = regexp.MustCompile(`^[a-z][a-z-]*\t[a-z-]+\t\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ\t\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ\t(yes|no)$`)

func f0532Times(t *testing.T, r *rig, dir string) []AttemptTime {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, AttemptsFile))
	if err != nil {
		t.Fatalf("no %s in %s: %v", AttemptsFile, dir, err)
	}
	lines := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	if lines[0] != "step\toutcome\tstarted\tended\tquestions" {
		t.Fatalf("header %q", lines[0])
	}
	for _, l := range lines[1:] {
		if !f0532Row.MatchString(l) {
			t.Errorf("row %q is not step, outcome, two UTC times and yes or no", l)
		}
	}
	got, err := ReadAttemptTimes(dir)
	if err != nil || len(got) != len(lines)-1 {
		t.Fatalf("ReadAttemptTimes: %d rows, %v; the file has %d", len(got), err, len(lines)-1)
	}
	return got
}

// f0532Keys are the keys of every attempt in state.json's history; the times never join them.
func f0532Keys(t *testing.T, dir string) map[string]bool {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		History []map[string]any `json:"history"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	keys := map[string]bool{}
	for _, a := range doc.History {
		for k := range a {
			keys[k] = true
		}
	}
	for _, bad := range []string{"started", "startedAt", "ended", "endedAt", "questions", "start", "end"} {
		if keys[bad] {
			t.Errorf("state.json's history gained %q: its bytes must stay as c0594's goldens pin them", bad)
		}
	}
	if strings.Contains(string(raw), "attempts") {
		t.Error("state.json names the attempts log")
	}
	return keys
}

func TestF0532ModelAttemptsAreLoggedWithTheirTimes(t *testing.T) {
	t.Parallel()
	r := newRig(t, nil)
	f0532Clock(r)
	var began, ended time.Time
	r.drive = func(modelstep.RunRequest) modelstep.RunResult {
		began = r.now() // the CLI runs between the attempt's start and its end
		ended = r.now()
		return ended0532("quota", "five_hour")
	}
	r.expect(r.run("z-design", "c0010", "--cli", "claude"), 1, "out of quota")
	home := filepath.Join(r.main, ".cache", "dispatch")
	rows := f0532Times(t, r, r.home("c0010"))
	if len(rows) != 1 {
		t.Fatalf("rows %+v", rows)
	}
	a := rows[0]
	if a.Step != "z-design" || a.Outcome != "quota" || a.Questions {
		t.Errorf("row %+v", a)
	}
	if !a.Started.Before(began) || a.Ended.Before(ended) || a.Started.Location() != time.UTC {
		t.Errorf("the attempt %v..%v must hold the CLI's run %v..%v, in UTC", a.Started, a.Ended, began.UTC(), ended.UTC())
	}
	since, ok, err := LoggedSince(home)
	if err != nil || !ok || since.After(a.Started) {
		t.Errorf("since %v %v %v, want a time at or before %v", since, ok, err, a.Started)
	}
	f0532Keys(t, r.home("c0010"))

	// a second attempt is appended, and the since marker never moves
	r.drive = nil
	r.expect(r.run("z-design", "c0010", "--cli", "claude"), 0)
	rows = f0532Times(t, r, r.home("c0010"))
	if len(rows) != 2 || rows[1].Outcome != "ok" || rows[1].Started.Before(rows[0].Ended) {
		t.Errorf("rows %+v", rows)
	}
	again, _, _ := LoggedSince(home)
	if !again.Equal(since) {
		t.Errorf("the since marker moved from %v to %v", since, again)
	}
	if raw, _ := os.ReadFile(filepath.Join(home, SinceFile)); !regexp.MustCompile(`^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ\n$`).Match(raw) {
		t.Errorf("the since marker holds %q", raw)
	}

	// an attempt refused before its CLI starts is logged too, as a moment
	r.expect(r.run("z-design", "c0010", "--cli", "grok"), 1, "grok")
	rows = f0532Times(t, r, r.home("c0010"))
	last := rows[len(rows)-1]
	if len(rows) != 3 || last.Outcome != "undeliverable" || !last.Started.Equal(last.Ended) {
		t.Errorf("a refusal: %+v", rows)
	}
	if n := len(r.state("c0010").History); n != len(rows) {
		t.Errorf("state.json holds %d attempts and the log %d", n, len(rows))
	}
}

func ended0532(outcome, detail string) modelstep.RunResult {
	return ended(modelstep.RunOutcome(outcome), detail, 100)
}

func TestF0532QuestionsAreMarkedAndTheRetryIsTheNextAttempt(t *testing.T) {
	t.Parallel()
	r := newRig(t, nil)
	f0532Clock(r)
	home := r.home("c0010")
	r.drive = func(req modelstep.RunRequest) modelstep.RunResult {
		r.write(req.StateDir+"/questions.md", "## Q1\nWhich?\n")
		return ended0532("ok", "done")
	}
	r.expect(r.run("z-design", "c0010", "--cli", "claude"), 3, "needs the user")
	r.drive = nil
	r.write(home+"/questions.md", "## Q1\nWhich?\nAnswer: this.\n")
	st := r.state("c0010")
	st.Mode = modeStep
	if err := save(st); err != nil {
		t.Fatal(err)
	}
	r.expect(r.run("retry", "c0010", "--cli", "claude"), 0)
	rows := f0532Times(t, r, home)
	if len(rows) != 2 || !rows[0].Questions || rows[1].Questions || rows[1].Started.Before(rows[0].Ended) {
		t.Errorf("rows %+v: the first left questions, the retry did not and came after it", rows)
	}
	f0532Keys(t, home)
}

func TestF0532ScriptStepsAreLogged(t *testing.T) {
	t.Parallel()
	r := newRig(t, nil)
	f0532Clock(r)
	r.expect(r.run("z-ready", "R0013"), 0)
	r.write(r.znLog+".ready-fails", "")
	r.expect(r.run("z-ready", "R0013"), 1)
	rows := f0532Times(t, r, r.home("R0013"))
	if len(rows) != 2 || rows[0].Step != "z-ready" || rows[0].Outcome != "ok" || rows[1].Outcome != "failed" || !rows[0].Started.Before(rows[0].Ended) {
		t.Errorf("rows %+v", rows)
	}
	f0532Keys(t, r.home("R0013"))
}

func TestF0532AttemptsLogParser(t *testing.T) {
	head := "step\toutcome\tstarted\tended\tquestions\n"
	good := head + "z-design\tquota\t2026-12-20T16:00:01Z\t2026-12-20T16:05:00Z\tno\nz-design\tok\t2026-12-20T17:00:00Z\t2026-12-20T17:00:00Z\tyes\n"
	rows, err := ParseAttemptTimes(good)
	if err != nil || len(rows) != 2 || !rows[1].Questions || rows[0].Ended.Sub(rows[0].Started) != 299*time.Second {
		t.Fatalf("good log: %+v %v", rows, err)
	}
	if rows, err := ParseAttemptTimes(head); err != nil || len(rows) != 0 {
		t.Errorf("header only: %+v %v", rows, err)
	}
	for _, c := range []struct{ text, want string }{
		{"step\toutcome\tstarted\tended\n", "line 1"},
		{head + "z-design\tok\t2026-12-20T16:00:00Z\t2026-12-20T16:05:00Z\n", "line 2"},
		{head + "z-design\tok\t2026-12-20 16:00:00\t2026-12-20T16:05:00Z\tno\n", "line 2"},
		{head + "z-design\tok\t2026-12-20T16:00:00-08:00\t2026-12-20T16:05:00Z\tno\n", "line 2"},
		{head + "z-design\tok\t2026-12-20T16:05:00Z\t2026-12-20T16:00:00Z\tno\n", "line 2"},
		{head + "z-design\tok\t2026-12-20T16:00:00Z\t2026-12-20T16:05:00Z\tmaybe\n", "line 2"},
		{good + "\tok\t2026-12-20T16:00:00Z\t2026-12-20T16:05:00Z\tno\n", "line 4"},
	} {
		if _, err := ParseAttemptTimes(c.text); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: %v, want an error naming %s", c.text, err, c.want)
		}
	}
	dir := t.TempDir()
	if rows, err := ReadAttemptTimes(dir); err != nil || rows != nil {
		t.Errorf("a folder with no log: %+v %v", rows, err)
	}
	if err := os.WriteFile(filepath.Join(dir, AttemptsFile), []byte("bad\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadAttemptTimes(dir); err == nil || !strings.Contains(err.Error(), filepath.Join(dir, AttemptsFile)) {
		t.Errorf("a bad log: %v, want an error naming its path", err)
	}
	if _, ok, err := LoggedSince(dir); ok || err != nil {
		t.Errorf("no marker: %v %v", ok, err)
	}
	if err := os.WriteFile(filepath.Join(dir, SinceFile), []byte("yesterday\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := LoggedSince(dir); err == nil || !strings.Contains(err.Error(), SinceFile) {
		t.Errorf("a bad marker: %v", err)
	}
}
