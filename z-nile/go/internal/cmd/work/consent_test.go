package work

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
)

func TestMalformedConsentFailsClosedInFanoutAndWait(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	writeFile := func(rel, body string) {
		p := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeFile("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFile(".trackers/next", "issue 20 a-b-c\nraft 2 d-e-f\n")
	writeFile(".models.toml", "[clis.claude]\nlight = { model = \"claude-sonnet-5-6\" }\n[activities.idea]\nmax_tokens = 500000\nall = \"light\"\n[activities.idea-challenge]\nmax_tokens = 500000\nall = \"light\"\n[activities.design]\nmax_tokens = 3000000\nall = \"light\"\n[activities.design-review]\nmax_tokens = 3000000\nall = \"light\"\n[activities.raft]\nmax_tokens = 3000000\nall = \"light\"\n[activities.raft-review]\nmax_tokens = 3000000\nall = \"light\"\n[activities.code]\nmax_tokens = 12000000\nall = \"light\"\n[activities.final-review]\nmax_tokens = 3000000\nall = \"light\"\n[activities.approve]\nmax_tokens = 3000000\nall = \"light\"\n")
	writeFile(guardutil.ConsentFile, "not a valid consent ledger\n")
	writeFile(".trackers/z-nile/issues/f0010/f0010.md", "---\nid: f0010\ntype: feature\ntitle: Demo\nslug: demo\nrisk: normal\ndesign: draft\nidea: challenged\nstatus: new-a-b-c\n---\n# f0010\n")

	realGit := gittest.RealGit(t)
	run := func(args ...string) {
		t.Helper()
		c := exec.Command(realGit, args...)
		c.Dir = repo
		c.Env = append(os.Environ(), "GIT_AUTHOR_NAME=T", "GIT_AUTHOR_EMAIL=t@example.invalid", "GIT_COMMITTER_NAME=T", "GIT_COMMITTER_EMAIL=t@example.invalid")
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init", "-q", "-b", "main")
	run("add", "-A")
	run("commit", "-q", "-m", "seed")
	run("update-ref", "refs/remotes/origin/main", "HEAD")

	env := []string{"ZN_LIVE=off", "ZN_CLI=claude", "PATH=/usr/bin:/bin"}
	var fOut, fErr bytes.Buffer
	if code := Run(context.Background(), guardutil.Env{RepoRoot: repo, Environ: env, Stdout: &fOut, Stderr: &fErr}, []string{"fanout", "--dry-run"}); code != 2 || !strings.Contains(fErr.String(), "model-consent.md") {
		t.Fatalf("fanout --dry-run on malformed consent: code=%d out=%q err=%q", code, fOut.String(), fErr.String())
	}

	var wOut, wErr bytes.Buffer
	if code := Run(context.Background(), guardutil.Env{RepoRoot: repo, Environ: env, Stdout: &wOut, Stderr: &wErr}, []string{"wait", "--timeout", "1", "--cli", "claude", "f0010"}); code != 2 || !strings.Contains(wErr.String(), "model-consent.md") {
		t.Fatalf("work wait on malformed consent: code=%d out=%q err=%q", code, wOut.String(), wErr.String())
	}
}

func TestWorkWaitRefreshesConsentAndWorkRunExplicitCLIUnderDispatch(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	origin := filepath.Join(base, "origin.git")
	repo := filepath.Join(base, "repo")
	realGit := gittest.RealGit(t)
	runAt := func(dir string, args ...string) {
		t.Helper()
		c := exec.Command(realGit, args...)
		c.Dir = dir
		c.Env = append(os.Environ(), "GIT_AUTHOR_NAME=T", "GIT_AUTHOR_EMAIL=t@example.invalid", "GIT_COMMITTER_NAME=T", "GIT_COMMITTER_EMAIL=t@example.invalid")
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	writeFile := func(dir, rel, body string) {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	models := `
[workers]
remote_seconds = 1
[clis.claude]
xlight = { model = "claude-haiku-5-5", effort = "low" }
light = { model = "claude-sonnet-5-6", effort = "medium" }
heavy = { model = "claude-opus-5-5", effort = "high" }
ultra = { model = "claude-fable-5-2", effort = "high", context = 1000000 }
[clis.grok]
xlight = { model = "grok-4.7" }
light = { model = "grok-4.7", effort = "high" }
[activities.idea]
max_tokens = 500000
all = "xlight"
[activities.idea-challenge]
max_tokens = 500000
all = "light"
[activities.design]
max_tokens = 3000000
easy = "xlight"
normal = "heavy"
risky = "heavy"
[activities.design-review]
max_tokens = 3000000
all = "light"
[activities.raft]
max_tokens = 3000000
all = "light"
[activities.raft-review]
max_tokens = 3000000
all = "light"
[activities.code]
max_tokens = 12000000
all = "light"
[activities.final-review]
max_tokens = 3000000
all = "light"
[activities.approve]
max_tokens = 3000000
all = "light"
`
	runAt(base, "init", "-q", "--bare", origin)
	writeFile(repo, "z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFile(repo, ".trackers/next", "issue 20 a-b-c\nraft 2 d-e-f\n")
	writeFile(repo, ".models.toml", models)
	writeFile(repo, ".trackers/z-nile/issues/f0010/f0010.md", "---\nid: f0010\ntype: feature\ntitle: Need heavy\nslug: need-heavy\nrisk: normal\ndesign: draft\nidea: challenged\nstatus: new-a-b-c\n---\n# f0010\n")
	writeFile(repo, ".trackers/z-nile/issues/f0010/idea-review-001.md", "# Idea review 001\n\n## Findings\n\nnone\n\n## Verdict\n\napprove\n")
	runAt(repo, "init", "-q", "-b", "main")
	runAt(repo, "remote", "add", "origin", origin)
	runAt(repo, "add", "-A")
	runAt(repo, "commit", "-q", "-m", "seed")
	runAt(origin, "fetch", "-q", repo, "HEAD:refs/heads/main")
	runAt(repo, "update-ref", "refs/remotes/origin/main", "HEAD")

	// 1. work wait --cli grok wakes and returns f0010 once model-consent.md lands on origin/main.
	pusher := filepath.Join(base, "pusher")
	runAt(base, "clone", "-q", origin, pusher)
	done := make(chan int, 1)
	var waitOut, waitErr bytes.Buffer
	env := []string{"ZN_LIVE=off", "ZN_CLI=grok", "PATH=" + filepath.Dir(realGit) + ":/usr/bin:/bin"}
	go func() {
		done <- Run(context.Background(), guardutil.Env{RepoRoot: repo, Environ: env, Stdout: &waitOut, Stderr: &waitErr}, []string{"wait", "--timeout", "10", "--cli", "grok", "f0010"})
	}()
	time.Sleep(1500 * time.Millisecond)
	writeFile(pusher, guardutil.ConsentFile, "# model consent\nwhen\twho\tcli\tkind\tneeded\tstand-in\tanswer\n2026-12-27T09:00:00Z\tT\tgrok\twriting\theavy\tgrok-4.7-high\tyes\n")
	runAt(pusher, "add", "-A")
	runAt(pusher, "commit", "-q", "-m", "add consent")
	runAt(pusher, "push", "-q", "origin", "main")
	if code := <-done; code != 0 || !strings.Contains(waitOut.String(), "f0010") {
		t.Fatalf("work wait did not refresh consent after fetch: code=%d out=%q err=%q", code, waitOut.String(), waitErr.String())
	}

	// 2. ZN_DISPATCH=1 work run --cli grok exits 1 on unconsented gap and exits 2 on malformed consent.
	runAt(pusher, "checkout", "-q", "main")
	if err := os.Remove(filepath.Join(pusher, filepath.FromSlash(guardutil.ConsentFile))); err != nil {
		t.Fatal(err)
	}
	runAt(pusher, "add", "-A")
	runAt(pusher, "commit", "-q", "-m", "drop consent")
	runAt(pusher, "push", "-q", "origin", "main")
	runAt(repo, "fetch", "-q", "origin", "main")
	dEnv := []string{"ZN_LIVE=off", "ZN_DISPATCH=1", "PATH=" + filepath.Dir(realGit) + ":/usr/bin:/bin"}
	var rOut, rErr bytes.Buffer
	if code := Run(context.Background(), guardutil.Env{RepoRoot: repo, Environ: dEnv, Stdout: &rOut, Stderr: &rErr}, []string{"run", "--once", "--cli", "grok"}); code != 1 {
		t.Fatalf("ZN_DISPATCH=1 work run --cli grok unconsented: code=%d out=%q err=%q", code, rOut.String(), rErr.String())
	}
	writeFile(pusher, guardutil.ConsentFile, "bad ledger\n")
	runAt(pusher, "add", "-A")
	runAt(pusher, "commit", "-q", "-m", "malformed consent")
	runAt(pusher, "push", "-q", "origin", "main")
	runAt(repo, "fetch", "-q", "origin", "main")
	rOut.Reset()
	rErr.Reset()
	if code := Run(context.Background(), guardutil.Env{RepoRoot: repo, Environ: dEnv, Stdout: &rOut, Stderr: &rErr}, []string{"run", "--once", "--cli", "grok"}); code != 2 || !strings.Contains(rErr.String(), "model-consent.md") {
		t.Fatalf("ZN_DISPATCH=1 work run --cli grok malformed: code=%d out=%q err=%q", code, rOut.String(), rErr.String())
	}
}

func TestCapabilityOfPreferredWithConsentCombinesPreferAndConsent(t *testing.T) {
	t.Parallel()
	const toml = `
[clis.claude]
xlight = { model = "claude-haiku-5-5", effort = "low" }
light = { model = "claude-sonnet-5-6", effort = "medium" }
heavy = { model = "claude-opus-5-5", effort = "high" }
[clis.grok]
xlight = { model = "grok-4.7" }
light = { model = "grok-4.7", effort = "high" }
[activities.idea]
max_tokens = 500000
all = "xlight"
[activities.idea-challenge]
max_tokens = 500000
all = "light"
[activities.design]
max_tokens = 3000000
easy = "xlight"
normal = "heavy"
risky = "heavy"
[activities.design-review]
max_tokens = 3000000
all = "light"
[activities.raft]
max_tokens = 3000000
all = "light"
[activities.raft-review]
max_tokens = 3000000
all = "light"
[activities.code]
max_tokens = 12000000
all = "light"
[activities.final-review]
max_tokens = 3000000
all = "light"
[activities.approve]
max_tokens = 3000000
all = "light"
`
	layer, err := guardutil.Parse(toml, ".models.toml")
	if err != nil {
		t.Fatal(err)
	}
	layers := []guardutil.ModelsLayer{layer}
	if _, err := guardutil.Config(layers); err != nil {
		t.Fatalf("invalid fixture: %v", err)
	}
	consent := []guardutil.ConsentRow{{
		When:    "2026-12-27T09:00:00Z",
		Who:     "T",
		CLI:     "grok",
		Kind:    "writing",
		Needed:  "heavy",
		StandIn: []string{"grok-4.7-high"},
		Answer:  "yes",
	}}

	capPref := CapabilityOfPreferredWithConsent(layers, "grok", "", "grok-4.7", consent)
	if lacks := capPref.Lacks("design", "normal", 0); lacks != "" {
		t.Fatalf("CapabilityOfPreferredWithConsent ignored consent when prefer is set: lacks=%q", lacks)
	}
	// Without consent, the same prefer setting still lacks heavy.
	capNoConsent := CapabilityOfPreferredWithConsent(layers, "grok", "", "grok-4.7", nil)
	if lacks := capNoConsent.Lacks("design", "normal", 0); lacks == "" {
		t.Fatalf("expected missing heavy tier without consent")
	}
}
