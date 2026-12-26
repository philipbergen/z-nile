package trackerfmt

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// DoneCheckDigestEdit describes one changed 64-hex digest assignment line in a done check.sh.
type DoneCheckDigestEdit struct {
	Var    string
	OldHex string
	NewHex string
}

// DoneCheckDigestInput supplies the base/tip script text and tip file bytes needed to verify a done check.sh digest update.
type DoneCheckDigestInput struct {
	IssueID       string
	Path          string
	Home          string
	BaseText      string
	TipText       string
	HasBase       bool
	HasTip        bool
	ChangedFiles  map[string]bool
	TipFileBytes  map[string][]byte
	TipFileExists map[string]bool
}

const maskedDigestPipeline = `cat "$@" | sed -E "s|[fdcR][0-9]{4}|ID|g" | shasum -a 256 | cut -d" " -f1`

var (
	digestIDMaskRe      = regexp.MustCompile(`[fdcR][0-9]{4}`)
	digestAssignRe      = regexp.MustCompile(`^([A-Z][A-Z0-9_]*)=([0-9a-f]{64})$`)
	digestFuncHeaderRe  = regexp.MustCompile(`^[ \t]*([A-Za-z_][A-Za-z0-9_]*)[ \t]*\(\)[ \t]*\{`)
	digestCleanRelRe    = regexp.MustCompile(`^[A-Za-z0-9._/-]+$`)
	digestDollarAArgRe  = regexp.MustCompile(`^"\$A/([A-Za-z0-9._/-]+)"$`)
	digestCheckPrefixRe = regexp.MustCompile(`^check[ \t]+"(?:[^"\\]|\\.)*"[ \t]+`)
	digestOrReturnRe    = regexp.MustCompile(`[ \t]+\|\|[ \t]+return[ \t]+1$`)
	digestAndIdentRe    = regexp.MustCompile(`[ \t]+&&[ \t]+[A-Za-z_][A-Za-z0-9_]*$`)
	digestPinnedLocalRe = regexp.MustCompile(`^local[ \t]+want=\$1[ \t]+file=\$2(?:[ \t]+ac=\$3)?[ \t]+got$`)
	digestGotAssignRe   = regexp.MustCompile(`^got=\$\((.*)\)$`)
	digestPinnedCmdRe   = regexp.MustCompile(`^digest[ \t]+"\$file"((?:[ \t]+"\$A/[A-Za-z0-9._/-]+")*)$`)
	digestInlineCatRe   = regexp.MustCompile(`^cat[ \t]+"\$file"((?:[ \t]+"\$A/[A-Za-z0-9._/-]+")*)[ \t]*\|[ \t]*sed -E "s\|\[fdcR\]\[0-9\]\{4\}\|ID\|g"[ \t]*\|[ \t]*shasum -a 256[ \t]*\|[ \t]*cut -d" " -f1$`)
	digestKnownHelpers  = map[string]bool{"digest": true, "pinned": true, "same": true, "gotest": true}
)

// MaskedSHA256 concatenates files in order, masks tracker IDs as ID, and returns lowercase SHA-256 hex.
func MaskedSHA256(files [][]byte) string {
	var buf []byte
	for _, f := range files {
		buf = append(buf, f...)
	}
	masked := digestIDMaskRe.ReplaceAll(buf, []byte("ID"))
	sum := sha256.Sum256(masked)
	return hex.EncodeToString(sum[:])
}

// DiffDoneCheckDigests returns digest-only edits between baseText and tipText, failing closed on any other change.
func DiffDoneCheckDigests(baseText, tipText string) ([]DoneCheckDigestEdit, string) {
	baseLines := strings.Split(baseText, "\n")
	tipLines := strings.Split(tipText, "\n")
	if len(baseLines) != len(tipLines) {
		return nil, "non-digest line edit: line count changed"
	}
	baseSeen := make(map[string]int)
	for _, line := range baseLines {
		if m := digestAssignRe.FindStringSubmatch(line); m != nil {
			baseSeen[m[1]]++
			if baseSeen[m[1]] > 1 {
				return nil, fmt.Sprintf("duplicate digest variable %s in base check.sh", m[1])
			}
		}
	}
	tipSeen := make(map[string]int)
	for _, line := range tipLines {
		if m := digestAssignRe.FindStringSubmatch(line); m != nil {
			tipSeen[m[1]]++
			if tipSeen[m[1]] > 1 {
				return nil, fmt.Sprintf("duplicate digest variable %s in tip check.sh", m[1])
			}
		}
	}
	var edits []DoneCheckDigestEdit
	for i := range baseLines {
		if baseLines[i] == tipLines[i] {
			continue
		}
		bm := digestAssignRe.FindStringSubmatch(baseLines[i])
		tm := digestAssignRe.FindStringSubmatch(tipLines[i])
		if bm == nil || tm == nil {
			return nil, fmt.Sprintf("non-digest line edit at line %d", i+1)
		}
		if bm[1] != tm[1] {
			return nil, fmt.Sprintf("non-digest line edit: digest variable renamed from %s to %s at line %d", bm[1], tm[1], i+1)
		}
		edits = append(edits, DoneCheckDigestEdit{
			Var:    bm[1],
			OldHex: bm[2],
			NewHex: tm[2],
		})
	}
	if len(edits) == 0 {
		return nil, "non-digest line edit: no digest assignment changed"
	}
	return edits, ""
}

func isCleanDigestRelPath(p string) bool {
	if p == "" || !digestCleanRelRe.MatchString(p) {
		return false
	}
	for _, part := range strings.Split(p, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}

func normShellWS(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func nonCommentShellLines(body string) []string {
	var out []string
	for _, raw := range strings.Split(body, "\n") {
		trim := strings.TrimSpace(raw)
		if trim == "" || strings.HasPrefix(trim, "#") {
			continue
		}
		out = append(out, trim)
	}
	return out
}

func isShellCommentStart(s string, i int) bool {
	if s[i] != '#' {
		return false
	}
	if i == 0 {
		return true
	}
	prev := s[i-1]
	return prev == ' ' || prev == '\t' || prev == '\n' || prev == ';' || prev == '(' || prev == ')' || prev == '|' || prev == '&'
}

const (
	shellBrace = iota
	shellSingle
	shellDouble
	shellCmdSubst
)

type shellCtx struct {
	kind  int
	depth int
}

// extractShellHelpers extracts top-level shell helper bodies with brace, quote, $(...), escape, and comment tracking.
func extractShellHelpers(script string) (map[string]string, string) {
	helpers := make(map[string]string)
	n := len(script)
	i := 0
	for i < n {
		lineStart := i
		lineEnd := strings.IndexByte(script[i:], '\n')
		if lineEnd < 0 {
			lineEnd = n
		} else {
			lineEnd += i
		}
		line := script[lineStart:lineEnd]
		m := digestFuncHeaderRe.FindStringSubmatchIndex(line)
		if m == nil {
			i = lineEnd
			if i < n && script[i] == '\n' {
				i++
			}
			continue
		}
		name := line[m[2]:m[3]]
		openIdx := lineStart + m[1] - 1
		bodyStart := openIdx + 1
		stack := []shellCtx{{kind: shellBrace, depth: 1}}
		escaped := false
		j := bodyStart
		for j < n && len(stack) > 0 {
			ch := script[j]
			top := &stack[len(stack)-1]
			switch top.kind {
			case shellSingle:
				if ch == '\'' {
					stack = stack[:len(stack)-1]
				}
				j++
			case shellDouble:
				if escaped {
					escaped = false
					j++
					continue
				}
				if ch == '\\' {
					escaped = true
					j++
					continue
				}
				if ch == '"' {
					stack = stack[:len(stack)-1]
					j++
					continue
				}
				if ch == '$' && j+1 < n && script[j+1] == '(' {
					stack = append(stack, shellCtx{kind: shellCmdSubst, depth: 1})
					j += 2
					continue
				}
				j++
			default: // shellBrace or shellCmdSubst
				if escaped {
					escaped = false
					j++
					continue
				}
				if ch == '\\' {
					escaped = true
					j++
					continue
				}
				if ch == '\'' {
					stack = append(stack, shellCtx{kind: shellSingle})
					j++
					continue
				}
				if ch == '"' {
					stack = append(stack, shellCtx{kind: shellDouble})
					j++
					continue
				}
				if isShellCommentStart(script, j) {
					nl := strings.IndexByte(script[j:], '\n')
					if nl < 0 {
						j = n
					} else {
						j += nl
					}
					continue
				}
				if ch == '$' && j+1 < n && script[j+1] == '(' {
					stack = append(stack, shellCtx{kind: shellCmdSubst, depth: 1})
					j += 2
					continue
				}
				if top.kind == shellCmdSubst {
					if ch == '(' {
						top.depth++
					} else if ch == ')' {
						top.depth--
						if top.depth == 0 {
							stack = stack[:len(stack)-1]
						}
					}
					j++
					continue
				}
				if ch == '{' {
					top.depth++
				} else if ch == '}' {
					top.depth--
					if top.depth == 0 {
						stack = stack[:len(stack)-1]
						if len(stack) == 0 {
							break
						}
					}
				}
				j++
			}
		}
		if len(stack) != 0 || escaped {
			return nil, fmt.Sprintf("unclosed quote or brace in helper %s()", name)
		}
		body := script[bodyStart:j]
		afterEnd := strings.IndexByte(script[j+1:], '\n')
		var after string
		if afterEnd < 0 {
			after = script[j+1:]
			i = n
		} else {
			after = script[j+1 : j+1+afterEnd]
			i = j + 1 + afterEnd + 1
		}
		afterTrim := strings.TrimSpace(after)
		if afterTrim != "" && !strings.HasPrefix(afterTrim, "#") {
			if digestKnownHelpers[name] {
				return nil, fmt.Sprintf("unexpected trailing text after helper %s()", name)
			}
			continue
		}
		if digestKnownHelpers[name] {
			if _, exists := helpers[name]; exists {
				return nil, fmt.Sprintf("duplicate helper function %s()", name)
			}
			helpers[name] = body
		}
	}
	return helpers, ""
}

func validateDigestHelper(helpers map[string]string) string {
	body, ok := helpers["digest"]
	if !ok {
		return "missing digest() helper"
	}
	lines := nonCommentShellLines(body)
	if len(lines) == 0 {
		return "empty digest() helper"
	}
	joined := normShellWS(strings.TrimSuffix(strings.Join(lines, " "), ";"))
	if joined != maskedDigestPipeline {
		return "digest() helper does not match standard masked SHA-256 pipeline"
	}
	return ""
}

func parseDollarAArgs(raw string) ([]string, string) {
	fields := strings.Fields(raw)
	out := make([]string, 0, len(fields))
	for _, tok := range fields {
		m := digestDollarAArgRe.FindStringSubmatch(tok)
		if m == nil {
			return nil, fmt.Sprintf("unsupported digest argument %q", tok)
		}
		if !isCleanDigestRelPath(m[1]) {
			return nil, fmt.Sprintf("invalid digest target path %q", m[1])
		}
		out = append(out, m[1])
	}
	return out, ""
}

func validateSameHelper(helpers map[string]string) string {
	if why := validateDigestHelper(helpers); why != "" {
		return why
	}
	body, ok := helpers["same"]
	if !ok {
		return "missing same() helper"
	}
	hasLocal := false
	hasShift := false
	hasCheck := false
	gotCount := 0
	for _, line := range nonCommentShellLines(body) {
		norm := normShellWS(line)
		switch {
		case norm == "local want=$1 got":
			hasLocal = true
		case norm == "shift":
			hasShift = true
		case norm == `got=$(digest "$@")`:
			gotCount++
		case norm == `[[ $got == "$want" ]] && return 0`:
			hasCheck = true
		case strings.HasPrefix(norm, "echo ") && strings.HasSuffix(norm, ">&2"):
		case norm == "return 1":
		default:
			return fmt.Sprintf("unrecognized line in same(): %q", norm)
		}
	}
	if !hasLocal || !hasShift || gotCount != 1 || !hasCheck {
		return "same() helper does not match standard masked digest check"
	}
	return ""
}

func validateGotestHelper(helpers map[string]string) string {
	if why := validateSameHelper(helpers); why != "" {
		return why
	}
	body, ok := helpers["gotest"]
	if !ok {
		return "missing gotest() helper"
	}
	sameCalls := 0
	for _, line := range nonCommentShellLines(body) {
		norm := normShellWS(line)
		if strings.Contains(norm, "digest ") || strings.Contains(norm, "digest(") {
			return "gotest() helper must delegate through same()"
		}
		if strings.Contains(norm, "same ") {
			if norm != `same "$1" "$A/$2" || return 1` {
				return fmt.Sprintf("gotest() helper has unrecognized same call: %q", norm)
			}
			sameCalls++
		}
	}
	if sameCalls != 1 {
		return "gotest() helper must call same \"$1\" \"$A/$2\" || return 1 once"
	}
	return ""
}

func validatePinnedHelper(helpers map[string]string) ([]string, string) {
	body, ok := helpers["pinned"]
	if !ok {
		return nil, "missing pinned() helper"
	}
	hasLocal := false
	hasCheck := false
	gotCount := 0
	var extras []string
	for _, line := range nonCommentShellLines(body) {
		norm := normShellWS(line)
		if digestPinnedLocalRe.MatchString(norm) {
			hasLocal = true
			continue
		}
		if m := digestGotAssignRe.FindStringSubmatch(norm); m != nil {
			gotCount++
			inner := m[1]
			if dm := digestPinnedCmdRe.FindStringSubmatch(inner); dm != nil {
				if why := validateDigestHelper(helpers); why != "" {
					return nil, why
				}
				parsed, perr := parseDollarAArgs(dm[1])
				if perr != "" {
					return nil, perr
				}
				extras = parsed
			} else if cm := digestInlineCatRe.FindStringSubmatch(inner); cm != nil {
				parsed, perr := parseDollarAArgs(cm[1])
				if perr != "" {
					return nil, perr
				}
				extras = parsed
			} else {
				return nil, fmt.Sprintf("pinned() helper has unrecognized digest command: %q", inner)
			}
			continue
		}
		if strings.HasPrefix(norm, "echo ") && strings.HasSuffix(norm, ">&2") && !strings.Contains(norm, "$(") && !strings.Contains(norm, "`") {
			continue
		}
		if strings.Contains(norm, "want=") || strings.Contains(norm, "file=") || strings.Contains(norm, "got=") {
			return nil, fmt.Sprintf("pinned() helper has unexpected assignment: %q", norm)
		}
		if strings.Contains(norm, "digest ") || strings.Contains(norm, "cat ") {
			return nil, fmt.Sprintf("pinned() helper has unexpected digest or cat command: %q", norm)
		}
		if norm == `[[ $got == "$want" ]] || return 1` || norm == `if [[ $got != "$want" ]]; then` {
			hasCheck = true
		}
	}
	if !hasLocal || gotCount != 1 || !hasCheck {
		return nil, "pinned() helper does not match standard masked digest check"
	}
	return extras, ""
}

func stripCallAffixes(line string) string {
	s := strings.TrimSpace(line)
	if m := digestCheckPrefixRe.FindStringIndex(s); m != nil {
		s = s[m[1]:]
	}
	if m := digestOrReturnRe.FindStringIndex(s); m != nil {
		s = s[:m[0]]
	} else if m := digestAndIdentRe.FindStringIndex(s); m != nil {
		s = s[:m[0]]
	}
	return strings.TrimSpace(s)
}

// ResolveDigestTargets parses scriptText and returns the ordered repo-relative files hashed by varName, failing closed on ambiguity.
func ResolveDigestTargets(scriptText, issueID, home, varName string) ([]string, string) {
	if issueID == "" || !isCleanDigestRelPath(issueID) || strings.Contains(issueID, "/") {
		return nil, fmt.Sprintf("invalid issue id %q for digest resolution", issueID)
	}
	if varName == "" {
		return nil, "empty digest variable name"
	}
	wantA := `[[ -d $A ]] || A="$PWD/tests/acceptance/` + issueID + `"`
	foundA := false
	for _, line := range nonCommentShellLines(scriptText) {
		if normShellWS(line) == wantA {
			foundA = true
			break
		}
	}
	if !foundA {
		return nil, fmt.Sprintf("missing standard acceptance path fallback for %s", issueID)
	}
	helpers, hErr := extractShellHelpers(scriptText)
	if hErr != "" {
		return nil, hErr
	}

	qVar := regexp.QuoteMeta(varName)
	varRefRe := regexp.MustCompile(`\$(?:` + qVar + `(?:[^A-Za-z0-9_]|$)|\{` + qVar + `\})`)
	quotedVar := `"\$(?:` + qVar + `|\{` + qVar + `\})"`
	pinnedCallRe := regexp.MustCompile(`^pinned[ \t]+` + quotedVar + `[ \t]+"\$A/([A-Za-z0-9._/-]+)"[ \t]+([A-Za-z0-9_.-]+)$`)
	sameCallRe := regexp.MustCompile(`^same[ \t]+` + quotedVar + `((?:[ \t]+"\$A/[A-Za-z0-9._/-]+")+)$`)
	gotestCallRe := regexp.MustCompile(`^gotest[ \t]+` + quotedVar + `[ \t]+([A-Za-z0-9._/-]+)[ \t]+([A-Za-z0-9._/-]+)(?:[ \t]+(?:'[A-Za-z0-9^$._|()\[\]\\?*+-]+'|[A-Za-z0-9._/-]+))*$`)

	var resolved []string
	refs := 0
	for idx, rawLine := range strings.Split(scriptText, "\n") {
		trim := strings.TrimSpace(rawLine)
		if trim == "" || strings.HasPrefix(trim, "#") {
			continue
		}
		if am := digestAssignRe.FindStringSubmatch(rawLine); am != nil && am[1] == varName {
			continue
		}
		if !varRefRe.MatchString(rawLine) {
			continue
		}
		refs++
		core := stripCallAffixes(rawLine)
		var callFiles []string
		switch {
		case pinnedCallRe.MatchString(core):
			extras, pErr := validatePinnedHelper(helpers)
			if pErr != "" {
				return nil, pErr
			}
			m := pinnedCallRe.FindStringSubmatch(core)
			callFiles = append([]string{m[1]}, extras...)
		case sameCallRe.MatchString(core):
			if sErr := validateSameHelper(helpers); sErr != "" {
				return nil, sErr
			}
			m := sameCallRe.FindStringSubmatch(core)
			parsed, pErr := parseDollarAArgs(m[1])
			if pErr != "" {
				return nil, pErr
			}
			callFiles = parsed
		case gotestCallRe.MatchString(core):
			if gErr := validateGotestHelper(helpers); gErr != "" {
				return nil, gErr
			}
			m := gotestCallRe.FindStringSubmatch(core)
			callFiles = []string{m[1]}
		default:
			return nil, fmt.Sprintf("unrecognized digest reference to $%s at line %d", varName, idx+1)
		}
		if len(callFiles) == 0 {
			return nil, fmt.Sprintf("digest variable %s resolves to zero files at line %d", varName, idx+1)
		}
		for _, f := range callFiles {
			if !isCleanDigestRelPath(f) {
				return nil, fmt.Sprintf("invalid digest target path %q for %s", f, varName)
			}
		}
		if resolved == nil {
			resolved = callFiles
		} else if !slices.Equal(resolved, callFiles) {
			return nil, fmt.Sprintf("conflicting target lists for digest variable %s at line %d", varName, idx+1)
		}
	}
	if refs == 0 {
		return nil, fmt.Sprintf("digest variable %s is never referenced by a recognized helper", varName)
	}
	prefix := "tests/acceptance/" + issueID + "/"
	if home != "" && home != "." {
		prefix = home + "/" + prefix
	}
	out := make([]string, len(resolved))
	for i, f := range resolved {
		out[i] = prefix + f
	}
	return out, ""
}

// ValidateDoneCheckDigest verifies that a done check.sh edit updates only valid, changed, declared masked SHA-256 digests.
func ValidateDoneCheckDigest(in DoneCheckDigestInput, declaringOverrides []Overrides) string {
	if !in.HasBase || !in.HasTip {
		return fmt.Sprintf("missing base or tip content for %s", in.Path)
	}
	edits, diffErr := DiffDoneCheckDigests(in.BaseText, in.TipText)
	if diffErr != "" {
		return diffErr
	}
	for _, edit := range edits {
		targets, resErr := ResolveDigestTargets(in.BaseText, in.IssueID, in.Home, edit.Var)
		if resErr != "" {
			return resErr
		}
		var changedTargets []string
		files := make([][]byte, len(targets))
		for i, p := range targets {
			if !in.TipFileExists[p] {
				return fmt.Sprintf("file %s hashed by %s does not exist at tip", p, edit.Var)
			}
			files[i] = in.TipFileBytes[p]
			if in.ChangedFiles[p] {
				changedTargets = append(changedTargets, p)
			}
		}
		if len(changedTargets) == 0 {
			return fmt.Sprintf("none of the files hashed by %s changed (unchanged)", edit.Var)
		}
		for _, p := range changedTargets {
			homeRel := p
			if in.Home != "" && in.Home != "." {
				homeRel = strings.TrimPrefix(p, in.Home+"/")
			}
			declared := false
			for _, ov := range declaringOverrides {
				if ov.HasPathToken(p) || ov.HasPathToken(homeRel) {
					declared = true
					break
				}
			}
			if !declared {
				return fmt.Sprintf("changed file %s hashed by %s is not declared in any target chore's Overrides:", p, edit.Var)
			}
		}
		if got := MaskedSHA256(files); got != edit.NewHex {
			return fmt.Sprintf("digest mismatch for %s in %s: got %s, want %s", edit.Var, in.Path, got, edit.NewHex)
		}
	}
	return ""
}
