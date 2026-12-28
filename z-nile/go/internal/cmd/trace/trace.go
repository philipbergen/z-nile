// Package trace implements the native Go handler for `./zn trace <R-id> [--check]`.
package trace

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"znile/internal/added"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/completion"
	"znile/internal/gitx"
	"znile/internal/handoff"
	"znile/internal/store"
	"znile/internal/trackerfmt"
)

// Claim describes one derived P/S/AC claim for a raft ticket.
type Claim struct {
	ID       string
	Issue    string
	Kind     string
	Text     string
	RowLabel string
}

// IssueDoc bundles one raft member's documents, check.sh, and recorded green spec results.
type IssueDoc struct {
	ID           string
	DocPath      string
	CheckPath    string
	DirPath      string
	Home         string
	CapturedText string
	DocText      string
	CheckText    string
	HasCheck     bool
	ResultsPath  string
	ResultsText  string
	HasResults   bool
}

// LayerCommit describes one commit on a raft layer branch.
type LayerCommit struct {
	SHA       string
	Parent    string
	Subject   string
	Files     []string
	SyncMerge bool
}

// LayerHistory describes one raft layer's git commit sequence for stale checking.
type LayerHistory struct {
	Name           string
	Issue          string
	Title          string
	Base           string
	Tip            string
	StackedOnBelow bool
	Commits        []LayerCommit
}

// ClaimRow describes one parsed row of the `## Claims` table in trace.md.
type ClaimRow struct {
	RawClaim string
	ClaimID  string
	Design   string
	Test     string
	Code     string
}

// SourceRow describes one parsed row of the `## Source files` table in trace.md.
type SourceRow struct {
	File   string
	Claims string
}

// ParsedTable holds the parsed headers and rows of a trace.md document.
type ParsedTable struct {
	RaftID  string
	Commit  string
	Claims  []ClaimRow
	Sources []SourceRow
}

// FileMeta stores the lines of one file at the commit being checked.
type FileMeta struct {
	Lines []string
}

// CheckInput supplies all inputs for pure trace table verification.
type CheckInput struct {
	RaftID         string
	RaftDir        string
	TableText      string
	TraceName      string
	ExpectedCommit string
	StaleReason    string
	Layers         []LayerHistory
	HasLayers      bool
	Issues         []IssueDoc
	RaftDocText    string
	ChangedSources []string
	FilesAtCommit  map[string]FileMeta
	FinishedIssues map[string]bool
	IsClosing      bool
}

var (
	wsCollapseRe    = regexp.MustCompile(`\s+`)
	bulletDashRe    = regexp.MustCompile(`^[-*]\s+(.+)$`)
	bulletNumRe     = regexp.MustCompile(`^\d+\.\s+(.+)$`)
	acExplicitRe    = regexp.MustCompile(`^\*?\*?AC(\d+)\*?\*?\s*[:\-–—]?\s*(.*)$`)
	approvalFileRe  = regexp.MustCompile(`/issues/(?:active/)?[fdc]\d{4}/(?:(?:approval|provenance|guesses|decisions|rework|harvest)\.md|explainer\.html|(?:review|refute)-\d+\.md)$`)
	lessonFileRe    = regexp.MustCompile(`^(?:[A-Za-z0-9_-]+/)?skills/[A-Za-z0-9-]+/lessons/[a-z0-9-]+\.md$`)
	reviewFileRe    = regexp.MustCompile(`^(?:review|refute|final-review|final-refute)-\d+\.md$`)
	traceRevFileRe  = regexp.MustCompile(`^trace-\d+\.md$`)
	finalRevFileRe  = regexp.MustCompile(`^final-(?:review|refute)-\d+\.md$`)
	sepCellRe       = regexp.MustCompile(`^:?-+?:?$`)
	claimIDRe       = regexp.MustCompile(`^([A-Za-z0-9_-]+:[A-Za-z]+\d+)`)
	claimIDHeadRe   = regexp.MustCompile(`^([^:]+:\S+)`)
	claimIDInCellRe = regexp.MustCompile(`([A-Za-z0-9_-]+:[A-Za-z]+\d+)`)
	hdrTraceRe      = regexp.MustCompile(`^#\s+Trace:\s*(\S+)`)
	hdrCommitRe     = regexp.MustCompile(`^Commit:\s*(\S+)`)
	humanRulingRe   = regexp.MustCompile(`Ruled\s*\([^)]*\):\s*(.+)$`)
	notMetRestRe    = regexp.MustCompile(`(?i)^not\s+met\s*:\s*(.+)$`)
	fileLineRefRe   = regexp.MustCompile(`([A-Za-z0-9_./-]+):(\d+)(-\d+)?`)
	anyAccIssueRe1  = regexp.MustCompile(`(?:^|/)tests/acceptance/([fdcR]\d+)/`)
	anyAccIssueRe2  = regexp.MustCompile(`/issues/(?:[^/]+/)?([fdcR]\d+)/acceptance/`)
	explicitCaseRe  = regexp.MustCompile(`::\s*([^,;|\n]+)`)
	caseItDoubleRe  = regexp.MustCompile(`it\s*\(\s*"([^"]+)"`)
	caseItSingleRe  = regexp.MustCompile(`it\s*\(\s*'([^']+)'`)
	caseTestDouble  = regexp.MustCompile(`test\s*\(\s*"([^"]+)"`)
	caseTestSingle  = regexp.MustCompile(`test\s*\(\s*'([^']+)'`)
	agentAgentMdRe  = regexp.MustCompile(`^\.agents/agents/[^/]+\.md$`)
	logFirstParRe   = regexp.MustCompile(`^([0-9a-fA-F]+)`)
	logRowTabRe     = regexp.MustCompile(`^([0-9a-fA-F]+)\t([^\t]*)\t(.*)$`)
)

func normalizeInline(s string) string {
	collapsed := wsCollapseRe.ReplaceAllString(strings.TrimSpace(s), " ")
	return strings.ReplaceAll(collapsed, "|", "/")
}

// SplitLines splits text into LF lines, stripping trailing CR and returning an empty slice for "".
func SplitLines(text string) []string {
	if text == "" {
		return []string{}
	}
	parts := strings.Split(text, "\n")
	if len(parts) > 0 && parts[len(parts)-1] == "" {
		parts = parts[:len(parts)-1]
	}
	for i, line := range parts {
		parts[i] = strings.TrimSuffix(line, "\r")
	}
	return parts
}

// RecordedSpec is one spec that ran green, with its green cases in order.
type RecordedSpec struct {
	Spec  string
	Cases []string
}

var caseBreakRe = regexp.MustCompile(`[\r\n\t]+`)

// RenderResults is the results.txt text of specs: each spec's line, sorted, with its cases below it behind a tab.
func RenderResults(specs []RecordedSpec) string {
	sorted := slices.Clone(specs)
	slices.SortStableFunc(sorted, func(a, b RecordedSpec) int { return strings.Compare(a.Spec, b.Spec) })
	var b strings.Builder
	for _, s := range sorted {
		b.WriteString(s.Spec + "\n")
		for _, c := range s.Cases {
			b.WriteString("\t" + caseBreakRe.ReplaceAllString(c, " ") + "\n")
		}
	}
	return b.String()
}

// ParseResults parses a recorded green-spec results.txt file into spec -> case -> true.
func ParseResults(text string) (map[string]map[string]bool, string) {
	out := make(map[string]map[string]bool)
	currentSpec := ""
	for i, line := range SplitLines(text) {
		lineNo := i + 1
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "\t") {
			if currentSpec == "" {
				return nil, fmt.Sprintf("line %d: case line without a preceding spec path", lineNo)
			}
			caseName := line[1:]
			if caseName == "" {
				return nil, fmt.Sprintf("line %d: empty case name", lineNo)
			}
			out[currentSpec][caseName] = true
		} else {
			specPath := strings.TrimSpace(line)
			if specPath == "" {
				continue
			}
			currentSpec = specPath
			if out[specPath] == nil {
				out[specPath] = make(map[string]bool)
			}
		}
	}
	return out, ""
}

func sectionBody(md, heading string) (string, bool) {
	target := "## " + strings.ToLower(heading)
	collecting := false
	buf := make([]string, 0)
	for _, line := range SplitLines(md) {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "## ") {
			if collecting {
				break
			}
			if strings.ToLower(trimmed) == target {
				collecting = true
			}
		} else if collecting {
			buf = append(buf, line)
		}
	}
	if !collecting {
		return "", false
	}
	return strings.Join(buf, "\n"), true
}

func isPrepAdditionLine(trimmed string) bool {
	return strings.HasPrefix(trimmed, "(Added in prep") ||
		strings.HasPrefix(trimmed, "Decided with the user") ||
		strings.HasPrefix(trimmed, "**Scope decision") ||
		strings.HasPrefix(trimmed, "Scope decision (")
}

func stripComments(text string) string {
	var b strings.Builder
	i := 0
	for i < len(text) {
		startAt := strings.Index(text[i:], "<!--")
		if startAt < 0 {
			b.WriteString(text[i:])
			break
		}
		b.WriteString(text[i : i+startAt])
		closeAt := strings.Index(text[i+startAt+4:], "-->")
		if closeAt < 0 {
			break
		}
		i = i + startAt + 4 + closeAt + 3
	}
	return b.String()
}

func extractOutcomes(body string, hasBody bool, keepPrepLines bool) []string {
	if !hasBody {
		return nil
	}
	body = stripComments(body)
	items := make([]string, 0)
	cur := make([]string, 0)
	inFence := false
	flush := func() {
		if len(cur) > 0 {
			txt := normalizeInline(strings.Join(cur, " "))
			if txt != "" && txt != "-" {
				items = append(items, txt)
			}
			cur = cur[:0]
		}
	}
	for _, raw := range SplitLines(body) {
		trimmed := strings.TrimSpace(raw)
		if strings.HasPrefix(trimmed, "```") {
			flush()
			inFence = !inFence
		} else if !inFence {
			if !keepPrepLines && isPrepAdditionLine(trimmed) {
				flush()
				break
			} else if trimmed == "" || strings.HasPrefix(trimmed, "<!--") || strings.HasPrefix(trimmed, "###") {
				flush()
			} else if m := bulletDashRe.FindStringSubmatch(trimmed); m != nil {
				flush()
				cur = append(cur, m[1])
			} else if m := bulletNumRe.FindStringSubmatch(trimmed); m != nil {
				flush()
				cur = append(cur, m[1])
			} else {
				cur = append(cur, trimmed)
			}
		}
	}
	flush()
	return items
}

func readSection(body string, hasBody bool) []string {
	items := extractOutcomes(body, hasBody, false)
	if len(items) == 0 {
		items = extractOutcomes(body, hasBody, true)
	}
	return items
}

func hasNonEmptyProblem(md string) bool {
	probBody, hasProb := sectionBody(md, "Problem")
	return len(readSection(probBody, hasProb)) > 0
}

// ResolveCapturedText selects the captured issue text whose ## Problem section is non-empty, falling back chronologically past empty stubs.
func ResolveCapturedText(commits []guardutil.Commit, capture *guardutil.Commit, read func(sha, path string) (string, bool), fallback string) string {
	seen := make(map[string]bool)
	var capText string
	var capOK bool
	capIdx := -1
	if capture != nil {
		capKey := capture.SHA + ":" + capture.Path
		seen[capKey] = true
		capText, capOK = read(capture.SHA, capture.Path)
		if capOK && hasNonEmptyProblem(capText) {
			return capText
		}
		for i, c := range commits {
			if c.Status != "D" && c.SHA == capture.SHA && c.Path == capture.Path {
				capIdx = i
				break
			}
		}
	}
	check := func(c guardutil.Commit) (string, bool) {
		if c.Status == "D" {
			return "", false
		}
		key := c.SHA + ":" + c.Path
		if seen[key] {
			return "", false
		}
		seen[key] = true
		txt, ok := read(c.SHA, c.Path)
		if ok && hasNonEmptyProblem(txt) {
			return txt, true
		}
		return "", false
	}
	if capIdx >= 0 {
		for i := capIdx - 1; i >= 0; i-- {
			if txt, ok := check(commits[i]); ok {
				return txt
			}
		}
	}
	for i := len(commits) - 1; i >= 0; i-- {
		if txt, ok := check(commits[i]); ok {
			return txt
		}
	}
	if capOK {
		return capText
	}
	return fallback
}

// DeriveClaims derives stable P/S/AC claims for each ticket in issues.
func DeriveClaims(issues []IssueDoc) ([]Claim, []string) {
	out := make([]Claim, 0)
	errs := make([]string, 0)
	for _, issue := range issues {
		captured := issue.CapturedText
		if captured == "" {
			captured = issue.DocText
		}
		probBody, hasProb := sectionBody(captured, "Problem")
		problems := readSection(probBody, hasProb)
		if len(problems) == 0 {
			errs = append(errs, fmt.Sprintf("row %s, claim: ticket %s is missing captured ## Problem", issue.ID, issue.ID))
		} else {
			for i, txt := range problems {
				id := fmt.Sprintf("%s:P%d", issue.ID, i+1)
				out = append(out, Claim{
					ID:       id,
					Issue:    issue.ID,
					Kind:     "P",
					Text:     txt,
					RowLabel: id + ": " + txt,
				})
			}
		}

		solBody, hasSol := sectionBody(captured, "Solution")
		solutions := readSection(solBody, hasSol)
		if len(solutions) == 0 && strings.TrimSpace(stripComments(solBody)) != "" {
			errs = append(errs, fmt.Sprintf("row %s, claim: ticket %s is missing captured ## Solution", issue.ID, issue.ID))
		}
		for i, txt := range solutions {
			id := fmt.Sprintf("%s:S%d", issue.ID, i+1)
			out = append(out, Claim{
				ID:       id,
				Issue:    issue.ID,
				Kind:     "S",
				Text:     txt,
				RowLabel: id + ": " + txt,
			})
		}

		acBody, hasAC := sectionBody(issue.DocText, "Acceptance criteria")
		if !hasAC {
			acBody, hasAC = sectionBody(captured, "Acceptance criteria")
		}
		acItems := extractOutcomes(acBody, hasAC, false)
		if len(acItems) == 0 {
			errs = append(errs, fmt.Sprintf("row %s, claim: ticket %s is missing ## Acceptance criteria", issue.ID, issue.ID))
		} else {
			seenAC := make(map[string]bool)
			for i, item := range acItems {
				key := fmt.Sprintf("AC%d", i+1)
				summary := item
				if m := acExplicitRe.FindStringSubmatch(item); m != nil {
					key = "AC" + m[1]
					if seenAC[key] {
						key = fmt.Sprintf("AC%d", i+1)
					}
					if strings.TrimSpace(m[2]) != "" {
						summary = normalizeInline(m[2])
					}
				}
				seenAC[key] = true
				id := issue.ID + ":" + key
				out = append(out, Claim{
					ID:       id,
					Issue:    issue.ID,
					Kind:     "AC",
					Text:     summary,
					RowLabel: id + ": " + summary,
				})
			}
		}
	}
	return out, errs
}

func isLedgerFile(p, raftDir string) bool {
	return p == raftDir+"/harvest.md" || lessonFileRe.MatchString(p)
}

func isTrackerFileOf(p, raftID, raftDir string, issues []IssueDoc) bool {
	if strings.Contains(p, "/spend.d/") || approvalFileRe.MatchString(p) || isLedgerFile(p, raftDir) {
		return true
	}
	prefix := raftDir + "/"
	if strings.HasPrefix(p, prefix) {
		name := strings.TrimPrefix(p, prefix)
		if name == "trace.md" || traceRevFileRe.MatchString(name) || name == "spend.md" || name == "staged.md" || name == raftID+".md" || name == handoff.FileName || reviewFileRe.MatchString(name) {
			return true
		}
	}
	for _, issue := range issues {
		if p == issue.DocPath {
			return true
		}
	}
	return false
}

func isAllowedAfterTrace(p, raftID, raftDir string) bool {
	if strings.Contains(p, "/spend.d/") || approvalFileRe.MatchString(p) || isLedgerFile(p, raftDir) {
		return true
	}
	prefix := raftDir + "/"
	if strings.HasPrefix(p, prefix) {
		name := strings.TrimPrefix(p, prefix)
		if name == raftID+".md" || name == "spend.md" || name == "staged.md" || name == handoff.FileName || finalRevFileRe.MatchString(name) {
			return true
		}
	}
	return false
}

func short12(sha string) string {
	if len(sha) >= 12 {
		return sha[:12]
	}
	return sha
}

// StaleReason evaluates whether trace.md is stale against the stack's layer history.
func StaleReason(raftID, raftDir string, issues []IssueDoc, layers []LayerHistory, tableCommit string) (string, map[string]bool, string) {
	return StaleReasonFor(raftID, raftDir, "trace.md", issues, layers, tableCommit)
}

// StaleReasonFor evaluates whether traceName is stale against the stack's layer history.
func StaleReasonFor(raftID, raftDir, traceName string, issues []IssueDoc, layers []LayerHistory, tableCommit string) (string, map[string]bool, string) {
	finishedIssues := make(map[string]bool)
	topFinishSHA := ""
	if len(layers) == 0 {
		return fmt.Sprintf("%s has no layers: zn start %s", raftID, raftID), finishedIssues, ""
	}
	if len(layers) != len(issues) {
		return fmt.Sprintf("%s has %d layer(s) for %d issue(s)", raftID, len(layers), len(issues)), finishedIssues, ""
	}
	if traceName == "" {
		traceName = "trace.md"
	}
	tracePath := raftDir + "/" + traceName
	for i, issue := range issues {
		layer := layers[i]
		if layer.Issue != issue.ID {
			got := layer.Name
			if got == "" {
				got = "(missing)"
			}
			return fmt.Sprintf("%s layer %d is %s, expected %s", raftID, i+1, got, issue.ID), finishedIssues, topFinishSHA
		}
		if layer.Tip == "" {
			return fmt.Sprintf("%s has no tip", layer.Name), finishedIssues, topFinishSHA
		}
		if !layer.StackedOnBelow {
			return fmt.Sprintf("%s is not stacked on the layer below", layer.Name), finishedIssues, topFinishSHA
		}
		if len(layer.Commits) == 0 {
			return fmt.Sprintf("layer %s has no finish commit", layer.Name), finishedIssues, topFinishSHA
		}
		first := layer.Commits[0]
		expectedSubject := fmt.Sprintf("%s: %s", issue.ID, layer.Title)
		if first.Subject != expectedSubject {
			return fmt.Sprintf(`%s is not finished (expected "%s", got "%s")`, issue.ID, expectedSubject, first.Subject), finishedIssues, topFinishSHA
		}
		if first.Parent != layer.Base {
			return fmt.Sprintf(`layer %s was rewritten (expected "%s" on %s)`, layer.Name, expectedSubject, short12(layer.Base)), finishedIssues, topFinishSHA
		}
		if i < len(layers)-1 {
			for j := 1; j < len(layer.Commits); j++ {
				c := layer.Commits[j]
				for _, p := range c.Files {
					if !isTrackerFileOf(p, raftID, raftDir, issues) {
						return fmt.Sprintf("layer %s has commit %s after finish commit %s", layer.Name, short12(c.SHA), short12(first.SHA)), finishedIssues, topFinishSHA
					}
				}
			}
			upper := layers[i+1]
			if upper.Base != layer.Tip {
				return fmt.Sprintf("layer %s was rewritten after %s stacked on it", layer.Name, upper.Name), finishedIssues, topFinishSHA
			}
			finishedIssues[issue.ID] = true
		} else {
			topFinishSHA = first.SHA
			finishedIssues[issue.ID] = true
			if tableCommit == "" {
				return "missing Commit: header", finishedIssues, topFinishSHA
			}
			if tableCommit != first.SHA {
				return fmt.Sprintf("table names commit %s, but top layer finish commit is %s", tableCommit, first.SHA), finishedIssues, topFinishSHA
			}
			if len(layer.Commits) > 1 {
				lastTraceIdx := -1
				for j := 1; j < len(layer.Commits); j++ {
					for _, p := range layer.Commits[j].Files {
						if p == tracePath {
							lastTraceIdx = j
						}
					}
				}
				for j := 1; j < len(layer.Commits); j++ {
					c := layer.Commits[j]
					if len(c.Files) == 0 && !c.SyncMerge {
						if lastTraceIdx >= 0 && j > lastTraceIdx {
							return fmt.Sprintf("commit %s added to %s after trace.md", short12(c.SHA), layer.Name), finishedIssues, topFinishSHA
						}
						return fmt.Sprintf("commit %s added to %s after finish commit %s", short12(c.SHA), layer.Name, short12(first.SHA)), finishedIssues, topFinishSHA
					}
					for _, p := range c.Files {
						if !isTrackerFileOf(p, raftID, raftDir, issues) {
							if lastTraceIdx >= 0 && j > lastTraceIdx {
								return fmt.Sprintf("commit %s added to %s after trace.md", short12(c.SHA), layer.Name), finishedIssues, topFinishSHA
							}
							return fmt.Sprintf("commit %s on %s touches non-tracker file %s after finish", short12(c.SHA), layer.Name, p), finishedIssues, topFinishSHA
						}
					}
				}
				if lastTraceIdx < 0 {
					last := layer.Commits[len(layer.Commits)-1]
					return fmt.Sprintf("commit %s added to %s before trace.md", short12(last.SHA), layer.Name), finishedIssues, topFinishSHA
				}
				for j := lastTraceIdx + 1; j < len(layer.Commits); j++ {
					c := layer.Commits[j]
					for _, p := range c.Files {
						if !isAllowedAfterTrace(p, raftID, raftDir) {
							return fmt.Sprintf("commit %s added to %s after trace.md", short12(c.SHA), layer.Name), finishedIssues, topFinishSHA
						}
					}
				}
			}
		}
	}
	if tableCommit == "" {
		return "missing Commit header", finishedIssues, topFinishSHA
	}
	return "", finishedIssues, topFinishSHA
}

// Skeleton renders the trace.md skeleton for raftID, commit, claims, and changed source files.
func Skeleton(raftID, commit string, claims []Claim, sources []string) string {
	lines := []string{
		"# Trace: " + raftID,
		"",
		"Commit: " + commit,
		"",
		"## Claims",
		"",
		"| claim | design | test | code |",
		"|---|---|---|---|",
	}
	for _, c := range claims {
		lines = append(lines, fmt.Sprintf("| %s |  |  |  |", c.RowLabel))
	}
	lines = append(lines, "", "## Source files", "", "| file | claims |", "|---|---|")
	sortedSources := append([]string(nil), sources...)
	sort.Strings(sortedSources)
	for _, src := range sortedSources {
		lines = append(lines, fmt.Sprintf("| %s |  |", src))
	}
	lines = append(lines, "")
	return strings.Join(lines, "\n")
}

func splitPipeRow(line string) ([]string, bool) {
	trimmed := strings.TrimSpace(line)
	if !strings.HasPrefix(trimmed, "|") || !strings.HasSuffix(trimmed, "|") || len(trimmed) < 2 {
		return nil, false
	}
	inner := trimmed[1 : len(trimmed)-1]
	raw := strings.Split(inner, "|")
	cells := make([]string, len(raw))
	for i, c := range raw {
		cells[i] = strings.TrimSpace(c)
	}
	return cells, true
}

func isSeparatorRow(cells []string) bool {
	if len(cells) == 0 {
		return false
	}
	for _, c := range cells {
		if !sepCellRe.MatchString(c) {
			return false
		}
	}
	return true
}

func parseClaimID(raw string) string {
	t := strings.TrimSpace(raw)
	if m := claimIDRe.FindStringSubmatch(t); m != nil {
		return m[1]
	}
	if m := claimIDHeadRe.FindStringSubmatch(t); m != nil {
		return m[1]
	}
	return t
}

// ParseTable parses a trace.md file into its raft ID, commit, claim rows, and source rows.
func ParseTable(text string) ParsedTable {
	out := ParsedTable{
		Claims:  make([]ClaimRow, 0),
		Sources: make([]SourceRow, 0),
	}
	section := ""
	for _, line := range SplitLines(text) {
		trimmed := strings.TrimSpace(line)
		if m := hdrTraceRe.FindStringSubmatch(trimmed); m != nil {
			out.RaftID = m[1]
		}
		if out.Commit == "" {
			if m := hdrCommitRe.FindStringSubmatch(trimmed); m != nil {
				out.Commit = m[1]
			}
		}
		low := strings.ToLower(trimmed)
		if low == "## claims" {
			section = "claims"
		} else if low == "## source files" {
			section = "sources"
		} else if strings.HasPrefix(trimmed, "## ") {
			section = ""
		} else if section == "claims" {
			if cells, ok := splitPipeRow(trimmed); ok && !isSeparatorRow(cells) && len(cells) >= 4 && strings.ToLower(cells[0]) != "claim" {
				out.Claims = append(out.Claims, ClaimRow{
					RawClaim: cells[0],
					ClaimID:  parseClaimID(cells[0]),
					Design:   cells[1],
					Test:     cells[2],
					Code:     cells[3],
				})
			}
		} else if section == "sources" {
			if cells, ok := splitPipeRow(trimmed); ok && !isSeparatorRow(cells) && len(cells) >= 2 && strings.ToLower(cells[0]) != "file" {
				out.Sources = append(out.Sources, SourceRow{
					File:   cells[0],
					Claims: cells[1],
				})
			}
		}
	}
	return out
}

func extractHumanRulings(md string) []string {
	body, ok := sectionBody(md, "Open to the human")
	if !ok {
		return nil
	}
	out := make([]string, 0)
	for _, line := range SplitLines(body) {
		if m := humanRulingRe.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
			if norm := normalizeInline(m[1]); norm != "" {
				out = append(out, norm)
			}
		}
	}
	return out
}

func parseNotMet(cell string) (bool, string) {
	trimmed := strings.TrimSpace(cell)
	low := strings.ToLower(trimmed)
	if low == "not met" || low == "not met:" {
		return true, ""
	}
	m := notMetRestRe.FindStringSubmatch(trimmed)
	if m == nil {
		return false, ""
	}
	u := strings.TrimSpace(m[1])
	if len(u) >= 2 && ((u[0] == '"' && u[len(u)-1] == '"') || (u[0] == '\'' && u[len(u)-1] == '\'')) {
		u = u[1 : len(u)-1]
	}
	return true, normalizeInline(u)
}

func rulingMatches(quoted string, rulings []string) bool {
	qLow := strings.ToLower(normalizeInline(quoted))
	if len(qLow) < 3 {
		return false
	}
	for _, r := range rulings {
		rLow := strings.ToLower(r)
		if rLow == qLow || strings.Contains(rLow, qLow) {
			return true
		}
	}
	return false
}

type fileLineRef struct {
	path    string
	line    int
	endLine int
	hasEnd  bool
}

func extractRefs(cell string) []fileLineRef {
	matches := fileLineRefRe.FindAllStringSubmatch(cell, -1)
	out := make([]fileLineRef, 0, len(matches))
	for _, m := range matches {
		ln, err := strconv.Atoi(m[2])
		if err != nil {
			continue
		}
		ref := fileLineRef{path: m[1], line: ln}
		if strings.HasPrefix(m[3], "-") {
			if el, eerr := strconv.Atoi(m[3][1:]); eerr == nil {
				ref.endLine = el
				ref.hasEnd = true
			}
		}
		out = append(out, ref)
	}
	return out
}

func isSpecForIssue(p string, issue IssueDoc) bool {
	if !strings.HasSuffix(p, ".spec.luau") {
		return false
	}
	if strings.HasPrefix(p, issue.DirPath+"/acceptance/") {
		return true
	}
	homePrefix := ""
	if issue.Home != "." && issue.Home != "" {
		homePrefix = issue.Home + "/"
	}
	if strings.HasPrefix(p, homePrefix+"tests/acceptance/"+issue.ID+"/") {
		return true
	}
	var anyAcc string
	if m := anyAccIssueRe1.FindStringSubmatch(p); m != nil {
		anyAcc = m[1]
	} else if m := anyAccIssueRe2.FindStringSubmatch(p); m != nil {
		anyAcc = m[1]
	}
	if anyAcc != "" && anyAcc != issue.ID {
		return false
	}
	return strings.HasPrefix(p, homePrefix+"tests/")
}

func checkFileLineExists(ref fileLineRef, filesAtCommit map[string]FileMeta) (*FileMeta, string) {
	meta, ok := filesAtCommit[ref.path]
	if !ok {
		return nil, fmt.Sprintf("%s:%d does not exist at commit", ref.path, ref.line)
	}
	total := len(meta.Lines)
	if ref.line < 1 || ref.line > total {
		return nil, fmt.Sprintf("%s:%d does not exist (file has %d lines)", ref.path, ref.line, total)
	}
	if ref.hasEnd && (ref.endLine < ref.line || ref.endLine > total) {
		return nil, fmt.Sprintf("%s:%d-%d does not exist (file has %d lines)", ref.path, ref.line, ref.endLine, total)
	}
	return &meta, ""
}

// Check verifies a parsed trace.md table against all claims, files, specs, and layer history.
func Check(input CheckInput) []string {
	findings := make([]string, 0)
	parsed := ParseTable(input.TableText)

	finishedIssues := input.FinishedIssues
	if finishedIssues == nil {
		finishedIssues = make(map[string]bool)
	}
	expectedCommit := input.ExpectedCommit
	staleWhy := input.StaleReason

	if input.HasLayers {
		rID := input.RaftID
		if rID == "" {
			rID = parsed.RaftID
		}
		if rID == "" {
			rID = "raft"
		}
		compStale, compFin, compTop := StaleReasonFor(rID, input.RaftDir, input.TraceName, input.Issues, input.Layers, parsed.Commit)
		if staleWhy == "" {
			staleWhy = compStale
		}
		if input.FinishedIssues == nil {
			finishedIssues = compFin
		}
		if expectedCommit == "" && compTop != "" {
			expectedCommit = compTop
		}
	}

	if staleWhy != "" {
		findings = append(findings, fmt.Sprintf("row Commit, commit: table is stale (%s)", staleWhy))
	} else if parsed.Commit == "" {
		findings = append(findings, "row Commit, commit: table is stale (missing Commit header)")
	} else if expectedCommit != "" && parsed.Commit != expectedCommit {
		findings = append(findings, fmt.Sprintf("row Commit, commit: table is stale (table commit %s ~= stack commit %s)", parsed.Commit, expectedCommit))
	}

	derived, claimErrors := DeriveClaims(input.Issues)
	findings = append(findings, claimErrors...)
	derivedByID := make(map[string]Claim, len(derived))
	for _, c := range derived {
		derivedByID[c.ID] = c
	}

	issueByID := make(map[string]IssueDoc, len(input.Issues))
	rulingsByIssue := make(map[string][]string, len(input.Issues))
	resultsByIssue := make(map[string]map[string]map[string]bool)
	resultsErrByIssue := make(map[string]string)
	raftRulings := extractHumanRulings(input.RaftDocText)
	for _, issue := range input.Issues {
		issueByID[issue.ID] = issue
		list := extractHumanRulings(issue.DocText)
		list = append(list, raftRulings...)
		rulingsByIssue[issue.ID] = list
		if issue.HasResults {
			parsedRes, resErr := ParseResults(issue.ResultsText)
			resultsByIssue[issue.ID] = parsedRes
			resultsErrByIssue[issue.ID] = resErr
		}
	}

	changedSourcesSet := make(map[string]bool, len(input.ChangedSources))
	for _, src := range input.ChangedSources {
		changedSourcesSet[src] = true
	}

	commitLabel := expectedCommit
	if commitLabel == "" {
		commitLabel = parsed.Commit
	}
	if commitLabel == "" {
		commitLabel = "HEAD"
	}

	seenClaims := make(map[string]bool)
	notMetClaims := make(map[string]bool)

	for _, row := range parsed.Claims {
		cid := row.ClaimID
		claim, ok := derivedByID[cid]
		if !ok {
			findings = append(findings, fmt.Sprintf("row %s, claim: unknown claim %s", cid, cid))
			continue
		}
		if seenClaims[cid] {
			findings = append(findings, fmt.Sprintf("row %s, claim: duplicate claim %s", cid, cid))
			continue
		}
		seenClaims[cid] = true

		issue := issueByID[claim.Issue]
		isNotMet, quotedRuling := parseNotMet(row.Design)
		if !isNotMet {
			tNM, _ := parseNotMet(row.Test)
			cNM, _ := parseNotMet(row.Code)
			if tNM || cNM {
				isNotMet = true
				quotedRuling = ""
			}
		}
		if isNotMet {
			notMetClaims[cid] = true
			if quotedRuling == "" {
				findings = append(findings, fmt.Sprintf("row %s, design: claim marked not met without a human ruling from ## Open to the human", cid))
			} else if !rulingMatches(quotedRuling, rulingsByIssue[claim.Issue]) {
				findings = append(findings, fmt.Sprintf(`row %s, design: ruling "%s" is not recorded under ## Open to the human`, cid, quotedRuling))
			}
			continue
		}

		// Design cell
		if row.Design == "" {
			findings = append(findings, fmt.Sprintf("row %s, design: empty cell", cid))
		} else {
			refs := extractRefs(row.Design)
			if len(refs) == 0 {
				findings = append(findings, fmt.Sprintf("row %s, design: missing file:line reference", cid))
			}
			for _, ref := range refs {
				if _, errMsg := checkFileLineExists(ref, input.FilesAtCommit); errMsg != "" {
					findings = append(findings, fmt.Sprintf("row %s, design: %s", cid, errMsg))
				} else if ref.path != issue.DocPath {
					findings = append(findings, fmt.Sprintf("row %s, design: %s is not ticket %s's document (%s)", cid, ref.path, issue.ID, issue.DocPath))
				}
			}
		}

		// Test cell
		if row.Test == "" {
			findings = append(findings, fmt.Sprintf("row %s, test: empty cell", cid))
		} else {
			refs := extractRefs(row.Test)
			if len(refs) == 0 {
				findings = append(findings, fmt.Sprintf("row %s, test: missing file:line reference", cid))
			}
			for _, ref := range refs {
				meta, errMsg := checkFileLineExists(ref, input.FilesAtCommit)
				if errMsg != "" {
					findings = append(findings, fmt.Sprintf("row %s, test: %s", cid, errMsg))
				} else if ref.path == issue.CheckPath {
					lineText := ""
					if meta != nil && ref.line >= 1 && ref.line <= len(meta.Lines) {
						lineText = strings.TrimSpace(meta.Lines[ref.line-1])
					}
					if lineText == "" || strings.HasPrefix(lineText, "#") {
						findings = append(findings, fmt.Sprintf("row %s, test: %s:%d is not a check command line", cid, ref.path, ref.line))
					} else if !finishedIssues[issue.ID] {
						findings = append(findings, fmt.Sprintf("row %s, test: %s:%d did not run green for this stack", cid, ref.path, ref.line))
					}
				} else if isSpecForIssue(ref.path, issue) {
					resultsPath := issue.ResultsPath
					if resultsPath == "" {
						resultsPath = issue.DirPath + "/results.txt"
					}
					if !issue.HasResults {
						findings = append(findings, fmt.Sprintf("row %s, test: results file %s for ticket %s does not exist at commit %s", cid, resultsPath, issue.ID, commitLabel))
					} else if resultsErrByIssue[issue.ID] != "" {
						findings = append(findings, fmt.Sprintf("row %s, test: invalid results file %s for ticket %s: %s", cid, resultsPath, issue.ID, resultsErrByIssue[issue.ID]))
					} else {
						specCases := resultsByIssue[issue.ID][ref.path]
						if specCases == nil {
							findings = append(findings, fmt.Sprintf("row %s, test: %s did not run green for ticket %s", cid, ref.path, issue.ID))
						} else if meta != nil {
							explicitCase := ""
							if em := explicitCaseRe.FindStringSubmatch(row.Test); em != nil {
								explicitCase = strings.TrimSpace(em[1])
							}
							lineText := ""
							if ref.line >= 1 && ref.line <= len(meta.Lines) {
								lineText = meta.Lines[ref.line-1]
							}
							caseTitle := explicitCase
							if caseTitle == "" {
								for _, re := range []*regexp.Regexp{caseItDoubleRe, caseItSingleRe, caseTestDouble, caseTestSingle} {
									if cm := re.FindStringSubmatch(lineText); cm != nil {
										caseTitle = cm[1]
										break
									}
								}
							}
							if caseTitle == "" {
								findings = append(findings, fmt.Sprintf("row %s, test: %s:%d does not name a test case", cid, ref.path, ref.line))
							} else if !specCases[caseTitle] {
								findings = append(findings, fmt.Sprintf(`row %s, test: case "%s" in %s did not run green for ticket %s`, cid, caseTitle, ref.path, issue.ID))
							}
						}
					}
				} else {
					findings = append(findings, fmt.Sprintf("row %s, test: %s is not a spec or check.sh of ticket %s", cid, ref.path, issue.ID))
				}
			}
		}

		// Code cell
		if row.Code == "" {
			findings = append(findings, fmt.Sprintf("row %s, code: empty cell", cid))
		} else if input.IsClosing && strings.ToLower(strings.TrimSpace(row.Code)) == "none" {
			findings = append(findings, fmt.Sprintf(`row %s, code: "none" is not allowed in a closing raft`, cid))
		} else if len(input.ChangedSources) == 0 {
			if strings.ToLower(strings.TrimSpace(row.Code)) != "none" {
				findings = append(findings, fmt.Sprintf(`row %s, code: stack changed no source file (expected "none")`, cid))
			}
		} else if strings.ToLower(strings.TrimSpace(row.Code)) == "none" {
			findings = append(findings, fmt.Sprintf(`row %s, code: "none" is only valid when the stack changed no source file`, cid))
		} else {
			refs := extractRefs(row.Code)
			if len(refs) == 0 {
				findings = append(findings, fmt.Sprintf("row %s, code: missing file:line reference", cid))
			}
			for _, ref := range refs {
				if _, errMsg := checkFileLineExists(ref, input.FilesAtCommit); errMsg != "" {
					findings = append(findings, fmt.Sprintf("row %s, code: %s", cid, errMsg))
				} else if !changedSourcesSet[ref.path] {
					findings = append(findings, fmt.Sprintf("row %s, code: %s was not changed by this stack", cid, ref.path))
				}
			}
		}
	}

	for _, c := range derived {
		if !seenClaims[c.ID] {
			findings = append(findings, fmt.Sprintf("row %s, claim: missing claim %s (%s)", c.ID, c.ID, c.Text))
		}
	}

	seenSources := make(map[string]bool)
	for _, srow := range parsed.Sources {
		file := srow.File
		if file == "" {
			findings = append(findings, "row (empty), file: empty source file cell")
			continue
		}
		if seenSources[file] {
			findings = append(findings, fmt.Sprintf("row %s, file: duplicate source file %s", file, file))
			continue
		}
		seenSources[file] = true
		if !changedSourcesSet[file] {
			findings = append(findings, fmt.Sprintf("row %s, file: %s was not changed by this stack", file, file))
		}
		if strings.TrimSpace(srow.Claims) == "" {
			findings = append(findings, fmt.Sprintf("row %s, claims: empty cell", file))
		} else {
			matches := claimIDInCellRe.FindAllStringSubmatch(srow.Claims, -1)
			if len(matches) == 0 {
				findings = append(findings, fmt.Sprintf("row %s, claims: no valid claim id named", file))
			}
			metCount := 0
			notMetListed := make([]string, 0)
			for _, m := range matches {
				cid := m[1]
				if _, exists := derivedByID[cid]; !exists {
					findings = append(findings, fmt.Sprintf("row %s, claims: unknown claim %s", file, cid))
				} else if notMetClaims[cid] {
					notMetListed = append(notMetListed, cid)
				} else {
					metCount++
				}
			}
			if metCount == 0 && len(notMetListed) > 0 {
				for _, cid := range notMetListed {
					findings = append(findings, fmt.Sprintf("row %s, claims: claim %s is marked not met", file, cid))
				}
			}
		}
	}

	for _, src := range input.ChangedSources {
		if !seenSources[src] {
			findings = append(findings, fmt.Sprintf("row %s, file: changed source file missing from table", src))
		}
	}

	return findings
}

func isWatchPath(p string) bool {
	return p == "watch.txt" || strings.HasSuffix(p, ".watch.txt") || strings.HasSuffix(p, "/watch.txt")
}

// IsSourcePath reports whether p is a source file tracked by watch.sourceOf.
func IsSourcePath(p string) bool {
	if p == "" || strings.HasPrefix(p, "/") {
		return false
	}
	if strings.Contains(p, "/.tracker/") || strings.HasPrefix(p, ".tracker/") ||
		strings.Contains(p, "/.trackers/") || strings.HasPrefix(p, ".trackers/") {
		return false
	}
	if strings.HasSuffix(p, ".md") && !agentAgentMdRe.MatchString(p) {
		return false
	}
	if strings.Contains(p, "/skills/") || strings.HasPrefix(p, "skills/") {
		return false
	}
	if strings.Contains(p, "/lessons/") || strings.HasPrefix(p, "lessons/") {
		return false
	}
	if strings.HasSuffix(p, ".spec.luau") || isWatchPath(p) {
		return false
	}
	switch p {
	case "z-nile/next", "z-nile/compaction.txt", "z-nile/watch-passed",
		".trackers/next", ".trackers/compaction.txt", ".trackers/watch-passed":
		return false
	}
	return true
}

func sourceOf(paths []string) []string {
	seen := make(map[string]bool)
	out := make([]string, 0)
	for _, p := range paths {
		if IsSourcePath(p) && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}

// Run executes `./zn trace <R-id> [--check]` and returns its exit code.
func Run(ctx context.Context, pos []string, flagOpts map[string][]string, opts query.Options) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	dir := opts.Dir
	if dir == "" {
		dir = "."
	}
	stdout := opts.Stdout
	if stdout == nil {
		stdout = os.Stdout
	}
	stderr := opts.Stderr
	if stderr == nil {
		stderr = os.Stderr
	}
	fail := func(msg string) int {
		fmt.Fprintln(stderr, msg)
		return 1
	}

	through := ""
	tableFile := ""
	for _, k := range guardutil.SortedKeys(flagOpts) {
		switch k {
		case "--check":
		case "--through":
			if v := flagOpts[k]; len(v) > 0 {
				through = strings.TrimSpace(v[len(v)-1])
			}
			if through == "" {
				return fail("usage: trace <R-id> [--through <issue>] [--check [--file <path>]]")
			}
		case "--file":
			if v := flagOpts[k]; len(v) > 0 {
				tableFile = strings.TrimSpace(v[len(v)-1])
			}
			if tableFile == "" {
				return fail("usage: trace <R-id> [--through <issue>] [--check [--file <path>]]")
			}
		default:
			return fail(fmt.Sprintf("usage: trace <R-id> [--through <issue>] [--check [--file <path>]] (unknown option %s)", k))
		}
	}
	if len(pos) != 1 || pos[0] == "" {
		return fail("usage: trace <R-id> [--through <issue>] [--check [--file <path>]]")
	}
	if tableFile != "" && len(flagOpts["--check"]) == 0 {
		return fail("--file requires --check")
	}
	raftID := pos[0]
	if cli.HasOrigin(ctx, dir, opts.Env) {
		_, _, _, _ = cli.GitRun(ctx, dir, opts.Env, "fetch", "--quiet", "origin")
	}
	tracker, err := store.OpenTracker(dir)
	if err != nil {
		return fail("tracker trace: " + err.Error())
	}
	raft, err := tracker.Get(raftID)
	if err != nil {
		return fail("tracker trace: " + err.Error())
	}
	if raft.Kind != store.KindRaft {
		return fail(fmt.Sprintf("%s is not a raft", raft.ID))
	}

	gitFileTextAt := func(atCommit, p string) (string, bool) {
		out, _, code, gerr := cli.GitRun(ctx, dir, opts.Env, "show", atCommit+":"+p)
		if gerr == nil && code == 0 {
			return out, true
		}
		return "", false
	}
	fileTextAt := func(atCommit, p string, useWorktree bool) (string, bool) {
		if useWorktree {
			abs := filepath.Join(dir, filepath.FromSlash(p))
			if guardutil.IsFile(abs) {
				if raw, rerr := os.ReadFile(abs); rerr == nil {
					return string(raw), true
				}
			}
		}
		return gitFileTextAt(atCommit, p)
	}
	headSHA := func() string {
		out, _, code, gerr := cli.GitRun(ctx, dir, opts.Env, "rev-parse", "HEAD")
		if gerr == nil && code == 0 {
			return strings.TrimSpace(out)
		}
		return ""
	}
	diffNamesBetween := func(base, tip string) []string {
		out, _, code, gerr := cli.GitRun(ctx, dir, opts.Env, "diff", "--name-only", base, tip)
		if gerr != nil || code != 0 {
			return nil
		}
		res := make([]string, 0)
		for _, line := range strings.Split(out, "\n") {
			if line != "" {
				res = append(res, line)
			}
		}
		return res
	}
	capturedDocText := func(issue store.Item, atCommit string) string {
		head := atCommit
		if _, _, code, gerr := cli.GitRun(ctx, dir, opts.Env, "rev-parse", "--verify", "-q", "origin/main"); gerr == nil && code == 0 {
			head = "origin/main"
		}
		commits, _, ok := guardutil.ReadTrail(ctx, dir, opts.Env, "issues", issue.ID, guardutil.IsDoc, head, nil, false)
		if ok {
			found, _ := guardutil.Capture(commits)
			if txt := ResolveCapturedText(commits, found, gitFileTextAt, ""); txt != "" {
				return txt
			}
		}
		txt, _ := fileTextAt(atCommit, issue.Doc, headSHA() == atCommit)
		return txt
	}
	buildIssueDocs := func(issues []store.Item, atCommit string) []IssueDoc {
		useWT := headSHA() == atCommit
		out := make([]IssueDoc, 0, len(issues))
		for _, issue := range issues {
			checkPath := issue.Dir + "/check.sh"
			resultsPath := issue.Dir + "/results.txt"
			docText, _ := fileTextAt(atCommit, issue.Doc, useWT)
			checkText, hasCheck := gitFileTextAt(atCommit, checkPath)
			resultsText, hasResults := gitFileTextAt(atCommit, resultsPath)
			captured := capturedDocText(issue, atCommit)
			if captured == "" {
				captured = docText
			}
			out = append(out, IssueDoc{
				ID:           issue.ID,
				DocPath:      issue.Doc,
				CheckPath:    checkPath,
				DirPath:      issue.Dir,
				Home:         tracker.Registry.HomeOf(issue.Doc),
				CapturedText: captured,
				DocText:      docText,
				CheckText:    checkText,
				HasCheck:     hasCheck,
				ResultsPath:  resultsPath,
				ResultsText:  resultsText,
				HasResults:   hasResults,
			})
		}
		return out
	}
	traceDiffBase := func(baseTip, basePr, topTip string) string {
		if basePr != "main" {
			return baseTip
		}
		mainSha, merr := guardutil.MainTip(ctx, dir, opts.Env)
		if merr != nil || mainSha == "" {
			return baseTip
		}
		mbOut, _, mbCode, mbErr := cli.GitRun(ctx, dir, opts.Env, "merge-base", mainSha, topTip)
		mbSha := ""
		if mbErr == nil && mbCode == 0 {
			mbSha = strings.TrimSpace(mbOut)
		}
		if mbSha != "" && mbSha != baseTip {
			if _, _, ancCode, ancErr := cli.GitRun(ctx, dir, opts.Env, "merge-base", "--is-ancestor", baseTip, mbSha); ancErr == nil && ancCode == 0 {
				return mbSha
			}
		}
		return baseTip
	}
	collectLayerCommits := func(base, tip string) []LayerCommit {
		raw, _, code, gerr := cli.GitRun(ctx, dir, opts.Env, "log", "--first-parent", "--reverse", "--format=%H%x09%P%x09%s", base+".."+tip)
		if gerr != nil || code != 0 {
			return nil
		}
		out := make([]LayerCommit, 0)
		for _, line := range strings.Split(raw, "\n") {
			if line == "" {
				continue
			}
			m := logRowTabRe.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			sha, parents, subject := m[1], m[2], m[3]
			firstParent := ""
			if pm := logFirstParRe.FindStringSubmatch(parents); pm != nil {
				firstParent = pm[1]
			}
			isSync, syncExtra := guardutil.SyncMergePaths(ctx, dir, opts.Env, sha, parents, "")
			files := make([]string, 0)
			if isSync {
				files = syncExtra
			} else if !strings.Contains(parents, " ") {
				var dtOut string
				var dtCode int
				var dtErr error
				if firstParent != "" {
					dtOut, _, dtCode, dtErr = cli.GitRun(ctx, dir, opts.Env, "diff-tree", "--no-commit-id", "--name-only", "-r", firstParent, sha)
				} else {
					dtOut, _, dtCode, dtErr = cli.GitRun(ctx, dir, opts.Env, "diff-tree", "--no-commit-id", "--name-only", "-r", sha)
				}
				if dtErr == nil && dtCode == 0 {
					for _, p := range strings.Split(dtOut, "\n") {
						if p != "" {
							files = append(files, p)
						}
					}
				}
			}
			out = append(out, LayerCommit{
				SHA:       sha,
				Parent:    firstParent,
				Subject:   subject,
				Files:     files,
				SyncMerge: isSync,
			})
		}
		return out
	}

	issues, facts, err := query.OrderedRaftMembers(ctx, dir, opts.Env, tracker, *raft)
	if err != nil {
		return fail(err.Error())
	}
	marked := guardutil.Marked(ctx, dir, opts.Env, *raft)
	if through != "" && !marked {
		return fail(fmt.Sprintf("%s was readied before layers were reviewed one by one (no layers: reviewed): it lands whole, so trace takes no --through", raft.ID))
	}
	orderedIDs := make([]string, len(issues))
	issueByID := make(map[string]store.Item, len(issues))
	for i, iss := range issues {
		orderedIDs[i] = iss.ID
		issueByID[iss.ID] = iss
	}
	if blocker, below := added.Blocker(orderedIDs, facts); blocker != "" {
		if through == "" {
			if below == "" {
				return fail(fmt.Sprintf("%s has nothing to trace: %s waits for ./zn approve %s, or ./zn reject %s", raft.ID, blocker, blocker, blocker))
			}
			through = below
		}
	}
	landed := make(map[string]bool, len(issues))
	for _, iss := range issues {
		if guardutil.Landed(ctx, dir, opts.Env, tracker, iss.ID) {
			landed[iss.ID] = true
		}
	}
	bindIDs, bErr := completion.BindMembers(orderedIDs, landed, through)
	if bErr != nil {
		return fail(bErr.Error())
	}
	bindIssues := make([]store.Item, 0, len(bindIDs))
	for _, id := range bindIDs {
		bindIssues = append(bindIssues, issueByID[id])
	}
	allLayers := guardutil.LayersOf(ctx, dir, opts.Env, raft.ID)
	byIssue := guardutil.LayersByIssue(allLayers)
	mainSHA, _ := guardutil.MainTip(ctx, dir, opts.Env)
	bindLayers := make([]guardutil.Layer, 0, len(bindIssues))
	for _, iss := range bindIssues {
		if l, ok := byIssue[iss.ID]; ok {
			bindLayers = append(bindLayers, l)
		}
	}

	readRaftDocForClosing := func() (string, bool) {
		candidates := []string{raft.Doc}
		for _, st := range []store.State{store.StateActive, store.StateBacklog, store.StateDone} {
			p := store.DirFor(store.KindRaft, st, raft.ID, raft.Root) + "/" + raft.ID + ".md"
			if p != raft.Doc {
				candidates = append(candidates, p)
			}
		}
		for _, ref := range []string{"origin/main", "main"} {
			for _, p := range candidates {
				if out, ok := gitFileTextAt(ref, p); ok {
					return out, true
				}
			}
		}
		if raw, rerr := os.ReadFile(filepath.Join(dir, filepath.FromSlash(raft.Doc))); rerr == nil {
			return string(raw), true
		}
		return "", false
	}
	resolveCommitSHA := func(rev string) (string, error) {
		out, stderr, code, gerr := cli.GitRun(ctx, dir, opts.Env, "rev-parse", "--verify", "--quiet", strings.TrimSpace(rev)+"^{commit}")
		if gerr != nil || code != 0 {
			msg := strings.TrimSpace(stderr)
			if msg == "" {
				msg = "commit not found or ambiguous"
			}
			return "", fmt.Errorf("cannot resolve commit %q: %s", rev, msg)
		}
		sha := strings.ToLower(strings.TrimSpace(out))
		if len(sha) != 40 {
			return "", fmt.Errorf("resolved commit %q is not a 40-hex SHA: %q", rev, sha)
		}
		return sha, nil
	}
	closingSources := func() ([]string, bool, error) {
		raftDoc, ok := readRaftDocForClosing()
		if !ok {
			return nil, false, nil
		}
		commits, isClosing, perr := trackerfmt.ParseCloses(raftDoc)
		if perr != nil {
			return nil, true, fmt.Errorf("%s: invalid Closes: line: %w", raft.Doc, perr)
		}
		if !isClosing {
			return nil, false, nil
		}
		mainRef := guardutil.MainRef(ctx, dir, opts.Env)
		var paths []string
		for _, c := range commits {
			full, rerr := resolveCommitSHA(c)
			if rerr != nil {
				return nil, true, fmt.Errorf("%s: Closes: commit %s: %w", raft.ID, c, rerr)
			}
			_, stderr, ancCode, aerr := cli.GitRun(ctx, dir, opts.Env, "merge-base", "--is-ancestor", full, mainRef)
			if aerr != nil && ancCode != 1 {
				return nil, true, fmt.Errorf("%s: Closes: commit %s: %w", raft.ID, c, aerr)
			}
			if ancCode == 1 {
				return nil, true, fmt.Errorf("%s: Closes: commit %s is not on %s", raft.ID, c, mainRef)
			}
			if ancCode != 0 {
				return nil, true, fmt.Errorf("%s: Closes: commit %s reachability check failed (exit %d): %s", raft.ID, c, ancCode, strings.TrimSpace(stderr))
			}
			dtOut, dtErr, dtCode, derr := cli.GitRun(ctx, dir, opts.Env, "diff-tree", "--no-commit-id", "--name-only", "-r", "-m", "--first-parent", "--root", full)
			if derr != nil || dtCode != 0 {
				return nil, true, fmt.Errorf("%s: Closes: commit %s diff-tree failed (exit %d): %s", raft.ID, c, dtCode, strings.TrimSpace(dtErr))
			}
			for _, line := range strings.Split(dtOut, "\n") {
				if p := strings.TrimSpace(line); p != "" {
					paths = append(paths, p)
				}
			}
		}
		return sourceOf(paths), true, nil
	}
	unionSources := func(a, b []string) []string {
		if len(b) == 0 {
			return a
		}
		seen := make(map[string]bool, len(a)+len(b))
		out := make([]string, 0, len(a)+len(b))
		for _, s := range a {
			if !seen[s] {
				seen[s] = true
				out = append(out, s)
			}
		}
		for _, s := range b {
			if !seen[s] {
				seen[s] = true
				out = append(out, s)
			}
		}
		sort.Strings(out)
		return out
	}

	if len(flagOpts["--check"]) == 0 {
		if len(bindLayers) == 0 {
			return fail(fmt.Sprintf("%s has no layers: zn start %s", raft.ID, raft.ID))
		}
		if len(bindLayers) != len(bindIssues) {
			return fail(fmt.Sprintf("%s has %d layer(s) for %d issue(s)", raft.ID, len(bindLayers), len(bindIssues)))
		}
		baseTip, basePr, berr := guardutil.LayerBelow(ctx, dir, opts.Env, tracker, raft.ID, issues, allLayers, bindIssues[0].ID, mainSHA)
		if berr != nil {
			return fail(berr.Error())
		}
		onto := baseTip
		topFinishSHA := ""
		topTip := ""
		for i, layer := range bindLayers {
			if layer.Issue != bindIssues[i].ID {
				return fail(fmt.Sprintf("%s layer for %s is %s", raft.ID, bindIssues[i].ID, layer.Name))
			}
			tip, _ := guardutil.LocalOrOriginTip(ctx, dir, opts.Env, layer)
			if tip == "" {
				return fail(fmt.Sprintf("%s has no tip", layer.Name))
			}
			if _, _, ancCode, ancErr := cli.GitRun(ctx, dir, opts.Env, "merge-base", "--is-ancestor", onto, tip); ancErr != nil || ancCode != 0 {
				return fail(fmt.Sprintf("%s is not stacked on the layer below: zn restack %s", layer.Name, raft.ID))
			}
			finishSHA, finOK := guardutil.LayerFinishSHA(ctx, dir, opts.Env, tracker, layer, onto, tip)
			if !finOK || finishSHA == "" {
				return fail(fmt.Sprintf("%s is not finished: zn finish %s", layer.Issue, layer.Issue))
			}
			if i == len(bindLayers)-1 {
				topFinishSHA = finishSHA
				topTip = tip
			}
			onto = tip
		}
		issueDocs := buildIssueDocs(bindIssues, topTip)
		diffBase := traceDiffBase(baseTip, basePr, topTip)
		changedSources := sourceOf(diffNamesBetween(diffBase, topTip))
		extraSources, _, cErr := closingSources()
		if cErr != nil {
			return fail(cErr.Error())
		}
		changedSources = unionSources(changedSources, extraSources)
		claims, claimErrs := DeriveClaims(issueDocs)
		if len(claimErrs) > 0 {
			return fail(strings.Join(claimErrs, "\n"))
		}
		fmt.Fprint(stdout, Skeleton(raft.ID, topFinishSHA, claims, changedSources))
		return 0
	}

	// --check mode
	if len(bindLayers) == 0 {
		return fail(fmt.Sprintf("%s has no layers: zn start %s", raft.ID, raft.ID))
	}
	topLayer := bindLayers[len(bindLayers)-1]
	topTip, _ := guardutil.LocalOrOriginTip(ctx, dir, opts.Env, topLayer)
	if topTip == "" {
		return fail(fmt.Sprintf("%s has no tip", topLayer.Name))
	}
	useWT := headSHA() == topTip
	traceName := "trace.md"
	if marked {
		ref := topTip
		if useWT {
			ref = ""
		}
		if rounds := guardutil.Rounds(ctx, dir, opts.Env, ref, raft.Dir, "trace-"); len(rounds) > 0 {
			traceName = fmt.Sprintf("trace-%03d.md", rounds[len(rounds)-1])
		}
	}
	tracePath := raft.Dir + "/" + traceName
	var (
		tableText string
		hasTable  bool
	)
	if tableFile != "" {
		raw, rerr := os.ReadFile(tableFile)
		if rerr != nil {
			return fail(fmt.Sprintf("no %s: %v", tableFile, rerr))
		}
		tableText, hasTable = string(raw), true
	} else {
		tableText, hasTable = fileTextAt(topTip, tracePath, useWT)
	}
	if !hasTable {
		return fail(fmt.Sprintf("no %s: run zn trace %s and fill the table", tracePath, raft.ID))
	}

	baseTip, basePr, berr := guardutil.LayerBelow(ctx, dir, opts.Env, tracker, raft.ID, issues, allLayers, bindIssues[0].ID, mainSHA)
	if berr != nil {
		return fail(berr.Error())
	}
	onto := baseTip
	layerHistories := make([]LayerHistory, 0, len(bindLayers))
	for _, layer := range bindLayers {
		tip, _ := guardutil.LocalOrOriginTip(ctx, dir, opts.Env, layer)
		stacked := false
		if tip != "" {
			if _, _, ancCode, ancErr := cli.GitRun(ctx, dir, opts.Env, "merge-base", "--is-ancestor", onto, tip); ancErr == nil && ancCode == 0 {
				stacked = true
			}
		}
		var commits []LayerCommit
		if tip != "" && stacked {
			commits = collectLayerCommits(onto, tip)
		}
		layerTitle := layer.Issue
		if issueItem, ierr := tracker.Find(layer.Issue); ierr == nil && issueItem != nil {
			layerTitle = guardutil.IssueTitle(dir, *issueItem)
		}
		layerHistories = append(layerHistories, LayerHistory{
			Name:           layer.Name,
			Issue:          layer.Issue,
			Title:          layerTitle,
			Base:           onto,
			Tip:            tip,
			StackedOnBelow: stacked,
			Commits:        commits,
		})
		if tip != "" {
			onto = tip
		}
	}

	issueDocs := buildIssueDocs(bindIssues, topTip)
	diffBase := traceDiffBase(baseTip, basePr, topTip)
	changedSources := sourceOf(diffNamesBetween(diffBase, topTip))
	extraSources, isClosing, cErr := closingSources()
	if cErr != nil {
		return fail(cErr.Error())
	}
	changedSources = unionSources(changedSources, extraSources)

	candidatePaths := make(map[string]bool)
	for _, idoc := range issueDocs {
		candidatePaths[idoc.DocPath] = true
		candidatePaths[idoc.CheckPath] = true
	}
	for _, src := range changedSources {
		candidatePaths[src] = true
	}
	for _, m := range fileLineRefRe.FindAllStringSubmatch(tableText, -1) {
		candidatePaths[m[1]] = true
	}

	filesAtCommit := make(map[string]FileMeta)
	for p := range candidatePaths {
		if txt, ok := gitFileTextAt(topTip, p); ok {
			filesAtCommit[p] = FileMeta{Lines: SplitLines(txt)}
		}
	}

	raftDocText, _ := fileTextAt(topTip, raft.Doc, useWT)
	findings := Check(CheckInput{
		RaftID:         raft.ID,
		RaftDir:        raft.Dir,
		TableText:      tableText,
		TraceName:      traceName,
		Layers:         layerHistories,
		HasLayers:      true,
		Issues:         issueDocs,
		RaftDocText:    raftDocText,
		ChangedSources: changedSources,
		FilesAtCommit:  filesAtCommit,
		IsClosing:      isClosing,
	})
	if len(findings) > 0 {
		fmt.Fprintln(stderr, strings.Join(findings, "\n"))
		return 1
	}
	fmt.Fprintf(stdout, "ok: %s\n", raft.ID)
	return 0
}
