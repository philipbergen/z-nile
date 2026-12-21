package znguards_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/znguards"
)

func TestFenceRulesBannedAndIdentities(t *testing.T) {
	t.Parallel()
	for _, sample := range znguards.PlantedOverrideSamples() {
		if got := znguards.BannedIn(sample, znguards.DefaultNames, nil); len(got) == 0 {
			t.Errorf("scan missed planted sample: %s", sample)
		}
	}
	// A FenceRules missing "protocol.allow" must fail the planted-override check (F2).
	var stripped []string
	for _, n := range znguards.DefaultNames {
		if n != "protocol.allow" {
			stripped = append(stripped, n)
		}
	}
	missed := false
	for _, sample := range znguards.PlantedOverrideSamples() {
		if len(znguards.BannedIn(sample, stripped, nil)) == 0 {
			missed = true
			break
		}
	}
	if !missed {
		t.Errorf("expected removing protocol.allow from FenceRules.Names to miss a planted override sample")
	}
	// Case-insensitive match and allow-list check.
	tok := "git_" + "dir"
	if got := znguards.BannedIn(tok+"=/tmp", znguards.DefaultNames, nil); len(got) == 0 {
		t.Errorf("expected case-insensitive match for %s", tok)
	}
	if got := znguards.BannedIn(tok+"=/tmp", znguards.DefaultNames, map[string]string{"GIT_DIR": "allowed"}); len(got) != 0 {
		t.Errorf("expected allowed token to pass, got %v", got)
	}
	// Identities.
	text := "GIT_AUTHOR_" + `EMAIL = "dev@example.com"` + "\ngit -c user." + "email=ok@example.invalid\n" +
		"git commit --" + `author="X <x@example.net>"`
	ids := znguards.IdentitiesIn(text)
	joined := strings.Join(ids, " ")
	for _, want := range []string{"dev@example.com", "ok@example.invalid", "x@example.net"} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing identity %s in %v", want, ids)
		}
	}
	probs := znguards.ProblemsIn("scripts/x.sh", text, map[string]bool{})
	if len(probs) == 0 || !strings.Contains(strings.Join(probs, "\n"), "dev@example.com") {
		t.Errorf("expected identity violation, got %v", probs)
	}
}

func TestCheckRepoFenceBadProjectsAndRuleFile(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if probs := znguards.CheckRepoFence(root); len(probs) == 0 {
		t.Fatalf("expected fail-closed error when fencerules.luau is missing")
	}
	// Seed valid fencerules.luau and broken projects.toml.
	writeFile(t, filepath.Join(root, "z-nile", "tests", "lib", "fencerules.luau"),
		"--!strict\nlocal fencerules = {}\nfencerules.NAMES = { \"GIT_"+"DIR\" }\nfencerules.ALLOWED = {}\nreturn fencerules\n")
	writeFile(t, filepath.Join(root, "z-nile", "projects.toml"), "not valid toml = = =\n")
	if probs := znguards.CheckRepoFence(root); len(probs) == 0 || !strings.Contains(probs[0], "projects.toml") {
		t.Fatalf("expected fail-closed error on broken projects.toml, got %v", probs)
	}
}

func TestCachePathsScanAndRoots(t *testing.T) {
	t.Parallel()
	unlisted := "." + "cache/new-file"
	probs := znguards.ScanCachePaths(map[string]string{
		"scripts/a.sh": "  # ." + "cache comment\necho x > " + unlisted + "\n",
	}, map[string]map[string]string{
		"scripts/gone.sh": {"mkdir -p ." + "cache": "stale"},
	})
	joined := strings.Join(probs, "\n")
	if !strings.Contains(joined, "scripts/a.sh: echo x > "+unlisted) {
		t.Errorf("expected unlisted line in %s", joined)
	}
	if !strings.Contains(joined, "scripts/gone.sh: listed but missing:") {
		t.Errorf("expected stale missing line in %s", joined)
	}
}

func TestSpecIsolationSharedDirs(t *testing.T) {
	t.Parallel()
	shared := "." + "cache/shared-dir"
	sim := "." + "cache/sim"
	got := znguards.SharedDirs(map[string]string{
		"tests/a.spec.luau": shared + " " + sim,
		"tests/b.spec.luau": shared + "/sub " + sim,
	})
	if len(got) != 1 || got[0] != "shared-dir used by tests/a.spec.luau, tests/b.spec.luau" {
		t.Fatalf("unexpected SharedDirs result: %v", got)
	}
	// Prefix-distinct dirs must not collide.
	if got := znguards.SharedDirs(map[string]string{
		"tests/a.spec.luau": "." + "cache/board",
		"tests/b.spec.luau": "." + "cache/board-unit",
	}); len(got) != 0 {
		t.Fatalf("expected board and board-unit to be distinct, got %v", got)
	}
}

func TestArchitectureStrictAndRequires(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeFile(t, filepath.Join(root, ".luaurc"), `{"aliases":{}}`)
	writeFile(t, filepath.Join(root, "z-nile", ".luaurc"), `{"aliases":{"tests":"./tests"}}`)
	writeFile(t, filepath.Join(root, "z-nile", "tests", "lib", "t.luau"), "--!strict\nreturn {}\n")
	writeFile(t, filepath.Join(root, "z-nile", "tests", "ok.luau"), "--!strict\nlocal t = "+"req"+"uire(\"@tests/lib/t\")\nreturn t\n")
	if got := znguards.CheckArchitecture(root); len(got) != 0 {
		t.Fatalf("clean fixture failed: %v", got)
	}
	writeFile(t, filepath.Join(root, "z-nile", "tests", "bad.luau"), "local x = "+"req"+"uire(\"@tests/missing\")\nreturn x\n")
	got := znguards.CheckArchitecture(root)
	joined := strings.Join(got, "\n")
	if !strings.Contains(joined, "missing leading --!strict") || !strings.Contains(joined, "does not resolve") {
		t.Fatalf("expected strict + unresolved require errors, got:\n%s", joined)
	}
	// Reject bare file extension require("./t.luau") (F5.1).
	writeFile(t, filepath.Join(root, "z-nile", "tests", "lib", "ext.luau"), "--!strict\nlocal t = "+"req"+"uire(\"./t.luau\")\nreturn t\n")
	if got := strings.Join(znguards.CheckArchitecture(root), "\n"); !strings.Contains(got, `ext.luau: require("./t.luau") does not resolve`) {
		t.Fatalf("expected require(\"./t.luau\") to be rejected, got:\n%s", got)
	}
	// @self/child on foo.luau resolves under foo/, not dir/ (F5.2).
	writeFile(t, filepath.Join(root, "z-nile", "tests", "lib", "child.luau"), "--!strict\nreturn {}\n")
	writeFile(t, filepath.Join(root, "z-nile", "tests", "lib", "foo.luau"), "--!strict\nlocal c = "+"req"+"uire(\"@self/child\")\nreturn c\n")
	if got := strings.Join(znguards.CheckArchitecture(root), "\n"); !strings.Contains(got, `foo.luau: require("@self/child") does not resolve`) {
		t.Fatalf("expected @self/child on foo.luau to fail when only dir/child.luau exists, got:\n%s", got)
	}
	writeFile(t, filepath.Join(root, "z-nile", "tests", "lib", "foo", "child.luau"), "--!strict\nreturn {}\n")
	if got := strings.Join(znguards.CheckArchitecture(root), "\n"); strings.Contains(got, `foo.luau: require("@self/child")`) {
		t.Fatalf("expected @self/child on foo.luau to resolve under foo/child.luau, got:\n%s", got)
	}
	// Malformed .luaurc JSON must fail closed (F5.3).
	writeFile(t, filepath.Join(root, "z-nile", ".luaurc"), `{not valid json`)
	if got := strings.Join(znguards.CheckArchitecture(root), "\n"); !strings.Contains(got, "parse ") || !strings.Contains(got, ".luaurc") {
		t.Fatalf("expected malformed .luaurc to fail closed, got:\n%s", got)
	}
}

func TestScanningLoopsUnit(t *testing.T) {
	t.Parallel()
	adv := "--!strict\nlocal i = 1\nwhile i <= n do\n\ti += 1\nend\n"
	if got := znguards.LoopProblems("a.luau", adv, nil, map[string]string{}); len(got) != 0 {
		t.Fatalf("expected advancing loop to pass, got %v", got)
	}
	spin := "--!strict\nlocal i = 1\nwhile i <= n do\n\tprint(i)\nend\n"
	if got := znguards.LoopProblems("a.luau", spin, nil, map[string]string{}); len(got) == 0 {
		t.Fatalf("expected non-advancing loop to fail")
	}
	// sweep = true is rejected for text-reading loops.
	textLoop := "--!strict\nwhile i < #s do\n\tlocal c = string.sub(s, i, i)\n\ti += 1\nend\n"
	probs := znguards.LoopProblems("a.luau", textLoop, []znguards.AllowedLoop{
		{Loop: "while i < #s do", Why: "steps by one byte each pass", HasSweep: true, IsSweepBool: true, SweepBool: true},
	}, map[string]string{})
	if len(probs) == 0 || !strings.Contains(probs[0], "scanners case") {
		t.Fatalf("expected sweep=true to fail, got %v", probs)
	}
	// Stale entry reported.
	stale := znguards.LoopProblems("a.luau", adv, []znguards.AllowedLoop{
		{Loop: "while true do", Why: "no longer present"},
	}, map[string]string{})
	if len(stale) == 0 || !strings.Contains(stale[0], "no longer there") {
		t.Fatalf("expected stale entry error, got %v", stale)
	}
	// Malformed z-nile/projects.toml must fail closed in CheckScanningLoops (F5.4).
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "z-nile", "tests", "lib", "loops.luau"), "--!strict\nlocal loops = {}\nloops.ROOTS = {}\nloops.SKIP = {}\nloops.ALLOWED = {}\nreturn loops\n")
	writeFile(t, filepath.Join(root, "z-nile", "tests", "lib", "scanners.luau"), "--!strict\nlocal scanners = {}\nscanners.CASES = {}\nlocal ALIASES = {}\nreturn scanners\n")
	writeFile(t, filepath.Join(root, "z-nile", "projects.toml"), "not valid toml = = =\n")
	if got := strings.Join(znguards.CheckScanningLoops(root), "\n"); !strings.Contains(got, "projects.toml") {
		t.Fatalf("expected CheckScanningLoops to fail closed on malformed projects.toml, got:\n%s", got)
	}
}

func writeFile(t *testing.T, p, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", p, err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", p, err)
	}
}
