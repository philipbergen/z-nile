package work

import (
	_ "embed" // for DefaultWorkSkill
	"os"
	"path/filepath"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
)

const skillFile = "z-nile/skills/z-work/SKILL.md"

// DefaultWorkSkill is the z-work skill a worker is given in a repository that has no copy of it. A test ties it to the live file.
//
//go:embed z-work.md
var DefaultWorkSkill string

// skillText returns the z-work skill: this checkout's, then the live layer's root's, then the one this binary was built with.
func skillText(env guardutil.Env) (string, error) {
	roots := []string{env.RepoRoot}
	if root := cli.EnvLookup(env.Environ, "ZN_LIVE_ROOT"); root != "" {
		roots = append(roots, root)
	}
	for _, root := range roots {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(skillFile)))
		if err == nil {
			return string(raw), nil
		} else if !os.IsNotExist(err) {
			return "", err
		}
	}
	return DefaultWorkSkill, nil
}

// skillBody is a skill without its front matter.
func skillBody(text string) string {
	rest, ok := strings.CutPrefix(text, "---\n")
	if !ok {
		return text
	}
	if at := strings.Index(rest, "\n---\n"); at >= 0 {
		return rest[at+len("\n---\n"):]
	}
	return text
}
