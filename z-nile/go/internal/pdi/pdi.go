// Package pdi implements pure domain logic for Pre-Design Investigations (PDIs).
package pdi

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

const (
	// IDPrefix is the leading letter of every PDI identifier.
	IDPrefix = "P"
	// DirName is the directory under each project root that holds PDI folders.
	DirName = "pdis"
	// ReportFile is the evidence report filename inside a PDI folder.
	ReportFile = "report.md"
	// StatusOpen marks a newly recorded PDI with no validated report yet.
	StatusOpen = "open"
	// StatusReported marks a PDI whose evidence report passed validation.
	StatusReported = "reported"
	// StatusPromoted marks a PDI promoted to a tracker issue.
	StatusPromoted = "promoted"
	// StatusClosed marks a PDI closed without entering the backlog.
	StatusClosed = "closed"
)

// PDI holds parsed metadata and markdown body of one <P-id>.md document.
type PDI struct {
	ID            string
	Title         string
	Slug          string
	Project       string
	Status        string
	Created       string
	PromotedIssue string
	CloseReason   string
	Body          string
}

// Entry describes one located PDI across project roots.
type Entry struct {
	ID        string
	Root      string
	Project   string
	Dir       string
	Doc       string
	Report    string
	HasReport bool
	DocData   PDI
}

var (
	idRe      = regexp.MustCompile(`^P[0-9]{4}$`)
	issueIDRe = regexp.MustCompile(`^[fdc][0-9]{4}$`)
	slugRe    = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	dateRe    = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)
)

var allowedKeys = map[string]bool{
	"id":             true,
	"title":          true,
	"slug":           true,
	"project":        true,
	"status":         true,
	"created":        true,
	"promoted_issue": true,
	"close_reason":   true,
}

var forbiddenConfigFiles = map[string]bool{
	".models.toml":   true,
	".gitattributes": true,
	".gitmodules":    true,
	".luaurc":        true,
	".config.luau":   true,
}

var requiredFindingsSubsections = []string{
	"### Measurements",
	"### Code inspection",
	"### Logs",
	"### Web research & prior art",
}

// IsID reports whether id matches the canonical PNNNN identifier format.
func IsID(id string) bool {
	return idRe.MatchString(id)
}

// ValidSlug reports whether slug matches the lowercase hyphenated slug grammar.
func ValidSlug(slug string) bool {
	return slugRe.MatchString(slug)
}

// ValidStatus reports whether status is one of the four allowed PDI statuses.
func ValidStatus(status string) bool {
	switch status {
	case StatusOpen, StatusReported, StatusPromoted, StatusClosed:
		return true
	default:
		return false
	}
}

// FormatID formats n as a zero-padded PNNNN identifier.
func FormatID(n int) string {
	return fmt.Sprintf("%s%04d", IDPrefix, n)
}

// NextNumber returns one above the highest valid PNNNN identifier in existingIDs.
func NextNumber(existingIDs []string) int {
	maxN := 0
	for _, id := range existingIDs {
		if !IsID(id) {
			continue
		}
		n, err := strconv.Atoi(id[1:])
		if err == nil && n > maxN {
			maxN = n
		}
	}
	return maxN + 1
}

// SlugToTitle converts a hyphenated slug into a readable sentence-case title.
func SlugToTitle(slug string) string {
	parts := strings.Split(slug, "-")
	var words []string
	for _, part := range parts {
		if part != "" {
			words = append(words, part)
		}
	}
	if len(words) == 0 {
		return ""
	}
	title := strings.Join(words, " ")
	return strings.ToUpper(title[:1]) + title[1:]
}

// DirFor returns the repository-relative folder path for id under root.
func DirFor(root, id string) string {
	return path.Join(strings.TrimSuffix(root, "/"), DirName, id)
}

// DocPath returns the repository-relative document path for id under root.
func DocPath(root, id string) string {
	return path.Join(DirFor(root, id), id+".md")
}

// ReportPath returns the repository-relative report path for id under root.
func ReportPath(root, id string) string {
	return path.Join(DirFor(root, id), ReportFile)
}

// ParseDoc parses and strictly validates a PDI document's frontmatter and body.
func ParseDoc(text string) (*PDI, error) {
	norm := strings.ReplaceAll(text, "\r\n", "\n")
	if !strings.HasPrefix(norm, "---\n") {
		return nil, fmt.Errorf("missing frontmatter opening delimiter ---")
	}
	rest := norm[len("---\n"):]
	var front, body string
	if idx := strings.Index(rest, "\n---\n"); idx >= 0 {
		front = rest[:idx]
		body = rest[idx+len("\n---\n"):]
	} else if strings.HasSuffix(rest, "\n---") {
		front = rest[:len(rest)-len("\n---")]
		body = ""
	} else if rest == "---" {
		front = ""
		body = ""
	} else if strings.HasPrefix(rest, "---\n") {
		front = ""
		body = rest[len("---\n"):]
	} else {
		return nil, fmt.Errorf("unclosed frontmatter delimiter ---")
	}

	vals := make(map[string]string, len(allowedKeys))
	for i, line := range strings.Split(front, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			return nil, fmt.Errorf("frontmatter line %d missing colon: %q", i+1, line)
		}
		key := strings.TrimSpace(k)
		if !allowedKeys[key] {
			return nil, fmt.Errorf("unknown frontmatter key %q", key)
		}
		if _, dup := vals[key]; dup {
			return nil, fmt.Errorf("duplicate frontmatter key %q", key)
		}
		vals[key] = strings.TrimSpace(v)
	}

	p := &PDI{
		ID:            vals["id"],
		Title:         vals["title"],
		Slug:          vals["slug"],
		Project:       vals["project"],
		Status:        vals["status"],
		Created:       vals["created"],
		PromotedIssue: vals["promoted_issue"],
		CloseReason:   vals["close_reason"],
		Body:          body,
	}
	if err := validatePDI(*p); err != nil {
		return nil, err
	}
	return p, nil
}

func validatePDI(p PDI) error {
	if !IsID(p.ID) {
		return fmt.Errorf("invalid id %q (expected PNNNN)", p.ID)
	}
	if strings.TrimSpace(p.Title) == "" || strings.ContainsAny(p.Title, "\r\n") {
		return fmt.Errorf("invalid title %q (must be non-empty single line)", p.Title)
	}
	if !ValidSlug(p.Slug) {
		return fmt.Errorf("invalid slug %q (expected ^[a-z][a-z0-9-]*$)", p.Slug)
	}
	if strings.TrimSpace(p.Project) == "" || strings.ContainsAny(p.Project, "\r\n") {
		return fmt.Errorf("invalid project %q", p.Project)
	}
	if !ValidStatus(p.Status) {
		return fmt.Errorf("invalid status %q (expected open, reported, promoted, or closed)", p.Status)
	}
	if !dateRe.MatchString(p.Created) {
		return fmt.Errorf("invalid created date %q (expected YYYY-MM-DD)", p.Created)
	}
	switch p.Status {
	case StatusPromoted:
		if !issueIDRe.MatchString(p.PromotedIssue) {
			return fmt.Errorf("status promoted requires valid promoted_issue ([fdc]NNNN), got %q", p.PromotedIssue)
		}
		if p.CloseReason != "" {
			return fmt.Errorf("status promoted must not set close_reason (%q)", p.CloseReason)
		}
	case StatusClosed:
		if strings.TrimSpace(p.CloseReason) == "" || strings.ContainsAny(p.CloseReason, "\r\n") {
			return fmt.Errorf("status closed requires non-empty single-line close_reason")
		}
		if p.PromotedIssue != "" {
			return fmt.Errorf("status closed must not set promoted_issue (%q)", p.PromotedIssue)
		}
	default:
		if p.PromotedIssue != "" {
			return fmt.Errorf("status %s must not set promoted_issue (%q)", p.Status, p.PromotedIssue)
		}
		if p.CloseReason != "" {
			return fmt.Errorf("status %s must not set close_reason (%q)", p.Status, p.CloseReason)
		}
	}
	return nil
}

func formatFrontmatter(p PDI) string {
	var b strings.Builder
	b.WriteString("---\n")
	fmt.Fprintf(&b, "id: %s\n", p.ID)
	fmt.Fprintf(&b, "title: %s\n", p.Title)
	fmt.Fprintf(&b, "slug: %s\n", p.Slug)
	fmt.Fprintf(&b, "project: %s\n", p.Project)
	fmt.Fprintf(&b, "status: %s\n", p.Status)
	fmt.Fprintf(&b, "created: %s\n", p.Created)
	if p.PromotedIssue != "" {
		fmt.Fprintf(&b, "promoted_issue: %s\n", p.PromotedIssue)
	} else {
		b.WriteString("promoted_issue:\n")
	}
	if p.CloseReason != "" {
		fmt.Fprintf(&b, "close_reason: %s\n", p.CloseReason)
	} else {
		b.WriteString("close_reason:\n")
	}
	b.WriteString("---\n")
	return b.String()
}

// RenderDoc formats a new or updated PDI document with canonical frontmatter and body.
func RenderDoc(p PDI, hunch string, questions []string) (string, error) {
	if err := validatePDI(p); err != nil {
		return "", err
	}
	if strings.TrimSpace(hunch) == "" {
		hunch = "pending"
	}
	var qLines []string
	for _, q := range questions {
		q = strings.TrimSpace(q)
		if q != "" {
			qLines = append(qLines, "- "+q)
		}
	}
	if len(qLines) == 0 {
		qLines = []string{"- none"}
	}
	var b strings.Builder
	b.WriteString(formatFrontmatter(p))
	b.WriteByte('\n')
	fmt.Fprintf(&b, "# %s: %s\n\n", p.ID, p.Title)
	b.WriteString("## Hunch\n")
	b.WriteString(strings.TrimSpace(hunch))
	b.WriteString("\n\n## Questions\n")
	b.WriteString(strings.Join(qLines, "\n"))
	b.WriteString("\n\n## Evidence summary\npending\n\n## Outcome\npending\n")
	return b.String(), nil
}

// RenderReportTemplate returns the markdown scaffold for a PDI evidence report.
func RenderReportTemplate(id, title string) string {
	return fmt.Sprintf(`# Report: %s

%s

## Scope
Read-only investigation for %s. No repository code, configuration, or existing issue modified; only this PDI folder is written.

## Findings
### Measurements
<!-- Record concrete measurements, or: none — <reason>. -->

### Code inspection
<!-- Record file:line references inspected, or: none — <reason>. -->

### Logs
<!-- Record relevant log excerpts, or: none — <reason>. -->

### Web research & prior art
<!-- Record external research, docs, or prior art, or: none — <reason>. -->

## Recommendation
<!-- promote | close — summarize the evidence and rationale. -->
`, id, title, id)
}

// ValidateReport returns a list of schema problems in report markdown text.
func ValidateReport(text string) []string {
	norm := strings.ReplaceAll(text, "\r\n", "\n")
	lines := strings.Split(norm, "\n")

	type headingSpan struct {
		heading string
		level   int
		start   int
		end     int
	}
	var spans []headingSpan
	inFence := false
	for i, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		level := headingLevel(trimmed)
		if level > 0 {
			spans = append(spans, headingSpan{
				heading: trimmed,
				level:   level,
				start:   i + 1,
				end:     len(lines),
			})
		}
	}
	for i := range spans {
		for j := i + 1; j < len(spans); j++ {
			if spans[j].level <= spans[i].level {
				spans[i].end = spans[j].start - 1
				break
			}
		}
	}

	findSpan := func(heading string, from, to int) (headingSpan, bool) {
		for _, s := range spans {
			if s.heading == heading && s.start > from && s.start <= to {
				return s, true
			}
		}
		return headingSpan{}, false
	}
	hasContent := func(s headingSpan, skipHeadings bool) bool {
		for i := s.start; i < s.end && i < len(lines); i++ {
			t := strings.TrimSpace(lines[i])
			if t == "" {
				continue
			}
			if strings.HasPrefix(t, "<!--") && strings.HasSuffix(t, "-->") {
				continue
			}
			if skipHeadings && headingLevel(t) > 0 {
				continue
			}
			return true
		}
		return false
	}

	var problems []string
	for _, req := range []string{"## Scope", "## Findings", "## Recommendation"} {
		sp, ok := findSpan(req, 0, len(lines))
		if !ok {
			problems = append(problems, fmt.Sprintf("missing required section %q", req))
			continue
		}
		if req == "## Findings" {
			if !hasContent(sp, true) {
				problems = append(problems, fmt.Sprintf("empty required section %q", req))
			}
			for _, sub := range requiredFindingsSubsections {
				subSpan, subOK := findSpan(sub, sp.start-1, sp.end)
				if !subOK {
					problems = append(problems, fmt.Sprintf("missing required subsection %q under \"## Findings\"", sub))
					continue
				}
				if !hasContent(subSpan, false) {
					problems = append(problems, fmt.Sprintf("empty required subsection %q", sub))
				}
			}
			continue
		}
		if !hasContent(sp, false) {
			problems = append(problems, fmt.Sprintf("empty required section %q", req))
		}
	}
	return problems
}

func headingLevel(line string) int {
	n := 0
	for n < len(line) && line[n] == '#' {
		n++
	}
	if n == 0 || n > 6 || n >= len(line) || line[n] != ' ' {
		return 0
	}
	return n
}

func replaceSectionBody(body, heading, content string) string {
	norm := strings.ReplaceAll(body, "\r\n", "\n")
	lines := strings.Split(norm, "\n")
	start := -1
	end := len(lines)
	for i, line := range lines {
		if strings.TrimSpace(line) == heading {
			start = i
			for j := i + 1; j < len(lines); j++ {
				if lvl := headingLevel(strings.TrimSpace(lines[j])); lvl > 0 && lvl <= 2 {
					end = j
					break
				}
			}
			break
		}
	}
	contentLines := strings.Split(strings.TrimSpace(content), "\n")
	if start < 0 {
		out := strings.TrimRight(norm, "\n")
		if out != "" {
			out += "\n\n"
		}
		return out + heading + "\n" + strings.Join(contentLines, "\n") + "\n"
	}
	var next []string
	next = append(next, lines[:start+1]...)
	next = append(next, contentLines...)
	if end < len(lines) {
		next = append(next, "")
		next = append(next, lines[end:]...)
	}
	return strings.TrimRight(strings.Join(next, "\n"), "\n") + "\n"
}

// TransitionReported updates a PDI document to status reported and records summary.
func TransitionReported(docText, summary string) (string, error) {
	p, err := ParseDoc(docText)
	if err != nil {
		return "", err
	}
	if p.Status == StatusPromoted || p.Status == StatusClosed {
		return "", fmt.Errorf("PDI %s is in terminal status %q and cannot be reported", p.ID, p.Status)
	}
	p.Status = StatusReported
	if strings.TrimSpace(summary) == "" {
		summary = "reported — see " + ReportFile
	}
	body := replaceSectionBody(p.Body, "## Evidence summary", summary)
	return formatFrontmatter(*p) + "\n" + strings.TrimLeft(body, "\n"), nil
}

// TransitionPromoted updates a reported PDI document to status promoted linking issueID.
func TransitionPromoted(docText, issueID, reportRel string) (string, error) {
	p, err := ParseDoc(docText)
	if err != nil {
		return "", err
	}
	if p.Status != StatusReported {
		return "", fmt.Errorf("PDI %s must be in status %q to promote (got %q)", p.ID, StatusReported, p.Status)
	}
	if !issueIDRe.MatchString(issueID) {
		return "", fmt.Errorf("invalid issue id %q (expected [fdc]NNNN)", issueID)
	}
	p.Status = StatusPromoted
	p.PromotedIssue = issueID
	outcome := fmt.Sprintf("promoted to %s (%s)", issueID, reportRel)
	body := replaceSectionBody(p.Body, "## Outcome", outcome)
	return formatFrontmatter(*p) + "\n" + strings.TrimLeft(body, "\n"), nil
}

// TransitionClosed updates an open or reported PDI document to status closed with reason.
func TransitionClosed(docText, reason string) (string, error) {
	p, err := ParseDoc(docText)
	if err != nil {
		return "", err
	}
	if p.Status == StatusPromoted || p.Status == StatusClosed {
		return "", fmt.Errorf("PDI %s is in terminal status %q and cannot be closed", p.ID, p.Status)
	}
	if strings.ContainsAny(reason, "\r\n") {
		return "", fmt.Errorf("close reason must be a single line")
	}
	trimmed := strings.TrimSpace(reason)
	if trimmed == "" {
		return "", fmt.Errorf("close reason must not be empty")
	}
	p.Status = StatusClosed
	p.CloseReason = trimmed
	body := replaceSectionBody(p.Body, "## Outcome", "closed — "+trimmed)
	return formatFrontmatter(*p) + "\n" + strings.TrimLeft(body, "\n"), nil
}

// ValidateDiff returns problems for any changed path outside pdiDir or unsafe/config path.
func ValidateDiff(paths []string, pdiDir string) []string {
	dir := strings.TrimSuffix(strings.ReplaceAll(pdiDir, "\\", "/"), "/")
	var problems []string
	seen := make(map[string]bool)
	for _, raw := range paths {
		if raw == "" {
			problems = append(problems, "empty path in diff")
			continue
		}
		if seen[raw] {
			continue
		}
		seen[raw] = true
		if strings.Contains(raw, "\\") {
			problems = append(problems, fmt.Sprintf("%s contains backslash (forbidden)", raw))
			continue
		}
		if strings.HasPrefix(raw, "/") {
			problems = append(problems, fmt.Sprintf("%s is absolute (forbidden)", raw))
			continue
		}
		badComp := false
		for _, seg := range strings.Split(raw, "/") {
			if seg == "" || seg == "." || seg == ".." {
				badComp = true
				break
			}
		}
		if badComp {
			problems = append(problems, fmt.Sprintf("%s contains invalid path component", raw))
			continue
		}
		base := path.Base(raw)
		if forbiddenConfigFiles[base] {
			problems = append(problems, fmt.Sprintf("%s is a protected config file outside %s/", raw, dir))
			continue
		}
		if !strings.HasPrefix(raw, dir+"/") {
			problems = append(problems, fmt.Sprintf("%s is outside %s/", raw, dir))
		}
	}
	sort.Strings(problems)
	return problems
}

// FormatList formats entries sorted by ID as TSV lines.
func FormatList(entries []Entry) string {
	sorted := slices.Clone(entries)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].ID < sorted[j].ID
	})
	var b strings.Builder
	for _, e := range sorted {
		if e.DocData.PromotedIssue != "" {
			fmt.Fprintf(&b, "%s\t%s\t%s\t%s\t%s\n", e.ID, e.DocData.Status, e.Project, e.DocData.Title, e.DocData.PromotedIssue)
		} else {
			fmt.Fprintf(&b, "%s\t%s\t%s\t%s\n", e.ID, e.DocData.Status, e.Project, e.DocData.Title)
		}
	}
	return b.String()
}

// PromoteDesc returns the issue description linking back to the PDI and its report.
func PromoteDesc(title, id, reportRel string) string {
	return fmt.Sprintf("%s (from %s: %s)", title, id, reportRel)
}
