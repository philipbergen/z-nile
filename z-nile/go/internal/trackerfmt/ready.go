package trackerfmt

import (
	"regexp"
	"slices"
	"sort"
	"strings"
)

// ReadyTrailers holds the parsed Lands, On, Optimistic, and Host trailers from a ready commit body.
type ReadyTrailers struct {
	Lands      bool
	Ons        []string
	Optimistic bool
	Host       string
}

var (
	readyOnLineRe   = regexp.MustCompile(`^On: (R[0-9]{4}(?: R[0-9]{4})*)$`)
	readyHostLineRe = regexp.MustCompile(`^Host: ([A-Za-z0-9._-]+)$`)
)

// ParseReadyTrailers parses Lands, On (1+ space-separated raft IDs), Stack: optimistic, and Host trailers from body.
func ParseReadyTrailers(body string) ReadyTrailers {
	var t ReadyTrailers
	seen := make(map[string]bool)
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimRight(line, "\r")
		switch {
		case line == "Lands: approved":
			t.Lands = true
		case line == "Stack: optimistic":
			t.Optimistic = true
		default:
			if m := readyOnLineRe.FindStringSubmatch(line); m != nil {
				for _, id := range strings.Fields(m[1]) {
					if !seen[id] {
						seen[id] = true
						t.Ons = append(t.Ons, id)
					}
				}
			} else if m := readyHostLineRe.FindStringSubmatch(line); m != nil && t.Host == "" {
				t.Host = m[1]
			}
		}
	}
	if len(t.Ons) > 1 {
		sort.Strings(t.Ons)
		t.Ons = slices.Compact(t.Ons)
	}
	return t
}
