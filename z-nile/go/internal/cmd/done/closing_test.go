package done

import (
	"context"
	"strings"
	"testing"

	"znile/internal/cmd/deliverytest"
	"znile/internal/cmd/guardutil"
	"znile/internal/store"
)

func TestCheckClosingDonePreventsShrinkingSplitAndEnforcesAddedPeer(t *testing.T) {
	t.Parallel()

	r := deliverytest.New(t, deliverytest.Options{})
	r.Write("z-nile/go/pkg/part.go", "package pkg\nfunc Part() int { return 1 }\n")
	c1 := r.Commit("c0001: part")
	r.Git(r.Main, "push", "origin", "main")

	// Seed closing raft and split ticket with f0002, f0003 on origin/main.
	raftDoc := "---\nid: R0001\ntype: chore\ntitle: Close\nslug: close\nissues: [c0001]\ndesign: ready\nstatus: active-a-b-c\n---\n\n# R0001: Close\nCloses: " + c1[:12] + "\n"
	issueBase := "---\nid: c0001\ntype: chore\ntitle: T\nslug: t\nraft: R0001\ndesign: ready\nrisk: normal\nstatus: active-a-b-c\n---\n\n# c0001: T\n"
	r.Write(deliverytest.RaftDir+"/R0001.md", raftDoc)
	r.Write(deliverytest.RaftDir+"/final-review-001.md", "# Final review 001\nRead: "+c1[:12]+"\nVerdict: approve\n")
	r.Write(deliverytest.IssueDir+"/c0001.md", issueBase+"Split: f0002, f0003\nScope decision (user, 2026-12-21): \"Split into f0002 and f0003.\"\n")
	r.Commit("seed closing R0001 with split")
	r.Git(r.Main, "push", "origin", "main")

	raft := store.Item{ID: "R0001", Kind: store.KindRaft, State: store.StateActive, Root: ".trackers/z-nile", Dir: deliverytest.RaftDir, Doc: deliverytest.RaftDir + "/R0001.md"}
	issue := store.Item{ID: "c0001", Kind: store.KindIssue, State: store.StateActive, Root: ".trackers/z-nile", Dir: deliverytest.IssueDir, Doc: deliverytest.IssueDir + "/c0001.md"}
	env := guardutil.Env{RepoRoot: r.Main, Environ: r.Env}

	// Branch shrinks Split: f0002, f0003 -> Split: f0002: must be refused naming f0003.
	r.Write(deliverytest.IssueDir+"/c0001.md", issueBase+"Split: f0002\nScope decision (user, 2026-12-21): \"Split into f0002.\"\n")
	if err := checkClosingDone(context.Background(), env, raft, []store.Item{issue}, false, 1); err == nil || !strings.Contains(err.Error(), "f0003") {
		t.Fatalf("expected shrinking Split: to fail naming f0003, got %v", err)
	}

	// Branch adds peer f0004 without mentioning it in Scope decision: must be refused naming f0004.
	r.Write(deliverytest.IssueDir+"/c0001.md", issueBase+"Split: f0002, f0003, f0004\nScope decision (user, 2026-12-21): \"Split into f0002 and f0003.\"\n")
	if err := checkClosingDone(context.Background(), env, raft, []store.Item{issue}, false, 1); err == nil || !strings.Contains(err.Error(), "f0004") {
		t.Fatalf("expected added peer f0004 without Scope decision to fail, got %v", err)
	}

	// Scope decision covering all three peers passes.
	r.Write(deliverytest.IssueDir+"/c0001.md", issueBase+"Split: f0002, f0003, f0004\nScope decision (user, 2026-12-21): \"Split into f0002, f0003, and f0004.\"\n")
	if err := checkClosingDone(context.Background(), env, raft, []store.Item{issue}, false, 1); err != nil {
		t.Fatalf("expected full union Scope decision to pass, got %v", err)
	}
}
