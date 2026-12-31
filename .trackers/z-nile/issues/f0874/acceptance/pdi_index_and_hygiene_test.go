package f0874_acceptance_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func repoRootAC1(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	dir := wd
	for {
		if _, err := os.Stat(filepath.Join(dir, "z-nile", "projects.toml")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("cannot locate repo root from %s", wd)
		}
		dir = parent
	}
}

func runCmdAC1(t *testing.T, dir string, env []string, bin string, args ...string) (string, string, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	cmd.Env = env
	var so, se bytes.Buffer
	cmd.Stdout = &so
	cmd.Stderr = &se
	err := cmd.Run()
	if err == nil {
		return so.String(), se.String(), 0
	}
	if ee, ok := err.(*exec.ExitError); ok {
		return so.String(), se.String(), ee.ExitCode()
	}
	t.Fatalf("run %s %v: %v", bin, args, err)
	return "", "", -1
}

func writeFileAC1(t *testing.T, p, body string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", p, err)
	}
	if err := os.WriteFile(p, []byte(body), mode); err != nil {
		t.Fatalf("write %s: %v", p, err)
	}
}

func gitBinAC1(cleanPath string) string {
	if p := os.Getenv("ZN_REAL_GIT"); p != "" {
		return p
	}
	for _, d := range filepath.SplitList(cleanPath) {
		cand := filepath.Join(d, "git")
		if fi, err := os.Stat(cand); err == nil && !fi.IsDir() && fi.Mode()&0o111 != 0 {
			return cand
		}
	}
	return "git"
}

func mustGitAC1(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	bin := "git"
	for _, kv := range env {
		if strings.HasPrefix(kv, "PATH=") {
			bin = gitBinAC1(strings.TrimPrefix(kv, "PATH="))
			break
		}
	}
	so, se, code := runCmdAC1(t, dir, env, bin, args...)
	if code != 0 {
		t.Fatalf("git %v failed (%d):\n%s\n%s", args, code, so, se)
	}
	return strings.TrimSpace(so)
}

func TestAC1_PDIIndexAndGoHygiene(t *testing.T) {
	root := repoRootAC1(t)
	goDir := filepath.Join(root, "z-nile", "go")

	// 1. Go hygiene: gofmt -l empty, go vet ./... clean, stdlib-only go.mod.
	if out, errOut, code := runCmdAC1(t, goDir, os.Environ(), "gofmt", "-l", "."); code != 0 || strings.TrimSpace(out) != "" {
		t.Fatalf("gofmt -l failed (code %d):\n%s\n%s", code, out, errOut)
	}
	if out, errOut, code := runCmdAC1(t, goDir, os.Environ(), "go", "vet", "./..."); code != 0 {
		t.Fatalf("go vet ./... failed (%d):\n%s\n%s", code, out, errOut)
	}
	goModRaw, err := os.ReadFile(filepath.Join(goDir, "go.mod"))
	if err != nil {
		t.Fatalf("read go.mod: %v", err)
	}
	if strings.Contains(string(goModRaw), "require ") || strings.Contains(string(goModRaw), "require(") {
		t.Fatalf("z-nile/go/go.mod must remain standard-library only")
	}

	// 2. Build znlive and spin up against an isolated fixture under .cache/fx with seeded PDIs.
	binDir := t.TempDir()
	znliveBin := filepath.Join(binDir, "znlive")
	if so, se, code := runCmdAC1(t, goDir, os.Environ(), "go", "build", "-o", znliveBin, "./cmd/znlive"); code != 0 {
		t.Fatalf("go build ./cmd/znlive failed (%d):\n%s\n%s", code, so, se)
	}

	tmpBase := filepath.Join(root, ".cache", "fx")
	if err := os.MkdirAll(tmpBase, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", tmpBase, err)
	}
	tmp, err := os.MkdirTemp(tmpBase, "f0874-ac1-*")
	if err != nil {
		t.Fatalf("mkdtemp: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(tmp) })
	tmp, _ = filepath.EvalSymlinks(tmp)

	sockDir, err := os.MkdirTemp("", "s")
	if err != nil {
		t.Fatalf("mkdtemp sock: %v", err)
	}
	sockDir, _ = filepath.EvalSymlinks(sockDir)
	t.Cleanup(func() { _ = os.RemoveAll(sockDir) })

	bareDir := filepath.Join(tmp, "origin.git")
	mainDir := filepath.Join(tmp, "main")
	stateDir := filepath.Join(tmp, "state")
	homeDir := filepath.Join(tmp, "home")
	for _, d := range []string{bareDir, mainDir, stateDir, homeDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}

	cleanDirs := make([]string, 0)
	for _, d := range filepath.SplitList(os.Getenv("PATH")) {
		if d == "" || strings.HasSuffix(filepath.ToSlash(d), "/z-nile/bin") || filepath.ToSlash(d) == "z-nile/bin" {
			continue
		}
		cleanDirs = append(cleanDirs, d)
	}
	cleanPath := strings.Join(cleanDirs, string(os.PathListSeparator))
	env := []string{
		"PATH=" + cleanPath,
		"HOME=" + homeDir,
		"XDG_CONFIG_HOME=" + filepath.Join(homeDir, ".config"),
		"XDG_STATE_HOME=" + filepath.Join(homeDir, ".local", "state"),
		"XDG_CACHE_HOME=" + filepath.Join(homeDir, ".cache"),
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CEILING_DIRECTORIES=" + tmp,
		"GIT_ALLOW_PROTOCOL=file",
		"GIT_TERMINAL_PROMPT=0",
		"GIT_AUTHOR_NAME=Fixture",
		"GIT_AUTHOR_EMAIL=fixture@example.invalid",
		"GIT_COMMITTER_NAME=Fixture",
		"GIT_COMMITTER_EMAIL=fixture@example.invalid",
		"PICKMAN_FENCE_SPECS=1",
	}

	mustGitAC1(t, bareDir, env, "init", "--bare", "-b", "main")
	mustGitAC1(t, mainDir, env, "init", "-b", "main")
	mustGitAC1(t, mainDir, env, "remote", "add", "origin", bareDir)
	writeFileAC1(t, filepath.Join(mainDir, ".gitignore"), ".cache/\n.worktree/\n", 0o644)
	writeFileAC1(t, filepath.Join(mainDir, "z-nile/projects.toml"), "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n", 0o644)
	writeFileAC1(t, filepath.Join(mainDir, ".trackers/z-nile/tributaries.toml"), "[[tributary]]\nname = \"ui\"\npurpose = \"UI\"\n", 0o644)
	writeFileAC1(t, filepath.Join(mainDir, "z-nile/app/index.html"), "<!doctype html><title>stub</title>", 0o644)
	writeFileAC1(t, filepath.Join(mainDir, "z-nile/app/live.js"), "// stub", 0o644)

	// Seed P0001 (reported with valid report.md) and P0002 (open without report.md).
	p1Doc := "---\nid: P0001\ntitle: Measure cache hits\nslug: measure-cache-hits\nproject: z-nile\nstatus: reported\ncreated: 2026-12-31\npromoted_issue:\nclose_reason:\n---\n\n# P0001: Measure cache hits\n\n## Hunch\nCheck ETag hit ratio.\n\n## Questions\n- How fast is 304?\n\n## Evidence summary\nreported — see report.md\n\n## Outcome\npending\n"
	p1Report := "# Report: P0001\n\nMeasure cache hits\n\n## Scope\nRead-only investigation.\n\n## Findings\n### Measurements\n304 took 0.4ms.\n\n### Code inspection\netag.go:42\n\n### Logs\nnone — benchmark only.\n\n### Web research & prior art\nnone — internal.\n\n## Recommendation\npromote — add gzip ETag.\n"
	p2Doc := "---\nid: P0002\ntitle: Open hunch\nslug: open-hunch\nproject: z-nile\nstatus: open\ncreated: 2026-12-31\npromoted_issue:\nclose_reason:\n---\n\n# P0002: Open hunch\n\n## Hunch\nInvestigate startup.\n\n## Questions\n- none\n\n## Evidence summary\npending\n\n## Outcome\npending\n"
	writeFileAC1(t, filepath.Join(mainDir, ".trackers/z-nile/pdis/P0001/P0001.md"), p1Doc, 0o644)
	writeFileAC1(t, filepath.Join(mainDir, ".trackers/z-nile/pdis/P0001/report.md"), p1Report, 0o644)
	writeFileAC1(t, filepath.Join(mainDir, ".trackers/z-nile/pdis/P0002/P0002.md"), p2Doc, 0o644)

	mustGitAC1(t, mainDir, env, "add", ".")
	mustGitAC1(t, mainDir, env, "commit", "-m", "seed pdis")
	mustGitAC1(t, mainDir, env, "push", "-u", "origin", "main")

	// Start znlive serve and open the HTTP app via the Unix socket.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srvCmd := exec.CommandContext(ctx, znliveBin, "serve",
		"--dir", stateDir,
		"--sock-dir", sockDir,
		"--repo-root", mainDir,
	)
	srvCmd.Dir = mainDir
	srvCmd.Env = append(env, "ZN_LIVE_BUS_SYNC=off")
	srvCmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var srvOut bytes.Buffer
	srvCmd.Stdout = &srvOut
	srvCmd.Stderr = &srvOut
	if err := srvCmd.Start(); err != nil {
		t.Fatalf("start znlive: %v", err)
	}
	t.Cleanup(func() {
		cancel()
		if srvCmd.Process != nil {
			_ = syscall.Kill(-srvCmd.Process.Pid, syscall.SIGKILL)
		}
		_ = srvCmd.Wait()
	})

	ptrPath := filepath.Join(stateDir, "socket")
	sockPath := ""
	for i := 0; i < 300 && sockPath == ""; i++ {
		if raw, rerr := os.ReadFile(ptrPath); rerr == nil {
			if p := strings.TrimSpace(string(raw)); p != "" {
				if c, derr := net.DialTimeout("unix", p, 100*time.Millisecond); derr == nil {
					_ = c.Close()
					sockPath = p
					break
				}
			}
		}
		time.Sleep(30 * time.Millisecond)
	}
	if sockPath == "" {
		t.Fatalf("daemon socket not ready via %s:\n%s", ptrPath, srvOut.String())
	}
	conn, err := net.DialTimeout("unix", sockPath, 2*time.Second)
	if err != nil {
		t.Fatalf("dial %s: %v", sockPath, err)
	}
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	if err := json.NewEncoder(conn).Encode(map[string]any{
		"op":    "app",
		"proto": 1,
		"dir":   stateDir,
		"page":  filepath.Join(mainDir, "z-nile/app/index.html"),
	}); err != nil {
		_ = conn.Close()
		t.Fatalf("encode app req: %v", err)
	}
	var appRep map[string]any
	if err := json.NewDecoder(conn).Decode(&appRep); err != nil {
		_ = conn.Close()
		t.Fatalf("decode app resp: %v", err)
	}
	_ = conn.Close()
	if ok, _ := appRep["ok"].(bool); !ok {
		t.Fatalf("app open failed: %v", appRep)
	}
	addr, _ := appRep["addr"].(string)

	// 3. Verify GET /api/pdis serves pre-gzipped JSON with ETag and 304 Not Modified.
	tr := &http.Transport{DisableCompression: true}
	client := &http.Client{Timeout: 10 * time.Second, Transport: tr}
	req, err := http.NewRequest(http.MethodGet, "http://"+addr+"/api/pdis", nil)
	if err != nil {
		t.Fatalf("new req: %v", err)
	}
	req.Header.Set("Accept-Encoding", "gzip")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("GET /api/pdis: %v\nlogs:\n%s", err, srvOut.String())
	}
	rawGz, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/pdis status = %d, want 200 (body: %s)", resp.StatusCode, string(rawGz))
	}
	if ce := resp.Header.Get("Content-Encoding"); ce != "gzip" {
		t.Fatalf("GET /api/pdis Content-Encoding = %q, want gzip", ce)
	}
	if !strings.Contains(strings.ToLower(resp.Header.Get("Vary")), "accept-encoding") {
		t.Fatalf("GET /api/pdis Vary = %q, want Accept-Encoding", resp.Header.Get("Vary"))
	}
	etag := resp.Header.Get("ETag")
	if etag == "" {
		t.Fatalf("GET /api/pdis missing ETag header")
	}
	gr, err := gzip.NewReader(bytes.NewReader(rawGz))
	if err != nil {
		t.Fatalf("gzip.NewReader: %v", err)
	}
	decodedBytes, err := io.ReadAll(gr)
	_ = gr.Close()
	if err != nil {
		t.Fatalf("gunzip body: %v", err)
	}

	var pdisResp struct {
		State string `json:"state"`
		Facts *struct {
			PDIs []struct {
				ID         string `json:"id"`
				Title      string `json:"title"`
				Project    string `json:"project"`
				Status     string `json:"status"`
				HasReport  bool   `json:"has_report"`
				ReportText string `json:"report_text"`
				CheckOK    bool   `json:"check_ok"`
			} `json:"pdis"`
		} `json:"facts"`
	}
	if err := json.Unmarshal(decodedBytes, &pdisResp); err != nil {
		t.Fatalf("unmarshal /api/pdis: %v (body: %s)", err, string(decodedBytes))
	}
	if pdisResp.State != "ok" || pdisResp.Facts == nil || len(pdisResp.Facts.PDIs) != 2 {
		t.Fatalf("/api/pdis expected 2 PDIs, got state=%q count=%d", pdisResp.State, func() int {
			if pdisResp.Facts == nil {
				return 0
			}
			return len(pdisResp.Facts.PDIs)
		}())
	}
	byID := map[string]struct {
		Status     string
		HasReport  bool
		ReportText string
		CheckOK    bool
	}{}
	for _, p := range pdisResp.Facts.PDIs {
		byID[p.ID] = struct {
			Status     string
			HasReport  bool
			ReportText string
			CheckOK    bool
		}{p.Status, p.HasReport, p.ReportText, p.CheckOK}
	}
	if p1, ok := byID["P0001"]; !ok || p1.Status != "reported" || !p1.HasReport || !p1.CheckOK || !strings.Contains(p1.ReportText, "304 took 0.4ms") {
		t.Fatalf("P0001 indexed fields mismatch: %+v", p1)
	}
	if p2, ok := byID["P0002"]; !ok || p2.Status != "open" || p2.HasReport || !p2.CheckOK {
		t.Fatalf("P0002 indexed fields mismatch: %+v", p2)
	}

	// 4. Conditional GET with If-None-Match returns 304 Not Modified.
	req304, _ := http.NewRequest(http.MethodGet, "http://"+addr+"/api/pdis", nil)
	req304.Header.Set("If-None-Match", etag)
	resp304, err := client.Do(req304)
	if err != nil {
		t.Fatalf("conditional GET /api/pdis: %v", err)
	}
	_ = resp304.Body.Close()
	if resp304.StatusCode != http.StatusNotModified {
		t.Fatalf("conditional GET /api/pdis status = %d, want 304", resp304.StatusCode)
	}

	// 5. Uncompressed GET /api/pdis returns plain JSON without Content-Encoding: gzip.
	reqPlain, _ := http.NewRequest(http.MethodGet, "http://"+addr+"/api/pdis", nil)
	respPlain, err := client.Do(reqPlain)
	if err != nil {
		t.Fatalf("plain GET /api/pdis: %v", err)
	}
	plainBody, _ := io.ReadAll(respPlain.Body)
	_ = respPlain.Body.Close()
	if respPlain.StatusCode != http.StatusOK || respPlain.Header.Get("Content-Encoding") != "" {
		t.Fatalf("plain GET /api/pdis status=%d encoding=%q, want 200 and empty", respPlain.StatusCode, respPlain.Header.Get("Content-Encoding"))
	}
	if !bytes.Equal(bytes.TrimSpace(plainBody), bytes.TrimSpace(decodedBytes)) {
		t.Fatalf("plain GET /api/pdis body differs from gunzipped body")
	}

	// 6. Verify PDIs are excluded from /api/units backlog items.
	respUnits, err := client.Get("http://" + addr + "/api/units")
	if err != nil {
		t.Fatalf("GET /api/units: %v", err)
	}
	unitsBody, _ := io.ReadAll(respUnits.Body)
	_ = respUnits.Body.Close()
	if strings.Contains(string(unitsBody), "P0001") || strings.Contains(string(unitsBody), "P0002") {
		t.Fatalf("/api/units must not include PDIs outside the backlog")
	}
}

func strconvItoaAC1(n int) string {
	if n == 0 {
		return "0"
	}
	var digits [20]byte
	i := len(digits)
	for n > 0 {
		i--
		digits[i] = byte('0' + n%10)
		n /= 10
	}
	return string(digits[i:])
}
