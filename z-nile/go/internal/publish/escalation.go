package publish

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"znile/internal/escalation"
	"znile/internal/frontmatter"
	"znile/internal/store"
)

var (
	escalationArchiveRe = regexp.MustCompile(`^escalation-\d{3}\.md$`)
	designReviewFileRe  = regexp.MustCompile(`^design-review-\d{3}\.md$`)

	escalationItemFrontKeys = map[string]bool{
		"status":  true,
		"blocked": true,
		"design":  true,
		"issues":  true,
		"grouped": true,
		"retired": true,
		"layers":  true,
	}
	escalationMemberFrontKeys = map[string]bool{
		"status":  true,
		"blocked": true,
		"design":  true,
		"raft":    true,
		"layers":  true,
	}
)

func isEscalationArchive(rel string) bool { return escalationArchiveRe.MatchString(rel) }
func isDesignReviewFile(rel string) bool  { return designReviewFileRe.MatchString(rel) }

type escalationContext struct {
	itemID        string
	members       map[string]bool
	archivedByID  map[string]bool
	raftNoteText  string
	hasEscalation bool
	isResolve     bool
}

func buildEscalationContext(
	changes []Change,
	onOrigin map[string]string,
	read func(string) (string, bool, error),
) escalationContext {
	ctx := escalationContext{
		members:      make(map[string]bool),
		archivedByID: make(map[string]bool),
	}
	var firstID, raftID string
	for _, c := range changes {
		id, rel, _, ok := ItemPath(c.Path)
		if !ok {
			continue
		}
		if rel == escalation.FileName || isEscalationArchive(rel) {
			ctx.hasEscalation = true
			if firstID == "" {
				firstID = id
			}
			if store.IsRaftID(id) && raftID == "" {
				raftID = id
			}
			if isEscalationArchive(rel) {
				ctx.archivedByID[id] = true
			}
			if store.IsRaftID(id) && rel == escalation.FileName {
				ctx.raftNoteText = c.Content
			}
		}
	}
	if raftID != "" {
		ctx.itemID = raftID
	} else {
		ctx.itemID = firstID
	}
	for _, c := range changes {
		id, rel, _, ok := ItemPath(c.Path)
		if ok && id == ctx.itemID && rel == escalation.FileName {
			if parsed, perr := escalation.Parse(c.Content); perr == nil && parsed.Resolution != nil {
				ctx.isResolve = true
			}
		}
	}
	if store.IsRaftID(ctx.itemID) {
		want := "/" + ctx.itemID + "/" + ctx.itemID + ".md"
		for p := range onOrigin {
			if strings.HasSuffix(p, want) {
				if text, ok, err := read(p); err == nil && ok {
					if fm, ferr := frontmatter.Parse(text); ferr == nil {
						if listVal, has := fm.Get("issues"); has {
							for _, mid := range frontmatter.IDList(listVal) {
								ctx.members[mid] = true
							}
						}
					}
				}
				break
			}
		}
	}
	return ctx
}

func allowedForPublish(p string, roots []string, counter string, opts GuardOptions) bool {
	if Allowed(p, roots, counter) {
		return true
	}
	if !opts.Escalation {
		return false
	}
	_, rel, root, ok := ItemPath(p)
	if !ok || !containsStr(roots, root) || strings.Contains(rel, "/") {
		return false
	}
	return rel == escalation.FileName || isEscalationArchive(rel) || isDesignReviewFile(rel)
}

func splitDocFrontAndBody(text string) (*frontmatter.Document, string, error) {
	if !strings.HasPrefix(text, "---\n") {
		return nil, "", errors.New("document has no frontmatter")
	}
	rest := text[len("---\n"):]
	idx := strings.Index(rest, "\n---")
	if idx < 0 {
		return nil, "", errors.New("document has no closing frontmatter delimiter")
	}
	after := idx + len("\n---")
	body := rest[after:]
	if strings.HasPrefix(body, "\n") {
		body = body[1:]
	}
	fm, err := frontmatter.Parse(text)
	if err != nil {
		return nil, "", err
	}
	return fm, body, nil
}

func problemLineRange(lines []string) (start, end int) {
	start = -1
	end = len(lines)
	fenced := false
	for i, l := range lines {
		if strings.HasPrefix(l, "```") {
			fenced = !fenced
		}
		if fenced {
			continue
		}
		if start < 0 {
			if strings.TrimSpace(l) == "## Problem" {
				start = i
			}
			continue
		}
		if strings.HasPrefix(l, "## ") {
			end = i
			break
		}
	}
	return start, end
}

func validateEscalationDocEdit(id, existing, content string, ctx escalationContext) error {
	if isClosedDoc(existing) || isClosedDoc(content) {
		return fmt.Errorf("%s: escalation publish never edits or closes a closed document", id)
	}
	isItem := id == ctx.itemID
	isMember := ctx.members[id]
	if !isItem && !isMember {
		return fmt.Errorf("%s is neither the escalation item (%s) nor one of its members on origin/main", id, ctx.itemID)
	}
	allowedKeys := escalationItemFrontKeys
	if !isItem {
		allowedKeys = escalationMemberFrontKeys
	}

	bf, oldBody, err := splitDocFrontAndBody(existing)
	if err != nil {
		return fmt.Errorf("%s: %w", id, err)
	}
	af, newBody, err := splitDocFrontAndBody(content)
	if err != nil {
		return fmt.Errorf("%s: %w", id, err)
	}

	allKeys := make(map[string]bool)
	for k := range bf.Fields {
		allKeys[k] = true
	}
	for k := range af.Fields {
		allKeys[k] = true
	}
	for k := range allKeys {
		bv, bok := bf.Get(k)
		av, aok := af.Get(k)
		if bok != aok || bv != av {
			if !allowedKeys[k] {
				return fmt.Errorf("%s: escalation publish may not change frontmatter key %q", id, k)
			}
		}
	}

	if oldBody == newBody {
		return nil
	}
	oldLines := strings.Split(strings.TrimSuffix(oldBody, "\n"), "\n")
	newLines := strings.Split(strings.TrimSuffix(newBody, "\n"), "\n")
	probStart, probEnd := problemLineRange(newLines)

	i, j := 0, 0
	for j < len(newLines) {
		if i < len(oldLines) && oldLines[i] == newLines[j] {
			i++
			j++
			continue
		}
		line := newLines[j]
		inProb := probStart >= 0 && j > probStart && j < probEnd
		isAllowedAddition := strings.HasPrefix(line, "Decided with the user ") || strings.HasPrefix(line, "Scope decision ")
		if !inProb || !isAllowedAddition {
			return fmt.Errorf("%s: escalation publish may only add Decided/Scope decision lines inside ## Problem without altering or removing existing lines", id)
		}
		j++
	}
	if i != len(oldLines) {
		return fmt.Errorf("%s: escalation publish may not remove or alter existing body lines", id)
	}
	return nil
}

func validateEscalationNote(
	c Change,
	id, rel, existing string,
	hasExisting bool,
	ctx escalationContext,
	read func(string) (string, bool, error),
) error {
	if isEscalationArchive(rel) {
		if hasExisting {
			return fmt.Errorf("%s: existing archive %s is never rewritten", c.Path, rel)
		}
		notePath := itemDir(c.Path, rel) + "/" + escalation.FileName
		origNote, ok, err := read(notePath)
		if err != nil {
			return fmt.Errorf("%s: read %s: %w", c.Path, notePath, err)
		}
		if !ok {
			return fmt.Errorf("%s: no %s on origin/main to archive", c.Path, escalation.FileName)
		}
		if origNote != c.Content {
			return fmt.Errorf("%s: archive must equal %s on origin/main", c.Path, escalation.FileName)
		}
		if parsed, perr := escalation.Parse(origNote); perr == nil && parsed.Resolution == nil {
			return fmt.Errorf("%s: cannot archive an unresolved %s", c.Path, escalation.FileName)
		}
		return nil
	}

	// rel == escalation.FileName
	if hasExisting && !ctx.archivedByID[id] {
		origParsed, origErr := escalation.Parse(existing)
		if origErr != nil {
			// Re-filing an unreadable note on an already-blocked item.
			nextParsed, err := escalation.Parse(c.Content)
			if err != nil {
				return fmt.Errorf("%s: %w", c.Path, err)
			}
			if err := escalation.Check(nextParsed, store.IsRaftID(id)); err != nil {
				return fmt.Errorf("%s: %w", c.Path, err)
			}
			return nil
		}
		if origParsed.Resolution != nil {
			return fmt.Errorf("%s: already resolved; archive it before writing a new note", c.Path)
		}
		nextParsed, err := escalation.Parse(c.Content)
		if err != nil {
			return fmt.Errorf("%s: %w", c.Path, err)
		}
		if nextParsed.Resolution == nil {
			return fmt.Errorf("%s: edit to existing unresolved note must append ## Resolution", c.Path)
		}
		idx := strings.Index(c.Content, "\n## Resolution\n")
		if idx < 0 {
			return fmt.Errorf("%s: missing ## Resolution section boundary", c.Path)
		}
		prefix := strings.TrimRight(c.Content[:idx], "\n")
		if prefix != strings.TrimRight(existing, "\n") {
			return fmt.Errorf("%s: existing note body may not be edited when appending ## Resolution", c.Path)
		}
		return nil
	}

	// New note (or replacing an archived note).
	nextParsed, err := escalation.Parse(c.Content)
	if err != nil {
		return fmt.Errorf("%s: %w", c.Path, err)
	}
	if ctx.members[id] && id != ctx.itemID {
		// Copy of raft's resolved note placed in unfolded member's folder.
		if ctx.raftNoteText == "" || c.Content != ctx.raftNoteText {
			return fmt.Errorf("%s: member escalation note must match raft's resolved note", c.Path)
		}
		return nil
	}
	if err := escalation.Check(nextParsed, store.IsRaftID(id)); err != nil {
		return fmt.Errorf("%s: %w", c.Path, err)
	}
	return nil
}

func validateEscalationRaftMove(fid, dst string, changes []Change, onOrigin map[string]string, ctx escalationContext) error {
	if !store.IsRaftID(fid) || fid != ctx.itemID || !ctx.isResolve {
		return fmt.Errorf("%s: only the resolved escalation raft may move to done/ or retired/", fid)
	}
	doneMembers := make(map[string]bool)
	for p := range onOrigin {
		id, rel, _, ok := ItemPath(p)
		if ok && rel == id+".md" && ctx.members[id] && strings.Contains(p, "/done/") {
			doneMembers[id] = true
		}
	}
	var updatedDoc string
	want := "/" + fid + "/" + fid + ".md"
	for _, c := range changes {
		if strings.HasSuffix(c.Path, want) {
			updatedDoc = c.Content
			break
		}
	}
	if updatedDoc == "" {
		return fmt.Errorf("%s: emptied raft move must include updated raft document", fid)
	}
	fm, err := frontmatter.Parse(updatedDoc)
	if err != nil {
		return fmt.Errorf("%s: %w", fid, err)
	}
	if issuesVal, ok := fm.Get("issues"); ok {
		for _, mid := range frontmatter.IDList(issuesVal) {
			if !doneMembers[mid] {
				return fmt.Errorf("%s: cannot empty raft while non-done member %s remains in issues:", fid, mid)
			}
		}
	}
	if strings.Contains(dst+"/", "/done/") {
		if len(doneMembers) == 0 {
			return fmt.Errorf("%s: cannot move emptied raft to done/ with no done members", fid)
		}
		return nil
	}
	if strings.Contains(dst+"/", "/retired/") {
		if len(doneMembers) > 0 {
			return fmt.Errorf("%s: raft with done members must move to done/, not retired/", fid)
		}
		if retired, _ := fm.Get("retired"); strings.TrimSpace(retired) != "emptied" {
			return fmt.Errorf("%s: emptied raft moving to retired/ must set retired: emptied", fid)
		}
		return nil
	}
	return nil
}

func validateEscalationReview(c Change, id, existing string, hasExisting bool, ctx escalationContext) error {
	if id != ctx.itemID || !hasExisting {
		return fmt.Errorf("%s: coherence review may only be updated in place on the escalation item", c.Path)
	}
	oldLines := strings.Split(existing, "\n")
	newLines := strings.Split(c.Content, "\n")
	if len(oldLines) != len(newLines) {
		return fmt.Errorf("%s: coherence review may only update Grouped: lines", c.Path)
	}
	for i := range oldLines {
		if oldLines[i] == newLines[i] {
			continue
		}
		if !strings.HasPrefix(oldLines[i], "Grouped:") || !strings.HasPrefix(newLines[i], "Grouped:") {
			return fmt.Errorf("%s: coherence review changed outside Grouped: lines", c.Path)
		}
	}
	return nil
}
