package guardutil

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIsWrapperBinDirAndTool(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	znBin := filepath.Join(tmp, "z-nile", "bin")
	goWrapBin := filepath.Join(tmp, "alt", "bin")
	goWrapFile := filepath.Join(tmp, "alt", "go", "internal", "cmd", "wrap", "wrap.go")
	sharedBin := filepath.Join(tmp, "shared-bin")
	realBin := filepath.Join(tmp, "real-bin")
	for _, d := range []string{znBin, goWrapBin, filepath.Dir(goWrapFile), sharedBin, realBin} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	wrapGit := filepath.Join(znBin, "git")
	wrapGh := filepath.Join(znBin, "gh")
	if err := os.WriteFile(wrapGit, []byte("#!/usr/bin/env bash\necho 'git (z-nile wrapper)'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(wrapGh, []byte("#!/usr/bin/env bash\necho 'gh (z-nile wrapper)'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(goWrapFile, []byte("package wrap\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	realGit := filepath.Join(realBin, "git")
	if err := os.WriteFile(realGit, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	copiedWrap := filepath.Join(sharedBin, "copied-git")
	if err := os.WriteFile(copiedWrap, []byte("#!/usr/bin/env bash\necho 'git (z-nile wrapper)'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	symBin := filepath.Join(tmp, "sym-bin")
	if err := os.Symlink(znBin, symBin); err != nil {
		t.Fatal(err)
	}
	symGit := filepath.Join(sharedBin, "git")
	if err := os.Symlink(wrapGit, symGit); err != nil {
		t.Fatal(err)
	}
	loopA := filepath.Join(tmp, "loop-a")
	loopB := filepath.Join(tmp, "loop-b")
	if err := os.Symlink(loopB, loopA); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(loopA, loopB); err != nil {
		t.Fatal(err)
	}
	// 17-hop chain (> maxWrapperSymlinkHops = 16) must fail closed.
	chainPrev := realGit
	for i := 0; i < 17; i++ {
		next := filepath.Join(tmp, "hop-"+string(rune('a'+i)))
		if err := os.Symlink(chainPrev, next); err != nil {
			t.Fatal(err)
		}
		chainPrev = next
	}

	if !IsWrapperBinDir(znBin) || !IsWrapperBinDir(symBin) || !IsWrapperBinDir(goWrapBin) {
		t.Fatalf("IsWrapperBinDir missed znBin=%v symBin=%v goWrapBin=%v", IsWrapperBinDir(znBin), IsWrapperBinDir(symBin), IsWrapperBinDir(goWrapBin))
	}
	if IsWrapperBinDir("") || IsWrapperBinDir(realBin) || IsWrapperBinDir(sharedBin) {
		t.Fatalf("IsWrapperBinDir false positive: empty=%v realBin=%v sharedBin=%v", IsWrapperBinDir(""), IsWrapperBinDir(realBin), IsWrapperBinDir(sharedBin))
	}

	badTools := []string{
		"git",
		wrapGit,
		wrapGh,
		symGit,
		copiedWrap,
		loopA,
		chainPrev,
		"./z-nile/bin/git",
		filepath.Join(tmp, "missing", "Z-Nile", "Bin", "GIT"),
	}
	for _, bad := range badTools {
		why := CheckWrapperTool(tmp, bad)
		if !strings.Contains(why, "refusing to recurse") {
			t.Errorf("CheckWrapperTool(%q, %q) = %q, want refusal", tmp, bad, why)
		}
	}
	if why := CheckWrapperTool(tmp, realGit); why != "" {
		t.Errorf("CheckWrapperTool(realGit) = %q, want empty", why)
	}
	if !IsWrapperTool(wrapGit) || !IsWrapperTool(loopA) || IsWrapperTool(realGit) {
		t.Fatalf("IsWrapperTool mismatch")
	}

	pathEnv := strings.Join([]string{znBin, symBin, sharedBin, realBin}, string(os.PathListSeparator))
	got := ResolveRealBinInDir(tmp, "git", pathEnv)
	wantReal, err := filepath.EvalSymlinks(realGit)
	if err != nil {
		wantReal = realGit
	}
	if got != wantReal {
		t.Fatalf("ResolveRealBinInDir = %q, want %q", got, wantReal)
	}
	if gotEmpty := ResolveRealBinInDir(tmp, "git", strings.Join([]string{znBin, sharedBin}, string(os.PathListSeparator))); gotEmpty != "" {
		t.Fatalf("ResolveRealBinInDir with only wrappers = %q, want empty", gotEmpty)
	}
}
