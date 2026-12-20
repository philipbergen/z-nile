package metrics

// f0532 AC3 (sequestered): `./zn metrics` prints the lead time of the done tickets split into internal/leadtime's buckets, a row per
// registered project and one for all, from a git fixture's history, approval.md, Open-to-the-human versions, spend.d and the
// dispatch logs under .cache/dispatch. check.sh runs this file from a copy of z-nile/go under the home's .cache, placed in
// internal/cmd/metrics beside the package's own tests.

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
)

const f0532Hash = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

type f0532Fixture struct {
	t    *testing.T
	repo string
}

func (f f0532Fixture) write(rel, text string) {
	f.t.Helper()
	p := filepath.Join(f.repo, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

// commit commits everything at the given UTC time (2026-12-01THH:MM:SSZ).
func (f f0532Fixture) commit(at, msg string) {
	f.t.Helper()
	env := gittest.Env(f.t, "GIT_COMMITTER_DATE="+at, "GIT_AUTHOR_DATE="+at)
	gittest.Run(f.t, f.repo, env, "add", "-A")
	gittest.Run(f.t, f.repo, env, "commit", "-q", "-m", msg)
}

func (f f0532Fixture) move(from, to string) {
	f.t.Helper()
	if err := os.MkdirAll(filepath.Dir(filepath.Join(f.repo, to)), 0o755); err != nil {
		f.t.Fatal(err)
	}
	gittest.Run(f.t, f.repo, gittest.Env(f.t), "mv", from, to)
}

func f0532Doc(id, status, open string) string {
	return "---\nid: " + id + "\ntype: chore\ntitle: T\nslug: t\nraft: \nstatus: " + status + "\n---\n\n# " + id + ": T\n\n## Open to the human\n" + open + "\n"
}

func f0532Metrics(t *testing.T, repo string) string {
	t.Helper()
	var out, errOut bytes.Buffer
	code := Run(context.Background(), guardutil.Env{RepoRoot: repo, Environ: gittest.Env(t, "ZN_LIVE=off"), Stdout: &out, Stderr: &errOut, SkipBeat: true}, nil)
	if code != 0 {
		t.Fatalf("metrics: exit %d\n%s", code, errOut.String())
	}
	return out.String()
}

// f0532Section is the lead-time section of a metrics report: its heading line through the line before the next blank line.
func f0532Section(t *testing.T, s string) []string {
	t.Helper()
	i := strings.Index(s, "\nLead time by bucket (")
	if i < 0 {
		t.Fatalf("no lead-time section:\n%s", s)
	}
	body := s[i+1:]
	if j := strings.Index(body, "\n\n"); j >= 0 {
		body = body[:j]
	}
	return strings.Split(strings.TrimSuffix(body, "\n"), "\n")
}

func TestF0532MetricsLeadTimeByBucket(t *testing.T) {
	repo := t.TempDir()
	f := f0532Fixture{t, repo}
	gittest.Run(t, repo, gittest.Env(t), "init", "-q", "-b", "main")
	f.write(".gitignore", ".cache/\n")
	f.write("z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n\n"+
		"[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n\n[[project]]\nname = \"snake\"\nroot = \".trackers/snake\"\n")
	zn, pm := ".trackers/z-nile/issues/", ".trackers/pickman/issues/"
	f.write(".trackers/snake/issues/.gitkeep", "")

	// c0101 (z-nile): 00:00 to 10:00. Approval wait 01:00-03:00, measured active 04:00-05:00, unmeasured active 06:30-07:00, quota
	// wait 08:00-09:00, the rest (5.5 h) unclassified: its dispatch log is complete.
	// c0102 (z-nile): 00:00 to 08:00. An unruled Open-to-the-human bullet 00:00-04:00, and no dispatch folder: 4 h unavailable.
	// c0201 (pickman): 00:00 to 02:00. A cap wait 00:20-01:30, the rest unclassified.
	f.write(zn+"c0101/c0101.md", f0532Doc("c0101", "new-a-b-c", "none"))
	f.write(zn+"c0102/c0102.md", f0532Doc("c0102", "new-a-b-c", "- F1: which one? Decision: a or b"))
	f.write(pm+"c0201/c0201.md", f0532Doc("c0201", "new-a-b-c", "none"))
	f.commit("2026-12-01T00:00:00Z", "capture")
	f.write(zn+"c0101/c0101.md", f0532Doc("c0101", "prepared-a-b-c", "none"))
	f.commit("2026-12-01T01:00:00Z", "prepared")
	f.move(pm+"c0201", pm+"done/c0201")
	f.write(pm+"done/c0201/c0201.md", f0532Doc("c0201", "done-a-b-c", "none"))
	f.commit("2026-12-01T02:00:00Z", "done c0201")
	f.write(zn+"c0101/approval.md", "# approval\nwhen\twho\thash\tparts\n2026-12-01T03:00:00Z\tAnn\t"+f0532Hash+"\tdesign="+f0532Hash+"\n")
	f.commit("2026-12-01T03:00:00Z", "approve")
	f.write(zn+"c0102/c0102.md", f0532Doc("c0102", "new-a-b-c", "- F1: which one? Decision: a or b\n  Ruled (user, 2026-12-01): \"a\""))
	f.commit("2026-12-01T04:00:00Z", "ruled")
	f.move(zn+"c0102", zn+"done/c0102")
	f.write(zn+"done/c0102/c0102.md", f0532Doc("c0102", "done-a-b-c", "- F1: which one? Decision: a or b\n  Ruled (user, 2026-12-01): \"a\""))
	f.commit("2026-12-01T08:00:00Z", "done c0102")
	f.move(zn+"c0101", zn+"done/c0101")
	f.write(zn+"done/c0101/c0101.md", f0532Doc("c0101", "done-a-b-c", "none"))
	f.write(zn+"done/c0101/spend.d/host-00000001.tsv", "when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured\n"+
		"2026-12-01 05:00\tbuild\t10\t0\tbuild\t500\tclaude-opus-5-5\t3600.000\t1.000\t3000.000\t\t\n"+
		"2026-12-01 07:00\tbuild\t0\t0\tbuild\t\tclaude-opus-5-5\t1800.000\t1.000\t\t\ttokens,ai\n"+
		"2026-12-01 09:30\t3 runs\t0\t0\tother\t\t\t900.000\t1.000\t\t\ttokens,ai\n")
	f.commit("2026-12-01T10:00:00Z", "done c0101")
	// a done ticket whose document was never committed has no lead time
	f.write(zn+"done/c0103/c0103.md", f0532Doc("c0103", "done-a-b-c", "none"))

	head := "step\toutcome\tstarted\tended\tquestions\n"
	f.write(".cache/dispatch/attempts-since", "2026-11-30T23:00:00Z\n")
	f.write(".cache/dispatch/c0101/state.json", `{"history":[{"step":"z-design","outcome":"quota"},{"step":"z-design","outcome":"ok"}]}`)
	f.write(".cache/dispatch/c0101/attempts.tsv", head+"z-design\tquota\t2026-12-01T07:30:00Z\t2026-12-01T08:00:00Z\tno\n"+
		"z-design\tok\t2026-12-01T09:00:00Z\t2026-12-01T09:30:00Z\tno\n")
	f.write(".cache/dispatch/c0201/state.json", `{"history":[{"step":"z-design","outcome":"cap"},{"step":"z-design","outcome":"ok"}]}`)
	f.write(".cache/dispatch/c0201/attempts.tsv", head+"z-design\tcap\t2026-12-01T00:10:00Z\t2026-12-01T00:20:00Z\tno\n"+
		"z-design\tok\t2026-12-01T01:30:00Z\t2026-12-01T01:40:00Z\tno\n")

	before := gittest.Run(t, repo, gittest.Env(t), "status", "--porcelain")
	s := f0532Metrics(t, repo)
	got := f0532Section(t, s)
	want := []string{
		"Lead time by bucket (done tickets, first commit to closing commit; each share is of the summed lead time of the row's tickets).",
		"| project | tickets | lead hours | human wait | quota wait | measured active | unmeasured active | quota wait unavailable | unclassified | bottleneck |",
		"|---|---|---|---|---|---|---|---|---|---|",
		"| z-nile | 2 | 18.0 | 33.3% | 5.6% | 5.6% | 2.8% | 22.2% | 30.6% | none: quota wait unavailable for 1 of 2 tickets |",
		"| pickman | 1 | 2.0 | 0.0% | 58.3% | 0.0% | 0.0% | 0.0% | 41.7% | quota wait |",
		"| snake | 0 | 0.0 | - | - | - | - | - | - | none: no lead time |",
		"| all | 3 | 20.0 | 30.0% | 10.8% | 5.0% | 2.5% | 20.0% | 31.7% | none: quota wait unavailable for 1 of 3 tickets |",
		"Not counted: 1 done tickets with no lead time (1 no first commit of its document in the history).",
		"Quota wait of the counted tickets (this machine's dispatch logs only): 2 complete, 1 no dispatch state, 0 unreadable, 0 attempts without times, 0 a wait with no end.",
		"Spend rows with no time span (a sum of several runs, or no measured wall and no typed minutes): 1.",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("the section:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	// it comes after the rework lines, and the output keeps its other sections
	if i, j := strings.Index(s, "Lead time by bucket"), strings.Index(s, "Rework"); j < 0 || i < j {
		t.Errorf("the section must follow the rework lines:\n%s", s)
	}
	if after := gittest.Run(t, repo, gittest.Env(t), "status", "--porcelain"); after != before {
		t.Errorf("metrics changed the checkout:\n%s\nwas:\n%s", after, before)
	}

	// with no since marker, no ticket's quota wait was measured: no bottleneck anywhere, and the waits the logs show are not counted
	if err := os.Remove(filepath.Join(repo, ".cache", "dispatch", "attempts-since")); err != nil {
		t.Fatal(err)
	}
	got = f0532Section(t, f0532Metrics(t, repo))
	for _, line := range []string{
		"| pickman | 1 | 2.0 | 0.0% | 0.0% | 0.0% | 0.0% | 100.0% | 0.0% | none: quota wait unavailable for 1 of 1 tickets |",
		"| all | 3 | 20.0 | 30.0% | 0.0% | 5.0% | 2.5% | 62.5% | 0.0% | none: quota wait unavailable for 3 of 3 tickets |",
		"Quota wait of the counted tickets (this machine's dispatch logs only): 0 complete, 1 no dispatch state, 0 unreadable, 2 attempts without times, 0 a wait with no end.",
	} {
		if !strings.Contains(strings.Join(got, "\n"), line) {
			t.Errorf("no marker: missing %q in\n%s", line, strings.Join(got, "\n"))
		}
	}

	// an attempts log that does not parse makes that ticket's record unreadable, not the report fail
	f.write(".cache/dispatch/attempts-since", "2026-11-30T23:00:00Z\n")
	f.write(".cache/dispatch/c0201/attempts.tsv", "garbage\n")
	got = f0532Section(t, f0532Metrics(t, repo))
	if !strings.Contains(strings.Join(got, "\n"), "1 complete, 1 no dispatch state, 1 unreadable, 0 attempts without times") {
		t.Errorf("an unreadable log:\n%s", strings.Join(got, "\n"))
	}
}
