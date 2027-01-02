// Package lessons implements the native Go handler for `./zn lessons` and its harvest/lesson validation rules.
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

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/skills"
	"znile/internal/gitx"
	"znile/internal/host"
	"znile/internal/lessonareas"
	"znile/internal/plumbing"
	"znile/internal/projects"
	"znile/internal/termstyle"
)

// Constants defining lesson ledger paths, legacy cap, and graduation threshold.
const (
	LedgerPath    = "z-nile/skills/graduated.tsv"
	LegacyPath    = "z-nile/skills/legacy-lessons.txt"
	LegacySkills  = ".claude/skills"
	LegacyMax     = 170
	GraduateItems = 5
)

// DesignSteps lists the design-phase skills whose mistakes must reach design (when: design or both).
var DesignSteps = []string{"z-idea", "z-design", "z-raft"}

// Lesson represents one parsed lesson markdown file.
type Lesson struct {
	ID     string
	Skill  string
	Slug   string
	Title  string
	When   string
	Tags   []string
	Check  string
	From   string
	Cause  string
	Recurs string
	Paths  []string
	Body   string
}

// Entry represents one parsed harvest.md line (a review finding, note, question, or escape entry).
type Entry struct {
	Item       string
	Review     string
	Finding    string
	Lessons    []string
	OneOff     string
	Upkeep     string
	Note       string
	HasNote    bool
	Erred      string
	Upstream   string
	EscapeKind string
	EscapeN    int
}

// Item holds one reviewed or escape-tracked tracker item's review files, harvest.md text, and escape facts.
type Item struct {
	ID               string
	State            string
	Reviews          map[string]string
	Harvest          string
	HasHarvest       bool
	ChangedApprovals []int
	ApprovalCount    int
	PendingRedesign  int
	RedesignFound    map[int]string
	ApprovalErr      string
	Stops            int
	StopsErr         string
	Reworks          string
	QuestionEscapes  []int
	QuestionStages   map[int]string
	EscalationErr    string
	approvalLastHash string
	approvalWhen     map[int]string
}

// ItemAt reads item id's reviews, harvest, and escape metadata from itemDir; any is false when none exists.
func ItemAt(id, itemDir string) (item Item, any bool) {
	item = Item{ID: id, Reviews: make(map[string]string)}
	entries, err := os.ReadDir(itemDir)
	if err != nil {
		return item, false
	}
	for _, e := range entries {
		name := e.Name()
		full := filepath.Join(itemDir, name)
		if !guardutil.IsFile(full) {
			continue
		}
		if name == "harvest.md" {
			if raw, ferr := os.ReadFile(full); ferr == nil {
				item.Harvest = string(raw)
				item.HasHarvest = true
				any = true
			}
		} else if stem, ok := strings.CutSuffix(name, ".md"); ok && isStem(stem) {
			if raw, ferr := os.ReadFile(full); ferr == nil {
				item.Reviews[stem] = string(raw)
				any = true
			}
		}
	}
	if readEscapeMeta(&item, itemDir) {
		any = true
	}
	return item, any
}

// stagedItem is id as its open stage holds it (f0618): the stage ZN_STAGE_DIR names (an error when it is another
// item's), else <main>/.cache/plumbing/<id>/; found is false when id has none.
func stagedItem(ctx context.Context, dir string, env []string, id string) (item Item, found bool, err error) {
	stageDir := cli.EnvLookup(env, plumbing.StageDirEnv)
	var meta plumbing.StageMeta
	if stageDir != "" {
		if meta, err = plumbing.StageOf(stageDir, id); err != nil {
			return Item{}, false, err
		}
	} else {
		main, merr := cli.MainRoot(ctx, dir, env)
		if in, ierr := cli.InMainCheckout(ctx, dir, env); merr != nil || ierr != nil || !in {
			return Item{}, false, nil // a worktree's command reads its own checkout
		}
		var ok bool
		if meta, stageDir, ok, err = plumbing.FindStage(main, id); err != nil || !ok {
			return Item{}, false, err
		}
	}
	item, _ = ItemAt(id, filepath.Join(stageDir, filepath.FromSlash(meta.ItemDir)))
	return item, true, nil
}

// Note holds one lesson note file's name and raw Markdown text.
type Note struct {
	Name string
	Text string
}

// Tree holds every loaded skill, lesson, reviewed item, ledger, and legacy file under a checkout.
type Tree struct {
	Lessons  map[string]string
	Notes    map[string][]Note // "<skill>/<folder name>" -> non-hidden files read from that notes folder
	Found    map[string]bool
	Skills   map[string]bool
	Folders  map[string]string
	Owners   map[string]string
	Items    []Item
	Problems []string
	Ledger   string
	Legacy   string
	Areas    *lessonareas.Table
	AreasRaw string
	HasAreas bool
}

// LedgerRow represents one row of z-nile/skills/graduated.tsv.
type LedgerRow struct {
	ID     string
	Title  string
	Reason string
	Items  []string
}

// FindingSteps holds the attributed Erred and optional Upstream skills for one review finding.
type FindingSteps struct {
	Erred    string
	Upstream string
}

// Graduate pairs a lesson with the distinct item count citing it.
type Graduate struct {
	Lesson Lesson
	Items  int
}

// Query filters lessons in Select.
type Query struct {
	Skills    []string
	When      string
	Tags      []string
	Words     []string
	Paths     []string
	Exercised []string
}

// TagCount records the number of harvested review findings and distinct items referencing a lesson tag.
type TagCount struct {
	Tag      string
	Findings int
	Items    int
}

// RaftRounds records one raft's design review count and optional created-day number for RoundsSplit.
type RaftRounds struct {
	ID     string
	Rounds int
	Start  *int
}

// Split holds aggregated raft count, design round count, and mean rounds per raft for one side of the lessons cutoff.
type Split struct {
	Rafts  int
	Rounds int
	Mean   float64
}

const lessonsUsage = "usage: zn lessons [--skill <s>]... [--when design|build] [--tag <t>]... [--for <id> [--limit <K>] | --diff | --paths <p>...] [--mode design|raft|final] [--full] [<word>...]\n" +
	"       zn lessons --tags | --check | --graduate | --stats | --stale | --rounds <id> | --check-review <review.md> | --uncovered [<id>...] | --escapes [<id>...] | --unattributed [<id>...]\n" +
	"       zn lessons --approval [<issue-id>|<word>...] [--limit <n>]"

var (
	kebabRe         = regexp.MustCompile(`^[a-z0-9]+-?[a-z0-9-]*$`)
	noteNameRe      = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})-(.+)\.md$`)
	itemIDRe        = regexp.MustCompile(`^[fdcR]\d{4}$`)
	frontKeyValRe   = regexp.MustCompile(`^([A-Za-z0-9_-]+):(.*)$`)
	findingHeadRe   = regexp.MustCompile(`\n###\s+(F\d+)`)
	findingLineRe   = regexp.MustCompile(`^###\s+(F\d+)`)
	stemDesignRe    = regexp.MustCompile(`^design-review-\d{3}$`)
	stemCodeRe      = regexp.MustCompile(`^review-\d{3}$`)
	stemFinalRe     = regexp.MustCompile(`^final-review-\d{3}$`)
	stemStreamRe    = regexp.MustCompile(`^stream-review-[fdc]\d{4}-\d{3}$`)
	stemFocusedRe   = regexp.MustCompile(`^focused-review-\d{3}$`)
	noteHeadRe      = regexp.MustCompile(`^(\S+) (F\d+)\s*(.*)$`)
	focusedModeRe   = regexp.MustCompile(`\(focused mode, ([A-Za-z]+)\)`)
	fenceRunRe      = regexp.MustCompile("^ *(?:`+|~+)")
	fenceCloseRe    = regexp.MustCompile("^ *[`~]+\\s*$")
	stepKVRe        = regexp.MustCompile(`^([A-Za-z]+):\s*(.*?)\s*$`)
	stepPairRe      = regexp.MustCompile(`^erred ([^\s,]+), upstream ([^\s,]+)$`)
	stepSingleRe    = regexp.MustCompile(`^erred ([^\s,]+)$`)
	lessonIDRe      = regexp.MustCompile(`^[A-Za-z0-9-]+/[a-z0-9-]+$`)
	noteOneOffRe    = regexp.MustCompile(`^- note (.*?\(erred [^()]*\)):\s*one-off:\s*(.*)$`)
	noteUpkeepRe    = regexp.MustCompile(`^- note (.*):\s*upkeep:\s*([^:]*)$`)
	noteTrailingRe  = regexp.MustCompile(`^(.*?)\s*\((erred [^()]*)\)$`)
	noteLessonRe    = regexp.MustCompile(`^- note (.*): ([^:]*)$`)
	entryLineRe     = regexp.MustCompile(`^- (\S+) ([FQ]\d+)(.*)$`)
	entryInnerRe    = regexp.MustCompile(`^\s*\(([^()]*)\)\s*:\s*(.*?)\s*$`)
	entryPlainRe    = regexp.MustCompile(`^:\s*(.*?)\s*$`)
	oneOffValRe     = regexp.MustCompile(`^one-off:\s*(.*)$`)
	gradReasonRe    = regexp.MustCompile(`^graduated: \S`)
	recursNoteRe    = regexp.MustCompile(`^(\S+) note (.+)$`)
	recursFindRe    = regexp.MustCompile(`^(\S+) (\S+) ([FQ]\d+)$`)
	causeDefectRe   = regexp.MustCompile(`^defect (d\d{4})$`)
	phaseNoteRe     = regexp.MustCompile(`^(\S+) phase ([A-Za-z]+)$`)
	findingPrefixRe = regexp.MustCompile(`^(F\d+):`)
	findingTryRe    = regexp.MustCompile(`^[Ff]\d+[^A-Za-z0-9\s]*$`)
	lessonKeys      = map[string]bool{
		"title": true, "when": true, "tags": true, "check": true,
		"from": true, "cause": true, "recurs": true, "paths": true,
	}
	whenValues = map[string]bool{"design": true, "build": true, "both": true}
)

func isKebab(s string) bool {
	return kebabRe.MatchString(s) && !strings.HasSuffix(s, "-") && !strings.Contains(s, "--")
}

// NoteName validates a note filename (<YYYY-MM-DD>-<label>.md) and returns its date and label.
func NoteName(name string) (date, label string, ok bool) {
	m := noteNameRe.FindStringSubmatch(name)
	if m == nil {
		return "", "", false
	}
	if _, valid := Day(m[1]); !valid {
		return "", "", false
	}
	if !isKebab(m[2]) {
		return "", "", false
	}
	return m[1], m[2], true
}

// Compose returns text byte-for-byte with no notes, or text followed by notes sorted by Name, each after one blank line.
func Compose(text string, notes []Note) string {
	if len(notes) == 0 {
		return text
	}
	sorted := make([]Note, len(notes))
	copy(sorted, notes)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Name < sorted[j].Name })
	var b strings.Builder
	b.WriteString(text)
	if !strings.HasSuffix(text, "\n") {
		b.WriteByte('\n')
	}
	for _, n := range sorted {
		b.WriteByte('\n')
		b.WriteString(n.Text)
		if !strings.HasSuffix(n.Text, "\n") {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

// Text returns the composed text for lesson id, or false when tree has no such lesson.
func Text(tree Tree, id string) (string, bool) {
	raw, ok := tree.Lessons[id]
	if !ok {
		return "", false
	}
	return Compose(raw, tree.Notes[id]), true
}

func isStem(stem string) bool {
	return stemDesignRe.MatchString(stem) ||
		stemCodeRe.MatchString(stem) ||
		stemFinalRe.MatchString(stem) ||
		stemStreamRe.MatchString(stem) ||
		stemFocusedRe.MatchString(stem)
}

func isQuestionEntry(stem, ref string) bool {
	return stem == "questions.md" && strings.HasPrefix(ref, "Q")
}

func isReviewEntry(stem, ref string) bool {
	return isStem(stem) && strings.HasPrefix(ref, "F")
}

func validSteps(erred, upstream string) string {
	if erred != "none" && !isKebab(erred) {
		return "erred is a skill name or none"
	}
	if upstream != "" && (upstream == "none" || upstream == "host" || !isKebab(upstream)) {
		return "upstream is a skill name, or left out for none"
	}
	if erred == "none" && upstream != "" {
		return "erred none has no upstream"
	}
	if upstream != "" && upstream == erred {
		return "upstream is the same step as erred"
	}
	return ""
}

func canonSkill(name string, knownSkills map[string]bool) string {
	if moved, ok := skills.MovedSkills[name]; ok {
		return moved
	}
	if knownSkills != nil && knownSkills[name] {
		return name
	}
	renamed := name
	if r, ok := skills.RenamedSkills[name]; ok {
		renamed = r
	}
	if moved, ok := skills.MovedSkills[renamed]; ok {
		return moved
	}
	return renamed
}

// Parse parses one lesson markdown file for id (`<skill>/<slug>`).
func Parse(id, text string) (*Lesson, string) {
	parts := strings.Split(id, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return nil, fmt.Sprintf("%s: an id is <skill>/<slug>", id)
	}
	skill, slug := parts[0], parts[1]
	if !isKebab(slug) {
		return nil, fmt.Sprintf("%s: the slug must be lowercase kebab", id)
	}
	if !strings.HasPrefix(text, "---\n") {
		return nil, fmt.Sprintf("%s: no frontmatter", id)
	}
	rest := text[len("---\n"):]
	idx := strings.Index(rest, "\n---")
	if idx < 0 {
		return nil, fmt.Sprintf("%s: no frontmatter", id)
	}
	front := rest[:idx]
	body := rest[idx+len("\n---"):]
	body = strings.TrimPrefix(body, "\n")

	f := make(map[string]string)
	for _, line := range strings.Split(front, "\n") {
		if line == "" {
			continue
		}
		m := frontKeyValRe.FindStringSubmatch(line)
		if m == nil {
			return nil, fmt.Sprintf("%s: a frontmatter line is not key: value: %s", id, line)
		}
		k, v := m[1], m[2]
		if !lessonKeys[k] {
			return nil, fmt.Sprintf("%s: unknown key %s", id, k)
		}
		if _, exists := f[k]; exists {
			return nil, fmt.Sprintf("%s: %s is repeated", id, k)
		}
		f[k] = strings.TrimSpace(v)
	}
	if f["title"] == "" {
		return nil, fmt.Sprintf("%s: title is required", id)
	}
	if !whenValues[f["when"]] {
		return nil, fmt.Sprintf("%s: when must be design, build or both", id)
	}
	rawTags := f["tags"]
	if !strings.HasPrefix(rawTags, "[") || !strings.HasSuffix(rawTags, "]") {
		return nil, fmt.Sprintf("%s: tags must be a [a, b] list", id)
	}
	inner := rawTags[1 : len(rawTags)-1]
	tags := make([]string, 0)
	for _, chunk := range strings.Split(inner, ",") {
		if inner == "" {
			break
		}
		tg := strings.TrimSpace(chunk)
		if !isKebab(tg) {
			return nil, fmt.Sprintf("%s: tags must be lowercase kebab: %s", id, tg)
		}
		if slices.Contains(tags, tg) {
			return nil, fmt.Sprintf("%s: tag %s is repeated", id, tg)
		}
		tags = append(tags, tg)
	}
	if len(tags) == 0 {
		return nil, fmt.Sprintf("%s: tags needs at least one tag", id)
	}
	if f["check"] == "" || !strings.HasSuffix(f["check"], "?") {
		return nil, fmt.Sprintf("%s: check must be one line ending in ?", id)
	}
	if strings.TrimSpace(body) == "" {
		return nil, fmt.Sprintf("%s: the body is empty", id)
	}
	var paths []string
	if rawPaths, hasPaths := f["paths"]; hasPaths {
		if !strings.HasPrefix(rawPaths, "[") || !strings.HasSuffix(rawPaths, "]") {
			return nil, fmt.Sprintf("%s: paths must be a [p, q] list", id)
		}
		pInner := rawPaths[1 : len(rawPaths)-1]
		paths = make([]string, 0)
		for _, chunk := range strings.Split(pInner, ",") {
			if pInner == "" {
				break
			}
			p := strings.TrimSpace(chunk)
			if !lessonareas.ValidPath(p) {
				return nil, fmt.Sprintf("%s: path %s is not a repository path", id, p)
			}
			if slices.Contains(paths, p) {
				return nil, fmt.Sprintf("%s: path %s is repeated", id, p)
			}
			paths = append(paths, p)
		}
		if len(paths) == 0 {
			return nil, fmt.Sprintf("%s: paths needs at least one path", id)
		}
	}
	return &Lesson{
		ID:     id,
		Skill:  skill,
		Slug:   slug,
		Title:  f["title"],
		When:   f["when"],
		Tags:   tags,
		Check:  f["check"],
		From:   f["from"],
		Cause:  f["cause"],
		Recurs: f["recurs"],
		Paths:  paths,
		Body:   body,
	}, ""
}

// Findings returns every `### F<n>` finding ID in review text in order.
func Findings(review string) []string {
	matches := findingHeadRe.FindAllStringSubmatch("\n"+review, -1)
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		out = append(out, m[1])
	}
	return out
}

// NoteHead splits a note about a finding (`<stem> F<n> <rest>`) into stem, finding, and rest.
func NoteHead(text string) (stem, finding, rest string) {
	if m := noteHeadRe.FindStringSubmatch(text); m != nil && isStem(m[1]) {
		return m[1], m[2], m[3]
	}
	return "", "", text
}

func headingPhase(text string) string {
	first := text
	if nl := strings.IndexByte(text, '\n'); nl >= 0 {
		first = text[:nl]
	}
	if m := focusedModeRe.FindStringSubmatch(first); m != nil {
		if m[1] == "design" || m[1] == "build" {
			return m[1]
		}
	}
	return "none"
}

// ReviewPhase returns "design", "build", or "none" for a review file stem and text.
func ReviewPhase(stem, text string) string {
	if strings.HasPrefix(stem, "design-review-") {
		return "design"
	}
	if strings.HasPrefix(stem, "focused-review-") {
		return headingPhase(text)
	}
	return "build"
}

func fenceOf(line string) (byte, int) {
	indent := 0
	for indent < len(line) && line[indent] == ' ' {
		indent++
	}
	if indent > 3 || indent >= len(line) {
		return 0, 0
	}
	c := line[indent]
	if c != '`' && c != '~' {
		return 0, 0
	}
	j := indent
	for j < len(line) && (line[j] == '`' || line[j] == '~') {
		if line[j] != c {
			return 0, 0
		}
		j++
	}
	n := j - indent
	if n < 3 {
		return 0, 0
	}
	return c, n
}

func scanSteps(review string, fences bool) (erred, upstream map[string]string, order, problems []string, bad map[string]bool, openFence bool) {
	erred = make(map[string]string)
	upstream = make(map[string]string)
	order = make([]string, 0)
	problems = make([]string, 0)
	bad = make(map[string]bool)
	current := ""
	var fence byte
	fenceLen := 0
	for _, line := range strings.Split(review, "\n") {
		if m := findingLineRe.FindStringSubmatch(line); m != nil {
			current = m[1]
			order = append(order, current)
			continue
		}
		if fences {
			c, n := fenceOf(line)
			if fence == 0 && c != 0 {
				fence, fenceLen = c, n
				continue
			} else if fence != 0 && c == fence && n >= fenceLen && fenceCloseRe.MatchString(line) {
				fence = 0
				continue
			}
			if fence != 0 {
				continue
			}
		}
		if strings.HasPrefix(line, "## ") {
			current = ""
			continue
		}
		if current != "" {
			if m := stepKVRe.FindStringSubmatch(line); m != nil && (m[1] == "Erred" || m[1] == "Upstream") {
				key, value := m[1], m[2]
				into := erred
				if key == "Upstream" {
					into = upstream
				}
				if _, exists := into[current]; exists {
					problems = append(problems, fmt.Sprintf("%s: %s: is repeated", current, key))
					bad[current] = true
				} else if !isKebab(value) {
					problems = append(problems, fmt.Sprintf("%s: %s: needs a skill name or none", current, key))
					bad[current] = true
				} else {
					into[current] = value
				}
			}
		}
	}
	return erred, upstream, order, problems, bad, fence != 0
}

// FindingStepsOf parses Erred:/Upstream: step lines from a review file and returns bound steps and problems.
func FindingStepsOf(review string, knownSkills map[string]bool) (map[string]FindingSteps, []string) {
	erred, upstream, order, problems, bad, open := scanSteps(review, true)
	if open {
		erred, upstream, order, problems, bad, _ = scanSteps(review, false)
	}
	out := make(map[string]FindingSteps)
	used := len(erred) > 0 || len(upstream) > 0
	for _, id := range order {
		if bad[id] {
			continue
		}
		e, hasE := erred[id]
		up, hasUp := upstream[id]
		if hasE && hasUp {
			u := up
			if u == "none" {
				u = ""
			}
			if prob := validSteps(e, u); prob != "" {
				problems = append(problems, fmt.Sprintf("%s: Erred: %s, Upstream: %s: %s", id, e, up, prob))
				continue
			}
			if knownSkills != nil {
				unknown := false
				if e != "none" && !knownSkills[canonSkill(e, knownSkills)] {
					problems = append(problems, fmt.Sprintf("%s: Erred: no skill %s", id, e))
					unknown = true
				}
				if u != "" && !knownSkills[canonSkill(u, knownSkills)] {
					problems = append(problems, fmt.Sprintf("%s: Upstream: no skill %s", id, u))
					unknown = true
				}
				if unknown {
					continue
				}
			}
			upCanon := ""
			if u != "" {
				upCanon = canonSkill(u, knownSkills)
			}
			out[id] = FindingSteps{Erred: canonSkill(e, knownSkills), Upstream: upCanon}
		} else if used {
			problems = append(problems, fmt.Sprintf("%s: write both Erred: and Upstream: (none when no step applies)", id))
		}
	}
	return out, problems
}

// CheckNewReview checks a new review file's step lines and focused-mode heading.
func CheckNewReview(stem, text string, knownSkills map[string]bool) []string {
	steps, problems := FindingStepsOf(text, knownSkills)
	out := append([]string(nil), problems...)
	findings := Findings(text)
	if len(findings) > 0 && len(steps) == 0 && len(problems) == 0 {
		out = append(out, "no step lines: a new review gives every finding Erred: and Upstream: at the start of a line, unbolded (zz-review)")
	}
	first := text
	if nl := strings.IndexByte(text, '\n'); nl >= 0 {
		first = text[:nl]
	}
	if (strings.HasPrefix(stem, "focused-review-") || strings.Contains(first, "(focused mode")) && headingPhase(text) == "none" {
		out = append(out, "the heading must say (focused mode, design) or (focused mode, build)")
	}
	return out
}

func stepsText(erred, upstream string) string {
	if upstream != "" {
		return fmt.Sprintf("erred %s, upstream %s", erred, upstream)
	}
	return "erred " + erred
}

func findDuplicate(ids []string) string {
	for i, id := range ids {
		for j := i + 1; j < len(ids); j++ {
			if ids[j] == id {
				return id
			}
		}
	}
	return ""
}

func parseStepsGroup(inner string) (erred, upstream, prob string) {
	if m := stepPairRe.FindStringSubmatch(inner); m != nil {
		erred, upstream = m[1], m[2]
	} else if m := stepSingleRe.FindStringSubmatch(inner); m != nil {
		erred = m[1]
	} else {
		return "", "", "the step group is (erred <skill>) or (erred <skill>, upstream <skill>)"
	}
	if p := validSteps(erred, upstream); p != "" {
		return "", "", p
	}
	return erred, upstream, ""
}

// ParseHarvest parses one item's harvest.md into entries and problems.
func ParseHarvest(item, text string) ([]Entry, []string) {
	entries := make([]Entry, 0)
	problems := make([]string, 0)
	seen := make(map[string]bool)
	for _, line := range strings.Split(text, "\n") {
		if !strings.HasPrefix(line, "- ") {
			continue
		}
		if escEntry, escProb, matched := parseEscapeLine(item, line); matched {
			if escProb != "" {
				problems = append(problems, escProb)
				continue
			}
			key := fmt.Sprintf("escape %s %d", escEntry.EscapeKind, escEntry.EscapeN)
			dupMsg := fmt.Sprintf("%s/harvest.md: %s: a second entry for the same escape", item, key)
			if isDefectID(item) && escEntry.EscapeKind == "rework" && escEntry.EscapeN == 1 {
				st := string(StageOfStep(escEntry.Erred))
				if st == "" {
					st = escEntry.Erred
				}
				key = fmt.Sprintf("escape rework 1 (%s)", st)
				dupMsg = fmt.Sprintf("%s/harvest.md: %s: a second entry for the same escape (%s)", item, key, st)
			}
			if seen[key] {
				problems = append(problems, dupMsg)
				continue
			}
			seen[key] = true
			entries = append(entries, escEntry)
			continue
		}
		if m := noteOneOffRe.FindStringSubmatch(line); m != nil {
			oneBase, oneReason := m[1], m[2]
			var base, inner string
			if tm := noteTrailingRe.FindStringSubmatch(oneBase); tm != nil {
				base, inner = tm[1], tm[2]
			}
			noteOnly := strings.TrimSpace(base)
			erred, upstream, stepProb := parseStepsGroup(inner)
			if stepProb != "" {
				problems = append(problems, fmt.Sprintf("%s/harvest.md: note %s: %s", item, noteOnly, stepProb))
			} else if noteOnly == "" {
				problems = append(problems, fmt.Sprintf("%s/harvest.md: note: a note needs its text", item))
			} else if strings.TrimSpace(oneReason) == "" {
				problems = append(problems, fmt.Sprintf("%s/harvest.md: note %s: a one-off needs a reason", item, noteOnly))
			} else {
				entries = append(entries, Entry{
					Item:     item,
					Review:   "note",
					Note:     noteOnly,
					HasNote:  true,
					OneOff:   strings.TrimSpace(oneReason),
					Erred:    erred,
					Upstream: upstream,
				})
			}
			continue
		}
		if m := noteUpkeepRe.FindStringSubmatch(line); m != nil {
			note := strings.TrimSpace(m[1])
			if tm := noteTrailingRe.FindStringSubmatch(note); tm != nil {
				note = strings.TrimSpace(tm[1])
			}
			problems = append(problems, fmt.Sprintf("%s/harvest.md: note %s: upkeep: is allowed only on escape redesign entries", item, note))
			continue
		}
		if m := noteLessonRe.FindStringSubmatch(line); m != nil {
			note := strings.TrimSpace(m[1])
			idsPart := m[2]
			entry := Entry{Item: item, Review: "note", Note: note, HasNote: true}
			stepProb := ""
			if tm := noteTrailingRe.FindStringSubmatch(note); tm != nil {
				note = strings.TrimSpace(tm[1])
				entry.Note = note
				entry.Erred, entry.Upstream, stepProb = parseStepsGroup(tm[2])
			}
			if idsPart != "" {
				for _, chunk := range strings.Split(idsPart, ",") {
					entry.Lessons = append(entry.Lessons, strings.TrimSpace(chunk))
				}
			}
			if stepProb != "" {
				problems = append(problems, fmt.Sprintf("%s/harvest.md: note %s: %s", item, note, stepProb))
			} else if note == "" {
				problems = append(problems, fmt.Sprintf("%s/harvest.md: note: a note needs its text", item))
			} else if len(entry.Lessons) == 0 || slices.Contains(entry.Lessons, "") {
				problems = append(problems, fmt.Sprintf("%s/harvest.md: note %s: the target must be lesson ids", item, note))
			} else if entry.Erred == "none" {
				problems = append(problems, fmt.Sprintf("%s/harvest.md: note %s: erred none names no lesson", item, note))
			} else {
				ok := true
				for _, lid := range entry.Lessons {
					if !lessonIDRe.MatchString(lid) {
						ok = false
						break
					}
				}
				if dup := findDuplicate(entry.Lessons); dup != "" {
					problems = append(problems, fmt.Sprintf("%s/harvest.md: note %s: lesson %s is named twice", item, note, dup))
				} else if ok {
					entries = append(entries, entry)
				} else {
					problems = append(problems, fmt.Sprintf("%s/harvest.md: note %s: the target must be lesson ids", item, note))
				}
			}
			continue
		}
		em := entryLineRe.FindStringSubmatch(line)
		var stem, finding, rest, inner, target string
		hasInner, hasTarget := false, false
		if em != nil {
			stem, finding, rest = em[1], em[2], em[3]
			if im := entryInnerRe.FindStringSubmatch(rest); im != nil {
				inner, target = im[1], im[2]
				hasInner, hasTarget = true, true
			} else if pm := entryPlainRe.FindStringSubmatch(rest); pm != nil {
				target = pm[1]
				hasTarget = true
			}
		}
		if em == nil || !hasTarget || !(isReviewEntry(stem, finding) || isQuestionEntry(stem, finding)) {
			problems = append(problems, fmt.Sprintf("%s/harvest.md: not an entry: %s", item, line))
			continue
		}
		key := stem + " " + finding
		entry := Entry{Item: item, Review: stem, Finding: finding}
		if hasInner {
			var stepProb string
			entry.Erred, entry.Upstream, stepProb = parseStepsGroup(inner)
			if stepProb != "" {
				problems = append(problems, fmt.Sprintf("%s/harvest.md: %s: %s: (%s)", item, key, stepProb, inner))
				continue
			}
		}
		if om := oneOffValRe.FindStringSubmatch(target); om != nil {
			reason := strings.TrimSpace(om[1])
			if reason == "" {
				problems = append(problems, fmt.Sprintf("%s/harvest.md: %s: a one-off needs a reason", item, key))
				continue
			}
			entry.OneOff = reason
		} else if upkeepValRe.MatchString(target) {
			problems = append(problems, fmt.Sprintf("%s/harvest.md: %s: upkeep: is allowed only on escape redesign entries", item, key))
			continue
		} else {
			ok := target != ""
			if ok {
				for _, chunk := range strings.Split(target, ",") {
					lid := strings.TrimSpace(chunk)
					if !lessonIDRe.MatchString(lid) {
						ok = false
						break
					}
					entry.Lessons = append(entry.Lessons, lid)
				}
			}
			if !ok {
				problems = append(problems, fmt.Sprintf("%s/harvest.md: %s: the target is neither lesson ids nor one-off: %s", item, key, target))
				continue
			}
		}
		if dup := findDuplicate(entry.Lessons); dup != "" {
			problems = append(problems, fmt.Sprintf("%s/harvest.md: %s: lesson %s is named twice", item, key, dup))
			continue
		}
		if entry.Erred == "none" && len(entry.Lessons) > 0 {
			problems = append(problems, fmt.Sprintf("%s/harvest.md: %s: erred none names no lesson", item, key))
			continue
		}
		if seen[key] {
			problems = append(problems, fmt.Sprintf("%s/harvest.md: %s: a second entry for the same finding", item, key))
			continue
		}
		seen[key] = true
		entries = append(entries, entry)
	}
	return entries, problems
}

func findingNum(f string) int {
	if strings.HasPrefix(f, "Q") {
		n, _ := strconv.Atoi(strings.TrimPrefix(f, "Q"))
		return n
	}
	n, _ := strconv.Atoi(strings.TrimPrefix(f, "F"))
	return n
}

func sortedItems(items []Item) []Item {
	out := append([]Item(nil), items...)
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func entriesOf(item Item) []Entry {
	if !item.HasHarvest {
		return nil
	}
	e, _ := ParseHarvest(item.ID, item.Harvest)
	return e
}

// Sources maps each canonical lesson ID to its ordered list of citing harvest sources.
func Sources(items []Item) map[string][]string {
	out := make(map[string][]string)
	for _, item := range sortedItems(items) {
		var reviews, notes []Entry
		for _, e := range entriesOf(item) {
			if e.HasNote {
				notes = append(notes, e)
			} else {
				reviews = append(reviews, e)
			}
		}
		sort.Slice(reviews, func(i, j int) bool {
			if reviews[i].Review != reviews[j].Review {
				return reviews[i].Review < reviews[j].Review
			}
			return findingNum(reviews[i].Finding) < findingNum(reviews[j].Finding)
		})
		for _, list := range [][]Entry{reviews, notes} {
			for _, e := range list {
				for _, id := range e.Lessons {
					lid := skills.MovedID(id)
					src := fmt.Sprintf("%s %s %s", e.Item, e.Review, e.Finding)
					if e.HasNote {
						src = fmt.Sprintf("%s note %s", e.Item, e.Note)
					} else if e.EscapeKind != "" {
						src = formatEscapeSource(e)
					}
					if !slices.Contains(out[lid], src) {
						out[lid] = append(out[lid], src)
					}
				}
			}
		}
	}
	return out
}

// Uncovered returns review findings across items that have no covering harvest.md entry.
func Uncovered(items []Item) []string {
	out := make([]string, 0)
	for _, item := range sortedItems(items) {
		named := make(map[string]bool)
		for _, e := range entriesOf(item) {
			named[e.Review+" "+e.Finding] = true
		}
		for _, stem := range guardutil.SortedKeys(item.Reviews) {
			fs := Findings(item.Reviews[stem])
			sort.Slice(fs, func(i, j int) bool { return findingNum(fs[i]) < findingNum(fs[j]) })
			for _, f := range fs {
				if !named[stem+" "+f] {
					out = append(out, fmt.Sprintf("%s %s %s", item.ID, stem, f))
				}
			}
		}
	}
	return out
}

// Unattributed returns harvest entries across items that lack an (erred ...) step group.
func Unattributed(items []Item) []string {
	out := make([]string, 0)
	for _, item := range sortedItems(items) {
		for _, e := range entriesOf(item) {
			if e.Erred == "" {
				if e.HasNote {
					out = append(out, fmt.Sprintf("%s note %s", item.ID, e.Note))
				} else if e.EscapeKind != "" {
					out = append(out, formatEscapeSource(e))
				} else {
					out = append(out, fmt.Sprintf("%s %s %s", item.ID, e.Review, e.Finding))
				}
			}
		}
	}
	return out
}

// ParseLedger parses z-nile/skills/graduated.tsv into rows and problems.
func ParseLedger(text string) ([]LedgerRow, []string) {
	rows := make([]LedgerRow, 0)
	problems := make([]string, 0)
	seen := make(map[string]bool)
	lines := strings.Split(text, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	for i, line := range lines {
		n := i + 1
		if line == "" {
			problems = append(problems, fmt.Sprintf("graduated.tsv line %d: a blank line", n))
			continue
		}
		cols := strings.Split(line, "\t")
		who := fmt.Sprintf("graduated.tsv line %d", n)
		if len(cols) != 4 {
			problems = append(problems, who+": a row is id, title, reason and items, tab-separated")
			continue
		}
		id, title, reason, itemText := cols[0], cols[1], cols[2], cols[3]
		ok := true
		if !lessonIDRe.MatchString(id) {
			problems = append(problems, fmt.Sprintf("%s: %s is not a lesson id", who, id))
			ok = false
		} else if seen[id] {
			problems = append(problems, fmt.Sprintf("%s: %s is a second row", who, id))
			ok = false
		}
		if strings.TrimSpace(title) == "" {
			problems = append(problems, who+": the title is empty")
			ok = false
		}
		if reason != "pruned" && !gradReasonRe.MatchString(reason) {
			problems = append(problems, who+": the reason is pruned or graduated: <where>")
			ok = false
		}
		items := make([]string, 0)
		for _, it := range strings.Split(itemText, ",") {
			if it == "" {
				continue
			}
			if !itemIDRe.MatchString(it) {
				problems = append(problems, fmt.Sprintf("%s: %s is not an item id", who, it))
				ok = false
			}
			items = append(items, it)
		}
		if len(items) == 0 {
			problems = append(problems, who+": a row names at least one item")
			ok = false
		}
		if ok {
			seen[id] = true
			rows = append(rows, LedgerRow{ID: id, Title: title, Reason: reason, Items: items})
		}
	}
	return rows, problems
}

// ParseLegacy parses z-nile/skills/legacy-lessons.txt into lesson IDs and problems.
func ParseLegacy(text string) ([]string, []string) {
	ids := make([]string, 0)
	problems := make([]string, 0)
	seen := make(map[string]bool)
	lines := strings.Split(text, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	for i, line := range lines {
		who := fmt.Sprintf("legacy-lessons.txt line %d", i+1)
		if !lessonIDRe.MatchString(line) {
			problems = append(problems, fmt.Sprintf(`%s: a line is one lesson id: "%s"`, who, line))
		} else if seen[line] {
			problems = append(problems, fmt.Sprintf("%s: %s is repeated", who, line))
		} else {
			seen[line] = true
			ids = append(ids, line)
		}
	}
	return ids, problems
}

func distinctItemsOf(sourceList []string) []string {
	out := make([]string, 0)
	for _, src := range sourceList {
		item := src
		if sp := strings.IndexAny(src, " \t"); sp >= 0 {
			item = src[:sp]
		}
		if item != "" && !slices.Contains(out, item) {
			out = append(out, item)
		}
	}
	return out
}

// GraduateList returns lessons cited by at least minItems distinct items, most first then by ID.
func GraduateList(all []Lesson, sources map[string][]string, minItems int) []Graduate {
	floor := minItems
	if floor <= 0 {
		floor = GraduateItems
	}
	out := make([]Graduate, 0)
	for _, l := range all {
		n := len(distinctItemsOf(sources[l.ID]))
		if n >= floor {
			out = append(out, Graduate{Lesson: l, Items: n})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Items != out[j].Items {
			return out[i].Items > out[j].Items
		}
		return out[i].Lesson.ID < out[j].Lesson.ID
	})
	return out
}

// Check validates every lesson, harvest ledger, review attribution, graduated.tsv, and legacy-lessons.txt in tree.
func Check(tree Tree) []string {
	problems := append([]string(nil), tree.Problems...)
	seen := make(map[string]bool, len(problems))
	for _, p := range problems {
		seen[p] = true
	}
	add := func(p string) {
		if !seen[p] {
			seen[p] = true
			problems = append(problems, p)
		}
	}

	sources := Sources(tree.Items)
	ledgerRows, ledgerProblems := ParseLedger(tree.Ledger)
	for _, p := range ledgerProblems {
		add(p)
	}
	ledger := make(map[string]LedgerRow, len(ledgerRows))
	for _, row := range ledgerRows {
		ledger[row.ID] = row
	}
	legacyIDs, legacyProblems := ParseLegacy(tree.Legacy)
	for _, p := range legacyProblems {
		add(p)
	}
	legacy := make(map[string]bool, len(legacyIDs))
	for _, id := range legacyIDs {
		legacy[id] = true
	}
	{
		lines := strings.Split(tree.Legacy, "\n")
		if len(lines) > 0 && lines[len(lines)-1] == "" {
			lines = lines[:len(lines)-1]
		}
		for i, line := range lines {
			if lessonIDRe.MatchString(line) {
				if _, exists := tree.Lessons[line]; !exists {
					add(fmt.Sprintf("legacy-lessons.txt line %d: %s names no lesson file", i+1, line))
				}
			}
		}
		if len(lines) > LegacyMax {
			add(fmt.Sprintf("legacy-lessons.txt has %d lines: at most %d (no line is added)", len(lines), LegacyMax))
		}
	}

	retired := func(who, itemID, lid string) bool {
		row, ok := ledger[skills.MovedID(lid)]
		if !ok {
			return false
		}
		if !slices.Contains(row.Items, itemID) {
			add(fmt.Sprintf("%s: lesson %s is retired (graduated.tsv) and %s is not among its row's items", who, lid, itemID))
		}
		return true
	}

	recursProblem := func(id, key string) string {
		var itemID, noteText, stem, finding string
		if m := recursNoteRe.FindStringSubmatch(key); m != nil {
			itemID, noteText = m[1], m[2]
		} else if m := recursFindRe.FindStringSubmatch(key); m != nil {
			itemID, stem, finding = m[1], m[2], m[3]
		}
		if itemID == "" || !itemIDRe.MatchString(itemID) {
			return "must be <item> <review stem> F<n> or <item> note <text>"
		}
		var entry *Entry
		for _, it := range tree.Items {
			if it.ID == itemID && it.HasHarvest {
				parsed, _ := ParseHarvest(itemID, it.Harvest)
				for i := range parsed {
					e := &parsed[i]
					same := (noteText != "" && e.HasNote && e.Note == noteText) || (noteText == "" && e.Review == stem && e.Finding == finding)
					if same {
						entry = e
					}
				}
			}
		}
		if entry == nil {
			return fmt.Sprintf("no such entry in %s", itemID)
		}
		for _, it := range tree.Items {
			if it.ID == itemID && it.HasHarvest {
				parsed, _ := ParseHarvest(itemID, it.Harvest)
				for _, e := range parsed {
					if slices.Contains(e.Lessons, id) {
						return fmt.Sprintf("%s's harvest.md also cites this lesson", itemID)
					}
				}
			}
		}
		ok := entry.OneOff != ""
		for _, lid := range entry.Lessons {
			if _, inLed := ledger[skills.MovedID(lid)]; inLed {
				ok = true
			}
		}
		if !ok {
			return "the entry is neither a one-off nor a citation of a retired lesson"
		}
		return ""
	}

	for _, id := range guardutil.SortedKeys(tree.Lessons) {
		l, errMsg := Parse(id, tree.Lessons[id])
		if errMsg != "" {
			add(errMsg)
			continue
		}
		if !tree.Skills[l.Skill] {
			add(fmt.Sprintf("%s: no skill %s (no %s/SKILL.md in any skills folder)", id, l.Skill, l.Skill))
		}
		if movedTo, ok := skills.MovedSkills[l.Skill]; ok {
			add(fmt.Sprintf("%s is filed under %s, an alias of %s: file it under %s", id, l.Skill, movedTo, skills.MovedID(id)))
		}
		if len(sources[id]) == 0 && l.From == "" {
			add(fmt.Sprintf("%s: no source: no harvest entry names it and it has no from", id))
		}
		if _, inLed := ledger[id]; inLed {
			add(fmt.Sprintf("%s: is in graduated.tsv: delete the lesson file", id))
		}
		cnt := len(distinctItemsOf(sources[id]))
		way := cnt >= 2 || legacy[id] || (cnt >= 1 && slices.Contains(l.Tags, "ruled")) || slices.Contains(l.Tags, "not-worth-doing")
		if l.Cause != "" {
			m := causeDefectRe.FindStringSubmatch(l.Cause)
			if m == nil {
				add(fmt.Sprintf(`%s: cause: must be "defect d<NNNN>": %s`, id, l.Cause))
			} else if !tree.Found[m[1]] {
				add(fmt.Sprintf("%s: cause: no item folder %s", id, m[1]))
			} else {
				way = true
			}
		}
		if l.Recurs != "" {
			if why := recursProblem(id, l.Recurs); why != "" {
				add(fmt.Sprintf("%s: recurs: %s", id, why))
			} else {
				way = true
			}
		}
		if !way {
			add(fmt.Sprintf("%s: staging: cited by %d item(s); it needs two items, cause: defect d<NNNN>, recurs: or a line in legacy-lessons.txt", id, cnt))
		}
		checkClean := strings.TrimSpace(strings.TrimSuffix(l.Check, "?"))
		titleClean := strings.TrimSpace(strings.TrimSuffix(l.Title, "?"))
		if strings.EqualFold(checkClean, titleClean) {
			add(fmt.Sprintf("%s: check repeats the title", id))
		}
		if len(tree.Folders) > 0 && len(strings.Fields(checkClean)) < 4 {
			add(fmt.Sprintf("%s: check is not concrete", id))
		}
		if tree.HasAreas && tree.Areas != nil {
			for _, tg := range l.Tags {
				if tg == "core" || tg == "mode" {
					add(fmt.Sprintf("%s: reserved tag %s", id, tg))
				}
			}
			if len(tree.Folders) > 0 {
				isCore := IsCore(*l, tree.Areas)
				hasListedArea := false
				for _, tg := range l.Tags {
					if len(tree.Areas.Areas[tg]) > 0 {
						hasListedArea = true
					} else if len(l.Paths) == 0 && !isCore && tg != "core" && tg != "mode" {
						add(fmt.Sprintf("%s: unlisted tag %s", id, tg))
					}
				}
				inMode := false
				for _, list := range tree.Areas.Exercised {
					if slices.Contains(list, l.Skill) {
						inMode = true
						break
					}
				}
				inSkillMap := len(tree.Areas.Skills[l.Skill]) > 0
				if len(l.Paths) == 0 && !isCore && !hasListedArea && !inMode && !inSkillMap {
					add(fmt.Sprintf("%s: unreachable by any selector", id))
				}
			}
		}
	}
	if tree.HasAreas && tree.Areas != nil {
		for _, p := range tree.Areas.Problems {
			add(p)
		}
	}

	for _, id := range guardutil.SortedKeys(tree.Notes) {
		skill, slug, ok := strings.Cut(id, "/")
		if !ok {
			continue
		}
		folder := FolderOf(tree, skill)
		if _, hasLesson := tree.Lessons[id]; !hasLesson {
			add(fmt.Sprintf("%s/lessons/%s/: notes with no lesson %s.md", folder, slug, slug))
			continue
		}
		for _, n := range tree.Notes[id] {
			if _, _, valid := NoteName(n.Name); !valid {
				add(fmt.Sprintf("%s/lessons/%s/%s: not a note file (a note is <YYYY-MM-DD>-<label>.md)", folder, slug, n.Name))
			} else if strings.TrimSpace(n.Text) == "" {
				add(fmt.Sprintf("%s/lessons/%s/%s: the note is empty", folder, slug, n.Name))
			}
		}
	}

	type lineProb struct{ stem, finding, text string }
	isDesignStep := func(name string) bool {
		return name != "" && slices.Contains(DesignSteps, canonSkill(name, tree.Skills))
	}

	for _, item := range tree.Items {
		checkEscapeItem(item, tree, add)
		stepProblems := make(map[string]map[string]bool)
		lineProblems := make([]lineProb, 0)
		boundSteps := make(map[string]map[string]FindingSteps)
		for _, stem := range guardutil.SortedKeys(item.Reviews) {
			text := item.Reviews[stem]
			stepProblems[stem] = make(map[string]bool)
			bound, bad := FindingStepsOf(text, tree.Skills)
			boundSteps[stem] = bound
			for _, p := range bad {
				finding := ""
				if m := findingPrefixRe.FindStringSubmatch(p); m != nil {
					finding = m[1]
				}
				stepProblems[stem][finding] = true
				lineProblems = append(lineProblems, lineProb{stem: stem, finding: finding, text: p})
			}
		}

		var entries []Entry
		if item.HasHarvest {
			var bad []string
			entries, bad = ParseHarvest(item.ID, item.Harvest)
			for _, p := range bad {
				add(p)
			}
		}

		phaseOf := make(map[string]string)
		for _, stem := range guardutil.SortedKeys(item.Reviews) {
			phaseOf[stem] = ReviewPhase(stem, item.Reviews[stem])
		}
		for _, e := range entries {
			if !e.HasNote {
				continue
			}
			if m := phaseNoteRe.FindStringSubmatch(e.Note); m != nil {
				stem, word := m[1], m[2]
				who := fmt.Sprintf("%s/harvest.md: note %s", item.ID, e.Note)
				if !stemFocusedRe.MatchString(stem) {
					add(who + ": a phase note names a focused review")
				} else if e.Erred != "zz-review" {
					add(who + ": a phase note is (erred zz-review)")
				} else if word != "design" && word != "build" {
					add(who + ": the phase is design or build")
				} else if _, ok := item.Reviews[stem]; !ok {
					add(fmt.Sprintf("%s: no %s.md in %s", who, stem, item.ID))
				} else if phaseOf[stem] != "none" {
					add(fmt.Sprintf("%s: %s.md already names its phase", who, stem))
				} else {
					phaseOf[stem] = word
				}
			}
		}
		for _, stem := range guardutil.SortedKeys(phaseOf) {
			if phaseOf[stem] == "none" {
				add(fmt.Sprintf("%s/%s.md: the heading must say (focused mode, design) or (focused mode, build)", item.ID, stem))
			}
		}

		waived := make(map[string]bool)
		for _, e := range entries {
			if !e.HasNote {
				continue
			}
			stem, finding, rest := NoteHead(e.Note)
			if stem != "" && finding != "" && strings.HasPrefix(rest, "step lines invalid") {
				who := fmt.Sprintf("%s/harvest.md: note %s", item.ID, e.Note)
				if e.Erred != "zz-review" {
					add(who + ": a waiver note is (erred zz-review)")
				} else if _, ok := item.Reviews[stem]; !ok {
					add(fmt.Sprintf("%s: no %s.md in %s", who, stem, item.ID))
				} else if !stepProblems[stem][finding] {
					add(fmt.Sprintf("%s: %s.md %s has no step-line problem to waive", who, stem, finding))
				} else {
					waived[stem+" "+finding] = true
				}
			}
		}
		for _, lp := range lineProblems {
			if !waived[lp.stem+" "+lp.finding] {
				add(fmt.Sprintf("%s/%s.md %s", item.ID, lp.stem, lp.text))
			}
		}

		findingDesign := make(map[string]bool)
		for stem, bmap := range boundSteps {
			for finding, b := range bmap {
				if isDesignStep(b.Erred) || isDesignStep(b.Upstream) {
					findingDesign[stem+" "+finding] = true
				}
			}
		}
		for _, e := range entries {
			if !e.HasNote && (isDesignStep(e.Erred) || isDesignStep(e.Upstream)) {
				findingDesign[e.Review+" "+e.Finding] = true
			}
		}

		for _, e := range entries {
			if e.EscapeKind != "" {
				checkEscapeEntry(item, e, tree, retired, add)
				continue
			}
			who := fmt.Sprintf("%s/harvest.md: %s %s", item.ID, e.Review, e.Finding)
			if e.HasNote {
				who = fmt.Sprintf("%s/harvest.md: note %s", item.ID, e.Note)
			}
			isQuestion := e.Review == "questions.md"
			noteStem, noteFinding, noteRest := NoteHead(e.Note)
			if e.HasNote && noteStem != "" && noteFinding != "" && !strings.HasPrefix(noteRest, "step lines invalid") {
				rev, ok := item.Reviews[noteStem]
				if !ok {
					add(fmt.Sprintf("%s: no %s.md in %s", who, noteStem, item.ID))
				} else if !slices.Contains(Findings(rev), noteFinding) {
					add(fmt.Sprintf("%s: %s.md has no %s", who, noteStem, noteFinding))
				}
			}
			if e.HasNote && e.Erred != "" && noteStem == "" {
				words := strings.Split(e.Note, " ")
				phaseNote := phaseNoteRe.MatchString(e.Note)
				tries := len(words) > 0 && strings.Contains(words[0], "review-")
				for _, w := range words {
					if findingTryRe.MatchString(w) {
						tries = true
					}
				}
				if tries && !phaseNote {
					add(who + ": a note about a finding starts <stem> F<n>, such as design-review-001 F1")
				}
			}
			if isQuestion && e.Erred == "" {
				add(who + ": questions.md entry must carry an (erred <phase>[, upstream <skill>]) group")
			}
			if e.Erred != "" {
				steps := stepsText(e.Erred, e.Upstream)
				both := []string{e.Erred}
				if e.Upstream != "" {
					both = append(both, e.Upstream)
				}
				for _, step := range both {
					if isQuestion && step == e.Erred && step == "host" {
						continue
					}
					if step != "none" && !tree.Skills[canonSkill(step, tree.Skills)] {
						add(fmt.Sprintf("%s: no skill %s (no %s/SKILL.md in any skills folder)", who, step, step))
					}
				}
				if isQuestion && e.Erred == "host" && len(e.Lessons) > 0 && e.Upstream == "" {
					add(fmt.Sprintf("%s: erred host names no lesson", who))
				}
				erredNow := canonSkill(e.Erred, tree.Skills)
				upNow := ""
				if e.Upstream != "" {
					upNow = canonSkill(e.Upstream, tree.Skills)
				}
				designStep := slices.Contains(DesignSteps, erredNow) || (upNow != "" && slices.Contains(DesignSteps, upNow))
				headStem, headFinding := e.Review, e.Finding
				if e.HasNote {
					headStem, headFinding = noteStem, noteFinding
				}
				headPhase, hasHeadPhase := "", false
				if headStem != "" {
					headPhase, hasHeadPhase = phaseOf[headStem]
				}
				designFinding := headStem != "" && headFinding != "" && findingDesign[headStem+" "+headFinding]
				designReview := hasHeadPhase && (headPhase != "build" || designFinding) && e.Erred != "none"
				why := "it answers a finding whose lines or entry name a design step"
				if designStep {
					why = "the line names a design step"
				} else if headPhase != "build" {
					why = "it answers a design review finding"
				}
				for _, rawLid := range e.Lessons {
					lid := skills.MovedID(rawLid)
					skill := lid
					if sl := strings.IndexByte(lid, '/'); sl >= 0 {
						skill = lid[:sl]
					}
					if isQuestion && e.Erred == "host" && skill == "host" {
						add(fmt.Sprintf("%s: erred host names no lesson", who))
						continue
					}
					if isQuestion && e.Erred == "host" && e.Upstream == "" {
						continue
					}
					if skill != erredNow && skill != upNow {
						add(fmt.Sprintf("%s: lesson %s is filed under %s, which the line does not name (%s)", who, lid, skill, steps))
					}
					if txt, ok := tree.Lessons[lid]; ok {
						parsed, pErr := Parse(lid, txt)
						ownMistake := erredNow == "zz-review" && skill == "zz-review"
						if (designStep || (designReview && !ownMistake)) && pErr == "" && parsed != nil && parsed.When == "build" {
							add(fmt.Sprintf("%s: lesson %s is when: build, but %s (%s): a mistake design made or should have caught reaches design (when: design or both)", who, lid, why, steps))
						}
					}
				}
			}
			if e.HasNote || isQuestion {
				for _, lid := range e.Lessons {
					if _, exists := tree.Lessons[skills.MovedID(lid)]; !exists && !retired(who, item.ID, lid) {
						add(fmt.Sprintf("%s: no lesson %s", who, lid))
					}
				}
				continue
			}
			rev, hasRev := item.Reviews[e.Review]
			if !hasRev {
				add(fmt.Sprintf("%s: no %s.md in %s", who, e.Review, item.ID))
				continue
			}
			if !slices.Contains(Findings(rev), e.Finding) {
				add(fmt.Sprintf("%s: %s.md has no %s", who, e.Review, e.Finding))
			}
			if said, ok := boundSteps[e.Review][e.Finding]; ok {
				upText := said.Upstream
				if upText == "" {
					upText = "none"
				}
				if e.Erred == "" {
					add(fmt.Sprintf("%s: %s.md %s gives Erred: %s, Upstream: %s: the entry copies them as its (erred …) group", who, e.Review, e.Finding, said.Erred, upText))
				} else {
					entryUp := ""
					if e.Upstream != "" {
						entryUp = canonSkill(e.Upstream, tree.Skills)
					}
					if canonSkill(e.Erred, tree.Skills) != said.Erred || entryUp != said.Upstream {
						add(fmt.Sprintf("%s: the line says (%s) but %s.md %s says Erred: %s, Upstream: %s", who, stepsText(e.Erred, e.Upstream), e.Review, e.Finding, said.Erred, upText))
					}
				}
			}
			for _, lid := range e.Lessons {
				if _, exists := tree.Lessons[skills.MovedID(lid)]; !exists && !retired(who, item.ID, lid) {
					add(fmt.Sprintf("%s: no lesson %s", who, lid))
				}
			}
		}
	}

	sort.Strings(problems)
	return problems
}

func sourceCount(l Lesson, sources map[string][]string) int {
	n := len(sources[l.ID])
	if l.From != "" {
		n++
	}
	return n
}

var ruledStopWords = map[string]bool{
	"the": true, "and": true, "for": true, "with": true, "that": true, "this": true,
	"from": true, "are": true, "was": true, "were": true, "have": true, "has": true,
	"had": true, "not": true, "but": true, "what": true, "when": true, "where": true,
	"which": true, "will": true, "would": true, "should": true, "could": true, "into": true,
	"onto": true, "about": true, "over": true, "under": true, "been": true, "being": true,
	"did": true, "does": true, "can": true, "may": true, "might": true,
}

var ruledWordRe = regexp.MustCompile(`[a-z0-9]+`)

func ruledWords(text string) map[string]bool {
	out := make(map[string]bool)
	for _, w := range ruledWordRe.FindAllString(strings.ToLower(text), -1) {
		if len(w) >= 3 && !ruledStopWords[w] {
			out[w] = true
		}
	}
	return out
}

// MatchRuled returns up to limit lessons tagged "ruled" sharing at least one meaningful word with queryText.
func MatchRuled(all []Lesson, sources map[string][]string, queryText string, limit int) []Lesson {
	qWords := ruledWords(queryText)
	if len(qWords) == 0 {
		return nil
	}
	type scored struct {
		lesson  Lesson
		overlap int
		srcs    int
	}
	var hits []scored
	for _, l := range all {
		if !slices.Contains(l.Tags, "ruled") {
			continue
		}
		lWords := ruledWords(l.Title + " " + l.Check + " " + l.Body)
		overlap := 0
		for w := range qWords {
			if lWords[w] {
				overlap++
			}
		}
		if overlap == 0 {
			continue
		}
		hits = append(hits, scored{
			lesson:  l,
			overlap: overlap,
			srcs:    len(distinctItemsOf(sources[l.ID])),
		})
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].overlap != hits[j].overlap {
			return hits[i].overlap > hits[j].overlap
		}
		if hits[i].srcs != hits[j].srcs {
			return hits[i].srcs > hits[j].srcs
		}
		return hits[i].lesson.ID < hits[j].lesson.ID
	})
	if limit > 0 && len(hits) > limit {
		hits = hits[:limit]
	}
	out := make([]Lesson, 0, len(hits))
	for _, h := range hits {
		out = append(out, h.lesson)
	}
	return out
}

// loadSkillLessons loads and parses only skill lesson markdown files under root without scanning .trackers/.
func loadSkillLessons(root string) ([]Lesson, error) {
	reg, err := projects.Load(root)
	if err != nil {
		return nil, fmt.Errorf("lessons: %s", err.Error())
	}
	type baseEntry struct{ path string }
	bases := make([]baseEntry, 0)
	for _, f := range skills.Folders(reg) {
		if guardutil.IsDir(filepath.Join(root, filepath.FromSlash(f.Path))) {
			bases = append(bases, baseEntry{path: f.Path})
		}
	}
	if len(bases) == 0 {
		bases = []baseEntry{{path: LegacySkills}}
	}
	seenFolders := make(map[string]bool)
	all := make([]Lesson, 0)
	for _, b := range bases {
		for _, sk := range sortedSubDirs(filepath.Join(root, filepath.FromSlash(b.path))) {
			if seenFolders[sk] {
				continue
			}
			seenFolders[sk] = true
			lDir := filepath.Join(root, filepath.FromSlash(b.path+"/"+sk), "lessons")
			if !guardutil.IsDir(lDir) {
				continue
			}
			entries, rerr := os.ReadDir(lDir)
			if rerr != nil {
				continue
			}
			names := make([]string, 0, len(entries))
			for _, e := range entries {
				names = append(names, e.Name())
			}
			sort.Strings(names)
			for _, name := range names {
				if strings.HasPrefix(name, ".") {
					continue
				}
				slug, ok := strings.CutSuffix(name, ".md")
				if !ok || slug == "" {
					continue
				}
				full := filepath.Join(lDir, name)
				if !guardutil.IsFile(full) {
					continue
				}
				raw, ferr := os.ReadFile(full)
				if ferr != nil {
					continue
				}
				if l, prob := Parse(sk+"/"+slug, string(raw)); prob == "" && l != nil {
					all = append(all, *l)
				}
			}
		}
	}
	return all, nil
}

// LoadRuled loads all parsed lessons and their harvest sources under root once.
// When no lesson carries tag "ruled", it returns immediately without scanning .trackers/.
func LoadRuled(root string) ([]Lesson, map[string][]string, error) {
	quick, err := loadSkillLessons(root)
	if err != nil {
		return nil, nil, err
	}
	hasRuled := false
	for _, l := range quick {
		if slices.Contains(l.Tags, "ruled") {
			hasRuled = true
			break
		}
	}
	if !hasRuled {
		return quick, map[string][]string{}, nil
	}
	tree, err := Load(root)
	if err != nil {
		return nil, nil, err
	}
	all := make([]Lesson, 0, len(tree.Lessons))
	for id, text := range tree.Lessons {
		l, prob := Parse(id, text)
		if prob != "" || l == nil {
			continue
		}
		all = append(all, *l)
	}
	return all, Sources(tree.Items), nil
}

// MatchingRuled loads lessons under root and returns up to limit "ruled" lessons matching queryText.
func MatchingRuled(root, queryText string, limit int) ([]Lesson, error) {
	if strings.TrimSpace(queryText) == "" {
		return nil, nil
	}
	all, sources, err := LoadRuled(root)
	if err != nil {
		return nil, err
	}
	return MatchRuled(all, sources, queryText, limit), nil
}

// Select filters and sorts lessons matching q by descending source count then ID.
func Select(all []Lesson, sources map[string][]string, q Query) []Lesson {
	out := make([]Lesson, 0)
	for _, l := range all {
		if len(q.Skills) > 0 && !slices.Contains(q.Skills, l.Skill) {
			continue
		}
		if q.When != "" && l.When != "both" && l.When != q.When {
			continue
		}
		keep := true
		for _, tag := range q.Tags {
			if !slices.Contains(l.Tags, tag) {
				keep = false
			}
		}
		hay := strings.ToLower(strings.Join([]string{l.ID, l.Title, strings.Join(l.Tags, " "), l.Check, l.Body}, "\n"))
		for _, w := range q.Words {
			isID := false
			for _, other := range all {
				if other.ID == w {
					isID = true
					break
				}
			}
			if (isID && w != l.ID) || (!isID && !strings.Contains(hay, strings.ToLower(w))) {
				keep = false
			}
		}
		if keep {
			out = append(out, l)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		ca, cb := sourceCount(out[i], sources), sourceCount(out[j], sources)
		if ca != cb {
			return ca > cb
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// Index formats the one-line-per-lesson summary index for chosen lessons.
func Index(chosen []Lesson, sources map[string][]string) string {
	if len(chosen) == 0 {
		return "(none)\n"
	}
	var b strings.Builder
	for _, l := range chosen {
		n := sourceCount(l, sources)
		word := "sources"
		if n == 1 {
			word = "source"
		}
		fmt.Fprintf(&b, "- %s (%s, %d %s): %s\n", l.ID, l.When, n, word, l.Check)
	}
	return b.String()
}

// FolderOf returns a skill's real folder path in tree, or its legacy .claude/skills path.
func FolderOf(tree Tree, skill string) string {
	if f, ok := tree.Folders[skill]; ok && f != "" {
		return f
	}
	return LegacySkills + "/" + skill
}

func sortedSubDirs(path string) []string {
	if !guardutil.IsDir(path) {
		return nil
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil
	}
	out := make([]string, 0)
	for _, e := range entries {
		if guardutil.IsDir(filepath.Join(path, e.Name())) {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out
}

// LoadTree reads every skill, lesson, review, harvest.md, graduated.tsv, and legacy-lessons.txt under root.
func LoadTree(root string) (Tree, error) {
	return Load(root)
}

var lessonDayRe = regexp.MustCompile(`^(\d{4})-(\d{2})-(\d{2})$`)

func daysFromCivil(y, m, d int) int {
	yy := y
	if m <= 2 {
		yy--
	}
	era := yy / 400
	if yy < 0 && yy%400 != 0 {
		era--
	}
	yoe := yy - era*400
	moy := m + 9
	if m > 2 {
		moy = m - 3
	}
	doy := (153*moy+2)/5 + d - 1
	doe := yoe*365 + yoe/4 - yoe/100 + doy
	return era*146097 + doe - 719468
}

// Day converts a YYYY-MM-DD calendar date to days since 1970-01-01, matching lessons.day.
func Day(date string) (int, bool) {
	m := lessonDayRe.FindStringSubmatch(date)
	if m == nil {
		return 0, false
	}
	y, _ := strconv.Atoi(m[1])
	mo, _ := strconv.Atoi(m[2])
	dd, _ := strconv.Atoi(m[3])
	if mo < 1 || mo > 12 || dd < 1 || dd > 31 {
		return 0, false
	}
	return daysFromCivil(y, mo, dd), true
}

// TagCounts counts harvested review findings and distinct items per lesson tag, sorted most findings then tag order.
func TagCounts(all []Lesson, items []Item) []TagCount {
	tagsOf := make(map[string][]string, len(all))
	for _, l := range all {
		tagsOf[l.ID] = l.Tags
	}
	sortedItems := make([]Item, len(items))
	copy(sortedItems, items)
	sort.Slice(sortedItems, func(i, j int) bool { return sortedItems[i].ID < sortedItems[j].ID })

	findings := make(map[string]int)
	seen := make(map[string]map[string]bool)
	for _, item := range sortedItems {
		if !item.HasHarvest {
			continue
		}
		entries, _ := ParseHarvest(item.ID, item.Harvest)
		for _, e := range entries {
			if e.HasNote {
				continue
			}
			hit := make(map[string]bool)
			for _, lid := range e.Lessons {
				for _, tag := range tagsOf[lid] {
					hit[tag] = true
				}
			}
			for tag := range hit {
				findings[tag]++
				if seen[tag] == nil {
					seen[tag] = make(map[string]bool)
				}
				seen[tag][item.ID] = true
			}
		}
	}
	out := make([]TagCount, 0, len(findings))
	for tag, n := range findings {
		out = append(out, TagCount{Tag: tag, Findings: n, Items: len(seen[tag])})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Findings != out[j].Findings {
			return out[i].Findings > out[j].Findings
		}
		return out[i].Tag < out[j].Tag
	})
	return out
}

// RoundsSplit splits dated rafts with design rounds into before and after cutoff (with nil cutoff putting all in before).
func RoundsSplit(rafts []RaftRounds, cutoff *int) (before, after Split) {
	for _, r := range rafts {
		if r.Start == nil || r.Rounds == 0 {
			continue
		}
		if cutoff != nil && *r.Start >= *cutoff {
			after.Rafts++
			after.Rounds += r.Rounds
		} else {
			before.Rafts++
			before.Rounds += r.Rounds
		}
	}
	if before.Rafts > 0 {
		before.Mean = float64(before.Rounds) / float64(before.Rafts)
	}
	if after.Rafts > 0 {
		after.Mean = float64(after.Rounds) / float64(after.Rafts)
	}
	return before, after
}

// Load reads every skill, lesson, review, harvest.md, graduated.tsv, and legacy-lessons.txt under root.
func Load(root string) (Tree, error) {
	reg, err := projects.Load(root)
	if err != nil {
		return Tree{}, fmt.Errorf("lessons: %s", err.Error())
	}
	tree := Tree{
		Lessons:  make(map[string]string),
		Notes:    make(map[string][]Note),
		Found:    make(map[string]bool),
		Skills:   make(map[string]bool),
		Folders:  make(map[string]string),
		Owners:   make(map[string]string),
		Items:    make([]Item, 0),
		Problems: make([]string, 0),
	}

	type baseEntry struct{ path, project string }
	bases := make([]baseEntry, 0)
	for _, f := range skills.Folders(reg) {
		if guardutil.IsDir(filepath.Join(root, filepath.FromSlash(f.Path))) {
			bases = append(bases, baseEntry{path: f.Path, project: f.Project})
		}
	}
	if len(bases) == 0 {
		bases = []baseEntry{{path: LegacySkills, project: ""}}
	}
	for _, b := range bases {
		for _, sk := range sortedSubDirs(filepath.Join(root, filepath.FromSlash(b.path))) {
			rel := b.path + "/" + sk
			if prev, exists := tree.Folders[sk]; exists {
				tree.Problems = append(tree.Problems, fmt.Sprintf("skill %s is in two folders: %s and %s", sk, prev, rel))
				continue
			}
			if guardutil.IsFile(filepath.Join(root, filepath.FromSlash(rel), "SKILL.md")) {
				tree.Skills[sk] = true
			}
			tree.Folders[sk] = rel
			if b.project != "" {
				tree.Owners[sk] = b.project
			}
			lDir := filepath.Join(root, filepath.FromSlash(rel), "lessons")
			if guardutil.IsDir(lDir) {
				entries, rerr := os.ReadDir(lDir)
				if rerr == nil {
					names := make([]string, 0, len(entries))
					for _, e := range entries {
						names = append(names, e.Name())
					}
					sort.Strings(names)
					for _, name := range names {
						if strings.HasPrefix(name, ".") {
							continue
						}
						full := filepath.Join(lDir, name)
						if slug, ok := strings.CutSuffix(name, ".md"); ok && slug != "" && guardutil.IsFile(full) {
							if raw, ferr := os.ReadFile(full); ferr == nil {
								tree.Lessons[sk+"/"+slug] = string(raw)
							}
						} else if guardutil.IsDir(full) {
							noteID := sk + "/" + name
							notes := make([]Note, 0)
							nEntries, nerr := os.ReadDir(full)
							if nerr == nil {
								nNames := make([]string, 0, len(nEntries))
								for _, ne := range nEntries {
									nNames = append(nNames, ne.Name())
								}
								sort.Strings(nNames)
								for _, nName := range nNames {
									if strings.HasPrefix(nName, ".") {
										continue
									}
									nFull := filepath.Join(full, nName)
									if guardutil.IsFile(nFull) {
										if raw, ferr := os.ReadFile(nFull); ferr == nil {
											notes = append(notes, Note{Name: nName, Text: string(raw)})
										}
									} else {
										tree.Problems = append(tree.Problems, fmt.Sprintf("%s/lessons/%s/%s: not a note file", rel, name, nName))
									}
								}
							}
							tree.Notes[noteID] = notes
						} else {
							tree.Problems = append(tree.Problems, fmt.Sprintf("%s/lessons/%s: not a lesson file", rel, name))
						}
					}
				}
			}
		}
	}

	needActiveLookup := false
	for _, top := range reg.Roots() {
		for _, kind := range []string{"issues", "rafts"} {
			for _, state := range []string{"", "/active", "/done", "/retired"} {
				parent := filepath.Join(root, filepath.FromSlash(top+"/"+kind+state))
				for _, id := range sortedSubDirs(parent) {
					if !itemIDRe.MatchString(id) {
						continue
					}
					tree.Found[id] = true
					itemDir := filepath.Join(parent, id)
					item, any := ItemAt(id, itemDir)
					switch state {
					case "/active":
						item.State = "active"
					case "/done":
						item.State = "done"
					case "/retired":
						item.State = "retired"
					default:
						item.State = "backlog"
					}
					if item.State == "backlog" && item.ApprovalCount > 0 && item.ApprovalErr == "" {
						if pend, perr := PendingRedesignAt(item, itemDir); perr == nil && pend > 0 {
							item.PendingRedesign = pend
							any = true
						}
					}
					if any {
						if len(item.ChangedApprovals) > 0 {
							needActiveLookup = true
						}
						tree.Items = append(tree.Items, item)
					}
				}
			}
		}
	}
	if needActiveLookup {
		firstActive, gitOK := firstActiveTimes(root, reg.Roots())
		for i := range tree.Items {
			populateRedesignFound(&tree.Items[i], firstActive, gitOK)
		}
	}
	sort.Slice(tree.Items, func(i, j int) bool { return tree.Items[i].ID < tree.Items[j].ID })

	if lp := filepath.Join(root, filepath.FromSlash(LedgerPath)); guardutil.IsFile(lp) {
		if raw, rerr := os.ReadFile(lp); rerr == nil {
			tree.Ledger = string(raw)
		}
	}
	if lgp := filepath.Join(root, filepath.FromSlash(LegacyPath)); guardutil.IsFile(lgp) {
		if raw, rerr := os.ReadFile(lgp); rerr == nil {
			tree.Legacy = string(raw)
		}
	}
	if ap := filepath.Join(root, filepath.FromSlash(lessonareas.File)); guardutil.IsFile(ap) {
		if raw, rerr := os.ReadFile(ap); rerr == nil {
			tree.HasAreas = true
			tree.AreasRaw = string(raw)
			tbl := lessonareas.Parse(tree.AreasRaw)
			tree.Areas = &tbl
		}
	}
	return tree, nil
}

// Run executes `./zn lessons` and returns its exit code (0 ok, 1 check/gap failure, 2 usage error).
func Run(ctx context.Context, pos []string, flagOpts map[string][]string, opts query.Options) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	dir := opts.Dir
	if dir == "" {
		dir = "."
	}
	stdout := opts.Stdout
	if stdout == nil {
		stdout = os.Stdout
	}
	stderr := opts.Stderr
	if stderr == nil {
		stderr = os.Stderr
	}
	usage := func(why string) int {
		fmt.Fprintf(stderr, "%s\n%s\n", why, lessonsUsage)
		return 2
	}

	known := map[string]bool{
		"--skill": true, "--when": true, "--tag": true, "--full": true,
		"--tags": true, "--check": true, "--graduate": true, "--stats": true,
		"--uncovered": true, "--escapes": true, "--unattributed": true, "--check-review": true,
		"--for": true, "--diff": true, "--paths": true, "--mode": true, "--limit": true,
		"--stale": true, "--rounds": true,
		"--approval": true,
	}
	optCount := 0
	for _, k := range guardutil.SortedKeys(flagOpts) {
		if !known[k] {
			return usage("unknown option " + k)
		}
		for _, v := range flagOpts[k] {
			if v == "" {
				return usage(k + " needs a value")
			}
		}
		optCount++
	}
	if len(flagOpts["--approval"]) > 0 {
		for k := range flagOpts {
			if k != "--approval" && k != "--limit" {
				return usage("--approval takes no other option except --limit")
			}
		}
		return runApproval(ctx, pos, flagOpts, opts, dir, stdout, stderr)
	}
	modes := 0
	for _, k := range []string{"--tags", "--check", "--graduate", "--stats", "--uncovered", "--escapes", "--unattributed", "--check-review", "--stale", "--rounds"} {
		if len(flagOpts[k]) > 0 {
			modes++
		}
	}
	if modes > 0 && (optCount > 1 || (len(flagOpts["--uncovered"]) == 0 && len(flagOpts["--escapes"]) == 0 && len(flagOpts["--unattributed"]) == 0 && len(pos) > 0)) {
		return usage("--tags, --check, --graduate, --stats, --stale, --rounds, --check-review, --uncovered, --escapes and --unattributed take no other option")
	}
	when := ""
	if vals := flagOpts["--when"]; len(vals) > 0 {
		when = vals[0]
		if len(vals) > 1 || (when != "design" && when != "build") {
			return usage("--when is design or build")
		}
	}
	reviewMode := ""
	if vals := flagOpts["--mode"]; len(vals) > 0 {
		reviewMode = vals[0]
		if len(vals) > 1 || (reviewMode != "design" && reviewMode != "raft" && reviewMode != "final") {
			return usage("--mode is design, raft or final")
		}
	}
	limitValue := DefaultBM25Limit
	if vals := flagOpts["--limit"]; len(vals) > 0 {
		if len(flagOpts["--for"]) == 0 {
			return usage("--limit requires --for <id> or --approval")
		}
		if len(vals) > 1 {
			return usage("--limit may be specified at most once")
		}
		rawLimit := vals[0]
		allDigits := len(rawLimit) > 0
		for i := 0; i < len(rawLimit); i++ {
			if rawLimit[i] < '0' || rawLimit[i] > '9' {
				allDigits = false
				break
			}
		}
		if !allDigits {
			return usage("--limit must be a non-negative integer")
		}
		parsed, perr := strconv.Atoi(rawLimit)
		if perr != nil || parsed < 0 {
			return usage("--limit must be a non-negative integer")
		}
		limitValue = parsed
	}

	harvestFlag := ""
	switch {
	case len(flagOpts["--check"]) > 0:
		harvestFlag = "--check"
	case len(flagOpts["--uncovered"]) > 0:
		harvestFlag = "--uncovered"
	case len(flagOpts["--escapes"]) > 0:
		harvestFlag = "--escapes"
	case len(flagOpts["--unattributed"]) > 0:
		harvestFlag = "--unattributed"
	case len(flagOpts["--stale"]) > 0:
		harvestFlag = "--stale"
	}
	if harvestFlag != "" && cli.EnvLookup(opts.Env, "ZN_LESSONS_HARVEST") == "" {
		origGate, gateWarn := host.ReadOriginSettings(ctx, dir, opts.Env)
		if gateWarn != "" {
			fmt.Fprintf(stderr, "%s\n", gateWarn)
		}
		if origGate.LessonsHarvest == host.SwitchSuspended {
			fmt.Fprintf(stdout, "SKIP harvest (%s): lessons harvest is suspended (origin/main:z-nile/settings.toml)\n", harvestFlag)
			return 0
		}
	}

	if len(flagOpts["--stats"]) > 0 {
		facts, statsSources, defects, areas, serr := loadCommittedStats(ctx, dir, opts.Env)
		if serr != nil {
			fmt.Fprintf(stderr, "tracker lessons: %s\n", serr.Error())
			return 1
		}
		rows := ComputeEffectiveness(facts, statsSources, defects, areas)
		fmt.Fprint(stdout, RenderEffectiveness(rows))
		return 0
	}

	tree, err := Load(dir)
	if err != nil {
		fmt.Fprintf(stderr, "tracker lessons: %s\n", err.Error())
		return 1
	}
	sources := Sources(tree.Items)

	if len(flagOpts["--stale"]) > 0 {
		probs := checkStaleSources(ctx, dir, tree, stderr)
		if len(probs) > 0 {
			fmt.Fprintln(stdout, strings.Join(probs, "\n"))
			return 1
		}
		fmt.Fprintln(stdout, "lessons: no stale sources")
		return 0
	}

	if vals := flagOpts["--rounds"]; len(vals) > 0 {
		if len(vals) != 1 {
			return usage("--rounds takes one item id")
		}
		res, rerr := CheckRounds(dir, vals[0], tree)
		if rerr != nil {
			fmt.Fprintf(stderr, "rounds: %s\n", rerr.Error())
			return 1
		}
		fmt.Fprintf(stdout, "rounds: %s design %d/%d, final %d/%d\n", res.ID, res.DesignCount, res.DesignMax, res.FinalCount, res.FinalMax)
		failed := false
		if res.DesignMissing {
			fmt.Fprintf(stdout, "rounds: %s design reached max (%d) without a prompt-failure note\n", res.ID, res.DesignMax)
			failed = true
		}
		if res.FinalMissing {
			fmt.Fprintf(stdout, "rounds: %s final reached max (%d) without a prompt-failure note\n", res.ID, res.FinalMax)
			failed = true
		}
		if failed {
			return 1
		}
		return 0
	}

	if len(flagOpts["--check"]) > 0 {
		tp := opts.TermProfile()
		probs := Check(tree)
		if len(probs) > 0 {
			if tp.Layout {
				for _, pr := range probs {
					fmt.Fprintln(stdout, tp.BrightRed(pr))
				}
			} else {
				fmt.Fprintln(stdout, strings.Join(probs, "\n"))
			}
			return 1
		}
		entryCount := 0
		for _, item := range tree.Items {
			if item.HasHarvest {
				e, _ := ParseHarvest(item.ID, item.Harvest)
				entryCount += len(e)
			}
		}
		line := fmt.Sprintf("lessons: %d lessons, %d harvest entries, ok", len(tree.Lessons), entryCount)
		if tp.Layout {
			fmt.Fprintf(stdout, "%s %s\n", tp.Bold("lessons:"), tp.Green(fmt.Sprintf("%d lessons, %d harvest entries, ok", len(tree.Lessons), entryCount)))
		} else {
			fmt.Fprintln(stdout, line)
		}
		return 0
	}

	if vals := flagOpts["--check-review"]; len(vals) > 0 {
		tp := opts.TermProfile()
		p := vals[0]
		abs := p
		if !filepath.IsAbs(p) {
			abs = filepath.Join(dir, filepath.FromSlash(p))
		}
		if !guardutil.IsFile(abs) {
			return usage(p + ": no such file")
		}
		base := filepath.Base(p)
		stem := strings.TrimSuffix(base, ".md")
		if stem == base {
			stem = ""
		}
		raw, rerr := os.ReadFile(abs)
		if rerr != nil {
			fmt.Fprintf(stderr, "tracker lessons: %s\n", rerr.Error())
			return 1
		}
		out := make([]string, 0)
		for _, prob := range CheckNewReview(stem, string(raw), tree.Skills) {
			out = append(out, p+" "+prob)
		}
		if len(out) > 0 {
			if tp.Layout {
				for _, pr := range out {
					fmt.Fprintln(stdout, tp.BrightRed(pr))
				}
			} else {
				fmt.Fprintln(stdout, strings.Join(out, "\n"))
			}
			return 1
		}
		if tp.Layout {
			fmt.Fprintf(stdout, "%s %s\n", p, tp.Green("step lines ok"))
		} else {
			fmt.Fprintf(stdout, "%s: step lines ok\n", p)
		}
		return 0
	}

	if len(flagOpts["--uncovered"]) > 0 || len(flagOpts["--escapes"]) > 0 || len(flagOpts["--unattributed"]) > 0 {
		tp := opts.TermProfile()
		items := tree.Items
		if len(pos) > 0 {
			items = make([]Item, 0)
			for _, id := range pos {
				if staged, ok, serr := stagedItem(ctx, dir, opts.Env, id); serr != nil {
					return usage(serr.Error())
				} else if ok {
					items = append(items, staged) // f0618: a staged item is read from its stage
					continue
				}
				found := false
				for _, item := range tree.Items {
					if item.ID == id {
						items = append(items, item)
						found = true
					}
				}
				if !found && tree.Found[id] {
					if len(flagOpts["--escapes"]) == 0 {
						if tp.Layout {
							fmt.Fprintln(stdout, tp.Dim(id+": no reviews"))
						} else {
							fmt.Fprintf(stdout, "%s: no reviews\n", id)
						}
					}
				} else if !found {
					return usage(id + ": no such item")
				}
			}
		}
		var gaps []string
		switch {
		case len(flagOpts["--uncovered"]) > 0:
			gaps = append(Uncovered(items), UncoveredEscapes(items)...)
			gaps = append(gaps, checkStaleSources(ctx, dir, tree, stderr)...)
		case len(flagOpts["--escapes"]) > 0:
			gaps = UncoveredEscapes(items)
		default:
			gaps = Unattributed(items)
		}
		if len(gaps) > 0 {
			if tp.Layout {
				for _, g := range gaps {
					fmt.Fprintln(stdout, tp.BrightRed(g))
				}
			} else {
				fmt.Fprintln(stdout, strings.Join(gaps, "\n"))
			}
			return 1
		}
		switch {
		case len(flagOpts["--uncovered"]) > 0:
			if tp.Layout {
				fmt.Fprintln(stdout, tp.Green("harvest: every finding is covered"))
			} else {
				fmt.Fprintln(stdout, "harvest: every finding is covered")
			}
		case len(flagOpts["--escapes"]) > 0:
			if tp.Layout {
				fmt.Fprintln(stdout, tp.Green("harvest: every escape is covered"))
			} else {
				fmt.Fprintln(stdout, "harvest: every escape is covered")
			}
		default:
			if tp.Layout {
				fmt.Fprintln(stdout, tp.Green("harvest: every entry names its step"))
			} else {
				fmt.Fprintln(stdout, "harvest: every entry names its step")
			}
		}
		return 0
	}

	all := make([]Lesson, 0, len(tree.Lessons))
	for _, id := range guardutil.SortedKeys(tree.Lessons) {
		txt, _ := Text(tree, id)
		l, errMsg := Parse(id, txt)
		if l != nil {
			all = append(all, *l)
		} else {
			fmt.Fprintf(stderr, "warning: %s\n", errMsg)
		}
	}

	tp := opts.TermProfile()
	if len(flagOpts["--graduate"]) > 0 {
		rows := GraduateList(all, sources, GraduateItems)
		if len(rows) == 0 {
			fmt.Fprintln(stdout, "(none)")
			return 0
		}
		if tp.Layout {
			fmt.Fprintln(stdout, tp.Accent("graduation candidates"))
			fmt.Fprintln(stdout, tp.Rule(tp.Width))
			for _, row := range rows {
				abs := filepath.Join(dir, filepath.FromSlash(FolderOf(tree, row.Lesson.Skill)+"/lessons/"+row.Lesson.Slug+".md"))
				idLink := tp.Hyperlink(termstyle.FileURL(abs), tp.Bold(row.Lesson.ID))
				fmt.Fprintf(stdout, "- %s (%s, %s): %s\n", idLink, tp.StateStyle(row.Lesson.When), tp.Dim(fmt.Sprintf("%d items", row.Items)), row.Lesson.Check)
			}
			return 0
		}
		for _, row := range rows {
			fmt.Fprintf(stdout, "- %s (%s, %d items): %s\n", row.Lesson.ID, row.Lesson.When, row.Items, row.Lesson.Check)
		}
		return 0
	}

	if len(flagOpts["--tags"]) > 0 {
		counts := make(map[string]int)
		for _, l := range all {
			for _, tag := range l.Tags {
				counts[tag]++
			}
		}
		tags := guardutil.SortedKeys(counts)
		sort.Slice(tags, func(i, j int) bool {
			if counts[tags[i]] != counts[tags[j]] {
				return counts[tags[i]] > counts[tags[j]]
			}
			return tags[i] < tags[j]
		})
		if tp.Layout && len(tags) > 0 {
			maxCount := counts[tags[0]]
			maxTag := 3
			for _, tag := range tags {
				if len(tag) > maxTag {
					maxTag = len(tag)
				}
			}
			for _, tag := range tags {
				fmt.Fprintf(stdout, "%s  %s  %s\n", termstyle.PadRight(tp.Bold(tag), maxTag), termstyle.PadLeft(fmt.Sprintf("%d", counts[tag]), 3), tp.Bar(counts[tag], maxCount, 12))
			}
			return 0
		}
		for _, tag := range tags {
			fmt.Fprintf(stdout, "%s %d\n", tag, counts[tag])
		}
		return 0
	}

	var effAreas *lessonareas.Table
	hasFilter := len(flagOpts["--for"]) > 0 || len(flagOpts["--diff"]) > 0 || len(flagOpts["--paths"]) > 0 || reviewMode != ""
	if hasFilter && !tree.HasAreas {
		fmt.Fprintf(stderr, "lessons: missing %s\n", lessonareas.File)
		return 1
	}
	if hasFilter && tree.HasAreas {
		eff, _ := loadEffectiveAreas(ctx, dir, tree, stderr)
		if len(eff.Problems) > 0 {
			fmt.Fprintln(stderr, strings.Join(eff.Problems, "\n"))
			return 1
		}
		effAreas = eff
	}

	var qPaths []string
	var forDocs []string
	forID := ""
	forProject := ""
	if vals := flagOpts["--for"]; len(vals) > 0 {
		if len(vals) != 1 {
			return usage("--for takes one item id")
		}
		forID = vals[0]
		reg, _ := projects.Load(dir)
		paths, proj, docs, ok := resolveForTarget(dir, forID, &reg, effAreas, stderr)
		if !ok {
			return 1
		}
		forProject = proj
		forDocs = docs
		for _, p := range paths {
			if !slices.Contains(qPaths, p) {
				qPaths = append(qPaths, p)
			}
		}
	}
	if len(flagOpts["--diff"]) > 0 {
		diffOut, _, derr := gitx.Run(ctx, dir, nil, "diff", "--name-only", "origin/main...HEAD")
		if derr != nil {
			fmt.Fprintf(stderr, "warning: git diff origin/main...HEAD failed: %s\n", derr.Error())
		} else {
			for _, line := range strings.Split(diffOut, "\n") {
				p := strings.TrimSpace(line)
				if p != "" && !slices.Contains(qPaths, p) {
					qPaths = append(qPaths, p)
				}
			}
		}
	}
	for _, p := range flagOpts["--paths"] {
		p = strings.TrimSpace(p)
		if p != "" && !slices.Contains(qPaths, p) {
			qPaths = append(qPaths, p)
		}
	}
	var exercised []string
	if reviewMode != "" && effAreas != nil {
		exercised = effAreas.Exercised[reviewMode]
	}

	pool := all
	if forID != "" && forProject != "" && len(qPaths) > 0 {
		pool = make([]Lesson, 0, len(all))
		for _, l := range all {
			owner := tree.Owners[l.Skill]
			if owner == "" || owner == "z-nile" || owner == forProject {
				pool = append(pool, l)
			}
		}
	}
	chosen := SelectWithAreas(pool, sources, Query{
		Skills:    flagOpts["--skill"],
		When:      when,
		Tags:      flagOpts["--tag"],
		Words:     pos,
		Paths:     qPaths,
		Exercised: exercised,
	}, tree.Folders, effAreas)
	if forID != "" {
		queryParts := make([]string, 0, len(forDocs))
		for _, doc := range forDocs {
			if part := strings.TrimSpace(ExtractTicketQuery(doc)); part != "" {
				queryParts = append(queryParts, part)
			}
		}
		queryText := strings.Join(queryParts, "\n")
		chosen = RankAndCap(chosen, func(l Lesson) bool { return IsCore(l, effAreas) }, queryText, limitValue)
	}
	if len(flagOpts["--for"]) > 0 || len(flagOpts["--diff"]) > 0 || len(flagOpts["--paths"]) > 0 {
		coreCount := 0
		for _, l := range chosen {
			if IsCore(l, effAreas) {
				coreCount++
			}
		}
		target := "--paths"
		if forID != "" {
			target = forID
		}
		fmt.Fprintf(stderr, "lessons: %d for %s (%d core)\n", len(chosen), target, coreCount)
	}
	if len(flagOpts["--full"]) == 0 {
		if !tp.Layout {
			fmt.Fprint(stdout, Index(chosen, sources))
			return 0
		}
		if len(chosen) == 0 {
			fmt.Fprintln(stdout, tp.Dim("(none)"))
			return 0
		}
		cols := []termstyle.Column{
			{Header: "LESSON", MinWidth: 8},
			{Header: "WHEN", MinWidth: 6},
			{Header: "SRC", AlignRight: true, MinWidth: 3},
			{Header: "CHECK", MinWidth: 8, Flex: true},
		}
		rows := make([][]string, 0, len(chosen))
		for _, l := range chosen {
			abs := filepath.Join(dir, filepath.FromSlash(FolderOf(tree, l.Skill)+"/lessons/"+l.Slug+".md"))
			srcCount := len(sources[l.ID])
			if l.From != "" {
				srcCount++
			}
			rows = append(rows, []string{
				tp.Hyperlink(termstyle.FileURL(abs), l.ID),
				tp.StateStyle(l.When),
				tp.Dim(fmt.Sprintf("%d", srcCount)),
				l.Check,
			})
		}
		fmt.Fprint(stdout, tp.RenderTable(cols, rows))
		fmt.Fprintln(stdout, tp.Dim(fmt.Sprintf("total %d lessons", len(chosen))))
		return 0
	}
	for i, l := range chosen {
		if i > 0 {
			fmt.Fprintln(stdout, "")
		}
		src := append([]string(nil), sources[l.ID]...)
		if l.From != "" {
			src = append(src, l.From)
		}
		srcText := "none"
		if len(src) > 0 {
			srcText = strings.Join(src, ", ")
		}
		relPath := FolderOf(tree, l.Skill) + "/lessons/" + l.Slug + ".md"
		if tp.Layout {
			abs := filepath.Join(dir, filepath.FromSlash(relPath))
			fmt.Fprintf(stdout, "%s\n", tp.Accent("== "+tp.Hyperlink(termstyle.FileURL(abs), relPath)))
			fmt.Fprintln(stdout, tp.Rule(tp.Width))
			fmt.Fprintf(stdout, "%s %s\n", tp.Dim("sources:"), srcText)
		} else {
			fmt.Fprintf(stdout, "== %s\n", relPath)
			fmt.Fprintf(stdout, "sources: %s\n", srcText)
		}
		txt, _ := Text(tree, l.ID)
		fmt.Fprint(stdout, txt)
	}
	if len(chosen) == 0 {
		fmt.Fprintln(stdout, "(none)")
	}
	return 0
}
