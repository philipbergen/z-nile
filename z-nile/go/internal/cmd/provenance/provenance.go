// Package provenance implements the native Go handler for `./zn provenance`.
package provenance

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/gitx"
	"znile/internal/publish"
	"znile/internal/store"
	"znile/internal/workprofile"
)

const usageLine = "usage: provenance record <id> unblocked|confirmed|ranked [--actor <actor>] [--detail <k=v>]"

// Run executes `./zn provenance` and returns its CLI exit code.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	e := env.Normalized()
	if err := run(ctx, e, args); err != nil {
		return stateutil.WriteErr(e.Stderr, "provenance", err)
	}
	return 0
}

func run(ctx context.Context, e guardutil.Env, args []string) error {
	pos, opts := cli.ParseFlags(args, nil)
	if len(pos) == 0 || pos[0] != "record" {
		return stateutil.CLIFail(usageLine)
	}
	return recordRow(ctx, e, pos[1:], opts)
}

func recordRow(ctx context.Context, e guardutil.Env, pos []string, opts map[string][]string) error {
	if err := cli.RefuseInMainCheckout(ctx, e.RepoRoot, e.Environ, "provenance record", "", ""); err != nil {
		return stateutil.CLIFail(err.Error())
	}
	pub := stateutil.Publishing(ctx, e.RepoRoot, e.Environ, e.Stderr)
	if !pub {
		return stateutil.CLIFail("provenance record needs an origin remote (PICKMAN_PUBLISH=0 disables it)")
	}
	if len(pos) < 2 || !(store.IsIssueID(pos[0]) || store.IsRaftID(pos[0])) {
		return stateutil.CLIFailf(
			"usage: provenance record <id> <%s> [--actor <actor>] [--detail <k=v>]",
			strings.Join(stateutil.ProvenancePublishedEvents, "|"),
		)
	}
	id, event := pos[0], pos[1]
	if !slices.Contains(stateutil.ProvenancePublishedEvents, event) {
		return stateutil.CLIFailf(
			"record publishes %s only, not %s: the other events are written by their own commands",
			strings.Join(stateutil.ProvenancePublishedEvents, ", "),
			event,
		)
	}
	actor, err := stateutil.LiveActor(ctx, e.RepoRoot, e.Environ, opts)
	if err != nil {
		return err
	}
	detail := ""
	if vals := opts["--detail"]; len(vals) > 0 {
		detail = vals[0]
	}
	if prof, _ := workprofile.RawFromEnv(e.Environ); prof != "" {
		detail = workprofile.StampProvenanceDetail(detail, prof)
	}
	when := stateutil.NowProvenanceUTC()
	if err := stateutil.RefuseStale(ctx, e.RepoRoot, e.Environ, pub); err != nil {
		return err
	}
	build := func(snap publish.Snapshot) ([]publish.Change, error) {
		doc := stateutil.DocPath(snap.Paths, id)
		if doc == "" {
			return nil, fmt.Errorf("%s is not on origin/main", id)
		}
		if strings.Contains(doc, "/done/") {
			return nil, fmt.Errorf("record refuses %s: it is done, and a done item's record is written in a pull request, never published", id)
		}
		if strings.Contains(doc, "/active/") && event != "unblocked" {
			return nil, fmt.Errorf("record refuses %s: it is active, and only an unblocked row is published for it, not %s", id, event)
		}
		rec := doc[:strings.LastIndexByte(doc, '/')+1] + "provenance.md"
		existing, hasExisting, rerr := snap.Read(rec)
		if rerr != nil {
			// As the Luau's pcall does: an unreadable record is treated as no record yet. That fails safe, since the
			// publish guard refuses a provenance.md that does not extend origin's append-only.
			existing = ""
			hasExisting = false
		}
		text, perr := stateutil.RecordProvenance(existing, hasExisting, id, event, actor, detail, when)
		if perr != nil {
			return nil, perr
		}
		return []publish.Change{{Path: rec, Content: text}}, nil
	}
	if _, err := stateutil.PublishCommit(ctx, e, build, func() string {
		return fmt.Sprintf("tracker: %s record %s", id, event)
	}, publish.Options{
		Guard: stateutil.GuardOptions(nil),
		Env:   e.Environ,
	}); err != nil {
		return stateutil.CLIFail(err.Error())
	}
	return stateutil.MergeOrigin(ctx, e.RepoRoot, e.Environ)
}
