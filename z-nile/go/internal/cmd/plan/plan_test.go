package plan

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
	"znile/internal/publish"
)

func runCmd(t *testing.T, dir string, env []string, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), guardutil.Env{
		RepoRoot: dir,
		Environ:  env,
		Stdout:   &stdout,
		Stderr:   &stderr,
	}, args)
	return code, stdout.String(), stderr.String()
}

func makeFixture(t *testing.T, files map[string]string) *gittest.Checkouts {
	t.Helper()
	base := map[string]string{
		"z-nile/projects.toml":                          "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n",
		"z-nile/lib/fence.sh":                           "pickman_guarded() { echo unguarded; }\n",
		".trackers/z-nile/tributaries.toml":             "[[tributary]]\nname = \"alpha\"\npurpose = \"Alpha.\"\n\n[[tributary]]\nname = \"beta\"\npurpose = \"Beta.\"\n",
		".trackers/z-nile/issues/f0010/f0010.md":        "---\nid: f0010\ntype: feature\nstatus: prepared-a-b-c\n---\n",
		".trackers/z-nile/issues/f0020/f0020.md":        "---\nid: f0020\ntype: feature\nstatus: prepared-a-b-c\n---\n",
		".trackers/z-nile/issues/f0030/f0030.md":        "---\nid: f0030\ntype: feature\nstatus: closed-a-b-c\nwont_do: dup\n---\n",
		".trackers/z-nile/issues/done/f0040/f0040.md":   "---\nid: f0040\ntype: feature\nstatus: done-a-b-c\n---\n",
		".trackers/z-nile/rafts/retired/R0050/R0050.md": "---\nid: R0050\ntype: feature\nretired: R0060\n---\n",
	}
	for k, v := range files {
		base[k] = v
	}
	return gittest.NewCheckouts(t, base)
}

func TestPlanLocalAndPublishModes(t *testing.T) {
	t.Parallel()
	c := makeFixture(t, nil)

	// --local refused in main checkout with origin when publishing is enabled.
	code, _, errOut := runCmd(t, c.Main, c.Env, "set", "alpha", "f0010", "--local")
	if code == 0 || !strings.Contains(errOut, "--local") {
		t.Fatalf("expected --local refusal in main checkout, got exit %d stderr=%q", code, errOut)
	}
	// --local allowed in a linked worktree.
	code, _, errOut = runCmd(t, c.Work, c.Env, "set", "alpha", "f0010", "--local")
	if code != 0 {
		t.Fatalf("expected --local allowed in linked worktree, got exit %d stderr=%q", code, errOut)
	}

	// PICKMAN_PUBLISH=0 writes locally without advancing origin/main.
	beforeSHA := c.Git(c.Origin, "rev-parse", "main")
	offlineEnv := append(slices.Clone(c.Env), "PICKMAN_PUBLISH=0")
	code, _, errOut = runCmd(t, c.Work, offlineEnv, "set", "alpha", "f0010", "f0020")
	if code != 0 {
		t.Fatalf("offline set failed: exit %d stderr=%q", code, errOut)
	}
	afterSHA := c.Git(c.Origin, "rev-parse", "main")
	if beforeSHA != afterSHA {
		t.Fatalf("PICKMAN_PUBLISH=0 published to origin/main (%s -> %s)", beforeSHA, afterSHA)
	}

	// Show plain and JSON.
	code, out, errOut := runCmd(t, c.Work, offlineEnv, "show", "alpha")
	if code != 0 || strings.TrimSpace(out) != "f0010\nf0020" {
		t.Fatalf("show alpha: exit %d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runCmd(t, c.Work, offlineEnv, "show", "alpha", "--json")
	if code != 0 {
		t.Fatalf("show alpha --json: exit %d err=%q", code, errOut)
	}
	var payload struct {
		Order []string `json:"order"`
	}
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		t.Fatalf("unmarshal json: %v", err)
	}
	if !slices.Equal(payload.Order, []string{"f0010", "f0020"}) {
		t.Fatalf("json order = %v", payload.Order)
	}

	// Remove allows removing a stale ID even when another stale ID remains.
	c.Write(c.Work, map[string]string{".trackers/z-nile/plans/alpha.toml": "order = [\"f0998\", \"f0999\", \"f0010\"]\n"})
	code, _, errOut = runCmd(t, c.Work, offlineEnv, "remove", "alpha", "f0998")
	if code != 0 {
		t.Fatalf("remove stale id failed: exit %d stderr=%q", code, errOut)
	}

	// Retired raft ID is treated as absent by check.
	c.Write(c.Work, map[string]string{".trackers/z-nile/plans/alpha.toml": "order = [\"R0050\"]\n"})
	code, _, errOut = runCmd(t, c.Work, offlineEnv, "check", "alpha")
	if code == 0 || !strings.Contains(errOut, "R0050") {
		t.Fatalf("check retired raft id: exit %d stderr=%q", code, errOut)
	}

	// done/closed IDs pass check.
	c.Write(c.Work, map[string]string{".trackers/z-nile/plans/alpha.toml": "order = [\"f0030\", \"f0040\", \"f0010\"]\n"})
	code, _, errOut = runCmd(t, c.Work, offlineEnv, "check")
	if code != 0 {
		t.Fatalf("check done/closed ids failed: exit %d stderr=%q", code, errOut)
	}
}

func TestPlanProjectAmbiguityRefused(t *testing.T) {
	t.Parallel()
	c := gittest.NewCheckouts(t, map[string]string{
		"z-nile/projects.toml":              "[[project]]\nname = \"a\"\nroot = \".trackers/a\"\n\n[[project]]\nname = \"b\"\nroot = \".trackers/b\"\n",
		".trackers/a/tributaries.toml":      "[[tributary]]\nname = \"shared\"\npurpose = \"A.\"\n",
		".trackers/b/tributaries.toml":      "[[tributary]]\nname = \"shared\"\npurpose = \"B.\"\n",
		".trackers/a/issues/f0010/f0010.md": "---\nid: f0010\nstatus: prepared-a-b-c\n---\n",
	})
	code, _, errOut := runCmd(t, c.Work, append(slices.Clone(c.Env), "PICKMAN_PUBLISH=0"), "show", "shared")
	if code == 0 || !strings.Contains(errOut, "multiple projects") {
		t.Fatalf("expected ambiguity error, got exit %d stderr=%q", code, errOut)
	}
	code, _, errOut = runCmd(t, c.Work, append(slices.Clone(c.Env), "PICKMAN_PUBLISH=0"), "show", "shared", "--project", "a")
	if code != 0 {
		t.Fatalf("--project a failed: exit %d stderr=%q", code, errOut)
	}
}

func TestValidatePlanWithSnapshot(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		".trackers/z-nile/tributaries.toml":             "[[tributary]]\nname = \"alpha\"\npurpose = \"A.\"\n",
		".trackers/z-nile/issues/f0010/f0010.md":        "---\nid: f0010\n---\n",
		".trackers/z-nile/rafts/retired/R0050/R0050.md": "---\nid: R0050\n---\n",
	}
	paths := make([]string, 0, len(files))
	for k := range files {
		paths = append(paths, k)
	}
	snap := publish.Snapshot{
		Roots: []string{".trackers/z-nile"},
		Paths: paths,
		Read:  func(p string) (string, bool, error) { v, ok := files[p]; return v, ok, nil },
	}
	// Existing stale f0999 allowed when removing f0998.
	if err := ValidatePlanWithSnapshot(snap, ".trackers/z-nile", "alpha", "order = [\"f0998\", \"f0999\"]\n", true, "order = [\"f0999\"]\n"); err != nil {
		t.Fatalf("removing stale id rejected: %v", err)
	}
	// Newly added unknown id rejected.
	if err := ValidatePlanWithSnapshot(snap, ".trackers/z-nile", "alpha", "order = []\n", true, "order = [\"f0999\"]\n"); err == nil {
		t.Fatal("newly added unknown id accepted")
	}
	// Retired raft id rejected as new addition.
	if err := ValidatePlanWithSnapshot(snap, ".trackers/z-nile", "alpha", "order = []\n", true, "order = [\"R0050\"]\n"); err == nil {
		t.Fatal("newly added retired raft id accepted")
	}
	// Undefined tributary rejected.
	if err := ValidatePlanWithSnapshot(snap, ".trackers/z-nile", "ghost", "", false, "order = []\n"); err == nil {
		t.Fatal("undefined tributary accepted")
	}
	// Valid addition accepted.
	if err := ValidatePlanWithSnapshot(snap, ".trackers/z-nile", "alpha", "", false, "order = [\"f0010\"]\n"); err != nil {
		t.Fatalf("valid addition rejected: %v", err)
	}
}

func TestPlanShowRejectsUnknownTributaryWithScope(t *testing.T) {
	t.Parallel()
	c := makeFixture(t, nil)

	// --project flag with unknown tributary must fail naming ghost and tributaries.toml.
	code, _, errOut := runCmd(t, c.Work, c.Env, "show", "ghost", "--project", "z-nile")
	if code == 0 || !strings.Contains(errOut, "ghost") || !strings.Contains(errOut, "tributaries.toml") {
		t.Fatalf("show ghost --project z-nile: exit %d stderr=%q, want ghost + tributaries.toml", code, errOut)
	}

	// cwd inside project directory (via ZN_TOP/ZN_CWD, matching cli.HereDir) with unknown tributary must also fail.
	physWork, err := cli.PhysicalDir(c.Work)
	if err != nil {
		t.Fatalf("PhysicalDir: %v", err)
	}
	hereEnv := append(slices.Clone(c.Env), "ZN_TOP="+physWork, "ZN_CWD=z-nile")
	code, _, errOut = runCmd(t, c.Work, hereEnv, "show", "ghost")
	if code == 0 || !strings.Contains(errOut, "ghost") || !strings.Contains(errOut, "tributaries.toml") {
		t.Fatalf("show ghost in z-nile/: exit %d stderr=%q, want ghost + tributaries.toml", code, errOut)
	}
}

func TestPlanGuardedRunDoesNotPublish(t *testing.T) {
	t.Parallel()
	c := makeFixture(t, map[string]string{
		"z-nile/lib/fence.sh": "pickman_guarded() { echo guarded; }\n",
	})
	beforeSHA := c.Git(c.Origin, "rev-parse", "main")
	code, _, errOut := runCmd(t, c.Work, c.Env, "set", "alpha", "f0010")
	if code != 0 {
		t.Fatalf("guarded set failed: exit %d stderr=%q", code, errOut)
	}
	afterSHA := c.Git(c.Origin, "rev-parse", "main")
	if beforeSHA != afterSHA {
		t.Fatalf("guarded run published to origin/main (%s -> %s)", beforeSHA, afterSHA)
	}
}
