package hook

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/dispatch"
	"znile/internal/host"
	"znile/internal/projects"
)

// PostEditInput holds the parsed fields of a Claude Code or Antigravity post-edit or pre-invocation hook payload.
type PostEditInput struct {
	IsAgy  bool
	Event  string
	ConvID string
	File   string
}

var (
	safeConvIDRe  = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)
	agyFileKeys   = []string{"TargetFile", "targetFile", "filePath", "Path", "path", "file_path"}
	postEditCap   = int64(16 << 10)
	pendingMaxLen = 8192
)

// ParsePostEdit decodes a Claude Code or Antigravity post-edit or pre-invocation JSON payload.
func ParsePostEdit(raw []byte) (PostEditInput, bool) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return PostEditInput{}, false
	}
	var payload map[string]any
	if json.Unmarshal(raw, &payload) != nil || payload == nil {
		return PostEditInput{}, false
	}
	toolCall, hasToolCallMap := payload["toolCall"].(map[string]any)
	eventVal, hasEvent := payload["hookEventName"]
	isAgy := hasToolCallMap || (hasEvent && eventVal != nil)

	event, _ := eventVal.(string)
	conv, _ := payload["conversationId"].(string)
	if !safeConvIDRe.MatchString(conv) || strings.Contains(conv, "..") {
		conv = ""
	}
	cwd, _ := payload["cwd"].(string)

	file := ""
	if isAgy {
		if hasToolCallMap {
			if args, ok := toolCall["args"].(map[string]any); ok {
				for _, k := range agyFileKeys {
					if v, ok := args[k].(string); ok && v != "" {
						file = v
						break
					}
				}
			}
		}
		if file != "" && !strings.HasPrefix(file, "/") && cwd != "" {
			file = cwd + "/" + file
		}
	} else {
		if inp, ok := payload["tool_input"].(map[string]any); ok {
			if v, ok := inp["file_path"].(string); ok && v != "" {
				file = v
			}
		}
		if file == "" {
			if v, ok := payload["file_path"].(string); ok && v != "" {
				file = v
			}
		}
	}

	return PostEditInput{
		IsAgy:  isAgy,
		Event:  stripCRLF(event),
		ConvID: stripCRLF(conv),
		File:   stripCRLF(file),
	}, true
}

// FormatPreInvocation encodes queued lint text into an Antigravity PreInvocation injectSteps JSON response.
func FormatPreInvocation(text string) string {
	if text == "" {
		return "{}\n"
	}
	type sysMsg struct {
		SystemMessage string `json:"systemMessage"`
	}
	type step struct {
		SystemMessage sysMsg `json:"systemMessage"`
	}
	type resp struct {
		InjectSteps []step `json:"injectSteps"`
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(resp{
		InjectSteps: []step{{SystemMessage: sysMsg{SystemMessage: text}}},
	}); err != nil {
		return "{}\n"
	}
	return buf.String()
}

func runPostEdit(ctx context.Context, env guardutil.Env, _ []string, d Deps) int {
	raw, ok := readHookStdin(env.Stdin)
	if !ok || len(raw) == 0 {
		return 0
	}
	in, ok := ParsePostEdit(raw)
	if !ok {
		return 0
	}

	stateRoot := stateRootOf(env.Environ)
	stateParent := filepath.Join(stateRoot, "z-nile")
	pendingDir := filepath.Join(stateParent, "lint-pending")

	if in.Event == "PreInvocation" {
		if stateRoot != "" && in.ConvID != "" && !isSymlink(stateParent) && isNotSymlinkDir(pendingDir) {
			pfile := filepath.Join(pendingDir, in.ConvID+".txt")
			if isRegularNonSymlink(pfile) {
				tmp := fmt.Sprintf("%s.%d", pfile, os.Getpid())
				if os.Rename(pfile, tmp) == nil {
					text := readNoFollowCapped(tmp, postEditCap)
					_ = os.Remove(tmp)
					writeString(env.Stdout, FormatPreInvocation(text))
					return 0
				}
			}
		}
		writeString(env.Stdout, "{}\n")
		return 0
	}

	if dispatchDir := cli.EnvLookup(env.Environ, "ZN_DISPATCH_DIR"); dispatchDir != "" && in.File != "" {
		recordPostEditViolation(ctx, env, dispatchDir, in.File)
	}

	if !strings.HasSuffix(in.File, ".luau") || !isRegularFile(in.File) {
		if in.IsAgy {
			writeString(env.Stdout, "{}\n")
		}
		return 0
	}

	fileDir := filepath.Dir(in.File)
	top := ""
	switch foundTop, _, place := host.LocalGitPlaces(fileDir, env.Environ); place {
	case host.PlaceFound:
		top = foundTop
	case host.PlaceNone:
		if in.IsAgy {
			writeString(env.Stdout, "{}\n")
		}
		return 0
	default:
		if d.Git == nil {
			if in.IsAgy {
				writeString(env.Stdout, "{}\n")
			}
			return 0
		}
		gitTop, err := d.Git(ctx, fileDir, env.Environ, "rev-parse", "--show-toplevel")
		if err != nil || gitTop == "" {
			if in.IsAgy {
				writeString(env.Stdout, "{}\n")
			}
			return 0
		}
		top = gitTop
	}

	errMsg := lintLuauFile(ctx, top, in.File, env.Environ, d)
	if errMsg == "" {
		if in.IsAgy {
			writeString(env.Stdout, "{}\n")
		}
		return 0
	}

	if in.IsAgy {
		if stateRoot != "" && in.ConvID != "" && queuePendingLint(stateParent, pendingDir, in.ConvID, errMsg) {
			writeString(env.Stdout, "{}\n")
			return 0
		}
		writeString(env.Stderr, errMsg+"\n")
		return 2
	}

	writeString(env.Stderr, errMsg+"\n")
	return 2
}

func recordPostEditViolation(ctx context.Context, env guardutil.Env, dispatchDir, file string) {
	lookup := func(k string) string { return cli.EnvLookup(env.Environ, k) }
	dispatchMain := dispatch.DispatchMainFromEnv(lookup)
	if dispatchMain == "" {
		return
	}
	canon := guardutil.ResolveExistingPrefix
	mainCanon := canon(dispatchMain)
	stageDir := ""
	if sd := lookup("ZN_STAGE_DIR"); sd != "" {
		stageDir = canon(sd)
	}
	callerBase := filepath.Join(env.RepoRoot, env.RelCwd)
	worktree := dispatch.WorktreeRootFor(mainCanon, canon, lookup("ZN_LAUNCHER_TOP"), env.RepoRoot, callerBase)
	target := file
	if !filepath.IsAbs(target) && callerBase != "" {
		target = filepath.Join(callerBase, target)
	}
	targetCanon := canon(target)
	if !dispatch.IsForbiddenMainPath(mainCanon, worktree, stageDir, nil, targetCanon) {
		return
	}
	var homeCaches []string
	if reg, err := projects.AtEnv(ctx, mainCanon, env.Environ, "origin/main"); err == nil {
		for _, p := range reg.Projects {
			if hc := dispatch.HomeCacheDir(mainCanon, p.Home); hc != "" {
				homeCaches = append(homeCaches, canon(hc))
			}
		}
	}
	if dispatch.IsForbiddenMainPath(mainCanon, worktree, stageDir, homeCaches, targetCanon) {
		_ = dispatch.AppendViolation(dispatchDir, dispatch.Violation{
			Source: "post-edit",
			Action: "edit",
			Path:   targetCanon,
			Detail: "forbidden main-checkout edit",
		})
	}
}

func lintLuauFile(ctx context.Context, top, file string, environ []string, d Deps) string {
	if d.Lint == nil {
		return "lint runner unavailable"
	}
	_, code, err := d.Lint(ctx, top, environ, "stylua", file)
	if err != nil || code != 0 {
		if code < 0 && err != nil {
			return err.Error()
		}
		return "stylua could not parse " + file
	}
	out, code, err := d.Lint(ctx, top, environ, "selene", "--quiet", file)
	if err != nil || code != 0 {
		trimmed := strings.TrimRight(out, "\n")
		if trimmed != "" {
			return trimmed
		}
		if err != nil {
			return err.Error()
		}
		return fmt.Sprintf("selene exited %d for %s", code, file)
	}
	return ""
}

func queuePendingLint(stateParent, pendingDir, convID, errMsg string) bool {
	if isSymlink(stateParent) || isSymlink(pendingDir) {
		return false
	}
	if st, err := os.Lstat(pendingDir); err == nil && !st.IsDir() {
		return false
	}
	pfile := filepath.Join(pendingDir, convID+".txt")
	if isSymlink(pfile) {
		return false
	}
	if err := os.MkdirAll(pendingDir, 0o755); err != nil {
		return false
	}
	if !isNotSymlinkDir(stateParent) || !isNotSymlinkDir(pendingDir) || isSymlink(pfile) {
		return false
	}
	sweepOldPending(pendingDir)

	existing := ""
	if isRegularNonSymlink(pfile) {
		existing = readNoFollowCapped(pfile, postEditCap)
	}
	combined := errMsg
	if existing != "" {
		combined = existing + "\n" + errMsg
	}
	if len(combined) > pendingMaxLen {
		combined = combined[:pendingMaxLen]
	}
	f, err := os.OpenFile(pfile, os.O_WRONLY|os.O_CREATE|os.O_TRUNC|syscall.O_NOFOLLOW, 0o644)
	if err != nil {
		return false
	}
	_, werr := io.WriteString(f, combined+"\n")
	cerr := f.Close()
	return werr == nil && cerr == nil
}

func sweepOldPending(pendingDir string) {
	entries, err := os.ReadDir(pendingDir)
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-24 * time.Hour)
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".txt") {
			continue
		}
		p := filepath.Join(pendingDir, name)
		st, err := os.Lstat(p)
		if err != nil || st.Mode()&fs.ModeSymlink != 0 || !st.Mode().IsRegular() {
			continue
		}
		if st.ModTime().Before(cutoff) {
			_ = os.Remove(p)
		}
	}
}

func isSymlink(p string) bool {
	st, err := os.Lstat(p)
	return err == nil && st.Mode()&fs.ModeSymlink != 0
}

func isNotSymlinkDir(p string) bool {
	st, err := os.Lstat(p)
	return err == nil && st.Mode()&fs.ModeSymlink == 0 && st.IsDir()
}

func isRegularNonSymlink(p string) bool {
	st, err := os.Lstat(p)
	return err == nil && st.Mode()&fs.ModeSymlink == 0 && st.Mode().IsRegular()
}

func isRegularFile(p string) bool {
	if p == "" {
		return false
	}
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular()
}

func readNoFollowCapped(p string, capBytes int64) string {
	f, err := os.OpenFile(p, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return ""
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, capBytes))
	if err != nil {
		return ""
	}
	return string(b)
}
