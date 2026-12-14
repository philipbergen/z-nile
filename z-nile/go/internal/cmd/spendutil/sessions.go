package spendutil

import (
	"math"

	"znile/internal/cmd/guardutil"
)

// SessionPart, SessionFound, and SessionRead alias guardutil's canonical session transcript types.
type (
	SessionPart  = guardutil.SessionPart
	SessionFound = guardutil.SessionFound
	SessionRead  = guardutil.SessionRead
)

// ParseISOUnix parses an ISO-8601 timestamp into Unix seconds with fractional precision.
func ParseISOUnix(ts string) (float64, bool) {
	return guardutil.ISOToUnix(ts)
}

// DeltaISO returns the non-negative elapsed seconds between two ISO-8601 timestamps (0 if unparseable or reversed).
func DeltaISO(a, b string) float64 {
	aa, okA := guardutil.ISOToUnix(a)
	bb, okB := guardutil.ISOToUnix(b)
	if !okA || !okB || bb < aa {
		return 0
	}
	return bb - aa
}

// ParseClaude reduces a Claude project jsonl transcript over [sinceISO, untilISO].
func ParseClaude(text, sinceISO, untilISO string) *SessionPart {
	return guardutil.ParseClaude(text, sinceISO, untilISO)
}

// ParseGrokUpdates reduces Grok's updates.jsonl token climbs over [sinceUnix, untilUnix].
func ParseGrokUpdates(text string, sinceUnix, untilUnix float64) *SessionPart {
	return guardutil.ParseGrokUpdates(text, int64(math.Floor(sinceUnix)), int64(math.Floor(untilUnix)))
}

// ParseGrokEvents reduces Grok's events.jsonl AI time and model over [sinceISO, untilISO].
func ParseGrokEvents(text, sinceISO, untilISO string) *SessionPart {
	return guardutil.ParseGrokEvents(text, sinceISO, untilISO)
}

// ParseKimi reduces Kimi's wire.jsonl usage.record token counts.
func ParseKimi(text string) *SessionPart {
	return guardutil.ParseKimi(text)
}

// ParseCursor detects whether a Cursor agent transcript contains timestamp or token metadata.
func ParseCursor(text string) *SessionPart {
	return guardutil.ParseCursor(text)
}

// ParseAgy reduces agy's transcript.jsonl steps over [sinceISO, untilISO].
func ParseAgy(text, sinceISO, untilISO string) *SessionPart {
	return guardutil.ParseAgy(text, sinceISO, untilISO)
}

// CombineSessions merges per-CLI SessionFound readings into one SessionRead summary.
func CombineSessions(found []SessionFound) SessionRead {
	return guardutil.CombineSessions(found)
}

// SessionFlags formats the unmeasured cell list for a spend row ("wall,cpu" plus reading.Unmeasured).
func SessionFlags(r SessionRead) string {
	return guardutil.SessionFlags(r)
}

// KimiTotals returns current token totals per Kimi wire.jsonl belonging to cwd using explicit env.
func KimiTotals(cwd string, env []string) map[string]int64 {
	return guardutil.KimiTotals(cwd, guardutil.EnvMap(env))
}

// SessionSpan reads all CLI transcripts in cwd over [sinceISO..untilISO] using explicit env.
func SessionSpan(cwd, sinceISO string, sinceUnix float64, untilISO string, untilUnix float64, env []string, agy, withMark bool, atMark map[string]int64) SessionRead {
	return guardutil.SessionSpan(
		cwd,
		sinceISO,
		int64(math.Floor(sinceUnix)),
		untilISO,
		int64(math.Floor(untilUnix)),
		guardutil.EnvMap(env),
		agy,
		withMark,
		atMark,
	)
}
