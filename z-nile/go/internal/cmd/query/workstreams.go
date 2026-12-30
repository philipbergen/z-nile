package query

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/frontmatter"
	"znile/internal/store"
	"znile/internal/termstyle"
	"znile/internal/trackerfmt"
)

func hasPathPrefix(s, p string) bool {
	return len(s) > len(p) && s[len(p)] == '/' && strings.HasPrefix(s, p)
}

// PathOverlaps reports whether paths a and b are equal or one is a whole-component parent directory of the other.
func PathOverlaps(a, b string) bool {
	return a == b || hasPathPrefix(a, b) || hasPathPrefix(b, a)
}

// TouchedModules extracts backticked bullet paths from an issue's "### Touched modules" section, or nil when absent/empty.
func TouchedModules(docText string) []string {
	return trackerfmt.TouchedModules(docText)
}

// PlanWorkstreams computes deterministic parallel workstream waves for a raft's members.
func PlanWorkstreams(raft store.Item, members []store.Item, readDoc func(rel string) (string, error)) (text string, warnings []string, err error) {
	isMember := make(map[string]bool, len(members))
	for _, m := range members {
		isMember[m.ID] = true
	}

	deps := make(map[string][]string, len(members))
	touched := make(map[string][]string, len(members))
	warnings = make([]string, 0)

	for _, m := range members {
		raw, rerr := readDoc(m.Doc)
		if rerr != nil {
			return "", warnings, rerr
		}
		fm := cli.LenientFront(raw)
		inDeps := make([]string, 0)
		for _, id := range frontmatter.IDList(fm["depends_on"]) {
			if isMember[id] {
				inDeps = append(inDeps, id)
			}
		}
		deps[m.ID] = inDeps
		tm := TouchedModules(raw)
		touched[m.ID] = tm
		if tm == nil {
			warnings = append(warnings, fmt.Sprintf("warning: %s has no Touched modules; serialized", m.ID))
		}
	}

	wave := make(map[string]int, len(members))
	after := make(map[string][]string, len(members))
	why := make(map[string]map[string]string, len(members))
	assigned := make([]string, 0, len(members))
	remaining := make([]string, 0, len(members))
	for _, m := range members {
		remaining = append(remaining, m.ID)
	}

	for len(remaining) > 0 {
		pick := -1
		for i, id := range remaining {
			ready := true
			for _, d := range deps[id] {
				if wave[d] == 0 {
					ready = false
					break
				}
			}
			if ready {
				pick = i
				break
			}
		}
		if pick < 0 {
			return "", warnings, fmt.Errorf("dependency cycle among: %s", strings.Join(remaining, ", "))
		}
		id := remaining[pick]
		remaining = append(remaining[:pick], remaining[pick+1:]...)

		reasons := make(map[string]string)
		for _, d := range deps[id] {
			reasons[d] = "depends_on"
		}
		for _, other := range assigned {
			if _, exists := reasons[other]; exists {
				continue
			}
			a, b := touched[id], touched[other]
			if a == nil || b == nil {
				reasons[other] = "no touched modules"
			} else {
				overlapped := false
				for _, x := range a {
					for _, y := range b {
						if PathOverlaps(x, y) {
							overlapped = true
							break
						}
					}
					if overlapped {
						break
					}
				}
				if overlapped {
					reasons[other] = "overlap"
				}
			}
		}
		list := sortedMapKeys(reasons)
		maxWave := 0
		for _, other := range list {
			if wave[other] > maxWave {
				maxWave = wave[other]
			}
		}
		wave[id] = maxWave + 1
		after[id] = list
		why[id] = reasons
		assigned = append(assigned, id)
	}

	plural := "s"
	if len(members) == 1 {
		plural = ""
	}
	lines := []string{fmt.Sprintf("raft %s: %d issue%s", raft.ID, len(members), plural)}
	byWave := make(map[int][]string)
	for _, m := range members {
		line := fmt.Sprintf("%s wave %d", m.ID, wave[m.ID])
		if len(after[m.ID]) > 0 {
			parts := make([]string, 0, len(after[m.ID]))
			for _, other := range after[m.ID] {
				parts = append(parts, fmt.Sprintf("%s (%s)", other, why[m.ID][other]))
			}
			line += " after " + strings.Join(parts, ", ")
		}
		lines = append(lines, line)
		byWave[wave[m.ID]] = append(byWave[wave[m.ID]], m.ID)
	}

	parallel := "parallel: no"
	for k := 1; k <= len(members); k++ {
		if len(byWave[k]) >= 2 {
			parallel = fmt.Sprintf("parallel: yes (wave %d: %s)", k, strings.Join(byWave[k], " "))
			break
		}
	}
	lines = append(lines, parallel)
	return strings.Join(lines, "\n"), warnings, nil
}

// RunWorkstreams prints the wave plan and serialization warnings for raft pos[0].
func RunWorkstreams(_ context.Context, pos []string, opts Options) error {
	opts = opts.normalized()
	if len(pos) == 0 {
		return cliFail("usage: workstreams <R-id>")
	}
	tracker, err := store.OpenTracker(opts.Dir)
	if err != nil {
		return engineErr(err)
	}
	raft, err := tracker.Get(pos[0])
	if err != nil {
		return engineErr(err)
	}
	if raft.Kind != store.KindRaft {
		return cliFail(fmt.Sprintf("%s is not a raft", raft.ID))
	}
	members, err := tracker.Members(raft.ID)
	if err != nil {
		return engineErr(err)
	}
	readDoc := func(rel string) (string, error) {
		raw, rerr := os.ReadFile(filepath.Join(opts.Dir, filepath.FromSlash(rel)))
		if rerr != nil {
			return "", rerr
		}
		return string(raw), nil
	}
	text, warnings, planErr := PlanWorkstreams(*raft, members, readDoc)
	if planErr != nil {
		return cliFail(planErr.Error())
	}
	for _, w := range warnings {
		fmt.Fprintln(opts.Stderr, w)
	}
	p := opts.TermProfile()
	if !p.Layout {
		fmt.Fprintln(opts.Stdout, text)
		return nil
	}
	fmt.Fprintln(opts.Stdout, styleWorkstreams(p, text))
	return nil
}

var (
	wsWaveLineRe = regexp.MustCompile(`^([fdc]\d{4}) wave (\d+)(.*)$`)
	wsReasonRe   = regexp.MustCompile(`\((depends_on|overlap|no touched modules)\)`)
)

func styleWorkstreams(p termstyle.Profile, text string) string {
	lines := strings.Split(text, "\n")
	var out strings.Builder
	for i, line := range lines {
		switch {
		case i == 0 && strings.HasPrefix(line, "raft "):
			out.WriteString(p.Accent(line))
			out.WriteByte('\n')
			w := termstyle.VisibleWidth(line)
			if w < 24 {
				w = 24
			}
			if w > p.Width {
				w = p.Width
			}
			out.WriteString(p.Rule(w))
		case strings.HasPrefix(line, "parallel: yes"):
			out.WriteString(p.Bold(p.Green(line)))
		case line == "parallel: no":
			out.WriteString(p.Dim(line))
		default:
			if m := wsWaveLineRe.FindStringSubmatch(line); m != nil {
				n, _ := strconv.Atoi(m[2])
				rest := wsReasonRe.ReplaceAllStringFunc(m[3], func(s string) string {
					return p.Dim(s)
				})
				out.WriteString(p.Bold(m[1]) + " " + p.WaveStyle(n) + rest)
			} else {
				out.WriteString(line)
			}
		}
		if i < len(lines)-1 {
			out.WriteByte('\n')
		}
	}
	return out.String()
}
