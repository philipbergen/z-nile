// Package dream holds the pure parts of `zn dream` (f0533): the window, the lesson and taste candidate rules, the owner-turn
// reader of a Claude transcript, the model-free doc audit rules, the audit prompt and its answer, and the candidate line format.
// It reads no file, starts no process and reads no clock.
package dream

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// DefaultSince is the window `zn dream` reads when --since is not given.
const DefaultSince = "7d"

var sinceUnitDays = map[byte]int64{
	'd': 1,
	'w': 7,
	'm': 30,
	'q': 90,
	'y': 365,
}

const maxSinceDays = int64(math.MaxInt64 / (24 * time.Hour))

func invalidSinceErr(s string) error {
	return fmt.Errorf("--since takes <N><d|w|m|q|y> with positive integer N (max %dd, got %q)", maxSinceDays, s)
}

// ParseSince reads --since: a positive integer followed by d, w, m, q, or y, returning the duration in days.
func ParseSince(s string) (int, error) {
	if len(s) < 2 {
		return 0, invalidSinceErr(s)
	}
	unit := s[len(s)-1]
	mult, ok := sinceUnitDays[unit]
	if !ok {
		return 0, invalidSinceErr(s)
	}
	num := s[:len(s)-1]
	for i := 0; i < len(num); i++ {
		if num[i] < '0' || num[i] > '9' {
			return 0, invalidSinceErr(s)
		}
	}
	n, err := strconv.ParseInt(num, 10, 64)
	if err != nil || n < 1 {
		return 0, invalidSinceErr(s)
	}
	limit := maxSinceDays
	if int64(math.MaxInt) < limit {
		limit = int64(math.MaxInt)
	}
	if n > limit/mult {
		return 0, invalidSinceErr(s)
	}
	return int(n * mult), nil
}

// Window is the N days ending at the run's time: From = To - N*24h; nothing before From is read.
type Window struct{ From, To time.Time }

// NewWindow returns the window of days ending at now.
func NewWindow(now time.Time, days int) Window {
	return Window{From: now.Add(-time.Duration(days) * 24 * time.Hour), To: now}
}

// Has reports whether t lies in the window, both ends included.
func (w Window) Has(t time.Time) bool { return !t.Before(w.From) && !t.After(w.To) }

// Normalize lower-cases s, collapses every run of whitespace to one space, and trims.
func Normalize(s string) string { return strings.Join(strings.Fields(strings.ToLower(s)), " ") }

// Kebab builds a lowercase kebab label of at most words words from s.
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
