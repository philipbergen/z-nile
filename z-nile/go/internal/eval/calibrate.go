package eval

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// CalibrationFormat is the format line of a calibration record.
const CalibrationFormat = "zn-eval-calibration/1"

var (
	calSeedRe   = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)
	calDateRe   = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)
	calStampRe  = regexp.MustCompile(`^[0-9]{8}-[0-9]{6}$`)
	calSpecIDRe = regexp.MustCompile(`^\S+$`)
	calFailedRe = regexp.MustCompile(`^([a-z]+|[DQ][1-9][0-9]*)$`)
	calRowRe    = regexp.MustCompile(`^\| ([0-9]+) \| ([^|]+) \| ([0-9]+) \| (PASS|FAIL) \| (PASS|FAIL) \| ([^|]+) \|$`)
)

// CalibrationRow is one output the owner graded.
type CalibrationRow struct {
	N             int
	Case          string
	Trial         int
	Owner, Grader string   // "PASS" or "FAIL"
	Failed        []string // check and question ids that failed in the trial, checks first
}

// Calibration is a parsed z-nile/evals/<target>.calibration.md.
type Calibration struct {
	Target, Date, Stamp, Split, Seed, Subject, Judge, Grader string
	Revision                                                 []LockEntry
	Rows                                                     []CalibrationRow
}

// CalibrationPath is the record's repo-relative path: z-nile/evals/<target>.calibration.md.
func CalibrationPath(target string) string {
	return "z-nile/evals/" + target + ".calibration.md"
}

// RevisionEntries is rev's files (removal keys, ending in "/", left out) as sorted lock-style entries: SHA-256 and path.
func RevisionEntries(rev Revision) []LockEntry {
	entries := make([]LockEntry, 0, len(rev))
	for p, data := range rev {
		if strings.HasSuffix(p, "/") {
			continue
		}
		sum := sha256.Sum256(data)
		entries = append(entries, LockEntry{SHA256: hex.EncodeToString(sum[:]), Path: p})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Path < entries[j].Path })
	return entries
}

// CalibrationOrder is the display key of one output: lowercase hex SHA-256 of "<seed>\n<case>\n<trial>".
func CalibrationOrder(seed, caseID string, trial int) string {
	sum := sha256.Sum256([]byte(seed + "\n" + caseID + "\n" + strconv.Itoa(trial)))
	return hex.EncodeToString(sum[:])
}

// Agreement counts the rows whose owner verdict equals the grader's.
func (c Calibration) Agreement() int {
	agree := 0
	for _, r := range c.Rows {
		if r.Owner == r.Grader {
			agree++
		}
	}
	return agree
}

// Render writes the record's exact text.
func (c Calibration) Render() string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Calibration: %s\n\n", c.Target)
	fmt.Fprintf(&b, "- format: %s\n", CalibrationFormat)
	fmt.Fprintf(&b, "- date: %s\n", c.Date)
	fmt.Fprintf(&b, "- stamp: %s\n", c.Stamp)
	fmt.Fprintf(&b, "- split: %s\n", c.Split)
	fmt.Fprintf(&b, "- seed: %s\n", c.Seed)
	fmt.Fprintf(&b, "- subject: %s\n", c.Subject)
	fmt.Fprintf(&b, "- judge: %s\n", c.Judge)
	fmt.Fprintf(&b, "- grader: %s\n", c.Grader)
	fmt.Fprintf(&b, "- agreement: %d/10\n", c.Agreement())
	b.WriteString("\n## Revision\n\n")
	if len(c.Revision) == 0 {
		b.WriteString("(none)\n")
	} else {
		for _, e := range c.Revision {
			fmt.Fprintf(&b, "%s  %s\n", e.SHA256, e.Path)
		}
	}
	b.WriteString("\n## Outputs\n\n| n | case | trial | owner | grader | failed |\n|---|---|---|---|---|---|\n")
	for _, r := range c.Rows {
		failed := "-"
		if len(r.Failed) > 0 {
			failed = strings.Join(r.Failed, ",")
		}
		fmt.Fprintf(&b, "| %d | %s | %d | %s | %s | %s |\n", r.N, r.Case, r.Trial, r.Owner, r.Grader, failed)
	}
	return b.String()
}

// ParseCalibration reads a record strictly (it must equal Render of what it reads); errors name path, line and rule.
func ParseCalibration(text, target, filePath string) (Calibration, error) {
	fail := func(line int, rule string) (Calibration, error) {
		return Calibration{}, fmt.Errorf("%s:%d: %s", filePath, line, rule)
	}
	if strings.ContainsRune(text, '\r') {
		line := strings.Count(text[:strings.IndexByte(text, '\r')], "\n") + 1
		return fail(line, "carriage return is not allowed (LF only)")
	}
	if text == "" {
		return fail(1, "empty calibration record")
	}
	if !strings.HasSuffix(text, "\n") {
		return fail(strings.Count(text, "\n")+1, "calibration record must end with a newline")
	}
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	if len(lines) < 16 {
		return fail(len(lines), "calibration record is incomplete")
	}
	wantHead := "# Calibration: " + target
	if lines[0] != wantHead {
		return fail(1, fmt.Sprintf("heading must be %q", wantHead))
	}
	if lines[1] != "" {
		return fail(2, "expected blank line after heading")
	}
	readKey := func(idx int, key string) (string, error) {
		prefix := "- " + key + ": "
		if !strings.HasPrefix(lines[idx], prefix) {
			return "", fmt.Errorf("%s:%d: expected key %q", filePath, idx+1, key)
		}
		val := strings.TrimPrefix(lines[idx], prefix)
		if val == "" || strings.HasSuffix(val, " ") || strings.HasSuffix(val, "\t") || strings.HasPrefix(val, " ") || strings.HasPrefix(val, "\t") {
			return "", fmt.Errorf("%s:%d: invalid value for key %q", filePath, idx+1, key)
		}
		return val, nil
	}
	if !nameRe.MatchString(target) {
		return fail(1, fmt.Sprintf("invalid target name %q", target))
	}
	fmtVal, err := readKey(2, "format")
	if err != nil {
		return Calibration{}, err
	}
	if fmtVal != CalibrationFormat {
		return fail(3, fmt.Sprintf("format must be %q", CalibrationFormat))
	}
	dateVal, err := readKey(3, "date")
	if err != nil {
		return Calibration{}, err
	}
	if !calDateRe.MatchString(dateVal) {
		return fail(4, "date must match YYYY-MM-DD")
	}
	stampVal, err := readKey(4, "stamp")
	if err != nil {
		return Calibration{}, err
	}
	if !calStampRe.MatchString(stampVal) {
		return fail(5, "stamp must match YYYYMMDD-HHMMSS")
	}
	splitVal, err := readKey(5, "split")
	if err != nil {
		return Calibration{}, err
	}
	if splitVal != "cases" && splitVal != "holdout" {
		return fail(6, "split must be cases or holdout")
	}
	seedVal, err := readKey(6, "seed")
	if err != nil {
		return Calibration{}, err
	}
	if !calSeedRe.MatchString(seedVal) {
		return fail(7, "seed must match ^[A-Za-z0-9._-]{1,64}$")
	}
	subjectVal, err := readKey(7, "subject")
	if err != nil {
		return Calibration{}, err
	}
	if !calSpecIDRe.MatchString(subjectVal) {
		return fail(8, "subject must contain no whitespace")
	}
	judgeVal, err := readKey(8, "judge")
	if err != nil {
		return Calibration{}, err
	}
	if !calSpecIDRe.MatchString(judgeVal) {
		return fail(9, "judge must contain no whitespace")
	}
	graderVal, err := readKey(9, "grader")
	if err != nil {
		return Calibration{}, err
	}
	if !digestRe.MatchString(graderVal) {
		return fail(10, "grader must be 64 lowercase hex characters")
	}
	agreeVal, err := readKey(10, "agreement")
	if err != nil {
		return Calibration{}, err
	}
	agreeNumStr, ok := strings.CutSuffix(agreeVal, "/10")
	if !ok {
		return fail(11, "agreement must have form <a>/10")
	}
	agreeNum, aerr := strconv.Atoi(agreeNumStr)
	if aerr != nil || agreeNum < 0 || agreeNum > 10 || strconv.Itoa(agreeNum) != agreeNumStr {
		return fail(11, "agreement numerator must be an integer in 0..10")
	}
	if lines[11] != "" {
		return fail(12, "expected blank line before ## Revision")
	}
	if lines[12] != "## Revision" {
		return fail(13, "expected ## Revision heading")
	}
	if lines[13] != "" {
		return fail(14, "expected blank line after ## Revision")
	}

	i := 14
	var revEntries []LockEntry
	if i < len(lines) && lines[i] == "(none)" {
		i++
	} else {
		seenPaths := make(map[string]bool)
		prevPath := ""
		for ; i < len(lines) && lines[i] != ""; i++ {
			line := lines[i]
			if len(line) < 67 || line[64:66] != "  " {
				return fail(i+1, "revision entry must be '<64 hex>  <path>'")
			}
			sum, rel := line[:64], line[66:]
			if !digestRe.MatchString(sum) {
				return fail(i+1, "revision digest must be 64 lowercase hex characters")
			}
			if !validRepoRel(rel) || strings.HasSuffix(rel, "/") {
				return fail(i+1, fmt.Sprintf("invalid revision path %q", rel))
			}
			if seenPaths[rel] {
				return fail(i+1, fmt.Sprintf("duplicate revision path %q", rel))
			}
			if prevPath != "" && rel < prevPath {
				return fail(i+1, fmt.Sprintf("revision paths must be sorted (%q before %q)", prevPath, rel))
			}
			seenPaths[rel] = true
			prevPath = rel
			revEntries = append(revEntries, LockEntry{SHA256: sum, Path: rel})
		}
		if len(revEntries) == 0 {
			return fail(i+1, "revision section must list entries or (none)")
		}
	}
	if i >= len(lines) || lines[i] != "" {
		return fail(i+1, "expected blank line before ## Outputs")
	}
	i++
	if i >= len(lines) || lines[i] != "## Outputs" {
		return fail(i+1, "expected ## Outputs heading")
	}
	i++
	if i >= len(lines) || lines[i] != "" {
		return fail(i+1, "expected blank line after ## Outputs")
	}
	i++
	if i >= len(lines) || lines[i] != "| n | case | trial | owner | grader | failed |" {
		return fail(i+1, "expected outputs table header")
	}
	i++
	if i >= len(lines) || lines[i] != "|---|---|---|---|---|---|" {
		return fail(i+1, "expected outputs table separator")
	}
	i++

	rows := make([]CalibrationRow, 0, 10)
	seenPairs := make(map[string]bool, 10)
	for ; i < len(lines); i++ {
		lineNum := i + 1
		m := calRowRe.FindStringSubmatch(lines[i])
		if m == nil {
			return fail(lineNum, "malformed output row")
		}
		n, err := strconv.Atoi(m[1])
		if err != nil || n != len(rows)+1 || strconv.Itoa(n) != m[1] {
			return fail(lineNum, fmt.Sprintf("row n must be %d", len(rows)+1))
		}
		caseID := m[2]
		if !nameRe.MatchString(caseID) {
			return fail(lineNum, fmt.Sprintf("invalid case id %q", caseID))
		}
		trial, err := strconv.Atoi(m[3])
		if err != nil || trial < 1 || strconv.Itoa(trial) != m[3] {
			return fail(lineNum, fmt.Sprintf("invalid trial number %q", m[3]))
		}
		pairKey := caseID + "\x00" + m[3]
		if seenPairs[pairKey] {
			return fail(lineNum, fmt.Sprintf("duplicate (case, trial) (%s, %d)", caseID, trial))
		}
		seenPairs[pairKey] = true
		var failed []string
		if m[6] != "-" {
			parts := strings.Split(m[6], ",")
			seenFail := make(map[string]bool, len(parts))
			for _, id := range parts {
				if !calFailedRe.MatchString(id) {
					return fail(lineNum, fmt.Sprintf("invalid failed id %q", id))
				}
				if seenFail[id] {
					return fail(lineNum, fmt.Sprintf("duplicate failed id %q", id))
				}
				seenFail[id] = true
				failed = append(failed, id)
			}
		}
		rows = append(rows, CalibrationRow{
			N:      n,
			Case:   caseID,
			Trial:  trial,
			Owner:  m[4],
			Grader: m[5],
			Failed: failed,
		})
	}
	if len(rows) != 10 {
		return fail(len(lines), fmt.Sprintf("expected exactly 10 output rows, got %d", len(rows)))
	}
	cal := Calibration{
		Target:   target,
		Date:     dateVal,
		Stamp:    stampVal,
		Split:    splitVal,
		Seed:     seedVal,
		Subject:  subjectVal,
		Judge:    judgeVal,
		Grader:   graderVal,
		Revision: revEntries,
		Rows:     rows,
	}
	if gotAgree := cal.Agreement(); gotAgree != agreeNum {
		return fail(11, fmt.Sprintf("agreement %d/10 does not match rows (%d/10)", agreeNum, gotAgree))
	}
	if rendered := cal.Render(); rendered != text {
		return fail(1, "record does not match canonical rendered form")
	}
	return cal, nil
}

// ReadCalibration reads the target's record from repoRoot; nil and no error when the file does not exist.
func ReadCalibration(repoRoot, target string) (*Calibration, error) {
	rel := CalibrationPath(target)
	full := filepath.Join(repoRoot, filepath.FromSlash(rel))
	fi, err := os.Lstat(full)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", rel, err)
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("%s: symbolic link is not allowed", rel)
	}
	if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("%s: must be a regular file", rel)
	}
	data, err := os.ReadFile(full)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", rel, err)
	}
	cal, err := ParseCalibration(string(data), target, rel)
	if err != nil {
		return nil, err
	}
	return &cal, nil
}

// Stale lists what changed since c was measured, in order (grader, judge, paths); empty when c still holds.
func Stale(c Calibration, graderSHA256, judge string, rev Revision) []string {
	var changes []string
	if c.Grader != graderSHA256 {
		changes = append(changes, "grader.md changed")
	}
	if c.Judge != judge {
		changes = append(changes, fmt.Sprintf("judge %s -> %s", c.Judge, judge))
	}
	oldMap := make(map[string]string, len(c.Revision))
	for _, e := range c.Revision {
		oldMap[e.Path] = e.SHA256
	}
	nowEntries := RevisionEntries(rev)
	nowMap := make(map[string]string, len(nowEntries))
	pathSet := make(map[string]bool, len(c.Revision)+len(nowEntries))
	for _, e := range c.Revision {
		pathSet[e.Path] = true
	}
	for _, e := range nowEntries {
		nowMap[e.Path] = e.SHA256
		pathSet[e.Path] = true
	}
	paths := make([]string, 0, len(pathSet))
	for p := range pathSet {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		oldSum, inOld := oldMap[p]
		nowSum, inNow := nowMap[p]
		switch {
		case inOld && inNow && oldSum != nowSum:
			changes = append(changes, p+" changed")
		case !inOld && inNow:
			changes = append(changes, p+" added")
		case inOld && !inNow:
			changes = append(changes, p+" removed")
		}
	}
	return changes
}

// CalibrationLine is the line ./zn eval prints for one subject model (C6).
func CalibrationLine(model string, c *Calibration, readErr error, graderSHA256, judge string, rev Revision) string {
	if readErr != nil {
		return fmt.Sprintf("eval: %s: judge not calibrated (%s)", model, readErr.Error())
	}
	if c == nil {
		return fmt.Sprintf("eval: %s: judge not calibrated (no calibration record)", model)
	}
	stale := Stale(*c, graderSHA256, judge, rev)
	if len(stale) > 0 {
		return fmt.Sprintf("eval: %s: judge not calibrated (stale: %s)", model, strings.Join(stale, "; "))
	}
	a := c.Agreement()
	return fmt.Sprintf("eval: %s: judge calibrated: %d%% agreement with the owner (%d/10, %s)", model, a*10, a, c.Date)
}

// ValidSeed reports whether s matches the allowed calibration/pairwise seed syntax.
func ValidSeed(s string) bool {
	return calSeedRe.MatchString(s)
}
