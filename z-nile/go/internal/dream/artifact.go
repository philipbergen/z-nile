package dream

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

const (
	// DreamLogBranch is the dedicated branch storing redacted dream reports and dream spend rows.
	DreamLogBranch = "dream-log"
	// DreamLogRef is the full ref name for DreamLogBranch.
	DreamLogRef = "refs/heads/dream-log"
	// DreamArtifactDir is the directory inside dream-log holding dated reports and spend.tsv.
	DreamArtifactDir = "z-nile/dream"
	// DreamSpendPath is the append-only spend TSV path inside dream-log.
	DreamSpendPath = "z-nile/dream/spend.tsv"
	// DreamSpendHeader is the canonical 14-column header for z-nile/dream/spend.tsv (no energy column).
	DreamSpendHeader = "when\tsubject\tadded\tremoved\tminutes\trecords\ttokens\tmodel\twall\tcpu\tai\ttest\tcost_usd\tunmeasured"
)

const diffCellLimit = 4096 * 4096

var validUnmeasuredFlags = map[string]bool{
	"ai":       true,
	"cost_usd": true,
	"cpu":      true,
	"test":     true,
	"tokens":   true,
	"wall":     true,
}

// RunMetrics captures the measurable attributes of one `./zn dream` run for z-nile/dream/spend.tsv.
type RunMetrics struct {
	When    string
	Subject string
	Added   int
	Removed int
	Minutes float64
	Records int
	Tokens  *int64
	Model   string
	Wall    *float64
	CPU     *float64
	AI      *float64
	Test    *float64
	CostUSD *float64
}

// RedactTasteCandidates renders the committed `## Taste candidates` lines for dream-log.
// Candidates with any "claude/" source have their correction text replaced so zero transcript text enters Git.
func RedactTasteCandidates(cs []TasteCandidate) []string {
	out := make([]string, len(cs))
	for i, c := range cs {
		hasClaude := false
		for _, s := range c.Sources {
			if strings.HasPrefix(s, "claude/") {
				hasClaude = true
				break
			}
		}
		if !hasClaude {
			out[i] = c.Line()
			continue
		}
		out[i] = fmt.Sprintf("- %s, dream %s: [redacted transcript correction (%d sources)]",
			c.Date, strings.Join(c.Sources, ", "), len(c.Sources))
	}
	return out
}

// DiffLines computes added and removed line counts between prev and next.
// Common prefix and suffix lines are trimmed first; if the interior exceeds 4096x4096 cells,
// it falls back to line-multiset delta so memory stays bounded.
func DiffLines(prev, next string) (added, removed int) {
	split := func(s string) []string {
		if s == "" {
			return nil
		}
		return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
	}
	a, b := split(prev), split(next)
	prefix := 0
	for prefix < len(a) && prefix < len(b) && a[prefix] == b[prefix] {
		prefix++
	}
	aEnd, bEnd := len(a), len(b)
	for aEnd > prefix && bEnd > prefix && a[aEnd-1] == b[bEnd-1] {
		aEnd--
		bEnd--
	}
	aMid, bMid := a[prefix:aEnd], b[prefix:bEnd]
	n, m := len(aMid), len(bMid)
	if n == 0 || m == 0 {
		return m, n
	}
	if int64(n)*int64(m) > diffCellLimit {
		counts := make(map[string]int, n)
		for _, line := range aMid {
			counts[line]++
		}
		common := 0
		for _, line := range bMid {
			if counts[line] > 0 {
				counts[line]--
				common++
			}
		}
		return m - common, n - common
	}
	// Space-optimized LCS using two rows.
	prevRow := make([]int, m+1)
	currRow := make([]int, m+1)
	for i := n - 1; i >= 0; i-- {
		ai := aMid[i]
		for j := m - 1; j >= 0; j-- {
			if ai == bMid[j] {
				currRow[j] = prevRow[j+1] + 1
			} else if prevRow[j] >= currRow[j+1] {
				currRow[j] = prevRow[j]
			} else {
				currRow[j] = currRow[j+1]
			}
		}
		prevRow, currRow = currRow, prevRow
	}
	lcs := prevRow[0]
	return m - lcs, n - lcs
}

func cleanCell(s string) string {
	return strings.NewReplacer("\t", "", "\r", "", "\n", "").Replace(s)
}

func fmtFloatPtr(p *float64, prec int) string {
	if p == nil {
		return ""
	}
	return strconv.FormatFloat(*p, 'f', prec, 64)
}

func fmtInt64Ptr(p *int64) string {
	if p == nil {
		return ""
	}
	return strconv.FormatInt(*p, 10)
}

// FormatSpendRow formats m as one canonical 14-column TSV row for z-nile/dream/spend.tsv.
func FormatSpendRow(m RunMetrics) string {
	var unmeasured []string
	if m.AI == nil {
		unmeasured = append(unmeasured, "ai")
	}
	if m.CostUSD == nil {
		unmeasured = append(unmeasured, "cost_usd")
	}
	if m.CPU == nil {
		unmeasured = append(unmeasured, "cpu")
	}
	if m.Test == nil {
		unmeasured = append(unmeasured, "test")
	}
	if m.Tokens == nil {
		unmeasured = append(unmeasured, "tokens")
	}
	if m.Wall == nil {
		unmeasured = append(unmeasured, "wall")
	}
	sort.Strings(unmeasured)

	cols := []string{
		cleanCell(m.When),
		cleanCell(m.Subject),
		strconv.Itoa(m.Added),
		strconv.Itoa(m.Removed),
		fmt.Sprintf("%.1f", m.Minutes),
		strconv.Itoa(m.Records),
		fmtInt64Ptr(m.Tokens),
		cleanCell(m.Model),
		fmtFloatPtr(m.Wall, 3),
		fmtFloatPtr(m.CPU, 3),
		fmtFloatPtr(m.AI, 3),
		fmtFloatPtr(m.Test, 3),
		fmtFloatPtr(m.CostUSD, 4),
		strings.Join(unmeasured, ","),
	}
	return strings.Join(cols, "\t")
}

// AppendSpendTSV validates existing (or initializes with DreamSpendHeader when empty) and appends m.
func AppendSpendTSV(existing string, m RunMetrics) (string, error) {
	if existing == "" {
		return DreamSpendHeader + "\n" + FormatSpendRow(m) + "\n", nil
	}
	firstLine, _, _ := strings.Cut(existing, "\n")
	if firstLine != DreamSpendHeader {
		return "", fmt.Errorf("%s: malformed header %q (want %q)", DreamSpendPath, firstLine, DreamSpendHeader)
	}
	base := existing
	if !strings.HasSuffix(base, "\n") {
		base += "\n"
	}
	return base + FormatSpendRow(m) + "\n", nil
}

// ParseSpendTSV is the single reader for z-nile/dream/spend.tsv.
func ParseSpendTSV(text string) ([]RunMetrics, error) {
	if text == "" {
		return nil, fmt.Errorf("%s: empty file", DreamSpendPath)
	}
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	if lines[0] != DreamSpendHeader {
		return nil, fmt.Errorf("%s: malformed header %q (want %q)", DreamSpendPath, lines[0], DreamSpendHeader)
	}
	out := make([]RunMetrics, 0, len(lines)-1)
	for i, line := range lines[1:] {
		if line == "" {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) != 14 {
			return nil, fmt.Errorf("%s: line %d has %d columns (want 14)", DreamSpendPath, i+2, len(fields))
		}
		added, err := strconv.Atoi(fields[2])
		if err != nil {
			return nil, fmt.Errorf("%s: line %d invalid added %q: %w", DreamSpendPath, i+2, fields[2], err)
		}
		removed, err := strconv.Atoi(fields[3])
		if err != nil {
			return nil, fmt.Errorf("%s: line %d invalid removed %q: %w", DreamSpendPath, i+2, fields[3], err)
		}
		minutes, err := strconv.ParseFloat(fields[4], 64)
		if err != nil {
			return nil, fmt.Errorf("%s: line %d invalid minutes %q: %w", DreamSpendPath, i+2, fields[4], err)
		}
		records, err := strconv.Atoi(fields[5])
		if err != nil {
			return nil, fmt.Errorf("%s: line %d invalid records %q: %w", DreamSpendPath, i+2, fields[5], err)
		}
		parseInt64Ptr := func(s, col string) (*int64, error) {
			if s == "" {
				return nil, nil
			}
			v, err := strconv.ParseInt(s, 10, 64)
			if err != nil {
				return nil, fmt.Errorf("%s: line %d invalid %s %q: %w", DreamSpendPath, i+2, col, s, err)
			}
			return &v, nil
		}
		parseFloat64Ptr := func(s, col string) (*float64, error) {
			if s == "" {
				return nil, nil
			}
			v, err := strconv.ParseFloat(s, 64)
			if err != nil {
				return nil, fmt.Errorf("%s: line %d invalid %s %q: %w", DreamSpendPath, i+2, col, s, err)
			}
			return &v, nil
		}
		tokens, err := parseInt64Ptr(fields[6], "tokens")
		if err != nil {
			return nil, err
		}
		wall, err := parseFloat64Ptr(fields[8], "wall")
		if err != nil {
			return nil, err
		}
		cpu, err := parseFloat64Ptr(fields[9], "cpu")
		if err != nil {
			return nil, err
		}
		ai, err := parseFloat64Ptr(fields[10], "ai")
		if err != nil {
			return nil, err
		}
		testDur, err := parseFloat64Ptr(fields[11], "test")
		if err != nil {
			return nil, err
		}
		costUSD, err := parseFloat64Ptr(fields[12], "cost_usd")
		if err != nil {
			return nil, err
		}
		if fields[13] != "" {
			for _, flag := range strings.Split(fields[13], ",") {
				if !validUnmeasuredFlags[flag] {
					return nil, fmt.Errorf("%s: line %d unknown unmeasured flag %q", DreamSpendPath, i+2, flag)
				}
			}
		}
		out = append(out, RunMetrics{
			When:    fields[0],
			Subject: fields[1],
			Added:   added,
			Removed: removed,
			Minutes: minutes,
			Records: records,
			Tokens:  tokens,
			Model:   fields[7],
			Wall:    wall,
			CPU:     cpu,
			AI:      ai,
			Test:    testDur,
			CostUSD: costUSD,
		})
	}
	return out, nil
}
