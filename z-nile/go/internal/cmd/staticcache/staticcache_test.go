package staticcache

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
	sc "znile/internal/staticcache"
)

func run(t *testing.T, root string, environ []string, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := Run(context.Background(), guardutil.Env{RepoRoot: root, Environ: environ, Stdout: &out, Stderr: &errOut}, args)
	return code, out.String(), errOut.String()
}

func write(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, text := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// fakeTools puts rojo, luau-lsp and lune stand-ins that print a version first on PATH.
func fakeTools(t *testing.T, extra ...string) []string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, ver := range map[string]string{"rojo": "Rojo 7.7.1", "luau-lsp": "1.70.1", "lune": "lune 0.10.5"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\necho '"+ver+"'\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return gittest.Env(t, append([]string{"PATH=" + bin + string(os.PathListSeparator) + gittest.CleanPath()}, extra...)...)
}

// repo is a git checkout with origin/main at its first commit.
func repo(t *testing.T, env []string, files map[string]string) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	gittest.Run(t, root, env, "init", "-q", "-b", "main")
	write(t, root, files)
	gittest.Run(t, root, env, "add", "-A")
	gittest.Run(t, root, env, "commit", "-q", "-m", "seed")
	gittest.Run(t, root, env, "update-ref", "refs/remotes/origin/main", "HEAD")
	return root
}

func TestStaticCacheUsageRefusals(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	cases := []struct {
		args []string
		msg  string
	}{
		{nil, "missing subcommand"},
		{[]string{"--"}, "missing subcommand"},
		{[]string{"nope"}, "unknown subcommand nope"},
		{[]string{"--", "nope"}, "unknown subcommand nope"},
		{[]string{"luau-targets"}, "luau-targets requires --mode and --dirs"},
		{[]string{"luau-targets", "--mode", "affected"}, "luau-targets requires --mode and --dirs"},
		{[]string{"luau-targets", "--dirs", "a"}, "luau-targets requires --mode and --dirs"},
		{[]string{"luau-targets", "--mode"}, "missing value for --mode"},
		{[]string{"luau-targets", "--mode", "affected", "--base"}, "missing value for --base"},
		{[]string{"luau-targets", "--x"}, "unknown flag --x"},
		{[]string{"luau-targets", "--dirs", "a", "--x"}, "unknown flag --x"},
		{[]string{"check"}, "--kind must be roblox, build, or lune"},
		{[]string{"check", "--kind", "nope", "--home", "x"}, "--kind must be roblox, build, or lune"},
		{[]string{"check", "--kind", "build"}, "missing --home"},
		{[]string{"check", "--kind", "build", "--home", ""}, "missing --home"},
		{[]string{"check", "--kind"}, "missing value for --kind"},
		{[]string{"check", "--home"}, "missing value for --home"},
		{[]string{"check", "--project-file"}, "missing value for --project-file"},
		{[]string{"check", "--defs"}, "missing value for --defs"},
		{[]string{"record", "--key"}, "missing value for --key"},
		{[]string{"check", "--x"}, "unknown flag --x"},
		{[]string{"record", "--kind", "lune", "--home", "z-nile"}, "record requires 64-hex --key"},
		{[]string{"record", "--kind", "lune", "--home", "z-nile", "--key", strings.Repeat("A", 64)}, "record requires 64-hex --key"},
	}
	for _, c := range cases {
		code, out, errOut := run(t, root, []string{"ZN_STATIC_CACHE=off"}, c.args...)
		want := "static-cache: " + c.msg + "\n" + usage + "\n"
		if code != 2 || out != "" || errOut != want {
			t.Errorf("%v: exit %d out %q err %q, want exit 2 err %q", c.args, code, out, errOut, want)
		}
	}
}

func TestStaticCacheOffSwitch(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "cache")
	env := []string{"ZN_STATIC_CACHE=off", "ZN_STATIC_CACHE_DIR=" + dir}
	if code, out, errOut := run(t, t.TempDir(), env, "check", "--kind", "lune", "--home", "z-nile"); code != 0 || out != "MISS\n" || errOut != "" {
		t.Errorf("check with the cache off: exit %d out %q err %q", code, out, errOut)
	}
	if code, out, errOut := run(t, t.TempDir(), env, "record", "--kind", "lune", "--home", "z-nile", "--key", strings.Repeat("a", 64)); code != 0 || out != "" || errOut != "" {
		t.Errorf("record with the cache off: exit %d out %q err %q", code, out, errOut)
	}
	if _, err := os.Lstat(dir); !os.IsNotExist(err) {
		t.Errorf("the off switch left %s: %v", dir, err)
	}
}

func TestLuauTargetsPlansChangedBlobs(t *testing.T) {
	t.Parallel()
	env := gittest.Env(t)
	root := repo(t, env, map[string]string{
		"pickman/src/a.luau":        "return 1\n",
		"pickman/src/same.luau":     "return 2\n",
		"pickman/tests/t.luau":      "return 3\n",
		"pickman/readme.md":         "x\n",
		"other/src/o.luau":          "return 4\n",
		"pickman/src/.cache/c.luau": "return 5\n",
	})
	dirs := []string{"--dirs", "pickman/src", "pickman/tests"}

	code, out, errOut := run(t, root, env, append([]string{"luau-targets", "--mode", "affected"}, dirs...)...)
	if code != 0 || out != "stylua\tempty\nselene\tempty\n" || errOut != "" {
		t.Errorf("no changes: exit %d out %q err %q", code, out, errOut)
	}

	write(t, root, map[string]string{
		"pickman/src/a.luau":        "return 10\n",
		"pickman/src/new.luau":      "return 11\n",
		"pickman/readme.md":         "y\n",
		"other/src/o.luau":          "return 40\n",
		"pickman/src/.cache/c.luau": "return 50\n",
	})
	want := "stylua\tfiles\tpickman/src/a.luau\nstylua\tfiles\tpickman/src/new.luau\n" +
		"selene\tfiles\tpickman/src/a.luau\nselene\tfiles\tpickman/src/new.luau\n"
	code, out, errOut = run(t, root, env, append([]string{"--", "luau-targets", "--mode", "affected"}, dirs...)...)
	if code != 0 || out != want || errOut != "" {
		t.Errorf("changed: exit %d out %q err %q, want %q", code, out, errOut, want)
	}

	// a commit on the branch counts too, with an explicit --base before --dirs or after them
	gittest.Run(t, root, env, "add", "-A")
	gittest.Run(t, root, env, "commit", "-q", "-m", "change")
	code, out, _ = run(t, root, env, "luau-targets", "--dirs", "pickman/src", "pickman/tests", "--mode", "affected", "--base", "origin/main")
	if code != 0 || out != want {
		t.Errorf("committed: exit %d out %q, want %q", code, out, want)
	}

	// a.luau put back to its base bytes in the working tree differs from HEAD, so git lists it, but its blob is the
	// base's: no tool reads it
	write(t, root, map[string]string{"pickman/src/a.luau": "return 1\n"})
	code, out, _ = run(t, root, env, append([]string{"luau-targets", "--mode", "affected"}, dirs...)...)
	if code != 0 || out != "stylua\tfiles\tpickman/src/new.luau\nselene\tfiles\tpickman/src/new.luau\n" {
		t.Errorf("reverted: exit %d out %q", code, out)
	}
	write(t, root, map[string]string{"pickman/src/a.luau": "return 10\n"})

	// a symlinked .luau whose target is unchanged is still listed (fail closed)
	if err := os.Symlink("a.luau", filepath.Join(root, "pickman/src/link.luau")); err != nil {
		t.Fatal(err)
	}
	code, out, _ = run(t, root, env, append([]string{"luau-targets", "--mode", "affected"}, dirs...)...)
	if code != 0 || !strings.Contains(out, "stylua\tfiles\tpickman/src/link.luau\n") {
		t.Errorf("symlink: exit %d out %q", code, out)
	}

	// stylua.toml changing sends stylua to the whole folders
	write(t, root, map[string]string{"stylua.toml": "indent_type = \"Tabs\"\n"})
	code, out, _ = run(t, root, env, append([]string{"luau-targets", "--mode", "affected"}, dirs...)...)
	if code != 0 || !strings.HasPrefix(out, "stylua\tfull\tpickman/src\nstylua\tfull\tpickman/tests\nselene\tfiles\t") {
		t.Errorf("stylua.toml: exit %d out %q", code, out)
	}

	code, out, _ = run(t, root, env, append([]string{"luau-targets", "--mode", "full"}, dirs...)...)
	if code != 0 || out != "stylua\tfull\tpickman/src\nstylua\tfull\tpickman/tests\nselene\tfull\tpickman/src\nselene\tfull\tpickman/tests\n" {
		t.Errorf("full: exit %d out %q", code, out)
	}

	// outside git every plan is full
	code, out, _ = run(t, t.TempDir(), env, "luau-targets", "--mode", "affected", "--dirs", "x")
	if code != 0 || out != "stylua\tfull\tx\nselene\tfull\tx\n" {
		t.Errorf("no git: exit %d out %q", code, out)
	}
}

func TestCheckAndRecordRoundTrip(t *testing.T) {
	t.Parallel()
	checkAndRecordRoundTrip(t)
}

// The session's gate switches never reach a fixture (gittest.Env drops them): the round trip is the same with the cache
// switched off and pointed elsewhere in this process's own environment (R0319 final-review-001 F3).
// serial: changes the process's environment (t.Setenv)
func TestCheckAndRecordRoundTripIgnoresTheSessionSwitches(t *testing.T) {
	for _, kv := range [][2]string{{"ZN_STATIC_CACHE", "off"}, {"ZN_STATIC_CACHE_DIR", "/nonexistent/static-pass"}, {"ZN_PROOF_CACHE", "off"}} {
		t.Setenv(kv[0], kv[1])
	}
	checkAndRecordRoundTrip(t)
}

func checkAndRecordRoundTrip(t *testing.T) {
	t.Helper()
	cache := filepath.Join(t.TempDir(), "c", "zn", "static-pass")
	env := fakeTools(t, "ZN_STATIC_CACHE_DIR="+cache)
	root := repo(t, env, map[string]string{
		"z-nile/projects.toml":         "[[project]]\nname = \"pickman\"\nroot = \"pickman/.trackers\"\n",
		"pickman/src/main.luau":        "return 1\n",
		"pickman/default.project.json": "{}\n",
		".luaurc":                      "{}\n",
		"rokit.toml":                   "[tools]\n",
		"z-nile/lib/x.luau":            "return 0\n",
	})
	args := []string{"--kind", "build", "--home", "pickman", "--project-file", "pickman/default.project.json"}
	code, out, errOut := run(t, root, env, append([]string{"check"}, args...)...)
	if code != 0 || !strings.HasPrefix(out, "MISS ") || errOut != "" {
		t.Fatalf("first check: exit %d out %q err %q", code, out, errOut)
	}
	key := strings.TrimSpace(strings.TrimPrefix(out, "MISS "))
	if !sc.IsHex64(key) {
		t.Fatalf("key %q", key)
	}
	if code, out, errOut := run(t, root, env, append([]string{"record", "--key", key}, args...)...); code != 0 || out != "" || errOut != "" {
		t.Fatalf("record: exit %d out %q err %q", code, out, errOut)
	}
	if code, out, _ := run(t, root, env, append([]string{"check"}, args...)...); code != 0 || out != "HIT "+key+"\n" {
		t.Errorf("second check: exit %d out %q", code, out)
	}
	// the receipt names its project file: another one misses with the same tree
	if code, out, _ := run(t, root, env, "check", "--kind", "build", "--home", "pickman"); code != 0 || out == "HIT "+key+"\n" || !strings.HasPrefix(out, "MISS ") {
		t.Errorf("other project file: exit %d out %q", code, out)
	}
	// a dirty edit in the home is another key; one outside it (z-nile, for a build) is not
	write(t, root, map[string]string{"z-nile/lib/x.luau": "return 9\n"})
	if code, out, _ := run(t, root, env, append([]string{"check"}, args...)...); code != 0 || out != "HIT "+key+"\n" {
		t.Errorf("edit outside the home: exit %d out %q", code, out)
	}
	write(t, root, map[string]string{"pickman/src/main.luau": "return 2\n"})
	if code, out, _ := run(t, root, env, append([]string{"check"}, args...)...); code != 0 || !strings.HasPrefix(out, "MISS ") || out == "MISS "+key+"\n" {
		t.Errorf("edit in the home: exit %d out %q", code, out)
	}
	// a roblox key needs the defs file: without it the check misses with no key
	if code, out, _ := run(t, root, env, "check", "--kind", "roblox", "--home", "pickman", "--defs", "nope.d.luau"); code != 0 || out != "MISS\n" {
		t.Errorf("roblox without defs: exit %d out %q", code, out)
	}
	write(t, root, map[string]string{".cache/defs.d.luau": "declare x: number\n"})
	if code, out, _ := run(t, root, env, "check", "--kind", "roblox", "--home", "pickman", "--defs", ".cache/defs.d.luau"); code != 0 || !strings.HasPrefix(out, "MISS ") || len(out) != len("MISS ")+65 {
		t.Errorf("roblox with defs: exit %d out %q", code, out)
	}
	// a missing tool is no key
	noTools := gittest.Env(t, "ZN_STATIC_CACHE_DIR="+cache, "PATH=/nonexistent")
	if code, out, _ := run(t, root, noTools, append([]string{"check"}, args...)...); code != 0 || out != "MISS\n" {
		t.Errorf("no rojo: exit %d out %q", code, out)
	}
	// home . needs the registry
	if err := os.Remove(filepath.Join(root, "z-nile/projects.toml")); err != nil {
		t.Fatal(err)
	}
	if code, out, _ := run(t, root, env, "check", "--kind", "lune", "--home", "."); code != 0 || out != "MISS\n" {
		t.Errorf("home . without a registry: exit %d out %q", code, out)
	}
}

// The disk half of the Luau spec's "validateReceipt, dirSafe, readHit, and writePass enforce schema and refuse symlinks".
func TestValidateReceiptDirSafeReadHitAndWritePassEnforceSchemaAndRefuseSymlinks(t *testing.T) {
	t.Parallel()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	key := strings.Repeat("a", 64)
	pf := "pickman/default.project.json"

	// Read on missing dir must create nothing and return false
	missing := filepath.Join(base, "does-not-exist")
	if readHit(missing, key, "build", "pickman", pf) {
		t.Errorf("readHit on a missing dir")
	}
	if _, err := os.Lstat(missing); !os.IsNotExist(err) {
		t.Errorf("readHit created %s", missing)
	}

	// Write and read back cleanly
	store := filepath.Join(base, "plain", "zn", "static-pass")
	if !writePass(store, key, "build", "pickman", pf) {
		t.Fatalf("writePass failed")
	}
	if !dirSafe(store, filepath.Join(base, "plain")) {
		t.Errorf("dirSafe refused a plain dir")
	}
	if !readHit(store, key, "build", "pickman", pf) {
		t.Errorf("readHit missed a written receipt")
	}
	if readHit(store, key, "lune", "pickman", pf) {
		t.Errorf("readHit hit another kind")
	}
	if st, err := os.Stat(filepath.Join(store, key+".json")); err != nil || st.Mode().Perm() != 0o600 {
		t.Errorf("receipt mode: %v %v", st, err)
	}

	// Symlinked ancestor refuses dirSafe and writePass
	if err := os.MkdirAll(filepath.Join(base, "real-target", "zn", "static-pass"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(base, "real-target"), filepath.Join(base, "sym-parent")); err != nil {
		t.Fatal(err)
	}
	symStore := filepath.Join(base, "sym-parent", "zn", "static-pass")
	if dirSafe(symStore, base) {
		t.Errorf("dirSafe passed a symlinked ancestor")
	}
	if dirSafe(symStore, "") {
		t.Errorf("dirSafe without a stop passed a symlinked ancestor")
	}
	if writePass(symStore, key, "build", "pickman", pf) {
		t.Errorf("writePass wrote through a symlinked ancestor")
	}
	if _, err := os.Lstat(filepath.Join(base, "real-target", "zn", "static-pass", key+".json")); !os.IsNotExist(err) {
		t.Errorf("writePass left a receipt behind the symlink")
	}

	// Symlinked receipt file refuses readHit
	if err := os.Remove(filepath.Join(store, key+".json")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "victim.json"), sc.EncodeReceipt(key, "build", "pickman", pf), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(base, "victim.json"), filepath.Join(store, key+".json")); err != nil {
		t.Fatal(err)
	}
	if readHit(store, key, "build", "pickman", pf) {
		t.Errorf("readHit followed a symlinked receipt")
	}

	// dirSafe refuses a dir outside its stop
	if dirSafe(store, filepath.Join(base, "elsewhere")) || dirSafe("", "") {
		t.Errorf("dirSafe passed a dir outside its stop or an empty one")
	}
	// a bad key is refused before any disk work
	if writePass(store, "nothex", "build", "pickman", pf) || readHit(store, "nothex", "build", "pickman", pf) {
		t.Errorf("a bad key passed")
	}
}
