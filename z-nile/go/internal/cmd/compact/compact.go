// Package compact is `./zn compact`: it numbers every item of the tracker again from 0001.
package compact

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"znile/internal/cmd/audit"
	"znile/internal/cmd/busy"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/idutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/stateutil"
	"znile/internal/fsx"
	"znile/internal/gitx"
	"znile/internal/projects"
)

// Deps is what compact asks of other packages: nothing.
type Deps struct{}

// Run renumbers the tracker as one commit in a worktree cut from origin/main. Branches in flight stop it, unless --force.
func Run(ctx context.Context, env guardutil.Env, args []string, _ Deps) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	e := env.Normalized()
	ctx, cancel := context.WithTimeout(ctx, idutil.Limit)
	defer cancel()
	_, opts := cli.ParseFlags(args, nil)
	_, force := opts["--force"]
	if err := run(ctx, e, force); err != nil {
		return stateutil.WriteErr(e.Stderr, "compact", err)
	}
	return 0
}

// auditErrors gives the lines of the audit's errors.
func auditErrors(ctx context.Context, env guardutil.Env) []string {
	var out []string
	for _, p := range audit.RunAudit(ctx, env.RepoRoot, env.Environ) {
		if p.Level == "error" {
			out = append(out, audit.Format(p))
		}
	}
	return out
}

func run(ctx context.Context, env guardutil.Env, force bool) error {
	root, environ := env.RepoRoot, env.Environ
	git := func(args ...string) (string, error) { return idutil.Git(ctx, root, environ, args...) }
	if err := cli.RefuseInMainCheckout(ctx, root, environ, "compact", "", ""); err != nil {
		return stateutil.CLIFail(err.Error())
	}
	if err := idutil.RefuseDirty(ctx, root, environ, "compact"); err != nil {
		return err
	}
	if _, err := git("fetch", "-q", "--prune", "origin"); err != nil {
		return err
	}
	base, err := git("rev-parse", "origin/main")
	if err != nil {
		return err
	}
	head, err := git("rev-parse", "HEAD")
	if err != nil {
		return err
	}
	if head != base {
		return stateutil.CLIFail("compact runs on a branch cut from origin/main with no commits of its own: HEAD is not origin/main")
	}
	branch, err := git("branch", "--show-current")
	if err != nil {
		return err
	}
	inFlight, err := busy.BusyRefs(ctx, root, environ, branch, nil)
	if err != nil {
		return err
	}
	if len(inFlight) > 0 && !force {
		return stateutil.CLIFailf("compact: these branches change a project root (.trackers/<project>/, ...) or tests/acceptance/: %s\n"+
			"land or delete them first, or pass --force and run ./zn remap on each", strings.Join(inFlight, ", "))
	}
	if problems := auditErrors(ctx, env); len(problems) > 0 {
		return stateutil.CLIFail("compact: the tracker tree has problems; fix them first:\n" + strings.Join(problems, "\n"))
	}

	reg, err := projects.Load(root)
	if err != nil {
		return err
	}
	found := query.ScanItems(root, reg)
	all := make([]string, 0, len(found))
	next := guardutil.Counter{Issue: 1, Raft: 1}
	for _, f := range found {
		all = append(all, f.ID)
		if f.Kind == "raft" {
			next.Raft++
		} else {
			next.Issue++
		}
	}
	idMap := idutil.Plan(all)
	err = idutil.KeepRecords(ctx, root, environ, idMap, func() error { return idutil.Apply(ctx, root, environ, idMap, found) })
	if err != nil {
		return err
	}
	phrase, err := stateutil.CryptoPhrase()
	if err != nil {
		return err
	}
	write := func(rel, text string) error {
		return fsx.ReplaceFile(filepath.Join(root, filepath.FromSlash(rel)), []byte(text), 0o644)
	}
	if err := write(guardutil.CounterFile, stateutil.FormatCounter(next, phrase)); err != nil {
		return err
	}
	for _, legacy := range guardutil.LegacyCounters {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(legacy)))
		if err != nil {
			continue
		}
		if _, live := guardutil.ParseCounter(string(raw)); live {
			if err := write(legacy, guardutil.Tombstone); err != nil {
				return err
			}
		}
	}
	header := fmt.Sprintf("./zn compact, %s, from origin/main %s", stateutil.TodayLocal(), base)
	if err := write(guardutil.MapFile, idutil.FormatMap(idMap, header)); err != nil {
		return err
	}
	if problems := auditErrors(ctx, env); len(problems) > 0 {
		return stateutil.CLIFail("compact: the result fails the audit (discard it with git reset --hard HEAD):\n" + strings.Join(problems, "\n"))
	}
	if err := idutil.CommitAll(ctx, root, environ, "tracker: compact ids"); err != nil {
		return err
	}
	// Do not mutate shared commonDir refs/zn/state/* or poke znlive from an unmerged compaction worktree:
	// origin/main:.trackers/compaction.txt is applied idempotently to refs/zn/state/{status,spend} post-merge
	// by `zn sync` and `znlive` once the compaction PR lands on origin/main.
	fmt.Fprintf(env.Stdout, "compacted %d issues and %d rafts; the map is in %s\n", next.Issue-1, next.Raft-1, guardutil.MapFile)
	if len(inFlight) > 0 {
		fmt.Fprintf(env.Stdout, "in flight: %s: on each, run ./zn remap before merging origin/main\n", strings.Join(inFlight, ", "))
	}
	return nil
}
