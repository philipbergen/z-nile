// Prep experiments for f0529 (Go only). Run through go's -overlay, which adds this file to package guardutil_test
// without writing the repository: see experiments/run.sh. Every write is under t.TempDir() (outside every checkout);
// the real repository is only read (git archive, git diff, git cat-file, .models.toml).
package guardutil_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"znile/internal/cmd/doctor"
	"znile/internal/cmd/guardutil"
	"znile/internal/modelstep"
)

func repoTop(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

func sh(t *testing.T, dir string, env []string, script string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, "bash", "-ec", script)
	c.Dir, c.Env = dir, env
	var out, errb bytes.Buffer
	c.Stdout, c.Stderr = &out, &errb
	if err := c.Run(); err != nil {
		t.Fatalf("%s: %v\n%s\n%s", script, err, out.String(), errb.String())
	}
	return out.String()
}

// E1: a scratch template for case 01 (d0478) from git archive of base + git apply of base..head, then one clone per
// trial; timed, and the clone's diff must equal the historical diff's file list.
func TestE1ScratchTemplate(t *testing.T) {
	top := repoTop(t)
	tmp := t.TempDir()
	base, head := "14de7883a1da97bef7986c8cc93f936b3447a600", "12791c561e3cb3167e85d3fc6436a595cb321157"
	env := append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_CEILING_DIRECTORIES="+tmp)
	start := time.Now()
	tpl := filepath.Join(tmp, ".cache", "evals", "runs", "r1", "template", "01")
	if err := os.MkdirAll(tpl, 0o755); err != nil {
		t.Fatal(err)
	}
	sh(t, tpl, env, `
git init -q -b main . && git config user.name e && git config user.email e@example.invalid && git config gc.auto 0 && git config core.fsmonitor false
git -C "`+top+`" archive `+base+` | tar -x
rm -rf z-nile/evals
git add -A && git commit -qm "eval base" && git update-ref refs/remotes/origin/main HEAD
git checkout -qb eval-head
git -C "`+top+`" diff --binary --full-index `+base+` `+head+` -- . ':!z-nile/evals' | git apply --index
git commit -qm "eval head"`)
	tplTime := time.Since(start)
	start = time.Now()
	trial := filepath.Join(tmp, ".cache", "evals", "runs", "r1", "trial", "01-t1")
	sh(t, tmp, env, `git clone -q --shared --branch eval-head "`+tpl+`" "`+trial+`" && git -C "`+trial+`" update-ref refs/remotes/origin/main "$(git -C "`+tpl+`" rev-parse main)"`)
	cloneTime := time.Since(start)
	got := sh(t, trial, env, `git diff --name-only origin/main...HEAD | sort`)
	want := sh(t, top, nil, `git diff --name-only `+base+` `+head+` -- . ':!z-nile/evals' | sort`)
	if got != want {
		t.Fatalf("E1 diff differs:\n%s\nvs\n%s", got, want)
	}
	t.Logf("E1 PASS template=%s clone=%s files=%d", tplTime.Round(time.Millisecond), cloneTime.Round(time.Millisecond), strings.Count(got, "\n"))
}

// E2: modelstep.Drive runs a CLI step from Go in a scratch clone, with the clone as cwd, an environment the caller
// chose (no ZN_*, no credentials), a state folder under .cache, and the check-run guard (doctor.OutsideCache) on a
// fake claude that lies under the fixture's .cache.
func TestE2DriveInScratch(t *testing.T) {
	tmp := t.TempDir()
	clone := filepath.Join(tmp, "repo", ".cache", "evals", "runs", "r1", "trial", "c-t1")
	bin := filepath.Join(tmp, "repo", ".cache", "evals-fake", "bin")
	for _, d := range []string{clone, bin} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	fake := `#!/bin/sh
pwd > "$FAKE_LOG"
env | sort >> "$FAKE_LOG"
cat > /dev/null
printf '%s\n' '{"type":"assistant","message":{"content":[{"type":"text","text":"Looking at the diff."}]}}'
printf '%s\n' '{"type":"assistant","message":{"content":[{"type":"text","text":"### F1 [high] x\nVerdict: changes"}]}}'
printf '%s\n' '{"type":"result","subtype":"success","is_error":false,"result":"### F1 [high] x\nVerdict: changes","usage":{"input_tokens":10,"output_tokens":5}}'
`
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	logf := filepath.Join(tmp, "fake.log")
	env := []string{"HOME=" + filepath.Join(tmp, "home"), "FAKE_LOG=" + logf, "LANG=C"}
	root := filepath.Join(tmp, "repo")
	guard := func(b string) string { return doctor.OutsideCache(root, b, b) }
	d := modelstep.Drive(context.Background(), modelstep.DriveRequest{
		Spec:     modelstep.ModelSpec{CLI: "claude", Runtime: "claude-cli", Model: "claude-opus-5-5", Effort: "high", MaxTokens: 100000},
		Settings: modelstep.Settings{StallSeconds: 60, ToolSeconds: 120},
		Prompt:   "review",
		Cwd:      clone,
		StateDir: filepath.Join(root, ".cache", "evals", "runs", "r1", "state", "c-t1-subject"),
		Path:     bin + ":/usr/bin:/bin",
		Env:      env,
		Guard:    guard,
	})
	if d.Outcome != "ok" {
		t.Fatalf("E2 outcome %s: %s", d.Outcome, d.Detail)
	}
	raw, _ := os.ReadFile(logf)
	log := string(raw)
	phys, _ := filepath.EvalSymlinks(clone)
	if !strings.HasPrefix(log, phys+"\n") && !strings.HasPrefix(log, clone+"\n") {
		t.Fatalf("E2 cwd not the clone: %q", strings.SplitN(log, "\n", 2)[0])
	}
	for _, leak := range []string{"ZN_TOP=", "GH_TOKEN=", "CLAUDECODE="} {
		if strings.Contains(log, "\n"+leak) {
			t.Fatalf("E2 leaked %s", leak)
		}
	}
	if !strings.Contains(log, "\nZN_CLI=claude\n") {
		t.Fatalf("E2 Drive did not set ZN_CLI")
	}
	tokens := 0
	if len(d.Attempts) == 1 {
		tokens = d.Attempts[0].Tokens
	}
	// what the idea stage's reader gives on a multi-turn stream: every turn plus the result, so the answer repeats
	joined := strings.Count(d.Prose, "Verdict: changes")
	t.Logf("E2 PASS outcome=%s tokens=%d raw-verdict-lines=%d outside-guard-refuses=%v", d.Outcome, tokens, joined,
		doctor.OutsideCache(root, "/usr/bin/true", "/usr/bin/true") != "")
}

// E4: the review selection rule on the repository's own .models.toml: which judge a design-review/normal and a
// final-review/risky judge resolve to on claude, and whether each is flagged same-model against each subject.
func TestE4JudgeSelection(t *testing.T) {
	top := repoTop(t)
	layers, err := guardutil.WalkLayers(top, ".")
	if err != nil {
		t.Fatal(err)
	}
	for _, j := range [][2]string{{"design-review", "normal"}, {"final-review", "risky"}, {"final-review", "normal"}} {
		for _, subj := range []string{"claude-fable-5-2", "claude-opus-5-5", "claude-sonnet-5-5"} {
			for _, c := range []string{"claude", "agy"} {
				sp, why, err := guardutil.ResolveReview(layers, c, j[0], j[1], []string{subj}, "")
				if err != nil {
					t.Fatal(err)
				}
				if sp == nil {
					t.Logf("E4 judge %s/%s on %s subject %s: none (%s)", j[0], j[1], c, subj, why)
					continue
				}
				t.Logf("E4 judge %s/%s on %s subject %s: %s same-model=%v", j[0], j[1], c, subj, sp.Model, sp.SameAsAuthor)
			}
		}
	}
}
