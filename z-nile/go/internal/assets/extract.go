package assets

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// This file is where a standalone zn app puts its page (c0524, f0480 AC5): only app/index.html and app/live.js, under
// <cache>/zn/<asset-id>/z-nile/app/, in folders only the user can enter, files only the user can read, and never through a
// link, a foreign folder or one that group or others can write. No other command writes to the cache.

// ownerOf is the seam the ownership rule is tested through: a test cannot make a file another user's without root.
var ownerOf = func(fi os.FileInfo) (int, bool) {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, false
	}
	return int(st.Uid), true
}

// appNames are the only files ExtractApp writes.
var appNames = []string{"index.html", "live.js"}

// CacheFolder is the folder that holds zn's cache: ZN_CACHE when set (it must be absolute), else XDG_CACHE_HOME when it is
// absolute and a folder the user owns that group and others cannot write, else $HOME/.cache (HOME set and absolute).
func CacheFolder(env []string) (string, error) {
	get := func(k string) string {
		v := ""
		for _, e := range env {
			if s, ok := strings.CutPrefix(e, k+"="); ok {
				v = s
			}
		}
		return v
	}
	if v := get("ZN_CACHE"); v != "" {
		if !filepath.IsAbs(v) {
			return "", fmt.Errorf("ZN_CACHE is %q: it must be an absolute path", v)
		}
		return filepath.Clean(v), nil
	}
	if v := get("XDG_CACHE_HOME"); filepath.IsAbs(v) && ownedFolder(v, os.Getuid()) {
		return filepath.Clean(v), nil
	}
	switch h := get("HOME"); {
	case h == "":
		return "", errors.New("HOME is not set, so zn has no cache folder: set HOME, or set ZN_CACHE to an absolute folder")
	case !filepath.IsAbs(h):
		return "", fmt.Errorf("HOME is %q: it must be an absolute path (or set ZN_CACHE to an absolute folder)", h)
	default:
		return filepath.Join(h, ".cache"), nil
	}
}

// ownedFolder: dir is a folder (a link to one counts: the user chose it) the user owns, that group and others cannot write.
func ownedFolder(dir string, uid int) bool {
	fi, err := os.Stat(dir)
	if err != nil || !fi.IsDir() || fi.Mode().Perm()&0o022 != 0 {
		return false
	}
	owner, ok := ownerOf(fi)
	return ok && owner == uid
}

// CheckPrivateDir refuses path unless it is a real folder (not a link) that uid owns and nobody else can read, enter or
// write (mode & 0o077 == 0). The error names the path and the rule.
func CheckPrivateDir(path string, uid int) error {
	fi, err := os.Lstat(path)
	if err != nil {
		return fmt.Errorf("assets: %s: %w", path, err)
	}
	switch {
	case fi.Mode()&os.ModeSymlink != 0:
		return fmt.Errorf("assets: %s is a symbolic link: zn will not write through a link", path)
	case !fi.IsDir():
		return fmt.Errorf("assets: %s is not a folder", path)
	}
	if owner, ok := ownerOf(fi); !ok || owner != uid {
		return fmt.Errorf("assets: %s is owned by user %d, not by you (user %d): remove it, or set ZN_CACHE to a private folder", path, owner, uid)
	}
	if fi.Mode().Perm()&0o077 != 0 {
		return fmt.Errorf("assets: %s has mode %04o: group and others must have no access (chmod 700 %s, or set ZN_CACHE to a private folder)", path, uint32(fi.Mode().Perm()), path)
	}
	return nil
}

// ExtractApp writes app/index.html and app/live.js from the embedded files into <cacheRoot>/zn/<AssetID()>/z-nile/app/
// and returns <cacheRoot>/zn/<AssetID()> (the ExtraRoot web.Pages serves from). Every folder it makes is 0700 and every
// file 0600; every folder above the cache must be uid's or root's and not writable by group or others (unless sticky,
// when the folder below it must be uid's or root's), and every folder and file in it must be private and uid's.
func ExtractApp(cacheRoot string, uid int) (string, error) {
	if !HasEmbedded() {
		return "", errors.New("assets: this zn carries no app files: run zn app inside a z-nile checkout, or build zn with z-nile/lib/znbuild.sh")
	}
	if !filepath.IsAbs(cacheRoot) {
		return "", fmt.Errorf("assets: the cache folder %q must be an absolute path", cacheRoot)
	}
	content := map[string][]byte{}
	for _, n := range appNames {
		b, ok := AppFile(n)
		if !ok {
			return "", fmt.Errorf("assets: this zn carries no app/%s: rebuild it with z-nile/lib/znbuild.sh", n)
		}
		content[n] = b
	}
	if err := mkdir700All(cacheRoot); err != nil {
		return "", fmt.Errorf("assets: the cache folder %s: %w", cacheRoot, err)
	}
	real, err := filepath.EvalSymlinks(cacheRoot)
	if err != nil {
		return "", fmt.Errorf("assets: the cache folder %s: %w", cacheRoot, err)
	}
	if err := checkAbove(real, uid); err != nil {
		return "", err
	}
	root := filepath.Join(real, "zn", AssetID())
	app := filepath.Join(root, "z-nile", "app")
	for _, d := range []string{filepath.Join(real, "zn"), root, filepath.Join(root, "z-nile"), app} {
		if err := os.Mkdir(d, 0o700); err == nil {
			if err := os.Chmod(d, 0o700); err != nil { // the umask may have taken bits we never gave
				return "", fmt.Errorf("assets: %s: %w", d, err)
			}
		} else if !errors.Is(err, fs.ErrExist) {
			return "", fmt.Errorf("assets: %s: %w", d, err)
		}
		if err := CheckPrivateDir(d, uid); err != nil {
			return "", err
		}
	}
	for _, n := range appNames {
		if err := writePrivate(filepath.Join(app, n), content[n], uid); err != nil {
			return "", err
		}
	}
	return root, nil
}

// checkAbove vets dir and every folder above it, up to /: each must be uid's or root's, and not writable by group or
// others unless it is sticky and the folder below it on the way is uid's or root's.
func checkAbove(dir string, uid int) error {
	child := ""
	for d := dir; ; d = filepath.Dir(d) {
		fi, err := os.Lstat(d)
		if err != nil {
			return fmt.Errorf("assets: %s: %w", d, err)
		}
		if fi.Mode()&os.ModeSymlink != 0 || !fi.IsDir() {
			return fmt.Errorf("assets: %s is not a folder: set ZN_CACHE to a private folder", d)
		}
		owner, ok := ownerOf(fi)
		if !ok || (owner != uid && owner != 0) {
			return fmt.Errorf("assets: %s is owned by user %d, not by you (user %d) or root: set ZN_CACHE to a private folder", d, owner, uid)
		}
		if fi.Mode().Perm()&0o022 != 0 {
			if fi.Mode()&os.ModeSticky == 0 {
				return fmt.Errorf("assets: %s is writable by group or others (%04o), so someone else could replace the cache below it: chmod go-w %s, or set ZN_CACHE to a private folder", d, uint32(fi.Mode().Perm()), d)
			}
			// when the cache folder itself is sticky (/tmp), zn/ below it is made and checked as the user's
			if child != "" {
				cfi, err := os.Lstat(child)
				if err != nil {
					return fmt.Errorf("assets: %s: %w", child, err)
				}
				if cuid, ok := ownerOf(cfi); !ok || (cuid != uid && cuid != 0) {
					return fmt.Errorf("assets: %s is sticky and writable by others, and %s below it is owned by user %d, not by you or root: set ZN_CACHE to a private folder", d, child, cuid)
				}
			}
		}
		if d == filepath.Dir(d) {
			return nil
		}
		child = d
	}
}

// mkdir700All makes dir and its missing parents, each 0700 whatever the umask. A folder that exists is left as it is.
func mkdir700All(dir string) error {
	if fi, err := os.Stat(dir); err == nil {
		if !fi.IsDir() {
			return fmt.Errorf("%s is not a folder", dir)
		}
		return nil
	}
	if parent := filepath.Dir(dir); parent != dir {
		if err := mkdir700All(parent); err != nil {
			return err
		}
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return nil
		}
		return err
	}
	return os.Chmod(dir, 0o700)
}

// writePrivate makes path hold exactly b, mode 0600. A file already there must be a regular, private, single-linked file
// of uid's; when it already holds b it is left alone, else it is replaced by a rename from a new file beside it.
func writePrivate(path string, b []byte, uid int) error {
	if fi, err := os.Lstat(path); err == nil {
		if err := checkPrivateFile(path, fi, uid); err != nil {
			return err
		}
		if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, b) {
			return nil
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("assets: %s: %w", path, err)
	}
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return fmt.Errorf("assets: %s: %w", path, err)
	}
	tmp := f.Name()
	fail := func(err error) error {
		f.Close()
		os.Remove(tmp)
		return fmt.Errorf("assets: %s: %w", path, err)
	}
	if err := f.Chmod(0o600); err != nil {
		return fail(err)
	}
	if _, err := f.Write(b); err != nil {
		return fail(err)
	}
	if err := f.Sync(); err != nil {
		return fail(err)
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("assets: %s: %w", path, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("assets: %s: %w", path, err)
	}
	return nil
}

// checkPrivateFile refuses a file that is a link, not regular, another user's, hard-linked or open to group or others.
func checkPrivateFile(path string, fi os.FileInfo, uid int) error {
	switch {
	case fi.Mode()&os.ModeSymlink != 0:
		return fmt.Errorf("assets: %s is a symbolic link: zn will not write through a link", path)
	case !fi.Mode().IsRegular():
		return fmt.Errorf("assets: %s is not a regular file", path)
	}
	if owner, ok := ownerOf(fi); !ok || owner != uid {
		return fmt.Errorf("assets: %s is owned by user %d, not by you (user %d)", path, owner, uid)
	}
	if st, ok := fi.Sys().(*syscall.Stat_t); ok && st.Nlink != 1 {
		return fmt.Errorf("assets: %s has %d hard links: its other names could change it", path, st.Nlink)
	}
	if fi.Mode().Perm()&0o077 != 0 {
		return fmt.Errorf("assets: %s has mode %04o: group and others must have no access", path, uint32(fi.Mode().Perm()))
	}
	return nil
}
