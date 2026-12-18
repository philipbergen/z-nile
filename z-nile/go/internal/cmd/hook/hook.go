// Package hook implements the native Go agent hook subcommands (`zn hook <pre-bash|post-edit|post-steps|session-end>`).
package hook

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardbash"
	"znile/internal/cmd/guardutil"
	cmdreap "znile/internal/cmd/reap"
	"znile/internal/gitx"
)

const (
	maxHookInput = 64 << 20
	hookUsage    = "usage: zn hook <pre-bash|post-edit|post-steps|session-end>\n"
)

// Deps holds injectable external tool and reaper callbacks for hook subcommands.
type Deps struct {
	Lint func(ctx context.Context, dir string, env []string, tool string, args ...string) (out string, code int, err error)
	Live func(ctx context.Context, bin, dir string, env, args []string) error
	Reap func(ctx context.Context, args []string, r cmdreap.Runner) int
	Git  func(ctx context.Context, dir string, env []string, args ...string) (string, error)
}

// DefaultDeps returns production hook dependencies that resolve tools strictly from the passed environment.
func DefaultDeps() Deps {
	return Deps{
		Lint: defaultLint,
		Live: defaultLive,
		Reap: cmdreap.Run,
		Git:  defaultGit,
	}
}

// Run dispatches `zn hook <pre-bash|post-edit|post-steps|session-end>` using DefaultDeps.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	return RunWith(ctx, env, args, DefaultDeps())
}

// RunWith dispatches `zn hook <pre-bash|post-edit|post-steps|session-end>` with explicit dependencies.
func RunWith(ctx context.Context, env guardutil.Env, args []string, d Deps) int {
	if len(args) == 0 {
		writeString(env.Stderr, hookUsage)
		return 2
	}
	switch args[0] {
	case "-h", "--help":
		writeString(env.Stdout, hookUsage)
		return 0
	case "pre-bash":
		return guardbash.Run(ctx, ensureCheckoutEnv(env), args[1:])
	case "post-edit":
		return runPostEdit(ctx, env, args[1:], d)
	case "post-steps":
		return runPostSteps(ctx, env, args[1:], d)
	case "session-end":
		return runSessionEnd(ctx, env, args[1:], d)
	default:
		writeString(env.Stderr, hookUsage)
		return 2
	}
}

func defaultLint(ctx context.Context, dir string, env []string, tool string, args ...string) (string, int, error) {
	runEnv := ensureRokitFirstOnPath(env)
	toolPath, err := lookPathInEnv(tool, runEnv)
	if err != nil {
		return "", -1, err
	}
	lctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	cmd := exec.CommandContext(lctx, toolPath, args...)
	cmd.Dir = dir
	cmd.Env = runEnv
	out, err := cmd.CombinedOutput()
	if err == nil {
		return string(out), 0, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return string(out), exitErr.ExitCode(), err
	}
	return string(out), -1, err
}

func defaultLive(ctx context.Context, bin, dir string, env, args []string) error {
	lctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(lctx, bin, args...)
	cmd.Dir = dir
	cmd.Env = env
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	return cmd.Run()
}

func defaultGit(ctx context.Context, dir string, env []string, args ...string) (string, error) {
	gitPath, err := gitx.LookGitInEnv(dir, env)
	if err != nil {
		return "", err
	}
	gctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	fullArgs := make([]string, 0, len(args)+2)
	fullArgs = append(fullArgs, "-C", dir)
	fullArgs = append(fullArgs, args...)
	cmd := exec.CommandContext(gctx, gitPath, fullArgs...)
	cmd.Env = env
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func ensureCheckoutEnv(env guardutil.Env) guardutil.Env {
	if cli.EnvLookup(env.Environ, "ZN_CHECKOUT") != "" {
		return env
	}
	top := cli.EnvLookup(env.Environ, "ZN_LAUNCHER_TOP")
	if top == "" {
		return env
	}
	env.Environ = setEnvKey(env.Environ, "ZN_CHECKOUT", top)
	return env
}

func readHookStdin(r io.Reader) ([]byte, bool) {
	if r == nil {
		return nil, false
	}
	raw, err := io.ReadAll(io.LimitReader(r, maxHookInput+1))
	if err != nil || len(raw) > maxHookInput {
		return nil, false
	}
	return raw, true
}

func drainPipeStdin(r io.Reader) {
	if r == nil {
		return
	}
	if f, ok := r.(*os.File); ok {
		if st, err := f.Stat(); err == nil && st.Mode()&os.ModeCharDevice != 0 {
			return
		}
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(r, maxHookInput))
}

func writeString(w io.Writer, s string) {
	if w != nil && s != "" {
		_, _ = io.WriteString(w, s)
	}
}

func stripCRLF(s string) string {
	return strings.NewReplacer("\r", "", "\n", "").Replace(s)
}

func stateRootOf(environ []string) string {
	if v := cli.EnvLookup(environ, "XDG_STATE_HOME"); v != "" {
		return v
	}
	if home := cli.EnvLookup(environ, "HOME"); home != "" {
		return home + "/.local/state"
	}
	return ""
}

func ensureRokitFirstOnPath(environ []string) []string {
	home := cli.EnvLookup(environ, "HOME")
	if home == "" || !filepath.IsAbs(home) {
		return environ
	}
	rokit := filepath.Join(home, ".rokit", "bin")
	out := make([]string, len(environ))
	copy(out, environ)
	for i, kv := range out {
		if v, ok := strings.CutPrefix(kv, "PATH="); ok {
			parts := filepath.SplitList(v)
			if len(parts) > 0 && parts[0] == rokit {
				return out
			}
			if v == "" {
				out[i] = "PATH=" + rokit
			} else {
				out[i] = "PATH=" + rokit + string(os.PathListSeparator) + v
			}
			return out
		}
	}
	return append(out, "PATH="+rokit+string(os.PathListSeparator)+"/usr/bin:/bin")
}

func lookPathInEnv(name string, environ []string) (string, error) {
	pathVal := cli.EnvLookup(environ, "PATH")
	if pathVal == "" {
		return "", fmt.Errorf("%s not found on PATH", name)
	}
	for _, dir := range filepath.SplitList(pathVal) {
		if dir == "" {
			continue
		}
		cand := filepath.Join(dir, name)
		st, err := os.Stat(cand)
		if err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
			return cand, nil
		}
	}
	return "", fmt.Errorf("%s not found on PATH", name)
}
