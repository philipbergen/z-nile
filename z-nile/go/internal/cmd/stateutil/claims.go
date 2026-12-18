package stateutil

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/fsx"
	"znile/internal/projects"
)

// RetiredFolder is the subdirectory name under <root>/rafts/ for rafts retired by recombine.
const RetiredFolder = "retired"

var stampWordRe = regexp.MustCompile(`^[A-Za-z-]+$`)

// ClaimFile returns the repo-relative path of the checkout's remembered claim file for id.
func ClaimFile(id string) string {
	return ".cache/tracker-claim-" + id
}

// RememberClaim atomically writes value to dir/.cache/tracker-claim-<id>, refusing symlinked .cache under ZN_FRONT_DOOR=1.
func RememberClaim(dir string, env []string, id, value string) error {
	base := dir
	if abs, err := filepath.Abs(dir); err == nil {
		base = abs
	}
	claimRel := ClaimFile(id)
	fullPath := filepath.Join(base, filepath.FromSlash(claimRel))
	parent := filepath.Dir(fullPath)
	if cli.EnvLookup(env, "ZN_FRONT_DOOR") == "1" {
		if info, err := os.Lstat(parent); err == nil && info.Mode()&os.ModeSymlink != 0 {
			return CLIFailf("%s is a link: zn writes nothing through it. Remove it, then run the command again", parent)
		}
	}
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return EngineErr(err)
	}
	if err := fsx.ReplaceFile(fullPath, []byte(value), 0o644); err != nil {
		return EngineErr(err)
	}
	return nil
}

// RememberedClaim reads the trimmed claim stamp stored in dir/.cache/tracker-claim-<id>, or "" when absent.
func RememberedClaim(dir, id string) string {
	fullPath := filepath.Join(dir, filepath.FromSlash(ClaimFile(id)))
	raw, err := os.ReadFile(fullPath)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}

// RemoveClaim removes dir/.cache/tracker-claim-<id> if present.
func RemoveClaim(dir, id string) {
	_ = os.Remove(filepath.Join(dir, filepath.FromSlash(ClaimFile(id))))
}

// StampTaken reports whether any document on ref (default origin/main) under roots carries `status: <value>`.
func StampTaken(ctx context.Context, dir string, env []string, value, ref string, roots []string) (bool, error) {
	if !stampWordRe.MatchString(value) {
		return false, fmt.Errorf("not a stamp: %s", value)
	}
	if len(roots) == 0 {
		return false, fmt.Errorf("no project roots to search")
	}
	at := ref
	if at == "" {
		at = "origin/main"
	}
	args := make([]string, 0, len(roots)+6)
	args = append(args, "grep", "-q", "-E", "^status: "+value+"$", at, "--")
	for _, r := range roots {
		args = append(args, r+"/")
	}
	stdout, stderr, code, err := cli.GitRun(ctx, dir, env, args...)
	if err == nil && code == 0 {
		return true, nil
	}
	if code == 1 {
		if busRecs, berr := ReadStatusOverlay(ctx, dir, env, false, false); berr == nil {
			for _, rec := range busRecs {
				if rec.Stamp == value {
					return true, nil
				}
			}
		}
		return false, nil
	}
	return false, fmt.Errorf("%s", strings.TrimRight(stderr+stdout, " \t\r\n"))
}

// StampCarriers returns the sorted repo-relative paths on ref (default origin/main) under roots carrying `status: <value>`.
func StampCarriers(ctx context.Context, dir string, env []string, value, ref string, roots []string) ([]string, error) {
	if !stampWordRe.MatchString(value) {
		return nil, fmt.Errorf("not a stamp: %s", value)
	}
	if len(roots) == 0 {
		return nil, fmt.Errorf("no project roots to search")
	}
	at := ref
	if at == "" {
		at = "origin/main"
	}
	args := make([]string, 0, len(roots)+6)
	args = append(args, "grep", "-l", "-E", "^status: "+value+"$", at, "--")
	for _, r := range roots {
		args = append(args, r+"/")
	}
	stdout, stderr, code, err := cli.GitRun(ctx, dir, env, args...)
	if code == 1 {
		return []string{}, nil
	}
	if err != nil || code != 0 {
		return nil, fmt.Errorf("%s", strings.TrimRight(stderr+stdout, " \t\r\n"))
	}
	prefix := at + ":"
	out := make([]string, 0)
	for _, line := range strings.Split(stdout, "\n") {
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, prefix) {
			out = append(out, line[len(prefix):])
		} else {
			out = append(out, line)
		}
	}
	sort.Strings(out)
	return out, nil
}

// FreshStamp draws a unique three-word status stamp not carried by any item on origin/main (up to 50 tries).
func FreshStamp(ctx context.Context, dir string, env []string, state string) (string, error) {
	roots, err := OriginRoots(ctx, dir, env)
	if err != nil {
		return "", CLIFailf("cannot check a claim stamp: origin/main has no readable %s", projects.File)
	}
	for i := 0; i < 50; i++ {
		val, serr := cli.CryptoStamp(state)
		if serr != nil {
			return "", EngineErr(serr)
		}
		taken, terr := StampTaken(ctx, dir, env, val, "", roots)
		if terr != nil {
			return "", CLIFailf("cannot check a claim stamp against origin/main: %s", terr.Error())
		}
		if !taken {
			return val, nil
		}
	}
	return "", CLIFail("could not draw a claim stamp that origin/main does not already carry")
}

// ClaimStamp draws a unique active-... claim stamp not present on origin/main.
func ClaimStamp(ctx context.Context, dir string, env []string) (string, error) {
	return FreshStamp(ctx, dir, env, "active")
}

// CryptoPhrase returns a fresh three-word hyphenated phrase for .trackers/next counter writes.
func CryptoPhrase() (string, error) {
	stamp, err := cli.CryptoStamp("new")
	if err != nil {
		return "", err
	}
	return strings.TrimPrefix(stamp, "new-"), nil
}

// RetiredDir returns the repo-relative directory where recombine archives a retired raft.
func RetiredDir(root, raftID string) string {
	return root + "/rafts/" + RetiredFolder + "/" + raftID
}
