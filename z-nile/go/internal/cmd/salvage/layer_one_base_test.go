package salvage

import (
	"bytes"
	"context"
	"fmt"
	"testing"

	"znile/internal/cmd/deliverytest"
	"znile/internal/cmd/finish"
	"znile/internal/cmd/guardutil"
	"znile/internal/store"
)

func openSalvageTestTracker(t *testing.T, r *deliverytest.Repo) (*store.Tracker, store.Item, []store.Item) {
	t.Helper()
	tracker, err := store.OpenTracker(r.Main)
	if err != nil {
		t.Fatalf("OpenTracker: %v", err)
	}
	toRaft, err := tracker.Get("R0001")
	if err != nil {
		t.Fatalf("Get R0001: %v", err)
	}
	c1, err := tracker.Get("c0001")
	if err != nil {
		t.Fatalf("Get c0001: %v", err)
	}
	return tracker, *toRaft, []store.Item{*c1}
}

func finishLayerOne(t *testing.T, r *deliverytest.Repo, branch, file, content string) {
	t.Helper()
	r.Git(r.Main, "switch", "-q", "-c", branch)
	r.Git(r.Main, "commit", "-q", "--allow-empty", "-m", "tracker: start R0001 sample raft")
	r.Write(file, content)
	r.Commit("wip")
	var out, errBuf bytes.Buffer
	if code := finish.Run(context.Background(), guardutil.Env{RepoRoot: r.Main, Environ: r.Env, Stdout: &out, Stderr: &errBuf}, []string{"c0001"}); code != 0 {
		t.Fatalf("finish: code=%d\n%s\n%s", code, out.String(), errBuf.String())
	}
	r.Git(r.Main, "switch", "-q", "main")
}

func advanceMain(t *testing.T, r *deliverytest.Repo) {
	t.Helper()
	r.Write("unrelated.txt", "main moved ahead\n")
	r.Commit("unrelated main advance")
	r.Git(r.Main, "push", "-q", "origin", "main")
}

func TestBuildTargets_FinishedLayerOneLocalOnlyBehindMain(t *testing.T) {
	t.Parallel()
	r := deliverytest.New(t, deliverytest.Options{})
	branch := "R0001/1/c0001"
	finishLayerOne(t, r, branch, "work.txt", "done\n")
	// Remove remote tracking branch so layer 1 is local-only.
	r.Git(r.Main, "update-ref", "-d", "refs/remotes/origin/"+branch)
	advanceMain(t, r)

	tracker, toRaft, ordered := openSalvageTestTracker(t, r)
	targets, err := buildTargets(context.Background(), guardutil.Env{RepoRoot: r.Main, Environ: r.Env}, tracker, toRaft, ordered, nil)
	if err != nil {
		t.Fatalf("buildTargets: %v", err)
	}
	if len(targets) != 1 {
		t.Fatalf("expected 1 target, got %d", len(targets))
	}
	if !targets[0].Finished || targets[0].HasWork {
		t.Fatalf("expected Finished=true HasWork=false for local-only finished layer 1 behind main, got %+v", targets[0])
	}
}

func TestBuildTargets_DivergedLocalRemoteBehindMainFailsClosed(t *testing.T) {
	t.Parallel()
	r := deliverytest.New(t, deliverytest.Options{})
	branch := "R0001/1/c0001"
	finishLayerOne(t, r, branch, "work.txt", "remote\n")
	remoteSHA := r.Git(r.Main, "rev-parse", "refs/remotes/origin/"+branch)
	advanceMain(t, r)

	// Replace local branch with a different commit forked from the new main.
	r.Git(r.Main, "branch", "-f", branch, "main")
	r.Git(r.Main, "switch", "-q", branch)
	r.Write("other.txt", "local\n")
	r.Commit("local diverged work")
	r.Git(r.Main, "switch", "-q", "main")
	if got := r.Git(r.Main, "rev-parse", "refs/remotes/origin/"+branch); got != remoteSHA {
		t.Fatalf("remote tip changed unexpectedly: %s != %s", got, remoteSHA)
	}

	tracker, toRaft, ordered := openSalvageTestTracker(t, r)
	targets, err := buildTargets(context.Background(), guardutil.Env{RepoRoot: r.Main, Environ: r.Env}, tracker, toRaft, ordered, nil)
	if err != nil {
		t.Fatalf("buildTargets: %v", err)
	}
	if len(targets) != 1 {
		t.Fatalf("expected 1 target, got %d", len(targets))
	}
	if targets[0].Finished || !targets[0].HasWork {
		t.Fatalf("expected Finished=false HasWork=true for diverged layer 1 behind main, got %+v", targets[0])
	}
}

func TestBuildTargets_StaleRaftBaseOnLayerOneIsNotFinished(t *testing.T) {
	t.Parallel()
	r := deliverytest.New(t, deliverytest.Options{})
	branch := "R0001/1/c0001"
	finishLayerOne(t, r, branch, "work.txt", "done\n")
	// Add a stale <R>/base commit onto the branch between the fork and tip.
	r.Git(r.Main, "switch", "-q", branch)
	r.Git(r.Main, "commit", "-q", "--allow-empty", "-m", guardutil.BaseSubject("R0001", ""))
	r.Git(r.Main, "push", "-q", "--force", "origin", branch)
	r.Git(r.Main, "switch", "-q", "main")
	advanceMain(t, r)

	tracker, toRaft, ordered := openSalvageTestTracker(t, r)
	targets, err := buildTargets(context.Background(), guardutil.Env{RepoRoot: r.Main, Environ: r.Env}, tracker, toRaft, ordered, nil)
	if err != nil {
		t.Fatalf("buildTargets: %v", err)
	}
	if len(targets) != 1 {
		t.Fatalf("expected 1 target, got %d", len(targets))
	}
	if targets[0].Finished {
		t.Fatalf("expected Finished=false when layer 1 carries stale base commit, got %+v", targets[0])
	}
}

func TestBuildTargets_MissingLayerOne(t *testing.T) {
	t.Parallel()
	r := deliverytest.New(t, deliverytest.Options{})
	tracker, toRaft, ordered := openSalvageTestTracker(t, r)
	targets, err := buildTargets(context.Background(), guardutil.Env{RepoRoot: r.Main, Environ: r.Env}, tracker, toRaft, ordered, nil)
	if err != nil {
		t.Fatalf("buildTargets: %v", err)
	}
	if len(targets) != 1 {
		t.Fatalf("expected 1 target, got %d", len(targets))
	}
	if targets[0].Finished || targets[0].HasWork {
		t.Fatalf("expected Finished=false HasWork=false when layer 1 does not exist, got %+v", targets[0])
	}
}

func TestBuildTargets_EmptyStartLayerOneBehindMain(t *testing.T) {
	t.Parallel()
	r := deliverytest.New(t, deliverytest.Options{})
	branch := "R0001/1/c0001"
	r.Git(r.Main, "switch", "-q", "-c", branch)
	r.Git(r.Main, "commit", "-q", "--allow-empty", "-m", "tracker: start R0001 sample raft")
	r.Git(r.Main, "push", "-q", "-u", "origin", branch)
	r.Git(r.Main, "switch", "-q", "main")
	advanceMain(t, r)

	tracker, toRaft, ordered := openSalvageTestTracker(t, r)
	targets, err := buildTargets(context.Background(), guardutil.Env{RepoRoot: r.Main, Environ: r.Env}, tracker, toRaft, ordered, nil)
	if err != nil {
		t.Fatalf("buildTargets: %v", err)
	}
	if len(targets) != 1 {
		t.Fatalf("expected 1 target, got %d", len(targets))
	}
	if targets[0].Finished || targets[0].HasWork {
		t.Fatalf("expected Finished=false HasWork=false for empty start layer 1 behind main, got %+v", targets[0])
	}
}

func TestBuildTargets_LayerTwoBelowRemainsLayerOneTip(t *testing.T) {
	t.Parallel()
	r := deliverytest.New(t, deliverytest.Options{})
	// Add a second active issue c0002 to R0001.
	c2Dir := ".trackers/pickman/issues/active/c0002"
	r.Write(c2Dir+"/c0002.md", fmt.Sprintf("---\nid: c0002\nslug: second\ntype: chore\nrisk: normal\ndesign: ready\nstatus: %s\nraft: R0001\ntitle: second layer\n---\n%s", r.Claim, deliverytest.IssueBody))
	r.WriteExec(c2Dir+"/check.sh", "#!/usr/bin/env bash\nexit 0\n")
	r.Write(deliverytest.RaftDir+"/R0001.md", "---\nid: R0001\nslug: sample-raft\ntitle: sample raft\nstatus: "+r.Claim+"\nissues: [c0001, c0002]\n---\n# R0001\n\n## Order & dependencies\n1. c0001\n2. c0002\n")
	r.Commit("add c0002 to R0001")
	r.Git(r.Main, "push", "-q", "origin", "main")

	b1 := "R0001/1/c0001"
	finishLayerOne(t, r, b1, "work1.txt", "layer 1\n")

	// Cut layer 2 from layer 1 and finish it.
	b2 := "R0001/2/c0002"
	r.Git(r.Main, "switch", "-q", "-c", b2, b1)
	r.Git(r.Main, "commit", "-q", "--allow-empty", "-m", "tracker: start R0001 sample raft")
	r.Write("work2.txt", "layer 2\n")
	r.Commit("wip layer 2")
	var out, errBuf bytes.Buffer
	if code := finish.Run(context.Background(), guardutil.Env{RepoRoot: r.Main, Environ: r.Env, Stdout: &out, Stderr: &errBuf}, []string{"c0002"}); code != 0 {
		t.Fatalf("finish c0002: code=%d\n%s\n%s", code, out.String(), errBuf.String())
	}
	r.Git(r.Main, "switch", "-q", "main")
	advanceMain(t, r)

	tracker, toRaft, ordered := openSalvageTestTracker(t, r)
	c2, err := tracker.Get("c0002")
	if err != nil {
		t.Fatalf("Get c0002: %v", err)
	}
	ordered = append(ordered, *c2)

	targets, err := buildTargets(context.Background(), guardutil.Env{RepoRoot: r.Main, Environ: r.Env}, tracker, toRaft, ordered, nil)
	if err != nil {
		t.Fatalf("buildTargets: %v", err)
	}
	if len(targets) != 2 {
		t.Fatalf("expected 2 targets, got %d", len(targets))
	}
	if !targets[0].Finished || targets[0].HasWork {
		t.Fatalf("expected layer 1 Finished=true HasWork=false, got %+v", targets[0])
	}
	if !targets[1].Finished || targets[1].HasWork {
		t.Fatalf("expected layer 2 Finished=true HasWork=false, got %+v", targets[1])
	}
}
