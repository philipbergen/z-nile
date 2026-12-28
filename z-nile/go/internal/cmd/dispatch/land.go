package dispatch

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"znile/internal/added"
	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/dispatch"
	"znile/internal/frontmatter"
	"znile/internal/modelstep"
	"znile/internal/proc"
	"znile/internal/store"
)

// runBranch is a raft's run pull request's branch: its execution-order top layer among the unlanded landing prefix (below any waiting
// added issue when lower layers exist), else the highest-position origin layer, else <R-id>/<n>/<id> from the raft document's issues:
// in order, n their count and id the last, as ./zn start names layers. "" when there is neither.
func (d *dispatcher) runBranch(raft, issues string) string {
	var layers []guardutil.Layer
	if out, ok := d.git(d.main, "ls-remote", "--heads", d.pinOrigin().fetch, "refs/heads/"+raft+"/*"); ok {
		for _, line := range strings.Split(out, "\n") {
			_, ref, _ := strings.Cut(strings.TrimSpace(line), "\t")
			if l, ok := guardutil.ParseLayer(strings.TrimPrefix(ref, "refs/heads/")); ok && l.Raft == raft {
				layers = append(layers, l)
			}
		}
	}
	if len(layers) > 0 {
		if tr, terr := store.OpenTracker(d.main); terr == nil {
			if rItem, rerr := tr.Find(raft); rerr == nil && rItem != nil {
				if ordItems, facts, oerr := query.OrderedRaftMembers(d.ctx, d.main, d.env.Environ, tr, *rItem); oerr == nil && len(ordItems) > 0 {
					ids := make([]string, len(ordItems))
					for i, it := range ordItems {
						ids[i] = it.ID
					}
					byIssue := guardutil.LayersByIssue(layers)
					if waitID, waitBelow := added.Blocker(ids, facts); waitID != "" && waitBelow != "" {
						if l, ok := byIssue[waitBelow]; ok {
							return l.Name
						}
					}
				}
			}
			if top, ok := guardutil.OrderedTopLayer(d.ctx, d.main, d.env.Environ, tr, raft, layers); ok {
				return top.Name
			}
		}
		top := layers[0]
		for _, l := range layers[1:] {
			if l.Position > top.Position || (l.Position == top.Position && l.Name > top.Name) {
				top = l
			}
		}
		return top.Name
	}
	return listedTop(raft, issues)
}

// listedTop is the top layer the raft document's issues: name, "" when it lists no member.
func listedTop(raft, issues string) string {
	members := frontmatter.IDList(issues)
	if len(members) == 0 {
		return ""
	}
	return guardutil.Branch(raft, len(members), members[len(members)-1])
}

// judgeRun says why a run pull request may not land, by what a landing cannot check: the top layer on origin must be the head GitHub
// reports. Every other landing guard is zn done's alone.
func (d *dispatcher) judgeRun(pr *dispatch.PR) (string, error) {
	if pr.Head == "" {
		return "", nil // the gate says its head is unknown
	}
	sha, _, err := d.fetchInto(d.main, d.pinOrigin().fetch, "refs/heads/"+pr.Branch, "run-layer")
	switch {
	case err != nil:
		return "", err
	case sha == "":
		return fmt.Sprintf("its top layer %s could not be fetched from origin", pr.Branch), nil
	case sha != pr.Head:
		return fmt.Sprintf("a layer moved since the PR was judged: %s is %s, the PR head %s", pr.Branch, sha, pr.Head), nil
	}
	return "", nil
}

// worktreeAt is the worktree of the main checkout whose branch is layer and whose HEAD is head, "" for none.
func (d *dispatcher) worktreeAt(layer, head string) string {
	out, ok := d.git(d.main, "worktree", "list", "--porcelain")
	if !ok {
		return ""
	}
	for _, block := range strings.Split(out, "\n\n") {
		var path, at, branch string
		for _, line := range strings.Split(block, "\n") {
			key, value, _ := strings.Cut(strings.TrimSpace(line), " ")
			switch key {
			case "worktree":
				path = value
			case "HEAD":
				at = value
			case "branch":
				branch = value
			}
		}
		if path != "" && at == head && branch == "refs/heads/"+layer {
			return path
		}
	}
	return ""
}

// landRun lands a run at its gate, never by a merge on GitHub: ./zn done <R-id> --match-head <head> in the worktree on the top layer, with
// the person's credential and ZN_DISPATCH cleared so the landing joins the merge train. zn done can fail after its push, so its exit code is
// never the answer: after a failure the dispatcher reads main, and a raft bound there is finished, not reported refused.
func (d *dispatcher) landRun(id string, action dispatch.Action, pr dispatch.PR) (int, error) {
	layer := pr.Branch
	wt := d.worktreeAt(layer, action.Head)
	if wt == "" {
		d.say("stop: no worktree holds %s at %s: zn done %s in the worktree on that layer lands it", layer, action.Head, id)
		return dispatch.ExitGate, nil
	}
	pinned := fmt.Sprintf("zn done %s --match-head %s", id, action.Head)
	d.say("landing: %s in %s", pinned, wt)
	code, timedOut, last := d.done(wt, "done", id, "--match-head", action.Head)
	if code == 0 && !timedOut {
		d.landed()
		return dispatch.ExitDone, nil
	}
	fresh, err := d.freshMain()
	if err != nil {
		return 0, err
	}
	bound := ""
	if fresh != "" {
		bound, _ = deliveryutil.BoundOnMain(d.ctx, d.main, d.env.Environ, id, fresh)
	}
	if bound != "" {
		d.say("%s is bound on main as %s although zn done exited %d (%s): finishing it", id, bound, code, last)
		if again, _, said := d.done(wt, "done", id); again != 0 {
			d.warn("note: zn done %s exited %d (%s); %s is on main as %s", id, again, said, id, bound)
		}
		d.landed()
		return dispatch.ExitDone, nil
	}
	why := fmt.Sprintf("stop: %s did not land: %s; main unchanged", pinned, last)
	if timedOut {
		why += fmt.Sprintf("; it was stopped after %s; its worktree may be detached at the speculative commit: git -C %s switch %s before the next try", d.deps.LandLimit, wt, layer)
	}
	d.say("%s", why)
	return dispatch.ExitGate, nil
}

// done runs ./zn with args in the worktree under the landing's own limit, its output the person's, and returns its exit code, whether the
// limit stopped it and its last line.
func (d *dispatcher) done(wt string, args ...string) (code int, timedOut bool, last string) {
	var said strings.Builder
	env := modelstep.WithEnv(d.env.Environ, map[string]string{"ZN_DISPATCH": ""})
	// no ZN_BOUNDED_DEADLINE: it marks a check or a probe, and znlive refuses those the repository's own state folder, so the
	// landing would never reach the train (final-review-001 F2)
	res, err := proc.RunBounded(d.ctx, filepath.Join(wt, "zn"), args, proc.RunOptions{Dir: wt, Env: env, NoDeadlineEnv: true,
		Stdout: io.MultiWriter(d.env.Stdout, &said), Stderr: io.MultiWriter(d.env.Stderr, &said), Timeout: d.deps.LandLimit})
	code = res.ExitCode
	if err != nil && code == 0 {
		code = 1
	}
	lines := strings.Split(strings.TrimSpace(said.String()), "\n")
	return code, res.TimedOut, strings.TrimSpace(lines[len(lines)-1])
}

// landed is what follows a run's landing: the guard's mark moves to the fetched main, so the dispatcher's own landing is not taken for a
// change nobody judged, the main checkout follows it and the watch net is kicked.
func (d *dispatcher) landed() {
	if fresh, _ := d.freshMain(); fresh != "" {
		d.guard.mark = fresh
	}
	d.zn(d.main, "sync")
	d.zn(d.main, "watch-kick")
}
