package done

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/gittest"
	"znile/internal/store"
)

func TestPartialLandingRoundScopingAndGuards(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := gittest.Env(t, "ZN_LIVE=off")
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin.git")
	repo := filepath.Join(tmp, "repo")
	gittest.Run(t, tmp, env, "init", "-q", "--bare", "-b", "main", origin)
	gittest.Run(t, tmp, env, "clone", "-q", origin, repo)

	writeRel := func(rel, body string) {
		p := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeRel("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeRel(".trackers/z-nile/rafts/active/R0010/R0010.md", "---\nid: R0010\ntype: chore\ntitle: Stack\nslug: stack\nlayers: reviewed\nissues: [c0010, c0020]\ndesign: ready\ncreated: 2026-12-19\nstatus: active\n---\n\n# R0010\n\n## Order & dependencies\nc0010\nc0020\n")
	writeRel(".trackers/z-nile/rafts/active/R0010/final-review-001.md", "# Final 001\n\nVerdict: approve\n")
	writeRel(".trackers/z-nile/issues/done/c0010/c0010.md", "---\nid: c0010\ntype: chore\ntitle: One\nslug: one\nraft: R0010\ndepends_on: []\nrisk: normal\ndesign: ready\ncreated: 2026-12-19\nstatus: done\n---\n\n# c0010\n")
	writeRel(".trackers/z-nile/issues/active/c0020/c0020.md", "---\nid: c0020\ntype: chore\ntitle: Two\nslug: two\nraft: R0010\ndepends_on: []\nrisk: normal\ndesign: ready\ncreated: 2026-12-19\nstatus: active\n---\n\n# c0020\n")
	writeRel(".trackers/z-nile/rafts/active/R0020/R0020.md", "---\nid: R0020\ntype: chore\ntitle: Unmarked\nslug: unmarked\nissues: [c0030]\ndesign: ready\ncreated: 2026-12-19\nstatus: active\n---\n\n# R0020\n\n## Order & dependencies\nc0030\n")
	writeRel(".trackers/z-nile/issues/active/c0030/c0030.md", "---\nid: c0030\ntype: chore\ntitle: Three\nslug: three\nraft: R0020\ndepends_on: []\nrisk: normal\ndesign: ready\ncreated: 2026-12-19\nstatus: active\n---\n\n# c0030\n")
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "seed")
	gittest.Run(t, repo, env, "push", "-q", "-u", "origin", "main")

	tracker, err := store.OpenTracker(repo)
	if err != nil {
		t.Fatal(err)
	}
	r10, _ := tracker.Get("R0010")

	// (a) F2: landing 1's final-review-001.md cannot satisfy landing 2 (minRound == 2).
	if prob := reviewProblem(repo, tracker, *r10, 2); !strings.Contains(prob, "final-review-002.md") {
		t.Fatalf("expected missing final-review-002.md refusal, got: %q", prob)
	}
	if v := deliveryutil.ReviewVerdictSince(repo, *r10, 2); v != "" {
		t.Fatalf("expected empty verdict for minRound=2, got: %q", v)
	}

	// (b) F2: rebase round cap when landing 1 used 2 rounds on a normal raft (CodeMax=2 -> landing 2 round 1 is 003, max is 004).
	writeRel(".trackers/z-nile/rafts/active/R0010/final-review-002.md", "# Final 002\n\nVerdict: approve\n")
	step, _, serr := query.StepForSince(repo, tracker, r10, "final", 3, func(string) (query.RoundLimits, error) {
		return query.RoundLimits{Code: map[string]int{"easy": 1, "normal": 2, "risky": 3}}, nil
	})
	if serr != nil {
		t.Fatal(serr)
	}
	if step.Kind != "file" || step.Number != 3 || step.Max != 4 {
		t.Fatalf("StepForSince(minRound=3) = %+v, want Kind=file Number=3 Max=4", step)
	}

	// (c) F2: once final-review-002.md exists with minRound=2, reviewProblem returns "" and verdict is approve.
	if prob := reviewProblem(repo, tracker, *r10, 2); prob != "" {
		t.Fatalf("expected final-review-002.md to pass, got: %q", prob)
	}
	if v := deliveryutil.ReviewVerdictSince(repo, *r10, 2); v != "approve" {
		t.Fatalf("expected approve verdict for minRound=2, got: %q", v)
	}

	// (d) F10 AC11: unmarked raft refuses done --through.
	gittest.Run(t, repo, env, "add", ".trackers/z-nile/rafts/active/R0010/final-review-002.md")
	gittest.Run(t, repo, env, "commit", "-qm", "commit final-review-002")
	var out, errBuf bytes.Buffer
	ge := guardutil.Env{RepoRoot: repo, Environ: env, Stdout: &out, Stderr: &errBuf}
	if code := Run(ctx, ge, []string{"R0020", "--through", "c0030", "--direct"}); code == 0 || !strings.Contains(errBuf.String(), "layers: reviewed") {
		t.Fatalf("expected unmarked done --through refusal, got code=%d stderr=%q", code, errBuf.String())
	}

	// (e) F10 AC7: done --through refuses wrong HEAD when not on target layer.
	gittest.Run(t, repo, env, "checkout", "-q", "-b", "R0010/2/c0020")
	writeRel("z-nile/two.txt", "2\n")
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "c0020: Two")
	gittest.Run(t, repo, env, "checkout", "-q", "main")
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, ge, []string{"R0010", "--through", "c0020", "--direct"}); code == 0 {
		t.Fatalf("expected done --through on wrong HEAD to fail (stdout=%q stderr=%q)", out.String(), errBuf.String())
	}
}
