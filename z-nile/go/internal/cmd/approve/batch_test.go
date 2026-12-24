package approve

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/stateutil"
	"znile/internal/gittest"
)

func TestDedupeIDs(t *testing.T) {
	t.Parallel()
	if got := dedupeIDs(nil); got != nil {
		t.Fatalf("expected nil for empty input, got %v", got)
	}
	in := []string{"f0003", "f0001", "f0003", "f0002", "f0001"}
	snapshot := slices.Clone(in)
	got := dedupeIDs(in)
	want := []string{"f0003", "f0001", "f0002"}
	if !slices.Equal(got, want) {
		t.Fatalf("dedupeIDs = %v, want %v", got, want)
	}
	if !slices.Equal(in, snapshot) {
		t.Fatalf("dedupeIDs mutated input: %v", in)
	}
}

func TestFormatApproveMessage(t *testing.T) {
	t.Parallel()
	if got := formatApproveMessage(nil); got != "tracker: approve" {
		t.Fatalf("0 IDs: got %q", got)
	}
	if got := formatApproveMessage([]string{"f0001"}); got != "tracker: approve f0001" {
		t.Fatalf("1 ID: got %q", got)
	}
	eight := []string{"f0001", "f0002", "f0003", "f0004", "f0005", "f0006", "f0007", "f0008"}
	wantEight := "tracker: approve " + strings.Join(eight, " ")
	if got := formatApproveMessage(eight); got != wantEight {
		t.Fatalf("8 IDs: got %q, want %q", got, wantEight)
	}
	nine := append(slices.Clone(eight), "f0009")
	wantNine := "tracker: approve 9 issues\n\n" + strings.Join(nine, "\n")
	if got := formatApproveMessage(nine); got != wantNine {
		t.Fatalf("9 IDs: got %q, want %q", got, wantNine)
	}
}

func TestBatchWorkerCount(t *testing.T) {
	t.Parallel()
	if got := batchWorkerCount(0); got != 0 {
		t.Fatalf("n=0: got %d, want 0", got)
	}
	if got := batchWorkerCount(-3); got != 0 {
		t.Fatalf("n=-3: got %d, want 0", got)
	}
	if got := batchWorkerCount(1); got != 1 {
		t.Fatalf("n=1: got %d, want 1", got)
	}
	for _, n := range []int{2, 4, 8, 12, 100} {
		got := batchWorkerCount(n)
		if got < 2 || got > maxBatchWorkers || got > n {
			t.Fatalf("n=%d: got %d, want in [2, min(%d, %d)]", n, got, n, maxBatchWorkers)
		}
	}
}

func TestReaderConcurrentAccess(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	env := guardutil.Env{RepoRoot: dir, Environ: cleanApproveEnv()}
	run := func(args ...string) string {
		t.Helper()
		out, err := stateutil.MustGit(context.Background(), env, args...)
		if err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
		return strings.TrimSpace(out)
	}
	run("init", "-q", "-b", "main")
	run("config", "user.name", "Test Owner")
	run("config", "user.email", "owner@example.invalid")
	for rel, content := range map[string]string{
		"z-nile/projects.toml": "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n",
		"a.md":                 "alpha",
		"b.md":                 "beta",
	} {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run("add", "-A")
	run("commit", "-q", "-m", "seed")
	sha := run("rev-parse", "HEAD")
	run("update-ref", "refs/remotes/origin/R0001/1/c0001", sha)

	r := &reader{
		ctx:   context.Background(),
		env:   env,
		revs:  map[string]*revTree{},
		blobs: map[string]string{},
		same:  map[[3]string]bool{},
	}
	var wg sync.WaitGroup
	for i := range 16 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for range 20 {
				if rt := r.at(sha); rt == nil {
					t.Errorf("worker %d at() returned nil", i)
				}
				if err := r.fetch(sha, []string{"a.md", "b.md"}); err != nil {
					t.Errorf("worker %d fetch(): %v", i, err)
				}
				blobs := r.copyBlobs(sha, []string{"a.md", "b.md"})
				if blobs[sha+":a.md"] != "alpha" && blobs["a.md"] != "alpha" {
					t.Errorf("worker %d saw unexpected blobs: %v", i, blobs)
				}
				text, ok, err := r.text(sha, "a.md")
				if err != nil || !ok || text != "alpha" {
					t.Errorf("worker %d text() = (%q, %v, %v)", i, text, ok, err)
				}
				r.loadOriginLayers()
				name, _ := r.originTopLayer("R0001")
				if name != "R0001/1/c0001" {
					t.Errorf("worker %d originTopLayer = %q", i, name)
				}
				if !r.sameCommit(dir, "R0001/1/c0001", "HEAD") {
					t.Errorf("worker %d sameCommit returned false for matching ref", i)
				}
			}
		}(i)
	}
	wg.Wait()
}

func TestBesidePairValidateProvenanceIsolation(t *testing.T) {
	t.Parallel()
	hash1 := strings.Repeat("a", 64)
	hash2 := strings.Repeat("b", 64)
	parts1 := map[string]string{"design": strings.Repeat("1", 64)}
	parts2 := map[string]string{"design": strings.Repeat("2", 64)}
	app1, err := query.RenderApproval([]query.ApprovalRow{{When: "2026-12-19T12:00:00Z", Who: "Owner", Hash: hash1, Parts: parts1}})
	if err != nil {
		t.Fatal(err)
	}
	app2, err := query.RenderApproval([]query.ApprovalRow{{When: "2026-12-19T12:00:00Z", Who: "Owner", Hash: hash2, Parts: parts2}})
	if err != nil {
		t.Fatal(err)
	}
	actor := stateutil.ProvenanceHuman("Owner")
	prov1, err := stateutil.RecordProvenance("", false, "f0001", "approved", actor, approvedDetail(hash1), "2026-12-19 12:00")
	if err != nil {
		t.Fatal(err)
	}
	prov2, err := stateutil.RecordProvenance("", false, "f0002", "approved", actor, approvedDetail(hash2), "2026-12-19 12:00")
	if err != nil {
		t.Fatal(err)
	}
	beside := map[string]besidePair{
		"f0001": {was: "", hasWas: false, now: app1},
		"f0002": {was: "", hasWas: false, now: app2},
	}
	validate := func(id, prov string) error {
		b := beside[id]
		return ApprovedPublishProblem("", false, prov, id, b.was, b.hasWas, b.now)
	}
	if err := validate("f0001", prov1); err != nil {
		t.Fatalf("f0001 valid pair rejected: %v", err)
	}
	if err := validate("f0002", prov2); err != nil {
		t.Fatalf("f0002 valid pair rejected: %v", err)
	}
	if err := validate("f0001", prov2); err == nil {
		t.Fatalf("f0001 accepted f0002 provenance")
	}
}

func cleanApproveEnv() []string {
	skip := map[string]bool{"ZN_DISPATCH": true, "ZN_APPROVE_SESSION": true}
	for _, m := range stateutil.AgentMarkers {
		skip[m] = true
	}
	var out []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if !skip[k] {
			out = append(out, kv)
		}
	}
	return out
}

func TestHereBatchPartialFailureOffline(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	env := guardutil.Env{RepoRoot: dir, Environ: cleanApproveEnv()}
	run := func(args ...string) string {
		t.Helper()
		out, err := stateutil.MustGit(context.Background(), env, args...)
		if err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
		return out
	}
	run("init", "-q", "-b", "main")
	run("config", "user.name", "Test Owner")
	run("config", "user.email", "owner@example.invalid")

	writeFile := func(rel, content string) {
		t.Helper()
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeFile("z-nile/projects.toml", "[[project]]\nname = \"demo\"\nroot = \".trackers/demo\"\n")
	writeFile(".trackers/demo/issues/f0001/f0001.md", "---\nid: f0001\ntype: feature\ntitle: One\nslug: one\ndesign: ready\n---\n\n# f0001\n")
	writeFile(".trackers/demo/issues/f0001/check.sh", "#!/usr/bin/env bash\nexit 0\n")
	writeFile(".trackers/demo/issues/f0002/f0002.md", "---\nid: f0002\ntype: feature\ntitle: Two\nslug: two\ndesign: draft\n---\n\n# f0002\n")
	writeFile(".trackers/demo/issues/f0002/check.sh", "#!/usr/bin/env bash\nexit 0\n")
	run("add", ".")
	run("commit", "-q", "-m", "init")

	var stdout, stderr bytes.Buffer
	env.Stdout = &stdout
	env.Stderr = &stderr
	code := RunWithOptions(context.Background(), env, []string{"f0001", "f0002"}, Options{
		StdinIsTTY: func() bool { return true },
		OpenPage:   func(string) error { return nil },
	})
	if code != 1 {
		t.Fatalf("expected exit 1 on partial failure, got %d (stdout=%q stderr=%q)", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "approved f0001") {
		t.Fatalf("expected f0001 approved, stdout=%q stderr=%q", stdout.String(), stderr.String())
	}
	if !strings.Contains(stderr.String(), "f0002 is not design: ready") {
		t.Fatalf("expected f0002 refusal, stderr=%q", stderr.String())
	}
	subj := strings.TrimSpace(run("log", "-1", "--format=%s"))
	if subj != "tracker: approve f0001" {
		t.Fatalf("unexpected commit subject: %q", subj)
	}
}

func TestWorkPushRecordsLayerTipAndKeepsOnFailure(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin.git")
	repo := filepath.Join(tmp, "repo")
	peer := filepath.Join(tmp, "peer")
	env := gittest.Env(t, "ZN_LIVE=off")
	gittest.Run(t, tmp, env, "init", "-q", "--bare", "-b", "main", origin)
	gittest.Run(t, tmp, env, "clone", "-q", origin, repo)
	gittest.Run(t, repo, env, "config", "user.name", gittest.Name)
	gittest.Run(t, repo, env, "config", "user.email", gittest.Email)
	if err := os.WriteFile(filepath.Join(repo, "f.txt"), []byte("seed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "seed")
	gittest.Run(t, repo, env, "push", "-q", "-u", "origin", "main")

	const layer = "R0010/1/c0010"
	gittest.Run(t, repo, env, "checkout", "-q", "-b", layer)
	if err := os.WriteFile(filepath.Join(repo, "f.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "one")
	firstSHA := strings.TrimSpace(gittest.Run(t, repo, env, "rev-parse", "HEAD"))

	genv := guardutil.Env{RepoRoot: repo, Environ: env, Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}}
	w := &work{command: &command{ctx: ctx, env: genv}, id: "c0010"}
	if err := w.push("HEAD", layer); err != nil {
		t.Fatalf("w.push success: %v", err)
	}
	if got := deliveryutil.PushedTip(ctx, genv, layer); got != firstSHA {
		t.Errorf("after w.push success: refs/zn/pushed/%s = %q, want %q", layer, got, firstSHA)
	}

	// Non-layer branch push does not write refs/zn/pushed.
	if err := w.push("HEAD", "prep-demo"); err != nil {
		t.Fatalf("w.push prep-demo: %v", err)
	}
	if got := deliveryutil.PushedTip(ctx, genv, "prep-demo"); got != "" {
		t.Errorf("prep-demo should not write refs/zn/pushed/prep-demo, got %q", got)
	}

	// Rejected push leaves refs/zn/pushed/<layer> unchanged.
	gittest.Run(t, tmp, env, "clone", "-q", "-b", layer, origin, peer)
	gittest.Run(t, peer, env, "config", "user.name", gittest.Name)
	gittest.Run(t, peer, env, "config", "user.email", gittest.Email)
	if err := os.WriteFile(filepath.Join(peer, "peer.txt"), []byte("peer\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gittest.Run(t, peer, env, "add", "-A")
	gittest.Run(t, peer, env, "commit", "-qm", "peer")
	gittest.Run(t, peer, env, "push", "-q", "origin", layer)

	if err := os.WriteFile(filepath.Join(repo, "f.txt"), []byte("two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "two")
	if err := w.push("HEAD", layer); err == nil {
		t.Fatal("expected rejected w.push to fail")
	}
	if got := deliveryutil.PushedTip(ctx, genv, layer); got != firstSHA {
		t.Errorf("after rejected w.push: refs/zn/pushed/%s = %q, want %q", layer, got, firstSHA)
	}
}
