// c0648 AC2, the Go resolver's half: a file's @game requires resolve through the project file of its place folder
// that maps the file, default.project.json when it maps it or when no other place does, the first other place by name
// otherwise. check.sh copies this file beside graph.go in a copy of z-nile/go under the checkout's .cache (package
// watchmap) and runs it there; it calls only ResolvedRequires, which the watch capture and bootstrap use, over a
// fixture of its own under ZN_C0648_CACHE. graph.spec.luau holds the same rule for z-nile/tests/lib/graph.luau.
package watchmap

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var c0648Files = map[string]string{
	"arcade/src/server/Host.luau":  "return {}\n",
	"pickman/src/shared/A.luau":    "return {}\n",
	"pickman/src/server/init.luau": "return {}\n",
	"pickman/src/lobby/L.luau":     "return {}\n",
	"pickman/default.project.json": `{ "name": "pickman", "tree": { "$className": "DataModel",
  "ReplicatedStorage": { "Pickman": { "$path": "src/shared" } } } }`,
	"pickman/lobby.project.json": `{ "name": "lobby", "tree": { "$className": "DataModel",
  "ReplicatedStorage": { "Shared": { "$path": "src/shared" } },
  "ServerScriptService": { "Lobby": { "$path": "src/lobby" } } } }`,
	"portal/default.project.json": `{ "name": "portal", "tree": { "$className": "DataModel",
  "ServerScriptService": { "Server": { "$path": "src/server" } } } }`,
	"portal/games.project.json": `{ "name": "games", "tree": { "$className": "DataModel",
  "ReplicatedStorage": { "Pickman": { "$path": "../pickman/src/shared" } },
  "ServerStorage": { "Arcade": { "$path": "../arcade/src/server" },
    "Games": { "$className": "Folder", "pickman": { "$path": "../pickman/src/server" } } },
  "ServerScriptService": { "Host": { "$path": "src/games/server" } } } }`,
	"portal/src/server/X.luau":                 "return {}\n",
	"portal/src/games/server/Main.server.luau": "return nil\n",
	"snake/default.project.json": `{ "name": "snake", "tree": { "$className": "DataModel",
  "ServerScriptService": { "Server": { "$path": "src/server" } } } }`,
	"snake/src/server/S.luau": "return {}\n",
}

func c0648Root(t *testing.T) string {
	t.Helper()
	cache := os.Getenv("ZN_C0648_CACHE")
	if !strings.Contains(filepath.ToSlash(cache), "/.cache/") {
		t.Fatalf("ZN_C0648_CACHE must name a folder under the checkout's .cache, not %q", cache)
	}
	if err := os.MkdirAll(cache, 0o755); err != nil {
		t.Fatal(err)
	}
	root, err := os.MkdirTemp(cache, "owner-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	for rel, text := range c0648Files {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestC0648GameRequiresGoThroughTheMappingPlace(t *testing.T) {
	root := c0648Root(t)
	for _, c := range []struct{ from, req, want string }{
		// the shared game place's own file: the game it mounts and the library, through games.project.json
		{"portal/src/games/server/Main.server.luau", "@game/ServerStorage/Games/pickman", "pickman/src/server/init.luau"},
		{"portal/src/games/server/Main.server.luau", "@game/ReplicatedStorage/Pickman/A", "pickman/src/shared/A.luau"},
		{"portal/src/games/server/Main.server.luau", "@game/ServerStorage/Arcade/Host", "arcade/src/server/Host.luau"},
		// a file the default place maps resolves through it alone
		{"portal/src/server/X.luau", "@game/ServerStorage/Games/pickman", ""},
		// a file only a second place maps resolves through that place
		{"pickman/src/lobby/L.luau", "@game/ReplicatedStorage/Shared/A", "pickman/src/shared/A.luau"},
		{"pickman/src/lobby/L.luau", "@game/ReplicatedStorage/Pickman/A", ""},
		// a file both places map goes with default.project.json
		{"pickman/src/shared/A.luau", "@game/ReplicatedStorage/Shared/A", ""},
		// a home with only its default place resolves as before
		{"snake/src/server/X.luau", "@game/ServerScriptService/Server/S", "snake/src/server/S.luau"},
	} {
		got := ResolvedRequires(root, c.from, `local m = require("`+c.req+`")`+"\n")
		want := []string{}
		if c.want != "" {
			want = []string{c.want}
		}
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("%s requiring %s resolved to %q, want %q", c.from, c.req, got, want)
		}
	}
}
