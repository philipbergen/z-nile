package release

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"znile/internal/gitx"
)

// GitRunFunc executes a git command inside dir and returns stdout.
type GitRunFunc func(ctx context.Context, dir string, args ...string) ([]byte, error)

// GHRunFunc executes a gh CLI command and returns stdout.
type GHRunFunc func(ctx context.Context, args ...string) ([]byte, error)

// BuildRunFunc executes znbuild.sh with arguments and returns stdout.
type BuildRunFunc func(ctx context.Context, args ...string) ([]byte, error)

// VersionRunFunc executes a built zn binary's `version` subcommand and returns stdout.
type VersionRunFunc func(ctx context.Context, binPath string) (string, error)

// PublishOptions configures `Publish` for building and publishing a zn GitHub Release.
type PublishOptions struct {
	TopDir        string
	Repo          string
	Tag           string
	OutDir        string
	DryRun        bool
	ReleaseRemote string
	LunePath      string
	Env           []string
	GitRunner     GitRunFunc
	GHRunner      GHRunFunc
	BuildRunner   BuildRunFunc
	VersionRunner VersionRunFunc
	Stdout        io.Writer
	Stderr        io.Writer
}

// ValidateReleaseCommit checks that commit is a full 40-character hexadecimal SHA.
func ValidateReleaseCommit(commit string) error {
	c := strings.TrimSpace(commit)
	if !isExactHex(c, 40) {
		return fmt.Errorf("invalid z-nile release commit %q: expected 40-character hex SHA", commit)
	}
	return nil
}

// ShouldSyncCommit decides from a `gh api repos/<repo>/commits/<commit>` error whether `<commit>` is missing and must be pushed.
func ShouldSyncCommit(err error) (bool, error) {
	if err == nil {
		return false, nil
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "404") || strings.Contains(msg, "not found") || strings.Contains(msg, "no commit found") {
		return true, nil
	}
	return false, err
}

// Publish builds zn for darwin/arm64 from origin/main, writes SHA256SUMS and release notes, syncs the commit, and creates a GitHub Release.
func Publish(ctx context.Context, opts PublishOptions) error {
	startDir := opts.TopDir
	if startDir == "" {
		wd, err := os.Getwd()
		if err != nil {
			return fmt.Errorf("cannot determine working directory: %w", err)
		}
		startDir = wd
	}
	repo := strings.TrimSpace(opts.Repo)
	if repo == "" {
		repo = DefaultRepo
	}
	if err := validateRepoSlug(repo); err != nil {
		return &RefusalError{Err: err}
	}
	stdout := opts.Stdout
	if stdout == nil {
		stdout = io.Discard
	}
	env := opts.Env
	if env == nil {
		env = os.Environ()
	}
	cleanEnv := cleanGitEnvVars(env)

	gitRun := opts.GitRunner
	if gitRun == nil {
		gitRun = defaultGitRunner(cleanEnv)
	}
	ghRun := opts.GHRunner
	if ghRun == nil {
		ghRun = defaultGHRunner(cleanEnv)
	}
	verRun := opts.VersionRunner
	if verRun == nil {
		verRun = defaultVersionRunner(cleanEnv)
	}

	topRaw, err := gitRun(ctx, startDir, "rev-parse", "--path-format=absolute", "--show-toplevel")
	if err != nil {
		return &RefusalError{Err: fmt.Errorf("zn release must run inside a pickman/z-nile checkout: %w", err)}
	}
	top := strings.TrimSpace(string(topRaw))
	if r, err := filepath.EvalSymlinks(top); err == nil {
		top = r
	}
	buildScript := filepath.Join(top, "z-nile", "lib", "znbuild.sh")
	mainGo := filepath.Join(top, "z-nile", "go", "cmd", "zn", "main.go")
	if !isRegularFile(buildScript) || !isRegularFile(mainGo) {
		return &RefusalError{Err: fmt.Errorf("%s is not a pickman/z-nile checkout (missing z-nile/lib/znbuild.sh or z-nile/go/cmd/zn/main.go)", top)}
	}

	buildRun := opts.BuildRunner
	if buildRun == nil {
		buildRun = defaultBuildRunner(buildScript, cleanEnv)
	}

	if _, err := gitRun(ctx, top, "fetch", "--quiet", "origin", "main"); err != nil {
		return fmt.Errorf("git fetch origin main failed: %w", err)
	}
	originMainRaw, err := gitRun(ctx, top, "rev-parse", "--verify", "origin/main")
	if err != nil {
		return fmt.Errorf("cannot resolve origin/main: %w", err)
	}
	originMain := strings.TrimSpace(string(originMainRaw))
	if err := ValidateReleaseCommit(originMain); err != nil {
		return fmt.Errorf("invalid origin/main commit: %w", err)
	}
	commitRaw, err := gitRun(ctx, top, "log", "-1", "--format=%H", "origin/main", "--", "z-nile")
	if err != nil {
		return fmt.Errorf("cannot resolve latest z-nile commit on origin/main: %w", err)
	}
	commit := strings.ToLower(strings.TrimSpace(string(commitRaw)))
	if err := ValidateReleaseCommit(commit); err != nil {
		return fmt.Errorf("cannot resolve latest z-nile commit on origin/main: %w", err)
	}

	tag := strings.TrimSpace(opts.Tag)
	if tag == "" {
		tag = DefaultTag(commit)
	}
	assetName, err := AssetName("darwin", "arm64")
	if err != nil {
		return &RefusalError{Err: err}
	}

	if !opts.DryRun {
		if _, err := ghRun(ctx, "release", "view", tag, "--repo", repo); err == nil {
			return &RefusalError{Err: fmt.Errorf("release %s already exists on %s", tag, repo)}
		} else if !isNotFoundError(err) {
			return fmt.Errorf("cannot check existing release %s on %s: %w", tag, repo, err)
		}
	}

	var stageDir string
	if opts.OutDir != "" {
		absOut, err := filepath.Abs(opts.OutDir)
		if err != nil {
			return fmt.Errorf("cannot resolve --out-dir %s: %w", opts.OutDir, err)
		}
		if err := os.MkdirAll(absOut, 0o755); err != nil {
			return fmt.Errorf("cannot create --out-dir %s: %w", absOut, err)
		}
		stageDir = absOut
	} else {
		d, err := os.MkdirTemp("", "zn-release-*")
		if err != nil {
			return fmt.Errorf("cannot create staging directory: %w", err)
		}
		stageDir = d
		defer os.RemoveAll(stageDir)
	}

	binOut := filepath.Join(stageDir, assetName)
	buildArgs := []string{
		"--checkout", top,
		"--ref", "origin/main",
		"--goos", "darwin",
		"--goarch", "arm64",
		"--znile-commit", commit,
		"--build-id", commit[:12],
		"--out", binOut,
	}
	if opts.LunePath != "" {
		buildArgs = append(buildArgs, "--lune", opts.LunePath)
	}
	if _, err := buildRun(ctx, buildArgs...); err != nil {
		return fmt.Errorf("znbuild.sh failed: %w", err)
	}

	verOut, err := verRun(ctx, binOut)
	if err != nil {
		return fmt.Errorf("built binary verification failed (%s version): %w", assetName, err)
	}
	if !strings.Contains(verOut, commit) || strings.Contains(verOut, "-dirty") {
		return fmt.Errorf("built binary version check failed (expected %s without -dirty): got %q", commit, strings.TrimSpace(verOut))
	}

	binSum, err := fileSHA256(binOut)
	if err != nil {
		return fmt.Errorf("cannot hash %s: %w", binOut, err)
	}
	sumsText, err := FormatSHA256SUMS(commit, map[string]string{assetName: binSum})
	if err != nil {
		return err
	}
	sumsPath := filepath.Join(stageDir, "SHA256SUMS")
	if err := os.WriteFile(sumsPath, []byte(sumsText), 0o644); err != nil {
		return fmt.Errorf("cannot write %s: %w", sumsPath, err)
	}
	notesText := FormatReleaseNotes(repo, assetName)
	notesPath := filepath.Join(stageDir, "RELEASE_NOTES.md")
	if err := os.WriteFile(notesPath, []byte(notesText), 0o644); err != nil {
		return fmt.Errorf("cannot write %s: %w", notesPath, err)
	}

	if opts.DryRun {
		fmt.Fprintf(stdout, "dry-run: repository %s\n", repo)
		fmt.Fprintf(stdout, "tag: %s\n", tag)
		fmt.Fprintf(stdout, "commit: %s\n", commit)
		fmt.Fprintf(stdout, "asset: %s\n", binOut)
		fmt.Fprintf(stdout, "checksums: %s\n%s", sumsPath, sumsText)
		fmt.Fprintf(stdout, "notes: %s\n%s", notesPath, notesText)
		return nil
	}

	_, apiErr := ghRun(ctx, "api", "repos/"+repo+"/commits/"+commit)
	needSync, err := ShouldSyncCommit(apiErr)
	if err != nil {
		return fmt.Errorf("cannot verify commit %s on %s: %w", commit, repo, err)
	}
	if needSync {
		remote := strings.TrimSpace(opts.ReleaseRemote)
		if remote == "" {
			remote = "https://github.com/" + repo + ".git"
		}
		if _, err := gitRun(ctx, top, "push", remote, originMain+":refs/heads/main"); err != nil {
			return fmt.Errorf("cannot fast-forward push origin/main to %s: %w", remote, err)
		}
	}

	out, err := ghRun(ctx,
		"release", "create", tag,
		"--repo", repo,
		"--target", commit,
		"--title", tag,
		"--notes-file", notesPath,
		"--latest",
		binOut,
		sumsPath,
	)
	if err != nil {
		return fmt.Errorf("gh release create failed: %w", err)
	}
	if s := strings.TrimSpace(string(out)); s != "" {
		fmt.Fprintln(stdout, s)
	} else {
		fmt.Fprintf(stdout, "published %s (%s) to %s\n", tag, commit[:12], repo)
	}
	return nil
}

func validateRepoSlug(repo string) error {
	owner, name, ok := strings.Cut(repo, "/")
	if !ok || owner == "" || name == "" || strings.Contains(name, "/") || strings.ContainsAny(repo, " \t\r\n") {
		return fmt.Errorf("invalid repository %q: want <owner>/<repo>", repo)
	}
	return nil
}

func isRegularFile(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && fi.Mode().IsRegular()
}

func isNotFoundError(err error) bool {
	if err == nil {
		return false
	}
	var ee *exec.ExitError
	if errors.Is(err, exec.ErrNotFound) {
		return false
	}
	_ = ee
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "not found") || strings.Contains(msg, "404")
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func cleanGitEnvVars(env []string) []string {
	out := make([]string, 0, len(env))
	for _, e := range env {
		k, _, _ := strings.Cut(e, "=")
		switch k {
		case "GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR", "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES":
			continue
		}
		out = append(out, e)
	}
	return out
}

func defaultGitRunner(env []string) GitRunFunc {
	return func(ctx context.Context, dir string, args ...string) ([]byte, error) {
		cctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()
		lookupEnv := env
		if lookupEnv == nil {
			lookupEnv = os.Environ()
		}
		gitPath, err := gitx.LookGitInEnv(dir, lookupEnv)
		if err != nil {
			return nil, fmt.Errorf("git %s: %w", args[0], err)
		}
		full := append([]string{"-C", dir}, args...)
		cmd := exec.CommandContext(cctx, gitPath, full...)
		cmd.Env = env
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			msg := strings.TrimSpace(stderr.String())
			if msg != "" {
				return nil, fmt.Errorf("git %s: %s", args[0], msg)
			}
			return nil, fmt.Errorf("git %s: %w", args[0], err)
		}
		return stdout.Bytes(), nil
	}
}

func defaultGHRunner(env []string) GHRunFunc {
	return func(ctx context.Context, args ...string) ([]byte, error) {
		cctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()
		cmd := exec.CommandContext(cctx, "gh", args...)
		cmd.Env = env
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			msg := strings.TrimSpace(stderr.String())
			if msg != "" {
				return nil, fmt.Errorf("gh %s: %s", args[0], msg)
			}
			return nil, fmt.Errorf("gh %s: %w", args[0], err)
		}
		return stdout.Bytes(), nil
	}
}

func defaultBuildRunner(script string, env []string) BuildRunFunc {
	return func(ctx context.Context, args ...string) ([]byte, error) {
		cctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
		defer cancel()
		cmd := exec.CommandContext(cctx, "bash", append([]string{script}, args...)...)
		cmd.Env = env
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			msg := strings.TrimSpace(stderr.String())
			if msg != "" {
				return nil, fmt.Errorf("%s", msg)
			}
			return nil, err
		}
		return stdout.Bytes(), nil
	}
}

func defaultVersionRunner(env []string) VersionRunFunc {
	return func(ctx context.Context, binPath string) (string, error) {
		cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		cmd := exec.CommandContext(cctx, binPath, "version")
		cmd.Env = env
		out, err := cmd.Output()
		if err != nil {
			return "", err
		}
		return string(out), nil
	}
}
