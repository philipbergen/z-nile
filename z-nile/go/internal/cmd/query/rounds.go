package query

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/frontmatter"
	"znile/internal/store"
)

// Finding describes one review finding ID and lowercased severity from a review markdown file.
type Finding struct {
	ID       string
	Severity string
}

// JudgedReview supplies the review, refute, and document texts for openlist evaluation.
type JudgedReview struct {
	Review     string
	Refute     string
	Doc        string
	ReviewName string
	RefuteName string
	IsBacklog  func(string) bool
}

// RoundLimits holds the maximum review rounds per stage and risk level.
type RoundLimits struct {
	Idea   int
	Design map[string]int
	Code   map[string]int
}

// RoundInfo summarizes the latest review round found for an item and review kind.
type RoundInfo struct {
	Number       int
	File         string
	Verdict      string
	Responded    bool
	Answered     bool
	Serious      bool
	SeriousCount int
	Malformed    string
	Open         string
}

// RoundStep describes the next review action computed by the rounds state machine.
type RoundStep struct {
	Kind      string
	Number    int
	Max       int
	Reason    string
	AtMaximum int
}

// GuessedBullet records one unruled Guessed line parsed under "## Open to the human".
type GuessedBullet struct {
	ID    string
	Issue string
	Guess string
}

var (
	ruledRe          = regexp.MustCompile(`Ruled \(user, [0-9]{4}-[0-9]{2}-[0-9]{2}\):`)
	guessedRe        = regexp.MustCompile(`Guessed \(agent, [0-9]{4}-[0-9]{2}-[0-9]{2}\):[ \t]*(.*)$`)
	openIssueGuessRe = regexp.MustCompile(`^([fdc][0-9]{4}) (G[0-9]+)$`)
	openOnlyGuessRe  = regexp.MustCompile(`^(G[0-9]+)$`)
	qualBulletRe     = regexp.MustCompile(`^- ([a-z-]+-[0-9]{3}) ([A-Z]+[0-9]+):`)
	plainFRe         = regexp.MustCompile(`^- (F[0-9]+):`)
	plainJCRe        = regexp.MustCompile(`^- (JC[0-9]+):`)
	fidOnlyRe        = regexp.MustCompile(`^F[0-9]+$`)
	jcidOnlyRe       = regexp.MustCompile(`^JC[0-9]+$`)
	stemNumRe        = regexp.MustCompile(`-([0-9]{3})$`)
	findingLineRe    = regexp.MustCompile(`\n###[ \t]+(F[0-9]+)([^\n]*)`)
	severityTagRe    = regexp.MustCompile(`^[ \t]*\[([A-Za-z]+)\]`)
	judgedFailRe     = regexp.MustCompile(`\n- JC([0-9]+):[ \t]*fail`)
	verdictLineRe    = regexp.MustCompile(`\n[Vv]erdict:[ \t]*([A-Za-z]+)`)
	conseqRe         = regexp.MustCompile(`consequences:[ \t]*\S`)
	deferStartRe     = regexp.MustCompile(`^deferred[ \t]`)
	deferTargetRe    = regexp.MustCompile(`^deferred[ \t]+([fdc][0-9]{4}):[ \t]*\S`)
	threeDigitMdRe   = regexp.MustCompile(`^([0-9]{3})\.md$`)
	anyDigitMdRe     = regexp.MustCompile(`^[0-9]+\.md$`)

	roundLevels = []string{"easy", "normal", "risky"}
	roundKinds  = map[string][2]string{
		"design": {"design-review-", "design-refute-"},
		"code":   {"review-", "refute-"},
		"final":  {"final-review-", "final-refute-"},
	}
)

func bulletID(line string) string {
	if m := qualBulletRe.FindStringSubmatch(line); m != nil {
		if fidOnlyRe.MatchString(m[2]) || jcidOnlyRe.MatchString(m[2]) {
			return m[1] + " " + m[2]
		}
	}
	if m := plainFRe.FindStringSubmatch(line); m != nil {
		return m[1]
	}
	if m := plainJCRe.FindStringSubmatch(line); m != nil {
		return m[1]
	}
	return ""
}

func bulletSet(section string) map[string]bool {
	out := make(map[string]bool)
	for _, line := range strings.Split(section, "\n") {
		if id := bulletID(line); id != "" {
			out[id] = true
		}
	}
	return out
}

func reviewStemAndNum(reviewName string) (stem string, num int, hasNum bool) {
	if !strings.HasSuffix(reviewName, ".md") {
		return "", 0, false
	}
	stem = strings.TrimSuffix(reviewName, ".md")
	if m := stemNumRe.FindStringSubmatch(stem); m != nil {
		if n, err := strconv.Atoi(m[1]); err == nil {
			return stem, n, true
		}
	}
	return stem, 0, false
}

func openKeyFor(have map[string]bool, reviewName, id string) string {
	stem, n, hasNum := reviewStemAndNum(reviewName)
	if stem != "" && have[stem+" "+id] {
		return stem + " " + id
	}
	if (!hasNum || n == 1) && have[id] {
		return id
	}
	return ""
}

func openLabelFor(reviewName, id string) string {
	stem, n, hasNum := reviewStemAndNum(reviewName)
	if stem != "" && hasNum && n > 1 {
		return stem + " " + id
	}
	return id
}

func openSectionOf(doc, heading string) (string, bool) {
	hay := "\n" + doc
	mark := "\n## " + heading
	s := strings.Index(hay, mark)
	if s < 0 {
		return "", false
	}
	body := s + len(mark)
	if nxt := strings.Index(hay[body:], "\n## "); nxt >= 0 {
		return hay[body : body+nxt], true
	}
	return hay[body:], true
}

// ParseFindings extracts every ### F<n> [<severity>] finding from review text (defaulting to "unrated").
func ParseFindings(review string) []Finding {
	matches := findingLineRe.FindAllStringSubmatch("\n"+review, -1)
	out := make([]Finding, 0, len(matches))
	for _, m := range matches {
		sev := "unrated"
		if sm := severityTagRe.FindStringSubmatch(m[2]); sm != nil {
			sev = strings.ToLower(sm[1])
		}
		out = append(out, Finding{ID: m[1], Severity: sev})
	}
	return out
}

// ParseJudgedFails returns every JC<n> criterion ruled fail in review text.
func ParseJudgedFails(review string) []string {
	matches := judgedFailRe.FindAllStringSubmatch("\n"+review, -1)
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		out = append(out, "JC"+m[1])
	}
	return out
}

func matchRefuteLine(refute, id string) (string, bool) {
	hay := "\n" + refute
	re := regexp.MustCompile(`\n-[ \t]+` + regexp.QuoteMeta(id) + `:[ \t]*([^\n]*)`)
	m := re.FindStringSubmatch(hay)
	if m == nil {
		return "", false
	}
	return m[1], true
}

// AnswerKind classifies the refute line for finding id as "fixed", "refuted", "deferred", "other", or "".
func AnswerKind(refute, id string) string {
	line, ok := matchRefuteLine(refute, id)
	if !ok {
		return ""
	}
	if strings.HasPrefix(line, "fixed") {
		return "fixed"
	}
	if strings.HasPrefix(line, "refuted") {
		return "refuted"
	}
	if line == "deferred" || deferStartRe.MatchString(line) {
		return "deferred"
	}
	return "other"
}

func openNeedsHuman(review, refute string) []string {
	out := make([]string, 0)
	for _, f := range ParseFindings(review) {
		kind := AnswerKind(refute, f.ID)
		if kind == "refuted" || (f.Severity == "high" && kind != "fixed") {
			out = append(out, f.ID)
		}
	}
	out = append(out, ParseJudgedFails(review)...)
	return out
}

// OpenPending returns bullet IDs under "## Open to the human" that have no Ruled (user, YYYY-MM-DD): line.
func OpenPending(doc string) []string {
	section, ok := openSectionOf(doc, "Open to the human")
	if !ok {
		return []string{}
	}
	pending := make([]string, 0)
	current := ""
	ruled := false
	flush := func() {
		if current != "" && !ruled {
			pending = append(pending, current)
		}
		current = ""
		ruled = false
	}
	for _, line := range strings.Split(section, "\n") {
		if id := bulletID(line); id != "" {
			flush()
			current = id
			ruled = ruledRe.MatchString(line)
		} else if current != "" && ruledRe.MatchString(line) {
			ruled = true
		}
	}
	flush()
	return pending
}

// OpenGuessed returns Guessed lines attached to unruled bullets under "## Open to the human".
func OpenGuessed(doc string) []GuessedBullet {
	section, ok := openSectionOf(doc, "Open to the human")
	if !ok {
		return nil
	}
	unruled := make(map[string]bool)
	for _, id := range OpenPending(doc) {
		unruled[id] = true
	}
	out := make([]GuessedBullet, 0)
	current := ""
	for _, line := range strings.Split(section, "\n") {
		if id := bulletID(line); id != "" {
			current = id
		}
		if current != "" && unruled[current] {
			if m := guessedRe.FindStringSubmatch(line); m != nil {
				said := strings.TrimSpace(m[1])
				issue := ""
				guess := ""
				if im := openIssueGuessRe.FindStringSubmatch(said); im != nil {
					issue = im[1]
					guess = im[2]
				} else if gm := openOnlyGuessRe.FindStringSubmatch(said); gm != nil {
					guess = gm[1]
				}
				out = append(out, GuessedBullet{ID: current, Issue: issue, Guess: guess})
			}
		}
	}
	return out
}

// OpenGuessedWords returns the raw words after the colon of bullet id's Guessed line.
func OpenGuessedWords(doc, id string) string {
	section, _ := openSectionOf(doc, "Open to the human")
	current := ""
	for _, line := range strings.Split(section, "\n") {
		if bid := bulletID(line); bid != "" {
			current = bid
		}
		if current == id {
			if m := guessedRe.FindStringSubmatch(line); m != nil {
				return strings.TrimSpace(m[1])
			}
		}
	}
	return ""
}

// OpenWaiting returns bullet IDs under "## Open to the human" that have neither a Ruled nor a Guessed line.
func OpenWaiting(doc string) []string {
	section, ok := openSectionOf(doc, "Open to the human")
	if !ok {
		return []string{}
	}
	pending := OpenPending(doc)
	unruled := make(map[string]bool, len(pending))
	for _, id := range pending {
		unruled[id] = true
	}
	guessed := make(map[string]bool)
	current := ""
	for _, line := range strings.Split(section, "\n") {
		if id := bulletID(line); id != "" {
			current = id
		}
		if current != "" && unruled[current] && guessedRe.MatchString(line) {
			guessed[current] = true
		}
	}
	out := make([]string, 0, len(pending))
	for _, id := range pending {
		if !guessed[id] {
			out = append(out, id)
		}
	}
	return out
}

// OpenProblem returns a refusal when review/refute has a finding needing the human that is missing or waiting in doc.
func OpenProblem(review, refute, doc, reviewName string) string {
	need := openNeedsHuman(review, refute)
	if len(need) == 0 {
		return ""
	}
	section, _ := openSectionOf(doc, "Open to the human")
	have := bulletSet(section)
	unruled := make(map[string]bool)
	for _, id := range OpenWaiting(doc) {
		unruled[id] = true
	}
	missing := make([]string, 0)
	for _, id := range need {
		key := openKeyFor(have, reviewName, id)
		if key == "" || unruled[key] {
			missing = append(missing, openLabelFor(reviewName, id))
		}
	}
	if len(missing) == 0 {
		return ""
	}
	return fmt.Sprintf("open to the human (%s): record each under ## Open to the human with Ruled (user, YYYY-MM-DD):", strings.Join(missing, ", "))
}

// Unresponded returns a refusal message if any finding in p.Review lacks a valid answer, or "" when responded.
func Unresponded(p JudgedReview) string {
	humanSection := ""
	if s, ok := openSectionOf(p.Doc, "Open to the human"); ok {
		if strings.HasPrefix(s, "\n") {
			humanSection = s[1:]
		} else {
			humanSection = s
		}
	}
	inHuman := bulletSet(humanSection)
	pendingSet := make(map[string]bool)
	for _, fid := range OpenPending(p.Doc) {
		pendingSet[fid] = true
	}

	missing := make([]string, 0)
	invalid := make([]string, 0)
	matches := findingLineRe.FindAllStringSubmatch("\n"+p.Review, -1)
	for _, m := range matches {
		id, rest := m[1], m[2]
		line, hasLine := matchRefuteLine(p.Refute, id)
		if hasLine && strings.HasPrefix(line, "fixed") {
			tail := ""
			if len(line) > 5 {
				tail = line[5:]
			}
			if !conseqRe.MatchString(tail) {
				invalid = append(invalid, fmt.Sprintf(`%s: a fixed answer needs "; consequences: <what the fix could break, and how that was checked, or none>"`, id))
			}
			continue
		}
		if hasLine && strings.HasPrefix(line, "refuted") {
			continue
		}
		key := openKeyFor(inHuman, p.ReviewName, id)
		if key != "" && !pendingSet[key] {
			continue
		}
		if !hasLine || (line != "deferred" && !deferStartRe.MatchString(line)) {
			if key != "" && pendingSet[key] {
				continue
			}
			missing = append(missing, id)
			continue
		}
		rating := "unrated"
		if sm := severityTagRe.FindStringSubmatch(rest); sm != nil {
			rating = strings.ToLower(sm[1])
		}
		tm := deferTargetRe.FindStringSubmatch(line)
		if tm == nil {
			invalid = append(invalid, fmt.Sprintf(`%s: deferred needs "<issue id>: <why>"`, id))
		} else if rating != "medium" && rating != "low" {
			invalid = append(invalid, fmt.Sprintf("%s is %s: only a medium or low finding can be deferred", id, rating))
		} else if p.IsBacklog == nil || !p.IsBacklog(tm[1]) {
			invalid = append(invalid, fmt.Sprintf("%s: %s is not a backlog issue", id, tm[1]))
		}
	}
	if len(missing) > 0 {
		return fmt.Sprintf("%s findings not answered in %s: %s", p.ReviewName, p.RefuteName, strings.Join(missing, ", "))
	}
	if len(invalid) > 0 {
		return fmt.Sprintf("%s: %s", p.RefuteName, strings.Join(invalid, "; "))
	}
	return ""
}

// Unanswered returns a refusal message if the review round is not closed (responses + rulings), or "" when closed.
func Unanswered(p JudgedReview) string {
	if open := Unresponded(p); open != "" {
		return open
	}
	verdict := VerdictOf(p.Review)
	findings := ParseFindings(p.Review)
	if gap := OpenProblem(p.Review, p.Refute, p.Doc, p.ReviewName); gap != "" {
		return fmt.Sprintf("%s %s", p.ReviewName, gap)
	}
	if len(findings) == 0 && len(ParseJudgedFails(p.Review)) == 0 {
		if verdict == "" {
			return fmt.Sprintf("%s has no Verdict line and no findings", p.ReviewName)
		}
		return fmt.Sprintf("%s Verdict is %s, not approve", p.ReviewName, verdict)
	}
	return ""
}

// ParseRiskLevel validates a risk frontmatter string, defaulting empty to "normal".
func ParseRiskLevel(value string) (string, error) {
	if value == "" {
		return "normal", nil
	}
	if slices.Contains(roundLevels, value) {
		return value, nil
	}
	return "", fmt.Errorf("risk is %s: easy, normal or risky", value)
}

// HighestLevel returns the highest risk level among levels, defaulting to "normal" when empty.
func HighestLevel(levels []string) string {
	if slices.Contains(levels, "risky") {
		return "risky"
	}
	if slices.Contains(levels, "normal") {
		return "normal"
	}
	if slices.Contains(levels, "easy") {
		return "easy"
	}
	return "normal"
}

// LevelForMembers computes the highest risk level from member risks with a "normal" floor when unreadable > 0.
func LevelForMembers(risks []string, unreadable int) (string, error) {
	levels := make([]string, 0, len(risks)+1)
	if unreadable > 0 {
		levels = append(levels, "normal")
	}
	for _, r := range risks {
		lvl, err := ParseRiskLevel(r)
		if err != nil {
			return "", err
		}
		levels = append(levels, lvl)
	}
	return HighestLevel(levels), nil
}

// LatestRound evaluates the highest 3-digit review round of kind present in files, or nil when none exists.
func LatestRound(files map[string]string, kind, doc string, isBacklog func(string) bool) *RoundInfo {
	prefixes, ok := roundKinds[kind]
	if !ok {
		return nil
	}
	reviewPrefix, refutePrefix := prefixes[0], prefixes[1]
	best := 0
	bestName := ""
	stray := ""

	for _, name := range sortedMapKeys(files) {
		if !strings.HasPrefix(name, reviewPrefix) {
			continue
		}
		rest := name[len(reviewPrefix):]
		if m := threeDigitMdRe.FindStringSubmatch(rest); m != nil {
			if n, err := strconv.Atoi(m[1]); err == nil && n > best {
				best = n
				bestName = name
			}
		} else if anyDigitMdRe.MatchString(rest) {
			stray = name
		}
	}

	if best == 0 {
		if stray != "" {
			return &RoundInfo{
				Number:    0,
				File:      stray,
				Malformed: fmt.Sprintf("%s is not named %sNNN.md with three digits, so it is no review round: rename it or redo the round", stray, reviewPrefix),
			}
		}
		return nil
	}

	review := files[bestName]
	refuteName := fmt.Sprintf("%s%03d.md", refutePrefix, best)
	verdict := VerdictOf(review)
	findings := ParseFindings(review)
	seriousCount := 0
	for _, f := range findings {
		if f.Severity != "low" {
			seriousCount++
		}
	}
	malformed := ""
	if len(findings) == 0 && len(ParseJudgedFails(review)) == 0 && !VerdictApproves(verdict) {
		if verdict == "" {
			malformed = fmt.Sprintf("%s has no Verdict line and no findings: fix the file or redo the round", bestName)
		} else {
			malformed = fmt.Sprintf("%s has a %s verdict and no findings: fix the file or redo the round", bestName, verdict)
		}
	}
	judged := JudgedReview{
		Review:     review,
		Refute:     files[refuteName],
		Doc:        doc,
		ReviewName: bestName,
		RefuteName: refuteName,
		IsBacklog:  isBacklog,
	}
	open := Unanswered(judged)
	return &RoundInfo{
		Number:       best,
		File:         bestName,
		Verdict:      verdict,
		Responded:    Unresponded(judged) == "",
		Answered:     open == "",
		Serious:      seriousCount > 0,
		SeriousCount: seriousCount,
		Malformed:    malformed,
		Open:         open,
	}
}

// VerdictOf returns the word of a review's Verdict line, "" when it has none.
func VerdictOf(review string) string {
	if m := verdictLineRe.FindStringSubmatch("\n" + review); m != nil {
		return m[1]
	}
	return ""
}

// VerdictApproves reports whether a review's Verdict word approves: exactly "approve", as legacy Luau compares it.
func VerdictApproves(verdict string) bool { return verdict == "approve" }

// NextRoundStep computes the next review step from the latest round and maximum allowed rounds.
func NextRoundStep(latest *RoundInfo, max int) RoundStep {
	if latest == nil {
		return RoundStep{Kind: "file", Number: 1, Max: max}
	}
	n := latest.Number
	if latest.Malformed != "" {
		return RoundStep{Kind: "malformed", Number: n, Max: max, Reason: latest.Malformed}
	}
	if VerdictApproves(latest.Verdict) {
		return RoundStep{Kind: "settled", Number: n, Max: max}
	}
	if !latest.Responded {
		return RoundStep{Kind: "answer", Number: n, Max: max}
	}
	if latest.Serious && n < max {
		return RoundStep{Kind: "file", Number: n + 1, Max: max}
	}
	if !latest.Answered {
		openMsg := latest.Open
		if openMsg == "" {
			openMsg = "open"
		}
		return RoundStep{
			Kind:   "rule",
			Number: n,
			Max:    max,
			Reason: fmt.Sprintf("%s: list what is refuted or still open under ## Open to the human, with the qualified id, and have it ruled or recorded as a guess (%s)", latest.File, openMsg),
		}
	}
	atMax := 0
	if latest.Serious {
		atMax = latest.SeriousCount
	}
	return RoundStep{
		Kind:      "settled",
		Number:    n,
		Max:       max,
		AtMaximum: atMax,
	}
}

// FormatRoundLine renders the one-line status string printed by ./zn rounds.
func FormatRoundLine(id, kind string, step RoundStep, latest *RoundInfo) string {
	prefixes := roundKinds[kind]
	reviewPrefix, refutePrefix := prefixes[0], prefixes[1]
	num := fmt.Sprintf("%03d", step.Number)
	ofMax := fmt.Sprintf(" of at most %d", step.Max)

	if step.Kind == "file" && kind == "code" {
		if latest == nil {
			return fmt.Sprintf("%s code: no per-layer code review was filed (none is since c0458: the final review is the one review, ./zn rounds %s --kind final)", id, id)
		}
		return fmt.Sprintf("%s code: round %d answered, history only (no further per-layer round is filed since c0458: ./zn rounds %s --kind final)", id, latest.Number, id)
	}
	if step.Kind == "file" {
		if latest == nil {
			return fmt.Sprintf("%s %s: no review yet; run %s review round 1%s", id, kind, kind, ofMax)
		}
		return fmt.Sprintf("%s %s: round %d answered; run %s review round %d%s", id, kind, latest.Number, kind, step.Number, ofMax)
	}
	if step.Kind == "answer" {
		return fmt.Sprintf("%s %s: answer %s%s.md in %s%s.md (every finding gets a line)", id, kind, reviewPrefix, num, refutePrefix, num)
	}
	if step.Kind == "malformed" || step.Kind == "rule" {
		return fmt.Sprintf("%s %s: %s", id, kind, step.Reason)
	}
	if step.AtMaximum > 0 {
		stage := "build"
		if kind == "design" {
			stage = "design"
		}
		return fmt.Sprintf("%s %s: %s%s.md settled at the maximum (round %d of %d) with %d serious findings answered: record it as a guess (./zn guess %s --step %s) so the owner sees it at approval", id, kind, reviewPrefix, num, step.Number, step.Max, step.AtMaximum, id, stage)
	}
	return fmt.Sprintf("%s %s: settled at round %d", id, kind, step.Number)
}

// ParseModelsRounds parses a .models.toml file and returns its validated [rounds] leaf overrides.
func ParseModelsRounds(text, path string) (map[string]int, error) {
	return guardutil.ParseRounds(text, path)
}

// WalkModelsRoundsAt walks .models.toml layers from repo root down to dir and merges [rounds] overrides onto defaults.
func WalkModelsRoundsAt(dir string, read func(rel string) (string, bool)) (RoundLimits, error) {
	limits, err := guardutil.WalkRoundsAt(dir, read)
	if err != nil {
		return RoundLimits{}, err
	}
	return RoundLimits{
		Idea:   limits.Idea,
		Design: limits.Design,
		Code:   limits.Code,
	}, nil
}

// ItemRiskLevel resolves an issue's or raft's risk level from disk, enforcing the normal floor on unreadable raft members.
func ItemRiskLevel(dir string, tracker *store.Tracker, item *store.Item) (string, error) {
	docPath := filepath.Join(dir, filepath.FromSlash(item.Doc))
	risks := make([]string, 0)
	unreadable := 0
	owners := []string{item.ID}
	if item.Kind == store.KindRaft {
		if isFile(docPath) {
			raw, err := os.ReadFile(docPath)
			if err != nil {
				return "", err
			}
			owners = frontmatter.IDList(cli.LenientFront(string(raw))["issues"])
		} else {
			owners = nil
			unreadable++
		}
	}
	for _, owner := range owners {
		var own *store.Item
		if owner == item.ID {
			own = item
		} else {
			found, err := tracker.Find(owner)
			if err != nil {
				return "", err
			}
			own = found
		}
		if own != nil {
			ownDoc := filepath.Join(dir, filepath.FromSlash(own.Doc))
			if isFile(ownDoc) {
				raw, err := os.ReadFile(ownDoc)
				if err != nil {
					return "", err
				}
				risk := cli.LenientFront(string(raw))["risk"]
				if _, err := ParseRiskLevel(risk); err != nil {
					return "", fmt.Errorf("%s: %s", owner, err.Error())
				}
				risks = append(risks, risk)
				continue
			}
		}
		unreadable++
	}
	return LevelForMembers(risks, unreadable)
}

// StepFor returns the step that item's reviews of a kind stand at, and the latest round, with the item's files read under dir. limitsOf gives
// the rounds allowed in the item's folder. A bad risk: is an error.
func StepFor(dir string, tracker *store.Tracker, item *store.Item, kind string, limitsOf func(itemDir string) (RoundLimits, error)) (RoundStep, *RoundInfo, error) {
	level, err := ItemRiskLevel(dir, tracker, item)
	if err != nil {
		return RoundStep{}, nil, err
	}
	limits, err := limitsOf(item.Dir)
	if err != nil {
		return RoundStep{}, nil, err
	}
	most := limits.Code[level]
	if kind == "design" {
		most = limits.Design[level]
	}
	doc := ""
	if raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(item.Doc))); err == nil {
		doc = string(raw)
	}
	files := make(map[string]string)
	for _, prefix := range roundKinds[kind] {
		maps.Copy(files, FilesWith(filepath.Join(dir, filepath.FromSlash(item.Dir)), prefix))
	}
	latest := LatestRound(files, kind, doc, func(issueID string) bool {
		found, err := tracker.Find(issueID)
		return err == nil && found != nil && found.Kind == store.KindIssue && found.State == store.StateBacklog
	})
	return NextRoundStep(latest, most), latest, nil
}

// FilesWith returns the files of dir whose names start with prefix, name -> text.
func FilesWith(dir, prefix string) map[string]string {
	out := make(map[string]string)
	entries, _ := os.ReadDir(dir) // no folder, no files
	for _, e := range entries {
		path := filepath.Join(dir, e.Name())
		if !strings.HasPrefix(e.Name(), prefix) || !isFile(path) {
			continue
		}
		if raw, err := os.ReadFile(path); err == nil {
			out[e.Name()] = string(raw)
		}
	}
	return out
}

// RunRounds prints the current review-round status line for an issue or raft using origin/main .models.toml limits.
func RunRounds(ctx context.Context, pos []string, flagOpts map[string][]string, opts Options) error {
	opts = opts.normalized()
	if len(pos) == 0 {
		return engineErr(errors.New("usage: rounds <issue-or-raft-id> [--kind design|code|final]"))
	}
	id := pos[0]
	tracker, err := store.OpenTracker(opts.Dir)
	if err != nil {
		return engineErr(err)
	}
	item, err := tracker.Get(id)
	if err != nil {
		return engineErr(err)
	}
	kind := "design"
	if item.Kind == store.KindRaft {
		kind = "final"
	}
	if vals, ok := flagOpts["--kind"]; ok && len(vals) > 0 && vals[0] != "" {
		kind = vals[0]
	} else if ok && len(vals) > 0 && vals[0] == "" {
		kind = ""
	}
	if _, validKind := roundKinds[kind]; !validKind {
		return engineErr(fmt.Errorf("rounds: --kind is design, code or final, not %s", kind))
	}

	step, latest, err := StepFor(opts.Dir, tracker, item, kind, func(itemDir string) (RoundLimits, error) {
		return WalkModelsRoundsAt(itemDir, func(rel string) (string, bool) {
			out, _, code, rerr := cli.GitRun(ctx, opts.Dir, opts.Env, "show", "origin/main:"+rel)
			return out, rerr == nil && code == 0
		})
	})
	if err != nil {
		return engineErr(err)
	}
	line := strings.TrimRight(FormatRoundLine(id, kind, step, latest), " \t\r\n")
	fmt.Fprintln(opts.Stdout, line)
	return nil
}
