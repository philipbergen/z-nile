package metrics

import (
	"fmt"

	"znile/internal/cmd/lessons"
)

func (m *metricsRunner) printEscapes(tree lessons.Tree, includeActive bool) {
	items := make([]lessons.Item, 0, len(tree.Items))
	for _, it := range tree.Items {
		if !includeActive && it.State != "done" {
			continue
		}
		items = append(items, it)
	}
	cells := lessons.EscapeCounts(items)
	grid := make(map[string]int, len(cells))
	for _, c := range cells {
		grid[c.Made+"\x00"+c.Found] = c.Count
	}
	afterMerge := 0
	rows := []string{string(lessons.StageIdea), string(lessons.StageDesign), string(lessons.StageImpl), "not harvested"}
	fmt.Fprintln(m.e.Stdout, "\nEscapes:")
	fmt.Fprintln(m.e.Stdout, "| made in | found at design | found at implementation | found after the merge |")
	fmt.Fprintln(m.e.Stdout, "|---|---|---|---|")
	for _, made := range rows {
		d := grid[made+"\x00"+string(lessons.StageDesign)]
		im := grid[made+"\x00"+string(lessons.StageImpl)]
		mg := grid[made+"\x00merged"]
		afterMerge += mg
		fmt.Fprintf(m.e.Stdout, "| %s | %d | %d | %d |\n", made, d, im, mg)
	}
	fmt.Fprintf(m.e.Stdout, "After the merge: %d (target 0).\n", afterMerge)
}
