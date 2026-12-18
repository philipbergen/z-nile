package guardutil

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"znile/internal/wrapper"
)

const (
	maxWrapperSymlinkHops = 16
	wrapperHeadBytes      = 4096
	refusalWrapper        = "resolves to a z-nile wrapper (refusing to recurse)"
	refusalBare           = "must be a path, not a bare command name (refusing to recurse)"
	refusalSymlinkLoop    = "symlink loop or too many symlinks (refusing to recurse)"
)

// IsWrapperBinDir reports whether dir identifies a z-nile/bin wrapper directory by path, symlink target, or sibling Go wrap package.
func IsWrapperBinDir(dir string) bool {
	if dir == "" {
		return false
	}
	if wrapper.IsWrapperDirPath(dir) {
		return true
	}
	absDir := dir
	if abs, err := filepath.Abs(dir); err == nil && abs != "" {
		absDir = abs
	}
	if wrapper.IsWrapperDirPath(absDir) || IsFile(filepath.Join(absDir, "..", "go", "internal", "cmd", "wrap", "wrap.go")) {
		return true
	}
	if resolved, err := filepath.EvalSymlinks(absDir); err == nil && resolved != "" {
		if wrapper.IsWrapperDirPath(resolved) || IsFile(filepath.Join(resolved, "..", "go", "internal", "cmd", "wrap", "wrap.go")) {
			return true
		}
	}
	return false
}

func isSymlinkLoopErr(err error) bool {
	if err == nil {
		return false
	}
	return errors.Is(err, syscall.ELOOP) || strings.Contains(err.Error(), "too many links")
}

func hasWrapperScript(path string) (bool, bool) {
	f, err := os.Open(path)
	if err != nil {
		return false, isSymlinkLoopErr(err)
	}
	defer func() { _ = f.Close() }()
	buf := make([]byte, wrapperHeadBytes)
	n, err := io.ReadFull(f, buf)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return false, isSymlinkLoopErr(err)
	}
	return wrapper.HasWrapperMarker(buf[:n]), false
}

// CheckWrapperTool returns a non-empty refusal reason when toolPath (anchored to baseDir) is a bare name, wrapper, or symlink loop.
func CheckWrapperTool(baseDir, toolPath string) string {
	if toolPath == "" {
		return ""
	}
	if wrapper.IsBareCommand(toolPath) {
		return refusalBare
	}
	cur := toolPath
	if !filepath.IsAbs(cur) {
		if baseDir != "" {
			cur = filepath.Join(baseDir, cur)
		} else if abs, err := filepath.Abs(cur); err == nil && abs != "" {
			cur = abs
		}
	}
	if wrapper.IsWrapperToolPath(toolPath) || wrapper.IsWrapperToolPath(cur) {
		return refusalWrapper
	}
	for hops := 0; ; {
		if wrapper.IsWrapperToolPath(cur) || IsWrapperBinDir(filepath.Dir(cur)) {
			return refusalWrapper
		}
		st, err := os.Lstat(cur)
		if err != nil {
			if isSymlinkLoopErr(err) {
				return refusalSymlinkLoop
			}
			break
		}
		if st.Mode()&os.ModeSymlink == 0 {
			break
		}
		hops++
		if hops > maxWrapperSymlinkHops {
			return refusalSymlinkLoop
		}
		link, err := os.Readlink(cur)
		if err != nil {
			if isSymlinkLoopErr(err) {
				return refusalSymlinkLoop
			}
			break
		}
		if filepath.IsAbs(link) {
			cur = link
		} else {
			parent := filepath.Dir(cur)
			if physParent, perr := filepath.EvalSymlinks(parent); perr == nil && physParent != "" {
				parent = physParent
			}
			cur = filepath.Join(parent, link)
		}
	}
	if resolved, err := filepath.EvalSymlinks(cur); err != nil {
		if isSymlinkLoopErr(err) {
			return refusalSymlinkLoop
		}
	} else if resolved != "" {
		if wrapper.IsWrapperToolPath(resolved) || IsWrapperBinDir(filepath.Dir(resolved)) {
			return refusalWrapper
		}
		cur = resolved
	}
	if isWrap, loop := hasWrapperScript(cur); loop {
		return refusalSymlinkLoop
	} else if isWrap {
		return refusalWrapper
	}
	return ""
}

// IsWrapperTool reports whether path resolves to a z-nile wrapper, bare command name, or symlink loop.
func IsWrapperTool(path string) bool {
	return CheckWrapperTool("", path) != ""
}

// ResolveRealBinInDir returns the first executable non-wrapper binary named name on pathEnv (relative entries under baseDir), or "".
func ResolveRealBinInDir(baseDir, name, pathEnv string) string {
	if name == "" || pathEnv == "" {
		return ""
	}
	for _, dir := range filepath.SplitList(pathEnv) {
		if dir == "" {
			dir = "."
		}
		if !filepath.IsAbs(dir) && baseDir != "" {
			dir = filepath.Join(baseDir, dir)
		}
		if IsWrapperBinDir(dir) {
			continue
		}
		cand := filepath.Join(dir, name)
		if CheckWrapperTool(baseDir, cand) != "" {
			continue
		}
		st, err := os.Stat(cand)
		if err != nil || st.IsDir() || st.Mode()&0o111 == 0 {
			continue
		}
		resolved := cand
		if realPath, err := filepath.EvalSymlinks(cand); err == nil && realPath != "" {
			if abs, aerr := filepath.Abs(realPath); aerr == nil {
				resolved = abs
			} else {
				resolved = realPath
			}
		} else if abs, aerr := filepath.Abs(cand); aerr == nil {
			resolved = abs
		}
		if CheckWrapperTool("", resolved) != "" {
			continue
		}
		return resolved
	}
	return ""
}
