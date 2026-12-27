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
	if !VerifyStagedDoneTree(ctx, c.Work, c.Env, land, "z-nile", reg, nil, DoneRaftInfo{}, members) {
		t.Fatal("a 1-to-1 promotion and a move to done/ was refused")
	}

	stage(t)
	c.Write(c.Work, map[string]string{promoted + "/x.spec.luau": "--!strict\nreturn 2\n"})
	c.Git(c.Work, "add", "-A")
	if VerifyStagedDoneTree(ctx, c.Work, c.Env, land, "z-nile", reg, nil, DoneRaftInfo{}, members) {
		t.Error("a promoted spec whose blob changed was accepted")
	}

	stage(t)
	c.Write(c.Work, map[string]string{"z-nile/lib/a.luau": "return 9\n"})
	c.Git(c.Work, "add", "-A")
	if VerifyStagedDoneTree(ctx, c.Work, c.Env, land, "z-nile", reg, nil, DoneRaftInfo{}, members) {
		t.Error("a staged source change outside the tracker was accepted")
	}

	stage(t)
	c.Write(c.Work, map[string]string{promoted + "/extra.spec.luau": "--!strict\nreturn 3\n"})
	c.Git(c.Work, "add", "-A")
	if VerifyStagedDoneTree(ctx, c.Work, c.Env, land, "z-nile", reg, nil, DoneRaftInfo{}, members) {
		t.Error("a promoted folder with a file the ticket never had was accepted")
	}

	// Raft-level acceptance promotion with synthesized watch.txt when active lacks watch.txt.
	raftActive := ".trackers/z-nile/rafts/active/R0001"
	raftDone := ".trackers/z-nile/rafts/done/R0001"
	raftPromoted := "z-nile/tests/acceptance/R0001"
	rc := gittest.NewCheckouts(t, map[string]string{
		"z-nile/projects.toml":                  fixtureRegistry,
		"z-nile/lib/a.luau":                     "return 1\n",
		raftActive + "/R0001.md":                "---\nid: R0001\n---\n",
		raftActive + "/acceptance/rc.spec.luau": "--!strict\nreturn 1\n",
	})
	rLand := rc.Git(rc.Work, "rev-parse", "HEAD")
	raftInfo := DoneRaftInfo{ID: "R0001", DoneDir: raftDone, ActiveDir: raftActive, PromotedDir: raftPromoted}
	stageRaft := func(withWatch bool, extra map[string]string) {
		t.Helper()
		rc.Git(rc.Work, "reset", "-q", "--hard", rLand)
		rc.Git(rc.Work, "clean", "-qfd")
		if err := os.MkdirAll(filepath.Join(rc.Work, filepath.FromSlash(raftPromoted)), 0o755); err != nil {
			t.Fatal(err)
		}
		rc.Git(rc.Work, "mv", raftActive+"/acceptance/rc.spec.luau", raftPromoted+"/rc.spec.luau")
		if withWatch {
			rc.Write(rc.Work, map[string]string{raftPromoted + "/watch.txt": "z-nile/lib/a.luau\n"})
		}
		if len(extra) > 0 {
			rc.Write(rc.Work, extra)
		}
		if err := os.MkdirAll(filepath.Join(rc.Work, filepath.FromSlash(filepath.Dir(raftDone))), 0o755); err != nil {
			t.Fatal(err)
		}
		rc.Git(rc.Work, "mv", raftActive, raftDone)
		rc.Git(rc.Work, "add", "-A")
	}
	stageRaft(true, nil)
	if !VerifyStagedDoneTree(ctx, rc.Work, rc.Env, rLand, "z-nile", reg, nil, raftInfo, nil) {
		t.Error("raft promotion with synthesized watch.txt was refused")
	}
	stageRaft(true, map[string]string{raftPromoted + "/extra.spec.luau": "--!strict\nreturn 2\n"})
	if VerifyStagedDoneTree(ctx, rc.Work, rc.Env, rLand, "z-nile", reg, nil, raftInfo, nil) {
		t.Error("raft promotion with extra unmatched file was accepted")
	}
	stageRaft(true, nil)
	if VerifyStagedDoneTree(ctx, rc.Work, rc.Env, rLand, "z-nile", reg, nil, DoneRaftInfo{ID: "R0001", DoneDir: raftDone, ActiveDir: "", PromotedDir: raftPromoted}, nil) {
		t.Error("raft promotion with empty ActiveDir and non-empty PromotedDir was accepted")
	}

	// Negative guard: tampering with a pre-existing raft acceptance/watch.txt must fail closed.
	wrc := gittest.NewCheckouts(t, map[string]string{
		"z-nile/projects.toml":                  fixtureRegistry,
		"z-nile/lib/a.luau":                     "return 1\n",
		raftActive + "/R0001.md":                "---\nid: R0001\n---\n",
		raftActive + "/acceptance/rc.spec.luau": "--!strict\nreturn 1\n",
		raftActive + "/acceptance/watch.txt":    "z-nile/lib/a.luau\n",
	})
	wLand := wrc.Git(wrc.Work, "rev-parse", "HEAD")
	if err := os.MkdirAll(filepath.Join(wrc.Work, filepath.FromSlash(raftPromoted)), 0o755); err != nil {
		t.Fatal(err)
	}
	wrc.Git(wrc.Work, "mv", raftActive+"/acceptance/rc.spec.luau", raftPromoted+"/rc.spec.luau")
	wrc.Git(wrc.Work, "mv", raftActive+"/acceptance/watch.txt", raftPromoted+"/watch.txt")
	wrc.Write(wrc.Work, map[string]string{raftPromoted + "/watch.txt": "z-nile/lib/tampered.luau\n"})
	if err := os.MkdirAll(filepath.Join(wrc.Work, filepath.FromSlash(filepath.Dir(raftDone))), 0o755); err != nil {
		t.Fatal(err)
	}
	wrc.Git(wrc.Work, "mv", raftActive, raftDone)
	wrc.Git(wrc.Work, "add", "-A")
	if VerifyStagedDoneTree(ctx, wrc.Work, wrc.Env, wLand, "z-nile", reg, nil, raftInfo, nil) {
		t.Error("raft promotion tampering with pre-existing acceptance/watch.txt was accepted")
	}

	// Negative guard: synthesizing watch.txt when raft acceptance/ has no *.spec.luau must fail closed.
	trc := gittest.NewCheckouts(t, map[string]string{
		"z-nile/projects.toml":             fixtureRegistry,
		"z-nile/lib/a.luau":                "return 1\n",
		raftActive + "/R0001.md":           "---\nid: R0001\n---\n",
		raftActive + "/acceptance/rc1.txt": "hello\n",
	})
	tLand := trc.Git(trc.Work, "rev-parse", "HEAD")
	if err := os.MkdirAll(filepath.Join(trc.Work, filepath.FromSlash(raftPromoted)), 0o755); err != nil {
		t.Fatal(err)
	}
	trc.Git(trc.Work, "mv", raftActive+"/acceptance/rc1.txt", raftPromoted+"/rc1.txt")
	trc.Write(trc.Work, map[string]string{raftPromoted + "/watch.txt": "z-nile/lib/a.luau\n"})
	if err := os.MkdirAll(filepath.Join(trc.Work, filepath.FromSlash(filepath.Dir(raftDone))), 0o755); err != nil {
		t.Fatal(err)
	}
	trc.Git(trc.Work, "mv", raftActive, raftDone)
	trc.Git(trc.Work, "add", "-A")
	if VerifyStagedDoneTree(ctx, trc.Work, trc.Env, tLand, "z-nile", reg, nil, raftInfo, nil) {
		t.Error("raft promotion synthesizing watch.txt without *.spec.luau was accepted")
	}
}

func TestProofCacheDoneRulesInTree(t *testing.T) {
	t.Parallel()
	input := DoneRuleInput{
		Root: ".", Roots: []string{".trackers/z-nile"},
		Files: []DoneRuleFile{{Path: "z-nile/tests/acceptance/c0001/x.spec.luau", Text: "--!strict\n", Fence: true, Requires: true}},
	}
	var gotDir string
	var gotArgs []string
	var gotInput DoneRuleInput
	fake := func(code int, stdout, said string, startErr error) LuneRunner {
		return func(_ context.Context, dir string, _ []string, args ...string) (string, string, int, error) {
			gotDir, gotArgs = dir, append([]string(nil), args...)
			raw, err := os.ReadFile(args[len(args)-1])
			if err != nil {
				t.Fatalf("the input file is not readable while the check runs: %v", err)
			}
			if err := json.Unmarshal(raw, &gotInput); err != nil {
				t.Fatalf("the input file is not JSON: %v", err)
			}
			return stdout, said, code, startErr
		}
	}

	// Lune writes an empty table as {}: an empty list either way
	facts, err := DoneRulesInTree(context.Background(), "/the/done/tree", nil, input,
		fake(0, `{"files":[{"fence":{},"unresolved":["./x"],"dynamic":true}],"sharedCacheDirs":["a","b"]}`, "", nil))
	if err != nil {
		t.Fatalf("a passing run failed: %v", err)
	}
	if len(facts.Files) != 1 || len(facts.Files[0].Fence) != 0 || strings.Join(facts.Files[0].Unresolved, ",") != "./x" ||
		!facts.Files[0].Dynamic || strings.Join(facts.SharedCacheDirs, ",") != "a,b" {
		t.Errorf("decoded %+v", facts)
	}
	// the harness's CLI beside the rules it reads (c0524 G9, G22), the input file its one argument after --json
	if gotDir != "/the/done/tree" || len(gotArgs) != 4 || strings.Join(gotArgs[:3], " ") != "run z-nile/tests/validate-done --json" {
		t.Errorf("ran %v in %q", gotArgs, gotDir)
	}
	if gotInput.Root != "." || len(gotInput.Files) != 1 || gotInput.Files[0].Text != "--!strict\n" || !gotInput.Files[0].Requires {
		t.Errorf("the rule owners were given %+v", gotInput)
	}
	if _, err := os.Stat(gotArgs[len(gotArgs)-1]); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the input file is left behind: %v", err)
	}

	// no files: Lune writes the empty verdict list as {}
	if facts, err := DoneRulesInTree(context.Background(), ".", nil, DoneRuleInput{Root: "."}, fake(0, `{"files":{},"sharedCacheDirs":{}}`, "", nil)); err != nil || len(facts.Files) != 0 {
		t.Errorf("an empty answer: %+v %v", facts, err)
	}

	for name, run := range map[string]LuneRunner{
		"refused":           fake(2, "", "validate-done: usage", nil),
		"cannot start":      fake(0, "", "", errors.New("lune: not found")),
		"not json":          fake(0, "fence", "", nil),
		"too few verdicts":  fake(0, `{"files":[],"sharedCacheDirs":[]}`, "", nil),
		"a list not a list": fake(0, `{"files":[{"fence":{"a":1}}],"sharedCacheDirs":[]}`, "", nil),
	} {
		if _, err := DoneRulesInTree(context.Background(), ".", nil, input, run); err == nil || !strings.Contains(err.Error(), "validate-done") {
			t.Errorf("%s: err %v, want a failure naming validate-done: it must fail closed", name, err)
		}
	}
}

// TestProofCacheGateInputParity builds the gate key's input with Go and with Luau (the CLI's check-gate) from one
// repository on a layer branch whose ticket has its own acceptance specs, with a gate override set, and compares
// keys; and checks that Go's finish input selects the layer's own specs, as Luau's does.
func TestProofCacheGateInputParity(t *testing.T) {
	t.Parallel()
	// The Luau half (z-nile/proof-cache.luau) runs only where it still exists: since c0524 the tree has none, and the Go
	// half's selection and finish checks below run alone (the key's Luau parity is pinned in internal/cmd/proofcache).
	// affected: rokit.toml
	top, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	cli := filepath.Join(top, "z-nile", "proof-cache.luau")
	lune, lerr := exec.LookPath("lune")
	_, serr := os.Stat(cli)
	withLuau := lerr == nil && serr == nil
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

	var fields []string
	if withLuau {
		cmd := exec.CommandContext(ctx, lune, "run", cli, "--", "check-gate", "--projects", "z-nile", "--go-checks", "0", "--app-page", "0")
		cmd.Dir, cmd.Env = c.Work, env
		var stderr strings.Builder
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("check-gate: %v\n%s%s", err, out, stderr.String())
		}
		fields = strings.Fields(string(out))
		if strings.Contains(stderr.String(), "tool version pins") {
			t.Skipf("the toolchain is not installed here: %s", stderr.String())
		}
		if len(fields) < 2 || fields[0] != "MISS" {
			t.Fatalf("check-gate said %q (stderr %q)", out, stderr.String())
		}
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
	if withLuau && key != fields[1] {
		raw, _ := json.MarshalIndent(in, "", "  ")
		t.Errorf("Luau key %s, Go key %s; Go's input:\n%s", fields[1], key, raw)
	}
}
