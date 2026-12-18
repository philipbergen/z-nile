package proofcache

import (
	"context"
	"strings"
	"testing"

	"znile/internal/gittest"
)

// The reasons check-gate prints when it cannot key the gate, word for word the Luau computeGateInput's.
func TestComputeGateInputWhyNamesTheReason(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := gittest.Env(t)
	empty := t.TempDir()
	gittest.Run(t, empty, env, "init", "-q", "-b", "main")
	if _, why := ComputeGateInputWhy(ctx, empty, env, []string{"z-nile"}, "", "", GateInputOpts{}); why != "no HEAD commit" {
		t.Errorf("no HEAD: why %q", why)
	}
	c := gittest.NewCheckouts(t, map[string]string{"a.txt": "a\n"})
	if _, why := ComputeGateInputWhy(ctx, c.Work, c.Env, []string{"z-nile"}, "", "", GateInputOpts{}); why != "could not load projects.toml" {
		t.Errorf("no registry: why %q", why)
	}
	c.Commit(c.Work, "registry", map[string]string{"z-nile/projects.toml": "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"})
	if _, why := ComputeGateInputWhy(ctx, c.Work, c.Env, []string{"", ""}, "", "", GateInputOpts{}); why != "no picked projects" {
		t.Errorf("nothing picked: why %q", why)
	}
}

// ZN_PROOF_CACHE_DIR set to only slashes or blanks names no directory: the cache is off, as in the Luau proofDir, never
// the XDG or HOME fallback.
func TestProofDirExplicitButEmptyIsOff(t *testing.T) {
	t.Parallel()
	for _, v := range []string{"/", "///", "  ", " / "} {
		if got := ProofDir([]string{"ZN_PROOF_CACHE_DIR=" + v, "HOME=/u/a"}); got != "" {
			t.Errorf("ZN_PROOF_CACHE_DIR=%q gave %q", v, got)
		}
	}
	if got := ProofDir([]string{"ZN_PROOF_CACHE_DIR= /p/ ", "HOME=/u/a"}); got != "/p" {
		t.Errorf("a padded dir gave %q", got)
	}
}

// A file moved on the branch is changed at both its paths, as changed.files lists it (--no-renames).
func TestChangedFilesSinceListsBothPathsOfAMove(t *testing.T) {
	t.Parallel()
	c := gittest.NewCheckouts(t, map[string]string{"z-nile/old.luau": strings.Repeat("return 1\n", 20)})
	c.Git(c.Work, "mv", "z-nile/old.luau", "z-nile/new.luau")
	c.Git(c.Work, "commit", "-q", "-m", "move")
	got := strings.Join(changedFilesSince(context.Background(), c.Work, c.Env, ""), " ")
	if got != "z-nile/new.luau z-nile/old.luau" {
		t.Errorf("changed files %q", got)
	}
}
