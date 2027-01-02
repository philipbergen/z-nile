package done

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/mergetrain"
)

// trainKind is how a raft's time on the train ended for its owner.
type trainKind int

const (
	// trainLanded: this process pushed the spec (or the train said it landed): a landing.
	trainLanded trainKind = iota
	// trainFailed: the train refused the raft or ended its slot: roll back, exit 1.
	trainFailed
	// trainUnavailable: no train answered before any line: nothing was queued, land directly.
	trainUnavailable
	// trainLost: the daemon went away and this process has not pushed: land directly.
	trainLost
)

// trainOutcome is the end of a raft's time on the train.
type trainOutcome struct {
	kind trainKind
	spec string // trainLanded: the commit on origin's main
	why  string
	err  error // trainFailed by an error of this process (a rebuild that failed), not of the train
}

// trainAsk is what `zn done` sends to join the train.
type trainAsk struct{ Root, Raft, Tip, ForkBase string }

// trainHooks are the owner's own steps, which only `zn done` makes: the train tells it when.
type trainHooks struct {
	bind    func() string                     // the committed bind (HEAD)
	verify  func(spec, base string) error     // check out spec and run done's gate on it
	rebuild func(base string) (string, error) // build the bind again on base; the new bind
	push    func(spec string) (bool, string)  // push spec to origin's main, fast-forward only
	fetched func() string                     // fetch origin; its main
}

// useTrainPath is D3: the train path when origin exists, --direct is not given, ZN_TRAIN and ZN_LIVE are not off and the
// run is not a dispatched step.
func useTrainPath(env []string, hasOrigin, direct bool) bool {
	return hasOrigin && !direct && cli.EnvLookup(env, "ZN_TRAIN") != "off" && cli.EnvLookup(env, "ZN_LIVE") != "off" &&
		cli.EnvLookup(env, "ZN_DISPATCH") == ""
}

// liveBinary is the live layer's binary: ZN_LIVE_BIN, else the one built in the main checkout; "" when there is none.
func liveBinary(env []string, mainRoot string) string {
	bin := cli.EnvLookup(env, "ZN_LIVE_BIN")
	if bin == "" && mainRoot != "" {
		bin = filepath.Join(mainRoot, ".cache", "bin", "znlive")
	}
	if bin == "" || !guardutil.IsFile(bin) {
		return ""
	}
	return bin
}

// trainLine is one line of train-enqueue's output: a step, the end, or the daemon's refusal.
type trainLine struct {
	mergetrain.Line
	OK      *bool  `json:"ok"`
	Refused string `json:"refused"`
	WhyRef  string `json:"why"`
}

// enqueueStream is a running `znlive train-enqueue`: its lines as they come, and its exit code once it has ended.
type enqueueStream struct {
	lines  chan trainLine
	done   chan struct{}
	code   int
	stderr bytes.Buffer
	cancel context.CancelFunc
}

func startEnqueue(ctx context.Context, e guardutil.Env, bin string, args []string) (*enqueueStream, error) {
	sctx, cancel := context.WithCancel(ctx)
	cmd := exec.CommandContext(sctx, bin, append([]string{"train-enqueue"}, args...)...)
	cmd.Dir, cmd.Env = e.RepoRoot, e.Environ
	cmd.WaitDelay = 2 * time.Second
	s := &enqueueStream{lines: make(chan trainLine, 4096), done: make(chan struct{}), cancel: cancel}
	cmd.Stderr = &s.stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, err
	}
	go func() { // owner: startEnqueue's caller (stop); ends when the process's stdout closes
		defer close(s.done)
		sc := bufio.NewScanner(out)
		sc.Buffer(make([]byte, 64<<10), 1<<20)
		for sc.Scan() {
			var l trainLine
			if json.Unmarshal(sc.Bytes(), &l) == nil {
				l.Why = firstNonEmpty(l.Why, l.WhyRef)
				s.lines <- l
			}
		}
		werr := cmd.Wait()
		var ee *exec.ExitError
		switch {
		case werr == nil:
			s.code = 0
		case errors.As(werr, &ee):
			s.code = ee.ExitCode()
		default:
			s.code = 3
		}
		close(s.lines)
	}()
	return s, nil
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// stop ends the stream's process and waits for it.
func (s *enqueueStream) stop() {
	s.cancel()
	<-s.done
}

// report sends one report; a stale refusal is not an error (a newer line is on its way).
func report(ctx context.Context, e guardutil.Env, bin string, l mergetrain.Line, result, sha, why string) (int, string) {
	args := []string{"--slot", l.Slot, "--gen", strconv.FormatInt(l.Gen, 10), "--result", result}
	if sha != "" {
		args = append(args, "--sha", sha)
	}
	if why != "" {
		if len(why) > 400 {
			why = why[:400]
		}
		args = append(args, "--why", strings.ReplaceAll(why, "\n", " "))
	}
	code, reply := stateutil.RunLiveBin(ctx, e, bin, "train-report", args)
	refused, _ := reply["refused"].(string)
	said, _ := reply["why"].(string)
	if code == 1 && refused == "stale" {
		return 0, ""
	}
	return code, firstNonEmpty(said, refused)
}

// landOnTrain queues the committed bind on the train and does each step the train names until the raft lands or leaves
// the train (D5).
func landOnTrain(ctx context.Context, e guardutil.Env, bin string, ask trainAsk, h trainHooks) trainOutcome {
	if bin == "" {
		return trainOutcome{kind: trainUnavailable, why: "no live binary (ZN_LIVE_BIN, or the main checkout's znlive that zn live build makes)"}
	}
	s, err := startEnqueue(ctx, e, bin, []string{"--repo-root", ask.Root, "--raft", ask.Raft, "--bind", h.bind(),
		"--tip", ask.Tip, "--fork-base", ask.ForkBase})
	if err != nil {
		return trainOutcome{kind: trainUnavailable, why: "znlive train-enqueue did not start: " + err.Error()}
	}
	defer s.stop()
	seen, pushLine := false, false
	for l := range s.lines {
		seen = true
		if l.OK != nil && !*l.OK {
			if l.Refused == "unavailable" || l.Refused == "closed" {
				<-s.done
				if s.code == 3 {
					return trainOutcome{kind: trainUnavailable, why: firstNonEmpty(l.Why, "no train for this repository")}
				}
			}
			return trainOutcome{kind: trainFailed, why: "train: " + firstNonEmpty(l.Why, l.Refused)}
		}
		switch {
		case l.End == mergetrain.ResultLanded:
			return trainOutcome{kind: trainLanded, spec: firstNonEmpty(l.Landed, l.Spec)}
		case l.End != "":
			return trainOutcome{kind: trainFailed, why: fmt.Sprintf("train: %s %s: %s", ask.Raft, l.End, firstNonEmpty(l.Why, "no reason given"))}
		case l.Action == mergetrain.ActionQueued:
			fmt.Fprintf(e.Stdout, "train: queued (position %d)\n", l.Position)
		case l.Action == mergetrain.ActionWaiting:
			held := strings.TrimSpace(l.HeldBy)
			if held == "" {
				held = "another raft"
			}
			fmt.Fprintf(e.Stdout, "waiting for local test slot (held by %s)\n", held)
		case l.Action == mergetrain.ActionVerify:
			fmt.Fprintf(e.Stdout, "train: verifying %s\n", l.Spec)
			if verr := h.verify(l.Spec, l.Base); verr != nil {
				report(ctx, e, bin, l.Line, mergetrain.ResultVerifiedFail, "", verr.Error())
				continue
			}
			report(ctx, e, bin, l.Line, mergetrain.ResultVerifiedOK, "", "")
		case l.Action == mergetrain.ActionRebuild:
			fmt.Fprintf(e.Stdout, "train: building the bind again on %s (%s)\n", l.Base, l.Why)
			nb, rerr := h.rebuild(l.Base)
			if rerr != nil {
				return trainOutcome{kind: trainFailed, err: rerr}
			}
			if code, why := report(ctx, e, bin, l.Line, mergetrain.ResultRebuilt, nb, ""); code != 0 {
				return trainOutcome{kind: trainFailed, why: "train: the rebuilt bind was refused: " + why}
			}
		case l.Action == mergetrain.ActionPush:
			pushLine = true
			fmt.Fprintln(e.Stdout, "train: pushing")
			ok, why := h.push(l.Spec)
			if ok {
				// a push that succeeded is the landing, whatever the train answers (review 002 F4)
				if code, _ := report(ctx, e, bin, l.Line, mergetrain.ResultLanded, l.Spec, ""); code != 0 {
					h.fetched()
					report(ctx, e, bin, l.Line, mergetrain.ResultLanded, l.Spec, "")
				}
				return trainOutcome{kind: trainLanded, spec: l.Spec}
			}
			main := h.fetched()
			report(ctx, e, bin, l.Line, mergetrain.ResultPushRejected, main, why)
		}
	}
	<-s.done
	if !seen && s.code == 3 {
		return trainOutcome{kind: trainUnavailable, why: firstNonEmpty(strings.TrimSpace(lastLine(s.stderr.String())), "no train answered")}
	}
	if !seen {
		return trainOutcome{kind: trainFailed, why: "train: znlive train-enqueue exited " + strconv.Itoa(s.code) + ": " + strings.TrimSpace(lastLine(s.stderr.String()))}
	}
	if pushLine {
		return trainOutcome{kind: trainLost, why: "znlive went away after a push it rejected"}
	}
	return trainOutcome{kind: trainLost, why: "znlive went away"}
}

// lastLine is the last non-empty line of s.
func lastLine(s string) string {
	ls := strings.Split(strings.TrimSpace(s), "\n")
	return ls[len(ls)-1]
}
