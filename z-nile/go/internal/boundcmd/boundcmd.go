// Package boundcmd decides which Bash commands an agent may start bare (c0191). It is pure over the command text: the
// PreToolUse hook (guard-bash) reads the tool call and asks Check. A command that starts an interpreter with no time
// limit is refused with the wrapper to use instead, `./zn run --time 60 -- <command>`. This is a seatbelt, not a jail: it
// reads one shell line the way a person does (quotes, `;`, `&&`, `||`, `|`, `&`, `$(...)`, backticks, `sh -c '...'`,
// `eval`, and prefix commands such as `env`, `time` and `xargs`) and refuses only what it positively recognises. Anything
// it cannot read passes; `./zn reap` is the backstop for what slips through.
package boundcmd

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Context is what the hook knows about the call besides its text.
type Context struct {
	Monitor, Background bool     // the call runs under the Monitor tool, or in the background
	ZN                  string   // the zn the reason names; default ./zn
	Checkout, Cwd       string   // the checkout whose hook this is and the folder the call starts in; empty when unknown
	Homes               []string // the registered projects' homes
	Dispatched          bool     // true when running under ZN_DISPATCH or ZN_DISPATCH_DIR
	MainRoot            string   // canonical main checkout root; empty disables main-checkout fencing
	Worktree            string   // canonical linked worktree owned by this session; empty when not in one
	StageDir            string   // canonical $ZN_STAGE_DIR writable by a dispatched staged step
	GitWorkTree         string   // inherited GIT_WORK_TREE from the caller environment
	ResolvePath         func(string) string
	ResolvePathErr      func(string) (string, error)
	ResolveGitTop       func(dir string) string
}

// Verdict is what Check found: the rule that refused, the program, the offending command and the words for the agent.
type Verdict struct {
	OK                          bool
	Rule, Program, Command, Say string
}

// runMaxTime is the longest --time ./zn run accepts (c0585), quoted in every refusal that advises it.
const runMaxTime = 129600

// cdRefusalFormat explains why a non-&& operator after cd is refused (c0440).
const cdRefusalFormat = "a `%s` after `cd` still runs the next command in the original folder if `cd` fails. Join every command after `cd` with `&&` throughout, or use an absolute path instead of `cd`."

// ToolingTargets are the `lune run <target>` targets of the gate's own tooling: jailed, swept and CPU-limited by the runner.
var ToolingTargets = setOf(
	"tests/run", "z-nile/tests/run", "pickman/tests/run", "z-nile/tests/validate-done",
)

var (
	interpreters = setOf("python", "python3", "node", "ruby", "deno", "bun", "luau")
	detachers    = setOf("nohup", "setsid", "disown", "daemonize", "at")
	shells       = setOf("sh", "bash", "zsh", "dash")
	exemptArgs   = setOf("--version", "-v", "-V", "--help", "-h", "help", "setup", "list")
	// terminalWrappers hold the command in their arguments or script
	terminalWrappers = setOf("script", "expect", "unbuffer", "socat")
	// valuedOpts are the options of `zn approve|rework|stack|app|new|model` that take a value (the value is data: a `--note` may say `--apply`)
	valuedOpts = setOf("--ruling", "--walk", "--stage", "--guess", "--note", "--lesson", "--ask", "--into", "--taste", "--action", "--hash", "--run", "--source", "--page", "--port", "--dir", "--repo", "--repo-root", "--title", "--project", "--desc", "--rule-approve", "--rule-reject", "--rule-revoke", "--digest", "--consent")
)

var (
	screenDRe  = regexp.MustCompile(`^-[A-Za-z]*d`)
	screenMRe  = regexp.MustCompile(`^-[A-Za-z]*m`)
	tailFRe    = regexp.MustCompile(`^-[0-9A-Za-z]*[fF]`)
	engineRe   = regexp.MustCompile(`engine/main(\.luau)?$`)
	checkShRe  = regexp.MustCompile(`check\.sh$`)
	markerRe   = regexp.MustCompile(`^[0-9A-Za-z_]+`)
	cStyleFor  = regexp.MustCompile(`(?:^|[^0-9A-Za-z])for\s*\(\([^)\n]*?;\s*;`)
	singleQRe  = regexp.MustCompile(`'[^']*'`)
	doubleQRe  = regexp.MustCompile(`"[^"]*"`)
	fileStdin  = regexp.MustCompile(`^<[^<]`)
	cdUnknown  = regexp.MustCompile("[$~`]")
	perlLoopRe = regexp.MustCompile(
		`while\s*\(\s*1\s*\)|while\s+1(?:[^0-9A-Za-z]|$)|1\s+while(?:[^0-9A-Za-z]|$)|for\s*\(\s*;\s*;|until\s*\(\s*0\s*\)`)
	perlAlarmRe = regexp.MustCompile(`(?:^|[^0-9A-Za-z_])alarm(?:[^0-9A-Za-z_]|$)`)
)

// detaches reports whether the command leaves a process behind. A multiplexer or launcher does so only in the form that
// starts something detached (`tmux ls` and `screen -ls` pass).
func detaches(name string, args []string) bool {
	if detachers[name] {
		return true
	}
	first := ""
	if len(args) > 0 {
		first = args[0]
	}
	switch name {
	case "tmux":
		switch first {
		case "run-shell", "run":
			return true
		case "new", "new-session", "new-window":
			return slices.Contains(args, "-d")
		}
	case "screen":
		// `-dm`, `-d -m`, `-md`: detached start (`-d` alone reattaches, `-m` alone attaches)
		return slices.ContainsFunc(args, screenDRe.MatchString) && slices.ContainsFunc(args, screenMRe.MatchString)
	case "launchctl":
		return first == "submit" || first == "bootstrap" || first == "load"
	}
	return false
}

// follows reports whether the command ends only when told to: `tail -f`, `watch` and `gh ... watch`.
func follows(name string, args []string) bool {
	switch name {
	case "watch":
		return true
	case "tail":
		return slices.ContainsFunc(args, func(a string) bool { return a == "--follow" || tailFRe.MatchString(a) })
	case "gh":
		return slices.Contains(args, "watch") || slices.Contains(args, "--watch")
	}
	return false
}

var (
	tripleDoubleRe = regexp.MustCompile(`(?s)""".*?"""`)
	tripleSingleRe = regexp.MustCompile(`(?s)'''.*?'''`)
	pyStringRe     = regexp.MustCompile(`"[^"'\n]*"|'[^"'\n]*'`)
	pyWhileRe      = regexp.MustCompile(`while\s*\(?\s*(?:True|1)\s*\)?\s*:`)
	pyIterRe       = regexp.MustCompile(`itertools\.(?:count|cycle)`)
	pyWaitRe       = regexp.MustCompile(`serve_forever|signal\.pause|os\.fork`)
	pySystemRe     = regexp.MustCompile(`os\.(?:system|popen|exec)`)
	pySubprocessRe = regexp.MustCompile(`subprocess\.|from\s+subprocess\s+import|import\s+subprocess\s+as`)
	pyTimeoutRe    = regexp.MustCompile(`timeout\s*=`)
)

// pythonHit reads inline Python (a `-c` script, or one a here-document feeds `python3 -`): it is refused only when it
// loops for ever or starts a process with no timeout. Empty means nothing was found.
func pythonHit(source string) string {
	// string literals are data: an edit that mentions `while True:` or `subprocess.` is not a loop or a process
	script := tripleDoubleRe.ReplaceAllLiteralString(source, `""`)
	script = tripleSingleRe.ReplaceAllLiteralString(script, `''`)
	script = pyStringRe.ReplaceAllStringFunc(script, func(s string) string { return s[:1] + s[:1] })
	switch {
	case pyWhileRe.MatchString(script):
		return "loops for ever (`while True`)"
	case pyIterRe.MatchString(script):
		return "iterates for ever (`itertools.count`/`cycle`)"
	case pyWaitRe.MatchString(script):
		return "waits or forks for ever"
	case pySystemRe.MatchString(script):
		return "starts a process it cannot give a timeout (`os.system`)"
	case pySubprocessRe.MatchString(script) && !pyTimeoutRe.MatchString(script):
		return "starts a process with no `timeout=` (`subprocess`)"
	}
	return ""
}

// normalise makes `./x`, `../x`, `pickman/x` and `z-nile/x` name the same tooling entry from any folder of the repository.
func normalise(target string) string {
	for {
		before := target
		target = strings.TrimPrefix(target, "./")
		target = strings.TrimPrefix(target, "../")
		target = strings.TrimSuffix(target, ".luau")
		if target == before {
			return target
		}
	}
}

// insideOf reports whether a is b or inside it.
func insideOf(a, b string) bool {
	base := strings.TrimRight(b, "/")
	return a == base || strings.HasPrefix(a, base+"/")
}

// homeRunnerIn reports whether t is `<home>/tests/run` for a home of the registry (c0244). A name that is not one plain
// folder adds nothing.
func homeRunnerIn(t string, homes []string) bool {
	return slices.ContainsFunc(homes, func(home string) bool {
		return home != "" && home != "." && home != ".." && !strings.Contains(home, "/") && t == home+"/tests/run"
	})
}

// IsTooling reports whether target (a relative `lune run` target) is a known gate entry or a registered home's `tests/run`.
func IsTooling(target string, homes []string) bool {
	t := normalise(target)
	return ToolingTargets[t] || homeRunnerIn(t, homes)
}

// judge holds one call being judged. A Monitor command is bounded by its own timeout, so its loops and follows pass.
type judge struct {
	Context
	dir  string // the folder the next command runs in, moved by each `cd`; empty when a `cd` went somewhere unresolvable
	line string
}

// tooling reports whether target is an entry of ToolingTargets in this checkout: a relative target from a folder inside
// it, or an absolute one under it. A scratch copy of the tooling is not the gate's. Without a known checkout the path
// alone decides.
func (j *judge) tooling(target string) bool {
	if strings.HasPrefix(target, "/") {
		if j.Checkout != "" && !insideOf(target, j.Checkout) {
			return false
		}
		t := normalise(target)
		for key := range ToolingTargets {
			if t == key || strings.HasSuffix(t, "/"+key) {
				return true
			}
		}
		return false
	}
	if j.Checkout != "" && j.Cwd != "" && (j.dir == "" || !insideOf(j.dir, j.Checkout)) {
		return false
	}
	return IsTooling(target, j.Homes)
}

var verdictOK = Verdict{OK: true}

func cut100(s string) string { return sub(s, 1, 100) }

// hasOwnerFlag reports whether rest enables owner mode via --owner, -owner, or --owner=<truthy> / -owner=<truthy>.
func hasOwnerFlag(rest []string) bool {
	skip := false
	afterDash := false
	for _, w := range rest {
		if skip {
			skip = false
			continue
		}
		if w == "--" && !afterDash {
			afterDash = true
			continue
		}
		if afterDash {
			continue
		}
		if w == "--owner" || w == "-owner" {
			return true
		}
		if strings.HasPrefix(w, "--owner=") || strings.HasPrefix(w, "-owner=") {
			_, v, _ := strings.Cut(w, "=")
			vl := strings.ToLower(strings.TrimSpace(v))
			if vl != "false" && vl != "0" && vl != "" {
				return true
			}
		}
		skip = valuedOpts[w]
	}
	return false
}

// terminalForm reports whether `zn <word> <rest>` records or changes something on the owner's say-so, so that only the
// person's terminal may run it (f0423, f0482). An agent may read (`approve --check`, `--queue`), write a ruling
// (`approve --ruling`), run `rework --lessons`, and run plain `app` / `live app`.
func terminalForm(word string, rest []string) bool {
	if word == "app" {
		return hasOwnerFlag(rest)
	}
	has := map[string]bool{}
	skip := false
	afterDash := false
	for _, w := range rest {
		if skip {
			skip = false
			continue
		}
		if w == "--" && !afterDash {
			afterDash = true
			continue
		}
		if afterDash && strings.HasPrefix(w, "-") {
			continue
		}
		has[w] = true
		if !afterDash {
			skip = valuedOpts[w]
		}
	}
	if word == "model" {
		if has["--consent"] {
			return true
		}
		for _, w := range rest {
			if w == "--" {
				break
			}
			if strings.HasPrefix(w, "--consent=") {
				return true
			}
		}
		return false
	}
	if word == "new" {
		return has["--owner-idea"]
	}
	if word == "release" {
		return has["--owner-release"]
	}
	if word == "idea" {
		return has["--owner-edit"] || has["--owner-challenge"]
	}
	if word == "rework" {
		return has["--owner-apply"] || (!has["--lessons"] && !has["--help"])
	}
	if word == "rule" {
		return !has["--help"] && !has["-h"]
	}
	if word == "stack" {
		return has["resolve"] && !has["--help"]
	}
	if has["--apply"] || has["--publish"] || has["--owner-apply"] || has["--owner-answer"] || has["--rule-approve"] || has["--rule-reject"] || has["--rule-revoke"] || has["--digest"] {
		return true
	}
	return !has["--check"] && !has["--dry-run"] && !has["--queue"] && !has["--ruling"] && !has["--rules"] && !has["--help"] && !has["--wait"]
}

// formAfter is the owner-only command word when rest starts with one and the words after it make a terminal form.
func formAfter(rest []string) string {
	if len(rest) > 0 && rest[0] == "--" {
		rest = rest[1:]
	}
	if len(rest) >= 2 && rest[0] == "live" && rest[1] == "app" && terminalForm("app", rest[2:]) {
		return "app"
	}
	if len(rest) > 0 && (rest[0] == "app" || rest[0] == "approve" || rest[0] == "rework" || rest[0] == "rule" || rest[0] == "stack" || rest[0] == "new" || rest[0] == "model" || rest[0] == "release" || rest[0] == "idea") && terminalForm(rest[0], rest[1:]) {
		if rest[0] == "approve" && (slices.Contains(rest[1:], "--owner-apply") || slices.Contains(rest[1:], "--owner-answer")) {
			return "owner-approve"
		}
		if rest[0] == "rework" && slices.Contains(rest[1:], "--owner-apply") {
			return "owner-rework"
		}
		if rest[0] == "idea" {
			return "owner-idea"
		}
		return rest[0]
	}
	return ""
}

func isSpace(r rune) bool { return strings.ContainsRune(" \t\n\r\v\f", r) }

// scanTerminalForm finds the first `zn|znlive|engine/main` owner-only form in text: a flat scan of each
// line's words, for `script`, `expect`, `unbuffer` and `socat`, whose arguments or script hold the command.
func scanTerminalForm(text string) string {
	for _, line := range strings.Split(text, "\n") {
		tokens := strings.FieldsFunc(line, isSpace)
		for i := range tokens {
			tokens[i] = strings.TrimRight(strings.TrimLeft(tokens[i], `'"(`), `'");`)
		}
		for i, tok := range tokens {
			if tok == "zn" || strings.HasSuffix(tok, "/zn") || tok == "znlive" || strings.HasSuffix(tok, "/znlive") || engineRe.MatchString(tok) {
				if found := formAfter(tokens[i+1:]); found != "" {
					return found
				}
			}
		}
	}
	return ""
}

// formOfWords is the terminal form a simple command runs, through `zn run`, `lune run` and the shells' `"$@"` idiom.
func formOfWords(words []string, depth int) string {
	if depth > 4 {
		return ""
	}
	program, args, _, ok := resolve(words)
	if !ok {
		return ""
	}
	name := basename(program)
	switch {
	case name == "zn":
		if len(args) > 0 && args[0] == "run" {
			// `./zn run [opts] -- <command>`: the command is judged as if it were typed bare
			if dash := slices.Index(args, "--"); dash >= 0 {
				return formOfWords(args[dash+1:], depth+1)
			}
			return ""
		}
		return formAfter(args)
	case name == "znlive":
		return formAfter(args)
	case name == "lune":
		if len(args) > 0 && args[0] == "run" {
			args = args[1:]
		}
		if len(args) > 0 && engineRe.MatchString(args[0]) {
			return formAfter(args[1:])
		}
	case terminalWrappers[name]:
		return scanTerminalForm(strings.Join(words, " "))
	case shells[name]:
		// `sh -c 'exec "$@"' sh <command>`: the words after the script's $0 are the command
		for k, a := range args {
			if shellCommandFlag.MatchString(a) && k+1 < len(args) {
				body := args[k+1]
				if (strings.Contains(body, "$@") || strings.Contains(body, "$*")) && k+3 <= len(args) {
					return formOfWords(args[k+3:], depth+1)
				}
				return ""
			}
		}
	}
	return ""
}

// scrubsMarkers reports whether a command line clears the markers an agent session carries (`unset X`, `env -u X`) and
// names the command or the engine: the person's terminal has none to clear.
func scrubsMarkers(command string) bool {
	names := setOf(slices.Concat(AgentMarkers, AgentOwn)...)
	scrubbed, mentionsApprove := false, false
	for _, line := range strings.FieldsFunc(command, func(r rune) bool { return strings.ContainsRune("\n;&|", r) }) {
		clears, marker, mentions, hasApprove := false, false, false, false
		for _, tok := range strings.FieldsFunc(line, isSpace) {
			bare := strings.Trim(tok, `'"`)
			clears = clears || bare == "unset" || bare == "-u"
			marker = marker || names[markerRe.FindString(bare)]
			mentions = mentions || bare == "zn" || strings.HasSuffix(bare, "/zn") || bare == "znlive" || strings.HasSuffix(bare, "/znlive") || strings.Contains(bare, "engine/main")
			hasApprove = hasApprove || bare == "approve"
		}
		if clears && marker && mentions {
			return true
		}
		scrubbed = scrubbed || (clears && marker)
		mentionsApprove = mentionsApprove || (mentions && hasApprove)
	}
	return scrubbed && mentionsApprove
}

func terminalSay(form string) string {
	switch form {
	case "rework":
		return "`zn rework` changes a ticket on the owner's ruling and runs only from the person's own terminal. An agent may run `zn rework <id> --lessons`."
	case "rule":
		return "`zn rule` records an owner ruling on `origin/main` and runs only from the person's own terminal."
	case "owner-rework":
		return "only the person records an approval or rework: `zn rework --owner-apply` runs only from the person's own terminal. An agent may run `zn rework <id> --lessons`."
	case "owner-approve":
		return "only the person records an approval: `zn approve --owner-apply` and `--owner-answer` run only from the person's own terminal."
	case "app":
		return "only the person records an approval: `zn app --owner` mints an owner token and runs only from the person's own terminal. An agent may run plain `zn app`."
	case "new":
		return "only the person records an approval: `zn new issue --owner-idea` is an owner UI action and runs only from the person's own terminal."
	case "model":
		return "`zn model --consent` grants model substitution consent and runs only from the person's own terminal. An agent may run read-only `zn model <activity|alias>` or `zn model --can`."
	case "release":
		return "only the person releases an owner claim: `zn release --owner-release` runs only from the owner UI. An agent may run plain `zn release <R-id> [--force]`."
	case "owner-idea":
		return "only the person records an approval: `zn idea --owner-edit` and `--owner-challenge` are owner UI actions and run only from the person's own terminal."
	default:
		return "`zn approve` in this form records an approval or starts a walkthrough, and only the person does that, in a terminal, even through `script`, `expect`, `unbuffer` or a here-string that feeds `y`. An agent may run `zn approve <id> --check`, `zn approve <scope> --queue` and `zn approve --ruling <run> <id> approve|change ...`, then asks the person to run `zn approve --apply <run>`."
	}
}

// boundedish reports whether a command is the gate, the wrapper or a check: bounded by its own means.
func (j *judge) boundedish(words []string) bool {
	program, args, _, ok := resolve(words)
	if !ok {
		return false
	}
	name := basename(program)
	if name == "zn" || name == "bounded.pl" || name == "ci-verify.sh" || checkShRe.MatchString(name) {
		return true
	}
	if shells[name] && slices.ContainsFunc(args, checkShRe.MatchString) {
		return true
	}
	return name == "lune" && len(args) > 1 && args[0] == "run" && j.tooling(args[1])
}

func refuse(rule, program, command, say string, args ...any) Verdict {
	if len(args) > 0 {
		say = fmt.Sprintf(say, args...)
	}
	return Verdict{Rule: rule, Program: program, Command: command, Say: say}
}

// checkCdChain refuses `;`, newline, `||`, single `&`, and direct pipes after a `cd` (c0440).
func checkCdChain(p parts) Verdict {
	seenCD, inAnd := false, false
	for k := 0; k < len(p.commands)-1; k++ {
		if program, _, _, ok := resolve(p.commands[k]); ok && basename(program) == "cd" {
			seenCD = true
			inAnd = false
		}
		if !seenCD {
			continue
		}
		sep := p.ends[k]
		switch sep {
		case "&&":
			inAnd = true
		case "|", "|&":
			if !inAnd {
				return refuse("cd", "cd", cut100(strings.Join(p.commands[k], " ")), cdRefusalFormat, sep)
			}
		case ";", "\n", "||", "&":
			shown := sep
			if sep == "\n" {
				shown = "newline"
			}
			return refuse("cd", "cd", cut100(strings.Join(p.commands[k], " ")), cdRefusalFormat, shown)
		}
	}
	return verdictOK
}

// checkCdOnly enforces only checkCdChain on commands wrapped inside `./zn run [opts] -- <cmd>`,
// without re-applying unbounded/loop/follow/background rules to commands `./zn run` already bounds (c0440).
func checkCdOnly(words []string, depth int) Verdict {
	if depth > 6 {
		return verdictOK
	}
	program, args, _, ok := resolve(words)
	if !ok {
		return verdictOK
	}
	name := basename(program)
	switch {
	case shells[name]:
		for k, a := range args {
			if shellCommandFlag.MatchString(a) && k+1 < len(args) {
				at := k + 1
				if args[at] == "--" && at+1 < len(args) {
					at++
				}
				return textCdOnly(args[at], depth+1)
			}
		}
	case name == "eval":
		return textCdOnly(strings.Join(args, " "), depth+1)
	case name == "zn":
		if len(args) > 0 && args[0] == "run" {
			if dash := slices.Index(args, "--"); dash >= 0 {
				return checkCdOnly(args[dash+1:], depth+1)
			}
		}
	case name == "caffeinate":
		if at := slices.Index(args, "-t"); at >= 0 && at+2 < len(args) {
			return checkCdOnly(args[at+2:], depth+1)
		}
	}
	return verdictOK
}

func textCdOnly(text string, depth int) Verdict {
	if depth > 6 {
		return verdictOK
	}
	stripped, shBodies, _ := WithoutHeredocs(text)
	p := split(stripped)
	for k, words := range p.commands {
		for _, inner := range p.cmdInner[k] {
			if v := textCdOnly(inner, depth+1); !v.OK {
				return v
			}
		}
		if v := checkCdOnly(words, depth); !v.OK {
			return v
		}
	}
	if v := checkCdChain(p); !v.OK {
		return v
	}
	for _, inner := range p.inner {
		if v := textCdOnly(inner, depth+1); !v.OK {
			return v
		}
	}
	for _, body := range shBodies {
		if v := textCdOnly(body, depth+1); !v.OK {
			return v
		}
	}
	return verdictOK
}

// command judges one simple command. raw is its own text, quotes and all, when the caller has it.
func (j *judge) command(words []string, depth int, raw string, hasRaw bool) Verdict {
	program, args, loop, ok := resolve(words)
	if loop != "" && !j.Monitor && !(loop == "while" && ok && basename(program) == "read") {
		// (`while read` ends at the end of its input)
		return refuse("loop", loop, cut100(strings.Join(words, " ")),
			"a `%s` loop has no end of its own, and a foreground call past its timeout moves to the background and runs on. Run it as `%s run --time <seconds> -- bash <script>` (up to %d; put the loop in a script file when it has quotes in it), or use the Monitor tool, which stops it at its timeout.",
			loop, j.ZN, runMaxTime)
	}
	if !ok {
		return verdictOK
	}
	name := basename(program)
	line := raw
	if !hasRaw {
		line = strings.Join(words[max(len(words)-len(args)-1, 0):], " ")
	}
	if len(line) > 100 {
		line = cut100(line) + "..."
	}
	// f0423: a terminal-only form of `zn approve` or `zn rework`, run directly or through a terminal wrapper
	form := formOfWords(words, 0)
	if form == "" && terminalWrappers[name] {
		form = scanTerminalForm(j.line)
	}
	if form != "" {
		return refuse("approve", name, line, terminalSay(form))
	}
	switch {
	case name == "caffeinate":
		at := slices.Index(args, "-t")
		if at < 0 {
			return refuse("unbounded", name, line,
				"`caffeinate` without `-t <seconds>` never ends. Add `-t`, or run it as `%s run --time <seconds> -- %s`.", j.ZN, line)
		}
		// `caffeinate -t N <command>` runs the command: judge it
		if at+2 < len(args) {
			if j.mainFenced() {
				return j.runInEnvScope(words, func() Verdict {
					return j.command(args[at+2:], depth, "", false)
				})
			}
			return j.command(args[at+2:], depth, "", false)
		}
		return verdictOK
	case !j.Monitor && follows(name, args):
		return refuse("follow", name, line,
			"`%s` here follows or watches for ever, and a foreground call past its timeout moves to the background and runs on. Run it as `%s run --time <seconds> -- %s` (up to %d), or use the Monitor tool.",
			name, j.ZN, line, runMaxTime)
	case detaches(name, args):
		return refuse("detach", name, line,
			"`%s` would leave a process behind that nothing owns. Run it through `%s run --time <seconds> -- <command>`, which stops it when it ends, when you do, and at its limit.",
			name, j.ZN)
	case shells[name]:
		for k, a := range args {
			if shellCommandFlag.MatchString(a) && k+1 < len(args) {
				at := k + 1
				if args[at] == "--" && at+1 < len(args) {
					at++
				}
				if j.mainFenced() {
					return j.runInEnvScope(words, func() Verdict {
						return j.text(args[at], depth+1)
					})
				}
				return j.text(args[at], depth+1)
			}
		}
	case name == "eval":
		if j.mainFenced() {
			return j.runInEnvScope(words, func() Verdict {
				return j.text(strings.Join(args, " "), depth+1)
			})
		}
		return j.text(strings.Join(args, " "), depth+1)
	case name == "perl":
		return j.perl(name, line, args)
	case name == "lune":
		return j.lune(name, line, args)
	case interpreters[name]:
		return j.interpreter(name, line, args)
	case name == "git":
		return j.checkGitMainMutation(words, args, line)
	case name == "zn":
		if len(args) > 0 && args[0] == "run" {
			if dash := slices.Index(args, "--"); dash >= 0 {
				if j.mainFenced() {
					if v := j.runInEnvScope(words, func() Verdict {
						return j.checkMainOnly(args[dash+1:], depth+1)
					}); !v.OK {
						return v
					}
				}
				return checkCdOnly(args[dash+1:], depth+1)
			}
		}
	case name == "rojo":
		if len(args) > 0 && args[0] == "serve" || slices.Contains(args, "--watch") {
			return refuse("unbounded", name, line,
				"`rojo serve` and `--watch` never end. Run it as `%s run --time 300 -- rojo ...`.", j.ZN)
		}
	}
	return verdictOK
}

func (j *judge) perl(name, line string, args []string) Verdict {
	for k, a := range args {
		if (a != "-e" && a != "-E") || k+1 >= len(args) {
			continue
		}
		if perlLoopRe.MatchString(args[k+1]) {
			return refuse("unbounded", name, line,
				"this `perl -e` loops for ever. Run it as `%s run --time <seconds> -- perl -e ...`.", j.ZN)
		}
		if perlAlarmRe.MatchString(args[k+1]) {
			return refuse("alarm", name, line,
				"`perl -e 'alarm ...; exec @ARGV'` stops only its own process: the process a command starts under it (`lune` starts its tool as a child) keeps running, orphaned. Use `%s run --time <seconds> -- <command>`, which stops the whole group.",
				j.ZN)
		}
	}
	return verdictOK
}

func (j *judge) lune(name, line string, args []string) Verdict {
	for _, a := range args {
		if a == "--help" || a == "-h" || a == "--version" {
			return verdictOK
		}
	}
	k := 0
	for k < len(args) && strings.HasPrefix(args[k], "-") && !exemptArgs[args[k]] {
		k++
	}
	if k >= len(args) || exemptArgs[args[k]] {
		return verdictOK
	}
	target, hasTarget := args[k], true // `lune script` runs the script too
	if args[k] == "run" {
		at := slices.IndexFunc(args[k+1:], func(a string) bool { return !strings.HasPrefix(a, "-") })
		if hasTarget = at >= 0; hasTarget {
			target = args[k+1+at]
		}
	}
	if args[k] == "repl" {
		return refuse("interactive", name, line,
			"`lune repl` waits for input for ever; use `%s run --time 30 -- lune run <script>`.", j.ZN)
	}
	if hasTarget && j.tooling(target) {
		return verdictOK
	}
	return refuse("unbounded", name, line,
		"`%s` has no time limit, and nothing stops it when you end. Run it as `%s run --time 60 -- %s` (the gate, `zn …`, check.sh files and `lune run tests/run` need no wrapper).",
		line, j.ZN, line)
}

func (j *judge) interpreter(name, line string, args []string) Verdict {
	if len(args) > 0 && exemptArgs[args[0]] {
		return verdictOK
	}
	if name == "python" || name == "python3" {
		// `-c <script>` is read; `-` (a script on stdin, normally a here-document, read in Check) passes; a file,
		// `-m <module>` and the bare REPL are refused like any interpreter
		for k, a := range args {
			if a == "-c" && k+1 < len(args) {
				hit := pythonHit(args[k+1])
				if hit == "" {
					return verdictOK
				}
				return refuse("unbounded", name, line,
					"this `%s -c` script %s. Run it as `%s run --time 60 -- %s ...`, or add a timeout.", name, hit, j.ZN, name)
			}
			if a == "-" {
				// `python3 - < probe.py`: a file fed on stdin is a file; a here-document (`<<`) is read in Check
				if slices.ContainsFunc(args, func(b string) bool { return b == "<" || fileStdin.MatchString(b) }) {
					return refuse("unbounded", name, line,
						"a script fed from a file (`%s`) is a file: its contents are not read. Run it as `%s run --time 60 -- %s ...`.",
						line, j.ZN, name)
				}
				return verdictOK
			}
			if a == "-m" || !strings.HasPrefix(a, "-") {
				break
			}
		}
	}
	return refuse("unbounded", name, line,
		"`%s` has no time limit, and nothing stops it when you end. Run it as `%s run --time 60 -- %s`.", name, j.ZN, line)
}

// text judges every command of a shell text, then what its `$(...)` and backticks hold.
func (j *judge) text(text string, depth int) Verdict {
	if depth > 6 {
		return verdictOK // too deep to read: the backstop covers it
	}
	p := split(text)
	start := j.dir
	for k, words := range p.commands {
		if !p.inArith[k] {
			if v := j.checkRedirects(p.texts[k]); !v.OK {
				j.dir = start
				return v
			}
		}
		for _, inner := range p.cmdInner[k] {
			if v := j.text(inner, depth+1); !v.OK {
				j.dir = start
				return v
			}
		}
		if v := j.command(words, depth, p.texts[k], true); !v.OK {
			j.dir = start
			return v
		}
		// a `cd` moves the folder for the commands after it; an operand the scanner cannot resolve (a variable, `~`, `-`,
		// none) leaves it unknown, and an unknown folder refuses the tooling match
		if program, args, _, ok := resolve(words); ok && basename(program) == "cd" && j.dir != "" {
			if len(args) == 0 || args[0] == "-" || cdUnknown.MatchString(args[0]) {
				j.dir = ""
			} else {
				j.dir = j.moveDir(args[0])
			}
		}
	}
	if v := checkCdChain(p); !v.OK {
		j.dir = start
		return v
	}
	j.dir = start
	for _, inner := range p.inner {
		if v := j.text(inner, depth+1); !v.OK {
			return v
		}
	}
	return verdictOK
}

// moved is the folder `cd operand` leads to from dir, by text alone.
func moved(dir, operand string) string {
	from := operand
	if !strings.HasPrefix(operand, "/") {
		from = dir + "/" + operand
	}
	var out []string
	for _, part := range strings.FieldsFunc(from, func(r rune) bool { return r == '/' }) {
		if part == ".." {
			if len(out) > 0 {
				out = out[:len(out)-1]
			}
		} else if part != "." {
			out = append(out, part)
		}
	}
	return "/" + strings.Join(out, "/")
}

// trivial commands end by themselves and start nothing: a background call may mix them with the bounded ones.
var trivial = setOf(
	"cd", "echo", "export", "true", "false", "test", "[", ":", "pwd", "printf", "set", "exit", "wait", "sleep", "ls", "mkdir",
	"rm", "rmdir", "cp", "mv", "touch", "ln", "chmod", "[[", "]]", "read", "basename", "dirname", "realpath", "date",
	"for", // a counted loop ends with its list (an unbounded one is refused on its own)
	"case", "done", "fi", "esac", "break", "continue", "return",
	// they end by themselves (a follow or a watch is refused on its own)
	"git", "gh", "jq", "seq", "uptime", "diff",
)

// filterMin is how many operands a filter needs when it is first in a command, or it reads the tool shell's stdin, which
// never closes. After a pipe it ends at the end of its input.
var filterMin = map[string]int{
	"cat": 1, "head": 1, "tail": 1, "sort": 1, "wc": 1, "uniq": 1, "cut": 1, "sed": 2, "awk": 2, "grep": 2, "tee": 99, "tr": 99,
}

var (
	stdinRe    = regexp.MustCompile(`^[0-9]*<`)
	redirectRe = regexp.MustCompile(`^[0-9]+>>?$`)
	outputRe   = regexp.MustCompile(`^[0-9]*>`)
	withValue  = setOf(">", ">>", "-n", "-c", "-e", "-f", "-s", "-d")
)

func operands(args []string) (n int, redirected bool) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "<":
			redirected = true
			i++ // its file
		case stdinRe.MatchString(a):
			redirected = true
		case withValue[a] || redirectRe.MatchString(a):
			i++ // a redirection's file, or an option's value, is no operand
		case !strings.HasPrefix(a, "-") && !outputRe.MatchString(a):
			n++
		}
	}
	return n, redirected
}

// loose is the first command of a background call that is neither bounded by its own means nor ends by itself.
func (j *judge) loose(p parts) (string, bool) {
	for k, words := range p.commands {
		program, args, _, ok := resolve(words)
		if !ok || j.boundedish(words) {
			continue
		}
		name := basename(program)
		need, filter := filterMin[name]
		if !filter {
			if !trivial[name] {
				return name, true
			}
			continue
		}
		piped := k > 0 && (p.ends[k-1] == "|" || p.ends[k-1] == "|&")
		if n, redirected := operands(args); !piped && !redirected && n < need {
			return name, true
		}
	}
	return "", false
}

// dashes counts the `python3 -` commands of a line, whose scripts come from stdin.
func dashes(p parts) int {
	n := 0
	for _, words := range p.commands {
		program, args, _, ok := resolve(words)
		if b := basename(program); !ok || (b != "python" && b != "python3") {
			continue
		}
		for _, a := range args {
			if a == "-" {
				n++
				break
			}
			if a == "-c" || a == "-m" || !strings.HasPrefix(a, "-") {
				break
			}
		}
	}
	return n
}

// Check is the verdict for one Bash command line.
func Check(command string, ctx *Context) Verdict {
	j := &judge{line: command}
	if ctx != nil {
		j.Context = *ctx
	}
	if j.ZN == "" {
		j.ZN = "zn"
	}
	j.dir = j.Cwd
	text, bodies, pyBodies := WithoutHeredocs(command)
	// `for ((;;))` and the like: a C-style loop with no condition (quoted text does not count)
	bare := doubleQRe.ReplaceAllLiteralString(singleQRe.ReplaceAllLiteralString(text, "''"), `""`)
	if !j.Monitor && cStyleFor.MatchString(bare) {
		return refuse("loop", "for", cut100(command),
			"a `for ((;;))` loop has no end of its own. Run it as `%s run --time <seconds> -- bash <script>` (up to %d), or use the Monitor tool.",
			j.ZN, runMaxTime)
	}
	if v := j.text(text, 0); !v.OK {
		return v
	}
	if scrubsMarkers(command) {
		return refuse("approve", "env", cut100(command),
			"clearing the variables that mark an agent session (`unset`, `env -u`) in a command that runs `zn` or the engine is refused: the person's own terminal has none to clear, and only the person records an approval.")
	}
	p := split(text)
	// a `python3 -` whose script is not a here-document in this line (a pipe, a variable) cannot be read
	if dashes(p) > len(pyBodies) {
		return refuse("unbounded", "python3", cut100(command),
			"a `python3 -` script that is not a here-document in this call cannot be read. Pass it as a here-document or `-c`, or run it as `%s run --time 60 -- python3 -`.",
			j.ZN)
	}
	for _, body := range pyBodies {
		if hit := pythonHit(body); hit != "" {
			return refuse("unbounded", "python3", cut100(command),
				"this python script %s. Run it as `%s run --time 60 -- python3 ...` with the same here-document, or add a timeout.",
				hit, j.ZN)
		}
	}
	for _, body := range bodies {
		if v := j.text(body, 1); !v.OK { // a here-document a shell reads is code
			return v
		}
	}
	if j.Background {
		// every command of a background call must be bounded by its own means or end by itself
		if loose, ok := j.loose(p); ok {
			return refuse("background", loose, cut100(command),
				"a background call has no one waiting for it, and nothing stops it when you end, and every command in it must be bounded (`%s` is not). Start it as `%s run --time <seconds> -- <command>` (up to %d), or run only the gate, `%s` commands and check.sh files.",
				loose, j.ZN, runMaxTime, j.ZN)
		}
	}
	// a job started with a single `&`: the call's shell ends (or a Monitor's expires) and the job's parent is gone, and the
	// wrapper stops a wrapped one at once; an unwrapped one is a leak. Unless the call waits for it.
	waits := slices.ContainsFunc(p.commands, func(words []string) bool {
		program, _, _, ok := resolve(words)
		return ok && basename(program) == "wait"
	})
	if !waits && slices.Contains(p.ends, "&") {
		return refuse("background", "&", cut100(command),
			"a job started with `&` has no one waiting for it when the call returns. Start it with the Bash tool's run_in_background: true, wrapped as `%s run --time <seconds> -- <command>` (up to %d); or add a `wait` to the call.",
			j.ZN, runMaxTime)
	}
	return verdictOK
}
