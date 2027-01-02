package gocache

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"syscall"

	"znile/internal/goaffected"
)

// TestCacheVersion is the schema version stored in per-package Go test pass receipts.
const TestCacheVersion = 1

// MaxTestReceiptBytes caps the size of a per-package Go test pass receipt file.
const MaxTestReceiptBytes = 65536

// TestReceipt is the JSON payload persisted for a passing Go package test run.
type TestReceipt struct {
	Version int    `json:"version"`
	Key     string `json:"key"`
	Pkg     string `json:"pkg"`
	OK      bool   `json:"ok"`
}

// HashedFile records the normalized relative path, file mode, and SHA-256 digest of an input file.
type HashedFile struct {
	RelPath string
	Mode    uint32
	SHA256  string
}

// TestKeyInput holds the canonical inputs hashed into a per-package Go test cache key.
type TestKeyInput struct {
	Version      int
	ImportPath   string
	GoVersion    string
	Flags        string
	Env          []string
	ModuleFiles  []HashedFile
	PkgFiles     []HashedFile
	DepFiles     []HashedFile
	WatchedFiles []HashedFile
}

// PackagePlan reports whether one Go package's cached test result is a hit or miss.
type PackagePlan struct {
	Pattern    string
	ImportPath string
	Key        string
	Hit        bool
}

// IsValidTestKey reports whether key is a 64-digit lowercase hex SHA-256 digest.
func IsValidTestKey(key string) bool {
	if len(key) != 64 {
		return false
	}
	for i := 0; i < 64; i++ {
		if !isLowerHex(key[i]) {
			return false
		}
	}
	return true
}

// ResolveTestCacheDir resolves the per-package Go test pass cache directory from environ.
func ResolveTestCacheDir(environ []string) (string, bool) {
	if strings.TrimSpace(envLookup(environ, "ZN_GO_TEST_CACHE")) == "off" {
		return "", false
	}
	if v := strings.TrimSpace(envLookup(environ, "ZN_GO_TEST_CACHE_DIR")); v != "" {
		if !filepath.IsAbs(v) {
			return "", false
		}
		return filepath.Clean(v), true
	}
	if strings.TrimSpace(envLookup(environ, "PICKMAN_TEST_JAIL")) != "" {
		return "", false
	}
	if v := strings.TrimSpace(envLookup(environ, "XDG_CACHE_HOME")); v != "" && filepath.IsAbs(v) {
		return filepath.Join(filepath.Clean(v), "zn", "go-test-pass"), true
	}
	if v := strings.TrimSpace(envLookup(environ, "HOME")); v != "" && filepath.IsAbs(v) {
		return filepath.Join(filepath.Clean(v), ".cache", "zn", "go-test-pass"), true
	}
	return "", false
}

var trackedTestEnvKeys = map[string]bool{
	"GOOS":                true,
	"GOARCH":              true,
	"CGO_ENABLED":         true,
	"GOFLAGS":             true,
	"GOEXPERIMENT":        true,
	"GOTOOLCHAIN":         true,
	"PICKMAN_FENCE_SPECS": true,
	"PICKMAN_TEST_JAIL":   true,
	"ZN_LUAU_SPECS":       true,
	"ZN_SPEC_CACHE":       true,
	"ZN_PROOF_CACHE":      true,
	"ZN_STATIC_CACHE":     true,
	"ZN_TEST_POOL":        true,
}

// FilterTestEnv extracts and sorts deterministic test-affecting environment variables from environ.
func FilterTestEnv(environ []string) []string {
	vals := map[string]string{}
	for _, kv := range environ {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		if trackedTestEnvKeys[k] || strings.HasPrefix(k, "ZN_TEST_") {
			vals[k] = v
		}
	}
	if len(vals) == 0 {
		return nil
	}
	keys := make([]string, 0, len(vals))
	for k := range vals {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		out = append(out, k+"="+vals[k])
	}
	return out
}

// ComputeTestKey computes the deterministic 64-lowercase-hex SHA-256 key for in.
func ComputeTestKey(in TestKeyInput) string {
	h := sha256.New()
	writeField := func(tag, val string) {
		fmt.Fprintf(h, "%s:%d:%s\n", tag, len(val), val)
	}
	writeField("version", strconv.Itoa(in.Version))
	writeField("import", in.ImportPath)
	writeField("goversion", in.GoVersion)
	writeField("flags", strings.Join(strings.Fields(in.Flags), " "))

	envCopy := append([]string(nil), in.Env...)
	sort.Strings(envCopy)
	writeField("env-count", strconv.Itoa(len(envCopy)))
	for _, e := range envCopy {
		writeField("env", e)
	}

	writeFiles := func(tag string, files []HashedFile) {
		cp := append([]HashedFile(nil), files...)
		sort.Slice(cp, func(i, j int) bool {
			if cp[i].RelPath != cp[j].RelPath {
				return cp[i].RelPath < cp[j].RelPath
			}
			if cp[i].Mode != cp[j].Mode {
				return cp[i].Mode < cp[j].Mode
			}
			return cp[i].SHA256 < cp[j].SHA256
		})
		writeField(tag+"-count", strconv.Itoa(len(cp)))
		for _, f := range cp {
			writeField(tag, fmt.Sprintf("%s|%o|%s", f.RelPath, f.Mode, f.SHA256))
		}
	}

	writeFiles("mod", in.ModuleFiles)
	writeFiles("pkg", in.PkgFiles)
	writeFiles("dep", in.DepFiles)
	writeFiles("watch", in.WatchedFiles)
	return hex.EncodeToString(h.Sum(nil))
}

// ParseTestReceipt strictly parses and validates a JSON TestReceipt for wantKey and wantPkg.
func ParseTestReceipt(data []byte, wantKey, wantPkg string) (TestReceipt, error) {
	if len(data) == 0 || len(data) > MaxTestReceiptBytes {
		return TestReceipt{}, fmt.Errorf("receipt size %d out of range (1..%d)", len(data), MaxTestReceiptBytes)
	}
	if !IsValidTestKey(wantKey) {
		return TestReceipt{}, fmt.Errorf("invalid expected key %q", wantKey)
	}
	if strings.TrimSpace(wantPkg) == "" {
		return TestReceipt{}, errors.New("expected package is empty")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var r TestReceipt
	if err := dec.Decode(&r); err != nil {
		return TestReceipt{}, fmt.Errorf("decode receipt: %w", err)
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		return TestReceipt{}, errors.New("receipt contains trailing data")
	}
	if r.Version != TestCacheVersion {
		return TestReceipt{}, fmt.Errorf("receipt version %d != %d", r.Version, TestCacheVersion)
	}
	if !r.OK {
		return TestReceipt{}, errors.New("receipt ok is false")
	}
	if !IsValidTestKey(r.Key) || r.Key != wantKey {
		return TestReceipt{}, fmt.Errorf("receipt key mismatch")
	}
	if r.Pkg != wantPkg {
		return TestReceipt{}, fmt.Errorf("receipt pkg %q != %q", r.Pkg, wantPkg)
	}
	return r, nil
}

// CheckSafeCacheDir validates that dir is absolute and neither dir nor any existing ancestor up to stopAt is a symlink.
func CheckSafeCacheDir(dir string, stopAt []string) error {
	if strings.TrimSpace(dir) == "" || !filepath.IsAbs(dir) {
		return fmt.Errorf("cache directory must be an absolute path: %q", dir)
	}
	clean := filepath.Clean(dir)
	if clean == string(filepath.Separator) {
		return fmt.Errorf("cache directory must not be root: %q", dir)
	}
	stops := map[string]bool{string(filepath.Separator): true}
	for _, s := range stopAt {
		if strings.TrimSpace(s) != "" && filepath.IsAbs(s) {
			stops[filepath.Clean(s)] = true
		}
	}
	cur := clean
	for {
		if cur != clean && stops[cur] {
			break
		}
		if runtime.GOOS == "darwin" && cur != clean && (cur == "/var" || cur == "/tmp") {
			if target, err := os.Readlink(cur); err == nil && (target == "private/var" || target == "private/tmp") {
				break
			}
		}
		info, err := os.Lstat(cur)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("lstat %s: %w", cur, err)
			}
		} else {
			if info.Mode()&os.ModeSymlink != 0 {
				return fmt.Errorf("cache path must not be a symlink: %s", cur)
			}
			if !info.IsDir() {
				return fmt.Errorf("cache path is not a directory: %s", cur)
			}
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	return nil
}

func stopAtFromEnv(environ []string) []string {
	var stops []string
	for _, k := range []string{"HOME", "XDG_CACHE_HOME"} {
		if v := strings.TrimSpace(envLookup(environ, k)); v != "" && filepath.IsAbs(v) {
			stops = append(stops, filepath.Clean(v))
		}
	}
	return stops
}

func ensureSafeDir(dir string, stopAt []string) error {
	if err := CheckSafeCacheDir(dir, stopAt); err != nil {
		return err
	}
	clean := filepath.Clean(dir)
	var missing []string
	cur := clean
	for {
		info, err := os.Lstat(cur)
		if err == nil {
			if info.Mode()&os.ModeSymlink != 0 {
				return fmt.Errorf("cache path must not be a symlink: %s", cur)
			}
			if !info.IsDir() {
				return fmt.Errorf("cache path is not a directory: %s", cur)
			}
			break
		}
		if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("lstat %s: %w", cur, err)
		}
		missing = append(missing, cur)
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	for i := len(missing) - 1; i >= 0; i-- {
		p := missing[i]
		if err := os.Mkdir(p, 0o755); err != nil && !errors.Is(err, os.ErrExist) {
			return fmt.Errorf("mkdir %s: %w", p, err)
		}
		info, err := os.Lstat(p)
		if err != nil {
			return fmt.Errorf("lstat %s: %w", p, err)
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return fmt.Errorf("cache path is not a plain directory: %s", p)
		}
	}
	return nil
}

// ReadTestReceipt reports whether a valid, symlink-safe passing receipt exists for key and pkg under cacheDir.
func ReadTestReceipt(cacheDir, key, pkg string) bool {
	if !IsValidTestKey(key) || strings.TrimSpace(pkg) == "" {
		return false
	}
	if err := CheckSafeCacheDir(cacheDir, nil); err != nil {
		return false
	}
	shardDir := filepath.Join(filepath.Clean(cacheDir), key[:2])
	sinfo, err := os.Lstat(shardDir)
	if err != nil || sinfo.Mode()&os.ModeSymlink != 0 || !sinfo.IsDir() {
		return false
	}
	receiptPath := filepath.Join(shardDir, key+".json")
	rinfo, err := os.Lstat(receiptPath)
	if err != nil || rinfo.Mode()&os.ModeSymlink != 0 || !rinfo.Mode().IsRegular() || rinfo.Size() > MaxTestReceiptBytes {
		return false
	}
	f, err := os.OpenFile(receiptPath, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return false
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() > MaxTestReceiptBytes {
		return false
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxTestReceiptBytes+1))
	if err != nil {
		return false
	}
	_, err = ParseTestReceipt(data, key, pkg)
	return err == nil
}

// WriteTestReceipt atomically writes a passing TestReceipt for key and pkg under cacheDir without following symlinks.
func WriteTestReceipt(cacheDir, key, pkg string) error {
	if !IsValidTestKey(key) {
		return fmt.Errorf("invalid test cache key %q", key)
	}
	if strings.TrimSpace(pkg) == "" {
		return errors.New("package import path is empty")
	}
	shardDir := filepath.Join(filepath.Clean(cacheDir), key[:2])
	if err := ensureSafeDir(shardDir, nil); err != nil {
		return err
	}
	payload, err := json.Marshal(TestReceipt{
		Version: TestCacheVersion,
		Key:     key,
		Pkg:     pkg,
		OK:      true,
	})
	if err != nil {
		return fmt.Errorf("marshal receipt: %w", err)
	}
	payload = append(payload, '\n')

	var (
		tmpPath string
		f       *os.File
	)
	for attempt := 0; attempt < 8; attempt++ {
		var rnd [8]byte
		if _, err := rand.Read(rnd[:]); err != nil {
			return fmt.Errorf("random temp suffix: %w", err)
		}
		tmpPath = filepath.Join(shardDir, fmt.Sprintf(".%s.%s.tmp", key, hex.EncodeToString(rnd[:])))
		f, err = os.OpenFile(tmpPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY|syscall.O_NOFOLLOW, 0o644)
		if err == nil {
			break
		}
		if !errors.Is(err, os.ErrExist) {
			return fmt.Errorf("create temp receipt %s: %w", tmpPath, err)
		}
	}
	if f == nil {
		return fmt.Errorf("create temp receipt in %s: too many collisions", shardDir)
	}
	if _, err := f.Write(payload); err != nil {
		_ = f.Close()
		_ = os.Remove(tmpPath)
		return fmt.Errorf("write temp receipt %s: %w", tmpPath, err)
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("close temp receipt %s: %w", tmpPath, err)
	}
	finalPath := filepath.Join(shardDir, key+".json")
	if err := os.Rename(tmpPath, finalPath); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("rename receipt %s: %w", finalPath, err)
	}
	return nil
}

type goListPkg struct {
	ImportPath      string
	Dir             string
	Standard        bool
	GoFiles         []string
	CgoFiles        []string
	TestGoFiles     []string
	XTestGoFiles    []string
	EmbedFiles      []string
	TestEmbedFiles  []string
	XTestEmbedFiles []string
	SFiles          []string
	HFiles          []string
	CFiles          []string
	CXXFiles        []string
	MFiles          []string
	Deps            []string
	TestImports     []string
	XTestImports    []string
	Module          *struct {
		Path string
		Dir  string
		Main bool
	}
	Error      *struct{ Err string }
	DepsErrors []struct{ Err string }
}

func runGoList(ctx context.Context, modDir string, environ []string, patterns []string) ([]goListPkg, error) {
	args := append([]string{"list", "-json"}, patterns...)
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = modDir
	if len(environ) > 0 {
		cmd.Env = environ
	}
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errb.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("go list -json %s failed in %s: %s", strings.Join(patterns, " "), modDir, strings.ReplaceAll(msg, "\n", "; "))
	}
	dec := json.NewDecoder(&out)
	var pkgs []goListPkg
	for {
		var p goListPkg
		if err := dec.Decode(&p); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, fmt.Errorf("decode go list output: %w", err)
		}
		if p.Error != nil {
			return nil, fmt.Errorf("go list package %s: %s", p.ImportPath, p.Error.Err)
		}
		if len(p.DepsErrors) > 0 {
			return nil, fmt.Errorf("go list package %s deps: %s", p.ImportPath, p.DepsErrors[0].Err)
		}
		pkgs = append(pkgs, p)
	}
	return pkgs, nil
}

func runGoEnv(ctx context.Context, modDir string, environ []string) (string, error) {
	cmd := exec.CommandContext(ctx, "go", "env", "-json", "GOVERSION", "GOOS", "GOARCH", "CGO_ENABLED", "GOFLAGS", "GOEXPERIMENT", "GOTOOLCHAIN")
	cmd.Dir = modDir
	if len(environ) > 0 {
		cmd.Env = environ
	}
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errb.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("go env failed in %s: %s", modDir, strings.ReplaceAll(msg, "\n", "; "))
	}
	var kv map[string]string
	if err := json.Unmarshal(out.Bytes(), &kv); err != nil {
		return "", fmt.Errorf("decode go env: %w", err)
	}
	keys := []string{"GOVERSION", "GOOS", "GOARCH", "CGO_ENABLED", "GOFLAGS", "GOEXPERIMENT", "GOTOOLCHAIN"}
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+kv[k])
	}
	return strings.Join(parts, ";"), nil
}

func relSlash(root, dir string) (string, bool) {
	try := func(a, b string) (string, bool) {
		rel, err := filepath.Rel(a, b)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return "", false
		}
		rel = filepath.ToSlash(rel)
		if rel == "." {
			return "", true
		}
		return rel, true
	}
	if rel, ok := try(filepath.Clean(root), filepath.Clean(dir)); ok {
		return rel, true
	}
	ra, err1 := filepath.EvalSymlinks(root)
	rb, err2 := filepath.EvalSymlinks(dir)
	if err1 != nil || err2 != nil {
		return "", false
	}
	return try(ra, rb)
}

func samePhysicalDir(a, b string) bool {
	ca, cb := filepath.Clean(a), filepath.Clean(b)
	if ca == cb {
		return true
	}
	ra, err1 := filepath.EvalSymlinks(ca)
	rb, err2 := filepath.EvalSymlinks(cb)
	return err1 == nil && err2 == nil && ra == rb
}

func hashRegularFile(path, relPath string) (HashedFile, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return HashedFile{}, err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return HashedFile{}, fmt.Errorf("not a regular file: %s", path)
	}
	f, err := os.OpenFile(path, syscall.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return HashedFile{}, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return HashedFile{}, err
	}
	return HashedFile{
		RelPath: relPath,
		Mode:    uint32(info.Mode().Perm()),
		SHA256:  hex.EncodeToString(h.Sum(nil)),
	}, nil
}

func hashNamedFiles(dir, relPrefix string, groups ...[]string) ([]HashedFile, error) {
	seen := map[string]bool{}
	var names []string
	for _, g := range groups {
		for _, name := range g {
			if !seen[name] {
				seen[name] = true
				names = append(names, name)
			}
		}
	}
	sort.Strings(names)
	out := make([]HashedFile, 0, len(names))
	for _, name := range names {
		rel := name
		if relPrefix != "" {
			rel = relPrefix + "/" + name
		}
		hf, err := hashRegularFile(filepath.Join(dir, name), filepath.ToSlash(rel))
		if err != nil {
			return nil, err
		}
		out = append(out, hf)
	}
	return out, nil
}

func hashTestdataDir(pkgDir, relPrefix string) ([]HashedFile, error) {
	td := filepath.Join(pkgDir, "testdata")
	info, err := os.Lstat(td)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return nil, fmt.Errorf("testdata is not a plain directory: %s", td)
	}
	var out []HashedFile
	err = filepath.WalkDir(td, func(p string, d os.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("testdata symlink: %s", p)
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(pkgDir, p)
		if err != nil {
			return err
		}
		relSlashPath := filepath.ToSlash(rel)
		if relPrefix != "" {
			relSlashPath = relPrefix + "/" + relSlashPath
		}
		hf, err := hashRegularFile(p, relSlashPath)
		if err != nil {
			return err
		}
		out = append(out, hf)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func hashWatchedPath(repoRoot, prefix string) ([]HashedFile, error) {
	target := filepath.Join(repoRoot, filepath.FromSlash(prefix))
	info, err := os.Lstat(target)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []HashedFile{{RelPath: prefix, Mode: 0, SHA256: "missing"}}, nil
		}
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		link, err := os.Readlink(target)
		if err != nil {
			return nil, err
		}
		sum := sha256.Sum256([]byte(link))
		return []HashedFile{{RelPath: prefix, Mode: uint32(os.ModeSymlink), SHA256: hex.EncodeToString(sum[:])}}, nil
	}
	if !info.IsDir() {
		hf, err := hashRegularFile(target, prefix)
		if err != nil {
			return nil, err
		}
		return []HashedFile{hf}, nil
	}
	var out []HashedFile
	err = filepath.WalkDir(target, func(p string, d os.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		name := d.Name()
		if d.IsDir() && (name == ".git" || name == ".cache" || name == ".worktree") {
			return filepath.SkipDir
		}
		rel, err := filepath.Rel(repoRoot, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if d.Type()&os.ModeSymlink != 0 {
			link, err := os.Readlink(p)
			if err != nil {
				return err
			}
			sum := sha256.Sum256([]byte(link))
			out = append(out, HashedFile{RelPath: rel, Mode: uint32(os.ModeSymlink), SHA256: hex.EncodeToString(sum[:])})
			return nil
		}
		if d.IsDir() {
			return nil
		}
		hf, err := hashRegularFile(p, rel)
		if err != nil {
			return err
		}
		out = append(out, hf)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// PlanPackages resolves patterns in modDir, computes per-package test keys, and checks cached pass receipts.
func PlanPackages(ctx context.Context, modDir, repoRoot, flags string, patterns []string, environ []string) ([]PackagePlan, error) {
	if len(patterns) == 0 {
		return nil, errors.New("at least one package pattern is required")
	}
	if environ == nil {
		environ = os.Environ()
	}
	cacheDir, enabled := ResolveTestCacheDir(environ)
	if enabled {
		if err := CheckSafeCacheDir(cacheDir, stopAtFromEnv(environ)); err != nil {
			enabled = false
		}
	}

	reqPkgs, err := runGoList(ctx, modDir, environ, patterns)
	if err != nil {
		return nil, err
	}
	if len(reqPkgs) == 0 {
		return nil, nil
	}

	modRoot := modDir
	modPath := ""
	for _, p := range reqPkgs {
		if p.Module != nil && p.Module.Main {
			if p.Module.Dir != "" {
				modRoot = p.Module.Dir
			}
			modPath = p.Module.Path
			break
		}
	}

	pkgPattern := func(p goListPkg) (string, string) {
		rel, ok := relSlash(modRoot, p.Dir)
		if !ok || rel == "" {
			return ".", ""
		}
		return "./" + rel, rel
	}

	// Deduplicate requested packages while preserving order.
	seenReq := map[string]bool{}
	dedupReq := make([]goListPkg, 0, len(reqPkgs))
	for _, p := range reqPkgs {
		if seenReq[p.ImportPath] {
			continue
		}
		seenReq[p.ImportPath] = true
		dedupReq = append(dedupReq, p)
	}

	if !enabled {
		plans := make([]PackagePlan, 0, len(dedupReq))
		for _, p := range dedupReq {
			pat, _ := pkgPattern(p)
			plans = append(plans, PackagePlan{
				Pattern:    pat,
				ImportPath: p.ImportPath,
				Key:        "",
				Hit:        false,
			})
		}
		return plans, nil
	}

	goVer, err := runGoEnv(ctx, modDir, environ)
	if err != nil {
		return nil, err
	}

	var allPkgs []goListPkg
	if len(patterns) == 1 && patterns[0] == "./..." {
		allPkgs = dedupReq
	} else {
		allPkgs, err = runGoList(ctx, modDir, environ, []string{"./..."})
		if err != nil {
			return nil, err
		}
	}

	modPkgs := map[string]goListPkg{}
	dirToPkg := map[string]string{}
	for _, p := range allPkgs {
		if p.Standard || (p.Module != nil && !p.Module.Main) {
			continue
		}
		modPkgs[p.ImportPath] = p
		_, rel := pkgPattern(p)
		dirToPkg[rel] = p.ImportPath
	}

	var moduleFiles []HashedFile
	for _, mf := range []string{"go.mod", "go.sum"} {
		full := filepath.Join(modRoot, mf)
		if _, err := os.Lstat(full); errors.Is(err, os.ErrNotExist) {
			continue
		}
		hf, err := hashRegularFile(full, mf)
		if err != nil {
			moduleFiles = nil
			enabled = false
			break
		}
		moduleFiles = append(moduleFiles, hf)
	}

	filteredEnv := FilterTestEnv(environ)
	isZnileRepo := modPath == "znile" && strings.TrimSpace(repoRoot) != "" && samePhysicalDir(modRoot, filepath.Join(repoRoot, "z-nile", "go"))

	type memoEntry struct {
		files []HashedFile
		ok    bool
	}
	nonTestMemo := map[string]memoEntry{}
	getNonTest := func(ip string) ([]HashedFile, bool) {
		if e, found := nonTestMemo[ip]; found {
			return e.files, e.ok
		}
		p, ok := modPkgs[ip]
		if !ok {
			nonTestMemo[ip] = memoEntry{nil, true}
			return nil, true
		}
		_, rel := pkgPattern(p)
		files, err := hashNamedFiles(p.Dir, rel, p.GoFiles, p.CgoFiles, p.EmbedFiles, p.SFiles, p.HFiles, p.CFiles, p.CXXFiles, p.MFiles)
		if err != nil {
			nonTestMemo[ip] = memoEntry{nil, false}
			return nil, false
		}
		nonTestMemo[ip] = memoEntry{files, true}
		return files, true
	}

	watchedMemo := map[string]memoEntry{}
	getWatched := func(prefix string) ([]HashedFile, bool) {
		if e, found := watchedMemo[prefix]; found {
			return e.files, e.ok
		}
		files, err := hashWatchedPath(repoRoot, prefix)
		if err != nil {
			watchedMemo[prefix] = memoEntry{nil, false}
			return nil, false
		}
		watchedMemo[prefix] = memoEntry{files, true}
		return files, true
	}

	var allModGoMemo *memoEntry
	getAllModGo := func() ([]HashedFile, bool) {
		if allModGoMemo != nil {
			return allModGoMemo.files, allModGoMemo.ok
		}
		var files []HashedFile
		for _, p := range allPkgs {
			if p.Standard || (p.Module != nil && !p.Module.Main) {
				continue
			}
			_, rel := pkgPattern(p)
			hf, err := hashNamedFiles(p.Dir, rel, p.GoFiles, p.CgoFiles, p.TestGoFiles, p.XTestGoFiles)
			if err != nil {
				allModGoMemo = &memoEntry{nil, false}
				return nil, false
			}
			files = append(files, hf...)
		}
		allModGoMemo = &memoEntry{files, true}
		return files, true
	}

	watchedScripts := goaffected.WatchedScripts()
	runtimeEdges := goaffected.RuntimeEdges()
	porttestPkgs := goaffected.PorttestPackages()
	alwaysOn := goaffected.AlwaysOn()

	plans := make([]PackagePlan, 0, len(dedupReq))
	for _, p := range dedupReq {
		pat, rel := pkgPattern(p)
		if !enabled {
			plans = append(plans, PackagePlan{Pattern: pat, ImportPath: p.ImportPath})
			continue
		}

		ownFiles, err := hashNamedFiles(p.Dir, rel,
			p.GoFiles, p.CgoFiles, p.TestGoFiles, p.XTestGoFiles,
			p.EmbedFiles, p.TestEmbedFiles, p.XTestEmbedFiles,
			p.SFiles, p.HFiles, p.CFiles, p.CXXFiles, p.MFiles,
		)
		if err != nil {
			plans = append(plans, PackagePlan{Pattern: pat, ImportPath: p.ImportPath})
			continue
		}
		tdFiles, err := hashTestdataDir(p.Dir, rel)
		if err != nil {
			plans = append(plans, PackagePlan{Pattern: pat, ImportPath: p.ImportPath})
			continue
		}
		ownFiles = append(ownFiles, tdFiles...)

		depSet := map[string]bool{}
		addDepClosure := func(ip string) {
			if ip == "" || ip == p.ImportPath || depSet[ip] {
				return
			}
			dp, ok := modPkgs[ip]
			if !ok {
				return
			}
			depSet[ip] = true
			for _, sub := range dp.Deps {
				if sub != p.ImportPath {
					if _, ok := modPkgs[sub]; ok {
						depSet[sub] = true
					}
				}
			}
		}
		for _, list := range [][]string{p.Deps, p.TestImports, p.XTestImports} {
			for _, d := range list {
				addDepClosure(d)
			}
		}

		var watchedFiles []HashedFile
		hashOK := true
		if isZnileRepo {
			for _, ws := range watchedScripts {
				if slices.Contains(ws.Packages, rel) {
					wf, ok := getWatched(ws.Prefix)
					if !ok {
						hashOK = false
						break
					}
					watchedFiles = append(watchedFiles, wf...)
				}
			}
			for src, dsts := range runtimeEdges {
				if slices.Contains(dsts, rel) {
					if srcIP, ok := dirToPkg[src]; ok {
						addDepClosure(srcIP)
					}
				}
			}
			if rel == "internal/porttest" {
				for _, src := range porttestPkgs {
					if srcIP, ok := dirToPkg[src]; ok {
						addDepClosure(srcIP)
					}
				}
			}
			if hashOK && slices.Contains(alwaysOn, rel) {
				af, ok := getAllModGo()
				if !ok {
					hashOK = false
				} else {
					watchedFiles = append(watchedFiles, af...)
				}
			}
		}
		if !hashOK {
			plans = append(plans, PackagePlan{Pattern: pat, ImportPath: p.ImportPath})
			continue
		}

		var depFiles []HashedFile
		for depIP := range depSet {
			df, ok := getNonTest(depIP)
			if !ok {
				hashOK = false
				break
			}
			depFiles = append(depFiles, df...)
		}
		if !hashOK {
			plans = append(plans, PackagePlan{Pattern: pat, ImportPath: p.ImportPath})
			continue
		}

		key := ComputeTestKey(TestKeyInput{
			Version:      TestCacheVersion,
			ImportPath:   p.ImportPath,
			GoVersion:    goVer,
			Flags:        flags,
			Env:          filteredEnv,
			ModuleFiles:  moduleFiles,
			PkgFiles:     ownFiles,
			DepFiles:     depFiles,
			WatchedFiles: watchedFiles,
		})
		hit := ReadTestReceipt(cacheDir, key, p.ImportPath)
		plans = append(plans, PackagePlan{
			Pattern:    pat,
			ImportPath: p.ImportPath,
			Key:        key,
			Hit:        hit,
		})
	}
	return plans, nil
}
