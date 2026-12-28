package livecmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"znile/internal/agentenv"
	"znile/internal/proc"
	"znile/internal/web"
)

const engineActionTimeout = 120 * time.Second

// engineRunner implements web.ActionRunner by serializing bounded native Go zn invocations in the canonical checkout.
type engineRunner struct {
	repoRoot string
	liveDir  string
	named    bool

	envMu     sync.RWMutex
	ownerHome string
	ownerPath string
	ownerEnv  []string

	execMu sync.Mutex
}

func newEngineRunner(repoRoot, liveDir string, named bool) *engineRunner {
	return &engineRunner{
		repoRoot: repoRoot,
		liveDir:  liveDir,
		named:    named,
	}
}

func (e *engineRunner) setOwnerEnv(home, path string, extra []string) {
	e.envMu.Lock()
	e.ownerHome = home
	e.ownerPath = sanitizeOwnerPath(path)
	if e.named && len(extra) > 0 {
		e.ownerEnv = append([]string(nil), extra...)
	} else {
		e.ownerEnv = nil
	}
	e.envMu.Unlock()
}

func (e *engineRunner) clearOwnerEnv() {
	e.envMu.Lock()
	e.ownerHome = ""
	e.ownerPath = ""
	e.ownerEnv = nil
	e.envMu.Unlock()
}

func isStrippedEngineVar(name string, banned map[string]bool) bool {
	if banned[name] {
		return true
	}
	switch name {
	case "HOME", "PATH":
		return true
	}
	return strings.HasPrefix(name, "ZN_DISPATCH") ||
		strings.HasPrefix(name, "ZN_PUBLISH_") ||
		strings.HasPrefix(name, "ZN_LIVE") ||
		strings.HasPrefix(name, "ZN_WORKER")
}

func (e *engineRunner) buildEnv(home, path string, extra []string) []string {
	banned := map[string]bool{}
	for _, k := range agentenv.All() {
		banned[k] = true
	}
	overrides := map[string]string{}
	var order []string
	put := func(k, v string) {
		if _, seen := overrides[k]; !seen {
			order = append(order, k)
		}
		overrides[k] = v
	}
	for _, kv := range os.Environ() {
		k, v, ok := strings.Cut(kv, "=")
		if !ok || isStrippedEngineVar(k, banned) {
			continue
		}
		put(k, v)
	}
	if e.named {
		for _, kv := range extra {
			k, v, ok := strings.Cut(kv, "=")
			if !ok || isStrippedEngineVar(k, banned) {
				continue
			}
			put(k, v)
		}
	}
	if home != "" {
		put("HOME", home)
	}
	if path != "" {
		put("PATH", path)
	}
	put("ZN_LIVE_DIR", e.liveDir)
	put("ZN_LIVE_ROOT", e.repoRoot)
	put("ZN_LIVE", "")
	if self, err := os.Executable(); err == nil && self != "" {
		put("ZN_LIVE_BIN", self)
	}
	out := make([]string, 0, len(order))
	for _, k := range order {
		out = append(out, k+"="+overrides[k])
	}
	return out
}

func isExecRegularFile(p string) bool {
	if p == "" {
		return false
	}
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular() && st.Mode()&0o111 != 0
}

func lookPathIn(pathList, name string) string {
	for _, dir := range filepath.SplitList(pathList) {
		if dir == "" {
			continue
		}
		cand := filepath.Join(dir, name)
		if isExecRegularFile(cand) {
			return cand
		}
	}
	return ""
}

func resolveZnBin(repoRoot, ownerPath string, extra []string, named bool) (string, bool) {
	if named {
		if bin := lookupEnvList(extra, "ZN_GO_BIN"); isExecRegularFile(bin) {
			return bin, true
		}
		if bin := os.Getenv("ZN_GO_BIN"); isExecRegularFile(bin) {
			return bin, true
		}
	}
	if repoRoot != "" {
		if cand := filepath.Join(repoRoot, "zn"); isExecRegularFile(cand) {
			return cand, true
		}
	}
	if self, err := os.Executable(); err == nil && self != "" {
		if !strings.Contains(filepath.Base(self), "znlive") && isExecRegularFile(self) {
			return self, true
		}
	}
	if found := lookPathIn(ownerPath, "zn"); found != "" {
		return found, true
	}
	return "", false
}

func (e *engineRunner) run(ctx context.Context, stdin string, args ...string) (string, string, int, error) {
	e.execMu.Lock()
	defer e.execMu.Unlock()

	if e.repoRoot == "" {
		return "", "", -1, errors.New("repository root is not configured for owner actions")
	}
	e.envMu.RLock()
	home := e.ownerHome
	path := e.ownerPath
	extra := append([]string(nil), e.ownerEnv...)
	e.envMu.RUnlock()
	if home == "" {
		home = os.Getenv("HOME")
	}
	if path == "" {
		path = sanitizeOwnerPath(os.Getenv("PATH"))
	}
	znBin, ok := resolveZnBin(e.repoRoot, path, extra, e.named)
	if !ok {
		return "", "", -1, errors.New("zn binary not found for owner actions")
	}
	runCtx, cancel := context.WithTimeout(ctx, engineActionTimeout)
	defer cancel()

	cmd := exec.CommandContext(runCtx, znBin, args...)
	cmd.Dir = e.repoRoot
	cmd.Env = e.buildEnv(home, path, extra)
	cmd.Stdin = strings.NewReader(stdin)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process != nil && cmd.Process.Pid > 1 {
			return proc.KillGroup(cmd.Process.Pid, 2*time.Second)
		}
		return os.ErrProcessDone
	}
	cmd.WaitDelay = 2 * time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err == nil {
		return stdout.String(), stderr.String(), 0, nil
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return stdout.String(), stderr.String(), ee.ExitCode(), err
	}
	return stdout.String(), stderr.String(), -1, err
}

func mapEngineError(stdout, stderr string, code int, err error) (int, error) {
	msg := strings.TrimSpace(stderr)
	if msg == "" {
		msg = strings.TrimSpace(stdout)
	}
	if msg == "" {
		msg = err.Error()
	}
	switch code {
	case 2:
		return http.StatusBadRequest, errors.New(msg)
	case 3:
		return http.StatusConflict, errors.New(msg)
	default:
		if code > 0 {
			return http.StatusUnprocessableEntity, errors.New(msg)
		}
		return http.StatusInternalServerError, errors.New(msg)
	}
}

// Approve validates and applies an owner approval through `zn approve --owner-apply`.
func (e *engineRunner) Approve(ctx context.Context, req web.ApproveReq) (web.ApproveResp, int, error) {
	args := []string{"approve", "--owner-apply", req.ID, "--hash", req.Hash}
	if req.Run != "" {
		args = append(args, "--run", req.Run)
	}
	out, errOut, code, err := e.run(ctx, "", args...)
	if err != nil {
		st, mapped := mapEngineError(out, errOut, code, err)
		return web.ApproveResp{}, st, mapped
	}
	resp := web.ApproveResp{OK: true, ID: req.ID, Hash: req.Hash, Applied: true}
	trimmed := strings.TrimSpace(out)
	if lines := strings.Split(trimmed, "\n"); len(lines) > 0 {
		last := strings.TrimSpace(lines[len(lines)-1])
		var parsed struct {
			Applied bool   `json:"applied"`
			Landed  bool   `json:"landed"`
			Raft    string `json:"raft"`
		}
		if json.Unmarshal([]byte(last), &parsed) == nil {
			resp.Landed = parsed.Landed
			resp.Raft = parsed.Raft
		}
	}
	return resp, http.StatusOK, nil
}

// Answer records owner answers into question files through `zn approve --owner-answer`.
func (e *engineRunner) Answer(ctx context.Context, req web.AnswerReq) (web.AnswerResp, int, error) {
	payload, err := json.Marshal(req.Answers)
	if err != nil {
		return web.AnswerResp{}, http.StatusBadRequest, err
	}
	args := []string{"approve", "--owner-answer", req.ID, "--hash", req.Hash}
	if req.Source != "" {
		args = append(args, "--source", req.Source)
	}
	out, errOut, code, err := e.run(ctx, string(payload), args...)
	if err != nil {
		st, mapped := mapEngineError(out, errOut, code, err)
		return web.AnswerResp{}, st, mapped
	}
	resp := web.AnswerResp{OK: true, ID: req.ID, Source: req.Source}
	trimmed := strings.TrimSpace(out)
	if lines := strings.Split(trimmed, "\n"); len(lines) > 0 {
		last := strings.TrimSpace(lines[len(lines)-1])
		var parsed struct {
			Source   string `json:"source"`
			NextHint string `json:"nextHint"`
		}
		if json.Unmarshal([]byte(last), &parsed) == nil {
			if parsed.Source != "" {
				resp.Source = parsed.Source
			}
			resp.NextHint = parsed.NextHint
		}
	}
	return resp, http.StatusOK, nil
}

// Rework records owner rework feedback through `zn rework --owner-apply`.
func (e *engineRunner) Rework(ctx context.Context, req web.ReworkReq) (web.ReworkResp, int, error) {
	args := []string{"rework", req.ID, "--stage", req.Stage, "--note-stdin", "--hash", req.Hash, "--owner-apply"}
	if req.Guess != "" {
		args = append(args, "--guess", req.Guess)
	}
	out, errOut, code, err := e.run(ctx, req.Reason, args...)
	if err != nil {
		st, mapped := mapEngineError(out, errOut, code, err)
		return web.ReworkResp{}, st, mapped
	}
	return web.ReworkResp{OK: true, ID: req.ID, Stage: req.Stage}, http.StatusOK, nil
}

// NewIdea creates and publishes a backlog idea stub through `zn new issue --owner-idea`.
func (e *engineRunner) NewIdea(ctx context.Context, req web.IdeaReq) (web.IdeaResp, int, error) {
	args := []string{"new", "issue", req.Kind, req.Slug, "--owner-idea", "--desc-stdin"}
	if req.Title != "" {
		args = append(args, "--title", req.Title)
	}
	if req.Project != "" {
		args = append(args, "--project", req.Project)
	}
	out, errOut, code, err := e.run(ctx, req.Desc, args...)
	if err != nil {
		st, mapped := mapEngineError(out, errOut, code, err)
		return web.IdeaResp{}, st, mapped
	}
	var id, path string
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		line = strings.TrimSpace(line)
		if a, b, ok := strings.Cut(line, "\t"); ok && a != "" && b != "" {
			id, path = a, b
		}
	}
	if id == "" || path == "" {
		return web.IdeaResp{}, http.StatusInternalServerError, fmt.Errorf("unexpected new-idea output: %q", strings.TrimSpace(out))
	}
	return web.IdeaResp{OK: true, ID: id, Path: path}, http.StatusOK, nil
}
