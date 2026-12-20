package budget

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"znile/internal/statebus"
)

// LedgerHeader is the canonical 10-column header shared with statebus.BudgetHeader.
const LedgerHeader = statebus.BudgetHeader

// LedgerRow is one metered USD spend record stored on refs/zn/state/budget.
type LedgerRow struct {
	When      time.Time
	Tributary string
	Period    string
	RunID     string
	ItemID    string
	Phase     string
	Model     string
	CostUSD   float64
	Tokens    int64
	Outcome   string
}

// ParseLedgerTSV parses and validates a budget TSV blob against expectedTributary.
func ParseLedgerTSV(expectedTributary, text string) ([]LedgerRow, error) {
	norm := strings.ReplaceAll(text, "\r\n", "\n")
	if strings.TrimSpace(norm) == "" {
		return nil, nil
	}
	var out []LedgerRow
	sawHeader := false
	for idx, raw := range strings.Split(norm, "\n") {
		line := strings.TrimRight(raw, "\r\n")
		if strings.TrimSpace(line) == "" {
			continue
		}
		if !sawHeader {
			if line != LedgerHeader {
				return nil, fmt.Errorf("line %d: expected budget header %q, got %q", idx+1, LedgerHeader, line)
			}
			sawHeader = true
			continue
		}
		if err := statebus.ValidateBudgetRow(expectedTributary, line); err != nil {
			return nil, fmt.Errorf("line %d: %w", idx+1, err)
		}
		f := strings.Split(line, "\t")
		when, err := time.Parse(time.RFC3339, f[0])
		if err != nil {
			return nil, fmt.Errorf("line %d: invalid when %q: %w", idx+1, f[0], err)
		}
		cost, err := strconv.ParseFloat(f[7], 64)
		if err != nil || math.IsNaN(cost) || math.IsInf(cost, 0) || cost < 0 {
			return nil, fmt.Errorf("line %d: invalid cost_usd %q", idx+1, f[7])
		}
		toks, err := strconv.ParseInt(f[8], 10, 64)
		if err != nil || toks < 0 {
			return nil, fmt.Errorf("line %d: invalid tokens %q", idx+1, f[8])
		}
		out = append(out, LedgerRow{
			When:      when.UTC(),
			Tributary: f[1],
			Period:    f[2],
			RunID:     f[3],
			ItemID:    f[4],
			Phase:     f[5],
			Model:     f[6],
			CostUSD:   cost,
			Tokens:    toks,
			Outcome:   f[9],
		})
	}
	return out, nil
}

func sanitizeField(s string) string {
	return strings.NewReplacer("\t", " ", "\r", " ", "\n", " ").Replace(s)
}

// RenderLedgerRow formats one LedgerRow as a 10-column TSV line without a trailing newline.
func RenderLedgerRow(r LedgerRow) string {
	return strings.Join([]string{
		r.When.UTC().Format(time.RFC3339),
		sanitizeField(r.Tributary),
		sanitizeField(r.Period),
		sanitizeField(r.RunID),
		sanitizeField(r.ItemID),
		sanitizeField(r.Phase),
		sanitizeField(r.Model),
		strconv.FormatFloat(r.CostUSD, 'f', 4, 64),
		strconv.FormatInt(r.Tokens, 10),
		sanitizeField(r.Outcome),
	}, "\t")
}

// AppendLedgerTSV appends rows to an existing TSV body, ensuring the canonical header and deduplicating exact lines.
func AppendLedgerTSV(existing string, rows []LedgerRow) string {
	rendered := make([]string, 0, len(rows))
	for _, r := range rows {
		rendered = append(rendered, RenderLedgerRow(r))
	}
	incoming := LedgerHeader + "\n" + strings.Join(rendered, "\n") + "\n"
	merged, err := statebus.MergeBudgetTSV("", existing, incoming)
	if err != nil {
		return existing
	}
	return merged
}
