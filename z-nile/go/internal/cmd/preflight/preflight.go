// Package preflight is what `./zn finish` runs before its own specs (c0466): the static gate, the watch files, `zn
// --help` and the guard specs, in one order. `zn preflight` runs the same steps by hand. It ports
// z-nile/engine/preflight.luau.
package preflight

import (
	"context"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/cmd/trace"
	"znile/internal/cmd/watchcheck"
)

// Step is one ordered preflight step. Kind is static, watch-check, zn-help or spec; Path is a spec's, from the top.
type Step struct {
	Name, Kind, Path string
}

// notStarted is the gate's and the runner's exit code when they wait for a lock: nothing ran.
const notStarted = 75

const promoted = "z-nile/tests/" + "acceptance/"

var order = []Step{
	{Name: "static", Kind: "static"},
	{Name: "watch-check", Kind: "watch-check"},
	{Name: "zn-help", Kind: "zn-help"},
	{Name: "scanning-loops", Kind: "spec", Path: "z-nile/tests/meta/scanning-loops.spec.luau"},
	{Name: "c0193-tree", Kind: "spec", Path: promoted + "c0193/tree.spec.luau"},
	{Name: "c0077-cache-paths", Kind: "spec", Path: promoted + "c0077/cache-paths.spec.luau"},
	{Name: "repo-fence", Kind: "spec", Path: "z-nile/tests/tooling/repo-fence.spec.luau"},
	{Name: "gatequeue", Kind: "spec", Path: "z-nile/tests/tooling/gatequeue.spec.luau"},
}

// Steps is a copy of the ordered steps.
func Steps() []Step { return slices.Clone(order) }

// RunSteps runs every step in order through exec and is the first failing step's name, or empty when all pass.
func RunSteps(exec func(Step) bool) string {
	for _, step := range order {
		if !exec(step) {
			return step.Name
		}
	}
	return ""
}

// Split parts specs into those still to run and satisfied, the paths from the top of the guard specs that the steps named
// in green already ran. prefix is the home the specs are relative to ("z-nile/").
func Split(specs, green []string, prefix string) (remaining, satisfied []string) {
	covered := map[string]bool{}
	for _, step := range order {
		if step.Path != "" && slices.Contains(green, step.Name) {
			covered[step.Path] = true
		}
	}
	for _, spec := range specs {
		switch {
		case covered[spec]:
			satisfied = append(satisfied, spec)
		case covered[prefix+spec]:
			satisfied = append(satisfied, prefix+spec)
		default:
			remaining = append(remaining, spec)
		}
	}
	return remaining, satisfied
}

// LeftOver is Split's specs still to run.
func LeftOver(specs, green []string, prefix string) []string {
	remaining, _ := Split(specs, green, prefix)
	return remaining
}

// MergeResults adds preText's results of the satisfied specs to resText, whose own results win.
func MergeResults(preText, resText string, satisfied []string) string {
	pre, problem := trace.ParseResults(preText)
	if len(satisfied) == 0 || problem != "" {
		return resText
	}
	merged, _ := trace.ParseResults(resText) // an unreadable text has no results to keep, as in the original
	if merged == nil {
		merged = map[string]map[string]bool{}
	}
	for _, spec := range satisfied {
		if cases, ok := pre[spec]; ok && merged[spec] == nil {
			merged[spec] = cases
		}
	}
	var recorded []trace.RecordedSpec
	for spec, cases := range merged {
		recorded = append(recorded, trace.RecordedSpec{Spec: spec, Cases: slices.Sorted(maps.Keys(cases))})
	}
	return trace.RenderResults(recorded)
}

// Label is a step's status or refusal under its name.
func Label(name, why string) string { return "preflight " + name + ": " + why }

// Skip reports whether finish leaves preflight out: inside a promoted spec's run.
func Skip(doneGate string) bool { return doneGate == "promoted" }

// Run is `zn preflight [--list]`: it prints the steps, or runs them from the top and stops at the first that fails. It
// exits 75 when that step only waits for a lock, and 2 on a bad command line.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	e := env.Normalized()
	if len(args) == 1 && args[0] == "--list" {
		for _, step := range order {
			fmt.Fprintln(e.Stdout, strings.TrimRight(strings.Join([]string{step.Name, step.Kind, step.Path}, "\t"), "\t"))
		}
		return 0
	}
	if len(args) > 0 {
		fmt.Fprintf(e.Stderr, "preflight: unknown argument %s (usage: zn preflight [--list])\n", args[0])
		return 2
	}
	code := 0
	if failed := RunSteps(func(step Step) bool {
		code = runStep(ctx, e, step)
		return code == 0
	}); failed != "" {
		why := "failed"
		if code == notStarted {
			why = "waiting for the gate queue"
		} else {
			code = 1
		}
		fmt.Fprintln(e.Stderr, Label(failed, why))
	}
	return code
}

// runStep is one step's exit code.
func runStep(ctx context.Context, env guardutil.Env, step Step) int {
	switch step.Kind {
	case "static":
		return start(ctx, env, env.RepoRoot, env.Stdout, "bash", "z-nile/check.sh", "--static")
	case "watch-check":
		return watchcheck.Run(ctx, env, nil)
	case "zn-help":
		return start(ctx, env, env.RepoRoot, io.Discard, "./zn", "--help")
	default:
		return start(ctx, env, env.RepoRoot+"/z-nile", env.Stdout, "lune", "run", "tests/run", "--", strings.TrimPrefix(step.Path, "z-nile/"))
	}
}

// start runs a command in dir, found on the PATH of env, and is its exit code; 1 when it could not start.
func start(ctx context.Context, env guardutil.Env, dir string, stdout io.Writer, name string, args ...string) int {
	cmd, err := stateutil.CommandInEnv(ctx, dir, env.Environ, name, args...)
	if err != nil {
		fmt.Fprintf(env.Stderr, "preflight: %v\n", err)
		return 1
	}
	cmd.Stdout, cmd.Stderr = stdout, env.Stderr
	if err := cmd.Run(); err != nil {
		if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() <= 0 {
			fmt.Fprintf(env.Stderr, "preflight: %s: %v\n", name, err)
			return 1
		}
		return cmd.ProcessState.ExitCode()
	}
	return 0
}
