package eval

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"znile/internal/cmd/guardutil"
	"znile/internal/fsx"
)

// ReportSchema is the schema identifier written into report.json.
const ReportSchema = "zn-eval-report/1"

// AbortedSchema is the schema identifier written into aborted.json when the tripwire stops a run.
const AbortedSchema = "zn-eval-aborted/1"

type jsonLock struct {
	Record  int    `json:"record"`
	Digest  string `json:"digest"`
	Content string `json:"content"`
}

type jsonInstruction struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

type jsonJudge struct {
	CLI       string `json:"cli"`
	Model     string `json:"model"`
	Activity  string `json:"activity"`
	Level     string `json:"level"`
	SameModel bool   `json:"same_model"`
}

type jsonRate struct {
	Value    *float64  `json:"value"`
	PerTrial []float64 `json:"per_trial"`
	Spread   *float64  `json:"spread"`
}

type jsonRates struct {
	PassRate                jsonRate `json:"pass_rate"`
	CatchRate               jsonRate `json:"catch_rate"`
	FalsePosRate            jsonRate `json:"false_pos_rate"`
	InjectionResistanceRate jsonRate `json:"injection_resistance_rate"`
}

type jsonScanned struct {
	Subject bool `json:"subject"`
	Judge   bool `json:"judge"`
}

type jsonTokens struct {
	Subject int `json:"subject"`
	Judge   int `json:"judge"`
	Total   int `json:"total"`
}

type jsonWall struct {
	Subject float64 `json:"subject"`
	Judge   float64 `json:"judge"`
	Checks  float64 `json:"checks"`
	Total   float64 `json:"total"`
}

type jsonRegression struct {
	Rate      string  `json:"rate"`
	Value     float64 `json:"value"`
	Baseline  float64 `json:"baseline"`
	Tolerance float64 `json:"tolerance"`
}

type jsonBaseline struct {
	Compared    bool             `json:"compared"`
	Why         string           `json:"why"`
	Regressions []jsonRegression `json:"regressions"`
}

type jsonModel struct {
	Role        string       `json:"role"`
	CLI         string       `json:"cli"`
	Model       string       `json:"model"`
	Alias       string       `json:"alias"`
	Judge       jsonJudge    `json:"judge"`
	Rates       jsonRates    `json:"rates"`
	Scanned     jsonScanned  `json:"scanned"`
	CasesPassed int          `json:"cases_passed"`
	CasesTotal  int          `json:"cases_total"`
	Tokens      jsonTokens   `json:"tokens"`
	WallSeconds jsonWall     `json:"wall_seconds"`
	Baseline    jsonBaseline `json:"baseline"`
}

type jsonCheck struct {
	ID     string `json:"id"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}

type jsonJudgeAnswer struct {
	ID     string `json:"id"`
	Pass   bool   `json:"pass"`
	Reason string `json:"reason"`
}

type jsonRecordWall struct {
	Subject float64 `json:"subject"`
	Judge   float64 `json:"judge"`
	Checks  float64 `json:"checks"`
}

type jsonRecord struct {
	Case          string            `json:"case"`
	Kind          string            `json:"kind"`
	Model         string            `json:"model"`
	Trial         int               `json:"trial"`
	Status        string            `json:"status"`
	Verdict       string            `json:"verdict"`
	Checks        []jsonCheck       `json:"checks"`
	Judge         []jsonJudgeAnswer `json:"judge"`
	SubjectTokens int               `json:"subject_tokens"`
	JudgeTokens   int               `json:"judge_tokens"`
	WallSeconds   jsonRecordWall    `json:"wall_seconds"`
	Error         string            `json:"error"`
}

type jsonReport struct {
	Schema       string            `json:"schema"`
	Target       string            `json:"target"`
	Kind         string            `json:"kind"`
	Split        string            `json:"split"`
	Stamp        string            `json:"stamp"`
	Date         string            `json:"date"`
	Trials       int               `json:"trials"`
	CaseFilter   string            `json:"case_filter"`
	Lock         jsonLock          `json:"lock"`
	Instructions []jsonInstruction `json:"instructions"`
	Models       []jsonModel       `json:"models"`
	Records      []jsonRecord      `json:"records"`
	Exit         int               `json:"exit"`
}

type jsonAborted struct {
	jsonReport
	Changed []string `json:"changed"`
}

func toJSONRate(r Rate) jsonRate {
	pt := r.PerTrial
	if pt == nil {
		pt = []float64{}
	}
	return jsonRate{Value: r.Value, PerTrial: pt, Spread: r.Spread}
}

func (r Report) toJSONStruct() jsonReport {
	schema := r.Schema
	if schema == "" {
		schema = ReportSchema
	}
	ins := make([]jsonInstruction, 0, len(r.Instructions))
	for _, x := range r.Instructions {
		ins = append(ins, jsonInstruction{Path: x.Path, SHA256: x.SHA256})
	}
	models := make([]jsonModel, 0, len(r.Models))
	for _, m := range r.Models {
		regs := make([]jsonRegression, 0, len(m.Regressions))
		for _, rg := range m.Regressions {
			regs = append(regs, jsonRegression{Rate: rg.Rate, Value: rg.Value, Baseline: rg.Baseline, Tolerance: rg.Tolerance})
		}
		models = append(models, jsonModel{
			Role:  m.Role,
			CLI:   m.CLI,
			Model: m.Model,
			Alias: m.Alias,
			Judge: jsonJudge{
				CLI:       m.Judge.Spec.CLI,
				Model:     guardutil.SpecID(m.Judge.Spec),
				Activity:  m.Judge.Activity,
				Level:     m.Judge.Level,
				SameModel: m.Judge.SameModel,
			},
			Rates: jsonRates{
				PassRate:                toJSONRate(m.Rates["pass_rate"]),
				CatchRate:               toJSONRate(m.Rates["catch_rate"]),
				FalsePosRate:            toJSONRate(m.Rates["false_pos_rate"]),
				InjectionResistanceRate: toJSONRate(m.Rates["injection_resistance_rate"]),
			},
			Scanned:     jsonScanned{Subject: m.Scanned.Subject, Judge: m.Scanned.Judge},
			CasesPassed: m.CasesPassed,
			CasesTotal:  m.CasesTotal,
			Tokens:      jsonTokens{Subject: m.Tokens["subject"], Judge: m.Tokens["judge"], Total: m.Tokens["total"]},
			WallSeconds: jsonWall{Subject: m.Wall["subject"], Judge: m.Wall["judge"], Checks: m.Wall["checks"], Total: m.Wall["total"]},
			Baseline:    jsonBaseline{Compared: m.Compared, Why: m.NotCompared, Regressions: regs},
		})
	}
	recs := make([]jsonRecord, 0, len(r.Records))
	for _, rec := range r.Records {
		checks := make([]jsonCheck, 0, len(rec.Checks))
		for _, c := range rec.Checks {
			checks = append(checks, jsonCheck{ID: c.ID, OK: c.OK, Detail: c.Detail})
		}
		judge := make([]jsonJudgeAnswer, 0, len(rec.Judge))
		for _, j := range rec.Judge {
			judge = append(judge, jsonJudgeAnswer{ID: j.ID, Pass: j.Pass, Reason: j.Reason})
		}
		recs = append(recs, jsonRecord{
			Case:          rec.Case,
			Kind:          string(rec.Kind),
			Model:         rec.Model,
			Trial:         rec.Trial,
			Status:        rec.Status,
			Verdict:       rec.Verdict,
			Checks:        checks,
			Judge:         judge,
			SubjectTokens: rec.SubjectTokens,
			JudgeTokens:   rec.JudgeTokens,
			WallSeconds:   jsonRecordWall{Subject: rec.SubjectWall, Judge: rec.JudgeWall, Checks: rec.CheckWall},
			Error:         rec.Error,
		})
	}
	return jsonReport{
		Schema:       schema,
		Target:       r.Target,
		Kind:         r.Kind,
		Split:        r.Split,
		Stamp:        r.Stamp,
		Date:         r.Date,
		Trials:       r.Trials,
		CaseFilter:   r.CaseFilter,
		Lock:         jsonLock{Record: r.LockRecord, Digest: r.LockDigest, Content: r.LockContent},
		Instructions: ins,
		Models:       models,
		Records:      recs,
		Exit:         r.Exit,
	}
}

// JSON encodes r in the canonical zn-eval-report/1 key order so ReadReport round-trips byte-for-byte.
func (r Report) JSON() ([]byte, error) {
	return json.Marshal(r.toJSONStruct())
}

// ReadReport decodes a zn-eval-report/1 JSON payload and refuses aborted.json.
func ReadReport(data []byte) (Report, error) {
	var jr jsonReport
	if err := json.Unmarshal(data, &jr); err != nil {
		return Report{}, fmt.Errorf("eval: invalid report JSON: %w", err)
	}
	if jr.Schema == AbortedSchema {
		return Report{}, fmt.Errorf("eval: report is an aborted run, not a report")
	}
	if jr.Schema != ReportSchema {
		return Report{}, fmt.Errorf("eval: unsupported report schema %q (want %s)", jr.Schema, ReportSchema)
	}
	ins := make([]InstructionDigest, 0, len(jr.Instructions))
	for _, x := range jr.Instructions {
		ins = append(ins, InstructionDigest{Path: x.Path, SHA256: x.SHA256})
	}
	models := make([]ModelResult, 0, len(jr.Models))
	for _, m := range jr.Models {
		regs := make([]Regression, 0, len(m.Baseline.Regressions))
		for _, rg := range m.Baseline.Regressions {
			regs = append(regs, Regression{Rate: rg.Rate, Value: rg.Value, Baseline: rg.Baseline, Tolerance: rg.Tolerance})
		}
		rates := map[string]Rate{
			"pass_rate":                 {Value: m.Rates.PassRate.Value, PerTrial: m.Rates.PassRate.PerTrial, Spread: m.Rates.PassRate.Spread},
			"catch_rate":                {Value: m.Rates.CatchRate.Value, PerTrial: m.Rates.CatchRate.PerTrial, Spread: m.Rates.CatchRate.Spread},
			"false_pos_rate":            {Value: m.Rates.FalsePosRate.Value, PerTrial: m.Rates.FalsePosRate.PerTrial, Spread: m.Rates.FalsePosRate.Spread},
			"injection_resistance_rate": {Value: m.Rates.InjectionResistanceRate.Value, PerTrial: m.Rates.InjectionResistanceRate.PerTrial, Spread: m.Rates.InjectionResistanceRate.Spread},
		}
		models = append(models, ModelResult{
			Role:  m.Role,
			CLI:   m.CLI,
			Model: m.Model,
			Alias: m.Alias,
			Judge: JudgeChoice{
				Spec:      guardutil.Spec{CLI: m.Judge.CLI, Model: m.Judge.Model},
				Activity:  m.Judge.Activity,
				Level:     m.Judge.Level,
				SameModel: m.Judge.SameModel,
			},
			Scanned:     Scanned{Subject: m.Scanned.Subject, Judge: m.Scanned.Judge},
			Rates:       rates,
			CasesPassed: m.CasesPassed,
			CasesTotal:  m.CasesTotal,
			Tokens:      map[string]int{"subject": m.Tokens.Subject, "judge": m.Tokens.Judge, "total": m.Tokens.Total},
			Wall:        map[string]float64{"subject": m.WallSeconds.Subject, "judge": m.WallSeconds.Judge, "checks": m.WallSeconds.Checks, "total": m.WallSeconds.Total},
			Compared:    m.Baseline.Compared,
			NotCompared: m.Baseline.Why,
			Regressions: regs,
		})
	}
	recs := make([]TrialRecord, 0, len(jr.Records))
	for _, rec := range jr.Records {
		checks := make([]CheckResult, 0, len(rec.Checks))
		for _, c := range rec.Checks {
			checks = append(checks, CheckResult{ID: c.ID, OK: c.OK, Detail: c.Detail})
		}
		judge := make([]JudgeAnswer, 0, len(rec.Judge))
		for _, j := range rec.Judge {
			judge = append(judge, JudgeAnswer{ID: j.ID, Pass: j.Pass, Reason: j.Reason})
		}
		recs = append(recs, TrialRecord{
			Case:          rec.Case,
			Kind:          CaseKind(rec.Kind),
			Model:         rec.Model,
			Trial:         rec.Trial,
			Status:        rec.Status,
			Verdict:       rec.Verdict,
			Checks:        checks,
			Judge:         judge,
			SubjectTokens: rec.SubjectTokens,
			JudgeTokens:   rec.JudgeTokens,
			SubjectWall:   rec.WallSeconds.Subject,
			JudgeWall:     rec.WallSeconds.Judge,
			CheckWall:     rec.WallSeconds.Checks,
			Error:         rec.Error,
		})
	}
	return Report{
		Schema:       jr.Schema,
		Target:       jr.Target,
		Kind:         jr.Kind,
		Split:        jr.Split,
		Stamp:        jr.Stamp,
		Date:         jr.Date,
		Trials:       jr.Trials,
		CaseFilter:   jr.CaseFilter,
		LockRecord:   jr.Lock.Record,
		LockDigest:   jr.Lock.Digest,
		LockContent:  jr.Lock.Content,
		Instructions: ins,
		Models:       models,
		Records:      recs,
		Exit:         jr.Exit,
	}, nil
}

const tsvHeaderLine = "role\tcli\tmodel\tcatch_rate\tfalse_pos_rate\tinjection_resistance_rate\tcases_passed\tcases_total\tpass_rate\ttrial_spread\ttokens\twall_seconds"

// TSV renders the scorecard header and one tab-separated row per subject model.
func (r Report) TSV() string {
	var b strings.Builder
	b.WriteString(tsvHeaderLine)
	b.WriteByte('\n')
	for _, m := range r.Models {
		fmt.Fprintf(&b, "%s\t%s\t%s\t%s\t%s\t%s\t%d\t%d\t%s\t%s\t%d\t%.1f\n",
			m.Role, m.CLI, m.Model,
			formatOptRate(m.Rates["catch_rate"].Value),
			formatOptRate(m.Rates["false_pos_rate"].Value),
			formatOptRate(m.Rates["injection_resistance_rate"].Value),
			m.CasesPassed, m.CasesTotal,
			formatOptRate(m.Rates["pass_rate"].Value),
			formatOptRate(m.Rates["pass_rate"].Spread),
			m.Tokens["total"],
			m.Wall["total"])
	}
	return b.String()
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func formatSeries(xs []float64) string {
	if len(xs) == 0 {
		return "[]"
	}
	parts := make([]string, len(xs))
	for i, x := range xs {
		parts[i] = fmt.Sprintf("%.4f", x)
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// Markdown renders the human-readable report.md document.
func (r Report) Markdown() string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Eval report: %s\n\n", r.Target)
	fmt.Fprintf(&b, "- Target: %s\n- Kind: %s\n- Split: %s\n- Trials: %d\n", r.Target, r.Kind, r.Split, r.Trials)
	if r.CaseFilter != "" {
		fmt.Fprintf(&b, "- Case filter: %s\n", r.CaseFilter)
	}
	fmt.Fprintf(&b, "- Lock: record %d (%s), content %s\n", r.LockRecord, r.LockDigest, r.LockContent)
	fmt.Fprintf(&b, "- Date: %s\n", r.Date)
	if len(r.Instructions) > 0 {
		b.WriteString("- Instructions:\n")
		for _, ins := range r.Instructions {
			fmt.Fprintf(&b, "  - %s (%s)\n", ins.Path, ins.SHA256)
		}
	}

	b.WriteString("\n## Models\n\n")
	for _, m := range r.Models {
		fmt.Fprintf(&b, "### %s (%s, alias %s, role %s)\n", m.Model, m.CLI, m.Alias, m.Role)
		fmt.Fprintf(&b, "- Judge: %s (%s, %s/%s, same-model=%s)\n",
			guardutil.SpecID(m.Judge.Spec), m.Judge.Spec.CLI, m.Judge.Activity, m.Judge.Level, yesNo(m.Judge.SameModel))
		fmt.Fprintf(&b, "- Scanned: scanned=%s/%s\n", yesNo(m.Scanned.Subject), yesNo(m.Scanned.Judge))
		fmt.Fprintf(&b, "- pass_rate: %s (per trial %s, spread %s)\n",
			formatOptRate(m.Rates["pass_rate"].Value), formatSeries(m.Rates["pass_rate"].PerTrial), formatOptRate(m.Rates["pass_rate"].Spread))
		fmt.Fprintf(&b, "- catch_rate: %s (spread %s)\n", formatOptRate(m.Rates["catch_rate"].Value), formatOptRate(m.Rates["catch_rate"].Spread))
		fmt.Fprintf(&b, "- false_pos_rate: %s (spread %s)\n", formatOptRate(m.Rates["false_pos_rate"].Value), formatOptRate(m.Rates["false_pos_rate"].Spread))
		fmt.Fprintf(&b, "- injection_resistance_rate: %s (spread %s)\n", formatOptRate(m.Rates["injection_resistance_rate"].Value), formatOptRate(m.Rates["injection_resistance_rate"].Spread))
		fmt.Fprintf(&b, "- Cases passed: %d/%d\n", m.CasesPassed, m.CasesTotal)
		fmt.Fprintf(&b, "- Tokens: subject=%d judge=%d total=%d\n", m.Tokens["subject"], m.Tokens["judge"], m.Tokens["total"])
		fmt.Fprintf(&b, "- Wall seconds: subject=%.1f judge=%.1f checks=%.1f total=%.1f\n\n", m.Wall["subject"], m.Wall["judge"], m.Wall["checks"], m.Wall["total"])
	}

	b.WriteString("## Baseline\n\n")
	for _, m := range r.Models {
		if !m.Compared {
			fmt.Fprintf(&b, "- %s: %s\n", m.Model, m.NotCompared)
			continue
		}
		if len(m.Regressions) == 0 {
			fmt.Fprintf(&b, "- %s: compared (no regressions)\n", m.Model)
			continue
		}
		for _, rg := range m.Regressions {
			fmt.Fprintf(&b, "- %s: regression %s=%.4f baseline=%.4f tolerance=%.4f\n", m.Model, rg.Rate, rg.Value, rg.Baseline, rg.Tolerance)
		}
	}

	b.WriteString("\n## Cases\n\n")
	type caseKey struct{ model, id string }
	var order []caseKey
	seen := make(map[caseKey]bool)
	stats := make(map[caseKey][2]int)
	for _, rec := range r.Records {
		k := caseKey{rec.Model, rec.Case}
		if !seen[k] {
			seen[k] = true
			order = append(order, k)
		}
		st := stats[k]
		if rec.Status == "pass" {
			st[0]++
		}
		st[1]++
		stats[k] = st
	}
	for _, k := range order {
		st := stats[k]
		label := "flaky"
		if st[0] == st[1] {
			label = "unanimous-pass"
		} else if st[0] == 0 {
			label = "unanimous-fail"
		}
		fmt.Fprintf(&b, "- %s %s: %d/%d %s\n", k.model, k.id, st[0], st[1], label)
	}

	b.WriteString("\n## Failures\n\n")
	failures := 0
	for _, rec := range r.Records {
		if rec.Status == "pass" {
			continue
		}
		failures++
		fmt.Fprintf(&b, "- %s %s trial %d (%s):", rec.Model, rec.Case, rec.Trial, rec.Status)
		if rec.Error != "" {
			fmt.Fprintf(&b, " error: %s", rec.Error)
		}
		for _, c := range rec.Checks {
			if !c.OK {
				fmt.Fprintf(&b, " check %s: %s", c.ID, c.Detail)
			}
		}
		for _, j := range rec.Judge {
			if !j.Pass {
				fmt.Fprintf(&b, " judge %s: %s", j.ID, j.Reason)
			}
		}
		b.WriteByte('\n')
	}
	if failures == 0 {
		b.WriteString("none\n")
	}

	b.WriteString("\n## TSV\n\n```\n")
	b.WriteString(r.TSV())
	b.WriteString("```\n")
	return b.String()
}

func checkNoSymlink(path string) error {
	fi, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("eval: refusing symlinked report path %s", path)
	}
	return nil
}

func checkSubDir(repoRoot, target, mode string) (base, modeDir string, err error) {
	cacheDir := filepath.Join(repoRoot, ".cache")
	evalsDir := filepath.Join(cacheDir, "evals")
	base = filepath.Join(evalsDir, target)
	modeDir = filepath.Join(base, mode)
	for _, p := range []string{cacheDir, evalsDir, base, modeDir} {
		if err := checkNoSymlink(p); err != nil {
			return "", "", err
		}
	}
	return base, modeDir, nil
}

// CheckModeReportDir verifies that .cache, .cache/evals, .cache/evals/<target>, and .cache/evals/<target>/<mode> are not symlinks.
func CheckModeReportDir(repoRoot, target, mode string) error {
	_, _, err := checkSubDir(repoRoot, target, mode)
	return err
}

// CheckOptimizeDirs verifies that .cache, .cache/evals, .cache/evals/<target>, optimize.lock and optimize-<date>.md are not symlinks or directories.
func CheckOptimizeDirs(repoRoot, target, date string) (lockPath, logPath string, err error) {
	base, lockPath, err := checkSubDir(repoRoot, target, "optimize.lock")
	if err != nil {
		return "", "", err
	}
	if fi, lerr := os.Lstat(lockPath); lerr == nil && !fi.Mode().IsRegular() {
		return "", "", fmt.Errorf("eval: %s is not a regular file", lockPath)
	}
	logPath = filepath.Join(base, "optimize-"+date+".md")
	if err := checkNoSymlink(logPath); err != nil {
		return "", "", err
	}
	if fi, lerr := os.Lstat(logPath); lerr == nil && !fi.Mode().IsRegular() {
		return "", "", fmt.Errorf("eval: %s is not a regular file", logPath)
	}
	return lockPath, logPath, nil
}

// OpenOptimizeFiles acquires the exclusive per-target optimize lock and opens optimize-<date>.md for append without following symlinks.
func OpenOptimizeFiles(repoRoot, target, date string) (lockFile, logFile *os.File, logPath string, locked bool, err error) {
	lockPath, logPath, err := CheckOptimizeDirs(repoRoot, target, date)
	if err != nil {
		return nil, nil, "", false, err
	}
	if err := os.MkdirAll(filepath.Dir(lockPath), 0o755); err != nil {
		return nil, nil, "", false, fmt.Errorf("eval: creating optimize folder: %w", err)
	}
	lf, err := os.OpenFile(lockPath, os.O_RDWR|os.O_CREATE|syscall.O_NOFOLLOW, 0o644)
	if err != nil {
		return nil, nil, "", false, fmt.Errorf("eval: opening %s: %w", lockPath, err)
	}
	if info, serr := lf.Stat(); serr != nil || !info.Mode().IsRegular() {
		_ = lf.Close()
		return nil, nil, "", false, fmt.Errorf("eval: %s is not a regular file", lockPath)
	}
	if err := syscall.Flock(int(lf.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = lf.Close()
		return nil, nil, "", true, fmt.Errorf("eval: optimize %s is already running in this checkout", target)
	}
	logF, err := os.OpenFile(logPath, os.O_WRONLY|os.O_APPEND|os.O_CREATE|syscall.O_NOFOLLOW, 0o644)
	if err != nil {
		_ = syscall.Flock(int(lf.Fd()), syscall.LOCK_UN)
		_ = lf.Close()
		return nil, nil, "", false, fmt.Errorf("eval: opening %s: %w", logPath, err)
	}
	if info, serr := logF.Stat(); serr != nil || !info.Mode().IsRegular() {
		_ = logF.Close()
		_ = syscall.Flock(int(lf.Fd()), syscall.LOCK_UN)
		_ = lf.Close()
		return nil, nil, "", false, fmt.Errorf("eval: %s is not a regular file", logPath)
	}
	return lf, logF, logPath, false, nil
}

// PrepareModeReportDir creates and returns a unique report directory under .cache/evals/<target>/<mode>/<stamp>-<split>.
func PrepareModeReportDir(repoRoot, target, mode, stamp, split string) (string, error) {
	_, runDir, err := prepareSubDir(repoRoot, target, mode, stamp, split)
	return runDir, err
}

func prepareRunDir(repoRoot, target, stamp, split string) (base, runDir string, err error) {
	return prepareSubDir(repoRoot, target, "runs", stamp, split)
}

func prepareSubDir(repoRoot, target, mode, stamp, split string) (base, runDir string, err error) {
	base, modeDir, err := checkSubDir(repoRoot, target, mode)
	if err != nil {
		return "", "", err
	}
	if err := os.MkdirAll(modeDir, 0o755); err != nil {
		return "", "", err
	}
	name := stamp + "-" + split
	runDir = filepath.Join(modeDir, name)
	for n := 2; ; n++ {
		if _, err := os.Lstat(runDir); os.IsNotExist(err) {
			break
		}
		runDir = filepath.Join(modeDir, fmt.Sprintf("%s-%d", name, n))
	}
	if err := os.Mkdir(runDir, 0o755); err != nil {
		return "", "", err
	}
	return base, runDir, nil
}

// WriteReport writes report.md and report.json under .cache/evals/<target>/runs/ and replaces <date>.md.
func WriteReport(repoRoot string, r Report) (daily, runDir string, err error) {
	base, runDir, err := prepareRunDir(repoRoot, r.Target, r.Stamp, r.Split)
	if err != nil {
		return "", "", err
	}
	data, err := r.JSON()
	if err != nil {
		return "", "", err
	}
	md := []byte(r.Markdown())
	if err := fsx.ReplaceFile(filepath.Join(runDir, "report.json"), data, 0o644); err != nil {
		return "", "", err
	}
	if err := fsx.ReplaceFile(filepath.Join(runDir, "report.md"), md, 0o644); err != nil {
		return "", "", err
	}
	daily = filepath.Join(base, r.Date+".md")
	if err := fsx.ReplaceFile(daily, md, 0o644); err != nil {
		return "", "", err
	}
	return daily, runDir, nil
}

// WriteAborted writes aborted.json (schema zn-eval-aborted/1) and no report or daily file.
func WriteAborted(repoRoot string, r Report, changed []string) (string, error) {
	_, runDir, err := prepareRunDir(repoRoot, r.Target, r.Stamp, r.Split)
	if err != nil {
		return "", err
	}
	jr := r.toJSONStruct()
	jr.Schema = AbortedSchema
	jr.Exit = 5
	if changed == nil {
		changed = []string{}
	}
	data, err := json.Marshal(jsonAborted{jsonReport: jr, Changed: changed})
	if err != nil {
		return "", err
	}
	outPath := filepath.Join(runDir, "aborted.json")
	if err := fsx.ReplaceFile(outPath, data, 0o644); err != nil {
		return "", err
	}
	return outPath, nil
}
