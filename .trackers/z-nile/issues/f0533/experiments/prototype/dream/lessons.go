package dream

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// OneOff is one `one-off:` entry of a done item's harvest.md (lessons.ParseHarvest's Entry with OneOff set).
type OneOff struct {
	Item  string // the done item's id
	Ref   string // "<review> <finding>" or "note"
	Cause string // the text after "one-off:", as written
	Erred string // the entry's erred skill, "" when it names none
}

// LessonCandidate is one cause found as a one-off in at least two done items (L1, L2).
type LessonCandidate struct {
	Key     string   // the cited lesson id ("<skill>/<slug>"), or the normalized cause
	Lesson  string   // the cited lesson id; "" for a cause group
	Skill   string   // the lesson's skill, or the group's most named erred skill ("" when none names one)
	Slug    string   // the lesson's slug, or Kebab(cause, 6)
	Sources []OneOff // in item, then ref order
	Items   int      // distinct deliveries
	New     bool     // a source item reached done/ inside the window
}

var lessonIDRe = regexp.MustCompile(`(?:^|[^A-Za-z0-9/_.-])([a-z][a-z0-9-]*)/([a-z0-9][a-z0-9-]*)`)

// CitedLessons are the ids of existing lessons a cause names as "<skill>/<slug>" (L2): only ids in lessons count.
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

// LessonCandidates groups the one-off entries by normalized cause (L1) and by each existing lesson a cause names (L2), keeps
// the groups with at least two distinct items (L3), and orders them new first, then by items (most first), then by key (L4).
// delivery maps an item to its delivery (a done raft and the issues it names are one); an item it lacks is its own.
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

// mostErred is the erred skill most sources name, ties to the lower name; "" when none names one ("none" does not count).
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

// Label is the note's label: "dream-" and the first three distinct source items, lower case, joined by dashes (L5).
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

// NotePath is the c0291 note path: "<skill folder>/lessons/<slug>/<date>-<label>.md"; skillDir maps a skill to its folder
// ("z-nile/skills/zz-test"); a skill with no folder (or none) is written "<skills folder>/<skill>" (L5).
func (c LessonCandidate) NotePath(skillDir map[string]string, date string) string {
	dir := "<skills folder>/<skill>"
	if d, ok := skillDir[c.Skill]; ok && c.Skill != "" {
		dir = d
	}
	return dir + "/lessons/" + c.Slug + "/" + date + "-" + c.Label() + ".md"
}

// NoteText is the note's text: one line naming the recurrence, then one line per source, its erred skill left out when it names none (L5).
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
