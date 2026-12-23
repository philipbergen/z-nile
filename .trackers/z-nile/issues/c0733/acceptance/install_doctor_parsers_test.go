package c0733_test

import (
	"bytes"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func repoTop(t *testing.T) string {
	t.Helper()
	if envTop := strings.TrimSpace(os.Getenv("C0733_TOP")); envTop != "" {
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
	if envBin := strings.TrimSpace(os.Getenv("C0733_ZN_BIN")); envBin != "" {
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

func writeExec(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func stripZnBin(pathEnv string) string {
	var parts []string
	for _, seg := range filepath.SplitList(pathEnv) {
		if strings.HasSuffix(filepath.ToSlash(filepath.Clean(seg)), "/z-nile/bin") {
			continue
		}
		parts = append(parts, seg)
	}
	return strings.Join(parts, string(os.PathListSeparator))
}

func gitEnv(home string) []string {
	env := make([]string, 0, len(os.Environ())+6)
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		switch {
		case strings.HasPrefix(k, "GIT_"),
			strings.HasPrefix(k, "ZN_"),
			k == "HOME":
			continue
		case k == "PATH":
			env = append(env, "PATH="+stripZnBin(kv[len("PATH="):]))
			continue
		}
		env = append(env, kv)
	}
	return append(env,
		"HOME="+home,
		"ZN_LIVE=off",
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.invalid",
	)
}

func runGit(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	cmd := exec.Command(realExe(t, "git"), args...)
	cmd.Dir = dir
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s in %s: %v\n%s", strings.Join(args, " "), dir, err, out)
	}
	return strings.TrimSpace(string(out))
}

func realExe(t *testing.T, name string) string {
	t.Helper()
	if name == "git" {
		for _, seg := range filepath.SplitList(stripZnBin(os.Getenv("PATH"))) {
			cand := filepath.Join(seg, name)
			if fi, err := os.Stat(cand); err == nil && !fi.IsDir() && fi.Mode()&0o111 != 0 {
				return cand
			}
		}
	}
	p, err := exec.LookPath(name)
	if err != nil {
		t.Fatalf("missing required tool %s: %v", name, err)
	}
	return p
}

func symlink(t *testing.T, target, dest string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(dest), err)
	}
	if err := os.Symlink(target, dest); err != nil {
		t.Fatalf("symlink %s -> %s: %v", dest, target, err)
	}
}

func TestC0733AC1_SetupDocDocumentsInstall(t *testing.T) {
	t.Parallel()
	top := repoTop(t)
	raw, err := os.ReadFile(filepath.Join(top, "SETUP.md"))
	if err != nil {
		t.Fatalf("read SETUP.md: %v", err)
	}
	doc := string(raw)
	// Slice before the standalone-repo adoption section so ./zn install must be documented in the main host setup flow.
	hostSection := doc
	if idx := strings.Index(doc, "## Adding z-nile to another repository"); idx >= 0 {
		hostSection = doc[:idx]
	}
	for _, needle := range []string{"./zn install", "~/.local/bin", "/usr/local/bin", "PATH", "doctor"} {
		if !strings.Contains(hostSection, needle) {
			t.Errorf("SETUP.md host setup sections missing %q", needle)
		}
	}
}

func TestC0733AC2_SetupShInstallsZn(t *testing.T) {
	t.Parallel()
	top := repoTop(t)
	setupSrc, err := os.ReadFile(filepath.Join(top, "z-nile", "setup.sh"))
	if err != nil {
		t.Fatalf("read z-nile/setup.sh: %v", err)
	}

	runSandbox := func(t *testing.T, installExit string, args ...string) (int, string, string, string) {
		t.Helper()
		base := t.TempDir()
		repo := filepath.Join(base, "repo")
		bin := filepath.Join(base, "bin")
		home := filepath.Join(base, "home")
		logPath := filepath.Join(base, "calls.log")
		if err := os.MkdirAll(filepath.Join(repo, "z-nile"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(home, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(repo, "z-nile", "setup.sh"), setupSrc, 0o755); err != nil {
			t.Fatal(err)
		}
		writeExec(t, filepath.Join(repo, "zn"), "#!/bin/sh\necho \"zn $*\" >> \""+logPath+"\"\nif [ \"$1\" = install ]; then exit "+installExit+"; fi\nexit 0\n")
		writeExec(t, filepath.Join(repo, "z-nile", "check.sh"), "#!/bin/sh\necho \"check.sh $*\" >> \""+logPath+"\"\nexit 0\n")
		stub := filepath.Join(base, "stub")
		writeExec(t, stub, "#!/bin/sh\nname=${0##*/}\ncase \"$name\" in\n  uname) if [ \"$1\" = -m ]; then echo arm64; else echo Darwin; fi ;;\n  xcode-select) echo /Library/Developer/CommandLineTools ;;\n  git) echo \"git version 2.40.0\" ;;\n  *) echo \"$name 1.0.0\" ;;\nesac\n")
		for _, tool := range []string{"uname", "xcode-select", "git", "gh", "curl", "unzip", "rokit", "rojo", "selene", "stylua", "luau-lsp", "lune"} {
			symlink(t, stub, filepath.Join(bin, tool))
		}
		for _, sys := range []string{"bash", "sh", "cat", "dirname", "head", "mkdir", "rm", "env"} {
			symlink(t, realExe(t, sys), filepath.Join(bin, sys))
		}
		cmd := exec.Command(realExe(t, "bash"), append([]string{filepath.Join(repo, "z-nile", "setup.sh")}, args...)...)
		cmd.Dir = repo
		cmd.Env = []string{"PATH=" + bin, "HOME=" + home}
		var outBuf, errBuf bytes.Buffer
		cmd.Stdout = &outBuf
		cmd.Stderr = &errBuf
		err := cmd.Run()
		code := 0
		if err != nil {
			if ee, ok := err.(*exec.ExitError); ok {
				code = ee.ExitCode()
			} else {
				t.Fatalf("run setup.sh: %v", err)
			}
		}
		logBytes, _ := os.ReadFile(logPath)
		return code, outBuf.String(), errBuf.String(), string(logBytes)
	}

	t.Run("default runs install before doctor and gate", func(t *testing.T) {
		t.Parallel()
		code, stdout, stderr, logText := runSandbox(t, "0")
		if code != 0 {
			t.Fatalf("setup.sh exit %d, want 0\nstdout: %s\nstderr: %s", code, stdout, stderr)
		}
		iInst := strings.Index(logText, "zn install")
		iDoc := strings.Index(logText, "zn doctor")
		iGate := strings.Index(logText, "check.sh --full")
		if iInst < 0 || iDoc <= iInst || iGate <= iDoc {
			t.Fatalf("expected call order zn install < zn doctor < check.sh --full, got log:\n%s", logText)
		}
		if !strings.Contains(stdout, "SETUP OK") {
			t.Fatalf("expected SETUP OK, got stdout:\n%s", stdout)
		}
	})

	t.Run("failed install still runs doctor and gate then fails", func(t *testing.T) {
		t.Parallel()
		code, stdout, stderr, logText := runSandbox(t, "1")
		if code == 0 {
			t.Fatalf("expected non-zero exit when zn install fails\nstdout: %s\nstderr: %s", stdout, stderr)
		}
		if !strings.Contains(logText, "zn doctor") || !strings.Contains(logText, "check.sh --full") {
			t.Fatalf("expected doctor and gate to still run, got log:\n%s", logText)
		}
		if !strings.Contains(stderr, "SETUP FAILED: zn install") {
			t.Fatalf("expected SETUP FAILED: zn install on stderr, got:\n%s", stderr)
		}
		if strings.Contains(stdout, "SETUP OK") {
			t.Fatalf("unexpected SETUP OK on failed install:\n%s", stdout)
		}
	})

	t.Run("--tools and --doctor skip zn install", func(t *testing.T) {
		t.Parallel()
		code, stdout, stderr, logText := runSandbox(t, "0", "--tools")
		if code != 0 || !strings.Contains(stdout, "tools only: gate skipped") {
			t.Fatalf("--tools exit %d stdout=%q stderr=%q", code, stdout, stderr)
		}
		if strings.Contains(logText, "zn install") || strings.Contains(logText, "zn doctor") || strings.Contains(logText, "check.sh") {
			t.Fatalf("--tools should skip install/doctor/gate, got log:\n%s", logText)
		}
		code, stdout, stderr, logText = runSandbox(t, "0", "--doctor")
		if code != 0 {
			t.Fatalf("--doctor exit %d stdout=%q stderr=%q", code, stdout, stderr)
		}
		if strings.Contains(logText, "zn install") || !strings.Contains(logText, "zn doctor") || strings.Contains(logText, "check.sh") {
			t.Fatalf("--doctor should run only zn doctor, got log:\n%s", logText)
		}
	})
}

func TestC0733AC3_DoctorChecksZnOnPath(t *testing.T) {
	t.Parallel()
	top := repoTop(t)
	znBin := buildZn(t, top)

	base := t.TempDir()
	home := filepath.Join(base, "home")
	origin := filepath.Join(base, "origin.git")
	repo := filepath.Join(base, "repo")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	env := gitEnv(home)
	runGit(t, base, env, "init", "--bare", "-b", "main", origin)
	runGit(t, base, env, "clone", "-q", origin, repo)
	runGit(t, repo, env, "checkout", "-q", "-B", "main")
	if err := os.MkdirAll(filepath.Join(repo, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "z-nile", "marker.txt"), []byte("v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, env, "add", "z-nile/marker.txt")
	runGit(t, repo, env, "commit", "-q", "-m", "seed z-nile")
	runGit(t, repo, env, "push", "-q", "-u", "origin", "main")
	wantSHA := runGit(t, repo, env, "log", "-1", "--format=%H", "origin/main", "--", "z-nile")
	if len(wantSHA) < 12 {
		t.Fatalf("unexpected origin/main z-nile sha: %q", wantSHA)
	}
	shortWant := wantSHA[:12]
	staleSHA := strings.Repeat("0", 40)
	if staleSHA == wantSHA {
		staleSHA = strings.Repeat("1", 40)
	}

	gitDir := filepath.Dir(realExe(t, "git"))
	runDoctor := func(dir, pathEnv string) (int, string, string) {
		cmd := exec.Command(znBin, "doctor")
		cmd.Dir = dir
		cmd.Env = []string{"PATH=" + pathEnv, "HOME=" + home, "ZN_LIVE=off"}
		var outBuf, errBuf bytes.Buffer
		cmd.Stdout = &outBuf
		cmd.Stderr = &errBuf
		err := cmd.Run()
		code := 0
		if err != nil {
			if ee, ok := err.(*exec.ExitError); ok {
				code = ee.ExitCode()
			} else {
				t.Fatalf("run zn doctor: %v", err)
			}
		}
		return code, outBuf.String(), errBuf.String()
	}

	// Missing zn on PATH (ensure the selected PATH directory has no zn executable).
	emptyBin := filepath.Join(base, "no-zn-bin")
	if err := os.MkdirAll(emptyBin, 0o755); err != nil {
		t.Fatal(err)
	}
	symlink(t, realExe(t, "git"), filepath.Join(emptyBin, "git"))
	if code, out, errOut := runDoctor(repo, emptyBin); code != 1 || !strings.Contains(out, "FAIL prereq:zn:") || !strings.Contains(out, "./zn install") {
		t.Fatalf("missing zn: code=%d stdout=%q stderr=%q", code, out, errOut)
	}

	// Unstamped zn on PATH fails closed when origin/main exists.
	unstampedBin := filepath.Join(base, "unstamped-bin")
	writeExec(t, filepath.Join(unstampedBin, "zn"), "#!/bin/sh\necho 'zn dev darwin/arm64 native'\n")
	if code, out, errOut := runDoctor(repo, unstampedBin+":"+gitDir); code != 1 || !strings.Contains(out, "FAIL prereq:zn:") || !strings.Contains(out, "stamp") {
		t.Fatalf("unstamped zn: code=%d stdout=%q stderr=%q", code, out, errOut)
	}

	// Out-of-date zn on PATH fails naming out of date.
	staleBin := filepath.Join(base, "stale-bin")
	writeExec(t, filepath.Join(staleBin, "zn"), "#!/bin/sh\necho 'zn "+staleSHA[:12]+" darwin/arm64 native z-nile "+staleSHA+"'\n")
	if code, out, errOut := runDoctor(repo, staleBin+":"+gitDir); code != 1 || !strings.Contains(out, "FAIL prereq:zn:") || !strings.Contains(out, "out of date") {
		t.Fatalf("stale zn: code=%d stdout=%q stderr=%q", code, out, errOut)
	}

	// Current zn on PATH reports OK prereq:zn.
	okBin := filepath.Join(base, "ok-bin")
	writeExec(t, filepath.Join(okBin, "zn"), "#!/bin/sh\necho 'zn "+shortWant+" darwin/arm64 native z-nile "+wantSHA+"'\n")
	if _, out, errOut := runDoctor(repo, okBin+":"+gitDir); !strings.Contains(out, "OK   prereq:zn:") || strings.Contains(out, "FAIL prereq:zn:") {
		t.Fatalf("current zn: stdout=%q stderr=%q", out, errOut)
	}

	// Without .git/origin/main, installed zn on PATH still reports OK prereq:zn.
	nogit := filepath.Join(base, "nogit")
	if err := os.MkdirAll(nogit, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, out, errOut := runDoctor(nogit, okBin+":"+gitDir); !strings.Contains(out, "OK   prereq:zn:") || strings.Contains(out, "FAIL prereq:zn:") {
		t.Fatalf("nogit zn: stdout=%q stderr=%q", out, errOut)
	}
}

func TestC0733AC4_BareZnParsersAndGuards(t *testing.T) {
	t.Parallel()
	top := repoTop(t)
	znBin := buildZn(t, top)

	// Part 1: zn check-design accepts bare zn and ./zn while rejecting unbounded or non-zn commands.
	base := t.TempDir()
	home := filepath.Join(base, "home")
	repo := filepath.Join(base, "repo")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	env := gitEnv(home)
	if err := os.MkdirAll(filepath.Join(repo, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "z-nile", "projects.toml"), []byte("retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, ".trackers"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".trackers", "next"), []byte("issue 11 seed\nraft 1 seed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	issueDir := filepath.Join(repo, ".trackers", "z-nile", "issues", "c0010")
	if err := os.MkdirAll(filepath.Join(issueDir, "acceptance"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(issueDir, "check.sh"), []byte("check \"AC1: ok\" true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(issueDir, "acceptance", "ok.spec.luau"), []byte("it(\"ok\", function() end)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, env, "init", "-q", "-b", "main")
	runGit(t, repo, env, "add", "-A")
	runGit(t, repo, env, "commit", "-q", "-m", "seed")
	runGit(t, repo, env, "update-ref", "refs/remotes/origin/main", "HEAD")

	writeDoc := func(expCmd string) {
		doc := "---\nid: c0010\ntype: chore\nslug: demo\nrisk: normal\n---\n\n" +
			"## Steelman\nSimpler: direct.\n\n" +
			"## Acceptance criteria\n### Checked\n- **AC1**: ok\n\n" +
			"## Design\n### Test plan\n- `acceptance/ok.spec.luau` :: ok -> AC1\n### Regression guard\nOverrides: none\n\n" +
			"## Unknowns & experiments\n- E1 (run): checked via `" + expCmd + "`\n"
		if err := os.WriteFile(filepath.Join(issueDir, "c0010.md"), []byte(doc), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		cmd    string
		wantOK bool
	}{
		{"zn run --time 10 -- echo ok", true},
		{"./zn run --time 10 -- echo ok", true},
		{"zn status c0010", true},
		{"./zn status c0010", true},
		{"zn run echo ok", false},
		{"./zn run echo ok", false},
		{"zn run --time abc -- echo ok", false},
		{"zn run --time 10 echo ok", false},
		{"zn_fake status c0010", false},
	} {
		writeDoc(tc.cmd)
		cmd := exec.Command(znBin, "check-design", "c0010")
		cmd.Dir = repo
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		if tc.wantOK && err != nil {
			t.Errorf("check-design %q: expected pass, got err=%v out=%s", tc.cmd, err, out)
		}
		if !tc.wantOK && (err == nil || !strings.Contains(string(out), "(d) E1:")) {
			t.Errorf("check-design %q: expected (d) E1 refusal, got err=%v out=%s", tc.cmd, err, out)
		}
	}

	// Part 2: zn hook pre-bash (guardbash + boundcmd) accepts bounded/read-only bare zn and still blocks unsafe forms.
	for _, tc := range []struct {
		name     string
		command  string
		wantCode int
	}{
		{"bounded bare zn run", "zn run --time 10 -- echo ok", 0},
		{"bounded ./zn run", "./zn run --time 10 -- echo ok", 0},
		{"read-only bare zn approve --check", "zn approve c0010 --check", 0},
		{"read-only bare zn rework --lessons", "zn rework c0010 --lessons", 0},
		{"refuse bare zn approve", "zn approve c0010", 2},
		{"refuse ./zn approve", "./zn approve c0010", 2},
		{"refuse bare zn approve --apply", "zn approve --apply 20261221T000000Z-abcd", 2},
		{"refuse bare zn rework", "zn rework c0010 --stage design --note x", 2},
		{"refuse bare zn stack resolve", "zn stack resolve", 2},
		{"refuse env -u marker with bare zn", "env -u CLAUDECODE zn approve c0010", 2},
		{"refuse script wrapper with bare zn", "script -q /dev/null zn approve c0010", 2},
		{"refuse main checkout git mutation inside bare zn run", "zn run --time 10 -- git checkout main", 2},
	} {
		payload, err := json.Marshal(map[string]any{
			"tool_name":  "Bash",
			"cwd":        repo,
			"tool_input": map[string]any{"command": tc.command},
		})
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(znBin, "hook", "pre-bash")
		cmd.Dir = repo
		cmd.Env = append(env, "ZN_CHECKOUT="+repo, "ZN_DISPATCH=1")
		cmd.Stdin = bytes.NewReader(payload)
		var outBuf, errBuf bytes.Buffer
		cmd.Stdout = &outBuf
		cmd.Stderr = &errBuf
		err = cmd.Run()
		code := 0
		if err != nil {
			if ee, ok := err.(*exec.ExitError); ok {
				code = ee.ExitCode()
			} else {
				t.Fatalf("hook pre-bash %s: %v", tc.name, err)
			}
		}
		if code != tc.wantCode {
			t.Errorf("hook pre-bash %s (%q): exit %d, want %d (stderr=%q)", tc.name, tc.command, code, tc.wantCode, errBuf.String())
		}
	}

	// Part 3: extract approveCommand and approveTail regex patterns from workpick.go and verify both zn and ./zn.
	wpPath := filepath.Join(top, "z-nile", "go", "internal", "cmd", "work", "workpick.go")
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, wpPath, nil, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", wpPath, err)
	}
	patterns := map[string]*regexp.Regexp{}
	for _, decl := range file.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.VAR {
			continue
		}
		for _, spec := range gd.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok || len(vs.Names) != 1 || len(vs.Values) != 1 {
				continue
			}
			name := vs.Names[0].Name
			if name != "approveCommand" && name != "approveTail" {
				continue
			}
			call, ok := vs.Values[0].(*ast.CallExpr)
			if !ok || len(call.Args) != 1 {
				continue
			}
			lit, ok := call.Args[0].(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				continue
			}
			pat, err := strconv.Unquote(lit.Value)
			if err != nil {
				t.Fatalf("unquote %s: %v", name, err)
			}
			patterns[name] = regexp.MustCompile(pat)
		}
	}
	cmdRe, tailRe := patterns["approveCommand"], patterns["approveTail"]
	if cmdRe == nil || tailRe == nil {
		t.Fatalf("workpick.go missing approveCommand or approveTail regexp.MustCompile literal (found %v)", patterns)
	}
	for _, tc := range []struct {
		in   string
		want string
		note string
	}{
		{"c0010 blocked. Run zn approve c0010", "zn approve c0010", "c0010 blocked."},
		{"c0010 blocked. Run ./zn approve c0010", "./zn approve c0010", "c0010 blocked."},
	} {
		m := cmdRe.FindStringSubmatch(tc.in)
		if m == nil || m[1] != tc.want {
			t.Errorf("approveCommand(%q) = %v, want %q", tc.in, m, tc.want)
		}
		if got := tailRe.ReplaceAllString(tc.in, ""); got != tc.note {
			t.Errorf("approveTail(%q) = %q, want %q", tc.in, got, tc.note)
		}
	}
	if m := cmdRe.FindStringSubmatch("c0010 blocked. Run xzn approve c0010"); m != nil {
		t.Errorf("approveCommand matched non-zn prefix xzn: %v", m)
	}
}
