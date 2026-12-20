package eval

import (
	"bytes"
	"fmt"
	"strings"
)

const (
	maxOptimizeDiffBytes = 65536
	diffContextLines     = 3
)

func formatMarginPercent(marginBP int) string {
	whole := marginBP / 100
	frac := marginBP % 100
	if frac == 0 {
		return fmt.Sprintf("%d", whole)
	}
	if frac%10 == 0 {
		return fmt.Sprintf("%d.%d", whole, frac/10)
	}
	return fmt.Sprintf("%d.%02d", whole, frac)
}

func splitDiffLines(data []byte) []string {
	if len(data) == 0 {
		return nil
	}
	parts := strings.SplitAfter(string(data), "\n")
	if len(parts) > 0 && parts[len(parts)-1] == "" {
		parts = parts[:len(parts)-1]
	}
	return parts
}

type diffOp struct {
	kind byte // ' ', '-', '+'
	text string
	oldN int
	newN int
}

// SkillDiff is the unified diff (3 lines of context, a/ and b/ prefixes) of path from before to after; "" when equal.
func SkillDiff(p string, before, after []byte) string {
	if bytes.Equal(before, after) {
		return ""
	}
	a := splitDiffLines(before)
	b := splitDiffLines(after)
	ops := computeDiffOps(a, b)
	if len(ops) == 0 {
		return ""
	}

	type hunk struct {
		start, end int // indices into ops, exclusive
	}
	var changedIdx []int
	for i, op := range ops {
		if op.kind != ' ' {
			changedIdx = append(changedIdx, i)
		}
	}
	if len(changedIdx) == 0 {
		return ""
	}
	var hunks []hunk
	hs := max(0, changedIdx[0]-diffContextLines)
	he := min(len(ops), changedIdx[0]+diffContextLines+1)
	for _, ci := range changedIdx[1:] {
		ns := max(0, ci-diffContextLines)
		ne := min(len(ops), ci+diffContextLines+1)
		if ns <= he {
			he = ne
		} else {
			hunks = append(hunks, hunk{hs, he})
			hs, he = ns, ne
		}
	}
	hunks = append(hunks, hunk{hs, he})

	var out strings.Builder
	fmt.Fprintf(&out, "--- a/%s\n+++ b/%s\n", p, p)
	for _, h := range hunks {
		oldStart, newStart := 0, 0
		oldCount, newCount := 0, 0
		for _, op := range ops[h.start:h.end] {
			if op.kind != '+' {
				if oldStart == 0 {
					oldStart = op.oldN
				}
				oldCount++
			}
			if op.kind != '-' {
				if newStart == 0 {
					newStart = op.newN
				}
				newCount++
			}
		}
		fmt.Fprintf(&out, "@@ -%d,%d +%d,%d @@\n", oldStart, oldCount, newStart, newCount)
		for _, op := range ops[h.start:h.end] {
			out.WriteByte(op.kind)
			out.WriteString(op.text)
			if !strings.HasSuffix(op.text, "\n") {
				out.WriteByte('\n')
			}
		}
	}
	return out.String()
}

func computeDiffOps(a, b []string) []diffOp {
	m, n := len(a), len(b)
	// Bound DP memory on very large inputs.
	if m*n > 4_000_000 {
		ops := make([]diffOp, 0, m+n)
		for i, line := range a {
			ops = append(ops, diffOp{kind: '-', text: line, oldN: i + 1})
		}
		for j, line := range b {
			ops = append(ops, diffOp{kind: '+', text: line, newN: j + 1})
		}
		return ops
	}
	// Strip common prefix and suffix for speed.
	prefix := 0
	for prefix < m && prefix < n && a[prefix] == b[prefix] {
		prefix++
	}
	suffix := 0
	for suffix < m-prefix && suffix < n-prefix && a[m-1-suffix] == b[n-1-suffix] {
		suffix++
	}
	ma, nb := m-prefix-suffix, n-prefix-suffix
	dp := make([][]int, ma+1)
	for i := range dp {
		dp[i] = make([]int, nb+1)
	}
	for i := ma - 1; i >= 0; i-- {
		for j := nb - 1; j >= 0; j-- {
			if a[prefix+i] == b[prefix+j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else if dp[i+1][j] >= dp[i][j+1] {
				dp[i][j] = dp[i+1][j]
			} else {
				dp[i][j] = dp[i][j+1]
			}
		}
	}
	var ops []diffOp
	for i := 0; i < prefix; i++ {
		ops = append(ops, diffOp{kind: ' ', text: a[i], oldN: i + 1, newN: i + 1})
	}
	i, j := 0, 0
	for i < ma && j < nb {
		if a[prefix+i] == b[prefix+j] {
			ops = append(ops, diffOp{kind: ' ', text: a[prefix+i], oldN: prefix + i + 1, newN: prefix + j + 1})
			i++
			j++
		} else if dp[i+1][j] >= dp[i][j+1] {
			ops = append(ops, diffOp{kind: '-', text: a[prefix+i], oldN: prefix + i + 1})
			i++
		} else {
			ops = append(ops, diffOp{kind: '+', text: b[prefix+j], newN: prefix + j + 1})
			j++
		}
	}
	for ; i < ma; i++ {
		ops = append(ops, diffOp{kind: '-', text: a[prefix+i], oldN: prefix + i + 1})
	}
	for ; j < nb; j++ {
		ops = append(ops, diffOp{kind: '+', text: b[prefix+j], newN: prefix + j + 1})
	}
	for k := 0; k < suffix; k++ {
		oi := m - suffix + k
		nj := n - suffix + k
		ops = append(ops, diffOp{kind: ' ', text: a[oi], oldN: oi + 1, newN: nj + 1})
	}
	return ops
}

func formatPassRate(passed, total int) string {
	if total <= 0 {
		return "n/a"
	}
	return fmt.Sprintf("%.4f", float64(passed)/float64(total))
}

func subjectLimit(startSubject, marginBP int) int {
	return (startSubject * (10000 + marginBP)) / 10000
}

// OptimizeLogHeader renders the run header block of optimize-<date>.md.
func OptimizeLogHeader(target, skillPath string, req OptimizeRequest, judge, calibration string, cases, holdout, marginBP int) string {
	var b strings.Builder
	subID := req.Subject.Model
	if req.Subject.Effort != "" {
		subID += "-" + req.Subject.Effort
	}
	propID := req.Proposer.Model
	if req.Proposer.Effort != "" {
		propID += "-" + req.Proposer.Effort
	}
	propLevel := req.ProposerLevel
	if propLevel == "" {
		propLevel = "risky"
	}
	calText := strings.TrimPrefix(calibration, "eval: "+subID+": ")
	fmt.Fprintf(&b, "## Run %s: %s\n\n", req.Stamp, target)
	fmt.Fprintf(&b, "- skill: %s\n", skillPath)
	fmt.Fprintf(&b, "- start: %s\n", req.Start)
	fmt.Fprintf(&b, "- branch: %s (offered only when the holdout holds)\n", OptimizeBranch(target, req.Stamp))
	fmt.Fprintf(&b, "- subject: %s; judge: %s; proposer: %s (design/%s)\n", subID, judge, propID, propLevel)
	fmt.Fprintf(&b, "- trials: %d; tuning cases: %d; holdout cases: %d\n", req.Trials, cases, holdout)
	fmt.Fprintf(&b, "- max iterations: %d; max cost: %d tokens; cost margin: %s%% (grader.md)\n", req.MaxIters, req.MaxCost, formatMarginPercent(marginBP))
	fmt.Fprintf(&b, "- %s\n\n", calText)
	return b.String()
}

func startIterationBlock(start Measured, spent, cap int) string {
	passed, _ := PassedTrials(start)
	total := len(start.Records)
	var b strings.Builder
	b.WriteString("### Iteration 0: start\n")
	fmt.Fprintf(&b, "- tuning: %d/%d passed (%s); subject tokens %d; tokens %d\n", passed, total, formatPassRate(passed, total), start.SubjectTokens(), start.Tokens())
	fmt.Fprintf(&b, "- spent: %d of %d\n\n", spent, cap)
	return b.String()
}

func iterationBlockWithBest(it Iteration, bestPassed int, startSubject, marginBP, cap int) string {
	var b strings.Builder
	switch it.Outcome {
	case "kept", "interrupted":
		fmt.Fprintf(&b, "### Iteration %d: %s\n", it.N, it.Outcome)
	default:
		if it.Why != "" {
			fmt.Fprintf(&b, "### Iteration %d: %s (%s)\n", it.N, it.Outcome, it.Why)
		} else {
			fmt.Fprintf(&b, "### Iteration %d: %s\n", it.N, it.Outcome)
		}
	}
	if it.Outcome != "interrupted" {
		fmt.Fprintf(&b, "- proposer: %d tokens, %.1f s\n", it.ProposerTokens, it.ProposerWall)
	}
	if len(it.Touched) > 0 {
		fmt.Fprintf(&b, "- touched: %s\n", strings.Join(it.Touched, ", "))
	}
	if it.Outcome == "kept" || it.Outcome == "reverted" {
		limit := subjectLimit(startSubject, marginBP)
		fmt.Fprintf(&b, "- tuning: %d/%d passed (%s), best %d/%d; subject tokens %d (start %d, limit %d); tokens %d\n",
			it.Passed, it.Total, formatPassRate(it.Passed, it.Total), bestPassed, it.Total,
			it.SubjectTokens, startSubject, limit, it.Tokens)
	}
	if it.Commit != "" {
		fmt.Fprintf(&b, "- commit: %s\n", it.Commit)
	}
	fmt.Fprintf(&b, "- spent: %d of %d\n", it.Spent, cap)
	if it.Diff != "" {
		diff := it.Diff
		cut := false
		if len(diff) > maxOptimizeDiffBytes {
			diff = diff[:maxOptimizeDiffBytes]
			cut = true
		}
		b.WriteString("\n```diff\n")
		b.WriteString(diff)
		if !strings.HasSuffix(diff, "\n") {
			b.WriteByte('\n')
		}
		b.WriteString("```\n")
		if cut {
			fmt.Fprintf(&b, "(diff cut at %d bytes)\n", maxOptimizeDiffBytes)
		}
	}
	b.WriteByte('\n')
	return b.String()
}

// IterationBlock renders one iteration's block for optimize-<date>.md.
func IterationBlock(it Iteration, startSubject, marginBP, cap int) string {
	return iterationBlockWithBest(it, it.Passed, startSubject, marginBP, cap)
}

// HoldoutBlock renders the holdout comparison block for optimize-<date>.md.
func HoldoutBlock(start, final Measured, spent, cap int) string {
	sp, _ := PassedTrials(start)
	st := len(start.Records)
	fp, _ := PassedTrials(final)
	ft := len(final.Records)
	var b strings.Builder
	b.WriteString("### Holdout\n")
	fmt.Fprintf(&b, "- start: %d/%d passed (%s); tokens %d\n", sp, st, formatPassRate(sp, st), start.Tokens())
	fmt.Fprintf(&b, "- final: %d/%d passed (%s); tokens %d\n", fp, ft, formatPassRate(fp, ft), final.Tokens())
	fmt.Fprintf(&b, "- spent: %d of %d\n\n", spent, cap)
	return b.String()
}

// OutcomeBlock renders the final outcome block for optimize-<date>.md.
func OutcomeBlock(res OptimizeResult, cap int) string {
	var b strings.Builder
	b.WriteString("### Outcome\n")
	fmt.Fprintf(&b, "- stop: %s\n", res.Stop)
	fmt.Fprintf(&b, "- result: %s\n", res.Result)
	if res.Spent > cap {
		fmt.Fprintf(&b, "- spent: %d of %d tokens, over by %d\n", res.Spent, cap, res.Spent-cap)
	} else {
		fmt.Fprintf(&b, "- spent: %d of %d tokens\n", res.Spent, cap)
	}
	fmt.Fprintf(&b, "- exit: %d\n\n", res.Exit)
	return b.String()
}
