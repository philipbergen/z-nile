package trackerindex

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"znile/internal/store"
	"znile/internal/trackerfmt"
)

var validListStates = []string{"backlog", "active", "done", "closed", "retired"}

func padRight(s string, width int) string {
	n := utf8.RuneCountInString(s)
	if n >= width {
		return s
	}
	const pad = "        "
	if width-n <= len(pad) {
		return s + pad[:width-n]
	}
	return s + strings.Repeat(" ", width-n)
}

func knownTributariesFor(s *Snapshot, projectRoot string) []string {
	names := make([]string, 0)
	for _, p := range s.Projects {
		if projectRoot != "" && p.Root != projectRoot {
			continue
		}
		for _, tr := range s.Tributaries[p.Root] {
			if !slices.Contains(names, tr.Name) {
				names = append(names, tr.Name)
			}
		}
	}
	names = append(names, tributaryUnsorted, tributaryEarlier)
	return names
}

// QueryList evaluates a `zn list` query purely over Snapshot s, returning formatted lines, audit problems, and shared-number warnings.
func QueryList(s *Snapshot, q ListQuery) (ListResult, error) {
	if s == nil {
		return ListResult{}, fmt.Errorf("trackerindex: nil snapshot")
	}
	if q.State != "" && !slices.Contains(validListStates, q.State) {
		known := knownTributariesFor(s, q.ProjectRoot)
		return ListResult{}, fmt.Errorf("list: %s is not a state or a tributary here, or repeats one; states: backlog, active, done, closed, retired; tributaries: %s", q.State, strings.Join(known, ", "))
	}
	if q.Tributary != "" {
		known := knownTributariesFor(s, q.ProjectRoot)
		if !slices.Contains(known, q.Tributary) {
			return ListResult{}, fmt.Errorf("list: %s is not a state or a tributary here, or repeats one; states: backlog, active, done, closed, retired; tributaries: %s", q.Tributary, strings.Join(known, ", "))
		}
	}

	cacheKey := ""
	if !q.AbsPaths {
		cacheKey = q.ProjectRoot + "\x00" + q.State + "\x00" + q.Tributary
		s.listCacheMu.RLock()
		if s.listCache != nil {
			if cached, ok := s.listCache[cacheKey]; ok {
				s.listCacheMu.RUnlock()
				return cached, nil
			}
		}
		s.listCacheMu.RUnlock()
	}

	raftIDs := make(map[string]bool)
	for i := range s.AllDirs {
		d := &s.AllDirs[i]
		if d.Kind == "raft" && d.Where != "retired" {
			raftIDs[d.ID] = true
		}
	}

	order := make([]int, 0, len(s.AllDirs))
	for i := range s.AllDirs {
		if q.ProjectRoot != "" && s.AllDirs[i].Root != q.ProjectRoot {
			continue
		}
		order = append(order, i)
	}
	sort.Slice(order, func(i, j int) bool {
		a, b := &s.AllDirs[order[i]], &s.AllDirs[order[j]]
		ab, bb := a.EffectiveStatus == "blocked", b.EffectiveStatus == "blocked"
		if ab != bb {
			return ab
		}
		if a.ID == b.ID {
			return a.Dir < b.Dir
		}
		return a.ID < b.ID
	})

	var lineOf map[string]string
	if q.Tributary != "" {
		lineOf = make(map[string]string, len(order))
		for _, idx := range order {
			d := &s.AllDirs[idx]
			if d.Kind == "issue" && d.DocExists {
				lineOf[d.ID] = d.Tributary
			}
		}
	}

	lines := make([]string, 0, len(order))
	for _, kind := range []string{"raft", "issue"} {
		for _, idx := range order {
			d := &s.AllDirs[idx]
			if d.Kind != kind || !d.DocExists {
				continue
			}
			state := d.Where
			if kind == "issue" && state == "backlog" && d.Closed {
				state = "closed"
			}
			show := state != "closed"
			if q.State != "" {
				show = state == q.State
			}
			if show && q.Tributary != "" {
				var isUnit bool
				if kind == "raft" {
					isUnit = state != "retired"
				} else {
					isUnit = state != "closed" && !raftIDs[d.Raft]
				}
				own := tributaryNameOf(d.Tributary, state == "done")
				names := []string{own}
				if kind == "raft" {
					mLines := make([]string, 0, len(d.Issues))
					for _, m := range d.Issues {
						mLines = append(mLines, lineOf[m])
					}
					names = tributaryThemesOf(own, mLines)
				}
				show = isUnit && slices.Contains(names, q.Tributary)
			}
			if !show {
				continue
			}
			ftype := "?"
			if kind == "issue" {
				if t, ok := store.TypeForPrefix(d.ID[:1]); ok {
					ftype = t
				}
			} else if d.Type != "" {
				ftype = d.Type
			}
			label := d.Title
			if label == "" {
				label = d.Slug
			}
			suffix := ""
			if state == "closed" {
				suffix = fmt.Sprintf("  (won't do: %s)", d.CloseReason)
			}
			line := padRight(d.ID, 6) + " " + padRight(state, 8) + " " + padRight(ftype, 8) + " " + padRight(d.Raft, 7) + " " + label + suffix
			lines = append(lines, line)
		}
	}

	probs := make([]ItemProblem, 0, len(s.Problems))
	for _, p := range s.Problems {
		if q.AbsPaths && q.RepoRoot != "" {
			p.Path = filepath.Join(q.RepoRoot, filepath.FromSlash(p.Path))
		}
		probs = append(probs, p)
	}

	sharedNums := make([]string, 0, len(s.SharedNumbers))
	for num := range s.SharedNumbers {
		sharedNums = append(sharedNums, num)
	}
	sort.Strings(sharedNums)
	warnings := make([]string, 0, len(sharedNums))
	for _, num := range sharedNums {
		warnings = append(warnings, fmt.Sprintf("warning: number %s is used by %s", num, strings.Join(s.SharedNumbers[num], ", ")))
	}

	res := ListResult{
		Lines:         lines,
		Problems:      probs,
		Warnings:      warnings,
		MainCommitSHA: s.Key.MainCommitSHA,
		TrackerTree:   s.Key.TrackerTreeSHA,
	}
	if cacheKey != "" {
		s.listCacheMu.Lock()
		if s.listCache == nil {
			s.listCache = make(map[string]ListResult, 4)
		}
		if len(s.listCache) < 16 {
			s.listCache[cacheKey] = res
		}
		s.listCacheMu.Unlock()
	}
	return res, nil
}

// QueryStatus evaluates a `zn status [<id>]` query purely over Snapshot s.
func QueryStatus(s *Snapshot, id string) (StatusResult, error) {
	if s == nil {
		return StatusResult{}, fmt.Errorf("trackerindex: nil snapshot")
	}
	if id != "" {
		it, ok := s.Items[id]
		if !ok || !it.DocExists {
			return StatusResult{}, fmt.Errorf("%s is not on origin/main", id)
		}
		return StatusResult{
			Status:        it.EffectiveStatus,
			MainCommitSHA: s.Key.MainCommitSHA,
			StatusRefSHA:  s.Key.StatusRefSHA,
		}, nil
	}

	// List all non-done, non-closed, non-retired items in sorted Doc path order matching status.go.
	s.statusCacheMu.RLock()
	if s.statusAll != nil {
		res := *s.statusAll
		s.statusCacheMu.RUnlock()
		return res, nil
	}
	s.statusCacheMu.RUnlock()

	docs := make([]*IndexedItem, 0, len(s.Items))
	for _, it := range s.Items {
		if !it.DocExists || it.Where == "done" || it.Where == "retired" || it.EffectiveStatus == "closed" {
			continue
		}
		docs = append(docs, it)
	}
	sort.Slice(docs, func(i, j int) bool {
		ab, bb := docs[i].EffectiveStatus == "blocked", docs[j].EffectiveStatus == "blocked"
		if ab != bb {
			return ab
		}
		return docs[i].Doc < docs[j].Doc
	})

	lines := make([]string, 0, len(docs))
	for _, it := range docs {
		lines = append(lines, fmt.Sprintf("%s %s %s", it.ID, it.EffectiveStatus, it.Title))
	}
	res := StatusResult{
		Lines:         lines,
		MainCommitSHA: s.Key.MainCommitSHA,
		StatusRefSHA:  s.Key.StatusRefSHA,
	}
	s.statusCacheMu.Lock()
	cp := res
	s.statusAll = &cp
	s.statusCacheMu.Unlock()
	return res, nil
}

// QueryWorkSummary evaluates indexed item/raft readiness, dependencies, effective statuses, approvals, and claims for `zn work next`.
func QueryWorkSummary(s *Snapshot, q WorkQuery) (WorkSummary, error) {
	if s == nil {
		return WorkSummary{}, fmt.Errorf("trackerindex: nil snapshot")
	}
	// QueryWorkSummary always includes every open raft and open issue so callers
	// (such as work.CollectHot / work.Decide) keep the full enclosing-raft and
	// dependency graph. q.Unit is used solely to additionally include a `done`
	// raft when explicitly named (matching workread.Collect).
	wantDoneRaft := ""
	if q.Unit != "" {
		if it := s.Items[q.Unit]; it != nil && it.DocExists && it.Kind == "raft" && it.Where == "done" {
			wantDoneRaft = q.Unit
		}
	}
	cacheKey := q.Project + "\x00" + q.Tributary + "\x00" + wantDoneRaft
	s.workCacheMu.RLock()
	if s.workCache != nil {
		if cached, ok := s.workCache[cacheKey]; ok {
			s.workCacheMu.RUnlock()
			return cached, nil
		}
	}
	s.workCacheMu.RUnlock()
	doneDepSet := make(map[string]bool)
	landed := func(depID string) bool {
		if it := s.Items[depID]; it != nil && it.Where == "done" {
			doneDepSet[depID] = true
			return true
		}
		return false
	}

	groupedBy := make(map[string]string)
	for _, id := range s.ItemIDs {
		rf := s.Items[id]
		if rf == nil || rf.Kind != "raft" || !rf.DocExists || rf.Where == "done" || rf.Where == "retired" {
			continue
		}
		for _, mid := range rf.Issues {
			if groupedBy[mid] == "" {
				groupedBy[mid] = rf.ID
			}
		}
	}

	takenRaftSlugSet := make(map[string]bool)
	for _, id := range s.ItemIDs {
		it := s.Items[id]
		if it != nil && it.Kind == "raft" && it.DocExists && strings.HasPrefix(it.Slug, "coupled-") {
			takenRaftSlugSet[it.Slug] = true
		}
	}
	takenRaftSlugs := make([]string, 0, len(takenRaftSlugSet))
	for slug := range takenRaftSlugSet {
		takenRaftSlugs = append(takenRaftSlugs, slug)
	}
	sort.Strings(takenRaftSlugs)

	items := make([]WorkItemSummary, 0)
	rafts := make([]WorkRaftSummary, 0)
	for _, id := range s.ItemIDs {
		it := s.Items[id]
		if it == nil || !it.DocExists || it.Where == "retired" {
			continue
		}
		if it.Where == "done" && (wantDoneRaft == "" || it.ID != wantDoneRaft) {
			continue
		}
		if q.Project != "" && it.Project != q.Project && it.Root != q.Project {
			continue
		}
		if q.Tributary != "" && !slices.Contains(it.Themes, q.Tributary) && it.Tributary != q.Tributary {
			continue
		}
		if it.Kind == "issue" {
			depsMet := true
			for _, dep := range it.DependsOn {
				if !landed(dep) {
					depsMet = false
				}
			}
			depsCopy := append([]string(nil), it.DependsOn...)
			if depsCopy == nil {
				depsCopy = []string{}
			}
			gb := ""
			if it.Raft == "" {
				gb = groupedBy[it.ID]
			}
			items = append(items, WorkItemSummary{
				ID:              it.ID,
				Title:           it.Title,
				Slug:            it.Slug,
				Where:           it.Where,
				Root:            it.Root,
				Project:         it.Project,
				Dir:             it.Dir,
				Doc:             it.Doc,
				Kind:            it.Kind,
				Type:            it.Type,
				Raft:            it.Raft,
				GroupedBy:       gb,
				Design:          it.Design,
				Risk:            it.Risk,
				Tributary:       it.Tributary,
				Cohort:          it.Cohort,
				Touched:         append([]string(nil), it.Touched...),
				Status:          it.EffectiveStatus,
				Stamp:           it.StatusStamp,
				Closed:          it.Closed,
				DependsOn:       depsCopy,
				DepsMet:         depsMet,
				HasCheckSh:      it.HasCheckSh,
				HasGuesses:      it.HasGuesses,
				GuessesCount:    it.GuessesCount,
				HasApproval:     it.HasApproval,
				ApprovalValid:   it.ApprovalValid,
				ApprovalState:   it.ApprovalState,
				HasRework:       it.HasRework,
				ReworkOpen:      it.ReworkOpen,
				HasOpenHuman:    it.HasOpenHuman,
				HasQuestions:    it.HasQuestions,
				HasIdeaReview:   it.HasIdeaReview,
				IdeaApproved:    it.IdeaApproved,
				Idea:            it.Idea,
				DraftBlock:      it.IdeaRefusal,
				Size:            it.Size,
				Added:           it.HasWaits,
				Solo:            it.Solo,
				DocBlobSHA:      it.DocBlobSHA,
				EffectiveStatus: it.EffectiveStatus,
			})
		} else if it.Kind == "raft" {
			orderSpecs := make([]trackerfmt.OrderMember, 0, len(it.Issues))
			for _, mid := range it.Issues {
				var mdeps []string
				if mi := s.Items[mid]; mi != nil {
					mdeps = mi.DependsOn
				}
				orderSpecs = append(orderSpecs, trackerfmt.OrderMember{ID: mid, DependsOn: mdeps})
			}
			orderedIssues := append([]string(nil), it.Issues...)
			orderErr := ""
			if ord, oerr := trackerfmt.OrderMembers(it.ID, it.OrderSection, orderSpecs); oerr == nil && len(ord) > 0 {
				orderedIssues = ord
			} else if oerr != nil {
				orderErr = oerr.Error()
			}
			if orderedIssues == nil {
				orderedIssues = []string{}
			}
			designReady := it.Design == "ready"
			depsMet := true
			outside := make([]string, 0)
			var levels []string
			roundsProb := ""
			for _, mid := range orderedIssues {
				landed(mid)
				mi := s.Items[mid]
				if mi == nil || mi.Design != "ready" {
					designReady = false
				}
				if mi != nil {
					for _, dep := range mi.DependsOn {
						if slices.Contains(orderedIssues, dep) {
							continue
						}
						if !slices.Contains(outside, dep) {
							outside = append(outside, dep)
						}
						if !landed(dep) {
							depsMet = false
						}
					}
					if lvl, lerr := trackerfmt.ParseRiskLevel(mi.Risk); lerr == nil {
						levels = append(levels, lvl)
					} else if roundsProb == "" {
						roundsProb = fmt.Sprintf("%s: %s", mid, lerr)
					}
				}
			}
			if rh, ok := s.ReadyHolders[it.ID]; ok {
				ons := rh.Ons
				if len(ons) == 0 && rh.On != "" {
					ons = []string{rh.On}
				}
				for _, onID := range ons {
					landed(onID)
				}
			}
			blockedReason := ""
			if it.EffectiveStatus == "blocked" {
				blockedReason = it.Blocked
				if blockedReason == "" {
					blockedReason = "blocked"
				}
			}
			rafts = append(rafts, WorkRaftSummary{
				ID:              it.ID,
				Slug:            it.Slug,
				Title:           it.Title,
				Where:           it.Where,
				Root:            it.Root,
				Project:         it.Project,
				Dir:             it.Dir,
				Doc:             it.Doc,
				Type:            it.Type,
				Tributary:       it.Tributary,
				Design:          it.Design,
				Level:           trackerfmt.HighestLevel(levels),
				RoundsProblem:   roundsProb,
				OrderErr:        orderErr,
				Status:          it.EffectiveStatus,
				Blocked:         blockedReason,
				Stamp:           it.StatusStamp,
				Single:          it.Single,
				Light:           it.Light,
				Issues:          orderedIssues,
				DependsOn:       outside,
				DepsMet:         depsMet,
				DesignReady:     designReady,
				HasQuestions:    it.HasQuestions,
				HasTrace:        it.HasTrace,
				EffectiveStatus: it.EffectiveStatus,
			})
		}
	}
	doneDeps := make([]string, 0, len(doneDepSet))
	for d := range doneDepSet {
		doneDeps = append(doneDeps, d)
	}
	sort.Strings(doneDeps)

	claims := append([]IndexedClaim(nil), s.Claims...)
	if claims == nil {
		claims = []IndexedClaim{}
	}
	holders := make(map[string]ReadyHolder, len(s.ReadyHolders))
	for k, v := range s.ReadyHolders {
		holders[k] = v
	}

	itemsRaw, _ := json.Marshal(items)
	raftsRaw, _ := json.Marshal(rafts)
	claimsRaw, _ := json.Marshal(claims)
	holdersRaw, _ := json.Marshal(holders)
	out := WorkSummary{
		MainCommitSHA:      s.Key.MainCommitSHA,
		TrackerTreeSHA:     s.Key.TrackerTreeSHA,
		PreCodeApprovalOff: s.PreCodeApprovalOff,
		DoneDeps:           doneDeps,
		TakenRaftSlugs:     takenRaftSlugs,
		Items:              items,
		Rafts:              rafts,
		Claims:             claims,
		ReadyHolders:       holders,
		ItemsRaw:           itemsRaw,
		RaftsRaw:           raftsRaw,
		ClaimsRaw:          claimsRaw,
		ReadyHoldersRaw:    holdersRaw,
	}
	s.workCacheMu.Lock()
	if s.workCache == nil {
		s.workCache = make(map[string]WorkSummary)
	}
	s.workCache[cacheKey] = out
	s.workCacheMu.Unlock()
	return out, nil
}
