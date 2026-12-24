package c0734_test

import (
	"bytes"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func repoTop(t *testing.T) string {
	t.Helper()
	if envTop := strings.TrimSpace(os.Getenv("C0734_TOP")); envTop != "" {
		return envTop
	}
	cmd := exec.Command("git", "rev-parse", "--show-toplevel")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git rev-parse --show-toplevel: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func buildZn(t *testing.T, top string) string {
	t.Helper()
	if envBin := strings.TrimSpace(os.Getenv("C0734_ZN_BIN")); envBin != "" {
		return envBin
	}
	bin := filepath.Join(t.TempDir(), "zn")
	cmd := exec.Command("go", "build", "-o", bin, "./cmd/zn")
	cmd.Dir = filepath.Join(top, "z-nile", "go")
	cmd.Env = append(os.Environ(), "GOTELEMETRY=off")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go build ./cmd/zn: %v\n%s", err, out)
	}
	return bin
}

func cleanEnv(extra ...string) []string {
	var env []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(k, "ZN_") || strings.HasPrefix(k, "GIT_") {
			continue
		}
		env = append(env, kv)
	}
	env = append(env, "GOTELEMETRY=off")
	return append(env, extra...)
}

func runZn(t *testing.T, bin, dir, stdin string, env []string, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	cmd.Env = env
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("run %s %v: %v", bin, args, err)
		}
	}
	return code, outBuf.String(), errBuf.String()
}

func hookPreBash(t *testing.T, bin, dir, checkout, command string, bg bool) (int, string) {
	t.Helper()
	payload := map[string]any{
		"tool_name": "Bash",
		"cwd":       dir,
		"tool_input": map[string]any{
			"command":           command,
			"run_in_background": bg,
		},
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal hook payload: %v", err)
	}
	var extra []string
	if checkout != "" {
		extra = append(extra, "ZN_CHECKOUT="+checkout)
	}
	code, out, errText := runZn(t, bin, dir, string(raw), cleanEnv(extra...), "hook", "pre-bash")
	return code, out + errText
}

// TestC0734AC1_UsageAndUnknownCommand verifies top-level usage, version usage,
// unknown-command hint, live usage, and stateutil.UsageText emit bare zn and zero ./zn.
func TestC0734AC1_UsageAndUnknownCommand(t *testing.T) {
	t.Parallel()
	top := repoTop(t)
	bin := buildZn(t, top)
	env := cleanEnv()

	code, out, errText := runZn(t, bin, top, "", env, "--help")
	if code != 0 || !strings.Contains(out, "usage: zn <command>") || strings.Contains(out+errText, "./zn") {
		t.Fatalf("--help = (%d, out=%q, err=%q): want usage: zn <command> and no ./zn", code, out, errText)
	}

	code, out, errText = runZn(t, bin, top, "", env, "version", "--bad-flag")
	if code == 0 || !strings.Contains(errText, "usage: zn version") || strings.Contains(out+errText, "./zn") {
		t.Fatalf("version --bad-flag = (%d, out=%q, err=%q): want usage: zn version and no ./zn", code, out, errText)
	}

	code, out, errText = runZn(t, bin, top, "", env, "no-such-command-c0734")
	if code == 0 || !strings.Contains(errText, "run zn --help for the commands") || strings.Contains(out+errText, "./zn") {
		t.Fatalf("unknown cmd = (%d, out=%q, err=%q): want run zn --help for the commands and no ./zn", code, out, errText)
	}

	code, out, errText = runZn(t, bin, top, "", env, "live")
	if code == 0 || !strings.Contains(errText, "usage: zn live <op>") || strings.Contains(out+errText, "./zn") {
		t.Fatalf("live = (%d, out=%q, err=%q): want usage: zn live <op> and no ./zn", code, out, errText)
	}

	renderPath := filepath.Join(top, "z-nile", "go", "internal", "cmd", "stateutil", "render.go")
	src, err := os.ReadFile(renderPath)
	if err != nil {
		t.Fatalf("read %s: %v", renderPath, err)
	}
	if !strings.Contains(string(src), "usage: zn <command>") || strings.Contains(string(src), "usage: ./zn") {
		t.Fatalf("stateutil/render.go UsageText must use bare zn")
	}
}

// TestC0734AC2_BoundcmdDefaultsAndRefusals verifies boundcmd defaults Context.ZN
// to bare zn when ZN_CHECKOUT is unset, keeps hard-coded refusal text bare zn,
// and still honors an explicit ZN_CHECKOUT (<checkout>/zn).
func TestC0734AC2_BoundcmdDefaultsAndRefusals(t *testing.T) {
	t.Parallel()
	top := repoTop(t)
	bin := buildZn(t, top)
	dir := t.TempDir()

	cases := []struct {
		name string
		cmd  string
		bg   bool
		want string
	}{
		{"loop", "until false; do echo x; done", false, "zn run --time <seconds>"},
		{"background", "my-custom-cmd", true, "zn run --time <seconds>"},
		{"follow", "tail -F x", false, "zn run --time <seconds>"},
		{"detach", "nohup sleep 10 &", false, "zn run --time <seconds>"},
		{"unbounded", "python3 -c 'while True: pass'", false, "zn run --time 60"},
		{"rework", "zn rework c0010 --stage design --note x", false, "`zn rework`"},
		{"approve", "zn approve c0010", false, "`zn approve`"},
		{"scrub", "env -u CLAUDECODE zn status c0010", false, "`zn`"},
	}
	for _, tc := range cases {
		code, said := hookPreBash(t, bin, dir, "", tc.cmd, tc.bg)
		if code == 0 {
			t.Errorf("%s: expected refusal, got allow (%q)", tc.name, said)
			continue
		}
		if !strings.Contains(said, tc.want) {
			t.Errorf("%s: refusal missing %q: %s", tc.name, tc.want, said)
		}
		if strings.Contains(said, "./zn") {
			t.Errorf("%s: refusal still contains ./zn: %s", tc.name, said)
		}
	}

	// Explicit ZN_CHECKOUT still names <checkout>/zn when set.
	co := filepath.Join(t.TempDir(), "checkout")
	code, said := hookPreBash(t, bin, dir, co, "tail -F x", false)
	if code == 0 || !strings.Contains(said, co+"/zn run --time <seconds>") {
		t.Fatalf("explicit ZN_CHECKOUT: expected %s/zn in refusal, got (%d, %q)", co, code, said)
	}
}

func isAllowedSlashZnLiteral(rel string, stack []ast.Node, lit *ast.BasicLit) bool {
	val := lit.Value
	unq := strings.Trim(val, "\"`")

	// Find enclosing named const/var/func/call declarations.
	hasDecl := func(names ...string) bool {
		want := map[string]bool{}
		for _, n := range names {
			want[n] = true
		}
		for _, n := range stack {
			switch x := n.(type) {
			case *ast.ValueSpec:
				for _, id := range x.Names {
					if want[id.Name] {
						return true
					}
				}
			case *ast.FuncDecl:
				if want[x.Name.Name] {
					return true
				}
			}
		}
		return false
	}
	inCall := func(name string) bool {
		for _, n := range stack {
			c, ok := n.(*ast.CallExpr)
			if !ok {
				continue
			}
			switch fn := c.Fun.(type) {
			case *ast.Ident:
				if fn.Name == name {
					return true
				}
			case *ast.SelectorExpr:
				if fn.Sel.Name == name {
					return true
				}
			}
		}
		return false
	}

	switch rel {
	case "internal/handoff/handoff.go":
		// Owned atomically by c0485 with live skills and templates (TestInstructionsCarryTheSentences).
		return hasDecl("ReadFirst", "WriteAtStop")
	case "internal/cmd/checkdesign/checkdesign.go":
		// Owned by c0733 dual-form parser matching.
		return hasDecl("znRunBoundedRe", "znRunPrefixRe") || (hasDecl("CommandPasses") && unq == "./zn ")
	case "internal/cmd/work/workpick.go":
		// Owned by c0733 dual-form parser matching.
		return hasDecl("approveCommand", "approveTail")
	case "internal/cmd/finish/finish.go":
		// Internal exec of checkout's ./zn --help.
		return unq == "./zn" && inCall("CaptureCommand")
	case "internal/cmd/preflight/preflight.go":
		// Internal exec of checkout's ./zn --help.
		return unq == "./zn" && inCall("start")
	case "internal/dispatch/steps.go":
		// Internal exec argv[0] for dispatcher script steps.
		return unq == "./zn" && hasDecl("ScriptArgv")
	case "cmd/zn/install.go":
		// Checkout-only ./zn install instructions for standalone binaries without app.
		return strings.HasPrefix(unq, "zn install: ")
	case "internal/cmd/doctor/doctor.go":
		// c0733: checkout-only ./zn install hint when zn is missing or stale on PATH.
		return hasDecl("znCheck")
	case "internal/cmd/reap/reap.go":
		// Internal checkout exec of ./zn inside NetScript when zn may not be on PATH.
		return hasDecl("NetScript")
	default:
		return false
	}
}

// TestC0734AC3_GoOutputLiteralsHaveNoSlashZn parses every non-test, non-testdata Go file
// under z-nile/go/ and fails on any unintended ./zn string literal outside the documented
// c0485/c0733/internal-exec exclusions; also checks z-work.md stays synced with z-work/SKILL.md.
func TestC0734AC3_GoOutputLiteralsHaveNoSlashZn(t *testing.T) {
	t.Parallel()
	top := repoTop(t)
	goRoot := filepath.Join(top, "z-nile", "go")
	if _, err := os.Stat(goRoot); err != nil {
		t.Fatalf("stat %s: %v", goRoot, err)
	}

	var offenders []string
	err := filepath.WalkDir(goRoot, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			if d.Name() == "testdata" {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(goRoot, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if !strings.HasSuffix(rel, ".go") || strings.HasSuffix(rel, "_test.go") {
			return nil
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, p, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", rel, err)
		}
		var stack []ast.Node
		var walk func(ast.Node)
		walk = func(n ast.Node) {
			if n == nil {
				return
			}
			stack = append(stack, n)
			if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING && strings.Contains(lit.Value, "./zn") {
				if !isAllowedSlashZnLiteral(rel, stack, lit) {
					pos := fset.Position(lit.Pos())
					val := lit.Value
					if len(val) > 100 {
						val = val[:100] + "..."
					}
					offenders = append(offenders, rel+":"+strconv.Itoa(pos.Line)+": "+val)
				}
			}
			ast.Inspect(n, func(child ast.Node) bool {
				if child == nil || child == n {
					return child == n
				}
				walk(child)
				return false
			})
			stack = stack[:len(stack)-1]
		}
		walk(f)
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", goRoot, err)
	}
	if len(offenders) > 0 {
		if len(offenders) > 40 {
			offenders = append(offenders[:40], "... (truncated)")
		}
		t.Fatalf("unintended ./zn string literals remain in z-nile/go/:\n  %s", strings.Join(offenders, "\n  "))
	}

	// z-work.md stays byte-for-byte synced with z-nile/skills/z-work/SKILL.md (owned by c0485).
	mirrorPath := filepath.Join(goRoot, "internal", "cmd", "work", "z-work.md")
	skillPath := filepath.Join(top, "z-nile", "skills", "z-work", "SKILL.md")
	mirror, err1 := os.ReadFile(mirrorPath)
	skill, err2 := os.ReadFile(skillPath)
	if err1 != nil || err2 != nil {
		t.Fatalf("read mirror/skill: mirror=%v skill=%v", err1, err2)
	}
	if !bytes.Equal(mirror, skill) {
		t.Fatalf("z-work.md diverged from z-nile/skills/z-work/SKILL.md (both belong to c0485)")
	}
}

// TestC0734AC4_DualFormGuardsAndParsersPreserved verifies c0733's bare zn and ./zn
// guard/parser invariants stay intact after the Go output sweep.
func TestC0734AC4_DualFormGuardsAndParsersPreserved(t *testing.T) {
	t.Parallel()
	top := repoTop(t)
	bin := buildZn(t, top)
	dir := t.TempDir()

	// Both bare zn and ./zn forms remain refused for terminal-only commands and marker scrubbing.
	refuseCases := []string{
		"zn approve c0010",
		"./zn approve c0010",
		"zn rework c0010 --stage design --note x",
		"./zn rework c0010 --stage design --note x",
		"zn stack resolve R0010 --action continue",
		"./zn stack resolve R0010 --action continue",
		"env -u CLAUDECODE zn status c0010",
		"env -u CLAUDECODE ./zn status c0010",
	}
	for _, cmd := range refuseCases {
		code, said := hookPreBash(t, bin, dir, "", cmd, false)
		if code == 0 {
			t.Errorf("expected guard refusal for %q, got allow (%q)", cmd, said)
		}
	}

	// Verify checkdesign.go and workpick.go keep dual-form matchers present.
	cdBytes, err := os.ReadFile(filepath.Join(top, "z-nile", "go", "internal", "cmd", "checkdesign", "checkdesign.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(cdBytes), `(?:\./)?zn`) {
		t.Fatalf("checkdesign.go lost c0733 dual-form (?:\\./)?zn matcher")
	}
	wpBytes, err := os.ReadFile(filepath.Join(top, "z-nile", "go", "internal", "cmd", "work", "workpick.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(wpBytes), `(?:\./)?zn approve`) {
		t.Fatalf("workpick.go lost c0733 dual-form (?:\\./)?zn approve matcher")
	}
}
