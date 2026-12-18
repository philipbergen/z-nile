package wrapper

import (
	"bytes"
	"path"
	"strings"
)

// WrapperMarker is the literal signature printed and carried by z-nile's git and gh wrapper scripts.
const WrapperMarker = "(z-nile wrapper)"

// cleanLowerPath normalizes backslashes to forward slashes, cleans lexical path segments, and lowercases ASCII.
func cleanLowerPath(p string) string {
	if p == "" {
		return ""
	}
	norm := strings.ReplaceAll(p, "\\", "/")
	clean := path.Clean(norm)
	return strings.ToLower(clean)
}

// IsWrapperDirPath reports whether p lexically names a z-nile/bin wrapper directory (ASCII-case-insensitive).
func IsWrapperDirPath(p string) bool {
	low := cleanLowerPath(p)
	return low == "z-nile/bin" || strings.HasSuffix(low, "/z-nile/bin")
}

// IsWrapperToolPath reports whether p lexically names a z-nile/bin git or gh wrapper binary (ASCII-case-insensitive).
func IsWrapperToolPath(p string) bool {
	low := cleanLowerPath(p)
	return low == "z-nile/bin/git" || low == "z-nile/bin/gh" ||
		strings.HasSuffix(low, "/z-nile/bin/git") || strings.HasSuffix(low, "/z-nile/bin/gh")
}

// IsBareCommand reports whether p is a non-empty bare command name without any path separator.
func IsBareCommand(p string) bool {
	return p != "" && !strings.ContainsAny(p, "/\\")
}

// HasWrapperMarker reports whether head starts with a shebang and contains WrapperMarker.
func HasWrapperMarker(head []byte) bool {
	return bytes.HasPrefix(head, []byte("#!")) && bytes.Contains(head, []byte(WrapperMarker))
}
