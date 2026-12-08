--!strict
-- c0554 AC1: z-nile/go/internal/cmd/idutil, internal/cmd/renumber, and internal/cmd/migrate
-- pass their own Go unit tests plus an embedded black-box Go acceptance suite verifying ID
-- planning/rewriting, single-pass non-chaining, RewritePaths, RewritesIDs, ResealRework,
-- renumber (by-ID, by-dir, done/ refusal, prefix refusal), and migrate (legacy doc conversion,
-- empty-slug fill, missing-frontmatter and ambiguity handling).
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local ACCEPTANCE_GO = [==[
package idutil_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/idutil"
	"znile/internal/cmd/migrate"
	"znile/internal/cmd/renumber"
)

func TestC0554IdUtilRenumberMigrate(t *testing.T) {
	t.Run("R2_Plan_Rewrite_RewritePaths_RewritesIDs", func(t *testing.T) {
		m := idutil.Plan([]string{"f0001", "c0001", "f0002", "c0010", "d0500", "R0280", "R0020"})
		want := map[string]string{
			"c0001": "c0001",
			"f0001": "f0002",
			"f0002": "f0003",
			"c0010": "c0004",
			"d0500": "d0005",
			"R0020": "R0001",
			"R0280": "R0002",
		}
		for old, exp := range want {
			if m[old] != exp {
				t.Errorf("Plan[%s] = %q, want %q", old, m[old], exp)
			}
		}

		// Single-pass rewrite must not chain f0001->f0002->f0003 and must leave c00100 alone.
		got := idutil.Rewrite("f0001 and f0002 and c0010 and c00100 and R0280", m)
		if got != "f0002 and f0003 and c0004 and c00100 and R0002" {
			t.Errorf("Rewrite = %q", got)
		}

		// RewritePaths rewrites token-start tests/acceptance/<id> and <home>/tests/acceptance/<id> only.
		ta := "tests/" + "acceptance/"
		in := ta + "c0010/x.spec.luau pickman/" + ta + "c0010/y.spec.luau $PWD/" + ta + "c0010/z.spec.luau {dir}/" + ta + "c0010/w.spec.luau " + ta + "c00100/v.spec.luau"
		out := idutil.RewritePaths(in, m, []string{"pickman", "z-nile"})
		expPaths := ta + "c0004/x.spec.luau pickman/" + ta + "c0004/y.spec.luau $PWD/" + ta + "c0010/z.spec.luau {dir}/" + ta + "c0010/w.spec.luau " + ta + "c00100/v.spec.luau"
		if out != expPaths {
			t.Errorf("RewritePaths:\n got: %q\nwant: %q", out, expPaths)
		}

		roots := []string{".trackers/z-nile", ".trackers/pickman"}
		homes := []string{"z-nile", "pickman"}
		if !idutil.RewritesIDs(".trackers/z-nile/issues/c0010/c0010.md", roots, homes) {
			t.Error("expected project root .md to rewrite IDs")
		}
		if !idutil.RewritesIDs("pickman/game-design.md", roots, homes) || !idutil.RewritesIDs("pickman/architecture.md", roots, homes) {
			t.Error("expected <home>/{architecture,game-design}.md to rewrite IDs")
		}
		if idutil.RewritesIDs("z-nile/templates/issue/doc.md", roots, homes) {
			t.Error("templates must not rewrite IDs")
		}
	})

	t.Run("R3_ResealRework_updates_idea_design_only", func(t *testing.T) {
		oldH := strings.Repeat("a", 64)
		newH := strings.Repeat("b", 64)
		codePatch := "patch " + strings.Repeat("c", 40)
		reworkText := "# rework\n\n## W1 (design, 2026-12-07T00:00:00Z)\n- guess: none\n- rejected: " + oldH + "\n- owner: fix it\n\n## W2 (code, 2026-12-07T01:00:00Z)\n- guess: none\n- rejected: " + codePatch + "\n- owner: code rework\n"
		out, ok := idutil.ResealRework(reworkText, oldH, newH)
		if !ok {
			t.Fatalf("ResealRework failed: ok=%v out=%q", ok, out)
		}
		parts := strings.Split(out, "## W2 (code,")
		if len(parts) != 2 {
			t.Fatalf("missing W2 section in ResealRework output: %q", out)
		}
		if !strings.Contains(parts[0], newH) || strings.Contains(parts[0], oldH) {
			t.Errorf("W1 design entry was not resealed: %q", parts[0])
		}
		if !strings.Contains(parts[1], codePatch) || strings.Contains(parts[1], newH) {
			t.Errorf("W2 code entry must not be resealed: %q", parts[1])
		}
		if _, ok2 := idutil.ResealRework(reworkText, oldH, "not-hex"); ok2 {
			t.Error("ResealRework must reject non-64-hex newHash")
		}
	})

	t.Run("R4_Renumber_refuses_prefix_mismatch_and_done_dir", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(dir, "z-nile"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "z-nile", "projects.toml"), []byte("[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		doneDir := filepath.Join(dir, ".trackers", "z-nile", "issues", "done", "c0010")
		if err := os.MkdirAll(doneDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(doneDir, "c0010.md"), []byte("---\nid: c0010\ntitle: Done\nslug: done\n---\n\nbody\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		var out, errOut bytes.Buffer
		env := guardutil.Env{RepoRoot: dir, Environ: []string{"PICKMAN_PUBLISH=0", "ZN_LIVE=off"}, Stdout: &out, Stderr: &errOut}
		code := renumber.Run(context.Background(), env, []string{".trackers/z-nile/issues/done/c0010", "c0020"}, renumber.Deps{})
		if code == 0 || !strings.Contains(errOut.String(), "is done") {
			t.Errorf("expected done/ refusal, got code=%d stderr=%q", code, errOut.String())
		}

		out.Reset()
		errOut.Reset()
		code = renumber.Run(context.Background(), env, []string{"c0010", "f0020"}, renumber.Deps{})
		if code == 0 || !strings.Contains(errOut.String(), "same type prefix") {
			t.Errorf("expected prefix mismatch refusal, got code=%d stderr=%q", code, errOut.String())
		}

		for _, badNew := range []string{"c99", "c00100"} {
			out.Reset()
			errOut.Reset()
			code = renumber.Run(context.Background(), env, []string{"c0010", badNew}, renumber.Deps{})
			if code == 0 || !strings.Contains(errOut.String(), "not a tracker id:") {
				t.Errorf("expected malformed 4-digit ID refusal for %s, got code=%d stderr=%q", badNew, code, errOut.String())
			}
		}
	})

	t.Run("R7_Migrate_converts_valid_and_reports_odd", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(dir, "z-nile"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "z-nile", "projects.toml"), []byte("[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		mk := func(rel, body string) {
			full := filepath.Join(dir, rel)
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		mk(".trackers/z-nile/issues/c0010/c0010"+"-bare.md", "no frontmatter here\n")
		mk(".trackers/z-nile/issues/c0020/c0020"+"-filled.md", "---\nid: c0020\ntitle: Filled\nslug:\n---\n\nbody\n")
		mk(".trackers/z-nile/issues/c0030/c0030.md", "---\nid: c0030\ntitle: Current\nslug: current\n---\n\nbody\n")
		mk(".trackers/z-nile/issues/c0030/c0030"+"-dup.md", "---\nid: c0030\ntitle: Dup\n---\n\nbody\n")
		mk(".trackers/z-nile/issues/c0040/c0040"+"-ignored.md", "---\nid: c0040\ntitle: Keep\nslug: keepme\n---\n\nbody\n")

		var out, errOut bytes.Buffer
		env := guardutil.Env{RepoRoot: dir, Environ: []string{"ZN_LIVE=off"}, Stdout: &out, Stderr: &errOut}
		code := migrate.Run(context.Background(), env, nil, migrate.Deps{})
		if code != 1 || !strings.Contains(errOut.String(), "no frontmatter") || !strings.Contains(errOut.String(), "ambiguous documents") {
			t.Errorf("migrate odd docs: code=%d stderr=%q", code, errOut.String())
		}
		converted, err := os.ReadFile(filepath.Join(dir, ".trackers", "z-nile", "issues", "c0020", "c0020.md"))
		if err != nil || !strings.Contains(string(converted), "slug: filled\n") {
			t.Errorf("c0020 not migrated properly: err=%v body=%q", err, string(converted))
		}
		kept, err := os.ReadFile(filepath.Join(dir, ".trackers", "z-nile", "issues", "c0040", "c0040.md"))
		if err != nil || !strings.Contains(string(kept), "slug: keepme\n") {
			t.Errorf("c0040 non-empty slug not preserved: err=%v body=%q", err, string(kept))
		}
		if _, err := os.Stat(filepath.Join(dir, ".trackers", "z-nile", "issues", "c0030", "c0030"+"-dup.md")); err != nil {
			t.Errorf("ambiguous legacy file should remain untouched: %v", err)
		}
	})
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

local function freshDir(rel: string): string
	if fs.isDir(rel) then
		fs.removeDir(rel)
	end
	fs.writeDir(rel)
	return fixture.physical(rel) or error(`missing dir {rel}`)
end

return t.spec("c0554 idutil-renumber-migrate", function(it)
	it(
		"z-nile/go/internal/cmd/idutil, renumber, and migrate pass unit tests and black-box ID-rewriting, KeepRecords, renumber, and legacy-migration checks",
		function()
			local top = checkout()
			local goDir = `{top}/z-nile/go`
			local base = freshDir(".cache/c0554-idutil")
			local env = goEnv(base)

			for _, pkg in { "idutil", "renumber", "migrate" } do
				t.assert(fs.isDir(`{goDir}/internal/cmd/{pkg}`), `missing z-nile/go/internal/cmd/{pkg}`)
			end

			local unitRes = process.exec("go", {
				"test",
				"-count=1",
				"./internal/cmd/idutil",
				"./internal/cmd/renumber",
				"./internal/cmd/migrate",
			}, { cwd = goDir, env = env })
			t.assert(
				unitRes.ok,
				`go test idutil/renumber/migrate failed:\n{unitRes.stdout}\n{unitRes.stderr}`
			)

			local scratchGo = `{base}/go`
			local cpRes = process.exec("cp", { "-R", goDir, scratchGo })
			t.assert(cpRes.ok, `cp z-nile/go failed: {cpRes.stderr}`)
			fs.writeFile(`{scratchGo}/internal/cmd/idutil/c0554_acceptance_test.go`, ACCEPTANCE_GO)

			local accRes = process.exec("go", {
				"test",
				"-v",
				"-count=1",
				"-run",
				"^TestC0554IdUtilRenumberMigrate$",
				"./internal/cmd/idutil",
			}, { cwd = scratchGo, env = env })
			t.assert(accRes.ok, `TestC0554IdUtilRenumberMigrate failed:\n{accRes.stdout}\n{accRes.stderr}`)
		end
	)
end)
