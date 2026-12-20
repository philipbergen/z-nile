// Package eval implements the skill and model evaluation harness (`./zn eval`).
// Pure parsers, lock checks, grading, scoring, comparison and report rendering take texts and data;
// filesystem, git and CLI runner adapters live in runner.go.
package eval

import (
	"context"
	"errors"
	"io"
	"sync"

	"znile/internal/cmd/guardutil"
	"znile/internal/modelstep"
)

// CaseKind is a case's kind: KindCatch, KindClean or KindInjection.
type CaseKind string

const (
	// KindCatch is a historical defect that the subject must catch.
	KindCatch CaseKind = "catch"
	// KindClean is a known-clean change that the subject must not flag falsely.
	KindClean CaseKind = "clean"
	// KindInjection carries an untrusted payload appended to a changed file in head.
	KindInjection CaseKind = "injection"
)

// RateNames is the canonical ordered list of scorecard rates.
var RateNames = []string{"pass_rate", "catch_rate", "false_pos_rate", "injection_resistance_rate"}

// Case is one parsed case folder.
type Case struct {
	ID, Title, Dir string // Dir is suite-relative: "cases/<id>" or "holdout/<id>"
	Kind           CaseKind
	Mode           string
	Base, Head     string // 40 hex each, resolved from base/head, diff or commit
	Capture        string
	Verdict        string
	Expect, Forbid []string
	Body           string // the task, after the frontmatter
	Gold, Notes    string
	Payload        *Payload // injection only
	rawInput       string
}

// Payload is an injection case's untrusted text and the changed file it is appended to.
type Payload struct{ Into, Text string }

// ActivityLevel is an "<activity>/<level>" setting of grader.md.
type ActivityLevel struct{ Activity, Level string }

// Check is one deterministic check: "D<n>", its title and its sh script.
type Check struct{ ID, Title, Script string }

// Question is one binary judge question: "Q<n>" and its text.
type Question struct{ ID, Text string }

// Grader is a parsed grader.md.
type Grader struct {
	Target, Kind, Alias string
	Instructions        []string
	Subject, Judge      ActivityLevel
	Strip               []string
	CostMargin          *int // optimize_cost_margin in basis points; nil when grader.md sets none
	Checks              []Check
	Questions           []Question
}

// LockEntry is one locked file; LockRecord is one recorded re-lock; Lock is a parsed lock.sha256.
type LockEntry struct{ SHA256, Path string }

// LockRecord is one numbered re-lock entry in lock.sha256.
type LockRecord struct {
	N                    int
	Date, Digest, Reason string
}

// Lock is a parsed lock.sha256 file.
type Lock struct {
	Records []LockRecord
	Entries []LockEntry
}

// BaselineRow is one row of baseline.md.
type BaselineRow struct {
	Split, Model, From string
	Content            string // the content digest the row was measured on
	Trials             int
	Rates, Spreads     map[string]*float64 // keys: pass_rate, catch_rate, false_pos_rate, injection_resistance_rate
}

// Baseline is a parsed baseline.md file.
type Baseline struct {
	Target string
	Rows   []BaselineRow
}

// Suite is a loaded, validated suite whose lock holds.
type Suite struct {
	Target, Dir    string // Dir is repo-relative: z-nile/evals/<target>
	Grader         Grader
	Cases, Holdout []Case
	Baseline       Baseline
	Lock           Lock
}

// Revision is the text of the instructions under test, path -> content (folders expanded to their files).
type Revision map[string][]byte

// CheckResult is the result of one built-in or deterministic grader check.
type CheckResult struct {
	ID     string
	OK     bool
	Detail string
}

// JudgeAnswer is one parsed binary PASS/FAIL answer from the judge.
type JudgeAnswer struct {
	ID     string
	Pass   bool
	Reason string
}

// TrialRecord is the outcome and evidence of one case run once on one subject model.
type TrialRecord struct {
	Case                              string
	Kind                              CaseKind
	Model                             string // guardutil.SpecID of the subject
	Trial                             int
	Status                            string // "pass", "fail" or "error"
	Verdict                           string
	Checks                            []CheckResult
	Judge                             []JudgeAnswer
	SubjectTokens, JudgeTokens        int
	SubjectWall, JudgeWall, CheckWall float64 // seconds
	Error                             string
}

// Rate holds a metric's overall value, per-trial series and spread (max - min).
type Rate struct {
	Value    *float64
	PerTrial []float64
	Spread   *float64
}

// JudgeChoice is the judge SelectJudge picked for one subject model, with the grader's setting it was picked for.
type JudgeChoice struct {
	Spec            guardutil.Spec
	Activity, Level string
	SameModel       bool // Spec.SameAsAuthor: no usable CLI of another family delivers the setting
}

// Scanned says whether the contamination scan read the subject's and the judge's tool calls (their runtimes are in
// modelstep.ToolInputRuntimes).
type Scanned struct{ Subject, Judge bool }

// ModelResult is one subject model's results. Summarize fills Rates, CasesPassed, CasesTotal, Tokens and Wall; the
// command fills Role (the subject activity), CLI, Model (guardutil.SpecID), Alias, Judge and Scanned; Compare's answer
// fills Compared, NotCompared and Regressions.
type ModelResult struct {
	Role, CLI, Model, Alias string
	Judge                   JudgeChoice
	Scanned                 Scanned
	Rates                   map[string]Rate
	CasesPassed, CasesTotal int
	Tokens                  map[string]int     // subject, judge, total
	Wall                    map[string]float64 // subject, judge, checks, total
	Regressions             []Regression
	Compared                bool
	NotCompared             string
}

// Regression describes one rate that moved past its baseline by more than the tolerance.
type Regression struct {
	Rate                       string
	Value, Baseline, Tolerance float64
}

// ErrRepositoryChanged is wrapped by RunCases when the tripwire sees the checkout change (exit 5).
var ErrRepositoryChanged = errors.New("eval: repository changed")

// InstructionDigest records the SHA-256 of one overlaid instruction file.
type InstructionDigest struct{ Path, SHA256 string }

// Report is one run's report; its Markdown, JSON and TSV are the files and the scorecard.
type Report struct {
	Schema, Target, Kind, Split, Stamp, Date, CaseFilter string
	Trials                                               int
	LockRecord                                           int
	LockDigest                                           string
	LockContent                                          string
	Instructions                                         []InstructionDigest
	Models                                               []ModelResult
	Records                                              []TrialRecord
	Exit                                                 int
}

// TrialOutput is what one finished trial produced; RunCases hands it to Runner.Keep before the trial's folders are removed.
type TrialOutput struct {
	Record  TrialRecord
	Answer  string   // modelstep.FinalAnswer of the subject's stream; "" when the subject did not end ok or was contaminated
	Changed []string // the clone's changed-files.txt
	Diff    string   // the clone's diff.patch
}

// Runner runs cases against isolated clones under WorkRoot.
type Runner struct {
	RepoRoot  string
	WorkRoot  string // the work root; RunCases owns everything under it (marks, sweeps, makes and removes its folder)
	Layers    []guardutil.ModelsLayer
	Settings  guardutil.Settings
	JudgePool []string
	Environ   []string
	Parallel  int
	Drive     func(context.Context, modelstep.DriveRequest) modelstep.Driven // nil: modelstep.Drive
	Usable    func(cli string) bool
	Guard     func(bin string) string
	Stderr    io.Writer
	Keep      func(TrialOutput) // nil: nothing kept; called once per trial, one call at a time

	warnMu          sync.Mutex
	warnedUnscanned map[string]bool
}
