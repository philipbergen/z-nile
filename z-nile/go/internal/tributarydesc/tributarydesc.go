// Package tributarydesc provides pure canonical hashing, prompt construction, cache validation,
// and output formatting for per-tributary didactic descriptions.
package tributarydesc

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

// CacheDirRel is the repository-relative cache directory for generated tributary descriptions.
const CacheDirRel = ".cache/tributary-descriptions"

// SchemaVersion identifies the canonical input and cache entry schema version.
const SchemaVersion = 1

// PromptMaxBytes bounds the UTF-8 byte length of prompts sent to the model.
const PromptMaxBytes = 48 * 1024

var validNameRe = regexp.MustCompile(`^[a-zA-Z0-9._-]+$`)

// TicketSummary captures the normalized fields of one issue or raft included in a tributary description.
type TicketSummary struct {
	ID        string   `json:"id"`
	Kind      string   `json:"kind"`
	Title     string   `json:"title"`
	Status    string   `json:"status"`
	Bucket    string   `json:"bucket"`
	Raft      string   `json:"raft,omitempty"`
	DependsOn []string `json:"depends_on,omitempty"`
	Summary   string   `json:"summary,omitempty"`
	Choices   []string `json:"choices,omitempty"`
}

// Counts summarizes ticket counts across lifecycle buckets for a tributary.
type Counts struct {
	Done    int `json:"done"`
	Active  int `json:"active"`
	Backlog int `json:"backlog"`
	Closed  int `json:"closed"`
}

// TributaryInput holds the complete normalized input state for one tributary.
type TributaryInput struct {
	Project string          `json:"project"`
	Root    string          `json:"root"`
	Name    string          `json:"name"`
	Purpose string          `json:"purpose"`
	Counts  Counts          `json:"counts"`
	Done    []TicketSummary `json:"done"`
	Active  []TicketSummary `json:"active"`
	Backlog []TicketSummary `json:"backlog"`
}

// CacheEntry stores one cached didactic description for a project tributary.
type CacheEntry struct {
	SchemaVersion int    `json:"schema_version"`
	Project       string `json:"project"`
	Tributary     string `json:"tributary"`
	Purpose       string `json:"purpose"`
	InputHash     string `json:"input_hash"`
	GeneratedAt   string `json:"generated_at"`
	Model         string `json:"model"`
	Counts        Counts `json:"counts"`
	Description   string `json:"description"`
}

// Target identifies one project/tributary pair for description generation or refresh.
type Target struct {
	Project   string
	Tributary string
}

// ValidateName accepts only non-empty [a-zA-Z0-9._-]+ names without path separators or "..".
func ValidateName(s string) error {
	if s == "" {
		return errors.New("name must not be empty")
	}
	if strings.Contains(s, "..") || strings.ContainsAny(s, `/\`) {
		return fmt.Errorf("invalid name %q: path traversal is not allowed", s)
	}
	if !validNameRe.MatchString(s) {
		return fmt.Errorf("invalid name %q: must match [a-zA-Z0-9._-]+", s)
	}
	return nil
}

// NormalizeStatus strips volatile claim-stamp phrase suffixes, keeping the base status word.
func NormalizeStatus(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	base, _, hasDash := strings.Cut(s, "-")
	if !hasDash {
		return s
	}
	switch base {
	case "new", "preparing", "prepared", "active", "done", "closed":
		return base
	default:
		return s
	}
}

func normalizeStrings(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		t := strings.TrimSpace(s)
		if t == "" || seen[t] {
			continue
		}
		seen[t] = true
		out = append(out, t)
	}
	sort.Strings(out)
	if len(out) == 0 {
		return nil
	}
	return out
}

func normalizeTickets(in []TicketSummary) []TicketSummary {
	out := make([]TicketSummary, 0, len(in))
	for _, t := range in {
		nt := TicketSummary{
			ID:        strings.TrimSpace(t.ID),
			Kind:      strings.TrimSpace(t.Kind),
			Title:     strings.TrimSpace(t.Title),
			Status:    NormalizeStatus(t.Status),
			Bucket:    strings.TrimSpace(t.Bucket),
			Raft:      strings.TrimSpace(t.Raft),
			DependsOn: normalizeStrings(t.DependsOn),
			Summary:   strings.TrimSpace(t.Summary),
			Choices:   normalizeStrings(t.Choices),
		}
		out = append(out, nt)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ID != out[j].ID {
			return out[i].ID < out[j].ID
		}
		return out[i].Kind < out[j].Kind
	})
	return out
}

// CanonicalJSON returns deterministic JSON for in with sorted tickets, deduplicated deps, and stripped claim stamps.
func CanonicalJSON(in TributaryInput) ([]byte, error) {
	norm := struct {
		SchemaVersion int             `json:"schema_version"`
		Project       string          `json:"project"`
		Root          string          `json:"root"`
		Name          string          `json:"name"`
		Purpose       string          `json:"purpose"`
		Counts        Counts          `json:"counts"`
		Done          []TicketSummary `json:"done"`
		Active        []TicketSummary `json:"active"`
		Backlog       []TicketSummary `json:"backlog"`
	}{
		SchemaVersion: SchemaVersion,
		Project:       strings.TrimSpace(in.Project),
		Root:          strings.TrimSpace(in.Root),
		Name:          strings.TrimSpace(in.Name),
		Purpose:       strings.TrimSpace(in.Purpose),
		Counts:        in.Counts,
		Done:          normalizeTickets(in.Done),
		Active:        normalizeTickets(in.Active),
		Backlog:       normalizeTickets(in.Backlog),
	}
	return json.Marshal(norm)
}

// InputHash returns the SHA-256 hex digest of SchemaVersion and CanonicalJSON(in).
func InputHash(in TributaryInput) (string, error) {
	data, err := CanonicalJSON(in)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	_, _ = fmt.Fprintf(h, "v%d\n", SchemaVersion)
	_, _ = h.Write(data)
	return hex.EncodeToString(h.Sum(nil)), nil
}

// ShouldRegenerate reports whether a cache entry must be regenerated for inputHash.
func ShouldRegenerate(entry *CacheEntry, inputHash string, force bool) bool {
	if force || entry == nil {
		return true
	}
	if entry.SchemaVersion != SchemaVersion {
		return true
	}
	if entry.InputHash != inputHash {
		return true
	}
	return strings.TrimSpace(entry.Description) == ""
}

// ParseCacheEntry strictly decodes and validates a cached tributary description JSON document.
func ParseCacheEntry(data []byte) (*CacheEntry, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var entry CacheEntry
	if err := dec.Decode(&entry); err != nil {
		return nil, fmt.Errorf("invalid cache JSON: %w", err)
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		return nil, errors.New("invalid cache JSON: unexpected trailing content")
	}
	if entry.SchemaVersion != SchemaVersion {
		return nil, fmt.Errorf("unsupported schema_version %d (want %d)", entry.SchemaVersion, SchemaVersion)
	}
	if err := ValidateName(entry.Project); err != nil {
		return nil, fmt.Errorf("cache project: %w", err)
	}
	if err := ValidateName(entry.Tributary); err != nil {
		return nil, fmt.Errorf("cache tributary: %w", err)
	}
	if strings.TrimSpace(entry.InputHash) == "" {
		return nil, errors.New("cache input_hash must not be empty")
	}
	if strings.TrimSpace(entry.Description) == "" {
		return nil, errors.New("cache description must not be empty")
	}
	return &entry, nil
}

func formatTicketLine(t TicketSummary) string {
	var b strings.Builder
	b.WriteString("- ")
	b.WriteString(t.ID)
	if t.Kind != "" {
		b.WriteString(" (")
		b.WriteString(t.Kind)
		if t.Status != "" {
			b.WriteString(", ")
			b.WriteString(t.Status)
		}
		b.WriteByte(')')
	}
	if t.Title != "" {
		b.WriteString(": ")
		b.WriteString(t.Title)
	}
	if t.Raft != "" {
		b.WriteString(" [raft: ")
		b.WriteString(t.Raft)
		b.WriteByte(']')
	}
	if len(t.DependsOn) > 0 {
		b.WriteString(" [depends_on: ")
		b.WriteString(strings.Join(t.DependsOn, ", "))
		b.WriteByte(']')
	}
	b.WriteByte('\n')
	if t.Summary != "" {
		b.WriteString("  Summary: ")
		b.WriteString(t.Summary)
		b.WriteByte('\n')
	}
	for _, c := range t.Choices {
		b.WriteString("  Choice: ")
		b.WriteString(c)
		b.WriteByte('\n')
	}
	return b.String()
}

func truncateUTF8(s string, maxBytes int) string {
	if maxBytes <= 0 {
		return ""
	}
	if len(s) <= maxBytes {
		return s
	}
	n := maxBytes
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// BuildPrompt builds a deterministic didactic-description prompt capped at PromptMaxBytes on UTF-8 boundaries.
func BuildPrompt(in TributaryInput) string {
	var header strings.Builder
	fmt.Fprintf(&header, "Write a concise, plain-English didactic Markdown description for the tributary %s/%s.\n", in.Project, in.Name)
	header.WriteString("Use these exact four headings:\n")
	header.WriteString("## What this tributary is building\n")
	header.WriteString("## How done, active, and backlog fit together\n")
	header.WriteString("## Key choices made\n")
	header.WriteString("## What remains\n\n")
	header.WriteString("Do not invent ticket IDs or work not present below. Output only the Markdown description.\n\n")
	fmt.Fprintf(&header, "Purpose: %s\n", strings.TrimSpace(in.Purpose))
	fmt.Fprintf(&header, "Counts: done=%d active=%d backlog=%d closed=%d\n\n", in.Counts.Done, in.Counts.Active, in.Counts.Backlog, in.Counts.Closed)

	sections := []struct {
		heading string
		items   []TicketSummary
	}{
		{"### Active", normalizeTickets(in.Active)},
		{"### Backlog", normalizeTickets(in.Backlog)},
		{"### Done", normalizeTickets(in.Done)},
	}

	var body strings.Builder
	reserve := 128 // room for truncation notice if needed
	limit := PromptMaxBytes - header.Len() - reserve
	omitted := 0
	for _, sec := range sections {
		if len(sec.items) == 0 {
			continue
		}
		secHead := sec.heading + "\n"
		if body.Len()+len(secHead) > limit {
			omitted += len(sec.items)
			continue
		}
		body.WriteString(secHead)
		for i, item := range sec.items {
			line := formatTicketLine(item)
			if body.Len()+len(line) > limit {
				omitted += len(sec.items) - i
				break
			}
			body.WriteString(line)
		}
		body.WriteByte('\n')
	}

	out := header.String() + body.String()
	if omitted > 0 {
		out += fmt.Sprintf("\n(Truncated: %d ticket(s) omitted to stay within %d bytes.)\n", omitted, PromptMaxBytes)
	}
	return truncateUTF8(out, PromptMaxBytes)
}

// FormatText formats a cached or freshly generated description for human-readable stdout output.
func FormatText(entry CacheEntry, cached bool) string {
	state := "generated"
	if cached {
		state = "cached"
	}
	shortHash := entry.InputHash
	if len(shortHash) > 12 {
		shortHash = shortHash[:12]
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s/%s\n", entry.Project, entry.Tributary)
	fmt.Fprintf(&b, "purpose: %s | counts: done=%d active=%d backlog=%d closed=%d | hash: %s | %s\n\n",
		entry.Purpose, entry.Counts.Done, entry.Counts.Active, entry.Counts.Backlog, entry.Counts.Closed, shortHash, state)
	b.WriteString(strings.TrimRight(entry.Description, "\n"))
	b.WriteByte('\n')
	return b.String()
}

// AffectedTargets deduplicates, sorts, and drops empty or implicit (unsorted, earlier-work) tributary targets.
func AffectedTargets(items []Target) []Target {
	seen := make(map[Target]bool, len(items))
	out := make([]Target, 0, len(items))
	for _, it := range items {
		p := strings.TrimSpace(it.Project)
		tr := strings.TrimSpace(it.Tributary)
		if p == "" || tr == "" || tr == "unsorted" || tr == "earlier-work" {
			continue
		}
		t := Target{Project: p, Tributary: tr}
		if seen[t] {
			continue
		}
		seen[t] = true
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Project != out[j].Project {
			return out[i].Project < out[j].Project
		}
		return out[i].Tributary < out[j].Tributary
	})
	return out
}
