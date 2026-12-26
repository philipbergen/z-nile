package query_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"znile/internal/cmd/query"
	"znile/internal/gittest"
	"znile/internal/store"
)

var c0782IDMaskRe = regexp.MustCompile(`[fdcR][0-9]{4}`)

func c0782MaskedDigest(files ...string) string {
	var buf []byte
	for _, f := range files {
		buf = append(buf, []byte(f)...)
	}
	sum := sha256.Sum256(c0782IDMaskRe.ReplaceAll(buf, []byte("ID")))
	return hex.EncodeToString(sum[:])
}

func c0782RunGit(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	cmd := exec.Command(gittest.RealGit(t), args...)
	cmd.Dir = dir
	cmd.Env = env
	var out, errOut bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	if err := cmd.Run(); err != nil {
		t.Fatalf("git %v failed: %v\nstdout=%s\nstderr=%s", args, err, out.String(), errOut.String())
	}
	return strings.TrimSpace(out.String())
}

func c0782WriteFile(t *testing.T, root, rel, body string, mode os.FileMode) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
}

func c0782PinnedCheckSh(issueID, digestG, digestC string) string {
	return "#!/usr/bin/env bash\n" +
		"HERE=\"$(cd \"$(dirname \"${BASH_SOURCE[0]}\")\" && pwd -P)\"\n" +
		"A=\"$HERE/acceptance\"\n" +
		"[[ -d $A ]] || A=\"$PWD/tests/acceptance/" + issueID + "\"\n" +
		"digest() { cat \"$@\" | sed -E \"s|[fdcR][0-9]{4}|ID|g\" | shasum -a 256 | cut -d\" \" -f1; }\n" +
		"pinned() { # <sha256> <file> <ACn>\n" +
		"  local want=$1 file=$2 ac=$3 got\n" +
		"  got=$(digest \"$file\" \"$A/page-harness.mjs\" \"$A/facts.mjs\")\n" +
		"  [[ $got == \"$want\" ]] || return 1\n" +
		"}\n" +
		"G=" + digestG + "\n" +
		"C=" + digestC + "\n" +
		"check \"AC1: g\" \\\n" +
		"  pinned \"$G\" \"$A/godview.test.mjs\" AC1\n" +
		"check \"AC2: c\" \\\n" +
		"  pinned \"$C\" \"$A/colours.test.mjs\" AC2\n" +
		"finish\n"
}

func c0782GotestCheckSh(issueID, digestT1 string) string {
	return "#!/usr/bin/env bash\n" +
		"HERE=\"$(cd \"$(dirname \"${BASH_SOURCE[0]}\")\" && pwd -P)\"\n" +
		"A=\"$HERE/acceptance\"\n" +
		"[[ -d $A ]] || A=\"$PWD/tests/acceptance/" + issueID + "\"\n" +
		"digest() { cat \"$@\" | sed -E \"s|[fdcR][0-9]{4}|ID|g\" | shasum -a 256 | cut -d\" \" -f1; }\n" +
		"same() { # <sha256> <files...>\n" +
		"  local want=$1 got\n" +
		"  shift\n" +
		"  got=$(digest \"$@\")\n" +
		"  [[ $got == \"$want\" ]] && return 0\n" +
		"  return 1\n" +
		"}\n" +
		"gotest() { # <sha256> <test file> <package dir> <run pattern>\n" +
		"  same \"$1\" \"$A/$2\" || return 1\n" +
		"}\n" +
		"T1=" + digestT1 + "\n" +
		"check \"AC1: scan\" \\\n" +
		"  gotest \"$T1\" scan_test.go internal/obsolescence '^TestScan$'\n" +
		"finish\n"
}

func c0782SameCheckSh(issueID, digestL string) string {
	return "#!/usr/bin/env bash\n" +
		"HERE=\"$(cd \"$(dirname \"${BASH_SOURCE[0]}\")\" && pwd -P)\"\n" +
		"A=\"$HERE/acceptance\"\n" +
		"[[ -d $A ]] || A=\"$PWD/tests/acceptance/" + issueID + "\"\n" +
		"digest() { cat \"$@\" | sed -E \"s|[fdcR][0-9]{4}|ID|g\" | shasum -a 256 | cut -d\" \" -f1; }\n" +
		"same() { # <sha256> <files...>\n" +
		"  local want=$1 got\n" +
		"  shift\n" +
		"  got=$(digest \"$@\")\n" +
		"  [[ $got == \"$want\" ]] && return 0\n" +
		"  return 1\n" +
		"}\n" +
		"listed() {\n" +
		"  same \"$L\" \"$A/list.test.mjs\" \"$A/page-harness.mjs\" \"$A/facts.mjs\" || return 1\n" +
		"}\n" +
		"L=" + digestL + "\n" +
		"check \"AC1: list\" listed AC1\n" +
		"finish\n"
}

func c0782SeedBase(t *testing.T, choreType, overridesSection string, extraRaftMembers []string) (dir string, env []string, baseSHA string, gvOrig, harness, facts, colOrig, scanOrig, listOrig string) {
	t.Helper()
	base := t.TempDir()
	origin := filepath.Join(base, "origin.git")
	dir = filepath.Join(base, "main")
	env = gittest.Env(t, "ZN_LIVE=off", "GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL="+gittest.Email, "GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL="+gittest.Email)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	c0782RunGit(t, dir, env, "init", "-q", "-b", "main")

	gvOrig = "// godview orig f0630\n"
	harness = "// harness\n"
	facts = "// facts\n"
	colOrig = "// colours orig\n"
	scanOrig = "package scan\n// orig\n"
	listOrig = "// list orig f0588\n"

	digG := c0782MaskedDigest(gvOrig, harness, facts)
	digC := c0782MaskedDigest(colOrig, harness, facts)
	digT1 := c0782MaskedDigest(scanOrig)
	digL := c0782MaskedDigest(listOrig, harness, facts)

	c0782WriteFile(t, dir, "z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n", 0o644)
	c0782WriteFile(t, dir, "z-nile/tests/acceptance/f0630/godview.test.mjs", gvOrig, 0o644)
	c0782WriteFile(t, dir, "z-nile/tests/acceptance/f0630/page-harness.mjs", harness, 0o644)
	c0782WriteFile(t, dir, "z-nile/tests/acceptance/f0630/facts.mjs", facts, 0o644)
	c0782WriteFile(t, dir, "z-nile/tests/acceptance/f0630/colours.test.mjs", colOrig, 0o644)
	c0782WriteFile(t, dir, ".trackers/z-nile/issues/done/f0630/f0630.md", "---\nid: f0630\ntype: feature\nslug: gv\ntitle: gv\nstatus: done\n---\n# f0630\n", 0o644)
	c0782WriteFile(t, dir, ".trackers/z-nile/issues/done/f0630/check.sh", c0782PinnedCheckSh("f0630", digG, digC), 0o755)

	c0782WriteFile(t, dir, "z-nile/tests/acceptance/f0731/scan_test.go", scanOrig, 0o644)
	c0782WriteFile(t, dir, ".trackers/z-nile/issues/done/f0731/f0731.md", "---\nid: f0731\ntype: feature\nslug: sc\ntitle: sc\nstatus: done\n---\n# f0731\n", 0o644)
	c0782WriteFile(t, dir, ".trackers/z-nile/issues/done/f0731/check.sh", c0782GotestCheckSh("f0731", digT1), 0o755)

	c0782WriteFile(t, dir, "z-nile/tests/acceptance/f0588/list.test.mjs", listOrig, 0o644)
	c0782WriteFile(t, dir, "z-nile/tests/acceptance/f0588/page-harness.mjs", harness, 0o644)
	c0782WriteFile(t, dir, "z-nile/tests/acceptance/f0588/facts.mjs", facts, 0o644)
	c0782WriteFile(t, dir, ".trackers/z-nile/issues/done/f0588/f0588.md", "---\nid: f0588\ntype: feature\nslug: ls\ntitle: ls\nstatus: done\n---\n# f0588\n", 0o644)
	c0782WriteFile(t, dir, ".trackers/z-nile/issues/done/f0588/check.sh", c0782SameCheckSh("f0588", digL), 0o755)

	members := append([]string{"c0778"}, extraRaftMembers...)
	c0782WriteFile(t, dir, ".trackers/z-nile/rafts/active/R0496/R0496.md", "---\nid: R0496\ntype: "+choreType+"\nslug: n\ntitle: n\nstatus: active\nissues: ["+strings.Join(members, ", ")+"]\n---\n# R0496\n", 0o644)
	c0782WriteFile(t, dir, ".trackers/z-nile/issues/active/c0778/c0778.md", "---\nid: c0778\ntype: "+choreType+"\nslug: n\ntitle: n\nstatus: active\nraft: R0496\n---\n## Problem\n- p\n\n## Regression guard\n"+overridesSection+"\n\n## Test plan\n- t\n", 0o644)
	c0782WriteFile(t, dir, ".trackers/z-nile/issues/active/c0778/check.sh", "#!/usr/bin/env bash\nexit 0\n", 0o755)
	for _, mid := range extraRaftMembers {
		c0782WriteFile(t, dir, ".trackers/z-nile/issues/active/"+mid+"/"+mid+".md", "---\nid: "+mid+"\ntype: chore\nslug: x\ntitle: x\nstatus: active\nraft: R0496\n---\n## Problem\n- p\n\n## Regression guard\nOverrides: none\n\n## Test plan\n- t\n", 0o644)
		c0782WriteFile(t, dir, ".trackers/z-nile/issues/active/"+mid+"/check.sh", "#!/usr/bin/env bash\nexit 0\n", 0o755)
	}

	c0782RunGit(t, dir, env, "add", "-A")
	c0782RunGit(t, dir, env, "commit", "-q", "-m", "seed c0782 fixture")
	c0782RunGit(t, base, env, "init", "-q", "--bare", "-b", "main", origin)
	c0782RunGit(t, dir, env, "remote", "add", "origin", origin)
	c0782RunGit(t, dir, env, "push", "-q", "-u", "origin", "main")
	baseSHA = c0782RunGit(t, dir, env, "rev-parse", "HEAD")
	return dir, env, baseSHA, gvOrig, harness, facts, colOrig, scanOrig, listOrig
}

func c0782CheckRaft(t *testing.T, dir string, env []string, baseSHA, tipSHA string, bindIDs []string) []string {
	t.Helper()
	tr, err := store.OpenTracker(dir)
	if err != nil {
		t.Fatal(err)
	}
	raft, err := tr.Get("R0496")
	if err != nil {
		t.Fatal(err)
	}
	bindItems := make([]store.Item, 0, len(bindIDs))
	for _, id := range bindIDs {
		it, ierr := tr.Get(id)
		if ierr != nil {
			t.Fatal(ierr)
		}
		bindItems = append(bindItems, *it)
	}
	res, _, err := query.CheckRaftAcceptance(context.Background(), dir, env, tr, *raft, bindItems, baseSHA, tipSHA, 1)
	if err != nil {
		t.Fatalf("CheckRaftAcceptance error: %v", err)
	}
	return res.Problems
}

func c0782RequireRefusal(t *testing.T, probs []string, label string, anyOf ...string) {
	t.Helper()
	if len(probs) == 0 {
		t.Fatalf("%s: expected refusal, got no problems", label)
	}
	joined := strings.ToLower(strings.Join(probs, "\n"))
	for _, want := range anyOf {
		if strings.Contains(joined, strings.ToLower(want)) {
			return
		}
	}
	t.Fatalf("%s: expected refusal matching one of %q, got %v", label, anyOf, probs)
}

func TestC0782AC1(t *testing.T) {
	t.Parallel()

	t.Run("pinned multiline with bare Overrides allows matching digest-only edit", func(t *testing.T) {
		t.Parallel()
		ov := "Overrides: z-nile/tests/acceptance/f0630/godview.test.mjs (c0778), .trackers/z-nile/issues/done/f0630/check.sh (c0778)"
		dir, env, base, _, harness, facts, colOrig, _, _ := c0782SeedBase(t, "chore", ov, nil)
		gvNew := "// godview narrowed c0778\n"
		c0782WriteFile(t, dir, "z-nile/tests/acceptance/f0630/godview.test.mjs", gvNew, 0o644)
		c0782WriteFile(t, dir, ".trackers/z-nile/issues/done/f0630/check.sh", c0782PinnedCheckSh("f0630", c0782MaskedDigest(gvNew, harness, facts), c0782MaskedDigest(colOrig, harness, facts)), 0o755)
		c0782RunGit(t, dir, env, "add", "-A")
		c0782RunGit(t, dir, env, "commit", "-q", "-m", "narrow f0630")
		tip := c0782RunGit(t, dir, env, "rev-parse", "HEAD")

		if probs := c0782CheckRaft(t, dir, env, base, tip, []string{"c0778"}); len(probs) != 0 {
			t.Fatalf("expected declared pinned digest-only edit on done/f0630/check.sh allowed, got problems: %v", probs)
		}
	})

	t.Run("gotest multiline with backticked bullet Overrides allows matching digest-only edit", func(t *testing.T) {
		t.Parallel()
		ov := "Overrides:\n- `z-nile/tests/acceptance/f0731/scan_test.go` (c0778)\n- `.trackers/z-nile/issues/done/f0731/check.sh` (c0778)"
		dir, env, base, _, _, _, _, _, _ := c0782SeedBase(t, "chore", ov, nil)
		scanNew := "package scan\n// narrowed c0778\n"
		c0782WriteFile(t, dir, "z-nile/tests/acceptance/f0731/scan_test.go", scanNew, 0o644)
		c0782WriteFile(t, dir, ".trackers/z-nile/issues/done/f0731/check.sh", c0782GotestCheckSh("f0731", c0782MaskedDigest(scanNew)), 0o755)
		c0782RunGit(t, dir, env, "add", "-A")
		c0782RunGit(t, dir, env, "commit", "-q", "-m", "narrow f0731")
		tip := c0782RunGit(t, dir, env, "rev-parse", "HEAD")

		if probs := c0782CheckRaft(t, dir, env, base, tip, []string{"c0778"}); len(probs) != 0 {
			t.Fatalf("expected declared gotest digest-only edit on done/f0731/check.sh allowed, got problems: %v", probs)
		}
	})

	t.Run("same with trailing || return 1 allows matching digest-only edit", func(t *testing.T) {
		t.Parallel()
		ov := "Overrides:\n- `z-nile/tests/acceptance/f0588/list.test.mjs` (c0778)\n- `.trackers/z-nile/issues/done/f0588/check.sh` (c0778)"
		dir, env, base, _, harness, facts, _, _, _ := c0782SeedBase(t, "chore", ov, nil)
		listNew := "// list narrowed c0778\n"
		c0782WriteFile(t, dir, "z-nile/tests/acceptance/f0588/list.test.mjs", listNew, 0o644)
		c0782WriteFile(t, dir, ".trackers/z-nile/issues/done/f0588/check.sh", c0782SameCheckSh("f0588", c0782MaskedDigest(listNew, harness, facts)), 0o755)
		c0782RunGit(t, dir, env, "add", "-A")
		c0782RunGit(t, dir, env, "commit", "-q", "-m", "narrow f0588")
		tip := c0782RunGit(t, dir, env, "rev-parse", "HEAD")

		if probs := c0782CheckRaft(t, dir, env, base, tip, []string{"c0778"}); len(probs) != 0 {
			t.Fatalf("expected declared same-with-or-return digest-only edit on done/f0588/check.sh allowed, got problems: %v", probs)
		}
	})
}

func TestC0782AC2(t *testing.T) {
	t.Parallel()

	t.Run("refuses prose-only mention without Overrides entry", func(t *testing.T) {
		t.Parallel()
		ov := "Refreshing `.trackers/z-nile/issues/done/f0630/check.sh` stays green.\nOverrides: `z-nile/tests/acceptance/f0630/godview.test.mjs` (c0778)"
		dir, env, base, _, harness, facts, colOrig, _, _ := c0782SeedBase(t, "chore", ov, nil)
		gvNew := "// narrowed\n"
		c0782WriteFile(t, dir, "z-nile/tests/acceptance/f0630/godview.test.mjs", gvNew, 0o644)
		c0782WriteFile(t, dir, ".trackers/z-nile/issues/done/f0630/check.sh", c0782PinnedCheckSh("f0630", c0782MaskedDigest(gvNew, harness, facts), c0782MaskedDigest(colOrig, harness, facts)), 0o755)
		c0782RunGit(t, dir, env, "add", "-A")
		c0782RunGit(t, dir, env, "commit", "-q", "-m", "prose only")
		tip := c0782RunGit(t, dir, env, "rev-parse", "HEAD")
		c0782RequireRefusal(t, c0782CheckRaft(t, dir, env, base, tip, []string{"c0778"}), "prose-only", "not declared")
	})

	t.Run("refuses feature target even with Overrides declaration", func(t *testing.T) {
		t.Parallel()
		ov := "Overrides: `z-nile/tests/acceptance/f0630/godview.test.mjs` (c0778), `.trackers/z-nile/issues/done/f0630/check.sh` (c0778)"
		dir, env, base, _, harness, facts, colOrig, _, _ := c0782SeedBase(t, "feature", ov, nil)
		gvNew := "// narrowed\n"
		c0782WriteFile(t, dir, "z-nile/tests/acceptance/f0630/godview.test.mjs", gvNew, 0o644)
		c0782WriteFile(t, dir, ".trackers/z-nile/issues/done/f0630/check.sh", c0782PinnedCheckSh("f0630", c0782MaskedDigest(gvNew, harness, facts), c0782MaskedDigest(colOrig, harness, facts)), 0o755)
		c0782RunGit(t, dir, env, "add", "-A")
		c0782RunGit(t, dir, env, "commit", "-q", "-m", "feature target")
		tip := c0782RunGit(t, dir, env, "rev-parse", "HEAD")
		c0782RequireRefusal(t, c0782CheckRaft(t, dir, env, base, tip, []string{"c0778"}), "feature target", "chore", "not declared")
	})

	t.Run("refuses feature self-promoted to chore between base and tip", func(t *testing.T) {
		t.Parallel()
		ov := "Overrides: `z-nile/tests/acceptance/f0630/godview.test.mjs` (c0778), `.trackers/z-nile/issues/done/f0630/check.sh` (c0778)"
		dir, env, base, _, harness, facts, colOrig, _, _ := c0782SeedBase(t, "feature", ov, nil)
		gvNew := "// narrowed\n"
		c0782WriteFile(t, dir, ".trackers/z-nile/issues/active/c0778/c0778.md", "---\nid: c0778\ntype: chore\nslug: n\ntitle: n\nstatus: active\nraft: R0496\n---\n## Problem\n- p\n\n## Regression guard\n"+ov+"\n\n## Test plan\n- t\n", 0o644)
		c0782WriteFile(t, dir, "z-nile/tests/acceptance/f0630/godview.test.mjs", gvNew, 0o644)
		c0782WriteFile(t, dir, ".trackers/z-nile/issues/done/f0630/check.sh", c0782PinnedCheckSh("f0630", c0782MaskedDigest(gvNew, harness, facts), c0782MaskedDigest(colOrig, harness, facts)), 0o755)
		c0782RunGit(t, dir, env, "add", "-A")
		c0782RunGit(t, dir, env, "commit", "-q", "-m", "self promote to chore")
		tip := c0782RunGit(t, dir, env, "rev-parse", "HEAD")
		c0782RequireRefusal(t, c0782CheckRaft(t, dir, env, base, tip, []string{"c0778"}), "feature->chore", "type", "chore")
	})

	t.Run("refuses changed hashed acceptance file omitted from Overrides", func(t *testing.T) {
		t.Parallel()
		ov := "Overrides: `z-nile/tests/acceptance/f0630/godview.test.mjs` (c0778), `.trackers/z-nile/issues/done/f0630/check.sh` (c0778)"
		dir, env, base, _, _, facts, colOrig, _, _ := c0782SeedBase(t, "chore", ov, nil)
		gvNew := "// narrowed\n"
		harnessNew := "// tampered harness\n"
		c0782WriteFile(t, dir, "z-nile/tests/acceptance/f0630/godview.test.mjs", gvNew, 0o644)
		c0782WriteFile(t, dir, "z-nile/tests/acceptance/f0630/page-harness.mjs", harnessNew, 0o644)
		c0782WriteFile(t, dir, ".trackers/z-nile/issues/done/f0630/check.sh", c0782PinnedCheckSh("f0630", c0782MaskedDigest(gvNew, harnessNew, facts), c0782MaskedDigest(colOrig, harnessNew, facts)), 0o755)
		c0782RunGit(t, dir, env, "add", "-A")
		c0782RunGit(t, dir, env, "commit", "-q", "-m", "undeclared harness change")
		tip := c0782RunGit(t, dir, env, "rev-parse", "HEAD")
		c0782RequireRefusal(t, c0782CheckRaft(t, dir, env, base, tip, []string{"c0778"}), "undeclared hashed file", "overrides", "not declared")
	})

	t.Run("refuses Overrides edited between base and tip", func(t *testing.T) {
		t.Parallel()
		ov := "Overrides: `z-nile/tests/acceptance/f0630/godview.test.mjs` (c0778)"
		dir, env, base, _, harness, facts, colOrig, _, _ := c0782SeedBase(t, "chore", ov, nil)
		gvNew := "// narrowed\n"
		c0782WriteFile(t, dir, ".trackers/z-nile/issues/active/c0778/c0778.md", "---\nid: c0778\ntype: chore\nslug: n\ntitle: n\nstatus: active\nraft: R0496\n---\n## Problem\n- p\n\n## Regression guard\nOverrides: `z-nile/tests/acceptance/f0630/godview.test.mjs` (c0778), `.trackers/z-nile/issues/done/f0630/check.sh` (c0778)\n\n## Test plan\n- t\n", 0o644)
		c0782WriteFile(t, dir, "z-nile/tests/acceptance/f0630/godview.test.mjs", gvNew, 0o644)
		c0782WriteFile(t, dir, ".trackers/z-nile/issues/done/f0630/check.sh", c0782PinnedCheckSh("f0630", c0782MaskedDigest(gvNew, harness, facts), c0782MaskedDigest(colOrig, harness, facts)), 0o755)
		c0782RunGit(t, dir, env, "add", "-A")
		c0782RunGit(t, dir, env, "commit", "-q", "-m", "sneak override")
		tip := c0782RunGit(t, dir, env, "rev-parse", "HEAD")
		c0782RequireRefusal(t, c0782CheckRaft(t, dir, env, base, tip, []string{"c0778"}), "Overrides changed", "overrides")
	})

	t.Run("refuses declaring chore outside bindIssues", func(t *testing.T) {
		t.Parallel()
		ov := "Overrides: `z-nile/tests/acceptance/f0630/godview.test.mjs` (c0778), `.trackers/z-nile/issues/done/f0630/check.sh` (c0778)"
		dir, env, base, _, harness, facts, colOrig, _, _ := c0782SeedBase(t, "chore", ov, []string{"c0779"})
		gvNew := "// narrowed\n"
		c0782WriteFile(t, dir, "z-nile/tests/acceptance/f0630/godview.test.mjs", gvNew, 0o644)
		c0782WriteFile(t, dir, ".trackers/z-nile/issues/done/f0630/check.sh", c0782PinnedCheckSh("f0630", c0782MaskedDigest(gvNew, harness, facts), c0782MaskedDigest(colOrig, harness, facts)), 0o755)
		c0782RunGit(t, dir, env, "add", "-A")
		c0782RunGit(t, dir, env, "commit", "-q", "-m", "outside bind")
		tip := c0782RunGit(t, dir, env, "rev-parse", "HEAD")
		c0782RequireRefusal(t, c0782CheckRaft(t, dir, env, base, tip, []string{"c0779"}), "outside bindIssues", "not declared")
	})

	t.Run("refuses isolated active, backlog, active-to-done move, and symlink check.sh edits", func(t *testing.T) {
		t.Parallel()
		ov := strings.Join([]string{
			"Overrides:",
			"- `z-nile/tests/acceptance/f0801/godview.test.mjs` (c0778)",
			"- `.trackers/z-nile/issues/active/f0801/check.sh` (c0778)",
			"- `z-nile/tests/acceptance/c0790/godview.test.mjs` (c0778)",
			"- `.trackers/z-nile/issues/c0790/check.sh` (c0778)",
			"- `z-nile/tests/acceptance/f0800/godview.test.mjs` (c0778)",
			"- `.trackers/z-nile/issues/done/f0800/check.sh` (c0778)",
			"- `.trackers/z-nile/issues/done/f0630/check.sh` (c0778)",
		}, "\n")
		dir, env, _, _, harness, facts, colOrig, _, _ := c0782SeedBase(t, "chore", ov, nil)
		gvOrig := "// orig\n"
		gvNew := "// narrowed\n"
		digG := c0782MaskedDigest(gvOrig, harness, facts)
		digGNew := c0782MaskedDigest(gvNew, harness, facts)
		digC := c0782MaskedDigest(colOrig, harness, facts)

		for _, id := range []string{"f0801", "c0790", "f0800"} {
			c0782WriteFile(t, dir, "z-nile/tests/acceptance/"+id+"/godview.test.mjs", gvOrig, 0o644)
			c0782WriteFile(t, dir, "z-nile/tests/acceptance/"+id+"/page-harness.mjs", harness, 0o644)
			c0782WriteFile(t, dir, "z-nile/tests/acceptance/"+id+"/facts.mjs", facts, 0o644)
			c0782WriteFile(t, dir, "z-nile/tests/acceptance/"+id+"/colours.test.mjs", colOrig, 0o644)
		}
		c0782WriteFile(t, dir, ".trackers/z-nile/issues/active/f0801/check.sh", c0782PinnedCheckSh("f0801", digG, digC), 0o755)
		c0782WriteFile(t, dir, ".trackers/z-nile/issues/c0790/check.sh", c0782PinnedCheckSh("c0790", digG, digC), 0o755)
		c0782WriteFile(t, dir, ".trackers/z-nile/issues/active/f0800/check.sh", c0782PinnedCheckSh("f0800", digG, digC), 0o755)
		c0782RunGit(t, dir, env, "add", "-A")
		c0782RunGit(t, dir, env, "commit", "-q", "-m", "extra isolated check.sh files")
		b := c0782RunGit(t, dir, env, "rev-parse", "HEAD")

		// Non-target active edit (isolated so targetSet cannot mask !ch.InDone).
		c0782WriteFile(t, dir, "z-nile/tests/acceptance/f0801/godview.test.mjs", gvNew, 0o644)
		c0782WriteFile(t, dir, ".trackers/z-nile/issues/active/f0801/check.sh", c0782PinnedCheckSh("f0801", digGNew, digC), 0o755)
		c0782RunGit(t, dir, env, "add", "-A")
		c0782RunGit(t, dir, env, "commit", "-q", "-m", "active edit")
		c0782RequireRefusal(t, c0782CheckRaft(t, dir, env, b, c0782RunGit(t, dir, env, "rev-parse", "HEAD"), []string{"c0778"}), "active", "may not be edited during execution")

		// Backlog edit (isolated).
		c0782RunGit(t, dir, env, "reset", "-q", "--hard", b)
		c0782WriteFile(t, dir, "z-nile/tests/acceptance/c0790/godview.test.mjs", gvNew, 0o644)
		c0782WriteFile(t, dir, ".trackers/z-nile/issues/c0790/check.sh", c0782PinnedCheckSh("c0790", digGNew, digC), 0o755)
		c0782RunGit(t, dir, env, "add", "-A")
		c0782RunGit(t, dir, env, "commit", "-q", "-m", "backlog edit")
		c0782RequireRefusal(t, c0782CheckRaft(t, dir, env, b, c0782RunGit(t, dir, env, "rev-parse", "HEAD"), []string{"c0778"}), "backlog", "may not be edited during execution")

		// Active -> done move + edit in one diff (isolated: f0800 check.sh and godview.test.mjs are both declared).
		c0782RunGit(t, dir, env, "reset", "-q", "--hard", b)
		if err := os.Remove(filepath.Join(dir, ".trackers/z-nile/issues/active/f0800/check.sh")); err != nil {
			t.Fatal(err)
		}
		c0782WriteFile(t, dir, "z-nile/tests/acceptance/f0800/godview.test.mjs", gvNew, 0o644)
		c0782WriteFile(t, dir, ".trackers/z-nile/issues/done/f0800/check.sh", c0782PinnedCheckSh("f0800", digGNew, digC), 0o755)
		c0782RunGit(t, dir, env, "add", "-A")
		c0782RunGit(t, dir, env, "commit", "-q", "-m", "move edit")
		c0782RequireRefusal(t, c0782CheckRaft(t, dir, env, b, c0782RunGit(t, dir, env, "rev-parse", "HEAD"), []string{"c0778"}), "active->done move", "may not be edited during execution")

		// Symlink swap on done/f0630/check.sh.
		c0782RunGit(t, dir, env, "reset", "-q", "--hard", b)
		p := filepath.Join(dir, ".trackers/z-nile/issues/done/f0630/check.sh")
		if err := os.Remove(p); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("/dev/null", p); err != nil {
			t.Fatal(err)
		}
		c0782RunGit(t, dir, env, "add", "-A")
		c0782RunGit(t, dir, env, "commit", "-q", "-m", "symlink swap")
		c0782RequireRefusal(t, c0782CheckRaft(t, dir, env, b, c0782RunGit(t, dir, env, "rev-parse", "HEAD"), []string{"c0778"}), "symlink", "non-regular", "mode")
	})
}

func TestC0782AC3(t *testing.T) {
	t.Parallel()
	ov := "Overrides: `z-nile/tests/acceptance/f0630/godview.test.mjs` (c0778), `.trackers/z-nile/issues/done/f0630/check.sh` (c0778)"

	t.Run("refuses non-digest line edit naming digest rule", func(t *testing.T) {
		t.Parallel()
		dir, env, base, _, harness, facts, colOrig, _, _ := c0782SeedBase(t, "chore", ov, nil)
		gvNew := "// narrowed\n"
		c0782WriteFile(t, dir, "z-nile/tests/acceptance/f0630/godview.test.mjs", gvNew, 0o644)
		body := c0782PinnedCheckSh("f0630", c0782MaskedDigest(gvNew, harness, facts), c0782MaskedDigest(colOrig, harness, facts)) + "# extra comment\n"
		c0782WriteFile(t, dir, ".trackers/z-nile/issues/done/f0630/check.sh", body, 0o755)
		c0782RunGit(t, dir, env, "add", "-A")
		c0782RunGit(t, dir, env, "commit", "-q", "-m", "non-digest line")
		c0782RequireRefusal(t, c0782CheckRaft(t, dir, env, base, c0782RunGit(t, dir, env, "rev-parse", "HEAD"), []string{"c0778"}), "non-digest", "digest")
	})

	t.Run("refuses mismatched digest hex", func(t *testing.T) {
		t.Parallel()
		dir, env, base, _, harness, facts, colOrig, _, _ := c0782SeedBase(t, "chore", ov, nil)
		gvNew := "// narrowed\n"
		c0782WriteFile(t, dir, "z-nile/tests/acceptance/f0630/godview.test.mjs", gvNew, 0o644)
		badHex := strings.Repeat("a", 64)
		c0782WriteFile(t, dir, ".trackers/z-nile/issues/done/f0630/check.sh", c0782PinnedCheckSh("f0630", badHex, c0782MaskedDigest(colOrig, harness, facts)), 0o755)
		c0782RunGit(t, dir, env, "add", "-A")
		c0782RunGit(t, dir, env, "commit", "-q", "-m", "bad hex")
		c0782RequireRefusal(t, c0782CheckRaft(t, dir, env, base, c0782RunGit(t, dir, env, "rev-parse", "HEAD"), []string{"c0778"}), "mismatch", "mismatch")
	})

	t.Run("refuses updating valid matching digest when none of its hashed files changed", func(t *testing.T) {
		t.Parallel()
		dir, env, _, gvOrig, harness, facts, colOrig, _, _ := c0782SeedBase(t, "chore", ov, nil)
		// Seed a stale C= at base so updating C= to the true matching digest passes R8 and isolates R7.
		c0782WriteFile(t, dir, ".trackers/z-nile/issues/done/f0630/check.sh", c0782PinnedCheckSh("f0630", c0782MaskedDigest(gvOrig, harness, facts), strings.Repeat("b", 64)), 0o755)
		c0782RunGit(t, dir, env, "add", "-A")
		c0782RunGit(t, dir, env, "commit", "-q", "-m", "stale C digest at base")
		staleBase := c0782RunGit(t, dir, env, "rev-parse", "HEAD")

		gvNew := "// narrowed\n"
		c0782WriteFile(t, dir, "z-nile/tests/acceptance/f0630/godview.test.mjs", gvNew, 0o644)
		c0782WriteFile(t, dir, ".trackers/z-nile/issues/done/f0630/check.sh", c0782PinnedCheckSh("f0630", c0782MaskedDigest(gvNew, harness, facts), c0782MaskedDigest(colOrig, harness, facts)), 0o755)
		c0782RunGit(t, dir, env, "add", "-A")
		c0782RunGit(t, dir, env, "commit", "-q", "-m", "update C even though its files did not change")
		c0782RequireRefusal(t, c0782CheckRaft(t, dir, env, staleBase, c0782RunGit(t, dir, env, "rev-parse", "HEAD"), []string{"c0778"}), "unchanged C target", "unchanged", "none of")
	})

	t.Run("refuses renamed digest variable", func(t *testing.T) {
		t.Parallel()
		dir, env, base, _, harness, facts, colOrig, _, _ := c0782SeedBase(t, "chore", ov, nil)
		gvNew := "// narrowed\n"
		digG := c0782MaskedDigest(gvNew, harness, facts)
		digC := c0782MaskedDigest(colOrig, harness, facts)
		body := strings.Replace(c0782PinnedCheckSh("f0630", digG, digC), "G="+digG, "H="+digG, 1)
		c0782WriteFile(t, dir, "z-nile/tests/acceptance/f0630/godview.test.mjs", gvNew, 0o644)
		c0782WriteFile(t, dir, ".trackers/z-nile/issues/done/f0630/check.sh", body, 0o755)
		c0782RunGit(t, dir, env, "add", "-A")
		c0782RunGit(t, dir, env, "commit", "-q", "-m", "rename var")
		c0782RequireRefusal(t, c0782CheckRaft(t, dir, env, base, c0782RunGit(t, dir, env, "rev-parse", "HEAD"), []string{"c0778"}), "renamed var", "digest")
	})
}
