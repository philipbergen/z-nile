package watchmap

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"znile/internal/gittest"
	"znile/internal/projects"
)

// Mounts at a revision reads that revision's project files, not the working tree's, and a git failure or an unreadable
// file is an error: the proof cache widens its radius on it (c0648 R7).
func TestMountsReadAtTheRevision(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	env := gittest.Env(t, "GIT_CEILING_DIRECTORIES="+filepath.Dir(root))
	write := func(p, text string) {
		t.Helper()
		full := filepath.Join(root, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	commit := func() {
		t.Helper()
		gittest.Run(t, root, env, "add", "-A")
		gittest.Run(t, root, env, "commit", "-q", "-m", "x")
	}
	reg := projects.Registry{Projects: []projects.Project{{Name: "demo", Home: "demo"}, {Name: "game", Home: "game"}}}
	ctx := context.Background()
	at := func(rev string) ([]Mount, error) { return Mounts(RevReader(ctx, root, env, rev), reg) }

	gittest.Run(t, root, env, "init", "-q")
	write("demo/games.project.json", `{"tree":{"ReplicatedStorage":{"Game":{"$path":"../game/src/shared"}}}}`)
	write("game/src/shared/a.luau", "")
	commit()
	write("demo/games.project.json", `{"tree":{}}`) // the working tree only

	got, err := at("HEAD")
	if err != nil || len(got) != 1 || got[0].Folder != "game/src/shared" {
		t.Fatalf("at HEAD: %v %v", got, err)
	}
	if now, err := Mounts(FileReader(root), reg); err != nil || len(now) != 0 {
		t.Fatalf("working tree: %v %v", now, err)
	}
	if got, err := at("no-such-rev"); err == nil {
		t.Fatalf("a rev that does not resolve read as %v", got)
	}
	write("demo/games.project.json", "not json")
	commit()
	if got, err := at("HEAD"); err == nil {
		t.Fatalf("an unreadable place read as %v", got)
	}
}

// Of two places other than the default that both map a file, the first by name owns it (c0648 R2).
func TestOwnerOfFirstOtherPlaceByName(t *testing.T) {
	t.Parallel()
	_, r := tree(t, map[string]string{
		"demo/default.project.json": defaultPlace,
		"demo/b.project.json":       `{"tree":{"ReplicatedStorage":{"B":{"$path":"src/games"}}}}`,
		"demo/a.project.json":       `{"tree":{"ReplicatedStorage":{"A":{"$path":"src/games"}}}}`,
	})
	places, err := PlacesOf(r, "demo")
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := OwnerOf(places, "demo/src/games/x.luau"); !ok || got.File != "a.project.json" {
		t.Fatalf("owner %q %v", got.File, ok)
	}
}
