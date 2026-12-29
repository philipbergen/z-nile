package guardutil

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"znile/internal/agentenv"
)

// SessionVars maps session environment variables to their worker CLI names.
var SessionVars = [][2]string{
	{"CLAUDE_CODE_SESSION_ID", "claude"},
	{"KIMI_SESSION_ID", "kimi"},
	{"GROK_SESSION_ID", "grok"},
	{"ANTIGRAVITY_CONVERSATION_ID", "agy"},
}

// AgentOwners, AgentMarkers, and AgentOwn define the environment markers that indicate an agent session.
var (
	AgentOwners  = agentenv.Owners
	AgentMarkers = agentenv.Markers
	AgentOwn     = agentenv.Own
)

// SessionPart holds partial token, cached-token, CLI list-price USD, and AI-time metrics parsed from a CLI transcript.
type SessionPart struct {
	HasTokens    bool
	Tokens       int64
	HasAI        bool
	AI           float64
	HasInOut     bool
	In           int64
	Out          int64
	HasCached    bool
	TokensCached int64
	HasListUSD   bool
	ListUSD      float64
	CLI          string
	Model        string
}

// SessionFound pairs a CLI name with its optional SessionPart reading.
type SessionFound struct {
	CLI  string
	Part *SessionPart
}

// SessionRead holds the combined transcript reading across CLIs for a span or running session.
type SessionRead struct {
	HasTokens    bool
	Tokens       int64
	HasInOut     bool
	In           int64
	Out          int64
	HasCached    bool
	TokensCached int64
	HasListUSD   bool
	ListUSD      float64
	CLI          string
	HasAI        bool
	AI           float64
	Model        string
	Note         string
	Unmeasured   string
}

var (
	agyIDRe         = regexp.MustCompile(`^[A-Za-z0-9-]+$`)
	isoTimestampRe  = regexp.MustCompile(`([0-9]+)-([0-9]+)-([0-9]+)T([0-9]+):([0-9]+):([0-9]+)\.?([0-9]*)`)
	jsonTSRe        = regexp.MustCompile(`"timestamp":"([^"]+)"`)
	jsonIDRe        = regexp.MustCompile(`"id":"([^"]+)"`)
	jsonInTokRe     = regexp.MustCompile(`"input_tokens":([0-9]+)`)
	jsonCacheTokRe  = regexp.MustCompile(`"cache_creation_input_tokens":([0-9]+)`)
	jsonCacheReadRe = regexp.MustCompile(`"cache_read_input_tokens":([0-9]+)`)
	jsonCachedInRe  = regexp.MustCompile(`"cached_input_tokens":([0-9]+)`)
	jsonOutTokRe    = regexp.MustCompile(`"output_tokens":([0-9]+)`)
	jsonCostUSDRe   = regexp.MustCompile(`"(?:costUSD|cost_usd|total_cost_usd)"\s*:\s*([0-9]+(?:\.[0-9]+)?)`)
	jsonModelRe     = regexp.MustCompile(`"model":"([^"]+)"`)
	jsonNumTSRe     = regexp.MustCompile(`"timestamp":([0-9]+)`)
	jsonTotTokRe    = regexp.MustCompile(`"totalTokens":([0-9]+)`)
	jsonGrokTSRe    = regexp.MustCompile(`"ts":"([^"]+)"`)
	jsonGrokTypeRe  = regexp.MustCompile(`"type":"([^"]+)"`)
	jsonGrokModelRe = regexp.MustCompile(`"model_id":"([^"]+)"`)
	jsonKimiInRe    = regexp.MustCompile(`"inputOther":([0-9]+\.?[0-9]*)`)
	jsonKimiCreRe   = regexp.MustCompile(`"inputCacheCreation":([0-9]+\.?[0-9]*)`)
	jsonKimiReadRe  = regexp.MustCompile(`"inputCacheRead":([0-9]+\.?[0-9]*)`)
	jsonKimiOutRe   = regexp.MustCompile(`"output":([0-9]+\.?[0-9]*)`)
	jsonKimiCwdRe   = regexp.MustCompile(`"cwd":"([^"]*)"`)
	jsonCurInRe     = regexp.MustCompile(`"(?:inputTokens|input_tokens)"\s*:\s*([0-9]+)`)
	jsonCurWriteRe  = regexp.MustCompile(`"cacheWriteTokens"\s*:\s*([0-9]+)`)
	jsonCurOutRe    = regexp.MustCompile(`"(?:outputTokens|output_tokens)"\s*:\s*([0-9]+)`)
	jsonCurReadRe   = regexp.MustCompile(`"(?:cacheReadTokens|cache_read_input_tokens|cachedInputTokens)"\s*:\s*([0-9]+)`)
	nonWordDashRe   = regexp.MustCompile(`[^A-Za-z0-9-]`)
)

// CLIOf resolves the active CLI from --cli flag, ZN_CLI, or the sole set session variable (failing on clashes).
func CLIOf(flagCLI string, env map[string]string) (string, string) {
	if flagCLI != "" {
		return flagCLI, ""
	}
	if named := env["ZN_CLI"]; named != "" {
		return named, ""
	}
	found := make([]string, 0, len(SessionVars))
	vars := make([]string, 0, len(SessionVars))
	for _, pair := range SessionVars {
		if env[pair[0]] != "" {
			vars = append(vars, pair[0])
			found = append(found, pair[1])
		}
	}
	if len(found) == 1 {
		return found[0], ""
	}
	if len(found) > 1 {
		var names string
		if len(vars) == 2 {
			names = fmt.Sprintf("%s and %s are both set", vars[0], vars[1])
		} else {
			names = fmt.Sprintf("%s and %s are all set", strings.Join(vars[:len(vars)-1], ", "), vars[len(vars)-1])
		}
		return "", fmt.Sprintf("%s (a CLI started from another's shell): pass --cli <name> or set ZN_CLI", names)
	}
	return "", ""
}

// AgySession reports whether env indicates an interactive (non-dispatched) agy session.
func AgySession(env map[string]string) bool {
	c, errMsg := CLIOf("", env)
	return errMsg == "" && c == "agy" && env["ZN_DISPATCH"] == ""
}

// DelegatingSession reports whether env is an interactive agy, agent, or grok session that may hand work to dispatch.
func DelegatingSession(env map[string]string) bool {
	c, errMsg := CLIOf("", env)
	return errMsg == "" && (c == "agy" || c == "agent" || c == "grok") && env["ZN_DISPATCH"] == ""
}

// AgyPath returns the safe transcript.jsonl path for env's agy conversation, or "" when invalid.
func AgyPath(env map[string]string) string {
	dir := env["ANTIGRAVITY_APP_DATA_DIR"]
	id := env["ANTIGRAVITY_CONVERSATION_ID"]
	if dir == "" || id == "" || !strings.HasPrefix(dir, "/") || !agyIDRe.MatchString(id) {
		return ""
	}
	return strings.TrimRight(dir, "/") + "/brain/" + id + "/.system_generated/logs/transcript.jsonl"
}

type agyStepRec struct {
	Type                 string   `json:"type"`
	Status               string   `json:"status"`
	Model                string   `json:"model"`
	CreatedAt            string   `json:"created_at"`
	InputTokens          *float64 `json:"input_tokens"`
	OutputTokens         *float64 `json:"output_tokens"`
	CacheReadTokens      *float64 `json:"cache_read_tokens"`
	CacheReadInputTokens *float64 `json:"cache_read_input_tokens"`
	CachedInputTokens    *float64 `json:"cached_input_tokens"`
	CostUSD              *float64 `json:"cost_usd"`
	TotalCostUSD         *float64 `json:"total_cost_usd"`
	CostUSDCamel         *float64 `json:"costUSD"`
}

func parseAgyStep(line string) *agyStepRec {
	if !strings.Contains(line, `"PLANNER_RESPONSE"`) {
		return nil
	}
	var rec agyStepRec
	if err := json.Unmarshal([]byte(line), &rec); err != nil {
		return nil
	}
	if rec.Type != "PLANNER_RESPONSE" || rec.Status != "DONE" || rec.Model == "" {
		return nil
	}
	return &rec
}

// ParseAgyModel returns the model of the last finished PLANNER_RESPONSE step in transcript text, or "".
func ParseAgyModel(text string) string {
	lines := strings.Split(text, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if lines[i] == "" {
			continue
		}
		if step := parseAgyStep(lines[i]); step != nil {
			return step.Model
		}
	}
	return ""
}

// AgyModel reads the current model from the interactive agy session's transcript.jsonl.
func AgyModel(env map[string]string) (string, string) {
	id := env["ANTIGRAVITY_CONVERSATION_ID"]
	dir := env["ANTIGRAVITY_APP_DATA_DIR"]
	if id == "" {
		return "", "ANTIGRAVITY_CONVERSATION_ID is not set, so no agy transcript names this session's model"
	}
	if dir == "" {
		return "", "ANTIGRAVITY_APP_DATA_DIR is not set, so agy's transcript.jsonl cannot be found"
	}
	path := AgyPath(env)
	if path == "" {
		return "", fmt.Sprintf("ANTIGRAVITY_CONVERSATION_ID %s or ANTIGRAVITY_APP_DATA_DIR %s is not a conversation id and an absolute folder", id, dir)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Sprintf("agy's transcript.jsonl cannot be read (%s)", path)
	}
	model := ParseAgyModel(string(raw))
	if model == "" {
		return "", fmt.Sprintf("agy's transcript.jsonl names no model yet (%s)", path)
	}
	return model, ""
}

var agentModelRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// AgentPath returns the safe grok-session-model path for env's agent session, or "" when invalid.
// GROK_SESSION_ID alone still names the grok CLI; this path is read only once the resolved CLI is agent.
func AgentPath(env map[string]string) string {
	home := env["HOME"]
	id := env["GROK_SESSION_ID"]
	if home == "" || id == "" || !strings.HasPrefix(home, "/") || !agyIDRe.MatchString(id) {
		return ""
	}
	return strings.TrimRight(home, "/") + "/.grok/agent-host/sessions/" + id + "/grok-session-model"
}

// AgentModel reads the current model from the interactive agent session's grok-session-model file.
func AgentModel(env map[string]string) (string, string) {
	id := env["GROK_SESSION_ID"]
	home := env["HOME"]
	if id == "" {
		return "", "GROK_SESSION_ID is not set, so no agent session file names this session's model"
	}
	if home == "" {
		return "", "HOME is not set, so the agent session file cannot be found"
	}
	path := AgentPath(env)
	if path == "" {
		return "", fmt.Sprintf("GROK_SESSION_ID %s or HOME %s is not a session id and an absolute folder", id, home)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Sprintf("the agent session file cannot be read (%s)", path)
	}
	model := strings.TrimSpace(string(raw))
	if !agentModelRe.MatchString(model) {
		return "", fmt.Sprintf("the agent session file names no model yet (%s)", path)
	}
	return model, ""
}

// EncodePath percent-encodes path matching sessionread.luau:encode (for Grok session directories).
func EncodePath(path string) string {
	var b strings.Builder
	for i := 0; i < len(path); i++ {
		c := path[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '.' || c == '_' || c == '~' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func civilDays(y, m, d int64) int64 {
	a := (14 - m) / 12
	yy := y + 4800 - a
	mm := m + 12*a - 3
	jdn := d + (153*mm+2)/5 + 365*yy + yy/4 - yy/100 + yy/400 - 32045
	return jdn - 2440588
}

// ISOToUnix parses an ISO-8601 timestamp into Unix seconds with fractional precision.
func ISOToUnix(ts string) (float64, bool) {
	m := isoTimestampRe.FindStringSubmatch(ts)
	if m == nil {
		return 0, false
	}
	y, _ := strconv.ParseInt(m[1], 10, 64)
	mo, _ := strconv.ParseInt(m[2], 10, 64)
	d, _ := strconv.ParseInt(m[3], 10, 64)
	h, _ := strconv.ParseInt(m[4], 10, 64)
	mi, _ := strconv.ParseInt(m[5], 10, 64)
	se, _ := strconv.ParseInt(m[6], 10, 64)
	frac := 0.0
	if m[7] != "" {
		frac, _ = strconv.ParseFloat("0."+m[7], 64)
	}
	return float64(civilDays(y, mo, d)*86400+h*3600+mi*60+se) + frac, true
}

func isoDelta(a, b string) float64 {
	aa, okA := ISOToUnix(a)
	bb, okB := ISOToUnix(b)
	if !okA || !okB || bb < aa {
		return 0
	}
	return bb - aa
}

func isoOverlap(startTS, stopTS, sinceIso, untilIso string) float64 {
	a, okA := ISOToUnix(startTS)
	b, okB := ISOToUnix(stopTS)
	s, okS := ISOToUnix(sinceIso)
	u, okU := ISOToUnix(untilIso)
	if !okA || !okB || !okS || !okU {
		return 0
	}
	lo := math.Max(a, s)
	hi := math.Min(b, u)
	if hi > lo {
		return hi - lo
	}
	return 0
}

// ParseClaude reduces a Claude project jsonl transcript over [sinceIso, untilIso].
func ParseClaude(text, sinceIso, untilIso string) *SessionPart {
	saw := false
	prev := ""
	ai := 0.0
	var inn, outn, cache, cachedRead int64
	var costUSD float64
	sawCost := false
	sawCached := false
	model := ""
	sawTokens := false
	seen := make(map[string]bool)
	for _, line := range strings.Split(text, "\n") {
		tm := jsonTSRe.FindStringSubmatch(line)
		if tm == nil {
			continue
		}
		ts := tm[1]
		if ts >= sinceIso && ts <= untilIso {
			saw = true
			assistant := strings.Contains(line, `"type":"assistant"`)
			id := ""
			if assistant {
				if im := jsonIDRe.FindStringSubmatch(line); im != nil {
					id = im[1]
				}
			}
			again := id != "" && seen[id]
			if assistant && id != "" {
				seen[id] = true
			}
			if assistant && prev != "" && !again {
				ai += isoDelta(prev, ts)
			}
			if assistant && !again {
				var i, c, o, cr int64
				if m := jsonInTokRe.FindStringSubmatch(line); m != nil {
					i, _ = strconv.ParseInt(m[1], 10, 64)
				}
				if m := jsonCacheTokRe.FindStringSubmatch(line); m != nil {
					c, _ = strconv.ParseInt(m[1], 10, 64)
				}
				if m := jsonCacheReadRe.FindStringSubmatch(line); m != nil {
					cr, _ = strconv.ParseInt(m[1], 10, 64)
					sawCached = true
				}
				if m := jsonOutTokRe.FindStringSubmatch(line); m != nil {
					o, _ = strconv.ParseInt(m[1], 10, 64)
				}
				if m := jsonCostUSDRe.FindStringSubmatch(line); m != nil {
					if v, err := strconv.ParseFloat(m[1], 64); err == nil && v >= 0 {
						costUSD += v
						sawCost = true
					}
				}
				if i+c+o > 0 || cr > 0 {
					sawTokens = true
					inn += i
					cache += c
					cachedRead += cr
					outn += o
				}
				if model == "" {
					if mm := jsonModelRe.FindStringSubmatch(line); mm != nil {
						model = mm[1]
					}
				}
			}
			prev = ts
		} else if ts < sinceIso {
			prev = ts
		}
	}
	if !saw {
		return nil
	}
	p := &SessionPart{
		HasTokens:    sawTokens,
		Tokens:       inn + cache + outn,
		HasAI:        true,
		AI:           ai,
		HasInOut:     true,
		In:           inn + cache,
		Out:          outn,
		HasCached:    sawCached,
		TokensCached: cachedRead,
		HasListUSD:   sawCost,
		ListUSD:      costUSD,
		CLI:          "claude",
		Model:        model,
	}
	return p
}

// ParseGrokUpdates reduces Grok's updates.jsonl token climbs over [sinceUnix, untilUnix].
func ParseGrokUpdates(text string, sinceUnix, untilUnix int64) *SessionPart {
	hasPrev := false
	var prev, sum, cached int64
	var costUSD float64
	saw, sawCached, sawCost := false, false, false
	for _, line := range strings.Split(text, "\n") {
		tm := jsonNumTSRe.FindStringSubmatch(line)
		tokm := jsonTotTokRe.FindStringSubmatch(line)
		if tm == nil || tokm == nil {
			continue
		}
		ts, _ := strconv.ParseInt(tm[1], 10, 64)
		tok, _ := strconv.ParseInt(tokm[1], 10, 64)
		if ts < sinceUnix {
			prev = tok
			hasPrev = true
		} else if ts <= untilUnix {
			saw = true
			if !hasPrev || tok < prev {
				sum += tok
			} else {
				sum += tok - prev
			}
			if m := jsonCacheReadRe.FindStringSubmatch(line); m != nil {
				v, _ := strconv.ParseInt(m[1], 10, 64)
				cached += v
				sawCached = true
			} else if m := jsonCachedInRe.FindStringSubmatch(line); m != nil {
				v, _ := strconv.ParseInt(m[1], 10, 64)
				cached += v
				sawCached = true
			}
			if m := jsonCostUSDRe.FindStringSubmatch(line); m != nil {
				if v, err := strconv.ParseFloat(m[1], 64); err == nil && v >= 0 {
					costUSD += v
					sawCost = true
				}
			}
			prev = tok
			hasPrev = true
		}
	}
	if !saw {
		return nil
	}
	return &SessionPart{
		HasTokens:    true,
		Tokens:       sum,
		HasCached:    sawCached,
		TokensCached: cached,
		HasListUSD:   sawCost,
		ListUSD:      costUSD,
		CLI:          "grok",
	}
}

// ParseGrokEvents reduces Grok's events.jsonl AI time and model over [sinceIso, untilIso].
func ParseGrokEvents(text, sinceIso, untilIso string) *SessionPart {
	open := ""
	ai := 0.0
	model := ""
	saw := false
	for _, line := range strings.Split(text, "\n") {
		tm := jsonGrokTSRe.FindStringSubmatch(line)
		km := jsonGrokTypeRe.FindStringSubmatch(line)
		if tm == nil || km == nil {
			continue
		}
		ts, kind := tm[1], km[1]
		if kind == "turn_started" {
			open = ts
			if mm := jsonGrokModelRe.FindStringSubmatch(line); mm != nil {
				model = mm[1]
			}
		} else if kind == "turn_ended" && open != "" {
			slice := isoOverlap(open, ts, sinceIso, untilIso)
			if slice > 0 {
				saw = true
				ai += slice
			}
			open = ""
		}
	}
	if !saw {
		return nil
	}
	return &SessionPart{HasAI: true, AI: ai, Model: model}
}

// ParseKimi reduces Kimi's wire.jsonl usage.record token counts.
func ParseKimi(text string) *SessionPart {
	tokens, inn, outTok, cached := 0.0, 0.0, 0.0, 0.0
	costUSD := 0.0
	saw, sawCached, sawCost := false, false, false
	for _, line := range strings.Split(text, "\n") {
		if !strings.Contains(line, `"usage.record"`) {
			continue
		}
		var other, created, read, out float64
		if m := jsonKimiInRe.FindStringSubmatch(line); m != nil {
			other, _ = strconv.ParseFloat(m[1], 64)
		}
		if m := jsonKimiCreRe.FindStringSubmatch(line); m != nil {
			created, _ = strconv.ParseFloat(m[1], 64)
		}
		if m := jsonKimiReadRe.FindStringSubmatch(line); m != nil {
			read, _ = strconv.ParseFloat(m[1], 64)
			sawCached = true
		}
		if m := jsonKimiOutRe.FindStringSubmatch(line); m != nil {
			out, _ = strconv.ParseFloat(m[1], 64)
		}
		if m := jsonCostUSDRe.FindStringSubmatch(line); m != nil {
			if v, err := strconv.ParseFloat(m[1], 64); err == nil && v >= 0 {
				costUSD += v
				sawCost = true
			}
		}
		if strings.Contains(line, `"inputOther"`) || strings.Contains(line, `"output"`) {
			saw = true
			inn += other + created
			cached += read
			outTok += out
			tokens += other + created + out
		}
	}
	if !saw {
		return nil
	}
	return &SessionPart{
		HasTokens:    true,
		Tokens:       int64(tokens),
		HasInOut:     true,
		In:           int64(inn),
		Out:          int64(outTok),
		HasCached:    sawCached,
		TokensCached: int64(cached),
		HasListUSD:   sawCost,
		ListUSD:      costUSD,
		CLI:          "kimi",
	}
}

// ParseCursor detects whether a Cursor agent transcript contains timestamp or token metadata and extracts available counts.
func ParseCursor(text string) *SessionPart {
	hasTS := strings.Contains(text, `"timestamp"`) || strings.Contains(text, `"createdAt"`)
	hasTok := strings.Contains(text, `"input_tokens"`) || strings.Contains(text, `"inputTokens"`)
	if !hasTS && !hasTok {
		return nil
	}
	var inn, out, cached int64
	var costUSD float64
	sawTok, sawCached, sawCost := false, false, false
	for _, line := range strings.Split(text, "\n") {
		var i, w, o, cr int64
		if m := jsonCurInRe.FindStringSubmatch(line); m != nil {
			i, _ = strconv.ParseInt(m[1], 10, 64)
			sawTok = true
		}
		if m := jsonCurWriteRe.FindStringSubmatch(line); m != nil {
			w, _ = strconv.ParseInt(m[1], 10, 64)
			sawTok = true
		}
		if m := jsonCurOutRe.FindStringSubmatch(line); m != nil {
			o, _ = strconv.ParseInt(m[1], 10, 64)
			sawTok = true
		}
		if m := jsonCurReadRe.FindStringSubmatch(line); m != nil {
			cr, _ = strconv.ParseInt(m[1], 10, 64)
			sawCached = true
		}
		if m := jsonCostUSDRe.FindStringSubmatch(line); m != nil {
			if v, err := strconv.ParseFloat(m[1], 64); err == nil && v >= 0 {
				costUSD += v
				sawCost = true
			}
		}
		inn += i + w
		out += o
		cached += cr
	}
	if !sawTok && !sawCached && !sawCost {
		return &SessionPart{CLI: "cursor"}
	}
	return &SessionPart{
		HasTokens:    sawTok || sawCached,
		Tokens:       inn + out,
		HasInOut:     sawTok,
		In:           inn,
		Out:          out,
		HasCached:    sawCached,
		TokensCached: cached,
		HasListUSD:   sawCost,
		ListUSD:      costUSD,
		CLI:          "cursor",
	}
}

// ParseAgy reduces agy's transcript.jsonl steps over [sinceIso, untilIso].
func ParseAgy(text, sinceIso, untilIso string) *SessionPart {
	since, okS := ISOToUnix(sinceIso)
	upto, okU := ISOToUnix(untilIso)
	if !okS || !okU {
		return nil
	}
	var inn, out, cached int64
	var costUSD float64
	sawCached, sawCost := false, false
	model := ""
	saw := false
	for _, line := range strings.Split(text, "\n") {
		step := parseAgyStep(line)
		if step == nil || step.CreatedAt == "" {
			continue
		}
		at, okAt := ISOToUnix(step.CreatedAt)
		if !okAt || at < math.Floor(since) || at > upto {
			continue
		}
		saw = true
		if step.InputTokens != nil {
			inn += int64(*step.InputTokens)
		}
		if step.OutputTokens != nil {
			out += int64(*step.OutputTokens)
		}
		if step.CacheReadTokens != nil {
			cached += int64(*step.CacheReadTokens)
			sawCached = true
		} else if step.CacheReadInputTokens != nil {
			cached += int64(*step.CacheReadInputTokens)
			sawCached = true
		} else if step.CachedInputTokens != nil {
			cached += int64(*step.CachedInputTokens)
			sawCached = true
		}
		switch {
		case step.CostUSD != nil && *step.CostUSD >= 0:
			costUSD += *step.CostUSD
			sawCost = true
		case step.TotalCostUSD != nil && *step.TotalCostUSD >= 0:
			costUSD += *step.TotalCostUSD
			sawCost = true
		case step.CostUSDCamel != nil && *step.CostUSDCamel >= 0:
			costUSD += *step.CostUSDCamel
			sawCost = true
		}
		model = step.Model
	}
	if !saw {
		return nil
	}
	return &SessionPart{
		HasTokens:    true,
		Tokens:       inn + out,
		HasInOut:     true,
		In:           inn,
		Out:          out,
		HasCached:    sawCached,
		TokensCached: cached,
		HasListUSD:   sawCost,
		ListUSD:      costUSD,
		CLI:          "agy",
		Model:        model,
	}
}

// CombineSessions merges per-CLI SessionFound parts into one SessionRead summary.
func CombineSessions(found []SessionFound) SessionRead {
	var tokens, inn, outTok, cached int64
	ai, costUSD := 0.0, 0.0
	sawTokens, sawInOut, sawCached, sawCost, sawAI := false, false, false, false, false
	model, cliName := "", ""
	notes := make([]string, 0, len(found))
	for _, f := range found {
		p := f.Part
		if p == nil || (!p.HasTokens && !p.HasAI) {
			notes = append(notes, f.CLI+" unmeasured")
			continue
		}
		bits := []string{f.CLI}
		if cliName == "" {
			if p.CLI != "" {
				cliName = p.CLI
			} else {
				cliName = f.CLI
			}
		}
		if p.HasTokens {
			sawTokens = true
			tokens += p.Tokens
			bits = append(bits, fmt.Sprintf("tokens=%d", p.Tokens))
			if p.HasInOut {
				sawInOut = true
				inn += p.In
				outTok += p.Out
				bits = append(bits, fmt.Sprintf("in=%d out=%d", p.In, p.Out))
			}
			if p.HasCached {
				sawCached = true
				cached += p.TokensCached
			}
		}
		if p.HasListUSD {
			sawCost = true
			costUSD += p.ListUSD
		}
		if p.HasAI {
			sawAI = true
			ai += p.AI
			bits = append(bits, fmt.Sprintf("ai=%.3f", p.AI))
		}
		if p.Model != "" && model == "" {
			model = p.Model
		}
		notes = append(notes, strings.Join(bits, " "))
	}
	flags := make([]string, 0, 2)
	if !sawTokens {
		flags = append(flags, "tokens")
	}
	if !sawAI {
		flags = append(flags, "ai")
	}
	return SessionRead{
		HasTokens:    sawTokens,
		Tokens:       tokens,
		HasInOut:     sawInOut,
		In:           inn,
		Out:          outTok,
		HasCached:    sawCached,
		TokensCached: cached,
		HasListUSD:   sawCost,
		ListUSD:      costUSD,
		CLI:          cliName,
		HasAI:        sawAI,
		AI:           ai,
		Model:        model,
		Note:         strings.Join(notes, "; "),
		Unmeasured:   strings.Join(flags, ","),
	}
}

func filesUnder(dir, suffix string, sinceUnix int64) []string {
	if dir == "" || !IsDir(dir) {
		return nil
	}
	type hit struct {
		path string
		at   int64
	}
	found := make([]hit, 0)
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(d.Name(), suffix) {
			return nil
		}
		info, ierr := d.Info()
		var at int64
		if ierr == nil {
			at = info.ModTime().Unix()
		}
		if ierr != nil || at >= sinceUnix-1 {
			found = append(found, hit{path: p, at: at})
		}
		return nil
	})
	sort.Slice(found, func(i, j int) bool {
		return found[i].at > found[j].at
	})
	n := len(found)
	if n > 200 {
		n = 200
	}
	out := make([]string, n)
	for i := 0; i < n; i++ {
		out[i] = found[i].path
	}
	return out
}

func kimiCwd(wirePath string) string {
	dir, ok := strings.CutSuffix(wirePath, "/agents/main/wire.jsonl")
	if !ok {
		return ""
	}
	raw, err := os.ReadFile(dir + "/state.json")
	if err != nil {
		return ""
	}
	m := jsonKimiCwdRe.FindStringSubmatch(string(raw))
	if m == nil || m[1] == "" {
		return ""
	}
	return strings.TrimRight(m[1], "/")
}

func addPart(into, part *SessionPart) {
	if part.HasTokens {
		into.HasTokens = true
		into.Tokens += part.Tokens
	}
	if part.HasAI {
		into.HasAI = true
		into.AI += part.AI
	}
	if part.HasInOut {
		into.HasInOut = true
		into.In += part.In
		into.Out += part.Out
	}
	if part.HasCached {
		into.HasCached = true
		into.TokensCached += part.TokensCached
	}
	if part.HasListUSD {
		into.HasListUSD = true
		into.ListUSD += part.ListUSD
	}
	if part.CLI != "" && into.CLI == "" {
		into.CLI = part.CLI
	}
	if part.Model != "" && into.Model == "" {
		into.Model = part.Model
	}
}

// KimiTotals returns current token totals per Kimi wire.jsonl belonging to cwd.
func KimiTotals(cwd string, env map[string]string) map[string]int64 {
	h := env["HOME"]
	kimiRoot := env["PICKMAN_KIMI_SESSIONS"]
	if kimiRoot == "" {
		kimiRoot = h + "/.kimi-code/sessions"
	}
	normCwd := strings.TrimRight(cwd, "/")
	out := make(map[string]int64)
	for _, p := range filesUnder(kimiRoot, "wire.jsonl", 0) {
		if kimiCwd(p) != normCwd {
			continue
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		if part := ParseKimi(string(raw)); part != nil && part.HasTokens {
			out[p] = part.Tokens
		}
	}
	return out
}

var claudeFolderReplacer = strings.NewReplacer("/", "-", ".", "-")

// claudeProjectDir returns the ~/.claude/projects/<encoded> folder for cwd:
// trailing '/' is stripped, and only '/' and '.' are replaced with '-'.
func claudeProjectDir(home, cwd string) string {
	norm := strings.TrimRight(cwd, "/")
	if norm == "" {
		return ""
	}
	return home + "/.claude/projects/" + claudeFolderReplacer.Replace(norm)
}

// SessionRunning reads the currently running CLI session transcript for cwd (matching sessionread.running): one reader,
// shared by Wave C finish and done.
func SessionRunning(cwd string, env map[string]string, agy bool) SessionRead {
	normCwd := strings.TrimRight(cwd, "/")
	h := env["HOME"]
	const (
		wideSince = "1970-01-01T00:00:00.000Z"
		wideUntil = "9999-12-31T23:59:59.999Z"
	)
	found := make([]SessionFound, 0, 5)

	var claudePart *SessionPart
	if sid := env["CLAUDE_CODE_SESSION_ID"]; sid != "" {
		if dir := claudeProjectDir(h, normCwd); dir != "" {
			p := dir + "/" + sid + ".jsonl"
			if !IsFile(p) {
				p = dir + "/" + sid
			}
			if raw, err := os.ReadFile(p); err == nil {
				claudePart = ParseClaude(string(raw), wideSince, wideUntil)
			}
		}
	}
	found = append(found, SessionFound{CLI: "claude", Part: claudePart})
	found = append(found, SessionFound{CLI: "grok"})
	found = append(found, SessionFound{CLI: "agent"})

	var kimiPart *SessionPart
	kid := env["KIMI_SESSION_ID"]
	if kid == "" {
		kid = env["KIMI_CODE_SESSION_ID"]
	}
	if kid != "" {
		kimiRoot := env["PICKMAN_KIMI_SESSIONS"]
		if kimiRoot == "" {
			kimiRoot = h + "/.kimi-code/sessions"
		}
		needle := kid
		if !strings.HasPrefix(kid, "session_") {
			needle = "session_" + kid
		}
		for _, p := range filesUnder(kimiRoot, "wire.jsonl", 0) {
			dir, ok := strings.CutSuffix(p, "/agents/main/wire.jsonl")
			if !ok {
				continue
			}
			name := filepath.Base(dir)
			if (name == kid || name == needle) && kimiCwd(p) == normCwd {
				if raw, err := os.ReadFile(p); err == nil {
					if part := ParseKimi(string(raw)); part != nil {
						if kimiPart == nil {
							kimiPart = &SessionPart{}
						}
						addPart(kimiPart, part)
					}
				}
			}
		}
	}
	found = append(found, SessionFound{CLI: "kimi", Part: kimiPart})

	if agy {
		var agyPart *SessionPart
		if p := AgyPath(env); p != "" {
			if raw, err := os.ReadFile(p); err == nil {
				agyPart = ParseAgy(string(raw), wideSince, wideUntil)
			}
		}
		found = append(found, SessionFound{CLI: "agy", Part: agyPart})
	}
	return CombineSessions(found)
}

// SessionSpan reads all CLI transcripts in cwd over the time span [sinceIso..untilIso].
func SessionSpan(cwd, sinceIso string, sinceUnix int64, untilIso string, untilUnix int64, env map[string]string, agy, withMark bool, atMark map[string]int64) SessionRead {
	h := env["HOME"]
	normCwd := strings.TrimRight(cwd, "/")
	found := make([]SessionFound, 0, 5)

	claudeDir := claudeProjectDir(h, normCwd)
	claude := &SessionPart{}
	claudeSaw := false
	for _, p := range filesUnder(claudeDir, ".jsonl", sinceUnix) {
		if raw, err := os.ReadFile(p); err == nil {
			if part := ParseClaude(string(raw), sinceIso, untilIso); part != nil {
				claudeSaw = true
				addPart(claude, part)
			}
		}
	}
	if claudeSaw {
		found = append(found, SessionFound{CLI: "claude", Part: claude})
	} else {
		found = append(found, SessionFound{CLI: "claude"})
	}

	grokDir := h + "/.grok/sessions/" + EncodePath(cwd)
	grok := &SessionPart{}
	grokSaw := false
	for _, p := range filesUnder(grokDir, "updates.jsonl", sinceUnix) {
		if raw, err := os.ReadFile(p); err == nil {
			if part := ParseGrokUpdates(string(raw), sinceUnix, untilUnix); part != nil {
				grokSaw = true
				addPart(grok, part)
			}
		}
	}
	for _, p := range filesUnder(grokDir, "events.jsonl", sinceUnix) {
		if raw, err := os.ReadFile(p); err == nil {
			if part := ParseGrokEvents(string(raw), sinceIso, untilIso); part != nil {
				grokSaw = true
				addPart(grok, part)
			}
		}
	}
	if grokSaw {
		found = append(found, SessionFound{CLI: "grok", Part: grok})
	} else {
		found = append(found, SessionFound{CLI: "grok"})
	}

	cursorKey := strings.ReplaceAll(strings.TrimPrefix(cwd, "/"), "/", "-")
	cursorDir := h + "/.cursor/projects/" + cursorKey + "/agent-transcripts"
	cursor := &SessionPart{}
	cursorSaw := false
	for _, p := range filesUnder(cursorDir, ".jsonl", sinceUnix) {
		if raw, err := os.ReadFile(p); err == nil {
			if part := ParseCursor(string(raw)); part != nil {
				cursorSaw = true
				addPart(cursor, part)
			}
		}
	}
	if cursorSaw {
		found = append(found, SessionFound{CLI: "agent", Part: cursor})
	} else {
		found = append(found, SessionFound{CLI: "agent"})
	}

	kimiRoot := env["PICKMAN_KIMI_SESSIONS"]
	if kimiRoot == "" {
		kimiRoot = h + "/.kimi-code/sessions"
	}
	kimi := &SessionPart{}
	kimiSaw := false
	for _, p := range filesUnder(kimiRoot, "wire.jsonl", sinceUnix) {
		if kimiCwd(p) != normCwd {
			continue
		}
		if raw, err := os.ReadFile(p); err == nil {
			if part := ParseKimi(string(raw)); part != nil {
				kimiSaw = true
				addPart(kimi, part)
			}
		}
	}
	if withMark {
		if kimiSaw {
			nowTotals := KimiTotals(cwd, env)
			var delta int64
			hasDelta := false
			for p, tot := range nowTotals {
				base := atMark[p]
				if tot > base {
					delta += tot - base
					hasDelta = true
				}
			}
			if hasDelta && delta > 0 {
				found = append(found, SessionFound{CLI: "kimi", Part: &SessionPart{HasTokens: true, Tokens: delta}})
			} else {
				found = append(found, SessionFound{CLI: "kimi"})
			}
		} else {
			found = append(found, SessionFound{CLI: "kimi"})
		}
	} else if kimiSaw {
		found = append(found, SessionFound{CLI: "kimi", Part: kimi})
	} else {
		found = append(found, SessionFound{CLI: "kimi"})
	}

	if agy {
		var agyPart *SessionPart
		if p := AgyPath(env); p != "" {
			if raw, err := os.ReadFile(p); err == nil {
				agyPart = ParseAgy(string(raw), sinceIso, untilIso)
			}
		}
		found = append(found, SessionFound{CLI: "agy", Part: agyPart})
	}
	return CombineSessions(found)
}

// SessionFlags formats the unmeasured cell list for a spend row ("wall,cpu" plus reading.Unmeasured).
func SessionFlags(reading SessionRead) string {
	have := map[string]bool{"wall": true, "cpu": true}
	out := []string{"wall", "cpu"}
	if reading.Unmeasured != "" {
		for _, part := range strings.Split(reading.Unmeasured, ",") {
			if part != "" && !have[part] {
				have[part] = true
				out = append(out, part)
			}
		}
	}
	return strings.Join(out, ",")
}

// SessionID returns a canonical identifier ("claude:<id>" or "kimi:<id>") for the running session in cwd, or "".
func SessionID(cwd string, env map[string]string) string {
	normCwd := strings.TrimRight(cwd, "/")
	h := env["HOME"]
	if sid := env["CLAUDE_CODE_SESSION_ID"]; sid != "" {
		base := h + "/.claude/projects/"
		strict := base + nonWordDashRe.ReplaceAllString(normCwd, "-")
		loose := base + strings.ReplaceAll(normCwd, "/", "-")
		dirs := []string{strict}
		if loose != strict {
			dirs = append(dirs, loose)
		}
		for _, d := range dirs {
			if IsFile(d+"/"+sid+".jsonl") || IsFile(d+"/"+sid) {
				return "claude:" + sid
			}
		}
	}
	kid := env["KIMI_SESSION_ID"]
	if kid == "" {
		kid = env["KIMI_CODE_SESSION_ID"]
	}
	if kid != "" {
		kimiRoot := env["PICKMAN_KIMI_SESSIONS"]
		if kimiRoot == "" {
			kimiRoot = h + "/.kimi-code/sessions"
		}
		needle := kid
		if !strings.HasPrefix(kid, "session_") {
			needle = "session_" + kid
		}
		for _, p := range filesUnder(kimiRoot, "wire.jsonl", 0) {
			dir, ok := strings.CutSuffix(p, "/agents/main/wire.jsonl")
			if !ok {
				continue
			}
			name := filepath.Base(dir)
			if (name == kid || name == needle) && kimiCwd(p) == normCwd {
				return "kimi:" + kid
			}
		}
	}
	return ""
}
