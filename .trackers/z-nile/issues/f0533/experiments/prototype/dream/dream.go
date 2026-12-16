// Package dream holds the pure parts of `zn dream` (f0533): the window, the lesson and taste candidate rules, the owner-turn
// reader of a Claude transcript, the model-free doc audit rules, the audit prompt and its answer, the eval case proposals, the
// report and the nightly job's files. It reads no file, starts no process and reads no clock.
package dream

import (
	"fmt"
	"strings"
	"time"
)

// DefaultSince is the window `zn dream` reads when --since is not given.
const DefaultSince = "7d"

// ParseSince reads --since: exactly "1d" or "7d" (W1).
func ParseSince(s string) (int, error) {
	switch s {
	case "1d":
		return 1, nil
	case "7d":
		return 7, nil
	}
	return 0, fmt.Errorf("--since takes 1d or 7d (got %q)", s)
}

// Window is the N days ending at the run's time: From = To - N*24h; nothing before From is read (W2).
type Window struct{ From, To time.Time }

// NewWindow is the window of days ending at now.
func NewWindow(now time.Time, days int) Window {
	return Window{From: now.Add(-time.Duration(days) * 24 * time.Hour), To: now}
}

// Has says whether t lies in the window, both ends included (W2).
func (w Window) Has(t time.Time) bool { return !t.Before(w.From) && !t.After(w.To) }

// Normalize is the one "same text" rule: lower case, every run of white space one space, trimmed (L1, T4).
func Normalize(s string) string { return strings.Join(strings.Fields(strings.ToLower(s)), " ") }

// Kebab makes a lowercase kebab label of at most words words of s: letters and digits kept, every other run one dash.
func Kebab(s string, words int) string {
	var parts []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			parts = append(parts, cur.String())
			cur.Reset()
		}
	}
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			cur.WriteRune(r)
		} else {
			flush()
		}
	}
	flush()
	if len(parts) > words {
		parts = parts[:words]
	}
	return strings.Join(parts, "-")
}
