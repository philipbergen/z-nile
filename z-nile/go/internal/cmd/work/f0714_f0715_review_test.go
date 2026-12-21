package work

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
)

func TestEvalClusterCandidateSkipsClaimedCluster(t *testing.T) {
	t.Parallel()
	in := Input{
		Issues: []IssueFact{
			{
				ID:          "f0010",
				Root:        ".trackers/z-nile",
				Project:     "z-nile",
				Type:        "feature",
				Status:      "prepared",
				DesignReady: true,
				Cohort:      "pair-a",
				ReadyWhy:    "",
			},
			{
				ID:          "f0011",
				Root:        ".trackers/z-nile",
				Project:     "z-nile",
				Type:        "feature",
				Status:      "prepared",
				DesignReady: true,
				Cohort:      "pair-a",
				ReadyWhy:    "",
			},
			{
				ID:          "c0020",
				Root:        ".trackers/z-nile",
				Project:     "z-nile",
				Type:        "chore",
				Status:      "prepared",
				DesignReady: true,
				ReadyWhy:    "",
			},
		},
		Claims: map[string]string{
			"f0010": "other-worker",
		},
	}
	d := Decide(in)
	if d.Ticket != "c0020" || d.Action != "ready" {
		t.Fatalf("expected claimed cluster [f0010, f0011] to be skipped in favor of standalone c0020 ready, got %+v", d)
	}
}

func TestWorkCollectActiveApprovalModesAndInvalidMode(t *testing.T) {
	t.Parallel()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	origin := filepath.Join(base, "origin.git")
	root := filepath.Join(base, "main")
	env := gittest.Env(t, "ZN_LIVE=off", "PICKMAN_WATCH_NET=off", "PICKMAN_FENCE_SPECS=1")
	runGit := func(dir string, args ...string) string {
		t.Helper()
		out, errOut, code, gerr := cli.GitRun(context.Background(), dir, env, args...)
		if gerr != nil || code != 0 {
			t.Fatalf("git %v failed (%d, %v):\n%s\n%s", args, code, gerr, out, errOut)
		}
		return strings.TrimSpace(out)
	}
	write := func(rel, content string) {
		t.Helper()
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	runGit(base, "init", "-q", "--bare", "-b", "main", origin)
	runGit(base, "init", "-q", "-b", "main", root)
	runGit(root, "config", "user.name", gittest.Name)
	runGit(root, "config", "user.email", gittest.Email)
	runGit(root, "remote", "add", "origin", origin)

	write("z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	write("z-nile/settings.toml", "[tracker]\nmode = \"in-repo\"\n\n[gate]\npre_code_approval = \"off\"\n")
	write(".trackers/z-nile/tributaries.toml", "[[tributary]]\nname = \"velocity\"\npurpose = \"Speed.\"\n")
	write(".trackers/z-nile/rafts/active/R0010/R0010.md",
		"---\nid: R0010\ntype: feature\ntitle: Post code\nslug: post-code\nsingle: false\nissues: [f0010, f0011]\ntributary: velocity\ndesign: ready\ncreated: 2026-12-19\nstatus: active-a-b-c\n---\n\n# R0010\n")
	write(".trackers/z-nile/issues/active/f0010/f0010.md",
		"---\nid: f0010\ntype: feature\ntitle: One\nslug: one\nraft: R0010\ndepends_on: []\ntributary: velocity\nrisk: normal\napproval: post-code\nidea: challenged\nemergent: false\ndesign: ready\ncreated: 2026-12-19\nstatus: active-a-b-c\n---\n\n# f0010\n\n## Problem\nOne.\n\n## Solution\nOne.\n\n## Design\nOne.\n")
	write(".trackers/z-nile/issues/active/f0011/f0011.md",
		"---\nid: f0011\ntype: feature\ntitle: Two\nslug: two\nraft: R0010\ndepends_on: [f0010]\ntributary: velocity\nrisk: normal\napproval: auto\nidea: challenged\nemergent: false\ndesign: ready\ncreated: 2026-12-19\nstatus: active-a-b-c\n---\n\n# f0011\n\n## Problem\nTwo.\n\n## Solution\nTwo.\n\n## Design\nTwo.\n")
	write(".trackers/z-nile/rafts/active/R0011/R0011.md",
		"---\nid: R0011\ntype: feature\ntitle: Bad mode\nslug: bad-mode\nsingle: true\nissues: [f0020]\ntributary: velocity\ndesign: ready\ncreated: 2026-12-19\nstatus: active-x-y-z\n---\n\n# R0011\n")
	write(".trackers/z-nile/issues/active/f0020/f0020.md",
		"---\nid: f0020\ntype: feature\ntitle: Bad\nslug: bad\nraft: R0011\ndepends_on: []\ntributary: velocity\nrisk: normal\napproval: auto\nidea: challenged\nemergent: false\ndesign: ready\ncreated: 2026-12-19\nstatus: active-x-y-z\n---\n\n# f0020\n\n## Problem\nBad.\n\n## Solution\nBad.\n\n## Design\nBad.\n")
	runGit(root, "add", "-A")
	runGit(root, "commit", "-qm", "seed")
	runGit(root, "push", "-qu", "origin", "main")

	// Built layer with invalid branch approval mode on f0020.
	runGit(root, "checkout", "-qb", "R0011/1/f0020")
	write(".trackers/z-nile/issues/active/f0020/f0020.md",
		"---\nid: f0020\ntype: feature\ntitle: Bad\nslug: bad\nraft: R0011\ndepends_on: []\ntributary: velocity\nrisk: normal\napproval: bogus\nidea: challenged\nemergent: false\ndesign: ready\ncreated: 2026-12-19\nstatus: active-x-y-z\n---\n\n# f0020\n\n## Problem\nBad.\n\n## Solution\nBad.\n\n## Design\nBad.\n")
	runGit(root, "add", "-A")
	runGit(root, "commit", "-qm", "f0020: Bad")
	runGit(root, "push", "-qu", "origin", "R0011/1/f0020")
	runGit(root, "checkout", "-q", "main")

	// Active layer for R0010 collapsed post-code mode: f0011 (auto) pauses pre-code? No, post-code allows coding with 0 approvals!
	runGit(root, "checkout", "-qb", "R0010/1/f0010")
	write("src1.txt", "code1\n")
	runGit(root, "add", "-A")
	runGit(root, "commit", "-qm", "f0010: One")
	runGit(root, "push", "-qu", "origin", "R0010/1/f0010")
	runGit(root, "checkout", "-qb", "R0010/2/f0011")
	write("src2.txt", "code2\n")
	runGit(root, "add", "-A")
	runGit(root, "commit", "-qm", "f0011: Two")
	write(".trackers/z-nile/rafts/active/R0010/final-review-001.md", "# Review 001: R0010 (final mode)\n\nVerdict: approve\n")
	runGit(root, "add", "-A")
	runGit(root, "commit", "-qm", "R0010: final-review-001")
	runGit(root, "push", "-qu", "origin", "R0010/2/f0011")
	runGit(root, "checkout", "-q", "main")

	in, err := Collect(context.Background(), guardutil.Env{RepoRoot: root, Environ: env}, "")
	if err != nil {
		t.Fatalf("Collect failed: %v", err)
	}
	var r10, r11 *RaftFact
	for i := range in.Rafts {
		switch in.Rafts[i].ID {
		case "R0010":
			r10 = &in.Rafts[i]
		case "R0011":
			r11 = &in.Rafts[i]
		}
	}
	if r10 == nil {
		t.Fatalf("R0010 missing from collected rafts")
	}
	if len(r10.Unapproved) != 2 {
		t.Fatalf("expected collapsed post-code R0010 to pause both f0010 and f0011 pre-land, got %v", r10.Unapproved)
	}
	if r11 == nil {
		t.Fatalf("R0011 missing from collected rafts")
	}
	if !strings.Contains(strings.Join(r11.Unapproved, "; "), "approval is bogus") {
		t.Fatalf("expected branch-introduced approval: bogus on f0020 to fail closed in Unapproved, got %v", r11.Unapproved)
	}
}
