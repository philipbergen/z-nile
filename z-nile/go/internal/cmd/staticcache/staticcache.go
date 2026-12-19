// Package staticcache is `zn static-cache <luau-targets|check|record>`, the adapter of the incremental stylua/selene
// planning and the per-home rojo/luau-lsp static pass cache (c0614): the git reads, the disk and the tools' versions
// around the pure internal/staticcache. It ports z-nile/static-cache.luau and the edge half of
// z-nile/lib/staticcache.luau.
package staticcache

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/gitx"
	"znile/internal/projects"
	sc "znile/internal/staticcache"
	"znile/internal/watchmap"
)

const usage = "usage:\n" +
	"  zn static-cache luau-targets --mode <mode> [--base <ref>] --dirs <d1>...\n" +
	"  zn static-cache check --kind <roblox|build|lune> --home <h> [--project-file <f>] [--defs <path>]\n" +
	"  zn static-cache record --kind <roblox|build|lune> --home <h> [--project-file <f>] --key <hex64>"

// maxDefsBytes caps the Roblox defs file and rokit.toml the key reads.
const maxDefsBytes = 4194304

type usageError string

// Error is the refusal's message.
func (u usageError) Error() string { return string(u) }

// Run prints the stylua and selene targets of a gate run (luau-targets), a home's cache verdict (check: `HIT <key>`,
// `MISS <key>`, or `MISS` when no key can be made) or records a pass (record). Usage problems exit 2; everything else
// exits 0, a cache that cannot answer being a miss.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	e := env.Normalized()
	if len(args) > 0 && args[0] == "--" {
		args = args[1:]
	}
	var err error
	switch {
	case len(args) == 0:
		err = usageError("missing subcommand")
	case args[0] == "luau-targets":
		err = luauTargets(ctx, e, args[1:])
	case args[0] == "check" || args[0] == "record":
		err = checkOrRecord(ctx, e, args[0], args[1:])
	default:
		err = usageError("unknown subcommand " + args[0])
	}
	if err != nil {
		fmt.Fprintf(e.Stderr, "static-cache: %s\n%s\n", err, usage)
		return 2
	}
	return 0
}

// flagValue is the value after args[i], or a usage error naming the flag.
func flagValue(args []string, i int) (string, error) {
	if i+1 >= len(args) {
		return "", usageError("missing value for " + args[i])
	}
	return args[i+1], nil
}

func luauTargets(ctx context.Context, e guardutil.Env, args []string) error {
	mode, haveMode, base := "", false, ""
	dirs := []string{}
	inDirs := false
	for i := 0; i < len(args); {
		a := args[i]
		if inDirs {
			if !strings.HasPrefix(a, "--") {
				dirs = append(dirs, a)
				i++
				continue
			}
			inDirs = false
		}
		switch a {
		case "--mode", "--base":
			v, err := flagValue(args, i)
			if err != nil {
				return err
			}
			if a == "--mode" {
				mode, haveMode = v, true
			} else {
				base = v
			}
			i += 2
		case "--dirs":
			inDirs = true
			i++
		default:
			return usageError("unknown flag " + a)
		}
	}
	if !haveMode || len(dirs) == 0 {
		return usageError("luau-targets requires --mode and --dirs")
	}
	in := gatherLuauInputs(ctx, e, base, dirs)
	in.Mode = mode
	plan := sc.PlanLuau(in)
	emit := func(tool string, scope sc.ToolScope) {
		if len(scope.Targets) == 0 {
			fmt.Fprintf(e.Stdout, "%s\tempty\n", tool)
			return
		}
		label := "files"
		if scope.Full {
			label = "full"
		}
		for _, target := range scope.Targets {
			fmt.Fprintf(e.Stdout, "%s\t%s\t%s\n", tool, label, target)
		}
	}
	emit("stylua", plan.Stylua)
	emit("selene", plan.Selene)
	return nil
}

func checkOrRecord(ctx context.Context, e guardutil.Env, sub string, args []string) error {
	var kind, home, projectFile, defs, key string
	for i := 0; i < len(args); i += 2 {
		var dst *string
		switch args[i] {
		case "--kind":
			dst = &kind
		case "--home":
			dst = &home
		case "--project-file":
			dst = &projectFile
		case "--defs":
			dst = &defs
		case "--key":
			dst = &key
		default:
			return usageError("unknown flag " + args[i])
		}
		v, err := flagValue(args, i)
		if err != nil {
			return err
		}
		*dst = v
	}
	if kind != "roblox" && kind != "build" && kind != "lune" {
		return usageError("--kind must be roblox, build, or lune")
	}
	if home == "" {
		return usageError("missing --home")
	}
	dir := sc.CacheDir(guardutil.EnvMap(e.Environ))
	if sub == "record" {
		if !sc.IsHex64(key) {
			return usageError("record requires 64-hex --key")
		}
		if dir != "" {
			// a pass that cannot be stored is only a later miss: the Luau form ignored it too
			_ = writePass(dir, key, kind, home, projectFile)
		}
		return nil
	}
	if dir == "" {
		fmt.Fprintln(e.Stdout, "MISS")
		return nil
	}
	versions, ok := toolVersions(ctx, e, kind)
	if !ok {
		fmt.Fprintln(e.Stdout, "MISS")
		return nil
	}
	k, ok := computeKey(ctx, e, kind, home, projectFile, defs, versions)
	if !ok {
		fmt.Fprintln(e.Stdout, "MISS")
		return nil
	}
	if readHit(dir, k, kind, home, projectFile) {
		fmt.Fprintf(e.Stdout, "HIT %s\n", k)
	} else {
		fmt.Fprintf(e.Stdout, "MISS %s\n", k)
	}
	return nil
}

// git runs git in root with stdin and reports its stdout and whether it exited 0.
func git(ctx context.Context, e guardutil.Env, stdin string, args ...string) (string, bool) {
	cmd, err := stateutil.CommandInEnv(ctx, e.RepoRoot, e.Environ, "git", args...)
	if err != nil {
		return "", false
	}
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = io.Discard
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	if err := cmd.Run(); err != nil {
		return out.String(), false
	}
	return out.String(), true
}

func gatherLuauInputs(ctx context.Context, e guardutil.Env, base string, dirs []string) sc.LuauPlanInput {
	noGit := sc.LuauPlanInput{Mode: "affected", GitOK: false, LuauDirs: dirs}
	inside, okIn := git(ctx, e, "", "rev-parse", "--is-inside-work-tree")
	_, okHead := git(ctx, e, "", "rev-parse", "--verify", "-q", "HEAD")
	if !okIn || strings.TrimSpace(inside) != "true" || !okHead {
		return noGit
	}
	ref := base
	if ref == "" {
		ref = "main"
		if _, ok := git(ctx, e, "", "rev-parse", "--verify", "-q", "origin/main"); ok {
			ref = "origin/main"
		}
	}
	mb, okMB := git(ctx, e, "", "merge-base", "HEAD", ref)
	mergeBase := strings.TrimSpace(mb)
	if !okMB || mergeBase == "" {
		return noGit
	}
	changed := watchmap.ChangedFiles(ctx, e.RepoRoot, e.Environ, ref)
	existing := map[string]bool{}
	symlinks := map[string]bool{}
	regular := []string{}
	for _, f := range sc.LuauCandidates(changed, dirs) {
		switch info := inspect(e.RepoRoot, f); info.kind {
		case "file":
			existing[f] = true
			regular = append(regular, f)
		case "symlink":
			existing[f] = true
			symlinks[f] = true
		}
	}
	in := sc.LuauPlanInput{Mode: "affected", GitOK: true, ChangedFiles: changed, LuauDirs: dirs, ExistingFiles: existing, SymlinkFiles: symlinks}
	if len(regular) > 0 && len(regular) <= sc.MaxIncrementalFiles {
		ls, okLs := git(ctx, e, "", append([]string{"ls-tree", "-z", mergeBase, "--"}, regular...)...)
		work, okWork := hashRegularFiles(ctx, e, regular)
		if okLs && okWork {
			if entries, ok := sc.ParseLsTree(ls); ok {
				baseBlobs := map[string]string{}
				for _, te := range entries {
					baseBlobs[te.Name] = te.SHA
				}
				in.BaseBlobs, in.WorkBlobs = baseBlobs, work
			}
		}
	}
	return in
}

// diskInfo is one path's lstat: kind is file, symlink, dir, missing, other or error (an unreadable link).
type diskInfo struct {
	kind, mode, target string
}

// inspect lstats root/rel without following a link; any lstat failure reads as missing, as the Luau form's did.
func inspect(root, rel string) diskInfo {
	full := root + "/" + rel
	st, err := os.Lstat(full)
	if err != nil {
		return diskInfo{kind: "missing"}
	}
	switch m := st.Mode(); {
	case m&os.ModeSymlink != 0:
		target, err := os.Readlink(full)
		if err != nil {
			return diskInfo{kind: "error"}
		}
		return diskInfo{kind: "symlink", mode: "120000", target: target}
	case m.IsDir():
		return diskInfo{kind: "dir"}
	case m.IsRegular():
		if m.Perm()&0o111 != 0 {
			return diskInfo{kind: "file", mode: "100755"}
		}
		return diskInfo{kind: "file", mode: "100644"}
	}
	return diskInfo{kind: "other"}
}

// hashRegularFiles is git's blob id of each working-tree file, through git's own filters.
func hashRegularFiles(ctx context.Context, e guardutil.Env, paths []string) (map[string]string, bool) {
	out := map[string]string{}
	plain := []string{}
	for _, p := range paths {
		if strings.Contains(p, "\n") {
			raw, ok := git(ctx, e, "", "hash-object", "--", p)
			h := strings.TrimSpace(raw)
			if !ok || h == "" || strings.Trim(h, "0123456789abcdefABCDEF") != "" {
				return nil, false
			}
			out[p] = h
		} else {
			plain = append(plain, p)
		}
	}
	if len(plain) == 0 {
		return out, true
	}
	raw, ok := git(ctx, e, strings.Join(plain, "\n")+"\n", "hash-object", "--stdin-paths")
	if !ok {
		return nil, false
	}
	hashes := strings.FieldsFunc(raw, func(r rune) bool { return r == '\n' || r == '\r' })
	if len(hashes) != len(plain) {
		return nil, false
	}
	for i, p := range plain {
		out[p] = hashes[i]
	}
	return out, true
}

// readRegularSHA256 is the sha256 of a regular, non-empty file of at most maxDefsBytes, opened without following a link.
func readRegularSHA256(path string) (string, bool) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return "", false
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() <= 0 || st.Size() > maxDefsBytes {
		return "", false
	}
	raw, err := io.ReadAll(io.LimitReader(f, maxDefsBytes+1))
	if err != nil || len(raw) == 0 || len(raw) > maxDefsBytes {
		return "", false
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), true
}

// toolVersions is rokit.toml's digest ("" when it is missing) and the `--version` of each tool kind runs.
func toolVersions(ctx context.Context, e guardutil.Env, kind string) (map[string]string, bool) {
	versions := map[string]string{"rokit_sha": ""}
	switch info := inspect(e.RepoRoot, "rokit.toml"); info.kind {
	case "file":
		sum, ok := readRegularSHA256(e.RepoRoot + "/rokit.toml")
		if !ok {
			return nil, false
		}
		versions["rokit_sha"] = sum
	case "missing":
	default:
		return nil, false
	}
	need := []struct{ key, cmd string }{}
	if kind == "roblox" || kind == "build" {
		need = append(need, struct{ key, cmd string }{"rojo", "rojo"})
	}
	if kind == "roblox" || kind == "lune" {
		need = append(need, struct{ key, cmd string }{"luau_lsp", "luau-lsp"})
	}
	if kind == "lune" {
		need = append(need, struct{ key, cmd string }{"lune", "lune"})
	}
	for _, n := range need {
		cmd, err := stateutil.CommandInEnv(ctx, e.RepoRoot, e.Environ, n.cmd, "--version")
		if err != nil {
			return nil, false
		}
		var out bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, io.Discard
		if err := cmd.Run(); err != nil {
			return nil, false
		}
		v := strings.TrimSpace(out.String())
		if v == "" {
			return nil, false
		}
		versions[n.key] = v
	}
	return versions, true
}

// computeKey reads HEAD's tree and the dirty overlay of kind's input paths, the defs for roblox and the registry for
// the root home, and hashes them; false when any read fails or the tree holds what no key can stand for.
func computeKey(ctx context.Context, e guardutil.Env, kind, home, projectFile, defs string, versions map[string]string) (string, bool) {
	root := e.RepoRoot
	if _, ok := git(ctx, e, "", "rev-parse", "--verify", "-q", "HEAD"); !ok {
		return "", false
	}
	st, err := os.Stat(root + "/arcade")
	var mounted []string
	if kind == "roblox" || kind == "build" {
		reg, regErr := projects.Load(root)
		if regErr != nil {
			reg = projects.Registry{} // a tree without the registry has no registered home to mount, as before
		}
		mounts, mErr := watchmap.Mounts(watchmap.FileReader(root), reg)
		if mErr != nil {
			return "", false // a place that does not read has no key: the stage runs
		}
		file, inHome := "", true // roblox: every place of the home
		if kind == "build" {
			file, inHome = strings.CutPrefix(projectFile, home+"/")
		}
		for _, p := range reg.Projects {
			if p.Home == home && inHome {
				mounted = watchmap.MountedFolders(mounts, p.Name, file)
			}
		}
	}
	paths := sc.InputPaths(kind, home, err == nil && st.IsDir(), mounted)
	treeRaw, ok := git(ctx, e, "", append([]string{"ls-tree", "-r", "-z", "HEAD", "--"}, paths...)...)
	if !ok {
		return "", false
	}
	tree, ok := sc.ParseLsTree(treeRaw)
	if !ok {
		return "", false
	}
	statusRaw, ok := git(ctx, e, "", append([]string{"status", "--porcelain=v1", "-z", "--untracked-files=all", "--"}, paths...)...)
	if !ok {
		return "", false
	}
	status := sc.ParseStatus(statusRaw)
	if sc.Conflicted(status) {
		return "", false
	}
	// rojo and luau-lsp read the working tree, not the index: the overlay is the disk's state of every dirty path
	dirty, dirtyPaths := sc.DirtyOverlay(status)
	infos := make(map[string]diskInfo, len(dirtyPaths))
	regular := []string{}
	for _, p := range dirtyPaths {
		info := inspect(root, p)
		if info.kind == "dir" || info.kind == "other" || info.kind == "error" {
			return "", false
		}
		infos[p] = info
		if info.kind == "file" {
			regular = append(regular, p)
		}
	}
	hashes, ok := hashRegularFiles(ctx, e, regular)
	if !ok {
		return "", false
	}
	for _, p := range dirtyPaths {
		switch info := infos[p]; info.kind {
		case "missing":
			dirty = append(dirty, sc.DirtyEntry{Path: p, Kind: "missing"})
		case "symlink":
			dirty = append(dirty, sc.DirtyEntry{Path: p, Kind: "symlink", Mode: "120000", Hash: sc.GitBlobSHA1([]byte(info.target))})
		case "file":
			h, ok := hashes[p]
			if !ok {
				return "", false
			}
			dirty = append(dirty, sc.DirtyEntry{Path: p, Kind: "file", Mode: info.mode, Hash: h})
		}
	}
	in := sc.HomeKeyInput{Kind: kind, Home: home, ProjectFile: projectFile, TreeEntries: tree, DirtyRead: true, DirtyEntries: dirty, ToolVersions: versions, Mounted: mounted}
	if kind == "roblox" {
		resolved := defs
		if resolved == "" {
			resolved = ".cache/globalTypes.d.luau"
		}
		if !strings.HasPrefix(resolved, "/") {
			resolved = root + "/" + resolved
		}
		sum, ok := readRegularSHA256(resolved)
		if !ok {
			return "", false
		}
		in.GlobalTypesSHA = sum
	}
	if reg, err := projects.Load(root); err == nil {
		in.HomesRead = true
		for _, p := range reg.Projects {
			in.RegisteredHomes = append(in.RegisteredHomes, p.Home)
		}
	} else if home == "." {
		return "", false
	}
	return sc.HomeKey(in)
}

// parent strips dir's last `/name`, leaving dir as it is when nothing follows its last slash (Perl's
// s{/[^/]+$}{}, which the Luau form ran).
func parent(dir string) string {
	i := strings.LastIndexByte(dir, '/')
	if i < 0 || i == len(dir)-1 {
		return dir
	}
	return dir[:i]
}

func skipAncestor(d string) bool { return d == "" || d == "/tmp" || d == "/var" }

func realDir(path string) bool {
	st, err := os.Lstat(path)
	return err == nil && st.Mode()&os.ModeSymlink == 0 && st.IsDir()
}

// ancestors is dir with its parent and grandparent, never "", /tmp or /var (macOS's own links).
func ancestors(dir string) []string {
	check := []string{dir}
	if p1 := parent(dir); !skipAncestor(p1) {
		check = append([]string{p1}, check...)
		if p2 := parent(p1); !skipAncestor(p2) {
			check = append([]string{p2}, check...)
		}
	}
	return check
}

// dirSafe reports whether dir is a real directory (no link) and so is every folder from stopAt down to it, or, with no
// stopAt, its parent and grandparent.
func dirSafe(dir, stopAt string) bool {
	if dir == "" {
		return false
	}
	dir = strings.TrimRight(dir, "/")
	if stopAt == "" {
		for _, d := range ancestors(dir) {
			if !realDir(d) {
				return false
			}
		}
		return true
	}
	stopAt = strings.TrimRight(stopAt, "/")
	if dir != stopAt && !strings.HasPrefix(dir, stopAt+"/") {
		return false
	}
	if !realDir(stopAt) {
		return false
	}
	cur := stopAt
	for _, seg := range strings.Split(strings.TrimPrefix(dir[len(stopAt):], "/"), "/") {
		if seg == "" {
			continue
		}
		cur += "/" + seg
		if !realDir(cur) {
			return false
		}
	}
	return true
}

// readHit reports whether dir holds a valid passing receipt of key for kind, home and projectFile, read without
// following a link or creating anything.
func readHit(dir, key, kind, home, projectFile string) bool {
	if dir == "" || !sc.IsHex64(key) {
		return false
	}
	dir = strings.TrimRight(dir, "/")
	if !dirSafe(dir, "") {
		return false
	}
	f, err := os.OpenFile(dir+"/"+key+".json", os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return false
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() <= 0 || st.Size() > sc.MaxReceiptBytes {
		return false
	}
	raw, err := io.ReadAll(io.LimitReader(f, sc.MaxReceiptBytes+1))
	if err != nil {
		return false
	}
	_, ok := sc.ValidateReceipt(raw, key, kind, home, projectFile)
	return ok
}

// ensureDirs makes dir and its two parents as private real directories, refusing any that is a link or a file; the
// great-grandparent is made when missing and not checked.
func ensureDirs(dir string) bool {
	p1 := parent(dir)
	p2 := parent(p1)
	if p3 := parent(p2); p3 != "" {
		if st, err := os.Stat(p3); err != nil || !st.IsDir() {
			// a failure here shows below, when p2 cannot be made
			_ = os.Mkdir(p3, 0o700)
		}
	}
	for _, d := range []string{p2, p1, dir} {
		if skipAncestor(d) {
			continue
		}
		if st, err := os.Lstat(d); err == nil {
			if st.Mode()&os.ModeSymlink != 0 || !st.IsDir() {
				return false
			}
			continue
		}
		if err := os.Mkdir(d, 0o700); err != nil && !realDir(d) {
			return false
		}
		if !realDir(d) {
			return false
		}
	}
	return true
}

// writePass stores a passing receipt as dir/<key>.json: a private file made fresh beside it without following a link,
// then renamed into place.
func writePass(dir, key, kind, home, projectFile string) bool {
	if dir == "" || !sc.IsHex64(key) {
		return false
	}
	payload := sc.EncodeReceipt(key, kind, home, projectFile)
	if len(payload) == 0 || len(payload) > sc.MaxReceiptBytes {
		return false
	}
	dir = strings.TrimRight(dir, "/")
	if !ensureDirs(dir) {
		return false
	}
	var rnd [8]byte
	if _, err := rand.Read(rnd[:]); err != nil {
		return false
	}
	tmp := filepath.Join(dir, "."+key+"."+strconv.Itoa(os.Getpid())+"."+hex.EncodeToString(rnd[:])+".tmp")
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
	if err := os.Rename(tmp, filepath.Join(dir, key+".json")); err != nil {
		_ = os.Remove(tmp)
		return false
	}
	return true
}
