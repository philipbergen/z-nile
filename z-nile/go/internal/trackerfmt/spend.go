package trackerfmt

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// SpendTSVHeader is the canonical 12-column header for spend.d/*.tsv and refs/zn/state/spend blobs.
const SpendTSVHeader = "when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured"

// ProfileSpendTSVHeader is the 13-column header used when any row carries work_profile.
const ProfileSpendTSVHeader = SpendTSVHeader + "\twork_profile"

// ExtendedSpendTSVHeader is the 22-column header preserving work_profile at index 12 and appending telemetry at indices 13..21.
const ExtendedSpendTSVHeader = ProfileSpendTSVHeader + "\ttokens_in\ttokens_out\ttokens_cached\tlist_usd\trework_kind\tskills_sha\tcli\tworker\talias"

// SpendRow represents one spend entry parsed from spend.md, spend.d/*.tsv, or refs/zn/state/spend.
type SpendRow struct {
	When         string
	Subject      string
	Added        int
	Removed      int
	Minutes      float64
	How          string
	Phase        string
	Tokens       *int64
	Model        string
	Wall         *float64
	CPU          *float64
	AI           *float64
	Test         *float64
	Unmeasured   string
	WorkProfile  string
	TokensIn     *int64
	TokensOut    *int64
	TokensCached *int64
	ListUSD      *float64
	ReworkKind   string
	SkillsSHA    string
	CLI          string
	Worker       string
	Alias        string
}

// SpendTotals holds summed tokens and tenths-rounded minutes across spend rows.
type SpendTotals struct {
	Tokens  int64
	Minutes float64
	Records int
}

var (
	spendPhases = map[string]bool{
		"capture": true, "prep": true, "design-review": true, "build": true, "code-review": true, "deliver": true,
		"test": true, "other": true, "idea": true, "idea-challenge": true,
	}
	spendRowStartRe = regexp.MustCompile(`^\|[ \t]*\d+[ \t]*\|`)
	spendHeaderRe   = regexp.MustCompile(`^\|[ \t]*#[ \t]*\|`)
	spendSepRe      = regexp.MustCompile(`^\|---`)
	spendDigitsRe   = regexp.MustCompile(`^\d+$`)
	spendFloatRe    = regexp.MustCompile(`^\d+\.?\d*$`)
	spendWhenRe     = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}`)
	spendModelRe    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
)

func spendTenths(n float64) int64 {
	return int64(math.Floor(n*10 + 0.5))
}

func spendHasFlag(flags, name string) bool {
	return flags != "" && strings.Contains(","+flags+",", ","+name+",")
}

func cleanSpendTSVCell(s string) string {
	s = strings.ReplaceAll(s, "\t", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.TrimSpace(s)
}

func normSpendFlags(raw string) string {
	if raw == "" {
		return ""
	}
	seen := map[string]bool{}
	var out []string
	for _, p := range strings.Split(raw, ",") {
		p = strings.TrimSpace(p)
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	sort.Strings(out)
	return strings.Join(out, ",")
}

func hasExtendedSpendRow(r SpendRow) bool {
	return r.TokensIn != nil || r.TokensOut != nil || r.TokensCached != nil || r.ListUSD != nil ||
		r.ReworkKind != "" || r.SkillsSHA != "" || r.CLI != "" || r.Worker != "" || r.Alias != ""
}

func isValidSpendReworkKind(s string) bool {
	switch s {
	case "", "first-pass", "review-finding", "send-back", "defect":
		return true
	default:
		return false
	}
}

// RenderSpendTSVRow serializes one SpendRow into its canonical 12-column, 13-column (with WorkProfile), or 22-column (with extended telemetry) TSV line for deduplication.
func RenderSpendTSVRow(r SpendRow) string {
	flags := normSpendFlags(r.Unmeasured)
	shownFloat := func(name string, v *float64) string {
		if spendHasFlag(flags, name) || v == nil {
			return ""
		}
		return fmt.Sprintf("%.3f", *v)
	}
	shownInt := func(name string, v *int64) string {
		if spendHasFlag(flags, name) || v == nil {
			return ""
		}
		return strconv.FormatInt(*v, 10)
	}
	optInt := func(v *int64) string {
		if v == nil {
			return ""
		}
		return strconv.FormatInt(*v, 10)
	}
	optUSD := func(v *float64) string {
		if v == nil {
			return ""
		}
		return fmt.Sprintf("%.6f", *v)
	}
	cols := []string{
		cleanSpendTSVCell(r.When),
		cleanSpendTSVCell(r.Subject),
		strconv.Itoa(r.Added),
		strconv.Itoa(r.Removed),
		cleanSpendTSVCell(r.Phase),
		shownInt("tokens", r.Tokens),
		cleanSpendTSVCell(r.Model),
		shownFloat("wall", r.Wall),
		shownFloat("cpu", r.CPU),
		shownFloat("ai", r.AI),
		shownFloat("test", r.Test),
		cleanSpendTSVCell(flags),
	}
	if hasExtendedSpendRow(r) {
		cols = append(cols,
			cleanSpendTSVCell(r.WorkProfile),
			optInt(r.TokensIn),
			optInt(r.TokensOut),
			optInt(r.TokensCached),
			optUSD(r.ListUSD),
			cleanSpendTSVCell(r.ReworkKind),
			cleanSpendTSVCell(r.SkillsSHA),
			cleanSpendTSVCell(r.CLI),
			cleanSpendTSVCell(r.Worker),
			cleanSpendTSVCell(r.Alias),
		)
	} else if r.WorkProfile != "" {
		cols = append(cols, cleanSpendTSVCell(r.WorkProfile))
	}
	return strings.Join(cols, "\t")
}

// ParseSpendTSV parses a 12-column, 13-column (with work_profile), or 22-column (with extended telemetry) spend.d/*.tsv or refs/zn/state/spend text into SpendRow values.
func ParseSpendTSV(text string) ([]SpendRow, error) {
	rows := make([]SpendRow, 0)
	first := true
	headerCols := 12
	for _, raw := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if raw == "" {
			continue
		}
		if first {
			first = false
			switch raw {
			case SpendTSVHeader:
				headerCols = 12
			case ProfileSpendTSVHeader:
				headerCols = 13
			case ExtendedSpendTSVHeader:
				headerCols = 22
			default:
				return nil, fmt.Errorf("not a measured tsv")
			}
			continue
		}
		parts := strings.Split(raw, "\t")
		if len(parts) < 12 {
			return nil, fmt.Errorf("short row")
		}
		flags := normSpendFlags(parts[11])
		numFloat := func(name, s string) *float64 {
			if spendHasFlag(flags, name) || s == "" {
				return nil
			}
			if v, err := strconv.ParseFloat(s, 64); err == nil {
				return &v
			}
			return nil
		}
		var tok *int64
		if !spendHasFlag(flags, "tokens") && parts[5] != "" {
			if v, err := strconv.ParseInt(parts[5], 10, 64); err == nil {
				tok = &v
			}
		}
		added, _ := strconv.Atoi(parts[2])
		removed, _ := strconv.Atoi(parts[3])
		row := SpendRow{
			When:       parts[0],
			Subject:    parts[1],
			Added:      added,
			Removed:    removed,
			Minutes:    0,
			How:        "measured",
			Phase:      parts[4],
			Tokens:     tok,
			Model:      parts[6],
			Wall:       numFloat("wall", parts[7]),
			CPU:        numFloat("cpu", parts[8]),
			AI:         numFloat("ai", parts[9]),
			Test:       numFloat("test", parts[10]),
			Unmeasured: flags,
		}
		if headerCols >= 13 && len(parts) >= 13 {
			row.WorkProfile = parts[12]
		}
		if headerCols >= 22 {
			parseOptI := func(idx int, label string) (*int64, error) {
				if idx >= len(parts) || parts[idx] == "" {
					return nil, nil
				}
				v, err := strconv.ParseInt(parts[idx], 10, 64)
				if err != nil || v < 0 {
					return nil, fmt.Errorf("invalid %s %q", label, parts[idx])
				}
				return &v, nil
			}
			var perr error
			if row.TokensIn, perr = parseOptI(13, "tokens_in"); perr != nil {
				return nil, perr
			}
			if row.TokensOut, perr = parseOptI(14, "tokens_out"); perr != nil {
				return nil, perr
			}
			if row.TokensCached, perr = parseOptI(15, "tokens_cached"); perr != nil {
				return nil, perr
			}
			if len(parts) > 16 && parts[16] != "" {
				v, err := strconv.ParseFloat(parts[16], 64)
				if err != nil || v < 0 {
					return nil, fmt.Errorf("invalid list_usd %q", parts[16])
				}
				row.ListUSD = &v
			}
			if len(parts) > 17 {
				if !isValidSpendReworkKind(parts[17]) {
					return nil, fmt.Errorf("invalid rework_kind %q", parts[17])
				}
				row.ReworkKind = parts[17]
			}
			if len(parts) > 18 {
				row.SkillsSHA = parts[18]
			}
			if len(parts) > 19 {
				row.CLI = parts[19]
			}
			if len(parts) > 20 {
				row.Worker = parts[20]
			}
			if len(parts) > 21 {
				row.Alias = parts[21]
			}
		}
		rows = append(rows, row)
	}
	if first {
		return nil, fmt.Errorf("empty")
	}
	return rows, nil
}

// ParseSpendLedgerRows parses rows from a spend.md markdown ledger table.
func ParseSpendLedgerRows(text string) ([]SpendRow, error) {
	logical := make([]string, 0)
	pending := ""
	hasPending := false
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if hasPending {
			pending += " " + line
			if strings.HasSuffix(line, "|") {
				logical = append(logical, pending)
				pending = ""
				hasPending = false
			}
		} else if spendRowStartRe.MatchString(line) && !strings.HasSuffix(line, "|") {
			pending = line
			hasPending = true
		} else {
			logical = append(logical, line)
		}
	}
	if hasPending {
		return nil, fmt.Errorf("not a spend row (unterminated): %s", pending)
	}
	rows := make([]SpendRow, 0)
	for _, line := range logical {
		if !strings.HasPrefix(line, "|") || spendHeaderRe.MatchString(line) || spendSepRe.MatchString(line) {
			continue
		}
		if !strings.HasSuffix(line, "|") {
			return nil, fmt.Errorf("not a spend row: %s", line)
		}
		rawCells := strings.Split(line[1:len(line)-1], "|")
		c := make([]string, len(rawCells))
		for i, rc := range rawCells {
			c[i] = strings.TrimSpace(rc)
		}
		if len(c) != 7 && len(c) != 9 && len(c) != 10 && len(c) != 14 {
			return nil, fmt.Errorf("not a spend row (7, 9, 10 or 14 cells): %s", line)
		}
		if !spendDigitsRe.MatchString(c[0]) || !spendDigitsRe.MatchString(c[3]) || !spendDigitsRe.MatchString(c[4]) {
			return nil, fmt.Errorf("not a spend row (numbers): %s", line)
		}
		added, _ := strconv.Atoi(c[3])
		removed, _ := strconv.Atoi(c[4])
		var minutes float64
		if spendFloatRe.MatchString(c[5]) {
			v, err := strconv.ParseFloat(c[5], 64)
			if err != nil {
				return nil, fmt.Errorf("not a spend row (minutes): %s", line)
			}
			minutes = v
		} else if !(len(c) == 14 && c[5] == "") {
			return nil, fmt.Errorf("not a spend row (numbers): %s", line)
		}
		if !spendWhenRe.MatchString(c[1]) {
			return nil, fmt.Errorf("not a spend row (when): %s", line)
		}
		phase := "build"
		if len(c) >= 9 {
			phase = c[7]
		}
		if !spendPhases[phase] {
			return nil, fmt.Errorf("unknown phase %s: %s", phase, line)
		}
		var tok *int64
		var flags []string
		if len(c) >= 9 && c[8] != "" {
			if c[8] == "unmeasured" {
				flags = append(flags, "tokens")
			} else if spendDigitsRe.MatchString(c[8]) {
				v, err := strconv.ParseInt(c[8], 10, 64)
				if err != nil {
					return nil, fmt.Errorf("not a spend row (tokens): %s", line)
				}
				tok = &v
			} else {
				return nil, fmt.Errorf("not a spend row (tokens): %s", line)
			}
		}
		modelName := ""
		if (len(c) == 10 || len(c) == 14) && c[9] != "" {
			if !spendModelRe.MatchString(c[9]) {
				return nil, fmt.Errorf("not a spend row (model): %s", line)
			}
			modelName = c[9]
		}
		var wall, cpu, ai, testSec *float64
		if len(c) == 14 {
			parseSec := func(cell, name string) (*float64, error) {
				if cell == "" {
					return nil, nil
				}
				if cell == "unmeasured" {
					flags = append(flags, name)
					return nil, nil
				}
				if !spendFloatRe.MatchString(cell) {
					return nil, fmt.Errorf("not a spend row (%s): %s", name, line)
				}
				v, err := strconv.ParseFloat(cell, 64)
				if err != nil {
					return nil, fmt.Errorf("not a spend row (%s): %s", name, line)
				}
				return &v, nil
			}
			var serr error
			if wall, serr = parseSec(c[10], "wall"); serr != nil {
				return nil, serr
			}
			if cpu, serr = parseSec(c[11], "cpu"); serr != nil {
				return nil, serr
			}
			if ai, serr = parseSec(c[12], "ai"); serr != nil {
				return nil, serr
			}
			if testSec, serr = parseSec(c[13], "test"); serr != nil {
				return nil, serr
			}
		}
		rows = append(rows, SpendRow{
			When:       c[1],
			Subject:    c[2],
			Added:      added,
			Removed:    removed,
			Minutes:    minutes,
			How:        c[6],
			Phase:      phase,
			Tokens:     tok,
			Model:      modelName,
			Wall:       wall,
			CPU:        cpu,
			AI:         ai,
			Test:       testSec,
			Unmeasured: strings.Join(flags, ","),
		})
	}
	return rows, nil
}

// UnionSpendRows combines committed spend.md/spend.d rows with bus TSV rows (filtered by lifeCut YYYY-MM-DD and deduplicated).
func UnionSpendRows(committed []SpendRow, busTSVs map[string]string, lifeCut string) []SpendRow {
	seen := make(map[string]bool, len(committed)+len(busTSVs)*4)
	all := make([]SpendRow, 0, len(committed)+len(busTSVs)*4)
	for _, r := range committed {
		all = append(all, r)
		seen[RenderSpendTSVRow(r)] = true
	}
	if len(busTSVs) > 0 {
		keys := sortedMapKeys(busTSVs)
		for _, k := range keys {
			parsed, err := ParseSpendTSV(busTSVs[k])
			if err != nil {
				continue
			}
			for _, r := range parsed {
				if lifeCut != "" && len(r.When) >= len(lifeCut) && r.When[:len(lifeCut)] < lifeCut {
					continue
				}
				key := RenderSpendTSVRow(r)
				if seen[key] {
					continue
				}
				seen[key] = true
				all = append(all, r)
			}
		}
	}
	return all
}

// UnionAndSumSpend combines committed spend.md/spend.d rows with bus TSV rows (filtered by lifeCut YYYY-MM-DD and deduplicated) and totals tokens and minutes.
func UnionAndSumSpend(committed []SpendRow, busTSVs map[string]string, lifeCut string) SpendTotals {
	all := UnionSpendRows(committed, busTSVs, lifeCut)
	var tm int64
	out := SpendTotals{Records: len(all)}
	for _, r := range all {
		tm += spendTenths(r.Minutes)
		if r.Tokens != nil {
			out.Tokens += *r.Tokens
		}
	}
	out.Minutes = float64(tm) / 10.0
	return out
}
