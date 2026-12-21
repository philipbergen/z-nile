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
