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

// TestDonePostPushPRSyncOrderAndNonBlocking verifies Go done runs zero gh calls before main is pushed,
// batches open PR lookups via GraphQL post-push without calling pr view, and warns without rollback on gh failures.
func TestDonePostPushPRSyncOrderAndNonBlocking(t *testing.T) {
	r := landable(t)
	base := filepath.Dir(r.Origin)
	ghOrigin := filepath.Join(base, "github.com", "acme", "demo.git")
	if err := os.MkdirAll(filepath.Dir(ghOrigin), 0o755); err != nil {
		t.Fatal(err)
	}
	r.Git(base, "clone", "-q", "--bare", r.Origin, ghOrigin)
	r.Git(r.Main, "remote", "set-url", "origin", ghOrigin)
	r.Git(r.Main, "fetch", "-q", "origin")

	binDir := filepath.Join(base, "bin")
	ghLog := filepath.Join(base, "gh.log")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	ghScript := "#!/usr/bin/env bash\n" +
		"subj=$(git --git-dir=\"" + ghOrigin + "\" log -1 --format=%s refs/heads/main 2>/dev/null || echo none)\n" +
		"printf \"%s||%s\\n\" \"$subj\" \"$*\" >> \"" + ghLog + "\"\n" +
		"if [ -n \"${GH_FAIL_ALL:-}\" ]; then echo \"gh: down\" >&2; exit 1; fi\n" +
		"case \"$1 $2\" in\n" +
		"  \"api graphql\") printf '%s\\n' '{\"data\":{\"repository\":{\"l1\":{\"nodes\":[{\"number\":101,\"baseRefName\":\"R0000/1/c0000\"}]}}}}'; exit 0 ;;\n" +
		"  \"pr edit\") exit 0 ;;\n" +
		"esac\n" +
		"exit 0\n"
	if err := os.WriteFile(filepath.Join(binDir, "gh"), []byte(ghScript), 0o755); err != nil {
		t.Fatal(err)
	}

	envWithGh := func(extra ...string) []string {
		out := make([]string, 0, len(r.Env)+len(extra))
		for _, kv := range r.Env {
			if strings.HasPrefix(kv, "PATH=") {
				out = append(out, "PATH="+binDir+":"+strings.TrimPrefix(kv, "PATH="))
			} else {
				out = append(out, kv)
			}
		}
		return append(out, extra...)
	}

	// 1. Rejected push makes zero gh calls
	ghHook := filepath.Join(ghOrigin, "hooks", "pre-receive")
	if err := os.MkdirAll(filepath.Dir(ghHook), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ghHook, []byte("#!/usr/bin/env bash\nwhile read -r old new ref; do [ \"$ref\" = refs/heads/main ] && exit 1; done\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ghLog, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, errOut := doneOn(t, r, envWithGh(), deliverytest.Raft)
	if code != 1 || !strings.Contains(errOut, "could not push") {
		t.Fatalf("expected push refusal, code=%d err=%s", code, errOut)
	}
	if raw, _ := os.ReadFile(ghLog); strings.TrimSpace(string(raw)) != "" {
		t.Fatalf("expected zero gh calls on rejected push, got %s", string(raw))
	}
	_ = os.Remove(ghHook)

	// 2. Post-push gh failure warns on stderr without rolling back valid push to main
	if err := os.WriteFile(ghLog, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := doneOn(t, r, envWithGh("GH_FAIL_ALL=1"), deliverytest.Raft)
	if code != 0 || !strings.Contains(out, "landed R0001") || !strings.Contains(errOut, "warning:") {
		t.Fatalf("expected landing with warning on gh failure, code=%d out=%s err=%s", code, out, errOut)
	}
	if got := r.Git(ghOrigin, "log", "-1", "--format=%s", "refs/heads/main"); got != "R0001: bind c0001" {
		t.Fatalf("expected binding commit on origin/main, got %q", got)
	}
	logRaw, _ := os.ReadFile(ghLog)
	logText := string(logRaw)
	if !strings.Contains(logText, "R0001: bind c0001||api graphql") {
		t.Fatalf("expected post-push api graphql call, got %s", logText)
	}
	if strings.Contains(logText, "||pr view") {
		t.Fatalf("unexpected gh pr view call: %s", logText)
	}
}

// d0535 R1: done's gate on the done tree runs plain `z-nile/check.sh --affected`, with no `--base`, after main gained a
// commit in the raft's blast radius since the fork.
func TestDoneGatesOnlyTheRaftsOwnChanges(t *testing.T) {
	r := landable(t)
	logPath := filepath.Join(t.TempDir(), "gate.log")
	clone := filepath.Join(t.TempDir(), "other")
	r.Git(r.Main, "clone", "-q", r.Origin, clone)
	stub := "#!/usr/bin/env bash\necho \"$*\" >> " + logPath + "\nexit 0\n"
	if err := os.MkdirAll(filepath.Join(clone, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(clone, "z-nile", "check.sh"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(clone, "pickman", "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(clone, "pickman", "src", "gained.luau"), []byte("return {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.Git(clone, "add", "-A")
	r.Git(clone, "commit", "-q", "-m", "main gains code")
	r.Git(clone, "push", "-q", "origin", "HEAD:main")
	env := append(append([]string{}, r.Env...), "PICKMAN_DONE_GATE=1")
	code, out, errOut := doneOn(t, r, env, deliverytest.Raft)
	if code != 0 || !strings.Contains(out, "landed R0001") {
		t.Fatalf("code=%d\nstdout=%s\nstderr=%s", code, out, errOut)
	}
	raw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("the gate did not run: %v\nstdout=%s", err, out)
	}
	if got := strings.TrimSpace(string(raw)); got != "--affected" {
		t.Fatalf("the done gate was run with %q, want exactly --affected", got)
	}
}
