package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func d0856Put(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func d0856Run(t *testing.T, dir, pathEnv string, args ...string) (int, string, string) {
	t.Helper()
	f := newFake(t, false)
	f.d.cwd = func() (string, error) { return dir, nil }
	f.d.env = []string{
		"HOME=" + resolved(t),
		"PATH=" + pathEnv,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=Owner",
		"GIT_AUTHOR_EMAIL=owner@example.invalid",
		"GIT_COMMITTER_NAME=Owner",
		"GIT_COMMITTER_EMAIL=owner@example.invalid",
		"PICKMAN_PUBLISH=1",
		"ZN_LIVE=off",
	}
	f.d.stdinIsTTY = func() bool { return true }
	code := run(args, f.d)
	return code, f.out.String(), f.errOut.String()
}

func TestD0856AC4_RulePublishesAndUnblocksStatusPreparing(t *testing.T) {
	t.Parallel()

	tmp := resolved(t)
	origin := filepath.Join(tmp, "origin.git")
	work := filepath.Join(tmp, "main")
	gitOut(t, tmp, "init", "--bare", "-q", "-b", "main", origin)
	gitOut(t, tmp, "init", "-q", "-b", "main", work)
	gitOut(t, work, "remote", "add", "origin", origin)

	pathEnv := "/usr/bin:/bin:/usr/sbin:/sbin:/opt/homebrew/bin"
	if rg := os.Getenv("ZN_REAL_GIT"); rg != "" {
		pathEnv = filepath.Dir(rg) + ":" + pathEnv
	}

	d0856Put(t, work, "z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	d0856Put(t, work, ".trackers/next", "issue 100 a-b-c\nraft 100 d-e-f\n")
	// Copy repo fence helpers into the throwaway fixture so stateutil.Publishing runs normally.
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repoRoot := ""
	for d := wd; ; d = filepath.Dir(d) {
		if _, serr := os.Stat(filepath.Join(d, "z-nile", "lib", "fence.sh")); serr == nil {
			repoRoot = d
			break
		}
		if filepath.Dir(d) == d {
			t.Fatalf("cannot locate z-nile/lib/fence.sh above %s", wd)
		}
	}
	for _, rel := range []string{"z-nile/lib/fence.sh", "z-nile/lib/gitpath.sh"} {
		b, rerr := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(rel)))
		if rerr != nil {
			t.Fatalf("read %s: %v", rel, rerr)
		}
		d0856Put(t, work, rel, string(b))
	}
	d0856Put(t, work, ".trackers/z-nile/issues/c0010/c0010.md", strings.Join([]string{
		"---",
		"id: c0010",
		"type: chore",
		"title: Needs ruling",
		"slug: needs-ruling",
		"raft: ",
		"depends_on: []",
		"design: draft",
		"idea: challenged",
		"status: new-a-b-c",
		"---",
		"",
		"# c0010: Needs ruling",
		"",
		"## Problem",
		"- Concrete chore.",
		"",
		"## Open to the human",
		"- idea-review-001 F1: Not a ticket. Answer: disputed: concrete chore.",
		"",
	}, "\n"))
	d0856Put(t, work, ".trackers/z-nile/issues/c0010/idea-review-001.md", "# Idea review 001\n\n## Findings\n- F1: not a ticket\n\n## Verdict\nrevise\n")
	d0856Put(t, work, ".trackers/z-nile/issues/c0011/c0011.md", "---\nid: c0011\ntype: chore\ntitle: Closed\nslug: closed\nstatus: closed-a-b-c\nwont_do: obsolete\n---\n\n# c0011\n\n## Open to the human\n- idea-review-001 F1: Old.\n")
	d0856Put(t, work, ".trackers/z-nile/issues/active/c0012/c0012.md", "---\nid: c0012\ntype: chore\ntitle: Active\nslug: active\nraft: R0001\nstatus: active-a-b-c\n---\n\n# c0012\n\n## Open to the human\n- idea-review-001 F1: Active.\n")
	gitOut(t, work, "add", "-A")
	gitOut(t, work, "commit", "-qm", "seed")
	gitOut(t, work, "push", "-qu", "origin", "main")

	beforeSHA := strings.TrimSpace(gitOut(t, origin, "rev-parse", "refs/heads/main"))

	// Before ruling, zn status c0010 preparing fails on IdeaDesignRefusal.
	if rc, _, stderr := d0856Run(t, work, pathEnv, "status", "c0010", "preparing"); rc == 0 || !strings.Contains(stderr, "idea-review-001 F1") {
		t.Fatalf("expected status preparing before ruling to fail on idea-review-001 F1, got rc=%d stderr=%q", rc, stderr)
	}

	// Refusals leave origin/main untouched.
	for _, args := range [][]string{
		{"rule", "c0010", "idea-review-001 F9", "--note", "missing"},
		{"rule", "c0011", "idea-review-001 F1", "--note", "closed"},
		{"rule", "c0012", "idea-review-001 F1", "--note", "active"},
		{"rule", "c0010", "idea-review-001 F1", "--note", "   "},
		{"rule", "c0010", "idea-review-001 F1", "--note", "a\nb"},
	} {
		if rc, _, _ := d0856Run(t, work, pathEnv, args...); rc == 0 {
			t.Errorf("expected %v to fail", args)
		}
		if gotSHA := strings.TrimSpace(gitOut(t, origin, "rev-parse", "refs/heads/main")); gotSHA != beforeSHA {
			t.Fatalf("%v moved origin/main from %s to %s", args, beforeSHA, gotSHA)
		}
	}

	// Valid ruling publishes onto origin/main without requiring prepared-* or editing status:/design:.
	if rc, stdout, stderr := d0856Run(t, work, pathEnv, "rule", "c0010", "idea-review-001 F1", "--note", "proceed as chore"); rc != 0 {
		t.Fatalf("zn rule failed: rc=%d stdout=%q stderr=%q", rc, stdout, stderr)
	}
	afterSHA := strings.TrimSpace(gitOut(t, origin, "rev-parse", "refs/heads/main"))
	if afterSHA == beforeSHA {
		t.Fatalf("expected zn rule to advance origin/main")
	}
	originDoc := gitOut(t, origin, "show", "refs/heads/main:.trackers/z-nile/issues/c0010/c0010.md")
	if !strings.Contains(originDoc, "  Ruled (user, ") || !strings.Contains(originDoc, "): proceed as chore") {
		t.Fatalf("origin/main doc missing expected Ruled line:\n%s", originDoc)
	}
	if !strings.Contains(originDoc, "status: new-a-b-c") || !strings.Contains(originDoc, "design: draft") {
		t.Fatalf("zn rule altered status: or design::\n%s", originDoc)
	}

	// Duplicate ruling is refused without moving origin/main.
	if rc, _, _ := d0856Run(t, work, pathEnv, "rule", "c0010", "idea-review-001 F1", "--note", "duplicate"); rc == 0 {
		t.Fatalf("expected duplicate ruling to fail")
	}
	if gotSHA := strings.TrimSpace(gitOut(t, origin, "rev-parse", "refs/heads/main")); gotSHA != afterSHA {
		t.Fatalf("duplicate ruling moved origin/main from %s to %s", afterSHA, gotSHA)
	}

	// Now zn status c0010 preparing succeeds against origin/main.
	if rc, stdout, stderr := d0856Run(t, work, pathEnv, "status", "c0010", "preparing"); rc != 0 {
		t.Fatalf("expected status preparing after zn rule to succeed, got rc=%d stdout=%q stderr=%q", rc, stdout, stderr)
	}
}
