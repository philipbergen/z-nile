package spendutil

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

// BufferAgeMS is the 14-day retention window for folded .cache/measure.tsv lines.
const BufferAgeMS = int64(14 * 24 * 60 * 60 * 1000)

// BufferHeader is the canonical 12-column TSV header line of spend.d/<writer>.tsv.
const BufferHeader = "when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured"

// ProfileBufferHeader is the 13-column TSV header line used when any row carries work_profile.
const ProfileBufferHeader = BufferHeader + "\twork_profile"

// ExtendedBufferHeader is the 22-column TSV header preserving work_profile at index 12 and appending telemetry at indices 13..21.
const ExtendedBufferHeader = ProfileBufferHeader + "\ttokens_in\ttokens_out\ttokens_cached\tlist_usd\trework_kind\tskills_sha\tcli\tworker\talias"

var bufferFlagOrder = []string{"tokens", "wall", "cpu", "ai", "test"}

// IsValidReworkKind reports whether s is empty or one of the canonical rework_kind values.
func IsValidReworkKind(s string) bool {
	switch s {
	case "", "first-pass", "review-finding", "send-back", "defect":
		return true
	default:
		return false
	}
}

func hasExtendedRowFields(r Row) bool {
	return r.TokensIn != nil || r.TokensOut != nil || r.TokensCached != nil || r.ListUSD != nil ||
		r.ReworkKind != "" || r.SkillsSHA != "" || r.CLI != "" || r.Worker != "" || r.Alias != ""
}

func hasExtendedBufferFields(l BufferLine) bool {
	return l.TokensIn != nil || l.TokensOut != nil || l.TokensCached != nil || l.ListUSD != nil ||
		l.ReworkKind != "" || l.SkillsSHA != "" || l.CLI != "" || l.Worker != "" || l.Alias != ""
}

func fmtFloat6(v *float64) string {
	if v == nil {
		return ""
	}
	return fmt.Sprintf("%.6f", *v)
}

// BufferLine represents one 14-column, 15-column (with work_profile), or 24-column (with extended telemetry) line in .cache/measure.tsv.
type BufferLine struct {
	MS           int64
	Kind         string
	Phase        string
	Subject      string
	Wall         *float64
	CPU          *float64
	AI           *float64
	Test         *float64
	Tokens       *int64
	Model        string
	Unmeasured   string
	ID           string
	Branch       string
	Head         string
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

// FoldResult holds the rows folded per issue ID and the buffer lines kept in .cache/measure.tsv.
type FoldResult struct {
	Rows map[string][]Row
	Kept []BufferLine
}

func cleanTSVCell(s string) string {
	if s == "" {
		return ""
	}
	return strings.NewReplacer("\t", " ", "\r", " ", "\n", " ").Replace(s)
}

func fmtFloat3(v *float64) string {
	if v == nil {
		return ""
	}
	return fmt.Sprintf("%.3f", *v)
}

func fmtInt64Opt(v *int64) string {
	if v == nil {
		return ""
	}
	return strconv.FormatInt(*v, 10)
}

func parseOptFloat(s string) *float64 {
	if s == "" {
		return nil
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return nil
	}
	return &v
}

func parseOptInt64(s string) *int64 {
	if s == "" {
		return nil
	}
	if v, err := strconv.ParseInt(s, 10, 64); err == nil {
		return &v
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		v := int64(math.Floor(f))
		return &v
	}
	return nil
}

// BufferFlags canonicalizes comma-separated unmeasured cell names in canonical order (tokens,wall,cpu,ai,test).
func BufferFlags(s string) string {
	if s == "" {
		return ""
	}
	have := make(map[string]bool)
	for _, p := range strings.Split(s, ",") {
		if p != "" {
			have[p] = true
		}
	}
	out := make([]string, 0, len(bufferFlagOrder))
	for _, name := range bufferFlagOrder {
		if have[name] {
			out = append(out, name)
		}
	}
	return strings.Join(out, ",")
}

func hasFlagIn(flags, name string) bool {
	if flags == "" {
		return false
	}
	return strings.Contains(","+flags+",", ","+name+",")
}

// RenderBufferLine serializes one BufferLine into a 14-column (or 15-column with WorkProfile) tab-separated line.
func RenderBufferLine(line BufferLine) string {
	cols := []string{
		strconv.FormatInt(line.MS, 10),
		cleanTSVCell(line.Kind),
		cleanTSVCell(line.Phase),
		cleanTSVCell(line.Subject),
		fmtFloat3(line.Wall),
		fmtFloat3(line.CPU),
		fmtFloat3(line.AI),
		fmtFloat3(line.Test),
		fmtInt64Opt(line.Tokens),
		cleanTSVCell(line.Model),
		cleanTSVCell(BufferFlags(line.Unmeasured)),
		cleanTSVCell(line.ID),
		cleanTSVCell(line.Branch),
		cleanTSVCell(line.Head),
	}
	if hasExtendedBufferFields(line) {
		cols = append(cols,
			cleanTSVCell(line.WorkProfile),
			fmtInt64Opt(line.TokensIn),
			fmtInt64Opt(line.TokensOut),
			fmtInt64Opt(line.TokensCached),
			fmtFloat6(line.ListUSD),
			cleanTSVCell(line.ReworkKind),
			cleanTSVCell(line.SkillsSHA),
			cleanTSVCell(line.CLI),
			cleanTSVCell(line.Worker),
			cleanTSVCell(line.Alias),
		)
	} else if line.WorkProfile != "" {
		cols = append(cols, cleanTSVCell(line.WorkProfile))
	}
	return strings.Join(cols, "\t")
}

// ParseBuffer parses .cache/measure.tsv text into valid BufferLine records.
func ParseBuffer(text string) []BufferLine {
	out := make([]BufferLine, 0)
	for _, raw := range strings.Split(text, "\n") {
		if raw == "" {
			continue
		}
		parts := strings.Split(raw, "\t")
		if len(parts) < 14 {
			continue
		}
		msVal, err := strconv.ParseFloat(parts[0], 64)
		if err != nil {
			continue
		}
		profile := ""
		if len(parts) >= 15 {
			profile = parts[14]
		}
		bl := BufferLine{
			MS:          int64(msVal),
			Kind:        parts[1],
			Phase:       parts[2],
			Subject:     parts[3],
			Wall:        parseOptFloat(parts[4]),
			CPU:         parseOptFloat(parts[5]),
			AI:          parseOptFloat(parts[6]),
			Test:        parseOptFloat(parts[7]),
			Tokens:      parseOptInt64(parts[8]),
			Model:       parts[9],
			Unmeasured:  BufferFlags(parts[10]),
			ID:          parts[11],
			Branch:      parts[12],
			Head:        parts[13],
			WorkProfile: profile,
		}
		if len(parts) > 15 {
			bl.TokensIn = parseOptInt64(parts[15])
		}
		if len(parts) > 16 {
			bl.TokensOut = parseOptInt64(parts[16])
		}
		if len(parts) > 17 {
			bl.TokensCached = parseOptInt64(parts[17])
		}
		if len(parts) > 18 {
			bl.ListUSD = parseOptFloat(parts[18])
		}
		if len(parts) > 19 {
			bl.ReworkKind = parts[19]
		}
		if len(parts) > 20 {
			bl.SkillsSHA = parts[20]
		}
		if len(parts) > 21 {
			bl.CLI = parts[21]
		}
		if len(parts) > 22 {
			bl.Worker = parts[22]
		}
		if len(parts) > 23 {
			bl.Alias = parts[23]
		}
		out = append(out, bl)
	}
	return out
}

// RenderBufferLines serializes lines into newline-terminated .cache/measure.tsv content ("" when empty).
func RenderBufferLines(lines []BufferLine) string {
	if len(lines) == 0 {
		return ""
	}
	parts := make([]string, 0, len(lines))
	for _, l := range lines {
		parts = append(parts, RenderBufferLine(l))
	}
	return strings.Join(parts, "\n") + "\n"
}

func whenFromMS(ms int64) string {
	return time.Unix(ms/1000, 0).UTC().Format("2006-01-02 15:04")
}

// FoldBuffer folds matching lines for ids/branch/head into spend rows and returns remaining kept buffer lines.
func FoldBuffer(lines []BufferLine, ids []string, branch, head string, nowMS int64, takeBegins bool) FoldResult {
	want := make(map[string]bool)
	issues := make([]string, 0)
	all := make([]string, 0)
	for _, id := range ids {
		if id == "" {
			continue
		}
		want[id] = true
		all = append(all, id)
		if !strings.HasPrefix(id, "R") {
			issues = append(issues, id)
		}
	}
	sort.Strings(issues)
	sort.Strings(all)
	home := ""
	if len(issues) > 0 {
		home = issues[0]
	} else if len(all) > 0 {
		home = all[0]
	}

	mine := func(l BufferLine) bool {
		if l.ID != "" {
			return want[l.ID]
		}
		if home == "" {
			return false
		}
		if l.Branch != "" {
			return l.Branch == branch
		}
		return l.Head != "" && l.Head == head
	}

	kept := make([]BufferLine, 0)
	taken := make([]BufferLine, 0)
	for _, l := range lines {
		if l.Kind == "mark" || l.Kind == "piece" {
			kept = append(kept, l)
		} else if nowMS-l.MS <= BufferAgeMS {
			if mine(l) && (l.Kind != "begin" || takeBegins) {
				taken = append(taken, l)
			} else {
				kept = append(kept, l)
			}
		}
	}

	dest := func(l BufferLine) string {
		if l.ID != "" && want[l.ID] && !strings.HasPrefix(l.ID, "R") {
			return l.ID
		}
		if home != "" {
			return home
		}
		return l.ID
	}

	stageOf := func(l BufferLine) string {
		stage := ""
		consider := func(m BufferLine) {
			if m.Kind == "begin" && m.MS <= l.MS && mine(m) {
				stage = m.Phase
			}
		}
		for _, m := range taken {
			consider(m)
		}
		for _, m := range kept {
			consider(m)
		}
		return stage
	}

	rows := make(map[string][]Row)
	addRow := func(id string, r Row) {
		if id == "" || strings.HasPrefix(id, "R") {
			return
		}
		rows[id] = append(rows[id], r)
	}

	type runGroup struct {
		n       int
		wall    float64
		cpu     float64
		ms      int64
		id      string
		stage   string
		profile string
	}
	groups := make(map[string]*runGroup)
	order := make([]string, 0)

	for _, l := range taken {
		if l.Kind == "run" {
			stage := stageOf(l)
			id := dest(l)
			key := id + "\t" + stage + "\t" + l.WorkProfile
			g, ok := groups[key]
			if !ok {
				g = &runGroup{ms: l.MS, id: id, stage: stage, profile: l.WorkProfile}
				groups[key] = g
				order = append(order, key)
			}
			g.n++
			if l.Wall != nil {
				g.wall += *l.Wall
			}
			if l.CPU != nil {
				g.cpu += *l.CPU
			}
			if l.MS > g.ms {
				g.ms = l.MS
			}
		} else if l.Kind == "test" || l.Kind == "row" {
			phase := l.Phase
			if phase == "" {
				phase = "test"
			}
			addRow(dest(l), Row{
				When:         whenFromMS(l.MS),
				Subject:      l.Subject,
				How:          "measured",
				Phase:        phase,
				Tokens:       l.Tokens,
				Model:        l.Model,
				Wall:         l.Wall,
				CPU:          l.CPU,
				AI:           l.AI,
				Test:         l.Test,
				Unmeasured:   BufferFlags(l.Unmeasured),
				WorkProfile:  l.WorkProfile,
				TokensIn:     l.TokensIn,
				TokensOut:    l.TokensOut,
				TokensCached: l.TokensCached,
				ListUSD:      l.ListUSD,
				ReworkKind:   l.ReworkKind,
				SkillsSHA:    l.SkillsSHA,
				CLI:          l.CLI,
				Worker:       l.Worker,
				Alias:        l.Alias,
			})
		}
	}
	for _, key := range order {
		g := groups[key]
		subj := fmt.Sprintf("%d runs", g.n)
		if g.n == 1 {
			subj = "1 run"
		}
		if g.stage != "" {
			subj += " " + g.stage
		}
		w, c := g.wall, g.cpu
		addRow(g.id, Row{
			When:        whenFromMS(g.ms),
			Subject:     subj,
			How:         "measured",
			Phase:       "other",
			Wall:        &w,
			CPU:         &c,
			Unmeasured:  "tokens,ai",
			WorkProfile: g.profile,
		})
	}
	return FoldResult{Rows: rows, Kept: kept}
}

// RenderTSVRow serializes one spend Row into a 12-column, 13-column (with WorkProfile), or 22-column (with extended telemetry) spend.d/*.tsv line.
func RenderTSVRow(r Row) string {
	flags := BufferFlags(r.Unmeasured)
	shownFloat := func(name string, v *float64) string {
		if hasFlagIn(flags, name) || v == nil {
			return ""
		}
		return fmt.Sprintf("%.3f", *v)
	}
	shownInt := func(name string, v *int64) string {
		if hasFlagIn(flags, name) || v == nil {
			return ""
		}
		return strconv.FormatInt(*v, 10)
	}
	cols := []string{
		cleanTSVCell(r.When),
		cleanTSVCell(r.Subject),
		strconv.Itoa(r.Added),
		strconv.Itoa(r.Removed),
		cleanTSVCell(r.Phase),
		shownInt("tokens", r.Tokens),
		cleanTSVCell(r.Model),
		shownFloat("wall", r.Wall),
		shownFloat("cpu", r.CPU),
		shownFloat("ai", r.AI),
		shownFloat("test", r.Test),
		cleanTSVCell(flags),
	}
	if hasExtendedRowFields(r) {
		cols = append(cols,
			cleanTSVCell(r.WorkProfile),
			fmtInt64Opt(r.TokensIn),
			fmtInt64Opt(r.TokensOut),
			fmtInt64Opt(r.TokensCached),
			fmtFloat6(r.ListUSD),
			cleanTSVCell(r.ReworkKind),
			cleanTSVCell(r.SkillsSHA),
			cleanTSVCell(r.CLI),
			cleanTSVCell(r.Worker),
			cleanTSVCell(r.Alias),
		)
	} else if r.WorkProfile != "" {
		cols = append(cols, cleanTSVCell(r.WorkProfile))
	}
	return strings.Join(cols, "\t")
}

// ParseTSV parses a 12-column, 13-column (with work_profile), or 22-column (with extended telemetry) spend.d/*.tsv file.
func ParseTSV(text string) ([]Row, error) {
	rows := make([]Row, 0)
	first := true
	headerCols := 12
	for _, raw := range strings.Split(text, "\n") {
		if raw == "" {
			continue
		}
		if first {
			first = false
			switch raw {
			case BufferHeader:
				headerCols = 12
			case ProfileBufferHeader:
				headerCols = 13
			case ExtendedBufferHeader:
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
		flags := BufferFlags(parts[11])
		numFloat := func(name, s string) *float64 {
			if hasFlagIn(flags, name) || s == "" {
				return nil
			}
			return parseOptFloat(s)
		}
		var tok *int64
		if !hasFlagIn(flags, "tokens") && parts[5] != "" {
			tok = parseOptInt64(parts[5])
		}
		added, _ := strconv.Atoi(parts[2])
		removed, _ := strconv.Atoi(parts[3])
		row := Row{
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
			if len(parts) > 13 && parts[13] != "" {
				v := parseOptInt64(parts[13])
				if v == nil || *v < 0 {
					return nil, fmt.Errorf("invalid tokens_in %q", parts[13])
				}
				row.TokensIn = v
			}
			if len(parts) > 14 && parts[14] != "" {
				v := parseOptInt64(parts[14])
				if v == nil || *v < 0 {
					return nil, fmt.Errorf("invalid tokens_out %q", parts[14])
				}
				row.TokensOut = v
			}
			if len(parts) > 15 && parts[15] != "" {
				v := parseOptInt64(parts[15])
				if v == nil || *v < 0 {
					return nil, fmt.Errorf("invalid tokens_cached %q", parts[15])
				}
				row.TokensCached = v
			}
			if len(parts) > 16 && parts[16] != "" {
				v := parseOptFloat(parts[16])
				if v == nil || *v < 0 {
					return nil, fmt.Errorf("invalid list_usd %q", parts[16])
				}
				row.ListUSD = v
			}
			if len(parts) > 17 {
				if !IsValidReworkKind(parts[17]) {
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

// AppendTSV appends rendered TSV rows to existing spend.d/*.tsv text, upgrading 12 -> 13 -> 22 columns cleanly.
func AppendTSV(existing string, rows []Row) string {
	targetCols := 12
	for _, r := range rows {
		if hasExtendedRowFields(r) {
			targetCols = 22
			break
		}
		if r.WorkProfile != "" && targetCols < 13 {
			targetCols = 13
		}
	}
	existingCols := 0
	if existing != "" {
		firstLine := existing
		if nl := strings.IndexByte(existing, '\n'); nl >= 0 {
			firstLine = existing[:nl]
		}
		switch firstLine {
		case ExtendedBufferHeader:
			existingCols = 22
		case ProfileBufferHeader:
			existingCols = 13
		default:
			existingCols = 12
		}
		if existingCols > targetCols {
			targetCols = existingCols
		}
	}
	padTo := func(line string, cols int) string {
		cur := len(strings.Split(line, "\t"))
		if cur < cols {
			return line + strings.Repeat("\t", cols-cur)
		}
		return line
	}
	hdrFor := func(cols int) string {
		switch cols {
		case 22:
			return ExtendedBufferHeader
		case 13:
			return ProfileBufferHeader
		default:
			return BufferHeader
		}
	}
	body := make([]string, 0, len(rows))
	for _, r := range rows {
		body = append(body, padTo(RenderTSVRow(r), targetCols))
	}
	chunk := strings.Join(body, "\n")
	if chunk != "" {
		chunk += "\n"
	}
	if existing == "" {
		return hdrFor(targetCols) + "\n" + chunk
	}
	if targetCols > existingCols {
		var upgraded []string
		first := true
		for _, line := range strings.Split(strings.TrimSuffix(existing, "\n"), "\n") {
			if line == "" {
				continue
			}
			if first {
				first = false
				upgraded = append(upgraded, hdrFor(targetCols))
				continue
			}
			upgraded = append(upgraded, padTo(line, targetCols))
		}
		return strings.Join(upgraded, "\n") + "\n" + chunk
	}
	if !strings.HasSuffix(existing, "\n") {
		existing += "\n"
	}
	return existing + chunk
}
