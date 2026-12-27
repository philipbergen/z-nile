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
	"znile/internal/store"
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
	doc1 := "---\nid: f0001\ntype: feature\ntitle: One\nslug: one\ndesign: ready\n---\n\n# f0001\n"
	check1 := "#!/usr/bin/env bash\nexit 0\n"
	writeFile(".trackers/demo/issues/f0001/f0001.md", doc1)
	writeFile(".trackers/demo/issues/f0001/check.sh", check1)
	writeFile(".trackers/demo/issues/f0001/explainer.html", batchExplainerHTML(t, "f0001", doc1, check1))
	writeFile(".trackers/demo/issues/f0002/f0002.md", "---\nid: f0002\ntype: feature\ntitle: Two\nslug: two\ndesign: draft\n---\n\n# f0002\n")
	writeFile(".trackers/demo/issues/f0002/check.sh", "#!/usr/bin/env bash\nexit 0\n")
	run("add", ".")
	run("commit", "-q", "-m", "init")

	var stdout, stderr bytes.Buffer
	env.Stdout = &stdout
	env.Stderr = &stderr
	var opened []string
	code := RunWithOptions(context.Background(), env, []string{"f0001", "f0002"}, Options{
		StdinIsTTY: func() bool { return true },
		OpenPage: func(p string) error {
			opened = append(opened, p)
			return nil
		},
		ReadTerminal: func() string { return "y" },
	})
	if code != 1 {
		t.Fatalf("expected exit 1 on partial failure, got %d (stdout=%q stderr=%q)", code, stdout.String(), stderr.String())
	}
	if len(opened) != 1 || !strings.Contains(opened[0], "f0001") {
		t.Fatalf("expected opener called once for f0001, got %v", opened)
	}
	if !strings.Contains(stdout.String(), "Approve f0001, contract ") {
		t.Fatalf("expected inline prompt for f0001, stdout=%q", stdout.String())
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

func batchExplainerHTML(t *testing.T, id, doc, checkText string) string {
	t.Helper()
	parts, err := query.BuildContract(doc, checkText, nil, "")
	if err != nil {
		t.Fatalf("BuildContract(%s): %v", id, err)
	}
	hash := query.HashContract(parts)
	return `<!doctype html><html><head><meta charset="utf-8"><meta name="zn-contract" content="` + hash + `"><title>` + id + `</title></head><body>
<section id="idea"><p>Test explainer for ` + id + `.</p></section>
<section id="before"><svg viewBox="0 0 10 10"><rect width="4" height="4"/></svg></section>
<section id="changes"><p>No touched modules.</p></section>
<section id="after"><svg viewBox="0 0 10 10"><circle r="3"/></svg></section>
<section id="choices"><div class="choice"><ul class="pros"><li>ok</li></ul><ul class="cons"><li>none</li></ul></div></section>
</body></html>`
}

func TestBatchExplainerSequentialAndPreconfirmed(t *testing.T) {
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
	checkTxt := "#!/usr/bin/env bash\nexit 0\n"
	seed := func(id string, withPage bool, extra string) {
		t.Helper()
		doc := "---\nid: " + id + "\ntype: chore\ntitle: " + id + "\nslug: " + id + "\ndesign: ready\n---\n\n# " + id + "\n\n## Solution\n" + id + ".\n"
		writeFile(".trackers/demo/issues/"+id+"/"+id+".md", doc)
		writeFile(".trackers/demo/issues/"+id+"/check.sh", checkTxt)
		if withPage {
			writeFile(".trackers/demo/issues/"+id+"/explainer.html", batchExplainerHTML(t, id, doc, checkTxt)+extra)
		}
	}
	seed("c0001", true, "")
	seed("c0002", true, "")
	seed("c0003", false, "")
	seed("c0004", true, "")
	seed("c0005", true, "")
	seed("c0006", true, "")
	run("add", ".")
	run("commit", "-q", "-m", "init")

	// 1. Sequential input order, missing page skipped before open, decline skips per ticket, dirty page skipped, TOCTOU skipped.
	doc4 := "---\nid: c0004\ntype: chore\ntitle: c0004\nslug: c0004\ndesign: ready\n---\n\n# c0004\n\n## Solution\nc0004.\n"
	writeFile(".trackers/demo/issues/c0004/explainer.html", batchExplainerHTML(t, "c0004", doc4, checkTxt)+"\n<!-- dirty -->\n")
	var opened []string
	var answers = []string{"y", "n", "y"}
	ansIdx := 0
	var stdout, stderr bytes.Buffer
	env.Stdout = &stdout
	env.Stderr = &stderr
	code := RunWithOptions(context.Background(), env, []string{"c0002", "c0003", "c0001", "c0004", "c0005"}, Options{
		StdinIsTTY: func() bool { return true },
		OpenPage: func(p string) error {
			opened = append(opened, p)
			if strings.Contains(p, "c0005") {
				writeFile(".trackers/demo/issues/c0005/c0005.md", "---\nid: c0005\ntype: chore\ntitle: c0005\nslug: c0005\ndesign: ready\n---\n\n# c0005\n\n## Solution\ndrifted.\n")
			}
			return nil
		},
		ReadTerminal: func() string {
			a := answers[ansIdx]
			ansIdx++
			return a
		},
	})
	if code != 1 {
		t.Fatalf("expected exit 1, got %d (stdout=%q stderr=%q)", code, stdout.String(), stderr.String())
	}
	if len(opened) != 3 || !strings.Contains(opened[0], "c0002") || !strings.Contains(opened[1], "c0001") || !strings.Contains(opened[2], "c0005") {
		t.Fatalf("expected opens [c0002, c0001, c0005], got %v", opened)
	}
	if !strings.Contains(stdout.String(), "approved c0002") {
		t.Fatalf("expected c0002 approved, stdout=%q", stdout.String())
	}
	if strings.Contains(stdout.String(), "approved c0001") || !strings.Contains(stderr.String(), "not approved (n)") {
		t.Fatalf("expected c0001 declined, stdout=%q stderr=%q", stdout.String(), stderr.String())
	}
	if !strings.Contains(stderr.String(), "the explainer page does not hold") {
		t.Fatalf("expected missing explainer refusal for c0003, stderr=%q", stderr.String())
	}
	if !strings.Contains(stderr.String(), "commit") || !strings.Contains(stderr.String(), "c0004") {
		t.Fatalf("expected dirty explainer refusal for c0004, stderr=%q", stderr.String())
	}
	if !strings.Contains(stderr.String(), "the contract changed while the page was open") || !strings.Contains(stderr.String(), "c0005") {
		t.Fatalf("expected TOCTOU refusal for c0005, stderr=%q", stderr.String())
	}

	// 2. batchPreconfirmed emits zero opens and zero prompts.
	run("checkout", "--", ".")
	stdout.Reset()
	stderr.Reset()
	opened = nil
	preCmd := &command{ctx: context.Background(), env: env, opts: Options{
		StdinIsTTY: func() bool { return true },
		OpenPage: func(p string) error {
			opened = append(opened, p)
			return nil
		},
		ReadTerminal: func() string {
			t.Fatal("batchPreconfirmed must not prompt")
			return "n"
		},
	}}
	pcode, perr := preCmd.batchPreconfirmed([]string{"c0006"})
	if perr != nil || pcode != 0 {
		t.Fatalf("batchPreconfirmed failed: code=%d err=%v stderr=%q", pcode, perr, stderr.String())
	}
	if len(opened) != 0 || strings.Contains(stdout.String(), "? [y/N]") {
		t.Fatalf("batchPreconfirmed opened=%v stdout=%q", opened, stdout.String())
	}
	if _, err := store.OpenTracker(dir); err != nil {
		t.Fatalf("OpenTracker: %v", err)
	}
	if !strings.Contains(stdout.String(), "approved c0006") {
		t.Fatalf("expected c0006 approved, stdout=%q", stdout.String())
	}
}

func TestBatchOriginLayerTOCTOUAndPhase1Validation(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin.git")
	peer := filepath.Join(tmp, "peer")
	repo := filepath.Join(tmp, "repo")
	env := gittest.Env(t, "ZN_LIVE=off", "PICKMAN_PUBLISH=1", "ZN_APPROVE_NO_DONE=1")

	gittest.Run(t, tmp, env, "init", "-q", "--bare", "-b", "main", origin)
	gittest.Run(t, tmp, env, "clone", "-q", origin, peer)
	gittest.Run(t, peer, env, "config", "user.name", gittest.Name)
	gittest.Run(t, peer, env, "config", "user.email", gittest.Email)

	writeFile := func(base, rel, content string) {
		t.Helper()
		full := filepath.Join(base, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	checkTxt := "#!/usr/bin/env bash\nexit 0\n"
	mkDoc := func(id, raft, sol string) string {
		rLine := ""
		if raft != "" {
			rLine = "raft: " + raft + "\n"
		}
		return "---\nid: " + id + "\ntype: chore\ntitle: " + id + "\nslug: " + id + "\n" + rLine + "design: ready\n---\n\n# " + id + "\n\n## Problem\nNeed " + id + ".\n\n## Solution\n" + sol + "\n\n## Acceptance criteria\n- AC1: ok.\n"
	}
	writeFile(peer, "z-nile/projects.toml", "[[project]]\nname = \"demo\"\nroot = \".trackers/demo\"\n")
	writeFile(peer, "z-nile/settings.toml", "[tracker]\nmode = \"in-repo\"\n\n[gate]\npre_code_approval = \"off\"\n")
	writeFile(peer, "z-nile/lib/fence.sh", "pickman_guarded() { echo unguarded; }\npickman_signal_jail() { shift; \"$@\"; }\n")
	// Seed main tickets for F2: c0001 valid, c0002 & c0003 invalid (missing explainers, tested sequentially under -race).
	d1 := mkDoc("c0001", "", "Main valid.")
	d2 := mkDoc("c0002", "", "Main invalid.")
	d3 := mkDoc("c0003", "", "Main invalid two.")
	writeFile(peer, ".trackers/demo/issues/c0001/c0001.md", d1)
	writeFile(peer, ".trackers/demo/issues/c0001/check.sh", checkTxt)
	writeFile(peer, ".trackers/demo/issues/c0001/explainer.html", batchExplainerHTML(t, "c0001", d1, checkTxt))
	writeFile(peer, ".trackers/demo/issues/c0002/c0002.md", d2)
	writeFile(peer, ".trackers/demo/issues/c0002/check.sh", checkTxt)
	writeFile(peer, ".trackers/demo/issues/c0003/c0003.md", d3)
	writeFile(peer, ".trackers/demo/issues/c0003/check.sh", checkTxt)

	// Seed active origin layer R0001/1/c0010 for F1 non-contract advance.
	d10 := mkDoc("c0010", "R0001", "Layer ten.")
	writeFile(peer, ".trackers/demo/rafts/active/R0001/R0001.md", "---\nid: R0001\ntype: chore\ntitle: R0001\nslug: r1\nissues: [c0010]\ndesign: ready\n---\n# R0001\n")
	writeFile(peer, ".trackers/demo/issues/active/c0010/c0010.md", d10)
	writeFile(peer, ".trackers/demo/issues/active/c0010/check.sh", checkTxt)
	writeFile(peer, ".trackers/demo/issues/active/c0010/explainer.html", batchExplainerHTML(t, "c0010", d10, checkTxt))
	writeFile(peer, ".trackers/demo/issues/active/c0010/provenance.md", "# Provenance: c0010\n\n| when | event | actor | detail |\n|---|---|---|---|\n| 2026-12-27 00:00 | confirmed | human:Test Owner | - |\n")

	// Seed active origin layer R0002/1/c0020 for F1 contract drift.
	d20 := mkDoc("c0020", "R0002", "Layer twenty.")
	writeFile(peer, ".trackers/demo/rafts/active/R0002/R0002.md", "---\nid: R0002\ntype: chore\ntitle: R0002\nslug: r2\nissues: [c0020]\ndesign: ready\n---\n# R0002\n")
	writeFile(peer, ".trackers/demo/issues/active/c0020/c0020.md", d20)
	writeFile(peer, ".trackers/demo/issues/active/c0020/check.sh", checkTxt)
	writeFile(peer, ".trackers/demo/issues/active/c0020/explainer.html", batchExplainerHTML(t, "c0020", d20, checkTxt))

	gittest.Run(t, peer, env, "add", "-A")
	gittest.Run(t, peer, env, "commit", "-qm", "seed")
	gittest.Run(t, peer, env, "push", "-q", "-u", "origin", "main")

	gittest.Run(t, peer, env, "checkout", "-q", "-b", "R0001/1/c0010", "main")
	gittest.Run(t, peer, env, "push", "-q", "-u", "origin", "R0001/1/c0010")
	gittest.Run(t, peer, env, "checkout", "-q", "-b", "R0002/1/c0020", "main")
	gittest.Run(t, peer, env, "push", "-q", "-u", "origin", "R0002/1/c0020")
	gittest.Run(t, peer, env, "checkout", "-q", "main")

	gittest.Run(t, tmp, env, "clone", "-q", origin, repo)
	gittest.Run(t, repo, env, "config", "user.name", gittest.Name)
	gittest.Run(t, repo, env, "config", "user.email", gittest.Email)

	// 1. F2: invalid origin/main explainers (c0002, c0003) are reported sequentially in input order in Phase 1 before c0001 opens or prompts.
	var stdout, stderr bytes.Buffer
	genv := guardutil.Env{RepoRoot: repo, Environ: env, Stdout: &stdout, Stderr: &stderr}
	var events []string
	code := RunWithOptions(ctx, genv, []string{"c0001", "c0002", "c0003"}, Options{
		StdinIsTTY: func() bool { return true },
		OpenPage: func(p string) error {
			events = append(events, "open:"+filepath.Base(p))
			if len(stderr.String()) == 0 {
				t.Errorf("expected Phase 1 warning for invalid c0002/c0003 before opening c0001, stderr empty")
			}
			return nil
		},
		ReadTerminal: func() string { return "y" },
	})
	if code != 1 {
		t.Fatalf("F2 batch exit %d, want 1 (stdout=%q stderr=%q)", code, stdout.String(), stderr.String())
	}
	if len(events) != 1 || events[0] != "open:explainer-c0001.html" {
		t.Fatalf("expected only c0001 opened, got %v", events)
	}
	idx2 := strings.Index(stderr.String(), "c0002/explainer.html: has no explainer page")
	idx3 := strings.Index(stderr.String(), "c0003/explainer.html: has no explainer page")
	if idx2 < 0 || idx3 < 0 || idx2 >= idx3 {
		t.Fatalf("expected c0002 then c0003 Phase 1 explainer warnings in input order, stderr=%q", stderr.String())
	}

	// 2. F1 non-contract advance on R0001/1/c0010 preserves concurrent provenance row added while page is open.
	stdout.Reset()
	stderr.Reset()
	gittest.Run(t, peer, env, "checkout", "-q", "R0001/1/c0010")
	concurrentLine := "| 2026-12-27 01:00 | confirmed | human:Peer Owner | concurrent-marker |"
	code = RunWithOptions(ctx, genv, []string{"c0010", "c0020"}, Options{
		StdinIsTTY: func() bool { return true },
		OpenPage: func(p string) error {
			if strings.Contains(p, "c0010") {
				provPath := filepath.Join(peer, ".trackers/demo/issues/active/c0010/provenance.md")
				raw, err := os.ReadFile(provPath)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(provPath, []byte(string(raw)+concurrentLine+"\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				gittest.Run(t, peer, env, "add", "-A")
				gittest.Run(t, peer, env, "commit", "-qm", "concurrent provenance row")
				gittest.Run(t, peer, env, "push", "-q", "origin", "R0001/1/c0010")
			}
			if strings.Contains(p, "c0020") {
				gittest.Run(t, peer, env, "checkout", "-q", "R0002/1/c0020")
				writeFile(peer, ".trackers/demo/issues/active/c0020/c0020.md", mkDoc("c0020", "R0002", "Layer twenty DRIFTED."))
				gittest.Run(t, peer, env, "add", "-A")
				gittest.Run(t, peer, env, "commit", "-qm", "drift c0020")
				gittest.Run(t, peer, env, "push", "-q", "origin", "R0002/1/c0020")
			}
			return nil
		},
		ReadTerminal: func() string { return "y" },
	})
	if code != 1 {
		t.Fatalf("F1 origin-layer batch exit %d, want 1 (stdout=%q stderr=%q)", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stderr.String(), "c0020: the contract changed while the page was open") {
		t.Fatalf("expected c0020 TOCTOU refusal, stderr=%q", stderr.String())
	}
	provOut := gittest.Run(t, origin, env, "show", "refs/heads/R0001/1/c0010:.trackers/demo/issues/active/c0010/provenance.md")
	if !strings.Contains(provOut, concurrentLine) {
		t.Fatalf("concurrent provenance row was overwritten on R0001/1/c0010:\n%s\nstdout=%q\nstderr=%q", provOut, stdout.String(), stderr.String())
	}
	if !strings.Contains(provOut, "| approved |") {
		t.Fatalf("expected approved row written on R0001/1/c0010:\n%s\nstdout=%q\nstderr=%q", provOut, stdout.String(), stderr.String())
	}
	if _, _, ok := stateutil.TryGit(ctx, guardutil.Env{RepoRoot: origin, Environ: env}, "show", "refs/heads/R0002/1/c0020:.trackers/demo/issues/active/c0020/approval.md"); ok {
		t.Fatalf("drifted c0020 must not have approval.md on R0002/1/c0020")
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
