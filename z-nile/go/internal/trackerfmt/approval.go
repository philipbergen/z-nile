package trackerfmt

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// ApprovalModeOrder defines the strict total order auto < post-code < pre-code < both.
var ApprovalModeOrder = []string{"auto", "post-code", "pre-code", "both"}

// ApprovalWaitInput carries the facts needed to evaluate whether a unit waits for human approval.
type ApprovalWaitInput struct {
	Stage            string
	Mode             string
	Approval         string
	Changed          []string
	Guesses          int
	Lands            bool
	ReworkOpen       bool
	ReworkSince      *int
	PostCodeApproved bool
}

// ApprovalWaitVerdict is the state and plain-English reason returned by EvalApprovalWaiting.
type ApprovalWaitVerdict struct {
	State string
	Why   string
}

// ZeroApprovalMember describes one member line inside a zero-approval landing digest.
type ZeroApprovalMember struct {
	ID       string
	Title    string
	Type     string
	Risk     string
	Approval string
}

// ZeroApprovalDigest holds the summary fields for a zero-approval auto raft landing.
type ZeroApprovalDigest struct {
	Raft    string
	Mode    string
	Risk    string
	Verdict string
	Guesses int
	Rework  int
	Members []ZeroApprovalMember
}

var (
	approvalDecisionRe = regexp.MustCompile(`(?m)^Approval decision \(user, \d{4}-\d{2}-\d{2}\): \S`)
	approvalHeadingRe  = regexp.MustCompile(`^#+\s*`)
	approvalQuoteRe    = regexp.MustCompile(`^>\s*`)
	approvalBulletRe   = regexp.MustCompile(`^[-*+]\s+`)
	approvalNumberRe   = regexp.MustCompile(`^\d+[.)]\s+`)
	approvalLineRe     = regexp.MustCompile(`^approval\s*:\s*(.*?)\s*$`)
	approvalWordRe     = regexp.MustCompile(`^([A-Za-z0-9-]+)(?:\s+([A-Za-z0-9-]+))?`)
)

// ParseApprovalMode validates an optional approval frontmatter value ("" when omitted).
func ParseApprovalMode(value string) (string, error) {
	if value == "" {
		return "", nil
	}
	if ApprovalRank(value) >= 0 {
		return value, nil
	}
	return "", fmt.Errorf("approval is %s: auto, post-code, pre-code or both", value)
}

// ApprovalRank returns the rank 0..3 for a valid approval mode, or -1 otherwise.
func ApprovalRank(mode string) int {
	for i, m := range ApprovalModeOrder {
		if m == mode {
			return i
		}
	}
	return -1
}

// DefaultApprovalMode returns the modern default approval mode for a risk level and issue type.
func DefaultApprovalMode(risk, issueType string) string {
	switch risk {
	case "easy":
		return "auto"
	case "risky":
		return "pre-code"
	default:
		if issueType == "chore" || issueType == "defect" {
			return "auto"
		}
		return "post-code"
	}
}

// ResolveApprovalMode validates explicit if set, else applies legacy or modern defaulting from preCodeOff.
func ResolveApprovalMode(explicit, risk, issueType string, preCodeOff bool) (string, error) {
	parsed, err := ParseApprovalMode(explicit)
	if err != nil {
		return "", err
	}
	if parsed != "" {
		return parsed, nil
	}
	if !preCodeOff {
		if risk == "easy" {
			return "auto", nil
		}
		return "pre-code", nil
	}
	return DefaultApprovalMode(risk, issueType), nil
}

// StrictestApproval returns the highest-ranked valid mode under auto < post-code < pre-code < both, defaulting to auto.
func StrictestApproval(modes []string) string {
	best := -1
	for _, m := range modes {
		if r := ApprovalRank(m); r > best {
			best = r
		}
	}
	if best < 0 {
		return "auto"
	}
	return ApprovalModeOrder[best]
}

// EffectiveApprovalFloor returns the stricter of originMode and localMode so branch edits never downgrade origin/main.
func EffectiveApprovalFloor(originMode, localMode string) string {
	return StrictestApproval([]string{originMode, localMode})
}

// IsBuiltLayer reports whether an active layer has commits beyond tracker: start/approve.
func IsBuiltLayer(onlyStart bool, commits int) bool {
	return !onlyStart && commits > 0
}

func stripCodeFences(text string) string {
	var b strings.Builder
	fenced := false
	for _, line := range strings.Split(text, "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "```") || strings.HasPrefix(trim, "~~~") {
			fenced = !fenced
			continue
		}
		if fenced {
			continue
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return b.String()
}

// ApprovalDowngradeProblem reports a downgrade from oldMode to newMode without an unfenced owner ruling line.
func ApprovalDowngradeProblem(id, oldMode, newMode, doc string) string {
	if oldMode == "" {
		return ""
	}
	if ApprovalRank(newMode) >= ApprovalRank(oldMode) {
		return ""
	}
	if approvalDecisionRe.MatchString(stripCodeFences(doc)) {
		return ""
	}
	return fmt.Sprintf("%s: approval downgraded from %s to %s without an Approval decision (user, YYYY-MM-DD): line", id, oldMode, newMode)
}

func approvalValueOfLine(line string) (string, bool) {
	plain := strings.TrimSpace(line)
	for i := 0; i <= len(plain); i++ {
		before := plain
		plain = strings.TrimSpace(approvalHeadingRe.ReplaceAllString(plain, ""))
		plain = strings.TrimSpace(approvalQuoteRe.ReplaceAllString(plain, ""))
		plain = strings.TrimSpace(approvalBulletRe.ReplaceAllString(plain, ""))
		plain = strings.TrimSpace(approvalNumberRe.ReplaceAllString(plain, ""))
		if plain == before {
			break
		}
	}
	plain = strings.ReplaceAll(plain, "**", "")
	plain = strings.ReplaceAll(plain, "__", "")
	plain = strings.ReplaceAll(plain, "`", "")
	plain = strings.ToLower(plain)
	m := approvalLineRe.FindStringSubmatch(plain)
	if m == nil {
		return "", false
	}
	return m[1], true
}

// ApprovalRaisedBy parses unfenced Approval: lines in reviews and returns only ratchet-up mode raises.
func ApprovalRaisedBy(reviews []string, currentModes map[string]string) (map[string]string, string) {
	ids := make([]string, 0, len(currentModes))
	for id := range currentModes {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := make(map[string]string)
	for _, text := range reviews {
		fenced := false
		for _, line := range strings.Split(text, "\n") {
			trim := strings.TrimSpace(line)
			if strings.HasPrefix(trim, "```") || strings.HasPrefix(trim, "~~~") {
				fenced = !fenced
				continue
			}
			if fenced {
				continue
			}
			rest, ok := approvalValueOfLine(line)
			if !ok {
				continue
			}
			first, second := "", ""
			if m := approvalWordRe.FindStringSubmatch(rest); m != nil {
				first, second = m[1], m[2]
			}
			var ticket, word string
			if ApprovalRank(first) >= 0 {
				if len(ids) != 1 {
					return nil, fmt.Sprintf("a review has the line %q: name the ticket (Approval: <ticket> <mode>) in a raft of several", trim)
				}
				ticket, word = ids[0], first
			} else if _, known := currentModes[first]; first != "" && known {
				ticket, word = first, second
				if ApprovalRank(word) < 0 {
					return nil, fmt.Sprintf("a review has the line %q: approval mode must be auto, post-code, pre-code or both", trim)
				}
			} else if first != "" && second != "" {
				return nil, fmt.Sprintf("a review has the line %q: no ticket %s in the raft's issues: list", trim, first)
			} else {
				return nil, fmt.Sprintf("a review has the line %q: approval mode must be auto, post-code, pre-code or both", trim)
			}
			if ApprovalRank(word) > ApprovalRank(currentModes[ticket]) && ApprovalRank(word) > ApprovalRank(out[ticket]) {
				out[ticket] = word
			}
		}
	}
	return out, ""
}

// EvalApprovalWaiting evaluates the canonical approval waiting state machine, failing closed on unknown modes.
func EvalApprovalWaiting(in ApprovalWaitInput) ApprovalWaitVerdict {
	if in.Stage == "draft" {
		return ApprovalWaitVerdict{State: "working", Why: "its design is not ready"}
	}
	if in.ReworkOpen {
		return ApprovalWaitVerdict{State: "working", Why: "a rework is open"}
	}
	if in.Approval == "bad" {
		return ApprovalWaitVerdict{State: "waits", Why: "approval.md does not parse"}
	}
	if in.ReworkSince != nil {
		return ApprovalWaitVerdict{State: "waits", Why: fmt.Sprintf("reworked since approval (W%d)", *in.ReworkSince)}
	}
	if in.Approval == "guesses" || in.Approval == "stale" || in.Approval == "changed" {
		parts := "design"
		if len(in.Changed) > 0 {
			parts = strings.Join(in.Changed, ", ")
		}
		return ApprovalWaitVerdict{State: "waits", Why: "changed: " + parts}
	}
	if in.Approval != "none" && in.Approval != "holds" {
		return ApprovalWaitVerdict{State: "waits", Why: fmt.Sprintf("unknown approval state %q", in.Approval)}
	}
	switch in.Mode {
	case "auto":
		if in.Approval == "none" && (in.Guesses > 0 || in.Lands) {
			return ApprovalWaitVerdict{State: "waits", Why: fmt.Sprintf("no approval (%d guesses)", in.Guesses)}
		}
		return ApprovalWaitVerdict{State: "clear", Why: "nothing to approve"}
	case "post-code":
		if in.Stage != "built" {
			return ApprovalWaitVerdict{State: "clear", Why: "nothing to approve"}
		}
		if in.Approval == "none" {
			return ApprovalWaitVerdict{State: "waits", Why: fmt.Sprintf("awaiting post-code approval (%d guesses)", in.Guesses)}
		}
		return ApprovalWaitVerdict{State: "clear", Why: "nothing to approve"}
	case "pre-code":
		if in.Approval == "none" {
			return ApprovalWaitVerdict{State: "waits", Why: fmt.Sprintf("no approval (%d guesses)", in.Guesses)}
		}
		return ApprovalWaitVerdict{State: "clear", Why: "nothing to approve"}
	case "both":
		if in.Approval == "none" {
			return ApprovalWaitVerdict{State: "waits", Why: fmt.Sprintf("no approval (%d guesses)", in.Guesses)}
		}
		if in.Stage == "built" && !in.PostCodeApproved {
			return ApprovalWaitVerdict{State: "waits", Why: "awaiting post-code approval (both)"}
		}
		return ApprovalWaitVerdict{State: "clear", Why: "nothing to approve"}
	default:
		return ApprovalWaitVerdict{State: "waits", Why: fmt.Sprintf("unknown approval mode %q", in.Mode)}
	}
}

// FormatZeroApprovalDigest formats the read-only summary block printed when an auto raft lands with 0 approvals.
func FormatZeroApprovalDigest(d ZeroApprovalDigest) string {
	ids := make([]string, len(d.Members))
	for i, m := range d.Members {
		ids[i] = m.ID
	}
	var b strings.Builder
	fmt.Fprintf(&b, "approval-digest: %s landed with 0 approvals (mode=%s, members=%s, risk=%s, guesses=%d, rework=%d, review=%s)\n",
		d.Raft, d.Mode, strings.Join(ids, ","), d.Risk, d.Guesses, d.Rework, d.Verdict)
	for _, m := range d.Members {
		fmt.Fprintf(&b, "  - %s: %s [type=%s, risk=%s, approval=%s]\n",
			m.ID, m.Title, m.Type, m.Risk, m.Approval)
	}
	return strings.TrimRight(b.String(), "\n")
}
