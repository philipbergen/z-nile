package eval

import (
	"encoding/json"
	"fmt"
	"math"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"znile/internal/fsx"
)

// AblateReportSchema is the schema identifier written into ablation report.json files.
const AblateReportSchema = "zn-eval-ablate/1"

// With returns a copy of rev with path set to content (f0629's edited SKILL.md); a nil content is an empty file.
func (rev Revision) With(p string, content []byte) Revision {
	out := make(Revision, len(rev)+1)
	for k, v := range rev {
		out[k] = v
	}
	if content == nil {
		out[p] = []byte{}
	} else {
		out[p] = content
	}
	return out
}

func cloneRevision(rev Revision) Revision {
	out := make(Revision, len(rev))
	for k, v := range rev {
		out[k] = v
	}
	return out
}

func fenceMarker(line string) (ch byte, n int, ok bool) {
	s := strings.TrimRight(line, "\r\n")
	if len(s) < 3 {
		return 0, 0, false
	}
	c := s[0]
	if c != '`' && c != '~' {
		return 0, 0, false
	}
	count := 0
	for count < len(s) && s[count] == c {
		count++
	}
	if count < 3 {
		return 0, 0, false
	}
	return c, count, true
}

func atxHeadingLevel(line string) (int, bool) {
	s := strings.TrimRight(line, "\r\n")
	n := 0
	for n < len(s) && s[n] == '#' {
		n++
	}
	if n < 1 || n > 6 {
		return 0, false
	}
	if n >= len(s) || s[n] != ' ' {
		return 0, false
	}
	return n, true
}

func isLessonPath(p string) bool {
	return strings.HasPrefix(p, "lessons/") || strings.Contains(p, "/lessons/")
}

type headingMatch struct {
	path  string
	line  int // 1-indexed
	idx   int // 0-indexed slice index
	level int
}

// RemoveSection returns a copy of rev with the one section whose heading line is heading removed, and the file it was in.
func RemoveSection(rev Revision, heading string) (Revision, string, error) {
	want := strings.TrimRight(heading, " \t")
	paths := make([]string, 0, len(rev))
	for p := range rev {
		if strings.HasSuffix(p, "/") || !strings.HasSuffix(p, ".md") || isLessonPath(p) {
			continue
		}
		paths = append(paths, p)
	}
	sort.Strings(paths)

	var matches []headingMatch
	fileLines := make(map[string][]string, len(paths))
	for _, p := range paths {
		lines := strings.SplitAfter(string(rev[p]), "\n")
		fileLines[p] = lines
		var inFence bool
		var fenceChar byte
		var fenceLen int
		for i, raw := range lines {
			if c, n, ok := fenceMarker(raw); ok {
				if !inFence {
					inFence, fenceChar, fenceLen = true, c, n
					continue
				} else if c == fenceChar && n >= fenceLen {
					rest := strings.TrimRight(raw, "\r\n")[n:]
					if strings.Trim(rest, " \t") == "" {
						inFence = false
						continue
					}
				}
			}
			if inFence {
				continue
			}
			lvl, ok := atxHeadingLevel(raw)
			if !ok {
				continue
			}
			norm := strings.TrimRight(strings.TrimRight(raw, "\r\n"), " \t")
			if norm == want {
				matches = append(matches, headingMatch{path: p, line: i + 1, idx: i, level: lvl})
			}
		}
	}
	if len(matches) == 0 {
		return nil, "", fmt.Errorf("eval: no heading %q in the instructions", want)
	}
	if len(matches) > 1 {
		locs := make([]string, 0, len(matches))
		for _, m := range matches {
			locs = append(locs, fmt.Sprintf("%s:%d", m.path, m.line))
		}
		return nil, "", fmt.Errorf("eval: heading %q appears more than once: %s", want, strings.Join(locs, ", "))
	}

	m := matches[0]
	lines := fileLines[m.path]
	endIdx := len(lines)
	var inFence bool
	var fenceChar byte
	var fenceLen int
	for i := m.idx + 1; i < len(lines); i++ {
		raw := lines[i]
		if c, n, ok := fenceMarker(raw); ok {
			if !inFence {
				inFence, fenceChar, fenceLen = true, c, n
				continue
			} else if c == fenceChar && n >= fenceLen {
				rest := strings.TrimRight(raw, "\r\n")[n:]
				if strings.Trim(rest, " \t") == "" {
					inFence = false
					continue
				}
			}
		}
		if inFence {
			continue
		}
		if lvl, ok := atxHeadingLevel(raw); ok && lvl <= m.level {
			endIdx = i
			break
		}
	}

	var kept strings.Builder
	for i := 0; i < m.idx; i++ {
		kept.WriteString(lines[i])
	}
	for i := endIdx; i < len(lines); i++ {
		kept.WriteString(lines[i])
	}
	out := cloneRevision(rev)
	out[m.path] = []byte(kept.String())
	return out, m.path, nil
}

// WithoutLessons returns a copy of rev without the skill's lessons and with the removal key "<folder>/lessons/", and
// the removed paths (the files, then the folder key).
func WithoutLessons(rev Revision, g Grader) (Revision, []string, error) {
	if g.Kind != "skill" {
		return nil, nil, fmt.Errorf("eval: --ablate lessons: %s has no lessons to turn off (suite kind is %s)", g.Target, g.Kind)
	}
	folder := ""
	for _, raw := range g.Instructions {
		cleaned := strings.TrimSuffix(path.Clean(raw), "/")
		prefix := cleaned + "/"
		for p := range rev {
			if strings.HasPrefix(p, prefix) {
				folder = cleaned
				break
			}
		}
		if folder != "" {
			break
		}
	}
	if folder == "" {
		return nil, nil, fmt.Errorf("eval: --ablate lessons: %s has no lessons to turn off (no skill folder in instructions)", g.Target)
	}
	lessonsKey := folder + "/lessons/"
	var removed []string
	for p := range rev {
		if !strings.HasSuffix(p, "/") && strings.HasPrefix(p, lessonsKey) {
			removed = append(removed, p)
		}
	}
	if len(removed) == 0 {
		return nil, nil, fmt.Errorf("eval: --ablate lessons: %s has no lessons to turn off (no files under %s)", g.Target, lessonsKey)
	}
	sort.Strings(removed)
	out := cloneRevision(rev)
	for _, p := range removed {
		delete(out, p)
	}
	out[lessonsKey] = nil
	removed = append(removed, lessonsKey)
	return out, removed, nil
}

// AblateInfo describes what an ablation removed.
type AblateInfo struct {
	What    string   `json:"what"` // "section" or "lessons"
	Heading string   `json:"heading"`
	Paths   []string `json:"paths"`
}

// HistoryWin records a case whose diff edits an ablated path (history wins in that clone).
type HistoryWin struct {
	Case string `json:"case"`
	Path string `json:"path"`
}

// SideSummary holds one side's metrics in an ablation or pairwise JSON report.
type SideSummary struct {
	PassRate    *float64   `json:"pass_rate"`
	TrialSpread *float64   `json:"trial_spread"`
	Tokens      jsonTokens `json:"tokens"`
	WallSeconds jsonWall   `json:"wall_seconds"`
	Errors      int        `json:"errors"`
}

// AblateModel holds one subject model's baseline and ablated summaries.
type AblateModel struct {
	Model     string      `json:"model"`
	Judge     string      `json:"judge"`
	SameModel bool        `json:"same_model"`
	Scanned   jsonScanned `json:"scanned"`
	Baseline  SideSummary `json:"baseline"`
	Ablated   SideSummary `json:"ablated"`
}

// AblateReport is a zn-eval-ablate/1 report.
type AblateReport struct {
	Schema           string        `json:"schema"`
	Target           string        `json:"target"`
	Split            string        `json:"split"`
	Stamp            string        `json:"stamp"`
	Date             string        `json:"date"`
	Trials           int           `json:"trials"`
	CaseFilter       string        `json:"case_filter"`
	Ablate           AblateInfo    `json:"ablate"`
	HistoryWins      []HistoryWin  `json:"history_wins"`
	Models           []AblateModel `json:"models"`
	Exit             int           `json:"exit"`
	CalibrationLines []string      `json:"-"`
}

func round4Opt(v *float64) *float64 {
	if v == nil {
		return nil
	}
	r := math.Round(*v*10000) / 10000
	return &r
}

// SummarizeSide converts a Measured result into a SideSummary for ablation and pairwise reports.
func SummarizeSide(m Measured) SideSummary {
	errs := 0
	for _, rec := range m.Records {
		if rec.Status == "error" {
			errs++
		}
	}
	return SideSummary{
		PassRate:    round4Opt(m.PassRate()),
		TrialSpread: round4Opt(m.Spread()),
		Tokens: jsonTokens{
			Subject: m.SubjectTokens(),
			Judge:   m.JudgeTokens(),
			Total:   m.Tokens(),
		},
		WallSeconds: jsonWall{
			Subject: m.SubjectWall(),
			Judge:   m.JudgeWall(),
			Checks:  m.Result.Wall["checks"],
			Total:   m.Wall(),
		},
		Errors: errs,
	}
}

// JSON encodes r in canonical zn-eval-ablate/1 format.
func (r AblateReport) JSON() ([]byte, error) {
	cp := r
	cp.Schema = AblateReportSchema
	if cp.Ablate.Paths == nil {
		cp.Ablate.Paths = []string{}
	}
	if cp.HistoryWins == nil {
		cp.HistoryWins = []HistoryWin{}
	}
	if cp.Models == nil {
		cp.Models = []AblateModel{}
	}
	return json.Marshal(cp)
}

// TSV renders the ablation comparison table (8 rows per model).
func (r AblateReport) TSV() string {
	var b strings.Builder
	b.WriteString("model\tmeasure\tbaseline\tablated\n")
	for _, m := range r.Models {
		fmt.Fprintf(&b, "%s\tpass_rate\t%s\t%s\n", m.Model, formatOptRate(m.Baseline.PassRate), formatOptRate(m.Ablated.PassRate))
		fmt.Fprintf(&b, "%s\ttrial_spread\t%s\t%s\n", m.Model, formatOptRate(m.Baseline.TrialSpread), formatOptRate(m.Ablated.TrialSpread))
		fmt.Fprintf(&b, "%s\ttokens\t%d\t%d\n", m.Model, m.Baseline.Tokens.Total, m.Ablated.Tokens.Total)
		fmt.Fprintf(&b, "%s\tsubject_tokens\t%d\t%d\n", m.Model, m.Baseline.Tokens.Subject, m.Ablated.Tokens.Subject)
		fmt.Fprintf(&b, "%s\tjudge_tokens\t%d\t%d\n", m.Model, m.Baseline.Tokens.Judge, m.Ablated.Tokens.Judge)
		fmt.Fprintf(&b, "%s\twall_seconds\t%.1f\t%.1f\n", m.Model, m.Baseline.WallSeconds.Total, m.Ablated.WallSeconds.Total)
		fmt.Fprintf(&b, "%s\tsubject_wall_seconds\t%.1f\t%.1f\n", m.Model, m.Baseline.WallSeconds.Subject, m.Ablated.WallSeconds.Subject)
		fmt.Fprintf(&b, "%s\tjudge_wall_seconds\t%.1f\t%.1f\n", m.Model, m.Baseline.WallSeconds.Judge, m.Ablated.WallSeconds.Judge)
	}
	return b.String()
}

// Markdown renders the human-readable ablation report.md.
func (r AblateReport) Markdown() string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Eval ablation: %s\n\n", r.Target)
	fmt.Fprintf(&b, "- Target: %s\n- Mode: ablate (%s)\n- Split: %s\n- Trials: %d\n- Date: %s\n", r.Target, r.Ablate.What, r.Split, r.Trials, r.Date)
	if r.CaseFilter != "" {
		fmt.Fprintf(&b, "- Case filter: %s\n", r.CaseFilter)
	}
	if r.Ablate.What == "section" {
		fmt.Fprintf(&b, "- Heading: %s\n", r.Ablate.Heading)
	}
	fmt.Fprintf(&b, "- Paths: %s\n", strings.Join(r.Ablate.Paths, " "))
	for _, m := range r.Models {
		fmt.Fprintf(&b, "- %s: judge %s (same-model=%s), scanned=%s/%s\n", m.Model, m.Judge, yesNo(m.SameModel), yesNo(m.Scanned.Subject), yesNo(m.Scanned.Judge))
	}
	if len(r.HistoryWins) > 0 {
		b.WriteString("\n## History wins\n\n")
		for _, hw := range r.HistoryWins {
			fmt.Fprintf(&b, "- eval: %s: its change edits %s, so its trials keep history's text there\n", hw.Case, hw.Path)
		}
	}
	b.WriteString("\n## Ablation\n\n```\n")
	b.WriteString(r.TSV())
	b.WriteString("```\n")
	if len(r.CalibrationLines) > 0 {
		b.WriteString("\n## Calibration\n\n")
		for _, l := range r.CalibrationLines {
			fmt.Fprintf(&b, "- %s\n", l)
		}
	}
	return b.String()
}

// WriteAblateReport writes report.json and report.md under .cache/evals/<target>/ablate/<stamp>-<split>/.
func WriteAblateReport(repoRoot string, r AblateReport) (string, error) {
	runDir, err := PrepareModeReportDir(repoRoot, r.Target, "ablate", r.Stamp, r.Split)
	if err != nil {
		return "", err
	}
	data, err := r.JSON()
	if err != nil {
		return "", err
	}
	if err := fsx.ReplaceFile(filepath.Join(runDir, "report.json"), data, 0o644); err != nil {
		return "", err
	}
	if err := fsx.ReplaceFile(filepath.Join(runDir, "report.md"), []byte(r.Markdown()), 0o644); err != nil {
		return "", err
	}
	return runDir, nil
}
