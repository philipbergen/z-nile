package boundcmd

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

var errSymlinkLoop = errors.New("too many symlink hops")

func TestMainWriteRefusal(t *testing.T) {
	t.Parallel()
	const (
		mainRoot = "/repo/main"
		wt       = "/repo/main/.worktree/R0010"
		stage    = "/repo/main/.cache/plumbing/d0738"
	)
	cases := []struct {
		name   string
		target string
		wantOK bool
	}{
		{"outside main", "/tmp/other/file.txt", true},
		{"prefix collision main2", "/repo/main2/README.md", true},
		{"main root itself", "/repo/main", false},
		{"main README", "/repo/main/README.md", false},
		{"main tracker", "/repo/main/.trackers/z-nile/issues/active/c0010/c0010.md", false},
		{"traversal into main", "/repo/main/.worktree/R0010/../../README.md", false},
		{"main cache dir allowed", "/repo/main/.cache", true},
		{"main cache file allowed", "/repo/main/.cache/dispatch/d0738/notes.txt", true},
		{"prefix collision .cache2", "/repo/main/.cache2/file.txt", false},
		{"own worktree allowed", "/repo/main/.worktree/R0010/src/a.go", true},
		{"other worktree refused", "/repo/main/.worktree/R0011/src/a.go", false},
		{"worktree container refused", "/repo/main/.worktree", false},
		{"stage dir allowed", "/repo/main/.cache/plumbing/d0738/d0738.md", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ok, reason := MainWriteRefusal(tc.target, mainRoot, wt, stage)
			if ok != tc.wantOK {
				t.Fatalf("MainWriteRefusal(%q) = (%v, %q), want %v", tc.target, ok, reason, tc.wantOK)
			}
			if !ok && (!strings.Contains(reason, mainRoot) || !strings.Contains(reason, ".cache")) {
				t.Fatalf("refusal missing context: %q", reason)
			}
		})
	}
}

func TestMainCheckoutGitMutation(t *testing.T) {
	t.Parallel()
	const (
		mainRoot = "/repo/main"
		wt       = "/repo/main/.worktree/R0010"
	)
	cases := []struct {
		name      string
		mainRoot  string
		targetDir string
		gitTop    string
		wt        string
		want      bool
	}{
		{"empty mainRoot", "", "/repo/main", "/repo/main", wt, false},
		{"gitTop is main", mainRoot, "/repo/main", "/repo/main", wt, true},
		{"worktree container resolves to main", mainRoot, "/repo/main/.worktree", "/repo/main", wt, true},
		{"cache container resolves to main", mainRoot, "/repo/main/.cache", "/repo/main", wt, true},
		{"linked worktree own top", mainRoot, wt, wt, wt, false},
		{"separate repo in cache", mainRoot, "/repo/main/.cache/fx", "/repo/main/.cache/fx", wt, false},
		{"unknown gitTop at main fails closed", mainRoot, "/repo/main", "", wt, true},
		{"unknown gitTop inside main fails closed", mainRoot, "/repo/main/.worktree", "", wt, true},
		{"unknown gitTop at worktree root fails closed", mainRoot, wt, "", wt, true},
		{"unknown gitTop strictly inside own worktree", mainRoot, wt + "/sub", "", wt, false},
		{"unknown gitTop outside main", mainRoot, "/tmp/other", "", wt, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := MainCheckoutGitMutation(tc.mainRoot, tc.targetDir, tc.gitTop, tc.wt); got != tc.want {
				t.Fatalf("MainCheckoutGitMutation(%q,%q,%q,%q) = %v, want %v",
					tc.mainRoot, tc.targetDir, tc.gitTop, tc.wt, got, tc.want)
			}
		})
	}
}

func TestGitTargetDirs(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		base    string
		globals []string
		envWT   string
		want    []string
	}{
		{"plain", "/wt", nil, "", []string{"/wt"}},
		{"-C space", "/wt", []string{"-C", "/main"}, "", []string{"/main"}},
		{"-C attached", "/wt", []string{"-C/main"}, "", []string{"/main"}},
		{"chained -C relative", "/wt", []string{"-C", "..", "-C", ".."}, "", []string{"/"}},
		{"--work-tree=", "/wt", []string{"--work-tree=/main"}, "", []string{"/main"}},
		{"--work-tree space", "/wt", []string{"--work-tree", "../main"}, "", []string{"/main"}},
		{"-c core.worktree", "/wt", []string{"-c", "CORE.WORKTREE=/main"}, "", []string{"/main"}},
		{"env GIT_WORK_TREE", "/wt", nil, "/main", []string{"/main"}},
		{"-C plus relative env GIT_WORK_TREE", "/a/b", []string{"-C", ".."}, "main", []string{"/a/main"}},
		{"dedupes identical targets", "/wt", []string{"--work-tree=/main"}, "/main", []string{"/main"}},
		{"skips --git-dir value", "/wt", []string{"--git-dir", "/other/.git", "-C", "/main"}, "", []string{"/main"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := GitTargetDirs(tc.base, tc.globals, tc.envWT)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("GitTargetDirs = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestExtractOutputRedirects(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		text string
		want []string
	}{
		{"simple >", "echo hi > /main/a.txt", []string{"/main/a.txt"}},
		{"no space >", "echo hi>/main/a.txt", []string{"/main/a.txt"}},
		{"append >>", "echo hi >> /main/a.txt", []string{"/main/a.txt"}},
		{"clobber >|", "echo hi >| /main/a.txt", []string{"/main/a.txt"}},
		{"all &>", "cmd &> /main/a.txt", []string{"/main/a.txt"}},
		{"all append &>>", "cmd &>> /main/a.txt", []string{"/main/a.txt"}},
		{"fd 1>", "cmd 1> /main/a.txt", []string{"/main/a.txt"}},
		{"fd 2>>", "cmd 2>> /main/err.txt", []string{"/main/err.txt"}},
		{"bare redirect", "> /main/a.txt", []string{"/main/a.txt"}},
		{"quoted path", `echo hi > "/main/my file.txt"`, []string{"/main/my file.txt"}},
		{"ignores quoted >", `echo "a > /main/no.txt" > /main/yes.txt`, []string{"/main/yes.txt"}},
		{"ignores single-quoted >", `sh -c 'echo x > /main/inner.txt'`, nil},
		{"ignores comment >", "echo hi # > /main/no.txt", nil},
		{"ignores fd dup 2>&1", "cmd > /main/out.txt 2>&1", []string{"/main/out.txt"}},
		{"ignores fd close >&-", "cmd >&-", nil},
		{"ignores /dev/null", "cmd > /dev/null 2> /dev/null", nil},
		{"heredoc header keeps redirect", "cat <<EOF > /main/a.txt", []string{"/main/a.txt"}},
		{"word ending in digit not fd", "echo1>/main/a.txt", []string{"/main/a.txt"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := ExtractOutputRedirects(tc.text)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("ExtractOutputRedirects(%q) = %v, want %v", tc.text, got, tc.want)
			}
		})
	}
}

func TestCheckMainFence(t *testing.T) {
	t.Parallel()
	const (
		mainRoot = "/repo/main"
		wt       = "/repo/main/.worktree/R0010"
		stage    = "/repo/main/.cache/plumbing/d0738"
	)
	fenced := Context{
		MainRoot: mainRoot,
		Worktree: wt,
		StageDir: stage,
		Cwd:      wt,
		ResolvePath: func(p string) string {
			if strings.HasPrefix(p, "/repo/main/.cache/escape/") {
				return "/repo/main/.trackers/" + strings.TrimPrefix(p, "/repo/main/.cache/escape/")
			}
			return p
		},
		ResolveGitTop: func(dir string) string {
			switch {
			case dir == wt || strings.HasPrefix(dir, wt+"/"):
				return wt
			case dir == "/repo/main/.cache/fx":
				return "/repo/main/.cache/fx"
			case dir == mainRoot || strings.HasPrefix(dir, mainRoot+"/"):
				return mainRoot
			default:
				return ""
			}
		},
	}

	refused := []string{
		"git -C /repo/main restore README.md",
		"git -C/repo/main switch main",
		"git -C /repo/main checkout-index -f README.md",
		"git -C /repo/main/.worktree reset --hard HEAD",
		"git -C /repo/main/.cache reset --hard HEAD",
		"git --work-tree=/repo/main restore README.md",
		"git --work-tree /repo/main checkout -- README.md",
		"git -c core.worktree=/repo/main apply p.patch",
		"GIT_WORK_TREE=/repo/main git clean -fd",
		"env GIT_WORK_TREE=/repo/main git restore README.md",
		"cd /repo/main && git restore README.md",
		"echo bad > /repo/main/README.md",
		"echo bad >> ../../README.md",
		"> /repo/main/README.md",
		"cd ../.. && echo bad > README.md",
		"echo bad > /repo/main/.cache/escape/a.md",
		"sh -c 'echo bad > /repo/main/README.md'",
		"echo $(echo bad > /repo/main/README.md)",
		// F3: ./zn run unwrapping (main-checkout rules only)
		"./zn run --time 60 -- git -C /repo/main restore README.md",
		"./zn run --time 60 -- bash -c 'echo bad > /repo/main/README.md'",
		"./zn run --time 60 -- env GIT_WORK_TREE=/repo/main git restore README.md",
		// F5: post-cd command substitutions
		"cd /repo/main && echo $(git restore README.md)",
		"cd ../.. && echo $(echo bad > README.md)",
		// F4: env -C / env --chdir bypasses
		"env -C /repo/main git restore README.md",
		"env --chdir=/repo/main git restore README.md",
		"env -C /repo/main sh -c 'echo bad > README.md'",
		"./zn run --time 60 -- env -C /repo/main git restore README.md",
		// review-002 F1: nested subshells and backticks inside arithmetic
		"((true); echo bad > /repo/main/README.md)",
		"echo $((true); echo bad > /repo/main/README.md)",
		"if ((true); echo bad > /repo/main/README.md); then true; fi",
		"((true); git -C /repo/main restore README.md)",
		"(( `echo bad > /repo/main/README.md` ))",
		"echo $(( `echo bad > /repo/main/README.md` ))",
		// review-002 F2: env -C / GIT_WORK_TREE before zn run, caffeinate, eval
		"env -C /repo/main ./zn run --time 60 -- sh -c 'echo bad > README.md'",
		"env -C /repo/main ./zn run --time 60 -- git restore README.md",
		"GIT_WORK_TREE=/repo/main ./zn run --time 60 -- git restore README.md",
		"env -C /repo/main caffeinate -t 5 sh -c 'echo bad > README.md'",
		"GIT_WORK_TREE=/repo/main eval 'git restore README.md'",
	}
	for _, cmd := range refused {
		t.Run("refuse/"+cmd, func(t *testing.T) {
			t.Parallel()
			v := Check(cmd, &fenced)
			if v.OK || v.Rule != "main-checkout" {
				t.Fatalf("Check(%q) = %+v, want main-checkout refusal", cmd, v)
			}
		})
	}

	allowed := []string{
		"git -C /repo/main status",
		"git -C /repo/main/.worktree/R0010 restore README.md",
		"git -C /repo/main/.cache/fx reset --hard HEAD",
		"echo ok > README.md",
		"echo ok > /repo/main/.cache/out.txt",
		`echo ok > "$ZN_STAGE_DIR/note.txt"`,
		"echo ok > /dev/null 2>&1",
		"git -C /repo/main diff > /dev/null",
		// F3: ./zn run still allows bounded interpreters and read-only git
		"./zn run --time 60 -- python3 -c 'while True: pass'",
		"./zn run --time 60 -- git -C /repo/main status",
		// F4: read-only git via env -C stays allowed
		"env -C /repo/main git status",
		// review-002 F1: valid nested arithmetic expressions stay allowed
		"(( (1+2) + (3+4) > 0 )) && echo ok",
		"echo $(( (1+2) > 0 ))",
		// review-002 F2: read-only git via env -C ./zn run stays allowed
		"env -C /repo/main ./zn run --time 60 -- git status",
	}
	for _, cmd := range allowed {
		t.Run("allow/"+cmd, func(t *testing.T) {
			t.Parallel()
			v := Check(cmd, &fenced)
			if !v.OK {
				t.Fatalf("Check(%q) = %+v, want OK", cmd, v)
			}
		})
	}

	t.Run("dispatched staged conditionals vs redirects", func(t *testing.T) {
		t.Parallel()
		staged := Context{
			Dispatched: true,
			MainRoot:   mainRoot,
			StageDir:   stage,
			Cwd:        mainRoot,
		}
		for _, cmd := range []string{
			"(( count > 0 )) && echo ok",
			`[[ "$a" > "$b" ]] && echo ok`,
			"echo $(( 2 > 1 ))",
			"if (( count > 0 )); then echo ok; fi",
			"if ! (( count > 0 )); then echo ok; fi",
			"for (( i=10; i>0; i-- )); do echo $i; done",
		} {
			if v := Check(cmd, &staged); !v.OK {
				t.Fatalf("staged Check(%q) = %+v, want OK", cmd, v)
			}
		}
		for _, cmd := range []string{
			"(( count > 0 )) > /repo/main/out.txt",
			"[[ a > b ]] > /repo/main/out.txt",
			"if (( count > 0 )) > /repo/main/out.txt; then echo ok; fi",
			"if (( $(echo bad > /repo/main/README.md) )); then echo ok; fi",
			"echo bad > 0",
		} {
			if v := Check(cmd, &staged); v.OK || v.Rule != "main-checkout" {
				t.Fatalf("staged Check(%q) = %+v, want main-checkout refusal", cmd, v)
			}
		}
		if v := Check("for ((;;)); do echo x; done", &staged); v.OK || v.Rule != "loop" {
			t.Fatalf("for ((;;)) Check = %+v, want loop refusal", v)
		}
	})

	t.Run("F1 raw sublink/.. passed to ResolvePathErr before cleaning", func(t *testing.T) {
		t.Parallel()
		symCtx := fenced
		symCtx.ResolvePathErr = func(p string) (string, error) {
			if strings.Contains(p, "/sublink/..") {
				rest := p[strings.Index(p, "/sublink/..")+len("/sublink/.."):]
				return mainRoot + rest, nil
			}
			return p, nil
		}
		for _, cmd := range []string{
			"echo bad > /repo/main/.cache/sublink/../README.md",
			"git -C /repo/main/.worktree/R0010/sublink/.. restore README.md",
			"cd /repo/main/.worktree/R0010/sublink/.. && echo bad > README.md",
			"env -C /repo/main/.worktree/R0010/sublink/.. git restore README.md",
		} {
			if v := Check(cmd, &symCtx); v.OK || v.Rule != "main-checkout" {
				t.Fatalf("sublink Check(%q) = %+v, want main-checkout refusal", cmd, v)
			}
		}
	})

	t.Run("resolvePathErr fails closed on symlink loop", func(t *testing.T) {
		t.Parallel()
		loopCtx := fenced
		loopCtx.ResolvePathErr = func(p string) (string, error) {
			if strings.Contains(p, "loop") {
				return "", errSymlinkLoop
			}
			return p, nil
		}
		if v := Check("echo bad > /repo/main/.cache/loop", &loopCtx); v.OK || v.Rule != "main-checkout" {
			t.Fatalf("symlink loop Check = %+v, want main-checkout refusal", v)
		}
		if v := Check("env -C /repo/main/.cache/loop sh -c 'echo ok'", &loopCtx); v.OK || v.Rule != "main-checkout" {
			t.Fatalf("env -C symlink loop Check = %+v, want main-checkout refusal", v)
		}
	})

	t.Run("review-002 F1 nested subshell does not hide existing guards", func(t *testing.T) {
		t.Parallel()
		if v := Check("((true); while true; do sleep 1; done)", &fenced); v.OK || v.Rule != "loop" {
			t.Fatalf("nested subshell loop Check = %+v, want loop refusal", v)
		}
		if v := Check("((true); ./zn approve d0738)", &fenced); v.OK || v.Rule != "approve" {
			t.Fatalf("nested subshell approve Check = %+v, want approve refusal", v)
		}
	})

	t.Run("unfenced context allows main writes", func(t *testing.T) {
		t.Parallel()
		unfenced := Context{Cwd: mainRoot}
		if v := Check("git restore README.md && echo ok > /repo/main/README.md", &unfenced); !v.OK {
			t.Fatalf("unfenced Check = %+v, want OK", v)
		}
	})
}
