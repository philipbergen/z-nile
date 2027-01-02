package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"znile/internal/livecmd"
	"znile/internal/scratch"
)

// The checkout's live launcher (f0424, f0437; G4 of c0524): a zn built in a checkout (no assets of its own) runs the live
// layer's one binary, znlive, built from the main checkout's z-nile/go into <main>/.cache/bin. `live build` builds it;
// every other op finds it (ZN_LIVE_BIN, else the main checkout's), builds it first when it is missing or a Go source is
// newer than its build id, and replaces zn with it. With no binary and no Go it exits 3. ZN_LIVE_ROOT names another
// checkout to build from and into (specs: a fixture). `app [flags]` is `live app [flags]`.

// exitLiveUnavailable is the live layer's own "unavailable" (no znlive and no Go to build one).
const exitLiveUnavailable = 3

// liveUsage is `./zn live` with no op.
const liveUsage = "usage: zn live <op> [flags]; ops: build register beat claim release gone stop workers claims wait events poke emit app progress session term status shutdown serve pool-exec pool-status pool-drain index-list index-status index-work index-snapshot bus-sync"

// liveBuildTimeout bounds one build of znlive.
var liveBuildTimeout = 10 * time.Minute

// liveProbeTimeout bounds the run of znlive that asks it whether it knows app.
var liveProbeTimeout = 30 * time.Second

func runLiveLauncher(args []string, d deps) int {
	if args[0] == "app" {
		args = append([]string{"live", "app"}, args[1:]...)
	}
	liveTop := d.shimTop
	if liveTop == "" {
		if top, _, ok := gitRepoTop(callerCwd(d), d.env); ok {
			liveTop = top
		}
	}
	if liveTop == "" { // no checkout to build znlive from: this binary is the live layer
		return livecmd.RunLive(args[1:], liveOpts(d, ""))
	}
	liveRoot := envLookup(d.env, "ZN_LIVE_ROOT")
	if liveRoot == "" {
		liveRoot = mainCheckoutOf(liveTop)
	}
	liveBin := filepath.Join(liveRoot, ".cache", "bin", "znlive")
	build := func(stdout io.Writer, extra ...string) int {
		return runGoBuild(d, liveTop, liveRoot, liveBin, stdout, extra...)
	}
	op := ""
	if len(args) > 1 {
		op = args[1]
	}
	switch op {
	case "build":
		return build(d.stdout)
	case "":
		fmt.Fprintln(d.stderr, liveUsage)
		return 2
	}
	if op == "pool-exec" {
		hasScratchFlag := false
		for _, a := range args[2:] {
			if a == "--" {
				break
			}
			if a == "--scratch-dir" || a == "-scratch-dir" || strings.HasPrefix(a, "--scratch-dir=") || strings.HasPrefix(a, "-scratch-dir=") {
				hasScratchFlag = true
				break
			}
		}
		if !hasScratchFlag {
			if _, _, err := scratch.ResolveDir(scratch.EnvSliceLookup(d.env)); err != nil {
				fmt.Fprintf(d.stderr, "znlive pool-exec: %v\n", err)
				return exitUsage
			}
		}
	}
	// this checkout's own main checkout is the live layer's root, wherever the caller's folder is (it may be another
	// repository); the default state directory is <root>/.cache/live, which the daemon recognises by its real path.
	// When --dir is passed, ZN_LIVE_DIR is already set, or op is test-exec, do not export defaults (preserving
	// testpool's sanitized child environment for test-exec).
	hasDirFlag := false
	for _, a := range args[1:] {
		if a == "--dir" || a == "-dir" || strings.HasPrefix(a, "--dir=") || strings.HasPrefix(a, "-dir=") {
			hasDirFlag = true
			break
		}
	}
	hasEnvDir := envLookup(d.env, "ZN_LIVE_DIR") != ""
	set := map[string]string{}
	if op != "test-exec" && !hasDirFlag && !hasEnvDir {
		set["ZN_LIVE_ROOT"] = liveRoot
		set["ZN_LIVE_DIR"] = filepath.Join(liveRoot, ".cache", "live")
	}
	env := withEnv(d.env, set)
	if bin := envLookup(d.env, "ZN_LIVE_BIN"); bin != "" {
		if !isExecutableFile(bin) {
			fmt.Fprintf(d.stderr, "live layer unavailable: ZN_LIVE_BIN %s is not an executable (zn live build makes it)\n", bin)
			return exitLiveUnavailable
		}
		liveBin = bin
	} else if !isExecutableFile(liveBin) || !isFile(liveBin+".id") || newerSource(filepath.Join(liveRoot, "z-nile", "go"), liveBin+".id") {
		// a failed rebuild keeps an existing binary and says so in one line; with none, gobuild.sh has said why (no Go)
		switch rc := build(io.Discard, "--auto"); rc {
		case 0, exitLiveUnavailable:
			if !isExecutableFile(liveBin) {
				return exitLiveUnavailable
			}
		default:
			if !isExecutableFile(liveBin) {
				fmt.Fprintln(d.stderr, "live layer unavailable: the build of znlive failed (zn live build shows why)")
				return exitLiveUnavailable
			}
			fmt.Fprintln(d.stderr, "rebuild of znlive failed; using the existing build; zn live build shows why")
		}
	}
	rest := args[1:]
	if rest[0] == "app" {
		// the page comes from the checkout the command ran in (a worktree's own, before it lands), else the main checkout's;
		// owner mode skips worktree --page injection so livecmd resolves the canonical main checkout page
		hasPage := false
		hasOwner := false
		for _, a := range rest {
			switch {
			case a == "--page", a == "-page", strings.HasPrefix(a, "--page="), strings.HasPrefix(a, "-page="):
				hasPage = true
			case a == "--owner", a == "-owner":
				hasOwner = true
			case strings.HasPrefix(a, "--owner="), strings.HasPrefix(a, "-owner="):
				_, v, _ := strings.Cut(a, "=")
				vl := strings.ToLower(strings.TrimSpace(v))
				if vl != "false" && vl != "0" && vl != "" {
					hasOwner = true
				}
			}
		}
		if page := filepath.Join(liveTop, "z-nile", "app", "index.html"); !hasPage && !hasOwner && isFile(page) {
			rest = append(rest, "--page", page)
		}
		// a binary from before the app says so, instead of "unknown command"
		if !strings.Contains(probeLive(liveBin, env), "|app|") {
			fmt.Fprintln(d.stderr, "this znlive build does not know app: zn live build rebuilds it from the main checkout (the change must be on main), or set ZN_LIVE_ROOT to a checkout that has it")
			return exitLiveUnavailable
		}
	}
	replace := d.replaceWith
	if replace == nil {
		fmt.Fprintln(d.stderr, "zn: this zn cannot start znlive")
		return exitRefused
	}
	if err := replace(liveBin, append([]string{liveBin}, rest...), env); err != nil {
		fmt.Fprintf(d.stderr, "live layer unavailable: cannot run %s: %v\n", liveBin, err)
		return exitLiveUnavailable
	}
	return 0
}

// mainCheckoutOf is the main checkout of the checkout at top, read with no git process: a .git folder is the main one;
// a worktree's .git file leads there through its gitdir's commondir.
func mainCheckoutOf(top string) string {
	text, err := os.ReadFile(filepath.Join(top, ".git"))
	if err != nil { // a folder, or none: top is its own root
		return top
	}
	gd := ""
	for _, line := range strings.Split(string(text), "\n") {
		if v, ok := strings.CutPrefix(line, "gitdir:"); ok {
			gd = strings.TrimLeft(v, " ")
		}
	}
	if gd == "" {
		return top
	}
	if !filepath.IsAbs(gd) { // git writes a relative gitdir with worktree.useRelativePaths
		gd = filepath.Join(top, gd)
	}
	common, err := os.ReadFile(filepath.Join(gd, "commondir"))
	cd := strings.TrimRight(string(common), "\n")
	if err != nil || cd == "" {
		return top
	}
	if !filepath.IsAbs(cd) {
		cd = filepath.Join(gd, cd)
	}
	real, err := filepath.EvalSymlinks(cd)
	if err != nil {
		return top
	}
	return filepath.Dir(real)
}

// runGoBuild runs liveTop's z-nile/lib/gobuild.sh on root's sources into bin and returns its exit code.
func runGoBuild(d deps, liveTop, root, bin string, stdout io.Writer, extra ...string) int {
	ctx, cancel := context.WithTimeout(context.Background(), liveBuildTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", append([]string{filepath.Join(liveTop, "z-nile", "lib", "gobuild.sh"), root, bin}, extra...)...)
	cmd.Env, cmd.Stdout, cmd.Stderr = d.env, stdout, d.stderr
	cmd.WaitDelay = time.Second
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &exit) && exit.ExitCode() > 0:
		return exit.ExitCode()
	}
	fmt.Fprintf(d.stderr, "live layer unavailable: the build of znlive did not run: %v\n", err)
	return 1
}

// probeLive is what znlive prints, stdout and stderr, when it is run with no argument.
func probeLive(bin string, env []string) string {
	ctx, cancel := context.WithTimeout(context.Background(), liveProbeTimeout)
	defer cancel()
	var out bytes.Buffer
	cmd := exec.CommandContext(ctx, bin)
	cmd.Env, cmd.Stdout, cmd.Stderr = env, &out, &out
	cmd.WaitDelay = time.Second
	_ = cmd.Run() // it exits non-zero with its usage
	return out.String()
}

// newerSource says a non-test Go source or go.mod under dir was modified after the file stamp.
func newerSource(dir, stamp string) bool {
	st, err := os.Stat(stamp)
	if err != nil {
		return true
	}
	since := st.ModTime()
	newer := false
	_ = filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() || newer {
			return nil
		}
		name := e.Name()
		if name != "go.mod" && (!strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go")) {
			return nil
		}
		if info, err := e.Info(); err == nil && info.Mode().IsRegular() && info.ModTime().After(since) {
			newer = true
			return fs.SkipAll
		}
		return nil
	})
	return newer
}

// isExecutableFile says p is a file someone may run (bash's -x on a file).
func isExecutableFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir() && st.Mode().Perm()&0o111 != 0
}

// isFile says p is a regular file (bash's -f).
func isFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular()
}
