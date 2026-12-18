// Package roots is `zn roots`: the project registry for the shell parts of the gate. It ports z-nile/roots.luau.
package roots

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"znile/internal/cmd/guardutil"
	"znile/internal/projects"
	"znile/internal/watchmap"
)

// Run prints every root, `--projects` the registry's rows, `--place-dirs <home>` a home's extra place folders, or
// `--luau-dirs [<name>...]` the folders the format and lint stages read. A registry that does not parse is exit 1, an unknown project exit 2: the gate never guesses its folders.
func Run(_ context.Context, env guardutil.Env, args []string) int {
	e := env.Normalized()
	reg, err := projects.Load(e.RepoRoot)
	if err != nil {
		fmt.Fprintf(e.Stderr, "z-nile/roots: %v\n", err)
		return 1
	}
	if len(args) > 0 && args[0] == "--" {
		args = args[1:]
	}
	form := ""
	if len(args) > 0 {
		form = args[0]
	}
	switch form {
	case "--projects":
		for _, p := range reg.Projects {
			fmt.Fprintf(e.Stdout, "%s\t%s\t%s\n", p.Name, p.Home, p.Root)
		}
	case "--place-dirs":
		// `<project file>\t<home-relative folder>` for each src/ folder only a place other than default.project.json maps:
		// the Roblox types stage checks it against that place's own sourcemap (c0648). A project file that does not read
		// is exit 1, a folder that is no project's home exit 2.
		if len(args) != 2 {
			fmt.Fprintf(e.Stderr, "z-nile/roots: --place-dirs takes one home\n")
			return 2
		}
		var p projects.Project
		ok := false
		for _, q := range reg.Projects {
			if q.Home == args[1] {
				p, ok = q, true
			}
		}
		if !ok {
			fmt.Fprintf(e.Stderr, "z-nile/roots: no project has the home %s in %s\n", args[1], projects.File)
			return 2
		}
		reader := watchmap.FileReader(e.RepoRoot)
		places, err := watchmap.PlacesOf(reader, p.Home)
		if err != nil {
			fmt.Fprintf(e.Stderr, "z-nile/roots: %v\n", err)
			return 1
		}
		for _, pd := range watchmap.ExtraDirs(places, p.Home, reader.IsDir) {
			for _, d := range pd.Dirs {
				fmt.Fprintf(e.Stdout, "%s\t%s\n", pd.File, d)
			}
		}
	case "--luau-dirs":
		for _, name := range args[1:] {
			if _, ok := reg.Named(name); !ok {
				fmt.Fprintf(e.Stderr, "z-nile/roots: no project %s in %s\n", name, projects.File)
				return 2
			}
		}
		fmt.Fprintln(e.Stdout, strings.Join(luauDirs(e.RepoRoot, reg, args[1:]), " "))
	default:
		for _, r := range reg.Roots() {
			fmt.Fprintln(e.Stdout, r)
		}
	}
	return 0
}

// luauDirs is the folders of the named projects (every project's without a name): a game's src, tests and scripts, the
// whole home of a project without a src folder, and each tracker root, which stylua skips unless it is named.
func luauDirs(root string, reg projects.Registry, names []string) []string {
	dirs := []string{}
	there := func(dir string) bool { return guardutil.IsDir(filepath.Join(root, dir)) }
	add := func(dir string) {
		if there(dir) && !slices.Contains(dirs, dir) {
			dirs = append(dirs, dir)
		}
	}
	for _, p := range reg.Projects {
		if len(names) > 0 && !slices.Contains(names, p.Name) {
			continue
		}
		prefix := ""
		if p.Home != "." {
			prefix = p.Home + "/"
		}
		if p.Home == "." || there(prefix+"src") {
			for _, dir := range []string{"src", "tests", "scripts"} {
				add(prefix + dir)
			}
		} else {
			add(p.Home)
		}
		if p.Root == projects.Legacy {
			add(p.Name)
		}
		if p.Name == "z-nile" {
			add("scripts")
		}
		if !slices.Contains(dirs, p.Root) {
			dirs = append(dirs, p.Root)
		}
	}
	return dirs
}
