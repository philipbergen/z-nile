package eval

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"znile/internal/boundcmd"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/doctor"
	"znile/internal/cmd/guardutil"
	"znile/internal/eval"
	"znile/internal/fsx"
)

const exitInterrupt = 130

type resolvedSub struct {
	alias string
	spec  guardutil.Spec
	judge guardutil.Spec
}

type evalContext struct {
	suite    eval.Suite
	split    string
	selected []eval.Case
	layers   []guardutil.ModelsLayer
	subCLI   string
	subs     []resolvedSub
	pool     []string
	checking bool
	pathEnv  string
	guard    func(bin string) string
	usable   func(cli string) bool
}

func randomSeed() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func graderDigest(repoRoot, target string) string {
	data, err := os.ReadFile(filepath.Join(repoRoot, "z-nile", "evals", target, "grader.md"))
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func formatNothingWrittenTrip(err error) string {
	msg := err.Error()
	const marker = "; run evals in a worktree"
	if strings.Contains(msg, "; nothing written; run evals in a worktree") {
		return msg
	}
	if strings.Contains(msg, marker) {
		return strings.Replace(msg, marker, "; nothing written"+marker, 1)
	}
	return msg + "; nothing written; run evals in a worktree nothing else edits (./zn worktree)"
}

func prepareEvalContext(ctx context.Context, env guardutil.Env, p parsedArgs) (evalContext, int) {
	s, err := eval.LoadSuite(ctx, env.RepoRoot, p.target, env.Environ)
	if err != nil {
		fmt.Fprintln(env.Stderr, err)
		return evalContext{}, exitRefused
	}
	return prepareEvalContextWithSuite(ctx, env, p, s)
}

func prepareEvalContextWithSuite(ctx context.Context, env guardutil.Env, p parsedArgs, s eval.Suite) (evalContext, int) {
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
				return evalContext{}, exitRefused
			}
			if ok {
				filtered = append(filtered, c)
			}
		}
		if len(filtered) == 0 {
			fmt.Fprintf(env.Stderr, "eval: --case %q matched no cases in %s\n", p.caseGlob, split)
			return evalContext{}, exitRefused
		}
		selected = filtered
	}
	layers, err := guardutil.WalkLayers(env.RepoRoot, ".")
	if err != nil {
		fmt.Fprintf(env.Stderr, "eval: %v\n", err)
		return evalContext{}, exitRefused
	}
	subjectCLI, problem, err := guardutil.CLIFor(layers, s.Grader.Subject.Activity, p.cliFlag, cli.EnvLookup(env.Environ, "ZN_CLI"), "eval")
	if err != nil {
		fmt.Fprintf(env.Stderr, "eval: %v\n", err)
		return evalContext{}, exitRefused
	}
	if subjectCLI == "" {
		fmt.Fprintln(env.Stderr, problem)
		return evalContext{}, exitRefused
	}
	aliases := p.models
	if len(aliases) == 0 {
		aliases = []string{""}
	}
	var subs []resolvedSub
	seenModel := map[string]string{}
	for _, al := range aliases {
		sp, serr := eval.SubjectSpec(layers, subjectCLI, s.Grader, al)
		if serr != nil {
			fmt.Fprintln(env.Stderr, serr)
			return evalContext{}, exitRefused
		}
		id := guardutil.SpecID(sp)
		labelAlias := al
		if labelAlias == "" {
			labelAlias = sp.Alias
		}
		if prev, dup := seenModel[id]; dup && al != "" {
			fmt.Fprintf(env.Stderr, "eval: --model %s and --model %s both resolve to %s\n", prev, al, id)
			return evalContext{}, exitUsage
		}
		seenModel[id] = al
		subs = append(subs, resolvedSub{alias: labelAlias, spec: sp})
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
			return evalContext{}, exitRefused
		}
		if why := guard(subBin); why != "" {
			fmt.Fprintf(env.Stderr, "eval: %s\n", why)
			return evalContext{}, exitRefused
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
			return evalContext{}, exitRefused
		}
		subs[i].judge = jdg
	}
	return evalContext{
		suite:    s,
		split:    split,
		selected: selected,
		layers:   layers,
		subCLI:   subjectCLI,
		subs:     subs,
		pool:     pool,
		checking: checking,
		pathEnv:  pathEnv,
		guard:    guard,
		usable:   usable,
	}, exitOK
}

func preflightModels(ctx context.Context, env guardutil.Env, ec evalContext) int {
	distinctCLIs := []string{ec.subCLI}
	for _, se := range ec.subs {
		if !slices.Contains(distinctCLIs, se.judge.CLI) {
			distinctCLIs = append(distinctCLIs, se.judge.CLI)
		}
	}
	for _, c := range distinctCLIs {
		bin := guardutil.ResolveBinInDir(env.RepoRoot, c, ec.pathEnv)
		if bin == "" {
			continue
		}
		check, perr := guardutil.PreflightCLI(ctx, c, bin, ec.layers, env.Environ, ec.guard)
		if perr != nil {
			fmt.Fprintf(env.Stderr, "eval: preflight %s: %v\n", c, perr)
			return exitRefused
		}
		if why := guardutil.FormatRefusal("eval", check); why != "" {
			fmt.Fprintln(env.Stderr, why)
			return exitRefused
		}
	}
	return exitOK
}

func newRunner(env guardutil.Env, ec evalContext, workRoot string, parallel int) *eval.Runner {
	return &eval.Runner{
		RepoRoot:  env.RepoRoot,
		WorkRoot:  workRoot,
		Layers:    ec.layers,
		Settings:  guardutil.SettingsOf(ec.layers),
		JudgePool: ec.pool,
		Environ:   env.Environ,
		Parallel:  parallel,
		Usable:    ec.usable,
		Guard:     ec.guard,
		Stderr:    env.Stderr,
	}
}

func isGraded(o eval.TrialOutput) bool {
	return (o.Record.Status == "pass" || o.Record.Status == "fail") && o.Answer != ""
}

type lineResult struct {
	line string
	eof  bool
	err  error
}

// readLineNoAhead reads one line one byte at a time so stdin is never read ahead past the current prompt.
func readLineNoAhead(ctx context.Context, r io.Reader) (line string, eof, interrupted bool, err error) {
	ch := make(chan lineResult, 1)
	go func() {
		var buf [1]byte
		var out []byte
		for {
			n, rerr := r.Read(buf[:])
			if n > 0 {
				if buf[0] == '\n' {
					ch <- lineResult{line: string(out)}
					return
				}
				out = append(out, buf[0])
			}
			if rerr != nil {
				if errors.Is(rerr, io.EOF) {
					if len(out) > 0 {
						ch <- lineResult{line: string(out)}
					} else {
						ch <- lineResult{eof: true}
					}
					return
				}
				ch <- lineResult{err: rerr}
				return
			}
		}
	}()
	select {
	case <-ctx.Done():
		return "", false, true, nil
	case res := <-ch:
		return res.line, res.eof, false, res.err
	}
}

func failedItems(rec eval.TrialRecord) (ids []string, details []string) {
	for _, ch := range rec.Checks {
		if !ch.OK {
			ids = append(ids, ch.ID)
			details = append(details, ch.ID)
		}
	}
	for _, ja := range rec.Judge {
		if !ja.Pass {
			ids = append(ids, ja.ID)
			details = append(details, fmt.Sprintf("%s: %s", ja.ID, ja.Reason))
		}
	}
	return ids, details
}

func revisionEntriesEqual(a, b []eval.LockEntry) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func runCalibrate(ctx context.Context, env guardutil.Env, p parsedArgs) int {
	// C1: broken lock refuses first.
	s, err := eval.LoadSuite(ctx, env.RepoRoot, p.target, env.Environ)
	if err != nil {
		fmt.Fprintln(env.Stderr, err)
		return exitRefused
	}
	if !p.dryRun {
		if !env.IsTTY() {
			fmt.Fprintln(env.Stderr, "eval: calibrate needs the owner at a terminal: stdin is not a terminal")
			return exitRefused
		}
		for _, name := range boundcmd.AgentMarkers {
			if cli.EnvLookup(env.Environ, name) != "" {
				fmt.Fprintf(env.Stderr, "eval: calibrate needs the owner at a terminal: %s is set\n", name)
				return exitRefused
			}
		}
		for _, name := range boundcmd.AgentOwn {
			if cli.EnvLookup(env.Environ, name) != "" {
				fmt.Fprintf(env.Stderr, "eval: calibrate needs the owner at a terminal: %s is set\n", name)
				return exitRefused
			}
		}
		if err := cli.RefuseInMainCheckout(ctx, env.RepoRoot, env.Environ, "eval calibrate", p.target, ""); err != nil {
			fmt.Fprintln(env.Stderr, err)
			return exitRefused
		}
	}

	ec, code := prepareEvalContextWithSuite(ctx, env, p, s)
	if code != exitOK {
		return code
	}
	se := ec.subs[0]
	subID := guardutil.SpecID(se.spec)
	jdgID := guardutil.SpecID(se.judge)
	seed := p.seed
	if seed == "" {
		seed = randomSeed()
	}

	n := len(ec.selected)
	var trials int
	var worstCalls int
	var calPlan string
	if n < 10 {
		trials = (10 + n - 1) / n
		worstCalls = 2 * n * trials
		calPlan = fmt.Sprintf("eval: calibrate: %d trials of each case, 10 outputs shown, seed %s", trials, seed)
	} else {
		trials = 1
		worstCalls = 20
		calPlan = fmt.Sprintf("eval: calibrate: 1 trial of 10 of %d cases, 10 outputs shown, seed %s", n, seed)
	}

	rev, revErr := eval.WorkingTree(env.RepoRoot, s.Grader)
	graderSHA := graderDigest(env.RepoRoot, p.target)
	cal, calErr := eval.ReadCalibration(env.RepoRoot, p.target)

	if p.dryRun {
		fmt.Fprintf(env.Stdout, "eval: %s %s %d cases x %d trials on %s (judge %s, same-model=%s)\n",
			p.target, ec.split, n, trials, subID, jdgID, yesNo(se.judge.SameAsAuthor))
		fmt.Fprintf(env.Stdout, "eval: up to %d subject calls (max_tokens %d each) and %d judge calls (max_tokens %d each)\n",
			worstCalls, se.spec.MaxTokens, worstCalls, se.judge.MaxTokens)
		fmt.Fprintln(env.Stdout, calPlan)
		if revErr == nil {
			fmt.Fprintln(env.Stdout, eval.CalibrationLine(subID, cal, calErr, graderSHA, jdgID, rev))
		}
		return exitOK
	}

	if revErr != nil {
		fmt.Fprintln(env.Stderr, revErr)
		return exitRefused
	}
	workRoot, err := resolveWorkRoot(ctx, env, ec.checking)
	if err != nil {
		fmt.Fprintln(env.Stderr, err)
		return exitRefused
	}
	if code := preflightModels(ctx, env, ec); code != exitOK {
		return code
	}

	startGraderSHA := graderSHA
	startEntries := eval.RevisionEntries(rev)
	now := time.Now()
	stamp := now.Format("20060102-150405")
	date := now.Format("2006-01-02")

	var passOuts []eval.TrialOutput
	runner := newRunner(env, ec, workRoot, p.parallel)
	runner.Keep = func(o eval.TrialOutput) {
		passOuts = append(passOuts, o)
	}

	caseByID := make(map[string]eval.Case, len(ec.selected))
	for _, c := range ec.selected {
		caseByID[c.ID] = c
	}

	var kept []eval.TrialOutput
	totalTrials := 0

	if n < 10 {
		if _, rerr := runner.Measure(ctx, s, ec.selected, rev, se.spec, trials); rerr != nil {
			if errors.Is(rerr, eval.ErrRepositoryChanged) {
				fmt.Fprintln(env.Stderr, formatNothingWrittenTrip(rerr))
				return exitTripwire
			}
			fmt.Fprintln(env.Stderr, rerr)
			return exitRefused
		}
		totalTrials += len(passOuts)
		ungradedByCase := make(map[string]int)
		for _, o := range passOuts {
			if isGraded(o) {
				kept = append(kept, o)
			} else {
				ungradedByCase[o.Record.Case]++
			}
		}
		if len(kept) < 10 && len(ungradedByCase) > 0 {
			var rerunCases []eval.Case
			for _, c := range ec.selected {
				if ungradedByCase[c.ID] > 0 {
					rerunCases = append(rerunCases, c)
				}
			}
			passOuts = nil
			if _, rerr := runner.Measure(ctx, s, rerunCases, rev, se.spec, trials); rerr != nil {
				if errors.Is(rerr, eval.ErrRepositoryChanged) {
					fmt.Fprintln(env.Stderr, formatNothingWrittenTrip(rerr))
					return exitTripwire
				}
				fmt.Fprintln(env.Stderr, rerr)
				return exitRefused
			}
			totalTrials += len(passOuts)
			// Group second-pass graded outputs by case, sorted by trial.
			secondByCase := make(map[string][]eval.TrialOutput)
			for _, o := range passOuts {
				if isGraded(o) {
					secondByCase[o.Record.Case] = append(secondByCase[o.Record.Case], o)
				}
			}
			for cid := range secondByCase {
				sort.Slice(secondByCase[cid], func(i, j int) bool {
					return secondByCase[cid][i].Record.Trial < secondByCase[cid][j].Record.Trial
				})
			}
			// Find ungraded slots from the first pass per case in trial order.
			// Track which trials were already graded per case.
			gradedSlots := make(map[string]map[int]bool)
			for _, o := range kept {
				if gradedSlots[o.Record.Case] == nil {
					gradedSlots[o.Record.Case] = make(map[int]bool)
				}
				gradedSlots[o.Record.Case][o.Record.Trial] = true
			}
			for _, c := range rerunCases {
				var slots []int
				for t := 1; t <= trials; t++ {
					if !gradedSlots[c.ID][t] {
						slots = append(slots, t)
					}
				}
				outs := secondByCase[c.ID]
				for idx := 0; idx < len(slots) && idx < len(outs); idx++ {
					o := outs[idx]
					o.Record.Trial = slots[idx]
					kept = append(kept, o)
				}
			}
		}
	} else {
		ordered := append([]eval.Case(nil), ec.selected...)
		sort.Slice(ordered, func(i, j int) bool {
			return eval.CalibrationOrder(seed, ordered[i].ID, 1) < eval.CalibrationOrder(seed, ordered[j].ID, 1)
		})
		first := ordered[:10]
		if _, rerr := runner.Measure(ctx, s, first, rev, se.spec, 1); rerr != nil {
			if errors.Is(rerr, eval.ErrRepositoryChanged) {
				fmt.Fprintln(env.Stderr, formatNothingWrittenTrip(rerr))
				return exitTripwire
			}
			fmt.Fprintln(env.Stderr, rerr)
			return exitRefused
		}
		totalTrials += len(passOuts)
		gradedID := make(map[string]bool)
		for _, o := range passOuts {
			if isGraded(o) {
				kept = append(kept, o)
				gradedID[o.Record.Case] = true
			}
		}
		if len(kept) < 10 {
			u := 10 - len(kept)
			var second []eval.Case
			for _, c := range ordered[10:] {
				if len(second) >= u {
					break
				}
				second = append(second, c)
			}
			for _, c := range first {
				if len(second) >= u {
					break
				}
				if !gradedID[c.ID] {
					second = append(second, c)
				}
			}
			if len(second) > 0 {
				passOuts = nil
				if _, rerr := runner.Measure(ctx, s, second, rev, se.spec, 1); rerr != nil {
					if errors.Is(rerr, eval.ErrRepositoryChanged) {
						fmt.Fprintln(env.Stderr, formatNothingWrittenTrip(rerr))
						return exitTripwire
					}
					fmt.Fprintln(env.Stderr, rerr)
					return exitRefused
				}
				totalTrials += len(passOuts)
				for _, o := range passOuts {
					if isGraded(o) {
						kept = append(kept, o)
					}
				}
			}
		}
	}

	if len(kept) < 10 {
		fmt.Fprintf(env.Stderr, "eval: calibrate: %d of %d trials were graded, 10 are needed; nothing asked, nothing recorded\n", len(kept), totalTrials)
		return exitError
	}

	sort.Slice(kept, func(i, j int) bool {
		return eval.CalibrationOrder(seed, kept[i].Record.Case, kept[i].Record.Trial) <
			eval.CalibrationOrder(seed, kept[j].Record.Case, kept[j].Record.Trial)
	})
	shown := kept[:10]

	if calErr != nil {
		fmt.Fprintf(env.Stdout, "eval: this replaces a calibration record that does not parse (%s)\n", calErr)
	} else if cal != nil {
		fmt.Fprintf(env.Stdout, "eval: this replaces the calibration of %s (judge %s, split %s, %d/10)\n",
			cal.Date, cal.Judge, cal.Split, cal.Agreement())
	}

	// E10 fallback: wrap context with SIGINT for the answer loop only.
	loopCtx, stopSig := signal.NotifyContext(ctx, os.Interrupt)
	defer stopSig()

	rows := make([]eval.CalibrationRow, 0, 10)
	disDetails := make([][]string, 0, 10)
	for k, o := range shown {
		c := caseByID[o.Record.Case]
		fmt.Fprintf(env.Stdout, "--- output %d of 10: %s (%s) trial %d ---\n", k+1, c.ID, c.Kind, o.Record.Trial)
		fmt.Fprintf(env.Stdout, "## Task\n%s\n", c.Body)
		fmt.Fprintf(env.Stdout, "## Gold\n%s\n", strings.TrimRight(c.Gold, "\n"))
		fmt.Fprintln(env.Stdout, "## Questions")
		for _, q := range s.Grader.Questions {
			fmt.Fprintf(env.Stdout, "- %s: %s\n", q.ID, q.Text)
		}
		fmt.Fprintf(env.Stdout, "## Output\n%s\n", strings.TrimRight(o.Answer, "\n"))
		fmt.Fprintln(env.Stdout, "--- PASS or FAIL? [p/f, q quits]")

		var owner string
		for {
			raw, eof, interrupted, rerr := readLineNoAhead(loopCtx, env.Stdin)
			if interrupted {
				fmt.Fprintf(env.Stderr, "eval: calibrate interrupted after %d of 10 answers; nothing recorded\n", k)
				return exitInterrupt
			}
			if eof || rerr != nil {
				fmt.Fprintf(env.Stderr, "eval: calibrate stopped after %d of 10 answers; nothing recorded\n", k)
				return exitRefused
			}
			ans := strings.ToLower(strings.TrimSpace(raw))
			switch ans {
			case "p", "pass":
				owner = "PASS"
			case "f", "fail":
				owner = "FAIL"
			case "q", "quit":
				fmt.Fprintf(env.Stderr, "eval: calibrate stopped after %d of 10 answers; nothing recorded\n", k)
				return exitRefused
			default:
				fmt.Fprintln(env.Stderr, "eval: answer p or f (q quits)")
				continue
			}
			break
		}

		grader := "PASS"
		var fIDs, fDetails []string
		if o.Record.Status == "fail" {
			grader = "FAIL"
			fIDs, fDetails = failedItems(o.Record)
		}
		rows = append(rows, eval.CalibrationRow{
			N:      k + 1,
			Case:   c.ID,
			Trial:  o.Record.Trial,
			Owner:  owner,
			Grader: grader,
			Failed: fIDs,
		})
		disDetails = append(disDetails, fDetails)
	}

	record := eval.Calibration{
		Target:   p.target,
		Date:     date,
		Stamp:    stamp,
		Split:    ec.split,
		Seed:     seed,
		Subject:  subID,
		Judge:    jdgID,
		Grader:   startGraderSHA,
		Revision: startEntries,
		Rows:     rows,
	}
	agree := record.Agreement()
	fmt.Fprintf(env.Stdout, "eval: agreement %d/10 (%d%%)\n", agree, agree*10)
	for i, row := range rows {
		if row.Owner == row.Grader {
			continue
		}
		if row.Grader == "FAIL" && len(disDetails[i]) > 0 {
			fmt.Fprintf(env.Stdout, "eval: disagree %s trial %d: owner %s, grader %s (%s)\n",
				row.Case, row.Trial, row.Owner, row.Grader, strings.Join(disDetails[i], "; "))
		} else {
			fmt.Fprintf(env.Stdout, "eval: disagree %s trial %d: owner %s, grader %s\n",
				row.Case, row.Trial, row.Owner, row.Grader)
		}
	}

	// C4: re-verify grader.md, instructions revision and lock before writing.
	nowGraderSHA := graderDigest(env.RepoRoot, p.target)
	if nowGraderSHA != startGraderSHA {
		fmt.Fprintln(env.Stderr, "eval: grader.md changed during calibration; nothing recorded")
		return exitRefused
	}
	nowRev, err := eval.WorkingTree(env.RepoRoot, s.Grader)
	if err != nil || !revisionEntriesEqual(eval.RevisionEntries(nowRev), startEntries) {
		fmt.Fprintln(env.Stderr, "eval: instructions changed during calibration; nothing recorded")
		return exitRefused
	}
	nowFiles, err := eval.ReadSuiteFiles(env.RepoRoot, p.target)
	if err != nil {
		fmt.Fprintf(env.Stderr, "eval: suite changed during calibration; nothing recorded\n")
		return exitRefused
	}
	lockPath := filepath.Join(env.RepoRoot, "z-nile", "evals", p.target, "lock.sha256")
	lockBytes, err := os.ReadFile(lockPath)
	if err != nil {
		fmt.Fprintln(env.Stderr, "eval: lock.sha256 changed during calibration; nothing recorded")
		return exitRefused
	}
	nowLock, err := eval.ParseLock(string(lockBytes), "z-nile/evals/"+p.target+"/lock.sha256")
	if err != nil || eval.VerifyLock(nowLock, nowFiles) != nil {
		fmt.Fprintln(env.Stderr, "eval: lock.sha256 changed during calibration; nothing recorded")
		return exitRefused
	}

	recRel := eval.CalibrationPath(p.target)
	recFull := filepath.Join(env.RepoRoot, filepath.FromSlash(recRel))
	if err := fsx.ReplaceFile(recFull, []byte(record.Render()), 0o644); err != nil {
		fmt.Fprintf(env.Stderr, "eval: writing %s: %v\n", recRel, err)
		return exitRefused
	}
	fmt.Fprintf(env.Stdout, "eval: calibration recorded in %s\n", recRel)
	return exitOK
}

func runAblate(ctx context.Context, env guardutil.Env, p parsedArgs) int {
	// C13: check report folder for symlinks before any trial starts.
	if err := eval.CheckModeReportDir(env.RepoRoot, p.target, "ablate"); err != nil {
		fmt.Fprintln(env.Stderr, err)
		return exitRefused
	}
	ec, code := prepareEvalContext(ctx, env, p)
	if code != exitOK {
		return code
	}
	wt, err := eval.WorkingTree(env.RepoRoot, ec.suite.Grader)
	if err != nil {
		fmt.Fprintln(env.Stderr, err)
		return exitRefused
	}
	var (
		ablatedRev eval.Revision
		info       eval.AblateInfo
	)
	if p.ablate == "lessons" {
		rev, removed, werr := eval.WithoutLessons(wt, ec.suite.Grader)
		if werr != nil {
			fmt.Fprintln(env.Stderr, werr)
			return exitRefused
		}
		ablatedRev = rev
		info = eval.AblateInfo{What: "lessons", Paths: removed}
	} else {
		rev, filePath, serr := eval.RemoveSection(wt, p.ablate)
		if serr != nil {
			msg := serr.Error()
			if strings.HasPrefix(msg, "eval: no heading ") && !strings.Contains(msg, " of ") {
				msg += " of " + p.target
			}
			fmt.Fprintln(env.Stderr, msg)
			return exitRefused
		}
		ablatedRev = rev
		info = eval.AblateInfo{What: "section", Heading: strings.TrimRight(p.ablate, " \t"), Paths: []string{filePath}}
	}

	graderSHA := graderDigest(env.RepoRoot, p.target)
	cal, calErr := eval.ReadCalibration(env.RepoRoot, p.target)
	var calLines []string
	for _, se := range ec.subs {
		subID := guardutil.SpecID(se.spec)
		jdgID := guardutil.SpecID(se.judge)
		calls := 2 * len(ec.selected) * p.trials
		fmt.Fprintf(env.Stdout, "eval: %s %s %d cases x %d trials on %s (judge %s, same-model=%s)\n",
			p.target, ec.split, len(ec.selected), p.trials, subID, jdgID, yesNo(se.judge.SameAsAuthor))
		fmt.Fprintf(env.Stdout, "eval: up to %d subject calls (max_tokens %d each) and %d judge calls (max_tokens %d each)\n",
			calls, se.spec.MaxTokens, calls, se.judge.MaxTokens)
		calLines = append(calLines, eval.CalibrationLine(subID, cal, calErr, graderSHA, jdgID, wt))
	}
	if info.What == "lessons" {
		fmt.Fprintf(env.Stdout, "eval: ablate lessons: %s\n", strings.Join(info.Paths, " "))
	} else {
		fmt.Fprintf(env.Stdout, "eval: ablate section: %s\n", info.Paths[0])
	}

	var historyWins []eval.HistoryWin
	removedSet := make(map[string]bool, len(info.Paths))
	var removedPrefixes []string
	for _, rp := range info.Paths {
		if strings.HasSuffix(rp, "/") {
			removedPrefixes = append(removedPrefixes, rp)
		} else {
			removedSet[rp] = true
		}
	}
	for _, c := range ec.selected {
		diffOut, _, dcode, derr := cli.GitRun(ctx, env.RepoRoot, env.Environ, "diff", "--name-only", c.Base, c.Head)
		if derr != nil || dcode != 0 {
			continue
		}
		for _, line := range strings.Split(diffOut, "\n") {
			changedPath := strings.TrimSpace(line)
			if changedPath == "" {
				continue
			}
			hit := removedSet[changedPath]
			if !hit {
				for _, pref := range removedPrefixes {
					if strings.HasPrefix(changedPath, pref) {
						hit = true
						break
					}
				}
			}
			if hit {
				historyWins = append(historyWins, eval.HistoryWin{Case: c.ID, Path: changedPath})
				fmt.Fprintf(env.Stdout, "eval: %s: its change edits %s, so its trials keep history's text there\n", c.ID, changedPath)
			}
		}
	}

	if p.dryRun {
		for _, l := range calLines {
			fmt.Fprintln(env.Stdout, l)
		}
		return exitOK
	}

	workRoot, err := resolveWorkRoot(ctx, env, ec.checking)
	if err != nil {
		fmt.Fprintln(env.Stderr, err)
		return exitRefused
	}
	if code := preflightModels(ctx, env, ec); code != exitOK {
		return code
	}

	now := time.Now()
	stamp := now.Format("20060102-150405")
	date := now.Format("2006-01-02")
	runner := newRunner(env, ec, workRoot, p.parallel)

	var models []eval.AblateModel
	hasErr := false
	for _, se := range ec.subs {
		baseM, berr := runner.Measure(ctx, ec.suite, ec.selected, wt, se.spec, p.trials)
		if berr != nil {
			if errors.Is(berr, eval.ErrRepositoryChanged) {
				fmt.Fprintln(env.Stderr, formatNothingWrittenTrip(berr))
				return exitTripwire
			}
			fmt.Fprintln(env.Stderr, berr)
			return exitRefused
		}
		ablM, aerr := runner.Measure(ctx, ec.suite, ec.selected, ablatedRev, se.spec, p.trials)
		if aerr != nil {
			if errors.Is(aerr, eval.ErrRepositoryChanged) {
				fmt.Fprintln(env.Stderr, formatNothingWrittenTrip(aerr))
				return exitTripwire
			}
			fmt.Fprintln(env.Stderr, aerr)
			return exitRefused
		}
		baseSum := eval.SummarizeSide(baseM)
		ablSum := eval.SummarizeSide(ablM)
		if baseSum.Errors > 0 || ablSum.Errors > 0 {
			hasErr = true
		}
		models = append(models, eval.AblateModel{
			Model:     guardutil.SpecID(se.spec),
			Judge:     guardutil.SpecID(se.judge),
			SameModel: se.judge.SameAsAuthor,
			Scanned: struct {
				Subject bool `json:"subject"`
				Judge   bool `json:"judge"`
			}{
				Subject: eval.RuntimeScanned(se.spec.Runtime),
				Judge:   eval.RuntimeScanned(se.judge.Runtime),
			},
			Baseline: baseSum,
			Ablated:  ablSum,
		})
	}

	exitCode := exitOK
	if hasErr {
		exitCode = exitError
	}
	rep := eval.AblateReport{
		Schema:           eval.AblateReportSchema,
		Target:           p.target,
		Split:            ec.split,
		Stamp:            stamp,
		Date:             date,
		Trials:           p.trials,
		CaseFilter:       p.caseGlob,
		Ablate:           info,
		HistoryWins:      historyWins,
		Models:           models,
		Exit:             exitCode,
		CalibrationLines: calLines,
	}
	runDir, err := eval.WriteAblateReport(env.RepoRoot, rep)
	if err != nil {
		fmt.Fprintln(env.Stderr, err)
		return exitRefused
	}
	fmt.Fprintln(env.Stdout, "## Ablation")
	fmt.Fprint(env.Stdout, rep.TSV())
	for _, l := range calLines {
		fmt.Fprintln(env.Stdout, l)
	}
	fmt.Fprintf(env.Stdout, "eval: report %s\n", filepath.Join(runDir, "report.md"))
	return exitCode
}

func resolveCommitRef(ctx context.Context, env guardutil.Env, ref string) (string, error) {
	out, _, code, err := cli.GitRun(ctx, env.RepoRoot, env.Environ, "rev-parse", "--verify", "--quiet", ref+"^{commit}")
	if err != nil || code != 0 {
		return "", fmt.Errorf("eval: --ab: %s is not a commit", ref)
	}
	return strings.TrimSpace(out), nil
}

func checkRevisionHasInstructions(rev eval.Revision, ref, target string, g eval.Grader) error {
	for _, raw := range g.Instructions {
		cleaned := path.Clean(raw)
		found := false
		if _, ok := rev[cleaned]; ok {
			found = true
		} else {
			prefix := strings.TrimSuffix(cleaned, "/") + "/"
			for p := range rev {
				if strings.HasPrefix(p, prefix) {
					found = true
					break
				}
			}
		}
		if !found {
			return fmt.Errorf("eval: --ab: %s has no %s (an instructions path of %s)", ref, raw, target)
		}
	}
	return nil
}

func runAB(ctx context.Context, env guardutil.Env, p parsedArgs) int {
	// C13: check report folder for symlinks before any trial starts.
	if err := eval.CheckModeReportDir(env.RepoRoot, p.target, "ab"); err != nil {
		fmt.Fprintln(env.Stderr, err)
		return exitRefused
	}
	ec, code := prepareEvalContext(ctx, env, p)
	if code != exitOK {
		return code
	}
	commitA, err := resolveCommitRef(ctx, env, p.abRefA)
	if err != nil {
		fmt.Fprintln(env.Stderr, err)
		return exitRefused
	}
	commitB, err := resolveCommitRef(ctx, env, p.abRefB)
	if err != nil {
		fmt.Fprintln(env.Stderr, err)
		return exitRefused
	}
	revA, err := eval.RevisionAt(ctx, env.RepoRoot, commitA, ec.suite.Grader)
	if err != nil {
		fmt.Fprintln(env.Stderr, err)
		return exitRefused
	}
	if err := checkRevisionHasInstructions(revA, p.abRefA, p.target, ec.suite.Grader); err != nil {
		fmt.Fprintln(env.Stderr, err)
		return exitRefused
	}
	revB, err := eval.RevisionAt(ctx, env.RepoRoot, commitB, ec.suite.Grader)
	if err != nil {
		fmt.Fprintln(env.Stderr, err)
		return exitRefused
	}
	if err := checkRevisionHasInstructions(revB, p.abRefB, p.target, ec.suite.Grader); err != nil {
		fmt.Fprintln(env.Stderr, err)
		return exitRefused
	}

	seed := p.seed
	if seed == "" {
		seed = randomSeed()
	}

	wt, wtErr := eval.WorkingTree(env.RepoRoot, ec.suite.Grader)
	graderSHA := graderDigest(env.RepoRoot, p.target)
	cal, calErr := eval.ReadCalibration(env.RepoRoot, p.target)
	var calLines []string
	for _, se := range ec.subs {
		subID := guardutil.SpecID(se.spec)
		jdgID := guardutil.SpecID(se.judge)
		subCalls := 2 * len(ec.selected) * p.trials
		jdgCalls := 3 * len(ec.selected) * p.trials
		fmt.Fprintf(env.Stdout, "eval: %s %s %d cases x %d trials on %s (judge %s, same-model=%s)\n",
			p.target, ec.split, len(ec.selected), p.trials, subID, jdgID, yesNo(se.judge.SameAsAuthor))
		fmt.Fprintf(env.Stdout, "eval: up to %d subject calls (max_tokens %d each) and %d judge calls (max_tokens %d each)\n",
			subCalls, se.spec.MaxTokens, jdgCalls, se.judge.MaxTokens)
		if wtErr == nil {
			calLines = append(calLines, eval.CalibrationLine(subID, cal, calErr, graderSHA, jdgID, wt))
		}
	}
	fmt.Fprintf(env.Stdout, "eval: ab: %s (%s) vs %s (%s), seed %s\n", p.abRefA, commitA[:12], p.abRefB, commitB[:12], seed)
	if revisionEntriesEqual(eval.RevisionEntries(revA), eval.RevisionEntries(revB)) {
		fmt.Fprintf(env.Stdout, "eval: --ab: %s and %s give the same instructions\n", p.abRefA, p.abRefB)
	}

	if p.dryRun {
		for _, l := range calLines {
			fmt.Fprintln(env.Stdout, l)
		}
		return exitOK
	}

	workRoot, err := resolveWorkRoot(ctx, env, ec.checking)
	if err != nil {
		fmt.Fprintln(env.Stderr, err)
		return exitRefused
	}
	if code := preflightModels(ctx, env, ec); code != exitOK {
		return code
	}

	now := time.Now()
	stamp := now.Format("20060102-150405")
	date := now.Format("2006-01-02")
	runner := newRunner(env, ec, workRoot, p.parallel)

	var models []eval.ABModel
	var allPairs []eval.ABPairJSON
	hasErr := false

	for _, se := range ec.subs {
		subID := guardutil.SpecID(se.spec)
		type outKey struct {
			id    string
			trial int
		}
		outsA := make(map[outKey]eval.TrialOutput)
		outsB := make(map[outKey]eval.TrialOutput)

		runner.Keep = func(o eval.TrialOutput) {
			outsA[outKey{o.Record.Case, o.Record.Trial}] = o
		}
		mA, aerr := runner.Measure(ctx, ec.suite, ec.selected, revA, se.spec, p.trials)
		if aerr != nil {
			if errors.Is(aerr, eval.ErrRepositoryChanged) {
				fmt.Fprintln(env.Stderr, formatNothingWrittenTrip(aerr))
				return exitTripwire
			}
			fmt.Fprintln(env.Stderr, aerr)
			return exitRefused
		}

		runner.Keep = func(o eval.TrialOutput) {
			outsB[outKey{o.Record.Case, o.Record.Trial}] = o
		}
		mB, berr := runner.Measure(ctx, ec.suite, ec.selected, revB, se.spec, p.trials)
		if berr != nil {
			if errors.Is(berr, eval.ErrRepositoryChanged) {
				fmt.Fprintln(env.Stderr, formatNothingWrittenTrip(berr))
				return exitTripwire
			}
			fmt.Fprintln(env.Stderr, berr)
			return exitRefused
		}
		runner.Keep = nil

		pairs := make([]eval.PairInput, 0, len(ec.selected)*p.trials)
		for _, c := range ec.selected {
			for t := 1; t <= p.trials; t++ {
				k := outKey{c.ID, t}
				pairs = append(pairs, eval.PairInput{
					Case:  c,
					Trial: t,
					A:     outsA[k],
					B:     outsB[k],
				})
			}
		}
		recs, perr := runner.JudgePairs(ctx, ec.suite, pairs, se.judge, seed)
		if perr != nil {
			if errors.Is(perr, eval.ErrRepositoryChanged) {
				fmt.Fprintln(env.Stderr, formatNothingWrittenTrip(perr))
				return exitTripwire
			}
			fmt.Fprintln(env.Stderr, perr)
			return exitRefused
		}
		wins, losses, ties, notJudged := eval.TallyPairs(recs)
		pairTok := 0
		pairWall := 0.0
		for _, pr := range recs {
			pairTok += pr.Tokens
			pairWall += pr.Wall
			allPairs = append(allPairs, eval.ABPairJSON{
				Model:  subID,
				Case:   pr.Case,
				Trial:  pr.Trial,
				First:  pr.First,
				Winner: pr.Winner,
				Reason: pr.Reason,
				Status: pr.Status,
				Error:  pr.Error,
			})
		}
		sumA := eval.SummarizeSide(mA)
		sumB := eval.SummarizeSide(mB)
		if sumA.Errors > 0 || sumB.Errors > 0 || notJudged > 0 {
			hasErr = true
		}
		models = append(models, eval.ABModel{
			Model:     subID,
			Judge:     guardutil.SpecID(se.judge),
			SameModel: se.judge.SameAsAuthor,
			Scanned: struct {
				Subject bool `json:"subject"`
				Judge   bool `json:"judge"`
			}{
				Subject: eval.RuntimeScanned(se.spec.Runtime),
				Judge:   eval.RuntimeScanned(se.judge.Runtime),
			},
			A:               sumA,
			B:               sumB,
			Pairs:           len(recs),
			Wins:            wins,
			Losses:          losses,
			Ties:            ties,
			NotJudged:       notJudged,
			PairTokens:      pairTok,
			PairWallSeconds: pairWall,
		})
	}

	exitCode := exitOK
	if hasErr {
		exitCode = exitError
	}
	rep := eval.ABReport{
		Schema:           eval.ABReportSchema,
		Target:           p.target,
		Split:            ec.split,
		Stamp:            stamp,
		Date:             date,
		Trials:           p.trials,
		CaseFilter:       p.caseGlob,
		Seed:             seed,
		A:                eval.ABRef{Ref: p.abRefA, Commit: commitA},
		B:                eval.ABRef{Ref: p.abRefB, Commit: commitB},
		Models:           models,
		Pairs:            allPairs,
		Exit:             exitCode,
		CalibrationLines: calLines,
	}
	runDir, err := eval.WriteABReport(env.RepoRoot, rep)
	if err != nil {
		fmt.Fprintln(env.Stderr, err)
		return exitRefused
	}
	fmt.Fprintln(env.Stdout, "## A/B")
	fmt.Fprint(env.Stdout, rep.TSV())
	for _, l := range calLines {
		fmt.Fprintln(env.Stdout, l)
	}
	fmt.Fprintf(env.Stdout, "eval: report %s\n", filepath.Join(runDir, "report.md"))
	return exitCode
}
