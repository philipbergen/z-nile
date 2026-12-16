package proofcache

// R0310 final-review-001 F4: the parts of the Go mirror that read a real repository, each on a throwaway one made with
// the shared git fixture helper (a fixture HOME, GIT_CONFIG_GLOBAL, no session variables): the clean-tree tests, the
// staged done tree's promotion check, the done tree's static check (delegated to the Luau one reader), and the gate
// key's input built by Go and by Luau from one repository.

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/gittest"
	"znile/internal/projects"
)

const fixtureRegistry = "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"

func TestProofCacheCleanTree(t *testing.T) {
	t.Parallel()
	c := gittest.NewCheckouts(t, map[string]string{
		".gitignore":    ".cache/\n",
		"z-nile/a.luau": "return 1\n",
		"z-nile/b.luau": "return 2\n",
	})
	ctx := context.Background()
	if !IsCleanTree(ctx, c.Work, c.Env) {
		t.Fatal("a fresh checkout is not clean")
	}
	c.Write(c.Work, map[string]string{".cache/ignored.txt": "x"})
	if !IsCleanTree(ctx, c.Work, c.Env) {
		t.Error("an ignored file made the tree dirty")
	}
	c.Write(c.Work, map[string]string{"z-nile/a.luau": "return 3\n"})
	if IsCleanTree(ctx, c.Work, c.Env) {
		t.Error("a modified tracked file left the tree clean")
	}
	if !IsCleanExcept(ctx, c.Work, c.Env, []string{"z-nile/a.luau"}) {
		t.Error("the one allowed modified path made the tree dirty")
	}
	if IsCleanExcept(ctx, c.Work, c.Env, []string{"z-nile/b.luau"}) {
		t.Error("a modified path that is not the allowed one left the tree clean")
	}
	c.Git(c.Work, "checkout", "--", "z-nile/a.luau")
	c.Write(c.Work, map[string]string{"z-nile/new.luau": "return 4\n"})
	if IsCleanTree(ctx, c.Work, c.Env) {
		t.Error("an untracked file left the tree clean")
	}
	if !IsCleanExcept(ctx, c.Work, c.Env, []string{"z-nile/new.luau"}) {
		t.Error("the one allowed untracked path made the tree dirty")
	}
	c.Write(c.Work, map[string]string{"z-nile/other.luau": "return 5\n"})
	if IsCleanExcept(ctx, c.Work, c.Env, []string{"z-nile/new.luau"}) {
		t.Error("a second untracked path left the tree clean")
	}
}

func TestProofCacheVerifyStagedDoneTree(t *testing.T) {
	t.Parallel()
	active := ".trackers/z-nile/issues/active/c0001"
	done := ".trackers/z-nile/issues/done/c0001"
	promoted := "z-nile/tests/acceptance/c0001"
	c := gittest.NewCheckouts(t, map[string]string{
		"z-nile/projects.toml":             fixtureRegistry,
		"z-nile/lib/a.luau":                "return 1\n",
		active + "/c0001.md":               "---\nid: c0001\n---\n",
		active + "/acceptance/x.spec.luau": "--!strict\nreturn 1\n",
		active + "/acceptance/watch.txt":   "z-nile/lib/a.luau\n",
	})
	reg, err := projects.Parse(fixtureRegistry)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	land := c.Git(c.Work, "rev-parse", "HEAD")
	members := []DoneMemberInfo{{ID: "c0001", DoneDir: done, ActiveDir: active, PromotedDir: promoted}}
	stage := func(t *testing.T) string {
		t.Helper()
		c.Git(c.Work, "reset", "-q", "--hard", land)
		c.Git(c.Work, "clean", "-qfd")
		if err := os.MkdirAll(filepath.Join(c.Work, filepath.FromSlash(promoted)), 0o755); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"x.spec.luau", "watch.txt"} {
			c.Git(c.Work, "mv", active+"/acceptance/"+name, promoted+"/"+name)
		}
		if err := os.MkdirAll(filepath.Join(c.Work, filepath.FromSlash(filepath.Dir(done))), 0o755); err != nil {
			t.Fatal(err)
		}
		c.Git(c.Work, "mv", active, done)
		return c.Work
	}

	stage(t)
	if !VerifyStagedDoneTree(ctx, c.Work, c.Env, land, "z-nile", reg, nil, members) {
		t.Fatal("a 1-to-1 promotion and a move to done/ was refused")
	}

	stage(t)
	c.Write(c.Work, map[string]string{promoted + "/x.spec.luau": "--!strict\nreturn 2\n"})
	c.Git(c.Work, "add", "-A")
	if VerifyStagedDoneTree(ctx, c.Work, c.Env, land, "z-nile", reg, nil, members) {
		t.Error("a promoted spec whose blob changed was accepted")
	}

	stage(t)
	c.Write(c.Work, map[string]string{"z-nile/lib/a.luau": "return 9\n"})
	c.Git(c.Work, "add", "-A")
	if VerifyStagedDoneTree(ctx, c.Work, c.Env, land, "z-nile", reg, nil, members) {
		t.Error("a staged source change outside the tracker was accepted")
	}

	stage(t)
	c.Write(c.Work, map[string]string{promoted + "/extra.spec.luau": "--!strict\nreturn 3\n"})
	c.Git(c.Work, "add", "-A")
	if VerifyStagedDoneTree(ctx, c.Work, c.Env, land, "z-nile", reg, nil, members) {
		t.Error("a promoted folder with a file the ticket never had was accepted")
	}
}

func TestProofCacheValidateDoneInTree(t *testing.T) {
	t.Parallel()
	input := DoneValidateInput{
		Root: ".", Project: "z-nile", Home: "z-nile", CheckResults: true,
		Raft:    DoneRaftInfo{ID: "R0001", DoneDir: ".trackers/z-nile/rafts/done/R0001", ActiveDir: ".trackers/z-nile/rafts/active/R0001"},
		Members: []DoneMemberInfo{{ID: "c0001", DoneDir: "d", ActiveDir: "a", PromotedDir: "p"}},
	}
	var gotDir string
	var gotArgs []string
	var gotInput DoneValidateInput
	fake := func(code int, said string, startErr error) LuneRunner {
		return func(_ context.Context, dir string, _ []string, args ...string) (string, string, int, error) {
			gotDir, gotArgs = dir, append([]string(nil), args...)
			raw, err := os.ReadFile(args[len(args)-1])
			if err != nil {
				t.Fatalf("the input file is not readable while the check runs: %v", err)
			}
			if err := json.Unmarshal(raw, &gotInput); err != nil {
				t.Fatalf("the input file is not JSON: %v", err)
			}
			return "", said, code, startErr
		}
	}

	ok, said := ValidateDoneInTree(context.Background(), "/the/done/tree", nil, input, fake(0, "", nil))
	if !ok || said != "" {
		t.Fatalf("a passing check said ok=%v %q", ok, said)
	}
	if gotDir != "/the/done/tree" || strings.Join(gotArgs[:5], " ") != "run z-nile/proof-cache -- validate-done --json" {
		t.Errorf("ran %v in %q", gotArgs, gotDir)
	}
	if gotInput.Raft.ID != "R0001" || len(gotInput.Members) != 1 || gotInput.Members[0].PromotedDir != "p" || !gotInput.CheckResults {
		t.Errorf("the check was given %+v", gotInput)
	}
	if _, err := os.Stat(gotArgs[len(gotArgs)-1]); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the input file is left behind: %v", err)
	}

	ok, said = ValidateDoneInTree(context.Background(), ".", nil, input, fake(1, "z-nile/tests/acceptance/c0001/x.spec.luau: repo-fence banned token GIT_DIR\n", nil))
	if ok || !strings.Contains(said, "repo-fence banned token") {
		t.Errorf("a refusing check said ok=%v %q", ok, said)
	}

	ok, said = ValidateDoneInTree(context.Background(), ".", nil, input, fake(0, "", errors.New("lune: not found")))
	if ok || !strings.Contains(said, "could not run") {
		t.Errorf("a check that could not start said ok=%v %q: it must fail closed", ok, said)
	}
}

// TestProofCacheGateInputParity builds the gate key's input with Go and with Luau (the CLI's check-gate) from one
// repository on a layer branch whose ticket has its own acceptance specs, with a gate override set, and compares
// keys; and checks that Go's finish input selects the layer's own specs, as Luau's does.
func TestProofCacheGateInputParity(t *testing.T) {
	t.Parallel()
	lune, err := exec.LookPath("lune")
	if err != nil {
		t.Skip("no lune on PATH: the Luau side of the parity cannot run here")
	}
	top, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	cli := filepath.Join(top, "z-nile", "proof-cache.luau")
	if _, err := os.Stat(cli); err != nil {
		t.Skipf("no z-nile/proof-cache.luau at %s", cli)
	}
	rokit, err := os.ReadFile(filepath.Join(top, "rokit.toml"))
	if err != nil {
		t.Skipf("no rokit.toml at %s: the tool pins cannot resolve", top)
	}
	active := ".trackers/z-nile/issues/active/c0001"
	c := gittest.NewCheckouts(t, map[string]string{
		"rokit.toml":                         string(rokit),
		".gitignore":                         ".cache/\n",
		"z-nile/projects.toml":               fixtureRegistry,
		"z-nile/settings.toml":               "[tracker]\nmode = \"in-repo\"\n\n[gate]\nluau_specs = \"suspended\"\nmutants = \"suspended\"\n",
		"z-nile/lib/a.luau":                  "--!strict\nreturn 1\n",
		"z-nile/tests/tooling/a.spec.luau":   "--!strict\nreturn 1\n",
		"z-nile/tests/tooling/a.watch.txt":   "z-nile/lib/a.luau\n",
		active + "/c0001.md":                 "---\nid: c0001\ntype: chore\nslug: one\nraft: R0001\ndesign: ready\nstatus: active\n---\n# c0001\n",
		active + "/check.sh":                 "#!/usr/bin/env bash\n",
		active + "/acceptance/own.spec.luau": "--!strict\nreturn 1\n",
	})
	c.Git(c.Work, "checkout", "-q", "-b", "R0001/1/c0001")
	c.Commit(c.Work, "a source change", map[string]string{"z-nile/lib/a.luau": "--!strict\nreturn 2\n"})
	// the tool pins (stylua, selene, luau-lsp, rojo) come from the person's rokit store, as the gate's PATH has them; the
	// switches are the outer gate's, so a gate run with ZN_PROOF_CACHE=off does not turn this case into a SKIP (F1). Each
	// name is set once: Go reads a name's first value and the Luau child its last.
	set := map[string]string{
		"ZN_PROOF_CACHE":     "on",
		"ZN_PROOF_CACHE_DIR": filepath.Join(t.TempDir(), "proofs"),
		"ZN_LUAU_SPECS":      "run",
	}
	env := []string{}
	for _, kv := range c.Env {
		name, value, _ := strings.Cut(kv, "=")
		if _, mine := set[name]; mine {
			continue
		}
		if real, herr := os.UserHomeDir(); name == "PATH" && herr == nil {
			kv = "PATH=" + filepath.Join(real, ".rokit", "bin") + string(os.PathListSeparator) + value
		}
		env = append(env, kv)
	}
	for name, value := range set {
		env = append(env, name+"="+value)
	}
	ctx := context.Background()

	cmd := exec.CommandContext(ctx, lune, "run", cli, "--", "check-gate", "--projects", "z-nile", "--go-checks", "0", "--app-page", "0")
	cmd.Dir, cmd.Env = c.Work, env
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("check-gate: %v\n%s%s", err, out, stderr.String())
	}
	fields := strings.Fields(string(out))
	if strings.Contains(stderr.String(), "tool version pins") {
		t.Skipf("the toolchain is not installed here: %s", stderr.String())
	}
	if len(fields) < 2 || fields[0] != "MISS" {
		t.Fatalf("check-gate said %q (stderr %q)", out, stderr.String())
	}

	in, ok := ComputeGateInput(ctx, c.Work, env, []string{"z-nile"}, "", "")
	if !ok {
		t.Fatal("Go could not build the gate input")
	}
	in.GoChecks, in.AppPageWanted = false, false
	if in.GateState.EnvOverrides["ZN_LUAU_SPECS"] != "run" {
		t.Errorf("the override is not in Go's input: %+v", in.GateState.EnvOverrides)
	}
	if strings.Join(in.SelectedSpecs, " ") != "z-nile:tests/tooling/a.spec.luau" {
		t.Errorf("Go's gate selection is %v: the gate never selects a sequestered spec", in.SelectedSpecs)
	}
	// finish passes --own-acceptance (z-nile/lib/proofcache.luau's computeFinishInput): the layer's own sequestered
	// specs, read by the branch's own-specs reader, are in its selection (the Luau half is AC2's finish case)
	base := c.Git(c.Work, "merge-base", "HEAD", "main")
	fin, ok := ComputeFinishInput(ctx, c.Work, env, "c0001", active, base)
	if !ok {
		t.Fatal("Go could not build the finish input")
	}
	if !strings.Contains(strings.Join(fin.SelectedSpecs, "\n"), "acceptance/own.spec.luau") {
		t.Errorf("Go's finish selection misses the layer's own acceptance spec: %v", fin.SelectedSpecs)
	}
	// once the ticket has a watch file, it decides: one that names no changed path selects none of its specs
	c.Commit(c.Work, "a watch file that names another path", map[string]string{active + "/acceptance/watch.txt": "z-nile/lib/other.luau\n"})
	fin, ok = ComputeFinishInput(ctx, c.Work, env, "c0001", active, base)
	if !ok {
		t.Fatal("Go could not build the finish input")
	}
	if strings.Contains(strings.Join(fin.SelectedSpecs, "\n"), "acceptance/own.spec.luau") {
		t.Errorf("Go's finish selection has the layer's own spec though its watch file names no changed path: %v", fin.SelectedSpecs)
	}
	c.Git(c.Work, "reset", "-q", "--hard", "HEAD~1")

	key, ok := GateKey(in)
	if !ok {
		t.Fatal("Go could not key the gate input")
	}
	if key != fields[1] {
		raw, _ := json.MarshalIndent(in, "", "  ")
		t.Errorf("Luau key %s, Go key %s; Go's input:\n%s", fields[1], key, raw)
	}
}
