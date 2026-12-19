// Package renumber is `./zn renumber`: it gives one item, or one copy of an id two items carry, another id.
package renumber

import (
	"context"
	"path/filepath"
	"strings"

	"fmt"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/idutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/stateutil"
	"znile/internal/gitx"
	"znile/internal/projects"
	"znile/internal/store"
)

// Deps is what renumber asks of other packages: nothing.
type Deps struct{}

const usage = "usage: renumber <old> [<new>] (same type prefix)"

// Run renames `<old>` to `<new>`, or to the next free number, with every reference to it. Given a folder it renames that copy alone and
// rewrites only inside it: every other reference means the other copy.
func Run(ctx context.Context, env guardutil.Env, args []string, _ Deps) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	e := env.Normalized()
	ctx, cancel := context.WithTimeout(ctx, idutil.Limit)
	defer cancel()
	if err := run(ctx, e, args); err != nil {
		return stateutil.WriteErr(e.Stderr, "renumber", err)
	}
	return 0
}

func run(ctx context.Context, env guardutil.Env, args []string) error {
	root, environ := env.RepoRoot, env.Environ
	if err := cli.RefuseInMainCheckout(ctx, root, environ, "renumber", "", ""); err != nil {
		return stateutil.CLIFail(err.Error())
	}
	pos, _ := cli.ParseFlags(args, nil)
	if len(pos) == 0 {
		return stateutil.CLIFail(usage)
	}
	reg, err := projects.Load(root)
	if err != nil {
		return err
	}
	tracker := store.NewTracker(root, reg)
	byDir := strings.Contains(pos[0], "/")
	var item store.Item
	if byDir {
		if item, err = itemAt(root, reg, pos[0]); err != nil {
			return err
		}
	} else {
		got, err := tracker.Get(pos[0])
		if err != nil {
			if strings.Contains(err.Error(), "duplicate id") {
				return stateutil.CLIFailf("%s\nrenumber one copy by its directory: ./zn renumber <directory> (not the one in done/)", err)
			}
			return stateutil.CLIFail(err.Error())
		}
		item = *got
	}

	old, to := item.ID, ""
	if len(pos) > 1 {
		to = pos[1]
		if to == "" || to[0] != old[0] {
			return stateutil.CLIFail(usage)
		}
		there, err := tracker.Find(to)
		if err != nil {
			return err
		}
		if there != nil {
			return stateutil.CLIFailf("%s already exists", to)
		}
	} else {
		n, err := nextNumber(ctx, env, reg, tracker, item.Kind)
		if err != nil {
			return err
		}
		if n > 9999 {
			return stateutil.CLIFail("no number above 9999 is free")
		}
		to = store.FormatID(old[:1], n)
	}
	dest := store.DirFor(item.Kind, item.State, to, item.Root)
	if guardutil.IsDir(filepath.Join(root, filepath.FromSlash(dest))) {
		return stateutil.CLIFailf("%s already exists", to)
	}

	idMap := map[string]string{old: to}
	err = idutil.KeepRecords(ctx, root, environ, idMap, func() error {
		tracked := idutil.Tracked(ctx, root, environ, item.Doc)
		if err := idutil.Move(ctx, root, environ, tracked, item.Dir, dest); err != nil {
			return err
		}
		if err := idutil.Move(ctx, root, environ, tracked, dest+"/"+old+".md", dest+"/"+to+".md"); err != nil {
			return err
		}
		if byDir {
			return idutil.RewriteUnder(filepath.Join(root, filepath.FromSlash(dest)), old, to)
		}
		// the stream reviews of this issue, in whichever raft's folder holds them, take the new id too
		var folders []string
		for _, f := range query.ScanItems(root, reg) {
			folders = append(folders, f.Path)
		}
		if err := idutil.MoveStreams(ctx, root, environ, folders, idMap); err != nil {
			return err
		}
		for _, r := range reg.Roots() {
			if dir := filepath.Join(root, filepath.FromSlash(r)); guardutil.IsDir(dir) {
				if err := idutil.RewriteUnder(dir, old, to); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if !byDir {
		pushRemote := stateutil.Publishing(ctx, root, environ, env.Stderr)
		if berr := stateutil.NewBus(env).RemapItemIDs(ctx, idMap, pushRemote, fmt.Sprintf("tracker: renumber %s -> %s", old, to)); berr != nil {
			return stateutil.CLIFailf("renumber: could not remap refs/zn/state/*: %v", berr)
		}
		stateutil.DefaultEmitter().Poke(ctx, env, "bus:remap", "")
	}
	fmt.Fprintf(env.Stdout, "%s -> %s\n", old, to)
	return nil
}

// itemAt reads an item from the folder a person names, without the store, which refuses an id that two folders carry.
func itemAt(root string, reg projects.Registry, arg string) (store.Item, error) {
	dir := strings.TrimRight(arg, "/")
	bad := stateutil.CLIFailf("renumber: %s is not an item directory (<root>/<issues|rafts>/[active/|done/]<id>)", arg)
	itemRoot, rest, ok := projects.RootOf(dir, reg.Roots())
	if !ok {
		return store.Item{}, bad
	}
	parts := strings.Split(rest, "/")
	state := store.StateBacklog
	if len(parts) == 3 {
		switch parts[1] {
		case "active":
			state = store.StateActive
		case "done":
			state = store.StateDone
		default:
			return store.Item{}, bad
		}
		parts = []string{parts[0], parts[2]}
	}
	if len(parts) != 2 {
		return store.Item{}, bad
	}
	kind, id := store.KindIssue, parts[1]
	if store.IsRaftID(id) {
		kind = store.KindRaft
	} else if !store.IsIssueID(id) {
		return store.Item{}, bad
	}
	if store.DirFor(kind, state, id, itemRoot) != dir || !guardutil.IsFile(filepath.Join(root, filepath.FromSlash(dir), id+".md")) {
		return store.Item{}, bad
	}
	if state == store.StateDone {
		var others []string
		for _, f := range query.ScanItems(root, reg) {
			if f.ID == id && f.Path != dir {
				others = append(others, f.Path)
			}
		}
		return store.Item{}, stateutil.CLIFailf(
			"renumber: %s is done (its specs are promoted under its id); renumber the copy that is not in done/: %s", dir, strings.Join(others, ", "))
	}
	return store.Item{ID: id, Kind: kind, State: state, Dir: dir, Doc: dir + "/" + id + ".md", Root: itemRoot}, nil
}

// nextNumber reserves the next number of kind on origin/main, or, with nothing to publish to, takes the counter's next free number (with
// no counter, the one above every id of kind) in the local tree and on origin/main as last fetched. It refuses when origin/main cannot be
// read there: a number not checked against it could collide again.
func nextNumber(ctx context.Context, env guardutil.Env, reg projects.Registry, tracker *store.Tracker, kind store.Kind) (int, error) {
	root, environ := env.RepoRoot, env.Environ
	space := "issue"
	if kind == store.KindRaft {
		space = "raft"
	}
	publishing := stateutil.Publishing(ctx, root, environ, env.Stderr)
	if err := stateutil.RefuseStale(ctx, root, environ, publishing); err != nil {
		return 0, err
	}
	if publishing {
		n, found, err := stateutil.ReserveIDOnOrigin(ctx, env, space, stateutil.LocalIDs(root, reg, space))
		if err != nil || found {
			return n, err
		}
	}
	origin, err := stateutil.OriginMainIDs(ctx, root, environ, kind)
	if err != nil {
		return 0, err
	}
	if !publishing {
		if c, ok := stateutil.LocalCounters(root); ok {
			return stateutil.NextFreeID(space, c, append(stateutil.LocalIDs(root, reg, space), origin...)), nil
		}
	}
	return tracker.NextAbove(kind, origin)
}
