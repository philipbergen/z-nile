package done

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/deliverytest"
)

func TestDoneRefusesOriginMainConflictBeforeCheck(t *testing.T) {
	t.Parallel()
	marker := filepath.Join(t.TempDir(), "check-ran")
	raftSh := "#!/usr/bin/env bash\ntouch '" + marker + "'\nexit 0\n"
	r := deliverytest.New(t, deliverytest.Options{RaftSh: raftSh})

	r.Write("clash.txt", "base\n")
	r.Commit("seed clash")
	r.Git(r.Main, "push", "-q", "origin", "main")

	// Start R0001/1/c0001 from base and edit clash.txt.
	r.StartLayer()
	r.Write("clash.txt", "layer\n")
	r.Commit("c0001: edit clash")
	r.Write(deliverytest.RaftDir+"/final-review-001.md", "# Review 001\n\nVerdict: approve\n")
	r.Commit("R0001: final-review-001")

	// Advance origin/main with a conflicting change to clash.txt from a scratch clone.
	other := filepath.Join(t.TempDir(), "other")
	r.Git(filepath.Dir(other), "clone", "-q", r.Origin, other)
	r.Git(other, "config", "user.name", "Other")
	r.Git(other, "config", "user.email", "other@example.invalid")
	if err := os.WriteFile(filepath.Join(other, "clash.txt"), []byte("main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.Git(other, "add", "clash.txt")
	r.Git(other, "commit", "-q", "-m", "main: edit clash")
	r.Git(other, "push", "-q", "origin", "main")
	r.Git(r.Main, "fetch", "-q", "origin")

	before := r.Snapshot()
	code, out, errOut := doneOn(t, r, nil, "R0001")
	want := deliverytest.Layer + " does not merge onto main: ./zn restack " + deliverytest.Raft
	if code != 1 || !strings.Contains(errOut, want) {
		t.Fatalf("want exit 1 with %q\ncode=%d\nstdout=%s\nstderr=%s", want, code, out, errOut)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatalf("check.sh ran before conflict refusal (marker %s exists)", marker)
	}
	if after := r.Snapshot(); after != before {
		t.Fatalf("the refusal changed the repository:\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

func TestDoneOnBaseKeepsNotLandedRefusalWhenOriginMainConflicts(t *testing.T) {
	t.Parallel()
	r := deliverytest.New(t, deliverytest.Options{})

	// Rewrite the claim commit so R0001 is built --on R0000 (an unlanded base raft).
	r.Write("clash.txt", "base\n")
	r.Write("z-nile/settings.toml", "[tracker]\nmode = \"in-repo\"\n\n[gate]\npre_code_approval = \"off\"\n")
	r.Commit("seed clash")
	r.Write(".trackers/pickman/rafts/active/R0000/R0000.md", "---\nid: R0000\nslug: base\ntitle: base raft\nstatus: "+r.Claim+"\nissues: [c0000]\n---\n# R0000\n")
	r.Git(r.Main, "add", "-A")
	r.Git(r.Main, "commit", "-q", "-m", "tracker: ready R0001 sample raft\n\nOn: R0000")
	r.Git(r.Main, "push", "-q", "origin", "main")
	baseSHA := r.Git(r.Main, "rev-parse", "HEAD")

	// Push an unlanded base branch for R0001/base and start R0001 on top of it.
	r.Git(r.Main, "switch", "-q", "-c", "R0001/base")
	r.Write("base-only.txt", "from R0000\n")
	r.Commit("c0000: base")
	r.Git(r.Main, "push", "-q", "origin", "R0001/base")

	r.Git(r.Main, "switch", "-q", "-c", deliverytest.Layer)
	r.Write("clash.txt", "layer\n")
	r.Commit("c0001: edit clash")
	r.Write(deliverytest.RaftDir+"/final-review-001.md", "# Review 001\n\nVerdict: approve\n")
	r.Commit("R0001: final-review-001")

	// Advance origin/main from baseSHA with a conflicting edit to clash.txt.
	other := filepath.Join(t.TempDir(), "other")
	r.Git(filepath.Dir(other), "clone", "-q", r.Origin, other)
	r.Git(other, "config", "user.name", "Other")
	r.Git(other, "config", "user.email", "other@example.invalid")
	r.Git(other, "checkout", "-q", baseSHA)
	if err := os.WriteFile(filepath.Join(other, "clash.txt"), []byte("main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.Git(other, "add", "clash.txt")
	r.Git(other, "commit", "-q", "-m", "main: edit clash")
	r.Git(other, "push", "-q", "origin", "HEAD:main")
	r.Git(r.Main, "fetch", "-q", "origin")

	before := r.Snapshot()
	code, out, errOut := doneOn(t, r, nil, "R0001")
	if strings.Contains(errOut, "does not merge onto main") {
		t.Fatalf("expected --on R0000 stack to skip origin/main conflict pre-check\ncode=%d\nstdout=%s\nstderr=%s", code, out, errOut)
	}
	const want = "R0001 is built on R0000, which has not landed"
	if code != 1 || !strings.Contains(errOut, want) {
		t.Fatalf("want exit 1 with %q\ncode=%d\nstdout=%s\nstderr=%s", want, code, out, errOut)
	}
	if after := r.Snapshot(); after != before {
		t.Fatalf("the refusal changed the repository:\nbefore:\n%s\nafter:\n%s", before, after)
	}
}
