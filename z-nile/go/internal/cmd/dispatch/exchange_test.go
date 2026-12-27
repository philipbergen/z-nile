package dispatch

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/dispatch"
	"znile/internal/modelstep"
)

func TestFreeNameSkipsPlantedSymlink(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	// Plant a dangling symlink at answered-1.md; freeName must skip it and pick answered-2.md.
	if err := os.Symlink(filepath.Join(dir, "nowhere"), filepath.Join(dir, "answered-1.md")); err != nil {
		t.Fatal(err)
	}
	got := freeName(dir, "answered", ".md")
	want := filepath.Join(dir, "answered-2.md")
	if got != want {
		t.Fatalf("freeName = %q, want %q", got, want)
	}
}

func TestIssuesAddedByInvalidAndDiffFailure(t *testing.T) {
	t.Parallel()
	r := newRig(t, nil)
	d := r.dispatcher()
	if ids, why := d.issuesAddedBy(nil); len(ids) != 0 || why != "" {
		t.Fatalf("empty pushes: ids=%v why=%q", ids, why)
	}
	if _, why := d.issuesAddedBy([]PushIntent{{Base: "not-a-sha", SHA: "also-bad"}}); why == "" {
		t.Error("expected refusal for invalid push intent SHAs")
	}
	// Valid SHAs where base does not exist in git (diff fails closed).
	head := r.git(r.main, "rev-parse", "origin/main")
	missing := strings.Repeat("a", 40)
	if _, why := d.issuesAddedBy([]PushIntent{{Base: missing, SHA: head}}); why == "" || !strings.Contains(why, "could not diff") {
		t.Errorf("expected diff failure refusal, got %q", why)
	}
}

func TestFinishCaptureRefusesLiveTargetLock(t *testing.T) {
	t.Parallel()
	r := newRig(t, nil)
	d := r.dispatcher()
	slotDir := r.home("new")
	targetDir := r.home("c0030")
	if err := os.MkdirAll(slotDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		t.Fatal(err)
	}
	held, ok := modelstep.HoldLock(filepath.Join(targetDir, "lock"))
	if !ok {
		t.Fatal("could not acquire target lock in test")
	}
	defer modelstep.Release(held)

	slotSt := blank("new", slotDir)
	_, err := d.finishCapture(slotSt, "c0030", options{})
	if err == nil || !strings.Contains(err.Error(), "another live zn dispatch") {
		t.Fatalf("expected live-lock refusal, got %v", err)
	}
}

func TestExchangeReadSymlinkAndMissingSealedDir(t *testing.T) {
	t.Parallel()
	r := newRig(t, nil)
	d := r.dispatcher()

	// Sealed state with missing exchange/ fails closed naming removed file.
	st := blank("c0010", r.home("c0010"))
	st.Sealed = map[string]string{"001-ask.md": sha256String("date: 2026-12-26T00:00:00Z\n\nhi")}
	if _, _, err := d.exchangeRead(st); err == nil || !strings.Contains(err.Error(), "removed 001-ask.md") || !strings.Contains(err.Error(), "--forget-exchange") {
		t.Errorf("missing sealed dir error = %v", err)
	}

	// Symlink exchange/ fails closed naming symlink and --forget-exchange.
	stLink := blank("c0011", r.home("c0011"))
	if err := os.MkdirAll(stLink.Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	realDir := t.TempDir()
	if err := os.Symlink(realDir, exchangeDir(stLink.Dir)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := d.exchangeRead(stLink); err == nil || !strings.Contains(err.Error(), "symlink") || !strings.Contains(err.Error(), "--forget-exchange") {
		t.Errorf("symlink exchange dir error = %v", err)
	}
}

func TestModelStepDetectsTamperedExchangeWithoutQuestions(t *testing.T) {
	t.Parallel()
	r := newRig(t, nil)
	d := r.dispatcher()
	dir := r.home("c0010")
	st := blank("c0010", dir)
	if _, err := d.exchangeAdd(st, "question", "## Q1\nPick one?", "z-design"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.exchangeAddWith(st, "answer", "Option A", "", "001-ask.md"); err != nil {
		t.Fatal(err)
	}

	r.drive = func(req modelstep.RunRequest) modelstep.RunResult {
		askPath := filepath.Join(exchangeDir(dir), "001-question.md")
		if err := os.WriteFile(askPath, []byte("date: 2026-12-26T00:00:00Z\nstep: z-design\n\ntampered\n"), 0o644); err != nil {
			t.Errorf("tamper write failed: %v", err)
		}
		return ended("ok", "done", 42)
	}

	got := r.run("z-design", "c0010", "--cli", "claude")
	r.expect(got, 1, "changed 001-question.md", "--forget-exchange")
	after := r.state("c0010")
	if after == nil || after.Outcome != outcomeFailed {
		t.Fatalf("state after tamper = %+v, want outcome=%s", after, outcomeFailed)
	}
	if !strings.Contains(after.Detail, "changed 001-question.md") || !strings.Contains(after.Detail, "--forget-exchange") {
		t.Fatalf("state detail = %q, want changed 001-question.md and --forget-exchange", after.Detail)
	}
	if len(after.History) != 1 || after.History[0].Tokens != 42 {
		t.Fatalf("expected attempt spend history to be recorded, got %+v", after.History)
	}
}

func TestQuotaFallbackStopsAfterNonTicketPush(t *testing.T) {
	t.Parallel()
	const threeCLI = `
[dispatch]
auto_merge = []
stall_seconds = 60
tool_seconds = 60
[clis.agy]
xlight = { model = "gemini-4-hydrogen-medium" }
light = { model = "gemini-4-neon-medium" }
heavy = { model = "gemini-4-neon-high" }
ultra = { model = "gemini-4-carbon-high" }
[clis.claude]
xlight = { model = "claude-haiku-5-5", effort = "low" }
light = { model = "claude-sonnet-5-5", effort = "medium" }
heavy = { model = "claude-opus-5-5", effort = "high" }
ultra = { model = "claude-fable-5-2", effort = "high" }
[clis.grok]
heavy = { model = "grok-4.7", effort = "high" }
[activities.idea]
max_tokens = 5000
all = "xlight"
[activities.idea-challenge]
max_tokens = 5000
all = "light"
[activities.design]
max_tokens = 5000
all = "heavy"
[activities.design-review]
max_tokens = 5000
all = "heavy"
[activities.raft]
max_tokens = 5000
all = "heavy"
[activities.raft-review]
max_tokens = 5000
all = "heavy"
[activities.code]
max_tokens = 5000
all = "light"
[activities.final-review]
max_tokens = 5000
all = "heavy"
[activities.approve]
max_tokens = 5000
all = "heavy"
`
	envGet := func(env []string, key string) string {
		prefix := key + "="
		for _, kv := range env {
			if strings.HasPrefix(kv, prefix) {
				return strings.TrimPrefix(kv, prefix)
			}
		}
		return ""
	}
	pushViaBroker := func(t *testing.T, r *rig, req modelstep.RunRequest, n int) {
		t.Helper()
		bdir := envGet(req.Env, "ZN_PUBLISH_BROKER")
		btok := envGet(req.Env, "ZN_PUBLISH_TOKEN")
		if bdir == "" || btok == "" {
			t.Fatalf("missing broker env: dir=%q tok=%q", bdir, btok)
		}
		if err := os.MkdirAll(bdir, 0o700); err != nil {
			t.Fatal(err)
		}
		base := r.git(r.main, "rev-parse", "origin/main")
		sha := r.change(base, map[string]string{
			items + fmt.Sprintf("c0010/note-%d.md", n): fmt.Sprintf("note %d\n", n),
		})
		r.git(r.main, "fetch", "-q", r.other, sha)
		msgFile := filepath.Join(bdir, fmt.Sprintf("%d.req", n))
		body := fmt.Sprintf(`{"token":%q,"sha":%q}`, btok, sha)
		if err := os.WriteFile(msgFile, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if req.OnTick != nil {
			req.OnTick()
		}
	}

	setup := func(t *testing.T) *rig {
		t.Helper()
		r := newRig(t, map[string]string{".models.toml": threeCLI})
		agyBin := filepath.Join(r.main, ".cache", "bin", "agy")
		r.write(agyBin, "#!/bin/sh\nif [ \"$1\" = models ]; then printf 'gemini-4-hydrogen-medium\\tH\\ngemini-4-neon-medium\\tN\\ngemini-4-neon-high\\tNH\\ngemini-4-carbon-high\\tCH\\n'; exit 0; fi\nexit 0\n")
		if err := os.Chmod(agyBin, 0o755); err != nil {
			t.Fatal(err)
		}
		grokBin := filepath.Join(r.main, ".cache", "bin", "grok")
		r.write(grokBin, "#!/bin/sh\nif [ \"$1\" = models ]; then printf 'grok-4.7\\n'; exit 0; fi\nexit 0\n")
		if err := os.Chmod(grokBin, 0o755); err != nil {
			t.Fatal(err)
		}
		return r
	}

	t.Run("primary pushed then quota stops fallback", func(t *testing.T) {
		t.Parallel()
		r := setup(t)
		var tried []string
		r.drive = func(req modelstep.RunRequest) modelstep.RunResult {
			tried = append(tried, req.Argv[0])
			pushViaBroker(t, r, req, len(tried))
			return ended("quota", "rate limit", 10)
		}
		r.expect(r.run("z-design", "c0010", "--cli", "agy"), 1, "hit quota after pushing or writing questions.md; not falling back")
		if len(tried) != 1 || tried[0] != "agy" {
			t.Fatalf("tried = %v, want [agy]", tried)
		}
	})

	t.Run("fallback 1 pushed then quota stops fallback 2", func(t *testing.T) {
		t.Parallel()
		r := setup(t)
		var tried []string
		r.drive = func(req modelstep.RunRequest) modelstep.RunResult {
			tried = append(tried, req.Argv[0])
			if req.Argv[0] == "claude" {
				pushViaBroker(t, r, req, len(tried))
			}
			return ended("quota", "rate limit", 10)
		}
		r.expect(r.run("z-design", "c0010", "--cli", "agy"), 1, "falling back to claude", "hit quota after pushing or writing questions.md; not falling back")
		if len(tried) != 2 || tried[0] != "agy" || tried[1] != "claude" {
			t.Fatalf("tried = %v, want [agy claude]", tried)
		}
	})
}

func TestAdoptRefusesExistingTargetState(t *testing.T) {
	t.Parallel()
	r := newRig(t, nil)
	d := r.dispatcher()
	slotDir := r.home("new")
	targetDir := r.home("c0030")
	if err := os.MkdirAll(slotDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		t.Fatal(err)
	}
	existing := blank("c0030", targetDir)
	existing.Step = "z-design"
	existing.Mode = modeStep
	existing.Outcome = dispatch.OutcomeOK
	existing.Detail = "keep me"
	if err := save(existing); err != nil {
		t.Fatal(err)
	}

	// Capture existing issues on origin/main before pushing c0030.
	before := d.issuesOnMain()
	r.push(map[string]string{items + "c0030/c0030.md": issueDoc("c0030", "test-adopt-refuse", "", "draft")})
	slotSt := blank("new", slotDir)
	slotSt.Step = "z-ticket"
	mr := &modelRun{
		dispatcher: d,
		st:         slotSt,
		id:         "new",
		stateDir:   slotDir,
		step:       "z-ticket",
		opts:       options{before: before},
	}
	gotID, gotFrom := mr.adopt()
	if gotID != "new" || gotFrom != "" {
		t.Fatalf("adopt() = (%q, %q), want (\"new\", \"\")", gotID, gotFrom)
	}
	if mr.outcome != outcomeFailed || len(mr.attempts) == 0 || !strings.Contains(mr.attempts[len(mr.attempts)-1].Detail, "zn dispatch retry new") {
		t.Fatalf("expected refusal naming zn dispatch retry new, got outcome=%q attempts=%+v", mr.outcome, mr.attempts)
	}
	after := r.state("c0030")
	if after == nil || after.Step != "z-design" || after.Mode != modeStep || after.Outcome != dispatch.OutcomeOK || after.Detail != "keep me" {
		t.Fatalf("existing target state was overwritten: %+v", after)
	}
	// Target lock must have been released.
	held, ok := modelstep.HoldLock(filepath.Join(targetDir, "lock"))
	if !ok {
		t.Fatal("target lock was not released after adopt refusal")
	}
	modelstep.Release(held)
}
