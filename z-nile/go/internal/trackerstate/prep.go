package trackerstate

import (
	"slices"
	"strings"

	"znile/internal/dispatch"
	"znile/internal/frontmatter"
)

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
