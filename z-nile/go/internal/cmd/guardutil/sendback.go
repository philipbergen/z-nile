package guardutil

import "znile/internal/trackerfmt"

// ReworkFile is the canonical filename for owner rework records.
const ReworkFile = trackerfmt.ReworkFile

// ReworkStages lists the valid stages for a rework.md entry.
var ReworkStages = trackerfmt.ReworkStages

// ReworkEntry represents one numbered entry parsed from rework.md.
type ReworkEntry = trackerfmt.ReworkEntry

// NewReworkEntry carries the fields for appending a new entry to rework.md.
type NewReworkEntry = trackerfmt.NewReworkEntry

// ParseReworkISO parses a YYYY-MM-DDTHH:MM:SSZ timestamp into its calendar parts.
func ParseReworkISO(iso string) (y, mo, d, h, mi, sec int, ok bool) {
	return trackerfmt.ParseReworkISO(iso)
}

// ParseRework validates and parses a rework.md file strictly according to sendback.luau.
func ParseRework(text string) ([]ReworkEntry, error) {
	return trackerfmt.ParseRework(text)
}

// RenderRework serializes entries into the canonical rework.md format.
func RenderRework(entries []ReworkEntry) string {
	return trackerfmt.RenderRework(entries)
}

// AppendRework validates item and appends it to existing rework.md text, returning the rendered file and new W number.
func AppendRework(existing string, item NewReworkEntry) (string, int, error) {
	return trackerfmt.AppendRework(existing, item)
}
