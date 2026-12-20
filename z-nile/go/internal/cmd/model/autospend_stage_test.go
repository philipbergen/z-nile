package model

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/spendutil"
	"znile/internal/plumbing"
	"znile/internal/statebus"
)

const stageItem = ".trackers/demo/issues/c0010"

// stagedMain is a main checkout with an origin whose c0010 is in the backlog, with a prep stage open for it
// (f0618): the folder the stage's files lie in, and the environment the commands run with.
func stagedMain(t *testing.T) (mainDir, stageDir string, env []string) {
	t.Helper()
	base := t.TempDir()
	bare := filepath.Join(base, "origin.git")
	mainDir = filepath.Join(base, "main")
	env = []string{
		"PATH=" + testCleanPathForModel(),
		"HOME=" + filepath.Join(base, "home"),
		"XDG_CONFIG_HOME=" + filepath.Join(base, "xdg"),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_AUTHOR_NAME=Test User",
		"GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=Test User",
		"GIT_COMMITTER_EMAIL=test@example.invalid",
		"ZN_LIVE=off",
	}
	runModelGit(t, base, env, "init", "--bare", "-b", "main", bare)
	runModelGit(t, base, env, "clone", bare, mainDir)
	runModelGit(t, mainDir, env, "checkout", "-b", "main")
	writeModelFile(t, filepath.Join(mainDir, ".gitignore"), ".cache/\n")
	writeModelFile(t, filepath.Join(mainDir, "z-nile/projects.toml"), "[[project]]\nname = \"demo\"\nroot = \".trackers/demo\"\n")
	writeModelFile(t, filepath.Join(mainDir, ".models.toml"), "[clis.claude]\nheavy = { model = \"claude-heavy\", effort = \"high\" }\n"+
		"[activities.idea]\nall = \"heavy\"\nmax_tokens = 100000\n[activities.idea-challenge]\nall = \"heavy\"\nmax_tokens = 100000\n"+
		"[activities.design]\nall = \"heavy\"\nmax_tokens = 100000\n[activities.design-review]\nall = \"heavy\"\nmax_tokens = 100000\n"+
		"[activities.raft]\nall = \"heavy\"\nmax_tokens = 100000\n[activities.raft-review]\nall = \"heavy\"\nmax_tokens = 100000\n"+
		"[activities.code]\nall = \"heavy\"\nmax_tokens = 100000\n[activities.final-review]\nall = \"heavy\"\nmax_tokens = 100000\n"+
		"[activities.approve]\nall = \"heavy\"\nmax_tokens = 100000\n")
	writeModelFile(t, filepath.Join(mainDir, stageItem, "c0010.md"), "---\nid: c0010\ntype: chore\ntitle: Demo\nslug: demo\nraft:\ndepends_on: []\ndesign: draft\ncreated: 2026-01-02\nrisk: normal\nstatus: preparing-amber-otter-lynx\n---\n\n# c0010\n")
	writeModelFile(t, filepath.Join(mainDir, stageItem, "check.sh"), "#!/usr/bin/env bash\necho old\nfinish\n")
	runModelGit(t, mainDir, env, "add", ".")
	runModelGit(t, mainDir, env, "commit", "-m", "init")
	runModelGit(t, mainDir, env, "push", "-u", "origin", "main")
	_, stageDir, err := plumbing.OpenStage(context.Background(), mainDir, env, plumbing.KindPrep, "c0010")
	if err != nil {
		t.Fatalf("open the stage: %v", err)
	}
	return mainDir, stageDir, env
}

// stagedDesign writes what a design leaves in the stage: check.sh +2/-1, a 5-line spec, a 2-line experiment and a
// first review, 9 lines added and 1 removed in all.
func stagedDesign(t *testing.T, stageDir string) {
	t.Helper()
	writeModelFile(t, filepath.Join(stageDir, stageItem, "check.sh"), "#!/usr/bin/env bash\necho new1\necho new2\nfinish\n")
	writeModelFile(t, filepath.Join(stageDir, stageItem, "acceptance/a.spec.luau"), "l1\nl2\nl3\nl4\nl5\n")
	writeModelFile(t, filepath.Join(stageDir, stageItem, "experiments/e1.txt"), "e1\ne2")
	writeModelFile(t, filepath.Join(stageDir, stageItem, "design-review-001.md"), "# review\n")
}

// ledgerOf is every spend row the bus holds for id, as text.
func ledgerOf(t *testing.T, dir string, env []string, id string) string {
	t.Helper()
	blobs, err := (&statebus.Bus{RepoRoot: dir, Remote: "origin", Env: env}).ReadSpendForItem(context.Background(), id)
	if err != nil {
		t.Fatalf("read the spend bus: %v", err)
	}
	var all strings.Builder
	for _, v := range blobs {
		all.WriteString(v)
	}
	return all.String()
}

// A design run from the main checkout (f0618) records its rows from the item's stage: the prep row counts the stage's
// own check.sh, acceptance/ and experiments/ lines, and a review in the stage gets its design-review row.
func TestAutospendStagedPrep(t *testing.T) {
	t.Parallel()
	for _, dispatched := range []bool{false, true} {
		mainDir, stageDir, env := stagedMain(t)
		stagedDesign(t, stageDir)
		runEnv := env
		if dispatched {
			runEnv = append(append([]string{}, env...), "ZN_DISPATCH=1", plumbing.StageDirEnv+"="+stageDir)
		}
		var errBuf bytes.Buffer
		AutospendRow(context.Background(), guardutil.Env{RepoRoot: mainDir, Environ: runEnv, Stderr: &errBuf, SkipBeat: true}, "c0010", "prep", "")
		if strings.Contains(errBuf.String(), "not recorded") {
			t.Fatalf("dispatched=%v: %s", dispatched, errBuf.String())
		}
		ledger := ledgerOf(t, mainDir, env, "c0010")
		if !strings.Contains(ledger, "\t9\t1\tprep\t") {
			t.Errorf("dispatched=%v: no prep row of 9/1 lines from the stage:\n%s", dispatched, ledger)
		}
		if dispatched != strings.Contains(ledger, "prep lines; measure in dispatch row") {
			t.Errorf("dispatched=%v: the prep row's subject:\n%s", dispatched, ledger)
		}
		if !dispatched && !strings.Contains(ledger, "design-review-001") {
			t.Errorf("the stage's review got no design-review row:\n%s", ledger)
		}
		if out := runModelGit(t, mainDir, env, "status", "--porcelain"); out != "" {
			t.Errorf("dispatched=%v: the main checkout changed:\n%s", dispatched, out)
		}
	}
}

// The main checkout still records nothing for an item with no stage: its files there are main's, not the work's.
func TestAutospendMainWithoutStage(t *testing.T) {
	t.Parallel()
	mainDir, _, env := stagedMain(t)
	if err := plumbing.DropStage(context.Background(), mainDir, env, "c0010"); err != nil {
		t.Fatal(err)
	}
	var errBuf bytes.Buffer
	AutospendRow(context.Background(), guardutil.Env{RepoRoot: mainDir, Environ: env, Stderr: &errBuf, SkipBeat: true}, "c0010", "prep", "")
	if !strings.Contains(errBuf.String(), "spend: not recorded (main checkout: run it in the item's worktree)") {
		t.Errorf("it said %q", errBuf.String())
	}
	if ledger := ledgerOf(t, mainDir, env, "c0010"); ledger != "" {
		t.Errorf("a row was written:\n%s", ledger)
	}
}

// A claim or a capture in the main checkout (status preparing, new issue, land --capture) starts the item's span there,
// so the capture or prep row that ends it is measured from it.
func TestAutospendMarkInMain(t *testing.T) {
	t.Parallel()
	mainDir, _, env := stagedMain(t)
	var errBuf bytes.Buffer
	AutospendMark(context.Background(), guardutil.Env{RepoRoot: mainDir, Environ: env, Stderr: &errBuf, SkipBeat: true}, "c0010")
	raw, err := os.ReadFile(spendutil.BufferFile(mainDir))
	if err != nil {
		t.Fatalf("no measure buffer in the main checkout: %v (%s)", err, errBuf.String())
	}
	if mark := autospendLastMark(spendutil.ParseBuffer(string(raw)), "c0010"); mark == nil {
		t.Errorf("no mark for c0010 in %q", raw)
	}
	if out := runModelGit(t, mainDir, env, "status", "--porcelain"); out != "" {
		t.Errorf("the main checkout changed:\n%s", out)
	}
}

// `zn model design-review --for <id>` in the main checkout reads the round from the stage, where the reviews are, and
// records the answer's design-refute row.
func TestModelDesignReviewStaged(t *testing.T) {
	t.Parallel()
	mainDir, stageDir, env := stagedMain(t)
	stagedDesign(t, stageDir)
	var out, errBuf bytes.Buffer
	code := Run(context.Background(), []string{"design-review"}, map[string][]string{"--for": {"c0010"}, "--cli": {"claude"}},
		query.Options{Dir: mainDir, Env: env, Stdout: &out, Stderr: &errBuf})
	if code != 0 || strings.Contains(errBuf.String(), "not recorded") {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}
	if ledger := ledgerOf(t, mainDir, env, "c0010"); !strings.Contains(ledger, "design-refute-001") {
		t.Errorf("no design-refute row:\n%s", ledger)
	}
}
