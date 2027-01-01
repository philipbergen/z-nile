package deliveryutil

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/store"
)

func capGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.invalid",
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, out)
	}
}

func capWrite(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

func capIssueDoc(id string) string {
	return "---\n" +
		"id: " + id + "\n" +
		"type: feature\n" +
		"title: Cap verify fixture\n" +
		"slug: cap-verify\n" +
		"risk: normal\n" +
		"size: 40\n" +
		"design: draft\n" +
		"idea: challenged\n" +
		"---\n\n" +
		"# " + id + ": Cap verify fixture\n\n" +
		"## Problem\n- Fixture.\n\n" +
		"## Non-goals\n- None.\n\n" +
		"## Solution\n- Fixture.\n\n" +
		"## Steelman\nPremise: none.\nSimpler: none.\n\n" +
		"## Design\n- Concrete.\n\n" +
		"### Touched modules\n- `z-nile/go/internal/cmd/query/rounds.go`\n\n" +
		"### Affected specs\n- none\n\n" +
		"## Unknowns & experiments\n- E1 (reasoned): ok.\n\n" +
		"## Regression guard\nOverrides: none\n\n" +
		"## Test plan\n- none\n\n" +
		"## Acceptance criteria\n\n### Checked\n- AC1: Fixture check.\n\n### Judged\n### Observed\n\n" +
		"## Implementation steps\n- Step 1.\n\n" +
		"## Verification log\n\n" +
		"## Open to the human\nnone\n"
}

func capExplainer(id, hash string) string {
	return `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="zn-contract" content="` + hash + `"><title>` + id + `</title></head>
<body>
<section id="idea"><h2>The idea</h2><p>Plain summary.</p></section>
<section id="before"><h2>Before</h2><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 200 100"><rect x="10" y="10" width="80" height="40"/><text x="20" y="35">Before</text></svg></section>
<section id="changes"><h2>What changes where</h2><code class="path">z-nile/go/internal/cmd/query/rounds.go</code></section>
<section id="after"><h2>After</h2><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 200 100"><rect x="10" y="10" width="80" height="40"/><text x="20" y="35">After</text></svg></section>
<section id="choices"><h2>Choices</h2><div class="choice"><ul class="pros"><li>Bounded</li></ul><ul class="cons"><li>Extra check</li></ul></div></section>
</body></html>
`
}

func TestDesignCapVerificationReady(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	physBase, err := filepath.EvalSymlinks(base)
	if err != nil {
		t.Fatal(err)
	}
	bare := filepath.Join(physBase, "origin.git")
	repo := filepath.Join(physBase, "main")
	capGit(t, physBase, "init", "-q", "-b", "main", repo)
	capWrite(t, filepath.Join(repo, "z-nile", "projects.toml"),
		"retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n", 0o644)
	capWrite(t, filepath.Join(repo, "z-nile", "go", "internal", "cmd", "query", "rounds.go"), "package query\n", 0o644)
	issueDir := filepath.Join(repo, ".trackers", "z-nile", "issues", "f0010")
	capWrite(t, filepath.Join(issueDir, "f0010.md"), capIssueDoc("f0010"), 0o644)
	capWrite(t, filepath.Join(issueDir, "check.sh"),
		"#!/usr/bin/env bash\nsource \"$(git -C \"$(cd \"$(dirname \"${BASH_SOURCE[0]}\")\" && pwd -P)\" rev-parse --show-toplevel)/z-nile/lib/ac.sh\"\ncheck \"AC1: fixture\" true\nfinish\n", 0o755)
	capGit(t, repo, "add", "-A")
	capGit(t, repo, "commit", "-qm", "seed")
	capGit(t, physBase, "clone", "--bare", "-q", repo, bare)
	capGit(t, repo, "remote", "add", "origin", bare)
	capGit(t, repo, "fetch", "-q", "origin", "main")

	tracker, err := store.OpenTracker(repo)
	if err != nil {
		t.Fatal(err)
	}
	item, err := tracker.Get("f0010")
	if err != nil {
		t.Fatal(err)
	}
	env := guardutil.Env{RepoRoot: repo, Environ: os.Environ()}.Normalized()

	// Nil / raft guard fails closed.
	if DesignCapVerificationReady(context.Background(), env, repo, tracker, nil) {
		t.Fatal("nil item should return false")
	}
	if DesignCapVerificationReady(context.Background(), env, repo, tracker, &store.Item{ID: "R0001", Kind: store.KindRaft}) {
		t.Fatal("raft item should return false")
	}

	// Clean issue with no optional explainer.html / decisions.md passes.
	if !DesignCapVerificationReady(context.Background(), env, repo, tracker, item) {
		t.Fatal("clean issue without optional files should return true")
	}

	// Valid decisions.md passes; malformed decisions.md fails.
	decPath := filepath.Join(issueDir, "decisions.md")
	capWrite(t, decPath, "# decisions\n\nNo interesting choices.\n", 0o644)
	if !DesignCapVerificationReady(context.Background(), env, repo, tracker, item) {
		t.Fatal("clean issue with valid decisions.md should return true")
	}
	capWrite(t, decPath, "malformed decisions\n", 0o644)
	if DesignCapVerificationReady(context.Background(), env, repo, tracker, item) {
		t.Fatal("malformed decisions.md should return false")
	}
	_ = os.Remove(decPath)

	// Valid explainer.html passes; stale explainer.html fails.
	parts, _, err := query.CollectContract(repo, tracker.Registry, *item)
	if err != nil {
		t.Fatal(err)
	}
	expPath := filepath.Join(issueDir, "explainer.html")
	capWrite(t, expPath, capExplainer("f0010", query.HashContract(parts)), 0o644)
	if !DesignCapVerificationReady(context.Background(), env, repo, tracker, item) {
		t.Fatal("clean issue with valid explainer.html should return true")
	}
	capWrite(t, expPath, capExplainer("f0010", strings.Repeat("0", 64)), 0o644)
	if DesignCapVerificationReady(context.Background(), env, repo, tracker, item) {
		t.Fatal("stale explainer.html should return false")
	}
	_ = os.Remove(expPath)

	// Broken check.sh (missing AC1) fails check-design.
	capWrite(t, filepath.Join(issueDir, "check.sh"), "#!/usr/bin/env bash\nfinish\n", 0o755)
	if DesignCapVerificationReady(context.Background(), env, repo, tracker, item) {
		t.Fatal("check.sh missing AC1 should return false")
	}
}
