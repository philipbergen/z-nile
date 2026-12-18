package salvage

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/deliverytest"
	"znile/internal/cmd/finish"
	"znile/internal/cmd/guardutil"
)

// F3 (final-review-001): salvage's rollback. R0002 held c0001 and c0006; c0001's layer was finished; a final-review
// raise stopped R0002 (c0006 raised to risky, c0001 released); R0001 was then readied holding c0001 with checkBody as
// its check.sh. Salvage runs in a worktree on main.
func raiseStopped(t *testing.T, checkBody string) (*deliverytest.Repo, string) {
	t.Helper()
	r := deliverytest.New(t, deliverytest.Options{})
	const (
		r2     = ".trackers/pickman/rafts/active/R0002"
		c6     = ".trackers/pickman/issues/active/c0006"
		c1Doc  = deliverytest.IssueDir + "/c0001.md"
		issue1 = "---\nid: c0001\nslug: sample\ntype: chore\nrisk: normal\ndesign: ready\nstatus: %s\nraft: %s\ntitle: sample layer\n---\n" + deliverytest.IssueBody
		issue6 = "---\nid: c0006\nslug: raised\ntype: chore\nrisk: %s\ndesign: %s\nstatus: %s\nraft: %s\ntitle: raised\n---\n# c0006\n"
	)
	doc := fmt.Sprintf
	// R0002 is readied with c0001 and c0006 (R0001 is not active yet).
	r.Git(r.Main, "rm", "-q", "-r", deliverytest.RaftDir)
	r.Write(r2+"/R0002.md", "---\nid: R0002\nslug: source\ntitle: source\nstatus: "+r.Claim+"\nissues: [c0001, c0006]\n---\n# R0002\n\n## Order & dependencies\n1. c0001\n2. c0006\n")
	r.WriteExec(r2+"/check.sh", "#!/usr/bin/env bash\nexit 0\n")
	r.Write(c1Doc, doc(issue1, r.Claim, "R0002"))
	r.Write(c6+"/c0006.md", doc(issue6, "normal", "ready", r.Claim, "R0002"))
	r.WriteExec(c6+"/check.sh", "#!/usr/bin/env bash\nexit 0\n")
	r.Commit("tracker: ready R0002 source")
	r.Git(r.Main, "push", "-q", "origin", "main")
	// c0001's layer in R0002 is finished and pushed.
	r.Git(r.Main, "switch", "-q", "-c", "R0002/1/c0001")
	r.Git(r.Main, "commit", "-q", "--allow-empty", "-m", "tracker: start R0002 source")
	r.Write("work.txt", "hello\n")
	r.Commit("wip")
	var out, errBuf bytes.Buffer
	if code := finish.Run(context.Background(), guardutil.Env{RepoRoot: r.Main, Environ: r.Env, Stdout: &out, Stderr: &errBuf}, []string{"c0001"}); code != 0 {
		t.Fatalf("finish: code=%d\n%s\n%s", code, out.String(), errBuf.String())
	}
	r.Git(r.Main, "switch", "-q", "main")
	// The raise stop: R0002 emptied to the backlog, c0006 raised (design: draft), c0001 released.
	for _, d := range []string{".trackers/pickman/rafts", ".trackers/pickman/issues"} {
		if err := os.MkdirAll(filepath.Join(r.Main, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	r.Git(r.Main, "mv", r2, ".trackers/pickman/rafts/R0002")
	r.Git(r.Main, "mv", c6, ".trackers/pickman/issues/c0006")
	r.Git(r.Main, "mv", deliverytest.IssueDir, ".trackers/pickman/issues/c0001")
	r.Write(".trackers/pickman/rafts/R0002/R0002.md", "---\nid: R0002\nslug: source\ntitle: source\nstatus: prepared\nissues: []\n---\n# R0002\n\n## Order & dependencies\n1. c0001\n2. c0006\n")
	r.Write(".trackers/pickman/issues/c0006/c0006.md", doc(issue6, "risky", "draft", "prepared", ""))
	r.Write(".trackers/pickman/issues/c0001/c0001.md", doc(issue1, "prepared", ""))
	r.Commit("tracker: stop R0002 (final review raised c0006)")
	// R0001 is readied holding c0001.
	r.Git(r.Main, "mv", ".trackers/pickman/issues/c0001", deliverytest.IssueDir)
	r.Write(c1Doc, doc(issue1, r.Claim, "R0001"))
	r.WriteExec(deliverytest.IssueDir+"/check.sh", checkBody)
	r.Write(deliverytest.RaftDir+"/R0001.md", "---\nid: R0001\nslug: sample-raft\ntitle: sample raft\nstatus: "+r.Claim+"\nissues: [c0001]\n---\n# R0001\n\n## Order & dependencies\n1. c0001\n")
	r.WriteExec(deliverytest.RaftDir+"/check.sh", "#!/usr/bin/env bash\nexit 0\n")
	r.Commit("tracker: ready R0001 sample raft")
	r.Git(r.Main, "push", "-q", "origin", "main")
	wt := filepath.Join(filepath.Dir(r.Main), "wt")
	r.Git(r.Main, "worktree", "add", "-q", "--detach", wt, "main")
	return r, wt
}

func salvageIn(t *testing.T, r *deliverytest.Repo, dir string) (int, string, string) {
	t.Helper()
	var out, errBuf bytes.Buffer
	code := Run(context.Background(), guardutil.Env{RepoRoot: dir, Environ: r.Env, Stdout: &out, Stderr: &errBuf}, []string{"R0001", "--from", "R0002"})
	return code, out.String(), errBuf.String()
}

func TestSalvageCarriesTheFinishedLayer(t *testing.T) {
	t.Parallel()
	r, wt := raiseStopped(t, "#!/usr/bin/env bash\nexit 0\n")
	code, out, errOut := salvageIn(t, r, wt)
	if code != 0 || !strings.Contains(out, "salvaged 1 layer(s) into R0001 from R0002") {
		t.Fatalf("code=%d\nstdout=%s\nstderr=%s", code, out, errOut)
	}
}

// A salvaged layer whose check fails is rolled back: no layer branch, the worktree where it started, clean.
func TestSalvageRollsBackALayerWhoseCheckFails(t *testing.T) {
	t.Parallel()
	r, wt := raiseStopped(t, "#!/usr/bin/env bash\nexit 1\n")
	before := r.Snapshot() + "\n--\n" + r.Git(wt, "rev-parse", "HEAD")
	code, out, errOut := salvageIn(t, r, wt)
	if code != 1 || !strings.Contains(errOut, "c0001 check.sh failed; rolled back R0001/1/c0001") {
		t.Fatalf("code=%d\nstdout=%s\nstderr=%s", code, out, errOut)
	}
	if after := r.Snapshot() + "\n--\n" + r.Git(wt, "rev-parse", "HEAD"); after != before {
		t.Fatalf("the rollback left the repository changed:\nbefore:\n%s\nafter:\n%s", before, after)
	}
	if st := r.Git(wt, "status", "--porcelain"); st != "" {
		t.Fatalf("the rollback left the worktree dirty:\n%s", st)
	}
}

// F2: an unknown id is an engine error, with the "tracker salvage: " prefix (no origin, so no main-checkout refusal
// comes first).
func TestSalvageUnknownIDHasTheEnginePrefix(t *testing.T) {
	t.Parallel()
	r := deliverytest.New(t, deliverytest.Options{NoOrigin: true})
	var out, errBuf bytes.Buffer
	code := Run(context.Background(), guardutil.Env{RepoRoot: r.Main, Environ: r.Env, Stdout: &out, Stderr: &errBuf}, []string{"R9999", "--from", "R0002"})
	if code != 1 || errBuf.String() != "tracker salvage: no such tracker item: R9999\n" {
		t.Fatalf("code=%d stderr=%q", code, errBuf.String())
	}
}
