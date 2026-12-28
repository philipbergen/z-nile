package work

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/live"
	"znile/internal/projects"
	"znile/internal/store"
)

const (
	defaultWaitTimeout = 540
	maxWaitTimeout     = 3600
)

type waitSliceOutcome struct {
	woke    bool
	stopped bool
	gone    bool
}

type waitState struct {
	workerID      string
	sinceSeq      int64
	lastMainSHA   string
	lastRemote    time.Time
	lastBeat      time.Time
	remoteSeconds int
	hasOrigin     bool
}

func (c *command) waitCmd() error {
	if len(c.pos) > 2 || !c.allowOnly("--timeout", "--cli", "--fresh") {
		return exitError{code: 2, msg: "usage: zn work wait [--timeout <s>] [--cli <name>] [<R-id>|<issue-id>|<tributary>]"}
	}
	timeoutSec := defaultWaitTimeout
	if raw := c.opts["--timeout"]; raw != nil {
		if len(raw) != 1 || !digitsRe.MatchString(raw[0]) {
			return exitError{code: 2, msg: "work wait: --timeout must be an integer between 1 and 3600"}
		}
		n, err := strconv.Atoi(raw[0])
		if err != nil || n < 1 || n > maxWaitTimeout {
			return exitError{code: 2, msg: "work wait: --timeout must be an integer between 1 and 3600"}
		}
		timeoutSec = n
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

	env := c.env
	mechanicalOnly := false
	cliVal, ok := parseCLIFlag(c.opts["--cli"], false)
	if !ok {
		return exitError{code: 2, msg: "usage: zn work wait [--timeout <s>] [--cli <name>] [<R-id>|<issue-id>|<tributary>]"}
	}
	if cliVal == "none" {
		mechanicalOnly = true
	} else if cliVal != "" {
		env.Environ = stateutil.WithEnvOverride(env.Environ, "ZN_CLI", cliVal)
	}
	w := newWorker(c.ctx, env)
	w.explicitCLI = cliVal != "" && cliVal != "none"
	remoteSeconds := guardutil.WorkersOf(w.layersOf()).RemoteSeconds
	if remoteSeconds < 1 {
		remoteSeconds = 60
	}

	reg, err := projects.Load(c.env.RepoRoot)
	if err != nil {
		return err
	}
	scope, err := c.scope()
	if err != nil {
		return err
	}

	workerID := guardutil.AssignedWorker(env.Environ)
	if workerID == "" && w.live.binary() != "" {
		id, refused := w.register(c.ctx)
		if refused != "" {
			return stateutil.CLIFail(refused)
		}
		if id != "" {
			workerID = id
			env.Environ = stateutil.WithEnvOverride(env.Environ, "ZN_WORKER", workerID)
			w.env.Environ = env.Environ
			w.live.env.Environ = env.Environ
		}
	}

	ws := newWaitState(c.ctx, c.env, workerID, remoteSeconds)
	deadline := time.Now().Add(time.Duration(timeoutSec) * time.Second)

	for {
		in, cerr := c.collectWith(asked, false)
		if cerr != nil {
			return cerr
		}
		in.Scope = scope
		in.Tributary = theme
		in.MechanicalOnly = mechanicalOnly
		if theme != "" {
			if _, perr := lookupPlan(in, theme); perr != nil {
				return perr
			}
		}
		d := w.decide(c.ctx, in)
		if w.consentErr != nil {
			return exitError{code: 2, msg: "work: " + w.consentErr.Error()}
		}
		if d.Action == "end" || d.Owed != nil || !slices.Contains([]string{"wait", "none"}, d.Action) {
			if err := c.carry(in, d, asked); err != nil {
				return err
			}
			c.print(Report(in, d, &reg))
			return nil
		}

		rem := time.Until(deadline)
		if rem <= 0 {
			return exitError{code: 75, msg: fmt.Sprintf("work wait: timed out after %ds with no deliverable work", timeoutSec)}
		}

		out, werr := ws.waitSlice(c.ctx, w, deadline)
		if werr != nil {
			return werr
		}
		if out.stopped {
			c.print(Report(in, d, &reg))
			return nil
		}
		if out.gone {
			return exitError{code: 1, msg: fmt.Sprintf("work wait: worker %s is gone", ws.workerID)}
		}
		w.invalidateConfig()
	}
}

func newWaitState(ctx context.Context, env guardutil.Env, workerID string, remoteSeconds int) *waitState {
	if remoteSeconds < 1 {
		remoteSeconds = 60
	}
	lastMainSHA := ""
	if out, _, code, gerr := cli.GitRun(ctx, env.RepoRoot, env.Environ, "rev-parse", "--verify", "--quiet", "origin/main"); gerr == nil && code == 0 {
		lastMainSHA = strings.TrimSpace(out)
	}
	return &waitState{
		workerID:      workerID,
		lastMainSHA:   lastMainSHA,
		lastRemote:    time.Now(),
		lastBeat:      time.Now(),
		remoteSeconds: remoteSeconds,
		hasOrigin:     cli.HasOrigin(ctx, env.RepoRoot, env.Environ),
	}
}

func (ws *waitState) waitSlice(ctx context.Context, w *worker, deadline time.Time) (waitSliceOutcome, error) {
	rem := time.Until(deadline)
	if rem <= 0 {
		return waitSliceOutcome{}, nil
	}
	sliceDur := min(rem, time.Duration(ws.remoteSeconds)*time.Second, 60*time.Second)
	bin := w.live.binary()
	if bin != "" && !w.live.gone && ws.workerID != "" && sliceDur >= time.Second {
		sliceSec := int(sliceDur.Seconds())
		if sliceSec < 1 {
			sliceSec = 1
		}
		wCode, wReply := callLiveWait(ctx, w.env, bin, ws.workerID, ws.sinceSeq, sliceSec)
		if seqFloat, ok := wReply["seq"].(float64); ok && int64(seqFloat) > ws.sinceSeq {
			ws.sinceSeq = int64(seqFloat)
		}
		if ev, ok := wReply["event"].(map[string]any); ok {
			if evSeq, okS := ev["seq"].(float64); okS && int64(evSeq) > ws.sinceSeq {
				ws.sinceSeq = int64(evSeq)
			}
			if kind, _ := ev["kind"].(string); kind == "stop" {
				if target, _ := ev["worker"].(string); target == "" || target == ws.workerID {
					return waitSliceOutcome{stopped: true}, nil
				}
			}
		}
		if stopFlag, ok := wReply["stop"].(bool); ok && stopFlag {
			return waitSliceOutcome{stopped: true}, nil
		}
		switch wCode {
		case 0:
			return waitSliceOutcome{woke: true}, nil
		case 75:
			// Normal slice timeout; proceed to remote and beat checks.
		case 1:
			refused, _ := wReply["refused"].(string)
			if refused == "gone" || refused == "unknown" {
				return waitSliceOutcome{gone: true}, nil
			}
			if err := sleepCtx(ctx, min(time.Second, time.Until(deadline))); err != nil {
				return waitSliceOutcome{}, err
			}
		default:
			if err := sleepCtx(ctx, min(time.Second, time.Until(deadline))); err != nil {
				return waitSliceOutcome{}, err
			}
		}
	} else {
		if err := sleepCtx(ctx, min(time.Second, rem)); err != nil {
			return waitSliceOutcome{}, err
		}
	}

	if ws.hasOrigin && time.Since(ws.lastRemote) >= time.Duration(ws.remoteSeconds)*time.Second {
		if out, _, code, gerr := cli.GitRun(ctx, w.env.RepoRoot, w.env.Environ, "ls-remote", "origin", "refs/heads/main"); gerr == nil && code == 0 {
			if fields := strings.Fields(out); len(fields) > 0 && fields[0] != ws.lastMainSHA {
				_, _, _, _ = cli.GitRun(ctx, w.env.RepoRoot, w.env.Environ, "fetch", "--quiet", "origin", "main")
				ws.lastMainSHA = fields[0]
			}
		}
		ws.lastRemote = time.Now()
	}

	if bin != "" && ws.workerID != "" && time.Since(ws.lastBeat) >= 60*time.Second {
		bCode, bReply := w.live.call(ctx, "beat", "--worker", ws.workerID)
		if bCode == 1 {
			refused, _ := bReply["refused"].(string)
			if refused == "gone" || refused == "unknown" {
				return waitSliceOutcome{gone: true}, nil
			}
		}
		ws.lastBeat = time.Now()
	}
	return waitSliceOutcome{}, nil
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}

// callLiveWait invokes `znlive wait` with a dedicated timeout (slice + 5s), bypassing LiveCallBudget and never marking l.gone on exit 75.
func callLiveWait(ctx context.Context, env guardutil.Env, bin, workerID string, sinceSeq int64, sliceSec int) (int, live.Reply) {
	if !guardutil.IsFile(bin) {
		return stateutil.LiveUnavailable, nil
	}
	waitCtx, cancel := context.WithTimeout(ctx, time.Duration(sliceSec+5)*time.Second)
	defer cancel()
	childEnv := stateutil.WithEnvOverride(env.Environ, "ZN_LIVE_NO_START", "1")
	args := []string{
		"wait",
		"--worker", workerID,
		"--timeout", strconv.Itoa(sliceSec),
	}
	if sinceSeq > 0 {
		args = append(args, "--since", strconv.FormatInt(sinceSeq, 10))
	}
	cmd := exec.CommandContext(waitCtx, bin, args...)
	cmd.Dir = env.RepoRoot
	cmd.Env = childEnv
	out, err := cmd.Output()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			return stateutil.LiveUnavailable, nil
		}
	}
	scanner := bufio.NewScanner(strings.NewReader(string(out)))
	if scanner.Scan() {
		var rep live.Reply
		if jerr := json.Unmarshal(scanner.Bytes(), &rep); jerr == nil {
			return code, rep
		}
	}
	return code, nil
}
