package trackerstate

import (
	"maps"
	"regexp"
	"slices"
	"strings"

	"znile/internal/dispatch"
	"znile/internal/frontmatter"
	"znile/internal/projects"
	"znile/internal/raftcheck"
	"znile/internal/trackerfmt"
)

const raftCheckTemplate = "z-nile/templates/raft/check.sh"

var (
	raftSubjectRe     = regexp.MustCompile(`^tracker: raft (R[0-9]{4})(?:\s|$)`)
	raftProvRowRe     = regexp.MustCompile(`^\| (\d{4}-\d{2}-\d{2} \d{2}:\d{2}) \| (\S+) \| ([^|]*) \| ([^|]*) \|$`)
	raftProvHumanRe   = regexp.MustCompile(`^human:\S`)
	raftProvAgentRe   = regexp.MustCompile(`^agent:[a-z0-9-]+ effort [A-Za-z0-9]+$`)
	raftProvViaRe     = regexp.MustCompile(`^dispatch:[a-z][a-z0-9-]*$`)
	raftProvEventsMap = map[string]bool{
		"approved":  true,
		"unblocked": true,
		"confirmed": true,
		"ranked":    true,
		"rafted":    true,
		"delivered": true,
	}
)

// IsValidStagedRaft says whether sha, against its single parent, is one backlog raft's staged landing
// (./zn land --raft <R-id>, f0618), returning the raft ID and all affected other item IDs.
func IsValidStagedRaft(git Git, parent, sha string, regAt func(ref string) (projects.Registry, bool)) (raftID string, affected []string, ok bool) {
	resolvedParent, resolvedSHA, ok := singleParent(git, parent, sha)
	if !ok {
		return "", nil, false
	}
	subj, ok := git("log", "-1", "--format=%s", resolvedSHA)
	if !ok {
		return "", nil, false
	}
	m := raftSubjectRe.FindStringSubmatch(subj)
	if m == nil {
		return "", nil, false
	}
	raftID = m[1]
	reg, ok := regAt(resolvedParent)
	if !ok {
		return "", nil, false
	}
	rawDiff, ok := git("diff-tree", "-r", "--raw", "--no-renames", "--no-abbrev", resolvedParent, resolvedSHA)
	if !ok {
		return "", nil, false
	}
	entries, err := ParseRaw(rawDiff)
	if err != nil || len(entries) == 0 {
		return "", nil, false
	}
	beforeRaw, okB := git("ls-tree", "-r", "--full-tree", resolvedParent)
	afterRaw, okA := git("ls-tree", "-r", "--full-tree", resolvedSHA)
	if !okB || !okA {
		return "", nil, false
	}
	beforeTree := ParseTree(beforeRaw)
	afterTree := ParseTree(afterRaw)

	proj, ok := locateBacklogRaft(beforeTree, reg.Projects, raftID)
	if !ok {
		return "", nil, false
	}
	root := proj.Root
	project := proj.Name
	if project == "" {
		project = root
	}
	folder := root + "/rafts/" + raftID
	docPath := folder + "/" + raftID + ".md"
	checkPath := folder + "/check.sh"
	if _, exists := afterTree[checkPath]; !exists {
		return "", nil, false
	}
	beforeDoc, okWas := git("show", resolvedParent+":"+docPath)
	afterDoc, okNow := git("show", resolvedSHA+":"+docPath)
	if !okWas || !okNow {
		return "", nil, false
	}
	beforeFM, errB := frontmatter.Parse(beforeDoc)
	afterFM, errA := frontmatter.Parse(afterDoc)
	if errB != nil || errA != nil {
		return "", nil, false
	}
	had := frontmatter.IDList(beforeFM.Fields["issues"])
	members := frontmatter.IDList(afterFM.Fields["issues"])
	beforeDesign, _ := beforeFM.Get("design")
	afterStatus, _ := afterFM.Get("status")
	if !((len(members) == 0 && len(had) > 0) || (len(members) > 0 && strings.HasPrefix(afterStatus, "prepared-"))) {
		return "", nil, false
	}

	knownSet := map[string]bool{}
	for _, id := range had {
		knownSet[id] = true
	}
	for _, id := range members {
		knownSet[id] = true
	}

	folded := make(map[string]int, len(afterTree))
	for p := range afterTree {
		folded[strings.ToLower(p)]++
	}
	retiring := map[string]bool{}
	carried := map[string]bool{}
	rootSlice := []string{root}
	for _, e := range entries {
		item, ok := ItemOf(e.Path, rootSlice)
		if !ok || !strings.HasPrefix(item.ID, "R") || item.ID == raftID {
			continue
		}
		if strings.HasPrefix(e.Path, root+"/rafts/retired/"+item.ID+"/") && e.Status == "A" {
			retiring[item.ID] = true
		}
	}
	for _, e := range entries {
		item, ok := ItemOf(e.Path, rootSlice)
		if ok && strings.HasPrefix(item.ID, "R") && item.ID != raftID && !retiring[item.ID] &&
			e.Path == root+"/rafts/"+item.ID+"/"+item.ID+".md" && e.Status == "M" {
			carried[item.ID] = true
		}
	}

	for _, e := range entries {
		if notPlain(e.Path) != "" || IsConfig(e.Path) || !plainMode(e.OldMode) || !plainMode(e.NewMode) {
			return "", nil, false
		}
		if e.Status != "D" && e.NewMode != "100644" && !(e.NewMode == "100755" && strings.HasSuffix(e.Path, ".sh")) {
			return "", nil, false
		}
		if e.Status == "A" && folded[strings.ToLower(e.Path)] > 1 {
			return "", nil, false
		}
		if item, ok := ItemOf(e.Path, rootSlice); ok && sequestered(strings.ToLower(item.Rel)) && !sequestered(item.Rel) {
			return "", nil, false
		}
		if dispatch.IsLesson(e.Path) {
			continue
		}
		if strings.HasPrefix(e.Path, folder+"/") {
			rel := strings.TrimPrefix(e.Path, folder+"/")
			if rel == "provenance.md" || (rel == "check.sh" && e.Status == "D") {
				return "", nil, false
			}
			if rel == "check.sh" {
				if !vetRaftCheck(git, resolvedParent, raftID, checkPath, project, beforeDesign, beforeTree, e) {
					return "", nil, false
				}
				continue
			}
			if sequestered(rel) && beforeDesign == "ready" {
				return "", nil, false
			}
			continue
		}
		item, ok := ItemOf(e.Path, rootSlice)
		if !ok {
			return "", nil, false
		}
		if strings.HasPrefix(item.ID, "R") {
			if retiring[item.ID] && ((strings.HasPrefix(e.Path, root+"/rafts/"+item.ID+"/") && e.Status == "D") ||
				(strings.HasPrefix(e.Path, root+"/rafts/retired/"+item.ID+"/") && e.Status == "A")) {
				continue
			}
			if carried[item.ID] && e.Path == root+"/rafts/"+item.ID+"/"+item.ID+".md" && e.Status == "M" {
				continue
			}
			return "", nil, false
		}
		if !knownSet[item.ID] || item.Dir != root+"/issues/"+item.ID {
			return "", nil, false
		}
		if !vetRaftMemberEntry(git, resolvedParent, resolvedSHA, root, raftID, item, e, beforeTree, retiring, carried) {
			return "", nil, false
		}
	}

	for other := range retiring {
		if !vetRetiringRaft(git, beforeTree, afterTree, reg.Projects, root, raftID, other) {
			return "", nil, false
		}
	}
	for other := range carried {
		if !vetCarriedRaft(git, beforeTree, afterTree, reg.Projects, root, other) {
			return "", nil, false
		}
	}

	for _, mID := range members {
		mDoc, ok := git("show", resolvedSHA+":"+root+"/issues/"+mID+"/"+mID+".md")
		if !ok {
			return "", nil, false
		}
		mFM, err := frontmatter.Parse(mDoc)
		if err != nil {
			return "", nil, false
		}
		mDesign, _ := mFM.Get("design")
		mRaft, _ := mFM.Get("raft")
		if mDesign != "ready" || mRaft != raftID {
			return "", nil, false
		}
	}

	affectedSet := map[string]bool{}
	for id := range knownSet {
		affectedSet[id] = true
	}
	for id := range retiring {
		affectedSet[id] = true
	}
	for id := range carried {
		affectedSet[id] = true
	}
	affected = slices.Sorted(maps.Keys(affectedSet))
	return raftID, affected, true
}

func locateBacklogRaft(tree Tree, projs []projects.Project, raftID string) (projects.Project, bool) {
	var found projects.Project
	count := 0
	for _, p := range projs {
		backlogDoc := p.Root + "/rafts/" + raftID + "/" + raftID + ".md"
		if _, ok := tree[backlogDoc]; ok {
			found = p
			count++
		}
		for _, life := range []string{"active/", "done/", "retired/"} {
			prefix := p.Root + "/rafts/" + life + raftID + "/"
			for path := range tree {
				if strings.HasPrefix(path, prefix) {
					return projects.Project{}, false
				}
			}
		}
	}
	return found, count == 1
}

func vetRaftCheck(git Git, resolvedParent, raftID, checkPath, project, beforeDesign string, beforeTree Tree, e Entry) bool {
	if oldBlob, had := beforeTree[checkPath]; had && oldBlob == e.NewBlob {
		return true
	}
	if beforeDesign == "ready" {
		return false
	}
	newText, okNew := git("cat-file", "blob", e.NewBlob)
	if !okNew {
		return false
	}
	tpl, okTpl := git("show", resolvedParent+":"+raftCheckTemplate)
	if !okTpl {
		return false
	}
	rendered := raftcheck.Render(tpl, map[string]string{"ID": raftID, "PROJECT": project})
	return raftcheck.Judge(newText, rendered) == ""
}

func vetRetiringRaft(git Git, beforeTree, afterTree Tree, projs []projects.Project, root, raftID, other string) bool {
	p, ok := locateBacklogRaft(beforeTree, projs, other)
	if !ok || p.Root != root {
		return false
	}
	fromPrefix := root + "/rafts/" + other + "/"
	toPrefix := root + "/rafts/retired/" + other + "/"
	from := map[string]string{}
	for path, blob := range beforeTree {
		if rel, ok := strings.CutPrefix(path, fromPrefix); ok {
			from[rel] = blob
		}
	}
	to := map[string]string{}
	for path, blob := range afterTree {
		if strings.HasPrefix(path, fromPrefix) {
			return false
		}
		if rel, ok := strings.CutPrefix(path, toPrefix); ok {
			to[rel] = blob
		}
	}
	if len(from) == 0 || len(from) != len(to) {
		return false
	}
	doc := other + ".md"
	for rel, oldBlob := range from {
		newBlob, moved := to[rel]
		if !moved {
			return false
		}
		if rel == doc {
			was, okW := git("cat-file", "blob", oldBlob)
			now, okN := git("cat-file", "blob", newBlob)
			if !okW || !okN {
				return false
			}
			nowFM, err := frontmatter.Parse(now)
			if err != nil {
				return false
			}
			if retired, _ := nowFM.Get("retired"); retired != raftID {
				return false
			}
			if stripRaftLines(trimOneNL(was), "retired:") != stripRaftLines(trimOneNL(now), "retired:") {
				return false
			}
			continue
		}
		if newBlob != oldBlob {
			return false
		}
	}
	return true
}

func vetCarriedRaft(git Git, beforeTree, afterTree Tree, projs []projects.Project, root, other string) bool {
	p, ok := locateBacklogRaft(beforeTree, projs, other)
	if !ok || p.Root != root {
		return false
	}
	docPath := root + "/rafts/" + other + "/" + other + ".md"
	oldBlob, okO := beforeTree[docPath]
	newBlob, okN := afterTree[docPath]
	if !okO || !okN {
		return false
	}
	was, okW := git("cat-file", "blob", oldBlob)
	now, okW2 := git("cat-file", "blob", newBlob)
	if !okW || !okW2 {
		return false
	}
	if stripRaftLines(trimOneNL(was), "issues:", "grouped:") != stripRaftLines(trimOneNL(now), "issues:", "grouped:") {
		return false
	}
	beforeFM, errB := frontmatter.Parse(was)
	afterFM, errA := frontmatter.Parse(now)
	if errB != nil || errA != nil {
		return false
	}
	beforeIDs := frontmatter.IDList(beforeFM.Fields["issues"])
	for _, id := range frontmatter.IDList(afterFM.Fields["issues"]) {
		if !slices.Contains(beforeIDs, id) {
			return false
		}
	}
	return true
}

func vetRaftMemberEntry(git Git, resolvedParent, resolvedSHA, root, raftID string, item Item, e Entry, beforeTree Tree, retiring, carried map[string]bool) bool {
	docPath := root + "/issues/" + item.ID + "/" + item.ID + ".md"
	before, okB := git("show", resolvedParent+":"+docPath)
	after, okA := git("show", resolvedSHA+":"+docPath)
	if !okB || !okA {
		return false
	}
	beforeFM, errB := frontmatter.Parse(before)
	afterFM, errA := frontmatter.Parse(after)
	if errB != nil || errA != nil {
		return false
	}
	was, _ := beforeFM.Get("raft")
	became, _ := afterFM.Get("raft")
	switch item.Rel {
	case item.ID + ".md":
		if e.Status != "M" {
			return false
		}
		if stripRaftLines(trimOneNL(before), "raft:") != stripRaftLines(trimOneNL(after), "raft:") {
			return false
		}
		if (became != "" && became != raftID) || (was != "" && was != raftID && !retiring[was] && !carried[was]) {
			return false
		}
		return true
	case "provenance.md":
		if e.Status == "D" {
			return false
		}
		nowText, okNow := git("show", resolvedSHA+":"+e.Path)
		if !okNow {
			return false
		}
		oldText := ""
		_, hasOld := beforeTree[e.Path]
		if hasOld {
			var okOld bool
			oldText, okOld = git("show", resolvedParent+":"+e.Path)
			if !okOld {
				return false
			}
		}
		return vetRaftProvenance(oldText, hasOld, nowText, item.ID, raftID, became == raftID && was != raftID)
	case "guesses.md":
		if (e.Status != "A" && e.Status != "M") || e.NewMode != "100644" {
			return false
		}
		nowText, okNow := git("show", resolvedSHA+":"+e.Path)
		if !okNow {
			return false
		}
		oldText := ""
		_, hasOld := beforeTree[e.Path]
		if hasOld {
			var okOld bool
			oldText, okOld = git("show", resolvedParent+":"+e.Path)
			if !okOld {
				return false
			}
		}
		return trackerfmt.ValidateRaftGuessesAppend(oldText, hasOld, nowText) == ""
	default:
		return false
	}
}

func stripProvActorSuffix(value string) string {
	if s, ok := strings.CutSuffix(value, " (from git)"); ok {
		return s
	}
	if s, ok := strings.CutSuffix(value, " (from git, first add)"); ok {
		return s
	}
	return value
}

func isLiveProvActor(value string) bool {
	if strings.ContainsAny(value, "\r\n|") {
		return false
	}
	return (raftProvHumanRe.MatchString(value) || raftProvAgentRe.MatchString(value)) && stripProvActorSuffix(value) == value
}

func isValidProvActor(value string) bool {
	base := stripProvActorSuffix(value)
	if base == "unknown" {
		return true
	}
	return !strings.ContainsAny(base, "\r\n|") && (raftProvHumanRe.MatchString(base) || raftProvAgentRe.MatchString(base))
}

func parseProvLines(text, id string) ([]string, bool) {
	norm := trimOneNL(text)
	if norm == "" || strings.ContainsRune(norm, '\r') {
		return nil, false
	}
	lines := strings.Split(norm, "\n")
	if len(lines) < 4 ||
		lines[0] != "# Provenance: "+id ||
		lines[1] != "" ||
		lines[2] != "| when | event | actor | detail |" ||
		lines[3] != "|---|---|---|---|" {
		return nil, false
	}
	for i := 4; i < len(lines); i++ {
		m := raftProvRowRe.FindStringSubmatch(lines[i])
		if m == nil || !raftProvEventsMap[m[2]] || !isValidProvActor(m[3]) {
			return nil, false
		}
	}
	return lines, true
}

func vetRaftProvenance(oldText string, hasOld bool, nextText, id, raftID string, checkRafted bool) bool {
	nextLines, ok := parseProvLines(nextText, id)
	if !ok {
		return false
	}
	before := 4
	if hasOld {
		oldLines, okOld := parseProvLines(oldText, id)
		if !okOld || len(nextLines) <= len(oldLines) {
			return false
		}
		for i := range oldLines {
			if nextLines[i] != oldLines[i] {
				return false
			}
		}
		before = len(oldLines)
	} else if len(nextLines) <= 4 {
		return false
	}
	if checkRafted {
		wantDetail := "raft=" + raftID
		for _, line := range nextLines[before:] {
			m := raftProvRowRe.FindStringSubmatch(line)
			if m == nil || m[2] != "rafted" || !isLiveProvActor(m[3]) {
				return false
			}
			detail := m[4]
			via, hasVia := strings.CutPrefix(detail, wantDetail+"; via=")
			if detail != wantDetail && !(hasVia && raftProvViaRe.MatchString(via)) {
				return false
			}
		}
	}
	return true
}

func stripRaftLines(text string, prefixes ...string) string {
	var keep []string
	for _, line := range strings.Split(text, "\n") {
		if !slices.ContainsFunc(prefixes, func(p string) bool { return strings.HasPrefix(line, p) }) {
			keep = append(keep, line)
		}
	}
	return strings.Join(keep, "\n")
}
