// Package stack implements the native Go handler for `./zn stack <R-id>` and shared raft layer ordering.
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
	"znile/internal/frontmatter"
	"znile/internal/gitx"
	"znile/internal/store"
)

// MemberSpec describes one raft member's ID and depends_on list for layer ordering.
type MemberSpec struct {
	ID        string
	DependsOn []string
}

func raftSection(text, heading string) string {
	hay := "\n" + text
	mark := "\n## " + heading
	idx := strings.Index(hay, mark)
	if idx < 0 {
		return fmt.Sprintf("(no ## %s section)", heading)
	}
	body := hay[idx+len(mark):]
	if nxt := strings.Index(body, "\n## "); nxt >= 0 {
		body = body[:nxt]
	}
	return strings.TrimSpace(body)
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
	ids, err := Order(raft.ID, raftSection(string(raftRaw), "Order & dependencies"), specs)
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

// Run executes `./zn stack <R-id>` and returns its exit code.
func Run(ctx context.Context, pos []string, _ map[string][]string, opts query.Options) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	dir := opts.Dir
	if dir == "" {
		dir = "."
	}
	stdout := opts.Stdout
	if stdout == nil {
		stdout = os.Stdout
	}
	stderr := opts.Stderr
	if stderr == nil {
		stderr = os.Stderr
	}
	fail := func(msg string) int {
		fmt.Fprintln(stderr, msg)
		return 1
	}

	if len(pos) == 0 || pos[0] == "" {
		return fail("usage: stack <R-id>")
	}
	raftID := pos[0]

	if cli.HasOrigin(ctx, dir, opts.Env) {
		_, fErr, fCode, err := cli.GitRun(ctx, dir, opts.Env, "fetch", "--quiet", "origin")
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
	for _, l := range guardutil.LayersOf(ctx, dir, opts.Env, raftID) {
		have[l.Position] = l
	}

	below, _ := guardutil.SHAOf(ctx, dir, opts.Env, "origin/main")
	if below == "" {
		below, _ = guardutil.SHAOf(ctx, dir, opts.Env, "main")
	}

	builtOn := ""
	baseTip, basePr, rerr := guardutil.RaftBase(ctx, dir, opts.Env, tracker, raftID)
	if rerr != nil {
		return fail(rerr.Error())
	}
	if basePr != "main" {
		below = baseTip
		rec := guardutil.ReadyRecordOf(ctx, dir, opts.Env, raftID)
		onLayers := guardutil.LayersOf(ctx, dir, opts.Env, rec.On)
		onName := "no layer"
		if len(onLayers) > 0 {
			onName = onLayers[len(onLayers)-1].Name
		}
		builtOn = fmt.Sprintf("built on %s (%s)\n", rec.On, onName)
	} else if l1, ok := have[1]; ok && below != "" {
		tip1, _ := guardutil.LayerTip(ctx, dir, opts.Env, l1)
		l1Base, _, l1Err := guardutil.LayerOneBase(ctx, dir, opts.Env, tracker, raftID, tip1, below)
		if l1Err != nil {
			return fail(l1Err.Error())
		}
		below = l1Base
	}

	rows := make([]guardutil.StackRow, 0, len(issues))
	for i, issue := range issues {
		posNum := i + 1
		name := guardutil.Branch(raftID, posNum, issue.ID)
		state := "missing"
		sha := "-"
		if layer, ok := have[posNum]; ok {
			tip, _ := guardutil.LayerTip(ctx, dir, opts.Env, layer)
			if tip != "" {
				if len(tip) >= 12 {
					sha = tip[:12]
				} else {
					sha = tip
				}
			}
			if tip != "" && below != "" && guardutil.LayerFinished(ctx, dir, opts.Env, tracker, layer, below) {
				state = "finished"
			} else {
				state = "claimed"
			}
			if tip != "" {
				below = tip
			}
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
	return 0
}
