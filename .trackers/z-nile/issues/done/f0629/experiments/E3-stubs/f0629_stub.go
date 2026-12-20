// Package eval: signature stubs of f0629's additions (prep check only).
package eval

import (
	"context"
	"io"

	"znile/internal/cmd/guardutil"
	"znile/internal/modelstep"
)

type Redaction struct {
	Checkout []string
	Work     []string
	Gold     []string
}

type OptimizeRequest struct {
	Subject, Proposer guardutil.Spec
	ProposerLevel     string
	MaxIters, MaxCost int
	Trials            int
	Start             string
	Stamp, Date       string
	Log               io.Writer
	Stdout            io.Writer
}

type Iteration struct {
	N              int
	Outcome        string
	Why            string
	Touched        []string
	ProposerTokens int
	ProposerWall   float64
	Passed, Total  int
	SubjectTokens  int
	Tokens         int
	Diff           string
	Commit         string
	Spent          int
}

type OptimizeResult struct {
	Start                      Measured
	Iterations                 []Iteration
	Kept                       []string
	HoldoutStart, HoldoutFinal *Measured
	Stop, Result               string
	Branch                     string
	Spent                      int
	Exit                       int
}

func (r *Runner) Optimize(ctx context.Context, s Suite, req OptimizeRequest) (OptimizeResult, error) {
	panic(0)
}
func OptimizeBranch(target, stamp string) string    { panic(0) }
func PassedTrials(m Measured) (passed, errored int) { panic(0) }
func KeepEdit(bestPassed, candPassed, candErrored, total, startSubject, candSubject, marginBP int) (keep bool, why string) {
	panic(0)
}
func HoldoutEstimate(startTokens, holdout, cases int) int      { panic(0) }
func MayIterate(spent, largest, holdoutEstimate, cap int) bool { panic(0) }
func CheckWorkspace(dir string, best, results []byte) (edited []byte, touched []string, why string, err error) {
	panic(0)
}
func ProposerPrompt(marginBP int) string { panic(0) }
func ResultsText(cases []Case, g Grader, best Measured, outputs []TrialOutput, earlier []Iteration, startSubject, marginBP int, red Redaction) string {
	panic(0)
}
func ProposerContaminated(calls []modelstep.ToolCall, workspace string) string { panic(0) }
func ProposerBudget(cap, spent, holdoutEstimate, specMax int) int              { panic(0) }
func OfferNames(base string) []string                                          { panic(0) }
func SkillDiff(path string, before, after []byte) string                       { panic(0) }
func OptimizeLogHeader(target, skillPath string, req OptimizeRequest, judge, calibration string, cases, holdout, marginBP int) string {
	panic(0)
}
func IterationBlock(it Iteration, startSubject, marginBP, cap int) string { panic(0) }
func HoldoutBlock(start, final Measured, spent, cap int) string           { panic(0) }
func OutcomeBlock(res OptimizeResult, cap int) string                     { panic(0) }
