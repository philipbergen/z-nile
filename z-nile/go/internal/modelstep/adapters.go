// Package modelstep starts a model CLI headless under supervision and reads its stream. It is the one place a model is
// started: the idea stage calls Drive, the dispatcher calls Launch. It imports no command package and never reads the
// process environment.
package modelstep

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// The token count is the same for every CLI: input + cache writes + output (reasoning included), cache reads left out.
// claude gives usage on each assistant message and modelUsage on its result; grok a usage line per call and a total on
// its end line; agent only a total on its result line, so its step is capped by model calls; kimi prints none, so the
// runner feeds the usage.record lines of the session's wire file here; agy gives usage per finished step.

// Request is what an adapter needs to build a CLI's command line.
type Request struct {
	Prompt, Model, Effort, Cwd, Session string
	FilesOnly                           bool // passed to the adapter's Argv
}

// TokenUsage holds the four token buckets used for USD cost pricing.
type TokenUsage struct {
	Input      int64
	CacheWrite int64
	CacheRead  int64
	Output     int64
}

// Pricing holds per-million-token USD rates for one model.
type Pricing struct {
	InputPerMTok      float64
	CacheWritePerMTok float64
	CacheReadPerMTok  float64
	OutputPerMTok     float64
}

// CostUSD computes the USD cost of u under pricing p.
func (p Pricing) CostUSD(u TokenUsage) float64 {
	return (float64(u.Input)*p.InputPerMTok +
		float64(u.CacheWrite)*p.CacheWritePerMTok +
		float64(u.CacheRead)*p.CacheReadPerMTok +
		float64(u.Output)*p.OutputPerMTok) / 1_000_000.0
}

// Acc is what an adapter has read from a CLI's stream so far.
type Acc struct {
	Live               int                // the running token count
	Final              *int               // the count the CLI reported at its end
	ByMessage          map[string]int     // the largest usage seen per message (agy: per step)
	Pricing            *Pricing           // optional per-token USD rates
	LiveCostUSD        float64            // monotonic running USD cost
	FinalCostUSD       *float64           // USD cost reported at run end
	ByMessageCost      map[string]float64 // largest USD cost seen per message/step
	StreamTotalCostUSD float64            // largest explicit total_cost_usd/cost_usd seen in stream
	UsageEvents        int                // monotonic counter for unnamed usage events
	Quota              string             // why the CLI is out of quota, when it said so
	StopReason         string             // latched Anthropic stop_reason ("refusal" or "schema_enforcement_failed")
	ErrorText          string             // the CLI's own error report
	HasError           bool               // an error was reported, with or without words
	CLIText            string             // the last text the CLI itself printed, never the model's words
	BackgroundIdle     bool               // agy waits for its background tasks
	Progress           int                // one more on each event that is neither a notice nor an error
	Open               map[string]bool
	Calls              int
	CallIDs            map[string]bool
	Turns              int
	InTurn             bool
	TurnHasID          bool
	NoIDTurns          int    // turns in a row that carried no model_call_id
	Unknown            string // why the call cap cannot be trusted on this stream
	Session            string
	Note               string // one short line for the trail: the tool and its target, or a message's first words
}

// Outcome is how a step that ended by itself ended: "ok", "failed" or "quota".
type Outcome string

// Adapter is one runtime: its command line and the reader of its stream.
type Adapter struct {
	CLI                string
	Runtime            string
	CallCapped         bool // no running token count: the step stops on max_calls
	RequestCostMetered bool // emits per-request usage during stream execution
	FilesOnly          bool // whether Argv honours Request.FilesOnly (claude-cli only)
	Argv               func(Request) []string
	Feed               func(*Acc, string)
}

// QuotaWords is what a CLI prints when it is out of quota or rate limited (any of these, in any case).
var QuotaWords = []string{
	"rate limit", "rate_limit", "rate-limit", "usage limit", "quota", "insufficient credit", "insufficient balance",
	"out of credits", "limit reached", "too many requests", "status 429", "error 429", "http 429",
	"resource_exhausted", "exhausted your capacity",
}

// WaitingWords is what a CLI prints while it waits for quota instead of failing.
var WaitingWords = []string{"retrying in", "retry in", "waiting for", "try again", "resets at", "reset at"}

// NoIDTurns is how many turns in a row without a model_call_id make the call cap untrustworthy.
const NoIDTurns = 3

// ClaudeSettings turns claude's own sandbox off, so that the gate's jail can engage inside the step.
const ClaudeSettings = `{"sandbox":{"enabled":false}}`

// StepEnv is what a runtime's step environment adds. Claude Code allows one shell command at most BASH_MAX_TIMEOUT_MS,
// and an author waits on its nested review as one command.
var StepEnv = map[string]map[string]string{
	"claude-cli": {"BASH_MAX_TIMEOUT_MS": "7200000"},
}

// Mentions returns the first of words that text contains, in any case, or "".
func Mentions(text string, words []string) string {
	lower := strings.ToLower(text)
	for _, w := range words {
		if strings.Contains(lower, w) {
			return w
		}
	}
	return ""
}

// NewAcc returns an empty accumulator.
func NewAcc() *Acc {
	return &Acc{
		ByMessage:     map[string]int{},
		ByMessageCost: map[string]float64{},
		Open:          map[string]bool{},
		CallIDs:       map[string]bool{},
	}
}

type object = map[string]any

func decode(line string) object {
	if !strings.HasPrefix(line, "{") {
		return nil
	}
	var out object
	if json.Unmarshal([]byte(line), &out) != nil {
		return nil
	}
	return out
}

func obj(v any) object  { o, _ := v.(object); return o }
func list(v any) []any  { l, _ := v.([]any); return l }
func str(v any) string  { s, _ := v.(string); return s }
func isTrue(v any) bool { b, _ := v.(bool); return b }

func num(v any) float64 {
	if n, ok := v.(float64); ok {
		return n
	}
	return 0
}

// word is v as the CLI would show it.
func word(v any) string {
	switch t := v.(type) {
	case nil:
		return "nil"
	case string:
		return t
	case float64:
		if t == math.Trunc(t) && math.Abs(t) < 1e15 {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'g', 14, 64)
	case bool:
		return strconv.FormatBool(t)
	}
	text, err := json.Marshal(v)
	if err != nil {
		return "?"
	}
	return string(text)
}

// firstWord is word of the first value that is there and not false.
func firstWord(fallback string, values ...any) string {
	for _, v := range values {
		if v != nil && v != false {
			return word(v)
		}
	}
	return fallback
}

var blanks = regexp.MustCompile(`[ \t\n\v\f\r]+`)

func words(s string, n int) string {
	flat := strings.Trim(blanks.ReplaceAllString(s, " "), " ")
	if len(flat) > n {
		return flat[:n]
	}
	return flat
}

func targetOf(input any) string {
	in := obj(input)
	for _, key := range []string{"command", "file_path", "path", "pattern", "query", "url", "prompt"} {
		if v := str(in[key]); v != "" {
			return words(v, 72)
		}
	}
	return ""
}

func named(name, target string) string {
	if target == "" {
		return name
	}
	return name + " " + target
}

func toolName(v any) string {
	if s := str(v); s != "" {
		return s
	}
	return "tool"
}

// noteFromMessage is one line a person can read; a tool wins over prose on the same message.
func noteFromMessage(message any) string {
	tool, text := "", ""
	for _, raw := range list(obj(message)["content"]) {
		block := obj(raw)
		name, isName := block["name"].(string)
		if block["type"] == "tool_use" && isName {
			tool = named(name, targetOf(block["input"]))
		} else if block["type"] == "text" && text == "" {
			text = words(str(block["text"]), 72)
		}
	}
	if tool != "" {
		return tool
	}
	return text
}

// snake counts claude's and grok's usage objects.
func snake(v any) int {
	u := obj(v)
	return int(num(u["input_tokens"]) + num(u["cache_creation_input_tokens"]) + num(u["output_tokens"]))
}

func sumLive(acc *Acc) {
	n := 0
	for _, v := range acc.ByMessage {
		n += v
	}
	acc.Live = n
}

func finiteNonNeg(v any) (float64, bool) {
	f, ok := v.(float64)
	if !ok || math.IsNaN(f) || math.IsInf(f, 0) || f < 0 {
		return 0, false
	}
	return f, true
}

func snakeUsage(v any) TokenUsage {
	u := obj(v)
	return TokenUsage{
		Input:      int64(num(u["input_tokens"])),
		CacheWrite: int64(num(u["cache_creation_input_tokens"])),
		CacheRead:  int64(num(u["cache_read_input_tokens"])),
		Output:     int64(num(u["output_tokens"])),
	}
}

func recordMessageCost(acc *Acc, key string, u TokenUsage, streamObj object) {
	if acc.ByMessageCost == nil {
		acc.ByMessageCost = map[string]float64{}
	}
	cost := 0.0
	if acc.Pricing != nil {
		cost = acc.Pricing.CostUSD(u)
	}
	if streamObj != nil {
		if c, ok := finiteNonNeg(streamObj["cost_usd"]); ok && c > cost {
			cost = c
		}
	}
	if cost > acc.ByMessageCost[key] {
		acc.ByMessageCost[key] = cost
	}
	updateLiveCost(acc)
}

func recordStreamTotal(acc *Acc, j object) {
	if j == nil {
		return
	}
	for _, k := range []string{"total_cost_usd", "cost_usd"} {
		if c, ok := finiteNonNeg(j[k]); ok && c > acc.StreamTotalCostUSD {
			acc.StreamTotalCostUSD = c
		}
	}
	updateLiveCost(acc)
}

func updateLiveCost(acc *Acc) {
	sum := 0.0
	for _, c := range acc.ByMessageCost {
		sum += c
	}
	best := math.Max(acc.StreamTotalCostUSD, sum)
	if best > acc.LiveCostUSD {
		acc.LiveCostUSD = best
	}
}

func setFinalCost(acc *Acc, c float64) {
	if math.IsNaN(c) || math.IsInf(c, 0) || c < 0 {
		return
	}
	if acc.FinalCostUSD == nil || c > *acc.FinalCostUSD {
		v := c
		acc.FinalCostUSD = &v
	}
	if c > acc.LiveCostUSD {
		acc.LiveCostUSD = c
	}
}

// CostUSD returns the metered USD cost of a step: max(LiveCostUSD, *FinalCostUSD).
func CostUSD(acc *Acc) float64 {
	if acc == nil {
		return 0
	}
	best := acc.LiveCostUSD
	if acc.FinalCostUSD != nil && *acc.FinalCostUSD > best {
		best = *acc.FinalCostUSD
	}
	return best
}

func setFinal(acc *Acc, n int) { acc.Final = &n }

// ToolRunning reports whether a tool call runs: the stall timer gives way to the tool ceiling while one does.
func ToolRunning(acc *Acc) bool { return len(acc.Open) > 0 || acc.BackgroundIdle }

func markProgress(acc *Acc) {
	acc.CLIText = ""
	acc.BackgroundIdle = false
	acc.Progress++
}

var agyIdle = regexp.MustCompile(`^[ \t\n\v\f\r]*root agent idle; waiting for [0-9]+ background (?:task\(s\)|tasks?) to finish[ \t\n\v\f\r]*$`)

// IsAgyBackgroundIdle reports whether a stderr line is agy's background-task idle notice, not a wait for quota.
func IsAgyBackgroundIdle(line string) bool { return agyIdle.MatchString(strings.ToLower(line)) }

const agyIdlePrefix = "root agent idle; waiting for "

var agyIdleSuffixes = []string{
	" background task(s) to finish", " background tasks to finish", " background task to finish",
}

// IsAgyBackgroundIdlePrefix reports whether an incomplete stderr fragment could still become an agy idle notice.
func IsAgyBackgroundIdlePrefix(text string) bool {
	s := strings.TrimLeft(strings.ToLower(text), " \t\n\v\f\r")
	if len(s) <= len(agyIdlePrefix) {
		return strings.HasPrefix(agyIdlePrefix, s)
	}
	rest, ok := strings.CutPrefix(s, agyIdlePrefix)
	if !ok {
		return false
	}
	after := strings.TrimLeft(rest, "0123456789")
	if after == rest {
		return false
	}
	for _, suffix := range agyIdleSuffixes {
		if strings.HasPrefix(suffix, after) {
			return true
		}
	}
	return IsAgyBackgroundIdle(s)
}

// StripAgyBackgroundIdle drops agy's idle notices and empty lines from text and reports whether there was a notice.
func StripAgyBackgroundIdle(text string) (string, bool) {
	var kept []string
	matched := false
	for _, line := range strings.Split(text, "\n") {
		if IsAgyBackgroundIdle(line) {
			matched = true
		} else if line != "" {
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "\n"), matched
}

// NoteStderr returns the stderr text the waiting words are looked for in, and records an agy idle notice on acc.
func NoteStderr(acc *Acc, runtime, text string) string {
	if runtime != "agy-cli" {
		return text
	}
	stripped, matched := StripAgyBackgroundIdle(text)
	if matched {
		acc.BackgroundIdle = true
	}
	return stripped
}

func isNotice(j object) bool {
	for _, key := range []string{"type", "event"} {
		if j[key] == "system" || j[key] == "rate_limit_event" {
			return true
		}
	}
	return false
}

func isFailure(j object) bool {
	return j["type"] == "error" || j["event"] == "error" || j["error"] != nil || isTrue(j["is_error"])
}

func tail(text string, n int) string {
	if len(text) > n {
		return text[len(text)-n:]
	}
	return text
}

func noteCLIText(acc *Acc, text string) {
	switch {
	case text == "":
	case acc.CLIText == "":
		acc.CLIText = text
	default:
		acc.CLIText = tail(acc.CLIText+"\n"+text, 4096)
	}
}

func noteCLINotice(acc *Acc, j object) {
	text := str(j["error"])
	if text == "" {
		text = str(j["message"])
	}
	noteCLIText(acc, text)
}

// noteError records the CLI's own error report, and the quota when its words name one.
func noteError(acc *Acc, text string) {
	acc.ErrorText, acc.HasError = text, true
	noteCLIText(acc, text)
	if Mentions(text, QuotaWords) != "" {
		acc.Quota = text
	}
}

func claudeFeed(acc *Acc, line string) {
	acc.Note = ""
	j := decode(line)
	if j == nil {
		noteCLIText(acc, line)
		return
	}
	if s := str(j["session_id"]); s != "" {
		acc.Session = s
	}
	message := obj(j["message"])
	_, hasBlocks := message["content"].([]any)
	switch {
	case j["type"] == "assistant" && message != nil:
		markProgress(acc)
		id, ok := message["id"].(string)
		if !ok {
			id = "message"
		}
		// every content block of one message repeats its usage: count the message once, at its largest
		acc.ByMessage[id] = max(acc.ByMessage[id], snake(message["usage"]))
		sumLive(acc)
		recordMessageCost(acc, id, snakeUsage(message["usage"]), message)
		recordStreamTotal(acc, j)
		acc.Note = noteFromMessage(message)
		switch str(message["stop_reason"]) {
		case OutcomeRefusal:
			acc.StopReason = OutcomeRefusal
			acc.HasError = true
			if acc.ErrorText == "" || acc.ErrorText == "stop_reason: "+OutcomeSchemaEnforcementFailed {
				acc.ErrorText = "stop_reason: " + OutcomeRefusal
			}
		case OutcomeSchemaEnforcementFailed:
			if acc.StopReason != OutcomeRefusal {
				acc.StopReason = OutcomeSchemaEnforcementFailed
				acc.HasError = true
				if acc.ErrorText == "" {
					acc.ErrorText = "stop_reason: " + OutcomeSchemaEnforcementFailed
				}
			}
		}
		for _, raw := range list(message["content"]) {
			block := obj(raw)
			if call, ok := block["id"].(string); ok && block["type"] == "tool_use" {
				acc.Open[call] = true
			}
		}
	case j["type"] == "user" && hasBlocks:
		markProgress(acc)
		for _, raw := range list(message["content"]) {
			block := obj(raw)
			if call, ok := block["tool_use_id"].(string); ok && block["type"] == "tool_result" {
				delete(acc.Open, call)
			}
		}
	case j["type"] == "rate_limit_event":
		if info := obj(j["rate_limit_info"]); info["status"] == "rejected" {
			acc.Quota = fmt.Sprintf("rate limit rejected (%s, resets %s)",
				firstWord("?", info["rateLimitType"]), firstWord("?", info["resetsAt"]))
		}
	case j["type"] == "system":
		noteCLINotice(acc, j)
	case j["type"] == "result":
		claudeResult(acc, j)
	case isNotice(j):
		noteCLINotice(acc, j)
	case isFailure(j):
		if acc.StopReason == "" {
			errText := firstWord("", j["error"], j["message"])
			if IsSchemaEnforcementFailure(str(j["stop_reason"]), errText) {
				acc.StopReason = OutcomeSchemaEnforcementFailed
				acc.HasError = true
				acc.ErrorText = errText
				noteCLIText(acc, errText)
			}
		}
	default:
		markProgress(acc)
	}
}

func claudeResult(acc *Acc, j object) {
	recordStreamTotal(acc, j)
	if perModel, ok := j["modelUsage"].(object); ok {
		n := 0.0
		var u TokenUsage
		for _, raw := range perModel {
			mu := obj(raw)
			n += num(mu["inputTokens"]) + num(mu["cacheCreationInputTokens"]) + num(mu["outputTokens"])
			u.Input += int64(num(mu["inputTokens"]))
			u.CacheWrite += int64(num(mu["cacheCreationInputTokens"]))
			u.CacheRead += int64(num(mu["cacheReadInputTokens"]))
			u.Output += int64(num(mu["outputTokens"]))
		}
		setFinal(acc, int(n))
		cost := acc.StreamTotalCostUSD
		if acc.Pricing != nil {
			if pc := acc.Pricing.CostUSD(u); pc > cost {
				cost = pc
			}
		}
		if cost > 0 {
			setFinalCost(acc, cost)
		}
	} else if usage, ok := j["usage"].(object); ok {
		setFinal(acc, snake(usage))
		cost := acc.StreamTotalCostUSD
		if acc.Pricing != nil {
			if pc := acc.Pricing.CostUSD(snakeUsage(usage)); pc > cost {
				cost = pc
			}
		}
		if cost > 0 {
			setFinalCost(acc, cost)
		}
	} else if acc.StreamTotalCostUSD > 0 {
		setFinalCost(acc, acc.StreamTotalCostUSD)
	}
	subtype, hasSubtype := j["subtype"].(string)
	sr := str(j["stop_reason"])
	isErr := isTrue(j["is_error"]) || (hasSubtype && subtype != "success")
	text := str(j["result"])
	if sr == OutcomeRefusal || acc.StopReason == OutcomeRefusal {
		acc.StopReason = OutcomeRefusal
		acc.HasError = true
		if (sr == OutcomeRefusal || isErr) && text != "" {
			acc.ErrorText = text
		} else if acc.ErrorText == "" || acc.ErrorText == "stop_reason: "+OutcomeSchemaEnforcementFailed {
			acc.ErrorText = "stop_reason: " + OutcomeRefusal
		}
		noteCLIText(acc, acc.ErrorText)
		return
	}
	if sr == OutcomeSchemaEnforcementFailed || acc.StopReason == OutcomeSchemaEnforcementFailed || (isErr && IsSchemaEnforcementFailure(sr, text)) {
		acc.StopReason = OutcomeSchemaEnforcementFailed
		acc.HasError = true
		if (sr == OutcomeSchemaEnforcementFailed || isErr) && text != "" {
			acc.ErrorText = text
		} else if acc.ErrorText == "" {
			switch {
			case sr != "":
				acc.ErrorText = "stop_reason: " + sr
			case subtype != "":
				acc.ErrorText = subtype
			default:
				acc.ErrorText = OutcomeSchemaEnforcementFailed
			}
		}
		noteCLIText(acc, acc.ErrorText)
		return
	}
	if !isErr {
		markProgress(acc)
		return
	}
	// an error result is the CLI's report, not the model's prose
	if text == "" {
		text = subtype
	}
	said := acc.Quota
	noteError(acc, text)
	if said != "" {
		acc.Quota = said
	}
}

func kimiModel(id string) string {
	if rest, ok := strings.CutPrefix(id, "kimi-code-"); ok {
		return "kimi-code/" + rest
	}
	return id
}

func kimiFeed(acc *Acc, line string) {
	acc.Note = ""
	j := decode(line)
	if j == nil {
		noteCLIText(acc, line)
		return
	}
	if s := str(j["session_id"]); s != "" {
		acc.Session = s
	}
	switch {
	case j["type"] == "usage.record":
		markProgress(acc)
		u := obj(j["usage"])
		acc.Live += int(num(u["inputOther"]) + num(u["inputCacheCreation"]) + num(u["output"]))
		setFinal(acc, acc.Live)
	case j["type"] == "error" || j["error"] != nil:
		noteError(acc, firstWord(line, j["message"], j["error"]))
	case isNotice(j):
		noteCLINotice(acc, j)
	case !isTrue(j["is_error"]):
		markProgress(acc)
	}
}

func grokFeed(acc *Acc, line string) {
	acc.Note = ""
	j := decode(line)
	if j == nil {
		noteCLIText(acc, line)
		return
	}
	call, hasCall := j["toolCallId"].(string)
	switch {
	case j["type"] == "usage":
		markProgress(acc)
		acc.Live += snake(j["usage"])
		acc.UsageEvents++
		key := call
		if !hasCall || key == "" {
			key = fmt.Sprintf("usage-%d", acc.UsageEvents)
		}
		recordMessageCost(acc, key, snakeUsage(j["usage"]), j)
		recordStreamTotal(acc, j)
	case j["type"] == "end":
		markProgress(acc)
		setFinal(acc, snake(j["usage"]))
		recordStreamTotal(acc, j)
		cost := acc.StreamTotalCostUSD
		if acc.Pricing != nil {
			if pc := acc.Pricing.CostUSD(snakeUsage(j["usage"])); pc > cost {
				cost = pc
			}
		}
		if cost > 0 {
			setFinalCost(acc, cost)
		}
		if s, ok := j["sessionId"].(string); ok {
			acc.Session = s
		}
	case j["type"] == "tool_call" && hasCall:
		markProgress(acc)
		acc.Open[call] = true
		acc.Note = toolName(j["name"]) + " " + call
	case j["type"] == "tool_call_update" && hasCall:
		markProgress(acc)
		if j["status"] == "completed" || j["status"] == "failed" {
			delete(acc.Open, call)
		}
	case j["type"] == "error" || j["error"] != nil:
		noteError(acc, firstWord(line, j["message"], j["error"], j["data"]))
	case isNotice(j):
		noteCLINotice(acc, j)
	case !isTrue(j["is_error"]):
		markProgress(acc)
	}
}

// agentTypes are agent's line types: anything else is a stream the call cap can't be trusted on.
var agentTypes = map[string]bool{
	"system": true, "user": true, "assistant": true, "thinking": true, "tool_call": true, "result": true,
}

func doubt(acc *Acc, why string) {
	if acc.Unknown == "" {
		acc.Unknown = why
	}
}

func agentFeed(acc *Acc, line string) {
	acc.Note = ""
	j := decode(line)
	if j == nil {
		noteCLIText(acc, line)
		doubt(acc, "a line that is not JSON")
		return
	}
	kind := str(j["type"])
	if !agentTypes[kind] {
		doubt(acc, "a line of type "+word(j["type"]))
	}
	if kind == "result" {
		if u, ok := j["usage"].(object); ok {
			setFinal(acc, int(num(u["inputTokens"])+num(u["cacheWriteTokens"])+num(u["outputTokens"])))
		}
		subtype, hasSubtype := j["subtype"].(string)
		if isTrue(j["is_error"]) {
			noteError(acc, firstWord("error", j["result"], j["subtype"]))
		} else if (!hasSubtype || subtype == "success") && j["error"] == nil {
			markProgress(acc)
		}
		return
	}
	if isNotice(j) {
		noteCLINotice(acc, j)
	} else if !isFailure(j) {
		markProgress(acc)
	}
	if kind == "user" {
		acc.InTurn = false
	}
	call, hasCall := j["call_id"].(string)
	if kind == "tool_call" && hasCall {
		switch j["subtype"] {
		case "started":
			acc.Open[call] = true
			input := j["input"]
			if input == nil || input == false {
				input = j["arguments"]
			}
			acc.Note = named(toolName(j["name"]), targetOf(input))
		case "completed":
			delete(acc.Open, call)
			acc.InTurn = false
		}
	}
	modelCall, hasModelCall := j["model_call_id"].(string)
	if kind == "assistant" {
		if noted := noteFromMessage(j["message"]); noted != "" {
			acc.Note = noted
		}
	}
	// a turn starts at the first thinking or assistant line, or tool call started without a model_call_id, after a user
	// line or a finished tool call: a model call, counted even when it carries no model_call_id
	bareTool := kind == "tool_call" && j["subtype"] == "started" && !hasModelCall
	if (kind == "thinking" || kind == "assistant" || bareTool) && !acc.InTurn {
		if acc.Turns > 0 && !acc.TurnHasID {
			acc.NoIDTurns++
		} else if acc.TurnHasID {
			acc.NoIDTurns = 0
		}
		acc.Turns++
		acc.InTurn = true
		acc.TurnHasID = false
		acc.Calls++
		if acc.NoIDTurns >= NoIDTurns {
			doubt(acc, fmt.Sprintf("%d turns with no model_call_id: max_calls can't be enforced", NoIDTurns))
		}
	}
	// the calls themselves: one per distinct model_call_id; an id inside a turn already counted is that turn's own
	if hasModelCall && !acc.CallIDs[modelCall] {
		acc.CallIDs[modelCall] = true
		if acc.InTurn && !acc.TurnHasID {
			acc.TurnHasID = true
		} else {
			acc.Calls++
		}
	} else if hasModelCall && acc.InTurn {
		acc.TurnHasID = true
	}
}

// agyUsage counts input + output (output holds the thinking tokens).
func agyUsage(v any) int {
	u := obj(v)
	return int(num(u["input_tokens"]) + num(u["output_tokens"]))
}

func agyFeed(acc *Acc, line string) {
	acc.Note = ""
	j := decode(line)
	if j == nil {
		noteCLIText(acc, line)
		return
	}
	update, isUpdate := j["step_update"].(object)
	switch {
	case j["event"] == "init":
		markProgress(acc)
		if s := str(j["conversation_id"]); s != "" {
			acc.Session = s
		}
	case j["event"] == "step_update" && isUpdate:
		markProgress(acc)
		agyStep(acc, update)
	case j["event"] == "result":
		if r, ok := j["result"].(object); ok {
			agyResult(acc, r)
		}
	case isNotice(j):
		noteCLINotice(acc, j)
	case !isFailure(j):
		markProgress(acc)
	}
}

func agyStep(acc *Acc, u object) {
	if s := str(u["conversation_id"]); s != "" && acc.Session == "" {
		acc.Session = s
	}
	key := "step" + word(u["step_index"])
	if u["step_type"] == "tool" || u["step_type"] == "subagent" {
		if u["state"] != "ACTIVE" {
			delete(acc.Open, key)
			return
		}
		acc.Open[key] = true
		params := obj(obj(u["tool_info"])["parameters"])
		target := targetOf(params)
		for _, k := range []string{"CommandLine", "AbsolutePath", "TargetFile", "Query", "Url"} {
			if target == "" {
				target = words(str(params[k]), 72)
			}
		}
		acc.Note = named(toolName(u["tool_name"]), target)
		return
	}
	if usage, ok := u["usage"].(object); ok && u["state"] == "DONE" {
		// one count per step, however often its event repeats
		acc.ByMessage[key] = agyUsage(usage)
		sumLive(acc)
		recordMessageCost(acc, key, snakeUsage(usage), u)
	}
}

func agyResult(acc *Acc, r object) {
	if s := str(r["conversation_id"]); s != "" && acc.Session == "" {
		acc.Session = s
	}
	recordStreamTotal(acc, r)
	if n := agyUsage(r["usage"]); n > 0 {
		setFinal(acc, n)
		cost := acc.StreamTotalCostUSD
		if acc.Pricing != nil {
			if pc := acc.Pricing.CostUSD(snakeUsage(r["usage"])); pc > cost {
				cost = pc
			}
		}
		if cost > 0 {
			setFinalCost(acc, cost)
		}
	} else if acc.StreamTotalCostUSD > 0 {
		setFinalCost(acc, acc.StreamTotalCostUSD)
	}
	if r["status"] == "SUCCESS" {
		markProgress(acc)
		return
	}
	text := str(r["error"])
	if text == "" {
		text = firstWord("error", r["finished_reason"], r["status"])
	}
	noteError(acc, text)
}

func withEffort(args []string, flag, effort string) []string {
	if effort != "" {
		args = append(args, flag, effort)
	}
	return args
}

var runtimes = map[string]Adapter{
	"claude-cli": {CLI: "claude", Runtime: "claude-cli", RequestCostMetered: true, FilesOnly: true, Feed: claudeFeed, Argv: func(r Request) []string {
		args := []string{"claude", "-p", r.Prompt, "--output-format", "stream-json", "--verbose", "--model", r.Model}
		if r.FilesOnly {
			args = append(args, "--restricted", "--tools", "Read,Edit,Write", "--strict-mcp-config",
				"--no-session-persistence", "--permission-mode", "acceptEdits")
		} else {
			args = append(args, "--permission-mode", "bypassPermissions")
		}
		args = append(args, "--permission-prompts", "none", "--session-id", r.Session, "--settings", ClaudeSettings)
		return withEffort(args, "--effort", r.Effort)
	}},
	"grok-cli": {CLI: "grok", Runtime: "grok-cli", RequestCostMetered: true, Feed: grokFeed, Argv: func(r Request) []string {
		return withEffort([]string{"grok", "-p", r.Prompt, "--output-format", "streaming-json", "-m", r.Model,
			"--always-approve", "--cwd", r.Cwd, "-s", r.Session}, "--reasoning-effort", r.Effort)
	}},
	"kimi-cli": {CLI: "kimi", Runtime: "kimi-cli", RequestCostMetered: false, Feed: kimiFeed, Argv: func(r Request) []string {
		return []string{"kimi", "-p", r.Prompt, "--output-format", "stream-json", "-m", kimiModel(r.Model)}
	}},
	"agy-cli": {CLI: "agy", Runtime: "agy-cli", RequestCostMetered: true, Feed: agyFeed, Argv: func(r Request) []string {
		return withEffort([]string{"agy", "-p", r.Prompt, "--output-format", "stream-json", "--model", r.Model,
			"--dangerously-skip-permissions"}, "--effort", r.Effort)
	}},
	"cursor-cli": {CLI: "agent", Runtime: "cursor-cli", CallCapped: true, RequestCostMetered: false, Feed: agentFeed, Argv: func(r Request) []string {
		model := r.Model
		if r.Effort != "" {
			model = fmt.Sprintf("%s[effort=%s]", r.Model, r.Effort)
		}
		return []string{"agent", "-p", "--output-format", "stream-json", "--model", model, "--force", "--trust",
			"--sandbox", "disabled", "--workspace", r.Cwd, r.Prompt}
	}},
}

// Get returns the adapter of a runtime.
func Get(runtime string) (Adapter, error) {
	a, ok := runtimes[runtime]
	if !ok {
		return Adapter{}, fmt.Errorf("no adapter for runtime %s", runtime)
	}
	return a, nil
}

func lastLine(text string) string { return text[strings.LastIndexByte(text, '\n')+1:] }

// Finish is the outcome of a step that ended by itself: quota when the CLI said so, ok when it exited 0 with no error.
// An exit 0 with no count is ok and unmeasured: a missing measurement is not a failed stage.
func Finish(acc *Acc, exitOK bool, stderr, runtime string) (Outcome, string) {
	if acc.StopReason == OutcomeRefusal {
		detail := acc.ErrorText
		if detail == "" {
			detail = "stop_reason: " + OutcomeRefusal
		}
		return OutcomeRefusal, detail
	}
	if acc.StopReason == OutcomeSchemaEnforcementFailed {
		detail := acc.ErrorText
		if detail == "" {
			detail = "stop_reason: " + OutcomeSchemaEnforcementFailed
		}
		return OutcomeSchemaEnforcementFailed, detail
	}
	if runtime == "claude-cli" && !exitOK && IsSchemaEnforcementFailure("", stderr) {
		return OutcomeSchemaEnforcementFailed, lastLine(strings.TrimRight(stderr, " \t\n\v\f\r"))
	}
	if acc.Quota != "" {
		return "quota", acc.Quota
	}
	if !exitOK && Mentions(stderr, QuotaWords) != "" {
		return "quota", lastLine(stderr)
	}
	if exitOK && !acc.HasError {
		if acc.Final != nil || acc.Live > 0 {
			return "ok", "done"
		}
		return "ok", fmt.Sprintf("no token count (%s)", runtime)
	}
	why := acc.ErrorText
	if !acc.HasError {
		why = lastLine(strings.TrimRight(stderr, " \t\n\v\f\r"))
	}
	if why == "" {
		why = runtime + " failed"
	}
	return "failed", why
}

// Tokens is the count a step's row records: the CLI's final count when it gave one, else the running one.
func Tokens(acc *Acc) int {
	if acc.Final != nil {
		return *acc.Final
	}
	return acc.Live
}
