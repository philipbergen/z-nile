package check

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/plumbing"
	"znile/internal/store"
	"znile/internal/termstyle"
	"znile/internal/znguards"
)

// bootstrap is the line every rendered check.sh starts with: under <main>/.cache/ its git meets the fence's sentinel
// and dies before ac.sh loads, so a staged check runs a copy that sources ac.sh from ZN_STAGE_ROOT instead.
const bootstrap = `source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh"`

// stagedBootstrap is the line the copy sources ac.sh with.
const stagedBootstrap = `source "$ZN_STAGE_ROOT/z-nile/lib/ac.sh"`

// stagedItem is id's stage when the command runs in the main checkout (or ZN_STAGE_DIR names it), with the item as
// the stage holds it; found is false when id has none.
func stagedItem(ctx context.Context, e guardutil.Env, id string) (stateutil.Staged, *store.Item, bool, error) {
	st, found, err := stateutil.FindStaged(ctx, e, id)
	if err != nil || !found {
		return st, nil, false, err
	}
	view, err := stateutil.OpenStageView(ctx, e.Environ, st)
	if err != nil {
		return st, nil, false, err
	}
	defer view.Close()
	item, err := view.Tracker.Get(id)
	if err != nil {
		return st, nil, false, stateutil.EngineErr(err)
	}
	return st, item, true, nil
}

// ownFolder refuses a staged check.sh that names its own item folder by a literal path (deliveryutil.OwnFolderRefusal).
func ownFolder(text, itemDir string) error {
	if why := deliveryutil.OwnFolderRefusal(text, itemDir); why != "" {
		return stateutil.CLIFail(why)
	}
	return nil
}

// stagedScript is the staged check.sh's text with its bootstrap line made the staged one, refusing a check.sh that
// does not hold that line exactly once.
func stagedScript(text, path string) (string, error) {
	if n := strings.Count(text, bootstrap); n != 1 {
		return "", stateutil.CLIFailf("%s: a staged check.sh needs its bootstrap line exactly once (%d found): %s", path, n, bootstrap)
	}
	return strings.Replace(text, bootstrap, stagedBootstrap, 1), nil
}

// runStaged is `zn check <id>` on a staged item (f0618): its check.sh, linted on the stage, runs as a copy beside it,
// .check-staged.sh, whose HERE is the staged folder; ZN_STAGE_ROOT names the main checkout that holds ac.sh. The copy
// is removed on every exit.
func runStaged(ctx context.Context, e guardutil.Env, st stateutil.Staged, item *store.Item) (bool, error) {
	if err := deliveryutil.RefuseListMode(e.Environ); err != nil {
		return false, err
	}
	folder := filepath.Join(st.Dir, filepath.FromSlash(item.Dir))
	checkPath := filepath.Join(folder, "check.sh")
	raw, err := os.ReadFile(checkPath)
	if err != nil {
		return false, stateutil.CLIFailf("%s has no check.sh in its stage (%s)", item.ID, checkPath)
	}
	if err := ownFolder(string(raw), item.Dir); err != nil {
		return false, err
	}
	script, err := stagedScript(string(raw), item.Dir+"/check.sh")
	if err != nil {
		return false, err
	}
	problems, err := deliveryutil.LintStagedCheck(st.Main, st.Dir, deliveryutil.CheckLintTarget{Dir: item.Dir, ID: item.ID, Kind: item.Kind, State: item.State})
	if err != nil {
		return false, stateutil.EngineErr(err)
	}
	if len(problems) > 0 {
		for _, p := range problems {
			fmt.Fprintf(e.Stderr, "check.sh lint: %s\n", p)
		}
		return false, nil
	}
	main, err := filepath.EvalSymlinks(st.Main)
	if err != nil {
		return false, stateutil.EngineErr(err)
	}
	copyPath := filepath.Join(folder, plumbing.CheckStagedFile)
	if err := os.WriteFile(copyPath, []byte(script), 0o644); err != nil {
		return false, stateutil.EngineErr(err)
	}
	defer func() { _ = os.Remove(copyPath) }()
	env := append(append([]string(nil), e.Environ...), plumbing.StageRootEnv+"="+main)
	tp := e.TermProfile()
	var outW io.Writer = e.Stdout
	var closer io.Closer
	if tp.Layout {
		fmt.Fprintf(e.Stdout, "\n%s\n%s\n", tp.Accent(fmt.Sprintf("=== %s check.sh (staged: %s)", item.ID, folder)), tp.Rule(tp.Width))
		lw := termstyle.NewLineWriter(e.Stdout, func(line string) string { return deliveryutil.StyleCheckLine(tp, line) })
		outW = lw
		closer = lw
	} else {
		fmt.Fprintf(e.Stdout, "\n=== %s check.sh (staged: %s)\n", item.ID, folder)
	}
	ok, _ := deliveryutil.StreamCommand(ctx, main, env, outW, e.Stderr, "bash", copyPath)
	if closer != nil {
		_ = closer.Close()
	}
	return ok, nil
}

// promoteStaged is `zn promote-check <id>` on a staged item (f0618, G15): the promoted-spec stages run in a throwaway
// clone of the main checkout at origin/main with the staged item's files laid over it, so the main checkout gains no
// file and repo-fence and spec-isolation scan the promoted path for real. The clone is removed on every exit.
func promoteStaged(ctx context.Context, e guardutil.Env, st stateutil.Staged, item *store.Item) error {
	folder := filepath.Join(st.Dir, filepath.FromSlash(item.Dir))
	if raw, err := os.ReadFile(filepath.Join(folder, "check.sh")); err == nil {
		if err := ownFolder(string(raw), item.Dir); err != nil {
			return err
		}
	}
	tmp, err := promoteTempDir(st, item.ID)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	repo := filepath.Join(tmp, "repo")
	base, _, code, err := cli.GitRun(ctx, st.Main, e.Environ, "rev-parse", "--verify", "-q", "origin/main^{commit}")
	if err != nil || code != 0 {
		base = "HEAD"
	}
	base = strings.TrimSpace(base)
	for _, args := range [][]string{
		{"clone", "-q", "--shared", "--no-checkout", st.Main, repo},
		{"-C", repo, "checkout", "-q", "--detach", base},
	} {
		if out, said, code, err := cli.GitRun(ctx, st.Main, e.Environ, args...); err != nil || code != 0 {
			return stateutil.EngineErr(fmt.Errorf("git %s: %s%s%v", strings.Join(args, " "), out, said, err))
		}
	}
	if err := overlay(folder, filepath.Join(repo, filepath.FromSlash(item.Dir))); err != nil {
		return stateutil.EngineErr(err)
	}
	scratch := filepath.Join(repo, ".cache", "zn-lune-setup")
	if err := os.MkdirAll(scratch, 0o755); err != nil {
		return stateutil.EngineErr(err)
	}
	if err := luneTypedefs(ctx, e.Environ, scratch, runLune); err != nil {
		return err
	}
	clone := e
	clone.RepoRoot = repo
	clone.Environ = withoutOverlappingScratch(e.Environ, repo)
	if err := fenceScan(ctx, clone, item.ID); err != nil {
		return err
	}
	return runPromoteCheck(ctx, clone, []string{item.ID})
}

// fenceScan runs CheckRepoFence in-process over the clone with the item's acceptance specs at their promoted paths, so a staged spec
// naming a banned variable fails promote-check (f0618 AC5, G15). It removes its copies after the scan, so the promoted
// stages that follow make their own.
func fenceScan(_ context.Context, e guardutil.Env, id string) error {
	rulesPath := filepath.Join(e.RepoRoot, "z-nile", "tests", "lib", "fencerules.luau")
	if !guardutil.IsFile(rulesPath) {
		return nil
	}
	tracker, err := store.OpenTracker(e.RepoRoot)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	item, err := tracker.Get(id)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	items, err := deliveryutil.PromotedItems(tracker, *item)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	var made []string
	defer func() {
		for _, d := range made {
			_ = os.RemoveAll(d)
		}
	}()
	for _, m := range items {
		acc := filepath.Join(e.RepoRoot, filepath.FromSlash(m.Dir), "acceptance")
		dest := filepath.Join(e.RepoRoot, filepath.FromSlash(deliveryutil.PromotedDir(tracker.Registry, m)))
		if guardutil.IsDir(acc) && !guardutil.IsDir(dest) {
			made = append(made, dest)
			if err := overlay(acc, dest); err != nil {
				return stateutil.EngineErr(err)
			}
		}
	}
	fmt.Fprintf(e.Stdout, "=== %s: repo-fence over the promoted specs\n", id)
	if probs := znguards.CheckRepoFence(e.RepoRoot); len(probs) > 0 {
		for _, p := range probs {
			fmt.Fprintln(e.Stderr, p)
		}
		return stateutil.CLIFail("a promoted spec switches a guard off or points git elsewhere (see above)")
	}
	return nil
}

// promoteTempDir creates the throwaway promote-check clone parent under st.Main/.cache/.tmp so it
// never lands inside the system TMPDIR / ZN_SCRATCH_DIR (d0844).
func promoteTempDir(st stateutil.Staged, id string) (string, error) {
	parent := filepath.Join(st.Main, ".cache", ".tmp")
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return "", err
	}
	return os.MkdirTemp(parent, "zn-promote-check-"+id+"-")
}

// withoutOverlappingScratch returns a copy of environ with ZN_SCRATCH_DIR dropped if its resolved path
// equals, contains, or is inside protectedRoot (matching scratch.validateScratchPath).
func withoutOverlappingScratch(environ []string, protectedRoot string) []string {
	physRoot := resolveCleanPath(protectedRoot)
	var out []string
	for _, entry := range environ {
		val, ok := strings.CutPrefix(entry, "ZN_SCRATCH_DIR=")
		if !ok {
			out = append(out, entry)
			continue
		}
		if val == "" {
			continue
		}
		physScratch := resolveCleanPath(val)
		if pathsOverlap(physScratch, physRoot) {
			continue
		}
		out = append(out, entry)
	}
	return out
}

func resolveCleanPath(p string) string {
	abs, err := filepath.Abs(p)
	if err == nil {
		p = abs
	}
	if resolved, err := filepath.EvalSymlinks(p); err == nil {
		p = resolved
	}
	return filepath.Clean(p)
}

func pathsOverlap(a, b string) bool {
	if a == b {
		return true
	}
	return strings.HasPrefix(a, b+string(filepath.Separator)) || strings.HasPrefix(b, a+string(filepath.Separator))
}

// overlay copies the staged folder's files over dest, leaving out the stage's own .check-staged.sh.
func overlay(from, dest string) error {
	if err := os.RemoveAll(dest); err != nil {
		return err
	}
	return filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dest, rel)
		switch {
		case d.IsDir():
			return os.MkdirAll(target, 0o755)
		case d.Name() == plumbing.CheckStagedFile:
			return nil
		case !d.Type().IsRegular():
			return fmt.Errorf("%s: a staged file is not a plain file", path)
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		return os.WriteFile(target, raw, info.Mode().Perm())
	})
}

// luneRunner runs lune with args in dir under env and returns its stdout.
type luneRunner func(ctx context.Context, dir string, env []string, args ...string) (string, error)

// runLune is the real lune.
func runLune(ctx context.Context, dir string, env []string, args ...string) (string, error) {
	out, said, _, err := deliveryutil.CaptureCommand(ctx, dir, env, "lune", args...)
	if err != nil {
		return out, fmt.Errorf("lune %s: %s%v", strings.Join(args, " "), said, err)
	}
	return out, nil
}

// luneTypedefs gives the promoted stages' type check the Lune definitions the repository's .luaurc names through its
// @lune alias (~/.lune/.typedefs/<version>/), as the gate does (z-nile/check.sh runs `lune setup` when that folder is
// missing): a HOME that never ran the gate has none, and luau-lsp then refuses every @lune require. Both lune calls run
// in scratch, an ignored folder inside the throwaway clone: there rokit's shim takes the version the clone's
// rokit.toml pins (outside a checkout it takes its global one), and the .luaurc lune setup writes into its working
// directory lands in the throwaway clone, never in a checkout a person uses.
func luneTypedefs(ctx context.Context, environ []string, scratch string, run luneRunner) error {
	home := cli.EnvLookup(environ, "HOME")
	if home == "" {
		return nil
	}
	out, err := run(ctx, scratch, environ, "--version")
	if err != nil {
		return stateutil.EngineErr(err)
	}
	fields := strings.Fields(out)
	if len(fields) < 2 || fields[0] != "lune" {
		return stateutil.EngineErr(fmt.Errorf("lune --version printed %q, not lune <version>", strings.TrimSpace(out)))
	}
	if guardutil.IsDir(filepath.Join(home, ".lune", ".typedefs", fields[1])) {
		return nil
	}
	if _, err := run(ctx, scratch, environ, "setup"); err != nil {
		return stateutil.EngineErr(err)
	}
	return nil
}
