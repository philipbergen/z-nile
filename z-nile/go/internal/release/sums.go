// Package release implements GitHub Release publishing (`zn release`) and self-updating (`zn upgrade`) for zn.
package release

import (
	"fmt"
	"sort"
	"strings"
)

// DefaultRepo is the GitHub repository that hosts zn releases.
const DefaultRepo = "philipbergen/z-nile"

// RefusalError marks a policy or precondition refusal that exits with zn's refusal code (4).
type RefusalError struct {
	Err error
}

// Error returns the underlying refusal message.
func (e *RefusalError) Error() string {
	return e.Err.Error()
}

// Unwrap exposes the wrapped refusal error.
func (e *RefusalError) Unwrap() error {
	return e.Err
}

// ChecksumManifest holds the parsed contents of a SHA256SUMS release manifest.
type ChecksumManifest struct {
	Commit  string
	Entries map[string]string
}

// AssetName returns the release asset name for the target GOOS and GOARCH, or an error if unsupported.
func AssetName(goos, goarch string) (string, error) {
	if goos == "darwin" && goarch == "arm64" {
		return "zn-darwin-arm64", nil
	}
	return "", fmt.Errorf("unsupported platform %s/%s: only darwin/arm64 is supported", goos, goarch)
}

// DefaultTag returns the default release tag for a z-nile commit SHA.
func DefaultTag(commit string) string {
	if len(commit) >= 12 {
		return "zn-" + commit[:12]
	}
	return "zn-" + commit
}

// FormatSHA256SUMS formats a SHA256SUMS manifest with a `# commit <40-hex>` header and sorted entries.
func FormatSHA256SUMS(commit string, entries map[string]string) (string, error) {
	c := strings.ToLower(strings.TrimSpace(commit))
	if !isExactHex(c, 40) {
		return "", fmt.Errorf("invalid release commit %q: want 40 hex characters", commit)
	}
	if len(entries) == 0 {
		return "", fmt.Errorf("cannot format empty SHA256SUMS manifest")
	}
	names := make([]string, 0, len(entries))
	for name, sum := range entries {
		if name == "" || strings.ContainsAny(name, " \t\r\n/") {
			return "", fmt.Errorf("invalid asset name %q in SHA256SUMS", name)
		}
		s := strings.ToLower(strings.TrimSpace(sum))
		if !isExactHex(s, 64) {
			return "", fmt.Errorf("invalid SHA-256 digest %q for %s", sum, name)
		}
		names = append(names, name)
	}
	sort.Strings(names)
	var b strings.Builder
	b.WriteString("# commit ")
	b.WriteString(c)
	b.WriteByte('\n')
	for _, name := range names {
		b.WriteString(strings.ToLower(strings.TrimSpace(entries[name])))
		b.WriteString("  ")
		b.WriteString(name)
		b.WriteByte('\n')
	}
	return b.String(), nil
}

// ParseSHA256SUMS parses and validates a SHA256SUMS manifest containing `# commit <40-hex>` and `<64-hex>  <asset>` lines.
func ParseSHA256SUMS(text string) (ChecksumManifest, error) {
	var commit string
	seenCommit := false
	entries := make(map[string]string)

	for i, raw := range strings.Split(text, "\n") {
		line := strings.TrimSuffix(raw, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		if strings.HasPrefix(line, "#") {
			rest, ok := strings.CutPrefix(line, "# commit ")
			if !ok {
				return ChecksumManifest{}, fmt.Errorf("SHA256SUMS line %d: unexpected comment %q", i+1, line)
			}
			if seenCommit {
				return ChecksumManifest{}, fmt.Errorf("SHA256SUMS line %d: duplicate # commit header", i+1)
			}
			c := strings.ToLower(rest)
			if !isExactHex(c, 40) {
				return ChecksumManifest{}, fmt.Errorf("SHA256SUMS line %d: malformed commit %q", i+1, rest)
			}
			commit = c
			seenCommit = true
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 2 {
			return ChecksumManifest{}, fmt.Errorf("SHA256SUMS line %d: want \"<sha256>  <asset>\", got %q", i+1, line)
		}
		sum := strings.ToLower(fields[0])
		name := fields[1]
		if !isExactHex(sum, 64) {
			return ChecksumManifest{}, fmt.Errorf("SHA256SUMS line %d: malformed SHA-256 digest %q", i+1, fields[0])
		}
		if name == "" || strings.Contains(name, "/") {
			return ChecksumManifest{}, fmt.Errorf("SHA256SUMS line %d: invalid asset name %q", i+1, name)
		}
		if _, dup := entries[name]; dup {
			return ChecksumManifest{}, fmt.Errorf("SHA256SUMS line %d: duplicate asset %q", i+1, name)
		}
		entries[name] = sum
	}
	if !seenCommit {
		return ChecksumManifest{}, fmt.Errorf("SHA256SUMS missing # commit header")
	}
	if len(entries) == 0 {
		return ChecksumManifest{}, fmt.Errorf("SHA256SUMS has no asset entries")
	}
	return ChecksumManifest{Commit: commit, Entries: entries}, nil
}

// FormatReleaseNotes returns the GitHub Release body with exact first-install commands for macOS.
func FormatReleaseNotes(repo, assetName string) string {
	if repo == "" {
		repo = DefaultRepo
	}
	if assetName == "" {
		assetName = "zn-darwin-arm64"
	}
	return fmt.Sprintf(`## First install (macOS)

Download the binary and checksum manifest from the latest release, verify the SHA-256 checksum, and install:

`+"```sh"+`
curl -fsSLO https://github.com/%s/releases/latest/download/%s
curl -fsSLO https://github.com/%s/releases/latest/download/SHA256SUMS
shasum -a 256 -c SHA256SUMS
chmod +x %s
./%s install
`+"```"+`

To install system-wide into `+"`/usr/local/bin/zn`"+`, run `+"`sudo ./%s install`"+` instead.
`, repo, assetName, repo, assetName, assetName, assetName)
}

func isExactHex(s string, wantLen int) bool {
	if len(s) != wantLen {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func isHexAtLeast(s string, minLen int) bool {
	if len(s) < minLen {
		return false
	}
	return isExactHex(s, len(s))
}
