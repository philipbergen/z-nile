package dream

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// OneOff is one `one-off:` entry of a done item's harvest.md.
type OneOff struct {
	Item  string
	Ref   string
	Cause string
	Erred string
}

// LessonCandidate is one cause found as a one-off in at least two distinct deliveries.
type LessonCandidate struct {
	Key     string
	Lesson  string
	Skill   string
	Slug    string
	Sources []OneOff
	Items   int
	New     bool
}

var lessonIDRe = regexp.MustCompile(`(?:^|[^A-Za-z0-9/_.-])([a-z][a-z0-9-]*)/([a-z0-9][a-z0-9-]*)`)

// CitedLessons returns the ids of existing lessons a cause names as "<skill>/<slug>".
func CitedLessons(cause string, lessons map[string]bool) []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range lessonIDRe.FindAllStringSubmatch(cause, -1) {
		id := m[1] + "/" + m[2]
		if lessons[id] && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// LessonCandidates groups one-off entries by normalized cause and cited lesson, keeping groups with at least two deliveries.
func LessonCandidates(entries []OneOff, lessons map[string]bool, newItems map[string]bool, delivery map[string]string) []LessonCandidate {
	byText := map[string][]OneOff{}
	byLesson := map[string][]OneOff{}
	for _, e := range entries {
		if k := Normalize(e.Cause); k != "" {
			byText[k] = append(byText[k], e)
		}
		for _, id := range CitedLessons(e.Cause, lessons) {
			byLesson[id] = append(byLesson[id], e)
		}
	}
	var out []LessonCandidate
	build := func(key, lesson string, src []OneOff) {
		items := map[string]bool{}
		isNew := false
		for _, e := range src {
			d := e.Item
			if v, ok := delivery[d]; ok {
				d = v
			}
			items[d] = true
			if newItems[e.Item] {
				isNew = true
			}
		}
		if len(items) < 2 {
			return
		}
		sorted := append([]OneOff(nil), src...)
		sort.SliceStable(sorted, func(i, j int) bool {
			if sorted[i].Item != sorted[j].Item {
				return sorted[i].Item < sorted[j].Item
			}
			return sorted[i].Ref < sorted[j].Ref
		})
		c := LessonCandidate{Key: key, Lesson: lesson, Sources: sorted, Items: len(items), New: isNew}
		if lesson != "" {
			c.Skill, c.Slug, _ = strings.Cut(lesson, "/")
		} else {
			c.Skill = mostErred(sorted)
			c.Slug = Kebab(key, 6)
			if c.Slug == "" {
				c.Slug = "one-off-" + strings.ToLower(sorted[0].Item)
			}
		}
		out = append(out, c)
	}
	for k, src := range byText {
		build(k, "", src)
	}
	for id, src := range byLesson {
		build(id, id, src)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].New != out[j].New {
			return out[i].New
		}
		if out[i].Items != out[j].Items {
			return out[i].Items > out[j].Items
		}
		return out[i].Key < out[j].Key
	})
	return out
}

func mostErred(src []OneOff) string {
	n := map[string]int{}
	for _, e := range src {
		if e.Erred != "" && e.Erred != "none" {
			n[e.Erred]++
		}
	}
	best := ""
	for s, c := range n {
		if best == "" || c > n[best] || (c == n[best] && s < best) {
			best = s
		}
	}
	return best
}

// Label returns the note's label: "dream-" followed by the first three distinct source items in lowercase.
func (c LessonCandidate) Label() string {
	var ids []string
	seen := map[string]bool{}
	for _, e := range c.Sources {
		if !seen[e.Item] {
			seen[e.Item] = true
			ids = append(ids, strings.ToLower(e.Item))
		}
	}
	if len(ids) > 3 {
		ids = ids[:3]
	}
	return "dream-" + strings.Join(ids, "-")
}

// NotePath returns the c0291 note path under skillDir for date.
func (c LessonCandidate) NotePath(skillDir map[string]string, date string) string {
	dir := "<skills folder>/<skill>"
	if d, ok := skillDir[c.Skill]; ok && c.Skill != "" {
		dir = d
	}
	return dir + "/lessons/" + c.Slug + "/" + date + "-" + c.Label() + ".md"
}

// NoteText renders the c0291 note body listing the recurrence and each source.
func (c LessonCandidate) NoteText(date string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Recurs as a one-off in %d done items (zn dream, %s):\n", c.Items, date)
	for _, e := range c.Sources {
		erred := ""
		if e.Erred != "" && e.Erred != "none" {
			erred = " (erred " + e.Erred + ")"
		}
		fmt.Fprintf(&b, "- %s %s%s: %s\n", e.Item, e.Ref, erred, e.Cause)
	}
	return b.String()
}
