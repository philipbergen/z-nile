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
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/skills"
	"znile/internal/escalation"
	"znile/internal/store"
)

// Stage identifies one of the three tracker lifecycle stages where mistakes are made.
type Stage string

// Tracker stage constants in pipeline order.
const (
	StageIdea   Stage = "idea"
	StageDesign Stage = "design"
	StageImpl   Stage = "implementation"
)

// Stages lists the three tracker stages in order.
var Stages = []Stage{StageIdea, StageDesign, StageImpl}

// UntrackedRework is the sentinel value for reworks: when merged work has no tracker id.
const UntrackedRework = "untracked"

// Escape records one escape event (review finding, redesign, stop, or rework) and where it was made and found.
type Escape struct {
	Item   string
	Kind   string
	Ref    string
	Made   Stage
	Found  string
	Upkeep bool
}

// EscapeCell holds the aggregated count of non-upkeep escapes for one (made, found) cell.
type EscapeCell struct {
	Made  string
	Found string
	Count int
}

var (
	escapeLineRe = regexp.MustCompile(`^- escape (\S+) (\S+)\s*\(([^()]*)\)\s*:\s*(.*?)\s*$`)
	escapeBadRe  = regexp.MustCompile(`^- escape\b`)
	escapeNumRe  = regexp.MustCompile(`^[1-9][0-9]*$`)
	nonNegIntRe  = regexp.MustCompile(`^[0-9]+$`)
	upkeepValRe  = regexp.MustCompile(`^upkeep:\s*(.*)$`)
	activePathRe = regexp.MustCompile(`(?:^|/)(?:issues|rafts)/active/([fdcR]\d{4})/`)
	escapeKinds  = map[string]bool{"redesign": true, "stop": true, "rework": true, "question": true}
)

func stageRank(s Stage) int {
	switch s {
	case StageIdea:
		return 1
	case StageDesign:
		return 2
	case StageImpl:
		return 3
	default:
		return 0
	}
}

// StageOfStep maps a skill name (or legacy alias) to its tracker stage, or empty for "none"/"".
func StageOfStep(skill string) Stage {
	s := strings.TrimSpace(skill)
	if s == "" || s == "none" {
		return ""
	}
	s = canonSkill(s, nil)
	switch s {
	case "z-idea", "z-ticket":
		return StageIdea
	case "z-design", "z-raft":
		return StageDesign
	default:
		return StageImpl
	}
}

// ReviewStage returns the stage where findings in the named review stem are found.
func ReviewStage(stem string) Stage {
	if stemDesignRe.MatchString(stem) {
		return StageDesign
	}
	if stemCodeRe.MatchString(stem) || stemFinalRe.MatchString(stem) || stemStreamRe.MatchString(stem) {
		return StageImpl
	}
	return StageDesign
}

func reviewStageWithText(stem, text string) Stage {
	if stemFocusedRe.MatchString(stem) {
		if headingPhase(text) == "build" {
			return StageImpl
		}
		return StageDesign
	}
	return ReviewStage(stem)
}

func earlierStage(a, b Stage) Stage {
	if a == "" {
		return b
	}
	if b == "" {
		return a
	}
	if stageRank(a) <= stageRank(b) {
		return a
	}
	return b
}

// StateOfDir returns the lifecycle state inferred from an item folder path.
func StateOfDir(itemDir string) string {
	norm := filepath.ToSlash(itemDir)
	switch {
	case strings.Contains(norm, "/active/"):
		return "active"
	case strings.Contains(norm, "/done/"):
		return "done"
	case strings.Contains(norm, "/retired/"):
		return "retired"
	default:
		return "backlog"
	}
}

func readEscapeMeta(item *Item, itemDir string) (any bool) {
	item.State = StateOfDir(itemDir)

	appPath := filepath.Join(itemDir, "approval.md")
	if guardutil.IsFile(appPath) {
		raw, err := os.ReadFile(appPath)
		if err != nil {
			item.ApprovalErr = fmt.Sprintf("read approval.md: %s", err.Error())
			any = true
		} else {
			rows, perr := query.ParseApproval(string(raw))
			if perr != nil {
				item.ApprovalErr = perr.Error()
				any = true
			} else {
				item.ApprovalCount = len(rows)
				if len(rows) > 0 {
					item.approvalLastHash = rows[len(rows)-1].Hash
					item.approvalWhen = make(map[int]string, len(rows))
					for i := 1; i < len(rows); i++ {
						if rows[i].Hash != rows[i-1].Hash {
							n := i + 1
							item.ChangedApprovals = append(item.ChangedApprovals, n)
							item.approvalWhen[n] = rows[i].When
						}
					}
					if len(item.ChangedApprovals) > 0 {
						any = true
					}
				}
			}
		}
	}

	docPath := filepath.Join(itemDir, item.ID+".md")
	if guardutil.IsFile(docPath) {
		if raw, err := os.ReadFile(docPath); err == nil {
			fm := cli.LenientFront(string(raw))
			if rawStops := strings.TrimSpace(fm["stops"]); rawStops != "" {
				if !nonNegIntRe.MatchString(rawStops) {
					item.StopsErr = fmt.Sprintf("stops: must be a non-negative integer, got %q", rawStops)
					any = true
				} else {
					n, convErr := strconv.Atoi(rawStops)
					if convErr != nil || n < 0 {
						item.StopsErr = fmt.Sprintf("stops: must be a non-negative integer, got %q", rawStops)
						any = true
					} else {
						item.Stops = n
						if n > 0 {
							any = true
						}
					}
				}
			}
			if rw := strings.TrimSpace(fm["reworks"]); rw != "" {
				item.Reworks = rw
				any = true
			}
		}
	}

	if dirEntries, derr := os.ReadDir(itemDir); derr == nil {
		var noteNames []string
		for _, de := range dirEntries {
			name := de.Name()
			if escalation.IsNoteFile(name) && guardutil.IsFile(filepath.Join(itemDir, name)) {
				noteNames = append(noteNames, name)
			}
		}
		sort.Strings(noteNames)
		for _, name := range noteNames {
			raw, rerr := os.ReadFile(filepath.Join(itemDir, name))
			if rerr != nil {
				item.EscalationErr = fmt.Sprintf("read %s: %s", name, rerr.Error())
				any = true
				break
			}
			note, perr := escalation.Parse(string(raw))
			if perr != nil {
				item.EscalationErr = fmt.Sprintf("%s: %s", name, perr.Error())
				any = true
				break
			}
			unfolded := note.Header.Layer != "" && note.Resolution != nil &&
				(note.Resolution.Decision == "amend-design" || note.Resolution.Decision == "split")
			if store.IsRaftID(item.ID) {
				if unfolded {
					continue
				}
			} else {
				owned := note.Header.Item == "" || note.Header.Item == item.ID || (note.Header.Layer == item.ID && unfolded)
				if !owned {
					continue
				}
			}
			if !escalation.IsQuestionEscape(note) {
				continue
			}
			n := escalation.QuestionNumber(name, noteNames)
			if n <= 0 {
				continue
			}
			if !slices.Contains(item.QuestionEscapes, n) {
				item.QuestionEscapes = append(item.QuestionEscapes, n)
			}
			if item.QuestionStages == nil {
				item.QuestionStages = make(map[int]string)
			}
			item.QuestionStages[n] = note.Stage
			any = true
		}
		slices.Sort(item.QuestionEscapes)
	}
	return any
}

func contractHashAtDir(id, itemDir string) (string, error) {
	files := make(map[string]string)
	for _, name := range []string{id + ".md", "check.sh", "guesses.md"} {
		full := filepath.Join(itemDir, name)
		if guardutil.IsFile(full) {
			raw, err := os.ReadFile(full)
			if err != nil {
				return "", err
			}
			files[name] = string(raw)
		}
	}
	accDir := filepath.Join(itemDir, "acceptance")
	if guardutil.IsDir(accDir) {
		err := filepath.WalkDir(accDir, func(path string, d os.DirEntry, werr error) error {
			if werr != nil || d.IsDir() {
				return werr
			}
			if !strings.HasSuffix(d.Name(), ".spec.luau") {
				return nil
			}
			rel, rerr := filepath.Rel(itemDir, path)
			if rerr != nil {
				return rerr
			}
			raw, rerr := os.ReadFile(path)
			if rerr != nil {
				return rerr
			}
			files[filepath.ToSlash(rel)] = string(raw)
			return nil
		})
		if err != nil {
			return "", err
		}
	}
	parts, err := query.PartsOf(id, files, nil)
	if err != nil {
		return "", err
	}
	return query.HashContract(parts), nil
}

// PendingRedesignAt computes ApprovalCount+1 for a backlog issue whose current contract differs from its last approval row.
func PendingRedesignAt(item Item, itemDir string) (int, error) {
	if item.State != "backlog" || !store.IsIssueID(item.ID) {
		return 0, nil
	}
	if item.ApprovalErr != "" || item.ApprovalCount == 0 || item.approvalLastHash == "" {
		return 0, nil
	}
	hash, err := contractHashAtDir(item.ID, itemDir)
	if err != nil {
		return 0, err
	}
	if hash != item.approvalLastHash {
		return item.ApprovalCount + 1, nil
	}
	return 0, nil
}

func firstActiveTimes(root string, roots []string) (map[string]time.Time, bool) {
	var pathspecs []string
	for _, r := range roots {
		pathspecs = append(pathspecs, r+"/issues/active", r+"/rafts/active")
	}
	args := append([]string{"log", "--no-renames", "--diff-filter=A", "--format=COMMIT:%cI", "--name-only", "--"}, pathspecs...)
	out, _, code, err := cli.GitRun(context.Background(), root, nil, args...)
	if err != nil || code != 0 {
		return nil, false
	}
	first := make(map[string]time.Time)
	var cur time.Time
	hasCur := false
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if ts, ok := strings.CutPrefix(line, "COMMIT:"); ok {
			t, perr := time.Parse(time.RFC3339, ts)
			if perr == nil {
				cur = t
				hasCur = true
			} else {
				hasCur = false
			}
			continue
		}
		if !hasCur {
			continue
		}
		if m := activePathRe.FindStringSubmatch(line); m != nil {
			id := m[1]
			if prev, exists := first[id]; !exists || cur.Before(prev) {
				first[id] = cur
			}
		}
	}
	return first, true
}

func populateRedesignFound(item *Item, firstActive map[string]time.Time, gitOK bool) {
	if len(item.ChangedApprovals) == 0 {
		return
	}
	item.RedesignFound = make(map[int]string, len(item.ChangedApprovals))
	activeAt, wasActive := firstActive[item.ID]
	for _, n := range item.ChangedApprovals {
		if !gitOK {
			if item.State == "backlog" {
				item.RedesignFound[n] = string(StageDesign)
			} else {
				item.RedesignFound[n] = string(StageImpl)
			}
			continue
		}
		if !wasActive {
			item.RedesignFound[n] = string(StageDesign)
			continue
		}
		when := item.approvalWhen[n]
		rowTime, err := time.Parse(time.RFC3339, when)
		if err != nil {
			if when < activeAt.UTC().Format(time.RFC3339) {
				item.RedesignFound[n] = string(StageDesign)
			} else {
				item.RedesignFound[n] = string(StageImpl)
			}
			continue
		}
		if rowTime.Before(activeAt) {
			item.RedesignFound[n] = string(StageDesign)
		} else {
			item.RedesignFound[n] = string(StageImpl)
		}
	}
}

func parseEscapeLine(item, line string) (Entry, string, bool) {
	if !escapeBadRe.MatchString(line) {
		return Entry{}, "", false
	}
	m := escapeLineRe.FindStringSubmatch(line)
	if m == nil {
		return Entry{}, fmt.Sprintf("%s/harvest.md: not an entry: %s", item, line), true
	}
	kind, numStr, inner, target := m[1], m[2], m[3], m[4]
	who := fmt.Sprintf("%s/harvest.md: escape %s %s", item, kind, numStr)
	if !escapeKinds[kind] {
		return Entry{}, fmt.Sprintf("%s: unknown escape kind %s (use redesign, stop, rework or question)", who, kind), true
	}
	if !escapeNumRe.MatchString(numStr) {
		return Entry{}, fmt.Sprintf("%s: escape number must be a positive integer", who), true
	}
	n, err := strconv.Atoi(numStr)
	if err != nil || n < 1 {
		return Entry{}, fmt.Sprintf("%s: escape number must be a positive integer", who), true
	}
	erred, upstream, stepProb := parseStepsGroup(inner)
	if stepProb != "" {
		return Entry{}, fmt.Sprintf("%s: %s: (%s)", who, stepProb, inner), true
	}
	entry := Entry{
		Item:       item,
		Review:     "escape",
		Finding:    kind + " " + numStr,
		Erred:      erred,
		Upstream:   upstream,
		EscapeKind: kind,
		EscapeN:    n,
	}
	if um := upkeepValRe.FindStringSubmatch(target); um != nil {
		if kind != "redesign" {
			return Entry{}, fmt.Sprintf("%s: upkeep: is allowed only on escape redesign entries", who), true
		}
		reason := strings.TrimSpace(um[1])
		if reason == "" {
			return Entry{}, fmt.Sprintf("%s: an upkeep entry needs a reason", who), true
		}
		entry.Upkeep = reason
		return entry, "", true
	}
	if om := oneOffValRe.FindStringSubmatch(target); om != nil {
		reason := strings.TrimSpace(om[1])
		if reason == "" {
			return Entry{}, fmt.Sprintf("%s: a one-off needs a reason", who), true
		}
		entry.OneOff = reason
		return entry, "", true
	}
	if target == "" {
		return Entry{}, fmt.Sprintf("%s: the target is neither lesson ids, one-off nor upkeep", who), true
	}
	for _, chunk := range strings.Split(target, ",") {
		lid := strings.TrimSpace(chunk)
		if !lessonIDRe.MatchString(lid) {
			return Entry{}, fmt.Sprintf("%s: the target is neither lesson ids, one-off nor upkeep: %s", who, target), true
		}
		entry.Lessons = append(entry.Lessons, lid)
	}
	if dup := findDuplicate(entry.Lessons); dup != "" {
		return Entry{}, fmt.Sprintf("%s: lesson %s is named twice", who, dup), true
	}
	if entry.Erred == "none" && len(entry.Lessons) > 0 {
		return Entry{}, fmt.Sprintf("%s: erred none names no lesson", who), true
	}
	return entry, "", true
}

func isDefectID(id string) bool {
	return store.IsIssueID(id) && id[0] == 'd'
}

func defectReworkStage(e Entry) Stage {
	if !isDefectID(e.Item) || e.EscapeKind != "rework" || e.EscapeN != 1 {
		return ""
	}
	return StageOfStep(e.Erred)
}

func formatEscapeSource(e Entry) string {
	if st := defectReworkStage(e); st != "" {
		return fmt.Sprintf("%s escape rework 1 (%s)", e.Item, st)
	}
	return fmt.Sprintf("%s escape %s %d", e.Item, e.EscapeKind, e.EscapeN)
}

// UncoveredEscapes returns unharvested redesign, stop, rework, and question escapes across items.
func UncoveredEscapes(items []Item) []string {
	out := make([]string, 0)
	for _, item := range sortedItems(items) {
		if item.EscalationErr != "" {
			out = append(out, item.ID+"/"+escalation.FileName+": "+item.EscalationErr)
		}
		covered := make(map[string]bool)
		coveredStages := make(map[Stage]bool)
		for _, e := range entriesOf(item) {
			if e.EscapeKind != "" {
				covered[fmt.Sprintf("%s %d", e.EscapeKind, e.EscapeN)] = true
				if st := defectReworkStage(e); st != "" {
					coveredStages[st] = true
				}
			}
		}
		for _, n := range item.ChangedApprovals {
			key := fmt.Sprintf("redesign %d", n)
			if !covered[key] {
				out = append(out, fmt.Sprintf("%s escape %s", item.ID, key))
			}
		}
		for n := 1; n <= item.Stops; n++ {
			key := fmt.Sprintf("stop %d", n)
			if !covered[key] {
				out = append(out, fmt.Sprintf("%s escape %s", item.ID, key))
			}
		}
		for _, n := range item.QuestionEscapes {
			key := fmt.Sprintf("question %d", n)
			if !covered[key] {
				out = append(out, fmt.Sprintf("%s escape %s", item.ID, key))
			}
		}
		if item.Reworks != "" {
			if isDefectID(item.ID) {
				for _, st := range Stages {
					if !coveredStages[st] {
						out = append(out, fmt.Sprintf("%s escape rework 1 (%s)", item.ID, st))
					}
				}
			} else if !covered["rework 1"] {
				out = append(out, fmt.Sprintf("%s escape rework 1", item.ID))
			}
		}
	}
	return out
}

func checkEscapeItem(item Item, tree Tree, add func(string)) {
	if item.ApprovalErr != "" {
		add(fmt.Sprintf("%s/approval.md: %s", item.ID, item.ApprovalErr))
	}
	if item.StopsErr != "" {
		add(fmt.Sprintf("%s/%s.md: %s", item.ID, item.ID, item.StopsErr))
	}
	if item.EscalationErr != "" {
		add(fmt.Sprintf("%s/%s: %s", item.ID, escalation.FileName, item.EscalationErr))
	}
	if item.Reworks != "" && item.Reworks != UntrackedRework && !tree.Found[item.Reworks] {
		add(fmt.Sprintf("%s/%s.md: reworks: no item folder %s", item.ID, item.ID, item.Reworks))
	}
}

func checkEscapeEntry(item Item, e Entry, tree Tree, retired func(who, itemID, lid string) bool, add func(string)) {
	who := fmt.Sprintf("%s/harvest.md: escape %s %d", item.ID, e.EscapeKind, e.EscapeN)
	switch e.EscapeKind {
	case "redesign":
		valid := slices.Contains(item.ChangedApprovals, e.EscapeN) ||
			(item.State == "backlog" && item.PendingRedesign > 0 && e.EscapeN == item.PendingRedesign)
		if !valid {
			add(fmt.Sprintf("%s: no changed approval row redesign %d", who, e.EscapeN))
		}
	case "stop":
		if e.EscapeN > item.Stops {
			add(fmt.Sprintf("%s: stop %d exceeds stops: %d", who, e.EscapeN, item.Stops))
		}
	case "rework":
		if e.EscapeN != 1 || item.Reworks == "" {
			add(fmt.Sprintf("%s: invalid rework %d (only rework 1 is valid when reworks: is set)", who, e.EscapeN))
		} else if isDefectID(item.ID) && e.Erred == "none" {
			add(fmt.Sprintf("%s: a defect's rework escape must name a skill for idea, design, or implementation, not none", who))
		}
	case "question":
		if !slices.Contains(item.QuestionEscapes, e.EscapeN) {
			add(fmt.Sprintf("%s: no question escape %d", who, e.EscapeN))
		}
	}

	if e.Erred != "" {
		steps := stepsText(e.Erred, e.Upstream)
		both := []string{e.Erred}
		if e.Upstream != "" {
			both = append(both, e.Upstream)
		}
		for _, step := range both {
			if step != "none" && !tree.Skills[canonSkill(step, tree.Skills)] {
				add(fmt.Sprintf("%s: no skill %s (no %s/SKILL.md in any skills folder)", who, step, step))
			}
		}
		erredNow := canonSkill(e.Erred, tree.Skills)
		upNow := ""
		if e.Upstream != "" {
			upNow = canonSkill(e.Upstream, tree.Skills)
		}
		designStep := slices.Contains(DesignSteps, erredNow) || (upNow != "" && slices.Contains(DesignSteps, upNow))
		for _, rawLid := range e.Lessons {
			lid := skills.MovedID(rawLid)
			skill := lid
			if sl := strings.IndexByte(lid, '/'); sl >= 0 {
				skill = lid[:sl]
			}
			if skill != erredNow && skill != upNow {
				add(fmt.Sprintf("%s: lesson %s is filed under %s, which the line does not name (%s)", who, lid, skill, steps))
			}
			if txt, ok := tree.Lessons[lid]; ok {
				parsed, pErr := Parse(lid, txt)
				if designStep && pErr == "" && parsed != nil && parsed.When == "build" {
					add(fmt.Sprintf("%s: lesson %s is when: build, but the line names a design step (%s): a mistake design made or should have caught reaches design (when: design or both)", who, lid, steps))
				}
			}
		}
	}
	for _, lid := range e.Lessons {
		if _, exists := tree.Lessons[skills.MovedID(lid)]; !exists && !retired(who, item.ID, lid) {
			add(fmt.Sprintf("%s: no lesson %s", who, lid))
		}
	}
}

// Escapes returns every escape event of item (findings from earlier stages, redesigns, stops, and reworks).
func Escapes(item Item) []Escape {
	out := make([]Escape, 0)
	entries := entriesOf(item)
	findingEntries := make(map[string]Entry)
	escapeEntries := make(map[string]Entry)
	for _, e := range entries {
		if e.EscapeKind != "" {
			escapeEntries[fmt.Sprintf("%s %d", e.EscapeKind, e.EscapeN)] = e
		} else if !e.HasNote && e.Review != "questions.md" {
			findingEntries[e.Review+" "+e.Finding] = e
		}
	}

	for _, stem := range guardutil.SortedKeys(item.Reviews) {
		text := item.Reviews[stem]
		foundStage := reviewStageWithText(stem, text)
		bound, _ := FindingStepsOf(text, nil)
		fs := Findings(text)
		sort.Slice(fs, func(i, j int) bool { return findingNum(fs[i]) < findingNum(fs[j]) })
		for _, f := range fs {
			key := stem + " " + f
			if e, covered := findingEntries[key]; covered {
				var made Stage
				if e.Erred != "" {
					made = earlierStage(StageOfStep(e.Erred), StageOfStep(e.Upstream))
				} else if b, ok := bound[f]; ok {
					made = earlierStage(StageOfStep(b.Erred), StageOfStep(b.Upstream))
				}
				if made != "" && stageRank(made) < stageRank(foundStage) {
					out = append(out, Escape{
						Item:  item.ID,
						Kind:  "finding",
						Ref:   key,
						Made:  made,
						Found: string(foundStage),
					})
				}
				continue
			}
			// Unharvested finding: count as "not harvested" escape when attributed to an earlier stage or unattributed (pre-c0136).
			if b, ok := bound[f]; ok {
				made := earlierStage(StageOfStep(b.Erred), StageOfStep(b.Upstream))
				if made != "" && stageRank(made) < stageRank(foundStage) {
					out = append(out, Escape{
						Item:  item.ID,
						Kind:  "finding",
						Ref:   key,
						Made:  "",
						Found: string(foundStage),
					})
				}
			} else {
				out = append(out, Escape{
					Item:  item.ID,
					Kind:  "finding",
					Ref:   key,
					Made:  "",
					Found: string(foundStage),
				})
			}
		}
	}

	for _, n := range item.ChangedApprovals {
		ref := fmt.Sprintf("redesign %d", n)
		found := item.RedesignFound[n]
		if found == "" {
			if item.State == "backlog" {
				found = string(StageDesign)
			} else {
				found = string(StageImpl)
			}
		}
		esc := Escape{Item: item.ID, Kind: "redesign", Ref: ref, Found: found}
		if e, ok := escapeEntries[ref]; ok {
			esc.Made = earlierStage(StageOfStep(e.Erred), StageOfStep(e.Upstream))
			if e.Upkeep != "" {
				esc.Upkeep = true
			}
		}
		out = append(out, esc)
	}

	for n := 1; n <= item.Stops; n++ {
		ref := fmt.Sprintf("stop %d", n)
		esc := Escape{Item: item.ID, Kind: "stop", Ref: ref, Found: string(StageImpl)}
		if e, ok := escapeEntries[ref]; ok {
			esc.Made = earlierStage(StageOfStep(e.Erred), StageOfStep(e.Upstream))
		}
		out = append(out, esc)
	}

	for _, n := range item.QuestionEscapes {
		ref := fmt.Sprintf("question %d", n)
		found := string(StageImpl)
		if item.QuestionStages[n] == "design" {
			found = string(StageDesign)
		}
		esc := Escape{Item: item.ID, Kind: "question", Ref: ref, Found: found}
		if e, ok := escapeEntries[ref]; ok {
			esc.Made = earlierStage(StageOfStep(e.Erred), StageOfStep(e.Upstream))
		}
		out = append(out, esc)
	}

	if item.Reworks != "" {
		esc := Escape{Item: item.ID, Kind: "rework", Ref: "rework 1", Found: "merged"}
		if isDefectID(item.ID) {
			byStage := make(map[Stage]Entry)
			for _, e := range entries {
				if st := defectReworkStage(e); st != "" {
					byStage[st] = e
				}
			}
			allCovered := true
			for _, st := range Stages {
				if _, ok := byStage[st]; !ok {
					allCovered = false
					break
				}
			}
			if allCovered {
				esc.Made = StageImpl
				for _, st := range Stages {
					if len(byStage[st].Lessons) > 0 {
						esc.Made = st
						break
					}
				}
			}
		} else if e, ok := escapeEntries["rework 1"]; ok {
			esc.Made = earlierStage(StageOfStep(e.Erred), StageOfStep(e.Upstream))
		}
		out = append(out, esc)
	}
	return out
}

// EscapeCounts aggregates all non-upkeep escapes across (made, found), including diagonal and "not harvested".
func EscapeCounts(items []Item) []EscapeCell {
	madeOrder := []string{string(StageIdea), string(StageDesign), string(StageImpl), "not harvested"}
	foundOrder := []string{string(StageDesign), string(StageImpl), "merged"}
	counts := make(map[string]int)
	for _, item := range sortedItems(items) {
		for _, esc := range Escapes(item) {
			if esc.Upkeep {
				continue
			}
			made := string(esc.Made)
			if made == "" {
				made = "not harvested"
			}
			counts[made+"\x00"+esc.Found]++
		}
	}
	out := make([]EscapeCell, 0, len(madeOrder)*len(foundOrder))
	for _, m := range madeOrder {
		for _, f := range foundOrder {
			out = append(out, EscapeCell{Made: m, Found: f, Count: counts[m+"\x00"+f]})
		}
	}
	return out
}
