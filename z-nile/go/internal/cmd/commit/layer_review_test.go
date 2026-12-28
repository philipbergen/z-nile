package commit

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/completion"
	"znile/internal/gittest"
	"znile/internal/store"
)

func TestCommitStampsRefuteAndBlocksRenameIn(t *testing.T) {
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
	writeRel(".trackers/z-nile/rafts/active/R0010/R0010.md", "---\nid: R0010\ntype: chore\ntitle: Stack\nslug: stack\nlayers: reviewed\nissues: [c0010]\ndesign: ready\ncreated: 2026-12-19\nstatus: active\n---\n\n# R0010\n\n## Order & dependencies\nc0010\n")
	writeRel(".trackers/z-nile/issues/active/c0010/c0010.md", "---\nid: c0010\ntype: chore\ntitle: Risky one\nslug: risky-one\nraft: R0010\ndepends_on: []\nrisk: risky\ndesign: ready\ncreated: 2026-12-19\nstatus: active\n---\n\n# c0010: Risky one\n")
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "seed")
	gittest.Run(t, repo, env, "push", "-q", "-u", "origin", "main")

	// Start layer 1 and finish it once (finish1).
	gittest.Run(t, repo, env, "checkout", "-q", "-b", "R0010/1/c0010")
	writeRel("z-nile/src.txt", "v1\n")
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "c0010: Risky one")
	finish1 := strings.TrimSpace(gittest.Run(t, repo, env, "rev-parse", "HEAD"))
	patch1, _ := guardutil.PatchID(ctx, repo, env, finish1)

	// Commit review-001.md with a high finding.
	writeRel(".trackers/z-nile/issues/active/c0010/review-001.md", "# Review 001\n\n### F1 [high] bug\n\nVerdict: changes\nInputs: "+finish1+"\n")
	var out, errBuf bytes.Buffer
	ge := guardutil.Env{RepoRoot: repo, Environ: env, Stdout: &out, Stderr: &errBuf}
	if code := Run(ctx, ge, []string{"-m", "c0010: review-001", "--phase", "code-review"}); code != 0 {
		t.Fatalf("commit review-001 exit %d: %s%s", code, out.String(), errBuf.String())
	}

	// Simulate fix + re-finish with a new patch.
	gittest.Run(t, repo, env, "reset", "-q", "--hard", "origin/main")
	writeRel("z-nile/src.txt", "v2\n")
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "c0010: Risky one")
	finish2 := strings.TrimSpace(gittest.Run(t, repo, env, "rev-parse", "HEAD"))
	patch2, _ := guardutil.PatchID(ctx, repo, env, finish2)
	if patch2 == patch1 {
		t.Fatal("expected distinct patch IDs")
	}
	rev1 := "Commit: " + finish1 + "\nPatch: " + patch1 + "\n# Review 001\n\n### F1 [high] bug\n\nVerdict: changes\nInputs: " + finish1 + "\n"
	writeRel(".trackers/z-nile/issues/active/c0010/review-001.md", rev1)
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "c0010: carry review-001")

	// (a) Commit unstamped refute-001.md -> stamped with finish2/patch2 and layer becomes complete (F1).
	writeRel(".trackers/z-nile/issues/active/c0010/refute-001.md", "- F1: fixed "+finish2[:7]+": fixed; consequences: none\n")
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, ge, []string{"-m", "c0010: refute-001", "--phase", "code-review"}); code != 0 {
		t.Fatalf("commit refute-001 exit %d: %s%s", code, out.String(), errBuf.String())
	}
	refBytes, err := os.ReadFile(filepath.Join(repo, ".trackers/z-nile/issues/active/c0010/refute-001.md"))
	if err != nil {
		t.Fatal(err)
	}
	gotC, gotP := completion.StampsOf(string(refBytes))
	if gotC != finish2 || gotP != patch2 {
		t.Fatalf("refute-001 stamps = (%q, %q), want (%q, %q)", gotC, gotP, finish2, patch2)
	}
	tracker, err := store.OpenTracker(repo)
	if err != nil {
		t.Fatal(err)
	}
	raftItem, _ := tracker.Get("R0010")
	issueItem, _ := tracker.Get("c0010")
	layers := guardutil.LayersOf(ctx, repo, env, "R0010")
	mainSHA, _ := guardutil.MainTip(ctx, repo, env)
	headSHA, _ := guardutil.SHAOf(ctx, repo, env, "HEAD")
	if why := guardutil.CompleteReason(ctx, repo, env, tracker, *raftItem, *issueItem, layers[0], mainSHA, headSHA); why != "" {
		t.Fatalf("expected layer complete after stamped refute-001, got: %s", why)
	}

	// (b) git mv draft.md -> review-002.md with wrong Inputs: must be refused (F1).
	writeRel("draft.md", "# Review 002\n\nVerdict: approve\nInputs: 000000000000\n")
	gittest.Run(t, repo, env, "add", "draft.md")
	gittest.Run(t, repo, env, "commit", "-qm", "add draft")
	gittest.Run(t, repo, env, "mv", "draft.md", ".trackers/z-nile/issues/active/c0010/review-002.md")
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, ge, []string{"-m", "c0010: review-002", "--phase", "code-review"}); code == 0 {
		t.Fatalf("expected renamed-in review-002 with bad Inputs: to be refused (stdout=%q stderr=%q)", out.String(), errBuf.String())
	}
}

func TestCommitIssueReviewModelGuard(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	tmp := t.TempDir()
	appDir := filepath.Join(tmp, "agy-app")
	convID := "00000000-0000-4000-8000-000000000829"
	baseEnv := gittest.Env(t, "ZN_LIVE=off")
	agyEnv := append(append([]string{}, baseEnv...),
		"ZN_CLI=agy",
		"ANTIGRAVITY_APP_DATA_DIR="+appDir,
		"ANTIGRAVITY_CONVERSATION_ID="+convID,
	)

	writeAbs := func(p, body string) {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeAbs(filepath.Join(appDir, "brain", convID, ".system_generated", "logs", "transcript.jsonl"), `{"type":"PLANNER_RESPONSE","status":"DONE","model":"gemini-helium-high"}`+"\n")

	modelsTOML := `[clis.agy]
offers = ["gemini-helium-", "gemini-4-neon-low", "gemini-4-neon-medium", "gemini-4-neon-high"]
xlight = { model = "gemini-helium-low" }
light  = { model = "gemini-helium-medium" }
heavy  = { model = "gemini-helium-high" }
ultra  = { model = "gemini-helium-xhigh" }

[clis.agy.review]
light = { model = "gemini-4-neon-low" }
heavy = { model = "gemini-4-neon-medium" }
ultra = { model = "gemini-4-neon-high" }

[activities.idea]
max_tokens = 500000
all = "xlight"
[activities.idea-challenge]
max_tokens = 500000
all = "light"
[activities.design]
max_tokens = 3000000
easy = "xlight"
normal = "heavy"
risky = "heavy"
[activities.design-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.raft]
max_tokens = 3000000
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.raft-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.code]
max_tokens = 12000000
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.final-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.approve]
max_tokens = 3000000
all = "heavy"
`

	newRepo := func(t *testing.T, issueRisk, raftRisk string) (mainDir, wtDir, finishSHA string) {
		t.Helper()
		sub := t.TempDir()
		origin := filepath.Join(sub, "origin.git")
		mainDir = filepath.Join(sub, "main")
		wtDir = filepath.Join(sub, "wt")
		gittest.Run(t, sub, baseEnv, "init", "-q", "--bare", "-b", "main", origin)
		gittest.Run(t, sub, baseEnv, "clone", "-q", origin, mainDir)
		writeMain := func(rel, body string) {
			writeAbs(filepath.Join(mainDir, filepath.FromSlash(rel)), body)
		}
		writeMain(".models.toml", modelsTOML)
		writeMain("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
		writeMain(".trackers/z-nile/rafts/active/R0010/R0010.md", "---\nid: R0010\ntype: feature\ntitle: Stack\nslug: stack\nlayers: reviewed\nissues: [f0010]\nrisk: "+raftRisk+"\ndesign: ready\ncreated: 2026-12-27\nstatus: active\n---\n\n# R0010\n\n## Order & dependencies\nf0010\n")
		writeMain(".trackers/z-nile/issues/active/f0010/f0010.md", "---\nid: f0010\ntype: feature\ntitle: Layer\nslug: layer\nraft: R0010\ndepends_on: []\nrisk: "+issueRisk+"\ndesign: ready\ncreated: 2026-12-27\nstatus: active\n---\n\n# f0010\n")
		writeMain("z-nile/code.txt", "v1\n")
		gittest.Run(t, mainDir, baseEnv, "add", "-A")
		gittest.Run(t, mainDir, baseEnv, "commit", "-qm", "seed")
		gittest.Run(t, mainDir, baseEnv, "push", "-q", "-u", "origin", "main")
		gittest.Run(t, mainDir, baseEnv, "worktree", "add", "-q", "-b", "R0010/1/f0010", wtDir, "main")
		writeAbs(filepath.Join(wtDir, "z-nile/code.txt"), "v2\n")
		gittest.Run(t, wtDir, baseEnv, "add", "-A")
		gittest.Run(t, wtDir, baseEnv, "commit", "-qm", "f0010: Layer")
		finishSHA = strings.TrimSpace(gittest.Run(t, wtDir, baseEnv, "rev-parse", "HEAD"))
		return mainDir, wtDir, finishSHA
	}

	t.Run("refuses multiple added review files before model guard", func(t *testing.T) {
		t.Parallel()
		_, wtDir, finishSHA := newRepo(t, "risky", "risky")
		p1 := ".trackers/z-nile/issues/active/f0010/review-001.md"
		p2 := ".trackers/z-nile/rafts/active/R0010/final-review-001.md"
		writeAbs(filepath.Join(wtDir, filepath.FromSlash(p1)), "# Review 001\n\nVerdict: approve\nInputs: "+finishSHA+"\n")
		writeAbs(filepath.Join(wtDir, filepath.FromSlash(p2)), "# Final Review 001\n\nVerdict: approve\n")
		var out, errBuf bytes.Buffer
		ge := guardutil.Env{RepoRoot: wtDir, Environ: agyEnv, Stdout: &out, Stderr: &errBuf}
		code := Run(ctx, ge, []string{"-m", "R0010: both", "--phase", "code-review", "--model", "gemini-4-neon-high"})
		if code == 0 {
			t.Fatalf("expected refusal when adding two review files, got out=%q err=%q", out.String(), errBuf.String())
		}
		got := out.String() + errBuf.String()
		if !strings.Contains(got, "cannot commit more than one added review file at once") || !strings.Contains(got, p1) || !strings.Contains(got, p2) {
			t.Fatalf("unexpected multi-review refusal: %q", got)
		}
	})

	t.Run("refuses renamed-in undispatched issue review", func(t *testing.T) {
		t.Parallel()
		_, wtDir, finishSHA := newRepo(t, "risky", "risky")
		writeAbs(filepath.Join(wtDir, "draft.md"), "# Review 002\n\nVerdict: approve\nInputs: "+finishSHA+"\n")
		gittest.Run(t, wtDir, baseEnv, "add", "draft.md")
		gittest.Run(t, wtDir, baseEnv, "commit", "-qm", "draft")
		gittest.Run(t, wtDir, baseEnv, "mv", "draft.md", ".trackers/z-nile/issues/active/f0010/review-002.md")
		var out, errBuf bytes.Buffer
		ge := guardutil.Env{RepoRoot: wtDir, Environ: agyEnv, Stdout: &out, Stderr: &errBuf}
		code := Run(ctx, ge, []string{"-m", "f0010: review-002", "--phase", "code-review", "--model", "gemini-4-neon-high"})
		if code == 0 {
			t.Fatalf("expected renamed-in undispatched review to be refused, got out=%q err=%q", out.String(), errBuf.String())
		}
		if got := out.String() + errBuf.String(); !strings.Contains(got, "zz-review f0010 --mode code") {
			t.Fatalf("expected --mode code refusal for renamed-in review, got %q", got)
		}
	})

	t.Run("uses issue targetID for issue review and raft targetID for final review", func(t *testing.T) {
		t.Parallel()
		sub := t.TempDir()
		origin := filepath.Join(sub, "origin.git")
		mainDir := filepath.Join(sub, "main")
		wtDir := filepath.Join(sub, "wt")
		gittest.Run(t, sub, baseEnv, "init", "-q", "--bare", "-b", "main", origin)
		gittest.Run(t, sub, baseEnv, "clone", "-q", origin, mainDir)
		writeMain := func(rel, body string) {
			writeAbs(filepath.Join(mainDir, filepath.FromSlash(rel)), body)
		}
		writeMain(".models.toml", modelsTOML)
		writeMain("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
		writeMain(".trackers/z-nile/rafts/active/R0010/R0010.md", "---\nid: R0010\ntype: feature\ntitle: Stack\nslug: stack\nlayers: reviewed\nissues: [f0010, f0011]\nrisk: risky\ndesign: ready\ncreated: 2026-12-27\nstatus: active\n---\n\n# R0010\n\n## Order & dependencies\nf0010\nf0011\n")
		writeMain(".trackers/z-nile/issues/active/f0010/f0010.md", "---\nid: f0010\ntype: feature\ntitle: Easy layer\nslug: easy-layer\nraft: R0010\ndepends_on: []\nrisk: easy\ndesign: ready\ncreated: 2026-12-27\nstatus: active\n---\n\n# f0010\n")
		writeMain(".trackers/z-nile/issues/active/f0011/f0011.md", "---\nid: f0011\ntype: feature\ntitle: Risky layer\nslug: risky-layer\nraft: R0010\ndepends_on: [f0010]\nrisk: risky\ndesign: ready\ncreated: 2026-12-27\nstatus: active\n---\n\n# f0011\n")
		writeMain("z-nile/code.txt", "v1\n")
		gittest.Run(t, mainDir, baseEnv, "add", "-A")
		gittest.Run(t, mainDir, baseEnv, "commit", "-qm", "seed")
		gittest.Run(t, mainDir, baseEnv, "push", "-q", "-u", "origin", "main")
		gittest.Run(t, mainDir, baseEnv, "worktree", "add", "-q", "-b", "R0010/1/f0010", wtDir, "main")
		writeAbs(filepath.Join(wtDir, "z-nile/code.txt"), "v2\n")
		gittest.Run(t, wtDir, baseEnv, "add", "-A")
		gittest.Run(t, wtDir, baseEnv, "commit", "-qm", "f0010: Easy layer")
		finishSHA := strings.TrimSpace(gittest.Run(t, wtDir, baseEnv, "rev-parse", "HEAD"))

		writeAbs(filepath.Join(wtDir, ".trackers/z-nile/issues/active/f0010/review-001.md"), "# Review 001\n\nVerdict: approve\nInputs: "+finishSHA+"\n")
		var out, errBuf bytes.Buffer
		ge := guardutil.Env{RepoRoot: wtDir, Environ: agyEnv, Stdout: &out, Stderr: &errBuf}
		code := Run(ctx, ge, []string{"-m", "f0010: review-001", "--phase", "code-review", "--model", "gemini-4-neon-low"})
		if code == 0 {
			t.Fatalf("expected undispatched issue review to be refused")
		}
		if got := out.String() + errBuf.String(); !strings.Contains(got, "final-review for f0010 runs on gemini-4-neon-low") {
			t.Fatalf("expected issue targetID and easy review model, got %q", got)
		}
		_ = os.Remove(filepath.Join(wtDir, ".trackers/z-nile/issues/active/f0010/review-001.md"))
		writeAbs(filepath.Join(wtDir, ".trackers/z-nile/rafts/active/R0010/final-review-001.md"), "# Final Review 001\n\nVerdict: approve\n")
		out.Reset()
		errBuf.Reset()
		code = Run(ctx, ge, []string{"-m", "R0010: final-review-001", "--phase", "code-review", "--model", "gemini-4-neon-high"})
		if code == 0 {
			t.Fatalf("expected undispatched final review to be refused")
		}
		if got := out.String() + errBuf.String(); !strings.Contains(got, "final-review for R0010 runs on gemini-4-neon-high") {
			t.Fatalf("expected raft targetID and risky review model, got %q", got)
		}
	})

	t.Run("accepts matching issue dispatch state and rejects mismatched model", func(t *testing.T) {
		t.Parallel()
		mainDir, wtDir, finishSHA := newRepo(t, "risky", "risky")
		rel := ".trackers/z-nile/issues/active/f0010/review-003.md"
		writeAbs(filepath.Join(wtDir, filepath.FromSlash(rel)), "# Review 003\n\nVerdict: approve\nInputs: "+finishSHA+"\n")
		writeAbs(filepath.Join(mainDir, ".cache/dispatch/f0010/state.json"), `{"id":"f0010","step":"zz-review","reviewMode":"code","outcome":"ok","model":"gemini-4-neon-high"}`+"\n")
		writeAbs(filepath.Join(mainDir, ".cache/dispatch/f0010/filed.log"), "dispatch: the review is "+rel+"\n")
		var out, errBuf bytes.Buffer
		ge := guardutil.Env{RepoRoot: wtDir, Environ: agyEnv, Stdout: &out, Stderr: &errBuf}
		if code := Run(ctx, ge, []string{"-m", "f0010: review-003", "--phase", "code-review", "--model", "gemini-4-neon-medium"}); code == 0 {
			t.Fatalf("expected mismatched --model flag to be refused")
		} else if got := out.String() + errBuf.String(); !strings.Contains(got, "the dispatcher recorded review-003 on gemini-4-neon-high") {
			t.Fatalf("unexpected model mismatch refusal: %q", got)
		}
		out.Reset()
		errBuf.Reset()
		if code := Run(ctx, ge, []string{"-m", "f0010: review-003", "--phase", "code-review", "--model", "gemini-4-neon-high"}); code != 0 {
			t.Fatalf("expected matching issue dispatch state to pass, got code=%d out=%q err=%q", code, out.String(), errBuf.String())
		}
	})
}
