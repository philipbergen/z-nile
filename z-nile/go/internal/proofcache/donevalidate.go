package proofcache

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"znile/internal/projects"
	"znile/internal/watchmap"
)

// DoneRaftInfo describes a raft moving from active/ to done/ with optional promoted acceptance dir.
type DoneRaftInfo struct {
	ID          string `json:"id"`
	DoneDir     string `json:"doneDir"`
	ActiveDir   string `json:"activeDir"`
	PromotedDir string `json:"promotedDir,omitempty"`
}

// DoneMemberInfo describes one raft member moving from active/ to done/ with optional promoted acceptance dir.
type DoneMemberInfo struct {
	ID          string `json:"id"`
	DoneDir     string `json:"doneDir"`
	ActiveDir   string `json:"activeDir"`
	PromotedDir string `json:"promotedDir"`
}

// DoneValidateInput supplies the merged done-tree paths to deliveryutil.ValidateDoneTree (the JSON of
// `zn proof-cache validate-done --json`).
type DoneValidateInput struct {
	Root         string           `json:"root"`
	Project      string           `json:"project"`
	Home         string           `json:"home"`
	CheckResults bool             `json:"checkResults"`
	Raft         DoneRaftInfo     `json:"raft"`
	Members      []DoneMemberInfo `json:"members"`
}

var (
	treeHashSharedPins = []string{".luaurc", "rokit.toml", "scripts", "selene.toml", "stylua.toml", "zn"}
	trackerSubtrees    = map[string]bool{"issues": true, "rafts": true, "plans": true}
	trackerFiles       = map[string]bool{"tributaries.toml": true, "model-consent.md": true}
	znileTrackerFiles  = map[string]bool{
		".trackers/next":         true,
		".trackers/watch-passed": true,
		"z-nile/next":            true,
		"z-nile/watch-passed":    true,
	}
	diffTreeMetaRe = regexp.MustCompile(`^:(\d+) (\d+) [0-9a-f]+ [0-9a-f]+ ([A-Za-z])$`)
)

func touchesUnowned(paths []string, reg projects.Registry) bool {
	for _, p := range paths {
		owned := false
		for _, proj := range reg.Projects {
			if proj.Home != "." && (strings.HasPrefix(p, proj.Home+"/") || strings.HasPrefix(p, proj.Root+"/")) {
				owned = true
				break
			}
		}
		if !owned {
			return true
		}
	}
	return false
}

func isTrackerEntry(e lsEntry, roots []string) bool {
	if znileTrackerFiles[e.name] {
		return e.kind == "blob" && regularModes[e.mode]
	}
	for _, r := range roots {
		pfx := r + "/"
		if strings.HasPrefix(e.name, pfx) {
			rel := e.name[len(pfx):]
			if !strings.Contains(rel, "/") {
				if e.kind == "tree" && trackerSubtrees[rel] {
					return true
				}
				if e.kind == "blob" && regularModes[e.mode] && trackerFiles[rel] {
					return true
				}
			}
			return false
		}
	}
	return false
}

func blastPaths(raftProject string, reg projects.Registry, extra any, mounts []watchmap.Mount, mountsOK bool) []string {
	wholeRepo := false
	if raftProject == "" || raftProject == "z-nile" || !mountsOK {
		wholeRepo = true
	} else if rp, ok := reg.Named(raftProject); !ok || rp.Home == "." {
		wholeRepo = true
	}
	var extraList []string
	switch v := extra.(type) {
	case string:
		if v != "" {
			wholeRepo = true
		}
	case []string:
		extraList = v
		for _, n := range v {
			if ep, ok := reg.Named(n); n == "z-nile" || !ok || ep.Home == "." {
				wholeRepo = true
				break
			}
		}
	}
	seen := make(map[string]bool)
	out := make([]string, 0)
	add := func(p string) {
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	addProj := func(p projects.Project) {
		if p.Home == "." {
			return
		}
		rootInHome := strings.HasPrefix(p.Root, p.Home+"/")
		if p.Name == "z-nile" {
			add("z-nile/")
			if rootInHome {
				add(p.Root + "/")
			}
		} else if rootInHome {
			add(p.Home + "/")
			add(p.Root + "/")
		} else {
			add(p.Home)
		}
	}
	addUnified := func() {
		hasU := false
		for _, p := range reg.Projects {
			if strings.HasPrefix(p.Root, ".trackers/") {
				hasU = true
				add(p.Root + "/")
			}
		}
		if hasU {
			add(".trackers/")
		}
	}
	znProj, hasZn := reg.Named("z-nile")
	if wholeRepo {
		add(".")
		add("z-nile/")
		if !hasZn || strings.HasPrefix(znProj.Root, "z-nile/") {
			add("z-nile/.tracker/")
		}
		for _, p := range reg.Projects {
			addProj(p)
		}
		addUnified()
		sort.Strings(out)
		return out
	}
	homes := map[string]bool{}
	for _, n := range watchmap.MountedHomes(append([]string{raftProject}, extraList...), mounts) {
		homes[n] = true // a home that mounts another's folders, or whose folders another mounts, goes with it (c0648)
	}
	if homes["arcade"] {
		for _, p := range reg.Projects {
			if p.Name != "z-nile" && p.Home != "." {
				homes[p.Name] = true
			}
		}
	} else if _, hasA := reg.Named("arcade"); hasA {
		homes["arcade"] = true
	}
	for _, pin := range treeHashSharedPins {
		add(pin)
	}
	add("z-nile/")
	if !hasZn || strings.HasPrefix(znProj.Root, "z-nile/") {
		add("z-nile/.tracker/")
	}
	for n := range homes {
		if p, ok := reg.Named(n); ok {
			addProj(p)
		}
	}
	addUnified()
	if !homes["pickman"] {
		if _, hasP := reg.Named("pickman"); hasP {
			add("pickman/tests/meta/architecture.spec.luau")
		}
	}
	sort.Strings(out)
	return out
}

func blastDigestRaw(entries []lsEntry, roots []string) (string, bool) {
	byName := make(map[string]string, len(entries))
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !isTrackerEntry(e, roots) {
			if _, ok := byName[e.name]; !ok {
				names = append(names, e.name)
			}
			byName[e.name] = e.mode + " " + e.kind + " " + e.sha + "\t" + e.name
		}
	}
	if len(names) == 0 {
		return "", false
	}
	sort.Strings(names)
	lines := make([]string, len(names))
	for i, n := range names {
		lines[i] = byName[n]
	}
	return strings.Join(lines, "\x00"), true
}

func isTrackerFilePath(path string, roots []string) bool {
	if znileTrackerFiles[path] {
		return true
	}
	for _, r := range roots {
		pfx := r + "/"
		if strings.HasPrefix(path, pfx) {
			rel := path[len(pfx):]
			if strings.HasPrefix(rel, "issues/") || strings.HasPrefix(rel, "rafts/") || strings.HasPrefix(rel, "plans/") ||
				rel == "tributaries.toml" || rel == "model-consent.md" {
				return true
			}
		}
	}
	return false
}

func verifyPromotedPair(ctx context.Context, root string, environ []string, landSHA, stagedTree, activeDir, promotedDir string, allowSynthWatch bool) bool {
	if activeDir == "" {
		return promotedDir == ""
	}
	srcOut, _, sCode, sErr := gitRun(ctx, root, environ, "ls-tree", "-r", "-z", landSHA, "--", activeDir+"/acceptance")
	if sErr != nil || sCode != 0 {
		return false
	}
	srcEnts, ok := parseLsTree(srcOut)
	if !ok {
		return false
	}
	srcMap := make(map[string]lsEntry, len(srcEnts))
	srcPfx := activeDir + "/acceptance/"
	hasSpecLuau := false
	hasWatch := false
	for _, e := range srcEnts {
		if !regularModes[e.mode] || e.kind != "blob" || !strings.HasPrefix(e.name, srcPfx) {
			return false
		}
		rel := e.name[len(srcPfx):]
		srcMap[rel] = e
		if !strings.Contains(rel, "/") && strings.HasSuffix(rel, ".spec.luau") {
			hasSpecLuau = true
		}
		if rel == "watch.txt" {
			hasWatch = true
		}
	}
	if len(srcMap) == 0 {
		if promotedDir != "" {
			dstOut, _, dCode, dErr := gitRun(ctx, root, environ, "ls-tree", "-r", "-z", stagedTree, "--", promotedDir)
			if dErr != nil || dCode != 0 || dstOut != "" {
				return false
			}
		}
		return true
	}
	if promotedDir == "" {
		return false
	}
	dstOut, _, dCode, dErr := gitRun(ctx, root, environ, "ls-tree", "-r", "-z", stagedTree, "--", promotedDir)
	if dErr != nil || dCode != 0 {
		return false
	}
	dstEnts, ok := parseLsTree(dstOut)
	if !ok {
		return false
	}
	allowExtraWatch := allowSynthWatch && hasSpecLuau && !hasWatch
	dstPfx := promotedDir + "/"
	matched := 0
	for _, e := range dstEnts {
		if !regularModes[e.mode] || e.kind != "blob" || !strings.HasPrefix(e.name, dstPfx) {
			return false
		}
		rel := e.name[len(dstPfx):]
		if want, exists := srcMap[rel]; exists {
			if want.mode != e.mode || want.sha != e.sha {
				return false
			}
			matched++
		} else if allowExtraWatch && rel == "watch.txt" {
			// Content and target checks for synthesized raft watch.txt are enforced by ValidateDoneTree.
		} else {
			return false
		}
	}
	return matched == len(srcMap)
}

// VerifyStagedDoneTree verifies 1-to-1 promoted blob parity and blast-radius equality between landSHA and staged tree.
func VerifyStagedDoneTree(ctx context.Context, root string, environ []string, landSHA, raftProject string, reg projects.Registry, extra any, raft DoneRaftInfo, members []DoneMemberInfo) bool {
	wtOut, _, wtCode, wtErr := gitRun(ctx, root, environ, "write-tree")
	if wtErr != nil || wtCode != 0 {
		return false
	}
	stagedTree := strings.TrimSpace(wtOut)
	if !hex40Re.MatchString(stagedTree) {
		return false
	}
	promotedPrefixes := make(map[string]bool, len(members)+1)
	if raft.ActiveDir != "" || raft.PromotedDir != "" {
		if raft.PromotedDir != "" {
			promotedPrefixes[raft.PromotedDir+"/"] = true
		}
		if !verifyPromotedPair(ctx, root, environ, landSHA, stagedTree, raft.ActiveDir, raft.PromotedDir, true) {
			return false
		}
	}
	for _, m := range members {
		if m.PromotedDir != "" {
			promotedPrefixes[m.PromotedDir+"/"] = true
		}
		if !verifyPromotedPair(ctx, root, environ, landSHA, stagedTree, m.ActiveDir, m.PromotedDir, false) {
			return false
		}
	}

	mounts, mErr := watchmap.Mounts(watchmap.RevReader(ctx, root, environ, landSHA), reg)
	bp := blastPaths(raftProject, reg, extra, mounts, mErr == nil)
	diffArgs := append([]string{"diff-tree", "-r", "--no-renames", "--raw", "-z", landSHA, stagedTree, "--"}, bp...)
	diffOut, _, code, err := gitRun(ctx, root, environ, diffArgs...)
	if err != nil || code != 0 {
		return false
	}
	if diffOut == "" {
		return true
	}
	roots := reg.Roots()
	parts := strings.Split(diffOut, "\x00")
	for i := 0; i < len(parts); {
		meta := parts[i]
		if meta == "" {
			i++
			continue
		}
		if i+1 >= len(parts) || parts[i+1] == "" {
			return false
		}
		path := parts[i+1]
		i += 2
		m := diffTreeMetaRe.FindStringSubmatch(meta)
		if m == nil {
			return false
		}
		newMode, status := m[2], m[3]
		inProm := false
		for pfx := range promotedPrefixes {
			if strings.HasPrefix(path, pfx) {
				inProm = true
				break
			}
		}
		if inProm {
			if status != "A" || !regularModes[newMode] {
				return false
			}
		} else if isTrackerFilePath(path, roots) {
			if status != "D" && !regularModes[newMode] {
				return false
			}
		} else {
			return false
		}
	}
	return true
}

// LuneRunner runs `lune` with args in dir and environ, and returns its stdout, stderr and exit code (err only when it
// could not start). DoneRulesInTree takes one so a test can stand in for Lune.
type LuneRunner func(ctx context.Context, dir string, environ []string, args ...string) (stdout, stderr string, code int, err error)

// RunLune is the LuneRunner that runs the real `lune` found on environ's PATH.
func RunLune(ctx context.Context, dir string, environ []string, args ...string) (string, string, int, error) {
	luneBin := "lune"
	for _, kv := range environ {
		if pathVal, ok := strings.CutPrefix(kv, "PATH="); ok {
			for _, d := range filepath.SplitList(pathVal) {
				if d == "" {
					continue
				}
				cand := filepath.Join(d, "lune")
				if fi, err := os.Stat(cand); err == nil && !fi.IsDir() && fi.Mode()&0o111 != 0 {
					luneBin = cand
					break
				}
			}
			break
		}
	}
	cmd := exec.CommandContext(ctx, luneBin, args...)
	cmd.Dir = dir
	if environ != nil {
		cmd.Env = environ
	}
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	err := cmd.Run()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return out.String(), errBuf.String(), ee.ExitCode(), nil
		}
		return out.String(), errBuf.String(), 1, err
	}
	return out.String(), errBuf.String(), 0, nil
}

// DoneRuleFile is one text the done tree's check hands the test harness's rule owners: the fence's banned names and
// identities (Fence) and, for a Luau file, graph's requires (Requires). Path is root-relative; the harness never opens
// it, Go read it.
type DoneRuleFile struct {
	Path     string `json:"path"`
	Text     string `json:"text"`
	Fence    bool   `json:"fence"`
	Requires bool   `json:"requires"`
}

// DoneRuleInput is the JSON of `lune run z-nile/tests/validate-done --json <file>`: the tree's root (relative to the
// folder the harness runs in), the registry's tracker roots (the fence's exempt files follow them) and the texts.
type DoneRuleInput struct {
	Root  string         `json:"root"`
	Roots []string       `json:"roots"`
	Files []DoneRuleFile `json:"files"`
}

// luauList is a JSON list of strings that Lune may write as {} when it is empty.
type luauList []string

// UnmarshalJSON reads a list of strings, or an empty object as the empty list.
func (l *luauList) UnmarshalJSON(raw []byte) error {
	if strings.TrimSpace(string(raw)) == "{}" {
		*l = nil
		return nil
	}
	var out []string
	if err := json.Unmarshal(raw, &out); err != nil {
		return err
	}
	*l = out
	return nil
}

// DoneRuleVerdict is what the rule owners say of one DoneRuleFile: the fence's problem lines, the requires that resolve
// to no file, and whether a require is not a string literal.
type DoneRuleVerdict struct {
	Fence      luauList `json:"fence"`
	Unresolved luauList `json:"unresolved"`
	Dynamic    bool     `json:"dynamic"`
}

// verdictList is a JSON list of verdicts that Lune may write as {} when it is empty.
type verdictList []DoneRuleVerdict

// UnmarshalJSON reads a list of verdicts, or an empty object as the empty list.
func (l *verdictList) UnmarshalJSON(raw []byte) error {
	if strings.TrimSpace(string(raw)) == "{}" {
		*l = nil
		return nil
	}
	var out []DoneRuleVerdict
	if err := json.Unmarshal(raw, &out); err != nil {
		return err
	}
	*l = out
	return nil
}

// DoneRuleFacts is validate-done's answer: one verdict per file, in the order asked, and the .cache folders specs
// may share (cachepaths.SHARED_BY_DESIGN).
type DoneRuleFacts struct {
	Files           verdictList `json:"files"`
	SharedCacheDirs luauList    `json:"sharedCacheDirs"`
}

// DoneRulesInTree asks the rules of the done tree's check whose owners are the test harness's Luau modules (the
// fence's z-nile/tests/lib/fencerules.luau, cachepaths' shared folders, graph's requires) about the texts in input, by
// running `lune run z-nile/tests/validate-done --json <file>` in dir, so each rule is evaluated from its owner in the
// tree being checked (R0310 final-review-001 F3, F5). Everything else the check does is Go's
// (deliveryutil.ValidateDoneTree; owner ruling on R0319 final-review-001 F6, c0524 G22). Any failure is an error: the
// caller fails closed. run nil means RunLune.
func DoneRulesInTree(ctx context.Context, dir string, environ []string, input DoneRuleInput, run LuneRunner) (DoneRuleFacts, error) {
	if run == nil {
		run = RunLune
	}
	body, err := json.Marshal(input)
	if err != nil {
		return DoneRuleFacts{}, errors.New("validate-done: " + err.Error())
	}
	f, err := os.CreateTemp("", "zn-validate-done.*.json")
	if err != nil {
		return DoneRuleFacts{}, errors.New("validate-done: " + err.Error())
	}
	path := f.Name()
	defer os.Remove(path)
	if _, werr := f.Write(body); werr != nil {
		f.Close()
		return DoneRuleFacts{}, errors.New("validate-done: " + werr.Error())
	}
	if cerr := f.Close(); cerr != nil {
		return DoneRuleFacts{}, errors.New("validate-done: " + cerr.Error())
	}
	stdout, stderr, code, err := run(ctx, dir, environ, "run", "z-nile/tests/validate-done", "--json", path)
	if err != nil {
		return DoneRuleFacts{}, errors.New(strings.TrimSpace("validate-done could not run: " + err.Error() + "\n" + stderr))
	}
	if code != 0 {
		return DoneRuleFacts{}, fmt.Errorf("validate-done exited %d: %s", code, strings.TrimSpace(stdout+"\n"+stderr))
	}
	var facts DoneRuleFacts
	if err := json.Unmarshal([]byte(stdout), &facts); err != nil {
		return DoneRuleFacts{}, fmt.Errorf("validate-done answered no verdicts (%v): %s", err, strings.TrimSpace(stdout))
	}
	if len(facts.Files) != len(input.Files) {
		return DoneRuleFacts{}, fmt.Errorf("validate-done answered %d verdicts for %d files", len(facts.Files), len(input.Files))
	}
	return facts, nil
}
