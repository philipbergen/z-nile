// d0696 AC1: audit.NewTreeCache and audit.OpenTree read a git commit or raw tree object directly in memory with zero
// working-tree writes, match disk RunAudit and Membership on clean and broken trees (including legacy counters,
// retired roots, spec-not-promoted, misplaced-spec, root project ".", invalid provenance, and missing/malformed
// projects.toml), return audited file bytes from ReadFile, fail closed on an unreadable revision, and reuse cached blob
// OIDs across revisions. SEQUESTERED: check.sh runs it in a throwaway copy of z-nile/go under internal/cmd/audit.
package audit

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func d0696Git(t *testing.T, dir string, args ...string) string {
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

func d0696InitRepo(t *testing.T, files map[string]string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	d0696Git(t, dir, "init", "-q", "-b", "main")
	for rel, content := range files {
		abs := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", rel, err)
		}
		if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}
	d0696Git(t, dir, "add", "-A")
	d0696Git(t, dir, "commit", "-q", "-m", "seed")
	return dir, d0696Git(t, dir, "rev-parse", "HEAD")
}

func d0696Commit(t *testing.T, dir string, updates map[string]string, deletes ...string) string {
	t.Helper()
	for rel, content := range updates {
		abs := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", rel, err)
		}
		if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}
	for _, rel := range deletes {
		if err := os.RemoveAll(filepath.Join(dir, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("rm %s: %v", rel, err)
		}
	}
	d0696Git(t, dir, "add", "-A")
	d0696Git(t, dir, "commit", "-q", "--allow-empty", "-m", "update")
	return d0696Git(t, dir, "rev-parse", "HEAD")
}

func d0696RealGit(t *testing.T) string {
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

func d0696Env(t *testing.T, extraPATH string) []string {
	t.Helper()
	pathVal := filepath.Dir(d0696RealGit(t)) + string(os.PathListSeparator) + os.Getenv("PATH")
	if extraPATH != "" {
		pathVal = extraPATH + string(os.PathListSeparator) + pathVal
	}
	return []string{
		"PATH=" + pathVal,
		"HOME=" + t.TempDir(),
		"GIT_CONFIG_NOSYSTEM=1",
	}
}

func d0696BaseFiles() map[string]string {
	return map[string]string{
		"z-nile/projects.toml": `retired = ["tracker"]

[[project]]
name = "z-nile"
root = ".trackers/z-nile"

[[project]]
name = "demo"
root = ".trackers/demo"
`,
		".trackers/next": "issue 100 clear-sky\nraft 100 clear-sky\n",
		".trackers/z-nile/issues/c0010/c0010.md": `---
id: c0010
type: chore
slug: ok-item
raft: R0010
status: new
---
# ok
`,
		".trackers/z-nile/rafts/R0010/R0010.md": `---
id: R0010
type: chore
slug: ok-raft
issues: [c0010]
status: prepared-amber-sunny-heron
---
# ok raft
`,
		".trackers/demo/issues/f0011/f0011.md": `---
id: f0011
type: feature
slug: demo-item
status: new
---
# demo
`,
	}
}

func TestD0696AC1_OpenTreeParityAndMembership(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	files := d0696BaseFiles()
	dir, head := d0696InitRepo(t, files)
	env := d0696Env(t, "")
	cache := NewTreeCache()

	// Clean commit and raw tree OID both match disk RunAudit and Membership.
	treeOID := d0696Git(t, dir, "rev-parse", head+"^{tree}")
	diskClean := RunAudit(ctx, dir, env)
	for _, rev := range []string{head, treeOID} {
		tr, err := OpenTree(ctx, dir, env, rev, cache)
		if err != nil {
			t.Fatalf("OpenTree(%s): %v", rev, err)
		}
		got := tr.RunAudit()
		if !reflect.DeepEqual(got, diskClean) {
			t.Fatalf("rev %s RunAudit mismatch:\n got=%+v\nwant=%+v", rev, got, diskClean)
		}
		mem, err := tr.Membership([]string{"R0010"})
		if err != nil {
			t.Fatalf("rev %s Membership: %v", rev, err)
		}
		if len(mem) != 0 {
			t.Fatalf("rev %s unexpected Membership problems: %v", rev, mem)
		}
		raw, ok := tr.ReadFile(".trackers/z-nile/issues/c0010/c0010.md")
		if !ok || !strings.Contains(string(raw), "slug: ok-item") {
			t.Fatalf("rev %s ReadFile(c0010.md) ok=%v raw=%q", rev, ok, string(raw))
		}
	}

	// Broken commit exercising: no-slug, unhonoured-shipped, unknown-fixes, duplicate, invalid provenance,
	// missing counter, old-root, spec-not-promoted, misplaced-spec, and membership disagreement.
	brokenHead := d0696Commit(t, dir, map[string]string{
		".trackers/z-nile/issues/c0010/c0010.md": `---
id: c0010
type: defect
raft: R0010
status: new
shipped: no
fixes: [c9999]
---
# broken
`,
		".trackers/z-nile/issues/active/c0010/c0010.md": `---
id: c0010
type: defect
slug: dup-item
status: active
shipped: no
fixes: [c9999]
---
# dup
`,
		".trackers/z-nile/issues/c0010/provenance.md": "# Provenance: c9999\nbad-line\n",
		".trackers/z-nile/issues/done/c0012/c0012.md": `---
id: c0012
type: chore
slug: done-unpromoted
status: done
---
# done
`,
		".trackers/z-nile/issues/done/c0012/acceptance/x.spec.luau": "--!strict\n",
		"z-nile/tests/acceptance/c0012/x.spec.luau":                 "--!strict\n",
		"demo/tests/acceptance/c0012/x.spec.luau":                   "--!strict\n",
		"tracker/stale.txt": "stale\n",
		".trackers/z-nile/rafts/R0010/R0010.md": `---
id: R0010
type: chore
slug: ok-raft
issues: [c0010, f0011]
status: prepared-amber-sunny-heron
---
# mismatch raft
`,
	}, ".trackers/next")

	diskBroken := RunAudit(ctx, dir, env)
	tr, err := OpenTree(ctx, dir, env, brokenHead, cache)
	if err != nil {
		t.Fatalf("OpenTree(brokenHead): %v", err)
	}
	gotBroken := tr.RunAudit()
	if !reflect.DeepEqual(gotBroken, diskBroken) {
		t.Fatalf("broken RunAudit mismatch:\n got=%+v\nwant=%+v", gotBroken, diskBroken)
	}
	for _, wantCode := range []string{"no-slug", "unhonoured-shipped", "unknown-fixes", "duplicate", "provenance", "next-missing", "old-root", "spec-not-promoted", "misplaced-spec"} {
		if !slices.ContainsFunc(gotBroken, func(p Problem) bool { return p.Code == wantCode }) {
			t.Fatalf("expected code %q in %+v", wantCode, gotBroken)
		}
	}
	if !slices.ContainsFunc(gotBroken, func(p Problem) bool {
		return p.Code == "spec-not-promoted" && strings.Contains(p.Message, "both in")
	}) {
		t.Fatalf("expected dual-location spec-not-promoted message in %+v", gotBroken)
	}
	// Legacy counter alongside .trackers/next triggers old-counter.
	legacyHead := d0696Commit(t, dir, map[string]string{
		".trackers/next": "issue 100 clear-sky\nraft 100 clear-sky\n",
		"z-nile/next":    "issue 100 clear-sky\nraft 100 clear-sky\n",
	})
	diskLegacy := RunAudit(ctx, dir, env)
	trLegacy, err := OpenTree(ctx, dir, env, legacyHead, cache)
	if err != nil {
		t.Fatalf("OpenTree(legacyHead): %v", err)
	}
	gotLegacy := trLegacy.RunAudit()
	if !reflect.DeepEqual(gotLegacy, diskLegacy) {
		t.Fatalf("legacy counter RunAudit mismatch:\n got=%+v\nwant=%+v", gotLegacy, diskLegacy)
	}
	if !slices.ContainsFunc(gotLegacy, func(p Problem) bool { return p.Code == "old-counter" }) {
		t.Fatalf("expected old-counter in %+v", gotLegacy)
	}
	// OpenTree called from a subdirectory still resolves full-tree paths.
	subDir := filepath.Join(dir, "z-nile")
	trSub, err := OpenTree(ctx, subDir, env, legacyHead, nil)
	if err != nil {
		t.Fatalf("OpenTree(subdir): %v", err)
	}
	if gotSub := trSub.RunAudit(); !reflect.DeepEqual(gotSub, gotLegacy) {
		t.Fatalf("subdir OpenTree RunAudit mismatch:\n got=%+v\nwant=%+v", gotSub, gotLegacy)
	}
	diskMem, err := Membership(dir, []string{"R0010"})
	if err != nil {
		t.Fatalf("disk Membership: %v", err)
	}
	treeMem, err := tr.Membership([]string{"R0010"})
	if err != nil {
		t.Fatalf("tree Membership: %v", err)
	}
	if !reflect.DeepEqual(treeMem, diskMem) || len(treeMem) == 0 {
		t.Fatalf("Membership mismatch: got=%v want=%v", treeMem, diskMem)
	}
}

func TestD0696AC1_RootProjectAndRegistryErrors(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := d0696Env(t, "")

	// Root catch-all project (home ".") with misplaced spec.
	files := map[string]string{
		"z-nile/projects.toml": `[[project]]
name = "z-nile"
root = ".trackers/z-nile"

[[project]]
name = "rootproj"
root = ".trackers/__root__"
`,
		".trackers/next": "issue 100 clear-sky\nraft 100 clear-sky\n",
		".trackers/z-nile/issues/done/c0010/c0010.md": `---
id: c0010
type: chore
slug: ok
status: done
---
# ok
`,
		"tests/acceptance/c0010/x.spec.luau": "--!strict\n",
	}
	dir, head := d0696InitRepo(t, files)
	diskProbs := RunAudit(ctx, dir, env)
	tr, err := OpenTree(ctx, dir, env, head, nil)
	if err != nil {
		t.Fatalf("OpenTree(rootproj): %v", err)
	}
	got := tr.RunAudit()
	if !reflect.DeepEqual(got, diskProbs) {
		t.Fatalf("root project parity mismatch:\n got=%+v\nwant=%+v", got, diskProbs)
	}
	if !slices.ContainsFunc(got, func(p Problem) bool { return p.Code == "misplaced-spec" }) {
		t.Fatalf("expected misplaced-spec for root project home '.', got %+v", got)
	}

	// Missing projects.toml emits the same registry error as disk RunAudit and Membership.
	missingHead := d0696Commit(t, dir, nil, "z-nile/projects.toml")
	diskMissing := RunAudit(ctx, dir, env)
	trMissing, err := OpenTree(ctx, dir, env, missingHead, nil)
	if err != nil {
		t.Fatalf("OpenTree(missing projects.toml): %v", err)
	}
	if gotMissing := trMissing.RunAudit(); !reflect.DeepEqual(gotMissing, diskMissing) {
		t.Fatalf("missing projects.toml mismatch:\n got=%+v\nwant=%+v", gotMissing, diskMissing)
	}
	_, diskMemErr := Membership(dir, []string{"R0010"})
	_, treeMemErr := trMissing.Membership([]string{"R0010"})
	if diskMemErr == nil || treeMemErr == nil || diskMemErr.Error() != treeMemErr.Error() {
		t.Fatalf("missing projects.toml Membership error mismatch: got=%v want=%v", treeMemErr, diskMemErr)
	}

	// Malformed projects.toml emits the same registry error as disk RunAudit.
	malformedHead := d0696Commit(t, dir, map[string]string{
		"z-nile/projects.toml": "not valid toml = = =\n",
	})
	diskMalformed := RunAudit(ctx, dir, env)
	trMalformed, err := OpenTree(ctx, dir, env, malformedHead, nil)
	if err != nil {
		t.Fatalf("OpenTree(malformed projects.toml): %v", err)
	}
	if gotMalformed := trMalformed.RunAudit(); !reflect.DeepEqual(gotMalformed, diskMalformed) {
		t.Fatalf("malformed projects.toml mismatch:\n got=%+v\nwant=%+v", gotMalformed, diskMalformed)
	}

	// Invalid, empty, flag-prefixed, and non-tree revisions fail closed.
	for _, badRev := range []string{
		"",
		"--all",
		"deadbeefdeadbeefdeadbeefdeadbeefdeadbeef",
		d0696Git(t, dir, "rev-parse", head+":.trackers/next"),
	} {
		if _, err := OpenTree(ctx, dir, env, badRev, nil); err == nil {
			t.Fatalf("expected OpenTree to fail on revision %q", badRev)
		}
	}
}

func TestD0696AC1_CacheReusesUnchangedBlobs(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir, head := d0696InitRepo(t, d0696BaseFiles())
	next := d0696Commit(t, dir, map[string]string{
		".trackers/demo/issues/f0011/f0011.md": `---
id: f0011
type: feature
slug: demo-item-updated
status: new
---
# demo updated
`,
	})

	realGit := d0696RealGit(t)
	spyDir := t.TempDir()
	batchLog := filepath.Join(spyDir, "batch.log")
	spyScript := `#!/usr/bin/env bash
if [[ "$1" == "cat-file" && "$2" == "--batch" ]]; then
  tee -a "` + batchLog + `" | exec "` + realGit + `" "$@"
fi
exec "` + realGit + `" "$@"
`
	if err := os.WriteFile(filepath.Join(spyDir, "git"), []byte(spyScript), 0o755); err != nil {
		t.Fatalf("write spy git: %v", err)
	}
	env := d0696Env(t, spyDir)
	cache := NewTreeCache()

	if _, err := OpenTree(ctx, dir, env, head, cache); err != nil {
		t.Fatalf("OpenTree(head): %v", err)
	}
	if err := os.WriteFile(batchLog, nil, 0o644); err != nil {
		t.Fatalf("reset batchLog: %v", err)
	}
	if _, err := OpenTree(ctx, dir, env, next, cache); err != nil {
		t.Fatalf("OpenTree(next): %v", err)
	}
	rawLog, err := os.ReadFile(batchLog)
	if err != nil {
		t.Fatalf("read batchLog: %v", err)
	}
	var requested []string
	for _, line := range strings.Split(strings.TrimSpace(string(rawLog)), "\n") {
		if line != "" {
			requested = append(requested, line)
		}
	}
	if len(requested) != 1 || !strings.HasSuffix(requested[0], ":.trackers/demo/issues/f0011/f0011.md") {
		t.Fatalf("expected second OpenTree to re-read only changed f0011.md blob, got %v", requested)
	}
}
