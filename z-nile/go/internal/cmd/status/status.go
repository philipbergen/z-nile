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

	"znile/internal/cmd/checkdesign"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/model"
	"znile/internal/cmd/query"
	"znile/internal/cmd/stateutil"
	"znile/internal/frontmatter"
	"znile/internal/publish"
	"znile/internal/store"
)

var statusDocPathRe = regexp.MustCompile(`/([fdcR]\d{4})/([^/]+)$`)

// Run executes `zn status [<id>] [<to>]` in env and returns the process exit code.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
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
	if to != "" {
		if err := cli.RefuseInMainCheckout(ctx, e.RepoRoot, e.Environ, "status", "", ""); err != nil {
			return stateutil.CLIFail(err.Error())
		}
	}
	if !stateutil.Publishing(ctx, e.RepoRoot, e.Environ, e.Stderr) {
		return stateutil.CLIFail("status needs an origin remote (PICKMAN_PUBLISH=0 disables it)")
	}
	if id == "" {
		return listStatuses(ctx, e)
	}
	if to == "" {
		return showStatus(ctx, e, id)
	}
	if _, ok := cli.ParseStatus(to); !ok {
		return stateutil.CLIFailf("unknown status %s (new, preparing, prepared, active, done)", to)
	}
	if to == "closed" {
		return stateutil.CLIFailf(`only ./zn close closes an issue: ./zn close %s --reason "<why>"`, id)
	}
	if to == "active" {
		return stateutil.CLIFail("only ./zn start or ./zn ready claims active: it checks the tree, the designs and the dependencies first")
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
	if err := setStatus(ctx, e, id, to, opts); err != nil {
		return err
	}
	if to == "preparing" {
		model.AutospendMark(ctx, e, id)
	} else if to == "prepared" {
		model.AutospendRow(ctx, e, id, "prep", "")
	}
	return nil
}

func listStatuses(ctx context.Context, e guardutil.Env) error {
	listed, roots, err := stateutil.OriginPaths(ctx, e.RepoRoot, e.Environ)
	if err != nil {
		return err
	}
	for _, p := range listed {
		m := statusDocPathRe.FindStringSubmatch(p)
		if m == nil {
			continue
		}
		fid, file := m[1], m[2]
		if file != fid+".md" || !publish.Allowed(p, roots, "") || stateutil.StateOfPath(p) == store.StateDone {
			continue
		}
		shown, stderr, code, gerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show", "origin/main:"+p)
		if gerr != nil || code != 0 {
			return stateutil.EngineErr(fmt.Errorf("git show origin/main:%s: %s", p, strings.TrimSpace(stderr)))
		}
		fm := cli.LenientFront(shown)
		st := cli.EffectiveStatus(fm, string(stateutil.StateOfPath(p)))
		if st != "closed" {
			fmt.Fprintf(e.Stdout, "%s %s %s\n", fid, st, fm["title"])
		}
	}
	return nil
}

func showStatus(ctx context.Context, e guardutil.Env, id string) error {
	listed, _, err := stateutil.OriginPaths(ctx, e.RepoRoot, e.Environ)
	if err != nil {
		return err
	}
	p := stateutil.DocPath(listed, id)
	if p == "" {
		return stateutil.CLIFailf("%s is not on origin/main", id)
	}
	shown, stderr, code, gerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show", "origin/main:"+p)
	if gerr != nil || code != 0 {
		return stateutil.EngineErr(fmt.Errorf("git show origin/main:%s: %s", p, strings.TrimSpace(stderr)))
	}
	st := cli.EffectiveStatus(cli.LenientFront(shown), string(stateutil.StateOfPath(p)))
	fmt.Fprintln(e.Stdout, st)
	return nil
}

func setStatus(ctx context.Context, e guardutil.Env, id, to string, opts map[string][]string) error {
	unblocker := ""
	if to == "new" {
		var werr error
		unblocker, _, werr = stateutil.Who(ctx, e.RepoRoot, e.Environ, opts)
		if werr != nil {
			return werr
		}
	}
	tracker, err := store.OpenTracker(e.RepoRoot)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	pub := stateutil.Publishing(ctx, e.RepoRoot, e.Environ, e.Stderr)
	if err := stateutil.RefuseStale(ctx, e.RepoRoot, e.Environ, pub); err != nil {
		return err
	}

	type movedItem struct {
		id   string
		from string
	}
	var moved []movedItem
	carried := false
	told := stateutil.LiveFields{Unit: id}

	build := func(snap publish.Snapshot) ([]publish.Change, error) {
		moved = nil
		p := stateutil.DocPath(snap.Paths, id)
		if p == "" {
			return nil, fmt.Errorf("%s is not on origin/main", id)
		}
		text, exists, rerr := snap.Read(p)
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
		from := cli.EffectiveStatus(fm, string(stateutil.StateOfPath(p)))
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

		value, serr := cli.CryptoStamp(to)
		if serr != nil {
			return nil, serr
		}
		changes := make([]publish.Change, 0)
		rafted := false
		originHashes := make(map[string]string)
		groupedHere := make([]string, 0)

		for _, t := range targets {
			tp := stateutil.DocPath(snap.Paths, t)
			if tp == "" {
				return nil, fmt.Errorf("%s is not on origin/main", t)
			}
			tt, tex, trerr := snap.Read(tp)
			if trerr != nil || !tex {
				return nil, fmt.Errorf("%s is not on origin/main", t)
			}
			tf := cli.LenientFront(tt)
			tWhere := stateutil.StateOfPath(tp)
			if tWhere == store.StateActive {
				raftID := tf["raft"]
				if store.IsRaftID(id) {
					raftID = id
				}
				if raftID == "" {
					raftID = "<R-id>"
				}
				return nil, fmt.Errorf("%s is readied (in active/): use ./zn stop %s", t, raftID)
			}
			cur := cli.EffectiveStatus(tf, string(tWhere))
			if cur == "closed" {
				return nil, fmt.Errorf("%s is closed (won't do): nothing moves a closed issue", t)
			}
			tDir := tp[:len(tp)-len(t)-4]

			var rwEntries []stateutil.ReworkEntry
			var rwState *stateutil.ReworkState
			rwOriginHash := ""
			if rwText, hasRW, rwReadErr := snap.Read(tDir + "/" + stateutil.ReworkFile); rwReadErr == nil && hasRW {
				parsed, perr := stateutil.ParseRework(rwText)
				if perr != nil {
					return nil, fmt.Errorf("%s: %s does not parse: %s", t, stateutil.ReworkFile, perr.Error())
				}
				rwEntries = parsed
				parts, perr2 := stateutil.TreeParts(ctx, e.RepoRoot, e.Environ, t, tDir, snap.Paths, snap.Read)
				hasHash := false
				if perr2 == nil && parts != nil {
					rwOriginHash = query.HashContract(parts)
					hasHash = true
				}
				appText, _, _ := snap.Read(tDir + "/" + query.ApprovalFile)
				eval := stateutil.EvalReworkState(parsed, tf["design"] == "ready", rwOriginHash, hasHash, "backlog", "", stateutil.LastApprovalWhen(appText))
				rwState = &eval
			}

			if t != id && carried && store.IsRaftID(id) {
				originHashes[t] = stateutil.RecordHash(t, stateutil.TreeFolderFiles(snap.Paths, snap.Read, tDir))
			}

			if t == id && !store.IsRaftID(id) && to == "preparing" && tf["raft"] != "" && !(rwState != nil && rwState.Open) {
				return nil, fmt.Errorf("%s is in %s on origin/main: z-raft takes it out first (./zn unfold %s %s), then z-design claims it", id, tf["raft"], tf["raft"], id)
			}

			if t != id {
				owner := tf["raft"]
				if owner != "" && owner != id {
					op := stateutil.DocPath(snap.Paths, owner)
					ot := ""
					hasOT := false
					if op != "" {
						ot, hasOT, _ = snap.Read(op)
					}
					same := carried && fm["status"] != "" && hasOT && cli.LenientFront(ot)["status"] == fm["status"]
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
				if carried && cur == "preparing" && tf["status"] != fm["status"] && !(tf["status"] != "" && tf["status"] == stateutil.RememberedClaim(e.RepoRoot, t)) {
					return nil, fmt.Errorf("%s is claimed by another terminal (%s): drop it from %s or release (if it is this checkout's own claim and its claim file was cleared: ./zn status %s new, then claim it again)", t, tf["status"], id, t)
				}
			}

			if carried && t != id && cur != "preparing" {
				return nil, fmt.Errorf("%s is %s on origin/main: claim it first with ./zn status %s preparing", t, cur, t)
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
				if d, _ := lfm.Get("design"); d != "ready" {
					return nil, fmt.Errorf("%s is not design: ready: set it (z-design) before status %s prepared", t, id)
				}
				gap, derr := stateutil.DesignOpen(e.RepoRoot, *localItem)
				if derr != nil {
					return nil, derr
				}
				if gap != "" {
					return nil, fmt.Errorf("%s: %s", t, gap)
				}
				bad, cerr := checkdesign.Refusal(ctx, e, localItem)
				if cerr != nil {
					return nil, cerr
				}
				if bad != "" {
					return nil, fmt.Errorf("%s: %s", t, bad)
				}
				unnamed, gperr := stateutil.GuessedGap(e.RepoRoot, tracker, *localItem)
				if gperr != nil {
					return nil, gperr
				}
				if unnamed != "" {
					return nil, fmt.Errorf("%s", unnamed)
				}
				if len(rwEntries) > 0 && !store.IsRaftID(t) {
					if maxIdea, hasIdea := stateutil.MaxIdeaN(rwEntries); hasIdea {
						recap, _, _ := stateutil.IdeaRecaptured(ctx, e.RepoRoot, e.Environ, t, rwEntries, tf["design"] == "ready", rwOriginHash, rwOriginHash != "", "origin/main")
						if !recap {
							return nil, fmt.Errorf(`%s: idea rework W%d has not been re-captured yet. Run ./zn idea %s --text "..." and ./zn land -m "tracker: new %s <title>" first.`, t, maxIdea, t, t)
						}
						ideaRev, hasIdeaRev, _ := snap.Read(tDir + "/idea-review-001.md")
						if ideaWhy := stateutil.IdeaDesignRefusal(tt, ideaRev, hasIdeaRev, t); ideaWhy != "" {
							return nil, fmt.Errorf("%s", ideaWhy)
						}
					}
					localGuessPath := localItem.Dir + "/" + query.GuessesFile
					localGuessBytes, rerr := os.ReadFile(filepath.Join(e.RepoRoot, filepath.FromSlash(localGuessPath)))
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
			if !(stateutil.CanMoveStatus(cur, to) || stateutil.CanClaimStatus(cur, to, hasStoredStatus, store.IsRaftID(id))) {
				return nil, fmt.Errorf("%s is %s on origin/main: cannot move to %s", t, cur, to)
			}

			if t == id && !store.IsRaftID(id) && to == "preparing" {
				if len(rwEntries) > 0 {
					if maxIdea, hasIdea := stateutil.MaxIdeaN(rwEntries); hasIdea {
						recap, _, _ := stateutil.IdeaRecaptured(ctx, e.RepoRoot, e.Environ, t, rwEntries, tf["design"] == "ready", rwOriginHash, rwOriginHash != "", "origin/main")
						if !recap {
							return nil, fmt.Errorf(`%s: idea rework W%d has not been re-captured yet. Run ./zn idea %s --text "..." and ./zn land -m "tracker: new %s <title>" first.`, t, maxIdea, t, t)
						}
					}
				}
				suffix := "/" + t + ".md"
				ideaRev := ""
				hasIdeaRev := false
				if strings.HasSuffix(tp, suffix) {
					revPath := tp[:len(tp)-len(suffix)] + "/idea-review-001.md"
					ideaRev, hasIdeaRev, _ = snap.Read(revPath)
				}
				if why := stateutil.IdeaDesignRefusal(tt, ideaRev, hasIdeaRev, t); why != "" {
					return nil, fmt.Errorf("%s", why)
				}
			}

			moved = append(moved, movedItem{id: t, from: cur})
			updated, werr := stateutil.WithFront(tt, "status", value)
			if werr != nil {
				return nil, werr
			}
			changes = append(changes, publish.Change{Path: tp, Content: updated})

			if unblocker != "" && !store.IsRaftID(t) {
				slash := strings.LastIndexByte(tp, '/')
				recPath := "provenance.md"
				if slash >= 0 {
					recPath = tp[:slash+1] + "provenance.md"
				}
				existingRec, hasRec, _ := snap.Read(recPath)
				row, rerr := stateutil.RecordProvenance(existingRec, hasRec, t, "unblocked", unblocker, "", stateutil.NowProvenanceUTC())
				if rerr != nil {
					return nil, fmt.Errorf("%s: %s", recPath, rerr.Error())
				}
				changes = append(changes, publish.Change{Path: recPath, Content: row})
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
				return nil, fmt.Errorf("%s: changed on origin/main since %s grouped it: drop it (./zn unfold %s <id>), then fold it again and rerun the coherence review", strings.Join(redesigned, ", "), id, id)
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
			rawDoc, rerr := os.ReadFile(filepath.Join(e.RepoRoot, filepath.FromSlash(raftItem.Doc)))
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
			folderFiles, ferr := stateutil.GitFolderFiles(ctx, e.RepoRoot, e.Environ, raftItem.Dir, false)
			if ferr != nil {
				return nil, ferr
			}
			if !stateutil.ReviewCovers(folderFiles, gmap) {
				ids := make([]string, 0, len(gmap))
				for mid := range gmap {
					ids = append(ids, mid)
				}
				sort.Strings(ids)
				return nil, fmt.Errorf("%s's coherence review predates its record (%s): run a new raft-mode round (zz-review); never edit a review that is already written", id, strings.Join(ids, ", "))
			}
		}

		if carried {
			return nil, nil
		}
		return changes, nil
	}

	res, perr := stateutil.PublishCommit(ctx, e, build, func() string {
		return fmt.Sprintf("tracker: %s %s", id, to)
	}, publish.Options{
		Guard: stateutil.GuardOptions(nil),
		Env:   e.Environ,
	})
	if perr != nil {
		return stateutil.CLIFail(perr.Error())
	}

	if carried {
		val, serr := cli.CryptoStamp(to)
		if serr != nil {
			return stateutil.EngineErr(serr)
		}
		for _, m := range moved {
			item, gerr := tracker.Get(m.id)
			if gerr != nil {
				return stateutil.EngineErr(gerr)
			}
			if werr := tracker.SetFront(item.Doc, "status", val); werr != nil {
				return stateutil.EngineErr(werr)
			}
		}
	} else {
		if merr := stateutil.MergeOrigin(ctx, e.RepoRoot, e.Environ); merr != nil {
			return merr
		}
		if !store.IsRaftID(id) {
			if to == "preparing" {
				item, gerr := tracker.Get(id)
				if gerr != nil {
					return stateutil.EngineErr(gerr)
				}
				var text string
				if cli.EnvLookup(e.Environ, "ZN_FRONT_DOOR") == "1" && res.SHA != "" {
					shown, stderr, code, serr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show", res.SHA+":"+item.Doc)
					if serr != nil || code != 0 {
						return stateutil.EngineErr(fmt.Errorf("git show %s:%s: %s", res.SHA, item.Doc, strings.TrimSpace(stderr)))
					}
					text = shown
				} else {
					raw, rerr := os.ReadFile(filepath.Join(e.RepoRoot, filepath.FromSlash(item.Doc)))
					if rerr != nil {
						return stateutil.EngineErr(rerr)
					}
					text = string(raw)
				}
				if rerr := stateutil.RememberClaim(e.RepoRoot, e.Environ, id, cli.LenientFront(text)["status"]); rerr != nil {
					return rerr
				}
			} else {
				stateutil.RemoveClaim(e.RepoRoot, id)
			}
		}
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
