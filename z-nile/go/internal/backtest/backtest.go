// Package backtest holds pure discovery, pre-fix resolution, grouping, aggregation, and formatting for zn backtest.
package backtest

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"znile/internal/projects"
)

var (
	defectIDRe   = regexp.MustCompile(`^d[0-9]+$`)
	bindCommitRe = regexp.MustCompile(`^R\d+: bind (.*)$`)
)

// Defect identifies one completed defect document discovered in a project's tracker tree.
type Defect struct {
	ID      string
	Project string
	Path    string
}

// CommitInfo describes one commit from first-parent history ordered newest-first.
type CommitInfo struct {
	SHA     string
	Parents []string
	Subject string
	Order   int
}

// ResolvedDefect pairs a defect with its uniquely resolved pre-fix and fix commits.
type ResolvedDefect struct {
	Defect    Defect
	PreFixSHA string
	FixSHA    string
	Source    string
	Order     int
}

// SkippedDefect records a defect whose pre-fix commit could not be resolved.
type SkippedDefect struct {
	ID      string `json:"id"`
	Project string `json:"project"`
	Reason  string `json:"reason"`
}

// UniqueCommit groups resolved defects sharing the same pre-fix commit SHA.
type UniqueCommit struct {
	SHA     string
	Order   int
	Defects []ResolvedDefect
}

// CheckRun records a single execution of one check command against one commit.
type CheckRun struct {
	Command   string
	ExitCode  int
	TimedOut  bool
	RuntimeMS int64
}

// CheckResult summarizes one check command across main and all evaluated pre-fix commits.
type CheckResult struct {
	Command        string   `json:"command"`
	MainOK         bool     `json:"main_ok"`
	MainExitCode   int      `json:"main_exit_code"`
	MainTimedOut   bool     `json:"main_timed_out"`
	MainRuntimeMS  int64    `json:"main_runtime_ms"`
	Caught         int      `json:"caught"`
	Evaluated      int      `json:"evaluated"`
	CaughtFraction *float64 `json:"caught_fraction"`
	Timeouts       int      `json:"timeouts"`
	TotalRuntimeMS int64    `json:"total_runtime_ms"`
	AvgRuntimeMS   int64    `json:"avg_runtime_ms"`
	CaughtIDs      []string `json:"caught_ids"`
}

// Report is the complete aggregated output of a backtest run.
type Report struct {
	Ref             string          `json:"ref"`
	MainSHA         string          `json:"main_sha"`
	DefectsTotal    int             `json:"defects_total"`
	DefectsResolved int             `json:"defects_resolved"`
	DefectsSkipped  int             `json:"defects_skipped"`
	UniqueCommits   int             `json:"unique_commits"`
	Checks          []CheckResult   `json:"checks"`
	Skipped         []SkippedDefect `json:"skipped"`
}

// ParseDefects extracts exact <root>/issues/done/<id>/<id>.md defects sorted by ID.
func ParseDefects(treePaths []string, reg projects.Registry, projectFilter string) ([]Defect, error) {
	selected := reg.Projects
	if projectFilter != "" {
		p, ok := reg.Named(projectFilter)
		if !ok {
			return nil, fmt.Errorf("unknown project %q in %s", projectFilter, projects.File)
		}
		selected = []projects.Project{p}
	}

	out := make([]Defect, 0)
	for _, path := range treePaths {
		for _, p := range selected {
			prefix := p.Root + "/issues/done/"
			rest, ok := strings.CutPrefix(path, prefix)
			if !ok {
				continue
			}
			folder, file, hasSlash := strings.Cut(rest, "/")
			if !hasSlash || strings.Contains(file, "/") {
				continue
			}
			if !defectIDRe.MatchString(folder) || file != folder+".md" {
				continue
			}
			out = append(out, Defect{
				ID:      folder,
				Project: p.Name,
				Path:    path,
			})
			break
		}
	}

	slices.SortFunc(out, func(a, b Defect) int {
		if a.ID != b.ID {
			return strings.Compare(a.ID, b.ID)
		}
		return strings.Compare(a.Project, b.Project)
	})
	return out, nil
}

// ParseCommitLog parses NUL-delimited git log --first-parent --format=%H%x00%P%x00%s output.
func ParseCommitLog(raw string) []CommitInfo {
	lines := strings.Split(raw, "\n")
	out := make([]CommitInfo, 0, len(lines))
	order := 0
	for _, line := range lines {
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "\x00", 3)
		if len(parts) < 3 {
			continue
		}
		var parents []string
		if strings.TrimSpace(parts[1]) != "" {
			parents = strings.Fields(parts[1])
		}
		out = append(out, CommitInfo{
			SHA:     parts[0],
			Parents: parents,
			Subject: parts[2],
			Order:   order,
		})
		order++
	}
	return out
}

// ResolveDefects matches each defect to its unique pre-fix commit, checking bind commits before direct commits.
func ResolveDefects(defects []Defect, commits []CommitInfo) ([]ResolvedDefect, []SkippedDefect) {
	resolved := make([]ResolvedDefect, 0, len(defects))
	skipped := make([]SkippedDefect, 0)

	for _, d := range defects {
		wordRe := regexp.MustCompile(`\b` + regexp.QuoteMeta(d.ID) + `\b`)
		var bindMatches []CommitInfo
		for _, c := range commits {
			m := bindCommitRe.FindStringSubmatch(c.Subject)
			if m != nil && wordRe.MatchString(m[1]) {
				bindMatches = append(bindMatches, c)
			}
		}
		if len(bindMatches) > 1 {
			skipped = append(skipped, SkippedDefect{
				ID:      d.ID,
				Project: d.Project,
				Reason:  fmt.Sprintf("ambiguous: %d matching bind commits", len(bindMatches)),
			})
			continue
		}
		if len(bindMatches) == 1 {
			hit := bindMatches[0]
			if len(hit.Parents) == 0 {
				skipped = append(skipped, SkippedDefect{
					ID:      d.ID,
					Project: d.Project,
					Reason:  "root commit has no parent",
				})
				continue
			}
			resolved = append(resolved, ResolvedDefect{
				Defect:    d,
				PreFixSHA: hit.Parents[0],
				FixSHA:    hit.SHA,
				Source:    "bind",
				Order:     hit.Order,
			})
			continue
		}

		prefix := d.ID + ": "
		var directMatches []CommitInfo
		for _, c := range commits {
			if strings.HasPrefix(c.Subject, prefix) {
				directMatches = append(directMatches, c)
			}
		}
		if len(directMatches) > 1 {
			skipped = append(skipped, SkippedDefect{
				ID:      d.ID,
				Project: d.Project,
				Reason:  fmt.Sprintf("ambiguous: %d matching commits", len(directMatches)),
			})
			continue
		}
		if len(directMatches) == 1 {
			hit := directMatches[0]
			if len(hit.Parents) == 0 {
				skipped = append(skipped, SkippedDefect{
					ID:      d.ID,
					Project: d.Project,
					Reason:  "root commit has no parent",
				})
				continue
			}
			resolved = append(resolved, ResolvedDefect{
				Defect:    d,
				PreFixSHA: hit.Parents[0],
				FixSHA:    hit.SHA,
				Source:    "commit",
				Order:     hit.Order,
			})
			continue
		}

		skipped = append(skipped, SkippedDefect{
			ID:      d.ID,
			Project: d.Project,
			Reason:  "no matching commit on first-parent history",
		})
	}
	return resolved, skipped
}

// ApplyLimit sorts resolved defects newest-first and keeps at most limit entries when limit > 0.
func ApplyLimit(resolved []ResolvedDefect, limit int) []ResolvedDefect {
	sorted := slices.Clone(resolved)
	slices.SortFunc(sorted, func(a, b ResolvedDefect) int {
		if a.Order != b.Order {
			if a.Order < b.Order {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Defect.ID, b.Defect.ID)
	})
	if limit > 0 && len(sorted) > limit {
		return sorted[:limit]
	}
	return sorted
}

// GroupByCommit groups resolved defects sharing a pre-fix SHA ordered newest-first.
func GroupByCommit(resolved []ResolvedDefect) []UniqueCommit {
	bySHA := make(map[string]*UniqueCommit)
	order := make([]string, 0)
	for _, r := range resolved {
		g, ok := bySHA[r.PreFixSHA]
		if !ok {
			g = &UniqueCommit{
				SHA:   r.PreFixSHA,
				Order: r.Order,
			}
			bySHA[r.PreFixSHA] = g
			order = append(order, r.PreFixSHA)
		} else if r.Order < g.Order {
			g.Order = r.Order
		}
		g.Defects = append(g.Defects, r)
	}
	out := make([]UniqueCommit, 0, len(order))
	for _, sha := range order {
		g := bySHA[sha]
		slices.SortFunc(g.Defects, func(a, b ResolvedDefect) int {
			return strings.Compare(a.Defect.ID, b.Defect.ID)
		})
		out = append(out, *g)
	}
	slices.SortFunc(out, func(a, b UniqueCommit) int {
		if a.Order != b.Order {
			if a.Order < b.Order {
				return -1
			}
			return 1
		}
		return strings.Compare(a.SHA, b.SHA)
	})
	return out
}

// Aggregate computes per-command statistics across main and grouped pre-fix commits.
func Aggregate(
	ref, mainSHA string,
	total int,
	groups []UniqueCommit,
	skipped []SkippedDefect,
	mainRuns map[string]CheckRun,
	commitRuns map[string]map[string]CheckRun,
	commands []string,
) Report {
	resolvedCount := 0
	for _, g := range groups {
		resolvedCount += len(g.Defects)
	}
	skippedOut := skipped
	if skippedOut == nil {
		skippedOut = []SkippedDefect{}
	}

	checks := make([]CheckResult, 0, len(commands))
	for _, cmd := range commands {
		mr := mainRuns[cmd]
		cr := CheckResult{
			Command:        cmd,
			MainOK:         !mr.TimedOut && mr.ExitCode == 0,
			MainExitCode:   mr.ExitCode,
			MainTimedOut:   mr.TimedOut,
			MainRuntimeMS:  mr.RuntimeMS,
			TotalRuntimeMS: mr.RuntimeMS,
			CaughtIDs:      []string{},
		}

		runs := 1
		for _, g := range groups {
			run, ok := commitRuns[g.SHA][cmd]
			if ok {
				cr.TotalRuntimeMS += run.RuntimeMS
				runs++
			}
			for _, d := range g.Defects {
				cr.Evaluated++
				if run.TimedOut {
					cr.Timeouts++
				} else if run.ExitCode != 0 {
					cr.Caught++
					cr.CaughtIDs = append(cr.CaughtIDs, d.Defect.ID)
				}
			}
		}
		slices.Sort(cr.CaughtIDs)
		if cr.Evaluated > 0 {
			frac := float64(cr.Caught) / float64(cr.Evaluated)
			cr.CaughtFraction = &frac
		}
		if runs > 0 {
			cr.AvgRuntimeMS = cr.TotalRuntimeMS / int64(runs)
		}
		checks = append(checks, cr)
	}

	return Report{
		Ref:             ref,
		MainSHA:         mainSHA,
		DefectsTotal:    total,
		DefectsResolved: resolvedCount,
		DefectsSkipped:  len(skippedOut),
		UniqueCommits:   len(groups),
		Checks:          checks,
		Skipped:         skippedOut,
	}
}

// FormatText renders r as a deterministic plain-text summary.
func FormatText(r Report) string {
	var b strings.Builder
	shortSHA := r.MainSHA
	if len(shortSHA) > 12 {
		shortSHA = shortSHA[:12]
	}
	fmt.Fprintf(&b, "backtest ref=%s sha=%s defects=%d resolved=%d skipped=%d unique_commits=%d\n",
		r.Ref, shortSHA, r.DefectsTotal, r.DefectsResolved, r.DefectsSkipped, r.UniqueCommits)

	for _, c := range r.Checks {
		mainStatus := fmt.Sprintf("fail (exit %d)", c.MainExitCode)
		if c.MainTimedOut {
			mainStatus = "timeout"
		} else if c.MainOK {
			mainStatus = "pass"
		}
		caughtStr := fmt.Sprintf("%d/%d (n/a)", c.Caught, c.Evaluated)
		if c.CaughtFraction != nil {
			caughtStr = fmt.Sprintf("%d/%d (%.1f%%)", c.Caught, c.Evaluated, *c.CaughtFraction*100.0)
		}
		fmt.Fprintf(&b, "\ncheck: %s\n", c.Command)
		fmt.Fprintf(&b, "  main: %s\n", mainStatus)
		fmt.Fprintf(&b, "  caught: %s\n", caughtStr)
		fmt.Fprintf(&b, "  runtime: total=%.2fs avg=%.2fs (timeouts=%d)\n",
			float64(c.TotalRuntimeMS)/1000.0, float64(c.AvgRuntimeMS)/1000.0, c.Timeouts)
	}

	if len(r.Skipped) > 0 {
		fmt.Fprintf(&b, "\nskipped (%d):\n", len(r.Skipped))
		for _, s := range r.Skipped {
			fmt.Fprintf(&b, "  %s (%s): %s\n", s.ID, s.Project, s.Reason)
		}
	}
	return b.String()
}

// FormatJSON encodes r as indented JSON with a trailing newline.
func FormatJSON(r Report) ([]byte, error) {
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}
