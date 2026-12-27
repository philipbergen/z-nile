package trackerstate

import (
	"fmt"
	"regexp"
	"strings"

	"znile/internal/approvalrules"
	"znile/internal/projects"
)

var approveRuleSubjRe = regexp.MustCompile(`^tracker: approve-rule ([a-z][a-z0-9-]{0,39}) (approve|reject|revoke)$`)

// VetApprovalRulesCommit verifies whether sha is a valid single-file human approval-rules.toml commit against its single parent.
func VetApprovalRulesCommit(git Git, sha string, regAtParent func(ref string) (projects.Registry, bool)) (bool, string) {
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
	m := approveRuleSubjRe.FindStringSubmatch(subj)
	if m == nil {
		return false, fmt.Sprintf("unsupported approval-rules commit subject %q", subj)
	}
	ruleID, action := m[1], m[2]
	wantStatus := approvalrules.StatusApproved
	switch action {
	case "reject":
		wantStatus = approvalrules.StatusRejected
	case "revoke":
		wantStatus = approvalrules.StatusRevoked
	}

	reg, ok := regAtParent(parent)
	if !ok {
		return false, "registry at parent could not be read"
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
		return false, fmt.Sprintf("approval-rules commit must touch exactly 1 file, got %d", len(entries))
	}
	e := entries[0]
	if e.Status != "A" && e.Status != "M" {
		return false, fmt.Sprintf("%s must be added or modified (got status %s)", e.Path, e.Status)
	}
	if e.NewMode != "100644" {
		return false, fmt.Sprintf("%s must have mode 100644 (got %s)", e.Path, e.NewMode)
	}
	allowedPath := false
	for _, root := range reg.Roots() {
		if e.Path == root+"/"+approvalrules.FileName {
			allowedPath = true
			break
		}
	}
	if !allowedPath {
		return false, fmt.Sprintf("%s is not a registered project root's %s", e.Path, approvalrules.FileName)
	}
	blob, ok := git("cat-file", "blob", e.NewBlob)
	if !ok {
		return false, fmt.Sprintf("could not read blob for %s", e.Path)
	}
	if strings.Contains(blob, "\r") {
		return false, fmt.Sprintf("%s contains carriage return", e.Path)
	}
	newRF, err := approvalrules.Parse(blob)
	if err != nil {
		return false, fmt.Sprintf("%s does not validate: %v", e.Path, err)
	}
	oldRF := approvalrules.RulesFile{Version: approvalrules.SchemaVersion}
	if e.Status == "M" {
		oldBlob, ok := git("cat-file", "blob", e.OldBlob)
		if !ok {
			return false, fmt.Sprintf("could not read parent blob for %s", e.Path)
		}
		if strings.Contains(oldBlob, "\r") {
			return false, fmt.Sprintf("parent %s contains carriage return", e.Path)
		}
		oldRF, err = approvalrules.Parse(oldBlob)
		if err != nil {
			return false, fmt.Sprintf("parent %s does not validate: %v", e.Path, err)
		}
	}
	if err := approvalrules.ValidateSingleRuleDelta(oldRF, newRF, ruleID, wantStatus); err != nil {
		return false, err.Error()
	}
	return true, ""
}
