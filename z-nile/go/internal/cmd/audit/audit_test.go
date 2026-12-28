package audit

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"znile/internal/cmd/query"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func makeMinimalTree(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "z-nile/projects.toml"), `[[project]]
name = "z-nile"
root = ".trackers/z-nile"
`)
	writeFile(t, filepath.Join(dir, ".trackers/next"), "issue 100 clear-sky\nraft 100 clear-sky\n")
	writeFile(t, filepath.Join(dir, ".trackers/z-nile/issues/c0010/c0010.md"), `---
id: c0010
type: chore
slug: ok-item
status: new
---
# ok
`)
	return dir
}

func TestAuditCleanAndBroken(t *testing.T) {
	t.Parallel()
	dir := makeMinimalTree(t)
	var out, errBuf bytes.Buffer
	code := Run(context.Background(), nil, nil, query.Options{
		Dir:    dir,
		Stdout: &out,
		Stderr: &errBuf,
	})
	if code != 0 {
		t.Fatalf("clean audit exit %d, stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}
	if strings.TrimSpace(out.String()) != "audit: 0 errors, 0 warnings" {
		t.Fatalf("unexpected stdout: %q", out.String())
	}

	// Break c0010 by removing slug and adding unhonoured shipped: no.
	writeFile(t, filepath.Join(dir, ".trackers/z-nile/issues/c0010/c0010.md"), `---
id: c0010
type: defect
status: new
shipped: no
fixes: [c9999]
---
# broken
`)
	out.Reset()
	errBuf.Reset()
	code = Run(context.Background(), nil, nil, query.Options{
		Dir:    dir,
		Env:    []string{"ZN_ABSOLUTE_PATHS=1", "PATH=" + os.Getenv("PATH")},
		Stdout: &out,
		Stderr: &errBuf,
	})
	if code != 1 {
		t.Fatalf("broken audit exit %d, want 1; stdout=%q", code, out.String())
	}
	got := out.String()
	for _, want := range []string{"no-slug", "unhonoured-shipped", "unknown-fixes", dir + "/.trackers/z-nile/issues/c0010:"} {
		if !strings.Contains(got, want) {
			t.Fatalf("expected %q in stdout:\n%s", want, got)
		}
	}
}

func TestProvenanceAndReworkRules(t *testing.T) {
	t.Parallel()
	good := "# Provenance: c0010\n\n| when | event | actor | detail |\n|---|---|---|---|\n| 2026-01-01 00:00 | approved | human:phil | design=0123456789ab |\n"
	if probs := ProvenanceProblems(".trackers/z-nile/issues/c0010/provenance.md", good); len(probs) != 0 {
		t.Fatalf("expected no provenance problems, got %v", probs)
	}
	badHeader := "# Provenance: c0011\n\n| when | event | actor | detail |\n|---|---|---|---|\n"
	if probs := ProvenanceProblems(".trackers/z-nile/issues/c0010/provenance.md", badHeader); len(probs) != 1 {
		t.Fatalf("expected header mismatch, got %v", probs)
	}

	fm := map[string]string{"shipped": "no"}
	fenced := "```\nRuled (user, 2026-01-01), shipped: no: \"never shipped\"\n```\n"
	if IsRuled(fm, fenced) {
		t.Fatalf("fenced Ruled line must not be honoured")
	}
	real := "- Ruled (user, 2026-01-01), shipped: no: \"never shipped\"\n"
	if !IsRuled(fm, real) {
		t.Fatalf("valid Ruled line must be honoured")
	}
}

func TestAuditProvenanceDiagnosticUsesRelativeDisplayPath(t *testing.T) {
	t.Parallel()
	dir := makeMinimalTree(t)
	writeFile(t, filepath.Join(dir, ".trackers/z-nile/issues/c0010/provenance.md"), "# Provenance: c9999\nnot-empty\n")
	var out, errBuf bytes.Buffer
	code := Run(context.Background(), nil, nil, query.Options{
		Dir:    dir,
		Stdout: &out,
		Stderr: &errBuf,
	})
	if code != 1 {
		t.Fatalf("expected exit 1 for malformed provenance.md, got %d (stdout=%q stderr=%q)", code, out.String(), errBuf.String())
	}
	want := "error provenance .trackers/z-nile/issues/c0010: ./.trackers/z-nile/issues/c0010/provenance.md: line 2 is not empty"
	if !strings.Contains(out.String(), want) {
		t.Fatalf("missing %q in stdout:\n%s", want, out.String())
	}
	if strings.Contains(out.String(), dir) {
		t.Fatalf("provenance diagnostic leaked absolute checkout dir %q:\n%s", dir, out.String())
	}
}

func auditGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.invalid",
		"GIT_CONFIG_NOSYSTEM=1", "HOME="+dir,
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func auditInitRepo(t *testing.T, files map[string]string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	auditGit(t, dir, "init", "-q", "-b", "main")
	for rel, content := range files {
		writeFile(t, filepath.Join(dir, filepath.FromSlash(rel)), content)
	}
	auditGit(t, dir, "add", "-A")
	auditGit(t, dir, "commit", "-q", "-m", "seed")
	return dir, auditGit(t, dir, "rev-parse", "HEAD")
}

func auditRealGit(t *testing.T) string {
	t.Helper()
	if g := os.Getenv("ZN_REAL_GIT"); g != "" {
		return g
	}
	g, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("LookPath(git): %v", err)
	}
	return g
}

func TestOpenTreeEmptyPathspecAndInvalidRevs(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	realGit := auditRealGit(t)
	dir, head := auditInitRepo(t, map[string]string{
		"z-nile/projects.toml": "retired = []\n",
		".trackers/next":       "issue 100 clear-sky\nraft 100 clear-sky\n",
		"README.md":            "repo file\n",
	})
	spyDir := t.TempDir()
	lsLog := filepath.Join(spyDir, "ls-tree.log")
	spy := "#!/usr/bin/env bash\nif [[ \"$1\" == \"ls-tree\" ]]; then\n  printf '%s\\n' \"$*\" >> \"" + lsLog + "\"\nfi\nexec \"" + realGit + "\" \"$@\"\n"
	writeFile(t, filepath.Join(spyDir, "git"), spy)
	if err := os.Chmod(filepath.Join(spyDir, "git"), 0o755); err != nil {
		t.Fatal(err)
	}
	env := []string{
		"PATH=" + spyDir + string(os.PathListSeparator) + filepath.Dir(realGit) + string(os.PathListSeparator) + os.Getenv("PATH"),
		"HOME=" + t.TempDir(),
		"GIT_CONFIG_NOSYSTEM=1",
	}

	tr, err := OpenTree(ctx, dir, env, head, NewTreeCache())
	if err != nil {
		t.Fatalf("OpenTree(empty roots): %v", err)
	}
	if got := tr.RunAudit(); !reflect.DeepEqual(got, RunAudit(ctx, dir, env)) {
		t.Fatalf("RunAudit mismatch: got=%+v want=%+v", got, RunAudit(ctx, dir, env))
	}
	rawLog, _ := os.ReadFile(lsLog)
	for _, line := range strings.Split(string(rawLog), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasSuffix(line, "--") {
			t.Fatalf("OpenTree ran ls-tree with empty pathspec: %q", line)
		}
	}

	blobOID := auditGit(t, dir, "rev-parse", head+":.trackers/next")
	for _, bad := range []string{"", "-h", "--all", strings.Repeat("d", 40), blobOID} {
		t.Run("reject_"+bad, func(t *testing.T) {
			t.Parallel()
			if _, err := OpenTree(ctx, dir, env, bad, nil); err == nil {
				t.Fatalf("expected OpenTree to reject %q", bad)
			}
		})
	}
}

func TestParseLSTreeZStrictValidation(t *testing.T) {
	t.Parallel()
	oid := strings.Repeat("a", 40)
	upperOID := strings.ToUpper(oid)

	got, err := parseLSTreeZ("")
	if err != nil || len(got) != 0 {
		t.Fatalf("empty: got=%v err=%v", got, err)
	}

	valid := "100644 blob " + upperOID + "\t.trackers/z-nile/issues/c0010/notes \"a b\".md\x00" +
		"120000 blob " + oid + "\t.trackers/z-nile/link\x00" +
		"040000 tree " + oid + "\t.trackers/z-nile/issues\x00"
	got, err = parseLSTreeZ(valid)
	if err != nil {
		t.Fatalf("valid: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("len=%d, want 3", len(got))
	}
	if got[0].mode != "100644" || got[0].typ != "blob" || got[0].oid != oid || got[0].path != ".trackers/z-nile/issues/c0010/notes \"a b\".md" {
		t.Fatalf("unexpected record[0]: %#v", got[0])
	}
	if got[1].mode != "120000" || got[1].typ != "blob" || got[1].path != ".trackers/z-nile/link" {
		t.Fatalf("unexpected record[1]: %#v", got[1])
	}
	if got[2].mode != "040000" || got[2].typ != "tree" || got[2].path != ".trackers/z-nile/issues" {
		t.Fatalf("unexpected record[2]: %#v", got[2])
	}

	bads := []struct {
		name string
		raw  string
	}{
		{"missing trailing nul", "100644 blob " + oid + "\ta.md"},
		{"missing tab", "100644 blob " + oid + " a.md\x00"},
		{"two header fields", "100644 " + oid + "\ta.md\x00"},
		{"four header fields", "100644 blob extra " + oid + "\ta.md\x00"},
		{"double space in header", "100644  blob " + oid + "\ta.md\x00"},
		{"empty path", "100644 blob " + oid + "\t\x00"},
		{"empty mode", " blob " + oid + "\ta.md\x00"},
		{"non-hex oid", "100644 blob " + strings.Repeat("z", 40) + "\ta.md\x00"},
		{"short oid", "100644 blob abcdef\ta.md\x00"},
	}
	for _, tc := range bads {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, err := parseLSTreeZ(tc.raw); err == nil {
				t.Fatalf("parseLSTreeZ(%q) succeeded, want error", tc.raw)
			}
		})
	}
}

func TestOpenTreeSymlinkAndSubdirAndCache(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	realGit := auditRealGit(t)
	dir, _ := auditInitRepo(t, map[string]string{
		"z-nile/projects.toml":                                 "retired = [\"tracker\"]\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n",
		".trackers/next":                                       "issue 100 clear-sky\nraft 100 clear-sky\n",
		".trackers/z-nile/issues/c0010/c0010.md":               "---\nid: c0010\ntype: chore\nslug: ok\nstatus: new\n---\n",
		"tracker/stale.txt":                                    "stale\n",
		"z-nile/tests/acceptance/c0010/a.spec":                 "--!strict\n",
		".trackers/z-nile/issues/done/c0010/c0010.md":          "---\nid: c0010\ntype: chore\nslug: dup\nstatus: done\n---\n",
		".trackers/z-nile/issues/done/c0010/acceptance/a.spec": "--!strict\n",
	})
	for _, sl := range []struct {
		rel    string
		target string
	}{
		{".trackers/z-nile/issues/c0011/c0011.md", "missing.md"},
		{".trackers/z-nile/issues/c0012/c0012.md", "../c0010/c0010.md"},
	} {
		full := filepath.Join(dir, filepath.FromSlash(sl.rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(sl.target, full); err != nil {
			t.Fatal(err)
		}
	}
	auditGit(t, dir, "add", "-A")
	auditGit(t, dir, "commit", "-q", "-m", "add symlinks")
	head := auditGit(t, dir, "rev-parse", "HEAD")

	env := []string{
		"PATH=" + filepath.Dir(realGit) + string(os.PathListSeparator) + os.Getenv("PATH"),
		"HOME=" + t.TempDir(),
		"GIT_CONFIG_NOSYSTEM=1",
	}
	cache := NewTreeCache()
	tr, err := OpenTree(ctx, filepath.Join(dir, "z-nile"), env, head, cache)
	if err != nil {
		t.Fatalf("OpenTree(subdir): %v", err)
	}
	got := tr.RunAudit()
	diskGot := RunAudit(ctx, dir, env)
	for _, code := range []string{"old-root", "spec-not-promoted", "duplicate"} {
		if !slices.ContainsFunc(got, func(p Problem) bool { return p.Code == code }) {
			t.Fatalf("expected %q in %+v", code, got)
		}
	}
	for _, sym := range []struct {
		doc      string
		itemPath string
	}{
		{".trackers/z-nile/issues/c0011/c0011.md", ".trackers/z-nile/issues/c0011"},
		{".trackers/z-nile/issues/c0012/c0012.md", ".trackers/z-nile/issues/c0012"},
	} {
		if _, ok := tr.ReadFile(sym.doc); ok {
			t.Fatalf("expected symlink ReadFile(%s) to return false", sym.doc)
		}
		if tr.src.isFile(sym.doc) {
			t.Fatalf("expected symlink isFile(%s) to return false", sym.doc)
		}
		if !slices.ContainsFunc(got, func(p Problem) bool { return p.Code == "no-document" && p.Path == sym.itemPath }) {
			t.Fatalf("expected no-document for symlink %s in %+v", sym.itemPath, got)
		}
	}
	// Dangling symlink c0011 matches disk RunAudit (no-document).
	if !slices.ContainsFunc(diskGot, func(p Problem) bool { return p.Code == "no-document" && p.Path == ".trackers/z-nile/issues/c0011" }) {
		t.Fatalf("expected disk RunAudit no-document for dangling symlink c0011 in %+v", diskGot)
	}
	if _, ok := tr.ReadFile("z-nile/projects.toml"); !ok {
		t.Fatal("expected ReadFile(z-nile/projects.toml) to succeed")
	}
	if _, ok := tr.ReadFile(".trackers/z-nile/issues/c0010/c0010.md"); !ok {
		t.Fatal("expected ReadFile(c0010.md) to succeed")
	}
	if _, ok := tr.ReadFile("tracker/stale.txt"); ok {
		t.Fatal("expected non-audited file ReadFile(tracker/stale.txt) to return false")
	}

	// Second OpenTree with a shared cache re-reads zero blobs when unchanged.
	spyDir := t.TempDir()
	batchLog := filepath.Join(spyDir, "batch.log")
	spy := "#!/usr/bin/env bash\nif [[ \"$1\" == \"cat-file\" && \"$2\" == \"--batch\" ]]; then\n  tee -a \"" + batchLog + "\" | exec \"" + realGit + "\" \"$@\"\nfi\nexec \"" + realGit + "\" \"$@\"\n"
	writeFile(t, filepath.Join(spyDir, "git"), spy)
	if err := os.Chmod(filepath.Join(spyDir, "git"), 0o755); err != nil {
		t.Fatal(err)
	}
	spyEnv := []string{
		"PATH=" + spyDir + string(os.PathListSeparator) + filepath.Dir(realGit) + string(os.PathListSeparator) + os.Getenv("PATH"),
		"HOME=" + t.TempDir(),
		"GIT_CONFIG_NOSYSTEM=1",
	}
	if _, err := OpenTree(ctx, dir, spyEnv, head, cache); err != nil {
		t.Fatalf("OpenTree(cached): %v", err)
	}
	if raw, _ := os.ReadFile(batchLog); strings.TrimSpace(string(raw)) != "" {
		t.Fatalf("expected zero cat-file --batch requests on warm cache, got %q", string(raw))
	}
}

func TestAuditValidAndBadOutcomes(t *testing.T) {
	t.Parallel()
	dir := makeMinimalTree(t)
	writeFile(t, filepath.Join(dir, ".trackers/z-nile/outcomes.md"), "# Outcomes\n\n| merged | merged_at | filed_at | kind | ref | risk | approval | findings | flagged | summary |\n|---|---|---|---|---|---|---|---|---|---|\n")
	for _, p := range RunAudit(context.Background(), dir, nil) {
		if p.Code == "bad-outcomes" {
			t.Fatalf("empty valid outcomes.md raised %+v", p)
		}
	}
	writeFile(t, filepath.Join(dir, ".trackers/z-nile/outcomes.md"), "# Outcomes\nbad\n")
	var found bool
	for _, p := range RunAudit(context.Background(), dir, nil) {
		if p.Level == "error" && p.Code == "bad-outcomes" && p.Path == ".trackers/z-nile/outcomes.md" {
			found = true
		}
	}
	if !found {
		t.Fatal("expected bad-outcomes error for malformed outcomes.md")
	}
}

func TestAuditSlugDuplicate(t *testing.T) {
	t.Parallel()
	dir := makeMinimalTree(t)
	// Same slug across two distinct issues (different states/folders).
	writeFile(t, filepath.Join(dir, ".trackers/z-nile/issues/done/c0011/c0011.md"), "---\nid: c0011\ntype: chore\nslug: ok-item\nstatus: done-a-b-c\n---\n# dup\n")
	// Same slug across two distinct rafts (including retired).
	writeFile(t, filepath.Join(dir, ".trackers/z-nile/rafts/R0010/R0010.md"), "---\nid: R0010\ntype: chore\nslug: raft-dup\nstatus: new-a-b-c\n---\n# r10\n")
	writeFile(t, filepath.Join(dir, ".trackers/z-nile/rafts/retired/R0011/R0011.md"), "---\nid: R0011\ntype: chore\nslug: raft-dup\nretired: R0010\nstatus: retired\n---\n# r11\n")
	// Cross-kind share is allowed.
	writeFile(t, filepath.Join(dir, ".trackers/z-nile/issues/c0020/c0020.md"), "---\nid: c0020\ntype: chore\nslug: cross-kind\nstatus: new-a-b-c\n---\n# c20\n")
	writeFile(t, filepath.Join(dir, ".trackers/z-nile/rafts/R0020/R0020.md"), "---\nid: R0020\ntype: chore\nslug: cross-kind\nstatus: new-a-b-c\n---\n# r20\n")
	// Same ID copied into done/ is duplicate, NOT slug-duplicate.
	writeFile(t, filepath.Join(dir, ".trackers/z-nile/issues/c0030/c0030.md"), "---\nid: c0030\ntype: chore\nslug: same-id\nstatus: new-a-b-c\n---\n# c30\n")
	writeFile(t, filepath.Join(dir, ".trackers/z-nile/issues/done/c0030/c0030.md"), "---\nid: c0030\ntype: chore\nslug: same-id\nstatus: done-a-b-c\n---\n# c30\n")
	// Stray file inside an item folder must be ignored.
	writeFile(t, filepath.Join(dir, ".trackers/z-nile/issues/c0030/extra.md"), "---\nid: c0099\ntype: chore\nslug: ok-item\nstatus: new-a-b-c\n---\n# stray\n")

	probs := RunAudit(context.Background(), dir, nil)
	var slugProbs []Problem
	for _, p := range probs {
		if p.Code == "slug-duplicate" {
			slugProbs = append(slugProbs, p)
		}
	}
	if len(slugProbs) != 2 {
		t.Fatalf("got %d slug-duplicate problems (%+v), want 2", len(slugProbs), slugProbs)
	}
	var gotIssue, gotRaft bool
	for _, p := range slugProbs {
		if p.Level != "error" {
			t.Errorf("slug-duplicate level = %q, want error", p.Level)
		}
		if strings.Contains(p.Message, "issue ok-item: c0010, c0011") && strings.Contains(p.Message, "branch and worktree names need not follow") {
			gotIssue = true
		}
		if strings.Contains(p.Message, "raft raft-dup: R0010, R0011") && strings.Contains(p.Message, "one cut before layer branches") {
			gotRaft = true
		}
	}
	if !gotIssue || !gotRaft {
		t.Fatalf("missing expected issue/raft slug-duplicate messages: %+v", slugProbs)
	}
}

func TestAuditIssueAssignees(t *testing.T) {
	t.Parallel()
	dir := makeMinimalTree(t)
	writeFile(t, filepath.Join(dir, ".trackers/z-nile/issues/c0010/c0010.md"), "---\nid: c0010\ntype: chore\nslug: ok-item\nassignees: [alice, \"bob\"]\nstatus: new\n---\n# ok\n")
	writeFile(t, filepath.Join(dir, ".trackers/z-nile/issues/c0011/c0011.md"), "---\nid: c0011\ntype: chore\nslug: bad-item\nassignees: [alice, alice]\nstatus: new\n---\n# bad\n")
	probs := RunAudit(context.Background(), dir, nil)
	var found []Problem
	for _, p := range probs {
		if p.Code == "assignees" {
			found = append(found, p)
		}
	}
	if len(found) != 1 || !strings.Contains(found[0].Message, "c0011") || !strings.Contains(found[0].Message, "duplicate") {
		t.Fatalf("assignees problems = %+v, want 1 error for c0011 duplicate", found)
	}
}
