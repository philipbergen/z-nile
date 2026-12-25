package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"znile/internal/assets"
	"znile/internal/cmd/guardutil"
	"znile/internal/gitx"
	"znile/internal/harness"
	"znile/internal/release"
)

const defaultSystemBinPath = "/usr/local/bin/zn"

// RefreshPlan captures the pure refresh decision after `done` or `sync` exits 0.
type RefreshPlan struct {
	RebuildUser      bool
	WarnUserForeign  bool
	PrintSudoInstall bool
}

type refreshInput struct {
	CurrentUID        int
	OriginZnileCommit string
	UserBinExists     bool
	UserBinOwner      int
	UserBinCommit     string
	SystemBinExists   bool
	SystemBinOwner    int
	SystemBinCommit   string
}

// SkillRefreshPlan captures the pure user-level skill refresh decision after `done` or `sync` exits 0.
type SkillRefreshPlan struct {
	RefreshUserSkills bool
}

type skillRefreshInput struct {
	CurrentUID        int
	OriginZnileCommit string
	UserBinExists     bool
	UserBinOwner      int
	BinaryRebuilt     bool
	UserSkillsCurrent bool
}

func planSkillRefresh(in skillRefreshInput) SkillRefreshPlan {
	if in.CurrentUID == 0 || in.OriginZnileCommit == "" || !in.UserBinExists || in.UserBinOwner != in.CurrentUID {
		return SkillRefreshPlan{}
	}
	return SkillRefreshPlan{
		RefreshUserSkills: in.BinaryRebuilt || !in.UserSkillsCurrent,
	}
}
func planRefresh(in refreshInput) RefreshPlan {
	var plan RefreshPlan
	if in.OriginZnileCommit == "" {
		return plan
	}
	if in.UserBinExists {
		if in.UserBinOwner != in.CurrentUID {
			plan.WarnUserForeign = true
		} else if !release.CommitMatches(in.UserBinCommit, in.OriginZnileCommit) {
			plan.RebuildUser = true
		}
	}
	if in.SystemBinExists && !release.CommitMatches(in.SystemBinCommit, in.OriginZnileCommit) {
		plan.PrintSudoInstall = true
	}
	return plan
}

func embeddedSkillsOf(d deps) map[string][]byte {
	if d.embeddedSkills != nil {
		return d.embeddedSkills()
	}
	if assets.HasEmbeddedSkills() {
		return assets.EmbeddedSkillsMap()
	}
	return nil
}

func installUserSkills(d deps, uid int, requireEmbedded bool) ([]string, []string, error) {
	if uid == 0 {
		return nil, nil, nil
	}
	home := envLookup(d.env, "HOME")
	if home == "" || !filepath.IsAbs(home) {
		return nil, nil, errors.New("HOME is unset or not absolute; cannot install user-level skills")
	}
	files := embeddedSkillsOf(d)
	if len(files) == 0 {
		if requireEmbedded {
			return nil, nil, errors.New("this zn binary carries no embedded skills: run ./zn install from a checkout or use a standalone zn")
		}
		return nil, nil, nil
	}
	fence := envLookup(d.env, "PICKMAN_TEST_FENCE")
	fenceAllow := func(p string) bool { return withinFenceCache(fence, p) }
	return harness.ApplyUserSkills(home, files, znileCommit, fenceAllow)
}

func osRefreshSkills(bin, home string, env []string, stderr io.Writer) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "install", "--skills-only")
	cmd.Env = withEnv(env, map[string]string{"HOME": home})
	var errOut bytes.Buffer
	cmd.Stderr = &errOut
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errOut.String())
		if msg != "" {
			return fmt.Errorf("%s", msg)
		}
		return fmt.Errorf("refresh user skills failed: %w", err)
	}
	if errOut.Len() > 0 && stderr != nil {
		_, _ = io.WriteString(stderr, errOut.String())
	}
	return nil
}

func refreshSkillsFor(d deps, bin, home string) error {
	if d.refreshSkills != nil {
		return d.refreshSkills(bin, home)
	}
	return osRefreshSkills(bin, home, d.env, d.stderr)
}

func userSkillsCurrentFor(d deps, home, commit string) bool {
	if d.userSkillsCurrent != nil {
		return d.userSkillsCurrent(home, commit)
	}
	return harness.UserSkillsCurrent(home, commit)
}

// parsePathOrder reports whether userBinDir is on PATH and whether it precedes sysBinDir.
func parsePathOrder(pathEnv, userBinDir, sysBinDir string) (present bool, beforeSystem bool) {
	if pathEnv == "" {
		return false, false
	}
	norm := func(p string) string {
		if p == "" {
			return ""
		}
		c := filepath.Clean(p)
		if r, err := filepath.EvalSymlinks(c); err == nil {
			return r
		}
		return c
	}
	wantUser := norm(userBinDir)
	wantSys := norm(sysBinDir)
	userIdx, sysIdx := -1, -1
	for i, entry := range strings.Split(pathEnv, string(os.PathListSeparator)) {
		if entry == "" {
			continue
		}
		n := norm(entry)
		if userIdx < 0 && n == wantUser {
			userIdx = i
		}
		if sysIdx < 0 && n == wantSys {
			sysIdx = i
		}
	}
	present = userIdx >= 0
	beforeSystem = present && (sysIdx < 0 || userIdx < sysIdx)
	return present, beforeSystem
}

func envLookup(env []string, key string) string {
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, key+"="); ok {
			return v
		}
	}
	return ""
}

func systemBinOf(d deps) string {
	if d.sysBinPath != "" {
		return d.sysBinPath
	}
	return defaultSystemBinPath
}

func userBinOf(d deps) (string, error) {
	home := envLookup(d.env, "HOME")
	if home == "" || !filepath.IsAbs(home) {
		return "", errors.New("HOME is unset or not absolute; cannot place ~/.local/bin/zn")
	}
	return filepath.Join(home, ".local", "bin", "zn"), nil
}

func uidOf(d deps) int {
	if d.getuid != nil {
		return d.getuid()
	}
	return os.Getuid()
}

func realExeOf(d deps) (string, error) {
	if d.executable != nil {
		return d.executable()
	}
	p, err := os.Executable()
	if err != nil {
		return "", err
	}
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r, nil
	}
	return p, nil
}

func sameBinaryPath(a, b string) bool {
	na, nb := filepath.Clean(a), filepath.Clean(b)
	if ra, err := filepath.EvalSymlinks(na); err == nil {
		na = ra
	}
	if rb, err := filepath.EvalSymlinks(nb); err == nil {
		nb = rb
	}
	return na == nb
}

func copyAtomic(src, dst string, mode os.FileMode) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	dir := filepath.Dir(dst)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".zn-install-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpPath)
		return err
	}
	if err := os.Chmod(tmpPath, mode); err != nil {
		os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, dst); err != nil {
		os.Remove(tmpPath)
		return err
	}
	return nil
}

func runInstall(d deps, args []string) int {
	skillsOnly := false
	if len(args) == 1 && args[0] == "--skills-only" {
		skillsOnly = true
	} else if len(args) > 0 {
		fmt.Fprintln(d.stderr, "usage: zn install [--skills-only]")
		return 2
	}
	uid := uidOf(d)
	if skillsOnly {
		if !d.hasAssets() && d.embeddedSkills == nil {
			fmt.Fprintln(d.stderr, "zn install --skills-only: this zn carries no embedded skills; run ./zn install from a checkout or use a standalone zn")
			return exitRefused
		}
		steps, warnings, err := installUserSkills(d, uid, true)
		for _, w := range warnings {
			fmt.Fprintf(d.stderr, "zn install: warning: %s\n", w)
		}
		if err != nil {
			fmt.Fprintf(d.stderr, "zn install: %v\n", err)
			return exitRefused
		}
		for _, s := range steps {
			fmt.Fprintln(d.stdout, s)
		}
		return 0
	}
	sysBin := systemBinOf(d)
	userBin, userErr := userBinOf(d)
	var target string
	if uid == 0 {
		target = sysBin
	} else {
		if userErr != nil {
			fmt.Fprintf(d.stderr, "zn install: %v\n", userErr)
			return exitRefused
		}
		target = userBin
	}
	if !d.hasAssets() {
		// a checkout's zn carries no assets: what is installed is always origin/main's zn, built by its znbuild.sh
		if code := installFromOrigin(d, target); code != 0 {
			return code
		}
		if uid != 0 {
			home := envLookup(d.env, "HOME")
			if err := refreshSkillsFor(d, target, home); err != nil {
				fmt.Fprintf(d.stderr, "zn install: %v\n", err)
				return exitRefused
			}
		}
		return installed(d, uid, target, sysBin)
	}
	self, err := realExeOf(d)
	if err != nil {
		fmt.Fprintf(d.stderr, "zn install: cannot find own executable: %v\n", err)
		return exitRefused
	}
	rebuilt := false
	isInstalled := sameBinaryPath(self, target) || sameBinaryPath(self, sysBin) || (userErr == nil && sameBinaryPath(self, userBin))
	if isInstalled && d.cwd != nil {
		if cwd, err := d.cwd(); err == nil {
			if top, _, ok := gitRepoTop(cwd, d.env); ok {
				if commit := originCommitFor(d, top); commit != "" && hasOriginZnbuild(top, d.env) {
					if err := rebuildFor(d, top, commit, target); err != nil {
						fmt.Fprintf(d.stderr, "zn install: %v\n", err)
						return 1
					}
					rebuilt = true
				}
			}
		}
	}
	if !rebuilt {
		if err := copyAtomic(self, target, 0o755); err != nil {
			fmt.Fprintf(d.stderr, "zn install: %v\n", err)
			return exitRefused
		}
		if uid != 0 {
			_, warnings, serr := installUserSkills(d, uid, false)
			for _, w := range warnings {
				fmt.Fprintf(d.stderr, "zn install: warning: %s\n", w)
			}
			if serr != nil {
				fmt.Fprintf(d.stderr, "zn install: %v\n", serr)
				return exitRefused
			}
		}
	} else if uid != 0 {
		home := envLookup(d.env, "HOME")
		if err := refreshSkillsFor(d, target, home); err != nil {
			fmt.Fprintf(d.stderr, "zn install: %v\n", err)
			return exitRefused
		}
	}
	return installed(d, uid, target, sysBin)
}

// installFromOrigin builds origin/main's zn of the checkout the command was asked of (the shim's, else git's top of the
// caller's folder) onto target. A checkout with no origin/main, or whose origin/main has no z-nile/lib/znbuild.sh, is
// refused: a checkout's own .cache/bin/zn is never installed.
func installFromOrigin(d deps, target string) int {
	top := d.shimTop
	if top == "" {
		if t, _, ok := gitRepoTop(callerCwd(d), d.env); ok {
			top = t
		}
	}
	if top == "" {
		fmt.Fprintln(d.stderr, "zn install: run it from a z-nile checkout (./zn install): this zn carries no app and is built from a checkout's origin/main")
		return exitRefused
	}
	commit := originCommitFor(d, top)
	if commit == "" || !hasOriginZnbuild(top, d.env) {
		fmt.Fprintf(d.stderr, "zn install: %s has no origin/main with z-nile/lib/znbuild.sh to build zn from: run git fetch origin there, then ./zn install again\n", top)
		return exitRefused
	}
	if err := rebuildFor(d, top, commit, target); err != nil {
		fmt.Fprintf(d.stderr, "zn install: %v\n", err)
		return 1
	}
	return 0
}

// installed says what was installed and warns when PATH does not find it first.
func installed(d deps, uid int, target, sysBin string) int {
	fmt.Fprintf(d.stdout, "installed %s\n", target)
	if uid != 0 {
		userDir := filepath.Dir(target)
		sysDir := filepath.Dir(sysBin)
		present, before := parsePathOrder(envLookup(d.env, "PATH"), userDir, sysDir)
		if !present {
			fmt.Fprintf(d.stderr, "zn install: warning: %s is not on PATH (add it before %s)\n", userDir, sysDir)
		} else if !before {
			fmt.Fprintf(d.stderr, "zn install: warning: %s appears after %s on PATH; put %s first\n", userDir, sysDir, userDir)
		}
	}
	return 0
}

func hasOriginZnbuild(top string, env []string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cleanEnv := cleanGitEnv(env)
	lookupEnv := cleanEnv
	if lookupEnv == nil {
		lookupEnv = os.Environ()
	}
	gitPath, err := gitx.LookGitInEnv(top, lookupEnv)
	if err != nil {
		return false
	}
	cmd := exec.CommandContext(ctx, gitPath, "-C", top, "cat-file", "-e", "origin/main:z-nile/lib/znbuild.sh")
	cmd.Env = cleanEnv
	return cmd.Run() == nil
}

func osOriginZnileCommit(top string, env []string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cleanEnv := cleanGitEnv(env)
	lookupEnv := cleanEnv
	if lookupEnv == nil {
		lookupEnv = os.Environ()
	}
	gitPath, err := gitx.LookGitInEnv(top, lookupEnv)
	if err != nil {
		return ""
	}
	cmd := exec.CommandContext(ctx, gitPath, "-C", top, "log", "-1", "--format=%H", "origin/main", "--", "z-nile")
	cmd.Env = cleanEnv
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func originCommitFor(d deps, top string) string {
	if d.originZnileCommit != nil {
		return d.originZnileCommit(top)
	}
	return osOriginZnileCommit(top, d.env)
}

func osStatOwner(path string) (bool, int) {
	fi, err := os.Stat(path)
	if err != nil {
		return false, 0
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return true, -1
	}
	return true, int(st.Uid)
}

func osBinVersionCommit(path string, env []string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "version")
	cmd.Env = env
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return release.ParseVersionCommit(string(out))
}

func osRebuildZn(top, commit, out string, env []string) error {
	script := filepath.Join(top, "z-nile", "lib", "znbuild.sh")
	if _, err := os.Stat(script); err != nil {
		return fmt.Errorf("missing %s: %w", script, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", script, "--checkout", top, "--ref", "origin/main", "--znile-commit", commit, "--out", out)
	cmd.Env = cleanGitEnv(env)
	var errOut bytes.Buffer
	cmd.Stderr = &errOut
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errOut.String())
		if msg != "" {
			return fmt.Errorf("rebuild zn failed: %s", msg)
		}
		return fmt.Errorf("rebuild zn failed: %w", err)
	}
	return nil
}

func rebuildFor(d deps, top, commit, out string) error {
	if d.rebuildZn != nil {
		return d.rebuildZn(top, commit, out)
	}
	return osRebuildZn(top, commit, out, d.env)
}

func withinFenceCache(fence, target string) bool {
	if fence == "" {
		return true
	}
	rFence, err := guardutil.ResolveExistingPrefixStrict(fence)
	if err != nil || rFence == "" {
		return false
	}
	rTarget, err := guardutil.ResolveExistingPrefixStrict(target)
	if err != nil || rTarget == "" {
		return false
	}
	cachePrefix := filepath.Join(rFence, ".cache") + string(filepath.Separator)
	return strings.HasPrefix(rTarget, cachePrefix)
}

func refreshAfterExit0(d deps, top string, cmd string) int {
	if cmd != "done" && cmd != "sync" {
		return 0
	}
	originCommit := originCommitFor(d, top)
	if originCommit == "" {
		return 0
	}
	uid := uidOf(d)
	sysBin := systemBinOf(d)
	userBin, userErr := userBinOf(d)

	statFn := d.statOwner
	if statFn == nil {
		statFn = osStatOwner
	}
	verFn := d.binVersionCommit
	if verFn == nil {
		verFn = func(p string) string { return osBinVersionCommit(p, d.env) }
	}

	var in refreshInput
	in.CurrentUID = uid
	in.OriginZnileCommit = originCommit
	if userErr == nil {
		if exists, owner := statFn(userBin); exists {
			in.UserBinExists = true
			in.UserBinOwner = owner
			in.UserBinCommit = verFn(userBin)
		}
	}
	if exists, owner := statFn(sysBin); exists {
		in.SystemBinExists = true
		in.SystemBinOwner = owner
		in.SystemBinCommit = verFn(sysBin)
	}

	plan := planRefresh(in)
	fence := envLookup(d.env, "PICKMAN_TEST_FENCE")
	exitCode := 0
	rebuilt := false
	rebuildFailed := false
	if plan.WarnUserForeign && userBin != "" {
		fmt.Fprintf(d.stderr, "zn: refusing to update %s: owned by user %d, not by you (user %d)\n", userBin, in.UserBinOwner, uid)
	}
	if plan.RebuildUser && userBin != "" && withinFenceCache(fence, userBin) {
		if err := rebuildFor(d, top, originCommit, userBin); err != nil {
			fmt.Fprintf(d.stderr, "zn: could not refresh %s: %v\n", userBin, err)
			exitCode = 1
			rebuildFailed = true
		} else {
			rebuilt = true
		}
	}
	if !rebuildFailed && userErr == nil && in.UserBinExists {
		home := envLookup(d.env, "HOME")
		skillsCurrent := false
		if !rebuilt && in.UserBinOwner == uid && uid != 0 && home != "" && filepath.IsAbs(home) {
			skillsCurrent = userSkillsCurrentFor(d, home, originCommit)
		}
		skillPlan := planSkillRefresh(skillRefreshInput{
			CurrentUID:        uid,
			OriginZnileCommit: originCommit,
			UserBinExists:     in.UserBinExists,
			UserBinOwner:      in.UserBinOwner,
			BinaryRebuilt:     rebuilt,
			UserSkillsCurrent: skillsCurrent,
		})
		if skillPlan.RefreshUserSkills && home != "" && filepath.IsAbs(home) && withinFenceCache(fence, home) {
			if err := refreshSkillsFor(d, userBin, home); err != nil {
				fmt.Fprintf(d.stderr, "zn: could not refresh user skills from %s: %v\n", userBin, err)
				exitCode = 1
			}
		}
	}
	if plan.PrintSudoInstall {
		short := originCommit
		if len(short) > 12 {
			short = short[:12]
		}
		fmt.Fprintf(d.stderr, "zn: %s is older than origin/main's z-nile/ (%s): run `sudo zn install` to update it\n", sysBin, short)
	}
	return exitCode
}
