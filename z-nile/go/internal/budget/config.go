// Package budget parses origin/main:z-nile/budgets.toml, reads refs/zn/state/budget,
// and evaluates per-tributary weekly/monthly spend envelopes and hard caps.
package budget

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// ConfigPath is the repository-relative path of the owner-controlled budget configuration.
const ConfigPath = "z-nile/budgets.toml"

var (
	tributaryKeyRe = regexp.MustCompile(`^(?:[a-z]|[a-z][a-z0-9-]*[a-z0-9])$`)
	bareKeyRe      = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
	weekKeyRe      = regexp.MustCompile(`^([0-9]{4})-W([0-9]{2})$`)
	monthKeyRe     = regexp.MustCompile(`^([0-9]{4})-([0-9]{2})$`)
)

// Pricing holds per-million-token USD rates for one model.
type Pricing struct {
	InputPerMTok      float64
	CacheWritePerMTok float64
	CacheReadPerMTok  float64
	OutputPerMTok     float64
}

// TributaryConfig holds the budget envelope and hard cap settings for one tributary.
type TributaryConfig struct {
	Name           string
	Period         string
	ReviewedPeriod string
	EnvelopeUSD    float64
	HardCapUSD     float64
	WarnPct        int
	BoardWarning   bool
}

// Config is the parsed representation of origin/main:z-nile/budgets.toml.
type Config struct {
	Present     bool
	Pricing     map[string]Pricing
	Tributaries map[string]TributaryConfig
}

// ConfigError reports a parse or validation error in origin/main:z-nile/budgets.toml.
type ConfigError struct {
	Line   int
	Reason string
}

// Error implements the error interface naming origin/main:z-nile/budgets.toml and the rule.
func (e *ConfigError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("origin/main:%s line %d: %s", ConfigPath, e.Line, e.Reason)
	}
	return fmt.Sprintf("origin/main:%s: %s", ConfigPath, e.Reason)
}

func cfgErr(line int, format string, args ...any) error {
	return &ConfigError{Line: line, Reason: fmt.Sprintf(format, args...)}
}

// PricingFor returns the pricing entry for model, checking model+"-"+effort first when effort is non-empty.
func (c Config) PricingFor(model, effort string) (Pricing, bool) {
	if c.Pricing == nil {
		return Pricing{}, false
	}
	if effort != "" {
		if p, ok := c.Pricing[model+"-"+effort]; ok {
			return p, true
		}
	}
	p, ok := c.Pricing[model]
	return p, ok
}

// Tributary returns the configuration for tributary name, if present.
func (c Config) Tributary(name string) (TributaryConfig, bool) {
	if c.Tributaries == nil {
		return TributaryConfig{}, false
	}
	t, ok := c.Tributaries[name]
	return t, ok
}

func stripTOMLComment(line string) (string, error) {
	inQuote := false
	escaped := false
	for i := 0; i < len(line); i++ {
		ch := line[i]
		if escaped {
			escaped = false
			continue
		}
		if inQuote && ch == '\\' {
			escaped = true
			continue
		}
		if ch == '"' {
			inQuote = !inQuote
			continue
		}
		if ch == '#' && !inQuote {
			return strings.TrimSpace(line[:i]), nil
		}
	}
	if inQuote {
		return "", fmt.Errorf("unterminated string literal")
	}
	return strings.TrimSpace(line), nil
}

func parseTOMLKeySegment(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		u, err := strconv.Unquote(s)
		if err != nil || u == "" {
			return "", fmt.Errorf("invalid quoted key %s", s)
		}
		return u, nil
	}
	if bareKeyRe.MatchString(s) {
		return s, nil
	}
	return "", fmt.Errorf("invalid key %q", s)
}

func splitTOMLSection(inner string) ([]string, error) {
	var parts []string
	var buf strings.Builder
	inQuote := false
	escaped := false
	for i := 0; i < len(inner); i++ {
		ch := inner[i]
		if escaped {
			buf.WriteByte(ch)
			escaped = false
			continue
		}
		if inQuote && ch == '\\' {
			buf.WriteByte(ch)
			escaped = true
			continue
		}
		if ch == '"' {
			inQuote = !inQuote
			buf.WriteByte(ch)
			continue
		}
		if ch == '.' && !inQuote {
			seg, err := parseTOMLKeySegment(buf.String())
			if err != nil {
				return nil, err
			}
			parts = append(parts, seg)
			buf.Reset()
			continue
		}
		buf.WriteByte(ch)
	}
	if inQuote {
		return nil, fmt.Errorf("unterminated quote in section header")
	}
	seg, err := parseTOMLKeySegment(buf.String())
	if err != nil {
		return nil, err
	}
	parts = append(parts, seg)
	return parts, nil
}

func parseTOMLString(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if len(s) < 2 || s[0] != '"' || s[len(s)-1] != '"' {
		return "", fmt.Errorf("expected quoted string, got %q", s)
	}
	u, err := strconv.Unquote(s)
	if err != nil {
		return "", fmt.Errorf("invalid string %s: %w", s, err)
	}
	return u, nil
}

func parseTOMLFloat(raw string) (float64, error) {
	s := strings.ReplaceAll(strings.TrimSpace(raw), "_", "")
	if s == "" {
		return 0, fmt.Errorf("empty number")
	}
	low := strings.ToLower(s)
	if strings.Contains(low, "nan") || strings.Contains(low, "inf") {
		return 0, fmt.Errorf("non-finite number %q is not allowed", raw)
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("expected finite number, got %q", raw)
	}
	return v, nil
}

func parseTOMLInt(raw string) (int, error) {
	s := strings.ReplaceAll(strings.TrimSpace(raw), "_", "")
	if s == "" || strings.ContainsAny(s, ".eE") {
		return 0, fmt.Errorf("expected integer, got %q", raw)
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return 0, fmt.Errorf("expected integer, got %q", raw)
	}
	return v, nil
}

func parseTOMLBool(raw string) (bool, error) {
	switch strings.TrimSpace(raw) {
	case "true":
		return true, nil
	case "false":
		return false, nil
	default:
		return false, fmt.Errorf("expected boolean (true or false), got %q", strings.TrimSpace(raw))
	}
}

// ParseConfig strictly parses z-nile/budgets.toml content, refusing unknown sections/keys, duplicates, and invalid values.
func ParseConfig(text string) (Config, error) {
	cfg := Config{
		Present:     true,
		Pricing:     make(map[string]Pricing),
		Tributaries: make(map[string]TributaryConfig),
	}
	type secKind int
	const (
		secNone secKind = iota
		secPricing
		secTributary
	)
	kind := secNone
	name := ""
	secLine := 0
	seenSections := make(map[string]bool)
	seenKeys := make(map[string]map[string]bool)
	sectionLines := make(map[string]int)

	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for idx, rawLine := range lines {
		lineNo := idx + 1
		line, err := stripTOMLComment(rawLine)
		if err != nil {
			return Config{}, cfgErr(lineNo, "%s", err.Error())
		}
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") {
			if !strings.HasSuffix(line, "]") {
				return Config{}, cfgErr(lineNo, "malformed section header %q", line)
			}
			inner := strings.TrimSpace(line[1 : len(line)-1])
			parts, err := splitTOMLSection(inner)
			if err != nil {
				return Config{}, cfgErr(lineNo, "malformed section header %q: %s", line, err.Error())
			}
			if len(parts) != 2 {
				return Config{}, cfgErr(lineNo, "unknown section %q (allowed: [pricing.<model>] and [tributaries.<name>])", inner)
			}
			secID := parts[0] + "\x00" + parts[1]
			if seenSections[secID] {
				return Config{}, cfgErr(lineNo, "duplicate section [%s.%q]", parts[0], parts[1])
			}
			seenSections[secID] = true
			seenKeys[secID] = make(map[string]bool)
			sectionLines[secID] = lineNo
			secLine = lineNo
			switch parts[0] {
			case "pricing":
				kind = secPricing
				name = parts[1]
				cfg.Pricing[name] = Pricing{}
			case "tributaries":
				if !tributaryKeyRe.MatchString(parts[1]) {
					return Config{}, cfgErr(lineNo, "invalid tributary name %q (must match ^[a-z]|[a-z][a-z0-9-]*[a-z0-9]$)", parts[1])
				}
				kind = secTributary
				name = parts[1]
				cfg.Tributaries[name] = TributaryConfig{
					Name:         name,
					WarnPct:      85,
					BoardWarning: true,
				}
			default:
				return Config{}, cfgErr(lineNo, "unknown section %q (allowed: [pricing.<model>] and [tributaries.<name>])", parts[0])
			}
			continue
		}

		eq := strings.IndexByte(line, '=')
		if eq < 0 {
			return Config{}, cfgErr(lineNo, "expected key = value, got %q", line)
		}
		if kind == secNone {
			return Config{}, cfgErr(lineNo, "key %q outside a section (allowed: [pricing.<model>] and [tributaries.<name>])", strings.TrimSpace(line[:eq]))
		}
		key, err := parseTOMLKeySegment(line[:eq])
		if err != nil {
			return Config{}, cfgErr(lineNo, "%s", err.Error())
		}
		valRaw := strings.TrimSpace(line[eq+1:])
		secPrefix := "pricing"
		if kind == secTributary {
			secPrefix = "tributaries"
		}
		secID := secPrefix + "\x00" + name
		if seenKeys[secID][key] {
			return Config{}, cfgErr(lineNo, "duplicate key %q in [%s.%q]", key, secPrefix, name)
		}
		seenKeys[secID][key] = true

		switch kind {
		case secPricing:
			p := cfg.Pricing[name]
			v, err := parseTOMLFloat(valRaw)
			if err != nil {
				return Config{}, cfgErr(lineNo, "[pricing.%q].%s: %s", name, key, err.Error())
			}
			if v < 0 {
				return Config{}, cfgErr(lineNo, "[pricing.%q].%s must be >= 0, got %g", name, key, v)
			}
			switch key {
			case "input_per_mtok":
				p.InputPerMTok = v
			case "cache_write_per_mtok":
				p.CacheWritePerMTok = v
			case "cache_read_per_mtok":
				p.CacheReadPerMTok = v
			case "output_per_mtok":
				p.OutputPerMTok = v
			default:
				return Config{}, cfgErr(lineNo, "unknown key %q in [pricing.%q]", key, name)
			}
			cfg.Pricing[name] = p

		case secTributary:
			t := cfg.Tributaries[name]
			switch key {
			case "envelope_usd":
				v, err := parseTOMLFloat(valRaw)
				if err != nil {
					return Config{}, cfgErr(lineNo, "[tributaries.%s].envelope_usd: %s", name, err.Error())
				}
				if v <= 0 {
					return Config{}, cfgErr(lineNo, "[tributaries.%s].envelope_usd must be > 0, got %g", name, v)
				}
				t.EnvelopeUSD = v
			case "hard_cap_usd":
				v, err := parseTOMLFloat(valRaw)
				if err != nil {
					return Config{}, cfgErr(lineNo, "[tributaries.%s].hard_cap_usd: %s", name, err.Error())
				}
				if v <= 0 {
					return Config{}, cfgErr(lineNo, "[tributaries.%s].hard_cap_usd must be > 0, got %g", name, v)
				}
				t.HardCapUSD = v
			case "period":
				s, err := parseTOMLString(valRaw)
				if err != nil {
					return Config{}, cfgErr(lineNo, "[tributaries.%s].period: %s", name, err.Error())
				}
				if s != "weekly" && s != "monthly" {
					return Config{}, cfgErr(lineNo, "[tributaries.%s].period must be \"weekly\" or \"monthly\", got %q", name, s)
				}
				t.Period = s
			case "warn_pct":
				v, err := parseTOMLInt(valRaw)
				if err != nil {
					return Config{}, cfgErr(lineNo, "[tributaries.%s].warn_pct: %s", name, err.Error())
				}
				if v < 1 || v > 99 {
					return Config{}, cfgErr(lineNo, "[tributaries.%s].warn_pct must be in 1..99, got %d", name, v)
				}
				t.WarnPct = v
			case "board_warning":
				b, err := parseTOMLBool(valRaw)
				if err != nil {
					return Config{}, cfgErr(lineNo, "[tributaries.%s].board_warning: %s", name, err.Error())
				}
				t.BoardWarning = b
			case "reviewed_period":
				s, err := parseTOMLString(valRaw)
				if err != nil {
					return Config{}, cfgErr(lineNo, "[tributaries.%s].reviewed_period: %s", name, err.Error())
				}
				t.ReviewedPeriod = s
			default:
				return Config{}, cfgErr(lineNo, "unknown key %q in [tributaries.%s]", key, name)
			}
			cfg.Tributaries[name] = t
		}
	}
	_ = secLine

	// Validate required keys and cross-field constraints.
	for model := range cfg.Pricing {
		secID := "pricing\x00" + model
		keys := seenKeys[secID]
		ln := sectionLines[secID]
		for _, req := range []string{"input_per_mtok", "cache_write_per_mtok", "cache_read_per_mtok", "output_per_mtok"} {
			if !keys[req] {
				return Config{}, cfgErr(ln, "[pricing.%q] missing required key %q", model, req)
			}
		}
	}
	for name, t := range cfg.Tributaries {
		secID := "tributaries\x00" + name
		keys := seenKeys[secID]
		ln := sectionLines[secID]
		for _, req := range []string{"envelope_usd", "period", "hard_cap_usd"} {
			if !keys[req] {
				return Config{}, cfgErr(ln, "[tributaries.%s] missing required key %q", name, req)
			}
		}
		if t.ReviewedPeriod != "" {
			if _, err := parsePeriodKey(t.Period, t.ReviewedPeriod); err != nil {
				return Config{}, cfgErr(ln, "[tributaries.%s].reviewed_period %q does not match period %q: %s", name, t.ReviewedPeriod, t.Period, err.Error())
			}
		}
	}
	return cfg, nil
}
