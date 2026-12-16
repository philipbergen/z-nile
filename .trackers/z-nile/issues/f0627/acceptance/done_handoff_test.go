package done

// f0627 AC5: the landing removes the raft's handoff.md, so main never carries one, and a raft with none lands as
// before. check.sh copies this file into z-nile/go/internal/cmd/done; the fixture is deliverytest's throwaway origin
// and clone under the test's temporary folder.

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"znile/internal/cmd/deliverytest"
	"znile/internal/cmd/finish"
	"znile/internal/cmd/guardutil"
)

const f0627Handoff = "## 2026-12-15, c0001, stop\n### Decided and why\n- a\n### Done and left\n- b\n### Key files\n- `work.txt`\n### Tried and failed\n- c\n"

// f0627Landable is done's landable fixture with handoff.md committed on the layer: "before finish" (the ticket's one
// commit carries it), "after finish" (with the final review and the trace, a top-layer commit after the finish) or
// "after trace" (its own commit after the trace's, as a stop during the final review leaves it).
func f0627Landable(t *testing.T, when string) *deliverytest.Repo {
	t.Helper()
	r := deliverytest.New(t, deliverytest.Options{})
	r.StartLayer()
	if when == "before finish" {
		r.Write(deliverytest.RaftDir+"/handoff.md", f0627Handoff)
		r.Commit("R0001: handoff")
	}
	var out, errBuf bytes.Buffer
	if code := finish.Run(context.Background(), guardutil.Env{RepoRoot: r.Main, Environ: r.Env, Stdout: &out, Stderr: &errBuf}, []string{deliverytest.Issue}); code != 0 {
		t.Fatalf("finish: code=%d\n%s\n%s", code, out.String(), errBuf.String())
	}
	if when == "after finish" {
		r.Write(deliverytest.RaftDir+"/handoff.md", f0627Handoff)
	}
	r.Write(deliverytest.RaftDir+"/final-review-001.md", "# Review 001\n\nVerdict: approve\n")
	r.Trace(r.Git(r.Main, "rev-parse", "HEAD"))
	r.Commit("R0001: final review and trace")
	if when == "after trace" {
		r.Write(deliverytest.RaftDir+"/handoff.md", f0627Handoff)
		r.Commit("R0001: handoff")
	}
	r.Git(r.Main, "push", "-q", "origin", deliverytest.Layer)
	return r
}

func f0627Done(t *testing.T, r *deliverytest.Repo) (int, string, string) {
	t.Helper()
	var out, errBuf bytes.Buffer
	code := Run(context.Background(), guardutil.Env{RepoRoot: r.Main, Environ: r.Env, Stdout: &out, Stderr: &errBuf}, []string{deliverytest.Raft})
	return code, out.String(), errBuf.String()
}

func TestF0627DoneRemovesTheHandoff(t *testing.T) {
	for _, before := range []string{"before finish", "after finish", "after trace"} {
		r := f0627Landable(t, before)
		code, out, errOut := f0627Done(t, r)
		if code != 0 || !strings.Contains(out, "landed R0001") {
			t.Fatalf("%s: code=%d\nstdout=%s\nstderr=%s", before, code, out, errOut)
		}
		if !strings.Contains(out, "removed .trackers/pickman/rafts/done/R0001/handoff.md from the landing: main never carries a handoff") {
			t.Errorf("%s: stdout does not say the handoff was removed:\n%s", before, out)
		}
		listed := r.Git(r.Origin, "ls-tree", "-r", "--name-only", "main")
		if strings.Contains(listed, "handoff.md") {
			t.Errorf("%s: origin/main carries a handoff:\n%s", before, listed)
		}
		if !strings.Contains(listed, ".trackers/pickman/rafts/done/R0001/trace.md") {
			t.Errorf("%s: the raft did not land in done/:\n%s", before, listed)
		}
		// the layer keeps it: the landing removes it from main's tree, not from the layer's history
		if got := r.Git(r.Origin, "show", deliverytest.Layer+":"+deliverytest.RaftDir+"/handoff.md"); !strings.Contains(got, "2026-12-15, c0001, stop") {
			t.Errorf("%s: the layer lost its handoff: %q", before, got)
		}
	}
}

func TestF0627DoneWithoutAHandoffSaysNothingOfIt(t *testing.T) {
	r := landable(t)
	code, out, errOut := f0627Done(t, r)
	if code != 0 || !strings.Contains(out, "landed R0001") {
		t.Fatalf("code=%d\nstdout=%s\nstderr=%s", code, out, errOut)
	}
	if strings.Contains(out+errOut, "handoff") {
		t.Errorf("a landing with no handoff mentions one:\nstdout=%s\nstderr=%s", out, errOut)
	}
}
