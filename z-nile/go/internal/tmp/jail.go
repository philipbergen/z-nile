package tmp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"znile/internal/proc"
)

func ensureCacheDir(dir string) error {
	cache := filepath.Join(dir, ".cache")
	info, err := os.Lstat(cache)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return os.Mkdir(cache, 0o755)
		}
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return fmt.Errorf("%s %s", cache, NotPlainFolderMsg)
	}
	return nil
}

// PrepareCaches ensures a plain .cache directory exists inside each checkout (direct child with .git)
// and each project home (registered in projects.toml via HomesOf, or holding .tracker) inside tree.
func PrepareCaches(tree string) ([]string, error) {
	physTree, err := physicalDir(tree)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(physTree)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var caches []string
	addCache := func(ownerDir string) error {
		if err := ensureCacheDir(ownerDir); err != nil {
			return err
		}
		c := filepath.Join(ownerDir, ".cache")
		if !seen[c] {
			seen[c] = true
			caches = append(caches, c)
		}
		return nil
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		sub := filepath.Join(physTree, e.Name())
		if info, lerr := os.Lstat(sub); lerr != nil || info.Mode()&os.ModeSymlink != 0 {
			continue
		}
		if _, gerr := os.Lstat(filepath.Join(sub, ".git")); gerr == nil {
			if err := addCache(sub); err != nil {
				return nil, err
			}
			for _, home := range HomesOf(sub) {
				info, lerr := os.Lstat(home)
				if lerr != nil || info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
					continue
				}
				if err := addCache(home); err != nil {
					return nil, err
				}
			}
		}
		if _, terr := os.Lstat(filepath.Join(sub, ".tracker")); terr == nil {
			if err := addCache(sub); err != nil {
				return nil, err
			}
		}
		children, rerr := os.ReadDir(sub)
		if rerr != nil {
			continue
		}
		for _, ch := range children {
			if !ch.IsDir() || strings.HasPrefix(ch.Name(), ".") {
				continue
			}
			home := filepath.Join(sub, ch.Name())
			if info, lerr := os.Lstat(home); lerr != nil || info.Mode()&os.ModeSymlink != 0 {
				continue
			}
			if _, terr := os.Lstat(filepath.Join(home, ".tracker")); terr == nil {
				if err := addCache(home); err != nil {
					return nil, err
				}
			}
		}
	}
	sort.Strings(caches)
	return caches, nil
}

// resolveGitCommonDir returns the real git common directory for checkout (handling both normal
// repositories where .git is a directory and worktrees where .git is a gitdir file).
func resolveGitCommonDir(checkout string) string {
	dotGit := filepath.Join(checkout, ".git")
	info, err := os.Lstat(dotGit)
	if err != nil {
		return ""
	}
	if info.IsDir() {
		if phys, err := filepath.EvalSymlinks(dotGit); err == nil {
			return phys
		}
		return dotGit
	}
	if !info.Mode().IsRegular() {
		return ""
	}
	b, err := os.ReadFile(dotGit)
	if err != nil {
		return ""
	}
	line := strings.TrimSpace(string(b))
	if !strings.HasPrefix(line, "gitdir:") {
		return ""
	}
	gitDir := strings.TrimSpace(strings.TrimPrefix(line, "gitdir:"))
	if !filepath.IsAbs(gitDir) {
		gitDir = filepath.Join(checkout, gitDir)
	}
	if cb, cerr := os.ReadFile(filepath.Join(gitDir, "commondir")); cerr == nil {
		common := strings.TrimSpace(string(cb))
		if common != "" {
			if !filepath.IsAbs(common) {
				common = filepath.Join(gitDir, common)
			}
			gitDir = common
		}
	}
	if phys, err := filepath.EvalSymlinks(gitDir); err == nil {
		return phys
	}
	return filepath.Clean(gitDir)
}

func appendColonPath(base, add string) string {
	if add == "" {
		return base
	}
	parts := dedupStrings(append(strings.Split(base, ":"), add))
	return strings.Join(parts, ":")
}

// BuildJailPlan validates tree is a direct child of a .cache/.tmp, prepares its .jail-tmp and .cache folders,
// and returns the sandbox-exec argv, cwd, and env additions.
func BuildJailPlan(tree string, argv []string, inh Inherited) (JailPlan, error) {
	if tree == "" {
		return JailPlan{}, errors.New("empty tree path")
	}
	if len(argv) == 0 {
		return JailPlan{}, errors.New("missing command after --")
	}
	info, err := os.Lstat(tree)
	if err != nil {
		return JailPlan{}, err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return JailPlan{}, fmt.Errorf("%s is not a plain folder made by tmp new", tree)
	}
	physTree, err := filepath.EvalSymlinks(tree)
	if err != nil {
		return JailPlan{}, err
	}
	tmpRoot, _, ok := SplitDirectChild(physTree)
	if !ok {
		return JailPlan{}, fmt.Errorf("%s is not a direct child of a .cache/.tmp folder", tree)
	}
	outerCache := filepath.Dir(tmpRoot)
	outerCheckout := filepath.Dir(outerCache)
	jailTmp := filepath.Join(physTree, ".jail-tmp")
	if err := ensurePlainDir(jailTmp); err != nil {
		return JailPlan{}, err
	}
	caches, err := PrepareCaches(physTree)
	if err != nil {
		return JailPlan{}, err
	}
	profile := JailProfile(physTree, caches)
	realGit := inh.RealGit
	outerGit := inh.Common
	if outerGit == "" {
		outerGit = resolveGitCommonDir(outerCheckout)
	}
	if outerGit == "" {
		outerGit = filepath.Join(outerCheckout, ".git")
	}
	if realGit == "" {
		realGit = outerGit
	} else {
		realGit = appendColonPath(realGit, outerGit)
	}
	ceilings := appendColonPath(inh.Ceilings, outerCache)
	env := []string{
		"TMPDIR=" + jailTmp,
		"GIT_CEILING_DIRECTORIES=" + ceilings,
		"PICKMAN_FENCE_REAL_GIT=" + realGit,
	}
	fullArgv := make([]string, 0, len(argv)+3)
	fullArgv = append(fullArgv, "sandbox-exec", "-p", profile)
	fullArgv = append(fullArgv, argv...)
	return JailPlan{
		Argv: fullArgv,
		Cwd:  physTree,
		Env:  env,
	}, nil
}

func mergeEnv(base, overrides []string) []string {
	keys := map[string]string{}
	var order []string
	put := func(kv string) {
		eq := strings.IndexByte(kv, '=')
		if eq <= 0 {
			return
		}
		k := kv[:eq]
		if _, exists := keys[k]; !exists {
			order = append(order, k)
		}
		keys[k] = kv[eq+1:]
	}
	for _, kv := range base {
		put(kv)
	}
	for _, kv := range overrides {
		put(kv)
	}
	out := make([]string, 0, len(order))
	for _, k := range order {
		out = append(out, k+"="+keys[k])
	}
	return out
}

// RunJail executes argv inside sandbox-exec under timeout, killing the process group on timeout (exit 124).
func RunJail(ctx context.Context, tree string, timeout time.Duration, argv []string, inh Inherited, env []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if timeout <= 0 {
		timeout = DefaultJailTimeout
	}
	if timeout > MaxJailTimeout {
		if stderr != nil {
			fmt.Fprintf(stderr, "tmp: --time exceeds %d seconds\n", int(MaxJailTimeout.Seconds()))
		}
		return 1
	}
	plan, err := BuildJailPlan(tree, argv, inh)
	if err != nil {
		if stderr != nil {
			fmt.Fprintf(stderr, "tmp: %v\n", err)
		}
		return 1
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := exec.CommandContext(runCtx, plan.Argv[0], plan.Argv[1:]...)
	cmd.Dir = plan.Cwd
	cmd.Env = mergeEnv(env, plan.Env)
	cmd.Stdin = stdin
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process != nil {
			return proc.SignalGroup(cmd.Process.Pid, syscall.SIGKILL)
		}
		return nil
	}
	err = cmd.Run()
	if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
		return 124
	}
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return exitErr.ExitCode()
		}
		if stderr != nil {
			fmt.Fprintf(stderr, "tmp: %v\n", err)
		}
		return 1
	}
	return 0
}
