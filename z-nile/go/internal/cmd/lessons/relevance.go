package lessons

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"znile/internal/cmd/query"
	"znile/internal/cmd/skills"
	"znile/internal/gitx"
	"znile/internal/lessonareas"
	"znile/internal/projects"
	"znile/internal/store"
)

var (
	promptBulletRe = regexp.MustCompile(`^- (design|final) rounds reached max \((\d+)\) at (\S+): the (capture|design|ready) prompt was unclear: "[^"]+"\.$`)
	promptNoteRe   = regexp.MustCompile(`^max (design|final) rounds \((\d+)\), (capture|design|ready) prompt unclear$`)
)

// PromptNote holds a parsed max-round prompt-failure note entry from harvest.md.
type PromptNote struct {
	Kind  string
	Count int
	Step  string
	Entry Entry
}

// IsCore reports whether l carries any tag listed in areas.Core.
func IsCore(l Lesson, areas *lessonareas.Table) bool {
	if areas == nil {
		return false
	}
	for _, tg := range l.Tags {
		if slices.Contains(areas.Core, tg) {
			return true
		}
	}
	return false
}

// PathMatches reports whether l's explicit paths: or tag/skill area entries overlap any path in paths.
// When l.Paths is non-empty, tags and skillFolder are not consulted.
func PathMatches(l Lesson, paths []string, skillFolder string, areas *lessonareas.Table) bool {
	if len(paths) == 0 {
		return false
	}
	if len(l.Paths) > 0 {
		for _, lp := range l.Paths {
			for _, qp := range paths {
				if lessonareas.Overlap(qp, lp) {
					return true
				}
			}
		}
		return false
	}
	if skillFolder != "" {
		for _, qp := range paths {
			if lessonareas.Overlap(qp, skillFolder) {
				return true
			}
		}
	}
	if areas == nil {
		return false
	}
	for _, tg := range l.Tags {
		for _, entry := range areas.Areas[tg] {
			switch entry {
			case "@skill":
				if skillFolder != "" {
					for _, qp := range paths {
						if lessonareas.Overlap(qp, skillFolder) {
							return true
						}
					}
				}
			case "@item":
				for _, qp := range paths {
					if lessonareas.IsItemPath(qp) {
						return true
					}
				}
			default:
				for _, qp := range paths {
					if lessonareas.Overlap(qp, entry) {
						return true
					}
				}
			}
		}
	}
	return false
}

// Relevant reports whether l is core or matches paths via PathMatches.
func Relevant(l Lesson, paths []string, skillFolder string, areas *lessonareas.Table) bool {
	return IsCore(l, areas) || PathMatches(l, paths, skillFolder, areas)
}

// SelectWithAreas applies Select, and when q.Paths is non-empty keeps only core lessons,
// lessons whose skill is exercised by the mode or a query path, or lessons matching q.Paths.
func SelectWithAreas(all []Lesson, sources map[string][]string, q Query, folders map[string]string, areas *lessonareas.Table) []Lesson {
	base := Select(all, sources, q)
	if len(q.Paths) == 0 {
		return base
	}
	out := make([]Lesson, 0, len(base))
	for _, l := range base {
		if IsCore(l, areas) {
			out = append(out, l)
			continue
		}
		if slices.Contains(q.Exercised, l.Skill) {
			out = append(out, l)
			continue
		}
		if areas != nil {
			skillHit := false
			for _, p := range areas.Skills[l.Skill] {
				for _, qp := range q.Paths {
					if lessonareas.Overlap(qp, p) {
						skillHit = true
						break
					}
				}
				if skillHit {
					break
				}
			}
			if skillHit {
				out = append(out, l)
				continue
			}
		}
		if PathMatches(l, q.Paths, folders[l.Skill], areas) {
			out = append(out, l)
		}
	}
	return out
}

// LaterCount returns how many sources a lesson gained after its first source.
func LaterCount(sourceCount int) int {
	if sourceCount <= 1 {
		return 0
	}
	return sourceCount - 1
}

// Recurred reports whether a source arrived after the lesson's check line was written and is not the first source.
func Recurred(afterCheck, firstSource bool) bool {
	return afterCheck && !firstSource
}

// StaleSource reports whether a source added on the branch (not on base) is a recurrence after the check line.
func StaleSource(notOnBase, afterCheck, firstSource bool) bool {
	return notOnBase && afterCheck && !firstSource
}

// PromptFailure extracts matching bullet lines under "## Prompt failure" in doc text.
func PromptFailure(text string) []string {
	out := make([]string, 0)
	inSection := false
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "## ") {
			inSection = line == "## Prompt failure"
			continue
		}
		if inSection && promptBulletRe.MatchString(line) {
			out = append(out, line)
		}
	}
	return out
}

// PromptNoteEntries parses harvest.md text and returns every valid max-round prompt-failure note with a step group.
func PromptNoteEntries(itemID, harvestText string) []PromptNote {
	entries, _ := ParseHarvest(itemID, harvestText)
	out := make([]PromptNote, 0)
	for _, e := range entries {
		if !e.HasNote || e.Erred == "" {
			continue
		}
		m := promptNoteRe.FindStringSubmatch(e.Note)
		if m == nil {
			continue
		}
		n, err := strconv.Atoi(m[2])
		if err != nil {
			continue
		}
		out = append(out, PromptNote{
			Kind:  m[1],
			Count: n,
			Step:  m[3],
			Entry: e,
		})
	}
	return out
}

// NeedsPromptNote reports whether crossing maxRounds requires a prompt-failure bullet and grouped harvest note.
func NeedsPromptNote(kind string, before, after, maxRounds int, bullets []string, notes []PromptNote, known map[string]bool) bool {
	if maxRounds <= 0 || !(before < maxRounds && after >= maxRounds) {
		return false
	}
	for _, b := range bullets {
		m := promptBulletRe.FindStringSubmatch(b)
		if m == nil || m[1] != kind {
			continue
		}
		n, err := strconv.Atoi(m[2])
		if err != nil || n != maxRounds {
			continue
		}
		step := m[4]
		for _, pn := range notes {
			if pn.Kind != kind || pn.Count != maxRounds || pn.Step != step {
				continue
			}
			if len(pn.Entry.Lessons) == 0 {
				continue
			}
			allKnown := true
			if known != nil {
				for _, lid := range pn.Entry.Lessons {
					if !known[skills.MovedID(lid)] && !known[lid] {
						allKnown = false
						break
					}
				}
			}
			if allKnown {
				return false
			}
		}
	}
	return true
}

func isRepoRelativeTouched(p string, reg *projects.Registry, areas *lessonareas.Table) bool {
	if !lessonareas.ValidPath(p) {
		return false
	}
	top := p
	if sl := strings.IndexByte(p, '/'); sl >= 0 {
		top = p[:sl]
	}
	if reg != nil {
		for _, proj := range reg.Projects {
			if top == proj.Name {
				return true
			}
		}
	}
	switch top {
	case "AGENTS.md", "zn", "scripts", ".models.toml", "taste.md":
		return true
	}
	if areas != nil {
		for _, list := range areas.Areas {
			for _, ap := range list {
				if ap == "@skill" || ap == "@item" {
					continue
				}
				atop := ap
				if sl := strings.IndexByte(ap, '/'); sl >= 0 {
					atop = ap[:sl]
				}
				if top == atop {
					return true
				}
			}
		}
	}
	return false
}

func loadEffectiveAreas(ctx context.Context, dir string, tree Tree, stderr ioWriter) (*lessonareas.Table, bool) {
	if !tree.HasAreas || tree.Areas == nil {
		return nil, false
	}
	stdout, _, err := gitx.Run(ctx, dir, nil, "show", "origin/main:"+lessonareas.File)
	if err != nil {
		if stderr != nil {
			fmt.Fprintln(stderr, "warning: no origin table; using the working tree")
		}
		return tree.Areas, true
	}
	base := lessonareas.Parse(stdout)
	u := lessonareas.Union(&base, tree.Areas)
	return &u, true
}

type ioWriter interface {
	Write(p []byte) (int, error)
}

func resolveForTarget(dir string, id string, reg *projects.Registry, areas *lessonareas.Table, stderr ioWriter) (paths []string, project string, docs []string, ok bool) {
	tr, err := store.OpenTracker(dir)
	if err != nil {
		fmt.Fprintf(stderr, "lessons: %s\n", err.Error())
		return nil, "", nil, false
	}
	item, err := tr.Find(id)
	if err != nil {
		fmt.Fprintf(stderr, "lessons: %s\n", err.Error())
		return nil, "", nil, false
	}
	if item == nil {
		fmt.Fprintf(stderr, "lessons: no item %s\n", id)
		return nil, "", nil, false
	}
	for _, p := range tr.Registry.Projects {
		if p.Root == item.Root {
			project = p.Name
			break
		}
	}
	itemFolders := []string{item.Dir}
	if item.Kind == store.KindRaft {
		if raw, rerr := os.ReadFile(filepath.Join(dir, filepath.FromSlash(item.Doc))); rerr == nil {
			docs = append(docs, string(raw))
		}
		if members, merr := tr.Members(id); merr == nil {
			for _, m := range members {
				if raw, rerr := os.ReadFile(filepath.Join(dir, filepath.FromSlash(m.Doc))); rerr == nil {
					docs = append(docs, string(raw))
				}
				itemFolders = append(itemFolders, m.Dir)
			}
		}
	} else {
		if raw, rerr := os.ReadFile(filepath.Join(dir, filepath.FromSlash(item.Doc))); rerr == nil {
			docs = append(docs, string(raw))
		}
	}

	collected := make([]string, 0)
	for _, doc := range docs {
		for _, p := range query.TouchedModules(doc + "\n##\n") {
			if !isRepoRelativeTouched(p, reg, areas) {
				fmt.Fprintf(stderr, "warning: %s Touched path %s is not repository-relative; no path filter\n", id, p)
				return nil, project, docs, true
			}
			if !slices.Contains(collected, p) {
				collected = append(collected, p)
			}
		}
	}
	if len(collected) == 0 {
		fmt.Fprintf(stderr, "warning: %s has no Touched modules; no path filter\n", id)
		return nil, project, docs, true
	}
	for _, f := range itemFolders {
		if f != "" && !slices.Contains(collected, f) {
			collected = append(collected, f)
		}
	}
	return collected, project, docs, true
}

func checkStaleSources(ctx context.Context, dir string, tree Tree, stderr ioWriter) []string {
	if !tree.HasAreas {
		if _, _, err := gitx.Run(ctx, dir, nil, "cat-file", "-e", "origin/main:"+lessonareas.File); err == nil {
			return []string{"lessons: missing " + lessonareas.File}
		}
		return nil
	}
	// If origin remote doesn't exist, warn and skip.
	if _, _, err := gitx.Run(ctx, dir, nil, "remote", "get-url", "origin"); err != nil {
		if stderr != nil {
			fmt.Fprintln(stderr, "warning: no origin remote; skipping stale source check")
		}
		return nil
	}
	mbOut, _, err := gitx.Run(ctx, dir, nil, "merge-base", "HEAD", "origin/main")
	if err != nil || strings.TrimSpace(mbOut) == "" {
		return []string{"lessons: no merge base origin/main"}
	}
	baseSHA := strings.TrimSpace(mbOut)

	changedSet := make(map[string]bool)
	if diffOut, _, derr := gitx.Run(ctx, dir, nil, "diff", "--name-only", baseSHA, "--", "*harvest.md"); derr == nil {
		for _, line := range strings.Split(diffOut, "\n") {
			p := strings.TrimSpace(line)
			if strings.HasSuffix(p, "/harvest.md") {
				changedSet[p] = true
			}
		}
	}
	if untOut, _, uerr := gitx.Run(ctx, dir, nil, "ls-files", "--others", "--exclude-standard", "--", "*harvest.md"); uerr == nil {
		for _, line := range strings.Split(untOut, "\n") {
			p := strings.TrimSpace(line)
			if strings.HasSuffix(p, "/harvest.md") {
				changedSet[p] = true
			}
		}
	}
	if len(changedSet) == 0 {
		return nil
	}

	baseSources := make(map[string]map[string]bool)
	gainedLessons := make(map[string]bool)
	for p := range changedSet {
		itemID := filepath.Base(filepath.Dir(p))
		if !itemIDRe.MatchString(itemID) {
			continue
		}
		if rawOut, _, rerr := gitx.Run(ctx, dir, nil, "show", baseSHA+":"+p); rerr == nil {
			entries, _ := ParseHarvest(itemID, rawOut)
			for _, e := range entries {
				for _, lid := range e.Lessons {
					cid := skills.MovedID(lid)
					src := fmt.Sprintf("%s %s %s", e.Item, e.Review, e.Finding)
					if e.HasNote {
						src = fmt.Sprintf("%s note %s", e.Item, e.Note)
					}
					if baseSources[cid] == nil {
						baseSources[cid] = make(map[string]bool)
					}
					baseSources[cid][src] = true
				}
			}
		}
		if curBytes, rerr := os.ReadFile(filepath.Join(dir, filepath.FromSlash(p))); rerr == nil {
			entries, _ := ParseHarvest(itemID, string(curBytes))
			for _, e := range entries {
				for _, lid := range e.Lessons {
					cid := skills.MovedID(lid)
					src := fmt.Sprintf("%s %s %s", e.Item, e.Review, e.Finding)
					if e.HasNote {
						src = fmt.Sprintf("%s note %s", e.Item, e.Note)
					}
					if !baseSources[cid][src] {
						gainedLessons[cid] = true
					}
				}
			}
		}
	}
	if len(gainedLessons) == 0 {
		return nil
	}

	curSources := Sources(tree.Items)
	probs := make([]string, 0)
	for _, id := range guardutilSortedBool(gainedLessons) {
		rawLesson, exists := tree.Lessons[id]
		if !exists {
			continue
		}
		l, errMsg := Parse(id, rawLesson)
		if errMsg != "" {
			probs = append(probs, fmt.Sprintf("%s does not parse", id))
			continue
		}
		if l == nil {
			continue
		}
		rel := FolderOf(tree, l.Skill) + "/lessons/" + l.Slug + ".md"
		baseOut, _, rerr := gitx.Run(ctx, dir, nil, "show", baseSHA+":"+rel)
		if rerr != nil {
			continue
		}
		bl, berr := Parse(id, baseOut)
		if bl == nil || berr != "" {
			continue
		}
		firstSource := len(curSources[id]) <= 1
		afterCheck := strings.TrimSpace(l.Check) == strings.TrimSpace(bl.Check)
		if StaleSource(true, afterCheck, firstSource) {
			probs = append(probs, fmt.Sprintf("%s gained a source and its check line did not change", id))
		}
	}
	sort.Strings(probs)
	return probs
}

func guardutilSortedBool(m map[string]bool) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// RoundCheckResult summarizes one item's design and final review round counts against configured caps.
type RoundCheckResult struct {
	ID            string
	DesignCount   int
	DesignMax     int
	FinalCount    int
	FinalMax      int
	DesignMissing bool
	FinalMissing  bool
	BulletSummary string
}

// HasRoundReviews reports whether item holds any design-review-NNN or final-review-NNN file.
func HasRoundReviews(item Item) bool {
	for stem := range item.Reviews {
		if stemDesignRe.MatchString(stem) || stemFinalRe.MatchString(stem) {
			return true
		}
	}
	return false
}

// CheckRoundsItem evaluates design-review-NNN.md and final-review-NNN.md counts for item using preloaded state.
func CheckRoundsItem(dir string, tr *store.Tracker, limits query.RoundLimits, item Item, hasAreas bool, known map[string]bool) (RoundCheckResult, error) {
	designCount, finalCount := 0, 0
	for stem := range item.Reviews {
		if stemDesignRe.MatchString(stem) {
			designCount++
		} else if stemFinalRe.MatchString(stem) {
			finalCount++
		}
	}
	if designCount == 0 && finalCount == 0 {
		return RoundCheckResult{ID: item.ID}, nil
	}
	stItem, err := tr.Find(item.ID)
	if err != nil {
		return RoundCheckResult{}, err
	}
	if stItem == nil {
		return RoundCheckResult{}, fmt.Errorf("no item %s", item.ID)
	}
	risk, err := query.ItemRiskLevel(dir, tr, stItem)
	if err != nil {
		return RoundCheckResult{}, err
	}
	dMax := limits.Design[risk]
	fMax := limits.Code[risk]

	docRaw, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(stItem.Doc)))
	bullets := PromptFailure(string(docRaw))
	notes := PromptNoteEntries(item.ID, item.Harvest)

	res := RoundCheckResult{
		ID:          item.ID,
		DesignCount: designCount,
		DesignMax:   dMax,
		FinalCount:  finalCount,
		FinalMax:    fMax,
	}
	if len(bullets) > 0 {
		res.BulletSummary = strings.Join(bullets, "; ")
	}
	if hasAreas {
		res.DesignMissing = NeedsPromptNote("design", 0, designCount, dMax, bullets, notes, known)
		res.FinalMissing = NeedsPromptNote("final", 0, finalCount, fMax, bullets, notes, known)
	}
	return res, nil
}

// CheckRounds evaluates design-review-NNN.md and final-review-NNN.md counts for id against configured [rounds] limits.
func CheckRounds(dir string, id string, tree Tree) (RoundCheckResult, error) {
	tr, err := store.OpenTracker(dir)
	if err != nil {
		return RoundCheckResult{}, err
	}
	item, err := tr.Find(id)
	if err != nil {
		return RoundCheckResult{}, err
	}
	if item == nil {
		return RoundCheckResult{}, fmt.Errorf("no item %s", id)
	}
	limits, err := query.WalkModelsRoundsAt(dir, func(rel string) (string, bool) {
		raw, rerr := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if rerr != nil {
			return "", false
		}
		return string(raw), true
	})
	if err != nil {
		return RoundCheckResult{}, err
	}
	var foundItem Item
	for _, it := range tree.Items {
		if it.ID == id {
			foundItem = it
			break
		}
	}
	if foundItem.ID == "" {
		foundItem = Item{ID: id}
	}
	known := make(map[string]bool, len(tree.Lessons))
	for lid := range tree.Lessons {
		known[lid] = true
		known[skills.MovedID(lid)] = true
	}
	return CheckRoundsItem(dir, tr, limits, foundItem, tree.HasAreas, known)
}
