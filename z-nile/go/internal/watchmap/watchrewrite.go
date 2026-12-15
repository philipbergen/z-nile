package watchmap

import (
	"fmt"
	"regexp"
	"strings"

	"znile/internal/projects"
)

const (
	enginePath     = "z-nile/engine"
	mainPath       = "z-nile/engine/main.luau"
	cmdPrefix      = "z-nile/engine/cmd/"
	workerLivePath = "z-nile/engine/workerlive.luau"
)

// WholeEngineWatches are the watch files whose specs read all of z-nile/engine as text rather than run one command.
var WholeEngineWatches = map[string]bool{
	"z-nile/tests/tooling/repo-fence.watch.txt":    true,
	"z-nile/tests/acceptance/c0077/watch.txt":      true,
	"z-nile/tests/acceptance/c0081/watch.txt":      true,
	"z-nile/tests/acceptance/c0191/watch.txt":      true,
	"z-nile/tests/acceptance/d0297/watch.txt":      true,
	"z-nile/tests/meta/architecture.watch.txt":     true,
	"z-nile/tests/meta/scanning-loops.watch.txt":   true,
	"z-nile/tests/tooling/light-publish.watch.txt": true,
}

// TracedWatch is what one watch file's rewrite is planned from.
type TracedWatch struct {
	WatchPath, SpecPath    string
	CurrentPaths           []string
	TracedCommands         []string
	CoreClosure            []string
	EngineClosures         map[string][]string
	AllEngineFiles, Quoted []string
	Registry               *projects.Registry
}

var (
	quotedForms = []*regexp.Regexp{doubleQuoted, regexp.MustCompile(`'([^'\n]+)'`), regexp.MustCompile("`([^`\n]+)`")}
	cmdLiterals = []*regexp.Regexp{regexp.MustCompile(`"([a-z][a-z-]*)"`), regexp.MustCompile(`'([a-z][a-z-]*)'`)}
	anyCommand  = regexp.MustCompile(`(?:z-nile/engine/cmd/|^engine/cmd/)\{[^}]+\}\.luau$`)
	leadingHole = regexp.MustCompile(`^\{[^}]+\}/`)
	commandName = regexp.MustCompile(`^[a-z][a-z-]*$`)
)

// EngineRefs is the engine files a spec's string literals name: a leading `{...}/` is dropped, `engine/...` is
// `z-nile/engine/...`, and an interpolated command file stands for every command the spec quotes.
func EngineRefs(specText string, engineFiles map[string]bool) []string {
	out := []string{}
	add := func(file string) {
		if engineFiles[file] {
			out = append(out, file)
		}
	}
	anyCmd := false
	for _, re := range quotedForms {
		for _, m := range re.FindAllStringSubmatch(specText, -1) {
			if anyCommand.MatchString(m[1]) {
				anyCmd = true
				continue
			}
			lit := leadingHole.ReplaceAllString(m[1], "")
			if strings.HasPrefix(lit, "engine/") {
				lit = "z-nile/" + lit
			}
			add(lit)
		}
	}
	for i := 0; anyCmd && i < len(cmdLiterals); i++ {
		for _, m := range cmdLiterals[i].FindAllStringSubmatch(specText, -1) {
			add(cmdPrefix + m[1] + ".luau")
		}
	}
	return Unique(out)
}

// ParseTrace reads `tests/run --trace-out`: `<spec>\t<comma-separated commands, or ->` lines.
func ParseTrace(text string) (map[string][]string, error) {
	out := map[string][]string{}
	for i, line := range strings.Split(text, "\n") {
		if line == "" {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) != 2 || fields[0] == "" || fields[1] == "" {
			return nil, fmt.Errorf("line %d: malformed trace line", i+1)
		}
		cmds := []string{}
		if fields[1] != "-" {
			cmds = strings.Split(fields[1], ",")
		}
		for _, name := range cmds {
			if !commandName.MatchString(name) {
				return nil, fmt.Errorf("line %d: invalid command name \"%s\"", i+1, name)
			}
		}
		out[fields[0]] = Unique(cmds)
	}
	return out, nil
}

// CoreClosure is the sources every command runs through: main.luau's requires without the command modules and
// workerlive.luau.
func CoreClosure(g Graph) []string {
	seen := map[string]bool{}
	for stack := []string{mainPath}; len(stack) > 0; {
		node := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if seen[node] || node == workerLivePath || strings.HasPrefix(node, cmdPrefix) {
			continue
		}
		seen[node] = true
		stack = append(stack, g.Deps[node]...)
	}
	return sourcesIn(seen)
}

// CommandClosure is the sources one command's module requires, itself included; false when the module is not there.
func CommandClosure(g Graph, command string) ([]string, bool) {
	entry := cmdPrefix + command + ".luau"
	if _, ok := g.Deps[entry]; !ok {
		return nil, false
	}
	return sourcesIn(g.Closure(entry)), true
}

func sourcesIn(set map[string]bool) []string {
	out := []string{}
	for p := range set {
		out = append(out, p)
	}
	return SourceOf(out)
}

// RewriteTraced is a watch file's paths with main.luau replaced by what its specs were traced to run. An unknown traced
// command refuses the rewrite.
func RewriteTraced(in TracedWatch) ([]string, error) {
	paths := []string{}
	for _, p := range in.CurrentPaths {
		if p != mainPath {
			paths = append(paths, p)
		}
	}
	if WholeEngineWatches[in.WatchPath] {
		paths = append(paths, in.AllEngineFiles...)
	}
	for _, c := range in.TracedCommands {
		paths = append(paths, in.CoreClosure...)
		if c == "usage" {
			continue
		}
		closure, ok := in.EngineClosures[c]
		if !ok {
			return nil, fmt.Errorf("unknown traced command: %s", c)
		}
		paths = append(paths, closure...)
	}
	kept := ForSuite(in.SpecPath, append(paths, in.Quoted...), in.Registry)
	if len(kept) == 0 {
		return []string{mainPath}, nil
	}
	return kept, nil
}

// FilterMultiCmdSources narrows a layer's sources for one watch file. A layer that touches more than half of the
// totalCmds command modules is a sweep: a file outside WholeEngineWatches and the acceptance folders then keeps only the
// command modules it already watches or its spec names. Any other layer keeps every source.
func FilterMultiCmdSources(watchPath string, existingPaths, sources []string, allowedCmds map[string]bool, totalCmds int) []string {
	cmds := 0
	for _, s := range sources {
		if strings.HasPrefix(s, cmdPrefix) {
			cmds++
		}
	}
	if cmds <= 1 || cmds*2 <= totalCmds || WholeEngineWatches[watchPath] || watchPath == "watch.txt" || strings.HasSuffix(watchPath, "/watch.txt") {
		return sources
	}
	keep := map[string]bool{}
	for _, p := range existingPaths {
		keep[p] = true
	}
	out := []string{}
	for _, s := range sources {
		if !strings.HasPrefix(s, cmdPrefix) || keep[s] || allowedCmds[s] {
			out = append(out, s)
		}
	}
	return out
}
