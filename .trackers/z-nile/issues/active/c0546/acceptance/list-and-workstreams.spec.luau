--!strict
-- c0546 AC2: z-nile/go/internal/cmd/query implements list, tributaries, item-codes audit, and workstreams
-- with exact Luau CLI parity.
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

local LIST_WS_ACCEPTANCE_GO = [==[
package query_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/query"
)

func writeFileLW(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func runQueryLW(dir string, env []string, name string, args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code, handled := query.Run(context.Background(), name, args, query.Options{
		Dir:    dir,
		Env:    env,
		Stdout: &out,
		Stderr: &errOut,
	})
	if !handled {
		return -1, out.String(), errOut.String()
	}
	return code, out.String(), errOut.String()
}

func TestC0546ListTributariesAndWorkstreams(t *testing.T) {
	// Pure tributaries parser refusals
	if _, err := query.ParseTributaries("[[tributary]]\nname = \"a\"\nunits = [\"c0010\"]\n"); err == nil || !strings.Contains(err.Error(), "units key") {
		t.Fatalf("ParseTributaries units key err = %v", err)
	}
	if _, err := query.ParseTributaries("other = 1\n"); err == nil || !strings.Contains(err.Error(), "unknown key other") {
		t.Fatalf("ParseTributaries unknown key err = %v", err)
	}
	if got := query.TributaryThemesOf("unsorted", []string{"alpha", "beta", "alpha"}); strings.Join(got, ",") != "alpha,beta" {
		t.Fatalf("TributaryThemesOf = %v", got)
	}
	if !query.PathOverlaps("a/b", "a/b/c") || query.PathOverlaps("a/b", "a/bc") {
		t.Fatal("PathOverlaps failed whole-component boundary check")
	}

	dir := t.TempDir()
	physDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	writeFileLW(t, filepath.Join(physDir, "z-nile", "projects.toml"),
		"retired = []\n\n[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFileLW(t, filepath.Join(physDir, ".trackers", "z-nile", "tributaries.toml"),
		"[[tributary]]\nname = \"omarchy\"\npurpose = \"Go port\"\n\n[[tributary]]\nname = \"gate\"\npurpose = \"Gate work\"\n")
	// Raft with tributary omarchy containing member with tributary gate -> multi-theme
	writeFileLW(t, filepath.Join(physDir, ".trackers", "z-nile", "rafts", "R0010", "R0010.md"),
		"---\nid: R0010\ntype: chore\ntitle: Main raft\nslug: main-raft\nissues: [c0010, c0020, c0030]\ntributary: omarchy\ndesign: ready\nstatus: prepared-amber-otter-lynx\n---\n\n# R0010\n")
	writeFileLW(t, filepath.Join(physDir, ".trackers", "z-nile", "rafts", "retired", "R0005", "R0005.md"),
		"---\nid: R0005\ntype: chore\ntitle: Old raft\nslug: old-raft\nissues: []\nretired: R0010\n---\n\n# R0005\n")
	writeFileLW(t, filepath.Join(physDir, ".trackers", "z-nile", "issues", "c0010", "c0010.md"),
		"---\nid: c0010\ntype: chore\ntitle: First task\nslug: first-task\nraft: R0010\ndepends_on: []\ntributary: gate\ndesign: ready\n---\n\n# c0010\n\n### Touched modules\n- `z-nile/a`\n\n## Acceptance criteria\n")
	writeFileLW(t, filepath.Join(physDir, ".trackers", "z-nile", "issues", "c0020", "c0020.md"),
		"---\nid: c0020\ntype: chore\ntitle: Second parallel\nslug: second-parallel\nraft: R0010\ndepends_on: []\ndesign: ready\n---\n\n# c0020\n\n### Touched modules\n- `z-nile/b`\n\n## Acceptance criteria\n")
	writeFileLW(t, filepath.Join(physDir, ".trackers", "z-nile", "issues", "c0030", "c0030.md"),
		"---\nid: c0030\ntype: chore\ntitle: Third overlap\nslug: third-overlap\nraft: R0010\ndepends_on: [c0010]\ndesign: ready\n---\n\n# c0030\n\n### Touched modules\n- `z-nile/a/sub.go`\n\n## Acceptance criteria\n")
	writeFileLW(t, filepath.Join(physDir, ".trackers", "z-nile", "issues", "c0040", "c0040.md"),
		"---\nid: c0040\ntype: chore\ntitle: Closed task\nslug: closed-task\nraft:\ndepends_on: []\nstatus: closed-amber-otter-lynx\nwont_do: superseded by R0010\n---\n\n# c0040\n")
	// Shared number f0010 with c0010 (different project pickman)
	writeFileLW(t, filepath.Join(physDir, ".trackers", "pickman", "issues", "done", "f0010", "f0010.md"),
		"---\nid: f0010\ntype: feature\ntitle: Done game item\nslug: done-game-item\nraft:\ndepends_on: []\n---\n\n# f0010\n")

	// Default list hides closed, shows retired, warns on shared number 0010
	code, out, errOut := runQueryLW(physDir, nil, "list")
	if code != 0 {
		t.Fatalf("list exit %d: %s", code, errOut)
	}
	if strings.Contains(out, "c0040") || !strings.Contains(out, "R0005  retired") || !strings.Contains(out, "R0010  backlog") {
		t.Fatalf("unexpected default list:\n%s", out)
	}
	if !strings.Contains(errOut, "warning: number 0010 is used by c0010, f0010") {
		t.Fatalf("missing shared-number warning: %q", errOut)
	}

	// list closed shows reason
	code, out, _ = runQueryLW(physDir, nil, "list", "closed")
	if code != 0 || !strings.Contains(out, "c0040  closed") || !strings.Contains(out, "(won't do: superseded by R0010)") {
		t.Fatalf("list closed = (%d, %q)", code, out)
	}

	// list tributary gate shows R0010 via member c0010's tributary, excludes c0010 itself (belongs to live raft)
	code, out, _ = runQueryLW(physDir, nil, "list", "gate", "backlog")
	if code != 0 || !strings.Contains(out, "R0010") || strings.Contains(out, "c0010") {
		t.Fatalf("list gate backlog = (%d, %q)", code, out)
	}

	// list earlier-work finds done f0010 with no tributary
	code, out, _ = runQueryLW(physDir, nil, "list", "earlier-work")
	if code != 0 || !strings.Contains(out, "f0010") || strings.Contains(out, "R0010") {
		t.Fatalf("list earlier-work = (%d, %q)", code, out)
	}

	// list --project pickman filters to pickman only
	code, out, _ = runQueryLW(physDir, nil, "list", "--project", "pickman")
	if code != 0 || !strings.Contains(out, "f0010") || strings.Contains(out, "R0010") {
		t.Fatalf("list --project pickman = (%d, %q)", code, out)
	}

	// workstreams: c0010 + c0020 in wave 1 (parallel: yes), c0030 in wave 2 after c0010 (depends_on)
	code, out, errOut = runQueryLW(physDir, nil, "workstreams", "R0010")
	if code != 0 || errOut != "" {
		t.Fatalf("workstreams R0010 = (%d, %q, %q)", code, out, errOut)
	}
	if !strings.Contains(out, "raft R0010: 3 issues") ||
		!strings.Contains(out, "c0010 wave 1") ||
		!strings.Contains(out, "c0020 wave 1") ||
		!strings.Contains(out, "c0030 wave 2 after c0010 (depends_on)") ||
		!strings.Contains(out, "parallel: yes (wave 1: c0010 c0020)") {
		t.Fatalf("unexpected workstreams:\n%s", out)
	}

	// workstreams on non-raft fails cleanly
	if c, _, e := runQueryLW(physDir, nil, "workstreams", "c0010"); c != 1 || strings.TrimSpace(e) != "c0010 is not a raft" {
		t.Fatalf("workstreams issue = (%d, %q)", c, e)
	}

	// Valid-slug issue with blank line in frontmatter still lists cleanly, warns on shared number, and exits 0
	writeFileLW(t, filepath.Join(physDir, ".trackers", "z-nile", "issues", "c0010", "c0010.md"),
		"---\nid: c0010\n\ntype: chore\ntitle: First task\nslug: first-task\nraft: R0010\ndepends_on: []\ntributary: gate\ndesign: ready\n---\n\n# c0010\n\n### Touched modules\n- `z-nile/a`\n\n## Acceptance criteria\n")
	code, out, errOut = runQueryLW(physDir, nil, "list")
	if code != 0 || !strings.Contains(out, "c0010  backlog") || !strings.Contains(errOut, "warning: number 0010 is used by c0010, f0010") {
		t.Fatalf("list with blank frontmatter line = (%d, %q, %q)", code, out, errOut)
	}

	// list ITEM_CODES error: missing slug and plain non-frontmatter file both report error no-slug and exit 1
	writeFileLW(t, filepath.Join(physDir, ".trackers", "z-nile", "issues", "c0098", "c0098.md"), "no front matter\n")
	writeFileLW(t, filepath.Join(physDir, ".trackers", "z-nile", "issues", "c0099", "c0099.md"),
		"---\nid: c0099\ntype: chore\ntitle: No slug\n---\n\n# c0099\n")
	code, _, errOut = runQueryLW(physDir, nil, "list")
	if code != 1 ||
		!strings.Contains(errOut, "error no-slug .trackers/z-nile/issues/c0098: c0098.md has no slug:") ||
		!strings.Contains(errOut, "error no-slug .trackers/z-nile/issues/c0099: c0099.md has no slug:") {
		t.Fatalf("list no-slug = (%d, %q)", code, errOut)
	}
}
]==]

return t.spec("c0546 AC2: Go internal/cmd/query list, tributaries, and workstreams", function(it)
	it(
		"z-nile/go/internal/cmd/query list, tributaries, item-codes audit, and workstreams pass unit tests and black-box parity checks",
		function()
			local top = checkout()
			local queryDir = `{top}/z-nile/go/internal/cmd/query`
			t.expect(fs.isDir(queryDir)).toBe(true)

			local base = `{fixture.physical(".") or "."}/.cache/c0546-list-ws`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)
			local godir = `{base}/go`
			local cp = process.exec("cp", { "-R", `{top}/z-nile/go`, godir })
			t.expect(cp.ok).toBe(true)

			fs.writeFile(`{godir}/internal/cmd/query/c0546_list_ws_acceptance_test.go`, LIST_WS_ACCEPTANCE_GO)

			local env = goEnv(base)
			local res = runGoTest(godir, env, { "-v", "-count=1", "./internal/cmd/query" })
			if not res.ok then
				error(`go test failed ({res.code}):\n{res.stdout}\n{res.stderr}`, 2)
			end
			t.expect(string.find(res.stdout, "TestC0546ListTributariesAndWorkstreams", 1, true) ~= nil)
				.toBe(true)
		end
	)
end)
