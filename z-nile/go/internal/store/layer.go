package store

import (
	"regexp"
	"strconv"
	"strings"
)

var layerBranchRe = regexp.MustCompile(`^(R[0-9]{4})/([0-9]+)/([fdc][0-9]{4})$`)

// ParseLayerBranch reads a local or origin/ layer branch ref (`R0010/1/c0010`): its raft, its position (never
// zero-padded) and its issue. The one reader of the name, for the commands (guardutil.ParseLayer) and for the packages
// the daemon may import, which never import a command (R0310 final-review-001 F4).
func ParseLayerBranch(ref string) (raft string, position int, issue string, ok bool) {
	m := layerBranchRe.FindStringSubmatch(strings.TrimPrefix(ref, "origin/"))
	if m == nil {
		return "", 0, "", false
	}
	n, err := strconv.Atoi(m[2])
	if err != nil || n < 1 || strconv.Itoa(n) != m[2] {
		return "", 0, "", false
	}
	return m[1], n, m[3], true
}
