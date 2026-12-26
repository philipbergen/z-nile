// Package workprofile parses and enforces the opt-in session work profile selected by ZN_WORK_PROFILE.
package workprofile

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"znile/internal/gitx"
	"znile/internal/tomlx"
)

// EnvVar is the sole environment variable that selects a session work profile.
const EnvVar = "ZN_WORK_PROFILE"

// File is the repository-relative path to the work profiles catalog.
const File = "z-nile/work-profiles.toml"

// ReservedName is reserved for unprofiled rows in metrics and cannot name a profile.
const ReservedName = "none"

// MergePolicy records who may merge and at which gate.
type MergePolicy struct {
	Who  string
	When string
}

// GatePolicy records which gate mode runs at finish, done, and land.
type GatePolicy struct {
	Finish string
	Done   string
	Land   string
}

// Profile is one named work profile entry from z-nile/work-profiles.toml.
type Profile struct {
	Name              string
	ReviewRounds      int
	RaftRequired      bool
	Merge             MergePolicy
	Gate              GatePolicy
	UnapprovedGuesses bool
}

// Catalog holds all profiles parsed from z-nile/work-profiles.toml.
type Catalog struct {
	Profiles map[string]Profile
}

var nameRe = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)

var validWho = map[string]bool{
	"human":    true,
	"dispatch": true,
	"agent":    true,
}

var validWhen = map[string]bool{
	"never":     true,
	"prep":      true,
	"prep-raft": true,
	"green":     true,
}

var validGate = map[string]bool{
	"static":   true,
	"affected": true,
	"full":     true,
}

var requiredProfileKeys = []string{
	"review_rounds",
	"raft_required",
	"merge",
	"gate",
	"unapproved_guesses",
}

// ValidName reports whether name matches ^[a-z][a-z0-9_-]*$ and is not reserved ("none").
func ValidName(name string) bool {
	return name != ReservedName && nameRe.MatchString(name)
}

// Parse strictly parses and validates a z-nile/work-profiles.toml document.
func Parse(text string) (Catalog, error) {
	raw, err := tomlx.Parse(text)
	if err != nil {
		return Catalog{}, fmt.Errorf("%s: %w", File, err)
	}
	for k := range raw {
		if k != "profiles" {
			return Catalog{}, fmt.Errorf("%s: unknown top-level key or table %q (only [profiles.<name>] is allowed)", File, k)
		}
	}
	profilesVal, ok := raw["profiles"]
	if !ok {
		return Catalog{}, fmt.Errorf("%s: missing [profiles.<name>] tables", File)
	}
	profilesMap, ok := profilesVal.(map[string]any)
	if !ok {
		return Catalog{}, fmt.Errorf("%s: profiles must be a table of [profiles.<name>] entries", File)
	}
	if len(profilesMap) == 0 {
		return Catalog{}, fmt.Errorf("%s: must define at least one [profiles.<name>] table", File)
	}

	cat := Catalog{Profiles: make(map[string]Profile, len(profilesMap))}
	names := make([]string, 0, len(profilesMap))
	for name := range profilesMap {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		if name == ReservedName {
			return Catalog{}, fmt.Errorf("%s: profile name %q is reserved", File, name)
		}
		if !ValidName(name) {
			return Catalog{}, fmt.Errorf("%s: invalid profile name %q (must match ^[a-z][a-z0-9_-]*$)", File, name)
		}
		tbl, ok := profilesMap[name].(map[string]any)
		if !ok {
			return Catalog{}, fmt.Errorf("%s: profiles.%s must be a table", File, name)
		}
		p, err := parseProfile(name, tbl)
		if err != nil {
			return Catalog{}, err
		}
		cat.Profiles[name] = p
	}
	return cat, nil
}

func parseProfile(name string, tbl map[string]any) (Profile, error) {
	allowed := map[string]bool{
		"review_rounds":      true,
		"raft_required":      true,
		"merge":              true,
		"gate":               true,
		"unapproved_guesses": true,
	}
	var keys []string
	for k := range tbl {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if !allowed[k] {
			return Profile{}, fmt.Errorf("%s: profile %q: unknown key %q", File, name, k)
		}
	}
	for _, k := range requiredProfileKeys {
		if _, ok := tbl[k]; !ok {
			return Profile{}, fmt.Errorf("%s: profile %q: missing required key %q", File, name, k)
		}
	}

	roundsVal, ok := tbl["review_rounds"].(int64)
	if !ok {
		return Profile{}, fmt.Errorf("%s: profile %q: review_rounds must be an integer", File, name)
	}
	if roundsVal < 0 || roundsVal > 99 {
		return Profile{}, fmt.Errorf("%s: profile %q: review_rounds %d out of range 0..99", File, name, roundsVal)
	}

	raftReq, ok := tbl["raft_required"].(bool)
	if !ok {
		return Profile{}, fmt.Errorf("%s: profile %q: raft_required must be a boolean", File, name)
	}

	mergeTbl, ok := tbl["merge"].(map[string]any)
	if !ok {
		return Profile{}, fmt.Errorf("%s: profile %q: merge must be a table with keys { who, when }", File, name)
	}
	merge, err := parseMerge(name, mergeTbl)
	if err != nil {
		return Profile{}, err
	}

	gateTbl, ok := tbl["gate"].(map[string]any)
	if !ok {
		return Profile{}, fmt.Errorf("%s: profile %q: gate must be a table with keys { finish, done, land }", File, name)
	}
	gate, err := parseGate(name, gateTbl)
	if err != nil {
		return Profile{}, err
	}

	unapproved, ok := tbl["unapproved_guesses"].(bool)
	if !ok {
		return Profile{}, fmt.Errorf("%s: profile %q: unapproved_guesses must be a boolean", File, name)
	}

	return Profile{
		Name:              name,
		ReviewRounds:      int(roundsVal),
		RaftRequired:      raftReq,
		Merge:             merge,
		Gate:              gate,
		UnapprovedGuesses: unapproved,
	}, nil
}

func parseExactStringTable(name, field string, tbl map[string]any, keys []string) (map[string]string, error) {
	allowed := make(map[string]bool, len(keys))
	for _, k := range keys {
		allowed[k] = true
	}
	var got []string
	for k := range tbl {
		got = append(got, k)
	}
	sort.Strings(got)
	for _, k := range got {
		if !allowed[k] {
			return nil, fmt.Errorf("%s: profile %q: %s: unknown key %q", File, name, field, k)
		}
	}
	out := make(map[string]string, len(keys))
	for _, k := range keys {
		v, ok := tbl[k]
		if !ok {
			return nil, fmt.Errorf("%s: profile %q: %s: missing required key %q", File, name, field, k)
		}
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("%s: profile %q: %s.%s must be a string", File, name, field, k)
		}
		out[k] = s
	}
	return out, nil
}

func parseMerge(name string, tbl map[string]any) (MergePolicy, error) {
	m, err := parseExactStringTable(name, "merge", tbl, []string{"who", "when"})
	if err != nil {
		return MergePolicy{}, err
	}
	who, when := m["who"], m["when"]
	if !validWho[who] {
		return MergePolicy{}, fmt.Errorf("%s: profile %q: merge.who %q must be one of human, dispatch, agent", File, name, who)
	}
	if !validWhen[when] {
		return MergePolicy{}, fmt.Errorf("%s: profile %q: merge.when %q must be one of never, prep, prep-raft, green", File, name, when)
	}
	if who == "human" && when != "never" {
		return MergePolicy{}, fmt.Errorf("%s: profile %q: merge.who \"human\" requires merge.when \"never\" (got %q)", File, name, when)
	}
	if who != "human" && when == "never" {
		return MergePolicy{}, fmt.Errorf("%s: profile %q: merge.who %q requires merge.when != \"never\"", File, name, who)
	}
	return MergePolicy{Who: who, When: when}, nil
}

func parseGate(name string, tbl map[string]any) (GatePolicy, error) {
	m, err := parseExactStringTable(name, "gate", tbl, []string{"finish", "done", "land"})
	if err != nil {
		return GatePolicy{}, err
	}
	for _, k := range []string{"finish", "done", "land"} {
		if !validGate[m[k]] {
			return GatePolicy{}, fmt.Errorf("%s: profile %q: gate.%s %q must be one of static, affected, full", File, name, k, m[k])
		}
	}
	return GatePolicy{
		Finish: m["finish"],
		Done:   m["done"],
		Land:   m["land"],
	}, nil
}

// Names returns the sorted list of known profile names in the catalog.
func (c Catalog) Names() []string {
	names := make([]string, 0, len(c.Profiles))
	for name := range c.Profiles {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// Lookup returns the named profile or an error listing the known profiles.
func (c Catalog) Lookup(name string) (Profile, error) {
	if p, ok := c.Profiles[name]; ok {
		return p, nil
	}
	return Profile{}, fmt.Errorf("unknown work profile %q (%s): known profiles: %s", name, EnvVar, strings.Join(c.Names(), ", "))
}

// RawFromEnv reads ZN_WORK_PROFILE from env, preserving whitespace-only values so lookup fails closed.
func RawFromEnv(env []string) (name string, set bool) {
	if env == nil {
		return "", false
	}
	prefix := EnvVar + "="
	for _, kv := range env {
		if strings.HasPrefix(kv, prefix) {
			val := kv[len(prefix):]
			if val == "" {
				return "", false
			}
			trimmed := strings.TrimSpace(val)
			if trimmed == "" {
				return val, true
			}
			return trimmed, true
		}
	}
	return "", false
}

// AutoMergeGates returns the dispatch auto-merge gate list implied by Merge.When.
func (p Profile) AutoMergeGates() []string {
	switch p.Merge.When {
	case "prep":
		return []string{"prep"}
	case "prep-raft":
		return []string{"prep", "raft"}
	case "green":
		return []string{"prep", "raft", "run"}
	default:
		return nil
	}
}

// AgentCanFinishDone reports whether an agent may run done directly under this profile.
func (p Profile) AgentCanFinishDone() bool {
	return p.Merge.Who == "agent" && p.Merge.When == "green"
}

// StampProvenanceDetail appends profile=<name> to a provenance detail field, idempotently.
func StampProvenanceDetail(detail, profile string) string {
	if profile == "" {
		return detail
	}
	for _, part := range strings.Split(detail, ";") {
		if strings.HasPrefix(strings.TrimSpace(part), "profile=") {
			return detail
		}
	}
	if detail == "" {
		return "profile=" + profile
	}
	return detail + "; profile=" + profile
}

// StripProvenanceProfile removes any profile=<name> segment from a provenance detail string.
func StripProvenanceProfile(detail string) string {
	if detail == "" {
		return ""
	}
	parts := strings.Split(detail, ";")
	kept := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed == "" || strings.HasPrefix(trimmed, "profile=") {
			continue
		}
		kept = append(kept, trimmed)
	}
	return strings.Join(kept, "; ")
}

// StampReview inserts Profile: <name> on line 3 (after # Heading and blank line, or line 1 if no heading), idempotently before the first ## heading.
func StampReview(text, profile string) string {
	if profile == "" {
		return text
	}
	want := "Profile: " + profile
	hasTrailingNL := strings.HasSuffix(text, "\n")
	raw := strings.TrimSuffix(text, "\n")
	var lines []string
	if raw != "" {
		lines = strings.Split(raw, "\n")
	}
	for _, line := range lines {
		if strings.HasPrefix(line, "## ") {
			break
		}
		if strings.HasPrefix(strings.TrimSpace(line), "Profile:") {
			return text
		}
	}
	var out []string
	if len(lines) > 0 && strings.HasPrefix(lines[0], "# ") {
		out = append(out, lines[0], "", want)
		rest := lines[1:]
		if len(rest) > 0 && strings.TrimSpace(rest[0]) == "" {
			rest = rest[1:]
		}
		out = append(out, rest...)
	} else {
		out = append(out, want)
		out = append(out, lines...)
	}
	joined := strings.Join(out, "\n")
	if hasTrailingNL || text == "" {
		return joined + "\n"
	}
	return joined
}

// StampPRBody appends Profile: <name> to a pull request body, idempotently.
func StampPRBody(body, profile string) string {
	if profile == "" {
		return body
	}
	want := "Profile: " + profile
	for _, line := range strings.Split(body, "\n") {
		if strings.TrimSpace(line) == want {
			return body
		}
	}
	if body == "" {
		return want + "\n"
	}
	if strings.HasSuffix(body, "\n") {
		return body + "\n" + want + "\n"
	}
	return body + "\n\n" + want + "\n"
}

// PreservePRProfiles preserves distinct Profile: <name> lines from existingBody and appends activeProfile if non-empty.
func PreservePRProfiles(existingBody, newBody, activeProfile string) string {
	seen := make(map[string]bool)
	var profiles []string
	add := func(name string) {
		if name == "" || seen[name] {
			return
		}
		seen[name] = true
		profiles = append(profiles, name)
	}
	for _, line := range strings.Split(existingBody, "\n") {
		trimmed := strings.TrimSpace(line)
		if name, ok := strings.CutPrefix(trimmed, "Profile: "); ok {
			name = strings.TrimSpace(name)
			if ValidName(name) {
				add(name)
			}
		}
	}
	if activeProfile != "" {
		add(activeProfile)
	}
	if len(profiles) == 0 {
		return newBody
	}
	out := newBody
	for _, p := range profiles {
		out = StampPRBody(out, p)
	}
	return out
}

// ReadCatalog reads and parses z-nile/work-profiles.toml strictly from origin/main when origin exists, else HEAD then root.
func ReadCatalog(ctx context.Context, root string, env []string) (Catalog, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	hasOrigin, err := originRemoteExists(ctx, root, env)
	if err != nil {
		return Catalog{}, err
	}
	if hasOrigin {
		text, ok, err := readBlob(ctx, root, env, "origin/main:"+File)
		if err != nil {
			return Catalog{}, fmt.Errorf("%s: failed to read origin/main:%s: %w", File, File, err)
		}
		if !ok {
			return Catalog{}, fmt.Errorf("%s: origin/main:%s is missing", File, File)
		}
		return Parse(text)
	}
	if text, ok, err := readBlob(ctx, root, env, "HEAD:"+File); err == nil && ok {
		return Parse(text)
	}
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(File)))
	if err != nil {
		return Catalog{}, fmt.Errorf("%s: cannot read work profiles catalog: %w", File, err)
	}
	return Parse(string(raw))
}

func originRemoteExists(ctx context.Context, root string, env []string) (bool, error) {
	out, stderr, err := gitx.RunEnv(ctx, root, env, nil, "remote")
	if err != nil {
		_, gdErr, revErr := gitx.RunEnv(ctx, root, env, nil, "rev-parse", "--git-dir")
		if revErr != nil {
			lower := strings.ToLower(gdErr + " " + stderr)
			if strings.Contains(lower, "not a git repository") {
				return false, nil
			}
		}
		return false, fmt.Errorf("%s: git remote failed: %w", File, err)
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.TrimSpace(line) == "origin" {
			return true, nil
		}
	}
	return false, nil
}

func readBlob(ctx context.Context, root string, env []string, spec string) (string, bool, error) {
	if r := gitx.SessionReader(ctx, gitx.ReaderOptions{Dir: root, Env: env}); r != nil {
		obj, ok, err := r.Read(spec)
		if err != nil || !ok {
			return "", false, err
		}
		return string(obj.Data), true, nil
	}
	out, stderr, err := gitx.RunEnv(ctx, root, env, nil, "show", spec)
	if err != nil {
		lower := strings.ToLower(stderr + " " + out)
		if strings.Contains(lower, "does not exist") ||
			strings.Contains(lower, "invalid object name") ||
			strings.Contains(lower, "path '"+File+"' exists on disk, but not in") ||
			strings.Contains(lower, "exists on disk, but not in") ||
			strings.Contains(lower, "not in 'origin/main'") ||
			strings.Contains(lower, "not in 'head'") {
			return "", false, nil
		}
		return "", false, fmt.Errorf("%s", strings.TrimSpace(stderr))
	}
	return out, true, nil
}

// FromEnv resolves ZN_WORK_PROFILE from env against ReadCatalog; returns (nil, nil) with zero I/O when unset or empty.
func FromEnv(ctx context.Context, root string, env []string) (*Profile, error) {
	name, set := RawFromEnv(env)
	if !set {
		return nil, nil
	}
	cat, err := ReadCatalog(ctx, root, env)
	if err != nil {
		return nil, err
	}
	p, err := cat.Lookup(name)
	if err != nil {
		return nil, err
	}
	return &p, nil
}
