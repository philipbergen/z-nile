package scratch

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"znile/internal/fsx"
)

const (
	// DefaultScratchDir is the default macOS APFS scratch volume mount point.
	DefaultScratchDir = "/Volumes/zn-scratch"
	// DefaultQuota is the default APFS volume quota passed to diskutil.
	DefaultQuota = "20g"
)

// Config holds machine-local zn configuration from $XDG_CONFIG_HOME/zn/config.toml.
type Config struct {
	Dir string
}

// EnvSliceLookup adapts a KEY=VALUE environment slice to a lookup function preserving empty-value presence.
func EnvSliceLookup(env []string) func(string) (string, bool) {
	return func(key string) (string, bool) {
		var val string
		found := false
		for _, kv := range env {
			k, v, ok := strings.Cut(kv, "=")
			if ok && k == key {
				val = v
				found = true
			}
		}
		return val, found
	}
}

// ConfigPath returns the resolved machine-local config file path from envLookup, or "" if neither XDG_CONFIG_HOME nor HOME is set.
func ConfigPath(envLookup func(string) (string, bool)) string {
	if envLookup == nil {
		envLookup = os.LookupEnv
	}
	if xdg, ok := envLookup("XDG_CONFIG_HOME"); ok && xdg != "" {
		return filepath.Join(xdg, "zn", "config.toml")
	}
	if home, ok := envLookup("HOME"); ok && home != "" {
		return filepath.Join(home, ".config", "zn", "config.toml")
	}
	return ""
}

// ParseConfig parses the strict [scratch] TOML subset and rejects unknown sections, unknown keys, duplicate dir, or malformed syntax.
func ParseConfig(text, path string) (Config, error) {
	var cfg Config
	inScratch := false
	seenDir := false
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for idx, raw := range lines {
		lineNo := idx + 1
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			end := strings.IndexByte(line, ']')
			if end < 0 {
				return Config{}, fmt.Errorf("%s:%d: malformed section header", path, lineNo)
			}
			sec := strings.TrimSpace(line[1:end])
			rest := strings.TrimSpace(line[end+1:])
			if rest != "" && !strings.HasPrefix(rest, "#") {
				return Config{}, fmt.Errorf("%s:%d: unexpected trailing text after section header", path, lineNo)
			}
			if sec != "scratch" {
				return Config{}, fmt.Errorf("%s:%d: unknown section [%s]", path, lineNo, sec)
			}
			inScratch = true
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq < 0 {
			return Config{}, fmt.Errorf("%s:%d: malformed line (expected key = value)", path, lineNo)
		}
		if !inScratch {
			return Config{}, fmt.Errorf("%s:%d: key outside [scratch] section", path, lineNo)
		}
		key := strings.TrimSpace(line[:eq])
		if key != "dir" {
			return Config{}, fmt.Errorf("%s:%d: unknown key %q in [scratch]", path, lineNo, key)
		}
		if seenDir {
			return Config{}, fmt.Errorf("%s:%d: duplicate key \"dir\" in [scratch]", path, lineNo)
		}
		valPart := strings.TrimSpace(line[eq+1:])
		val, err := parseQuotedTOMLString(valPart, path, lineNo)
		if err != nil {
			return Config{}, err
		}
		seenDir = true
		cfg.Dir = val
	}
	return cfg, nil
}

func parseQuotedTOMLString(s, path string, lineNo int) (string, error) {
	if s == "" {
		return "", fmt.Errorf("%s:%d: missing value for dir", path, lineNo)
	}
	switch s[0] {
	case '"':
		var buf strings.Builder
		end := -1
		for i := 1; i < len(s); i++ {
			ch := s[i]
			if ch == '\\' {
				if i+1 >= len(s) {
					return "", fmt.Errorf("%s:%d: unclosed double-quoted string", path, lineNo)
				}
				i++
				switch s[i] {
				case '\\':
					buf.WriteByte('\\')
				case '"':
					buf.WriteByte('"')
				case 'n':
					buf.WriteByte('\n')
				case 't':
					buf.WriteByte('\t')
				case 'r':
					buf.WriteByte('\r')
				default:
					return "", fmt.Errorf("%s:%d: invalid escape \\%c", path, lineNo, s[i])
				}
				continue
			}
			if ch == '"' {
				end = i
				break
			}
			buf.WriteByte(ch)
		}
		if end < 0 {
			return "", fmt.Errorf("%s:%d: unclosed double-quoted string", path, lineNo)
		}
		rest := strings.TrimSpace(s[end+1:])
		if rest != "" && !strings.HasPrefix(rest, "#") {
			return "", fmt.Errorf("%s:%d: unexpected trailing text after string value", path, lineNo)
		}
		return buf.String(), nil
	case '\'':
		end := strings.IndexByte(s[1:], '\'')
		if end < 0 {
			return "", fmt.Errorf("%s:%d: unclosed single-quoted string", path, lineNo)
		}
		closeIdx := end + 1
		rest := strings.TrimSpace(s[closeIdx+1:])
		if rest != "" && !strings.HasPrefix(rest, "#") {
			return "", fmt.Errorf("%s:%d: unexpected trailing text after string value", path, lineNo)
		}
		return s[1:closeIdx], nil
	default:
		return "", fmt.Errorf("%s:%d: dir value must be a quoted string", path, lineNo)
	}
}

func formatTOMLString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			b.WriteString(`\\`)
		case '"':
			b.WriteString(`\"`)
		case '\n':
			b.WriteString(`\n`)
		case '\t':
			b.WriteString(`\t`)
		case '\r':
			b.WriteString(`\r`)
		default:
			b.WriteByte(s[i])
		}
	}
	b.WriteByte('"')
	return b.String()
}

// FormatConfig renders Config as deterministic TOML.
func FormatConfig(cfg Config) string {
	return fmt.Sprintf("# Machine-local zn configuration (never committed to git).\n[scratch]\ndir = %s\n", formatTOMLString(cfg.Dir))
}

func checkConfigDirNotSymlink(dir string) error {
	info, err := os.Lstat(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("scratch config: lstat %s: %w", dir, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("scratch config: %s is a symlink; refusing", dir)
	}
	if !info.IsDir() {
		return fmt.Errorf("scratch config: %s is not a directory; refusing", dir)
	}
	return nil
}

// LoadConfig reads and parses ConfigPath symlink-safely; missing files return (Config{}, path, nil).
func LoadConfig(envLookup func(string) (string, bool)) (Config, string, error) {
	path := ConfigPath(envLookup)
	if path == "" {
		return Config{}, "", nil
	}
	if err := checkConfigDirNotSymlink(filepath.Dir(path)); err != nil {
		return Config{}, path, err
	}
	info, err := os.Lstat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Config{}, path, nil
		}
		return Config{}, path, fmt.Errorf("scratch config: lstat %s: %w", path, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return Config{}, path, fmt.Errorf("scratch config: %s is a symlink; refusing", path)
	}
	if info.IsDir() {
		return Config{}, path, fmt.Errorf("scratch config: %s is a directory; refusing", path)
	}
	if !info.Mode().IsRegular() {
		return Config{}, path, fmt.Errorf("scratch config: %s is not a regular file; refusing", path)
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return Config{}, path, fmt.Errorf("scratch config: open %s: %w", path, err)
	}
	data, rerr := io.ReadAll(f)
	cerr := f.Close()
	if rerr != nil {
		return Config{}, path, fmt.Errorf("scratch config: read %s: %w", path, rerr)
	}
	if cerr != nil {
		return Config{}, path, fmt.Errorf("scratch config: close %s: %w", path, cerr)
	}
	cfg, err := ParseConfig(string(data), path)
	if err != nil {
		return Config{}, path, err
	}
	return cfg, path, nil
}

// WriteConfig atomically writes cfg to ConfigPath via fsx.ReplaceFile, refusing symlinked zn/ dirs or config files.
func WriteConfig(envLookup func(string) (string, bool), cfg Config) (string, error) {
	path := ConfigPath(envLookup)
	if path == "" {
		return "", errors.New("scratch config: neither XDG_CONFIG_HOME nor HOME is set")
	}
	dir := filepath.Dir(path)
	if err := checkConfigDirNotSymlink(dir); err != nil {
		return path, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return path, fmt.Errorf("scratch config: mkdir %s: %w", dir, err)
	}
	if err := checkConfigDirNotSymlink(dir); err != nil {
		return path, err
	}
	if info, err := os.Lstat(path); err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return path, fmt.Errorf("scratch config: %s is a symlink; refusing", path)
		}
		if info.IsDir() {
			return path, fmt.Errorf("scratch config: %s is a directory; refusing", path)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return path, fmt.Errorf("scratch config: lstat %s: %w", path, err)
	}
	if err := fsx.ReplaceFile(path, []byte(FormatConfig(cfg)), 0o644); err != nil {
		return path, fmt.Errorf("scratch config: write %s: %w", path, err)
	}
	return path, nil
}

// ResolveDir resolves the effective scratch directory and source ("env", "config", or "unset") following R5.
func ResolveDir(envLookup func(string) (string, bool)) (dir string, source string, err error) {
	if envLookup == nil {
		envLookup = os.LookupEnv
	}
	if v, ok := envLookup("ZN_SCRATCH_DIR"); ok {
		if v != "" {
			return v, "env", nil
		}
		return "", "unset", nil
	}
	if v, _ := envLookup("PICKMAN_TEST_JAIL"); v != "" {
		return "", "unset", nil
	}
	if v, _ := envLookup("PICKMAN_FENCE_SPECS"); v == "1" {
		return "", "unset", nil
	}
	cfg, _, err := LoadConfig(envLookup)
	if err != nil {
		return "", "unset", err
	}
	if cfg.Dir != "" {
		return cfg.Dir, "config", nil
	}
	return "", "unset", nil
}
