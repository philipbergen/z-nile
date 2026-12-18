// Package staticcache is the pure half of the incremental stylua/selene planning and the per-home rojo/luau-lsp static
// pass cache (c0614): which changed .luau files each tool reads, the tree-SHA key of a home's inputs per kind, and the
// receipt's strict parse. It ports z-nile/lib/staticcache.luau; the git reads, the disk and the tools are the adapter's
// (internal/cmd/staticcache).
package staticcache

import (
	"bytes"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Version is the receipt schema version, also the key's prefix.
const Version = 1

// MaxReceiptBytes caps a receipt's size at 64 KiB.
const MaxReceiptBytes = 65536

// MaxIncrementalFiles is the most changed files an incremental plan names before it falls back to whole folders.
const MaxIncrementalFiles = 500

// ToolScope is what one tool reads: whole folders when Full, else the named files.
type ToolScope struct {
	Full    bool
	Targets []string
}

// LuauPlan holds the stylua and selene scopes of one gate run.
type LuauPlan struct {
	Stylua ToolScope
	Selene ToolScope
}

// LuauPlanInput is what PlanLuau plans from; nil maps read as empty.
type LuauPlanInput struct {
	Mode          string
	GitOK         bool
	ChangedFiles  []string
	LuauDirs      []string
	ExistingFiles map[string]bool
	BaseBlobs     map[string]string
	WorkBlobs     map[string]string
	SymlinkFiles  map[string]bool
}

// TreeEntry is one `git ls-tree` record.
type TreeEntry struct {
	Mode, Kind, SHA, Name string
}

// DirtyEntry is one working-tree path that differs from HEAD: Kind is file, symlink, missing or other.
type DirtyEntry struct {
	Path, Kind, Mode, Hash string
}

// StatusEntry is one `git status --porcelain=v1 -z` record, OrigPath set for a rename or copy.
type StatusEntry struct {
	XY, Path, OrigPath string
}

// HomeKeyInput is what HomeKey hashes. DirtyRead and HomesRead say the overlay and the registry were read: an unread
// one is not an empty one, and the key fails closed on it.
type HomeKeyInput struct {
	Kind            string
	Home            string
	ProjectFile     string
	TreeEntries     []TreeEntry
	DirtyRead       bool
	DirtyEntries    []DirtyEntry
	GlobalTypesSHA  string
	ToolVersions    map[string]string
	HomesRead       bool
	RegisteredHomes []string
	// Mounted is the folders of other homes this home's places map (watchmap.MountedFolders: the build key's project
	// file's own, every place's for roblox); their files are the roblox and build keys' inputs too (c0648).
	Mounted []string
}

// Receipt is a stored pass of one home's static check.
type Receipt struct {
	Version     int
	Key         string
	Kind        string
	Home        string
	ProjectFile string
	OK          bool
}

var (
	hex64Re   = regexp.MustCompile(`^[0-9a-f]{64}$`)
	lsTreeRe  = regexp.MustCompile(`^([0-9]+) (\S+) ([0-9A-Fa-f]+)\t(.+)$`)
	znileOnly = []string{"z-nile/go", "z-nile/skills", "z-nile/app", "z-nile/templates"}
)

// IsHex64 reports whether s is 64 lowercase hex digits, the shape of every key.
func IsHex64(s string) bool { return hex64Re.MatchString(s) }

// IsDisabled reports whether ZN_STATIC_CACHE's value turns the cache off.
func IsDisabled(envValue string) bool { return envValue == "off" }

// CacheDir is the receipt directory env names, or "" when the cache is off: ZN_STATIC_CACHE=off, an explicit
// ZN_STATIC_CACHE_DIR (one of only slashes is off), none inside the spec jail, else XDG_CACHE_HOME's or HOME's.
func CacheDir(env map[string]string) string {
	if IsDisabled(env["ZN_STATIC_CACHE"]) {
		return ""
	}
	if explicit := env["ZN_STATIC_CACHE_DIR"]; explicit != "" {
		return strings.TrimRight(explicit, "/")
	}
	if env["PICKMAN_TEST_JAIL"] != "" {
		return ""
	}
	if clean := strings.TrimRight(env["XDG_CACHE_HOME"], "/"); clean != "" {
		return clean + "/zn/static-pass"
	}
	if clean := strings.TrimRight(env["HOME"], "/"); clean != "" {
		return clean + "/.cache/zn/static-pass"
	}
	return ""
}

// IsCacheOrWorktree reports whether path is a .cache folder (anywhere) or the .worktree folder, which no plan reads.
func IsCacheOrWorktree(path string) bool {
	return path == ".cache" || strings.HasPrefix(path, ".cache/") || strings.HasSuffix(path, "/.cache") ||
		strings.Contains(path, "/.cache/") || path == ".worktree" || strings.HasPrefix(path, ".worktree/")
}

func isTrackerOrBuildOutput(path string) bool {
	return path == ".tracker" || strings.HasPrefix(path, ".tracker/") || strings.Contains(path, "/.tracker/") ||
		path == ".trackers" || strings.HasPrefix(path, ".trackers/") || strings.Contains(path, "/.trackers/") ||
		path == "sourcemap.json" || strings.HasSuffix(path, "/sourcemap.json") || strings.HasSuffix(path, ".rbxl")
}

func underDir(path, dir string) bool {
	if dir == "." || dir == "" {
		return true
	}
	return path == dir || strings.HasPrefix(path, dir+"/")
}

func underAnyDir(path string, dirs []string) bool {
	for _, d := range dirs {
		if underDir(path, d) {
			return true
		}
	}
	return false
}

func isConfigFile(path, name string) bool {
	return path == name || strings.HasSuffix(path, "/"+name)
}

func fullScope(dirs []string) ToolScope {
	return ToolScope{Full: true, Targets: append([]string{}, dirs...)}
}

// PlanLuau scopes stylua and selene to the changed .luau files whose blob differs from the base (a symlink is always
// kept), falling back to whole folders for --full, no git, a tool's own config changing, or more than
// MaxIncrementalFiles files.
func PlanLuau(in LuauPlanInput) LuauPlan {
	if in.Mode == "full" || !in.GitOK {
		return LuauPlan{Stylua: fullScope(in.LuauDirs), Selene: fullScope(in.LuauDirs)}
	}
	styluaCfg, seleneCfg := false, false
	seen := map[string]bool{}
	files := []string{}
	for _, f := range in.ChangedFiles {
		if IsCacheOrWorktree(f) {
			continue
		}
		if isConfigFile(f, "stylua.toml") {
			styluaCfg = true
		}
		if isConfigFile(f, "selene.toml") {
			seleneCfg = true
		}
		if !strings.HasSuffix(f, ".luau") || !underAnyDir(f, in.LuauDirs) || !in.ExistingFiles[f] || seen[f] {
			continue
		}
		if !in.SymlinkFiles[f] {
			b, okB := in.BaseBlobs[f]
			w, okW := in.WorkBlobs[f]
			if okB && okW && b == w {
				continue
			}
		}
		seen[f] = true
		files = append(files, f)
	}
	sort.Strings(files)
	if len(files) > MaxIncrementalFiles {
		return LuauPlan{Stylua: fullScope(in.LuauDirs), Selene: fullScope(in.LuauDirs)}
	}
	plan := LuauPlan{
		Stylua: ToolScope{Targets: append([]string{}, files...)},
		Selene: ToolScope{Targets: append([]string{}, files...)},
	}
	if styluaCfg {
		plan.Stylua = fullScope(in.LuauDirs)
	}
	if seleneCfg {
		plan.Selene = fullScope(in.LuauDirs)
	}
	return plan
}

// LuauCandidates is the changed .luau files under dirs, outside .cache and .worktree, once each in order: the files
// whose disk state and blobs the adapter reads for PlanLuau.
func LuauCandidates(changedFiles, dirs []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, f := range changedFiles {
		if !IsCacheOrWorktree(f) && strings.HasSuffix(f, ".luau") && underAnyDir(f, dirs) && !seen[f] {
			seen[f] = true
			out = append(out, f)
		}
	}
	return out
}

// InputPaths is the paths a home's key of kind reads, once each: the home, arcade's shared parts when there is an arcade,
// for roblox and build the folders of other homes the home's places mount (c0648), z-nile and scripts for a Lune home,
// and the root .luaurc and rokit.toml.
func InputPaths(kind, home string, hasArcade bool, mounted []string) []string {
	out := []string{}
	seen := map[string]bool{}
	add := func(p string) {
		if p != "" && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	add(home)
	if kind == "roblox" || kind == "build" {
		if hasArcade && home != "arcade" {
			add("arcade/src")
			add("arcade/.luaurc")
			add("arcade/default.project.json")
		}
		for _, m := range mounted {
			add(m)
		}
	} else if home == "z-nile" {
		add("scripts")
	} else if home != "." {
		if hasArcade && home != "arcade" {
			add("arcade")
		}
		add("z-nile")
	}
	add(".luaurc")
	add("rokit.toml")
	return out
}

func isZnileExcludedLune(path string, dirty bool) bool {
	if !underAnyDir(path, znileOnly) {
		return false
	}
	return !(dirty && (strings.HasSuffix(path, ".luau") || isConfigFile(path, ".luaurc")))
}

func isSiblingHome(path string, homes []string, excludeZnile bool) bool {
	for _, h := range homes {
		if h != "." && h != "arcade" && (!excludeZnile || h != "z-nile") && underDir(path, h) {
			return true
		}
	}
	return false
}

func isRelevantPath(kind, home, path string, dirty bool, homes, mounted []string) bool {
	if IsCacheOrWorktree(path) || isTrackerOrBuildOutput(path) {
		return false
	}
	if path == ".luaurc" || path == "rokit.toml" {
		return true
	}
	if kind == "roblox" || kind == "build" {
		if underDir(path, "arcade/src") || path == "arcade/.luaurc" || path == "arcade/default.project.json" ||
			underAnyDir(path, mounted) {
			return true
		}
		if home == "." {
			return !isSiblingHome(path, homes, false)
		}
		return underDir(path, home)
	}
	switch {
	case home == "z-nile":
		if underDir(path, "scripts") {
			return true
		}
		return underDir(path, "z-nile") && !isZnileExcludedLune(path, dirty)
	case home == ".":
		if underDir(path, "z-nile") {
			return !isZnileExcludedLune(path, dirty)
		}
		return !isSiblingHome(path, homes, true)
	case underDir(path, home) || underDir(path, "arcade"):
		return true
	}
	return underDir(path, "z-nile") && !isZnileExcludedLune(path, dirty)
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// GitBlobSHA1 is git's blob id of b (what `git hash-object` prints).
func GitBlobSHA1(b []byte) string {
	h := sha1.New()
	_, _ = io.WriteString(h, "blob "+strconv.Itoa(len(b))+"\x00")
	_, _ = h.Write(b)
	return hex.EncodeToString(h.Sum(nil))
}

// HomeKey is the 64-hex key of a home's static inputs of one kind: its relevant tree entries with the dirty overlay
// folded in, the tool versions the kind runs and, for roblox, the defs' digest. It fails closed (false) on an unread
// overlay, a root home without the registry, a roblox key without defs, a submodule or a dirty path that is neither a
// file, a symlink nor missing.
func HomeKey(in HomeKeyInput) (string, bool) {
	if !in.DirtyRead || (in.Home == "." && !in.HomesRead) || (in.Kind == "roblox" && in.GlobalTypesSHA == "") {
		return "", false
	}
	type modeHash struct{ mode, hash string }
	merged := map[string]modeHash{}
	for _, te := range in.TreeEntries {
		if te.Mode == "160000" || te.Kind == "commit" {
			return "", false
		}
		if isRelevantPath(in.Kind, in.Home, te.Name, false, in.RegisteredHomes, in.Mounted) {
			merged[te.Name] = modeHash{te.Mode, te.SHA}
		}
	}
	for _, de := range in.DirtyEntries {
		if de.Kind == "other" {
			return "", false
		}
		if isRelevantPath(in.Kind, in.Home, de.Path, true, in.RegisteredHomes, in.Mounted) {
			if de.Kind == "missing" {
				delete(merged, de.Path)
			} else {
				merged[de.Path] = modeHash{de.Mode, de.Hash}
			}
		}
	}
	paths := make([]string, 0, len(merged))
	for p := range merged {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	tv := in.ToolVersions
	parts := []string{
		"zn-static-pass-v" + strconv.Itoa(Version),
		"kind=" + in.Kind,
		"home=" + in.Home,
		"projectFile=" + in.ProjectFile,
		"rokit=" + tv["rokit_sha"],
	}
	switch in.Kind {
	case "roblox":
		parts = append(parts, "rojo="+tv["rojo"], "luau_lsp="+tv["luau_lsp"], "defs="+in.GlobalTypesSHA)
	case "build":
		parts = append(parts, "rojo="+tv["rojo"])
	default:
		parts = append(parts, "luau_lsp="+tv["luau_lsp"], "lune="+tv["lune"])
	}
	for _, p := range paths {
		e := merged[p]
		parts = append(parts, p+"\x00"+e.mode+"\x00"+e.hash)
	}
	return sha256Hex(strings.Join(parts, "\n")), true
}

// ParseLsTree parses `git ls-tree -z` output; any record not of its shape fails the whole parse.
func ParseLsTree(raw string) ([]TreeEntry, bool) {
	out := []TreeEntry{}
	for _, rec := range strings.Split(raw, "\x00") {
		if rec == "" {
			continue
		}
		m := lsTreeRe.FindStringSubmatch(rec)
		if m == nil {
			return nil, false
		}
		out = append(out, TreeEntry{Mode: m[1], Kind: m[2], SHA: m[3], Name: m[4]})
	}
	return out, true
}

// ParseStatus parses `git status --porcelain=v1 -z` output: a rename or copy takes its original path from the record
// after it; a record not of the `XY path` shape is skipped.
func ParseStatus(raw string) []StatusEntry {
	parts := strings.Split(raw, "\x00")
	out := []StatusEntry{}
	for i := 0; i < len(parts); i++ {
		rec := parts[i]
		if len(rec) < 4 || rec[2] != ' ' {
			continue
		}
		e := StatusEntry{XY: rec[:2], Path: rec[3:]}
		if strings.ContainsAny(e.XY, "RC") && i+1 < len(parts) && parts[i+1] != "" {
			e.OrigPath = parts[i+1]
			i++
		}
		out = append(out, e)
	}
	return out
}

// Conflicted reports whether any entry is an unmerged path, which no key can stand for.
func Conflicted(entries []StatusEntry) bool {
	for _, e := range entries {
		if e.XY[0] == 'U' || e.XY[1] == 'U' || e.XY == "AA" || e.XY == "DD" {
			return true
		}
	}
	return false
}

// DirtyOverlay turns status entries into the renamed-away paths (missing now) and the dirty paths whose disk state the
// adapter reads, both outside .cache and .worktree, each path once.
func DirtyOverlay(entries []StatusEntry) ([]DirtyEntry, []string) {
	moved := []DirtyEntry{}
	paths := []string{}
	seen := map[string]bool{}
	for _, e := range entries {
		if e.XY[0] == 'R' && e.OrigPath != "" && !IsCacheOrWorktree(e.OrigPath) {
			moved = append(moved, DirtyEntry{Path: e.OrigPath, Kind: "missing"})
		}
		if !IsCacheOrWorktree(e.Path) && !seen[e.Path] {
			seen[e.Path] = true
			paths = append(paths, e.Path)
		}
	}
	return moved, paths
}

// EncodeReceipt is the JSON of a passing receipt, its keys in one fixed order.
func EncodeReceipt(key, kind, home, projectFile string) []byte {
	var b bytes.Buffer
	b.WriteString(`{"version":` + strconv.Itoa(Version))
	for _, kv := range [][2]string{{"key", key}, {"kind", kind}, {"home", home}, {"projectFile", projectFile}} {
		k, _ := json.Marshal(kv[0])
		v, _ := json.Marshal(kv[1])
		b.WriteByte(',')
		b.Write(k)
		b.WriteByte(':')
		b.Write(v)
	}
	b.WriteString(`,"ok":true}`)
	return b.Bytes()
}

// ValidateReceipt parses raw strictly and returns it when it is a passing receipt of exactly this key, kind, home and
// project file. It refuses ambiguity: a repeated or unknown key, a value of the wrong type, anything after the object.
func ValidateReceipt(raw []byte, key, kind, home, projectFile string) (Receipt, bool) {
	if !IsHex64(key) || len(raw) == 0 || len(raw) > MaxReceiptBytes {
		return Receipt{}, false
	}
	fields, ok := strictObject(raw)
	if !ok {
		return Receipt{}, false
	}
	version, isNum := field(fields, "version").(json.Number)
	gotOK, isBool := field(fields, "ok").(bool)
	if !isNum || !isBool {
		return Receipt{}, false
	}
	var strs [4]string
	for i, name := range []string{"key", "kind", "home", "projectFile"} {
		s, isStr := field(fields, name).(string)
		if !isStr {
			return Receipt{}, false
		}
		strs[i] = s
	}
	v, err := version.Float64()
	if err != nil || v != Version || !gotOK || strs[0] != key || strs[1] != kind || strs[2] != home || strs[3] != projectFile {
		return Receipt{}, false
	}
	return Receipt{Version: Version, Key: key, Kind: kind, Home: home, ProjectFile: projectFile, OK: true}, true
}

var receiptKeys = map[string]bool{"version": true, "key": true, "kind": true, "home": true, "projectFile": true, "ok": true}

// strictObject reads one JSON object of known, unrepeated keys and nothing after it.
func strictObject(raw []byte) (map[string]json.RawMessage, bool) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil, false
	}
	out := map[string]json.RawMessage{}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, false
		}
		name, isStr := tok.(string)
		if !isStr || !receiptKeys[name] {
			return nil, false
		}
		if _, dup := out[name]; dup {
			return nil, false
		}
		var val json.RawMessage
		if err := dec.Decode(&val); err != nil {
			return nil, false
		}
		out[name] = val
	}
	if tok, err := dec.Token(); err != nil || tok != json.Delim('}') {
		return nil, false
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, false
	}
	return out, true
}

// field is the value of fields[name] as JSON gives it (a json.Number for a number), or nil when absent or null.
func field(fields map[string]json.RawMessage, name string) any {
	raw, ok := fields[name]
	if !ok {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if dec.Decode(&v) != nil {
		return nil
	}
	return v
}
