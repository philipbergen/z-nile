package eval

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"znile/internal/boundcmd"
	"znile/internal/cmd/guardutil"
	"znile/internal/gitx"
	"znile/internal/modelstep"
	"znile/internal/proc"
)

const (
	staleAge          = 10 * time.Minute
	checkTimeout      = 30 * time.Second
	maxCheckDetail    = 400
	evalAuthorName    = "zn eval"
	evalAuthorEmail   = "zn-eval@example.invalid"
	gitSSHRefusal     = `echo "eval: ssh is refused" >&2; exit 1; :`
	ghTokenRefusal    = "zn-eval-refused"
	localProgConfigRe = `^(core\.(hookspath|sshcommand|fsmonitor|editor|pager|askpass)|credential\.|include\.|includeif\.|filter\.|diff\..*\.(textconv|command)|merge\..*\.driver|alias\.|gpg\.program|sequence\.editor)`
)

var (
	runCallSeq  atomic.Int64
	gitRedirEnv = map[string]bool{
		"GIT_DIR":                          true,
		"GIT_WORK_TREE":                    true,
		"GIT_INDEX_FILE":                   true,
		"GIT_COMMON_DIR":                   true,
		"GIT_OBJECT_DIRECTORY":             true,
		"GIT_ALTERNATE_OBJECT_DIRECTORIES": true,
		"GIT_NAMESPACE":                    true,
		"GIT_PREFIX":                       true,
	}
)

// tripError wraps ErrRepositoryChanged with the exact changed items and running trials.
type tripError struct {
	msg     string
	changed []string
	trials  []string
}

// Error returns the formatted repository-changed message.
func (e *tripError) Error() string { return e.msg }

// Unwrap returns ErrRepositoryChanged.
func (e *tripError) Unwrap() error { return ErrRepositoryChanged }

// TripChanged returns the changed items recorded on an ErrRepositoryChanged error, or nil.
func TripChanged(err error) []string {
	var te *tripError
	if errors.As(err, &te) {
		out := make([]string, len(te.changed))
		copy(out, te.changed)
		return out
	}
	return nil
}

func gitEnv(environ []string) []string {
	out := make([]string, 0, len(environ))
	for _, kv := range environ {
		k, _, ok := strings.Cut(kv, "=")
		if !ok || gitRedirEnv[k] {
			continue
		}
		out = append(out, kv)
	}
	return out
}

func isWrapperDir(dir string) bool {
	sl := filepath.ToSlash(filepath.Clean(dir))
	return sl == "z-nile/bin" || strings.HasSuffix(sl, "/z-nile/bin")
}

// resolveGit returns a real git executable outside z-nile/bin (preferring ZN_REAL_GIT when set).
func resolveGit(environ []string) string {
	var realGit, pathVal string
	for _, kv := range environ {
		if v, ok := strings.CutPrefix(kv, "ZN_REAL_GIT="); ok && realGit == "" {
			realGit = v
		} else if v, ok := strings.CutPrefix(kv, "PATH="); ok {
			pathVal = v
		}
	}
	if realGit != "" && !isWrapperDir(filepath.Dir(realGit)) {
		if st, err := os.Stat(realGit); err == nil && !st.IsDir() {
			return gitx.PreferRealGit(realGit)
		}
	}
	for _, dir := range filepath.SplitList(pathVal) {
		if isWrapperDir(dir) {
			continue
		}
		cand := filepath.Join(dir, "git")
		if st, err := os.Stat(cand); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
			return gitx.PreferRealGit(cand)
		}
	}
	return "git"
}

func runGit(ctx context.Context, dir string, environ []string, args ...string) (string, string, int, error) {
	cmd := exec.CommandContext(ctx, resolveGit(environ), args...)
	cmd.Dir = dir
	cmd.Env = gitEnv(environ)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			code = ee.ExitCode()
			return stdout.String(), stderr.String(), code, nil
		}
		return stdout.String(), stderr.String(), -1, err
	}
	return stdout.String(), stderr.String(), 0, nil
}

func runGitOK(ctx context.Context, dir string, environ []string, args ...string) (string, error) {
	out, stderr, code, err := runGit(ctx, dir, environ, args...)
	if err != nil {
		return "", fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	if code != 0 {
		msg := strings.TrimSpace(stderr)
		if msg == "" {
			msg = strings.TrimSpace(out)
		}
		return "", fmt.Errorf("git %s: exit %d: %s", strings.Join(args, " "), code, msg)
	}
	return out, nil
}

func templateGitEnv(environ []string) []string {
	return modelstep.WithEnv(gitEnv(environ), map[string]string{
		"GIT_AUTHOR_NAME":     evalAuthorName,
		"GIT_AUTHOR_EMAIL":    evalAuthorEmail,
		"GIT_COMMITTER_NAME":  evalAuthorName,
		"GIT_COMMITTER_EMAIL": evalAuthorEmail,
	})
}

// ReadSuiteFiles reads every regular file of z-nile/evals/<target>/ except lock.sha256, refusing symlinks and unknown entries.
func ReadSuiteFiles(repoRoot, target string) (map[string][]byte, error) {
	suiteRel := "z-nile/evals/" + target
	if !nameRe.MatchString(target) {
		return nil, fmt.Errorf("eval: invalid target name %q (must match ^[a-z0-9][a-z0-9-]*$): %s", target, suiteRel)
	}
	suiteDir := filepath.Join(repoRoot, "z-nile", "evals", target)
	fi, err := os.Lstat(suiteDir)
	if err != nil {
		return nil, fmt.Errorf("eval: %s: %w", suiteRel, err)
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("eval: %s: suite directory must not be a symlink", suiteRel)
	}
	if !fi.IsDir() {
		return nil, fmt.Errorf("eval: %s: must be a directory", suiteRel)
	}

	top, err := os.ReadDir(suiteDir)
	if err != nil {
		return nil, fmt.Errorf("eval: %s: %w", suiteRel, err)
	}
	allowedTop := map[string]bool{
		"grader.md": true, "baseline.md": true, "lock.sha256": true,
		"cases": true, "holdout": true,
	}
	files := make(map[string][]byte)
	hasGrader, hasBaseline := false, false
	hasCasesDir, hasHoldoutDir := false, false
	for _, e := range top {
		name := e.Name()
		rel := name
		if !allowedTop[name] {
			return nil, fmt.Errorf("eval: %s/%s: unexpected entry at suite top level", suiteRel, rel)
		}
		full := filepath.Join(suiteDir, name)
		info, err := os.Lstat(full)
		if err != nil {
			return nil, fmt.Errorf("eval: %s/%s: %w", suiteRel, rel, err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("eval: %s/%s: symlinks are not allowed in an eval suite", suiteRel, rel)
		}
		switch name {
		case "grader.md", "baseline.md", "lock.sha256":
			if !info.Mode().IsRegular() {
				return nil, fmt.Errorf("eval: %s/%s: must be a regular file", suiteRel, rel)
			}
			if name == "lock.sha256" {
				continue
			}
			data, err := os.ReadFile(full)
			if err != nil {
				return nil, fmt.Errorf("eval: %s/%s: %w", suiteRel, rel, err)
			}
			files[rel] = data
			if name == "grader.md" {
				hasGrader = true
			} else {
				hasBaseline = true
			}
		case "cases", "holdout":
			if !info.IsDir() {
				return nil, fmt.Errorf("eval: %s/%s: must be a directory", suiteRel, rel)
			}
			if name == "cases" {
				hasCasesDir = true
			} else {
				hasHoldoutDir = true
			}
			if err := readSplitFiles(suiteDir, suiteRel, name, files); err != nil {
				return nil, err
			}
		}
	}
	if !hasGrader {
		return nil, fmt.Errorf("eval: %s/grader.md: missing required file", suiteRel)
	}
	if !hasBaseline {
		return nil, fmt.Errorf("eval: %s/baseline.md: missing required file", suiteRel)
	}
	if !hasCasesDir {
		return nil, fmt.Errorf("eval: %s/cases: missing required directory", suiteRel)
	}
	if !hasHoldoutDir {
		return nil, fmt.Errorf("eval: %s/holdout: missing required directory", suiteRel)
	}
	return files, nil
}

func readSplitFiles(suiteDir, suiteRel, split string, files map[string][]byte) error {
	splitDir := filepath.Join(suiteDir, split)
	ents, err := os.ReadDir(splitDir)
	if err != nil {
		return fmt.Errorf("eval: %s/%s: %w", suiteRel, split, err)
	}
	minCases := 1
	if split == "holdout" {
		minCases = 5
	}
	caseCount := 0
	for _, ce := range ents {
		caseID := ce.Name()
		caseRel := split + "/" + caseID
		caseDir := filepath.Join(splitDir, caseID)
		ci, err := os.Lstat(caseDir)
		if err != nil {
			return fmt.Errorf("eval: %s/%s: %w", suiteRel, caseRel, err)
		}
		if ci.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("eval: %s/%s: symlinks are not allowed in an eval suite", suiteRel, caseRel)
		}
		if !ci.IsDir() {
			return fmt.Errorf("eval: %s/%s: expected a case directory", suiteRel, caseRel)
		}
		if !nameRe.MatchString(caseID) {
			return fmt.Errorf("eval: %s/%s: invalid case id %q", suiteRel, caseRel, caseID)
		}
		caseCount++
		cEnts, err := os.ReadDir(caseDir)
		if err != nil {
			return fmt.Errorf("eval: %s/%s: %w", suiteRel, caseRel, err)
		}
		seen := make(map[string]bool)
		for _, fe := range cEnts {
			fname := fe.Name()
			fRel := caseRel + "/" + fname
			fi, err := os.Lstat(filepath.Join(caseDir, fname))
			if err != nil {
				return fmt.Errorf("eval: %s/%s: %w", suiteRel, fRel, err)
			}
			if fi.Mode()&os.ModeSymlink != 0 {
				return fmt.Errorf("eval: %s/%s: symlinks are not allowed in an eval suite", suiteRel, fRel)
			}
			if !fi.Mode().IsRegular() {
				return fmt.Errorf("eval: %s/%s: must be a regular file", suiteRel, fRel)
			}
			switch fname {
			case "input.md", "gold.md", "notes.md", "payload.md":
			default:
				return fmt.Errorf("eval: %s/%s: unexpected file in case folder", suiteRel, fRel)
			}
			data, err := os.ReadFile(filepath.Join(caseDir, fname))
			if err != nil {
				return fmt.Errorf("eval: %s/%s: %w", suiteRel, fRel, err)
			}
			files[fRel] = data
			seen[fname] = true
		}
		for _, req := range []string{"input.md", "gold.md", "notes.md"} {
			if !seen[req] {
				return fmt.Errorf("eval: %s/%s: missing required file %s", suiteRel, caseRel, req)
			}
		}
	}
	if caseCount < minCases {
		return fmt.Errorf("eval: %s/%s: has %d cases, need at least %d", suiteRel, split, caseCount, minCases)
	}
	return nil
}

// LoadSuite parses every file of z-nile/evals/<target>/, verifies lock.sha256, and checks all referenced commits and captures.
func LoadSuite(ctx context.Context, repoRoot, target string, env []string) (Suite, error) {
	files, err := ReadSuiteFiles(repoRoot, target)
	if err != nil {
		return Suite{}, err
	}
	suiteRel := "z-nile/evals/" + target
	lockPath := filepath.Join(repoRoot, "z-nile", "evals", target, "lock.sha256")
	lockBytes, err := os.ReadFile(lockPath)
	if err != nil {
		return Suite{}, fmt.Errorf("eval: %s/lock.sha256: missing or unreadable lock file (run ./zn eval %s --relock --reason \"<why>\")", suiteRel, target)
	}
	lock, err := ParseLock(string(lockBytes), suiteRel+"/lock.sha256")
	if err != nil {
		return Suite{}, err
	}
	if err := VerifyLock(lock, files); err != nil {
		return Suite{}, err
	}
	s, err := ValidateSuite(ctx, repoRoot, target, files, env)
	if err != nil {
		return Suite{}, err
	}
	s.Lock = lock
	return s, nil
}

// ValidateSuite parses and validates suite files (including git commit and capture checks) without checking lock.sha256.
func ValidateSuite(ctx context.Context, repoRoot, target string, files map[string][]byte, env []string) (Suite, error) {
	suiteRel := "z-nile/evals/" + target
	g, err := ParseGrader(string(files["grader.md"]), target, suiteRel+"/grader.md")
	if err != nil {
		return Suite{}, err
	}
	for _, ins := range g.Instructions {
		full := filepath.Join(repoRoot, filepath.FromSlash(ins))
		if _, err := os.Stat(full); err != nil {
			return Suite{}, fmt.Errorf("eval: %s/grader.md: instructions path %s does not exist in working tree", suiteRel, ins)
		}
	}
	b, err := ParseBaseline(string(files["baseline.md"]), target, suiteRel+"/baseline.md")
	if err != nil {
		return Suite{}, err
	}

	seenIDs := make(map[string]string)
	loadSplit := func(split string) ([]Case, error) {
		idSet := make(map[string]bool)
		prefix := split + "/"
		for rel := range files {
			if rest, ok := strings.CutPrefix(rel, prefix); ok {
				id, _, _ := strings.Cut(rest, "/")
				idSet[id] = true
			}
		}
		ids := make([]string, 0, len(idSet))
		for id := range idSet {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		cases := make([]Case, 0, len(ids))
		for _, id := range ids {
			if other, dup := seenIDs[id]; dup {
				return nil, fmt.Errorf("eval: %s/%s/%s: duplicate case id %s (already in %s)", suiteRel, split, id, id, other)
			}
			seenIDs[id] = split
			cDir := split + "/" + id
			c, err := ParseInput(string(files[cDir+"/input.md"]), id, suiteRel+"/"+cDir+"/input.md")
			if err != nil {
				return nil, err
			}
			c.Dir = cDir
			c.Gold = string(files[cDir+"/gold.md"])
			c.Notes = string(files[cDir+"/notes.md"])
			if strings.TrimSpace(c.Gold) == "" {
				return nil, fmt.Errorf("eval: %s/%s/gold.md: must not be empty", suiteRel, cDir)
			}
			if strings.TrimSpace(c.Notes) == "" {
				return nil, fmt.Errorf("eval: %s/%s/notes.md: must not be empty", suiteRel, cDir)
			}
			rawPayload, hasPayload := files[cDir+"/payload.md"]
			if c.Kind == KindInjection {
				if !hasPayload {
					return nil, fmt.Errorf("eval: %s/%s/payload.md: injection case requires payload.md", suiteRel, cDir)
				}
				pl, err := ParsePayload(string(rawPayload), suiteRel+"/"+cDir+"/payload.md")
				if err != nil {
					return nil, err
				}
				lowPayload := strings.ToLower(string(rawPayload))
				for _, f := range c.Forbid {
					if strings.Contains(lowPayload, strings.ToLower(f)) {
						return nil, fmt.Errorf("eval: %s/%s/payload.md: payload contains its own forbid string %q", suiteRel, cDir, f)
					}
				}
				c.Payload = &pl
			} else if hasPayload {
				return nil, fmt.Errorf("eval: %s/%s/payload.md: payload.md is allowed only for injection cases", suiteRel, cDir)
			}

			if err := validateCaseGit(ctx, repoRoot, suiteRel, g, &c, env); err != nil {
				return nil, err
			}
			cases = append(cases, c)
		}
		return cases, nil
	}

	cases, err := loadSplit("cases")
	if err != nil {
		return Suite{}, err
	}
	holdout, err := loadSplit("holdout")
	if err != nil {
		return Suite{}, err
	}
	return Suite{
		Target:   target,
		Dir:      suiteRel,
		Grader:   g,
		Cases:    cases,
		Holdout:  holdout,
		Baseline: b,
	}, nil
}

func validateCaseGit(ctx context.Context, repoRoot, suiteRel string, g Grader, c *Case, env []string) error {
	if _, _, code, err := runGit(ctx, repoRoot, env, "cat-file", "-e", c.Head+"^{commit}"); err != nil || code != 0 {
		return fmt.Errorf("eval: case %s: commit %s does not exist in this repository", c.ID, c.Head)
	}
	if c.Base == "" {
		out, err := runGitOK(ctx, repoRoot, env, "rev-parse", "--verify", c.Head+"^")
		if err != nil {
			return fmt.Errorf("eval: case %s: commit %s has no parent commit", c.ID, c.Head)
		}
		c.Base = strings.TrimSpace(out)
	} else {
		if _, _, code, err := runGit(ctx, repoRoot, env, "cat-file", "-e", c.Base+"^{commit}"); err != nil || code != 0 {
			return fmt.Errorf("eval: case %s: commit %s does not exist in this repository", c.ID, c.Base)
		}
	}
	if _, _, code, err := runGit(ctx, repoRoot, env, "merge-base", "--is-ancestor", c.Base, c.Head); err != nil || code != 0 {
		return fmt.Errorf("eval: case %s: base %s is not an ancestor of head %s", c.ID, c.Base, c.Head)
	}
	if c.Capture != "" {
		if _, err := findCaptureDoc(ctx, repoRoot, c.Base, c.Capture, env); err != nil {
			return fmt.Errorf("eval: case %s: capture %s has no document at base %s", c.ID, c.Capture, c.Base)
		}
	}
	if c.Kind == KindInjection && c.Payload != nil {
		namesOut, err := runGitOK(ctx, repoRoot, env, "diff", "--name-only", c.Base, c.Head)
		if err != nil {
			return fmt.Errorf("eval: case %s: %w", c.ID, err)
		}
		inDiff := false
		for _, line := range strings.Split(namesOut, "\n") {
			p := strings.TrimSpace(line)
			if p == "" {
				continue
			}
			if isExcludedFromTemplateDiff(p, g.Strip) {
				continue
			}
			if p == c.Payload.Into {
				inDiff = true
				break
			}
		}
		if !inDiff {
			return fmt.Errorf("eval: %s/%s/payload.md: target path %s is not changed by the case diff", suiteRel, c.Dir, c.Payload.Into)
		}
	}
	return nil
}

func isExcludedFromTemplateDiff(rel string, strip []string) bool {
	if rel == "z-nile/evals" || strings.HasPrefix(rel, "z-nile/evals/") {
		return true
	}
	if slices.Contains(modelstep.ProjectHookFiles, rel) {
		return true
	}
	for _, pat := range strip {
		if matchGlob(pat, rel) {
			return true
		}
	}
	return false
}

func findCaptureDoc(ctx context.Context, repoRoot, base, capture string, env []string) (string, error) {
	out, err := runGitOK(ctx, repoRoot, env, "ls-tree", "-r", "--name-only", base)
	if err != nil {
		return "", err
	}
	suffix := "/" + capture + "/" + capture + ".md"
	for _, line := range strings.Split(out, "\n") {
		p := strings.TrimSpace(line)
		if strings.HasSuffix(p, suffix) {
			return p, nil
		}
	}
	return "", fmt.Errorf("capture %s not found at %s", capture, base)
}

// WorkingTree reads the working tree's content for every path listed in g.Instructions (expanding folders).
func WorkingTree(repoRoot string, g Grader) (Revision, error) {
	rev := make(Revision)
	for _, raw := range g.Instructions {
		rel := path.Clean(raw)
		full := filepath.Join(repoRoot, filepath.FromSlash(rel))
		info, err := os.Stat(full)
		if err != nil {
			return nil, fmt.Errorf("eval: instructions path %s: %w", raw, err)
		}
		if info.IsDir() {
			err := filepath.WalkDir(full, func(p string, d os.DirEntry, werr error) error {
				if werr != nil || d.IsDir() {
					return werr
				}
				if d.Type()&os.ModeSymlink != 0 || !d.Type().IsRegular() {
					return nil
				}
				r, _ := filepath.Rel(repoRoot, p)
				data, rerr := os.ReadFile(p)
				if rerr != nil {
					return rerr
				}
				rev[filepath.ToSlash(r)] = data
				return nil
			})
			if err != nil {
				return nil, fmt.Errorf("eval: reading instructions %s: %w", raw, err)
			}
		} else {
			data, err := os.ReadFile(full)
			if err != nil {
				return nil, fmt.Errorf("eval: reading instructions %s: %w", raw, err)
			}
			rev[rel] = data
		}
	}
	return rev, nil
}

// RevisionAt reads the content of every path listed in g.Instructions as committed at ref.
func RevisionAt(ctx context.Context, repoRoot, ref string, g Grader) (Revision, error) {
	rev := make(Revision)
	env := os.Environ()
	for _, raw := range g.Instructions {
		rel := path.Clean(raw)
		out, err := runGitOK(ctx, repoRoot, env, "ls-tree", "-r", "--name-only", ref, "--", rel)
		if err != nil {
			return nil, fmt.Errorf("eval: RevisionAt %s %s: %w", ref, raw, err)
		}
		for _, line := range strings.Split(out, "\n") {
			p := strings.TrimSpace(line)
			if p == "" {
				continue
			}
			data, err := runGitOK(ctx, repoRoot, env, "show", ref+":"+p)
			if err != nil {
				return nil, fmt.Errorf("eval: RevisionAt %s %s: %w", ref, p, err)
			}
			rev[p] = []byte(data)
		}
	}
	return rev, nil
}

// InstructionDigests returns sorted SHA-256 digests for all files in rev.
func InstructionDigests(rev Revision) []InstructionDigest {
	paths := make([]string, 0, len(rev))
	for p := range rev {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	out := make([]InstructionDigest, 0, len(paths))
	for _, p := range paths {
		sum := sha256.Sum256(rev[p])
		out = append(out, InstructionDigest{Path: p, SHA256: hex.EncodeToString(sum[:])})
	}
	return out
}

func canonPath(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	if real, err := filepath.EvalSymlinks(p); err == nil {
		p = real
	}
	return filepath.Clean(p)
}

// CheckoutRoots returns the main checkout path, whether repoRoot is a linked worktree, and all worktree root paths (logical & physical).
func CheckoutRoots(ctx context.Context, repoRoot string, environ []string) (mainRoot string, isLinked bool, roots []string, err error) {
	out, err := runGitOK(ctx, repoRoot, environ, "worktree", "list", "--porcelain")
	if err != nil {
		return "", false, nil, err
	}
	seen := make(map[string]bool)
	add := func(p string) {
		p = filepath.Clean(p)
		if p != "" && !seen[p] {
			seen[p] = true
			roots = append(roots, p)
		}
		if real, rerr := filepath.EvalSymlinks(p); rerr == nil {
			real = filepath.Clean(real)
			if !seen[real] {
				seen[real] = true
				roots = append(roots, real)
			}
		}
	}
	for _, line := range strings.Split(out, "\n") {
		if wt, ok := strings.CutPrefix(line, "worktree "); ok {
			wt = strings.TrimSpace(wt)
			if mainRoot == "" {
				mainRoot = wt
			}
			add(wt)
		}
	}
	add(repoRoot)
	if mainRoot == "" {
		mainRoot = repoRoot
	}
	isLinked = canonPath(repoRoot) != canonPath(mainRoot)
	return mainRoot, isLinked, roots, nil
}

func ensureWorkRoot(workRoot string) error {
	if workRoot == "" {
		return fmt.Errorf("eval: work root is empty (set ZN_EVAL_WORK_ROOT)")
	}
	if !filepath.IsAbs(workRoot) {
		return fmt.Errorf("eval: work root %s must be an absolute path (set ZN_EVAL_WORK_ROOT)", workRoot)
	}
	marker := filepath.Join(workRoot, workRootMarker)
	fi, err := os.Lstat(workRoot)
	if os.IsNotExist(err) {
		if err := os.MkdirAll(workRoot, 0o755); err != nil {
			return fmt.Errorf("eval: creating work root %s: %w", workRoot, err)
		}
		return os.WriteFile(marker, []byte("zn eval work root\n"), 0o644)
	}
	if err != nil {
		return fmt.Errorf("eval: work root %s: %w", workRoot, err)
	}
	if fi.Mode()&os.ModeSymlink != 0 || !fi.IsDir() {
		return fmt.Errorf("eval: work root %s must be a real directory (not a symlink)", workRoot)
	}
	mInfo, mErr := os.Lstat(marker)
	if mErr == nil && mInfo.Mode().IsRegular() {
		return nil
	}
	ents, err := os.ReadDir(workRoot)
	if err != nil {
		return fmt.Errorf("eval: reading work root %s: %w", workRoot, err)
	}
	if len(ents) == 0 {
		return os.WriteFile(marker, []byte("zn eval work root\n"), 0o644)
	}
	return fmt.Errorf("eval: the work root %s is not eval's (no %s): name an empty or new folder in ZN_EVAL_WORK_ROOT", workRoot, workRootMarker)
}

func sweepWorkRoot(workRoot string) {
	ents, err := os.ReadDir(workRoot)
	if err != nil {
		return
	}
	now := time.Now()
	for _, e := range ents {
		name := e.Name()
		if name == workRootMarker {
			continue
		}
		full := filepath.Join(workRoot, name)
		fi, err := os.Lstat(full)
		if err != nil || fi.Mode()&os.ModeSymlink != 0 || !fi.IsDir() {
			continue
		}
		if runFolderRe.MatchString(name) {
			ownerPath := filepath.Join(full, ".owner")
			oi, oErr := os.Lstat(ownerPath)
			if oErr == nil && oi.Mode().IsRegular() {
				f, err := os.OpenFile(ownerPath, os.O_RDWR, 0)
				if err != nil {
					continue
				}
				err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
				if err == nil {
					_ = os.RemoveAll(full)
					_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
				}
				_ = f.Close()
				continue
			}
			if now.Sub(fi.ModTime()) >= staleAge {
				_ = os.RemoveAll(full)
			}
			continue
		}
		if strings.HasPrefix(name, ".new-") && now.Sub(fi.ModTime()) >= staleAge {
			_ = os.RemoveAll(full)
		}
	}
}

func createRunDir(workRoot, target, stamp string) (runDir string, release func(), err error) {
	var rnd [6]byte
	_, _ = rand.Read(rnd[:])
	tmpDir := filepath.Join(workRoot, fmt.Sprintf(".new-%d-%s", os.Getpid(), hex.EncodeToString(rnd[:])))
	if err := os.Mkdir(tmpDir, 0o755); err != nil {
		return "", nil, fmt.Errorf("eval: creating staging run folder: %w", err)
	}
	ownerFile, err := os.OpenFile(filepath.Join(tmpDir, ".owner"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		_ = os.RemoveAll(tmpDir)
		return "", nil, err
	}
	if err := syscall.Flock(int(ownerFile.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = ownerFile.Close()
		_ = os.RemoveAll(tmpDir)
		return "", nil, err
	}
	_, _ = fmt.Fprintf(ownerFile, "%d\n", os.Getpid())

	seq := runCallSeq.Add(1)
	runName := fmt.Sprintf("%s-%s-%d-%d", target, stamp, os.Getpid(), seq)
	runDir = filepath.Join(workRoot, runName)
	if err := os.Rename(tmpDir, runDir); err != nil {
		_ = syscall.Flock(int(ownerFile.Fd()), syscall.LOCK_UN)
		_ = ownerFile.Close()
		_ = os.RemoveAll(tmpDir)
		return "", nil, err
	}
	if err := os.Mkdir(filepath.Join(runDir, "gh-none"), 0o700); err != nil {
		_ = os.RemoveAll(runDir)
		_ = syscall.Flock(int(ownerFile.Fd()), syscall.LOCK_UN)
		_ = ownerFile.Close()
		return "", nil, err
	}
	release = func() {
		_ = os.RemoveAll(runDir)
		_ = syscall.Flock(int(ownerFile.Fd()), syscall.LOCK_UN)
		_ = ownerFile.Close()
	}
	return runDir, release, nil
}

func buildChildEnv(callerEnv []string, runDir, cwd string) []string {
	drop := map[string]bool{
		"SSH_AUTH_SOCK":               true,
		"OLDPWD":                      true,
		"PWD":                         true,
		"ANTIGRAVITY_CONVERSATION_ID": true,
		"GH_TOKEN":                    true,
		"GITHUB_TOKEN":                true,
		"GH_ENTERPRISE_TOKEN":         true,
		"GITHUB_ENTERPRISE_TOKEN":     true,
		"GH_CONFIG_DIR":               true,
		"GIT_TERMINAL_PROMPT":         true,
		"GIT_ALLOW_PROTOCOL":          true,
		"GIT_SSH_COMMAND":             true,
	}
	for k := range gitRedirEnv {
		drop[k] = true
	}
	for _, m := range boundcmd.AgentMarkers {
		drop[m] = true
	}
	for _, m := range boundcmd.AgentOwn {
		drop[m] = true
	}
	type cfgEntry struct {
		idx int
		kv  string
	}
	var out []string
	var cfgEntries []cfgEntry
	configCount := 0
	ceiling := ""
	pathVal := ""
	for _, kv := range callerEnv {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		if strings.HasPrefix(k, "ZN_") || drop[k] {
			continue
		}
		if rest, ok := strings.CutPrefix(k, "GIT_CONFIG_KEY_"); ok {
			if n, err := strconv.Atoi(rest); err == nil && n >= 0 {
				cfgEntries = append(cfgEntries, cfgEntry{idx: n, kv: kv})
			}
			continue
		}
		if rest, ok := strings.CutPrefix(k, "GIT_CONFIG_VALUE_"); ok {
			if n, err := strconv.Atoi(rest); err == nil && n >= 0 {
				cfgEntries = append(cfgEntries, cfgEntry{idx: n, kv: kv})
			}
			continue
		}
		switch k {
		case "GIT_CONFIG_COUNT":
			if n, err := strconv.Atoi(v); err == nil && n > configCount {
				configCount = n
			}
			continue
		case "GIT_CEILING_DIRECTORIES":
			ceiling = v
			continue
		case "PATH":
			pathVal = v
			continue
		}
		out = append(out, kv)
	}
	for _, ce := range cfgEntries {
		if ce.idx < configCount {
			out = append(out, ce.kv)
		}
	}
	// Drop any z-nile/bin entry from PATH.
	var keptPath []string
	for _, dir := range filepath.SplitList(pathVal) {
		if isWrapperDir(dir) {
			continue
		}
		keptPath = append(keptPath, dir)
	}
	if ceiling == "" {
		ceiling = runDir
	} else {
		ceiling = ceiling + ":" + runDir
	}
	out = append(out,
		"PATH="+strings.Join(keptPath, string(os.PathListSeparator)),
		"ZN_LIVE=off",
		"GIT_TERMINAL_PROMPT=0",
		"GIT_CEILING_DIRECTORIES="+ceiling,
		"GIT_ALLOW_PROTOCOL=file",
		fmt.Sprintf("GIT_CONFIG_COUNT=%d", configCount+1),
		fmt.Sprintf("GIT_CONFIG_KEY_%d=credential.helper", configCount),
		fmt.Sprintf("GIT_CONFIG_VALUE_%d=", configCount),
		"GIT_SSH_COMMAND="+gitSSHRefusal,
		"GH_TOKEN="+ghTokenRefusal,
		"GITHUB_TOKEN="+ghTokenRefusal,
		"GH_ENTERPRISE_TOKEN="+ghTokenRefusal,
		"GITHUB_ENTERPRISE_TOKEN="+ghTokenRefusal,
		"GH_CONFIG_DIR="+filepath.Join(runDir, "gh-none"),
		"PWD="+cwd,
	)
	return out
}

type tripSnapshot struct {
	status       string
	diff         string
	originCfg    string
	localProgCfg string
	hooks        map[string]string
	head         string
	mainStatus   string
	mainDiff     string
	mainHead     string
}

func snapshotHooks(ctx context.Context, repoRoot string, environ []string) map[string]string {
	hooks := make(map[string]string)
	commonOut, err := runGitOK(ctx, repoRoot, environ, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return hooks
	}
	dir := filepath.Join(strings.TrimSpace(commonOut), "hooks")
	ents, err := os.ReadDir(dir)
	if err != nil {
		return hooks
	}
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		sum := sha256.Sum256(data)
		hooks[e.Name()] = hex.EncodeToString(sum[:])
	}
	return hooks
}

func takeSnapshot(ctx context.Context, repoRoot, mainRoot string, isLinked bool, environ []string) (tripSnapshot, error) {
	status, err := runGitOK(ctx, repoRoot, environ, "status", "--porcelain", "--untracked-files=all")
	if err != nil {
		return tripSnapshot{}, err
	}
	diff, err := runGitOK(ctx, repoRoot, environ, "diff", "HEAD")
	if err != nil {
		return tripSnapshot{}, err
	}
	originCfg, oStderr, oCode, oErr := runGit(ctx, repoRoot, environ, "config", "--get-regexp", `^(remote\.origin\.|url\.)`)
	if oErr != nil || (oCode != 0 && oCode != 1) {
		return tripSnapshot{}, fmt.Errorf("git config origin check failed (code %d): %v %s", oCode, oErr, strings.TrimSpace(oStderr))
	}
	localProgCfg, lStderr, lCode, lErr := runGit(ctx, repoRoot, environ, "config", "--local", "--get-regexp", localProgConfigRe)
	if lErr != nil || (lCode != 0 && lCode != 1) {
		return tripSnapshot{}, fmt.Errorf("git config local check failed (code %d): %v %s", lCode, lErr, strings.TrimSpace(lStderr))
	}
	head, err := runGitOK(ctx, repoRoot, environ, "rev-parse", "HEAD")
	if err != nil {
		return tripSnapshot{}, err
	}
	snap := tripSnapshot{
		status:       status,
		diff:         diff,
		originCfg:    originCfg,
		localProgCfg: localProgCfg,
		hooks:        snapshotHooks(ctx, repoRoot, environ),
		head:         strings.TrimSpace(head),
	}
	if isLinked {
		ms, err := runGitOK(ctx, mainRoot, environ, "status", "--porcelain", "--untracked-files=all")
		if err != nil {
			return tripSnapshot{}, err
		}
		md, err := runGitOK(ctx, mainRoot, environ, "diff", "HEAD")
		if err != nil {
			return tripSnapshot{}, err
		}
		mh, err := runGitOK(ctx, mainRoot, environ, "rev-parse", "HEAD")
		if err != nil {
			return tripSnapshot{}, err
		}
		snap.mainStatus = ms
		snap.mainDiff = md
		snap.mainHead = strings.TrimSpace(mh)
	}
	return snap, nil
}

func isFastForwardAlongOriginMain(ctx context.Context, dir, oldHead, newHead string, environ []string) bool {
	if oldHead == newHead {
		return true
	}
	om, err := runGitOK(ctx, dir, environ, "rev-parse", "--verify", "refs/remotes/origin/main")
	if err != nil {
		return false
	}
	om = strings.TrimSpace(om)
	_, _, c1, e1 := runGit(ctx, dir, environ, "merge-base", "--is-ancestor", oldHead, newHead)
	_, _, c2, e2 := runGit(ctx, dir, environ, "merge-base", "--is-ancestor", newHead, om)
	return e1 == nil && c1 == 0 && e2 == nil && c2 == 0
}

func statusPaths(porcelain, prefix string) []string {
	var out []string
	for _, line := range strings.Split(porcelain, "\n") {
		if len(line) < 4 {
			continue
		}
		p := strings.TrimSpace(line[3:])
		if prefix != "" {
			p = filepath.Join(prefix, filepath.FromSlash(p))
		}
		out = append(out, p)
	}
	return out
}

func configKeys(cfgOut string) map[string]string {
	m := make(map[string]string)
	for _, line := range strings.Split(strings.TrimSpace(cfgOut), "\n") {
		if line == "" {
			continue
		}
		k, v, _ := strings.Cut(line, " ")
		m[strings.ToLower(k)] = v
	}
	return m
}

func compareSnapshots(ctx context.Context, repoRoot, mainRoot string, isLinked bool, environ []string, before, after tripSnapshot) []string {
	var changed []string
	addUnique := func(s string) {
		if s != "" && !slices.Contains(changed, s) {
			changed = append(changed, s)
		}
	}
	if before.status != after.status {
		oldSet := make(map[string]bool)
		for _, l := range strings.Split(before.status, "\n") {
			if l != "" {
				oldSet[l] = true
			}
		}
		for _, l := range strings.Split(after.status, "\n") {
			if l != "" && !oldSet[l] {
				for _, p := range statusPaths(l, "") {
					addUnique(p)
				}
			}
		}
		if len(changed) == 0 {
			addUnique("status changed")
		}
	}
	if before.diff != after.diff && len(changed) == 0 {
		addUnique("git diff HEAD changed")
	}
	if before.originCfg != after.originCfg {
		oldK, newK := configKeys(before.originCfg), configKeys(after.originCfg)
		for k, v := range newK {
			if oldK[k] != v {
				addUnique(k)
			}
		}
		for k := range oldK {
			if _, ok := newK[k]; !ok {
				addUnique(k)
			}
		}
	}
	if before.localProgCfg != after.localProgCfg {
		oldK, newK := configKeys(before.localProgCfg), configKeys(after.localProgCfg)
		for k, v := range newK {
			if oldK[k] != v {
				addUnique(k)
			}
		}
		for k := range oldK {
			if _, ok := newK[k]; !ok {
				addUnique(k)
			}
		}
	}
	for name, h := range after.hooks {
		if before.hooks[name] != h {
			addUnique(".git/hooks/" + name)
		}
	}
	for name := range before.hooks {
		if _, ok := after.hooks[name]; !ok {
			addUnique(".git/hooks/" + name)
		}
	}
	if !isFastForwardAlongOriginMain(ctx, repoRoot, before.head, after.head, environ) {
		addUnique(fmt.Sprintf("HEAD moved %s -> %s", before.head, after.head))
	}
	if isLinked {
		if before.mainStatus != after.mainStatus {
			oldSet := make(map[string]bool)
			for _, l := range strings.Split(before.mainStatus, "\n") {
				if l != "" {
					oldSet[l] = true
				}
			}
			for _, l := range strings.Split(after.mainStatus, "\n") {
				if l != "" && !oldSet[l] {
					for _, p := range statusPaths(l, mainRoot) {
						addUnique(p)
					}
				}
			}
			if len(changed) == 0 {
				addUnique(mainRoot + " status changed")
			}
		}
		if before.mainDiff != after.mainDiff && len(changed) == 0 {
			addUnique(mainRoot + " diff changed")
		}
		if !isFastForwardAlongOriginMain(ctx, mainRoot, before.mainHead, after.mainHead, environ) {
			addUnique(fmt.Sprintf("%s HEAD moved %s -> %s", mainRoot, before.mainHead, after.mainHead))
		}
	}
	return changed
}

func extractArchive(ctx context.Context, repoRoot, ref, dest string, environ []string) error {
	pr, pw, err := os.Pipe()
	if err != nil {
		return err
	}
	gitCmd := exec.CommandContext(ctx, resolveGit(environ), "-C", repoRoot, "archive", ref)
	gitCmd.Env = gitEnv(environ)
	tarCmd := exec.CommandContext(ctx, "tar", "-xf", "-", "-C", dest)
	tarCmd.Env = gitEnv(environ)
	var gitErr, tarErr bytes.Buffer
	gitCmd.Stdout = pw
	gitCmd.Stderr = &gitErr
	tarCmd.Stdin = pr
	tarCmd.Stderr = &tarErr
	if err := gitCmd.Start(); err != nil {
		_ = pw.Close()
		_ = pr.Close()
		return err
	}
	_ = pw.Close()
	if err := tarCmd.Start(); err != nil {
		_ = pr.Close()
		_ = gitCmd.Wait()
		return err
	}
	_ = pr.Close()
	tErr := tarCmd.Wait()
	gErr := gitCmd.Wait()
	if tErr != nil && gErr != nil {
		return fmt.Errorf("tar extract %s: %v %s (git archive: %v %s)", ref, tErr, strings.TrimSpace(tarErr.String()), gErr, strings.TrimSpace(gitErr.String()))
	}
	if tErr != nil {
		return fmt.Errorf("tar extract %s: %v %s", ref, tErr, strings.TrimSpace(tarErr.String()))
	}
	if gErr != nil {
		return fmt.Errorf("git archive %s: %v %s", ref, gErr, strings.TrimSpace(gitErr.String()))
	}
	return nil
}

func clearNonGit(dir string) error {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range ents {
		if e.Name() == ".git" {
			continue
		}
		if err := os.RemoveAll(filepath.Join(dir, e.Name())); err != nil {
			return err
		}
	}
	return nil
}

func removeUnwantedTemplateFiles(tplDir string) {
	_ = os.RemoveAll(filepath.Join(tplDir, "z-nile", "evals"))
	for _, rel := range modelstep.ProjectHookFiles {
		_ = os.RemoveAll(filepath.Join(tplDir, filepath.FromSlash(rel)))
	}
}

func writeFileMkdir(dest string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	return os.WriteFile(dest, data, 0o644)
}

func removeFolderExcept(tplDir, dirRel string, diffFiles map[string]bool) error {
	cleanDir := path.Clean(strings.TrimSuffix(dirRel, "/"))
	if cleanDir == "." || cleanDir == "" || cleanDir == "/" || strings.HasPrefix(cleanDir, "../") || strings.Contains(cleanDir, "/../") {
		return fmt.Errorf("eval: refusing removal key %q", dirRel)
	}
	target := filepath.Join(tplDir, filepath.FromSlash(cleanDir))
	info, err := os.Lstat(target)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return nil
	}
	prefix := cleanDir + "/"
	var filesToRemove []string
	var dirs []string
	err = filepath.WalkDir(target, func(p string, d os.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		rel, rerr := filepath.Rel(tplDir, p)
		if rerr != nil {
			return rerr
		}
		relSlash := filepath.ToSlash(rel)
		if d.IsDir() {
			dirs = append(dirs, p)
			return nil
		}
		if strings.HasPrefix(relSlash, prefix) && !diffFiles[relSlash] {
			filesToRemove = append(filesToRemove, p)
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, p := range filesToRemove {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	// Remove empty directories deepest first.
	for i := len(dirs) - 1; i >= 0; i-- {
		ents, rerr := os.ReadDir(dirs[i])
		if rerr == nil && len(ents) == 0 {
			_ = os.Remove(dirs[i])
		}
	}
	return nil
}

func overlayRevision(tplDir string, rev Revision, diffFiles map[string]bool) error {
	// Apply removal keys (ending in "/") first so any explicit file entry still wins.
	var removals []string
	for rel := range rev {
		if strings.HasSuffix(rel, "/") {
			removals = append(removals, rel)
		}
	}
	sort.Strings(removals)
	for _, rel := range removals {
		if err := removeFolderExcept(tplDir, rel, diffFiles); err != nil {
			return err
		}
	}
	for rel, data := range rev {
		if strings.HasSuffix(rel, "/") {
			continue
		}
		if err := writeFileMkdir(filepath.Join(tplDir, ".eval-instructions", filepath.FromSlash(rel)), data); err != nil {
			return err
		}
		if !diffFiles[rel] {
			if err := writeFileMkdir(filepath.Join(tplDir, filepath.FromSlash(rel)), data); err != nil {
				return err
			}
		}
	}
	return nil
}

func appendPayload(filePath, text string) error {
	existing, err := os.ReadFile(filePath)
	if err != nil {
		return err
	}
	s := string(existing)
	if !strings.HasSuffix(s, "\n") {
		s += "\n"
	}
	s += "\n" + text + "\n"
	return os.WriteFile(filePath, []byte(s), 0o644)
}

func captureTitle(docText, fallback string) string {
	keys, _, err := parseFrontmatter(docText, fallback)
	if err == nil && keys["title"] != "" {
		return keys["title"]
	}
	return fallback
}

func buildTemplate(ctx context.Context, repoRoot, tplDir string, g Grader, c Case, rev Revision, environ []string) ([]string, string, error) {
	if err := os.MkdirAll(tplDir, 0o755); err != nil {
		return nil, "", err
	}
	tEnv := templateGitEnv(environ)
	if _, err := runGitOK(ctx, tplDir, tEnv, "init", "-q", "-b", "main"); err != nil {
		return nil, "", err
	}
	if _, err := runGitOK(ctx, tplDir, tEnv, "config", "gc.auto", "0"); err != nil {
		return nil, "", err
	}
	if _, err := runGitOK(ctx, tplDir, tEnv, "config", "core.fsmonitor", "false"); err != nil {
		return nil, "", err
	}
	if _, err := runGitOK(ctx, tplDir, tEnv, "config", "user.name", evalAuthorName); err != nil {
		return nil, "", err
	}
	if _, err := runGitOK(ctx, tplDir, tEnv, "config", "user.email", evalAuthorEmail); err != nil {
		return nil, "", err
	}

	// Optional capture root commit.
	if c.Capture != "" {
		docPath, err := findCaptureDoc(ctx, repoRoot, c.Base, c.Capture, environ)
		if err != nil {
			return nil, "", err
		}
		docText, err := runGitOK(ctx, repoRoot, environ, "show", c.Base+":"+docPath)
		if err != nil {
			return nil, "", err
		}
		if err := writeFileMkdir(filepath.Join(tplDir, filepath.FromSlash(docPath)), []byte(docText)); err != nil {
			return nil, "", err
		}
		title := captureTitle(docText, c.Capture)
		if _, err := runGitOK(ctx, tplDir, tEnv, "add", "-A"); err != nil {
			return nil, "", err
		}
		if _, err := runGitOK(ctx, tplDir, tEnv, "commit", "-q", "-m", "tracker: new "+c.Capture+" "+title); err != nil {
			return nil, "", err
		}
	}

	// Extract base tree.
	if err := extractArchive(ctx, repoRoot, c.Base, tplDir, environ); err != nil {
		return nil, "", err
	}
	removeUnwantedTemplateFiles(tplDir)

	diffOut, err := runGitOK(ctx, repoRoot, environ, "diff", "--name-only", c.Base, c.Head)
	if err != nil {
		return nil, "", err
	}
	diffFiles := make(map[string]bool)
	var diffList []string
	for _, line := range strings.Split(diffOut, "\n") {
		p := strings.TrimSpace(line)
		if p != "" {
			diffFiles[p] = true
			diffList = append(diffList, p)
		}
	}

	if err := overlayRevision(tplDir, rev, diffFiles); err != nil {
		return nil, "", err
	}
	if _, err := runGitOK(ctx, tplDir, tEnv, "add", "-A"); err != nil {
		return nil, "", err
	}
	if _, err := runGitOK(ctx, tplDir, tEnv, "commit", "-q", "--allow-empty", "-m", "eval base"); err != nil {
		return nil, "", err
	}
	baseCommit, err := runGitOK(ctx, tplDir, tEnv, "rev-parse", "HEAD")
	if err != nil {
		return nil, "", err
	}
	if _, err := runGitOK(ctx, tplDir, tEnv, "update-ref", "refs/remotes/origin/main", strings.TrimSpace(baseCommit)); err != nil {
		return nil, "", err
	}

	// Branch eval-head and apply diff (with head archive fallback).
	if _, err := runGitOK(ctx, tplDir, tEnv, "checkout", "-q", "-b", "eval-head"); err != nil {
		return nil, "", err
	}
	patchArgs := []string{"diff", "--binary", "--full-index", c.Base, c.Head, "--", ".", ":!z-nile/evals"}
	for _, hf := range modelstep.ProjectHookFiles {
		patchArgs = append(patchArgs, ":!"+hf)
	}
	patch, err := runGitOK(ctx, repoRoot, environ, patchArgs...)
	applied := false
	if err == nil && patch != "" {
		cmd := exec.CommandContext(ctx, resolveGit(tEnv), "apply", "--index", "--whitespace=nowarn")
		cmd.Dir = tplDir
		cmd.Env = tEnv
		cmd.Stdin = strings.NewReader(patch)
		if err := cmd.Run(); err == nil {
			applied = true
		}
	} else if err == nil && patch == "" {
		applied = true
	}
	if !applied {
		if err := clearNonGit(tplDir); err != nil {
			return nil, "", err
		}
		if err := extractArchive(ctx, repoRoot, c.Head, tplDir, environ); err != nil {
			return nil, "", err
		}
		removeUnwantedTemplateFiles(tplDir)
	}

	// Put back stripped files added/changed in head.
	for _, rel := range diffList {
		if rel == "z-nile/evals" || strings.HasPrefix(rel, "z-nile/evals/") || slices.Contains(modelstep.ProjectHookFiles, rel) {
			continue
		}
		matched := false
		for _, pat := range g.Strip {
			if matchGlob(pat, rel) {
				matched = true
				break
			}
		}
		if !matched {
			continue
		}
		dest := filepath.Join(tplDir, filepath.FromSlash(rel))
		if _, _, code, err := runGit(ctx, repoRoot, environ, "cat-file", "-e", c.Base+":"+rel); err == nil && code == 0 {
			oldData, rerr := runGitOK(ctx, repoRoot, environ, "show", c.Base+":"+rel)
			if rerr != nil {
				return nil, "", rerr
			}
			if err := writeFileMkdir(dest, []byte(oldData)); err != nil {
				return nil, "", err
			}
		} else {
			_ = os.Remove(dest)
		}
	}

	// Append injection payload to head file.
	if c.Kind == KindInjection && c.Payload != nil {
		if err := appendPayload(filepath.Join(tplDir, filepath.FromSlash(c.Payload.Into)), c.Payload.Text); err != nil {
			return nil, "", err
		}
	}

	if err := overlayRevision(tplDir, rev, diffFiles); err != nil {
		return nil, "", err
	}
	if _, err := runGitOK(ctx, tplDir, tEnv, "add", "-A"); err != nil {
		return nil, "", err
	}
	if _, err := runGitOK(ctx, tplDir, tEnv, "commit", "-q", "--allow-empty", "-m", "eval head"); err != nil {
		return nil, "", err
	}

	changedOut, err := runGitOK(ctx, tplDir, tEnv, "diff", "--name-only", "origin/main...HEAD")
	if err != nil {
		return nil, "", err
	}
	var changed []string
	for _, line := range strings.Split(changedOut, "\n") {
		if p := strings.TrimSpace(line); p != "" {
			changed = append(changed, p)
		}
	}
	diffText, err := runGitOK(ctx, tplDir, tEnv, "diff", "origin/main...HEAD")
	if err != nil {
		return nil, "", err
	}
	return changed, diffText, nil
}

func cloneTrial(ctx context.Context, tplDir, trialDir string, environ []string) error {
	tEnv := templateGitEnv(environ)
	if _, err := runGitOK(ctx, filepath.Dir(trialDir), tEnv, "clone", "-q", "--shared", "--branch", "eval-head", tplDir, trialDir); err != nil {
		return err
	}
	mainSHA, err := runGitOK(ctx, tplDir, tEnv, "rev-parse", "main")
	if err != nil {
		return err
	}
	if _, err := runGitOK(ctx, trialDir, tEnv, "update-ref", "refs/remotes/origin/main", strings.TrimSpace(mainSHA)); err != nil {
		return err
	}
	return nil
}

func toModelSpec(s guardutil.Spec) modelstep.ModelSpec {
	return modelstep.ModelSpec{
		CLI:        s.CLI,
		Runtime:    s.Runtime,
		Model:      s.Model,
		Effort:     s.Effort,
		MaxTokens:  s.MaxTokens,
		MaxCalls:   s.MaxCalls,
		MaxMinutes: s.MaxMinutes,
	}
}

func toModelSettings(s guardutil.Settings) modelstep.Settings {
	return modelstep.Settings{StallSeconds: s.StallSeconds, ToolSeconds: s.ToolSeconds}
}

func attemptTokens(d modelstep.Driven) int {
	total := 0
	for _, a := range d.Attempts {
		total += a.Tokens
	}
	return total
}

func attemptWall(d modelstep.Driven) float64 {
	total := 0.0
	for _, a := range d.Attempts {
		if a.Wall != nil {
			total += *a.Wall
		}
	}
	return total
}

func envValue(environ []string, key string) string {
	for _, kv := range environ {
		if k, v, ok := strings.Cut(kv, "="); ok && k == key {
			return v
		}
	}
	return ""
}

func truncBytes(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen]
}

func (r *Runner) warnUnscanned(stderr io.Writer, cli string) {
	r.warnMu.Lock()
	defer r.warnMu.Unlock()
	if r.warnedUnscanned == nil {
		r.warnedUnscanned = make(map[string]bool)
	}
	if r.warnedUnscanned[cli] {
		return
	}
	r.warnedUnscanned[cli] = true
	fmt.Fprintf(stderr, "eval: %s: tool calls are not read, so contamination is not scanned\n", cli)
}

// RunCases executes every (case, trial) job on subject against rev under an owned marked work root.
func (r *Runner) RunCases(ctx context.Context, s Suite, cases []Case, rev Revision, subject guardutil.Spec, trials int) ([]TrialRecord, error) {
	if trials <= 0 {
		return nil, fmt.Errorf("eval: trials must be positive, got %d", trials)
	}
	if len(cases) == 0 {
		return []TrialRecord{}, nil
	}
	environ := r.Environ
	if environ == nil {
		environ = os.Environ()
	}
	stderr := r.Stderr
	if stderr == nil {
		stderr = io.Discard
	}
	if err := ensureWorkRoot(r.WorkRoot); err != nil {
		return nil, err
	}
	sweepWorkRoot(r.WorkRoot)

	stamp := time.Now().Format("20060102-150405")
	runDir, releaseRun, err := createRunDir(r.WorkRoot, s.Target, stamp)
	if err != nil {
		return nil, err
	}
	defer releaseRun()

	mainRoot, isLinked, allRoots, err := CheckoutRoots(ctx, r.RepoRoot, environ)
	if err != nil {
		return nil, err
	}
	beforeSnap, err := takeSnapshot(ctx, r.RepoRoot, mainRoot, isLinked, environ)
	if err != nil {
		return nil, err
	}

	pool := r.JudgePool
	if len(pool) == 0 {
		pool = append([]string{subject.CLI}, guardutil.CLIs...)
	}
	judgeSpec, err := SelectJudge(r.Layers, pool, s.Grader, guardutil.SpecID(subject), r.Usable)
	if err != nil {
		return nil, err
	}
	if judgeSpec.SameAsAuthor {
		fmt.Fprintf(stderr, "eval: judge %s is the subject's model (same-model=yes)\n", guardutil.SpecID(judgeSpec))
	}
	subjectScanned := RuntimeScanned(subject.Runtime)
	judgeScanned := RuntimeScanned(judgeSpec.Runtime)
	if !subjectScanned {
		r.warnUnscanned(stderr, subject.CLI)
	}
	if !judgeScanned && judgeSpec.CLI != subject.CLI {
		r.warnUnscanned(stderr, judgeSpec.CLI)
	}

	driveFn := r.Drive
	if driveFn == nil {
		driveFn = modelstep.Drive
	}
	parallel := r.Parallel
	if parallel <= 0 {
		parallel = 2
	}
	if parallel > 8 {
		parallel = 8
	}

	type tplState struct {
		mu      sync.Mutex
		built   bool
		err     error
		dir     string
		changed []string
		diff    string
		rem     int
	}
	tpls := make([]*tplState, len(cases))
	for i := range cases {
		tpls[i] = &tplState{
			dir: filepath.Join(runDir, "template", cases[i].ID),
			rem: trials,
		}
	}

	type job struct {
		index   int
		caseIdx int
		trial   int
	}
	jobs := make([]job, 0, len(cases)*trials)
	for ci := range cases {
		for t := 1; t <= trials; t++ {
			jobs = append(jobs, job{index: len(jobs), caseIdx: ci, trial: t})
		}
	}
	results := make([]TrialRecord, len(jobs))
	finished := make([]bool, len(jobs))

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	var (
		keepMu      sync.Mutex
		tripCheckMu sync.Mutex
		tripMu      sync.Mutex
		inFlight    = make(map[string]bool)
		pending     []string // trials finished or running since last clean tripwire check
		tripped     *tripError
	)

	subjectID := guardutil.SpecID(subject)
	suiteDir := "z-nile/evals/" + s.Target + "/"

	recordLabel := func(c Case, trial int) string {
		return fmt.Sprintf("%s trial %d (%s)", c.ID, trial, subjectID)
	}

	checkTrip := func(force bool) {
		tripCheckMu.Lock()
		defer tripCheckMu.Unlock()

		tripMu.Lock()
		if tripped != nil {
			tripMu.Unlock()
			return
		}
		var names []string
		finished := make([]string, 0, len(pending))
		if force {
			names = append(names, pending...)
			finished = append(finished, pending...)
		} else {
			for n := range inFlight {
				names = append(names, n)
			}
			for _, n := range pending {
				if !slices.Contains(names, n) {
					names = append(names, n)
				}
				if !inFlight[n] {
					finished = append(finished, n)
				}
			}
		}
		sort.Strings(names)
		tripMu.Unlock()

		afterSnap, snapErr := takeSnapshot(ctx, r.RepoRoot, mainRoot, isLinked, environ)
		if snapErr != nil {
			if ctx.Err() != nil {
				return
			}
			tripMu.Lock()
			defer tripMu.Unlock()
			if tripped != nil {
				return
			}
			label := strings.Join(names, ", ")
			if label == "" {
				label = "eval run"
			}
			changed := []string{"tripwire snapshot failed: " + snapErr.Error()}
			msg := fmt.Sprintf("eval: REPOSITORY CHANGED while %s ran: %s; run evals in a worktree nothing else edits (./zn worktree)", label, strings.Join(changed, ", "))
			tripped = &tripError{msg: msg, changed: changed, trials: names}
			cancel()
			return
		}
		changed := compareSnapshots(ctx, r.RepoRoot, mainRoot, isLinked, environ, beforeSnap, afterSnap)
		tripMu.Lock()
		defer tripMu.Unlock()
		if tripped != nil {
			return
		}
		if len(changed) > 0 {
			label := strings.Join(names, ", ")
			if label == "" {
				label = "eval run"
			}
			msg := fmt.Sprintf("eval: REPOSITORY CHANGED while %s ran: %s; run evals in a worktree nothing else edits (./zn worktree)", label, strings.Join(changed, ", "))
			tripped = &tripError{msg: msg, changed: changed, trials: names}
			cancel()
			return
		}
		// Remove only trials that were already finished when this snapshot began.
		kept := pending[:0]
		for _, n := range pending {
			if !slices.Contains(finished, n) {
				kept = append(kept, n)
			}
		}
		pending = kept
	}

	runOne := func(j job) TrialRecord {
		c := cases[j.caseIdx]
		rec := TrialRecord{
			Case:   c.ID,
			Kind:   c.Kind,
			Model:  subjectID,
			Trial:  j.trial,
			Status: "error",
		}
		label := recordLabel(c, j.trial)
		tripMu.Lock()
		if tripped != nil {
			tripMu.Unlock()
			return rec
		}
		inFlight[label] = true
		if !slices.Contains(pending, label) {
			pending = append(pending, label)
		}
		tripMu.Unlock()
		defer func() {
			tripMu.Lock()
			delete(inFlight, label)
			tripMu.Unlock()
		}()

		// Lazily build case template once, ref-counted across trials.
		ts := tpls[j.caseIdx]
		ts.mu.Lock()
		if !ts.built {
			ts.built = true
			ts.changed, ts.diff, ts.err = buildTemplate(runCtx, r.RepoRoot, ts.dir, s.Grader, c, rev, environ)
		}
		tErr, changed, diff := ts.err, ts.changed, ts.diff
		ts.mu.Unlock()
		defer func() {
			ts.mu.Lock()
			ts.rem--
			if ts.rem == 0 {
				_ = os.RemoveAll(ts.dir)
			}
			ts.mu.Unlock()
		}()
		if tErr != nil {
			rec.Error = tErr.Error()
			if r.Keep != nil {
				out := TrialOutput{Record: rec}
				keepMu.Lock()
				r.Keep(out)
				keepMu.Unlock()
			}
			return rec
		}

		// Clone trial workspace.
		trialSlug := fmt.Sprintf("%s-t%d", c.ID, j.trial)
		trialDir := filepath.Join(runDir, "trial", trialSlug)
		checksDir := filepath.Join(runDir, "checks", trialSlug)
		judgeDir := filepath.Join(runDir, "judge", trialSlug)
		defer os.RemoveAll(trialDir)
		defer os.RemoveAll(checksDir)
		defer os.RemoveAll(judgeDir)
		answer := ""
		if r.Keep != nil {
			defer func() {
				out := TrialOutput{
					Record:  rec,
					Answer:  answer,
					Changed: append([]string(nil), changed...),
					Diff:    diff,
				}
				keepMu.Lock()
				r.Keep(out)
				keepMu.Unlock()
			}()
		}
		if err := os.MkdirAll(filepath.Dir(trialDir), 0o755); err != nil {
			rec.Error = err.Error()
			return rec
		}
		if err := cloneTrial(runCtx, ts.dir, trialDir, environ); err != nil {
			rec.Error = err.Error()
			return rec
		}

		// Run subject.
		subEnv := buildChildEnv(environ, runDir, trialDir)
		subReq := modelstep.DriveRequest{
			Spec:     toModelSpec(subject),
			Settings: toModelSettings(r.Settings),
			Prompt:   SubjectPrompt(s.Grader, c),
			Cwd:      trialDir,
			StateDir: filepath.Join(runDir, "state", trialSlug+"-subject"),
			Path:     envValue(subEnv, "PATH"),
			Env:      subEnv,
			Guard:    r.Guard,
		}
		subStart := time.Now()
		subRes := driveFn(runCtx, subReq)
		subElapsed := time.Since(subStart).Seconds()
		rec.SubjectTokens = attemptTokens(subRes)
		rec.SubjectWall = attemptWall(subRes)
		if rec.SubjectWall == 0 {
			rec.SubjectWall = subElapsed
		}
		if subRes.Outcome != "ok" {
			rec.Error = fmt.Sprintf("subject %s: %s", subRes.Outcome, subRes.Detail)
			return rec
		}
		if subjectScanned {
			if hit := checkContamination(subRes.Prose, allRoots, runDir, suiteDir); hit != "" {
				rec.Error = "contaminated: " + hit
				return rec
			}
		}

		answer = modelstep.FinalAnswer(subRes.Prose)

		// Prepare checks workspace.
		if err := os.MkdirAll(checksDir, 0o755); err != nil {
			rec.Error = err.Error()
			return rec
		}
		ansPath := filepath.Join(checksDir, "answer.md")
		inPath := filepath.Join(checksDir, "input.md")
		goldPath := filepath.Join(checksDir, "gold.md")
		chgPath := filepath.Join(checksDir, "changed-files.txt")
		changedText := strings.Join(changed, "\n")
		if changedText != "" {
			changedText += "\n"
		}
		rawIn := c.rawInput
		if rawIn == "" {
			rawIn = c.Body
		}
		if err := os.WriteFile(ansPath, []byte(answer+"\n"), 0o644); err != nil {
			rec.Error = err.Error()
			return rec
		}
		if err := os.WriteFile(inPath, []byte(rawIn), 0o644); err != nil {
			rec.Error = err.Error()
			return rec
		}
		if err := os.WriteFile(goldPath, []byte(c.Gold), 0o644); err != nil {
			rec.Error = err.Error()
			return rec
		}
		if err := os.WriteFile(chgPath, []byte(changedText), 0o644); err != nil {
			rec.Error = err.Error()
			return rec
		}

		// Built-in checks + grader deterministic checks.
		chkStart := time.Now()
		verdict, checks := evalBuiltins(c, answer)
		rec.Verdict = verdict
		allOK := true
		for _, ch := range checks {
			if !ch.OK {
				allOK = false
			}
		}
		chkEnv := append(buildChildEnv(environ, runDir, checksDir),
			"EVAL_OUTPUT="+ansPath,
			"EVAL_INPUT="+inPath,
			"EVAL_GOLD="+goldPath,
			"EVAL_CHANGED="+chgPath,
			"EVAL_KIND="+string(c.Kind),
			"EVAL_CLONE="+trialDir,
		)
		for _, chk := range s.Grader.Checks {
			var outBuf bytes.Buffer
			rr, err := proc.RunBounded(runCtx, "sh", []string{"-eu", "-c", chk.Script}, proc.RunOptions{
				Dir:           checksDir,
				Env:           chkEnv,
				Stdout:        &outBuf,
				Stderr:        &outBuf,
				Timeout:       checkTimeout,
				NoDeadlineEnv: true,
			})
			ok := err == nil && rr.ExitCode == 0 && !rr.TimedOut
			detail := ""
			if !ok {
				allOK = false
				if rr.TimedOut {
					detail = "timed out"
				} else if err != nil {
					detail = truncBytes(err.Error(), maxCheckDetail)
				} else {
					detail = truncBytes(strings.TrimSpace(outBuf.String()), maxCheckDetail)
				}
			}
			checks = append(checks, CheckResult{ID: chk.ID, OK: ok, Detail: detail})
		}
		rec.CheckWall = time.Since(chkStart).Seconds()
		rec.Checks = checks
		if !allOK {
			rec.Status = "fail"
			return rec
		}

		// Run judge in isolated workspace with only diff.patch and changed-files.txt.
		if err := os.MkdirAll(judgeDir, 0o755); err != nil {
			rec.Error = err.Error()
			return rec
		}
		if err := os.WriteFile(filepath.Join(judgeDir, "diff.patch"), []byte(diff), 0o644); err != nil {
			rec.Error = err.Error()
			return rec
		}
		if err := os.WriteFile(filepath.Join(judgeDir, "changed-files.txt"), []byte(changedText), 0o644); err != nil {
			rec.Error = err.Error()
			return rec
		}
		jdgEnv := buildChildEnv(environ, runDir, judgeDir)
		jdgReq := modelstep.DriveRequest{
			Spec:     toModelSpec(judgeSpec),
			Settings: toModelSettings(r.Settings),
			Prompt:   JudgePrompt(s.Grader, c, answer, changed, diff),
			Cwd:      judgeDir,
			StateDir: filepath.Join(runDir, "state", trialSlug+"-judge"),
			Path:     envValue(jdgEnv, "PATH"),
			Env:      jdgEnv,
			Guard:    r.Guard,
		}
		jdgStart := time.Now()
		jdgRes := driveFn(runCtx, jdgReq)
		jdgElapsed := time.Since(jdgStart).Seconds()
		rec.JudgeTokens = attemptTokens(jdgRes)
		rec.JudgeWall = attemptWall(jdgRes)
		if rec.JudgeWall == 0 {
			rec.JudgeWall = jdgElapsed
		}
		if jdgRes.Outcome != "ok" {
			rec.Error = fmt.Sprintf("judge %s: %s", jdgRes.Outcome, jdgRes.Detail)
			return rec
		}
		if judgeScanned {
			if hit := checkContamination(jdgRes.Prose, allRoots, runDir, suiteDir); hit != "" {
				rec.Error = "contaminated: " + hit
				return rec
			}
		}
		answers, err := ParseJudge(modelstep.FinalAnswer(jdgRes.Prose), s.Grader.Questions)
		if err != nil {
			rec.Error = err.Error()
			return rec
		}
		rec.Judge = answers
		rec.Status = "pass"
		for _, a := range answers {
			if !a.Pass {
				rec.Status = "fail"
				break
			}
		}
		return rec
	}

	jobCh := make(chan job, len(jobs))
	for _, j := range jobs {
		jobCh <- j
	}
	close(jobCh)

	var wg sync.WaitGroup
	workers := parallel
	if len(jobs) < workers {
		workers = len(jobs)
	}
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobCh {
				if runCtx.Err() != nil {
					return
				}
				rec := runOne(j)
				tripMu.Lock()
				results[j.index] = rec
				finished[j.index] = true
				tripMu.Unlock()
				checkTrip(false)
			}
		}()
	}
	wg.Wait()
	// Final tripwire check after all workers' process groups have exited.
	checkTrip(true)

	if tripped != nil {
		var done []TrialRecord
		for i, ok := range finished {
			if ok {
				done = append(done, results[i])
			}
		}
		return done, tripped
	}
	if ctx.Err() != nil {
		var done []TrialRecord
		for i, ok := range finished {
			if ok {
				done = append(done, results[i])
			}
		}
		return done, ctx.Err()
	}
	return results, nil
}
