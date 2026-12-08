--!strict
-- c0554 AC2: z-nile/go/internal/cmd/compact and internal/cmd/remap pass their own Go unit
-- tests plus an embedded black-box Go acceptance suite verifying compaction refusals,
-- two-phase compaction commits, remap refusals, scratch-worktree safety outside .cache/,
-- and index-only provenance settlement.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local ACCEPTANCE_GO = [==[
package compact_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/compact"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/remap"
)

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=c0554",
		"GIT_AUTHOR_EMAIL=c0554@example.invalid",
		"GIT_COMMITTER_NAME=c0554",
		"GIT_COMMITTER_EMAIL=c0554@example.invalid",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s failed: %v\n%s", args, dir, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func TestC0554CompactRemap(t *testing.T) {
	base := t.TempDir()
	seed := filepath.Join(base, "seed")
	origin := filepath.Join(base, "origin.git")
	mainDir := filepath.Join(base, "main")
	if err := os.MkdirAll(seed, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, seed, "init", "-q", "-b", "main")
	write := func(root, rel, body string) {
		full := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(seed, "z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	write(seed, ".trackers/next", "issue 200 a-b-c\nraft 50 a-b-c\n")
	write(seed, ".trackers/z-nile/issues/c0050/c0050.md", "---\nid: c0050\ntype: chore\ntitle: First\nslug: first\ndesign: ready\ncreated: 2026-01-01\n---\n\n# c0050: First\n\nbody\n")
	write(seed, ".trackers/z-nile/issues/c0050/provenance.md", "# Provenance: c0050\n\n| when | event | actor | detail |\n|---|---|---|---|\n| 2026-01-01 00:00 | confirmed | human:seed | a=1 |\n")
	write(seed, ".trackers/z-nile/issues/f0010/f0010.md", "---\nid: f0010\ntype: feature\ntitle: Second\nslug: second\ndepends_on: [c0050]\ndesign: ready\ncreated: 2026-01-01\n---\n\n# f0010: Second\n\nSee c0050.\n")
	write(seed, "z-nile/templates/issue/doc.md", "Template mentioning c0050 and f0010.\n")
	runGit(t, seed, "add", "-A")
	runGit(t, seed, "commit", "-qm", "seed")
	runGit(t, base, "clone", "-q", "--bare", seed, origin)
	runGit(t, base, "clone", "-q", origin, mainDir)

	// Compact refuses in main checkout.
	var out, errOut bytes.Buffer
	mainEnv := guardutil.Env{RepoRoot: mainDir, Environ: append(os.Environ(), "ZN_LIVE=off", "PICKMAN_PUBLISH=0"), Stdout: &out, Stderr: &errOut}
	if code := compact.Run(context.Background(), mainEnv, nil, compact.Deps{}); code == 0 || !strings.Contains(errOut.String(), "worktree") {
		t.Errorf("compact in main checkout should refuse: code=%d stderr=%q", code, errOut.String())
	}

	// Create branch worktree with an extra issue and a provenance append before compaction.
	branchWt := filepath.Join(base, "wt-branch")
	runGit(t, mainDir, "worktree", "add", "-q", "-b", "prep-branch", branchWt, "origin/main")
	write(branchWt, ".trackers/z-nile/issues/c0090/c0090.md", "---\nid: c0090\ntype: chore\ntitle: Branch\nslug: branch\ndepends_on: [f0010]\ndesign: draft\ncreated: 2026-01-02\n---\n\n# c0090: Branch\n\nRefs f0010.\n")
	write(branchWt, ".trackers/z-nile/issues/c0050/provenance.md", "# Provenance: c0050\n\n| when | event | actor | detail |\n|---|---|---|---|\n| 2026-01-01 00:00 | confirmed | human:seed | a=1 |\n| 2026-01-02 00:00 | ranked | human:branch | b=2 |\n")
	runGit(t, branchWt, "add", "-A")
	runGit(t, branchWt, "commit", "-qm", "branch work")
	runGit(t, branchWt, "push", "-q", "-u", "origin", "prep-branch")

	// Create compaction worktree cut from origin/main.
	compactWt := filepath.Join(base, "wt-compact")
	runGit(t, mainDir, "worktree", "add", "-q", "-b", "compact-run", compactWt, "origin/main")

	// Without --force, busy branch blocks compaction.
	out.Reset()
	errOut.Reset()
	cEnv := guardutil.Env{RepoRoot: compactWt, Environ: append(os.Environ(), "ZN_LIVE=off", "PICKMAN_PUBLISH=0"), Stdout: &out, Stderr: &errOut}
	if code := compact.Run(context.Background(), cEnv, nil, compact.Deps{}); code == 0 || !strings.Contains(errOut.String(), "prep-branch") {
		t.Fatalf("compact without --force should refuse busy branch: code=%d stderr=%q", code, errOut.String())
	}

	// With --force, compaction succeeds and keeps template untouched.
	out.Reset()
	errOut.Reset()
	if code := compact.Run(context.Background(), cEnv, []string{"--force"}, compact.Deps{}); code != 0 {
		t.Fatalf("compact --force failed: code=%d stdout=%q stderr=%q", code, out.String(), errOut.String())
	}
	if !strings.Contains(out.String(), "compacted 2 issues and 0 rafts") {
		t.Errorf("unexpected compact output: %q", out.String())
	}
	tmpl, err := os.ReadFile(filepath.Join(compactWt, "z-nile", "templates", "issue", "doc.md"))
	if err != nil || !strings.Contains(string(tmpl), "c0050") {
		t.Errorf("template should stay untouched: err=%v body=%q", err, string(tmpl))
	}
	runGit(t, compactWt, "push", "-q", "origin", "HEAD:main")
	// Append a distinct provenance row on origin/main after compaction (f0010->f0001, c0050->c0002).
	provMain, err := os.ReadFile(filepath.Join(compactWt, ".trackers", "z-nile", "issues", "c0002", "provenance.md"))
	if err != nil {
		t.Fatalf("read compacted provenance.md: %v", err)
	}
	write(compactWt, ".trackers/z-nile/issues/c0002/provenance.md", string(provMain)+"| 2026-01-03 00:00 | unblocked | human:main | m=3 |\n")
	runGit(t, compactWt, "add", "-A")
	runGit(t, compactWt, "commit", "-qm", "main provenance")
	runGit(t, compactWt, "push", "-q", "origin", "HEAD:main")

	// Remap on branchWt with a symlink trap at the legacy remap-base path under .cache.
	victim := filepath.Join(base, "remap-victim")
	if err := os.MkdirAll(victim, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(branchWt, ".cache"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(victim, filepath.Join(branchWt, ".cache", "tracker-remap-base")); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errOut.Reset()
	bEnv := guardutil.Env{RepoRoot: branchWt, Environ: append(os.Environ(), "ZN_LIVE=off", "PICKMAN_PUBLISH=0"), Stdout: &out, Stderr: &errOut}
	if code := remap.Run(context.Background(), bEnv, nil, remap.Deps{}); code != 0 {
		t.Fatalf("remap failed: code=%d stdout=%q stderr=%q", code, out.String(), errOut.String())
	}
	entries, err := os.ReadDir(victim)
	if err != nil || len(entries) != 0 {
		t.Errorf("remap wrote through legacy remap-base symlink: err=%v entries=%d", err, len(entries))
	}
	if !strings.Contains(out.String(), "c0090 -> c0003") {
		t.Errorf("expected branch-only c0090 -> c0003 in remap output: %q", out.String())
	}
	if subj := runGit(t, branchWt, "log", "-1", "--format=%s"); subj != "Merge origin/main after remap" {
		t.Errorf("HEAD subject = %q, want Merge origin/main after remap", subj)
	}
	settledProv, err := os.ReadFile(filepath.Join(branchWt, ".trackers", "z-nile", "issues", "c0002", "provenance.md"))
	if err != nil {
		t.Fatalf("read settled provenance.md: %v", err)
	}
	for _, actor := range []string{"human:seed", "human:main", "human:branch"} {
		if !strings.Contains(string(settledProv), actor) {
			t.Errorf("settled provenance.md missing %s:\n%s", actor, string(settledProv))
		}
	}
	// Second remap refuses.
	out.Reset()
	errOut.Reset()
	if code := remap.Run(context.Background(), bEnv, nil, remap.Deps{}); code == 0 || !strings.Contains(errOut.String(), "already") {
		t.Errorf("second remap should refuse: code=%d stderr=%q", code, errOut.String())
	}

	// Non-provenance merge conflict during remap cleans scratch worktree and leaves index clean at HEAD.
	conflictWt := filepath.Join(base, "wt-conflict")
	preCompactMain := runGit(t, compactWt, "rev-parse", "HEAD~2")
	runGit(t, mainDir, "worktree", "add", "-q", "-b", "conflict-branch", conflictWt, preCompactMain)
	write(conflictWt, ".trackers/z-nile/issues/c0050/c0050.md", "---\nid: c0050\ntype: chore\ntitle: Branch conflict\nslug: first\ndesign: ready\ncreated: 2026-01-01\n---\n\n# c0050: Branch conflict\n\nbranch line\n")
	runGit(t, conflictWt, "add", "-A")
	runGit(t, conflictWt, "commit", "-qm", "conflict branch edit")
	write(compactWt, ".trackers/z-nile/issues/c0002/c0002.md", "---\nid: c0002\ntype: chore\ntitle: Main conflict\nslug: first\ndesign: ready\ncreated: 2026-01-01\n---\n\n# c0002: Main conflict\n\nmain line\n")
	runGit(t, compactWt, "add", "-A")
	runGit(t, compactWt, "commit", "-qm", "main conflict edit")
	runGit(t, compactWt, "push", "-q", "origin", "HEAD:main")

	out.Reset()
	errOut.Reset()
	confEnv := guardutil.Env{RepoRoot: conflictWt, Environ: append(os.Environ(), "ZN_LIVE=off", "PICKMAN_PUBLISH=0"), Stdout: &out, Stderr: &errOut}
	if code := remap.Run(context.Background(), confEnv, nil, remap.Deps{}); code == 0 {
		t.Fatalf("remap on non-provenance conflict should fail: stdout=%q", out.String())
	}
	if status := runGit(t, conflictWt, "status", "--porcelain"); status != "" {
		t.Errorf("remap conflict left dirty tree/index: %q", status)
	}
	if wts := runGit(t, mainDir, "worktree", "list", "--porcelain"); strings.Contains(wts, "tracker-remap-base") {
		t.Errorf("remap conflict leaked scratch worktree:\n%s", wts)
	}

	// Post-remap audit failure resets --hard HEAD with nothing committed.
	badAuditWt := filepath.Join(base, "wt-badaudit")
	runGit(t, mainDir, "worktree", "add", "-q", "-b", "badaudit-branch", badAuditWt, preCompactMain)
	write(badAuditWt, ".trackers/z-nile/issues/c0091/c0091.md", "---\nid: c9999\ntype: chore\ntitle: Mismatched ID\nslug: mismatch\ndesign: draft\ncreated: 2026-01-02\n---\n\n# c9999: mismatch\n")
	runGit(t, badAuditWt, "add", "-A")
	runGit(t, badAuditWt, "commit", "-qm", "broken doc")
	badHeadBefore := runGit(t, badAuditWt, "rev-parse", "HEAD")
	out.Reset()
	errOut.Reset()
	badEnv := guardutil.Env{RepoRoot: badAuditWt, Environ: append(os.Environ(), "ZN_LIVE=off", "PICKMAN_PUBLISH=0"), Stdout: &out, Stderr: &errOut}
	if code := remap.Run(context.Background(), badEnv, nil, remap.Deps{}); code == 0 || !strings.Contains(errOut.String(), "fails the audit") {
		t.Fatalf("remap with broken audit should fail: code=%d stderr=%q", code, errOut.String())
	}
	if runGit(t, badAuditWt, "rev-parse", "HEAD") != badHeadBefore {
		t.Errorf("failed remap audit moved HEAD")
	}
	if status := runGit(t, badAuditWt, "status", "--porcelain"); status != "" {
		t.Errorf("failed remap audit left dirty tree: %q", status)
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

local function freshDir(rel: string): string
	if fs.isDir(rel) then
		fs.removeDir(rel)
	end
	fs.writeDir(rel)
	return fixture.physical(rel) or error(`missing dir {rel}`)
end

return t.spec("c0554 compact-remap", function(it)
	it(
		"z-nile/go/internal/cmd/compact and remap pass unit tests and black-box compaction, remap, scratch-worktree safety, and provenance-settlement checks",
		function()
			local top = checkout()
			local goDir = `{top}/z-nile/go`
			local base = freshDir(".cache/c0554-compact")
			local env = goEnv(base)

			for _, pkg in { "compact", "remap" } do
				t.assert(fs.isDir(`{goDir}/internal/cmd/{pkg}`), `missing z-nile/go/internal/cmd/{pkg}`)
			end

			local unitRes = process.exec(
				"go",
				{ "test", "-count=1", "./internal/cmd/compact", "./internal/cmd/remap" },
				{ cwd = goDir, env = env }
			)
			t.assert(unitRes.ok, `go test compact/remap failed:\n{unitRes.stdout}\n{unitRes.stderr}`)

			local scratchGo = `{base}/go`
			local cpRes = process.exec("cp", { "-R", goDir, scratchGo })
			t.assert(cpRes.ok, `cp z-nile/go failed: {cpRes.stderr}`)
			fs.writeFile(`{scratchGo}/internal/cmd/compact/c0554_acceptance_test.go`, ACCEPTANCE_GO)

			local accRes = process.exec(
				"go",
				{ "test", "-v", "-count=1", "-run", "^TestC0554CompactRemap$", "./internal/cmd/compact" },
				{ cwd = scratchGo, env = env }
			)
			t.assert(accRes.ok, `TestC0554CompactRemap failed:\n{accRes.stdout}\n{accRes.stderr}`)
		end
	)
end)
