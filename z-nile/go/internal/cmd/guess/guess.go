// Package guess implements the tracker CLI `guess` command (recording entries in an issue's guesses.md).
package guess

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/lessons"
	"znile/internal/cmd/query"
	"znile/internal/cmd/stateutil"
	"znile/internal/fsx"
	"znile/internal/gitx"
	"znile/internal/store"
)

const guessUsage = "usage: guess <issue-id> --step design|raft|build --open <text> --chose <text> --why <text> [--stage]"

// RenderGuesses serializes list into the canonical guesses.md format.
func RenderGuesses(list []query.Guess) string {
	return query.RenderGuesses(list)
}

// AppendGuess validates and appends one guess entry to existing guesses.md text, returning the updated file and assigned ID.
func AppendGuess(existing, step, when, open, chose, why string) (text string, id string, err error) {
	return query.AppendGuess(existing, step, when, open, chose, why)
}

// Run executes `zn guess <issue-id> --step ... --open ... --chose ... --why ...` in env and returns the process exit code.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	e := env.Normalized()
	pos, opts := cli.ParseFlags(args, map[string]bool{"--open": true, "--stage": false})
	if err := run(ctx, e, pos, opts); err != nil {
		return stateutil.WriteErr(e.Stderr, "guess", err)
	}
	return 0
}

func run(ctx context.Context, e guardutil.Env, pos []string, opts map[string][]string) error {
	for _, k := range guardutil.SortedKeys(opts) {
		if k != "--step" && k != "--open" && k != "--chose" && k != "--why" && k != "--stage" {
			return stateutil.CLIFailf("%s (unknown option %s)", guessUsage, k)
		}
	}
	if len(pos) != 1 {
		return stateutil.CLIFail(guessUsage)
	}
	id := pos[0]
	// f0618: a guess goes into the item's stage when it has one (ZN_STAGE_DIR, refused when it names another item's,
	// or <main>/.cache/plumbing/<id>/); with none, it is a worktree's, never the main checkout's.
	st, staged, serr := stateutil.FindStaged(ctx, e, id)
	if serr != nil {
		return serr
	}
	if !staged && len(opts["--stage"]) > 0 {
		return stateutil.CLIFailf("%s has no stage: open one with ./zn stage %s", id, id)
	}
	if !staged {
		if err := cli.RefuseInMainCheckout(ctx, e.RepoRoot, e.Environ, "guess", "", ""); err != nil {
			return stateutil.CLIFail(err.Error())
		}
	}
	base := e.RepoRoot
	tracker, err := store.OpenTracker(e.RepoRoot)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	if staged {
		base = st.Dir
		tracker = store.NewTracker(base, tracker.Registry)
	}
	var item *store.Item
	if store.IsIssueID(id) {
		item, err = tracker.Find(id)
		if err != nil {
			return stateutil.EngineErr(err)
		}
	}
	if item == nil {
		return stateutil.CLIFailf("%s is not an issue in this checkout", id)
	}
	if item.State == store.StateDone {
		return stateutil.CLIFailf("%s is done: nothing left to guess", id)
	}
	lastVal := func(name string) string {
		vals := opts[name]
		if len(vals) == 0 {
			return ""
		}
		return vals[len(vals)-1]
	}
	relPath := item.Dir + "/" + query.GuessesFile
	absPath := filepath.Join(base, filepath.FromSlash(relPath))
	existing := ""
	if raw, rerr := os.ReadFile(absPath); rerr == nil {
		existing = string(raw)
	}
	text, newID, aerr := AppendGuess(existing, lastVal("--step"), stateutil.TodayUTC(), lastVal("--open"), lastVal("--chose"), lastVal("--why"))
	if aerr != nil {
		return stateutil.CLIFailf("guess: %s", aerr.Error())
	}
	if err := fsx.ReplaceFile(absPath, []byte(text), 0o644); err != nil {
		return stateutil.EngineErr(err)
	}
	if staged {
		fmt.Fprintf(e.Stdout, "%s recorded for %s in its stage: it lands with the stage\n", newID, id)
	} else {
		fmt.Fprintf(e.Stdout, "%s recorded for %s: commit it with your work\n", newID, id)
	}
	if matched, merr := lessons.MatchingRuled(e.RepoRoot, lastVal("--open"), 3); merr == nil && len(matched) > 0 {
		fmt.Fprintln(e.Stdout, "related ruled lessons:")
		for _, l := range matched {
			label := l.Check
			if label == "" {
				label = l.Title
			}
			fmt.Fprintf(e.Stdout, "  - %s: %s\n", l.ID, label)
		}
	}
	return nil
}
