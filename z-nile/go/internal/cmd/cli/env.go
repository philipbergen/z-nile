package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"znile/internal/fsx"
	"znile/internal/gitx"
	"znile/internal/projects"
)

const (
	defaultGitTimeout = 30 * time.Second
	specTraceMarker   = "/.cache/spec-trace/"
)

var (
	specTraceNameRe = regexp.MustCompile(`^[a-z][a-z-]*$`)
	specTraceLeafRe = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)
)

// EnvLookup returns the first value for key in env, or os.Getenv(key) when env is nil.
func EnvLookup(env []string, key string) string {
	if env == nil {
		return os.Getenv(key)
	}
	prefix := key + "="
	for _, kv := range env {
		if strings.HasPrefix(kv, prefix) {
			return kv[len(prefix):]
		}
	}
	return ""
}

// PhysicalDir returns the canonical symlink-resolved absolute path of dir.
func PhysicalDir(dir string) (string, error) {
	if dir == "" {
		dir = "."
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(abs)
}

// GitRun executes git in dir with env under ctx (defaulting to a 30s timeout) and returns raw outputs and exit code.
func GitRun(ctx context.Context, dir string, env []string, args ...string) (stdout, stderr string, exitCode int, err error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, defaultGitTimeout)
		defer cancel()
	}
	lookupEnv := env
	if lookupEnv == nil {
		lookupEnv = os.Environ()
	}
	if ctx.Err() != nil {
		gitPath, lookErr := gitx.LookGitInEnv(dir, lookupEnv)
		if lookErr != nil {
			return "", "", -1, lookErr
		}
		return runGit(ctx, gitPath, dir, env, args)
	}
	if errOut, code, e, ok := gitx.FetchAnswerWithContext(ctx, dir, env, args); ok {
		return "", errOut, code, e // a quiet fetch from a local origin whose outcome is sure (f0643)
	}
	if out, errOut, code, e, ok := gitx.NativeWriteWithContext(ctx, dir, env, args); ok {
		return out, errOut, code, e
	}
	if out, errOut, code, e, ok := gitx.NativeWithContext(ctx, dir, env, args); ok {
		return out, errOut, code, e
	}
	if out, errOut, code, e, ok := gitx.ReadAnswer(ctx, dir, env, args); ok {
		return out, errOut, code, e
	}
	gitPath, lookErr := gitx.LookGitInEnv(dir, lookupEnv)
	if lookErr != nil {
		return "", "", -1, lookErr
	}
	// A location, remote or config query is answered by the memo while the files its answer depends on are unchanged.
	return gitx.RecallWithContext(ctx, dir, env, args, func() (string, string, int, error) {
		out, errOut, code, runErr := runGit(ctx, gitPath, dir, env, args)
		if !gitx.IsReadOnlyGitArgs(args) {
			gitx.InvalidateSession(ctx)
		}
		return out, errOut, code, runErr
	})
}

// runGit starts one git for GitRun.
func runGit(ctx context.Context, gitPath, dir string, env, args []string) (stdout, stderr string, exitCode int, err error) {
	cmd := exec.CommandContext(ctx, gitPath, args...)
	if len(cmd.Args) > 0 {
		cmd.Args[0] = "git"
	}
	if env != nil {
		cmd.Env = env
	}
	if dir != "" {
		cmd.Dir = dir
	}
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	runErr := cmd.Run()
	if runErr != nil {
		code := -1
		var exitErr *exec.ExitError
		if errors.As(runErr, &exitErr) {
			code = exitErr.ExitCode()
		}
		return outBuf.String(), errBuf.String(), code, runErr
	}
	return outBuf.String(), errBuf.String(), 0, nil
}

// HereDir returns ZN_CWD when ZN_TOP matches the physical path of dir, or "" otherwise.
func HereDir(dir string, env []string) string {
	top := EnvLookup(env, "ZN_TOP")
	rel := EnvLookup(env, "ZN_CWD")
	if top == "" || rel == "" {
		return ""
	}
	phys, err := PhysicalDir(dir)
	if err != nil || phys != top {
		return ""
	}
	return rel
}

// CallerPath formats repo-relative path rel for the caller's directory or ZN_ABSOLUTE_PATHS=1.
func CallerPath(dir string, env []string, rel string) string {
	if EnvLookup(env, "ZN_ABSOLUTE_PATHS") == "1" {
		base := dir
		if base == "" {
			if wd, err := os.Getwd(); err == nil {
				base = wd
			}
		} else if abs, err := filepath.Abs(base); err == nil {
			base = abs
		}
		return strings.TrimRight(base, "/") + "/" + rel
	}
	from := HereDir(dir, env)
	if from == "" {
		return rel
	}
	a := strings.Split(from, "/")
	b := strings.Split(rel, "/")
	i := 0
	for i < len(a) && i < len(b) && a[i] == b[i] {
		i++
	}
	parts := make([]string, 0, len(a)-i+len(b)-i)
	for j := i; j < len(a); j++ {
		parts = append(parts, "..")
	}
	for j := i; j < len(b); j++ {
		parts = append(parts, b[j])
	}
	if len(parts) == 0 {
		return "."
	}
	return strings.Join(parts, "/")
}

// GuardRepoRoot refuses to run if git resolves a different repository root or .git directory than dir.
func GuardRepoRoot(ctx context.Context, dir string, env []string) error {
	here, err := PhysicalDir(dir)
	if err != nil {
		return fmt.Errorf("refusing to run: cannot resolve physical directory for %q: %w", dir, err)
	}
	topOut, _, topCode, topErr := GitRun(ctx, dir, env, "rev-parse", "--show-toplevel")
	if topErr == nil && topCode == 0 {
		topRaw := strings.TrimSpace(topOut)
		topPhys := topRaw
		if p, perr := PhysicalDir(topRaw); perr == nil {
			topPhys = p
		}
		if topPhys != here {
			return fmt.Errorf("refusing to run: git's repository root is %q, not %q (is .git missing here?)", topRaw, here)
		}
	}
	dirOut, _, dirCode, dirErr := GitRun(ctx, dir, env, "rev-parse", "--absolute-git-dir")
	if dirErr == nil && dirCode == 0 {
		gitDirRaw := strings.TrimSpace(dirOut)
		dotGit := filepath.Join(here, ".git")
		var own string
		if info, serr := os.Stat(dotGit); serr == nil {
			if info.IsDir() {
				own = dotGit
			} else {
				if raw, rerr := os.ReadFile(dotGit); rerr == nil {
					line := strings.TrimSpace(string(raw))
					if nl := strings.IndexByte(line, '\n'); nl >= 0 {
						line = strings.TrimSpace(line[:nl])
					}
					if strings.HasPrefix(line, "gitdir:") {
						target := strings.TrimSpace(strings.TrimPrefix(line, "gitdir:"))
						if target != "" {
							if filepath.IsAbs(target) {
								own = target
							} else {
								own = filepath.Join(here, target)
							}
						}
					}
				}
			}
		}
		used, usedErr := PhysicalDir(gitDirRaw)
		if usedErr != nil {
			used = gitDirRaw
		}
		ownPhys := ""
		var ownErr error
		if own != "" {
			ownPhys, ownErr = PhysicalDir(own)
		}
		if own == "" || ownErr != nil || usedErr != nil || ownPhys != used {
			return fmt.Errorf("refusing to run: git's repository is %q, not this checkout's own .git in %q", used, here)
		}
	}
	return nil
}

// HasOrigin reports whether dir has a configured git remote named origin.
func HasOrigin(ctx context.Context, dir string, env []string) bool {
	_, _, code, err := GitRun(ctx, dir, env, "remote", "get-url", "origin")
	return err == nil && code == 0
}

// MainRoot returns the main checkout directory reported first by git worktree list --porcelain.
func MainRoot(ctx context.Context, dir string, env []string) (string, error) {
	out, stderr, code, err := GitRun(ctx, dir, env, "worktree", "list", "--porcelain")
	if err != nil || code != 0 {
		return "", fmt.Errorf("git worktree list failed: %s", strings.TrimSpace(stderr))
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "worktree ") {
			p := strings.TrimPrefix(line, "worktree ")
			if p != "" {
				return p, nil
			}
		}
	}
	return "", errors.New("git worktree list returned no worktree root")
}

// InMainCheckout reports whether dir's git top-level directory is the main checkout.
func InMainCheckout(ctx context.Context, dir string, env []string) (bool, error) {
	topOut, stderr, code, err := GitRun(ctx, dir, env, "rev-parse", "--show-toplevel")
	if err != nil || code != 0 {
		return false, fmt.Errorf("git rev-parse --show-toplevel failed: %s", strings.TrimSpace(stderr))
	}
	mainRoot, err := MainRoot(ctx, dir, env)
	if err != nil {
		return false, err
	}
	top := strings.TrimSpace(topOut)
	if top == mainRoot {
		return true, nil
	}
	topPhys, err1 := PhysicalDir(top)
	mainPhys, err2 := PhysicalDir(mainRoot)
	return err1 == nil && err2 == nil && topPhys == mainPhys, nil
}

// RefuseInMainCheckout returns an error when dir has an origin remote and is the main checkout.
func RefuseInMainCheckout(ctx context.Context, dir string, env []string, what, target, rerun string) error {
	if !HasOrigin(ctx, dir, env) {
		return nil
	}
	inMain, err := InMainCheckout(ctx, dir, env)
	if err != nil {
		return err
	}
	if !inMain {
		return nil
	}
	if target == "" {
		target = "<target>"
	}
	there := fmt.Sprintf("cd \"$(zn worktree %s)\"", target)
	if rerun != "" {
		return fmt.Errorf("%s must run inside a worktree: %s && %s", what, there, rerun)
	}
	return fmt.Errorf("%s must run inside a worktree: %s", what, there)
}

// PromptPath returns the path of raftID's ignored prompt.md in the main checkout.
func PromptPath(ctx context.Context, dir string, env []string, root, raftID string) (string, error) {
	mainRoot, err := MainRoot(ctx, dir, env)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s/%s/rafts/active/%s/prompt.md", mainRoot, root, raftID), nil
}

// ListedRoot resolves the single project root selected by --project or ZN_CWD, or ("", false, nil) for all projects.
func ListedRoot(dir string, env []string, opts map[string][]string, reg projects.Registry) (string, bool, error) {
	if vals, ok := opts["--project"]; ok && len(vals) > 0 {
		name := vals[0]
		if p, found := reg.Named(name); found {
			return p.Root, true, nil
		}
		names := make([]string, 0, len(reg.Projects))
		for _, q := range reg.Projects {
			names = append(names, q.Name)
		}
		return "", false, fmt.Errorf("--project %s: not a project in %s (%s)", name, projects.File, strings.Join(names, ", "))
	}
	here := HereDir(dir, env)
	if here == "" {
		return "", false, nil
	}
	if p, found := reg.InDir(here); found {
		return p.Root, true, nil
	}
	return "", false, nil
}

// RecordSpecTrace validates every colon-separated ZN_SPEC_TRACE directory before atomically recording name in each.
func RecordSpecTrace(raw, name string) error {
	if raw == "" {
		return nil
	}
	if !specTraceNameRe.MatchString(name) {
		return fmt.Errorf("zn: ZN_SPEC_TRACE invalid command name: %s", name)
	}
	entries := strings.Split(raw, ":")
	for _, entry := range entries {
		badErr := fmt.Errorf("zn: ZN_SPEC_TRACE entry %s is not a .cache/spec-trace/<name> directory by its physical path", entry)
		if entry == "" || !strings.HasPrefix(entry, "/") || strings.HasSuffix(entry, "/") {
			return badErr
		}
		info, err := os.Stat(entry)
		if err != nil || !info.IsDir() {
			return badErr
		}
		phys, err := PhysicalDir(entry)
		if err != nil || phys != entry {
			return badErr
		}
		idx := strings.LastIndex(entry, specTraceMarker)
		if idx < 0 {
			return badErr
		}
		leaf := entry[idx+len(specTraceMarker):]
		if leaf == "" || leaf == "." || leaf == ".." || strings.Contains(leaf, "/") || !specTraceLeafRe.MatchString(leaf) {
			return badErr
		}
	}
	for _, entry := range entries {
		if err := fsx.ReplaceFile(filepath.Join(entry, name), []byte{}, 0o644); err != nil {
			return fmt.Errorf("zn: cannot record the spec trace in %s: %w", entry, err)
		}
	}
	return nil
}
