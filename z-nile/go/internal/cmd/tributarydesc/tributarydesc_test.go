package tributarydesc

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"znile/internal/cmd/guardutil"
	"znile/internal/modelstep"
	"znile/internal/store"
	td "znile/internal/tributarydesc"
)

func writeFixtureFile(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func makeFixtureRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFixtureFile(t, root, "z-nile/projects.toml", "[[project]]\nname = \"demo\"\nroot = \".trackers/demo\"\n")
	writeFixtureFile(t, root, ".trackers/demo/tributaries.toml",
		"[[tributary]]\nname = \"alpha\"\npurpose = \"Routing.\"\n\n[[tributary]]\nname = \"beta\"\npurpose = \"Views.\"\n")
	writeFixtureFile(t, root, ".models.toml",
		"[clis.claude]\nxlight = { model = \"claude-haiku-5-5\", effort = \"low\" }\n"+
			"light = { model = \"claude-sonnet-5-5\", effort = \"medium\" }\n"+
			"[activities.idea]\nmax_tokens = 100000\nall = \"xlight\"\n")
	writeFixtureFile(t, root, ".trackers/demo/issues/f0001/f0001.md",
		"---\nid: f0001\ntype: feature\ntitle: Queue\nslug: queue\nstatus: new-a-b-c\ntributary: alpha\n---\n\n# f0001: Queue\n\n## Problem\nNeed queue.\n\n## Solution\nBuild queue.\n")
	return root
}

func newTestEnv(repo string, extra ...string) (guardutil.Env, *bytes.Buffer, *bytes.Buffer) {
	var out, errOut bytes.Buffer
	env := []string{"ZN_CLI=claude", "PATH=/usr/bin:/bin"}
	env = append(env, extra...)
	return guardutil.Env{RepoRoot: repo, Environ: env, Stdout: &out, Stderr: &errOut}, &out, &errOut
}

func TestRunWithOptions_CacheHitForceAndFailure(t *testing.T) {
	t.Parallel()
	repo := makeFixtureRepo(t)
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	calls := 0
	okDrive := func(_ context.Context, _ modelstep.DriveRequest) modelstep.Driven {
		calls++
		return modelstep.Driven{Outcome: "ok", Model: "claude-sonnet-5-5-medium", Prose: "## What this tributary is building\nAlpha narrative.\n"}
	}

	env, out, errOut := newTestEnv(repo)
	if code := RunWithOptions(context.Background(), env, []string{"--project", "demo", "--tributary", "alpha"}, Options{DriveFn: okDrive, Now: func() time.Time { return now }}); code != 0 {
		t.Fatalf("first run exit %d: %s", code, errOut.String())
	}
	if calls != 1 || !strings.Contains(out.String(), "Alpha narrative.") {
		t.Fatalf("calls=%d out=%q", calls, out.String())
	}

	// Cache hit makes 0 extra calls.
	env2, out2, errOut2 := newTestEnv(repo)
	if code := RunWithOptions(context.Background(), env2, []string{"--project", "demo", "--tributary", "alpha", "--json"}, Options{DriveFn: okDrive, Now: func() time.Time { return now }}); code != 0 {
		t.Fatalf("second run exit %d: %s", code, errOut2.String())
	}
	if calls != 1 {
		t.Fatalf("expected cache hit (calls=1), got %d", calls)
	}
	var parsed []map[string]any
	if err := json.Unmarshal(out2.Bytes(), &parsed); err != nil || len(parsed) != 1 || parsed[0]["cached"] != true {
		t.Fatalf("unexpected json output: %s err=%v", out2.String(), err)
	}

	// Failure with --force preserves valid cache entry.
	cacheFile := filepath.Join(repo, ".cache", "tributary-descriptions", "demo", "alpha.json")
	before, err := os.ReadFile(cacheFile)
	if err != nil {
		t.Fatal(err)
	}
	failDrive := func(_ context.Context, _ modelstep.DriveRequest) modelstep.Driven {
		return modelstep.Driven{Outcome: "failed", Detail: "boom"}
	}
	env3, _, _ := newTestEnv(repo)
	if code := RunWithOptions(context.Background(), env3, []string{"--project", "demo", "--tributary", "alpha", "--force"}, Options{DriveFn: failDrive}); code == 0 {
		t.Fatal("expected non-zero exit on failure")
	}
	after, err := os.ReadFile(cacheFile)
	if err != nil || string(after) != string(before) {
		t.Fatalf("cache entry changed on failure")
	}
}

func TestAcquireLockAndStaleRecovery(t *testing.T) {
	t.Parallel()
	base := filepath.Join(t.TempDir(), "cache")
	now := time.Now()
	unlock, ok, err := acquireLock(base, "demo", "alpha", now)
	if err != nil || !ok {
		t.Fatalf("expected lock acquired: ok=%v err=%v", ok, err)
	}
	if _, ok2, err2 := acquireLock(base, "demo", "alpha", now); err2 != nil || ok2 {
		t.Fatalf("expected second lock refused: ok=%v err=%v", ok2, err2)
	}
	// Stale lock (> 5m) is recovered.
	if _, ok3, err3 := acquireLock(base, "demo", "alpha", now.Add(staleLockAge+time.Minute)); err3 != nil || !ok3 {
		t.Fatalf("expected stale lock recovered: ok=%v err=%v", ok3, err3)
	}
	unlock()
}

func TestSymlinkRefused(t *testing.T) {
	t.Parallel()
	repo := makeFixtureRepo(t)
	cacheBase := filepath.Join(repo, ".cache", "tributary-descriptions")
	projDir := filepath.Join(cacheBase, "demo")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "outside.json")
	if err := os.WriteFile(outside, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(projDir, "alpha.json")); err != nil {
		t.Fatal(err)
	}
	env, _, errOut := newTestEnv(repo)
	okDrive := func(_ context.Context, _ modelstep.DriveRequest) modelstep.Driven {
		return modelstep.Driven{Outcome: "ok", Prose: "new"}
	}
	if code := RunWithOptions(context.Background(), env, []string{"--project", "demo", "--tributary", "alpha"}, Options{DriveFn: okDrive}); code == 0 {
		t.Fatalf("expected symlink refusal, stderr=%s", errOut.String())
	}
	b, _ := os.ReadFile(outside)
	if string(b) != "keep" {
		t.Fatalf("symlink target mutated: %q", string(b))
	}
}

func TestShouldAutoRefreshAndChildEnv(t *testing.T) {
	t.Parallel()
	if !shouldAutoRefresh([]string{"ZN_DISPATCH=", "ZN_PUBLISH_BROKER=", "ZN_TRIB_DESC_REFRESH="}) {
		t.Error("default should auto-refresh")
	}
	if shouldAutoRefresh([]string{"ZN_TRIB_DESC_REFRESH=off"}) {
		t.Error("opt-out off must disable")
	}
	if shouldAutoRefresh([]string{"ZN_DISPATCH=1"}) {
		t.Error("ZN_DISPATCH=1 must disable by default")
	}
	if shouldAutoRefresh([]string{"ZN_PUBLISH_BROKER=/tmp/b"}) {
		t.Error("ZN_PUBLISH_BROKER must disable by default")
	}
	if !shouldAutoRefresh([]string{"ZN_DISPATCH=1", "ZN_TRIB_DESC_REFRESH=on"}) {
		t.Error("ZN_TRIB_DESC_REFRESH=on must override dispatch guard")
	}

	got := guardutil.EnvMap(childEnv([]string{
		"ZN_BOUNDED_DEADLINE=999",
		"ZN_CLI=claude",
		"GIT_DIR=/tmp/g",
		"GH_TOKEN=secret",
		"HOME=/tmp/h",
	}))
	for _, banned := range []string{"ZN_BOUNDED_DEADLINE", "ZN_CLI", "GIT_DIR", "GH_TOKEN"} {
		if _, ok := got[banned]; ok {
			t.Errorf("childEnv leaked %s", banned)
		}
	}
	if got["HOME"] != "/tmp/h" || got["ZN_LIVE"] != "off" {
		t.Errorf("unexpected childEnv: %+v", got)
	}
}

func TestTargetsHelpers(t *testing.T) {
	t.Parallel()
	repo := makeFixtureRepo(t)
	writeFixtureFile(t, repo, ".trackers/demo/rafts/active/R0001/R0001.md",
		"---\nid: R0001\nslug: sample-raft\ntributary: alpha\nissues: [f0003]\n---\n# R0001\n")
	writeFixtureFile(t, repo, ".trackers/demo/issues/active/f0003/f0003.md",
		"---\nid: f0003\nslug: beta-item\ntributary: beta\n---\n# f0003\n")
	writeFixtureFile(t, repo, ".trackers/demo/issues/f0002/f0002.md",
		"---\nid: f0002\ntributary: unsorted\n---\n# f0002\n")

	homes := map[string]string{
		"f0003": ".trackers/demo/issues/active/f0003",
		"f0002": ".trackers/demo/issues/f0002",
	}
	got := TargetsForHomes(repo, homes)
	if len(got) != 1 || got[0] != (td.Target{Project: "demo", Tributary: "beta"}) {
		t.Fatalf("TargetsForHomes = %+v", got)
	}

	tracker, err := store.OpenTracker(repo)
	if err != nil {
		t.Fatal(err)
	}
	raft, err := tracker.Get("R0001")
	if err != nil {
		t.Fatal(err)
	}
	gotRaft := TargetsForRaft(repo, tracker, *raft)
	if len(gotRaft) != 2 || gotRaft[0].Tributary != "alpha" || gotRaft[1].Tributary != "beta" {
		t.Fatalf("TargetsForRaft = %+v", gotRaft)
	}
}

func TestUnscopedTributaryAcrossMultipleProjects(t *testing.T) {
	t.Parallel()
	repo := makeFixtureRepo(t)
	writeFixtureFile(t, repo, "z-nile/projects.toml",
		"[[project]]\nname = \"other\"\nroot = \".trackers/other\"\n"+
			"[[project]]\nname = \"demo\"\nroot = \".trackers/demo\"\n")
	writeFixtureFile(t, repo, ".trackers/other/tributaries.toml",
		"[[tributary]]\nname = \"gamma\"\npurpose = \"Other.\"\n")
	okDrive := func(_ context.Context, _ modelstep.DriveRequest) modelstep.Driven {
		return modelstep.Driven{Outcome: "ok", Prose: "## What this tributary is building\nAlpha only.\n"}
	}

	env, out, errOut := newTestEnv(repo)
	if code := RunWithOptions(context.Background(), env, []string{"--tributary", "alpha"}, Options{DriveFn: okDrive}); code != 0 {
		t.Fatalf("unscoped --tributary alpha exit %d: %s", code, errOut.String())
	}
	if !strings.Contains(out.String(), "# demo/alpha") || strings.Contains(out.String(), "other/") {
		t.Fatalf("unexpected stdout:\n%s", out.String())
	}

	env2, _, errOut2 := newTestEnv(repo)
	if code := RunWithOptions(context.Background(), env2, []string{"--tributary", "missing"}, Options{DriveFn: okDrive}); code == 0 || !strings.Contains(errOut2.String(), "tributaries.toml") {
		t.Fatalf("unscoped missing tributary: exit=%d stderr=%q", code, errOut2.String())
	}
}

func TestEmptyTributariesTOMLFailsWhenExplicitlyScoped(t *testing.T) {
	t.Parallel()
	repo := makeFixtureRepo(t)
	writeFixtureFile(t, repo, ".trackers/demo/tributaries.toml", "")
	okDrive := func(_ context.Context, _ modelstep.DriveRequest) modelstep.Driven {
		return modelstep.Driven{Outcome: "ok", Prose: "unused"}
	}

	env, _, errOut := newTestEnv(repo)
	if code := RunWithOptions(context.Background(), env, []string{"--project", "demo"}, Options{DriveFn: okDrive}); code == 0 || !strings.Contains(errOut.String(), "tributaries.toml") {
		t.Fatalf("expected explicit empty tributaries.toml failure, exit=%d stderr=%q", code, errOut.String())
	}

	env2, out2, errOut2 := newTestEnv(repo)
	if code := RunWithOptions(context.Background(), env2, nil, Options{DriveFn: okDrive}); code != 0 || strings.TrimSpace(out2.String()) != "" {
		t.Fatalf("expected unscoped empty tributaries.toml skip, exit=%d stdout=%q stderr=%q", code, out2.String(), errOut2.String())
	}
}
