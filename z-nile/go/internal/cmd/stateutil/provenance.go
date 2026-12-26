package stateutil

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"znile/internal/agentenv"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/fsx"
	"znile/internal/workprofile"
)

// ProvenanceRow aliases guardutil's canonical provenance table row.
type ProvenanceRow = guardutil.ProvenanceRow

// Front, Mark, SpendRef, Entry, and Derived alias guardutil's canonical provenance who derivation types.
type (
	Front    = guardutil.Front
	Mark     = guardutil.Mark
	SpendRef = guardutil.SpendRef
	Entry    = guardutil.Entry
	Derived  = guardutil.Derived
)

// ProvenanceEvents and ProvenancePublishedEvents re-export guardutil's canonical provenance event lists.
var (
	ProvenanceEvents          = guardutil.ProvenanceEvents
	ProvenancePublishedEvents = guardutil.ProvenancePublishedEvents
)

// AgentMarkers lists the worker CLI environment variables in canonical order.
var AgentMarkers = agentenv.Markers

// AgentOwnVars lists z-nile's own session markers.
var AgentOwnVars = agentenv.Own

// AllAgentMarkers returns AgentMarkers followed by AgentOwnVars.
func AllAgentMarkers() []string {
	return agentenv.All()
}

// FirstSetEnv returns the first non-empty variable name from names in env, or "".
func FirstSetEnv(env []string, names []string) string {
	for _, name := range names {
		if v := cli.EnvLookup(env, name); v != "" {
			return name
		}
	}
	return ""
}

// ParseProvenance delegates to guardutil.ParseProvenance (single reader per format).
func ParseProvenance(text string) ([]ProvenanceRow, error) {
	return guardutil.ParseProvenance(text)
}

// RenderProvenance delegates to guardutil.RenderProvenance.
func RenderProvenance(id string, rows []ProvenanceRow) string {
	return guardutil.RenderProvenance(id, rows)
}

// RecordProvenance delegates to guardutil.RecordProvenance.
func RecordProvenance(existing string, hasExisting bool, id, event, actor, detail, now string) (string, error) {
	return guardutil.RecordProvenance(existing, hasExisting, id, event, actor, detail, now)
}

// IsLiveActor reports whether value is a recordable live provenance actor.
func IsLiveActor(value string) bool {
	return guardutil.IsLiveProvenanceActor(value)
}

// IsValidActor reports whether value matches the stored provenance actor grammar.
func IsValidActor(value string) bool {
	return guardutil.IsValidProvenanceActor(value)
}

// ActorHint carries the detected agent-session flag and effort level from the environment.
type ActorHint struct {
	Agent  bool
	Effort string
}

var (
	provViaRe         = regexp.MustCompile(`^dispatch:[a-z][a-z0-9-]*$`)
	provHeaderIDRe    = regexp.MustCompile(`^# Provenance: (\S+)`)
	provAuthorIdentRe = regexp.MustCompile(`^(.*?) <`)
)

// ProvenanceModelID normalizes model text into lowercase hyphen-separated tokens.
func ProvenanceModelID(text string) string {
	return guardutil.ModelID(text)
}

// ModelID delegates to guardutil.ModelID.
func ModelID(text string) string { return guardutil.ModelID(text) }

// FromTrailer delegates to guardutil.FromTrailer.
func FromTrailer(trailer string, people map[string]bool) string {
	return guardutil.FromTrailer(trailer, people)
}

// AgentOf delegates to guardutil.AgentOf.
func AgentOf(values []string, people map[string]bool) string {
	return guardutil.AgentOf(values, people)
}

// FromCommit delegates to guardutil.FromCommit.
func FromCommit(author string, trailers []string, people map[string]bool) string {
	return guardutil.FromCommit(author, trailers, people)
}

// Select delegates to guardutil.Select.
func Select(life []guardutil.Commit, people map[string]bool, fronts map[string]Front, mark Mark) Derived {
	return guardutil.Select(life, people, fronts, mark)
}

// Merge delegates to guardutil.Merge.
func Merge(derived Derived, rows []ProvenanceRow, worker string) []Entry {
	return guardutil.Merge(derived, rows, worker)
}

// WorkerRow delegates to guardutil.WorkerRow.
func WorkerRow(rows []SpendRef) *SpendRef { return guardutil.WorkerRow(rows) }

// WorkerOf delegates to guardutil.WorkerOf.
func WorkerOf(row *SpendRef) string { return guardutil.WorkerOf(row) }

// FormatLine delegates to guardutil.FormatLine.
func FormatLine(e Entry) string { return guardutil.FormatLine(e) }

// ProvenanceHuman formats a human provenance actor.
func ProvenanceHuman(name string) string {
	return "human:" + name
}

// ProvenanceAgent formats an agent provenance actor.
func ProvenanceAgent(model, effort string) string {
	if effort == "" {
		effort = "unknown"
	}
	return fmt.Sprintf("agent:%s effort %s", ProvenanceModelID(model), effort)
}

// ProvenanceHint reads agent markers and CLAUDE_EFFORT from env.
func ProvenanceHint(env []string) ActorHint {
	return ActorHint{
		Agent:  FirstSetEnv(env, AllAgentMarkers()) != "",
		Effort: cli.EnvLookup(env, "CLAUDE_EFFORT"),
	}
}

// ResolveActor resolves the provenance actor from flag, ZN_ACTOR, agent hint, and git author name.
func ResolveActor(flagVal, envVal string, hint ActorHint, gitName string) (string, string) {
	for _, given := range []string{flagVal, envVal} {
		if given != "" {
			if IsLiveActor(given) {
				return given, ""
			}
			return "", fmt.Sprintf("not an actor: %s (human:<name> or agent:<model> effort <level>)", given)
		}
	}
	if hint.Agent {
		return ProvenanceAgent("unknown", hint.Effort), ""
	}
	if gitName != "" {
		return ProvenanceHuman(gitName), ""
	}
	return "unknown", ""
}

// ValidateVia validates ZN_VIA as empty or dispatch:<step>.
func ValidateVia(value string) (string, string) {
	if value == "" {
		return "", ""
	}
	if provViaRe.MatchString(value) {
		return value, ""
	}
	return "", fmt.Sprintf("ZN_VIA is not dispatch:<step>: %s", value)
}

// RaftDetail formats the detail column of a rafted provenance row.
func RaftDetail(raft, via string) string {
	if via != "" {
		return fmt.Sprintf("raft=%s; via=%s", raft, via)
	}
	return "raft=" + raft
}

// NowProvenanceUTC returns the current UTC timestamp in provenance.md's "YYYY-MM-DD HH:MM" format.
func NowProvenanceUTC() string {
	return time.Now().UTC().Format("2006-01-02 15:04")
}

// LiveActor resolves the actor matching lifecycle.actor (flag, ZN_ACTOR, agent markers, else git var GIT_AUTHOR_IDENT).
func LiveActor(ctx context.Context, dir string, env []string, opts map[string][]string) (string, error) {
	flagVal := ""
	if vals := opts["--actor"]; len(vals) > 0 {
		flagVal = vals[0]
	}
	identOut, _, identCode, identErr := cli.GitRun(ctx, dir, env, "var", "GIT_AUTHOR_IDENT")
	gitName := ""
	if identErr == nil && identCode == 0 {
		if m := provAuthorIdentRe.FindStringSubmatch(identOut); m != nil {
			gitName = m[1]
		}
	}
	resolved, why := ResolveActor(flagVal, cli.EnvLookup(env, "ZN_ACTOR"), ProvenanceHint(env), gitName)
	if resolved == "" {
		if why == "" {
			why = "not an actor"
		}
		return "", CLIFail(why)
	}
	return resolved, nil
}

// Who resolves the live actor and optional ZN_VIA for lifecycle recording commands, failing closed if unknown.
func Who(ctx context.Context, dir string, env []string, opts map[string][]string) (actor, via string, err error) {
	resolved, err := LiveActor(ctx, dir, env, opts)
	if err != nil {
		return "", "", err
	}
	if !IsLiveActor(resolved) {
		return "", "", CLIFail("no git identity to record: set user.name or pass --actor")
	}
	viaVal, viaWhy := ValidateVia(cli.EnvLookup(env, "ZN_VIA"))
	if viaWhy != "" {
		return "", "", CLIFail(viaWhy)
	}
	return resolved, viaVal, nil
}

// CheckRecord validates an existing provenance.md inside itemDir before a command mutates or publishes anything.
func CheckRecord(dir, itemDir string) error {
	relPath := itemDir + "/provenance.md"
	fullPath := filepath.Join(dir, filepath.FromSlash(relPath))
	if !guardutil.IsFile(fullPath) {
		return nil
	}
	raw, err := os.ReadFile(fullPath)
	if err != nil {
		return CLIFailf("%s: %s", relPath, err.Error())
	}
	if _, perr := ParseProvenance(string(raw)); perr != nil {
		return CLIFailf("%s: %s", relPath, perr.Error())
	}
	return nil
}

// AppendAndStage appends one provenance row to itemDir/provenance.md (stamping ZN_WORK_PROFILE from env) and stages it with git add.
func AppendAndStage(ctx context.Context, dir string, env []string, itemDir, id, event, actor, detail string) error {
	if err := AppendProvenanceEnv(env, dir, itemDir, id, event, actor, detail); err != nil {
		return err
	}
	relPath := itemDir + "/provenance.md"
	if _, stderr, code, rerr := cli.GitRun(ctx, dir, env, "add", relPath); rerr != nil || code != 0 {
		return EngineErr(fmt.Errorf("git add %s: %s", relPath, strings.TrimSpace(stderr)))
	}
	return nil
}

// AppendProvenanceEnv stamps ZN_WORK_PROFILE from env onto detail and appends the provenance row without staging it.
func AppendProvenanceEnv(env []string, dir, itemDir, id, event, actor, detail string) error {
	profile, _ := workprofile.RawFromEnv(env)
	detail = workprofile.StampProvenanceDetail(detail, profile)
	return AppendProvenance(dir, itemDir, id, event, actor, detail)
}

// AppendProvenance appends an event row to the provenance.md under dir/itemDir, creating it, without staging it.
func AppendProvenance(dir, itemDir, id, event, actor, detail string) error {
	relPath := itemDir + "/provenance.md"
	fullPath := filepath.Join(dir, filepath.FromSlash(relPath))
	existing := ""
	hasExisting := false
	if guardutil.IsFile(fullPath) {
		raw, err := os.ReadFile(fullPath)
		if err != nil {
			return EngineErr(fmt.Errorf("%s: %w", relPath, err))
		}
		existing = string(raw)
		hasExisting = true
	}
	text, err := RecordProvenance(existing, hasExisting, id, event, actor, detail, NowProvenanceUTC())
	if err != nil {
		return EngineErr(fmt.Errorf("%s: %w", relPath, err))
	}
	if err := fsx.ReplaceFile(fullPath, []byte(text), 0o644); err != nil {
		return EngineErr(fmt.Errorf("%s: %w", relPath, err))
	}
	return nil
}

// ProvenanceAppendOnly checks that next strictly appends at least one row to old for id.
func ProvenanceAppendOnly(old string, hasOld bool, next, id string) string {
	n, err := ParseProvenance(next)
	if err != nil {
		return fmt.Sprintf("the new provenance.md does not parse: %s", err.Error())
	}
	headerID := ""
	if m := provHeaderIDRe.FindStringSubmatch(next); m != nil {
		headerID = m[1]
	}
	if headerID != id {
		return fmt.Sprintf("the provenance.md header names another id, not %s", id)
	}
	before := 0
	if hasOld {
		o, oerr := ParseProvenance(old)
		if oerr != nil {
			return fmt.Sprintf("provenance.md on origin/main does not parse (%s)", oerr.Error())
		}
		for i, r := range o {
			if i >= len(n) || n[i] != r {
				return fmt.Sprintf("row %d differs from origin/main: rows are only appended", i+1)
			}
		}
		before = len(o)
	}
	if len(n) <= before {
		return "no row was appended"
	}
	return ""
}

// ProvenancePublishProblem checks append-only and verifies every appended row's event is in allowed.
func ProvenancePublishProblem(old string, hasOld bool, next, id string, allowed []string) string {
	if reason := ProvenanceAppendOnly(old, hasOld, next, id); reason != "" {
		return reason
	}
	n, _ := ParseProvenance(next)
	before := 0
	if hasOld {
		o, _ := ParseProvenance(old)
		before = len(o)
	}
	for i := before; i < len(n); i++ {
		if !slices.Contains(allowed, n[i].Event) {
			return fmt.Sprintf("a %s row is not published here (published: %s)", n[i].Event, strings.Join(allowed, ", "))
		}
	}
	return ""
}

// RaftedProblem says why one issue's record may not ride a rafting pull request: it may only gain rafted rows, each by a live actor and naming
// the raft the pull request puts the issue in. "" means it may.
func RaftedProblem(old string, hasOld bool, next, id, raft string) string {
	if reason := ProvenancePublishProblem(old, hasOld, next, id, []string{"rafted"}); reason != "" {
		return reason
	}
	rows, _ := ParseProvenance(next) // both parsed above
	before, _ := ParseProvenance(old)
	for _, row := range rows[len(before):] {
		if !IsLiveActor(row.Actor) {
			return "a rafted row's actor is not a live form: " + row.Actor
		}
		if !validRaftedDetail(row.Detail, raft) {
			return fmt.Sprintf("a rafted row's detail is not raft=%s[; via=dispatch:<step>][; profile=<name>]: %s", raft, row.Detail)
		}
	}
	return ""
}

func validRaftedDetail(detail, raft string) bool {
	base := RaftDetail(raft, "")
	if detail == base {
		return true
	}
	rest, ok := strings.CutPrefix(detail, base+"; ")
	if !ok {
		return false
	}
	if via, hasVia := strings.CutPrefix(rest, "via="); hasVia {
		if viaOnly, prof, hasProf := strings.Cut(via, "; profile="); hasProf {
			return provViaRe.MatchString(viaOnly) && workprofile.ValidName(prof)
		}
		return provViaRe.MatchString(via)
	}
	if prof, hasProf := strings.CutPrefix(rest, "profile="); hasProf {
		return workprofile.ValidName(prof)
	}
	return false
}

func provenanceExtends(base, side []ProvenanceRow) int {
	for i, r := range base {
		if i >= len(side) || side[i] != r {
			return i + 1
		}
	}
	return 0
}

// ProvenanceUnion unites two appended provenance.md records over common base (theirs first, then ours minus theirs).
func ProvenanceUnion(base string, hasBase bool, ours, theirs string) (string, string) {
	id := "?"
	if m := provHeaderIDRe.FindStringSubmatch(ours); m != nil {
		id = m[1]
	} else if m := provHeaderIDRe.FindStringSubmatch(theirs); m != nil {
		id = m[1]
	}
	var b []ProvenanceRow
	if hasBase {
		parsed, err := ParseProvenance(base)
		if err != nil {
			return "", fmt.Sprintf("the common version does not parse (%s)", err.Error())
		}
		b = parsed
	}
	o, oerr := ParseProvenance(ours)
	if oerr != nil {
		return "", fmt.Sprintf("our version does not parse (%s)", oerr.Error())
	}
	t, terr := ParseProvenance(theirs)
	if terr != nil {
		return "", fmt.Sprintf("origin/main's version does not parse (%s)", terr.Error())
	}
	if badO := provenanceExtends(b, o); badO > 0 {
		return "", fmt.Sprintf("our version changed or removed row %d of the shared one: rows are only appended: restore the row, or merge by hand if you meant it (a renumber, for one; zz-rules, Provenance)", badO)
	}
	if badT := provenanceExtends(b, t); badT > 0 {
		return "", fmt.Sprintf("origin/main's version changed or removed row %d of the shared one", badT)
	}
	rowKey := func(r ProvenanceRow) string {
		return r.When + "|" + r.Event + "|" + r.Actor + "|" + r.Detail
	}
	out := make([]ProvenanceRow, 0, len(t)+len(o))
	out = append(out, b...)
	taken := make(map[string]int)
	for i := len(b); i < len(t); i++ {
		out = append(out, t[i])
		taken[rowKey(t[i])]++
	}
	for i := len(b); i < len(o); i++ {
		k := rowKey(o[i])
		if taken[k] > 0 {
			taken[k]--
		} else {
			out = append(out, o[i])
		}
	}
	return RenderProvenance(id, out), ""
}

// ProvenanceSharedPrefix trims common to the longest prefix shared with other.
func ProvenanceSharedPrefix(common string, hasCommon bool, other string) (string, bool) {
	if !hasCommon {
		return "", false
	}
	c, cerr := ParseProvenance(common)
	o, oerr := ParseProvenance(other)
	if cerr != nil || oerr != nil {
		return common, true
	}
	keep := make([]ProvenanceRow, 0, len(c))
	for i, r := range c {
		if i >= len(o) || o[i] != r {
			break
		}
		keep = append(keep, r)
	}
	id := "?"
	if m := provHeaderIDRe.FindStringSubmatch(common); m != nil {
		id = m[1]
	}
	return RenderProvenance(id, keep), true
}

// ProvenanceSettle decides how a three-way merge resolves one item's provenance.md ("keep", "write", "remove", or refusal).
func ProvenanceSettle(common string, hasCommon bool, ours string, hasOurs bool, theirs string, hasTheirs bool, replay bool) (action, text, problem string) {
	changedOurs := hasOurs != hasCommon || (hasOurs && ours != common)
	changedTheirs := hasTheirs != hasCommon || (hasTheirs && theirs != common)
	take := func(s string, present bool) (string, string, string) {
		if !present {
			return "remove", "", ""
		}
		if _, err := ParseProvenance(s); err != nil {
			return "", "", fmt.Sprintf("the record does not parse (%s)", err.Error())
		}
		return "write", s, ""
	}
	if !changedOurs && !changedTheirs {
		return "keep", "", ""
	}
	if changedOurs && !changedTheirs {
		return take(ours, hasOurs)
	}
	if changedTheirs && !changedOurs {
		return take(theirs, hasTheirs)
	}
	if !hasOurs && !hasTheirs {
		return "remove", "", ""
	}
	if !hasOurs || !hasTheirs {
		return "", "", "one side changed the record and the other has none under this id (an id changed: after a compaction run zn remap, after a renumber merge by hand)"
	}
	shared, hasShared := common, hasCommon
	if replay {
		shared, hasShared = ProvenanceSharedPrefix(common, hasCommon, theirs)
	}
	united, why := ProvenanceUnion(shared, hasShared, ours, theirs)
	if united == "" {
		return "", "", why
	}
	return "write", united, ""
}

// ProvenanceCompactionProblem refuses a merge when one side compacted while the other changed a provenance record.
func ProvenanceCompactionProblem(baseMap, oursMap, theirsMap string, oursChanged, theirsChanged bool) string {
	oursCompacted := oursMap != baseMap
	theirsCompacted := theirsMap != baseMap
	if (oursCompacted && theirsChanged) || (theirsCompacted && oursChanged) {
		return "the merge crosses a compaction (a side numbers items differently from the merge base) and a record changed on the other side: run zn remap (on the compaction's own branch, compact again on the current origin/main)"
	}
	return ""
}

// ProvenanceLocate finds the unique provenance.md path for item id in paths, refusing duplicates.
func ProvenanceLocate(paths []string, id string) (string, string) {
	suffix := "/" + id + "/provenance.md"
	exact := id + "/provenance.md"
	found := ""
	for _, p := range paths {
		if p == exact || strings.HasSuffix(p, suffix) {
			if found != "" {
				return "", fmt.Sprintf("%s has a record in two places (%s and %s)", id, found, p)
			}
			found = p
		}
	}
	return found, ""
}
