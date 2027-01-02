// Package testsem provides a machine-wide bounded concurrency semaphore for heavy local verification runs.
package testsem

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"znile/internal/proc"
)

// DefaultLimit is the default maximum number of concurrent heavy local verifications.
const DefaultLimit = 1

// EnvLimit names the environment variable configuring the heavy test slot count.
const EnvLimit = "ZN_HEAVY_TEST_SLOTS"

// EnvDir names the environment variable overriding the heavy test slot directory.
const EnvDir = "ZN_HEAVY_TEST_SLOTS_DIR"

// DefaultPollInterval is the default polling interval while waiting for a free slot.
const DefaultPollInterval = 100 * time.Millisecond

// UnownedGrace is how long a newly written empty or malformed slot file is treated as starting before reclamation.
const UnownedGrace = 5 * time.Second

// ErrBadLimit reports an invalid ZN_HEAVY_TEST_SLOTS value.
var ErrBadLimit = errors.New("bad " + EnvLimit)

// ErrBadDir reports an invalid ZN_HEAVY_TEST_SLOTS_DIR value.
var ErrBadDir = errors.New("bad " + EnvDir)

// Holder describes the process currently occupying one heavy test slot.
type Holder struct {
	Slot       int    `json:"slot"`
	Label      string `json:"label"`
	PID        int    `json:"pid"`
	StartID    string `json:"start_id"`
	AcquiredAt string `json:"acquired_at"`
}

// Probe looks up a process's kernel start identifier for dead-holder and PID-reuse detection.
type Probe interface {
	StartID(pid int) (string, error)
}

// Config configures semaphore acquisition and slot inspection.
type Config struct {
	Dir          string
	Limit        int
	PollInterval time.Duration
	UnownedGrace time.Duration
	Probe        Probe
	Now          func() time.Time
	PID          int
	StartID      string
}

func envLookup(environ []string, key string) string {
	prefix := key + "="
	val := ""
	for _, kv := range environ {
		if strings.HasPrefix(kv, prefix) {
			val = kv[len(prefix):]
		}
	}
	return val
}

// ResolveLimit parses raw as a positive integer slot limit, defaulting to DefaultLimit when empty.
func ResolveLimit(raw string) (int, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return DefaultLimit, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 {
		return 0, fmt.Errorf("%w: %s must be a positive integer (got %q)", ErrBadLimit, EnvLimit, raw)
	}
	return n, nil
}

// ResolveDir resolves the slot directory from environ, returning "" when jailed without an explicit override.
func ResolveDir(environ []string) (string, error) {
	if raw := strings.TrimSpace(envLookup(environ, EnvDir)); raw != "" {
		if !filepath.IsAbs(raw) {
			return "", fmt.Errorf("%w: %s must be an absolute path (got %q)", ErrBadDir, EnvDir, raw)
		}
		return filepath.Clean(raw), nil
	}
	if strings.TrimSpace(envLookup(environ, "PICKMAN_TEST_JAIL")) != "" {
		return "", nil
	}
	if xdg := strings.TrimSpace(envLookup(environ, "XDG_CACHE_HOME")); xdg != "" {
		return filepath.Join(xdg, "zn", "heavy-test-slots"), nil
	}
	if home := strings.TrimSpace(envLookup(environ, "HOME")); home != "" {
		return filepath.Join(home, ".cache", "zn", "heavy-test-slots"), nil
	}
	return "", nil
}

// FromEnv builds a Config from environ, failing closed on invalid ZN_HEAVY_TEST_SLOTS or ZN_HEAVY_TEST_SLOTS_DIR.
func FromEnv(environ []string) (Config, error) {
	limit, err := ResolveLimit(envLookup(environ, EnvLimit))
	if err != nil {
		return Config{}, err
	}
	dir, err := ResolveDir(environ)
	if err != nil {
		return Config{}, err
	}
	return Config{
		Dir:          dir,
		Limit:        limit,
		PollInterval: DefaultPollInterval,
		UnownedGrace: UnownedGrace,
		Probe:        OSProbe{},
	}, nil
}

// MarshalHolder encodes a Holder record as JSON.
func MarshalHolder(h Holder) ([]byte, error) {
	b, err := json.Marshal(h)
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// ParseHolder decodes a Holder record from JSON bytes.
func ParseHolder(data []byte) (Holder, error) {
	var h Holder
	if err := json.Unmarshal(data, &h); err != nil {
		return Holder{}, err
	}
	return h, nil
}

// IsHolderAlive reports whether h still refers to a live process with the same kernel start id, failing closed on errors.
func IsHolderAlive(h Holder, probe Probe) bool {
	if h.PID <= 0 {
		return false
	}
	if probe == nil {
		probe = OSProbe{}
	}
	cur, err := probe.StartID(h.PID)
	if errors.Is(err, proc.ErrNoSuchProcess) {
		return false
	}
	if err != nil {
		return true
	}
	if h.StartID != "" && cur != "" && cur != h.StartID {
		return false
	}
	return true
}

// FormatWaiting formats the waiting status line listing the unique sorted active holder labels.
func FormatWaiting(holders []Holder) string {
	seen := make(map[string]bool, len(holders))
	labels := make([]string, 0, len(holders))
	for _, h := range holders {
		lbl := strings.TrimSpace(h.Label)
		if lbl == "" {
			if h.PID > 0 {
				lbl = fmt.Sprintf("pid %d", h.PID)
			} else {
				lbl = "starting"
			}
		}
		if !seen[lbl] {
			seen[lbl] = true
			labels = append(labels, lbl)
		}
	}
	if len(labels) == 0 {
		labels = []string{"starting"}
	}
	sort.Strings(labels)
	return fmt.Sprintf("waiting for local test slot (held by %s)", strings.Join(labels, ", "))
}
