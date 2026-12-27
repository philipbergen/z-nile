package tributarydesc

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"znile/internal/fsx"
	td "znile/internal/tributarydesc"
)

const staleLockAge = 5 * time.Minute

var errSymlink = errors.New("refusing symlinked cache path")

func checkNoSymlink(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%w: %s", errSymlink, path)
	}
	return nil
}

func ensureCacheDir(cacheBase, project string) (string, error) {
	if err := td.ValidateName(project); err != nil {
		return "", err
	}
	if err := checkNoSymlink(cacheBase); err != nil {
		return "", err
	}
	if err := os.MkdirAll(cacheBase, 0o755); err != nil {
		return "", err
	}
	projDir := filepath.Join(cacheBase, project)
	if err := checkNoSymlink(projDir); err != nil {
		return "", err
	}
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		return "", err
	}
	return projDir, nil
}

func cachePath(cacheBase, project, tributary string) (string, error) {
	if err := td.ValidateName(project); err != nil {
		return "", err
	}
	if err := td.ValidateName(tributary); err != nil {
		return "", err
	}
	return filepath.Join(cacheBase, project, tributary+".json"), nil
}

func readCache(cacheBase, project, tributary string) (*td.CacheEntry, error) {
	if err := checkNoSymlink(cacheBase); err != nil {
		return nil, err
	}
	projDir := filepath.Join(cacheBase, project)
	if err := checkNoSymlink(projDir); err != nil {
		return nil, err
	}
	p, err := cachePath(cacheBase, project, tributary)
	if err != nil {
		return nil, err
	}
	if err := checkNoSymlink(p); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(p)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	return td.ParseCacheEntry(data)
}

func writeCache(cacheBase string, entry td.CacheEntry) error {
	projDir, err := ensureCacheDir(cacheBase, entry.Project)
	if err != nil {
		return err
	}
	if err := td.ValidateName(entry.Tributary); err != nil {
		return err
	}
	p := filepath.Join(projDir, entry.Tributary+".json")
	if err := checkNoSymlink(p); err != nil {
		return err
	}
	data, err := json.MarshalIndent(entry, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return fsx.ReplaceFile(p, data, 0o644)
}

func acquireLock(cacheBase, project, tributary string, now time.Time) (unlock func(), acquired bool, err error) {
	projDir, err := ensureCacheDir(cacheBase, project)
	if err != nil {
		return nil, false, err
	}
	if err := td.ValidateName(tributary); err != nil {
		return nil, false, err
	}
	lockPath := filepath.Join(projDir, tributary+".lock")
	if err := checkNoSymlink(lockPath); err != nil {
		return nil, false, err
	}
	for attempt := 0; attempt < 2; attempt++ {
		f, oerr := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if oerr == nil {
			_, _ = fmt.Fprintf(f, "%d\n", os.Getpid())
			_ = f.Close()
			return func() { _ = os.Remove(lockPath) }, true, nil
		}
		if !errors.Is(oerr, fs.ErrExist) {
			return nil, false, oerr
		}
		info, serr := os.Lstat(lockPath)
		if serr != nil {
			if errors.Is(serr, fs.ErrNotExist) {
				continue
			}
			return nil, false, serr
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, false, fmt.Errorf("%w: %s", errSymlink, lockPath)
		}
		if now.Sub(info.ModTime()) <= staleLockAge {
			return nil, false, nil
		}
		_ = os.Remove(lockPath)
	}
	return nil, false, nil
}
