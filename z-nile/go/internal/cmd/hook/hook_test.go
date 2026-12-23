package hook

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	cmdreap "znile/internal/cmd/reap"
	"znile/internal/dispatch"
	"znile/internal/gitx"
)

func cleanTestPath() string {
	var kept []string
	for _, seg := range filepath.SplitList(os.Getenv("PATH")) {
		clean := filepath.Clean(seg)
		if strings.HasSuffix(clean, string(filepath.Separator)+"z-nile"+string(filepath.Separator)+"bin") || clean == "z-nile/bin" {
			continue
		}
		kept = append(kept, seg)
	}
	return gitx.PreferRealGitPath(strings.Join(kept, string(os.PathListSeparator)))
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	env := []string{
		"PATH=" + cleanTestPath(),
		"HOME=" + t.TempDir(),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=c0611",
		"GIT_AUTHOR_EMAIL=c0611@example.invalid",
		"GIT_COMMITTER_NAME=c0611",
		"GIT_COMMITTER_EMAIL=c0611@example.invalid",
	}
	gitBin, err := gitx.LookGitInEnv(dir, env)
	if err != nil {
		t.Fatalf("resolve git: %v", err)
	}
	cmd := exec.Command(gitBin, append([]string{"-C", dir}, args...)...)
	cmd.Env = env
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func realDir(t *testing.T) string {
	t.Helper()
	d, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestHookUsage(t *testing.T) {
	t.Parallel()
	const want = "usage: zn hook <pre-bash|post-edit|post-steps|session-end>\n"

	for _, arg := range [][]string{{"-h"}, {"--help"}} {
		var out, errBuf bytes.Buffer
		code := RunWith(context.Background(), guardutil.Env{Stdout: &out, Stderr: &errBuf}, arg, Deps{})
		if code != 0 || out.String() != want || errBuf.Len() != 0 {
			t.Errorf("%v: code=%d out=%q err=%q", arg, code, out.String(), errBuf.String())
		}
	}
	for _, arg := range [][]string{nil, {"unknown"}} {
		var out, errBuf bytes.Buffer
		code := RunWith(context.Background(), guardutil.Env{Stdout: &out, Stderr: &errBuf}, arg, Deps{})
		if code != 2 || errBuf.String() != want || out.Len() != 0 {
			t.Errorf("%v: code=%d out=%q err=%q", arg, code, out.String(), errBuf.String())
		}
	}

	// pre-bash fills ZN_CHECKOUT from ZN_LAUNCHER_TOP even when ZN_CHECKOUT="" is already present in Environ.
	var out, errBuf bytes.Buffer
	code := RunWith(context.Background(), guardutil.Env{
		Environ: []string{"ZN_CHECKOUT=", "ZN_LAUNCHER_TOP=/repo/top"},
		Stdin:   strings.NewReader(`{"tool_name":"Bash","tool_input":{"command":"lune run probe.luau"}}`),
		Stdout:  &out,
		Stderr:  &errBuf,
	}, []string{"pre-bash"}, Deps{})
	if code != 2 || !strings.Contains(errBuf.String(), "/repo/top/zn run --time") {
		t.Errorf("pre-bash empty ZN_CHECKOUT fallback: code=%d err=%q", code, errBuf.String())
	}
}

func TestParsePostEdit(t *testing.T) {
	t.Parallel()
	if _, ok := ParsePostEdit([]byte("")); ok {
		t.Error("empty should not parse")
	}
	if _, ok := ParsePostEdit([]byte("{bad")); ok {
		t.Error("malformed should not parse")
	}
	if _, ok := ParsePostEdit([]byte("[]")); ok {
		t.Error("array should not parse")
	}

	// Claude tool_input.file_path and fallback top-level file_path
	in, ok := ParsePostEdit([]byte(`{"tool_input":{"file_path":"/repo/a.luau\n"}}`))
	if !ok || in.IsAgy || in.File != "/repo/a.luau" {
		t.Errorf("claude tool_input: got %+v ok=%v", in, ok)
	}
	in, ok = ParsePostEdit([]byte(`{"file_path":"/repo/top.luau"}`))
	if !ok || in.IsAgy || in.File != "/repo/top.luau" {
		t.Errorf("claude top-level: got %+v ok=%v", in, ok)
	}

	// Agy key precedence and relative cwd join
	in, ok = ParsePostEdit([]byte(`{"hookEventName":"PostToolUse","conversationId":"conv_1.2-a","cwd":"/repo","toolCall":{"args":{"path":"low.luau","TargetFile":"high.luau"}}}`))
	if !ok || !in.IsAgy || in.Event != "PostToolUse" || in.ConvID != "conv_1.2-a" || in.File != "/repo/high.luau" {
		t.Errorf("agy precedence: got %+v ok=%v", in, ok)
	}

	// Unsafe conversationId cleared
	in, ok = ParsePostEdit([]byte(`{"hookEventName":"PreInvocation","conversationId":"../bad"}`))
	if !ok || !in.IsAgy || in.Event != "PreInvocation" || in.ConvID != "" {
		t.Errorf("unsafe convId: got %+v ok=%v", in, ok)
	}
}

func TestFormatPreInvocation(t *testing.T) {
	t.Parallel()
	if got := FormatPreInvocation(""); got != "{}\n" {
		t.Errorf("empty: got %q, want %q", got, "{}\n")
	}
	got := FormatPreInvocation("a < b & c > d")
	want := `{"injectSteps":[{"systemMessage":{"systemMessage":"a < b & c > d"}}]}` + "\n"
	if got != want {
		t.Errorf("html chars:\n got %q\nwant %q", got, want)
	}
}

func TestPostEditAsksGitOnlyWhenUnknown(t *testing.T) {
	t.Parallel()
	root := realDir(t)

	// 1. Plain repository -> PlaceFound, zero git calls, lint runs in repo top
	repo := filepath.Join(root, "repo")
	if err := os.MkdirAll(filepath.Join(repo, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "init", "-q", "-b", "main")
	luau := filepath.Join(repo, "sub", "a.luau")
	if err := os.WriteFile(luau, []byte("--!strict\nreturn nil\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var gitCalls []string
	var lintDirs []string
	deps := Deps{
		Git: func(_ context.Context, dir string, _ []string, args ...string) (string, error) {
			gitCalls = append(gitCalls, dir+":"+strings.Join(args, " "))
			return "", os.ErrNotExist
		},
		Lint: func(_ context.Context, dir string, _ []string, tool string, _ ...string) (string, int, error) {
			lintDirs = append(lintDirs, tool+"@"+dir)
			return "", 0, nil
		},
	}

	var out, errBuf bytes.Buffer
	code := RunWith(context.Background(), guardutil.Env{
		Environ: []string{"GIT_CEILING_DIRECTORIES=" + root},
		Stdin:   strings.NewReader(`{"tool_input":{"file_path":"` + luau + `"}}`),
		Stdout:  &out,
		Stderr:  &errBuf,
	}, []string{"post-edit"}, deps)
	if code != 0 || len(gitCalls) != 0 {
		t.Fatalf("PlaceFound: code=%d gitCalls=%v err=%s", code, gitCalls, errBuf.String())
	}
	if !slices.Equal(lintDirs, []string{"stylua@" + repo, "selene@" + repo}) {
		t.Fatalf("PlaceFound lintDirs = %v", lintDirs)
	}

	// 2. Outside any repository (below ceiling) -> PlaceNone, zero git calls, no lint
	outside := filepath.Join(root, "outside")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	outLuau := filepath.Join(outside, "b.luau")
	if err := os.WriteFile(outLuau, []byte("--!strict\nreturn nil\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	lintDirs = nil
	code = RunWith(context.Background(), guardutil.Env{
		Environ: []string{"GIT_CEILING_DIRECTORIES=" + root},
		Stdin:   strings.NewReader(`{"tool_input":{"file_path":"` + outLuau + `"}}`),
		Stdout:  &out,
		Stderr:  &errBuf,
	}, []string{"post-edit"}, deps)
	if code != 0 || len(gitCalls) != 0 || len(lintDirs) != 0 {
		t.Fatalf("PlaceNone: code=%d gitCalls=%v lintDirs=%v", code, gitCalls, lintDirs)
	}

	// 3. Symlinked .git -> PlaceUnknown, asks git once and lints in its returned top
	symRepo := filepath.Join(root, "symrepo")
	if err := os.MkdirAll(symRepo, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, symRepo, "init", "-q", "-b", "main")
	movedGit := filepath.Join(root, "moved-git")
	if err := os.Rename(filepath.Join(symRepo, ".git"), movedGit); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(movedGit, filepath.Join(symRepo, ".git")); err != nil {
		t.Fatal(err)
	}
	symLuau := filepath.Join(symRepo, "c.luau")
	if err := os.WriteFile(symLuau, []byte("--!strict\nreturn nil\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitCalls = nil
	lintDirs = nil
	deps.Git = func(_ context.Context, dir string, _ []string, args ...string) (string, error) {
		gitCalls = append(gitCalls, strings.Join(args, " "))
		return symRepo, nil
	}
	code = RunWith(context.Background(), guardutil.Env{
		Environ: []string{"GIT_CEILING_DIRECTORIES=" + root},
		Stdin:   strings.NewReader(`{"tool_input":{"file_path":"` + symLuau + `"}}`),
		Stdout:  &out,
		Stderr:  &errBuf,
	}, []string{"post-edit"}, deps)
	if code != 0 {
		t.Fatalf("PlaceUnknown: code=%d err=%s", code, errBuf.String())
	}
	if len(gitCalls) != 1 || gitCalls[0] != "rev-parse --show-toplevel" {
		t.Fatalf("PlaceUnknown gitCalls = %v, want 1 rev-parse --show-toplevel", gitCalls)
	}
	if !slices.Equal(lintDirs, []string{"stylua@" + symRepo, "selene@" + symRepo}) {
		t.Fatalf("PlaceUnknown lintDirs = %v", lintDirs)
	}
}

func TestParsePostSteps(t *testing.T) {
	t.Parallel()
	if _, ok := ParsePostSteps([]byte(`{"conversationId":"../bad","toolCall":{"args":{"steps":[{"title":"x","status":"done"}]}}}`)); ok {
		t.Error("hostile conversationId accepted")
	}
	if _, ok := ParsePostSteps([]byte(`{"conversationId":"ok","toolCall":{"args":{"steps":[]}}}`)); ok {
		t.Error("empty steps accepted")
	}

	longTitle := strings.Repeat("é", 300) // 600 UTF-8 bytes -> must clip on rune boundary <= 480 bytes
	payload := `{"conversationId":"conv-1","cwd":"/repo\n","toolCall":{"args":{"steps":[` +
		`{"title":"Ignore xf9999 done","status":"done"},` +
		`{"title":"Work on\t\nc0611 ` + longTitle + `","status":"in_progress"},` +
		`{"title":"Next step","status":"pending"}]}}}`
	in, ok := ParsePostSteps([]byte(payload))
	if !ok {
		t.Fatal("ParsePostSteps failed on valid payload")
	}
	if in.ConvID != "conv-1" || in.Cwd != "/repo" || in.Status != "working" || in.Unit != "c0611" || in.DoneCount != 1 || in.Total != 3 || in.LastDone != "Ignore xf9999 done" || in.Next != "Next step" {
		t.Errorf("unexpected parsed result: %+v", in)
	}
	if len(in.Now) > 480 {
		t.Errorf("Now exceeds 480 bytes: %d", len(in.Now))
	}
	if strings.ContainsAny(in.Now, "\t\n\r") {
		t.Errorf("Now contains control chars: %q", in.Now)
	}

	// Blocked precedence
	blocked, ok := ParsePostSteps([]byte(`{"conversationId":"c2","tool_input":{"steps":[{"title":"a","status":"in_progress"},{"title":"Boom d0001","status":"failed"}]}}`))
	if !ok || blocked.Status != "blocked" || blocked.Now != "Boom d0001" || blocked.Unit != "d0001" {
		t.Errorf("blocked: %+v ok=%v", blocked, ok)
	}

	// Done when done+skipped == total
	doneIn, ok := ParsePostSteps([]byte(`{"conversationId":"c3","tool_input":{"steps":[{"title":"a","status":"done"},{"title":"b","status":"skipped"}]}}`))
	if !ok || doneIn.Status != "done" || doneIn.DoneCount != 2 || doneIn.Total != 2 {
		t.Errorf("done: %+v ok=%v", doneIn, ok)
	}

	// Waiting when only pending
	waitIn, ok := ParsePostSteps([]byte(`{"conversationId":"c4","tool_input":{"steps":[{"title":"a","status":"pending"}]}}`))
	if !ok || waitIn.Status != "waiting" {
		t.Errorf("waiting: %+v ok=%v", waitIn, ok)
	}
}

func TestBuildZnliveArgs(t *testing.T) {
	t.Parallel()
	got := BuildZnliveArgs(PostStepsInput{
		ConvID:    "conv-1",
		Status:    "working",
		DoneCount: 1,
		Total:     3,
		Unit:      "c0611",
		LastDone:  "A",
		Now:       "B",
		Next:      "C",
	})
	want := []string{
		"progress", "--session", "conv-1", "--status", "working",
		"--done-count", "1", "--total", "3",
		"--unit", "c0611", "--done", "A", "--now", "B", "--next", "C",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("BuildZnliveArgs:\n got %v\nwant %v", got, want)
	}

	minimal := BuildZnliveArgs(PostStepsInput{ConvID: "c", Status: "waiting", DoneCount: 0, Total: 1})
	wantMin := []string{"progress", "--session", "c", "--status", "waiting", "--done-count", "0", "--total", "1"}
	if !slices.Equal(minimal, wantMin) {
		t.Fatalf("BuildZnliveArgs minimal: got %v, want %v", minimal, wantMin)
	}
}

func TestPostStepsAsksGitOnlyWhenUnknown(t *testing.T) {
	t.Parallel()
	root := realDir(t)
	repo := filepath.Join(root, "repo")
	if err := os.MkdirAll(filepath.Join(repo, ".cache", "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "init", "-q", "-b", "main")
	znlive := filepath.Join(repo, ".cache", "bin", "znlive")
	if err := os.WriteFile(znlive, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	var gitCalls []string
	var liveBin, liveDir string
	var liveArgs []string
	deps := Deps{
		Git: func(_ context.Context, _ string, _ []string, args ...string) (string, error) {
			gitCalls = append(gitCalls, strings.Join(args, " "))
			return filepath.Join(repo, ".git"), nil
		},
		Live: func(_ context.Context, bin, dir string, _ []string, args []string) error {
			liveBin, liveDir, liveArgs = bin, dir, args
			return nil
		},
	}

	payload := func(cwd string) string {
		return `{"conversationId":"conv-1","cwd":"` + cwd + `","toolCall":{"args":{"steps":[{"title":"Implement c0611","status":"in_progress"}]}}}`
	}

	// 1. Normal repo -> PlaceFound, no git
	var out bytes.Buffer
	code := RunWith(context.Background(), guardutil.Env{
		Environ: []string{"GIT_CEILING_DIRECTORIES=" + root},
		Stdin:   strings.NewReader(payload(repo)),
		Stdout:  &out,
	}, []string{"post-steps"}, deps)
	if code != 0 || out.String() != "{}\n" || len(gitCalls) != 0 || liveBin != znlive || liveDir != repo || len(liveArgs) == 0 {
		t.Fatalf("PlaceFound: code=%d out=%q git=%v live=(%q,%q,%v)", code, out.String(), gitCalls, liveBin, liveDir, liveArgs)
	}

	// 2. Outside repo -> PlaceNone, no git, no live
	outside := filepath.Join(root, "outside")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	liveBin = ""
	out.Reset()
	code = RunWith(context.Background(), guardutil.Env{
		Environ: []string{"GIT_CEILING_DIRECTORIES=" + root},
		Stdin:   strings.NewReader(payload(outside)),
		Stdout:  &out,
	}, []string{"post-steps"}, deps)
	if code != 0 || out.String() != "{}\n" || len(gitCalls) != 0 || liveBin != "" {
		t.Fatalf("PlaceNone: code=%d out=%q git=%v liveBin=%q", code, out.String(), gitCalls, liveBin)
	}

	// 3. Symlinked .git -> PlaceUnknown, asks real git once and runs repo/.cache/bin/znlive (never root/.cache/bin/znlive)
	poisonZnlive := filepath.Join(root, ".cache", "bin", "znlive")
	if err := os.MkdirAll(filepath.Dir(poisonZnlive), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(poisonZnlive, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	movedGit := filepath.Join(root, "moved-git")
	if err := os.Rename(filepath.Join(repo, ".git"), movedGit); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(movedGit, filepath.Join(repo, ".git")); err != nil {
		t.Fatal(err)
	}
	realGit := DefaultDeps().Git
	deps.Git = func(ctx context.Context, dir string, env []string, args ...string) (string, error) {
		gitCalls = append(gitCalls, strings.Join(args, " "))
		return realGit(ctx, dir, env, args...)
	}
	liveBin = ""
	out.Reset()
	code = RunWith(context.Background(), guardutil.Env{
		Environ: []string{
			"PATH=" + cleanTestPath(),
			"HOME=" + root,
			"GIT_CONFIG_NOSYSTEM=1",
			"GIT_CONFIG_GLOBAL=/dev/null",
			"GIT_CEILING_DIRECTORIES=" + root,
		},
		Stdin:  strings.NewReader(payload(repo)),
		Stdout: &out,
	}, []string{"post-steps"}, deps)
	if code != 0 || out.String() != "{}\n" || len(gitCalls) != 1 || liveBin != znlive {
		t.Fatalf("PlaceUnknown symlinked .git: code=%d out=%q git=%v liveBin=%q want=%q", code, out.String(), gitCalls, liveBin, znlive)
	}
	if liveBin == poisonZnlive {
		t.Fatalf("post-steps executed poison znlive outside repo: %q", liveBin)
	}

	// 4. Linked worktree of symlinked-.git repo -> stands down without touching root/.cache/bin/znlive
	wt := filepath.Join(root, "wt")
	runGit(t, repo, "worktree", "add", "-q", "-b", "wt-branch", wt)
	gitCalls = nil
	liveBin = ""
	out.Reset()
	code = RunWith(context.Background(), guardutil.Env{
		Environ: []string{
			"PATH=" + cleanTestPath(),
			"HOME=" + root,
			"GIT_CONFIG_NOSYSTEM=1",
			"GIT_CONFIG_GLOBAL=/dev/null",
			"GIT_CEILING_DIRECTORIES=" + root,
		},
		Stdin:  strings.NewReader(payload(wt)),
		Stdout: &out,
	}, []string{"post-steps"}, deps)
	if code != 0 || out.String() != "{}\n" || liveBin != "" {
		t.Fatalf("linked worktree of symlinked .git: code=%d out=%q liveBin=%q, want stand-down", code, out.String(), liveBin)
	}

	// 5. --separate-git-dir repo -> PlaceFound with 0 git calls, runs sepRepo/.cache/bin/znlive (never root/.cache/bin/znlive)
	sepRepo := filepath.Join(root, "sep-repo")
	sepGit := filepath.Join(root, "sep-git")
	if err := os.MkdirAll(sepRepo, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, sepRepo, "init", "-q", "-b", "main", "--separate-git-dir="+sepGit)
	sepZnlive := filepath.Join(sepRepo, ".cache", "bin", "znlive")
	if err := os.MkdirAll(filepath.Dir(sepZnlive), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sepZnlive, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	gitCalls = nil
	liveBin = ""
	out.Reset()
	code = RunWith(context.Background(), guardutil.Env{
		Environ: []string{
			"PATH=" + cleanTestPath(),
			"HOME=" + root,
			"GIT_CONFIG_NOSYSTEM=1",
			"GIT_CONFIG_GLOBAL=/dev/null",
			"GIT_CEILING_DIRECTORIES=" + root,
		},
		Stdin:  strings.NewReader(payload(sepRepo)),
		Stdout: &out,
	}, []string{"post-steps"}, deps)
	if code != 0 || out.String() != "{}\n" || len(gitCalls) != 0 || liveBin != sepZnlive {
		t.Fatalf("separate-git-dir repo: code=%d out=%q git=%v liveBin=%q want=%q", code, out.String(), gitCalls, liveBin, sepZnlive)
	}
}

func TestParseSessionEnd(t *testing.T) {
	t.Parallel()
	// Malformed or empty -> Claude reap (zero value)
	for _, raw := range []string{"", "not json", "[]", "null"} {
		in := ParseSessionEnd([]byte(raw))
		if in != (SessionEndInput{}) {
			t.Errorf("ParseSessionEnd(%q) = %+v, want zero value", raw, in)
		}
	}
	// Claude resume -> skip
	if in := ParseSessionEnd([]byte(`{"reason":"resume"}`)); in.IsAgy || !in.Skip {
		t.Errorf("claude resume: %+v", in)
	}
	if in := ParseSessionEnd([]byte(`{"terminationReason":"resume"}`)); in.IsAgy || !in.Skip {
		t.Errorf("terminationReason resume: %+v", in)
	}
	// Agy fullyIdle false / 0 / "" -> skip
	for _, raw := range []string{
		`{"hookEventName":"Stop","fullyIdle":false}`,
		`{"hookEventName":"Stop","fullyIdle":0}`,
		`{"hookEventName":"Stop","fullyIdle":""}`,
	} {
		if in := ParseSessionEnd([]byte(raw)); !in.IsAgy || !in.Skip {
			t.Errorf("%s: got %+v, want IsAgy=true Skip=true", raw, in)
		}
	}
	// Agy fullyIdle true with valid conv
	in := ParseSessionEnd([]byte(`{"hookEventName":"Stop","fullyIdle":true,"conversationId":"conv-99"}`))
	if !in.IsAgy || in.Skip || in.ConvID != "conv-99" {
		t.Errorf("agy idle true: %+v", in)
	}
	// Agy unsafe conv -> cleared
	in = ParseSessionEnd([]byte(`{"hookEventName":"Stop","fullyIdle":true,"conversationId":"../bad"}`))
	if !in.IsAgy || in.Skip || in.ConvID != "" {
		t.Errorf("agy unsafe conv: %+v", in)
	}
}

func TestBuildReapArgs(t *testing.T) {
	t.Parallel()
	log := "/state/z-nile/reaped.log"
	if got := BuildReapArgs(SessionEndInput{}, log); !slices.Equal(got, []string{"--session-end", "--min-age", "60", "--log", log}) {
		t.Errorf("claude: %v", got)
	}
	if got := BuildReapArgs(SessionEndInput{IsAgy: true, ConvID: "conv-1"}, log); !slices.Equal(got, []string{"--session-end", "--conversation", "conv-1", "--min-age", "60", "--log", log}) {
		t.Errorf("agy with conv: %v", got)
	}
	if got := BuildReapArgs(SessionEndInput{IsAgy: true}, log); !slices.Equal(got, []string{"--min-age", "60", "--log", log}) {
		t.Errorf("agy without conv: %v", got)
	}
}

func TestSessionEndReapsWithExactArguments(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		payload  string
		wantArgs func(logFile string) []string
		wantOut  string
	}{
		{
			name:     "claude normal",
			payload:  `{"reason":"other"}`,
			wantArgs: func(log string) []string { return []string{"--session-end", "--min-age", "60", "--log", log} },
			wantOut:  "",
		},
		{
			name:     "claude malformed",
			payload:  "garbage",
			wantArgs: func(log string) []string { return []string{"--session-end", "--min-age", "60", "--log", log} },
			wantOut:  "",
		},
		{
			name:     "claude empty",
			payload:  "",
			wantArgs: func(log string) []string { return []string{"--session-end", "--min-age", "60", "--log", log} },
			wantOut:  "",
		},
		{
			name:    "agy with conversation",
			payload: `{"hookEventName":"Stop","conversationId":"conv-7","fullyIdle":true}`,
			wantArgs: func(log string) []string {
				return []string{"--session-end", "--conversation", "conv-7", "--min-age", "60", "--log", log}
			},
			wantOut: "{\"decision\":\"allow\"}\n",
		},
		{
			name:     "agy without conversation",
			payload:  `{"hookEventName":"Stop","fullyIdle":true}`,
			wantArgs: func(log string) []string { return []string{"--min-age", "60", "--log", log} },
			wantOut:  "{\"decision\":\"allow\"}\n",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			state := t.TempDir()
			var gotArgs []string
			var out bytes.Buffer
			deps := Deps{
				Reap: func(_ context.Context, args []string, _ cmdreap.Runner) int {
					gotArgs = append([]string(nil), args...)
					return 1 // non-zero return must still yield exit 0 and agy allow
				},
			}
			code := RunWith(context.Background(), guardutil.Env{
				Environ: []string{"XDG_STATE_HOME=" + state, "ZN_CHECKOUT=/repo"},
				Stdin:   strings.NewReader(tc.payload),
				Stdout:  &out,
			}, []string{"session-end"}, deps)
			if code != 0 {
				t.Fatalf("code = %d, want 0", code)
			}
			if out.String() != tc.wantOut {
				t.Errorf("stdout = %q, want %q", out.String(), tc.wantOut)
			}
			wantLog := filepath.Join(state, "z-nile", "reaped.log")
			if !slices.Equal(gotArgs, tc.wantArgs(wantLog)) {
				t.Errorf("reap args:\n got %v\nwant %v", gotArgs, tc.wantArgs(wantLog))
			}
		})
	}
}

func TestSessionEndLogPathAndFolder(t *testing.T) {
	t.Parallel()
	// 1. XDG_STATE_HOME set
	xdg := t.TempDir()
	var gotArgs []string
	deps := Deps{
		Reap: func(_ context.Context, args []string, _ cmdreap.Runner) int {
			gotArgs = append([]string(nil), args...)
			return 0
		},
	}
	code := RunWith(context.Background(), guardutil.Env{
		Environ: []string{"XDG_STATE_HOME=" + xdg, "HOME=/ignored"},
		Stdin:   strings.NewReader(`{"reason":"logout"}`),
	}, []string{"session-end"}, deps)
	if code != 0 {
		t.Fatalf("xdg code = %d", code)
	}
	wantXDG := filepath.Join(xdg, "z-nile", "reaped.log")
	if !slices.Contains(gotArgs, wantXDG) {
		t.Errorf("xdg log path missing %q in %v", wantXDG, gotArgs)
	}
	if st, err := os.Stat(filepath.Join(xdg, "z-nile")); err != nil || !st.IsDir() {
		t.Errorf("xdg z-nile folder not created: %v", err)
	}

	// 2. XDG_STATE_HOME unset -> $HOME/.local/state/z-nile/reaped.log
	home := t.TempDir()
	gotArgs = nil
	code = RunWith(context.Background(), guardutil.Env{
		Environ: []string{"HOME=" + home},
		Stdin:   strings.NewReader(`{"reason":"logout"}`),
	}, []string{"session-end"}, deps)
	if code != 0 {
		t.Fatalf("home code = %d", code)
	}
	wantHome := filepath.Join(home, ".local", "state", "z-nile", "reaped.log")
	if !slices.Contains(gotArgs, wantHome) {
		t.Errorf("home log path missing %q in %v", wantHome, gotArgs)
	}
	if st, err := os.Stat(filepath.Join(home, ".local", "state", "z-nile")); err != nil || !st.IsDir() {
		t.Errorf("home z-nile folder not created: %v", err)
	}
}

func TestSessionEndSkipsCallNothing(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		payload string
		wantOut string
	}{
		{"reason resume", `{"reason":"resume"}`, ""},
		{"terminationReason resume", `{"terminationReason":"resume"}`, ""},
		{"agy fullyIdle false", `{"hookEventName":"Stop","fullyIdle":false}`, "{\"decision\":\"allow\"}\n"},
		{"agy fullyIdle 0", `{"hookEventName":"Stop","fullyIdle":0}`, "{\"decision\":\"allow\"}\n"},
		{"agy fullyIdle empty", `{"hookEventName":"Stop","fullyIdle":""}`, "{\"decision\":\"allow\"}\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			state := filepath.Join(t.TempDir(), "state")
			called := false
			var out bytes.Buffer
			deps := Deps{
				Reap: func(_ context.Context, _ []string, _ cmdreap.Runner) int {
					called = true
					return 0
				},
			}
			code := RunWith(context.Background(), guardutil.Env{
				Environ: []string{"XDG_STATE_HOME=" + state},
				Stdin:   strings.NewReader(tc.payload),
				Stdout:  &out,
			}, []string{"session-end"}, deps)
			if code != 0 || called || out.String() != tc.wantOut {
				t.Fatalf("%s: code=%d called=%v out=%q", tc.name, code, called, out.String())
			}
			if _, err := os.Stat(state); !os.IsNotExist(err) {
				t.Errorf("%s: state folder was created: %v", tc.name, err)
			}
		})
	}
}

func TestSessionEndRepoDirPrecedence(t *testing.T) {
	t.Parallel()
	state := t.TempDir()
	var gotDir string
	deps := Deps{
		Reap: func(_ context.Context, _ []string, r cmdreap.Runner) int {
			gotDir = r.Dir
			return 0
		},
	}

	// 1. ZN_CHECKOUT wins over ZN_LAUNCHER_TOP and RelCwd
	RunWith(context.Background(), guardutil.Env{
		RelCwd:  "/from-cwd",
		Environ: []string{"XDG_STATE_HOME=" + state, "ZN_CHECKOUT=/from-checkout", "ZN_LAUNCHER_TOP=/from-launcher"},
		Stdin:   strings.NewReader(`{"reason":"other"}`),
	}, []string{"session-end"}, deps)
	if gotDir != "/from-checkout" {
		t.Errorf("ZN_CHECKOUT precedence: got %q, want /from-checkout", gotDir)
	}

	// 2. ZN_LAUNCHER_TOP wins over RelCwd when ZN_CHECKOUT unset
	RunWith(context.Background(), guardutil.Env{
		RelCwd:  "/from-cwd",
		Environ: []string{"XDG_STATE_HOME=" + state, "ZN_LAUNCHER_TOP=/from-launcher"},
		Stdin:   strings.NewReader(`{"reason":"other"}`),
	}, []string{"session-end"}, deps)
	if gotDir != "/from-launcher" {
		t.Errorf("ZN_LAUNCHER_TOP precedence: got %q, want /from-launcher", gotDir)
	}

	// 3. RelCwd when neither env var is set
	RunWith(context.Background(), guardutil.Env{
		RelCwd:  "/from-cwd",
		Environ: []string{"XDG_STATE_HOME=" + state},
		Stdin:   strings.NewReader(`{"reason":"other"}`),
	}, []string{"session-end"}, deps)
	if gotDir != "/from-cwd" {
		t.Errorf("RelCwd fallback: got %q, want /from-cwd", gotDir)
	}
}

func TestDefaultDepsReapIsTheReaper(t *testing.T) {
	t.Parallel()
	got := reflect.ValueOf(DefaultDeps().Reap).Pointer()
	want := reflect.ValueOf(cmdreap.Run).Pointer()
	if got != want {
		t.Fatalf("DefaultDeps().Reap pointer %#x != cmdreap.Run pointer %#x", got, want)
	}
}

func TestDefaultDepsResolvesToolsFromEnvPath(t *testing.T) {
	t.Parallel()
	root := realDir(t)
	fakeBin := filepath.Join(root, "fakebin")
	if err := os.MkdirAll(fakeBin, 0o755); err != nil {
		t.Fatal(err)
	}
	styluaLog := filepath.Join(root, "stylua.log")
	gitLog := filepath.Join(root, "git.log")

	if err := os.WriteFile(filepath.Join(fakeBin, "stylua"), []byte("#!/bin/sh\nprintf 'STYLUA:%s\\n' \"$*\" >> '"+styluaLog+"'\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fakeBin, "git"), []byte("#!/bin/sh\nprintf 'GIT:%s\\n' \"$*\" >> '"+gitLog+"'\nprintf '/fake/top\\n'\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Also verify $HOME/.rokit/bin takes priority on Lint's PATH over later PATH entries.
	fakeHome := filepath.Join(root, "home")
	rokitBin := filepath.Join(fakeHome, ".rokit", "bin")
	if err := os.MkdirAll(rokitBin, 0o755); err != nil {
		t.Fatal(err)
	}
	rokitLog := filepath.Join(root, "rokit.log")
	if err := os.WriteFile(filepath.Join(rokitBin, "selene"), []byte("#!/bin/sh\nprintf 'ROKIT:%s\\n' \"$*\" >> '"+rokitLog+"'\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	childEnv := []string{
		"HOME=" + fakeHome,
		"PATH=" + fakeBin + ":/bin:/usr/bin",
	}
	d := DefaultDeps()

	if _, code, err := d.Lint(context.Background(), root, childEnv, "stylua", "demo.luau"); err != nil || code != 0 {
		t.Fatalf("DefaultDeps().Lint(stylua) failed: code=%d err=%v", code, err)
	}
	b, err := os.ReadFile(styluaLog)
	if err != nil || !strings.Contains(string(b), "STYLUA:demo.luau") {
		t.Fatalf("recording stylua did not run from env PATH: %v %q", err, string(b))
	}

	if _, code, err := d.Lint(context.Background(), root, childEnv, "selene", "--quiet", "demo.luau"); err != nil || code != 0 {
		t.Fatalf("DefaultDeps().Lint(selene) failed: code=%d err=%v", code, err)
	}
	rb, err := os.ReadFile(rokitLog)
	if err != nil || !strings.Contains(string(rb), "ROKIT:--quiet demo.luau") {
		t.Fatalf("recording selene from $HOME/.rokit/bin did not run: %v %q", err, string(rb))
	}

	out, err := d.Git(context.Background(), root, childEnv, "rev-parse", "--show-toplevel")
	if err != nil || out != "/fake/top" {
		t.Fatalf("DefaultDeps().Git failed: out=%q err=%v", out, err)
	}
	gb, err := os.ReadFile(gitLog)
	if err != nil || !strings.Contains(string(gb), "rev-parse --show-toplevel") {
		t.Fatalf("recording git did not run from env PATH: %v %q", err, string(gb))
	}

	// Relative "." and empty PATH segments resolve against dir (not process cwd) and pass Args[0]=tool.
	workDir := filepath.Join(root, "work")
	relTools := filepath.Join(workDir, "tools")
	if err := os.MkdirAll(relTools, 0o755); err != nil {
		t.Fatal(err)
	}
	dotLog := filepath.Join(root, "dot.log")
	relLog := filepath.Join(root, "rel.log")
	if err := os.WriteFile(filepath.Join(workDir, "stylua"), []byte("#!/bin/sh\nprintf 'DOT:%s\\n' \"$*\" >> '"+dotLog+"'\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(relTools, "stylua"), []byte("#!/bin/sh\nprintf 'REL:%s\\n' \"$*\" >> '"+relLog+"'\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	dotEnv := []string{"HOME=" + filepath.Join(root, "no-rokit-home"), "PATH=.:/bin:/usr/bin"}
	if _, code, err := d.Lint(context.Background(), workDir, dotEnv, "stylua", "a.luau"); err != nil || code != 0 {
		t.Fatalf("Lint with PATH=.:... failed: code=%d err=%v", code, err)
	}
	if db, err := os.ReadFile(dotLog); err != nil || !strings.Contains(string(db), "DOT:a.luau") {
		t.Fatalf("PATH=. stylua did not run: %v %q", err, string(db))
	}

	// Empty leading segment (:/bin:/usr/bin) also resolves against dir.
	emptySegEnv := []string{"HOME=" + filepath.Join(root, "no-rokit-home"), "PATH=:/bin:/usr/bin"}
	if _, code, err := d.Lint(context.Background(), workDir, emptySegEnv, "stylua", "b.luau"); err != nil || code != 0 {
		t.Fatalf("Lint with empty leading PATH segment failed: code=%d err=%v", code, err)
	}
	if db, err := os.ReadFile(dotLog); err != nil || !strings.Contains(string(db), "DOT:b.luau") {
		t.Fatalf("empty PATH segment stylua did not run: %v %q", err, string(db))
	}

	// Relative segment "tools" resolves against dir, and duplicate PATH= entries honor the last override.
	dupEnv := []string{
		"HOME=" + filepath.Join(root, "no-rokit-home"),
		"PATH=/nonexistent-first:/bin:/usr/bin",
		"PATH=tools:/bin:/usr/bin",
	}
	if _, code, err := d.Lint(context.Background(), workDir, dupEnv, "stylua", "c.luau"); err != nil || code != 0 {
		t.Fatalf("Lint with relative + duplicate PATH failed: code=%d err=%v", code, err)
	}
	if rb, err := os.ReadFile(relLog); err != nil || !strings.Contains(string(rb), "REL:c.luau") {
		t.Fatalf("relative duplicate PATH stylua did not run: %v %q", err, string(rb))
	}
}

func TestPostEditRecordsDispatchViolations(t *testing.T) {
	t.Parallel()
	root := realDir(t)
	mainDir := filepath.Join(root, "main")
	wtDir := filepath.Join(mainDir, ".worktree", "R0010")
	stageDir := filepath.Join(mainDir, ".cache", "plumbing", "c0010")
	dispatchDir := filepath.Join(mainDir, ".cache", "dispatch", "c0010")
	homeCache := filepath.Join(mainDir, "z-nile", ".cache")
	for _, d := range []string{filepath.Join(mainDir, "demo", "src"), wtDir, stageDir, dispatchDir, homeCache} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(mainDir, "z-nile", "projects.toml"), []byte("[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, mainDir, "init", "-q", "-b", "main")
	runGit(t, mainDir, "add", "-A")
	runGit(t, mainDir, "commit", "-q", "-m", "seed")
	runGit(t, mainDir, "update-ref", "refs/remotes/origin/main", "HEAD")

	symLink := filepath.Join(homeCache, "escape")
	if err := os.Symlink(filepath.Join(mainDir, "demo", "src", "victim.txt"), symLink); err != nil {
		t.Fatal(err)
	}
	symMain := filepath.Join(root, "sym-main")
	if err := os.Symlink(mainDir, symMain); err != nil {
		t.Fatal(err)
	}
	mainLuau := filepath.Join(mainDir, "demo", "src", "bad.luau")
	if err := os.WriteFile(mainLuau, []byte("--!strict\nreturn 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	env := []string{
		"PATH=" + cleanTestPath(),
		"ZN_DISPATCH_HOME=" + filepath.Join(mainDir, ".cache", "dispatch"),
		"ZN_DISPATCH_DIR=" + dispatchDir,
		"ZN_STAGE_DIR=" + stageDir,
	}
	symEnv := []string{
		"PATH=" + cleanTestPath(),
		"ZN_DISPATCH_HOME=" + filepath.Join(symMain, ".cache", "dispatch"),
		"ZN_DISPATCH_DIR=" + dispatchDir,
		"ZN_STAGE_DIR=" + stageDir,
	}
	var lintCalled bool
	deps := Deps{
		Lint: func(_ context.Context, _ string, _ []string, _ string, _ ...string) (string, int, error) {
			lintCalled = true
			return "", 0, nil
		},
	}
	callWith := func(callEnv []string, relCwd, payload string) int {
		t.Helper()
		return RunWith(context.Background(), guardutil.Env{
			RelCwd:  relCwd,
			Environ: callEnv,
			Stdin:   strings.NewReader(payload),
		}, []string{"post-edit"}, deps)
	}
	call := func(relCwd, payload string) int {
		t.Helper()
		return callWith(env, relCwd, payload)
	}

	// Allowed: .cache, registered home .cache, own worktree (with RepoRoot="" and RelCwd in subdir), own stage, and symlinked main alias for own worktree.
	for _, payload := range []string{
		`{"tool_input":{"file_path":"` + filepath.Join(mainDir, ".cache", "ok.txt") + `"}}`,
		`{"tool_input":{"file_path":"` + filepath.Join(homeCache, "ok.txt") + `"}}`,
		`{"tool_input":{"file_path":"` + filepath.Join(wtDir, "ok.txt") + `"}}`,
		`{"tool_input":{"file_path":"` + filepath.Join(stageDir, "ok.txt") + `"}}`,
		`{"hookEventName":"PostToolUse","cwd":"` + wtDir + `","toolCall":{"args":{"TargetFile":"ok.luau"}}}`,
	} {
		if code := call(filepath.Join(wtDir, "sub"), payload); code != 0 {
			t.Fatalf("allowed payload exited %d: %s", code, payload)
		}
	}
	if code := callWith(symEnv, filepath.Join(symMain, ".worktree", "R0010", "sub"), `{"tool_input":{"file_path":"`+filepath.Join(symMain, ".worktree", "R0010", "ok.txt")+`"}}`); code != 0 {
		t.Fatalf("symlinked main own-worktree payload exited %d", code)
	}
	if _, err := os.Stat(filepath.Join(dispatchDir, dispatch.ViolationsFile)); !os.IsNotExist(err) {
		t.Fatalf("allowed edit recorded violation: %v", err)
	}

	// Forbidden: non-.luau edit in main, relative edit in main, symlink escape via home .cache,
	// sibling worktree edit, symlinked main alias targeting main, and .luau edit in main (lint still runs).
	for _, tc := range []struct {
		callEnv []string
		relCwd  string
		payload string
	}{
		{env, mainDir, `{"tool_input":{"file_path":"` + filepath.Join(mainDir, "demo", "src", "victim.txt") + `"}}`},
		{env, filepath.Join(mainDir, "demo"), `{"tool_input":{"file_path":"src/rel.txt"}}`},
		{env, wtDir, `{"tool_input":{"file_path":"` + symLink + `"}}`},
		{env, wtDir, `{"tool_input":{"file_path":"` + filepath.Join(mainDir, ".worktree", "OTHER", "x.txt") + `"}}`},
		{symEnv, wtDir, `{"tool_input":{"file_path":"` + filepath.Join(symMain, "demo", "src", "victim.txt") + `"}}`},
		{env, wtDir, `{"tool_input":{"file_path":"` + mainLuau + `"}}`},
	} {
		if code := callWith(tc.callEnv, tc.relCwd, tc.payload); code != 0 {
			t.Fatalf("forbidden payload exited %d (post-edit must not alter exit code): %s", code, tc.payload)
		}
	}
	if !lintCalled {
		t.Errorf("expected .luau lint to still run for forbidden main-checkout .luau edit")
	}
	raw, err := os.ReadFile(filepath.Join(dispatchDir, dispatch.ViolationsFile))
	if err != nil {
		t.Fatalf("read violations.jsonl: %v", err)
	}
	vs, err := dispatch.ParseViolations(string(raw))
	if err != nil {
		t.Fatalf("ParseViolations: %v", err)
	}
	if len(vs) != 6 {
		t.Fatalf("got %d violations, want 6:\n%s", len(vs), string(raw))
	}
	for i, v := range vs {
		if v.Source != "post-edit" {
			t.Errorf("vs[%d].Source = %q, want post-edit", i, v.Source)
		}
	}
}
