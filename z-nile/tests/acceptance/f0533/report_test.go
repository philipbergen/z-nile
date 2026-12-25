package f0533_acceptance_test

// AC1: zn dream writes only .cache/dream/<local date>.md, replaces it on a rerun, reads origin/main, refuses another window.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestF0533DreamWritesOnlyTheDatedReport(t *testing.T) {
	stripDreamLogRefs := func(s string) string {
		lines := strings.Split(s, "\n")
		out := make([]string, 0, len(lines))
		for _, line := range lines {
			if strings.HasSuffix(line, "\trefs/heads/dream-log") || strings.HasSuffix(line, "\trefs/remotes/origin/dream-log") {
				continue
			}
			out = append(out, line)
		}
		return strings.Join(out, "\n")
	}
	f := newFixture(t)
	before, refs := f.treeOutsideCache(), f.refs()
	headBefore := f.must(f.main, "git", "symbolic-ref", "-q", "HEAD") + "\n" + f.must(f.main, "git", "rev-parse", "HEAD")
	report, out, errOut, code := f.dream(nil)
	if code != 0 || report == "" {
		t.Fatalf("zn dream exited %d and wrote %d bytes:\n%s\n%s", code, len(report), out, errOut)
	}
	if !strings.Contains(out, "dream: wrote .cache/dream/"+f.today()+".md") {
		t.Errorf("stdout does not name the report:\n%s", out)
	}
	if !strings.HasPrefix(report, "# zn dream "+f.today()+"\n") {
		t.Errorf("the report does not start with its title line:\n%s", report)
	}
	for _, want := range []string{"\nWindow: ", "(7d)", "\nRead: origin/main " + f.originMain()[:12],
		"\n## Lesson candidates\n", "\n## Taste candidates\n", "\n## Doc audit\n", "\n### Dead references\n",
		"\n### Contradictions\n", "\n## Eval cases\n"} {
		if !strings.Contains(report, want) {
			t.Errorf("the report lacks %q:\n%s", want, report)
		}
	}
	headAfter := f.must(f.main, "git", "symbolic-ref", "-q", "HEAD") + "\n" + f.must(f.main, "git", "rev-parse", "HEAD")
	if f.treeOutsideCache() != before || headAfter != headBefore || stripDreamLogRefs(f.refs()) != stripDreamLogRefs(refs) {
		t.Error("zn dream changed a file outside .cache, HEAD, a ref outside dream-log, or the index")
	}
	entries, err := os.ReadDir(filepath.Join(f.main, ".cache", "dream"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() != f.today()+".md" {
			t.Errorf(".cache/dream holds %s besides the report (no model step ran)", e.Name())
		}
	}
}

func TestF0533DreamReplacesTheDaysReport(t *testing.T) {
	f := newFixture(t)
	p := filepath.Join(f.main, ".cache", "dream", f.today()+".md")
	f.write(filepath.Dir(p), filepath.Base(p), "an older report of today\n", 0o644)
	report := f.mustDream(nil, "--since", "1d")
	if strings.Contains(report, "an older report of today") {
		t.Error("the rerun appended to today's report instead of replacing it")
	}
	if !strings.Contains(report, "(1d)") {
		t.Errorf("the Window line does not say 1d:\n%s", report)
	}
	old := filepath.Join(filepath.Dir(p), "2026-01-01.md")
	f.write(filepath.Dir(old), filepath.Base(old), "an older day\n", 0o644)
	f.mustDream(nil)
	if b, err := os.ReadFile(old); err != nil || string(b) != "an older day\n" {
		t.Error("a run changed or removed another day's report")
	}
}

func TestF0533DreamRefusesAnotherWindow(t *testing.T) {
	f := newFixture(t)
	for _, since := range []string{"30d", "2d", "7"} {
		report, out, errOut, code := f.dream(nil, "--since", since)
		if code != 2 {
			t.Errorf("--since %s exited %d, want 2:\n%s\n%s", since, code, out, errOut)
		}
		if !strings.Contains(errOut, "--since takes 1d or 7d") {
			t.Errorf("--since %s: stderr does not name the allowed windows:\n%s", since, errOut)
		}
		if report != "" {
			t.Errorf("--since %s wrote a report", since)
		}
	}
}

func TestF0533DreamReadsOriginMainNotTheWorkingTree(t *testing.T) {
	f := newFixture(t)
	f.seedItem("c0301", true, "", map[string]string{"harvest.md": "- final-review-001 F1 (erred zz-demo): one-off: pushed cause\n"})
	f.commitPush("c0301 done")
	// committed but not pushed, then left uncommitted: neither is on origin/main
	f.seedItem("c0302", true, "", map[string]string{"harvest.md": "- final-review-001 F1 (erred zz-demo): one-off: pushed cause\n"})
	f.must(f.main, "git", "add", "-A")
	f.mustEnv(f.main, gitDate(f.now), "git", "commit", "-q", "-m", "c0302 local only")
	f.seedItem("c0303", true, "", map[string]string{"harvest.md": "- final-review-001 F1 (erred zz-demo): one-off: pushed cause\n"})
	report := f.mustDream(nil)
	if strings.Contains(section(report, "Lesson candidates"), "pushed-cause") {
		t.Errorf("a cause on origin/main in one item became a candidate through local commits or files:\n%s", report)
	}
	f.must(f.main, "git", "push", "-q", "origin", "HEAD:main")
	report = f.mustDream(nil)
	if !strings.Contains(section(report, "Lesson candidates"), "pushed-cause") {
		t.Errorf("the cause in two items on origin/main is not a candidate:\n%s", report)
	}
}
