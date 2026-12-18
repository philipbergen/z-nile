package lessons

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/query"
)

func writeLessonFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestLessonsCheckAndSearch(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeLessonFile(t, filepath.Join(dir, "z-nile/projects.toml"), "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeLessonFile(t, filepath.Join(dir, "z-nile/skills/zz-test/SKILL.md"), "---\nname: zz-test\n---\n")
	writeLessonFile(t, filepath.Join(dir, "z-nile/skills/zz-test/lessons/sample-rule.md"), `---
title: Sample rule
when: both
tags: [testing, sample]
check: Did you check the sample rule?
from: c0010
---
Body text here.
`)
	writeLessonFile(t, filepath.Join(dir, "z-nile/skills/legacy-lessons.txt"), "zz-test/sample-rule\n")
	writeLessonFile(t, filepath.Join(dir, ".trackers/z-nile/issues/c0010/design-review-001.md"), `### F1 [low] small issue
Erred: zz-test
Upstream: none
`)
	writeLessonFile(t, filepath.Join(dir, ".trackers/z-nile/issues/c0010/harvest.md"), "- design-review-001 F1 (erred zz-test): zz-test/sample-rule\n")

	var out, errBuf bytes.Buffer
	code := Run(context.Background(), nil, map[string][]string{"--check": {"true"}}, query.Options{
		Dir:    dir,
		Stdout: &out,
		Stderr: &errBuf,
	})
	if code != 0 {
		t.Fatalf("--check failed: code=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}
	if strings.TrimSpace(out.String()) != "lessons: 1 lessons, 1 harvest entries, ok" {
		t.Fatalf("unexpected --check output: %q", out.String())
	}

	out.Reset()
	errBuf.Reset()
	code = Run(context.Background(), []string{"sample"}, map[string][]string{}, query.Options{
		Dir:    dir,
		Stdout: &out,
		Stderr: &errBuf,
	})
	if code != 0 || !strings.Contains(out.String(), "zz-test/sample-rule") {
		t.Fatalf("search failed: code=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}
}
