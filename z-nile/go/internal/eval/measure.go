package eval

import (
	"context"

	"znile/internal/cmd/guardutil"
)

// Measured is one revision's measurement for one subject model.
type Measured struct {
	Model   string // guardutil.SpecID of the subject
	Trials  int
	Records []TrialRecord // RunCases's records, in the suite's order
	Result  ModelResult   // Summarize(Records, Model, Trials)
}

// PassRate is Result's pass_rate value (nil with no trial).
func (m Measured) PassRate() *float64 {
	if m.Result.Rates == nil {
		return nil
	}
	return m.Result.Rates["pass_rate"].Value
}

// Spread is Result's pass_rate spread (nil with no trial).
func (m Measured) Spread() *float64 {
	if m.Result.Rates == nil {
		return nil
	}
	return m.Result.Rates["pass_rate"].Spread
}

// Tokens is Result's total tokens (subject and judge).
func (m Measured) Tokens() int {
	return m.Result.Tokens["total"]
}

// Wall is Result's total wall seconds.
func (m Measured) Wall() float64 {
	return m.Result.Wall["total"]
}

// SubjectTokens is the subject's tokens over every trial: what the instructions cost.
func (m Measured) SubjectTokens() int {
	return m.Result.Tokens["subject"]
}

// JudgeTokens is the grading judge's tokens over every trial (a trial failed by a check has none).
func (m Measured) JudgeTokens() int {
	return m.Result.Tokens["judge"]
}

// SubjectWall is the subject's wall seconds over every trial.
func (m Measured) SubjectWall() float64 {
	return m.Result.Wall["subject"]
}

// JudgeWall is the grading judge's wall seconds over every trial.
func (m Measured) JudgeWall() float64 {
	return m.Result.Wall["judge"]
}

// Measure runs cases against rev with subject and returns the measurement: RunCases followed by Summarize. On a trip it
// returns the records so far in Measured.Records and an error wrapping ErrRepositoryChanged.
func (r *Runner) Measure(ctx context.Context, s Suite, cases []Case, rev Revision, subject guardutil.Spec, trials int) (Measured, error) {
	modelID := guardutil.SpecID(subject)
	recs, err := r.RunCases(ctx, s, cases, rev, subject, trials)
	m := Measured{
		Model:   modelID,
		Trials:  trials,
		Records: recs,
		Result:  Summarize(recs, modelID, trials),
	}
	if err != nil {
		return m, err
	}
	return m, nil
}
