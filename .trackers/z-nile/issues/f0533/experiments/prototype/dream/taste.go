package dream

import (
	"encoding/json"
	"regexp"
	"sort"
	"strings"
	"time"

	"znile/internal/taste"
)

// Turn is one turn the person typed in a session.
type Turn struct {
	At   time.Time
	Text string
}

// ClaudeTurns reads the person's turns of one Claude Code session file (T1): a JSON line of type "user" that is not
// isSidechain or isMeta, whose entrypoint is "cli" or absent, with a timestamp, and whose message content is a string or text
// blocks (a line holding a tool_result block is a tool's answer); a text that starts with "<" or "[" (a command, a system note,
// an interruption) is not a turn. A line that is not JSON is skipped.
func ClaudeTurns(text string) []Turn {
	var out []Turn
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "{") {
			continue
		}
		var o struct {
			Type        string `json:"type"`
			IsSidechain bool   `json:"isSidechain"`
			IsMeta      bool   `json:"isMeta"`
			Entrypoint  string `json:"entrypoint"`
			Timestamp   string `json:"timestamp"`
			Message     struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal([]byte(line), &o) != nil || o.Type != "user" || o.IsSidechain || o.IsMeta {
			continue
		}
		if o.Entrypoint != "" && o.Entrypoint != "cli" {
			continue
		}
		at, err := time.Parse(time.RFC3339Nano, o.Timestamp)
		if err != nil {
			continue
		}
		for _, t := range contentTexts(o.Message.Content) {
			t = strings.TrimSpace(t)
			if t == "" || strings.HasPrefix(t, "<") || strings.HasPrefix(t, "[") {
				continue
			}
			out = append(out, Turn{At: at, Text: t})
		}
	}
	return out
}

func contentTexts(raw json.RawMessage) []string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return []string{s}
	}
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &blocks) != nil {
		return nil
	}
	var out []string
	for _, b := range blocks {
		if b.Type == "tool_result" {
			return nil
		}
		if b.Type == "text" {
			out = append(out, b.Text)
		}
	}
	return out
}

var fixedWordRe = regexp.MustCompile(`^(?i)(no|don't|don’t|not|instead|wrong)\b`)

// CorrectionLine is a turn's first line when the turn begins with one of the fixed words "no", "don't", "not", "instead" or
// "wrong", in any case, as a whole word (T2); ok is false otherwise.
func CorrectionLine(text string) (string, bool) {
	first, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	first = strings.TrimSpace(first)
	if !fixedWordRe.MatchString(first) {
		return "", false
	}
	return first, true
}

// Correction is one owner correction: a transcript turn's first line or a changed guess ruling's note, with its source
// ("claude/<8 of the session id>" or "<item> rework W<n>"), its owner (the session, or the ticket: entries of one ticket are one
// owner) and time.
type Correction struct {
	Source string
	Owner  string
	At     time.Time
	Text   string
}

// TasteCandidate is one correction text met in at least two distinct sources inside the window (T4).
type TasteCandidate struct {
	Date    string   // the newest occurrence's UTC date
	Text    string   // the newest occurrence's text, whole
	Sources []string // sorted, distinct
}

// TasteCandidates groups the corrections by Normalize(text) and keeps the groups with two or more distinct sources, newest
// first, then by text (T4).
func TasteCandidates(cs []Correction) []TasteCandidate {
	groups := map[string][]Correction{}
	for _, c := range cs {
		if k := Normalize(c.Text); k != "" {
			groups[k] = append(groups[k], c)
		}
	}
	type kept struct {
		c   TasteCandidate
		at  time.Time
		key string
	}
	var all []kept
	for k, g := range groups {
		srcs := map[string]bool{}
		owners := map[string]bool{}
		newest := g[0]
		for _, c := range g {
			srcs[c.Source] = true
			owners[c.Owner] = true
			if c.At.After(newest.At) {
				newest = c
			}
		}
		if len(owners) < 2 {
			continue
		}
		list := make([]string, 0, len(srcs))
		for s := range srcs {
			list = append(list, s)
		}
		sort.Strings(list)
		all = append(all, kept{c: TasteCandidate{Date: newest.At.UTC().Format("2006-01-02"), Text: newest.Text, Sources: list},
			at: newest.At, key: k})
	}
	sort.SliceStable(all, func(i, j int) bool {
		if !all[i].at.Equal(all[j].at) {
			return all[i].at.After(all[j].at)
		}
		return all[i].key < all[j].key
	})
	out := make([]TasteCandidate, len(all))
	for i, k := range all {
		out[i] = k.c
	}
	return out
}

// Line is the candidate in f0531's candidate form: "- <date>, dream <sources>: <text>" (T5).
func (c TasteCandidate) Line() string {
	return taste.CandidateLine(c.Date, "dream "+strings.Join(c.Sources, ", "), c.Text)
}
