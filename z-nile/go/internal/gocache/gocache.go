// Package gocache classifies and safely prunes testlog data files from a Go build cache.
package gocache

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// TestLogMagic is the exact header written by Go's testing/internal/testdeps for testlog cache data files.
const TestLogMagic = "# test log\n"

// PruneOptions configures a Prune scan over a Go build cache directory.
type PruneOptions struct {
	Dir      string
	MinBytes int64
	DryRun   bool
}

// PruneResult summarizes a Go build cache testlog prune pass.
type PruneResult struct {
	Dir             string `json:"dir"`
	DryRun          bool   `json:"dry_run"`
	MinBytes        int64  `json:"min_bytes"`
	ShardsScanned   int    `json:"shards_scanned"`
	MatchedFiles    int64  `json:"matched_files"`
	MatchedBytes    int64  `json:"matched_bytes"`
	RemovedFiles    int64  `json:"removed_files"`
	RemovedBytes    int64  `json:"removed_bytes"`
	SkippedSymlinks int    `json:"skipped_symlinks"`
}

func isLowerHex(b byte) bool {
	return (b >= '0' && b <= '9') || (b >= 'a' && b <= 'f')
}

// IsShardName reports whether name is a two-digit lowercase hex Go cache shard directory.
func IsShardName(name string) bool {
	return len(name) == 2 && isLowerHex(name[0]) && isLowerHex(name[1])
}

// IsDataEntryName reports whether name is a 64-digit lowercase hex Go cache data entry ending in -d.
func IsDataEntryName(name string) bool {
	if len(name) != 66 || !strings.HasSuffix(name, "-d") {
		return false
	}
	for i := 0; i < 64; i++ {
		if !isLowerHex(name[i]) {
			return false
		}
	}
	return true
}

// HasTestLogMagic reports whether prefix begins with TestLogMagic.
func HasTestLogMagic(prefix []byte) bool {
	return bytes.HasPrefix(prefix, []byte(TestLogMagic))
}

func envLookup(environ []string, key string) string {
	prefix := key + "="
	for i := len(environ) - 1; i >= 0; i-- {
		if v, ok := strings.CutPrefix(environ[i], prefix); ok {
			return v
		}
	}
	return ""
}

// ResolveCacheDir returns the shared Go build cache path from environ, matching z-nile/lib/goenv.sh.
func ResolveCacheDir(environ []string) (string, error) {
	if v := strings.TrimSpace(envLookup(environ, "GOCACHE")); v != "" {
		if !filepath.IsAbs(v) {
			return "", fmt.Errorf("GOCACHE must be an absolute path: %q", v)
		}
		return filepath.Clean(v), nil
	}
	if v := strings.TrimSpace(envLookup(environ, "ZN_GOCACHE")); v != "" {
		if !filepath.IsAbs(v) {
			return "", fmt.Errorf("ZN_GOCACHE must be an absolute path: %q", v)
		}
		return filepath.Clean(v), nil
	}
	if v := strings.TrimSpace(envLookup(environ, "XDG_CACHE_HOME")); v != "" {
		if !filepath.IsAbs(v) {
			return "", fmt.Errorf("XDG_CACHE_HOME must be an absolute path: %q", v)
		}
		return filepath.Join(filepath.Clean(v), "zn", "go-build"), nil
	}
	if v := strings.TrimSpace(envLookup(environ, "HOME")); v != "" {
		if !filepath.IsAbs(v) {
			return "", fmt.Errorf("HOME must be an absolute path: %q", v)
		}
		return filepath.Join(filepath.Clean(v), ".cache", "zn", "go-build"), nil
	}
	return "", errors.New("cannot resolve Go cache dir: GOCACHE, ZN_GOCACHE, XDG_CACHE_HOME, and HOME are all unset")
}

// Prune scans opts.Dir for regular <64-hex>-d files starting with TestLogMagic and removes them unless opts.DryRun is set.
func Prune(ctx context.Context, opts PruneOptions) (PruneResult, error) {
	if opts.MinBytes < 0 {
		return PruneResult{}, fmt.Errorf("min-bytes must be >= 0, got %d", opts.MinBytes)
	}
	if strings.TrimSpace(opts.Dir) == "" {
		return PruneResult{}, errors.New("cache directory is empty")
	}
	if !filepath.IsAbs(opts.Dir) {
		return PruneResult{}, fmt.Errorf("cache directory must be absolute: %q", opts.Dir)
	}
	dir := filepath.Clean(opts.Dir)
	info, err := os.Lstat(dir)
	if err != nil {
		return PruneResult{}, fmt.Errorf("stat cache directory %s: %w", dir, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return PruneResult{}, fmt.Errorf("cache directory must not be a symlink: %s", dir)
	}
	if !info.IsDir() {
		return PruneResult{}, fmt.Errorf("cache directory is not a directory: %s", dir)
	}

	res := PruneResult{
		Dir:      dir,
		DryRun:   opts.DryRun,
		MinBytes: opts.MinBytes,
	}

	topEntries, err := os.ReadDir(dir)
	if err != nil {
		return res, fmt.Errorf("read cache directory %s: %w", dir, err)
	}
	for _, top := range topEntries {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		name := top.Name()
		if !IsShardName(name) {
			continue
		}
		shardPath := filepath.Join(dir, name)
		sinfo, err := os.Lstat(shardPath)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return res, fmt.Errorf("lstat shard %s: %w", shardPath, err)
		}
		if sinfo.Mode()&os.ModeSymlink != 0 {
			res.SkippedSymlinks++
			continue
		}
		if !sinfo.IsDir() {
			continue
		}
		res.ShardsScanned++

		entries, err := os.ReadDir(shardPath)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return res, fmt.Errorf("read shard %s: %w", shardPath, err)
		}
		for i, ent := range entries {
			if i%256 == 0 {
				if err := ctx.Err(); err != nil {
					return res, err
				}
			}
			ename := ent.Name()
			if !IsDataEntryName(ename) {
				continue
			}
			entryPath := filepath.Join(shardPath, ename)
			einfo, err := os.Lstat(entryPath)
			if err != nil {
				if errors.Is(err, os.ErrNotExist) {
					continue
				}
				return res, fmt.Errorf("lstat entry %s: %w", entryPath, err)
			}
			if einfo.Mode()&os.ModeSymlink != 0 {
				res.SkippedSymlinks++
				continue
			}
			if !einfo.Mode().IsRegular() || einfo.Size() < opts.MinBytes {
				continue
			}

			size, isLog, err := readTestLogHeader(entryPath, opts.MinBytes)
			if err != nil {
				if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ELOOP) {
					if errors.Is(err, syscall.ELOOP) {
						res.SkippedSymlinks++
					}
					continue
				}
				return res, fmt.Errorf("inspect entry %s: %w", entryPath, err)
			}
			if !isLog {
				continue
			}

			res.MatchedFiles++
			res.MatchedBytes += size
			if opts.DryRun {
				continue
			}
			if err := os.Remove(entryPath); err != nil {
				if errors.Is(err, os.ErrNotExist) {
					continue
				}
				return res, fmt.Errorf("remove entry %s: %w", entryPath, err)
			}
			res.RemovedFiles++
			res.RemovedBytes += size
		}
	}
	return res, nil
}

func readTestLogHeader(path string, minBytes int64) (int64, bool, error) {
	f, err := os.OpenFile(path, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return 0, false, err
	}
	defer f.Close()

	st, err := f.Stat()
	if err != nil {
		return 0, false, err
	}
	if !st.Mode().IsRegular() || st.Size() < minBytes {
		return 0, false, nil
	}
	var buf [len(TestLogMagic)]byte
	n, err := io.ReadFull(f, buf[:])
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return 0, false, err
	}
	if n < len(TestLogMagic) || !HasTestLogMagic(buf[:n]) {
		return 0, false, nil
	}
	return st.Size(), true, nil
}
