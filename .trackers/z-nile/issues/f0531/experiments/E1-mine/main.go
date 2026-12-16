// E1 (f0531 prep): a read-only prototype of `./zn taste mine` over origin/main. It lists every item document
// (<root>/issues/**/<id>/<id>.md, <root>/rafts/**/<R>/<R>.md) and every rework.md under .trackers/, finds the owner-ruling lines
// with the scan rules the Design names (T1 to T5), and prints counts and the latest N in the candidate form.
// Run: ./zn run --time 120 -- go run .trackers/z-nile/issues/f0531/experiments/E1-mine/main.go [N]
// It writes nothing: two git processes (ls-tree, cat-file --batch) read origin/main.
package main

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var (
	docRe    = regexp.MustCompile(`(^|/)(issues|rafts)/(?:[^/]+/)*([fdcR][0-9]{4})/([fdcR][0-9]{4})\.md$`)
	reworkRe = regexp.MustCompile(`(^|/)issues/(?:[^/]+/)*([fdc][0-9]{4})/rework\.md$`)
	// T2: the decoration a ruling line may carry before its marker: indentation, one list marker, bold, one short label.
	lineRe = regexp.MustCompile(`^\s*(?:(?:[-*+]|[0-9]+\.)\s+)?(?:\*\*)?(?:(?:[A-Za-z]{1,2}[0-9]{1,4}|[0-9]{1,3})(?:\*\*)?(?:[.:]\s*(?:\*\*)?:?\s*|\s+\())?` +
		`(Ruled \(user, |Scope decision \(user, |Decided with the user \()([0-9]{4}-[0-9]{2}-[0-9]{2})([^)]*)\)(.*)$`)
	anyRe   = regexp.MustCompile(`(Ruled \(user, |Scope decision \(user, |Decided with the user \()[0-9]{4}-[0-9]{2}-[0-9]{2}`)
	fenceRe = regexp.MustCompile("^\\s*```")
	reworkHead = regexp.MustCompile(`^## W([0-9]+) \(([a-z]+), ([0-9]{4}-[0-9]{2}-[0-9]{2})T`)
)

type ruling struct {
	date, id, kind, text, path string
	line                       int
}

func kindOf(marker string) string {
	switch {
	case strings.HasPrefix(marker, "Ruled"):
		return "Ruled"
	case strings.HasPrefix(marker, "Scope"):
		return "Scope decision"
	}
	return "Decided"
}

// scanDoc applies T1 (fences and comments are skipped) and T2 (the decorated marker starts the line).
func scanDoc(id, path, text string, midline *int) []ruling {
	var out []ruling
	inFence, inComment := false, false
	for n, raw := range strings.Split(text, "\n") {
		line := raw
		if fenceRe.MatchString(line) && !inComment {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		var kept strings.Builder
		for line != "" {
			if inComment {
				end := strings.Index(line, "-->")
				if end < 0 {
					line = ""
					break
				}
				line, inComment = line[end+3:], false
				continue
			}
			start := strings.Index(line, "<!--")
			if start < 0 {
				kept.WriteString(line)
				break
			}
			kept.WriteString(line[:start])
			line, inComment = line[start+4:], true
		}
		line = kept.String()
		m := lineRe.FindStringSubmatch(line)
		if m == nil {
			if anyRe.MatchString(line) {
				*midline++
				if os.Getenv("E1_MID") != "" && *midline%12 == 0 {
					fmt.Fprintf(os.Stderr, "MID %s:%d %.220s\n", id, n+1, strings.TrimSpace(line))
				}
			}
			continue
		}
		rest := strings.TrimLeft(m[4], ":, ")
		if strings.TrimSpace(rest) == "" {
			continue // T3: a marker with no words after it is no ruling
		}
		out = append(out, ruling{date: m[2], id: id, kind: kindOf(m[1]), text: strings.TrimSpace(rest), path: path, line: n + 1})
	}
	return out
}

func scanRework(id, path, text string) []ruling {
	var out []ruling
	var cur *ruling
	for n, line := range strings.Split(text, "\n") {
		if m := reworkHead.FindStringSubmatch(line); m != nil {
			out = append(out, ruling{date: m[3], id: id, kind: "rework W" + m[1], path: path, line: n + 1})
			cur = &out[len(out)-1]
			continue
		}
		if cur != nil && strings.HasPrefix(line, "- owner: ") {
			cur.text = strings.TrimSpace(strings.TrimPrefix(line, "- owner: "))
		}
	}
	return out
}

func idNum(id string) int { n, _ := strconv.Atoi(id[1:]); return n }

func main() {
	last := 30
	if len(os.Args) > 1 {
		last, _ = strconv.Atoi(os.Args[1])
	}
	names, err := exec.Command("git", "ls-tree", "-r", "--name-only", "origin/main", "--", ".trackers").Output()
	if err != nil {
		fmt.Fprintln(os.Stderr, "ls-tree:", err)
		os.Exit(1)
	}
	type file struct{ path, id string; rework bool }
	var files []file
	for _, p := range strings.Split(strings.TrimSpace(string(names)), "\n") {
		if m := docRe.FindStringSubmatch(p); m != nil && m[3] == m[4] {
			files = append(files, file{p, m[3], false})
		} else if m := reworkRe.FindStringSubmatch(p); m != nil {
			files = append(files, file{p, m[2], true})
		}
	}
	cmd := exec.Command("git", "cat-file", "--batch")
	var in bytes.Buffer
	for _, f := range files {
		in.WriteString("origin/main:" + f.path + "\n")
	}
	cmd.Stdin = &in
	outPipe, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	r := bufio.NewReader(outPipe)
	var all []ruling
	midline := 0
	docs, reworks := 0, 0
	for _, f := range files {
		head, _ := r.ReadString('\n')
		parts := strings.Fields(head)
		size, _ := strconv.Atoi(parts[2])
		buf := make([]byte, size+1)
		io.ReadFull(r, buf)
		text := string(buf[:size])
		if f.rework {
			reworks++
			all = append(all, scanRework(f.id, f.path, text)...)
		} else {
			docs++
			all = append(all, scanDoc(f.id, f.path, text, &midline)...)
		}
	}
	cmd.Wait()
	kinds := map[string]int{}
	for _, x := range all {
		k := x.kind
		if strings.HasPrefix(k, "rework") {
			k = "rework"
		}
		kinds[k]++
	}
	// T4: newest date first, then the higher item number, then the earlier line; T5: one (date, text) once.
	sort.SliceStable(all, func(i, j int) bool {
		a, b := all[i], all[j]
		if a.date != b.date {
			return a.date > b.date
		}
		if idNum(a.id) != idNum(b.id) {
			return idNum(a.id) > idNum(b.id)
		}
		if a.path != b.path {
			return a.path < b.path
		}
		return a.line < b.line
	})
	seen := map[string]bool{}
	var uniq []ruling
	for _, x := range all {
		k := x.date + "\x00" + x.text
		if seen[k] {
			continue
		}
		seen[k] = true
		uniq = append(uniq, x)
	}
	dates := map[string]int{}
	for _, x := range uniq {
		dates[x.date]++
	}
	fmt.Fprintf(os.Stderr, "documents %d, rework.md %d; rulings %d (%v), %d after dedupe; %d lines name a dated marker mid-line (not read); distinct dates %d\n",
		docs, reworks, len(all), kinds, len(uniq), midline, len(dates))
	for i, x := range uniq {
		if i == last {
			break
		}
		ref := x.id + " " + x.kind
		if !strings.HasPrefix(x.kind, "rework") {
			ref += " line " + strconv.Itoa(x.line)
		}
		text := x.text
		if len(text) > 160 {
			text = text[:160] + "..." // the experiment's display only; the command prints the whole text
		}
		fmt.Printf("- %s, %s: %s\n", x.date, ref, text)
	}
}
