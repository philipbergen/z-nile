package check

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
	"znile/internal/store"
)

func seedD0775PromoteFixture(t *testing.T, raftAccSpec string, doneFirst bool, withGit bool) (root string, env []string) {
	t.Helper()
	root = t.TempDir()
	binDir := filepath.Join(root, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Stub toolchain binaries so RunPromoteCheck exercises Go promotion, CheckSpecIsolation,
	// and proof-cache key computation offline under isolated HOME.
	for _, tool := range []string{"lune", "stylua", "selene", "luau-lsp", "rojo"} {
		stub := filepath.Join(binDir, tool)
		if err := os.WriteFile(stub, []byte("#!/usr/bin/env bash\necho '"+tool+" 1.0.0'\nexit 0\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(rel, content string, mode os.FileMode) {
		t.Helper()
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), mode); err != nil {
			t.Fatal(err)
		}
	}
	write("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n", 0o644)
	write("z-nile/settings.toml", "[tracker]\nmode = \"in-repo\"\n", 0o644)
	write("rokit.toml", "[tools]\nlune = \"lune-org/lune@0.8.9\"\nstylua = \"JohnnyMorganz/StyLua@2.0.0\"\nselene = \"Kampfkarren/selene@0.27.1\"\n", 0o644)
	write("z-nile/tests/tooling/existing.spec.luau", "--!strict\nlocal d = \".cache/d0775-collide\"\nreturn d\n", 0o644)
	write(".trackers/z-nile/rafts/active/R0010/R0010.md",
		"---\nid: R0010\ntype: chore\ntitle: Raft\nslug: raft\nissues: [c0001, c0002]\ndesign: ready\nrisk: normal\nstatus: active-a-b-c\n---\n\n# R0010\n", 0o644)
	write(".trackers/z-nile/rafts/active/R0010/check.sh", "#!/usr/bin/env bash\nexit 0\n", 0o755)
	if raftAccSpec != "" {
		write(".trackers/z-nile/rafts/active/R0010/acceptance/rc1.spec.luau", raftAccSpec, 0o644)
	}
	for _, id := range []string{"c0001", "c0002"} {
		state := "active"
		if doneFirst && id == "c0001" {
			state = "done"
		}
		write(".trackers/z-nile/issues/"+state+"/"+id+"/"+id+".md",
			"---\nid: "+id+"\ntype: chore\ntitle: "+id+"\nslug: "+id+"\nraft: R0010\ndepends_on: []\nemergent: false\ndesign: ready\nrisk: normal\nstatus: "+state+"-a-b-c\n---\n\n# "+id+"\n", 0o644)
		write(".trackers/z-nile/issues/"+state+"/"+id+"/check.sh", "#!/usr/bin/env bash\nexit 0\n", 0o755)
	}
	baseEnv := gittest.Env(t, "ZN_LIVE=off", "ZN_PROOF_CACHE=off")
	env = make([]string, 0, len(baseEnv)+1)
	pathSet := false
	for _, kv := range baseEnv {
		if strings.HasPrefix(kv, "PATH=") {
			env = append(env, "PATH="+binDir+string(os.PathListSeparator)+strings.TrimPrefix(kv, "PATH="))
			pathSet = true
		} else {
			env = append(env, kv)
		}
	}
	if !pathSet {
		env = append(env, "PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	}
	if withGit {
		gitRun := func(args ...string) {
			t.Helper()
			cmd := exec.Command(gittest.RealGit(t), args...)
			cmd.Dir = root
			cmd.Env = env
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("git %v failed: %v\n%s", args, err, out)
			}
		}
		origin := filepath.Join(t.TempDir(), "origin.git")
		gitRun("init", "-q", "--bare", "-b", "main", origin)
		gitRun("init", "-q", "-b", "main")
		gitRun("remote", "add", "origin", origin)
		gitRun("add", "-A")
		gitRun("commit", "-q", "-m", "seed")
		gitRun("push", "-q", "-u", "origin", "main")
	}
	return root, env
}

func mergePromoteEnv(base []string, overrides ...string) []string {
	drop := make(map[string]bool, len(overrides))
	for _, kv := range overrides {
		if k, _, ok := strings.Cut(kv, "="); ok {
			drop[k] = true
		}
	}
	out := make([]string, 0, len(base)+len(overrides))
	for _, kv := range base {
		k, _, ok := strings.Cut(kv, "=")
		if ok && drop[k] {
			continue
		}
		out = append(out, kv)
	}
	return append(out, overrides...)
}

func TestD0775AC1_PromotedItemsAndPromoteCheck(t *testing.T) {
	t.Parallel()
	const colliding = "--!strict\nlocal d = \".cache/d0775-collide\"\nreturn d\n"
	root, _ := seedD0775PromoteFixture(t, colliding, false, false)

	tracker, err := store.OpenTracker(root)
	if err != nil {
		t.Fatalf("open tracker: %v", err)
	}
	issue, err := tracker.Get("c0001")
	if err != nil {
		t.Fatalf("get c0001: %v", err)
	}
	gotIssue, err := deliveryutil.PromotedItems(tracker, *issue)
	if err != nil {
		t.Fatalf("PromotedItems(issue): %v", err)
	}
	if got := itemIDs(gotIssue); !reflect.DeepEqual(got, []string{"c0001"}) {
		t.Fatalf("PromotedItems(c0001) = %v, want [c0001]", got)
	}

	raft, err := tracker.Get("R0010")
	if err != nil {
		t.Fatalf("get R0010: %v", err)
	}
	gotRaft, err := deliveryutil.PromotedItems(tracker, *raft)
	if err != nil {
		t.Fatalf("PromotedItems(raft): %v", err)
	}
	if got := itemIDs(gotRaft); !reflect.DeepEqual(got, []string{"c0001", "c0002", "R0010"}) {
		t.Fatalf("PromotedItems(R0010) = %v, want [c0001 c0002 R0010]", got)
	}

	cases := []struct {
		name      string
		extraEnv  []string
		wantFail  bool
		wantInErr string
	}{
		{name: "plain non-early includes raft acceptance", wantFail: true, wantInErr: "d0775-collide"},
		{name: "all members with no ZN_BIND_EARLY includes raft acceptance", extraEnv: []string{"ZN_BIND_MEMBERS=c0001,c0002"}, wantFail: true, wantInErr: "d0775-collide"},
		{name: "ZN_BIND_EARLY=1 excludes raft acceptance", extraEnv: []string{"ZN_BIND_EARLY=1", "ZN_BIND_MEMBERS=c0001"}, wantFail: false},
		{name: "partial ZN_BIND_MEMBERS subset excludes raft acceptance", extraEnv: []string{"ZN_BIND_MEMBERS=c0001"}, wantFail: false},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tcRoot, tcEnv := seedD0775PromoteFixture(t, colliding, false, false)
			var out, errBuf bytes.Buffer
			runEnv := mergePromoteEnv(tcEnv, tc.extraEnv...)
			code := RunPromoteCheck(context.Background(), guardutil.Env{
				RepoRoot: tcRoot,
				Environ:  runEnv,
				Stdout:   &out,
				Stderr:   &errBuf,
			}, []string{"R0010"})
			if tc.wantFail {
				if code == 0 || !strings.Contains(errBuf.String(), tc.wantInErr) {
					t.Fatalf("expected failure containing %q, got code=%d stdout=%q stderr=%q", tc.wantInErr, code, out.String(), errBuf.String())
				}
				return
			}
			if code != 0 {
				t.Fatalf("expected pass, got code=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
			}
		})
	}

	t.Run("final landing after early through includes raft acceptance", func(t *testing.T) {
		t.Parallel()
		doneRoot, doneEnv := seedD0775PromoteFixture(t, colliding, true, false)
		var out, errBuf bytes.Buffer
		runEnv := mergePromoteEnv(doneEnv, "ZN_BIND_MEMBERS=c0002")
		code := RunPromoteCheck(context.Background(), guardutil.Env{
			RepoRoot: doneRoot,
			Environ:  runEnv,
			Stdout:   &out,
			Stderr:   &errBuf,
		}, []string{"R0010"})
		if code == 0 || !strings.Contains(errBuf.String(), "d0775-collide") {
			t.Fatalf("expected final landing after --through to include raft acceptance and fail on collision, got code=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
		}
	})

	t.Run("early run does not poison non-early promote-check proof cache", func(t *testing.T) {
		t.Parallel()
		gitRoot, gitEnv := seedD0775PromoteFixture(t, colliding, false, true)
		proofDir := t.TempDir()
		earlyEnv := mergePromoteEnv(gitEnv, "ZN_PROOF_CACHE=on", "ZN_PROOF_CACHE_DIR="+proofDir, "ZN_BIND_EARLY=1")
		var out, errBuf bytes.Buffer
		if code := RunPromoteCheck(context.Background(), guardutil.Env{
			RepoRoot: gitRoot,
			Environ:  earlyEnv,
			Stdout:   &out,
			Stderr:   &errBuf,
		}, []string{"R0010"}); code != 0 {
			t.Fatalf("expected early promote-check to pass, got code=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
		}
		out.Reset()
		errBuf.Reset()
		fullEnv := mergePromoteEnv(gitEnv, "ZN_PROOF_CACHE=on", "ZN_PROOF_CACHE_DIR="+proofDir)
		code := RunPromoteCheck(context.Background(), guardutil.Env{
			RepoRoot: gitRoot,
			Environ:  fullEnv,
			Stdout:   &out,
			Stderr:   &errBuf,
		}, []string{"R0010"})
		if code == 0 || !strings.Contains(errBuf.String(), "d0775-collide") {
			t.Fatalf("expected non-early promote-check to fail (early run must not poison proof cache), got code=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
		}
	})
}

func itemIDs(items []store.Item) []string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, it.ID)
	}
	return out
}
