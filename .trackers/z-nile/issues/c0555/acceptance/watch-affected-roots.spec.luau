--!strict
-- c0555 AC2: Go internal/watchmap, internal/cmd/watchcmd, internal/cmd/affected, internal/cmd/roots,
-- and internal/cmd/specs pass unit tests and black-box watch/selection/rewrite/roots/specs checks, and
-- deliveryutil/land delegate to the canonical packages (zz-arch Rule 5).
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local WATCHMAP_ACCEPTANCE_GO = [==[
package watchmap_test

import (
	"strings"
	"testing"

	"znile/internal/projects"
	"znile/internal/watchmap"
)

func TestC0555WatchmapAcceptance(t *testing.T) {
	if _, err := watchmap.Parse("b.luau\na.luau\n"); err == "" {
		t.Fatal("expected Parse error for out-of-order watch file")
	}
	if _, err := watchmap.Parse("a.luau\na.luau\n"); err == "" {
		t.Fatal("expected Parse error for duplicate watch entry")
	}
	if _, err := watchmap.Parse("../escape.luau\n"); err == "" {
		t.Fatal("expected Parse error for .. traversal")
	}
	paths, err := watchmap.Parse("a.luau\nb.luau\n")
	if err != "" || len(paths) != 2 {
		t.Fatalf("Parse valid: paths=%v err=%q", paths, err)
	}

	reg := projects.Registry{
		Projects: []projects.Project{
			{Name: "z-nile", Root: ".trackers/z-nile", Home: "z-nile"},
			{Name: "pickman", Root: ".trackers/pickman", Home: "pickman"},
		},
	}
	rules := watchmap.BuildRules(reg)
	ctx := watchmap.Context{
		Rules: rules,
		Watches: map[string][]string{
			"z-nile/tests/tooling/a.spec.luau": {"z-nile/engine/x.luau"},
		},
		Current: []string{".trackers/z-nile/issues/c0555/acceptance/a.spec.luau"},
	}
	got := watchmap.Affected(ctx, []string{"z-nile/tests/tooling/new.spec.luau"}, "")
	foundIso := false
	for _, s := range got {
		if s == watchmap.SpecIsolation {
			foundIso = true
		}
		if strings.HasPrefix(s, ".trackers/") {
			t.Fatalf("sequestered spec leaked without Own: %q", s)
		}
	}
	if !foundIso {
		t.Fatalf("expected SpecIsolation selected for non-sequestered spec change, got %v", got)
	}

	if _, all := watchmap.StaticProjects(rules, []string{"zn"}); !all {
		t.Fatal("expected zn to force ALL static projects")
	}
	list, all := watchmap.StaticProjects(rules, []string{"z-nile/go/go.mod"})
	if all || len(list) != 1 || list[0] != "z-nile" {
		t.Fatalf("expected [z-nile], got list=%v all=%v", list, all)
	}

	if watchmap.HardCPULimitOK(600, true, watchmap.SpecDefaultCPU) {
		t.Fatal("expected 600s hard CPU limit to fail floor 1200s")
	}
	if !watchmap.HardCPULimitOK(0, false, watchmap.SpecDefaultCPU) {
		t.Fatal("expected unlimited hard CPU limit to pass")
	}
	if msg := watchmap.StepKick(map[string]string{"ZN_DISPATCH": "1"}); !strings.Contains(msg, "dispatched step") {
		t.Fatalf("expected dispatched step kick refusal, got %q", msg)
	}

	// c0441 watchrewrite multi-command filter: <= totalCmds/2 keeps union; > totalCmds/2 filters to existing/referenced.
	engineFiles := map[string]bool{
		"z-nile/engine/cmd/work.luau": true,
		"z-nile/engine/cmd/idea.luau": true,
		"z-nile/engine/cmd/list.luau": true,
	}
	refs := watchmap.EngineRefs(`local x = "engine/cmd/work.luau"`, engineFiles)
	if len(refs) != 1 || refs[0] != "z-nile/engine/cmd/work.luau" {
		t.Fatalf("EngineRefs mismatch: %v", refs)
	}
	sources := []string{
		"z-nile/engine/cmd/work.luau",
		"z-nile/engine/cmd/idea.luau",
		"z-nile/engine/cmd/list.luau",
	}
	// 3 of 6 (<= half): keep full union.
	keptHalf := watchmap.FilterMultiCmdSources("z-nile/tests/tooling/foo.watch.txt", nil, sources, map[string]bool{"z-nile/engine/cmd/work.luau": true}, 6)
	if len(keptHalf) != 3 {
		t.Fatalf("<= half must keep union, got %v", keptHalf)
	}
	// 3 of 4 (> half): filter to allowed/existing only.
	keptOver := watchmap.FilterMultiCmdSources("z-nile/tests/tooling/foo.watch.txt", nil, sources, map[string]bool{"z-nile/engine/cmd/work.luau": true}, 4)
	if len(keptOver) != 1 || keptOver[0] != "z-nile/engine/cmd/work.luau" {
		t.Fatalf("> half must filter to allowedCmds, got %v", keptOver)
	}
	// watch.txt (acceptance) is exempt from filtering.
	keptAcc := watchmap.FilterMultiCmdSources("z-nile/tests/acceptance/c0001/watch.txt", nil, sources, nil, 4)
	if len(keptAcc) != 3 {
		t.Fatalf("acceptance watch.txt must keep union, got %v", keptAcc)
	}

	// watchmap.Again rerun vs handoff boundary.
	if !watchmap.Again(true, 1, 4, []int{10}, 500) {
		t.Fatal("expected Again=true when rerun requested with ample time")
	}
	if watchmap.Again(true, 1, 4, []int{100}, 200) {
		t.Fatal("expected Again=false (handoff) when left < longest+300")
	}
	if watchmap.Again(true, 4, 4, []int{10}, 2000) {
		t.Fatal("expected Again=false at maxRounds")
	}
}
]==]

local WATCHCMD_ACCEPTANCE_GO = [==[
package watchcmd_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/watchcmd"
	"znile/internal/watchmap"
)

func TestC0555WatchcmdAcceptance(t *testing.T) {
	if !watchcmd.IsOpenDefect(".trackers/z-nile/issues/d0010/d0010.md", "---\nstatus: new-a-b-c\n---\n") {
		t.Fatal("expected backlog new defect to be open")
	}
	if watchcmd.IsOpenDefect(".trackers/z-nile/issues/d0010/d0010.md", "---\nstatus: closed-a-b-c\n---\n") {
		t.Fatal("closed defect must not count as open")
	}

	// Contended watch-net lock writes rerun marker and prints already running.
	repo := t.TempDir()
	runGit := func(args ...string) {
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	runGit("init", "-q", "-b", "main")
	lockDir := filepath.Join(repo, ".cache", "watch-net")
	if err := os.MkdirAll(lockDir, 0o755); err != nil {
		t.Fatal(err)
	}
	start, ok := watchmap.StartOf(os.Getpid())
	if !ok || start == "" {
		t.Fatal("watchmap.StartOf(os.Getpid()) failed")
	}
	if err := os.WriteFile(filepath.Join(lockDir, "lock"), []byte(watchmap.LockText(os.Getpid(), start)), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	env := guardutil.Env{RepoRoot: repo, Environ: os.Environ(), Stdout: &out, Stderr: &errOut}
	if code := watchcmd.RunNet(context.Background(), env, nil); code != 0 {
		t.Fatalf("RunNet contended lock: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
	if !strings.Contains(out.String(), watchmap.Already) {
		t.Fatalf("expected %q, got %q", watchmap.Already, out.String())
	}
	if _, err := os.Stat(filepath.Join(lockDir, "rerun")); err != nil {
		t.Fatalf("expected rerun marker created on contended lock: %v", err)
	}
}
]==]

local ROOTS_AFFECTED_SPECS_ACCEPTANCE_GO = [==[
package specs_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/affected"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/roots"
	"znile/internal/cmd/specs"
)

func TestC0555RootsAffectedSpecsAcceptance(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "z-nile", "tests", "tooling"), 0o755); err != nil {
		t.Fatal(err)
	}
	toml := "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"
	if err := os.WriteFile(filepath.Join(dir, "z-nile", "projects.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "z-nile", "tests", "tooling", "a.spec.luau"), []byte("--!strict\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "z-nile", "tests", "tooling", "a.watch.txt"), []byte("z-nile/projects.toml\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// roots works even with non-root RelCwd (F6).
	var out, errOut bytes.Buffer
	env := guardutil.Env{RepoRoot: dir, RelCwd: "z-nile", Stdout: &out, Stderr: &errOut}
	if code := roots.Run(context.Background(), env, []string{"--projects"}); code != 0 {
		t.Fatalf("roots --projects failed (%d): %s", code, errOut.String())
	}
	if strings.TrimSpace(out.String()) != "z-nile\tz-nile\t.trackers/z-nile" {
		t.Fatalf("unexpected --projects output: %q", out.String())
	}
	out.Reset()
	errOut.Reset()
	if code := roots.Run(context.Background(), env, []string{"--luau-dirs", "no-such-project"}); code != 2 {
		t.Fatalf("expected exit 2 on unknown project, got %d (err=%q)", code, errOut.String())
	}

	// affected works from non-root RelCwd and refuses trailing value-less flags with exit 2 (no panic, F6).
	out.Reset()
	errOut.Reset()
	if code := affected.Run(context.Background(), env, []string{"z-nile/projects.toml"}); code != 0 || !strings.Contains(out.String(), "z-nile/tests/tooling/a.spec.luau") {
		t.Fatalf("affected from RelCwd=z-nile: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
	for _, flag := range []string{"--base", "--touches", "--project"} {
		out.Reset()
		errOut.Reset()
		if code := affected.Run(context.Background(), env, []string{flag}); code != 2 {
			t.Fatalf("affected trailing %s: expected exit 2, got %d (err=%q)", flag, code, errOut.String())
		}
	}

	// specs ValidRecord rejects malformed/mismatched untrusted JSON and accepts valid records (F3).
	if _, ok := specs.ValidRecord(map[string]any{"file": "other.spec.luau", "loaded": true, "cases": []any{}}, "a.spec.luau"); ok {
		t.Fatal("ValidRecord must reject mismatched file")
	}
	if _, ok := specs.ValidRecord(map[string]any{"file": "a.spec.luau", "loaded": "yes", "cases": []any{}}, "a.spec.luau"); ok {
		t.Fatal("ValidRecord must reject non-bool loaded")
	}
	rec, ok := specs.ValidRecord(map[string]any{
		"file":   "a.spec.luau",
		"loaded": true,
		"cases":  []any{map[string]any{"name": "works", "ok": true}},
	}, "a.spec.luau")
	if !ok || rec == nil || len(rec.Cases) != 1 || rec.Cases[0].Name != "works" || !rec.Cases[0].OK {
		t.Fatalf("ValidRecord rejected valid record: %+v %v", rec, ok)
	}

	// specs run refuses trailing value-less flags with exit 2 (F6).
	for _, args := range [][]string{{"run", "--project"}, {"run", "--project", "z-nile", "--out"}} {
		out.Reset()
		errOut.Reset()
		if code := specs.Run(context.Background(), env, args); code != 2 {
			t.Fatalf("specs %v: expected exit 2, got %d (err=%q)", args, code, errOut.String())
		}
	}

	// specs run end-to-end with fake lune on PATH: exit 0 merges --out (caller-relative) & removes temp file,
	// exit 1 does not write --out, exit 75 passes through without "results file missing" (F4).
	if err := os.MkdirAll(filepath.Join(dir, "z-nile", "tests"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "z-nile", "tests", "run.luau"), []byte("-- fake\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	binDir := filepath.Join(t.TempDir(), "fakebin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	fakeLune := filepath.Join(binDir, "lune")
	luneScript := "#!/bin/sh\n" +
		"case \"$FAKE_LUNE_MODE\" in\n" +
		"  ok)\n" +
		"    printf '%s\\n' '{\"files\":[{\"file\":\"tests/tooling/a.spec.luau\",\"loaded\":true,\"cases\":[{\"name\":\"works\",\"ok\":true}]}]}' > \"$PICKMAN_RESULTS\"\n" +
		"    exit 0\n" +
		"    ;;\n" +
		"  fail)\n" +
		"    printf '%s\\n' '{\"files\":[{\"file\":\"tests/tooling/a.spec.luau\",\"loaded\":true,\"cases\":[{\"name\":\"works\",\"ok\":false}]}]}' > \"$PICKMAN_RESULTS\"\n" +
		"    exit 1\n" +
		"    ;;\n" +
		"  lock75)\n" +
		"    exit 75\n" +
		"    ;;\n" +
		"esac\n" +
		"exit 1\n"
	if err := os.WriteFile(fakeLune, []byte(luneScript), 0o755); err != nil {
		t.Fatal(err)
	}
	basePath := os.Getenv("PATH")
	if basePath == "" {
		basePath = "/usr/bin:/bin"
	}
	runWithMode := func(mode string, args []string) (int, string, string) {
		out.Reset()
		errOut.Reset()
		specEnv := env
		var cleanEnv []string
		for _, kv := range os.Environ() {
			if strings.HasPrefix(kv, "PATH=") || strings.HasPrefix(kv, "FAKE_LUNE_MODE=") {
				continue
			}
			cleanEnv = append(cleanEnv, kv)
		}
		specEnv.Environ = append(cleanEnv, "PATH="+binDir+":"+basePath, "FAKE_LUNE_MODE="+mode)
		code := specs.Run(context.Background(), specEnv, args)
		return code, out.String(), errOut.String()
	}

	code, stdoutText, stderrText := runWithMode("ok", []string{"run", "--project", "z-nile", "--out", "results.txt", "--", "tests/tooling/a.spec.luau"})
	if code != 0 {
		t.Fatalf("specs run ok: expected exit 0, got %d (out=%q err=%q)", code, stdoutText, stderrText)
	}
	resPath := filepath.Join(dir, "z-nile", "results.txt")
	resBytes, err := os.ReadFile(resPath)
	if err != nil {
		t.Fatalf("specs run ok did not write caller-relative %s: %v", resPath, err)
	}
	if !strings.Contains(string(resBytes), "z-nile/tests/tooling/a.spec.luau") || !strings.Contains(string(resBytes), "works") {
		t.Fatalf("specs run ok results.txt missing expected spec/case: %q", string(resBytes))
	}
	if leftovers, _ := filepath.Glob(filepath.Join(dir, "z-nile", ".cache", "spec-results-*.json")); len(leftovers) != 0 {
		t.Fatalf("specs run ok left temp PICKMAN_RESULTS behind: %v", leftovers)
	}

	code, _, _ = runWithMode("fail", []string{"run", "--project", "z-nile", "--out", "fail-results.txt", "--", "tests/tooling/a.spec.luau"})
	if code != 1 {
		t.Fatalf("specs run fail: expected exit 1, got %d", code)
	}
	if _, err := os.Stat(filepath.Join(dir, "z-nile", "fail-results.txt")); !os.IsNotExist(err) {
		t.Fatalf("specs run fail must not write fail-results.txt, stat err=%v", err)
	}

	code, stdoutText, stderrText = runWithMode("lock75", []string{"run", "--project", "z-nile", "--", "tests/tooling/a.spec.luau"})
	if code != 75 {
		t.Fatalf("specs run lock75: expected exit 75, got %d (out=%q err=%q)", code, stdoutText, stderrText)
	}
	if strings.Contains(stdoutText, "results file missing") || strings.Contains(stderrText, "results file missing") {
		t.Fatalf("specs run lock75 must not print 'results file missing': out=%q err=%q", stdoutText, stderrText)
	}
}
]==]

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

local function checkout(): string
	return trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
end

local function goEnv(base: string): { [string]: string }
	local home = `{base}/home`
	local tmp = `{base}/tmp`
	fs.writeDir(home)
	fs.writeDir(tmp)
	return {
		HOME = home,
		TMPDIR = tmp,
		GOTMPDIR = tmp,
		GOCACHE = `{base}/go-build`,
		GOPATH = `{base}/gopath`,
		GOFLAGS = "-modcacherw",
		GOTOOLCHAIN = "local",
		GOTELEMETRY = "off",
		GIT_OPTIONAL_LOCKS = "0",
		ZN_MEASURED = "1",
		ZN_LIVE = "off",
	}
end

return t.spec("c0555 AC2: Go watchmap, watchcmd, affected, roots, and specs packages", function(it)
	it(
		"Go watchmap, watchcmd, affected, roots, and specs packages pass unit tests and black-box watch/selection/roots checks",
		function()
			local here = checkout()
			local base = `{fixture.physical(".")}/.cache/c0555-watch-select`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)
			local godir = `{base}/go`
			local cp = process.exec("cp", { "-R", `{here}/z-nile/go`, godir })
			t.expect(cp.ok).toBe(true)

			for _, pkg in
				{
					"internal/watchmap",
					"internal/cmd/watchcmd",
					"internal/cmd/affected",
					"internal/cmd/roots",
					"internal/cmd/specs",
				}
			do
				t.expect(fs.isDir(`{godir}/{pkg}`)).toBe(true)
			end

			fs.writeFile(`{godir}/internal/watchmap/c0555_acceptance_test.go`, WATCHMAP_ACCEPTANCE_GO)
			fs.writeFile(`{godir}/internal/cmd/watchcmd/c0555_acceptance_test.go`, WATCHCMD_ACCEPTANCE_GO)
			fs.writeFile(
				`{godir}/internal/cmd/specs/c0555_acceptance_test.go`,
				ROOTS_AFFECTED_SPECS_ACCEPTANCE_GO
			)

			local env = goEnv(base)
			local r = process.exec("go", {
				"test",
				"-count=1",
				"./internal/watchmap",
				"./internal/cmd/watchcmd",
				"./internal/cmd/affected",
				"./internal/cmd/roots",
				"./internal/cmd/specs",
				"./internal/cmd/deliveryutil",
				"./internal/cmd/land",
			}, { cwd = godir, env = env })
			if not r.ok then
				error(`go test AC2 failed ({r.code}):\n{r.stdout}\n{r.stderr}`, 0)
			end
			t.expect(string.find(r.stdout, "FAIL", 1, true) == nil).toBe(true)
			t.expect(string.find(r.stdout, "ok", 1, true) ~= nil).toBe(true)
		end
	)
end)
