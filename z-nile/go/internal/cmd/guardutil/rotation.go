package guardutil

import (
	"slices"
	"strconv"
	"strings"
)

// Strict preference order (c0801, replacing f0661 ticket-index rotation): a level given as a list of models always
// starts at the first entry (index 0). Writers and bare aliases take entry 0; reviews scan forward past authors' models
// and fall back to entry 0 marked SameAsAuthor when every entry matches an author. One model is a list of one.

// Ordinal is activity's index in Activities, an answer taking its writer's (design-answer is design's; final-answer,
// trace and fix are code's), and -1 for a name that is no activity.
func Ordinal(activity string) int {
	return slices.Index(Activities, WriterOf(activity))
}

// TurnOf is the number a rotation adds for the item id: an issue's own number, a raft's lowest member's number, and
// 0 for no id, a raft with no members, or an id with no digits.
func TurnOf(id string, members []string) int {
	if strings.HasPrefix(id, "R") {
		low := -1
		for _, m := range members {
			if n := idNumber(m); n > 0 && (low < 0 || n < low) {
				low = n
			}
		}
		if low < 0 {
			return 0
		}
		return low
	}
	return idNumber(id)
}

func idNumber(id string) int {
	i := strings.IndexFunc(id, func(r rune) bool { return r >= '0' && r <= '9' })
	if i < 0 {
		return 0
	}
	n, err := strconv.Atoi(id[i:])
	if err != nil || n < 0 {
		return 0
	}
	return n
}

// PickIndex returns 0 under strict preference order (c0801, replacing f0661 ticket-index rotation).
func PickIndex(activity string, turn, n int) int {
	return 0
}

// EntriesOf is a level's entries in order: the setting and its Rest, each with Rest cleared.
func EntriesOf(s Setting) []Setting {
	first := s
	first.Rest = nil
	out := []Setting{first}
	for _, r := range s.Rest {
		r.Rest = nil
		out = append(out, r)
	}
	return out
}

// pickEntry picks the entry of all that activity resolves under strict preference order (starting at PickIndex, 0);
// a review (scan) steps forward past every entry whose model is in an author's family, and keeps entry 0 when every entry is.
func pickEntry(all []Setting, activity string, turn int, scan bool, authors []string, families map[string][]string) int {
	i := PickIndex(activity, turn, len(all))
	if !scan || len(authors) == 0 || !anySame(entryID(all[i]), authors, families) {
		return i
	}
	for k := 1; k < len(all); k++ {
		c := (i + k) % len(all)
		if !anySame(entryID(all[c]), authors, families) {
			return c
		}
	}
	return i
}

func anySame(model string, authors []string, families map[string][]string) bool {
	for _, a := range authors {
		if a != "" && (SameFamily(model, a, families) || SameModel(model, a)) {
			return true
		}
	}
	return false
}

// GrokModel reads the model of the interactive grok session from its agent-host session file (grok and agent are
// one binary and keep the same file).
func GrokModel(env map[string]string) (string, string) {
	m, why := AgentModel(env)
	return m, strings.ReplaceAll(why, "agent session", "grok session")
}

// RaftStep reports whether activity is one of a raft's steps (raft, raft-review, code, final-review and their answers),
// which take the raft's turn when the item is in one (f0661).
func RaftStep(activity string) bool {
	step, ok := DispatchSteps[WriterOf(activity)]
	return ok && step.Raft
}

// TicketTurn is the turn activity takes for the item id: a raft's lowest member's number for a raft, and for a raft step
// of an issue in raft; the issue's own number otherwise.
func TicketTurn(id, raft string, members []string, activity string) int {
	if strings.HasPrefix(id, "R") {
		return TurnOf(id, members)
	}
	if raft != "" && RaftStep(activity) {
		return TurnOf(raft, members)
	}
	return TurnOf(id, nil)
}
