package eval

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/eval"
	"znile/internal/modelstep"
)

func formatPercentBP(bp int) string {
	whole := bp / 100
	frac := bp % 100
	if frac == 0 {
		return fmt.Sprintf("%d", whole)
	}
	if frac%10 == 0 {
		return fmt.Sprintf("%d.%d", whole, frac/10)
	}
	return fmt.Sprintf("%d.%02d", whole, frac)
}

func resolveGitBin(environ []string) string {
	pathEnv := cli.EnvLookup(environ, "PATH")
	if pathEnv != "" {
		for _, dir := range filepath.SplitList(pathEnv) {
			if dir == "" {
				continue
			}
			cand := filepath.Join(dir, "git")
			if fi, err := os.Stat(cand); err == nil && !fi.IsDir() {
				return cand
			}
		}
	}
	return "git"
}

func gitRawOutput(ctx context.Context, dir string, environ []string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, resolveGitBin(environ), args...)
	cmd.Dir = dir
	cmd.Env = environ
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("git %s: %s", strings.Join(args, " "), msg)
	}
	return stdout.Bytes(), nil
}

func walkDiskFiles(root, rel string) (map[string]struct{}, error) {
	out := make(map[string]struct{})
	abs := filepath.Join(root, filepath.FromSlash(rel))
	fi, err := os.Lstat(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return out, nil
		}
		return nil, err
	}
	if !fi.IsDir() {
		out[filepath.ToSlash(rel)] = struct{}{}
		return out, nil
	}
	err = filepath.WalkDir(abs, func(p string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if d.IsDir() {
			return nil
		}
		r, rerr := filepath.Rel(root, p)
		if rerr != nil {
			return rerr
		}
		out[filepath.ToSlash(r)] = struct{}{}
		return nil
	})
	return out, err
}

func lsTreeBlobs(ctx context.Context, root string, environ []string, start, rel string) (map[string]string, error) {
	raw, err := gitRawOutput(ctx, root, environ, "ls-tree", "-r", "-z", start, "--", rel)
	if err != nil {
		return nil, err
	}
	blobs := make(map[string]string)
	for _, rec := range bytes.Split(raw, []byte{0}) {
		if len(rec) == 0 {
			continue
		}
		meta, p, ok := strings.Cut(string(rec), "\t")
		if !ok {
			continue
		}
		fields := strings.Fields(meta)
		if len(fields) >= 3 && fields[1] == "blob" {
			blobs[p] = fields[2]
		}
	}
	return blobs, nil
}

func checkCleanAgainstHead(ctx context.Context, root string, environ []string, start string, target string, g eval.Grader) error {
	pathsToCheck := make([]string, 0, len(g.Instructions)+1)
	pathsToCheck = append(pathsToCheck, "z-nile/evals/"+target)
	pathsToCheck = append(pathsToCheck, g.Instructions...)

	type diffEntry struct {
		path   string
		filter bool
	}
	diffs := make(map[string]diffEntry)

	for _, rel := range pathsToCheck {
		cleanRel := filepath.ToSlash(filepath.Clean(rel))
		headBlobs, err := lsTreeBlobs(ctx, root, environ, start, cleanRel)
		if err != nil {
			return fmt.Errorf("eval: optimize: checking %s against HEAD: %w", cleanRel, err)
		}
		diskFiles, err := walkDiskFiles(root, cleanRel)
		if err != nil {
			return fmt.Errorf("eval: optimize: scanning %s: %w", cleanRel, err)
		}
		all := make(map[string]bool, len(headBlobs)+len(diskFiles))
		for p := range headBlobs {
			all[p] = true
		}
		for p := range diskFiles {
			all[p] = true
		}
		for p := range all {
			_, inHead := headBlobs[p]
			_, onDisk := diskFiles[p]
			if inHead != onDisk {
				diffs[p] = diffEntry{path: p}
			}
		}
		var batchSpecs []string
		var checkPaths []string
		for p := range all {
			_, inHead := headBlobs[p]
			_, onDisk := diskFiles[p]
			if inHead && onDisk {
				checkPaths = append(checkPaths, p)
				batchSpecs = append(batchSpecs, start+":"+p)
			}
		}
		sort.Strings(checkPaths)
		batchBlobs, herr := guardutil.BatchBlobs(ctx, root, environ, batchSpecs)
		if herr != nil {
			return fmt.Errorf("eval: optimize: reading HEAD blobs for %s: %w", cleanRel, herr)
		}
		for _, p := range checkPaths {
			blobHash := headBlobs[p]
			abs := filepath.Join(root, filepath.FromSlash(p))
			fi, lerr := os.Lstat(abs)
			if lerr != nil || fi.Mode()&os.ModeSymlink != 0 || !fi.Mode().IsRegular() {
				diffs[p] = diffEntry{path: p}
				continue
			}
			diskBytes, rerr := os.ReadFile(abs)
			if rerr != nil {
				return fmt.Errorf("eval: optimize: reading %s: %w", p, rerr)
			}
			headStr, ok := batchBlobs[start+":"+p]
			if !ok {
				return fmt.Errorf("eval: optimize: reading HEAD:%s: blob missing", p)
			}
			if !bytes.Equal(diskBytes, []byte(headStr)) {
				byFilter := false
				if hOut, hoErr := gitRawOutput(ctx, root, environ, "hash-object", "--path="+p, abs); hoErr == nil {
					if strings.TrimSpace(string(hOut)) == blobHash {
						byFilter = true
					}
				}
				diffs[p] = diffEntry{path: p, filter: byFilter}
			}
		}
	}
	if len(diffs) == 0 {
		return nil
	}
	keys := make([]string, 0, len(diffs))
	for k := range diffs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	first := diffs[keys[0]]
	msg := fmt.Sprintf("eval: optimize: %s differs from HEAD; commit or remove it first", first.path)
	if first.filter {
		msg += " (only by a filter or line-ending conversion of this checkout)"
	}
	return fmt.Errorf("%s", msg)
}

func runOptimize(ctx context.Context, env guardutil.Env, p parsedArgs) int {
	// O2 refusals before any CLI starts or anything is written.
	s, err := eval.LoadSuite(ctx, env.RepoRoot, p.target, env.Environ)
	if err != nil {
		fmt.Fprintln(env.Stderr, err)
		return exitRefused
	}
	if s.Grader.Kind != "skill" {
		fmt.Fprintf(env.Stderr, "eval: optimize: %s is a %s suite; optimize edits a skill's SKILL.md\n", p.target, s.Grader.Kind)
		return exitRefused
	}
	folder, skillRel, err := eval.SkillFolderOf(s.Grader)
	if err != nil {
		fmt.Fprintln(env.Stderr, err)
		return exitRefused
	}
	skillFull := filepath.Join(env.RepoRoot, filepath.FromSlash(skillRel))
	if fi, lerr := os.Lstat(skillFull); lerr != nil || fi.Mode()&os.ModeSymlink != 0 || !fi.Mode().IsRegular() {
		fmt.Fprintf(env.Stderr, "eval: optimize: the grader's first instructions path %s is neither a skill folder nor its SKILL.md\n", s.Grader.Instructions[0])
		return exitRefused
	}
	_ = folder
	if s.Grader.CostMargin == nil {
		fmt.Fprintf(env.Stderr, "eval: optimize: z-nile/evals/%s/grader.md sets no optimize_cost_margin; whoever relocks the suite sets it\n", p.target)
		return exitRefused
	}
	if err := cli.RefuseInMainCheckout(ctx, env.RepoRoot, env.Environ, "eval optimize", p.target, ""); err != nil {
		fmt.Fprintln(env.Stderr, err)
		return exitRefused
	}
	if cli.EnvLookup(env.Environ, "ZN_DISPATCH") != "" {
		fmt.Fprintln(env.Stderr, "eval: optimize is never run unattended (ZN_DISPATCH is set)")
		return exitRefused
	}

	headOut, _, hcode, herr := cli.GitRun(ctx, env.RepoRoot, env.Environ, "rev-parse", "HEAD")
	if herr != nil || hcode != 0 {
		fmt.Fprintf(env.Stderr, "eval: optimize: reading HEAD: %v\n", herr)
		return exitRefused
	}
	startCommit := strings.TrimSpace(headOut)
	if err := checkCleanAgainstHead(ctx, env.RepoRoot, env.Environ, startCommit, p.target, s.Grader); err != nil {
		fmt.Fprintln(env.Stderr, err)
		return exitRefused
	}

	// Refuse symlinked cache/evals/<target> before resolving or printing dry-run.
	if err := eval.CheckModeReportDir(env.RepoRoot, p.target, ""); err != nil {
		fmt.Fprintln(env.Stderr, err)
		return exitRefused
	}

	ec, code := prepareEvalContextWithSuite(ctx, env, p, s)
	if code != exitOK {
		return code
	}

	propCLI := p.proposerCLI
	if propCLI == "" {
		propCLI = ec.subCLI
	}
	var propPtr *guardutil.Spec
	var propWhy string
	propLevel := "risky"
	if p.proposer != "" {
		propLevel = p.proposer
		propPtr, propWhy, err = guardutil.ResolveActivityAlias(ec.layers, propCLI, "design", p.proposer)
	} else {
		propPtr, propWhy, err = guardutil.ResolveActivityErr(ec.layers, propCLI, "design", "risky", "", "")
	}
	if err != nil {
		fmt.Fprintf(env.Stderr, "eval: optimize: %v\n", err)
		return exitRefused
	}
	if propPtr == nil {
		if propWhy == "" {
			propWhy = fmt.Sprintf("design/%s did not resolve on %s", propLevel, propCLI)
		}
		fmt.Fprintf(env.Stderr, "eval: optimize: %s\n", propWhy)
		return exitRefused
	}
	propSpec := *propPtr
	adapter, aerr := modelstep.Get(propSpec.Runtime)
	if aerr != nil || !adapter.FilesOnly {
		fmt.Fprintf(env.Stderr, "eval: optimize: the proposer's CLI %s (%s) cannot confine its tools to its folder; optimize runs its proposer on a CLI that can (--proposer-cli claude)\n", propCLI, propSpec.Runtime)
		return exitRefused
	}
	if !p.dryRun {
		propBin := guardutil.ResolveBinInDir(env.RepoRoot, propCLI, ec.pathEnv)
		if propBin == "" {
			fmt.Fprintf(env.Stderr, "eval: %s is not installed\n", propCLI)
			return exitRefused
		}
		if why := ec.guard(propBin); why != "" {
			fmt.Fprintf(env.Stderr, "eval: %s\n", why)
			return exitRefused
		}
	}

	se := ec.subs[0]
	marginBP := *s.Grader.CostMargin
	subID := guardutil.SpecID(se.spec)
	jdgID := guardutil.SpecID(se.judge)
	propID := guardutil.SpecID(propSpec)

	wt, revErr := eval.WorkingTree(env.RepoRoot, s.Grader)
	graderSHA := graderDigest(env.RepoRoot, p.target)
	cal, calErr := eval.ReadCalibration(env.RepoRoot, p.target)

	if p.dryRun {
		subjectCalls := (p.maxIters+1)*len(s.Cases)*p.trials + 2*len(s.Holdout)*p.trials
		fmt.Fprintf(env.Stdout, "eval: optimize %s: %s, %d tuning and %d holdout cases, %d trials, cost margin %s%%\n",
			p.target, skillRel, len(s.Cases), len(s.Holdout), p.trials, formatPercentBP(marginBP))
		fmt.Fprintf(env.Stdout, "eval: optimize: up to %d iterations: %d subject calls (max_tokens %d each), as many judge calls (max_tokens %d each) and %d proposer calls (max_tokens %d each, and never more than the cap leaves); cost cap %d tokens\n",
			p.maxIters, subjectCalls, se.spec.MaxTokens, se.judge.MaxTokens, p.maxIters, propSpec.MaxTokens, p.maxCost)
		fmt.Fprintf(env.Stdout, "eval: optimize: proposer %s (design/%s) on %s\n", propID, propLevel, propCLI)
		if revErr == nil {
			fmt.Fprintln(env.Stdout, eval.CalibrationLine(subID, cal, calErr, graderSHA, jdgID, wt))
		}
		return exitOK
	}

	if revErr != nil {
		fmt.Fprintln(env.Stderr, revErr)
		return exitRefused
	}

	now := time.Now()
	stamp := now.Format("20060102-150405")
	date := now.Format("2006-01-02")

	// Check lock/log symlinks (read-only) before work root and preflight so refusals write nothing (AC2).
	if _, _, err := eval.CheckOptimizeDirs(env.RepoRoot, p.target, date); err != nil {
		fmt.Fprintln(env.Stderr, err)
		return exitRefused
	}

	workRoot, err := resolveWorkRoot(ctx, env, ec.checking)
	if err != nil {
		fmt.Fprintln(env.Stderr, err)
		return exitRefused
	}
	// Preflight subject, judge, and proposer CLIs.
	distinctCLIs := []string{ec.subCLI}
	for _, x := range ec.subs {
		if !slices.Contains(distinctCLIs, x.judge.CLI) {
			distinctCLIs = append(distinctCLIs, x.judge.CLI)
		}
	}
	if !slices.Contains(distinctCLIs, propCLI) {
		distinctCLIs = append(distinctCLIs, propCLI)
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

	// Acquire exclusive lock and open log only after all exit-3 checks pass.
	lockFile, logFile, logPath, _, err := eval.OpenOptimizeFiles(env.RepoRoot, p.target, date)
	if err != nil {
		fmt.Fprintln(env.Stderr, err)
		return exitRefused
	}
	defer func() {
		_ = logFile.Close()
		_ = lockFile.Close()
	}()

	// Print calibration line on stdout at start (O22).
	fmt.Fprintln(env.Stdout, eval.CalibrationLine(subID, cal, calErr, graderSHA, jdgID, wt))

	// E10 fallback: wrap context with SIGINT so Ctrl-C cancels cleanly with exit 130.
	runCtx, stopSig := signal.NotifyContext(ctx, os.Interrupt)
	defer stopSig()

	runner := newRunner(env, ec, workRoot, p.parallel)
	res, err := runner.Optimize(runCtx, s, eval.OptimizeRequest{
		Subject:       se.spec,
		Proposer:      propSpec,
		ProposerLevel: propLevel,
		MaxIters:      p.maxIters,
		MaxCost:       p.maxCost,
		Trials:        p.trials,
		Start:         startCommit,
		Stamp:         stamp,
		Date:          date,
		Log:           logFile,
		Stdout:        env.Stdout,
	})
	if err != nil {
		fmt.Fprintln(env.Stderr, err)
		return exitRefused
	}

	if res.Exit == exitInterrupt {
		fmt.Fprintf(env.Stderr, "eval: optimize: interrupted; no branch; log %s\n", logPath)
		return exitInterrupt
	}
	if strings.HasPrefix(res.Result, "the offer failed: ") {
		reason := strings.TrimSuffix(strings.TrimPrefix(res.Result, "the offer failed: "), "; no branch")
		fmt.Fprintf(env.Stderr, "eval: optimize: the branch could not be offered: %s; the kept edits' diffs are in the log %s\n", reason, logPath)
		return res.Exit
	}
	if res.Exit == 6 {
		fmt.Fprintf(env.Stderr, "eval: optimize: %s; the kept edits' diffs are in the log %s\n", res.Stop, logPath)
		return res.Exit
	}

	fmt.Fprintf(env.Stdout, "eval: optimize: %s\n", res.Stop)
	if res.Branch != "" {
		commitWord := "commit"
		if len(res.Kept) > 1 {
			commitWord = "commits"
		}
		short := startCommit
		if len(short) > 12 {
			short = short[:12]
		}
		fmt.Fprintf(env.Stdout, "eval: optimize: branch %s offered: %d %s on %s, each changing only %s\n",
			res.Branch, len(res.Kept), commitWord, short, skillRel)
		fmt.Fprintf(env.Stdout, "eval: optimize: to read it: git log -p %s..%s\n", short, res.Branch)
		fmt.Fprintf(env.Stdout, "eval: optimize: to propose it: push it and open a pull request yourself (git push origin %s); the loop never pushes\n", res.Branch)
		fmt.Fprintf(env.Stdout, "eval: optimize: to drop it: git branch -D %s\n", res.Branch)
	} else {
		fmt.Fprintf(env.Stdout, "eval: optimize: %s\n", res.Result)
	}
	if res.Spent > p.maxCost {
		fmt.Fprintf(env.Stdout, "eval: optimize: spent %d of %d tokens, over by %d\n", res.Spent, p.maxCost, res.Spent-p.maxCost)
	} else {
		fmt.Fprintf(env.Stdout, "eval: optimize: spent %d of %d tokens\n", res.Spent, p.maxCost)
	}
	fmt.Fprintf(env.Stdout, "eval: optimize: log %s\n", logPath)
	return res.Exit
}
