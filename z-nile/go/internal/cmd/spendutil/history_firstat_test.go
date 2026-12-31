package spendutil

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type errAfterReader struct {
	data []byte
	sent bool
	err  error
}

func (r *errAfterReader) Read(p []byte) (int, error) {
	if !r.sent && len(r.data) > 0 {
		r.sent = true
		n := copy(p, r.data)
		return n, r.err
	}
	return 0, r.err
}

type chunkReader struct {
	data []byte
	pos  int
	step int
}

func (r *chunkReader) Read(p []byte) (int, error) {
	if r.pos >= len(r.data) {
		return 0, io.EOF
	}
	end := r.pos + r.step
	if end > len(r.data) {
		end = len(r.data)
	}
	if len(p) < end-r.pos {
		end = r.pos + len(p)
	}
	n := copy(p, r.data[r.pos:end])
	r.pos += n
	return n, nil
}

func TestHistoryFirstAtMovedAndCompactionCut(t *testing.T) {
	t.Parallel()
	roots := []string{".trackers/z-nile"}
	t.Run("moved document keeps its first add", func(t *testing.T) {
		t.Parallel()
		logText := "" +
			"@@C 2026-12-01T10:00:00Z aaa111\n" +
			"diff --git a/.trackers/z-nile/issues/f0001/f0001.md b/.trackers/z-nile/issues/f0001/f0001.md\n" +
			"new file mode 100644\n" +
			"+status: new-a-b-c\n" +
			"@@C 2026-12-02T10:00:00Z bbb222\n" +
			"diff --git a/.trackers/z-nile/issues/f0001/f0001.md b/.trackers/z-nile/issues/f0001/f0001.md\n" +
			"deleted file mode 100644\n" +
			"diff --git a/.trackers/z-nile/issues/active/f0001/f0001.md b/.trackers/z-nile/issues/active/f0001/f0001.md\n" +
			"new file mode 100644\n" +
			"+status: active-d-e-f\n" +
			"@@C 2026-12-03T10:00:00Z ccc333\n" +
			"diff --git a/.trackers/z-nile/issues/active/f0001/f0001.md b/.trackers/z-nile/issues/active/f0001/f0001.md\n" +
			"deleted file mode 100644\n" +
			"diff --git a/.trackers/z-nile/issues/done/f0001/f0001.md b/.trackers/z-nile/issues/done/f0001/f0001.md\n" +
			"new file mode 100644\n" +
			"+status: done-g-h-i\n"
		h := ParseHistory(logText, roots, nil)
		wantFirst := ISOSeconds("2026-12-01T10:00:00Z")
		if got := h.FirstAt["f0001"]; got != wantFirst {
			t.Fatalf("FirstAt[f0001] = %v, want %v", got, wantFirst)
		}
		wantDone := ISOSeconds("2026-12-03T10:00:00Z")
		if got := h.DoneAt["f0001"]; got != wantDone {
			t.Fatalf("DoneAt[f0001] = %v, want %v", got, wantDone)
		}
	})

	t.Run("compaction-cut life has no FirstAt", func(t *testing.T) {
		t.Parallel()
		logText := "" +
			"@@C 2026-12-01T10:00:00Z aaa111\n" +
			"diff --git a/.trackers/z-nile/issues/f0002/f0002.md b/.trackers/z-nile/issues/f0002/f0002.md\n" +
			"new file mode 100644\n" +
			"+status: new-a-b-c\n" +
			"@@C 2026-12-02T10:00:00Z bbb222\n" +
			"diff --git a/.trackers/compaction.txt b/.trackers/compaction.txt\n" +
			"new file mode 100644\n" +
			"+f0010 -> f0002\n" +
			"diff --git a/.trackers/z-nile/issues/f0002/f0002.md b/.trackers/z-nile/issues/f0002/f0002.md\n" +
			"new file mode 100644\n" +
			"+status: new-a-b-c\n" +
			"@@C 2026-12-03T10:00:00Z ccc333\n" +
			"diff --git a/.trackers/z-nile/issues/f0002/f0002.md b/.trackers/z-nile/issues/f0002/f0002.md\n" +
			"deleted file mode 100644\n" +
			"diff --git a/.trackers/z-nile/issues/done/f0002/f0002.md b/.trackers/z-nile/issues/done/f0002/f0002.md\n" +
			"new file mode 100644\n" +
			"+status: done-g-h-i\n"
		readMap := func(_, _ string) (string, bool) {
			return "f0010 -> f0002\n", true
		}
		h := ParseHistory(logText, roots, readMap)
		if got, ok := h.FirstAt["f0002"]; ok {
			t.Fatalf("FirstAt[f0002] = %v, want absent after compaction cut", got)
		}
	})
}

func TestParseHistoryReader(t *testing.T) {
	t.Parallel()
	roots := []string{".trackers/z-nile"}

	t.Run("matches ParseHistory including compaction map and raft paths", func(t *testing.T) {
		t.Parallel()
		logText := "" +
			"@@C 2026-12-01T10:00:00Z aaa111\n" +
			"diff --git a/.trackers/z-nile/issues/f0001/f0001.md b/.trackers/z-nile/issues/f0001/f0001.md\n" +
			"--- /dev/null\n" +
			"+status: new-a-b-c\n" +
			"diff --git a/.trackers/z-nile/rafts/R0001/R0001.md b/.trackers/z-nile/rafts/R0001/R0001.md\n" +
			"new file mode 100644\n" +
			"+status: new-a-b-c\n" +
			"@@C 2026-12-02T11:00:00Z bbb222\n" +
			"diff --git a/.trackers/compaction.txt b/.trackers/compaction.txt\n" +
			"new file mode 100644\n" +
			"+f0099 f0002\n" +
			"diff --git a/.trackers/z-nile/issues/f0002/f0002.md b/.trackers/z-nile/issues/f0002/f0002.md\n" +
			"new file mode 100644\n" +
			"+status: new-a-b-c\n" +
			"@@C 2026-12-03T12:00:00Z ccc333\n" +
			"diff --git a/.trackers/compaction.txt b/.trackers/compaction.txt\n" +
			"deleted file mode 100644\n" +
			"-f0099 f0002\n" +
			"diff --git a/.trackers/z-nile/issues/f0001/f0001.md b/.trackers/z-nile/issues/f0001/f0001.md\n" +
			"+++ /dev/null\n" +
			"diff --git a/.trackers/z-nile/issues/done/f0001/f0001.md b/.trackers/z-nile/issues/done/f0001/f0001.md\n" +
			"new file mode 100644\n" +
			"+status: done-x-y-z\n" +
			"diff --git a/.trackers/z-nile/rafts/done/R0001/R0001.md b/.trackers/z-nile/rafts/done/R0001/R0001.md\n" +
			"new file mode 100644\n" +
			"+status: done-x-y-z\n" +
			"@@C 2026-12-04T13:00:00Z ddd444\n" +
			"diff --git a/.trackers/compaction.txt b/.trackers/compaction.txt\n" +
			"new file mode 100644\n" +
			"+bad-map-entry\n" +
			"diff --git a/.trackers/z-nile/issues/f0003/f0003.md b/.trackers/z-nile/issues/f0003/f0003.md\n" +
			"new file mode 100644\n" +
			"+status: new-a-b-c\n"
		readMap := func(sha, _ string) (string, bool) {
			if sha == "bbb222" {
				return "f0099 f0002\n", true
			}
			return "", false
		}
		want := ParseHistory(logText, roots, readMap)
		got, err := ParseHistoryReader(&chunkReader{data: []byte(logText), step: 17}, roots, readMap)
		if err != nil {
			t.Fatalf("ParseHistoryReader failed: %v", err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("ParseHistoryReader mismatch:\n got=%+v\nwant=%+v", got, want)
		}
		if len(got.Warnings) != 1 {
			t.Fatalf("expected 1 warning for unreadable map, got %+v", got.Warnings)
		}
		if _, ok := got.FirstAt["f0002"]; ok {
			t.Fatalf("expected f0002 FirstAt absent after compaction cut, got %v", got.FirstAt["f0002"])
		}
		if _, ok := got.Closed["R0001"]; ok {
			t.Fatalf("expected raft R0001 omitted from Closed, got %+v", got.Closed)
		}
	})

	t.Run("handles lines at and beyond 64 KiB buffer boundary", func(t *testing.T) {
		t.Parallel()
		for _, pad := range []int{64*1024 - 16, 64*1024 - 1, 64 * 1024, 64*1024 + 1, 72 * 1024} {
			longBody := "+detail: " + strings.Repeat("x", pad) + "\n"
			logText := "" +
				"@@C 2026-12-01T10:00:00Z aaa111\n" +
				"diff --git a/.trackers/z-nile/issues/c0001/c0001.md b/.trackers/z-nile/issues/c0001/c0001.md\n" +
				"new file mode 100644\n" +
				longBody +
				"+status: preparing-alpha-beta\n" +
				"@@C 2026-12-02T10:00:00Z bbb222\n" +
				"diff --git a/.trackers/z-nile/issues/c0001/c0001.md b/.trackers/z-nile/issues/c0001/c0001.md\n" +
				"deleted file mode 100644\n" +
				"diff --git a/.trackers/z-nile/issues/done/c0001/c0001.md b/.trackers/z-nile/issues/done/c0001/c0001.md\n" +
				"new file mode 100644\n" +
				longBody +
				"+status: done-alpha-beta\n"
			got, err := ParseHistoryReader(strings.NewReader(logText), roots, nil)
			if err != nil {
				t.Fatalf("pad=%d: ParseHistoryReader failed: %v", pad, err)
			}
			if got.Closed["c0001"] != "2026-12-02" {
				t.Fatalf("pad=%d: Closed[c0001]=%q, want 2026-12-02", pad, got.Closed["c0001"])
			}
			if len(got.Spells["c0001"]) != 1 || got.Spells["c0001"][0].State != "preparing" {
				t.Fatalf("pad=%d: unexpected Spells[c0001]=%+v", pad, got.Spells["c0001"])
			}
		}
	})

	t.Run("handles final line without trailing newline", func(t *testing.T) {
		t.Parallel()
		logText := "" +
			"@@C 2026-12-01T10:00:00Z aaa111\n" +
			"diff --git a/.trackers/z-nile/issues/c0009/c0009.md b/.trackers/z-nile/issues/c0009/c0009.md\n" +
			"new file mode 100644\n" +
			"+status: preparing-a-b-c"
		got, err := ParseHistoryReader(strings.NewReader(logText), roots, nil)
		if err != nil {
			t.Fatalf("ParseHistoryReader failed: %v", err)
		}
		if len(got.Spells["c0009"]) != 1 || got.Spells["c0009"][0].State != "preparing" {
			t.Fatalf("expected preparing spell for c0009 without trailing newline, got %+v", got.Spells["c0009"])
		}
	})

	t.Run("handles final >64 KiB line without trailing newline", func(t *testing.T) {
		t.Parallel()
		logText := "" +
			"@@C 2026-12-01T10:00:00Z aaa111\n" +
			"diff --git a/.trackers/z-nile/issues/c0010/c0010.md b/.trackers/z-nile/issues/c0010/c0010.md\n" +
			"new file mode 100644\n" +
			"+status: " + strings.Repeat("w", 70*1024) + "-tail"
		got, err := ParseHistoryReader(strings.NewReader(logText), roots, nil)
		if err != nil {
			t.Fatalf("ParseHistoryReader failed: %v", err)
		}
		wantState := strings.Repeat("w", 70*1024)
		if len(got.Spells["c0010"]) != 1 || got.Spells["c0010"][0].State != wantState {
			t.Fatalf("expected state length %d, got spells=%+v", len(wantState), got.Spells["c0010"])
		}
	})

	t.Run("propagates non-EOF reader error", func(t *testing.T) {
		t.Parallel()
		boom := errors.New("boom read error")
		r := &errAfterReader{
			data: []byte("@@C 2026-12-01T10:00:00Z aaa111\n"),
			err:  boom,
		}
		_, err := ParseHistoryReader(r, roots, nil)
		if !errors.Is(err, boom) {
			t.Fatalf("expected error %v, got %v", boom, err)
		}
	})

	t.Run("skips non-matching prefix lines cleanly", func(t *testing.T) {
		t.Parallel()
		logText := "" +
			"@@Cbad not a commit\n" +
			"@@C 2026-12-01T10:00:00Z aaa111\n" +
			"diff --git a/x\n" +
			"diff --git a/.trackers/z-nile/issues/c0012/c0012.md b/.trackers/z-nile/issues/c0012/c0012.md\n" +
			"new file mode 100644\n" +
			"+status:   \n" +
			"+status: active-x-y\n" +
			"+status: ignored-second\n"
		got, err := ParseHistoryReader(strings.NewReader(logText), roots, nil)
		if err != nil {
			t.Fatalf("ParseHistoryReader failed: %v", err)
		}
		if len(got.Spells["c0012"]) != 1 || got.Spells["c0012"][0].State != "active" {
			t.Fatalf("unexpected Spells[c0012]=%+v", got.Spells["c0012"])
		}
	})
}

func TestLimitedWriter(t *testing.T) {
	t.Parallel()
	w := &limitedWriter{max: 8}
	for _, chunk := range []string{"abc", "defgh", "ijklmn"} {
		n, err := w.Write([]byte(chunk))
		if err != nil || n != len(chunk) {
			t.Fatalf("Write(%q) = (%d, %v), want (%d, nil)", chunk, n, err, len(chunk))
		}
	}
	if got := w.buf.String(); got != "abcdefgh" {
		t.Fatalf("buf = %q, want %q", got, "abcdefgh")
	}
	zero := &limitedWriter{max: 0}
	if n, err := zero.Write([]byte("abc")); err != nil || n != 3 || zero.buf.Len() != 0 {
		t.Fatalf("zero limitedWriter = (%d, %v, len=%d), want (3, nil, len=0)", n, err, zero.buf.Len())
	}
}

func TestStreamHistoryFailuresAndStderrDrain(t *testing.T) {
	t.Parallel()
	roots := []string{".trackers/z-nile"}

	t.Run("cancelled context returns false", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		env := cleanTestEnv(t)
		if _, ok := streamHistory(ctx, t.TempDir(), env, []string{"status"}, roots, nil); ok {
			t.Fatal("expected streamHistory to return ok=false on cancelled context")
		}
	})

	t.Run("non-zero git exit returns false", func(t *testing.T) {
		t.Parallel()
		env := cleanTestEnv(t)
		if _, ok := streamHistory(context.Background(), t.TempDir(), env, []string{"log", "--invalid-flag-c0868"}, roots, nil); ok {
			t.Fatal("expected streamHistory to return ok=false on non-zero git exit")
		}
	})

	t.Run("drains >128 KiB stderr without deadlock and succeeds", func(t *testing.T) {
		t.Parallel()
		binDir := t.TempDir()
		fakeGit := filepath.Join(binDir, "git")
		script := "#!/bin/sh\n" +
			"awk 'BEGIN { for (i = 0; i < 2000; i++) print \"stderr-line-\" i \"-padding-01234567890123456789012345678901234567890123456789\" }' >&2\n" +
			"printf '@@C 2026-12-05T09:00:00Z abc123\\n'\n" +
			"printf 'diff --git a/.trackers/z-nile/issues/c0055/c0055.md b/.trackers/z-nile/issues/c0055/c0055.md\\n'\n" +
			"printf 'new file mode 100644\\n'\n" +
			"printf '+status: active-a-b\\n'\n"
		if err := os.WriteFile(fakeGit, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		env := []string{"PATH=" + binDir + ":/usr/bin:/bin"}
		got, ok := streamHistory(context.Background(), binDir, env, []string{"log"}, roots, nil)
		if !ok {
			t.Fatal("expected streamHistory to succeed when fake git emits >128 KiB stderr")
		}
		if len(got.Spells["c0055"]) != 1 || got.Spells["c0055"][0].State != "active" {
			t.Fatalf("unexpected Spells[c0055]=%+v", got.Spells["c0055"])
		}
	})

	t.Run("handles nil context", func(t *testing.T) {
		t.Parallel()
		env := cleanTestEnv(t)
		repo := t.TempDir()
		runGit(t, repo, env, "init", "-q", "-b", "main")
		doneDir := filepath.Join(repo, ".trackers", "z-nile", "issues", "done", "c0077")
		if err := os.MkdirAll(doneDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(doneDir, "c0077.md"), []byte("---\nid: c0077\nstatus: done-a-b-c\n---\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		runGit(t, repo, env, "add", "-A")
		runGit(t, repo, env, "commit", "-qm", "done c0077")
		var nilCtx context.Context
		got, ok := streamHistory(nilCtx, repo, env, HistoryLogArgs(roots, ""), roots, nil)
		if !ok || got.Closed["c0077"] == "" {
			t.Fatalf("expected streamHistory to succeed with c0077 closed, got ok=%v closed=%+v", ok, got.Closed)
		}
	})
}

func TestHistoryReadAndDoneDaysStreamingCompactionMap(t *testing.T) {
	t.Parallel()
	baseEnv := cleanTestEnv(t)
	repo := t.TempDir()
	runGit(t, repo, baseEnv, "init", "-q", "-b", "main")

	writeFile := func(rel, content string) {
		t.Helper()
		full := filepath.Join(repo, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	envAt := func(iso string) []string {
		return append(append([]string{}, baseEnv...), "GIT_AUTHOR_DATE="+iso, "GIT_COMMITTER_DATE="+iso)
	}

	commit1At := "2026-12-01T10:00:00Z"
	writeFile("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFile(".trackers/z-nile/issues/f0002/f0002.md", "---\nid: f0002\nstatus: new-a-b-c\n---\n")
	writeFile(".trackers/z-nile/issues/f0003/f0003.md", "---\nid: f0003\nstatus: new-d-e-f\n---\n")
	runGit(t, repo, envAt(commit1At), "add", "-A")
	runGit(t, repo, envAt(commit1At), "commit", "-qm", "seed f0002 and f0003")

	commit2At := "2026-12-02T11:00:00Z"
	if err := os.RemoveAll(filepath.Join(repo, ".trackers", "z-nile", "issues", "f0002")); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(repo, ".trackers", "z-nile", "issues", "f0003")); err != nil {
		t.Fatal(err)
	}
	writeFile(".trackers/compaction.txt", "f0010 f0002\n")
	writeFile(".trackers/z-nile/issues/done/f0002/f0002.md", "---\nid: f0002\nstatus: done-a-b-c\n---\n")
	writeFile(".trackers/z-nile/issues/done/f0003/f0003.md", "---\nid: f0003\nstatus: done-d-e-f\n---\n")
	runGit(t, repo, envAt(commit2At), "add", "-A")
	runGit(t, repo, envAt(commit2At), "commit", "-qm", "compaction cut moving f0002 and f0003 to done")

	h := HistoryRead(context.Background(), repo, baseEnv)
	if h == nil {
		t.Fatal("HistoryRead returned nil")
	}
	if len(h.Warnings) != 0 {
		t.Fatalf("HistoryRead warnings = %+v, want none with valid compaction map", h.Warnings)
	}
	if got, ok := h.FirstAt["f0002"]; ok {
		t.Fatalf("FirstAt[f0002] = %v, want absent after compaction cut", got)
	}
	if got, ok := h.DoneAt["f0002"]; ok {
		t.Fatalf("DoneAt[f0002] = %v, want absent after compaction cut", got)
	}
	wantFirst := ISOSeconds(commit1At)
	if got := h.FirstAt["f0003"]; got != wantFirst {
		t.Fatalf("FirstAt[f0003] = %v, want %v (unrenamed sibling preserved)", got, wantFirst)
	}
	wantDone := ISOSeconds(commit2At)
	if got := h.DoneAt["f0003"]; got != wantDone {
		t.Fatalf("DoneAt[f0003] = %v, want %v (unrenamed sibling preserved)", got, wantDone)
	}

	days := HistoryDoneDays(context.Background(), repo, baseEnv)
	if days == nil {
		t.Fatal("HistoryDoneDays returned nil")
	}
	if got := days["f0002"]; got != "" {
		t.Fatalf("DoneDays[f0002] = %q, want empty after compaction cut", got)
	}
	if got := days["f0003"]; got != "2026-12-02" {
		t.Fatalf("DoneDays[f0003] = %q, want %q (unrenamed sibling preserved)", got, "2026-12-02")
	}
}
