package statebus

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strings"
)

var (
	itemIDRe    = regexp.MustCompile(`^[fdcR][0-9]{4}$`)
	stampRe     = regexp.MustCompile(`^[a-z]+-[a-z]+-[a-z]+-[a-z]+$`)
	hostSlugRe  = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
	writerKeyRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
)

// ValidItemID reports whether id matches a tracker item ID ([fdcR]NNNN).
func ValidItemID(id string) bool {
	return itemIDRe.MatchString(id)
}

// ValidHostSlug reports whether host matches the allowed lowercase host slug grammar.
func ValidHostSlug(host string) bool {
	return hostSlugRe.MatchString(host) && !strings.Contains(host, "..")
}

// SanitizeHostSlug converts an arbitrary host string into a valid lowercase host slug.
func SanitizeHostSlug(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	var b strings.Builder
	for i := 0; i < len(s) && b.Len() < 64; i++ {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '.' || c == '_' || c == '-' {
			b.WriteByte(c)
		} else {
			b.WriteByte('-')
		}
	}
	out := strings.Trim(b.String(), "._-")
	for strings.Contains(out, "..") {
		out = strings.ReplaceAll(out, "..", ".")
	}
	if out == "" || !ValidHostSlug(out) {
		return "local"
	}
	return out
}

// ValidHexOID reports whether oid is a 40- or 64-character hexadecimal git object ID.
func ValidHexOID(oid string) bool {
	if len(oid) != 40 && len(oid) != 64 {
		return false
	}
	for i := 0; i < len(oid); i++ {
		c := oid[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

// ValidStatusState reports whether state is an allowed operational status overlay state.
func ValidStatusState(state string) bool {
	return state == "new" || state == "preparing" || state == "prepared"
}

// ValidStamp reports whether stamp is a well-formed 4-part stamp matching state.
func ValidStamp(state, stamp string) bool {
	return ValidStatusState(state) && stampRe.MatchString(stamp) && strings.HasPrefix(stamp, state+"-")
}

// CanonicalWriterKey normalizes a spend writer key by stripping at most one trailing .tsv suffix and validating its stem.
func CanonicalWriterKey(raw string) (string, error) {
	key := strings.TrimSpace(raw)
	key = strings.TrimSuffix(key, ".tsv")
	if key == "" {
		return "", fmt.Errorf("spend writer key is empty")
	}
	if strings.HasSuffix(strings.ToLower(key), ".tsv") {
		return "", fmt.Errorf("spend writer key %q must not end in .tsv", raw)
	}
	if strings.Contains(key, "..") || !writerKeyRe.MatchString(key) {
		return "", fmt.Errorf("invalid spend writer key %q", raw)
	}
	return key, nil
}

// ParseStatusRecord decodes and validates one items/<ID>.json status record.
func ParseStatusRecord(id string, raw []byte) (StatusRecord, error) {
	if !ValidItemID(id) {
		return StatusRecord{}, fmt.Errorf("status record has invalid item id %q", id)
	}
	var rec StatusRecord
	if err := json.Unmarshal(raw, &rec); err != nil {
		return StatusRecord{}, fmt.Errorf("items/%s.json: invalid JSON: %w", id, err)
	}
	if err := validateStatusRecord(id, rec); err != nil {
		return StatusRecord{}, err
	}
	return rec, nil
}

func validateStatusRecord(expectedID string, rec StatusRecord) error {
	path := fmt.Sprintf("items/%s.json", expectedID)
	if rec.Version != 1 {
		return fmt.Errorf("%s: unsupported version %d (expected 1)", path, rec.Version)
	}
	if rec.ID != expectedID || !ValidItemID(rec.ID) {
		return fmt.Errorf("%s: id %q does not match path %q", path, rec.ID, expectedID)
	}
	if !ValidStatusState(rec.State) {
		return fmt.Errorf("%s: invalid state %q (expected new, preparing, or prepared)", path, rec.State)
	}
	if !ValidStamp(rec.State, rec.Stamp) {
		return fmt.Errorf("%s: invalid stamp %q for state %q", path, rec.Stamp, rec.State)
	}
	if !ValidHexOID(rec.BaseDocBlob) {
		return fmt.Errorf("%s: invalid base_doc_blob %q", path, rec.BaseDocBlob)
	}
	if math.IsNaN(rec.UpdatedAt) || math.IsInf(rec.UpdatedAt, 0) || rec.UpdatedAt < 0 {
		return fmt.Errorf("%s: invalid updated_at %v", path, rec.UpdatedAt)
	}
	return nil
}

// EncodeStatusRecord validates and encodes a StatusRecord as newline-terminated JSON.
func EncodeStatusRecord(r StatusRecord) ([]byte, error) {
	if r.Version == 0 {
		r.Version = 1
	}
	if err := validateStatusRecord(r.ID, r); err != nil {
		return nil, err
	}
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// ParseHostClaims decodes and validates one hosts/<host>.json claims record.
func ParseHostClaims(host string, raw []byte) (HostClaims, error) {
	if !ValidHostSlug(host) {
		return HostClaims{}, fmt.Errorf("claims record has invalid host slug %q", host)
	}
	var c HostClaims
	if err := json.Unmarshal(raw, &c); err != nil {
		return HostClaims{}, fmt.Errorf("hosts/%s.json: invalid JSON: %w", host, err)
	}
	if err := validateHostClaims(host, c); err != nil {
		return HostClaims{}, err
	}
	if c.Claims == nil {
		c.Claims = []ClaimEntry{}
	}
	return c, nil
}

func validateHostClaims(expectedHost string, c HostClaims) error {
	path := fmt.Sprintf("hosts/%s.json", expectedHost)
	if c.Version != 1 {
		return fmt.Errorf("%s: unsupported version %d (expected 1)", path, c.Version)
	}
	if c.Host != expectedHost || !ValidHostSlug(c.Host) {
		return fmt.Errorf("%s: host %q does not match path %q", path, c.Host, expectedHost)
	}
	if math.IsNaN(c.UpdatedAt) || math.IsInf(c.UpdatedAt, 0) || c.UpdatedAt < 0 {
		return fmt.Errorf("%s: invalid updated_at %v", path, c.UpdatedAt)
	}
	return nil
}

// EncodeHostClaims validates and encodes a HostClaims record as newline-terminated JSON.
func EncodeHostClaims(c HostClaims) ([]byte, error) {
	if c.Version == 0 {
		c.Version = 1
	}
	if c.Claims == nil {
		c.Claims = []ClaimEntry{}
	}
	if err := validateHostClaims(c.Host, c); err != nil {
		return nil, err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// ParseHostHeartbeats decodes and validates one hosts/<host>.json heartbeats record.
func ParseHostHeartbeats(host string, raw []byte) (HostHeartbeats, error) {
	if !ValidHostSlug(host) {
		return HostHeartbeats{}, fmt.Errorf("heartbeats record has invalid host slug %q", host)
	}
	var h HostHeartbeats
	if err := json.Unmarshal(raw, &h); err != nil {
		return HostHeartbeats{}, fmt.Errorf("hosts/%s.json: invalid JSON: %w", host, err)
	}
	if err := validateHostHeartbeats(host, h); err != nil {
		return HostHeartbeats{}, err
	}
	if h.Workers == nil {
		h.Workers = []WorkerEntry{}
	}
	return h, nil
}

func validateHostHeartbeats(expectedHost string, h HostHeartbeats) error {
	path := fmt.Sprintf("hosts/%s.json", expectedHost)
	if h.Version != 1 {
		return fmt.Errorf("%s: unsupported version %d (expected 1)", path, h.Version)
	}
	if h.Host != expectedHost || !ValidHostSlug(h.Host) {
		return fmt.Errorf("%s: host %q does not match path %q", path, h.Host, expectedHost)
	}
	if math.IsNaN(h.UpdatedAt) || math.IsInf(h.UpdatedAt, 0) || h.UpdatedAt < 0 {
		return fmt.Errorf("%s: invalid updated_at %v", path, h.UpdatedAt)
	}
	return nil
}

// EncodeHostHeartbeats validates and encodes a HostHeartbeats record as newline-terminated JSON.
func EncodeHostHeartbeats(h HostHeartbeats) ([]byte, error) {
	if h.Version == 0 {
		h.Version = 1
	}
	if h.Workers == nil {
		h.Workers = []WorkerEntry{}
	}
	for i := range h.Workers {
		if h.Workers[i].Can == nil {
			h.Workers[i].Can = []string{}
		}
	}
	if err := validateHostHeartbeats(h.Host, h); err != nil {
		return nil, err
	}
	b, err := json.MarshalIndent(h, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

func splitStatusBaseAndStamp(mainStatus string) (base, stamp string) {
	s := strings.TrimSpace(mainStatus)
	if s == "" {
		return "", ""
	}
	for _, prefix := range []string{"new", "preparing", "prepared", "active", "done", "closed"} {
		if s == prefix {
			return prefix, ""
		}
		if strings.HasPrefix(s, prefix+"-") {
			return prefix, s
		}
	}
	return s, ""
}

// EffectiveStatusOverlay applies rec over origin/main item state when backlog, open, and anchored to the matching mainDocBlob.
func EffectiveStatusOverlay(rec *StatusRecord, mainDocBlob, mainWhere, mainStatus string, closed bool) (effective string, stamp string, applied bool) {
	base, mainStamp := splitStatusBaseAndStamp(mainStatus)
	if closed {
		if base != "closed" {
			base = "closed"
		}
		return base, mainStamp, false
	}
	if rec == nil || mainWhere != "backlog" || base == "done" || base == "closed" {
		return base, mainStamp, false
	}
	if rec.BaseDocBlob == "" || mainDocBlob == "" || rec.BaseDocBlob != mainDocBlob {
		return base, mainStamp, false
	}
	if !ValidStatusState(rec.State) {
		return base, mainStamp, false
	}
	return rec.State, rec.Stamp, true
}

// MergeHostMap deterministically unions per-host records from local and remote maps using newer(a, b) to choose between duplicates.
func MergeHostMap[T any](local, remote map[string]T, newer func(a, b T) bool) map[string]T {
	out := make(map[string]T, len(local)+len(remote))
	for k, v := range remote {
		out[k] = v
	}
	for k, lv := range local {
		if rv, exists := out[k]; !exists || (newer != nil && newer(lv, rv)) {
			out[k] = lv
		}
	}
	return out
}

func normSpendTSVRow(raw string) string {
	parts := strings.Split(raw, "\t")
	if len(parts) == 13 && parts[12] == "" {
		return strings.Join(parts[:12], "\t")
	}
	return raw
}

func parseSpendTSVLines(text string) (rows []string, hasProfile bool, err error) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return nil, false, fmt.Errorf("spend TSV is empty")
	}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	headerSeen := false
	rows = make([]string, 0)
	for i, raw := range lines {
		if raw == "" {
			continue
		}
		if !headerSeen {
			headerSeen = true
			switch raw {
			case SpendHeader:
				hasProfile = false
			case ProfileSpendHeader:
				hasProfile = true
			default:
				return nil, false, fmt.Errorf("spend TSV line %d: invalid header %q", i+1, raw)
			}
			continue
		}
		parts := strings.Split(raw, "\t")
		if len(parts) < 12 {
			return nil, false, fmt.Errorf("spend TSV line %d: expected 12 or 13 tab-separated fields, got %d", i+1, len(parts))
		}
		rows = append(rows, raw)
	}
	if !headerSeen {
		return nil, false, fmt.Errorf("spend TSV missing header")
	}
	return rows, hasProfile, nil
}

// MergeSpendTSV validates and merges two 12-column or 13-column spend TSV texts, preserving row order and deduplicating normalized rows.
func MergeSpendTSV(existing, incoming string) (string, error) {
	var rows []string
	seen := make(map[string]bool)
	needProfile := false
	addText := func(text string) error {
		if strings.TrimSpace(text) == "" {
			return nil
		}
		parsed, hp, err := parseSpendTSVLines(text)
		if err != nil {
			return err
		}
		if hp {
			needProfile = true
		}
		for _, r := range parsed {
			parts := strings.Split(r, "\t")
			if len(parts) >= 13 && parts[12] != "" {
				needProfile = true
			}
			key := normSpendTSVRow(r)
			if !seen[key] {
				seen[key] = true
				rows = append(rows, key)
			}
		}
		return nil
	}
	if err := addText(existing); err != nil {
		return "", err
	}
	if err := addText(incoming); err != nil {
		return "", err
	}
	if strings.TrimSpace(existing) == "" && strings.TrimSpace(incoming) == "" {
		return "", fmt.Errorf("spend TSV is empty")
	}
	var b strings.Builder
	if needProfile {
		b.WriteString(ProfileSpendHeader)
	} else {
		b.WriteString(SpendHeader)
	}
	b.WriteByte('\n')
	for _, r := range rows {
		b.WriteString(r)
		if needProfile && len(strings.Split(r, "\t")) == 12 {
			b.WriteByte('\t')
		}
		b.WriteByte('\n')
	}
	return b.String(), nil
}
