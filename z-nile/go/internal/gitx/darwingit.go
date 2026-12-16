package gitx

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

const maxXcrunShimBytes = 1048576

// DarwinRealGitCandidates lists real developer-directory Mach-O git paths preferred ahead of Apple's /usr/bin/git xcrun shim on Darwin.
var DarwinRealGitCandidates = []string{
	"/Library/Developer/CommandLineTools/usr/bin/git",
	"/Applications/Xcode.app/Contents/Developer/usr/bin/git",
}

var (
	defaultDarwinRealGitOnce sync.Once
	defaultDarwinRealGit     string
)

// IsXcrunGitShim reports whether path is an executable regular file of 1..1048576 bytes containing Apple's xcrun shim markers.
func IsXcrunGitShim(path string) bool {
	if path == "" {
		return false
	}
	st, err := os.Stat(path)
	if err != nil || !st.Mode().IsRegular() || st.Mode()&0o111 == 0 {
		return false
	}
	sz := st.Size()
	if sz < 1 || sz > maxXcrunShimBytes {
		return false
	}
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) < 1 || len(raw) > maxXcrunShimBytes {
		return false
	}
	return bytes.Contains(raw, []byte("libxcselect.dylib")) ||
		bytes.Contains(raw, []byte("com.apple.dt.xcode_select.tool-shim"))
}

func isRealNonShimGit(path string) bool {
	if path == "" {
		return false
	}
	st, err := os.Stat(path)
	if err != nil || !st.Mode().IsRegular() || st.Mode()&0o111 == 0 {
		return false
	}
	return !IsXcrunGitShim(path)
}

func resolveDarwinRealGit(goos, usrGit string, candidates []string) string {
	if goos != "darwin" {
		return ""
	}
	if !IsXcrunGitShim(usrGit) {
		return ""
	}
	for _, cand := range candidates {
		if isRealNonShimGit(cand) {
			return cand
		}
	}
	return ""
}

func cachedDefaultDarwinRealGit() string {
	defaultDarwinRealGitOnce.Do(func() {
		defaultDarwinRealGit = resolveDarwinRealGit(runtime.GOOS, "/usr/bin/git", DarwinRealGitCandidates)
	})
	return defaultDarwinRealGit
}

func normPathDir(seg string) string {
	if seg == "" {
		return ""
	}
	trimmed := strings.TrimRight(seg, "/")
	if trimmed == "" {
		return "/"
	}
	return trimmed
}

func preferRealGit(goos, gitPath, usrGit string, candidates []string) string {
	if goos != "darwin" {
		return gitPath
	}
	if filepath.Clean(gitPath) != filepath.Clean(usrGit) {
		return gitPath
	}
	if real := resolveDarwinRealGit(goos, usrGit, candidates); real != "" {
		return real
	}
	return gitPath
}

func rewriteRealGitPath(pathEnv, usrDir, realGit string, candidates []string) string {
	sep := string(os.PathListSeparator)
	segs := strings.Split(pathEnv, sep)
	usrNorm := normPathDir(usrDir)
	usrIdx := -1
	for i, seg := range segs {
		if normPathDir(seg) == usrNorm {
			usrIdx = i
			break
		}
	}
	if usrIdx < 0 {
		return pathEnv
	}
	for _, cand := range candidates {
		cdir := normPathDir(filepath.Dir(cand))
		for i := 0; i < usrIdx; i++ {
			if normPathDir(segs[i]) == cdir && isRealNonShimGit(cand) {
				return pathEnv
			}
		}
	}
	chosenDir := filepath.Dir(realGit)
	chosenNorm := normPathDir(chosenDir)
	out := make([]string, 0, len(segs)+1)
	for i, seg := range segs {
		switch {
		case i == usrIdx:
			out = append(out, chosenDir, seg)
		case i > usrIdx:
			if normPathDir(seg) != chosenNorm {
				out = append(out, seg)
			}
		default:
			out = append(out, seg)
		}
	}
	return strings.Join(out, sep)
}

func preferRealGitPath(goos, pathEnv, usrGit string, candidates []string) string {
	if goos != "darwin" || pathEnv == "" {
		return pathEnv
	}
	real := resolveDarwinRealGit(goos, usrGit, candidates)
	if real == "" {
		return pathEnv
	}
	return rewriteRealGitPath(pathEnv, filepath.Dir(filepath.Clean(usrGit)), real, candidates)
}

// PreferRealGit upgrades /usr/bin/git to a real developer-dir Mach-O git on Darwin when /usr/bin/git is Apple's xcrun shim.
func PreferRealGit(gitPath string) string {
	if runtime.GOOS != "darwin" {
		return gitPath
	}
	if filepath.Clean(gitPath) != "/usr/bin/git" {
		return gitPath
	}
	if real := cachedDefaultDarwinRealGit(); real != "" {
		return real
	}
	return gitPath
}

// PreferRealGitPath inserts a real developer-dir bin directory ahead of /usr/bin on Darwin when /usr/bin/git is Apple's xcrun shim.
func PreferRealGitPath(pathEnv string) string {
	if runtime.GOOS != "darwin" || pathEnv == "" {
		return pathEnv
	}
	real := cachedDefaultDarwinRealGit()
	if real == "" {
		return pathEnv
	}
	return rewriteRealGitPath(pathEnv, "/usr/bin", real, DarwinRealGitCandidates)
}
