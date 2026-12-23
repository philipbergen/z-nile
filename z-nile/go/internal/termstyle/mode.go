// Package termstyle detects terminal capabilities and renders ANSI colors, tables, bars, and OSC 8 hyperlinks.
package termstyle

import (
	"fmt"
	"io"
	"os"
	"runtime"
	"strconv"
	"strings"
)

// ColorMode controls whether terminal color and layout styling are enabled.
type ColorMode string

const (
	// ColorAuto enables styling only when stdout is a terminal and NO_COLOR/TERM=dumb do not suppress it.
	ColorAuto ColorMode = "auto"
	// ColorAlways forces styling and layout even when stdout is piped or NO_COLOR is set.
	ColorAlways ColorMode = "always"
	// ColorNever disables all styling and layout.
	ColorNever ColorMode = "never"
)

// Profile describes the detected terminal capabilities for one command invocation.
type Profile struct {
	Color      bool
	Layout     bool
	Unicode    bool
	Hyperlinks bool
	TrueColor  bool
	Width      int
	Mode       ColorMode
}

// ParseColorMode validates and normalizes a --color flag value (auto, always, or never).
func ParseColorMode(raw string) (ColorMode, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "auto":
		return ColorAuto, nil
	case "always":
		return ColorAlways, nil
	case "never":
		return ColorNever, nil
	default:
		return "", fmt.Errorf("invalid --color value %q (expected auto, always, or never)", raw)
	}
}

// ExtractColorFlag removes --no-color and --color[=]<mode> flags before "--" and returns the remaining args.
func ExtractColorFlag(args []string) (rest []string, mode ColorMode, err error) {
	mode = ColorAuto
	rest = make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			rest = append(rest, args[i:]...)
			break
		}
		if a == "--no-color" {
			mode = ColorNever
			continue
		}
		if val, ok := strings.CutPrefix(a, "--color="); ok {
			m, perr := ParseColorMode(val)
			if perr != nil {
				return nil, "", perr
			}
			mode = m
			continue
		}
		if a == "--color" {
			if i+1 >= len(args) {
				return nil, "", fmt.Errorf("--color requires a value (auto, always, or never)")
			}
			m, perr := ParseColorMode(args[i+1])
			if perr != nil {
				return nil, "", perr
			}
			mode = m
			i++
			continue
		}
		rest = append(rest, a)
	}
	return rest, mode, nil
}

func envLookup(env []string, key string) string {
	prefix := key + "="
	for _, kv := range env {
		if strings.HasPrefix(kv, prefix) {
			return kv[len(prefix):]
		}
	}
	return ""
}

func isUTF8Locale(env []string) bool {
	for _, k := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		v := envLookup(env, k)
		if v == "" {
			continue
		}
		low := strings.ToLower(v)
		return strings.Contains(low, "utf-8") || strings.Contains(low, "utf8")
	}
	return runtime.GOOS == "darwin"
}

func isTrueColorEnv(env []string) bool {
	ct := strings.ToLower(strings.TrimSpace(envLookup(env, "COLORTERM")))
	return ct == "truecolor" || ct == "24bit"
}

func supportsHyperlinks(env []string) bool {
	override := strings.TrimSpace(envLookup(env, "ZN_HYPERLINKS"))
	if override == "1" {
		return true
	}
	if override == "0" {
		return false
	}
	if isTrueColorEnv(env) {
		return true
	}
	switch strings.TrimSpace(envLookup(env, "TERM_PROGRAM")) {
	case "iTerm.app", "WezTerm", "vscode", "Apple_Terminal", "ghostty", "Hyper", "WarpTerminal":
		return true
	}
	for _, k := range []string{"KITTY_WINDOW_ID", "WT_SESSION", "GHOSTTY_RESOURCES_DIR", "WEZTERM_EXECUTABLE", "VTE_VERSION"} {
		if envLookup(env, k) != "" {
			return true
		}
	}
	return false
}

func resolveWidth(stdout io.Writer, env []string) int {
	w := 0
	if raw := strings.TrimSpace(envLookup(env, "COLUMNS")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			w = n
		}
	}
	if w <= 0 {
		if f, ok := stdout.(*os.File); ok {
			w = terminalWidthFD(int(f.Fd()))
		}
	}
	if w <= 0 {
		w = 80
	}
	if w < 40 {
		return 40
	}
	if w > 400 {
		return 400
	}
	return w
}

// Detect computes the terminal Profile from stdout, env, explicit mode, and an optional TTY probe.
func Detect(stdout io.Writer, env []string, mode ColorMode, stdoutIsTTY func() bool) Profile {
	if mode == "" {
		mode = ColorAuto
	}
	isTTY := false
	if stdoutIsTTY != nil {
		isTTY = stdoutIsTTY()
	} else if f, ok := stdout.(*os.File); ok {
		isTTY = isTerminalFD(int(f.Fd()))
	}
	term := strings.ToLower(strings.TrimSpace(envLookup(env, "TERM")))
	noColor := envLookup(env, "NO_COLOR") != ""
	dumb := term == "dumb"

	layout := mode == ColorAlways || isTTY
	color := mode == ColorAlways || (mode != ColorNever && isTTY && !noColor && !dumb)
	unicode := layout && !dumb && isUTF8Locale(env)
	trueColor := color && !dumb && isTrueColorEnv(env)
	hyperlinks := color && !dumb && supportsHyperlinks(env)
	width := resolveWidth(stdout, env)

	return Profile{
		Color:      color,
		Layout:     layout,
		Unicode:    unicode,
		Hyperlinks: hyperlinks,
		TrueColor:  trueColor,
		Width:      width,
		Mode:       mode,
	}
}
