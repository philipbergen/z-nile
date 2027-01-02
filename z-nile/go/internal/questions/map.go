// Package questions parses, classifies, orders, and renders open dispatch and review questions (f0730).
// It is pure over text inputs and performs no filesystem, git, or process I/O.
package questions

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"znile/internal/trackerfmt"
)

// SourceKind identifies where an open question originated.
type SourceKind string

const (
	// SourceDispatch marks a question read from .cache/dispatch/<id>/questions.md.
	SourceDispatch SourceKind = "dispatch"
	// SourceOpenHuman marks a bullet read from "## Open to the human" in a tracker document.
	SourceOpenHuman SourceKind = "open-human"
)

// Option represents one enumerated choice for a question.
type Option struct {
	Label   string
	Summary string
	Details []string
}

// Entry is one numbered question in the rendered question map.
type Entry struct {
	Number           int
	ItemID           string
	Project          string
	Title            string
	Source           SourceKind
	Ref              string
	SourcePath       string
	StaleReason      string
	RecommendedClose bool
	Summary          string
	Options          []Option
	Recommendation   string
	ReplyHint        string
}

// RawDispatchFile carries one dispatch questions.md file and its resolved metadata.
type RawDispatchFile struct {
	ItemID      string
	Project     string
	Title       string
	Path        string
	StaleReason string
	Text        string
}

// RawTrackerDoc carries one tracker markdown document and its resolved metadata.
type RawTrackerDoc struct {
	ItemID      string
	Project     string
	Title       string
	Path        string
	StaleReason string
	Text        string
}

// Map holds the ordered, numbered questions and summary counts.
type Map struct {
	Entries        []Entry
	DispatchCount  int
	OpenHumanCount int
	CloseCount     int
	SkippedStale   int
}

var (
	qHeadingRe         = regexp.MustCompile(`^##[ \t]+(Q[0-9]+)(?:[ \t]*[:.—-][ \t]*|[ \t]+)?(.*)$`)
	anyHeadingRe       = regexp.MustCompile(`^#+[ \t]+(.*)$`)
	optSectionRe       = regexp.MustCompile(`(?i)^(?:#+[ \t]+(?:options|alternatives)\b|\*\*(?:options|alternatives)[:.]?\*\*[:.]?|options[:.])`)
	recSectionRe       = regexp.MustCompile(`(?i)^#+[ \t]+recommendation\b`)
	recInlineRe        = regexp.MustCompile(`(?i)^\*\*recommendation[:.]?\*\*[:.]?[ \t]*(.*)$`)
	boldSectionRe      = regexp.MustCompile(`(?i)^\*\*(?:next steps|context|mechanism|notes|background|evidence|problem|summary)[:.]?\*\*[:.]?`)
	boldOnlyLineRe     = regexp.MustCompile(`^\*\*[^*]+\*\*[:.]?$`)
	optParenRe         = regexp.MustCompile(`^-[ \t]+\(([A-Za-z0-9]+)\)[ \t]+(.+)$`)
	optBoldOptionRe    = regexp.MustCompile(`(?i)^-[ \t]+\*\*option[ \t]+([A-Za-z0-9]+)[.):]?[ \t]*\*\*[.):]?[ \t]*(.*)$`)
	optPlainOptRe      = regexp.MustCompile(`(?i)^-[ \t]+option[ \t]+([A-Za-z0-9]+)[.):][ \t]*(.+)$`)
	optBoldLabelRe     = regexp.MustCompile(`^-[ \t]+\*\*([A-Za-z0-9]+)[.):]?[ \t]*\*\*[.):]?[ \t]*(.*)$`)
	optBoldWholeRe     = regexp.MustCompile(`(?i)^(?:option[ \t]+)?([A-Za-z0-9]+)[:.)][ \t]+(.+)$`)
	optLetterRe        = regexp.MustCompile(`^-[ \t]+([A-Za-z])[.)][ \t]+(.+)$`)
	optNumberedRe      = regexp.MustCompile(`^([0-9]+)[.)][ \t]+(.+)$`)
	detailBulletRe     = regexp.MustCompile(`^[ \t]{2,}-[ \t]+(.+)$`)
	tabDetailRe        = regexp.MustCompile(`^\t+-[ \t]+(.+)$`)
	recommendedRe      = regexp.MustCompile(`(?i)\(recommended\)`)
	ruledBulletRe      = regexp.MustCompile(`Ruled \(user, [0-9]{4}-[0-9]{2}-[0-9]{2}\):|(?i)\bRULED\s+[0-9]{4}-[0-9]{2}-[0-9]{2}\b`)
	rulingCommitLineRe = regexp.MustCompile(`Ruled \(user, [0-9]{4}-[0-9]{2}-[0-9]{2}\):|(?i)\bRULED\s+[0-9]{4}-[0-9]{2}-[0-9]{2}\b|Scope decision \(user, [0-9]{4}-[0-9]{2}-[0-9]{2}\)|Decided with the user \([0-9]{4}-[0-9]{2}-[0-9]{2}\)|Approval decision \(user, [0-9]{4}-[0-9]{2}-[0-9]{2}\)|Avoid override \(user, [0-9]{4}-[0-9]{2}-[0-9]{2}\)`)
	guessedBulletRe    = regexp.MustCompile(`Guessed \(agent, [0-9]{4}-[0-9]{2}-[0-9]{2}\):`)
	noneSectionRe      = regexp.MustCompile(`(?i)^none\.?$`)
	decisionSplitRe    = regexp.MustCompile(`(?i)\bDecision:[ \t]*`)
	inlineChoiceRe     = regexp.MustCompile(`\(([A-Za-z0-9]{1,2})\)[ \t]*`)
	refPrefixRe        = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*(?:[ \t]+[A-Za-z0-9_-]+)?[0-9]$`)
	closeIntentRe      = regexp.MustCompile(`(?i)\b((?:close|drop|retire)\s+(?:(?:this|the)\s+(?:issue|ticket|item|defect|chore|feature|raft)|it|[fdcR][0-9]{4})|won'?t[- ]do)\b`)
)

// ParseDispatchQuestions parses one dispatch questions.md file into unnumbered entries.
func ParseDispatchQuestions(file RawDispatchFile) []Entry {
	norm := strings.ReplaceAll(file.Text, "\r\n", "\n")
	if strings.TrimSpace(norm) == "" {
		return nil
	}
	lines := strings.Split(norm, "\n")
	type section struct {
		ref     string
		summary string
		body    []string
	}
	var sections []section
	var cur *section
	for _, line := range lines {
		if m := qHeadingRe.FindStringSubmatch(line); m != nil {
			if cur != nil {
				sections = append(sections, *cur)
			}
			cur = &section{
				ref:     strings.TrimSpace(m[1]),
				summary: strings.TrimSpace(m[2]),
			}
			continue
		}
		if cur != nil {
			cur.body = append(cur.body, line)
		}
	}
	if cur != nil {
		sections = append(sections, *cur)
	}

	if len(sections) == 0 {
		opts, rec, bodyFallback := parseDispatchBody(lines)
		summary := bodyFallback
		if summary == "" {
			summary = fallbackSummary(lines)
		}
		if rec == "" {
			rec = inferRecommendedOption(opts)
		}
		return []Entry{{
			ItemID:         file.ItemID,
			Project:        file.Project,
			Title:          file.Title,
			Source:         SourceDispatch,
			Ref:            "Q1",
			SourcePath:     file.Path,
			StaleReason:    file.StaleReason,
			Summary:        summary,
			Options:        opts,
			Recommendation: rec,
		}}
	}

	out := make([]Entry, 0, len(sections))
	for _, sec := range sections {
		opts, rec, bodyFallback := parseDispatchBody(sec.body)
		summary := sec.summary
		if summary == "" {
			summary = bodyFallback
		}
		if rec == "" {
			rec = inferRecommendedOption(opts)
		}
		out = append(out, Entry{
			ItemID:         file.ItemID,
			Project:        file.Project,
			Title:          file.Title,
			Source:         SourceDispatch,
			Ref:            sec.ref,
			SourcePath:     file.Path,
			StaleReason:    file.StaleReason,
			Summary:        summary,
			Options:        opts,
			Recommendation: rec,
		})
	}
	return out
}

func fallbackSummary(lines []string) string {
	firstHeading := ""
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if m := anyHeadingRe.FindStringSubmatch(trimmed); m != nil {
			if firstHeading == "" {
				firstHeading = strings.TrimSpace(m[1])
			}
			continue
		}
		return trimmed
	}
	return firstHeading
}

func parseDispatchBody(lines []string) (opts []Option, rec string, bodyFallback string) {
	mode := "body" // body | options | rec
	var recLines []string
	for _, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if recSectionRe.MatchString(trimmed) {
			mode = "rec"
			continue
		}
		if m := recInlineRe.FindStringSubmatch(trimmed); m != nil {
			mode = "rec"
			if rest := strings.TrimSpace(m[1]); rest != "" {
				recLines = append(recLines, rest)
			}
			continue
		}
		if optSectionRe.MatchString(trimmed) {
			mode = "options"
			continue
		}
		if strings.HasPrefix(trimmed, "### ") || boldSectionRe.MatchString(trimmed) {
			mode = "body"
			continue
		}
		if mode != "body" && boldOnlyLineRe.MatchString(trimmed) && !strings.HasSuffix(strings.TrimSuffix(trimmed, "**"), "?") {
			mode = "body"
			continue
		}
		if mode == "rec" {
			if trimmed != "" {
				recLines = append(recLines, trimmed)
			}
			continue
		}
		if trimmed == "" {
			continue
		}
		if detail, ok := matchDetailBullet(raw); ok && len(opts) > 0 {
			opts[len(opts)-1].Details = append(opts[len(opts)-1].Details, detail)
			continue
		}
		if opt, ok := matchOptionLine(trimmed, mode == "options"); ok {
			opts = append(opts, opt)
			continue
		}
		if bodyFallback == "" && mode == "body" && !strings.HasPrefix(trimmed, "#") {
			bodyFallback = trimmed
		}
	}
	return opts, strings.TrimSpace(strings.Join(recLines, " ")), bodyFallback
}

func matchDetailBullet(raw string) (string, bool) {
	if m := detailBulletRe.FindStringSubmatch(raw); m != nil {
		return strings.TrimSpace(m[1]), true
	}
	if m := tabDetailRe.FindStringSubmatch(raw); m != nil {
		return strings.TrimSpace(m[1]), true
	}
	return "", false
}

func matchOptionLine(trimmed string, allowNumbered bool) (Option, bool) {
	if m := optParenRe.FindStringSubmatch(trimmed); m != nil {
		return Option{Label: strings.TrimSpace(m[1]), Summary: strings.TrimSpace(m[2])}, true
	}
	if m := optBoldOptionRe.FindStringSubmatch(trimmed); m != nil {
		label := strings.TrimSpace(m[1])
		summary := strings.TrimSpace(strings.TrimSuffix(m[2], "**"))
		summary = strings.TrimSpace(summary)
		return Option{Label: label, Summary: summary}, true
	}
	if m := optPlainOptRe.FindStringSubmatch(trimmed); m != nil {
		return Option{Label: strings.TrimSpace(m[1]), Summary: strings.TrimSpace(m[2])}, true
	}
	if m := optBoldLabelRe.FindStringSubmatch(trimmed); m != nil {
		label := strings.TrimSpace(m[1])
		summary := strings.TrimSpace(m[2])
		if summary == "" {
			return Option{}, false
		}
		// Handle "- **A. Drop c0100 as moot (recommended).**" where the whole option is bolded.
		summary = strings.TrimSpace(strings.TrimSuffix(summary, "**"))
		return Option{Label: label, Summary: summary}, true
	}
	if m := optLetterRe.FindStringSubmatch(trimmed); m != nil {
		return Option{Label: strings.TrimSpace(m[1]), Summary: strings.TrimSpace(m[2])}, true
	}
	if allowNumbered {
		if m := optNumberedRe.FindStringSubmatch(trimmed); m != nil {
			return Option{Label: strings.TrimSpace(m[1]), Summary: strings.TrimSpace(m[2])}, true
		}
	}
	// Special case: "- **A. Drop c0100 as moot (recommended).**" or "- **Option A: Keep plain TSV (recommended)**"
	if strings.HasPrefix(trimmed, "- **") && strings.HasSuffix(trimmed, "**") {
		inner := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(trimmed, "- **"), "**"))
		if m := optBoldWholeRe.FindStringSubmatch(inner); m != nil {
			return Option{Label: strings.TrimSpace(m[1]), Summary: strings.TrimSpace(m[2])}, true
		}
	}
	return Option{}, false
}

func inferRecommendedOption(opts []Option) string {
	for _, opt := range opts {
		if recommendedRe.MatchString(opt.Summary) {
			if opt.Label != "" {
				return fmt.Sprintf("Option %s: %s", opt.Label, opt.Summary)
			}
			return opt.Summary
		}
	}
	return ""
}

// ParseOpenHuman parses all unruled, unguessed top-level bullets under "## Open to the human".
func ParseOpenHuman(doc RawTrackerDoc) []Entry {
	section, ok := trackerfmt.OpenSection(doc.Text)
	if !ok {
		return nil
	}
	section = strings.TrimSpace(strings.ReplaceAll(section, "\r\n", "\n"))
	if section == "" || noneSectionRe.MatchString(section) {
		return nil
	}

	var bullets [][]string
	var cur []string
	for _, line := range strings.Split(section, "\n") {
		if strings.HasPrefix(line, "- ") {
			if len(cur) > 0 {
				bullets = append(bullets, cur)
			}
			cur = []string{line}
			continue
		}
		if len(cur) > 0 {
			cur = append(cur, line)
		}
	}
	if len(cur) > 0 {
		bullets = append(bullets, cur)
	}

	var out []Entry
	for _, b := range bullets {
		joined := strings.Join(b, "\n")
		if ruledBulletRe.MatchString(joined) || guessedBulletRe.MatchString(joined) {
			continue
		}
		firstLine := strings.TrimSpace(strings.TrimPrefix(b[0], "- "))
		ref := "note"
		summary := firstLine
		if idx := strings.Index(firstLine, ":"); idx > 0 && idx <= 40 {
			cand := strings.TrimSpace(firstLine[:idx])
			if refPrefixRe.MatchString(cand) {
				ref = cand
				summary = strings.TrimSpace(firstLine[idx+1:])
			}
		}

		var opts []Option
		rec := ""
		// Extract nested sub-bullets as options.
		for _, cont := range b[1:] {
			trimmed := strings.TrimSpace(cont)
			if trimmed == "" {
				continue
			}
			if opt, ok := matchOptionLine(trimmed, false); ok {
				opts = append(opts, opt)
			} else if detail, ok := matchDetailBullet(cont); ok {
				if len(opts) > 0 {
					opts[len(opts)-1].Details = append(opts[len(opts)-1].Details, detail)
				} else {
					opts = append(opts, Option{Summary: detail})
				}
			} else {
				summary += " " + trimmed
			}
		}

		if loc := decisionSplitRe.FindStringIndex(summary); loc != nil {
			decision := strings.TrimSpace(summary[loc[1]:])
			if len(opts) == 0 {
				opts = parseInlineChoices(decision)
			}
			if rec == "" && recommendedRe.MatchString(decision) && len(opts) == 0 {
				rec = decision
			}
		}
		if rec == "" {
			rec = inferRecommendedOption(opts)
		}

		out = append(out, Entry{
			ItemID:         doc.ItemID,
			Project:        doc.Project,
			Title:          doc.Title,
			Source:         SourceOpenHuman,
			Ref:            ref,
			SourcePath:     doc.Path,
			StaleReason:    doc.StaleReason,
			Summary:        summary,
			Options:        opts,
			Recommendation: rec,
		})
	}
	return out
}

func parseInlineChoices(decision string) []Option {
	locs := inlineChoiceRe.FindAllStringSubmatchIndex(decision, -1)
	if len(locs) < 2 {
		return nil
	}
	opts := make([]Option, 0, len(locs))
	for i, loc := range locs {
		label := decision[loc[2]:loc[3]]
		start := loc[1]
		end := len(decision)
		if i+1 < len(locs) {
			end = locs[i+1][0]
		}
		text := strings.TrimSpace(decision[start:end])
		text = strings.TrimRight(text, ";,.")
		text = strings.TrimSpace(text)
		opts = append(opts, Option{Label: label, Summary: text})
	}
	return opts
}

// IsRecommendedClose reports whether the recommendation, a recommended option, or (when no
// explicit recommendation overrides it) the summary recommends closing/dropping/retiring the item.
func IsRecommendedClose(recommendation string, options []Option, summary string) bool {
	rec := strings.TrimSpace(recommendation)
	if rec != "" {
		return closeIntentRe.MatchString(rec)
	}
	sawRecOpt := false
	for _, opt := range options {
		if recommendedRe.MatchString(opt.Summary) {
			sawRecOpt = true
			if closeIntentRe.MatchString(opt.Summary) {
				return true
			}
		}
	}
	if sawRecOpt {
		return false
	}
	return closeIntentRe.MatchString(summary)
}

func sourceRank(s SourceKind) int {
	if s == SourceDispatch {
		return 0
	}
	return 1
}

// Build aggregates dispatch and open-human entries, orders them deterministically, numbers them
// Q1..QN, classifies recommended closes, and builds reply hints.
func Build(dispatch []RawDispatchFile, docs []RawTrackerDoc, skippedStale int) Map {
	var all []Entry
	for _, df := range dispatch {
		all = append(all, ParseDispatchQuestions(df)...)
	}
	for _, doc := range docs {
		all = append(all, ParseOpenHuman(doc)...)
	}

	sort.SliceStable(all, func(i, j int) bool {
		if all[i].ItemID != all[j].ItemID {
			return all[i].ItemID < all[j].ItemID
		}
		if sourceRank(all[i].Source) != sourceRank(all[j].Source) {
			return sourceRank(all[i].Source) < sourceRank(all[j].Source)
		}
		return all[i].Ref < all[j].Ref
	})

	m := Map{
		Entries:      all,
		SkippedStale: skippedStale,
	}
	for i := range m.Entries {
		e := &m.Entries[i]
		e.Number = i + 1
		e.RecommendedClose = IsRecommendedClose(e.Recommendation, e.Options, e.Summary)
		if e.Source == SourceDispatch {
			m.DispatchCount++
		} else {
			m.OpenHumanCount++
		}
		if e.RecommendedClose {
			m.CloseCount++
		}
		e.ReplyHint = formatReplyHint(e.Number, e.Options)
	}
	return m
}

func formatReplyHint(num int, opts []Option) string {
	var parts []string
	for _, opt := range opts {
		if opt.Label != "" {
			parts = append(parts, fmt.Sprintf("`Q%d: %s`", num, opt.Label))
		}
	}
	parts = append(parts, fmt.Sprintf("`Q%d: <decision>`", num))
	return strings.Join(parts, " | ")
}

// RenderMarkdown renders the question map as consistent, unclipped markdown for batch rulings.
func RenderMarkdown(m Map) string {
	var b strings.Builder
	b.WriteString("# Question map\n")
	if m.SkippedStale > 0 {
		fmt.Fprintf(&b, "Open: %d (dispatch: %d, open-to-human: %d, recommended closes: %d, skipped stale: %d)\n",
			len(m.Entries), m.DispatchCount, m.OpenHumanCount, m.CloseCount, m.SkippedStale)
	} else {
		fmt.Fprintf(&b, "Open: %d (dispatch: %d, open-to-human: %d, recommended closes: %d)\n",
			len(m.Entries), m.DispatchCount, m.OpenHumanCount, m.CloseCount)
	}
	if len(m.Entries) == 0 {
		b.WriteString("\nNo open questions.\n")
		return b.String()
	}
	if m.CloseCount > 0 {
		b.WriteString("\n## Recommended closes\n")
		for _, e := range m.Entries {
			if !e.RecommendedClose {
				continue
			}
			rec := e.Recommendation
			if rec == "" {
				rec = "none stated"
			}
			fmt.Fprintf(&b, "- Q%d — %s: %s (recommended: %s)\n", e.Number, e.ItemID, e.Summary, rec)
		}
	}
	b.WriteString("\n## Questions\n")
	for _, e := range m.Entries {
		fmt.Fprintf(&b, "\n### Q%d — %s (%s: %s)", e.Number, e.ItemID, e.Source, e.Ref)
		if e.StaleReason != "" {
			fmt.Fprintf(&b, " [stale: %s]", e.StaleReason)
		}
		if e.RecommendedClose {
			b.WriteString(" [recommended close]")
		}
		b.WriteString("\n")
		fmt.Fprintf(&b, "- Source: `%s`\n", e.SourcePath)
		fmt.Fprintf(&b, "- Question: %s\n", e.Summary)
		b.WriteString("- Options:\n")
		if len(e.Options) == 0 {
			b.WriteString("  - (no enumerated options; see source)\n")
		} else {
			for _, opt := range e.Options {
				if opt.Label != "" {
					fmt.Fprintf(&b, "  - %s: %s\n", opt.Label, opt.Summary)
				} else {
					fmt.Fprintf(&b, "  - %s\n", opt.Summary)
				}
				for _, d := range opt.Details {
					fmt.Fprintf(&b, "    - %s\n", d)
				}
			}
		}
		rec := e.Recommendation
		if rec == "" {
			rec = "none stated"
		}
		fmt.Fprintf(&b, "- Recommendation: %s\n", rec)
		fmt.Fprintf(&b, "- Reply: %s\n", e.ReplyHint)
	}
	return b.String()
}

// IsInlineRuled reports whether raw questions.md text is empty or every section is answered or carries an inline ruled marker.
func IsInlineRuled(raw string) bool {
	if strings.TrimSpace(raw) == "" {
		return true
	}
	doc := Parse(raw)
	if len(doc.Sections) == 0 {
		return false
	}
	norm := normalizeNewlines(raw)
	lines := splitLines(norm)
	var rawSections []string
	var cur []string
	inSection := false
	for _, line := range lines {
		if strings.HasPrefix(line, "## ") && reH2Heading.MatchString(line) {
			if inSection {
				rawSections = append(rawSections, strings.Join(cur, "\n"))
			}
			cur = []string{line}
			inSection = true
			continue
		}
		if inSection {
			cur = append(cur, line)
		}
	}
	if inSection {
		rawSections = append(rawSections, strings.Join(cur, "\n"))
	}
	if len(rawSections) == 0 {
		rawSections = []string{norm}
	}
	for i, sec := range doc.Sections {
		if sec.Answer != "" {
			continue
		}
		if i < len(rawSections) && ruledBulletRe.MatchString(rawSections[i]) {
			continue
		}
		return false
	}
	return true
}

// AllOpenHumanRuled reports whether docText has at least one top-level bullet under "## Open to the human" and none remain unruled.
func AllOpenHumanRuled(docText string) bool {
	section, ok := trackerfmt.OpenSection(docText)
	if !ok {
		return false
	}
	section = strings.TrimSpace(strings.ReplaceAll(section, "\r\n", "\n"))
	if section == "" || noneSectionRe.MatchString(section) {
		return false
	}
	hasBullet := false
	for _, line := range strings.Split(section, "\n") {
		if strings.HasPrefix(line, "- ") {
			hasBullet = true
			break
		}
	}
	if !hasBullet {
		return false
	}
	return len(ParseOpenHuman(RawTrackerDoc{Text: docText})) == 0
}

// LatestRulingCommitUnix returns the Unix timestamp of the newest commit in a `git log --format="ZN_COMMIT %ct" -p` stream that adds a canonical owner-ruling line, or 0 if none.
func LatestRulingCommitUnix(logPatch string) int64 {
	var curTS, latest int64
	norm := strings.ReplaceAll(logPatch, "\r\n", "\n")
	for _, line := range strings.Split(norm, "\n") {
		if rest, ok := strings.CutPrefix(line, "ZN_COMMIT "); ok {
			if ts, err := strconv.ParseInt(strings.TrimSpace(rest), 10, 64); err == nil && ts > 0 {
				curTS = ts
			} else {
				curTS = 0
			}
			continue
		}
		if curTS > 0 && strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++ ") {
			if rulingCommitLineRe.MatchString(line[1:]) && curTS > latest {
				latest = curTS
			}
		}
	}
	return latest
}
