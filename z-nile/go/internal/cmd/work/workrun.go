package work

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/doctor"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/modelstep"
	"znile/internal/projects"
	"znile/internal/store"
)

const defaultRunForSeconds = 43200 // 12h

func (c *command) runLoop() error {
	if len(c.pos) > 2 || !c.allowOnly("--cli", "--once", "--max", "--for", "--fresh") {
		return exitError{code: 2, msg: "usage: zn work run --cli <name> [--once] [--max <n>] [--for <s>] [<R-id>|<issue-id>|<tributary>]"}
	}
	cliArg, ok := parseCLIFlag(c.opts["--cli"], true)
	if !ok {
		return exitError{code: 2, msg: "usage: zn work run --cli <name> [--once] [--max <n>] [--for <s>] [<R-id>|<issue-id>|<tributary>]"}
	}
	once := c.has("--once")
	maxRuns := 0
	if raw := c.opts["--max"]; raw != nil {
		n, err := parsePositiveIntFlag(raw, "--max")
		if err != nil {
			return exitError{code: 2, msg: err.Error()}
		}
		maxRuns = n
	}
	forSec := defaultRunForSeconds
	if raw := c.opts["--for"]; raw != nil {
		n, err := parsePositiveIntFlag(raw, "--for")
		if err != nil {
			return exitError{code: 2, msg: err.Error()}
		}
		forSec = n
	}

	asked, theme := "", ""
	if len(c.pos) == 2 {
		asked = c.pos[1]
		if !store.IsRaftID(asked) && !store.IsIssueID(asked) {
			named, err := c.theme(asked)
			if err != nil {
				return err
			}
			asked, theme = "", named
		}
	}

	isPathCLI := strings.Contains(cliArg, "/")
	realCLI := ""
	if isPathCLI {
		var err error
		realCLI, err = resolveSafeCLIPath(c.ctx, cliArg, c.env.RepoRoot, c.env.Environ)
		if err != nil {
			return stateutil.CLIFail(err.Error())
		}
	} else if cliArg != "none" && !slices.Contains(guardutil.CLIs, cliArg) {
		return stateutil.CLIFailf("work run: unsupported --cli %q (expected one of %s, none, or an executable path)", cliArg, strings.Join(guardutil.CLIs, ", "))
	}

	env := c.env
	if cliArg != "none" && !isPathCLI {
		env.Environ = stateutil.WithEnvOverride(env.Environ, "ZN_CLI", cliArg)
	}
	w := newWorker(c.ctx, env)
	w.explicitCLI = cliArg != "none" && !isPathCLI
	workerID := fmt.Sprintf("%s-%d@local", filepath.Base(cliArg), os.Getpid())
	registeredLive := false
	if w.live.binary() != "" {
		cliLabel := filepath.Base(cliArg)
		if !isPathCLI {
			cliLabel = cliArg
		}
		regArgs := []string{"--cli", cliLabel, "--pid", strconv.Itoa(os.Getpid()), "--mode", "run"}
		if !isPathCLI && cliArg != "none" {
			if can, _, problem := w.canFor(cliArg); problem == "" && len(can) > 0 {
				regArgs = append(regArgs, "--can", strings.Join(can, ","))
			}
		}
		labelled := regArgs
		hasAccount := false
		if account := cli.EnvLookup(env.Environ, "ZN_ACCOUNT"); account != "" && len(account) <= accountMax && accountRe.MatchString(account) {
			labelled = append(slices.Clone(regArgs), "--account", account)
			hasAccount = true
		}
		code, reply := w.live.run(c.ctx, "register", labelled...)
		if code == 2 && hasAccount {
			w.say("the live daemon is older than ZN_ACCOUNT: this runner is registered without its account. Rebuild it with zn live build.")
			code, reply = w.live.run(c.ctx, "register", regArgs...)
		}
		if code == 0 {
			if wid, ok := reply["worker"].(string); ok && wid != "" {
				workerID = wid
				registeredLive = true
				env.Environ = stateutil.WithEnvOverride(env.Environ, "ZN_WORKER", workerID)
				w.env.Environ = env.Environ
				w.live.env.Environ = env.Environ
			}
		}
		if !registeredLive {
			// Prevent w.decide -> w.join -> w.register from registering a phantom --mode session worker.
			w.live.gone = true
		}
	}

	reg, err := projects.Load(c.env.RepoRoot)
	if err != nil {
		return err
	}
	scope, err := c.scope()
	if err != nil {
		return err
	}
	mainRoot, _ := cli.MainRoot(c.ctx, c.env.RepoRoot, c.env.Environ)
	if mainRoot == "" {
		mainRoot = c.env.RepoRoot
	}
	znExe := ResolveZNExecutable(mainRoot)

	runCtx, stopSig := signal.NotifyContext(c.ctx, os.Interrupt, syscall.SIGTERM)
	defer stopSig()

	liveWaitID := ""
	if registeredLive {
		liveWaitID = workerID
	}
	ws := newWaitState(c.ctx, env, liveWaitID, guardutil.WorkersOf(w.layersOf()).RemoteSeconds)

	doneCount, backCount, lostCount := 0, 0, 0
	total := 0
	quotaUntil := time.Time{}
	deadline := time.Now().Add(time.Duration(forSec) * time.Second)

	for {
		if runCtx.Err() != nil || time.Now().After(deadline) {
			break
		}
		if maxRuns > 0 && total >= maxRuns {
			break
		}
		in, cerr := c.collectWith(asked, false)
		if cerr != nil {
			return cerr
		}
		in.Scope = scope
		in.Tributary = theme
		if cliArg == "none" || (!quotaUntil.IsZero() && time.Now().Before(quotaUntil)) {
			in.MechanicalOnly = true
		}
		if theme != "" {
			if _, perr := lookupPlan(in, theme); perr != nil {
				return perr
			}
		}
		d := w.decide(runCtx, in)
		if w.consentErr != nil {
			return exitError{code: 2, msg: "work: " + w.consentErr.Error()}
		}
		if d.CLIGap {
			return exitError{code: 1, msg: d.Why}
		}
		if asked != "" && d.Action == "end" {
			break
		}
		if d.Action == "end" || d.Action == "none" || d.Action == "wait" || d.Owed != nil {
			if once {
				break
			}
			out, werr := ws.waitSlice(runCtx, w, deadline)
			if werr != nil || out.stopped || out.gone {
				break
			}
			w.invalidateConfig()
			continue
		}

		unit := d.Raft
		if unit == "" {
			unit = d.Ticket
		}
		cwd := c.cwdForDecision(mainRoot, d)
		prompt := Report(in, d, &reg)
		outcome := c.execRunAction(runCtx, w, cliArg, realCLI, isPathCLI, workerID, znExe, cwd, prompt, d, in)
		total++
		switch outcome {
		case "ok":
			doneCount++
			if registeredLive && unit != "" {
				w.live.call(runCtx, "release", "--worker", workerID, "--unit", unit, "--outcome", "done")
			}
		case "quota":
			backCount++
			quotaUntil = time.Now().Add(30 * time.Minute)
			if registeredLive && unit != "" {
				w.live.call(runCtx, "release", "--worker", workerID, "--unit", unit, "--outcome", "back")
			}
		default:
			lostCount++
			if registeredLive && unit != "" {
				w.live.call(runCtx, "release", "--worker", workerID, "--unit", unit, "--outcome", "back")
			}
		}
		if once {
			break
		}
	}

	c.print(fmt.Sprintf("work run: %d done, %d back, %d lost", doneCount, backCount, lostCount))
	return nil
}

func resolveSafeCLIPath(ctx context.Context, cliArg, repoRoot string, env []string) (string, error) {
	abs, err := filepath.Abs(cliArg)
	if err != nil {
		return "", fmt.Errorf("work run: invalid --cli path %q: %v", cliArg, err)
	}
	info, err := os.Stat(abs)
	if err != nil || info.IsDir() || info.Mode().Perm()&0o111 == 0 {
		return "", fmt.Errorf("work run: --cli path %q is not an executable file", cliArg)
	}
	realPath, err := filepath.EvalSymlinks(abs)
	if err != nil {
		realPath = abs
	}
	if doctor.Checking(ctx, repoRoot, env) {
		if why := doctor.OutsideCache(repoRoot, cliArg, realPath); why != "" {
			return "", fmt.Errorf("work run: %s", why)
		}
	}
	return realPath, nil
}

func (c *command) cwdForDecision(mainRoot string, d Decision) string {
	if d.Action == "ready" || d.Action == "release" {
		return mainRoot
	}
	if d.Raft != "" {
		cand := filepath.Join(mainRoot, ".worktree", d.Raft)
		if guardutil.IsDir(cand) {
			return cand
		}
	}
	if d.Action == "draft" && d.Ticket != "" {
		if tr, err := store.OpenTracker(c.env.RepoRoot); err == nil {
			if it, ferr := tr.Find(d.Ticket); ferr == nil && it != nil && it.Slug != "" {
				cand := filepath.Join(mainRoot, ".worktree", "prep-"+it.Slug)
				if guardutil.IsDir(cand) {
					return cand
				}
			}
		}
	}
	return c.env.RepoRoot
}

func (c *command) execRunAction(ctx context.Context, w *worker, cliArg, realCLI string, isPathCLI bool, workerID, znExe, cwd, prompt string, d Decision, in Input) string {
	if mechanicalActions[d.Action] {
		var args []string
		switch d.Action {
		case "ready":
			target := d.Raft
			if target == "" {
				target = d.Ticket
			}
			args = []string{"ready", target}
			for _, base := range d.OnBases {
				args = append(args, "--on", base)
			}
		case "restack":
			args = []string{"restack", d.Raft}
		case "done":
			args = []string{"done", d.Raft}
		case "stage":
			args = []string{"done", d.Raft, "--stage"}
		case "release":
			args = []string{"stop", d.Raft}
		default:
			return "ok"
		}
		cmd := exec.CommandContext(ctx, znExe, args...)
		cmd.Dir = cwd
		cmd.Env = stateutil.WithEnvOverride(c.env.Environ, "ZN_WORKER", workerID)
		cmd.Stdout = c.env.Stdout
		cmd.Stderr = c.env.Stderr
		if err := cmd.Run(); err != nil {
			return "failed"
		}
		return "ok"
	}

	if isPathCLI {
		cmdEnv := stateutil.WithEnvOverride(c.env.Environ, "ZN_WORKER", workerID)
		cmdEnv = stateutil.WithEnvOverride(cmdEnv, "ZN_CLI", filepath.Base(cliArg))
		cmd := exec.CommandContext(ctx, realCLI)
		cmd.Dir = cwd
		cmd.Env = cmdEnv
		cmd.Stdin = strings.NewReader(prompt)
		cmd.Stdout = c.env.Stdout
		cmd.Stderr = c.env.Stderr
		if err := cmd.Run(); err != nil {
			return "failed"
		}
		return "ok"
	}

	layers := w.layersOf()
	if layers == nil {
		return "failed"
	}
	activity, _, level := ActivityOf(in, d)
	if activity == "" {
		return "failed"
	}
	consent, cerr := w.consentOf()
	if cerr != nil {
		return "failed"
	}
	spec, _, err := guardutil.ResolveActivityWithConsent(layers, cliArg, activity, knownLevel(level), "", "", TurnIn(in, d, activity), consent)
	if err != nil || spec == nil {
		return "failed"
	}
	settings := modelstep.Settings{
		StallSeconds: guardutil.DefaultStallSeconds,
		ToolSeconds:  guardutil.DefaultToolSeconds,
	}
	stateDir := filepath.Join(c.env.RepoRoot, ".cache", "work-run", workerID)
	for _, d := range []string{filepath.Dir(filepath.Dir(stateDir)), filepath.Dir(stateDir), stateDir} {
		if fi, lerr := os.Lstat(d); lerr == nil && fi.Mode()&os.ModeSymlink != 0 {
			return "failed"
		}
	}
	if merr := os.MkdirAll(stateDir, 0o755); merr != nil {
		return "failed"
	}
	cmdEnv := stateutil.WithEnvOverride(c.env.Environ, "ZN_WORKER", workerID)
	driven := modelstep.Drive(ctx, modelstep.DriveRequest{
		Spec: modelstep.ModelSpec{
			CLI:        spec.CLI,
			Runtime:    spec.Runtime,
			Model:      spec.Model,
			Effort:     spec.Effort,
			MaxTokens:  spec.MaxTokens,
			MaxCalls:   spec.MaxCalls,
			MaxMinutes: spec.MaxMinutes,
		},
		Settings: settings,
		Prompt:   prompt,
		Cwd:      cwd,
		StateDir: stateDir,
		Path:     cli.EnvLookup(c.env.Environ, "PATH"),
		Env:      cmdEnv,
		Guard: func(bin string) string {
			if !doctor.Checking(ctx, c.env.RepoRoot, c.env.Environ) {
				return ""
			}
			return doctor.OutsideCache(c.env.RepoRoot, bin, bin)
		},
	})
	return driven.Outcome
}
