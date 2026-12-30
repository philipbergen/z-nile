package cli_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"znile/internal/cmd/cli"
	"znile/internal/gittest"
	"znile/internal/gitx"
	"znile/internal/projects"
)

func runGitCLI(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=c0546",
		"GIT_AUTHOR_EMAIL=c0546@example.invalid",
		"GIT_COMMITTER_NAME=c0546",
		"GIT_COMMITTER_EMAIL=c0546@example.invalid",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestParseFlags(t *testing.T) {
	t.Parallel()
	pos, opts := cli.ParseFlags([]string{"--check", "--project", "z-nile", "c0010", "--kind", "final", "extra"}, nil)
	if !slices.Equal(pos, []string{"c0010", "extra"}) {
		t.Fatalf("pos = %v, want [c0010 extra]", pos)
	}
	if !slices.Equal(opts["--check"], []string{"true"}) {
		t.Fatalf("--check = %v", opts["--check"])
	}
	if !slices.Equal(opts["--project"], []string{"z-nile"}) {
		t.Fatalf("--project = %v", opts["--project"])
	}
	if !slices.Equal(opts["--kind"], []string{"final"}) {
		t.Fatalf("--kind = %v", opts["--kind"])
	}

	// "--" starts with "-" so it takes the next argument, matching main.luau:flags
	posDD, optsDD := cli.ParseFlags([]string{"--", "c0010"}, nil)
	if len(posDD) != 0 || !slices.Equal(optsDD["--"], []string{"c0010"}) {
		t.Fatalf("ParseFlags(-- c0010) = (%v, %v)", posDD, optsDD)
	}

	// Trailing valued flag with missing value gets ""
	_, optsMissing := cli.ParseFlags([]string{"--kind"}, nil)
	if !slices.Equal(optsMissing["--kind"], []string{""}) {
		t.Fatalf("missing value --kind = %v", optsMissing["--kind"])
	}

	// valued override: force boolean flag to take value, force unknown flag to be boolean
	posV, optsV := cli.ParseFlags([]string{"--open", "hello", "--can", "arg1"}, map[string]bool{
		"--open": true,
		"--can":  false,
	})
	if !slices.Equal(posV, []string{"arg1"}) {
		t.Fatalf("valued pos = %v", posV)
	}
	if !slices.Equal(optsV["--open"], []string{"hello"}) || !slices.Equal(optsV["--can"], []string{"true"}) {
		t.Fatalf("valued opts = %v", optsV)
	}
}

func TestEnvAndPaths(t *testing.T) {
	t.Parallel()
	if got := cli.EnvLookup([]string{"A=1", "B=2", "A=3"}, "A"); got != "1" {
		t.Fatalf("EnvLookup first match = %q, want 1", got)
	}
	if got := cli.EnvLookup([]string{"A=1"}, "MISSING"); got != "" {
		t.Fatalf("EnvLookup missing = %q", got)
	}

	repo := t.TempDir()
	phys, err := cli.PhysicalDir(repo)
	if err != nil {
		t.Fatalf("PhysicalDir: %v", err)
	}

	// HereDir only applies when ZN_TOP matches physical dir
	if got := cli.HereDir(phys, []string{"ZN_TOP=" + phys, "ZN_CWD=pickman"}); got != "pickman" {
		t.Fatalf("HereDir = %q, want pickman", got)
	}
	if got := cli.HereDir(phys, []string{"ZN_TOP=/other/path", "ZN_CWD=pickman"}); got != "" {
		t.Fatalf("HereDir mismatched ZN_TOP = %q, want empty", got)
	}

	// CallerPath: root, relative subdir, equal dir, ZN_ABSOLUTE_PATHS=1
	if got := cli.CallerPath(phys, nil, ".trackers/z-nile/issues/c0010"); got != ".trackers/z-nile/issues/c0010" {
		t.Fatalf("CallerPath root = %q", got)
	}
	if got := cli.CallerPath(phys, []string{"ZN_TOP=" + phys, "ZN_CWD=pickman/src"}, ".trackers/z-nile/issues/c0010"); got != "../../.trackers/z-nile/issues/c0010" {
		t.Fatalf("CallerPath subdir = %q", got)
	}
	if got := cli.CallerPath(phys, []string{"ZN_TOP=" + phys, "ZN_CWD=z-nile"}, "z-nile"); got != "." {
		t.Fatalf("CallerPath equal = %q, want .", got)
	}
	if got := cli.CallerPath(phys, []string{"ZN_ABSOLUTE_PATHS=1"}, ".trackers/z-nile/issues/c0010"); got != phys+"/.trackers/z-nile/issues/c0010" {
		t.Fatalf("CallerPath abs = %q", got)
	}
}

func TestListedRoot(t *testing.T) {
	t.Parallel()
	reg, err := projects.Parse("retired = []\n\n[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	phys, err := cli.PhysicalDir(dir)
	if err != nil {
		t.Fatal(err)
	}

	root, ok, err := cli.ListedRoot(phys, nil, map[string][]string{"--project": {"z-nile"}}, reg)
	if err != nil || !ok || root != ".trackers/z-nile" {
		t.Fatalf("ListedRoot --project z-nile = (%q, %v, %v)", root, ok, err)
	}
	_, _, err = cli.ListedRoot(phys, nil, map[string][]string{"--project": {"bogus"}}, reg)
	if err == nil || err.Error() != "--project bogus: not a project in z-nile/projects.toml (pickman, z-nile)" {
		t.Fatalf("ListedRoot --project bogus err = %v", err)
	}
	root, ok, err = cli.ListedRoot(phys, []string{"ZN_TOP=" + phys, "ZN_CWD=pickman"}, nil, reg)
	if err != nil || !ok || root != ".trackers/pickman" {
		t.Fatalf("ListedRoot ZN_CWD=pickman = (%q, %v, %v)", root, ok, err)
	}
	root, ok, err = cli.ListedRoot(phys, []string{"ZN_TOP=" + phys, "ZN_CWD="}, nil, reg)
	if err != nil || ok || root != "" {
		t.Fatalf("ListedRoot root = (%q, %v, %v)", root, ok, err)
	}
}

func TestGuardRepoRootRefusesForeignRepo(t *testing.T) {
	t.Parallel()
	// 1. Subdirectory without its own .git inside an enclosing git repository is refused.
	parent := t.TempDir()
	physParent, err := cli.PhysicalDir(parent)
	if err != nil {
		t.Fatal(err)
	}
	runGitCLI(t, physParent, "init", "-q", "-b", "main")
	sub := filepath.Join(physParent, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := cli.GuardRepoRoot(context.Background(), sub, os.Environ()); err == nil || !strings.Contains(err.Error(), "refusing to run") {
		t.Fatalf("GuardRepoRoot subdir without .git = %v, want refusal", err)
	}
	if err := cli.GuardRepoRoot(context.Background(), physParent, os.Environ()); err != nil {
		t.Fatalf("GuardRepoRoot real root refused: %v", err)
	}

	// 2. Foreign GIT_DIR pointing to another repository is refused even when cwd is a real repo root.
	foreign := t.TempDir()
	physForeign, err := cli.PhysicalDir(foreign)
	if err != nil {
		t.Fatal(err)
	}
	runGitCLI(t, physForeign, "init", "-q", "-b", "main")
	foreignEnv := append(append([]string{}, os.Environ()...), "GIT_DIR="+filepath.Join(physForeign, ".git"))
	if err := cli.GuardRepoRoot(context.Background(), physParent, foreignEnv); err == nil || !strings.Contains(err.Error(), "not this checkout's own .git") {
		t.Fatalf("GuardRepoRoot foreign GIT_DIR = %v, want refusal", err)
	}

	// 3. Linked worktree (.git file with gitdir:) is accepted.
	if err := os.WriteFile(filepath.Join(physParent, "a.txt"), []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitCLI(t, physParent, "add", "-A")
	runGitCLI(t, physParent, "commit", "-qm", "seed")
	wt := filepath.Join(t.TempDir(), "wt")
	runGitCLI(t, physParent, "worktree", "add", "-q", "-b", "wt-branch", wt)
	if err := cli.GuardRepoRoot(context.Background(), wt, os.Environ()); err != nil {
		t.Fatalf("GuardRepoRoot linked worktree refused: %v", err)
	}

	// 4. MainRoot, InMainCheckout, HasOrigin, RefuseInMainCheckout, PromptPath.
	bare := filepath.Join(t.TempDir(), "origin.git")
	runGitCLI(t, physParent, "init", "--bare", "-q", "-b", "main", bare)
	runGitCLI(t, physParent, "remote", "add", "origin", bare)
	if !cli.HasOrigin(context.Background(), physParent, os.Environ()) {
		t.Fatal("HasOrigin should be true")
	}
	mr, err := cli.MainRoot(context.Background(), wt, os.Environ())
	if err != nil || mr != physParent {
		t.Fatalf("MainRoot(wt) = (%q, %v), want %q", mr, err, physParent)
	}
	inMain, err := cli.InMainCheckout(context.Background(), physParent, os.Environ())
	if err != nil || !inMain {
		t.Fatalf("InMainCheckout(main) = (%v, %v)", inMain, err)
	}
	inWt, err := cli.InMainCheckout(context.Background(), wt, os.Environ())
	if err != nil || inWt {
		t.Fatalf("InMainCheckout(wt) = (%v, %v)", inWt, err)
	}
	if err := cli.RefuseInMainCheckout(context.Background(), physParent, os.Environ(), "raft-plan --apply", "", ""); err == nil || !strings.Contains(err.Error(), "raft-plan --apply must run inside a worktree") {
		t.Fatalf("RefuseInMainCheckout(main) = %v", err)
	}
	if err := cli.RefuseInMainCheckout(context.Background(), wt, os.Environ(), "raft-plan --apply", "", ""); err != nil {
		t.Fatalf("RefuseInMainCheckout(wt) = %v", err)
	}
	pp, err := cli.PromptPath(context.Background(), wt, os.Environ(), ".trackers/z-nile", "R0010")
	if err != nil || pp != physParent+"/.trackers/z-nile/rafts/active/R0010/prompt.md" {
		t.Fatalf("PromptPath = (%q, %v)", pp, err)
	}
}

func TestRecordSpecTrace(t *testing.T) {
	t.Parallel()
	// Empty ZN_SPEC_TRACE is a no-op
	if err := cli.RecordSpecTrace("", "find"); err != nil {
		t.Fatalf("empty raw err = %v", err)
	}
	base := t.TempDir()
	physBase, err := cli.PhysicalDir(base)
	if err != nil {
		t.Fatal(err)
	}
	good1 := filepath.Join(physBase, ".cache", "spec-trace", "one")
	good2 := filepath.Join(physBase, ".cache", "spec-trace", "two")
	if err := os.MkdirAll(good1, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(good2, 0o755); err != nil {
		t.Fatal(err)
	}
	// Invalid command name refused with zero writes
	if err := cli.RecordSpecTrace(good1, "BAD_NAME"); err == nil || !strings.Contains(err.Error(), "invalid command name") {
		t.Fatalf("bad command name err = %v", err)
	}
	// Invalid second entry fails closed before writing first entry
	bad := filepath.Join(physBase, "not-cache")
	if err := os.MkdirAll(bad, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := cli.RecordSpecTrace(good1+":"+bad, "find"); err == nil {
		t.Fatal("expected error for invalid second entry")
	}
	if _, err := os.Stat(filepath.Join(good1, "find")); err == nil {
		t.Fatal("wrote to first entry despite invalid second entry")
	}
	// Empty segment in colon-separated list fails closed
	if err := cli.RecordSpecTrace(good1+":", "find"); err == nil {
		t.Fatal("expected error for empty segment")
	}
	// Valid multi-entry records to all entries
	if err := cli.RecordSpecTrace(good1+":"+good2, "raft-plan"); err != nil {
		t.Fatalf("valid multi-entry err = %v", err)
	}
	for _, d := range []string{good1, good2} {
		if _, err := os.Stat(filepath.Join(d, "raft-plan")); err != nil {
			t.Fatalf("missing trace file in %s: %v", d, err)
		}
	}
}

func TestLenientFrontStatusAndClosing(t *testing.T) {
	t.Parallel()
	// Missing fence -> empty; CRLF fence -> empty; blank lines skipped; last duplicate wins; hyphenated keys kept
	if got := cli.LenientFront("plain text\n"); len(got) != 0 {
		t.Fatalf("plain text LenientFront = %v", got)
	}
	if got := cli.LenientFront("---\r\nslug: crlf\r\n---\r\n"); len(got) != 0 {
		t.Fatalf("CRLF LenientFront = %v", got)
	}
	lf := cli.LenientFront("---\nid: c0010\n\nslug: first\nslug: second\ndesigned-by: alice \t\nnot a kv line\n---")
	if lf["id"] != "c0010" || lf["slug"] != "second" || lf["designed-by"] != "alice" {
		t.Fatalf("LenientFront = %v", lf)
	}

	if len(cli.StatusWords) != 24 {
		t.Fatalf("StatusWords len = %d", len(cli.StatusWords))
	}
	for _, st := range []string{"new", "preparing", "prepared", "active", "done", "closed"} {
		if got, ok := cli.ParseStatus(st); !ok || got != st {
			t.Fatalf("ParseStatus(%q) = (%q, %v)", st, got, ok)
		}
		if got, ok := cli.ParseStatus(st + "-amber-otter-lynx"); !ok || got != st {
			t.Fatalf("ParseStatus(stamped %q) = (%q, %v)", st, got, ok)
		}
	}
	if _, ok := cli.ParseStatus("bogus"); ok {
		t.Fatal("ParseStatus(bogus) should be false")
	}
	if got := cli.DeriveStatus("active", "draft", false); got != "active" {
		t.Fatalf("DeriveStatus active = %q", got)
	}
	if got := cli.DeriveStatus("backlog", "ready", false); got != "prepared" {
		t.Fatalf("DeriveStatus ready = %q", got)
	}
	if got := cli.DeriveStatus("backlog", "draft", true); got != "preparing" {
		t.Fatalf("DeriveStatus inRaft = %q", got)
	}
	if got := cli.DeriveStatus("backlog", "draft", false); got != "new" {
		t.Fatalf("DeriveStatus new = %q", got)
	}
	if got := cli.EffectiveStatus(map[string]string{"status": "new-amber-otter-lynx"}, "done"); got != "done" {
		t.Fatalf("EffectiveStatus done = %q", got)
	}
	if got := cli.EffectiveStatus(map[string]string{"issues": "[]"}, "backlog"); got != "preparing" {
		t.Fatalf("EffectiveStatus raft issues key = %q", got)
	}
	if got := cli.Stamp("new", func(n int) int { return 0 }); got != "new-raging-raging-raging" {
		t.Fatalf("Stamp deterministic = %q", got)
	}
	s1, err := cli.CryptoStamp("closed")
	if err != nil || !strings.HasPrefix(s1, "closed-") {
		t.Fatalf("CryptoStamp = (%q, %v)", s1, err)
	}
	if !cli.IsClosed(map[string]string{"status": s1}) || cli.IsClosed(map[string]string{"status": "new"}) {
		t.Fatal("IsClosed failed")
	}
	if got := cli.CloseReason(map[string]string{"wont_do": "  duplicate work  "}); got != "duplicate work" {
		t.Fatalf("CloseReason = %q", got)
	}
}

// serial: changes the process's environment (t.Setenv)
func TestGitRunResolvesGitFromEnvPATH(t *testing.T) {
	dir := t.TempDir()
	decoyDir := t.TempDir()
	shimDir := t.TempDir()
	decoy := filepath.Join(decoyDir, "git")
	if err := os.WriteFile(decoy, []byte("#!/bin/sh\necho decoy-git >&2\nexit 42\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	shim := filepath.Join(shimDir, "git")
	if err := os.WriteFile(shim, []byte("#!/bin/sh\necho env-git-shim\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", decoyDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	stdout, stderr, code, err := cli.GitRun(context.Background(), dir, []string{"PATH=" + shimDir}, "--version")
	if err != nil || code != 0 || strings.TrimSpace(stdout) != "env-git-shim" {
		t.Fatalf("GitRun with explicit env PATH = (%q, %q, %d, %v); want env-git-shim exit 0", stdout, stderr, code, err)
	}

	// Appended PATH override (last entry wins, matching os/exec.Cmd.Env).
	overrideEnv := append([]string{"PATH=" + decoyDir}, "PATH="+shimDir)
	stdout, stderr, code, err = cli.GitRun(context.Background(), dir, overrideEnv, "--version")
	if err != nil || code != 0 || strings.TrimSpace(stdout) != "env-git-shim" {
		t.Fatalf("GitRun with trailing PATH override = (%q, %q, %d, %v); want env-git-shim exit 0", stdout, stderr, code, err)
	}

	// Empty PATH in env must fail closed without consulting os.Getenv("PATH").
	_, _, code, err = cli.GitRun(context.Background(), dir, []string{"PATH="}, "--version")
	if code != -1 || !errors.Is(err, exec.ErrNotFound) {
		t.Fatalf("GitRun with PATH=\"\" = (code=%d, err=%v); want code=-1, exec.ErrNotFound", code, err)
	}

	// Missing PATH key in env falls back to /usr/bin:/bin (not process PATH's decoy).
	stdout, stderr, code, err = cli.GitRun(context.Background(), dir, []string{"HOME=" + t.TempDir()}, "--version")
	if err != nil || code != 0 || !strings.HasPrefix(stdout, "git version ") {
		t.Fatalf("GitRun without PATH key = (%q, %q, %d, %v); want system git version", stdout, stderr, code, err)
	}
}

// TestGitRunSessionCacheAndInvalidate verifies cli.GitRun calls a stand-in git once on fallthrough
// (no double Native pass before Recall) and invalidates session state on mutating git subcommands.
func TestGitRunSessionCacheAndInvalidate(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	env := gittest.Env(t)
	gittest.Run(t, dir, env, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(dir, "f.txt"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gittest.Run(t, dir, env, "add", "f.txt")
	gittest.Run(t, dir, env, "-c", "user.name=T", "-c", "user.email=t@example.invalid", "commit", "-qm", "init")

	ctx, end := gitx.StartSession(context.Background())
	defer end()

	wantTop := strings.TrimSpace(gittest.Run(t, dir, env, "rev-parse", "--show-toplevel"))
	if out, _, code, err := cli.GitRun(ctx, dir, env, "rev-parse", "--show-toplevel"); err != nil || code != 0 || strings.TrimSpace(out) != wantTop {
		t.Fatalf("session GitRun rev-parse = (%q, %d, %v), want %q", out, code, err, wantTop)
	}

	logFile := filepath.Join(t.TempDir(), "git-calls.log")
	stubDir := t.TempDir()
	realGit, err := gitx.LookGitInEnv(dir, env)
	if err != nil {
		t.Fatal(err)
	}
	stubScript := "#!/bin/sh\necho \"$*\" >> \"" + logFile + "\"\nexec \"" + realGit + "\" \"$@\"\n"
	if err := os.WriteFile(filepath.Join(stubDir, "git"), []byte(stubScript), 0o755); err != nil {
		t.Fatal(err)
	}
	stubEnv := make([]string, 0, len(env)+1)
	for _, kv := range env {
		if strings.HasPrefix(kv, "PATH=") {
			stubEnv = append(stubEnv, "PATH="+stubDir+string(filepath.ListSeparator)+strings.TrimPrefix(kv, "PATH="))
			continue
		}
		stubEnv = append(stubEnv, kv)
	}
	if _, _, code, err := cli.GitRun(ctx, dir, stubEnv, "rev-parse", "--show-toplevel"); err != nil || code != 0 {
		t.Fatalf("stubbed GitRun failed: %d %v", code, err)
	}
	callsRaw, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatal(err)
	}
	if lines := strings.Split(strings.TrimSpace(string(callsRaw)), "\n"); len(lines) != 1 {
		t.Fatalf("expected 1 git call for stubbed GitRun, got %d: %q", len(lines), string(callsRaw))
	}

	if _, stderr, code, err := cli.GitRun(ctx, dir, env, "config", "core.worktree", "."); err != nil || code != 0 {
		t.Fatalf("cli.GitRun config core.worktree failed: %d %v %s", code, err, stderr)
	}
	if _, _, _, _, ok := gitx.NativeWithContext(ctx, dir, env, []string{"rev-parse", "--show-toplevel"}); ok {
		t.Fatal("expected mutating cli.GitRun to invalidate session cache")
	}
}
