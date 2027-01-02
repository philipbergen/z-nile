package cli

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"regexp"
	"strings"
)

// StatusWords is the 24-word vocabulary used for tracker status stamps.
var StatusWords = []string{
	"raging",
	"pink",
	"mongoose",
	"quiet",
	"copper",
	"falcon",
	"brisk",
	"amber",
	"otter",
	"lucky",
	"violet",
	"heron",
	"mellow",
	"crimson",
	"badger",
	"jolly",
	"silver",
	"walrus",
	"plucky",
	"indigo",
	"lynx",
	"sunny",
	"marble",
	"toucan",
}

var (
	statusNames = map[string]bool{
		"new":       true,
		"preparing": true,
		"prepared":  true,
		"active":    true,
		"done":      true,
		"closed":    true,
		"blocked":   true,
	}
	plainStatusRe   = regexp.MustCompile(`^([A-Za-z]+)$`)
	stampedStatusRe = regexp.MustCompile(`^([A-Za-z]+)-[A-Za-z]+-[A-Za-z]+-[A-Za-z]+$`)
	lenientKeyRe    = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_-]*$`)
)

// FrontBlock returns the inner --- delimited frontmatter block, the index just past the closing ---, and whether a closing delimiter was found.
func FrontBlock(text string) (block string, closeEnd int, found bool) {
	if !strings.HasPrefix(text, "---\n") {
		return "", 0, false
	}
	const openLen = len("---\n")
	rest := text[openLen:]
	if rest == "---" || strings.HasPrefix(rest, "---\n") {
		return "", openLen + len("---"), true
	}
	search := rest
	offset := 0
	for {
		idx := strings.Index(search, "\n---")
		if idx < 0 {
			return "", 0, false
		}
		after := idx + len("\n---")
		if after == len(search) || search[after] == '\n' {
			return rest[:offset+idx], openLen + offset + after, true
		}
		offset += idx + 1
		search = rest[offset:]
	}
}

// LenientFront parses --- delimited frontmatter without failing on missing fences, blank lines, or duplicates.
func LenientFront(text string) map[string]string {
	out := make(map[string]string)
	block, _, found := FrontBlock(text)
	if !found || block == "" {
		return out
	}
	for _, line := range strings.Split(block, "\n") {
		colon := strings.IndexByte(line, ':')
		if colon <= 0 {
			continue
		}
		key := line[:colon]
		if !lenientKeyRe.MatchString(key) {
			continue
		}
		out[key] = strings.Trim(line[colon+1:], " \t")
	}
	return out
}

// ParseStatus parses a plain or three-word-stamped tracker status value into its base state.
func ParseStatus(value string) (string, bool) {
	if value == "" {
		return "", false
	}
	var base string
	if m := plainStatusRe.FindStringSubmatch(value); m != nil {
		base = m[1]
	} else if m := stampedStatusRe.FindStringSubmatch(value); m != nil {
		base = m[1]
	}
	if base != "" && statusNames[base] {
		return base, true
	}
	return "", false
}

// DeriveStatus derives a tracker item's status from its lifecycle folder, design field, and raft membership.
func DeriveStatus(state, design string, inRaft bool) string {
	if state != "backlog" {
		return state
	}
	if design == "ready" {
		return "prepared"
	}
	if inRaft {
		return "preparing"
	}
	return "new"
}

// EffectiveStatus returns the effective status of an item from its frontmatter fields and lifecycle folder.
func EffectiveStatus(fields map[string]string, state string) string {
	if state == "done" {
		return "done"
	}
	if base, ok := ParseStatus(fields["status"]); ok {
		return base
	}
	_, hasIssues := fields["issues"]
	inRaft := fields["raft"] != "" || hasIssues
	return DeriveStatus(state, fields["design"], inRaft)
}

// Stamp formats a three-word status stamp using 0-indexed random selector pick.
func Stamp(state string, pick func(n int) int) string {
	n := len(StatusWords)
	return fmt.Sprintf("%s-%s-%s-%s", state, StatusWords[pick(n)], StatusWords[pick(n)], StatusWords[pick(n)])
}

// CryptoStamp generates a three-word status stamp using crypto/rand for cross-process uniqueness.
func CryptoStamp(state string) (string, error) {
	n := big.NewInt(int64(len(StatusWords)))
	words := make([]string, 3)
	for i := 0; i < 3; i++ {
		v, err := rand.Int(rand.Reader, n)
		if err != nil {
			return "", fmt.Errorf("crypto stamp: %w", err)
		}
		words[i] = StatusWords[v.Int64()]
	}
	return fmt.Sprintf("%s-%s-%s-%s", state, words[0], words[1], words[2]), nil
}

// IsClosed reports whether frontmatter fields carry a closed status.
func IsClosed(fields map[string]string) bool {
	s, ok := ParseStatus(fields["status"])
	return ok && s == "closed"
}

// CloseReason returns the trimmed wont_do reason from frontmatter fields.
func CloseReason(fields map[string]string) string {
	return strings.TrimSpace(fields["wont_do"])
}
