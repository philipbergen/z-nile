package release

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
)

const (
	defaultAPIBase   = "https://api.github.com"
	maxJSONBytes     = 1 << 20   // 1 MiB for API JSON and SHA256SUMS
	maxBinaryBytes   = 128 << 20 // 128 MiB for zn binary download
	httpTimeout      = 60 * time.Second
	compareUserAgent = "zn"
)

// UpgradeAction represents the action decided from GitHub's compare API response.
type UpgradeAction int

const (
	// ActionUpgrade proceeds to download and replace the installed zn binary.
	ActionUpgrade UpgradeAction = iota
	// ActionNoop prints the compare status and leaves the installed binary untouched.
	ActionNoop
	// ActionError stops the upgrade without downloading assets.
	ActionError
)

// UpgradeDecision captures the pure outcome of evaluating a GitHub compare API response.
type UpgradeDecision struct {
	Action  UpgradeAction
	Status  string
	Message string
}

// PlanCompare evaluates GitHub's compare API HTTP status and body without performing any I/O.
func PlanCompare(statusCode int, body []byte) (UpgradeDecision, error) {
	if statusCode == http.StatusOK {
		var payload struct {
			Status string `json:"status"`
		}
		if err := json.Unmarshal(body, &payload); err != nil {
			return UpgradeDecision{Action: ActionError}, fmt.Errorf("invalid compare response JSON: %w", err)
		}
		switch payload.Status {
		case "behind":
			return UpgradeDecision{Action: ActionUpgrade, Status: "behind", Message: "behind"}, nil
		case "identical", "ahead", "diverged":
			return UpgradeDecision{
				Action:  ActionNoop,
				Status:  payload.Status,
				Message: fmt.Sprintf("zn is %s (no upgrade)", payload.Status),
			}, nil
		default:
			return UpgradeDecision{Action: ActionError, Status: payload.Status}, fmt.Errorf("unexpected compare status %q", payload.Status)
		}
	}
	if statusCode == http.StatusNotFound {
		return UpgradeDecision{Action: ActionError, Status: "unknown"}, fmt.Errorf("installed commit is unknown on repository (HTTP 404)")
	}
	detail := extractAPIMessage(body)
	if detail != "" {
		return UpgradeDecision{Action: ActionError}, fmt.Errorf("GitHub compare API returned HTTP %d: %s", statusCode, detail)
	}
	return UpgradeDecision{Action: ActionError}, fmt.Errorf("GitHub compare API returned HTTP %d", statusCode)
}

// UpgradeOptions configures `Upgrade` with runtime metadata, ownership checks, and HTTP dependencies.
type UpgradeOptions struct {
	ExePath         string
	InstalledCommit string
	GOOS            string
	GOARCH          string
	Repo            string
	APIBase         string
	AuthToken       string
	CurrentUID      int
	StatUID         func(string) (int, error)
	Client          *http.Client
	Stdout          io.Writer
	Stderr          io.Writer
}

// Upgrade checks preconditions, queries GitHub's compare API, verifies SHA-256, and atomically replaces the running zn binary.
func Upgrade(ctx context.Context, opts UpgradeOptions) error {
	goos := opts.GOOS
	if goos == "" {
		goos = runtime.GOOS
	}
	goarch := opts.GOARCH
	if goarch == "" {
		goarch = runtime.GOARCH
	}
	repo := opts.Repo
	if repo == "" {
		repo = DefaultRepo
	}
	apiBase := strings.TrimRight(opts.APIBase, "/")
	if apiBase == "" {
		apiBase = defaultAPIBase
	}
	stdout := opts.Stdout
	if stdout == nil {
		stdout = io.Discard
	}

	assetName, err := AssetName(goos, goarch)
	if err != nil {
		return &RefusalError{Err: err}
	}
	installedCommit := strings.ToLower(strings.TrimSpace(opts.InstalledCommit))
	if !isHexAtLeast(installedCommit, 12) {
		return &RefusalError{Err: errors.New("this zn binary has no embedded z-nile commit (built without znbuild.sh); install a release or run `zn install` from a checkout")}
	}
	exePath := opts.ExePath
	if exePath == "" {
		p, err := os.Executable()
		if err != nil {
			return fmt.Errorf("cannot locate running executable: %w", err)
		}
		exePath = p
	}
	if realPath, err := filepath.EvalSymlinks(exePath); err == nil {
		exePath = realPath
	}
	statUID := opts.StatUID
	if statUID == nil {
		statUID = osStatUID
	}
	ownerUID, err := statUID(exePath)
	if err != nil {
		return fmt.Errorf("cannot inspect %s: %w", exePath, err)
	}
	if opts.CurrentUID != 0 && ownerUID != opts.CurrentUID {
		return &RefusalError{Err: fmt.Errorf("%s is owned by uid %d (not uid %d); run `sudo zn upgrade` instead", exePath, ownerUID, opts.CurrentUID)}
	}

	client := opts.Client
	if client == nil {
		client = &http.Client{Timeout: httpTimeout}
	}

	relURL := apiBase + "/repos/" + repo + "/releases/latest"
	status, body, err := fetchBytes(ctx, client, relURL, "application/vnd.github+json", opts.AuthToken, maxJSONBytes)
	if err != nil {
		return fmt.Errorf("cannot query latest release for %s: %w", repo, err)
	}
	if status == http.StatusNotFound {
		return &RefusalError{Err: fmt.Errorf("%s has no release", repo)}
	}
	if status != http.StatusOK {
		detail := extractAPIMessage(body)
		if detail != "" {
			return fmt.Errorf("GitHub releases/latest returned HTTP %d: %s", status, detail)
		}
		return fmt.Errorf("GitHub releases/latest returned HTTP %d", status)
	}

	var rel struct {
		TagName         string `json:"tag_name"`
		TargetCommitish string `json:"target_commitish"`
		Assets          []struct {
			Name               string `json:"name"`
			BrowserDownloadURL string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.Unmarshal(body, &rel); err != nil {
		return fmt.Errorf("invalid latest release JSON: %w", err)
	}
	var sumsURL, binURL string
	for _, a := range rel.Assets {
		switch a.Name {
		case "SHA256SUMS":
			sumsURL = a.BrowserDownloadURL
		case assetName:
			binURL = a.BrowserDownloadURL
		}
	}
	if sumsURL == "" {
		return fmt.Errorf("release %s is missing asset SHA256SUMS", rel.TagName)
	}
	if binURL == "" {
		return fmt.Errorf("release %s is missing asset %s", rel.TagName, assetName)
	}

	releaseCommit, err := resolveReleaseCommit(ctx, client, apiBase, repo, opts.AuthToken, rel.TagName, rel.TargetCommitish)
	if err != nil {
		return err
	}

	cmpURL := fmt.Sprintf("%s/repos/%s/compare/%s...%s", apiBase, repo, releaseCommit, installedCommit)
	cmpStatus, cmpBody, err := fetchBytes(ctx, client, cmpURL, "application/vnd.github+json", opts.AuthToken, maxJSONBytes)
	if err != nil {
		return fmt.Errorf("compare API request failed: %w", err)
	}
	dec, err := PlanCompare(cmpStatus, cmpBody)
	if err != nil {
		return err
	}
	if dec.Action == ActionNoop {
		fmt.Fprintln(stdout, dec.Message)
		return nil
	}

	tmpDir, err := os.MkdirTemp("", "zn-upgrade-*")
	if err != nil {
		return fmt.Errorf("cannot create temporary download directory: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	sumsStatus, sumsBytes, err := fetchBytes(ctx, client, sumsURL, "application/octet-stream", "", maxJSONBytes)
	if err != nil {
		return fmt.Errorf("cannot download SHA256SUMS: %w", err)
	}
	if sumsStatus != http.StatusOK {
		return fmt.Errorf("downloading SHA256SUMS returned HTTP %d", sumsStatus)
	}
	if err := os.WriteFile(filepath.Join(tmpDir, "SHA256SUMS"), sumsBytes, 0o600); err != nil {
		return fmt.Errorf("cannot stage SHA256SUMS: %w", err)
	}
	manifest, err := ParseSHA256SUMS(string(sumsBytes))
	if err != nil {
		return err
	}
	if manifest.Commit != releaseCommit {
		return fmt.Errorf("SHA256SUMS commit %s does not match release commit %s", manifest.Commit, releaseCommit)
	}
	wantSum, ok := manifest.Entries[assetName]
	if !ok {
		return fmt.Errorf("SHA256SUMS does not list %s", assetName)
	}

	tmpBin := filepath.Join(tmpDir, assetName)
	gotSum, err := downloadAndHash(ctx, client, binURL, tmpBin, maxBinaryBytes)
	if err != nil {
		return err
	}
	if gotSum != wantSum {
		return fmt.Errorf("SHA-256 mismatch for %s: expected %s, got %s", assetName, wantSum, gotSum)
	}

	if err := atomicReplace(tmpBin, exePath); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "upgraded %s to %s\n", exePath, releaseCommit[:12])
	return nil
}

func resolveReleaseCommit(ctx context.Context, client *http.Client, apiBase, repo, token, tagName, targetCommitish string) (string, error) {
	if isExactHex(targetCommitish, 40) {
		return strings.ToLower(targetCommitish), nil
	}
	if tagName != "" {
		refURL := fmt.Sprintf("%s/repos/%s/git/ref/tags/%s", apiBase, repo, url.PathEscape(tagName))
		status, body, err := fetchBytes(ctx, client, refURL, "application/vnd.github+json", token, maxJSONBytes)
		if err == nil && status == http.StatusOK {
			var ref struct {
				Object struct {
					Type string `json:"type"`
					SHA  string `json:"sha"`
				} `json:"object"`
			}
			if json.Unmarshal(body, &ref) == nil {
				if ref.Object.Type == "commit" && isExactHex(ref.Object.SHA, 40) {
					return strings.ToLower(ref.Object.SHA), nil
				}
				if ref.Object.Type == "tag" && ref.Object.SHA != "" {
					tagURL := fmt.Sprintf("%s/repos/%s/git/tags/%s", apiBase, repo, url.PathEscape(ref.Object.SHA))
					tStatus, tBody, tErr := fetchBytes(ctx, client, tagURL, "application/vnd.github+json", token, maxJSONBytes)
					if tErr == nil && tStatus == http.StatusOK {
						var tagObj struct {
							Object struct {
								Type string `json:"type"`
								SHA  string `json:"sha"`
							} `json:"object"`
						}
						if json.Unmarshal(tBody, &tagObj) == nil && tagObj.Object.Type == "commit" && isExactHex(tagObj.Object.SHA, 40) {
							return strings.ToLower(tagObj.Object.SHA), nil
						}
					}
				}
			}
		}
	}
	if targetCommitish != "" {
		commitURL := fmt.Sprintf("%s/repos/%s/commits/%s", apiBase, repo, url.PathEscape(targetCommitish))
		status, body, err := fetchBytes(ctx, client, commitURL, "application/vnd.github+json", token, maxJSONBytes)
		if err == nil && status == http.StatusOK {
			var c struct {
				SHA string `json:"sha"`
			}
			if json.Unmarshal(body, &c) == nil && isExactHex(c.SHA, 40) {
				return strings.ToLower(c.SHA), nil
			}
		}
	}
	return "", fmt.Errorf("could not resolve release commit for tag %q", tagName)
}

func fetchBytes(ctx context.Context, client *http.Client, rawURL, accept, token string, maxBytes int64) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("User-Agent", compareUserAgent)
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return resp.StatusCode, nil, err
	}
	if int64(len(body)) > maxBytes {
		return resp.StatusCode, nil, fmt.Errorf("response from %s exceeds %d bytes", rawURL, maxBytes)
	}
	return resp.StatusCode, body, nil
}

func downloadAndHash(ctx context.Context, client *http.Client, rawURL, destPath string, maxBytes int64) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", compareUserAgent)
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("cannot download %s: %w", filepath.Base(destPath), err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("downloading %s returned HTTP %d", filepath.Base(destPath), resp.StatusCode)
	}
	f, err := os.OpenFile(destPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o700)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, maxBytes+1))
	closeErr := f.Close()
	if err != nil {
		return "", fmt.Errorf("cannot write %s: %w", filepath.Base(destPath), err)
	}
	if closeErr != nil {
		return "", fmt.Errorf("cannot close %s: %w", filepath.Base(destPath), closeErr)
	}
	if n > maxBytes {
		return "", fmt.Errorf("downloaded asset %s exceeds %d bytes", filepath.Base(destPath), maxBytes)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func atomicReplace(srcPath, dstPath string) error {
	src, err := os.Open(srcPath)
	if err != nil {
		return fmt.Errorf("cannot reopen verified binary: %w", err)
	}
	defer src.Close()

	dir := filepath.Dir(dstPath)
	staged, err := os.CreateTemp(dir, ".zn.upgrade.*")
	if err != nil {
		return fmt.Errorf("cannot stage replacement in %s: %w", dir, err)
	}
	stagedPath := staged.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(stagedPath)
		}
	}()

	if _, err := io.Copy(staged, src); err != nil {
		_ = staged.Close()
		return fmt.Errorf("cannot write staged binary %s: %w", stagedPath, err)
	}
	if err := staged.Chmod(0o755); err != nil {
		_ = staged.Close()
		return fmt.Errorf("cannot set mode 0755 on %s: %w", stagedPath, err)
	}
	if err := staged.Sync(); err != nil {
		_ = staged.Close()
		return fmt.Errorf("cannot sync %s: %w", stagedPath, err)
	}
	if err := staged.Close(); err != nil {
		return fmt.Errorf("cannot close %s: %w", stagedPath, err)
	}
	if err := os.Rename(stagedPath, dstPath); err != nil {
		return fmt.Errorf("cannot replace %s: %w", dstPath, err)
	}
	cleanup = false
	return nil
}

func osStatUID(path string) (int, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return -1, errors.New("stat did not return Unix UID metadata")
	}
	return int(st.Uid), nil
}

func extractAPIMessage(body []byte) string {
	var msg struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(body, &msg) == nil && strings.TrimSpace(msg.Message) != "" {
		return strings.TrimSpace(msg.Message)
	}
	return ""
}
