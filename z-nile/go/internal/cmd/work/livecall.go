package work

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/live"
)

// liveClient runs the live layer's binary. Every call is best effort: with the layer off, absent or slow it answers
// stateutil.LiveUnavailable, and after a call that failed the rest of this command asks no more.
type liveClient struct {
	env  guardutil.Env
	gone bool
}

// startsDaemon are the ops that may start the daemon; the others only talk to one that runs.
var startsDaemon = []string{"register", "claim", "release"}

func (l *liveClient) off() bool { return cli.EnvLookup(l.env.Environ, "ZN_LIVE") == "off" }

// call runs one op. An exit the daemon never gives as an answer (2 is an older binary) ends this command's attempts.
func (l *liveClient) call(ctx context.Context, op string, args ...string) (int, live.Reply) {
	code, reply := l.run(ctx, op, args...)
	if code == stateutil.LiveUnavailable || code == stateutil.LiveTimeout || code == 2 {
		l.gone = true
	}
	return code, reply
}

func (l *liveClient) run(ctx context.Context, op string, args ...string) (int, live.Reply) {
	bin := l.binary()
	if l.gone || bin == "" {
		return stateutil.LiveUnavailable, nil
	}
	env := l.env
	if !slices.Contains(startsDaemon, op) {
		env.Environ = stateutil.WithEnvOverride(env.Environ, "ZN_LIVE_NO_START", "1")
	}
	return stateutil.RunLiveBin(ctx, env, bin, op, args)
}

// binary returns the path of the live binary, "" when the layer is off or there is none: ZN_LIVE_BIN, else the one built in the main
// checkout.
func (l *liveClient) binary() string {
	if l.off() {
		return ""
	}
	bin := cli.EnvLookup(l.env.Environ, "ZN_LIVE_BIN")
	if bin == "" {
		root := cli.EnvLookup(l.env.Environ, "ZN_LIVE_ROOT")
		if root == "" {
			start := cli.EnvLookup(l.env.Environ, "ZN_TOP")
			if start == "" {
				start = l.env.RepoRoot
			}
			root = mainCheckoutAbove(start)
		}
		if root == "" {
			return ""
		}
		bin = filepath.Join(root, ".cache", "bin", "znlive")
	}
	if !guardutil.IsFile(bin) {
		return ""
	}
	return bin
}

var gitdirLine = regexp.MustCompile(`gitdir:\s*([^\n]+)`)

// mainCheckoutAbove returns the first folder at or above start with a .git folder, or the main checkout a worktree's .git file leads to;
// "" when there is none. It starts no process: an absent live layer costs a few file reads.
func mainCheckoutAbove(start string) string {
	for dir := filepath.Clean(start); ; dir = filepath.Dir(dir) {
		git := filepath.Join(dir, ".git")
		if guardutil.IsDir(git) {
			return dir
		}
		if raw, err := os.ReadFile(git); err == nil {
			m := gitdirLine.FindStringSubmatch(string(raw))
			if m == nil {
				return ""
			}
			gitdir := absFrom(dir, m[1])
			common, err := os.ReadFile(filepath.Join(gitdir, "commondir"))
			if err != nil {
				return ""
			}
			return filepath.Dir(absFrom(gitdir, string(common)))
		}
		if dir == filepath.Dir(dir) {
			return ""
		}
	}
}

func absFrom(base, path string) string {
	path = strings.TrimSpace(path)
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	return filepath.Join(base, path)
}
