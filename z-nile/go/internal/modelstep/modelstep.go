package modelstep

import (
	"context"
	"crypto/rand"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// ModelSpec is the model an activity resolved to and the limits it runs under.
type ModelSpec struct {
	CLI, Runtime, Model, Effort     string
	MaxTokens, MaxCalls, MaxMinutes int
}

// Settings are the stall limits of .models.toml's [dispatch] table.
type Settings struct{ StallSeconds, ToolSeconds int }

// Attempt is one call of a CLI and what it cost.
type Attempt struct {
	Spec    ModelSpec
	Outcome string
	Detail  string
	Tokens  int
	CostUSD float64
	Wall    *float64
	CPU     *float64
	Prose   string
}

// DriveRequest is one activity's one try on the CLI that runs it.
type DriveRequest struct {
	Spec       ModelSpec
	Settings   Settings
	Prompt     string
	Cwd        string
	StateDir   string
	Path       string                  // where the CLI is looked for
	Env        []string                // the CLI's environment, completed with Path, ZN_CLI and the runtime's StepEnv
	HardCapUSD float64                 // request-time USD hard cap; 0 is none
	Pricing    *Pricing                // optional per-token USD rates
	Guard      func(bin string) string // why this binary may not start, or ""
	Accept     func(prose string) bool // whether an ok answer is usable
	FilesOnly  bool                    // start the CLI with its tools limited to reading and editing files in Cwd
}

// Driven is how the try ended.
type Driven struct {
	Outcome  string
	Detail   string
	Model    string
	Prose    string
	Attempts []Attempt
}

// SpecID is the model as a spend row names it.
func SpecID(s ModelSpec) string {
	if s.Effort != "" {
		return s.Model + "-" + s.Effort
	}
	return s.Model
}

// ResolveBin is the real path of name's executable on pathEnv, or "".
func ResolveBin(name, pathEnv string) string {
	for _, dir := range candidates(name, pathEnv) {
		info, err := os.Stat(dir)
		if err != nil || info.IsDir() || info.Mode().Perm()&0o111 == 0 {
			continue
		}
		if abs, err := filepath.Abs(dir); err == nil {
			dir = abs
		}
		if real, err := filepath.EvalSymlinks(dir); err == nil {
			return real
		}
		return dir
	}
	return ""
}

func candidates(name, pathEnv string) []string {
	if name == "" {
		return nil
	}
	if strings.Contains(name, "/") {
		return []string{name}
	}
	var out []string
	for _, dir := range filepath.SplitList(pathEnv) {
		out = append(out, filepath.Join(dir, name))
	}
	return out
}

// NewSession is a fresh random UUID.
func NewSession() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // never fails: crypto/rand ends the program when the system has no randomness
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// WithEnv is env with each name of set at its new value.
func WithEnv(env []string, set map[string]string) []string {
	out := make([]string, 0, len(env)+len(set))
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		if _, replaced := set[name]; !replaced {
			out = append(out, kv)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(set)) {
		out = append(out, name+"="+set[name])
	}
	return out
}

// Launch runs one CLI under supervision and also returns the lines it printed.
func Launch(ctx context.Context, req RunRequest) (RunResult, string) {
	var lines []string
	feed, onLine := req.Adapter.Feed, req.OnLine
	req.Adapter.Feed = func(acc *Acc, line string) {
		lines = append(lines, line)
		feed(acc, line)
		if onLine != nil && acc.Note != "" {
			onLine(acc.Note, acc.Live)
		}
	}
	res := Run(ctx, req)
	return res, strings.Join(lines, "\n")
}

// Drive makes the one try of an activity on the CLI that runs it: no fallback and no other CLI. A missing CLI, a refusal, a
// failure, no quota, a stall, a cap or a stop each end it with their own outcome.
func Drive(ctx context.Context, d DriveRequest) Driven {
	spec := d.Spec
	one := func(a Attempt, prose string) Driven {
		a.Spec, a.Prose = spec, prose
		return Driven{Outcome: a.Outcome, Detail: a.Detail, Model: SpecID(spec), Prose: prose, Attempts: []Attempt{a}}
	}
	adapter, err := Get(spec.Runtime)
	if err != nil {
		return one(Attempt{Outcome: "failed", Detail: err.Error()}, "")
	}
	if d.FilesOnly && !adapter.FilesOnly {
		return one(Attempt{Outcome: "failed", Detail: fmt.Sprintf("the %s CLI cannot confine its tools to its folder", spec.CLI)}, "")
	}
	probeArgv := adapter.Argv(Request{Prompt: d.Prompt, Model: spec.Model, Effort: spec.Effort, Cwd: d.Cwd, Session: NewSession(), FilesOnly: d.FilesOnly})
	bin := ResolveBin(probeArgv[0], d.Path)
	if bin == "" {
		return one(Attempt{Outcome: "missing", Detail: fmt.Sprintf("%s is not installed (the %s CLI)", probeArgv[0], spec.CLI)}, "")
	}
	if d.Guard != nil {
		if why := d.Guard(bin); why != "" {
			return one(Attempt{Outcome: "failed", Detail: why}, "")
		}
	}
	set := map[string]string{"PATH": d.Path, "ZN_CLI": spec.CLI}
	for name, value := range StepEnv[spec.Runtime] {
		set[name] = value
	}
	env := WithEnv(d.Env, set)
	maxAttempts := 1
	if spec.Runtime == "claude-cli" {
		maxAttempts += ClaudeSchemaRetryLimit
	}
	attempts := make([]Attempt, 0, maxAttempts)
	var last Attempt
	var lastText string
	for attemptIdx := 1; attemptIdx <= maxAttempts; attemptIdx++ {
		argv := adapter.Argv(Request{Prompt: d.Prompt, Model: spec.Model, Effort: spec.Effort, Cwd: d.Cwd, Session: NewSession(), FilesOnly: d.FilesOnly})
		// the resolved file runs under the CLI's own name: the session-end reaper knows a session's process by it
		req := RunRequest{
			Argv: argv, Program: bin, Cwd: d.Cwd, Env: env, Adapter: adapter, Cap: spec.MaxTokens,
			HardCapUSD: d.HardCapUSD, Pricing: d.Pricing,
			StallSeconds: d.Settings.StallSeconds, ToolSeconds: d.Settings.ToolSeconds, StateDir: filepath.Join(d.StateDir, strconv.Itoa(attemptIdx)),
		}
		if adapter.CallCapped {
			req.MaxCalls, req.MaxSeconds = spec.MaxCalls, spec.MaxMinutes*60
		}
		res, text := Launch(ctx, req)
		a := Attempt{Spec: spec, Outcome: string(res.Outcome), Detail: res.Detail, Tokens: res.Tokens, CostUSD: res.CostUSD, Wall: res.Wall, CPU: res.CPU, Prose: text}
		if a.Outcome == "ok" && d.Accept != nil && !d.Accept(text) {
			a.Outcome, a.Detail = "failed", "the answer was not in the required shape"
		}
		if a.Outcome == "quota" {
			a.Detail = fmt.Sprintf("%s is out of quota (%s)", spec.CLI, a.Detail)
		}
		attempts = append(attempts, a)
		last, lastText = a, text
		if spec.Runtime != "claude-cli" || a.Outcome != OutcomeSchemaEnforcementFailed || attemptIdx > ClaudeSchemaRetryLimit {
			break
		}
	}
	return Driven{Outcome: last.Outcome, Detail: last.Detail, Model: SpecID(spec), Prose: lastText, Attempts: attempts}
}
