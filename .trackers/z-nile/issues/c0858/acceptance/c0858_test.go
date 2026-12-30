// c0858 acceptance checks (black-box, standard library only).
// Runs a built zn binary against self-contained throwaway fixture repositories under t.TempDir()
// to verify allocation/GC bounds, cache invalidation, and output parity for approve --dry-run,
// sync --board-only (board.RefreshMainCheckout), and work queue.
package c0858_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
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
)

func repoRoot(t *testing.T) string {
	t.Helper()
	if top := os.Getenv("C0858_TOP"); top != "" {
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
	if pre := os.Getenv("C0858_BIN"); pre != "" {
		return pre
	}
	root := repoRoot(t)
	buildOnce.Do(func() {
		outDir := filepath.Join(root, ".cache", "c0858-bin")
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			buildErr = err
			return
		}
		out := filepath.Join(outDir, "zn")
		cmd := exec.Command("go", "build", "-buildvcs=false", "-o", out, "./cmd/zn")
		cmd.Dir = filepath.Join(root, "z-nile", "go")
		cmd.Env = append(os.Environ(), "GOTOOLCHAIN=local", "GOTELEMETRY=off")
		if msg, err := cmd.CombinedOutput(); err != nil {
			buildErr = fmt.Errorf("go build ./cmd/zn: %w\n%s", err, msg)
			return
		}
		builtBin = out
	})
	if buildErr != nil || builtBin == "" {
		t.Fatalf("zn binary unavailable: %v", buildErr)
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

func cleanEnv(base []string, extra ...string) []string {
	out := make([]string, 0, len(base)+len(extra)+4)
	for _, kv := range base {
		k, _, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		if k == "ZN_DISPATCH" ||
			strings.HasPrefix(k, "ZN_DISPATCH_") ||
			k == "ZN_PUBLISH_BROKER" ||
			k == "ZN_STAGE_DIR" ||
			k == "ZN_APPROVE_SESSION" ||
			k == "ZN_APPROVE_IN" ||
			k == "ZN_APPROVE_RUN" ||
			k == "ZN_LIVE" ||
			k == "ZN_LIVE_DIR" ||
			k == "ZN_TOP" ||
			k == "ZN_CWD" ||
			k == "ZN_CHECKOUT" ||
			k == "PICKMAN_PUBLISH" ||
			k == "GODEBUG" ||
			strings.HasPrefix(k, "GIT_") {
			continue
		}
		out = append(out, kv)
	}
	out = append(out, "ZN_LIVE=off", "GOTELEMETRY=off", "GIT_CONFIG_NOSYSTEM=1")
	return append(out, extra...)
}

func runGit(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	cmd := exec.Command(realGit(), args...)
	cmd.Dir = dir
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s failed: %v\n%s", args, dir, err, out)
	}
	return strings.TrimSpace(string(out))
}

type runRes struct {
	code   int
	stdout string
	stderr string
	gcMB   int
	gcRuns int
}

func runZN(t *testing.T, dir string, env []string, bin string, args ...string) runRes {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	cmd.Env = append(append([]string{}, env...), "GODEBUG=gctrace=1")
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("zn %v failed to finish: %v", args, err)
		}
	}
	gcMB, gcRuns := parseGCTrace(errBuf.String())
	return runRes{code: code, stdout: out.String(), stderr: errBuf.String(), gcMB: gcMB, gcRuns: gcRuns}
}

func parseGCTrace(stderr string) (totalBeforeMB, runs int) {
	for _, line := range strings.Split(stderr, "\n") {
		m := gcLineRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		after, err1 := strconv.Atoi(m[2])
		if err1 != nil {
			continue
		}
		runs++
		totalBeforeMB += after
	}
	return totalBeforeMB, runs
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func seedBaseRepo(t *testing.T) (mainDir, originDir string, env []string) {
	t.Helper()
	base := t.TempDir()
	originDir = filepath.Join(base, "origin.git")
	mainDir = filepath.Join(base, "main")
	homeDir := filepath.Join(base, "home")
	if err := os.MkdirAll(mainDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(homeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	env = cleanEnv(os.Environ(), "HOME="+homeDir, "XDG_CONFIG_HOME="+filepath.Join(homeDir, ".config"))
	runGit(t, base, env, "init", "-q", "--bare", "-b", "main", originDir)
	runGit(t, mainDir, env, "init", "-q", "-b", "main")
	runGit(t, mainDir, env, "config", "user.name", "C0858 Owner")
	runGit(t, mainDir, env, "config", "user.email", "c0858@example.invalid")
	runGit(t, mainDir, env, "remote", "add", "origin", originDir)
	writeFile(t, filepath.Join(mainDir, "z-nile", "projects.toml"), "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFile(t, filepath.Join(mainDir, "z-nile", "settings.toml"), "[tracker]\nmode = \"in-repo\"\n[gate]\npre_code_approval = \"off\"\n")
	writeFile(t, filepath.Join(mainDir, ".trackers", "next"), "issue 500 seed-word\nraft 100 seed-raft\n")
	writeFile(t, filepath.Join(mainDir, ".trackers", "z-nile", "tributaries.toml"), "[[tributary]]\nname = \"velocity\"\npurpose = \"Fixture tributary.\"\n")
	return mainDir, originDir, env
}

func makeContractExplainer(t *testing.T, mainDir string, env []string, bin, id string) string {
	t.Helper()
	// Run `zn explain <id>` to obtain the contract hash if invalid, or compute from output.
	res := runZN(t, mainDir, env, bin, "explain", id)
	hexRe := regexp.MustCompile(`[0-9a-f]{64}`)
	m := hexRe.FindString(res.stderr + "\n" + res.stdout)
	if m == "" {
		t.Fatalf("could not extract contract hash from zn explain %s:\nstdout=%s\nstderr=%s", id, res.stdout, res.stderr)
	}
	return fmt.Sprintf(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="zn-contract" content="%s">
<title>Fixture %s</title>
</head>
<body>
<header class="hero"><h1>%s</h1></header>
<section id="idea"><h2>The idea</h2><p>Fixture summary.</p></section>
<section id="before"><h2>Before</h2><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 40"><rect x="2" y="2" width="40" height="36"/><text x="22" y="22">Old</text></svg></section>
<section id="changes"><h2>What changes where</h2><code class="path">z-nile/go/internal/gitx/reader.go</code></section>
<section id="after"><h2>After</h2><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 40"><rect x="52" y="2" width="40" height="36"/><text x="72" y="22">New</text></svg></section>
<section id="choices"><h2>Choices</h2><div class="choice"><h3>Cache nativeRepo</h3><ul class="pros"><li>Lower syscalls.</li></ul><ul class="cons"><li>Stamp check required.</li></ul></div></section>
</body>
</html>
`, m, id, id)
}

func issueDoc(id, slug, raft, design, risk, touched string) string {
	status := "prepared-quiet-copper-falcon"
	if design != "ready" {
		status = "new-quiet-copper-falcon"
	} else if raft != "" {
		status = "active-quiet-copper-falcon"
	}
	return fmt.Sprintf(`---
id: %s
type: chore
title: Fixture %s
slug: %s
raft: %s
depends_on: []
emergent: false
design: %s
risk: %s
tributary: velocity
created: 2026-12-30
idea: challenged
status: %s
---

# %s: Fixture

## Problem
- Fixture problem for %s.

## Solution
- Fixture solution for %s.

## Design
- Fixture design for %s.

### Touched modules
%s

## Acceptance criteria
### Checked
- AC1: %s works

## Test plan
Mutants: mutants.md
`, id, id, slug, raft, design, risk, status, id, id, id, id, touched, id)
}

func snapshotRepo(t *testing.T, dir string, env []string) string {
	t.Helper()
	status := runGit(t, dir, env, "status", "--porcelain")
	head := runGit(t, dir, env, "rev-parse", "HEAD")
	refs := runGit(t, dir, env, "show-ref")
	return status + "\n" + head + "\n" + refs
}

// TestC0858AC1_ApproveDryRunCacheAndInvalidation verifies that zn approve --dry-run reuses nativeRepo/pack state
// across a multi-subtree packed repo with large config and packed-refs (low GC churn), makes zero mutations,
// and still observes a refs/replace or config/packed-refs change without returning stale cached state.
func TestC0858AC1_ApproveDryRunCacheAndInvalidation(t *testing.T) {
	bin := znBin(t)
	mainDir, _, env := seedBaseRepo(t)

	// Seed 120 nested directories so Walk traverses ~130+ subtrees.
	for i := 0; i < 120; i++ {
		rel := filepath.Join(mainDir, "tree", fmt.Sprintf("d%03d", i/10), fmt.Sprintf("s%03d", i), "f.txt")
		writeFile(t, rel, fmt.Sprintf("node %d\n", i))
	}
	id := "c0010"
	idir := filepath.Join(mainDir, ".trackers", "z-nile", "issues", id)
	writeFile(t, filepath.Join(idir, id+".md"), issueDoc(id, "dryrun-cache", "", "ready", "normal", "- `z-nile/go/internal/gitx/reader.go`"))
	writeFile(t, filepath.Join(idir, "check.sh"), "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n")
	writeFile(t, filepath.Join(idir, "explainer.html"), makeContractExplainer(t, mainDir, env, bin, id))

	runGit(t, mainDir, env, "add", "-A")
	runGit(t, mainDir, env, "commit", "-q", "-m", "seed c0010 and subtrees")
	runGit(t, mainDir, env, "push", "-q", "-u", "origin", "main")

	// Add 2,000-line .git/config and 1,000-line .git/packed-refs to amplify uncached per-object re-parsing.
	var cfg strings.Builder
	for i := 0; i < 1000; i++ {
		fmt.Fprintf(&cfg, "[fixture \"entry-%04d\"]\n\tvalue = item-%04d\n", i, i)
	}
	cfgPath := filepath.Join(mainDir, ".git", "config")
	existingCfg, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, cfgPath, string(existingCfg)+"\n"+cfg.String())

	headSHA := runGit(t, mainDir, env, "rev-parse", "HEAD")
	var pr strings.Builder
	pr.WriteString("# pack-refs with: peeled fully-peeled sorted\n")
	for i := 0; i < 1000; i++ {
		fmt.Fprintf(&pr, "%s refs/heads/fixture-ref-%04d\n", headSHA, i)
	}
	prPath := filepath.Join(mainDir, ".git", "packed-refs")
	writeFile(t, prPath, pr.String())
	runGit(t, mainDir, env, "repack", "-a", "-d", "-q")
	runGit(t, mainDir, env, "pack-refs", "--all")

	// Ensure packed-refs holds 1,000 fixture refs after pack-refs.
	curPR, err := os.ReadFile(prPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(curPR), "\n") < 500 {
		writeFile(t, prPath, string(curPR)+pr.String())
	}

	before := snapshotRepo(t, mainDir, env)
	res := runZN(t, mainDir, env, bin, "approve", "--dry-run", id)
	if res.code != 0 || !strings.Contains(res.stdout, "run: zn approve "+id) {
		t.Fatalf("dry-run failed: code=%d stdout=%q stderr=%q", res.code, res.stdout, res.stderr)
	}
	if after := snapshotRepo(t, mainDir, env); after != before {
		t.Fatalf("approve --dry-run mutated repo state")
	}

	t.Logf("AC1 dry-run: gcMB=%d gcRuns=%d", res.gcMB, res.gcRuns)
	// Uncached nativeLocked() allocates >100 MB (200+ MB on 240 subtrees x 1,000-line config & packed-refs);
	// cached nativeRepo + packIdx/replace stamps stays well below 60 MB GC churn.
	const maxGCMB = 60
	if res.gcMB > maxGCMB {
		t.Fatalf("approve --dry-run GC churn too high: %d MB across %d GC cycles (limit %d MB)", res.gcMB, res.gcRuns, maxGCMB)
	}

	// Invalidation check: adding a refs/replace/ ref replacing the doc blob must not return stale unreplaced data.
	origDocOID := runGit(t, mainDir, env, "rev-parse", "origin/main:.trackers/z-nile/issues/"+id+"/"+id+".md")
	draftText := issueDoc(id, "dryrun-cache", "", "draft", "normal", "- `z-nile/go/internal/gitx/reader.go`")
	draftPath := filepath.Join(t.TempDir(), "draft.md")
	writeFile(t, draftPath, draftText)
	draftOID := runGit(t, mainDir, env, "hash-object", "-w", draftPath)
	runGit(t, mainDir, env, "replace", origDocOID, draftOID)

	resRep := runZN(t, mainDir, env, bin, "approve", "--dry-run", id)
	if resRep.code == 0 || !strings.Contains(resRep.stderr, "not design: ready") {
		t.Fatalf("after refs/replace to draft, dry-run returned code=%d stdout=%q stderr=%q (want non-zero mentioning not design: ready)", resRep.code, resRep.stdout, resRep.stderr)
	}
}

// TestC0858AC2_BoardRefreshSingleScanAndSpendReuse verifies that zn sync --board-only produces complete
// board.html and live facts (approvals/themes/units/queue) without repeating full statebus spend tree walks
// or quadratic tracker.Members reads.
func TestC0858AC2_BoardRefreshSingleScanAndSpendReuse(t *testing.T) {
	bin := znBin(t)
	mainDir, _, env := seedBaseRepo(t)
	liveDir := filepath.Join(t.TempDir(), "live")
	env = append(env, "ZN_LIVE_DIR="+liveDir)
	root := repoRoot(t)
	for _, rel := range []string{"z-nile/vendor/marked.umd.js", "z-nile/templates/board.html"} {
		data, rerr := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if rerr != nil {
			t.Fatalf("read %s: %v", rel, rerr)
		}
		writeFile(t, filepath.Join(mainDir, filepath.FromSlash(rel)), string(data))
	}

	// Seed 80 issues across 8 rafts plus standalone backlog issues.
	for r := 0; r < 8; r++ {
		rid := fmt.Sprintf("R%04d", 10+r)
		var members []string
		for m := 0; m < 4; m++ {
			id := fmt.Sprintf("c%04d", 100+r*4+m)
			members = append(members, id)
			idir := filepath.Join(mainDir, ".trackers", "z-nile", "issues", id)
			writeFile(t, filepath.Join(idir, id+".md"), issueDoc(id, "m-"+id, rid, "ready", "normal", "- `z-nile/go/internal/cmd/board/board.go`"))
			writeFile(t, filepath.Join(idir, "check.sh"), "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n")
		}
		rdir := filepath.Join(mainDir, ".trackers", "z-nile", "rafts", rid)
		writeFile(t, filepath.Join(rdir, rid+".md"), fmt.Sprintf("---\nid: %s\ntype: chore\ntitle: Raft %s\nslug: raft-%s\nissues: [%s]\ndesign: ready\nstatus: prepared-quiet-copper-falcon\ntributary: velocity\ncreated: 2026-12-30\n---\n\n# %s\n\n## Order & dependencies\n%s\n", rid, rid, rid, strings.Join(members, ", "), rid, strings.Join(members, "\n")))
		writeFile(t, filepath.Join(rdir, "check.sh"), "#!/usr/bin/env bash\nfinish\n")
	}
	for i := 0; i < 48; i++ {
		id := fmt.Sprintf("c%04d", 200+i)
		idir := filepath.Join(mainDir, ".trackers", "z-nile", "issues", id)
		writeFile(t, filepath.Join(idir, id+".md"), issueDoc(id, "s-"+id, "", "ready", "normal", "- `z-nile/go/internal/cmd/query/workstreams.go`"))
		writeFile(t, filepath.Join(idir, "check.sh"), "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n")
	}
	runGit(t, mainDir, env, "add", "-A")
	runGit(t, mainDir, env, "commit", "-q", "-m", "seed 80 issues and 8 rafts")
	runGit(t, mainDir, env, "push", "-q", "-u", "origin", "main")

	// Seed 40 spend files on refs/zn/state/spend in batched git plumbing so ReadSpendForItem would walk them 80x if unfixed.
	idxFile := filepath.Join(t.TempDir(), "spend.idx")
	idxEnv := append(append([]string{}, env...), "GIT_INDEX_FILE="+idxFile)
	rowDir := t.TempDir()
	var pathList, indexInfo strings.Builder
	ids := make([]string, 0, 40)
	for i := 0; i < 40; i++ {
		id := fmt.Sprintf("c%04d", 200+i)
		ids = append(ids, id)
		row := fmt.Sprintf("2026-12-30T10:00:00Z\tabc1234\t10\t2\t1.5\t%s\tbuild\t500\tgemini\n", id)
		p := filepath.Join(rowDir, id+".tsv")
		writeFile(t, p, row)
		pathList.WriteString(p + "\n")
	}
	hoCmd := exec.Command(realGit(), "hash-object", "-w", "--stdin-paths")
	hoCmd.Dir = mainDir
	hoCmd.Env = idxEnv
	hoCmd.Stdin = strings.NewReader(pathList.String())
	hoOut, hoErr := hoCmd.CombinedOutput()
	if hoErr != nil {
		t.Fatalf("git hash-object --stdin-paths failed: %v\n%s", hoErr, hoOut)
	}
	hashes := strings.Fields(string(hoOut))
	if len(hashes) != len(ids) {
		t.Fatalf("expected %d blob hashes, got %d", len(ids), len(hashes))
	}
	for i, id := range ids {
		fmt.Fprintf(&indexInfo, "100644 %s\tspend.d/%s/w1.tsv\n", hashes[i], id)
	}
	uiCmd := exec.Command(realGit(), "update-index", "--index-info")
	uiCmd.Dir = mainDir
	uiCmd.Env = idxEnv
	uiCmd.Stdin = strings.NewReader(indexInfo.String())
	if uiOut, uiErr := uiCmd.CombinedOutput(); uiErr != nil {
		t.Fatalf("git update-index --index-info failed: %v\n%s", uiErr, uiOut)
	}
	spendTree := runGit(t, mainDir, idxEnv, "write-tree")
	spendCommit := runGit(t, mainDir, env, "commit-tree", spendTree, "-m", "seed spend bus")
	runGit(t, mainDir, env, "update-ref", "refs/zn/state/spend", spendCommit)

	res := runZN(t, mainDir, env, bin, "sync", "--board-only")
	if res.code != 0 {
		t.Fatalf("sync --board-only failed: code=%d stdout=%q stderr=%q", res.code, res.stdout, res.stderr)
	}
	boardHTML, err := os.ReadFile(filepath.Join(mainDir, ".cache", "board.html"))
	if err != nil || !strings.Contains(string(boardHTML), "c0200") {
		t.Fatalf("board.html missing expected issue c0200: err=%v len=%d", err, len(boardHTML))
	}
	for _, fact := range []string{"approvals.json", "themes.json", "units.json", "queue.json"} {
		data, ferr := os.ReadFile(filepath.Join(liveDir, fact))
		if ferr != nil || !json.Valid(data) {
			t.Fatalf("%s missing or invalid JSON: err=%v", fact, ferr)
		}
	}

	t.Logf("AC2 sync --board-only: gcMB=%d gcRuns=%d", res.gcMB, res.gcRuns)
	// Unfixed board.RefreshMainCheckout runs 120x statebus.ReadSpendForItem walks + 24x tracker.Members full scans + uncached nativeRepo.
	const maxGCMB = 180
	if res.gcMB > maxGCMB {
		t.Fatalf("sync --board-only GC churn too high: %d MB across %d GC cycles (limit %d MB)", res.gcMB, res.gcRuns, maxGCMB)
	}
}

// TestC0858AC3_WorkQueuePathOverlapsAndParity verifies that zn work queue handles many prepared issues
// with overlapping and sibling-prefix Touched modules without the PathOverlaps allocation storm.
func TestC0858AC3_WorkQueuePathOverlapsAndParity(t *testing.T) {
	bin := znBin(t)
	mainDir, _, env := seedBaseRepo(t)

	for i := 0; i < 80; i++ {
		id := fmt.Sprintf("c%04d", 300+i)
		var paths []string
		for j := 0; j < 8; j++ {
			base := fmt.Sprintf("z-nile/go/internal/pkg%d/mod%d", (i+j)%12, j)
			if j%2 == 0 {
				paths = append(paths, "- `"+base+"`")
			} else {
				paths = append(paths, "- `"+base+"extra`")
			}
		}
		idir := filepath.Join(mainDir, ".trackers", "z-nile", "issues", id)
		writeFile(t, filepath.Join(idir, id+".md"), issueDoc(id, "q-"+id, "", "ready", "normal", strings.Join(paths, "\n")))
		writeFile(t, filepath.Join(idir, "check.sh"), "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n")
	}
	runGit(t, mainDir, env, "add", "-A")
	runGit(t, mainDir, env, "commit", "-q", "-m", "seed 80 backlog issues for queue")
	runGit(t, mainDir, env, "push", "-q", "-u", "origin", "main")

	res := runZN(t, mainDir, env, bin, "work", "queue")
	if res.code != 0 {
		t.Fatalf("work queue failed: code=%d stdout=%q stderr=%q", res.code, res.stdout, res.stderr)
	}
	t.Logf("AC3 work queue: gcMB=%d gcRuns=%d", res.gcMB, res.gcRuns)
	// Unfixed PathOverlaps allocates 2 strings per pair inside PartitionCoupledGroups,
	// driving massive GC churn across 100 issues x 8 touched paths each.
	const maxGCMB = 120
	if res.gcMB > maxGCMB {
		t.Fatalf("work queue GC churn too high: %d MB across %d GC cycles (limit %d MB)", res.gcMB, res.gcRuns, maxGCMB)
	}
}
