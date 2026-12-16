package proofcache

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strings"

	"znile/internal/projects"
)

// DoneRaftInfo describes a raft moving from active/ to done/.
type DoneRaftInfo struct {
	ID        string `json:"id"`
	DoneDir   string `json:"doneDir"`
	ActiveDir string `json:"activeDir"`
}

// DoneMemberInfo describes one raft member moving from active/ to done/ with optional promoted acceptance dir.
type DoneMemberInfo struct {
	ID          string `json:"id"`
	DoneDir     string `json:"doneDir"`
	ActiveDir   string `json:"activeDir"`
	PromotedDir string `json:"promotedDir"`
}

// DoneValidateInput supplies the merged done-tree paths to ValidateDoneInTree (the JSON of validate-done --json).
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
	trackerSubtrees    = map[string]bool{"issues": true, "rafts": true}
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

func blastPaths(raftProject string, reg projects.Registry, extra any) []string {
	wholeRepo := false
	if raftProject == "" || raftProject == "z-nile" {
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
	homes := map[string]bool{raftProject: true}
	for _, n := range extraList {
		homes[n] = true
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
			if strings.HasPrefix(rel, "issues/") || strings.HasPrefix(rel, "rafts/") ||
				rel == "tributaries.toml" || rel == "model-consent.md" {
				return true
			}
		}
	}
	return false
}

// VerifyStagedDoneTree verifies 1-to-1 promoted blob parity and blast-radius equality between landSHA and staged tree.
func VerifyStagedDoneTree(ctx context.Context, root string, environ []string, landSHA, raftProject string, reg projects.Registry, extra any, members []DoneMemberInfo) bool {
	wtOut, _, wtCode, wtErr := gitRun(ctx, root, environ, "write-tree")
	if wtErr != nil || wtCode != 0 {
		return false
	}
	stagedTree := strings.TrimSpace(wtOut)
	if !hex40Re.MatchString(stagedTree) {
		return false
	}
	promotedPrefixes := make(map[string]bool, len(members))
	for _, m := range members {
		if m.PromotedDir != "" {
			promotedPrefixes[m.PromotedDir+"/"] = true
		}
		srcOut, _, sCode, sErr := gitRun(ctx, root, environ, "ls-tree", "-r", "-z", landSHA, "--", m.ActiveDir+"/acceptance")
		if sErr != nil || sCode != 0 {
			return false
		}
		srcEnts, ok := parseLsTree(srcOut)
		if !ok {
			return false
		}
		srcMap := make(map[string]lsEntry, len(srcEnts))
		srcPfx := m.ActiveDir + "/acceptance/"
		for _, e := range srcEnts {
			if !regularModes[e.mode] || e.kind != "blob" || !strings.HasPrefix(e.name, srcPfx) {
				return false
			}
			srcMap[e.name[len(srcPfx):]] = e
		}
		if len(srcMap) == 0 {
			if m.PromotedDir != "" {
				dstOut, _, dCode, dErr := gitRun(ctx, root, environ, "ls-tree", "-r", "-z", stagedTree, "--", m.PromotedDir)
				if dErr != nil || dCode != 0 || dstOut != "" {
					return false
				}
			}
			continue
		}
		if m.PromotedDir == "" {
			return false
		}
		dstOut, _, dCode, dErr := gitRun(ctx, root, environ, "ls-tree", "-r", "-z", stagedTree, "--", m.PromotedDir)
		if dErr != nil || dCode != 0 {
			return false
		}
		dstEnts, ok := parseLsTree(dstOut)
		if !ok || len(dstEnts) != len(srcMap) {
			return false
		}
		dstPfx := m.PromotedDir + "/"
		for _, e := range dstEnts {
			if !regularModes[e.mode] || e.kind != "blob" || !strings.HasPrefix(e.name, dstPfx) {
				return false
			}
			want, exists := srcMap[e.name[len(dstPfx):]]
			if !exists || want.mode != e.mode || want.sha != e.sha {
				return false
			}
		}
	}

	bp := blastPaths(raftProject, reg, extra)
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
// could not start). ValidateDoneInTree takes one so a test can stand in for Lune.
type LuneRunner func(ctx context.Context, dir string, environ []string, args ...string) (stdout, stderr string, code int, err error)

// RunLune is the LuneRunner that runs the real `lune` found on environ's PATH.
func RunLune(ctx context.Context, dir string, environ []string, args ...string) (string, string, int, error) {
	cmd := exec.CommandContext(ctx, "lune", args...)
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

// ValidateDoneInTree runs the done tree's static check, `lune run z-nile/proof-cache -- validate-done --json <file>`,
// from root, so the rules it applies are the tree's own, evaluated from their owners (the fence's
// z-nile/tests/lib/fencerules.luau, cachepaths' shared folders, graph's requires): one reader, in Luau, until the
// cutover ports the guards themselves (R0310 final-review-001 F3, F5). It reports whether the check passed and what
// it said; a check that cannot run fails closed. run nil means RunLune.
func ValidateDoneInTree(ctx context.Context, root string, environ []string, input DoneValidateInput, run LuneRunner) (bool, string) {
	if run == nil {
		run = RunLune
	}
	body, err := json.Marshal(input)
	if err != nil {
		return false, "validate-done: " + err.Error()
	}
	f, err := os.CreateTemp("", "zn-validate-done.*.json")
	if err != nil {
		return false, "validate-done: " + err.Error()
	}
	path := f.Name()
	defer os.Remove(path)
	if _, werr := f.Write(body); werr != nil {
		f.Close()
		return false, "validate-done: " + werr.Error()
	}
	if cerr := f.Close(); cerr != nil {
		return false, "validate-done: " + cerr.Error()
	}
	stdout, stderr, code, err := run(ctx, root, environ, "run", "z-nile/proof-cache", "--", "validate-done", "--json", path)
	said := strings.TrimSpace(stdout + "\n" + stderr)
	if err != nil {
		return false, strings.TrimSpace("validate-done could not run: " + err.Error() + "\n" + said)
	}
	return code == 0, said
}
