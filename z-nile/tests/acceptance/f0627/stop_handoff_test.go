package stop

// f0627 AC4: `./zn stop <R>` says where the stopped raft's handoff.md is on its top layer, warns when it has none or
// when it breaks the format, and says nothing of a handoff for a raft with no layer or one a raise-stop emptied. It
// never refuses for want of one. check.sh copies this file into z-nile/go/internal/cmd/stop; the fixture is
// deliverytest's throwaway origin and clone under the test's temporary folder.

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"znile/internal/cmd/deliverytest"
	"znile/internal/cmd/guardutil"
)

const handoffRel = deliverytest.RaftDir + "/handoff.md"

func f0627Entry(heading string) string {
	return "## " + heading + "\n### Decided and why\n- a\n### Done and left\n- b\n### Key files\n- `work.txt`\n### Tried and failed\n- c\n"
}

// f0627Fixture is deliverytest's fixture with a fence.sh on main that answers "unguarded", so stop may publish.
func f0627Fixture(t *testing.T) *deliverytest.Repo {
	t.Helper()
	r := deliverytest.New(t, deliverytest.Options{})
	r.Write("z-nile/lib/fence.sh", "pickman_guarded() { echo unguarded; }\n")
	r.Commit("fixture: fence")
	r.Git(r.Main, "push", "-q", "origin", "main")
	return r
}

// started is the fixture with layer 1 started and pushed carrying files, the clone back on a clean main.
func started(t *testing.T, files map[string]string) *deliverytest.Repo {
	t.Helper()
	r := f0627Fixture(t)
	r.StartLayer()
	for rel, text := range files {
		r.Write(rel, text)
	}
	if len(files) > 0 {
		r.Commit("R0001: handoff")
	}
	r.Git(r.Main, "push", "-q", "-u", "origin", deliverytest.Layer)
	r.Git(r.Main, "switch", "-q", "main")
	return r
}

func stopOn(t *testing.T, r *deliverytest.Repo) (int, string, string) {
	t.Helper()
	var out, errBuf bytes.Buffer
	code := Run(context.Background(), guardutil.Env{RepoRoot: r.Main, Environ: r.Env, Stdout: &out, Stderr: &errBuf}, []string{deliverytest.Raft})
	return code, out.String(), errBuf.String()
}

func TestF0627StopNamesTheHandoff(t *testing.T) {
	r := started(t, map[string]string{handoffRel: "# Handoff: R0001\n\n" + f0627Entry("2026-12-15, c0001, stop") + "\n" + f0627Entry("2026-12-16, c0001, quota")})
	code, out, errOut := stopOn(t, r)
	if code != 0 || !strings.Contains(out, "stopped R0001 (c0001)") {
		t.Fatalf("code=%d\nstdout=%s\nstderr=%s", code, out, errOut)
	}
	want := "handoff: R0001/1/c0001:.trackers/pickman/rafts/active/R0001/handoff.md holds 2 entries, the last 2026-12-16, c0001, quota: the next worker reads it first\n"
	if !strings.Contains(out, want) {
		t.Errorf("stdout lacks %q:\n%s", want, out)
	}
	if strings.Contains(errOut, "warning:") {
		t.Errorf("a good handoff drew a warning:\n%s", errOut)
	}
	// stop leaves the branch as it is: the handoff is still on it for the next worker
	if got := r.Git(r.Main, "show", "origin/"+deliverytest.Layer+":"+handoffRel); !strings.Contains(got, "2026-12-16, c0001, quota") {
		t.Errorf("the layer lost its handoff: %q", got)
	}
}

func TestF0627StopWarnsOfABrokenHandoff(t *testing.T) {
	broken := strings.Replace(f0627Entry("2026-12-15, c0001, stop"), "### Tried and failed\n- c\n", "", 1)
	r := started(t, map[string]string{handoffRel: broken})
	code, out, errOut := stopOn(t, r)
	if code != 0 {
		t.Fatalf("stop refused for a broken handoff: code=%d\nstdout=%s\nstderr=%s", code, out, errOut)
	}
	want := `warning: .trackers/pickman/rafts/active/R0001/handoff.md on R0001/1/c0001: entry at line 1 lacks "### Tried and failed"`
	if !strings.Contains(errOut, want) {
		t.Errorf("stderr lacks %q:\n%s", want, errOut)
	}
	if !strings.Contains(out, "holds 1 entry, the last 2026-12-15, c0001, stop") {
		t.Errorf("stdout:\n%s", out)
	}
}

func TestF0627StopWarnsWhenTheTopLayerHasNone(t *testing.T) {
	r := started(t, nil)
	code, out, errOut := stopOn(t, r)
	if code != 0 || !strings.Contains(out, "stopped R0001 (c0001)") {
		t.Fatalf("code=%d\nstdout=%s\nstderr=%s", code, out, errOut)
	}
	want := "warning: R0001/1/c0001 holds no .trackers/pickman/rafts/active/R0001/handoff.md: a worker that stops a raft it is building writes one first (zz-execute, Handoff note)"
	if !strings.Contains(errOut, want) {
		t.Errorf("stderr lacks %q:\n%s", want, errOut)
	}
	if strings.Contains(out, "handoff:") {
		t.Errorf("stdout names a handoff that does not exist:\n%s", out)
	}
}

// The top layer is the one read: an older handoff on layer 1 is not the one named when layer 2 has its own.
func TestF0627StopReadsTheTopLayer(t *testing.T) {
	r := started(t, map[string]string{handoffRel: f0627Entry("2026-12-14, c0001, stop")})
	r.Git(r.Main, "switch", "-q", "-c", "R0001/2/c0001", deliverytest.Layer)
	r.Write(handoffRel, f0627Entry("2026-12-14, c0001, stop")+"\n"+f0627Entry("2026-12-15, c0001, step"))
	r.Commit("R0001: second handoff")
	r.Git(r.Main, "push", "-q", "-u", "origin", "R0001/2/c0001")
	r.Git(r.Main, "switch", "-q", "main")
	code, out, errOut := stopOn(t, r)
	if code != 0 {
		t.Fatalf("code=%d\nstdout=%s\nstderr=%s", code, out, errOut)
	}
	if !strings.Contains(out, "handoff: R0001/2/c0001:.trackers/pickman/rafts/active/R0001/handoff.md holds 2 entries, the last 2026-12-15, c0001, step") {
		t.Errorf("stdout:\n%s", out)
	}
}

func TestF0627StopOfAnUnstartedRaftSaysNoHandoff(t *testing.T) {
	r := f0627Fixture(t)
	code, out, errOut := stopOn(t, r)
	if code != 0 || !strings.Contains(out, "stopped R0001 (c0001)") {
		t.Fatalf("code=%d\nstdout=%s\nstderr=%s", code, out, errOut)
	}
	if strings.Contains(out+errOut, "handoff") {
		t.Errorf("a raft with no layer drew a handoff line:\nstdout=%s\nstderr=%s", out, errOut)
	}
}

// A raise-stop empties the raft: nothing resumes it, so no handoff line is printed, whether the layer has one or not.
func TestF0627RaiseStopSaysNoHandoff(t *testing.T) {
	r := started(t, map[string]string{deliverytest.RaftDir + "/final-review-001.md": "# Final review 001\n\nVerdict: revise\n\nLevel: risky\n"})
	code, out, errOut := stopOn(t, r)
	if code != 0 || !strings.Contains(out, "c0001 raised to risky") {
		t.Fatalf("not a raise-stop: code=%d\nstdout=%s\nstderr=%s", code, out, errOut)
	}
	if strings.Contains(out+errOut, "handoff") {
		t.Errorf("a raise-stop drew a handoff line:\nstdout=%s\nstderr=%s", out, errOut)
	}
}
