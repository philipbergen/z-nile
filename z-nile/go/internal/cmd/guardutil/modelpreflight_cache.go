package guardutil

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"znile/internal/fsx"
)

const (
	preflightCacheVersion  = 1
	preflightCacheMaxBytes = 256 * 1024
)

type preflightCacheEntry struct {
	Version   int    `json:"version"`
	CLI       string `json:"cli"`
	Bin       string `json:"bin"`
	Key       string `json:"key"`
	CreatedAt int64  `json:"created_at"`
	Stdout    string `json:"stdout"`
}

func envLookupLast(env []string, key string) string {
	prefix := key + "="
	val := ""
	for _, kv := range env {
		if strings.HasPrefix(kv, prefix) {
			val = kv[len(prefix):]
		}
	}
	return val
}

func preflightCacheDir(env []string) string {
	src := env
	if src == nil {
		src = os.Environ()
	}
	if envLookupLast(src, "ZN_MODEL_PREFLIGHT_CACHE") == "off" {
		return ""
	}
	if raw := envLookupLast(src, "ZN_MODEL_PREFLIGHT_CACHE_DIR"); raw != "" {
		trimmed := strings.TrimRight(raw, "/")
		if trimmed == "" || !filepath.IsAbs(trimmed) {
			return ""
		}
		return trimmed
	}
	if envLookupLast(src, "PICKMAN_TEST_JAIL") != "" {
		return ""
	}
	if xdg := strings.TrimRight(envLookupLast(src, "XDG_CACHE_HOME"), "/"); xdg != "" && filepath.IsAbs(xdg) {
		return filepath.Join(xdg, "zn", "model-preflight")
	}
	if home := strings.TrimRight(envLookupLast(src, "HOME"), "/"); home != "" && filepath.IsAbs(home) {
		return filepath.Join(strings.TrimRight(home, "/"), ".cache", "zn", "model-preflight")
	}
	return ""
}

func probeCacheKey(cliName, bin string, args []string, size, modNano int64) string {
	payload := "v1\x00" + cliName + "\x00" + strings.Join(args, "\x00") + "\x00" + bin + "\x00" + strconv.FormatInt(size, 10) + "\x00" + strconv.FormatInt(modNano, 10)
	sum := sha256.Sum256([]byte(payload))
	return hex.EncodeToString(sum[:])
}

func parsePreflightCache(data []byte, cliName, bin, key string, now time.Time) (string, bool) {
	var entry preflightCacheEntry
	if err := json.Unmarshal(data, &entry); err != nil {
		return "", false
	}
	if entry.Version != preflightCacheVersion || entry.CLI != cliName || entry.Bin != bin || entry.Key != key || entry.CreatedAt <= 0 {
		return "", false
	}
	age := now.Sub(time.Unix(0, entry.CreatedAt))
	if age < 0 || age >= PreflightCacheTTL {
		return "", false
	}
	if entry.Stdout == "" {
		return "", false
	}
	if _, err := ParseCatalog(cliName, entry.Stdout); err != nil {
		return "", false
	}
	return entry.Stdout, true
}

func isRealDirNoFollow(dir string) bool {
	st, err := os.Lstat(dir)
	return err == nil && st.IsDir() && st.Mode()&os.ModeSymlink == 0
}

func skipSafeDirCheck(d string) bool {
	return d == "" || d == "/" || d == "." || d == "/tmp" || d == "/var"
}

func preflightDirSafe(dir string) bool {
	dir = strings.TrimRight(dir, "/")
	if dir == "" {
		return false
	}
	p1 := filepath.Dir(dir)
	p2 := filepath.Dir(p1)
	for _, d := range []string{p2, p1, dir} {
		if skipSafeDirCheck(d) {
			continue
		}
		if !isRealDirNoFollow(d) {
			return false
		}
	}
	return true
}

func ensureSafePreflightDirs(dir string) bool {
	dir = strings.TrimRight(dir, "/")
	if dir == "" {
		return false
	}
	p1 := filepath.Dir(dir)
	p2 := filepath.Dir(p1)
	p3 := filepath.Dir(p2)
	if !skipSafeDirCheck(p3) {
		if st, err := os.Lstat(p3); err == nil {
			if st.Mode()&os.ModeSymlink != 0 || !st.IsDir() {
				return false
			}
		} else {
			_ = os.Mkdir(p3, 0o700)
		}
	}
	for _, d := range []string{p2, p1, dir} {
		if skipSafeDirCheck(d) {
			continue
		}
		st, err := os.Lstat(d)
		if err == nil {
			if st.Mode()&os.ModeSymlink != 0 || !st.IsDir() {
				return false
			}
			continue
		}
		if mkErr := os.Mkdir(d, 0o700); mkErr != nil {
			if !isRealDirNoFollow(d) {
				return false
			}
		}
		if !isRealDirNoFollow(d) {
			return false
		}
	}
	return true
}

func readPreflightCache(cacheDir, cliName, bin string, args []string, now time.Time) (string, bool) {
	if !preflightDirSafe(cacheDir) {
		return "", false
	}
	binSt, err := os.Stat(bin)
	if err != nil || binSt.IsDir() {
		return "", false
	}
	key := probeCacheKey(cliName, bin, args, binSt.Size(), binSt.ModTime().UnixNano())
	path := filepath.Join(cacheDir, key+".json")
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() > preflightCacheMaxBytes {
		return "", false
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return "", false
	}
	defer f.Close()
	fst, err := f.Stat()
	if err != nil || !fst.Mode().IsRegular() || fst.Size() > preflightCacheMaxBytes {
		return "", false
	}
	data, err := io.ReadAll(io.LimitReader(f, preflightCacheMaxBytes+1))
	if err != nil || len(data) > preflightCacheMaxBytes {
		return "", false
	}
	return parsePreflightCache(data, cliName, bin, key, now)
}

func writePreflightCache(cacheDir, cliName, bin string, args []string, stdout string, now time.Time) error {
	if !ensureSafePreflightDirs(cacheDir) {
		return fmt.Errorf("model-preflight cache dir %s is not a safe real directory", cacheDir)
	}
	binSt, err := os.Stat(bin)
	if err != nil {
		return err
	}
	key := probeCacheKey(cliName, bin, args, binSt.Size(), binSt.ModTime().UnixNano())
	entry := preflightCacheEntry{
		Version:   preflightCacheVersion,
		CLI:       cliName,
		Bin:       bin,
		Key:       key,
		CreatedAt: now.UnixNano(),
		Stdout:    stdout,
	}
	data, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	return fsx.ReplaceFile(filepath.Join(cacheDir, key+".json"), data, 0o600)
}
