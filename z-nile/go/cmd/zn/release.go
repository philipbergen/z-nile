package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"znile/internal/release"
)

const (
	releaseUsage = "usage: zn release [--dry-run] [--tag <name>] [--repo <owner/repo>] [--out-dir <dir>]"
	upgradeUsage = "usage: zn upgrade"
)

// ClassifyReleaseArgs reports whether `zn release` args route to the GitHub Release publisher (true) or the tracker engine (false).
func ClassifyReleaseArgs(args []string) bool {
	for _, a := range args {
		if a == "--force" || isTrackerItemID(a) {
			return false
		}
	}
	return true
}

func isGitHubReleaseArgs(args []string) bool {
	return ClassifyReleaseArgs(args)
}

func isTrackerItemID(s string) bool {
	if len(s) != 5 {
		return false
	}
	switch s[0] {
	case 'f', 'd', 'c', 'R':
	default:
		return false
	}
	for i := 1; i < 5; i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func runRelease(args []string, d deps) int {
	var opts release.PublishOptions
	var seenTag, seenRepo, seenOutDir bool
	usage := func(why string) int {
		fmt.Fprintf(d.stderr, "zn release: %s\n%s\n", why, releaseUsage)
		return exitUsage
	}
	setFlag := func(flag string, seen *bool, dst *string, val string) error {
		if *seen {
			return fmt.Errorf("duplicate %s flag", flag)
		}
		trimmed := strings.TrimSpace(val)
		if trimmed == "" {
			return fmt.Errorf("%s requires a non-empty value", flag)
		}
		if strings.HasPrefix(trimmed, "-") {
			return fmt.Errorf("%s value %q must not start with '-'", flag, val)
		}
		*seen = true
		*dst = val
		return nil
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--help" || a == "-h":
			fmt.Fprintln(d.stdout, releaseUsage)
			return 0
		case a == "--dry-run":
			opts.DryRun = true
		case a == "--tag":
			if i+1 >= len(args) {
				return usage("--tag needs a tag name")
			}
			i++
			if err := setFlag("--tag", &seenTag, &opts.Tag, args[i]); err != nil {
				return usage(err.Error())
			}
		case strings.HasPrefix(a, "--tag="):
			if err := setFlag("--tag", &seenTag, &opts.Tag, strings.TrimPrefix(a, "--tag=")); err != nil {
				return usage(err.Error())
			}
		case a == "--repo":
			if i+1 >= len(args) {
				return usage("--repo needs <owner/repo>")
			}
			i++
			if err := setFlag("--repo", &seenRepo, &opts.Repo, args[i]); err != nil {
				return usage(err.Error())
			}
		case strings.HasPrefix(a, "--repo="):
			if err := setFlag("--repo", &seenRepo, &opts.Repo, strings.TrimPrefix(a, "--repo=")); err != nil {
				return usage(err.Error())
			}
		case a == "--out-dir":
			if i+1 >= len(args) {
				return usage("--out-dir needs a directory path")
			}
			i++
			if err := setFlag("--out-dir", &seenOutDir, &opts.OutDir, args[i]); err != nil {
				return usage(err.Error())
			}
		case strings.HasPrefix(a, "--out-dir="):
			if err := setFlag("--out-dir", &seenOutDir, &opts.OutDir, strings.TrimPrefix(a, "--out-dir=")); err != nil {
				return usage(err.Error())
			}
		case strings.HasPrefix(a, "-"):
			return usage("unknown option " + a)
		default:
			return usage("unexpected argument " + a)
		}
	}

	hasPayload := false
	if d.embedded != nil {
		_, hasPayload = d.embedded()
	}
	var cwd string
	if d.cwd != nil {
		if c, err := d.cwd(); err == nil {
			cwd = c
		}
	} else if c, err := os.Getwd(); err == nil {
		cwd = c
	}

	var topDir, callerCwd string
	if hasPayload {
		// Standalone compiled zn binary never trusts inherited ZN_TOP or ZN_CALLER_CWD.
		topDir = cwd
		callerCwd = cwd
	} else {
		topDir = envLookup(d.env, "ZN_TOP")
		if topDir == "" {
			topDir = cwd
		}
		callerCwd = envLookup(d.env, "ZN_CALLER_CWD")
		if callerCwd == "" {
			callerCwd = cwd
		}
	}
	if opts.OutDir != "" && !filepath.IsAbs(opts.OutDir) && callerCwd != "" {
		opts.OutDir = filepath.Join(callerCwd, opts.OutDir)
	}
	opts.TopDir = topDir
	opts.ReleaseRemote = envLookup(d.env, "ZN_RELEASE_GIT_REMOTE")
	opts.Env = d.env
	opts.Stdout = d.stdout
	opts.Stderr = d.stderr

	if cleanupLune, lunePath := resolveBuildLune(d); lunePath != "" {
		defer cleanupLune()
		opts.LunePath = lunePath
	}

	err := release.Publish(context.Background(), opts)
	if err == nil {
		return 0
	}
	var ref *release.RefusalError
	if errors.As(err, &ref) {
		fmt.Fprintf(d.stderr, "zn release: %v\n", err)
		return exitRefused
	}
	fmt.Fprintf(d.stderr, "zn release: %v\n", err)
	return 1
}

func resolveBuildLune(d deps) (func(), string) {
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		return func() {}, ""
	}
	if home := envLookup(d.env, "HOME"); home != "" {
		rokitLune := filepath.Join(home, ".rokit", "tool-storage", "lune-org", "lune", "0.10.5", "lune")
		if fi, err := os.Stat(rokitLune); err == nil && fi.Mode().IsRegular() {
			return func() {}, ""
		}
	}
	if d.embedded == nil {
		return func() {}, ""
	}
	p, ok := d.embedded()
	if !ok || len(p.Lune) == 0 {
		return func() {}, ""
	}
	tmpDir, err := os.MkdirTemp("", "zn-build-lune-*")
	if err != nil {
		return func() {}, ""
	}
	luneFile := filepath.Join(tmpDir, "lune")
	if err := os.WriteFile(luneFile, p.Lune, 0o700); err != nil {
		_ = os.RemoveAll(tmpDir)
		return func() {}, ""
	}
	return func() { _ = os.RemoveAll(tmpDir) }, luneFile
}

func runUpgrade(args []string, d deps) int {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Fprintln(d.stdout, upgradeUsage)
		return 0
	}
	if len(args) > 0 {
		fmt.Fprintf(d.stderr, "zn upgrade: unexpected argument %s\n%s\n", args[0], upgradeUsage)
		return exitUsage
	}

	exePath, err := realExeOf(d)
	if err != nil {
		fmt.Fprintf(d.stderr, "zn upgrade: cannot locate running binary: %v\n", err)
		return exitRefused
	}
	token := envLookup(d.env, "GH_TOKEN")
	if token == "" {
		token = envLookup(d.env, "GITHUB_TOKEN")
	}
	err = release.Upgrade(context.Background(), release.UpgradeOptions{
		ExePath:         exePath,
		InstalledCommit: znileCommit,
		GOOS:            runtime.GOOS,
		GOARCH:          runtime.GOARCH,
		Repo:            release.DefaultRepo,
		APIBase:         envLookup(d.env, "ZN_GITHUB_API"),
		AuthToken:       token,
		CurrentUID:      uidOf(d),
		Stdout:          d.stdout,
		Stderr:          d.stderr,
	})
	if err == nil {
		return 0
	}
	var ref *release.RefusalError
	if errors.As(err, &ref) {
		fmt.Fprintf(d.stderr, "zn upgrade: %v\n", err)
		return exitRefused
	}
	fmt.Fprintf(d.stderr, "zn upgrade: %v\n", err)
	return 1
}
