package stagegate

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"znile/internal/cmd/audit"
)

func sgGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.invalid",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %s (%v)", args, string(out), err)
	}
	return strings.TrimSpace(string(out))
}

func sgWrite(t *testing.T, repo, rel, content string) {
	t.Helper()
	p := filepath.Join(repo, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", p, err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", p, err)
	}
}

func sgCommit(t *testing.T, repo, msg string) string {
	t.Helper()
	sgGit(t, repo, "add", "-A")
	sgGit(t, repo, "commit", "-q", "-m", msg)
	return sgGit(t, repo, "rev-parse", "HEAD")
}

func sgSeed(t *testing.T) (string, string) {
	t.Helper()
	repo := t.TempDir()
	sgGit(t, repo, "init", "-q", "-b", "main")
	sgWrite(t, repo, "z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	sgWrite(t, repo, ".trackers/next", "issue 100 clear-sky\nraft 100 clear-sky\n")
	sgWrite(t, repo, ".trackers/z-nile/issues/c0010/c0010.md", "---\nid: c0010\ntype: chore\nslug: base\nstatus: new\n---\n")
	return repo, sgCommit(t, repo, "seed")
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
		"120000 blob " + oid + "\t.trackers/z-nile/link\x00"
	got, err = parseLSTreeZ(valid)
	if err != nil {
		t.Fatalf("valid: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("len=%d, want 2", len(got))
	}
	if f := got[".trackers/z-nile/issues/c0010/notes \"a b\".md"]; f.mode != "100644" || f.oid != oid {
		t.Fatalf("unexpected entry: %#v", f)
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

func TestParseRawZStrictValidation(t *testing.T) {
	t.Parallel()
	z := strings.Repeat("0", 40)
	oid := strings.Repeat("b", 40)
	upperOID := strings.ToUpper(oid)

	got, err := parseRawZ("")
	if err != nil || len(got) != 0 {
		t.Fatalf("empty: got=%v err=%v", got, err)
	}

	valid := ":000000 100644 " + z + " " + upperOID + " A\x00a \"b\".md\x00" +
		":100644 000000 " + oid + " " + z + " D\x00old.md\x00" +
		":100644 100644 " + oid + " " + oid + " M\x00mod.md\x00" +
		":100644 120000 " + oid + " " + oid + " T\x00sym.md\x00"
	got, err = parseRawZ(valid)
	if err != nil {
		t.Fatalf("valid: %v", err)
	}
	if len(got) != 4 {
		t.Fatalf("len=%d, want 4", len(got))
	}
	if got[0].status != "A" || got[0].newOID != oid || got[0].path != "a \"b\".md" {
		t.Fatalf("unexpected entry 0: %#v", got[0])
	}
	if got[1].status != "D" || got[3].status != "T" || got[3].newMode != "120000" {
		t.Fatalf("unexpected entries: %#v", got)
	}

	bads := []struct {
		name string
		raw  string
	}{
		{"missing trailing nul", ":000000 100644 " + z + " " + oid + " A\x00a.md"},
		{"truncated odd fields", ":000000 100644 " + z + " " + oid + " A\x00"},
		{"missing leading colon", "000000 100644 " + z + " " + oid + " A\x00a.md\x00"},
		{"four header fields", ":000000 100644 " + z + " A\x00a.md\x00"},
		{"six header fields", ":000000 100644 " + z + " " + oid + " A extra\x00a.md\x00"},
		{"empty path", ":000000 100644 " + z + " " + oid + " A\x00\x00"},
		{"unknown status R", ":100644 100644 " + oid + " " + oid + " R\x00a.md\x00"},
		{"lowercase status a", ":000000 100644 " + z + " " + oid + " a\x00a.md\x00"},
		{"non-hex newOID for A", ":000000 100644 " + z + " " + strings.Repeat("x", 40) + " A\x00a.md\x00"},
		{"non-hex newOID for M", ":100644 100644 " + oid + " short M\x00a.md\x00"},
		{"non-hex newOID for T", ":100644 120000 " + oid + " bad T\x00a.md\x00"},
	}
	for _, tc := range bads {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, err := parseRawZ(tc.raw); err == nil {
				t.Fatalf("parseRawZ(%q) succeeded, want error", tc.raw)
			}
		})
	}
}

func TestGitTreeDirsNormalizationAndCollectOIDs(t *testing.T) {
	t.Parallel()
	oid1 := strings.Repeat("1", 40)
	oid2 := strings.Repeat("2", 40)
	oid3 := strings.Repeat("3", 40)
	oidSym := strings.Repeat("4", 40)
	oidOther := strings.Repeat("5", 40)

	files := map[string]gitFile{
		"z-nile/projects.toml":                               {mode: "100644", oid: oid1},
		".trackers/z-nile/issues/c0010/c0010.md":             {mode: "100644", oid: oid2},
		".trackers/z-nile/issues/c0010/prov.md":              {mode: "100644", oid: oidOther},
		".trackers/z-nile/issues/c0010/notes.md":             {mode: "100644", oid: oidOther},
		".trackers/z-nile/issues/c0011/c0011.md":             {mode: "120000", oid: oidSym},
		".trackers/z-nile/issues/active/c0012/provenance.md": {mode: "100755", oid: oid3},
	}
	oids := collectAuditOIDs(files, nil, []string{".trackers/z-nile"}, []string{"tracker/next"})
	wantOIDs := []string{oid1, oid2, oid3}
	if !reflect.DeepEqual(oids, wantOIDs) {
		t.Fatalf("collectAuditOIDs = %v, want %v", oids, wantOIDs)
	}

	gt := newGitTree(context.Background(), t.TempDir(), nil, "main", files, map[string][]byte{
		oid1: []byte("ok"),
	})
	tr := gt.tree()
	if !tr.IsDir(".trackers/z-nile/issues/") || !tr.IsDir(".trackers/z-nile/issues") {
		t.Fatal("IsDir must normalize trailing slash")
	}
	if !tr.IsFile("z-nile/projects.toml/") {
		t.Fatal("IsFile must normalize trailing slash")
	}
	if tr.IsFile(".trackers/z-nile/issues/c0011/c0011.md") {
		t.Fatal("symlink mode must not report IsFile=true")
	}
	if _, ok := tr.ReadFile(".trackers/z-nile/issues/c0011/c0011.md"); ok {
		t.Fatal("symlink mode must not return bytes from ReadFile")
	}
	if b, ok := tr.ReadFile("z-nile/projects.toml/"); !ok || string(b) != "ok" {
		t.Fatalf("ReadFile trailing slash: b=%q ok=%v", string(b), ok)
	}
	entries, ok := tr.ReadDir(".trackers/z-nile/issues/")
	if !ok {
		t.Fatal("ReadDir trailing slash failed")
	}
	wantEntries := []audit.DirEntry{
		{Name: "active", IsDir: true},
		{Name: "c0010", IsDir: true},
		{Name: "c0011", IsDir: true},
	}
	if !reflect.DeepEqual(entries, wantEntries) {
		t.Fatalf("ReadDir = %#v, want %#v", entries, wantEntries)
	}
	under := tr.FilesUnder(".trackers/z-nile/issues/c0010/")
	wantUnder := []string{
		".trackers/z-nile/issues/c0010/c0010.md",
		".trackers/z-nile/issues/c0010/notes.md",
		".trackers/z-nile/issues/c0010/prov.md",
	}
	if !reflect.DeepEqual(under, wantUnder) {
		t.Fatalf("FilesUnder = %v, want %v", under, wantUnder)
	}
}

func TestAuditBlobReadFailureAndLazyFetchFailClosed(t *testing.T) {
	t.Parallel()
	repo, mainSHA := sgSeed(t)
	sgWrite(t, repo, ".trackers/z-nile/issues/c0011/c0011.md", "---\nid: c0011\ntype: chore\nslug: added\nstatus: new\n---\n")
	mergedSHA := sgCommit(t, repo, "add c0011")

	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("lookpath git: %v", err)
	}
	shimDir := t.TempDir()
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }
	// Fail cat-file --batch --buffer with exit 128 to verify Audit fails closed with exact refusal prefix.
	script := "#!/usr/bin/env bash\n" +
		"if [ \"$1\" = \"cat-file\" ] && [ \"$2\" = \"--batch\" ]; then\n" +
		"  echo 'simulated cat-file failure' >&2\n" +
		"  exit 128\n" +
		"fi\n" +
		"exec " + quote(realGit) + " \"$@\"\n"
	if err := os.WriteFile(filepath.Join(shimDir, "git"), []byte(script), 0o755); err != nil {
		t.Fatalf("write shim: %v", err)
	}
	var env []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "PATH=") {
			continue
		}
		env = append(env, kv)
	}
	env = append(env, "PATH="+shimDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	why, err := Audit(context.Background(), repo, env, t.TempDir(), mainSHA, mergedSHA, []string{".trackers/z-nile"}, nil, "")
	if err != nil {
		t.Fatalf("Audit err=%v", err)
	}
	if !strings.HasPrefix(why, "the audit blobs could not be read: ") {
		t.Fatalf("Audit why = %q, want prefix %q", why, "the audit blobs could not be read: ")
	}

	// Verify gitTree lazy fetch records error immediately when fetching an absent OID fails.
	missingOID := strings.Repeat("f", 40)
	gt := newGitTree(context.Background(), repo, os.Environ(), "merged", map[string]gitFile{
		"z-nile/projects.toml": {mode: "100644", oid: missingOID},
	}, nil)
	if _, ok := gt.ReadFile("z-nile/projects.toml"); ok {
		t.Fatal("expected lazy fetch of missing oid to fail")
	}
	if gt.err == nil {
		t.Fatal("expected gt.err to be set after failed lazy fetch")
	}
}
