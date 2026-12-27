package trackerstate

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"znile/internal/frontmatter"
	"znile/internal/outcomes"
	"znile/internal/projects"
	"znile/internal/publish"
	"znile/internal/trackerfmt"
	"znile/internal/watchmap"
)

const (
	watchNetSubjPass     = "watch-net: the suite passed"
	watchNetSubjExtend   = "watch-net: extend the map for a missed failure"
	watchNetSubjSuiteRed = "watch-net: the suite failed"
	watchNetSubjSlowRed  = "watch-net: the slow tier failed"

	watchNetStubMiss    = "#!/usr/bin/env bash\nHERE=\"$(cd \"$(dirname \"${BASH_SOURCE[0]}\")\" && pwd -P)\"\nsource \"$(git -C \"$HERE\" rev-parse --show-toplevel)/z-nile/lib/ac.sh\"\ncheck \"AC1: the watch file names the missed source files\" true\nfinish"
	watchNetStubMapMiss = "#!/usr/bin/env bash\nHERE=\"$(cd \"$(dirname \"${BASH_SOURCE[0]}\")\" && pwd -P)\"\nsource \"$(git -C \"$HERE\" rev-parse --show-toplevel)/z-nile/lib/ac.sh\"\ncheck \"AC1: every watch file is sound\" \"$ZN_ROOT/zn\" watch-check\nfinish"
	watchNetStubFull    = "#!/usr/bin/env bash\nHERE=\"$(cd \"$(dirname \"${BASH_SOURCE[0]}\")\" && pwd -P)\"\nsource \"$(git -C \"$HERE\" rev-parse --show-toplevel)/z-nile/lib/ac.sh\"\ncheck \"AC1: ZN_LUAU_SPECS=run z-nile/check.sh --full passes\" true\nfinish"
	watchNetStubSlow    = "#!/usr/bin/env bash\nHERE=\"$(cd \"$(dirname \"${BASH_SOURCE[0]}\")\" && pwd -P)\"\nsource \"$(git -C \"$HERE\" rev-parse --show-toplevel)/z-nile/lib/ac.sh\"\ncheck \"AC1: ZN_LUAU_SPECS=run z-nile/check.sh --slow passes\" true\nfinish"
)

var (
	watchNetTrailerRe  = regexp.MustCompile(`^Co-authored-by: .+$`)
	watchNetSHARe      = regexp.MustCompile(`^[0-9a-fA-F]{7,64}$`)
	watchNetDefectIDRe = regexp.MustCompile(`^d\d{4}$`)
	watchNetChoreIDRe  = regexp.MustCompile(`^c\d{4}$`)
	watchNetAccRe      = regexp.MustCompile(`^acceptance/[^/]+/watch\.txt$`)
	watchNetFileRe     = regexp.MustCompile(`^(?:.+/)?([^/]+\.watch\.txt)$`)
)

func trimOneNL(s string) string {
	return strings.TrimSuffix(s, "\n")
}

// isWatchNetFilePath reports whether path lies under a registered project home's tests/ tree and matches watchmap.FileFor shape.
func isWatchNetFilePath(path string, reg projects.Registry) bool {
	for _, proj := range reg.Projects {
		prefix := "tests/"
		if proj.Home != "" && proj.Home != "." {
			prefix = proj.Home + "/tests/"
		}
		rel, ok := strings.CutPrefix(path, prefix)
		if !ok {
			continue
		}
		if watchNetAccRe.MatchString(rel) {
			return true
		}
		if m := watchNetFileRe.FindStringSubmatch(rel); m != nil {
			if m[1] == ".watch.txt" {
				return false
			}
			if strings.HasPrefix(rel, "acceptance/") || strings.Contains(rel, "/acceptance/") {
				return false
			}
			return true
		}
		return false
	}
	return false
}

// vetWatchNetCounters verifies counter edits against the number of newly added defects, including legacy migration.
func vetWatchNetCounters(entries []Entry, baseTree Tree, readBlob func(string) (string, bool), addedCount int) string {
	legacySet := map[string]bool{}
	for _, p := range LegacyCounters() {
		legacySet[p] = true
	}
	var newEntry *Entry
	var legacyEntries []Entry
	for i := range entries {
		e := entries[i]
		if e.Path == Counter {
			cp := e
			newEntry = &cp
		} else if legacySet[e.Path] {
			legacyEntries = append(legacyEntries, e)
		}
	}
	if addedCount == 0 {
		if newEntry != nil {
			return fmt.Sprintf("%s may not change when no defect is added", Counter)
		}
		if len(legacyEntries) > 0 {
			return fmt.Sprintf("legacy counter %s may not change when no defect is added", legacyEntries[0].Path)
		}
		return ""
	}
	_, hasNewCounter := baseTree[Counter]
	if hasNewCounter {
		if len(legacyEntries) > 0 {
			return fmt.Sprintf("legacy counter %s may not be edited when %s already exists", legacyEntries[0].Path, Counter)
		}
		if newEntry == nil {
			return fmt.Sprintf("%s must be updated when %d item(s) are added", Counter, addedCount)
		}
		if newEntry.Status != "M" || newEntry.NewMode != "100644" {
			return fmt.Sprintf("%s must be modified with mode 100644 (got status %s mode %s->%s)", Counter, newEntry.Status, newEntry.OldMode, newEntry.NewMode)
		}
		oldText, okO := readBlob(newEntry.OldBlob)
		newText, okN := readBlob(newEntry.NewBlob)
		if !okO || !okN {
			return fmt.Sprintf("could not read %s blobs", Counter)
		}
		prev, okP := publish.ParseCounters(oldText)
		next, okX := publish.ParseCounters(newText)
		if !okP || !okX {
			return fmt.Sprintf("%s does not parse as two counter lines", Counter)
		}
		if next.Issue < prev.Issue+addedCount || next.Raft != prev.Raft {
			return fmt.Sprintf("%s counter change invalid: issue %d->%d (need +%d), raft %d->%d (must stay equal)", Counter, prev.Issue, next.Issue, addedCount, prev.Raft, next.Raft)
		}
		return ""
	}
	// Legacy counter migration (no .trackers/next in parent tree).
	if newEntry == nil || newEntry.Status != "A" || newEntry.NewMode != "100644" {
		return fmt.Sprintf("legacy counter migration must add %s with mode 100644", Counter)
	}
	if len(legacyEntries) != 1 {
		return fmt.Sprintf("legacy counter migration must rewrite exactly one legacy counter to tombstone (got %d)", len(legacyEntries))
	}
	leg := legacyEntries[0]
	if _, exists := baseTree[leg.Path]; !exists {
		return fmt.Sprintf("legacy counter %s does not exist in parent tree", leg.Path)
	}
	if leg.Status != "M" || leg.NewMode != "100644" {
		return fmt.Sprintf("legacy counter %s must be modified with mode 100644 (got status %s mode %s->%s)", leg.Path, leg.Status, leg.OldMode, leg.NewMode)
	}
	oldText, okO := readBlob(leg.OldBlob)
	tombText, okT := readBlob(leg.NewBlob)
	newText, okN := readBlob(newEntry.NewBlob)
	if !okO || !okT || !okN {
		return fmt.Sprintf("could not read legacy migration counter blobs for %s", leg.Path)
	}
	if trimOneNL(tombText) != trimOneNL(Tombstone) {
		return fmt.Sprintf("legacy counter %s was not rewritten to the migration tombstone", leg.Path)
	}
	prev, okP := publish.ParseCounters(oldText)
	next, okX := publish.ParseCounters(newText)
	if !okP || !okX {
		return "legacy migration counter does not parse as two counter lines"
	}
	if next.Issue < prev.Issue+addedCount || next.Raft != prev.Raft {
		return fmt.Sprintf("legacy migration counter change invalid: issue %d->%d (need +%d), raft %d->%d (must stay equal)", prev.Issue, next.Issue, addedCount, prev.Raft, next.Raft)
	}
	return ""
}

type parsedItem struct {
	id   string
	typ  string
	slug string
}

// vetWatchNetItems validates every newly added defect (dNNNN) or watch-map-miss chore (cNNNN) folder under zRoot/issues/.
func vetWatchNetItems(zRoot string, itemEntries map[string][]Entry, baseTree, resultTree Tree, readBlob func(string) (string, bool)) ([]parsedItem, string) {
	ids := make([]string, 0, len(itemEntries))
	for id := range itemEntries {
		ids = append(ids, id)
	}
	slices.Sort(ids)

	out := make([]parsedItem, 0, len(ids))
	for _, id := range ids {
		isDefect := watchNetDefectIDRe.MatchString(id)
		isChore := watchNetChoreIDRe.MatchString(id)
		if !isDefect && !isChore {
			return nil, fmt.Sprintf("unexpected issue folder %s under %s/issues/", id, zRoot)
		}
		prefix := zRoot + "/issues/" + id + "/"
		for p := range baseTree {
			if strings.HasPrefix(p, prefix) {
				return nil, fmt.Sprintf("item folder %s already exists in parent tree", prefix)
			}
		}
		ents := itemEntries[id]
		var docEntry, checkEntry *Entry
		for i := range ents {
			e := ents[i]
			if e.Status != "A" {
				return nil, fmt.Sprintf("%s must be newly added (got status %s)", e.Path, e.Status)
			}
			rel := strings.TrimPrefix(e.Path, prefix)
			switch rel {
			case id + ".md":
				cp := e
				docEntry = &cp
			case "check.sh":
				cp := e
				checkEntry = &cp
			default:
				return nil, fmt.Sprintf("unexpected file %s in new item folder %s", e.Path, id)
			}
		}
		if docEntry == nil || checkEntry == nil {
			return nil, fmt.Sprintf("new item %s must add both %s.md and check.sh", id, id)
		}
		if docEntry.NewMode != "100644" {
			return nil, fmt.Sprintf("%s must have mode 100644 (got %s)", docEntry.Path, docEntry.NewMode)
		}
		if checkEntry.NewMode != "100755" {
			return nil, fmt.Sprintf("%s must have mode 100755 (got %s)", checkEntry.Path, checkEntry.NewMode)
		}
		for p := range resultTree {
			if strings.HasPrefix(p, prefix) && p != docEntry.Path && p != checkEntry.Path {
				return nil, fmt.Sprintf("unexpected file %s in item folder %s", p, id)
			}
		}
		docText, okD := readBlob(docEntry.NewBlob)
		checkText, okC := readBlob(checkEntry.NewBlob)
		if !okD || !okC {
			return nil, fmt.Sprintf("could not read blobs for new item %s", id)
		}
		fm, err := frontmatter.Parse(docText)
		if err != nil {
			return nil, fmt.Sprintf("%s frontmatter does not parse: %v", docEntry.Path, err)
		}
		if got, _ := fm.Get("id"); got != id {
			return nil, fmt.Sprintf("%s id is %q, want %q", docEntry.Path, got, id)
		}
		if got, _ := fm.Get("raft"); got != "" {
			return nil, fmt.Sprintf("%s raft is %q, want empty", docEntry.Path, got)
		}
		if got, _ := fm.Get("design"); got != "draft" {
			return nil, fmt.Sprintf("%s design is %q, want draft", docEntry.Path, got)
		}
		if got, _ := fm.Get("status"); got != "backlog" {
			return nil, fmt.Sprintf("%s status is %q, want backlog", docEntry.Path, got)
		}
		typ, _ := fm.Get("type")
		slug, _ := fm.Get("slug")
		normCheck := trimOneNL(checkText)
		if isChore {
			if typ != "chore" {
				return nil, fmt.Sprintf("%s type is %q, want chore", docEntry.Path, typ)
			}
			if !trackerfmt.MatchesSuffixedSlug(slug, "watch-map-miss") {
				return nil, fmt.Sprintf("%s has unsupported watch-net chore slug %q", docEntry.Path, slug)
			}
			if normCheck != watchNetStubMapMiss {
				return nil, fmt.Sprintf("%s check.sh does not match watch-map-miss stub", checkEntry.Path)
			}
		} else {
			if typ != "defect" {
				return nil, fmt.Sprintf("%s type is %q, want defect", docEntry.Path, typ)
			}
			switch {
			case strings.HasPrefix(slug, "watch-miss-") && len(slug) > len("watch-miss-"):
				if normCheck != watchNetStubMiss {
					return nil, fmt.Sprintf("%s check.sh does not match watch-miss stub", checkEntry.Path)
				}
			case trackerfmt.MatchesSuffixedSlug(slug, "suite-red"):
				if normCheck != watchNetStubFull {
					return nil, fmt.Sprintf("%s check.sh does not match suite-red stub", checkEntry.Path)
				}
			case trackerfmt.MatchesSuffixedSlug(slug, "slow-tier-red"):
				if normCheck != watchNetStubSlow {
					return nil, fmt.Sprintf("%s check.sh does not match slow-tier-red stub", checkEntry.Path)
				}
			default:
				return nil, fmt.Sprintf("%s has unsupported watch-net defect slug %q", docEntry.Path, slug)
			}
		}
		out = append(out, parsedItem{id: id, typ: typ, slug: slug})
	}
	return out, ""
}

func isOutcomesFilePath(path string, reg projects.Registry) bool {
	for _, r := range reg.Roots() {
		if path == r+"/"+outcomes.FileName {
			return true
		}
	}
	return false
}

func vetWatchNetOutcomes(outcomeEntries []Entry, readBlob func(string) (string, bool), defectID string) string {
	if len(outcomeEntries) == 0 {
		return ""
	}
	if defectID == "" {
		return fmt.Sprintf("%s may only be written alongside a newly added suite-red or slow-tier-red defect", outcomes.FileName)
	}
	for _, e := range outcomeEntries {
		if e.Status != "A" && e.Status != "M" {
			return fmt.Sprintf("%s must be added or modified (got status %s)", e.Path, e.Status)
		}
		if e.NewMode != "100644" {
			return fmt.Sprintf("%s must have mode 100644 (got %s->%s)", e.Path, e.OldMode, e.NewMode)
		}
		var oldRecs []outcomes.Record
		if e.Status == "M" {
			oldText, ok := readBlob(e.OldBlob)
			if !ok {
				return fmt.Sprintf("could not read previous blob for %s", e.Path)
			}
			// Git helpers commonly trim trailing newlines, which strips the final newline off a header-only ledger.
			if oldText == strings.TrimSuffix(outcomes.Header, "\n") {
				oldText = outcomes.Header
			}
			var err error
			oldRecs, err = outcomes.Parse(oldText)
			if err != nil {
				return fmt.Sprintf("previous %s does not parse: %v", e.Path, err)
			}
		}
		newText, ok := readBlob(e.NewBlob)
		if !ok {
			return fmt.Sprintf("could not read new blob for %s", e.Path)
		}
		if newText == strings.TrimSuffix(outcomes.Header, "\n") {
			newText = outcomes.Header
		}
		newRecs, err := outcomes.Parse(newText)
		if err != nil {
			return fmt.Sprintf("new %s does not parse: %v", e.Path, err)
		}
		if len(newRecs) <= len(oldRecs) {
			return fmt.Sprintf("%s must append at least one outcome row (was %d, now %d)", e.Path, len(oldRecs), len(newRecs))
		}
		for i, prev := range oldRecs {
			got := newRecs[i]
			if got.Merged != prev.Merged || got.MergedAt != prev.MergedAt || got.FiledAt != prev.FiledAt ||
				got.Kind != prev.Kind || got.Ref != prev.Ref || got.Risk != prev.Risk ||
				got.Approval != prev.Approval || got.Flagged != prev.Flagged || got.Summary != prev.Summary ||
				!slices.Equal(got.Findings, prev.Findings) {
				return fmt.Sprintf("%s must be strictly append-only (row %d changed)", e.Path, i+1)
			}
		}
		for _, added := range newRecs[len(oldRecs):] {
			if added.Kind != "post-merge-check" {
				return fmt.Sprintf("%s appended row has kind %q, want post-merge-check", e.Path, added.Kind)
			}
			if added.Ref != defectID {
				return fmt.Sprintf("%s appended row has ref %q, want defect %q", e.Path, added.Ref, defectID)
			}
		}
	}
	return ""
}

// VetWatchNetCommit verifies whether sha is one of the 4 valid watchcmd/net.go commits against its single parent, failing closed on any error.
func VetWatchNetCommit(git Git, sha string, regAtParent func(ref string) (projects.Registry, bool)) (bool, string) {
	parOut, ok := git("rev-list", "--parents", "-n", "1", sha)
	if !ok {
		return false, "could not read parents"
	}
	parts := hexTokenRe.FindAllString(parOut, -1)
	if len(parts) != 2 {
		return false, "not a single-parent commit"
	}
	parent := parts[1]

	rawMsg, ok := git("log", "-1", "--format=%B", sha)
	if !ok {
		return false, "could not read commit message"
	}
	normMsg := strings.ReplaceAll(rawMsg, "\r\n", "\n")
	if strings.Contains(normMsg, "\r") {
		return false, "commit message contains bare carriage return"
	}
	lines := strings.Split(normMsg, "\n")
	subject := lines[0]
	switch subject {
	case watchNetSubjPass, watchNetSubjExtend, watchNetSubjSuiteRed, watchNetSubjSlowRed:
	default:
		return false, fmt.Sprintf("unsupported watch-net commit subject %q", subject)
	}
	for _, line := range lines[1:] {
		if line == "" {
			continue
		}
		if !watchNetTrailerRe.MatchString(line) {
			return false, fmt.Sprintf("disallowed commit message trailer or body line %q", line)
		}
	}

	reg, ok := regAtParent(parent)
	if !ok {
		return false, "registry at parent could not be read"
	}
	zProj, ok := reg.Named("z-nile")
	if !ok {
		return false, "z-nile project is missing from parent registry"
	}

	rawDiff, ok := git("diff-tree", "-r", "--raw", "--no-renames", "--no-abbrev", parent, sha)
	if !ok {
		return false, "could not read commit diff"
	}
	entries, err := ParseRaw(rawDiff)
	if err != nil {
		return false, err.Error()
	}
	if len(entries) == 0 {
		return false, "empty watch-net commit"
	}
	baseOut, okB := git("ls-tree", "-r", "--full-tree", parent)
	resOut, okR := git("ls-tree", "-r", "--full-tree", sha)
	if !okB || !okR {
		return false, "could not list parent or commit trees"
	}
	baseTree := ParseTree(baseOut)
	resultTree := ParseTree(resOut)
	folded := make(map[string]int, len(resultTree))
	for p := range resultTree {
		folded[strings.ToLower(p)]++
	}
	for _, e := range entries {
		if bad := bindPlainPath(e.Path); bad != "" {
			return false, fmt.Sprintf("%s is invalid (%s)", e.Path, bad)
		}
		for _, mode := range []string{e.OldMode, e.NewMode} {
			if mode != noMode && !regular[mode] {
				return false, fmt.Sprintf("%s has non-regular mode %s", e.Path, mode)
			}
		}
		if e.NewMode != noMode && folded[strings.ToLower(e.Path)] > 1 {
			return false, fmt.Sprintf("%s collides in case with another path", e.Path)
		}
	}

	readBlob := func(blob string) (string, bool) {
		return git("cat-file", "blob", blob)
	}

	if subject == watchNetSubjPass {
		hasPass := false
		for _, e := range entries {
			switch e.Path {
			case watchPassed:
				if e.Status != "A" && e.Status != "M" {
					return false, fmt.Sprintf("%s must be added or modified (got status %s)", e.Path, e.Status)
				}
				if e.NewMode != "100644" {
					return false, fmt.Sprintf("%s must have mode 100644 (got %s)", e.Path, e.NewMode)
				}
				text, ok := readBlob(e.NewBlob)
				if !ok || !watchNetSHARe.MatchString(trimOneNL(text)) {
					return false, fmt.Sprintf("%s does not contain a valid commit SHA", e.Path)
				}
				hasPass = true
			case oldWatchPassed:
				if e.Status != "D" {
					return false, fmt.Sprintf("legacy %s may only be deleted (got status %s)", e.Path, e.Status)
				}
			default:
				return false, fmt.Sprintf("disallowed path %s in recordPass commit", e.Path)
			}
		}
		if !hasPass {
			return false, fmt.Sprintf("recordPass commit does not update %s", watchPassed)
		}
		return true, ""
	}

	legacySet := map[string]bool{}
	for _, p := range LegacyCounters() {
		legacySet[p] = true
	}
	issuesPrefix := zProj.Root + "/issues/"
	watchCount := 0
	defectEntries := map[string][]Entry{}
	var outcomeEntries []Entry
	for _, e := range entries {
		if e.Path == Counter || legacySet[e.Path] {
			continue
		}
		if (subject == watchNetSubjExtend || subject == watchNetSubjSuiteRed || subject == watchNetSubjSlowRed) && isOutcomesFilePath(e.Path, reg) {
			outcomeEntries = append(outcomeEntries, e)
			continue
		}
		if rest, ok := strings.CutPrefix(e.Path, issuesPrefix); ok {
			slash := strings.IndexByte(rest, '/')
			if slash <= 0 || slash == len(rest)-1 {
				return false, fmt.Sprintf("disallowed path %s under %s", e.Path, issuesPrefix)
			}
			id := rest[:slash]
			defectEntries[id] = append(defectEntries[id], e)
			continue
		}
		if subject == watchNetSubjExtend && isWatchNetFilePath(e.Path, reg) {
			if e.Status != "A" && e.Status != "M" {
				return false, fmt.Sprintf("watch file %s must be added or modified (got status %s)", e.Path, e.Status)
			}
			if e.NewMode != "100644" {
				return false, fmt.Sprintf("watch file %s must have mode 100644 (got %s->%s)", e.Path, e.OldMode, e.NewMode)
			}
			text, ok := readBlob(e.NewBlob)
			if !ok {
				return false, fmt.Sprintf("could not read watch file %s", e.Path)
			}
			paths, why := watchmap.Parse(text)
			if why != "" || len(paths) == 0 {
				if why == "" {
					why = "watch file is empty"
				}
				return false, fmt.Sprintf("invalid watch file %s: %s", e.Path, why)
			}
			watchCount++
			continue
		}
		return false, fmt.Sprintf("disallowed path %s in %q commit", e.Path, subject)
	}

	items, why := vetWatchNetItems(zProj.Root, defectEntries, baseTree, resultTree, readBlob)
	if why != "" {
		return false, why
	}

	outcomeDefectID := ""
	switch subject {
	case watchNetSubjExtend:
		if watchCount == 0 {
			return false, "watch-net extend commit touches no watch file"
		}
		suiteRedCount := 0
		mapMissCount := 0
		for _, it := range items {
			switch {
			case it.typ == "chore" && trackerfmt.MatchesSuffixedSlug(it.slug, "watch-map-miss"):
				mapMissCount++
			case it.typ == "defect" && trackerfmt.MatchesSuffixedSlug(it.slug, "suite-red"):
				suiteRedCount++
				outcomeDefectID = it.id
			case it.typ == "defect" && strings.HasPrefix(it.slug, "watch-miss-"):
			default:
				return false, fmt.Sprintf("item %s (%s/%s) is not allowed in extend commit", it.id, it.typ, it.slug)
			}
		}
		if mapMissCount > 1 {
			return false, fmt.Sprintf("extend commit may add at most 1 watch-map-miss chore (got %d)", mapMissCount)
		}
		if suiteRedCount > 1 {
			return false, fmt.Sprintf("extend commit may add at most 1 suite-red defect (got %d)", suiteRedCount)
		}
	case watchNetSubjSuiteRed:
		if len(items) != 1 || items[0].typ != "defect" || !trackerfmt.MatchesSuffixedSlug(items[0].slug, "suite-red") {
			return false, fmt.Sprintf("suite-red commit must add exactly 1 suite-red defect (got %d)", len(items))
		}
		outcomeDefectID = items[0].id
	case watchNetSubjSlowRed:
		if len(items) != 1 || items[0].typ != "defect" || !trackerfmt.MatchesSuffixedSlug(items[0].slug, "slow-tier-red") {
			return false, fmt.Sprintf("slow-tier-red commit must add exactly 1 slow-tier-red defect (got %d)", len(items))
		}
		outcomeDefectID = items[0].id
	}

	if why := vetWatchNetOutcomes(outcomeEntries, readBlob, outcomeDefectID); why != "" {
		return false, why
	}

	if why := vetWatchNetCounters(entries, baseTree, readBlob, len(items)); why != "" {
		return false, why
	}
	return true, ""
}
