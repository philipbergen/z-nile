package setup

import (
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"znile/internal/host"
)

// Mode identifies how a repository stores its z-nile tracker.
type Mode = host.Mode

// Supported tracker modes re-exported from host.
const (
	ModeInRepo   = host.ModeInRepo
	ModeSeparate = host.ModeSeparate
	ModeLocal    = host.ModeLocal
)

// SettingsFile represents the parsed settings.toml contents.
type SettingsFile = host.SettingsFile

// ParseSettings parses a strict TOML subset for settings.toml.
func ParseSettings(text string) (SettingsFile, error) {
	return host.ParseSettings(text)
}

// FormatSettings formats SettingsFile as TOML.
func FormatSettings(s SettingsFile) string {
	return host.FormatSettings(s)
}

// ValidateWebhookURL checks that raw is empty or an https:// URL with a host and no whitespace or control bytes.
func ValidateWebhookURL(raw string) error {
	if raw == "" {
		return nil
	}
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if c < 0x20 || c == 0x7f || c == ' ' || c == '\t' || c == '\n' || c == '\r' {
			return errors.New("webhook_url must not contain whitespace or control characters")
		}
	}
	u, err := url.Parse(raw)
	if err != nil {
		return errors.New("webhook_url is not a valid URL")
	}
	if u.Scheme != "https" || u.Host == "" || u.Hostname() == "" {
		return errors.New("webhook_url must use https:// with a non-empty host")
	}
	return nil
}

// FormatNotifyTOML formats notify.toml containing only webhook_url.
func FormatNotifyTOML(webhookURL string) string {
	return "webhook_url = " + quoteTOML(webhookURL) + "\n"
}

func quoteTOML(s string) string {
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

func parseNotifyQuotedValue(val string, lineNo int) (string, error) {
	if strings.HasPrefix(val, `"""`) || strings.HasPrefix(val, `'''`) {
		return "", fmt.Errorf("notify.toml line %d: multiline strings are not supported", lineNo)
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
					return "", fmt.Errorf("notify.toml line %d: unterminated escape", lineNo)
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
					return "", fmt.Errorf("notify.toml line %d: unsupported escape \\%c", lineNo, val[i])
				}
				i++
				continue
			}
			out.WriteByte(c)
			i++
		}
		if !closed {
			return "", fmt.Errorf("notify.toml line %d: unclosed string", lineNo)
		}
		rest := strings.TrimSpace(val[i:])
		if rest != "" && !strings.HasPrefix(rest, "#") {
			return "", fmt.Errorf("notify.toml line %d: unexpected trailing text", lineNo)
		}
		return out.String(), nil
	}
	if strings.HasPrefix(val, "'") {
		end := strings.IndexByte(val[1:], '\'')
		if end < 0 {
			return "", fmt.Errorf("notify.toml line %d: unclosed literal string", lineNo)
		}
		rest := strings.TrimSpace(val[1+end+1:])
		if rest != "" && !strings.HasPrefix(rest, "#") {
			return "", fmt.Errorf("notify.toml line %d: unexpected trailing text", lineNo)
		}
		return val[1 : 1+end], nil
	}
	return "", fmt.Errorf("notify.toml line %d: webhook_url must be a quoted string", lineNo)
}

// ParseNotifyTOML parses a strict notify.toml subset containing a single https:// webhook_url key.
func ParseNotifyTOML(text string) (string, error) {
	seenURL := false
	var rawURL string
	for idx, rawLine := range strings.Split(text, "\n") {
		lineNo := idx + 1
		line := strings.TrimSpace(strings.TrimRight(rawLine, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			return "", fmt.Errorf("notify.toml line %d: table headers are not supported", lineNo)
		}
		eq := strings.IndexByte(line, '=')
		if eq < 0 {
			return "", fmt.Errorf("notify.toml line %d: expected key = value", lineNo)
		}
		key := strings.TrimSpace(line[:eq])
		val := strings.TrimSpace(line[eq+1:])
		if key != "webhook_url" {
			return "", fmt.Errorf("notify.toml line %d: unknown key %q", lineNo, key)
		}
		if seenURL {
			return "", fmt.Errorf("notify.toml line %d: duplicate webhook_url", lineNo)
		}
		parsed, err := parseNotifyQuotedValue(val, lineNo)
		if err != nil {
			return "", err
		}
		seenURL = true
		rawURL = parsed
	}
	if !seenURL {
		return "", errors.New("notify.toml: missing webhook_url")
	}
	if err := ValidateWebhookURL(rawURL); err != nil {
		return "", fmt.Errorf("notify.toml: %w", err)
	}
	return rawURL, nil
}

// ReadWebhookURL reads webhook_url strictly from <liveDir>/notify.toml when present.
func ReadWebhookURL(liveDir string) (string, error) {
	if liveDir == "" {
		return "", nil
	}
	p := filepath.Join(liveDir, "notify.toml")
	b, exists, err := readRegularCapped(p, 64<<10)
	if err != nil || !exists {
		return "", err
	}
	u, err := ParseNotifyTOML(string(b))
	if err != nil {
		return "", fmt.Errorf("%s: %w", p, err)
	}
	return u, nil
}

func unquoteSimpleTOML(val string) string {
	if len(val) < 2 {
		return val
	}
	q := val[0]
	if q == '\'' {
		if end := strings.IndexByte(val[1:], '\''); end >= 0 {
			return val[1 : 1+end]
		}
		return val
	}
	var out strings.Builder
	for i := 1; i < len(val); i++ {
		if val[i] == '"' {
			return out.String()
		}
		if val[i] == '\\' && i+1 < len(val) {
			i++
			switch val[i] {
			case '"', '\\':
				out.WriteByte(val[i])
			case 'n':
				out.WriteByte('\n')
			case 'r':
				out.WriteByte('\r')
			case 't':
				out.WriteByte('\t')
			default:
				out.WriteByte(val[i])
			}
			continue
		}
		out.WriteByte(val[i])
	}
	return out.String()
}

func readRegularCapped(path string, capBytes int64) ([]byte, bool, error) {
	st, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		return nil, true, err
	}
	if st.Mode()&os.ModeSymlink != 0 || !st.Mode().IsRegular() {
		return nil, true, fmt.Errorf("%s is not a regular file", path)
	}
	if st.Size() > capBytes {
		return nil, true, fmt.Errorf("%s exceeds %d bytes", path, capBytes)
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, true, err
	}
	defer f.Close()
	fst, err := f.Stat()
	if err != nil || !fst.Mode().IsRegular() || fst.Size() > capBytes {
		return nil, true, fmt.Errorf("%s is not a regular file within size limit", path)
	}
	b, err := io.ReadAll(io.LimitReader(f, capBytes+1))
	if err != nil {
		return nil, true, err
	}
	if int64(len(b)) > capBytes {
		return nil, true, fmt.Errorf("%s exceeds %d bytes", path, capBytes)
	}
	return b, true, nil
}
