package host

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"

	"znile/internal/gitx"
)

// Mode identifies how a repository stores its z-nile tracker.
type Mode string

// Supported tracker storage modes.
const (
	ModeInRepo   Mode = "in-repo"
	ModeSeparate Mode = "separate"
	ModeLocal    Mode = "local"
)

// SettingsFile represents the parsed contents of z-nile/settings.toml or .trackers/settings.toml.
type SettingsFile struct {
	Mode         Mode
	Project      string
	Gitignore    bool
	TrackHarness bool
	TestCommand  string
	// LuauSpecs is "suspended" while [gate] luau_specs = "suspended" is set (c0581: z-nile's Luau suite specs are
	// skipped by the gate), and "" otherwise. Only the owner adds or removes the line.
	LuauSpecs string
	// c0609: additional owner-controlled [gate] switches read from origin/main:z-nile/settings.toml.
	GoTestCache     string
	Mutants         string
	LessonsHarvest  string
	PreCodeApproval string
	// d0426: optional [kzone] positive integer thresholds for data.kalloc.1024.
	KzoneWarn   int64
	KzoneRefuse int64
}

// Gate switch active values (c0581, c0609).
const (
	LuauSpecsSuspended = "suspended"
	SwitchSuspended    = "suspended"
	SwitchOn           = "on"
	SwitchOff          = "off"
)

// ParseSettings parses a strict TOML subset for settings.toml and refuses unknown keys, sections, or types.
func ParseSettings(text string) (SettingsFile, error) {
	var out SettingsFile
	section := ""
	seenSections := map[string]bool{}
	seenKeys := map[string]bool{}
	seenMode := false

	for idx, rawLine := range strings.Split(text, "\n") {
		lineNo := idx + 1
		line := strings.TrimSpace(strings.TrimRight(rawLine, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			end := strings.IndexByte(line, ']')
			if end < 0 {
				return SettingsFile{}, fmt.Errorf("settings.toml line %d: unclosed table header", lineNo)
			}
			rest := strings.TrimSpace(line[end+1:])
			if rest != "" && !strings.HasPrefix(rest, "#") {
				return SettingsFile{}, fmt.Errorf("settings.toml line %d: unexpected trailing text after header", lineNo)
			}
			name := strings.TrimSpace(line[1:end])
			if name != "tracker" && name != "test" && name != "gate" && name != "kzone" {
				return SettingsFile{}, fmt.Errorf("settings.toml line %d: unknown section [%s]", lineNo, name)
			}
			if seenSections[name] {
				return SettingsFile{}, fmt.Errorf("settings.toml line %d: duplicate section [%s]", lineNo, name)
			}
			seenSections[name] = true
			section = name
			continue
		}
		if section == "" {
			return SettingsFile{}, fmt.Errorf("settings.toml line %d: key outside any [section]", lineNo)
		}
		eq := strings.IndexByte(line, '=')
		if eq < 0 {
			return SettingsFile{}, fmt.Errorf("settings.toml line %d: expected key = value", lineNo)
		}
		key := strings.TrimSpace(line[:eq])
		val := strings.TrimSpace(line[eq+1:])
		fullKey := section + "." + key
		if seenKeys[fullKey] {
			return SettingsFile{}, fmt.Errorf("settings.toml line %d: duplicate key %s", lineNo, fullKey)
		}
		seenKeys[fullKey] = true

		switch fullKey {
		case "tracker.mode":
			s, err := parseTOMLString(val, lineNo)
			if err != nil {
				return SettingsFile{}, err
			}
			switch Mode(s) {
			case ModeInRepo, ModeSeparate, ModeLocal:
				out.Mode = Mode(s)
				seenMode = true
			default:
				return SettingsFile{}, fmt.Errorf("settings.toml line %d: unknown tracker.mode %q", lineNo, s)
			}
		case "tracker.project":
			s, err := parseTOMLString(val, lineNo)
			if err != nil {
				return SettingsFile{}, err
			}
			out.Project = s
		case "tracker.gitignore":
			b, err := parseTOMLBool(val, lineNo)
			if err != nil {
				return SettingsFile{}, err
			}
			out.Gitignore = b
		case "tracker.track_harness":
			b, err := parseTOMLBool(val, lineNo)
			if err != nil {
				return SettingsFile{}, err
			}
			out.TrackHarness = b
		case "test.command":
			s, err := parseTOMLString(val, lineNo)
			if err != nil {
				return SettingsFile{}, err
			}
			out.TestCommand = s
		case "gate.luau_specs", "gate.go_test_cache", "gate.mutants", "gate.lessons_harvest", "gate.pre_code_approval":
			s, err := parseTOMLString(val, lineNo)
			if err != nil {
				return SettingsFile{}, err
			}
			want, dst := gateSwitchField(&out, fullKey)
			if s != want {
				return SettingsFile{}, fmt.Errorf("settings.toml line %d: %s must be %q, not %q", lineNo, fullKey, want, s)
			}
			*dst = s
		case "kzone.warn":
			n, err := parseTOMLPosInt(val, lineNo)
			if err != nil {
				return SettingsFile{}, err
			}
			out.KzoneWarn = n
		case "kzone.refuse":
			n, err := parseTOMLPosInt(val, lineNo)
			if err != nil {
				return SettingsFile{}, err
			}
			out.KzoneRefuse = n
		default:
			return SettingsFile{}, fmt.Errorf("settings.toml line %d: unknown key %q in [%s]", lineNo, key, section)
		}
	}
	if !seenMode {
		return SettingsFile{}, errors.New("settings.toml: missing [tracker] mode")
	}
	if out.KzoneWarn > 0 && out.KzoneRefuse > 0 && out.KzoneWarn > out.KzoneRefuse {
		return SettingsFile{}, fmt.Errorf("settings.toml: kzone.warn (%d) must not exceed kzone.refuse (%d)", out.KzoneWarn, out.KzoneRefuse)
	}
	return out, nil
}

// FormatSettings renders SettingsFile as deterministic TOML.
func FormatSettings(s SettingsFile) string {
	var b strings.Builder
	b.WriteString("[tracker]\n")
	b.WriteString("mode = ")
	b.WriteString(formatTOMLString(string(s.Mode)))
	b.WriteByte('\n')
	b.WriteString("project = ")
	b.WriteString(formatTOMLString(s.Project))
	b.WriteByte('\n')
	if s.Gitignore {
		b.WriteString("gitignore = true\n")
	} else {
		b.WriteString("gitignore = false\n")
	}
	if s.TrackHarness {
		b.WriteString("track_harness = true\n")
	}
	b.WriteString("\n[test]\n")
	b.WriteString("command = ")
	b.WriteString(formatTOMLString(s.TestCommand))
	b.WriteByte('\n')
	gateFields := []struct {
		key string
		val string
	}{
		{"luau_specs", s.LuauSpecs},
		{"go_test_cache", s.GoTestCache},
		{"mutants", s.Mutants},
		{"lessons_harvest", s.LessonsHarvest},
		{"pre_code_approval", s.PreCodeApproval},
	}
	wroteGate := false
	for _, gf := range gateFields {
		if gf.val == "" {
			continue
		}
		if !wroteGate {
			b.WriteString("\n[gate]\n")
			wroteGate = true
		}
		b.WriteString(gf.key)
		b.WriteString(" = ")
		b.WriteString(formatTOMLString(gf.val))
		b.WriteByte('\n')
	}
	if s.KzoneWarn > 0 || s.KzoneRefuse > 0 {
		b.WriteString("\n[kzone]\n")
		if s.KzoneWarn > 0 {
			b.WriteString("warn = ")
			b.WriteString(strconv.FormatInt(s.KzoneWarn, 10))
			b.WriteByte('\n')
		}
		if s.KzoneRefuse > 0 {
			b.WriteString("refuse = ")
			b.WriteString(strconv.FormatInt(s.KzoneRefuse, 10))
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func gateSwitchField(s *SettingsFile, fullKey string) (string, *string) {
	switch fullKey {
	case "gate.luau_specs":
		return LuauSpecsSuspended, &s.LuauSpecs
	case "gate.go_test_cache":
		return SwitchOn, &s.GoTestCache
	case "gate.mutants":
		return SwitchSuspended, &s.Mutants
	case "gate.lessons_harvest":
		return SwitchSuspended, &s.LessonsHarvest
	case "gate.pre_code_approval":
		return SwitchOff, &s.PreCodeApproval
	default:
		return "", nil
	}
}

// ReadOriginSettings reads [gate] switches strictly from origin/main:z-nile/settings.toml under root, never from
// the working tree. Missing origin/main or missing file resolves silently to zeroed (guarded) defaults; malformed
// TOML or invalid switch values fail closed with zeroed switches and a warning naming z-nile/settings.toml.
func ReadOriginSettings(ctx context.Context, root string, environ []string) (SettingsFile, string) {
	if ctx == nil {
		ctx = context.Background()
	}
	if root == "" {
		root = "."
	}
	gitPath, err := lookGit(environ)
	if err != nil {
		return SettingsFile{}, ""
	}
	var env []string
	if len(environ) > 0 {
		env = environ
	}
	// A command's session reads the file through its Reader (R22); a missing file is the zeroed defaults either way, and
	// anything the Reader cannot answer is read per call.
	if rd := gitx.SessionReader(ctx, gitx.ReaderOptions{Dir: root, Env: env, Timeout: gitTimeout}); rd != nil {
		obj, ok, err := rd.Read("origin/main:z-nile/settings.toml")
		switch {
		case err == nil && !ok:
			return SettingsFile{}, ""
		case err == nil && obj.Type == "blob":
			return parseOriginSettings(string(obj.Data))
		}
	}
	cctx, cancel := context.WithTimeout(ctx, gitTimeout)
	defer cancel()
	cmd := exec.CommandContext(cctx, gitPath, "-C", root, "show", "origin/main:z-nile/settings.toml")
	if len(environ) > 0 {
		cmd.Env = environ
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return SettingsFile{}, ""
	}
	return parseOriginSettings(stdout.String())
}

// parseOriginSettings parses origin/main's settings file, failing closed with a warning that names it.
func parseOriginSettings(text string) (SettingsFile, string) {
	parsed, err := ParseSettings(text)
	if err != nil {
		return SettingsFile{}, fmt.Sprintf("origin/main:z-nile/settings.toml: %v", err)
	}
	return parsed, ""
}

func formatTOMLString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			b.WriteByte(s[i])
		}
	}
	b.WriteByte('"')
	return b.String()
}

func parseTOMLBool(val string, lineNo int) (bool, error) {
	if i := strings.IndexByte(val, '#'); i >= 0 {
		val = strings.TrimSpace(val[:i])
	}
	switch val {
	case "true":
		return true, nil
	case "false":
		return false, nil
	default:
		return false, fmt.Errorf("settings.toml line %d: expected boolean true or false", lineNo)
	}
}

func parseTOMLPosInt(val string, lineNo int) (int64, error) {
	if i := strings.IndexByte(val, '#'); i >= 0 {
		val = strings.TrimSpace(val[:i])
	}
	if val == "" {
		return 0, fmt.Errorf("settings.toml line %d: expected positive integer", lineNo)
	}
	for i := 0; i < len(val); i++ {
		if val[i] < '0' || val[i] > '9' {
			return 0, fmt.Errorf("settings.toml line %d: expected positive integer, got %q", lineNo, val)
		}
	}
	n, err := strconv.ParseInt(val, 10, 64)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("settings.toml line %d: expected positive integer, got %q", lineNo, val)
	}
	return n, nil
}

func parseTOMLString(val string, lineNo int) (string, error) {
	if strings.HasPrefix(val, `"""`) || strings.HasPrefix(val, `'''`) {
		return "", fmt.Errorf("settings.toml line %d: multiline strings are not supported", lineNo)
	}
	if strings.HasPrefix(val, `"`) {
		var out strings.Builder
		closed := false
		i := 1
		for i < len(val) {
			c := val[i]
			if c == '"' {
				closed = true
				i++
				break
			}
			if c == '\\' {
				i++
				if i >= len(val) {
					return "", fmt.Errorf("settings.toml line %d: unterminated escape", lineNo)
				}
				switch val[i] {
				case '"':
					out.WriteByte('"')
				case '\\':
					out.WriteByte('\\')
				case 'n':
					out.WriteByte('\n')
				case 'r':
					out.WriteByte('\r')
				case 't':
					out.WriteByte('\t')
				default:
					return "", fmt.Errorf("settings.toml line %d: unsupported escape \\%c", lineNo, val[i])
				}
				i++
				continue
			}
			out.WriteByte(c)
			i++
		}
		if !closed {
			return "", fmt.Errorf("settings.toml line %d: unclosed string", lineNo)
		}
		rest := strings.TrimSpace(val[i:])
		if rest != "" && !strings.HasPrefix(rest, "#") {
			return "", fmt.Errorf("settings.toml line %d: unexpected trailing text", lineNo)
		}
		return out.String(), nil
	}
	if strings.HasPrefix(val, "'") {
		end := strings.IndexByte(val[1:], '\'')
		if end < 0 {
			return "", fmt.Errorf("settings.toml line %d: unclosed literal string", lineNo)
		}
		rest := strings.TrimSpace(val[1+end+1:])
		if rest != "" && !strings.HasPrefix(rest, "#") {
			return "", fmt.Errorf("settings.toml line %d: unexpected trailing text", lineNo)
		}
		return val[1 : 1+end], nil
	}
	return "", fmt.Errorf("settings.toml line %d: expected quoted string", lineNo)
}
