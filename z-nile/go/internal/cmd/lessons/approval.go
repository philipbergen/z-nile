package lessons

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"

	"znile/internal/approvallessons"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/query"
	"znile/internal/gitx"
	"znile/internal/plumbing"
	"znile/internal/projects"
	"znile/internal/store"
)

func runApproval(ctx context.Context, pos []string, flagOpts map[string][]string, opts query.Options, dir string, stdout, stderr io.Writer) int {
	usage := func(why string) int {
		fmt.Fprintf(stderr, "%s\n%s\n", why, lessonsUsage)
		return 2
	}

	limit := approvallessons.DefaultLimit
	if vals := flagOpts["--limit"]; len(vals) > 0 {
		if len(vals) > 1 {
			return usage("lessons --approval: --limit may only be passed once")
		}
		n, err := strconv.Atoi(vals[0])
		if err != nil || n <= 0 {
			return usage("lessons --approval: --limit must be a positive integer")
		}
		limit = n
	}

	reg, err := projects.Load(dir)
	if err != nil {
		fmt.Fprintf(stderr, "lessons --approval: %s\n", err.Error())
		return 1
	}

	var target approvallessons.Target
	matchOpts := approvallessons.MatchOptions{Limit: limit}
	if len(pos) == 1 && store.IsIssueID(pos[0]) {
		id := pos[0]
		doc, ok, lerr := loadTargetIssueDoc(ctx, dir, opts.Env, reg, id)
		if lerr != nil {
			fmt.Fprintf(stderr, "lessons --approval: %s: %s\n", id, lerr.Error())
			return 1
		}
		if !ok {
			fmt.Fprintf(stderr, "lessons --approval: %s: no such issue\n", id)
			return 1
		}
		target = approvallessons.TargetFromDoc(id, doc)
	} else {
		matchOpts.QueryWords = pos
	}

	records, warnings, err := approvallessons.LoadFromOrigin(ctx, dir, opts.Env, reg)
	for _, w := range warnings {
		fmt.Fprintf(stderr, "warning: %s\n", w)
	}
	if err != nil {
		fmt.Fprintf(stderr, "lessons --approval: %s\n", err.Error())
		return 1
	}

	patterns := approvallessons.Match(target, records, matchOpts)
	fmt.Fprint(stdout, approvallessons.FormatText(patterns))
	return 0
}

func loadTargetIssueDoc(ctx context.Context, dir string, env []string, reg projects.Registry, id string) (string, bool, error) {
	// 1. Open stage (ZN_STAGE_DIR or main checkout's .cache/plumbing/<id>/).
	stageDir := cli.EnvLookup(env, plumbing.StageDirEnv)
	if stageDir != "" {
		meta, err := plumbing.StageOf(stageDir, id)
		if err != nil {
			return "", false, err
		}
		p := filepath.Join(stageDir, filepath.FromSlash(meta.ItemDir), id+".md")
		if raw, rerr := os.ReadFile(p); rerr == nil {
			return string(raw), true, nil
		}
	} else {
		if main, merr := cli.MainRoot(ctx, dir, env); merr == nil {
			if in, ierr := cli.InMainCheckout(ctx, dir, env); ierr == nil && in {
				if meta, sDir, ok, ferr := plumbing.FindStage(main, id); ferr == nil && ok {
					p := filepath.Join(sDir, filepath.FromSlash(meta.ItemDir), id+".md")
					if raw, rerr := os.ReadFile(p); rerr == nil {
						return string(raw), true, nil
					}
				}
			}
		}
	}

	// 2. Current worktree tracker.
	if tr, err := store.OpenTracker(dir); err == nil {
		if item, ferr := tr.Find(id); ferr == nil && item != nil {
			if raw, rerr := os.ReadFile(filepath.Join(dir, filepath.FromSlash(item.Doc))); rerr == nil {
				return string(raw), true, nil
			}
		}
	}

	// 3. origin/main across all registered project roots.
	reader := gitx.SessionReader(ctx, gitx.ReaderOptions{
		Dir:   dir,
		Env:   env,
		Files: true,
	})
	if reader == nil {
		reader = gitx.NewReader(ctx, gitx.ReaderOptions{
			Dir:   dir,
			Env:   env,
			Files: true,
		})
		defer reader.Close()
	}
	if _, ok, err := reader.Resolve("origin/main"); err != nil || !ok {
		return "", false, nil
	}
	for _, root := range reg.Roots() {
		for _, rel := range []string{
			root + "/issues/" + id + "/" + id + ".md",
			root + "/issues/active/" + id + "/" + id + ".md",
			root + "/issues/done/" + id + "/" + id + ".md",
		} {
			if obj, ok, err := reader.Read("origin/main:" + rel); err == nil && ok {
				return string(obj.Data), true, nil
			}
		}
	}
	return "", false, nil
}
