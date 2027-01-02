package stateutil

import (
	"fmt"
	"regexp"
	"strings"

	"znile/internal/cmd/cli"
)

// CloseKey is the frontmatter key written when closing an issue as won't do.
const CloseKey = "wont_do"

// CloseFacts collects the facts CloseRefusal inspects before closing an item.
type CloseFacts struct {
	ID         string
	Kind       string
	Where      string
	Status     string
	Raft       string
	Dependents []string
}

var closeStampRe = regexp.MustCompile(`^closed-[A-Za-z]+-[A-Za-z]+-[A-Za-z]+$`)

// CheckCloseReason validates --reason for ./zn close, returning "" when valid.
func CheckCloseReason(reason string, hasReason bool) string {
	if !hasReason || strings.TrimSpace(reason) == "" {
		return `close needs --reason "<why it won't be done>"`
	}
	if strings.ContainsAny(reason, "\n\r") {
		return "a reason is one line: it is the document's wont_do: line"
	}
	return ""
}

// CloseRefusal returns the first refusal reason for closing an item on how ("origin/main" or "this tree"), or "".
func CloseRefusal(f CloseFacts, how string) string {
	id := f.ID
	if f.Kind == "raft" {
		return fmt.Sprintf("%s is a raft: close takes an issue (a raft is emptied with zn unfold and retired with zn recombine, or given back with zn release or zn stop)", id)
	}
	if f.Where == "none" {
		return fmt.Sprintf("%s is not on %s", id, how)
	}
	if f.Where == "done" {
		return fmt.Sprintf("%s is done: a done issue is not closed", id)
	}
	if f.Where == "active" {
		raft := f.Raft
		if raft == "" {
			raft = "<raft>"
		}
		return fmt.Sprintf("%s is readied (in active/): give its raft back with zn stop %s, then close it", id, raft)
	}
	if f.Status == "closed" {
		return fmt.Sprintf("%s is already closed", id)
	}
	if f.Status == "blocked" {
		return fmt.Sprintf("%s is blocked: resolve it first (./zn resolve %s abort), then close it", id, id)
	}
	if f.Status == "preparing" {
		return fmt.Sprintf("%s is being prepared (preparing on %s): its holder gives it back first (zn status %s new)", id, how, id)
	}
	if f.Raft != "" {
		return fmt.Sprintf("%s is in %s: z-raft takes it out first (zn unfold %s %s), then close it", id, f.Raft, f.Raft, id)
	}
	if len(f.Dependents) > 0 {
		return fmt.Sprintf("%s is named in the depends_on of %s: drop it there first (by pull request), or close those too", id, strings.Join(f.Dependents, ", "))
	}
	return ""
}

// CloseEdit sets status: stamp and appends wont_do: trimmed(reason) in text's frontmatter.
func CloseEdit(text, reason, stamp string) (string, bool) {
	stamped, err := WithFront(text, "status", stamp)
	if err != nil {
		return "", false
	}
	closed, err := WithFront(stamped, CloseKey, strings.TrimSpace(reason))
	if err != nil {
		return "", false
	}
	return closed, true
}

// CloseGuard validates that after is an exact close of before, returning "" when valid.
func CloseGuard(before, after string) string {
	bf := cli.LenientFront(before)
	if !strings.HasPrefix(before, "---\n") || !strings.Contains(before[4:], "\n---") {
		return "the document has no frontmatter"
	}
	if _, hasKey := bf[CloseKey]; cli.IsClosed(bf) || hasKey {
		return "the document is already closed or carries wont_do:"
	}
	af := cli.LenientFront(after)
	if !strings.HasPrefix(after, "---\n") || !strings.Contains(after[4:], "\n---") {
		return "the closed document has no frontmatter"
	}
	stamp := af["status"]
	if !closeStampRe.MatchString(stamp) {
		return "a close stamps status: closed-<three words>"
	}
	reason, hasReason := af[CloseKey]
	if bad := CheckCloseReason(reason, hasReason); bad != "" {
		return bad
	}
	want, ok := CloseEdit(before, reason, stamp)
	if !ok || want != after {
		return "a close changes only the status: line and appends one wont_do: line"
	}
	return ""
}

// ClosedDoc reports whether text carries a closed status or a wont_do: frontmatter key.
func ClosedDoc(text string) bool {
	if !strings.HasPrefix(text, "---\n") || !strings.Contains(text[4:], "\n---") {
		return false
	}
	fm := cli.LenientFront(text)
	if cli.IsClosed(fm) {
		return true
	}
	_, hasKey := fm[CloseKey]
	return hasKey
}

// GrepHits interprets git grep -l output fail-closed: exit 0 returns lines, exit 1 with empty stdout returns empty, anything else errors.
func GrepHits(stdout string, exitCode int) ([]string, error) {
	if exitCode == 0 {
		out := make([]string, 0)
		for _, line := range strings.Split(stdout, "\n") {
			if line != "" {
				out = append(out, line)
			}
		}
		return out, nil
	}
	if exitCode == 1 && strings.TrimSpace(stdout) == "" {
		return []string{}, nil
	}
	return nil, fmt.Errorf("git grep for dependents failed (exit %d): refusing rather than reading it as none", exitCode)
}
