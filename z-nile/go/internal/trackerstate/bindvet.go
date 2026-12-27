package trackerstate

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"znile/internal/frontmatter"
	"znile/internal/projects"
	"znile/internal/publish"
	"znile/internal/watchmap"
)

// BindMsg holds the parsed fields of a ./zn done Rxxxx: bind commit message.
type BindMsg struct {
	RaftID    string
	IssueIDs  []string
	Verdict   string
	TracePath string
}

var (
	bindSubjectRe  = regexp.MustCompile(`^(R\d{4}): bind (.+)$`)
	bindIssueIDRe  = regexp.MustCompile(`^[fdc]\d{4}$`)
	bindVerdictRe  = regexp.MustCompile(`^Verdict: (approve|changes)$`)
	bindTrailerRe  = regexp.MustCompile(`^(?:Issue|Session|Co-authored-by): .+`)
	postReviewRe   = regexp.MustCompile(`^(?:final-)?(?:review|refute)-\d+\.md$`)
	postLessonRe   = regexp.MustCompile(`^(?:[A-Za-z0-9_-]+/)?skills/[A-Za-z0-9-]+/lessons/[a-z0-9-]+\.md$`)
	finalReviewRe  = regexp.MustCompile(`^final-review-(\d+)\.md$`)
	postSpendDRe   = regexp.MustCompile(`^spend\.d/[^/]+$`)
	spendDTSVRe    = regexp.MustCompile(`^spend\.d/[^/]+\.tsv$`)
	postIssueActRe = regexp.MustCompile(`/issues/active/([fdc]\d{4})/(.+)$`)
	postIssueAnyRe = regexp.MustCompile(`/issues/([fdc]\d{4})/(.+)$`)
	traceCommitRe  = regexp.MustCompile(`\nCommit:[ \t]*([0-9a-fA-F]+)`)
	revVerdictRe   = regexp.MustCompile(`\n[Vv]erdict:[ \t]*([A-Za-z]+)`)
	statusLineRe   = regexp.MustCompile(`^status:[ \t]*`)
	statusDoneRe   = regexp.MustCompile(`^status:[ \t]*done`)
	hexTokenRe     = regexp.MustCompile(`[0-9a-fA-F]+`)
	titleSpaceRe   = regexp.MustCompile("[\t\n\r]")
)

// ParseBindMessage parses a ./zn done binding commit message and fails closed on any unexpected line or duplicate.
func ParseBindMessage(msg string) (BindMsg, bool) {
	normalized := strings.ReplaceAll(msg, "\r\n", "\n")
	lines := strings.Split(normalized, "\n")
	if len(lines) == 0 {
		return BindMsg{}, false
	}
	m := bindSubjectRe.FindStringSubmatch(lines[0])
	if m == nil {
		return BindMsg{}, false
	}
	raftID, rest := m[1], m[2]
	parts := strings.Split(rest, ", ")
	issueIDs := make([]string, 0, len(parts))
	seen := make(map[string]bool, len(parts))
	for _, tok := range parts {
		if !bindIssueIDRe.MatchString(tok) || seen[tok] {
			return BindMsg{}, false
		}
		seen[tok] = true
		issueIDs = append(issueIDs, tok)
	}
	if len(issueIDs) == 0 {
		return BindMsg{}, false
	}
	var verdict, tracePath string
	traceSuffix := "/rafts/done/" + raftID + "/trace.md"
	for _, line := range lines[1:] {
		if line == "" {
			continue
		}
		if vm := bindVerdictRe.FindStringSubmatch(line); vm != nil {
			if verdict != "" {
				return BindMsg{}, false
			}
			verdict = vm[1]
			continue
		}
		if tp, ok := strings.CutPrefix(line, "Trace: "); ok {
			if tracePath != "" || len(tp) <= len(traceSuffix) || !strings.HasSuffix(tp, traceSuffix) {
				return BindMsg{}, false
			}
			tracePath = tp
			continue
		}
		if bindTrailerRe.MatchString(line) {
			continue
		}
		return BindMsg{}, false
	}
	if verdict == "" || tracePath == "" {
		return BindMsg{}, false
	}
	return BindMsg{RaftID: raftID, IssueIDs: issueIDs, Verdict: verdict, TracePath: tracePath}, true
}

func bindPlainPath(path string) string {
	if why := NotPlain(path); why != "" {
		return why
	}
	if configNames[strings.ToLower(path[strings.LastIndex(path, "/")+1:])] {
		return "configuration file"
	}
	return ""
}

// IsPostFinishPath reports whether path is an allowed post-finish tracker file for raftID or one of memberSet.
func IsPostFinishPath(path, raftID string, memberSet map[string]bool) bool {
	if bindPlainPath(path) != "" {
		return false
	}
	if postLessonRe.MatchString(path) {
		return true
	}
	raftMarker := "/rafts/active/" + raftID + "/"
	if idx := strings.Index(path, raftMarker); idx >= 0 {
		rel := path[idx+len(raftMarker):]
		low := strings.ToLower(rel)
		if low == "check.sh" || strings.HasPrefix(low, "acceptance/") {
			return false
		}
		if rel == "trace.md" || rel == "spend.md" || rel == "harvest.md" || rel == raftID+".md" ||
			postReviewRe.MatchString(rel) || postSpendDRe.MatchString(rel) {
			return true
		}
		return false
	}
	var issueID, issueRel string
	if m := postIssueActRe.FindStringSubmatch(path); m != nil {
		issueID, issueRel = m[1], m[2]
	} else if m := postIssueAnyRe.FindStringSubmatch(path); m != nil {
		issueID, issueRel = m[1], m[2]
	}
	if issueID != "" && memberSet[issueID] {
		low := strings.ToLower(issueRel)
		if low == "check.sh" || strings.HasPrefix(low, "acceptance/") {
			return false
		}
		if issueRel == issueID+".md" || issueRel == "approval.md" || issueRel == "provenance.md" ||
			issueRel == "guesses.md" || issueRel == "decisions.md" || issueRel == "rework.md" || issueRel == "harvest.md" || issueRel == "spend.md" ||
			postSpendDRe.MatchString(issueRel) {
			return true
		}
	}
	return false
}

func statusOnlyDone(oldText, newText string) bool {
	oldLines := strings.Split(strings.ReplaceAll(oldText, "\r\n", "\n"), "\n")
	newLines := strings.Split(strings.ReplaceAll(newText, "\r\n", "\n"), "\n")
	if len(oldLines) != len(newLines) || len(oldLines) < 3 || oldLines[0] != "---" || newLines[0] != "---" {
		return false
	}
	inFront := true
	changed := 0
	for i := 1; i < len(oldLines); i++ {
		ol, nl := oldLines[i], newLines[i]
		if inFront && ol == "---" && nl == "---" {
			inFront = false
			continue
		}
		if ol != nl {
			if !inFront {
				return false
			}
			if !statusLineRe.MatchString(ol) || !statusDoneRe.MatchString(nl) {
				return false
			}
			changed++
		}
	}
	return !inFront && changed == 1
}

func hasDeliveredRow(text, raftID string) bool {
	needle := "raft=" + raftID
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if strings.Contains(line, "| delivered |") && strings.Contains(line, needle) {
			return true
		}
	}
	return false
}

func spendHeaderOK(text, id string) bool {
	norm := strings.ReplaceAll(text, "\r\n", "\n")
	first := norm
	if nl := strings.IndexByte(norm, '\n'); nl >= 0 {
		first = norm[:nl]
	}
	prefix := "# Spend: " + id
	return first == prefix || strings.HasPrefix(first, prefix+" ") || strings.HasPrefix(first, prefix+":")
}

func promotedPrefix(home, id string) string {
	if home == "." || home == "" {
		return "tests/acceptance/" + id + "/"
	}
	return home + "/tests/acceptance/" + id + "/"
}

// JudgeBindDelta verifies that entries between mechanical merge tree M and bind commit sha match only valid bind promotions and moves.
func JudgeBindDelta(entries []Entry, baseTree, resultTree Tree, readBlob func(string) (string, bool), msg BindMsg, raftRoot, raftHome string, memberRoots, memberHomes map[string]string) string {
	if raftHome == "" {
		return fmt.Sprintf("missing home for raft %s", msg.RaftID)
	}
	raftActivePrefix := raftRoot + "/rafts/active/" + msg.RaftID + "/"
	raftDonePrefix := raftRoot + "/rafts/done/" + msg.RaftID + "/"
	raftPromPfx := promotedPrefix(raftHome, msg.RaftID)
	doneDirs := map[string]string{msg.RaftID: raftRoot + "/rafts/done/" + msg.RaftID}
	for _, id := range msg.IssueIDs {
		mr, okR := memberRoots[id]
		_, okH := memberHomes[id]
		if !okR || !okH || mr == "" {
			return fmt.Sprintf("missing root or home for member %s", id)
		}
		doneDirs[id] = mr + "/issues/done/" + id
	}
	folded := make(map[string]int, len(resultTree))
	for path := range resultTree {
		folded[strings.ToLower(path)]++
		if strings.HasPrefix(path, raftActivePrefix) {
			return fmt.Sprintf("active raft file remains after bind: %s", path)
		}
		for _, id := range msg.IssueIDs {
			if strings.HasPrefix(path, memberRoots[id]+"/issues/active/"+id+"/") {
				return fmt.Sprintf("active member file remains after bind: %s", path)
			}
		}
	}
	if _, ok := resultTree[raftDonePrefix+msg.RaftID+".md"]; !ok {
		return fmt.Sprintf("missing done raft doc %s%s.md", raftDonePrefix, msg.RaftID)
	}
	for _, id := range msg.IssueIDs {
		docPath := memberRoots[id] + "/issues/done/" + id + "/" + id + ".md"
		if _, ok := resultTree[docPath]; !ok {
			return fmt.Sprintf("missing done member doc %s", docPath)
		}
	}
	raftHasSpecLuau := false
	for path, blob := range baseTree {
		if rel, ok := strings.CutPrefix(path, raftActivePrefix+"acceptance/"); ok {
			if !strings.Contains(rel, "/") && strings.HasSuffix(rel, ".spec.luau") {
				raftHasSpecLuau = true
			}
			dest := raftPromPfx + rel
			if resultTree[dest] != blob {
				return fmt.Sprintf("acceptance spec %s not promoted identically to %s", path, dest)
			}
			if _, still := resultTree[path]; still {
				return fmt.Sprintf("acceptance spec %s was not removed from active/", path)
			}
		}
		for _, id := range msg.IssueIDs {
			accPrefix := memberRoots[id] + "/issues/active/" + id + "/acceptance/"
			if rel, ok := strings.CutPrefix(path, accPrefix); ok {
				dest := promotedPrefix(memberHomes[id], id) + rel
				if resultTree[dest] != blob {
					return fmt.Sprintf("acceptance spec %s not promoted identically to %s", path, dest)
				}
				if _, still := resultTree[path]; still {
					return fmt.Sprintf("acceptance spec %s was not removed from active/", path)
				}
			}
		}
	}

	checkDocMove := func(oldBlob string, hasOld bool, newBlob, path string) string {
		if !hasOld {
			return fmt.Sprintf("%s has no active/ source", path)
		}
		if newBlob == oldBlob {
			return ""
		}
		oldText, okO := readBlob(oldBlob)
		newText, okN := readBlob(newBlob)
		if !okO || !okN || !statusOnlyDone(oldText, newText) {
			return fmt.Sprintf("%s changed beyond status: done", path)
		}
		return ""
	}
	checkCheckShMove := func(oldBlob string, hasOld bool, newBlob, path string) string {
		if !hasOld {
			return fmt.Sprintf("%s has no active/ source", path)
		}
		if newBlob == oldBlob {
			return ""
		}
		oldText, okO := readBlob(oldBlob)
		newText, okN := readBlob(newBlob)
		if !okO || !okN || publish.RewriteCheckPaths(oldText, doneDirs) != newText {
			return fmt.Sprintf("%s changed beyond paths.rewrite", path)
		}
		return ""
	}

	for _, e := range entries {
		if bad := bindPlainPath(e.Path); bad != "" {
			return fmt.Sprintf("%s is invalid (%s)", e.Path, bad)
		}
		for _, mode := range []string{e.OldMode, e.NewMode} {
			if mode != noMode && !regular[mode] {
				return fmt.Sprintf("%s has non-regular mode %s", e.Path, mode)
			}
		}
		if e.NewMode != noMode && folded[strings.ToLower(e.Path)] > 1 {
			return fmt.Sprintf("%s collides in case with another path", e.Path)
		}
		handled := false
		if rel, ok := strings.CutPrefix(e.Path, raftActivePrefix); ok {
			if e.Status != "D" {
				return fmt.Sprintf("%s: active raft file must be deleted", e.Path)
			}
			if accRel, isAcc := strings.CutPrefix(rel, "acceptance/"); isAcc {
				if resultTree[raftPromPfx+accRel] != e.OldBlob {
					return fmt.Sprintf("%s: acceptance spec not promoted identically", e.Path)
				}
			} else if _, okDone := resultTree[raftDonePrefix+rel]; !okDone {
				return fmt.Sprintf("%s: missing moved raft file in done/", e.Path)
			}
			handled = true
		} else if rel, ok := strings.CutPrefix(e.Path, raftDonePrefix); ok {
			if e.Status != "A" {
				return fmt.Sprintf("%s: done raft file must be newly added", e.Path)
			}
			if strings.HasPrefix(rel, "acceptance/") {
				return fmt.Sprintf("%s: acceptance specs must be promoted, not moved to done/", e.Path)
			}
			oldBlob, hasOld := baseTree[raftActivePrefix+rel]
			switch {
			case rel == msg.RaftID+".md":
				if why := checkDocMove(oldBlob, hasOld, e.NewBlob, e.Path); why != "" {
					return why
				}
			case rel == "check.sh":
				if why := checkCheckShMove(oldBlob, hasOld, e.NewBlob, e.Path); why != "" {
					return why
				}
			case rel == "spend.md":
				newText, okN := readBlob(e.NewBlob)
				if !okN || !spendHeaderOK(newText, msg.RaftID) {
					return fmt.Sprintf("%s: invalid raft spend.md header", e.Path)
				}
			case spendDTSVRe.MatchString(rel):
				if hasOld && oldBlob != e.NewBlob {
					oldText, okO := readBlob(oldBlob)
					newText, okN := readBlob(e.NewBlob)
					if !okO || !okN || !strings.HasPrefix(newText, oldText) {
						return fmt.Sprintf("%s: raft spend.d file was not appended", e.Path)
					}
				}
			default:
				if !hasOld || e.NewBlob != oldBlob {
					return fmt.Sprintf("%s: unexpected or modified raft file", e.Path)
				}
			}
			handled = true
		} else if accRel, ok := strings.CutPrefix(e.Path, raftPromPfx); ok {
			if e.Status != "A" {
				return fmt.Sprintf("%s: promoted acceptance spec must be newly added", e.Path)
			}
			srcPath := raftActivePrefix + "acceptance/" + accRel
			_, hasSrcWatch := baseTree[raftActivePrefix+"acceptance/watch.txt"]
			if accRel == "watch.txt" && !hasSrcWatch {
				if !raftHasSpecLuau {
					return fmt.Sprintf("%s: synthesized watch.txt requires promoted *.spec.luau", e.Path)
				}
				text, okN := readBlob(e.NewBlob)
				if !okN {
					return fmt.Sprintf("%s: unreadable synthesized watch.txt", e.Path)
				}
				paths, why := watchmap.Parse(text)
				if why != "" {
					return fmt.Sprintf("%s: invalid synthesized watch.txt: %s", e.Path, why)
				}
				if len(paths) == 0 {
					return fmt.Sprintf("%s: empty synthesized watch.txt", e.Path)
				}
				for _, p := range paths {
					if _, exists := resultTree[p]; !exists {
						return fmt.Sprintf("%s: synthesized watch.txt names missing path %s", e.Path, p)
					}
				}
			} else {
				if srcBlob, hasSrc := baseTree[srcPath]; !hasSrc || srcBlob != e.NewBlob {
					return fmt.Sprintf("%s: promoted blob does not match %s", e.Path, srcPath)
				}
				if _, still := resultTree[srcPath]; still {
					return fmt.Sprintf("%s: %s still present in active/", e.Path, srcPath)
				}
			}
			handled = true
		}
		if !handled {
			for _, id := range msg.IssueIDs {
				activePfx := memberRoots[id] + "/issues/active/" + id + "/"
				donePfx := memberRoots[id] + "/issues/done/" + id + "/"
				promPfx := promotedPrefix(memberHomes[id], id)
				if rel, ok := strings.CutPrefix(e.Path, activePfx); ok {
					if e.Status != "D" {
						return fmt.Sprintf("%s: active member file must be deleted", e.Path)
					}
					if accRel, isAcc := strings.CutPrefix(rel, "acceptance/"); isAcc {
						if resultTree[promPfx+accRel] != e.OldBlob {
							return fmt.Sprintf("%s: acceptance spec not promoted identically", e.Path)
						}
					} else if _, okDone := resultTree[donePfx+rel]; !okDone {
						return fmt.Sprintf("%s: missing moved member file in done/", e.Path)
					}
					handled = true
					break
				}
				if rel, ok := strings.CutPrefix(e.Path, donePfx); ok {
					if e.Status != "A" {
						return fmt.Sprintf("%s: done member file must be newly added", e.Path)
					}
					if strings.HasPrefix(rel, "acceptance/") {
						return fmt.Sprintf("%s: acceptance specs must be promoted, not moved to done/", e.Path)
					}
					oldBlob, hasOld := baseTree[activePfx+rel]
					switch {
					case rel == id+".md":
						if why := checkDocMove(oldBlob, hasOld, e.NewBlob, e.Path); why != "" {
							return why
						}
					case rel == "check.sh":
						if why := checkCheckShMove(oldBlob, hasOld, e.NewBlob, e.Path); why != "" {
							return why
						}
					case rel == "provenance.md":
						newText, okN := readBlob(e.NewBlob)
						if !okN {
							return fmt.Sprintf("%s: unreadable provenance.md", e.Path)
						}
						added := newText
						if hasOld {
							oldText, okO := readBlob(oldBlob)
							if !okO || !strings.HasPrefix(newText, oldText) {
								return fmt.Sprintf("%s: provenance.md must only append", e.Path)
							}
							added = newText[len(oldText):]
						}
						if !hasDeliveredRow(added, msg.RaftID) {
							return fmt.Sprintf("%s: missing delivered provenance row for %s", e.Path, msg.RaftID)
						}
					case rel == "spend.md" || spendDTSVRe.MatchString(rel):
						if hasOld && oldBlob != e.NewBlob {
							oldText, okO := readBlob(oldBlob)
							newText, okN := readBlob(e.NewBlob)
							if !okO || !okN || !strings.HasPrefix(newText, oldText) {
								return fmt.Sprintf("%s: member spend file must only append", e.Path)
							}
						}
					default:
						if !hasOld || e.NewBlob != oldBlob {
							return fmt.Sprintf("%s: unexpected or modified member file", e.Path)
						}
					}
					handled = true
					break
				}
				if accRel, ok := strings.CutPrefix(e.Path, promPfx); ok {
					if e.Status != "A" {
						return fmt.Sprintf("%s: promoted acceptance spec must be newly added", e.Path)
					}
					srcPath := activePfx + "acceptance/" + accRel
					if baseTree[srcPath] != e.NewBlob {
						return fmt.Sprintf("%s: promoted blob does not match %s", e.Path, srcPath)
					}
					if _, still := resultTree[srcPath]; still {
						return fmt.Sprintf("%s: %s still present in active/", e.Path, srcPath)
					}
					handled = true
					break
				}
			}
		}
		if !handled {
			return fmt.Sprintf("%s: outside allowed bind delta", e.Path)
		}
	}
	return ""
}

func traceCommitMatches(traceText, finishSHA string) bool {
	norm := "\n" + strings.ReplaceAll(traceText, "\r\n", "\n")
	m := traceCommitRe.FindStringSubmatch(norm)
	if m == nil || len(m[1]) < 7 {
		return false
	}
	return strings.HasPrefix(strings.ToLower(finishSHA), strings.ToLower(m[1]))
}

func highestReviewVerdict(resultTree Tree, donePrefix string, readBlob func(string) (string, bool)) string {
	bestNum := 0
	bestBlob := ""
	for path, blob := range resultTree {
		rel, ok := strings.CutPrefix(path, donePrefix)
		if !ok {
			continue
		}
		m := finalReviewRe.FindStringSubmatch(rel)
		if m == nil {
			continue
		}
		n, _ := strconv.Atoi(m[1])
		if n > bestNum {
			bestNum = n
			bestBlob = blob
		}
	}
	if bestBlob == "" {
		return ""
	}
	text, ok := readBlob(bestBlob)
	if !ok {
		return ""
	}
	m := revVerdictRe.FindStringSubmatch("\n" + strings.ReplaceAll(text, "\r\n", "\n"))
	if m == nil {
		return ""
	}
	return strings.ToLower(m[1])
}

func bindFinishSubject(issueID, title string) string {
	return issueID + ": " + titleSpaceRe.ReplaceAllString(title, " ")
}

// VetBindCommit verifies whether sha is a valid sibling ./zn done Rxxxx: bind 2-parent merge commit, failing closed on any error.
func VetBindCommit(git Git, sha string, regAtParent func(ref string) (projects.Registry, bool)) (bool, string) {
	parOut, ok := git("rev-list", "--parents", "-n", "1", sha)
	if !ok {
		return false, "could not read parents"
	}
	parts := hexTokenRe.FindAllString(parOut, -1)
	if len(parts) != 3 {
		return false, "not a 2-parent merge commit"
	}
	p1, p2 := parts[1], parts[2]

	rawMsg, ok := git("log", "-1", "--format=%B", sha)
	if !ok {
		return false, "could not read commit message"
	}
	msg, ok := ParseBindMessage(rawMsg)
	if !ok {
		return false, "commit message is not a valid bind message"
	}
	reg, ok := regAtParent(p1)
	if !ok {
		return false, "registry at P1 could not be read"
	}
	traceSuffix := "/rafts/done/" + msg.RaftID + "/trace.md"
	raftRoot := strings.TrimSuffix(msg.TracePath, traceSuffix)
	rootToHome := make(map[string]string, len(reg.Projects))
	for _, proj := range reg.Projects {
		rootToHome[proj.Root] = proj.Home
	}
	raftHome, ok := rootToHome[raftRoot]
	if !ok {
		return false, fmt.Sprintf("raft root %s is not registered in P1", raftRoot)
	}

	raftActiveDoc := raftRoot + "/rafts/active/" + msg.RaftID + "/" + msg.RaftID + ".md"
	p1RaftText, ok := git("show", p1+":"+raftActiveDoc)
	if !ok {
		return false, fmt.Sprintf("raft %s is not active in P1", msg.RaftID)
	}
	p2RaftText, ok := git("show", p2+":"+raftActiveDoc)
	if !ok {
		return false, fmt.Sprintf("raft %s is not active in P2", msg.RaftID)
	}
	p1Front, err := frontmatter.Parse(p1RaftText)
	if err != nil {
		return false, fmt.Sprintf("could not parse P1 raft doc: %v", err)
	}
	if _, err := frontmatter.Parse(p2RaftText); err != nil {
		return false, fmt.Sprintf("could not parse P2 raft doc: %v", err)
	}
	p1Issues := frontmatter.IDList(p1Front.Fields["issues"])
	msgSet := make(map[string]bool, len(msg.IssueIDs))
	for _, id := range msg.IssueIDs {
		msgSet[id] = true
	}
	p1Set := make(map[string]bool, len(p1Issues))
	for _, id := range p1Issues {
		if !msgSet[id] {
			return false, fmt.Sprintf("P1 raft member %s missing from bind subject", id)
		}
		p1Set[id] = true
	}

	memberRoots := make(map[string]string, len(msg.IssueIDs))
	memberHomes := make(map[string]string, len(msg.IssueIDs))
	memberTitles := make(map[string]string, len(msg.IssueIDs))
	for _, id := range msg.IssueIDs {
		var foundRoot, foundText string
		for _, proj := range reg.Projects {
			docPath := proj.Root + "/issues/active/" + id + "/" + id + ".md"
			if text, ok := git("show", p2+":"+docPath); ok {
				foundRoot, foundText = proj.Root, text
				break
			}
		}
		if foundRoot == "" {
			return false, fmt.Sprintf("member %s not active in P2", id)
		}
		fm, ferr := frontmatter.Parse(foundText)
		if ferr != nil {
			return false, fmt.Sprintf("could not parse member %s doc: %v", id, ferr)
		}
		if fm.Fields["raft"] != msg.RaftID {
			return false, fmt.Sprintf("member %s does not name raft %s", id, msg.RaftID)
		}
		if !p1Set[id] && fm.Fields["emergent"] != "true" {
			return false, fmt.Sprintf("new member %s is not an emergent member of %s", id, msg.RaftID)
		}
		memberRoots[id] = foundRoot
		memberHomes[id] = rootToHome[foundRoot]
		title := fm.Fields["title"]
		if title == "" {
			title = id
		}
		memberTitles[id] = title
	}

	logOut, ok := git("log", "--first-parent", "--reverse", "--format=%H%x09%P%x09%s", p1+".."+p2)
	if !ok || strings.TrimSpace(logOut) == "" {
		return false, "empty or unreadable P1..P2 history"
	}
	type commitInfo struct {
		sha     string
		parents []string
		subject string
	}
	var commits []commitInfo
	for _, line := range strings.Split(strings.ReplaceAll(logOut, "\r\n", "\n"), "\n") {
		if line == "" {
			continue
		}
		fields := strings.SplitN(line, "\t", 3)
		if len(fields) != 3 || !hexTokenRe.MatchString(fields[0]) {
			return false, "malformed log line in P1..P2"
		}
		commits = append(commits, commitInfo{
			sha:     fields[0],
			parents: hexTokenRe.FindAllString(fields[1], -1),
			subject: fields[2],
		})
	}
	if len(commits) == 0 {
		return false, "no commits in P1..P2"
	}
	wantSubjects := make([]string, len(msg.IssueIDs))
	for i, id := range msg.IssueIDs {
		wantSubjects[i] = bindFinishSubject(id, memberTitles[id])
	}
	if commits[0].subject != wantSubjects[0] || len(commits[0].parents) != 1 {
		return false, fmt.Sprintf("first commit is not layer 1 finish commit (%s)", wantSubjects[0])
	}
	nextLayer := 1
	lastFinishSHA := commits[0].sha
	for _, c := range commits[1:] {
		if nextLayer < len(wantSubjects) && c.subject == wantSubjects[nextLayer] && len(c.parents) == 1 {
			lastFinishSHA = c.sha
			nextLayer++
			continue
		}
		switch len(c.parents) {
		case 1:
			diffOut, ok := git("diff-tree", "--no-commit-id", "--name-only", "-r", "--root", c.sha)
			if !ok {
				return false, fmt.Sprintf("could not read post-finish commit %s", c.sha)
			}
			count := 0
			for _, p := range strings.Split(strings.ReplaceAll(diffOut, "\r\n", "\n"), "\n") {
				if p == "" {
					continue
				}
				count++
				if !IsPostFinishPath(p, msg.RaftID, msgSet) {
					return false, fmt.Sprintf("post-finish commit %s touches disallowed path %s", c.sha, p)
				}
			}
			if count == 0 {
				return false, fmt.Sprintf("empty post-finish commit %s", c.sha)
			}
		case 2:
			if _, ok := git("merge-base", "--is-ancestor", c.parents[1], p1); !ok {
				return false, fmt.Sprintf("side merge %s parent %s is not an ancestor of P1", c.sha, c.parents[1])
			}
			mtOut, ok := git("merge-tree", "--write-tree", c.parents[0], c.parents[1])
			if !ok {
				return false, fmt.Sprintf("sync merge %s did not merge cleanly", c.sha)
			}
			mt := hexTokenRe.FindString(mtOut)
			if mt == "" {
				return false, fmt.Sprintf("could not parse merge-tree for %s", c.sha)
			}
			extraOut, ok := git("diff-tree", "-r", "--name-only", mt, c.sha)
			if !ok {
				return false, fmt.Sprintf("could not diff sync merge %s", c.sha)
			}
			for _, p := range strings.Split(strings.ReplaceAll(extraOut, "\r\n", "\n"), "\n") {
				if p != "" && !IsPostFinishPath(p, msg.RaftID, msgSet) {
					return false, fmt.Sprintf("sync merge %s carries disallowed extra path %s", c.sha, p)
				}
			}
		default:
			return false, fmt.Sprintf("commit %s has unsupported parent count %d", c.sha, len(c.parents))
		}
	}
	if nextLayer < len(wantSubjects) {
		return false, fmt.Sprintf("missing finish commit for %s", msg.IssueIDs[nextLayer])
	}

	mOut, ok := git("merge-tree", "--write-tree", p1, p2)
	if !ok {
		return false, "P1 and P2 do not merge cleanly"
	}
	mTree := hexTokenRe.FindString(mOut)
	if mTree == "" {
		return false, "could not parse merge-tree SHA"
	}
	rawDiff, ok := git("diff-tree", "-r", "--raw", "--no-renames", "--no-abbrev", mTree, sha)
	if !ok {
		return false, "could not diff M..sha"
	}
	entries, parseErr := ParseRaw(rawDiff)
	if parseErr != nil {
		return false, parseErr.Error()
	}
	baseOut, okB := git("ls-tree", "-r", "--full-tree", mTree)
	resOut, okR := git("ls-tree", "-r", "--full-tree", sha)
	if !okB || !okR {
		return false, "could not list M or sha trees"
	}
	baseTree := ParseTree(baseOut)
	resultTree := ParseTree(resOut)
	readBlob := func(blob string) (string, bool) {
		return git("cat-file", "blob", blob)
	}
	traceBlob, ok := resultTree[msg.TracePath]
	if !ok {
		return false, fmt.Sprintf("missing trace file %s in sha", msg.TracePath)
	}
	traceText, ok := readBlob(traceBlob)
	if !ok || !traceCommitMatches(traceText, lastFinishSHA) {
		return false, fmt.Sprintf("trace.md Commit: does not match last finish commit %s", lastFinishSHA)
	}
	doneRaftPrefix := raftRoot + "/rafts/done/" + msg.RaftID + "/"
	if revVerdict := highestReviewVerdict(resultTree, doneRaftPrefix, readBlob); revVerdict == "" || revVerdict != msg.Verdict {
		return false, fmt.Sprintf("highest final-review verdict does not match %s", msg.Verdict)
	}
	if why := JudgeBindDelta(entries, baseTree, resultTree, readBlob, msg, raftRoot, raftHome, memberRoots, memberHomes); why != "" {
		return false, why
	}
	return true, ""
}
