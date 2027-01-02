package guardutil

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"znile/internal/dispatch"
	"znile/internal/trackerfmt"
)

// ModelsFile is the filename of the stacked model configuration file.
const ModelsFile = ".models.toml"

// DefaultStallSeconds and DefaultToolSeconds are the default dispatcher stall timeouts.
const (
	DefaultStallSeconds = 900
	DefaultToolSeconds  = 2400
	saneBound           = 1000000000
)

// Supported CLIs, runtimes, aliases, activities, pairs, and dispatch metadata matching z-nile/engine/models.luau.
var (
	CLIs = trackerfmt.ModelCLIs

	Runtimes = map[string][]string{
		"claude": {"claude-cli"},
		"grok":   {"grok-cli"},
		"agent":  {"cursor-cli"},
		"kimi":   {"kimi-cli"},
		"agy":    {"agy-cli"},
	}

	Gates      = []string{"prep", "raft", "run"}
	Aliases    = trackerfmt.ModelAliases
	Activities = []string{
		"idea", "idea-challenge", "design", "design-review",
		"raft", "raft-review", "code", "final-review", "approve",
	}
	OptionalActivities = map[string]bool{
		"talk": true,
	}
	Pairs = [][2]string{
		{"idea", "idea-challenge"},
		{"design", "design-review"},
		{"raft", "raft-review"},
		{"code", "final-review"},
	}
	CallCapped      = map[string]bool{"agent": true}
	SessionReadCLIs = map[string]bool{"claude": true, "grok": true, "agy": true, "agent": true}
	DelegatesCLIs   = map[string]bool{"agy": true, "agent": true, "grok": true}
	DispatchSteps   = map[string]DispatchStep{
		"design":        {Step: "z-design", Raft: false},
		"design-review": {Step: "zz-review", Mode: "design", Raft: false},
		"raft":          {Step: "z-raft", Raft: true},
		"raft-review":   {Step: "zz-review", Mode: "raft", Raft: true},
		"code":          {Step: "z-code", Raft: true},
		"final-review":  {Step: "zz-review", Mode: "final", Raft: true},
	}
)

// DispatchStep describes the headless dispatcher step and review mode for a delegated activity.
type DispatchStep struct {
	Step string
	Mode string
	Raft bool
}

// RoundLimits holds the maximum review rounds per stage and risk level.
type RoundLimits struct {
	Idea   int
	Design map[string]int
	Code   map[string]int
}

// Setting represents one alias reference or concrete model/effort/context entry in .models.toml.
type Setting struct {
	Alias   string
	Model   string
	Effort  string
	Context int
	Family  string
	Rest    []Setting
	Listed  bool
}

// Settings holds merged [dispatch] settings across a .models.toml walk.
type Settings struct {
	AutoMerge     []string
	StallSeconds  int
	ToolSeconds   int
	QuotaCapHours int
	Fallthrough   bool
	Fallbacks     []string
	FallbacksSet  bool
}

// WorkersConfig holds the merged [workers] settings from .models.toml.
type WorkersConfig struct {
	GateSlots     int
	RemoteSeconds int
}

// TalkConfig holds the optional [talk] table settings from .models.toml.
type TalkConfig struct {
	Terminal string
	CLI      string
	Alias    string
}

// ModelsLayer holds one parsed .models.toml file's tables.
type ModelsLayer struct {
	Path              string
	Settings          map[string]any
	Workers           map[string]int
	Roles             map[string]map[string]any
	Fallbacks         map[string]map[string]any
	Rounds            map[string]int
	CLIs              map[string]map[string]any
	Activities        map[string]map[string]any
	HasActivities     bool
	Catalog           map[string][]Setting
	Talk              map[string]string
	Families          map[string][]string
	ReviewFrontier    []string
	HasReviewFrontier bool
}

// CliDef holds one merged [clis.<cli>] configuration.
type CliDef struct {
	Aliases    map[string]Setting
	Review     map[string]Setting
	Models     []string
	Offers     []string
	Runtime    string
	MaxCalls   int
	MaxMinutes int
}

// ActivityDef holds one merged [activities.<act>] configuration.
type ActivityDef struct {
	MaxTokens    int
	Settings     map[string]Setting
	Fallbacks    []string
	FallbacksSet bool
}

// ModelsConfig holds a merged and validated .models.toml walk together with its source layers.
type ModelsConfig struct {
	Legacy     bool
	CLIs       map[string]CliDef
	Activities map[string]ActivityDef
	Catalog    map[string][]Setting
	Talk       TalkConfig
	Layers     []ModelsLayer
}

// Spec describes the resolved model, effort, runtime, and caps for running an activity or alias on a CLI.
type Spec struct {
	CLI             string
	Model           string
	Effort          string
	Rank            int
	Runtime         string
	MaxTokens       int
	MaxCalls        int
	MaxMinutes      int
	Alias           string
	Context         int
	Family          string
	SameAsAuthor    bool
	Writer          string
	Entry           int // 1-based: the entry of its level's list selected by strict preference order (c0801); 0 when unset
	Entries         int // how many entries the level holds
	Substituted     bool
	SubstitutedFrom string
	StandInAlias    string
}

// Identity holds a model ID split into family, effort suffix, and -fast flag.
type Identity struct {
	Family string
	Effort string
	Fast   bool
}

// Resolved holds a legacy role resolution across a .models.toml walk.
type Resolved struct {
	Skill       string
	Order       []string
	Specs       map[string]Spec
	Settings    Settings
	AuthorModel string
	FromRoles   bool
}

var (
	modelOfCLI = map[string][]*regexp.Regexp{
		"claude": {regexp.MustCompile(`^claude-[A-Za-z0-9._-]+$`)},
		"grok":   {regexp.MustCompile(`^[A-Za-z0-9._-]+$`)}, // f0661: grok runs several families, as agent
		"kimi":   {regexp.MustCompile(`^kimi-code-[A-Za-z0-9._-]+$`)},
		"agy": {
			regexp.MustCompile(`^gemini-[A-Za-z0-9._-]+$`),
			regexp.MustCompile(`^claude-opus-[A-Za-z0-9._-]+$`),
			regexp.MustCompile(`^claude-sonnet-[A-Za-z0-9._-]+$`),
			regexp.MustCompile(`^gpt-oss-[A-Za-z0-9._-]+$`),
		},
		"agent": {regexp.MustCompile(`^[A-Za-z0-9._-]+$`)},
	}
	oneSettingAct = map[string]bool{"approve": true}
	reviewAct     = map[string]bool{"idea-challenge": true, "design-review": true, "raft-review": true, "final-review": true}
	writerOfAct   = map[string]string{
		"design-answer": "design",
		"final-answer":  "code",
		"trace":         "code",
		"fix":           "code",
	}
	roleOfAct = map[string]string{
		"idea":           "idea",
		"idea-challenge": "idea-challenge",
		"design":         "design",
		"design-review":  "design-challenge",
		"raft":           "raft",
		"raft-review":    "raft",
		"code":           "implementation",
		"final-review":   "final-review",
		"approve":        "approve",
	}
	aliasRank   = map[string]int{"xlight": 1, "light": 2, "heavy": 3, "ultra": 4}
	riskLevels  = []string{"easy", "normal", "risky"}
	efforts     = []string{"low", "medium", "high", "xhigh", "max"}
	effortWords = []string{"none", "minimal", "low", "medium", "high", "xhigh", "max"}
	markerWords = map[string]bool{"fast": true, "thinking": true, "extra": true}
	effortFlag  = map[string]bool{"claude": true, "grok": true}
	retiredActs = map[string]bool{"code-review": true}
	roleFields  = map[string]string{
		"model":       "string",
		"effort":      "string",
		"rank":        "count",
		"runtime":     "string",
		"max_tokens":  "count",
		"max_calls":   "count",
		"max_minutes": "count",
	}
	requiredRoleFields  = []string{"model", "rank", "runtime", "max_tokens"}
	allowedModelsTables = map[string]bool{
		"catalog":    true,
		"clis":       true,
		"activities": true,
		"roles":      true,
		"fallback":   true,
		"dispatch":   true,
		"rounds":     true,
		"workers":    true,
		"talk":       true,
		"families":   true,
		"review":     true,
	}
	allowedTalkTerminals = []string{"Terminal", "iTerm"}
)

// HasSubagents reports whether cli supports launching subagents on another model.
func HasSubagents(cliName string) bool {
	return cliName == "claude"
}

func isCLI(name string) bool {
	return slices.Contains(CLIs, name)
}

func ofCLI(cliName, id string) bool {
	for _, re := range modelOfCLI[cliName] {
		if re.MatchString(id) {
			return true
		}
	}
	return false
}

// IdentityOf splits a model ID into family, trailing effort word, and -fast flag, stripping at most one trailing bracket context marker first.
func IdentityOf(id string) Identity {
	s := strings.ToLower(id)
	if loc := trailingBracketRe.FindStringIndex(s); loc != nil && loc[0] > 0 {
		s = s[:loc[0]]
	}
	fast := false
	if len(s) > 5 && strings.HasSuffix(s, "-fast") {
		fast = true
		s = s[:len(s)-5]
	}
	for _, word := range effortWords {
		suffix := "-" + word
		if len(s) > len(suffix) && strings.HasSuffix(s, suffix) {
			return Identity{Family: s[:len(s)-len(suffix)], Effort: word, Fast: fast}
		}
	}
	return Identity{Family: s, Effort: "", Fast: fast}
}

// Unsplit returns the marker or effort word remaining inside family, or "" when split cleanly.
func Unsplit(family string) string {
	for _, part := range strings.Split(family, "-") {
		if part == "" {
			continue
		}
		if markerWords[part] || slices.Contains(effortWords, part) {
			return part
		}
	}
	return ""
}

// Offered reports whether id matches an exact entry or trailing-hyphen prefix in offers.
func Offered(offers []string, id string) bool {
	low := strings.ToLower(id)
	for _, o := range offers {
		p := strings.ToLower(o)
		if p == low || (strings.HasSuffix(p, "-") && strings.HasPrefix(low, p)) {
			return true
		}
	}
	return false
}

// SameModel reports whether model IDs a and b belong to the same model family.
func SameModel(a, b string) bool {
	if b == "" {
		return false
	}
	return IdentityOf(a).Family == IdentityOf(b).Family
}

// SpecID returns the spend-row model ID for spec ("<model>-<effort>" when effort is set, else "<model>").
func SpecID(s Spec) string {
	if s.Effort != "" {
		return s.Model + "-" + s.Effort
	}
	return s.Model
}

// IsActivity reports whether name is a configured activity or writer-backed activity alias.
func IsActivity(name string) bool {
	if slices.Contains(Activities, name) {
		return true
	}
	_, ok := writerOfAct[name]
	return ok
}

// WriterOf returns the activity whose setting and dispatch step activity uses.
func WriterOf(activity string) string {
	if w, ok := writerOfAct[activity]; ok {
		return w
	}
	return activity
}

// Delegated reports whether an interactive session of cli hands activity on another model to ./zn dispatch.
func Delegated(cliName, activity string) bool {
	named := WriterOf(activity)
	_, hasStep := DispatchSteps[named]
	return DelegatesCLIs[cliName] && SessionReadCLIs[cliName] && hasStep
}

// LevelsOf returns {"all"} for single-setting activities or {"easy", "normal", "risky"} otherwise.
func LevelsOf(activity string) []string {
	if oneSettingAct[activity] {
		return []string{"all"}
	}
	return riskLevels
}

// ActivityFor returns the model activity corresponding to a pipeline skill and optional review mode.
func ActivityFor(skill, mode string) string {
	if skill == "zz-review" {
		switch mode {
		case "", "design":
			return "design-review"
		case "raft":
			return "raft-review"
		case "final":
			return "final-review"
		case "code":
			return "final-review"
		default:
			return ""
		}
	}
	switch dispatch.StepKey(skill) {
	case "z-ticket", "idea":
		return "idea"
	case "idea-challenge":
		return "idea-challenge"
	case "z-design":
		return "design"
	case "z-raft":
		return "raft"
	case "z-run":
		return "code"
	case "z-approve", "approve":
		return "approve"
	default:
		return ""
	}
}

func intVal(v any) (int, bool) {
	switch n := v.(type) {
	case int64:
		return int(n), true
	case int:
		return n, true
	case float64:
		if !math.IsNaN(n) && !math.IsInf(n, 0) && math.Trunc(n) == n {
			return int(n), true
		}
	}
	return 0, false
}

func countVal(v any) (int, bool) {
	n, ok := intVal(v)
	return n, ok && n >= 1
}

func saneVal(v any) (int, bool) {
	n, ok := intVal(v)
	return n, ok && n >= 1 && n <= saneBound
}

func roundCountVal(v any) (int, bool) {
	n, ok := intVal(v)
	return n, ok && n >= 1 && n <= 99
}

func firstLineErr(err error) string {
	s := err.Error()
	if nl := strings.IndexByte(s, '\n'); nl >= 0 {
		return s[:nl]
	}
	return s
}

func parseRoundsTable(val any, path string) (map[string]int, error) {
	tbl, ok := val.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s: [rounds] is a table", path)
	}
	leaves := make(map[string]int)
	for _, k := range SortedKeys(tbl) {
		v := tbl[k]
		switch k {
		case "idea":
			n, ok := roundCountVal(v)
			if !ok {
				return nil, fmt.Errorf("%s: rounds.idea is a whole number, 1 to 99", path)
			}
			leaves["idea"] = n
		case "design", "code":
			sub, ok := v.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("%s: rounds.%s is a table of levels (easy, normal, risky)", path, k)
			}
			for _, lvl := range SortedKeys(sub) {
				if !slices.Contains(riskLevels, lvl) {
					return nil, fmt.Errorf("%s: rounds.%s.%s is not a level (easy, normal, risky)", path, k, lvl)
				}
				n, ok := roundCountVal(sub[lvl])
				if !ok {
					return nil, fmt.Errorf("%s: rounds.%s.%s is a whole number, 1 to 99", path, k, lvl)
				}
				leaves[k+"."+lvl] = n
			}
		default:
			return nil, fmt.Errorf("%s: rounds.%s is not a setting (idea, design, code)", path, k)
		}
	}
	return leaves, nil
}

// ParseRounds validates TOML syntax, top-level .models.toml table names, and [rounds] leaf overrides only.
func ParseRounds(text, path string) (map[string]int, error) {
	doc, err := ParseTOML(text)
	if err != nil {
		return nil, fmt.Errorf("%s: %s", path, firstLineErr(err))
	}
	leaves := make(map[string]int)
	for _, key := range SortedKeys(doc) {
		val := doc[key]
		if key == "order" {
			return nil, fmt.Errorf("%s: order is gone; a role names its cli, then its fallbacks", path)
		}
		if !allowedModelsTables[key] {
			return nil, fmt.Errorf("%s: [%s] is not read (the file has catalog, clis, activities, roles, fallback, dispatch, rounds, families, review and talk; skill tables are gone)", path, key)
		}
		if key != "rounds" {
			continue
		}
		parsed, err := parseRoundsTable(val, path)
		if err != nil {
			return nil, err
		}
		leaves = parsed
	}
	return leaves, nil
}

// ModelFolders returns repo-relative folder paths from "." down to dir.
func ModelFolders(dir string) []string {
	out := []string{"."}
	acc := ""
	for _, part := range strings.Split(dir, "/") {
		if part == "" || part == "." {
			continue
		}
		if acc == "" {
			acc = part
		} else {
			acc += "/" + part
		}
		out = append(out, acc)
	}
	return out
}

func defaultRoundLimits() RoundLimits {
	return RoundLimits{
		Idea:   1,
		Design: map[string]int{"easy": 1, "normal": 2, "risky": 3},
		Code:   map[string]int{"easy": 1, "normal": 2, "risky": 3},
	}
}

// WalkRoundsAt walks .models.toml files from "." down to dir using read and merges [rounds] overrides onto defaults.
func WalkRoundsAt(dir string, read func(rel string) (string, bool)) (RoundLimits, error) {
	limits := defaultRoundLimits()
	for _, folder := range ModelFolders(dir) {
		rel := ModelsFile
		if folder != "." {
			rel = folder + "/" + ModelsFile
		}
		text, ok := read(rel)
		if !ok {
			continue
		}
		leaves, err := ParseRounds(text, rel)
		if err != nil {
			return RoundLimits{}, err
		}
		for leaf, n := range leaves {
			if leaf == "idea" {
				limits.Idea = n
				continue
			}
			stage, lvl, hasDot := strings.Cut(leaf, ".")
			if !hasDot {
				continue
			}
			if stage == "design" {
				limits.Design[lvl] = n
			} else if stage == "code" {
				limits.Code[lvl] = n
			}
		}
	}
	return limits, nil
}

func entryID(s Setting) string {
	if s.Effort != "" {
		return s.Model + "-" + s.Effort
	}
	return s.Model
}

func entryKey(s Setting) string {
	id := strings.ToLower(entryID(s))
	if len(id) > 5 && strings.HasSuffix(id, "-fast") {
		return id[:len(id)-5]
	}
	return id
}

func parseDef(path, label, cliName string, v any) (Setting, error) {
	tbl, ok := v.(map[string]any)
	if !ok {
		what := "an alias name or a setting"
		if cliName != "" {
			what = "an alias"
		}
		return Setting{}, fmt.Errorf("%s: %s is %s with a model, effort and context (a table)", path, label, what)
	}
	if _, hasModel := tbl["model"]; !hasModel {
		return Setting{}, fmt.Errorf("%s: %s has no model", path, label)
	}
	var def Setting
	for _, k := range SortedKeys(tbl) {
		x := tbl[k]
		switch k {
		case "model":
			s, ok := x.(string)
			if !ok || !IsModelID(s) {
				return Setting{}, fmt.Errorf("%s: %s.model is a model id (letters, digits, '.', '_', '-')", path, label)
			}
			if cliName != "" && !ofCLI(cliName, s) {
				return Setting{}, fmt.Errorf("%s: %s.model is %s, not a model of cli %s", path, label, s, cliName)
			}
			def.Model = s
		case "effort":
			s, ok := x.(string)
			if !ok || !slices.Contains(efforts, s) {
				return Setting{}, fmt.Errorf("%s: %s.effort is %v: %s", path, label, x, strings.Join(efforts, ", "))
			}
			def.Effort = s
		case "context":
			n, ok := saneVal(x)
			if !ok {
				return Setting{}, fmt.Errorf("%s: %s.context is %v: a whole number of tokens, 1 to %d", path, label, x, saneBound)
			}
			def.Context = n
		default:
			return Setting{}, fmt.Errorf("%s: %s.%s is not a field (model, effort, context)", path, label, k)
		}
	}
	return def, nil
}

func parseEntry(path, label string, idx int, v any, cliName string) (Setting, error) {
	at := fmt.Sprintf("%s[%d]", label, idx)
	var s Setting
	switch val := v.(type) {
	case string:
		if !IsModelID(val) {
			return Setting{}, fmt.Errorf("%s: %s names %s, which is not a model id", path, label, val)
		}
		s = Setting{Model: val}
	case map[string]any:
		if cliName == "" { // { id, family?, context? } is [catalog]'s entry; a CLI's list takes { model, effort?, context? }
			for _, k := range SortedKeys(val) {
				x := val[k]
				switch k {
				case "family":
					str, ok := x.(string)
					if !ok || !IsModelID(str) {
						return Setting{}, fmt.Errorf("%s: %s.family is a model id (letters, digits, '.', '_', '-')", path, at)
					}
					s.Family = str
				case "id":
					str, ok := x.(string)
					if !ok || !IsModelID(str) {
						return Setting{}, fmt.Errorf("%s: %s.id is a model id (letters, digits, '.', '_', '-')", path, at)
					}
					s.Model = str
				case "context":
					n, ok := saneVal(x)
					if !ok {
						return Setting{}, fmt.Errorf("%s: %s.context is %v: a whole number of tokens, 1 to %d", path, at, x, saneBound)
					}
					s.Context = n
				default:
					return Setting{}, fmt.Errorf("%s: %s.%s is not a field (id, family, context)", path, at, k)
				}
			}
			if s.Model == "" {
				return Setting{}, fmt.Errorf("%s: %s has no id", path, at)
			}
		} else {
			var err error
			s, err = parseDef(path, at, "", val)
			if err != nil {
				return Setting{}, err
			}
			if s.Effort != "" && IdentityOf(s.Model).Effort != "" {
				return Setting{}, fmt.Errorf("%s: %s names its effort twice (%s and effort = %s)", path, at, s.Model, s.Effort)
			}
		}
	default:
		shape := "{ id, family?, context? }"
		if cliName != "" {
			shape = "{ model, effort?, context? }"
		}
		return Setting{}, fmt.Errorf("%s: %s is a model id or %s", path, at, shape)
	}

	id := entryID(s)
	ident := IdentityOf(id)
	if ident.Fast && s.Family == "" && cliName == "" {
		return Setting{}, fmt.Errorf("%s: %s names %s: the catalog names the plain id (%s), and -fast is a CLI's spelling", path, label, id, id[:len(id)-5])
	}
	if s.Family == "" && cliName == "" {
		if marker := Unsplit(ident.Family); marker != "" {
			return Setting{}, fmt.Errorf(`%s: %s names %s, whose family still holds %s once its effort is removed: state its family ({ id = "%s", family = "..." })`, path, label, id, marker, id)
		}
	}
	if cliName != "" && effortFlag[cliName] && s.Effort == "" && ident.Effort != "" && !ident.Fast && strings.HasSuffix(strings.ToLower(id), "-"+ident.Effort) {
		if !slices.Contains(efforts, ident.Effort) {
			return Setting{}, fmt.Errorf("%s: %s names %s: %s takes its effort as a flag, and %s is not one (%s)", path, label, id, cliName, ident.Effort, strings.Join(efforts, ", "))
		}
		s.Model = id[:len(id)-len(ident.Effort)-1]
		s.Effort = ident.Effort
	}
	if cliName != "" {
		s.Listed = true
	}
	return s, nil
}

func parseLevel(path, label, cliName string, v any) (Setting, error) {
	if str, isStr := v.(string); isStr && cliName != "" {
		// f0661: a plain id is a list of one
		return parseEntry(path, label, 1, str, cliName)
	}
	arr, isArr := v.([]any)
	if !isArr {
		return parseDef(path, label, cliName, v)
	}
	if len(arr) == 0 {
		return Setting{}, fmt.Errorf("%s: %s is empty: name at least one model", path, label)
	}
	entries := make([]Setting, 0, len(arr))
	for i, item := range arr {
		entry, err := parseEntry(path, label, i+1, item, cliName)
		if err != nil {
			return Setting{}, err
		}
		// duplicate entries are allowed in a list (f0661); strict preference order takes the first non-author entry (c0801)
		entries = append(entries, entry)
	}
	first := entries[0]
	if len(entries) > 1 {
		first.Rest = entries[1:]
	}
	return first, nil
}

func parseCLITable(path, name string, raw any) (map[string]any, error) {
	if !isCLI(name) {
		return nil, fmt.Errorf("%s: clis.%s is not a supported CLI (%s)", path, name, strings.Join(CLIs, ", "))
	}
	fields, ok := raw.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s: [clis.%s] is a table", path, name)
	}
	out := make(map[string]any)
	if v, hasOffers := fields["offers"]; hasOffers {
		arr, ok := v.([]any)
		if !ok {
			return nil, fmt.Errorf("%s: clis.%s.offers is a list of ids and prefixes ending in -", path, name)
		}
		if len(arr) == 0 {
			return nil, fmt.Errorf("%s: clis.%s.offers is empty: name the ids, or prefixes ending in -, that the CLI runs", path, name)
		}
		ids := make([]string, 0, len(arr))
		for _, o := range arr {
			s, ok := o.(string)
			if !ok || !IsModelID(s) {
				return nil, fmt.Errorf("%s: clis.%s.offers names %v, which is not an id or a prefix", path, name, o)
			}
			ids = append(ids, s)
		}
		out["offers"] = ids
	}
	for _, k := range SortedKeys(fields) {
		v := fields[k]
		switch {
		case slices.Contains(Aliases, k):
			s, err := parseLevel(path, fmt.Sprintf("clis.%s.%s", name, k), name, v)
			if err != nil {
				return nil, err
			}
			out[k] = s
		case k == "offers":
			continue
		case k == "review":
			rtbl, ok := v.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("%s: clis.%s.review is a table of aliases (xlight, light, heavy, ultra)", path, name)
			}
			if len(rtbl) == 0 {
				return nil, fmt.Errorf("%s: clis.%s.review is empty: name an alias (xlight, light, heavy, ultra) or drop it", path, name)
			}
			review := make(map[string]Setting, len(rtbl))
			for _, rk := range SortedKeys(rtbl) {
				if !slices.Contains(Aliases, rk) {
					return nil, fmt.Errorf("%s: clis.%s.review.%s is not an alias (%s)", path, name, rk, strings.Join(Aliases, ", "))
				}
				rs, err := parseLevel(path, fmt.Sprintf("clis.%s.review.%s", name, rk), name, rtbl[rk])
				if err != nil {
					return nil, err
				}
				review[rk] = rs
			}
			out["review"] = review
		case k == "models":
			arr, ok := v.([]any)
			if !ok {
				return nil, fmt.Errorf("%s: clis.%s.models is a list of model ids", path, name)
			}
			ids := make([]string, 0, len(arr))
			for _, m := range arr {
				ms, ok := m.(string)
				if !ok || !IsModelID(ms) {
					return nil, fmt.Errorf("%s: clis.%s.models names %v, which is not a model id", path, name, m)
				}
				if !ofCLI(name, ms) {
					return nil, fmt.Errorf("%s: clis.%s.models names %s, not a model of cli %s", path, name, ms, name)
				}
				ids = append(ids, ms)
			}
			out["models"] = ids
		case k == "runtime":
			rs, ok := v.(string)
			if !ok || !slices.Contains(Runtimes[name], rs) {
				return nil, fmt.Errorf("%s: clis.%s.runtime is %v, which is not a runtime of %s (%s)", path, name, v, name, strings.Join(Runtimes[name], ", "))
			}
			out["runtime"] = rs
		case k == "max_calls" || k == "max_minutes":
			n, ok := saneVal(v)
			if !ok {
				return nil, fmt.Errorf("%s: clis.%s.%s is %v: a whole number, 1 to %d", path, name, k, v, saneBound)
			}
			out[k] = n
		default:
			return nil, fmt.Errorf("%s: clis.%s.%s is not an alias or setting (xlight, light, heavy, ultra, review, models, offers, runtime, max_calls, max_minutes)", path, name, k)
		}
	}
	return out, nil
}

func parseFallbackCLIs(path, label string, v any) ([]string, error) {
	arr, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("%s: %s is a list of CLIs", path, label)
	}
	seen := make(map[string]bool)
	fbs := make([]string, 0, len(arr))
	for _, c := range arr {
		cs, ok := c.(string)
		if !ok || !isCLI(cs) {
			return nil, fmt.Errorf("%s: %s names %v, which is not a supported CLI (%s)", path, label, c, strings.Join(CLIs, ", "))
		}
		if seen[cs] {
			return nil, fmt.Errorf("%s: %s names %s twice", path, label, cs)
		}
		seen[cs] = true
		fbs = append(fbs, cs)
	}
	return fbs, nil
}

func parseActivityTable(path, name string, raw any) (map[string]any, error) {
	if !slices.Contains(Activities, name) && !OptionalActivities[name] {
		return nil, fmt.Errorf("%s: activities.%s is not an activity (%s)", path, name, strings.Join(Activities, ", "))
	}
	fields, ok := raw.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s: [activities.%s] is a table", path, name)
	}
	out := make(map[string]any)
	for _, k := range SortedKeys(fields) {
		v := fields[k]
		switch k {
		case "max_tokens":
			n, ok := saneVal(v)
			if !ok {
				return nil, fmt.Errorf("%s: activities.%s.max_tokens is %v: a whole number, 1 to %d", path, name, v, saneBound)
			}
			out["max_tokens"] = n
		case "fallbacks":
			fbs, err := parseFallbackCLIs(path, fmt.Sprintf("activities.%s.fallbacks", name), v)
			if err != nil {
				return nil, err
			}
			out["fallbacks"] = fbs
		case "easy", "normal", "risky", "all":
			if oneSettingAct[name] && k != "all" {
				return nil, fmt.Errorf("%s: activities.%s.%s: %s has one setting for every level: write all", path, name, k, name)
			}
			if str, isStr := v.(string); isStr {
				if !slices.Contains(Aliases, str) {
					return nil, fmt.Errorf("%s: activities.%s.%s names %s, which is not an alias (%s)", path, name, k, str, strings.Join(Aliases, ", "))
				}
				out[k] = Setting{Alias: str}
			} else {
				def, err := parseDef(path, fmt.Sprintf("activities.%s.%s", name, k), "", v)
				if err != nil {
					return nil, err
				}
				out[k] = def
			}
		default:
			return nil, fmt.Errorf("%s: activities.%s.%s is not max_tokens, fallbacks or a level (easy, normal, risky, all)", path, name, k)
		}
	}
	return out, nil
}

func parseTalkTable(path string, raw any) (map[string]string, error) {
	tbl, ok := raw.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s: [talk] is a table", path)
	}
	out := make(map[string]string)
	for _, k := range SortedKeys(tbl) {
		v := tbl[k]
		switch k {
		case "terminal":
			s, ok := v.(string)
			if !ok || !slices.Contains(allowedTalkTerminals, s) {
				return nil, fmt.Errorf("%s: talk.terminal is %v, which is not a supported terminal (%s)", path, v, strings.Join(allowedTalkTerminals, ", "))
			}
			out["terminal"] = s
		case "cli":
			s, ok := v.(string)
			if !ok || !isCLI(s) {
				return nil, fmt.Errorf("%s: talk.cli is %v, which is not a supported CLI (%s)", path, v, strings.Join(CLIs, ", "))
			}
			out["cli"] = s
		case "alias":
			s, ok := v.(string)
			if !ok || !slices.Contains(Aliases, s) {
				return nil, fmt.Errorf("%s: talk.alias is %v, which is not an alias (%s)", path, v, strings.Join(Aliases, ", "))
			}
			out["alias"] = s
		default:
			return nil, fmt.Errorf("%s: talk.%s is not a setting (terminal, cli, alias)", path, k)
		}
	}
	return out, nil
}

// Parse parses and fully validates one .models.toml file matching z-nile/engine/models.luau:parse.
func Parse(text, path string) (ModelsLayer, error) {
	decoded, err := ParseTOML(text)
	if err != nil {
		return ModelsLayer{}, fmt.Errorf("%s: %s", path, firstLineErr(err))
	}
	layer := ModelsLayer{
		Path:       path,
		Settings:   make(map[string]any),
		Roles:      make(map[string]map[string]any),
		Fallbacks:  make(map[string]map[string]any),
		CLIs:       make(map[string]map[string]any),
		Activities: make(map[string]map[string]any),
	}
	for _, key := range SortedKeys(decoded) {
		value := decoded[key]
		switch key {
		case "order":
			return ModelsLayer{}, fmt.Errorf("%s: order is gone; a role names its cli, then its fallbacks", path)
		case "dispatch":
			tbl, ok := value.(map[string]any)
			if !ok {
				return ModelsLayer{}, fmt.Errorf("%s: [dispatch] is a table", path)
			}
			for _, k := range SortedKeys(tbl) {
				v := tbl[k]
				switch k {
				case "auto_merge":
					arr, ok := v.([]any)
					if !ok {
						return ModelsLayer{}, fmt.Errorf("%s: dispatch.auto_merge is a list of gates (%s)", path, strings.Join(Gates, ", "))
					}
					gates := make([]string, 0, len(arr))
					for _, g := range arr {
						gs, ok := g.(string)
						if !ok || !slices.Contains(Gates, gs) {
							return ModelsLayer{}, fmt.Errorf("%s: dispatch.auto_merge names %v: the dispatcher may merge only %s", path, g, strings.Join(Gates, ", "))
						}
						gates = append(gates, gs)
					}
					layer.Settings["autoMerge"] = gates
				case "stall_seconds", "tool_seconds":
					n, ok := countVal(v)
					if !ok {
						return ModelsLayer{}, fmt.Errorf("%s: dispatch.%s is a whole number of seconds, at least 1", path, k)
					}
					if k == "stall_seconds" {
						layer.Settings["stallSeconds"] = n
					} else {
						layer.Settings["toolSeconds"] = n
					}
				case "quota_cap_hours":
					n, ok := countVal(v)
					if !ok {
						return ModelsLayer{}, fmt.Errorf("%s: dispatch.quota_cap_hours is a whole number of hours, at least 1", path)
					}
					layer.Settings["quotaCapHours"] = n
				case "fallthrough":
					b, ok := v.(bool)
					if !ok {
						return ModelsLayer{}, fmt.Errorf("%s: dispatch.fallthrough is a boolean (true or false)", path)
					}
					layer.Settings["fallthrough"] = b
				case "fallbacks":
					fbs, err := parseFallbackCLIs(path, "dispatch.fallbacks", v)
					if err != nil {
						return ModelsLayer{}, err
					}
					layer.Settings["fallbacks"] = fbs
				default:
					return ModelsLayer{}, fmt.Errorf("%s: dispatch.%s is not a setting (auto_merge, stall_seconds, tool_seconds, quota_cap_hours, fallthrough, fallbacks)", path, k)
				}
			}
		case "workers":
			tbl, ok := value.(map[string]any)
			if !ok {
				return ModelsLayer{}, fmt.Errorf("%s: [workers] is a table", path)
			}
			workers := make(map[string]int, len(tbl))
			for _, k := range SortedKeys(tbl) {
				v := tbl[k]
				switch k {
				case "gate_slots", "remote_seconds":
					n, ok := countVal(v)
					if !ok {
						return ModelsLayer{}, fmt.Errorf("%s: workers.%s is a whole number, at least 1", path, k)
					}
					workers[k] = n
				default:
					return ModelsLayer{}, fmt.Errorf("%s: workers.%s is not a setting (gate_slots, remote_seconds)", path, k)
				}
			}
			layer.Workers = workers
		case "talk":
			talkTbl, err := parseTalkTable(path, value)
			if err != nil {
				return ModelsLayer{}, err
			}
			layer.Talk = talkTbl
		case "families":
			fams, err := parseFamiliesTable(path, value)
			if err != nil {
				return ModelsLayer{}, err
			}
			layer.Families = fams
		case "review":
			frontier, hasFrontier, err := parseReviewTable(path, value)
			if err != nil {
				return ModelsLayer{}, err
			}
			layer.ReviewFrontier = frontier
			layer.HasReviewFrontier = hasFrontier
		case "rounds":
			leaves, err := parseRoundsTable(value, path)
			if err != nil {
				return ModelsLayer{}, err
			}
			layer.Rounds = leaves
		case "clis":
			tbl, ok := value.(map[string]any)
			if !ok {
				return ModelsLayer{}, fmt.Errorf("%s: [clis] is a table", path)
			}
			for _, name := range SortedKeys(tbl) {
				parsed, err := parseCLITable(path, name, tbl[name])
				if err != nil {
					return ModelsLayer{}, err
				}
				layer.CLIs[name] = parsed
			}
		case "catalog":
			tbl, ok := value.(map[string]any)
			if !ok {
				return ModelsLayer{}, fmt.Errorf("%s: [catalog] is a table of levels (%s)", path, strings.Join(Aliases, ", "))
			}
			for _, k := range SortedKeys(tbl) {
				if !slices.Contains(Aliases, k) {
					return ModelsLayer{}, fmt.Errorf("%s: catalog.%s is not a level (%s)", path, k, strings.Join(Aliases, ", "))
				}
			}
			catalog := make(map[string][]Setting)
			placed := make(map[string]string)
			placedID := make(map[string]string)
			for _, lvl := range Aliases {
				v, exists := tbl[lvl]
				if !exists {
					continue
				}
				arr, ok := v.([]any)
				if !ok {
					return ModelsLayer{}, fmt.Errorf("%s: catalog.%s is a list of model ids", path, lvl)
				}
				if len(arr) == 0 {
					return ModelsLayer{}, fmt.Errorf("%s: catalog.%s is empty: name at least one model", path, lvl)
				}
				entries := make([]Setting, 0, len(arr))
				for i, item := range arr {
					entry, err := parseEntry(path, "catalog."+lvl, i+1, item, "")
					if err != nil {
						return ModelsLayer{}, err
					}
					k := entryKey(entry)
					if prevLvl, dup := placed[k]; dup {
						if prevLvl == lvl {
							return ModelsLayer{}, fmt.Errorf("%s: catalog.%s names %s twice", path, lvl, placedID[k])
						}
						return ModelsLayer{}, fmt.Errorf("%s: catalog places %s at %s and at %s: an entry has one level", path, placedID[k], prevLvl, lvl)
					}
					placed[k] = lvl
					placedID[k] = strings.ToLower(entryID(entry))
					entries = append(entries, entry)
				}
				catalog[lvl] = entries
			}
			layer.Catalog = catalog
		case "activities":
			tbl, ok := value.(map[string]any)
			if !ok {
				return ModelsLayer{}, fmt.Errorf("%s: [activities] is a table", path)
			}
			layer.HasActivities = true
			for _, name := range SortedKeys(tbl) {
				if retiredActs[name] {
					continue
				}
				parsed, err := parseActivityTable(path, name, tbl[name])
				if err != nil {
					return ModelsLayer{}, err
				}
				layer.Activities[name] = parsed
			}
		case "roles", "fallback":
			tbl, ok := value.(map[string]any)
			if !ok {
				return ModelsLayer{}, fmt.Errorf("%s: [%s] is a table", path, key)
			}
			for _, name := range SortedKeys(tbl) {
				fields, ok := tbl[name].(map[string]any)
				if !ok {
					return ModelsLayer{}, fmt.Errorf("%s: [%s.%s] is a table", path, key, name)
				}
				out := make(map[string]any)
				for _, field := range SortedKeys(fields) {
					v := fields[field]
					switch {
					case key == "roles" && field == "fallbacks":
						fbs, err := parseFallbackCLIs(path, fmt.Sprintf("roles.%s.fallbacks", name), v)
						if err != nil {
							return ModelsLayer{}, err
						}
						out["fallbacks"] = fbs
					case key == "roles" && field == "author":
						s, ok := v.(string)
						if !ok || s == "" {
							return ModelsLayer{}, fmt.Errorf("%s: roles.%s.author is a role name", path, name)
						}
						out["author"] = s
					case key == "roles" && field == "cli":
						s, ok := v.(string)
						if !ok || !isCLI(s) {
							return ModelsLayer{}, fmt.Errorf("%s: roles.%s.cli is %v, which is not a supported CLI (%s)", path, name, v, strings.Join(CLIs, ", "))
						}
						out["cli"] = s
					case key == "fallback" && field == "cli":
						return ModelsLayer{}, fmt.Errorf("%s: fallback.%s.cli is the table name, not a field", path, name)
					case key == "fallback" && (field == "rank" || field == "max_tokens" || field == "effort"):
						return ModelsLayer{}, fmt.Errorf("%s: fallback.%s.%s belongs to the role, not the fallback", path, name, field)
					default:
						want, exists := roleFields[field]
						if !exists {
							extra := ""
							if key == "roles" {
								extra = ", fallbacks, author"
							}
							return ModelsLayer{}, fmt.Errorf("%s: %s.%s.%s is not a field (model, effort, rank, runtime, max_tokens, max_calls, max_minutes%s)", path, key, name, field, extra)
						}
						if want == "count" {
							n, ok := countVal(v)
							if !ok {
								return ModelsLayer{}, fmt.Errorf("%s: %s.%s.%s is a whole number, at least 1", path, key, name, field)
							}
							out[field] = n
						} else {
							s, ok := v.(string)
							if !ok || s == "" {
								return ModelsLayer{}, fmt.Errorf("%s: %s.%s.%s is a non-empty string", path, key, name, field)
							}
							if (field == "model" || field == "effort") && !IsModelID(s) {
								return ModelsLayer{}, fmt.Errorf("%s: %s.%s.%s is %s, not a model id the ledger takes (letters, digits, '.', '_', '-')", path, key, name, field, s)
							}
							out[field] = s
						}
					}
				}
				if key == "fallback" && !isCLI(name) {
					return ModelsLayer{}, fmt.Errorf("%s: [fallback.%s]: %s is not a supported CLI (%s)", path, name, name, strings.Join(CLIs, ", "))
				}
				boundCLI := name
				if key == "roles" {
					boundCLI, _ = out["cli"].(string)
				}
				if m, hasM := out["model"].(string); hasM && boundCLI != "" && isCLI(boundCLI) {
					if !ofCLI(boundCLI, m) {
						return ModelsLayer{}, fmt.Errorf("%s: %s.%s.model is %s, not a model of cli %s", path, key, name, m, boundCLI)
					}
				}
				if rt, hasRT := out["runtime"].(string); hasRT && boundCLI != "" && isCLI(boundCLI) {
					if !slices.Contains(Runtimes[boundCLI], rt) {
						return ModelsLayer{}, fmt.Errorf("%s: %s.%s.runtime is %s, which is not a runtime of %s (%s)", path, key, name, rt, boundCLI, strings.Join(Runtimes[boundCLI], ", "))
					}
				}
				if key == "roles" {
					layer.Roles[name] = out
				} else {
					layer.Fallbacks[name] = out
				}
			}
		default:
			return ModelsLayer{}, fmt.Errorf("%s: [%s] is not read (the file has catalog, clis, activities, roles, fallback, dispatch, rounds, families, review and talk; skill tables are gone)", path, key)
		}
	}
	return layer, nil
}

// WalkLayers reads and parses every .models.toml on disk from root down to dir.
func WalkLayers(root, dir string) ([]ModelsLayer, error) {
	layers := make([]ModelsLayer, 0)
	for _, folder := range ModelFolders(dir) {
		rel := ModelsFile
		if folder != "." {
			rel = folder + "/" + ModelsFile
		}
		full := filepath.Join(root, filepath.FromSlash(rel))
		if IsFile(full) {
			raw, err := os.ReadFile(full)
			if err != nil {
				return nil, err
			}
			layer, err := Parse(string(raw), rel)
			if err != nil {
				return nil, err
			}
			layers = append(layers, layer)
		}
	}
	return layers, nil
}

// Walk reads, parses, and merges .models.toml files from root down to dir on disk.
func Walk(root, dir string) (ModelsConfig, error) {
	layers, err := WalkLayers(root, dir)
	if err != nil {
		return ModelsConfig{}, err
	}
	return Config(layers)
}

// WalkLayersAt reads and parses every .models.toml along dir via read, refusing uncommitted files reported by present.
func WalkLayersAt(dir string, read func(rel string) (string, bool), present func(rel string) bool) ([]ModelsLayer, error) {
	layers := make([]ModelsLayer, 0)
	for _, folder := range ModelFolders(dir) {
		rel := ModelsFile
		if folder != "." {
			rel = folder + "/" + ModelsFile
		}
		if text, ok := read(rel); ok {
			layer, err := Parse(text, rel)
			if err != nil {
				return nil, err
			}
			layers = append(layers, layer)
		} else if present != nil && present(rel) {
			return nil, fmt.Errorf("%s is not committed: only a .models.toml on main counts (commit it through a pull request)", rel)
		}
	}
	return layers, nil
}

// WalkAt reads, validates, and merges .models.toml layers from pinned commit reads, refusing uncommitted files.
func WalkAt(dir string, read func(rel string) (string, bool), present func(rel string) bool) (ModelsConfig, error) {
	layers, err := WalkLayersAt(dir, read, present)
	if err != nil {
		return ModelsConfig{}, err
	}
	return Config(layers)
}

// SettingsOf returns the merged [dispatch] settings across layers.
func SettingsOf(layers []ModelsLayer) Settings {
	s := Settings{AutoMerge: []string{}, StallSeconds: DefaultStallSeconds, ToolSeconds: DefaultToolSeconds, Fallthrough: true}
	for _, l := range layers {
		if v, ok := l.Settings["autoMerge"].([]string); ok {
			s.AutoMerge = append([]string(nil), v...)
		}
		if v, ok := l.Settings["stallSeconds"].(int); ok {
			s.StallSeconds = v
		}
		if v, ok := l.Settings["toolSeconds"].(int); ok {
			s.ToolSeconds = v
		}
		if v, ok := l.Settings["quotaCapHours"].(int); ok {
			s.QuotaCapHours = v
		}
		if v, ok := l.Settings["fallthrough"].(bool); ok {
			s.Fallthrough = v
		}
		if v, ok := l.Settings["fallbacks"].([]string); ok {
			s.Fallbacks = make([]string, len(v))
			copy(s.Fallbacks, v)
			s.FallbacksSet = true
		}
	}
	return s
}

// RoundsOf returns the merged [rounds] limits across layers.
func RoundsOf(layers []ModelsLayer) RoundLimits {
	out := defaultRoundLimits()
	for _, l := range layers {
		for leaf, n := range l.Rounds {
			if leaf == "idea" {
				out.Idea = n
			} else if stage, lvl, ok := strings.Cut(leaf, "."); ok {
				if stage == "design" {
					out.Design[lvl] = n
				} else if stage == "code" {
					out.Code[lvl] = n
				}
			}
		}
	}
	return out
}

func settingAt(cfg ModelsConfig, act, level string) (Setting, bool) {
	a, ok := cfg.Activities[act]
	if !ok {
		return Setting{}, false
	}
	if s, ok := a.Settings[level]; ok {
		return s, true
	}
	s, ok := a.Settings["all"]
	return s, ok
}

func needOf(s Setting) string {
	if s.Alias != "" {
		return s.Alias
	}
	if s.Effort != "" {
		return s.Model + "-" + s.Effort
	}
	return s.Model
}

// offeredForCLI reports whether offers permits id on cliName (effort-flag CLIs also match the split model name).
func offeredForCLI(cliName string, offers []string, id, model string) bool {
	return Offered(offers, id) || (effortFlag[cliName] && Offered(offers, model))
}

// catalogLevel derives alias's ordered entries for cliName from root catalog filtered by def.Offers and ofCLI.
func catalogLevel(cliName string, def *CliDef, catalog map[string][]Setting, alias string) *Setting {
	if def == nil || len(def.Offers) == 0 || catalog == nil || alias == "" {
		return nil
	}
	entries := catalog[alias]
	if len(entries) == 0 {
		return nil
	}
	matched := make([]Setting, 0, len(entries))
	for _, e := range entries {
		id := entryID(e)
		ident := IdentityOf(id)
		if ident.Fast && cliName != "agent" {
			exact := false
			for _, o := range def.Offers {
				if strings.EqualFold(o, id) {
					exact = true
					break
				}
			}
			if !exact {
				continue
			}
		}
		model, effort := e.Model, e.Effort
		if effortFlag[cliName] && effort == "" && ident.Effort != "" && !ident.Fast && strings.HasSuffix(strings.ToLower(id), "-"+ident.Effort) {
			if !slices.Contains(efforts, ident.Effort) {
				continue
			}
			model = id[:len(id)-len(ident.Effort)-1]
			effort = ident.Effort
		}
		if !ofCLI(cliName, model) || !offeredForCLI(cliName, def.Offers, id, model) {
			continue
		}
		matched = append(matched, Setting{
			Model:   model,
			Effort:  effort,
			Context: e.Context,
			Family:  e.Family,
			Listed:  true,
		})
	}
	if len(matched) == 0 {
		return nil
	}
	first := matched[0]
	if len(matched) > 1 {
		first.Rest = matched[1:]
	}
	return &first
}

// levelOf is the level setting names on cliName (review table, then explicit alias, then catalog fallback), nil when undefined.
func levelOf(cliName string, def *CliDef, catalog map[string][]Setting, setting Setting, review bool) *Setting {
	if def == nil || setting.Alias == "" {
		return nil
	}
	if review {
		if rs, ok := def.Review[setting.Alias]; ok {
			return &rs
		}
	}
	if as, ok := def.Aliases[setting.Alias]; ok {
		return &as
	}
	return catalogLevel(cliName, def, catalog, setting.Alias)
}

// specFor resolves setting on cliName for activity on turn: an alias's level starts at PickIndex (0, strict preference
// order, c0801), and a review steps past the entries of authors' models.
func specFor(cliName string, def *CliDef, catalog map[string][]Setting, setting Setting, maxTokens int, review bool, activity string, turn int, authors []string) (*Spec, string) {
	return specForPrefer(cliName, def, catalog, setting, maxTokens, review, activity, turn, authors, "", nil)
}

func specForPrefer(cliName string, def *CliDef, catalog map[string][]Setting, setting Setting, maxTokens int, review bool, activity string, turn int, authors []string, prefer string, families map[string][]string) (*Spec, string) {
	if setting.Alias != "" {
		d := levelOf(cliName, def, catalog, setting, review)
		if d == nil || def == nil {
			return nil, fmt.Sprintf("%s does not define %s", cliName, setting.Alias)
		}
		all := PreferOrder(EntriesOf(*d), prefer)
		i := pickEntry(all, activity, turn, review, authors, families)
		e := all[i]
		return &Spec{
			CLI:        cliName,
			Model:      e.Model,
			Effort:     e.Effort,
			Context:    e.Context,
			Family:     e.Family,
			Alias:      setting.Alias,
			Rank:       aliasRank[setting.Alias],
			Runtime:    def.Runtime,
			MaxTokens:  maxTokens,
			MaxCalls:   def.MaxCalls,
			MaxMinutes: def.MaxMinutes,
			Entry:      i + 1,
			Entries:    len(all),
		}, ""
	}
	model := setting.Model
	rank := 0
	has := false
	if def != nil {
		holds := func(d Setting) bool {
			for _, e := range EntriesOf(d) {
				if e.Model == model {
					return true
				}
			}
			return false
		}
		for _, a := range Aliases {
			var d Setting
			hasD := false
			if explicit, ok := def.Aliases[a]; ok {
				d = explicit
				hasD = true
			} else if derived := catalogLevel(cliName, def, catalog, a); derived != nil {
				d = *derived
				hasD = true
			}
			if hasD && holds(d) {
				has = true
				if aliasRank[a] > rank {
					rank = aliasRank[a]
				}
			}
		}
		if review {
			for a, d := range def.Review {
				if holds(d) {
					has = true
					if aliasRank[a] > rank {
						rank = aliasRank[a]
					}
				}
			}
		}
		if slices.Contains(def.Models, model) {
			has = true
		}
	}
	if !has || def == nil {
		return nil, fmt.Sprintf("%s does not have %s", cliName, model)
	}
	return &Spec{
		CLI:        cliName,
		Model:      model,
		Effort:     setting.Effort,
		Context:    setting.Context,
		Rank:       rank,
		Runtime:    def.Runtime,
		MaxTokens:  maxTokens,
		MaxCalls:   def.MaxCalls,
		MaxMinutes: def.MaxMinutes,
		Entry:      1,
		Entries:    1,
	}, ""
}

func mergeNew(layers []ModelsLayer) (ModelsConfig, error) {
	last := len(layers) - 1
	at := func(idx int, ok bool) string {
		if ok && idx >= 0 && idx < len(layers) {
			return layers[idx].Path
		}
		return layers[last].Path
	}
	clisRaw := make(map[string]map[string]any)
	cliAt := make(map[string]int)
	keyAt := make(map[string]map[string]int)
	actsRaw := make(map[string]map[string]any)
	actAt := make(map[string]int)
	actSrc := make(map[string]map[string]int)

	for i, layer := range layers {
		for cliName, fields := range layer.CLIs {
			if clisRaw[cliName] == nil {
				clisRaw[cliName] = make(map[string]any)
				keyAt[cliName] = make(map[string]int)
			}
			cliAt[cliName] = i
			for k, v := range fields {
				if k == "review" {
					if rmap, ok := v.(map[string]Setting); ok {
						merged := make(map[string]Setting)
						if prev, pok := clisRaw[cliName]["review"].(map[string]Setting); pok {
							for pk, pv := range prev {
								merged[pk] = pv
							}
						}
						for alias, def := range rmap {
							merged[alias] = def
							keyAt[cliName]["review."+alias] = i
						}
						clisRaw[cliName]["review"] = merged
					}
				} else {
					clisRaw[cliName][k] = v
					keyAt[cliName][k] = i
				}
			}
		}
		for act, fields := range layer.Activities {
			if actsRaw[act] == nil {
				actsRaw[act] = make(map[string]any)
				actSrc[act] = make(map[string]int)
			}
			actAt[act] = i
			expanded := make(map[string]any, len(fields))
			for k, v := range fields {
				expanded[k] = v
			}
			if !oneSettingAct[act] {
				if allVal, hasAll := fields["all"]; hasAll {
					for _, lvl := range riskLevels {
						if _, hasLvl := expanded[lvl]; !hasLvl {
							expanded[lvl] = allVal
						}
					}
					delete(expanded, "all")
				}
			}
			for k, v := range expanded {
				actsRaw[act][k] = v
				actSrc[act][k] = i
			}
		}
	}

	cfg := ModelsConfig{
		Legacy:     false,
		CLIs:       make(map[string]CliDef),
		Activities: make(map[string]ActivityDef),
		Talk:       mergeTalk(layers),
		Layers:     layers,
	}
	for _, cliName := range CLIs {
		raw, exists := clisRaw[cliName]
		if !exists {
			continue
		}
		def := CliDef{
			Aliases: make(map[string]Setting),
			Review:  make(map[string]Setting),
			Models:  []string{},
			Runtime: Runtimes[cliName][0],
		}
		if r, ok := raw["review"].(map[string]Setting); ok {
			def.Review = r
		}
		if m, ok := raw["models"].([]string); ok {
			def.Models = m
		}
		if o, ok := raw["offers"].([]string); ok {
			def.Offers = o
		}
		if rt, ok := raw["runtime"].(string); ok && rt != "" {
			def.Runtime = rt
		}
		if mc, ok := raw["max_calls"].(int); ok {
			def.MaxCalls = mc
		}
		if mm, ok := raw["max_minutes"].(int); ok {
			def.MaxMinutes = mm
		}
		for _, alias := range Aliases {
			if s, ok := raw[alias].(Setting); ok {
				def.Aliases[alias] = s
			}
		}
		if CallCapped[cliName] && def.MaxCalls == 0 {
			return ModelsConfig{}, fmt.Errorf("%s: clis.%s has no max_calls (%s reports no running token count, so its step stops after max_calls model calls; calls are not tokens: tune it)", at(cliAt[cliName], true), cliName, cliName)
		}
		if CallCapped[cliName] && def.MaxMinutes == 0 {
			return ModelsConfig{}, fmt.Errorf("%s: clis.%s has no max_minutes (%s's call count can miss calls, so its step also stops at a wall-time ceiling)", at(cliAt[cliName], true), cliName, cliName)
		}
		cfg.CLIs[cliName] = def
	}

	for _, layer := range layers {
		if layer.Catalog != nil {
			cfg.Catalog = layer.Catalog
		}
	}
	levelOf := make(map[string]string)
	for lvl, entries := range cfg.Catalog {
		for _, e := range entries {
			levelOf[entryKey(e)] = lvl
		}
	}

	for _, cliName := range CLIs {
		def, exists := cfg.CLIs[cliName]
		if !exists {
			continue
		}
		src := keyAt[cliName]
		offers := def.Offers
		notOffered := func(label, key, id, model string) error {
			if offers != nil && !offeredForCLI(cliName, offers, id, model) {
				i1, ok1 := src[key]
				i2, ok2 := src["offers"]
				spelled := id
				if effortFlag[cliName] {
					spelled = model
				}
				return fmt.Errorf("%s: %s names %s, which clis.%s.offers (set in %s) does not hold", at(i1, ok1), label, spelled, cliName, at(i2, ok2))
			}
			return nil
		}
		for _, m := range def.Models {
			if err := notOffered(fmt.Sprintf("clis.%s.models", cliName), "models", m, m); err != nil {
				return ModelsConfig{}, err
			}
		}
		for _, kind := range []string{"", "review."} {
			levels := def.Aliases
			if kind != "" {
				levels = def.Review
			}
			for _, alias := range Aliases {
				first, has := levels[alias]
				if !has {
					continue
				}
				key := kind + alias
				label := fmt.Sprintf("clis.%s.%s", cliName, key)
				idx, okIdx := src[key]
				file := at(idx, okIdx)
				entries := make([]Setting, 0, 1+len(first.Rest))
				entries = append(entries, first)
				entries = append(entries, first.Rest...)
				for _, entry := range entries {
					model := entry.Model
					id := entryID(entry)
					if entry.Listed && !ofCLI(cliName, model) {
						return ModelsConfig{}, fmt.Errorf("%s: %s names %s, not a model of cli %s", file, label, model, cliName)
					}
					if entry.Listed && cliName != "agent" && IdentityOf(id).Fast {
						exact := false
						for _, o := range offers {
							if strings.EqualFold(o, id) {
								exact = true
							}
						}
						if !exact {
							return ModelsConfig{}, fmt.Errorf(`%s: %s names %s: -fast is agent's spelling; on %s name the plain id (%s), the single form ({ model = "%s" }), or hold the exact id in clis.%s.offers`, file, label, id, cliName, id[:len(id)-5], id, cliName)
						}
					}
					if err := notOffered(label, key, id, model); err != nil {
						return ModelsConfig{}, err
					}
					if cfg.Catalog != nil {
						placedAt, ok := levelOf[entryKey(entry)]
						if !ok {
							return ModelsConfig{}, fmt.Errorf("%s: %s names %s, which is not placed: place it in [catalog] first", file, label, id)
						}
						if aliasRank[placedAt] < aliasRank[alias] {
							return ModelsConfig{}, fmt.Errorf("%s: %s names %s, which [catalog] places at %s: a CLI's list holds an entry at its catalog level or lower, never higher", file, label, id, placedAt)
						}
					} else if entry.Listed {
						if marker := Unsplit(IdentityOf(id).Family); marker != "" {
							return ModelsConfig{}, fmt.Errorf(`%s: %s names %s, whose family still holds %s once its effort is removed: place it in [catalog] with its family ({ id = "%s", family = "..." })`, file, label, id, marker, id)
						}
					}
				}
			}
		}
	}

	for _, act := range Activities {
		raw := actsRaw[act]
		settings := make(map[string]Setting)
		for _, k := range []string{"easy", "normal", "risky", "all"} {
			if raw != nil {
				if s, ok := raw[k].(Setting); ok {
					settings[k] = s
				}
			}
		}
		mt := 0
		var fbs []string
		fbsSet := false
		if raw != nil {
			mt, _ = raw["max_tokens"].(int)
			if v, ok := raw["fallbacks"].([]string); ok {
				fbs = make([]string, len(v))
				copy(fbs, v)
				fbsSet = true
			}
		}
		cfg.Activities[act] = ActivityDef{MaxTokens: mt, Settings: settings, Fallbacks: fbs, FallbacksSet: fbsSet}
		idx, okIdx := actAt[act]
		for _, lvl := range LevelsOf(act) {
			_, hasLvl := settings[lvl]
			_, hasAll := settings["all"]
			if !hasLvl && !hasAll {
				return ModelsConfig{}, fmt.Errorf("%s: activities.%s has no setting for %s", at(idx, okIdx), act, lvl)
			}
		}
		if mt == 0 {
			return ModelsConfig{}, fmt.Errorf("%s: activities.%s has no max_tokens", at(idx, okIdx), act)
		}
	}

	srcOf := func(act, lvl string) string {
		smap := actSrc[act]
		if smap != nil {
			key := lvl
			if oneSettingAct[act] {
				key = "all"
			}
			if idx, ok := smap[key]; ok {
				return at(idx, true)
			}
			if idx, ok := smap["all"]; ok {
				return at(idx, true)
			}
		}
		return at(last, true)
	}
	for _, act := range Activities {
		for _, lvl := range LevelsOf(act) {
			lookupLvl := lvl
			if lookupLvl == "all" {
				lookupLvl = "normal"
			}
			setting, _ := settingAt(cfg, act, lookupLvl)
			delivered := false
			for _, cliName := range CLIs {
				var defPtr *CliDef
				if d, ok := cfg.CLIs[cliName]; ok {
					defPtr = &d
				}
				if sp, _ := specFor(cliName, defPtr, cfg.Catalog, setting, 1, reviewAct[act], act, 0, nil); sp != nil {
					delivered = true
					break
				}
			}
			if !delivered {
				return ModelsConfig{}, fmt.Errorf("%s: activities.%s.%s needs %s and no CLI in [clis] delivers it", srcOf(act, lvl), act, lvl, needOf(setting))
			}
		}
	}
	for act := range OptionalActivities {
		raw, ok := actsRaw[act]
		if !ok || raw == nil {
			continue
		}
		settings := make(map[string]Setting)
		for _, k := range []string{"easy", "normal", "risky", "all"} {
			if s, ok := raw[k].(Setting); ok {
				settings[k] = s
			}
		}
		mt, _ := raw["max_tokens"].(int)
		var fbs []string
		fbsSet := false
		if v, ok := raw["fallbacks"].([]string); ok {
			fbs = make([]string, len(v))
			copy(fbs, v)
			fbsSet = true
		}
		cfg.Activities[act] = ActivityDef{MaxTokens: mt, Settings: settings, Fallbacks: fbs, FallbacksSet: fbsSet}
	}
	return cfg, nil
}

// WorkersOf returns merged [workers] settings across layers with defaults (GateSlots: 3, RemoteSeconds: 60).
func WorkersOf(layers []ModelsLayer) WorkersConfig {
	cfg := WorkersConfig{GateSlots: 3, RemoteSeconds: 60}
	for _, l := range layers {
		if n, ok := l.Workers["gate_slots"]; ok && n >= 1 {
			cfg.GateSlots = n
		}
		if n, ok := l.Workers["remote_seconds"]; ok && n >= 1 {
			cfg.RemoteSeconds = n
		}
	}
	return cfg
}

func mergeTalk(layers []ModelsLayer) TalkConfig {
	out := TalkConfig{Terminal: "Terminal"}
	for _, layer := range layers {
		if t, ok := layer.Talk["terminal"]; ok && t != "" {
			out.Terminal = t
		}
		if c, ok := layer.Talk["cli"]; ok && c != "" {
			out.CLI = c
		}
		if a, ok := layer.Talk["alias"]; ok && a != "" {
			out.Alias = a
		}
	}
	return out
}

// Config merges and validates a .models.toml walk, returning a ModelsConfig (legacy or new-shape).
func Config(layers []ModelsLayer) (ModelsConfig, error) {
	if len(layers) == 0 {
		return ModelsConfig{}, fmt.Errorf("no %s on the walk: nothing defaults (add one at the repository root)", ModelsFile)
	}
	for _, layer := range layers {
		if layer.Catalog != nil && layer.Path != ModelsFile {
			return ModelsConfig{}, fmt.Errorf("%s: [catalog] is read from the root %s only: a closer file cannot change a model's rank", layer.Path, ModelsFile)
		}
	}
	for _, layer := range layers {
		if layer.HasActivities {
			return mergeNew(layers)
		}
	}
	return ModelsConfig{Legacy: true, CLIs: map[string]CliDef{}, Activities: map[string]ActivityDef{}, Talk: mergeTalk(layers), Layers: layers}, nil
}

func specFromRole(cliName string, fields map[string]any, path, label string) (Spec, error) {
	if cliName == "" {
		return Spec{}, fmt.Errorf("%s: %s has no cli", path, label)
	}
	for _, k := range requiredRoleFields {
		if _, ok := fields[k]; !ok {
			return Spec{}, fmt.Errorf("%s: %s has no %s (every model has model, rank, runtime and max_tokens)", path, label, k)
		}
	}
	s := Spec{
		CLI:        cliName,
		Model:      fields["model"].(string),
		Rank:       fields["rank"].(int),
		Runtime:    fields["runtime"].(string),
		MaxTokens:  fields["max_tokens"].(int),
		Effort:     strField(fields, "effort"),
		MaxCalls:   intField(fields, "max_calls"),
		MaxMinutes: intField(fields, "max_minutes"),
	}
	if CallCapped[s.CLI] && s.MaxCalls == 0 {
		return Spec{}, fmt.Errorf("%s: %s has no max_calls (%s reports no running token count, so its step stops after max_calls model calls; calls are not tokens: tune it)", path, label, s.CLI)
	}
	if CallCapped[s.CLI] && s.MaxMinutes == 0 {
		return Spec{}, fmt.Errorf("%s: %s has no max_minutes (%s's call count can miss calls, so its step also stops at a wall-time ceiling)", path, label, s.CLI)
	}
	return s, nil
}

func fallbackTry(cliName string, modelFields, stage map[string]any, path, label string) (Spec, error) {
	m := strField(modelFields, "model")
	rt := strField(modelFields, "runtime")
	if m == "" || rt == "" {
		return Spec{}, fmt.Errorf("%s: %s has no model or runtime", path, label)
	}
	rank := intField(stage, "rank")
	mt := intField(stage, "max_tokens")
	if rank == 0 || mt == 0 {
		return Spec{}, fmt.Errorf("%s: %s has no rank or max_tokens from its role", path, label)
	}
	mc := intField(modelFields, "max_calls")
	mm := intField(modelFields, "max_minutes")
	if CallCapped[cliName] && mc == 0 {
		return Spec{}, fmt.Errorf("%s: %s has no max_calls (%s reports no running token count, so its step stops after max_calls model calls; calls are not tokens: tune it)", path, label, cliName)
	}
	if CallCapped[cliName] && mm == 0 {
		return Spec{}, fmt.Errorf("%s: %s has no max_minutes (%s's call count can miss calls, so its step also stops at a wall-time ceiling)", path, label, cliName)
	}
	return Spec{
		CLI:        cliName,
		Model:      m,
		Effort:     strField(stage, "effort"),
		Rank:       rank,
		Runtime:    rt,
		MaxTokens:  mt,
		MaxCalls:   mc,
		MaxMinutes: mm,
	}, nil
}

func strField(m map[string]any, k string) string {
	s, _ := m[k].(string)
	return s
}

func intField(m map[string]any, k string) int {
	n, _ := m[k].(int)
	return n
}

// ResolveRole resolves a legacy [roles.<role>] entry across layers.
func ResolveRole(layers []ModelsLayer, role, authorRole string) (Resolved, error) {
	if len(layers) == 0 {
		return Resolved{}, fmt.Errorf("no %s on the walk: nothing defaults (add one at the repository root)", ModelsFile)
	}
	fields := make(map[string]any)
	fallbacks := make(map[string]map[string]any)
	named := false
	for _, layer := range layers {
		if mine, ok := layer.Roles[role]; ok {
			named = true
			for k, v := range mine {
				fields[k] = v
			}
		}
		for cliName, f := range layer.Fallbacks {
			if fallbacks[cliName] == nil {
				fallbacks[cliName] = make(map[string]any)
			}
			for k, v := range f {
				fallbacks[cliName][k] = v
			}
		}
	}
	if !named {
		return Resolved{}, fmt.Errorf("no %s on the walk names role %s", ModelsFile, role)
	}
	where := layers[len(layers)-1].Path
	primary, err := specFromRole(strField(fields, "cli"), fields, where, "roles."+role)
	if err != nil {
		return Resolved{}, err
	}
	order := []string{primary.CLI}
	specs := map[string]Spec{primary.CLI: primary}
	if fbs, ok := fields["fallbacks"].([]string); ok {
		for _, cliName := range fbs {
			fb, exists := fallbacks[cliName]
			if !exists {
				return Resolved{}, fmt.Errorf("%s: fallback %s has no [fallback.%s] on the walk", role, cliName, cliName)
			}
			if _, dup := specs[cliName]; !dup {
				sp, err := fallbackTry(cliName, fb, fields, where, "fallback."+cliName)
				if err != nil {
					return Resolved{}, err
				}
				order = append(order, cliName)
				specs[cliName] = sp
			}
		}
	}
	authorModel := ""
	authorName := authorRole
	if authorName == "" {
		authorName = strField(fields, "author")
	}
	if authorName != "" {
		if authorName == role {
			return Resolved{}, fmt.Errorf("%s: author is itself; a challenge cannot name its own role", role)
		}
		ar, err := ResolveRole(layers, authorName, "")
		if err != nil {
			return Resolved{}, err
		}
		authorModel = SpecID(ar.Specs[ar.Order[0]])
	}
	return Resolved{
		Skill:       role,
		Order:       order,
		Specs:       specs,
		Settings:    SettingsOf(layers),
		AuthorModel: authorModel,
		FromRoles:   true,
	}, nil
}

func legacySpec(layers []ModelsLayer, cliName, activity string) (*Spec, string, error) {
	role := roleOfAct[activity]
	named := false
	for _, layer := range layers {
		if _, ok := layer.Roles[role]; ok {
			named = true
		}
	}
	if !named {
		return nil, fmt.Sprintf("no %s on the walk names role %s (%s runs on it)", ModelsFile, role, activity), nil
	}
	r, err := ResolveRole(layers, role, "")
	if err != nil {
		return nil, "", err
	}
	sp, ok := r.Specs[cliName]
	if !ok {
		return nil, fmt.Sprintf("%s is not the cli of role %s or one of its fallbacks", cliName, role), nil
	}
	if r.AuthorModel != "" && SameModel(sp.Model, r.AuthorModel) {
		sp.SameAsAuthor = true
		sp.Writer = r.AuthorModel
	}
	return &sp, "", nil
}

func settingActivity(activity string) (string, error) {
	named := WriterOf(activity)
	if !slices.Contains(Activities, named) {
		return "", fmt.Errorf("%s is not an activity (%s)", activity, strings.Join(Activities, ", "))
	}
	return named, nil
}

func checkedLevel(level string) (string, string) {
	l := level
	if l == "" {
		l = "normal"
	}
	if !slices.Contains(riskLevels, l) {
		return "", fmt.Sprintf("%s is not a level (%s)", l, strings.Join(riskLevels, ", "))
	}
	return l, ""
}

func modelsIn(cfg ModelsConfig, layers []ModelsLayer, cliName string) []string {
	out := make([]string, 0)
	if cfg.Legacy {
		return out
	}
	seen := make(map[string]bool)
	for _, act := range Activities {
		for _, lvl := range riskLevels {
			for _, m := range entriesAt(cfg, layers, cliName, act, lvl) {
				if !seen[m] {
					seen[m] = true
					out = append(out, m)
				}
			}
		}
	}
	sort.Strings(out)
	return out
}

// entriesAt is every model the level that activity resolves at level on cliName holds (f0661: every entry of a list),
// nil when cliName cannot deliver it.
func entriesAt(cfg ModelsConfig, layers []ModelsLayer, cliName, activity, level string) []string {
	return entriesAtConsent(cfg, layers, cliName, activity, level, nil)
}

func entriesAtConsent(cfg ModelsConfig, layers []ModelsLayer, cliName, activity, level string, consent []ConsentRow) []string {
	sp, _, err := resolveAtConsent(cfg, layers, cliName, activity, level, nil, "", 0, consent)
	if err != nil || sp == nil {
		return nil
	}
	act, _ := settingActivity(activity)
	var setting Setting
	if sp.Substituted && sp.StandInAlias != "" {
		setting = Setting{Alias: sp.StandInAlias}
	} else {
		setting, _ = settingAt(cfg, act, level)
	}
	var defPtr *CliDef
	if d, ok := cfg.CLIs[cliName]; ok {
		defPtr = &d
	}
	d := levelOf(cliName, defPtr, cfg.Catalog, setting, reviewAct[act])
	if d == nil {
		return []string{sp.Model}
	}
	out := make([]string, 0, 1+len(d.Rest))
	for _, e := range EntriesOf(*d) {
		out = append(out, e.Model)
	}
	return out
}

func resolveIn(cfg ModelsConfig, layers []ModelsLayer, cliName, activity, level, author, session string) (*Spec, string, error) {
	var authors []string
	if author != "" {
		authors = []string{author}
	}
	return resolveAtConsent(cfg, layers, cliName, activity, level, authors, session, 0, nil)
}

func resolveAt(cfg ModelsConfig, layers []ModelsLayer, cliName, activity, level string, authors []string, session string, turn int) (*Spec, string, error) {
	return resolveAtConsentPrefer(cfg, layers, cliName, activity, level, authors, session, turn, nil, "")
}

// resolveAtConsent resolves activity at level on cliName for turn under strict preference order (c0801),
// blocking unverified CLIs from ultra and final-review and optionally applying a consented one-step-down stand-in.
func resolveAtConsent(cfg ModelsConfig, layers []ModelsLayer, cliName, activity, level string, authors []string, session string, turn int, consent []ConsentRow) (*Spec, string, error) {
	return resolveAtConsentPrefer(cfg, layers, cliName, activity, level, authors, session, turn, consent, "")
}

func resolveAtPrefer(cfg ModelsConfig, layers []ModelsLayer, cliName, activity, level string, authors []string, session string, turn int, prefer string) (*Spec, string, error) {
	return resolveAtConsentPrefer(cfg, layers, cliName, activity, level, authors, session, turn, nil, prefer)
}

func resolveAtConsentPrefer(cfg ModelsConfig, layers []ModelsLayer, cliName, activity, level string, authors []string, session string, turn int, consent []ConsentRow, prefer string) (*Spec, string, error) {
	act, err := settingActivity(activity)
	if err != nil {
		return nil, "", err
	}
	if !isCLI(cliName) {
		return nil, fmt.Sprintf("%s is not a supported CLI (%s)", cliName, strings.Join(CLIs, ", ")), nil
	}
	var (
		spec    *Spec
		why     string
		setting Setting
	)
	if cfg.Legacy {
		spec, why, err = legacySpec(layers, cliName, act)
		if err != nil {
			return nil, "", err
		}
	} else {
		setting, _ = settingAt(cfg, act, level)
		if !SessionReadCLIs[cliName] && (act == "final-review" || setting.Alias == "ultra") {
			return nil, fmt.Sprintf("%s has no verified session-file reader and is blocked from %s (%s)", cliName, act, needOf(setting)), nil
		}
		var defPtr *CliDef
		if d, ok := cfg.CLIs[cliName]; ok {
			defPtr = &d
		}
		families := FamiliesOf(layers)
		spec, why = specForPrefer(cliName, defPtr, cfg.Catalog, setting, cfg.Activities[act].MaxTokens, reviewAct[act], activity, turn, authors, prefer, families)
		if spec == nil && setting.Alias != "" && act != "final-review" && SessionReadCLIs[cliName] && len(consent) > 0 {
			gaps, gerr := ComputeGaps(layers, cliName)
			if gerr != nil {
				return nil, "", gerr
			}
			kind := "writing"
			if reviewAct[act] {
				kind = "review"
			}
			for _, gap := range gaps {
				if gap.Kind != kind || gap.Needed != setting.Alias || !gap.Eligible {
					continue
				}
				row := LatestConsent(consent, cliName, kind, setting.Alias)
				if row == nil || row.Answer != "yes" || !slices.Equal(row.StandIn, gap.StandInIDs) {
					continue
				}
				standSpec, standWhy := specForPrefer(cliName, defPtr, cfg.Catalog, Setting{Alias: gap.StandInAlias}, cfg.Activities[act].MaxTokens, reviewAct[act], activity, turn, authors, prefer, families)
				if standSpec != nil {
					standSpec.Substituted = true
					standSpec.SubstitutedFrom = setting.Alias
					standSpec.StandInAlias = gap.StandInAlias
					spec = standSpec
					why = ""
				} else if standWhy != "" {
					why = standWhy
				}
				break
			}
		}
	}
	if spec == nil {
		return nil, why, nil
	}
	if !cfg.Legacy && !SessionReadCLIs[cliName] && (spec.Rank >= aliasRank["ultra"] || spec.Alias == "ultra") {
		return nil, fmt.Sprintf("%s has no verified session-file reader and is blocked from ultra", cliName), nil
	}
	families := FamiliesOf(layers)
	for _, author := range authors {
		if author == "" {
			continue
		}
		same := SameFamily(SpecID(*spec), author, families) || SameModel(spec.Model, author)
		if same && !spec.SameAsAuthor {
			cp := *spec
			cp.SameAsAuthor = true
			cp.Writer = author
			spec = &cp
		}
		if spec.SameAsAuthor {
			break
		}
	}
	if session != "" && !cfg.Legacy && !HasSubagents(cliName) && !Delegated(cliName, activity) && spec.Model != session && len(modelsIn(cfg, layers, cliName)) > 1 {
		return nil, fmt.Sprintf("this session runs %s, and %s on %s needs %s", session, activity, cliName, spec.Model), nil
	}
	return spec, "", nil
}

// ResolveActivityWithConsent resolves activity at level on cliName using consented one-step-down substitutes.
func ResolveActivityWithConsent(layers []ModelsLayer, cliName, activity, level, author, session string, turn int, consent []ConsentRow) (*Spec, string, error) {
	return ResolveActivityPreferredWithConsent(layers, cliName, activity, level, author, session, turn, "", consent)
}

// ResolveActivityPreferredWithConsent resolves activity at level on cliName combining prefer ordering with consented one-step-down substitutes.
func ResolveActivityPreferredWithConsent(layers []ModelsLayer, cliName, activity, level, author, session string, turn int, prefer string, consent []ConsentRow) (*Spec, string, error) {
	cfg, err := Config(layers)
	if err != nil {
		return nil, "", err
	}
	lvl, prob := checkedLevel(level)
	if lvl == "" {
		return nil, prob, nil
	}
	var authors []string
	if author != "" {
		authors = []string{author}
	}
	return resolveAtConsentPrefer(cfg, layers, cliName, activity, lvl, authors, session, turn, consent, prefer)
}

// ResolveReviewWithConsent resolves a review activity at level on cliName using consented one-step-down substitutes.
func ResolveReviewWithConsent(layers []ModelsLayer, cliName, activity, level string, authors []string, session string, turn int, consent []ConsentRow) (*Spec, string, error) {
	cfg, err := Config(layers)
	if err != nil {
		return nil, "", err
	}
	lvl, prob := checkedLevel(level)
	if lvl == "" {
		return nil, prob, nil
	}
	return resolveAtConsent(cfg, layers, cliName, activity, lvl, authors, session, turn, consent)
}

// ResolveActivity resolves the Spec for running activity at level on cliName, returning (nil, why) when undeliverable.
func ResolveActivity(layers []ModelsLayer, cliName, activity, level, author, session string) (*Spec, string) {
	sp, why, err := ResolveActivityErr(layers, cliName, activity, level, author, session)
	if err != nil {
		return nil, err.Error()
	}
	return sp, why
}

// ResolveActivityErr resolves activity at level on cliName for no ticket (turn 0).
func ResolveActivityErr(layers []ModelsLayer, cliName, activity, level, author, session string) (*Spec, string, error) {
	return ResolveActivityAt(layers, cliName, activity, level, author, session, 0)
}

// ResolveActivityAt resolves activity at level on cliName for turn under strict preference order (c0801).
func ResolveActivityAt(layers []ModelsLayer, cliName, activity, level, author, session string, turn int) (*Spec, string, error) {
	cfg, err := Config(layers)
	if err != nil {
		return nil, "", err
	}
	lvl, prob := checkedLevel(level)
	if lvl == "" {
		return nil, prob, nil
	}
	var authors []string
	if author != "" {
		authors = []string{author}
	}
	return resolveAt(cfg, layers, cliName, activity, lvl, authors, session, turn)
}

// ModelsOf returns the sorted distinct models cliName resolves across all activities and levels, every entry of a list.
func ModelsOf(layers []ModelsLayer, cliName string) ([]string, error) {
	cfg, err := Config(layers)
	if err != nil {
		return nil, err
	}
	return modelsIn(cfg, layers, cliName), nil
}

// NeedsSession reports whether cliName has no subagents and defines more than one model across activities.
func NeedsSession(layers []ModelsLayer, cliName string) (bool, error) {
	if HasSubagents(cliName) {
		return false, nil
	}
	ms, err := ModelsOf(layers, cliName)
	if err != nil {
		return false, err
	}
	return len(ms) > 1, nil
}

// ResolveReview resolves a review activity for no ticket (turn 0).
func ResolveReview(layers []ModelsLayer, cliName, activity, level string, authors []string, session string) (*Spec, string, error) {
	return ResolveReviewAt(layers, cliName, activity, level, authors, session, 0)
}

// PickReviewer is the review selection rule over a pool of CLIs (c0251, c0325), built only on ResolveReview.
func PickReviewer(layers []ModelsLayer, pool []string, activity, level string, authors []string, usable func(cli string) bool) (*Spec, []string, error) {
	pick, reasons, err := PickReviewerWithPriors(layers, pool, activity, level, authors, nil, usable)
	if err != nil || pick == nil {
		return nil, reasons, err
	}
	sp := pick.Spec
	return &sp, reasons, nil
}

// ResolveActivityAlias resolves alias on cliName for activity: the review table first when activity is a review.
func ResolveActivityAlias(layers []ModelsLayer, cliName, activity, alias string) (*Spec, string, error) {
	cfg, err := Config(layers)
	if err != nil {
		return nil, "", err
	}
	act, err := settingActivity(activity)
	if err != nil {
		return nil, "", err
	}
	if !isCLI(cliName) {
		return nil, fmt.Sprintf("%s is not a supported CLI (%s)", cliName, strings.Join(CLIs, ", ")), nil
	}
	if !slices.Contains(Aliases, alias) {
		return nil, fmt.Sprintf("%s is not an alias (%s)", alias, strings.Join(Aliases, ", ")), nil
	}
	if cfg.Legacy {
		return ResolveAlias(layers, cliName, alias)
	}
	if !SessionReadCLIs[cliName] && act == "final-review" {
		return nil, fmt.Sprintf("%s has no verified session-file reader and is blocked from final-review", cliName), nil
	}
	if !SessionReadCLIs[cliName] && alias == "ultra" {
		return nil, fmt.Sprintf("%s has no verified session-file reader and is blocked from ultra", cliName), nil
	}
	var defPtr *CliDef
	if d, ok := cfg.CLIs[cliName]; ok {
		defPtr = &d
	}
	sp, why := specFor(cliName, defPtr, cfg.Catalog, Setting{Alias: alias}, cfg.Activities[act].MaxTokens, reviewAct[act], "", 0, nil)
	if sp != nil && !SessionReadCLIs[cliName] && (sp.Rank >= aliasRank["ultra"] || sp.Alias == "ultra") {
		return nil, fmt.Sprintf("%s has no verified session-file reader and is blocked from ultra", cliName), nil
	}
	return sp, why, nil
}

// ResolveReviewAt resolves a review activity for turn under strict preference order (c0801), scanning past authors'
// models and marking SameAsAuthor when all match.
func ResolveReviewAt(layers []ModelsLayer, cliName, activity, level string, authors []string, session string, turn int) (*Spec, string, error) {
	cfg, err := Config(layers)
	if err != nil {
		return nil, "", err
	}
	lvl, prob := checkedLevel(level)
	if lvl == "" {
		return nil, prob, nil
	}
	return resolveAt(cfg, layers, cliName, activity, lvl, authors, session, turn)
}

// BuilderGuess returns the model that code resolves to on cliName at level for no ticket.
func BuilderGuess(layers []ModelsLayer, cliName, level string) (string, error) {
	return BuilderGuessAt(layers, cliName, level, 0)
}

// BuilderGuessAt returns the model that code resolves to on cliName at level for turn, or "" when unknown.
func BuilderGuessAt(layers []ModelsLayer, cliName, level string, turn int) (string, error) {
	cfg, err := Config(layers)
	if err != nil {
		return "", err
	}
	sp, _, err := ResolveActivityAt(layers, cliName, "code", level, "", "", turn)
	if err != nil || sp == nil {
		return "", err
	}
	if cfg.Legacy {
		return SpecID(*sp), nil
	}
	return sp.Model, nil
}

// CanList returns every "<activity>/<level>" pair that a session of cliName on session could take on some ticket: the
// CLI delivers it, and any entry of its level is the session's model or the CLI hands the activity on (f0661).
func CanList(layers []ModelsLayer, cliName, session string) ([]string, error) {
	return CanListWithConsent(layers, cliName, session, nil)
}

// CanListWithConsent returns every "<activity>/<level>" pair that cliName on session can deliver with consent rows applied.
func CanListWithConsent(layers []ModelsLayer, cliName, session string, consent []ConsentRow) ([]string, error) {
	cfg, err := Config(layers)
	if err != nil {
		return nil, err
	}
	several := len(modelsIn(cfg, layers, cliName)) > 1
	out := make([]string, 0)
	for _, act := range Activities {
		for _, lvl := range riskLevels {
			sp, _, rerr := resolveAtConsent(cfg, layers, cliName, act, lvl, nil, "", 0, consent)
			if rerr != nil {
				return nil, rerr
			}
			if sp == nil {
				continue
			}
			if session == "" || cfg.Legacy || HasSubagents(cliName) || Delegated(cliName, act) || !several ||
				slices.Contains(entriesAtConsent(cfg, layers, cliName, act, lvl, consent), session) {
				out = append(out, act+"/"+lvl)
			}
		}
	}
	return out, nil
}

// Deliverers returns the CLIs in CLIs order that can deliver activity at level.
func Deliverers(layers []ModelsLayer, activity, level string) ([]string, error) {
	cfg, err := Config(layers)
	if err != nil {
		return nil, err
	}
	lvl, prob := checkedLevel(level)
	if lvl == "" {
		return nil, fmt.Errorf("%s", prob)
	}
	out := make([]string, 0)
	for _, cliName := range CLIs {
		sp, _, rerr := resolveIn(cfg, layers, cliName, activity, lvl, "", "")
		if rerr != nil {
			return nil, rerr
		}
		if sp != nil {
			out = append(out, cliName)
		}
	}
	return out, nil
}

// Need returns the alias or model ID needed by activity at level.
func Need(layers []ModelsLayer, activity, level string) (string, error) {
	cfg, err := Config(layers)
	if err != nil {
		return "", err
	}
	act, err := settingActivity(activity)
	if err != nil {
		return "", err
	}
	lvl, prob := checkedLevel(level)
	if lvl == "" {
		return "", fmt.Errorf("%s", prob)
	}
	if cfg.Legacy {
		role := roleOfAct[act]
		for _, layer := range layers {
			if _, ok := layer.Roles[role]; ok {
				r, rerr := ResolveRole(layers, role, "")
				if rerr != nil {
					return "", rerr
				}
				return SpecID(r.Specs[r.Order[0]]), nil
			}
		}
		return "role " + role, nil
	}
	s, _ := settingAt(cfg, act, lvl)
	return needOf(s), nil
}

// Waiting formats the waiting description "<activity>/<level> (<need>: <deliverers>)".
func Waiting(layers []ModelsLayer, activity, level string) (string, error) {
	return WaitingAt(layers, activity, level, 0)
}

// WaitingAt is Waiting for turn: a CLI that runs one model per session is named with the list's preferred pick (c0801).
func WaitingAt(layers []ModelsLayer, activity, level string, turn int) (string, error) {
	lvl := level
	if lvl == "" {
		lvl = "normal"
	}
	cfg, err := Config(layers)
	if err != nil {
		return "", err
	}
	deliv, err := Deliverers(layers, activity, lvl)
	if err != nil {
		return "", err
	}
	who := make([]string, 0, len(deliv))
	for _, cliName := range deliv {
		var sp *Spec
		if !cfg.Legacy {
			sp, _, _ = resolveAt(cfg, layers, cliName, activity, lvl, nil, "", turn)
		}
		if sp != nil && !HasSubagents(cliName) && !Delegated(cliName, activity) && len(modelsIn(cfg, layers, cliName)) > 1 {
			who = append(who, fmt.Sprintf("%s running %s", cliName, sp.Model))
		} else {
			who = append(who, cliName)
		}
	}
	need, err := Need(layers, activity, lvl)
	if err != nil {
		return "", err
	}
	whoStr := "none"
	if len(who) > 0 {
		whoStr = strings.Join(who, ", ")
	}
	return fmt.Sprintf("%s/%s (%s: %s)", activity, lvl, need, whoStr), nil
}

// CLIFor is the one CLI that runs activity: flag (--cli), else named (ZN_CLI), else, on a walk of the older shape, the role's own.
// With none of them it is "" and the problem says so; who is the command that asks.
func CLIFor(layers []ModelsLayer, activity, flag, named, who string) (cliName, problem string, err error) {
	if flag != "" {
		return flag, "", nil
	}
	if named != "" {
		return named, "", nil
	}
	cfg, err := Config(layers)
	if err != nil {
		return "", "", err
	}
	if !cfg.Legacy {
		return "", fmt.Sprintf("%s: which CLI runs %s? pass --cli <name> or set ZN_CLI", who, activity), nil
	}
	act, err := settingActivity(activity)
	if err != nil {
		return "", "", err
	}
	role := roleOfAct[act]
	for _, layer := range layers {
		if _, ok := layer.Roles[role]; !ok {
			continue
		}
		r, err := ResolveRole(layers, role, "")
		if err != nil {
			return "", "", err
		}
		return r.Order[0], "", nil
	}
	return "", fmt.Sprintf("no %s on the walk names role %s (%s runs on it)", ModelsFile, role, activity), nil
}

// Refusal formats the refusal message when cliName cannot deliver activity at level.
func Refusal(layers []ModelsLayer, cliName, activity, level, why string) (string, error) {
	lvl := level
	if lvl == "" {
		lvl = "normal"
	}
	need, err := Need(layers, activity, lvl)
	if err != nil {
		return "", err
	}
	who, err := Deliverers(layers, activity, lvl)
	if err != nil {
		return "", err
	}
	clis := "none"
	if len(who) > 0 {
		clis = strings.Join(who, ", ")
	}
	reason := why
	if reason == "" {
		reason = "it does not"
	}
	return fmt.Sprintf("%s cannot deliver %s/%s (%s): %s; start a worker whose CLI has %s (%s), or set --cli", cliName, activity, lvl, need, reason, need, clis), nil
}

// ResolveAlias resolves a single alias (xlight, light, heavy, ultra) on cliName.
func ResolveAlias(layers []ModelsLayer, cliName, alias string) (*Spec, string, error) {
	cfg, err := Config(layers)
	if err != nil {
		return nil, "", err
	}
	if !isCLI(cliName) {
		return nil, fmt.Sprintf("%s is not a supported CLI (%s)", cliName, strings.Join(CLIs, ", ")), nil
	}
	if cfg.Legacy {
		if alias == "light" {
			sp, why, lerr := legacySpec(layers, cliName, "code")
			if lerr != nil {
				return nil, "", lerr
			}
			if sp != nil {
				cp := *sp
				cp.Alias = "light"
				return &cp, "", nil
			}
			if why == "" {
				why = "the implementation role is not there"
			}
			return nil, fmt.Sprintf("%s does not define light: %s", cliName, why), nil
		}
		return nil, fmt.Sprintf("%s does not define %s: this walk has no [activities] yet, so it defines no aliases (only light, the implementation role's model)", cliName, alias), nil
	}
	if !SessionReadCLIs[cliName] && alias == "ultra" {
		return nil, fmt.Sprintf("%s has no verified session-file reader and is blocked from ultra", cliName), nil
	}
	var defPtr *CliDef
	if d, ok := cfg.CLIs[cliName]; ok {
		defPtr = &d
	}
	sp, why := specFor(cliName, defPtr, cfg.Catalog, Setting{Alias: alias}, 1, false, "", 0, nil)
	if sp != nil && !SessionReadCLIs[cliName] && (sp.Rank >= aliasRank["ultra"] || sp.Alias == "ultra") {
		return nil, fmt.Sprintf("%s has no verified session-file reader and is blocked from ultra", cliName), nil
	}
	return sp, why, nil
}

// FallbackSpecs returns ordered sibling CLI candidates for quota fallback without primaryCLI or alias downgrades.
func FallbackSpecs(layers []ModelsLayer, primaryCLI, activity, level string, authors []string) ([]Spec, error) {
	return FallbackSpecsAt(layers, primaryCLI, activity, level, authors, 0)
}

// FallbackSpecsAt is FallbackSpecs for turn under strict preference order (c0801).
func FallbackSpecsAt(layers []ModelsLayer, primaryCLI, activity, level string, authors []string, turn int) ([]Spec, error) {
	return fallbackSpecsAt(layers, primaryCLI, activity, level, authors, turn, false)
}

// FallbackSpecsFrontier returns ordered sibling CLI candidates for --frontier, ignoring settings.Fallthrough == false while honoring explicit fallbacks lists.
func FallbackSpecsFrontier(layers []ModelsLayer, primaryCLI, activity, level string, authors []string, turn int) ([]Spec, error) {
	return fallbackSpecsAt(layers, primaryCLI, activity, level, authors, turn, true)
}

func fallbackSpecsAt(layers []ModelsLayer, primaryCLI, activity, level string, authors []string, turn int, ignoreFallthrough bool) ([]Spec, error) {
	cfg, err := Config(layers)
	if err != nil {
		return nil, err
	}
	settings := SettingsOf(layers)
	if !settings.Fallthrough && !ignoreFallthrough {
		return []Spec{}, nil
	}
	lvl, prob := checkedLevel(level)
	if lvl == "" {
		return nil, fmt.Errorf("%s", prob)
	}
	act, err := settingActivity(activity)
	if err != nil {
		return nil, err
	}
	var cliOrder []string
	if cfg.Legacy {
		role := roleOfAct[act]
		hasRole := false
		for _, layer := range layers {
			if _, ok := layer.Roles[role]; ok {
				hasRole = true
				break
			}
		}
		if !hasRole {
			return []Spec{}, nil
		}
		r, rerr := ResolveRole(layers, role, "")
		if rerr != nil {
			return nil, rerr
		}
		cliOrder = r.Order
	} else {
		if a, ok := cfg.Activities[act]; ok && a.FallbacksSet {
			cliOrder = a.Fallbacks
		} else if settings.FallbacksSet {
			cliOrder = settings.Fallbacks
		} else {
			cliOrder = CLIs
		}
	}
	diff := make([]Spec, 0, len(cliOrder))
	same := make([]Spec, 0, len(cliOrder))
	isReview := reviewAct[act]
	for _, cliName := range cliOrder {
		if cliName == primaryCLI {
			continue
		}
		sp, _, rerr := ResolveReviewAt(layers, cliName, activity, lvl, authors, "", turn)
		if rerr != nil {
			return nil, rerr
		}
		if sp != nil {
			if isReview && sp.SameAsAuthor {
				same = append(same, *sp)
			} else {
				diff = append(diff, *sp)
			}
		}
	}
	return append(diff, same...), nil
}
