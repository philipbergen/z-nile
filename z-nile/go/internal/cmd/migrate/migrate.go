// Package migrate is `./zn migrate`: it gives a document that still carries its slug in its file name the name `<id>.md` and a
// `slug:` in its frontmatter.
package migrate

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/idutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/gitx"
	"znile/internal/projects"
	"znile/internal/store"
)

// Deps is what migrate asks of other packages: nothing.
type Deps struct{}

var legacyRe = regexp.MustCompile(`^([fdcR]\d{4})-(.+)\.md$`)

// Run converts every project's documents. It scans the folders itself: the store refuses the layout it is here to mend. It exits 1 when
// a document is left for a person.
func Run(ctx context.Context, env guardutil.Env, _ []string, _ Deps) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	e := env.Normalized()
	ctx, cancel := context.WithTimeout(ctx, idutil.Limit)
	defer cancel()
	left, err := run(ctx, e)
	if err != nil {
		return stateutil.WriteErr(e.Stderr, "migrate", err)
	}
	if left {
		return 1
	}
	return 0
}

func run(ctx context.Context, env guardutil.Env) (left bool, err error) {
	if err := cli.RefuseInMainCheckout(ctx, env.RepoRoot, env.Environ, "migrate", "", ""); err != nil {
		return false, stateutil.CLIFail(err.Error())
	}
	reg, err := projects.Load(env.RepoRoot)
	if err != nil {
		return false, err
	}
	tracker := store.NewTracker(env.RepoRoot, reg)
	for _, root := range reg.Roots() {
		for _, kind := range []string{"issues", "rafts"} {
			isID := store.IsIssueID
			if kind == "rafts" {
				isID = store.IsRaftID
			}
			for _, state := range []string{"", "active/", "done/"} {
				base := root + "/" + kind + "/" + state
				entries, err := os.ReadDir(filepath.Join(env.RepoRoot, filepath.FromSlash(base)))
				if errors.Is(err, fs.ErrNotExist) {
					continue
				}
				if err != nil {
					return false, err
				}
				for _, entry := range entries { // sorted by name
					if !isID(entry.Name()) || !guardutil.IsDir(filepath.Join(env.RepoRoot, filepath.FromSlash(base), entry.Name())) {
						continue
					}
					odd, err := item(ctx, env, tracker, base+entry.Name(), entry.Name())
					if err != nil {
						return false, err
					}
					left = left || odd
				}
			}
		}
	}
	return left, nil
}

// item converts the document in dir, the folder of the item id; odd says that it was left as it is.
func item(ctx context.Context, env guardutil.Env, tracker *store.Tracker, dir, id string) (odd bool, err error) {
	entries, err := os.ReadDir(filepath.Join(env.RepoRoot, filepath.FromSlash(dir)))
	if err != nil {
		return false, err
	}
	var legacy []string
	slug, hasNew := "", false
	for _, e := range entries {
		if e.Name() == id+".md" {
			hasNew = true
		} else if m := legacyRe.FindStringSubmatch(e.Name()); m != nil && m[1] == id {
			legacy = append(legacy, e.Name())
			slug = m[2]
		}
	}
	if len(legacy) == 0 {
		return false, nil
	}
	if hasNew || len(legacy) > 1 {
		fmt.Fprintf(env.Stderr, "%s: ambiguous documents: %s\n", dir, strings.Join(legacy, ", "))
		return true, nil
	}
	from, to := dir+"/"+legacy[0], dir+"/"+id+".md"
	raw, err := os.ReadFile(filepath.Join(env.RepoRoot, filepath.FromSlash(from)))
	if err != nil {
		return false, err
	}
	if !strings.HasPrefix(string(raw), "---\n") {
		// nothing to add the slug to
		fmt.Fprintf(env.Stderr, "%s: no frontmatter; add one (id, title, slug) by hand\n", from)
		return true, nil
	}
	if err := idutil.Move(ctx, env.RepoRoot, env.Environ, idutil.Tracked(ctx, env.RepoRoot, env.Environ, from), from, to); err != nil {
		return false, err
	}
	front, err := tracker.ReadFront(to)
	if err != nil {
		return false, err
	}
	if current, _ := front.Get("slug"); current == "" {
		if err := tracker.SetFront(to, "slug", slug); err != nil {
			return false, err
		}
	}
	fmt.Fprintf(env.Stdout, "%s -> %s\n", from, to)
	return false, nil
}
