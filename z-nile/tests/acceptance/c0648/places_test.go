// c0648 AC4-AC8: the gate's selection and caches follow a game the shared game place mounts. Black-box and standard
// library only: every case runs the zn binary under test (ZN_C0648_BIN, built from this tree by check.sh) in a fixture
// repository of its own under ZN_C0648_CACHE (a folder under the checkout's .cache), committed as c0648@example.invalid.
// The fixture: the library arcade, a game pickman, portal whose games.project.json mounts pickman's src/shared,
// src/server and src/client, and snake, which mounts nothing.
package c0648

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const registry = `retired = []

[[project]]
name = "arcade"
root = ".trackers/arcade"

[[project]]
name = "pickman"
root = ".trackers/pickman"

[[project]]
name = "portal"
root = ".trackers/portal"

[[project]]
name = "snake"
root = ".trackers/snake"

[[project]]
name = "z-nile"
root = ".trackers/z-nile"
`

const games = `{ "name": "games", "tree": { "$className": "DataModel",
  "ReplicatedStorage": { "Arcade": { "$path": "../arcade/src/shared" },
    "Games": { "$className": "Folder", "pickman": { "$path": "../pickman/src/client" } },
    "Pickman": { "$path": "../pickman/src/shared" } },
  "ServerStorage": { "Arcade": { "$path": "../arcade/src/server" },
    "Games": { "$className": "Folder", "pickman": { "$path": "../pickman/src/server" } } },
  "ServerScriptService": { "Host": { "$path": "src/games/server" } },
  "StarterPlayer": { "StarterPlayerScripts": { "Dispatch": { "$path": "src/games/client" } } } } }`

// the same place without the game: what the shared game place was before a game was mounted
const emptyGames = `{ "name": "games", "tree": { "$className": "DataModel",
  "ServerStorage": { "Arcade": { "$path": "../arcade/src/server" } },
  "ServerScriptService": { "Host": { "$path": "src/games/server" } },
  "StarterPlayer": { "StarterPlayerScripts": { "Dispatch": { "$path": "src/games/client" } } } } }`

var files = map[string]string{
	"z-nile/projects.toml":           registry,
	"arcade/src/shared/Info.luau":    "return {}\n",
	"arcade/src/server/Host.luau":    "return {}\n",
	"pickman/src/shared/A.luau":      "return {}\n",
	"pickman/src/server/init.luau":   "return {}\n",
	"pickman/src/client/init.luau":   "return {}\n",
	"pickman/tests/unit/x.spec.luau": "return {}\n",
	"pickman/tests/unit/x.watch.txt": "pickman/tests/unit/x.spec.luau\n",
	"pickman/default.project.json": `{ "name": "pickman", "tree": { "$className": "DataModel",
  "ServerStorage": { "Games": { "$className": "Folder", "pickman": { "$path": "src/server" } } } } }`,
	"portal/default.project.json": `{ "name": "portal", "tree": { "$className": "DataModel",
  "ServerScriptService": { "Server": { "$path": "src/server" } },
  "ServerStorage": { "Arcade": { "$path": "../arcade/src/server" } } } }`,
	"portal/games.project.json":                games,
	"portal/src/server/X.luau":                 "return {}\n",
	"portal/src/games/server/Main.server.luau": "return nil\n",
	"portal/src/games/client/Main.client.luau": "return nil\n",
	"portal/tests/place/games.spec.luau":       "return {}\n",
	"portal/tests/place/games.watch.txt":       "portal/games.project.json\n",
	"portal/tests/unit/server.spec.luau":       "return {}\n",
	"portal/tests/unit/server.watch.txt":       "portal/src/server/X.luau\n",
	"snake/default.project.json": `{ "name": "snake", "tree": { "$className": "DataModel",
  "ServerScriptService": { "Server": { "$path": "src/server" } } } }`,
	"snake/src/server/S.luau": "return {}\n",
	"defs.d.luau":             "-- defs\n",
}

type fixture struct {
	t   *testing.T
	dir string
	bin string
}

// newFixture writes the fixture into a fresh folder under ZN_C0648_CACHE and commits it.
func newFixture(t *testing.T) *fixture {
	t.Helper()
	bin, cache := os.Getenv("ZN_C0648_BIN"), os.Getenv("ZN_C0648_CACHE")
	if bin == "" || cache == "" {
		t.Fatal("ZN_C0648_BIN and ZN_C0648_CACHE must name the zn under test and a folder under the checkout's .cache")
	}
	if !strings.Contains(filepath.ToSlash(cache), "/.cache/") {
		t.Fatalf("refusing to write outside a .cache folder: %s", cache)
	}
	if err := os.MkdirAll(cache, 0o755); err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp(cache, "fx-")
	if err != nil {
		t.Fatal(err)
	}
	if dir, err = filepath.EvalSymlinks(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	f := &fixture{t: t, dir: dir, bin: bin}
	for rel, text := range files {
		f.write(rel, text)
	}
	if top, err := os.ReadFile(filepath.Join(os.Getenv("ZN_C0648_TOP"), "rokit.toml")); err == nil {
		f.write("rokit.toml", string(top)) // the pinned tools the static and proof keys name
	}
	f.git("init", "-q", "-b", "main")
	f.commit("fixture")
	f.git("branch", "base")
	return f
}

func (f *fixture) write(rel, text string) {
	f.t.Helper()
	path := filepath.Join(f.dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

// env is a clean environment for the fixture: its own top, no wrapper of the real checkout on PATH, no git config of
// the caller's, and the two caches in the fixture.
func (f *fixture) env() []string {
	out := []string{}
	for _, kv := range os.Environ() {
		name := kv[:strings.IndexByte(kv, '=')]
		if strings.HasPrefix(name, "GIT_") || strings.HasPrefix(name, "ZN_") || name == "PATH" {
			continue
		}
		out = append(out, kv)
	}
	path := []string{}
	for _, d := range filepath.SplitList(os.Getenv("PATH")) {
		if !strings.HasSuffix(filepath.ToSlash(d), "/z-nile/bin") {
			path = append(path, d)
		}
	}
	return append(out, "PATH="+strings.Join(path, string(os.PathListSeparator)), "ZN_TOP="+f.dir, "ZN_CWD=",
		"GIT_CEILING_DIRECTORIES="+filepath.Dir(f.dir), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_TERMINAL_PROMPT=0", "ZN_LIVE=off", "PICKMAN_WATCH_NET=off",
		"ZN_STATIC_CACHE_DIR="+filepath.Join(f.dir, ".cache", "static"),
		"ZN_PROOF_CACHE_DIR="+filepath.Join(f.dir, ".cache", "proof"))
}

// gitPath is the git on PATH that is no wrapper of a checkout (z-nile/bin/git refuses what a dispatched step may not do).
func gitPath(t *testing.T) string {
	for _, d := range filepath.SplitList(os.Getenv("PATH")) {
		if strings.HasSuffix(filepath.ToSlash(d), "/z-nile/bin") {
			continue
		}
		if st, err := os.Stat(filepath.Join(d, "git")); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
			return filepath.Join(d, "git")
		}
	}
	t.Fatal("no git on PATH")
	return ""
}

func (f *fixture) git(args ...string) {
	f.t.Helper()
	cmd := exec.Command(gitPath(f.t), args...)
	cmd.Dir, cmd.Env = f.dir, f.env()
	if out, err := cmd.CombinedOutput(); err != nil {
		f.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func (f *fixture) commit(msg string) {
	f.t.Helper()
	f.git("add", "-A")
	f.git("-c", "user.name=c0648", "-c", "user.email=c0648@example.invalid", "commit", "-q", "-m", msg)
}

// zn runs the binary under test in the fixture: its standard output and exit code.
func (f *fixture) zn(args ...string) (string, int) {
	f.t.Helper()
	cmd := exec.Command(f.bin, args...)
	cmd.Dir, cmd.Env = f.dir, f.env()
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	code := 0
	if err != nil {
		exit, ok := err.(*exec.ExitError)
		if !ok {
			f.t.Fatalf("zn %v: %v", args, err)
		}
		code = exit.ExitCode()
	}
	if code != 0 || stderr.Len() > 0 {
		f.t.Logf("zn %v exited %d: %s", args, code, stderr.String())
	}
	return string(out), code
}

func lines(out string) []string {
	return strings.Fields(out)
}

func same(a, b []string) bool {
	return strings.Join(a, "\n") == strings.Join(b, "\n")
}

func TestStaticProjectsFollowMounts(t *testing.T) {
	f := newFixture(t)
	for _, c := range []struct {
		path string
		want []string
	}{
		{"pickman/src/shared/A.luau", []string{"pickman", "portal"}},
		{"pickman/src/server/init.luau", []string{"pickman", "portal"}},
		{"pickman/src/client/init.luau", []string{"pickman", "portal"}},
		{"pickman/tests/unit/x.spec.luau", []string{"pickman"}},
		{"pickman/src/serverx/B.luau", []string{"pickman"}},
		{"snake/src/server/S.luau", []string{"snake"}},
		{"portal/src/server/X.luau", []string{"portal"}},
	} {
		out, code := f.zn("affected", "--static", c.path)
		if code != 0 || !same(lines(out), c.want) {
			t.Errorf("affected --static %s = %q (exit %d), want %v", c.path, out, code, c.want)
		}
	}
	// without the mount the game's change is the game's alone
	f.write("portal/games.project.json", emptyGames)
	f.commit("unmount")
	if out, code := f.zn("affected", "--static", "pickman/src/server/init.luau"); code != 0 || !same(lines(out), []string{"pickman"}) {
		t.Errorf("affected --static without the mount = %q (exit %d), want [pickman]", out, code)
	}
	// a place that does not read refuses: the gate never guesses what a change reaches
	f.write("portal/games.project.json", "{ not json")
	if out, code := f.zn("affected", "--static", "pickman/src/server/init.luau"); code == 0 {
		t.Errorf("affected --static with an unreadable place = %q (exit 0), want a refusal", out)
	}
}

func TestAffectedSelectsTheMountingPlacesSpecs(t *testing.T) {
	f := newFixture(t)
	const place, unit = "portal/tests/place/games.spec.luau", "portal/tests/unit/server.spec.luau"
	for _, c := range []struct {
		path   string
		picked bool
	}{
		{"pickman/src/server/init.luau", true},
		{"pickman/src/shared/A.luau", true},
		{"pickman/tests/unit/x.spec.luau", false},
		{"snake/src/server/S.luau", false},
		{"portal/games.project.json", true},
	} {
		out, code := f.zn("affected", c.path)
		got := lines(out)
		has := func(s string) bool {
			for _, g := range got {
				if g == s {
					return true
				}
			}
			return false
		}
		if code != 0 || has(place) != c.picked || has(unit) {
			t.Errorf("affected %s = %q (exit %d): the place spec picked %v, want %v; the unit spec never", c.path, out, code, has(place), c.picked)
		}
	}
}

func TestPlaceDirs(t *testing.T) {
	f := newFixture(t)
	if out, code := f.zn("roots", "--place-dirs", "portal"); code != 0 ||
		out != "games.project.json\tsrc/games/client\ngames.project.json\tsrc/games/server\n" {
		t.Errorf("roots --place-dirs portal = %q (exit %d)", out, code)
	}
	for _, home := range []string{"snake", "pickman"} {
		if out, code := f.zn("roots", "--place-dirs", home); code != 0 || out != "" {
			t.Errorf("roots --place-dirs %s = %q (exit %d), want nothing", home, out, code)
		}
	}
	// a folder the default place maps is its own, even when another place maps it too
	f.write("portal/games.project.json", strings.Replace(games, `"Host": { "$path": "src/games/server" }`,
		`"Host": { "$path": "src/games/server" }, "Server": { "$path": "src/server" }`, 1))
	if out, code := f.zn("roots", "--place-dirs", "portal"); code != 0 ||
		out != "games.project.json\tsrc/games/client\ngames.project.json\tsrc/games/server\n" {
		t.Errorf("roots --place-dirs portal with a shared folder = %q (exit %d)", out, code)
	}
	if out, code := f.zn("roots", "--place-dirs", "nowhere"); code != 2 {
		t.Errorf("roots --place-dirs nowhere = %q (exit %d), want 2", out, code)
	}
	f.write("portal/games.project.json", "{ not json")
	if out, code := f.zn("roots", "--place-dirs", "portal"); code != 1 {
		t.Errorf("roots --place-dirs with an unreadable place = %q (exit %d), want 1", out, code)
	}
}

func TestStaticCacheKeysFollowMounts(t *testing.T) {
	f := newFixture(t)
	key := func(kind, home, project string) string {
		args := []string{"static-cache", "check", "--kind", kind, "--home", home}
		if project != "" {
			args = append(args, "--project-file", project)
		}
		if kind == "roblox" {
			args = append(args, "--defs", filepath.Join(f.dir, "defs.d.luau"))
		}
		out, code := f.zn(args...)
		fields := lines(out)
		if code != 0 || len(fields) != 2 {
			t.Fatalf("static-cache %v = %q (exit %d), want a verdict and a key", args, out, code)
		}
		return fields[1]
	}
	gamesBuild, defaultBuild := key("build", "portal", "portal/games.project.json"), key("build", "portal", "portal/default.project.json")
	roblox, snake := key("roblox", "portal", ""), key("build", "snake", "snake/default.project.json")
	f.write("pickman/src/server/init.luau", "return { changed = true }\n")
	if key("build", "portal", "portal/games.project.json") == gamesBuild {
		t.Error("an edit under a folder games.project.json mounts left that place's build key as it was")
	}
	if key("roblox", "portal", "") == roblox {
		t.Error("an edit under a folder portal's places mount left portal's Roblox types key as it was")
	}
	if key("build", "portal", "portal/default.project.json") != defaultBuild {
		t.Error("an edit under a folder only games.project.json mounts moved the default place's build key")
	}
	if key("build", "snake", "snake/default.project.json") != snake {
		t.Error("an edit in pickman moved the build key of snake, which mounts nothing")
	}
	// a place that does not read has no key, so no stored pass can be reused
	f.write("portal/games.project.json", "{ not json")
	if out, code := f.zn("static-cache", "check", "--kind", "build", "--home", "portal", "--project-file", "portal/games.project.json"); code != 0 || strings.TrimSpace(out) != "MISS" {
		t.Errorf("static-cache with an unreadable place = %q (exit %d), want a bare MISS", out, code)
	}
}

func TestProofBlastRadiusFollowsMounts(t *testing.T) {
	blast := func(f *fixture, project string) string {
		out, code := f.zn("proof-cache", "check-gate", "--projects", project, "--base", "base", "--defs", filepath.Join(f.dir, "defs.d.luau"))
		fields := lines(out)
		if code != 0 || len(fields) != 4 {
			t.Fatalf("proof-cache check-gate --projects %s = %q (exit %d), want a verdict, a key, a head and a blast digest", project, out, code)
		}
		return fields[3]
	}
	// the place that mounts a game goes with the game: a change under a mounted folder moves its blast radius
	f := newFixture(t)
	portal := blast(f, "portal")
	f.write("pickman/src/server/init.luau", "return { changed = true }\n")
	f.commit("a change in the mounted game")
	if blast(f, "portal") == portal {
		t.Error("a change under a folder portal mounts left portal's blast radius as it was")
	}
	// and the game goes with the place that mounts it: a change there that no spec watches moves the game's
	f = newFixture(t)
	pickman := blast(f, "pickman")
	f.write("portal/src/games/client/Main.client.luau", "return 1\n")
	f.commit("a change in the place that mounts the game")
	if blast(f, "pickman") == pickman {
		t.Error("a change to the place that mounts pickman left pickman's blast radius as it was")
	}
	// without the mount a change in the game leaves the place's blast radius as it was
	f = newFixture(t)
	f.write("portal/games.project.json", emptyGames)
	f.commit("unmount")
	f.git("branch", "-f", "base")
	portal = blast(f, "portal")
	f.write("pickman/src/server/init.luau", "return { changed = true }\n")
	f.commit("a change in the unmounted game")
	if blast(f, "portal") != portal {
		t.Error("a change in a game nothing mounts moved portal's blast radius")
	}
}
