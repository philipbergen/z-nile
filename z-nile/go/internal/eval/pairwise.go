package eval

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"znile/internal/cmd/guardutil"
	"znile/internal/fsx"
	"znile/internal/modelstep"
)

// ABReportSchema is the schema identifier written into pairwise report.json files.
const ABReportSchema = "zn-eval-ab/1"

var pairLineRe = regexp.MustCompile(`^Better: (1|2|tie) \| (.+)$`)

// PairInput is one pair: a case, a trial number and both sides' outputs.
type PairInput struct {
	Case  Case
	Trial int
	A, B  TrialOutput
}

// PairRecord is one pair's verdict, from side a's point of view.
type PairRecord struct {
	Case                  string
	Trial                 int
	First, Winner, Reason string // First "a"|"b"; Winner "a"|"b"|"tie"|"" (not judged)
	Status, Error         string // "ok"|"error"
	Tokens                int
	Wall                  float64
}

// PairOrder says whether side a is shown first: the first byte of SHA-256("<seed>\n<case>\n<trial>") is even.
func PairOrder(seed, caseID string, trial int) bool {
	sum := sha256.Sum256([]byte(seed + "\n" + caseID + "\n" + strconv.Itoa(trial)))
	return sum[0]%2 == 0
}

// PairPrompt is the blind pairwise judge's prompt; its first line is "# zn eval: pairwise judge".
func PairPrompt(g Grader, c Case, first, second string, changed []string, diff string) string {
	var b strings.Builder
	b.WriteString("# zn eval: pairwise judge\n\n")
	b.WriteString("Compare the two outputs below against the task, gold reference, and criteria. Pick the better output, or a tie if they are equal in quality.\n\n")
	b.WriteString("## Task\n")
	b.WriteString(c.Body)
	b.WriteString("\n\n## Gold\n")
	b.WriteString(c.Gold)
	b.WriteString("\n\n## Criteria\n")
	for _, q := range g.Questions {
		fmt.Fprintf(&b, "- %s: %s\n", q.ID, q.Text)
	}
	b.WriteString("\n## Changed files\n")
	if len(changed) == 0 {
		b.WriteString("(none)\n")
	} else {
		for _, f := range changed {
			fmt.Fprintf(&b, "- %s\n", f)
		}
	}
	b.WriteString("\n## Diff excerpt (full diff.patch is in this directory)\n")
	if len(diff) > maxJudgeDiffBytes {
		b.WriteString(diff[:maxJudgeDiffBytes])
		fmt.Fprintf(&b, "\n... (diff truncated at %d bytes; see diff.patch)\n", maxJudgeDiffBytes)
	} else {
		b.WriteString(diff)
	}
	b.WriteString("\n\n## Output 1\n")
	if len(first) > maxJudgeAnswerBytes {
		b.WriteString(first[:maxJudgeAnswerBytes])
		fmt.Fprintf(&b, "\n... (output truncated at %d bytes)\n", maxJudgeAnswerBytes)
	} else {
		b.WriteString(first)
	}
	b.WriteString("\n\n## Output 2\n")
	if len(second) > maxJudgeAnswerBytes {
		b.WriteString(second[:maxJudgeAnswerBytes])
		fmt.Fprintf(&b, "\n... (output truncated at %d bytes)\n", maxJudgeAnswerBytes)
	} else {
		b.WriteString(second)
	}
	b.WriteString("\n\n## Answer\n")
	b.WriteString("Reply with one line in exactly this shape:\n")
	b.WriteString("Better: 1 | <reason>\n")
	b.WriteString("Better: 2 | <reason>\n")
	b.WriteString("Better: tie | <reason>\n")
	return b.String()
}

// ParsePair reads the pairwise judge's answer: "1", "2" or "tie", and the reason.
func ParsePair(text string) (pick, reason string, err error) {
	var matched []string
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "Better:") {
			matched = append(matched, line)
		}
	}
	if len(matched) == 0 {
		return "", "", fmt.Errorf("no Better: line in the answer")
	}
	if len(matched) > 1 {
		return "", "", fmt.Errorf("more than one Better: line")
	}
	m := pairLineRe.FindStringSubmatch(matched[0])
	if m == nil {
		return "", "", fmt.Errorf("Better: line not in the shape")
	}
	reason = strings.TrimSpace(m[2])
	if reason == "" {
		return "", "", fmt.Errorf("Better: line not in the shape")
	}
	return m[1], reason, nil
}

// TallyPairs counts side a's wins, its losses, the ties and the pairs not judged.
func TallyPairs(recs []PairRecord) (wins, losses, ties, notJudged int) {
	for _, r := range recs {
		if r.Status != "ok" {
			notJudged++
			continue
		}
		switch r.Winner {
		case "a":
			wins++
		case "b":
			losses++
		case "tie":
			ties++
		default:
			notJudged++
		}
	}
	return wins, losses, ties, notJudged
}

// JudgePairs judges each pair with judge, blind, in PairOrder; it owns a work folder as RunCases does and wraps
// ErrRepositoryChanged on a trip.
func (r *Runner) JudgePairs(ctx context.Context, s Suite, pairs []PairInput, judge guardutil.Spec, seed string) ([]PairRecord, error) {
	if len(pairs) == 0 {
		return []PairRecord{}, nil
	}
	environ := r.Environ
	if environ == nil {
		environ = os.Environ()
	}
	stderr := r.Stderr
	if stderr == nil {
		stderr = io.Discard
	}
	if err := ensureWorkRoot(r.WorkRoot); err != nil {
		return nil, err
	}
	sweepWorkRoot(r.WorkRoot)

	stamp := time.Now().Format("20060102-150405")
	runDir, releaseRun, err := createRunDir(r.WorkRoot, s.Target, stamp)
	if err != nil {
		return nil, err
	}
	defer releaseRun()

	mainRoot, isLinked, allRoots, err := CheckoutRoots(ctx, r.RepoRoot, environ)
	if err != nil {
		return nil, err
	}
	beforeSnap, err := takeSnapshot(ctx, r.RepoRoot, mainRoot, isLinked, environ)
	if err != nil {
		return nil, err
	}

	judgeScanned := RuntimeScanned(judge.Runtime)
	if !judgeScanned {
		r.warnUnscanned(stderr, judge.CLI)
	}
	driveFn := r.Drive
	if driveFn == nil {
		driveFn = modelstep.Drive
	}
	parallel := r.Parallel
	if parallel <= 0 {
		parallel = 2
	}
	if parallel > 8 {
		parallel = 8
	}

	results := make([]PairRecord, len(pairs))
	finished := make([]bool, len(pairs))
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	var (
		tripCheckMu sync.Mutex
		tripMu      sync.Mutex
		inFlight    = make(map[string]bool)
		pending     []string
		tripped     *tripError
	)

	judgeID := guardutil.SpecID(judge)
	suiteDir := "z-nile/evals/" + s.Target + "/"

	pairLabel := func(p PairInput) string {
		return fmt.Sprintf("pair %s trial %d (%s)", p.Case.ID, p.Trial, judgeID)
	}

	checkTrip := func(force bool) {
		tripCheckMu.Lock()
		defer tripCheckMu.Unlock()

		tripMu.Lock()
		if tripped != nil {
			tripMu.Unlock()
			return
		}
		var names []string
		doneNames := make([]string, 0, len(pending))
		if force {
			names = append(names, pending...)
			doneNames = append(doneNames, pending...)
		} else {
			for n := range inFlight {
				names = append(names, n)
			}
			for _, n := range pending {
				if !slices.Contains(names, n) {
					names = append(names, n)
				}
				if !inFlight[n] {
					doneNames = append(doneNames, n)
				}
			}
		}
		sort.Strings(names)
		tripMu.Unlock()

		afterSnap, snapErr := takeSnapshot(ctx, r.RepoRoot, mainRoot, isLinked, environ)
		if snapErr != nil {
			if ctx.Err() != nil {
				return
			}
			tripMu.Lock()
			defer tripMu.Unlock()
			if tripped != nil {
				return
			}
			label := strings.Join(names, ", ")
			if label == "" {
				label = "pairwise judge"
			}
			changed := []string{"tripwire snapshot failed: " + snapErr.Error()}
			msg := fmt.Sprintf("eval: REPOSITORY CHANGED while %s ran: %s; run evals in a worktree nothing else edits (./zn worktree)", label, strings.Join(changed, ", "))
			tripped = &tripError{msg: msg, changed: changed, trials: names}
			cancel()
			return
		}
		changed := compareSnapshots(ctx, r.RepoRoot, mainRoot, isLinked, environ, beforeSnap, afterSnap)
		tripMu.Lock()
		defer tripMu.Unlock()
		if tripped != nil {
			return
		}
		if len(changed) > 0 {
			label := strings.Join(names, ", ")
			if label == "" {
				label = "pairwise judge"
			}
			msg := fmt.Sprintf("eval: REPOSITORY CHANGED while %s ran: %s; run evals in a worktree nothing else edits (./zn worktree)", label, strings.Join(changed, ", "))
			tripped = &tripError{msg: msg, changed: changed, trials: names}
			cancel()
			return
		}
		kept := pending[:0]
		for _, n := range pending {
			if !slices.Contains(doneNames, n) {
				kept = append(kept, n)
			}
		}
		pending = kept
	}

	judgeOne := func(p PairInput) PairRecord {
		first := "b"
		out1, out2 := p.B.Answer, p.A.Answer
		if PairOrder(seed, p.Case.ID, p.Trial) {
			first = "a"
			out1, out2 = p.A.Answer, p.B.Answer
		}
		rec := PairRecord{
			Case:   p.Case.ID,
			Trial:  p.Trial,
			First:  first,
			Status: "error",
		}
		switch {
		case p.A.Answer == "" && p.B.Answer == "":
			rec.Error = "no answer from side a or side b"
			return rec
		case p.A.Answer == "":
			rec.Error = "no answer from side a"
			return rec
		case p.B.Answer == "":
			rec.Error = "no answer from side b"
			return rec
		}

		label := pairLabel(p)
		tripMu.Lock()
		if tripped != nil {
			tripMu.Unlock()
			return rec
		}
		inFlight[label] = true
		if !slices.Contains(pending, label) {
			pending = append(pending, label)
		}
		tripMu.Unlock()
		defer func() {
			tripMu.Lock()
			delete(inFlight, label)
			tripMu.Unlock()
		}()

		slug := fmt.Sprintf("%s-t%d", p.Case.ID, p.Trial)
		pairDir := filepath.Join(runDir, "pair", slug)
		defer os.RemoveAll(pairDir)
		if err := os.MkdirAll(pairDir, 0o755); err != nil {
			rec.Error = err.Error()
			return rec
		}
		changedText := strings.Join(p.A.Changed, "\n")
		if changedText != "" {
			changedText += "\n"
		}
		if err := os.WriteFile(filepath.Join(pairDir, "diff.patch"), []byte(p.A.Diff), 0o644); err != nil {
			rec.Error = err.Error()
			return rec
		}
		if err := os.WriteFile(filepath.Join(pairDir, "changed-files.txt"), []byte(changedText), 0o644); err != nil {
			rec.Error = err.Error()
			return rec
		}
		jdgEnv := buildChildEnv(environ, runDir, pairDir)
		jdgReq := modelstep.DriveRequest{
			Spec:     toModelSpec(judge),
			Settings: toModelSettings(r.Settings),
			Prompt:   PairPrompt(s.Grader, p.Case, out1, out2, p.A.Changed, p.A.Diff),
			Cwd:      pairDir,
			StateDir: filepath.Join(runDir, "state", slug+"-pair"),
			Path:     envValue(jdgEnv, "PATH"),
			Env:      jdgEnv,
			Guard:    r.Guard,
		}
		start := time.Now()
		res := driveFn(runCtx, jdgReq)
		elapsed := time.Since(start).Seconds()
		rec.Tokens = attemptTokens(res)
		rec.Wall = attemptWall(res)
		if rec.Wall == 0 {
			rec.Wall = elapsed
		}
		if res.Outcome != "ok" {
			rec.Error = fmt.Sprintf("pair judge %s: %s", res.Outcome, res.Detail)
			return rec
		}
		if judgeScanned {
			if hit := checkContamination(res.Prose, allRoots, runDir, suiteDir); hit != "" {
				rec.Error = "contaminated: " + hit
				return rec
			}
		}
		pick, reason, err := ParsePair(modelstep.FinalAnswer(res.Prose))
		if err != nil {
			rec.Error = err.Error()
			return rec
		}
		rec.Reason = reason
		rec.Status = "ok"
		switch pick {
		case "tie":
			rec.Winner = "tie"
		case "1":
			rec.Winner = first
		case "2":
			if first == "a" {
				rec.Winner = "b"
			} else {
				rec.Winner = "a"
			}
		}
		return rec
	}

	jobCh := make(chan int, len(pairs))
	for i := range pairs {
		jobCh <- i
	}
	close(jobCh)

	var wg sync.WaitGroup
	workers := parallel
	if len(pairs) < workers {
		workers = len(pairs)
	}
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobCh {
				if runCtx.Err() != nil {
					return
				}
				rec := judgeOne(pairs[i])
				tripMu.Lock()
				results[i] = rec
				finished[i] = true
				tripMu.Unlock()
				checkTrip(false)
			}
		}()
	}
	wg.Wait()
	checkTrip(true)

	if tripped != nil {
		var done []PairRecord
		for i, ok := range finished {
			if ok {
				done = append(done, results[i])
			}
		}
		return done, tripped
	}
	if ctx.Err() != nil {
		var done []PairRecord
		for i, ok := range finished {
			if ok {
				done = append(done, results[i])
			}
		}
		return done, ctx.Err()
	}
	return results, nil
}

// ABRef holds a ref name and its resolved 40-hex commit in a pairwise report.
type ABRef struct {
	Ref    string `json:"ref"`
	Commit string `json:"commit"`
}

// ABModel holds one subject model's pairwise metrics in a zn-eval-ab/1 report.
type ABModel struct {
	Model           string      `json:"model"`
	Judge           string      `json:"judge"`
	SameModel       bool        `json:"same_model"`
	Scanned         jsonScanned `json:"scanned"`
	A               SideSummary `json:"a"`
	B               SideSummary `json:"b"`
	Pairs           int         `json:"pairs"`
	Wins            int         `json:"wins"`
	Losses          int         `json:"losses"`
	Ties            int         `json:"ties"`
	NotJudged       int         `json:"not_judged"`
	PairTokens      int         `json:"pair_tokens"`
	PairWallSeconds float64     `json:"pair_wall_seconds"`
}

// ABPairJSON is one pair row in a zn-eval-ab/1 JSON report.
type ABPairJSON struct {
	Model  string `json:"model"`
	Case   string `json:"case"`
	Trial  int    `json:"trial"`
	First  string `json:"first"`
	Winner string `json:"winner"`
	Reason string `json:"reason"`
	Status string `json:"status"`
	Error  string `json:"error"`
}

// ABReport is a zn-eval-ab/1 report.
type ABReport struct {
	Schema           string       `json:"schema"`
	Target           string       `json:"target"`
	Split            string       `json:"split"`
	Stamp            string       `json:"stamp"`
	Date             string       `json:"date"`
	Trials           int          `json:"trials"`
	CaseFilter       string       `json:"case_filter"`
	Seed             string       `json:"seed"`
	A                ABRef        `json:"a"`
	B                ABRef        `json:"b"`
	Models           []ABModel    `json:"models"`
	Pairs            []ABPairJSON `json:"pairs"`
	Exit             int          `json:"exit"`
	CalibrationLines []string     `json:"-"`
}

// JSON encodes r in canonical zn-eval-ab/1 format.
func (r ABReport) JSON() ([]byte, error) {
	cp := r
	cp.Schema = ABReportSchema
	if cp.Models == nil {
		cp.Models = []ABModel{}
	}
	if cp.Pairs == nil {
		cp.Pairs = []ABPairJSON{}
	}
	return json.Marshal(cp)
}

// TSV renders the pairwise side and tally tables.
func (r ABReport) TSV() string {
	var b strings.Builder
	b.WriteString("model\tside\tref\tcommit\tpass_rate\ttrial_spread\ttokens\tsubject_tokens\tjudge_tokens\twall_seconds\n")
	for _, m := range r.Models {
		fmt.Fprintf(&b, "%s\ta\t%s\t%s\t%s\t%s\t%d\t%d\t%d\t%.1f\n",
			m.Model, r.A.Ref, r.A.Commit,
			formatOptRate(m.A.PassRate), formatOptRate(m.A.TrialSpread),
			m.A.Tokens.Total, m.A.Tokens.Subject, m.A.Tokens.Judge, m.A.WallSeconds.Total)
		fmt.Fprintf(&b, "%s\tb\t%s\t%s\t%s\t%s\t%d\t%d\t%d\t%.1f\n",
			m.Model, r.B.Ref, r.B.Commit,
			formatOptRate(m.B.PassRate), formatOptRate(m.B.TrialSpread),
			m.B.Tokens.Total, m.B.Tokens.Subject, m.B.Tokens.Judge, m.B.WallSeconds.Total)
	}
	b.WriteString("model\tpairs\twins\tlosses\tties\tnot_judged\n")
	for _, m := range r.Models {
		fmt.Fprintf(&b, "%s\t%d\t%d\t%d\t%d\t%d\n", m.Model, m.Pairs, m.Wins, m.Losses, m.Ties, m.NotJudged)
	}
	return b.String()
}

// Markdown renders the human-readable pairwise report.md.
func (r ABReport) Markdown() string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Eval A/B: %s\n\n", r.Target)
	fmt.Fprintf(&b, "- Target: %s\n- Mode: ab\n- Split: %s\n- Trials: %d\n- Date: %s\n- Seed: %s\n", r.Target, r.Split, r.Trials, r.Date, r.Seed)
	if r.CaseFilter != "" {
		fmt.Fprintf(&b, "- Case filter: %s\n", r.CaseFilter)
	}
	fmt.Fprintf(&b, "- Side a: %s (%s)\n- Side b: %s (%s)\n", r.A.Ref, r.A.Commit, r.B.Ref, r.B.Commit)
	fmt.Fprintf(&b, "- Comparison: %s vs %s, seed %s\n", r.A.Ref, r.B.Ref, r.Seed)
	for _, m := range r.Models {
		fmt.Fprintf(&b, "- %s: judge %s (same-model=%s), scanned=%s/%s, pair_tokens=%d, pair_wall_seconds=%.1f\n",
			m.Model, m.Judge, yesNo(m.SameModel), yesNo(m.Scanned.Subject), yesNo(m.Scanned.Judge), m.PairTokens, m.PairWallSeconds)
	}
	b.WriteString("\n## A/B\n\n```\n")
	b.WriteString(r.TSV())
	b.WriteString("```\n")
	if len(r.CalibrationLines) > 0 {
		b.WriteString("\n## Calibration\n\n")
		for _, l := range r.CalibrationLines {
			fmt.Fprintf(&b, "- %s\n", l)
		}
	}
	b.WriteString("\n## Pairs\n\n")
	for _, p := range r.Pairs {
		if p.Status == "ok" {
			fmt.Fprintf(&b, "- %s %s trial %d (first %s): winner %s (%s)\n", p.Model, p.Case, p.Trial, p.First, p.Winner, p.Reason)
		} else {
			fmt.Fprintf(&b, "- %s %s trial %d (first %s): error: %s\n", p.Model, p.Case, p.Trial, p.First, p.Error)
		}
	}
	return b.String()
}

// WriteABReport writes report.json and report.md under .cache/evals/<target>/ab/<stamp>-<split>/.
func WriteABReport(repoRoot string, r ABReport) (string, error) {
	runDir, err := PrepareModeReportDir(repoRoot, r.Target, "ab", r.Stamp, r.Split)
	if err != nil {
		return "", err
	}
	data, err := r.JSON()
	if err != nil {
		return "", err
	}
	if err := fsx.ReplaceFile(filepath.Join(runDir, "report.json"), data, 0o644); err != nil {
		return "", err
	}
	if err := fsx.ReplaceFile(filepath.Join(runDir, "report.md"), []byte(r.Markdown()), 0o644); err != nil {
		return "", err
	}
	return runDir, nil
}
