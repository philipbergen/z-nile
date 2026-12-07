--!strict
-- c0520 AC1: z-nile/go/internal/projects parses z-nile/projects.toml and resolves project roots and home paths
-- natively with exact parity to z-nile/engine/projects.luau and lune run z-nile/roots -- --projects.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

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
	}
end

local function runGoTest(godir: string, env: { [string]: string }, args: { string }): process.ExecResult
	local argv = { "-e", '$SIG{HUP} = "DEFAULT"; exec @ARGV', "go", "test" }
	for _, a in args do
		table.insert(argv, a)
	end
	return process.exec("perl", argv, { cwd = godir, env = env })
end

local ACCEPTANCE_GO = [==[
package projects_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"znile/internal/projects"
)

func TestC0520ProjectsParseAndResolution(t *testing.T) {
	if projects.File != "z-nile/projects.toml" {
		t.Fatalf("File = %q", projects.File)
	}
	if projects.Legacy != "tracker" {
		t.Fatalf("Legacy = %q", projects.Legacy)
	}
	if projects.RootTracker != ".trackers/__root__" {
		t.Fatalf("RootTracker = %q", projects.RootTracker)
	}

	// ShapeOK parity with z-nile/engine/projects.luau
	goodShapes := []string{".trackers/__root__", ".trackers/app", ".trackers/z-nile", "app/.tracker", "tracker"}
	for _, s := range goodShapes {
		if !projects.ShapeOK(s) {
			t.Errorf("ShapeOK(%q) = false, want true", s)
		}
	}
	badShapes := []string{
		".trackers/__other__",
		"__root__/.tracker",
		".trackers/__root__/x",
		".trackers/next",
		".trackers/watch-passed",
		".trackers/a--b",
		".trackers/A",
		"../tracker",
		"/tracker",
		"src",
	}
	for _, s := range badShapes {
		if projects.ShapeOK(s) {
			t.Errorf("ShapeOK(%q) = true, want false", s)
		}
	}

	// FolderOf parity
	if _, ok := projects.FolderOf(".trackers/__root__"); ok {
		t.Errorf("FolderOf(__root__) should be false")
	}
	if _, ok := projects.FolderOf("tracker"); ok {
		t.Errorf("FolderOf(tracker) should be false")
	}
	if f, ok := projects.FolderOf(".trackers/pickman"); !ok || f != "pickman" {
		t.Errorf("FolderOf(.trackers/pickman) = %q, %v", f, ok)
	}
	if f, ok := projects.FolderOf("pickman/.tracker"); !ok || f != "pickman" {
		t.Errorf("FolderOf(pickman/.tracker) = %q, %v", f, ok)
	}

	tomlText := `
# comment with "quotes"
retired = [
  "tracker",
  "oldproj/.tracker", # inline comment
]

[[project]]
name = "app"
root = ".trackers/__root__"

[[project]]
name = "pickman"
root = ".trackers/pickman"

[[project]]
name = "z-nile"
root = ".trackers/z-nile"
`
	reg, err := projects.Parse(tomlText)
	if err != nil {
		t.Fatalf("Parse valid TOML: %v", err)
	}
	wantRoots := []string{".trackers/__root__", ".trackers/pickman", ".trackers/z-nile"}
	if !reflect.DeepEqual(reg.Roots(), wantRoots) {
		t.Fatalf("Roots() = %v, want %v", reg.Roots(), wantRoots)
	}
	wantAll := []string{".trackers/__root__", ".trackers/pickman", ".trackers/z-nile", "tracker", "oldproj/.tracker"}
	if !reflect.DeepEqual(reg.AllRoots(), wantAll) {
		t.Fatalf("AllRoots() = %v, want %v", reg.AllRoots(), wantAll)
	}

	rp, ok := reg.RootProject()
	if !ok || rp.Name != "app" || rp.Home != "." || !projects.IsCatchAll(rp) {
		t.Fatalf("RootProject() = %+v, %v", rp, ok)
	}
	zn, ok := reg.Named("z-nile")
	if !ok || zn.Home != "z-nile" || projects.IsCatchAll(zn) {
		t.Fatalf("Named(z-nile) = %+v, %v", zn, ok)
	}
	if got := reg.HomeOf(".trackers/pickman/issues/f0010"); got != "pickman" {
		t.Errorf("HomeOf(pickman) = %q", got)
	}
	if got := reg.HomeOf(".trackers/__root__/issues/f0010"); got != "." {
		t.Errorf("HomeOf(__root__) = %q", got)
	}
	if got := reg.HomeOf("unregistered/file"); got != "." {
		t.Errorf("HomeOf(unregistered) = %q", got)
	}
	if got := reg.PromotedDir(".trackers/pickman", "f0010"); got != "pickman/tests/acceptance/f0010" {
		t.Errorf("PromotedDir(pickman) = %q", got)
	}
	if got := reg.PromotedDir(".trackers/__root__", "f0010"); got != "tests/acceptance/f0010" {
		t.Errorf("PromotedDir(__root__) = %q", got)
	}
	wantAcc := []string{"tests/acceptance", "pickman/tests/acceptance", "z-nile/tests/acceptance"}
	if !reflect.DeepEqual(reg.AcceptanceRoots(), wantAcc) {
		t.Errorf("AcceptanceRoots() = %v, want %v", reg.AcceptanceRoots(), wantAcc)
	}
	if r, rest, ok := projects.RootOf(".trackers/z-nile/issues/c0520", reg.Roots()); !ok || r != ".trackers/z-nile" || rest != "issues/c0520" {
		t.Errorf("RootOf = %q, %q, %v", r, rest, ok)
	}

	// InDir precedence parity
	inDirCases := []struct {
		dir  string
		want string
		ok   bool
	}{
		{"", "app", true},
		{".", "app", true},
		{"docs/guide", "app", true},
		{"z-nile-old", "app", true},
		{".trackers/__root__/issues/f0001", "app", true},
		{"pickman", "pickman", true},
		{"pickman/src", "pickman", true},
		{".trackers/pickman/issues/c0001", "pickman", true},
		{"z-nile/engine", "z-nile", true},
		{".trackers", "", false},
		{".trackers/other", "", false},
		{"tracker", "", false},
		{"tracker/issues", "", false},
		{"oldproj/.tracker/issues", "", false},
		{"oldproj/src", "app", true},
	}
	for _, tc := range inDirCases {
		got, ok := reg.InDir(tc.dir)
		if ok != tc.ok || (ok && got.Name != tc.want) {
			t.Errorf("InDir(%q) = (%q, %v), want (%q, %v)", tc.dir, got.Name, ok, tc.want, tc.ok)
		}
	}

	// No catch-all root project: root/unregistered dirs return ok=false
	noRootReg, err := projects.Parse("[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n")
	if err != nil {
		t.Fatalf("Parse no-root TOML: %v", err)
	}
	for _, dir := range []string{"", ".", "docs/guide"} {
		if got, ok := noRootReg.InDir(dir); ok {
			t.Errorf("no-root InDir(%q) = (%+v, true), want false", dir, got)
		}
	}

	// Positive literal single-quoted string case (no backslash escape interpretation)
	litReg, err := projects.Parse("retired = ['tracker']\n[[project]]\nname = 'app'\nroot = '.trackers/app'\n")
	if err != nil {
		t.Fatalf("Parse literal single-quoted TOML: %v", err)
	}
	if p, ok := litReg.Named("app"); !ok || p.Root != ".trackers/app" || p.Home != "app" {
		t.Fatalf("literal single-quoted Parse = %+v, %v", p, ok)
	}

	// Negative parse validation cases
	badTOMLs := []struct {
		name string
		text string
	}{
		{"empty", ""},
		{"unknown-top-key", "foo = \"bar\"\n[[project]]\nname = \"a\"\nroot = \".trackers/a\"\n"},
		{"unknown-project-key", "[[project]]\nname = \"a\"\nroot = \".trackers/a\"\nhome = \"a\"\n"},
		{"retired-after-project", "[[project]]\nname = \"a\"\nroot = \".trackers/a\"\nretired = [\"tracker\"]\n"},
		{"single-bracket-table", "[project]\nname = \"a\"\nroot = \".trackers/a\"\n"},
		{"dup-key-in-table", "[[project]]\nname = \"a\"\nname = \"a\"\nroot = \".trackers/a\"\n"},
		{"missing-root", "[[project]]\nname = \"a\"\n"},
		{"invalid-escape", "[[project]]\nname = \"a\\q\"\nroot = \".trackers/a\"\n"},
		{"trailing-token", "[[project]]\nname = \"a\" extra\nroot = \".trackers/a\"\n"},
		{"duplicate-name", "[[project]]\nname = \"a\"\nroot = \".trackers/a\"\n[[project]]\nname = \"a\"\nroot = \"a/.tracker\"\n"},
		{"two-dot-homes", "[[project]]\nname = \"a\"\nroot = \"tracker\"\n[[project]]\nname = \"b\"\nroot = \".trackers/__root__\"\n"},
		{"znile-catchall", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/__root__\"\n"},
		{"reserved-name", "[[project]]\nname = \"next\"\nroot = \".trackers/next\"\n"},
		{"root-and-retired", "retired = [\".trackers/a\"]\n[[project]]\nname = \"a\"\nroot = \".trackers/a\"\n"},
		{"dup-retired", "retired = [\"tracker\", \"tracker\"]\n[[project]]\nname = \"a\"\nroot = \".trackers/a\"\n"},
		{"invalid-name", "[[project]]\nname = \"Bad_Name\"\nroot = \".trackers/Bad_Name\"\n"},
		{"mismatched-root", "[[project]]\nname = \"a\"\nroot = \".trackers/b\"\n"},
		{"malformed-toml", "[[project]]\nname = \"unterminated\n"},
	}
	for _, tc := range badTOMLs {
		if _, err := projects.Parse(tc.text); err == nil {
			t.Errorf("Parse(%s) succeeded, want error", tc.name)
		}
	}
}

func TestC0520ProjectsLoadAndAt(t *testing.T) {
	// Live repo verification directly against z-nile/projects.toml, plus lune z-nile/roots parity while roots.luau exists
	repoTop := os.Getenv("C0520_REPO_TOP")
	if repoTop == "" {
		t.Fatal("missing C0520_REPO_TOP")
	}
	reg, err := projects.Load(repoTop)
	if err != nil {
		t.Fatalf("Load(repoTop): %v", err)
	}
	if len(reg.Projects) == 0 {
		t.Fatal("Load(repoTop) returned zero projects")
	}
	rawTOML, err := os.ReadFile(filepath.Join(repoTop, projects.File))
	if err != nil {
		t.Fatalf("read live %s: %v", projects.File, err)
	}
	// Verify every [[project]] block in z-nile/projects.toml matches reg.Projects in order
	if count := strings.Count(string(rawTOML), "[[project]]"); count != len(reg.Projects) {
		t.Fatalf("live project count = %d, [[project]] blocks = %d", len(reg.Projects), count)
	}
	if _, ok := reg.Named("z-nile"); !ok {
		t.Fatalf("live projects.toml missing z-nile project: %+v", reg.Projects)
	}
	for _, p := range reg.Projects {
		wantHome := p.Name
		if p.Root == projects.Legacy || p.Root == projects.RootTracker {
			wantHome = "."
		}
		if p.Home != wantHome {
			t.Fatalf("project %s Home = %q, want %q", p.Name, p.Home, wantHome)
		}
		if !strings.Contains(string(rawTOML), p.Root) {
			t.Fatalf("project %s root %q not found in live %s", p.Name, p.Root, projects.File)
		}
	}
	if wantLines := os.Getenv("C0520_ROOTS_PROJECTS"); wantLines != "" {
		var got []string
		for _, p := range reg.Projects {
			got = append(got, p.Name+"\t"+p.Home+"\t"+p.Root)
		}
		if strings.TrimSpace(strings.Join(got, "\n")) != strings.TrimSpace(wantLines) {
			t.Fatalf("Go Load parity mismatch:\ngot:\n%s\nwant:\n%s", strings.Join(got, "\n"), wantLines)
		}
	}

	// Missing file refuses
	emptyDir := t.TempDir()
	if _, err := projects.Load(emptyDir); err == nil {
		t.Fatal("Load(emptyDir) succeeded, want error")
	}

	// At(ctx, cwd, rev) reads committed z-nile/projects.toml, ignoring uncommitted working-tree edits
	repo := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	runGit("init", "-q", "-b", "main")
	if err := os.MkdirAll(filepath.Join(repo, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	committed := "[[project]]\nname = \"alpha\"\nroot = \".trackers/alpha\"\n"
	if err := os.WriteFile(filepath.Join(repo, projects.File), []byte(committed), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit("add", projects.File)
	runGit("-c", "user.name=c0520-test", "-c", "user.email=c0520-test@example.invalid", "commit", "-qm", "seed")
	// Mutate working tree only
	dirty := "[[project]]\nname = \"beta\"\nroot = \".trackers/beta\"\n"
	if err := os.WriteFile(filepath.Join(repo, projects.File), []byte(dirty), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	atReg, err := projects.At(ctx, repo, "HEAD")
	if err != nil {
		t.Fatalf("At(HEAD): %v", err)
	}
	if _, ok := atReg.Named("alpha"); !ok {
		t.Fatalf("At(HEAD) missing committed alpha: %+v", atReg)
	}
	if _, ok := atReg.Named("beta"); ok {
		t.Fatalf("At(HEAD) leaked uncommitted beta: %+v", atReg)
	}
}
]==]

return t.spec("c0520 AC1 Go internal/projects registry resolution", function(it)
	it(
		"z-nile/go/internal/projects passes its own unit tests and black-box parity suite against z-nile/engine/projects.luau and live z-nile/projects.toml",
		function()
			local top = checkout()
			local pkgSrc = `{top}/z-nile/go/internal/projects`
			t.expect(fs.isDir(pkgSrc)).toBe(true)

			-- Verify package has its own unit test file
			local hasOwnTest = false
			for _, name in fs.readDir(pkgSrc) do
				if string.match(name, "_test%.go$") then
					hasOwnTest = true
				end
			end
			t.expect(hasOwnTest).toBe(true)

			-- Capture reference output from lune run z-nile/roots -- --projects while roots.luau still exists
			local rootsProjects = ""
			if fs.isFile(`{top}/z-nile/roots.luau`) then
				local rootsOut = process.exec(
					"lune",
					{ "run", "z-nile/roots", "--", "--projects" },
					{ cwd = top }
				)
				t.expect(rootsOut.ok).toBe(true)
				rootsProjects = trim(rootsOut.stdout)
			end

			local home = fixture.physical(".") :: string
			local base = `{home}/.cache/c0520-projects`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)
			local godir = `{base}/go`
			local cp = process.exec("cp", { "-R", `{top}/z-nile/go`, godir })
			t.expect(cp.ok).toBe(true)

			local env = goEnv(base)
			-- 1. Run executor's own package unit tests
			local own = runGoTest(godir, env, { "-v", "-count=1", "./internal/projects" })
			if not own.ok then
				error(`own unit tests failed:\n{own.stdout}\n{own.stderr}`, 2)
			end
			t.expect(string.find(own.stdout, "--- PASS: Test", 1, true) ~= nil).toBe(true)
			t.expect(string.find(own.stdout .. own.stderr, "no tests to run", 1, true) == nil).toBe(true)

			-- 2. Inject and run sequestered black-box acceptance tests
			fs.writeFile(`{godir}/internal/projects/c0520_acceptance_test.go`, ACCEPTANCE_GO)
			env.C0520_REPO_TOP = top
			env.C0520_ROOTS_PROJECTS = rootsProjects
			local acc =
				runGoTest(godir, env, { "-v", "-count=1", "-run", "^TestC0520", "./internal/projects" })
			if not acc.ok then
				error(`acceptance tests failed:\n{acc.stdout}\n{acc.stderr}`, 2)
			end
			t.expect(
				string.find(acc.stdout, "--- PASS: TestC0520ProjectsParseAndResolution ", 1, true) ~= nil
			)
				.toBe(true)
			t.expect(string.find(acc.stdout, "--- PASS: TestC0520ProjectsLoadAndAt ", 1, true) ~= nil)
				.toBe(true)
		end
	)
end)
