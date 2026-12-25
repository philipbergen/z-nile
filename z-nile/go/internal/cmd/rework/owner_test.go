package rework

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/stateutil"
)

func TestOwnerApplyChecksLiveHashBeforeStopAndRefreshes(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	bare := filepath.Join(base, "origin.git")
	mainDir := filepath.Join(base, "main")
	homeDir := filepath.Join(base, "home")
	if err := os.MkdirAll(homeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	env := []string{
		"PATH=" + testCleanPath(),
		"HOME=" + homeDir,
		"XDG_CONFIG_HOME=" + filepath.Join(base, "xdg"),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_AUTHOR_NAME=Test User",
		"GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=Test User",
		"GIT_COMMITTER_EMAIL=test@example.invalid",
		"ZN_LIVE=off",
	}

	runGit(t, base, env, "init", "--bare", "-b", "main", bare)
	runGit(t, base, env, "clone", bare, mainDir)
	runGit(t, mainDir, env, "checkout", "-b", "main")
	writeFile(t, filepath.Join(mainDir, ".gitignore"), ".cache/\n.worktree/\n")
	writeFile(t, filepath.Join(mainDir, "z-nile/projects.toml"), "[[project]]\nname = \"demo\"\nroot = \".trackers/demo\"\n")
	writeFile(t, filepath.Join(mainDir, "z-nile/lib/fence.sh"), "pickman_guarded() { echo unguarded; }\n")

	// Active raft R0001 + active issue c0020 (with a layer-only build guess on R0001/1/c0020)
	writeFile(t, filepath.Join(mainDir, ".trackers/demo/rafts/active/R0001/R0001.md"),
		"---\nid: R0001\ntype: chore\ntitle: R1\nslug: r1\nissues: [c0020]\ndesign: ready\nstatus: active-amber-otter-lynx\n---\n\n# R0001\n")
	activeDoc := "---\nid: c0020\ntype: chore\ntitle: Active\nslug: active-one\nraft: R0001\ndepends_on: []\ndesign: ready\nstatus: active-amber-otter-lynx\n---\n\n# c0020\n\n## Problem\nActive.\n"
	writeFile(t, filepath.Join(mainDir, ".trackers/demo/issues/active/c0020/c0020.md"), activeDoc)
	writeFile(t, filepath.Join(mainDir, ".trackers/demo/issues/active/c0020/check.sh"), "#!/usr/bin/env bash\ncheck \"AC1\" true\n")

	// Backlog issue c0021 with prep worktree holding ready design + prep-only guess G1
	writeFile(t, filepath.Join(mainDir, ".trackers/demo/issues/c0021/c0021.md"),
		"---\nid: c0021\ntype: chore\ntitle: Prep\nslug: prep-one\nraft:\ndepends_on: []\ndesign: draft\nstatus: preparing-amber-otter-lynx\n---\n\n# c0021\n\n## Problem\nDraft.\n")
	writeFile(t, filepath.Join(mainDir, ".trackers/demo/issues/c0021/check.sh"), "#!/usr/bin/env bash\ncheck \"AC1\" true\n")

	runGit(t, mainDir, env, "add", ".")
	runGit(t, mainDir, env, "commit", "-m", "init")
	runGit(t, mainDir, env, "push", "-u", "origin", "main")

	// Create layer branch R0001/1/c0020 with build-stage guess G1 (absent from origin/main)
	raftWt := filepath.Join(mainDir, ".worktree", "R0001")
	runGit(t, mainDir, env, "worktree", "add", "-b", "R0001/1/c0020", raftWt, "origin/main")
	layerGuesses := "# guesses\n- G1 (build, 2026-12-24): retry limit? Chose: 3. Why: safe default.\n"
	writeFile(t, filepath.Join(raftWt, ".trackers/demo/issues/active/c0020/guesses.md"), layerGuesses)
	runGit(t, raftWt, env, "add", "-A")
	runGit(t, raftWt, env, "commit", "-m", "c0020: build guess")
	runGit(t, raftWt, env, "push", "-u", "origin", "R0001/1/c0020")

	activeFiles := map[string]string{
		".trackers/demo/issues/active/c0020/c0020.md":   activeDoc,
		".trackers/demo/issues/active/c0020/check.sh":   "#!/usr/bin/env bash\ncheck \"AC1\" true\n",
		".trackers/demo/issues/active/c0020/guesses.md": layerGuesses,
	}
	activeParts, err := stateutil.TreeParts(context.Background(), raftWt, env, "c0020", ".trackers/demo/issues/active/c0020",
		[]string{
			".trackers/demo/issues/active/c0020/c0020.md",
			".trackers/demo/issues/active/c0020/check.sh",
			".trackers/demo/issues/active/c0020/guesses.md",
		},
		func(p string) (string, bool, error) { v, ok := activeFiles[p]; return v, ok, nil })
	if err != nil {
		t.Fatal(err)
	}
	activeLayerHash := query.HashContract(activeParts)

	// Create .worktree/prep-prep-one with design: ready and prep-only guess G1
	prepWt := filepath.Join(mainDir, ".worktree", "prep-prep-one")
	runGit(t, mainDir, env, "worktree", "add", "-b", "prep-prep-one", prepWt, "origin/main")
	prepDoc := "---\nid: c0021\ntype: chore\ntitle: Prep\nslug: prep-one\nraft:\ndepends_on: []\ndesign: ready\nstatus: prepared-amber-otter-lynx\n---\n\n# c0021\n\n## Problem\nReady in prep.\n"
	prepGuesses := "# guesses\n- G1 (design, 2026-12-24): layout? Chose: stacked. Why: clearer.\n"
	writeFile(t, filepath.Join(prepWt, ".trackers/demo/issues/c0021/c0021.md"), prepDoc)
	writeFile(t, filepath.Join(prepWt, ".trackers/demo/issues/c0021/guesses.md"), prepGuesses)
	runGit(t, prepWt, env, "add", "-A")
	runGit(t, prepWt, env, "commit", "-m", "prep ready")

	// Compute prep contract hash
	prepFiles := map[string]string{
		".trackers/demo/issues/c0021/c0021.md":   prepDoc,
		".trackers/demo/issues/c0021/check.sh":   "#!/usr/bin/env bash\ncheck \"AC1\" true\n",
		".trackers/demo/issues/c0021/guesses.md": prepGuesses,
	}
	parts, err := stateutil.TreeParts(context.Background(), prepWt, env, "c0021", ".trackers/demo/issues/c0021",
		[]string{
			".trackers/demo/issues/c0021/c0021.md",
			".trackers/demo/issues/c0021/check.sh",
			".trackers/demo/issues/c0021/guesses.md",
		},
		func(p string) (string, bool, error) { v, ok := prepFiles[p]; return v, ok, nil })
	if err != nil {
		t.Fatal(err)
	}
	prepHash := query.HashContract(parts)

	runOwner := func(opts Options, stdin string, args ...string) (int, string, string) {
		var out, errBuf bytes.Buffer
		code := RunWithOptions(context.Background(), guardutil.Env{
			RepoRoot:   mainDir,
			Environ:    env,
			Stdin:      strings.NewReader(stdin),
			Stdout:     &out,
			Stderr:     &errBuf,
			SkipBeat:   true,
			StdinIsTTY: func() bool { return false },
		}, args, opts)
		return code, out.String(), errBuf.String()
	}

	// 1. Invalid --guess under --owner-apply returns exit 2 (HTTP 400).
	code, _, errStr := runOwner(Options{}, "bad guess", "c0020", "--stage", "design", "--guess", "bogus", "--note-stdin", "--hash", strings.Repeat("a", 64), "--owner-apply")
	if code != 2 || !strings.Contains(errStr, "--guess") {
		t.Fatalf("invalid --guess = (%d, %q), want exit 2", code, errStr)
	}

	// 2. Stale hash on active raft R0001 returns exit 3 and MUST NOT stop R0001 on origin/main.
	code, _, errStr = runOwner(Options{}, "stale rework", "c0020", "--stage", "design", "--note-stdin", "--hash", strings.Repeat("b", 64), "--owner-apply")
	if code != 3 || !strings.Contains(errStr, "hash mismatch") {
		t.Fatalf("stale active rework = (%d, %q), want exit 3 hash mismatch", code, errStr)
	}
	stillActive := runGit(t, mainDir, env, "ls-tree", "-r", "--name-only", "origin/main", "--", ".trackers/demo/rafts/active/R0001/")
	if !strings.Contains(stillActive, "R0001.md") {
		t.Fatalf("stale-hash rework must not stop active raft R0001; origin/main tree=%q", stillActive)
	}

	// 3. Eligibility error (code rework on backlog issue) returns exit 3 (HTTP 409).
	code, _, errStr = runOwner(Options{}, "code on backlog", "c0021", "--stage", "code", "--note-stdin", "--hash", prepHash, "--owner-apply")
	if code != 3 {
		t.Fatalf("code rework on backlog = (%d, %q), want exit 3", code, errStr)
	}

	// 3b. Unknown --guess G99 on prep-<slug> returns exit 3 (HTTP 409).
	code, _, errStr = runOwner(Options{}, "missing guess", "c0021", "--stage", "design", "--guess", "G99", "--note-stdin", "--hash", prepHash, "--owner-apply")
	if code != 3 || !strings.Contains(errStr, "G99") {
		t.Fatalf("unknown prep --guess G99 = (%d, %q), want exit 3 naming G99", code, errStr)
	}

	// 4. Matching prep-<slug> hash AND prep-only --guess G1 succeeds on --owner-apply and calls RefreshApprovals.
	refreshed := false
	code, outStr, errStr := runOwner(Options{
		RefreshApprovals: func(context.Context, guardutil.Env, string) (bool, error) {
			refreshed = true
			return true, nil
		},
	}, "Use prep feedback", "c0021", "--stage", "design", "--guess", "G1", "--note-stdin", "--hash", prepHash, "--owner-apply")
	if code != 0 || !strings.Contains(outStr, "reworked c0021 at design stage (W1)") || !strings.Contains(outStr, "Note: G1 was recorded in prep-prep-one") {
		t.Fatalf("prep-<slug> owner rework with G1 = (%d, %q, %q), want exit 0 with carry-forward note", code, outStr, errStr)
	}
	if !refreshed {
		t.Fatalf("expected RefreshApprovals callback to run on --owner-apply")
	}

	// 5. Active-layer rework matching layer-only build guess G1 and layer contract hash stops R0001 and refreshes approvals.
	refreshed = false
	code, outStr, errStr = runOwner(Options{
		RefreshApprovals: func(context.Context, guardutil.Env, string) (bool, error) {
			refreshed = true
			return true, nil
		},
	}, "Change retry limit", "c0020", "--stage", "design", "--guess", "G1", "--note-stdin", "--hash", activeLayerHash, "--owner-apply")
	if code != 0 || !strings.Contains(outStr, "reworked c0020 at design stage (W1)") || !strings.Contains(outStr, "Note: G1 was recorded on layer branch R0001/1/c0020") {
		t.Fatalf("active-layer owner rework with G1 = (%d, %q, %q), want exit 0 with carry-forward note", code, outStr, errStr)
	}
	if !refreshed {
		t.Fatalf("expected RefreshApprovals callback to run on active-layer --owner-apply")
	}
	afterStop := runGit(t, mainDir, env, "ls-tree", "-r", "--name-only", "origin/main", "--", ".trackers/demo/rafts/active/R0001/")
	if strings.Contains(afterStop, "R0001.md") {
		t.Fatalf("expected valid active-layer rework to stop R0001; origin/main tree=%q", afterStop)
	}
}
