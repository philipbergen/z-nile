// Package proofcache is `zn proof-cache <check-gate|record-gate|check-item|record-item|validate-done|parity-key>`, the
// command over the content-addressed proof receipts of internal/proofcache (c0613): the gate's and a check.sh's
// HIT/MISS lookups and their records, the done tree's static check and the parity key of a JSON input. It ports
// z-nile/proof-cache.luau: the same flags, lines, stderr and exit codes.
package proofcache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/guardutil"
	"znile/internal/gitx"
	pc "znile/internal/proofcache"
	"znile/internal/store"
	"znile/internal/workprofile"
)

const usage = "usage:\n" +
	"  zn proof-cache check-gate --projects <csv> [--base <ref>] [--defs <path>] [--go-checks <0|1>] [--app-page <0|1>]\n" +
	"  zn proof-cache record-gate --key <hex64> --head <sha40> --blast-sha <hex64>\n" +
	"  zn proof-cache check-item --script <repo-rel-check.sh>\n" +
	"  zn proof-cache record-item --key <hex64> --head <sha40> --blast-sha <hex64>\n" +
	"  zn proof-cache validate-done --json <path>\n" +
	"  zn proof-cache parity-key --json <path>"

var (
	hex64Re  = regexp.MustCompile(`^[0-9a-f]{64}$`)
	hex40Re  = regexp.MustCompile(`^[0-9a-f]{40}$`)
	itemIDRe = regexp.MustCompile(`/([fdcR][0-9]{4})/check\.sh$`)
)

// usageError is a refusal of the command line: exit 2 with the usage.
type usageError string

// Error is the refusal's message.
func (u usageError) Error() string { return string(u) }

// exitError ends the command with code after its message, if any, went to stderr.
type exitError struct {
	code int
	msg  string
}

// Error is the message printed before the exit, possibly empty.
func (x exitError) Error() string { return x.msg }

// cmdEnv is one run's streams, root and environment (the process's when the caller passed none).
type cmdEnv struct {
	guardutil.Env
	environ []string
}

// Run is the command: usage problems exit 2 as `proof-cache: <msg>` with the usage, a check.sh the lint refuses exits
// 3, a failed check or key exits 1, and every cache that cannot answer is a SKIP (or DIRTY) with exit 0.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	e := cmdEnv{Env: env.Normalized(), environ: env.Environ}
	if e.environ == nil {
		e.environ = os.Environ()
	}
	if len(args) > 0 && args[0] == "--" {
		args = args[1:]
	}
	var err error
	if len(args) == 0 {
		err = usageError("missing subcommand")
	} else {
		switch sub, rest := args[0], args[1:]; sub {
		case "check-gate":
			err = checkGate(ctx, e, rest)
		case "record-gate", "record-item":
			err = record(ctx, e, sub, rest)
		case "check-item":
			err = checkItem(ctx, e, rest)
		case "validate-done":
			err = validateDone(ctx, e, rest)
		case "parity-key":
			err = parityKey(e, rest)
		default:
			err = usageError("unknown subcommand " + sub)
		}
	}
	var ue usageError
	var xe exitError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &ue):
		fmt.Fprintf(e.Stderr, "proof-cache: %s\n%s\n", ue, usage)
		return 2
	case errors.As(err, &xe):
		if xe.msg != "" {
			fmt.Fprintln(e.Stderr, xe.msg)
		}
		return xe.code
	}
	fmt.Fprintf(e.Stderr, "proof-cache: %v\n", err)
	return 1
}

// parseFlags reads `--name value` pairs of the names allowed, in any order, the last of a repeated name winning.
func parseFlags(args []string, allowed ...string) (map[string]string, error) {
	out := map[string]string{}
	for i := 0; i < len(args); i += 2 {
		a := args[i]
		known := false
		for _, n := range allowed {
			known = known || a == n
		}
		if !known {
			return nil, usageError("unknown flag " + a)
		}
		if i+1 >= len(args) {
			return nil, usageError("missing value for " + a)
		}
		out[a] = args[i+1]
	}
	return out, nil
}

// cachingAllowed is false inside a spec run's promoted gate unless ZN_PROOF_CACHE_DIR names a store of its own.
func cachingAllowed(e cmdEnv) bool {
	return deliveryutil.DoneGate(e.environ) != "promoted" || cli.EnvLookup(e.environ, "ZN_PROOF_CACHE_DIR") != ""
}

// currentHead is HEAD's 40-hex commit in root, or "".
func currentHead(ctx context.Context, e cmdEnv) string {
	out, _, code, err := cli.GitRun(ctx, e.RepoRoot, e.environ, "rev-parse", "--verify", "-q", "HEAD")
	if err != nil || code != 0 {
		return ""
	}
	if sha := strings.TrimSpace(out); hex40Re.MatchString(sha) {
		return sha
	}
	return ""
}

// boolFlag reads a --go-checks/--app-page value: 1 or true, 0 or false.
func boolFlag(name, val string) (*bool, error) {
	var b bool
	switch val {
	case "1", "true":
		b = true
	case "0", "false":
		b = false
	default:
		return nil, usageError(name + " must be 0 or 1")
	}
	return &b, nil
}

// cacheGate is what a check prints before any key is made: SKIP when caching is off here, DIRTY on a dirty tree,
// SKIP without HEAD; "" with the store and HEAD when the check goes on.
func cacheGate(ctx context.Context, e cmdEnv) (verdict, dir, head string) {
	dir = pc.ProofDir(e.environ)
	if dir == "" || !cachingAllowed(e) {
		return "SKIP", "", ""
	}
	if !pc.IsCleanTree(ctx, e.RepoRoot, e.environ) {
		return "DIRTY", "", ""
	}
	if head = currentHead(ctx, e); head == "" {
		return "SKIP", "", ""
	}
	return "", dir, head
}

func checkGate(ctx context.Context, e cmdEnv, args []string) error {
	var opts pc.GateInputOpts
	flags := map[string]string{}
	// each flag is checked as it comes, so `--go-checks 2` is refused before a missing --projects (as the Luau's)
	for i := 0; i < len(args); i += 2 {
		f, err := parseFlags(args[i:min(i+2, len(args))], "--projects", "--base", "--defs", "--go-checks", "--app-page")
		if err != nil {
			return err
		}
		name, val := args[i], f[args[i]]
		flags[name] = val
		switch name {
		case "--go-checks":
			opts.GoChecks, err = boolFlag(name, val)
		case "--app-page":
			opts.AppPageWanted, err = boolFlag(name, val)
		}
		if err != nil {
			return err
		}
	}
	csv := flags["--projects"]
	if csv == "" {
		return usageError("check-gate requires --projects <csv>")
	}
	picked := []string{}
	for _, tok := range strings.Split(csv, ",") {
		if clean := strings.TrimSpace(tok); clean != "" {
			picked = append(picked, clean)
		}
	}
	if len(picked) == 0 {
		return usageError("check-gate --projects is empty")
	}
	verdict, dir, head := cacheGate(ctx, e)
	if verdict != "" {
		fmt.Fprintln(e.Stdout, verdict)
		return nil
	}
	in, why := pc.ComputeGateInputWhy(ctx, e.RepoRoot, e.environ, picked, flags["--base"], flags["--defs"], opts)
	if why != "" {
		// the reason goes to stderr: check.sh reads only the first line of stdout
		fmt.Fprintf(e.Stderr, "proof-cache: no gate key (%s): the gate runs uncached\n", why)
		fmt.Fprintln(e.Stdout, "SKIP")
		return nil
	}
	key, ok := pc.GateKey(in)
	if !ok {
		fmt.Fprintln(e.Stdout, "SKIP")
		return nil
	}
	printVerdict(e, dir, key, pc.KindGateAffected, head, in.BlastDigest)
	return nil
}

func printVerdict(e cmdEnv, dir, key string, kind pc.Kind, head, blast string) {
	word := "MISS"
	if _, hit := pc.ReadReceipt(dir, key, kind); hit {
		word = "HIT"
	}
	fmt.Fprintf(e.Stdout, "%s %s %s %s\n", word, key, head, blast)
}

func record(ctx context.Context, e cmdEnv, sub string, args []string) error {
	flags, err := parseFlags(args, "--key", "--head", "--blast-sha")
	if err != nil {
		return err
	}
	key, head, blast := flags["--key"], flags["--head"], flags["--blast-sha"]
	if !hex64Re.MatchString(key) || !hex40Re.MatchString(head) || !hex64Re.MatchString(blast) {
		return usageError(sub + " requires --key <hex64> --head <sha40> --blast-sha <hex64>")
	}
	dir := pc.ProofDir(e.environ)
	if dir == "" || !cachingAllowed(e) || !pc.IsCleanTree(ctx, e.RepoRoot, e.environ) || currentHead(ctx, e) != head {
		return nil
	}
	kind := pc.KindItemCheck
	if sub == "record-gate" {
		prof, perr := workprofile.FromEnv(ctx, e.RepoRoot, e.environ)
		if perr != nil {
			return perr
		}
		if prof != nil && prof.Gate.Done == "static" {
			return nil
		}
		kind = pc.KindGateAffected
	}
	// a receipt that cannot be stored is only a later miss: the Luau form ignored it too
	_ = pc.WriteReceipt(dir, pc.Receipt{Version: pc.Version, Key: key, Kind: kind, OK: true, Head: head, BlastSHA: blast})
	return nil
}

func checkItem(ctx context.Context, e cmdEnv, args []string) error {
	flags, err := parseFlags(args, "--script")
	if err != nil {
		return err
	}
	script := flags["--script"]
	if script == "" {
		return usageError("check-item requires --script <repo-rel-check.sh>")
	}
	m := itemIDRe.FindStringSubmatch(script)
	if m == nil {
		fmt.Fprintln(e.Stdout, "SKIP")
		return nil
	}
	tracker, err := store.OpenTracker(e.RepoRoot)
	if err != nil {
		return err
	}
	item, err := tracker.Find(m[1])
	if err != nil {
		return err
	}
	if item == nil {
		fmt.Fprintln(e.Stdout, "SKIP")
		return nil
	}
	var members []store.Item
	var lintMembers []deliveryutil.CheckLintTarget
	if item.Kind == store.KindRaft {
		if members, err = tracker.Members(item.ID); err != nil {
			return err
		}
		lintMembers = []deliveryutil.CheckLintTarget{}
		for _, mm := range members {
			lintMembers = append(lintMembers, deliveryutil.CheckLintTarget{Dir: mm.Dir, ID: mm.ID, Kind: mm.Kind, State: mm.State})
		}
	}
	problems, err := deliveryutil.LintCheckItem(e.RepoRoot, deliveryutil.CheckLintTarget{Dir: item.Dir, ID: item.ID, Kind: item.Kind, State: item.State}, lintMembers)
	if err != nil {
		return err
	}
	if len(problems) > 0 {
		for _, p := range problems {
			fmt.Fprintf(e.Stderr, "check.sh lint: %s\n", p)
		}
		// exit 3 is the lint's own refusal; ac.sh reads any other failure of this command as a miss (R0310 final-review-001 F9)
		return exitError{code: 3}
	}
	verdict, dir, head := cacheGate(ctx, e)
	if verdict != "" {
		fmt.Fprintln(e.Stdout, verdict)
		return nil
	}
	var memberDirs, memberIDs []string
	if item.Kind == store.KindRaft {
		memberDirs, memberIDs = []string{}, []string{}
		for _, mm := range members {
			memberDirs = append(memberDirs, mm.Dir)
			memberIDs = append(memberIDs, mm.ID)
		}
	}
	in, ok := pc.ComputeItemInput(ctx, e.RepoRoot, e.environ, item.ID, string(item.Kind), item.Dir, memberDirs, memberIDs)
	if !ok {
		fmt.Fprintln(e.Stdout, "SKIP")
		return nil
	}
	key, ok := pc.ItemCheckKey(in)
	if !ok {
		fmt.Fprintln(e.Stdout, "SKIP")
		return nil
	}
	printVerdict(e, dir, key, pc.KindItemCheck, head, in.BlastDigest)
	return nil
}

// readJSONArg reads --json's file as JSON: a usage error when it is not an existing file or not an object or array
// (the Luau form took any table).
func readJSONArg(sub string, args []string) (any, []byte, error) {
	flags, err := parseFlags(args, "--json")
	if err != nil {
		return nil, nil, err
	}
	path := flags["--json"]
	st, statErr := os.Stat(path)
	if path == "" || statErr != nil || !st.Mode().IsRegular() {
		return nil, nil, usageError(sub + " requires existing --json <path>")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	var doc any
	if json.Unmarshal(raw, &doc) != nil {
		return nil, nil, usageError(sub + " --json is not valid JSON object")
	}
	switch doc.(type) {
	case map[string]any, []any:
		return doc, raw, nil
	}
	return nil, nil, usageError(sub + " --json is not valid JSON object")
}

func validateDone(ctx context.Context, e cmdEnv, args []string) error {
	_, raw, err := readJSONArg("validate-done", args)
	if err != nil {
		return err
	}
	in := pc.DoneValidateInput{CheckResults: true}
	if err := json.Unmarshal(raw, &in); err != nil {
		return fmt.Errorf("validate-done --json: %w", err)
	}
	ok, said := deliveryutil.ValidateDoneTree(ctx, e.RepoRoot, e.environ, in, pc.RunLune)
	if said != "" {
		fmt.Fprintln(e.Stderr, said)
	}
	if !ok {
		return exitError{code: 1}
	}
	return nil
}

// luaString is how Luau's tostring shows a decoded JSON value in a refusal.
func luaString(v any) string {
	switch x := v.(type) {
	case nil:
		return "nil"
	case string:
		return x
	case bool:
		return strconv.FormatBool(x)
	case float64:
		return strconv.FormatFloat(x, 'g', -1, 64)
	}
	return "table"
}

func parityKey(e cmdEnv, args []string) error {
	doc, raw, err := readJSONArg("parity-key", args)
	if err != nil {
		return err
	}
	var kind any
	if obj, isObj := doc.(map[string]any); isObj {
		kind = obj["kind"]
	}
	var key string
	ok := false
	decode := func(dst any) bool { return json.Unmarshal(raw, dst) == nil }
	switch kind {
	case string(pc.KindGateAffected):
		var in pc.GateKeyInput
		if decode(&in) {
			key, ok = pc.GateKey(in)
		}
	case string(pc.KindItemCheck):
		var in pc.ItemCheckKeyInput
		if decode(&in) {
			key, ok = pc.ItemCheckKey(in)
		}
	case string(pc.KindFinish):
		var in pc.FinishKeyInput
		if decode(&in) {
			key, ok = pc.FinishKey(in)
		}
	case string(pc.KindPromoteCheck):
		var in pc.PromoteCheckKeyInput
		if decode(&in) {
			key, ok = pc.PromoteCheckKey(in)
		}
	default:
		return usageError("parity-key: unknown kind " + luaString(kind))
	}
	if !ok {
		return exitError{code: 1, msg: "proof-cache: parity-key failed to compute key"}
	}
	fmt.Fprintln(e.Stdout, key)
	return nil
}
