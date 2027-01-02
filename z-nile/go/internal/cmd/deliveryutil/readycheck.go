package deliveryutil

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"znile/internal/added"
	"znile/internal/cmd/checkdesign"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/stateutil"
	"znile/internal/frontmatter"
	"znile/internal/host"
	"znile/internal/projects"
	"znile/internal/publish"
	"znile/internal/questions"
	"znile/internal/store"
	"znile/internal/trackerfmt"
	"znile/internal/workprofile"
)

// LightBound is the maximum non-exempt changed line count allowed on the light path.
const LightBound = 150

// OrderFix is the shared refusal advice for invalid Order & dependencies text.
const OrderFix = "name only members there, each once, and write an order against another raft or its issues under ## Cross-raft waits (z-raft); zn stack <R-id> reads it as start does"

var (
	rcCheckLineRe         = regexp.MustCompile(`(?m)^\s*check "`)
	rcDesignReviewNameRe  = regexp.MustCompile(`^design-review-(\d+)\.md$`)
	rcDesignRefuteNameRe  = regexp.MustCompile(`^design-refute-(\d+)\.md$`)
	rcFinalReviewNameRe   = regexp.MustCompile(`^final-review-(\d+)\.md$`)
	rcEasyPartLineRe      = regexp.MustCompile(`^([A-Za-z]+)\s*:\s*(.*?)\s*$`)
	rcEasyListLeadRe      = regexp.MustCompile(`^[-*+]\s+`)
	rcEasyBacktickRe      = regexp.MustCompile("`([^`]+)`")
	rcEasyAC1Re           = regexp.MustCompile(`^\s*[-*+\d.\s]*\*\*AC1\b|^\s*[-*+\d.\s]*AC1\b`)
	rcEasyHeadingRe       = regexp.MustCompile(`^(#+)\s+(.*?)\s*$`)
	rcRaftLineRe          = regexp.MustCompile(`\nraft:[^\n]*\n`)
	rcTrailingLineComment = regexp.MustCompile(`^(.*?)\s+#`)

	easyParts = []string{"Problem", "Change", "Files", "Test", "Risk"}

	lightProtectedFiles = map[string]bool{
		"zn":                                        true,
		".models.toml":                              true,
		".claude/settings.json":                     true,
		"scripts/check.sh":                          true,
		"z-nile/check.sh":                           true,
		"z-nile/lib/fence.sh":                       true,
		"z-nile/lib/gitpath.sh":                     true,
		"z-nile/lib/ac.sh":                          true,
		"z-nile/lib/cpu.sh":                         true,
		"z-nile/lib/gobuild.sh":                     true, // the engine's build: every zn call runs what it builds
		"z-nile/lib/znbuild.sh":                     true,
		"z-nile/lib/goenv.sh":                       true,
		"z-nile/settings.toml":                      true,
		"z-nile/work-profiles.toml":                 true,
		"z-nile/tests/run.luau":                     true,
		"z-nile/tests/validate-done.luau":           true,
		"z-nile/tests/lib/testsettings.luau":        true,
		"z-nile/tests/lib/suspend.luau":             true,
		"z-nile/tests/lib/fence.luau":               true,
		"z-nile/tests/lib/testpool.luau":            true,
		"z-nile/tests/lib/speccache.luau":           true,
		"z-nile/tests/lib/seal.luau":                true,
		"z-nile/tests/lib/fencerules.luau":          true,
		"z-nile/tests/tooling/repo-fence.spec.luau": true,
	}
	lightProtectedFolders = []string{
		".agents/",
		"z-nile/lib/git-hooks/",
		"scripts/hooks/",
		"z-nile/bin/",
		".github/workflows/",
		"z-nile/go/",
	}
)

// ReadyDep represents one dependency ID and its state on origin/main.
type ReadyDep struct {
	ID    string
	State string
}

// ReadyMember holds the texts and metadata of one raft member for readiness evaluation.
type ReadyMember struct {
	ID               string
	Design           string
	Doc              string
	Deps             []ReadyDep
	Files            map[string]string
	Specs            map[string]string
	Approval         string
	HasApproval      bool
	ApprovalFile     string
	IdeaUnrecaptured string
	IssueType        string
	ApprovalMode     string
	OriginApproval   string
}

// ReadyRaft holds the texts and metadata of a raft for ReadyCheckReason.
type ReadyRaft struct {
	ID                 string
	Where              string
	Status             string
	Dir                string
	Design             string
	Doc                string
	Grouped            string
	Questions          bool
	Listed             []string
	Members            []ReadyMember
	Files              map[string]string
	Loaded             bool
	RequireApproval    bool
	PreCodeApprovalOff bool
	UnapprovedGuesses  bool
	Light              bool
	HarvestOn          bool
	OnMembers          []string
	Landed             map[string]bool
}

// LightMember describes one ticket for LightReason.
type LightMember struct {
	Risk        string
	Check       string
	HasCheck    bool
	Doc         string
	DesignReady bool
}

// LightFacts holds the facts judged by LightReason.
type LightFacts struct {
	Members        []LightMember
	DepsMet        bool
	HasChanged     bool
	Changed        int
	HasDesignRev   bool
	DesignReviewed bool
	HasReviews     bool
	Reviews        []string
	DiffWhy        string
}

// SingleReadyOpts configures single-issue readiness evaluation.
type SingleReadyOpts struct {
	OnMembers       []string
	Stacked         bool
	Dispatched      bool
	PreCodeKnown    bool
	PreCodeOff      bool
	EffectiveStatus string
	GroupedByKnown  bool
	GroupedBy       string
}

// SingleReadyCheck is the result of CheckSingleReady (matching lightready.Check).
type SingleReadyCheck struct {
	Why          string
	Light        bool
	LightWhy     string
	Reviewed     bool
	GroupedBy    string
	SettingsWarn string
}

// ClaimHow controls the trailers on a `ready <issue>` claim commit message.
type ClaimHow struct {
	Dispatched bool
	On         string
	Ons        []string
	Optimistic bool
	Light      bool
	OmitLands  bool
	Host       string
}

// LightGitVerdict is the verdict of LightGitOf for a raft in the checkout.
type LightGitVerdict struct {
	Light        bool
	Why          string
	Claimed      bool
	LevelProblem string
	Raised       map[string]string
}

// EasyReviewTexts returns the contents of every design-review-NNN.md and final-review-NNN.md in files.
func EasyReviewTexts(files map[string]string) []string {
	out := make([]string, 0)
	for _, name := range guardutil.SortedKeys(files) {
		if rcDesignReviewNameRe.MatchString(name) || rcFinalReviewNameRe.MatchString(name) {
			out = append(out, files[name])
		}
	}
	return out
}

// EasyHasDesignReview reports whether files contains a design-review-NNN.md file.
func EasyHasDesignReview(files map[string]string) bool {
	for name := range files {
		if rcDesignReviewNameRe.MatchString(name) {
			return true
		}
	}
	return false
}

// EasyRaised evaluates Level: lines for a single easy ticket on a short note (matching easy.raised).
func EasyRaised(reviews []string) (string, string) {
	by, prob := stateutil.RaisedBy(reviews, map[string]string{"?": "easy"}, map[string]bool{"?": true})
	if prob != "" {
		return "", prob
	}
	return by["?"], ""
}

// EasyRunsPath reports whether a check.sh check line runs path as a token outside trailing comments.
func EasyRunsPath(line, path string) bool {
	command := line
	if m := rcTrailingLineComment.FindStringSubmatch(line); m != nil {
		command = m[1]
	}
	if path == "" || len(command) < len(path) {
		return false
	}
	for at := 0; at <= len(command)-len(path); at++ {
		if command[at:at+len(path)] != path {
			continue
		}
		before := byte(' ')
		if at > 0 {
			before = command[at-1]
		}
		afterOK := at+len(path) == len(command) || strings.IndexByte(" \t\"'", command[at+len(path)]) >= 0
		if strings.IndexByte(" \t\"'=/", before) >= 0 && afterOK {
			return true
		}
	}
	return false
}

// EasyHasAC1 reports whether doc has an AC1 bullet under "## Acceptance criteria".
func EasyHasAC1(doc string) bool {
	inside := false
	for _, line := range strings.Split(doc, "\n") {
		if m := rcEasyHeadingRe.FindStringSubmatch(line); m != nil && len(m[1]) == 2 {
			inside = strings.ToLower(strings.TrimSpace(m[2])) == "acceptance criteria"
		} else if inside && rcEasyAC1Re.MatchString(line) {
			return true
		}
	}
	return false
}

// EasyNote checks whether doc contains a valid "### Short note" under "## Design" (matching easy.note).
func EasyNote(doc string, check string, hasCheck bool) (found bool, problem string) {
	level := 0
	inDesign := false
	seen := make(map[string]string)
	fenced := false
	for _, line := range strings.Split(doc, "\n") {
		trim := strings.TrimLeft(line, " \t")
		if strings.HasPrefix(trim, "```") || strings.HasPrefix(trim, "~~~") {
			fenced = !fenced
		}
		m := rcEasyHeadingRe.FindStringSubmatch(line)
		if !fenced && m != nil {
			h := len(m[1])
			title := strings.ToLower(strings.TrimSpace(m[2]))
			if h == 2 {
				inDesign = title == "design"
			}
			if level == 0 && inDesign && h > 2 && title == "short note" {
				level = h
				found = true
			} else if level > 0 && h <= level {
				break
			}
		} else if level > 0 && !fenced {
			plain := strings.TrimSpace(line)
			plain = rcEasyListLeadRe.ReplaceAllString(plain, "")
			plain = strings.ReplaceAll(plain, "**", "")
			if pm := rcEasyPartLineRe.FindStringSubmatch(plain); pm != nil && slices.Contains(easyParts, pm[1]) {
				if _, dup := seen[pm[1]]; dup && problem == "" {
					problem = fmt.Sprintf("the short note gives %s: twice", pm[1])
				}
				seen[pm[1]] = pm[2]
			}
		}
	}
	if !found {
		return false, ""
	}
	if problem != "" {
		return true, problem
	}
	for _, name := range easyParts {
		val := seen[name]
		if val == "" {
			return true, fmt.Sprintf("the short note has no %s: (it needs Problem, Change, Files, Test and Risk)", name)
		}
		if (name == "Files" || name == "Test") && !rcEasyBacktickRe.MatchString(val) {
			return true, fmt.Sprintf("the short note's %s: names nothing in backticks", name)
		}
	}
	token := rcEasyBacktickRe.FindStringSubmatch(seen["Test"])[1]
	if !strings.HasSuffix(token, ".spec.luau") {
		return true, fmt.Sprintf("the short note's Test: %s is not a spec file (a path ending in .spec.luau)", token)
	}
	if hasCheck && strings.Contains(check, `check "`) {
		runs := false
		for _, line := range strings.Split(check, "\n") {
			if rcCheckLineRe.MatchString(line) && EasyRunsPath(line, token) {
				runs = true
			}
		}
		if !runs {
			return true, fmt.Sprintf("the short note's Test: %s is not run by a check line of the ticket's check.sh (its AC1 line must run it)", token)
		}
	}
	if !EasyHasAC1(doc) {
		return true, "the ticket has no AC1 line under ## Acceptance criteria (its AC1 is the note's Test:)"
	}
	return true, ""
}

// LightHasRaftLine reports whether doc's frontmatter has a raft: line (even empty).
func LightHasRaftLine(doc string) bool {
	if !strings.HasPrefix(doc, "---\n") {
		return false
	}
	rest := doc[len("---\n"):]
	end := strings.Index(rest, "\n---")
	if end < 0 {
		return false
	}
	return rcRaftLineRe.MatchString("\n" + rest[:end] + "\n")
}

// LightOverridesNone reports whether doc's Regression guard section plainly says Overrides: none.
func LightOverridesNone(doc string) bool {
	ov := checkdesign.OverridesOf(doc)
	if !ov.OK || !ov.None {
		return false
	}
	// Re-scan Regression guard lines for mentions of tests/acceptance/, .spec.luau, other "overrid", or sublines.
	lines := regressionGuardSectionLines(doc)
	if len(lines) == 0 {
		return false
	}
	at := -1
	for i, line := range lines {
		if strings.Contains(line, "tests/acceptance/") || strings.Contains(line, ".spec.luau") {
			return false
		}
		isEntry := isOverridesLine(line)
		if isEntry {
			at = i
		} else if strings.Contains(strings.ToLower(line), "overrid") {
			return false
		}
	}
	if at < 0 {
		return false
	}
	return len(overridesSubLines(lines, at)) == 0
}

func regressionGuardSectionLines(doc string) []string {
	out := make([]string, 0)
	level := 0
	fenced := false
	for _, line := range strings.Split(doc, "\n") {
		trim := strings.TrimLeft(line, " \t")
		fence := strings.HasPrefix(trim, "```") || strings.HasPrefix(trim, "~~~")
		if fence {
			fenced = !fenced
		}
		m := rcEasyHeadingRe.FindStringSubmatch(line)
		if level == 0 {
			if !fenced && m != nil && strings.ToLower(strings.TrimSpace(m[2])) == "regression guard" {
				level = len(m[1])
			}
		} else {
			if !fenced && !fence && m != nil && len(m[1]) <= level {
				break
			}
			out = append(out, line)
		}
	}
	return out
}

func isOverridesLine(line string) bool {
	plain := strings.TrimSpace(line)
	plain = rcEasyListLeadRe.ReplaceAllString(plain, "")
	plain = strings.ReplaceAll(plain, "**", "")
	plain = strings.ReplaceAll(plain, "__", "")
	idx := strings.IndexByte(plain, ':')
	if idx < 0 {
		return false
	}
	return strings.TrimSpace(plain[:idx]) == "Overrides"
}

func overridesSubLines(lines []string, at int) []string {
	out := make([]string, 0)
	entryLine := lines[at]
	entryIsList := rcEasyListLeadRe.MatchString(strings.TrimLeft(entryLine, " \t"))
	indent := func(s string) int {
		n := 0
		for n < len(s) && (s[n] == ' ' || s[n] == '\t') {
			n++
		}
		return n
	}
	listRe := regexp.MustCompile(`^\s*(?:[-*+]|\d+[.)])\s`)
	for i := at + 1; i < len(lines); i++ {
		line := lines[i]
		if strings.TrimSpace(line) == "" {
			break
		}
		if entryIsList {
			if indent(line) > indent(entryLine) {
				out = append(out, line)
			} else {
				break
			}
		} else if listRe.MatchString(line) || indent(line) > 0 {
			out = append(out, line)
		} else {
			break
		}
	}
	return out
}

func lightProtectedFile(path string, homes []string) bool {
	if path == "check.sh" || lightProtectedFiles[path] {
		return true
	}
	for _, h := range homes {
		target := h + "/check.sh"
		if h == "." {
			target = "check.sh"
		}
		if path == target {
			return true
		}
	}
	for _, folder := range lightProtectedFolders {
		if strings.HasPrefix(path, folder) {
			return true
		}
	}
	return false
}

func lightExempt(path string) bool {
	if strings.Contains(path, "/.tracker/") || strings.HasPrefix(path, ".tracker/") ||
		strings.Contains(path, "/.trackers/") || strings.HasPrefix(path, ".trackers/") {
		return true
	}
	if strings.HasSuffix(path, ".watch.txt") {
		return true
	}
	underTests := strings.HasPrefix(path, "tests/") || strings.Contains(path, "/tests/")
	return strings.HasSuffix(path, ".spec.luau") && underTests && !strings.Contains(path, "tests/acceptance/")
}

// LightJudgeDiff computes non-exempt changed line counts and protected/acceptance refusal from git diff --numstat output.
func LightJudgeDiff(numstat string, homes []string) (int, string) {
	total := 0
	why := ""
	for _, line := range strings.Split(numstat, "\n") {
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "\t", 3)
		if len(parts) < 3 {
			continue
		}
		addedStr, removedStr, path := parts[0], parts[1], parts[2]
		if why == "" && (path == ".models.toml" || strings.HasSuffix(path, "/.models.toml")) {
			why = fmt.Sprintf("its diff changes %s, a file that protects the repository and the pipeline (the final review judges it as for any raft)", path)
		}
		if why == "" && !strings.Contains(path, "/.tracker/") && !strings.Contains(path, "/.trackers/") && !strings.HasPrefix(path, ".trackers/") {
			if strings.Contains(path, "tests/acceptance/") {
				why = fmt.Sprintf("its diff changes %s, a promoted acceptance spec (the final review judges it as for any raft)", path)
			} else if lightProtectedFile(path, homes) {
				why = fmt.Sprintf("its diff changes %s, a file that protects the repository and the pipeline (the final review judges it as for any raft)", path)
			}
		}
		if !lightExempt(path) {
			a, aErr := strconv.Atoi(addedStr)
			if aErr != nil {
				a = LightBound + 1
			}
			r, _ := strconv.Atoi(removedStr)
			total += a + r
		}
	}
	return total, why
}

// LightReason returns "" when f qualifies for the light path, else the first refusal reason.
func LightReason(f LightFacts) string {
	if len(f.Members) != 1 {
		return "its raft has more than one ticket"
	}
	m := f.Members[0]
	level, err := query.ParseRiskLevel(m.Risk)
	if err != nil {
		return err.Error()
	}
	if level != "easy" {
		return fmt.Sprintf("its risk is %s, not easy", level)
	}
	if !m.DesignReady {
		return "its design is not ready"
	}
	if !f.DepsMet {
		return "a dependency has not landed"
	}
	if f.HasReviews {
		raised, bad := EasyRaised(f.Reviews)
		if bad != "" {
			return bad
		}
		if raised != "" {
			return fmt.Sprintf("a review says this is not easy (Level: %s): it takes the full path: run zn stop on its raft (it publishes the raised risk:, sets design: draft and takes the ticket out of the raft), then z-design in full (every section, acceptance specs, experiments and size; a design review only for a risky ticket), then zn ready <id> (it readies the ticket alone)", raised)
		}
	}
	if f.HasDesignRev && !f.DesignReviewed {
		found, noteProblem := EasyNote(m.Doc, m.Check, m.HasCheck)
		if !found {
			return "it has no design review and no short note: an easy ticket's design is a short note (z-design) or a design review"
		}
		if noteProblem != "" {
			return noteProblem
		}
	}
	if !LightHasRaftLine(m.Doc) {
		return "its document has no raft: line: add an empty one"
	}
	if !LightOverridesNone(m.Doc) {
		return "its Regression guard does not say Overrides: none"
	}
	if f.DiffWhy != "" {
		return f.DiffWhy
	}
	if f.HasChanged && f.Changed > LightBound {
		return fmt.Sprintf("its diff changes %d lines outside specs, over the bound of %d", f.Changed, LightBound)
	}
	return ""
}

func hasGuessID(text, id string) bool {
	if text == "" || id == "" {
		return false
	}
	list, err := query.ParseGuesses(text)
	if err != nil {
		return false
	}
	for _, g := range list {
		if g.ID == id {
			return true
		}
	}
	return false
}

// ReadyGuessedProblem checks that every Guessed line under "## Open to the human" names a recorded guess.
func ReadyGuessedProblem(id, doc, own string, textOf func(string) string) string {
	for _, g := range query.OpenGuessed(doc) {
		issue := g.Issue
		if issue == "" {
			issue = own
		}
		if g.Guess == "" || !hasGuessID(textOf(issue), g.Guess) {
			named := fmt.Sprintf("%s %s", issue, g.Guess)
			if g.Guess == "" {
				named = query.OpenGuessedWords(doc, g.ID)
			}
			return fmt.Sprintf("%s: %s's Guessed line names %s, which is not in %s's guesses.md", id, g.ID, named, issue)
		}
	}
	return ""
}

// ReadyCheckRecord checks a raft's grouped: record hashes and coherence review coverage.
func ReadyCheckRecord(id, grouped string, members []ReadyMember, reviewFiles map[string]string) string {
	return ReadyCheckRecordWithWaiver(id, grouped, members, reviewFiles, false)
}

// ReadyCheckRecordWithWaiver checks a raft's grouped: record hashes and, unless skipCoherenceReview is true, coherence review coverage.
func ReadyCheckRecordWithWaiver(id, grouped string, members []ReadyMember, reviewFiles map[string]string, skipCoherenceReview bool) string {
	m, problem := stateutil.ParseGrouped(grouped)
	if problem != "" {
		return fmt.Sprintf("%s: %s", id, problem)
	}
	now := make(map[string]string, len(members))
	for _, mem := range members {
		now[mem.ID] = stateutil.RecordHash(mem.ID, mem.Files)
	}
	redesigned := stateutil.Regrouped(m, now)
	if len(redesigned) > 0 {
		return fmt.Sprintf("%s: %s changed on origin/main since %s grouped it: z-raft drops it (zn unfold %s <id>) or folds it again with a new coherence review", id, strings.Join(redesigned, ", "), id, id)
	}
	if !skipCoherenceReview && len(members) > 1 && !stateutil.ReviewCovers(reviewFiles, m) {
		return fmt.Sprintf("%s's coherence review predates its record: run a new raft-mode round (z-raft, zz-review); never edit a review that is already written", id)
	}
	return ""
}

// IsDesignRoundFile reports whether rel is a design-review-NNN.md or design-refute-NNN.md file.
func IsDesignRoundFile(rel string) bool {
	return rcDesignReviewNameRe.MatchString(rel) || rcDesignRefuteNameRe.MatchString(rel)
}

// DesignOpenFiles returns the open-list problem for the latest design review in files, or "".
func DesignOpenFiles(files map[string]string, doc string) string {
	return rcOpenProblem(files, doc)
}

func rcOpenProblem(files map[string]string, doc string) string {
	best := 0
	for name := range files {
		if m := rcDesignReviewNameRe.FindStringSubmatch(name); m != nil {
			if n, err := strconv.Atoi(m[1]); err == nil && n > best {
				best = n
			}
		}
	}
	if best == 0 {
		return ""
	}
	num := fmt.Sprintf("%03d", best)
	review, ok := files["design-review-"+num+".md"]
	if !ok {
		return ""
	}
	return query.OpenProblem(review, files["design-refute-"+num+".md"], doc, "design-review-"+num+".md")
}

func rcDesignAndCheck(id, design, doc string, files map[string]string) string {
	if design != "ready" {
		return fmt.Sprintf("%s is not design: ready (run z-design first)", id)
	}
	if gap := rcOpenProblem(files, doc); gap != "" {
		return fmt.Sprintf("%s: %s", id, gap)
	}
	check := files["check.sh"]
	if check == "" || !rcCheckLineRe.MatchString(check) {
		return fmt.Sprintf(`%s has no check: its check.sh needs at least one line starting check "..."`, id)
	}
	return ""
}

func rcDisagree(r ReadyRaft) string {
	listed := make(map[string]bool, len(r.Listed))
	for _, id := range r.Listed {
		if r.Landed[id] {
			continue
		}
		listed[id] = true
	}
	unlisted := make([]string, 0)
	for _, m := range r.Members {
		if r.Landed[m.ID] {
			delete(listed, m.ID)
			continue
		}
		if !listed[m.ID] {
			unlisted = append(unlisted, m.ID)
		}
		delete(listed, m.ID)
	}
	missing := guardutil.SortedKeys(listed)
	sort.Strings(unlisted)
	if len(unlisted) == 0 && len(missing) == 0 {
		return ""
	}
	return fmt.Sprintf("%s's issues: list and its members' raft: fields disagree (raft: %s but not listed: %s; listed without raft: %s: %s); fix the documents (z-design) and ready again", r.ID, r.ID, strings.Join(unlisted, ", "), r.ID, strings.Join(missing, ", "))
}

// ReadyCheckReason returns the first reason ./zn ready refuses r (or "") and whether the check was complete.
func ReadyCheckReason(r ReadyRaft) (string, bool) {
	if r.Status == "blocked" {
		return fmt.Sprintf("%s is blocked: ./zn resolve %s <decision> first", r.ID, r.ID), true
	}
	if !(r.Where == "backlog" && r.Status == "prepared") {
		return fmt.Sprintf("%s is %s in %s on origin/main: only a prepared raft is readied", r.ID, r.Status, r.Dir), true
	}
	if r.Questions {
		return fmt.Sprintf("%s has questions.md: a human has to answer before it can be readied", r.ID), true
	}
	if r.HarvestOn {
		harvestText, hasHarvest := r.Files["harvest.md"]
		if why := StopHarvestProblem(r.ID, r.Doc, harvestText, hasHarvest); why != "" {
			return why, true
		}
	}
	if len(r.Members) == 0 {
		return fmt.Sprintf("%s has no member issues", r.ID), true
	}
	if mismatch := rcDisagree(r); mismatch != "" {
		return mismatch, true
	}
	if r.Design != "ready" {
		return fmt.Sprintf("%s is not design: ready (run z-design first)", r.ID), true
	}
	for _, m := range r.Members {
		if cli.LenientFront(m.Doc)["waits"] == "approval" {
			continue
		}
		if m.Design != "ready" {
			return fmt.Sprintf("%s is not design: ready (run z-design first)", m.ID), true
		}
	}
	isMember := make(map[string]bool, len(r.Members))
	for _, m := range r.Members {
		isMember[m.ID] = true
	}
	onBase := make(map[string]bool, len(r.OnMembers))
	for _, id := range r.OnMembers {
		onBase[id] = true
	}
	for _, m := range r.Members {
		for _, dep := range m.Deps {
			if !isMember[dep.ID] && !onBase[dep.ID] && dep.State != "done" {
				return fmt.Sprintf("%s depends on %s, which is %s on origin/main: it must be done first", m.ID, dep.ID, dep.State), true
			}
		}
	}
	addedFacts := make([]added.Fact, 0, len(r.Members))
	specs := make([]query.OrderMember, 0, len(r.Members))
	for _, m := range r.Members {
		mf := cli.LenientFront(m.Doc)
		addedFacts = append(addedFacts, added.Fact{
			ID:       m.ID,
			Waits:    mf["waits"],
			Before:   mf["before"],
			Approved: m.HasApproval,
		})
		if mf["waits"] == "approval" {
			continue
		}
		deps := make([]string, 0, len(m.Deps))
		for _, dep := range m.Deps {
			deps = append(deps, dep.ID)
		}
		specs = append(specs, query.OrderMember{ID: m.ID, DependsOn: deps})
	}
	for _, f := range addedFacts {
		if prob := added.Problem(f, addedFacts); prob != "" {
			return fmt.Sprintf("%s: %s", r.ID, prob), true
		}
	}
	if oerr := query.OrderProblem(r.ID, trackerfmt.OrderSection(r.Doc), specs); oerr != nil {
		return fmt.Sprintf("%s's Order & dependencies: %s: %s", r.ID, oerr.Error(), OrderFix), true
	}
	if !r.Loaded {
		return "", false
	}
	if gap := rcDesignAndCheck(r.ID, r.Design, r.Doc, r.Files); gap != "" {
		return gap, true
	}
	memberModes := make(map[string]string, len(r.Members))
	modeList := make([]string, 0, len(r.Members))
	anyExplicit := false
	for _, m := range r.Members {
		mf := cli.LenientFront(m.Doc)
		issueType := m.IssueType
		if issueType == "" {
			issueType = mf["type"]
		}
		explicit := m.ApprovalMode
		if explicit == "" {
			explicit = mf["approval"]
		}
		if explicit != "" {
			anyExplicit = true
		}
		level, rErr := query.ParseRiskLevel(mf["risk"])
		if rErr != nil {
			return fmt.Sprintf("%s: %s", m.ID, rErr.Error()), true
		}
		resolved, appErr := trackerfmt.ResolveApprovalMode(explicit, level, issueType, r.PreCodeApprovalOff)
		if appErr != nil {
			return fmt.Sprintf("%s: %s", m.ID, appErr.Error()), true
		}
		if m.OriginApproval != "" {
			resolved = trackerfmt.EffectiveApprovalFloor(m.OriginApproval, resolved)
		}
		memberModes[m.ID] = resolved
		if mf["waits"] != "approval" {
			modeList = append(modeList, resolved)
		}
	}
	raftMode := trackerfmt.StrictestApproval(modeList)
	if len(memberModes) > 0 {
		if raises, prob := trackerfmt.ApprovalRaisedBy(EasyReviewTexts(r.Files), memberModes); prob != "" {
			return fmt.Sprintf("%s: %s: fix the review's Approval line before it is readied", r.ID, prob), true
		} else {
			for _, mid := range guardutil.SortedKeys(raises) {
				return fmt.Sprintf("%s: coherence design review raised %s Approval: %s; raise approval: %s in %s's frontmatter before it is readied", r.ID, mid, raises[mid], raises[mid], mid), true
			}
		}
	}
	for _, m := range r.Members {
		isWaiting := cli.LenientFront(m.Doc)["waits"] == "approval"
		if !isWaiting {
			if prob := trackerfmt.PreparedReadProblem(m.Files, stateutil.DesignRecord(m.ID, m.Files)); prob != "" {
				return fmt.Sprintf("%s is prepared on origin/main but %s", m.ID, prob), true
			}
			if memberGap := rcDesignAndCheck(m.ID, m.Design, m.Doc, m.Files); memberGap != "" {
				return memberGap, true
			}
		}
		if r.HarvestOn {
			harvestText, hasHarvest := m.Files["harvest.md"]
			if why := DefectReworkHarvestProblem(m.ID, m.Doc, harvestText, hasHarvest); why != "" {
				return why, true
			}
		}
		if _, levelBad := EasyRaised(EasyReviewTexts(m.Files)); levelBad != "" {
			return fmt.Sprintf("%s: %s: fix the review's Level line before it is readied", m.ID, levelBad), true
		}
		if raises, prob := trackerfmt.ApprovalRaisedBy(EasyReviewTexts(m.Files), map[string]string{m.ID: memberModes[m.ID]}); prob != "" {
			return fmt.Sprintf("%s: %s: fix the review's Approval line before it is readied", m.ID, prob), true
		} else if raised, ok := raises[m.ID]; ok {
			return fmt.Sprintf("%s: design review raised Approval: %s; raise approval: %s in frontmatter before it is readied", m.ID, raised, raised), true
		}
		guessText, hasGuesses := m.Files[query.GuessesFile]
		if hasGuesses {
			if _, gErr := query.ParseGuesses(guessText); gErr != nil {
				return fmt.Sprintf("%s: %s: %s", m.ID, query.GuessesFile, gErr.Error()), true
			}
		}
		parts, cErr := query.BuildContract(m.Doc, m.Files["check.sh"], m.Specs, guessText)
		if cErr != nil {
			return fmt.Sprintf("%s: %s", m.ID, cErr.Error()), true
		}
		var rw *stateutil.ReworkState
		if rwText, hasRW := m.Files[guardutil.ReworkFile]; hasRW {
			entries, rwErr := guardutil.ParseRework(rwText)
			if rwErr != nil {
				return fmt.Sprintf("%s: %s does not parse: %s", m.ID, guardutil.ReworkFile, rwErr.Error()), true
			}
			if m.IdeaUnrecaptured != "" {
				return m.IdeaUnrecaptured, true
			}
			for _, e := range entries {
				if e.Guess != "none" && !hasGuessID(guessText, e.Guess) {
					return fmt.Sprintf("%s: rework W%d names %s, which is missing from %s's guesses.md", m.ID, e.N, e.Guess, m.ID), true
				}
			}
			lastApp := stateutil.LastApprovalWhen(m.Approval)
			designHash, hasDesignHash := "", false
			if dParts, dErr := query.BuildDesignReworkContract(m.Doc, m.Files["check.sh"], m.Specs, guessText); dErr == nil {
				designHash, hasDesignHash = query.HashContract(dParts), true
			}
			eval := stateutil.EvalReworkState(entries, m.Design == "ready", query.HashContract(parts), true, designHash, hasDesignHash, "backlog", "", lastApp)
			rw = &eval
			if eval.Open {
				head := "open"
				if eval.OpenEntry != nil {
					head = fmt.Sprintf("W%d", eval.OpenEntry.N)
				}
				return fmt.Sprintf("%s: rework %s is open (%s)", m.ID, head, stateutil.FormatReworkOpenList(eval.OpenEntries)), true
			}
		}
		if m.HasApproval {
			if _, aErr := query.ParseApproval(m.Approval); aErr != nil {
				return fmt.Sprintf("%s: %s does not parse: %s", m.ID, query.ApprovalFile, aErr.Error()), true
			}
		}
		needsApproval := !isWaiting && !r.UnapprovedGuesses && (raftMode == "pre-code" || raftMode == "both" || (!anyExplicit && !r.PreCodeApprovalOff && r.RequireApproval))
		if needsApproval {
			if changed := ApprovalReasonOf(m.ID, m.ApprovalFile, parts, m.Approval, m.HasApproval, true); changed != "" {
				return changed, true
			}
		} else if !isWaiting && m.HasApproval && !r.UnapprovedGuesses {
			if ApprovalStanding(m.Approval, parts) == "stale" {
				return ApprovalReasonOf(m.ID, m.ApprovalFile, parts, m.Approval, true, true), true
			}
		}
		if rw != nil && rw.HasSince && !r.UnapprovedGuesses {
			return fmt.Sprintf("%s: reworked since approval (W%d). Run zn approve %s again.", m.ID, rw.Since, m.ID), true
		}
	}
	first := ""
	if len(r.Members) > 0 {
		first = r.Members[0].ID
	}
	byID := make(map[string]ReadyMember, len(r.Members))
	for _, m := range r.Members {
		byID[m.ID] = m
	}
	textOf := func(id string) string {
		if m, ok := byID[id]; ok {
			return m.Files[query.GuessesFile]
		}
		return ""
	}
	if bad := ReadyGuessedProblem(r.ID, r.Doc, first, textOf); bad != "" {
		return bad, true
	}
	for _, m := range r.Members {
		if memberBad := ReadyGuessedProblem(m.ID, m.Doc, m.ID, textOf); memberBad != "" {
			return memberBad, true
		}
	}
	return "", true
}

// ReadyCheckSpecs selects acceptance/*.spec.luau from files when present, falling back to promoted.
func ReadyCheckSpecs(files, promoted map[string]string) map[string]string {
	specs := make(map[string]string)
	any := false
	for rel, text := range files {
		if rest, ok := strings.CutPrefix(rel, "acceptance/"); ok && strings.HasSuffix(rest, ".spec.luau") {
			specs[rest] = text
			any = true
		}
	}
	if any {
		return specs
	}
	return promoted
}

// ReadyPostPrepIdeaProblem validates post-prep idea state for an issue with an idea rework entry.
func ReadyPostPrepIdeaProblem(id, doc, reviewText string, hasReview bool) string {
	fm := cli.LenientFront(doc)
	if key, ok := fm["idea"]; ok && key != "" {
		if key != "challenged" || !hasReview || strings.TrimSpace(reviewText) == "" {
			return fmt.Sprintf("%s: no idea-review-001.md (the idea was not challenged): zn idea %s", id, id)
		}
	}
	waiting := query.OpenWaiting(doc)
	if len(waiting) > 0 {
		return fmt.Sprintf("%s: open to the human (%s): record each under ## Open to the human with Ruled (user, YYYY-MM-DD):", id, strings.Join(waiting, ", "))
	}
	badIdea := make([]string, 0)
	for _, item := range query.OpenPending(doc) {
		if strings.HasPrefix(item, "idea-review-") && len(item) >= len("idea-review-001") {
			badIdea = append(badIdea, item)
		}
	}
	if len(badIdea) > 0 {
		return fmt.Sprintf("%s: open idea-review bullet (%s): record each under ## Open to the human with Ruled (user, YYYY-MM-DD):", id, strings.Join(badIdea, ", "))
	}
	return ""
}

// ReadyIdeaUnrecaptured checks whether an issue's newest idea rework has been re-captured on head.
func ReadyIdeaUnrecaptured(ctx context.Context, dir string, env []string, id, doc string, files, specs map[string]string, head string) string {
	rwText, ok := files[guardutil.ReworkFile]
	if !ok {
		return ""
	}
	entries, err := guardutil.ParseRework(rwText)
	if err != nil {
		return ""
	}
	maxIdeaN, hasMaxIdea := stateutil.MaxIdeaN(entries)
	if !hasMaxIdea {
		return ""
	}
	front := cli.LenientFront(doc)
	parts, cErr := query.BuildContract(doc, files["check.sh"], specs, files[query.GuessesFile])
	hash := ""
	hasHash := false
	if cErr == nil {
		hash = query.HashContract(parts)
		hasHash = true
	}
	recaptured, _, _ := stateutil.IdeaRecaptured(ctx, dir, env, id, entries, front["design"] == "ready", hash, hasHash, head)
	if !recaptured {
		return fmt.Sprintf(`%s: idea rework W%d has not been re-captured on origin/main: run zn idea %s --text "<owner note>" and zn publish -m "tracker: new %s <title>" first`, id, maxIdeaN, id, id)
	}
	revText, hasRev := files["idea-review-001.md"]
	return ReadyPostPrepIdeaProblem(id, doc, revText, hasRev)
}

func walkFilesMatching(dir string, take func(rel string) bool) map[string]string {
	out := make(map[string]string)
	if !guardutil.IsDir(dir) {
		return out
	}
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		rel, rerr := filepath.Rel(dir, p)
		if rerr != nil {
			return nil
		}
		slash := filepath.ToSlash(rel)
		if take(slash) {
			if raw, ferr := os.ReadFile(p); ferr == nil {
				out[slash] = string(raw)
			}
		}
		return nil
	})
	return out
}

// ReadyFactsReason builds readiness facts from disk and evaluates ReadyCheckReason for raft.
func ReadyFactsReason(ctx context.Context, dir string, env []string, tracker *store.Tracker, raft store.Item, members []store.Item, requireApproval bool, onMembers []string) string {
	raftRaw, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(raft.Doc)))
	raftDoc := string(raftRaw)
	raftFM := cli.LenientFront(raftDoc)

	isMember := make(map[string]bool, len(members))
	for _, m := range members {
		isMember[m.ID] = true
	}
	landed := make(map[string]bool)
	built := make([]ReadyMember, 0, len(members))
	for _, m := range members {
		if m.State == store.StateDone {
			landed[m.ID] = true
			continue
		}
		mRaw, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(m.Doc)))
		mDoc := string(mRaw)
		mf := cli.LenientFront(mDoc)
		files := walkFilesMatching(filepath.Join(dir, filepath.FromSlash(m.Dir)), func(rel string) bool {
			return stateutil.IsDesignFile(rel, m.ID) ||
				strings.HasPrefix(rel, "experiments/") ||
				rel == "approval.md" ||
				rel == "harvest.md" ||
				rel == query.GuessesFile ||
				rel == guardutil.ReworkFile ||
				rel == "idea-review-001.md"
		})
		promoted := walkFilesMatching(filepath.Join(dir, filepath.FromSlash(tracker.Registry.PromotedDir(m.Root, m.ID))), func(rel string) bool {
			return strings.HasSuffix(rel, ".spec.luau")
		})
		specs := ReadyCheckSpecs(files, promoted)
		deps := make([]ReadyDep, 0)
		for _, depID := range frontmatter.IDList(mf["depends_on"]) {
			st := "missing"
			if isMember[depID] {
				st = "member"
			} else if found, ferr := tracker.Find(depID); ferr == nil && found != nil {
				st = string(found.State)
			}
			deps = append(deps, ReadyDep{ID: depID, State: st})
		}
		appText, hasApp := files["approval.md"]
		built = append(built, ReadyMember{
			ID:               m.ID,
			Design:           mf["design"],
			Doc:              mDoc,
			Deps:             deps,
			Files:            files,
			Specs:            specs,
			Approval:         appText,
			HasApproval:      hasApp,
			ApprovalFile:     m.Dir + "/approval.md",
			IdeaUnrecaptured: ReadyIdeaUnrecaptured(ctx, dir, env, m.ID, mDoc, files, specs, "origin/main"),
		})
	}
	raftFiles := walkFilesMatching(filepath.Join(dir, filepath.FromSlash(raft.Dir)), func(rel string) bool {
		return rel == "check.sh" || rel == "harvest.md" || rel == "questions.md" ||
			rcDesignReviewNameRe.MatchString(rel) ||
			strings.HasPrefix(rel, "design-refute-") && strings.HasSuffix(rel, ".md")
	})
	preCodeOff, _ := PreCodeApprovalOff(ctx, dir, env)
	harvestOn := HarvestOn(ctx, dir, env)
	for i := range built {
		mf := cli.LenientFront(built[i].Doc)
		built[i].IssueType = mf["type"]
		built[i].ApprovalMode = mf["approval"]
		if origDoc, ok := gitShow(ctx, dir, env, "origin/main", members[i].Doc); ok {
			ofm := cli.LenientFront(origDoc)
			if om, oerr := trackerfmt.ResolveApprovalMode(ofm["approval"], ofm["risk"], ofm["type"], preCodeOff); oerr == nil {
				built[i].OriginApproval = om
			}
		}
	}
	busRecs, _ := stateutil.ReadStatusOverlay(ctx, dir, env, true, false)
	raftBlob := stateutil.OriginBlobSHA(ctx, dir, env, raft.Doc)
	raftEff, _, _ := stateutil.EffectiveStatusOverlayFor(raftFM, string(raft.State), raftBlob, busRecs, raft.ID)
	raftHasQ := questions.HasUnansweredFile(filepath.Join(dir, filepath.FromSlash(raft.Dir), "questions.md"))
	if !raftHasQ {
		for _, m := range members {
			if questions.HasUnansweredFile(filepath.Join(dir, filepath.FromSlash(m.Dir), "questions.md")) {
				raftHasQ = true
				break
			}
		}
	}
	prof, perr := workprofile.FromEnv(ctx, dir, env)
	if perr != nil {
		return perr.Error()
	}
	why, _ := ReadyCheckReason(ReadyRaft{
		ID:                 raft.ID,
		Where:              string(raft.State),
		Status:             raftEff,
		Dir:                raft.Dir,
		Design:             raftFM["design"],
		Doc:                raftDoc,
		Grouped:            raftFM["grouped"],
		Questions:          raftHasQ,
		Listed:             frontmatter.IDList(raftFM["issues"]),
		Members:            built,
		Files:              raftFiles,
		Loaded:             true,
		RequireApproval:    requireApproval,
		PreCodeApprovalOff: preCodeOff,
		UnapprovedGuesses:  prof != nil && prof.UnapprovedGuesses,
		Light:              raftFM["light"] == "true",
		HarvestOn:          harvestOn,
		OnMembers:          onMembers,
		Landed:             landed,
	})
	return why
}

// PreCodeEnvOverride parses ZN_PRE_CODE_APPROVAL when set.
// "off", "0", or "false" (case-insensitive) overrides pre_code_approval to off (true);
// any other non-empty value overrides it to on (false).
func PreCodeEnvOverride(env []string) (off bool, set bool) {
	v := strings.TrimSpace(cli.EnvLookup(env, "ZN_PRE_CODE_APPROVAL"))
	if v == "" {
		return false, false
	}
	if strings.EqualFold(v, "off") || v == "0" || strings.EqualFold(v, "false") {
		return true, true
	}
	return false, true
}

// PreCodeApprovalOff reports whether pre_code_approval is "off" on origin/main or overridden by ZN_PRE_CODE_APPROVAL.
func PreCodeApprovalOff(ctx context.Context, dir string, env []string) (bool, string) {
	if off, set := PreCodeEnvOverride(env); set {
		return off, ""
	}
	sf, warn := host.ReadOriginSettings(ctx, dir, env)
	return sf.PreCodeApproval == host.SwitchOff, warn
}

// CheckSingleReady evaluates whether `./zn ready <issue>` accepts an unrafted issue on snap (matching lightready.check).
func CheckSingleReady(ctx context.Context, dir string, env []string, id string, paths []string, read func(string) (string, bool, error), opts SingleReadyOpts) SingleReadyCheck {
	doc := stateutil.DocPath(paths, id)
	if doc == "" {
		return SingleReadyCheck{Why: fmt.Sprintf("%s is not on origin/main", id)}
	}
	text, ok, err := read(doc)
	if err != nil || !ok {
		return SingleReadyCheck{Why: fmt.Sprintf("%s is not on origin/main", id)}
	}
	front := cli.LenientFront(text)
	stOfDoc := string(stateutil.StateOfPath(doc))
	at := opts.EffectiveStatus
	if at == "" {
		busRecs, _ := stateutil.ReadStatusOverlay(ctx, dir, env, true, false)
		docBlob := stateutil.OriginBlobSHA(ctx, dir, env, doc)
		at, _, _ = stateutil.EffectiveStatusOverlayFor(front, stOfDoc, docBlob, busRecs, id)
	}
	if stOfDoc != "backlog" || at != "prepared" {
		return SingleReadyCheck{Why: fmt.Sprintf("it is %s in %s, not prepared in the backlog", at, stOfDoc)}
	}
	if front["raft"] != "" {
		return SingleReadyCheck{Why: fmt.Sprintf("%s already belongs to %s", id, front["raft"])}
	}
	if opts.GroupedByKnown {
		if opts.GroupedBy != "" {
			return SingleReadyCheck{Why: fmt.Sprintf("%s is listed by %s: z-raft is grouping it", id, opts.GroupedBy), GroupedBy: opts.GroupedBy}
		}
	} else {
		for _, p := range paths {
			pid, rel, _, okItem := publish.ItemPath(p)
			if okItem && store.IsRaftID(pid) && rel == pid+".md" && stateutil.StateOfPath(p) != store.StateDone {
				if rt, rok, rerr := read(p); rerr == nil && rok {
					if slices.Contains(frontmatter.IDList(cli.LenientFront(rt)["issues"]), id) {
						return SingleReadyCheck{Why: fmt.Sprintf("%s is listed by %s: z-raft is grouping it", id, pid), GroupedBy: pid}
					}
				}
			}
		}
	}
	if _, rErr := query.ParseRiskLevel(front["risk"]); rErr != nil {
		return SingleReadyCheck{Why: fmt.Sprintf("%s: %s", id, rErr.Error())}
	}
	if !LightHasRaftLine(text) {
		return SingleReadyCheck{Why: fmt.Sprintf("%s: its document has no raft: line: add an empty one", id)}
	}
	unmet := false
	deps := make([]ReadyDep, 0)
	for _, dep := range frontmatter.IDList(front["depends_on"]) {
		dp := stateutil.DocPath(paths, dep)
		st := "missing"
		if dp != "" {
			st = string(stateutil.StateOfPath(dp))
		}
		if st != "done" {
			unmet = true
		}
		deps = append(deps, ReadyDep{ID: dep, State: st})
	}
	folder := doc[:len(doc)-len(id)-4]
	files := make(map[string]string)
	prefix := folder + "/"
	for _, p := range paths {
		if rel, has := strings.CutPrefix(p, prefix); has {
			if stateutil.IsDesignFile(rel, id) || strings.HasPrefix(rel, "experiments/") || rel == "approval.md" || rel == "harvest.md" || rel == query.GuessesFile || rel == guardutil.ReworkFile || rel == "idea-review-001.md" {
				if body, bok, berr := read(p); berr == nil && bok {
					files[rel] = body
				}
			}
		}
	}
	reviewed := EasyHasDesignReview(files)
	chk, hasChk := files["check.sh"]
	rule := LightReason(LightFacts{
		Members: []LightMember{{
			Risk:        front["risk"],
			Doc:         text,
			DesignReady: front["design"] == "ready",
			Check:       chk,
			HasCheck:    hasChk,
		}},
		DepsMet:        !unmet,
		HasDesignRev:   true,
		DesignReviewed: reviewed,
		HasReviews:     true,
		Reviews:        EasyReviewTexts(files),
	})
	isLight := rule == "" && !opts.Stacked && len(opts.OnMembers) == 0
	specs := ReadyCheckSpecs(files, map[string]string{})
	tmplCheck := `check "RC0: light"` + "\n"
	if raw, rerr := os.ReadFile(filepath.Join(dir, "z-nile", "templates", "raft", "check.sh")); rerr == nil {
		tmplCheck = string(raw)
	}
	preCodeOff := opts.PreCodeOff
	settingsWarn := ""
	if !opts.PreCodeKnown {
		if off, set := PreCodeEnvOverride(env); set {
			preCodeOff = off
		} else if rawSettings, okSettings, serr := read("z-nile/settings.toml"); serr == nil && okSettings {
			if sf, perr := host.ParseSettings(rawSettings); perr != nil {
				settingsWarn = fmt.Sprintf("origin/main:z-nile/settings.toml: %v", perr)
			} else {
				preCodeOff = sf.PreCodeApproval == host.SwitchOff
			}
		}
	}
	appText, hasApp := files["approval.md"]
	prof, perr := workprofile.FromEnv(ctx, dir, env)
	if perr != nil {
		return SingleReadyCheck{Why: perr.Error()}
	}
	refused, _ := ReadyCheckReason(ReadyRaft{
		ID:     "R0000",
		Where:  "backlog",
		Status: "prepared",
		Design: "ready",
		Listed: []string{id},
		Members: []ReadyMember{{
			ID:               id,
			Design:           front["design"],
			Doc:              text,
			Deps:             deps,
			Files:            files,
			Specs:            specs,
			Approval:         appText,
			HasApproval:      hasApp,
			ApprovalFile:     folder + "/approval.md",
			IdeaUnrecaptured: ReadyIdeaUnrecaptured(ctx, dir, env, id, text, files, specs, "origin/main"),
		}},
		Files:              map[string]string{"check.sh": tmplCheck},
		Loaded:             true,
		RequireApproval:    opts.Dispatched,
		PreCodeApprovalOff: preCodeOff,
		UnapprovedGuesses:  prof != nil && prof.UnapprovedGuesses,
		Light:              isLight,
		HarvestOn:          HarvestOn(ctx, dir, env),
		OnMembers:          opts.OnMembers,
	})
	return SingleReadyCheck{
		Why:          refused,
		Light:        isLight,
		LightWhy:     rule,
		Reviewed:     reviewed,
		SettingsWarn: settingsWarn,
	}
}

// SingleReadyClaimMessage builds the commit message for `ready <issue>` (matching lightready.claimMessage).
func SingleReadyClaimMessage(raftID, issueID string, how ClaimHow) string {
	trailers := make([]string, 0, 5)
	if !how.Dispatched && !how.OmitLands {
		trailers = append(trailers, "Lands: approved")
	}
	ons := slices.Clone(how.Ons)
	if len(ons) == 0 && how.On != "" {
		ons = []string{how.On}
	}
	if len(ons) > 0 {
		sort.Strings(ons)
		ons = slices.Compact(ons)
		trailers = append(trailers, "On: "+strings.Join(ons, " "))
		if how.Optimistic {
			trailers = append(trailers, "Stack: optimistic")
		}
	}
	if how.Light {
		trailers = append(trailers, "Light: true")
	}
	if how.Host != "" {
		trailers = append(trailers, "Host: "+how.Host)
	}
	subject := fmt.Sprintf("tracker: ready %s %s", raftID, issueID)
	if len(trailers) == 0 {
		return subject
	}
	return subject + "\n\n" + strings.Join(trailers, "\n")
}

// MemberLevels returns the risk level of each ticket whose document has a good one, and the tickets with an easy short note: what a
// review's Level lines are judged with.
func MemberLevels(docs map[string]string) (levels map[string]string, noted map[string]bool) {
	levels, noted = make(map[string]string), make(map[string]bool)
	for id, doc := range docs {
		if level, err := query.ParseRiskLevel(cli.LenientFront(doc)["risk"]); err == nil {
			levels[id] = level
		}
		if checkdesign.HasEasyShortNote(doc) {
			noted[id] = true
		}
	}
	return levels, noted
}

// LightGitInput is what the one light rule reads of a raft whose document says `light: true`.
type LightGitInput struct {
	Single  bool
	Members []store.Item
	Base    string   // the commit the layer was cut from
	Tip     string   // the top layer's tip; "" when it is not built, so the diff is not judged
	Finals  []string // the texts of the raft's final reviews
}

// LightGitReason returns why a raft marked light is not light, "" when the one rule says it is. Everything is read from git.
func LightGitReason(ctx context.Context, dir string, env []string, in LightGitInput) string {
	if !in.Single {
		return "it is not a single raft"
	}
	if len(in.Members) != 1 {
		return "its raft has more than one ticket"
	}
	m := in.Members[0]
	origDoc, hasOrig := gitShow(ctx, dir, env, "origin/main", m.Doc)
	tipDoc, hasTip := "", false
	if in.Tip != "" {
		tipDoc, hasTip = gitShow(ctx, dir, env, in.Tip, m.Doc)
	}
	if !hasOrig && !hasTip {
		return fmt.Sprintf("%s's document cannot be read", m.ID)
	}
	docForDeps := origDoc
	if !hasOrig {
		docForDeps = tipDoc
	}
	depsMet := true
	for _, dep := range frontmatter.IDList(cli.LenientFront(docForDeps)["depends_on"]) {
		if _, _, code, err := cli.GitRun(ctx, dir, env, "cat-file", "-e", fmt.Sprintf("origin/main:%s/issues/done/%s/%s.md", m.Root, dep, dep)); err != nil || code != 0 {
			depsMet = false
		}
	}
	hasChanged, changed, diffWhy := false, 0, ""
	if in.Tip != "" && in.Base != "" {
		diffOut, _, code, err := cli.GitRun(ctx, dir, env, "diff", "--numstat", "--no-renames", in.Base+"..."+in.Tip)
		if err != nil || code != 0 {
			return "its diff cannot be read"
		}
		var homes []string
		if regText, ok := gitShow(ctx, dir, env, "origin/main", projects.File); ok {
			if reg, err := projects.Parse(regText); err == nil {
				for _, p := range reg.Projects {
					if h := strings.TrimRight(p.Home, "/"); h != "" && h != "." {
						homes = append(homes, h)
					}
				}
			}
		}
		changed, diffWhy = LightJudgeDiff(diffOut, homes)
		hasChanged = true
	}
	reviewFiles := make(map[string]string)
	if listed, _, code, err := cli.GitRun(ctx, dir, env, "ls-tree", "--name-only", "origin/main", m.Dir+"/"); err == nil && code == 0 {
		for _, p := range strings.Split(listed, "\n") {
			if name := filepath.Base(p); rcDesignReviewNameRe.MatchString(name) {
				if content, ok := gitShow(ctx, dir, env, "origin/main", p); ok {
					reviewFiles[name] = content
				}
			}
		}
	}
	reviews := append(EasyReviewTexts(reviewFiles), in.Finals...)
	chkText, hasChk := gitShow(ctx, dir, env, "origin/main", m.Dir+"/check.sh")
	copies := make([]string, 0, 2)
	if hasTip {
		copies = append(copies, tipDoc)
	}
	if hasOrig {
		copies = append(copies, origDoc)
	}
	for _, text := range copies {
		f := cli.LenientFront(text)
		why := LightReason(LightFacts{
			Members: []LightMember{{
				Risk:        f["risk"],
				Doc:         text,
				DesignReady: f["design"] == "ready",
				Check:       chkText,
				HasCheck:    hasChk,
			}},
			DepsMet:        depsMet,
			HasDesignRev:   true,
			DesignReviewed: EasyHasDesignReview(reviewFiles),
			HasReviews:     true,
			Reviews:        reviews,
			HasChanged:     hasChanged,
			Changed:        changed,
			DiffWhy:        diffWhy,
		})
		if why != "" {
			return why
		}
	}
	return ""
}

// gitShow returns a file of a revision; false when it is not there.
func gitShow(ctx context.Context, dir string, env []string, ref, path string) (string, bool) {
	out, _, code, err := cli.GitRun(ctx, dir, env, "show", ref+":"+path)
	if err != nil || code != 0 {
		return "", false
	}
	return out, true
}

// LightGitOf evaluates light-path status and final-review Level raises for raft in dir (matching lightgit.of).
func LightGitOf(ctx context.Context, dir string, env []string, tracker *store.Tracker, raft store.Item) LightGitVerdict {
	return LightGitOfSince(ctx, dir, env, tracker, raft, 1)
}

// LightGitOfSince evaluates light-path status and Level raises using only final-review-NNN.md rounds >= minRound (F2).
func LightGitOfSince(ctx context.Context, dir string, env []string, tracker *store.Tracker, raft store.Item, minRound int) LightGitVerdict {
	diskDoc, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(raft.Doc)))
	originRaftDoc, hasOriginRaft := gitShow(ctx, dir, env, "origin/main", raft.Doc)
	claimed := (hasOriginRaft && cli.LenientFront(originRaftDoc)["light"] == "true") || cli.LenientFront(string(diskDoc))["light"] == "true"
	front := cli.LenientFront(string(diskDoc))

	members, _ := tracker.Members(raft.ID)
	layers := guardutil.LayersOf(ctx, dir, env, raft.ID)
	tip, base := "", ""
	if top, ok := guardutil.OrderedTopLayer(ctx, dir, env, tracker, raft.ID, layers); ok {
		tip, _ = guardutil.LayerTip(ctx, dir, env, top)
		base, _, _ = guardutil.RaftBase(ctx, dir, env, tracker, raft.ID)
	}
	finals := make([]string, 0)
	raftAbsDir := filepath.Join(dir, filepath.FromSlash(raft.Dir))
	if entries, rerr := os.ReadDir(raftAbsDir); rerr == nil {
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			if m := rcFinalReviewNameRe.FindStringSubmatch(e.Name()); m != nil {
				if n, nerr := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(e.Name(), "final-review-"), ".md")); nerr == nil && n >= minRound {
					names = append(names, e.Name())
				}
			}
		}
		sort.Strings(names)
		for _, name := range names {
			if raw, ferr := os.ReadFile(filepath.Join(raftAbsDir, name)); ferr == nil {
				finals = append(finals, string(raw))
			}
		}
	}

	why := "its raft document does not say light: true"
	if claimed {
		why = LightGitReason(ctx, dir, env, LightGitInput{Single: front["single"] == "true", Members: members, Base: base, Tip: tip, Finals: finals})
	}

	docs := make(map[string]string)
	for _, id := range frontmatter.IDList(front["issues"]) {
		docs[id] = ""
		if found, err := tracker.Find(id); err == nil && found != nil {
			if raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(found.Doc))); err == nil {
				docs[id] = string(raw)
			}
		}
	}
	levels, noted := MemberLevels(docs)
	by, levelProblem := stateutil.RaisedBy(finals, levels, noted)
	var raised map[string]string
	if levelProblem == "" && len(by) > 0 {
		raised = by
	}
	return LightGitVerdict{
		Light:        claimed && why == "",
		Why:          why,
		Claimed:      claimed,
		LevelProblem: levelProblem,
		Raised:       raised,
	}
}
