package metrics

import (
	"fmt"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/leadfacts"
	"znile/internal/cmd/lessons"
	"znile/internal/cmd/spendutil"
	"znile/internal/leadtime"
	"znile/internal/store"
)

// report is what every registered section reads: the run's environment and tracker, every issue, and the history on HEAD, read once.
type report struct {
	m             *metricsRunner
	issues        []store.Item
	hist          *spendutil.ParsedHistory
	histed        bool
	lessonsTree   *lessons.Tree
	lessonsLoaded bool
	lessonsErr    error
	mainDir       string
}

func (r *report) lessonsData() (*lessons.Tree, error) {
	if !r.lessonsLoaded {
		r.lessonsLoaded = true
		t, err := lessons.Load(r.m.e.RepoRoot)
		if err == nil {
			r.lessonsTree = &t
		} else {
			r.lessonsErr = err
		}
	}
	return r.lessonsTree, r.lessonsErr
}

// history reads the tracker history on HEAD the first time a section asks; nil when the checkout has none.
func (r *report) history() *spendutil.ParsedHistory {
	if !r.histed {
		r.hist, r.histed = spendutil.HistoryRead(r.m.ctx, r.m.e.RepoRoot, r.m.e.Environ), true
	}
	return r.hist
}

// section is one report section that ./zn metrics prints after the rework lines, in this list's order. A new one (f0626's trust
// streaks) is one more entry here and one print function.
type section struct {
	name  string
	print func(*report) error
}

var sections = []section{
	{"lead time", printLeadTime},
	{"trust streaks", printTrustStreaks},
	{"outcomes", printOutcomes},
	{"review rounds at max", printReviewRoundsAtMax},
	{"lesson recurrence", printLessonRecurrence},
}

func (m *metricsRunner) printSections(issues []store.Item) error {
	r := &report{m: m, issues: issues}
	if mainRoot, err := cli.MainRoot(m.ctx, m.e.RepoRoot, m.e.Environ); err == nil {
		r.mainDir = mainRoot
	}
	for _, s := range sections {
		if err := s.print(r); err != nil {
			return fmt.Errorf("%s: %w", s.name, err)
		}
	}
	return nil
}

// printLeadTime prints the lead time of the done tickets split into leadtime's buckets, a row per project and one for all.
func printLeadTime(r *report) error {
	e := r.m.e
	fmt.Fprintln(e.Stdout, "\nLead time by bucket (done tickets, first commit to closing commit; each share is of the summed lead time of the row's tickets).")
	hist := r.history()
	if hist == nil {
		fmt.Fprintln(e.Stdout, "  no readable git history here: no lead time")
		return nil
	}
	in := leadfacts.Input{Ctx: r.m.ctx, Root: e.RepoRoot, Env: e.Environ, Tracker: r.m.tr, History: hist}
	if r.mainDir != "" {
		in.DispatchHome = spendutil.DispatchHomeAt(r.mainDir)
	}
	facts, err := leadfacts.Collect(in, r.issues)
	if err != nil {
		return err
	}
	byProject := map[string][]leadtime.Split{}
	var all []leadtime.Split
	quota := map[leadtime.Quota]int{}
	for _, t := range facts.Tickets {
		s, err := leadtime.SplitTicket(t)
		if err != nil {
			return err
		}
		byProject[s.Project] = append(byProject[s.Project], s)
		all = append(all, s)
		quota[s.Quota]++
	}
	head := []string{"project", "tickets", "lead hours"}
	for _, b := range leadtime.Buckets {
		head = append(head, b.String())
	}
	head = append(head, "bottleneck")
	fmt.Fprintf(e.Stdout, "| %s |\n|%s\n", strings.Join(head, " | "), strings.Repeat("---|", len(head)))
	for _, p := range r.m.tr.Registry.Projects {
		fmt.Fprintln(e.Stdout, leadRow(leadtime.Summarize(p.Name, byProject[p.Name])))
	}
	fmt.Fprintln(e.Stdout, leadRow(leadtime.Summarize("all", all)))
	if len(facts.Skipped) > 0 {
		why := map[string]int{}
		var order []string
		for _, s := range facts.Skipped {
			if why[s.Why] == 0 {
				order = append(order, s.Why)
			}
			why[s.Why]++
		}
		parts := make([]string, 0, len(order))
		for _, w := range order {
			parts = append(parts, fmt.Sprintf("%d %s", why[w], w))
		}
		fmt.Fprintf(e.Stdout, "Not counted: %d done tickets with no lead time (%s).\n", len(facts.Skipped), strings.Join(parts, "; "))
	}
	parts := make([]string, 0, len(leadtime.Qualities))
	for _, q := range leadtime.Qualities {
		parts = append(parts, fmt.Sprintf("%d %s", quota[q], q))
	}
	fmt.Fprintf(e.Stdout, "Quota wait of the counted tickets (this machine's dispatch logs only): %s.\n", strings.Join(parts, ", "))
	fmt.Fprintf(e.Stdout, "Spend rows with no time span (a sum of several runs, or no measured wall and no typed minutes): %d.\n", facts.NoSpan)
	return nil
}

func leadRow(s leadtime.Summary) string {
	cells := []string{s.Group, fmt.Sprint(s.Tickets), fmt.Sprintf("%.1f", float64(s.Lead)/3600)}
	for _, b := range leadtime.Buckets {
		if v, ok := s.Share(b); ok {
			cells = append(cells, fmt.Sprintf("%.1f%%", v))
		} else {
			cells = append(cells, "-")
		}
	}
	switch b, ok := s.Bottleneck(); {
	case ok:
		cells = append(cells, b.String())
	case s.Lead <= 0:
		cells = append(cells, "none: no lead time")
	default:
		cells = append(cells, fmt.Sprintf("none: quota wait unavailable for %d of %d tickets", s.Unavailable, s.Tickets))
	}
	return "| " + strings.Join(cells, " | ") + " |"
}
