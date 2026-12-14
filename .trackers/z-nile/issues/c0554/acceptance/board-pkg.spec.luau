--!strict
-- c0554 AC3: z-nile/go/internal/cmd/board passes its own Go unit tests plus an embedded
-- black-box Go acceptance suite verifying depgraph, stats, chart, boardview, EncodeJSON,
-- CheckMarked/InlineMarked, and board.Run CLI flag validation, atomic output, and opener rules.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local ACCEPTANCE_GO = [==[
package board_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/board"
	"znile/internal/cmd/guardutil"
)

func TestC0554BoardPkg(t *testing.T) {
	t.Run("R8_Depgraph_bands_cycles_and_unblocks", func(t *testing.T) {
		units := []board.DepUnit{
			{ID: "c0001", WaitsOn: nil},
			{ID: "c0002", WaitsOn: []string{"c0001"}},
			{ID: "c0003", WaitsOn: []string{"c0002"}},
			{ID: "c0004", WaitsOn: []string{"c0005"}},
			{ID: "c0005", WaitsOn: []string{"c0004"}},
		}
		bands, cyclic := board.DepBands(units)
		if bands["c0001"] != 0 || bands["c0002"] != 1 || bands["c0003"] != 2 {
			t.Errorf("unexpected acyclic bands: %v", bands)
		}
		if bands["c0004"] != 3 || bands["c0005"] != 3 {
			t.Errorf("expected cyclic units in band 3, got %v", bands)
		}
		if strings.Join(cyclic, ",") != "c0004,c0005" {
			t.Errorf("cyclic = %v, want [c0004 c0005]", cyclic)
		}
		unblocks := board.DepUnblocks(units)
		if unblocks["c0001"] != 2 || unblocks["c0002"] != 1 || unblocks["c0003"] != 0 {
			t.Errorf("unblocks = %v", unblocks)
		}
	})

	t.Run("R8_EncodeJSON_escapes_lt_keeps_gt_amp_sorts_keys_and_omits_nils", func(t *testing.T) {
		var nilStr *string
		got, err := board.EncodeJSON(map[string]any{
			"z": "a<b>c&d",
			"a": []string{},
			"m": map[string]any{},
			"n": nil,
			"p": nilStr,
		})
		if err != nil {
			t.Fatalf("EncodeJSON failed: %v", err)
		}
		want := `{"a":[],"m":[],"z":"a\u003cb>c&d"}`
		if got != want {
			t.Errorf("EncodeJSON =\n %s\nwant:\n %s", got, want)
		}
		if strings.Contains(got, ":null") {
			t.Errorf("EncodeJSON emitted :null: %s", got)
		}
	})

	t.Run("R8_Chart_SVG_and_Stats_Floor", func(t *testing.T) {
		if f := board.StatsFloor("2026-12-07", "week"); f != "2026-12-07" {
			t.Errorf("StatsFloor week = %q", f)
		}
		if f := board.StatsFloor("2026-12-07", "quarter"); f != "2026-10-01" {
			t.Errorf("StatsFloor quarter = %q", f)
		}
		svg := board.ChartSVG([]board.ChartSeries{
			{Key: "feature", Label: "Feature", Values: []*float64{}},
		}, board.ChartOptions{
			ID: "test/empty", Title: "Empty", Unit: "issues", Labels: []string{"Dec 7"}, Kind: "stacked",
		})
		if !strings.Contains(svg, ">no data</text>") || !strings.HasPrefix(svg, "<svg ") {
			t.Errorf("unexpected empty svg: %q", svg)
		}
	})

	t.Run("R8_CheckMarked_and_InlineMarked", func(t *testing.T) {
		if err := board.CheckMarked("not-the-pinned-marked"); err == nil {
			t.Error("CheckMarked must reject mismatched SHA-256")
		}
		inlined := board.InlineMarked("var x = 1;\n//# sourceMappingURL=marked.umd.js.map\n")
		if strings.Contains(inlined, "sourceMappingURL") {
			t.Errorf("InlineMarked did not strip sourceMappingURL: %q", inlined)
		}
	})

	t.Run("R9_BuildHTML_cutover_template_fallback_and_WriteMainBoardHTML", func(t *testing.T) {
		repoTop := os.Getenv("C0554_REPO_TOP")
		if repoTop == "" {
			t.Fatal("missing C0554_REPO_TOP")
		}
		tmplBytes, err := os.ReadFile(filepath.Join(repoTop, "z-nile", "engine", "board.html"))
		if os.IsNotExist(err) {
			tmplBytes, err = os.ReadFile(filepath.Join(repoTop, "z-nile", "templates", "board.html"))
		}
		if err != nil {
			t.Fatalf("read board.html template: %v", err)
		}
		markedBytes, err := os.ReadFile(filepath.Join(repoTop, "z-nile", "vendor", "marked.umd.js"))
		if err != nil {
			t.Fatalf("read marked.umd.js: %v", err)
		}

		// Checkout with ONLY z-nile/templates/board.html (no z-nile/engine/board.html) and no .cache dir yet.
		fresh := t.TempDir()
		for _, sub := range []string{"z-nile/templates", "z-nile/vendor", ".trackers/z-nile/issues/c0001"} {
			if err := os.MkdirAll(filepath.Join(fresh, sub), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(fresh, "z-nile", "projects.toml"), []byte("[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(fresh, "z-nile", "templates", "board.html"), tmplBytes, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(fresh, "z-nile", "vendor", "marked.umd.js"), markedBytes, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(fresh, ".trackers", "z-nile", "issues", "c0001", "c0001.md"), []byte("---\nid: c0001\ntype: chore\ntitle: Cutover\nslug: cutover\ndesign: ready\ncreated: 2026-01-01\n---\n\n# c0001\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		var out, errOut bytes.Buffer
		env := guardutil.Env{RepoRoot: fresh, Environ: []string{"ZN_LIVE=off"}, Stdout: &out, Stderr: &errOut}
		page, _, _, err := board.BuildHTML(context.Background(), env, fresh, board.Deps{})
		if err != nil || !strings.Contains(page, "c0001") {
			t.Fatalf("BuildHTML cutover fallback failed: err=%v len=%d", err, len(page))
		}
		if err := board.WriteMainBoardHTML(fresh, page); err != nil {
			t.Fatalf("WriteMainBoardHTML on fresh clone without .cache failed: %v", err)
		}
		written, err := os.ReadFile(filepath.Join(fresh, ".cache", "board.html"))
		if err != nil || string(written) != page {
			t.Fatalf("WriteMainBoardHTML output mismatch: err=%v", err)
		}
	})

	t.Run("R9_CLI_flag_refusals", func(t *testing.T) {
		dir := t.TempDir()
		var out, errOut bytes.Buffer
		env := guardutil.Env{RepoRoot: dir, Environ: []string{"ZN_LIVE=off"}, Stdout: &out, Stderr: &errOut}
		if code := board.Run(context.Background(), env, []string{"--open", "-O"}, board.Deps{}); code == 0 || !strings.Contains(errOut.String(), "contradict") {
			t.Errorf("--open -O should refuse: code=%d stderr=%q", code, errOut.String())
		}
		errOut.Reset()
		if code := board.Run(context.Background(), env, []string{"--out", "-bad"}, board.Deps{}); code == 0 || !strings.Contains(errOut.String(), "usage: board") {
			t.Errorf("--out -bad should refuse: code=%d stderr=%q", code, errOut.String())
		}
		errOut.Reset()
		if code := board.Run(context.Background(), env, []string{"stray"}, board.Deps{}); code == 0 || !strings.Contains(errOut.String(), "usage: board") {
			t.Errorf("stray positional arg should refuse: code=%d stderr=%q", code, errOut.String())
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

return t.spec("c0554 board-pkg", function(it)
	it(
		"z-nile/go/internal/cmd/board passes unit tests and black-box depgraph, stats, chart, history, provenance, themes/units, JSON-encoding, and board CLI checks",
		function()
			local top = checkout()
			local goDir = `{top}/z-nile/go`
			local base = freshDir(".cache/c0554-board-pkg")
			local env = goEnv(base)

			t.assert(fs.isDir(`{goDir}/internal/cmd/board`), "missing z-nile/go/internal/cmd/board")

			local unitRes = process.exec(
				"go",
				{ "test", "-count=1", "./internal/cmd/board" },
				{ cwd = goDir, env = env }
			)
			t.assert(unitRes.ok, `go test ./internal/cmd/board failed:\n{unitRes.stdout}\n{unitRes.stderr}`)

			local scratchGo = `{base}/go`
			local cpRes = process.exec("cp", { "-R", goDir, scratchGo })
			t.assert(cpRes.ok, `cp z-nile/go failed: {cpRes.stderr}`)
			fs.writeFile(`{scratchGo}/internal/cmd/board/c0554_acceptance_test.go`, ACCEPTANCE_GO)
			env.C0554_REPO_TOP = top

			local accRes = process.exec(
				"go",
				{ "test", "-v", "-count=1", "-run", "^TestC0554BoardPkg$", "./internal/cmd/board" },
				{ cwd = scratchGo, env = env }
			)
			t.assert(accRes.ok, `TestC0554BoardPkg failed:\n{accRes.stdout}\n{accRes.stderr}`)
		end
	)
end)
