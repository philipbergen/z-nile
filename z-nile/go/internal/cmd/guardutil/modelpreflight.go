package guardutil

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"znile/internal/gitx"
	"znile/internal/proc"
)

// PreflightTimeout is the wall-clock limit for each live CLI model catalog probe.
const PreflightTimeout = 60 * time.Second

// PreflightCacheTTL is how long a successful live CLI catalog probe result is reused.
const PreflightCacheTTL = 5 * time.Minute

// ConfiguredEntry describes one model configured in .models.toml for a specific CLI.
type ConfiguredEntry struct {
	CLI    string
	Key    string
	Model  string
	Effort string
}

// CatalogCommand describes the non-interactive catalog command for a worker CLI.
type CatalogCommand struct {
	CLI   string
	Args  []string
	Label string
}

// MissingEntry describes a configured model absent from a CLI's live catalog and its ranked replacements.
type MissingEntry struct {
	Key          string
	Model        string
	ExpectedID   string
	Replacements []string
}

// CliCheck summarizes the live model catalog evaluation for one CLI.
type CliCheck struct {
	CLI             string
	Status          string
	Detail          string
	Missing         []MissingEntry
	Available       []string
	ConfiguredCount int
}

// ProbeResult captures the raw result of running a CLI's live model catalog command.
type ProbeResult struct {
	OK         bool
	Stdout     string
	Stderr     string
	Code       int
	TimedOut   bool
	GuardError string
}

// CatalogCommands maps each probeable CLI name to its non-interactive catalog command.
var CatalogCommands = map[string]CatalogCommand{
	"agy":   {CLI: "agy", Args: []string{"models"}, Label: "agy models"},
	"grok":  {CLI: "grok", Args: []string{"models"}, Label: "grok models"},
	"agent": {CLI: "agent", Args: []string{"models"}, Label: "agent models"},
	"kimi":  {CLI: "kimi", Args: []string{"provider", "list", "--json"}, Label: "kimi provider list --json"},
}

var (
	agyTabRe   = regexp.MustCompile(`^(\S+)\t`)
	agySpRe    = regexp.MustCompile(`^(\S+)  +`)
	grokListRe = regexp.MustCompile(`^\s+[-*] (\S+)`)
	agentRowRe = regexp.MustCompile(`^(\S+) - `)
	prefixRe   = regexp.MustCompile(`^([a-z0-9]+)-`)
)

func hasXhigh(id string) bool {
	lower := strings.ToLower(id)
	return IdentityOf(id).Effort == "xhigh" || strings.Contains(lower, "xhigh")
}

func firstNonEmptyLine(s string) string {
	t := strings.TrimSpace(s)
	if nl := strings.IndexByte(t, '\n'); nl >= 0 {
		return t[:nl]
	}
	return t
}

// ParseCatalog parses stdout from cliName's live catalog command into sorted deduplicated model IDs.
func ParseCatalog(cliName, stdout string) ([]string, error) {
	seen := make(map[string]bool)
	out := make([]string, 0)
	add := func(id string) {
		if id != "" && IsModelID(id) && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}

	switch cliName {
	case "kimi":
		var decoded map[string]any
		if err := json.Unmarshal([]byte(stdout), &decoded); err != nil {
			return []string{}, fmt.Errorf("invalid JSON or missing models map")
		}
		modelsMap, ok := decoded["models"].(map[string]any)
		if !ok {
			return []string{}, fmt.Errorf("invalid JSON or missing models map")
		}
		for rawKey := range modelsMap {
			norm := rawKey
			if strings.HasPrefix(rawKey, "kimi-code/") {
				norm = "kimi-code-" + strings.TrimPrefix(rawKey, "kimi-code/")
			}
			add(norm)
		}
	case "agy", "grok", "agent":
		for _, rawLine := range strings.Split(stdout, "\n") {
			clean := strings.TrimRight(rawLine, "\r")
			line := clean
			if idx := strings.LastIndexByte(clean, '\r'); idx >= 0 {
				line = clean[idx+1:]
			}
			line = strings.TrimRight(line, " \t\v\f")
			if line == "" {
				continue
			}
			switch cliName {
			case "agy":
				if m := agyTabRe.FindStringSubmatch(line); m != nil {
					add(m[1])
				} else if m := agySpRe.FindStringSubmatch(line); m != nil {
					add(m[1])
				}
			case "grok":
				if m := grokListRe.FindStringSubmatch(line); m != nil {
					add(m[1])
				}
			case "agent":
				if m := agentRowRe.FindStringSubmatch(line); m != nil {
					add(m[1])
				}
			}
		}
	default:
		return []string{}, fmt.Errorf("unsupported catalog CLI %s", cliName)
	}

	sort.Strings(out)
	if len(out) == 0 {
		return []string{}, fmt.Errorf("returned no models")
	}
	return out, nil
}

// ConfiguredEntries collects every configured model entry from layers (optionally filtered to cliFilter), sorted by (CLI, Key).
func ConfiguredEntries(layers []ModelsLayer, cliFilter string) ([]ConfiguredEntry, error) {
	cfg, err := Config(layers)
	if err != nil {
		return nil, err
	}
	entries := make([]ConfiguredEntry, 0)
	pushSetting := func(cliName, key string, s Setting) {
		if s.Model != "" {
			entries = append(entries, ConfiguredEntry{
				CLI:    cliName,
				Key:    key,
				Model:  s.Model,
				Effort: s.Effort,
			})
		}
		for i, extra := range s.Rest {
			if extra.Model != "" {
				entries = append(entries, ConfiguredEntry{
					CLI:    cliName,
					Key:    fmt.Sprintf("%s[%d]", key, i+2),
					Model:  extra.Model,
					Effort: extra.Effort,
				})
			}
		}
	}

	if !cfg.Legacy {
		for _, cliName := range CLIs {
			if cliFilter != "" && cliName != cliFilter {
				continue
			}
			def, ok := cfg.CLIs[cliName]
			if !ok {
				continue
			}
			for _, alias := range Aliases {
				if s, has := def.Aliases[alias]; has {
					pushSetting(cliName, fmt.Sprintf("[clis.%s].%s", cliName, alias), s)
				} else if cfg.Catalog != nil {
					if cd := catalogLevel(cliName, &def, cfg.Catalog, alias); cd != nil {
						pushSetting(cliName, fmt.Sprintf("[clis.%s].%s", cliName, alias), *cd)
					}
				}
			}
			for _, alias := range Aliases {
				if rs, has := def.Review[alias]; has {
					pushSetting(cliName, fmt.Sprintf("[clis.%s.review].%s", cliName, alias), rs)
				}
			}
			for i, m := range def.Models {
				entries = append(entries, ConfiguredEntry{
					CLI:   cliName,
					Key:   fmt.Sprintf("[clis.%s].models[%d]", cliName, i+1),
					Model: m,
				})
			}
		}
		for _, act := range Activities {
			aDef, ok := cfg.Activities[act]
			if !ok {
				continue
			}
			for _, lvl := range LevelsOf(act) {
				s, has := aDef.Settings[lvl]
				if !has || s.Model == "" {
					continue
				}
				lookupLvl := lvl
				if lookupLvl == "all" {
					lookupLvl = "normal"
				}
				for _, cliName := range CLIs {
					if cliFilter != "" && cliName != cliFilter {
						continue
					}
					if _, hasCLI := cfg.CLIs[cliName]; !hasCLI {
						continue
					}
					okSpec, _, _ := ResolveActivityErr(layers, cliName, act, lookupLvl, "", "")
					if okSpec != nil && okSpec.Model == s.Model {
						pushSetting(cliName, fmt.Sprintf("[activities.%s].%s", act, lvl), s)
					}
				}
			}
		}
	} else {
		roles := make(map[string]map[string]any)
		fallbacks := make(map[string]map[string]any)
		for _, layer := range layers {
			for rName, fields := range layer.Roles {
				if roles[rName] == nil {
					roles[rName] = make(map[string]any)
				}
				for k, v := range fields {
					roles[rName][k] = v
				}
			}
			for fbCLI, fields := range layer.Fallbacks {
				if fallbacks[fbCLI] == nil {
					fallbacks[fbCLI] = make(map[string]any)
				}
				for k, v := range fields {
					fallbacks[fbCLI][k] = v
				}
			}
		}
		for _, rName := range SortedKeys(roles) {
			r := roles[rName]
			cliName := strField(r, "cli")
			model := strField(r, "model")
			if cliName != "" && model != "" && (cliFilter == "" || cliName == cliFilter) {
				entries = append(entries, ConfiguredEntry{
					CLI:    cliName,
					Key:    fmt.Sprintf("[roles.%s].model", rName),
					Model:  model,
					Effort: strField(r, "effort"),
				})
			}
		}
		for _, fbCLI := range SortedKeys(fallbacks) {
			fb := fallbacks[fbCLI]
			model := strField(fb, "model")
			if model != "" && (cliFilter == "" || fbCLI == cliFilter) {
				entries = append(entries, ConfiguredEntry{
					CLI:   fbCLI,
					Key:   fmt.Sprintf("[fallback.%s].model", fbCLI),
					Model: model,
				})
			}
		}
	}

	sort.Slice(entries, func(i, j int) bool {
		if entries[i].CLI != entries[j].CLI {
			return entries[i].CLI < entries[j].CLI
		}
		return entries[i].Key < entries[j].Key
	})
	return entries, nil
}

// MatchesCatalog reports whether entry is present in catalogSet and returns the looked-up ID.
func MatchesCatalog(cliName string, entry ConfiguredEntry, catalogSet map[string]bool) (bool, string) {
	if cliName == "agent" {
		if entry.Effort != "" {
			combined := entry.Model + "-" + entry.Effort
			if catalogSet[combined] || catalogSet[entry.Model] {
				return true, combined
			}
			return false, combined
		}
		if catalogSet[entry.Model] {
			return true, entry.Model
		}
		wantFamily := strings.ToLower(entry.Model)
		for cid := range catalogSet {
			if IdentityOf(cid).Family == wantFamily {
				return true, entry.Model
			}
		}
		return false, entry.Model
	}
	return catalogSet[entry.Model], entry.Model
}

// SuggestReplacements ranks candidate catalog IDs for missingID by family, provider+effort, provider, and xhigh tie-breaker.
func SuggestReplacements(missingID string, catalogIDs []string, limit int) []string {
	if limit <= 0 {
		limit = 8
	}
	wantIdent := IdentityOf(missingID)
	wantPrefix := ""
	if m := prefixRe.FindStringSubmatch(strings.ToLower(missingID)); m != nil {
		wantPrefix = m[1]
	}
	type candidate struct {
		id    string
		tier  int
		xhigh int
	}
	cands := make([]candidate, 0, len(catalogIDs))
	for _, cid := range catalogIDs {
		if cid == "auto" {
			continue
		}
		ident := IdentityOf(cid)
		prefix := ""
		if m := prefixRe.FindStringSubmatch(strings.ToLower(cid)); m != nil {
			prefix = m[1]
		}
		tier := 4
		if ident.Family == wantIdent.Family {
			tier = 1
		} else if wantPrefix != "" && prefix == wantPrefix && wantIdent.Effort != "" && ident.Effort == wantIdent.Effort {
			tier = 2
		} else if wantPrefix != "" && prefix == wantPrefix {
			tier = 3
		}
		xh := 0
		if hasXhigh(cid) {
			xh = 1
		}
		cands = append(cands, candidate{id: cid, tier: tier, xhigh: xh})
	}
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].tier != cands[j].tier {
			return cands[i].tier < cands[j].tier
		}
		if cands[i].xhigh != cands[j].xhigh {
			return cands[i].xhigh < cands[j].xhigh
		}
		return cands[i].id < cands[j].id
	})
	n := limit
	if len(cands) < n {
		n = len(cands)
	}
	out := make([]string, n)
	for i := 0; i < n; i++ {
		out[i] = cands[i].id
	}
	return out
}

// EvaluateCLI evaluates one CLI's configured entries against its installed state and live catalog probe result.
func EvaluateCLI(cliName string, entries []ConfiguredEntry, installed bool, probe *ProbeResult) CliCheck {
	if !installed {
		return CliCheck{
			CLI:             cliName,
			Status:          "warn",
			Detail:          fmt.Sprintf("%s not installed on PATH (skipped)", cliName),
			Missing:         []MissingEntry{},
			Available:       []string{},
			ConfiguredCount: len(entries),
		}
	}
	cmd, ok := CatalogCommands[cliName]
	if !ok {
		return CliCheck{
			CLI:             cliName,
			Status:          "warn",
			Detail:          fmt.Sprintf("%s has no live model catalog command (skipped)", cliName),
			Missing:         []MissingEntry{},
			Available:       []string{},
			ConfiguredCount: len(entries),
		}
	}
	if probe == nil {
		return CliCheck{
			CLI:             cliName,
			Status:          "fail",
			Detail:          fmt.Sprintf("live model catalog for %s was not probed", cliName),
			Missing:         []MissingEntry{},
			Available:       []string{},
			ConfiguredCount: len(entries),
		}
	}
	if probe.GuardError != "" {
		return CliCheck{
			CLI:             cliName,
			Status:          "fail",
			Detail:          probe.GuardError,
			Missing:         []MissingEntry{},
			Available:       []string{},
			ConfiguredCount: len(entries),
		}
	}
	if probe.TimedOut {
		return CliCheck{
			CLI:             cliName,
			Status:          "fail",
			Detail:          fmt.Sprintf("%s timed out after %ds", cmd.Label, int(PreflightTimeout.Seconds())),
			Missing:         []MissingEntry{},
			Available:       []string{},
			ConfiguredCount: len(entries),
		}
	}
	if !probe.OK {
		reason := firstNonEmptyLine(probe.Stderr)
		if reason == "" {
			reason = fmt.Sprintf("exit %d", probe.Code)
		}
		return CliCheck{
			CLI:             cliName,
			Status:          "fail",
			Detail:          fmt.Sprintf("%s failed (%s)", cmd.Label, reason),
			Missing:         []MissingEntry{},
			Available:       []string{},
			ConfiguredCount: len(entries),
		}
	}
	catalogIDs, parseErr := ParseCatalog(cliName, probe.Stdout)
	if parseErr != nil {
		return CliCheck{
			CLI:             cliName,
			Status:          "fail",
			Detail:          fmt.Sprintf("%s could not be parsed (%s)", cmd.Label, parseErr.Error()),
			Missing:         []MissingEntry{},
			Available:       []string{},
			ConfiguredCount: len(entries),
		}
	}
	catalogSet := make(map[string]bool, len(catalogIDs))
	for _, cid := range catalogIDs {
		catalogSet[cid] = true
	}
	missing := make([]MissingEntry, 0)
	for _, entry := range entries {
		found, expectedID := MatchesCatalog(cliName, entry, catalogSet)
		if !found {
			missing = append(missing, MissingEntry{
				Key:          entry.Key,
				Model:        entry.Model,
				ExpectedID:   expectedID,
				Replacements: SuggestReplacements(expectedID, catalogIDs, 8),
			})
		}
	}
	if len(missing) == 0 {
		return CliCheck{
			CLI:             cliName,
			Status:          "ok",
			Detail:          fmt.Sprintf("all %d configured models present in live %s catalog (%d available)", len(entries), cmd.Label, len(catalogIDs)),
			Missing:         []MissingEntry{},
			Available:       catalogIDs,
			ConfiguredCount: len(entries),
		}
	}
	parts := make([]string, 0, len(missing))
	for _, m := range missing {
		avail := "none"
		if len(m.Replacements) > 0 {
			avail = strings.Join(m.Replacements, ", ")
		}
		parts = append(parts, fmt.Sprintf("%s=%s (available: %s)", m.Key, m.Model, avail))
	}
	return CliCheck{
		CLI:             cliName,
		Status:          "fail",
		Detail:          fmt.Sprintf("stale .models.toml keys not in live %s: %s", cmd.Label, strings.Join(parts, "; ")),
		Missing:         missing,
		Available:       catalogIDs,
		ConfiguredCount: len(entries),
	}
}

// FormatRefusal formats a preflight failure for dispatch or idea, or "" when check did not fail.
func FormatRefusal(command string, check CliCheck) string {
	if check.Status != "fail" {
		return ""
	}
	return fmt.Sprintf("%s: live model preflight failed for %s: %s", command, check.CLI, check.Detail)
}

// ResolveBin scans pathEnv directly for an executable named name and returns its physical symlink-resolved path, or "".
func ResolveBin(name, pathEnv string) string {
	return ResolveBinInDir("", name, pathEnv)
}

// ResolveBinInDir scans pathEnv anchored at baseDir for an executable named name and returns its physical symlink-resolved path, or "".
func ResolveBinInDir(baseDir, name, pathEnv string) string {
	if name == "" || pathEnv == "" {
		return ""
	}
	for _, dir := range filepath.SplitList(pathEnv) {
		if dir == "" {
			dir = "."
		}
		if !filepath.IsAbs(dir) && baseDir != "" {
			dir = filepath.Join(baseDir, dir)
		}
		cand := filepath.Join(dir, name)
		st, err := os.Stat(cand)
		if err != nil || st.IsDir() || st.Mode()&0o111 == 0 {
			continue
		}
		resolved := cand
		if realPath, err := filepath.EvalSymlinks(cand); err == nil && realPath != "" {
			if abs, aerr := filepath.Abs(realPath); aerr == nil {
				resolved = abs
			} else {
				resolved = realPath
			}
		} else if abs, aerr := filepath.Abs(cand); aerr == nil {
			resolved = abs
		}
		if name == "git" {
			return gitx.PreferRealGit(resolved)
		}
		return resolved
	}
	return ""
}

// ProbeCLI runs cliName's live catalog command via proc.RunBounded (60s limit, 5-minute TTL cache of successful parseable results) after guard.
func ProbeCLI(ctx context.Context, cliName, bin string, env []string, guard func(string) string) ProbeResult {
	if guard != nil {
		if why := guard(bin); why != "" {
			return ProbeResult{OK: false, Code: 1, GuardError: why}
		}
	}
	cmd, ok := CatalogCommands[cliName]
	if !ok {
		return ProbeResult{OK: false, Stderr: fmt.Sprintf("no catalog command for %s", cliName), Code: 1}
	}
	cacheDir := preflightCacheDir(env)
	if cacheDir != "" {
		if cached, hit := readPreflightCache(cacheDir, cliName, bin, cmd.Args, time.Now()); hit {
			return ProbeResult{OK: true, Stdout: cached, Code: 0}
		}
	}
	if ctx == nil {
		ctx = context.Background()
	}
	var outBuf, errBuf bytes.Buffer
	res, err := proc.RunBounded(ctx, bin, cmd.Args, proc.RunOptions{
		Env:     env,
		Stdout:  &outBuf,
		Stderr:  &errBuf,
		Timeout: PreflightTimeout,
	})
	if err != nil {
		errText := errBuf.String()
		if errText == "" {
			errText = err.Error()
		}
		code := res.ExitCode
		if code == 0 {
			code = 1
		}
		return ProbeResult{
			OK:       false,
			Stdout:   outBuf.String(),
			Stderr:   errText,
			Code:     code,
			TimedOut: res.TimedOut || code == proc.ExitTimeout,
		}
	}
	stdout := outBuf.String()
	okProbe := res.ExitCode == 0 && !res.TimedOut
	if okProbe && cacheDir != "" {
		if _, parseErr := ParseCatalog(cliName, stdout); parseErr == nil {
			_ = writePreflightCache(cacheDir, cliName, bin, cmd.Args, stdout, time.Now())
		}
	}
	return ProbeResult{
		OK:       okProbe,
		Stdout:   stdout,
		Stderr:   errBuf.String(),
		Code:     res.ExitCode,
		TimedOut: res.TimedOut || res.ExitCode == proc.ExitTimeout,
	}
}

// PreflightCLI runs live catalog preflight for one installed CLI against merged .models.toml layers.
func PreflightCLI(ctx context.Context, cliName, bin string, layers []ModelsLayer, env []string, guard func(string) string) (CliCheck, error) {
	entries, err := ConfiguredEntries(layers, cliName)
	if err != nil {
		return CliCheck{}, err
	}
	if _, ok := CatalogCommands[cliName]; !ok {
		return EvaluateCLI(cliName, entries, true, nil), nil
	}
	probe := ProbeCLI(ctx, cliName, bin, env, guard)
	return EvaluateCLI(cliName, entries, true, &probe), nil
}
