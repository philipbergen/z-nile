--!strict
-- c0553 AC1: z-nile/go/internal/cmd/sync and internal/cmd/land pass package unit tests and
-- black-box Go acceptance checks covering sync (--fetch, main checkout SweepStale/BoardHTML/
-- RefreshAll/RefreshThemes/RefreshUnits, worktree MergeOrigin provenance settlement), land
-- (captureScope fail-closed rules, AddedDependencyRefusal, IdeaReworkSubjectRefusal,
-- approvedDrift, PICKMAN_LAND_GATE exit 75, d0509 race-retry spend restore/replan, real
-- file-based ZN_PUBLISH_BROKER, and native Go watchkick parsing detached stdout $! PID).
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local SYNC_ACCEPTANCE_GO = [==[
package sync_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	cmdsync "znile/internal/cmd/sync"
)

func gitExec(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v in %s failed: %v\nstdout: %s\nstderr: %s", args, dir, err, string(out), stderr.String())
	}
	return strings.TrimSpace(string(out))
}

func makeSyncPair(t *testing.T) (bare, mainDir string) {
	t.Helper()
	base := t.TempDir()
	if phys, err := filepath.EvalSymlinks(base); err == nil {
		base = phys
	}
	bare = filepath.Join(base, "origin.git")
	mainDir = filepath.Join(base, "main")
	gitExec(t, base, "init", "-q", "--bare", "-b", "main", bare)
	gitExec(t, base, "init", "-q", "-b", "main", mainDir)
	gitExec(t, mainDir, "config", "user.name", "c0553-sync")
	gitExec(t, mainDir, "config", "user.email", "c0553-sync@example.invalid")
	gitExec(t, mainDir, "remote", "add", "origin", bare)
	if err := os.MkdirAll(filepath.Join(mainDir, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(mainDir, "z-nile", "projects.toml"),
		[]byte("[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mainDir, ".gitignore"), []byte("**/prompt.md\n.cache/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	issueDir := filepath.Join(mainDir, ".trackers/z-nile/issues/c0001")
	if err := os.MkdirAll(issueDir, 0o755); err != nil {
		t.Fatal(err)
	}
	doc := "---\nid: c0001\ntype: chore\ntitle: Sync test\nslug: sync-test\nraft: \ndepends_on: []\nrisk: normal\ndesign: ready\nstatus: prepared\n---\n\n# c0001\n\n## Problem\nTest.\n\n## Solution\nTest.\n\n## Design\nTest.\n"
	if err := os.WriteFile(filepath.Join(issueDir, "c0001.md"), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	seedProv := "# Provenance: c0001\n\n| when | event | actor | detail |\n|---|---|---|---|\n| 2026-12-01 00:00 | confirmed | human:alice | - |\n"
	if err := os.WriteFile(filepath.Join(issueDir, "provenance.md"), []byte(seedProv), 0o644); err != nil {
		t.Fatal(err)
	}
	staleDir := filepath.Join(mainDir, ".trackers/z-nile/issues/c0002")
	if err := os.MkdirAll(staleDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(staleDir, "c0002.md"), []byte("---\nid: c0002\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitExec(t, mainDir, "add", "-A")
	gitExec(t, mainDir, "commit", "-qm", "seed")
	gitExec(t, mainDir, "push", "-q", "-u", "origin", "main")
	return bare, mainDir
}

func TestC0553SyncAcceptance(t *testing.T) {
	ctx := context.Background()
	bare, mainDir := makeSyncPair(t)
	beforeHead := gitExec(t, mainDir, "rev-parse", "HEAD")

	// Create an ignored prompt.md inside c0002 before upstream deletes c0002 (verifies SweepStale).
	stalePrompt := filepath.Join(mainDir, ".trackers/z-nile/issues/c0002/prompt.md")
	if err := os.WriteFile(stalePrompt, []byte("ignored prompt\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Upstream commit: adds upstream.txt, removes c0002, and appends a provenance row on c0001.
	other := filepath.Join(filepath.Dir(mainDir), "other")
	gitExec(t, filepath.Dir(mainDir), "clone", "-q", bare, other)
	gitExec(t, other, "config", "user.name", "c0553-other")
	gitExec(t, other, "config", "user.email", "c0553-other@example.invalid")
	if err := os.WriteFile(filepath.Join(other, "upstream.txt"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitExec(t, other, "rm", "-rq", ".trackers/z-nile/issues/c0002")
	otherProv := filepath.Join(other, ".trackers/z-nile/issues/c0001/provenance.md")
	upProv := "# Provenance: c0001\n\n| when | event | actor | detail |\n|---|---|---|---|\n| 2026-12-01 00:00 | confirmed | human:alice | - |\n| 2026-12-02 01:00 | unblocked | human:bob | - |\n"
	if err := os.WriteFile(otherProv, []byte(upProv), 0o644); err != nil {
		t.Fatal(err)
	}
	gitExec(t, other, "add", "-A")
	gitExec(t, other, "commit", "-qm", "upstream commit")
	gitExec(t, other, "push", "-q", "origin", "main")
	upstreamSHA := gitExec(t, other, "rev-parse", "--short", "HEAD")

	// 1. --fetch leaves HEAD alone and skips board/live hooks.
	var out, errOut bytes.Buffer
	reapCalled, boardCalled, approvalsCalled, themesCalled, unitsCalled := 0, 0, 0, 0, 0
	env := guardutil.Env{
		RepoRoot: mainDir,
		Environ:  []string{"PATH=" + os.Getenv("PATH"), "ZN_LIVE=off"},
		Stdout:   &out,
		Stderr:   &errOut,
	}
	code := cmdsync.RunWithOptions(ctx, env, []string{"--fetch"}, cmdsync.Options{
		ReapAuto:         func(context.Context, guardutil.Env) { reapCalled++ },
		BoardHTML:        func(context.Context, guardutil.Env, string) error { boardCalled++; return nil },
		RefreshApprovals: func(context.Context, guardutil.Env, string) error { approvalsCalled++; return nil },
		RefreshThemes:    func(context.Context, guardutil.Env, string, string) error { themesCalled++; return nil },
		RefreshUnits:     func(context.Context, guardutil.Env, string, string) error { unitsCalled++; return nil },
	})
	if code != 0 || !strings.Contains(out.String(), "synced to "+upstreamSHA) || gitExec(t, mainDir, "rev-parse", "HEAD") != beforeHead {
		t.Fatalf("sync --fetch failed: code=%d stdout=%q stderr=%q", code, out.String(), errOut.String())
	}
	if reapCalled != 1 || boardCalled != 0 || approvalsCalled != 0 || themesCalled != 0 || unitsCalled != 0 {
		t.Fatalf("sync --fetch hook counts reap=%d board=%d approvals=%d themes=%d units=%d",
			reapCalled, boardCalled, approvalsCalled, themesCalled, unitsCalled)
	}

	// 2. Main-checkout sync with live dir: fast-forwards, runs real SweepStale, and writes real
	//    approvals.json, themes.json, and units.json (only BoardHTML stubbed to avoid needing full repo assets).
	liveDir := filepath.Join(filepath.Dir(mainDir), "live")
	out.Reset()
	errOut.Reset()
	liveEnv := guardutil.Env{
		RepoRoot: mainDir,
		Environ:  []string{"PATH=" + os.Getenv("PATH"), "ZN_LIVE_DIR=" + liveDir},
		Stdout:   &out,
		Stderr:   &errOut,
	}
	code = cmdsync.RunWithOptions(ctx, liveEnv, nil, cmdsync.Options{
		ReapAuto:  func(context.Context, guardutil.Env) {},
		BoardHTML: func(context.Context, guardutil.Env, string) error { return nil },
	})
	if code != 0 {
		t.Fatalf("main sync failed (%d): %s", code, errOut.String())
	}
	if gitExec(t, mainDir, "rev-parse", "--short", "HEAD") != upstreamSHA {
		t.Fatal("main sync did not fast-forward HEAD")
	}
	if _, err := os.Stat(stalePrompt); !os.IsNotExist(err) {
		t.Fatalf("SweepStale did not remove ignored file in deleted issue folder: %v", err)
	}
	for _, f := range []string{"approvals.json", "themes.json", "units.json"} {
		if _, err := os.Stat(filepath.Join(liveDir, f)); err != nil {
			t.Errorf("unseamed main sync did not write %s: %v (stderr=%s)", f, err, errOut.String())
		}
	}

	// 3. Hook warnings never fail sync.
	out.Reset()
	errOut.Reset()
	code = cmdsync.RunWithOptions(ctx, env, nil, cmdsync.Options{
		ReapAuto:         func(context.Context, guardutil.Env) {},
		BoardHTML:        func(context.Context, guardutil.Env, string) error { return errors.New("board boom") },
		RefreshApprovals: func(context.Context, guardutil.Env, string) error { return errors.New("approvals boom") },
		RefreshThemes:    func(context.Context, guardutil.Env, string, string) error { return errors.New("themes boom") },
		RefreshUnits:     func(context.Context, guardutil.Env, string, string) error { return errors.New("units boom") },
	})
	if code != 0 {
		t.Fatalf("main sync should stay exit 0 on best-effort warnings, got %d: %s", code, errOut.String())
	}
	for _, want := range []string{
		"warning: board: could not rebuild",
		"warning: approval facts not refreshed",
		"warning: theme facts not written",
		"warning: units index not written",
	} {
		if !strings.Contains(errOut.String(), want) {
			t.Errorf("main sync stderr missing %q: %s", want, errOut.String())
		}
	}

	// 4. Linked worktree sync settles conflicting provenance.md via MergeOrigin.
	wt := filepath.Join(filepath.Dir(mainDir), "wt-sync")
	gitExec(t, mainDir, "worktree", "add", "-q", "-b", "topic-sync", wt, beforeHead)
	defer func() {
		_ = exec.Command("git", "-C", mainDir, "worktree", "remove", "--force", wt).Run()
	}()
	wtProv := filepath.Join(wt, ".trackers/z-nile/issues/c0001/provenance.md")
	localProv := "# Provenance: c0001\n\n| when | event | actor | detail |\n|---|---|---|---|\n| 2026-12-01 00:00 | confirmed | human:alice | - |\n| 2026-12-02 02:00 | ranked | human:carol | - |\n"
	if err := os.WriteFile(wtProv, []byte(localProv), 0o644); err != nil {
		t.Fatal(err)
	}
	gitExec(t, wt, "add", ".trackers/z-nile/issues/c0001/provenance.md")
	gitExec(t, wt, "commit", "-qm", "local provenance row")

	out.Reset()
	errOut.Reset()
	wtEnv := guardutil.Env{
		RepoRoot: wt,
		Environ:  []string{"PATH=" + os.Getenv("PATH"), "ZN_LIVE=off"},
		Stdout:   &out,
		Stderr:   &errOut,
	}
	code = cmdsync.RunWithOptions(ctx, wtEnv, nil, cmdsync.Options{
		ReapAuto: func(context.Context, guardutil.Env) {},
	})
	if code != 0 {
		t.Fatalf("worktree sync provenance merge failed (%d): %s", code, errOut.String())
	}
	mergedProv, err := os.ReadFile(wtProv)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(mergedProv), "| unblocked | human:bob |") || !strings.Contains(string(mergedProv), "| ranked | human:carol |") {
		t.Fatalf("MergeOrigin did not unite both provenance rows:\n%s", string(mergedProv))
	}
}
]==]

local LAND_ACCEPTANCE_GO = [==[
package land_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"znile/internal/cmd/guardutil"
	cmdland "znile/internal/cmd/land"
	"znile/internal/projects"
)

func TestC0553LandPureScopeAndWatchKick(t *testing.T) {
	// FrontKeys rejects duplicate frontmatter keys.
	keys, ok := cmdland.FrontKeys("---\nid: c0001\ntitle: a\ntitle: b\n---\n")
	if ok || len(keys) != 0 {
		t.Fatalf("FrontKeys accepted duplicate key: keys=%v ok=%v", keys, ok)
	}
	keys, ok = cmdland.FrontKeys("---\nid: c0001\ntitle: a\ndesign: draft\n---\n")
	if !ok || len(keys) != 3 {
		t.Fatalf("FrontKeys valid failed: keys=%v ok=%v", keys, ok)
	}

	// AddedDependencyRefusal fails closed on ls-tree error, show error, and closed dep.
	if msg := cmdland.AddedDependencyRefusal("p", "c0002", "doc", false, 2, "", false, ""); msg == "" {
		t.Fatal("expected refusal when ls-tree fails")
	}
	if msg := cmdland.AddedDependencyRefusal("p", "c0002", "doc", true, 0, "100644 blob x\tdoc\n", false, ""); msg == "" {
		t.Fatal("expected refusal when git show fails")
	}
	closedDoc := "---\nid: c0002\nstatus: closed-wont-do\n---\n"
	if msg := cmdland.AddedDependencyRefusal("p", "c0002", "doc", true, 0, "100644 blob x\tdoc\n", true, closedDoc); !strings.Contains(msg, "c0002") {
		t.Fatalf("expected closed dependency refusal naming c0002, got %q", msg)
	}

	// CaptureScope refuses empty diff, non-issue files, and orphan spend files.
	reg := projects.Registry{
		Projects: []projects.Project{{Name: "z-nile", Root: ".trackers/z-nile", Home: "z-nile"}},
	}
	baseReader := cmdland.ScopeReader{
		RegistryAt:        func(string) (projects.Registry, error) { return reg, nil },
		ModeAtHead:        func(string) (string, bool) { return "100644", true },
		Show:              func(string, string) (string, bool) { return "", false },
		ListAtBase:        func(string, string) (string, int, bool) { return "", 0, true },
		HasOpenIdeaRework: func(string, string, string) bool { return false },
	}
	if msg := cmdland.CaptureScope("", "base", baseReader); !strings.Contains(msg, "nothing to land") {
		t.Fatalf("empty diff refusal=%q", msg)
	}
	if msg := cmdland.CaptureScope("M\tz-nile/README.md\n", "base", baseReader); msg == "" {
		t.Fatal("CaptureScope allowed non-issue file")
	}
	if msg := cmdland.CaptureScope("A\t.trackers/z-nile/issues/c0009/spend.d/x.tsv\n", "base", baseReader); !strings.Contains(msg, "c0009") {
		t.Fatalf("CaptureScope allowed orphan spend file: %q", msg)
	}

	// IdeaReworkSubjectRefusal requires naming every open-idea-rework issue ID in subject.
	diff := "M\t.trackers/z-nile/issues/c0010/c0010.md\n"
	if msg := cmdland.IdeaReworkSubjectRefusal(diff, "base", "tracker: tweak", []string{".trackers/z-nile"}, func(id, _, _ string) bool {
		return id == "c0010"
	}); !strings.Contains(msg, "c0010") {
		t.Fatalf("expected IdeaReworkSubjectRefusal naming c0010, got %q", msg)
	}
	if msg := cmdland.IdeaReworkSubjectRefusal(diff, "base", "tracker: new c0010 fixed", []string{".trackers/z-nile"}, func(id, _, _ string) bool {
		return id == "c0010"
	}); msg != "" {
		t.Fatalf("unexpected IdeaReworkSubjectRefusal: %q", msg)
	}

	// WatchKick pure helpers fail closed on dispatch/broker env and low CPU limit.
	if msg := cmdland.StepKickRefusal([]string{"ZN_DISPATCH=1"}); msg == "" {
		t.Fatal("StepKickRefusal must refuse ZN_DISPATCH")
	}
	if msg := cmdland.StepKickRefusal([]string{"ZN_PUBLISH_BROKER=/tmp/b"}); msg == "" {
		t.Fatal("StepKickRefusal must refuse ZN_PUBLISH_BROKER")
	}
	if cmdland.CPULimitOK(600, true, cmdland.CPUSpecDefault) {
		t.Fatal("CPULimitOK accepted 600s < 1200s")
	}
	if !cmdland.CPULimitOK(0, false, cmdland.CPUSpecDefault) {
		t.Fatal("CPULimitOK rejected unlimited CPU")
	}
	if line := cmdland.NoPassLine(100, 100+cmdland.NoPassLimitSeconds+5, cmdland.NoPassLimitSeconds); line == "" {
		t.Fatal("NoPassLine did not report stale watch-passed")
	}

	// Unseamed watchkick.Kick against a fast stub ./zn writing .ready verifies stdout $! PID parsing (no Perl).
	kickRepo := t.TempDir()
	if phys, err := filepath.EvalSymlinks(kickRepo); err == nil {
		kickRepo = phys
	}
	initCmd := exec.Command("git", "init", "-q", "-b", "main", kickRepo)
	if out, err := initCmd.CombinedOutput(); err != nil {
		t.Fatalf("git init kickRepo: %v %s", err, string(out))
	}
	stubZn := "#!/bin/sh\nfor a in \"$@\"; do\n  case \"$a\" in --ready) ready_next=1; continue ;; esac\n  if [ \"$ready_next\" = 1 ]; then touch \"$a\"; ready_next=0; fi\ndone\nsleep 1\n"
	if err := os.WriteFile(filepath.Join(kickRepo, "zn"), []byte(stubZn), 0o755); err != nil {
		t.Fatal(err)
	}
	var kickOut, kickErr bytes.Buffer
	kickEnv := guardutil.Env{
		RepoRoot: kickRepo,
		Environ:  []string{"PATH=" + os.Getenv("PATH"), "ZN_LIVE=off"},
		Stdout:   &kickOut,
		Stderr:   &kickErr,
	}
	okKick := cmdland.Kick(context.Background(), kickEnv, cmdland.KickOptions{Start: 10, Wait: 10})
	if !okKick {
		t.Fatalf("watchkick.Kick failed: stdout=%q stderr=%q", kickOut.String(), kickErr.String())
	}
	pids, err := filepath.Glob(filepath.Join(kickRepo, ".cache", "watch-net", "*.pid"))
	if err != nil || len(pids) != 1 {
		t.Fatalf("expected 1 watch-net .pid file, got %v err=%v", pids, err)
	}
	pidRaw, err := os.ReadFile(pids[0])
	if err != nil {
		t.Fatal(err)
	}
	pidVal, err := strconv.Atoi(strings.TrimSpace(string(pidRaw)))
	if err != nil || pidVal <= 0 {
		t.Fatalf("watch-net .pid did not contain valid detached shell PID: %q", string(pidRaw))
	}
	defer func() {
		_ = syscall.Kill(-pidVal, syscall.SIGKILL)
	}()
}

func TestC0553LandRaceRetryBrokerAndGateExit75(t *testing.T) {
	ctx := context.Background()
	base := t.TempDir()
	if phys, err := filepath.EvalSymlinks(base); err == nil {
		base = phys
	}
	bare := filepath.Join(base, "origin.git")
	mainDir := filepath.Join(base, "main")
	git := func(dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0")
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("git %v in %s failed: %v\nstdout: %s\nstderr: %s", args, dir, err, string(out), stderr.String())
		}
		return strings.TrimSpace(string(out))
	}
	git(base, "init", "-q", "--bare", "-b", "main", bare)
	git(base, "init", "-q", "-b", "main", mainDir)
	git(mainDir, "config", "user.name", "c0553-land")
	git(mainDir, "config", "user.email", "c0553-land@example.invalid")
	git(mainDir, "remote", "add", "origin", bare)
	if err := os.MkdirAll(filepath.Join(mainDir, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(mainDir, "z-nile", "lib"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mainDir, "z-nile", "lib", "fence.sh"), []byte("pickman_guarded() { echo unguarded; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(mainDir, "z-nile", "projects.toml"),
		[]byte("[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(mainDir, ".trackers/z-nile/issues/c0001"), 0o755); err != nil {
		t.Fatal(err)
	}
	issuePath := filepath.Join(mainDir, ".trackers/z-nile/issues/c0001/c0001.md")
	origDoc := "---\nid: c0001\ntype: chore\ntitle: old title\nslug: old\nraft: \ndepends_on: []\nrisk: easy\ndesign: draft\nstatus: new-a-b-c\n---\n\n# c0001\n"
	if err := os.WriteFile(issuePath, []byte(origDoc), 0o644); err != nil {
		t.Fatal(err)
	}
	git(mainDir, "add", "-A")
	git(mainDir, "commit", "-qm", "seed")
	git(mainDir, "push", "-q", "-u", "origin", "main")

	wt := filepath.Join(base, "capture-test")
	git(mainDir, "worktree", "add", "-q", "-b", "capture-test", wt, "origin/main")
	defer func() {
		_ = exec.Command("git", "-C", mainDir, "worktree", "remove", "--force", wt).Run()
	}()
	wtIssue := filepath.Join(wt, ".trackers/z-nile/issues/c0001/c0001.md")
	updatedDoc := strings.Replace(origDoc, "title: old title", "title: new title", 1)
	if err := os.WriteFile(wtIssue, []byte(updatedDoc), 0o644); err != nil {
		t.Fatal(err)
	}
	git(wt, "add", "-A")
	git(wt, "commit", "-qm", "tracker: new c0001 new title")

	// 1. Gate returning 75 must propagate exit 75 without pushing.
	var out, errOut bytes.Buffer
	env := guardutil.Env{
		RepoRoot: wt,
		Environ:  []string{"PATH=" + os.Getenv("PATH"), "ZN_LIVE=off", "PICKMAN_WATCH_NET=off", "PICKMAN_LAND_GATE=exit 75"},
		Stdout:   &out,
		Stderr:   &errOut,
	}
	if code := cmdland.Run(ctx, env, nil); code != 75 {
		t.Fatalf("unseamed land gate exit 75 returned %d (stderr=%s)", code, errOut.String())
	}

	// 2. Real file-based ZN_PUBLISH_BROKER request/response push (atomic .rtmp -> .res with "message").
	brokerDir := filepath.Join(base, "broker")
	if err := os.MkdirAll(brokerDir, 0o755); err != nil {
		t.Fatal(err)
	}
	stopBroker := make(chan struct{})
	brokerDone := make(chan struct{})
	go func() {
		defer close(brokerDone)
		for {
			select {
			case <-stopBroker:
				return
			default:
			}
			reqs, _ := filepath.Glob(filepath.Join(brokerDir, "*.req"))
			for _, reqFile := range reqs {
				raw, err := os.ReadFile(reqFile)
				if err != nil {
					continue
				}
				var payload struct {
					Token string `json:"token"`
					SHA   string `json:"sha"`
				}
				if err := json.Unmarshal(raw, &payload); err != nil {
					continue
				}
				_ = os.Remove(reqFile)
				push := exec.Command("git", "-C", wt, "push", "-q", "origin", payload.SHA+":refs/heads/main")
				ok := push.Run() == nil && payload.Token == "tok-c0553"
				msg := ""
				if !ok {
					msg = "push failed"
				}
				resJSON, _ := json.Marshal(map[string]any{"ok": ok, "message": msg})
				stem := strings.TrimSuffix(reqFile, ".req")
				rtmp := stem + ".rtmp"
				resFile := stem + ".res"
				if err := os.WriteFile(rtmp, resJSON, 0o644); err == nil {
					_ = os.Rename(rtmp, resFile)
				}
			}
			time.Sleep(20 * time.Millisecond)
		}
	}()
	defer func() {
		close(stopBroker)
		<-brokerDone
	}()

	out.Reset()
	errOut.Reset()
	brokerEnv := guardutil.Env{
		RepoRoot: wt,
		Environ: []string{
			"PATH=" + os.Getenv("PATH"),
			"ZN_LIVE=off",
			"PICKMAN_WATCH_NET=off",
			"PICKMAN_LAND_GATE=true",
			"ZN_PUBLISH_BROKER=" + brokerDir,
			"ZN_PUBLISH_TOKEN=tok-c0553",
		},
		Stdout: &out,
		Stderr: &errOut,
	}
	if code := cmdland.Run(ctx, brokerEnv, nil); code != 0 {
		t.Fatalf("unseamed broker land failed (%d): %s", code, errOut.String())
	}
	if leftover, _ := filepath.Glob(filepath.Join(brokerDir, "*.res")); len(leftover) != 0 {
		t.Fatalf("broker did not delete .res files: %v", leftover)
	}

	// 3. Race-retry restores spend on first lost race and re-plans before second push succeeds (d0509).
	wt2 := filepath.Join(base, "capture-race")
	git(mainDir, "fetch", "-q", "origin", "main")
	git(mainDir, "worktree", "add", "-q", "-b", "capture-race", wt2, "origin/main")
	defer func() {
		_ = exec.Command("git", "-C", mainDir, "worktree", "remove", "--force", wt2).Run()
	}()
	wt2Issue := filepath.Join(wt2, ".trackers/z-nile/issues/c0001/c0001.md")
	if err := os.WriteFile(wt2Issue, []byte(strings.Replace(updatedDoc, "new title", "raced title", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	git(wt2, "add", "-A")
	git(wt2, "commit", "-qm", "tracker: new c0001 raced title")

	planCalls, restoreCalls, writeBufCalls, markCalls, pushAttempts := 0, 0, 0, 0, 0
	other := filepath.Join(base, "other")
	git(base, "clone", "-q", bare, other)
	git(other, "config", "user.name", "racer")
	git(other, "config", "user.email", "racer@example.invalid")

	out.Reset()
	errOut.Reset()
	raceEnv := guardutil.Env{
		RepoRoot: wt2,
		Environ:  []string{"PATH=" + os.Getenv("PATH"), "ZN_LIVE=off", "PICKMAN_WATCH_NET=off", "PICKMAN_LAND_GATE=true"},
		Stdout:   &out,
		Stderr:   &errOut,
	}
	spend := &fakeSpendPlanner{
		onPrepare: func() (*cmdland.PlannedSpend, error) {
			planCalls++
			return &cmdland.PlannedSpend{
				Restore:     func() error { restoreCalls++; return nil },
				WriteBuffer: func() error { writeBufCalls++; return nil },
			}, nil
		},
		onMark: func() { markCalls++ },
	}
	code := cmdland.RunWithOptions(ctx, raceEnv, nil, cmdland.Options{
		Spend:     spend,
		WatchKick: func(context.Context, guardutil.Env) error { return nil },
		BrokerPush: func(_ context.Context, _, _, sha string) (bool, string) {
			pushAttempts++
			if pushAttempts == 1 {
				_ = os.WriteFile(filepath.Join(other, "race.txt"), []byte("raced\n"), 0o644)
				git(other, "add", "race.txt")
				git(other, "commit", "-qm", "concurrent main commit")
				git(other, "push", "-q", "origin", "main")
				return false, "non-fast-forward"
			}
			git(wt2, "push", "-q", "origin", sha+":refs/heads/main")
			return true, ""
		},
	})
	if code != 0 {
		t.Fatalf("land race-retry failed (%d): %s", code, errOut.String())
	}
	if planCalls != 2 || restoreCalls != 1 || writeBufCalls != 1 || markCalls != 1 {
		t.Fatalf("d0509 spend retry invariant broken: plan=%d restore=%d writeBuf=%d mark=%d",
			planCalls, restoreCalls, writeBufCalls, markCalls)
	}
}

type fakeSpendPlanner struct {
	onPrepare func() (*cmdland.PlannedSpend, error)
	onMark    func()
}

func (f *fakeSpendPlanner) PrepareCapture(context.Context, guardutil.Env, string, map[string]string, []string) (*cmdland.PlannedSpend, error) {
	return f.onPrepare()
}

func (f *fakeSpendPlanner) MarkCapture(context.Context, guardutil.Env, []string) {
	f.onMark()
}
]==]

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

local function checkout(): string
	return trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
end

local function goEnv(base: string): { [string]: string }
	local home = `{base}/home`
	fs.writeDir(home)
	return {
		HOME = home,
		GOCACHE = `{base}/go-build`,
		GOPATH = `{base}/gopath`,
		GOFLAGS = "-modcacherw",
		GOTOOLCHAIN = "local",
		GOTELEMETRY = "off",
		GIT_OPTIONAL_LOCKS = "0",
		ZN_MEASURED = "1",
		ZN_LIVE = "off",
	}
end

local function freshDir(rel: string): string
	if fs.isDir(rel) then
		fs.removeDir(rel)
	end
	fs.writeDir(rel)
	return fixture.physical(rel) or error(`missing dir {rel}`)
end

return t.spec("c0553 AC1 Go sync and land", function(it)
	it(
		"z-nile/go/internal/cmd/sync and internal/cmd/land pass unit tests and black-box sync, captureScope, approvedDrift, race-retry spend, broker, and watch-kick checks",
		function()
			local top = checkout()
			local goDir = `{top}/z-nile/go`
			t.assert(fs.isDir(`{goDir}/internal/cmd/sync`), "missing z-nile/go/internal/cmd/sync")
			t.assert(fs.isDir(`{goDir}/internal/cmd/land`), "missing z-nile/go/internal/cmd/land")

			local base = freshDir(".cache/c0553-sync-land")
			local env = goEnv(base)

			-- Run package unit tests directly.
			local unitRes = process.exec(
				"go",
				{ "test", "-count=1", "./internal/cmd/sync", "./internal/cmd/land" },
				{ cwd = goDir, env = env }
			)
			t.assert(unitRes.ok, `go test sync/land failed:\n{unitRes.stdout}\n{unitRes.stderr}`)

			-- Run black-box Go acceptance tests on a scratch copy of z-nile/go.
			local scratchGo = `{base}/go`
			local cpRes = process.exec("cp", { "-R", goDir, scratchGo })
			t.assert(cpRes.ok, `cp z-nile/go failed: {cpRes.stderr}`)

			fs.writeFile(`{scratchGo}/internal/cmd/sync/c0553_sync_acceptance_test.go`, SYNC_ACCEPTANCE_GO)
			fs.writeFile(`{scratchGo}/internal/cmd/land/c0553_land_acceptance_test.go`, LAND_ACCEPTANCE_GO)

			local syncAcc = process.exec(
				"go",
				{ "test", "-v", "-count=1", "-run", "^TestC0553SyncAcceptance$", "./internal/cmd/sync" },
				{ cwd = scratchGo, env = env }
			)
			t.assert(
				syncAcc.ok
					and string.find(syncAcc.stdout, "--- PASS: TestC0553SyncAcceptance", 1, true) ~= nil,
				`TestC0553SyncAcceptance failed:\n{syncAcc.stdout}\n{syncAcc.stderr}`
			)

			local landAcc = process.exec("go", {
				"test",
				"-v",
				"-count=1",
				"-run",
				"^TestC0553LandPureScopeAndWatchKick$|^TestC0553LandRaceRetryBrokerAndGateExit75$",
				"./internal/cmd/land",
			}, { cwd = scratchGo, env = env })
			t.assert(
				landAcc.ok
					and string.find(landAcc.stdout, "--- PASS: TestC0553LandPureScopeAndWatchKick", 1, true) ~= nil
					and string.find(
							landAcc.stdout,
							"--- PASS: TestC0553LandRaceRetryBrokerAndGateExit75",
							1,
							true
						)
						~= nil,
				`Land acceptance tests failed:\n{landAcc.stdout}\n{landAcc.stderr}`
			)
		end
	)
end)
