// Package eval implements the `./zn eval` command.
package eval

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/doctor"
	"znile/internal/cmd/guardutil"
	"znile/internal/eval"
	"znile/internal/fsx"
)

const usageText = `usage: zn eval <target> [--trials N] [--model <alias>]... [--holdout] [--cli <name>] [--judge-cli <name>]...
                 [--case <glob>] [--parallel N] [--dry-run]
       zn eval calibrate <target> [--holdout] [--model <alias>] [--cli <name>] [--judge-cli <name>]...
                 [--parallel N] [--seed <text>] [--dry-run]
       zn eval optimize <target> --max-cost <tokens> [--max-iters N] [--trials N] [--model <alias>]
                 [--proposer <alias>] [--proposer-cli <name>] [--cli <name>] [--judge-cli <name>]...
                 [--parallel N] [--dry-run]
       zn eval <target> --ablate <"<heading line>"|lessons> [--trials N] [--model <alias>]... [--holdout]
                 [--cli <name>] [--judge-cli <name>]... [--case <glob>] [--parallel N] [--dry-run]
       zn eval <target> --ab <ref-a> <ref-b> [--trials N] [--model <alias>]... [--holdout]
                 [--cli <name>] [--judge-cli <name>]... [--case <glob>] [--parallel N] [--seed <text>] [--dry-run]
       zn eval <target> --relock --reason "<why>"
       zn eval <target> --set-baseline <report.json>
       zn eval --help

Notes:
  A suite folder named "calibrate" or "optimize" cannot be run by name.
  calibrate needs the owner at a terminal in a worktree and writes z-nile/evals/<target>.calibration.md.
  optimize edits one skill's SKILL.md inside a worktree (refused in the main checkout and when ZN_DISPATCH is set);
    the proposer may only read and edit files in its own folder, and cost growth is bounded by optimize_cost_margin in grader.md.
  optimize logs to .cache/evals/<target>/optimize-<date>.md and offers branch eval-optimize/<target>-<stamp> (never pushes).
  --ablate writes .cache/evals/<target>/ablate/<stamp>-<split>/report.md and report.json.
  --ab writes .cache/evals/<target>/ab/<stamp>-<split>/report.md and report.json.

Environment:
  ZN_EVAL_WORK_ROOT  override the trial work root (default: $HOME/.cache/zn/eval-work/)

Advice: run evals in a worktree nothing else edits (./zn worktree) so another session's
changes cannot trip the repository guard.
`

const (
	exitOK       = 0
	exitRegress  = 1
	exitUsage    = 2
	exitRefused  = 3
	exitError    = 4
	exitTripwire = 5
)

type parsedArgs struct {
	help        bool
	calibrate   bool
	optimize    bool
	target      string
	trials      int
	trialsSet   bool
	parallel    int
	parallelSet bool
	models      []string
	holdout     bool
	cliFlag     string
	judgeCLIs   []string
	caseGlob    string
	dryRun      bool
	relock      bool
	reason      string
	setBaseline string
	ablate      string
	ablateSet   bool
	abRefA      string
	abRefB      string
	abSet       bool
	seed        string
	seedSet     bool
	maxCost     int
	maxCostSet  bool
	maxIters    int
	maxItersSet bool
	proposer    string
	proposerCLI string
}

func parseArgs(args []string) (parsedArgs, error) {
	p := parsedArgs{trials: 3, parallel: 2, maxIters: 10}
	seen := map[string]bool{}
	setOnce := func(flag string) error {
		if seen[flag] {
			return fmt.Errorf("flag %s given more than once", flag)
		}
		seen[flag] = true
		return nil
	}
	nextVal := func(i int, flag string) (string, int, error) {
		if i+1 >= len(args) {
			return "", i, fmt.Errorf("flag %s requires a value", flag)
		}
		return args[i+1], i + 1, nil
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--help" || arg == "-h" {
			p.help = true
			return p, nil
		}
		if !strings.HasPrefix(arg, "--") {
			if p.target == "" && !p.calibrate && !p.optimize && arg == "calibrate" {
				p.calibrate = true
				continue
			}
			if p.target == "" && !p.calibrate && !p.optimize && arg == "optimize" {
				p.optimize = true
				continue
			}
			if p.target != "" {
				return p, fmt.Errorf("unexpected extra argument %q", arg)
			}
			p.target = arg
			continue
		}
		var val string
		var err error
		switch arg {
		case "--trials":
			if err = setOnce(arg); err != nil {
				return p, err
			}
			val, i, err = nextVal(i, arg)
			if err != nil {
				return p, err
			}
			n, cerr := strconv.Atoi(val)
			if cerr != nil || n < 1 || n > 20 {
				return p, fmt.Errorf("--trials must be an integer in 1..20, got %q", val)
			}
			p.trials, p.trialsSet = n, true
		case "--parallel":
			if err = setOnce(arg); err != nil {
				return p, err
			}
			val, i, err = nextVal(i, arg)
			if err != nil {
				return p, err
			}
			n, cerr := strconv.Atoi(val)
			if cerr != nil || n < 1 || n > 8 {
				return p, fmt.Errorf("--parallel must be an integer in 1..8, got %q", val)
			}
			p.parallel, p.parallelSet = n, true
		case "--model":
			val, i, err = nextVal(i, arg)
			if err != nil {
				return p, err
			}
			if !slices.Contains(guardutil.Aliases, val) {
				return p, fmt.Errorf("--model must be one of %s, got %q", strings.Join(guardutil.Aliases, ", "), val)
			}
			if slices.Contains(p.models, val) {
				return p, fmt.Errorf("duplicate --model %s", val)
			}
			p.models = append(p.models, val)
		case "--holdout":
			if err = setOnce(arg); err != nil {
				return p, err
			}
			p.holdout = true
		case "--dry-run":
			if err = setOnce(arg); err != nil {
				return p, err
			}
			p.dryRun = true
		case "--cli":
			if err = setOnce(arg); err != nil {
				return p, err
			}
			val, i, err = nextVal(i, arg)
			if err != nil {
				return p, err
			}
			p.cliFlag = val
		case "--judge-cli":
			val, i, err = nextVal(i, arg)
			if err != nil {
				return p, err
			}
			p.judgeCLIs = append(p.judgeCLIs, val)
		case "--case":
			if err = setOnce(arg); err != nil {
				return p, err
			}
			val, i, err = nextVal(i, arg)
			if err != nil {
				return p, err
			}
			p.caseGlob = val
		case "--ablate":
			if err = setOnce(arg); err != nil {
				return p, err
			}
			val, i, err = nextVal(i, arg)
			if err != nil {
				return p, err
			}
			if val != "lessons" && !strings.HasPrefix(val, "#") {
				return p, fmt.Errorf("--ablate must be a heading line starting with # or lessons, got %q", val)
			}
			p.ablate, p.ablateSet = val, true
		case "--ab":
			if err = setOnce(arg); err != nil {
				return p, err
			}
			if i+2 >= len(args) {
				return p, fmt.Errorf("flag --ab requires two refs: --ab <ref-a> <ref-b>")
			}
			refA, refB := args[i+1], args[i+2]
			if strings.HasPrefix(refA, "--") || strings.HasPrefix(refB, "--") {
				return p, fmt.Errorf("flag --ab requires two refs not starting with --")
			}
			i += 2
			p.abRefA, p.abRefB, p.abSet = refA, refB, true
		case "--seed":
			if err = setOnce(arg); err != nil {
				return p, err
			}
			val, i, err = nextVal(i, arg)
			if err != nil {
				return p, err
			}
			if !eval.ValidSeed(val) {
				return p, fmt.Errorf("--seed must match ^[A-Za-z0-9._-]{1,64}$, got %q", val)
			}
			p.seed, p.seedSet = val, true
		case "--relock":
			if err = setOnce(arg); err != nil {
				return p, err
			}
			p.relock = true
		case "--reason":
			if err = setOnce(arg); err != nil {
				return p, err
			}
			val, i, err = nextVal(i, arg)
			if err != nil {
				return p, err
			}
			p.reason = val
		case "--set-baseline":
			if err = setOnce(arg); err != nil {
				return p, err
			}
			val, i, err = nextVal(i, arg)
			if err != nil {
				return p, err
			}
			p.setBaseline = val
		case "--max-cost":
			if err = setOnce(arg); err != nil {
				return p, err
			}
			val, i, err = nextVal(i, arg)
			if err != nil {
				return p, err
			}
			n, cerr := strconv.ParseInt(val, 10, 64)
			if cerr != nil || n < 1 || n > 1000000000000 {
				return p, fmt.Errorf("--max-cost must be an integer in 1..1000000000000, got %q", val)
			}
			p.maxCost, p.maxCostSet = int(n), true
		case "--max-iters":
			if err = setOnce(arg); err != nil {
				return p, err
			}
			val, i, err = nextVal(i, arg)
			if err != nil {
				return p, err
			}
			n, cerr := strconv.Atoi(val)
			if cerr != nil || n < 1 || n > 100 {
				return p, fmt.Errorf("--max-iters must be an integer in 1..100, got %q", val)
			}
			p.maxIters, p.maxItersSet = n, true
		case "--proposer":
			if err = setOnce(arg); err != nil {
				return p, err
			}
			val, i, err = nextVal(i, arg)
			if err != nil {
				return p, err
			}
			if !slices.Contains(guardutil.Aliases, val) {
				return p, fmt.Errorf("--proposer must be one of %s, got %q", strings.Join(guardutil.Aliases, ", "), val)
			}
			p.proposer = val
		case "--proposer-cli":
			if err = setOnce(arg); err != nil {
				return p, err
			}
			val, i, err = nextVal(i, arg)
			if err != nil {
				return p, err
			}
			if !slices.Contains(guardutil.CLIs, val) {
				return p, fmt.Errorf("--proposer-cli must be one of %s, got %q", strings.Join(guardutil.CLIs, ", "), val)
			}
			p.proposerCLI = val
		default:
			return p, fmt.Errorf("unknown flag %s", arg)
		}
	}
	if p.target == "" {
		return p, fmt.Errorf("missing <target>")
	}
	if p.relock && p.reason == "" {
		return p, fmt.Errorf("--relock requires --reason")
	}
	if !p.relock && seen["--reason"] {
		return p, fmt.Errorf("--reason requires --relock")
	}
	hasRunFlags := p.trialsSet || p.parallelSet || len(p.models) > 0 || p.holdout || p.cliFlag != "" ||
		len(p.judgeCLIs) > 0 || p.caseGlob != "" || p.dryRun
	if p.calibrate {
		if p.trialsSet {
			return p, fmt.Errorf("--trials cannot be used with calibrate")
		}
		if p.caseGlob != "" {
			return p, fmt.Errorf("--case cannot be used with calibrate")
		}
		if len(p.models) > 1 {
			return p, fmt.Errorf("calibrate accepts at most one --model")
		}
		if p.ablateSet || p.abSet || p.relock || p.setBaseline != "" {
			return p, fmt.Errorf("calibrate cannot be combined with --ablate, --ab, --relock or --set-baseline")
		}
	}
	if p.ablateSet && p.abSet {
		return p, fmt.Errorf("--ablate and --ab cannot be used together")
	}
	if p.seedSet && !p.calibrate && !p.abSet {
		return p, fmt.Errorf("--seed can only be used with calibrate or --ab")
	}
	hasOptimizeFlags := p.maxCostSet || p.maxItersSet || p.proposer != "" || p.proposerCLI != ""
	if p.optimize {
		if !p.maxCostSet {
			return p, fmt.Errorf("optimize requires --max-cost <tokens>")
		}
		if len(p.models) > 1 {
			return p, fmt.Errorf("optimize accepts at most one --model")
		}
		if p.holdout || p.caseGlob != "" || p.relock || seen["--reason"] || p.setBaseline != "" || p.ablateSet || p.abSet || p.seedSet {
			return p, fmt.Errorf("optimize cannot be combined with --holdout, --case, --relock, --reason, --set-baseline, --ablate, --ab or --seed")
		}
	} else if hasOptimizeFlags {
		return p, fmt.Errorf("--max-cost, --max-iters, --proposer and --proposer-cli can only be used with optimize")
	}
	if p.relock && (p.setBaseline != "" || p.ablateSet || p.abSet || p.seedSet || hasRunFlags) {
		return p, fmt.Errorf("--relock cannot be combined with other mode or run flags")
	}
	if p.setBaseline != "" && (p.ablateSet || p.abSet || p.seedSet || hasRunFlags) {
		return p, fmt.Errorf("--set-baseline cannot be combined with other mode or run flags")
	}
	return p, nil
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func isWithin(target, dir string) bool {
	ct := filepath.Clean(target)
	cd := filepath.Clean(dir)
	if rt, err := filepath.EvalSymlinks(ct); err == nil {
		ct = filepath.Clean(rt)
	}
	if rd, err := filepath.EvalSymlinks(cd); err == nil {
		cd = filepath.Clean(rd)
	}
	return ct == cd || strings.HasPrefix(ct, cd+string(os.PathSeparator))
}

func resolveWorkRoot(ctx context.Context, env guardutil.Env, checking bool) (string, error) {
	workRoot := cli.EnvLookup(env.Environ, "ZN_EVAL_WORK_ROOT")
	if checking {
		cache := doctor.PhysicalCache(env.RepoRoot)
		if workRoot == "" {
			return "", fmt.Errorf("eval: inside a check run the work root must be under %s: set ZN_EVAL_WORK_ROOT", cache)
		}
		if !filepath.IsAbs(workRoot) || !isWithin(workRoot, cache) {
			return "", fmt.Errorf("eval: inside a check run the work root must be under %s: set ZN_EVAL_WORK_ROOT", cache)
		}
		return workRoot, nil
	}
	if workRoot == "" {
		home := cli.EnvLookup(env.Environ, "HOME")
		if home == "" {
			return "", fmt.Errorf("eval: HOME is unset; set ZN_EVAL_WORK_ROOT")
		}
		workRoot = filepath.Join(home, ".cache", "zn", "eval-work")
	}
	if !filepath.IsAbs(workRoot) {
		return "", fmt.Errorf("eval: ZN_EVAL_WORK_ROOT must be an absolute path, got %q", workRoot)
	}
	_, _, roots, err := eval.CheckoutRoots(ctx, env.RepoRoot, env.Environ)
	if err != nil {
		return "", fmt.Errorf("eval: %w", err)
	}
	for _, root := range roots {
		if isWithin(workRoot, root) {
			return "", fmt.Errorf("eval: the work root %s is inside the checkout %s; trials must start outside every checkout of this repository (unset ZN_EVAL_WORK_ROOT)", workRoot, root)
		}
	}
	return workRoot, nil
}

// Run executes the `./zn eval` command and returns its exit code.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	e := env.Normalized()
	p, err := parseArgs(args)
	if err != nil {
		fmt.Fprintf(e.Stderr, "eval: %v\n%s", err, usageText)
		return exitUsage
	}
	if p.help {
		fmt.Fprint(e.Stdout, usageText)
		return exitOK
	}
	switch {
	case p.relock:
		return runRelock(ctx, e, p)
	case p.setBaseline != "":
		return runSetBaseline(ctx, e, p)
	case p.calibrate:
		return runCalibrate(ctx, e, p)
	case p.optimize:
		return runOptimize(ctx, e, p)
	case p.ablateSet:
		return runAblate(ctx, e, p)
	case p.abSet:
		return runAB(ctx, e, p)
	default:
		return runEval(ctx, e, p)
	}
}

func runRelock(ctx context.Context, env guardutil.Env, p parsedArgs) int {
	if err := cli.RefuseInMainCheckout(ctx, env.RepoRoot, env.Environ, "eval --relock", "", ""); err != nil {
		fmt.Fprintln(env.Stderr, err)
		return exitRefused
	}
	files, err := eval.ReadSuiteFiles(env.RepoRoot, p.target)
	if err != nil {
		fmt.Fprintln(env.Stderr, err)
		return exitRefused
	}
	if _, err := eval.ValidateSuite(ctx, env.RepoRoot, p.target, files, env.Environ); err != nil {
		fmt.Fprintln(env.Stderr, err)
		return exitRefused
	}
	lockPath := filepath.Join(env.RepoRoot, "z-nile", "evals", p.target, "lock.sha256")
	var prev eval.Lock
	if raw, rerr := os.ReadFile(lockPath); rerr == nil {
		prev, err = eval.ParseLock(string(raw), "z-nile/evals/"+p.target+"/lock.sha256")
		if err != nil {
			fmt.Fprintln(env.Stderr, err)
			return exitRefused
		}
	} else if !os.IsNotExist(rerr) {
		fmt.Fprintf(env.Stderr, "eval: z-nile/evals/%s/lock.sha256: %v\n", p.target, rerr)
		return exitRefused
	}
	next, err := eval.Relock(prev, files, time.Now().Format("2006-01-02"), p.reason)
	if err != nil {
		fmt.Fprintln(env.Stderr, err)
		return exitRefused
	}
	if err := fsx.ReplaceFile(lockPath, []byte(next.Render()), 0o644); err != nil {
		fmt.Fprintf(env.Stderr, "eval: writing lock.sha256: %v\n", err)
		return exitRefused
	}
	fmt.Fprintf(env.Stdout, "eval: relocked %s (record %d)\n", p.target, next.Records[len(next.Records)-1].N)
	return exitOK
}

func runSetBaseline(ctx context.Context, env guardutil.Env, p parsedArgs) int {
	if err := cli.RefuseInMainCheckout(ctx, env.RepoRoot, env.Environ, "eval --set-baseline", "", ""); err != nil {
		fmt.Fprintln(env.Stderr, err)
		return exitRefused
	}
	repPath := p.setBaseline
	rawRep, err := os.ReadFile(repPath)
	if err != nil {
		fmt.Fprintf(env.Stderr, "eval: reading %s: %v\n", repPath, err)
		return exitRefused
	}
	rep, err := eval.ReadReport(rawRep)
	if err != nil {
		if strings.Contains(err.Error(), "is an aborted run, not a report") {
			fmt.Fprintf(env.Stderr, "eval: %s is an aborted run, not a report\n", repPath)
		} else {
			fmt.Fprintf(env.Stderr, "eval: %s: %v\n", repPath, err)
		}
		return exitRefused
	}
	s, err := eval.LoadSuite(ctx, env.RepoRoot, p.target, env.Environ)
	if err != nil {
		fmt.Fprintln(env.Stderr, err)
		return exitRefused
	}
	content := eval.ContentDigest(s.Lock)
	if rep.Target == p.target && rep.CaseFilter == "" && rep.LockContent != content {
		hasErr := false
		for _, rec := range rep.Records {
			if rec.Status == "error" {
				hasErr = true
				break
			}
		}
		if !hasErr {
			fmt.Fprintf(env.Stderr, "eval: the report was measured on other cases (record %d)\n", rep.LockRecord)
			return exitRefused
		}
	}
	nextBase, err := eval.SetBaseline(s.Baseline, content, rep)
	if err != nil {
		fmt.Fprintln(env.Stderr, err)
		return exitRefused
	}
	suiteDir := filepath.Join(env.RepoRoot, "z-nile", "evals", p.target)
	files, err := eval.ReadSuiteFiles(env.RepoRoot, p.target)
	if err != nil {
		fmt.Fprintln(env.Stderr, err)
		return exitRefused
	}
	baseBytes := []byte(nextBase.Render())
	files["baseline.md"] = baseBytes
	nextLock, err := eval.Relock(s.Lock, files, time.Now().Format("2006-01-02"), "baseline "+rep.Stamp)
	if err != nil {
		fmt.Fprintln(env.Stderr, err)
		return exitRefused
	}
	if err := fsx.ReplaceFile(filepath.Join(suiteDir, "baseline.md"), baseBytes, 0o644); err != nil {
		fmt.Fprintf(env.Stderr, "eval: writing baseline.md: %v\n", err)
		return exitRefused
	}
	if err := fsx.ReplaceFile(filepath.Join(suiteDir, "lock.sha256"), []byte(nextLock.Render()), 0o644); err != nil {
		fmt.Fprintf(env.Stderr, "eval: writing lock.sha256: %v\n", err)
		return exitRefused
	}
	fmt.Fprintf(env.Stdout, "eval: updated baseline for %s (record %d)\n", p.target, nextLock.Records[len(nextLock.Records)-1].N)
	return exitOK
}

func runEval(ctx context.Context, env guardutil.Env, p parsedArgs) int {
	s, err := eval.LoadSuite(ctx, env.RepoRoot, p.target, env.Environ)
	if err != nil {
		fmt.Fprintln(env.Stderr, err)
		return exitRefused
	}
	split := "cases"
	selected := s.Cases
	if p.holdout {
		split = "holdout"
		selected = s.Holdout
	}
	if p.caseGlob != "" {
		var filtered []eval.Case
		for _, c := range selected {
			ok, merr := path.Match(p.caseGlob, c.ID)
			if merr != nil {
				fmt.Fprintf(env.Stderr, "eval: invalid --case glob %q: %v\n", p.caseGlob, merr)
				return exitRefused
			}
			if ok {
				filtered = append(filtered, c)
			}
		}
		if len(filtered) == 0 {
			fmt.Fprintf(env.Stderr, "eval: --case %q matched no cases in %s\n", p.caseGlob, split)
			return exitRefused
		}
		selected = filtered
	}

	layers, err := guardutil.WalkLayers(env.RepoRoot, ".")
	if err != nil {
		fmt.Fprintf(env.Stderr, "eval: %v\n", err)
		return exitRefused
	}
	subjectCLI, problem, err := guardutil.CLIFor(layers, s.Grader.Subject.Activity, p.cliFlag, cli.EnvLookup(env.Environ, "ZN_CLI"), "eval")
	if err != nil {
		fmt.Fprintf(env.Stderr, "eval: %v\n", err)
		return exitRefused
	}
	if subjectCLI == "" {
		fmt.Fprintln(env.Stderr, problem)
		return exitRefused
	}

	type subEntry struct {
		alias string
		spec  guardutil.Spec
		judge guardutil.Spec
	}
	aliases := p.models
	if len(aliases) == 0 {
		aliases = []string{""}
	}
	var subs []subEntry
	seenModel := map[string]string{}
	for _, al := range aliases {
		sp, serr := eval.SubjectSpec(layers, subjectCLI, s.Grader, al)
		if serr != nil {
			fmt.Fprintln(env.Stderr, serr)
			return exitRefused
		}
		id := guardutil.SpecID(sp)
		labelAlias := al
		if labelAlias == "" {
			labelAlias = sp.Alias
		}
		if prev, dup := seenModel[id]; dup && al != "" {
			fmt.Fprintf(env.Stderr, "eval: --model %s and --model %s both resolve to %s\n", prev, al, id)
			return exitUsage
		}
		seenModel[id] = al
		subs = append(subs, subEntry{alias: labelAlias, spec: sp})
	}

	checking := doctor.Checking(ctx, env.RepoRoot, env.Environ)
	pathEnv := cli.EnvLookup(env.Environ, "PATH")
	guard := func(bin string) string {
		if !checking {
			return ""
		}
		return doctor.OutsideCache(env.RepoRoot, filepath.Base(bin), bin)
	}
	if !p.dryRun {
		subBin := guardutil.ResolveBinInDir(env.RepoRoot, subjectCLI, pathEnv)
		if subBin == "" {
			fmt.Fprintf(env.Stderr, "eval: %s is not installed\n", subjectCLI)
			return exitRefused
		}
		if why := guard(subBin); why != "" {
			fmt.Fprintf(env.Stderr, "eval: %s\n", why)
			return exitRefused
		}
	}
	usable := func(c string) bool {
		bin := guardutil.ResolveBinInDir(env.RepoRoot, c, pathEnv)
		return bin != "" && guard(bin) == ""
	}
	pool := p.judgeCLIs
	if len(pool) == 0 {
		pool = append([]string{subjectCLI}, guardutil.CLIs...)
	}
	for i := range subs {
		jdg, jerr := eval.SelectJudge(layers, pool, s.Grader, guardutil.SpecID(subs[i].spec), usable)
		if jerr != nil {
			fmt.Fprintln(env.Stderr, jerr)
			return exitRefused
		}
		subs[i].judge = jdg
	}

	for _, se := range subs {
		subID := guardutil.SpecID(se.spec)
		jdgID := guardutil.SpecID(se.judge)
		calls := len(selected) * p.trials
		fmt.Fprintf(env.Stdout, "eval: %s %s %d cases x %d trials on %s (judge %s, same-model=%s)\n",
			p.target, split, len(selected), p.trials, subID, jdgID, yesNo(se.judge.SameAsAuthor))
		fmt.Fprintf(env.Stdout, "eval: up to %d subject calls (max_tokens %d each) and %d judge calls (max_tokens %d each)\n",
			calls, se.spec.MaxTokens, calls, se.judge.MaxTokens)
	}
	rev, revErr := eval.WorkingTree(env.RepoRoot, s.Grader)
	graderSHA := graderDigest(env.RepoRoot, p.target)
	cal, calErr := eval.ReadCalibration(env.RepoRoot, p.target)
	if p.dryRun {
		if revErr == nil {
			for _, se := range subs {
				fmt.Fprintln(env.Stdout, eval.CalibrationLine(guardutil.SpecID(se.spec), cal, calErr, graderSHA, guardutil.SpecID(se.judge), rev))
			}
		}
		return exitOK
	}

	workRoot, err := resolveWorkRoot(ctx, env, checking)
	if err != nil {
		fmt.Fprintln(env.Stderr, err)
		return exitRefused
	}

	// Preflight subject CLI and each distinct judge CLI.
	distinctCLIs := []string{subjectCLI}
	for _, se := range subs {
		if !slices.Contains(distinctCLIs, se.judge.CLI) {
			distinctCLIs = append(distinctCLIs, se.judge.CLI)
		}
	}
	for _, c := range distinctCLIs {
		bin := guardutil.ResolveBinInDir(env.RepoRoot, c, pathEnv)
		if bin == "" {
			continue
		}
		check, perr := guardutil.PreflightCLI(ctx, c, bin, layers, env.Environ, guard)
		if perr != nil {
			fmt.Fprintf(env.Stderr, "eval: preflight %s: %v\n", c, perr)
			return exitRefused
		}
		if why := guardutil.FormatRefusal("eval", check); why != "" {
			fmt.Fprintln(env.Stderr, why)
			return exitRefused
		}
	}

	if revErr != nil {
		fmt.Fprintln(env.Stderr, revErr)
		return exitRefused
	}

	now := time.Now()
	stamp := now.Format("20060102-150405")
	date := now.Format("2006-01-02")
	content := eval.ContentDigest(s.Lock)
	lastRecord := 0
	if len(s.Lock.Records) > 0 {
		lastRecord = s.Lock.Records[len(s.Lock.Records)-1].N
	}
	insDigests := eval.InstructionDigests(rev)

	runner := &eval.Runner{
		RepoRoot:  env.RepoRoot,
		WorkRoot:  workRoot,
		Layers:    layers,
		Settings:  guardutil.SettingsOf(layers),
		JudgePool: pool,
		Environ:   env.Environ,
		Parallel:  p.parallel,
		Usable:    usable,
		Guard:     guard,
		Stderr:    env.Stderr,
	}

	var allRecords []eval.TrialRecord
	var modelResults []eval.ModelResult
	hasErr := false
	hasReg := false
	for _, se := range subs {
		recs, rerr := runner.RunCases(ctx, s, selected, rev, se.spec, p.trials)
		allRecords = append(allRecords, recs...)
		if rerr != nil {
			if errors.Is(rerr, eval.ErrRepositoryChanged) {
				aborted := eval.Report{
					Schema:       eval.AbortedSchema,
					Target:       p.target,
					Kind:         s.Grader.Kind,
					Split:        split,
					Stamp:        stamp,
					Date:         date,
					Trials:       p.trials,
					CaseFilter:   p.caseGlob,
					LockRecord:   lastRecord,
					LockDigest:   eval.Digest(s.Lock.Entries),
					LockContent:  content,
					Instructions: insDigests,
					Models:       modelResults,
					Records:      allRecords,
					Exit:         exitTripwire,
				}
				abortedPath, werr := eval.WriteAborted(env.RepoRoot, aborted, eval.TripChanged(rerr))
				if werr != nil {
					fmt.Fprintf(env.Stderr, "%s; failed to write aborted.json: %v\n", rerr, werr)
				} else {
					fmt.Fprintf(env.Stderr, "%s; finished trials kept in %s\n", rerr, abortedPath)
				}
				return exitTripwire
			}
			fmt.Fprintln(env.Stderr, rerr)
			return exitRefused
		}

		subID := guardutil.SpecID(se.spec)
		m := eval.Summarize(recs, subID, p.trials)
		m.Role = s.Grader.Subject.Activity
		m.CLI = se.spec.CLI
		m.Alias = se.alias
		m.Judge = eval.JudgeChoice{
			Spec:      se.judge,
			Activity:  s.Grader.Judge.Activity,
			Level:     s.Grader.Judge.Level,
			SameModel: se.judge.SameAsAuthor,
		}
		m.Scanned = eval.Scanned{
			Subject: eval.RuntimeScanned(se.spec.Runtime),
			Judge:   eval.RuntimeScanned(se.judge.Runtime),
		}
		if p.caseGlob != "" {
			m.Compared = false
			m.NotCompared = "not compared: --case " + p.caseGlob
		} else {
			var row *eval.BaselineRow
			for i := range s.Baseline.Rows {
				if s.Baseline.Rows[i].Split == split && s.Baseline.Rows[i].Model == subID {
					row = &s.Baseline.Rows[i]
					break
				}
			}
			ok, why, regs := eval.Compare(row, content, m)
			m.Compared = ok
			m.Regressions = regs
			if !ok {
				if strings.Contains(why, "other cases") {
					m.NotCompared = fmt.Sprintf("%s (relock %d)", why, lastRecord)
				} else if row == nil {
					m.NotCompared = fmt.Sprintf("not compared: no baseline row for %s %s", split, subID)
				} else {
					m.NotCompared = why
				}
			}
			if len(regs) > 0 {
				hasReg = true
			}
		}
		for _, rec := range recs {
			if rec.Status == "error" {
				hasErr = true
			}
		}
		modelResults = append(modelResults, m)
	}

	exitCode := exitOK
	if hasErr {
		exitCode = exitError
	} else if hasReg {
		exitCode = exitRegress
	}
	rep := eval.Report{
		Schema:       eval.ReportSchema,
		Target:       p.target,
		Kind:         s.Grader.Kind,
		Split:        split,
		Stamp:        stamp,
		Date:         date,
		Trials:       p.trials,
		CaseFilter:   p.caseGlob,
		LockRecord:   lastRecord,
		LockDigest:   eval.Digest(s.Lock.Entries),
		LockContent:  content,
		Instructions: insDigests,
		Models:       modelResults,
		Records:      allRecords,
		Exit:         exitCode,
	}
	daily, runDir, err := eval.WriteReport(env.RepoRoot, rep)
	if err != nil {
		fmt.Fprintln(env.Stderr, err)
		return exitRefused
	}
	fmt.Fprint(env.Stdout, rep.TSV())
	for _, m := range modelResults {
		if !m.Compared {
			fmt.Fprintf(env.Stdout, "eval: %s: %s\n", m.Model, m.NotCompared)
		}
	}
	for _, m := range modelResults {
		fmt.Fprintln(env.Stdout, eval.CalibrationLine(m.Model, cal, calErr, graderSHA, guardutil.SpecID(m.Judge.Spec), rev))
	}
	fmt.Fprintf(env.Stdout, "eval: report %s\n", filepath.Join(runDir, "report.md"))
	fmt.Fprintf(env.Stdout, "eval: day %s\n", daily)
	return exitCode
}
