// Package stage implements the tracker CLI `stage` command (f0618): it opens, shows and drops an item's worktree-free
// stage, <main>/.cache/plumbing/<id>/ with refs/zn/stage/<id>, from the main checkout.
package stage

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/gitx"
	"znile/internal/plumbing"
	"znile/internal/store"
)

const usage = "usage: stage <id> [--kind capture|prep|raft] | stage status <id> | stage drop <id>"

// Run executes `zn stage ...` in env and returns the process exit code.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	e := env.Normalized()
	pos, opts := cli.ParseFlags(args, nil)
	if err := run(ctx, e, pos, opts); err != nil {
		return stateutil.WriteErr(e.Stderr, "stage", err)
	}
	return 0
}

func run(ctx context.Context, e guardutil.Env, pos []string, opts map[string][]string) error {
	if len(pos) == 2 && (pos[0] == "status" || pos[0] == "drop") {
		return sub(ctx, e, pos[0], pos[1])
	}
	if len(pos) != 1 || !plumbing.ValidID(pos[0]) {
		return stateutil.CLIFail(usage)
	}
	id := pos[0]
	named := ""
	if v := opts["--kind"]; len(v) > 0 {
		named = v[len(v)-1]
	}
	kind, err := kindOf(ctx, e, id, named)
	if err != nil {
		return err
	}
	main, err := stateutil.StageMain(ctx, e)
	if err != nil {
		return err
	}
	meta, dir, err := plumbing.EnsureStage(ctx, main, e.Environ, kind, id)
	if err != nil {
		return stateutil.CLIFail(err.Error())
	}
	fmt.Fprintf(e.Stdout, "%s: %s stage at %s (%s from %s)\n", id, meta.Kind, dir+"/"+meta.ItemDir, meta.StageRef, meta.BaseSHA)
	return nil
}

// kindOf is the stage kind for id: the one --kind names, else raft for a raft, capture for an issue whose idea is
// unchallenged on origin/main, prep for any other issue.
func kindOf(ctx context.Context, e guardutil.Env, id, named string) (plumbing.Kind, error) {
	if named != "" {
		k := plumbing.Kind(named)
		if !plumbing.ValidKind(k) {
			return "", stateutil.CLIFailf("--kind %s is not capture, prep or raft", named)
		}
		return k, nil
	}
	if store.IsRaftID(id) {
		return plumbing.KindRaft, nil
	}
	listed, _, err := stateutil.OriginPaths(ctx, e.RepoRoot, e.Environ)
	if err != nil {
		return "", err
	}
	if p := stateutil.DocPath(listed, id); p != "" {
		if text, _, code, gerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show", "origin/main:"+p); gerr == nil && code == 0 {
			if cli.LenientFront(text)["idea"] == "unchallenged" {
				return plumbing.KindCapture, nil
			}
		}
	}
	return plumbing.KindPrep, nil
}

func sub(ctx context.Context, e guardutil.Env, verb, id string) error {
	if !plumbing.ValidID(id) {
		return stateutil.CLIFail(usage)
	}
	main, err := stateutil.StageMain(ctx, e)
	if err != nil {
		return err
	}
	meta, dir, found, err := plumbing.FindStage(main, id)
	if err != nil {
		return stateutil.CLIFail(err.Error())
	}
	if verb == "drop" {
		if err := plumbing.DropStage(ctx, main, e.Environ, id); err != nil {
			return stateutil.EngineErr(err)
		}
		if found {
			fmt.Fprintf(e.Stdout, "%s: dropped its %s stage\n", id, meta.Kind)
		} else {
			fmt.Fprintf(e.Stdout, "%s: no stage to drop\n", id)
		}
		return nil
	}
	if !found {
		fmt.Fprintf(e.Stdout, "%s: no stage\n", id)
		return nil
	}
	files, err := plumbing.ReadStageFiles(dir, meta)
	if err != nil {
		return stateutil.CLIFail(err.Error())
	}
	names := make([]string, 0, len(files))
	for p := range files {
		names = append(names, p)
	}
	sort.Strings(names)
	fmt.Fprintf(e.Stdout, "%s: %s stage at %s\n  ref %s, cut from origin/main %s at %s\n", id, meta.Kind, dir, meta.StageRef, short(meta.BaseSHA), meta.CreatedAt)
	if fresh, ferr := plumbing.FreshMain(ctx, main, e.Environ); ferr == nil && fresh != meta.BaseSHA {
		fmt.Fprintf(e.Stdout, "  origin/main has moved on to %s: the publish merges onto it\n", short(fresh))
	}
	fmt.Fprintf(e.Stdout, "  files: %s\n", strings.Join(names, ", "))
	return nil
}

func short(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}
