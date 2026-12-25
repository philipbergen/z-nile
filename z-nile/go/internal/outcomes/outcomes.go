// Package outcomes defines the pure ledger format, validation, qualifying-path filter, and scoring rules for post-merge outcomes.
package outcomes

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
)

// FileName is the append-only outcome ledger filename stored at each registered project root.
const FileName = "outcomes.md"

// WindowDays is the inclusive day window after merge in which an outcome may be attributed to a change.
const WindowDays int64 = 30

// MinSample is the minimum merged changes in a risk tier required before recommending tighten or hold.
const MinSample = 5

// LoosenMinSample is the minimum merged changes in a risk tier required before recommending loosen.
const LoosenMinSample = 10

// TightenRate is the minimum outcome rate that triggers a tighten recommendation once MinSample is met.
const TightenRate = 0.20

// LoosenRate is the maximum outcome rate that permits a loosen recommendation once LoosenMinSample is met.
const LoosenRate = 0.05

// Header is the canonical markdown title and table header for every outcomes.md ledger.
const Header = "# Outcomes\n\n| merged | merged_at | filed_at | kind | ref | risk | approval | findings | flagged | summary |\n|---|---|---|---|---|---|---|---|---|---|\n"

// Kinds lists the accepted post-merge outcome kinds in canonical order.
var Kinds = []string{"revert", "fix-forward", "incident", "post-merge-check"}

// RiskTiers lists the accepted risk tiers in canonical reporting order.
var RiskTiers = []string{"easy", "normal", "risky", "unknown"}

// Record represents one append-only row in a project root's outcomes.md ledger.
type Record struct {
	Merged   string
	MergedAt int64
	FiledAt  int64
	Kind     string
	Ref      string
	Risk     string
	Approval string
	Findings []string
	Flagged  bool
	Summary  string
}

// MergedChange represents one qualifying merged commit and its resolved risk and approval metadata.
type MergedChange struct {
	SHA       string
	MergedAt  int64
	Risk      string
	Approval  string
	HasTicket bool
}

// TierSummary summarizes qualifying merged changes, outcomes, unflagged count, rate, and recommendation for one risk tier.
type TierSummary struct {
	Risk           string
	Merged         int
	Outcomes       int
	Unflagged      int
	Rate           float64
	Recommendation string
}

// ScoreSummary summarizes overall reviewer miss share and ledger accounting across qualifying merged changes.
type ScoreSummary struct {
	Outcomes       int
	Flagged        int
	Unflagged      int
	UnflaggedShare float64
	HasOutcomes    bool
	Merged         int
	OutOfWindow    int
	Orphans        int
	DuplicateRefs  int
}

const (
	secondsPerDay = int64(86400)
	utcRFC3339    = "2006-01-02T15:04:05Z"
)

var (
	shaHexRe       = regexp.MustCompile(`^[0-9a-f]{7,40}$`)
	findingTokenRe = regexp.MustCompile(`^[fdcR]\d{4}/[A-Za-z0-9_-]+:F\d+\[[a-z]+\]$`)
	validModes     = []string{"auto", "post-code", "pre-code", "both", "unknown"}
)

// IsValidKind reports whether kind is one of the accepted outcome kinds.
func IsValidKind(kind string) bool {
	return slices.Contains(Kinds, kind)
}

// IsValidRisk reports whether risk is one of the accepted risk tiers.
func IsValidRisk(risk string) bool {
	return slices.Contains(RiskTiers, risk)
}

// IsValidApproval reports whether approval has the form <mode>:<approved|unapproved>.
func IsValidApproval(approval string) bool {
	mode, state, ok := strings.Cut(approval, ":")
	if !ok {
		return false
	}
	if !slices.Contains(validModes, mode) {
		return false
	}
	return state == "approved" || state == "unapproved"
}

// WithinWindow reports whether filedAt is between mergedAt and mergedAt + WindowDays days inclusive.
func WithinWindow(mergedAt, filedAt int64) bool {
	if filedAt < mergedAt {
		return false
	}
	return filedAt-mergedAt <= WindowDays*secondsPerDay
}

// QualifyingPath reports whether repo-relative p belongs to a registered home's src/, tests/, or z-nile/go/, excluding tracker and watch metadata.
func QualifyingPath(p string, homes []string) (string, bool) {
	if p == "" || strings.HasPrefix(p, "/") || strings.Contains(p, "\\") || strings.Contains(p, "\x00") {
		return "", false
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == ".." || seg == "" {
			return "", false
		}
	}
	if strings.HasPrefix(p, ".trackers/") || p == ".trackers" || strings.HasPrefix(p, "tracker/") || p == "tracker" {
		return "", false
	}
	base := path.Base(p)
	if base == "watch.txt" || strings.HasSuffix(base, ".watch.txt") {
		return "", false
	}
	for _, home := range homes {
		if home == "" {
			continue
		}
		prefix := ""
		if home != "." {
			prefix = home + "/"
		}
		if strings.HasPrefix(p, prefix+".tracker/") || p == prefix+".tracker" {
			return "", false
		}
		if strings.HasPrefix(p, prefix+"src/") || strings.HasPrefix(p, prefix+"tests/") {
			return home, true
		}
		if home == "z-nile" && strings.HasPrefix(p, "z-nile/go/") {
			return home, true
		}
	}
	return "", false
}

// HighestRisk returns the highest tier in easy < normal < risky, defaulting empty entries to normal and unrecognized or empty slices to unknown.
func HighestRisk(risks []string) string {
	if len(risks) == 0 {
		return "unknown"
	}
	best := 0
	for _, r := range risks {
		switch r {
		case "easy":
			if best < 1 {
				best = 1
			}
		case "", "normal":
			if best < 2 {
				best = 2
			}
		case "risky":
			if best < 3 {
				best = 3
			}
		default:
			return "unknown"
		}
	}
	switch best {
	case 1:
		return "easy"
	case 2:
		return "normal"
	case 3:
		return "risky"
	default:
		return "unknown"
	}
}

// FormatApproval formats mode and approved into <mode>:<approved|unapproved>, normalizing empty or unrecognized modes to unknown.
func FormatApproval(mode string, approved bool) string {
	if !slices.Contains(validModes, mode) {
		mode = "unknown"
	}
	if approved {
		return mode + ":approved"
	}
	return mode + ":unapproved"
}

func normalizeFindings(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, 0, len(in))
	for _, f := range in {
		f = strings.TrimSpace(f)
		if f != "" {
			out = append(out, f)
		}
	}
	if len(out) == 0 {
		return nil
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func hasWhitespace(s string) bool {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case ' ', '\t', '\n', '\r', '\v', '\f':
			return true
		}
	}
	return false
}

func validateRecord(rec Record) error {
	if !shaHexRe.MatchString(rec.Merged) {
		return fmt.Errorf("invalid merged sha %q: must be 7 to 40 lowercase hex characters", rec.Merged)
	}
	if rec.MergedAt <= 0 {
		return fmt.Errorf("invalid merged_at timestamp %d: must be positive UTC RFC3339", rec.MergedAt)
	}
	if rec.FiledAt <= 0 {
		return fmt.Errorf("invalid filed_at timestamp %d: must be positive UTC RFC3339", rec.FiledAt)
	}
	if !WithinWindow(rec.MergedAt, rec.FiledAt) {
		return fmt.Errorf("filed_at is outside the %d-day window after merged_at", WindowDays)
	}
	if !IsValidKind(rec.Kind) {
		return fmt.Errorf("invalid kind %q: must be one of %s", rec.Kind, strings.Join(Kinds, ", "))
	}
	if rec.Ref == "" || hasWhitespace(rec.Ref) || strings.Contains(rec.Ref, "|") {
		return fmt.Errorf("invalid ref %q: must be non-empty without whitespace or '|'", rec.Ref)
	}
	if !IsValidRisk(rec.Risk) {
		return fmt.Errorf("invalid risk %q: must be one of %s", rec.Risk, strings.Join(RiskTiers, ", "))
	}
	if !IsValidApproval(rec.Approval) {
		return fmt.Errorf("invalid approval %q: must be <mode>:<approved|unapproved>", rec.Approval)
	}
	seenFind := make(map[string]bool, len(rec.Findings))
	for _, f := range rec.Findings {
		if !findingTokenRe.MatchString(f) {
			return fmt.Errorf("invalid findings token %q: must match <item-id>/<stem>:<ID>[<severity>]", f)
		}
		if seenFind[f] {
			return fmt.Errorf("duplicate findings token %q", f)
		}
		seenFind[f] = true
	}
	if rec.Flagged && len(rec.Findings) == 0 {
		return fmt.Errorf("flagged is yes with empty findings: flagged=yes requires at least one finding")
	}
	if strings.ContainsAny(rec.Summary, "\n\r|") {
		return fmt.Errorf("invalid summary %q: must be a single line without '|'", rec.Summary)
	}
	if strings.TrimSpace(rec.Summary) == "" {
		return fmt.Errorf("invalid summary: must be non-empty")
	}
	return nil
}

func formatTime(ts int64) string {
	return time.Unix(ts, 0).UTC().Format(utcRFC3339)
}

func parseTimeUTC(field, raw string) (int64, error) {
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil || t.UTC().Format(utcRFC3339) != raw {
		return 0, fmt.Errorf("invalid %s timestamp %q: must be UTC RFC3339 (%s)", field, raw, utcRFC3339)
	}
	return t.UTC().Unix(), nil
}

func formatRow(rec Record) string {
	findings := normalizeFindings(rec.Findings)
	findCell := "-"
	if len(findings) > 0 {
		findCell = strings.Join(findings, ",")
	}
	flagCell := "no"
	if rec.Flagged {
		flagCell = "yes"
	}
	return fmt.Sprintf("| %s | %s | %s | %s | %s | %s | %s | %s | %s | %s |\n",
		rec.Merged,
		formatTime(rec.MergedAt),
		formatTime(rec.FiledAt),
		rec.Kind,
		rec.Ref,
		rec.Risk,
		rec.Approval,
		findCell,
		flagCell,
		strings.TrimSpace(rec.Summary),
	)
}

// Parse strictly parses an outcomes.md ledger into its ordered records, failing on any schema or duplicate violation.
func Parse(text string) ([]Record, error) {
	norm := strings.ReplaceAll(text, "\r\n", "\n")
	if strings.Contains(norm, "\r") {
		return nil, fmt.Errorf("%s: contains bare carriage return", FileName)
	}
	if !strings.HasPrefix(norm, Header) {
		return nil, fmt.Errorf("%s: first lines must match the canonical # Outcomes table header", FileName)
	}
	rest := norm[len(Header):]
	if rest == "" {
		return nil, nil
	}
	lines := strings.Split(strings.TrimSuffix(rest, "\n"), "\n")
	headerLines := strings.Count(Header, "\n")
	out := make([]Record, 0, len(lines))
	type rowKey struct{ merged, kind, ref string }
	seen := make(map[rowKey]bool, len(lines))

	for idx, line := range lines {
		lineNo := headerLines + idx + 1
		if !strings.HasPrefix(line, "|") || !strings.HasSuffix(line, "|") {
			return nil, fmt.Errorf("%s line %d: malformed table row (must start and end with '|')", FileName, lineNo)
		}
		cells := strings.Split(line[1:len(line)-1], "|")
		if len(cells) != 10 {
			return nil, fmt.Errorf("%s line %d: row has %d cells, expected 10 (summary must not contain '|')", FileName, lineNo, len(cells))
		}
		for i := range cells {
			cells[i] = strings.TrimSpace(cells[i])
		}
		mergedAt, err := parseTimeUTC("merged_at", cells[1])
		if err != nil {
			return nil, fmt.Errorf("%s line %d: %w", FileName, lineNo, err)
		}
		filedAt, err := parseTimeUTC("filed_at", cells[2])
		if err != nil {
			return nil, fmt.Errorf("%s line %d: %w", FileName, lineNo, err)
		}
		var findings []string
		if cells[7] != "-" {
			if cells[7] == "" {
				return nil, fmt.Errorf("%s line %d: invalid findings cell: use '-' when empty", FileName, lineNo)
			}
			parts := strings.Split(cells[7], ",")
			findings = make([]string, 0, len(parts))
			for _, part := range parts {
				if part == "" || hasWhitespace(part) {
					return nil, fmt.Errorf("%s line %d: invalid findings token %q", FileName, lineNo, part)
				}
				findings = append(findings, part)
			}
		}
		var flagged bool
		switch cells[8] {
		case "yes":
			flagged = true
		case "no":
			flagged = false
		default:
			return nil, fmt.Errorf("%s line %d: invalid flagged value %q: must be yes or no", FileName, lineNo, cells[8])
		}
		rec := Record{
			Merged:   cells[0],
			MergedAt: mergedAt,
			FiledAt:  filedAt,
			Kind:     cells[3],
			Ref:      cells[4],
			Risk:     cells[5],
			Approval: cells[6],
			Findings: findings,
			Flagged:  flagged,
			Summary:  cells[9],
		}
		if err := validateRecord(rec); err != nil {
			return nil, fmt.Errorf("%s line %d: %w", FileName, lineNo, err)
		}
		key := rowKey{rec.Merged, rec.Kind, rec.Ref}
		if seen[key] {
			return nil, fmt.Errorf("%s line %d: duplicate outcome row (%s, %s, %s)", FileName, lineNo, rec.Merged, rec.Kind, rec.Ref)
		}
		seen[key] = true
		out = append(out, rec)
	}
	return out, nil
}

// Format renders records into the canonical outcomes.md ledger text.
func Format(records []Record) string {
	var b strings.Builder
	b.WriteString(Header)
	for _, rec := range records {
		b.WriteString(formatRow(rec))
	}
	return b.String()
}

// Append validates rec and appends it to existing outcomes.md text (or starts a new ledger when hasExisting is false).
func Append(existing string, hasExisting bool, rec Record) (string, error) {
	rec.Findings = normalizeFindings(rec.Findings)
	rec.Summary = strings.TrimSpace(rec.Summary)
	if err := validateRecord(rec); err != nil {
		return "", err
	}
	if !hasExisting {
		return Header + formatRow(rec), nil
	}
	records, err := Parse(existing)
	if err != nil {
		return "", err
	}
	for _, old := range records {
		if old.Merged == rec.Merged && old.Kind == rec.Kind && old.Ref == rec.Ref {
			return "", fmt.Errorf("duplicate outcome row (%s, %s, %s)", rec.Merged, rec.Kind, rec.Ref)
		}
	}
	base := existing
	if !strings.HasSuffix(base, "\n") {
		base += "\n"
	}
	return base + formatRow(rec), nil
}

func changeBySHA(changes []MergedChange) map[string]MergedChange {
	bySHA := make(map[string]MergedChange, len(changes))
	for _, c := range changes {
		bySHA[c.SHA] = c
	}
	return bySHA
}

// Score computes overall reviewer miss share and excluded record counts using the shared inclusion rule with ByTier.
func Score(changes []MergedChange, records []Record) ScoreSummary {
	bySHA := changeBySHA(changes)
	sc := ScoreSummary{Merged: len(changes)}
	type rowKey struct{ merged, kind, ref string }
	seen := make(map[rowKey]bool, len(records))
	for _, rec := range records {
		key := rowKey{rec.Merged, rec.Kind, rec.Ref}
		if seen[key] {
			sc.DuplicateRefs++
			continue
		}
		seen[key] = true
		ch, ok := bySHA[rec.Merged]
		if !ok {
			sc.Orphans++
			continue
		}
		if !WithinWindow(ch.MergedAt, rec.FiledAt) {
			sc.OutOfWindow++
			continue
		}
		sc.Outcomes++
		if rec.Flagged {
			sc.Flagged++
		} else {
			sc.Unflagged++
		}
	}
	if sc.Outcomes > 0 {
		sc.HasOutcomes = true
		sc.UnflaggedShare = float64(sc.Unflagged) / float64(sc.Outcomes)
	}
	return sc
}

func tierRecommendation(risk string, merged, unflagged int, rate float64) string {
	if risk == "unknown" {
		return "hold (unlinked changes)"
	}
	if merged < MinSample {
		return "hold (insufficient data)"
	}
	if rate >= TightenRate {
		return "tighten"
	}
	if merged >= LoosenMinSample && rate <= LoosenRate && unflagged == 0 {
		return "loosen"
	}
	return "hold"
}

// ByTier aggregates qualifying merged changes and matched in-window outcome rows by risk tier with recommendations.
func ByTier(changes []MergedChange, records []Record) []TierSummary {
	bySHA := changeBySHA(changes)
	merged := make(map[string]int, len(RiskTiers))
	outCount := make(map[string]int, len(RiskTiers))
	unfCount := make(map[string]int, len(RiskTiers))
	normRisk := func(r string) string {
		if IsValidRisk(r) {
			return r
		}
		return "unknown"
	}
	for _, ch := range changes {
		merged[normRisk(ch.Risk)]++
	}
	type rowKey struct{ merged, kind, ref string }
	seen := make(map[rowKey]bool, len(records))
	for _, rec := range records {
		key := rowKey{rec.Merged, rec.Kind, rec.Ref}
		if seen[key] {
			continue
		}
		seen[key] = true
		ch, ok := bySHA[rec.Merged]
		if !ok || !WithinWindow(ch.MergedAt, rec.FiledAt) {
			continue
		}
		r := normRisk(ch.Risk)
		outCount[r]++
		if !rec.Flagged {
			unfCount[r]++
		}
	}
	res := make([]TierSummary, 0, len(RiskTiers))
	for _, r := range RiskTiers {
		m := merged[r]
		o := outCount[r]
		u := unfCount[r]
		rate := 0.0
		if m > 0 {
			rate = float64(o) / float64(m)
		}
		res = append(res, TierSummary{
			Risk:           r,
			Merged:         m,
			Outcomes:       o,
			Unflagged:      u,
			Rate:           rate,
			Recommendation: tierRecommendation(r, m, u, rate),
		})
	}
	return res
}
