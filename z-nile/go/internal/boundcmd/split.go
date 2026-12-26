package boundcmd

import (
	"regexp"
	"strings"
)

// sub is the 1-based, inclusive slice the original counts in: out of range is clipped, never a panic.
func sub(s string, i, j int) string {
	if i < 1 {
		i = 1
	}
	if j > len(s) {
		j = len(s)
	}
	if i > j {
		return ""
	}
	return s[i-1 : j]
}

// indexFrom is the 1-based position of needle at or after i, or otherwise.
func indexFrom(s, needle string, i, otherwise int) int {
	if i > len(s) {
		return otherwise
	}
	if at := strings.Index(s[i-1:], needle); at >= 0 {
		return i + at
	}
	return otherwise
}

// parts is one shell line taken apart: its simple commands, the sub-commands inside `$(...)` and backticks as text, what
// ended each command and each command's own text, quotes and all.
type parts struct {
	commands [][]string
	cmdInner [][]string
	inArith  []bool
	inner    []string
	ends     []string
	texts    []string
}

// scanArith scans a balanced `(( ... ))` (openLen=2) or `$(( ... ))` (openLen=3) span starting at start.
// It returns (end, true) only when depth drops from 2 to 1 with an immediately following `)` (never swallowing
// nested subshells like `((cmd1); cmd2)` or `$((cmd1); cmd2)`), buffering inner `$(...)` and backtick substitutions
// and committing them via addInner only when ok is true.
func scanArith(text string, start, openLen int, addInner func(string)) (int, bool) {
	n := len(text)
	var pending []string
	bufInner := func(s string) {
		pending = append(pending, s)
	}
	depth, j := 2, start+openLen
	for j <= n && depth > 0 {
		if sub(text, j, j+2) == "$((" {
			if end, ok := scanArith(text, j, 3, bufInner); ok {
				j = end
				continue
			}
			k := closing(text, j)
			bufInner(sub(text, j+2, k-2))
			j = k
			continue
		}
		if sub(text, j, j+1) == "$(" {
			k := closing(text, j)
			bufInner(sub(text, j+2, k-2))
			j = k
			continue
		}
		switch text[j-1] {
		case '`':
			end := indexFrom(text, "`", j+1, n+1)
			bufInner(sub(text, j+1, end-1))
			j = end + 1
			continue
		case '(':
			depth++
		case ')':
			if depth == 2 {
				if j+1 <= n && text[j] == ')' {
					for _, s := range pending {
						addInner(s)
					}
					return j + 2, true
				}
				return start, false
			}
			depth--
		}
		j++
	}
	return start, false
}

// closing is the position after the `)` that closes the `$(` at i, or past the end.
func closing(text string, i int) int {
	depth, j := 1, i+2
	for j <= len(text) && depth > 0 {
		switch text[j-1] {
		case '(':
			depth++
		case ')':
			depth--
		}
		j++
	}
	return j
}

// split splits one shell line into simple commands, quotes removed, and the sub-commands inside it.
func split(text string) parts {
	var p parts
	segStart := 1
	var words []string
	var curInner []string
	var word strings.Builder
	started := false
	forArithDepth := 0
	addInner := func(s string) {
		curInner = append(curInner, s)
	}
	endWord := func() {
		if started {
			words = append(words, word.String())
		}
		word.Reset()
		started = false
	}
	endCommand := func(sep string, at int) {
		endWord()
		if len(words) > 0 {
			p.commands = append(p.commands, words)
			p.cmdInner = append(p.cmdInner, curInner)
			p.inArith = append(p.inArith, forArithDepth > 0)
			p.ends = append(p.ends, sep)
			p.texts = append(p.texts, strings.TrimLeft(sub(text, segStart, at-1), " \t\n\r\v\f"))
		} else if len(curInner) > 0 {
			p.inner = append(p.inner, curInner...)
		}
		words = nil
		curInner = nil
		segStart = at + len(sep)
	}
	i, n := 1, len(text)
	for i <= n {
		c := sub(text, i, i)
		two := sub(text, i, i+1)
		// `2>&1`, `>&2`, `<&3`, `&>log`: a redirection, part of its word, never a separator
		before := ""
		if i > 1 {
			before = sub(text, i-1, i-1)
		}
		redirect := c == "&" && two != "&&" && (before == ">" || before == "<" || sub(text, i+1, i+1) == ">")
		switch {
		case c == "'":
			end := indexFrom(text, "'", i+1, n+1)
			word.WriteString(sub(text, i+1, end-1))
			started = true
			i = end + 1
		case c == `"`:
			started = true
			i++
			for i <= n && sub(text, i, i) != `"` {
				d := sub(text, i, i)
				if d == `\` && i < n {
					word.WriteString(sub(text, i+1, i+1))
					i += 2
				} else if sub(text, i, i+2) == "$((" {
					if j, ok := scanArith(text, i, 3, addInner); ok {
						word.WriteString(sub(text, i, j-1))
						i = j
					} else {
						j := closing(text, i)
						addInner(sub(text, i+2, j-2))
						word.WriteString(sub(text, i, j-1))
						i = j
					}
				} else if sub(text, i, i+1) == "$(" {
					j := closing(text, i)
					addInner(sub(text, i+2, j-2))
					word.WriteString(sub(text, i, j-1))
					i = j
				} else {
					word.WriteString(d)
					i++
				}
			}
			i++
		case c == `\`:
			if sub(text, i+1, i+1) == "\n" {
				i += 2
			} else {
				word.WriteString(sub(text, i+1, i+1))
				started = true
				i += 2
			}
		case sub(text, i, i+2) == "$((":
			if j, ok := scanArith(text, i, 3, addInner); ok {
				word.WriteString(sub(text, i, j-1))
				started = true
				i = j
			} else {
				j := closing(text, i)
				addInner(sub(text, i+2, j-2))
				word.WriteString(sub(text, i, j-1))
				started = true
				i = j
			}
		case two == "((" && !started && (len(words) == 0 || isArithPrefix(words)):
			if j, ok := scanArith(text, i, 2, addInner); ok {
				word.WriteString(sub(text, i, j-1))
				started = true
				i = j
			} else {
				endCommand("(", i)
				i++
			}
		case two == "((" && !started && len(words) > 0 && words[len(words)-1] == "for":
			endCommand("((", i)
			forArithDepth = 2
			i += 2
		case two == "$(":
			j := closing(text, i)
			addInner(sub(text, i+2, j-2))
			word.WriteString(sub(text, i, j-1))
			started = true
			i = j
		case c == "`":
			end := indexFrom(text, "`", i+1, n+1)
			addInner(sub(text, i+1, end-1))
			word.WriteString(sub(text, i, end))
			started = true
			i = end + 1
		case c == "#" && !started:
			i = indexFrom(text, "\n", i, n+1)
		case c == ";" || c == "|" || (c == "&" && !redirect) || c == "\n" || c == "(" || c == ")":
			sep := c
			if two == "&&" || two == "||" || two == "|&" {
				sep = two
			}
			if len(words) == 0 && !started && len(p.ends) > 0 && (sep == "&" || ((p.ends[len(p.ends)-1] == ")" || p.ends[len(p.ends)-1] == "}") && sep != "(" && sep != ")")) {
				p.ends[len(p.ends)-1] = sep // `(cmd)&`, `{ cmd; }&`, and `(cmd)`/`{ cmd }<op> next`: attach the operator after the group
				segStart = i + len(sep)
			} else {
				endCommand(sep, i)
			}
			if forArithDepth > 0 {
				if c == "(" {
					forArithDepth++
				} else if c == ")" {
					forArithDepth--
				}
			}
			i += len(sep)
		case c == " " || c == "\t":
			endWord()
			i++
		case (c == "{" || c == "}") && !started:
			if c == "}" && len(words) == 0 && len(p.ends) > 0 && (p.ends[len(p.ends)-1] == ";" || p.ends[len(p.ends)-1] == "\n") {
				p.ends[len(p.ends)-1] = "}" // POSIX/bash `{ cmd; }` / `{ cmd\n }`: mark group close so the operator after `}` attaches
				segStart = i + 1
			} else {
				endCommand(c, i) // a brace group word: `{ cmd; }` starts a command, the brace is no program
			}
			i++
		default:
			word.WriteString(c)
			started = true
			i++
		}
	}
	endCommand("", n+1)
	return p
}

var assignmentRe = regexp.MustCompile(`^[A-Za-z_][0-9A-Za-z_]*=`)

func isAssignment(w string) bool { return assignmentRe.MatchString(w) }

func basename(path string) string { return path[strings.LastIndexByte(path, '/')+1:] }

func setOf(names ...string) map[string]bool {
	m := make(map[string]bool, len(names))
	for _, n := range names {
		m[n] = true
	}
	return m
}

// prefixes run another command: they and their options are skipped to find the program.
var prefixes = setOf("env", "time", "command", "exec", "sudo", "nice", "xargs", "timeout", "stdbuf")

// valueOpts are the options of the prefix commands that take a value (the value is not the program).
var valueOpts = map[string]map[string]bool{
	"timeout": setOf("-s", "-k", "--signal", "--kill-after"),
	"sudo":    setOf("-u", "-g", "-C", "-h", "-p", "-r", "-t", "-U"),
	"nice":    setOf("-n"),
	"env":     setOf("-u", "-C", "--chdir"),
	"xargs":   setOf("-n", "-I", "-P", "-L", "-d", "-s", "-E"),
	"stdbuf":  setOf("-i", "-o", "-e"),
}

var keywords = setOf("do", "then", "else", "elif", "if", "while", "until", "!")

// isArithPrefix reports whether every word preceding `((` is a shell keyword (excluding `for`, whose header `split` keeps split for `testdata/verdicts.json` and marks via `inArith`).
func isArithPrefix(words []string) bool {
	for _, w := range words {
		if !keywords[w] {
			return false
		}
	}
	return true
}

var (
	durationRe       = regexp.MustCompile(`^[0-9.]+[smhd]?$`)
	leadingRedirect  = regexp.MustCompile(`^[0-9]*[<>]`)
	shellCommandFlag = regexp.MustCompile(`^-[A-Za-z]*c$`)
)

// resolve is the program of a simple command and its arguments, after assignments, keywords and prefix commands. ok is
// false when it starts nothing. loop is the `while` or `until` before it.
func resolve(words []string) (program string, args []string, loop string, ok bool) {
	i := 0
	for i < len(words) {
		w := words[i]
		if isAssignment(w) || keywords[w] {
			if w == "while" || w == "until" {
				loop = w
			}
			i++
			continue
		}
		prefix := basename(w)
		if !prefixes[prefix] || i+1 >= len(words) {
			break
		}
		i++
		// its options and (for env) assignments, and the duration `timeout` takes
		for i < len(words) {
			a := words[i]
			more := i+1 < len(words)
			if prefix == "env" && (a == "-S" || a == "--split-string") && more {
				return "sh", []string{"-c", words[i+1]}, loop, true // `env -S 'cmd args'` runs the string as a command line
			}
			if valueOpts[prefix][a] && more {
				i += 2
				continue
			}
			duration := (prefix == "timeout" || prefix == "nice") && durationRe.MatchString(a)
			if !strings.HasPrefix(a, "-") && !isAssignment(a) && !duration {
				break
			}
			i++
		}
	}
	// a redirection left at the start of a command (`) > log 2>&1`) starts nothing
	if i >= len(words) || leadingRedirect.MatchString(words[i]) {
		return "", nil, loop, false
	}
	return words[i], words[i+1:], loop, true
}

var (
	heredocRe  = regexp.MustCompile(`(?s)^(.*?[^<])<<(-?)\s*(?:'([0-9A-Za-z_]+)'|"([0-9A-Za-z_]+)"|([0-9A-Za-z_]+))`)
	heredocEsc = regexp.MustCompile(`(?s)^(.*?[^<])<<(-?)\s*\\([0-9A-Za-z_]+)`) // `<<\EOF`
	afterRe    = regexp.MustCompile(`(?s)<<-?\s*['"]?[0-9A-Za-z_]+['"]?(.*)$`)
	pipedRe    = regexp.MustCompile(`\|\s*(?:[0-9A-Za-z/]*?/)??([A-Za-z][0-9A-Za-z]*)(?:[^0-9A-Za-z]|$)`)
)

// heredocOf is the text before a `<<` operator of line, whether it strips tabs, and its terminator.
func heredocOf(line string) (before string, dash bool, word string, ok bool) {
	if m := heredocRe.FindStringSubmatch(line); m != nil {
		return m[1], m[2] == "-", m[3] + m[4] + m[5], true
	}
	if m := heredocEsc.FindStringSubmatch(line); m != nil {
		return m[1], m[2] == "-", m[3], true
	}
	return "", false, "", false
}

// WithoutHeredocs is the text with the bodies of here-documents (`<<EOF` ... `EOF`) removed, and the bodies a shell or
// Python reads, which are code. A `<<` counts only as an operator that has its terminator line later, and a body is data
// unless the command that reads it is a shell.
func WithoutHeredocs(text string) (stripped string, shBodies []string, pyBodies []string) {
	lines := strings.Split(text, "\n")
	var out []string
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		out = append(out, line)
		before, dash, word, found := heredocOf(line)
		terminated := -1
		if found && !strings.Contains(before, "((") {
			for j := i + 1; j < len(lines); j++ {
				if lines[j] == word || (dash && strings.TrimLeft(lines[j], "\t") == word) {
					terminated = j
					break
				}
			}
		}
		if terminated < 0 {
			continue
		}
		// the command that owns the here-document: the last simple command before the `<<`, as split reads it
		first := ""
		if segment := split(before).commands; len(segment) > 0 {
			first, _, _, _ = resolve(segment[len(segment)-1])
		}
		piped := ""
		if m := afterRe.FindStringSubmatch(line); m != nil {
			if pm := pipedRe.FindStringSubmatch(m[1]); pm != nil {
				piped = pm[1]
			}
		}
		body := strings.Join(lines[i+1:terminated], "\n")
		if b := basename(first); b == "python" || b == "python3" || piped == "python" || piped == "python3" {
			pyBodies = append(pyBodies, body)
		}
		// a body that a shell reads is code, whether the command names the shell or pipes into it (`cat <<EOF | bash`)
		if shells[basename(first)] || first == "eval" || first == "source" || first == "." || shells[piped] {
			shBodies = append(shBodies, body)
		}
		i = terminated
	}
	return strings.Join(out, "\n"), shBodies, pyBodies
}
