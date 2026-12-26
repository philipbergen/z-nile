package f0450_acceptance_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestF0450AC5_ReviewBriefsIncludeClosesDiffs(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.write("z-nile/go/pkg/merged.go", "package pkg\nfunc MergedSentinel() string { return \"SENTINEL_DIFF_VALUE\" }\n")
	mergedSHA := f.commitAll("f0010: merged sentinel")
	f.pushMain()

	f.write(".trackers/z-nile/issues/f0010/f0010.md", issueDoc("f0010", "feature", "Merged work", "R0010", "risky", "auto", "- Implements Merged.", ""))
	f.writeExec(".trackers/z-nile/issues/f0010/check.sh", simpleACSh)
	f.write(".trackers/z-nile/rafts/R0010/R0010.md", raftDoc("R0010", "feature", "Close f0010", "f0010", "prepared-one-two-three", mergedSHA[:12], ""))
	f.writeExec(".trackers/z-nile/rafts/R0010/check.sh", raftChkTmpl)
	f.commitAll("seed closing R0010")
	f.pushMain()

	if out, errOut, code := f.runZn(nil, "ready", "R0010"); code != 0 {
		t.Fatalf("ready R0010 failed (%d): %s %s", code, out, errOut)
	}

	// Create finished layer branch in worktree so both code review and final review briefs are exercised.
	wt, errOut, code := f.runZn(nil, "worktree", "R0010")
	if code != 0 {
		t.Fatalf("worktree R0010 failed (%d): %s", code, errOut)
	}
	wt = strings.TrimSpace(wt)
	f.mustGit(wt, "checkout", "-b", "R0010/1/f0010", "origin/main")
	finishSHA := strings.TrimSpace(f.mustGit(wt, "commit-tree", "HEAD^{tree}", "-p", "HEAD", "-m", "f0010: Merged work"))
	f.mustGit(wt, "reset", "--hard", finishSHA)
	f.mustGit(wt, "push", "-u", "origin", "R0010/1/f0010")

	// Check work next brief for code review (risk: risky layer on layers: reviewed raft).
	codeNext, codeErr, cCode := f.runZn(nil, "work", "next", "R0010")
	if cCode != 0 {
		t.Fatalf("work next (code review) failed (%d): %s", cCode, codeErr)
	}
	if !strings.Contains(codeNext, "SENTINEL_DIFF_VALUE") || !strings.Contains(codeNext, mergedSHA[:12]) {
		t.Fatalf("expected work next code-review brief to include Closes: diff and sha, got:\n%s", codeNext)
	}

	// Capture prompts sent by dispatch zz-review for both --mode code and --mode final using a fake claude under wt/.cache/.
	fakeBinDir := filepath.Join(wt, ".cache", "fake-bin")
	captureLog := filepath.Join(wt, ".cache", "prompts.log")
	tokenFile := filepath.Join(wt, ".cache", "fake-token")
	if err := os.MkdirAll(fakeBinDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tokenFile, []byte("fake-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	fakeClaude := filepath.Join(fakeBinDir, "claude")
	script := "#!/usr/bin/env bash\nINPUT=$(cat 2>/dev/null || true)\nprintf '%s\\n---\\n%s\\n' \"$*\" \"$INPUT\" >> \"" + captureLog + "\"\nif [[ -n \"${ZN_DISPATCH_DIR:-}\" ]]; then\n  printf '# Review 001\\nInputs: test\\nRead: " + mergedSHA[:12] + "\\nVerdict: approve\\n' > \"$ZN_DISPATCH_DIR/review.md\"\n  if printf '%s\\n%s' \"$*\" \"$INPUT\" | grep -q 'final mode'; then\n    printf '# Trace: R0010\\nCommit: " + finishSHA + "\\n' > \"$ZN_DISPATCH_DIR/trace.md\"\n  fi\nfi\nprintf '{\"type\":\"result\",\"result\":\"ok\",\"usage\":{\"input_tokens\":10,\"output_tokens\":5}}\\n'\n"
	if err := os.WriteFile(fakeClaude, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	env := []string{
		"PATH=" + fakeBinDir + string(os.PathListSeparator) + cleanPATH(),
		"ZN_AGENT_TOKEN_FILE=" + tokenFile,
	}

	// Run dispatch --mode code on f0010 from the raft worktree wt.
	_, dErr, dCode := f.runZnIn(wt, env, "dispatch", "zz-review", "f0010", "--mode", "code", "--cli", "claude")
	rawPrompt, rerr := os.ReadFile(captureLog)
	if rerr != nil {
		t.Fatalf("dispatch --mode code did not invoke fake claude (code=%d stderr=%q): %v", dCode, dErr, rerr)
	}
	if !strings.Contains(string(rawPrompt), "SENTINEL_DIFF_VALUE") || !strings.Contains(string(rawPrompt), mergedSHA[:12]) {
		t.Fatalf("expected dispatch --mode code brief to include Closes: diff and sha, got:\n%s", string(rawPrompt))
	}

	// Write review-001.md and trace-001.md into wt so work next advances to final-review.
	f.writeIn(wt, ".trackers/z-nile/issues/active/f0010/review-001.md", "# Review 001\nInputs: test\nCommit: "+finishSHA+"\nRead: "+mergedSHA[:12]+"\nVerdict: approve\n")
	f.writeIn(wt, ".trackers/z-nile/rafts/active/R0010/trace-001.md", "# Trace: R0010\nCommit: "+finishSHA+"\n")
	f.mustGit(wt, "add", ".trackers/z-nile/issues/active/f0010/review-001.md", ".trackers/z-nile/rafts/active/R0010/trace-001.md")
	f.mustGit(wt, "commit", "-m", "record code review and trace")
	f.mustGit(wt, "push", "origin", "R0010/1/f0010")
	_ = os.Remove(captureLog)

	finalNext, finalErr, fCode := f.runZn(nil, "work", "next", "R0010")
	if fCode != 0 {
		t.Fatalf("work next (final review) failed (%d): %s", fCode, finalErr)
	}
	if !strings.Contains(finalNext, "SENTINEL_DIFF_VALUE") || !strings.Contains(finalNext, mergedSHA[:12]) {
		t.Fatalf("expected work next final-review brief to include Closes: diff and sha, got:\n%s", finalNext)
	}

	_, dfErr, dfCode := f.runZnIn(wt, env, "dispatch", "zz-review", "R0010", "--mode", "final", "--cli", "claude")
	rawFinal, rferr := os.ReadFile(captureLog)
	if rferr != nil {
		t.Fatalf("dispatch --mode final did not invoke fake claude (code=%d stderr=%q): %v", dfCode, dfErr, rferr)
	}
	if !strings.Contains(string(rawFinal), "SENTINEL_DIFF_VALUE") || !strings.Contains(string(rawFinal), mergedSHA[:12]) {
		t.Fatalf("expected dispatch --mode final brief to include Closes: diff and sha, got:\n%s", string(rawFinal))
	}
}
