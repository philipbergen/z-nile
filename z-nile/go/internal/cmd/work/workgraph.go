package work

import (
	"fmt"
	"strings"

	"znile/internal/cmd/board"
)

// graphActivity is the config name of the activity an action is; the mechanical ones are left out.
var graphActivity = map[string]string{
	"draft":        "design",
	"rafting":      "raft",
	"fix":          "code",
	"implement":    "code",
	"finish":       "code",
	"trace":        "code",
	"final-review": "final",
}

// pad makes text at least width wide, with never less than two spaces before the next column.
func pad(text string, width int) string {
	return text + strings.Repeat(" ", max(2, width-len(text)))
}

func levelOf(in *Input, id string) string {
	level := ""
	if r := find(in.Rafts, id); r != nil {
		level = r.Level
	} else if i := issueOf(in.Issues, id); i != nil {
		level = i.Level
	}
	if level == "" {
		return "normal"
	}
	return level
}

// GraphRender prints a walk: band 0 first, each band most unblocking first, then what can be worked now and what is owed. clis are those
// that can take what `now:` lists; none is any.
func GraphRender(in Input, w Walk, clis []string) string {
	bands, _ := board.DepBands(w.Units)
	waits := make(map[string][]string)
	top := 0
	for _, u := range w.Units {
		waits[u.ID] = u.WaitsOn
		top = max(top, bands[u.ID])
	}
	actable := 0
	for _, id := range w.Closure {
		if w.Answers[id].Kind == "act" {
			actable++
		}
	}
	lines := []string{fmt.Sprintf("%s needs %s; %d can be worked now", w.Target, plural(len(w.Closure), "unit"), actable)}
	for n := 0; n <= top; n++ {
		for _, id := range w.Order {
			if bands[id] != n {
				continue
			}
			a := w.Answers[id]
			head := fmt.Sprintf("band %d  %s  ", n, id)
			note := fmt.Sprintf("unblocks %d", w.Unblocks[id])
			switch a.Kind {
			case "act":
				model := "none"
				if activity := graphActivity[a.Decision.Action]; activity != "" {
					model = activity + "/" + levelOf(&in, id)
				}
				if holder, ok := in.Claims[id]; ok {
					note = "held by " + holder
					if a.Decision.Layer != "" {
						note += "  layer " + a.Decision.Layer
					}
				}
				lines = append(lines, head+pad(a.Decision.Action, 14)+pad(model, 21)+note)
			case "owed":
				commands := make([]string, 0, len(a.Owed))
				for _, o := range a.Owed {
					commands = append(commands, o.Command)
				}
				lines = append(lines, head+pad("owed", 14)+pad(strings.Join(commands, "; "), 21)+note)
			default:
				lines = append(lines, head+"waits on "+strings.Join(waits[id], ", "))
			}
		}
	}
	if len(w.Workable) == 0 {
		lines = append(lines, "now: nothing")
	} else {
		who := "any CLI"
		if len(clis) > 0 {
			who = strings.Join(clis, ", ")
		}
		lines = append(lines, fmt.Sprintf("now: %s (%s can)", strings.Join(w.Workable, ", "), who))
	}
	if owed, _ := OwedOf(w); len(owed) > 0 {
		lines = append(lines, "owed:")
		for _, o := range owed {
			lines = append(lines, OwedLine(o))
		}
	}
	return strings.Join(lines, "\n")
}

// GraphOf is the graph of a named raft, or why there is none.
func GraphOf(in Input, target string, clis []string) string {
	r := find(in.Rafts, target)
	if r == nil {
		return target + " is not in the tracker"
	}
	if r.Where == "done" {
		return target + " has landed: nothing to deliver"
	}
	return GraphRender(in, WalkOf(&in, target, nil), clis)
}
