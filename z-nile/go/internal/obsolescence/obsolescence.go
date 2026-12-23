// Package obsolescence provides pure, offline detection and formatting for open backlog tickets made obsolete by a landed raft.
package obsolescence

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
)

// ChangeStatus classifies a file change in a git diff-tree listing.
type ChangeStatus string

// StatusAdded, StatusModified, StatusDeleted, and StatusRenamed represent git diff-tree change statuses.
const (
	StatusAdded    ChangeStatus = "A"
	StatusModified ChangeStatus = "M"
	StatusDeleted  ChangeStatus = "D"
	StatusRenamed  ChangeStatus = "R"
)

// ChangedFile describes one normalized non-tracker file change from a landing diff.
type ChangedFile struct {
	Status  ChangeStatus
	Path    string
	NewPath string
}

// BacklogTicket holds the read-only metadata needed to classify one open backlog issue.
type BacklogTicket struct {
	ID        string
	Title     string
	Slug      string
	Status    string
	State     string
	DependsOn []string
	Touched   []string
	Body      string
}

// CandidateKind names the deterministic signal that flagged a backlog ticket.
type CandidateKind string

// CandidateKind constants in descending priority order.
const (
	KindExplicitSupersede CandidateKind = "explicit-supersede"
	KindTargetDeleted     CandidateKind = "target-deleted"
	KindDuplicateTitle    CandidateKind = "duplicate-title"
	KindTargetsCovered    CandidateKind = "targets-covered"
)

// Candidate represents one flagged open backlog ticket and its proposed close reason.
type Candidate struct {
	ID     string
	Title  string
	Kind   CandidateKind
	Reason string
}

// Input supplies the landed raft metadata, diff changes, optional tree predicate, and backlog tickets to Scan.
type Input struct {
	RaftID          string
	LandedIDs       []string
	LandedTitles    map[string]string
	LandedSupersede map[string][]string
	Changes         []ChangedFile
	TreeHasPrefix   func(prefix string) bool
	Tickets         []BacklogTicket
}

// Report contains the sorted landed member IDs and flagged backlog candidates for one raft landing.
type Report struct {
	RaftID     string
	LandedIDs  []string
	Candidates []Candidate
}

const sectionHeading = "## Obsolescence sweep"

var (
	supersedesLineRe = regexp.MustCompile(`(?i)^supersedes:\s*(.*)$`)
	issueIDRe        = regexp.MustCompile(`[fdc]\d{4}`)
	backtickSpanRe   = regexp.MustCompile("`([^`]+)`")
	nonAlphaNumRe    = regexp.MustCompile(`[^a-z0-9]+`)
	fenceRe          = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})")
)

// ParseDiffTree parses `git diff-tree -r --name-status -M --no-commit-id` output, dropping blank lines and .trackers/ paths.
func ParseDiffTree(raw string) []ChangedFile {
	var out []ChangedFile
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) < 2 {
			continue
		}
		statusRaw := strings.TrimSpace(fields[0])
		p := normalizePath(fields[1])
		if p == "" || isTrackerPath(p) {
			continue
		}
		cf := ChangedFile{Path: p}
		switch {
		case statusRaw == "A":
			cf.Status = StatusAdded
		case statusRaw == "D":
			cf.Status = StatusDeleted
		case strings.HasPrefix(statusRaw, "R") && len(fields) >= 3:
			np := normalizePath(fields[2])
			if isTrackerPath(np) {
				continue
			}
			cf.Status = StatusRenamed
			cf.NewPath = np
		default:
			cf.Status = StatusModified
		}
		out = append(out, cf)
	}
	return out
}

// ParseSupersedes extracts unique sorted [fdc]NNNN IDs from unfenced Supersedes: lines in doc.
func ParseSupersedes(doc string) []string {
	seen := make(map[string]bool)
	var fenceChar byte
	fenceLen := 0
	for _, rawLine := range strings.Split(doc, "\n") {
		line := strings.TrimRight(rawLine, "\r")
		if fc, fl, ok := matchFence(line); ok {
			if fenceLen == 0 {
				fenceChar, fenceLen = fc, fl
			} else if fc == fenceChar && fl >= fenceLen && strings.TrimSpace(strings.TrimLeft(line, " \t"+string(fc))) == "" {
				fenceChar, fenceLen = 0, 0
			}
			continue
		}
		if fenceLen > 0 {
			continue
		}
		if m := supersedesLineRe.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
			for _, id := range issueIDRe.FindAllString(m[1], -1) {
				seen[id] = true
			}
		}
	}
	return sortedKeys(seen)
}

// ExtractBodyPaths extracts unique backticked repo-relative file paths with extensions from unfenced lines of body.
func ExtractBodyPaths(body string) []string {
	seen := make(map[string]bool)
	var out []string
	var fenceChar byte
	fenceLen := 0
	for _, rawLine := range strings.Split(body, "\n") {
		line := strings.TrimRight(rawLine, "\r")
		if fc, fl, ok := matchFence(line); ok {
			if fenceLen == 0 {
				fenceChar, fenceLen = fc, fl
			} else if fc == fenceChar && fl >= fenceLen && strings.TrimSpace(strings.TrimLeft(line, " \t"+string(fc))) == "" {
				fenceChar, fenceLen = 0, 0
			}
			continue
		}
		if fenceLen > 0 {
			continue
		}
		for _, m := range backtickSpanRe.FindAllStringSubmatch(line, -1) {
			tok := strings.TrimSpace(m[1])
			if tok == "" || strings.Contains(tok, "://") || strings.ContainsAny(tok, " \t\r\n<>*") {
				continue
			}
			p := normalizePath(tok)
			if p == "" || isTrackerPath(p) || !strings.Contains(p, "/") {
				continue
			}
			ext := path.Ext(p)
			if ext == "" || ext == "." {
				continue
			}
			if !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
		}
	}
	return out
}

// NormalizeTitle lowercases title and collapses non-ASCII-alphanumeric runs to single spaces.
func NormalizeTitle(title string) string {
	s := strings.ToLower(title)
	s = nonAlphaNumRe.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

// IsGenericTarget reports whether p is a shared or boilerplate file excluded from targets-covered detection.
func IsGenericTarget(p string) bool {
	np := normalizePath(p)
	if isTrackerPath(np) {
		return true
	}
	switch np {
	case "AGENTS.md", "CLAUDE.md", "README.md", "taste.md", "go.mod", "go.sum",
		"z-nile/projects.toml", "z-nile/settings.toml", "z-nile/check.sh", "z-nile/go/cmd/zn/commands.go":
		return true
	}
	base := path.Base(np)
	return base == "SKILL.md" || base == "architecture.md" || base == "game-design.md"
}

// Scan classifies open backlog tickets against a landed raft using deterministic priority rules.
func Scan(in Input) Report {
	landedIDs := append([]string(nil), in.LandedIDs...)
	sort.Strings(landedIDs)
	landedSet := make(map[string]bool, len(landedIDs))
	for _, id := range landedIDs {
		landedSet[id] = true
	}
	membersLabel := strings.Join(landedIDs, ", ")
	if membersLabel == "" {
		membersLabel = in.RaftID
	}

	supersedeBy := make(map[string]string)
	var supKeys []string
	for k := range in.LandedSupersede {
		supKeys = append(supKeys, k)
	}
	sort.Strings(supKeys)
	for _, landedID := range supKeys {
		for _, targetID := range in.LandedSupersede[landedID] {
			if _, exists := supersedeBy[targetID]; !exists {
				supersedeBy[targetID] = landedID
			}
		}
	}

	titleToLanded := make(map[string]string)
	var titleKeys []string
	for k := range in.LandedTitles {
		titleKeys = append(titleKeys, k)
	}
	sort.Strings(titleKeys)
	for _, landedID := range titleKeys {
		norm := NormalizeTitle(in.LandedTitles[landedID])
		if len(norm) >= 8 {
			if _, exists := titleToLanded[norm]; !exists {
				titleToLanded[norm] = landedID
			}
		}
	}

	deletedByPath := make(map[string]ChangedFile)
	deletedPaths := make([]string, 0)
	coveredStatuses := make(map[string][]ChangeStatus)
	for _, cf := range in.Changes {
		p := normalizePath(cf.Path)
		if p == "" || isTrackerPath(p) {
			continue
		}
		normCF := ChangedFile{Status: cf.Status, Path: p, NewPath: normalizePath(cf.NewPath)}
		if normCF.Status == StatusDeleted || normCF.Status == StatusRenamed {
			deletedByPath[p] = normCF
			deletedPaths = append(deletedPaths, p)
		}
		coveredStatuses[p] = append(coveredStatuses[p], normCF.Status)
		if normCF.NewPath != "" && !isTrackerPath(normCF.NewPath) {
			coveredStatuses[normCF.NewPath] = append(coveredStatuses[normCF.NewPath], normCF.Status)
		}
	}
	sort.Strings(deletedPaths)

	var candidates []Candidate
	for _, t := range in.Tickets {
		if t.State != "backlog" || landedSet[t.ID] || strings.HasPrefix(t.Status, "closed") {
			continue
		}
		if landedID, ok := supersedeBy[t.ID]; ok {
			candidates = append(candidates, Candidate{
				ID:     t.ID,
				Title:  t.Title,
				Kind:   KindExplicitSupersede,
				Reason: fmt.Sprintf("explicitly superseded by %s (%s)", in.RaftID, landedID),
			})
			continue
		}
		if reason := matchDeletedTarget(t, deletedByPath, deletedPaths, in.TreeHasPrefix, in.RaftID, membersLabel); reason != "" {
			candidates = append(candidates, Candidate{
				ID:     t.ID,
				Title:  t.Title,
				Kind:   KindTargetDeleted,
				Reason: reason,
			})
			continue
		}
		if norm := NormalizeTitle(t.Title); len(norm) >= 8 {
			if landedID, ok := titleToLanded[norm]; ok {
				candidates = append(candidates, Candidate{
					ID:     t.ID,
					Title:  t.Title,
					Kind:   KindDuplicateTitle,
					Reason: fmt.Sprintf("title duplicates landed ticket %s (%s)", in.RaftID, landedID),
				})
				continue
			}
		}
		if reason := matchTargetsCovered(t, coveredStatuses, in.RaftID, membersLabel); reason != "" {
			candidates = append(candidates, Candidate{
				ID:     t.ID,
				Title:  t.Title,
				Kind:   KindTargetsCovered,
				Reason: reason,
			})
		}
	}

	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].ID < candidates[j].ID
	})
	return Report{
		RaftID:     in.RaftID,
		LandedIDs:  landedIDs,
		Candidates: candidates,
	}
}

// FormatStdout renders the human-readable stdout summary for a landing report, or "" when there are no candidates.
func FormatStdout(r Report) string {
	if len(r.Candidates) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "obsolescence-sweep: %s flagged %d open backlog candidate(s) (no backlog tickets modified):\n", r.RaftID, len(r.Candidates))
	for _, c := range r.Candidates {
		fmt.Fprintf(&b, "  - %s [%s] %s — proposed close reason: %s\n", c.ID, c.Kind, collapseSpaces(c.Title), collapseSpaces(c.Reason))
	}
	return b.String()
}

// FormatPRSection renders the markdown table section for a landed PR description, or "" when there are no candidates.
func FormatPRSection(r Report) string {
	if len(r.Candidates) == 0 {
		return ""
	}
	members := strings.Join(r.LandedIDs, ", ")
	if members == "" {
		members = r.RaftID
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n\n", sectionHeading)
	fmt.Fprintf(&b, "Flagged **%d** open backlog candidate(s) against `%s` (%s). No backlog tickets were modified or closed.\n\n", len(r.Candidates), r.RaftID, members)
	b.WriteString("| Ticket | Signal | Title | Proposed close reason |\n")
	b.WriteString("|---|---|---|---|\n")
	for _, c := range r.Candidates {
		fmt.Fprintf(&b, "| `%s` | `%s` | %s | %s |\n", c.ID, c.Kind, escapeCell(c.Title), escapeCell(c.Reason))
	}
	return b.String()
}

// MergePRSection idempotently replaces an existing unfenced "## Obsolescence sweep" section or appends section.
func MergePRSection(existing, section string) string {
	if strings.TrimSpace(section) == "" {
		return existing
	}
	cleanSec := strings.TrimRight(section, "\n") + "\n"
	if strings.TrimSpace(existing) == "" {
		return cleanSec
	}
	lines := strings.Split(existing, "\n")
	start := -1
	end := len(lines)
	var fenceChar byte
	fenceLen := 0
	for i, rawLine := range lines {
		line := strings.TrimRight(rawLine, "\r")
		if fc, fl, ok := matchFence(line); ok {
			if fenceLen == 0 {
				fenceChar, fenceLen = fc, fl
			} else if fc == fenceChar && fl >= fenceLen && strings.TrimSpace(strings.TrimLeft(line, " \t"+string(fc))) == "" {
				fenceChar, fenceLen = 0, 0
			}
			continue
		}
		if fenceLen > 0 {
			continue
		}
		trimmed := strings.TrimSpace(line)
		if start < 0 {
			if trimmed == sectionHeading {
				start = i
			}
		} else if strings.HasPrefix(trimmed, "## ") {
			end = i
			break
		}
	}
	if start < 0 {
		return strings.TrimRight(existing, "\n") + "\n\n" + cleanSec
	}
	var b strings.Builder
	prefix := strings.Join(lines[:start], "\n")
	if prefix != "" {
		b.WriteString(strings.TrimRight(prefix, "\n"))
		b.WriteString("\n\n")
	}
	b.WriteString(cleanSec)
	if end < len(lines) {
		b.WriteString("\n")
		b.WriteString(strings.Join(lines[end:], "\n"))
	}
	return b.String()
}

func matchDeletedTarget(t BacklogTicket, deletedByPath map[string]ChangedFile, deletedPaths []string, treeHasPrefix func(string) bool, raftID, membersLabel string) string {
	for _, raw := range t.Touched {
		p := normalizePath(raw)
		if p == "" || isTrackerPath(p) {
			continue
		}
		if cf, ok := deletedByPath[p]; ok {
			if cf.Status == StatusRenamed {
				return fmt.Sprintf("target file %s renamed to %s by %s (%s)", cf.Path, cf.NewPath, raftID, membersLabel)
			}
			return fmt.Sprintf("target file %s deleted by %s (%s)", cf.Path, raftID, membersLabel)
		}
		if treeHasPrefix != nil {
			prefix := p + "/"
			for _, dp := range deletedPaths {
				if strings.HasPrefix(dp, prefix) {
					if !treeHasPrefix(prefix) {
						return fmt.Sprintf("target directory %s removed by %s (%s)", p, raftID, membersLabel)
					}
					break
				}
			}
		}
	}
	for _, p := range ExtractBodyPaths(t.Body) {
		if cf, ok := deletedByPath[p]; ok {
			if cf.Status == StatusRenamed {
				return fmt.Sprintf("target file %s renamed to %s by %s (%s)", cf.Path, cf.NewPath, raftID, membersLabel)
			}
			return fmt.Sprintf("target file %s deleted by %s (%s)", cf.Path, raftID, membersLabel)
		}
	}
	return ""
}

func matchTargetsCovered(t BacklogTicket, coveredStatuses map[string][]ChangeStatus, raftID, membersLabel string) string {
	seen := make(map[string]bool)
	var targets []string
	for _, raw := range t.Touched {
		p := normalizePath(raw)
		if p == "" || IsGenericTarget(p) || seen[p] {
			continue
		}
		seen[p] = true
		targets = append(targets, p)
	}
	if len(targets) == 0 {
		return ""
	}
	allAdded := true
	for _, p := range targets {
		statuses, ok := coveredStatuses[p]
		if !ok || len(statuses) == 0 {
			return ""
		}
		for _, st := range statuses {
			if st != StatusAdded {
				allAdded = false
			}
		}
	}
	if len(targets) == 1 && !allAdded {
		return ""
	}
	sort.Strings(targets)
	return fmt.Sprintf("all target files covered by %s (%s): %s", raftID, membersLabel, strings.Join(targets, ", "))
}

func normalizePath(p string) string {
	p = strings.ReplaceAll(strings.TrimSpace(p), "\\", "/")
	for strings.HasPrefix(p, "./") {
		p = strings.TrimPrefix(p, "./")
	}
	p = strings.TrimRight(p, "/")
	if p == "." {
		return ""
	}
	return p
}

func isTrackerPath(p string) bool {
	return p == ".trackers" || strings.HasPrefix(p, ".trackers/")
}

func matchFence(line string) (byte, int, bool) {
	m := fenceRe.FindStringSubmatch(line)
	if m == nil {
		return 0, 0, false
	}
	return m[1][0], len(m[1]), true
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func collapseSpaces(s string) string {
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	return strings.TrimSpace(s)
}

func escapeCell(s string) string {
	return strings.ReplaceAll(collapseSpaces(s), "|", `\|`)
}
