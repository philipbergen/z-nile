package ready

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/guardutil"
	"znile/internal/gitx"
	"znile/internal/publish"
	"znile/internal/store"
)

func TestReadyUsageAndFlags(t *testing.T) {
	t.Parallel()
	var out, errBuf bytes.Buffer
	env := guardutil.Env{RepoRoot: t.TempDir(), Stdout: &out, Stderr: &errBuf}

	if code := Run(context.Background(), env, nil); code == 0 {
		t.Fatal("expected usage failure with no args")
	}
	errBuf.Reset()
	if code := Run(context.Background(), env, []string{"R0001", "--bogus", "x"}); code == 0 {
		t.Fatal("expected refusal for unknown option")
	}
	errBuf.Reset()
	envDispatch := guardutil.Env{RepoRoot: t.TempDir(), Environ: []string{"ZN_DISPATCH=1"}, Stdout: &out, Stderr: &errBuf}
	if code := Run(context.Background(), envDispatch, []string{"R0001", "--on", "R0002"}); code == 0 {
		t.Fatal("expected refusal for --on under ZN_DISPATCH")
	}
	if got := errBuf.String(); got != "--on is not for zn dispatch\n" {
		t.Fatalf("unexpected stderr: %q", got)
	}
	errBuf.Reset()
	if code := Run(context.Background(), env, []string{"R0001", "--optimistic"}); code == 0 || !strings.Contains(errBuf.String(), "--optimistic requires --on") {
		t.Fatalf("expected --optimistic without --on refused, got code=%d stderr=%q", code, errBuf.String())
	}
}

// F3 (final-review-001, M3): the single claim's push guard checks the moved issue document with the light-claim rules.
func TestSingleClaimGuardChecksTheMovedIssue(t *testing.T) {
	t.Parallel()
	g := singleClaimGuard()
	if g.ValidateMovedDoc == nil {
		t.Fatal("the single claim publishes with no moved-document check")
	}
	old := "---\nid: c0001\nraft: R0002\nstatus: prepared\n---\n# c0001\n"
	moved := publish.Change{
		From:    ".trackers/pickman/issues/c0001/c0001.md",
		Path:    ".trackers/pickman/issues/active/c0001/c0001.md",
		Content: "---\nid: c0001\nraft: R0003\nstatus: active\n---\n# c0001\n",
	}
	handled, err := g.ValidateMovedDoc(moved, old, []publish.Change{moved}, nil, nil)
	if !handled || err == nil || !strings.Contains(err.Error(), "already names R0002") {
		t.Fatalf("handled=%v err=%v", handled, err)
	}
}

// F3 (final-review-001): a raft a person readies carries "Lands: approved", the line done's approval wait reads
// (done/guards_test.go TestDoneWaitsForApprovalWhenTheClaimSaysLandsApproved); a dispatched ready does not.
func TestClaimTrailersCarryTheApprovalRule(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		dispatched, omit bool
		on, want         string
	}{
		{false, false, "", "\n\nLands: approved"},
		{false, false, "R0002", "\n\nLands: approved\nOn: R0002"},
		{false, true, "", ""},
		{false, true, "R0002", "\n\nOn: R0002"},
		{true, false, "", ""},
	} {
		if got := claimTrailers(c.dispatched, c.on, c.omit); got != c.want {
			t.Errorf("claimTrailers(%v, %q, %v) = %q, want %q", c.dispatched, c.on, c.omit, got, c.want)
		}
	}
}

func TestLintReadySnapshot(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	if err := os.MkdirAll(filepath.Join(base, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "z-nile", "projects.toml"), []byte("[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		".trackers/z-nile/issues/c0010/c0010.md": "",
		".trackers/z-nile/issues/c0010/check.sh": "test -f tests/missing-ready.spec.luau\n",
	}
	read := func(p string) (string, bool, error) {
		v, ok := files[p]
		return v, ok, nil
	}
	err := lintReadySnapshot(base, []string{"z-nile/tests/ok.spec.luau"}, read, deliveryutil.CheckLintTarget{
		Dir:   ".trackers/z-nile/issues/c0010",
		ID:    "c0010",
		Kind:  store.KindIssue,
		State: store.StateBacklog,
	}, nil)
	if err == nil || !strings.Contains(err.Error(), "tests/missing-ready.spec.luau") {
		t.Fatalf("expected refusal naming missing path, got %v", err)
	}
	files[".trackers/z-nile/issues/c0010/check.sh"] = "test -f tests/ok.spec.luau\n"
	if err := lintReadySnapshot(base, []string{"z-nile/tests/ok.spec.luau"}, read, deliveryutil.CheckLintTarget{
		Dir:   ".trackers/z-nile/issues/c0010",
		ID:    "c0010",
		Kind:  store.KindIssue,
		State: store.StateBacklog,
	}, nil); err != nil {
		t.Fatalf("expected valid check.sh to pass, got %v", err)
	}
}

func readyTestCleanPath() string {
	parts := filepath.SplitList(os.Getenv("PATH"))
	kept := make([]string, 0, len(parts))
	for _, p := range parts {
		if strings.HasSuffix(filepath.ToSlash(p), "z-nile/bin") {
			continue
		}
		kept = append(kept, p)
	}
	if len(kept) == 0 {
		return gitx.PreferRealGitPath("/usr/bin:/bin")
	}
	return gitx.PreferRealGitPath(strings.Join(kept, string(os.PathListSeparator)))
}

func readyTestRealGit(t *testing.T) string {
	t.Helper()
	if rg := os.Getenv("ZN_REAL_GIT"); rg != "" {
		return gitx.PreferRealGit(rg)
	}
	for _, seg := range filepath.SplitList(readyTestCleanPath()) {
		cand := filepath.Join(seg, "git")
		if st, err := os.Stat(cand); err == nil && st.Mode().IsRegular() && st.Mode()&0o111 != 0 {
			return gitx.PreferRealGit(cand)
		}
	}
	t.Fatal("git not found")
	return ""
}

func setupReadyLintGitFixture(t *testing.T) (repo string, env []string) {
	t.Helper()
	repo = t.TempDir()
	env = []string{
		"PATH=" + readyTestCleanPath(),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_AUTHOR_NAME=ready-test",
		"GIT_AUTHOR_EMAIL=ready-test@example.invalid",
		"GIT_COMMITTER_NAME=ready-test",
		"GIT_COMMITTER_EMAIL=ready-test@example.invalid",
		"ZN_LIVE=off",
	}
	git := readyTestRealGit(t)
	run := func(args ...string) {
		cmd := exec.Command(git, args...)
		cmd.Dir = repo
		cmd.Env = env
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, string(out))
		}
	}
	write := func(rel, body string) {
		full := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run("init", "-q", "-b", "main")
	write("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	write("z-nile/tests/ok.spec.luau", "-- ok\n")
	run("add", "-A")
	run("commit", "-q", "-m", "seed")
	return repo, env
}

func TestSingleAndRaftSnapshotRefusalRelistSnapBase(t *testing.T) {
	t.Parallel()
	repo, env := setupReadyLintGitFixture(t)
	e := guardutil.Env{RepoRoot: repo, Environ: env}

	// snap.Paths intentionally holds ONLY tracker paths (matching publish.Run), so passing
	// requires relisting snap.Base ("HEAD").
	files := map[string]string{
		".trackers/z-nile/issues/c0010/c0010.md": "",
		".trackers/z-nile/issues/c0010/check.sh": "test -f tests/missing-cas.spec.luau\n",
		".trackers/z-nile/issues/c0011/c0011.md": "",
		".trackers/z-nile/issues/c0011/check.sh": "test -f tests/missing-done.spec.luau\n",
		".trackers/z-nile/rafts/R0010/R0010.md":  "",
		".trackers/z-nile/rafts/R0010/check.sh":  "true\n",
	}
	snap := publish.Snapshot{
		Base: "HEAD",
		Paths: []string{
			".trackers/z-nile/issues/c0010/c0010.md",
			".trackers/z-nile/issues/done/c0011/c0011.md",
			".trackers/z-nile/rafts/R0010/R0010.md",
		},
		Read: func(p string) (string, bool, error) {
			v, ok := files[p]
			return v, ok, nil
		},
	}
	issue := store.Item{ID: "c0010", Kind: store.KindIssue, State: store.StateBacklog, Dir: ".trackers/z-nile/issues/c0010"}
	if err := singleSnapshotRefusal(context.Background(), e, snap, issue, ".trackers/z-nile/issues/c0010/c0010.md", ""); err == nil || !strings.Contains(err.Error(), "tests/missing-cas.spec.luau") {
		t.Fatalf("expected singleSnapshotRefusal to refuse missing path, got %v", err)
	}
	files[".trackers/z-nile/issues/c0010/check.sh"] = "test -f tests/ok.spec.luau\n"
	if err := singleSnapshotRefusal(context.Background(), e, snap, issue, ".trackers/z-nile/issues/c0010/c0010.md", ""); err != nil {
		t.Fatalf("expected singleSnapshotRefusal to pass by relisting snap.Base, got %v", err)
	}

	raft := store.Item{ID: "R0010", Kind: store.KindRaft, State: store.StateBacklog, Dir: ".trackers/z-nile/rafts/R0010"}
	doneMember := store.Item{ID: "c0011", Kind: store.KindIssue, State: store.StateDone, Dir: ".trackers/z-nile/issues/done/c0011"}
	files[".trackers/z-nile/issues/c0010/check.sh"] = "test -f tests/missing-raft-member.spec.luau\n"
	if err := raftSnapshotRefusal(context.Background(), e, snap, raft, []store.Item{issue, doneMember}, ".trackers/z-nile/rafts/R0010/R0010.md", ""); err == nil || !strings.Contains(err.Error(), "tests/missing-raft-member.spec.luau") || strings.Contains(err.Error(), "missing-done") {
		t.Fatalf("expected raftSnapshotRefusal to refuse non-done member and skip done member, got %v", err)
	}
	files[".trackers/z-nile/issues/c0010/check.sh"] = "test -f tests/ok.spec.luau\n"
	if err := raftSnapshotRefusal(context.Background(), e, snap, raft, []store.Item{issue, doneMember}, ".trackers/z-nile/rafts/R0010/R0010.md", ""); err != nil {
		t.Fatalf("expected raftSnapshotRefusal to pass with done member skipped, got %v", err)
	}
}

func TestListTreeAndMergeBasePaths(t *testing.T) {
	t.Parallel()
	repo, env := setupReadyLintGitFixture(t)
	e := guardutil.Env{RepoRoot: repo, Environ: env}
	git := readyTestRealGit(t)
	run := func(args ...string) string {
		cmd := exec.Command(git, args...)
		cmd.Dir = repo
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, string(out))
		}
		return strings.TrimSpace(string(out))
	}
	mainSHA := run("rev-parse", "HEAD")

	// Empty baseTip returns paths unchanged.
	in := []string{"z-nile/tests/a.spec.luau", "z-nile/tests/b.spec.luau"}
	got, err := mergeBasePaths(context.Background(), e, in, "")
	if err != nil {
		t.Fatalf("mergeBasePaths empty baseTip: %v", err)
	}
	if strings.Join(got, ",") != strings.Join(in, ",") {
		t.Fatalf("got %v, want %v", got, in)
	}

	// Base commit adds a new path and overlaps z-nile/tests/ok.spec.luau.
	run("checkout", "-q", "-b", "base-branch")
	baseFile := filepath.Join(repo, "z-nile", "tests", "base-only.spec.luau")
	if err := os.WriteFile(baseFile, []byte("-- base\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "-A")
	run("commit", "-q", "-m", "add base-only")
	baseSHA := run("rev-parse", "HEAD")
	run("checkout", "-q", "main")

	listed, err := listTreePaths(context.Background(), e, baseSHA)
	if err != nil {
		t.Fatalf("listTreePaths(baseSHA): %v", err)
	}
	foundBaseOnly := false
	for _, p := range listed {
		if p == "z-nile/tests/base-only.spec.luau" {
			foundBaseOnly = true
		}
	}
	if !foundBaseOnly {
		t.Fatalf("expected base-only path in %v", listed)
	}

	mainPaths, err := listTreePaths(context.Background(), e, mainSHA)
	if err != nil {
		t.Fatalf("listTreePaths(mainSHA): %v", err)
	}
	merged, err := mergeBasePaths(context.Background(), e, mainPaths, baseSHA)
	if err != nil {
		t.Fatalf("mergeBasePaths(mainPaths, baseSHA): %v", err)
	}
	counts := make(map[string]int, len(merged))
	for _, p := range merged {
		counts[p]++
	}
	if counts["z-nile/tests/ok.spec.luau"] != 1 || counts["z-nile/tests/base-only.spec.luau"] != 1 {
		t.Fatalf("expected deduplicated union, got counts ok=%d base-only=%d merged=%v",
			counts["z-nile/tests/ok.spec.luau"], counts["z-nile/tests/base-only.spec.luau"], merged)
	}
	// Original mainPaths order comes first.
	for i, p := range mainPaths {
		if merged[i] != p {
			t.Fatalf("merged[%d]=%q, want main path %q first", i, merged[i], p)
		}
	}

	// Nonexistent ref fails closed.
	if _, err := listTreePaths(context.Background(), e, "refs/heads/does-not-exist"); err == nil || !strings.Contains(err.Error(), "cannot list refs/heads/does-not-exist for check.sh lint") {
		t.Fatalf("expected listTreePaths error on missing ref, got %v", err)
	}
	if _, err := mergeBasePaths(context.Background(), e, mainPaths, "refs/heads/does-not-exist"); err == nil || !strings.Contains(err.Error(), "cannot list refs/heads/does-not-exist for check.sh lint") {
		t.Fatalf("expected mergeBasePaths error on missing ref, got %v", err)
	}
}

func TestReadySnapshotRefusalUnionsOnBasePaths(t *testing.T) {
	t.Parallel()
	repo, env := setupReadyLintGitFixture(t)
	e := guardutil.Env{RepoRoot: repo, Environ: env}
	git := readyTestRealGit(t)
	run := func(args ...string) string {
		cmd := exec.Command(git, args...)
		cmd.Dir = repo
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, string(out))
		}
		return strings.TrimSpace(string(out))
	}
	mainSHA := run("rev-parse", "HEAD")

	// Base commit adds z-nile/tests/base-only.spec.luau and a modified check.sh that passes on base.
	run("checkout", "-q", "-b", "base-branch")
	baseFile := filepath.Join(repo, "z-nile", "tests", "base-only.spec.luau")
	if err := os.WriteFile(baseFile, []byte("-- base\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	baseCheck := filepath.Join(repo, ".trackers", "z-nile", "issues", "c0010", "check.sh")
	if err := os.MkdirAll(filepath.Dir(baseCheck), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(baseCheck, []byte("test -f tests/ok.spec.luau\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "-A")
	run("commit", "-q", "-m", "base adds file and check.sh")
	baseSHA := run("rev-parse", "HEAD")
	run("checkout", "-q", "main")

	files := map[string]string{
		".trackers/z-nile/issues/c0010/c0010.md": "",
		".trackers/z-nile/issues/c0010/check.sh": "test -f tests/base-only.spec.luau\ntest -f tests/ok.spec.luau\n",
		".trackers/z-nile/rafts/R0010/R0010.md":  "",
		".trackers/z-nile/rafts/R0010/check.sh":  "true\n",
	}
	snap := publish.Snapshot{
		Base: mainSHA,
		Paths: []string{
			".trackers/z-nile/issues/c0010/c0010.md",
			".trackers/z-nile/rafts/R0010/R0010.md",
		},
		Read: func(p string) (string, bool, error) {
			v, ok := files[p]
			return v, ok, nil
		},
	}
	issue := store.Item{ID: "c0010", Kind: store.KindIssue, State: store.StateBacklog, Dir: ".trackers/z-nile/issues/c0010"}
	raft := store.Item{ID: "R0010", Kind: store.KindRaft, State: store.StateBacklog, Dir: ".trackers/z-nile/rafts/R0010"}

	// Accepts union of main-only and base-only paths.
	if err := singleSnapshotRefusal(context.Background(), e, snap, issue, ".trackers/z-nile/issues/c0010/c0010.md", baseSHA); err != nil {
		t.Fatalf("singleSnapshotRefusal with baseSHA should accept union, got %v", err)
	}
	if err := raftSnapshotRefusal(context.Background(), e, snap, raft, []store.Item{issue}, ".trackers/z-nile/rafts/R0010/R0010.md", baseSHA); err != nil {
		t.Fatalf("raftSnapshotRefusal with baseSHA should accept union, got %v", err)
	}

	// Plain ready (empty onBaseTip) still refuses base-only path.
	if err := singleSnapshotRefusal(context.Background(), e, snap, issue, ".trackers/z-nile/issues/c0010/c0010.md", ""); err == nil || !strings.Contains(err.Error(), "tests/base-only.spec.luau") {
		t.Fatalf("singleSnapshotRefusal with empty baseSHA should refuse base-only path, got %v", err)
	}
	if err := raftSnapshotRefusal(context.Background(), e, snap, raft, []store.Item{issue}, ".trackers/z-nile/rafts/R0010/R0010.md", ""); err == nil || !strings.Contains(err.Error(), "tests/base-only.spec.luau") {
		t.Fatalf("raftSnapshotRefusal with empty baseSHA should refuse base-only path, got %v", err)
	}

	// Refuses paths missing from both trees and ignores check.sh modified on baseSHA.
	files[".trackers/z-nile/issues/c0010/check.sh"] = "test -f tests/missing-both.spec.luau\n"
	if err := singleSnapshotRefusal(context.Background(), e, snap, issue, ".trackers/z-nile/issues/c0010/c0010.md", baseSHA); err == nil || !strings.Contains(err.Error(), "tests/missing-both.spec.luau") {
		t.Fatalf("singleSnapshotRefusal should read check.sh from snap.Read and refuse missing-both, got %v", err)
	}
	if err := raftSnapshotRefusal(context.Background(), e, snap, raft, []store.Item{issue}, ".trackers/z-nile/rafts/R0010/R0010.md", baseSHA); err == nil || !strings.Contains(err.Error(), "tests/missing-both.spec.luau") {
		t.Fatalf("raftSnapshotRefusal should read check.sh from snap.Read and refuse missing-both, got %v", err)
	}

	// Invalid onBaseTip ref fails closed.
	files[".trackers/z-nile/issues/c0010/check.sh"] = "test -f tests/ok.spec.luau\n"
	if err := singleSnapshotRefusal(context.Background(), e, snap, issue, ".trackers/z-nile/issues/c0010/c0010.md", "refs/heads/invalid-base"); err == nil || !strings.Contains(err.Error(), "cannot list refs/heads/invalid-base for check.sh lint") {
		t.Fatalf("singleSnapshotRefusal should fail closed on invalid baseSHA, got %v", err)
	}
	if err := raftSnapshotRefusal(context.Background(), e, snap, raft, []store.Item{issue}, ".trackers/z-nile/rafts/R0010/R0010.md", "refs/heads/invalid-base"); err == nil || !strings.Contains(err.Error(), "cannot list refs/heads/invalid-base for check.sh lint") {
		t.Fatalf("raftSnapshotRefusal should fail closed on invalid baseSHA, got %v", err)
	}
}

func TestReadyReissueSkipsCheckPathsLint(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	bare := filepath.Join(base, "origin.git")
	mainDir := filepath.Join(base, "main")
	env := []string{
		"PATH=" + readyTestCleanPath(),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_AUTHOR_NAME=ready-test",
		"GIT_AUTHOR_EMAIL=ready-test@example.invalid",
		"GIT_COMMITTER_NAME=ready-test",
		"GIT_COMMITTER_EMAIL=ready-test@example.invalid",
		"ZN_LIVE=off",
	}
	git := readyTestRealGit(t)
	run := func(dir string, args ...string) {
		cmd := exec.Command(git, args...)
		cmd.Dir = dir
		cmd.Env = env
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v in %s: %v\n%s", args, dir, err, string(out))
		}
	}
	write := func(rel, body string) {
		full := filepath.Join(mainDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run(base, "init", "-q", "--bare", "-b", "main", bare)
	run(base, "init", "-q", "-b", "main", mainDir)
	run(mainDir, "remote", "add", "origin", bare)
	write("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	write("z-nile/lib/fence.sh", "pickman_guarded() { echo unguarded; }\n")
	write("z-nile/templates/prompt.md", "# Prompt {{RAFT_ID}}\n\n{{RAFT_TITLE}}\n{{ISSUES}}\n")
	write(".trackers/z-nile/rafts/active/R0010/R0010.md", "---\nid: R0010\ntype: chore\ntitle: Active Raft\nslug: active-raft\nsingle: false\nissues: [c0010]\ndesign: ready\ncreated: 2026-12-20\nstatus: active-amber-otter-lynx\n---\n\n# R0010: Active Raft\n\n## Theme\nDemo.\n\n## Order & dependencies\nc0010\n")
	write(".trackers/z-nile/rafts/active/R0010/check.sh", "test -f tests/missing-reissue-raft.spec.luau\n")
	write(".trackers/z-nile/issues/active/c0010/c0010.md", "---\nid: c0010\ntype: chore\ntitle: Member\nslug: member\nraft: R0010\ndepends_on: []\nrisk: normal\ndesign: ready\ncreated: 2026-12-20\nstatus: active-amber-otter-lynx\n---\n\n# c0010: Member\n")
	write(".trackers/z-nile/issues/active/c0010/check.sh", "test -f tests/missing-reissue-member.spec.luau\n")
	run(mainDir, "add", "-A")
	run(mainDir, "commit", "-q", "-m", "seed active raft")
	run(mainDir, "push", "-q", "-u", "origin", "main")

	var out, errBuf bytes.Buffer
	code := Run(context.Background(), guardutil.Env{RepoRoot: mainDir, Environ: env, Stdout: &out, Stderr: &errBuf, SkipBeat: true}, []string{"R0010"})
	if code != 0 {
		t.Fatalf("expected active raft reissue to skip checkpaths lint and succeed, got code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
	if _, err := os.Stat(filepath.Join(mainDir, ".trackers/z-nile/rafts/active/R0010/prompt.md")); err != nil {
		t.Fatalf("expected prompt.md regenerated on reissue: %v", err)
	}
}

func TestClaimTrailersFullMultiBaseAndHost(t *testing.T) {
	t.Parallel()
	got := claimTrailersFull(false, []string{"R0030", "R0010", "R0020", "R0010"}, false, false, "mac-1")
	want := "\n\nLands: approved\nOn: R0010 R0020 R0030\nHost: mac-1"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	disp := claimTrailersFull(true, []string{"R0010"}, false, false, "mac-1")
	if disp != "\n\nHost: mac-1" {
		t.Fatalf("dispatched got %q, want %q", disp, "\n\nHost: mac-1")
	}
}

func TestReadyThreeBasesCleanAndConflict(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	makeRepo := func(t *testing.T, conflictC bool) (mainDir string, env []string, tracker *store.Tracker, raft store.Item, members []store.Item) {
		t.Helper()
		root := t.TempDir()
		origin := filepath.Join(root, "origin.git")
		mainDir = filepath.Join(root, "main")
		env = []string{
			"PATH=/usr/bin:/bin",
			"GIT_AUTHOR_NAME=T", "GIT_AUTHOR_EMAIL=t@example.invalid",
			"GIT_COMMITTER_NAME=T", "GIT_COMMITTER_EMAIL=t@example.invalid",
		}
		mustGit := func(dir string, args ...string) {
			t.Helper()
			if _, stderr, code, err := cli.GitRun(ctx, dir, env, args...); err != nil || code != 0 {
				t.Fatalf("git %v failed (%d %v): %s", args, code, err, stderr)
			}
		}
		write := func(rel, body string) {
			t.Helper()
			full := filepath.Join(mainDir, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		mustGit(root, "init", "--bare", "-b", "main", origin)
		mustGit(root, "clone", origin, mainDir)
		mustGit(mainDir, "checkout", "-b", "main")
		write("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
		for _, spec := range []struct{ r, i string }{{"R0010", "f0010"}, {"R0020", "f0020"}, {"R0030", "f0030"}} {
			write(".trackers/z-nile/rafts/active/"+spec.r+"/"+spec.r+".md", "---\nid: "+spec.r+"\ntype: feature\ntitle: "+spec.r+"\nslug: "+spec.r+"\nissues: ["+spec.i+"]\ndesign: ready\ncreated: 2026-12-25\nstatus: active-a-b-c\n---\n# "+spec.r+"\n\n## Order & dependencies\n"+spec.i+"\n")
			write(".trackers/z-nile/issues/active/"+spec.i+"/"+spec.i+".md", "---\nid: "+spec.i+"\ntype: feature\ntitle: "+spec.i+"\nslug: "+spec.i+"\nraft: "+spec.r+"\ndepends_on: []\ndesign: ready\ncreated: 2026-12-25\nstatus: active-a-b-c\n---\n# "+spec.i+"\n")
		}
		write(".trackers/z-nile/rafts/R0040/R0040.md", "---\nid: R0040\ntype: feature\ntitle: Top\nslug: top\nissues: [f0040]\ndesign: ready\ncreated: 2026-12-25\nstatus: prepared-a-b-c\n---\n# R0040\n\n## Order & dependencies\nf0040\n")
		write(".trackers/z-nile/issues/f0040/f0040.md", "---\nid: f0040\ntype: feature\ntitle: Top\nslug: top\nraft: R0040\ndepends_on: [f0010, f0020, f0030]\ndesign: ready\ncreated: 2026-12-25\nstatus: prepared-a-b-c\n---\n# f0040\n")
		mustGit(mainDir, "config", "user.name", "T")
		mustGit(mainDir, "config", "user.email", "t@example.invalid")
		mustGit(mainDir, "add", "-A")
		mustGit(mainDir, "commit", "-m", "seed")
		mustGit(mainDir, "push", "-u", "origin", "main")

		makeBase := func(r, i, file, content string) {
			wt := filepath.Join(root, "wt-"+r)
			mustGit(mainDir, "worktree", "add", "-b", r+"/1/"+i, wt, "origin/main")
			if err := os.WriteFile(filepath.Join(wt, file), []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
			mustGit(wt, "add", file)
			mustGit(wt, "commit", "-m", i+": "+i)
			mustGit(wt, "push", "-u", "origin", r+"/1/"+i)
		}
		makeBase("R0010", "f0010", "a.txt", "from A\n")
		makeBase("R0020", "f0020", "b.txt", "from B\n")
		if conflictC {
			makeBase("R0030", "f0030", "a.txt", "conflict from C\n")
		} else {
			makeBase("R0030", "f0030", "c.txt", "from C\n")
		}
		tracker, err := store.OpenTracker(mainDir)
		if err != nil {
			t.Fatal(err)
		}
		rItem, err := tracker.Get("R0040")
		if err != nil {
			t.Fatal(err)
		}
		mem, err := tracker.Members("R0040")
		if err != nil {
			t.Fatal(err)
		}
		return mainDir, env, tracker, *rItem, mem
	}

	t.Run("clean_three_bases", func(t *testing.T) {
		t.Parallel()
		mainDir, env, tracker, raft, mem := makeRepo(t, false)
		ids, tips, err := readyOnMembersMulti(ctx, guardutil.Env{RepoRoot: mainDir, Environ: env}, tracker, raft, mem, []string{"R0010", "R0020", "R0030"})
		if err != nil {
			t.Fatalf("expected clean 3-base check to pass, got %v", err)
		}
		if len(ids) != 3 || len(tips) != 3 {
			t.Fatalf("expected 3 ids and 3 tips, got %v %v", ids, tips)
		}
	})

	t.Run("conflict_with_third_base_names_all_three", func(t *testing.T) {
		t.Parallel()
		mainDir, env, tracker, raft, mem := makeRepo(t, true)
		_, _, err := readyOnMembersMulti(ctx, guardutil.Env{RepoRoot: mainDir, Environ: env}, tracker, raft, mem, []string{"R0010", "R0020", "R0030"})
		if err == nil {
			t.Fatalf("expected conflict with third base R0030 to fail")
		}
		for _, want := range []string{"R0010", "R0020", "R0030"} {
			if !strings.Contains(err.Error(), want) {
				t.Fatalf("expected error naming %s, got %v", want, err)
			}
		}
	})
}

func TestCheckReadyTributary(t *testing.T) {
	t.Parallel()
	const definedTOML = "[[tributary]]\nname = \"gate\"\npurpose = \"Gate work.\"\n"
	const root = ".trackers/z-nile"
	const tFile = root + "/tributaries.toml"

	reader := func(files map[string]string, readErr error) func(string) (string, bool, error) {
		return func(p string) (string, bool, error) {
			if readErr != nil {
				return "", false, readErr
			}
			body, ok := files[p]
			return body, ok, nil
		}
	}

	// Valid defined tributary passes.
	if err := checkReadyTributary(root, "c0010", "gate", reader(map[string]string{tFile: definedTOML}, nil)); err != nil {
		t.Fatalf("defined tributary should pass, got %v", err)
	}

	// Empty tributary passes.
	if err := checkReadyTributary(root, "c0010", "", reader(map[string]string{tFile: definedTOML}, nil)); err != nil {
		t.Fatalf("empty tributary should pass, got %v", err)
	}

	// Undefined tributary is refused naming id, tributary, and tributaries.toml.
	if err := checkReadyTributary(root, "c0010", "fixes-and-wording", reader(map[string]string{tFile: definedTOML}, nil)); err == nil ||
		!strings.Contains(err.Error(), "c0010") ||
		!strings.Contains(err.Error(), "fixes-and-wording") ||
		!strings.Contains(err.Error(), "tributaries.toml") {
		t.Fatalf("undefined tributary should fail naming id, tributary, and tributaries.toml; got %v", err)
	}

	// Malformed tributaries.toml fails closed.
	if err := checkReadyTributary(root, "c0010", "gate", reader(map[string]string{tFile: "not valid = [toml\n"}, nil)); err == nil ||
		!strings.Contains(err.Error(), "tributaries.toml") {
		t.Fatalf("malformed tributaries.toml should fail closed naming tributaries.toml, got %v", err)
	}

	// Read error fails closed.
	boom := errors.New("boom read error")
	if err := checkReadyTributary(root, "c0010", "gate", reader(nil, boom)); err == nil ||
		!strings.Contains(err.Error(), "tributaries.toml") ||
		!strings.Contains(err.Error(), "boom read error") {
		t.Fatalf("read error should fail closed naming tributaries.toml and error, got %v", err)
	}

	// Missing tributaries.toml allows empty and refuses non-empty tributary.
	if err := checkReadyTributary(root, "c0010", "", reader(map[string]string{}, nil)); err != nil {
		t.Fatalf("missing tributaries.toml with empty tributary should pass, got %v", err)
	}
	if err := checkReadyTributary(root, "c0010", "bogus", reader(map[string]string{}, nil)); err == nil ||
		!strings.Contains(err.Error(), "c0010") ||
		!strings.Contains(err.Error(), "bogus") ||
		!strings.Contains(err.Error(), "tributaries.toml") {
		t.Fatalf("missing tributaries.toml with non-empty tributary should fail naming id, tributary, and tributaries.toml; got %v", err)
	}
}

func TestTakenRaftSlugsOnOriginFailsClosed(t *testing.T) {
	t.Parallel()
	env := guardutil.Env{RepoRoot: t.TempDir(), Environ: []string{"PATH=" + readyTestCleanPath()}}
	snap := publish.Snapshot{Roots: []string{".trackers/z-nile"}, Base: ""}
	if _, err := takenRaftSlugsOnOrigin(context.Background(), env, snap, "foo"); err == nil {
		t.Fatal("empty snapshot base should fail closed")
	}
	// Bad revision must fail closed (git grep exit != 0 and != 1).
	dir := t.TempDir()
	git := readyTestRealGit(t)
	gitEnv := []string{
		"PATH=" + readyTestCleanPath(),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_AUTHOR_NAME=t",
		"GIT_AUTHOR_EMAIL=t@example.invalid",
		"GIT_COMMITTER_NAME=t",
		"GIT_COMMITTER_EMAIL=t@example.invalid",
	}
	cmd := exec.Command(git, "init", "-q", "-b", "main", dir)
	cmd.Env = gitEnv
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	env2 := guardutil.Env{RepoRoot: dir, Environ: gitEnv}
	snap2 := publish.Snapshot{Roots: []string{".trackers/z-nile"}, Base: "0000000000000000000000000000000000000000"}
	if _, err := takenRaftSlugsOnOrigin(context.Background(), env2, snap2, "foo"); err == nil {
		t.Fatal("non-existent git grep base revision must fail closed")
	}

	// Retired raft on snap.Base must be detected (publish.ItemPath omits retired/).
	retiredPath := ".trackers/z-nile/rafts/retired/R0013/R0013.md"
	retiredBody := "---\nid: R0013\ntype: chore\nslug: solo-re-ready\nretired: R0011\nstatus: retired\n---\n# R0013\n"
	if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(retiredPath)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, retiredPath), []byte(retiredBody), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "-A"}, {"commit", "-qm", "seed retired"}} {
		c := exec.Command(git, args...)
		c.Dir, c.Env = dir, gitEnv
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	revCmd := exec.Command(git, "rev-parse", "HEAD")
	revCmd.Dir, revCmd.Env = dir, gitEnv
	shaRaw, err := revCmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	snap3 := publish.Snapshot{
		Roots: []string{".trackers/z-nile"},
		Base:  strings.TrimSpace(string(shaRaw)),
		Read: func(p string) (string, bool, error) {
			if p == retiredPath {
				return retiredBody, true, nil
			}
			return "", false, nil
		},
	}
	taken, err := takenRaftSlugsOnOrigin(context.Background(), env2, snap3, "solo-re-ready")
	if err != nil {
		t.Fatalf("takenRaftSlugsOnOrigin(retired): %v", err)
	}
	if !taken["solo-re-ready"] {
		t.Fatalf("expected retired raft slug detected, got %v", taken)
	}
}
