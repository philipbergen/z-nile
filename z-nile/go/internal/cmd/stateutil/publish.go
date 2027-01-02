// Package stateutil provides shared origin/main publishing, merging, provenance, rework, claim, closing, rafting, and live helpers for Wave B commands.
package stateutil

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/publish"
	"znile/internal/store"
)

// CLIFailError represents a direct user-facing CLI validation or refusal message printed verbatim to stderr.
type CLIFailError struct {
	Msg string
}

// Error returns the verbatim refusal message.
func (e CLIFailError) Error() string { return e.Msg }

// EngineError wraps an unexpected store, frontmatter, or registry error printed with the "tracker <name>: " prefix.
type EngineError struct {
	Err error
}

// Error returns the wrapped error message.
func (e EngineError) Error() string { return e.Err.Error() }

// Unwrap returns the underlying engine error.
func (e EngineError) Unwrap() error { return e.Err }

// CLIFail constructs a CLIFailError for a direct user-facing refusal.
func CLIFail(msg string) error { return CLIFailError{Msg: msg} }

// CLIFailf constructs a formatted CLIFailError.
func CLIFailf(format string, args ...any) error {
	return CLIFailError{Msg: fmt.Sprintf(format, args...)}
}

// EngineErr wraps an unexpected engine error so WriteErr prefixes it with "tracker <cmd>: ".
func EngineErr(err error) error {
	if err == nil {
		return nil
	}
	var ce CLIFailError
	if errors.As(err, &ce) {
		return err
	}
	var ee EngineError
	if errors.As(err, &ee) {
		return err
	}
	return EngineError{Err: err}
}

// WriteErr formats err to stderr according to the Wave B error-prefix rule and returns exit code 1 (or 0 for nil).
func WriteErr(stderr io.Writer, cmdName string, err error) int {
	if err == nil {
		return 0
	}
	if stderr == nil {
		stderr = os.Stderr
	}
	var ce CLIFailError
	if errors.As(err, &ce) {
		if ce.Msg != "" {
			fmt.Fprintln(stderr, ce.Msg)
		}
		return 1
	}
	var ee EngineError
	if errors.As(err, &ee) {
		fmt.Fprintf(stderr, "tracker %s: %s\n", cmdName, ee.Err.Error())
		return 1
	}
	fmt.Fprintf(stderr, "tracker %s: %s\n", cmdName, err.Error())
	return 1
}

// RaiseSpec describes a c0458 raise-stop move where a final review raised tickets out of an active raft.
type RaiseSpec struct {
	Raft     string
	Raised   map[string]string
	Released []string
	Cohort   map[string]string
}

var (
	allowedStatusMoves = map[string]bool{
		"new>preparing":      true,
		"preparing>prepared": true,
		"preparing>new":      true,
		"preparing>blocked":  true,
		"prepared>active":    true,
		"prepared>preparing": true,
		"active>prepared":    true,
		"active>blocked":     true,
		"blocked>new":        true,
		"blocked>prepared":   true,
	}
	raiseLevelRank = map[string]int{
		"easy":   0,
		"normal": 1,
		"risky":  2,
	}
	frontLineKeyRe = regexp.MustCompile(`^([A-Za-z0-9_]+):`)
	frontLineKVRe  = regexp.MustCompile(`^([A-Za-z0-9_]+):[ ]*(.*?)[ ]*$`)
	issueIDTokenRe = regexp.MustCompile(`[fdc]\d{4}`)
	stopCountRe    = regexp.MustCompile(`^[0-9]+$`)
	stopTipHexRe   = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

func validStopRaftDelta(beforeKeys, afterKeys map[string]string) bool {
	if beforeKeys["stops"] == afterKeys["stops"] && beforeKeys["stopped_tip"] == afterKeys["stopped_tip"] {
		return false
	}
	rawPrev := strings.TrimSpace(beforeKeys["stops"])
	prev := 0
	if rawPrev != "" {
		if !stopCountRe.MatchString(rawPrev) {
			return false
		}
		n, err := strconv.Atoi(rawPrev)
		if err != nil || n < 0 {
			return false
		}
		prev = n
	}
	rawNext := strings.TrimSpace(afterKeys["stops"])
	if !stopCountRe.MatchString(rawNext) {
		return false
	}
	next, err := strconv.Atoi(rawNext)
	if err != nil || next != prev+1 {
		return false
	}
	nextTip := strings.TrimSpace(afterKeys["stopped_tip"])
	prevTip := strings.TrimSpace(beforeKeys["stopped_tip"])
	if !stopTipHexRe.MatchString(nextTip) || nextTip == prevTip {
		return false
	}
	return true
}

// Guarded asks z-nile/lib/fence.sh whether dir is protected by the repository guards (failing closed on any error).
func Guarded(ctx context.Context, dir string, env []string, stderr io.Writer, quiet bool) bool {
	if ctx == nil {
		ctx = context.Background()
	}
	runCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	workDir := dir
	if workDir == "" {
		workDir = "."
	}
	displayDir := workDir
	if abs, err := filepath.Abs(workDir); err == nil {
		displayDir = abs
	}

	if cli.EnvLookup(env, "ZN_FRONT_DOOR") == "1" {
		if _, err := os.Stat(filepath.Join(workDir, "z-nile", "lib", "fence.sh")); errors.Is(err, fs.ErrNotExist) {
			// a host's tracker holds no z-nile/lib (c0524: zn links no engine into it): fence.sh would answer from
			// PICKMAN_FENCE_REAL_GIT alone, which the front door never passes on, so any value of it is guarded
			if cli.EnvLookup(env, "PICKMAN_FENCE_REAL_GIT") == "" {
				return false
			}
			if !quiet && stderr != nil {
				fmt.Fprintf(stderr, "not publishing: %s is protected by the repository guards (a check run)\n", displayDir)
			}
			return true
		}
	}
	script := `[ -f z-nile/lib/fence.sh ] || { echo "z-nile/lib/fence.sh is missing" >&2; exit 3; }; source z-nile/lib/fence.sh && pickman_guarded "$PWD"`
	cmd := exec.CommandContext(runCtx, "bash", "-c", script)
	cmd.Dir = workDir
	if env != nil {
		cmd.Env = env
	}
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()

	answer := strings.TrimSpace(outBuf.String())
	if err == nil && answer == "unguarded" {
		return false
	}
	if !quiet && stderr != nil {
		if err == nil && answer == "guarded" {
			fmt.Fprintf(stderr, "not publishing: %s is protected by the repository guards (a check run)\n", displayDir)
		} else {
			codeStr := "none"
			if err == nil {
				codeStr = "0"
			} else {
				var exitErr *exec.ExitError
				if errors.As(err, &exitErr) {
					codeStr = strconv.Itoa(exitErr.ExitCode())
				}
			}
			why := strings.TrimSpace(errBuf.String())
			if why == "" && err != nil {
				var exitErr *exec.ExitError
				if !errors.As(err, &exitErr) {
					why = err.Error()
				}
			}
			if why != "" {
				fmt.Fprintf(stderr, "not publishing: cannot ask z-nile/lib/fence.sh whether a check runs in %s (exit %s: %s)\n", displayDir, codeStr, why)
			} else {
				fmt.Fprintf(stderr, "not publishing: cannot ask z-nile/lib/fence.sh whether a check runs in %s (exit %s)\n", displayDir, codeStr)
			}
		}
	}
	return true
}

// Publishing reports whether origin/main publishing is enabled in dir under env.
func Publishing(ctx context.Context, dir string, env []string, stderr io.Writer) bool {
	if !cli.HasOrigin(ctx, dir, env) {
		return false
	}
	if cli.EnvLookup(env, "PICKMAN_PUBLISH") == "0" {
		return false
	}
	return !Guarded(ctx, dir, env, stderr, false)
}

// RemoteWords redacts origin URLs and appends the non-terminal login hint in host front-door mode.
func RemoteWords(ctx context.Context, dir string, env []string, raw string) string {
	return publish.RemoteWords(ctx, dir, env, raw)
}

// PublishCommit runs publish.Commit with env threaded and pokes the live daemon whenever a commit was pushed.
func PublishCommit(ctx context.Context, env guardutil.Env, build publish.BuildFunc, message func() string, opts publish.Options) (publish.Result, error) {
	e := env.Normalized()
	if opts.Env == nil && e.Environ != nil {
		opts.Env = e.Environ
	}
	res, err := publish.Commit(ctx, e.RepoRoot, build, message, opts)
	if err == nil && res.SHA != "" {
		LivePoke(ctx, e, res.Subject, res.SHA)
	}
	return res, err
}

// GuardOptions builds fail-closed publish.GuardOptions populated with Wave B provenance, rework, and raise validators.
func GuardOptions(raise *RaiseSpec) publish.GuardOptions {
	opts := publish.GuardOptions{
		ValidateProvenance: func(_ string, id, existing string, hasExisting bool, content string, active bool) error {
			allowed := ProvenancePublishedEvents
			if active {
				allowed = []string{"unblocked"}
			}
			if reason := ProvenancePublishProblem(existing, hasExisting, content, id, allowed); reason != "" {
				return errors.New(reason)
			}
			return nil
		},
		ValidateRework: func(_ string, _ string, existing string, hasExisting bool, content string, _ bool) (string, error) {
			return SendbackAppendOnly(existing, hasExisting, content)
		},
		ValidateReworkDoc: func(_ string, _ string, _ string, existing, content string) error {
			if reason := SendbackDocGuard(existing, content); reason != "" {
				return errors.New(reason)
			}
			return nil
		},
	}
	if raise != nil {
		opts.ValidateMovedDoc = func(change publish.Change, old string, all []publish.Change, _ map[string]string, read func(string) (string, bool, error)) (bool, error) {
			if StateOfPath(change.From) != store.StateActive || StateOfPath(change.Path) != store.StateBacklog {
				return false, nil
			}
			id, _, _, ok := publish.ItemPath(change.From)
			if !ok {
				return false, nil
			}
			if !RaiseEdit(id, old, change.Content, raise) {
				return false, nil
			}
			// Verify whole-raise atomicity across all moved documents in this publish.
			judged := make(map[string]bool)
			for _, other := range all {
				if other.From == "" {
					continue
				}
				oid, orel, _, ook := publish.ItemPath(other.From)
				if !ook || orel != oid+".md" {
					continue
				}
				oold, hasOld, rerr := read(other.From)
				if rerr != nil || !hasOld {
					continue
				}
				if RaiseEdit(oid, oold, other.Content, raise) {
					judged[oid] = true
				}
			}
			if why := RaiseWhole(raise, judged); why != "" {
				return true, errors.New(why)
			}
			return true, nil
		}
	}
	return opts
}

type rawFrontParts struct {
	keys  map[string]string
	body  string
	lines []string
}

func parseRawFrontParts(text string) (*rawFrontParts, bool) {
	if !strings.HasPrefix(text, "---\n") {
		return nil, false
	}
	rest := text[len("---\n"):]
	idx := strings.Index(rest, "\n---\n")
	if idx < 0 {
		return nil, false
	}
	block := rest[:idx]
	body := rest[idx+len("\n---\n"):]
	lines := strings.Split(block, "\n")
	keys := make(map[string]string, len(lines))
	for _, line := range lines {
		m := frontLineKeyRe.FindStringSubmatch(line)
		if m != nil {
			k := m[1]
			if _, dup := keys[k]; dup {
				return nil, false
			}
			v := ""
			if kvm := frontLineKVRe.FindStringSubmatch(line); kvm != nil {
				v = strings.TrimRight(kvm[2], " \t")
			}
			keys[k] = v
		}
	}
	return &rawFrontParts{keys: keys, body: body, lines: lines}, true
}

// RaiseEdit reports whether transforming old into next for id satisfies c0458's raise-stop document rules.
func RaiseEdit(id, old, next string, raise *RaiseSpec) bool {
	if raise == nil || len(raise.Raised) == 0 {
		return false
	}
	before, okB := parseRawFrontParts(old)
	after, okA := parseRawFrontParts(next)
	if !okB || !okA || before.body != after.body {
		return false
	}
	if ClosedDoc(old) || ClosedDoc(next) {
		return false
	}
	level, isRaised := raise.Raised[id]
	isReleased := slices.Contains(raise.Released, id)
	cohortVal, hasCohort := raise.Cohort[id]
	var keys map[string]bool
	switch {
	case isRaised:
		keys = map[string]bool{"status": true, "risk": true, "design": true, "raft": true}
		if before.keys["cohort"] != "" {
			keys["cohort"] = true
		}
	case isReleased:
		keys = map[string]bool{"status": true, "raft": true}
		if hasCohort {
			keys["cohort"] = true
		}
	case id == raise.Raft:
		keys = map[string]bool{"status": true, "issues": true}
		if before.keys["stops"] != after.keys["stops"] || before.keys["stopped_tip"] != after.keys["stopped_tip"] {
			if !validStopRaftDelta(before.keys, after.keys) {
				return false
			}
			keys["stops"] = true
			keys["stopped_tip"] = true
		}
	default:
		return false
	}
	filterRest := func(lines []string) []string {
		kept := make([]string, 0, len(lines))
		for _, line := range lines {
			m := frontLineKeyRe.FindStringSubmatch(line)
			if m != nil && keys[m[1]] {
				continue
			}
			kept = append(kept, line)
		}
		return kept
	}
	bRest := filterRest(before.lines)
	aRest := filterRest(after.lines)
	if !slices.Equal(bRest, aRest) {
		return false
	}
	if isRaised {
		wasKey := before.keys["risk"]
		if wasKey == "" {
			wasKey = "normal"
		}
		was, okWas := raiseLevelRank[wasKey]
		now, okNow := raiseLevelRank[after.keys["risk"]]
		cohortOK := before.keys["cohort"] == "" || after.keys["cohort"] == ""
		return before.keys["raft"] == raise.Raft &&
			after.keys["raft"] == "" &&
			after.keys["design"] == "draft" &&
			after.keys["risk"] == level &&
			level != "easy" &&
			cohortOK &&
			okWas && okNow && now >= was
	}
	if isReleased {
		cohortOK := true
		if hasCohort {
			cohortOK = after.keys["cohort"] == cohortVal && after.keys["cohort"] == "salvage-"+strings.ToLower(raise.Raft)
		}
		return before.keys["raft"] == raise.Raft && after.keys["raft"] == "" && cohortOK
	}
	want := make([]string, 0, len(raise.Raised)+len(raise.Released))
	for ticket := range raise.Raised {
		want = append(want, ticket)
	}
	want = append(want, raise.Released...)
	sort.Strings(want)
	listed := issueIDTokenRe.FindAllString(before.keys["issues"], -1)
	sort.Strings(listed)
	return strings.Join(listed, ",") == strings.Join(want, ",") && after.keys["issues"] == "[]"
}

// RaiseWhole returns a refusal when a raise-stop publish moves only a subset of the raft and its raised/released members.
func RaiseWhole(raise *RaiseSpec, judged map[string]bool) string {
	if raise == nil {
		return ""
	}
	listed := make([]string, 0, 1+len(raise.Raised)+len(raise.Released))
	listed = append(listed, raise.Raft)
	for ticket := range raise.Raised {
		listed = append(listed, ticket)
	}
	listed = append(listed, raise.Released...)
	anyJudged := false
	allJudged := true
	for _, id := range listed {
		if judged[id] {
			anyJudged = true
		} else {
			allJudged = false
		}
	}
	if anyJudged && !allJudged {
		return fmt.Sprintf("raise: the raft %s and every raised and released member move together, each as a raise", raise.Raft)
	}
	return ""
}

// CanMoveStatus reports whether transitioning a tracker item from status from to status to is permitted.
func CanMoveStatus(from, to string) bool {
	return allowedStatusMoves[from+">"+to]
}

// CarriedByPR reports whether transitioning from -> to is carried on a pull request rather than published directly.
func CarriedByPR(from, to string) bool {
	return from == "preparing" && to == "prepared"
}

// CanClaimStatus reports whether an unstamped draft raft (or member via its raft) may be claimed with preparing.
func CanClaimStatus(from, to string, stored, viaRaft bool) bool {
	return from == "preparing" && to == "preparing" && !stored && viaRaft
}

// NextLegacyNumber returns the next multiple of 10 above the highest numeric ID in ids.
func NextLegacyNumber(ids []string) int {
	maxN := 0
	for _, id := range ids {
		if len(id) >= 2 {
			if n, err := strconv.Atoi(id[1:]); err == nil && n > maxN {
				maxN = n
			}
		}
	}
	return ((maxN / 10) + 1) * 10
}

// WithFront sets frontmatter key to value in text, matching front.withFront's refusal when text has no frontmatter.
func WithFront(text, key, value string) (string, error) {
	if !strings.HasPrefix(text, "---\n") {
		return "", CLIFail("a tracker document has no frontmatter")
	}
	rest := text[len("---\n"):]
	idx := strings.Index(rest, "\n---")
	if idx < 0 {
		return "", CLIFail("a tracker document has no frontmatter")
	}
	block := rest[:idx+1] // includes trailing \n
	tail := rest[idx+1:]  // starts with ---
	lines := strings.Split(block[:len(block)-1], "\n")
	prefix := key + ":"
	replaced := false
	for i, line := range lines {
		if strings.HasPrefix(line, prefix) {
			lines[i] = key + ": " + value
			replaced = true
			break
		}
	}
	if !replaced {
		lines = append(lines, key+": "+value)
	}
	return "---\n" + strings.Join(lines, "\n") + "\n" + tail, nil
}

// StateOfPath returns the tracker lifecycle state implied by a repo-relative item path.
func StateOfPath(p string) store.State {
	if strings.Contains(p, "/active/") {
		return store.StateActive
	}
	if strings.Contains(p, "/done/") {
		return store.StateDone
	}
	return store.StateBacklog
}

// DocPath locates the repo-relative path of id's own <id>.md document in paths, or "" when absent.
func DocPath(paths []string, id string) string {
	want := id + ".md"
	for _, p := range paths {
		pid, rel, _, ok := publish.ItemPath(p)
		if ok && pid == id && rel == want {
			return p
		}
	}
	return ""
}

// MoveOnOrigin publishes a whole-directory move of ids to state to on origin/main with check.sh paths rewritten.
func MoveOnOrigin(
	ctx context.Context,
	env guardutil.Env,
	ids []string,
	to store.State,
	statusVal string,
	message string,
	verify func(id, st string) string,
	whole func(paths []string, read func(string) (string, bool, error)) string,
	edits map[string]map[string]string,
	raise *RaiseSpec,
) (publish.Result, error) {
	var snapWhole func(snap publish.Snapshot) string
	if whole != nil {
		snapWhole = func(snap publish.Snapshot) string { return whole(snap.Paths, snap.Read) }
	}
	return MoveOnOriginGuarded(ctx, env, ids, to, statusVal, message, verify, snapWhole, edits, GuardOptions(raise))
}

// MoveOnOriginGuarded is MoveOnOrigin with the caller's own publish guard (a light claim's validator, say): the one
// implementation of an item move on origin/main that Wave B and Wave C share.
func MoveOnOriginGuarded(
	ctx context.Context,
	env guardutil.Env,
	ids []string,
	to store.State,
	statusVal string,
	message string,
	verify func(id, st string) string,
	whole func(snap publish.Snapshot) string,
	edits map[string]map[string]string,
	guard publish.GuardOptions,
) (publish.Result, error) {
	e := env.Normalized()
	pub := Publishing(ctx, e.RepoRoot, e.Environ, e.Stderr)
	if err := RefuseStale(ctx, e.RepoRoot, e.Environ, pub); err != nil {
		return publish.Result{}, err
	}
	build := func(snap publish.Snapshot) ([]publish.Change, error) {
		if whole != nil {
			if refusal := whole(snap); refusal != "" {
				return nil, errors.New(refusal)
			}
		}
		dirs := make(map[string]string, len(ids))
		sources := make(map[string]string, len(ids))
		for _, id := range ids {
			doc := DocPath(snap.Paths, id)
			if doc == "" {
				return nil, fmt.Errorf("%s is not on origin/main", id)
			}
			sources[id] = doc[:len(doc)-len(id)-4]
			_, _, root, _ := publish.ItemPath(doc)
			kind := store.KindIssue
			if store.IsRaftID(id) {
				kind = store.KindRaft
			}
			dirs[id] = store.DirFor(kind, to, id, root)
			if verify != nil {
				text, ok, err := snap.Read(doc)
				if err != nil || !ok {
					return nil, fmt.Errorf("cannot read %s on origin/main", doc)
				}
				st := cli.EffectiveStatus(cli.LenientFront(text), string(StateOfPath(doc)))
				if refusal := verify(id, st); refusal != "" {
					return nil, errors.New(refusal)
				}
			}
		}
		changes := make([]publish.Change, 0)
		for _, p := range snap.Paths {
			fid, rel, _, ok := publish.ItemPath(p)
			if !ok {
				continue
			}
			srcDir := p[:len(p)-len(rel)-1]
			if sources[fid] != srcDir {
				continue
			}
			text, exists, err := snap.Read(p)
			if err != nil || !exists {
				return nil, fmt.Errorf("cannot read %s on origin/main", p)
			}
			if rel == fid+".md" {
				text, err = WithFront(text, "status", statusVal)
				if err != nil {
					return nil, err
				}
				if itemEdits := edits[fid]; len(itemEdits) > 0 {
					for _, k := range guardutil.SortedKeys(itemEdits) {
						text, err = WithFront(text, k, itemEdits[k])
						if err != nil {
							return nil, err
						}
					}
				}
			} else if rel == "check.sh" {
				text = publish.RewriteCheckPaths(text, dirs)
			}
			changes = append(changes, publish.Change{
				Path:    dirs[fid] + "/" + rel,
				From:    p,
				Content: text,
			})
		}
		return changes, nil
	}
	return PublishCommit(ctx, e, build, func() string { return message }, publish.Options{
		Guard: guard,
		Env:   e.Environ,
	})
}
