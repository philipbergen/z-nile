package check

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
)

// TestCheckReusesItemCheckReceipt drives `zn check` through a miss (the check runs and a receipt is written), a hit
// (the check does not run), a tracker-only commit (still a hit), and a source change and a check.sh change (each a
// miss again): R0310 final-review-001 F4, the Go mirror's wiring of item-check receipts.
func TestCheckReusesItemCheckReceipt(t *testing.T) {
	t.Parallel()
	// affected: rokit.toml
	top, err := filepath.Abs("../../../../..")
	if err != nil {
		t.Fatal(err)
	}
	rokit, err := os.ReadFile(filepath.Join(top, "rokit.toml"))
	if err != nil {
		t.Skipf("no rokit.toml at %s: the tool pins cannot resolve", top)
	}
	issue := ".trackers/z-nile/issues/active/c0001"
	ran := filepath.Join(t.TempDir(), "ran.log")
	check := "#!/usr/bin/env bash\necho ran >> \"$CHECK_LOG\"\nexit 0\n"
	c := gittest.NewCheckouts(t, map[string]string{
		"rokit.toml":           string(rokit),
		".gitignore":           ".cache/\n",
		"z-nile/projects.toml": "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n",
		"z-nile/settings.toml": "[tracker]\nmode = \"in-repo\"\n\n[gate]\nluau_specs = \"suspended\"\n",
		"z-nile/lib/a.luau":    "--!strict\nreturn 1\n",
		issue + "/c0001.md":    "---\nid: c0001\ntype: chore\nslug: demo\nstatus: active\n---\n# c0001\n",
		issue + "/check.sh":    check,
	})
	// ZN_PROOF_CACHE is the outer gate's switch: a gate run with it off must not turn the hits below into misses
	env := gittest.Env(t, "ZN_PROOF_CACHE=on", "ZN_PROOF_CACHE_DIR="+filepath.Join(t.TempDir(), "proofs"), "CHECK_LOG="+ran, "ZN_LIVE=off")
	if real, herr := os.UserHomeDir(); herr == nil {
		for i, kv := range env {
			if strings.HasPrefix(kv, "PATH=") {
				env[i] = "PATH=" + filepath.Join(real, ".rokit", "bin") + string(os.PathListSeparator) + strings.TrimPrefix(kv, "PATH=")
			}
		}
	}
	for _, tool := range []string{"stylua", "selene", "luau-lsp", "rojo", "lune"} {
		cmd := exec.Command(tool, "--version")
		cmd.Dir, cmd.Env = c.Work, env
		if err := cmd.Run(); err != nil {
			t.Skipf("%s is not installed here (%v): no tool pins, so no receipt", tool, err)
		}
	}
	runs := func(t *testing.T) (int, string) {
		t.Helper()
		_ = os.Remove(ran)
		var out, errBuf bytes.Buffer
		if code := Run(context.Background(), guardutil.Env{RepoRoot: c.Work, Environ: env, Stdout: &out, Stderr: &errBuf}, []string{"c0001"}); code != 0 {
			t.Fatalf("zn check exit %d\n%s%s", code, out.String(), errBuf.String())
		}
		raw, _ := os.ReadFile(ran)
		return strings.Count(string(raw), "ran"), out.String()
	}

	if n, said := runs(t); n != 1 || strings.Contains(said, "proof-cache: hit") {
		t.Fatalf("the first check ran %d times and said %q: it is a miss", n, said)
	}
	if n, said := runs(t); n != 0 || !strings.Contains(said, "proof-cache: hit item-check c0001") {
		t.Fatalf("the second check ran %d times and said %q: it is a hit", n, said)
	}
	c.Commit(c.Work, "a tracker-only commit", map[string]string{issue + "/c0001.md": "---\nid: c0001\ntype: chore\nslug: demo\nstatus: active\n---\n# c0001\n\nmore notes\n"})
	if n, said := runs(t); n != 0 || !strings.Contains(said, "proof-cache: hit item-check c0001") {
		t.Fatalf("after a tracker-only commit the check ran %d times and said %q: it is still a hit", n, said)
	}
	c.Commit(c.Work, "a source change", map[string]string{"z-nile/lib/a.luau": "--!strict\nreturn 2\n"})
	if n, said := runs(t); n != 1 || strings.Contains(said, "proof-cache: hit") {
		t.Fatalf("after a source change the check ran %d times and said %q: it is a miss", n, said)
	}
	c.Commit(c.Work, "a check.sh change", map[string]string{issue + "/check.sh": check + "# changed\n"})
	if n, said := runs(t); n != 1 || strings.Contains(said, "proof-cache: hit") {
		t.Fatalf("after a check.sh change the check ran %d times and said %q: it is a miss", n, said)
	}
}
