package skills

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/query"
)

func writeSkillFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestSkillsWriteAndCheck(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeSkillFile(t, filepath.Join(dir, "z-nile/projects.toml"), `[[project]]
name = "z-nile"
root = ".trackers/z-nile"
`)
	writeSkillFile(t, filepath.Join(dir, "z-nile/skills/zz-demo/SKILL.md"), `---
name: zz-demo
description: "Demo skill"
---
# Demo
`)

	// Check fails before links/manifest exist.
	var out, errBuf bytes.Buffer
	code := Run(context.Background(), nil, map[string][]string{"--check": {"true"}}, query.Options{
		Dir:    dir,
		Stdout: &out,
		Stderr: &errBuf,
	})
	if code != 1 {
		t.Fatalf("expected check to fail before write, got %d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}

	// Write mode creates symlink and .agents/skills.json.
	out.Reset()
	errBuf.Reset()
	code = Run(context.Background(), nil, map[string][]string{}, query.Options{
		Dir:    dir,
		Stdout: &out,
		Stderr: &errBuf,
	})
	if code != 0 {
		t.Fatalf("write mode failed with %d: stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}
	if !strings.Contains(out.String(), "skills: 1 skills linked") {
		t.Fatalf("unexpected write output: %q", out.String())
	}

	// Check now passes.
	out.Reset()
	errBuf.Reset()
	code = Run(context.Background(), nil, map[string][]string{"--check": {"true"}}, query.Options{
		Dir:    dir,
		Stdout: &out,
		Stderr: &errBuf,
	})
	if code != 0 {
		t.Fatalf("expected check to pass, got %d stderr=%q", code, errBuf.String())
	}
	if strings.TrimSpace(out.String()) != "skills: 1 skills, one link each, .agents/skills.json ok" {
		t.Fatalf("unexpected check output: %q", out.String())
	}
}

func TestSkillsFrontmatterValidation(t *testing.T) {
	t.Parallel()
	found := []Found{
		{
			Folder: Folder{Project: "z-nile", Path: "z-nile/skills"},
			Entries: []Entry{
				{Name: "zz-bad", Text: "---\nname: zz-bad\ndescription: `backtick\n---\n", HasText: true},
			},
		},
	}
	list, probs := Plan(found)
	if len(list) != 0 || len(probs) != 1 || !strings.Contains(probs[0], "reserved indicator") {
		t.Fatalf("unexpected plan result: list=%v probs=%v", list, probs)
	}
}

func TestRenameBlockLoads(t *testing.T) {
	t.Parallel()
	if len(RenamedSkills) != 11 {
		t.Fatalf("rename map has %d entries", len(RenamedSkills))
	}
	for old, next := range RenamedSkills {
		if old == "" || next == "" || strings.Contains(next, "/") {
			t.Fatalf("bad rename entry %q -> %q", old, next)
		}
	}
	mark := MoveMark()
	if !strings.HasSuffix(mark, "SKILL.md") || !strings.Contains(mark, "/") {
		t.Fatalf("move mark %q", mark)
	}
}
