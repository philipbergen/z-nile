package start

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/deliverytest"
	"znile/internal/cmd/guardutil"
)

// F3 (final-review-001): each guard start runs before it moves anything has a case only it refuses, with its own
// message and an unchanged repository.

func startOn(t *testing.T, r *deliverytest.Repo, args ...string) (int, string, string) {
	t.Helper()
	var out, errBuf bytes.Buffer
	code := Run(context.Background(), guardutil.Env{RepoRoot: r.Main, Environ: r.Env, Stdout: &out, Stderr: &errBuf}, args)
	return code, out.String(), errBuf.String()
}

func refused(t *testing.T, r *deliverytest.Repo, want string) {
	t.Helper()
	before := r.Snapshot()
	code, out, errOut := startOn(t, r, "R0001")
	if code != 1 || errOut != want {
		t.Fatalf("want exit 1 with %q\ncode=%d\nstdout=%s\nstderr=%q", want, code, out, errOut)
	}
	if after := r.Snapshot(); after != before {
		t.Fatalf("the refusal changed the repository:\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

// M4: a readied raft starts only from a clean tree.
func TestStartRefusesADirtyTree(t *testing.T) {
	t.Parallel()
	r := deliverytest.New(t, deliverytest.Options{})
	r.Write("stray.txt", "x\n")
	refused(t, r, "working tree is not clean\n")
}

// A raft origin/main does not hold readied (here: moved back to the backlog there) is never started.
func TestStartRefusesARaftOriginDoesNotHoldReadied(t *testing.T) {
	t.Parallel()
	r := deliverytest.New(t, deliverytest.Options{})
	r.Git(r.Main, "switch", "-q", "-c", "elsewhere")
	if err := os.MkdirAll(filepath.Join(r.Main, ".trackers/pickman/rafts/backlog"), 0o755); err != nil {
		t.Fatal(err)
	}
	r.Git(r.Main, "mv", deliverytest.RaftDir, ".trackers/pickman/rafts/backlog/R0001")
	r.Git(r.Main, "commit", "-q", "-m", "unready on origin")
	r.Git(r.Main, "push", "-q", "origin", "HEAD:main")
	r.Git(r.Main, "switch", "-q", "main")
	r.Git(r.Main, "branch", "-q", "-D", "elsewhere")
	r.Git(r.Main, "fetch", "-q", "origin")
	refused(t, r, "R0001 is not readied on origin/main: run ./zn ready R0001 in the main checkout\n")
}

// F5: a status git cannot give is never read as a clean tree.
func TestStartStopsWhenGitStatusFails(t *testing.T) {
	t.Parallel()
	r := deliverytest.New(t, deliverytest.Options{})
	if err := os.WriteFile(filepath.Join(r.Main, ".git", "index"), []byte("not an index"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, errOut := startOn(t, r, "R0001")
	if code != 1 || !strings.HasPrefix(errOut, "tracker start: git status --porcelain failed (128):\n") {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
}

// F2: an unknown id is an engine error, with the "tracker start: " prefix.
func TestStartUnknownIDHasTheEnginePrefix(t *testing.T) {
	t.Parallel()
	r := deliverytest.New(t, deliverytest.Options{})
	code, _, errOut := startOn(t, r, "R9999")
	if code != 1 || errOut != "tracker start: no such tracker item: R9999\n" {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
}
