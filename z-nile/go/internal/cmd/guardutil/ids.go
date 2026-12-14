package guardutil

import (
	"regexp"
	"strconv"
	"strings"
)

// Counter and compaction-map file path constants matching z-nile/engine/ids.luau.
const (
	CounterFile    = ".trackers/next"
	OldCounterFile = "z-nile/next"
	MapFile        = ".trackers/compaction.txt"
	Tombstone      = "moved to .trackers/next (c0489): this file never parses, so a tracker engine from before the move refuses to number\n"
)

// LegacyCounters and MapFiles list the historical counter and compaction-map paths across eras.
var (
	LegacyCounters = []string{"z-nile/next", "tracker/next"}
	MapFiles       = []string{".trackers/compaction.txt", "z-nile/compaction.txt", "tracker/compaction.txt"}
)

// Counter holds the next issue and raft numbers parsed from .trackers/next.
type Counter struct {
	Issue int
	Raft  int
}

var (
	issueIDRe     = regexp.MustCompile(`^[fdc][0-9]{4}$`)
	raftIDRe      = regexp.MustCompile(`^R[0-9]{4}$`)
	plainPhraseRe = regexp.MustCompile(`^[a-z]+$`)
	hyphPhraseRe  = regexp.MustCompile(`^[a-z][a-z-]*[a-z]$`)
	counterLineRe = regexp.MustCompile(`^([a-z]+) ([1-9][0-9]*) (\S+)$`)
	mapLineRe     = regexp.MustCompile(`^([fdcR][0-9]{4}) ([fdcR][0-9]{4})$`)
)

// SpaceOf returns "issue" for [fdc]NNNN, "raft" for RNNNN, or ("", false) otherwise.
func SpaceOf(id string) (string, bool) {
	if issueIDRe.MatchString(id) {
		return "issue", true
	}
	if raftIDRe.MatchString(id) {
		return "raft", true
	}
	return "", false
}

// NumberOf extracts the integer numeric suffix from a valid tracker ID.
func NumberOf(id string) (int, bool) {
	if _, ok := SpaceOf(id); !ok {
		return 0, false
	}
	n, err := strconv.Atoi(id[1:])
	if err != nil {
		return 0, false
	}
	return n, true
}

// Highest returns the maximum numeric ID in used belonging to space ("issue" or "raft"), or 0 when none match.
func Highest(space string, used []string) int {
	maxN := 0
	for _, id := range used {
		if sp, ok := SpaceOf(id); ok && sp == space {
			if n, nok := NumberOf(id); nok && n > maxN {
				maxN = n
			}
		}
	}
	return maxN
}

func phraseOK(p string) bool {
	if plainPhraseRe.MatchString(p) {
		return true
	}
	return hyphPhraseRe.MatchString(p) && !strings.Contains(p, "--")
}

func parseCounterLine(line, name string) (int, bool) {
	m := counterLineRe.FindStringSubmatch(line)
	if m == nil || m[1] != name || !phraseOK(m[3]) {
		return 0, false
	}
	v, err := strconv.Atoi(m[2])
	if err != nil || v < 1 || v > 10000 {
		return 0, false
	}
	return v, true
}

// ParseCounter parses .trackers/next into issue and raft counters, returning false on any malformed input.
func ParseCounter(text string) (Counter, bool) {
	body := strings.TrimSuffix(text, "\n")
	lines := strings.Split(body, "\n")
	if len(lines) != 2 {
		return Counter{}, false
	}
	issueN, ok1 := parseCounterLine(lines[0], "issue")
	raftN, ok2 := parseCounterLine(lines[1], "raft")
	if !ok1 || !ok2 {
		return Counter{}, false
	}
	return Counter{Issue: issueN, Raft: raftN}, true
}

// ParseMap parses a compaction.txt map into old->new ID pairs, returning false on malformed lines or duplicates.
func ParseMap(text string) (map[string]string, bool) {
	out := make(map[string]string)
	seen := make(map[string]bool)
	for _, line := range strings.Split(text, "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		m := mapLineRe.FindStringSubmatch(line)
		if m == nil {
			return nil, false
		}
		oldID, newID := m[1], m[2]
		if oldID[0] != newID[0] {
			return nil, false
		}
		if _, dup := out[oldID]; dup || seen[newID] {
			return nil, false
		}
		out[oldID] = newID
		seen[newID] = true
	}
	return out, true
}

// RenamedIn returns the set of IDs appearing on either side of a pair old != new in compaction map m.
func RenamedIn(m map[string]string) map[string]bool {
	out := make(map[string]bool)
	for oldID, newID := range m {
		if oldID != newID {
			out[oldID] = true
			out[newID] = true
		}
	}
	return out
}
