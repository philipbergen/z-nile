// Package proofcache implements content-addressed blast-radius tree-SHA proof receipts (c0613).
package proofcache

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"syscall"

	"znile/internal/goaffected"
	"znile/internal/host"
	"znile/internal/projects"
	"znile/internal/watchmap"
)

// Version is the canonical proof-receipt schema version.
const Version = 1

// MaxReceiptBytes caps proof-receipt file size at 256 KiB.
const MaxReceiptBytes = 262144

// Kind names one of the four whole-outcome proof receipt kinds.
type Kind string

// Supported proof receipt kinds.
const (
	KindGateAffected Kind = "gate-affected"
	KindItemCheck    Kind = "item-check"
	KindFinish       Kind = "finish"
	KindPromoteCheck Kind = "promote-check"
)

// ToolPins holds the normalized OS, compiler/tool versions, rokit.toml digest, and Roblox defs digest.
type ToolPins struct {
	OS             string `json:"os"`
	Lune           string `json:"lune"`
	Stylua         string `json:"stylua"`
	Selene         string `json:"selene"`
	LuauLSP        string `json:"luauLsp"`
	Rojo           string `json:"rojo"`
	GoVersion      string `json:"goVersion"`
	NodeVersion    string `json:"nodeVersion"`
	RokitSHA       string `json:"rokitSha"`
	GlobalTypesSHA string `json:"globalTypesSha"`
}

// GateState holds origin/main:z-nile/settings.toml [gate] switches plus runtime override env vars.
type GateState struct {
	LuauSpecs       string            `json:"luauSpecs"`
	GoTestCache     string            `json:"goTestCache"`
	Mutants         string            `json:"mutants"`
	LessonsHarvest  string            `json:"lessonsHarvest"`
	PreCodeApproval string            `json:"preCodeApproval"`
	EnvOverrides    map[string]string `json:"envOverrides"`
}

// GateKeyInput holds all canonical inputs hashed into a gate-affected receipt key.
type GateKeyInput struct {
	PickedProjects  []string  `json:"pickedProjects"`
	BlastDigest     string    `json:"blastDigest"`
	TrackerLuauSHA  string    `json:"trackerLuauSha"`
	LuauScopeSHA    string    `json:"luauScopeSha"`
	BaseEngineSHA   string    `json:"baseEngineSha"`
	ToolPins        ToolPins  `json:"toolPins"`
	GateState       GateState `json:"gateState"`
	SelectedSpecs   []string  `json:"selectedSpecs"`
	GoChecks        bool      `json:"goChecks"`
	AppPageWanted   bool      `json:"appPageWanted"`
	AppVisualWanted bool      `json:"appVisualWanted,omitempty"`
	// GoInputs is the changed paths the Go stages' selection reads (cmd/goaffected: under z-nile/go or a watched row);
	// with the tree in BlastDigest they decide which packages ran. Keyed only when GoChecks is set and it is not empty,
	// so an input without it keeps its key.
	GoInputs []string `json:"goInputs,omitempty"`
}

// ItemCheckKeyInput holds all canonical inputs hashed into an item-check receipt key.
type ItemCheckKeyInput struct {
	ItemID         string    `json:"itemId"`
	ItemKind       string    `json:"itemKind"`
	BlastDigest    string    `json:"blastDigest"`
	TrackerLuauSHA string    `json:"trackerLuauSha"`
	ItemBlobsSHA   string    `json:"itemBlobsSha"`
	MemberIDs      []string  `json:"memberIds"`
	ToolPins       ToolPins  `json:"toolPins"`
	GateState      GateState `json:"gateState"`
	SelectedSpecs  []string  `json:"selectedSpecs"`
}

// FinishKeyInput holds all canonical inputs hashed into a finish receipt key.
type FinishKeyInput struct {
	IssueID        string    `json:"issueId"`
	BaseSHA        string    `json:"baseSha"`
	BlastDigest    string    `json:"blastDigest"`
	TrackerLuauSHA string    `json:"trackerLuauSha"`
	ItemBlobsSHA   string    `json:"itemBlobsSha"`
	ToolPins       ToolPins  `json:"toolPins"`
	GateState      GateState `json:"gateState"`
	SelectedSpecs  []string  `json:"selectedSpecs"`
}

// PromoteCheckKeyInput holds all canonical inputs hashed into a promote-check receipt key.
type PromoteCheckKeyInput struct {
	ItemID         string    `json:"itemId"`
	ItemKind       string    `json:"itemKind"`
	BlastDigest    string    `json:"blastDigest"`
	TrackerLuauSHA string    `json:"trackerLuauSha"`
	ItemBlobsSHA   string    `json:"itemBlobsSha"`
	MemberIDs      []string  `json:"memberIds"`
	ToolPins       ToolPins  `json:"toolPins"`
	GateState      GateState `json:"gateState"`
}

// Receipt is the serialized JSON proof receipt stored under ~/.cache/zn/proofs/<key>.json.
type Receipt struct {
	Version     int    `json:"version"`
	Key         string `json:"key"`
	Kind        Kind   `json:"kind"`
	OK          bool   `json:"ok"`
	Head        string `json:"head"`
	BlastSHA    string `json:"blastSha"`
	ResultsText string `json:"resultsText,omitempty"`
}

var (
	hex64Re      = regexp.MustCompile(`^[0-9a-f]{64}$`)
	hex40Re      = regexp.MustCompile(`^[0-9a-f]{40}$`)
	lsTreeLineRe = regexp.MustCompile(`^(\d+) (\S+) ([0-9a-fA-F]+)\t(.+)$`)

	overrideKeys = []string{
		"ZN_GO_TEST_CACHE",
		"ZN_LESSONS_HARVEST",
		"ZN_LUAU_SPECS",
		"ZN_MUTANTS",
		"ZN_PRE_CODE_APPROVAL",
	}
	preflightSpecPaths = []string{
		"z-nile:tests/acceptance/c0193/tree.spec.luau",
	}
	engineGuardSpecs = []string{}
	appNodeFiles     = []string{
		"z-nile/tests/tooling/app-surfaces.node.js",
		"z-nile/tests/tooling/app-live.node.js",
		"z-nile/tests/tooling/app-links.node.js",
		"z-nile/tests/tooling/app-md.node.js",
		"z-nile/tests/acceptance/f0483/setup-ui.node.js",
	}
	appTouchPaths = []string{
		"z-nile/app",
		"z-nile/tests/tooling/app-page-harness.js",
		"z-nile/tests/tooling/app-surfaces.node.js",
		"z-nile/tests/tooling/app-live.node.js",
		"z-nile/tests/tooling/app-links.node.js",
		"z-nile/tests/tooling/app-md.node.js",
		"z-nile/tests/acceptance/f0483/setup-ui.node.js",
	}
	regularModes = map[string]bool{"100644": true, "100755": true}
)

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

func gitRun(ctx context.Context, dir string, environ []string, args ...string) (string, string, int, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	if environ != nil {
		cmd.Env = environ
	}
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
			err = nil
		} else {
			code = 1
		}
	}
	return out.String(), errBuf.String(), code, err
}

// IsDisabled reports whether ZN_PROOF_CACHE explicitly disables proof caching.
func IsDisabled(envValue string) bool {
	return envValue == "off"
}

// ProofDir resolves the local proof receipt directory from environ, returning "" when disabled or isolated.
func ProofDir(environ []string) string {
	if IsDisabled(envLookup(environ, "ZN_PROOF_CACHE")) {
		return ""
	}
	// an explicit dir of only blanks or slashes names none: the cache is off, never the fallback (as the Luau proofDir)
	if explicit := envLookup(environ, "ZN_PROOF_CACHE_DIR"); explicit != "" {
		return strings.TrimRight(strings.TrimSpace(explicit), "/")
	}
	if envLookup(environ, "PICKMAN_TEST_JAIL") != "" {
		return ""
	}
	if xdg := strings.TrimRight(strings.TrimSpace(envLookup(environ, "XDG_CACHE_HOME")), "/"); xdg != "" {
		return xdg + "/zn/proofs"
	}
	if home := strings.TrimRight(strings.TrimSpace(envLookup(environ, "HOME")), "/"); home != "" {
		return home + "/.cache/zn/proofs"
	}
	return ""
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func sortedUnique(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}

func toolPinsValid(tp ToolPins) bool {
	if tp.OS == "" || tp.Lune == "" || tp.Stylua == "" || tp.Selene == "" || tp.LuauLSP == "" || tp.Rojo == "" {
		return false
	}
	if tp.RokitSHA != "" && !hex64Re.MatchString(tp.RokitSHA) {
		return false
	}
	if tp.GlobalTypesSHA != "" && !hex64Re.MatchString(tp.GlobalTypesSHA) {
		return false
	}
	return true
}

func gateStateValid(gs GateState) bool {
	return gs.LuauSpecs != "" && gs.GoTestCache != "" && gs.Mutants != "" && gs.LessonsHarvest != "" && gs.PreCodeApproval != ""
}

func appendToolPins(parts *[]string, tp ToolPins) {
	*parts = append(*parts,
		"os="+tp.OS,
		"lune="+tp.Lune,
		"stylua="+tp.Stylua,
		"selene="+tp.Selene,
		"luauLsp="+tp.LuauLSP,
		"rojo="+tp.Rojo,
		"goVersion="+tp.GoVersion,
		"nodeVersion="+tp.NodeVersion,
		"rokitSha="+tp.RokitSHA,
		"globalTypesSha="+tp.GlobalTypesSHA,
	)
}

func appendGateState(parts *[]string, gs GateState) {
	*parts = append(*parts,
		"luauSpecs="+gs.LuauSpecs,
		"goTestCache="+gs.GoTestCache,
		"mutants="+gs.Mutants,
		"lessonsHarvest="+gs.LessonsHarvest,
		"preCodeApproval="+gs.PreCodeApproval,
	)
	for _, k := range overrideKeys {
		val := ""
		if gs.EnvOverrides != nil {
			val = gs.EnvOverrides[k]
		}
		*parts = append(*parts, "env."+k+"="+val)
	}
}

func boolStr(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

// GateKey derives the canonical 64-hex SHA-256 key for a gate-affected proof receipt.
func GateKey(input GateKeyInput) (string, bool) {
	if len(input.PickedProjects) == 0 ||
		!hex64Re.MatchString(input.BlastDigest) ||
		!hex64Re.MatchString(input.TrackerLuauSHA) ||
		!hex64Re.MatchString(input.LuauScopeSHA) ||
		(input.BaseEngineSHA != "" && !hex64Re.MatchString(input.BaseEngineSHA)) ||
		!toolPinsValid(input.ToolPins) ||
		!gateStateValid(input.GateState) {
		return "", false
	}
	picked := sortedUnique(input.PickedProjects)
	if len(picked) == 0 {
		return "", false
	}
	specs := sortedUnique(input.SelectedSpecs)
	parts := []string{
		fmt.Sprintf("zn-proof-v%d", Version),
		"kind=gate-affected",
		fmt.Sprintf("pickedCount=%d", len(picked)),
	}
	for _, p := range picked {
		parts = append(parts, "picked="+p)
	}
	parts = append(parts,
		"blastDigest="+input.BlastDigest,
		"trackerLuauSha="+input.TrackerLuauSHA,
		"luauScopeSha="+input.LuauScopeSHA,
		"baseEngineSha="+input.BaseEngineSHA,
		"goChecks="+boolStr(input.GoChecks),
		"appPageWanted="+boolStr(input.AppPageWanted),
	)
	if input.AppVisualWanted {
		parts = append(parts, "appVisualWanted=1")
	}
	appendToolPins(&parts, input.ToolPins)
	appendGateState(&parts, input.GateState)
	parts = append(parts, fmt.Sprintf("specCount=%d", len(specs)))
	for _, s := range specs {
		parts = append(parts, "spec="+s)
	}
	if goIn := sortedUnique(input.GoInputs); input.GoChecks && len(goIn) > 0 {
		parts = append(parts, fmt.Sprintf("goInputCount=%d", len(goIn)))
		for _, p := range goIn {
			parts = append(parts, "goInput="+p)
		}
	}
	return sha256Hex(strings.Join(parts, "\n")), true
}

// goSelection says whether the gate's Go stages run for a change and which changed paths decide what they test. zGo is
// whether z-nile and its module z-nile/go are in the run; override is the caller's word on the Go stages (check-gate's
// --go-checks), nil to derive it: they run when a changed path is one cmd/goaffected reads (goSelectionInputs).
func goSelection(zGo bool, changed []string, override *bool) (checks bool, inputs []string) {
	if zGo {
		inputs = goSelectionInputs(changed)
	}
	checks = len(inputs) > 0
	if override != nil {
		checks = *override
	}
	if !checks {
		inputs = nil
	}
	return checks, inputs
}

// goSelectionInputs is the changed paths cmd/goaffected's selection reads, sorted: those under z-nile/go and those
// equal to or under a goaffected.WatchedScripts row. Any other path selects no package (its rule 9).
func goSelectionInputs(changed []string) []string {
	var out []string
	for _, p := range changed {
		if p == "z-nile/go" || strings.HasPrefix(p, "z-nile/go/") {
			out = append(out, p)
			continue
		}
		for _, ws := range goaffected.WatchedScripts() {
			if p == ws.Prefix || strings.HasPrefix(p, ws.Prefix+"/") {
				out = append(out, p)
				break
			}
		}
	}
	return sortedUnique(out)
}

// ItemCheckKey derives the canonical 64-hex SHA-256 key for an item-check proof receipt.
func ItemCheckKey(input ItemCheckKeyInput) (string, bool) {
	if input.ItemID == "" ||
		(input.ItemKind != "issue" && input.ItemKind != "raft") ||
		!hex64Re.MatchString(input.BlastDigest) ||
		!hex64Re.MatchString(input.TrackerLuauSHA) ||
		!hex64Re.MatchString(input.ItemBlobsSHA) ||
		!toolPinsValid(input.ToolPins) ||
		!gateStateValid(input.GateState) {
		return "", false
	}
	members := sortedUnique(input.MemberIDs)
	specs := sortedUnique(input.SelectedSpecs)
	parts := []string{
		fmt.Sprintf("zn-proof-v%d", Version),
		"kind=item-check",
		"itemId=" + input.ItemID,
		"itemKind=" + input.ItemKind,
		"blastDigest=" + input.BlastDigest,
		"trackerLuauSha=" + input.TrackerLuauSHA,
		"itemBlobsSha=" + input.ItemBlobsSHA,
		fmt.Sprintf("memberCount=%d", len(members)),
	}
	for _, m := range members {
		parts = append(parts, "member="+m)
	}
	appendToolPins(&parts, input.ToolPins)
	appendGateState(&parts, input.GateState)
	parts = append(parts, fmt.Sprintf("specCount=%d", len(specs)))
	for _, s := range specs {
		parts = append(parts, "spec="+s)
	}
	return sha256Hex(strings.Join(parts, "\n")), true
}

// FinishKey derives the canonical 64-hex SHA-256 key for a finish proof receipt.
func FinishKey(input FinishKeyInput) (string, bool) {
	if input.IssueID == "" ||
		!hex40Re.MatchString(input.BaseSHA) ||
		!hex64Re.MatchString(input.BlastDigest) ||
		!hex64Re.MatchString(input.TrackerLuauSHA) ||
		!hex64Re.MatchString(input.ItemBlobsSHA) ||
		!toolPinsValid(input.ToolPins) ||
		!gateStateValid(input.GateState) {
		return "", false
	}
	specs := sortedUnique(input.SelectedSpecs)
	parts := []string{
		fmt.Sprintf("zn-proof-v%d", Version),
		"kind=finish",
		"issueId=" + input.IssueID,
		"baseSha=" + input.BaseSHA,
		"blastDigest=" + input.BlastDigest,
		"trackerLuauSha=" + input.TrackerLuauSHA,
		"itemBlobsSha=" + input.ItemBlobsSHA,
	}
	appendToolPins(&parts, input.ToolPins)
	appendGateState(&parts, input.GateState)
	parts = append(parts, fmt.Sprintf("specCount=%d", len(specs)))
	for _, s := range specs {
		parts = append(parts, "spec="+s)
	}
	return sha256Hex(strings.Join(parts, "\n")), true
}

// PromoteCheckKey derives the canonical 64-hex SHA-256 key for a promote-check proof receipt.
func PromoteCheckKey(input PromoteCheckKeyInput) (string, bool) {
	if input.ItemID == "" ||
		(input.ItemKind != "issue" && input.ItemKind != "raft") ||
		!hex64Re.MatchString(input.BlastDigest) ||
		!hex64Re.MatchString(input.TrackerLuauSHA) ||
		!hex64Re.MatchString(input.ItemBlobsSHA) ||
		!toolPinsValid(input.ToolPins) ||
		!gateStateValid(input.GateState) {
		return "", false
	}
	members := sortedUnique(input.MemberIDs)
	parts := []string{
		fmt.Sprintf("zn-proof-v%d", Version),
		"kind=promote-check",
		"itemId=" + input.ItemID,
		"itemKind=" + input.ItemKind,
		"blastDigest=" + input.BlastDigest,
		"trackerLuauSha=" + input.TrackerLuauSHA,
		"itemBlobsSha=" + input.ItemBlobsSHA,
		fmt.Sprintf("memberCount=%d", len(members)),
	}
	for _, m := range members {
		parts = append(parts, "member="+m)
	}
	appendToolPins(&parts, input.ToolPins)
	appendGateState(&parts, input.GateState)
	return sha256Hex(strings.Join(parts, "\n")), true
}

// ParseResults validates and parses a results.txt file according to trace.parseResults grammar.
func ParseResults(text string) (map[string]map[string]bool, error) {
	out := make(map[string]map[string]bool)
	cur := ""
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for i, line := range lines {
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "\t") {
			if cur == "" {
				return nil, fmt.Errorf("line %d: case line without a preceding spec path", i+1)
			}
			caseName := line[1:]
			if caseName == "" {
				return nil, fmt.Errorf("line %d: empty case name", i+1)
			}
			out[cur][caseName] = true
		} else {
			specPath := strings.TrimSpace(line)
			if specPath == "" {
				continue
			}
			cur = specPath
			if out[specPath] == nil {
				out[specPath] = make(map[string]bool)
			}
		}
	}
	return out, nil
}

// ValidateReceipt decodes and validates a JSON proof receipt against expectedKey and expectedKind.
func ValidateReceipt(raw []byte, expectedKey string, expectedKind Kind) (Receipt, bool) {
	if !hex64Re.MatchString(expectedKey) || len(raw) == 0 || len(raw) > MaxReceiptBytes {
		return Receipt{}, false
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		return Receipt{}, false
	}
	var rec Receipt
	if err := json.Unmarshal(raw, &rec); err != nil {
		return Receipt{}, false
	}
	if rec.Version != Version ||
		rec.Key != expectedKey ||
		rec.Kind != expectedKind ||
		!rec.OK ||
		!hex40Re.MatchString(rec.Head) ||
		!hex64Re.MatchString(rec.BlastSHA) {
		return Receipt{}, false
	}
	if expectedKind == KindFinish {
		rawRes, exists := obj["resultsText"]
		if !exists {
			return Receipt{}, false
		}
		resStr, isStr := rawRes.(string)
		if !isStr {
			return Receipt{}, false
		}
		if _, err := ParseResults(resStr); err != nil {
			return Receipt{}, false
		}
		rec.ResultsText = resStr
	}
	return rec, true
}

func isRealDirNoFollow(path string) bool {
	st, err := os.Lstat(path)
	if err != nil {
		return false
	}
	return st.Mode()&os.ModeSymlink == 0 && st.IsDir()
}

// DirSafe verifies via lstat that dir and its checked ancestor directories are real directories (never symlinks).
func DirSafe(dir, stopAt string) bool {
	dir = strings.TrimRight(dir, "/")
	if dir == "" {
		return false
	}
	if stopAt != "" {
		stopAt = strings.TrimRight(stopAt, "/")
		if dir != stopAt && !strings.HasPrefix(dir, stopAt+"/") {
			return false
		}
		if !isRealDirNoFollow(stopAt) {
			return false
		}
		if dir == stopAt {
			return true
		}
		cur := stopAt
		for _, seg := range strings.Split(dir[len(stopAt)+1:], "/") {
			if seg == "" {
				continue
			}
			cur += "/" + seg
			if !isRealDirNoFollow(cur) {
				return false
			}
		}
		return true
	}
	check := []string{dir}
	p1 := filepath.Dir(dir)
	if p1 != "" && p1 != "/" && p1 != "." && p1 != "/tmp" && p1 != "/var" {
		check = append([]string{p1}, check...)
		p2 := filepath.Dir(p1)
		if p2 != "" && p2 != "/" && p2 != "." && p2 != "/tmp" && p2 != "/var" {
			check = append([]string{p2}, check...)
		}
	}
	for _, d := range check {
		if !isRealDirNoFollow(d) {
			return false
		}
	}
	return true
}

// ReadReceipt strictly reads and validates <dir>/<key>.json without following symlinks or creating directories.
func ReadReceipt(dir, key string, kind Kind) (Receipt, bool) {
	if dir == "" || !hex64Re.MatchString(key) || !DirSafe(dir, "") {
		return Receipt{}, false
	}
	path := filepath.Join(dir, key+".json")
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return Receipt{}, false
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() <= 0 || st.Size() > MaxReceiptBytes {
		return Receipt{}, false
	}
	raw, err := io.ReadAll(io.LimitReader(f, MaxReceiptBytes+1))
	if err != nil || len(raw) == 0 || len(raw) > MaxReceiptBytes {
		return Receipt{}, false
	}
	return ValidateReceipt(raw, key, kind)
}

func ensureSafeDirs(dir string) bool {
	dir = strings.TrimRight(dir, "/")
	if dir == "" {
		return false
	}
	p1 := filepath.Dir(dir)
	p2 := filepath.Dir(p1)
	p3 := filepath.Dir(p2)
	if p3 != "" && p3 != "/" && p3 != "." && p3 != "/tmp" && p3 != "/var" {
		if st, err := os.Lstat(p3); err == nil {
			if st.Mode()&os.ModeSymlink != 0 || !st.IsDir() {
				return false
			}
		} else {
			_ = os.Mkdir(p3, 0o700)
		}
	}
	for _, d := range []string{p2, p1, dir} {
		if d == "" || d == "/" || d == "." || d == "/tmp" || d == "/var" {
			continue
		}
		st, err := os.Lstat(d)
		if err == nil {
			if st.Mode()&os.ModeSymlink != 0 || !st.IsDir() {
				return false
			}
			continue
		}
		if mkErr := os.Mkdir(d, 0o700); mkErr != nil {
			if !isRealDirNoFollow(d) {
				return false
			}
		}
		if !isRealDirNoFollow(d) {
			return false
		}
	}
	return true
}

// WriteReceipt atomically writes receipt to <dir>/<key>.json via O_CREAT|O_EXCL|O_NOFOLLOW and rename(2).
func WriteReceipt(dir string, receipt Receipt) bool {
	if dir == "" || receipt.Version != Version || !hex64Re.MatchString(receipt.Key) || !receipt.OK ||
		!hex40Re.MatchString(receipt.Head) || !hex64Re.MatchString(receipt.BlastSHA) {
		return false
	}
	if receipt.Kind == KindFinish {
		if _, err := ParseResults(receipt.ResultsText); err != nil {
			return false
		}
	}
	body := map[string]any{
		"version":  receipt.Version,
		"key":      receipt.Key,
		"kind":     receipt.Kind,
		"ok":       true,
		"head":     receipt.Head,
		"blastSha": receipt.BlastSHA,
	}
	if receipt.Kind == KindFinish || receipt.ResultsText != "" {
		body["resultsText"] = receipt.ResultsText
	}
	payload, err := json.Marshal(body)
	if err != nil || len(payload) == 0 || len(payload) > MaxReceiptBytes {
		return false
	}
	if !ensureSafeDirs(dir) {
		return false
	}
	var rnd [8]byte
	_, _ = rand.Read(rnd[:])
	tmp := filepath.Join(dir, fmt.Sprintf(".%s.%d.%s.tmp", receipt.Key, os.Getpid(), hex.EncodeToString(rnd[:])))
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return false
	}
	_, wErr := f.Write(payload)
	cErr := f.Close()
	if wErr != nil || cErr != nil {
		_ = os.Remove(tmp)
		return false
	}
	if err := os.Rename(tmp, filepath.Join(dir, receipt.Key+".json")); err != nil {
		_ = os.Remove(tmp)
		return false
	}
	return true
}

// IsCleanTree reports whether root has a completely clean git working tree with zero untracked files.
func IsCleanTree(ctx context.Context, root string, environ []string) bool {
	out, _, code, err := gitRun(ctx, root, environ, "status", "--porcelain=v1", "--untracked-files=all")
	return err == nil && code == 0 && out == ""
}

// IsCleanExcept reports whether every porcelain status entry in root is listed in allowedRelPaths.
func IsCleanExcept(ctx context.Context, root string, environ []string, allowedRelPaths []string) bool {
	out, _, code, err := gitRun(ctx, root, environ, "status", "--porcelain=v1", "-z", "--untracked-files=all")
	if err != nil || code != 0 {
		return false
	}
	if out == "" {
		return true
	}
	allowed := make(map[string]bool, len(allowedRelPaths))
	for _, p := range allowedRelPaths {
		allowed[p] = true
	}
	parts := strings.Split(out, "\x00")
	for i := 0; i < len(parts); i++ {
		rec := parts[i]
		if rec == "" {
			continue
		}
		if len(rec) < 4 || rec[2] != ' ' {
			return false
		}
		xy := rec[:2]
		if xy[0] == 'U' || xy[1] == 'U' || xy == "AA" || xy == "DD" {
			return false
		}
		p := rec[3:]
		if !allowed[p] {
			return false
		}
		if xy[0] == 'R' || xy[0] == 'C' || xy[1] == 'R' || xy[1] == 'C' {
			i++
			if i >= len(parts) || parts[i] == "" || !allowed[parts[i]] {
				return false
			}
		}
	}
	return true
}

// readRegularSafe returns ("ok", bytes) | ("missing", nil) | ("bad", nil) via O_RDONLY|O_NOFOLLOW.
func readRegularSafe(absPath string, maxBytes int64) (string, []byte) {
	st, err := os.Lstat(absPath)
	if err != nil {
		if os.IsNotExist(err) {
			return "missing", nil
		}
		return "bad", nil
	}
	if st.Mode()&os.ModeSymlink != 0 || !st.Mode().IsRegular() {
		return "bad", nil
	}
	f, err := os.OpenFile(absPath, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return "bad", nil
	}
	defer f.Close()
	fst, err := f.Stat()
	if err != nil || !fst.Mode().IsRegular() || fst.Size() < 0 || fst.Size() > maxBytes {
		return "bad", nil
	}
	raw, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil || int64(len(raw)) > maxBytes {
		return "bad", nil
	}
	return "ok", raw
}

func readGlobalTypesSHA(ctx context.Context, root string, environ []string, defsPath string) (string, bool) {
	resolved := defsPath
	if resolved == "" {
		resolved = ".cache/globalTypes.d.luau"
	}
	abs := resolved
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(root, filepath.FromSlash(resolved))
	}
	state, data := readRegularSafe(abs, 4194304)
	if state == "ok" {
		if len(data) == 0 {
			return "", false
		}
		sum := sha256.Sum256(data)
		return hex.EncodeToString(sum[:]), true
	}
	if state == "bad" {
		return "", false
	}
	if defsPath == "" || defsPath == ".cache/globalTypes.d.luau" {
		commonOut, _, code, err := gitRun(ctx, root, environ, "rev-parse", "--path-format=absolute", "--git-common-dir")
		if err == nil && code == 0 {
			common := strings.TrimSpace(commonOut)
			mainRoot := strings.TrimSuffix(common, "/.git")
			if mainRoot != "" && mainRoot != root {
				fb := filepath.Join(mainRoot, ".cache", "globalTypes.d.luau")
				fbState, fbData := readRegularSafe(fb, 4194304)
				if fbState == "ok" && len(fbData) > 0 {
					sum := sha256.Sum256(fbData)
					return hex.EncodeToString(sum[:]), true
				}
			}
		}
	}
	return "", false
}

type lsEntry struct {
	mode string
	kind string
	sha  string
	name string
}

func parseLsTree(raw string) ([]lsEntry, bool) {
	if raw == "" {
		return nil, true
	}
	parts := strings.Split(raw, "\x00")
	out := make([]lsEntry, 0, len(parts))
	for _, rec := range parts {
		if rec == "" {
			continue
		}
		m := lsTreeLineRe.FindStringSubmatch(rec)
		if m == nil {
			return nil, false
		}
		out = append(out, lsEntry{mode: m[1], kind: m[2], sha: m[3], name: m[4]})
	}
	return out, true
}

func computeTrackerLuauSHA(ctx context.Context, root string, environ []string, rev string, trackerRoots []string) (string, bool) {
	roots := sortedUnique(trackerRoots)
	if len(roots) == 0 {
		return sha256Hex("zn-tracker-luau-v1\n"), true
	}
	args := append([]string{"ls-tree", "-r", "-z", rev, "--"}, roots...)
	out, _, code, err := gitRun(ctx, root, environ, args...)
	if err != nil || code != 0 {
		return "", false
	}
	entries, ok := parseLsTree(out)
	if !ok {
		return "", false
	}
	lines := make([]string, 0)
	for _, e := range entries {
		if strings.HasSuffix(e.name, ".luau") {
			if !regularModes[e.mode] || e.kind != "blob" {
				return "", false
			}
			lines = append(lines, e.name+"\x00"+e.mode+"\x00"+e.sha)
		}
	}
	sort.Strings(lines)
	return sha256Hex("zn-tracker-luau-v1\n" + strings.Join(lines, "\n")), true
}

func computeItemBlobsSHA(ctx context.Context, root string, environ []string, rev string, dirs []string) (string, bool) {
	uniq := sortedUnique(dirs)
	if len(uniq) == 0 {
		return sha256Hex("zn-item-blobs-v1\n"), true
	}
	args := []string{"ls-tree", "-r", "-z", rev, "--"}
	for _, d := range uniq {
		args = append(args, d+"/check.sh", d+"/acceptance")
	}
	out, _, code, err := gitRun(ctx, root, environ, args...)
	if err != nil || code != 0 {
		return "", false
	}
	entries, ok := parseLsTree(out)
	if !ok {
		return "", false
	}
	lines := make([]string, 0, len(entries))
	for _, e := range entries {
		if strings.HasSuffix(e.name, "/acceptance/watch.txt") {
			continue
		}
		if !regularModes[e.mode] || e.kind != "blob" {
			return "", false
		}
		lines = append(lines, e.name+"\x00"+e.mode+"\x00"+e.sha)
	}
	sort.Strings(lines)
	return sha256Hex("zn-item-blobs-v1\n" + strings.Join(lines, "\n")), true
}

// lookPathInEnv resolves name using the PATH entry in environ without falling back to the parent process's PATH.
// It delegates to exec.LookPath only when environ is empty or name contains a path separator.
func lookPathInEnv(environ []string, name string) (string, bool) {
	if name == "" {
		return "", false
	}
	if len(environ) == 0 || strings.ContainsRune(name, filepath.Separator) {
		resolved, err := exec.LookPath(name)
		if err != nil {
			return "", false
		}
		return resolved, true
	}
	pathVal := envLookup(environ, "PATH")
	if pathVal == "" {
		return "", false
	}
	for _, dir := range filepath.SplitList(pathVal) {
		if dir == "" || !filepath.IsAbs(dir) {
			continue
		}
		cand := filepath.Join(dir, name)
		fi, err := os.Stat(cand)
		if err == nil && !fi.IsDir() && fi.Mode()&0o111 != 0 {
			return cand, true
		}
	}
	return "", false
}

func probeToolVersion(ctx context.Context, root string, environ []string, cmdName string, args ...string) (string, bool) {
	resolved, ok := lookPathInEnv(environ, cmdName)
	if !ok {
		return "", false
	}
	cmd := exec.CommandContext(ctx, resolved, args...)
	cmd.Dir = root
	if len(environ) > 0 {
		cmd.Env = environ
	}
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if err := cmd.Run(); err != nil {
		return "", false
	}
	v := strings.TrimSpace(stdout.String())
	if v == "" {
		return "", false
	}
	return v, true
}

func readToolPins(ctx context.Context, root string, environ []string, rev string, needRoblox, needGo, needNode bool, defsPath string) (ToolPins, bool) {
	luneVer, ok1 := probeToolVersion(ctx, root, environ, "lune", "--version")
	styluaVer, ok2 := probeToolVersion(ctx, root, environ, "stylua", "--version")
	seleneVer, ok3 := probeToolVersion(ctx, root, environ, "selene", "--version")
	lspVer, ok4 := probeToolVersion(ctx, root, environ, "luau-lsp", "--version")
	rojoVer, ok5 := probeToolVersion(ctx, root, environ, "rojo", "--version")
	if !(ok1 && ok2 && ok3 && ok4 && ok5) {
		return ToolPins{}, false
	}
	goVer := ""
	if needGo {
		v, ok := probeToolVersion(ctx, root, environ, "go", "version")
		if !ok {
			return ToolPins{}, false
		}
		goVer = v
	}
	nodeVer := ""
	if needNode {
		v, ok := probeToolVersion(ctx, root, environ, "node", "--version")
		if !ok {
			return ToolPins{}, false
		}
		nodeVer = v
	}
	rokitSHA := ""
	if _, _, cCode, cErr := gitRun(ctx, root, environ, "cat-file", "-e", rev+":rokit.toml"); cErr == nil && cCode == 0 {
		out, _, sCode, sErr := gitRun(ctx, root, environ, "show", rev+":rokit.toml")
		if sErr != nil || sCode != 0 {
			return ToolPins{}, false
		}
		rokitSHA = sha256Hex(out)
	}
	defsSHA := ""
	if needRoblox {
		d, ok := readGlobalTypesSHA(ctx, root, environ, defsPath)
		if !ok {
			return ToolPins{}, false
		}
		defsSHA = d
	}
	return ToolPins{
		OS:             runtime.GOOS,
		Lune:           luneVer,
		Stylua:         styluaVer,
		Selene:         seleneVer,
		LuauLSP:        lspVer,
		Rojo:           rojoVer,
		GoVersion:      goVer,
		NodeVersion:    nodeVer,
		RokitSHA:       rokitSHA,
		GlobalTypesSHA: defsSHA,
	}, true
}

func readGateState(ctx context.Context, root string, environ []string) (GateState, bool) {
	sf, warn := host.ReadOriginSettings(ctx, root, environ)
	if warn != "" {
		return GateState{}, false
	}
	orDefault := func(v, def string) string {
		if v == "" {
			return def
		}
		return v
	}
	ov := make(map[string]string, len(overrideKeys))
	for _, k := range overrideKeys {
		ov[k] = envLookup(environ, k)
	}
	return GateState{
		LuauSpecs:       orDefault(sf.LuauSpecs, "on"),
		GoTestCache:     orDefault(sf.GoTestCache, "off"),
		Mutants:         orDefault(sf.Mutants, "on"),
		LessonsHarvest:  orDefault(sf.LessonsHarvest, "on"),
		PreCodeApproval: orDefault(sf.PreCodeApproval, "on"),
		EnvOverrides:    ov,
	}, true
}

func touchesAny(files, prefixes []string) bool {
	for _, raw := range prefixes {
		clean := strings.TrimRight(raw, "/")
		if clean == "" {
			continue
		}
		for _, f := range files {
			if f == clean || strings.HasPrefix(f, clean+"/") {
				return true
			}
		}
	}
	return false
}

func hasRobloxSrc(root string, reg projects.Registry, picked []string) bool {
	set := make(map[string]bool, len(picked))
	for _, p := range picked {
		set[p] = true
	}
	for _, proj := range reg.Projects {
		if !set[proj.Name] {
			continue
		}
		pfx := ""
		if proj.Home != "." {
			pfx = proj.Home + "/"
		}
		srcDir := filepath.Join(root, filepath.FromSlash(pfx+"src"))
		if st, err := os.Stat(srcDir); err == nil && st.IsDir() {
			if proj.Home != "." {
				return true
			}
			if st2, err2 := os.Stat(filepath.Join(root, "default.project.json")); err2 == nil && !st2.IsDir() {
				return true
			}
		}
	}
	return false
}

func resolveMergeBase(ctx context.Context, root string, environ []string, rev, baseRef string) (string, bool) {
	ref := baseRef
	if ref == "" {
		if _, _, code, err := gitRun(ctx, root, environ, "rev-parse", "--verify", "-q", "origin/main"); err == nil && code == 0 {
			ref = "origin/main"
		} else {
			ref = "main"
		}
	}
	out, _, code, err := gitRun(ctx, root, environ, "merge-base", rev, ref)
	if err != nil || code != 0 {
		return "", false
	}
	sha := strings.TrimSpace(out)
	if sha == "" {
		return "", false
	}
	return sha, true
}

func luauDirsFor(root string, reg projects.Registry, picked []string) []string {
	set := make(map[string]bool, len(picked))
	for _, p := range picked {
		set[p] = true
	}
	seen := make(map[string]bool)
	out := make([]string, 0)
	addDir := func(d string) {
		if d == "" || seen[d] {
			return
		}
		if st, err := os.Stat(filepath.Join(root, filepath.FromSlash(d))); err == nil && st.IsDir() {
			seen[d] = true
			out = append(out, d)
		}
	}
	for _, proj := range reg.Projects {
		if !set[proj.Name] {
			continue
		}
		pfx := ""
		if proj.Home != "." {
			pfx = proj.Home + "/"
		}
		srcExists := false
		if st, err := os.Stat(filepath.Join(root, filepath.FromSlash(pfx+"src"))); err == nil && st.IsDir() {
			srcExists = true
		}
		if proj.Home == "." || srcExists {
			addDir(pfx + "src")
			addDir(pfx + "tests")
			addDir(pfx + "scripts")
		} else {
			addDir(proj.Home)
		}
		if proj.Name == "z-nile" {
			addDir("scripts")
		}
		addDir(proj.Root)
	}
	return out
}

func underAnyDir(path string, dirs []string) bool {
	for _, d := range dirs {
		if d == "." || d == "" || path == d || strings.HasPrefix(path, d+"/") {
			return true
		}
	}
	return false
}

func computeLuauScopeSHA(ctx context.Context, root string, environ []string, rev string, changedFiles, picked []string, reg projects.Registry, baseRef string) (string, bool) {
	mb, ok := resolveMergeBase(ctx, root, environ, rev, baseRef)
	if !ok {
		return "", false
	}
	luauDirs := luauDirsFor(root, reg, picked)
	styluaCfg := false
	seleneCfg := false
	candSeen := make(map[string]bool)
	cands := make([]string, 0)
	for _, f := range changedFiles {
		if f == ".cache" || strings.HasPrefix(f, ".cache/") || strings.Contains(f, "/.cache/") ||
			f == ".worktree" || strings.HasPrefix(f, ".worktree/") {
			continue
		}
		base := filepath.Base(f)
		if base == "stylua.toml" {
			styluaCfg = true
		}
		if base == "selene.toml" {
			seleneCfg = true
		}
		if strings.HasSuffix(f, ".luau") && underAnyDir(f, luauDirs) && !candSeen[f] {
			candSeen[f] = true
			cands = append(cands, f)
		}
	}
	files := make([]string, 0)
	const maxIncremental = 500
	if len(cands) > maxIncremental {
		styluaCfg = true
		seleneCfg = true
	} else if len(cands) > 0 {
		revArgs := append([]string{"ls-tree", "-z", rev, "--"}, cands...)
		baseArgs := append([]string{"ls-tree", "-z", mb, "--"}, cands...)
		revOut, _, rCode, rErr := gitRun(ctx, root, environ, revArgs...)
		baseOut, _, bCode, bErr := gitRun(ctx, root, environ, baseArgs...)
		if rErr != nil || rCode != 0 || bErr != nil || bCode != 0 {
			return "", false
		}
		revEnts, ok1 := parseLsTree(revOut)
		baseEnts, ok2 := parseLsTree(baseOut)
		if !ok1 || !ok2 {
			return "", false
		}
		baseSHA := make(map[string]string, len(baseEnts))
		for _, e := range baseEnts {
			baseSHA[e.name] = e.sha
		}
		for _, e := range revEnts {
			if e.mode == "120000" {
				files = append(files, e.name)
			} else if b, has := baseSHA[e.name]; !has || b != e.sha {
				files = append(files, e.name)
			}
		}
		sort.Strings(files)
	}
	styluaFull := styluaCfg
	seleneFull := seleneCfg
	styluaTargets := files
	if styluaFull {
		styluaTargets = append([]string(nil), luauDirs...)
		sort.Strings(styluaTargets)
	}
	seleneTargets := files
	if seleneFull {
		seleneTargets = append([]string(nil), luauDirs...)
		sort.Strings(seleneTargets)
	}
	lines := []string{
		"zn-luau-scope-v1",
		"stylua.full=" + boolStr(styluaFull),
	}
	for _, t := range styluaTargets {
		lines = append(lines, "stylua.t="+t)
	}
	lines = append(lines, "selene.full="+boolStr(seleneFull))
	for _, t := range seleneTargets {
		lines = append(lines, "selene.t="+t)
	}
	return sha256Hex(strings.Join(lines, "\n")), true
}

// computeBaseEngineSHA keys the merge base's list of Go tooling files (z-nile/go, c0524): the whole-repo guard specs rerun
// when it changes, as the gate reruns them when z-nile/go is touched.
func computeBaseEngineSHA(ctx context.Context, root string, environ []string, rev string, picked []string, baseRef string) (string, bool) {
	hasZn := false
	for _, p := range picked {
		if p == "z-nile" {
			hasZn = true
			break
		}
	}
	if !hasZn {
		return "", true
	}
	mb, ok := resolveMergeBase(ctx, root, environ, rev, baseRef)
	if !ok {
		return "", false
	}
	out, _, code, err := gitRun(ctx, root, environ, "ls-tree", "-r", "-z", mb, "--", "z-nile/go")
	if err != nil || code != 0 {
		return "", false
	}
	ents, ok := parseLsTree(out)
	if !ok {
		return "", false
	}
	paths := make([]string, 0)
	for _, e := range ents {
		if strings.HasSuffix(e.name, ".go") {
			paths = append(paths, e.name)
		}
	}
	sort.Strings(paths)
	return sha256Hex("zn-base-engine-v2\n" + strings.Join(paths, "\n")), true
}

func computeBlastDigest(ctx context.Context, root string, environ []string, rev string, reg projects.Registry, projNames, changedFiles []string) (string, []string, bool) {
	uniq := sortedUnique(projNames)
	forceAll := touchesUnowned(changedFiles, reg)
	for _, n := range uniq {
		p, ok := reg.Named(n)
		if n == "z-nile" || !ok || p.Home == "." {
			forceAll = true
			break
		}
	}
	mounts, mErr := watchmap.Mounts(watchmap.RevReader(ctx, root, environ, rev), reg)
	var paths []string
	if forceAll {
		paths = blastPaths("z-nile", reg, "ALL", nil, true)
	} else if len(uniq) > 0 {
		paths = blastPaths(uniq[0], reg, uniq[1:], mounts, mErr == nil)
	} else {
		return "", nil, false
	}
	args := append([]string{"ls-tree", "-z", "--full-tree", rev, "--"}, paths...)
	out, _, code, err := gitRun(ctx, root, environ, args...)
	if err != nil || code != 0 || out == "" {
		return "", nil, false
	}
	entries, ok := parseLsTree(out)
	if !ok || len(entries) == 0 {
		return "", nil, false
	}
	raw, ok := blastDigestRaw(entries, reg.Roots())
	if !ok {
		return "", nil, false
	}
	var trackerRoots []string
	if forceAll {
		trackerRoots = reg.Roots()
	} else {
		for _, n := range uniq {
			if p, okP := reg.Named(n); okP {
				trackerRoots = append(trackerRoots, p.Root)
			}
		}
		if zn, okZ := reg.Named("z-nile"); okZ {
			trackerRoots = append(trackerRoots, zn.Root)
		}
	}
	return sha256Hex(raw), sortedUnique(trackerRoots), true
}

func selectSpecsFor(ctx context.Context, root string, environ []string, reg projects.Registry, changedFiles []string, projList []projects.Project, ownAcceptance, includeEngineGuards bool) ([]string, bool) {
	built, err := watchmap.BuildContext(root, reg)
	if err != nil {
		return nil, false
	}
	// the branch's own specs, as z-nile/lib/proofcache.luau reads them (the shared reader, R0310 final-review-001 F4)
	built.Current = watchmap.CurrentSpecs(ctx, root, environ, reg, changedFiles)
	if ownAcceptance {
		built.Own = built.Current
	}
	engineTouched := includeEngineGuards && touchesAny(changedFiles, []string{"z-nile/go"})
	seen := make(map[string]bool)
	out := make([]string, 0)
	add := func(pName, spec string) {
		tag := pName + ":" + spec
		if !seen[tag] {
			seen[tag] = true
			out = append(out, tag)
		}
	}
	for _, p := range projList {
		homePrefix := ""
		if p.Home != "." {
			homePrefix = p.Home + "/"
		}
		if st, err := os.Stat(filepath.Join(root, filepath.FromSlash(homePrefix+"tests"))); err != nil || !st.IsDir() {
			continue
		}
		specs := watchmap.Affected(*built, changedFiles, p.Name)
		for _, s := range specs {
			if st, err := os.Stat(filepath.Join(root, filepath.FromSlash(homePrefix+s))); err == nil && !st.IsDir() {
				add(p.Name, s)
			}
		}
		if p.Name == "z-nile" && engineTouched {
			for _, g := range engineGuardSpecs {
				if st, err := os.Stat(filepath.Join(root, "z-nile", filepath.FromSlash(g))); err == nil && !st.IsDir() {
					add("z-nile", g)
				}
			}
		}
	}
	sort.Strings(out)
	return out, true
}

func appPageWantedAt(root string, picked, changedFiles []string) bool {
	hasZn := false
	for _, p := range picked {
		if p == "z-nile" {
			hasZn = true
			break
		}
	}
	if !hasZn {
		return false
	}
	if st, err := os.Stat(filepath.Join(root, "z-nile", "app", "index.html")); err != nil || st.IsDir() {
		return false
	}
	hasNode := false
	for _, f := range appNodeFiles {
		if st, err := os.Stat(filepath.Join(root, filepath.FromSlash(f))); err == nil && !st.IsDir() {
			hasNode = true
			break
		}
	}
	return hasNode && touchesAny(changedFiles, appTouchPaths)
}

var appVisualTouchPaths = []string{
	"z-nile/app",
	"z-nile/tests/tooling/app-visual.node.js",
	"z-nile/tests/tooling/app-visual-unit.node.js",
}

func appVisualWantedAt(root string, picked, changedFiles []string) bool {
	hasZn := false
	for _, p := range picked {
		if p == "z-nile" {
			hasZn = true
			break
		}
	}
	if !hasZn {
		return false
	}
	if st, err := os.Stat(filepath.Join(root, "z-nile", "app", "index.html")); err != nil || st.IsDir() {
		return false
	}
	if st, err := os.Stat(filepath.Join(root, "z-nile", "tests", "tooling", "app-visual.node.js")); err != nil || st.IsDir() {
		return false
	}
	return touchesAny(changedFiles, appVisualTouchPaths)
}

// ComputeGateInputAtRev builds GateKeyInput for rev and changedFiles, returning ok=false on any failure.
func ComputeGateInputAtRev(ctx context.Context, root string, environ []string, rev string, changedFiles, picked []string, baseRef, defsPath string) (GateKeyInput, bool) {
	in, why := computeGateInputAtRevWhy(ctx, root, environ, rev, changedFiles, picked, baseRef, defsPath, GateInputOpts{})
	return in, why == ""
}

// ComputeGateInput builds GateKeyInput for HEAD.
func ComputeGateInput(ctx context.Context, root string, environ []string, picked []string, baseRef, defsPath string) (GateKeyInput, bool) {
	if _, _, code, err := gitRun(ctx, root, environ, "rev-parse", "--verify", "-q", "HEAD"); err != nil || code != 0 {
		return GateKeyInput{}, false
	}
	files := changedFilesSince(ctx, root, environ, baseRef)
	return ComputeGateInputAtRev(ctx, root, environ, "HEAD", files, picked, baseRef, defsPath)
}

func changedFilesSince(ctx context.Context, root string, environ []string, baseRef string) []string {
	mb, ok := resolveMergeBase(ctx, root, environ, "HEAD", baseRef)
	if !ok {
		return nil
	}
	out, _, code, err := gitRun(ctx, root, environ, "diff", "--name-only", "--no-renames", mb+"..HEAD")
	if err != nil || code != 0 {
		return nil
	}
	var files []string
	for _, line := range strings.Split(out, "\n") {
		if line != "" {
			files = append(files, line)
		}
	}
	return files
}

// ComputeItemInput builds ItemCheckKeyInput for an issue or raft at HEAD.
func ComputeItemInput(ctx context.Context, root string, environ []string, itemID, itemKind, itemDir string, memberDirs, memberIDs []string) (ItemCheckKeyInput, bool) {
	reg, err := projects.Load(root)
	if err != nil {
		return ItemCheckKeyInput{}, false
	}
	itemRoot, _, okR := projects.RootOf(itemDir, reg.Roots())
	if !okR {
		return ItemCheckKeyInput{}, false
	}
	proj, okP := reg.ProjectOf(itemRoot)
	if !okP {
		return ItemCheckKeyInput{}, false
	}
	changedFiles := changedFilesSince(ctx, root, environ, "")
	selectedSpecs, ok := selectSpecsFor(ctx, root, environ, reg, changedFiles, []projects.Project{proj}, false, proj.Name == "z-nile")
	if !ok {
		return ItemCheckKeyInput{}, false
	}
	blastDigest, trackerRoots, ok := computeBlastDigest(ctx, root, environ, "HEAD", reg, []string{proj.Name}, nil)
	if !ok {
		return ItemCheckKeyInput{}, false
	}
	trackerLuauSHA, ok := computeTrackerLuauSHA(ctx, root, environ, "HEAD", trackerRoots)
	if !ok {
		return ItemCheckKeyInput{}, false
	}
	dirs := append([]string{itemDir}, memberDirs...)
	itemBlobsSHA, ok := computeItemBlobsSHA(ctx, root, environ, "HEAD", dirs)
	if !ok {
		return ItemCheckKeyInput{}, false
	}
	needRoblox := hasRobloxSrc(root, reg, []string{proj.Name})
	needGo := proj.Name == "z-nile" && len(goSelectionInputs(changedFiles)) > 0
	tp, ok := readToolPins(ctx, root, environ, "HEAD", needRoblox, needGo, false, "")
	if !ok {
		return ItemCheckKeyInput{}, false
	}
	gs, ok := readGateState(ctx, root, environ)
	if !ok {
		return ItemCheckKeyInput{}, false
	}
	return ItemCheckKeyInput{
		ItemID:         itemID,
		ItemKind:       itemKind,
		BlastDigest:    blastDigest,
		TrackerLuauSHA: trackerLuauSHA,
		ItemBlobsSHA:   itemBlobsSHA,
		MemberIDs:      sortedUnique(memberIDs),
		ToolPins:       tp,
		GateState:      gs,
		SelectedSpecs:  selectedSpecs,
	}, true
}

// ComputeFinishInput builds FinishKeyInput for an issue layer diff against baseSHA.
func ComputeFinishInput(ctx context.Context, root string, environ []string, issueID, issueDir, baseSHA string) (FinishKeyInput, bool) {
	if !hex40Re.MatchString(baseSHA) {
		return FinishKeyInput{}, false
	}
	reg, err := projects.Load(root)
	if err != nil {
		return FinishKeyInput{}, false
	}
	diffOut, _, code, err := gitRun(ctx, root, environ, "diff", "--name-only", baseSHA+"..HEAD")
	if err != nil || code != 0 {
		return FinishKeyInput{}, false
	}
	var changedFiles []string
	for _, line := range strings.Split(diffOut, "\n") {
		if line != "" {
			changedFiles = append(changedFiles, line)
		}
	}
	selectedSpecs, ok := selectSpecsFor(ctx, root, environ, reg, changedFiles, reg.Projects, true, false)
	if !ok {
		return FinishKeyInput{}, false
	}
	// the layer's own acceptance specs come through selectSpecsFor's own list (affected.CurrentSpecs, as
	// --own-acceptance reads them in Luau): only when the ticket has no watch file yet or one names a changed path
	specsWithGuards := sortedUnique(append(append([]string(nil), selectedSpecs...), preflightSpecPaths...))

	mounts, err := watchmap.Mounts(watchmap.FileReader(root), reg)
	if err != nil {
		return FinishKeyInput{}, false
	}
	rules := watchmap.BuildRules(reg, mounts)
	sp, all := watchmap.StaticProjects(rules, changedFiles)
	var blastProjs []string
	if all {
		blastProjs = append(blastProjs, "z-nile")
	} else {
		blastProjs = append(blastProjs, sp...)
	}
	if itemRoot, _, okR := projects.RootOf(issueDir, reg.Roots()); okR {
		if proj, okP := reg.ProjectOf(itemRoot); okP {
			blastProjs = append(blastProjs, proj.Name)
		}
	}
	for _, tag := range selectedSpecs {
		if idx := strings.IndexByte(tag, ':'); idx > 0 {
			blastProjs = append(blastProjs, tag[:idx])
		}
	}
	blastDigest, trackerRoots, ok := computeBlastDigest(ctx, root, environ, "HEAD", reg, blastProjs, changedFiles)
	if !ok {
		return FinishKeyInput{}, false
	}
	trackerLuauSHA, ok := computeTrackerLuauSHA(ctx, root, environ, "HEAD", trackerRoots)
	if !ok {
		return FinishKeyInput{}, false
	}
	itemBlobsSHA, ok := computeItemBlobsSHA(ctx, root, environ, "HEAD", []string{issueDir})
	if !ok {
		return FinishKeyInput{}, false
	}
	pickedForTools := sortedUnique(blastProjs)
	needRoblox := hasRobloxSrc(root, reg, pickedForTools)
	needGo := false
	for _, p := range pickedForTools {
		if p == "z-nile" && len(goSelectionInputs(changedFiles)) > 0 {
			needGo = true
			break
		}
	}
	tp, ok := readToolPins(ctx, root, environ, "HEAD", needRoblox, needGo, false, "")
	if !ok {
		return FinishKeyInput{}, false
	}
	gs, ok := readGateState(ctx, root, environ)
	if !ok {
		return FinishKeyInput{}, false
	}
	return FinishKeyInput{
		IssueID:        issueID,
		BaseSHA:        baseSHA,
		BlastDigest:    blastDigest,
		TrackerLuauSHA: trackerLuauSHA,
		ItemBlobsSHA:   itemBlobsSHA,
		ToolPins:       tp,
		GateState:      gs,
		SelectedSpecs:  specsWithGuards,
	}, true
}

// ComputePromoteInput builds PromoteCheckKeyInput for an item or raft at HEAD.
func ComputePromoteInput(ctx context.Context, root string, environ []string, itemID, itemKind, itemDir string, memberDirs, memberIDs []string) (PromoteCheckKeyInput, bool) {
	reg, err := projects.Load(root)
	if err != nil {
		return PromoteCheckKeyInput{}, false
	}
	itemRoot, _, okR := projects.RootOf(itemDir, reg.Roots())
	if !okR {
		return PromoteCheckKeyInput{}, false
	}
	proj, okP := reg.ProjectOf(itemRoot)
	if !okP {
		return PromoteCheckKeyInput{}, false
	}
	blastDigest, trackerRoots, ok := computeBlastDigest(ctx, root, environ, "HEAD", reg, []string{proj.Name}, nil)
	if !ok {
		return PromoteCheckKeyInput{}, false
	}
	trackerLuauSHA, ok := computeTrackerLuauSHA(ctx, root, environ, "HEAD", trackerRoots)
	if !ok {
		return PromoteCheckKeyInput{}, false
	}
	dirs := append([]string{itemDir}, memberDirs...)
	itemBlobsSHA, ok := computeItemBlobsSHA(ctx, root, environ, "HEAD", dirs)
	if !ok {
		return PromoteCheckKeyInput{}, false
	}
	needRoblox := hasRobloxSrc(root, reg, []string{proj.Name})
	tp, ok := readToolPins(ctx, root, environ, "HEAD", needRoblox, false, false, "")
	if !ok {
		return PromoteCheckKeyInput{}, false
	}
	gs, ok := readGateState(ctx, root, environ)
	if !ok {
		return PromoteCheckKeyInput{}, false
	}
	return PromoteCheckKeyInput{
		ItemID:         itemID,
		ItemKind:       itemKind,
		BlastDigest:    blastDigest,
		TrackerLuauSHA: trackerLuauSHA,
		ItemBlobsSHA:   itemBlobsSHA,
		MemberIDs:      sortedUnique(memberIDs),
		ToolPins:       tp,
		GateState:      gs,
	}, true
}
