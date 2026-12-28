// Package talk implements `zn talk <address>`, which builds an untrusted-data context pack and launches the configured AI CLI to inspect any tracker or live item.
package talk

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Kind identifies the category of an address accepted by `zn talk`.
type Kind string

// Supported address kinds for `zn talk`.
const (
	KindTicket Kind = "ticket"
	KindRaft   Kind = "raft"
	KindGuess  Kind = "guess"
	KindTheme  Kind = "theme"
	KindWorker Kind = "worker"
	KindQueue  Kind = "queue"
	KindStat   Kind = "stat"
	KindEvent  Kind = "event"
)

// Address is a parsed, canonically formatted item address for `zn talk`.
type Address struct {
	Raw      string
	Kind     Kind
	ID       string
	Guess    string
	Project  string
	Theme    string
	Activity string
	Measure  string
	Slice    string
	Range    string
	Seq      int64
}

var (
	reTicket = regexp.MustCompile(`^[cfd][0-9]{4}$`)
	reRaft   = regexp.MustCompile(`^R[0-9]{4}$`)
	reGuess  = regexp.MustCompile(`^([cfd][0-9]{4}):(G[1-9][0-9]*)$`)
	reTheme  = regexp.MustCompile(`^theme:([a-z0-9][a-z0-9-]{0,47})/([a-z0-9][a-z0-9-]{0,47})$`)
	reWorker = regexp.MustCompile(`^worker:([A-Za-z0-9][A-Za-z0-9._-]{0,63})$`)
	reQueue  = regexp.MustCompile(`^queue:([A-Za-z0-9][A-Za-z0-9._:-]{0,63})$`)
	reStat   = regexp.MustCompile(`^stat:([a-z0-9-]{1,32})/([a-z0-9-]{1,32})/([a-z0-9-]{1,32})$`)
	reEvent  = regexp.MustCompile(`^event:([1-9][0-9]{0,11})$`)
	reSafe   = regexp.MustCompile(`^[A-Za-z0-9/._:-]+$`)
)

var (
	statMeasures = map[string]bool{
		"opened": true, "closed": true, "net": true, "minutes": true,
		"lines": true, "ratios": true, "durations": true,
		"rounds": true, "tokens": true,
	}
	statSlices = map[string]bool{
		"all": true, "feature": true, "defect": true, "chore": true,
	}
	statRanges = map[string]bool{
		"month": true, "quarter": true, "year": true,
	}
	chartRanges = map[string]bool{
		"30d": true, "90d": true, "1y": true, "all": true,
	}
)

// ParseAddress parses and strictly validates a canonical `zn talk` address for all 8 item kinds.
func ParseAddress(raw string) (Address, error) {
	if raw == "" {
		return Address{}, fmt.Errorf("address is empty: expected ticket, raft, guess, theme:, worker:, queue:, stat:, or event:")
	}
	if strings.Contains(raw, "..") {
		return Address{}, fmt.Errorf("invalid address %q: path traversal ('..') is refused", raw)
	}
	if !reSafe.MatchString(raw) {
		return Address{}, fmt.Errorf("invalid address %q: contains disallowed characters (expected [A-Za-z0-9/._:-])", raw)
	}
	switch {
	case reTicket.MatchString(raw):
		return Address{Raw: raw, Kind: KindTicket, ID: raw}, nil
	case reRaft.MatchString(raw):
		return Address{Raw: raw, Kind: KindRaft, ID: raw}, nil
	case reGuess.MatchString(raw):
		m := reGuess.FindStringSubmatch(raw)
		return Address{Raw: raw, Kind: KindGuess, ID: m[1], Guess: m[2]}, nil
	case strings.HasPrefix(raw, "theme:"):
		m := reTheme.FindStringSubmatch(raw)
		if m == nil {
			return Address{}, fmt.Errorf("invalid theme address %q: expected theme:<project>/<name> with lowercase alphanumeric/hyphen segments", raw)
		}
		return Address{Raw: raw, Kind: KindTheme, Project: m[1], Theme: m[2]}, nil
	case strings.HasPrefix(raw, "worker:"):
		m := reWorker.FindStringSubmatch(raw)
		if m == nil {
			return Address{}, fmt.Errorf("invalid worker address %q: expected worker:<id>", raw)
		}
		return Address{Raw: raw, Kind: KindWorker, ID: m[1]}, nil
	case strings.HasPrefix(raw, "queue:"):
		m := reQueue.FindStringSubmatch(raw)
		if m == nil {
			return Address{}, fmt.Errorf("invalid queue address %q: expected queue:<id> or queue:<id>:<activity>", raw)
		}
		base, act, hasAct := strings.Cut(m[1], ":")
		if base == "" || (hasAct && act == "") {
			return Address{}, fmt.Errorf("invalid queue address %q: expected queue:<id> or queue:<id>:<activity>", raw)
		}
		return Address{Raw: raw, Kind: KindQueue, ID: base, Activity: act}, nil
	case strings.HasPrefix(raw, "stat:"):
		m := reStat.FindStringSubmatch(raw)
		if m == nil {
			return Address{}, fmt.Errorf("invalid stat address %q: expected stat:<measure>/<slice>/<range>", raw)
		}
		measure, slice, rng := m[1], m[2], m[3]
		if !statMeasures[measure] {
			return Address{}, fmt.Errorf("invalid stat address %q: unknown measure %q", raw, measure)
		}
		if measure == "rounds" || measure == "tokens" {
			if !chartRanges[rng] {
				return Address{}, fmt.Errorf("invalid stat address %q: range for %s must be 30d, 90d, 1y, or all", raw, measure)
			}
		} else {
			if !statSlices[slice] {
				return Address{}, fmt.Errorf("invalid stat address %q: slice for %s must be all, feature, defect, or chore", raw, measure)
			}
			if !statRanges[rng] {
				return Address{}, fmt.Errorf("invalid stat address %q: range for %s must be month, quarter, or year", raw, measure)
			}
		}
		return Address{Raw: raw, Kind: KindStat, Measure: measure, Slice: slice, Range: rng}, nil
	case strings.HasPrefix(raw, "event:"):
		m := reEvent.FindStringSubmatch(raw)
		if m == nil {
			return Address{}, fmt.Errorf("invalid event address %q: expected event:<positive-seq>", raw)
		}
		seq, err := strconv.ParseInt(m[1], 10, 64)
		if err != nil || seq <= 0 {
			return Address{}, fmt.Errorf("invalid event address %q: sequence must be a positive integer", raw)
		}
		return Address{Raw: raw, Kind: KindEvent, Seq: seq}, nil
	default:
		return Address{}, fmt.Errorf("invalid address %q: expected ticket (<f|d|c>NNNN), raft (RNNNN), guess (<id>:G<n>), theme:<project>/<name>, worker:<id>, queue:<id>, stat:<measure>/<slice>/<range>, or event:<seq>", raw)
	}
}

// FormatAddress returns the canonical string representation of a.
func FormatAddress(a Address) string {
	switch a.Kind {
	case KindTicket, KindRaft:
		return a.ID
	case KindGuess:
		return a.ID + ":" + a.Guess
	case KindTheme:
		return "theme:" + a.Project + "/" + a.Theme
	case KindWorker:
		return "worker:" + a.ID
	case KindQueue:
		if a.Activity != "" {
			return "queue:" + a.ID + ":" + a.Activity
		}
		return "queue:" + a.ID
	case KindStat:
		return "stat:" + a.Measure + "/" + a.Slice + "/" + a.Range
	case KindEvent:
		return fmt.Sprintf("event:%d", a.Seq)
	default:
		return a.Raw
	}
}

// CommandText returns the displayable `zn talk <address>` command for a.
func CommandText(a Address) string {
	return "zn talk " + FormatAddress(a)
}

// Describe returns a short, fixed description of a suitable for the prompt template.
func Describe(a Address) string {
	switch a.Kind {
	case KindTicket:
		return "ticket " + a.ID
	case KindRaft:
		return "raft " + a.ID
	case KindGuess:
		return "guess " + a.ID + ":" + a.Guess
	case KindTheme:
		return "theme " + a.Project + "/" + a.Theme
	case KindWorker:
		return "worker " + a.ID
	case KindQueue:
		if a.Activity != "" {
			return "queued item " + a.ID + ":" + a.Activity
		}
		return "queued item " + a.ID
	case KindStat:
		return "stat " + a.Measure + "/" + a.Slice + "/" + a.Range
	case KindEvent:
		return fmt.Sprintf("event %d", a.Seq)
	default:
		return "item"
	}
}
