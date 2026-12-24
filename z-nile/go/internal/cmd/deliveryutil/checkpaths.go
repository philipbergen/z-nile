package deliveryutil

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"os"
	pathpkg "path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"znile/internal/cmd/checkdesign"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/frontmatter"
	"znile/internal/projects"
	"znile/internal/store"
)

// CheckLit represents one literal path extracted from a check.sh file.
type CheckLit struct {
	Path string
	Root bool
}

// CheckLintOpts configures pure check.sh linting in LintCheckText.
type CheckLintOpts struct {
	Home         string
	Own          []string
	Present      func(from, path string) bool
	FileLabel    string
	SkipLiterals bool
}

// CheckLintTarget describes an item whose check.sh is linted by LintCheckItem.
type CheckLintTarget struct {
	Dir   string
	ID    string
	Kind  store.Kind
	State store.State
}

const c0394CheckBlob = "741322491128c5b42676e50b6f2b86f9e3b20bd4"

var (
	checkPathPrefixes = []string{
		"src/",
		"tests/",
		"scripts/",
		"z-nile/",
		"pickman/",
		"arcade/",
		"portal/",
		"snake/",
		"invaders/",
		"asteroids/",
		"artillery/",
		"tracker/",
		".tracker/",
		".trackers/",
		".github/",
		".claude/",
	}
	checkPathFiles = map[string]bool{
		"default.project.json": true,
		"lobby.project.json":   true,
		"zn":                   true,
		"AGENTS.md":            true,
		"CLAUDE.md":            true,
		"SETUP.md":             true,
		"rokit.toml":           true,
		"selene.toml":          true,
		"stylua.toml":          true,
		".luaurc":              true,
		".gitignore":           true,
	}
	checkPathFolders = map[string]bool{
		"tracker": true,
		"src":     true,
		"tests":   true,
	}
	checkIntroducers = map[string]bool{
		"then": true, "do": true, "else": true, "if": true, "elif": true,
		"while": true, "until": true, "!": true, "{": true, "}": true,
		"time": true, "xargs": true, "env": true, "command": true, "exec": true,
		"check": true, "nice": true, "nohup": true, "sudo": true,
	}

	cpHerdocRe          = regexp.MustCompile(`^\s*[\\"']?([A-Za-z0-9_.-]+)["']?`)
	cpFuncDefRe         = regexp.MustCompile(`([A-Za-z_][A-Za-z0-9_]*)\s*\(\)\s*\{`)
	cpLoopVarRe         = regexp.MustCompile(`\bfor\s+([A-Za-z_][A-Za-z0-9_]*)\s+in\s+"?\$[@*]`)
	cpPositionalNumRe   = regexp.MustCompile(`^"?\$\{?[0-9@*]`)
	cpPositionalVarRe   = regexp.MustCompile(`^"?\$\{?([A-Za-z_][A-Za-z0-9_]*)`)
	cpEndDoThenElseRe   = regexp.MustCompile(`\b(?:do|then|else)$`)
	cpGlobBeforeRe      = regexp.MustCompile(`\*"?$`)
	cpGlobAfterRe       = regexp.MustCompile(`^"?\*`)
	cpWordRe            = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*`)
	cpCheckDqHeadRe     = regexp.MustCompile(`^(\s*check\s+)("[^"]*")`)
	cpCheckDqMidRe      = regexp.MustCompile(`([\s;&|(]check\s+)("[^"]*")`)
	cpCheckSqHeadRe     = regexp.MustCompile(`^(\s*check\s+)'[^']*'`)
	cpCheckSqMidRe      = regexp.MustCompile(`([\s;&|(]check\s+)'[^']*'`)
	cpWordTokRe         = regexp.MustCompile(`[^\s"'();|&<>` + "`" + `]+`)
	cpAssignPrefixRe    = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)
	cpDashCRe           = regexp.MustCompile(`^-[A-Za-z]*c$`)
	cpDurationRe        = regexp.MustCompile(`^\d+[smhd]?$`)
	cpHashSpaceRe       = regexp.MustCompile(`\s#\s`)
	cpSpacesHashSpaceRe = regexp.MustCompile(`\s+#\s`)
	cpDashFRe           = regexp.MustCompile(`^-[A-Za-z]*f$`)
	cpLeadingCommentRe  = regexp.MustCompile(`^\s*#`)
	cpTrailingBackComma = regexp.MustCompile(`[\\,]+$`)
	cpCdZnRootRe        = regexp.MustCompile(`^\$ZN_ROOT/?(.*)$`)
	cpFuncBraceOpenRe   = regexp.MustCompile(`\)\s*$`)
	cpCaseSemiRe        = regexp.MustCompile(`;;\s*[^;()]*$`)
	cpCaseInRe          = regexp.MustCompile(`\bin\s+[^;()]*$`)
	cpCaseHeadRe        = regexp.MustCompile(`^\s*[^;()]*$`)
	cpTouchedEntryRe    = regexp.MustCompile(`(?m)^- ` + "`([^`]+)`")
	cpRootCdRe1         = regexp.MustCompile(`cd\s+"?\$ZN_ROOT"?(?:\s*[;|&)]|\s*$)`)
	cpRootCdRe2         = regexp.MustCompile(`cd\s+"?\$\{ZN_ROOT\}"?(?:\s*[;|&)]|\s*$)`)
	cpRootCdRe3         = regexp.MustCompile(`cd\s+["']?\$\(\s*git\s+rev-parse\s+--show-toplevel\s*\)["']?(?:\s*[;|&)]|\s*$)`)
	cpEchoProseRe       = regexp.MustCompile(`\b(?:echo|printf)\s+[^;|&<>]*$`)
	cpWriteRedirRe      = regexp.MustCompile(`(?:[12&]?>+>?|>\|)\s*"?$`)
	cpMinusCRe          = regexp.MustCompile(`\bb?a?sh\s+[^;\n]*-c\s+`)
	cpFuncHdrBeforeRe   = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*\s*\($`)
	cpFuncHdrAfterRe    = regexp.MustCompile(`^\s*\)`)
	cpZnFindSubRe1      = regexp.MustCompile(`["']?[^\s;|&()"']*/zn["']?\s+(find|members)\b`)
	cpZnFindSubRe2      = regexp.MustCompile(`(?:^|[;&|(])\s*zn\s+(find|members)\b`)
	cpZnFindSubRe3      = regexp.MustCompile(`["']?[^\s;|&()"']*tracker\.sh["']?\s+(find|members)\b`)
	cpSegAssignRe       = regexp.MustCompile(`^\s*(?:(?:local|export)\s+)?([A-Za-z_][A-Za-z0-9_]*)=(.+)$`)
	cpSegForRe          = regexp.MustCompile(`^\s*for\s+([A-Za-z_][A-Za-z0-9_]*)\s+in\s+(.+)$`)
	cpForDoTailRe       = regexp.MustCompile(`\s+do\s*$`)
	cpZnRootInlineRe    = regexp.MustCompile(`(?:\$ZN_ROOT|\$\{ZN_ROOT\})(?:"/"|/)?"?$`)
	cpZnRootHomePathRe  = regexp.MustCompile(`("\$ZN_ROOT"/|"\$\{ZN_ROOT\}"/|\$ZN_ROOT/|\$\{ZN_ROOT\}/)([^\s;|&<>'` + "`" + `]+)`)
	cpHexWordRe         = regexp.MustCompile(`\b([0-9a-fA-F]+)\b`)
	cpHexColonRe        = regexp.MustCompile(`([0-9a-fA-F]+):`)
	cpVarColonRe        = regexp.MustCompile(`\$\{?([A-Za-z_][A-Za-z0-9_]*)\}?:`)
	cpPosColonRe        = regexp.MustCompile(`\$\{?([0-9]+)\}?:`)
	cpHashCmdRe         = regexp.MustCompile(`git\s+hash-object|\b(?:shasum|sha256sum|sha1sum)\b|openssl\s+dgst`)
	cpGitHashObjRe      = regexp.MustCompile(`git\s+hash-object`)
	cpGitRevParseRe     = regexp.MustCompile(`git\s+rev-parse`)
	cpGitDiffRe         = regexp.MustCompile(`git\s+diff`)
	cpGitMergeBaseRe    = regexp.MustCompile(`git\s+merge-base`)
	cpBaseVarRe         = regexp.MustCompile(`\$(?:base|BASE)\b|\$\{(?:base|BASE)\}`)
	cpBaseColonRe       = regexp.MustCompile(`(?:\$base|\$\{base\}|\$BASE|\$\{BASE\}):`)
	cpCScriptStartRe    = regexp.MustCompile(`\bb?a?sh\s+[^'\n;|&"]*-c\s+'`)
	cpHereAssignRe      = regexp.MustCompile(`^\s*(?:local\s+)?([A-Za-z_][A-Za-z0-9_]*)="?\$(\{HERE\}|HERE)/([^"\s;|&<>'` + "`" + `]+)"?`)
	cpHereRefRe         = regexp.MustCompile(`(\$(?:HERE|\{HERE\})/)([^"\s;|&<>'` + "`" + `]+)`)
	cpSeqAssignRe       = regexp.MustCompile(`^\s*(?:local\s+)?([A-Za-z_][A-Za-z0-9_]*)=(.+)$`)
	cpSimpleVarRe       = regexp.MustCompile(`^\$(?:\{([A-Za-z_][A-Za-z0-9_]*)\}|([A-Za-z_][A-Za-z0-9_]*))$`)
	cpItemIDFromLabelRe = regexp.MustCompile(`/([fdcR]\d{4})/check\.sh$`)
	cpFolderIDRe        = regexp.MustCompile(`/([fdcR]\d{4})/(experiments|proofs)`)
	cpExpRefRe          = regexp.MustCompile(`([^"\s;|&<>'` + "`" + `(]*)(experiments/[^"\s;|&<>'` + "`" + `)]+)`)
	cpProofRefRe        = regexp.MustCompile(`([^"\s;|&<>'` + "`" + `(]*)(proofs/[^"\s;|&<>'` + "`" + `)]+)`)
)

// RepoPath resolves path written in a check.sh from home ("." for checkout root), folding "." and "..".
// Returns ("", false) when path climbs above the checkout root.
func RepoPath(home, path string) (string, bool) {
	full := path
	if home != "." && home != "" {
		full = home + "/" + path
	}
	parts := make([]string, 0)
	for _, seg := range strings.Split(full, "/") {
		if seg == "" || seg == "." {
			continue
		}
		if seg == ".." {
			if len(parts) == 0 {
				return "", false
			}
			parts = parts[:len(parts)-1]
			continue
		}
		parts = append(parts, seg)
	}
	return strings.Join(parts, "/"), true
}

// Owned resolves a document's Touched modules entries to repository-relative paths using the document's convention.
func Owned(home string, entries, homes []string) []string {
	homeSet := make(map[string]bool, len(homes))
	for _, h := range homes {
		homeSet[h] = true
	}
	fromTop := false
	for _, e := range entries {
		clean := strings.TrimPrefix(e, "./")
		first := clean
		if slash := strings.IndexByte(clean, '/'); slash >= 0 {
			first = clean[:slash]
		}
		if first != "" && homeSet[first] {
			fromTop = true
		}
	}
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		base := home
		if fromTop {
			base = "."
		}
		if reading, ok := RepoPath(base, e); ok {
			out = append(out, reading)
		}
	}
	return out
}

type cpQuoting struct {
	ctx     []int
	dq      []bool
	comment []bool
}

func cpScanQuoting(text string) cpQuoting {
	n := len(text)
	ctx := make([]int, n)
	dq := make([]bool, n)
	comment := make([]bool, n)
	cur, count := 0, 0
	inDq, saved := false, false
	type level struct {
		saved bool
		depth int
	}
	var levels []level
	type heredoc struct {
		word string
		dash bool
	}
	var pending []heredoc
	mark := func(from, to int) {
		if to >= n {
			to = n - 1
		}
		for k := from; k <= to; k++ {
			ctx[k] = cur
			dq[k] = inDq
		}
	}
	i := 0
	for i < n {
		c := text[i]
		ctx[i] = cur
		dq[i] = inDq
		if c == '\n' && len(pending) > 0 {
			j := i + 1
			for _, h := range pending {
				for j < n {
					nl := strings.IndexByte(text[j:], '\n')
					e := n
					if nl >= 0 {
						e = j + nl
					}
					body := text[j:e]
					mark(j, e)
					j = e + 1
					cmp := body
					if h.dash {
						cmp = strings.TrimLeft(body, "\t")
					}
					if cmp == h.word {
						break
					}
				}
			}
			pending = nil
			i = j
			continue
		}
		if c == '#' && cur == 0 && !inDq && (i == 0 || isCommentBoundary(text[i-1])) {
			for i < n && text[i] != '\n' {
				ctx[i] = cur
				dq[i] = inDq
				comment[i] = true
				i++
			}
			continue
		}
		if c == '\\' && i+1 < n && !(cur != 0 && text[i+1] == '\'') {
			mark(i+1, i+1)
			i += 2
			continue
		}
		if c == '$' && i+1 < n && text[i+1] == '\'' && cur == 0 && !inDq {
			k := i + 2
			for k < n && text[k] != '\'' {
				if text[k] == '\\' {
					k += 2
				} else {
					k++
				}
			}
			mark(i, k)
			i = k + 1
			continue
		}
		if c == '$' && i+1 < n && text[i+1] == '(' {
			levels = append(levels, level{saved: inDq, depth: 0})
			inDq = false
			mark(i+1, i+1)
			i += 2
			continue
		}
		if c == '(' && len(levels) > 0 && !inDq {
			levels[len(levels)-1].depth++
		} else if c == ')' && len(levels) > 0 && !inDq {
			if levels[len(levels)-1].depth == 0 {
				top := levels[len(levels)-1]
				levels = levels[:len(levels)-1]
				i++
				inDq = top.saved
				continue
			}
			levels[len(levels)-1].depth--
		} else if c == '<' && i+1 < n && text[i+1] == '<' && (i+2 >= n || text[i+2] != '<') && (i == 0 || text[i-1] != '<') && cur == 0 && !inDq {
			j := i + 2
			dash := j < n && text[j] == '-'
			if dash {
				j++
			}
			if m := cpHerdocRe.FindStringSubmatchIndex(text[j:]); m != nil {
				word := text[j+m[2] : j+m[3]]
				e := j + m[1] - 1
				pending = append(pending, heredoc{word: word, dash: dash})
				mark(i+1, e)
				i = e + 1
				continue
			}
		} else if c == '\'' && cur == 0 && !inDq {
			count++
			cur = count
			saved = inDq
			inDq = false
		} else if c == '\'' && cur != 0 {
			skip := 0
			if i+1 < n && text[i+1] == '"' {
				if closeIdx := strings.IndexByte(text[i+2:], '"'); closeIdx >= 0 {
					closePos := i + 2 + closeIdx
					if closePos+1 < n && text[closePos+1] == '\'' {
						skip = closePos + 1 - i
					}
				}
			} else if i+3 < n && text[i+1:i+4] == `\''` {
				skip = 3
			}
			if skip > 0 {
				mark(i+1, i+skip)
				i += skip + 1
				continue
			}
			cur = 0
			inDq = saved
		} else if c == '"' {
			inDq = !inDq
		}
		i++
	}
	return cpQuoting{ctx: ctx, dq: dq, comment: comment}
}

func isCommentBoundary(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == ';' || b == '|' || b == '&' || b == '('
}

func cpKeywordAt(text string, q cpQuoting, pos, ctxWanted int) bool {
	if pos < 0 || pos >= len(text) {
		return false
	}
	if q.ctx[pos] != ctxWanted || q.dq[pos] || q.comment[pos] {
		return false
	}
	k := pos - 1
	for k >= 0 && (text[k] == ' ' || text[k] == '\t') {
		k--
	}
	if k < 0 {
		return true
	}
	switch text[k] {
	case ';', '&', '|', '(', ')', '{', '\n':
		return true
	}
	return cpEndDoThenElseRe.MatchString(text[:k+1])
}

func cpPositional(token string, loopVars map[string]bool) bool {
	if cpPositionalNumRe.MatchString(token) {
		return true
	}
	if m := cpPositionalVarRe.FindStringSubmatch(token); m != nil {
		return loopVars[m[1]]
	}
	return false
}

func cpSearchHelpers(text string, q cpQuoting) map[string]bool {
	bodies := make(map[string]string)
	bodyAt := make(map[string]int)
	for _, m := range cpFuncDefRe.FindAllStringSubmatchIndex(text, -1) {
		name := text[m[2]:m[3]]
		open := strings.IndexByte(text[m[0]:], '{')
		if open < 0 {
			continue
		}
		open += m[0]
		depth, k := 0, open
		for k < len(text) {
			if text[k] == '{' {
				depth++
			} else if text[k] == '}' {
				depth--
				if depth == 0 {
					break
				}
			}
			k++
		}
		if k > open {
			bodies[name] = text[open+1 : k]
			bodyAt[name] = open
		}
	}
	found := make(map[string]bool)
	changed := true
	for changed {
		changed = false
		for name, body := range bodies {
			if found[name] {
				continue
			}
			loopVars := make(map[string]bool)
			for _, lm := range cpLoopVarRe.FindAllStringSubmatch(body, -1) {
				loopVars[lm[1]] = true
			}
			hit := false
			for _, cmd := range []string{"grep", "egrep", "rg"} {
				re := regexp.MustCompile(`\b` + cmd + `\b([^;|&)\n]*)`)
				for _, cm := range re.FindAllStringSubmatchIndex(body, -1) {
					abs2 := bodyAt[name] + 1 + cm[0]
					if abs2 < len(text) && (q.ctx[abs2] != q.ctx[bodyAt[name]] || q.dq[abs2] || q.comment[abs2]) {
						continue
					}
					tail := body[cm[2]:cm[3]]
					last, patternTaken := "", false
					for _, tok := range strings.Fields(tail) {
						if strings.HasPrefix(tok, "-") && tok != "--" {
							last = tok
						} else if last == "-e" || last == "--regexp" || !patternTaken {
							if tok != "--" {
								hit = hit || cpPositional(tok, loopVars)
								patternTaken = true
							}
							last = ""
						}
					}
				}
			}
			if !hit {
				for other := range found {
					if other == name {
						continue
					}
					re := regexp.MustCompile(`\b` + regexp.QuoteMeta(other) + `\b([^;|&)\n]*)`)
					for _, cm := range re.FindAllStringSubmatchIndex(body, -1) {
						abs2 := bodyAt[name] + 1 + cm[0]
						if abs2 < len(text) && (q.ctx[abs2] != q.ctx[bodyAt[name]] || q.dq[abs2] || q.comment[abs2]) {
							continue
						}
						for _, tok := range strings.Fields(body[cm[2]:cm[3]]) {
							hit = hit || cpPositional(tok, loopVars)
						}
					}
				}
			}
			if hit {
				found[name] = true
				changed = true
			}
		}
	}
	return found
}

func cpMatchedUse(body string, at, length int) bool {
	before := body[:at]
	after := body[at+length:]
	if cpGlobBeforeRe.MatchString(before) && cpGlobAfterRe.MatchString(after) {
		return true
	}
	from := 0
	for i := 0; i < len(before); i++ {
		switch before[i] {
		case ';', '|', '&', '(', ')', '{', '\n':
			from = i + 1
		}
	}
	seg := before[from:]
	words := make([]string, 0)
	cur := strings.Builder{}
	for i := 0; i < len(seg); i++ {
		c := seg[i]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '"' || c == '\'' {
			if cur.Len() > 0 {
				words = append(words, cur.String())
				cur.Reset()
			}
		} else {
			cur.WriteByte(c)
		}
	}
	if cur.Len() > 0 {
		words = append(words, cur.String())
	}
	for len(words) > 0 && (checkIntroducers[words[0]] || words[0] == "&&" || words[0] == "||") {
		words = words[1:]
	}
	if len(words) == 0 {
		return false
	}
	head := words[0]
	switch head {
	case "echo":
		args := 1
		for _, w := range words[1:] {
			if !strings.HasPrefix(w, "-") {
				args++
			}
		}
		restEnd := strings.IndexAny(after, ";|&)\n")
		rest := after
		if restEnd >= 0 {
			rest = after[:restEnd]
		}
		cur.Reset()
		for i := 0; i < len(rest); i++ {
			c := rest[i]
			if c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '"' || c == '\'' {
				if cur.Len() > 0 {
					if !strings.HasPrefix(cur.String(), "-") {
						args++
					}
					cur.Reset()
				}
			} else {
				cur.WriteByte(c)
			}
		}
		if cur.Len() > 0 && !strings.HasPrefix(cur.String(), "-") {
			args++
		}
		return args >= 2
	case "printf":
		idx := strings.Index(seg, "printf")
		if idx < 0 {
			return false
		}
		segment := strings.TrimLeft(seg[idx+len("printf"):], " \t")
		for strings.HasPrefix(segment, "-") {
			sp := strings.IndexAny(segment, " \t")
			if sp < 0 {
				segment = ""
				break
			}
			segment = strings.TrimLeft(segment[sp:], " \t")
		}
		if segment == "" {
			return true
		}
		if segment[0] == '"' || segment[0] == '\'' {
			return strings.IndexByte(segment[1:], segment[0]) < 0
		}
		return !strings.ContainsAny(segment, " \t\n\r")
	case "grep", "egrep", "rg":
		operands, given := 0, false
		last := ""
		for _, w := range words[1:] {
			if last == "-e" || last == "--regexp" {
				given = true
			} else if !strings.HasPrefix(w, "-") {
				operands++
			}
			last = w
		}
		if last == "-e" || last == "--regexp" {
			return true
		}
		if last == "--file" || cpDashFRe.MatchString(last) {
			return false
		}
		return operands == 0 && !given
	}
	return false
}

func cpTextOnlyLoop(text string, q cpQuoting, pos int, name string) bool {
	depth := 0
	bodyEnd := len(text)
	forCtx := q.ctx[pos]
	for _, m := range cpWordRe.FindAllStringIndex(text[pos:], -1) {
		abs := pos + m[0]
		word := text[abs : pos+m[1]]
		if cpKeywordAt(text, q, abs, forCtx) {
			if word == "for" || word == "while" || word == "until" {
				depth++
			} else if word == "done" {
				depth--
				if depth == 0 {
					bodyEnd = abs
					break
				}
			}
		}
	}
	body := text[pos:bodyEnd]
	uses := 0
	for _, form := range []string{"${" + name + "}", "$" + name} {
		from := 0
		for {
			idx := strings.Index(body[from:], form)
			if idx < 0 {
				break
			}
			a := from + idx
			uses++
			if !cpMatchedUse(body, a, len(form)) {
				return false
			}
			from = a + len(form)
		}
	}
	return uses > 0
}

func cpSubstituted(line string, first int) bool {
	return first >= 2 && line[first-2:first] == "$("
}

// CheckLiterals extracts all literal paths referenced by a check.sh file.
func CheckLiterals(text string) []CheckLit {
	out := make([]CheckLit, 0)
	q := cpScanQuoting(text)
	helpers := cpSearchHelpers(text, q)
	type frame struct {
		root bool
		dir  string
	}
	stacks := map[int][]frame{0: {{root: false, dir: ""}}}
	stackOf := func(ctxNow int) []frame {
		st, ok := stacks[ctxNow]
		if !ok {
			parent := stacks[0][len(stacks[0])-1]
			st = []frame{{root: parent.root, dir: parent.dir}}
			stacks[ctxNow] = st
		}
		return st
	}
	type funcGroup struct {
		isFunc bool
		ctx    int
		saved  frame
	}
	var funcs []funcGroup
	caseDepth := 0
	call := ""
	callCtx, callDq := 0, false
	listEnd := 0
	continued := false
	offset := 0

	lines := strings.Split(text, "\n")
	for _, rawLine := range lines {
		base := offset
		offset += len(rawLine) + 1
		wasContinued := continued
		continued = strings.HasSuffix(rawLine, "\\")

		full := rawLine
		parenCut := len(full)
		for k := 0; k < len(full); k++ {
			if base+k < len(q.comment) && q.comment[base+k] {
				parenCut = k
				break
			}
		}
		hashIdx := -1
		if hm := cpHashSpaceRe.FindStringIndex(full); hm != nil {
			hashIdx = hm[0]
		}
		if hashIdx >= 0 && hashIdx < parenCut && base+hashIdx < len(q.ctx) && q.ctx[base+hashIdx] != 0 && !q.dq[base+hashIdx] {
			parenCut = hashIdx
		}
		wordCut := parenCut
		if hashIdx >= 0 && hashIdx < wordCut {
			wordCut = hashIdx
		}
		if cpLeadingCommentRe.MatchString(full) {
			wordCut, parenCut = 0, 0
		}
		plain := full[:parenCut]
		line := full[:wordCut]

		replaceLabel := func(re *regexp.Regexp, s string) string {
			return re.ReplaceAllStringFunc(s, func(m string) string {
				sm := re.FindStringSubmatch(m)
				return sm[1] + strings.Repeat(" ", len(sm[2]))
			})
		}
		line = replaceLabel(cpCheckDqHeadRe, line)
		line = replaceLabel(cpCheckDqMidRe, line)

		words := make([]string, 0)
		raws := make([]string, 0)
		starts := make([]int, 0)
		ends := make([]int, 0)
		sep := make([]bool, 0)
		at := 0
		for at < len(line) {
			loc := cpWordTokRe.FindStringIndex(line[at:])
			if loc == nil {
				break
			}
			s := at + loc[0]
			e := at + loc[1]
			gap := line[at:s]
			broken := strings.ContainsAny(gap, ";|&()`")
			if len(words) == 0 {
				sep = append(sep, !wasContinued || broken)
			} else {
				sep = append(sep, broken)
			}
			at = e
			starts = append(starts, s)
			ends = append(ends, e)
			w := line[s:e]
			raws = append(raws, w)
			word := cpTrailingBackComma.ReplaceAllString(w, "")
			if am := cpAssignPrefixRe.FindString(word); am != "" && len(word) > len(am) {
				word = word[len(am):]
			}
			if dollar := strings.IndexByte(word, '$'); dollar > 0 {
				prefix := word[:dollar]
				if slash := strings.LastIndexByte(prefix, '/'); slash > 0 {
					word = prefix[:slash] + "/"
				}
			}
			words = append(words, word)
		}

		pattern := make(map[int]bool)
		message := make(map[int]bool)
		commandAt := make([]bool, len(words))
		caseStart := caseDepth
		caseAt := make([]int, len(words))

		ticks := make([]int, 0)
		for ti := 0; ti+1 < len(line); ti++ {
			if line[ti] == '\\' && line[ti+1] == '`' {
				ticks = append(ticks, ti)
			}
		}
		for k := 0; k+1 < len(ticks); k += 2 {
			if base+ticks[k] < len(q.dq) && q.dq[base+ticks[k]] {
				for i := range words {
					if starts[i] > ticks[k] && starts[i] < ticks[k+1] {
						pattern[i] = true
					}
				}
			}
		}

		for i, w := range words {
			s := starts[i]
			abs := base + s
			prev := ""
			prevRaw := ""
			if i > 0 {
				prev = words[i-1]
				prevRaw = raws[i-1]
			}
			prev2 := ""
			if i > 1 {
				prev2 = words[i-2]
			}
			assignment := cpAssignPrefixRe.MatchString(prevRaw)
			command := sep[i] ||
				(prev != "" && (checkIntroducers[prev] || cpDashCRe.MatchString(prev))) ||
				(assignment && i > 0 && commandAt[i-1]) ||
				(prev != "" && cpDurationRe.MatchString(prev) && prev2 == "timeout")
			commandAt[i] = command
			curCtx := 0
			curDq := false
			if abs < len(q.ctx) {
				curCtx = q.ctx[abs]
				curDq = q.dq[abs]
			}
			if call != "" && (sep[i] || (curCtx != callCtx && curCtx == 0)) {
				call = ""
			}
			if call != "" && (curDq != callDq || curCtx != callCtx) {
				pattern[i] = true
			}
			if command && call == "" && helpers[w] {
				call, callCtx, callDq = w, curCtx, curDq
			}
			unquoted := s == 0 || (line[s-1] != '"' && line[s-1] != '\'')
			if (command || unquoted) && (w == "grep" || w == "egrep" || w == "rg") {
				j, named := i+1, false
				for j < len(words) && strings.HasPrefix(words[j], "-") && words[j] != "--" {
					if words[j] == "-e" || words[j] == "--regexp" {
						if j+1 < len(words) {
							pattern[j+1] = true
							named = true
						}
						j += 2
					} else {
						j++
					}
				}
				if j < len(words) && words[j] == "--" {
					j++
				}
				if !named && j < len(words) {
					pattern[j] = true
				}
			} else if command && (w == "echo" || w == "printf") {
				j := i + 1
				for j < len(words) && strings.HasPrefix(words[j], "-") {
					j++
				}
				if j < len(words) {
					pattern[j] = true
					message[j] = true
				}
			} else if command && w == "for" && i+2 < len(words) && words[i+2] == "in" {
				if abs < len(text) && cpTextOnlyLoop(text, q, abs, words[i+1]) {
					tail := text[abs:]
					sepIdx := strings.IndexAny(tail, ";\n")
					if sepIdx < 0 {
						listEnd = len(text)
					} else {
						listEnd = abs + sepIdx + 1
					}
				}
			} else if command && w == "case" {
				caseDepth++
			} else if command && w == "esac" {
				caseDepth--
			}
			caseAt[i] = caseDepth
		}

		for i := range words {
			if !pattern[i] {
				continue
			}
			s := starts[i]
			if s > 0 && (line[s-1] == '"' || line[s-1] == '\'') {
				qc := line[s-1]
				closePos := len(line)
				if idx := strings.IndexByte(line[s:], qc); idx >= 0 {
					closePos = s + idx
				}
				if message[i] {
					if idx := strings.Index(line[s:], "$("); idx >= 0 && s+idx < closePos {
						closePos = s + idx
					}
					if idx := strings.IndexByte(line[s:], '`'); idx >= 0 && s+idx < closePos {
						closePos = s + idx
					}
				}
				for j := i; j < len(words); j++ {
					if starts[j] < closePos {
						pattern[j] = true
					}
				}
			}
		}

		for i := range words {
			before := ""
			if i > 0 {
				before = words[i-1]
			}
			if pattern[i] && (before == "echo" || before == "printf") {
				s := starts[i]
				quoted := s > 0 && (line[s-1] == '"' || line[s-1] == '\'')
				closePos := ends[i]
				if quoted {
					qc := line[s-1]
					if idx := strings.IndexByte(line[s:], qc); idx >= 0 {
						closePos = s + idx
					} else {
						closePos = len(line)
					}
				}
				cnt := 0
				for j := i; j < len(words); j++ {
					if starts[j] < closePos {
						cnt++
					}
				}
				if cnt == 1 && (!quoted || (ends[i] < len(line) && line[ends[i]] == line[s-1])) {
					delete(pattern, i)
				}
			}
		}

		nextParen := 0
		parens := make([]int, 0)
		for k := 0; k < len(plain); k++ {
			if plain[k] == '(' || plain[k] == ')' {
				parens = append(parens, k)
			}
		}
		applyParens := func(upto int) {
			for nextParen < len(parens) && parens[nextParen] < upto {
				k := parens[nextParen]
				nextParen++
				if base+k < len(q.dq) && !q.dq[base+k] {
					c := q.ctx[base+k]
					st := stackOf(c)
					if plain[k] == '(' {
						top := st[len(st)-1]
						st = append(st, frame{root: top.root, dir: top.dir})
						stacks[c] = st
					} else {
						prefix := plain[:k]
						open := caseStart
						for w2 := range words {
							if starts[w2] < k {
								open = caseAt[w2]
							}
						}
						isPattern := open > 0 && (cpCaseSemiRe.MatchString(prefix) || cpCaseInRe.MatchString(prefix) || cpCaseHeadRe.MatchString(prefix))
						if !isPattern && len(st) > 1 {
							st = st[:len(st)-1]
							stacks[c] = st
						}
					}
				}
			}
		}

		dir := ""
		finding := false
		for i, w := range words {
			s := starts[i]
			abs := base + s
			applyParens(s)
			curCtx := 0
			if abs < len(q.ctx) {
				curCtx = q.ctx[abs]
			}
			st := stackOf(curCtx)
			if w == "{" {
				isFunc := cpFuncBraceOpenRe.MatchString(line[:s])
				top := st[len(st)-1]
				funcs = append(funcs, funcGroup{isFunc: isFunc, ctx: curCtx, saved: frame{root: top.root, dir: top.dir}})
			} else if w == "}" {
				if len(funcs) > 0 {
					grp := funcs[len(funcs)-1]
					funcs = funcs[:len(funcs)-1]
					if grp.isFunc {
						st[len(st)-1] = grp.saved
						stacks[curCtx] = st
					}
				}
			}
			if pattern[i] || abs < listEnd {
				continue
			}
			if w == "find" {
				finding = true
				continue
			} else if strings.HasPrefix(w, "-") {
				finding = false
			}
			if i > 0 && words[i-1] == "cd" {
				cdInDq := base+starts[i-1] < len(q.dq) && q.dq[base+starts[i-1]]
				sub := ""
				hasSub := false
				if m := cpCdZnRootRe.FindStringSubmatch(w); m != nil {
					sub = m[1]
					hasSub = true
				} else if w == "$" && i+3 < len(words) && words[i+1] == "git" && words[i+2] == "rev-parse" && words[i+3] == "--show-toplevel" {
					sub = ""
					hasSub = true
				}
				afterEnd := ""
				if ends[i] < len(line) {
					lim := ends[i] + 2
					if lim > len(line) {
						lim = len(line)
					}
					afterEnd = line[ends[i]:lim]
				}
				if hasSub && (strings.Contains(sub, "$") || strings.HasPrefix(afterEnd, "/") || strings.HasPrefix(afterEnd, `"/`)) {
					continue
				}
				if w == "$" && hasSub && sub == "" && i+3 < len(words) {
					tail3 := ""
					if ends[i+3] < len(line) {
						lim := ends[i+3] + 4
						if lim > len(line) {
							lim = len(line)
						}
						tail3 = line[ends[i+3]:lim]
					}
					if strings.HasPrefix(tail3, ")/") || strings.HasPrefix(tail3, `)"/`) {
						continue
					}
				}
				if hasSub && !cdInDq {
					d := ""
					if sub != "" {
						d = sub + "/"
					}
					st[len(st)-1] = frame{root: true, dir: d}
					stacks[curCtx] = st
					continue
				} else if hasSub {
					continue
				} else if !strings.Contains(w, "$") {
					if st[len(st)-1].root && !cdInDq {
						st[len(st)-1].dir += w + "/"
						stacks[curCtx] = st
					} else {
						dir = w + "/"
					}
					continue
				}
			}

			isStringTest := i > 0 && (words[i-1] == "-n" || words[i-1] == "-z")
			testCmd := ""
			if i >= 2 && words[i-2] == "!" {
				if i >= 3 {
					testCmd = words[i-3]
				}
			} else if i >= 2 {
				testCmd = words[i-2]
			}
			isTestCmd := testCmd == "test" || testCmd == "[[" || testCmd == "["
			skippedTest := isTestCmd && (isStringTest || (i >= 2 && words[i-2] == "!" && (words[i-1] == "-f" || words[i-1] == "-e")))

			foundPath := ""
			if !skippedTest && !strings.Contains(w, "$") && !strings.HasPrefix(w, "/") && !strings.HasPrefix(w, "-") {
				if i >= 2 && words[i-2] == "lune" && words[i-1] == "run" && strings.Contains(w, "/") {
					if strings.HasSuffix(w, ".luau") {
						foundPath = w
					} else {
						foundPath = w + ".luau"
					}
				} else if (checkPathFiles[w] && (cpSubstituted(line, s) || !(strings.Count(line[:s], `"`)%2 == 1 || (s > 0 && (line[s-1] == '"' || line[s-1] == '\''))))) || (finding && checkPathFolders[w]) {
					foundPath = w
				} else {
					for _, p := range checkPathPrefixes {
						if strings.HasPrefix(w, p) && len(w) > len(p) {
							foundPath = w
						}
					}
				}
			}
			if foundPath != "" {
				fr := st[len(st)-1]
				if fr.root {
					out = append(out, CheckLit{Path: fr.dir + foundPath, Root: true})
				} else {
					out = append(out, CheckLit{Path: dir + foundPath, Root: false})
				}
			}
		}
		applyParens(len(plain) + 2)
	}
	return out
}

func cpPresent(base, home, path string) bool {
	rel := path
	if home != "." && home != "" {
		rel = home + "/" + path
	}
	full := filepath.Join(base, filepath.FromSlash(rel))
	if !strings.Contains(full, "*") {
		return guardutil.IsFile(full) || guardutil.IsDir(full)
	}
	dir := filepath.Dir(full)
	pat := filepath.Base(full)
	if strings.Contains(dir, "*") || !guardutil.IsDir(dir) {
		return false
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	reStr := "^" + strings.ReplaceAll(regexp.QuoteMeta(pat), `\*`, ".*") + "$"
	re, err := regexp.Compile(reStr)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if re.MatchString(e.Name()) {
			return true
		}
	}
	return false
}

func cpTouchedText(text string) []string {
	idx := strings.Index(text, "\n### Touched modules\n")
	if idx < 0 {
		return nil
	}
	rest := text[idx+len("\n### Touched modules\n"):]
	if end := strings.Index(rest, "\n#"); end >= 0 {
		rest = rest[:end]
	}
	out := make([]string, 0)
	for _, m := range cpTouchedEntryRe.FindAllStringSubmatch(rest, -1) {
		out = append(out, strings.TrimRight(m[1], "/"))
	}
	return out
}

func cpTouched(docPath string) []string {
	raw, err := os.ReadFile(docPath)
	if err != nil {
		return nil
	}
	return cpTouchedText(string(raw))
}

func cpPresentInPaths(pathSet, dirs map[string]bool, allPaths []string, home, path string) bool {
	rel, ok := RepoPath(home, path)
	if !ok {
		return false
	}
	if rel == "" {
		return dirs["."]
	}
	if !strings.Contains(rel, "*") {
		return pathSet[rel] || dirs[rel]
	}
	dir := pathpkg.Dir(rel)
	pat := pathpkg.Base(rel)
	if strings.Contains(dir, "*") || !dirs[dir] {
		return false
	}
	reStr := "^" + strings.ReplaceAll(regexp.QuoteMeta(pat), `\*`, ".*") + "$"
	re, err := regexp.Compile(reStr)
	if err != nil {
		return false
	}
	for _, p := range allPaths {
		if pathpkg.Dir(p) == dir && re.MatchString(pathpkg.Base(p)) {
			return true
		}
	}
	for d := range dirs {
		if d != "." && pathpkg.Dir(d) == dir && re.MatchString(pathpkg.Base(d)) {
			return true
		}
	}
	return false
}

func cpUnder(path string, own []string) bool {
	for _, o := range own {
		if path == o || strings.HasPrefix(path, o+"/") || strings.HasPrefix(o, path+"/") {
			return true
		}
	}
	return false
}

func cpIsRootCdCmd(s string) bool {
	return cpRootCdRe1.MatchString(s) || cpRootCdRe2.MatchString(s) || cpRootCdRe3.MatchString(s)
}

func cpStripCommentsAndLabels(text string) []string {
	q := cpScanQuoting(text)
	lines := strings.Split(text, "\n")
	out := make([]string, 0, len(lines))
	offset := 0
	for _, line := range lines {
		base := offset
		offset += len(line) + 1
		if cpLeadingCommentRe.MatchString(line) {
			out = append(out, "")
			continue
		}
		cut := len(line)
		for k := 0; k < len(line); k++ {
			if base+k < len(q.comment) && q.comment[base+k] {
				cut = k
				break
			}
		}
		s := line[:cut]
		s = cpCheckDqHeadRe.ReplaceAllString(s, "${1} ")
		s = cpCheckDqMidRe.ReplaceAllString(s, "${1} ")
		s = cpCheckSqHeadRe.ReplaceAllString(s, "${1} ")
		s = cpCheckSqMidRe.ReplaceAllString(s, "${1} ")
		if hm := cpSpacesHashSpaceRe.FindStringIndex(s); hm != nil {
			if base+hm[0] >= len(q.dq) || !q.dq[base+hm[0]] {
				s = s[:hm[0]]
			}
		}
		out = append(out, s)
	}
	return out
}

func cpJoinLogicalLines(rawLines []string, joinSq, joinCmdSub bool) []string {
	out := make([]string, 0, len(rawLines))
	carry := ""
	inSq := false
	cmdSubDepth := 0
	for _, raw := range rawLines {
		line := raw
		continued := strings.HasSuffix(line, "\\")
		if continued {
			line = line[:len(line)-1]
		}
		joined := line
		if carry != "" {
			joined = carry + line
		}
		inDq := false
		for i := 0; i < len(line); i++ {
			c := line[i]
			if !inSq && c == '\\' && i+1 < len(line) {
				i++
				continue
			}
			if !inSq && c == '"' {
				inDq = !inDq
			} else if !inDq && c == '\'' {
				if inSq {
					if i+3 < len(line) && line[i+1:i+4] == `\''` {
						i += 3
						continue
					}
					if i+1 < len(line) && line[i+1] == '"' {
						if closeIdx := strings.IndexByte(line[i+2:], '"'); closeIdx >= 0 {
							closePos := i + 2 + closeIdx
							if closePos+1 < len(line) && line[closePos+1] == '\'' {
								i = closePos + 1
								continue
							}
						}
					}
					inSq = false
				} else {
					inSq = true
				}
			} else if c == '$' && i+1 < len(line) && line[i+1] == '(' {
				cmdSubDepth++
				i++
				continue
			} else if c == '(' && cmdSubDepth > 0 && !inDq && !inSq {
				cmdSubDepth++
			} else if c == ')' && cmdSubDepth > 0 && !inDq && !inSq {
				cmdSubDepth--
			}
		}
		if continued {
			carry = joined + " "
		} else if (joinSq && inSq) || (joinCmdSub && cmdSubDepth > 0) {
			carry = joined + " ; "
		} else {
			out = append(out, joined)
			carry = ""
		}
	}
	if carry != "" {
		out = append(out, carry)
	}
	return out
}

type cpCmdSub struct {
	s    int
	e    int
	body string
}

func cpFindCmdSubs(line string) []cpCmdSub {
	out := make([]cpCmdSub, 0)
	i := 0
	for i < len(line) {
		idx := strings.Index(line[i:], "$(")
		if idx < 0 {
			break
		}
		open := i + idx
		depth, j := 1, open+2
		for j < len(line) && depth > 0 {
			if line[j] == '(' {
				depth++
			} else if line[j] == ')' {
				depth--
			}
			j++
		}
		if depth == 0 {
			out = append(out, cpCmdSub{s: open, e: j, body: line[open+2 : j-1]})
			i = open + 2
		} else {
			break
		}
	}
	return out
}

func cpZnFindSubcmd(body string) string {
	trimmed := strings.TrimSpace(body)
	if strings.HasPrefix(trimmed, "echo ") || strings.HasPrefix(trimmed, "printf ") {
		return ""
	}
	for _, re := range []*regexp.Regexp{cpZnFindSubRe1, cpZnFindSubRe2, cpZnFindSubRe3} {
		if m := re.FindStringSubmatch(body); m != nil {
			return m[1]
		}
	}
	return ""
}

type cpScopedSeg struct {
	text   string
	ctx    int
	depth  int
	inC    bool
	rootCd bool
}

func cpSplitCommandsWithScopes(text string) []cpScopedSeg {
	q := cpScanQuoting(text)
	out := make([]cpScopedSeg, 0)
	n := len(text)
	segStart := 0
	depthByCtx := map[int]int{0: 0}
	inFuncHeader := false
	cmdSubDepth := 0
	flush := func(segEnd, ctxNow int) {
		if segEnd >= segStart {
			seg := text[segStart:segEnd]
			isMinusC := cpMinusCRe.MatchString(seg)
			out = append(out, cpScopedSeg{
				text:   seg,
				ctx:    ctxNow,
				depth:  depthByCtx[ctxNow],
				inC:    isMinusC,
				rootCd: !isMinusC && cpIsRootCdCmd(seg),
			})
		}
	}
	for i := 0; i < n; i++ {
		c := text[i]
		ctxNow := q.ctx[i]
		if c == '$' && i+1 < n && text[i+1] == '(' {
			cmdSubDepth++
			i++
			continue
		}
		if cmdSubDepth > 0 && !q.dq[i] {
			if c == '(' {
				cmdSubDepth++
			} else if c == ')' {
				cmdSubDepth--
			}
			continue
		}
		if !q.dq[i] {
			prevCtx := 0
			if i > 0 {
				prevCtx = q.ctx[i-1]
			}
			if ctxNow != prevCtx {
				flush(i, prevCtx)
				segStart = i
			}
			if c == ';' || c == '\n' || c == '|' {
				flush(i, ctxNow)
				segStart = i + 1
			} else if c == '&' && i+1 < n && text[i+1] == '&' {
				flush(i, ctxNow)
				segStart = i + 2
				i++
			} else if c == '(' {
				lo := i - 32
				if lo < 0 {
					lo = 0
				}
				if cpFuncHdrBeforeRe.MatchString(text[lo:i+1]) && cpFuncHdrAfterRe.MatchString(text[i+1:]) {
					inFuncHeader = true
				} else {
					flush(i, ctxNow)
					depthByCtx[ctxNow]++
					segStart = i + 1
				}
			} else if c == ')' {
				if inFuncHeader {
					inFuncHeader = false
				} else {
					flush(i, ctxNow)
					if depthByCtx[ctxNow] > 0 {
						depthByCtx[ctxNow]--
					}
					segStart = i + 1
				}
			} else if c == '{' && (i == 0 || text[i-1] != '$') {
				flush(i, ctxNow)
				depthByCtx[ctxNow]++
				segStart = i + 1
			} else if c == '}' && i > 0 && (text[i-1] == ' ' || text[i-1] == '\t' || text[i-1] == '\n' || text[i-1] == ';') {
				flush(i, ctxNow)
				if depthByCtx[ctxNow] > 0 {
					depthByCtx[ctxNow]--
				}
				segStart = i + 1
			}
		}
	}
	if segStart < n {
		flush(n, q.ctx[n-1])
	}
	return out
}

// ZNFindProblems detects non-home-relative $ZN_ROOT usages in check.sh text.
func ZNFindProblems(text string) []string {
	bad := make([]string, 0)
	rawLines := cpStripCommentsAndLabels(text)
	lines := cpJoinLogicalLines(rawLines, false, true)
	joined := strings.Join(lines, "\n")
	cmds := cpSplitCommandsWithScopes(joined)
	homeFindVars := make(map[string]string)
	rootAt := map[int]map[int]bool{0: {0: false}}

	for _, seg := range cmds {
		ctxMap, ok := rootAt[seg.ctx]
		if !ok {
			ctxMap = map[int]bool{0: rootAt[0][0]}
			rootAt[seg.ctx] = ctxMap
		}
		if _, exists := ctxMap[seg.depth]; !exists {
			ctxMap[seg.depth] = ctxMap[seg.depth-1]
		}
		for d := range ctxMap {
			if d > seg.depth {
				delete(ctxMap, d)
			}
		}
		if seg.rootCd {
			ctxMap[seg.depth] = true
		}
		lineRoot := ctxMap[seg.depth]
		line := seg.text
		cleanSeg := strings.TrimLeft(strings.TrimLeft(line, " \t"), "'")
		if m := cpSegAssignRe.FindStringSubmatch(cleanSeg); m != nil {
			assignVar, assignRhs := m[1], m[2]
			assignedHomeFind := ""
			if strings.HasPrefix(assignRhs, "$(") || strings.HasPrefix(assignRhs, `"$(`) {
				for _, sub := range cpFindCmdSubs(assignRhs) {
					if sub.s <= 1 {
						if cmd := cpZnFindSubcmd(sub.body); cmd != "" && !lineRoot && !cpIsRootCdCmd(sub.body) {
							assignedHomeFind = cmd
						}
					}
				}
			}
			if assignedHomeFind == "" {
				delete(homeFindVars, assignVar)
			} else {
				homeFindVars[assignVar] = assignedHomeFind
			}
		}
		if m := cpSegForRe.FindStringSubmatch(cleanSeg); m != nil {
			forVar := m[1]
			head := cpForDoTailRe.ReplaceAllString(m[2], "")
			for _, sub := range cpFindCmdSubs(head) {
				if cmd := cpZnFindSubcmd(sub.body); cmd != "" && !lineRoot && !cpIsRootCdCmd(sub.body) {
					homeFindVars[forVar] = cmd
				}
			}
		}
		for _, sub := range cpFindCmdSubs(line) {
			if cmd := cpZnFindSubcmd(sub.body); cmd != "" && !lineRoot && !cpIsRootCdCmd(sub.body) {
				before := line[:sub.s]
				if !cpEchoProseRe.MatchString(before) && cpZnRootInlineRe.MatchString(before) {
					bad = append(bad, fmt.Sprintf("zn-find-prefix: $ZN_ROOT/ prefixes home-relative zn %s output; use the output directly or $PWD/...", cmd))
				}
			}
		}
		for _, varName := range guardutil.SortedKeys(homeFindVars) {
			cmd := homeFindVars[varName]
			qv := regexp.QuoteMeta(varName)
			pat := regexp.MustCompile(`(?:\$ZN_ROOT|\$\{ZN_ROOT\})(?:"/"|/)?"?(?:\$` + qv + `\b|\$\{` + qv + `\})`)
			if loc := pat.FindStringIndex(line); loc != nil && !cpEchoProseRe.MatchString(line[:loc[0]]) {
				bad = append(bad, fmt.Sprintf(`zn-find-prefix: $ZN_ROOT/$%s prefixes home-relative zn %s variable %s; use "$%s" or "$PWD/$%s"`, varName, cmd, varName, varName, varName))
			}
		}
		for _, m := range cpZnRootHomePathRe.FindAllStringSubmatchIndex(line, -1) {
			pos := m[0]
			prefix := line[m[2]:m[3]]
			tail := line[m[4]:m[5]]
			before := line[:pos]
			cleanTail := strings.TrimPrefix(tail, `"`)
			if !cpEchoProseRe.MatchString(before) && !strings.HasSuffix(before, "'") && (strings.HasPrefix(cleanTail, "src/") || strings.HasPrefix(cleanTail, "tests/")) {
				bad = append(bad, fmt.Sprintf("non-home-relative path: %s%s (use home-relative %s or $ZN_ROOT/<project>/%s)", prefix, tail, cleanTail, cleanTail))
			}
		}
	}
	return bad
}

func cpIsSequesteredSubpath(sub string) bool {
	return sub == "check.sh" || sub == "acceptance" || strings.HasPrefix(sub, "acceptance/")
}

func cpIsHexStr(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func cpHasHexDigest(s string) bool {
	for _, m := range cpHexWordRe.FindAllStringSubmatch(s, -1) {
		if len(m[1]) == 40 || len(m[1]) == 64 {
			return true
		}
	}
	return false
}

func cpHasHashRevParsePin(s string, hasMergeBase bool, hexVars map[string]bool, cHexPos map[int]bool) bool {
	if !cpGitHashObjRe.MatchString(s) || !cpGitRevParseRe.MatchString(s) {
		return false
	}
	if strings.Contains(s, "origin/main:") || strings.Contains(s, "refs/remotes/origin/main:") || strings.Contains(s, "merge-base") {
		return true
	}
	if hasMergeBase && cpBaseColonRe.MatchString(s) {
		return true
	}
	for _, m := range cpHexColonRe.FindAllStringSubmatch(s, -1) {
		if len(m[1]) == 40 {
			return true
		}
	}
	for _, m := range cpVarColonRe.FindAllStringSubmatch(s, -1) {
		if hexVars[m[1]] {
			return true
		}
	}
	if cHexPos != nil {
		for _, m := range cpPosColonRe.FindAllStringSubmatch(s, -1) {
			if k, err := strconv.Atoi(m[1]); err == nil && cHexPos[k] {
				return true
			}
		}
	}
	return false
}

func cpIsMergeBaseDiffClause(s string, hasMergeBase bool) bool {
	if !cpGitDiffRe.MatchString(s) {
		return false
	}
	if strings.Contains(s, "origin/main") || strings.Contains(s, "merge-base") {
		return true
	}
	return hasMergeBase && cpBaseVarRe.MatchString(s)
}

func cpDiffPinnedFolder(clause, folder, itemID string) bool {
	rawToks := strings.Fields(clause)
	tokens := make([]string, 0, len(rawToks))
	for _, r := range rawToks {
		tokens = append(tokens, strings.Trim(r, `"'`))
	}
	for _, tok := range tokens {
		if (strings.HasPrefix(tok, ":!") || strings.Contains(tok, ":(exclude)")) && strings.Contains(tok, folder) {
			return false
		}
	}
	for _, tok := range tokens {
		if strings.HasPrefix(tok, "-") || strings.HasPrefix(tok, ":!") || strings.Contains(tok, ":(exclude)") {
			continue
		}
		isCover := tok == folder || tok == folder+"/" || tok == folder+"/*" || tok == folder+"/**" ||
			strings.HasSuffix(tok, "/"+folder) || strings.HasSuffix(tok, "/"+folder+"/") ||
			strings.HasSuffix(tok, "/"+folder+"/*") || strings.HasSuffix(tok, "/"+folder+"/**")
		if isCover {
			if m := cpFolderIDRe.FindStringSubmatch(tok); m != nil && m[2] == folder {
				tokID := m[1]
				if itemID != "" {
					if tokID == itemID {
						return true
					}
				} else if strings.Contains(tok, "**/"+tokID+"/"+folder) || strings.HasPrefix(tok, "$HERE/") || strings.HasPrefix(tok, "${HERE}/") {
					return true
				}
			} else {
				return true
			}
		}
	}
	return false
}

func cpContainsPathRef(clauseText, label string) bool {
	baseName := label
	if idx := strings.LastIndexByte(label, '/'); idx >= 0 {
		baseName = label[idx+1:]
	}
	isWordDot := func(c byte) bool {
		return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '.'
	}
	from := 0
	for {
		idx := strings.Index(clauseText[from:], label)
		if idx < 0 {
			break
		}
		p := from + idx
		afterOK := p+len(label) >= len(clauseText) || !isWordDot(clauseText[p+len(label)])
		beforeOK := p == 0 || clauseText[p-1] == '/' || !isWordDot(clauseText[p-1])
		if beforeOK && afterOK {
			return true
		}
		from = p + 1
	}
	hasSlash := strings.Contains(label, "/")
	from = 0
	for {
		idx := strings.Index(clauseText[from:], baseName)
		if idx < 0 {
			break
		}
		p := from + idx
		afterOK := p+len(baseName) >= len(clauseText) || !isWordDot(clauseText[p+len(baseName)])
		if afterOK {
			if !hasSlash {
				beforeHere := (p >= 6 && clauseText[p-6:p] == "$HERE/") || (p >= 8 && clauseText[p-8:p] == "${HERE}/")
				if p == 0 || beforeHere || (clauseText[p-1] != '/' && !isWordDot(clauseText[p-1])) {
					return true
				}
			} else if p == 0 || (clauseText[p-1] != '/' && !isWordDot(clauseText[p-1])) {
				return true
			}
		}
		from = p + 1
	}
	return false
}

func cpSplitClauses(line string) []string {
	norm := strings.NewReplacer("&&", "\n", "||", "\n", ";", "\n").Replace(line)
	out := make([]string, 0)
	for _, c := range strings.Split(norm, "\n") {
		if c != "" {
			out = append(out, c)
		}
	}
	return out
}

func cpParseTrailingArgs(tail string) []string {
	args := make([]string, 0)
	i, n := 0, len(tail)
	for i < n {
		c := tail[i]
		if c == ' ' || c == '\t' {
			i++
		} else if c == ';' || c == '|' || c == '&' || c == ')' || c == '\n' {
			break
		} else if c == '"' || c == '\'' {
			qc := c
			j := i + 1
			for j < n && tail[j] != qc {
				if qc == '"' && tail[j] == '\\' && j+1 < n {
					j += 2
				} else {
					j++
				}
			}
			args = append(args, tail[i+1:j])
			i = j + 1
		} else {
			j := i
			for j < n && !strings.ContainsRune(" \t;|&)\"'\n", rune(tail[j])) {
				j++
			}
			args = append(args, tail[i:j])
			i = j
		}
	}
	return args
}

type cpCScriptInfo struct {
	open    int
	close   int
	body    string
	args    []string
	posRefs map[int]string
	hexPos  map[int]bool
}

func cpExtractCScripts(line string, hereAliases map[string]bool, folderVars map[string]string, hexVars map[string]bool) []cpCScriptInfo {
	out := make([]cpCScriptInfo, 0)
	i, n := 0, len(line)
	for i < n {
		loc := cpCScriptStartRe.FindStringIndex(line[i:])
		if loc == nil {
			break
		}
		openQuote := i + loc[1] - 1
		j := openQuote + 1
		for j < n {
			if line[j] == '\'' {
				if j+3 < n && line[j+1:j+4] == `\''` {
					j += 4
					continue
				}
				if j+1 < n && line[j+1] == '"' {
					if closeIdx := strings.IndexByte(line[j+2:], '"'); closeIdx >= 0 {
						closePos := j + 2 + closeIdx
						if closePos+1 < n && line[closePos+1] == '\'' {
							j = closePos + 2
							continue
						}
					}
				}
				break
			}
			j++
		}
		if j >= n {
			break
		}
		body := line[openQuote+1 : j]
		args := cpParseTrailingArgs(line[j+1:])
		posRefs := make(map[int]string)
		hexPos := make(map[int]bool)
		for idx, rawArg := range args {
			arg := rawArg
			for v := range hereAliases {
				arg = strings.TrimPrefix(arg, "$"+v+"/")
				if arg != rawArg {
					arg = "$HERE/" + arg
				}
				if strings.HasPrefix(arg, "${"+v+"}/") {
					arg = "$HERE/" + strings.TrimPrefix(arg, "${"+v+"}/")
				}
			}
			for v, subFolder := range folderVars {
				if strings.HasPrefix(arg, "$"+v+"/") {
					arg = "$HERE/" + subFolder + "/" + strings.TrimPrefix(arg, "$"+v+"/")
				}
				if strings.HasPrefix(arg, "${"+v+"}/") {
					arg = "$HERE/" + subFolder + "/" + strings.TrimPrefix(arg, "${"+v+"}/")
				}
			}
			if sub, ok := strings.CutPrefix(arg, "$HERE/"); ok && !cpIsSequesteredSubpath(sub) {
				posRefs[idx] = sub
			} else if sub, ok := strings.CutPrefix(arg, "${HERE}/"); ok && !cpIsSequesteredSubpath(sub) {
				posRefs[idx] = sub
			} else if cpIsHexStr(arg) {
				hexPos[idx] = true
			} else if m := cpSimpleVarRe.FindStringSubmatch(arg); m != nil {
				vn := m[1]
				if vn == "" {
					vn = m[2]
				}
				if hexVars[vn] {
					hexPos[idx] = true
				}
			}
		}
		out = append(out, cpCScriptInfo{open: openQuote, close: j, body: body, args: args, posRefs: posRefs, hexPos: hexPos})
		i = j + 1
	}
	return out
}

func cpExpandHereInScript(body string, args []string, hereAliases map[string]bool) string {
	expanded := body
	for k, rawArg := range args {
		isHere := rawArg == "$HERE" || rawArg == "${HERE}"
		if !isHere {
			if m := cpSimpleVarRe.FindStringSubmatch(rawArg); m != nil {
				vn := m[1]
				if vn == "" {
					vn = m[2]
				}
				if hereAliases[vn] {
					isHere = true
				}
			}
		}
		if isHere {
			ks := strconv.Itoa(k)
			expanded = strings.ReplaceAll(expanded, "$"+ks+"/", "$HERE/")
			expanded = strings.ReplaceAll(expanded, "${"+ks+"}/", "${HERE}/")
		}
	}
	return expanded
}

// SequestrationProblems detects unpinned reads of branch-editable files in check.sh text.
func SequestrationProblems(text, itemID string) []string {
	bad := make([]string, 0)
	rawLines := cpStripCommentsAndLabels(text)
	lines := cpJoinLogicalLines(rawLines, true, false)
	for i, l := range lines {
		l = strings.ReplaceAll(l, `"$HERE"/`, "$HERE/")
		l = strings.ReplaceAll(l, `"${HERE}"/`, "${HERE}/")
		lines[i] = l
	}
	hasMergeBase := false
	for _, l := range lines {
		if cpGitMergeBaseRe.MatchString(l) {
			hasMergeBase = true
			break
		}
	}
	hereAliases := make(map[string]bool)
	folderVars := make(map[string]string)
	hexVars := make(map[string]bool)
	folderVarExpanded := make(map[string]bool)
	bareFolderVarUsed := make(map[string]bool)
	cScriptsByLine := make(map[int][]cpCScriptInfo)
	expandedLines := make([]string, len(lines))

	for lineIdx, line := range lines {
		workLine := line
		for v := range hereAliases {
			workLine = strings.ReplaceAll(workLine, "$"+v+"/", "$HERE/")
			workLine = strings.ReplaceAll(workLine, "${"+v+"}/", "${HERE}/")
		}
		for v, subFolder := range folderVars {
			if strings.Contains(workLine, "$"+v+"/") || strings.Contains(workLine, "${"+v+"}/") {
				folderVarExpanded[v] = true
				workLine = strings.ReplaceAll(workLine, "$"+v+"/", "$HERE/"+subFolder+"/")
				workLine = strings.ReplaceAll(workLine, "${"+v+"}/", "${HERE}/"+subFolder+"/")
			} else {
				qv := regexp.QuoteMeta(v)
				bareRe := regexp.MustCompile(`\$` + qv + `(?:[^A-Za-z0-9_/]|$)|\$\{` + qv + `\}(?:[^/]|$)`)
				if bareRe.MatchString(workLine) {
					bareFolderVarUsed[v] = true
				}
			}
		}
		scripts := cpExtractCScripts(workLine, hereAliases, folderVars, hexVars)
		cScriptsByLine[lineIdx] = scripts
		if len(scripts) > 0 {
			var rebuilt strings.Builder
			cursor := 0
			for _, sc := range scripts {
				rebuilt.WriteString(workLine[cursor : sc.open+1])
				rebuilt.WriteString(cpExpandHereInScript(sc.body, sc.args, hereAliases))
				rebuilt.WriteByte(workLine[sc.close])
				cursor = sc.close + 1
			}
			rebuilt.WriteString(workLine[cursor:])
			workLine = rebuilt.String()
			cScriptsByLine[lineIdx] = cpExtractCScripts(workLine, hereAliases, folderVars, hexVars)
		}
		expandedLines[lineIdx] = workLine
		if m := cpSeqAssignRe.FindStringSubmatch(workLine); m != nil {
			av := m[1]
			cleanRhs := strings.Trim(strings.TrimSpace(m[2]), `"'`)
			delete(hereAliases, av)
			delete(folderVars, av)
			delete(hexVars, av)
			if cleanRhs == "$HERE" || cleanRhs == "${HERE}" {
				hereAliases[av] = true
			} else if cpIsHexStr(cleanRhs) {
				hexVars[av] = true
			} else if sub, ok := strings.CutPrefix(cleanRhs, "$HERE/"); ok && !strings.ContainsAny(sub, "\" \t;|&<>'") && !cpIsSequesteredSubpath(sub) {
				folderVars[av] = sub
			} else if sub, ok := strings.CutPrefix(cleanRhs, "${HERE}/"); ok && !strings.ContainsAny(sub, "\" \t;|&<>'") && !cpIsSequesteredSubpath(sub) {
				folderVars[av] = sub
			}
		}
	}

	type clauseRec struct {
		lineIdx int
		text    string
		cIdx    int
	}
	clauses := make([]clauseRec, 0)
	diffPinnedFolders := make(map[string]bool)
	recordClause := func(lineIdx int, c string, cIdx int) {
		clauses = append(clauses, clauseRec{lineIdx: lineIdx, text: c, cIdx: cIdx})
		if cpIsMergeBaseDiffClause(c, hasMergeBase) {
			if cpDiffPinnedFolder(c, "experiments", itemID) {
				diffPinnedFolders["experiments"] = true
			}
			if cpDiffPinnedFolder(c, "proofs", itemID) {
				diffPinnedFolders["proofs"] = true
			}
		}
	}
	for lineIdx, line := range expandedLines {
		scripts := cScriptsByLine[lineIdx]
		if len(scripts) > 0 {
			cursor := 0
			for cIdx, sc := range scripts {
				for _, c := range cpSplitClauses(line[cursor:sc.open]) {
					recordClause(lineIdx, c, -1)
				}
				for _, c := range cpSplitClauses(sc.body) {
					recordClause(lineIdx, c, cIdx)
				}
				cursor = sc.close + 1
			}
			for _, c := range cpSplitClauses(line[cursor:]) {
				recordClause(lineIdx, c, -1)
			}
		} else {
			for _, c := range cpSplitClauses(line) {
				recordClause(lineIdx, c, -1)
			}
		}
	}

	type refRec struct {
		label   string
		token   string
		varName string
		lineIdx int
	}
	refs := make([]refRec, 0)
	for lineIdx, line := range expandedLines {
		assignVar, assignSub := "", ""
		if m := cpHereAssignRe.FindStringSubmatch(line); m != nil && !cpIsSequesteredSubpath(m[3]) {
			assignVar, assignSub = m[1], m[3]
		}
		skipAssignOnly := assignVar != "" && folderVarExpanded[assignVar] && !bareFolderVarUsed[assignVar]
		for _, m := range cpHereRefRe.FindAllStringSubmatchIndex(line, -1) {
			before := line[:m[0]]
			prefix := line[m[2]:m[3]]
			sub2 := line[m[4]:m[5]]
			isThisAssign := false
			if skipAssignOnly && sub2 == assignSub {
				assignBeforeRe := regexp.MustCompile(`^\s*(?:local\s+)?` + regexp.QuoteMeta(assignVar) + `="?\s*$`)
				isThisAssign = assignBeforeRe.MatchString(before)
			}
			if !isThisAssign && !cpWriteRedirRe.MatchString(before) && !cpEchoProseRe.MatchString(before) && !cpIsSequesteredSubpath(sub2) {
				vn := ""
				if assignVar != "" && sub2 == assignSub {
					vn = assignVar
				}
				refs = append(refs, refRec{label: sub2, token: prefix + sub2, varName: vn, lineIdx: lineIdx})
			}
		}
		for _, re := range []*regexp.Regexp{cpExpRefRe, cpProofRefRe} {
			for _, m := range re.FindAllStringSubmatchIndex(line, -1) {
				before := line[:m[0]]
				kind := line[m[2]:m[3]]
				rest := line[m[4]:m[5]]
				full := kind + rest
				wordBoundary := kind == "" || strings.HasSuffix(kind, "/")
				isExclude := strings.HasPrefix(full, ":!") || strings.Contains(full, ":(exclude)")
				isGitRevRead := strings.HasPrefix(kind, "origin/main:") || cpBaseColonRe.MatchString(kind)
				isHereAlready := strings.HasSuffix(kind, "$HERE/") || strings.HasSuffix(kind, "${HERE}/")
				inDiffPin := false
				for _, c := range cpSplitClauses(line) {
					if strings.Contains(c, full) && cpIsMergeBaseDiffClause(c, hasMergeBase) {
						inDiffPin = true
						break
					}
				}
				if wordBoundary && !isExclude && !isGitRevRead && !isHereAlready && !cpWriteRedirRe.MatchString(before) && !cpEchoProseRe.MatchString(before) && !inDiffPin {
					refs = append(refs, refRec{label: rest, token: full, lineIdx: lineIdx})
				}
			}
		}
	}

	seen := make(map[string]bool)
	for _, r := range refs {
		if seen[r.label] {
			continue
		}
		seen[r.label] = true
		pinned := ((strings.HasPrefix(r.label, "experiments/") || strings.Contains(r.token, "experiments/")) && diffPinnedFolders["experiments"]) ||
			((strings.HasPrefix(r.label, "proofs/") || strings.Contains(r.token, "proofs/")) && diffPinnedFolders["proofs"])
		if !pinned {
			for _, c := range clauses {
				mentionsFile := cpContainsPathRef(c.text, r.label)
				mentionsVar := false
				if r.varName != "" {
					qv := regexp.QuoteMeta(r.varName)
					mentionsVar = regexp.MustCompile(`\$` + qv + `\b|\$\{` + qv + `\}`).MatchString(c.text)
				}
				mentionsCArg := false
				var cHexPos map[int]bool
				if c.lineIdx == r.lineIdx && c.cIdx >= 0 && c.cIdx < len(cScriptsByLine[c.lineIdx]) {
					sc := cScriptsByLine[c.lineIdx][c.cIdx]
					cHexPos = sc.hexPos
					for k, targetSub := range sc.posRefs {
						if targetSub == r.label {
							ks := strconv.Itoa(k)
							if regexp.MustCompile(`\$` + ks + `(?:[^A-Za-z0-9_/]|$)|\$\{` + ks + `\}(?:[^/]|$)`).MatchString(c.text) {
								mentionsCArg = true
								break
							}
						}
					}
				}
				if mentionsFile || mentionsVar || mentionsCArg {
					if (cpHashCmdRe.MatchString(c.text) && cpHasHexDigest(c.text)) ||
						cpHasHashRevParsePin(c.text, hasMergeBase, hexVars, cHexPos) ||
						cpIsMergeBaseDiffClause(c.text, hasMergeBase) {
						pinned = true
						break
					}
				}
			}
		}
		if !pinned {
			bad = append(bad, fmt.Sprintf("branch-editable read: %s is outside sequestered check.sh and acceptance/ and is not pinned by hash or merge-base check", r.token))
		}
	}
	return bad
}

// LintCheckText runs the composite check.sh linter over text and returns every problem line.
func LintCheckText(text string, opts CheckLintOpts) []string {
	out := make([]string, 0)
	prefix := ""
	if opts.FileLabel != "" {
		prefix = opts.FileLabel + ": "
	}
	if !opts.SkipLiterals {
		for _, lit := range CheckLiterals(text) {
			from := opts.Home
			if lit.Root {
				from = "."
			}
			at, ok := RepoPath(from, lit.Path)
			if !opts.Present(from, lit.Path) && !(ok && cpUnder(at, opts.Own)) {
				where := opts.Home
				if lit.Root {
					where = "the repository root"
				}
				out = append(out, fmt.Sprintf("%snon-home-relative or missing path: %s (from %s)", prefix, lit.Path, where))
			}
		}
	}
	for _, p := range ZNFindProblems(text) {
		out = append(out, prefix+p)
	}
	itemID := ""
	if opts.FileLabel != "" {
		if m := cpItemIDFromLabelRe.FindStringSubmatch(opts.FileLabel); m != nil {
			itemID = m[1]
		}
	}
	for _, p := range SequestrationProblems(text, itemID) {
		out = append(out, prefix+p)
	}
	return out
}

func gitBlobSHA1(text string) string {
	h := sha1.New()
	fmt.Fprintf(h, "blob %d\x00", len(text))
	h.Write([]byte(text))
	return hex.EncodeToString(h.Sum(nil))
}

// LintCheckItem lints an item's check.sh (and unfinished raft members' check.sh files), exempting done/ items.
func LintCheckItem(base string, item CheckLintTarget, members []CheckLintTarget) ([]string, error) {
	return lintCheckItemAt(base, base, item, members)
}

// LintStagedCheck lints a staged item's check.sh (f0618): its text and document are read from the stage, the
// registry and the paths it names from the main checkout base, where the check runs.
func LintStagedCheck(base, stage string, item CheckLintTarget) ([]string, error) {
	return lintCheckItemAt(base, stage, item, nil)
}

func lintCheckItemAt(base, textBase string, item CheckLintTarget, members []CheckLintTarget) ([]string, error) {
	if item.State == store.StateDone {
		return nil, nil
	}
	rootDir := base
	if rootDir == "" {
		rootDir = "."
	}
	textDir := textBase
	if textDir == "" {
		textDir = "."
	}
	reg, err := projects.Load(rootDir)
	if err != nil {
		return nil, err
	}
	homes := make([]string, 0, len(reg.Projects))
	for _, r := range reg.Roots() {
		if folder, ok := projects.FolderOf(r); ok {
			homes = append(homes, folder)
		}
	}
	out := make([]string, 0)
	lintOne := func(dir, id string, extraMembers []CheckLintTarget) {
		file := dir + "/check.sh"
		absFile := filepath.Join(textDir, filepath.FromSlash(file))
		if !guardutil.IsFile(absFile) {
			return
		}
		home := reg.HomeOf(file)
		own := Owned(home, cpTouched(filepath.Join(textDir, filepath.FromSlash(dir), id+".md")), homes)
		for _, m := range extraMembers {
			own = append(own, Owned(home, cpTouched(filepath.Join(textDir, filepath.FromSlash(m.Dir), m.ID+".md")), homes)...)
		}
		raw, rerr := os.ReadFile(absFile)
		if rerr != nil {
			return
		}
		text := string(raw)
		blob := gitBlobSHA1(text)
		probs := LintCheckText(text, CheckLintOpts{
			Home:         home,
			Own:          own,
			Present:      func(from, path string) bool { return cpPresent(rootDir, from, path) },
			FileLabel:    file,
			SkipLiterals: blob == c0394CheckBlob,
		})
		out = append(out, probs...)
	}
	if item.Kind == store.KindRaft {
		lintOne(item.Dir, item.ID, members)
		for _, m := range members {
			if m.State != store.StateDone {
				lintOne(m.Dir, m.ID, nil)
			}
		}
	} else {
		lintOne(item.Dir, item.ID, nil)
	}
	sort.Strings(out)
	return out, nil
}

// LintCheckSnapshot lints an item's check.sh (and unfinished raft members' check.sh files) against
// a git snapshot's path list and reader, using the same LintCheckText rules as LintCheckItem.
func LintCheckSnapshot(base string, paths []string, read func(string) (string, bool, error), item CheckLintTarget, members []CheckLintTarget) ([]string, error) {
	if item.State == store.StateDone {
		return nil, nil
	}
	rootDir := base
	if rootDir == "" {
		rootDir = "."
	}
	reg, err := projects.Load(rootDir)
	if err != nil {
		return nil, err
	}
	homes := make([]string, 0, len(reg.Projects))
	for _, r := range reg.Roots() {
		if folder, ok := projects.FolderOf(r); ok {
			homes = append(homes, folder)
		}
	}
	pathSet := make(map[string]bool, len(paths))
	dirs := make(map[string]bool)
	if len(paths) > 0 {
		dirs["."] = true
	}
	for _, p := range paths {
		clean := strings.TrimPrefix(p, "./")
		pathSet[clean] = true
		for d := pathpkg.Dir(clean); d != "." && d != "/" && d != ""; d = pathpkg.Dir(d) {
			if dirs[d] {
				break
			}
			dirs[d] = true
		}
	}
	out := make([]string, 0)
	var firstErr error
	lintOne := func(dir, id string, extraMembers []CheckLintTarget) {
		if firstErr != nil {
			return
		}
		file := dir + "/check.sh"
		text, ok, rerr := read(file)
		if rerr != nil {
			firstErr = rerr
			return
		}
		if !ok {
			return
		}
		home := reg.HomeOf(file)
		var own []string
		if doc, dok, derr := read(dir + "/" + id + ".md"); derr != nil {
			firstErr = derr
			return
		} else if dok {
			own = Owned(home, cpTouchedText(doc), homes)
		}
		for _, m := range extraMembers {
			if mdoc, mdok, mderr := read(m.Dir + "/" + m.ID + ".md"); mderr != nil {
				firstErr = mderr
				return
			} else if mdok {
				own = append(own, Owned(home, cpTouchedText(mdoc), homes)...)
			}
		}
		blob := gitBlobSHA1(text)
		probs := LintCheckText(text, CheckLintOpts{
			Home:         home,
			Own:          own,
			Present:      func(from, path string) bool { return cpPresentInPaths(pathSet, dirs, paths, from, path) },
			FileLabel:    file,
			SkipLiterals: blob == c0394CheckBlob,
		})
		out = append(out, probs...)
	}
	if item.Kind == store.KindRaft {
		lintOne(item.Dir, item.ID, members)
		for _, m := range members {
			if m.State != store.StateDone {
				lintOne(m.Dir, m.ID, nil)
			}
		}
	} else {
		lintOne(item.Dir, item.ID, nil)
	}
	if firstErr != nil {
		return nil, firstErr
	}
	sort.Strings(out)
	return out, nil
}

// OwnFolderRefusal is why a staged check.sh that names its own item folder by a literal path is refused, "" when it
// does not: under the stage that path is the main checkout's copy, not the staged one, and a check could pass on it
// vacuously (f0618). zn check, zn promote-check and a staged prep's landing ask it.
func OwnFolderRefusal(text, itemDir string) string {
	re := regexp.MustCompile(regexp.QuoteMeta(itemDir) + `([/"'\s]|$)`)
	if re.MatchString(text) {
		return itemDir + ": a staged check.sh reaches its own folder through $HERE"
	}
	return ""
}

// CheckDesignLint runs the checkpaths lint for `zn check-design <id>`, using the staged copy when an issue is staged
// and deduplicating raft members from both the raft document's `issues:` list and tracker.Members.
func CheckDesignLint(ctx context.Context, dir string, env []string, id string) ([]string, error) {
	if id == "" {
		return nil, nil
	}
	tracker, err := store.OpenTracker(dir)
	if err != nil {
		return nil, nil
	}
	item, err := tracker.Get(id)
	if err != nil {
		return nil, nil
	}
	if item.Kind == store.KindIssue {
		stageDir, staged, serr := checkdesign.StagedItem(ctx, dir, env, id, tracker)
		if serr != nil {
			return nil, serr
		}
		if staged != nil {
			target := CheckLintTarget{Dir: staged.Dir, ID: staged.ID, Kind: staged.Kind, State: staged.State}
			return LintStagedCheck(dir, stageDir, target)
		}
		target := CheckLintTarget{Dir: item.Dir, ID: item.ID, Kind: item.Kind, State: item.State}
		return LintCheckItem(dir, target, nil)
	}
	seen := make(map[string]bool)
	members := make([]CheckLintTarget, 0)
	addMember := func(m *store.Item) {
		if m == nil || seen[m.ID] {
			return
		}
		seen[m.ID] = true
		members = append(members, CheckLintTarget{Dir: m.Dir, ID: m.ID, Kind: m.Kind, State: m.State})
	}
	if raw, rerr := os.ReadFile(filepath.Join(dir, filepath.FromSlash(item.Doc))); rerr == nil {
		fm := cli.LenientFront(string(raw))
		for _, mid := range frontmatter.IDList(fm["issues"]) {
			if m, merr := tracker.Get(mid); merr == nil {
				addMember(m)
			}
		}
	}
	if mList, merr := tracker.Members(item.ID); merr == nil {
		for i := range mList {
			addMember(&mList[i])
		}
	}
	raftTarget := CheckLintTarget{Dir: item.Dir, ID: item.ID, Kind: item.Kind, State: item.State}
	return LintCheckItem(dir, raftTarget, members)
}
