package host

import (
	"errors"
	"fmt"
	"strings"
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
	Mode        Mode
	Project     string
	Gitignore   bool
	TestCommand string
	// LuauSpecs is "suspended" while [gate] luau_specs = "suspended" is set (c0581: z-nile's Luau suite specs are
	// skipped by the gate), and "" otherwise. Only the owner adds or removes the line.
	LuauSpecs string
}

// LuauSpecsSuspended is the one value [gate] luau_specs takes.
const LuauSpecsSuspended = "suspended"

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
			if name != "tracker" && name != "test" && name != "gate" {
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
		case "test.command":
			s, err := parseTOMLString(val, lineNo)
			if err != nil {
				return SettingsFile{}, err
			}
			out.TestCommand = s
		case "gate.luau_specs":
			s, err := parseTOMLString(val, lineNo)
			if err != nil {
				return SettingsFile{}, err
			}
			if s != LuauSpecsSuspended {
				return SettingsFile{}, fmt.Errorf("settings.toml line %d: gate.luau_specs must be %q, not %q", lineNo, LuauSpecsSuspended, s)
			}
			out.LuauSpecs = s
		default:
			return SettingsFile{}, fmt.Errorf("settings.toml line %d: unknown key %q in [%s]", lineNo, key, section)
		}
	}
	if !seenMode {
		return SettingsFile{}, errors.New("settings.toml: missing [tracker] mode")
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
	b.WriteString("\n[test]\n")
	b.WriteString("command = ")
	b.WriteString(formatTOMLString(s.TestCommand))
	b.WriteByte('\n')
	if s.LuauSpecs != "" {
		b.WriteString("\n[gate]\n")
		b.WriteString("luau_specs = ")
		b.WriteString(formatTOMLString(s.LuauSpecs))
		b.WriteByte('\n')
	}
	return b.String()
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
