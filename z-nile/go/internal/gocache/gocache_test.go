package gocache_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"znile/internal/gocache"
)

func hexEntry(prefix string, fill byte, suffix string) string {
	var b strings.Builder
	b.WriteString(prefix)
	for b.Len() < 64 {
		b.WriteByte(fill)
	}
	b.WriteString(suffix)
	return b.String()
}

func writeFixtureFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestIsShardName(t *testing.T) {
	t.Parallel()
	for _, want := range []string{"00", "0a", "9f", "ab", "ff"} {
		if !gocache.IsShardName(want) {
			t.Errorf("IsShardName(%q) = false, want true", want)
		}
	}
	for _, bad := range []string{"", "0", "000", "0A", "FF", "zz", "0g", "..", "0/"} {
		if gocache.IsShardName(bad) {
			t.Errorf("IsShardName(%q) = true, want false", bad)
		}
	}
}

func TestIsDataEntryName(t *testing.T) {
	t.Parallel()
	valid := hexEntry("01ab", 'f', "-d")
	if !gocache.IsDataEntryName(valid) {
		t.Errorf("IsDataEntryName(%q) = false, want true", valid)
	}
	for _, bad := range []string{
		"",
		hexEntry("01ab", 'f', "-a"),
		hexEntry("01AB", 'f', "-d"),
		hexEntry("01ag", 'f', "-d"),
		strings.Repeat("a", 63) + "-d",
		strings.Repeat("a", 65) + "-d",
		strings.Repeat("a", 64),
	} {
		if gocache.IsDataEntryName(bad) {
			t.Errorf("IsDataEntryName(%q) = true, want false", bad)
		}
	}
}

func TestHasTestLogMagic(t *testing.T) {
	t.Parallel()
	if !gocache.HasTestLogMagic([]byte(gocache.TestLogMagic)) {
		t.Error("exact TestLogMagic should match")
	}
	if !gocache.HasTestLogMagic([]byte(gocache.TestLogMagic + "stat /tmp/x\n")) {
		t.Error("TestLogMagic prefix should match")
	}
	for _, bad := range []string{"", "# test log", "# test lo", "# test log\r\n", "!<arch>\n", "v1 action\n"} {
		if gocache.HasTestLogMagic([]byte(bad)) {
			t.Errorf("HasTestLogMagic(%q) = true, want false", bad)
		}
	}
}

func TestResolveCacheDir(t *testing.T) {
	t.Parallel()
	t.Run("precedence", func(t *testing.T) {
		t.Parallel()
		got, err := gocache.ResolveCacheDir([]string{
			"GOCACHE=/a/go",
			"ZN_GOCACHE=/b/zn",
			"XDG_CACHE_HOME=/c/xdg",
			"HOME=/d/home",
		})
		if err != nil || got != "/a/go" {
			t.Fatalf("got (%q, %v), want (/a/go, nil)", got, err)
		}
		got, err = gocache.ResolveCacheDir([]string{
			"ZN_GOCACHE=/b/zn",
			"XDG_CACHE_HOME=/c/xdg",
			"HOME=/d/home",
		})
		if err != nil || got != "/b/zn" {
			t.Fatalf("got (%q, %v), want (/b/zn, nil)", got, err)
		}
		got, err = gocache.ResolveCacheDir([]string{
			"XDG_CACHE_HOME=/c/xdg",
			"HOME=/d/home",
		})
		if err != nil || got != "/c/xdg/zn/go-build" {
			t.Fatalf("got (%q, %v), want (/c/xdg/zn/go-build, nil)", got, err)
		}
		got, err = gocache.ResolveCacheDir([]string{"HOME=/d/home"})
		if err != nil || got != "/d/home/.cache/zn/go-build" {
			t.Fatalf("got (%q, %v), want (/d/home/.cache/zn/go-build, nil)", got, err)
		}
	})

	t.Run("duplicate keys use last value", func(t *testing.T) {
		t.Parallel()
		got, err := gocache.ResolveCacheDir([]string{"GOCACHE=/old", "GOCACHE=/new"})
		if err != nil || got != "/new" {
			t.Fatalf("got (%q, %v), want (/new, nil)", got, err)
		}
		got, err = gocache.ResolveCacheDir([]string{"GOCACHE=/old", "GOCACHE=", "HOME=/h"})
		if err != nil || got != "/h/.cache/zn/go-build" {
			t.Fatalf("got (%q, %v), want (/h/.cache/zn/go-build, nil)", got, err)
		}
	})

	t.Run("refuses relative and unset", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			env  []string
			want string
		}{
			{[]string{"GOCACHE=rel/path"}, "GOCACHE"},
			{[]string{"ZN_GOCACHE=rel/zn"}, "ZN_GOCACHE"},
			{[]string{"XDG_CACHE_HOME=rel/xdg"}, "XDG_CACHE_HOME"},
			{[]string{"HOME=rel/home"}, "HOME"},
			{[]string{}, "GOCACHE"},
		} {
			if _, err := gocache.ResolveCacheDir(tc.env); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("ResolveCacheDir(%v) err = %v, want error naming %q", tc.env, err, tc.want)
			}
		}
	})
}

func TestPruneValidation(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	realDir := filepath.Join(base, "real")
	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatal(err)
	}
	symDir := filepath.Join(base, "sym")
	if err := os.Symlink(realDir, symDir); err != nil {
		t.Fatal(err)
	}
	filePath := filepath.Join(base, "file")
	writeFixtureFile(t, filePath, "not a dir\n")

	for _, tc := range []struct {
		name string
		opts gocache.PruneOptions
	}{
		{"empty dir", gocache.PruneOptions{Dir: ""}},
		{"relative dir", gocache.PruneOptions{Dir: "relative/cache"}},
		{"missing dir", gocache.PruneOptions{Dir: filepath.Join(base, "missing")}},
		{"symlink dir", gocache.PruneOptions{Dir: symDir}},
		{"file dir", gocache.PruneOptions{Dir: filePath}},
		{"negative min bytes", gocache.PruneOptions{Dir: realDir, MinBytes: -1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, err := gocache.Prune(context.Background(), tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}

func TestPruneRulesAndSafety(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	cacheDir := filepath.Join(base, "cache")
	outside := filepath.Join(base, "outside")

	shard00 := filepath.Join(cacheDir, "00")
	shardFF := filepath.Join(cacheDir, "ff")
	nonShard := filepath.Join(cacheDir, "zz")
	outsideShard := filepath.Join(outside, "0a")
	outsideFile := filepath.Join(outside, "target-d")

	exactContent := gocache.TestLogMagic + strings.Repeat("e", 39) // 50 bytes
	belowContent := gocache.TestLogMagic + strings.Repeat("b", 38) // 49 bytes
	shortContent := "# test lo"
	compiledContent := "!<arch>\ncompiled-object"
	actionContent := "v1 action entry\n"

	exactLog := filepath.Join(shard00, hexEntry("00", '1', "-d"))
	belowLog := filepath.Join(shard00, hexEntry("00", '2', "-d"))
	shortFile := filepath.Join(shard00, hexEntry("00", '3', "-d"))
	compiledFile := filepath.Join(shard00, hexEntry("00", '4', "-d"))
	actionFile := filepath.Join(shard00, hexEntry("00", '5', "-a"))
	symData := filepath.Join(shard00, hexEntry("00", '6', "-d"))
	fifoFile := filepath.Join(shard00, hexEntry("00", '7', "-d"))
	nonShardLog := filepath.Join(nonShard, hexEntry("zz", '8', "-d"))
	ffLog := filepath.Join(shardFF, hexEntry("ff", '9', "-d"))
	outsideShardLog := filepath.Join(outsideShard, hexEntry("0a", 'c', "-d"))
	symShard := filepath.Join(cacheDir, "0a")
	readme := filepath.Join(cacheDir, "README")
	trim := filepath.Join(cacheDir, "trim.txt")

	writeFixtureFile(t, exactLog, exactContent)
	writeFixtureFile(t, belowLog, belowContent)
	writeFixtureFile(t, shortFile, shortContent)
	writeFixtureFile(t, compiledFile, compiledContent)
	writeFixtureFile(t, actionFile, actionContent)
	writeFixtureFile(t, nonShardLog, exactContent)
	writeFixtureFile(t, ffLog, exactContent)
	writeFixtureFile(t, outsideFile, exactContent)
	writeFixtureFile(t, outsideShardLog, exactContent)
	writeFixtureFile(t, readme, "Go build cache\n")
	writeFixtureFile(t, trim, "1700000000\n")
	if err := os.Symlink(outsideFile, symData); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outsideShard, symShard); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(fifoFile, 0o600); err != nil {
		t.Fatalf("mkfifo: %v", err)
	}

	// Dry-run at exact boundary 50 bytes matches exactLog and ffLog (2 files, 100 bytes).
	dry, err := gocache.Prune(context.Background(), gocache.PruneOptions{
		Dir:      cacheDir,
		MinBytes: 50,
		DryRun:   true,
	})
	if err != nil {
		t.Fatalf("dry-run Prune: %v", err)
	}
	if !dry.DryRun || dry.ShardsScanned != 2 || dry.MatchedFiles != 2 || dry.MatchedBytes != 100 || dry.RemovedFiles != 0 || dry.RemovedBytes != 0 || dry.SkippedSymlinks != 2 {
		t.Fatalf("unexpected dry-run result: %+v", dry)
	}
	if _, err := os.Stat(exactLog); err != nil {
		t.Fatalf("dry-run removed %s: %v", exactLog, err)
	}

	// Apply at 50 bytes removes only exactLog and ffLog.
	res, err := gocache.Prune(context.Background(), gocache.PruneOptions{
		Dir:      cacheDir,
		MinBytes: 50,
		DryRun:   false,
	})
	if err != nil {
		t.Fatalf("apply Prune: %v", err)
	}
	if res.MatchedFiles != 2 || res.MatchedBytes != 100 || res.RemovedFiles != 2 || res.RemovedBytes != 100 || res.SkippedSymlinks != 2 {
		t.Fatalf("unexpected apply result: %+v", res)
	}
	for _, gone := range []string{exactLog, ffLog} {
		if _, err := os.Lstat(gone); !os.IsNotExist(err) {
			t.Errorf("expected %s removed, err=%v", gone, err)
		}
	}
	for _, keep := range []string{belowLog, shortFile, compiledFile, actionFile, symData, fifoFile, nonShardLog, outsideFile, outsideShardLog, symShard, readme, trim} {
		if _, err := os.Lstat(keep); err != nil {
			t.Errorf("expected %s preserved, err=%v", keep, err)
		}
	}
}

func TestPruneContextCancelled(t *testing.T) {
	t.Parallel()
	cacheDir := t.TempDir()
	logFile := filepath.Join(cacheDir, "00", hexEntry("00", '1', "-d"))
	writeFixtureFile(t, logFile, gocache.TestLogMagic+"data\n")

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	res, err := gocache.Prune(ctx, gocache.PruneOptions{Dir: cacheDir})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	if res.RemovedFiles != 0 {
		t.Fatalf("expected 0 removed files on canceled ctx, got %+v", res)
	}
	if _, statErr := os.Stat(logFile); statErr != nil {
		t.Fatalf("canceled prune deleted %s: %v", logFile, statErr)
	}
}
