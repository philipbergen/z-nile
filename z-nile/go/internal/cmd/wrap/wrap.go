// Package wrap is `zn wrap -- git|gh <args...>`, the entry of z-nile/bin/git and z-nile/bin/gh (c0117): it gathers what
// the tools themselves say (git's aliases, git's own dry run of a push, a private fresh copy of origin's main, gh's
// aliases), decides with package wrapper, then runs the real tool ($ZN_REAL_GIT, $ZN_REAL_GH, set by ./zn dispatch) in
// the caller's directory, or refuses with exit 1.
package wrap

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"

	"znile/internal/boundcmd"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/dispatch"
	"znile/internal/gitx"
	"znile/internal/projects"
	"znile/internal/trackerstate"
	"znile/internal/wrapper"
)

const usage = "usage: zn wrap -- git|gh <args...>\n"

// aliasDepth bounds how many levels of git aliases are resolved.
const aliasDepth = 5

var pushURL = regexp.MustCompile(`To ([^\n]+)`)

// tool runs the real git or gh for one wrapped call.
type tool struct {
	ctx    context.Context
	env    guardutil.Env
	name   string // git or gh
	real   string // the real tool's path
	dir    string // the caller's directory; "" for the process's own
	stderr io.Writer
}

// Run is `zn wrap [--] git|gh <args...>`: it refuses with exit 1 what a dispatched agent may not run, and otherwise
// runs the real tool with args in the caller's directory (env.RepoRoot joined with env.RelCwd, the process's own when
// both are empty), inheriting env's stdio, and returns its exit code. A bad usage or an unknown real tool exits 2.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	if ctx == nil {
		ctx = context.Background()
	}
	stderr := env.Stderr
	if stderr == nil {
		stderr = os.Stderr
	}
	if len(args) > 0 && args[0] == "--" {
		args = args[1:]
	}
	if len(args) == 0 || (args[0] != "git" && args[0] != "gh") {
		_, _ = io.WriteString(stderr, usage)
		return 2
	}
	name, args := args[0], args[1:]
	key := "ZN_REAL_GH"
	if name == "git" {
		key = "ZN_REAL_GIT"
	}
	real := cli.EnvLookup(env.Environ, key)
	if real == "" {
		_, _ = fmt.Fprintf(stderr, "%s (z-nile wrapper): the real %s is not known (run under ./zn dispatch)\n", name, name)
		return 2
	}
	dir := filepath.Join(env.RepoRoot, env.RelCwd)
	if why := guardutil.CheckWrapperTool(dir, real); why != "" {
		_, _ = fmt.Fprintf(stderr, "%s (z-nile wrapper): %s (%s) %s\n", name, key, real, why)
		return 2
	}
	t := &tool{ctx: ctx, env: env, name: name, real: real, dir: dir, stderr: stderr}
	var d wrapper.Decision
	if name == "git" {
		d = t.decideGit(args)
	} else {
		d = t.decideGH(args)
	}
	if !d.OK {
		why := d.Why
		if why == "" {
			why = "refused"
		}
		_, _ = fmt.Fprintf(stderr, "%s (z-nile wrapper): %s\n", name, why)
		return 1
	}
	return t.pass(args)
}

// trimRight drops trailing whitespace, as Lua's "%s+$" does.
func trimRight(s string) string { return strings.TrimRight(s, " \t\n\v\f\r") }

// run runs the real tool with a, capturing its output: whether it succeeded, its stdout with trailing whitespace
// dropped, and its stderr (the error itself when it could not start).
func (t *tool) run(a ...string) (bool, string, string) {
	ok, out, errText := t.runRaw(a...)
	return ok, trimRight(out), errText
}

// runRaw is run with stdout as the tool printed it.
func (t *tool) runRaw(a ...string) (bool, string, string) {
	cmd := exec.CommandContext(t.ctx, t.real, a...)
	cmd.Dir, cmd.Env = t.dir, t.env.Environ
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			return false, out.String(), err.Error()
		}
		return false, out.String(), errb.String()
	}
	return true, out.String(), errb.String()
}

// pass runs the real tool with args on env's stdio and returns its exit code.
func (t *tool) pass(args []string) int {
	cmd := exec.CommandContext(t.ctx, t.real, args...)
	cmd.Dir, cmd.Env = t.dir, t.env.Environ
	cmd.Stdin, cmd.Stdout, cmd.Stderr = t.env.Stdin, t.env.Stdout, t.stderr
	if cmd.Stdin == nil {
		cmd.Stdin = os.Stdin
	}
	if cmd.Stdout == nil {
		cmd.Stdout = os.Stdout
	}
	err := cmd.Run()
	if err == nil {
		return 0
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		_, _ = fmt.Fprintf(t.stderr, "%s (z-nile wrapper): %v\n", t.name, err)
		return 1
	}
	if code := exit.ExitCode(); code >= 0 {
		return code
	}
	if ws, ok := exit.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return 128 + int(ws.Signal())
	}
	return 1
}

func refuse(why string) wrapper.Decision { return wrapper.Decision{OK: false, Why: why} }

// decideGit resolves git's aliases under the call's own options, refuses a shell alias and plumbing, and decides a push
// from git's own dry run against a private fresh copy of origin's main.
func (t *tool) decideGit(args []string) wrapper.Decision {
	globals, command, rest := wrapper.SplitGit(args)
	with := func(more ...string) []string {
		return append(append([]string{}, globals...), more...)
	}
	// Built-in commands are never shadowed by git aliases, so skip config probes for them (F3).
	isBuiltin := command == "push" || wrapper.Plumbing[command] || boundcmd.MainMutatingGitCommands[command] || dispatch.DispatchGitBuiltins[command]
	if !isBuiltin {
		// an alias resolves under the same options (`-c alias.p=push` included), up to a few levels
		for range aliasDepth {
			if command == "" {
				break
			}
			ok, expansion, _ := t.run(with("config", "--get", "alias."+command)...)
			if !ok || expansion == "" {
				break
			}
			if strings.HasPrefix(expansion, "!") {
				return refuse(fmt.Sprintf("a shell alias (%s) is refused under the dispatcher", command))
			}
			words := strings.Split(expansion, " ")
			command, rest = words[0], append(words[1:], rest...)
		}
	}
	if wrapper.Plumbing[command] {
		return refuse(fmt.Sprintf("git %s is refused under the dispatcher: push with git push", command))
	}
	dispatchDir := cli.EnvLookup(t.env.Environ, "ZN_DISPATCH_DIR")
	if dispatchDir != "" && dispatch.IsMutatingGitInvocation(command, rest) {
		dispatchMain := dispatch.DispatchMainFromEnv(func(k string) string { return cli.EnvLookup(t.env.Environ, k) })
		if dispatchMain != "" {
			lookup := func(k string) string { return cli.EnvLookup(t.env.Environ, k) }
			mainCanon := guardutil.ResolveExistingPrefix(dispatchMain)
			mainGitDir := filepath.Join(mainCanon, ".git")
			baseDir := t.dir
			if baseDir == "" {
				if wd, err := os.Getwd(); err == nil {
					baseDir = wd
				}
			}
			stageDir := ""
			if sd := lookup("ZN_STAGE_DIR"); sd != "" {
				stageDir = guardutil.ResolveExistingPrefix(sd)
			}
			ownWorktree := dispatch.WorktreeRootFor(mainCanon, guardutil.ResolveExistingPrefix, lookup("ZN_LAUNCHER_TOP"), t.env.RepoRoot, baseDir)
			forbiddenFile, nonCommon := false, false
			if command == "config" {
				forbiddenFile, nonCommon = classifyConfigTargets(baseDir, globals, rest, mainCanon, ownWorktree, stageDir)
			}
			checkCommon := command == "remote" || (command == "config" && !nonCommon)
			targetsMain := forbiddenFile
			if !targetsMain {
				if ok, out, _ := t.run(with("rev-parse", "--path-format=absolute", "--show-toplevel", "--git-dir", "--git-common-dir")...); ok && out != "" {
					lines := strings.Split(strings.TrimSpace(out), "\n")
					if len(lines) >= 1 && lines[0] != "" {
						targetsMain = guardutil.ResolveExistingPrefix(lines[0]) == mainCanon
					}
					if !targetsMain && len(lines) >= 2 && lines[1] != "" {
						targetsMain = guardutil.ResolveExistingPrefix(lines[1]) == mainGitDir
					}
					if !targetsMain && checkCommon && len(lines) >= 3 && lines[2] != "" {
						targetsMain = guardutil.ResolveExistingPrefix(lines[2]) == mainGitDir
					}
				} else if ok2, out2, _ := t.run(with("rev-parse", "--path-format=absolute", "--git-dir", "--git-common-dir")...); ok2 && out2 != "" {
					lines := strings.Split(strings.TrimSpace(out2), "\n")
					if len(lines) >= 1 && lines[0] != "" {
						targetsMain = guardutil.ResolveExistingPrefix(lines[0]) == mainGitDir
					}
					if !targetsMain && checkCommon && len(lines) >= 2 && lines[1] != "" {
						targetsMain = guardutil.ResolveExistingPrefix(lines[1]) == mainGitDir
					}
				}
			}
			if targetsMain {
				_ = dispatch.AppendViolation(dispatchDir, dispatch.Violation{
					Source: "wrap-git",
					Action: command,
					Path:   mainCanon,
					Detail: "git " + command + " in the main checkout",
				})
				return refuse(fmt.Sprintf("git %s in the main checkout (%s) is refused under ./zn dispatch", command, dispatchMain))
			}
		}
	}
	if boundcmd.MainMutatingGitCommands[command] {
		if why := t.checkMainCheckoutMutation(globals, command); why != "" {
			if dispatchDir != "" {
				mainPath := dispatch.DispatchMainFromEnv(func(k string) string { return cli.EnvLookup(t.env.Environ, k) })
				_ = dispatch.AppendViolation(dispatchDir, dispatch.Violation{
					Source: "wrap-git",
					Action: command,
					Path:   guardutil.ResolveExistingPrefix(mainPath),
					Detail: why,
				})
			}
			return refuse(why)
		}
	}
	if command != "push" {
		return wrapper.Decision{OK: true}
	}
	return t.decidePush(with, rest)
}

func effectiveGitDir(baseDir string, globals []string) string {
	dir := baseDir
	for i := 0; i < len(globals); i++ {
		a := globals[i]
		var next string
		switch {
		case a == "-C":
			if i+1 < len(globals) {
				next = globals[i+1]
				i++
			}
		case strings.HasPrefix(a, "-C") && len(a) > 2:
			next = a[2:]
		}
		if next == "" {
			continue
		}
		if filepath.IsAbs(next) || dir == "" {
			dir = next
		} else {
			dir = dir + string(filepath.Separator) + next
		}
	}
	return dir
}

func classifyConfigTargets(baseDir string, globals, rest []string, mainCanon, ownWorktree, stageDir string) (forbidden, nonCommon bool) {
	effDir := effectiveGitDir(baseDir, globals)
	checkFile := func(val string) {
		if val == "" {
			forbidden = true
			return
		}
		target := val
		if !filepath.IsAbs(target) && effDir != "" {
			target = effDir + string(filepath.Separator) + target
		}
		targetCanon := guardutil.ResolveExistingPrefix(target)
		if dispatch.IsForbiddenMainPath(mainCanon, ownWorktree, stageDir, nil, targetCanon) {
			forbidden = true
			return
		}
		nonCommon = true
	}
	for i := 0; i < len(rest); i++ {
		a := rest[i]
		if a == "--" {
			break
		}
		switch {
		case a == "--global", a == "--system", a == "--worktree",
			a == "--blob", strings.HasPrefix(a, "--blob="):
			nonCommon = true
		case a == "--file", a == "-f":
			if i+1 >= len(rest) {
				forbidden = true
				continue
			}
			checkFile(rest[i+1])
			i++
		case strings.HasPrefix(a, "--file="):
			checkFile(strings.TrimPrefix(a, "--file="))
		case strings.HasPrefix(a, "-f") && len(a) > 2:
			checkFile(a[2:])
		}
	}
	return forbidden, nonCommon
}

func hasGitRepoOverride(globals []string, environ []string) bool {
	for _, a := range globals {
		switch {
		case a == "-C", strings.HasPrefix(a, "-C"),
			a == "-c", strings.HasPrefix(a, "-c"),
			a == "--work-tree", strings.HasPrefix(a, "--work-tree="),
			a == "--git-dir", strings.HasPrefix(a, "--git-dir="),
			a == "--config-env", strings.HasPrefix(a, "--config-env="):
			return true
		}
	}
	return cli.EnvLookup(environ, "GIT_WORK_TREE") != "" || cli.EnvLookup(environ, "GIT_DIR") != ""
}

func (t *tool) checkMainCheckoutMutation(globals []string, command string) string {
	gitFn := func(dir string, env []string, args ...string) (string, error) {
		cmd := exec.CommandContext(t.ctx, t.real, args...)
		cmd.Dir = dir
		cmd.Env = env
		var out bytes.Buffer
		cmd.Stdout = &out
		if err := cmd.Run(); err != nil {
			return "", err
		}
		return strings.TrimSpace(out.String()), nil
	}
	startDir := t.dir
	if startDir == "" {
		if wd, err := os.Getwd(); err == nil {
			startDir = wd
		}
	}
	fence := guardutil.ResolveSessionFence(t.env.Environ, startDir, gitFn)
	if fence.MainRoot == "" {
		return ""
	}
	// Fast path (F3): when no repo-targeting flag or env override is present, reuse in-process LocalGitPlaces with zero git spawns.
	if !hasGitRepoOverride(globals, t.env.Environ) {
		if resolvedStart, err := guardutil.ResolveExistingPrefixStrict(startDir); err == nil {
			if startTop, _ := guardutil.ResolveGitTop(resolvedStart, t.env.Environ, nil); startTop != "" {
				if boundcmd.MainCheckoutGitMutation(fence.MainRoot, resolvedStart, startTop, fence.Worktree) {
					return fmt.Sprintf("git %s targeting the main checkout (%s) at %s is refused under the dispatcher", command, fence.MainRoot, resolvedStart)
				}
				return ""
			}
		}
	}
	with := func(more ...string) []string {
		return append(append([]string{}, globals...), more...)
	}
	if ok, revTop, _ := t.run(with("rev-parse", "--show-toplevel")...); ok && revTop != "" {
		resolvedRevTop, err := guardutil.ResolveExistingPrefixStrict(revTop)
		if err != nil {
			return fmt.Sprintf("git %s refused: could not safely resolve repository root %s: %v", command, revTop, err)
		}
		if resolvedRevTop == fence.MainRoot {
			return fmt.Sprintf("git %s targeting the main checkout (%s) is refused under the dispatcher", command, fence.MainRoot)
		}
	}
	envWT := cli.EnvLookup(t.env.Environ, "GIT_WORK_TREE")
	for _, cand := range boundcmd.GitTargetDirsRaw(startDir, globals, envWT) {
		if !strings.HasPrefix(cand, "/") {
			continue
		}
		resolved, err := guardutil.ResolveExistingPrefixStrict(cand)
		if err != nil {
			return fmt.Sprintf("git %s refused: could not safely resolve target %s: %v", command, cand, err)
		}
		candTop, _ := guardutil.ResolveGitTop(resolved, t.env.Environ, gitFn)
		if boundcmd.MainCheckoutGitMutation(fence.MainRoot, resolved, candTop, fence.Worktree) {
			return fmt.Sprintf("git %s targeting the main checkout (%s) at %s is refused under the dispatcher", command, fence.MainRoot, resolved)
		}
	}
	return ""
}

// fetchState is where the private copy of main stands.
type fetchState int

const (
	notFetched fetchState = iota
	fetched
	fetchFailed
)

// decidePush reads git's dry run of the push and judges every update of main against a private, freshly fetched main.
func (t *tool) decidePush(with func(...string) []string, rest []string) wrapper.Decision {
	// `-q` would silence the porcelain lines the decision reads
	dry := []string{"push", "--dry-run", "--porcelain"}
	for _, a := range rest {
		if a != "-q" && a != "--quiet" {
			dry = append(dry, a)
		}
	}
	ok, out, errText := t.run(with(dry...)...)
	updates := wrapper.ParsePorcelain(out)
	if !strings.Contains(out, "\nDone") && !strings.HasPrefix(out, "Done") {
		return refuse(fmt.Sprintf("git push refused: its dry run did not finish (%s)", trimRight(errText)))
	}
	if !ok && len(updates) == 0 {
		return refuse(fmt.Sprintf("git push refused: its dry run failed (%s)", trimRight(errText)))
	}
	url := "origin"
	if m := pushURL.FindStringSubmatch(out); m != nil {
		url = m[1]
	}
	// a ref of this call's own (review 005 F1: concurrent steps' wrappers never share one), deleted after
	id, err := randomHex()
	if err != nil {
		return refuse(fmt.Sprintf("git push refused: no private ref name (%v)", err))
	}
	private := "refs/zn-wrap/" + id + "/main"
	state := notFetched
	defer func() {
		if state == notFetched {
			return
		}
		if done, _, said := t.run(with("update-ref", "-d", private)...); !done && state == fetched {
			_, _ = fmt.Fprintf(t.stderr, "%s (z-nile wrapper): could not delete %s: %s\n", t.name, private, trimRight(said))
		}
	}()
	fresh := func() bool {
		if state == notFetched {
			state = fetchFailed
			if done, _, _ := t.run(with("fetch", "-q", url, "+refs/heads/main:"+private)...); done {
				state = fetched
			}
		}
		return state == fetched
	}
	return wrapper.DecidePush(wrapper.PushFacts{
		Updates: updates,
		Check: func(src string) string {
			if !fresh() {
				return "could not fetch a fresh copy of main"
			}
			okSha, sha, _ := t.run(with("rev-parse", "--verify", src+"^{commit}")...)
			if !okSha {
				return "could not resolve " + src
			}
			okBase, base, _ := t.run(with("merge-base", private, sha)...)
			if !okBase {
				base = trackerstate.EmptyTree
			}
			// tracker state by the fresh main's registry: a branch can't widen what may go to main (lesson
			// zz-arch/guards-trust-only-origin)
			reg, ok := t.registryAt(with, private)
			if !ok {
				return "could not read the fresh main's registry"
			}
			git := func(a ...string) (string, bool) {
				done, said, _ := t.run(with(a...)...)
				return said, done
			}
			if why := trackerstate.Check(git, base, sha, reg.Roots(), trackerstate.Options{Sequestered: true}); why != "" {
				return why
			}
			// then a fast-forward of the fresh main only (code review 001 F3: `--force`, `+<src>:main` and
			// `--force-with-lease` that rewind main are refused, whatever tracker state rides on top)
			if done, _, _ := t.run(with("merge-base", "--is-ancestor", private, sha)...); !done {
				return "not a fast-forward of main: main only moves forward"
			}
			return ""
		},
	})
}

// registryAt reads the registry of projects at rev with the real git, under the call's own options.
func (t *tool) registryAt(with func(...string) []string, rev string) (projects.Registry, bool) {
	ok, listed, _ := t.run(with("ls-tree", "--name-only", rev, "--", projects.File)...)
	if !ok || strings.TrimSpace(listed) == "" {
		return projects.Registry{}, false
	}
	ok, text, _ := t.runRaw(with("show", rev+":"+projects.File)...)
	if !ok {
		return projects.Registry{}, false
	}
	reg, err := projects.Parse(text)
	if err != nil {
		return projects.Registry{}, false
	}
	return reg, true
}

// decideGH decides a gh call by gh's own alias list.
func (t *tool) decideGH(args []string) wrapper.Decision {
	aliases := map[string][]string{}
	if ok, text, _ := t.run("alias", "list"); ok {
		aliases = wrapper.ParseGHAliases(text)
	}
	return wrapper.DecideGH(args, aliases)
}

// randomHex is 16 random bytes in hex.
func randomHex() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
