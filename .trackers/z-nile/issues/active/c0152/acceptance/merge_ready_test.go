package c0152_acceptance_test

// AC1, AC2, AC3: `./zn merge-ready [<pr>] [--base <sha>] [--head <sha>] [--main <ref>]` allows merging past a main that gained only
// tracker-only commits (trackerstate.CheckEach with Sequestered: true, Allow: nil) disjoint from the PR's files, and fails closed otherwise.

import (
	"fmt"
	"strings"
	"testing"
)

func TestAC1_AllowsUnchangedOrTrackerOnlyDisjointMain(t *testing.T) {
	t.Run("unchanged main", func(t *testing.T) {
		f := newMRFixture(t)
		f.installFakeGH("echo 'unexpected gh call' >&2; exit 99")
		base := f.mustGit(f.repo, "rev-parse", "HEAD")
		f.mustGit(f.repo, "checkout", "-q", "-b", "feat")
		f.writeFile("src/app.go", "package app\n\nfunc Value() int { return 2 }\n")
		head := f.commitAll("feat change")

		out, errOut, code := f.runZn("merge-ready", "--head", head, "--base", base)
		if code != 0 {
			t.Fatalf("expected exit 0, got %d\nstdout: %s\nstderr: %s", code, out, errOut)
		}
		if f.ghCalls() != "" {
			t.Fatalf("offline mode must not call gh, saw: %s", f.ghCalls())
		}
	})

	t.Run("tracker-only spend row on unrelated issue", func(t *testing.T) {
		f := newMRFixture(t)
		f.installFakeGH("echo 'unexpected gh call' >&2; exit 99")
		base := f.mustGit(f.repo, "rev-parse", "HEAD")

		f.mustGit(f.repo, "checkout", "-q", "-b", "feat")
		f.writeFile("src/app.go", "package app\n\nfunc Value() int { return 2 }\n")
		head := f.commitAll("feat change")

		f.mustGit(f.repo, "checkout", "-q", "main")
		f.writeFile(".trackers/z-nile/issues/c0001/spend.md", "| when | commit | + | - | min | who | phase | tokens |\n| 2026-10-25 | abc | 1 | 0 | 1 | c0001 | prep | 10 |\n")
		f.commitAll("tracker: spend c0001")
		f.mustGit(f.repo, "push", "-q", "origin", "main")

		out, errOut, code := f.runZn("merge-ready", "--head", head, "--base", base)
		if code != 0 {
			t.Fatalf("expected exit 0, got %d\nstdout: %s\nstderr: %s", code, out, errOut)
		}
		if !strings.Contains(out+errOut, "1 tracker-only commit") {
			t.Fatalf("expected output to report 1 tracker-only commit, got stdout=%q stderr=%q", out, errOut)
		}
		if f.ghCalls() != "" {
			t.Fatalf("offline mode must not call gh, saw: %s", f.ghCalls())
		}
	})

	t.Run("new item with check.sh on main is allowed", func(t *testing.T) {
		f := newMRFixture(t)
		base := f.mustGit(f.repo, "rev-parse", "HEAD")

		f.mustGit(f.repo, "checkout", "-q", "-b", "feat")
		f.writeFile("src/app.go", "package app\n\nfunc Value() int { return 3 }\n")
		head := f.commitAll("feat change")

		f.mustGit(f.repo, "checkout", "-q", "main")
		f.writeFile(".trackers/z-nile/issues/c0003/c0003.md", "---\nid: c0003\ntype: chore\ntitle: Third\nslug: third\n---\n\n# c0003\n")
		f.writeFile(".trackers/z-nile/issues/c0003/check.sh", "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n")
		f.commitAll("tracker: new c0003")
		f.mustGit(f.repo, "push", "-q", "origin", "main")

		out, errOut, code := f.runZn("merge-ready", "--head", head)
		if code != 0 {
			t.Fatalf("expected exit 0, got %d\nstdout: %s\nstderr: %s", code, out, errOut)
		}
		_ = base
	})

	t.Run("pr lookup succeeds for open PR on main", func(t *testing.T) {
		f := newMRFixture(t)
		f.mustGit(f.repo, "checkout", "-q", "-b", "feat")
		f.writeFile("src/app.go", "package app\n\nfunc Value() int { return 4 }\n")
		head := f.commitAll("feat change")

		f.mustGit(f.repo, "checkout", "-q", "main")
		f.writeFile(".trackers/z-nile/issues/c0001/spend.md", "| when | commit | + | - | min | who | phase | tokens |\n| 2026-10-25 | def | 1 | 0 | 1 | c0001 | prep | 10 |\n")
		f.commitAll("tracker: spend c0001")
		f.mustGit(f.repo, "push", "-q", "origin", "main")

		f.installFakeGH(fmt.Sprintf(`printf '{"headRefOid":"%s","baseRefName":"main","state":"OPEN"}\n'`, head))
		out, errOut, code := f.runZn("merge-ready", "42")
		if code != 0 {
			t.Fatalf("expected exit 0, got %d\nstdout: %s\nstderr: %s", code, out, errOut)
		}
		if !strings.Contains(f.ghCalls(), "pr view 42") {
			t.Fatalf("expected gh pr view 42 call, saw: %q", f.ghCalls())
		}
	})
}

func TestAC2_RefusesNonTrackerOrOverlappingMain(t *testing.T) {
	cases := []struct {
		name      string
		prSetup   func(f *mrFixture)
		mainSetup func(f *mrFixture)
		wantSub   string
	}{
		{
			name: "code commit on main",
			prSetup: func(f *mrFixture) {
				f.writeFile("src/app.go", "package app\n\nfunc Value() int { return 2 }\n")
			},
			mainSetup: func(f *mrFixture) {
				f.writeFile("src/other.go", "package app\n")
			},
			wantSub: "src/other.go",
		},
		{
			name: "skill commit on main",
			prSetup: func(f *mrFixture) {
				f.writeFile("src/app.go", "package app\n\nfunc Value() int { return 2 }\n")
			},
			mainSetup: func(f *mrFixture) {
				f.writeFile("z-nile/skills/zz-rules/SKILL.md", "changed\n")
			},
			wantSub: "z-nile/skills/zz-rules/SKILL.md",
		},
		{
			name: "authority config file under tracker root",
			prSetup: func(f *mrFixture) {
				f.writeFile("src/app.go", "package app\n\nfunc Value() int { return 2 }\n")
			},
			mainSetup: func(f *mrFixture) {
				f.writeFile(".trackers/z-nile/issues/c0001/.models.toml", "[roles.design]\n")
			},
			wantSub: ".models.toml",
		},
		{
			name: "watch-passed marker is not publisher tracker state",
			prSetup: func(f *mrFixture) {
				f.writeFile("src/app.go", "package app\n\nfunc Value() int { return 2 }\n")
			},
			mainSetup: func(f *mrFixture) {
				f.writeFile(".trackers/watch-passed", "deadbeef\n")
			},
			wantSub: ".trackers/watch-passed",
		},
		{
			name: "symlink under tracker root",
			prSetup: func(f *mrFixture) {
				f.writeFile("src/app.go", "package app\n\nfunc Value() int { return 2 }\n")
			},
			mainSetup: func(f *mrFixture) {
				f.writeSymlink(".trackers/z-nile/issues/c0001/link", "c0001.md")
			},
			wantSub: "120000",
		},
		{
			name: "edit to existing sequestered check.sh",
			prSetup: func(f *mrFixture) {
				f.writeFile("src/app.go", "package app\n\nfunc Value() int { return 2 }\n")
			},
			mainSetup: func(f *mrFixture) {
				f.writeFile(".trackers/z-nile/issues/c0002/check.sh", "#!/usr/bin/env bash\ncheck \"AC1: tampered\" false\nfinish\n")
			},
			wantSub: "sequestered",
		},
		{
			name: "overlapping tracker file edited by both PR and main",
			prSetup: func(f *mrFixture) {
				f.writeFile(".trackers/z-nile/issues/c0001/spend.md", "| when | commit | + | - | min | who | phase | tokens |\n| pr | 1 | 1 | 0 | 1 | c0001 | prep | 5 |\n")
			},
			mainSetup: func(f *mrFixture) {
				f.writeFile(".trackers/z-nile/issues/c0001/spend.md", "| when | commit | + | - | min | who | phase | tokens |\n| main | 2 | 1 | 0 | 1 | c0001 | prep | 5 |\n")
			},
			wantSub: ".trackers/z-nile/issues/c0001/spend.md",
		},
		{
			name: "overlapping id counter .trackers/next",
			prSetup: func(f *mrFixture) {
				f.writeFile(".trackers/next", "issue 11 a-b-c\nraft 1 delta-epsilon-zeta\n")
			},
			mainSetup: func(f *mrFixture) {
				f.writeFile(".trackers/next", "issue 12 d-e-f\nraft 1 delta-epsilon-zeta\n")
			},
			wantSub: ".trackers/next",
		},
		{
			name: "case-only collision between PR and main tracker file",
			prSetup: func(f *mrFixture) {
				f.writeFile(".trackers/z-nile/issues/c0001/Notes.md", "pr\n")
			},
			mainSetup: func(f *mrFixture) {
				f.writeFile(".trackers/z-nile/issues/c0001/notes.md", "main\n")
			},
			wantSub: "notes.md",
		},
		{
			name: "rename source on PR overlaps deleted tracker file on main",
			prSetup: func(f *mrFixture) {
				f.removeFile(".trackers/z-nile/issues/c0001/c0001.md")
				f.writeFile(".trackers/z-nile/issues/c0001/renamed.md", "moved\n")
			},
			mainSetup: func(f *mrFixture) {
				f.writeFile(".trackers/z-nile/issues/c0001/c0001.md", "edited on main\n")
			},
			wantSub: ".trackers/z-nile/issues/c0001/c0001.md",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newMRFixture(t)
			base := f.mustGit(f.repo, "rev-parse", "HEAD")

			f.mustGit(f.repo, "checkout", "-q", "-b", "feat")
			tc.prSetup(f)
			head := f.commitAll("feat change")

			f.mustGit(f.repo, "checkout", "-q", "main")
			tc.mainSetup(f)
			f.commitAll("main move")
			f.mustGit(f.repo, "push", "-q", "origin", "main")

			out, errOut, code := f.runZn("merge-ready", "--head", head, "--base", base)
			if code != 1 {
				t.Fatalf("expected exit 1, got %d\nstdout: %s\nstderr: %s", code, out, errOut)
			}
			combined := strings.ToLower(out + errOut)
			if !strings.Contains(combined, strings.ToLower(tc.wantSub)) {
				t.Fatalf("expected output to mention %q, got stdout=%q stderr=%q", tc.wantSub, out, errOut)
			}
		})
	}

	t.Run("merge commit containing code on main is refused", func(t *testing.T) {
		f := newMRFixture(t)
		base := f.mustGit(f.repo, "rev-parse", "HEAD")

		f.mustGit(f.repo, "checkout", "-q", "-b", "side")
		f.writeFile("src/side.go", "package app\n")
		f.commitAll("side code")

		f.mustGit(f.repo, "checkout", "-q", "-b", "feat", base)
		f.writeFile("src/app.go", "package app\n\nfunc Value() int { return 9 }\n")
		head := f.commitAll("feat change")

		f.mustGit(f.repo, "checkout", "-q", "main")
		f.mustGit(f.repo, "merge", "-q", "--no-ff", "side", "-m", "merge side")
		f.mustGit(f.repo, "push", "-q", "origin", "main")

		out, errOut, code := f.runZn("merge-ready", "--head", head, "--base", base)
		if code != 1 || !strings.Contains(out+errOut, "src/side.go") {
			t.Fatalf("expected exit 1 mentioning src/side.go, got %d stdout=%q stderr=%q", code, out, errOut)
		}
	})

	t.Run("intermediate commit touching PR file then reverted is still refused", func(t *testing.T) {
		f := newMRFixture(t)
		base := f.mustGit(f.repo, "rev-parse", "HEAD")

		f.mustGit(f.repo, "checkout", "-q", "-b", "feat")
		f.writeFile(".trackers/z-nile/issues/c0001/spend.md", "| when | commit | + | - | min | who | phase | tokens |\n| pr | 1 | 1 | 0 | 1 | c0001 | prep | 5 |\n")
		head := f.commitAll("feat spend")

		f.mustGit(f.repo, "checkout", "-q", "main")
		orig := "| when | commit | + | - | min | who | phase | tokens |\n"
		f.writeFile(".trackers/z-nile/issues/c0001/spend.md", orig+"| mid | 2 | 1 | 0 | 1 | c0001 | prep | 5 |\n")
		f.commitAll("tracker: temp spend")
		f.writeFile(".trackers/z-nile/issues/c0001/spend.md", orig)
		f.commitAll("tracker: revert temp spend")
		f.mustGit(f.repo, "push", "-q", "origin", "main")

		out, errOut, code := f.runZn("merge-ready", "--head", head, "--base", base)
		if code != 1 || !strings.Contains(out+errOut, ".trackers/z-nile/issues/c0001/spend.md") {
			t.Fatalf("expected exit 1 mentioning spend.md, got %d stdout=%q stderr=%q", code, out, errOut)
		}
	})
}

func TestAC3_FailsClosedOnPRAndGitErrors(t *testing.T) {
	t.Run("gh failure", func(t *testing.T) {
		f := newMRFixture(t)
		f.installFakeGH("echo 'boom' >&2; exit 1")
		_, errOut, code := f.runZn("merge-ready", "7")
		if code != 1 || !strings.Contains(errOut, "gh") {
			t.Fatalf("expected exit 1 mentioning gh, got %d stderr=%q", code, errOut)
		}
	})

	t.Run("invalid gh JSON", func(t *testing.T) {
		f := newMRFixture(t)
		f.installFakeGH("printf '{not-json\\n'")
		_, errOut, code := f.runZn("merge-ready", "7")
		if code != 1 || !strings.Contains(errOut, "merge-ready:") {
			t.Fatalf("expected exit 1 with merge-ready error, got %d stderr=%q", code, errOut)
		}
	})

	t.Run("closed PR", func(t *testing.T) {
		f := newMRFixture(t)
		f.mustGit(f.repo, "checkout", "-q", "-b", "feat")
		f.writeFile("src/app.go", "package app\n\nfunc Value() int { return 5 }\n")
		head := f.commitAll("feat")
		f.installFakeGH(fmt.Sprintf(`printf '{"headRefOid":"%s","baseRefName":"main","state":"CLOSED"}\n'`, head))
		_, errOut, code := f.runZn("merge-ready", "7")
		if code != 1 || !strings.Contains(errOut, "CLOSED") {
			t.Fatalf("expected exit 1 mentioning CLOSED, got %d stderr=%q", code, errOut)
		}
	})

	t.Run("non-main base branch", func(t *testing.T) {
		f := newMRFixture(t)
		f.mustGit(f.repo, "checkout", "-q", "-b", "feat")
		f.writeFile("src/app.go", "package app\n\nfunc Value() int { return 5 }\n")
		head := f.commitAll("feat")
		f.installFakeGH(fmt.Sprintf(`printf '{"headRefOid":"%s","baseRefName":"release","state":"OPEN"}\n'`, head))
		_, errOut, code := f.runZn("merge-ready", "7")
		if code != 1 || !strings.Contains(errOut, "release") {
			t.Fatalf("expected exit 1 mentioning release, got %d stderr=%q", code, errOut)
		}
	})

	t.Run("mismatched --head and PR headRefOid", func(t *testing.T) {
		f := newMRFixture(t)
		f.mustGit(f.repo, "checkout", "-q", "-b", "feat")
		f.writeFile("src/app.go", "package app\n\nfunc Value() int { return 5 }\n")
		head := f.commitAll("feat")
		f.installFakeGH(`printf '{"headRefOid":"0000000000000000000000000000000000000001","baseRefName":"main","state":"OPEN"}\n'`)
		_, errOut, code := f.runZn("merge-ready", "7", "--head", head)
		if code != 1 || !strings.Contains(errOut, "mismatch") {
			t.Fatalf("expected exit 1 mentioning mismatch, got %d stderr=%q", code, errOut)
		}
	})

	t.Run("--base not an ancestor of main", func(t *testing.T) {
		f := newMRFixture(t)
		f.mustGit(f.repo, "checkout", "-q", "-b", "orphan-base")
		f.writeFile("src/orphan.go", "package app\n")
		orphan := f.commitAll("orphan")
		f.mustGit(f.repo, "checkout", "-q", "-b", "feat", "main")
		f.writeFile("src/app.go", "package app\n\nfunc Value() int { return 6 }\n")
		head := f.commitAll("feat")
		_, errOut, code := f.runZn("merge-ready", "--head", head, "--base", orphan)
		if code != 1 || !strings.Contains(errOut, "ancestor") {
			t.Fatalf("expected exit 1 mentioning ancestor, got %d stderr=%q", code, errOut)
		}
	})

	t.Run("head already contained in main", func(t *testing.T) {
		f := newMRFixture(t)
		head := f.mustGit(f.repo, "rev-parse", "main")
		_, errOut, code := f.runZn("merge-ready", "--head", head)
		if code != 1 || !strings.Contains(errOut, "already in") {
			t.Fatalf("expected exit 1 mentioning already in, got %d stderr=%q", code, errOut)
		}
	})

	t.Run("unreadable projects.toml on main", func(t *testing.T) {
		f := newMRFixture(t)
		base := f.mustGit(f.repo, "rev-parse", "HEAD")
		f.mustGit(f.repo, "checkout", "-q", "-b", "feat")
		f.writeFile("src/app.go", "package app\n\nfunc Value() int { return 7 }\n")
		head := f.commitAll("feat")
		f.mustGit(f.repo, "checkout", "-q", "main")
		f.writeFile("z-nile/projects.toml", "not valid toml = [[[\n")
		f.commitAll("break registry")
		f.writeFile(".trackers/z-nile/issues/c0001/spend.md", "| when | commit | + | - | min | who | phase | tokens |\n| x | y | 1 | 0 | 1 | c0001 | prep | 1 |\n")
		f.commitAll("tracker: spend after bad registry")
		f.mustGit(f.repo, "push", "-q", "origin", "main")
		_, errOut, code := f.runZn("merge-ready", "--head", head, "--base", base)
		if code != 1 || !strings.Contains(errOut, "merge-ready:") {
			t.Fatalf("expected exit 1 with merge-ready error on unreadable registry, got %d stderr=%q", code, errOut)
		}
	})

	t.Run("usage errors exit 2", func(t *testing.T) {
		f := newMRFixture(t)
		for _, args := range [][]string{
			{"merge-ready", "--bogus"},
			{"merge-ready", "--head"},
			{"merge-ready", "--head", "a", "--head", "b"},
			{"merge-ready", "1", "2"},
		} {
			_, _, code := f.runZn(args...)
			if code != 2 {
				t.Fatalf("args %v: expected exit 2, got %d", args, code)
			}
		}
	})
}
