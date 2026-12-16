package stateutil

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"znile/internal/gitx"
)

// LookPathInEnv resolves a bare executable name strictly against env's PATH and dir, never consulting os.Getenv("PATH") when env is non-nil.
func LookPathInEnv(name, dir string, env []string) (string, error) {
	if strings.ContainsRune(name, filepath.Separator) {
		cand := name
		if !filepath.IsAbs(cand) && dir != "" {
			cand = filepath.Join(dir, cand)
		}
		if st, err := os.Stat(cand); err == nil && st.Mode().IsRegular() && st.Mode()&0o111 != 0 {
			if abs, absErr := filepath.Abs(cand); absErr == nil {
				return abs, nil
			}
			return cand, nil
		}
		return "", &exec.Error{Name: name, Err: exec.ErrNotFound}
	}
	if env == nil {
		p, err := exec.LookPath(name)
		if err == nil && name == "git" {
			return gitx.PreferRealGit(p), nil
		}
		return p, err
	}
	pathVal := "/usr/bin:/bin"
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, "PATH="); ok {
			pathVal = v
		}
	}
	if pathVal == "" {
		return "", &exec.Error{Name: name, Err: exec.ErrNotFound}
	}
	for _, seg := range filepath.SplitList(pathVal) {
		base := seg
		if base == "" {
			base = "."
		}
		if !filepath.IsAbs(base) && dir != "" {
			base = filepath.Join(dir, base)
		}
		cand := filepath.Join(base, name)
		st, err := os.Stat(cand)
		if err == nil && st.Mode().IsRegular() && st.Mode()&0o111 != 0 {
			resolved := cand
			if abs, absErr := filepath.Abs(cand); absErr == nil {
				resolved = abs
			}
			if name == "git" {
				resolved = gitx.PreferRealGit(resolved)
			}
			return resolved, nil
		}
	}
	return "", &exec.Error{Name: name, Err: exec.ErrNotFound}
}

// CommandInEnv constructs an exec.Cmd resolving bare command names against env's PATH and dir.
func CommandInEnv(ctx context.Context, dir string, env []string, name string, args ...string) (*exec.Cmd, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	resolved, err := LookPathInEnv(name, dir, env)
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, resolved, args...)
	if len(cmd.Args) > 0 {
		cmd.Args[0] = name
	}
	if dir != "" {
		cmd.Dir = dir
	}
	if env != nil {
		cmd.Env = env
	}
	return cmd, nil
}

// WithEnvOverride returns a copy of env with key set to value (or added when absent).
func WithEnvOverride(env []string, key, value string) []string {
	prefix := key + "="
	out := make([]string, 0, len(env)+1)
	replaced := false
	for _, kv := range env {
		if strings.HasPrefix(kv, prefix) {
			if !replaced {
				out = append(out, prefix+value)
				replaced = true
			}
			continue
		}
		out = append(out, kv)
	}
	if !replaced {
		out = append(out, prefix+value)
	}
	return out
}
