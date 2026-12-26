package d0535_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func runCmd(t *testing.T, dir string, env []string, name string, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = env
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("exec %s %v failed: %v", name, args, err)
		}
	}
	return code, out.String(), errBuf.String()
}

func realGitAndCleanPath() (string, string) {
	rawPath := os.Getenv("PATH")
	var keep []string
	var gitPath string
	for _, dir := range filepath.SplitList(rawPath) {
		if dir == "" {
			continue
		}
		if strings.Contains(filepath.ToSlash(dir), "/z-nile/bin") || strings.HasSuffix(filepath.ToSlash(dir), "z-nile/bin") {
			continue
		}
		keep = append(keep, dir)
		if gitPath == "" {
			cand := filepath.Join(dir, "git")
			if fi, err := os.Stat(cand); err == nil && !fi.IsDir() && fi.Mode()&0o111 != 0 {
				gitPath = cand
			}
		}
	}
	if gitPath == "" {
		gitPath = "git"
	}
	return gitPath, strings.Join(keep, string(os.PathListSeparator))
}

func envWith(base []string, overrides ...string) []string {
	out := make([]string, 0, len(base)+len(overrides))
	keys := make(map[string]bool, len(overrides))
	for _, ov := range overrides {
		if k, _, ok := strings.Cut(ov, "="); ok {
			keys[k] = true
		}
	}
	for _, kv := range base {
		k, _, _ := strings.Cut(kv, "=")
		if !keys[k] {
			out = append(out, kv)
		}
	}
	return append(out, overrides...)
}

func writeFile(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

func mustEnv(t *testing.T, key string) string {
	t.Helper()
	v := os.Getenv(key)
	if v == "" {
		t.Fatalf("%s is not set", key)
	}
	return v
}

func TestD0535AC1_DoneOwnDiff(t *testing.T) {
	znBin := mustEnv(t, "D0535_ZN_BIN")

	runCase := func(t *testing.T, raftID, issueID, changeFile, movedFile string) {
		t.Helper()
		base, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		origin := filepath.Join(base, "origin.git")
		mainDir := filepath.Join(base, "main")
		otherDir := filepath.Join(base, "other")
		gateLog := filepath.Join(base, "gate.log")

		gitBin, cleanPath := realGitAndCleanPath()
		env := envWith(os.Environ(),
			"PATH="+cleanPath,
			"GIT_AUTHOR_NAME=d0535",
			"GIT_AUTHOR_EMAIL=d0535@example.invalid",
			"GIT_COMMITTER_NAME=d0535",
			"GIT_COMMITTER_EMAIL=d0535@example.invalid",
			"GIT_CONFIG_NOSYSTEM=1",
			"ZN_LIVE=off",
			"PICKMAN_WATCH_NET=off",
			"PICKMAN_FENCE_SPECS=1",
			"PICKMAN_DONE_GATE=1",
			"ZN_PROOF_CACHE=off",
			"GATE_LOG="+gateLog,
		)

		mustGit := func(dir string, args ...string) string {
			t.Helper()
			code, out, errOut := runCmd(t, dir, env, gitBin, args...)
			if code != 0 {
				t.Fatalf("git %v failed (%d): %s%s", args, code, out, errOut)
			}
			return strings.TrimSpace(out)
		}

		mustGit(base, "init", "-q", "--bare", "-b", "main", origin)
		mustGit(base, "init", "-q", "-b", "main", mainDir)
		mustGit(mainDir, "remote", "add", "origin", origin)

		raftDir := ".trackers/pickman/rafts/active/" + raftID
		issueDir := ".trackers/pickman/issues/active/" + issueID
		writeFile(t, filepath.Join(mainDir, "z-nile/projects.toml"),
			"[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n", 0o644)
		writeFile(t, filepath.Join(mainDir, "z-nile/settings.toml"),
			"[tracker]\nmode = \"in-repo\"\n\n[gate]\npre_code_approval = \"off\"\n", 0o644)
		writeFile(t, filepath.Join(mainDir, ".trackers/next"),
			"issue 100 alpha\nraft 100 alpha\n", 0o644)
		writeFile(t, filepath.Join(mainDir, "z-nile/lib/fence.sh"), "pickman_guarded() { echo unguarded; }\n", 0o755)
		writeFile(t, filepath.Join(mainDir, "z-nile/lib/ac.sh"), "#!/usr/bin/env bash\ncheck() { echo \"PASS  $1\"; }\nfinish() { exit 0; }\n", 0o755)
		writeFile(t, filepath.Join(mainDir, "z-nile/check.sh"), "#!/usr/bin/env bash\necho \"gate: $*\" >> \"$GATE_LOG\"\nexit 0\n", 0o755)
		writeFile(t, filepath.Join(mainDir, "pickman/src/base.luau"), "base\n", 0o644)
		writeFile(t, filepath.Join(mainDir, raftDir+"/"+raftID+".md"),
			"---\nid: "+raftID+"\ntype: chore\ntitle: One\nslug: one\nissues: ["+issueID+"]\ndesign: ready\nrisk: easy\nstatus: active-a-b-c\n---\n\n# "+raftID+": One\n", 0o644)
		writeFile(t, filepath.Join(mainDir, raftDir+"/check.sh"), "#!/usr/bin/env bash\nexit 0\n", 0o755)
		writeFile(t, filepath.Join(mainDir, issueDir+"/"+issueID+".md"),
			"---\nid: "+issueID+"\ntype: chore\ntitle: One\nslug: one\nraft: "+raftID+"\ndepends_on: []\nemergent: false\ndesign: ready\nrisk: easy\napproval: auto\ncreated: 2026-12-06\nidea: challenged\nstatus: active-a-b-c\n---\n\n# "+issueID+": One\n\n## Problem\n- P.\n\n## Solution\n- S.\n\n## Design\n### Short note\n- Problem: P.\n- Change: C.\n- Files: `"+changeFile+"`\n- Test: `check.sh`\n- Risk: Low.\n\n## Regression guard\nOverrides: none\n\n## Test plan\n- check.sh :: AC1 -> AC1\n\n## Acceptance criteria\n### Checked\n- AC1: ok\n", 0o644)
		writeFile(t, filepath.Join(mainDir, issueDir+"/check.sh"), "#!/usr/bin/env bash\nexit 0\n", 0o755)

		mustGit(mainDir, "add", "-A")
		mustGit(mainDir, "commit", "-q", "-m", "tracker: ready "+raftID+" "+issueID)
		mustGit(mainDir, "push", "-q", "-u", "origin", "main")

		layer := raftID + "/1/" + issueID
		mustGit(mainDir, "checkout", "-q", "-b", layer)
		writeFile(t, filepath.Join(mainDir, changeFile), issueID+"\n", 0o644)
		mustGit(mainDir, "add", "-A")
		mustGit(mainDir, "commit", "-q", "-m", issueID+": One")
		finishSHA := mustGit(mainDir, "rev-parse", "HEAD")

		codeRef := changeFile + ":1"
		sourceRows := "| " + changeFile + " | " + issueID + ":P1, " + issueID + ":S1, " + issueID + ":AC1 |\n"
		if changeFile == "README.md" {
			codeRef = "none"
			sourceRows = ""
		}
		traceText := "# Trace: " + raftID + "\n\nCommit: " + finishSHA + "\n\n## Claims\n\n| claim | design | test | code |\n|---|---|---|---|\n| " + issueID + ":P1: P. | " + issueDir + "/" + issueID + ".md:18 | " + issueDir + "/check.sh:2 | " + codeRef + " |\n| " + issueID + ":S1: S. | " + issueDir + "/" + issueID + ".md:21 | " + issueDir + "/check.sh:2 | " + codeRef + " |\n| " + issueID + ":AC1: ok | " + issueDir + "/" + issueID + ".md:36 | " + issueDir + "/check.sh:2 | " + codeRef + " |\n\n## Source files\n\n| file | claims |\n|---|---|\n" + sourceRows
		writeFile(t, filepath.Join(mainDir, raftDir+"/trace.md"), traceText, 0o644)
		writeFile(t, filepath.Join(mainDir, raftDir+"/final-review-001.md"), "# Review 001: "+raftID+" (final mode)\n\nNo findings.\n\nVerdict: approve\n", 0o644)
		mustGit(mainDir, "add", "-A")
		mustGit(mainDir, "commit", "-q", "-m", raftID+": trace and review")
		mustGit(mainDir, "push", "-q", "-u", "origin", layer)

		// Advance origin/main inside the raft's blast radius before done runs.
		mustGit(base, "clone", "-q", origin, otherDir)
		writeFile(t, filepath.Join(otherDir, movedFile), "moved\n", 0o644)
		mustGit(otherDir, "add", "-A")
		mustGit(otherDir, "commit", "-q", "-m", "elsewhere: moved before done")
		mustGit(otherDir, "push", "-q", "origin", "main")

		writeFile(t, gateLog, "", 0o644)
		code, out, errOut := runCmd(t, mainDir, env, znBin, "done", raftID)
		if code != 0 {
			t.Fatalf("zn done %s failed (%d):\nstdout:\n%s\nstderr:\n%s", raftID, code, out, errOut)
		}
		if !strings.Contains(out, "landed "+raftID) {
			t.Fatalf("zn done %s output missing landed %s:\n%s", raftID, raftID, out)
		}
		gateBytes, err := os.ReadFile(gateLog)
		if err != nil {
			t.Fatal(err)
		}
		if got := string(gateBytes); got != "gate: --affected\n" {
			t.Fatalf("done gate args for %s = %q, want %q", changeFile, got, "gate: --affected\n")
		}
	}

	t.Run("root-readme-raft", func(t *testing.T) {
		runCase(t, "R0010", "c0010", "README.md", "pickman/src/moved-before-done.luau")
	})
	t.Run("code-raft", func(t *testing.T) {
		runCase(t, "R0020", "c0020", "pickman/src/two.luau", "pickman/src/also-moved.luau")
	})
}

func TestD0535AC2_BoundedMultiProcessStatus(t *testing.T) {
	znBin := mustEnv(t, "D0535_ZN_BIN")
	env := envWith(os.Environ(), "ZN_MEASURED=1")

	code, _, errOut := runCmd(t, t.TempDir(), env, znBin,
		"run", "--time", "30", "--cpu", "1", "--",
		"env", "sh", "-c", `perl -e '1 while (times)[0] < 0.7'; perl -e '1 while (times)[0] < 0.7'; exit 1`,
	)
	if code != 1 {
		t.Fatalf("multi-process exit 1: got code %d, want 1 (stderr=%q)", code, errOut)
	}
	if strings.Contains(errOut, "stopped at the CPU limit") {
		t.Fatalf("multi-process exit 1 mislabelled as CPU limit: %q", errOut)
	}
	if !strings.Contains(errOut, "note: the command and its children used") {
		t.Fatalf("multi-process exit 1 missing CPU note: %q", errOut)
	}

	codeX, _, errX := runCmd(t, t.TempDir(), env, znBin,
		"run", "--time", "30", "--cpu", "1", "--",
		"env", "sh", "-c", `perl -e '1 while (times)[0] < 1.0'; exit 152`,
	)
	if codeX != 125 || !strings.Contains(errX, "stopped at the CPU limit") {
		t.Fatalf("exit 152 near limit: got (%d, %q), want (125, CPU limit)", codeX, errX)
	}
}

func TestD0535AC3_RunnerFailedRecap(t *testing.T) {
	const rel = ".cache/d0535-runner"
	good := rel + "/a-good.spec.luau"
	bad := rel + "/b-bad.spec.luau"
	broken := rel + "/c-broken.spec.luau"

	var (
		code, codePass   int
		out, errOut      string
		outPass, errPass string
	)
	if failFile := os.Getenv("D0535_FAIL_STDOUT"); failFile != "" {
		b, err := os.ReadFile(failFile)
		if err != nil {
			t.Fatal(err)
		}
		out = string(b)
		if strings.TrimSpace(os.Getenv("D0535_FAIL_EXIT")) == "0" {
			code = 0
		} else {
			code = 1
		}
		passFile := mustEnv(t, "D0535_PASS_STDOUT")
		bp, err := os.ReadFile(passFile)
		if err != nil {
			t.Fatal(err)
		}
		outPass = string(bp)
		if strings.TrimSpace(os.Getenv("D0535_PASS_EXIT")) == "0" {
			codePass = 0
		} else {
			codePass = 1
		}
	} else {
		home := mustEnv(t, "D0535_HOME")
		base := filepath.Join(home, ".cache", "d0535-runner")
		_ = os.RemoveAll(base)
		t.Cleanup(func() { _ = os.RemoveAll(base) })
		if err := os.MkdirAll(base, 0o755); err != nil {
			t.Fatal(err)
		}
		req := "req" + "uire"
		spec := func(body string) string {
			return `return { name = "fixture", cases = { { name = "case", fn = function() ` + req + `("@tests/lib/t").expect(1).toBe(1); ` + body + ` end } } }`
		}
		writeFile(t, filepath.Join(base, "a-good.spec.luau"), spec(""), 0o644)
		writeFile(t, filepath.Join(base, "b-bad.spec.luau"), spec(`error("broken on purpose")`), 0o644)
		writeFile(t, filepath.Join(base, "c-broken.spec.luau"), "return {{{ not luau", 0o644)
		env := envWith(os.Environ(), "PICKMAN_JOBS=", "ZN_SPEC_CACHE=off", "ZN_LUAU_SPECS=run")
		code, out, errOut = runCmd(t, home, env, "lune", "run", "tests/run", "--", "--jobs", "2", good, bad, broken)
		codePass, outPass, errPass = runCmd(t, home, env, "lune", "run", "tests/run", "--", good)
	}

	if code == 0 {
		t.Fatalf("expected failing spec run to exit non-zero (stdout=%q stderr=%q)", out, errOut)
	}
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if len(lines) < 3 {
		t.Fatalf("too few output lines (%d): %q\nstderr: %q", len(lines), out, errOut)
	}
	if lines[len(lines)-1] != "1 passed, 2 failed, 3 spec files" {
		t.Fatalf("last line = %q, want summary", lines[len(lines)-1])
	}
	if lines[len(lines)-3] != "failed: "+bad || lines[len(lines)-2] != "failed: "+broken {
		t.Fatalf("recap lines = %q, %q; want %q, %q", lines[len(lines)-3], lines[len(lines)-2], "failed: "+bad, "failed: "+broken)
	}

	if codePass != 0 {
		t.Fatalf("expected passing spec run to exit 0 (stdout=%q stderr=%q)", outPass, errPass)
	}
	if strings.Contains(outPass, "\nfailed: ") || strings.HasPrefix(outPass, "failed: ") {
		t.Fatalf("passing run printed failed: line: %q", outPass)
	}
	passLines := strings.Split(strings.TrimRight(outPass, "\n"), "\n")
	if passLines[len(passLines)-1] != "1 passed, 0 failed, 1 spec files" {
		t.Fatalf("passing last line = %q", passLines[len(passLines)-1])
	}
}

func TestD0535AC4_Docs(t *testing.T) {
	top := mustEnv(t, "D0535_TOP")
	execBytes, err := os.ReadFile(filepath.Join(top, "z-nile/skills/zz-execute/SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	execText := string(execBytes)
	if !strings.Contains(execText, "selects specs from the done tree's own changes") ||
		!strings.Contains(execText, "never from what main gained since the fork") {
		t.Fatalf("zz-execute/SKILL.md missing done-gate own-diff wording")
	}

	testBytes, err := os.ReadFile(filepath.Join(top, "z-nile/skills/zz-test/SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	testText := string(testBytes)
	if !strings.Contains(testText, "Direct executables") || !strings.Contains(testText, "128+SIGXCPU") {
		t.Fatalf("zz-test/SKILL.md missing f0647 direct-executable CPU-limit wording")
	}
}
