// Package kzone reads and classifies the macOS data.kalloc.1024 kernel zone count (d0426).
package kzone

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"znile/internal/host"
)

// ZoneName is the guarded macOS kernel zone name.
const ZoneName = "data.kalloc.1024"

// DefaultWarn is the default warning threshold, well below PanicCount.
const DefaultWarn int64 = 5_000_000

// DefaultRefuse is the default refusal threshold, well below PanicCount.
const DefaultRefuse int64 = 10_000_000

// PanicCount is the in-use element count at which the owner's Mac panicked on 2026-11-21.
const PanicCount int64 = 20_764_352

const zprintTimeout = 5 * time.Second

// Status is the current kernel zone reading, effective levels, and classification.
type Status struct {
	Zone      string `json:"zone"`
	Available bool   `json:"available"`
	Count     int64  `json:"count,omitempty"`
	Warn      int64  `json:"warn"`
	Refuse    int64  `json:"refuse"`
	State     string `json:"state"`
}

// Config holds optional threshold overrides from origin/main:z-nile/settings.toml.
type Config struct {
	Warn   int64
	Refuse int64
}

// ParseZprint extracts the column-7 in-use count from the first data.kalloc.1024 row of zprint output.
func ParseZprint(output string) (int64, bool) {
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 7 && fields[0] == ZoneName {
			return parseNonNegInt(fields[6])
		}
	}
	return 0, false
}

// ResolveThresholds applies defaults, optional settings.toml overrides, and ZN_KZONE_WARN/ZN_KZONE_REFUSE env overrides.
func ResolveThresholds(environ []string, cfg *Config) (warn, refuse int64) {
	warn, refuse = DefaultWarn, DefaultRefuse
	if cfg != nil {
		if cfg.Warn > 0 {
			warn = cfg.Warn
		}
		if cfg.Refuse > 0 {
			refuse = cfg.Refuse
		}
	}
	if v, ok := parsePosInt(envLookup(environ, "ZN_KZONE_WARN")); ok {
		warn = v
	}
	if v, ok := parsePosInt(envLookup(environ, "ZN_KZONE_REFUSE")); ok {
		refuse = v
	}
	return warn, refuse
}

// Classify maps count against warn and refuse, checking refuse before warn.
func Classify(count, warn, refuse int64) string {
	if count >= refuse {
		return "refuse"
	}
	if count >= warn {
		return "warn"
	}
	return "ok"
}

// FormatLine renders a single status line for CLI output and worker stop messages.
func FormatLine(s Status) string {
	if !s.Available {
		return fmt.Sprintf("%s: unavailable (warn %d, refuse %d)", ZoneName, s.Warn, s.Refuse)
	}
	base := fmt.Sprintf("%s: %d (warn %d, refuse %d)", ZoneName, s.Count, s.Warn, s.Refuse)
	switch s.State {
	case "refuse":
		return fmt.Sprintf("%s — not started: reboot now (panicked at %d, d0426)", base, PanicCount)
	case "warn":
		return fmt.Sprintf("%s — a reboot is due (panicked at %d, d0426)", base, PanicCount)
	default:
		return base
	}
}

// GuardMessage returns the stderr message and exit code for --guard (silent exit 0 when unavailable or ok).
func GuardMessage(s Status) (msg string, exitCode int) {
	if !s.Available {
		return "", 0
	}
	switch s.State {
	case "refuse":
		return fmt.Sprintf("gate: not started: the kernel zone %s holds %d elements, at or over the refuse level %d (this machine panicked at %d). Spec runs leak into it until a reboot (d0426): save your work, reboot, then run the gate again.", ZoneName, s.Count, s.Refuse, PanicCount), 1
	case "warn":
		return fmt.Sprintf("gate: a reboot is due: the kernel zone %s holds %d elements (warning level %d, refuse level %d; this machine panicked at %d). Spec runs leak into it until a reboot (d0426).", ZoneName, s.Count, s.Warn, s.Refuse, PanicCount), 0
	default:
		return "", 0
	}
}

// Read returns the current kernel zone status, discarding any settings.toml warning.
func Read(ctx context.Context, environ []string, root string) Status {
	st, _ := ReadWithWarning(ctx, environ, root)
	return st
}

// ReadWithWarning reads origin/main:z-nile/settings.toml (when root is non-empty) and zprint from environ's PATH.
func ReadWithWarning(ctx context.Context, environ []string, root string) (Status, string) {
	if ctx == nil {
		ctx = context.Background()
	}
	if environ == nil {
		environ = os.Environ()
	}
	var cfg *Config
	warnMsg := ""
	if root != "" {
		sf, wm := host.ReadOriginSettings(ctx, root, environ)
		if wm != "" {
			warnMsg = wm
		} else {
			cfg = &Config{Warn: sf.KzoneWarn, Refuse: sf.KzoneRefuse}
		}
	}
	warn, refuse := ResolveThresholds(environ, cfg)
	st := Status{
		Zone:      ZoneName,
		Available: false,
		Warn:      warn,
		Refuse:    refuse,
		State:     "unavailable",
	}
	zprintPath, found := lookInPath("zprint", envLookup(environ, "PATH"))
	if !found {
		return st, warnMsg
	}
	cctx, cancel := context.WithTimeout(ctx, zprintTimeout)
	defer cancel()
	cmd := exec.CommandContext(cctx, zprintPath)
	cmd.Env = environ
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return st, warnMsg
	}
	count, ok := ParseZprint(stdout.String())
	if !ok {
		return st, warnMsg
	}
	st.Available = true
	st.Count = count
	st.State = Classify(count, warn, refuse)
	return st, warnMsg
}

func lookInPath(name, pathEnv string) (string, bool) {
	for _, dir := range filepath.SplitList(pathEnv) {
		if dir == "" {
			continue
		}
		cand := filepath.Join(dir, name)
		fi, err := os.Stat(cand)
		if err != nil || !fi.Mode().IsRegular() || fi.Mode()&0o111 == 0 {
			continue
		}
		return cand, true
	}
	return "", false
}

func envLookup(environ []string, key string) string {
	prefix := key + "="
	for _, kv := range environ {
		if strings.HasPrefix(kv, prefix) {
			return kv[len(prefix):]
		}
	}
	return ""
}

func parseNonNegInt(raw string) (int64, bool) {
	if raw == "" {
		return 0, false
	}
	for i := 0; i < len(raw); i++ {
		if raw[i] < '0' || raw[i] > '9' {
			return 0, false
		}
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n < 0 {
		return 0, false
	}
	return n, true
}

func parsePosInt(raw string) (int64, bool) {
	n, ok := parseNonNegInt(raw)
	if !ok || n <= 0 {
		return 0, false
	}
	return n, true
}
