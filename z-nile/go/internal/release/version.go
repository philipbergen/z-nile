package release

import "strings"

// CommitMatches reports whether have matches want (exact match, or a 12+ character hex prefix of want).
func CommitMatches(have, want string) bool {
	if have == "" || want == "" {
		return false
	}
	if len(have) >= 12 && len(want) >= len(have) {
		return strings.HasPrefix(want, have)
	}
	return have == want
}

// ParseVersionCommit extracts the recorded z-nile/ commit SHA from `zn version` stdout.
func ParseVersionCommit(stdout string) string {
	fields := strings.Fields(stdout)
	for i := 0; i+1 < len(fields); i++ {
		if fields[i] == "z-nile" && isHexCommit(fields[i+1]) {
			return fields[i+1]
		}
	}
	if len(fields) >= 2 && fields[0] == "zn" && isHexCommit(fields[1]) {
		return fields[1]
	}
	return ""
}

func isHexCommit(s string) bool {
	if len(s) < 12 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}
