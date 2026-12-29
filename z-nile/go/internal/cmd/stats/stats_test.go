package stats

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	st "znile/internal/stats"
)

func TestCollectAttributesTicketCountsOnce(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dir, "z-nile"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "z-nile", "projects.toml"), []byte("[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644)

	// f0010 has 2 spend rows, 2 review files (3 findings), 2 guesses, and 1 send-back.
	tDir := filepath.Join(dir, ".trackers", "z-nile", "issues", "active", "f0010")
	_ = os.MkdirAll(filepath.Join(tDir, "spend.d"), 0o755)
	_ = os.WriteFile(filepath.Join(tDir, "f0010.md"), []byte("---\nid: f0010\ntype: feature\nrisk: normal\ntributary: ui\ncreated: 2026-12-01\n---\n"), 0o644)
	_ = os.WriteFile(filepath.Join(tDir, "review-001.md"), []byte("### F1 first\n### F2 second\n"), 0o644)
	_ = os.WriteFile(filepath.Join(tDir, "review-002.md"), []byte("### F1 third\n"), 0o644)
	_ = os.WriteFile(filepath.Join(tDir, "guesses.md"), []byte("- G1 (build, 2026-12-01): a\n- G2 (build, 2026-12-01): b\n"), 0o644)
	_ = os.WriteFile(filepath.Join(tDir, "rework.md"), []byte("- W1 (2026-12-01): fix (guess: G1)\n"), 0o644)
	tsv := "when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured\n" +
		"2026-12-01 10:00\tbuild 1\t10\t2\tbuild\t1000\tclaude\t60\t10\t30\t0\t\n" +
		"2026-12-01 11:00\tbuild 2\t5\t1\tbuild\t500\tclaude\t30\t5\t15\t0\t\n"
	_ = os.WriteFile(filepath.Join(tDir, "spend.d", "w1.tsv"), []byte(tsv), 0o644)

	// f0011 has zero spend rows but 1 review file (1 finding) — must get a metadata step.
	tDir2 := filepath.Join(dir, ".trackers", "z-nile", "issues", "active", "f0011")
	_ = os.MkdirAll(tDir2, 0o755)
	_ = os.WriteFile(filepath.Join(tDir2, "f0011.md"), []byte("---\nid: f0011\ntype: feature\nrisk: easy\ntributary: core\ncreated: 2026-12-02\n---\n"), 0o644)
	_ = os.WriteFile(filepath.Join(tDir2, "review-001.md"), []byte("### F1 only\n"), 0o644)

	facts, err := Collect(context.Background(), dir, []string{"ZN_LIVE=off", "ZN_LIVE_DIR=" + t.TempDir()})
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	want := map[string]float64{
		"review_rounds": 3,
		"findings":      4,
		"guesses":       2,
		"send_backs":    1,
	}
	for m, w := range want {
		res, qerr := st.QueryFacts(facts, st.Query{Measure: m, Slice: "stage", Range: "all"})
		if qerr != nil {
			t.Fatalf("QueryFacts %s: %v", m, qerr)
		}
		if res.Total == nil || *res.Total != w {
			t.Fatalf("%s total = %v, want %v", m, res.Total, w)
		}
	}
}

func TestStatsCLIRefusesUnknownFlagsAndRafts(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dir, "z-nile"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "z-nile", "projects.toml"), []byte("[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644)

	var out, errBuf bytes.Buffer
	code := Run(context.Background(), guardutil.Env{
		RepoRoot: dir,
		Stdout:   &out,
		Stderr:   &errBuf,
		Environ:  []string{"ZN_LIVE=off", "ZN_LIVE_DIR=" + t.TempDir()},
	}, []string{"--bogus"})
	if code != 2 {
		t.Fatalf("unknown flag exit = %d, want 2", code)
	}

	out.Reset()
	errBuf.Reset()
	code = Run(context.Background(), guardutil.Env{
		RepoRoot: dir,
		Stdout:   &out,
		Stderr:   &errBuf,
		Environ:  []string{"ZN_LIVE=off", "ZN_LIVE_DIR=" + t.TempDir()},
	}, []string{"--slice", "raft"})
	if code != 1 || !strings.Contains(errBuf.String(), "2026-11-21") {
		t.Fatalf("raft slice exit=%d stderr=%q, want exit 1 mentioning 2026-11-21", code, errBuf.String())
	}
}
