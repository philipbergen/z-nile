package approvallessons

import (
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"
)

func normTributary(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "unsorted"
	}
	return s
}

func normPath(p string) string {
	p = strings.TrimSpace(strings.ReplaceAll(p, "\\", "/"))
	for strings.HasPrefix(p, "./") {
		p = strings.TrimPrefix(p, "./")
	}
	p = strings.TrimSuffix(p, "/")
	return p
}

func pathsOverlap(a, b string) bool {
	pa, pb := normPath(a), normPath(b)
	if pa == "" || pb == "" {
		return false
	}
	return pa == pb || strings.HasPrefix(pa, pb+"/") || strings.HasPrefix(pb, pa+"/")
}

func anyPathOverlap(a, b []string) bool {
	for _, pa := range a {
		for _, pb := range b {
			if pathsOverlap(pa, pb) {
				return true
			}
		}
	}
	return false
}

func scoreTarget(target Target, rec TicketHistory) int {
	score := 0
	if target.Type != "" && rec.Type == target.Type {
		score += 2
	}
	if target.Risk != "" && rec.Risk == target.Risk {
		score++
	}
	if normTributary(rec.Tributary) == normTributary(target.Tributary) {
		score += 2
	}
	if anyPathOverlap(target.TouchedPaths, rec.TouchedPaths) {
		score += 3
	}
	return score
}

func searchableText(rec TicketHistory) string {
	var b strings.Builder
	b.WriteString(rec.ID)
	b.WriteByte(' ')
	b.WriteString(rec.Title)
	b.WriteByte(' ')
	b.WriteString(rec.Type)
	b.WriteByte(' ')
	b.WriteString(rec.Risk)
	b.WriteByte(' ')
	b.WriteString(normTributary(rec.Tributary))
	for _, p := range rec.TouchedPaths {
		b.WriteByte(' ')
		b.WriteString(p)
	}
	for _, r := range rec.Rejections {
		b.WriteByte(' ')
		b.WriteString(r.Stage)
		b.WriteByte(' ')
		b.WriteString(r.Owner)
		b.WriteByte(' ')
		b.WriteString(r.Lesson)
		b.WriteByte(' ')
		b.WriteString(r.Ask)
	}
	return strings.ToLower(b.String())
}

func clipUTF8(s string, maxBytes int) string {
	s = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", " "), "\n", " "))
	if len(s) <= maxBytes {
		return s
	}
	const ellipsis = "…"
	limit := maxBytes - len(ellipsis)
	if limit <= 0 {
		return ellipsis[:min(len(ellipsis), maxBytes)]
	}
	cut := 0
	for i := range s {
		if i > limit {
			break
		}
		cut = i
	}
	if cut == 0 {
		for len(s) > limit {
			_, size := utf8.DecodeLastRuneInString(s)
			s = s[:len(s)-size]
		}
		return s + ellipsis
	}
	return strings.TrimSpace(s[:cut]) + ellipsis
}

func rejectionText(r Rejection) string {
	if strings.TrimSpace(r.Lesson) != "" {
		text := strings.TrimSpace(r.Lesson)
		if strings.TrimSpace(r.Ask) != "" {
			text += " Ask: " + strings.TrimSpace(r.Ask)
		}
		return clipUTF8(text, MaxExampleBytes)
	}
	return clipUTF8(r.Owner, MaxExampleBytes)
}

type scoredRecord struct {
	rec   TicketHistory
	score int
}

type rawExample struct {
	id    string
	stage string
	when  string
	n     int
	text  string
}

// Match selects, scores, groups, and sorts owner rejection and approval patterns relevant to target or opts.QueryWords.
func Match(target Target, history []TicketHistory, opts MatchOptions) []Pattern {
	limit := opts.Limit
	if limit <= 0 {
		limit = DefaultLimit
	}

	var words []string
	for _, w := range opts.QueryWords {
		if lw := strings.ToLower(strings.TrimSpace(w)); lw != "" {
			words = append(words, lw)
		}
	}
	wordMode := len(words) > 0

	if !wordMode && target.Type == "" && target.Risk == "" && target.Tributary == "" && len(target.TouchedPaths) == 0 {
		return nil
	}

	var matched []scoredRecord
	for _, rec := range history {
		if target.ID != "" && rec.ID == target.ID {
			continue
		}
		if !rec.Approved && len(rec.Rejections) == 0 {
			continue
		}
		if wordMode {
			hay := searchableText(rec)
			ok := true
			for _, w := range words {
				if !strings.Contains(hay, w) {
					ok = false
					break
				}
			}
			if !ok {
				continue
			}
			matched = append(matched, scoredRecord{rec: rec, score: MinMatchScore})
			continue
		}
		sc := scoreTarget(target, rec)
		if sc < MinMatchScore {
			continue
		}
		matched = append(matched, scoredRecord{rec: rec, score: sc})
	}
	if len(matched) == 0 {
		return nil
	}

	type cohortKey struct {
		typ  string
		trib string
	}
	type cohortStats struct {
		approvedTotal int
		cleanApproved int
		cleanMaxScore int
		cleanIDs      []string
	}
	cohorts := make(map[cohortKey]*cohortStats)
	getCohort := func(typ, trib string) *cohortStats {
		k := cohortKey{typ: typ, trib: trib}
		c := cohorts[k]
		if c == nil {
			c = &cohortStats{}
			cohorts[k] = c
		}
		return c
	}

	type rejKey struct {
		typ   string
		trib  string
		stage string
	}
	type rejGroup struct {
		typ      string
		trib     string
		stage    string
		maxScore int
		tickets  map[string]bool
		count    int
		examples []rawExample
	}
	rejGroups := make(map[rejKey]*rejGroup)

	for _, m := range matched {
		typ := m.rec.Type
		if typ == "" {
			typ = "unknown"
		}
		trib := normTributary(m.rec.Tributary)
		c := getCohort(typ, trib)
		if m.rec.Approved {
			c.approvedTotal++
			if len(m.rec.Rejections) == 0 {
				c.cleanApproved++
				if m.score > c.cleanMaxScore {
					c.cleanMaxScore = m.score
				}
				c.cleanIDs = append(c.cleanIDs, m.rec.ID)
			}
		}
		for _, rej := range m.rec.Rejections {
			stage := strings.TrimSpace(rej.Stage)
			if stage == "" {
				stage = "unknown"
			}
			k := rejKey{typ: typ, trib: trib, stage: stage}
			g := rejGroups[k]
			if g == nil {
				g = &rejGroup{
					typ:     typ,
					trib:    trib,
					stage:   stage,
					tickets: make(map[string]bool),
				}
				rejGroups[k] = g
			}
			if m.score > g.maxScore {
				g.maxScore = m.score
			}
			g.tickets[m.rec.ID] = true
			g.count++
			g.examples = append(g.examples, rawExample{
				id:    m.rec.ID,
				stage: stage,
				when:  rej.When,
				n:     rej.N,
				text:  rejectionText(rej),
			})
		}
	}

	var patterns []Pattern
	for _, g := range rejGroups {
		sort.Slice(g.examples, func(i, j int) bool {
			if g.examples[i].when != g.examples[j].when {
				return g.examples[i].when > g.examples[j].when
			}
			if g.examples[i].id != g.examples[j].id {
				return g.examples[i].id > g.examples[j].id
			}
			return g.examples[i].n > g.examples[j].n
		})
		nEx := min(len(g.examples), MaxExamples)
		examples := make([]Example, 0, nEx)
		for i := 0; i < nEx; i++ {
			ex := g.examples[i]
			examples = append(examples, Example{
				ID:    ex.id,
				Stage: ex.stage,
				When:  ex.when,
				Text:  ex.text,
			})
		}
		c := cohorts[cohortKey{typ: g.typ, trib: g.trib}]
		appCount := 0
		if c != nil {
			appCount = c.approvedTotal
		}
		patterns = append(patterns, Pattern{
			Key:           fmt.Sprintf("%s:%s/%s/%s", KindRejection, g.typ, g.trib, g.stage),
			Kind:          KindRejection,
			Stage:         g.stage,
			Score:         g.maxScore,
			ApprovedCount: appCount,
			RejectCount:   g.count,
			RejectTickets: len(g.tickets),
			Examples:      examples,
			Summary:       fmt.Sprintf("%s/%s (%s): %d rejection(s) across %d ticket(s), %d approved", g.typ, g.trib, g.stage, g.count, len(g.tickets), appCount),
			Why:           fmt.Sprintf("matched %s/%s at %s", g.typ, g.trib, g.stage),
		})
	}

	for k, c := range cohorts {
		if c.cleanApproved < MinApprovalCohort {
			continue
		}
		sort.Strings(c.cleanIDs)
		patterns = append(patterns, Pattern{
			Key:           fmt.Sprintf("%s:%s/%s", KindApproval, k.typ, k.trib),
			Kind:          KindApproval,
			Score:         c.cleanMaxScore,
			ApprovedCount: c.cleanApproved,
			RejectCount:   0,
			RejectTickets: 0,
			Summary:       fmt.Sprintf("%s/%s: %d clean human approvals (%s)", k.typ, k.trib, c.cleanApproved, strings.Join(c.cleanIDs[:min(len(c.cleanIDs), MaxExamples)], ", ")),
			Why:           fmt.Sprintf("baseline for %s/%s", k.typ, k.trib),
		})
	}

	sort.Slice(patterns, func(i, j int) bool {
		if patterns[i].Kind != patterns[j].Kind {
			return patterns[i].Kind == KindRejection
		}
		if patterns[i].Score != patterns[j].Score {
			return patterns[i].Score > patterns[j].Score
		}
		if patterns[i].Kind == KindRejection {
			if patterns[i].RejectCount != patterns[j].RejectCount {
				return patterns[i].RejectCount > patterns[j].RejectCount
			}
		} else {
			if patterns[i].ApprovedCount != patterns[j].ApprovedCount {
				return patterns[i].ApprovedCount > patterns[j].ApprovedCount
			}
		}
		return patterns[i].Key < patterns[j].Key
	})

	if len(patterns) > limit {
		patterns = patterns[:limit]
	}
	return patterns
}

// FormatText renders matched patterns as deterministic plain-text blocks, or "(none)\n" when empty.
func FormatText(patterns []Pattern) string {
	if len(patterns) == 0 {
		return "(none)\n"
	}
	var b strings.Builder
	for _, p := range patterns {
		fmt.Fprintf(&b, "[%s] %s\n", p.Kind, p.Summary)
		for _, ex := range p.Examples {
			if ex.When != "" {
				fmt.Fprintf(&b, "  - %s (%s, %s): %s\n", ex.ID, ex.Stage, ex.When, ex.Text)
			} else {
				fmt.Fprintf(&b, "  - %s: %s\n", ex.ID, ex.Text)
			}
		}
	}
	return b.String()
}

// BriefLines renders matched patterns as compact single-line entries suitable for brief.md, or nil when empty.
func BriefLines(patterns []Pattern) []string {
	if len(patterns) == 0 {
		return nil
	}
	out := make([]string, 0, len(patterns))
	for _, p := range patterns {
		if len(p.Examples) == 0 {
			out = append(out, fmt.Sprintf("[%s] %s", p.Kind, p.Summary))
			continue
		}
		cites := make([]string, 0, len(p.Examples))
		for _, ex := range p.Examples {
			cites = append(cites, fmt.Sprintf("%s: %s", ex.ID, ex.Text))
		}
		out = append(out, fmt.Sprintf("[%s] %s — %s", p.Kind, p.Summary, strings.Join(cites, "; ")))
	}
	return out
}
