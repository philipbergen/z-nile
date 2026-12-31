// c0868 acceptance checks (black-box, standard library only).
// Runs a built zn binary against self-contained throwaway fixture repositories under t.TempDir()
// to verify streaming history peak-heap bounds (including lines past bufio.Scanner's 64 KiB limit)
// and parity of tracker-history.json, tracker-doneday.json, and board.html outputs.
package c0868_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

var (
	buildOnce sync.Once
	builtBin  string
	buildErr  error
	gcLineRe  = regexp.MustCompile(`^gc \d+ @[\d.]+s .*?, (\d+)->(\d+)->(\d+) MB`)
	dataRe    = regexp.MustCompile(`(?s)<script[^>]*id="board-data"[^>]*>(.*?)</script>`)
)

func repoRoot(t *testing.T) string {
	t.Helper()
	if top := os.Getenv("C0868_TOP"); top != "" {
		return top
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for d := wd; ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, "z-nile", "go", "go.mod")); err == nil {
			return d
		}
		if filepath.Dir(d) == d {
			t.Fatalf("could not locate z-nile/go/go.mod above %s", wd)
		}
	}
}

func znBin(t *testing.T) string {
	t.Helper()
	if pre := os.Getenv("C0868_BIN"); pre != "" {
		return pre
	}
	root := repoRoot(t)
	buildOnce.Do(func() {
		outDir := filepath.Join(root, ".cache", "c0868-bin")
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			buildErr = err
			return
		}
		out := filepath.Join(outDir, "zn")
		cmd := exec.Command("go", "build", "-buildvcs=false", "-o", out, "./cmd/zn")
		cmd.Dir = filepath.Join(root, "z-nile", "go")
		cmd.Env = append(os.Environ(), "GOTOOLCHAIN=local", "GOTELEMETRY=off")
		if msg, err := cmd.CombinedOutput(); err != nil {
			buildErr = fmt.Errorf("go build ./cmd/zn failed: %w\n%s", err, msg)
			return
		}
		builtBin = out
	})
	if buildErr != nil {
		t.Fatal(buildErr)
	}
	return builtBin
}

func realGit() string {
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		norm := filepath.ToSlash(dir)
		if strings.HasSuffix(norm, "/z-nile/bin") || norm == "z-nile/bin" {
			continue
		}
		cand := filepath.Join(dir, "git")
		if info, err := os.Stat(cand); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return cand
		}
	}
	return "/usr/bin/git"
}

func stripWrapperPath(rawPath string) string {
	parts := filepath.SplitList(rawPath)
	out := make([]string, 0, len(parts))
	for _, dir := range parts {
		norm := filepath.ToSlash(dir)
		if strings.HasSuffix(norm, "/z-nile/bin") || norm == "z-nile/bin" {
			continue
		}
		out = append(out, dir)
	}
	return strings.Join(out, string(filepath.ListSeparator))
}

func runGit(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	cmd := exec.Command(realGit(), args...)
	cmd.Dir = dir
	cmd.Env = env
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		t.Fatalf("git %v in %s failed: %v\nstdout: %s\nstderr: %s", args, dir, err, out.String(), errBuf.String())
	}
	return strings.TrimSpace(out.String())
}

func runFastImport(t *testing.T, dir string, env []string, write func(w io.Writer) error) {
	t.Helper()
	cmd := exec.Command(realGit(), "fast-import", "--quiet")
	cmd.Dir = dir
	cmd.Env = env
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	werr := write(stdin)
	cerr := stdin.Close()
	waitErr := cmd.Wait()
	if werr != nil || cerr != nil || waitErr != nil {
		t.Fatalf("git fast-import failed: write=%v close=%v wait=%v\nstdout: %s\nstderr: %s",
			werr, cerr, waitErr, out.String(), errBuf.String())
	}
}

type znResult struct {
	stdout string
	stderr string
	code   int
	gcPeak int
	gcRuns int
	wall   time.Duration
}

func runZN(t *testing.T, dir string, env []string, bin string, args ...string) znResult {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	runEnv := make([]string, 0, len(env)+1)
	for _, kv := range env {
		if !strings.HasPrefix(kv, "GODEBUG=") {
			runEnv = append(runEnv, kv)
		}
	}
	runEnv = append(runEnv, "GODEBUG=gctrace=1")
	cmd.Env = runEnv
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	start := time.Now()
	err := cmd.Run()
	wall := time.Since(start)
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("exec zn %v failed: %v", args, err)
		}
	}
	gcPeak, gcRuns := 0, 0
	for _, line := range strings.Split(errBuf.String(), "\n") {
		if m := gcLineRe.FindStringSubmatch(line); m != nil {
			after, _ := strconv.Atoi(m[2])
			live, _ := strconv.Atoi(m[3])
			if after > gcPeak {
				gcPeak = after
			}
			if live > gcPeak {
				gcPeak = live
			}
			gcRuns++
		}
	}
	return znResult{
		stdout: out.String(),
		stderr: errBuf.String(),
		code:   code,
		gcPeak: gcPeak,
		gcRuns: gcRuns,
		wall:   wall,
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func copyBoardAssets(t *testing.T, root, dest string) {
	t.Helper()
	for _, rel := range []string{
		"z-nile/vendor/marked.umd.js",
		"z-nile/templates/board.html",
		"z-nile/templates/issue/doc.md",
		"z-nile/templates/raft/doc.md",
	} {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		writeFile(t, filepath.Join(dest, filepath.FromSlash(rel)), string(data))
	}
}

func seedBaseRepo(t *testing.T) (mainDir string, env []string) {
	t.Helper()
	tmp := t.TempDir()
	bareDir := filepath.Join(tmp, "origin.git")
	mainDir = filepath.Join(tmp, "main")
	homeDir := filepath.Join(tmp, "home")
	if err := os.MkdirAll(homeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	baseEnv := make([]string, 0, len(os.Environ())+8)
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "HOME=") ||
			strings.HasPrefix(kv, "ZN_") ||
			strings.HasPrefix(kv, "GIT_") ||
			strings.HasPrefix(kv, "PICKMAN_") ||
			strings.HasPrefix(kv, "GODEBUG=") {
			continue
		}
		if strings.HasPrefix(kv, "PATH=") {
			baseEnv = append(baseEnv, "PATH="+stripWrapperPath(strings.TrimPrefix(kv, "PATH=")))
			continue
		}
		baseEnv = append(baseEnv, kv)
	}
	env = append(baseEnv,
		"HOME="+homeDir,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=Spec Fixture",
		"GIT_AUTHOR_EMAIL=fixture@example.invalid",
		"GIT_COMMITTER_NAME=Spec Fixture",
		"GIT_COMMITTER_EMAIL=fixture@example.invalid",
		"ZN_LIVE=off",
	)
	runGit(t, tmp, env, "init", "-q", "--bare", "-b", "main", bareDir)
	runGit(t, tmp, env, "init", "-q", "-b", "main", mainDir)
	runGit(t, mainDir, env, "config", "user.name", "Spec Fixture")
	runGit(t, mainDir, env, "config", "user.email", "fixture@example.invalid")
	runGit(t, mainDir, env, "remote", "add", "origin", bareDir)
	writeFile(t, filepath.Join(mainDir, "z-nile", "projects.toml"), "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFile(t, filepath.Join(mainDir, ".trackers", "z-nile", "tributaries.toml"), "[[tributary]]\nname = \"velocity\"\npurpose = \"Fixture tributary.\"\n")
	writeFile(t, filepath.Join(mainDir, "z-nile", "settings.toml"), "[tracker]\nmode = \"in-repo\"\n[gate]\nluau_specs = \"suspended\"\n")
	writeFile(t, filepath.Join(mainDir, ".trackers", "next"), "issue 900 quiet-amber-otter\nraft 900 calm-cedar-robin\n")
	copyBoardAssets(t, repoRoot(t), mainDir)
	if err := os.MkdirAll(filepath.Join(mainDir, ".cache"), 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, mainDir, env, "add", "-A")
	runGit(t, mainDir, env, "commit", "-qm", "seed fixture")
	runGit(t, mainDir, env, "push", "-q", "-u", "origin", "main")
	return mainDir, env
}

func emitFastCommit(w io.Writer, mark int, ts string, msg string, from int, files []struct{ path, body string }, deletes []string) error {
	if _, err := fmt.Fprintf(w, "commit refs/heads/main\nmark :%d\ncommitter Spec Fixture <fixture@example.invalid> %s +0000\ndata %d\n%s\n",
		mark, ts, len(msg), msg); err != nil {
		return err
	}
	if from > 0 {
		if _, err := fmt.Fprintf(w, "from :%d\n", from); err != nil {
			return err
		}
	}
	for _, del := range deletes {
		if _, err := fmt.Fprintf(w, "D %s\n", del); err != nil {
			return err
		}
	}
	for _, f := range files {
		if _, err := fmt.Fprintf(w, "M 100644 inline %s\ndata %d\n%s\n", f.path, len(f.body), f.body); err != nil {
			return err
		}
	}
	_, err := io.WriteString(w, "\n")
	return err
}

func extractBoardData(t *testing.T, htmlPath string) string {
	t.Helper()
	raw, err := os.ReadFile(htmlPath)
	if err != nil {
		t.Fatalf("read %s: %v", htmlPath, err)
	}
	m := dataRe.FindSubmatch(raw)
	if m == nil {
		t.Fatalf("board-data script tag missing in %s", htmlPath)
	}
	return string(m[1])
}

type historyCache struct {
	SHA    string `json:"sha"`
	Parsed struct {
		Closed   map[string]string           `json:"closed"`
		Spells   map[string][]map[string]any `json:"spells"`
		Today    string                      `json:"today"`
		DoneAt   map[string]float64          `json:"doneAt"`
		FirstAt  map[string]float64          `json:"firstAt"`
		ActiveAt map[string]float64          `json:"activeAt"`
		Warnings []string                    `json:"warnings"`
	} `json:"parsed"`
}

func readHistoryCache(t *testing.T, mainDir string) ([]byte, historyCache) {
	t.Helper()
	p := filepath.Join(mainDir, ".cache", "tracker-history.json")
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read tracker-history.json: %v", err)
	}
	var hc historyCache
	if err := json.Unmarshal(raw, &hc); err != nil {
		t.Fatalf("parse tracker-history.json: %v", err)
	}
	return raw, hc
}

// TestC0868AC1_ColdHistoryReadStreamingLowPeak verifies cold HistoryRead streams a large (>60 MB)
// tracker diff (including a >70 KiB single line past bufio.Scanner's default limit) without
// buffering the diff in heap memory, and produces identical cache and board-data on warm replay.
func TestC0868AC1_ColdHistoryReadStreamingLowPeak(t *testing.T) {
	if testing.Short() {
		t.Skip("large history fixture")
	}
	bin := znBin(t)
	mainDir, env := seedBaseRepo(t)
	parentSHA := runGit(t, mainDir, env, "rev-parse", "HEAD")

	const numUpdates = 80
	const chunkLines = 8000 // ~760 KB per commit * 80 commits ~= 61 MB git log -p output
	longLine := "detail: " + strings.Repeat("x", 72*1024) + "\n"
	docPath := ".trackers/z-nile/issues/c0001/c0001.md"
	donePath := ".trackers/z-nile/issues/done/c0001/c0001.md"
	baseHeader := "---\nid: c0001\ntype: chore\ntitle: Big history\nslug: big-history\nraft:\ndepends_on: []\ntributary: velocity\nrisk: normal\nstatus: %s\n---\n\n# c0001\n\n"

	runFastImport(t, mainDir, env, func(w io.Writer) error {
		mark := 1
		if _, err := fmt.Fprintf(w, "commit refs/heads/main\nmark :%d\ncommitter Spec Fixture <fixture@example.invalid> 1764547200 +0000\ndata 10\nadd c0001\nfrom %s\n",
			mark, parentSHA); err != nil {
			return err
		}
		initBody := fmt.Sprintf(baseHeader, "new-alpha-beta-gamma") + longLine
		if _, err := fmt.Fprintf(w, "M 100644 inline %s\ndata %d\n%s\n\n", docPath, len(initBody), initBody); err != nil {
			return err
		}
		for i := 1; i <= numUpdates; i++ {
			prev := mark
			mark++
			var sb strings.Builder
			sb.Grow(chunkLines * 96)
			sb.WriteString(fmt.Sprintf(baseHeader, "preparing-alpha-beta-gamma"))
			for j := 0; j < chunkLines; j++ {
				fmt.Fprintf(&sb, "- line %03d-%05d payload %s\n", i, j, strings.Repeat("a", 64))
			}
			ts := strconv.FormatInt(1764547200+int64(i*60), 10)
			if err := emitFastCommit(w, mark, ts, fmt.Sprintf("update %d", i), prev, []struct{ path, body string }{{docPath, sb.String()}}, nil); err != nil {
				return err
			}
		}
		prev := mark
		mark++
		doneBody := fmt.Sprintf(baseHeader, "done-alpha-beta-gamma") + longLine
		ts := strconv.FormatInt(1764547200+int64((numUpdates+1)*60), 10)
		return emitFastCommit(w, mark, ts, "done c0001", prev, []struct{ path, body string }{{donePath, doneBody}}, []string{docPath})
	})
	runGit(t, mainDir, env, "reset", "-q", "--hard", "refs/heads/main")
	runGit(t, mainDir, env, "push", "-q", "--force", "origin", "main")

	// Cold run: no .cache/tracker-history.json.
	_ = os.Remove(filepath.Join(mainDir, ".cache", "tracker-history.json"))
	cold := runZN(t, mainDir, env, bin, "board", "-O")
	if cold.code != 0 {
		t.Fatalf("cold zn board -O failed (%d): %s\n%s", cold.code, cold.stdout, cold.stderr)
	}
	coldRaw, coldHist := readHistoryCache(t, mainDir)
	coldData := extractBoardData(t, filepath.Join(mainDir, ".cache", "board.html"))

	// Sanity assertions on parsed history across >70 KiB line and done transition.
	if coldHist.Parsed.Closed["c0001"] == "" {
		t.Fatalf("expected c0001 closed date after done move, got %+v", coldHist.Parsed.Closed)
	}
	if _, ok := coldHist.Parsed.FirstAt["c0001"]; !ok {
		t.Fatalf("expected c0001 firstAt, got %+v", coldHist.Parsed.FirstAt)
	}
	if _, ok := coldHist.Parsed.DoneAt["c0001"]; !ok {
		t.Fatalf("expected c0001 doneAt, got %+v", coldHist.Parsed.DoneAt)
	}
	if len(coldHist.Parsed.Spells["c0001"]) < 2 {
		t.Fatalf("expected >=2 spells for c0001 (new, preparing), got %+v", coldHist.Parsed.Spells["c0001"])
	}

	// Warm run: must reuse tracker-history.json and emit identical board-data.
	warm := runZN(t, mainDir, env, bin, "board", "-O")
	if warm.code != 0 {
		t.Fatalf("warm zn board -O failed (%d): %s\n%s", warm.code, warm.stdout, warm.stderr)
	}
	warmRaw, _ := readHistoryCache(t, mainDir)
	warmData := extractBoardData(t, filepath.Join(mainDir, ".cache", "board.html"))
	if !bytes.Equal(coldRaw, warmRaw) {
		t.Fatalf("tracker-history.json changed between cold and warm runs")
	}
	var coldModel, warmModel map[string]any
	if err := json.Unmarshal([]byte(coldData), &coldModel); err != nil {
		t.Fatalf("parse cold board-data JSON: %v", err)
	}
	if err := json.Unmarshal([]byte(warmData), &warmModel); err != nil {
		t.Fatalf("parse warm board-data JSON: %v", err)
	}
	// Strip wall-clock/live-host fields (asOf, kzone) that legitimately change between two invocations.
	for _, k := range []string{"asOf", "kzone"} {
		delete(coldModel, k)
		delete(warmModel, k)
	}
	coldNorm, _ := json.Marshal(coldModel)
	warmNorm, _ := json.Marshal(warmModel)
	if !bytes.Equal(coldNorm, warmNorm) {
		for k, cv := range coldModel {
			cb, _ := json.Marshal(cv)
			wb, _ := json.Marshal(warmModel[k])
			if !bytes.Equal(cb, wb) {
				t.Logf("diff key %s: cold=%.200s warm=%.200s", k, cb, wb)
			}
		}
		t.Fatalf("board-data JSON changed between cold and warm runs (excluding asOf)")
	}

	// Peak heap gate: buffering the ~61 MB git log + string copy + strings.Split drives gcPeak well over 120 MB;
	// streaming line-by-line keeps gcPeak near the empty-board baseline (<= 35 MB).
	const maxColdGCPeakMB = 35
	t.Logf("AC1 cold: gcPeak=%dMB gcRuns=%d wall=%v | warm: gcPeak=%dMB gcRuns=%d wall=%v",
		cold.gcPeak, cold.gcRuns, cold.wall, warm.gcPeak, warm.gcRuns, warm.wall)
	if cold.gcPeak > maxColdGCPeakMB {
		t.Fatalf("cold zn board -O gcPeak=%dMB exceeds streaming bound %dMB (diff was buffered instead of streamed)", cold.gcPeak, maxColdGCPeakMB)
	}
}

// TestC0868AC2_HistoryAndDoneDaysParity verifies HistoryRead and HistoryDoneDays preserve exact
// lifecycle timestamps, compaction-cut FirstAt exclusion, and >70 KiB markdown line handling.
func TestC0868AC2_HistoryAndDoneDaysParity(t *testing.T) {
	bin := znBin(t)
	mainDir, env := seedBaseRepo(t)
	parentSHA := runGit(t, mainDir, env, "rev-parse", "HEAD")

	longLine := "notes: " + strings.Repeat("z", 72*1024) + "\n"
	doc1Back := ".trackers/z-nile/issues/f0001/f0001.md"
	doc1Act := ".trackers/z-nile/issues/active/f0001/f0001.md"
	doc1Done := ".trackers/z-nile/issues/done/f0001/f0001.md"
	doc2Back := ".trackers/z-nile/issues/f0002/f0002.md"
	doc2Done := ".trackers/z-nile/issues/done/f0002/f0002.md"
	mapPath := ".trackers/compaction.txt"
	tpl := "---\nid: %s\ntype: feature\ntitle: %s\nslug: %s\nraft:\ndepends_on: []\ntributary: velocity\nrisk: normal\nstatus: %s\n---\n\n# %s\n\n%s"

	runFastImport(t, mainDir, env, func(w io.Writer) error {
		if _, err := fmt.Fprintf(w, "commit refs/heads/main\nmark :1\ncommitter Spec Fixture <fixture@example.invalid> 1764583200 +0000\ndata 10\nadd f0001\nfrom %s\n", parentSHA); err != nil {
			return err
		}
		b1 := fmt.Sprintf(tpl, "f0001", "One", "one", "new-a-b-c", "f0001", longLine)
		if _, err := fmt.Fprintf(w, "M 100644 inline %s\ndata %d\n%s\n\n", doc1Back, len(b1), b1); err != nil {
			return err
		}
		b1Act := fmt.Sprintf(tpl, "f0001", "One", "one", "active-d-e-f", "f0001", longLine)
		if err := emitFastCommit(w, 2, "1764669600", "activate f0001", 1, []struct{ path, body string }{{doc1Act, b1Act}}, []string{doc1Back}); err != nil {
			return err
		}
		b1Done := fmt.Sprintf(tpl, "f0001", "One", "one", "done-g-h-i", "f0001", longLine)
		if err := emitFastCommit(w, 3, "1764756000", "done f0001", 2, []struct{ path, body string }{{doc1Done, b1Done}}, []string{doc1Act}); err != nil {
			return err
		}
		b2 := fmt.Sprintf(tpl, "f0002", "Two", "two", "new-a-b-c", "f0002", longLine)
		if err := emitFastCommit(w, 4, "1764842400", "compact f0002", 3, []struct{ path, body string }{
			{mapPath, "f0010 -> f0002\n"},
			{doc2Back, b2},
		}, nil); err != nil {
			return err
		}
		b2Done := fmt.Sprintf(tpl, "f0002", "Two", "two", "done-g-h-i", "f0002", longLine)
		return emitFastCommit(w, 5, "1764928800", "done f0002", 4, []struct{ path, body string }{{doc2Done, b2Done}}, []string{doc2Back})
	})
	runGit(t, mainDir, env, "reset", "-q", "--hard", "refs/heads/main")
	runGit(t, mainDir, env, "push", "-q", "--force", "origin", "main")

	res := runZN(t, mainDir, env, bin, "board", "-O")
	if res.code != 0 {
		t.Fatalf("zn board -O failed (%d): %s\n%s", res.code, res.stdout, res.stderr)
	}
	_, hc := readHistoryCache(t, mainDir)
	if got := hc.Parsed.FirstAt["f0001"]; got != 1764583200 {
		t.Fatalf("FirstAt[f0001] = %v, want 1764583200", got)
	}
	if got := hc.Parsed.ActiveAt["f0001"]; got != 1764669600 {
		t.Fatalf("ActiveAt[f0001] = %v, want 1764669600", got)
	}
	if got := hc.Parsed.DoneAt["f0001"]; got != 1764756000 {
		t.Fatalf("DoneAt[f0001] = %v, want 1764756000", got)
	}
	if _, ok := hc.Parsed.FirstAt["f0002"]; ok {
		t.Fatalf("FirstAt[f0002] should be absent after compaction cut, got %v", hc.Parsed.FirstAt["f0002"])
	}
	if got := hc.Parsed.DoneAt["f0002"]; got != 1764928800 {
		t.Fatalf("DoneAt[f0002] = %v, want 1764928800", got)
	}

	mres := runZN(t, mainDir, env, bin, "metrics")
	if mres.code != 0 {
		t.Fatalf("zn metrics failed (%d): %s\n%s", mres.code, mres.stdout, mres.stderr)
	}
	ddRaw, err := os.ReadFile(filepath.Join(mainDir, ".cache", "tracker-doneday.json"))
	if err != nil {
		t.Fatalf("read tracker-doneday.json: %v", err)
	}
	var dd struct {
		Days map[string]string `json:"days"`
	}
	if err := json.Unmarshal(ddRaw, &dd); err != nil {
		t.Fatalf("parse tracker-doneday.json: %v", err)
	}
	if dd.Days["f0001"] != "2025-12-03" {
		t.Fatalf("DoneDay[f0001] = %q, want 2025-12-03", dd.Days["f0001"])
	}
	if dd.Days["f0002"] != "2025-12-05" {
		t.Fatalf("DoneDay[f0002] = %q, want 2025-12-05", dd.Days["f0002"])
	}
}
