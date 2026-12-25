package trackerstate

import (
	"bytes"
	"context"
	"os/exec"
	"strings"
	"testing"

	"znile/internal/gittest"
	"znile/internal/projects"
)

func bindFixtureGit(t *testing.T, dir string, env []string) Git {
	t.Helper()
	return func(args ...string) (string, bool) {
		cmd := exec.CommandContext(context.Background(), "git", args...)
		cmd.Dir = dir
		cmd.Env = env
		var out bytes.Buffer
		cmd.Stdout = &out
		if err := cmd.Run(); err != nil {
			return "", false
		}
		return strings.TrimRight(out.String(), "\n"), true
	}
}

type bindFixtureOpts struct {
	raftAccName   string
	memberRoot    string
	memberHome    string
	synthWatchTxt string
	mutate        func(blob func(string) string, tree map[string]string)
}

func makeBindCommitFixture(t *testing.T, opts bindFixtureOpts) (string, Git, func(string) (projects.Registry, bool)) {
	t.Helper()
	if opts.raftAccName == "" {
		opts.raftAccName = "rc1.spec.luau"
	}
	if opts.memberRoot == "" {
		opts.memberRoot = ".trackers/z-nile"
		opts.memberHome = "z-nile"
	}
	dir := t.TempDir()
	env := gittest.Env(t)
	g := bindFixtureGit(t, dir, env)
	if _, ok := g("init", "-q", "-b", "main"); !ok {
		t.Fatal("git init failed")
	}
	blob := func(content string) string {
		cmd := exec.CommandContext(context.Background(), "git", "hash-object", "-w", "--stdin")
		cmd.Dir = dir
		cmd.Env = env
		cmd.Stdin = strings.NewReader(content)
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("hash-object failed: %v", err)
		}
		return strings.TrimSpace(string(out))
	}
	writeTree := func(files map[string]string) string {
		if _, ok := g("read-tree", "--empty"); !ok {
			t.Fatal("read-tree --empty failed")
		}
		for p, b := range files {
			mode := "100644"
			if strings.HasSuffix(p, ".sh") {
				mode = "100755"
			}
			if _, ok := g("update-index", "--add", "--cacheinfo", mode+","+b+","+p); !ok {
				t.Fatalf("update-index %s failed", p)
			}
		}
		out, ok := g("write-tree")
		if !ok {
			t.Fatal("write-tree failed")
		}
		return out
	}
	commitTree := func(tree string, parents []string, msg string) string {
		args := []string{"commit-tree", tree}
		for _, p := range parents {
			args = append(args, "-p", p)
		}
		args = append(args, "-m", msg)
		out, ok := g(args...)
		if !ok {
			t.Fatalf("commit-tree failed: %v", args)
		}
		return out
	}

	const (
		raftActive = ".trackers/z-nile/rafts/active/R0010/"
		raftDone   = ".trackers/z-nile/rafts/done/R0010/"
	)
	issueActive := opts.memberRoot + "/issues/active/c0020/"
	issueDone := opts.memberRoot + "/issues/done/c0020/"
	regText := "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n\n[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n"
	raftDocOld := "---\nid: R0010\ntype: chore\ntitle: Demo\nslug: demo\nissues: [c0020]\ndesign: ready\nstatus: active-a-b-c\n---\n# R0010\n"
	raftDocDone := "---\nid: R0010\ntype: chore\ntitle: Demo\nslug: demo\nissues: [c0020]\ndesign: ready\nstatus: done-x-y-z\n---\n# R0010\n"
	issueDocOld := "---\nid: c0020\ntype: chore\ntitle: One\nslug: one\nraft: R0010\ndesign: ready\nstatus: active-a-b-c\n---\n# c0020\n"
	issueDocDone := "---\nid: c0020\ntype: chore\ntitle: One\nslug: one\nraft: R0010\ndesign: ready\nstatus: done-x-y-z\n---\n# c0020\n"
	raftAcc := "--!strict\n-- raft acceptance\nreturn true\n"
	memberAcc := "--!strict\n-- member acceptance\nreturn true\n"
	checkSh := "#!/usr/bin/env bash\nexit 0\n"

	p1Files := map[string]string{
		"z-nile/projects.toml":                        blob(regText),
		raftActive + "R0010.md":                       blob(raftDocOld),
		raftActive + "check.sh":                       blob(checkSh),
		raftActive + "acceptance/" + opts.raftAccName: blob(raftAcc),
		issueActive + "c0020.md":                      blob(issueDocOld),
		issueActive + "check.sh":                      blob(checkSh),
		issueActive + "acceptance/a.spec.luau":        blob(memberAcc),
		"z-nile/a.txt":                                blob("base\n"),
	}
	p1 := commitTree(writeTree(p1Files), nil, "tracker: ready R0010 c0020")

	l1Files := map[string]string{}
	for k, v := range p1Files {
		l1Files[k] = v
	}
	l1Files["z-nile/a.txt"] = blob("changed\n")
	l1 := commitTree(writeTree(l1Files), []string{p1}, "c0020: One")

	p2Files := map[string]string{}
	for k, v := range l1Files {
		p2Files[k] = v
	}
	p2Files[raftActive+"trace.md"] = blob("# Trace: R0010\n\nCommit: " + l1 + "\n")
	p2Files[raftActive+"final-review-001.md"] = blob("# Review 001\n\nVerdict: approve\n")
	p2 := commitTree(writeTree(p2Files), []string{l1}, "R0010: final review and trace")

	resFiles := map[string]string{
		"z-nile/projects.toml":                                  blob(regText),
		"z-nile/a.txt":                                          blob("changed\n"),
		raftDone + "R0010.md":                                   blob(raftDocDone),
		raftDone + "check.sh":                                   blob(checkSh),
		raftDone + "trace.md":                                   p2Files[raftActive+"trace.md"],
		raftDone + "final-review-001.md":                        p2Files[raftActive+"final-review-001.md"],
		issueDone + "c0020.md":                                  blob(issueDocDone),
		issueDone + "check.sh":                                  blob(checkSh),
		issueDone + "provenance.md":                             blob("# Provenance: c0020\n\n| when | event | actor | detail |\n|---|---|---|---|\n| 2026-12-25 | delivered | human:p | raft=R0010 |\n"),
		"z-nile/tests/acceptance/R0010/" + opts.raftAccName:     blob(raftAcc),
		opts.memberHome + "/tests/acceptance/c0020/a.spec.luau": blob(memberAcc),
	}
	if opts.synthWatchTxt != "" {
		resFiles["z-nile/tests/acceptance/R0010/watch.txt"] = blob(opts.synthWatchTxt)
	}
	if opts.mutate != nil {
		opts.mutate(blob, resFiles)
	}
	bindMsg := "R0010: bind c0020\n\nVerdict: approve\nTrace: .trackers/z-nile/rafts/done/R0010/trace.md\n"
	bindSHA := commitTree(writeTree(resFiles), []string{p1, p2}, bindMsg)

	regAt := func(ref string) (projects.Registry, bool) {
		raw, ok := g("show", ref+":z-nile/projects.toml")
		if !ok {
			return projects.Registry{}, false
		}
		reg, err := projects.Parse(raw)
		if err != nil {
			return projects.Registry{}, false
		}
		return reg, true
	}
	return bindSHA, g, regAt
}

func TestD0775AC3_VetBindCommitRaftAcceptance(t *testing.T) {
	t.Parallel()

	t.Run("valid bind promotes raft and member acceptance identically", func(t *testing.T) {
		t.Parallel()
		sha, g, regAt := makeBindCommitFixture(t, bindFixtureOpts{})
		if ok, why := VetBindCommit(g, sha, regAt); !ok {
			t.Fatalf("expected valid bind commit with raft acceptance to pass, got: %s", why)
		}
	})

	t.Run("valid bind accepts synthesized watch.txt for promoted raft spec.luau", func(t *testing.T) {
		t.Parallel()
		sha, g, regAt := makeBindCommitFixture(t, bindFixtureOpts{synthWatchTxt: "z-nile/a.txt\n"})
		if ok, why := VetBindCommit(g, sha, regAt); !ok {
			t.Fatalf("expected valid bind commit with synthesized raft watch.txt to pass, got: %s", why)
		}
	})

	t.Run("cross-project raft promotes to raft home not member home", func(t *testing.T) {
		t.Parallel()
		sha, g, regAt := makeBindCommitFixture(t, bindFixtureOpts{
			memberRoot: ".trackers/pickman",
			memberHome: "pickman",
		})
		if ok, why := VetBindCommit(g, sha, regAt); !ok {
			t.Fatalf("expected valid cross-project bind commit to pass, got: %s", why)
		}
		badSHA, badG, badRegAt := makeBindCommitFixture(t, bindFixtureOpts{
			memberRoot: ".trackers/pickman",
			memberHome: "pickman",
			mutate: func(_ func(string) string, tree map[string]string) {
				b := tree["z-nile/tests/acceptance/R0010/rc1.spec.luau"]
				delete(tree, "z-nile/tests/acceptance/R0010/rc1.spec.luau")
				tree["pickman/tests/acceptance/R0010/rc1.spec.luau"] = b
			},
		})
		if ok, why := VetBindCommit(badG, badSHA, badRegAt); ok || !strings.Contains(why, "not promoted identically") {
			t.Fatalf("expected cross-project wrong-home raft promotion to fail with 'not promoted identically', got ok=%v why=%q", ok, why)
		}
	})

	cases := []struct {
		name    string
		opts    bindFixtureOpts
		wantSub string
	}{
		{
			name:    "tampered promoted raft acceptance blob",
			wantSub: "not promoted identically",
			opts: bindFixtureOpts{
				mutate: func(_ func(string) string, tree map[string]string) {
					tree["z-nile/tests/acceptance/R0010/rc1.spec.luau"] = tree["z-nile/a.txt"]
				},
			},
		},
		{
			name:    "dropped raft acceptance spec",
			wantSub: "not promoted identically",
			opts: bindFixtureOpts{
				mutate: func(_ func(string) string, tree map[string]string) {
					delete(tree, "z-nile/tests/acceptance/R0010/rc1.spec.luau")
				},
			},
		},
		{
			name:    "raft acceptance duplicated into done alongside promotion",
			wantSub: "not moved to done/",
			opts: bindFixtureOpts{
				mutate: func(_ func(string) string, tree map[string]string) {
					tree[".trackers/z-nile/rafts/done/R0010/acceptance/rc1.spec.luau"] = tree["z-nile/tests/acceptance/R0010/rc1.spec.luau"]
				},
			},
		},
		{
			name:    "extra unmatched file under promoted raft acceptance dir",
			wantSub: "does not match",
			opts: bindFixtureOpts{
				mutate: func(_ func(string) string, tree map[string]string) {
					tree["z-nile/tests/acceptance/R0010/extra.spec.luau"] = tree["z-nile/a.txt"]
				},
			},
		},
		{
			name:    "raft acceptance promoted to wrong project home",
			wantSub: "not promoted identically",
			opts: bindFixtureOpts{
				mutate: func(_ func(string) string, tree map[string]string) {
					b := tree["z-nile/tests/acceptance/R0010/rc1.spec.luau"]
					delete(tree, "z-nile/tests/acceptance/R0010/rc1.spec.luau")
					tree["pickman/tests/acceptance/R0010/rc1.spec.luau"] = b
				},
			},
		},
		{
			name:    "active raft acceptance file left behind",
			wantSub: "active",
			opts: bindFixtureOpts{
				mutate: func(_ func(string) string, tree map[string]string) {
					tree[".trackers/z-nile/rafts/active/R0010/acceptance/rc1.spec.luau"] = tree["z-nile/tests/acceptance/R0010/rc1.spec.luau"]
				},
			},
		},
		{
			name:    "synthesized watch.txt names missing path",
			wantSub: "missing path",
			opts:    bindFixtureOpts{synthWatchTxt: "z-nile/does-not-exist.luau\n"},
		},
		{
			name:    "synthesized watch.txt without any promoted spec.luau",
			wantSub: "watch.txt",
			opts:    bindFixtureOpts{raftAccName: "rc1.txt", synthWatchTxt: "z-nile/a.txt\n"},
		},
		{
			name:    "synthesized watch.txt empty or malformed",
			wantSub: "watch.txt",
			opts: bindFixtureOpts{
				mutate: func(blob func(string) string, tree map[string]string) {
					tree["z-nile/tests/acceptance/R0010/watch.txt"] = blob("z-nile/z.txt\nz-nile/a.txt\n")
				},
			},
		},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			sha, g, regAt := makeBindCommitFixture(t, tc.opts)
			if ok, why := VetBindCommit(g, sha, regAt); ok {
				t.Fatalf("expected invalid bind commit (%s) to be rejected", tc.name)
			} else if !strings.Contains(why, tc.wantSub) {
				t.Fatalf("expected rejection for %s containing %q, got: %s", tc.name, tc.wantSub, why)
			}
		})
	}
}
