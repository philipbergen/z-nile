package trackerfmt

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// AcceptanceChange describes one modified, added, or deleted sequestered path from a raw git diff.
type AcceptanceChange struct {
	IssueID string
	RelPath string
	Path    string
	InDone  bool
	Status  string
	OldMode string
	NewMode string
	OldBlob string
	NewBlob string
}

// AcceptanceAudit holds one parsed unfenced Acceptance audit: line from a final review.
type AcceptanceAudit struct {
	IssueID string
	Status  string
	Note    string
	RawLine string
}

// AcceptanceAdaptationReport pairs one sequestered change with its covering guess and review audit status.
type AcceptanceAdaptationReport struct {
	Change          AcceptanceChange
	GuessID         string
	AuditStatus     string
	AuditNote       string
	NeedsReapproval bool
}

// AcceptanceGateInput holds all pure inputs for validating acceptance/ adaptations on a raft or issue.
type AcceptanceGateInput struct {
	Changes           []AcceptanceChange
	GuessesByIssue    map[string][]Guess
	GuessErrByIssue   map[string]string
	AllMemberIDs      []string
	TargetIDs         []string
	ReviewText        string
	ReviewName        string
	BaseOverrides     map[string]Overrides
	TipOverrides      map[string]Overrides
	BaseTargetTypes   map[string]string
	TipTargetTypes    map[string]string
	DoneCheckInputs   map[string]DoneCheckDigestInput
	PostApprovalEdits map[string][]string
}

// AcceptanceGateResult separates structural/audit Problems from PostApprovalEdits ApprovalProblems.
type AcceptanceGateResult struct {
	Reports          []AcceptanceAdaptationReport
	Audits           []AcceptanceAudit
	Problems         []string
	ApprovalProblems []string
}

var (
	acceptanceAuditLineRe = regexp.MustCompile(`^acceptance\s+audit\s*:\s*(.*)$`)
	auditBareRe           = regexp.MustCompile(`(?i)^(pass|fail)(?:\s*[—–:-]\s*(.*)|\s+(.*)|)$`)
	auditWithIDRe         = regexp.MustCompile(`(?i)^([A-Za-z0-9]+)\s+(pass|fail)(?:\s*[—–:-]\s*(.*)|\s+(.*)|)$`)
	auditStatusOnlyRe     = regexp.MustCompile(`^([A-Za-z0-9]+)\s+([A-Za-z0-9_-]+)`)
)

func isRegularMode(mode string) bool {
	return mode == "100644" || mode == "100755"
}

func isPathTokenChar(b byte) bool {
	return (b >= 'a' && b <= 'z') ||
		(b >= 'A' && b <= 'Z') ||
		(b >= '0' && b <= '9') ||
		b == '_' || b == '.' || b == '/' || b == '-'
}

// containsPathToken reports whether relPath appears in text as a bounded path token
// (not a prefix/suffix of a longer filename such as acceptance/foo.go.bak).
func containsPathToken(text, relPath string) bool {
	if relPath == "" || text == "" {
		return false
	}
	off := 0
	for {
		idx := strings.Index(text[off:], relPath)
		if idx < 0 {
			return false
		}
		start := off + idx
		end := start + len(relPath)
		leftOK := start == 0 || !isPathTokenChar(text[start-1])
		rightOK := end == len(text) || !isPathTokenChar(text[end])
		if leftOK && rightOK {
			return true
		}
		off = start + 1
	}
}

func acceptanceAuditValueOfLine(line string) (string, bool) {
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
	lower := strings.ToLower(plain)
	if !strings.HasPrefix(lower, "acceptance") {
		return "", false
	}
	loc := acceptanceAuditLineRe.FindStringSubmatchIndex(lower)
	if loc == nil {
		return "", false
	}
	// Preserve original casing of the payload after the colon.
	colonIdx := strings.IndexByte(plain, ':')
	if colonIdx < 0 {
		return "", false
	}
	return strings.TrimSpace(plain[colonIdx+1:]), true
}

// ParseAcceptanceAudits parses unfenced Acceptance audit: lines in reviewText against allMemberIDs, failing closed on ambiguity.
func ParseAcceptanceAudits(reviewText string, allMemberIDs []string) ([]AcceptanceAudit, string) {
	memberSet := make(map[string]bool, len(allMemberIDs))
	for _, id := range allMemberIDs {
		if id != "" {
			memberSet[id] = true
		}
	}
	var audits []AcceptanceAudit
	hasPass := make(map[string]bool)
	hasFail := make(map[string]bool)
	fenced := false
	for _, line := range strings.Split(reviewText, "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "```") || strings.HasPrefix(trim, "~~~") {
			fenced = !fenced
			continue
		}
		if fenced {
			continue
		}
		payload, ok := acceptanceAuditValueOfLine(line)
		if !ok {
			continue
		}
		if payload == "" {
			return audits, fmt.Sprintf("Acceptance audit: line %q is empty", trim)
		}
		var issueID, status, note string
		if m := auditBareRe.FindStringSubmatchIndex(payload); m != nil {
			if len(allMemberIDs) != 1 {
				return audits, fmt.Sprintf("Acceptance audit: line %q omits the ticket id in a multi-member raft (use Acceptance audit: <id> <pass|fail> — <reason>)", trim)
			}
			issueID = allMemberIDs[0]
			status = strings.ToLower(payload[m[2]:m[3]])
			if m[4] >= 0 {
				note = strings.TrimSpace(payload[m[4]:m[5]])
			} else if m[6] >= 0 {
				return audits, fmt.Sprintf("Acceptance audit: line %q needs a separator (—, -, or :) before the reason", trim)
			}
		} else if m := auditWithIDRe.FindStringSubmatchIndex(payload); m != nil {
			issueID = payload[m[2]:m[3]]
			if !memberSet[issueID] {
				return audits, fmt.Sprintf("Acceptance audit: line %q names unknown ticket %s (not in raft issues: list)", trim, issueID)
			}
			status = strings.ToLower(payload[m[4]:m[5]])
			if m[6] >= 0 {
				note = strings.TrimSpace(payload[m[6]:m[7]])
			} else if m[8] >= 0 {
				return audits, fmt.Sprintf("Acceptance audit: line %q needs a separator (—, -, or :) before the reason", trim)
			}
		} else if sm := auditStatusOnlyRe.FindStringSubmatch(payload); sm != nil {
			if !memberSet[sm[1]] {
				return audits, fmt.Sprintf("Acceptance audit: line %q names unknown ticket %s or invalid status %q (expected pass or fail)", trim, sm[1], sm[2])
			}
			return audits, fmt.Sprintf("Acceptance audit: line %q has invalid status %q (expected pass or fail)", trim, sm[2])
		} else {
			return audits, fmt.Sprintf("Acceptance audit: line %q does not match Acceptance audit: <id> <pass|fail> — <reason>", trim)
		}
		if note == "" {
			return audits, fmt.Sprintf("Acceptance audit: line %q has an empty reason", trim)
		}
		if status == "pass" {
			hasPass[issueID] = true
		} else {
			hasFail[issueID] = true
		}
		audits = append(audits, AcceptanceAudit{
			IssueID: issueID,
			Status:  status,
			Note:    note,
			RawLine: trim,
		})
	}
	for _, id := range sortedConflictIDs(hasPass, hasFail) {
		return audits, fmt.Sprintf("Acceptance audit: %s has conflicting pass and fail entries (fail blocks landing)", id)
	}
	return audits, ""
}

func sortedConflictIDs(a, b map[string]bool) []string {
	var out []string
	for id := range a {
		if b[id] {
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}

// HasAdaptationGuess returns the first --step build guess naming relPath as a bounded path token.
func HasAdaptationGuess(guesses []Guess, relPath string) (Guess, bool) {
	for _, g := range guesses {
		if g.Step != "build" {
			continue
		}
		if containsPathToken(g.Open, relPath) || containsPathToken(g.Chose, relPath) {
			return g, true
		}
	}
	return Guess{}, false
}

// CheckAcceptanceAdaptations validates sequestered changes against guesses, Overrides:, review audits, and post-approval edits.
func CheckAcceptanceAdaptations(in AcceptanceGateInput) AcceptanceGateResult {
	var res AcceptanceGateResult
	revLabel := in.ReviewName
	if revLabel == "" {
		revLabel = "(no final-review)"
	}

	audits, parseProb := ParseAcceptanceAudits(in.ReviewText, in.AllMemberIDs)
	res.Audits = audits
	if parseProb != "" {
		res.Problems = append(res.Problems, parseProb)
	}

	passByIssue := make(map[string][]AcceptanceAudit)
	failByIssue := make(map[string][]AcceptanceAudit)
	for _, a := range audits {
		if a.Status == "fail" {
			failByIssue[a.IssueID] = append(failByIssue[a.IssueID], a)
			res.Problems = append(res.Problems, fmt.Sprintf("%s: Acceptance audit fail in %s: %s", a.IssueID, revLabel, a.Note))
		} else {
			passByIssue[a.IssueID] = append(passByIssue[a.IssueID], a)
		}
	}

	targetSet := make(map[string]bool, len(in.TargetIDs))
	for _, id := range in.TargetIDs {
		targetSet[id] = true
	}

	checkedOverrides := make(map[string]bool)
	checkedGuessErr := make(map[string]bool)
	postReported := make(map[string]bool)

	for _, ch := range in.Changes {
		if ch.RelPath == "acceptance/watch.txt" {
			continue
		}
		if ch.RelPath != "check.sh" && !strings.HasPrefix(ch.RelPath, "acceptance/") {
			res.Problems = append(res.Problems, fmt.Sprintf("%s: %s is a non-canonical case variant of a sequestered path (refused)", ch.IssueID, ch.RelPath))
			continue
		}
		if ch.RelPath == "check.sh" {
			if !ch.InDone {
				res.Problems = append(res.Problems, fmt.Sprintf("%s: check.sh may not be edited during execution", ch.IssueID))
				continue
			}
			if targetSet[ch.IssueID] {
				res.Problems = append(res.Problems, fmt.Sprintf("%s: check.sh may not be edited during execution (done check.sh belongs to a landing target)", ch.IssueID))
				continue
			}
			if ch.Status == "T" {
				res.Problems = append(res.Problems, fmt.Sprintf("%s: %s has non-regular file mode (%s -> %s); only 100644/100755 files may be adapted", ch.IssueID, ch.RelPath, ch.OldMode, ch.NewMode))
				continue
			}
			if ch.Status != "M" {
				switch ch.Status {
				case "A":
					res.Problems = append(res.Problems, fmt.Sprintf("%s: adding %s is refused (only existing regular done check.sh files may have digests updated)", ch.IssueID, ch.RelPath))
				case "D":
					res.Problems = append(res.Problems, fmt.Sprintf("%s: deleting %s is refused (only existing regular done check.sh files may have digests updated)", ch.IssueID, ch.RelPath))
				default:
					res.Problems = append(res.Problems, fmt.Sprintf("%s: %s has disallowed change status %q (only modification M is allowed)", ch.IssueID, ch.RelPath, ch.Status))
				}
				continue
			}
			if !isRegularMode(ch.OldMode) || !isRegularMode(ch.NewMode) {
				res.Problems = append(res.Problems, fmt.Sprintf("%s: %s has non-regular file mode (%s -> %s); only 100644/100755 files may be adapted", ch.IssueID, ch.RelPath, ch.OldMode, ch.NewMode))
				continue
			}
			var declaringIDs []string
			var declaringOvs []Overrides
			refusedDecl := false
			for _, tid := range in.TargetIDs {
				baseOv, hasBase := in.BaseOverrides[tid]
				tipOv, hasTip := in.TipOverrides[tid]
				if !baseOv.HasPathToken(ch.Path) && !tipOv.HasPathToken(ch.Path) {
					continue
				}
				if !hasBase || !hasTip || !OverridesEqual(baseOv, tipOv) {
					res.Problems = append(res.Problems, fmt.Sprintf("%s: Overrides: in Regression guard changed alongside %s (refused)", tid, ch.Path))
					refusedDecl = true
					continue
				}
				baseType := in.BaseTargetTypes[tid]
				tipType := in.TipTargetTypes[tid]
				if baseType != tipType {
					res.Problems = append(res.Problems, fmt.Sprintf("%s: frontmatter type changed between base (%q) and tip (%q) alongside %s (refused)", tid, baseType, tipType, ch.Path))
					refusedDecl = true
					continue
				}
				if baseType != "chore" || tipType != "chore" {
					res.Problems = append(res.Problems, fmt.Sprintf("%s: only a target chore may declare %s in Overrides: (got type %q)", tid, ch.Path, baseType))
					refusedDecl = true
					continue
				}
				if baseOv.OK && tipOv.OK && !baseOv.IsNone {
					declaringIDs = append(declaringIDs, tid)
					declaringOvs = append(declaringOvs, baseOv)
				}
			}
			if refusedDecl {
				continue
			}
			if len(declaringIDs) == 0 {
				res.Problems = append(res.Problems, fmt.Sprintf("%s: check.sh may not be edited during execution (not declared in any target chore's Overrides:)", ch.IssueID))
				continue
			}
			dIn, ok := in.DoneCheckInputs[ch.Path]
			if !ok {
				res.Problems = append(res.Problems, fmt.Sprintf("%s: check.sh may not be edited during execution (missing base/tip digest input)", ch.IssueID))
				continue
			}
			if why := ValidateDoneCheckDigest(dIn, declaringOvs); why != "" {
				res.Problems = append(res.Problems, fmt.Sprintf("%s: %s digest override refused: %s", ch.IssueID, ch.Path, why))
				continue
			}
			res.Reports = append(res.Reports, AcceptanceAdaptationReport{
				Change:      ch,
				GuessID:     "Overrides:" + strings.Join(declaringIDs, ","),
				AuditStatus: "digest-ok",
			})
			continue
		}
		if !targetSet[ch.IssueID] {
			res.Problems = append(res.Problems, fmt.Sprintf("%s: %s belongs to an item outside this landing target", ch.IssueID, ch.RelPath))
			continue
		}
		if ch.Status != "M" {
			switch ch.Status {
			case "A":
				res.Problems = append(res.Problems, fmt.Sprintf("%s: adding %s is refused (only existing regular files under acceptance/ may be adapted)", ch.IssueID, ch.RelPath))
			case "D":
				res.Problems = append(res.Problems, fmt.Sprintf("%s: deleting %s is refused (only existing regular files under acceptance/ may be adapted)", ch.IssueID, ch.RelPath))
			default:
				res.Problems = append(res.Problems, fmt.Sprintf("%s: %s has disallowed change status %q (only modification M is allowed)", ch.IssueID, ch.RelPath, ch.Status))
			}
			continue
		}
		if !isRegularMode(ch.OldMode) || !isRegularMode(ch.NewMode) {
			res.Problems = append(res.Problems, fmt.Sprintf("%s: %s has non-regular file mode (%s -> %s); only 100644/100755 files may be adapted", ch.IssueID, ch.RelPath, ch.OldMode, ch.NewMode))
			continue
		}

		if !checkedOverrides[ch.IssueID] {
			checkedOverrides[ch.IssueID] = true
			baseOv, hasBase := in.BaseOverrides[ch.IssueID]
			tipOv, hasTip := in.TipOverrides[ch.IssueID]
			if (hasBase || hasTip) && !OverridesEqual(baseOv, tipOv) {
				res.Problems = append(res.Problems, fmt.Sprintf("%s: Overrides: in Regression guard changed alongside %s (refused)", ch.IssueID, ch.RelPath))
			}
		}

		rep := AcceptanceAdaptationReport{
			Change:      ch,
			GuessID:     "MISSING",
			AuditStatus: "MISSING",
		}

		if gErr := in.GuessErrByIssue[ch.IssueID]; gErr != "" {
			if !checkedGuessErr[ch.IssueID] {
				checkedGuessErr[ch.IssueID] = true
				res.Problems = append(res.Problems, fmt.Sprintf("%s: guesses.md does not parse (%s) while adapting %s", ch.IssueID, gErr, ch.RelPath))
			}
		} else if g, ok := HasAdaptationGuess(in.GuessesByIssue[ch.IssueID], ch.RelPath); ok {
			rep.GuessID = g.ID
		} else {
			res.Problems = append(res.Problems, fmt.Sprintf("%s: %s is missing a --step build guess in guesses.md", ch.IssueID, ch.RelPath))
		}

		matchedFail := false
		for _, fa := range failByIssue[ch.IssueID] {
			if containsPathToken(fa.Note, ch.RelPath) {
				rep.AuditStatus = "fail"
				rep.AuditNote = fa.Note
				matchedFail = true
				break
			}
		}
		if !matchedFail {
			matchedPass := false
			for _, pa := range passByIssue[ch.IssueID] {
				if containsPathToken(pa.Note, ch.RelPath) {
					rep.AuditStatus = "pass"
					rep.AuditNote = pa.Note
					matchedPass = true
					break
				}
			}
			if !matchedPass {
				if len(failByIssue[ch.IssueID]) > 0 {
					rep.AuditStatus = "fail"
					rep.AuditNote = failByIssue[ch.IssueID][0].Note
				}
				res.Problems = append(res.Problems, fmt.Sprintf("%s: %s is missing a passing Acceptance audit: line in %s", ch.IssueID, ch.RelPath, revLabel))
			}
		}

		if slices.Contains(in.PostApprovalEdits[ch.IssueID], ch.RelPath) {
			rep.NeedsReapproval = true
			key := ch.IssueID + "\x00" + ch.RelPath
			if !postReported[key] {
				postReported[key] = true
				res.ApprovalProblems = append(res.ApprovalProblems, fmt.Sprintf("%s: %s was edited after approval.md; run zn approve %s again", ch.IssueID, ch.RelPath, ch.IssueID))
			}
		}

		res.Reports = append(res.Reports, rep)
	}

	return res
}

// FormatAcceptanceSummary returns concise summary lines for adapted files and audit lines, or nil when none exist.
func FormatAcceptanceSummary(res AcceptanceGateResult, reviewName string) []string {
	if len(res.Reports) == 0 && len(res.Audits) == 0 {
		return nil
	}
	revLabel := reviewName
	if revLabel == "" {
		revLabel = "(no final-review)"
	}
	var lines []string
	reportedIssues := make(map[string]bool, len(res.Reports))
	for _, rep := range res.Reports {
		reportedIssues[rep.Change.IssueID] = true
		note := ""
		if rep.AuditNote != "" {
			note = ": " + rep.AuditNote
		}
		reapp := ""
		if rep.NeedsReapproval {
			reapp = ", needs re-approval"
		}
		lines = append(lines, fmt.Sprintf("acceptance adaptation: %s (guess %s, audit %s in %s%s%s)",
			rep.Change.RelPath, rep.GuessID, rep.AuditStatus, revLabel, note, reapp))
	}
	for _, a := range res.Audits {
		if reportedIssues[a.IssueID] {
			continue
		}
		lines = append(lines, fmt.Sprintf("acceptance audit: %s %s in %s: %s",
			a.IssueID, a.Status, revLabel, a.Note))
	}
	return lines
}
