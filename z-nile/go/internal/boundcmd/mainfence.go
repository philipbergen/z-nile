package boundcmd

import (
	"fmt"
	"path"
	"slices"
	"strings"
)

// MainMutatingGitCommands lists git subcommands that modify working-tree files and must not target the main checkout when fenced.
var MainMutatingGitCommands = setOf(
	"restore",
	"checkout",
	"reset",
	"clean",
	"apply",
	"switch",
	"checkout-index",
)

// gitValueGlobals names git options before the subcommand that consume the next argument when not using `=`.
var gitValueGlobals = setOf(
	"-C",
	"-c",
	"--git-dir",
	"--work-tree",
	"--namespace",
	"--config-env",
	"--super-prefix",
)

func cleanAbsSlash(p string) string {
	if p == "" {
		return ""
	}
	return path.Clean(p)
}

func sameCleanPath(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	return cleanAbsSlash(a) == cleanAbsSlash(b)
}

func resolveRelSlash(base, target string) string {
	if target == "" {
		return cleanAbsSlash(base)
	}
	if strings.HasPrefix(target, "/") || base == "" {
		return path.Clean(target)
	}
	return path.Clean(strings.TrimRight(base, "/") + "/" + target)
}

// MainWriteRefusal reports whether writing target is allowed when fenced off mainRoot; allowed roots are outside mainRoot, stageDir, mainRoot/.cache, and ownWorktree.
func MainWriteRefusal(target, mainRoot, ownWorktree, stageDir string) (ok bool, reason string) {
	if mainRoot == "" || target == "" {
		return true, ""
	}
	t := cleanAbsSlash(target)
	m := cleanAbsSlash(mainRoot)
	if !insideOf(t, m) {
		return true, ""
	}
	if stageDir != "" && insideOf(t, cleanAbsSlash(stageDir)) {
		return true, ""
	}
	cacheDir := strings.TrimRight(m, "/") + "/.cache"
	if insideOf(t, cacheDir) {
		return true, ""
	}
	if ownWorktree != "" && insideOf(t, cleanAbsSlash(ownWorktree)) {
		return true, ""
	}
	wtNote := ""
	if ownWorktree != "" {
		wtNote = " (" + cleanAbsSlash(ownWorktree) + ")"
	}
	return false, fmt.Sprintf("write to %s is inside the main checkout (%s) outside .cache/. Write inside your worktree%s, %s/.cache/, or $ZN_STAGE_DIR.", t, m, wtNote, m)
}

// MainCheckoutGitMutation reports whether a mutating git command targeting targetDir (with resolved gitTop) mutates mainRoot rather than a linked worktree or distinct repository.
func MainCheckoutGitMutation(mainRoot, targetDir, gitTop, ownWorktree string) bool {
	if mainRoot == "" {
		return false
	}
	if gitTop != "" {
		return sameCleanPath(gitTop, mainRoot)
	}
	if targetDir == "" {
		return false
	}
	t := cleanAbsSlash(targetDir)
	m := cleanAbsSlash(mainRoot)
	if sameCleanPath(t, m) {
		return true
	}
	if !insideOf(t, m) {
		return false
	}
	if ownWorktree != "" {
		w := cleanAbsSlash(ownWorktree)
		if insideOf(t, w) && !sameCleanPath(t, w) {
			return false
		}
	}
	return true
}

// splitGitArgs splits git global options before the subcommand, matching wrapper.SplitGit while keeping boundcmd leaf-only.
func splitGitArgs(args []string) (globals []string, command string, rest []string) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "-") {
			return globals, a, args[i+1:]
		}
		globals = append(globals, a)
		if gitValueGlobals[a] && !strings.Contains(a, "=") {
			if i+1 < len(args) {
				globals = append(globals, args[i+1])
			}
			i++
		}
	}
	return globals, "", nil
}

func joinRawSlash(base, target string) string {
	if target == "" {
		return base
	}
	if strings.HasPrefix(target, "/") || base == "" {
		return target
	}
	return strings.TrimRight(base, "/") + "/" + target
}

func gitTargetDirs(baseDir string, globals []string, envWorkTree string, clean bool) []string {
	join := joinRawSlash
	effective := baseDir
	if clean {
		join = resolveRelSlash
		effective = cleanAbsSlash(baseDir)
	}
	var workTrees []string
	for i := 0; i < len(globals); i++ {
		a := globals[i]
		switch {
		case a == "-C":
			if i+1 < len(globals) {
				effective = join(effective, globals[i+1])
				i++
			}
		case strings.HasPrefix(a, "-C") && len(a) > 2:
			effective = join(effective, a[2:])
		case a == "--work-tree":
			if i+1 < len(globals) {
				if globals[i+1] != "" {
					workTrees = append(workTrees, globals[i+1])
				}
				i++
			}
		case strings.HasPrefix(a, "--work-tree="):
			if val := strings.TrimPrefix(a, "--work-tree="); val != "" {
				workTrees = append(workTrees, val)
			}
		case a == "-c":
			if i+1 < len(globals) {
				if k, v, ok := strings.Cut(globals[i+1], "="); ok && strings.EqualFold(strings.TrimSpace(k), "core.worktree") && v != "" {
					workTrees = append(workTrees, v)
				}
				i++
			}
		case strings.HasPrefix(a, "-c") && len(a) > 2:
			if k, v, ok := strings.Cut(a[2:], "="); ok && strings.EqualFold(strings.TrimSpace(k), "core.worktree") && v != "" {
				workTrees = append(workTrees, v)
			}
		case gitValueGlobals[a] && !strings.Contains(a, "="):
			i++
		}
	}
	if envWorkTree != "" {
		workTrees = append(workTrees, envWorkTree)
	}
	if len(workTrees) == 0 {
		if effective == "" {
			return nil
		}
		return []string{effective}
	}
	var out []string
	for _, wt := range workTrees {
		cand := join(effective, wt)
		if cand != "" && !slices.Contains(out, cand) {
			out = append(out, cand)
		}
	}
	return out
}

// GitTargetDirs returns every distinct candidate working-tree directory a git invocation may mutate, resolving -C chaining, --work-tree, -c core.worktree, and envWorkTree lexically.
func GitTargetDirs(baseDir string, globals []string, envWorkTree string) []string {
	return gitTargetDirs(baseDir, globals, envWorkTree, true)
}

// GitTargetDirsRaw returns candidate working-tree directories joined without lexical ".." cleaning so a physical symlink resolver can expand symlinks before applying "..".
func GitTargetDirsRaw(baseDir string, globals []string, envWorkTree string) []string {
	return gitTargetDirs(baseDir, globals, envWorkTree, false)
}

func isRedirectBoundary(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == ';' || b == '|' || b == '&' || b == '(' || b == ')'
}

func isDigit(b byte) bool { return b >= '0' && b <= '9' }

// ExtractOutputRedirects extracts non-/dev/null output redirection destinations from a single simple command's text, ignoring quoted operators, comments, and fd duplications.
func ExtractOutputRedirects(strippedText string) []string {
	var out []string
	s := strippedText
	n := len(s)
	i := 0
	for i < n {
		c := s[i]
		switch c {
		case '\'':
			i++
			for i < n && s[i] != '\'' {
				i++
			}
			if i < n {
				i++
			}
			continue
		case '"':
			i++
			for i < n && s[i] != '"' {
				if s[i] == '\\' && i+1 < n {
					i += 2
					continue
				}
				i++
			}
			if i < n {
				i++
			}
			continue
		case '\\':
			i += 2
			continue
		case '#':
			if i == 0 || isRedirectBoundary(s[i-1]) {
				for i < n && s[i] != '\n' {
					i++
				}
				continue
			}
		case '[':
			if (i == 0 || isRedirectBoundary(s[i-1])) && i+1 < n && s[i+1] == '[' &&
				(i+2 == n || s[i+2] == ' ' || s[i+2] == '\t') {
				i = skipDoubleBracket(s, i+2)
				continue
			}
		case '$':
			if i+2 < n && s[i+1] == '(' && s[i+2] == '(' {
				i = skipArithSpan(s, i, 3)
				continue
			}
		case '(':
			if (i == 0 || isRedirectBoundary(s[i-1])) && i+1 < n && s[i+1] == '(' {
				i = skipArithSpan(s, i, 2)
				continue
			}
		}

		// Detect optional fd prefix (`1>` / `2>`) when it is a standalone token.
		opStart := -1
		switch {
		case (c == '1' || c == '2') && (i == 0 || isRedirectBoundary(s[i-1])) && i+1 < n && s[i+1] == '>':
			opStart = i + 1
		case c == '&' && i+1 < n && s[i+1] == '>':
			i += 2
			if i < n && s[i] == '>' {
				i++
			}
			dest, next := readRedirectDest(s, i)
			i = next
			if dest != "" && dest != "/dev/null" {
				out = append(out, dest)
			}
			continue
		case c == '>':
			opStart = i
		}
		if opStart < 0 {
			i++
			continue
		}
		i = opStart + 1
		if i < n {
			switch s[i] {
			case '>', '|':
				i++
			case '&':
				// fd duplication (`>&1`, `>&-`) writes to no file path.
				if i+1 < n && (isDigit(s[i+1]) || s[i+1] == '-') {
					i += 2
					for i < n && isDigit(s[i]) {
						i++
					}
					continue
				}
				i++
			}
		}
		dest, next := readRedirectDest(s, i)
		i = next
		if dest != "" && dest != "/dev/null" {
			out = append(out, dest)
		}
	}
	return out
}

func readRedirectDest(s string, i int) (string, int) {
	n := len(s)
	for i < n && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	var b strings.Builder
	for i < n {
		c := s[i]
		if isRedirectBoundary(c) || c == '<' || c == '>' {
			break
		}
		switch c {
		case '\'':
			i++
			for i < n && s[i] != '\'' {
				b.WriteByte(s[i])
				i++
			}
			if i < n {
				i++
			}
		case '"':
			i++
			for i < n && s[i] != '"' {
				if s[i] == '\\' && i+1 < n {
					b.WriteByte(s[i+1])
					i += 2
					continue
				}
				b.WriteByte(s[i])
				i++
			}
			if i < n {
				i++
			}
		case '\\':
			if i+1 < n {
				b.WriteByte(s[i+1])
				i += 2
			} else {
				i++
			}
		default:
			b.WriteByte(c)
			i++
		}
	}
	return b.String(), i
}

// extractEnvOverrides returns effective directory and GIT_WORK_TREE values set by leading assignments or `env` prefixes (`-u`, `-C`, `--chdir`), preserving raw ".." for symlink resolution.
func extractEnvOverrides(words []string, baseDir, baseWT string) (dir, wt string) {
	dir, wt = baseDir, baseWT
	i := 0
	for i < len(words) {
		w := words[i]
		if strings.HasPrefix(w, "GIT_WORK_TREE=") {
			wt = strings.TrimPrefix(w, "GIT_WORK_TREE=")
			i++
			continue
		}
		if isAssignment(w) || keywords[w] {
			i++
			continue
		}
		prefix := basename(w)
		if !prefixes[prefix] || i+1 >= len(words) {
			break
		}
		i++
		for i < len(words) {
			a := words[i]
			more := i+1 < len(words)
			if prefix == "env" {
				switch {
				case a == "-u" && more:
					if words[i+1] == "GIT_WORK_TREE" {
						wt = ""
					}
					i += 2
					continue
				case (a == "-C" || a == "--chdir") && more:
					dir = joinRawSlash(dir, words[i+1])
					i += 2
					continue
				case strings.HasPrefix(a, "-C") && len(a) > 2:
					dir = joinRawSlash(dir, a[2:])
					i++
					continue
				case strings.HasPrefix(a, "--chdir="):
					dir = joinRawSlash(dir, strings.TrimPrefix(a, "--chdir="))
					i++
					continue
				}
			}
			if strings.HasPrefix(a, "GIT_WORK_TREE=") {
				wt = strings.TrimPrefix(a, "GIT_WORK_TREE=")
				i++
				continue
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
	return dir, wt
}

func (j *judge) mainFenced() bool {
	return j.Dispatched || (j.MainRoot != "" && j.Worktree != "" && !sameCleanPath(j.Worktree, j.MainRoot))
}

func (j *judge) expandStageVar(target string) string {
	if j.StageDir == "" {
		return target
	}
	target = strings.ReplaceAll(target, "${ZN_STAGE_DIR}", j.StageDir)
	target = strings.ReplaceAll(target, "$ZN_STAGE_DIR", j.StageDir)
	return target
}

func skipDoubleBracket(s string, i int) int {
	n := len(s)
	for i < n {
		switch s[i] {
		case '\'':
			i++
			for i < n && s[i] != '\'' {
				i++
			}
			if i < n {
				i++
			}
		case '"':
			i++
			for i < n && s[i] != '"' {
				if s[i] == '\\' && i+1 < n {
					i += 2
					continue
				}
				i++
			}
			if i < n {
				i++
			}
		case '\\':
			i += 2
		case ']':
			if i+1 < n && s[i+1] == ']' && (i+2 == n || isRedirectBoundary(s[i+2]) || s[i+2] == '>' || s[i+2] == '<') {
				return i + 2
			}
			i++
		default:
			i++
		}
	}
	return i
}

func skipArithSpan(s string, start, openLen int) int {
	n := len(s)
	depth := 2
	i := start + openLen
	for i < n && depth > 0 {
		switch s[i] {
		case '\'':
			i++
			for i < n && s[i] != '\'' {
				i++
			}
			if i < n {
				i++
			}
		case '"':
			i++
			for i < n && s[i] != '"' {
				if s[i] == '\\' && i+1 < n {
					i += 2
					continue
				}
				i++
			}
			if i < n {
				i++
			}
		case '\\':
			i += 2
		case '(':
			depth++
			i++
		case ')':
			if depth == 2 {
				if i+1 < n && s[i+1] == ')' {
					return i + 2
				}
				return start + 1
			}
			depth--
			i++
		default:
			i++
		}
	}
	return start + 1
}

func (j *judge) resolvePathStrict(target string) (string, error) {
	if j.ResolvePathErr != nil {
		return j.ResolvePathErr(target)
	}
	if j.ResolvePath != nil {
		return path.Clean(j.ResolvePath(target)), nil
	}
	return path.Clean(target), nil
}

func (j *judge) moveDir(operand string) string {
	if operand == "" || operand == "-" || cdUnknown.MatchString(operand) {
		return ""
	}
	if j.mainFenced() && j.ResolvePathErr != nil {
		raw := joinRawSlash(j.dir, operand)
		if r, err := j.ResolvePathErr(raw); err == nil && r != "" {
			return r
		}
	}
	return moved(j.dir, operand)
}

func (j *judge) checkRedirects(raw string) Verdict {
	if !j.mainFenced() || j.MainRoot == "" {
		return verdictOK
	}
	for _, target := range ExtractOutputRedirects(raw) {
		dest := j.expandStageVar(target)
		if !strings.HasPrefix(dest, "/") {
			if j.dir == "" {
				continue
			}
			dest = joinRawSlash(j.dir, dest)
		}
		resolved, err := j.resolvePathStrict(dest)
		if err != nil {
			return refuse("main-checkout", "redirect", cut100(raw),
				"could not safely resolve redirect target %s: %v", dest, err)
		}
		if ok, reason := MainWriteRefusal(resolved, j.MainRoot, j.Worktree, j.StageDir); !ok {
			return refuse("main-checkout", "redirect", cut100(raw), "%s", reason)
		}
	}
	return verdictOK
}

func (j *judge) checkGitMainMutation(words []string, args []string, line string) Verdict {
	if !j.mainFenced() || j.MainRoot == "" {
		return verdictOK
	}
	globals, subcmd, _ := splitGitArgs(args)
	if !MainMutatingGitCommands[subcmd] {
		return verdictOK
	}
	envDir, envWT := extractEnvOverrides(words, j.dir, j.GitWorkTree)
	cands := GitTargetDirsRaw(envDir, globals, envWT)
	if j.ResolvePathErr == nil {
		cands = GitTargetDirs(envDir, globals, envWT)
	}
	for _, cand := range cands {
		if !strings.HasPrefix(cand, "/") {
			continue
		}
		resolved, err := j.resolvePathStrict(cand)
		if err != nil {
			return refuse("main-checkout", "git", line,
				"`git %s` refused: could not safely resolve target %s: %v", subcmd, cand, err)
		}
		gitTop := ""
		if j.ResolveGitTop != nil {
			gitTop = j.ResolveGitTop(resolved)
		}
		if MainCheckoutGitMutation(j.MainRoot, resolved, gitTop, j.Worktree) {
			return refuse("main-checkout", "git", line,
				"`git %s` targets the main checkout (%s) at %s. Mutating git commands must run inside your worktree or a separate repository.",
				subcmd, cleanAbsSlash(j.MainRoot), resolved)
		}
	}
	return verdictOK
}

func (j *judge) runInEnvScope(words []string, fn func() Verdict) Verdict {
	envDir, envWT := extractEnvOverrides(words, j.dir, j.GitWorkTree)
	savedDir, savedWT := j.dir, j.GitWorkTree
	if envDir != j.dir {
		if !strings.HasPrefix(envDir, "/") {
			j.dir = ""
		} else {
			r, err := j.resolvePathStrict(envDir)
			if err != nil {
				return refuse("main-checkout", "env", cut100(strings.Join(words, " ")),
					"could not safely resolve directory %s: %v", envDir, err)
			}
			j.dir = r
		}
	}
	j.GitWorkTree = envWT
	v := fn()
	j.dir, j.GitWorkTree = savedDir, savedWT
	return v
}

// checkMainOnly enforces only the main-checkout fence rules on commands wrapped inside `./zn run [opts] -- <cmd>`,
// without re-applying unbounded/loop/follow/background rules to commands `./zn run` already bounds.
func (j *judge) checkMainOnly(words []string, depth int) Verdict {
	if !j.mainFenced() || j.MainRoot == "" || depth > 6 {
		return verdictOK
	}
	program, args, _, ok := resolve(words)
	if !ok {
		return verdictOK
	}
	name := basename(program)
	line := cut100(strings.Join(words, " "))
	switch {
	case name == "git":
		return j.checkGitMainMutation(words, args, line)
	case shells[name]:
		for k, a := range args {
			if shellCommandFlag.MatchString(a) && k+1 < len(args) {
				at := k + 1
				if args[at] == "--" && at+1 < len(args) {
					at++
				}
				return j.runInEnvScope(words, func() Verdict {
					return j.textMainOnly(args[at], depth+1)
				})
			}
		}
	case name == "eval":
		return j.runInEnvScope(words, func() Verdict {
			return j.textMainOnly(strings.Join(args, " "), depth+1)
		})
	case name == "zn":
		if len(args) > 0 && args[0] == "run" {
			if dash := slices.Index(args, "--"); dash >= 0 {
				return j.runInEnvScope(words, func() Verdict {
					return j.checkMainOnly(args[dash+1:], depth+1)
				})
			}
		}
	case name == "caffeinate":
		if at := slices.Index(args, "-t"); at >= 0 && at+2 < len(args) {
			return j.runInEnvScope(words, func() Verdict {
				return j.checkMainOnly(args[at+2:], depth+1)
			})
		}
	}
	return verdictOK
}

func (j *judge) textMainOnly(text string, depth int) Verdict {
	if !j.mainFenced() || j.MainRoot == "" || depth > 6 {
		return verdictOK
	}
	stripped, shBodies, _ := WithoutHeredocs(text)
	p := split(stripped)
	start := j.dir
	for k, words := range p.commands {
		if !p.inArith[k] {
			if v := j.checkRedirects(p.texts[k]); !v.OK {
				j.dir = start
				return v
			}
		}
		for _, inner := range p.cmdInner[k] {
			if v := j.textMainOnly(inner, depth+1); !v.OK {
				j.dir = start
				return v
			}
		}
		if v := j.checkMainOnly(words, depth); !v.OK {
			j.dir = start
			return v
		}
		if program, args, _, ok := resolve(words); ok && basename(program) == "cd" && j.dir != "" {
			if len(args) == 0 || args[0] == "-" || cdUnknown.MatchString(args[0]) {
				j.dir = ""
			} else {
				j.dir = j.moveDir(args[0])
			}
		}
	}
	j.dir = start
	for _, inner := range p.inner {
		if v := j.textMainOnly(inner, depth+1); !v.OK {
			return v
		}
	}
	for _, body := range shBodies {
		if v := j.textMainOnly(body, depth+1); !v.OK {
			return v
		}
	}
	return verdictOK
}
