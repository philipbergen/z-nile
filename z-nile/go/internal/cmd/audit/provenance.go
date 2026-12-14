// Package audit implements the native Go handler for `./zn audit` and its provenance and rework checks.
package audit

import (
	"fmt"
	"regexp"
	"strings"

	"znile/internal/cmd/guardutil"
)

// ProvenanceEvents lists the allowed event names in a provenance.md table.
var ProvenanceEvents = guardutil.ProvenanceEvents

// ProvenanceRow holds one parsed four-cell row of a provenance.md record.
type ProvenanceRow = guardutil.ProvenanceRow

var (
	provHeaderRe   = regexp.MustCompile(`^# Provenance: (\S+)$`)
	provFolderIDRe = regexp.MustCompile(`/([fdcR]\d{4})/provenance\.md$`)
)

// IsValidProvenanceActor reports whether value matches the stored provenance actor grammar.
func IsValidProvenanceActor(value string) bool {
	return guardutil.IsValidProvenanceActor(value)
}

// ParseProvenance validates and parses a provenance.md file strictly according to provenance.luau.
func ParseProvenance(text string) ([]ProvenanceRow, error) {
	return guardutil.ParseProvenance(text)
}

// ProvenanceProblems returns the audit problem messages for the provenance.md file at path.
func ProvenanceProblems(path, text string) []string {
	if _, err := guardutil.ParseProvenance(text); err != nil {
		return []string{fmt.Sprintf("%s: %s", path, err.Error())}
	}
	fm := provFolderIDRe.FindStringSubmatch(path)
	if fm == nil {
		return nil
	}
	folderID := fm[1]
	firstLine := text
	if nl := strings.IndexByte(text, '\n'); nl >= 0 {
		firstLine = text[:nl]
	}
	hm := provHeaderRe.FindStringSubmatch(firstLine)
	header := ""
	if hm != nil {
		header = hm[1]
	}
	if header != folderID {
		return []string{fmt.Sprintf("%s: the header names %s, not %s", path, header, folderID)}
	}
	return nil
}
