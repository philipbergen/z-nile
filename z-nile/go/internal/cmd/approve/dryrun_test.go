package approve

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/gittest"
	"znile/internal/projects"
	"znile/internal/store"
)

func TestFormatDryRunCommands(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		plans []dryRunPlan
		want  []string
	}{
		{
			name:  "all approved",
			plans: []dryRunPlan{{id: "c0010", action: "none"}},
			want:  []string{"run: none (already approved)"},
		},
		{
			name: "approve only",
			plans: []dryRunPlan{
				{id: "c0010", action: "approve"},
				{id: "c0011", action: "none"},
				{id: "c0012", action: "approve"},
			},
			want: []string{"run: zn approve c0010 c0012"},
		},
		{
			name:  "publish only",
			plans: []dryRunPlan{{id: "c0013", action: "publish"}},
			want:  []string{"run: zn approve c0013 --publish"},
		},
		{
			name: "mixed approve and publish",
			plans: []dryRunPlan{
				{id: "c0010", action: "approve"},
				{id: "c0013", action: "publish"},
			},
			want: []string{"run: zn approve c0010", "run: zn approve c0013 --publish"},
		},
	}
	for _, tc := range cases {
		if got := formatDryRunCommands(tc.plans); !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestCheckRemoteDrift(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.issue("c0010", "drift", "S.")
	s.push()
	shaA := s.git(s.root, "rev-parse", "origin/main")
	shaB := strings.Repeat("b", 40)
	env := guardutil.Env{RepoRoot: s.root, Environ: s.env}

	if err := checkRemoteDrift(context.Background(), env, map[string]string{"refs/heads/main": shaA}, true, "refs/heads/main", "refs/remotes/origin/main", "origin/main", true); err != nil {
		t.Fatalf("matching sha returned error: %v", err)
	}
	if err := checkRemoteDrift(context.Background(), env, map[string]string{"refs/heads/main": shaB}, false, "refs/heads/main", "refs/remotes/origin/main", "origin/main", true); err != nil {
		t.Fatalf("unreachable remote returned error: %v", err)
	}
	if err := checkRemoteDrift(context.Background(), env, map[string]string{"refs/heads/main": shaB}, true, "refs/heads/main", "refs/remotes/origin/main", "origin/main", true); err == nil || !strings.Contains(strings.ToLower(err.Error()), "remote drift") || !strings.Contains(err.Error(), shaA[:12]) || !strings.Contains(err.Error(), shaB[:12]) {
		t.Fatalf("mismatched sha = %v, want remote drift naming both 12-hex SHAs", err)
	}
	if err := checkRemoteDrift(context.Background(), env, map[string]string{}, true, "refs/heads/main", "refs/remotes/origin/main", "origin/main", true); err == nil || !strings.Contains(strings.ToLower(err.Error()), "remote drift") {
		t.Fatalf("missing required remote ref = %v, want remote drift", err)
	}
	if err := checkRemoteDrift(context.Background(), env, map[string]string{"refs/heads/prep-only": shaB}, true, "refs/heads/prep-only", "refs/remotes/origin/prep-only", "origin/prep-only", false); err == nil || !strings.Contains(strings.ToLower(err.Error()), "remote drift") {
		t.Fatalf("remote-only branch collision = %v, want remote drift", err)
	}
	if err := checkRemoteDrift(context.Background(), env, map[string]string{}, true, "refs/heads/prep-new", "refs/remotes/origin/prep-new", "origin/prep-new", false); err != nil {
		t.Fatalf("absent optional branch returned error: %v", err)
	}
}

func (s *site) dryRun(dir string, extraEnv []string, args ...string) (code int, stdout, stderr string) {
	s.t.Helper()
	var outBuf, errBuf bytes.Buffer
	envVars := slices.Clone(s.env)
	for _, kv := range extraEnv {
		k, _, _ := strings.Cut(kv, "=")
		prefix := k + "="
		filtered := envVars[:0]
		for _, e := range envVars {
			if !strings.HasPrefix(e, prefix) {
				filtered = append(filtered, e)
			}
		}
		envVars = append(filtered, kv)
	}
	env := guardutil.Env{RepoRoot: dir, Environ: envVars, Stdout: &outBuf, Stderr: &errBuf}
	code = RunWithOptions(context.Background(), env, args, Options{
		StdinIsTTY: func() bool { return false },
		OpenPage:   func(string) error { s.t.Fatal("dry-run called OpenPage"); return nil },
	})
	return code, outBuf.String(), errBuf.String()
}

func (s *site) cloneOther() string {
	s.t.Helper()
	other := filepath.Join(filepath.Dir(s.root), "other")
	if _, err := os.Stat(other); os.IsNotExist(err) {
		s.git(filepath.Dir(s.root), "clone", "-q", filepath.Join(filepath.Dir(s.root), "origin.git"), other)
		s.git(other, "config", "user.name", gittest.Name)
		s.git(other, "config", "user.email", gittest.Email)
	}
	return other
}

func (s *site) writeApprovalAt(repoDir, id string, state store.State, when string) string {
	s.t.Helper()
	reg, err := projects.Load(repoDir)
	if err != nil {
		s.t.Fatal(err)
	}
	dir := store.DirFor(store.KindIssue, state, id, ".trackers/z-nile")
	item := store.Item{ID: id, Kind: store.KindIssue, State: state, Dir: dir, Doc: dir + "/" + id + ".md", Root: ".trackers/z-nile"}
	parts, _, err := query.CollectContract(repoDir, reg, item)
	if err != nil {
		s.t.Fatal(err)
	}
	row := query.ApprovalRow{When: when, Who: gittest.Name, Hash: query.HashContract(parts), Parts: query.PartHashes(parts)}
	txt, err := query.RenderApproval([]query.ApprovalRow{row})
	if err != nil {
		s.t.Fatal(err)
	}
	p := filepath.Join(repoDir, filepath.FromSlash(dir), "approval.md")
	if err := os.WriteFile(p, []byte(txt), 0o644); err != nil {
		s.t.Fatal(err)
	}
	return row.Hash
}

func (s *site) seedActiveLayer(raft, id, slug string, withLocalWT bool) (wt, layer string) {
	s.t.Helper()
	rdir := ".trackers/z-nile/rafts/active/" + raft
	s.write(rdir+"/"+raft+".md", "---\nid: "+raft+"\ntype: chore\ntitle: Raft "+raft+"\nslug: "+slug+"-raft\nissues: ["+id+"]\nstatus: active\ndesign: ready\n---\n\n# "+raft+"\n\n## Order & dependencies\n"+id+"\n")
	s.write(rdir+"/check.sh", "#!/usr/bin/env bash\ntrue\n")
	idir := ".trackers/z-nile/issues/active/" + id
	s.write(idir+"/"+id+".md", "---\nid: "+id+"\ntype: chore\ntitle: Title "+id+"\nslug: "+slug+"\nraft: "+raft+"\ndepends_on: []\nrisk: normal\napproval: pre-code\ndesign: ready\nstatus: active\n---\n\n# "+id+"\n\n## Problem\nP.\n\n## Solution\nS.\n\n## Acceptance criteria\n- AC1: ok\n\n## Open to the human\nnone\n")
	s.write(idir+"/check.sh", "#!/usr/bin/env bash\ntrue\n")
	s.write(idir+"/acceptance/ok.spec.luau", "return {}\n")
	writeTestExplainer(s.t, s.root, filepath.Join(s.root, idir), id)
	s.push()
	layer = raft + "/1/" + id
	if withLocalWT {
		wt = filepath.Join(s.root, ".worktree", raft)
		s.git(s.root, "worktree", "add", "-q", "-b", layer, wt, "origin/main")
		if err := os.WriteFile(filepath.Join(wt, "work.txt"), []byte("x\n"), 0o644); err != nil {
			s.t.Fatal(err)
		}
		s.git(wt, "add", ".")
		s.git(wt, "commit", "-qm", id+": work")
		s.git(wt, "push", "-q", "-u", "origin", layer)
		return wt, layer
	}
	other := s.cloneOther()
	s.git(other, "fetch", "-q", "origin", "main")
	s.git(other, "checkout", "-q", "-B", layer, "origin/main")
	if err := os.WriteFile(filepath.Join(other, "work.txt"), []byte("x\n"), 0o644); err != nil {
		s.t.Fatal(err)
	}
	s.git(other, "add", ".")
	s.git(other, "commit", "-qm", id+": work")
	s.git(other, "push", "-q", "origin", layer)
	s.git(s.root, "fetch", "-q", "origin", "refs/heads/"+layer+":refs/remotes/origin/"+layer)
	return "", layer
}

func TestDryRunActivePublishOnlyNonTopBranchOKAndBehindOriginFails(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	wt, layer := s.seedActiveLayer("R0010", "c0010", "active-pub", true)
	// Record approval locally on layer, do not push yet.
	s.writeApprovalAt(wt, "c0010", store.StateActive, "2026-12-27T10:00:00Z")
	s.git(wt, "add", ".")
	s.git(wt, "commit", "-qm", "tracker: approve c0010")
	// Check out a detached non-top branch with a dirty file: publishOnly must still succeed.
	s.git(wt, "checkout", "-q", "--detach", "origin/main")
	if err := os.WriteFile(filepath.Join(wt, "scratch.txt"), []byte("dirty\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := s.dryRun(s.root, nil, "--dry-run", "c0010")
	if code != 0 || !strings.Contains(stdout, "run: zn approve c0010 --publish") {
		t.Fatalf("active publishOnly on non-top branch = (%d, %q, %q), want 0 with --publish", code, stdout, stderr)
	}
	// Advance origin/<layer> so local layer is behind: publishOnly must fail.
	other := s.cloneOther()
	s.git(other, "fetch", "-q", "origin", layer)
	s.git(other, "checkout", "-q", "-B", layer, "origin/"+layer)
	if err := os.WriteFile(filepath.Join(other, "ahead.txt"), []byte("ahead\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.git(other, "add", "ahead.txt")
	s.git(other, "commit", "-qm", "ahead")
	s.git(other, "push", "-q", "origin", layer)
	s.git(wt, "fetch", "-q", "origin", layer)
	code2, _, stderr2 := s.dryRun(s.root, nil, "--dry-run", "c0010")
	if code2 == 0 || (!strings.Contains(strings.ToLower(stderr2), "behind") && !strings.Contains(strings.ToLower(stderr2), "non-fast-forward")) {
		t.Fatalf("active publishOnly behind origin = (%d, %q), want non-zero mentioning behind/non-fast-forward", code2, stderr2)
	}
}

func TestDryRunBacklogPublishOnlyUnparseableProvenanceFails(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.issue("c0010", "bad-prov", "S.")
	writeTestExplainer(s.t, s.root, filepath.Join(s.root, issueDir("c0010")), "c0010")
	s.push()
	wt := filepath.Join(s.root, ".worktree", "prep-bad-prov")
	s.git(s.root, "worktree", "add", "-q", "-b", "prep-bad-prov", wt, "origin/main")
	s.writeApprovalAt(wt, "c0010", store.StateBacklog, "2026-12-27T10:00:00Z")
	if err := os.WriteFile(filepath.Join(wt, issueDir("c0010"), "provenance.md"), []byte("not a provenance table\n"), 0o644); err != nil {
		s.t.Fatal(err)
	}
	s.git(wt, "add", ".")
	s.git(wt, "commit", "-qm", "approve c0010 with bad prov")
	code, _, stderr := s.dryRun(s.root, nil, "--dry-run", "c0010")
	if code == 0 || !strings.Contains(stderr, "provenance.md") {
		t.Fatalf("backlog publishOnly bad provenance = (%d, %q), want non-zero naming provenance.md", code, stderr)
	}
}

func TestDryRunStaleOriginMainOnApprovedIssueFails(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.issue("c0010", "already-ok", "S.")
	s.writeApprovalAt(s.root, "c0010", store.StateBacklog, "2026-12-27T10:00:00Z")
	s.push()
	other := s.cloneOther()
	if err := os.WriteFile(filepath.Join(other, "advance.txt"), []byte("new\n"), 0o644); err != nil {
		s.t.Fatal(err)
	}
	s.git(other, "add", "advance.txt")
	s.git(other, "commit", "-qm", "advance main")
	s.git(other, "push", "-q", "origin", "main")
	code, _, stderr := s.dryRun(s.root, nil, "--dry-run", "c0010")
	if code == 0 || !strings.Contains(strings.ToLower(stderr), "remote drift") {
		t.Fatalf("stale origin/main on approved issue = (%d, %q), want non-zero mentioning remote drift", code, stderr)
	}
}

func TestDryRunHigherRemoteLayerOnLocalRaftWorktreeFails(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.seedActiveLayer("R0010", "c0010", "local-higher", true)
	other := s.cloneOther()
	s.git(other, "fetch", "-q", "origin", "main")
	s.git(other, "checkout", "-q", "-B", "R0010/2/c0011", "origin/main")
	if err := os.WriteFile(filepath.Join(other, "top.txt"), []byte("top\n"), 0o644); err != nil {
		s.t.Fatal(err)
	}
	s.git(other, "add", "top.txt")
	s.git(other, "commit", "-qm", "c0011: top")
	s.git(other, "push", "-q", "origin", "R0010/2/c0011")
	code, _, stderr := s.dryRun(s.root, nil, "--dry-run", "c0010")
	if code == 0 || !strings.Contains(stderr, "R0010/2/c0011") {
		t.Fatalf("higher remote layer on local raft wt = (%d, %q), want non-zero naming R0010/2/c0011", code, stderr)
	}
}

func TestDryRunRemoteOnlyPrepBranchCollisionFails(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.push()
	wt := filepath.Join(s.root, ".worktree", "prep-collide")
	s.git(s.root, "worktree", "add", "-q", "-b", "prep-collide", wt, "origin/main")
	// Seed directly in wt.
	dir := filepath.Join(wt, issueDir("c0010"))
	if err := os.MkdirAll(filepath.Join(dir, "acceptance"), 0o755); err != nil {
		s.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "c0010.md"), []byte("---\nid: c0010\ntype: chore\ntitle: Collide\nslug: collide\nraft: \ndepends_on: []\nrisk: normal\ndesign: ready\nstatus: prepared\n---\n\n# c0010\n\n## Problem\nP.\n\n## Solution\nS.\n\n## Acceptance criteria\n- AC1: ok\n\n## Open to the human\nnone\n"), 0o644); err != nil {
		s.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "check.sh"), []byte("#!/usr/bin/env bash\ntrue\n"), 0o755); err != nil {
		s.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "acceptance", "ok.spec.luau"), []byte("return {}\n"), 0o644); err != nil {
		s.t.Fatal(err)
	}
	writeTestExplainer(s.t, wt, dir, "c0010")
	s.git(wt, "add", ".")
	s.git(wt, "commit", "-qm", "prep c0010")
	// Push prep-collide from other clone so local has no refs/remotes/origin/prep-collide.
	other := s.cloneOther()
	s.git(other, "fetch", "-q", "origin", "main")
	s.git(other, "checkout", "-q", "-B", "prep-collide", "origin/main")
	if err := os.WriteFile(filepath.Join(other, "collide.txt"), []byte("c\n"), 0o644); err != nil {
		s.t.Fatal(err)
	}
	s.git(other, "add", "collide.txt")
	s.git(other, "commit", "-qm", "remote collide")
	s.git(other, "push", "-q", "origin", "prep-collide")

	code, _, stderr := s.dryRun(wt, nil, "--dry-run", "c0010")
	if code == 0 || !strings.Contains(strings.ToLower(stderr), "remote drift") {
		t.Fatalf("remote-only prep collision = (%d, %q), want non-zero mentioning remote drift", code, stderr)
	}
}

func TestDryRunDeletedRemoteOriginLayerFails(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	_, layer := s.seedActiveLayer("R0010", "c0010", "deleted-layer", false)
	other := s.cloneOther()
	s.git(other, "push", "-q", "origin", ":refs/heads/"+layer)
	code, _, stderr := s.dryRun(s.root, nil, "--dry-run", "c0010")
	if code == 0 || !strings.Contains(strings.ToLower(stderr), "remote drift") {
		t.Fatalf("deleted remote origin-layer = (%d, %q), want non-zero mentioning remote drift", code, stderr)
	}
}

func TestDryRunDoneAndClosedOnMainRefused(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.write(".trackers/z-nile/issues/done/c0010/c0010.md", "---\nid: c0010\ntype: chore\ntitle: Done\nslug: done-item\nraft: \ndepends_on: []\nrisk: normal\ndesign: ready\nstatus: done\n---\n\n# c0010\n\n## Problem\nP.\n\n## Solution\nS.\n\n## Acceptance criteria\n- AC1: ok\n")
	s.write(".trackers/z-nile/issues/done/c0010/check.sh", "#!/usr/bin/env bash\ntrue\n")
	s.write(".trackers/z-nile/issues/c0011/c0011.md", "---\nid: c0011\ntype: chore\ntitle: Closed\nslug: closed-item\nraft: \ndepends_on: []\nrisk: normal\ndesign: ready\nstatus: closed-quiet-red-owl\nwont_do: nope\n---\n\n# c0011\n\n## Problem\nP.\n\n## Solution\nS.\n\n## Acceptance criteria\n- AC1: ok\n")
	s.write(".trackers/z-nile/issues/c0011/check.sh", "#!/usr/bin/env bash\ntrue\n")
	s.push()
	if code, _, stderr := s.dryRun(s.root, nil, "--dry-run", "c0010"); code == 0 || !strings.Contains(stderr, "done") {
		t.Fatalf("done issue dry-run = (%d, %q), want non-zero mentioning done", code, stderr)
	}
	if code, _, stderr := s.dryRun(s.root, nil, "--dry-run", "c0011"); code == 0 || !strings.Contains(stderr, "closed") {
		t.Fatalf("closed issue dry-run = (%d, %q), want non-zero mentioning closed", code, stderr)
	}
}

func TestDryRunOfflineFallbackAndPublishOffWarning(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.issue("c0010", "offline-ok", "S.")
	writeTestExplainer(s.t, s.root, filepath.Join(s.root, issueDir("c0010")), "c0010")
	s.push()
	s.git(s.root, "remote", "set-url", "origin", filepath.Join(s.root, "no-such-origin.git"))
	code, stdout, stderr := s.dryRun(s.root, []string{"PICKMAN_PUBLISH=0"}, "--dry-run", "c0010")
	if code != 0 || !strings.Contains(stdout, "run: zn approve c0010") {
		t.Fatalf("offline dry-run = (%d, %q, %q), want 0 with run: zn approve c0010", code, stdout, stderr)
	}
	if !strings.Contains(stderr, "warning:") || !strings.Contains(stderr, "PICKMAN_PUBLISH=0") {
		t.Fatalf("expected offline and PICKMAN_PUBLISH=0 warnings, got stderr=%q", stderr)
	}
}

func TestDryRunPushedPrepDeletedOnOriginFails(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.issue("c0010", "pushed-del", "Old.")
	s.push()
	wt := filepath.Join(s.root, ".worktree", "prep-pushed-del")
	s.git(s.root, "worktree", "add", "-q", "-b", "prep-pushed-del", wt, "origin/main")
	mainRoot := s.root
	s.root = wt
	s.issueSolution("c0010", "Branch own design.")
	s.root = mainRoot
	writeTestExplainer(s.t, wt, filepath.Join(wt, issueDir("c0010")), "c0010")
	s.writeApprovalAt(wt, "c0010", store.StateBacklog, "2026-12-27T10:00:00Z")
	s.git(wt, "add", "-A")
	s.git(wt, "commit", "-qm", "approve c0010 on prep-pushed-del")
	s.git(wt, "push", "-q", "-u", "origin", "prep-pushed-del")
	// Confirm green while remote branch exists.
	if code, stdout, stderr := s.dryRun(s.root, nil, "--dry-run", "c0010"); code != 0 || !strings.Contains(stdout, "run: none (already approved)") {
		t.Fatalf("pushed prep baseline = (%d, %q, %q), want 0", code, stdout, stderr)
	}
	// Delete branch from another clone so local tracking ref stays stale.
	other := s.cloneOther()
	s.git(other, "push", "-q", "origin", ":refs/heads/prep-pushed-del")
	code, _, stderr := s.dryRun(s.root, nil, "--dry-run", "c0010")
	if code == 0 || !strings.Contains(strings.ToLower(stderr), "remote drift") {
		t.Fatalf("deleted pushed prep branch = (%d, %q), want non-zero mentioning remote drift", code, stderr)
	}
}

func TestDryRunPushedDetachedRaftTopLayerDriftFails(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	wt, layer := s.seedActiveLayer("R0010", "c0010", "pushed-detached", true)
	s.writeApprovalAt(wt, "c0010", store.StateActive, "2026-12-27T10:00:00Z")
	s.git(wt, "add", ".")
	s.git(wt, "commit", "-qm", "tracker: approve c0010")
	s.git(wt, "push", "-q", "origin", layer)
	// Detach the local raft worktree HEAD so dry-run must inspect r.topLayer instead of HEAD.
	s.git(wt, "checkout", "-q", "--detach", "origin/main")
	// Move origin/<layer> from another clone while local tracking ref stays stale.
	other := s.cloneOther()
	s.git(other, "fetch", "-q", "origin", layer)
	s.git(other, "checkout", "-q", "-B", layer, "origin/"+layer)
	if err := os.WriteFile(filepath.Join(other, "drift.txt"), []byte("drift\n"), 0o644); err != nil {
		s.t.Fatal(err)
	}
	s.git(other, "add", "drift.txt")
	s.git(other, "commit", "-qm", "remote drift")
	s.git(other, "push", "-q", "origin", layer)
	code, _, stderr := s.dryRun(s.root, nil, "--dry-run", "c0010")
	if code == 0 || !strings.Contains(strings.ToLower(stderr), "remote drift") {
		t.Fatalf("pushed detached raft topLayer drift = (%d, %q), want non-zero mentioning remote drift", code, stderr)
	}
}

func TestDryRunPushedHigherRemoteLayerFails(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name        string
		raft, id    string
		withLocalWT bool
	}{
		{"origin-layer", "R0010", "c0010", false},
		{"local-raft-wt", "R0011", "c0011", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s := newSite(t)
			wt, layer := s.seedActiveLayer(tc.raft, tc.id, "pushed-higher-"+tc.id, tc.withLocalWT)
			other := s.cloneOther()
			if tc.withLocalWT {
				s.writeApprovalAt(wt, tc.id, store.StateActive, "2026-12-27T10:00:00Z")
				s.git(wt, "add", ".")
				s.git(wt, "commit", "-qm", "tracker: approve "+tc.id)
				s.git(wt, "push", "-q", "origin", layer)
			} else {
				s.git(other, "fetch", "-q", "origin", layer)
				s.git(other, "checkout", "-q", "-B", layer, "origin/"+layer)
				s.writeApprovalAt(other, tc.id, store.StateActive, "2026-12-27T10:00:00Z")
				s.git(other, "add", ".")
				s.git(other, "commit", "-qm", "tracker: approve "+tc.id)
				s.git(other, "push", "-q", "origin", layer)
				s.git(s.root, "fetch", "-q", "origin", "refs/heads/"+layer+":refs/remotes/origin/"+layer)
			}
			// Push a higher layer from other.
			higher := tc.raft + "/2/c0099"
			s.git(other, "fetch", "-q", "origin", "main")
			s.git(other, "checkout", "-q", "-B", higher, "origin/main")
			if err := os.WriteFile(filepath.Join(other, "higher.txt"), []byte("top\n"), 0o644); err != nil {
				s.t.Fatal(err)
			}
			s.git(other, "add", "higher.txt")
			s.git(other, "commit", "-qm", "c0099: higher")
			s.git(other, "push", "-q", "origin", higher)
			code, _, stderr := s.dryRun(s.root, nil, "--dry-run", tc.id)
			if code == 0 || !strings.Contains(stderr, higher) {
				t.Fatalf("pushed higher remote layer (%s) = (%d, %q), want non-zero naming %s", tc.name, code, stderr, higher)
			}
		})
	}
}

func TestDryRunBacklogPublishOnlyCorruptOriginProvenanceFails(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.issue("c0010", "bad-origin-prov", "S.")
	writeTestExplainer(s.t, s.root, filepath.Join(s.root, issueDir("c0010")), "c0010")
	// Corrupt origin/main's provenance.md before pushing.
	s.write(issueDir("c0010")+"/provenance.md", "corrupt origin provenance\n")
	s.push()
	wt := filepath.Join(s.root, ".worktree", "prep-bad-origin-prov")
	s.git(s.root, "worktree", "add", "-q", "-b", "prep-bad-origin-prov", wt, "origin/main")
	// Worktree holds valid local approval.md and provenance.md matching origin/main's contract.
	hash := s.writeApprovalAt(wt, "c0010", store.StateBacklog, "2026-12-27T10:00:00Z")
	validProv := "# Provenance: c0010\n\n| when | event | actor | detail |\n|---|---|---|---|\n| 2026-12-27 10:00 | approved | human:" + gittest.Name + " | design=" + hash[:12] + " |\n"
	if err := os.WriteFile(filepath.Join(wt, issueDir("c0010"), "provenance.md"), []byte(validProv), 0o644); err != nil {
		s.t.Fatal(err)
	}
	s.git(wt, "add", ".")
	s.git(wt, "commit", "-qm", "approve c0010 with valid local prov")
	code, _, stderr := s.dryRun(s.root, nil, "--dry-run", "c0010")
	if code == 0 || !strings.Contains(stderr, "provenance.md") {
		t.Fatalf("backlog publishOnly corrupt origin provenance = (%d, %q), want non-zero naming provenance.md", code, stderr)
	}
}
