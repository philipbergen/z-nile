package dispatch

import (
	"fmt"
	"path"
	"strings"

	"znile/internal/added"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/stateutil"
	"znile/internal/frontmatter"
	"znile/internal/projects"
	"znile/internal/store"
	"znile/internal/workprofile"
)

// listTreeFiles returns all repo-relative blob paths under dir at rev.
func (d *dispatcher) listTreeFiles(rev, dir string) ([]string, bool) {
	if rev == "" || dir == "" {
		return nil, false
	}
	out, _, ok := d.gitRaw(d.main, "ls-tree", "-r", "--name-only", rev, "--", dir)
	if !ok {
		return nil, false
	}
	var paths []string
	for _, line := range strings.Split(out, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			paths = append(paths, line)
		}
	}
	return paths, true
}

// readFolderAt reads every blob under dir at rev into a map keyed by path relative to dir.
func (d *dispatcher) readFolderAt(rev, dir string) (map[string]string, bool) {
	paths, ok := d.listTreeFiles(rev, dir)
	if !ok {
		return nil, false
	}
	specs := make([]string, 0, len(paths))
	prefix := dir + "/"
	for _, p := range paths {
		specs = append(specs, rev+":"+p)
	}
	blobs, err := guardutil.BatchBlobs(d.ctx, d.main, d.env.Environ, specs)
	if err != nil {
		return nil, false
	}
	out := make(map[string]string, len(paths))
	for _, p := range paths {
		if body, exists := blobs[rev+":"+p]; exists {
			out[strings.TrimPrefix(p, prefix)] = body
		}
	}
	return out, true
}

// raftFinish inspects an active raft's top layer on origin to decide whether only human ./zn approve or ./zn done remains.
// It returns (ready, openHuman, unapproved). When unruled findings exist under ## Open to the human, openHuman is non-empty
// and ready is false. On any missing or unreadable fact it fails closed with (false, nil, nil).
func (d *dispatcher) raftFinish(id string, o *onMain, branch string) (ready bool, openHuman []string, unapproved []string) {
	if !store.IsRaftID(id) || o == nil || o.state != "active" || branch == "" {
		return false, nil, nil
	}
	topSHA, _, err := d.fetchInto(d.main, d.pinOrigin().fetch, "refs/heads/"+branch, "finish-layer")
	if err != nil || topSHA == "" {
		return false, nil, nil
	}
	raftDir := path.Dir(o.path)
	raftFiles, ok := d.readFolderAt(topSHA, raftDir)
	if !ok {
		return false, nil, nil
	}
	raftDoc := raftFiles[id+".md"]
	if raftDoc == "" {
		return false, nil, nil
	}
	if open := d.filterRuledOpen(id, query.OpenPending(raftDoc)); len(open) > 0 {
		return false, open, nil
	}
	prof, perr := workprofile.FromEnv(d.ctx, d.main, d.env.Environ)
	if perr != nil {
		return false, nil, nil
	}
	skipReview := prof != nil && prof.ReviewRounds == 0
	if !skipReview {
		hasTrace := strings.TrimSpace(raftFiles["trace.md"]) != ""
		if !hasTrace && strings.TrimSpace(cli.LenientFront(raftDoc)["layers"]) == "reviewed" {
			for name, body := range raftFiles {
				if strings.HasPrefix(name, "trace-") && strings.HasSuffix(name, ".md") && strings.TrimSpace(body) != "" {
					hasTrace = true
					break
				}
			}
		}
		if !hasTrace {
			return false, nil, nil
		}
	}

	reg, regOK := d.registryAt(d.mainRef())
	if !regOK {
		return false, nil, nil
	}
	root, _, rootOK := projects.RootOf(o.path, reg.Roots())
	if !rootOK || root == "" {
		return false, nil, nil
	}

	tr, trErr := store.OpenTracker(d.main)
	var rItem *store.Item
	if trErr == nil && tr != nil {
		rItem, _ = tr.Find(id)
	}
	members := frontmatter.IDList(o.front["issues"])
	if tr != nil && rItem != nil {
		if ordItems, facts, oerr := query.OrderedRaftMembers(d.ctx, d.main, d.env.Environ, tr, *rItem); oerr == nil && len(ordItems) > 0 {
			orderedIDs := make([]string, len(ordItems))
			factByID := make(map[string]added.Fact, len(facts))
			for _, f := range facts {
				factByID[f.ID] = f
			}
			for i, it := range ordItems {
				orderedIDs[i] = it.ID
			}
			waitID, waitBelow := added.Blocker(orderedIDs, facts)
			if waitID != "" && waitBelow == "" {
				return false, nil, nil
			}
			prefix := make([]string, 0, len(ordItems))
			for _, it := range ordItems {
				if waitID != "" && it.ID == waitID {
					break
				}
				if factByID[it.ID].Landed {
					continue
				}
				prefix = append(prefix, it.ID)
			}
			if len(prefix) > 0 {
				members = prefix
			}
		}
	}
	if len(members) == 0 {
		return false, nil, nil
	}
	memberRisks := make([]string, 0, len(members))
	unreadableRisks := 0
	memberFilesMap := make(map[string]map[string]string, len(members))
	for _, mid := range members {
		mDir := root + "/issues/active/" + mid
		mFiles, mOK := d.readFolderAt(topSHA, mDir)
		if !mOK {
			return false, nil, nil
		}
		memberFilesMap[mid] = mFiles
		mDoc := mFiles[mid+".md"]
		if mDoc == "" {
			unreadableRisks++
			continue
		}
		memberRisks = append(memberRisks, cli.LenientFront(mDoc)["risk"])
	}

	level, err := query.LevelForMembers(memberRisks, unreadableRisks)
	if err != nil {
		return false, nil, nil
	}
	layers, err := d.layers(raftDir)
	if err != nil {
		return false, nil, nil
	}
	maxRounds := guardutil.RoundsOf(layers).Code[level]
	if prof != nil {
		maxRounds = prof.ReviewRounds
	}
	if !skipReview {
		if maxRounds <= 0 {
			return false, nil, nil
		}
		mainFiles, mainOK := stateutil.OriginTree(d.ctx, d.main, d.env.Environ)
		isBacklog := func(itemID string) bool {
			if !mainOK {
				return false
			}
			doc := stateutil.DocPath(mainFiles, itemID)
			return doc != "" && stateutil.StateOfPath(doc) == "backlog"
		}

		var checks query.AnswerChecks
		checks.IsBacklog = isBacklog
		if tr != nil && rItem != nil {
			checks = guardutil.AnswerChecksFor(d.ctx, d.main, d.env.Environ, tr, *rItem)
			checks.IsBacklog = isBacklog
		}
		checks.HasNotWorthDoingLesson = func(lessonID string) bool {
			return guardutil.HasNotWorthDoingLessonAt(d.ctx, d.main, d.env.Environ, reg, topSHA, lessonID)
		}
		latest := query.LatestRoundWith(raftFiles, "final", raftDoc, "", checks)
		step := query.NextRoundStep(latest, maxRounds)
		if latest == nil || latest.Malformed != "" || latest.Open != "" || !query.VerdictApproves(latest.Verdict) || step.Kind != "settled" {
			return false, nil, nil
		}
	}

	readyRec := guardutil.ReadyRecordOf(d.ctx, d.main, d.env.Environ, id)
	for _, mid := range members {
		mFiles := memberFilesMap[mid]
		promotedDir := reg.PromotedDir(root, mid)
		promoted, _ := d.readFolderAt(topSHA, promotedDir)

		appText, hasApproval := mFiles[query.ApprovalFile]
		parts, perr := query.PartsOf(mid, mFiles, promoted)
		if perr != nil {
			return false, nil, nil
		}
		rwPath := root + "/issues/active/" + mid + "/" + guardutil.ReworkFile
		var rwState stateutil.ReworkState
		if rwText, _, rwOK := d.gitRaw(d.main, "show", d.mainRef()+":"+rwPath); rwOK {
			entries, perr := guardutil.ParseRework(rwText)
			if perr != nil {
				return false, nil, nil
			}
			hash := query.HashContract(parts)
			designHash, hasDesignHash := "", false
			if dParts, derr := query.DesignReworkPartsOf(mid, mFiles, promoted); derr == nil {
				designHash, hasDesignHash = query.HashContract(dParts), true
			}
			designReady := cli.LenientFront(mFiles[mid+".md"])["design"] == "ready"
			rwState = stateutil.EvalReworkState(entries, designReady, hash, hash != "", designHash, hasDesignHash, "", "", stateutil.LastApprovalWhen(appText))
			if rwState.Open {
				return false, nil, nil
			}
		}

		standing := ""
		if hasApproval {
			standing = query.ApprovalStanding(appText, parts)
		}
		if readyRec.Lands {
			switch {
			case !hasApproval:
				unapproved = append(unapproved, fmt.Sprintf("%s (no approval)", mid))
			case standing != query.ApprovalHolds:
				unapproved = append(unapproved, fmt.Sprintf("%s (%s)", mid, standing))
			case rwState.HasSince:
				unapproved = append(unapproved, fmt.Sprintf("%s (reworked since approval (W%d))", mid, rwState.Since))
			}
		} else if hasApproval {
			if standing != query.ApprovalHolds {
				unapproved = append(unapproved, fmt.Sprintf("%s (%s)", mid, standing))
			} else if rwState.HasSince {
				unapproved = append(unapproved, fmt.Sprintf("%s (reworked since approval (W%d))", mid, rwState.Since))
			}
		}
	}

	if prof != nil && prof.UnapprovedGuesses {
		return true, nil, nil
	}
	return true, nil, unapproved
}
