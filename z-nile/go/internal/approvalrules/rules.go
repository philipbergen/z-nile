// Package approvalrules parses, validates, classifies, and proposes risk-tiered approval rules.
package approvalrules

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"znile/internal/tomlx"
)

// Schema, status, source, tier, and proposal constants for approval-rules.toml.
const (
	FileName            = "approval-rules.toml"
	SchemaVersion       = 1
	StatusProposed      = "proposed"
	StatusApproved      = "approved"
	StatusRejected      = "rejected"
	StatusRevoked       = "revoked"
	SourceManual        = "manual"
	SourceHistory       = "history"
	TierHighRisk        = "high-risk"
	TierLowRisk         = "low-risk"
	DefaultMinApprovals = 5
)

var (
	ruleIDRe  = regexp.MustCompile(`^[a-z][a-z0-9-]{0,39}$`)
	issueIDRe = regexp.MustCompile(`^[fdc][0-9]{4}$`)

	validStatuses      = []string{StatusProposed, StatusApproved, StatusRejected, StatusRevoked}
	validSources       = []string{SourceManual, SourceHistory}
	validTypes         = []string{"feature", "defect", "chore"}
	validRisks         = []string{"easy", "normal"}
	validApprovalModes = []string{"auto", "post-code", "pre-code", "both"}

	allowedTopKeys = map[string]bool{
		"version": true,
		"rule":    true,
	}
	allowedRuleKeys = map[string]bool{
		"id":             true,
		"status":         true,
		"summary":        true,
		"type":           true,
		"risk":           true,
		"tributary":      true,
		"approval_mode":  true,
		"max_size":       true,
		"path_prefixes":  true,
		"source":         true,
		"evidence_count": true,
		"evidence_ids":   true,
		"approved_by":    true,
		"approved_at":    true,
		"decided_by":     true,
		"decided_at":     true,
	}
)

// Rule is one entry in approval-rules.toml describing a low-risk approval predicate and its lifecycle metadata.
type Rule struct {
	ID            string
	Status        string
	Summary       string
	Source        string
	ApprovedBy    string
	ApprovedAt    string
	DecidedBy     string
	DecidedAt     string
	Types         []string
	Risks         []string
	Tributaries   []string
	ApprovalModes []string
	PathPrefixes  []string
	EvidenceIDs   []string
	MaxSize       int
	EvidenceCount int
}

// RulesFile is the parsed contents of a project root's approval-rules.toml.
type RulesFile struct {
	Version int
	Rules   []Rule
}

// ValidRuleID reports whether id matches the allowed rule ID grammar.
func ValidRuleID(id string) bool {
	return ruleIDRe.MatchString(id)
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] > 0x7e {
			return false
		}
	}
	return true
}

func isValidHumanActor(actor string) bool {
	rest, ok := strings.CutPrefix(actor, "human:")
	return ok && strings.TrimSpace(rest) != ""
}

func isValidRFC3339(ts string) bool {
	if ts == "" {
		return false
	}
	_, err := time.Parse(time.RFC3339, ts)
	return err == nil
}

func hasPredicate(r Rule) bool {
	return len(r.Types) > 0 ||
		len(r.Risks) > 0 ||
		len(r.Tributaries) > 0 ||
		len(r.ApprovalModes) > 0 ||
		r.MaxSize > 0 ||
		len(r.PathPrefixes) > 0
}

// ValidateRule checks a single rule's schema, predicates, and status metadata, failing closed on any ambiguity.
func ValidateRule(r Rule) error {
	if !ValidRuleID(r.ID) {
		return fmt.Errorf("%s: invalid rule id %q (must match ^[a-z][a-z0-9-]{0,39}$)", FileName, r.ID)
	}
	if !slices.Contains(validStatuses, r.Status) {
		return fmt.Errorf("%s: rule %s has invalid status %q", FileName, r.ID, r.Status)
	}
	src := r.Source
	if src == "" {
		src = SourceManual
	}
	if !slices.Contains(validSources, src) {
		return fmt.Errorf("%s: rule %s has invalid source %q", FileName, r.ID, r.Source)
	}
	for _, typ := range r.Types {
		if !slices.Contains(validTypes, typ) {
			return fmt.Errorf("%s: rule %s has invalid type %q", FileName, r.ID, typ)
		}
	}
	for _, risk := range r.Risks {
		if !slices.Contains(validRisks, risk) {
			return fmt.Errorf("%s: rule %s has disallowed risk %q (only easy and normal are allowed)", FileName, r.ID, risk)
		}
	}
	for _, trib := range r.Tributaries {
		if trib == "" || strings.TrimSpace(trib) != trib || !isASCII(trib) {
			return fmt.Errorf("%s: rule %s has invalid tributary %q", FileName, r.ID, trib)
		}
	}
	for _, mode := range r.ApprovalModes {
		if !slices.Contains(validApprovalModes, mode) {
			return fmt.Errorf("%s: rule %s has invalid approval_mode %q", FileName, r.ID, mode)
		}
	}
	if r.MaxSize < 0 {
		return fmt.Errorf("%s: rule %s has negative max_size %d", FileName, r.ID, r.MaxSize)
	}
	for _, prefix := range r.PathPrefixes {
		if !validPathPrefix(prefix) {
			return fmt.Errorf("%s: rule %s has invalid path_prefix %q", FileName, r.ID, prefix)
		}
	}
	if !hasPredicate(r) {
		return fmt.Errorf("%s: rule %s has no predicates (catch-all rules are refused)", FileName, r.ID)
	}
	if r.EvidenceCount < 0 {
		return fmt.Errorf("%s: rule %s has negative evidence_count %d", FileName, r.ID, r.EvidenceCount)
	}
	for _, eid := range r.EvidenceIDs {
		if !issueIDRe.MatchString(eid) {
			return fmt.Errorf("%s: rule %s has invalid evidence id %q", FileName, r.ID, eid)
		}
	}
	switch r.Status {
	case StatusApproved:
		if !isValidHumanActor(r.ApprovedBy) {
			return fmt.Errorf("%s: rule %s is %s without human: approved_by (%q)", FileName, r.ID, StatusApproved, r.ApprovedBy)
		}
		if !isValidRFC3339(r.ApprovedAt) {
			return fmt.Errorf("%s: rule %s is %s without valid RFC3339 approved_at (%q)", FileName, r.ID, StatusApproved, r.ApprovedAt)
		}
	case StatusRejected, StatusRevoked:
		if !isValidHumanActor(r.DecidedBy) {
			return fmt.Errorf("%s: rule %s is %s without human: decided_by (%q)", FileName, r.ID, r.Status, r.DecidedBy)
		}
		if !isValidRFC3339(r.DecidedAt) {
			return fmt.Errorf("%s: rule %s is %s without valid RFC3339 decided_at (%q)", FileName, r.ID, r.Status, r.DecidedAt)
		}
	}
	return nil
}

func getStringField(tbl map[string]any, key, ctx string) (string, error) {
	v, ok := tbl[key]
	if !ok {
		return "", nil
	}
	s, ok := v.(string)
	if !ok {
		return "", fmt.Errorf("%s: %s.%s must be a string", FileName, ctx, key)
	}
	return s, nil
}

func getIntField(tbl map[string]any, key, ctx string) (int, bool, error) {
	v, ok := tbl[key]
	if !ok {
		return 0, false, nil
	}
	n, ok := v.(int64)
	if !ok {
		return 0, true, fmt.Errorf("%s: %s.%s must be an integer", FileName, ctx, key)
	}
	return int(n), true, nil
}

func getStringSliceField(tbl map[string]any, key, ctx string) ([]string, bool, error) {
	v, ok := tbl[key]
	if !ok {
		return nil, false, nil
	}
	raw, ok := v.([]any)
	if !ok {
		return nil, true, fmt.Errorf("%s: %s.%s must be an array of strings", FileName, ctx, key)
	}
	if len(raw) == 0 {
		return nil, true, fmt.Errorf("%s: %s.%s must not be empty when set", FileName, ctx, key)
	}
	out := make([]string, 0, len(raw))
	for i, elem := range raw {
		s, ok := elem.(string)
		if !ok {
			return nil, true, fmt.Errorf("%s: %s.%s[%d] must be a string", FileName, ctx, key, i)
		}
		out = append(out, s)
	}
	return out, true, nil
}

// Parse decodes and validates an approval-rules.toml document.
func Parse(text string) (RulesFile, error) {
	if strings.Contains(text, "\r") {
		return RulesFile{}, fmt.Errorf("%s: carriage returns are not allowed", FileName)
	}
	doc, err := tomlx.Parse(text)
	if err != nil {
		return RulesFile{}, fmt.Errorf("%s: %w", FileName, err)
	}
	for key := range doc {
		if !allowedTopKeys[key] {
			return RulesFile{}, fmt.Errorf("%s: unknown top-level key %q", FileName, key)
		}
	}
	verRaw, hasVer := doc["version"]
	if !hasVer {
		return RulesFile{}, fmt.Errorf("%s: missing version (must be %d)", FileName, SchemaVersion)
	}
	ver, ok := verRaw.(int64)
	if !ok || ver != SchemaVersion {
		return RulesFile{}, fmt.Errorf("%s: unsupported version %v (must be %d)", FileName, verRaw, SchemaVersion)
	}
	rf := RulesFile{Version: SchemaVersion}
	rawRules, hasRules := doc["rule"]
	if !hasRules {
		return rf, nil
	}
	arr, ok := rawRules.([]any)
	if !ok {
		return RulesFile{}, fmt.Errorf("%s: rule must be an array of tables ([[rule]])", FileName)
	}
	seen := make(map[string]bool, len(arr))
	for i, elem := range arr {
		ctx := fmt.Sprintf("rule[%d]", i)
		tbl, ok := elem.(map[string]any)
		if !ok {
			return RulesFile{}, fmt.Errorf("%s: %s must be a table", FileName, ctx)
		}
		for k := range tbl {
			if !allowedRuleKeys[k] {
				return RulesFile{}, fmt.Errorf("%s: %s has unknown key %q", FileName, ctx, k)
			}
		}
		var r Rule
		if r.ID, err = getStringField(tbl, "id", ctx); err != nil {
			return RulesFile{}, err
		}
		if r.Status, err = getStringField(tbl, "status", ctx); err != nil {
			return RulesFile{}, err
		}
		if r.Summary, err = getStringField(tbl, "summary", ctx); err != nil {
			return RulesFile{}, err
		}
		if r.Source, err = getStringField(tbl, "source", ctx); err != nil {
			return RulesFile{}, err
		}
		if r.Source == "" {
			r.Source = SourceManual
		}
		if r.ApprovedBy, err = getStringField(tbl, "approved_by", ctx); err != nil {
			return RulesFile{}, err
		}
		if r.ApprovedAt, err = getStringField(tbl, "approved_at", ctx); err != nil {
			return RulesFile{}, err
		}
		if r.DecidedBy, err = getStringField(tbl, "decided_by", ctx); err != nil {
			return RulesFile{}, err
		}
		if r.DecidedAt, err = getStringField(tbl, "decided_at", ctx); err != nil {
			return RulesFile{}, err
		}
		if r.Types, _, err = getStringSliceField(tbl, "type", ctx); err != nil {
			return RulesFile{}, err
		}
		if r.Risks, _, err = getStringSliceField(tbl, "risk", ctx); err != nil {
			return RulesFile{}, err
		}
		if r.Tributaries, _, err = getStringSliceField(tbl, "tributary", ctx); err != nil {
			return RulesFile{}, err
		}
		if r.ApprovalModes, _, err = getStringSliceField(tbl, "approval_mode", ctx); err != nil {
			return RulesFile{}, err
		}
		if r.PathPrefixes, _, err = getStringSliceField(tbl, "path_prefixes", ctx); err != nil {
			return RulesFile{}, err
		}
		if rawEIDs, exists := tbl["evidence_ids"]; exists {
			if arrE, ok := rawEIDs.([]any); !ok {
				return RulesFile{}, fmt.Errorf("%s: %s.evidence_ids must be an array of strings", FileName, ctx)
			} else if len(arrE) > 0 {
				r.EvidenceIDs = make([]string, 0, len(arrE))
				for j, e := range arrE {
					s, ok := e.(string)
					if !ok {
						return RulesFile{}, fmt.Errorf("%s: %s.evidence_ids[%d] must be a string", FileName, ctx, j)
					}
					r.EvidenceIDs = append(r.EvidenceIDs, s)
				}
			}
		}
		if r.MaxSize, _, err = getIntField(tbl, "max_size", ctx); err != nil {
			return RulesFile{}, err
		}
		if r.EvidenceCount, _, err = getIntField(tbl, "evidence_count", ctx); err != nil {
			return RulesFile{}, err
		}
		if err := ValidateRule(r); err != nil {
			return RulesFile{}, err
		}
		if seen[r.ID] {
			return RulesFile{}, fmt.Errorf("%s: duplicate rule id %q", FileName, r.ID)
		}
		seen[r.ID] = true
		rf.Rules = append(rf.Rules, r)
	}
	return rf, nil
}

func formatStringSlice(items []string) string {
	quoted := make([]string, len(items))
	for i, s := range items {
		quoted[i] = strconv.Quote(s)
	}
	return "[" + strings.Join(quoted, ", ") + "]"
}

// RulesEqual compares two rules semantically, treating nil and empty slices as equal.
func RulesEqual(a, b Rule) bool {
	return a.ID == b.ID &&
		a.Status == b.Status &&
		a.Summary == b.Summary &&
		a.Source == b.Source &&
		a.ApprovedBy == b.ApprovedBy &&
		a.ApprovedAt == b.ApprovedAt &&
		a.DecidedBy == b.DecidedBy &&
		a.DecidedAt == b.DecidedAt &&
		a.MaxSize == b.MaxSize &&
		a.EvidenceCount == b.EvidenceCount &&
		slices.Equal(a.Types, b.Types) &&
		slices.Equal(a.Risks, b.Risks) &&
		slices.Equal(a.Tributaries, b.Tributaries) &&
		slices.Equal(a.ApprovalModes, b.ApprovalModes) &&
		slices.Equal(a.PathPrefixes, b.PathPrefixes) &&
		slices.Equal(a.EvidenceIDs, b.EvidenceIDs)
}

// ValidateSingleRuleDelta verifies that newRF only adds or updates ruleID to wantStatus without altering any other rule.
func ValidateSingleRuleDelta(oldRF, newRF RulesFile, ruleID, wantStatus string) error {
	oldByID := make(map[string]Rule, len(oldRF.Rules))
	for _, r := range oldRF.Rules {
		oldByID[r.ID] = r
	}
	newByID := make(map[string]Rule, len(newRF.Rules))
	for _, r := range newRF.Rules {
		newByID[r.ID] = r
	}
	target, ok := newByID[ruleID]
	if !ok {
		return fmt.Errorf("%s: rule %s missing from updated rules", FileName, ruleID)
	}
	if target.Status != wantStatus {
		return fmt.Errorf("%s: rule %s has status %q, want %q", FileName, ruleID, target.Status, wantStatus)
	}
	for id, oldR := range oldByID {
		if id == ruleID {
			continue
		}
		newR, kept := newByID[id]
		if !kept {
			return fmt.Errorf("%s: unrelated rule %s was removed", FileName, id)
		}
		if !RulesEqual(oldR, newR) {
			return fmt.Errorf("%s: unrelated rule %s was modified", FileName, id)
		}
	}
	for id := range newByID {
		if id == ruleID {
			continue
		}
		if _, existed := oldByID[id]; !existed {
			return fmt.Errorf("%s: unrelated rule %s was added", FileName, id)
		}
	}
	return nil
}

func validPathPrefix(prefix string) bool {
	if prefix == "" || prefix == "." || !isASCII(prefix) {
		return false
	}
	if strings.HasPrefix(prefix, "/") || strings.HasPrefix(prefix, "./") {
		return false
	}
	if strings.Contains(prefix, "\\") || strings.Contains(prefix, "//") || strings.Contains(prefix, "..") {
		return false
	}
	trimmed := strings.TrimRight(prefix, "/")
	if trimmed == "" || trimmed == "." {
		return false
	}
	for _, seg := range strings.Split(trimmed, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

// Render validates and formats a RulesFile into canonical approval-rules.toml text.
func Render(rf RulesFile) (string, error) {
	ver := rf.Version
	if ver == 0 {
		ver = SchemaVersion
	}
	if ver != SchemaVersion {
		return "", fmt.Errorf("%s: unsupported version %d (must be %d)", FileName, ver, SchemaVersion)
	}
	seen := make(map[string]bool, len(rf.Rules))
	var b strings.Builder
	fmt.Fprintf(&b, "version = %d\n", ver)
	for _, r := range rf.Rules {
		if r.Source == "" {
			r.Source = SourceManual
		}
		if err := ValidateRule(r); err != nil {
			return "", err
		}
		if seen[r.ID] {
			return "", fmt.Errorf("%s: duplicate rule id %q", FileName, r.ID)
		}
		seen[r.ID] = true
		b.WriteString("\n[[rule]]\n")
		fmt.Fprintf(&b, "id = %s\n", strconv.Quote(r.ID))
		fmt.Fprintf(&b, "status = %s\n", strconv.Quote(r.Status))
		if r.Summary != "" {
			fmt.Fprintf(&b, "summary = %s\n", strconv.Quote(r.Summary))
		}
		if len(r.Types) > 0 {
			fmt.Fprintf(&b, "type = %s\n", formatStringSlice(r.Types))
		}
		if len(r.Risks) > 0 {
			fmt.Fprintf(&b, "risk = %s\n", formatStringSlice(r.Risks))
		}
		if len(r.Tributaries) > 0 {
			fmt.Fprintf(&b, "tributary = %s\n", formatStringSlice(r.Tributaries))
		}
		if len(r.ApprovalModes) > 0 {
			fmt.Fprintf(&b, "approval_mode = %s\n", formatStringSlice(r.ApprovalModes))
		}
		if r.MaxSize > 0 {
			fmt.Fprintf(&b, "max_size = %d\n", r.MaxSize)
		}
		if len(r.PathPrefixes) > 0 {
			fmt.Fprintf(&b, "path_prefixes = %s\n", formatStringSlice(r.PathPrefixes))
		}
		fmt.Fprintf(&b, "source = %s\n", strconv.Quote(r.Source))
		fmt.Fprintf(&b, "evidence_count = %d\n", r.EvidenceCount)
		if len(r.EvidenceIDs) > 0 {
			fmt.Fprintf(&b, "evidence_ids = %s\n", formatStringSlice(r.EvidenceIDs))
		}
		if r.ApprovedBy != "" {
			fmt.Fprintf(&b, "approved_by = %s\n", strconv.Quote(r.ApprovedBy))
		}
		if r.ApprovedAt != "" {
			fmt.Fprintf(&b, "approved_at = %s\n", strconv.Quote(r.ApprovedAt))
		}
		if r.DecidedBy != "" {
			fmt.Fprintf(&b, "decided_by = %s\n", strconv.Quote(r.DecidedBy))
		}
		if r.DecidedAt != "" {
			fmt.Fprintf(&b, "decided_at = %s\n", strconv.Quote(r.DecidedAt))
		}
	}
	return b.String(), nil
}
