package dispatch

import (
	"fmt"
	"slices"
	"strings"

	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stagegate"
	"znile/internal/frontmatter"
	"znile/internal/plumbing"
	"znile/internal/publish"
	"znile/internal/workprofile"
)

// landTries is how often brokerLand re-merges a staged landing onto a main that moved under its push.
const landTries = 3

// brokerLand lands a step's staged item (f0618): req.SHA is one commit on req.Base that brings item req.ID's stage
// (kind prep or raft) onto main. Its checks run in order, so a refusal names its first reason: the request is bound to
// target (the step's item), origin's main lets auto_merge take the kind, the candidate merges onto the main fetched now,
// and stagegate judges the merged commit as `zn land` does. It then pushes with a lease on that main, re-merging when
// main moved under it, and records what it pushed for the tripwire. A refusal moves nothing.
func (d *dispatcher) brokerLand(target string, req publish.BrokerRequest) publish.BrokerResult {
	return d.brokerLandWithIntent(target, req, nil)
}

func (d *dispatcher) brokerLandWithIntent(target string, req publish.BrokerRequest, intent func(base, sha string) error) publish.BrokerResult {
	refuse := func(format string, args ...any) publish.BrokerResult {
		return publish.BrokerResult{Message: fmt.Sprintf(format, args...)}
	}
	kind := plumbing.Kind(req.Kind)
	if kind != plumbing.KindPrep && kind != plumbing.KindRaft {
		return refuse("the broker lands only a prep or a raft, not %q", req.Kind)
	}
	if !plumbing.ValidID(req.ID) || !fullSHA.MatchString(req.SHA) || !fullSHA.MatchString(req.Base) {
		return refuse("the request does not parse")
	}
	if why := d.landBound(target, kind, req); why != "" {
		return refuse("%s", why)
	}
	parents, _ := d.git(d.main, "rev-list", "--parents", "-n", "1", req.SHA)
	if fields := strings.Fields(parents); len(fields) != 2 || fields[1] != req.Base {
		return refuse("%s is not one commit on %s: the broker lands a stage as one commit on the main it was built on", req.SHA, req.Base)
	}
	head, _, _ := d.gitRaw(d.main, "log", "-1", "--format=%an%x00%ae%x00%B", req.SHA)
	author := strings.SplitN(head, "\x00", 3)
	if len(author) != 3 {
		return refuse("could not read the commit %s", req.SHA)
	}
	origin := d.pinOrigin()
	for try := 1; ; try++ {
		fresh, _, err := d.fetchInto(d.main, origin.fetch, "refs/heads/main", "broker")
		if err != nil {
			return refuse("the broker failed: %s", err)
		}
		if fresh == "" {
			return refuse("the dispatcher could not fetch origin's main (after retries: the network?)")
		}
		if !slices.Contains(d.autoMergeAt(fresh, req.ID), string(kind)) {
			return refuse("auto_merge leaves %s to a human: run zn land --%s %s yourself", kind, kind, req.ID)
		}
		if !d.isAncestor(req.Base, fresh) {
			return refuse("%s is not in origin's main (%s): rebuild the landing on main and ask again", req.Base, fresh)
		}
		final := req.SHA // on the main it was built on, the candidate itself lands
		if req.Base != fresh {
			merged, _, conflicts, err := plumbing.MergeOntoMain(d.ctx, d.main, d.env.Environ, req.Base, fresh, req.SHA, author[2], author[0], author[1])
			if err != nil {
				return refuse("the broker could not merge %s onto main: %s", req.ID, err)
			}
			if len(conflicts) > 0 {
				return refuse("%s's %s conflicts with main in %s", req.ID, kind, strings.Join(conflicts, ", "))
			}
			final = merged
		}
		gate := stagegate.Gate{Ctx: d.ctx, Dir: d.main, Env: d.env.Environ, Main: fresh, Merged: final, ID: req.ID}
		judge := gate.Prep
		if kind == plumbing.KindRaft {
			judge = gate.Raft
		}
		why, err := judge()
		if err != nil {
			return refuse("the broker could not judge %s: %s", req.ID, err)
		}
		if why != "" {
			return refuse("%s", why)
		}
		if intent != nil {
			if err := intent(fresh, final); err != nil {
				return refuse("the broker could not record push intent: %s", err)
			}
		}
		if _, said, ok := d.gitRaw(d.main, "push", "-q", "--force-with-lease=refs/heads/main:"+fresh, origin.push, final+":refs/heads/main"); !ok {
			if try < landTries {
				continue // main moved under the push: merge again onto the new main
			}
			return refuse("%s", strings.TrimRight(said, " \t\r\n"))
		}
		if d.guard.brokerPushed == nil {
			d.guard.brokerPushed = map[string]bool{}
		}
		d.guard.brokerPushed[final] = true
		return publish.BrokerResult{OK: true, Message: "pushed", SHA: final}
	}
}

// landBound says why req is not the step's to land, "" when it is: a prep is the step's own item; a raft is the step's
// own raft, or a raft whose document, as the candidate leaves it, takes the step's issue.
func (d *dispatcher) landBound(target string, kind plumbing.Kind, req publish.BrokerRequest) string {
	if target == "" {
		return fmt.Sprintf("this step has no item, so it lands no %s (the request names %s)", kind, req.ID)
	}
	if req.ID == target {
		if (kind == plumbing.KindRaft) != strings.HasPrefix(req.ID, "R") {
			return fmt.Sprintf("%s is not a %s", req.ID, kind)
		}
		return ""
	}
	if kind == plumbing.KindRaft && strings.HasPrefix(req.ID, "R") && !strings.HasPrefix(target, "R") {
		roots, ok := d.rootsAt(req.SHA)
		if ok {
			for _, root := range roots {
				text, _, found := d.gitRaw(d.main, "show", req.SHA+":"+root+"/rafts/"+req.ID+"/"+req.ID+".md")
				if !found {
					continue
				}
				doc, err := frontmatter.Parse(text)
				if err != nil {
					break
				}
				issues, _ := doc.Get("issues")
				if slices.Contains(frontmatter.IDList(issues), target) {
					return ""
				}
			}
		}
	}
	return fmt.Sprintf("the request lands %s, but this step's item is %s", req.ID, target)
}

// autoMergeAt is what origin's main at sha lets the dispatcher merge for item id: its .models.toml walk, never the
// working tree's or the candidate's. What cannot be read lets it merge nothing.
func (d *dispatcher) autoMergeAt(sha, id string) []string {
	read := func(rel string) (string, bool) {
		out, _, ok := d.gitRaw(d.main, "show", sha+":"+rel)
		return out, ok
	}
	dir := "."
	if roots, ok := d.rootsAt(sha); ok {
		kind := "issues"
		if strings.HasPrefix(id, "R") {
			kind = "rafts"
		}
		for _, root := range roots {
			for _, life := range []string{"", "active/", "done/"} {
				rel := root + "/" + kind + "/" + life + id
				if _, ok := read(rel + "/" + id + ".md"); ok {
					dir = rel
				}
			}
		}
	}
	prof, perr := workprofile.FromEnv(d.ctx, d.main, d.env.Environ)
	if perr != nil {
		return nil
	}
	if prof != nil {
		return prof.AutoMergeGates()
	}
	layers, err := guardutil.WalkLayersAt(dir, read, nil)
	if err != nil {
		return nil
	}
	return guardutil.SettingsOf(layers).AutoMerge
}
