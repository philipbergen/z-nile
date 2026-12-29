// Package spendutil provides single-reader spend ledgers, measure buffers, cost rows, session spans, rework classification, git history, and dispatcher pending spend readers.
package spendutil

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// Phases lists the lifecycle spend phases in canonical order matching ledger.PHASES.
var Phases = []string{"capture", "prep", "design-review", "build", "code-review", "deliver"}

// ExtraPhases lists measured non-lifecycle spend phases matching ledger.EXTRA.
var ExtraPhases = []string{"test", "other", "idea", "idea-challenge"}

// Header, HeaderModel, and HeaderMeasured are the canonical markdown table headers of spend.md.
const (
	Header = "| # | when | commit | +lines | -lines | minutes | attribution | phase | tokens |\n" +
		"|---|---|---|---|---|---|---|---|---|\n"
	HeaderModel = "| # | when | commit | +lines | -lines | minutes | attribution | phase | tokens | model |\n" +
		"|---|---|---|---|---|---|---|---|---|---|\n"
	HeaderMeasured = "| # | when | commit | +lines | -lines | minutes | attribution | phase | tokens | model | wall | cpu | ai | test |\n" +
		"|---|---|---|---|---|---|---|---|---|---|---|---|---|---|\n"
)

// Row represents one spend entry from spend.md or spend.d/*.tsv.
type Row struct {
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

// Totals holds summed lines, minutes, record count, and tokens across spend rows.
type Totals struct {
	Added   int
	Removed int
	Minutes float64
	Records int
	Tokens  int64
}

// Cost holds separated reported minutes and measured seconds/tokens across spend rows.
type Cost struct {
	Reported   float64
	Wall       float64
	CPU        float64
	AI         float64
	Test       float64
	Tokens     int64
	N          int
	AIOpen     bool
	TokensOpen bool
}

// Ledger holds a parsed spend.md document header and ordered rows.
type Ledger struct {
	ID    string
	Title string
	Rows  []Row
}

// Share holds one issue's apportioned share of a commit or spend command.
type Share struct {
	ID      string
	Added   int
	Removed int
	Minutes float64
	How     string
	Tokens  *int64
}

// Reading holds session-measured tokens, AI seconds, and model for CommitRows.
type Reading struct {
	Tokens *int64
	AI     *float64
	Model  string
}

var (
	validPhaseSet    map[string]bool
	ledgerTitleRe    = regexp.MustCompile(`^# Spend:\s*(\S+) ?([^\n]*)`)
	ledgerRowStartRe = regexp.MustCompile(`^\|[ \t]*\d+[ \t]*\|`)
	ledgerHeaderRe   = regexp.MustCompile(`^\|[ \t]*#[ \t]*\|`)
	ledgerSepRe      = regexp.MustCompile(`^\|---`)
	ledgerDigitsRe   = regexp.MustCompile(`^\d+$`)
	ledgerFloatRe    = regexp.MustCompile(`^\d+\.?\d*$`)
	ledgerWhenRe     = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}`)
	ledgerModelRe    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
)

func init() {
	validPhaseSet = make(map[string]bool, len(Phases)+len(ExtraPhases))
	for _, p := range Phases {
		validPhaseSet[p] = true
	}
	for _, p := range ExtraPhases {
		validPhaseSet[p] = true
	}
}

// IsModel reports whether s is a valid spend ledger model identifier.
func IsModel(s string) bool {
	return ledgerModelRe.MatchString(s)
}

// IsPhase reports whether s is a known spend phase (lifecycle or extra).
func IsPhase(s string) bool {
	return validPhaseSet[s]
}

func tenths(n float64) int64 {
	return int64(math.Floor(n*10 + 0.5))
}

func parseCount(s string) (int, bool) {
	if !ledgerDigitsRe.MatchString(s) {
		return 0, false
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, false
	}
	return n, true
}

func parseCount64(s string) (int64, bool) {
	if !ledgerDigitsRe.MatchString(s) {
		return 0, false
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}

func hasRowFlag(r Row, name string) bool {
	return r.Unmeasured != "" && strings.Contains(","+r.Unmeasured+",", ","+name+",")
}

func isMeasuredRow(r Row) bool {
	return r.Wall != nil || r.CPU != nil || r.AI != nil || r.Test != nil || r.Unmeasured != ""
}

// ParseLedger parses a spend.md markdown ledger strictly matching ledger.luau:parse.
func ParseLedger(text string) (*Ledger, error) {
	out := &Ledger{Rows: make([]Row, 0)}
	if m := ledgerTitleRe.FindStringSubmatch(text); m != nil {
		out.ID = m[1]
		out.Title = m[2]
	}
	logical := make([]string, 0)
	pending := ""
	hasPending := false
	for _, line := range strings.Split(text, "\n") {
		if hasPending {
			pending += " " + line
			if strings.HasSuffix(line, "|") {
				logical = append(logical, pending)
				pending = ""
				hasPending = false
			}
		} else if ledgerRowStartRe.MatchString(line) && !strings.HasSuffix(line, "|") {
			pending = line
			hasPending = true
		} else {
			logical = append(logical, line)
		}
	}
	if hasPending {
		return nil, fmt.Errorf("not a spend row (unterminated): %s", pending)
	}
	for _, line := range logical {
		if !strings.HasPrefix(line, "|") {
			continue
		}
		if ledgerHeaderRe.MatchString(line) || ledgerSepRe.MatchString(line) {
			continue
		}
		if !strings.HasSuffix(line, "|") {
			return nil, fmt.Errorf("not a spend row: %s", line)
		}
		inner := line[1 : len(line)-1]
		rawCells := strings.Split(inner, "|")
		c := make([]string, len(rawCells))
		for i, rc := range rawCells {
			c[i] = strings.TrimSpace(rc)
		}
		if len(c) != 7 && len(c) != 9 && len(c) != 10 && len(c) != 14 {
			return nil, fmt.Errorf("not a spend row (7, 9, 10 or 14 cells): %s", line)
		}
		_, okN := parseCount(c[0])
		added, okA := parseCount(c[3])
		removed, okR := parseCount(c[4])
		var minutes float64
		okM := false
		if ledgerFloatRe.MatchString(c[5]) {
			if v, err := strconv.ParseFloat(c[5], 64); err == nil {
				minutes = v
				okM = true
			}
		} else if len(c) == 14 && c[5] == "" {
			minutes = 0
			okM = true
		}
		if !okN || !okA || !okR || !okM {
			return nil, fmt.Errorf("not a spend row (numbers): %s", line)
		}
		if !ledgerWhenRe.MatchString(c[1]) {
			return nil, fmt.Errorf("not a spend row (when): %s", line)
		}
		phase := "build"
		if len(c) >= 9 {
			phase = c[7]
		}
		if !IsPhase(phase) {
			return nil, fmt.Errorf("unknown phase %s: %s", phase, line)
		}
		var tok *int64
		flags := make([]string, 0)
		if len(c) >= 9 && c[8] != "" {
			if c[8] == "unmeasured" {
				flags = append(flags, "tokens")
			} else if v, ok := parseCount64(c[8]); ok {
				tok = &v
			} else {
				return nil, fmt.Errorf("not a spend row (tokens): %s", line)
			}
		}
		modelName := ""
		if (len(c) == 10 || len(c) == 14) && c[9] != "" {
			if !IsModel(c[9]) {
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
				if !ledgerFloatRe.MatchString(cell) {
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
		out.Rows = append(out.Rows, Row{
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
	return out, nil
}

// CostLedger sums reported minutes (excluding measured rows) and measured seconds/tokens across rows.
func CostLedger(rows []Row) Cost {
	c := Cost{N: len(rows)}
	var rep int64
	for _, r := range rows {
		if !isMeasuredRow(r) {
			rep += tenths(r.Minutes)
		}
		if r.Wall != nil {
			c.Wall += *r.Wall
		}
		if r.CPU != nil {
			c.CPU += *r.CPU
		}
		if r.AI != nil {
			c.AI += *r.AI
		}
		if r.Test != nil {
			c.Test += *r.Test
		}
		if r.Tokens != nil {
			c.Tokens += *r.Tokens
		}
		if hasRowFlag(r, "ai") {
			c.AIOpen = true
		}
		if hasRowFlag(r, "tokens") {
			c.TokensOpen = true
		}
	}
	c.Reported = float64(rep) / 10.0
	return c
}

// SumLedger totals lines, tenths-rounded minutes, record count, and tokens across rows.
func SumLedger(rows []Row) Totals {
	t := Totals{Records: len(rows)}
	var tm int64
	for _, r := range rows {
		t.Added += r.Added
		t.Removed += r.Removed
		tm += tenths(r.Minutes)
		if r.Tokens != nil {
			t.Tokens += *r.Tokens
		}
	}
	t.Minutes = float64(tm) / 10.0
	return t
}

// ByPhase groups rows by phase and sums each phase into Totals.
func ByPhase(rows []Row) map[string]Totals {
	groups := make(map[string][]Row, len(Phases))
	for _, p := range Phases {
		groups[p] = nil
	}
	for _, r := range rows {
		groups[r.Phase] = append(groups[r.Phase], r)
	}
	out := make(map[string]Totals, len(groups))
	for p, g := range groups {
		out[p] = SumLedger(g)
	}
	return out
}

func cleanLedgerCell(s string) string {
	r := strings.NewReplacer("|", "/", "\r", " ", "\n", " ")
	return strings.TrimSpace(r.Replace(s))
}

func secondsCell(r Row, name string, n *float64) string {
	if hasRowFlag(r, name) {
		return "unmeasured"
	}
	if n == nil {
		return ""
	}
	return fmt.Sprintf("%.3f", *n)
}

func tokensCell(r Row) string {
	if hasRowFlag(r, "tokens") {
		return "unmeasured"
	}
	if r.Tokens == nil {
		return ""
	}
	return strconv.FormatInt(*r.Tokens, 10)
}

// RenderLedger formats id, title, and rows into canonical spend.md markdown.
func RenderLedger(id, title string, rows []Row) string {
	withModel := false
	withMeasured := false
	for _, r := range rows {
		if r.Model != "" {
			withModel = true
		}
		if isMeasuredRow(r) {
			withMeasured = true
		}
	}
	hdr := Header
	if withMeasured {
		hdr = HeaderMeasured
	} else if withModel {
		hdr = HeaderModel
	}
	lines := make([]string, 0, len(rows)+6)
	lines = append(lines, fmt.Sprintf("# Spend: %s %s", id, title), "", strings.TrimSuffix(hdr, "\n"))
	for i, r := range rows {
		base := fmt.Sprintf(
			"| %d | %s | %s | %d | %d | %.1f | %s | %s | %s |",
			i+1,
			r.When,
			cleanLedgerCell(r.Subject),
			r.Added,
			r.Removed,
			float64(tenths(r.Minutes))/10.0,
			cleanLedgerCell(r.How),
			r.Phase,
			tokensCell(r),
		)
		if withMeasured {
			base += fmt.Sprintf(
				" %s | %s | %s | %s | %s |",
				r.Model,
				secondsCell(r, "wall", r.Wall),
				secondsCell(r, "cpu", r.CPU),
				secondsCell(r, "ai", r.AI),
				secondsCell(r, "test", r.Test),
			)
		} else if withModel {
			base += fmt.Sprintf(" %s |", r.Model)
		}
		lines = append(lines, base)
	}
	t := SumLedger(rows)
	lines = append(lines, "")
	lines = append(lines, fmt.Sprintf("**Total:** +%d / -%d lines, %.1f agent-minutes, %d tokens over %d records",
		t.Added, t.Removed, t.Minutes, t.Tokens, t.Records))
	lines = append(lines, fmt.Sprintf("<!-- totals: added=%d removed=%d minutes=%.1f records=%d tokens=%d -->",
		t.Added, t.Removed, t.Minutes, t.Records, t.Tokens))
	return strings.Join(lines, "\n") + "\n"
}

// AppendLedger validates row and appends it to an existing or fresh spend.md text.
func AppendLedger(text *string, id, title string, row Row) (string, error) {
	rows := make([]Row, 0)
	if text != nil {
		parsed, err := ParseLedger(*text)
		if err != nil {
			return "", fmt.Errorf("spend.md does not parse: %s", err.Error())
		}
		rows = parsed.Rows
		if parsed.ID != "" {
			id = parsed.ID
			title = parsed.Title
		}
	}
	if !IsPhase(row.Phase) {
		return "", fmt.Errorf("unknown phase %s", row.Phase)
	}
	if row.Model != "" && !IsModel(row.Model) {
		return "", fmt.Errorf("not a model id: %s", row.Model)
	}
	rows = append(rows, row)
	return RenderLedger(id, title, rows), nil
}

func sameInt64Ptr(a, b *int64) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func sameFloat64Ptr(a, b *float64) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func sameRow(a, b Row) bool {
	return a.When == b.When &&
		a.Subject == b.Subject &&
		a.Added == b.Added &&
		a.Removed == b.Removed &&
		tenths(a.Minutes) == tenths(b.Minutes) &&
		a.How == b.How &&
		a.Phase == b.Phase &&
		sameInt64Ptr(a.Tokens, b.Tokens) &&
		a.Model == b.Model &&
		sameFloat64Ptr(a.Wall, b.Wall) &&
		sameFloat64Ptr(a.CPU, b.CPU) &&
		sameFloat64Ptr(a.AI, b.AI) &&
		sameFloat64Ptr(a.Test, b.Test) &&
		a.Unmeasured == b.Unmeasured &&
		a.WorkProfile == b.WorkProfile &&
		sameInt64Ptr(a.TokensIn, b.TokensIn) &&
		sameInt64Ptr(a.TokensOut, b.TokensOut) &&
		sameInt64Ptr(a.TokensCached, b.TokensCached) &&
		sameFloat64Ptr(a.ListUSD, b.ListUSD) &&
		a.ReworkKind == b.ReworkKind &&
		a.SkillsSHA == b.SkillsSHA &&
		a.CLI == b.CLI &&
		a.Worker == b.Worker &&
		a.Alias == b.Alias
}

// LedgerExtends reports whether every row in prefix equals the corresponding leading row in rows.
func LedgerExtends(prefix, rows []Row) bool {
	if len(prefix) > len(rows) {
		return false
	}
	for i, r := range prefix {
		if !sameRow(r, rows[i]) {
			return false
		}
	}
	return true
}

// LedgerAppendOnly verifies newText is canonical for id and strictly appends at least one row to old.
func LedgerAppendOnly(old *string, newText, id string) error {
	n, err := ParseLedger(newText)
	if err != nil {
		return fmt.Errorf("the new spend.md does not parse: %s", err.Error())
	}
	if n.ID != id {
		return fmt.Errorf("the spend.md title names %s, not %s", n.ID, id)
	}
	if newText != RenderLedger(n.ID, n.Title, n.Rows) {
		return fmt.Errorf("the new spend.md is not in the ledger's own form (rows, numbering or totals)")
	}
	before := 0
	if old != nil {
		o, oerr := ParseLedger(*old)
		if oerr != nil {
			return fmt.Errorf("spend.md on origin/main does not parse (%s); fix it by pull request", oerr.Error())
		}
		if o.ID != "" && (o.ID != n.ID || o.Title != n.Title) {
			return fmt.Errorf("a published spend row may not change the ledger's title")
		}
		for i, r := range o.Rows {
			if i >= len(n.Rows) || !sameRow(r, n.Rows[i]) {
				return fmt.Errorf("row %d differs from origin/main: rows are only appended", i+1)
			}
		}
		before = len(o.Rows)
	}
	if len(n.Rows) <= before {
		return fmt.Errorf("no row was appended")
	}
	return nil
}

// CommitRows builds one measured Row per share for a commit, placing reading on the first share only.
func CommitRows(message, when, phase string, shares []Share, model string, reading *Reading, readingFlags string) []Row {
	subject := message
	if nl := strings.IndexByte(message, '\n'); nl >= 0 {
		subject = message[:nl]
	}
	rows := make([]Row, 0, len(shares))
	for i, share := range shares {
		var mine *Reading
		if i == 0 {
			mine = reading
		}
		m := model
		if m == "" && mine != nil {
			m = mine.Model
		}
		var tok *int64
		var ai *float64
		flags := "tokens,wall,cpu,ai"
		if mine != nil {
			tok = mine.Tokens
			ai = mine.AI
			flags = readingFlags
		}
		rows = append(rows, Row{
			When:       when,
			Subject:    subject,
			Added:      share.Added,
			Removed:    share.Removed,
			Minutes:    0,
			How:        "measured",
			Phase:      phase,
			Tokens:     tok,
			Model:      m,
			AI:         ai,
			Unmeasured: flags,
		})
	}
	return rows
}

// CommitTrailers renders Issue: trailers for shares/rows plus an optional Session: trailer line.
func CommitTrailers(phase string, shares []Share, rows []Row, note string) ([]string, error) {
	if len(rows) != len(shares) {
		return nil, fmt.Errorf("commitTrailers: %d rows for %d shares; each share needs exactly its own row", len(rows), len(shares))
	}
	lines := make([]string, 0, len(shares)+1)
	for i, share := range shares {
		row := rows[i]
		line := fmt.Sprintf("Issue: %s +%d/-%d %.1fm", share.ID, share.Added, share.Removed, share.Minutes)
		if phase != "build" {
			line += " " + phase
		}
		shown := row.Tokens
		if shown == nil {
			shown = share.Tokens
		}
		if shown != nil {
			line += fmt.Sprintf(" %d tokens", *shown)
		}
		if row.Model != "" {
			line += " " + row.Model
		}
		lines = append(lines, line)
	}
	if note != "" {
		lines = append(lines, "Session: "+note)
	}
	return lines, nil
}
