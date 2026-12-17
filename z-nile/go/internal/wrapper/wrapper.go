// Package wrapper holds the git and gh rules for dispatched agents (c0117), pure. It is a convenience layer, not the
// boundary: the boundary is the agent's own GitHub credential, which can't merge or bypass main's protection, and the
// dispatcher's tripwire after every step (zz-rules, Dispatch). z-nile/bin/git and z-nile/bin/gh come first on a model
// step's PATH; this package decides from facts the wrap command gathers from the tools themselves:
//   - git: what a push would do is read from git's own resolution (`push --dry-run --porcelain`, after aliases and
//     `-c` resolve), never parsed from the arguments, and what it would put on main is diffed from a private, freshly
//     fetched copy of origin's main (a private ref of the call's own, refs/zn-wrap/<id>/main), never from the tracking
//     ref the agent can rewrite;
//   - gh: an allow-list of commands (no merge, no alias edits), and `gh api` reads plus an allow-list of write
//     endpoints (comments); a GraphQL mutation is a write.
package wrapper

import (
	"fmt"
	"regexp"
	"strings"
)

// Decision is a rule's verdict: OK, or refused with Why.
type Decision struct {
	OK  bool
	Why string
}

// Update is one ref git's dry run says a push would update on the remote.
type Update struct {
	Flag, Src, Dst string
}

// PushFacts are what a push decision reads: git's dry run, and Check, which says why what src would put on the fresh
// main is not tracker state (trackerstate, the one definition), "" when it is.
type PushFacts struct {
	Updates []Update
	Check   func(src string) string
}

func refuse(why string) Decision { return Decision{OK: false, Why: why} }

var ok = Decision{OK: true}

// gitValue names git's options that take their value as the next word, before the command.
var gitValue = map[string]bool{
	"-C":             true,
	"-c":             true,
	"--git-dir":      true,
	"--work-tree":    true,
	"--namespace":    true,
	"--config-env":   true,
	"--super-prefix": true,
}

// SplitGit returns git's own options before the command, the command ("" when there is none), and the rest.
func SplitGit(args []string) (globals []string, command string, rest []string) {
	globals = []string{}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "-") {
			return globals, a, append([]string{}, args[i+1:]...)
		}
		globals = append(globals, a)
		if gitValue[a] && !strings.Contains(a, "=") {
			next := ""
			if i+1 < len(args) {
				next = args[i+1]
			}
			globals = append(globals, next)
			i++
		}
	}
	return globals, "", []string{}
}

// Plumbing names the commands that send objects to a remote without git push's dry run: refused under the dispatcher.
var Plumbing = map[string]bool{"send-pack": true, "http-push": true, "receive-pack": true}

var porcelainLine = regexp.MustCompile(`(?s)^(.)\t([^:\t]*):([^\t]+)\t`)

// ParsePorcelain reads `git push --dry-run --porcelain`'s lines: `<flag>\t<src>:<dst>\t<summary>`.
func ParsePorcelain(text string) []Update {
	out := []Update{}
	for _, line := range lines(text) {
		if m := porcelainLine.FindStringSubmatch(line); m != nil {
			out = append(out, Update{Flag: m[1], Src: m[2], Dst: m[3]})
		}
	}
	return out
}

// DecidePush passes a push when nothing it updates is main, or when it fast-forwards main with tracker state only.
func DecidePush(f PushFacts) Decision {
	for _, u := range f.Updates {
		if u.Dst != "refs/heads/main" {
			continue
		}
		if u.Flag == "-" || u.Src == "(delete)" || u.Src == "" {
			return refuse("git push would delete main")
		}
		// never a rewind of main, however spelled (code review 001 F3): a forced update is refused here, and the
		// check refuses a source that does not descend from the freshly fetched main
		if u.Flag == "+" {
			return refuse("git push would rewrite main (a forced update): main only moves forward")
		}
		if why := f.Check(u.Src); why != "" {
			return refuse(fmt.Sprintf("git push to main refused: %s (open a pull request; only ./zn publishes to main)", why))
		}
	}
	return ok
}

// ghValue names gh's global options that take a value before the command.
var ghValue = map[string]bool{"-R": true, "--repo": true, "--hostname": true}

var ghAttached = regexp.MustCompile(`(?s)^(--repo=|--hostname=|-R.)`)

// GHAllowed is the exact c0117 allow-list: the gh commands, and their subcommands, a dispatched agent may run (the
// skills' own: tests walk them); everything else is refused, and `gh api` is judged by its endpoint and method.
var GHAllowed = map[string]map[string]bool{
	"pr": {
		"create": true, "view": true, "comment": true, "ready": true, "edit": true,
		"list": true, "checks": true, "diff": true, "status": true, "close": true,
	},
	"issue":    {"view": true, "list": true, "comment": true},
	"run":      {"view": true, "list": true, "watch": true, "rerun": true, "download": true},
	"workflow": {"run": true, "view": true, "list": true},
	"release":  {"download": true, "view": true, "list": true},
	"repo":     {"view": true},
	"auth":     {"status": true},
	"api":      {},
}

// APIWrites are the `gh api` write endpoints a dispatched agent may use (a PR or issue comment); any other write is
// refused. Owner and repository are matched as GitHub names them, so no `?` or `#` rides in a segment (code review 003
// F3); gh's own {owner} and {repo} placeholders are read as names before matching.
var APIWrites = []*regexp.Regexp{
	regexp.MustCompile(`^/?repos/[A-Za-z0-9._-]+/[A-Za-z0-9._-]+/issues/[0-9]+/comments$`),
	regexp.MustCompile(`^/?repos/[A-Za-z0-9._-]+/[A-Za-z0-9._-]+/pulls/[0-9]+/comments$`),
}

// SplitGH returns gh's words after its global options, with an alias expanded by aliases (name -> expansion words).
func SplitGH(args []string, aliases map[string][]string) []string {
	words := []string{}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if ghValue[a] {
			i++
		} else if !ghAttached.MatchString(a) {
			words = append(words, args[i:]...)
			break
		}
	}
	if len(words) > 0 {
		if expansion, found := aliases[words[0]]; found {
			out := append([]string{}, expansion...)
			return append(out, words[1:]...)
		}
	}
	return words
}

// apiKind is what a value-taking `gh api` option's value is.
type apiKind int

const (
	apiMethod apiKind = iota + 1
	apiField
	apiOther
)

// apiValue names `gh api`'s value-taking options by what their value is (code review 001 F4: an option's value is
// never taken for the endpoint); apiFlags take none; any other option is refused (fail closed), never guessed.
var apiValue = map[string]apiKind{
	"-X": apiMethod, "--method": apiMethod,
	"-F": apiField, "--field": apiField, "-f": apiField, "--raw-field": apiField, "--input": apiField,
	"-H": apiOther, "--header": apiOther, "-q": apiOther, "--jq": apiOther, "-t": apiOther, "--template": apiOther,
	"-p": apiOther, "--preview": apiOther, "--hostname": apiOther, "--cache": apiOther,
}

var apiFlags = map[string]bool{"-i": true, "--include": true, "--paginate": true, "--silent": true, "--slurp": true, "--verbose": true}

var (
	apiLong     = regexp.MustCompile(`(?s)^(--[^=]+)=(.*)$`)
	apiReadBody = regexp.MustCompile(`(?s)^[^=]*=@`)
)

func apiDecision(rest []string) Decision {
	endpoint, query, unseen := "", "", ""
	method, hasMethod, fields, hasUnseen := "", false, false, false
	for i := 0; i < len(rest); i++ {
		a := rest[i]
		if strings.HasPrefix(a, "-") && a != "-" {
			// the option's name and its value: `--name=value`, `-Xvalue`, or the next word
			name, value, hasValue := a, "", false
			if m := apiLong.FindStringSubmatch(a); m != nil {
				name, value, hasValue = m[1], m[2], true
			} else if a[1] != '-' && len(a) > 2 {
				name, value, hasValue = a[:2], a[2:], true
			}
			if kind, known := apiValue[name]; known {
				if !hasValue {
					if i+1 < len(rest) {
						value = rest[i+1]
					}
					i++
				}
				switch kind {
				case apiMethod:
					method, hasMethod = asciiUpper(value), true
				case apiField:
					fields = true
					// a body gh reads itself (code review 002 F2): `--input <file|->`, a field `key=@file` or `key=@-`
					if name == "--input" || apiReadBody.MatchString(value) {
						unseen, hasUnseen = name+" "+value, true
					}
					if strings.HasPrefix(value, "query=") {
						query = value
					}
				}
			} else if !(apiFlags[name] && !hasValue) {
				return refuse(fmt.Sprintf("gh api option %s is not one the wrapper knows: refused (fail closed)", a))
			}
		} else if endpoint == "" {
			endpoint = a
		} else {
			return refuse(fmt.Sprintf("gh api with two endpoints (%s, %s) refused", endpoint, a))
		}
	}
	if endpoint == "graphql" {
		// the wrapper judges only the query it can read: a body gh reads from a file or stdin is refused (fail closed)
		if hasUnseen {
			return refuse(fmt.Sprintf("gh api graphql with a body gh reads itself (%s) is refused under the dispatcher: pass the query inline", unseen))
		}
		if strings.Contains(asciiLower(query), "mutation") {
			return refuse("gh api graphql mutations are refused under the dispatcher")
		}
		return ok
	}
	writes := (hasMethod && method != "GET") || (!hasMethod && fields)
	if !writes {
		return ok
	}
	named := strings.ReplaceAll(strings.ReplaceAll(endpoint, "{owner}", "owner"), "{repo}", "repo")
	for _, pattern := range APIWrites {
		if pattern.MatchString(named) && (!hasMethod || method == "POST") {
			return ok
		}
	}
	return refuse(fmt.Sprintf("gh api write to %s refused: only PR and issue comments are an agent's to write", endpoint))
}

// DecideGH passes the gh commands of GHAllowed (and help), after gh's global options and an alias of aliases; `gh api`
// passes reads, comments and GraphQL queries it can read.
func DecideGH(args []string, aliases map[string][]string) Decision {
	words := SplitGH(args, aliases)
	if len(words) == 0 {
		return ok
	}
	command := words[0]
	if command == "--help" || command == "--version" || command == "help" {
		return ok
	}
	allowed, found := GHAllowed[command]
	if !found {
		return refuse(fmt.Sprintf("gh %s is not a dispatched agent's (the dispatcher merges; zz-rules, Dispatch)", command))
	}
	if command == "api" {
		return apiDecision(words[1:])
	}
	sub := ""
	if len(words) > 1 {
		sub = words[1]
	}
	if len(words) < 2 || !allowed[sub] {
		return refuse(fmt.Sprintf("gh %s %s is not a dispatched agent's (the dispatcher merges; zz-rules, Dispatch)", command, sub))
	}
	return ok
}

var (
	ghAliasLine  = regexp.MustCompile(`(?s)^[ \t\n\v\f\r]*([^: \t\n\v\f\r]+):[ \t\n\v\f\r]*(.*?)[ \t\n\v\f\r]*$`)
	singleQuoted = regexp.MustCompile(`(?s)^'(.*)'$`)
)

// ParseGHAliases reads `gh alias list`'s lines (`name: expansion`) as words; an alias that runs a shell (`!…`) expands
// to `!`.
func ParseGHAliases(text string) map[string][]string {
	out := map[string][]string{}
	for _, line := range lines(text) {
		m := ghAliasLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		name, expansion := m[1], m[2]
		if strings.HasPrefix(expansion, "!") {
			out[name] = []string{"!"}
			continue
		}
		out[name] = strings.Split(singleQuoted.ReplaceAllString(expansion, "$1"), " ")
	}
	return out
}

// lines splits text on newlines, dropping empty lines (Lua's gmatch "[^\n]+").
func lines(text string) []string {
	out := []string{}
	for _, l := range strings.Split(text, "\n") {
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}

func asciiUpper(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'a' && c <= 'z' {
			b[i] = c - 'a' + 'A'
		}
	}
	return string(b)
}

func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c - 'A' + 'a'
		}
	}
	return string(b)
}
