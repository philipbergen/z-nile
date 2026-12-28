package livecmd

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"znile/internal/agentenv"
	"znile/internal/fsx"
	"znile/internal/live"
	"znile/internal/proc"
	"znile/internal/web"
)

const (
	engineActionTimeout = 120 * time.Second
	workerSpawnLogBytes = 1 << 20
	pausedFileName      = "paused.json"
	talkActionTimeout   = 30 * time.Second
)

var talkNoteSeq atomic.Uint64

type persistedPause struct {
	Version     int      `json:"version"`
	Paused      bool     `json:"paused"`
	PausedUnits []string `json:"paused_units"`
}

func loadPausedState(liveDir string) (bool, []string) {
	if liveDir == "" {
		return false, nil
	}
	raw, err := os.ReadFile(filepath.Join(liveDir, pausedFileName))
	if err != nil {
		return false, nil
	}
	var p persistedPause
	if json.Unmarshal(raw, &p) != nil || p.Version != 1 {
		return false, nil
	}
	return p.Paused, p.PausedUnits
}

func savePausedState(liveDir string, paused bool, units []string) error {
	if liveDir == "" {
		return nil
	}
	if units == nil {
		units = []string{}
	}
	raw, err := json.Marshal(persistedPause{Version: 1, Paused: paused, PausedUnits: units})
	if err != nil {
		return err
	}
	return fsx.ReplaceFile(filepath.Join(liveDir, pausedFileName), append(raw, '\n'), 0o600)
}

// engineRunner implements web.ActionRunner by serializing bounded native Go zn invocations in the canonical checkout.
type engineRunner struct {
	repoRoot string
	liveDir  string
	named    bool
	core     *live.Core

	envMu     sync.RWMutex
	ownerHome string
	ownerPath string
	ownerEnv  []string

	execMu  sync.Mutex
	spawnMu sync.Mutex
}

func newEngineRunner(repoRoot, liveDir string, named bool, core *live.Core) *engineRunner {
	return &engineRunner{
		repoRoot: repoRoot,
		liveDir:  liveDir,
		named:    named,
		core:     core,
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
	return e.runWithTimeout(ctx, engineActionTimeout, stdin, args...)
}

func (e *engineRunner) runWithTimeout(ctx context.Context, timeout time.Duration, stdin string, args ...string) (string, string, int, error) {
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
	runCtx, cancel := context.WithTimeout(ctx, timeout)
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
	if req.Tributary != "" {
		args = append(args, "--tributary", req.Tributary)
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
	return web.IdeaResp{OK: true, ID: id, Path: path, Idea: "queued"}, http.StatusOK, nil
}

// EditIdea applies an owner idea edit through `zn idea --owner-edit`.
func (e *engineRunner) EditIdea(ctx context.Context, req web.EditIdeaReq) (web.EditIdeaResp, int, error) {
	payload := struct {
		Title         *string `json:"title,omitempty"`
		Problem       *string `json:"problem,omitempty"`
		Solution      *string `json:"solution,omitempty"`
		NonGoals      *string `json:"nonGoals,omitempty"`
		Tributary     *string `json:"tributary,omitempty"`
		ScopeDecision string  `json:"scopeDecision,omitempty"`
	}{
		Title:         req.Title,
		Problem:       req.Problem,
		Solution:      req.Solution,
		NonGoals:      req.NonGoals,
		Tributary:     req.Tributary,
		ScopeDecision: req.ScopeDecision,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return web.EditIdeaResp{}, http.StatusBadRequest, err
	}
	out, errOut, code, err := e.run(ctx, string(body), "idea", "--owner-edit", req.ID, "--hash", req.Hash)
	if err != nil {
		st, mapped := mapEngineError(out, errOut, code, err)
		return web.EditIdeaResp{}, st, mapped
	}
	var resp web.EditIdeaResp
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) == 0 || json.Unmarshal([]byte(strings.TrimSpace(lines[len(lines)-1])), &resp) != nil || !resp.OK {
		return web.EditIdeaResp{}, http.StatusInternalServerError, fmt.Errorf("unexpected edit-idea output: %q", strings.TrimSpace(out))
	}
	return resp, http.StatusOK, nil
}

// ChallengeIdea re-queues a backlog idea through `zn idea --owner-challenge`.
func (e *engineRunner) ChallengeIdea(ctx context.Context, req web.ChallengeIdeaReq) (web.ChallengeIdeaResp, int, error) {
	out, errOut, code, err := e.run(ctx, "", "idea", "--owner-challenge", req.ID, "--hash", req.Hash)
	if err != nil {
		st, mapped := mapEngineError(out, errOut, code, err)
		return web.ChallengeIdeaResp{}, st, mapped
	}
	var resp web.ChallengeIdeaResp
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) == 0 || json.Unmarshal([]byte(strings.TrimSpace(lines[len(lines)-1])), &resp) != nil || !resp.OK {
		return web.ChallengeIdeaResp{}, http.StatusInternalServerError, fmt.Errorf("unexpected challenge-idea output: %q", strings.TrimSpace(out))
	}
	return resp, http.StatusOK, nil
}

// ReleaseClaim frees a silent live claim in live.Core or releases an orphaned/active tracker claim via `zn release --owner-release`.
func (e *engineRunner) ReleaseClaim(ctx context.Context, req web.ClaimReleaseReq) (web.ClaimReleaseResp, int, error) {
	if e.core != nil {
		snap := e.core.Snapshot()
		workerByID := make(map[string]*live.Worker, len(snap.Workers))
		for _, w := range snap.Workers {
			workerByID[w.ID] = w
		}
		for _, cl := range snap.Claims {
			if cl.Unit != req.ID {
				continue
			}
			wk := workerByID[cl.Worker]
			if wk != nil && wk.State == "working" {
				return web.ClaimReleaseResp{}, http.StatusConflict, fmt.Errorf("%s is held by active worker %s", req.ID, wk.ID)
			}
			if req.Kind == "live" || (wk != nil && wk.State == "lost") {
				targetWorker := cl.Worker
				if req.Worker != "" {
					targetWorker = req.Worker
				}
				rep := e.core.Do(live.Request{
					Op:      "release",
					Proto:   live.Proto,
					Worker:  targetWorker,
					Unit:    req.ID,
					Outcome: "back",
				})
				if !rep.OK() {
					return web.ClaimReleaseResp{}, http.StatusConflict, fmt.Errorf("live release %s failed: %v", req.ID, rep["why"])
				}
				return web.ClaimReleaseResp{
					OK:           true,
					ID:           req.ID,
					Action:       "live-release",
					LiveReleased: true,
					Summary:      fmt.Sprintf("released silent live claim on %s from %s", req.ID, targetWorker),
				}, http.StatusOK, nil
			}
		}
		if req.Kind == "live" {
			return web.ClaimReleaseResp{}, http.StatusConflict, fmt.Errorf("no live claim found for %s", req.ID)
		}
	}
	out, errOut, code, err := e.run(ctx, "", "release", req.ID, "--owner-release")
	if err != nil {
		st, mapped := mapEngineError(out, errOut, code, err)
		return web.ClaimReleaseResp{}, st, mapped
	}
	resp := web.ClaimReleaseResp{OK: true, ID: req.ID, Action: "release"}
	trimmed := strings.TrimSpace(out)
	if lines := strings.Split(trimmed, "\n"); len(lines) > 0 {
		last := strings.TrimSpace(lines[len(lines)-1])
		var parsed struct {
			Action  string `json:"action"`
			Summary string `json:"summary"`
		}
		if json.Unmarshal([]byte(last), &parsed) == nil {
			if parsed.Action != "" {
				resp.Action = parsed.Action
			}
			if parsed.Summary != "" {
				resp.Summary = parsed.Summary
			}
		}
	}
	return resp, http.StatusOK, nil
}

func openSpawnLog(liveDir string) (*os.File, error) {
	if err := os.MkdirAll(liveDir, 0o700); err != nil {
		return nil, err
	}
	logPath := filepath.Join(liveDir, "worker-spawn.log")
	if st, err := os.Stat(logPath); err == nil && st.Size() >= workerSpawnLogBytes {
		_ = os.Rename(logPath, logPath+".1")
	}
	return os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
}

// SpawnWorker launches a detached `./zn work` process with a rotating 0600 log and an owned reaper goroutine.
func (e *engineRunner) SpawnWorker(_ context.Context, _ web.SpawnWorkerReq) (web.SpawnWorkerResp, int, error) {
	e.spawnMu.Lock()
	defer e.spawnMu.Unlock()

	if e.repoRoot == "" {
		return web.SpawnWorkerResp{}, http.StatusInternalServerError, errors.New("repository root is not configured for worker spawn")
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
		return web.SpawnWorkerResp{}, http.StatusInternalServerError, errors.New("zn binary not found for worker spawn")
	}
	logFile, err := openSpawnLog(e.liveDir)
	if err != nil {
		return web.SpawnWorkerResp{}, http.StatusInternalServerError, fmt.Errorf("cannot open worker spawn log: %w", err)
	}
	cmd := exec.Command(znBin, "work")
	cmd.Dir = e.repoRoot
	cmd.Env = e.buildEnv(home, path, extra)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		return web.SpawnWorkerResp{}, http.StatusInternalServerError, fmt.Errorf("cannot launch worker: %w", err)
	}
	// Owned reaper goroutine: exits as soon as the detached child finishes and closes the log file.
	go func() {
		defer logFile.Close()
		_ = cmd.Wait()
	}()
	if e.core != nil {
		e.core.Do(live.Request{Op: "poke", Proto: live.Proto, Reason: "worker-spawn"})
	}
	return web.SpawnWorkerResp{OK: true, Launched: true, Command: "./zn work"}, http.StatusOK, nil
}

// RunControl handles start, stop, pause, and resume globally or for a single item ID.
func (e *engineRunner) RunControl(ctx context.Context, req web.RunControlReq) (web.RunControlResp, int, error) {
	switch req.Action {
	case "pause":
		if e.core == nil {
			return web.RunControlResp{}, http.StatusServiceUnavailable, errors.New("live core is unavailable")
		}
		rep := e.core.Do(live.Request{Op: "pause", Proto: live.Proto, Unit: req.ID, Reason: "owner"})
		if !rep.OK() {
			return web.RunControlResp{}, http.StatusInternalServerError, fmt.Errorf("pause failed: %v", rep["why"])
		}
		paused, units := e.core.PausedState()
		if err := savePausedState(e.liveDir, paused, units); err != nil {
			return web.RunControlResp{}, http.StatusInternalServerError, fmt.Errorf("cannot persist paused state: %w", err)
		}
		return web.RunControlResp{OK: true, Action: "pause", ID: req.ID, Summary: "paused"}, http.StatusOK, nil
	case "resume":
		if e.core == nil {
			return web.RunControlResp{}, http.StatusServiceUnavailable, errors.New("live core is unavailable")
		}
		rep := e.core.Do(live.Request{Op: "resume", Proto: live.Proto, Unit: req.ID, Reason: "owner"})
		if !rep.OK() {
			return web.RunControlResp{}, http.StatusInternalServerError, fmt.Errorf("resume failed: %v", rep["why"])
		}
		paused, units := e.core.PausedState()
		if err := savePausedState(e.liveDir, paused, units); err != nil {
			return web.RunControlResp{}, http.StatusInternalServerError, fmt.Errorf("cannot persist paused state: %w", err)
		}
		return web.RunControlResp{OK: true, Action: "resume", ID: req.ID, Summary: "resumed"}, http.StatusOK, nil
	case "start":
		if e.core != nil {
			e.core.Do(live.Request{Op: "resume", Proto: live.Proto, Unit: req.ID, Reason: "owner-start"})
			paused, units := e.core.PausedState()
			if err := savePausedState(e.liveDir, paused, units); err != nil {
				return web.RunControlResp{}, http.StatusInternalServerError, fmt.Errorf("cannot persist paused state: %w", err)
			}
		}
		if _, st, err := e.SpawnWorker(ctx, web.SpawnWorkerReq{}); err != nil {
			return web.RunControlResp{}, st, err
		}
		return web.RunControlResp{OK: true, Action: "start", ID: req.ID, Summary: "resumed and launched worker"}, http.StatusOK, nil
	case "stop":
		if req.ID == "" {
			if e.core == nil {
				return web.RunControlResp{}, http.StatusServiceUnavailable, errors.New("live core is unavailable")
			}
			snap := e.core.Snapshot()
			for _, w := range snap.Workers {
				e.core.Do(live.Request{Op: "stop", Proto: live.Proto, Worker: w.ID})
			}
			e.core.Do(live.Request{Op: "pause", Proto: live.Proto, Reason: "owner-stop"})
			paused, units := e.core.PausedState()
			if err := savePausedState(e.liveDir, paused, units); err != nil {
				return web.RunControlResp{}, http.StatusInternalServerError, fmt.Errorf("cannot persist paused state: %w", err)
			}
			return web.RunControlResp{OK: true, Action: "stop", Summary: "sent stop to local workers and paused dispatch"}, http.StatusOK, nil
		}
		if e.core != nil {
			snap := e.core.Snapshot()
			workerByID := make(map[string]*live.Worker, len(snap.Workers))
			for _, w := range snap.Workers {
				workerByID[w.ID] = w
			}
			for _, cl := range snap.Claims {
				if cl.Unit == req.ID {
					if wk := workerByID[cl.Worker]; wk != nil && wk.State == "working" {
						e.core.Do(live.Request{Op: "stop", Proto: live.Proto, Worker: wk.ID})
						return web.RunControlResp{OK: true, Action: "stop", ID: req.ID, Summary: "sent stop to local worker " + wk.ID}, http.StatusOK, nil
					}
				}
			}
		}
		rel, st, err := e.ReleaseClaim(ctx, web.ClaimReleaseReq{ID: req.ID, Kind: "active"})
		if err != nil {
			return web.RunControlResp{}, st, err
		}
		return web.RunControlResp{OK: true, Action: rel.Action, ID: req.ID, Summary: rel.Summary}, http.StatusOK, nil
	default:
		return web.RunControlResp{}, http.StatusBadRequest, errors.New("action must be start, stop, pause, or resume")
	}
}

func (e *engineRunner) writeTalkNote(note string) (string, error) {
	dir := filepath.Join(e.liveDir, "talk")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	st, err := os.Lstat(dir)
	if err != nil {
		return "", err
	}
	if st.Mode()&os.ModeSymlink != 0 || !st.IsDir() {
		return "", fmt.Errorf("%s must be a real directory, not a symlink", dir)
	}
	if st.Mode().Perm()&0o077 != 0 {
		if err := os.Chmod(dir, 0o700); err != nil {
			return "", err
		}
	}
	var rb [4]byte
	_, _ = rand.Read(rb[:])
	name := fmt.Sprintf("note-%d-%d-%s.note", time.Now().UnixNano(), talkNoteSeq.Add(1), hex.EncodeToString(rb[:]))
	p := filepath.Join(dir, name)
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return "", err
	}
	if _, err := f.WriteString(note + "\n"); err != nil {
		_ = f.Close()
		_ = os.Remove(p)
		return "", err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(p)
		return "", err
	}
	_ = os.Chmod(p, 0o600)
	return p, nil
}

// Talk launches `zn talk <address> --window` through the native Go zn binary, writing an optional 0600 note file first.
func (e *engineRunner) Talk(ctx context.Context, req web.TalkReq) (web.TalkResp, int, error) {
	args := []string{"talk", req.Address, "--window"}
	if req.CLI != "" {
		args = append(args, "--cli", req.CLI)
	}
	var notePath string
	if req.Note != "" {
		p, err := e.writeTalkNote(req.Note)
		if err != nil {
			return web.TalkResp{}, http.StatusInternalServerError, fmt.Errorf("cannot write talk note: %w", err)
		}
		notePath = p
		args = append(args, "--note-file", notePath)
	}
	out, errOut, code, err := e.runWithTimeout(ctx, talkActionTimeout, "", args...)
	if err != nil {
		if notePath != "" {
			_ = os.Remove(notePath)
		}
		st, mapped := mapEngineError(out, errOut, code, err)
		return web.TalkResp{}, st, mapped
	}
	return web.TalkResp{
		OK:      true,
		Address: req.Address,
		Command: "zn talk " + req.Address,
	}, http.StatusOK, nil
}
