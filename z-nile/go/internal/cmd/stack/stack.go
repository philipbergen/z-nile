// Package stack implements `./zn stack <R-id> | status [<tributary>] | resolve <R-id> --action continue|restack|drop` and shared raft layer ordering.
package stack

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/stateutil"
	"znile/internal/frontmatter"
	"znile/internal/gitx"
	"znile/internal/optstack"
	"znile/internal/store"
	"znile/internal/trackerfmt"
)

// MemberSpec describes one raft member's ID and depends_on list for layer ordering.
type MemberSpec struct {
	ID        string
	DependsOn []string
}

// OrderSection returns the trimmed body of the `## Order & dependencies` section of doc.
func OrderSection(doc string) string {
	return trackerfmt.OrderSection(doc)
}

// OrderProblem validates raftID's Order & dependencies text via query.OrderProblem.
func OrderProblem(raftID, section string, members []MemberSpec) error {
	qMembers := make([]query.OrderMember, len(members))
	for i, m := range members {
		qMembers[i] = query.OrderMember{ID: m.ID, DependsOn: m.DependsOn}
	}
	return query.OrderProblem(raftID, section, qMembers)
}

// Order computes raftID's layer ordering from its Order & dependencies section and member specs via query.OrderMembers.
func Order(raftID, section string, members []MemberSpec) ([]string, error) {
	qMembers := make([]query.OrderMember, len(members))
	for i, m := range members {
		qMembers[i] = query.OrderMember{ID: m.ID, DependsOn: m.DependsOn}
	}
	return query.OrderMembers(raftID, section, qMembers)
}

// OrderedMembers returns raft's member issues in layer order.
func OrderedMembers(dir string, tracker *store.Tracker, raft *store.Item) ([]store.Item, error) {
	members, err := tracker.Members(raft.ID)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]store.Item, len(members))
	specs := make([]MemberSpec, 0, len(members))
	for _, m := range members {
		byID[m.ID] = m
		raw, rerr := os.ReadFile(filepath.Join(dir, filepath.FromSlash(m.Doc)))
		if rerr != nil {
			return nil, rerr
		}
		fm := cli.LenientFront(string(raw))
		specs = append(specs, MemberSpec{
			ID:        m.ID,
			DependsOn: frontmatter.IDList(fm["depends_on"]),
		})
	}
	raftRaw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(raft.Doc)))
	if err != nil {
		return nil, err
	}
	ids, err := Order(raft.ID, trackerfmt.OrderSection(string(raftRaw)), specs)
	if err != nil {
		return nil, err
	}
	out := make([]store.Item, 0, len(ids))
	for _, id := range ids {
		if item, ok := byID[id]; ok {
			out = append(out, item)
		}
	}
	return out, nil
}

// Run executes `./zn stack <R-id> | status [<tributary>] | resolve <R-id> --action continue|restack|drop` and returns its exit code.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	e := env.Normalized()
	const usage = "usage: stack <R-id> | status [<tributary>] | resolve <R-id> --action continue|restack|drop"
	stdout := e.Stdout
	stderr := e.Stderr
	fail := func(msg string) int {
		fmt.Fprintln(stderr, msg)
		return 1
	}
	var pos []string
	action := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--help" || a == "-h" {
			fmt.Fprintln(stdout, usage)
			return 0
		}
		if a == "--action" {
			if i+1 >= len(args) {
				return fail(fmt.Sprintf("stack: --action requires a value\n%s", usage))
			}
			i++
			action = args[i]
			continue
		}
		if strings.HasPrefix(a, "--action=") {
			action = strings.TrimPrefix(a, "--action=")
			continue
		}
		if strings.HasPrefix(a, "-") {
			return fail(fmt.Sprintf("stack: unknown flag %s\n%s", a, usage))
		}
		pos = append(pos, a)
	}

	if len(pos) == 0 || pos[0] == "" {
		return fail(usage)
	}
	switch pos[0] {
	case "status":
		trib := ""
		if len(pos) > 1 {
			trib = pos[1]
		}
		return runStatus(ctx, e, trib)
	case "resolve":
		raftID := ""
		if len(pos) > 1 {
			raftID = pos[1]
		}
		return runResolve(ctx, e, raftID, action)
	}
	raftID := pos[0]
	dir := e.RepoRoot

	if cli.HasOrigin(ctx, dir, e.Environ) {
		_, fErr, fCode, err := cli.GitRun(ctx, dir, e.Environ, "fetch", "--quiet", "origin")
		if err != nil || fCode != 0 {
			return fail(fmt.Sprintf("stack: fetch failed: %s", strings.TrimSpace(fErr)))
		}
	}

	tracker, err := store.OpenTracker(dir)
	if err != nil {
		return fail("tracker stack: " + err.Error())
	}
	raft, err := tracker.Find(raftID)
	if err != nil {
		return fail("tracker stack: " + err.Error())
	}
	if raft == nil {
		return fail(fmt.Sprintf("%s is not in this tree", raftID))
	}
	if raft.Kind != store.KindRaft {
		return fail(fmt.Sprintf("%s is not a raft", raftID))
	}

	issues, err := OrderedMembers(dir, tracker, raft)
	if err != nil {
		return fail(err.Error())
	}

	have := make(map[int]guardutil.Layer)
	for _, l := range guardutil.LayersOf(ctx, dir, e.Environ, raftID) {
		have[l.Position] = l
	}

	mainSHA, _ := guardutil.MainTip(ctx, dir, e.Environ)
	builtOn := ""
	_, basePr, rerr := guardutil.RaftBase(ctx, dir, e.Environ, tracker, raftID)
	if rerr != nil {
		return fail(rerr.Error())
	}
	if basePr != "main" {
		rec := guardutil.ReadyRecordOf(ctx, dir, e.Environ, raftID)
		onLayers := guardutil.LayersOf(ctx, dir, e.Environ, rec.On)
		onName := "no layer"
		if len(onLayers) > 0 {
			onName = onLayers[len(onLayers)-1].Name
		}
		optTag := ""
		if rec.Optimistic {
			optTag = " (optimistic tributary stack)"
		}
		builtOn = fmt.Sprintf("built on %s (%s)%s\n", rec.On, onName, optTag)
	}

	rows := make([]guardutil.StackRow, 0, len(issues))
	for i, issue := range issues {
		posNum := i + 1
		name := guardutil.Branch(raftID, posNum, issue.ID)
		state := "missing"
		sha := "-"
		isLanded := guardutil.Landed(ctx, dir, e.Environ, tracker, issue.ID)
		if layer, ok := have[posNum]; ok {
			tip, _ := guardutil.LocalOrOriginTip(ctx, dir, e.Environ, layer)
			if tip != "" {
				if len(tip) >= 12 {
					sha = tip[:12]
				} else {
					sha = tip
				}
			}
			if isLanded {
				state = "landed"
			} else {
				base, _, bErr := guardutil.BaseFor(ctx, dir, e.Environ, tracker, raftID, issues, have, posNum, mainSHA)
				if bErr == nil && tip != "" && base != "" {
					if guardutil.Marked(ctx, dir, e.Environ, *raft) && guardutil.CompleteReason(ctx, dir, e.Environ, tracker, *raft, issue, layer, base, tip) == "" {
						state = "complete"
					} else if guardutil.LayerFinished(ctx, dir, e.Environ, tracker, layer, base) {
						state = "finished"
					} else {
						state = "claimed"
					}
				} else {
					state = "claimed"
				}
			}
		} else if isLanded {
			state = "landed"
		}
		rows = append(rows, guardutil.StackRow{
			Position: posNum,
			Name:     name,
			Issue:    issue.ID,
			State:    state,
			SHA:      sha,
		})
	}
	fmt.Fprintln(stdout, builtOn+guardutil.RenderStack(raftID, rows))
	_, holds, herr := stateutil.ReadEffectiveHoldsWithOpts(ctx, e, tracker, false, cli.HasOrigin(ctx, dir, e.Environ), false)
	if herr != nil {
		return fail(fmt.Sprintf("stack: cannot verify stack holds for %s: %s", raftID, herr))
	}
	if h, held := holds[raftID]; held {
		fmt.Fprintf(stdout, "held: %s\n", optstack.FormatHold(h))
	}
	return 0
}
