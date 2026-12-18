package query

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"znile/internal/cmd/cli"
)

func seedQueryFixture(t *testing.T, count int, withCache bool, customTitle map[int]string) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	mustWrite := func(rel, content string) {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite("z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	for i := 1; i <= count; i++ {
		id := fmt.Sprintf("c%04d", i)
		title := fmt.Sprintf("Item %d", i)
		if customTitle != nil {
			if ct, ok := customTitle[i]; ok {
				title = ct
			}
		}
		doc := fmt.Sprintf("---\nid: %s\ntype: chore\ntitle: %s\nslug: item-%d\n---\n# %s\n", id, title, i, id)
		mustWrite(".trackers/z-nile/issues/"+id+"/"+id+".md", doc)
	}
	if withCache {
		if err := os.MkdirAll(filepath.Join(dir, ".cache"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func newestCtime(t *testing.T, dir string) time.Time {
	t.Helper()
	var maxNs int64
	err := filepath.WalkDir(filepath.Join(dir, ".trackers"), func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(d.Name(), ".md") {
			return err
		}
		st, serr := os.Stat(p)
		if serr != nil {
			return serr
		}
		_, _, m, c, ok := fileKey(st)
		if ok {
			if m > maxNs {
				maxNs = m
			}
			if c > maxNs {
				maxNs = c
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return time.Unix(0, maxNs)
}

func TestListFrontMatchesLenientFront(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	// Build a document whose closing "---" ends right at byte 2048, followed by "-" (making "----")
	// and real closing "---\n" after byte 2048.
	header := "---\ntitle: "
	padLen := frontPrefixBytes - len(header) - len("\n---")
	boundaryFakeClose := header + strings.Repeat("a", padLen) + "\n----\nslug: after-boundary\n---\nbody\n"
	if len(boundaryFakeClose) <= frontPrefixBytes {
		t.Fatalf("boundaryFakeClose too short: %d", len(boundaryFakeClose))
	}

	// Build a document whose real closing "---" ends at byte 2048 followed by "\n" at byte 2048.
	realBoundaryClose := header + strings.Repeat("b", padLen) + "\n---\nbody\n"

	cases := []struct {
		name string
		text string
	}{
		{"normal", "---\nid: c0001\nslug: ok\ntitle: Normal\n---\n# body\n"},
		{"CRLF opening", "---\r\nid: c0001\r\nslug: crlf\r\n---\r\n"},
		{"CRLF body inside LF fences", "---\nid: c0001\r\nslug: mixed\n---\n"},
		{"four dashes inside frontmatter", "---\ntitle: a\n----\nslug: b\n---\nbody\n"},
		{"frontmatter crossing 2048 bytes", "---\ntitle: " + strings.Repeat("x", 2400) + "\nslug: big\n---\nbody\n"},
		{"fake close at 2048 boundary (----)", boundaryFakeClose},
		{"real close at 2048 boundary", realBoundaryClose},
		{"empty frontmatter at EOF", "---\n---"},
		{"empty frontmatter with body", "---\n---\nbody\n"},
		{"no frontmatter", "# plain\n"},
	}

	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := filepath.Join(dir, fmt.Sprintf("doc-%d.md", i))
			if err := os.WriteFile(p, []byte(tc.text), 0o644); err != nil {
				t.Fatal(err)
			}
			got, err := readDocFront(p)
			if err != nil {
				t.Fatalf("readDocFront: %v", err)
			}
			want := cli.LenientFront(tc.text)
			for _, k := range listKeys {
				if got[k] != want[k] {
					t.Errorf("key %q: got %q, want %q", k, got[k], want[k])
				}
			}
		})
	}
}

func TestListCacheHit(t *testing.T) {
	t.Parallel()
	dir := seedQueryFixture(t, 4, true, map[int]string{
		1: "Title\twith\\slash and café",
		2: "Second\\t\\n\\\\literal",
	})
	future := newestCtime(t, dir).Add(3 * time.Second)

	var reads atomic.Int64
	countingRead := func(p string) (map[string]string, error) {
		reads.Add(1)
		return readDocFront(p)
	}

	var out1, err1 bytes.Buffer
	err := runListWith(context.Background(), nil, nil, Options{Dir: dir, Stdout: &out1, Stderr: &err1}, listDeps{
		now:  func() time.Time { return future },
		read: countingRead,
	})
	if err != nil {
		t.Fatalf("first runListWith failed: %v (%s)", err, err1.String())
	}
	if reads.Load() != 4 {
		t.Fatalf("first run read %d documents, want 4", reads.Load())
	}

	cachePath := filepath.Join(dir, ".cache", "zn", "list-front.v1")
	raw, err := os.ReadFile(cachePath)
	if err != nil {
		t.Fatalf("cache file missing: %v", err)
	}
	lines := strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
	if len(lines) != 5 {
		t.Fatalf("cache has %d lines (1 header + 4 docs expected):\n%s", len(lines), string(raw))
	}
	if lines[0] != listCacheHeader {
		t.Fatalf("cache header = %q, want %q", lines[0], listCacheHeader)
	}

	reads.Store(0)
	var out2, err2 bytes.Buffer
	err = runListWith(context.Background(), nil, nil, Options{Dir: dir, Stdout: &out2, Stderr: &err2}, listDeps{
		now:  func() time.Time { return future.Add(time.Second) },
		read: countingRead,
	})
	if err != nil {
		t.Fatalf("second runListWith failed: %v (%s)", err, err2.String())
	}
	if reads.Load() != 0 {
		t.Fatalf("second run opened %d documents, want 0 (full cache hit)", reads.Load())
	}
	if out2.String() != out1.String() {
		t.Fatalf("cached output differs:\n--- first ---\n%s\n--- second ---\n%s", out1.String(), out2.String())
	}
	if !strings.Contains(out2.String(), "Title\twith\\slash and café") {
		t.Fatalf("escaped special chars lost in cached output:\n%s", out2.String())
	}
}

func TestListCacheMissOnChangedKey(t *testing.T) {
	t.Parallel()
	dir := seedQueryFixture(t, 2, true, nil)
	c1 := filepath.Join(dir, ".trackers", "z-nile", "issues", "c0001", "c0001.md")

	runOnce := func(now time.Time) (int64, string) {
		var reads atomic.Int64
		var out, errBuf bytes.Buffer
		err := runListWith(context.Background(), nil, nil, Options{Dir: dir, Stdout: &out, Stderr: &errBuf}, listDeps{
			now: func() time.Time { return now },
			read: func(p string) (map[string]string, error) {
				reads.Add(1)
				return readDocFront(p)
			},
		})
		if err != nil {
			t.Fatalf("runListWith: %v (%s)", err, errBuf.String())
		}
		return reads.Load(), out.String()
	}

	t0 := newestCtime(t, dir).Add(5 * time.Second)
	n, _ := runOnce(t0)
	if n != 2 {
		t.Fatalf("initial reads = %d, want 2", n)
	}
	// Warm hit check
	if n, _ = runOnce(t0.Add(time.Second)); n != 0 {
		t.Fatalf("warm reads = %d, want 0", n)
	}

	// 1. Change size (append content)
	orig, err := os.ReadFile(c1)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(c1, append(orig, []byte("extra\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	t1 := newestCtime(t, dir).Add(5 * time.Second)
	if n, _ = runOnce(t1); n != 1 {
		t.Fatalf("after size change: reads = %d, want 1", n)
	}

	// 2. Change inode (atomic replace with identical bytes)
	cur, err := os.ReadFile(c1)
	if err != nil {
		t.Fatal(err)
	}
	tmp := c1 + ".new"
	if err := os.WriteFile(tmp, cur, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, c1); err != nil {
		t.Fatal(err)
	}
	t2 := newestCtime(t, dir).Add(5 * time.Second)
	if n, _ = runOnce(t2); n != 1 {
		t.Fatalf("after inode replace: reads = %d, want 1", n)
	}

	// 3. Change mtime via os.Chtimes
	oldTime := time.Unix(1700000000, 123456000)
	if err := os.Chtimes(c1, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}
	t3 := newestCtime(t, dir).Add(5 * time.Second)
	if n, _ = runOnce(t3); n != 1 {
		t.Fatalf("after mtime change: reads = %d, want 1", n)
	}

	// 4. Change ctime via os.Chmod (content, inode, size, mtime all unchanged)
	if err := os.Chmod(c1, 0o600); err != nil {
		t.Fatal(err)
	}
	t4 := newestCtime(t, dir).Add(5 * time.Second)
	if n, _ = runOnce(t4); n != 1 {
		t.Fatalf("after ctime change (chmod): reads = %d, want 1", n)
	}
}

func TestListCacheSkipsRacyEntries(t *testing.T) {
	t.Parallel()
	dir := seedQueryFixture(t, 3, true, nil)
	nowAtCtime := newestCtime(t, dir)

	var reads atomic.Int64
	var out, errBuf bytes.Buffer
	err := runListWith(context.Background(), nil, nil, Options{Dir: dir, Stdout: &out, Stderr: &errBuf}, listDeps{
		now: func() time.Time { return nowAtCtime },
		read: func(p string) (map[string]string, error) {
			reads.Add(1)
			return readDocFront(p)
		},
	})
	if err != nil {
		t.Fatalf("runListWith: %v (%s)", err, errBuf.String())
	}
	if reads.Load() != 3 {
		t.Fatalf("reads = %d, want 3", reads.Load())
	}
	raw, err := os.ReadFile(filepath.Join(dir, ".cache", "zn", "list-front.v1"))
	if err != nil {
		t.Fatalf("cache file missing: %v", err)
	}
	lines := strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
	if len(lines) != 1 || lines[0] != listCacheHeader {
		t.Fatalf("racy entries should not be stored; got cache:\n%s", string(raw))
	}
}

func TestListCacheIgnoresCorruptOrForeign(t *testing.T) {
	t.Parallel()
	dir := seedQueryFixture(t, 2, true, nil)
	var wantOut bytes.Buffer
	if err := RunList(context.Background(), nil, nil, Options{Dir: dir, Stdout: &wantOut, Stderr: &bytes.Buffer{}}); err != nil {
		t.Fatal(err)
	}
	cacheFile := filepath.Join(dir, ".cache", "zn", "list-front.v1")
	for _, tc := range []struct {
		name    string
		content string
	}{
		{"corrupt line", listCacheHeader + "\nnot-enough-tabs\n"},
		{"bad number", listCacheHeader + "\n.trackers/z-nile/issues/c0001/c0001.md\tbad\t1\t1\t1\ta\tb\tc\td\te\tf\tg\th\n"},
		{"bad escape", listCacheHeader + "\n.trackers/z-nile/issues/c0001/c0001.md\t1\t1\t1\t1\ta\\q\tb\tc\td\te\tf\tg\th\n"},
		{"foreign header version", "zn-list-front v2 slug,title,type,raft,tributary,status,wont_do,issues\n"},
		{"foreign header keys", "zn-list-front v1 slug,title\n"},
	} {
		// serial: the cases share the parent's wantOut
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(cacheFile, []byte(tc.content), 0o644); err != nil {
				t.Fatal(err)
			}
			var gotOut bytes.Buffer
			if err := RunList(context.Background(), nil, nil, Options{Dir: dir, Stdout: &gotOut, Stderr: &bytes.Buffer{}}); err != nil {
				t.Fatalf("RunList failed on %s: %v", tc.name, err)
			}
			if gotOut.String() != wantOut.String() {
				t.Errorf("%s: output differed", tc.name)
			}
		})
	}
}

func TestListCacheFollowsNoLink(t *testing.T) {
	t.Parallel()
	t.Run("symlinked .cache", func(t *testing.T) {
		t.Parallel()
		dir := seedQueryFixture(t, 2, false, nil)
		elsewhere := t.TempDir()
		if err := os.Symlink(elsewhere, filepath.Join(dir, ".cache")); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := RunList(context.Background(), nil, nil, Options{Dir: dir, Stdout: &out, Stderr: &bytes.Buffer{}}); err != nil {
			t.Fatal(err)
		}
		entries, err := os.ReadDir(elsewhere)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 0 {
			t.Fatalf("wrote through symlinked .cache: %v", entries)
		}
	})

	t.Run("symlinked .cache/zn", func(t *testing.T) {
		t.Parallel()
		dir := seedQueryFixture(t, 2, true, nil)
		elsewhere := t.TempDir()
		if err := os.Symlink(elsewhere, filepath.Join(dir, ".cache", "zn")); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := RunList(context.Background(), nil, nil, Options{Dir: dir, Stdout: &out, Stderr: &bytes.Buffer{}}); err != nil {
			t.Fatal(err)
		}
		entries, err := os.ReadDir(elsewhere)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 0 {
			t.Fatalf("wrote through symlinked .cache/zn: %v", entries)
		}
	})

	t.Run("symlinked list-front.v1", func(t *testing.T) {
		t.Parallel()
		dir := seedQueryFixture(t, 2, true, nil)
		elsewhere := t.TempDir()
		target := filepath.Join(elsewhere, "secret.txt")
		if err := os.WriteFile(target, []byte("untouched\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(dir, ".cache", "zn"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, filepath.Join(dir, ".cache", "zn", "list-front.v1")); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := RunList(context.Background(), nil, nil, Options{Dir: dir, Stdout: &out, Stderr: &bytes.Buffer{}}); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(target)
		if err != nil {
			t.Fatal(err)
		}
		if string(b) != "untouched\n" {
			t.Fatalf("symlinked cache target modified: %q", string(b))
		}
	})
}

func TestListCacheNeverCreatesCacheDir(t *testing.T) {
	t.Parallel()
	dir := seedQueryFixture(t, 2, false, nil)
	var out bytes.Buffer
	if err := RunList(context.Background(), nil, nil, Options{Dir: dir, Stdout: &out, Stderr: &bytes.Buffer{}}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(dir, ".cache")); !os.IsNotExist(err) {
		t.Fatalf(".cache was created by RunList: err=%v", err)
	}
}

func TestListCacheWriteErrorKeepsOutput(t *testing.T) {
	t.Parallel()
	dir := seedQueryFixture(t, 2, false, nil)
	var wantOut bytes.Buffer
	if err := RunList(context.Background(), nil, nil, Options{Dir: dir, Stdout: &wantOut, Stderr: &bytes.Buffer{}}); err != nil {
		t.Fatal(err)
	}

	// Place a regular file at .cache/zn so Mkdir/temp creation fails.
	if err := os.MkdirAll(filepath.Join(dir, ".cache"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".cache", "zn"), []byte("blocker\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var gotOut bytes.Buffer
	if err := RunList(context.Background(), nil, nil, Options{Dir: dir, Stdout: &gotOut, Stderr: &bytes.Buffer{}}); err != nil {
		t.Fatalf("RunList failed when cache dir unwritable: %v", err)
	}
	if gotOut.String() != wantOut.String() {
		t.Fatalf("output differed on cache write error:\ngot:\n%s\nwant:\n%s", gotOut.String(), wantOut.String())
	}
}

func TestFrontCacheSkipsReadErrorAndRejectsConcurrentGrowth(t *testing.T) {
	t.Parallel()
	dir := seedQueryFixture(t, 2, true, nil)
	baseNow := time.Now().Add(time.Minute)
	failTarget := filepath.Join(dir, ".trackers", "z-nile", "issues", "c0001", "c0001.md")

	// First call: transient read error on an older doc must fail without persisting empty fields in cache.
	failOnce := true
	var out1, err1 bytes.Buffer
	err := runListWith(context.Background(), nil, nil, Options{Dir: dir, Stdout: &out1, Stderr: &err1}, listDeps{
		now: func() time.Time { return baseNow },
		read: func(p string) (map[string]string, error) {
			if failOnce && p == failTarget {
				return nil, errors.New("transient EMFILE")
			}
			return readDocFront(p)
		},
	})
	if err == nil || !strings.Contains(err.Error(), "transient EMFILE") {
		t.Fatalf("first call expected transient EMFILE error, got: %v", err)
	}

	// Second call: after transient error clears, c0001 must NOT hit a poisoned empty cache entry (no "no-slug").
	failOnce = false
	var out2, err2 bytes.Buffer
	err = runListWith(context.Background(), nil, nil, Options{Dir: dir, Stdout: &out2, Stderr: &err2}, listDeps{
		now:  func() time.Time { return baseNow.Add(time.Minute) },
		read: readDocFront,
	})
	if err != nil {
		t.Fatalf("second call after transient error failed: %v (stderr=%q)", err, err2.String())
	}
	if strings.Contains(err2.String(), "no-slug") || !strings.Contains(out2.String(), "c0001") {
		t.Fatalf("second call unexpected output: stdout=%q stderr=%q", out2.String(), err2.String())
	}

	// Unselected --project read error must surface as engine error, not "no-slug".
	if err := os.WriteFile(filepath.Join(dir, "z-nile", "projects.toml"), []byte("retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n\n[[project]]\nname = \"other\"\nroot = \".trackers/other\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, ".trackers", "other", "issues", "c0099"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".trackers", "other", "issues", "c0099", "c0099.md"), []byte("---\nid: c0099\ntype: chore\ntitle: Other\nslug: other-item\n---\n# c0099\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Clear cache so c0001 is actually read during the --project other call.
	_ = os.Remove(filepath.Join(dir, ".cache", "zn", "list-front.v1"))
	var out3, err3 bytes.Buffer
	err = runListWith(context.Background(), nil, map[string][]string{"project": {"other"}}, Options{Dir: dir, Stdout: &out3, Stderr: &err3}, listDeps{
		now: func() time.Time { return baseNow.Add(2 * time.Minute) },
		read: func(p string) (map[string]string, error) {
			if p == failTarget {
				return nil, errors.New("unselected read boom")
			}
			return readDocFront(p)
		},
	})
	if err == nil || !strings.Contains(err.Error(), "unselected read boom") || strings.Contains(err3.String(), "no-slug") {
		t.Fatalf("unselected --project readErr = (%v, stderr=%q), want engine error without no-slug", err, err3.String())
	}
	if b, ok := readExactCapped(strings.NewReader("123456"), 5, 64); ok || b != nil {
		t.Fatalf("readExactCapped accepted grown input: (%q, %v)", string(b), ok)
	}
	if b, ok := readExactCapped(strings.NewReader("1234"), 5, 64); ok || b != nil {
		t.Fatalf("readExactCapped accepted truncated input: (%q, %v)", string(b), ok)
	}
}
