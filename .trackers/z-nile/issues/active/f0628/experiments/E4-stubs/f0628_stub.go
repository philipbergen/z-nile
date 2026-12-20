// Package eval: signature stubs of f0628's additions (prep check only).
package eval

import (
	"context"

	"znile/internal/cmd/guardutil"
)

type TrialOutput struct {
	Record  TrialRecord
	Answer  string
	Changed []string
	Diff    string
}

type Measured struct {
	Model   string
	Trials  int
	Records []TrialRecord
	Result  ModelResult
}

func (m Measured) PassRate() *float64   { panic(0) }
func (m Measured) Spread() *float64     { panic(0) }
func (m Measured) Tokens() int          { panic(0) }
func (m Measured) Wall() float64        { panic(0) }
func (m Measured) SubjectTokens() int   { panic(0) }
func (m Measured) JudgeTokens() int     { panic(0) }
func (m Measured) SubjectWall() float64 { panic(0) }
func (m Measured) JudgeWall() float64   { panic(0) }
func (r *Runner) Measure(ctx context.Context, s Suite, cases []Case, rev Revision, subject guardutil.Spec, trials int) (Measured, error) {
	panic(0)
}
func (rev Revision) With(path string, content []byte) Revision             { panic(0) }
func RevisionEntries(rev Revision) []LockEntry                             { panic(0) }
func RemoveSection(rev Revision, heading string) (Revision, string, error) { panic(0) }
func WithoutLessons(rev Revision, g Grader) (Revision, []string, error)    { panic(0) }

const CalibrationFormat = "zn-eval-calibration/1"

type CalibrationRow struct {
	N             int
	Case          string
	Trial         int
	Owner, Grader string
	Failed        []string
}

type Calibration struct {
	Target, Date, Stamp, Split, Seed, Subject, Judge, Grader string
	Revision                                                 []LockEntry
	Rows                                                     []CalibrationRow
}

func CalibrationPath(target string) string                                   { panic(0) }
func ParseCalibration(text, target, path string) (Calibration, error)        { panic(0) }
func (c Calibration) Render() string                                         { panic(0) }
func (c Calibration) Agreement() int                                         { panic(0) }
func ReadCalibration(repoRoot, target string) (*Calibration, error)          { panic(0) }
func Stale(c Calibration, graderSHA256, judge string, rev Revision) []string { panic(0) }
func CalibrationLine(model string, c *Calibration, readErr error, graderSHA256, judge string, rev Revision) string {
	panic(0)
}
func CalibrationOrder(seed, caseID string, trial int) string { panic(0) }

type PairInput struct {
	Case  Case
	Trial int
	A, B  TrialOutput
}

type PairRecord struct {
	Case                  string
	Trial                 int
	First, Winner, Reason string
	Status, Error         string
	Tokens                int
	Wall                  float64
}

func PairOrder(seed, caseID string, trial int) bool { panic(0) }
func PairPrompt(g Grader, c Case, first, second string, changed []string, diff string) string {
	panic(0)
}
func ParsePair(text string) (pick, reason string, err error) { panic(0) }
func (r *Runner) JudgePairs(ctx context.Context, s Suite, pairs []PairInput, judge guardutil.Spec, seed string) ([]PairRecord, error) {
	panic(0)
}
func TallyPairs(recs []PairRecord) (wins, losses, ties, notJudged int) { panic(0) }
