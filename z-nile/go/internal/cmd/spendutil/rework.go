package spendutil

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"znile/internal/frontmatter"
)

// Defect holds the facts needed to classify whether a defect counts as shipped rework.
type Defect struct {
	ID      string
	Created string
	Fixes   []string
	Ruled   bool
}

// ReworkVerdict holds the rework classification result for one defect.
type ReworkVerdict struct {
	ID      string
	Class   string
	Fixes   []string
	Undated bool
}

// ReworkRow holds the per-issue fields consumed by ReworkLines.
type ReworkRow struct {
	ID      string
	Type    string
	Added   int
	Minutes float64
}

var ruledShippedNoRe = regexp.MustCompile(`^[-*]? ?Ruled \(user, \d{4}-\d{2}-\d{2}\), shipped: no: ".+"`)

// FixesOf returns the ordered issue and raft IDs listed in a defect's fixes: frontmatter field.
func FixesOf(front map[string]string) []string {
	return frontmatter.IDList(front["fixes"])
}

// IsRuled reports whether front sets shipped: no backed by an unfenced owner Ruled line in text.
func IsRuled(front map[string]string, text string) bool {
	if front["shipped"] != "no" {
		return false
	}
	fence := ""
	inComment := false
	for _, line := range strings.Split(text, "\n") {
		if line == "" {
			continue
		}
		indent := 0
		for indent < len(line) && line[indent] == ' ' {
			indent++
		}
		body := line[indent:]
		marker := ""
		if strings.HasPrefix(body, "```") {
			marker = "```"
		} else if strings.HasPrefix(body, "~~~") {
			marker = "~~~"
		}
		if inComment {
			if strings.Contains(line, "-->") {
				inComment = false
			}
		} else if fence != "" {
			if marker == fence {
				fence = ""
			}
		} else if marker != "" && indent <= 3 {
			fence = marker
		} else if strings.HasPrefix(line, "\t") || indent > 3 {
			continue
		} else if strings.Contains(body, "<!--") && !strings.Contains(body, "-->") {
			inComment = true
		} else if ruledShippedNoRe.MatchString(body) {
			return true
		}
	}
	return false
}

// KeyIgnored reports whether front carries a shipped: key that is not honoured by IsRuled.
func KeyIgnored(front map[string]string, text string) bool {
	_, has := front["shipped"]
	return has && !IsRuled(front, text)
}

// ClassifyRework classifies each defect as ruled, unrecorded, open, or shipped against doneDay and isDone.
func ClassifyRework(defects []Defect, doneDay map[string]string, isDone func(string) bool) []ReworkVerdict {
	out := make([]ReworkVerdict, 0, len(defects))
	for _, d := range defects {
		class := "open"
		undated := false
		if d.Ruled {
			class = "ruled"
		} else if len(d.Fixes) == 0 {
			class = "unrecorded"
		} else if doneDay == nil || d.Created == "" {
			class = "shipped"
		} else {
			for _, id := range d.Fixes {
				day, ok := doneDay[id]
				if ok && day != "" && day <= d.Created {
					class = "shipped"
					undated = false
					break
				} else if (!ok || day == "") && isDone != nil && isDone(id) {
					class = "shipped"
					undated = true
				}
			}
		}
		out = append(out, ReworkVerdict{
			ID:      d.ID,
			Class:   class,
			Fixes:   d.Fixes,
			Undated: undated,
		})
	}
	return out
}

func formatReworkShare(part, whole float64, flag bool) string {
	if whole == 0 {
		return "n/a"
	}
	p := 100.0 * part / whole
	suffix := ""
	if flag && p > 20 {
		suffix = " (OVER 20% TARGET)"
	}
	return fmt.Sprintf("%.1f%%%s", p, suffix)
}

func formatReworkList(items []string) string {
	if len(items) == 0 {
		return "0"
	}
	return fmt.Sprintf("%d: %s", len(items), strings.Join(items, ", "))
}

// ReworkLines renders the rework summary block of `./zn metrics` matching rework.luau:lines.
func ReworkLines(rows []ReworkRow, verdicts []ReworkVerdict, historyKnown bool) []string {
	classOf := make(map[string]ReworkVerdict, len(verdicts))
	for _, v := range verdicts {
		classOf[v.ID] = v
	}
	type bucket struct {
		added   int
		minutes float64
		count   int
	}
	var feature, all, shipped bucket
	open := make([]string, 0)
	ruled := make([]string, 0)
	undated := make([]string, 0)
	unrecorded := make([]string, 0)

	for _, r := range rows {
		if r.Type == "feature" {
			feature.added += r.Added
			feature.minutes += r.Minutes
			feature.count++
		} else if r.Type == "defect" {
			all.added += r.Added
			all.minutes += r.Minutes
			all.count++
			v, hasV := classOf[r.ID]
			class := "unrecorded"
			if hasV {
				class = v.Class
			}
			if class == "ruled" {
				ruled = append(ruled, r.ID)
			} else if class == "open" {
				var fixes []string
				if hasV {
					fixes = v.Fixes
				}
				open = append(open, fmt.Sprintf("%s (fixes %s)", r.ID, strings.Join(fixes, ", ")))
			} else {
				shipped.added += r.Added
				shipped.minutes += r.Minutes
				shipped.count++
				if hasV && v.Undated {
					undated = append(undated, r.ID)
				}
				if class == "unrecorded" {
					unrecorded = append(unrecorded, r.ID)
				}
			}
		}
	}
	sort.Strings(open)
	sort.Strings(unrecorded)
	sort.Strings(ruled)
	sort.Strings(undated)

	unrecSuffix := ""
	if len(unrecorded) > 0 {
		unrecSuffix = " (counted as shipped until someone records what each fixes)"
	}

	out := []string{
		"Rework = shipped defects / (shipped defects + features). The 20% target is history: the target is no escape after a merge.",
		"Rework counts every phase, capture to deliver. A defect counts when what it fixes (fixes:) was done when it was captured.",
		"  by lines added:  " + formatReworkShare(float64(shipped.added), float64(shipped.added+feature.added), true),
		"  by issues:       " + formatReworkShare(float64(shipped.count), float64(shipped.count+feature.count), true),
		"  by agent time:   " + formatReworkShare(shipped.minutes, shipped.minutes+feature.minutes, true),
		fmt.Sprintf("  all defects, shipped or not (the figure before f0453): by lines added %s, by issues %s, by agent time %s",
			formatReworkShare(float64(all.added), float64(all.added+feature.added), false),
			formatReworkShare(float64(all.count), float64(all.count+feature.count), false),
			formatReworkShare(all.minutes, all.minutes+feature.minutes, false),
		),
		"  defects not counted, the work they fix was still open when they were captured: " + formatReworkList(open),
		"  defects not counted by the owner's ruling (shipped: no): " + formatReworkList(ruled),
		"  defects counted although the day their fixed ticket was done is not known: no day on origin/main's line (renumbered by a compaction, or not yet on main): " + formatReworkList(undated),
		"  defects with no fixed ticket recorded: " + formatReworkList(unrecorded) + unrecSuffix,
	}
	if !historyKnown {
		out = append(out, "  no readable git history here: the day each fixed ticket was done is unknown, so every defect that names a fix counts.")
	}
	return out
}
