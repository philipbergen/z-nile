package spendutil

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/fsx"
)

// SkillsSHA returns the 12-hex SHA-256 digest of HEAD:z-nile/skills and HEAD:z-nile/templates/prompt.md, or "" if unavailable.
func SkillsSHA(ctx context.Context, root string, env []string) string {
	if root == "" {
		return ""
	}
	out, _, code, err := cli.GitRun(ctx, root, env, "rev-parse", "HEAD:z-nile/skills", "HEAD:z-nile/templates/prompt.md")
	if err != nil || code != 0 {
		return ""
	}
	lines := strings.Fields(out)
	if len(lines) < 2 {
		return ""
	}
	sum := sha256.Sum256([]byte(lines[0] + "\n" + lines[1] + "\n"))
	return hex.EncodeToString(sum[:])[:12]
}

// InferReworkKind classifies a step as first-pass, review-finding, send-back, or defect.
func InferReworkKind(phase, subject, docType string, hasOpenSendBack, hasPriorReviewFindings bool) string {
	if docType == "defect" {
		return "defect"
	}
	if hasOpenSendBack {
		return "send-back"
	}
	low := strings.ToLower(subject)
	if hasPriorReviewFindings || strings.Contains(low, "refute") || strings.Contains(low, "review-00") || strings.Contains(low, "fix review") {
		return "review-finding"
	}
	_ = phase
	return "first-pass"
}

// ReadWorkProfile reads the trimmed ZN_WORK_PROFILE value from env, or "" when unset.
func ReadWorkProfile(env []string) string {
	return strings.TrimSpace(cli.EnvLookup(env, "ZN_WORK_PROFILE"))
}

// PlannedFile describes one planned spend.d/<writer>.tsv write and its rollback state.
type PlannedFile struct {
	Path        string
	Text        string
	HasPrevious bool
	Previous    string
}

// Planned holds the staged spend.d file writes and remaining .cache/measure.tsv state for a fold.
type Planned struct {
	Root              string
	Files             []PlannedFile
	BufferText        string
	HasBufferPrevious bool
	BufferPrevious    string
	Rows              map[string][]Row
	AllRows           map[string][]Row
}

var (
	reportWallRe = regexp.MustCompile(`wall=([0-9.-]+)`)
	reportCPURe  = regexp.MustCompile(`cpu=([0-9.-]+)`)
	hostCleanRe  = regexp.MustCompile(`[^a-z0-9._-]`)
)

// ParseReport extracts optional wall= and cpu= floating-point seconds from a report file's text.
func ParseReport(text string) (wall *float64, cpu *float64) {
	if m := reportWallRe.FindStringSubmatch(text); m != nil {
		if v, err := strconv.ParseFloat(m[1], 64); err == nil {
			wall = &v
		}
	}
	if m := reportCPURe.FindStringSubmatch(text); m != nil {
		if v, err := strconv.ParseFloat(m[1], 64); err == nil {
			cpu = &v
		}
	}
	return wall, cpu
}

// BufferFile returns the path to root's .cache/measure.tsv buffer file.
func BufferFile(root string) string {
	return filepath.Join(root, ".cache", "measure.tsv")
}

// BranchOf returns the current branch name ("" when detached) and HEAD commit SHA in root.
func BranchOf(ctx context.Context, root string, env []string) (branch, head string) {
	bOut, _, bCode, bErr := cli.GitRun(ctx, root, env, "rev-parse", "--abbrev-ref", "HEAD")
	if bErr == nil && bCode == 0 {
		if f := strings.Fields(bOut); len(f) > 0 && f[0] != "HEAD" {
			branch = f[0]
		}
	}
	hOut, _, hCode, hErr := cli.GitRun(ctx, root, env, "rev-parse", "HEAD")
	if hErr == nil && hCode == 0 {
		if f := strings.Fields(hOut); len(f) > 0 {
			head = f[0]
		}
	}
	return branch, head
}

// WriterName returns the deterministic `<sanitized-host>-<djb2-hex8>` spend.d writer filename stem matching costrow.writer.
func WriterName(root string) string {
	host, err := os.Hostname()
	if err != nil || strings.TrimSpace(host) == "" {
		host = "host"
	} else {
		host = strings.Fields(host)[0]
	}
	host = hostCleanRe.ReplaceAllString(strings.ToLower(host), "-")
	var sum uint32
	for i := 0; i < len(root); i++ {
		sum = sum*33 + uint32(root[i])
	}
	return fmt.Sprintf("%s-%08x", host, sum)
}

func ensurePlainCacheDir(root string) (string, error) {
	cacheDir := filepath.Join(root, ".cache")
	info, err := os.Lstat(cacheDir)
	if err != nil {
		if os.IsNotExist(err) {
			if mkErr := os.MkdirAll(cacheDir, 0o755); mkErr != nil {
				return "", mkErr
			}
			info, err = os.Lstat(cacheDir)
			if err != nil {
				return "", err
			}
		} else {
			return "", err
		}
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("refusing symlinked cache directory: %s", cacheDir)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("cache path is not a directory: %s", cacheDir)
	}
	return cacheDir, nil
}

// AppendBufferLine appends one rendered BufferLine to <root>/.cache/measure.tsv natively via O_APPEND|O_NOFOLLOW.
func AppendBufferLine(root string, line BufferLine) error {
	if line.MS == 0 {
		line.MS = time.Now().UnixMilli()
	}
	cacheDir, err := ensurePlainCacheDir(root)
	if err != nil {
		return err
	}
	path := filepath.Join(cacheDir, "measure.tsv")
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND|syscall.O_NOFOLLOW, 0o644)
	if err != nil {
		return err
	}
	_, werr := f.WriteString(RenderBufferLine(line) + "\n")
	cerr := f.Close()
	if werr != nil {
		return werr
	}
	return cerr
}

func resolveUnderRoot(root, p string) string {
	if filepath.IsAbs(p) || root == "" {
		return filepath.FromSlash(p)
	}
	return filepath.Join(root, filepath.FromSlash(p))
}

func readOptionalFile(path string) (string, bool) {
	if !guardutil.IsFile(path) {
		return "", false
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	return string(raw), true
}

// PlanFold plans folding .cache/measure.tsv plus extra rows into spend.d/<writer>.tsv for every target in homes.
func PlanFold(ctx context.Context, root string, env []string, homes map[string]string, extra map[string][]Row, takeBegins bool) (Planned, error) {
	bufPath := BufferFile(root)
	prevBuf, hasPrevBuf := readOptionalFile(bufPath)
	lines := ParseBuffer(prevBuf)
	branch, head := BranchOf(ctx, root, env)
	ids := guardutil.SortedKeys(homes)
	folded := FoldBuffer(lines, ids, branch, head, time.Now().UnixMilli(), takeBegins)

	took := make(map[string][]Row, len(folded.Rows))
	byID := make(map[string][]Row, len(folded.Rows)+len(extra))
	for id, list := range folded.Rows {
		cp := make([]Row, len(list))
		copy(cp, list)
		took[id] = cp
		byID[id] = append([]Row(nil), list...)
	}
	for id, more := range extra {
		byID[id] = append(byID[id], more...)
	}

	writer := WriterName(root)
	files := make([]PlannedFile, 0, len(byID))
	for _, id := range guardutil.SortedKeys(byID) {
		list := byID[id]
		dir := homes[id]
		if dir == "" || len(list) == 0 || strings.HasPrefix(id, "R") {
			continue
		}
		rel := strings.TrimRight(filepath.ToSlash(dir), "/") + "/spend.d/" + writer + ".tsv"
		full := resolveUnderRoot(root, rel)
		had, hasHad := readOptionalFile(full)
		files = append(files, PlannedFile{
			Path:        rel,
			Text:        AppendTSV(had, list),
			HasPrevious: hasHad,
			Previous:    had,
		})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return Planned{
		Root:              root,
		Files:             files,
		BufferText:        RenderBufferLines(folded.Kept),
		HasBufferPrevious: hasPrevBuf,
		BufferPrevious:    prevBuf,
		Rows:              took,
		AllRows:           byID,
	}, nil
}

// WritePlannedFiles writes every planned spend.d/*.tsv file and returns their paths in sorted order.
func WritePlannedFiles(p Planned) ([]string, error) {
	paths := make([]string, 0, len(p.Files))
	for _, f := range p.Files {
		full := resolveUnderRoot(p.Root, f.Path)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return nil, err
		}
		if err := fsx.ReplaceFile(full, []byte(f.Text), 0o644); err != nil {
			return nil, err
		}
		paths = append(paths, f.Path)
	}
	return paths, nil
}

// WritePlannedBuffer updates <root>/.cache/measure.tsv preserving concurrent tail appends, removing it when empty.
func WritePlannedBuffer(root string, p Planned) error {
	path := BufferFile(root)
	text := p.BufferText
	cur, hasCur := readOptionalFile(path)
	if p.HasBufferPrevious && hasCur && strings.HasPrefix(cur, p.BufferPrevious) && len(cur) > len(p.BufferPrevious) {
		text += cur[len(p.BufferPrevious):]
	}
	if text == "" {
		if guardutil.IsFile(path) {
			return os.Remove(path)
		}
		return nil
	}
	if _, err := ensurePlainCacheDir(root); err != nil {
		return err
	}
	return fsx.ReplaceFile(path, []byte(text), 0o644)
}

// RestorePlanned reverts every spend.d file written by WritePlannedFiles back to its prior state.
func RestorePlanned(p Planned) {
	for _, f := range p.Files {
		full := resolveUnderRoot(p.Root, f.Path)
		if !f.HasPrevious {
			_ = os.Remove(full)
		} else {
			_ = fsx.ReplaceFile(full, []byte(f.Previous), 0o644)
		}
	}
}

// ReadMeasured reads every sorted spend.d/*.tsv and spend.d/*.md file under dir, failing closed on parse errors.
func ReadMeasured(dir string) ([]Row, error) {
	rows := make([]Row, 0)
	folder := filepath.Join(dir, "spend.d")
	if !guardutil.IsDir(folder) {
		return rows, nil
	}
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	for _, name := range names {
		file := filepath.Join(folder, name)
		shown := strings.TrimRight(filepath.ToSlash(dir), "/") + "/spend.d/" + name
		if strings.HasSuffix(name, ".tsv") {
			raw, rerr := os.ReadFile(file)
			if rerr != nil {
				return nil, fmt.Errorf("%s does not parse: %s", shown, rerr.Error())
			}
			parsed, perr := ParseTSV(string(raw))
			if perr != nil {
				return nil, fmt.Errorf("%s does not parse: %s", shown, perr.Error())
			}
			rows = append(rows, parsed...)
		} else if strings.HasSuffix(name, ".md") {
			raw, rerr := os.ReadFile(file)
			if rerr != nil {
				return nil, fmt.Errorf("%s does not parse: %s", shown, rerr.Error())
			}
			parsed, perr := ParseLedger(string(raw))
			if perr != nil {
				return nil, fmt.Errorf("%s does not parse: %s", shown, perr.Error())
			}
			rows = append(rows, parsed.Rows...)
		}
	}
	return rows, nil
}
