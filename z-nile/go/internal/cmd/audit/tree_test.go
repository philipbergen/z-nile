package audit

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

type memTree struct {
	root  string
	files map[string]string
}

func (m memTree) tree() Tree {
	isDir := func(rel string) bool {
		rel = strings.TrimSuffix(rel, "/")
		prefix := rel + "/"
		for p := range m.files {
			if strings.HasPrefix(p, prefix) {
				return true
			}
		}
		return false
	}
	return Tree{
		Root: m.root,
		ReadFile: func(rel string) ([]byte, bool) {
			rel = strings.TrimSuffix(rel, "/")
			s, ok := m.files[rel]
			return []byte(s), ok
		},
		ReadDir: func(rel string) ([]DirEntry, bool) {
			rel = strings.TrimSuffix(rel, "/")
			prefix := rel + "/"
			seen := make(map[string]bool)
			var out []DirEntry
			for p := range m.files {
				if !strings.HasPrefix(p, prefix) {
					continue
				}
				rest := strings.TrimPrefix(p, prefix)
				name, _, hasSlash := strings.Cut(rest, "/")
				if seen[name] {
					continue
				}
				seen[name] = true
				out = append(out, DirEntry{Name: name, IsDir: hasSlash})
			}
			if len(out) == 0 {
				return nil, false
			}
			sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
			return out, true
		},
		IsFile: func(rel string) bool {
			rel = strings.TrimSuffix(rel, "/")
			_, ok := m.files[rel]
			return ok
		},
		IsDir: isDir,
		FilesUnder: func(dir string) []string {
			dir = strings.TrimSuffix(dir, "/")
			prefix := dir + "/"
			var out []string
			for p := range m.files {
				if p == dir || strings.HasPrefix(p, prefix) {
					out = append(out, p)
				}
			}
			sort.Strings(out)
			return out
		},
	}
}

func TestRunAuditTreeMatchesRunAuditAndHandlesEdgeCases(t *testing.T) {
	t.Parallel()
	dir := makeMinimalTree(t)
	writeFile(t, filepath.Join(dir, ".trackers/z-nile/issues/c0011/c0011.md"), "---\nid: c0011\ntype: chore\nstatus: new\n---\n")
	writeFile(t, filepath.Join(dir, ".trackers/z-nile/issues/c0012/c0012-legacy.md"), "---\nid: c0012\ntype: chore\nslug: leg\nstatus: new\n---\n")
	writeFile(t, filepath.Join(dir, ".trackers/z-nile/issues/c0013/notes.md"), "note\n")
	writeFile(t, filepath.Join(dir, ".trackers/z-nile/issues/done/c0020/c0020.md"), "---\nid: c0020\ntype: chore\nslug: done\nstatus: done\n---\n")
	writeFile(t, filepath.Join(dir, ".trackers/z-nile/issues/done/c0020/acceptance/a.spec.luau"), "--!strict\n")
	writeFile(t, filepath.Join(dir, ".trackers/z-nile/issues/c0010/provenance.md"), "# Provenance: c9999\nnot-empty\n")

	diskProblems := RunAudit(context.Background(), dir, os.Environ())

	files := make(map[string]string)
	if err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		files[filepath.ToSlash(rel)] = string(raw)
		return nil
	}); err != nil {
		t.Fatalf("walk fixture: %v", err)
	}

	treeProblems := RunAuditTree(memTree{root: dir, files: files}.tree())
	if !reflect.DeepEqual(treeProblems, diskProblems) {
		t.Fatalf("RunAuditTree mismatch:\n  got:  %#v\n  want: %#v", treeProblems, diskProblems)
	}
}

func TestRunAuditTreeMissingRegistryUsesExactMessage(t *testing.T) {
	t.Parallel()
	probs := RunAuditTree(memTree{root: "", files: map[string]string{}}.tree())
	if len(probs) != 1 || probs[0].Code != "registry" || probs[0].Level != "error" {
		t.Fatalf("unexpected problems: %#v", probs)
	}
	want := "no z-nile/projects.toml in .: the tracker refuses to guess the project roots"
	if probs[0].Message != want {
		t.Fatalf("message = %q, want %q", probs[0].Message, want)
	}

	if _, err := MembershipTree(memTree{root: "merged", files: map[string]string{}}.tree(), []string{"R0010"}); err == nil || !strings.Contains(err.Error(), "no z-nile/projects.toml in merged:") {
		t.Fatalf("MembershipTree missing registry err = %v", err)
	}
}

func TestMembershipTreeMatchesMembership(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		"z-nile/projects.toml":                   "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n",
		".trackers/z-nile/rafts/R0010/R0010.md":  "---\nid: R0010\ntype: chore\nslug: r1\nissues: [c0010, c0011]\nstatus: new\n---\n",
		".trackers/z-nile/issues/c0010/c0010.md": "---\nid: c0010\ntype: chore\nslug: i10\nraft: R0010\nstatus: new\n---\n",
		".trackers/z-nile/issues/c0012/c0012.md": "---\nid: c0012\ntype: chore\nslug: i12\nraft: R0010\nstatus: new\n---\n",
		".trackers/z-nile/issues/c0011/c0011.md": "---\nid: c0011\ntype: chore\nslug: i11\nraft:\nstatus: new\n---\n",
	}
	dir := t.TempDir()
	for rel, content := range files {
		writeFile(t, filepath.Join(dir, filepath.FromSlash(rel)), content)
	}

	want, err := Membership(dir, []string{"R0010"})
	if err != nil {
		t.Fatalf("Membership: %v", err)
	}
	got, err := MembershipTree(memTree{root: "merged", files: files}.tree(), []string{"R0010"})
	if err != nil {
		t.Fatalf("MembershipTree: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("MembershipTree = %v, want %v", got, want)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 mismatches, got %v", got)
	}
}

func TestDiskTreeFollowsSymlinkedItemDir(t *testing.T) {
	t.Parallel()
	dir := makeMinimalTree(t)
	realTarget := filepath.Join(t.TempDir(), "c0099")
	writeFile(t, filepath.Join(realTarget, "c0099.md"), "---\nid: c0099\ntype: chore\nslug: linked\nstatus: new\n---\n")
	linkPath := filepath.Join(dir, ".trackers/z-nile/issues/c0099")
	if err := os.Symlink(realTarget, linkPath); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	bad, err := Membership(dir, []string{"R0010"})
	if err != nil {
		t.Fatalf("Membership: %v", err)
	}
	if len(bad) != 0 {
		t.Fatalf("unexpected mismatches: %v", bad)
	}
	dt := diskTree(context.Background(), dir, os.Environ())
	entries, ok := dt.ReadDir(".trackers/z-nile/issues")
	if !ok {
		t.Fatal("expected ReadDir ok")
	}
	foundLink := false
	for _, e := range entries {
		if e.Name == "c0099" {
			foundLink = e.IsDir
		}
	}
	if !foundLink {
		t.Fatalf("expected symlinked item dir c0099 to report IsDir=true, got %#v", entries)
	}
}
