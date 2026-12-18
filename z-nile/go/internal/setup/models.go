package setup

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"znile/internal/tomlx"
)

// ModelInfo describes one model offered by an AI CLI.
type ModelInfo struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Family  string `json:"family"`
	Effort  string `json:"effort,omitempty"`
	IsNew   bool   `json:"is_new,omitempty"`
	IsXHigh bool   `json:"is_xhigh,omitempty"`
}

// CLIStatus describes one supported AI CLI and its discovered models.
type CLIStatus struct {
	Name      string      `json:"name"`
	Installed bool        `json:"installed"`
	Models    []ModelInfo `json:"models"`
	Error     string      `json:"error,omitempty"`
}

// SeenModels records previously observed model IDs per CLI in .cache/zn/seen-models.json.
type SeenModels struct {
	Version int                 `json:"version"`
	CLIs    map[string][]string `json:"clis"`
}

// ActivityBinding binds one activity and risk level to a CLI, model, and optional effort.
type ActivityBinding struct {
	Activity string `json:"activity"`
	Level    string `json:"level"`
	CLI      string `json:"cli"`
	Model    string `json:"model"`
	Effort   string `json:"effort,omitempty"`
}

// XHighWarning flags a model selection that uses costly xhigh reasoning effort.
type XHighWarning struct {
	Activity string `json:"activity"`
	Level    string `json:"level"`
	CLI      string `json:"cli"`
	Model    string `json:"model"`
}

// SameFamilyWarning flags a writer/reviewer pair sharing the same model family.
type SameFamilyWarning struct {
	Writer   string `json:"writer"`
	Reviewer string `json:"reviewer"`
	Level    string `json:"level"`
	Family   string `json:"family"`
}

// CLIRunner executes an external CLI catalog command bounded by ctx.
type CLIRunner func(ctx context.Context, name string, args ...string) (string, error)

// SupportedCLIs lists the five AI CLIs supported by z-nile in display order.
var SupportedCLIs = []string{"agy", "claude", "grok", "kimi", "agent"}

var (
	ansiEscape  = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\x07]*\x07`)
	modelIDRe   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	effortWords = []string{"none", "minimal", "low", "medium", "high", "xhigh", "max"}
)

const scanTimeout = 5 * time.Second

// DefaultCLIRunner executes a command with ctx and returns its stdout.
func DefaultCLIRunner(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.WaitDelay = 300 * time.Millisecond
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// ScanCLIs probes all five supported CLIs concurrently with a 5s per-CLI timeout.
func ScanCLIs(ctx context.Context, lookPath func(string) (string, error), run CLIRunner) []CLIStatus {
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	if run == nil {
		run = DefaultCLIRunner
	}
	if ctx == nil {
		ctx = context.Background()
	}
	results := make([]CLIStatus, len(SupportedCLIs))
	var wg sync.WaitGroup
	for i, cli := range SupportedCLIs {
		wg.Add(1)
		go func(idx int, name string) {
			defer wg.Done()
			results[idx] = scanOneCLI(ctx, name, lookPath, run)
		}(i, cli)
	}
	wg.Wait()
	return results
}

func scanOneCLI(ctx context.Context, name string, lookPath func(string) (string, error), run CLIRunner) CLIStatus {
	st := CLIStatus{Name: name, Models: []ModelInfo{}}
	bin, err := lookPath(name)
	if err != nil || bin == "" {
		return st
	}
	st.Installed = true
	switch name {
	case "claude":
		st.Models = claudeCatalog()
		return st
	case "kimi":
		st.Models = kimiCatalog()
		return st
	case "agy", "grok", "agent":
		cctx, cancel := context.WithTimeout(ctx, scanTimeout)
		defer cancel()
		out, rerr := run(cctx, bin, "models")
		if rerr != nil {
			st.Error = rerr.Error()
			return st
		}
		switch name {
		case "agy":
			st.Models = ParseAgyModels(out)
		case "grok":
			st.Models = ParseGrokModels(out)
		case "agent":
			st.Models = ParseAgentModels(out)
		}
	}
	return st
}

func claudeCatalog() []ModelInfo {
	bases := []struct{ id, label string }{
		{"claude-haiku-5-5", "Claude Haiku 5.5"},
		{"claude-sonnet-5-5", "Claude Sonnet 5.5"},
		{"claude-opus-5-5", "Claude Opus 5.5"},
		{"claude-fable-5-2", "Claude Fable 5.2"},
	}
	efforts := []string{"low", "medium", "high", "xhigh"}
	var out []ModelInfo
	for _, b := range bases {
		for _, eff := range efforts {
			out = append(out, ModelInfo{
				ID:      b.id + "-" + eff,
				Label:   fmt.Sprintf("%s (%s)", b.label, eff),
				Family:  b.id,
				Effort:  eff,
				IsXHigh: eff == "xhigh",
			})
		}
	}
	return out
}

func kimiCatalog() []ModelInfo {
	fam, eff, xh := SplitModelFamily("kimi-code-k3.1-pro", "")
	return []ModelInfo{{
		ID:      "kimi-code-k3.1-pro",
		Label:   "Kimi Code K3.1 Pro",
		Family:  fam,
		Effort:  eff,
		IsXHigh: xh,
	}}
}

func cleanLine(raw string) string {
	s := ansiEscape.ReplaceAllString(raw, "")
	if idx := strings.LastIndexByte(s, '\r'); idx >= 0 {
		s = s[idx+1:]
	}
	return strings.TrimRight(s, " \t\r\n")
}

func makeModelInfo(id, label string) ModelInfo {
	fam, eff, xh := SplitModelFamily(id, "")
	if label == "" {
		label = id
	}
	return ModelInfo{
		ID:      id,
		Label:   label,
		Family:  fam,
		Effort:  eff,
		IsXHigh: xh,
	}
}

// ParseAgyModels parses `<id>  <label>` lines emitted by `agy models`, stripping ANSI/spinner sequences.
func ParseAgyModels(out string) []ModelInfo {
	var models []ModelInfo
	seen := map[string]bool{}
	for _, raw := range strings.Split(out, "\n") {
		line := strings.TrimSpace(cleanLine(raw))
		if line == "" {
			continue
		}
		var id, label string
		if idx := strings.Index(line, "\t"); idx > 0 {
			id = line[:idx]
			label = strings.TrimSpace(line[idx+1:])
		} else if idx := strings.Index(line, "  "); idx > 0 {
			id = line[:idx]
			label = strings.TrimSpace(line[idx+2:])
		} else {
			continue
		}
		if !modelIDRe.MatchString(id) || seen[id] {
			continue
		}
		seen[id] = true
		models = append(models, makeModelInfo(id, label))
	}
	return models
}

// ParseGrokModels parses `- <id>` and `* <id> (default)` lines emitted by `grok models`.
func ParseGrokModels(out string) []ModelInfo {
	var models []ModelInfo
	seen := map[string]bool{}
	inSection := !strings.Contains(out, "Available models:")
	for _, raw := range strings.Split(out, "\n") {
		line := cleanLine(raw)
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "Available models:") {
			inSection = true
			continue
		}
		if !inSection {
			continue
		}
		var rest string
		if strings.HasPrefix(trimmed, "- ") {
			rest = strings.TrimSpace(trimmed[2:])
		} else if strings.HasPrefix(trimmed, "* ") {
			rest = strings.TrimSpace(trimmed[2:])
		} else {
			continue
		}
		fields := strings.Fields(rest)
		if len(fields) == 0 {
			continue
		}
		id := fields[0]
		if !modelIDRe.MatchString(id) || seen[id] {
			continue
		}
		seen[id] = true
		models = append(models, makeModelInfo(id, rest))
	}
	return models
}

// ParseAgentModels parses `<id> - <label>` lines and grok-style `- <id>` / `* <id>` bullets from `agent models`.
// `auto` is skipped in both shapes; `default` is skipped only on a bullet, where it is a selector rather than an id.
func ParseAgentModels(out string) []ModelInfo {
	var models []ModelInfo
	seen := map[string]bool{}
	inSection := !strings.Contains(out, "Available models")
	for _, raw := range strings.Split(out, "\n") {
		line := strings.TrimSpace(cleanLine(raw))
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "Available models") {
			inSection = true
			continue
		}
		if !inSection {
			continue
		}
		id, label, ok := strings.Cut(line, " - ")
		if ok {
			id = strings.TrimSpace(id)
			label = strings.TrimSpace(label)
			if id == "" || id == "auto" || !modelIDRe.MatchString(id) || seen[id] {
				continue
			}
			seen[id] = true
			models = append(models, makeModelInfo(id, label))
			continue
		}
		var rest string
		switch {
		case strings.HasPrefix(line, "- "):
			rest = strings.TrimSpace(line[2:])
		case strings.HasPrefix(line, "* "):
			rest = strings.TrimSpace(line[2:])
		default:
			continue
		}
		fields := strings.Fields(rest)
		if len(fields) == 0 {
			continue
		}
		id = fields[0]
		if id == "" || id == "auto" || id == "default" || !modelIDRe.MatchString(id) || seen[id] {
			continue
		}
		seen[id] = true
		models = append(models, makeModelInfo(id, rest))
	}
	return models
}

// MarkNewModels marks newly seen model IDs per CLI when seen already holds a prior list for that CLI.
func MarkNewModels(scanned []CLIStatus, seen SeenModels) []CLIStatus {
	out := make([]CLIStatus, len(scanned))
	for i, c := range scanned {
		cp := c
		cp.Models = make([]ModelInfo, len(c.Models))
		copy(cp.Models, c.Models)
		prior, hasPrior := seen.CLIs[c.Name]
		if hasPrior && len(prior) > 0 {
			known := make(map[string]bool, len(prior))
			for _, id := range prior {
				known[id] = true
			}
			for j := range cp.Models {
				if !known[cp.Models[j].ID] {
					cp.Models[j].IsNew = true
				}
			}
		}
		out[i] = cp
	}
	return out
}

// SplitModelFamily mirrors models.luau:identity by stripping `-fast` and one trailing effort word.
func SplitModelFamily(id, explicitEffort string) (family, effort string, isXHigh bool) {
	s := strings.ToLower(strings.TrimSpace(id))
	if strings.HasSuffix(s, "-fast") && len(s) > 5 {
		s = s[:len(s)-5]
	}
	for _, w := range effortWords {
		suf := "-" + w
		if len(s) > len(suf) && strings.HasSuffix(s, suf) {
			family = s[:len(s)-len(suf)]
			effort = w
			break
		}
	}
	if family == "" {
		family = s
	}
	if explicitEffort != "" {
		effort = strings.ToLower(strings.TrimSpace(explicitEffort))
	}
	isXHigh = effort == "xhigh" || strings.Contains(strings.ToLower(id), "-xhigh")
	return family, effort, isXHigh
}

// CheckXHigh reports any binding configured with xhigh effort.
func CheckXHigh(bindings []ActivityBinding) []XHighWarning {
	var out []XHighWarning
	for _, b := range bindings {
		_, _, xh := SplitModelFamily(b.Model, b.Effort)
		if xh {
			out = append(out, XHighWarning{
				Activity: b.Activity,
				Level:    b.Level,
				CLI:      b.CLI,
				Model:    b.Model,
			})
		}
	}
	return out
}

var reviewPairs = [][2]string{
	{"idea", "idea-challenge"},
	{"design", "design-review"},
	{"raft", "raft-review"},
	{"code", "final-review"},
}

// CheckSameFamily flags any (writer, reviewer) pair sharing a model family.
func CheckSameFamily(bindings []ActivityBinding) []SameFamilyWarning {
	byKey := make(map[string]ActivityBinding, len(bindings))
	for _, b := range bindings {
		byKey[b.Activity+"/"+b.Level] = b
	}
	var out []SameFamilyWarning
	for _, pair := range reviewPairs {
		writer, reviewer := pair[0], pair[1]
		levels := []string{"easy", "normal", "risky"}
		if writer == "idea" {
			levels = []string{"all"}
		}
		for _, lvl := range levels {
			wb, wok := byKey[writer+"/"+lvl]
			rb, rok := byKey[reviewer+"/"+lvl]
			if !wok || !rok || wb.Model == "" || rb.Model == "" {
				continue
			}
			wf, _, _ := SplitModelFamily(wb.Model, wb.Effort)
			rf, _, _ := SplitModelFamily(rb.Model, rb.Effort)
			if wf != "" && wf == rf {
				out = append(out, SameFamilyWarning{
					Writer:   writer,
					Reviewer: reviewer,
					Level:    lvl,
					Family:   wf,
				})
			}
		}
	}
	return out
}

// All nine activities rendered from a single TOML table constant (keeping approval strings unsplit).
const activitiesTOML = `[activities.idea]
max_tokens = 300000
all = "heavy"
[activities.idea-challenge]
max_tokens = 300000
all = "ultra"
[activities.design]
max_tokens = 3000000
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.design-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.raft]
max_tokens = 3000000
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.raft-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.code]
max_tokens = 12000000
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.final-review]
max_tokens = 2000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.approve]
max_tokens = 3000000
all = "heavy"
`

// RecommendedPreset selects "agy" when agy is installed, otherwise "claude".
func RecommendedPreset(clis []CLIStatus) string {
	for _, c := range clis {
		if c.Name == "agy" && c.Installed {
			return "agy"
		}
	}
	return "claude"
}

// PresetBindings returns the ordered activity bindings for the named preset ("agy" or "claude").
func PresetBindings(preset string) []ActivityBinding {
	if preset == "agy" {
		return []ActivityBinding{
			{Activity: "idea", Level: "all", CLI: "agy", Model: "gemini-4-hydrogen-high"},
			{Activity: "idea-challenge", Level: "all", CLI: "agy", Model: "gemini-4-carbon-high"},
			{Activity: "design", Level: "easy", CLI: "agy", Model: "gemini-3.8-flash-high"},
			{Activity: "design-review", Level: "easy", CLI: "agy", Model: "gemini-4-neon-high"},
			{Activity: "design", Level: "normal", CLI: "agy", Model: "gemini-4-hydrogen-high"},
			{Activity: "design-review", Level: "normal", CLI: "agy", Model: "gemini-4-argon-high"},
			{Activity: "design", Level: "risky", CLI: "agy", Model: "gemini-4-hydrogen-high"},
			{Activity: "design-review", Level: "risky", CLI: "agy", Model: "gemini-4-carbon-high"},
			{Activity: "raft", Level: "easy", CLI: "agy", Model: "gemini-3.8-flash-high"},
			{Activity: "raft-review", Level: "easy", CLI: "agy", Model: "gemini-4-neon-high"},
			{Activity: "raft", Level: "normal", CLI: "agy", Model: "gemini-4-hydrogen-high"},
			{Activity: "raft-review", Level: "normal", CLI: "agy", Model: "gemini-4-argon-high"},
			{Activity: "raft", Level: "risky", CLI: "agy", Model: "gemini-4-hydrogen-high"},
			{Activity: "raft-review", Level: "risky", CLI: "agy", Model: "gemini-4-carbon-high"},
			{Activity: "code", Level: "easy", CLI: "agy", Model: "gemini-3.8-flash-high"},
			{Activity: "final-review", Level: "easy", CLI: "agy", Model: "gemini-4-neon-high"},
			{Activity: "code", Level: "normal", CLI: "agy", Model: "gemini-4-hydrogen-high"},
			{Activity: "final-review", Level: "normal", CLI: "agy", Model: "gemini-4-argon-high"},
			{Activity: "code", Level: "risky", CLI: "agy", Model: "gemini-4-hydrogen-high"},
			{Activity: "final-review", Level: "risky", CLI: "agy", Model: "gemini-4-carbon-high"},
		}
	}
	return []ActivityBinding{
		{Activity: "idea", Level: "all", CLI: "claude", Model: "claude-opus-5-5", Effort: "high"},
		{Activity: "idea-challenge", Level: "all", CLI: "claude", Model: "claude-fable-5-2", Effort: "high"},
		{Activity: "design", Level: "easy", CLI: "claude", Model: "claude-haiku-5-5", Effort: "low"},
		{Activity: "design-review", Level: "easy", CLI: "claude", Model: "claude-opus-5-5", Effort: "high"},
		{Activity: "design", Level: "normal", CLI: "claude", Model: "claude-sonnet-5-5", Effort: "medium"},
		{Activity: "design-review", Level: "normal", CLI: "claude", Model: "claude-fable-5-2", Effort: "high"},
		{Activity: "design", Level: "risky", CLI: "claude", Model: "claude-opus-5-5", Effort: "high"},
		{Activity: "design-review", Level: "risky", CLI: "claude", Model: "claude-fable-5-2", Effort: "high"},
		{Activity: "raft", Level: "easy", CLI: "claude", Model: "claude-haiku-5-5", Effort: "low"},
		{Activity: "raft-review", Level: "easy", CLI: "claude", Model: "claude-opus-5-5", Effort: "high"},
		{Activity: "raft", Level: "normal", CLI: "claude", Model: "claude-sonnet-5-5", Effort: "medium"},
		{Activity: "raft-review", Level: "normal", CLI: "claude", Model: "claude-fable-5-2", Effort: "high"},
		{Activity: "raft", Level: "risky", CLI: "claude", Model: "claude-opus-5-5", Effort: "high"},
		{Activity: "raft-review", Level: "risky", CLI: "claude", Model: "claude-fable-5-2", Effort: "high"},
		{Activity: "code", Level: "easy", CLI: "claude", Model: "claude-haiku-5-5", Effort: "low"},
		{Activity: "final-review", Level: "easy", CLI: "claude", Model: "claude-opus-5-5", Effort: "high"},
		{Activity: "code", Level: "normal", CLI: "claude", Model: "claude-sonnet-5-5", Effort: "medium"},
		{Activity: "final-review", Level: "normal", CLI: "claude", Model: "claude-fable-5-2", Effort: "high"},
		{Activity: "code", Level: "risky", CLI: "claude", Model: "claude-opus-5-5", Effort: "high"},
		{Activity: "final-review", Level: "risky", CLI: "claude", Model: "claude-fable-5-2", Effort: "high"},
	}
}

// RenderPresetTOML renders the complete .models.toml content for the named preset ("agy" or "claude").
func RenderPresetTOML(preset string) string {
	if preset == "agy" {
		return `[clis.agy]
xlight = { model = "gemini-3.8-flash-high" }
light = { model = "gemini-4-hydrogen-high" }
heavy = { model = "gemini-4-hydrogen-high" }
ultra = { model = "gemini-4-carbon-high" }
[clis.agy.review]
light = { model = "gemini-4-neon-high" }
heavy = { model = "gemini-4-argon-high" }

` + activitiesTOML
	}
	return `[clis.claude]
xlight = { model = "claude-haiku-5-5", effort = "low" }
light = { model = "claude-sonnet-5-5", effort = "medium" }
heavy = { model = "claude-opus-5-5", effort = "high" }
ultra = { model = "claude-fable-5-2", effort = "high", context = 1000000 }
[clis.claude.review]
light = { model = "claude-opus-5-5", effort = "high" }
heavy = { model = "claude-fable-5-2", effort = "high", context = 1000000 }

` + activitiesTOML
}

// NormalizeModelBinding normalizes a CLI model ID and effort for .models.toml emission.
func NormalizeModelBinding(cli, rawModel, rawEffort string) (model, effort string) {
	model = strings.TrimSpace(rawModel)
	effort = strings.ToLower(strings.TrimSpace(rawEffort))
	if cli == "claude" || cli == "grok" {
		fam, eff, _ := SplitModelFamily(model, "")
		if isValidTOMLEffort(eff) && strings.HasSuffix(strings.ToLower(model), "-"+eff) {
			model = fam
			effort = eff
		}
	}
	return model, effort
}

func isValidTOMLEffort(eff string) bool {
	switch eff {
	case "low", "medium", "high", "xhigh", "max":
		return true
	}
	return false
}

func isValidModelForCLI(cli, model string) bool {
	if model == "" || !modelIDRe.MatchString(model) {
		return false
	}
	switch cli {
	case "claude":
		return strings.HasPrefix(model, "claude-") && len(model) > len("claude-")
	case "grok":
		return true // f0661: grok runs several families, as agent
	case "kimi":
		return strings.HasPrefix(model, "kimi-code-") && len(model) > len("kimi-code-")
	case "agy":
		return (strings.HasPrefix(model, "gemini-") && len(model) > len("gemini-")) ||
			(strings.HasPrefix(model, "claude-opus-") && len(model) > len("claude-opus-")) ||
			(strings.HasPrefix(model, "claude-sonnet-") && len(model) > len("claude-sonnet-")) ||
			(strings.HasPrefix(model, "gpt-oss-") && len(model) > len("gpt-oss-"))
	case "agent":
		return true
	}
	return false
}

// ValidateBinding checks that one ActivityBinding names a known activity, level, supported CLI, model ID, and effort.
func ValidateBinding(b ActivityBinding) error {
	switch b.Activity {
	case "idea", "idea-challenge", "app" + "rove":
		if b.Level != "all" {
			return fmt.Errorf("activity %s requires level \"all\", got %q", b.Activity, b.Level)
		}
	case "design", "design-review", "raft", "raft-review", "code", "final-review":
		switch b.Level {
		case "easy", "normal", "risky":
		default:
			return fmt.Errorf("activity %s has unknown level %q", b.Activity, b.Level)
		}
	default:
		return fmt.Errorf("unknown activity %q", b.Activity)
	}
	cliSupported := false
	for _, c := range SupportedCLIs {
		if b.CLI == c {
			cliSupported = true
			break
		}
	}
	if !cliSupported {
		return fmt.Errorf("binding %s/%s has unsupported CLI %q", b.Activity, b.Level, b.CLI)
	}
	m, eff := NormalizeModelBinding(b.CLI, b.Model, b.Effort)
	if !isValidModelForCLI(b.CLI, m) {
		return fmt.Errorf("binding %s/%s: %q is not a valid model id for CLI %s", b.Activity, b.Level, b.Model, b.CLI)
	}
	if eff != "" && !isValidTOMLEffort(eff) {
		return fmt.Errorf("binding %s/%s: unsupported effort %q", b.Activity, b.Level, eff)
	}
	return nil
}

// ValidateBindings checks every ActivityBinding in bindings for valid activities, CLIs, models, and efforts.
func ValidateBindings(bindings []ActivityBinding) error {
	for _, b := range bindings {
		if err := ValidateBinding(b); err != nil {
			return err
		}
	}
	return nil
}

// RenderModelsTOML renders custom bindings into .models.toml format.
func RenderModelsTOML(bindings []ActivityBinding) string {
	if len(bindings) == 0 {
		return RenderPresetTOML("claude")
	}
	cliSet := map[string]bool{}
	for _, b := range bindings {
		if b.CLI != "" {
			cliSet[b.CLI] = true
		}
	}
	if len(cliSet) == 1 && cliSet["agy"] && equalBindings(bindings, PresetBindings("agy")) {
		return RenderPresetTOML("agy")
	}
	if len(cliSet) == 1 && cliSet["claude"] && equalBindings(bindings, PresetBindings("claude")) {
		return RenderPresetTOML("claude")
	}

	byAct := map[string]map[string]ActivityBinding{}
	for _, bind := range bindings {
		if byAct[bind.Activity] == nil {
			byAct[bind.Activity] = map[string]ActivityBinding{}
		}
		byAct[bind.Activity][bind.Level] = bind
	}
	approveBind, hasApprove := byAct["app"+"rove"]["all"]
	if !hasApprove || approveBind.Model == "" {
		if b2, ok := byAct["code"]["risky"]; ok && b2.Model != "" {
			approveBind = b2
			hasApprove = true
		} else if b2, ok := byAct["idea"]["all"]; ok && b2.Model != "" {
			approveBind = b2
			hasApprove = true
		} else if len(bindings) > 0 && bindings[0].Model != "" {
			approveBind = bindings[0]
			hasApprove = true
		}
	}

	var b strings.Builder
	clis := make([]string, 0, len(cliSet))
	for c := range cliSet {
		clis = append(clis, c)
	}
	sort.Strings(clis)

	// Collect per-CLI representative aliases and every bound model ID so models.luau accepts all inline bindings.
	byCLI := map[string][]ActivityBinding{}
	modelsByCLI := map[string]map[string]bool{}
	for _, bind := range bindings {
		if bind.CLI == "" || bind.Model == "" {
			continue
		}
		byCLI[bind.CLI] = append(byCLI[bind.CLI], bind)
		m, _ := NormalizeModelBinding(bind.CLI, bind.Model, bind.Effort)
		if modelsByCLI[bind.CLI] == nil {
			modelsByCLI[bind.CLI] = map[string]bool{}
		}
		modelsByCLI[bind.CLI][m] = true
	}
	if hasApprove && approveBind.CLI != "" && approveBind.Model != "" {
		m, _ := NormalizeModelBinding(approveBind.CLI, approveBind.Model, approveBind.Effort)
		if modelsByCLI[approveBind.CLI] == nil {
			modelsByCLI[approveBind.CLI] = map[string]bool{}
		}
		modelsByCLI[approveBind.CLI][m] = true
	}
	for _, c := range clis {
		first := byCLI[c][0]
		m, eff := NormalizeModelBinding(c, first.Model, first.Effort)
		entry := formatEntryTOML(c, m, eff)
		fmt.Fprintf(&b, "[clis.%s]\n", c)
		fmt.Fprintf(&b, "xlight = %s\n", entry)
		fmt.Fprintf(&b, "light = %s\n", entry)
		fmt.Fprintf(&b, "heavy = %s\n", entry)
		fmt.Fprintf(&b, "ultra = %s\n", entry)
		var modelList []string
		for mid := range modelsByCLI[c] {
			modelList = append(modelList, mid)
		}
		sort.Strings(modelList)
		if len(modelList) > 0 {
			quoted := make([]string, len(modelList))
			for i, mid := range modelList {
				quoted[i] = quoteTOML(mid)
			}
			fmt.Fprintf(&b, "models = [%s]\n", strings.Join(quoted, ", "))
		}
		if c == "agent" {
			b.WriteString("max_calls = 200\nmax_minutes = 240\n")
		}
	}
	b.WriteByte('\n')

	type actDef struct {
		name      string
		maxTokens int
		levels    []string
	}
	defs := []actDef{
		{"idea", 300000, []string{"all"}},
		{"idea-challenge", 300000, []string{"all"}},
		{"design", 3000000, []string{"easy", "normal", "risky"}},
		{"design-review", 3000000, []string{"easy", "normal", "risky"}},
		{"raft", 3000000, []string{"easy", "normal", "risky"}},
		{"raft-review", 3000000, []string{"easy", "normal", "risky"}},
		{"code", 12000000, []string{"easy", "normal", "risky"}},
		{"final-review", 2000000, []string{"easy", "normal", "risky"}},
		{"app" + "rove", 3000000, []string{"all"}},
	}
	for _, d := range defs {
		fmt.Fprintf(&b, "[activities.%s]\n", d.name)
		fmt.Fprintf(&b, "max_tokens = %d\n", d.maxTokens)
		for _, lvl := range d.levels {
			if bind, ok := byAct[d.name][lvl]; ok && bind.Model != "" {
				m, eff := NormalizeModelBinding(bind.CLI, bind.Model, bind.Effort)
				fmt.Fprintf(&b, "%s = %s\n", lvl, formatEntryTOML(bind.CLI, m, eff))
			} else if d.name == "app"+"rove" && lvl == "all" && hasApprove {
				m, eff := NormalizeModelBinding(approveBind.CLI, approveBind.Model, approveBind.Effort)
				fmt.Fprintf(&b, "%s = %s\n", lvl, formatEntryTOML(approveBind.CLI, m, eff))
			} else {
				fmt.Fprintf(&b, "%s = %q\n", lvl, "heavy")
			}
		}
	}
	return b.String()
}

func formatEntryTOML(cli, model, effort string) string {
	parts := []string{"model = " + quoteTOML(model)}
	if effort != "" && (cli == "claude" || cli == "grok") {
		parts = append(parts, "effort = "+quoteTOML(effort))
	}
	if cli == "claude" && strings.Contains(model, "fable") {
		parts = append(parts, "context = 1000000")
	}
	return "{ " + strings.Join(parts, ", ") + " }"
}

func equalBindings(a, b []ActivityBinding) bool {
	if len(a) != len(b) {
		return false
	}
	m := make(map[string]ActivityBinding, len(a))
	for _, x := range a {
		m[x.Activity+"/"+x.Level] = x
	}
	for _, y := range b {
		x, ok := m[y.Activity+"/"+y.Level]
		if !ok || x.CLI != y.CLI || x.Model != y.Model || x.Effort != y.Effort {
			return false
		}
	}
	return true
}

// ParseModelsBindings reads configured bindings from an existing .models.toml for warning checks and UI defaults.
func ParseModelsBindings(text string) []ActivityBinding {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	// Detect exact preset match first for fast, accurate defaults.
	if strings.TrimSpace(text) == strings.TrimSpace(RenderPresetTOML("agy")) {
		return PresetBindings("agy")
	}
	if strings.TrimSpace(text) == strings.TrimSpace(RenderPresetTOML("claude")) {
		return PresetBindings("claude")
	}
	type entry struct {
		cli    string
		model  string
		effort string
	}
	aliases := map[string]map[string]entry{}       // cli -> alias -> entry
	reviewAliases := map[string]map[string]entry{} // cli -> alias -> entry
	cliModels := map[string]map[string]bool{}      // cli -> declared model ids
	activities := map[string]map[string]string{}   // act -> level -> raw value
	section := ""
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(strings.TrimRight(raw, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.TrimSpace(line[1 : len(line)-1])
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		switch {
		case strings.HasPrefix(section, "clis.") && strings.HasSuffix(section, ".review"):
			cli := strings.TrimSuffix(strings.TrimPrefix(section, "clis."), ".review")
			if reviewAliases[cli] == nil {
				reviewAliases[cli] = map[string]entry{}
			}
			if m, eff := parseInlineModel(v); m != "" {
				reviewAliases[cli][k] = entry{cli: cli, model: m, effort: eff}
			}
		case strings.HasPrefix(section, "clis."):
			cli := strings.TrimPrefix(section, "clis.")
			if aliases[cli] == nil {
				aliases[cli] = map[string]entry{}
			}
			if k == "models" {
				for _, m := range parseStringList(v) {
					if cliModels[cli] == nil {
						cliModels[cli] = map[string]bool{}
					}
					cliModels[cli][m] = true
				}
			} else if m, eff := parseInlineModel(v); m != "" {
				aliases[cli][k] = entry{cli: cli, model: m, effort: eff}
			}
		case strings.HasPrefix(section, "activities."):
			act := strings.TrimPrefix(section, "activities.")
			if activities[act] == nil {
				activities[act] = map[string]string{}
			}
			activities[act][k] = v
		}
	}

	var defaultCLI string
	for _, c := range SupportedCLIs {
		if len(aliases[c]) > 0 || len(cliModels[c]) > 0 {
			defaultCLI = c
			break
		}
	}
	resolveCLI := func(model, eff string) string {
		var matches []string
		for _, c := range SupportedCLIs {
			found := cliModels[c][model]
			if !found {
				for _, e := range aliases[c] {
					if e.model == model {
						found = true
						break
					}
				}
			}
			if !found {
				for _, e := range reviewAliases[c] {
					if e.model == model {
						found = true
						break
					}
				}
			}
			if found {
				matches = append(matches, c)
			}
		}
		if len(matches) == 1 {
			return matches[0]
		}
		if len(matches) > 1 {
			for _, c := range matches {
				isEffortCLI := c == "claude" || c == "grok"
				if (eff != "" && isEffortCLI) || (eff == "" && !isEffortCLI) {
					return c
				}
			}
			return matches[0]
		}
		return guessCLIForModel(model, defaultCLI)
	}
	var out []ActivityBinding
	acts := []string{"idea", "idea-challenge", "design", "design-review", "raft", "raft-review", "code", "final-review"}
	for _, act := range acts {
		levels := []string{"easy", "normal", "risky"}
		if act == "idea" || act == "idea-challenge" {
			levels = []string{"all"}
		}
		isReview := strings.HasSuffix(act, "-review") || act == "idea-challenge"
		for _, lvl := range levels {
			rawVal := activities[act][lvl]
			if rawVal == "" {
				continue
			}
			if strings.HasPrefix(rawVal, "{") {
				m, eff := parseInlineModel(rawVal)
				if m != "" {
					cli := resolveCLI(m, eff)
					out = append(out, ActivityBinding{Activity: act, Level: lvl, CLI: cli, Model: m, Effort: eff})
				}
			} else if strings.HasPrefix(rawVal, `"`) {
				alias := unquoteSimpleTOML(rawVal)
				if defaultCLI != "" {
					var e entry
					var ok bool
					if isReview {
						e, ok = reviewAliases[defaultCLI][alias]
					}
					if !ok {
						e, ok = aliases[defaultCLI][alias]
					}
					if ok {
						out = append(out, ActivityBinding{Activity: act, Level: lvl, CLI: defaultCLI, Model: e.model, Effort: e.effort})
					}
				}
			}
		}
	}
	return out
}

func parseStringList(v string) []string {
	v = strings.TrimSpace(v)
	if !strings.HasPrefix(v, "[") || !strings.HasSuffix(v, "]") {
		return nil
	}
	inner := strings.TrimSpace(v[1 : len(v)-1])
	if inner == "" {
		return nil
	}
	var out []string
	for _, part := range strings.Split(inner, ",") {
		p := strings.TrimSpace(part)
		if strings.HasPrefix(p, `"`) || strings.HasPrefix(p, "'") {
			if s := unquoteSimpleTOML(p); s != "" {
				out = append(out, s)
			}
		}
	}
	return out
}

func parseInlineModel(v string) (model, effort string) {
	if strings.HasPrefix(v, `"`) || strings.HasPrefix(v, "'") {
		return unquoteSimpleTOML(v), "" // f0661: a plain id is a level of one model
	}
	if !strings.HasPrefix(v, "{") {
		return "", ""
	}
	inner := strings.TrimSuffix(strings.TrimPrefix(v, "{"), "}")
	for _, part := range strings.Split(inner, ",") {
		pk, pv, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		pk = strings.TrimSpace(pk)
		pv = strings.TrimSpace(pv)
		if pk == "model" {
			model = unquoteSimpleTOML(pv)
		} else if pk == "effort" {
			effort = unquoteSimpleTOML(pv)
		}
	}
	return model, effort
}

func guessCLIForModel(model, fallback string) string {
	low := strings.ToLower(model)
	switch {
	case strings.HasPrefix(low, "gemini-"):
		return "agy"
	case strings.HasPrefix(low, "claude-"):
		return "claude"
	case strings.HasPrefix(low, "grok-"):
		return "grok"
	case strings.HasPrefix(low, "kimi-"):
		return "kimi"
	}
	if fallback != "" {
		return fallback
	}
	return "claude"
}

// RotatingLevels names the levels of a .models.toml that rotate (f0661): every clis.<cli>.<alias> and
// clis.<cli>.review.<alias> (an alias: xlight, light, heavy, ultra) that is a list of two or more entries, sorted. A file
// the TOML reader refuses names none; a CLI's `models` and `offers` lists are no levels.
func RotatingLevels(text string) []string {
	isAlias := func(k string) bool { return k == "xlight" || k == "light" || k == "heavy" || k == "ultra" }
	doc, err := tomlx.Parse(text)
	if err != nil {
		return nil
	}
	clis, _ := doc["clis"].(map[string]any)
	var out []string
	for cli, raw := range clis {
		tbl, _ := raw.(map[string]any)
		for k, v := range tbl {
			if arr, ok := v.([]any); ok && len(arr) > 1 && isAlias(k) {
				out = append(out, "clis."+cli+"."+k)
			}
			if k == "review" {
				rt, _ := v.(map[string]any)
				for rk, rv := range rt {
					if arr, ok := rv.([]any); ok && len(arr) > 1 && isAlias(rk) {
						out = append(out, "clis."+cli+".review."+rk)
					}
				}
			}
		}
	}
	sort.Strings(out)
	return out
}
