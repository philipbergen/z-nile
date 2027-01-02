package dispatch

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var (
	groupedEntry = regexp.MustCompile(`^([fdc][0-9]{4})@([0-9a-fA-F]+)$`)
	groupedLine  = regexp.MustCompile(`\nGrouped: (\[[^\n]*\])`)
	designReview = regexp.MustCompile(`^design-review-[0-9]+\.md$`)
)

// RoundStep is what the rounds rule says comes next for a design or final review.
type RoundStep struct {
	Kind      string // file, answer, settled, malformed or rule
	Number    int
	Max       int
	Reason    string
	AtMaximum int
}

// FilingInput is what decides where a review is filed.
type FilingInput struct {
	Mode       string            // zz-review's mode
	Dir        string            // the folder the review lands in, from the repository root
	Prefix     string            // "design-review-", "final-review-", or "review-"
	RaftID     string            // the item the review is for
	Reviews    map[string]string // name -> text of the folder's files that start with Prefix
	Grouped    string            // raft mode: the raft document's grouped: value
	Step       *RoundStep        // a design or final review; nil keeps one round
	OnMain     []int             // final mode: round numbers already present on origin/main
	Frontier   bool              // final mode: allow filing one extra round past a settled review for [review] frontier
	Current    bool              // code mode: whether the newest review is current for the layer's finish commit/patch
	Unanswered string            // code mode: non-empty when the newest review is not yet settled
}

// Filing is the round to file, or why not.
type Filing struct {
	Number  int
	Refusal string
}

// ParseGrouped reads a raft's grouped: list as id -> hash. The entries read before a bad one are returned with the error.
func ParseGrouped(value string) (map[string]string, error) {
	out := make(map[string]string)
	if value == "" {
		return out, nil
	}
	inner, opened := strings.CutPrefix(value, "[")
	inner, closed := strings.CutSuffix(inner, "]")
	if !opened || !closed {
		return out, errors.New("grouped: is not a list: " + value)
	}
	for _, entry := range strings.Split(inner, ",") {
		if entry = strings.TrimSpace(entry); entry == "" {
			continue
		}
		m := groupedEntry.FindStringSubmatch(entry)
		if m == nil {
			return out, errors.New("grouped: entry is not <id>@<hash>: " + entry)
		}
		if _, twice := out[m[1]]; twice {
			return out, fmt.Errorf("grouped: names %s twice", m[1])
		}
		out[m[1]] = m[2]
	}
	return out, nil
}

// CoveringReview returns the first coherence review that quotes a record covering every entry of grouped, "" for none.
func CoveringReview(reviews, grouped map[string]string) string {
	if len(grouped) == 0 {
		return ""
	}
	for _, name := range slices.Sorted(maps.Keys(reviews)) {
		if !designReview.MatchString(name) {
			continue
		}
		for _, line := range groupedLine.FindAllStringSubmatch("\n"+reviews[name], -1) {
			quoted, _ := ParseGrouped(line[1]) // a malformed quote covers what was read before the bad entry, as the record's own reader does
			covers := true
			for id, hash := range grouped {
				covers = covers && quoted[id] == hash
			}
			if covers {
				return name
			}
		}
	}
	return ""
}

// lastRound is the highest number among the reviews named <prefix><digits>.md.
func lastRound(reviews map[string]string, prefix string) int {
	last := 0
	for name := range reviews {
		digits, ok := strings.CutPrefix(name, prefix)
		digits, md := strings.CutSuffix(digits, ".md")
		if n, err := strconv.Atoi(digits); ok && md && err == nil && digits[0] != '+' && digits[0] != '-' {
			last = max(last, n)
		}
	}
	return last
}

// PlanFiling returns the round a review is filed as, or why it is refused, from the folder's state alone: the dispatcher asks before it
// starts a reviewer and again when the review is ready. A design or final review follows its Step. Raft mode files one review for each
// grouped: record. Anything else has one round.
func PlanFiling(in FilingInput) Filing {
	last := lastRound(in.Reviews, in.Prefix)
	if in.Mode == "code" {
		if last >= 1 {
			if in.Unanswered != "" {
				return Filing{Refusal: fmt.Sprintf("%s/%s%03d.md is not settled: %s", in.Dir, in.Prefix, last, in.Unanswered)}
			}
			if in.Current {
				return Filing{Refusal: fmt.Sprintf("%s already has %s%03d.md: one round, then the author answers it; there is no second round while it is current", in.Dir, in.Prefix, last)}
			}
		}
		return Filing{Number: last + 1}
	}
	if in.Mode == "final" && len(in.OnMain) > 0 {
		best := last
		for _, n := range in.OnMain {
			if n > best {
				best = n
			}
		}
		if in.Step != nil {
			if in.Frontier && in.Step.Kind == "settled" {
				return Filing{Number: best + 1}
			}
			f := stepFiling(in.Dir, in.Prefix, *in.Step)
			if f.Refusal != "" {
				return f
			}
			if f.Number < best+1 {
				f.Number = best + 1
			}
			return f
		}
		return Filing{Number: best + 1}
	}
	if in.Mode == "final" && in.Frontier && in.Step != nil && in.Step.Kind == "settled" {
		return Filing{Number: last + 1}
	}
	if in.Mode != "raft" && in.Step != nil {
		return stepFiling(in.Dir, in.Prefix, *in.Step)
	}
	if in.Mode == "raft" {
		grouped, err := ParseGrouped(in.Grouped)
		if err != nil {
			return Filing{Refusal: fmt.Sprintf("%s: %v: fix it before a review runs", in.RaftID, err)}
		}
		if len(grouped) > 0 {
			if covering := CoveringReview(in.Reviews, grouped); covering != "" {
				return Filing{Refusal: fmt.Sprintf("%s already has %s, which quotes %s's current grouped: record: one review per record, then the author answers it; there is no second round of it", in.Dir, covering, in.RaftID)}
			}
			return Filing{Number: last + 1}
		}
	}
	if last >= 1 {
		return Filing{Refusal: fmt.Sprintf("%s already has %s%03d.md: one round, then the author answers it; there is no second round", in.Dir, in.Prefix, last)}
	}
	return Filing{Number: 1}
}

func stepFiling(dir, prefix string, step RoundStep) Filing {
	file := fmt.Sprintf("%s/%s%03d.md", dir, prefix, step.Number)
	switch step.Kind {
	case "file":
		return Filing{Number: step.Number}
	case "malformed", "rule":
		if step.Reason != "" {
			return Filing{Refusal: dir + "/" + step.Reason}
		}
		return Filing{Refusal: file}
	case "answer":
		if step.Number >= step.Max {
			return Filing{Refusal: fmt.Sprintf("%s is not answered: it is round %d of %d, the last; what stays open goes to the human", file, step.Number, step.Max)}
		}
		return Filing{Refusal: fmt.Sprintf("%s is not answered: answer every finding in its refute file before round %d", file, step.Number+1)}
	}
	return Filing{Refusal: fmt.Sprintf("%s settled the review (approve, or answered at round %d of %d): there is no further round", file, step.Number, step.Max)}
}
