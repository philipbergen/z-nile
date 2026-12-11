package done

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/deliverytest"
	"znile/internal/cmd/finish"
	"znile/internal/cmd/guardutil"
)

// F3 (final-review-001): done's checks past the review (the trace), its rollback when main refuses the push, and its
// merge-again when main moved during the landing, on a fixture that really lands.

// landable is a fixture whose one layer is finished, reviewed (approve), traced and pushed: done lands it.
func landable(t *testing.T) *deliverytest.Repo {
	t.Helper()
	r := deliverytest.New(t, deliverytest.Options{})
	r.StartLayer()
	var out, errBuf bytes.Buffer
	if code := finish.Run(context.Background(), guardutil.Env{RepoRoot: r.Main, Environ: r.Env, Stdout: &out, Stderr: &errBuf}, []string{deliverytest.Issue}); code != 0 {
		t.Fatalf("finish: code=%d\n%s\n%s", code, out.String(), errBuf.String())
	}
	r.Write(deliverytest.RaftDir+"/final-review-001.md", "# Review 001\n\nVerdict: approve\n")
	r.Trace(r.Git(r.Main, "rev-parse", "HEAD"))
	r.Commit("R0001: final review and trace")
	r.Git(r.Main, "push", "-q", "origin", deliverytest.Layer)
	return r
}

// hook installs body as origin's pre-receive hook.
func hook(t *testing.T, r *deliverytest.Repo, body string) {
	t.Helper()
	p := filepath.Join(r.Origin, "hooks", "pre-receive")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("#!/usr/bin/env bash\n"+body), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestDoneLandsTheFixture(t *testing.T) {
	r := landable(t)
	code, out, errOut := doneOn(t, r, nil, deliverytest.Raft)
	if code != 0 || !strings.Contains(out, "landed R0001") {
		t.Fatalf("code=%d\nstdout=%s\nstderr=%s", code, out, errOut)
	}
	if r.Git(r.Origin, "rev-parse", "main") != r.Git(r.Main, "rev-parse", "HEAD") {
		t.Fatal("origin/main is not the landed commit")
	}
}

func TestDoneRefusesAStaleTrace(t *testing.T) {
	r := landable(t)
	r.Trace("0000000000000000000000000000000000000000")
	r.Commit("R0001: stale trace")
	r.Git(r.Main, "push", "-q", "origin", deliverytest.Layer)
	refused(t, r, nil, "R0001 trace --check failed:\nrow Commit, commit: table is stale")
}

// Main refuses the binding commit and has not moved: done puts everything back and says so.
func TestDoneRollsBackWhenMainRefusesThePush(t *testing.T) {
	r := landable(t)
	hook(t, r, "while read -r old new ref; do [ \"$ref\" = refs/heads/main ] && { echo 'main is closed' >&2; exit 1; }; done\nexit 0\n")
	before := r.Snapshot()
	code, out, errOut := doneOn(t, r, nil, deliverytest.Raft)
	if code != 1 || !strings.Contains(errOut, "could not push the binding commit to main (rolled back)") {
		t.Fatalf("code=%d\nstdout=%s\nstderr=%s", code, out, errOut)
	}
	if after := r.Snapshot(); after != before {
		t.Fatalf("the rollback left the repository changed:\nbefore:\n%s\nafter:\n%s", before, after)
	}
	if _, err := os.Stat(filepath.Join(r.Main, ".trackers/pickman/rafts/done/R0001")); err == nil {
		t.Fatal("the rollback left R0001 in done/")
	}
}

// Another landing reaches main while done pushes (the hook puts a commit on main and refuses once): done merges onto
// the new main and lands on top of it.
func TestDoneMergesAgainWhenMainMoved(t *testing.T) {
	r := landable(t)
	hook(t, r, `flag="$PWD/moved-once"
while read -r old new ref; do
	if [ "$ref" = refs/heads/main ] && [ ! -e "$flag" ]; then
		: > "$flag"
		unset GIT_QUARANTINE_PATH GIT_OBJECT_DIRECTORY GIT_ALTERNATE_OBJECT_DIRECTORIES
		export GIT_INDEX_FILE="$PWD/moved-index"
		git read-tree "$old"
		blob=$(echo other | git hash-object -w --stdin)
		git update-index --add --cacheinfo 100644,"$blob",other.txt
		c=$(git commit-tree "$(git write-tree)" -p "$old" -m "another landing")
		git update-ref refs/heads/main "$c" "$old"
		echo 'main moved' >&2
		exit 1
	fi
done
exit 0
`)
	code, out, errOut := doneOn(t, r, nil, deliverytest.Raft)
	if code != 0 || !strings.Contains(out, "(attempt 2 of 9)") || !strings.Contains(out, "landed R0001") {
		t.Fatalf("code=%d\nstdout=%s\nstderr=%s", code, out, errOut)
	}
	if _, _, err := r.TryGit(r.Origin, "merge-base", "--is-ancestor", "main~1", "main"); err != nil {
		t.Fatal(err)
	}
	if got := r.Git(r.Origin, "show", "main:other.txt"); got != "other" {
		t.Fatalf("the landing dropped the other landing's commit: other.txt=%q", got)
	}
}
