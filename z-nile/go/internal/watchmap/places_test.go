package watchmap

import (
	"os"
	"path/filepath"
	"testing"

	"znile/internal/projects"
)

// tree is a repository under a temp folder holding the files given (repo-relative path to text).
func tree(t *testing.T, files map[string]string) (string, Reader) {
	t.Helper()
	root := t.TempDir()
	for p, text := range files {
		full := filepath.Join(root, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root, FileReader(root)
}

const defaultPlace = `{"tree":{"ReplicatedStorage":{"Demo":{"$path":"src/shared"}}}}`
const gamesPlace = `{"tree":{"ReplicatedStorage":{
	"Demo":{"$path":"src/shared"},
	"Game":{"$path":"../game/src/shared"},
	"Lib":{"$path":"../arcade/src/shared"},
	"Own":{"$path":"src/games"},
	"Gone":{"$path":"src/missing"},
	"Out":{"$path":"../unregistered/src"}}}}`

func mountFixture(t *testing.T) (string, Reader, projects.Registry) {
	root, r := tree(t, map[string]string{
		"demo/default.project.json": defaultPlace,
		"demo/games.project.json":   gamesPlace,
		"demo/src/shared/a.luau":    "",
		"demo/src/games/b.luau":     "",
		"game/src/shared/c.luau":    "",
		"arcade/src/shared/d.luau":  "",
		"unregistered/src/e.luau":   "",
	})
	reg := projects.Registry{Projects: []projects.Project{
		{Name: "demo", Home: "demo"}, {Name: "game", Home: "game"}, {Name: "arcade", Home: "arcade"}, {Name: "root", Home: "."},
	}}
	return root, r, reg
}

func files(places []Place) []string {
	out := []string{}
	for _, p := range places {
		out = append(out, p.File)
	}
	return out
}

func TestPlacesOfAndOwnerOf(t *testing.T) {
	t.Parallel()
	_, r := tree(t, map[string]string{
		"h/a.project.json":       `{"tree":{"A":{"$path":"src"}}}`,
		"h/default.project.json": `{"tree":{"D":{"$path":"src/shared"}}}`,
		"h/z.project.json":       `{"tree":{"Z":{"$path":"src/games"}}}`,
	})
	places, err := PlacesOf(r, "h")
	if err != nil {
		t.Fatal(err)
	}
	same(t, "order", files(places), "default.project.json", "a.project.json", "z.project.json")
	for file, want := range map[string]string{
		"h/src/shared/x.luau": "default.project.json",
		"h/src/games/x.luau":  "a.project.json",
		"h/other/x.luau":      "default.project.json",
	} {
		if got, ok := OwnerOf(places, file); !ok || got.File != want {
			t.Errorf("%s: owner %q %v, want %q", file, got.File, ok, want)
		}
	}
	if _, ok := OwnerOf(nil, "h/x"); ok {
		t.Error("no places own a file")
	}
	if places, err := PlacesOf(r, "absent"); err != nil || len(places) != 0 {
		t.Errorf("an absent home: %v, %v", places, err)
	}
}

func TestMounts(t *testing.T) {
	t.Parallel()
	_, r, reg := mountFixture(t)
	mounts, err := Mounts(r, reg)
	if err != nil {
		t.Fatal(err)
	}
	if len(mounts) != 1 || mounts[0] != (Mount{Mounter: "demo", Home: "demo", File: "games.project.json", Mounted: "game", Folder: "game/src/shared"}) {
		t.Fatalf("mounts: %+v", mounts)
	}
	same(t, "the mounter brings the mounted", MountedHomes([]string{"demo"}, mounts), "demo", "game")
	same(t, "the mounted brings the mounter", MountedHomes([]string{"game"}, mounts), "demo", "game")
	same(t, "an unrelated home", MountedHomes([]string{"arcade"}, mounts), "arcade")
	same(t, "every file", MountedFolders(mounts, "demo", ""), "game/src/shared")
	same(t, "the mounting file", MountedFolders(mounts, "demo", "games.project.json"), "game/src/shared")
	same(t, "another file", MountedFolders(mounts, "demo", "default.project.json"))
	same(t, "not a mounter", MountedFolders(mounts, "game", ""))

	for _, bad := range []string{"not json", `{"name":"x"}`} {
		_, r := tree(t, map[string]string{"demo/default.project.json": defaultPlace, "game/default.project.json": bad})
		if got, err := Mounts(r, reg); err == nil || err.Error() != "game/default.project.json is not a project file (JSON with a tree)" {
			t.Errorf("%q: %v, %v", bad, got, err)
		}
	}
}

func TestExtraDirs(t *testing.T) {
	t.Parallel()
	_, r, _ := mountFixture(t)
	places, err := PlacesOf(r, "demo")
	if err != nil {
		t.Fatal(err)
	}
	got := ExtraDirs(places, "demo", r.IsDir)
	if len(got) != 1 || got[0].File != "games.project.json" {
		t.Fatalf("extra: %+v", got)
	}
	// src/shared is default.project.json's, src/missing is no folder, the other homes' folders are theirs.
	same(t, "dirs", got[0].Dirs, "src/games")
}
