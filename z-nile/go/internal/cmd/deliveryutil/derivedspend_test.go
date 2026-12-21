package deliveryutil

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
)

func TestIsDerivedSpendPath(t *testing.T) {
	t.Parallel()
	cases := []struct {
		path string
		want bool
	}{
		{".trackers/z-nile/rafts/active/R0010/spend.md", true},
		{".trackers/pickman/rafts/done/R0352/spend.md", true},
		{".trackers/z-nile/rafts/R0010/spend.md", false},
		{".trackers/z-nile/issues/active/c0010/spend.md", false},
		{".trackers/z-nile/rafts/active/R0010/R0010.md", false},
		{".trackers/z-nile/rafts/active/../done/R0010/spend.md", false},
		{"src/spend.md", false},
	}
	for _, tc := range cases {
		if got := IsDerivedSpendPath(tc.path); got != tc.want {
			t.Errorf("IsDerivedSpendPath(%q) = %v, want %v", tc.path, got, tc.want)
		}
	}
}

func runGitOK(t *testing.T, dir string, args ...string) {
	t.Helper()
	out, stderr, code, err := cli.GitRun(context.Background(), dir, os.Environ(), args...)
	if err != nil || code != 0 {
		t.Fatalf("git %v failed (%d): %s%s (%v)", args, code, stderr, out, err)
	}
}

func writeRel(t *testing.T, dir, rel, content string) {
	t.Helper()
	abs := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestTakeDerivedSpend(t *testing.T) {
	t.Parallel()
	const spendPath = ".trackers/z-nile/rafts/active/R0010/spend.md"
	ctx := context.Background()

	t.Run("settles only derived raft spend.md taking ours", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		runGitOK(t, dir, "init", "-q", "-b", "main")
		runGitOK(t, dir, "config", "user.name", "t")
		runGitOK(t, dir, "config", "user.email", "t@example.invalid")
		writeRel(t, dir, spendPath, "base\n")
		runGitOK(t, dir, "add", "-A")
		runGitOK(t, dir, "commit", "-q", "-m", "base")
		runGitOK(t, dir, "checkout", "-q", "-b", "side")
		writeRel(t, dir, spendPath, "side\n")
		runGitOK(t, dir, "commit", "-qa", "-m", "side")
		runGitOK(t, dir, "checkout", "-q", "main")
		writeRel(t, dir, spendPath, "main\n")
		runGitOK(t, dir, "commit", "-qa", "-m", "main")
		_, _, code, _ := cli.GitRun(ctx, dir, os.Environ(), "merge", "--no-ff", "--no-commit", "side")
		if code == 0 {
			t.Fatal("expected merge conflict on spend.md")
		}
		settled, reason := TakeDerivedSpend(ctx, guardutil.Env{RepoRoot: dir, Environ: os.Environ()}, nil)
		if !settled || reason != "" {
			t.Fatalf("TakeDerivedSpend = (%v, %q), want (true, \"\")", settled, reason)
		}
		got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(spendPath)))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != "main\n" {
			t.Fatalf("content = %q, want \"main\\n\"", string(got))
		}
	})

	t.Run("fails closed on non-spend conflict without touching spend.md", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		runGitOK(t, dir, "init", "-q", "-b", "main")
		runGitOK(t, dir, "config", "user.name", "t")
		runGitOK(t, dir, "config", "user.email", "t@example.invalid")
		writeRel(t, dir, spendPath, "base\n")
		writeRel(t, dir, "code.txt", "base\n")
		runGitOK(t, dir, "add", "-A")
		runGitOK(t, dir, "commit", "-q", "-m", "base")
		runGitOK(t, dir, "checkout", "-q", "-b", "side")
		writeRel(t, dir, spendPath, "side\n")
		writeRel(t, dir, "code.txt", "side\n")
		runGitOK(t, dir, "commit", "-qa", "-m", "side")
		runGitOK(t, dir, "checkout", "-q", "main")
		writeRel(t, dir, spendPath, "main\n")
		writeRel(t, dir, "code.txt", "main\n")
		runGitOK(t, dir, "commit", "-qa", "-m", "main")
		_, _, code, _ := cli.GitRun(ctx, dir, os.Environ(), "merge", "--no-ff", "--no-commit", "side")
		if code == 0 {
			t.Fatal("expected merge conflict")
		}
		settled, reason := TakeDerivedSpend(ctx, guardutil.Env{RepoRoot: dir, Environ: os.Environ()}, nil)
		if settled || !strings.Contains(reason, "code.txt") {
			t.Fatalf("TakeDerivedSpend = (%v, %q), want refusal naming code.txt", settled, reason)
		}
		unmerged, _, _, _ := cli.GitRun(ctx, dir, os.Environ(), "ls-files", "-u")
		if !strings.Contains(unmerged, spendPath) {
			t.Fatalf("expected spend.md to remain unmerged after refusal, got: %s", unmerged)
		}
	})

	t.Run("settles spend.md and defers alsoSettled paths to caller", func(t *testing.T) {
		t.Parallel()
		const provPath = ".trackers/z-nile/issues/active/c0010/provenance.md"
		dir := t.TempDir()
		runGitOK(t, dir, "init", "-q", "-b", "main")
		runGitOK(t, dir, "config", "user.name", "t")
		runGitOK(t, dir, "config", "user.email", "t@example.invalid")
		writeRel(t, dir, spendPath, "base\n")
		writeRel(t, dir, provPath, "base\n")
		runGitOK(t, dir, "add", "-A")
		runGitOK(t, dir, "commit", "-q", "-m", "base")
		runGitOK(t, dir, "checkout", "-q", "-b", "side")
		writeRel(t, dir, spendPath, "side\n")
		writeRel(t, dir, provPath, "side\n")
		runGitOK(t, dir, "commit", "-qa", "-m", "side")
		runGitOK(t, dir, "checkout", "-q", "main")
		writeRel(t, dir, spendPath, "main\n")
		writeRel(t, dir, provPath, "main\n")
		runGitOK(t, dir, "commit", "-qa", "-m", "main")
		_, _, code, _ := cli.GitRun(ctx, dir, os.Environ(), "merge", "--no-ff", "--no-commit", "side")
		if code == 0 {
			t.Fatal("expected merge conflict")
		}
		settled, reason := TakeDerivedSpend(ctx, guardutil.Env{RepoRoot: dir, Environ: os.Environ()}, func(p string) bool {
			return p == provPath
		})
		if settled || reason != "" {
			t.Fatalf("TakeDerivedSpend = (%v, %q), want (false, \"\")", settled, reason)
		}
		unmerged, _, _, _ := cli.GitRun(ctx, dir, os.Environ(), "ls-files", "-u")
		if strings.Contains(unmerged, spendPath) || !strings.Contains(unmerged, provPath) {
			t.Fatalf("expected spend.md settled and provenance.md left unmerged, got:\n%s", unmerged)
		}
	})
}

func TestIsSpendTSVPathAndUnion(t *testing.T) {
	t.Parallel()
	cases := []struct {
		path string
		want bool
	}{
		{".trackers/pickman/issues/active/c0030/spend.d/host-1234abcd.tsv", true},
		{".trackers/pickman/issues/done/c0010/spend.d/host-1234abcd.tsv", true},
		{".trackers/z-nile/rafts/active/R0010/spend.d/host-1234abcd.tsv", true},
		{".trackers/pickman/issues/active/c0030/spend.d/sub/host.tsv", false},
		{".trackers/pickman/issues/active/c0030/spend.d/host.md", false},
		{".trackers/pickman/issues/active/../done/c0010/spend.d/host.tsv", false},
		{"src/spend.d/host.tsv", false},
	}
	for _, tc := range cases {
		if got := IsSpendTSVPath(tc.path); got != tc.want {
			t.Errorf("IsSpendTSVPath(%q) = %v, want %v", tc.path, got, tc.want)
		}
	}
	hdr := "when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured\n"
	r1 := "2026-12-19 10:00\ta\t1\t0\tbuild\t10\tm\t1.0\t0.5\t0.5\t\t\n"
	r2 := "2026-12-19 10:01\tb\t2\t0\tcode-review\t20\tm\t2.0\t1.0\t1.0\t\t\n"
	r3 := "2026-12-19 10:02\tc\t3\t0\tdeliver\t30\tm\t3.0\t1.5\t1.5\t\t\n"
	merged, ok := UnionSpendTSV(hdr+r1+r2, hdr+r2+r3)
	if !ok || merged != hdr+r1+r2+r3 {
		t.Fatalf("UnionSpendTSV = (%q, %v), want exact union", merged, ok)
	}
	if _, ok := UnionSpendTSV("bad\n", hdr+r1); ok {
		t.Fatal("expected UnionSpendTSV to fail closed on invalid header")
	}
}

func TestSettleDoneSpendConflicts(t *testing.T) {
	t.Parallel()
	const spendPath = ".trackers/pickman/rafts/active/R0010/spend.md"
	const tsvPath = ".trackers/pickman/issues/active/c0030/spend.d/host-ef5f3a1b.tsv"
	hdr := "when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured\n"
	rBase := "2026-12-19 10:00\tbase\t1\t0\tbuild\t10\tm\t1.0\t0.5\t0.5\t\t\n"
	rMain := "2026-12-19 10:01\tmain\t2\t0\tcode-review\t20\tm\t2.0\t1.0\t1.0\t\t\n"
	rSide := "2026-12-19 10:02\tside\t3\t0\tbuild\t30\tm\t3.0\t1.5\t1.5\t\t\n"
	ctx := context.Background()

	dir := t.TempDir()
	runGitOK(t, dir, "init", "-q", "-b", "main")
	runGitOK(t, dir, "config", "user.name", "t")
	runGitOK(t, dir, "config", "user.email", "t@example.invalid")
	writeRel(t, dir, spendPath, "base\n")
	writeRel(t, dir, tsvPath, hdr+rBase)
	runGitOK(t, dir, "add", "-A")
	runGitOK(t, dir, "commit", "-q", "-m", "base")
	runGitOK(t, dir, "checkout", "-q", "-b", "side")
	writeRel(t, dir, spendPath, "side\n")
	writeRel(t, dir, tsvPath, hdr+rBase+rSide)
	runGitOK(t, dir, "commit", "-qa", "-m", "side")
	runGitOK(t, dir, "checkout", "-q", "main")
	writeRel(t, dir, spendPath, "main\n")
	writeRel(t, dir, tsvPath, hdr+rBase+rMain)
	runGitOK(t, dir, "commit", "-qa", "-m", "main")
	_, _, code, _ := cli.GitRun(ctx, dir, os.Environ(), "merge", "--no-ff", "--no-commit", "side")
	if code == 0 {
		t.Fatal("expected merge conflict")
	}
	settled, reason := SettleDoneSpendConflicts(ctx, guardutil.Env{RepoRoot: dir, Environ: os.Environ()})
	if !settled || reason != "" {
		t.Fatalf("SettleDoneSpendConflicts = (%v, %q), want (true, \"\")", settled, reason)
	}
	gotMD, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(spendPath)))
	if string(gotMD) != "main\n" {
		t.Fatalf("spend.md = %q, want \"main\\n\"", string(gotMD))
	}
	gotTSV, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(tsvPath)))
	if string(gotTSV) != hdr+rBase+rMain+rSide {
		t.Fatalf("spend.d TSV = %q, want union %q", string(gotTSV), hdr+rBase+rMain+rSide)
	}
}
