// Package finish implements the native Go `./zn finish` command.
package finish

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/model"
	"znile/internal/cmd/query"
	"znile/internal/cmd/stateutil"
	"znile/internal/fsx"
	"znile/internal/store"
)

type notStartedErr struct{}

// Error implements the error interface.
func (notStartedErr) Error() string { return "not started" }

// Run executes `./zn finish <issue-id>` and returns its exit code (0, 1, or 75 when the gate queue is busy).
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	e := env.Normalized()
	if err := runFinish(ctx, e, args); err != nil {
		if errors.Is(err, notStartedErr{}) {
			return deliveryutil.ExitGateNotStarted(e.Stderr)
		}
		return stateutil.WriteErr(e.Stderr, "finish", err)
	}
	return 0
}

func runFinish(ctx context.Context, e guardutil.Env, args []string) error {
	pos, _ := cli.ParseFlags(args, nil)
	if len(pos) == 0 || pos[0] == "" {
		return stateutil.CLIFail("usage: finish <issue-id>")
	}
	id := pos[0]
	stOut, stErr, stCode, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "status", "--porcelain")
	if err != nil || stCode != 0 {
		return deliveryutil.GitFailure([]string{"status", "--porcelain"}, stCode, stOut, stErr, err)
	}
	if stOut != "" {
		return stateutil.CLIFail("commit everything first (./zn commit); finish needs a clean tree")
	}
	tracker, err := store.OpenTracker(e.RepoRoot)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	issue, err := tracker.Get(id)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	if issue.Kind != store.KindIssue {
		return stateutil.CLIFailf("%s is not an issue", id)
	}
	branch, err := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "branch", "--show-current")
	if err != nil {
		return err
	}
	layer, ok := guardutil.ParseLayer(branch)
	if !ok || layer.Issue != id {
		return stateutil.CLIFailf("finish %s on its layer branch (this is %s)", id, branch)
	}

	refusal, err := model.Guard(ctx, e, "finish", id, nil)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	if refusal != "" {
		return stateutil.CLIFail(refusal)
	}

	hasOrigin := cli.HasOrigin(ctx, e.RepoRoot, e.Environ)
	if hasOrigin {
		if gout, fErr, fCode, ferr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "fetch", "--quiet", "origin"); ferr != nil || fCode != 0 {
			return deliveryutil.GitFailure([]string{"fetch", "--quiet", "origin"}, fCode, gout, fErr, ferr)
		}
	}
	raft, err := tracker.Get(layer.Raft)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	if dropped, gerr := deliveryutil.GuessesKept(ctx, e, *issue, []string{"origin/main", "origin/" + branch}); gerr != nil {
		return stateutil.EngineErr(gerr)
	} else if dropped != "" {
		return stateutil.CLIFail(dropped)
	}
	issues, err := deliveryutil.OrderedMembers(e.RepoRoot, tracker, *raft)
	if err != nil {
		return err
	}
	base, basePr, err := guardutil.LayerOneBase(ctx, e.RepoRoot, e.Environ, tracker, raft.ID, "HEAD", "")
	if err != nil {
		return stateutil.CLIFail(err.Error())
	}
	belowName := basePr
	if layer.Position == 1 && basePr == "main" {
		mainTip, _ := guardutil.MainTip(ctx, e.RepoRoot, e.Environ)
		if mbOut, _, mbCode, mbErr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "merge-base", mainTip, "HEAD"); mbErr == nil && mbCode == 0 {
			mbSha := strings.TrimSpace(mbOut)
			if mbSha != "" && mbSha != base && isAncestor(ctx, e, base, mbSha) {
				base = mbSha
			}
		}
	}
	if layer.Position > 1 {
		if layer.Position-2 >= len(issues) {
			return stateutil.CLIFailf("%s has no issue at layer %d", raft.ID, layer.Position-1)
		}
		below := issues[layer.Position-2]
		belowName = guardutil.Branch(raft.ID, layer.Position-1, below.ID)
		tip, tok := guardutil.LayerTip(ctx, e.RepoRoot, e.Environ, guardutil.Layer{
			Raft:     raft.ID,
			Position: layer.Position - 1,
			Issue:    below.ID,
			Name:     belowName,
		})
		if !tok || tip == "" {
			return stateutil.CLIFailf("%s does not exist: finish the layer below first", belowName)
		}
		base = tip
	}
	if !isAncestor(ctx, e, base, "HEAD") {
		return stateutil.CLIFailf("%s is not based on the layer below: ./zn restack %s", branch, raft.ID)
	}
	mainTip, _ := guardutil.MainTip(ctx, e.RepoRoot, e.Environ)
	if mainTip != "" {
		if mbOut, _, mbCode, mbErr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "merge-base", mainTip, "HEAD"); mbErr == nil && mbCode == 0 {
			mbHead := strings.TrimSpace(mbOut)
			if mbHead != "" && !isAncestor(ctx, e, mbHead, base) {
				return stateutil.CLIFailf("%s merged origin/main ahead of %s: commit your changes, run ./zn restack %s, then ./zn finish %s", branch, belowName, raft.ID, id)
			}
		}
	}

	readyRec := guardutil.ReadyRecordOf(ctx, e.RepoRoot, e.Environ, raft.ID)
	if readyRec.Lands {
		gap, gerr := deliveryutil.ApprovalGap(e.RepoRoot, tracker.Registry, *issue)
		if gerr != nil {
			return gerr
		}
		if gap != "" {
			fmt.Fprintf(e.Stdout, "note: %s is not approved (%s): %s will wait for ./zn approve %s before it lands\n", id, gap, raft.ID, id)
		}
	} else {
		_, _, catCode, catErr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "cat-file", "-e", "refs/remotes/origin/main:"+issue.Dir+"/"+query.ApprovalFile)
		onMain := catErr == nil && catCode == 0
		if drift := deliveryutil.ApprovalRefusal(e.RepoRoot, tracker.Registry, *issue, onMain); drift != "" {
			return stateutil.CLIFail(drift)
		}
	}

	layerPaths, err := deliveryutil.DiffPaths(ctx, e, base)
	if err != nil {
		return err
	}
	issueDocRaw, err := os.ReadFile(filepath.Join(e.RepoRoot, filepath.FromSlash(issue.Doc)))
	if err != nil {
		return stateutil.EngineErr(err)
	}
	issueDocText := string(issueDocRaw)
	mutantsPath := filepath.Join(e.RepoRoot, filepath.FromSlash(issue.Dir), "mutants.md")
	mutantsText := ""
	hasMutants := false
	if raw, rerr := os.ReadFile(mutantsPath); rerr == nil {
		mutantsText = string(raw)
		hasMutants = true
	}
	if why := deliveryutil.MutantsRefusal(deliveryutil.MutantsInput{
		TestPlan: guardutil.ExtractSection(issueDocText, "Test plan"),
		Risk:     cli.LenientFront(issueDocText)["risk"],
		Paths:    layerPaths,
		HasFile:  hasMutants,
		File:     mutantsText,
		Name:     id,
	}); why != nil {
		return stateutil.CLIFail(why.Error())
	}

	okCheck, checkCode, checkErr := deliveryutil.RunCheck(ctx, e, *issue, nil)
	if checkErr != nil {
		return checkErr
	}
	if !okCheck {
		if checkCode == deliveryutil.ExitNotStarted {
			return notStartedErr{}
		}
		return stateutil.CLIFailf("%s check.sh failed; not finished", id)
	}

	paths, err := deliveryutil.DiffPaths(ctx, e, base)
	if err != nil {
		return err
	}
	if len(paths) == 0 {
		return stateutil.CLIFailf("%s: nothing to finish", id)
	}
	if err := deliveryutil.WatchCapture(ctx, e, id, issue.Dir+"/acceptance", paths); err != nil {
		return err
	}

	resultsRel := issue.Dir + "/results.txt"
	resultsAbs := filepath.Join(e.RepoRoot, filepath.FromSlash(resultsRel))
	if err := fsx.ReplaceFile(resultsAbs, nil, 0o644); err != nil {
		return stateutil.EngineErr(err)
	}

	envMap := guardutil.EnvMap(e.Environ)
	greenPreflight := make([]string, 0)
	preflightOut := ""
	cleanupScratch := func() {
		if preflightOut != "" {
			_ = os.Remove(preflightOut)
		}
	}
	if deliveryutil.PreflightGate(e.Environ) != "promoted" {
		tmpBase := strings.TrimRight(envMap["TMPDIR"], "/")
		if tmpBase == "" {
			tmpBase = "/tmp"
		}
		tmpFile, terr := os.CreateTemp(tmpBase, "zn-preflight-results.*")
		if terr != nil {
			_ = os.Remove(resultsAbs)
			return stateutil.EngineErr(terr)
		}
		preflightOut = tmpFile.Name()
		_ = tmpFile.Close()
		for _, step := range deliveryutil.PreflightSteps() {
			var stepOk bool
			var stepCode int
			switch step.Kind {
			case "static":
				stepOk, stepCode = deliveryutil.StreamCommand(ctx, e.RepoRoot, e.Environ, e.Stdout, e.Stderr, "bash", "z-nile/check.sh", "--static")
			case "watch-check":
				stepOk, stepCode = deliveryutil.StreamCommand(ctx, e.RepoRoot, e.Environ, e.Stdout, e.Stderr, "lune", "run", "z-nile/watch-check")
			case "zn-help":
				_, hErr, hCode, herr := deliveryutil.CaptureCommand(ctx, e.RepoRoot, e.Environ, "./zn", "--help")
				stepCode = hCode
				stepOk = herr == nil && hCode == 0
				if !stepOk && hErr != "" {
					fmt.Fprint(e.Stderr, hErr)
				}
			case "spec":
				if step.Path != "" {
					rel := strings.TrimPrefix(step.Path, "z-nile/")
					stepOk, stepCode = deliveryutil.StreamCommand(ctx, e.RepoRoot, e.Environ, e.Stdout, e.Stderr,
						"lune", "run", "z-nile/specs", "--", "run", "--project", "z-nile", "--out", preflightOut, "--", rel)
				}
			}
			if !stepOk {
				status := "failed"
				if stepCode == deliveryutil.ExitNotStarted {
					status = "waiting for the gate queue"
				}
				fmt.Fprintln(e.Stderr, deliveryutil.PreflightLabel(step.Name, status))
				_ = os.Remove(resultsAbs)
				cleanupScratch()
				if stepCode == deliveryutil.ExitNotStarted {
					return notStartedErr{}
				}
				return stateutil.CLIFailf("finish: preflight %s failed; not finished", step.Name)
			}
			greenPreflight = append(greenPreflight, step.Name)
		}
	}

	if deliveryutil.DoneGate(e.Environ) == "promoted" {
		fmt.Fprintln(e.Stdout, "finish: inside a spec run, so the affected specs are skipped")
	} else {
		for _, project := range tracker.Registry.Projects {
			argv := append([]string{"run", "z-nile/affected", "--", "--project", project.Name, "--own-acceptance"}, paths...)
			lOut, lErr, lCode, lerr := deliveryutil.CaptureCommand(ctx, e.RepoRoot, e.Environ, "lune", argv...)
			if lerr != nil || lCode != 0 {
				_ = os.Remove(resultsAbs)
				cleanupScratch()
				return stateutil.CLIFailf("affected failed: %s", lErr)
			}
			specs := nonEmptyLines(lOut)
			homePrefix := ""
			if project.Home != "." && project.Home != "" {
				homePrefix = project.Home + "/"
			}
			remaining, satisfied := deliveryutil.PreflightSplit(specs, greenPreflight, homePrefix)
			if len(remaining) > 0 {
				runArgs := append([]string{"run", "z-nile/specs", "--", "run", "--project", project.Name, "--out", resultsRel, "--"}, remaining...)
				sOk, sCode := deliveryutil.StreamCommand(ctx, e.RepoRoot, e.Environ, e.Stdout, e.Stderr, "lune", runArgs...)
				if !sOk {
					_ = os.Remove(resultsAbs)
					cleanupScratch()
					if sCode == deliveryutil.ExitNotStarted {
						return notStartedErr{}
					}
					return stateutil.CLIFailf("%s: a spec the watch map selects is red", id)
				}
			}
			if len(satisfied) > 0 && preflightOut != "" && guardutil.IsFile(preflightOut) {
				scratchRaw, _ := os.ReadFile(preflightOut)
				curRaw, _ := os.ReadFile(resultsAbs)
				merged := deliveryutil.PreflightMergeResults(string(scratchRaw), string(curRaw), satisfied)
				_ = fsx.ReplaceFile(resultsAbs, []byte(merged), 0o644)
			}
		}
	}
	cleanupScratch()

	saved, err := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	if gout, rErr, rCode, rerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "reset", "--soft", base); rerr != nil || rCode != 0 {
		return deliveryutil.GitFailure([]string{"reset", "--soft", base}, rCode, gout, rErr, rerr)
	}

	reading := deliveryutil.SessionRunning(e.RepoRoot, envMap, guardutil.AgySession(envMap))
	fmt.Fprintf(e.Stdout, "session: %s\n", reading.Note)
	rowWritten := false
	if topOut, _, tCode, terr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "rev-parse", "--show-toplevel"); terr == nil && tCode == 0 {
		top := strings.TrimSpace(topOut)
		var tokPtr *int64
		if reading.HasTokens {
			v := reading.Tokens
			tokPtr = &v
		}
		var aiPtr *float64
		if reading.HasAI {
			v := reading.AI
			aiPtr = &v
		}
		row := model.SpendRow{
			When:       time.Now().UTC().Format("2006-01-02 15:04"),
			Subject:    "finish " + reading.Note,
			Added:      0,
			Removed:    0,
			Minutes:    0,
			How:        "measured",
			Phase:      "build",
			Tokens:     tokPtr,
			Model:      reading.Model,
			AI:         aiPtr,
			Unmeasured: guardutil.SessionFlags(reading),
		}
		planned := deliveryutil.PlanCostRows(ctx, top, e.Environ, map[string]string{id: issue.Dir}, map[string][]model.SpendRow{id: {row}}, false)
		if _, werr := deliveryutil.WriteCostFiles(top, planned); werr == nil {
			_ = deliveryutil.WriteCostBuffer(top, planned)
			rowWritten = true
		}
	}

	if gout, aErr, aCode, aerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "add", "-A"); aerr != nil || aCode != 0 {
		return deliveryutil.GitFailure([]string{"add", "-A"}, aCode, gout, aErr, aerr)
	}
	cachedOut, err := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "diff", "--cached", "--name-only")
	if err != nil {
		return err
	}
	if cachedOut == "" {
		if _, err := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "reset", "--hard", saved); err != nil {
			return err
		}
		return stateutil.CLIFailf("%s: nothing to finish", id)
	}
	message := guardutil.FinishSubject(id, guardutil.IssueTitle(e.RepoRoot, *issue))
	if gout, cErr, cCode, cerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "commit", "--quiet", "-m", message); cerr != nil || cCode != 0 {
		return deliveryutil.GitFailure([]string{"commit", "--quiet", "-m", message}, cCode, gout, cErr, cerr)
	}

	if hasOrigin {
		if !guardutil.Owns(branch, raft.ID) {
			return stateutil.CLIFailf("%s is not a layer of %s", branch, raft.ID)
		}
		remote, hasRemote := guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, "origin/"+branch)
		var pushErr string
		var pushCode int
		var perr error
		if hasRemote && remote != "" {
			_, pushErr, pushCode, perr = cli.GitRun(ctx, e.RepoRoot, e.Environ, "push", "--quiet", "--force-with-lease=refs/heads/"+branch+":"+remote, "origin", branch)
		} else {
			_, pushErr, pushCode, perr = cli.GitRun(ctx, e.RepoRoot, e.Environ, "push", "--quiet", "-u", "origin", branch)
		}
		if perr != nil || pushCode != 0 {
			return stateutil.EngineErr(fmt.Errorf("git push failed: %s", strings.TrimSpace(pushErr)))
		}
		if headOut, _, hCode, herr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "rev-parse", "HEAD"); herr == nil && hCode == 0 {
			deliveryutil.NotePushed(ctx, e, branch, strings.TrimSpace(headOut))
		}
	}

	emitter := deliveryutil.DefaultEmitter()
	emitter.Emit(ctx, e, "layer-finished", map[string]any{
		"unit":  id,
		"raft":  raft.ID,
		"round": layer.Position,
	})
	if rowWritten {
		var tok int64
		if reading.HasTokens {
			tok = reading.Tokens
		}
		var ai float64
		if reading.HasAI {
			ai = reading.AI
		}
		emitter.Spent(ctx, e, id, "build", reading.Model, tok, ai, 0)
	}
	fmt.Fprintf(e.Stdout, "finished %s: %s\n", branch, message)
	return nil
}

func isAncestor(ctx context.Context, e guardutil.Env, a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	_, _, code, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "merge-base", "--is-ancestor", a, b)
	return err == nil && code == 0
}

func nonEmptyLines(text string) []string {
	out := make([]string, 0)
	for _, line := range strings.Split(text, "\n") {
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}
