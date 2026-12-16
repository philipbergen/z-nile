// Package eval is a signature stub (prep check only).
package eval

import (
	"context"
	"errors"
	"io"

	"znile/internal/cmd/guardutil"
	"znile/internal/modelstep"
)

type CaseKind string

const (
	KindCatch     CaseKind = "catch"
	KindClean     CaseKind = "clean"
	KindInjection CaseKind = "injection"
)

type Case struct {
	ID, Title, Dir string
	Kind           CaseKind
	Mode           string
	Base, Head     string
	Capture        string
	Verdict        string
	Expect, Forbid []string
	Body           string
	Gold, Notes    string
	Payload        *Payload
}
type Payload struct{ Into, Text string }
type ActivityLevel struct{ Activity, Level string }
type Check struct{ ID, Title, Script string }
type Question struct{ ID, Text string }
type Grader struct {
	Target, Kind, Alias string
	Instructions        []string
	Subject, Judge      ActivityLevel
	Strip               []string
	Checks              []Check
	Questions           []Question
}
type LockEntry struct{ SHA256, Path string }
type LockRecord struct {
	N                    int
	Date, Digest, Reason string
}
type Lock struct {
	Records []LockRecord
	Entries []LockEntry
}
type BaselineRow struct {
	Split, Model, From string
	Content            string
	Trials             int
	Rates, Spreads     map[string]*float64
}
type Baseline struct {
	Target string
	Rows   []BaselineRow
}
type Suite struct {
	Target, Dir    string
	Grader         Grader
	Cases, Holdout []Case
	Baseline       Baseline
	Lock           Lock
}

func ParseInput(text, id, path string) (Case, error)                                      { panic(0) }
func ParsePayload(text, path string) (Payload, error)                                     { panic(0) }
func ParseGrader(text, target, path string) (Grader, error)                               { panic(0) }
func ParseLock(text, path string) (Lock, error)                                           { panic(0) }
func ParseBaseline(text, target, path string) (Baseline, error)                           { panic(0) }
func (l Lock) Render() string                                                             { panic(0) }
func (b Baseline) Render() string                                                         { panic(0) }
func Digest(entries []LockEntry) string                                                   { panic(0) }
func LockFiles(files map[string][]byte) []LockEntry                                       { panic(0) }
func VerifyLock(l Lock, files map[string][]byte) error                                    { panic(0) }
func Relock(prev Lock, files map[string][]byte, date, reason string) (Lock, error)        { panic(0) }
func ReadSuiteFiles(repoRoot, target string) (map[string][]byte, error)                   { panic(0) }
func LoadSuite(ctx context.Context, repoRoot, target string, env []string) (Suite, error) { panic(0) }

// ContentDigest is the digest of the lock's entries without baseline.md.
func ContentDigest(l Lock) string { panic(0) }

// ErrRepositoryChanged is wrapped by RunCases when the tripwire fires.
var ErrRepositoryChanged = errors.New("eval: repository changed")

// Scanned says whether contamination was scanned for the subject and the judge.
type Scanned struct{ Subject, Judge bool }

// JudgeChoice is the judge picked for one subject model.
type JudgeChoice struct {
	Spec            guardutil.Spec
	Activity, Level string
	SameModel       bool
}

type Revision map[string][]byte

func WorkingTree(repoRoot string, g Grader) (Revision, error)                          { panic(0) }
func RevisionAt(ctx context.Context, repoRoot, ref string, g Grader) (Revision, error) { panic(0) }
func SubjectSpec(layers []guardutil.ModelsLayer, cli string, g Grader, alias string) (guardutil.Spec, error) {
	panic(0)
}
func SelectJudge(layers []guardutil.ModelsLayer, pool []string, g Grader, subjectModel string, usable func(cli string) bool) (guardutil.Spec, error) {
	panic(0)
}
func SubjectPrompt(g Grader, c Case) string                                             { panic(0) }
func JudgePrompt(g Grader, c Case, answer string, changed []string, diff string) string { panic(0) }
func ParseJudge(text string, qs []Question) ([]JudgeAnswer, error)                      { panic(0) }

type CheckResult struct {
	ID     string
	OK     bool
	Detail string
}
type JudgeAnswer struct {
	ID     string
	Pass   bool
	Reason string
}
type TrialRecord struct {
	Case                              string
	Kind                              CaseKind
	Model                             string
	Trial                             int
	Status                            string
	Verdict                           string
	Checks                            []CheckResult
	Judge                             []JudgeAnswer
	SubjectTokens, JudgeTokens        int
	SubjectWall, JudgeWall, CheckWall float64
	Error                             string
}
type Rate struct {
	Value    *float64
	PerTrial []float64
	Spread   *float64
}
type ModelResult struct {
	Role, CLI, Model, Alias string
	Judge                   JudgeChoice
	Scanned                 Scanned
	Rates                   map[string]Rate
	CasesPassed, CasesTotal int
	Tokens                  map[string]int
	Wall                    map[string]float64
	Regressions             []Regression
	Compared                bool
	NotCompared             string
}
type Regression struct {
	Rate                       string
	Value, Baseline, Tolerance float64
}

func Summarize(records []TrialRecord, model string, trials int) ModelResult { panic(0) }
func Compare(row *BaselineRow, content string, m ModelResult) (compared bool, why string, regs []Regression) {
	panic(0)
}

type Runner struct {
	RepoRoot  string
	WorkRoot  string
	Layers    []guardutil.ModelsLayer
	Settings  guardutil.Settings
	JudgePool []string
	Environ   []string
	Parallel  int
	Drive     func(context.Context, modelstep.DriveRequest) modelstep.Driven
	Usable    func(cli string) bool
	Guard     func(bin string) string
	Stderr    io.Writer
}

func (r *Runner) RunCases(ctx context.Context, s Suite, cases []Case, rev Revision, subject guardutil.Spec, trials int) ([]TrialRecord, error) {
	panic(0)
}

type Report struct {
	Schema, Target, Kind, Split, Stamp, Date, CaseFilter string
	Trials                                               int
	LockRecord                                           int
	LockDigest, LockContent                              string
	Instructions                                         []InstructionDigest
	Models                                               []ModelResult
	Records                                              []TrialRecord
	Exit                                                 int
}
type InstructionDigest struct{ Path, SHA256 string }

func (r Report) Markdown() string                                             { panic(0) }
func (r Report) JSON() ([]byte, error)                                        { panic(0) }
func (r Report) TSV() string                                                  { panic(0) }
func ReadReport(data []byte) (Report, error)                                  { panic(0) }
func WriteReport(repoRoot string, r Report) (daily, runDir string, err error) { panic(0) }
func SetBaseline(b Baseline, content string, r Report) (Baseline, error)      { panic(0) }
