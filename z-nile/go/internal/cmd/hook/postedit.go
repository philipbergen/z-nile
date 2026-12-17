package hook

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/host"
)

// PostEditInput holds the parsed fields of a Claude Code or Antigravity post-edit / pre-invocation hook payload.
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

// ParsePostEdit decodes a Claude Code or Antigravity post-edit / pre-invocation JSON payload, returning ok false on invalid input.
func ParsePostEdit(raw []byte) (PostEditInput, bool) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return PostEditInput{}, false
	}
	var payload map[string]any
	if json.Unmarshal(raw, &payload) != nil || payload == nil {
		return PostEditInput{}, false
	}
	_, hasToolCallMap := payload["toolCall"].(map[string]any)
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
		if tc, ok := payload["toolCall"].(map[string]any); ok {
			if args, ok := tc["args"].(map[string]any); ok {
				for _, k := range agyFileKeys {
					if s, ok := args[k].(string); ok && s != "" {
						file = s
						break
					}
				}
			}
		}
		if file != "" && !filepath.IsAbs(file) && cwd != "" {
			file = filepath.Join(cwd, file)
		}
	} else {
		if inp, ok := payload["tool_input"].(map[string]any); ok {
			if s, ok := inp["file_path"].(string); ok && s != "" {
				file = s
			}
		}
		if file == "" {
			if s, ok := payload["file_path"].(string); ok && s != "" {
				file = s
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

// FormatPreInvocation encodes pending lint text into an Antigravity PreInvocation injectSteps JSON response.
func FormatPreInvocation(text string) string {
	if text == "" {
		return "{}\n"
	}
	payload := map[string]any{
		"injectSteps": []map[string]any{
			{
				"systemMessage": map[string]string{
					"systemMessage": text,
				},
			},
		},
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(payload); err != nil {
		return "{}\n"
	}
	return buf.String()
}

type lintRunnerFunc func(ctx context.Context, top, file string, environ []string) string

func runPostEdit(ctx context.Context, env guardutil.Env, _ []string) int {
	return runPostEditWith(ctx, env, runLuauLinters)
}

func runPostEditWith(ctx context.Context, env guardutil.Env, lintFn lintRunnerFunc) int {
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
		if stateRoot != "" && in.ConvID != "" && isNotSymlinkDir(stateParent) && isNotSymlinkDir(pendingDir) {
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

	if !strings.HasSuffix(in.File, ".luau") || !isRegularFile(in.File) {
		if in.IsAgy {
			writeString(env.Stdout, "{}\n")
		}
		return 0
	}

	top, _, found := host.LocalGitPlacesWithEnv(filepath.Dir(in.File), env.Environ)
	if !found {
		if in.IsAgy {
			writeString(env.Stdout, "{}\n")
		}
		return 0
	}

	errMsg := lintFn(ctx, top, in.File, env.Environ)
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

func runLuauLinters(ctx context.Context, top, file string, environ []string) string {
	runEnv := ensureRokitOnPath(environ)
	lctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()

	styluaPath, err := lookPathInEnv("stylua", runEnv)
	if err != nil {
		return "stylua could not parse " + file
	}
	scmd := exec.CommandContext(lctx, styluaPath, file)
	scmd.Dir = top
	scmd.Env = runEnv
	if err := scmd.Run(); err != nil {
		return "stylua could not parse " + file
	}

	selenePath, err := lookPathInEnv("selene", runEnv)
	if err != nil {
		return err.Error()
	}
	lcmd := exec.CommandContext(lctx, selenePath, "--quiet", file)
	lcmd.Dir = top
	lcmd.Env = runEnv
	out, err := lcmd.CombinedOutput()
	if err != nil {
		return strings.TrimRight(string(out), "\n")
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

func ensureRokitOnPath(environ []string) []string {
	home := cli.EnvLookup(environ, "HOME")
	if home == "" || !filepath.IsAbs(home) {
		return environ
	}
	rokit := filepath.Join(home, ".rokit", "bin")
	out := make([]string, len(environ))
	copy(out, environ)
	for i, kv := range out {
		if v, ok := strings.CutPrefix(kv, "PATH="); ok {
			for _, part := range filepath.SplitList(v) {
				if part == rokit {
					return out
				}
			}
			if v == "" {
				out[i] = "PATH=" + rokit
			} else {
				out[i] = "PATH=" + rokit + string(os.PathListSeparator) + v
			}
			return out
		}
	}
	return append(out, "PATH="+rokit+string(os.PathListSeparator)+"/usr/bin:/bin")
}

func lookPathInEnv(name string, environ []string) (string, error) {
	pathVal := cli.EnvLookup(environ, "PATH")
	if pathVal == "" {
		return "", errors.New(name + " not found on PATH")
	}
	for _, dir := range filepath.SplitList(pathVal) {
		if dir == "" {
			continue
		}
		cand := filepath.Join(dir, name)
		st, err := os.Stat(cand)
		if err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
			return cand, nil
		}
	}
	return "", errors.New(name + " not found on PATH")
}
