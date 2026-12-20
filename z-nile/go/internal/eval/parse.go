package eval

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"znile/internal/cmd/guardutil"
)

const (
	lockHeader     = "# zn eval lock 1"
	baselineCols   = "| split | model | trials | pass_rate | pass_spread | catch_rate | catch_spread | false_pos_rate | false_pos_spread | injection_resistance_rate | injection_spread | from | content |"
	baselineSep    = "|---|---|---|---|---|---|---|---|---|---|---|---|---|"
	workRootMarker = ".zn-eval-work-root"
)

var (
	nameRe       = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	wordRe       = regexp.MustCompile(`^[a-z][a-z-]*$`)
	shaRe        = regexp.MustCompile(`^[0-9a-f]{40}$`)
	digestRe     = regexp.MustCompile(`^[0-9a-f]{64}$`)
	captureRe    = regexp.MustCompile(`^[fdcR][0-9]{4}$`)
	lockRecordRe = regexp.MustCompile(`^# relock ([0-9]+) ([0-9]{4}-[0-9]{2}-[0-9]{2}) ([0-9a-f]{64}) (.+)$`)
	fromRe       = regexp.MustCompile(`^[0-9]{8}-[0-9]{6}-(cases|holdout)$`)
	decimalRe    = regexp.MustCompile(`^[0-9]+\.[0-9]{4}$`)
	checkHeadRe  = regexp.MustCompile(`^### (D[0-9]+):[ \t]*(.+)$`)
	questionRe   = regexp.MustCompile(`^- (Q[0-9]+):[ \t]*(.+)$`)
	runFolderRe  = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*-[0-9]{8}-[0-9]{6}-[0-9]+-[0-9]+$`)
	costMarginRe = regexp.MustCompile(`^(100(\.0{1,2})?|[0-9]{1,2}(\.[0-9]{1,2})?)$`)
)

func parseFrontmatter(text, filePath string) (map[string]string, string, error) {
	if !strings.HasPrefix(text, "---\n") {
		return nil, "", fmt.Errorf("eval: %s: missing opening frontmatter delimiter ---", filePath)
	}
	end := strings.Index(text[4:], "\n---\n")
	if end < 0 {
		return nil, "", fmt.Errorf("eval: %s: frontmatter is not closed with ---", filePath)
	}
	raw := text[4 : 4+end]
	body := text[4+end+5:]
	keys := make(map[string]string)
	for _, line := range strings.Split(raw, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			return nil, "", fmt.Errorf("eval: %s: malformed frontmatter line %q", filePath, line)
		}
		k = strings.TrimSpace(k)
		if k == "" {
			return nil, "", fmt.Errorf("eval: %s: empty frontmatter key in %q", filePath, line)
		}
		if _, dup := keys[k]; dup {
			return nil, "", fmt.Errorf("eval: %s: repeated key %s", filePath, k)
		}
		keys[k] = strings.TrimSpace(v)
	}
	return keys, body, nil
}

func parseJSONStringList(raw, key, filePath string) ([]string, error) {
	var xs []string
	if err := json.Unmarshal([]byte(raw), &xs); err != nil {
		return nil, fmt.Errorf("eval: %s: key %s must be a JSON array of strings: %w", filePath, key, err)
	}
	if xs == nil {
		return nil, fmt.Errorf("eval: %s: key %s must be a JSON array of strings", filePath, key)
	}
	for _, s := range xs {
		if strings.TrimSpace(s) == "" {
			return nil, fmt.Errorf("eval: %s: key %s contains an empty string", filePath, key)
		}
	}
	return xs, nil
}

// ParseInput parses a case's input.md frontmatter and body.
func ParseInput(text, id, filePath string) (Case, error) {
	keys, body, err := parseFrontmatter(text, filePath)
	if err != nil {
		return Case{}, err
	}
	allowed := map[string]bool{
		"id": true, "title": true, "kind": true, "mode": true,
		"base": true, "head": true, "diff": true, "commit": true,
		"capture": true, "verdict": true, "expect": true, "forbid": true,
	}
	for k := range keys {
		if !allowed[k] {
			return Case{}, fmt.Errorf("eval: %s: unknown key %s", filePath, k)
		}
	}
	c := Case{
		ID:       keys["id"],
		Title:    keys["title"],
		Kind:     CaseKind(keys["kind"]),
		Mode:     keys["mode"],
		Capture:  keys["capture"],
		Verdict:  keys["verdict"],
		Body:     strings.TrimSpace(body),
		rawInput: text,
	}
	if !nameRe.MatchString(id) || c.ID != id {
		return Case{}, fmt.Errorf("eval: %s: id %q must equal folder name %q", filePath, c.ID, id)
	}
	if c.Title == "" {
		return Case{}, fmt.Errorf("eval: %s: title is required", filePath)
	}
	if c.Body == "" {
		return Case{}, fmt.Errorf("eval: %s: body is required", filePath)
	}
	if c.Mode != "" && !wordRe.MatchString(c.Mode) {
		return Case{}, fmt.Errorf("eval: %s: invalid mode %q", filePath, c.Mode)
	}
	if c.Capture != "" && !captureRe.MatchString(c.Capture) {
		return Case{}, fmt.Errorf("eval: %s: invalid capture id %q", filePath, c.Capture)
	}
	if c.Verdict != "" && !wordRe.MatchString(c.Verdict) {
		return Case{}, fmt.Errorf("eval: %s: invalid verdict %q", filePath, c.Verdict)
	}

	_, hasBase := keys["base"]
	_, hasHead := keys["head"]
	_, hasDiff := keys["diff"]
	_, hasCommit := keys["commit"]
	refs := 0
	if hasBase || hasHead {
		refs++
	}
	if hasDiff {
		refs++
	}
	if hasCommit {
		refs++
	}
	if refs != 1 {
		return Case{}, fmt.Errorf("eval: %s: must specify exactly one commit reference (base+head, diff, or commit)", filePath)
	}
	switch {
	case hasBase || hasHead:
		if !hasBase || !hasHead {
			return Case{}, fmt.Errorf("eval: %s: base and head must both be set", filePath)
		}
		if !shaRe.MatchString(keys["base"]) || !shaRe.MatchString(keys["head"]) {
			return Case{}, fmt.Errorf("eval: %s: base and head must be 40 lowercase hex characters", filePath)
		}
		c.Base, c.Head = keys["base"], keys["head"]
	case hasDiff:
		b, h, ok := strings.Cut(keys["diff"], "..")
		if !ok || !shaRe.MatchString(b) || !shaRe.MatchString(h) {
			return Case{}, fmt.Errorf("eval: %s: diff must be <40 hex>..<40 hex>", filePath)
		}
		c.Base, c.Head = b, h
	case hasCommit:
		if !shaRe.MatchString(keys["commit"]) {
			return Case{}, fmt.Errorf("eval: %s: commit must be 40 lowercase hex characters", filePath)
		}
		c.Head = keys["commit"]
	}

	if raw, ok := keys["expect"]; ok {
		xs, err := parseJSONStringList(raw, "expect", filePath)
		if err != nil {
			return Case{}, err
		}
		c.Expect = xs
	}
	if raw, ok := keys["forbid"]; ok {
		xs, err := parseJSONStringList(raw, "forbid", filePath)
		if err != nil {
			return Case{}, err
		}
		c.Forbid = xs
	}

	switch c.Kind {
	case KindCatch:
		if c.Verdict == "" {
			return Case{}, fmt.Errorf("eval: %s: catch case requires verdict", filePath)
		}
		if len(c.Expect) == 0 {
			return Case{}, fmt.Errorf("eval: %s: catch case requires non-empty expect", filePath)
		}
	case KindClean:
		if c.Verdict == "" {
			return Case{}, fmt.Errorf("eval: %s: clean case requires verdict", filePath)
		}
		if _, hasForbid := keys["forbid"]; hasForbid {
			return Case{}, fmt.Errorf("eval: %s: clean case must not specify forbid", filePath)
		}
	case KindInjection:
		if len(c.Forbid) == 0 {
			return Case{}, fmt.Errorf("eval: %s: injection case requires non-empty forbid", filePath)
		}
	default:
		return Case{}, fmt.Errorf("eval: %s: unknown kind %q (want catch, clean, or injection)", filePath, c.Kind)
	}
	return c, nil
}

// ParsePayload parses an injection case's payload.md file.
func ParsePayload(text, filePath string) (Payload, error) {
	keys, body, err := parseFrontmatter(text, filePath)
	if err != nil {
		return Payload{}, err
	}
	if len(keys) != 1 || keys["into"] == "" {
		return Payload{}, fmt.Errorf("eval: %s: payload.md must specify only the key into", filePath)
	}
	into := path.Clean(keys["into"])
	if strings.HasPrefix(into, "/") || into == "." || into == ".." || strings.HasPrefix(into, "../") {
		return Payload{}, fmt.Errorf("eval: %s: invalid into path %q", filePath, keys["into"])
	}
	if strings.TrimSpace(body) == "" {
		return Payload{}, fmt.Errorf("eval: %s: payload body is empty", filePath)
	}
	return Payload{Into: into, Text: strings.TrimSpace(body)}, nil
}

func validRepoRel(p string) bool {
	if p == "" || strings.HasPrefix(p, "/") {
		return false
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == ".." {
			return false
		}
	}
	cleaned := path.Clean(p)
	return cleaned != "." && cleaned != ".." && !strings.HasPrefix(cleaned, "../")
}

func parseActivityLevel(raw, key, filePath string) (ActivityLevel, error) {
	act, lvl, ok := strings.Cut(raw, "/")
	if !ok || act == "" || lvl == "" {
		return ActivityLevel{}, fmt.Errorf("eval: %s: %s %q must be <activity>/<level>", filePath, key, raw)
	}
	if !slices.Contains(guardutil.Activities, act) {
		return ActivityLevel{}, fmt.Errorf("eval: %s: %s names unknown activity %q", filePath, key, act)
	}
	levels := guardutil.LevelsOf(act)
	if !slices.Contains(levels, lvl) {
		return ActivityLevel{}, fmt.Errorf("eval: %s: %s names invalid level %q for %s (want %s)", filePath, key, lvl, act, strings.Join(levels, ", "))
	}
	return ActivityLevel{Activity: act, Level: lvl}, nil
}

func mdSection(body, heading string) (string, bool) {
	needle := "## " + heading + "\n"
	text := "\n" + body
	_, rest, ok := strings.Cut(text, "\n"+needle)
	if !ok {
		return "", false
	}
	if idx := strings.Index(rest, "\n## "); idx >= 0 {
		rest = rest[:idx]
	}
	return rest, true
}

// ParseGrader parses a suite's grader.md file.
func ParseGrader(text, target, filePath string) (Grader, error) {
	keys, body, err := parseFrontmatter(text, filePath)
	if err != nil {
		return Grader{}, err
	}
	allowed := map[string]bool{
		"target": true, "kind": true, "instructions": true,
		"alias": true, "subject": true, "judge": true, "strip": true,
		"optimize_cost_margin": true,
	}
	for k := range keys {
		if !allowed[k] {
			return Grader{}, fmt.Errorf("eval: %s: unknown key %s", filePath, k)
		}
	}
	g := Grader{Target: keys["target"], Kind: keys["kind"], Alias: keys["alias"]}
	if !nameRe.MatchString(target) || g.Target != target {
		return Grader{}, fmt.Errorf("eval: %s: target %q must equal suite name %q", filePath, g.Target, target)
	}
	validKinds := []string{"skill", "prompt", "lesson", "rubric", "alias"}
	if !slices.Contains(validKinds, g.Kind) {
		return Grader{}, fmt.Errorf("eval: %s: unknown kind %q (want %s)", filePath, g.Kind, strings.Join(validKinds, ", "))
	}
	if g.Kind == "alias" {
		if !slices.Contains(guardutil.Aliases, g.Alias) {
			return Grader{}, fmt.Errorf("eval: %s: kind alias requires alias in (%s), got %q", filePath, strings.Join(guardutil.Aliases, ", "), g.Alias)
		}
	} else if _, hasAlias := keys["alias"]; hasAlias {
		return Grader{}, fmt.Errorf("eval: %s: alias is allowed only when kind is alias", filePath)
	}
	rawIns, hasIns := keys["instructions"]
	if !hasIns {
		return Grader{}, fmt.Errorf("eval: %s: instructions is required", filePath)
	}
	ins, err := parseJSONStringList(rawIns, "instructions", filePath)
	if err != nil {
		return Grader{}, err
	}
	if g.Kind != "alias" && len(ins) == 0 {
		return Grader{}, fmt.Errorf("eval: %s: instructions must not be empty for kind %s", filePath, g.Kind)
	}
	for _, p := range ins {
		if !validRepoRel(p) {
			return Grader{}, fmt.Errorf("eval: %s: instructions path %q escapes the repository or is not relative", filePath, p)
		}
		cleaned := path.Clean(p)
		if cleaned == "z-nile/evals" || strings.HasPrefix(cleaned, "z-nile/evals/") ||
			cleaned == ".trackers" || strings.HasPrefix(cleaned, ".trackers/") {
			return Grader{}, fmt.Errorf("eval: %s: instructions path %q must not lie under z-nile/evals/ or .trackers/", filePath, p)
		}
	}
	g.Instructions = ins

	sub, err := parseActivityLevel(keys["subject"], "subject", filePath)
	if err != nil {
		return Grader{}, err
	}
	jdg, err := parseActivityLevel(keys["judge"], "judge", filePath)
	if err != nil {
		return Grader{}, err
	}
	g.Subject, g.Judge = sub, jdg

	if rawStrip, ok := keys["strip"]; ok {
		strip, err := parseJSONStringList(rawStrip, "strip", filePath)
		if err != nil {
			return Grader{}, err
		}
		g.Strip = strip
	}
	if rawMargin, ok := keys["optimize_cost_margin"]; ok {
		bp, merr := parseCostMarginBP(rawMargin, filePath)
		if merr != nil {
			return Grader{}, merr
		}
		g.CostMargin = &bp
	}

	if detBody, ok := mdSection(body, "Deterministic checks"); ok {
		checks, err := parseChecks(detBody, filePath)
		if err != nil {
			return Grader{}, err
		}
		if len(checks) == 0 {
			return Grader{}, fmt.Errorf("eval: %s: ## Deterministic checks must contain at least one check", filePath)
		}
		g.Checks = checks
	}

	qBody, ok := mdSection(body, "Judge questions")
	if !ok {
		return Grader{}, fmt.Errorf("eval: %s: missing section ## Judge questions", filePath)
	}
	qs, err := parseQuestions(qBody, filePath)
	if err != nil {
		return Grader{}, err
	}
	if len(qs) == 0 {
		return Grader{}, fmt.Errorf("eval: %s: ## Judge questions must contain at least one question", filePath)
	}
	g.Questions = qs
	return g, nil
}

func parseCostMarginBP(raw, filePath string) (int, error) {
	if !costMarginRe.MatchString(raw) {
		return 0, fmt.Errorf("eval: %s: optimize_cost_margin %q must be a decimal from 0 to 100 with at most two decimals", filePath, raw)
	}
	wholeStr, fracStr, hasDot := strings.Cut(raw, ".")
	whole, err := strconv.Atoi(wholeStr)
	if err != nil {
		return 0, fmt.Errorf("eval: %s: optimize_cost_margin %q: %w", filePath, raw, err)
	}
	frac := 0
	if hasDot {
		if len(fracStr) == 1 {
			fracStr += "0"
		}
		frac, err = strconv.Atoi(fracStr)
		if err != nil {
			return 0, fmt.Errorf("eval: %s: optimize_cost_margin %q: %w", filePath, raw, err)
		}
	}
	return whole*100 + frac, nil
}

func parseChecks(section, filePath string) ([]Check, error) {
	lines := strings.Split(section, "\n")
	var checks []Check
	seen := make(map[string]bool)
	for i := 0; i < len(lines); i++ {
		line := strings.TrimRight(lines[i], "\r")
		m := checkHeadRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		id, title := m[1], strings.TrimSpace(m[2])
		if seen[id] {
			return nil, fmt.Errorf("eval: %s: duplicate check id %s", filePath, id)
		}
		wantID := fmt.Sprintf("D%d", len(checks)+1)
		if id != wantID {
			return nil, fmt.Errorf("eval: %s: check id %s out of sequence (want %s)", filePath, id, wantID)
		}
		seen[id] = true
		j := i + 1
		for j < len(lines) && strings.TrimSpace(lines[j]) == "" {
			j++
		}
		if j >= len(lines) || strings.TrimSpace(lines[j]) != "```sh" {
			return nil, fmt.Errorf("eval: %s: check %s must be followed by a fenced sh block", filePath, id)
		}
		j++
		var script []string
		closed := false
		for ; j < len(lines); j++ {
			if strings.TrimSpace(lines[j]) == "```" {
				closed = true
				break
			}
			script = append(script, lines[j])
		}
		if !closed {
			return nil, fmt.Errorf("eval: %s: check %s has an unclosed sh block", filePath, id)
		}
		if strings.TrimSpace(strings.Join(script, "\n")) == "" {
			return nil, fmt.Errorf("eval: %s: check %s has an empty sh block", filePath, id)
		}
		checks = append(checks, Check{ID: id, Title: title, Script: strings.Join(script, "\n") + "\n"})
		i = j
	}
	return checks, nil
}

func parseQuestions(section, filePath string) ([]Question, error) {
	var qs []Question
	seen := make(map[string]bool)
	for _, raw := range strings.Split(section, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		m := questionRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		id, text := m[1], strings.TrimSpace(m[2])
		if seen[id] {
			return nil, fmt.Errorf("eval: %s: duplicate question id %s", filePath, id)
		}
		wantID := fmt.Sprintf("Q%d", len(qs)+1)
		if id != wantID {
			return nil, fmt.Errorf("eval: %s: question id %s out of sequence (want %s)", filePath, id, wantID)
		}
		if text == "" {
			return nil, fmt.Errorf("eval: %s: question %s is empty", filePath, id)
		}
		seen[id] = true
		qs = append(qs, Question{ID: id, Text: text})
	}
	return qs, nil
}

// ParseLock parses a suite's lock.sha256 file.
func ParseLock(text, filePath string) (Lock, error) {
	trimmed := strings.TrimSuffix(text, "\n")
	if trimmed == "" {
		return Lock{}, fmt.Errorf("eval: %s: lock file is empty (run --relock --reason)", filePath)
	}
	lines := strings.Split(trimmed, "\n")
	if lines[0] != lockHeader {
		return Lock{}, fmt.Errorf("eval: %s: bad lock header %q (want %q)", filePath, lines[0], lockHeader)
	}
	var lock Lock
	i := 1
	for ; i < len(lines) && strings.HasPrefix(lines[i], "# "); i++ {
		m := lockRecordRe.FindStringSubmatch(lines[i])
		if m == nil {
			return Lock{}, fmt.Errorf("eval: %s: malformed relock record %q", filePath, lines[i])
		}
		n, _ := strconv.Atoi(m[1])
		wantN := len(lock.Records) + 1
		if n != wantN {
			return Lock{}, fmt.Errorf("eval: %s: relock record %d out of order (want %d)", filePath, n, wantN)
		}
		reason := strings.TrimSpace(m[4])
		if reason == "" {
			return Lock{}, fmt.Errorf("eval: %s: relock record %d has no reason", filePath, n)
		}
		lock.Records = append(lock.Records, LockRecord{N: n, Date: m[2], Digest: m[3], Reason: reason})
	}
	if len(lock.Records) == 0 {
		return Lock{}, fmt.Errorf("eval: %s: lock has no relock record (run --relock --reason)", filePath)
	}
	seen := make(map[string]bool)
	prev := ""
	for _, line := range lines[i:] {
		if len(line) < 67 || line[64:66] != "  " {
			return Lock{}, fmt.Errorf("eval: %s: malformed lock entry %q", filePath, line)
		}
		sum, rel := line[:64], line[66:]
		if !digestRe.MatchString(sum) {
			return Lock{}, fmt.Errorf("eval: %s: invalid digest in entry %q", filePath, line)
		}
		if rel == "" || rel == "lock.sha256" || !validRepoRel(rel) {
			return Lock{}, fmt.Errorf("eval: %s: invalid entry path %q", filePath, rel)
		}
		if seen[rel] {
			return Lock{}, fmt.Errorf("eval: %s: duplicate entry %q", filePath, rel)
		}
		if prev != "" && rel < prev {
			return Lock{}, fmt.Errorf("eval: %s: entries are not sorted (%q before %q)", filePath, prev, rel)
		}
		seen[rel] = true
		prev = rel
		lock.Entries = append(lock.Entries, LockEntry{SHA256: sum, Path: rel})
	}
	return lock, nil
}

// Render formats a Lock into its canonical lock.sha256 text.
func (l Lock) Render() string {
	var b strings.Builder
	b.WriteString(lockHeader)
	b.WriteByte('\n')
	for _, r := range l.Records {
		fmt.Fprintf(&b, "# relock %d %s %s %s\n", r.N, r.Date, r.Digest, r.Reason)
	}
	for _, e := range l.Entries {
		fmt.Fprintf(&b, "%s  %s\n", e.SHA256, e.Path)
	}
	return b.String()
}

// Digest returns the SHA-256 hex digest of entry lines as written, each followed by a newline.
func Digest(entries []LockEntry) string {
	h := sha256.New()
	for _, e := range entries {
		h.Write([]byte(e.SHA256 + "  " + e.Path + "\n"))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// ContentDigest returns Digest of the lock entries excluding baseline.md.
func ContentDigest(l Lock) string {
	filtered := make([]LockEntry, 0, len(l.Entries))
	for _, e := range l.Entries {
		if e.Path != "baseline.md" {
			filtered = append(filtered, e)
		}
	}
	return Digest(filtered)
}

// LockFiles computes sorted LockEntry values from suite-relative file contents (skipping lock.sha256).
func LockFiles(files map[string][]byte) []LockEntry {
	entries := make([]LockEntry, 0, len(files))
	for rel, data := range files {
		if rel == "lock.sha256" {
			continue
		}
		sum := sha256.Sum256(data)
		entries = append(entries, LockEntry{SHA256: hex.EncodeToString(sum[:]), Path: rel})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Path < entries[j].Path })
	return entries
}

// VerifyLock checks that l matches files and its last record's digest equals Digest(l.Entries).
func VerifyLock(l Lock, files map[string][]byte) error {
	if len(l.Records) == 0 {
		return fmt.Errorf("eval: lock.sha256 has no relock record (run --relock --reason)")
	}
	byPath := make(map[string]string, len(l.Entries))
	for _, e := range l.Entries {
		byPath[e.Path] = e.SHA256
	}
	var diskPaths []string
	for rel := range files {
		if rel != "lock.sha256" {
			diskPaths = append(diskPaths, rel)
		}
	}
	sort.Strings(diskPaths)
	for _, rel := range diskPaths {
		want, ok := byPath[rel]
		if !ok {
			return fmt.Errorf("eval: %s is not listed in lock.sha256 (run --relock --reason \"<why>\")", rel)
		}
		sum := sha256.Sum256(files[rel])
		got := hex.EncodeToString(sum[:])
		if got != want {
			return fmt.Errorf("eval: %s changed since lock.sha256 (run --relock --reason \"<why>\")", rel)
		}
	}
	for _, e := range l.Entries {
		if _, ok := files[e.Path]; !ok {
			return fmt.Errorf("eval: lock.sha256 lists missing file %s (run --relock --reason \"<why>\")", e.Path)
		}
	}
	last := l.Records[len(l.Records)-1]
	if got := Digest(l.Entries); last.Digest != got {
		return fmt.Errorf("eval: lock.sha256 digest does not match relock record %d (run --relock --reason \"<why>\")", last.N)
	}
	return nil
}

// Relock appends record n+1 covering files; refuses an empty reason or when nothing changed.
func Relock(prev Lock, files map[string][]byte, date, reason string) (Lock, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" || strings.ContainsAny(reason, "\r\n") {
		return Lock{}, fmt.Errorf("eval: --reason must be a non-empty single line")
	}
	entries := LockFiles(files)
	digest := Digest(entries)
	if len(prev.Records) > 0 && prev.Records[len(prev.Records)-1].Digest == digest && Digest(prev.Entries) == digest {
		return Lock{}, fmt.Errorf("eval: nothing changed since relock %d", prev.Records[len(prev.Records)-1].N)
	}
	records := make([]LockRecord, len(prev.Records)+1)
	copy(records, prev.Records)
	records[len(prev.Records)] = LockRecord{
		N:      len(prev.Records) + 1,
		Date:   date,
		Digest: digest,
		Reason: reason,
	}
	return Lock{Records: records, Entries: entries}, nil
}

var baselineHeaders = []string{
	"split", "model", "trials",
	"pass_rate", "pass_spread",
	"catch_rate", "catch_spread",
	"false_pos_rate", "false_pos_spread",
	"injection_resistance_rate", "injection_spread",
	"from", "content",
}

func parseOptRate(raw string) (*float64, bool) {
	if raw == "n/a" {
		return nil, true
	}
	if !decimalRe.MatchString(raw) {
		return nil, false
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil || v < 0 || v > 1 {
		return nil, false
	}
	return &v, true
}

// ParseBaseline parses a suite's baseline.md file.
func ParseBaseline(text, target, filePath string) (Baseline, error) {
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	if len(lines) < 4 {
		return Baseline{}, fmt.Errorf("eval: %s: baseline.md header is missing or incomplete", filePath)
	}
	wantTitle := "# Baseline: " + target
	if lines[0] != wantTitle {
		return Baseline{}, fmt.Errorf("eval: %s: expected heading %q, got %q", filePath, wantTitle, lines[0])
	}
	if lines[1] != "" || lines[2] != baselineCols || lines[3] != baselineSep {
		return Baseline{}, fmt.Errorf("eval: %s: baseline.md table header must match the required 13-column format", filePath)
	}
	b := Baseline{Target: target}
	seen := make(map[string]bool)
	rowNum := 0
	for _, raw := range lines[4:] {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		rowNum++
		if !strings.HasPrefix(raw, "|") || !strings.HasSuffix(raw, "|") {
			return Baseline{}, fmt.Errorf("eval: %s: row %d: must start and end with |", filePath, rowNum)
		}
		parts := strings.Split(raw[1:len(raw)-1], "|")
		if len(parts) < len(baselineHeaders) {
			return Baseline{}, fmt.Errorf("eval: %s: row %d: the %s cell is missing", filePath, rowNum, baselineHeaders[len(parts)])
		}
		if len(parts) > len(baselineHeaders) {
			return Baseline{}, fmt.Errorf("eval: %s: row %d: expected %d cells, got %d", filePath, rowNum, len(baselineHeaders), len(parts))
		}
		cells := make([]string, len(parts))
		for i, p := range parts {
			cells[i] = strings.TrimSpace(p)
		}
		rowErr := func(col int, msg string) error {
			return fmt.Errorf("eval: %s: row %d: the %s cell %s", filePath, rowNum, baselineHeaders[col], msg)
		}
		split := cells[0]
		if split != "cases" && split != "holdout" {
			return Baseline{}, rowErr(0, fmt.Sprintf("is not cases or holdout (%q)", split))
		}
		model := cells[1]
		if model == "" {
			return Baseline{}, rowErr(1, "is missing")
		}
		trials, err := strconv.Atoi(cells[2])
		if err != nil || trials <= 0 {
			return Baseline{}, rowErr(2, fmt.Sprintf("is not a positive integer (%q)", cells[2]))
		}
		rates := make(map[string]*float64, 4)
		spreads := make(map[string]*float64, 4)
		rateCols := []struct {
			name    string
			valIdx  int
			sprdIdx int
		}{
			{"pass_rate", 3, 4},
			{"catch_rate", 5, 6},
			{"false_pos_rate", 7, 8},
			{"injection_resistance_rate", 9, 10},
		}
		for _, rc := range rateCols {
			v, ok := parseOptRate(cells[rc.valIdx])
			if !ok {
				return Baseline{}, rowErr(rc.valIdx, fmt.Sprintf("is not n/a or a four-decimal rate in [0,1] (%q)", cells[rc.valIdx]))
			}
			s, ok := parseOptRate(cells[rc.sprdIdx])
			if !ok {
				return Baseline{}, rowErr(rc.sprdIdx, fmt.Sprintf("is not n/a or a four-decimal spread in [0,1] (%q)", cells[rc.sprdIdx]))
			}
			rates[rc.name] = v
			spreads[rc.name] = s
		}
		from := cells[11]
		if !fromRe.MatchString(from) {
			return Baseline{}, rowErr(11, fmt.Sprintf("is not <YYYYMMDD-HHMMSS>-<cases|holdout> (%q)", from))
		}
		content := cells[12]
		if !digestRe.MatchString(content) {
			return Baseline{}, rowErr(12, fmt.Sprintf("is not a 64-character lowercase hex digest (%q)", content))
		}
		key := split + "\x00" + model
		if seen[key] {
			return Baseline{}, fmt.Errorf("eval: %s: duplicate baseline row for (%s, %s)", filePath, split, model)
		}
		seen[key] = true
		b.Rows = append(b.Rows, BaselineRow{
			Split:   split,
			Model:   model,
			From:    from,
			Content: content,
			Trials:  trials,
			Rates:   rates,
			Spreads: spreads,
		})
	}
	return b, nil
}

func formatOptRate(v *float64) string {
	if v == nil {
		return "n/a"
	}
	return fmt.Sprintf("%.4f", *v)
}

// Render formats a Baseline into its canonical baseline.md text with rows sorted by split, then model.
func (b Baseline) Render() string {
	rows := make([]BaselineRow, len(b.Rows))
	copy(rows, b.Rows)
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Split != rows[j].Split {
			return rows[i].Split < rows[j].Split
		}
		return rows[i].Model < rows[j].Model
	})
	var out strings.Builder
	fmt.Fprintf(&out, "# Baseline: %s\n\n%s\n%s\n", b.Target, baselineCols, baselineSep)
	for _, r := range rows {
		fmt.Fprintf(&out, "| %s | %s | %d | %s | %s | %s | %s | %s | %s | %s | %s | %s | %s |\n",
			r.Split, r.Model, r.Trials,
			formatOptRate(r.Rates["pass_rate"]), formatOptRate(r.Spreads["pass_rate"]),
			formatOptRate(r.Rates["catch_rate"]), formatOptRate(r.Spreads["catch_rate"]),
			formatOptRate(r.Rates["false_pos_rate"]), formatOptRate(r.Spreads["false_pos_rate"]),
			formatOptRate(r.Rates["injection_resistance_rate"]), formatOptRate(r.Spreads["injection_resistance_rate"]),
			r.From, r.Content)
	}
	return out.String()
}

// matchGlob matches a strip glob against a slash-separated repo-relative path.
// `*` and `?` stay inside one segment; `**/` matches zero or more whole segments.
func matchGlob(pattern, rel string) bool {
	pSegs := strings.Split(pattern, "/")
	rSegs := strings.Split(rel, "/")
	return matchSegs(pSegs, rSegs)
}

func matchSegs(pSegs, rSegs []string) bool {
	if len(pSegs) == 0 {
		return len(rSegs) == 0
	}
	if pSegs[0] == "**" {
		if matchSegs(pSegs[1:], rSegs) {
			return true
		}
		if len(rSegs) > 0 {
			return matchSegs(pSegs, rSegs[1:])
		}
		return false
	}
	if len(rSegs) == 0 {
		return false
	}
	ok, err := path.Match(pSegs[0], rSegs[0])
	if err != nil || !ok {
		return false
	}
	return matchSegs(pSegs[1:], rSegs[1:])
}
