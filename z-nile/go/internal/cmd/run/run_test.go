package run_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	cmdrun "znile/internal/cmd/run"
	"znile/internal/proc"
)

func TestParseArgs(t *testing.T) {
	t.Parallel()

	p, err := cmdrun.ParseArgs([]string{"echo", "hello"})
	if err != nil {
		t.Fatalf("ParseArgs defaults: %v", err)
	}
	if p.TimeSec != cmdrun.DefaultTime || p.CPUSec != cmdrun.DefaultTime || p.ReportPath != "" || strings.Join(p.Command, " ") != "echo hello" {
		t.Fatalf("unexpected defaults: %+v", p)
	}

	p2, err := cmdrun.ParseArgs([]string{"--time", "12", "--cpu", "7", "--report", "/tmp/x.txt", "--", "sh", "-c", "true"})
	if err != nil {
		t.Fatalf("ParseArgs full: %v", err)
	}
	if p2.TimeSec != 12 || p2.CPUSec != 7 || p2.ReportPath != "/tmp/x.txt" || strings.Join(p2.Command, " ") != "sh -c true" {
		t.Fatalf("unexpected full: %+v", p2)
	}

	pBound, err := cmdrun.ParseArgs([]string{"--time", "1", "--cpu", "3600", "--", "true"})
	if err != nil || pBound.TimeSec != 1 || pBound.CPUSec != 3600 {
		t.Fatalf("boundary limits: %+v err=%v", pBound, err)
	}

	pFlagStop, err := cmdrun.ParseArgs([]string{"cmd", "--time", "99999"})
	if err != nil || pFlagStop.TimeSec != cmdrun.DefaultTime || strings.Join(pFlagStop.Command, " ") != "cmd --time 99999" {
		t.Fatalf("options after command should pass through: %+v err=%v", pFlagStop, err)
	}

	bad := []struct {
		args []string
		want string
	}{
		{nil, "no command given"},
		{[]string{"--"}, "no command given"},
		{[]string{"--time"}, "--time needs a whole number of seconds"},
		{[]string{"--time", "abc", "--", "true"}, "--time needs a whole number of seconds"},
		{[]string{"--time", "-5", "--", "true"}, "--time needs a whole number of seconds"},
		{[]string{"--time", "0", "--", "true"}, "--time must be 1..129600 seconds (got 0)"},
		{[]string{"--time", "129601", "--", "true"}, "--time must be 1..129600 seconds (got 129601)"},
		{[]string{"--time", "5", "--time", "6", "--", "true"}, "--time given twice"},
		{[]string{"--cpu"}, "--cpu needs a whole number of seconds"},
		{[]string{"--cpu", "0", "--", "true"}, "--cpu must be 1..3600 seconds (got 0)"},
		{[]string{"--cpu", "3601", "--", "true"}, "--cpu must be 1..3600 seconds (got 3601)"},
		{[]string{"--cpu", "5", "--cpu", "6", "--", "true"}, "--cpu given twice"},
		{[]string{"--report"}, "--report needs a path"},
		{[]string{"--report", "", "--", "true"}, "--report needs a path"},
		{[]string{"--report", "a", "--report", "b", "--", "true"}, "--report given twice"},
		{[]string{"--bogus", "--", "true"}, "unknown option --bogus"},
	}
	for _, tc := range bad {
		if _, err := cmdrun.ParseArgs(tc.args); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("ParseArgs(%v): err=%v, want %q", tc.args, err, tc.want)
		}
	}
}

func TestFormatUsageAndEffectiveCPU(t *testing.T) {
	t.Parallel()

	u := cmdrun.FormatUsage("no command given")
	want := "bounded: no command given\nusage: zn run [--time S] [--cpu S] [--report FILE] [--] <command> [args...] (S: whole seconds, --time 1..129600, default 60)\n"
	if u != want {
		t.Fatalf("FormatUsage = %q, want %q", u, want)
	}

	eff, warn := cmdrun.EffectiveCPU(60, 25, true)
	if eff != 25 || warn != "bounded: the caller's CPU limit of 25 s is lower than --cpu 60: it stays\n" {
		t.Fatalf("EffectiveCPU lower = (%d, %q)", eff, warn)
	}
	effEq, warnEq := cmdrun.EffectiveCPU(25, 25, true)
	if effEq != 25 || warnEq != "" {
		t.Fatalf("EffectiveCPU equal = (%d, %q)", effEq, warnEq)
	}
	effInf, warnInf := cmdrun.EffectiveCPU(60, 0, false)
	if effInf != 60 || warnInf != "" {
		t.Fatalf("EffectiveCPU unlimited = (%d, %q)", effInf, warnInf)
	}
}

func TestRunHelp(t *testing.T) {
	t.Parallel()
	for _, flag := range []string{"-h", "--help"} {
		p, err := cmdrun.ParseArgs([]string{flag})
		if err != nil || !p.Help {
			t.Fatalf("ParseArgs([%s]) = (%+v, %v), want Help=true", flag, p, err)
		}
		var out, errOut bytes.Buffer
		code := cmdrun.Run(context.Background(), []string{flag}, cmdrun.Options{Stdout: &out, Stderr: &errOut})
		if code != 0 || !strings.Contains(out.String(), "usage: zn run") || errOut.Len() != 0 {
			t.Fatalf("Run([%s]): code=%d out=%q err=%q", flag, code, out.String(), errOut.String())
		}
	}
	pAfterDash, err := cmdrun.ParseArgs([]string{"--time", "10", "--", "echo", "--help"})
	if err != nil || pAfterDash.Help || strings.Join(pAfterDash.Command, " ") != "echo --help" {
		t.Fatalf("ParseArgs after -- = (%+v, %v)", pAfterDash, err)
	}
	pAfterCmd, err := cmdrun.ParseArgs([]string{"echo", "-h"})
	if err != nil || pAfterCmd.Help || strings.Join(pAfterCmd.Command, " ") != "echo -h" {
		t.Fatalf("ParseArgs after command = (%+v, %v)", pAfterCmd, err)
	}
}

func TestClassifyExit(t *testing.T) {
	t.Parallel()

	// Priority: Signalled > StarterGone > TimedOut > CPU > normal
	c1 := cmdrun.ClassifyExit(cmdrun.ClassifyInput{Command: "x", Signalled: int(syscall.SIGINT), StarterGone: true, TimedOut: true})
	if c1.ExitCode != 130 || c1.Stderr != "" {
		t.Fatalf("signalled priority = %+v", c1)
	}
	c2 := cmdrun.ClassifyExit(cmdrun.ClassifyInput{Command: "x", StarterGone: true, TimedOut: true})
	if c2.ExitCode != cmdrun.ExitStarterGone || c2.Stderr != "bounded: the process that started it is gone: stopped: x\n" {
		t.Fatalf("starter-gone = %+v", c2)
	}
	c3 := cmdrun.ClassifyExit(cmdrun.ClassifyInput{Command: "x", TimedOut: true, TimeSec: 15})
	if c3.ExitCode != cmdrun.ExitTimeout || c3.Stderr != "bounded: stopped at the wall-clock limit (--time 15 s): x\n" {
		t.Fatalf("timed-out = %+v", c3)
	}
	c4 := cmdrun.ClassifyExit(cmdrun.ClassifyInput{Command: "x", ExitCode: 1, EffectiveCPU: 10, CPUSeconds: 9.0})
	if c4.ExitCode != cmdrun.ExitCPULimit || c4.Stderr != "bounded: stopped at the CPU limit (--cpu 10 s, used 9.0 s): x\n" {
		t.Fatalf("cpu exit 1 = %+v", c4)
	}
	c5 := cmdrun.ClassifyExit(cmdrun.ClassifyInput{Command: "x", ExitCode: 128 + int(syscall.SIGXCPU), EffectiveCPU: 10, CPUSeconds: 9.5})
	if c5.ExitCode != cmdrun.ExitCPULimit || !strings.Contains(c5.Stderr, "stopped at the CPU limit") {
		t.Fatalf("cpu sigxcpu = %+v", c5)
	}
	c6 := cmdrun.ClassifyExit(cmdrun.ClassifyInput{Command: "x", ExitCode: 4, EffectiveCPU: 10, CPUSeconds: 9.1})
	if c6.ExitCode != 4 || c6.Stderr != "bounded: note: the command and its children used 9.1 s of CPU (limit 10 s per process)\n" {
		t.Fatalf("cpu note = %+v", c6)
	}
	c7 := cmdrun.ClassifyExit(cmdrun.ClassifyInput{Command: "x", ExitCode: 0, EffectiveCPU: 10, CPUSeconds: 9.9})
	if c7.ExitCode != 0 || c7.Stderr != "" {
		t.Fatalf("exit 0 near cpu limit = %+v", c7)
	}
}

func TestFormatAndAppendBuffer(t *testing.T) {
	t.Parallel()

	row := cmdrun.FormatBufferRow(cmdrun.BufferRow{
		MS:      1700000000123,
		Kind:    "run\t1",
		Phase:   "test",
		Subject: "a\nb\rc",
		WallSec: 1.2346,
		CPUSec:  0.5,
		ID:      "c0521",
		Branch:  "HEAD",
		Head:    "abc123",
	})
	cols := strings.Split(row, "\t")
	if len(cols) != 14 {
		t.Fatalf("cols=%d (%q)", len(cols), row)
	}
	if cols[0] != "1700000000123" || cols[1] != "run 1" || cols[2] != "test" || cols[3] != "a b c" ||
		cols[4] != "1.235" || cols[5] != "0.500" || cols[6] != "" || cols[7] != "1.235" ||
		cols[8] != "" || cols[9] != "" || cols[10] != "tokens,ai" || cols[11] != "c0521" ||
		cols[12] != "" || cols[13] != "abc123" {
		t.Fatalf("unexpected cols: %q", cols)
	}

	profRow := cmdrun.FormatBufferRow(cmdrun.BufferRow{
		MS:          1700000000123,
		Kind:        "run",
		Phase:       "test",
		Subject:     "profiled",
		WallSec:     1.0,
		CPUSec:      0.2,
		ID:          "c0521",
		Branch:      "R0010/1/c0521",
		Head:        "abc123",
		WorkProfile: "fast\t1",
	})
	profCols := strings.Split(profRow, "\t")
	if len(profCols) != 15 || profCols[14] != "fast 1" {
		t.Fatalf("profiled row cols=%d (%q), want 15 ending in \"fast 1\"", len(profCols), profRow)
	}

	dir := t.TempDir()
	if err := cmdrun.AppendBuffer(dir, cmdrun.BufferRow{MS: 1, Kind: "run", Phase: "other", Subject: "run", ID: "c0521", Branch: "main", Head: "h1"}); err != nil {
		t.Fatalf("AppendBuffer: %v", err)
	}
	b, err := os.ReadFile(filepath.Join(dir, ".cache", "measure.tsv"))
	if err != nil || !strings.HasSuffix(string(b), "\n") {
		t.Fatalf("read measure.tsv: %q err=%v", string(b), err)
	}

	// Refuses symlinked .cache
	symRoot := t.TempDir()
	target := t.TempDir()
	if err := os.Symlink(target, filepath.Join(symRoot, ".cache")); err != nil {
		t.Fatal(err)
	}
	if err := cmdrun.AppendBuffer(symRoot, cmdrun.BufferRow{MS: 1, Kind: "run"}); err == nil {
		t.Fatal("expected AppendBuffer to refuse symlinked .cache")
	}
}

func TestRunPathHygieneFocusAndStartErrors(t *testing.T) {
	t.Parallel()

	// Empty PATH + absolute HOME -> PATH=<home>/.rokit/bin (no trailing ':')
	var gotEnv []string
	var errBuf bytes.Buffer
	code := cmdrun.Run(context.Background(), []string{"--time", "5", "--", "true"}, cmdrun.Options{
		Dir:    t.TempDir(),
		Env:    []string{"HOME=/abs/home", "PATH=", "ZN_MEASURED=1"},
		Stderr: &errBuf,
		Runner: func(_ context.Context, _ string, _ []string, opts proc.RunOptions) (proc.RunResult, error) {
			gotEnv = opts.Env
			return proc.RunResult{ExitCode: 0}, nil
		},
	})
	if code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errBuf.String())
	}
	var gotPath string
	for _, kv := range gotEnv {
		if v, ok := strings.CutPrefix(kv, "PATH="); ok {
			gotPath = v
		}
	}
	if gotPath != "/abs/home/.rokit/bin" {
		t.Fatalf("PATH=%q, want /abs/home/.rokit/bin", gotPath)
	}

	// Relative HOME does not prepend to PATH
	var gotEnvRel []string
	cmdrun.Run(context.Background(), []string{"--time", "5", "--", "true"}, cmdrun.Options{
		Dir: t.TempDir(),
		Env: []string{"HOME=relative/home", "PATH=/usr/bin", "ZN_MEASURED=1"},
		Runner: func(_ context.Context, _ string, _ []string, opts proc.RunOptions) (proc.RunResult, error) {
			gotEnvRel = opts.Env
			return proc.RunResult{ExitCode: 0}, nil
		},
	})
	for _, kv := range gotEnvRel {
		if v, ok := strings.CutPrefix(kv, "PATH="); ok && v != "/usr/bin" {
			t.Fatalf("relative HOME modified PATH to %q", v)
		}
	}

	// Focus fallback when ZN_MEASURE_ID is unset
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".cache"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".cache", "tracker-focus"), []byte("  c0521  \n"), 0o644); err != nil {
		t.Fatal(err)
	}
	codeF := cmdrun.Run(context.Background(), []string{"--time", "5", "--", "true"}, cmdrun.Options{
		Dir: root,
		Env: []string{"ZN_MEASURED="},
		GitTop: func(string, []string) (string, string, string, bool) {
			return root, "R0265/1/c0521", "deadbeef", true
		},
		Runner: func(_ context.Context, _ string, _ []string, _ proc.RunOptions) (proc.RunResult, error) {
			return proc.RunResult{ExitCode: 0, Timing: proc.Timing{Wall: 100 * time.Millisecond}}, nil
		},
	})
	if codeF != 0 {
		t.Fatalf("focus run code=%d", codeF)
	}
	mb, err := os.ReadFile(filepath.Join(root, ".cache", "measure.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	cols := strings.Split(strings.TrimSuffix(string(mb), "\n"), "\t")
	if len(cols) != 14 || cols[11] != "c0521" || cols[12] != "R0265/1/c0521" || cols[13] != "deadbeef" {
		t.Fatalf("focus measure cols = %q", cols)
	}

	// The one row a caller asks of its own zn run (ZN_RUN_ROW: the gate's kind test and its subject) is written with the
	// run's own branch and head, "-" asks for none (--plan), and the variable never reaches the command, so a zn run below
	// (a spec's fixture ./zn run) is measured as a plain zn run however the ZN_MEASURE_* labels above it read (c0521).
	gateRoot := t.TempDir()
	if err := os.MkdirAll(filepath.Join(gateRoot, ".cache"), 0o755); err != nil {
		t.Fatal(err)
	}
	gateTop := func(string, []string) (string, string, string, bool) { return gateRoot, "", "cafef00d", true }
	var childEnv []string
	capture := func(_ context.Context, _ string, _ []string, opts proc.RunOptions) (proc.RunResult, error) {
		childEnv = opts.Env
		return proc.RunResult{ExitCode: 0, Timing: proc.Timing{Wall: 50 * time.Millisecond}}, nil
	}
	ambient := []string{"ZN_MEASURED=", "ZN_MEASURE_BUFFER=1", "ZN_MEASURE_KIND=test", "ZN_MEASURE_PHASE=test",
		"ZN_MEASURE_SUBJECT=affected", "ZN_MEASURE_ID=c0524"}
	runWith := func(env []string) {
		t.Helper()
		if c := cmdrun.Run(context.Background(), []string{"--time", "5", "--", "true"}, cmdrun.Options{
			Dir: gateRoot, Env: env, GitTop: gateTop, Runner: capture,
		}); c != 0 {
			t.Fatalf("run code=%d", c)
		}
		if slices.ContainsFunc(childEnv, func(e string) bool { return strings.HasPrefix(e, cmdrun.OwnRowVar+"=") }) {
			t.Fatalf("%s reached the command: %q", cmdrun.OwnRowVar, childEnv)
		}
	}
	measurePath := filepath.Join(gateRoot, ".cache", "measure.tsv")
	runWith(append(slices.Clone(ambient), cmdrun.OwnRowVar+"=-"))
	if _, err := os.Stat(measurePath); !os.IsNotExist(err) {
		t.Fatalf("a run asked for no row got one (%v)", err)
	}
	runWith(append(slices.Clone(ambient), cmdrun.OwnRowVar+"=test\ttest\taffected"))
	gb, err := os.ReadFile(measurePath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(gb), "\ttest\ttest\taffected\t") || !strings.HasSuffix(string(gb), "\tc0524\t\tcafef00d\n") {
		t.Fatalf("gate row = %q", gb)
	}
	if !slices.Contains(childEnv, "ZN_MEASURE_KIND=test") || !slices.Contains(childEnv, "ZN_MEASURE_SUBJECT=affected") {
		t.Fatalf("the gate's command lacks its labels: %q", childEnv)
	}
	if err := os.Remove(measurePath); err != nil {
		t.Fatal(err)
	}
	runWith(ambient)
	ib, err := os.ReadFile(measurePath)
	if err != nil {
		t.Fatal(err)
	}
	if cols := strings.Split(strings.TrimSuffix(string(ib), "\n"), "\t"); len(cols) < 4 || cols[1] != "run" || cols[2] != "other" || cols[3] != "run" {
		t.Fatalf("a run under ambient labels = %q, want a plain run row", ib)
	}

	// Runner start error -> 127 on ErrNotFound, 126 on other error
	var e127 bytes.Buffer
	c127 := cmdrun.Run(context.Background(), []string{"--time", "5", "--", "missing"}, cmdrun.Options{
		Env:    []string{"ZN_MEASURED=1"},
		Stderr: &e127,
		Runner: func(context.Context, string, []string, proc.RunOptions) (proc.RunResult, error) {
			return proc.RunResult{}, exec.ErrNotFound
		},
	})
	if c127 != 127 || !strings.Contains(e127.String(), "bounded: cannot run missing:") {
		t.Fatalf("ErrNotFound -> (%d, %q)", c127, e127.String())
	}
	var e126 bytes.Buffer
	c126 := cmdrun.Run(context.Background(), []string{"--time", "5", "--", "noperm"}, cmdrun.Options{
		Env:    []string{"ZN_MEASURED=1"},
		Stderr: &e126,
		Runner: func(context.Context, string, []string, proc.RunOptions) (proc.RunResult, error) {
			return proc.RunResult{}, errors.New("permission denied")
		},
	})
	if c126 != 126 || !strings.Contains(e126.String(), "bounded: cannot run noperm:") {
		t.Fatalf("other error -> (%d, %q)", c126, e126.String())
	}

	// ZN_RUN_RECORD fallback creates zn-run-<pid>.txt
	tmpRec := t.TempDir()
	codeRec := cmdrun.Run(context.Background(), []string{"--time", "5", "--", "true"}, cmdrun.Options{
		Dir: tmpRec,
		Env: []string{"TMPDIR=" + tmpRec, "ZN_RUN_RECORD=1", "ZN_MEASURED="},
		GitTop: func(string, []string) (string, string, string, bool) {
			return "", "", "", false
		},
		Runner: func(context.Context, string, []string, proc.RunOptions) (proc.RunResult, error) {
			return proc.RunResult{ExitCode: 0, Timing: proc.Timing{Wall: 12 * time.Millisecond}}, nil
		},
	})
	if codeRec != 0 {
		t.Fatalf("ZN_RUN_RECORD code=%d", codeRec)
	}
	matches, _ := filepath.Glob(filepath.Join(tmpRec, "zn-run-*.txt"))
	if len(matches) != 1 {
		t.Fatalf("expected 1 zn-run-*.txt, got %v", matches)
	}
	rb, _ := os.ReadFile(matches[0])
	if !regexp.MustCompile(`^wall=\d+\.\d{3} cpu=\d+\.\d{3}\n$`).Match(rb) {
		t.Fatalf("report contents = %q", string(rb))
	}
}

func TestRunDirectExecPathResolution(t *testing.T) {
	t.Parallel()

	base := t.TempDir()
	home := filepath.Join(base, "home")
	rokitBin := filepath.Join(home, ".rokit", "bin")
	if err := os.MkdirAll(rokitBin, 0o755); err != nil {
		t.Fatal(err)
	}
	toolPath := filepath.Join(rokitBin, "rokit-only-tool-c0521")
	if err := os.WriteFile(toolPath, []byte("#!/bin/sh\necho rokit-tool-ran\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Direct-exec branch (effective == inherited) finds $HOME/.rokit/bin tool with PATH=/usr/bin:/bin
	var out, errBuf bytes.Buffer
	code := cmdrun.Run(context.Background(), []string{"--time", "10", "--cpu", "10", "--", "rokit-only-tool-c0521"}, cmdrun.Options{
		Dir:         base,
		Env:         []string{"HOME=" + home, "PATH=/usr/bin:/bin", "ZN_MEASURED=1"},
		Stdout:      &out,
		Stderr:      &errBuf,
		GetCPULimit: func() (uint64, bool) { return 10, true },
	})
	if code != 0 || out.String() != "rokit-tool-ran\n" {
		t.Fatalf("direct-exec rokit tool = (%d, out=%q, err=%q), want (0, rokit-tool-ran)", code, out.String(), errBuf.String())
	}

	// Non-executable 0o644 tool on PATH exits 126
	nonExecDir := filepath.Join(base, "noexec")
	if err := os.MkdirAll(nonExecDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nonExecDir, "noexec-tool-c0521"), []byte("#!/bin/sh\necho nope\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var neErr bytes.Buffer
	codeNE := cmdrun.Run(context.Background(), []string{"--time", "10", "--cpu", "10", "--", "noexec-tool-c0521"}, cmdrun.Options{
		Dir:         base,
		Env:         []string{"PATH=" + nonExecDir + ":/usr/bin:/bin", "ZN_MEASURED=1"},
		Stderr:      &neErr,
		GetCPULimit: func() (uint64, bool) { return 10, true },
	})
	if codeNE != 126 || !strings.Contains(neErr.String(), "bounded: cannot run noexec-tool-c0521:") {
		t.Fatalf("non-executable tool = (%d, %q), want 126", codeNE, neErr.String())
	}

	// Non-executable earlier on PATH is skipped when later PATH entry is executable
	if err := os.WriteFile(filepath.Join(nonExecDir, "rokit-only-tool-c0521"), []byte("#!/bin/sh\necho shadow\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var shadowOut, shadowErr bytes.Buffer
	codeShadow := cmdrun.Run(context.Background(), []string{"--time", "10", "--cpu", "10", "--", "rokit-only-tool-c0521"}, cmdrun.Options{
		Dir:         base,
		Env:         []string{"PATH=" + nonExecDir + ":" + rokitBin + ":/usr/bin:/bin", "ZN_MEASURED=1"},
		Stdout:      &shadowOut,
		Stderr:      &shadowErr,
		GetCPULimit: func() (uint64, bool) { return 10, true },
	})
	if codeShadow != 0 || shadowOut.String() != "rokit-tool-ran\n" {
		t.Fatalf("skip non-exec PATH entry = (%d, out=%q, err=%q)", codeShadow, shadowOut.String(), shadowErr.String())
	}

	// Empty PATH searches zero directories (never defaults to '.')
	workDir := filepath.Join(base, "work")
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workDir, "cwd-tool"), []byte("#!/bin/sh\necho from-cwd\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	var emptyPathErr bytes.Buffer
	codeEP := cmdrun.Run(context.Background(), []string{"--time", "10", "--cpu", "10", "--", "cwd-tool"}, cmdrun.Options{
		Dir:         workDir,
		Env:         []string{"PATH=", "ZN_MEASURED=1"},
		Stderr:      &emptyPathErr,
		GetCPULimit: func() (uint64, bool) { return 10, true },
	})
	if codeEP != 127 {
		t.Fatalf("empty PATH cwd-tool = (%d, %q), want 127", codeEP, emptyPathErr.String())
	}

	// Relative slash path resolves against Options.Dir
	var relOut, relErr bytes.Buffer
	codeRel := cmdrun.Run(context.Background(), []string{"--time", "10", "--cpu", "10", "--", "./cwd-tool"}, cmdrun.Options{
		Dir:         workDir,
		Env:         []string{"PATH=/usr/bin:/bin", "ZN_MEASURED=1"},
		Stdout:      &relOut,
		Stderr:      &relErr,
		GetCPULimit: func() (uint64, bool) { return 10, true },
	})
	if codeRel != 0 || relOut.String() != "from-cwd\n" {
		t.Fatalf("relative slash command = (%d, out=%q, err=%q)", codeRel, relOut.String(), relErr.String())
	}
}

func TestClassifyExitProvenanceAndBoundaries(t *testing.T) {
	t.Parallel()

	// singleProcessCPULimit exact boundaries via CommandKindRokitShim:
	// upperCPU = max(1.5*eff, eff+1.0); wall bound = wall*1.15 + 0.05 (skipped when wall <= 0).
	cases := []struct {
		name     string
		kind     cmdrun.CommandKind
		eff      int
		cpu      float64
		wall     float64
		wantCode int
	}{
		// eff=1 -> upperCPU = max(1.5, 2.0) = 2.0
		{name: "eff+1.0 inclusive", kind: cmdrun.CommandKindRokitShim, eff: 1, cpu: 2.0, wall: 2.0, wantCode: cmdrun.ExitCPULimit},
		{name: "eff+1.0 exceeded", kind: cmdrun.CommandKindRokitShim, eff: 1, cpu: 2.01, wall: 2.0, wantCode: 1},
		// eff=10 -> upperCPU = max(15.0, 11.0) = 15.0
		{name: "1.5*eff inclusive", kind: cmdrun.CommandKindRokitShim, eff: 10, cpu: 15.0, wall: 15.0, wantCode: cmdrun.ExitCPULimit},
		{name: "1.5*eff exceeded", kind: cmdrun.CommandKindRokitShim, eff: 10, cpu: 15.01, wall: 15.0, wantCode: 1},
		// wall=10.0, eff=12 -> 0.9*12=10.8, upperCPU=18.0, wall bound ~11.55
		{name: "wall*1.15+0.05 inclusive", kind: cmdrun.CommandKindRokitShim, eff: 12, cpu: 11.54, wall: 10.0, wantCode: cmdrun.ExitCPULimit},
		{name: "wall*1.15+0.05 exceeded", kind: cmdrun.CommandKindRokitShim, eff: 12, cpu: 11.56, wall: 10.0, wantCode: 1},
		// Legacy CommandKindUnknown with WallSeconds > 0 still checks singleProcessCPULimit.
		{name: "unknown within bounds", kind: cmdrun.CommandKindUnknown, eff: 10, cpu: 10.0, wall: 10.0, wantCode: cmdrun.ExitCPULimit},
		{name: "unknown over upperCPU", kind: cmdrun.CommandKindUnknown, eff: 10, cpu: 15.01, wall: 20.0, wantCode: 1},
		{name: "unknown over wall bound", kind: cmdrun.CommandKindUnknown, eff: 12, cpu: 11.56, wall: 10.0, wantCode: 1},
		// Negative wall skips wall comparison like wall == 0.
		{name: "negative wall skipped", kind: cmdrun.CommandKindRokitShim, eff: 10, cpu: 10.0, wall: -1.0, wantCode: cmdrun.ExitCPULimit},
		// CommandKindDirect with exit 1 never returns 125 even inside bounds.
		{name: "direct exit 1 inside bounds", kind: cmdrun.CommandKindDirect, eff: 10, cpu: 9.5, wall: 10.0, wantCode: 1},
		// Direct SIGXCPU always returns 125 even outside single-process bounds.
		{name: "direct sigxcpu over bounds", kind: cmdrun.CommandKindDirect, eff: 10, cpu: 50.0, wall: 10.0, wantCode: cmdrun.ExitCPULimit},
		// Other non-zero exit code on Rokit shim keeps its code with a note.
		{name: "rokit exit 2 keeps 2", kind: cmdrun.CommandKindRokitShim, eff: 10, cpu: 9.5, wall: 10.0, wantCode: 2},
	}

	for _, tc := range cases {
		exitCode := 1
		if tc.name == "direct sigxcpu over bounds" {
			exitCode = 128 + int(syscall.SIGXCPU)
		} else if tc.name == "rokit exit 2 keeps 2" {
			exitCode = 2
		}
		cl := cmdrun.ClassifyExit(cmdrun.ClassifyInput{
			Command:      "cmd",
			ExitCode:     exitCode,
			TimeSec:      60,
			EffectiveCPU: tc.eff,
			CPUSeconds:   tc.cpu,
			WallSeconds:  tc.wall,
			CommandKind:  tc.kind,
		})
		if cl.ExitCode != tc.wantCode {
			t.Errorf("%s: got (%d, %q), want code %d", tc.name, cl.ExitCode, cl.Stderr, tc.wantCode)
		}
		if tc.wantCode == cmdrun.ExitCPULimit {
			if !strings.Contains(cl.Stderr, "bounded: stopped at the CPU limit") {
				t.Errorf("%s: expected CPU limit stderr, got %q", tc.name, cl.Stderr)
			}
		} else if !strings.Contains(cl.Stderr, "bounded: note: the command and its children used") {
			t.Errorf("%s: expected note stderr, got %q", tc.name, cl.Stderr)
		}
	}
}

func TestRunDetectCommandKindEdgeCases(t *testing.T) {
	t.Parallel()

	base := t.TempDir()
	home := filepath.Join(base, "home")
	rokitBin := filepath.Join(home, ".rokit", "bin")
	outsideDir := filepath.Join(base, "outside")
	if err := os.MkdirAll(rokitBin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outsideDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Real rokit tool + rokit manager binary
	for _, name := range []string{"lune", "rokit"} {
		if err := os.WriteFile(filepath.Join(rokitBin, name), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// External tool
	outsideTool := filepath.Join(outsideDir, "ext-tool")
	if err := os.WriteFile(outsideTool, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Symlink inside .rokit/bin pointing outside -> CommandKindDirect
	if err := os.Symlink(outsideTool, filepath.Join(rokitBin, "link-out")); err != nil {
		t.Fatal(err)
	}
	// Symlink outside .rokit/bin pointing into .rokit/bin -> CommandKindRokitShim
	if err := os.Symlink(filepath.Join(rokitBin, "lune"), filepath.Join(outsideDir, "link-in")); err != nil {
		t.Fatal(err)
	}
	// Symlink pointing to rokit manager itself -> CommandKindDirect
	if err := os.Symlink(filepath.Join(rokitBin, "rokit"), filepath.Join(outsideDir, "link-rokit")); err != nil {
		t.Fatal(err)
	}
	// Symlinked HOME pointing to home -> CommandKindRokitShim via os.SameFile
	symHome := filepath.Join(base, "sym-home")
	if err := os.Symlink(home, symHome); err != nil {
		t.Fatal(err)
	}
	emptyHome := filepath.Join(base, "empty-home")
	if err := os.MkdirAll(emptyHome, 0o755); err != nil {
		t.Fatal(err)
	}

	fakeRunner := func(context.Context, string, []string, proc.RunOptions) (proc.RunResult, error) {
		return proc.RunResult{
			ExitCode: 1,
			Timing:   proc.Timing{Wall: 3 * time.Second, CPU: 2 * time.Second},
		}, nil
	}

	cases := []struct {
		name     string
		env      []string
		cmd      string
		direct   bool
		wantCode int
		wantSub  string
	}{
		{
			name:     "symlink pointing outside .rokit/bin",
			env:      []string{"HOME=" + home, "PATH=" + outsideDir + ":/usr/bin", "ZN_MEASURED=1"},
			cmd:      filepath.Join(rokitBin, "link-out"),
			wantCode: 1,
			wantSub:  "bounded: note:",
		},
		{
			name:     "symlink pointing into .rokit/bin",
			env:      []string{"HOME=" + home, "PATH=" + outsideDir + ":/usr/bin", "ZN_MEASURED=1"},
			cmd:      "link-in",
			wantCode: cmdrun.ExitCPULimit,
			wantSub:  "bounded: stopped at the CPU limit",
		},
		{
			name:     "symlink pointing to rokit manager",
			env:      []string{"HOME=" + home, "PATH=" + outsideDir + ":/usr/bin", "ZN_MEASURED=1"},
			cmd:      "link-rokit",
			wantCode: 1,
			wantSub:  "bounded: note:",
		},
		{
			name:     "symlinked HOME matches via SameFile",
			env:      []string{"HOME=" + symHome, "PATH=/usr/bin", "ZN_MEASURED=1"},
			cmd:      "lune",
			wantCode: cmdrun.ExitCPULimit,
			wantSub:  "bounded: stopped at the CPU limit",
		},
		{
			name:     "relative HOME stays direct",
			env:      []string{"HOME=relative/home", "PATH=" + rokitBin + ":/usr/bin", "ZN_MEASURED=1"},
			cmd:      "lune",
			wantCode: 1,
			wantSub:  "bounded: note:",
		},
		{
			name:     "empty HOME stays direct",
			env:      []string{"HOME=", "PATH=" + rokitBin + ":/usr/bin", "ZN_MEASURED=1"},
			cmd:      "lune",
			wantCode: 1,
			wantSub:  "bounded: note:",
		},
		{
			name:     "missing .rokit/bin stays direct",
			env:      []string{"HOME=" + emptyHome, "PATH=" + rokitBin + ":/usr/bin", "ZN_MEASURED=1"},
			cmd:      "lune",
			wantCode: 1,
			wantSub:  "bounded: note:",
		},
		{
			name:     "directExec with runner != nil resolves rokit shim",
			env:      []string{"HOME=" + home, "PATH=/usr/bin", "ZN_MEASURED=1"},
			cmd:      "lune",
			direct:   true,
			wantCode: cmdrun.ExitCPULimit,
			wantSub:  "bounded: stopped at the CPU limit",
		},
	}

	for _, tc := range cases {
		var errBuf bytes.Buffer
		opts := cmdrun.Options{
			Dir:    base,
			Env:    tc.env,
			Stderr: &errBuf,
			Runner: fakeRunner,
		}
		if tc.direct {
			opts.GetCPULimit = func() (uint64, bool) { return 2, true }
		}
		code := cmdrun.Run(context.Background(), []string{"--time", "10", "--cpu", "2", "--", tc.cmd}, opts)
		if code != tc.wantCode || !strings.Contains(errBuf.String(), tc.wantSub) {
			t.Errorf("%s: got (%d, %q), want (%d, %q)", tc.name, code, errBuf.String(), tc.wantCode, tc.wantSub)
		}
	}

	// directExec with runner != nil and missing command still invokes runner (early return only for runner == nil).
	called := false
	codeMissing := cmdrun.Run(context.Background(), []string{"--time", "10", "--cpu", "2", "--", "does-not-exist-f0647"}, cmdrun.Options{
		Dir:         base,
		Env:         []string{"HOME=" + home, "PATH=/usr/bin", "ZN_MEASURED=1"},
		GetCPULimit: func() (uint64, bool) { return 2, true },
		Runner: func(context.Context, string, []string, proc.RunOptions) (proc.RunResult, error) {
			called = true
			return proc.RunResult{ExitCode: 0}, nil
		},
	})
	if !called || codeMissing != 0 {
		t.Fatalf("directExec missing cmd with runner: called=%v code=%d, want (true, 0)", called, codeMissing)
	}
}
