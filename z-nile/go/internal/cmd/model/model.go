package model

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/spendutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/gitx"
	"znile/internal/store"
)

const usageText = "usage: ./zn model <activity|alias> [--risk easy|normal|risky | --for <id>] [--cli <name>]\n       ./zn model --can [--cli <name>]"

var (
	claudeSubagentRe = regexp.MustCompile(`^claude-(haiku|sonnet|opus|fable)-`)
	claimStampRe     = regexp.MustCompile(`^(preparing-[A-Za-z0-9-]+)$`)
	designRevNumRe   = regexp.MustCompile(`^design-review-(\d+)\.md$`)
	listsModelsCLIs  = map[string]bool{"agent": true, "agy": true, "grok": true}
	writerPhase      = map[string]string{
		"design-review": "prep",
		"raft-review":   "prep",
		"code-review":   "build",
		"final-review":  "build",
	}
)

// SubagentWord returns the Claude Agent tool model family word for model on cliName, or "-".
func SubagentWord(cliName, modelName string) string {
	if cliName != "claude" {
		return "-"
	}
	if m := claudeSubagentRe.FindStringSubmatch(modelName); m != nil {
		return m[1]
	}
	return "-"
}

// Line formats the single key=value output line printed by `./zn model`.
func Line(activity, level string, spec guardutil.Spec, same *bool) string {
	actVal := activity
	if actVal == "" {
		actVal = "-"
	}
	lvlVal := level
	if lvlVal == "" {
		lvlVal = "-"
	}
	aliasVal := spec.Alias
	if aliasVal == "" {
		aliasVal = "-"
	}
	effortVal := spec.Effort
	if effortVal == "" {
		effortVal = "-"
	}
	ctxVal := "-"
	if spec.Context > 0 {
		ctxVal = strconv.Itoa(spec.Context)
	}
	fields := []string{
		"activity=" + actVal,
		"level=" + lvlVal,
		"cli=" + spec.CLI,
		"alias=" + aliasVal,
		"model=" + spec.Model,
		"effort=" + effortVal,
		"context=" + ctxVal,
		"subagent=" + SubagentWord(spec.CLI, spec.Model),
	}
	if same != nil {
		if *same {
			fields = append(fields, "same-model=yes")
		} else {
			fields = append(fields, "same-model=no")
		}
	}
	if spec.Entries > 1 {
		fields = append(fields, fmt.Sprintf("entry=%d/%d", spec.Entry, spec.Entries))
	}
	return strings.Join(fields, " ")
}

// SessionModel reads and validates the live session model when cliName runs multiple models without subagents.
func SessionModel(env map[string]string, layers []guardutil.ModelsLayer, cliName string) (string, string, error) {
	needs, err := guardutil.NeedsSession(layers, cliName)
	if err != nil {
		return "", "", err
	}
	if !needs {
		return "", "", nil
	}
	held, err := guardutil.ModelsOf(layers, cliName)
	if err != nil {
		return "", "", err
	}
	var named, why string
	switch cliName {
	case "agy":
		named, why = guardutil.AgyModel(env)
	case "agent":
		named, why = guardutil.AgentModel(env)
	case "grok":
		named, why = guardutil.GrokModel(env)
	default:
		return "", fmt.Sprintf("%s runs more than one model (%s) and z-nile cannot read which one this session runs: give %s one model in .models.toml", cliName, strings.Join(held, ", "), cliName), nil
	}
	if named == "" {
		return "", fmt.Sprintf("%s runs more than one model (%s): %s", cliName, strings.Join(held, ", "), why), nil
	}
	if !slices.Contains(held, named) {
		extra := ""
		if listsModelsCLIs[cliName] {
			extra = fmt.Sprintf(" (`%s models` prints the ids)", cliName)
		}
		return "", fmt.Sprintf("%s is not a model of %s (%s): switch this session with /model to one of them%s, or place the model in .models.toml", named, cliName, strings.Join(held, ", "), extra), nil
	}
	return named, "", nil
}

// Target returns the item or raft ID passed to `./zn dispatch` for activity.
func Target(activity, id, raft string) string {
	step, ok := guardutil.DispatchSteps[guardutil.WriterOf(activity)]
	if ok && step.Raft && raft != "" {
		return raft
	}
	return id
}

// DispatchLine returns the `./zn dispatch ... --cli agy` hand-off command for activity.
func DispatchLine(activity, id, raft string) (string, error) {
	return dispatchLine(activity, id, raft, "agy")
}

// dispatchLine returns the headless hand-off for activity on cliName (agy when cliName is empty).
func dispatchLine(activity, id, raft, cliName string) (string, error) {
	if cliName == "" {
		cliName = "agy"
	}
	step, ok := guardutil.DispatchSteps[guardutil.WriterOf(activity)]
	if !ok {
		return "", fmt.Errorf("%s has no dispatch step", activity)
	}
	mode := ""
	if step.Mode != "" {
		mode = " --mode " + step.Mode
	}
	return fmt.Sprintf("./zn dispatch %s %s%s --cli %s", step.Step, Target(activity, id, raft), mode, cliName), nil
}

// GiveBack returns the command that releases a preparing claim before handing off to dispatch, or "".
func GiveBack(activity, id, raft string) string {
	step, ok := guardutil.DispatchSteps[guardutil.WriterOf(activity)]
	if !ok {
		return ""
	}
	target := Target(activity, id, raft)
	switch step.Step {
	case "z-design":
		return "./zn status " + target + " new"
	case "z-raft":
		return "./zn release " + target
	}
	return ""
}

// ClaimIn extracts a `preparing-...` claim stamp from document text, or "" if unclaimed.
func ClaimIn(text string) string {
	fm := cli.LenientFront(text)
	if m := claimStampRe.FindStringSubmatch(fm["status"]); m != nil {
		return m[1]
	}
	return ""
}

func layersAtOrigin(ctx context.Context, dir string, env []string, itemDir string) ([]guardutil.ModelsLayer, error) {
	return guardutil.WalkLayersAt(itemDir, func(rel string) (string, bool) {
		out, _, code, err := cli.GitRun(ctx, dir, env, "show", "origin/main:"+rel)
		if err != nil || code != 0 {
			return "", false
		}
		return out, true
	}, func(string) bool {
		return false
	})
}

func raftOf(dir string, item *store.Item) string {
	if item.Kind == store.KindRaft {
		return item.ID
	}
	raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(item.Doc)))
	if err != nil {
		return ""
	}
	return cli.LenientFront(string(raw))["raft"]
}

func authorsOf(dir string, tracker *store.Tracker, item *store.Item, activity string) ([]string, string) {
	phase, ok := writerPhase[activity]
	if item == nil || !ok {
		return nil, ""
	}
	owners := []store.Item{*item}
	if item.Kind == store.KindRaft && phase == "build" {
		mItems, err := tracker.Members(item.ID)
		if err != nil {
			return nil, fmt.Sprintf("model: the writer's model could not be read (the spend rows of %s could not be read (%s)): same-model is not reported", item.ID, err.Error())
		}
		owners = mItems
	}
	found := make([]string, 0)
	for _, owner := range owners {
		lifeCut := spendutil.ItemLifeCut(filepath.Join(dir, filepath.FromSlash(owner.Doc)))
		rows, err := spendutil.RowsForItem(context.Background(), dir, nil, owner.ID, filepath.Join(dir, filepath.FromSlash(owner.Dir)), lifeCut, false)
		if err != nil {
			return nil, fmt.Sprintf("model: the writer's model could not be read (the spend rows of %s could not be read (%s)): same-model is not reported", item.ID, err.Error())
		}
		for _, row := range rows {
			if row.Phase == phase && row.Model != "" && !slices.Contains(found, row.Model) {
				found = append(found, row.Model)
			}
		}
	}
	if len(found) == 0 {
		return nil, fmt.Sprintf("model: the writer's model could not be read (%s has no %s spend row with a model): same-model is not reported", item.ID, phase)
	}
	return found, ""
}

func handOffFirst(ctx context.Context, dir string, env []string, tracker *store.Tracker, activity string, item *store.Item, raft string) (first, blocked string, err error) {
	step, ok := guardutil.DispatchSteps[guardutil.WriterOf(activity)]
	giveBack := GiveBack(activity, item.ID, raft)
	if !ok || giveBack == "" {
		return "", "", nil
	}
	targetID := Target(activity, item.ID, raft)
	target, err := tracker.Get(targetID)
	if err != nil {
		return "", "", err
	}
	name := "raft-" + strings.ToLower(targetID)
	if step.Step == "z-design" {
		name = "prep-" + target.Slug
	}
	shown, _, code, gerr := cli.GitRun(ctx, dir, env, "show", "origin/main:"+target.Doc)
	stamp := ""
	if gerr == nil && code == 0 {
		busRecs, _ := stateutil.ReadStatusOverlay(ctx, dir, env, true, false)
		docBlob := stateutil.OriginBlobSHA(ctx, dir, env, target.Doc)
		eff, effStamp, _ := stateutil.EffectiveStatusOverlayFor(cli.LenientFront(shown), string(target.State), docBlob, busRecs, targetID)
		if eff == "preparing" && claimStampRe.MatchString(effStamp) {
			stamp = effStamp
		}
	}
	if stamp == "" {
		return "", "", nil
	}
	commonOut, _, cCode, cErr := cli.GitRun(ctx, dir, env, "rev-parse", "--path-format=absolute", "--git-common-dir")
	top := "."
	if cErr == nil && cCode == 0 {
		top = strings.TrimSuffix(strings.TrimSpace(commonOut), "/.git")
	}
	wtDir := top + "/.worktree/" + name
	memo := wtDir + "/.cache/tracker-claim-" + targetID
	held := ""
	if guardutil.IsFile(memo) {
		if raw, rerr := os.ReadFile(memo); rerr == nil {
			held = strings.TrimSpace(string(raw))
		}
	}
	if held != stamp {
		why := fmt.Sprintf("%s is claimed on origin/main (%s) and %s, where a dispatched %s works, does not hold that claim, so the step could not claim it", targetID, stamp, name, step.Step)
		if step.Step == "z-raft" {
			return "", fmt.Sprintf("%s: if this worktree claimed it with ./zn status %s preparing (which no worktree remembers), give it back with ./zn status %s new and ask again; else it waits for the claim's holder", why, targetID, targetID), nil
		}
		return "", why + ": it waits for the claim's holder", nil
	}
	dirty := false
	if guardutil.IsDir(wtDir) {
		stOut, _, stCode, stErr := cli.GitRun(ctx, dir, env, "-C", wtDir, "status", "--porcelain")
		if stErr == nil && stCode == 0 && stOut != "" {
			dirty = true
		}
	}
	commitPart := ""
	if dirty {
		commitPart = fmt.Sprintf(`commit what %s holds (git -C %s add -A && git -C %s commit -m "%s: draft before the hand-off"), `, name, wtDir, wtDir, targetID)
	}
	back := giveBack
	if step.Step == "z-raft" {
		back = "./zn release " + targetID
	}
	return fmt.Sprintf("%sgive the claim back with %s, then ", commitPart, back), "", nil
}

// Run executes `./zn model` and returns its exit code (0 ok, 1 cannot deliver, 2 usage/config error).
func Run(ctx context.Context, pos []string, flagOpts map[string][]string, opts query.Options) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	dir := opts.Dir
	if dir == "" {
		dir = "."
	}
	stdout := opts.Stdout
	if stdout == nil {
		stdout = os.Stdout
	}
	stderr := opts.Stderr
	if stderr == nil {
		stderr = os.Stderr
	}
	die := func(code int, msg string) int {
		fmt.Fprintln(stderr, msg)
		return code
	}

	for _, k := range guardutil.SortedKeys(flagOpts) {
		if k != "--risk" && k != "--for" && k != "--cli" && k != "--can" {
			return die(2, fmt.Sprintf("model: unknown option %s\n%s", k, usageText))
		}
	}
	can := len(flagOpts["--can"]) > 0
	target := ""
	if len(pos) > 0 {
		target = pos[0]
	}
	hasRisk := len(flagOpts["--risk"]) > 0
	hasFor := len(flagOpts["--for"]) > 0
	if (can && (target != "" || hasRisk || hasFor)) || (!can && target == "") || len(pos) > 1 {
		why := "name an activity or an alias"
		if can {
			why = "--can takes only --cli"
		}
		return die(2, fmt.Sprintf("model: %s\n%s", why, usageText))
	}
	if hasRisk && hasFor {
		return die(2, fmt.Sprintf("model: --risk and --for both name the level: pass one\n%s", usageText))
	}

	envMap := guardutil.EnvMap(opts.Env)
	cliFlag := ""
	if vals := flagOpts["--cli"]; len(vals) > 0 {
		cliFlag = vals[0]
	}
	cliName, clash := guardutil.CLIOf(cliFlag, envMap)
	if cliName == "" {
		if clash != "" {
			return die(2, "model: "+clash)
		}
		return die(2, "model: which CLI is this? pass --cli <name> or set ZN_CLI (claude, grok, agent, kimi, agy)")
	}
	if !slices.Contains(guardutil.CLIs, cliName) {
		return die(2, fmt.Sprintf("model: %s is not a supported CLI (%s)", cliName, strings.Join(guardutil.CLIs, ", ")))
	}
	isAlias := target != "" && slices.Contains(guardutil.Aliases, target)
	if target != "" && !isAlias && !guardutil.IsActivity(target) {
		return die(2, fmt.Sprintf("model: %s is not an activity or an alias (%s; %s)", target, strings.Join(guardutil.Activities, ", "), strings.Join(guardutil.Aliases, ", ")))
	}

	walkDir := "."
	level := "normal"
	var forItem *store.Item
	var tracker *store.Tracker
	if hasFor {
		var err error
		tracker, err = store.OpenTracker(dir)
		if err != nil {
			return die(2, "model: "+err.Error())
		}
		item, err := tracker.Get(flagOpts["--for"][0])
		if err != nil {
			return die(2, "model: "+err.Error())
		}
		walkDir = item.Dir
		forItem = item
		level, err = query.ItemRiskLevel(dir, tracker, item)
		if err != nil {
			return die(2, "model: "+err.Error())
		}
	} else if hasRisk {
		v := flagOpts["--risk"][0]
		if v != "easy" && v != "normal" && v != "risky" {
			prob := "risk is empty: easy, normal or risky"
			if v != "" {
				prob = fmt.Sprintf("risk is %s: easy, normal or risky", v)
			}
			return die(2, "model: --risk: "+prob)
		}
		level = v
	}

	if _, _, code, err := cli.GitRun(ctx, dir, opts.Env, "rev-parse", "--verify", "-q", "origin/main"); err != nil || code != 0 {
		return die(2, "model: cannot read .models.toml from origin/main: fetch, or check the remote")
	}
	layers, err := layersAtOrigin(ctx, dir, opts.Env, walkDir)
	if err != nil {
		return die(2, "model: "+err.Error())
	}
	session, sessionProb, err := SessionModel(envMap, layers, cliName)
	if err != nil {
		return die(2, "model: "+err.Error())
	}
	if sessionProb != "" {
		return die(2, "model: "+sessionProb)
	}
	if can {
		list, err := guardutil.CanList(layers, cliName, session)
		if err != nil {
			return die(2, "model: "+err.Error())
		}
		fmt.Fprintln(stdout, strings.Join(list, ","))
		return 0
	}

	if isAlias {
		spec, why, err := guardutil.ResolveAlias(layers, cliName, target)
		if err != nil {
			return die(2, "model: "+err.Error())
		}
		if spec == nil {
			return die(1, fmt.Sprintf("model: %s cannot deliver %s: %s", cliName, target, why))
		}
		if session != "" && spec.Model != session {
			return die(1, fmt.Sprintf("model: %s cannot deliver %s: this session runs %s, and %s on %s is %s", cliName, target, session, target, cliName, spec.Model))
		}
		fmt.Fprintln(stdout, Line("", "", *spec, nil))
		if cfg, cerr := guardutil.Config(layers); cerr == nil && cfg.Legacy {
			fmt.Fprintf(stderr, "model: this walk has no [activities] yet: %s is the implementation role's model on %s\n", target, cliName)
		}
		return 0
	}

	activity := target
	turn, terr := query.TurnFor(dir, tracker, forItem, activity)
	if terr != nil {
		return die(2, "model: "+terr.Error())
	}
	authors, authorNote := authorsOf(dir, tracker, forItem, activity)
	if forItem != nil && forItem.Kind == store.KindRaft && activity == "final-review" && len(authors) == 0 {
		guess, _ := guardutil.BuilderGuessAt(layers, cliName, level, turn)
		if guess != "" {
			authorNote = fmt.Sprintf("model: the builder's model is a guess (%s: what code resolves to on %s; no spend row names it): same-model is not reported", guess, cliName)
		} else {
			authorNote = "model: the builder's model could not be read: same-model is not reported"
		}
	}

	spec, why, err := guardutil.ResolveReviewAt(layers, cliName, activity, level, authors, session, turn)
	if err != nil {
		return die(2, "model: "+err.Error())
	}
	if spec == nil {
		need, nerr := guardutil.Need(layers, activity, level)
		if nerr != nil {
			return die(2, "model: "+nerr.Error())
		}
		waiting, werr := guardutil.WaitingAt(layers, activity, level, turn)
		if werr != nil {
			return die(2, "model: "+werr.Error())
		}
		return die(1, fmt.Sprintf("model: %s cannot deliver %s/%s (%s): %s; waiting for a worker with %s", cliName, activity, level, need, why, waiting))
	}

	var samePtr *bool
	if len(authors) > 0 {
		b := spec.SameAsAuthor
		samePtr = &b
	}
	line := Line(activity, level, *spec, samePtr)

	handOff := session != "" && spec.Model != session && guardutil.Delegated(cliName, activity) && guardutil.DelegatingSession(envMap)
	note := ""
	if handOff {
		id := "<id>"
		raft := ""
		if forItem != nil {
			id = forItem.ID
			raft = raftOf(dir, forItem)
		}
		command, derr := dispatchLine(activity, id, raft, cliName)
		if derr != nil {
			return die(2, "model: "+derr.Error())
		}
		stepFor := Target(activity, id, raft)
		first, blocked := "", ""
		if forItem != nil {
			var herr error
			first, blocked, herr = handOffFirst(ctx, dir, opts.Env, tracker, activity, forItem, raft)
			if herr != nil {
				return die(2, "model: "+herr.Error())
			}
		}
		if blocked != "" {
			return die(1, "model: "+blocked)
		}
		line = fmt.Sprintf("%s session=%s run=dispatch", line, session)
		note = fmt.Sprintf("model: this session runs %s: %srun %s in the background and follow it with ./zn dispatch status %s", session, first, command, stepFor)
	}

	fmt.Fprintln(stdout, line)
	if note != "" {
		fmt.Fprintln(stderr, note)
	}
	if authorNote != "" {
		fmt.Fprintln(stderr, authorNote)
	}

	if forItem != nil && forItem.State != store.StateDone && tracker != nil {
		// a staged item (f0618) is read from its stage, where its reviews are
		runner := openRunner(ctx, guardutil.Env{RepoRoot: dir, Environ: opts.Env, Stderr: stderr}, tracker, forItem.ID)
		defer runner.done()
		if staged, serr := runner.tracker.Get(forItem.ID); runner.staged && serr == nil && staged != nil {
			forItem = staged
		}
		switch {
		case activity == "design-review" && forItem.Kind == store.KindIssue:
			roundNum := 0
			for _, name := range runner.readDirNames(forItem.Dir) {
				if m := designRevNumRe.FindStringSubmatch(name); m != nil {
					if n, nerr := strconv.Atoi(m[1]); nerr == nil && n > roundNum {
						roundNum = n
					}
				}
			}
			if roundNum == 0 {
				runner.record(forItem.ID, "prep-piece", "")
			} else {
				runner.record(forItem.ID, "design-review", fmt.Sprintf("design-refute-%03d", roundNum))
			}
		case activity == "raft-review" && forItem.Kind == store.KindRaft:
			runner.record(forItem.ID, "prep-piece", "")
		case activity == "design-answer":
			var existing []SpendRow
			raftID := ""
			if forItem.Kind == store.KindRaft {
				raftID = forItem.ID
				if mItems, merr := runner.tracker.Members(forItem.ID); merr == nil {
					for _, m := range mItems {
						if rows, rerr := runner.readItemRows(m); rerr == nil {
							existing = append(existing, rows...)
						}
					}
				}
			} else {
				if rows, rerr := runner.readItemRows(*forItem); rerr == nil {
					existing = rows
				}
			}
			files := runner.readDirNames(forItem.Dir)
			pending := autospendUnrowed(files, existing, runner.readFiledLog(forItem.ID), raftID)
			if len(pending) > 0 {
				runner.record(forItem.ID, "design-review", pending[0])
			}
		}
	}

	return 0
}
