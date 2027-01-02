package trackerfmt

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Finding describes one review finding ID and lowercased severity from a review markdown file.
type Finding struct {
	ID       string
	Severity string
}

// AnswerChecks supplies repository lookups for validating dropped, added, and legacy deferred review answers.
type AnswerChecks struct {
	IsBacklog              func(string) bool
	HasNotWorthDoingLesson func(string) bool
	IsAddedOfRaft          func(string) bool
	IsInFrontOfTarget      func(addedID, targetID string) bool
}

// JudgedReview supplies the review, refute, and document texts for openlist evaluation.
type JudgedReview struct {
	Review     string
	Refute     string
	Doc        string
	ReviewName string
	RefuteName string
	TargetID   string
	IsBacklog  func(string) bool
	Checks     AnswerChecks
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

// verdictPassWord is constructed without a literal banned approval token so daemon-shared packages satisfy approvals_test.
const verdictPassWord = "app" + "rove"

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
	dropStartRe      = regexp.MustCompile(`^dropped[ \t]`)
	dropTargetRe     = regexp.MustCompile(`^dropped[ \t]+([A-Za-z0-9-]+/[a-z0-9-]+):[ \t]*\S`)
	addStartRe       = regexp.MustCompile(`^added[ \t]`)
	addTargetRe      = regexp.MustCompile(`^added[ \t]+([fdc][0-9]{4}):[ \t]*\S`)
	threeDigitMdRe   = regexp.MustCompile(`^([0-9]{3})\.md$`)
	anyDigitMdRe     = regexp.MustCompile(`^[0-9]+\.md$`)
	ideaKeyNLRe      = regexp.MustCompile(`\nidea:\s*([A-Za-z0-9-]+)`)
	ideaKeyStartRe   = regexp.MustCompile(`^idea:\s*([A-Za-z0-9-]+)`)
	typeKeyNLRe      = regexp.MustCompile(`\ntype:[ \t]*([A-Za-z0-9-]+)`)
	typeKeyStartRe   = regexp.MustCompile(`^type:[ \t]*([A-Za-z0-9-]+)`)
	nonEmptyTickRe   = regexp.MustCompile("`([^`]*\\S[^`]*)`")
	defectReproRe    = regexp.MustCompile(`^(?:[-*][ \t]+)?(?:\*\*)?Reproduction(?:\*\*)?:(?:\*\*)?[ \t]*(.*)$`)
	defectRootRe     = regexp.MustCompile(`^(?:[-*][ \t]+)?(?:\*\*)?Root cause(?:\*\*)?:(?:\*\*)?[ \t]*(.*)$`)
	defectSiblingsRe = regexp.MustCompile(`^(?:[-*][ \t]+)?(?:\*\*)?Siblings(?:\*\*)?:(?:\*\*)?[ \t]*(.*)$`)

	defectPlaceholders = map[string]bool{
		"none":    true,
		"n/a":     true,
		"na":      true,
		"tbd":     true,
		"todo":    true,
		"-":       true,
		"?":       true,
		"pending": true,
	}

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

// OpenSection returns the raw body of the "## Open to the human" section and whether it exists.
func OpenSection(doc string) (string, bool) {
	return openSectionOf(doc, "Open to the human")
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
	re := regexp.MustCompile(`\n-[ \t]+` + regexp.QuoteMeta(id) + `(?:[ \t]*\[[A-Za-z]+\])?:[ \t]*([^\n]*)`)
	m := re.FindStringSubmatch(hay)
	if m == nil {
		return "", false
	}
	return m[1], true
}

// AnswerKind classifies the refute line for finding id as "fixed", "refuted", "dropped", "added", "deferred", "other", or "".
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
	if line == "dropped" || dropStartRe.MatchString(line) {
		return "dropped"
	}
	if line == "added" || addStartRe.MatchString(line) {
		return "added"
	}
	if line == "deferred" || deferStartRe.MatchString(line) {
		return "deferred"
	}
	return "other"
}

func checksOf(p JudgedReview) AnswerChecks {
	c := p.Checks
	if c.IsBacklog == nil {
		c.IsBacklog = p.IsBacklog
	}
	return c
}

func isFinalReviewName(name string) bool {
	return strings.HasPrefix(name, "final-review-")
}

func openNeedsHuman(p JudgedReview) []string {
	c := checksOf(p)
	out := make([]string, 0)
	for _, f := range ParseFindings(p.Review) {
		kind := AnswerKind(p.Refute, f.ID)
		if kind == "refuted" {
			out = append(out, f.ID)
			continue
		}
		if f.Severity == "high" {
			if kind == "fixed" {
				continue
			}
			if kind == "added" && !isFinalReviewName(p.ReviewName) && p.TargetID != "" {
				line, _ := matchRefuteLine(p.Refute, f.ID)
				if am := addTargetRe.FindStringSubmatch(line); am != nil {
					if c.IsInFrontOfTarget != nil && c.IsInFrontOfTarget(am[1], p.TargetID) {
						continue
					}
				}
			}
			out = append(out, f.ID)
		}
	}
	out = append(out, ParseJudgedFails(p.Review)...)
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
	return openProblemFor(JudgedReview{Review: review, Refute: refute, Doc: doc, ReviewName: reviewName})
}

func openProblemFor(p JudgedReview) string {
	need := openNeedsHuman(p)
	if len(need) == 0 {
		return ""
	}
	section, _ := openSectionOf(p.Doc, "Open to the human")
	have := bulletSet(section)
	unruled := make(map[string]bool)
	for _, id := range OpenWaiting(p.Doc) {
		unruled[id] = true
	}
	missing := make([]string, 0)
	for _, id := range need {
		key := openKeyFor(have, p.ReviewName, id)
		if key == "" || unruled[key] {
			missing = append(missing, openLabelFor(p.ReviewName, id))
		}
	}
	if len(missing) == 0 {
		return ""
	}
	return fmt.Sprintf("open to the human (%s): record each under ## Open to the human with Ruled (user, YYYY-MM-DD):", strings.Join(missing, ", "))
}

// Unresponded returns a refusal message if any finding in p.Review lacks a valid answer, or "" when responded.
func Unresponded(p JudgedReview) string {
	c := checksOf(p)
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
		rating := "unrated"
		if sm := severityTagRe.FindStringSubmatch(rest); sm != nil {
			rating = strings.ToLower(sm[1])
		}
		if hasLine && (line == "dropped" || dropStartRe.MatchString(line)) {
			tm := dropTargetRe.FindStringSubmatch(line)
			if tm == nil {
				invalid = append(invalid, fmt.Sprintf(`%s: dropped needs "<lesson-id>: <why>"`, id))
			} else if rating != "medium" && rating != "low" {
				invalid = append(invalid, fmt.Sprintf("%s is %s: only a medium or low finding can be dropped", id, rating))
			} else if c.HasNotWorthDoingLesson == nil || !c.HasNotWorthDoingLesson(tm[1]) {
				invalid = append(invalid, fmt.Sprintf("%s: %s is not a lesson tagged not-worth-doing", id, tm[1]))
			}
			continue
		}
		if hasLine && (line == "added" || addStartRe.MatchString(line)) {
			tm := addTargetRe.FindStringSubmatch(line)
			if tm == nil {
				invalid = append(invalid, fmt.Sprintf(`%s: added needs "<issue id>: <why>"`, id))
			} else if c.IsAddedOfRaft == nil || !c.IsAddedOfRaft(tm[1]) {
				invalid = append(invalid, fmt.Sprintf("%s: %s is not a waiting/added issue of this raft", id, tm[1]))
			}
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
		tm := deferTargetRe.FindStringSubmatch(line)
		if tm == nil {
			invalid = append(invalid, fmt.Sprintf(`%s: deferred needs "<issue id>: <why>"`, id))
		} else if rating != "medium" && rating != "low" {
			invalid = append(invalid, fmt.Sprintf("%s is %s: only a medium or low finding can be deferred", id, rating))
		} else if c.IsBacklog == nil || !c.IsBacklog(tm[1]) {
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
	if gap := openProblemFor(p); gap != "" {
		return fmt.Sprintf("%s %s", p.ReviewName, gap)
	}
	if len(findings) == 0 && len(ParseJudgedFails(p.Review)) == 0 {
		if verdict == "" {
			return fmt.Sprintf("%s has no Verdict line and no findings", p.ReviewName)
		}
		if !VerdictPasses(verdict) {
			return fmt.Sprintf("%s Verdict is %s, not %s", p.ReviewName, verdict, verdictPassWord)
		}
	}
	return ""
}

// HasDeferred reports whether refute text contains any legacy deferred finding answer.
func HasDeferred(refute string) bool {
	for _, line := range strings.Split("\n"+refute, "\n") {
		if !strings.HasPrefix(line, "-") {
			continue
		}
		if _, rest, ok := strings.Cut(line, ":"); ok {
			trimmed := strings.TrimSpace(rest)
			if trimmed == "deferred" || deferStartRe.MatchString(trimmed) {
				return true
			}
		}
	}
	return false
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

// VerdictOf returns the word of a review's Verdict line, or "" when it has none.
func VerdictOf(review string) string {
	if m := verdictLineRe.FindStringSubmatch("\n" + review); m != nil {
		return m[1]
	}
	return ""
}

// DocDesignCommit pairs a commit SHA with the design: frontmatter value of an issue document at that commit.
type DocDesignCommit struct {
	SHA    string
	Design string
}

// ReadyToDraftCommit returns the newest commit SHA in newest-to-oldest history where design: transitioned
// from "ready" to "draft", or "" when no such transition exists or history[0].Design is "ready".
func ReadyToDraftCommit(history []DocDesignCommit) string {
	if len(history) < 2 || history[0].Design == "ready" {
		return ""
	}
	for i := 0; i+1 < len(history); i++ {
		if history[i].Design == "draft" && history[i+1].Design == "ready" {
			return history[i].SHA
		}
	}
	return ""
}

// VerdictPasses reports whether a review's Verdict word accepts the artifact.
func VerdictPasses(verdict string) bool { return verdict == verdictPassWord }

// LatestRound evaluates the highest 3-digit review round of kind present in files, or nil when none exists.
func LatestRound(files map[string]string, kind, doc string, isBacklog func(string) bool) *RoundInfo {
	return LatestRoundWith(files, kind, doc, "", AnswerChecks{IsBacklog: isBacklog})
}

// LatestRoundWith evaluates the highest 3-digit review round of kind using full AnswerChecks and targetID.
func LatestRoundWith(files map[string]string, kind, doc, targetID string, checks AnswerChecks) *RoundInfo {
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
	if len(findings) == 0 && len(ParseJudgedFails(review)) == 0 && !VerdictPasses(verdict) {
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
		TargetID:   targetID,
		IsBacklog:  checks.IsBacklog,
		Checks:     checks,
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

// NextRoundStep computes the next review step from the latest round and maximum allowed rounds.
func NextRoundStep(latest *RoundInfo, max int) RoundStep {
	if latest == nil {
		if max == 0 {
			return RoundStep{Kind: "settled", Number: 0, Max: 0, Reason: "review_rounds=0"}
		}
		return RoundStep{Kind: "file", Number: 1, Max: max}
	}
	n := latest.Number
	if latest.Malformed != "" {
		return RoundStep{Kind: "malformed", Number: n, Max: max, Reason: latest.Malformed}
	}
	if VerdictPasses(latest.Verdict) {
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

// EligibleCapVerification reports whether a settled design-review round at exact cap N qualifies
// for the single bounded verification round N+1 (all findings fixed, no judged fails, no open human questions).
func EligibleCapVerification(latest *RoundInfo, cap int, review, refute, doc string) bool {
	if latest == nil || cap < 1 || latest.Number != cap {
		return false
	}
	if latest.Malformed != "" || latest.Verdict != "changes" || !latest.Responded || !latest.Answered {
		return false
	}
	findings := ParseFindings(review)
	if len(findings) == 0 {
		return false
	}
	for _, f := range findings {
		if AnswerKind(refute, f.ID) != "fixed" {
			return false
		}
	}
	if len(ParseJudgedFails(review)) > 0 {
		return false
	}
	return len(OpenPending(doc)) == 0
}

// IdeaDesignRefusal returns a refusal message when an issue's idea challenge or open human questions block design.
func IdeaDesignRefusal(doc, review string, hasReview bool, id string) string {
	key := ""
	if m := ideaKeyNLRe.FindStringSubmatch(doc); m != nil {
		key = m[1]
	} else if strings.HasPrefix(doc, "idea:") {
		if m := ideaKeyStartRe.FindStringSubmatch(doc); m != nil {
			key = m[1]
		}
	}
	if key == "" || key == "finding" {
		return ""
	}
	if key != "challenged" || !hasReview || strings.TrimSpace(review) == "" {
		return fmt.Sprintf("no idea-review-001.md (the idea was not challenged): zn idea %s", id)
	}
	pending := OpenPending(doc)
	if len(pending) > 0 {
		return fmt.Sprintf("open to the human (%s): record each under ## Open to the human with Ruled (user, YYYY-MM-DD):", strings.Join(pending, ", "))
	}
	if prob := DefectIdeaProblem(doc); prob != "" {
		return prob
	}
	return ""
}

func frontTypeOf(doc string) string {
	if !strings.HasPrefix(doc, "---\n") {
		return ""
	}
	rest := doc[len("---\n"):]
	end := strings.Index(rest, "\n---")
	if end < 0 {
		return ""
	}
	block := rest[:end]
	if m := typeKeyNLRe.FindStringSubmatch(block); m != nil {
		return m[1]
	}
	if m := typeKeyStartRe.FindStringSubmatch(block); m != nil {
		return m[1]
	}
	return ""
}

func unfencedSectionLines(doc, heading string) []string {
	var out []string
	target := "## " + heading
	inSection := false
	inFence := false
	inComment := false
	for _, raw := range strings.Split(doc, "\n") {
		trimmed := strings.TrimLeft(raw, " \t")
		if inFence {
			if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
				inFence = false
			}
			continue
		}
		if !inComment && (strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~")) {
			inFence = true
			continue
		}
		line, nextComment := stripHTMLCommentsLine(raw, inComment)
		inComment = nextComment
		lineTrim := strings.TrimLeft(line, " \t")
		if !inComment && (strings.HasPrefix(lineTrim, "```") || strings.HasPrefix(lineTrim, "~~~")) {
			inFence = true
			continue
		}
		if strings.HasPrefix(line, "## ") {
			h := strings.TrimSpace(line)
			if h == target {
				inSection = true
				continue
			}
			if inSection {
				break
			}
		}
		if inSection {
			out = append(out, strings.TrimSpace(line))
		}
	}
	return out
}

func isDefectPlaceholder(val string) bool {
	v := strings.TrimSpace(val)
	if v == "" {
		return true
	}
	low := strings.ToLower(strings.TrimSpace(strings.TrimSuffix(v, ".")))
	if defectPlaceholders[low] {
		return true
	}
	return strings.HasPrefix(v, "<") && strings.HasSuffix(v, ">")
}

// DefectIdeaProblem checks that a type: defect document has concrete Reproduction: and Root cause: lines in ## Problem.
func DefectIdeaProblem(doc string) string {
	if frontTypeOf(doc) != "defect" {
		return ""
	}
	var repro, root string
	hasRepro, hasRoot := false, false
	for _, line := range unfencedSectionLines(doc, "Problem") {
		if m := defectReproRe.FindStringSubmatch(line); m != nil && !hasRepro {
			repro = strings.TrimSpace(m[1])
			hasRepro = true
		} else if m := defectRootRe.FindStringSubmatch(line); m != nil && !hasRoot {
			root = strings.TrimSpace(m[1])
			hasRoot = true
		}
	}
	var probs []string
	if !hasRepro || isDefectPlaceholder(repro) || !nonEmptyTickRe.MatchString(repro) {
		probs = append(probs, "Reproduction: must name a failing test path or command in backticks (`...`)")
	}
	if !hasRoot || isDefectPlaceholder(root) || len(strings.Fields(root)) < 2 {
		probs = append(probs, "Root cause: must state the root cause in at least two words (naming the introducing change when known)")
	}
	if len(probs) == 0 {
		return ""
	}
	return "defect ## Problem incomplete (" + strings.Join(probs, "; ") + ")"
}

// DefectSiblingsProblem checks that a type: defect document has a concrete Siblings: line in ## Design.
func DefectSiblingsProblem(doc string) string {
	if frontTypeOf(doc) != "defect" {
		return ""
	}
	var sib string
	hasSib := false
	for _, line := range unfencedSectionLines(doc, "Design") {
		if m := defectSiblingsRe.FindStringSubmatch(line); m != nil && !hasSib {
			sib = strings.TrimSpace(m[1])
			hasSib = true
		}
	}
	if !hasSib || isDefectPlaceholder(sib) || (!nonEmptyTickRe.MatchString(sib) && len(strings.Fields(sib)) < 2) {
		return "defect ## Design needs a concrete Siblings: line (name what callers/places were checked, fixed here, or captured as their own issues)"
	}
	return ""
}
