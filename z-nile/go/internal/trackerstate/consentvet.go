package trackerstate

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"znile/internal/projects"
	"znile/internal/trackerfmt"
)

var modelConsentSubjRe = regexp.MustCompile(`^tracker: model-consent (claude|grok|agent|kimi|agy)$`)

// VetModelConsentCommit verifies whether sha is a valid single-file append-only model-consent.md commit against its single parent.
func VetModelConsentCommit(git Git, sha string, regAtParent func(ref string) (projects.Registry, bool)) (bool, string) {
	parOut, ok := git("rev-list", "--parents", "-n", "1", sha)
	if !ok {
		return false, "could not read parents"
	}
	parts := shaWord.FindAllString(parOut, -1)
	if len(parts) != 2 {
		return false, "not a single-parent commit"
	}
	parent := parts[1]

	subj, ok := git("log", "-1", "--format=%s", sha)
	if !ok {
		return false, "could not read commit subject"
	}
	m := modelConsentSubjRe.FindStringSubmatch(subj)
	if m == nil {
		return false, fmt.Sprintf("unsupported model-consent commit subject %q", subj)
	}
	cliName := m[1]

	reg, ok := regAtParent(parent)
	if !ok {
		return false, "registry at parent could not be read"
	}
	if !slices.Contains(reg.Roots(), ".trackers/z-nile") {
		return false, "registry at parent does not include .trackers/z-nile"
	}

	rawDiff, ok := git("diff-tree", "-r", "--raw", "--no-renames", "--no-abbrev", parent, sha)
	if !ok {
		return false, "could not read commit diff"
	}
	entries, err := ParseRaw(rawDiff)
	if err != nil {
		return false, err.Error()
	}
	if len(entries) != 1 {
		return false, fmt.Sprintf("model-consent commit must touch exactly 1 file, got %d", len(entries))
	}
	e := entries[0]
	if e.Path != trackerfmt.ConsentFile {
		return false, fmt.Sprintf("model-consent commit must touch %s (got %s)", trackerfmt.ConsentFile, e.Path)
	}
	if e.Status != "A" && e.Status != "M" {
		return false, fmt.Sprintf("%s must be added or modified (got status %s)", e.Path, e.Status)
	}
	if e.NewMode != "100644" {
		return false, fmt.Sprintf("%s must have mode 100644 (got %s)", e.Path, e.NewMode)
	}
	newBlob, ok := git("cat-file", "blob", e.NewBlob)
	if !ok {
		return false, fmt.Sprintf("could not read blob for %s", e.Path)
	}
	if strings.Contains(newBlob, "\r") {
		return false, fmt.Sprintf("%s contains carriage return", e.Path)
	}
	oldBlob := ""
	hasOld := e.Status == "M"
	if hasOld {
		oldBlob, ok = git("cat-file", "blob", e.OldBlob)
		if !ok {
			return false, fmt.Sprintf("could not read parent blob for %s", e.Path)
		}
		if strings.Contains(oldBlob, "\r") {
			return false, fmt.Sprintf("parent %s contains carriage return", e.Path)
		}
	}
	if err := trackerfmt.ValidateConsentEdit(oldBlob, hasOld, newBlob, e.Path, cliName); err != nil {
		return false, err.Error()
	}
	return true, ""
}
