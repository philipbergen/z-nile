package znguards

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"znile/internal/projects"
)

// Loop represents one while or repeat loop found in a Luau source file.
type Loop struct {
	Line      int
	Header    string
	Advances  bool
	ScansText bool
}

// AllowedLoop represents one entry in loops.ALLOWED.
type AllowedLoop struct {
	Loop        string
	Why         string
	HasSweep    bool
	SweepName   string
	SweepBool   bool
	IsSweepBool bool
}

// LoopsRules holds the parsed rules from z-nile/tests/lib/loops.luau.
type LoopsRules struct {
	Roots   []string
	Skip    map[string]bool
	Allowed map[string][]AllowedLoop
}

var (
	textCalls = []string{
		"string.find", "string.sub", "string.match", "string.byte",
		":find(", ":sub(", ":match(", ":byte(",
	}
	whileHeaderRe     = regexp.MustCompile(`^while ([A-Za-z_][A-Za-z0-9_]*) ([<>]=?) (.+) do$`)
	digitsOnlyRe      = regexp.MustCompile(`^[0-9]+$`)
	plainBoundRe      = regexp.MustCompile(`^#?[A-Za-z_][A-Za-z0-9_.]*$`)
	ownerRe           = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*)\.`)
	trailingCommentRe = regexp.MustCompile(`\s+--.*$`)
	continueWordRe    = regexp.MustCompile(`\bcontinue\b`)
	longBracketOpenRe = regexp.MustCompile(`\[=*\[`)
	blankLineRe       = regexp.MustCompile(`^[ \t]*$`)
	tableCallRe       = regexp.MustCompile(`table\.[a-z]+\(`)
	bracketSubRe      = regexp.MustCompile(`\[[^\]]*\]`)
	assignOpRe        = regexp.MustCompile(`^[ \t]*(.*?)[^=~<>]=([^=])`)
	multiSpaceRe      = regexp.MustCompile(`\s+`)
)

func readsText(line string) bool {
	for _, call := range textCalls {
		if strings.Contains(line, call) {
			return true
		}
	}
	return false
}

func closesAtEnd(s string) bool {
	const marker = "scan.advance("
	open := strings.Index(s, marker)
	if open < 0 {
		return false
	}
	depth := 1
	for i := open + len(marker); i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i == len(s)-1
			}
		}
	}
	return false
}

func stepsLoopVar(stmt, v string, up bool) bool {
	s := trailingCommentRe.ReplaceAllString(stmt, "")
	if up {
		if regexp.MustCompile(`^`+regexp.QuoteMeta(v)+` \+= [1-9][0-9]*$`).MatchString(s) ||
			regexp.MustCompile(`^`+regexp.QuoteMeta(v)+` = `+regexp.QuoteMeta(v)+` \+ [1-9][0-9]*$`).MatchString(s) {
			return true
		}
		if strings.HasPrefix(s, v+" = scan.advance("+v+", ") && closesAtEnd(s) {
			return true
		}
		return false
	}
	return regexp.MustCompile(`^`+regexp.QuoteMeta(v)+` -= [1-9][0-9]*$`).MatchString(s) ||
		regexp.MustCompile(`^`+regexp.QuoteMeta(v)+` = `+regexp.QuoteMeta(v)+` - [1-9][0-9]*$`).MatchString(s)
}

func assignsVar(line, v string) bool {
	m := assignOpRe.FindStringSubmatch(line + " ")
	if m == nil {
		return false
	}
	targets := bracketSubRe.ReplaceAllString(m[1], "")
	return regexp.MustCompile(`\b` + regexp.QuoteMeta(v) + `\b`).MatchString(targets)
}

func writesBoundVar(line, name string) bool {
	alone := strings.TrimSpace(line)
	alone = strings.TrimPrefix(alone, "#")
	alone = strings.TrimSuffix(alone, ",")
	if alone == name {
		return true
	}
	if om := ownerRe.FindStringSubmatch(name); om != nil && assignsVar(line, om[1]) {
		return true
	}
	offset := 0
	for {
		idx := strings.Index(line[offset:], name)
		if idx < 0 {
			break
		}
		at := offset + idx
		beforeOK := true
		if at > 0 {
			b := line[at-1]
			beforeOK = !isIdentPart(b) && b != '.'
		}
		after := line[at+len(name):]
		afterOK := len(after) == 0 || !isIdentPart(after[0])
		if beforeOK && afterOK {
			before := line[:at]
			if !strings.Contains(before, "=") &&
				regexp.MustCompile(`^[^=]*?[+\-]?=[^=]`).MatchString(after+" ") {
				return true
			}
			if strings.HasPrefix(after, ":") || tableCallRe.MatchString(before) {
				return true
			}
		}
		offset = at + 1
	}
	return assignsVar(line, name)
}

func leadingTabs(line string) int {
	n := 0
	for n < len(line) && line[n] == '\t' {
		n++
	}
	return n
}

func endOfLoop(lines []string, n, indLen int, isRepeat bool) int {
	ind := strings.Repeat("\t", indLen)
	for k := n + 1; k < len(lines); k++ {
		l := lines[k]
		if blankLineRe.MatchString(l) {
			continue
		}
		lead := leadingTabs(l)
		if lead <= indLen {
			if lead == indLen && !isRepeat && (l == ind+"end" || regexp.MustCompile(`^`+ind+`end\s+--`).MatchString(l)) {
				return k
			}
			if lead == indLen && isRepeat && strings.HasPrefix(l, ind+"until") {
				return k
			}
			return -1
		}
	}
	return -1
}

// FindLoops locates every while and repeat loop in text and determines whether it provably advances and reads text.
func FindLoops(text string) []Loop {
	lines := strings.Split(text, "\n")
	var out []Loop
	for n, line := range lines {
		indLen := leadingTabs(line)
		rest := line[indLen:]
		isWhile := rest == "while" || strings.HasPrefix(rest, "while ")
		isRepeat := rest == "repeat" || strings.HasPrefix(rest, "repeat ")
		if !isWhile && !isRepeat {
			continue
		}
		header := trailingCommentRe.ReplaceAllString(rest, "")
		oneLine := strings.HasSuffix(header, " end")
		last := -1
		if !oneLine {
			last = endOfLoop(lines, n, indLen, isRepeat)
		}
		reads := readsText(rest) || (!oneLine && last < 0)
		advances := false
		var v, op, bound string
		hasWhileHeader := false
		if isWhile && !oneLine {
			if m := whileHeaderRe.FindStringSubmatch(rest); m != nil {
				v, op, bound = m[1], m[2], m[3]
				hasWhileHeader = true
			}
		}
		plainBound := hasWhileHeader &&
			(digitsOnlyRe.MatchString(bound) || plainBoundRe.MatchString(bound)) &&
			!strings.HasPrefix(bound, "math.")
		boundName := ""
		if plainBound {
			boundName = strings.TrimPrefix(bound, "#")
		}
		assigned, stepped, sawContinue, writesBound, longBracket := 0, false, false, false, false
		if last >= 0 {
			ind := strings.Repeat("\t", indLen)
			for k := n + 1; k < last; k++ {
				l := lines[k]
				if readsText(l) {
					reads = true
				}
				if longBracketOpenRe.MatchString(l) {
					longBracket = true
				}
				if continueWordRe.MatchString(l) {
					sawContinue = true
				}
				if hasWhileHeader && assignsVar(l, v) {
					stmt := strings.TrimSpace(l)
					if !stepsLoopVar(stmt, v, strings.HasPrefix(op, "<")) {
						assigned++
					}
				}
				if boundName != "" && !digitsOnlyRe.MatchString(boundName) && writesBoundVar(l, boundName) {
					writesBound = true
				}
				if strings.HasPrefix(l, ind+"\t") && len(l) > indLen+1 && l[indLen+1] != '\t' {
					body := l[indLen+1:]
					if hasWhileHeader && !sawContinue && stepsLoopVar(body, v, strings.HasPrefix(op, "<")) {
						stepped = true
					}
				}
			}
			advances = stepped && assigned == 0 && plainBound && !writesBound && !longBracket && !reads
		}
		out = append(out, Loop{Line: n + 1, Header: rest, Advances: advances, ScansText: reads})
	}
	return out
}

// LoopProblems validates the loops in one file against its allowed entries and scanners map.
func LoopProblems(file, text string, allowed []AllowedLoop, sweeps map[string]string) []string {
	var out []string
	k := 0
	for _, l := range FindLoops(text) {
		if l.Advances {
			continue
		}
		k++
		where := fmt.Sprintf("%s:%d: loop %q", file, l.Line, l.Header)
		if k > len(allowed) {
			out = append(out, fmt.Sprintf("%s does not provably advance and is not on loops.ALLOWED (zz-arch/scanning-loops-advance): step its position by a literal at the loop's top level, or through scan.advance(i, next), or list it in z-nile/tests/lib/loops.luau", where))
			continue
		}
		a := allowed[k-1]
		if a.Loop != l.Header {
			out = append(out, fmt.Sprintf("%s is not the listed loop %q (entries of %s are in file order)", where, a.Loop, file))
			continue
		}
		if len(multiSpaceRe.ReplaceAllString(a.Why, " ")) < 12 {
			out = append(out, fmt.Sprintf("%s: its loops.ALLOWED entry gives no reason (why it ends or advances)", where))
		}
		if l.ScansText {
			if !a.HasSweep || (a.IsSweepBool && a.SweepBool) {
				out = append(out, fmt.Sprintf("%s reads text: its entry names the scanners case that sweeps it, or false", where))
			} else if !a.IsSweepBool {
				mod, exists := sweeps[a.SweepName]
				if !exists {
					out = append(out, fmt.Sprintf("%s: its entry names the scanners case %q, which does not exist", where, a.SweepName))
				} else if mod != file {
					out = append(out, fmt.Sprintf("%s: its entry names the scanners case %q, whose module is %s, not this file", where, a.SweepName, mod))
				}
			}
		}
	}
	for i := k; i < len(allowed); i++ {
		out = append(out, fmt.Sprintf("%s: loops.ALLOWED lists %q, which is no longer there: remove the entry", file, allowed[i].Loop))
	}
	return out
}

// CheckScanningLoops loads loops.luau and scanners.luau from repoRoot and checks all covered Luau files.
func CheckScanningLoops(repoRoot string) []string {
	const loopsRel = "z-nile/tests/lib/loops.luau"
	const scannersRel = "z-nile/tests/lib/scanners.luau"
	loopsRaw, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(loopsRel)))
	if err != nil {
		return []string{fmt.Sprintf("scanning-loops: read %s: %v", loopsRel, err)}
	}
	rules, err := ParseLoopsRules(loopsRel, string(loopsRaw))
	if err != nil {
		return []string{fmt.Sprintf("scanning-loops: %v", err)}
	}
	scannersRaw, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(scannersRel)))
	if err != nil {
		return []string{fmt.Sprintf("scanning-loops: read %s: %v", scannersRel, err)}
	}
	sweeps, err := ParseScannersRules(scannersRel, string(scannersRaw))
	if err != nil {
		return []string{fmt.Sprintf("scanning-loops: %v", err)}
	}

	skip := make(map[string]bool, len(rules.Skip)+8)
	for k, v := range rules.Skip {
		if v {
			skip[k] = true
		}
	}
	if reg, err := projects.Load(repoRoot); err != nil {
		if isFile(filepath.Join(repoRoot, "z-nile", "projects.toml")) {
			return []string{fmt.Sprintf("scanning-loops: load z-nile/projects.toml: %v", err)}
		}
	} else {
		for _, p := range reg.Projects {
			skip[p.Root] = true
		}
	}

	var problems []string
	files := make(map[string]string)
	for _, root := range rules.Roots {
		walkLoopsDir(repoRoot, root, skip, files, &problems)
	}

	for path, text := range files {
		problems = append(problems, LoopProblems(path, text, rules.Allowed[path], sweeps)...)
	}
	for path := range rules.Allowed {
		if _, ok := files[path]; !ok {
			problems = append(problems, fmt.Sprintf("loops.ALLOWED lists %s, which is not a covered file: remove its entries", path))
		}
	}
	sort.Strings(problems)
	return problems
}

func walkLoopsDir(repoRoot, dir string, skip map[string]bool, out map[string]string, problems *[]string) {
	abs := filepath.Join(repoRoot, filepath.FromSlash(dir))
	entries, err := os.ReadDir(abs)
	if err != nil {
		if !os.IsNotExist(err) {
			*problems = append(*problems, fmt.Sprintf("scanning-loops: read dir %s: %v", dir, err))
		}
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		rel := dir + "/" + name
		if skip[rel] || name == ".cache" {
			continue
		}
		if entry.IsDir() {
			walkLoopsDir(repoRoot, rel, skip, out, problems)
			continue
		}
		if strings.HasSuffix(name, ".luau") && !strings.HasSuffix(name, ".spec.luau") {
			raw, err := os.ReadFile(filepath.Join(abs, name))
			if err != nil {
				*problems = append(*problems, fmt.Sprintf("scanning-loops: read %s: %v", rel, err))
				continue
			}
			out[rel] = string(raw)
		}
	}
}
