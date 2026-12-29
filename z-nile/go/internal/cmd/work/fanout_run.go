package work

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"znile/internal/cmd/cli"
	"znile/internal/dispatch"
	"znile/internal/gitx"
	"znile/internal/ideawork"
	"znile/internal/plumbing"
)

// ExecFunc executes a logical command argv (e.g. ["./zn", "dispatch", "R0010"]) and returns its exit code and output.
type ExecFunc func(ctx context.Context, argv []string) (exitCode int, output string)

// StageProbe checks whether an unlanded plumbing stage exists for id and kind, and whether a capture stage holds idea-review-001.md.
type StageProbe func(id, kind string) (exists, hasIdeaReview bool)

// FanoutStop records a single task failure or stop emitted during RunFanoutLoop.
type FanoutStop struct {
	ID       string `json:"id"`
	ExitCode int    `json:"exit_code"`
	Reason   string `json:"reason"`
}

// FanoutResult summarizes the waves, completions, stops, and isolated units produced by RunFanoutLoop.
type FanoutResult struct {
	Waves      int               `json:"waves"`
	Completed  []string          `json:"completed"`
	Stopped    []FanoutStop      `json:"stopped"`
	Isolated   map[string]string `json:"isolated"`
	GlobalStop string            `json:"global_stop"`
}

// ResolveZNExecutable returns <mainRoot>/zn when it exists and is executable, otherwise os.Executable().
func ResolveZNExecutable(mainRoot string) string {
	if mainRoot != "" {
		cand := filepath.Join(mainRoot, "zn")
		if info, err := os.Stat(cand); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return cand
		}
	}
	if exe, err := os.Executable(); err == nil && exe != "" {
		return exe
	}
	return "zn"
}

// ClassifyStop maps a child command exit code and output to a normalized stop reason and global-stop flag.
func ClassifyStop(exitCode int, output string) (reason string, global bool) {
	if exitCode == 0 {
		return "", false
	}
	low := strings.ToLower(output)
	switch exitCode {
	case dispatch.ExitUser:
		return "questions.md", false
	case dispatch.ExitGate:
		switch {
		case strings.Contains(low, "ready to land") || strings.Contains(low, "awaiting-land"):
			return "pending land", false
		case strings.Contains(low, "auto_merge") || strings.Contains(low, "merge gate") || strings.Contains(low, "waits for a merge"):
			return "pending merge gate", false
		default:
			return "pending approval", false
		}
	case dispatch.ExitTripwire:
		return "tripwire", true
	case dispatch.ExitPaused:
		return "paused-main", true
	default:
		if strings.Contains(low, "check.sh") || strings.Contains(low, "check failed") {
			return "failing check.sh", false
		}
		return fmt.Sprintf("failed (exit %d)", exitCode), false
	}
}

func defaultStageProbe(mainRoot string) StageProbe {
	return func(id, kind string) (exists, hasIdeaReview bool) {
		if mainRoot == "" {
			return false, false
		}
		meta, dir, found, err := plumbing.FindStage(mainRoot, id)
		if err != nil || !found || string(meta.Kind) != kind {
			return false, false
		}
		if kind == "capture" {
			itemPath := filepath.Join(dir, filepath.FromSlash(meta.ItemDir))
			revPath := filepath.Join(itemPath, ideaReview)
			docPath := filepath.Join(itemPath, id+".md")
			revBytes, revErr := os.ReadFile(revPath)
			if revErr != nil || strings.TrimSpace(string(revBytes)) == "" {
				return true, false
			}
			docBytes, docErr := os.ReadFile(docPath)
			if docErr != nil {
				// Synthetic stage fixture carrying only the review file.
				return true, true
			}
			stagedIdea := strings.TrimSpace(cli.LenientFront(string(docBytes))["idea"])
			if stagedIdea == "queued" {
				return true, false
			}
			if meta.BaseSHA != "" {
				baseDoc, _, gerr := gitx.Run(context.Background(), mainRoot, nil, "show", meta.BaseSHA+":"+meta.ItemDir+"/"+id+".md")
				if gerr != nil {
					return true, false
				}
				if strings.TrimSpace(cli.LenientFront(baseDoc)["idea"]) == "queued" {
					hasIdeaReview = stagedIdea == "challenged" && ideawork.ReviewBasis(string(revBytes)) == ideawork.BasisDigest(baseDoc)
					return true, hasIdeaReview
				}
			}
			hasIdeaReview = true
		}
		return true, hasIdeaReview
	}
}

func executeFanoutTask(ctx context.Context, task FanoutTask, execFn ExecFunc, stageProbe StageProbe) (exitCode int, reason string, global bool) {
	switch task.Kind {
	case "idea":
		exists, hasRev := false, false
		if stageProbe != nil {
			exists, hasRev = stageProbe(task.ID, "capture")
		}
		if !(exists && hasRev) {
			ideaArgv := []string{"zn", "idea", task.ID}
			if slices.Contains(task.Argv, "--mature") {
				ideaArgv = append(ideaArgv, "--mature")
			}
			code, out := execFn(ctx, ideaArgv)
			if code != 0 {
				r, g := ClassifyStop(code, out)
				return code, r, g
			}
		}
		landArgv := []string{"zn", "publish", "--capture", task.ID}
		if slices.Contains(task.Argv, "--mature") {
			landArgv = append(landArgv, "-m", "tracker: new "+task.ID)
		}
		code, out := execFn(ctx, landArgv)
		if code != 0 {
			r, g := ClassifyStop(code, out)
			return code, r, g
		}
		return 0, "", false
	case "design":
		if stageProbe != nil {
			if exists, _ := stageProbe(task.ID, "prep"); exists {
				return dispatch.ExitGate, "pending prep publish", false
			}
		}
		code, out := execFn(ctx, task.Argv)
		if code != 0 {
			r, g := ClassifyStop(code, out)
			return code, r, g
		}
		if stageProbe != nil {
			if exists, _ := stageProbe(task.ID, "prep"); exists {
				return dispatch.ExitGate, "pending prep publish", false
			}
		}
		return 0, "", false
	default:
		code, out := execFn(ctx, task.Argv)
		if code != 0 {
			r, g := ClassifyStop(code, out)
			return code, r, g
		}
		return 0, "", false
	}
}

// RunFanoutLoop executes up to maxWaves bounded concurrent fan-out waves and isolates stopped items and their dependents.
func RunFanoutLoop(ctx context.Context, collect func(context.Context) (Input, error), execFn ExecFunc, stageProbe StageProbe, opts FanoutOpts, maxWaves int) (FanoutResult, error) {
	if maxWaves <= 0 {
		maxWaves = DefaultFanoutMaxWaves
	}
	maxConc := opts.MaxConcurrency
	if maxConc <= 0 {
		maxConc = DefaultFanoutConcurrency
	}
	opts.MaxConcurrency = maxConc
	runtimeStops := make(map[string]string, len(opts.Isolated))
	for id, reason := range opts.Isolated {
		if reason != "" {
			runtimeStops[id] = reason
		}
	}
	res := FanoutResult{
		Completed: []string{},
		Stopped:   []FanoutStop{},
		Isolated:  map[string]string{},
	}
	type taskKey struct {
		id   string
		kind string
	}
	doneKeys := make(map[taskKey]bool)
	var lastIn Input
	haveIn := false

	for wave := 0; wave < maxWaves; wave++ {
		if err := ctx.Err(); err != nil {
			if haveIn && len(res.Isolated) == 0 {
				res.Isolated = mergeIsolated(lastIn, runtimeStops, opts.Isolated)
			}
			finalizeFanoutResult(&res)
			return res, err
		}
		in, err := collect(ctx)
		if err != nil {
			if haveIn && len(res.Isolated) == 0 {
				res.Isolated = mergeIsolated(lastIn, runtimeStops, opts.Isolated)
			}
			finalizeFanoutResult(&res)
			return res, err
		}
		lastIn = in
		haveIn = true
		opts.Isolated = runtimeStops
		plan := PlanFanout(in, opts)
		runnable := make([]FanoutTask, 0, len(plan.Tasks))
		for _, t := range plan.Tasks {
			if doneKeys[taskKey{id: t.ID, kind: t.Kind}] {
				continue
			}
			runnable = append(runnable, t)
		}
		if len(runnable) == 0 {
			res.Isolated = mergeIsolated(lastIn, runtimeStops, plan.Isolated)
			break
		}
		res.Waves++

		sem := make(chan struct{}, maxConc)
		var wg sync.WaitGroup
		var mu sync.Mutex
		for _, task := range runnable {
			mu.Lock()
			stopAll := res.GlobalStop != ""
			mu.Unlock()
			if stopAll || ctx.Err() != nil {
				break
			}
			sem <- struct{}{}
			wg.Add(1)
			go func(t FanoutTask) {
				defer wg.Done()
				defer func() { <-sem }()
				code, reason, global := executeFanoutTask(ctx, t, execFn, stageProbe)
				mu.Lock()
				defer mu.Unlock()
				if code == 0 {
					doneKeys[taskKey{id: t.ID, kind: t.Kind}] = true
					res.Completed = append(res.Completed, t.ID)
					return
				}
				res.Stopped = append(res.Stopped, FanoutStop{ID: t.ID, ExitCode: code, Reason: reason})
				runtimeStops[t.ID] = reason
				if global && res.GlobalStop == "" {
					res.GlobalStop = reason
				}
			}(task)
		}
		wg.Wait()
		res.Isolated = mergeIsolated(lastIn, runtimeStops, plan.Isolated)
		if res.GlobalStop != "" {
			break
		}
	}
	finalizeFanoutResult(&res)
	return res, nil
}

func finalizeFanoutResult(res *FanoutResult) {
	slices.Sort(res.Completed)
	res.Completed = slices.Compact(res.Completed)
	slices.SortFunc(res.Stopped, func(a, b FanoutStop) int {
		if a.ID < b.ID {
			return -1
		}
		if a.ID > b.ID {
			return 1
		}
		return 0
	})
}

func mergeIsolated(in Input, runtimeStops, staticIsolated map[string]string) map[string]string {
	merged := make(map[string]string, len(staticIsolated)+len(runtimeStops))
	for id, reason := range staticIsolated {
		if reason != "" {
			merged[id] = reason
		}
	}
	for id, reason := range runtimeStops {
		if reason != "" {
			merged[id] = reason
		}
	}
	return IsolateDependents(in, merged)
}
