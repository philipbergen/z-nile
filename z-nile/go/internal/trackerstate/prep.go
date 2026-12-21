package trackerstate

import (
	"regexp"
	"slices"
	"strings"

	"znile/internal/dispatch"
	"znile/internal/frontmatter"
)

var prepSubjectRe = regexp.MustCompile(`^tracker: prep ([fdc][0-9]{4})(?:\s|$)`)

// singleParent resolves parent and sha to commit OIDs and confirms sha has strictly one parent equal to parent.
func singleParent(git Git, parent, sha string) (resolvedParent, resolvedSHA string, ok bool) {
	resolvedParent, ok = git("rev-parse", "--verify", "-q", parent+"^{commit}")
	if !ok || resolvedParent == "" {
		return "", "", false
	}
	resolvedSHA, ok = git("rev-parse", "--verify", "-q", sha+"^{commit}")
	if !ok || resolvedSHA == "" {
		return "", "", false
	}
	out, ok := git("rev-list", "--parents", "-n", "1", resolvedSHA)
	if !ok {
		return "", "", false
	}
	fields := strings.Fields(out)
	if len(fields) != 2 || fields[0] != resolvedSHA || fields[1] != resolvedParent {
		return "", "", false
	}
	return resolvedParent, resolvedSHA, true
}

// IsValidDraftToReadyPrep says whether sha, against its parent, is one backlog issue's prep landing: the parent had the
// issue's document in the backlog with design: draft, and sha changes only that issue's folder and lessons, in plain
// regular files with no configuration among them and neither the document nor its check.sh deleted, leaving the
// document with design: ready and a status prepared-*. It names the issue. The tripwire accepts such a commit when its
// issue is not the run's own target (f0618 AC6).
func IsValidDraftToReadyPrep(git Git, parent, sha string, roots []string) (string, bool) {
	raw, ok := git("diff-tree", "-r", "--raw", "--no-renames", "--no-abbrev", parent, sha)
	if !ok {
		return "", false
	}
	entries, err := ParseRaw(raw)
	if err != nil || len(entries) == 0 {
		return "", false
	}
	id, dir := "", ""
	for _, e := range entries {
		if notPlain(e.Path) != "" || IsConfig(e.Path) || !plainMode(e.OldMode) || !plainMode(e.NewMode) {
			return "", false
		}
		if dispatch.IsLesson(e.Path) {
			continue
		}
		item, ok := ItemOf(e.Path, roots)
		if !ok || !backlog(item, roots) || (id != "" && item.ID != id) {
			return "", false
		}
		id, dir = item.ID, item.Dir
		if e.Status == "D" && (item.Rel == item.ID+".md" || item.Rel == "check.sh") {
			return "", false
		}
	}
	if id == "" {
		return "", false
	}
	doc := dir + "/" + id + ".md"
	was, okWas := git("show", parent+":"+doc)
	now, okNow := git("show", sha+":"+doc)
	if !okWas || !okNow {
		return "", false
	}
	before, errBefore := frontmatter.Parse(was)
	after, errAfter := frontmatter.Parse(now)
	if errBefore != nil || errAfter != nil {
		return "", false
	}
	if design, _ := before.Get("design"); design != "draft" {
		return "", false
	}
	design, _ := after.Get("design")
	status, _ := after.Get("status")
	if design != "ready" || !strings.HasPrefix(status, "prepared-") {
		return "", false
	}
	return id, true
}

// IsValidStagedPrep says whether sha, against its parent, is either a draft-to-ready prep
// or a legitimate staged prep/re-prep of a non-closed backlog issue.
func IsValidStagedPrep(git Git, parent, sha string, roots []string) (string, bool) {
	resolvedParent, resolvedSHA, ok := singleParent(git, parent, sha)
	if !ok {
		return "", false
	}
	raw, ok := git("diff-tree", "-r", "--raw", "--no-renames", "--no-abbrev", resolvedParent, resolvedSHA)
	if !ok {
		return "", false
	}
	entries, err := ParseRaw(raw)
	if err != nil || len(entries) == 0 {
		return "", false
	}
	treeRaw, ok := git("ls-tree", "-r", "--full-tree", resolvedSHA)
	if !ok {
		return "", false
	}
	folded := map[string]int{}
	for path := range ParseTree(treeRaw) {
		folded[strings.ToLower(path)]++
	}
	id, dir := "", ""
	docChanged := false
	for _, e := range entries {
		if notPlain(e.Path) != "" || IsConfig(e.Path) || !plainMode(e.OldMode) || !plainMode(e.NewMode) {
			return "", false
		}
		if e.Status != "D" && e.NewMode != "100644" && !(e.NewMode == "100755" && strings.HasSuffix(e.Path, ".sh")) {
			return "", false
		}
		if e.Status == "A" && folded[strings.ToLower(e.Path)] > 1 {
			return "", false
		}
		if dispatch.IsLesson(e.Path) {
			continue
		}
		item, ok := ItemOf(e.Path, roots)
		if !ok || !backlog(item, roots) || (id != "" && item.ID != id) {
			return "", false
		}
		if sequestered(strings.ToLower(item.Rel)) && !sequestered(item.Rel) {
			return "", false
		}
		if e.Status == "D" && (item.Rel == item.ID+".md" || item.Rel == "check.sh") {
			return "", false
		}
		if item.Rel == item.ID+".md" && e.Status == "M" {
			docChanged = true
		}
		id, dir = item.ID, item.Dir
	}
	if id == "" || !docChanged {
		return "", false
	}
	doc := dir + "/" + id + ".md"
	was, okWas := git("show", resolvedParent+":"+doc)
	now, okNow := git("show", resolvedSHA+":"+doc)
	if !okWas || !okNow {
		return "", false
	}
	before, errBefore := frontmatter.Parse(was)
	after, errAfter := frontmatter.Parse(now)
	if errBefore != nil || errAfter != nil {
		return "", false
	}
	beforeDesign, _ := before.Get("design")
	beforeStatus, _ := before.Get("status")
	if (beforeDesign != "draft" && beforeDesign != "reviewed" && beforeDesign != "ready") ||
		beforeStatus == "closed" || strings.HasPrefix(beforeStatus, "closed-") {
		return "", false
	}
	afterDesign, _ := after.Get("design")
	afterStatus, _ := after.Get("status")
	if afterDesign != "ready" || !strings.HasPrefix(afterStatus, "prepared-") {
		return "", false
	}
	if beforeDesign != "draft" {
		subj, ok := git("log", "-1", "--format=%s", resolvedSHA)
		if !ok {
			return "", false
		}
		m := prepSubjectRe.FindStringSubmatch(subj)
		if m == nil || m[1] != id {
			return "", false
		}
	}
	return id, true
}

// plainMode says whether a raw diff mode is a regular file's, or the absent side of an addition or a deletion.
func plainMode(mode string) bool { return mode == "000000" || regular[mode] }

// backlog says whether item is an issue in a backlog folder: <root>/issues/<id>.
func backlog(item Item, roots []string) bool {
	return slices.ContainsFunc(roots, func(r string) bool { return item.Dir == r+"/issues/"+item.ID })
}

// Readied names the items parent..sha makes ready: a backlog issue whose document goes to design: ready, and a
// backlog raft whose status goes to prepared-*. A document that moved into the backlog is judged against where it came
// from, so a stop that puts a ready issue back is not a readying. Only a broker's own landing makes an item ready
// (f0618 AC6): a plain push of one is refused, and the tripwire trips on the run's own target readied any other way.
func Readied(git Git, parent, sha string, roots []string) ([]string, bool) {
	raw, ok := git("diff-tree", "-r", "--raw", "--no-renames", "--no-abbrev", parent, sha)
	if !ok {
		return nil, false
	}
	entries, err := ParseRaw(raw)
	if err != nil {
		return nil, false
	}
	read := func(blob string) string {
		if blob == "" || strings.Trim(blob, "0") == "" {
			return ""
		}
		text, _ := git("cat-file", "blob", blob)
		return text
	}
	gone := map[string]string{} // an item's document deleted somewhere: its blob
	for _, e := range entries {
		if item, ok := ItemOf(e.Path, roots); ok && item.Rel == item.ID+".md" && e.Status == "D" {
			gone[item.ID] = e.OldBlob
		}
	}
	var out []string
	for _, e := range entries {
		item, ok := ItemOf(e.Path, roots)
		if !ok || item.Rel != item.ID+".md" || e.Status == "D" || !inBacklog(item, roots) {
			continue
		}
		before := ""
		if e.Status == "A" {
			before = read(gone[item.ID])
		} else {
			before = read(e.OldBlob)
		}
		if readyMark(read(e.NewBlob), item.ID) && !readyMark(before, item.ID) {
			out = append(out, item.ID)
		}
	}
	return out, true
}

// readyMark says whether doc is ready by its kind's mark: design: ready for an issue, a prepared status for a raft.
func readyMark(text, id string) bool {
	doc, err := frontmatter.Parse(text)
	if text == "" || err != nil {
		return false
	}
	if strings.HasPrefix(id, "R") {
		status, _ := doc.Get("status")
		return strings.HasPrefix(status, "prepared-")
	}
	design, _ := doc.Get("design")
	return design == "ready"
}

// inBacklog says whether item lies in its kind's backlog folder: <root>/issues/<id> or <root>/rafts/<id>.
func inBacklog(item Item, roots []string) bool {
	return slices.ContainsFunc(roots, func(r string) bool {
		return item.Dir == r+"/issues/"+item.ID || item.Dir == r+"/rafts/"+item.ID
	})
}
