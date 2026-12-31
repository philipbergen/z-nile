package publish_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"znile/internal/frontmatter"
	"znile/internal/gittest"
	"znile/internal/publish"
)

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	return gittest.Run(t, dir, gittest.Env(t), args...)
}

func writePubFile(t *testing.T, dir, rel, content string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestItemPathAndAllowed(t *testing.T) {
	t.Parallel()
	if id, rel, root, ok := publish.ItemPath(".trackers/z-nile/issues/active/c0520/c0520.md"); !ok || id != "c0520" || rel != "c0520.md" || root != ".trackers/z-nile" {
		t.Fatalf("ItemPath active issue = (%q, %q, %q, %v)", id, rel, root, ok)
	}
	if id, rel, root, ok := publish.ItemPath("pickman/.tracker/rafts/R0010/acceptance/a.spec.luau"); !ok || id != "R0010" || rel != "acceptance/a.spec.luau" || root != "pickman/.tracker" {
		t.Fatalf("ItemPath legacy shape raft = (%q, %q, %q, %v)", id, rel, root, ok)
	}
	if id, rel, root, ok := publish.ItemPath(".trackers/__root__/issues/f0001/check.sh"); !ok || id != "f0001" || rel != "check.sh" || root != ".trackers/__root__" {
		t.Fatalf("ItemPath root catch-all = (%q, %q, %q, %v)", id, rel, root, ok)
	}
	for _, bad := range []string{
		"",
		"/abs/.trackers/z-nile/issues/c0010/c0010.md",
		"tracker/issues/c0010/c0010.md",
		".trackers/next/issues/c0010/c0010.md",
		".trackers/watch-passed/issues/c0010/c0010.md",
		".trackers/z-nile/issues/R0010/R0010.md",
		".trackers/z-nile/rafts/c0010/c0010.md",
		".trackers/z-nile/issues/c0010/.",
		".trackers/z-nile/issues/c0010/..",
		".trackers/z-nile/issues/c0010/a/../b",
		".trackers/z-nile/issues/c0010/bad space.md",
	} {
		if _, _, _, ok := publish.ItemPath(bad); ok {
			t.Errorf("ItemPath(%q) = true, want false", bad)
		}
	}

	roots := []string{".trackers/z-nile"}
	for _, good := range []string{
		".trackers/next",
		".trackers/z-nile/issues/c0010/c0010.md",
		".trackers/z-nile/issues/c0010/check.sh",
		".trackers/z-nile/issues/c0010/provenance.md",
		".trackers/z-nile/issues/c0010/spend.md",
		".trackers/z-nile/issues/c0010/approval.md",
		".trackers/z-nile/issues/c0010/rework.md",
		".trackers/z-nile/rafts/R0010/R0010.md",
		".trackers/z-nile/rafts/R0010/check.sh",
		".trackers/z-nile/rafts/R0010/provenance.md",
	} {
		if !publish.Allowed(good, roots, publish.CounterFile) {
			t.Errorf("Allowed(%q) = false, want true", good)
		}
	}
	for _, bad := range []string{
		"z-nile/next",
		"tracker/next",
		"z-nile/projects.toml",
		".trackers/other/issues/c0010/c0010.md",
		".trackers/z-nile/rafts/R0010/spend.md",
		".trackers/z-nile/rafts/R0010/approval.md",
		".trackers/z-nile/rafts/R0010/rework.md",
		".trackers/z-nile/issues/c0010/acceptance/a.spec.luau",
	} {
		if publish.Allowed(bad, roots, publish.CounterFile) {
			t.Errorf("Allowed(%q) = true, want false", bad)
		}
	}
}

func TestCounterRewriteAndEditGuards(t *testing.T) {
	t.Parallel()
	if err := publish.ValidateCounterRaise("", false, "issue 1 alpha-beta\nraft 1 alpha-beta\n"); err != nil {
		t.Fatalf("initial counter: %v", err)
	}
	if err := publish.ValidateCounterRaise("issue 5 a\nraft 2 a\n", true, "issue 6 b\nraft 2 b\n"); err != nil {
		t.Fatalf("raise counter: %v", err)
	}
	for _, bad := range []struct {
		existing string
		has      bool
		content  string
	}{
		{"issue 5 a\nraft 2 a\n", true, "issue 4 b\nraft 2 b\n"},
		{"issue 5 a\nraft 2 a\n", true, "issue 5 b\nraft 1 b\n"},
		{"issue 5 a\nraft 2 a\n", true, "issue 05 b\nraft 2 b\n"},
		{"issue 5 a\nraft 2 a\n", true, "issue 10001 b\nraft 2 b\n"},
		{"issue 5 a\nraft 2 a\n", true, "issue 6 a--b\nraft 2 a--b\n"},
		{"tombstone\n", true, "issue 6 b\nraft 2 b\n"},
		{"", false, "issue 1 a\nraft 1 a\n\n"},
	} {
		if err := publish.ValidateCounterRaise(bad.existing, bad.has, bad.content); err == nil {
			t.Errorf("ValidateCounterRaise(%q, %v, %q) succeeded", bad.existing, bad.has, bad.content)
		}
	}

	got := publish.RewriteCheckPaths(
		"run .trackers/z-nile/issues/c0010/check.sh and .trackers/z-nile/issues/c00100/x and .trackers/z-nile/issues/c0010-extra",
		map[string]string{"c0010": ".trackers/z-nile/issues/active/c0010"},
	)
	if !strings.Contains(got, ".trackers/z-nile/issues/active/c0010/check.sh") ||
		!strings.Contains(got, ".trackers/z-nile/issues/c00100/x") ||
		!strings.Contains(got, ".trackers/z-nile/issues/c0010-extra") {
		t.Fatalf("RewriteCheckPaths = %q", got)
	}

	baseDoc := "---\nid: c0010\nslug: test\nstatus: new-alpha-beta-gamma\n---\n\n# body\n"
	statusEdit := "---\nid: c0010\nslug: test\nstatus: preparing-one-two-three\n---\n\n# body\n"
	closeEdit := "---\nid: c0010\nslug: test\nstatus: closed-one-two-three\nwont_do: duplicate\n---\n\n# body\n"
	badClose := "---\nid: c0010\nslug: test\nstatus: closed-one-two-three\n---\n\n# body\n"
	if err := publish.ValidateExistingEdit("c0010", baseDoc, statusEdit); err != nil {
		t.Fatalf("status edit: %v", err)
	}
	if err := publish.ValidateExistingEdit("c0010", baseDoc, closeEdit); err != nil {
		t.Fatalf("close edit: %v", err)
	}
	if err := publish.ValidateExistingEdit("c0010", baseDoc, badClose); err == nil {
		t.Fatal("closed without wont_do succeeded")
	}
	if err := publish.ValidateExistingEdit("c0010", closeEdit, statusEdit); err == nil {
		t.Fatal("editing closed doc succeeded")
	}
	if err := publish.ValidateMovedEdit("c0010", baseDoc, closeEdit); err == nil {
		t.Fatal("move-time close succeeded")
	}
}

func TestValidateChangesGuardCallbacks(t *testing.T) {
	t.Parallel()
	baseDoc := "---\nid: c0010\nslug: test\nstatus: new-a-b-c\n---\n\n# body\n"
	orig := map[string]string{
		".trackers/z-nile/issues/c0010/c0010.md": baseDoc,
	}
	modes := map[string]string{
		".trackers/z-nile/issues/c0010/c0010.md": "100644",
	}
	read := func(p string) (string, bool, error) {
		v, ok := orig[p]
		return v, ok, nil
	}
	roots := []string{".trackers/z-nile"}

	// Fail closed without callbacks
	for _, f := range []string{"provenance.md", "spend.md", "rework.md"} {
		ch := []publish.Change{{Path: ".trackers/z-nile/issues/c0010/" + f, Content: "row\n"}}
		if err := publish.ValidateChanges(ch, modes, read, roots, publish.CounterFile, publish.GuardOptions{}); err == nil {
			t.Errorf("unconfigured %s write succeeded", f)
		}
	}

	// Succeed when callback approves
	err := publish.ValidateChanges(
		[]publish.Change{{Path: ".trackers/z-nile/issues/c0010/provenance.md", Content: "row\n"}},
		modes, read, roots, publish.CounterFile,
		publish.GuardOptions{
			ValidateProvenance: func(path, id, existing string, hasExisting bool, content string, active bool) error {
				if id != "c0010" || hasExisting || active {
					return errors.New("unexpected args")
				}
				return nil
			},
		},
	)
	if err != nil {
		t.Fatalf("configured ValidateProvenance failed: %v", err)
	}
}

// serial: changes the process's environment (t.Setenv)
func TestCommitCASRetryMoveNoopAndBroker(t *testing.T) {
	t.Setenv("ZN_PUBLISH_BROKER", "")
	t.Setenv("ZN_PUBLISH_TOKEN", "")

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	tmp := t.TempDir()
	bare := filepath.Join(tmp, "origin.git")
	work := filepath.Join(tmp, "work")
	peer := filepath.Join(tmp, "peer")
	runGit(t, tmp, "init", "-q", "--bare", "-b", "main", bare)
	runGit(t, tmp, "init", "-q", "-b", "main", work)

	doc := "---\nid: c0010\ntype: chore\nslug: test\nstatus: new-a-b-c\n---\n\n# c0010\n"
	writePubFile(t, work, "z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writePubFile(t, work, ".trackers/next", "issue 11 alpha\nraft 2 alpha\n")
	writePubFile(t, work, ".trackers/z-nile/issues/c0010/c0010.md", doc)
	writePubFile(t, work, ".trackers/z-nile/issues/c0010/check.sh", "#!/usr/bin/env bash\n# .trackers/z-nile/issues/c0010\n")
	_ = os.Chmod(filepath.Join(work, ".trackers/z-nile/issues/c0010/check.sh"), 0o755)
	runGit(t, work, "add", "-A")
	runGit(t, work, "-c", "user.name=test", "-c", "user.email=test@example.invalid", "commit", "-qm", "seed")
	runGit(t, work, "remote", "add", "origin", bare)
	runGit(t, work, "push", "-qu", "origin", "main")
	runGit(t, tmp, "clone", "-q", bare, peer)

	env := gittest.Env(t)
	realGit := gittest.RealGit(t)
	// CAS conflict and retry
	raced := false
	res, err := publish.Commit(ctx, work, func(snap publish.Snapshot) ([]publish.Change, error) {
		cur, ok, err := snap.Read(".trackers/z-nile/issues/c0010/c0010.md")
		if err != nil || !ok {
			t.Fatalf("snap.Read: %v %v", ok, err)
		}
		upd, err := frontmatter.SetField(cur, "status", "preparing-x-y-z")
		if err != nil {
			return nil, err
		}
		return []publish.Change{{Path: ".trackers/z-nile/issues/c0010/c0010.md", Content: upd}}, nil
	}, func() string { return "tracker: c0010 preparing" }, publish.Options{
		AuthorName:  "test",
		AuthorEmail: "test@example.invalid",
		RetryDelay:  5 * time.Millisecond,
		Env:         env,
		BeforePush: func(attempt int, _, _ string) {
			if attempt == 1 && !raced {
				raced = true
				writePubFile(t, peer, ".trackers/next", "issue 12 beta\nraft 2 beta\n")
				runGit(t, peer, "add", ".trackers/next")
				runGit(t, peer, "-c", "user.name=peer", "-c", "user.email=peer@example.invalid", "commit", "-qm", "peer")
				runGit(t, peer, "push", "-q", "origin", "main")
			}
		},
	})
	if err != nil || res.Attempts != 2 || res.SHA == "" {
		t.Fatalf("CAS retry = %+v, %v", res, err)
	}

	// Broker test
	bdir := filepath.Join(tmp, "broker")
	if err := os.MkdirAll(bdir, 0o755); err != nil {
		t.Fatal(err)
	}
	go func() {
		deadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) {
			entries, _ := os.ReadDir(bdir)
			for _, e := range entries {
				if !strings.HasSuffix(e.Name(), ".req") {
					continue
				}
				reqPath := filepath.Join(bdir, e.Name())
				raw, err := os.ReadFile(reqPath)
				if err != nil {
					continue
				}
				var req struct {
					Token string `json:"token"`
					SHA   string `json:"sha"`
					Base  string `json:"base"`
				}
				_ = json.Unmarshal(raw, &req)
				_ = os.Remove(reqPath)
				okPush := req.Token == "secret" && req.SHA != "" && req.Base != ""
				if okPush {
					cmd := exec.Command(realGit, "push", "-q", "origin", req.SHA+":refs/heads/main")
					cmd.Dir = work
					cmd.Env = env
					if cmd.Run() != nil {
						okPush = false
					}
				}
				stem := strings.TrimSuffix(reqPath, ".req")
				rb, _ := json.Marshal(map[string]any{"ok": okPush, "message": "done"})
				_ = os.WriteFile(stem+".rtmp", rb, 0o644)
				_ = os.Rename(stem+".rtmp", stem+".res")
				return
			}
			time.Sleep(15 * time.Millisecond)
		}
	}()
	bres, err := publish.Commit(ctx, work, func(snap publish.Snapshot) ([]publish.Change, error) {
		return []publish.Change{{Path: ".trackers/next", Content: "issue 13 gamma\nraft 2 gamma\n"}}, nil
	}, func() string { return "tracker: broker" }, publish.Options{
		AuthorName:    "test",
		AuthorEmail:   "test@example.invalid",
		BrokerDir:     bdir,
		BrokerToken:   "secret",
		BrokerTimeout: 10 * time.Second,
		Env:           env,
	})
	if err != nil || bres.SHA == "" {
		t.Fatalf("broker Commit = %+v, %v", bres, err)
	}
}

func TestQuestionsPublishGuards(t *testing.T) {
	t.Parallel()
	roots := []string{".trackers/z-nile"}
	qPath := ".trackers/z-nile/issues/c0010/questions.md"
	docPath := ".trackers/z-nile/issues/c0010/c0010.md"
	doneQ := ".trackers/z-nile/issues/done/c0011/questions.md"
	doneDoc := ".trackers/z-nile/issues/done/c0011/c0011.md"
	closedQ := ".trackers/z-nile/issues/c0012/questions.md"
	closedDoc := ".trackers/z-nile/issues/c0012/c0012.md"
	existingQ := "## Q1: Port\n- **A**\n- **B**\n"
	files := map[string]string{
		docPath:   "---\nid: c0010\nstatus: prepared-red-fox-oak\n---\n",
		qPath:     existingQ,
		doneDoc:   "---\nid: c0011\nstatus: done-red-fox-oak\n---\n",
		doneQ:     existingQ,
		closedDoc: "---\nid: c0012\nstatus: closed-red-fox-oak\nwont_do: duplicate\n---\n",
		closedQ:   existingQ,
	}
	onOrigin := map[string]string{}
	for k := range files {
		onOrigin[k] = "100644"
	}
	read := func(p string) (string, bool, error) {
		v, ok := files[p]
		return v, ok, nil
	}
	if !publish.Allowed(qPath, roots, publish.CounterFile) {
		t.Fatalf("expected %s to be allowed", qPath)
	}
	// Valid answer preserving heading passes.
	if err := publish.ValidateChanges([]publish.Change{{Path: qPath, Content: existingQ + "\n**Answer:** A\n"}}, onOrigin, read, roots, publish.CounterFile, publish.GuardOptions{}); err != nil {
		t.Fatalf("valid questions.md publish failed: %v", err)
	}
	// Dropping heading refused.
	if err := publish.ValidateChanges([]publish.Change{{Path: qPath, Content: "**Answer:** A\n"}}, onOrigin, read, roots, publish.CounterFile, publish.GuardOptions{}); err == nil {
		t.Fatal("expected dropped heading to be refused")
	}
	// Done item refused.
	if err := publish.ValidateChanges([]publish.Change{{Path: doneQ, Content: existingQ + "\n**Answer:** A\n"}}, onOrigin, read, roots, publish.CounterFile, publish.GuardOptions{}); err == nil {
		t.Fatal("expected done item questions.md edit to be refused")
	}
	// Closed item refused.
	if err := publish.ValidateChanges([]publish.Change{{Path: closedQ, Content: existingQ + "\n**Answer:** A\n"}}, onOrigin, read, roots, publish.CounterFile, publish.GuardOptions{}); err == nil {
		t.Fatal("expected closed item questions.md edit to be refused")
	}
	// Missing sibling doc refused.
	noDoc := ".trackers/z-nile/issues/c0099/questions.md"
	if err := publish.ValidateChanges([]publish.Change{{Path: noDoc, Content: existingQ}}, onOrigin, read, roots, publish.CounterFile, publish.GuardOptions{}); err == nil {
		t.Fatal("expected orphan questions.md without doc to be refused")
	}
	// Raft questions.md allowed too.
	raftQ := ".trackers/z-nile/rafts/R0010/questions.md"
	raftDoc := ".trackers/z-nile/rafts/R0010/R0010.md"
	files[raftDoc] = "---\nid: R0010\nstatus: prepared-red-fox-oak\n---\n"
	onOrigin[raftDoc] = "100644"
	if err := publish.ValidateChanges([]publish.Change{{Path: raftQ, Content: existingQ}}, onOrigin, read, roots, publish.CounterFile, publish.GuardOptions{}); err != nil {
		t.Fatalf("valid raft questions.md publish failed: %v", err)
	}
}

func TestValidateStopRaftMoveEdit(t *testing.T) {
	t.Parallel()
	roots := []string{".trackers/z-nile"}
	tip1 := "1111111111111111111111111111111111111111"
	tip2 := "2222222222222222222222222222222222222222"
	from := ".trackers/z-nile/rafts/active/R0010/R0010.md"
	to := ".trackers/z-nile/rafts/R0010/R0010.md"
	oldDoc := "---\nid: R0010\nstatus: active-a-b-c\n---\n# R0010\n"
	files := map[string]string{from: oldDoc}
	onOrigin := map[string]string{from: "100644"}
	read := func(p string) (string, bool, error) {
		v, ok := files[p]
		return v, ok, nil
	}
	good := "---\nid: R0010\nstatus: prepared-d-e-f\nstops: 1\nstopped_tip: " + tip1 + "\n---\n# R0010\n"
	if err := publish.ValidateChanges([]publish.Change{{From: from, Path: to, Content: good}}, onOrigin, read, roots, publish.CounterFile, publish.GuardOptions{}); err != nil {
		t.Fatalf("valid active->backlog raft stop edit refused: %v", err)
	}
	// Reject skip (+2), missing stopped_tip, non-hex tip, and extra key.
	for _, tc := range []struct {
		name, content string
	}{
		{"skip increment", "---\nid: R0010\nstatus: prepared-d-e-f\nstops: 2\nstopped_tip: " + tip1 + "\n---\n# R0010\n"},
		{"missing tip", "---\nid: R0010\nstatus: prepared-d-e-f\nstops: 1\n---\n# R0010\n"},
		{"bad hex tip", "---\nid: R0010\nstatus: prepared-d-e-f\nstops: 1\nstopped_tip: nothex\n---\n# R0010\n"},
		{"extra key", "---\nid: R0010\nstatus: prepared-d-e-f\nstops: 1\nstopped_tip: " + tip1 + "\ntitle: hacked\n---\n# R0010\n"},
	} {
		if err := publish.ValidateChanges([]publish.Change{{From: from, Path: to, Content: tc.content}}, onOrigin, read, roots, publish.CounterFile, publish.GuardOptions{}); err == nil {
			t.Errorf("%s: expected refusal, got nil", tc.name)
		}
	}
	// Reject same stopped_tip on second stop.
	oldStopped := "---\nid: R0010\nstatus: active-a-b-c\nstops: 1\nstopped_tip: " + tip1 + "\n---\n# R0010\n"
	files[from] = oldStopped
	sameTip := "---\nid: R0010\nstatus: prepared-d-e-f\nstops: 2\nstopped_tip: " + tip1 + "\n---\n# R0010\n"
	if err := publish.ValidateChanges([]publish.Change{{From: from, Path: to, Content: sameTip}}, onOrigin, read, roots, publish.CounterFile, publish.GuardOptions{}); err == nil {
		t.Errorf("unchanged stopped_tip should be refused")
	}
	nextTip := "---\nid: R0010\nstatus: prepared-d-e-f\nstops: 2\nstopped_tip: " + tip2 + "\n---\n# R0010\n"
	if err := publish.ValidateChanges([]publish.Change{{From: from, Path: to, Content: nextTip}}, onOrigin, read, roots, publish.CounterFile, publish.GuardOptions{}); err != nil {
		t.Fatalf("valid second stop refused: %v", err)
	}
	// Reject backlog->active move carrying stops.
	bFrom := ".trackers/z-nile/rafts/R0020/R0020.md"
	bTo := ".trackers/z-nile/rafts/active/R0020/R0020.md"
	files[bFrom] = oldDoc
	onOrigin[bFrom] = "100644"
	if err := publish.ValidateChanges([]publish.Change{{From: bFrom, Path: bTo, Content: good}}, onOrigin, read, roots, publish.CounterFile, publish.GuardOptions{}); err == nil {
		t.Errorf("backlog->active move with stops should be refused")
	}
	// Reject issue move carrying stops.
	iFrom := ".trackers/z-nile/issues/active/c0010/c0010.md"
	iTo := ".trackers/z-nile/issues/c0010/c0010.md"
	files[iFrom] = "---\nid: c0010\nstatus: active-a-b-c\n---\n# c0010\n"
	onOrigin[iFrom] = "100644"
	iGood := "---\nid: c0010\nstatus: prepared-d-e-f\nstops: 1\nstopped_tip: " + tip1 + "\n---\n# c0010\n"
	if err := publish.ValidateChanges([]publish.Change{{From: iFrom, Path: iTo, Content: iGood}}, onOrigin, read, roots, publish.CounterFile, publish.GuardOptions{}); err == nil {
		t.Errorf("issue move with stops should be refused")
	}
}

func TestValidateIdeaDocGuard(t *testing.T) {
	t.Parallel()
	roots := []string{".trackers/z-nile"}
	docPath := ".trackers/z-nile/issues/c0005/c0005.md"
	existing := "---\nid: c0005\ntype: chore\ndesign: draft\nidea: challenged\nstatus: new-alpha-beta-gamma\n---\n\n## Problem\nOld.\n"
	next := "---\nid: c0005\ntype: chore\ndesign: draft\nidea: queued\nstatus: new-alpha-beta-gamma\n---\n\n## Problem\nOld.\n"
	files := map[string]string{docPath: existing}
	onOrigin := map[string]string{docPath: "100644"}
	read := func(p string) (string, bool, error) {
		v, ok := files[p]
		return v, ok, nil
	}
	// Nil ValidateIdeaDoc fails closed.
	if err := publish.ValidateChanges([]publish.Change{{Path: docPath, Content: next}}, onOrigin, read, roots, publish.CounterFile, publish.GuardOptions{}); err == nil {
		t.Fatal("expected nil ValidateIdeaDoc to refuse non-status edit")
	}
	// Handled error refuses.
	errRefuse := publish.ValidateChanges([]publish.Change{{Path: docPath, Content: next}}, onOrigin, read, roots, publish.CounterFile, publish.GuardOptions{
		ValidateIdeaDoc: func(path, id, ex, ct string) (bool, error) {
			return true, os.ErrPermission
		},
	})
	if errRefuse == nil {
		t.Fatal("expected ValidateIdeaDoc error to refuse")
	}
	// Handled nil allows.
	if err := publish.ValidateChanges([]publish.Change{{Path: docPath, Content: next}}, onOrigin, read, roots, publish.CounterFile, publish.GuardOptions{
		ValidateIdeaDoc: func(path, id, ex, ct string) (bool, error) {
			return path == docPath && id == "c0005", nil
		},
	}); err != nil {
		t.Fatalf("expected handled ValidateIdeaDoc to allow: %v", err)
	}
	// Active/done doc edit is not routed to ValidateIdeaDoc (fails closed).
	doneDocPath := ".trackers/z-nile/issues/done/c0006/c0006.md"
	files[doneDocPath] = existing
	onOrigin[doneDocPath] = "100644"
	if err := publish.ValidateChanges([]publish.Change{{Path: doneDocPath, Content: next}}, onOrigin, read, roots, publish.CounterFile, publish.GuardOptions{
		ValidateIdeaDoc: func(path, id, ex, ct string) (bool, error) {
			return true, nil
		},
	}); err == nil {
		t.Fatal("expected done doc edit to be refused even when ValidateIdeaDoc is configured")
	}
	retiredDocPath := ".trackers/z-nile/issues/retired/c0007/c0007.md"
	files[retiredDocPath] = existing
	onOrigin[retiredDocPath] = "100644"
	if err := publish.ValidateChanges([]publish.Change{{Path: retiredDocPath, Content: next}}, onOrigin, read, roots, publish.CounterFile, publish.GuardOptions{
		ValidateIdeaDoc: func(path, id, ex, ct string) (bool, error) {
			return true, nil
		},
	}); err == nil {
		t.Fatal("expected retired doc edit to be refused even when ValidateIdeaDoc is configured")
	}
}

func TestValidateOpenRuleHook(t *testing.T) {
	t.Parallel()
	roots := []string{".trackers/z-nile"}
	docPath := ".trackers/z-nile/issues/c0010/c0010.md"
	existing := "---\nid: c0010\ntype: chore\nstatus: new-a-b-c\n---\n\n## Open to the human\n- F1: Needs ruling.\n"
	next := existing + "  Ruled (user, 2026-12-30): ok\n"
	files := map[string]string{docPath: existing}
	onOrigin := map[string]string{docPath: "100644"}
	read := func(p string) (string, bool, error) {
		v, ok := files[p]
		return v, ok, nil
	}
	// Nil hook fails closed.
	if err := publish.ValidateChanges([]publish.Change{{Path: docPath, Content: next}}, onOrigin, read, roots, publish.CounterFile, publish.GuardOptions{}); err == nil {
		t.Fatal("expected nil ValidateOpenRule to refuse")
	}
	// Handled error refuses.
	if err := publish.ValidateChanges([]publish.Change{{Path: docPath, Content: next}}, onOrigin, read, roots, publish.CounterFile, publish.GuardOptions{
		ValidateOpenRule: func(_, _, _, _ string) (bool, error) { return true, os.ErrPermission },
	}); err == nil {
		t.Fatal("expected ValidateOpenRule error to refuse")
	}
	// Handled nil allows.
	if err := publish.ValidateChanges([]publish.Change{{Path: docPath, Content: next}}, onOrigin, read, roots, publish.CounterFile, publish.GuardOptions{
		ValidateOpenRule: func(path, id, _, _ string) (bool, error) { return path == docPath && id == "c0010", nil },
	}); err != nil {
		t.Fatalf("expected handled ValidateOpenRule to allow: %v", err)
	}
	// Active/done/retired paths never call the hook.
	for _, p := range []string{
		".trackers/z-nile/issues/active/c0010/c0010.md",
		".trackers/z-nile/issues/done/c0010/c0010.md",
		".trackers/z-nile/issues/retired/c0010/c0010.md",
	} {
		files[p] = existing
		onOrigin[p] = "100644"
		called := false
		if err := publish.ValidateChanges([]publish.Change{{Path: p, Content: next}}, onOrigin, read, roots, publish.CounterFile, publish.GuardOptions{
			ValidateOpenRule: func(_, _, _, _ string) (bool, error) { called = true; return true, nil },
		}); err == nil {
			t.Errorf("expected %s refused", p)
		}
		if called {
			t.Errorf("ValidateOpenRule called for %s", p)
		}
	}
}
