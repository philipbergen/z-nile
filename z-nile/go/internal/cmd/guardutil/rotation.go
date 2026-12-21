package guardutil

import (
	"slices"
	"strconv"
	"strings"
)

// Rotation (f0661): a level given as a list of models resolves, for an activity on a ticket, the entry at
// (activity ordinal + turn) mod the list's length. One model is a list of one, so it resolves as before on every turn.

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

// PickIndex is the 0-based entry a list of n entries resolves for activity on turn: (Ordinal + turn) mod n, and 0
// for no activity (a bare alias), an unknown one, or n below 2.
func PickIndex(activity string, turn, n int) int {
	ord := Ordinal(activity)
	if n < 2 || ord < 0 {
		return 0
	}
	i := (ord + turn) % n
	if i < 0 {
		i += n
	}
	return i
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

// pickEntry picks the entry of all that activity resolves on turn; a review (scan) steps forward past every entry
// whose model is an author's, and keeps the indexed entry when every entry is.
func pickEntry(all []Setting, activity string, turn int, scan bool, authors []string) int {
	i := PickIndex(activity, turn, len(all))
	if !scan || len(authors) == 0 || !anySame(all[i].Model, authors) {
		return i
	}
	for k := 1; k < len(all); k++ {
		c := (i + k) % len(all)
		if !anySame(all[c].Model, authors) {
			return c
		}
	}
	return i
}

func anySame(model string, authors []string) bool {
	for _, a := range authors {
		if a != "" && SameModel(model, a) {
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
