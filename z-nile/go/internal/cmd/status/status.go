// Package status implements the tracker CLI `status` command (list, show, and transition item/raft statuses).
package status

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"znile/internal/cmd/checkdesign"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/model"
	"znile/internal/cmd/query"
	"znile/internal/cmd/stateutil"
	"znile/internal/frontmatter"
	"znile/internal/gitx"
	"znile/internal/host"
	"znile/internal/live"
	"znile/internal/plumbing"
	"znile/internal/publish"
	"znile/internal/statebus"
	"znile/internal/store"
	"znile/internal/termstyle"
	"znile/internal/trackerfmt"
	"znile/internal/workprofile"
)

var statusDocPathRe = regexp.MustCompile(`/([fdcR]\d{4})/([^/]+)$`)

// checkRaftOrder validates a raft's Order & dependencies text and member depends_on graph before status prepared.
func checkRaftOrder(local string, tracker *store.Tracker, raftItem store.Item) error {
	rawDoc, rerr := os.ReadFile(filepath.Join(local, filepath.FromSlash(raftItem.Doc)))
	if rerr != nil {
		return rerr
	}
	orderSec := trackerfmt.OrderSection(string(rawDoc))
	specs, _, serr := deliveryutil.MemberSpecs(local, tracker, raftItem)
	if serr != nil {
		return serr
	}
	if oerr := query.OrderProblem(raftItem.ID, orderSec, specs); oerr != nil {
		return fmt.Errorf("%s's Order & dependencies: %s: %s", raftItem.ID, oerr.Error(), deliveryutil.OrderFix)
	}
	if _, cerr := query.OrderMembers(raftItem.ID, orderSec, specs); cerr != nil {
		return fmt.Errorf("%s's Order & dependencies: %s: its members' depends_on must not form a cycle (z-design)", raftItem.ID, cerr.Error())
	}
	return nil
}

// Run executes `zn status [--fresh] [<id>] [<to>]` in env and returns the process exit code.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	e := env.Normalized()
	pos, opts := cli.ParseFlags(args, nil)
	if err := run(ctx, e, pos, opts); err != nil {
		return stateutil.WriteErr(e.Stderr, "status", err)
	}
	return 0
}

func run(ctx context.Context, e guardutil.Env, pos []string, opts map[string][]string) error {
	id := ""
	to := ""
	if len(pos) > 0 {
		id = pos[0]
	}
	if len(pos) > 1 {
		to = pos[1]
	}
	fresh := len(opts["--fresh"]) > 0
	var staged *stateutil.Staged
	if to == "prepared" && id != "" {
		st, found, serr := stateutil.FindStaged(ctx, e, id)
		if serr != nil {
			return serr
		}
		if found {
			staged = &st
		}
	}
	// f0618: a claim and its release are refs/zn/state/status records, and prepared on a stage writes only the stage:
	// none of them edits the main checkout.
	if to != "" && to != "preparing" && to != "new" && staged == nil {
		if err := cli.RefuseInMainCheckout(ctx, e.RepoRoot, e.Environ, "status", "", ""); err != nil {
			return stateutil.CLIFail(err.Error())
		}
	}
	if !stateutil.Publishing(ctx, e.RepoRoot, e.Environ, e.Stderr) {
		return stateutil.CLIFail("status needs an origin remote (PICKMAN_PUBLISH=0 disables it)")
	}
	if id == "" {
		return listStatuses(ctx, e, fresh)
	}
	if to == "" {
		return showStatus(ctx, e, id, fresh)
	}
	if _, ok := cli.ParseStatus(to); !ok {
		return stateutil.CLIFailf("unknown status %s (new, preparing, prepared, active, done, blocked)", to)
	}
	if to == "blocked" {
		return stateutil.CLIFailf("only ./zn block blocks an item: ./zn block %s <reason>", id)
	}
	if to == "closed" {
		return stateutil.CLIFailf(`only zn close closes an issue: zn close %s --reason "<why>"`, id)
	}
	if to == "active" {
		return stateutil.CLIFail("only zn start or zn ready claims active: it checks the tree, the designs and the dependencies first")
	}
	if to == "prepared" && cli.EnvLookup(e.Environ, "ZN_FRONT_DOOR") == "1" {
		return stateutil.CLIFailf("status %s prepared: not yet available in a host repository (it edits tracked files in zn's worktree, and the tracker merge that would carry them is not built yet)", id)
	}
	if to == "preparing" || to == "prepared" {
		cmdKey := "status-" + to
		if store.IsRaftID(id) {
			cmdKey = "status-raft-" + to
		}
		refusal, err := model.Guard(ctx, e, cmdKey, id, nil)
		if err != nil {
			return stateutil.EngineErr(err)
		}
		if refusal != "" {
			return stateutil.CLIFail(refusal)
		}
	}
	if err := setStatus(ctx, e, id, to, opts, staged); err != nil {
		return err
	}
	if to == "preparing" {
		model.AutospendMark(ctx, e, id)
	} else if to == "prepared" {
		model.AutospendRow(ctx, e, id, "prep", "")
	}
	return nil
}

func listStatuses(ctx context.Context, e guardutil.Env, fresh bool) error {
	p := e.TermProfile()
	if !fresh && !p.Layout {
		if rep, ok := stateutil.CallLiveIndex(ctx, e.RepoRoot, e.Environ, live.Request{Op: "index-status"}); ok && rep.OK() {
			if rawLines, ok := rep["lines"].([]any); ok {
				for _, l := range rawLines {
					if s, ok := l.(string); ok {
						fmt.Fprintln(e.Stdout, s)
					}
				}
				return nil
			}
		}
	}
	_, _, err := stateutil.OriginPaths(ctx, e.RepoRoot, e.Environ)
	if err != nil {
		return err
	}
	busRecs, berr := stateutil.ReadStatusOverlay(ctx, e.RepoRoot, e.Environ, true, fresh)
	if berr != nil && fresh {
		return stateutil.EngineErr(berr)
	}
	listed, blobs, roots, err := stateutil.OriginTreeWithBlobs(ctx, e.RepoRoot, e.Environ)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	type docEntry struct {
		id   string
		path string
	}
	docs := make([]docEntry, 0, len(listed))
	specs := make([]string, 0, len(listed))
	for _, dp := range listed {
		m := statusDocPathRe.FindStringSubmatch(dp)
		if m == nil {
			continue
		}
		fid, file := m[1], m[2]
		if file != fid+".md" || !publish.Allowed(dp, roots, "") || stateutil.StateOfPath(dp) == store.StateDone {
			continue
		}
		docs = append(docs, docEntry{id: fid, path: dp})
		specs = append(specs, "origin/main:"+dp)
	}
	texts, bterr := guardutil.BatchBlobs(ctx, e.RepoRoot, e.Environ, specs)
	if bterr != nil {
		return stateutil.EngineErr(bterr)
	}
	if !p.Layout {
		var blockedLines, otherLines []string
		for _, d := range docs {
			shown := texts["origin/main:"+d.path]
			fm := cli.LenientFront(shown)
			st, _, _ := stateutil.EffectiveStatusOverlayFor(fm, string(stateutil.StateOfPath(d.path)), blobs[d.path], busRecs, d.id)
			if st == "closed" {
				continue
			}
			line := fmt.Sprintf("%s %s %s\n", d.id, st, fm["title"])
			if st == "blocked" {
				blockedLines = append(blockedLines, line)
			} else {
				otherLines = append(otherLines, line)
			}
		}
		for _, line := range blockedLines {
			fmt.Fprint(e.Stdout, line)
		}
		for _, line := range otherLines {
			fmt.Fprint(e.Stdout, line)
		}
		return nil
	}
	type statusRow struct {
		project  string
		id       string
		itemType string
		state    string
		raft     string
		owner    string
		title    string
		docPath  string
	}
	byProj := make(map[string][]statusRow)
	projOrder := make([]string, 0)
	stateCounts := make(map[string]int)
	total := 0
	for _, d := range docs {
		shown := texts["origin/main:"+d.path]
		fm := cli.LenientFront(shown)
		st, stamp, _ := stateutil.EffectiveStatusOverlayFor(fm, string(stateutil.StateOfPath(d.path)), blobs[d.path], busRecs, d.id)
		if st == "closed" {
			continue
		}
		proj := stateutil.ProjectOfPath(e.RepoRoot, d.path)
		if proj == "" {
			proj = "default"
		}
		if _, ok := byProj[proj]; !ok {
			projOrder = append(projOrder, proj)
		}
		itemType := fm["type"]
		if itemType == "" {
			if store.IsRaftID(d.id) {
				itemType = "raft"
			} else if t, ok := store.TypeForPrefix(d.id[:1]); ok {
				itemType = t
			}
		}
		raftVal := fm["raft"]
		if raftVal == "" {
			raftVal = p.Dash()
		}
		owner := statusOwner(p, st, stamp, busRecs[d.id])
		byProj[proj] = append(byProj[proj], statusRow{
			project:  proj,
			id:       d.id,
			itemType: itemType,
			state:    st,
			raft:     raftVal,
			owner:    owner,
			title:    fm["title"],
			docPath:  d.path,
		})
		stateCounts[st]++
		total++
	}
	sort.Strings(projOrder)
	stateRank := func(s string) int {
		switch s {
		case "blocked":
			return 0
		case "active":
			return 1
		case "preparing":
			return 2
		case "prepared":
			return 3
		case "new":
			return 4
		default:
			return 5
		}
	}
	cols := []termstyle.Column{
		{Header: "ID", MinWidth: 5},
		{Header: "TYPE", MinWidth: 7},
		{Header: "STATE", MinWidth: 9},
		{Header: "RAFT", MinWidth: 5},
		{Header: "OWNER", MinWidth: 5},
		{Header: "TITLE", MinWidth: 8, Flex: true},
	}
	for pi, proj := range projOrder {
		if pi > 0 {
			fmt.Fprintln(e.Stdout)
		}
		list := byProj[proj]
		sort.Slice(list, func(i, j int) bool {
			ri, rj := stateRank(list[i].state), stateRank(list[j].state)
			if ri != rj {
				return ri < rj
			}
			return list[i].id < list[j].id
		})
		plural := "items"
		if len(list) == 1 {
			plural = "item"
		}
		fmt.Fprintf(e.Stdout, "%s  %s\n", p.Accent(proj), p.Dim(fmt.Sprintf("%d %s", len(list), plural)))
		fmt.Fprintln(e.Stdout, p.Rule(p.Width))
		rows := make([][]string, 0, len(list))
		for _, r := range list {
			absDoc := filepath.Join(e.RepoRoot, filepath.FromSlash(r.docPath))
			idCell := p.Hyperlink(termstyle.FileURL(absDoc), r.id)
			rows = append(rows, []string{
				idCell,
				p.TypeStyle(r.itemType),
				p.StateStyle(r.state),
				r.raft,
				r.owner,
				r.title,
			})
		}
		fmt.Fprint(e.Stdout, p.RenderTable(cols, rows))
	}
	if total == 0 {
		fmt.Fprintln(e.Stdout, p.Dim("no open items"))
		return nil
	}
	parts := make([]string, 0, 5)
	for _, st := range []string{"blocked", "active", "preparing", "prepared", "new"} {
		if n := stateCounts[st]; n > 0 {
			parts = append(parts, p.StateStyleText(st, fmt.Sprintf("%s %d", st, n)))
		}
	}
	sep := " " + p.Bullet() + " "
	summary := fmt.Sprintf("total %d items  %s", total, strings.Join(parts, sep))
	rem := p.Width - termstyle.VisibleWidth(summary) - 2
	if rem >= 4 {
		barW := rem
		if barW > 12 {
			barW = 12
		}
		active := stateCounts["active"] + stateCounts["preparing"] + stateCounts["prepared"]
		summary += "  " + p.Bar(active, total, barW)
	}
	fmt.Fprintln(e.Stdout, summary)
	return nil
}

func statusOwner(p termstyle.Profile, state, stamp string, rec statebus.StatusRecord) string {
	if rec.Actor != "" {
		return rec.Actor
	}
	if (state == "preparing" || state == "active") && strings.HasPrefix(stamp, state+"-") {
		if suffix := strings.TrimPrefix(stamp, state+"-"); suffix != "" {
			return suffix
		}
	}
	return p.Dash()
}

func showStatus(ctx context.Context, e guardutil.Env, id string, fresh bool) error {
	p := e.TermProfile()
	if !fresh && !p.Layout {
		if rep, ok := stateutil.CallLiveIndex(ctx, e.RepoRoot, e.Environ, live.Request{Op: "index-status", Unit: id}); ok {
			if rep.OK() {
				if st, _ := rep["status"].(string); st != "" {
					fmt.Fprintln(e.Stdout, st)
					return nil
				}
			} else if rep.Refused() == "missing" {
				return stateutil.CLIFailf("%s is not on origin/main", id)
			}
		}
	}
	listed, _, err := stateutil.OriginPaths(ctx, e.RepoRoot, e.Environ)
	if err != nil {
		return err
	}
	busRecs, berr := stateutil.ReadStatusOverlay(ctx, e.RepoRoot, e.Environ, true, fresh)
	if berr != nil && fresh {
		return stateutil.EngineErr(berr)
	}
	dp := stateutil.DocPath(listed, id)
	if dp == "" {
		return stateutil.CLIFailf("%s is not on origin/main", id)
	}
	shown, stderr, code, gerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show", "origin/main:"+dp)
	if gerr != nil || code != 0 {
		return stateutil.EngineErr(fmt.Errorf("git show origin/main:%s: %s", dp, strings.TrimSpace(stderr)))
	}
	blob := stateutil.OriginBlobSHA(ctx, e.RepoRoot, e.Environ, dp)
	fm := cli.LenientFront(shown)
	st, stamp, _ := stateutil.EffectiveStatusOverlayFor(fm, string(stateutil.StateOfPath(dp)), blob, busRecs, id)
	if !p.Layout {
		fmt.Fprintln(e.Stdout, st)
		return nil
	}
	absDoc := filepath.Join(e.RepoRoot, filepath.FromSlash(dp))
	parts := []string{p.Hyperlink(termstyle.FileURL(absDoc), p.Bold(id))}
	if t := fm["type"]; t != "" {
		parts = append(parts, p.TypeStyle(t))
	}
	parts = append(parts, p.StateStyle(st))
	if r := fm["raft"]; r != "" {
		parts = append(parts, p.Dim("raft:")+r)
	}
	if owner := statusOwner(p, st, stamp, busRecs[id]); owner != p.Dash() {
		parts = append(parts, p.Dim(owner))
	}
	prefix := strings.Join(parts, "  ")
	if title := fm["title"]; title != "" {
		avail := p.Width - termstyle.VisibleWidth(prefix) - 2
		if avail >= 4 {
			fmt.Fprintf(e.Stdout, "%s  %s\n", prefix, termstyle.Truncate(title, avail, p.Unicode))
			return nil
		}
	}
	fmt.Fprintln(e.Stdout, prefix)
	return nil
}

func setStatus(ctx context.Context, e guardutil.Env, id, to string, opts map[string][]string, staged *stateutil.Staged) error {
	unblocker := ""
	actor := ""
	via := "status"
	if to == "new" {
		var werr error
		unblocker, via, werr = stateutil.Who(ctx, e.RepoRoot, e.Environ, opts)
		if werr != nil {
			return werr
		}
		actor = unblocker
	} else {
		if a, v, werr := stateutil.Who(ctx, e.RepoRoot, e.Environ, opts); werr == nil {
			actor, via = a, v
		}
	}
	tracker, err := store.OpenTracker(e.RepoRoot)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	// local is where the carried checks read the items' own files: the checkout, or a staged item's view (f0618).
	local := e.RepoRoot
	if staged != nil {
		view, verr := stateutil.OpenStageView(ctx, e.Environ, *staged)
		if verr != nil {
			return verr
		}
		defer view.Close()
		local, tracker = view.Dir, view.Tracker
	}
	pub := stateutil.Publishing(ctx, e.RepoRoot, e.Environ, e.Stderr)
	if err := stateutil.RefuseStale(ctx, e.RepoRoot, e.Environ, pub); err != nil {
		return err
	}

	listed, _, err := stateutil.OriginPaths(ctx, e.RepoRoot, e.Environ)
	if err != nil {
		return err
	}
	_, blobs, _, err := stateutil.OriginTreeWithBlobs(ctx, e.RepoRoot, e.Environ)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	readOrigin := func(p string) (string, bool, error) {
		shown, _, code, gerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show", "origin/main:"+p)
		if gerr != nil || code != 0 {
			return "", false, nil
		}
		return shown, true, nil
	}

	type movedItem struct {
		id   string
		from string
	}
	var moved []movedItem
	carried := false
	told := stateutil.LiveFields{Unit: id}
	value, serr := stateutil.FreshStamp(ctx, e.RepoRoot, e.Environ, to)
	if serr != nil {
		return serr
	}

	validateAndBuild := func(curBus map[string]statebus.StatusRecord) (map[string]statebus.StatusRecord, error) {
		moved = nil
		p := stateutil.DocPath(listed, id)
		if p == "" {
			return nil, fmt.Errorf("%s is not on origin/main", id)
		}
		text, exists, rerr := readOrigin(p)
		if rerr != nil || !exists {
			return nil, fmt.Errorf("%s is not on origin/main", id)
		}
		fm := cli.LenientFront(text)
		told = stateutil.LiveFields{
			Unit:      id,
			Tributary: fm["tributary"],
			Risk:      fm["risk"],
			Project:   stateutil.ProjectOfPath(e.RepoRoot, p),
		}
		from, idStamp, _ := stateutil.EffectiveStatusOverlayFor(fm, string(stateutil.StateOfPath(p)), blobs[p], curBus, id)
		carried = stateutil.CarriedByPR(from, to)

		listVal := fm["issues"]
		if carried && store.IsRaftID(id) {
			localRaft, gerr := tracker.Get(id)
			if gerr != nil {
				return nil, gerr
			}
			rfm, rerr := tracker.ReadFront(localRaft.Doc)
			if rerr != nil {
				return nil, rerr
			}
			listVal, _ = rfm.Get("issues")
		}
		targets := []string{id}
		if store.IsRaftID(id) {
			targets = append(targets, frontmatter.IDList(listVal)...)
		}

		nextBus := make(map[string]statebus.StatusRecord, len(curBus)+len(targets))
		for k, v := range curBus {
			nextBus[k] = v
		}
		rafted := false
		originHashes := make(map[string]string)
		groupedHere := make([]string, 0)
		nowSec := float64(time.Now().UnixMilli()) / 1000.0

		for _, t := range targets {
			tp := stateutil.DocPath(listed, t)
			if tp == "" {
				return nil, fmt.Errorf("%s is not on origin/main", t)
			}
			tt, tex, trerr := readOrigin(tp)
			if trerr != nil || !tex {
				return nil, fmt.Errorf("%s is not on origin/main", t)
			}
			tf := cli.LenientFront(tt)
			tWhere := stateutil.StateOfPath(tp)
			if tWhere == store.StateActive && (store.IsRaftID(t) || tf["waits"] == "" || (to != "preparing" && to != "prepared")) {
				raftID := tf["raft"]
				if store.IsRaftID(id) {
					raftID = id
				}
				if raftID == "" {
					raftID = "<R-id>"
				}
				return nil, fmt.Errorf("%s is readied (in active/): use zn stop %s", t, raftID)
			}
			tBlob := blobs[tp]
			cur, tStamp, overlaid := stateutil.EffectiveStatusOverlayFor(tf, string(tWhere), tBlob, curBus, t)
			if cur == "closed" {
				return nil, fmt.Errorf("%s is closed (won't do): nothing moves a closed issue", t)
			}
			if cur == "blocked" {
				return nil, fmt.Errorf("%s is blocked: use ./zn resolve %s <decision>", t, t)
			}
			tDir := tp[:len(tp)-len(t)-4]

			var rwEntries []stateutil.ReworkEntry
			var rwState *stateutil.ReworkState
			rwOriginHash := ""
			if rwText, hasRW, rwReadErr := readOrigin(tDir + "/" + stateutil.ReworkFile); rwReadErr == nil && hasRW {
				parsed, perr := stateutil.ParseRework(rwText)
				if perr != nil {
					return nil, fmt.Errorf("%s: %s does not parse: %s", t, stateutil.ReworkFile, perr.Error())
				}
				rwEntries = parsed
				parts, perr2 := stateutil.TreeParts(ctx, e.RepoRoot, e.Environ, t, tDir, listed, readOrigin)
				hasHash := false
				if perr2 == nil && parts != nil {
					rwOriginHash = query.HashContract(parts)
					hasHash = true
				}
				rwOriginDesignHash := ""
				hasDesignHash := false
				if dParts, derr := stateutil.TreeDesignReworkParts(ctx, e.RepoRoot, e.Environ, t, tDir, listed, readOrigin); derr == nil && dParts != nil {
					rwOriginDesignHash = query.HashContract(dParts)
					hasDesignHash = true
				}
				appText, _, _ := readOrigin(tDir + "/" + query.ApprovalFile)
				eval := stateutil.EvalReworkState(parsed, tf["design"] == "ready", rwOriginHash, hasHash, rwOriginDesignHash, hasDesignHash, "backlog", "", stateutil.LastApprovalWhen(appText))
				rwState = &eval
			}

			if t != id && carried && store.IsRaftID(id) {
				originHashes[t] = stateutil.RecordHash(t, stateutil.TreeFolderFiles(listed, readOrigin, tDir))
			}

			if t == id && !store.IsRaftID(id) && to == "preparing" && tf["raft"] != "" && tf["waits"] == "" && !(rwState != nil && rwState.Open) {
				return nil, fmt.Errorf("%s is in %s on origin/main: z-raft takes it out first (zn unfold %s %s), then z-design claims it", id, tf["raft"], tf["raft"], id)
			}

			if t != id {
				owner := tf["raft"]
				if owner != "" && owner != id {
					op := stateutil.DocPath(listed, owner)
					ot := ""
					hasOT := false
					ownerStamp := ""
					if op != "" {
						ot, hasOT, _ = readOrigin(op)
						if hasOT {
							_, ownerStamp, _ = stateutil.EffectiveStatusOverlayFor(cli.LenientFront(ot), string(stateutil.StateOfPath(op)), blobs[op], curBus, owner)
						}
					}
					same := carried && idStamp != "" && hasOT && ownerStamp == idStamp
					if !same {
						return nil, fmt.Errorf("%s belongs to %s on origin/main, not %s", t, owner, id)
					}
				}
				if cur == "prepared" {
					if carried {
						localT, gerr := tracker.Get(t)
						if gerr != nil {
							return nil, gerr
						}
						lfm, rerr := tracker.ReadFront(localT.Doc)
						if rerr != nil {
							return nil, rerr
						}
						if d, _ := lfm.Get("design"); d != "ready" {
							return nil, fmt.Errorf("%s is not design: ready: set it (z-design) before status %s prepared", t, id)
						}
						rafted = true
						if owner != id {
							groupedHere = append(groupedHere, t)
						}
					}
					continue
				}
				if carried && cur == "preparing" && tStamp != idStamp && !(tStamp != "" && tStamp == stateutil.RememberedClaim(e.RepoRoot, t)) {
					return nil, fmt.Errorf("%s is claimed by another terminal (%s): drop it from %s or release (if it is this checkout's own claim and its claim file was cleared: zn status %s new, then claim it again)", t, tStamp, id, t)
				}
			}

			if carried && t != id && cur != "preparing" {
				return nil, fmt.Errorf("%s is %s on origin/main: claim it first with zn status %s preparing", t, cur, t)
			}

			if carried {
				localItem, gerr := tracker.Get(t)
				if gerr != nil {
					return nil, gerr
				}
				lfm, rerr := tracker.ReadFront(localItem.Doc)
				if rerr != nil {
					return nil, rerr
				}
				// f0618: a staged raft's design: is set ready by this transition itself, once its Theme, Order and
				// coherence review pass below
				stagedRaft := staged != nil && t == id && store.IsRaftID(id)
				if d, _ := lfm.Get("design"); d != "ready" && !stagedRaft {
					return nil, fmt.Errorf("%s is not design: ready: set it (z-design) before status %s prepared", t, id)
				}
				gap, derr := stateutil.DesignOpen(local, *localItem)
				if derr != nil {
					return nil, derr
				}
				if gap != "" {
					return nil, fmt.Errorf("%s: %s", t, gap)
				}
				bad, cerr := checkdesign.RefusalAt(ctx, e, local, localItem)
				if cerr != nil {
					return nil, cerr
				}
				if bad != "" {
					return nil, fmt.Errorf("%s: %s", t, bad)
				}
				target := deliveryutil.CheckLintTarget{Dir: localItem.Dir, ID: localItem.ID, Kind: localItem.Kind, State: localItem.State}
				var probs []string
				var lerr error
				if local != e.RepoRoot && guardutil.IsFile(filepath.Join(local, filepath.FromSlash(localItem.Dir), "check.sh")) {
					probs, lerr = deliveryutil.LintStagedCheck(e.RepoRoot, local, target)
				} else {
					probs, lerr = deliveryutil.LintCheckItem(e.RepoRoot, target, nil)
				}
				if lerr != nil {
					return nil, lerr
				}
				if len(probs) > 0 {
					return nil, fmt.Errorf("%s: check.sh lint: %s", t, strings.Join(probs, "; "))
				}
				if t == id && store.IsRaftID(id) {
					if oerr := checkRaftOrder(local, tracker, *localItem); oerr != nil {
						return nil, oerr
					}
				}
				unnamed, gperr := stateutil.GuessedGap(local, tracker, *localItem)
				if gperr != nil {
					return nil, gperr
				}
				if unnamed != "" {
					return nil, fmt.Errorf("%s", unnamed)
				}
				if !store.IsRaftID(t) {
					var own map[string]string
					var ferr error
					if staged != nil {
						own, ferr = stateutil.FolderFilesOnDisk(local, localItem.Dir)
					} else {
						own, ferr = stateutil.GitFolderFiles(ctx, e.RepoRoot, e.Environ, localItem.Dir, false)
					}
					if ferr != nil {
						return nil, ferr
					}
					rec := stateutil.DesignRecord(t, own)
					if prob := trackerfmt.DesignReviewProblem(own, own[t+".md"], rec); prob != "" {
						return nil, fmt.Errorf("%s %s", t, prob)
					}
				}
				if !store.IsRaftID(t) && deliveryutil.HarvestOn(ctx, e.RepoRoot, e.Environ) {
					if why := deliveryutil.PreparedIssueEscapeProblemAt(filepath.Join(local, filepath.FromSlash(localItem.Dir)), t); why != "" {
						return nil, fmt.Errorf("%s", why)
					}
				}
				if len(rwEntries) > 0 && !store.IsRaftID(t) {
					if maxIdea, hasIdea := stateutil.MaxIdeaN(rwEntries); hasIdea {
						recap, _, _ := stateutil.IdeaRecaptured(ctx, e.RepoRoot, e.Environ, t, rwEntries, tf["design"] == "ready", rwOriginHash, rwOriginHash != "", "origin/main")
						if !recap {
							return nil, fmt.Errorf(`%s: idea rework W%d has not been re-captured yet. Run zn idea %s --text "..." and zn publish -m "tracker: new %s <title>" first.`, t, maxIdea, t, t)
						}
						ideaRev, hasIdeaRev, _ := readOrigin(tDir + "/idea-review-001.md")
						prof, perr := workprofile.FromEnv(ctx, e.RepoRoot, e.Environ)
						if perr != nil {
							return nil, perr
						}
						if prof == nil || prof.ReviewRounds != 0 {
							if ideaWhy := stateutil.IdeaDesignRefusal(tt, ideaRev, hasIdeaRev, t); ideaWhy != "" {
								return nil, fmt.Errorf("%s", ideaWhy)
							}
						}
					}
					localGuessPath := localItem.Dir + "/" + query.GuessesFile
					localGuessBytes, rerr := os.ReadFile(filepath.Join(local, filepath.FromSlash(localGuessPath)))
					hasLocalGuess := rerr == nil
					localGuessText := string(localGuessBytes)
					for _, entry := range rwEntries {
						if entry.Guess != "none" && !stateutil.GuessesHas(localGuessText, hasLocalGuess, entry.Guess) {
							return nil, fmt.Errorf("%s: rework W%d cites %s, which is missing from %s: carry %s into %s before status %s prepared", t, entry.N, entry.Guess, localGuessPath, entry.Guess, query.GuessesFile, id)
						}
					}
				}
			}

			_, hasStoredStatus := tf["status"]
			hasStored := hasStoredStatus || overlaid
			if !(stateutil.CanMoveStatus(cur, to) || stateutil.CanClaimStatus(cur, to, hasStored, store.IsRaftID(id))) {
				whereLabel := "origin/main"
				if overlaid {
					whereLabel = "refs/zn/state/status"
				}
				return nil, fmt.Errorf("%s is %s on %s: cannot move to %s", t, cur, whereLabel, to)
			}

			if t == id && !store.IsRaftID(id) && to == "preparing" {
				if len(rwEntries) > 0 {
					if maxIdea, hasIdea := stateutil.MaxIdeaN(rwEntries); hasIdea {
						recap, _, _ := stateutil.IdeaRecaptured(ctx, e.RepoRoot, e.Environ, t, rwEntries, tf["design"] == "ready", rwOriginHash, rwOriginHash != "", "origin/main")
						if !recap {
							return nil, fmt.Errorf(`%s: idea rework W%d has not been re-captured yet. Run zn idea %s --text "..." and zn publish -m "tracker: new %s <title>" first.`, t, maxIdea, t, t)
						}
					}
				}
				suffix := "/" + t + ".md"
				ideaRev := ""
				hasIdeaRev := false
				if strings.HasSuffix(tp, suffix) {
					revPath := tp[:len(tp)-len(suffix)] + "/idea-review-001.md"
					ideaRev, hasIdeaRev, _ = readOrigin(revPath)
				}
				prof, perr := workprofile.FromEnv(ctx, e.RepoRoot, e.Environ)
				if perr != nil {
					return nil, perr
				}
				if prof == nil || prof.ReviewRounds != 0 {
					if why := stateutil.IdeaDesignRefusal(tt, ideaRev, hasIdeaRev, t); why != "" {
						return nil, fmt.Errorf("%s", why)
					}
				}
			}

			moved = append(moved, movedItem{id: t, from: cur})
			if !carried {
				var unblocked []statebus.UnblockedEvent
				if prev, ok := curBus[t]; ok && len(prev.Unblocked) > 0 {
					unblocked = append(unblocked, prev.Unblocked...)
				}
				if unblocker != "" && !store.IsRaftID(t) {
					unblocked = append(unblocked, statebus.UnblockedEvent{
						When:  stateutil.NowProvenanceUTC(),
						Actor: unblocker,
					})
				}
				nextBus[t] = statebus.StatusRecord{
					Version:     1,
					ID:          t,
					State:       to,
					Stamp:       value,
					BaseDocBlob: tBlob,
					UpdatedAt:   nowSec,
					Actor:       actor,
					Via:         via,
					Unblocked:   unblocked,
				}
			}
		}

		if carried && store.IsRaftID(id) {
			raftItem, gerr := tracker.Get(id)
			if gerr != nil {
				return nil, gerr
			}
			rfm, rerr := tracker.ReadFront(raftItem.Doc)
			if rerr != nil {
				return nil, rerr
			}
			groupedVal, _ := rfm.Get("grouped")
			gmap, problem := stateutil.ParseGrouped(groupedVal)
			if problem != "" {
				return nil, fmt.Errorf("%s: %s", raftItem.Doc, problem)
			}
			if redesigned := stateutil.Regrouped(gmap, originHashes); len(redesigned) > 0 {
				return nil, fmt.Errorf("%s: changed on origin/main since %s grouped it: drop it (zn unfold %s <id>), then fold it again and rerun the coherence review", strings.Join(redesigned, ", "), id, id)
			}
			for _, t := range groupedHere {
				if gmap[t] == "" {
					return nil, fmt.Errorf("%s has no grouped: record in %s: fold it again (only a member stamped with %s's value is exempt)", t, id, id)
				}
			}
		}

		if carried && rafted {
			raftItem, gerr := tracker.Get(id)
			if gerr != nil {
				return nil, gerr
			}
			rawDoc, rerr := os.ReadFile(filepath.Join(local, filepath.FromSlash(raftItem.Doc)))
			if rerr != nil {
				return nil, rerr
			}
			docStr := string(rawDoc)
			for _, heading := range []string{"Theme", "Order & dependencies"} {
				if !stateutil.SectionWritten(docStr, heading) {
					return nil, fmt.Errorf("%s has no %s: z-raft writes it before status %s prepared", id, heading, id)
				}
			}
		}

		if carried && store.IsRaftID(id) && len(targets) > 2 {
			raftItem, gerr := tracker.Get(id)
			if gerr != nil {
				return nil, gerr
			}
			rfm, rerr := tracker.ReadFront(raftItem.Doc)
			if rerr != nil {
				return nil, rerr
			}
			groupedVal, _ := rfm.Get("grouped")
			gmap, _ := stateutil.ParseGrouped(groupedVal)
			var folderFiles map[string]string
			var ferr error
			if staged != nil {
				folderFiles, ferr = stateutil.FolderFilesOnDisk(local, raftItem.Dir)
			} else {
				folderFiles, ferr = stateutil.GitFolderFiles(ctx, e.RepoRoot, e.Environ, raftItem.Dir, false)
			}
			if ferr != nil {
				return nil, ferr
			}
			prof, perr := workprofile.FromEnv(ctx, e.RepoRoot, e.Environ)
			if perr != nil {
				return nil, perr
			}
			if prof == nil || prof.ReviewRounds != 0 {
				if !stateutil.ReviewCovers(folderFiles, gmap) {
					ids := make([]string, 0, len(gmap))
					for mid := range gmap {
						ids = append(ids, mid)
					}
					sort.Strings(ids)
					return nil, fmt.Errorf("%s's coherence review predates its record (%s): run a new raft-mode round (zz-review); never edit a review that is already written", id, strings.Join(ids, ", "))
				}
			}
			var reviews []string
			for name, content := range folderFiles {
				if strings.HasPrefix(name, "design-review-") && strings.HasSuffix(name, ".md") {
					reviews = append(reviews, content)
				}
			}
			if len(reviews) > 0 {
				preCodeOff := false
				if v := cli.EnvLookup(e.Environ, "ZN_PRE_CODE_APPROVAL"); v != "" {
					preCodeOff = strings.EqualFold(v, "off") || v == "0" || strings.EqualFold(v, "false")
				} else {
					sf, _ := host.ReadOriginSettings(ctx, e.RepoRoot, e.Environ)
					preCodeOff = sf.PreCodeApproval == host.SwitchOff
				}
				modes := make(map[string]string)
				for _, mid := range targets[1:] {
					if mItem, merr := tracker.Get(mid); merr == nil {
						if mRaw, rerr := os.ReadFile(filepath.Join(local, filepath.FromSlash(mItem.Doc))); rerr == nil {
							mf := cli.LenientFront(string(mRaw))
							if mode, perr := trackerfmt.ResolveApprovalMode(mf["approval"], mf["risk"], mf["type"], preCodeOff); perr == nil {
								modes[mid] = mode
							}
						}
					}
				}
				if len(modes) > 0 {
					raises, prob := trackerfmt.ApprovalRaisedBy(reviews, modes)
					if prob != "" {
						return nil, fmt.Errorf("%s: %s", id, prob)
					}
					for _, mid := range guardutil.SortedKeys(raises) {
						return nil, fmt.Errorf("%s: coherence design review raised %s Approval: %s; raise approval: %s in %s's frontmatter before status %s prepared", id, mid, raises[mid], raises[mid], mid, id)
					}
				}
			}
		}

		return nextBus, nil
	}

	// Pre-check whether this transition is carried by the PR (preparing -> prepared) or operational on refs/zn/state/status.
	initBus, _ := stateutil.ReadStatusOverlay(ctx, e.RepoRoot, e.Environ, true, false)
	if p := stateutil.DocPath(listed, id); p != "" {
		if text, ok, _ := readOrigin(p); ok {
			fm := cli.LenientFront(text)
			from, _, _ := stateutil.EffectiveStatusOverlayFor(fm, string(stateutil.StateOfPath(p)), blobs[p], initBus, id)
			carried = stateutil.CarriedByPR(from, to)
		}
	}

	if carried {
		if _, verr := validateAndBuild(initBus); verr != nil {
			return stateutil.CLIFail(verr.Error())
		}
		var members []gitx.TreeChange
		for _, m := range moved {
			item, gerr := tracker.Get(m.id)
			if gerr != nil {
				return stateutil.EngineErr(gerr)
			}
			if werr := tracker.SetFront(item.Doc, "status", value); werr != nil {
				return stateutil.EngineErr(werr)
			}
			if staged == nil || staged.Meta.Kind != plumbing.KindRaft {
				continue
			}
			if m.id == id {
				if werr := tracker.SetFront(item.Doc, "design", "ready"); werr != nil {
					return stateutil.EngineErr(werr)
				}
			}
			text, rerr := os.ReadFile(filepath.Join(local, filepath.FromSlash(item.Doc)))
			if rerr != nil {
				return stateutil.EngineErr(rerr)
			}
			if m.id == id {
				// the raft's own document is on the stage's disk
				if werr := os.WriteFile(filepath.Join(staged.Dir, filepath.FromSlash(item.Doc)), text, 0o644); werr != nil {
					return stateutil.EngineErr(werr)
				}
				continue
			}
			// a member lives in refs/zn/stage/<R-id> alone
			members = append(members, gitx.TreeChange{Path: item.Doc, Content: text, Mode: "100644"})
		}
		if staged != nil && len(members) > 0 {
			if _, cerr := stateutil.CommitToStage(ctx, e.Environ, *staged, members, fmt.Sprintf("tracker: %s %s", id, to)); cerr != nil {
				return cerr
			}
		}
	} else {
		bus := stateutil.NewBus(e)
		if _, berr := bus.MutateStatusCAS(ctx, true, func(cur map[string]statebus.StatusRecord) (map[string]statebus.StatusRecord, string, error) {
			next, verr := validateAndBuild(cur)
			if verr != nil {
				return nil, "", verr
			}
			return next, fmt.Sprintf("tracker: %s %s", id, to), nil
		}); berr != nil {
			return stateutil.CLIFail(berr.Error())
		}
		if !store.IsRaftID(id) {
			if to == "preparing" {
				if rerr := stateutil.RememberClaim(e.RepoRoot, e.Environ, id, value); rerr != nil {
					return rerr
				}
			} else {
				stateutil.RemoveClaim(e.RepoRoot, id)
			}
		}
		stateutil.LivePoke(ctx, e, fmt.Sprintf("tracker: %s %s", id, to), "")
	}

	if store.IsRaftID(id) && len(moved) > 0 && moved[0].from == "active" {
		stateutil.RemoveClaim(e.RepoRoot, id)
	}
	if to == "preparing" {
		stateutil.LiveEmit(ctx, e, "design-started", told)
	} else if to == "prepared" {
		stateutil.LiveEmit(ctx, e, "design-filed", told)
	}
	return nil
}
