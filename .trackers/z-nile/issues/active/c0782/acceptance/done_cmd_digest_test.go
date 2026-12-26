package done

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
)

var c0782DoneMaskRe = regexp.MustCompile(`[fdcR][0-9]{4}`)

func c0782DoneDigest(s string) string {
	sum := sha256.Sum256(c0782DoneMaskRe.ReplaceAll([]byte(s), []byte("ID")))
	return hex.EncodeToString(sum[:])
}

func c0782DoneCheckSh(dig string) string {
	return "#!/usr/bin/env bash\n" +
		"HERE=\"$(cd \"$(dirname \"${BASH_SOURCE[0]}\")\" && pwd -P)\"\n" +
		"A=\"$HERE/acceptance\"\n" +
		"[[ -d $A ]] || A=\"$PWD/tests/acceptance/f0630\"\n" +
		"digest() { cat \"$@\" | sed -E \"s|[fdcR][0-9]{4}|ID|g\" | shasum -a 256 | cut -d\" \" -f1; }\n" +
		"same() {\n" +
		"  local want=$1 got\n" +
		"  shift\n" +
		"  got=$(digest \"$@\")\n" +
		"  [[ $got == \"$want\" ]] && return 0\n" +
		"  return 1\n" +
		"}\n" +
		"G=" + dig + "\n" +
		"check \"AC1: g\" \\\n" +
		"  same \"$G\" \"$A/godview.test.mjs\"\n" +
		"finish\n"
}

func TestC0782AC4(t *testing.T) {
	t.Parallel()

	seed := func(t *testing.T, declareDoneCheck bool, useWrongHex bool) (root string, env []string) {
		t.Helper()
		base, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		origin := filepath.Join(base, "origin.git")
		root = filepath.Join(base, "main")
		env = gittest.Env(t, "ZN_LIVE=off", "PICKMAN_WATCH_NET=off", "PICKMAN_FENCE_SPECS=1")
		runGit := func(dir string, args ...string) string {
			t.Helper()
			out, errOut, code, gerr := cli.GitRun(context.Background(), dir, env, args...)
			if gerr != nil || code != 0 {
				t.Fatalf("git %v failed (%d, %v):\n%s\n%s", args, code, gerr, out, errOut)
			}
			return strings.TrimSpace(out)
		}
		write := func(rel, content string, mode os.FileMode) {
			t.Helper()
			full := filepath.Join(root, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, []byte(content), mode); err != nil {
				t.Fatal(err)
			}
		}

		runGit(base, "init", "-q", "--bare", "-b", "main", origin)
		runGit(base, "init", "-q", "-b", "main", root)
		runGit(root, "config", "user.name", gittest.Name)
		runGit(root, "config", "user.email", gittest.Email)
		runGit(root, "remote", "add", "origin", origin)

		const (
			raftDir  = ".trackers/z-nile/rafts/active/R0010"
			issueDir = ".trackers/z-nile/issues/active/c0010"
			doneDir  = ".trackers/z-nile/issues/done/f0630"
		)
		ov := "Overrides: `z-nile/tests/acceptance/f0630/godview.test.mjs` (c0010)"
		if declareDoneCheck {
			ov += ", `.trackers/z-nile/issues/done/f0630/check.sh` (c0010)"
		}
		origSpec := "// orig f0630\n"
		write("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n", 0o644)
		write("z-nile/lib/fence.sh", "pickman_guarded() { echo unguarded; }\n", 0o755)
		write("z-nile/lib/ac.sh", "#!/usr/bin/env bash\ncheck() { echo \"PASS  $1\"; }\nfinish() { exit 0; }\n", 0o755)
		write("z-nile/tests/acceptance/f0630/godview.test.mjs", origSpec, 0o644)
		write(doneDir+"/f0630.md", "---\nid: f0630\ntype: feature\nslug: gv\ntitle: gv\nstatus: done\n---\n# f0630\n", 0o644)
		write(doneDir+"/check.sh", c0782DoneCheckSh(c0782DoneDigest(origSpec)), 0o755)
		write(raftDir+"/R0010.md", "---\nid: R0010\ntype: chore\ntitle: One\nslug: one\nissues: [c0010]\ndesign: ready\nrisk: normal\nstatus: active-a-b-c\n---\n\n# R0010: One\n", 0o644)
		write(raftDir+"/check.sh", "#!/usr/bin/env bash\nexit 0\n", 0o755)
		write(issueDir+"/c0010.md", "---\nid: c0010\ntype: chore\ntitle: One\nslug: one\nraft: R0010\ndepends_on: []\nemergent: false\ndesign: ready\nrisk: normal\ncreated: 2026-12-25\nidea: challenged\nstatus: active-a-b-c\n---\n\n# c0010: One\n\n## Problem\n- P.\n\n## Solution\n- S.\n\n## Design\n- D.\n\n## Regression guard\n"+ov+"\n\n## Test plan\n- check.sh :: AC1 -> AC1\n\n## Acceptance criteria\n### Checked\n- AC1: ok\n", 0o644)
		write(issueDir+"/check.sh", "#!/usr/bin/env bash\nexit 0\n", 0o755)
		runGit(root, "add", "-A")
		runGit(root, "commit", "-q", "-m", "tracker: ready R0010 c0010")
		runGit(root, "push", "-q", "-u", "origin", "main")

		runGit(root, "checkout", "-q", "-b", "R0010/1/c0010")
		newSpec := "// narrowed c0010\n"
		newHex := c0782DoneDigest(newSpec)
		if useWrongHex {
			newHex = strings.Repeat("0", 64)
		}
		write("z-nile/tests/acceptance/f0630/godview.test.mjs", newSpec, 0o644)
		write(doneDir+"/check.sh", c0782DoneCheckSh(newHex), 0o755)
		runGit(root, "add", "-A")
		runGit(root, "commit", "-q", "-m", "c0010: One")
		finishSHA := runGit(root, "rev-parse", "HEAD")

		traceText := "# Trace: R0010\n\nCommit: " + finishSHA + "\n\n## Claims\n\n| claim | design | test | code |\n|---|---|---|---|\n| c0010:P1: P. | " + issueDir + "/c0010.md:17 | " + issueDir + "/check.sh:2 | z-nile/tests/acceptance/f0630/godview.test.mjs:1 |\n| c0010:S1: S. | " + issueDir + "/c0010.md:20 | " + issueDir + "/check.sh:2 | z-nile/tests/acceptance/f0630/godview.test.mjs:1 |\n| c0010:AC1: ok | " + issueDir + "/c0010.md:34 | " + issueDir + "/check.sh:2 | z-nile/tests/acceptance/f0630/godview.test.mjs:1 |\n\n## Source files\n\n| file | claims |\n|---|---|\n| z-nile/tests/acceptance/f0630/godview.test.mjs | c0010:P1, c0010:S1, c0010:AC1 |\n"
		write(raftDir+"/trace.md", traceText, 0o644)
		write(raftDir+"/final-review-001.md", "# Review 001: R0010 (final mode)\n\nVerdict: approve\n", 0o644)
		runGit(root, "add", "-A")
		runGit(root, "commit", "-q", "-m", "R0010: trace and review")
		runGit(root, "push", "-q", "-u", "origin", "R0010/1/c0010")
		return root, env
	}

	t.Run("stage succeeds for declared digest-only done/check.sh override", func(t *testing.T) {
		t.Parallel()
		root, env := seed(t, true, false)
		var out, errBuf bytes.Buffer
		code := Run(context.Background(), guardutil.Env{RepoRoot: root, Environ: env, Stdout: &out, Stderr: &errBuf}, []string{"R0010", "--stage"})
		if code != 0 {
			t.Fatalf("expected zn done --stage to succeed for declared digest-only done/f0630/check.sh edit, got code=%d\nstdout=%s\nstderr=%s", code, out.String(), errBuf.String())
		}
	})

	t.Run("stage refuses undeclared or mismatched done/check.sh override", func(t *testing.T) {
		t.Parallel()
		rootUndecl, envUndecl := seed(t, false, false)
		var out, errBuf bytes.Buffer
		codeU := Run(context.Background(), guardutil.Env{RepoRoot: rootUndecl, Environ: envUndecl, Stdout: &out, Stderr: &errBuf}, []string{"R0010", "--stage"})
		errU := strings.ToLower(errBuf.String())
		if codeU == 0 || !strings.Contains(errU, "acceptance adaptation refused") || !strings.Contains(errU, "not declared") {
			t.Fatalf("expected undeclared refusal naming acceptance adaptation refused and not declared, got code=%d stderr=%s", codeU, errBuf.String())
		}
		out.Reset()
		errBuf.Reset()
		rootBad, envBad := seed(t, true, true)
		codeB := Run(context.Background(), guardutil.Env{RepoRoot: rootBad, Environ: envBad, Stdout: &out, Stderr: &errBuf}, []string{"R0010", "--stage"})
		errB := strings.ToLower(errBuf.String())
		if codeB == 0 || !strings.Contains(errB, "acceptance adaptation refused") || !strings.Contains(errB, "mismatch") {
			t.Fatalf("expected mismatched digest refusal naming acceptance adaptation refused and mismatch, got code=%d stderr=%s", codeB, errBuf.String())
		}
	})
}
