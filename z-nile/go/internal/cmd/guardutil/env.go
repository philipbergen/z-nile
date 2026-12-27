// Package guardutil provides shared domain, git trail, layer stack, model config, and session helpers for Wave A3 commands.
package guardutil

import (
	"io"
	"os"
	"regexp"
	"sort"
	"strings"

	"znile/internal/termstyle"
	"znile/internal/tty"
)

// Env carries the execution context, environment, streams, and flags for a native Go command.
type Env struct {
	RepoRoot    string
	RelCwd      string
	CallerDir   string
	Environ     []string
	Stdin       io.Reader
	Stdout      io.Writer
	Stderr      io.Writer
	AbsPaths    bool
	SkipBeat    bool
	StdinIsTTY  func() bool
	StdoutIsTTY func() bool
	ColorMode   string
}

// TermProfile returns the detected terminal styling profile for e's stdout and environment.
func (e Env) TermProfile() termstyle.Profile {
	mode, err := termstyle.ParseColorMode(e.ColorMode)
	if err != nil {
		mode = termstyle.ColorNever
	}
	return termstyle.Detect(e.Stdout, e.Environ, mode, e.StdoutIsTTY)
}

// IsTTY reports whether e's Stdin is attached to a terminal (using StdinIsTTY when set, else termios ioctl).
func (e Env) IsTTY() bool {
	if e.StdinIsTTY != nil {
		return e.StdinIsTTY()
	}
	in := e.Stdin
	if in == nil {
		in = os.Stdin
	}
	f, ok := in.(*os.File)
	if !ok {
		return false
	}
	return tty.IsTerminal(f.Fd())
}

// Normalized returns a copy of e with default RepoRoot, Stdin, Stdout, and Stderr filled in.
func (e Env) Normalized() Env {
	out := e
	if out.RepoRoot == "" {
		out.RepoRoot = "."
	}
	if out.Stdin == nil {
		out.Stdin = os.Stdin
	}
	if out.Stdout == nil {
		out.Stdout = os.Stdout
	}
	if out.Stderr == nil {
		out.Stderr = os.Stderr
	}
	return out
}

// EnvMap converts a KEY=VALUE slice into a map, keeping the first occurrence of each key (or reading os.Environ when nil).
func EnvMap(environ []string) map[string]string {
	src := environ
	if src == nil {
		src = os.Environ()
	}
	out := make(map[string]string, len(src))
	for _, kv := range src {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		if _, exists := out[k]; !exists {
			out[k] = v
		}
	}
	return out
}

// EnvHasKey reports whether key appears in environ (or os.LookupEnv when environ is nil).
func EnvHasKey(environ []string, key string) (string, bool) {
	if environ == nil {
		return os.LookupEnv(key)
	}
	prefix := key + "="
	for _, kv := range environ {
		if strings.HasPrefix(kv, prefix) {
			return kv[len(prefix):], true
		}
	}
	return "", false
}

var (
	modelIDRe         = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*(\[[A-Za-z0-9._-]+\])?$`)
	trailingBracketRe = regexp.MustCompile(`\[[A-Za-z0-9._-]+\]$`)
)

// IsModelID reports whether s matches the ledger model-ID grammar with an optional single trailing bracket context marker.
func IsModelID(s string) bool {
	return modelIDRe.MatchString(s)
}

// IsFile reports whether path exists and is a regular (non-directory) file.
func IsFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// IsDir reports whether path exists and is a directory.
func IsDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// ExtractSection returns the trimmed body of the "## <heading>" markdown section, or "(no ## <heading> section)" when absent.
func ExtractSection(text, heading string) string {
	hay := "\n" + text
	mark := "\n## " + heading
	s := strings.Index(hay, mark)
	if s < 0 {
		return "(no ## " + heading + " section)"
	}
	body := s + len(mark)
	nxt := strings.Index(hay[body:], "\n## ")
	var chunk string
	if nxt >= 0 {
		chunk = hay[body : body+nxt]
	} else {
		chunk = hay[body:]
	}
	return strings.TrimSpace(chunk)
}

// SortedKeys returns the sorted string keys of map m.
func SortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
