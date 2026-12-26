package livefacts

import "znile/internal/trackerfmt"

const (
	// TextCap is the clip, in bytes, of the facts' short texts.
	TextCap = trackerfmt.TextCap
	// HardCap is the most characters of one section the approval facts carry, far above the largest real section; a cut says so in place.
	HardCap = trackerfmt.HardCap
)

// DesignPart is one part of a document's Design section: the text under one `###` heading.
type DesignPart = trackerfmt.DesignPart

// FencedHeading is a section the contract reads short, because it ends at a heading inside a code block: Lines are outside the contract.
type FencedHeading = trackerfmt.FencedHeading

// ExtractedSections is a document's five displayed sections, whole, without the template comments (Comments counts those dropped).
type ExtractedSections = trackerfmt.ExtractedSections

// ClipAt cuts text at capBytes bytes, never inside a UTF-8 character, and ends a cut text with "...".
func ClipAt(text string, capBytes int) string {
	return trackerfmt.ClipAt(text, capBytes)
}

// CapAt cuts text over capRunes characters on a character boundary and says so in place; the notice is inside the cap.
func CapAt(text string, capRunes int) string {
	return trackerfmt.CapAt(text, capRunes)
}

func hardClip(text string) string {
	return trackerfmt.CapAt(text, HardCap)
}

// ThemeOf returns the theme a ticket is shown under: its raft's tributary when the raft names one, else its own.
func ThemeOf(raft, own string) string {
	if raft != "" {
		return raft
	}
	return own
}

// TemplateComments returns the comments of the issue and raft templates that hold no {{PLACEHOLDER}}, white space folded.
func TemplateComments(texts []string) map[string]bool {
	return trackerfmt.TemplateComments(texts)
}

// DropTemplates returns text without its template comments and how many were dropped; code is left as it is.
func DropTemplates(text string, templates map[string]bool) (string, int) {
	return trackerfmt.DropTemplates(text, templates)
}

// DesignParts splits the body of a Design section on `###` headings outside code.
func DesignParts(body string) []DesignPart {
	return trackerfmt.DesignParts(body)
}

// FencedEnds finds the contract sections that end at a `## ` line inside a code block.
func FencedEnds(doc string) []FencedHeading {
	return trackerfmt.FencedEnds(doc)
}

// Sections reads a document's five displayed sections by the contract's own section rule, dropping and counting template comments.
func Sections(doc string, templates map[string]bool) ExtractedSections {
	return trackerfmt.Sections(doc, templates)
}
