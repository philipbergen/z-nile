// Package model implements the native Go handler for `./zn model` and its automatic spend recording.
package model

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/fsx"
	"znile/internal/store"
)

const (
	bufferAgeMs  = int64(14 * 24 * 60 * 60 * 1000)
	bufferHeader = "when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured"
)

var (
	flagOrder       = []string{"tokens", "wall", "cpu", "ai", "test"}
	validPhases     = map[string]bool{"capture": true, "prep": true, "design-review": true, "build": true, "code-review": true, "deliver": true, "test": true, "other": true, "idea": true, "idea-challenge": true}
	ledgerRowStart  = regexp.MustCompile(`^\|[ \t]*\d+[ \t]*\|`)
	ledgerHeaderRe  = regexp.MustCompile(`^\|[ \t]*#[ \t]*\|`)
	ledgerSepRe     = regexp.MustCompile(`^\|---`)
	ledgerDigitsRe  = regexp.MustCompile(`^\d+$`)
	ledgerFloatRe   = regexp.MustCompile(`^\d+\.?\d*$`)
	ledgerWhenRe    = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}`)
	ledgerModelRe   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	filedLineRe     = regexp.MustCompile(`^dispatch: the review is .*/([^/]+)\.md$`)
	designRevFileRe = regexp.MustCompile(`^(design-review-\d+)\.md$`)
	designRefFileRe = regexp.MustCompile(`^(design-refute-\d+)\.md$`)
	hostCleanRe     = regexp.MustCompile(`[^a-z0-9._-]`)
)

// SpendRow represents one spend row parsed from spend.md or spend.d/*.tsv.
type SpendRow struct {
	When       string
	Subject    string
	Added      int
	Removed    int
	Minutes    float64
	How        string
	Phase      string
	Tokens     *int64
	Model      string
	Wall       *float64
	CPU        *float64
	AI         *float64
	Test       *float64
	Unmeasured string
}

// BufferLine represents one line of .cache/measure.tsv.
type BufferLine struct {
	Ms         int64
	Kind       string
	Phase      string
	Subject    string
	Wall       *float64
	CPU        *float64
	AI         *float64
	Test       *float64
	Tokens     *int64
	Model      string
	Unmeasured string
	ID         string
	Branch     string
	Head       string
}

func cleanCell(s string) string {
	if s == "" {
		return ""
	}
	r := strings.NewReplacer("\t", " ", "\r", " ", "\n", " ")
	return r.Replace(s)
}

func canonicalFlags(s string) string {
	if s == "" {
		return ""
	}
	have := make(map[string]bool)
	for _, p := range strings.Split(s, ",") {
		if p != "" {
			have[p] = true
		}
	}
	out := make([]string, 0, len(flagOrder))
	for _, name := range flagOrder {
		if have[name] {
			out = append(out, name)
		}
	}
	return strings.Join(out, ",")
}

func hasFlag(flags, name string) bool {
	if flags == "" {
		return false
	}
	return strings.Contains(","+flags+",", ","+name+",")
}

func fmtFloatOpt(v *float64) string {
	if v == nil {
		return ""
	}
	return fmt.Sprintf("%.3f", *v)
}

func fmtIntOpt(v *int64) string {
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

func parseOptInt(s string) *int64 {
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

func renderBufferLine(l BufferLine) string {
	return strings.Join([]string{
		strconv.FormatInt(l.Ms, 10),
		cleanCell(l.Kind),
		cleanCell(l.Phase),
		cleanCell(l.Subject),
		fmtFloatOpt(l.Wall),
		fmtFloatOpt(l.CPU),
		fmtFloatOpt(l.AI),
		fmtFloatOpt(l.Test),
		fmtIntOpt(l.Tokens),
		cleanCell(l.Model),
		cleanCell(canonicalFlags(l.Unmeasured)),
		cleanCell(l.ID),
		cleanCell(l.Branch),
		cleanCell(l.Head),
	}, "\t")
}

func renderBufferLines(lines []BufferLine) string {
	if len(lines) == 0 {
		return ""
	}
	parts := make([]string, 0, len(lines))
	for _, l := range lines {
		parts = append(parts, renderBufferLine(l))
	}
	return strings.Join(parts, "\n") + "\n"
}

func parseBufferLines(text string) []BufferLine {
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
		out = append(out, BufferLine{
			Ms:         int64(msVal),
			Kind:       parts[1],
			Phase:      parts[2],
			Subject:    parts[3],
			Wall:       parseOptFloat(parts[4]),
			CPU:        parseOptFloat(parts[5]),
			AI:         parseOptFloat(parts[6]),
			Test:       parseOptFloat(parts[7]),
			Tokens:     parseOptInt(parts[8]),
			Model:      parts[9],
			Unmeasured: canonicalFlags(parts[10]),
			ID:         parts[11],
			Branch:     parts[12],
			Head:       parts[13],
		})
	}
	return out
}

func parseSpendTSV(text string) ([]SpendRow, error) {
	rows := make([]SpendRow, 0)
	first := true
	for _, raw := range strings.Split(text, "\n") {
		if raw == "" {
			continue
		}
		if first {
			first = false
			if raw != bufferHeader {
				return nil, fmt.Errorf("not a measured tsv")
			}
			continue
		}
		parts := strings.Split(raw, "\t")
		if len(parts) < 12 {
			return nil, fmt.Errorf("short row")
		}
		flags := canonicalFlags(parts[11])
		numFloat := func(name, s string) *float64 {
			if hasFlag(flags, name) || s == "" {
				return nil
			}
			return parseOptFloat(s)
		}
		var tok *int64
		if !hasFlag(flags, "tokens") && parts[5] != "" {
			tok = parseOptInt(parts[5])
		}
		added, _ := strconv.Atoi(parts[2])
		removed, _ := strconv.Atoi(parts[3])
		rows = append(rows, SpendRow{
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
		})
	}
	if first {
		return nil, fmt.Errorf("empty")
	}
	return rows, nil
}

func parseSpendMarkdown(text string) ([]SpendRow, error) {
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
		} else if ledgerRowStart.MatchString(line) && !strings.HasSuffix(line, "|") {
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
		if !ledgerDigitsRe.MatchString(c[0]) || !ledgerDigitsRe.MatchString(c[3]) || !ledgerDigitsRe.MatchString(c[4]) {
			return nil, fmt.Errorf("not a spend row (numbers): %s", line)
		}
		var minutes float64
		if ledgerFloatRe.MatchString(c[5]) {
			minutes, _ = strconv.ParseFloat(c[5], 64)
		} else if len(c) == 14 && c[5] == "" {
			minutes = 0
		} else {
			return nil, fmt.Errorf("not a spend row (numbers): %s", line)
		}
		if !ledgerWhenRe.MatchString(c[1]) {
			return nil, fmt.Errorf("not a spend row (when): %s", line)
		}
		phase := "build"
		if len(c) >= 9 {
			phase = c[7]
		}
		if !validPhases[phase] {
			return nil, fmt.Errorf("unknown phase %s: %s", phase, line)
		}
		var tok *int64
		flags := make([]string, 0)
		if len(c) >= 9 && c[8] != "" {
			if c[8] == "unmeasured" {
				flags = append(flags, "tokens")
			} else if ledgerDigitsRe.MatchString(c[8]) {
				v, _ := strconv.ParseInt(c[8], 10, 64)
				tok = &v
			} else {
				return nil, fmt.Errorf("not a spend row (tokens): %s", line)
			}
		}
		modelName := ""
		if (len(c) == 10 || len(c) == 14) && c[9] != "" {
			if !ledgerModelRe.MatchString(c[9]) {
				return nil, fmt.Errorf("not a spend row (model): %s", line)
			}
			modelName = c[9]
		}
		added, _ := strconv.Atoi(c[3])
		removed, _ := strconv.Atoi(c[4])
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
			Unmeasured: canonicalFlags(strings.Join(flags, ",")),
		})
	}
	return rows, nil
}

// ReadSpendRows reads spend.md and every spend.d/*.{tsv,md} file in dir.
func ReadSpendRows(dir string) ([]SpendRow, error) {
	rows := make([]SpendRow, 0)
	mdPath := filepath.Join(dir, "spend.md")
	if guardutil.IsFile(mdPath) {
		raw, err := os.ReadFile(mdPath)
		if err != nil {
			return nil, err
		}
		parsed, err := parseSpendMarkdown(string(raw))
		if err != nil {
			return nil, fmt.Errorf("%s does not parse: %w", mdPath, err)
		}
		rows = append(rows, parsed...)
	}
	folder := filepath.Join(dir, "spend.d")
	if guardutil.IsDir(folder) {
		entries, err := os.ReadDir(folder)
		if err == nil {
			names := make([]string, 0, len(entries))
			for _, e := range entries {
				names = append(names, e.Name())
			}
			sort.Strings(names)
			for _, name := range names {
				file := filepath.Join(folder, name)
				if strings.HasSuffix(name, ".tsv") {
					raw, err := os.ReadFile(file)
					if err != nil {
						return nil, err
					}
					parsed, err := parseSpendTSV(string(raw))
					if err != nil {
						return nil, fmt.Errorf("%s does not parse: %w", file, err)
					}
					rows = append(rows, parsed...)
				} else if strings.HasSuffix(name, ".md") {
					raw, err := os.ReadFile(file)
					if err != nil {
						return nil, err
					}
					parsed, err := parseSpendMarkdown(string(raw))
					if err != nil {
						return nil, fmt.Errorf("%s does not parse: %w", file, err)
					}
					rows = append(rows, parsed...)
				}
			}
		}
	}
	return rows, nil
}

func renderSpendTSVRow(r SpendRow) string {
	flags := canonicalFlags(r.Unmeasured)
	shownFloat := func(name string, v *float64) string {
		if hasFlag(flags, name) || v == nil {
			return ""
		}
		return fmt.Sprintf("%.3f", *v)
	}
	shownInt := func(name string, v *int64) string {
		if hasFlag(flags, name) || v == nil {
			return ""
		}
		return strconv.FormatInt(*v, 10)
	}
	return strings.Join([]string{
		cleanCell(r.When),
		cleanCell(r.Subject),
		strconv.Itoa(r.Added),
		strconv.Itoa(r.Removed),
		cleanCell(r.Phase),
		shownInt("tokens", r.Tokens),
		cleanCell(r.Model),
		shownFloat("wall", r.Wall),
		shownFloat("cpu", r.CPU),
		shownFloat("ai", r.AI),
		shownFloat("test", r.Test),
		cleanCell(flags),
	}, "\t")
}

func appendSpendTSV(existing string, rows []SpendRow) string {
	body := make([]string, 0, len(rows))
	for _, r := range rows {
		body = append(body, renderSpendTSVRow(r))
	}
	chunk := strings.Join(body, "\n")
	if chunk != "" {
		chunk += "\n"
	}
	if existing == "" {
		return bufferHeader + "\n" + chunk
	}
	if !strings.HasSuffix(existing, "\n") {
		existing += "\n"
	}
	return existing + chunk
}

func writerName(root string) string {
	host, err := os.Hostname()
	if err != nil || strings.TrimSpace(host) == "" {
		host = "host"
	} else {
		host = strings.Fields(host)[0]
	}
	host = hostCleanRe.ReplaceAllString(strings.ToLower(host), "-")
	var sum uint64
	for i := 0; i < len(root); i++ {
		sum = (sum*33 + uint64(root[i])) % 4294967296
	}
	return fmt.Sprintf("%s-%08x", host, sum)
}

func renderTotalsSubject(totals map[string]int64) string {
	keys := guardutil.SortedKeys(totals)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		var b strings.Builder
		for i := 0; i < len(k); i++ {
			c := k[i]
			if c == '%' || c == ';' || c == '=' || c == '\t' {
				fmt.Fprintf(&b, "%%%02X", c)
			} else {
				b.WriteByte(c)
			}
		}
		parts = append(parts, fmt.Sprintf("%s=%d", b.String(), totals[k]))
	}
	return "totals " + strings.Join(parts, ";")
}

func parseTotalsSubject(text string) map[string]int64 {
	out := make(map[string]int64)
	body, ok := strings.CutPrefix(text, "totals ")
	if !ok {
		return out
	}
	for _, part := range strings.Split(body, ";") {
		if part == "" {
			continue
		}
		idx := strings.LastIndexByte(part, '=')
		if idx < 0 {
			continue
		}
		kRaw, vRaw := part[:idx], part[idx+1:]
		n, err := strconv.ParseInt(vRaw, 10, 64)
		if err != nil || n < 0 {
			continue
		}
		var b strings.Builder
		for i := 0; i < len(kRaw); i++ {
			if kRaw[i] == '%' && i+2 < len(kRaw) {
				if hx, herr := strconv.ParseUint(kRaw[i+1:i+3], 16, 8); herr == nil {
					b.WriteByte(byte(hx))
					i += 2
					continue
				}
			}
			b.WriteByte(kRaw[i])
		}
		out[b.String()] = n
	}
	return out
}

func autospendKey(file, raftID string) string {
	if file == "" {
		return ""
	}
	if raftID != "" {
		return raftID + " " + file
	}
	return file
}

func autospendCovered(rows []SpendRow, phase, key string) bool {
	for _, r := range rows {
		if r.Phase == phase {
			if key == "" || r.Subject == key || strings.HasPrefix(r.Subject, key+" ") {
				return true
			}
		}
	}
	return false
}

func autospendDispatchFiled(trail, file string) bool {
	for _, line := range strings.Split(trail, "\n") {
		if m := filedLineRe.FindStringSubmatch(line); m != nil && m[1] == file {
			return true
		}
	}
	return false
}

func autospendUnrowed(files []string, rows []SpendRow, trail, raftID string) []string {
	names := make([]string, 0)
	for _, f := range files {
		if m := designRevFileRe.FindStringSubmatch(f); m != nil {
			name := m[1]
			if !autospendCovered(rows, "design-review", autospendKey(name, raftID)) && !autospendDispatchFiled(trail, name) {
				names = append(names, name)
			}
		}
	}
	sort.Strings(names)
	if len(names) == 0 {
		return nil
	}
	return []string{names[len(names)-1]}
}

func autospendReplaceMark(lines []BufferLine, id string, mark BufferLine) []BufferLine {
	out := make([]BufferLine, 0, len(lines)+1)
	for _, l := range lines {
		if !(l.Kind == "mark" && l.ID == id) {
			out = append(out, l)
		}
	}
	out = append(out, mark)
	return out
}

func autospendLastMark(lines []BufferLine, id string) *BufferLine {
	var best *BufferLine
	for i := range lines {
		l := &lines[i]
		if l.Kind == "mark" && l.ID == id {
			if best == nil || l.Ms >= best.Ms {
				best = l
			}
		}
	}
	return best
}

func foldBuffer(lines []BufferLine, ids []string, branch, head string, nowMs int64, takeBegins bool) (map[string][]SpendRow, []BufferLine) {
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
		} else if nowMs-l.Ms <= bufferAgeMs {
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
			if m.Kind == "begin" && m.Ms <= l.Ms && mine(m) {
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

	rows := make(map[string][]SpendRow)
	addRow := func(id string, r SpendRow) {
		if id == "" || strings.HasPrefix(id, "R") {
			return
		}
		rows[id] = append(rows[id], r)
	}

	type group struct {
		n     int
		wall  float64
		cpu   float64
		ms    int64
		id    string
		stage string
	}
	groups := make(map[string]*group)
	order := make([]string, 0)

	whenOf := func(ms int64) string {
		return time.Unix(ms/1000, 0).UTC().Format("2006-01-02 15:04")
	}

	for _, l := range taken {
		if l.Kind == "run" {
			stage := stageOf(l)
			id := dest(l)
			key := id + "\t" + stage
			g, ok := groups[key]
			if !ok {
				g = &group{ms: l.Ms, id: id, stage: stage}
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
			if l.Ms > g.ms {
				g.ms = l.Ms
			}
		} else if l.Kind == "test" || l.Kind == "row" {
			phase := l.Phase
			if phase == "" {
				phase = "test"
			}
			addRow(dest(l), SpendRow{
				When:       whenOf(l.Ms),
				Subject:    l.Subject,
				How:        "measured",
				Phase:      phase,
				Tokens:     l.Tokens,
				Model:      l.Model,
				Wall:       l.Wall,
				CPU:        l.CPU,
				AI:         l.AI,
				Test:       l.Test,
				Unmeasured: canonicalFlags(l.Unmeasured),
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
		addRow(g.id, SpendRow{
			When:       whenOf(g.ms),
			Subject:    subj,
			How:        "measured",
			Phase:      "other",
			Wall:       &w,
			CPU:        &c,
			Unmeasured: "tokens,ai",
		})
	}
	return rows, kept
}

type autoSpendRunner struct {
	ctx     context.Context
	dir     string
	env     []string
	envMap  map[string]string
	stderr  func(string)
	mainWhy string
	tracker *store.Tracker
}

func (a *autoSpendRunner) topDir() string {
	out, _, code, err := cli.GitRun(a.ctx, a.dir, a.env, "rev-parse", "--show-toplevel")
	if err == nil && code == 0 {
		if t := strings.TrimSpace(out); t != "" {
			return t
		}
	}
	if abs, err := filepath.Abs(a.dir); err == nil {
		return abs
	}
	return a.dir
}

func (a *autoSpendRunner) branchAndHead(top string) (string, string) {
	bOut, _, bCode, bErr := cli.GitRun(a.ctx, top, a.env, "rev-parse", "--abbrev-ref", "HEAD")
	hOut, _, hCode, hErr := cli.GitRun(a.ctx, top, a.env, "rev-parse", "HEAD")
	branch := ""
	if bErr == nil && bCode == 0 {
		branch = strings.TrimSpace(bOut)
		if branch == "HEAD" {
			branch = ""
		}
	}
	head := ""
	if hErr == nil && hCode == 0 {
		head = strings.TrimSpace(hOut)
	}
	return branch, head
}

func (a *autoSpendRunner) readBuffer(top string) ([]BufferLine, string) {
	p := filepath.Join(top, ".cache", "measure.tsv")
	if !guardutil.IsFile(p) {
		return nil, ""
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return nil, ""
	}
	txt := string(raw)
	return parseBufferLines(txt), txt
}

func (a *autoSpendRunner) writeBuffer(top string, lines []BufferLine) error {
	p := filepath.Join(top, ".cache", "measure.tsv")
	txt := renderBufferLines(lines)
	if txt == "" {
		if guardutil.IsFile(p) {
			return os.Remove(p)
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return fsx.ReplaceFile(p, []byte(txt), 0o644)
}

func (a *autoSpendRunner) makeMark(top, id string) BufferLine {
	branch, head := a.branchAndHead(top)
	totals := guardutil.KimiTotals(a.dir, a.envMap)
	return BufferLine{
		Ms:      time.Now().UnixMilli(),
		Kind:    "mark",
		Phase:   "mark",
		Subject: renderTotalsSubject(totals),
		ID:      id,
		Branch:  branch,
		Head:    head,
	}
}

func (a *autoSpendRunner) readSpanFromMark(lines []BufferLine, id string) (tokens *int64, ai *float64, modelName, note, unmeasured string) {
	mark := autospendLastMark(lines, id)
	if mark == nil {
		return nil, nil, "", "", "wall,cpu,tokens,ai"
	}
	var atMark map[string]int64
	if strings.HasPrefix(mark.Subject, "totals ") {
		atMark = parseTotalsSubject(mark.Subject)
	}
	sec := mark.Ms / 1000
	stamped := time.Unix(sec, 0).UTC().Format("2006-01-02T15:04:05") + ".000Z"
	untilSec := time.Now().UTC().Unix()
	untilIso := time.Unix(untilSec, 0).UTC().Format("2006-01-02T15:04:05") + ".999Z"
	agySpan := guardutil.AgySession(a.envMap)
	reading := guardutil.SessionSpan(a.dir, stamped, sec, untilIso, untilSec, a.envMap, agySpan, true, atMark)
	m := reading.Model
	if m == "" && agySpan {
		m, _ = guardutil.AgyModel(a.envMap)
	}
	var tokPtr *int64
	if reading.HasTokens {
		v := reading.Tokens
		tokPtr = &v
	}
	var aiPtr *float64
	if reading.HasAI {
		v := reading.AI
		aiPtr = &v
	}
	return tokPtr, aiPtr, m, reading.Note, guardutil.SessionFlags(reading)
}

func (a *autoSpendRunner) readFiledLog(id string) string {
	out, _, code, err := cli.GitRun(a.ctx, a.dir, a.env, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil || code != 0 {
		return ""
	}
	mainDir := strings.TrimSuffix(strings.TrimSpace(out), "/.git")
	logPath := filepath.Join(mainDir, ".cache", "dispatch", id, "filed.log")
	if !guardutil.IsFile(logPath) {
		return ""
	}
	raw, err := os.ReadFile(logPath)
	if err != nil {
		return ""
	}
	return string(raw)
}

func (a *autoSpendRunner) writeRows(top string, homes map[string]string, extra map[string][]SpendRow) error {
	lines, previous := a.readBuffer(top)
	branch, head := a.branchAndHead(top)
	ids := guardutil.SortedKeys(homes)
	byID, kept := foldBuffer(lines, ids, branch, head, time.Now().UnixMilli(), true)
	for id, more := range extra {
		byID[id] = append(byID[id], more...)
	}
	writer := writerName(top)
	for _, id := range guardutil.SortedKeys(byID) {
		list := byID[id]
		dir := homes[id]
		if dir == "" || len(list) == 0 || strings.HasPrefix(id, "R") {
			continue
		}
		file := filepath.Join(a.dir, filepath.FromSlash(dir), "spend.d", writer+".tsv")
		had := ""
		if guardutil.IsFile(file) {
			if raw, err := os.ReadFile(file); err == nil {
				had = string(raw)
			}
		}
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			return err
		}
		if err := fsx.ReplaceFile(file, []byte(appendSpendTSV(had, list)), 0o644); err != nil {
			return err
		}
	}
	bufText := renderBufferLines(kept)
	p := filepath.Join(top, ".cache", "measure.tsv")
	if previous != "" && guardutil.IsFile(p) {
		if raw, err := os.ReadFile(p); err == nil {
			cur := string(raw)
			if strings.HasPrefix(cur, previous) && len(cur) > len(previous) {
				bufText += cur[len(previous):]
			}
		}
	}
	if bufText == "" {
		if guardutil.IsFile(p) {
			return os.Remove(p)
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return fsx.ReplaceFile(p, []byte(bufText), 0o644)
}

func (a *autoSpendRunner) prepStats(itemDir string) (added, removed int) {
	base := "HEAD"
	if mbOut, _, mbCode, mbErr := cli.GitRun(a.ctx, a.dir, a.env, "merge-base", "origin/main", "HEAD"); mbErr == nil && mbCode == 0 {
		if trimmed := strings.TrimSpace(mbOut); trimmed != "" {
			base = trimmed
		}
	}
	targets := []string{
		itemDir + "/check.sh",
		itemDir + "/acceptance",
		itemDir + "/experiments",
	}
	diffArgs := append([]string{"diff", "--numstat", base, "--"}, targets...)
	if out, _, code, err := cli.GitRun(a.ctx, a.dir, a.env, diffArgs...); err == nil && code == 0 {
		for _, line := range strings.Split(out, "\n") {
			if line == "" {
				continue
			}
			parts := strings.Split(line, "\t")
			if len(parts) < 3 {
				continue
			}
			aNum, _ := strconv.Atoi(parts[0])
			rNum, _ := strconv.Atoi(parts[1])
			added += aNum
			removed += rNum
		}
	}
	lsArgs := append([]string{"ls-files", "--others", "--exclude-standard", "--"}, targets...)
	if out, _, code, err := cli.GitRun(a.ctx, a.dir, a.env, lsArgs...); err == nil && code == 0 {
		for _, p := range strings.Split(out, "\n") {
			if p == "" {
				continue
			}
			full := filepath.Join(a.dir, filepath.FromSlash(p))
			st, statErr := os.Stat(full)
			if statErr != nil || !st.Mode().IsRegular() {
				continue
			}
			raw, readErr := os.ReadFile(full)
			if readErr != nil || len(raw) == 0 {
				continue
			}
			text := string(raw)
			count := strings.Count(text, "\n")
			if !strings.HasSuffix(text, "\n") {
				count++
			}
			added += count
		}
	}
	return added, removed
}

func (a *autoSpendRunner) readDirNames(itemDir string) []string {
	entries, err := os.ReadDir(filepath.Join(a.dir, filepath.FromSlash(itemDir)))
	if err != nil {
		return nil
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func (a *autoSpendRunner) record(id, phase, key string) {
	if a.mainWhy != "" {
		a.stderr(a.mainWhy + "\n")
		return
	}
	top := a.topDir()
	if phase == "prep-piece" {
		if a.envMap["ZN_DISPATCH"] != "" {
			return
		}
		lines, _ := a.readBuffer(top)
		tok, ai, modelName, _, unmeasured := a.readSpanFromMark(lines, id)
		branch, head := a.branchAndHead(top)
		subj := ""
		if tok != nil {
			subj = strconv.FormatInt(*tok, 10)
		}
		piece := BufferLine{
			Ms:         time.Now().UnixMilli(),
			Kind:       "piece",
			Phase:      "prep",
			Subject:    subj,
			AI:         ai,
			Tokens:     tok,
			Model:      modelName,
			Unmeasured: unmeasured,
			ID:         id,
			Branch:     branch,
			Head:       head,
		}
		updated := autospendReplaceMark(lines, id, a.makeMark(top, id))
		updated = append(updated, piece)
		if err := a.writeBuffer(top, updated); err != nil {
			a.stderr(fmt.Sprintf("spend: not recorded (%s)\n", err.Error()))
		}
		return
	}
	item, err := a.tracker.Find(id)
	if err != nil || item == nil || item.State == store.StateDone {
		return
	}
	if phase == "prep" {
		files := a.readDirNames(item.Dir)
		filed := a.readFiledLog(id)
		var existing []SpendRow
		raftID := ""
		if item.Kind == store.KindRaft {
			raftID = id
			if mItems, merr := a.tracker.Members(id); merr == nil {
				for _, m := range mItems {
					if rows, rerr := ReadSpendRows(filepath.Join(a.dir, filepath.FromSlash(m.Dir))); rerr == nil {
						existing = append(existing, rows...)
					}
				}
			}
		} else {
			if rows, rerr := ReadSpendRows(filepath.Join(a.dir, filepath.FromSlash(item.Dir))); rerr == nil {
				existing = rows
			}
		}
		pendingReviews := autospendUnrowed(files, existing, filed, raftID)
		if len(pendingReviews) > 0 {
			a.record(id, "design-review", pendingReviews[0])
		}
		latestRefute := ""
		for _, f := range files {
			if m := designRefFileRe.FindStringSubmatch(f); m != nil {
				if latestRefute == "" || m[1] > latestRefute {
					latestRefute = m[1]
				}
			}
		}
		if latestRefute != "" {
			a.record(id, "design-review", latestRefute)
		}
		if item.Kind == store.KindIssue {
			rows, rerr := ReadSpendRows(filepath.Join(a.dir, filepath.FromSlash(item.Dir)))
			if rerr != nil {
				a.stderr(fmt.Sprintf("spend: not recorded (%s)\n", rerr.Error()))
				return
			}
			lines, _ := a.readBuffer(top)
			if !autospendCovered(rows, "prep", "") {
				added, removed := a.prepStats(item.Dir)
				when := time.Now().UTC().Format("2006-01-02 15:04")
				if a.envMap["ZN_DISPATCH"] != "" {
					homes := map[string]string{id: item.Dir}
					extra := map[string][]SpendRow{id: {{
						When:       when,
						Subject:    "prep lines; measure in dispatch row",
						Added:      added,
						Removed:    removed,
						How:        "measured",
						Phase:      "prep",
						Unmeasured: "tokens,wall,cpu,ai",
					}}}
					if werr := a.writeRows(top, homes, extra); werr != nil {
						a.stderr(fmt.Sprintf("spend: not recorded (%s)\n", werr.Error()))
					}
				} else {
					var pieceTokSum int64
					var pieceAISum float64
					sawPieceTok, sawPieceAI := false, false
					pieceModel := ""
					for _, l := range lines {
						if l.Kind == "piece" && l.ID == id {
							if l.Tokens != nil {
								pieceTokSum += *l.Tokens
								sawPieceTok = true
							} else if v := parseOptInt(l.Subject); v != nil {
								pieceTokSum += *v
								sawPieceTok = true
							}
							if l.AI != nil {
								pieceAISum += *l.AI
								sawPieceAI = true
							}
							if l.Model != "" && pieceModel == "" {
								pieceModel = l.Model
							}
						}
					}
					tailTok, tailAI, tailModel, tailNote, _ := a.readSpanFromMark(lines, id)
					var totalTok *int64
					if sawPieceTok || tailTok != nil {
						v := pieceTokSum
						if tailTok != nil {
							v += *tailTok
						}
						totalTok = &v
					}
					var totalAI *float64
					if sawPieceAI || tailAI != nil {
						v := pieceAISum
						if tailAI != nil {
							v += *tailAI
						}
						totalAI = &v
					}
					flags := []string{"wall", "cpu"}
					if totalTok == nil {
						flags = append(flags, "tokens")
					}
					if totalAI == nil {
						flags = append(flags, "ai")
					}
					subj := "prep"
					if tailNote != "" {
						subj = "prep " + tailNote
					}
					mName := tailModel
					if mName == "" {
						mName = pieceModel
					}
					homes := map[string]string{id: item.Dir}
					extra := map[string][]SpendRow{id: {{
						When:       when,
						Subject:    subj,
						Added:      added,
						Removed:    removed,
						How:        "measured",
						Phase:      "prep",
						Tokens:     totalTok,
						Model:      mName,
						AI:         totalAI,
						Unmeasured: canonicalFlags(strings.Join(flags, ",")),
					}}}
					if werr := a.writeRows(top, homes, extra); werr != nil {
						a.stderr(fmt.Sprintf("spend: not recorded (%s)\n", werr.Error()))
					}
				}
			}
		}
		after, _ := a.readBuffer(top)
		kept := make([]BufferLine, 0, len(after))
		for _, l := range after {
			if !(l.ID == id && (l.Kind == "piece" || l.Kind == "mark")) {
				kept = append(kept, l)
			}
		}
		if werr := a.writeBuffer(top, kept); werr != nil {
			a.stderr(fmt.Sprintf("spend: not recorded (%s)\n", werr.Error()))
		}
		return
	}
	if a.envMap["ZN_DISPATCH"] != "" {
		return
	}
	if phase != "design-review" {
		return
	}
	stage := "design-review"
	if strings.Contains(key, "design-refute-") {
		stage = "design-refute"
	}
	var existing []SpendRow
	var members []string
	memberDirs := make(map[string]string)
	raftID := ""
	if item.Kind == store.KindRaft {
		raftID = id
		mItems, merr := a.tracker.Members(id)
		if merr != nil {
			a.stderr(fmt.Sprintf("spend: not recorded (%s)\n", merr.Error()))
			return
		}
		for _, m := range mItems {
			members = append(members, m.ID)
			memberDirs[m.ID] = m.Dir
			rows, rerr := ReadSpendRows(filepath.Join(a.dir, filepath.FromSlash(m.Dir)))
			if rerr != nil {
				a.stderr(fmt.Sprintf("spend: not recorded (%s)\n", rerr.Error()))
				return
			}
			existing = append(existing, rows...)
		}
	} else {
		rows, rerr := ReadSpendRows(filepath.Join(a.dir, filepath.FromSlash(item.Dir)))
		if rerr != nil {
			a.stderr(fmt.Sprintf("spend: not recorded (%s)\n", rerr.Error()))
			return
		}
		existing = rows
	}

	fullKey := autospendKey(key, raftID)
	if autospendCovered(existing, "design-review", fullKey) {
		return
	}
	if stage == "design-review" && autospendDispatchFiled(a.readFiledLog(id), key) {
		return
	}
	lines, _ := a.readBuffer(top)
	tok, ai, modelName, note, unmeasured := a.readSpanFromMark(lines, id)
	when := time.Now().UTC().Format("2006-01-02 15:04")
	subj := fullKey
	if note != "" {
		subj = fullKey + " " + note
	}
	if raftID != "" {
		if len(members) == 0 {
			return
		}
		sort.Strings(members)
		homes := make(map[string]string)
		extra := make(map[string][]SpendRow)
		for i, mid := range members {
			mdir := memberDirs[mid]
			if mdir == "" {
				continue
			}
			homes[mid] = mdir
			flags := unmeasured
			if flags == "" {
				flags = "wall,cpu"
			}
			var rTok *int64
			var rAI *float64
			rSubj := autospendKey(key, raftID)
			if i == 0 {
				rTok = tok
				rAI = ai
				if note != "" {
					rSubj = rSubj + " " + note
				}
			} else {
				flags = canonicalFlags(flags + ",tokens,ai")
				if flags == "" {
					flags = "tokens,ai"
				}
			}
			extra[mid] = []SpendRow{{
				When:       when,
				Subject:    rSubj,
				How:        "measured",
				Phase:      "design-review",
				Tokens:     rTok,
				Model:      modelName,
				AI:         rAI,
				Unmeasured: flags,
			}}
		}
		if len(homes) > 0 {
			if err := a.writeRows(top, homes, extra); err != nil {
				a.stderr(fmt.Sprintf("spend: not recorded (%s)\n", err.Error()))
				return
			}
		}
	} else {
		homes := map[string]string{id: item.Dir}
		extra := map[string][]SpendRow{id: {{
			When:       when,
			Subject:    subj,
			How:        "measured",
			Phase:      "design-review",
			Tokens:     tok,
			Model:      modelName,
			AI:         ai,
			Unmeasured: unmeasured,
		}}}
		if err := a.writeRows(top, homes, extra); err != nil {
			a.stderr(fmt.Sprintf("spend: not recorded (%s)\n", err.Error()))
			return
		}
	}
	afterLines, _ := a.readBuffer(top)
	if err := a.writeBuffer(top, autospendReplaceMark(afterLines, id, a.makeMark(top, id))); err != nil {
		a.stderr(fmt.Sprintf("spend: not recorded (%s)\n", err.Error()))
	}
}

func newAutoSpendRunner(ctx context.Context, env guardutil.Env) (*autoSpendRunner, error) {
	env = env.Normalized()
	envMap := guardutil.EnvMap(env.Environ)
	tracker, err := store.OpenTracker(env.RepoRoot)
	if err != nil {
		return nil, err
	}
	mainWhy := ""
	if cli.HasOrigin(ctx, env.RepoRoot, env.Environ) {
		if inMain, merr := cli.InMainCheckout(ctx, env.RepoRoot, env.Environ); merr == nil && inMain {
			mainWhy = "spend: not recorded (main checkout: run it in the item's worktree)"
		}
	}
	return &autoSpendRunner{
		ctx:     ctx,
		dir:     env.RepoRoot,
		env:     env.Environ,
		envMap:  envMap,
		stderr:  func(s string) { fmt.Fprint(env.Stderr, s) },
		mainWhy: mainWhy,
		tracker: tracker,
	}, nil
}

// AutospendMark writes a fresh span mark for id in the checkout's measure buffer; fails soft.
func AutospendMark(ctx context.Context, env guardutil.Env, id string) {
	env = env.Normalized()
	if cli.HasOrigin(ctx, env.RepoRoot, env.Environ) {
		if inMain, merr := cli.InMainCheckout(ctx, env.RepoRoot, env.Environ); merr == nil && inMain {
			return
		}
	}
	runner := &autoSpendRunner{
		ctx:    ctx,
		dir:    env.RepoRoot,
		env:    env.Environ,
		envMap: guardutil.EnvMap(env.Environ),
		stderr: func(s string) { fmt.Fprint(env.Stderr, s) },
	}
	top := runner.topDir()
	lines, _ := runner.readBuffer(top)
	if err := runner.writeBuffer(top, autospendReplaceMark(lines, id, runner.makeMark(top, id))); err != nil {
		fmt.Fprintf(env.Stderr, "spend: not recorded (%s)\n", err.Error())
	}
}

// AutospendRow writes an automatic spend row for id, phase, and key; fails soft.
func AutospendRow(ctx context.Context, env guardutil.Env, id, phase, key string) {
	env = env.Normalized()
	runner, err := newAutoSpendRunner(ctx, env)
	if err != nil {
		fmt.Fprintf(env.Stderr, "spend: not recorded (%s)\n", err.Error())
		return
	}
	runner.record(id, phase, key)
}
