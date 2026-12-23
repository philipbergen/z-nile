package dispatch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildWriteJailProfile(t *testing.T) {
	t.Parallel()
	main := "/tmp/repo"
	expand := func(p string) []string {
		if strings.HasPrefix(p, "/tmp/") {
			return []string{filepath.Clean(p), "/private" + filepath.Clean(p)}
		}
		return []string{filepath.Clean(p)}
	}

	prof := BuildWriteJailProfile(WriteJailPaths{
		Main:       main,
		Worktree:   filepath.Join(main, ".worktree", "R0010"),
		OwnGitDir:  filepath.Join(main, ".git", "worktrees", "R0010"),
		StageDir:   filepath.Join(main, ".cache", "plumbing", "c0010"),
		HomeCaches: []string{filepath.Join(main, "z-nile", ".cache"), filepath.Join(main, "z-nile", "src"), "/outside/.cache"},
	}, expand)

	for _, want := range []string{
		"(version 1)",
		"(allow default)",
		`(deny file-write* (subpath "/tmp/repo"))`,
		`(deny file-write* (subpath "/private/tmp/repo"))`,
		`(allow file-write* (subpath "/tmp/repo/.cache"))`,
		`(allow file-write* (subpath "/tmp/repo/.git"))`,
		`(deny file-write* (literal "/tmp/repo/.git/config"))`,
		`(deny file-write* (literal "/tmp/repo/.git/config.lock"))`,
		`(deny file-write* (literal "/tmp/repo/.git/HEAD"))`,
		`(deny file-write* (literal "/tmp/repo/.git/HEAD.lock"))`,
		`(deny file-write* (literal "/tmp/repo/.git/index"))`,
		`(deny file-write* (literal "/tmp/repo/.git/index.lock"))`,
		`(deny file-write* (literal "/tmp/repo/.git/refs/heads/main"))`,
		`(deny file-write* (literal "/tmp/repo/.git/refs/heads/main.lock"))`,
		`(deny file-write* (subpath "/tmp/repo/.git/worktrees"))`,
		`(deny file-write* (subpath "/tmp/repo/.git/hooks"))`,
		`(allow file-write* (subpath "/tmp/repo/z-nile/.cache"))`,
		`(allow file-write* (subpath "/private/tmp/repo/z-nile/.cache"))`,
		`(allow file-write* (subpath "/tmp/repo/.git/worktrees/R0010"))`,
		`(allow file-write* (subpath "/tmp/repo/.cache/plumbing/c0010"))`,
		`(allow file-write* (subpath "/tmp/repo/.worktree/R0010"))`,
	} {
		if !strings.Contains(prof, want) {
			t.Errorf("profile missing %q:\n%s", want, prof)
		}
	}
	for _, forbid := range []string{
		`z-nile/src`,
		`/outside/.cache`,
	} {
		if strings.Contains(prof, forbid) {
			t.Errorf("profile unexpectedly allowed %q:\n%s", forbid, prof)
		}
	}
}

func TestBuildWriteJailProfileRejectsUnsafeWorktreeAndQuotes(t *testing.T) {
	t.Parallel()
	main := `/tmp/repo "quoted"\dir`
	for name, wt := range map[string]string{
		"equal to main":      main,
		"worktree container": filepath.Join(main, ".worktree"),
		"outside worktree":   "/tmp/other",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			prof := BuildWriteJailProfile(WriteJailPaths{
				Main:     main,
				Worktree: wt,
			}, nil)
			if !strings.Contains(prof, `(deny file-write* (subpath "/tmp/repo \"quoted\"\\dir"))`) {
				t.Fatalf("missing properly escaped main deny:\n%s", prof)
			}
			// No allow rule for wt should appear after the deny rules.
			afterHooks := prof[strings.Index(prof, "hooks"):]
			if strings.Contains(afterHooks, "allow file-write*") {
				t.Fatalf("unsafe worktree %q produced allow rule:\n%s", wt, prof)
			}
		})
	}
}

func TestViolationsRoundTripAndMalformedFailClosed(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := AppendViolation("", Violation{Source: "wrap-git", Action: "reset", Path: "/x"}); err != nil {
		t.Fatalf("empty dispatchDir should be no-op: %v", err)
	}
	if err := AppendViolation(dir, Violation{Source: "wrap-git", Action: "checkout", Path: "/repo/a.txt", Detail: "refused"}); err != nil {
		t.Fatalf("append 1: %v", err)
	}
	if err := AppendViolation(dir, Violation{When: "2026-12-22T01:02:03Z", Source: "post-edit", Action: "edit", Path: "/repo/b.txt"}); err != nil {
		t.Fatalf("append 2: %v", err)
	}
	p := filepath.Join(dir, ViolationsFile)
	info, err := os.Stat(p)
	if err != nil {
		t.Fatalf("stat violations: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %o, want 0600", info.Mode().Perm())
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	vs, err := ParseViolations(string(raw) + "\n   \n")
	if err != nil {
		t.Fatalf("ParseViolations: %v", err)
	}
	if len(vs) != 2 {
		t.Fatalf("len = %d, want 2", len(vs))
	}
	if vs[0].When == "" || vs[0].Source != "wrap-git" || vs[0].Action != "checkout" {
		t.Errorf("vs[0] = %+v", vs[0])
	}
	if vs[1].When != "2026-12-22T01:02:03Z" || vs[1].Source != "post-edit" {
		t.Errorf("vs[1] = %+v", vs[1])
	}
	formatted := FormatViolations(vs)
	if !strings.Contains(formatted, "wrap-git") || !strings.Contains(formatted, "checkout") || !strings.Contains(formatted, "post-edit") || !strings.Contains(formatted, "/repo/b.txt") {
		t.Errorf("FormatViolations = %q", formatted)
	}

	for _, bad := range []string{"{not-json", "null", "[]", "123"} {
		if _, err := ParseViolations(bad); err == nil {
			t.Errorf("ParseViolations(%q) succeeded, want error", bad)
		}
	}
}

func TestDispatchMainFromEnv(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"stage root wins", map[string]string{"ZN_STAGE_ROOT": "/s/root", "ZN_DISPATCH_HOME": "/d/.cache/dispatch"}, "/s/root"},
		{"dispatch home grandparent", map[string]string{"ZN_DISPATCH_HOME": "/d/main/.cache/dispatch"}, "/d/main"},
		{"dispatch home trailing slash", map[string]string{"ZN_DISPATCH_HOME": "/d/main/.cache/dispatch/"}, "/d/main"},
		{"non-matching dispatch home", map[string]string{"ZN_DISPATCH_HOME": "/d/main/other"}, ""},
		{"empty", map[string]string{}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := DispatchMainFromEnv(func(k string) string { return tc.env[k] })
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestIsForbiddenMainPath(t *testing.T) {
	t.Parallel()
	main := "/repo"
	wt := "/repo/.worktree/R0010"
	stage := "/repo/.cache/plumbing/c0010"
	hcs := []string{"/repo/z-nile/.cache", "/repo/z-nile/src", "/other/.cache"}

	cases := []struct {
		name   string
		target string
		want   bool
	}{
		{"outside main", "/elsewhere/a.txt", false},
		{"main tracked file", "/repo/demo/src/a.txt", true},
		{"main .cache", "/repo/.cache/tmp.txt", false},
		{"registered home .cache", "/repo/z-nile/.cache/ok.txt", false},
		{"unregistered home src", "/repo/z-nile/src/bad.txt", true},
		{"stage dir", "/repo/.cache/plumbing/c0010/doc.md", false},
		{"own worktree", "/repo/.worktree/R0010/a.txt", false},
		{"sibling worktree", "/repo/.worktree/OTHER/a.txt", true},
		{"git config", "/repo/.git/config", true},
		{"git config lock", "/repo/.git/config.lock", true},
		{"git HEAD", "/repo/.git/HEAD", true},
		{"git HEAD lock", "/repo/.git/HEAD.lock", true},
		{"git index", "/repo/.git/index", true},
		{"git index lock", "/repo/.git/index.lock", true},
		{"git refs/heads/main", "/repo/.git/refs/heads/main", true},
		{"git refs/heads/main lock", "/repo/.git/refs/heads/main.lock", true},
		{"git hooks", "/repo/.git/hooks/pre-commit", true},
		{"git worktrees", "/repo/.git/worktrees/OTHER/index", true},
		{"git state ref allowed", "/repo/.git/refs/zn/state/status", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := IsForbiddenMainPath(main, wt, stage, hcs, tc.target)
			if got != tc.want {
				t.Errorf("IsForbiddenMainPath(%q) = %v, want %v", tc.target, got, tc.want)
			}
		})
	}
	// Worktree equal to main or .worktree itself must not allow main writes.
	if !IsForbiddenMainPath(main, main, "", nil, "/repo/a.txt") {
		t.Error("worktree==main must stay forbidden")
	}
	if !IsForbiddenMainPath(main, "/repo/.worktree", "", nil, "/repo/.worktree/OTHER/a.txt") {
		t.Error("worktree==.worktree must stay forbidden")
	}
}

func TestIsMutatingGitInvocation(t *testing.T) {
	t.Parallel()
	cases := []struct {
		cmd  string
		rest []string
		want bool
	}{
		{"checkout", []string{"--", "a"}, true},
		{"pull", []string{"origin", "main"}, true},
		{"add", []string{"."}, true},
		{"commit", []string{"-m", "x"}, true},
		{"status", []string{"--short"}, false},
		{"log", []string{"-n", "1"}, false},
		{"stash", nil, true},
		{"stash", []string{"push"}, true},
		{"stash", []string{"list"}, false},
		{"stash", []string{"list", "--oneline"}, false},
		{"stash", []string{"show", "-p"}, false},
		{"stash", []string{"-m", "list"}, true},
		{"stash", []string{"--message", "show"}, true},
		{"stash", []string{"-p", "show"}, true},
		{"remote", []string{"-v"}, false},
		{"remote", []string{"get-url", "origin"}, false},
		{"remote", []string{"add", "x", "y"}, true},
		{"remote", []string{"set-url", "origin", "y"}, true},
		{"config", []string{"--get", "user.name"}, false},
		{"config", []string{"-l"}, false},
		{"config", []string{"--list", "--unset", "x"}, true},
		{"config", []string{"user.name", "evil"}, true},
		{"config", []string{"--add", "x", "y"}, true},
		// Rule 1: empty input fails closed
		{"config", nil, true},
		{"config", []string{}, true},
		// Rule 2: Git 2.46+ subcommands only at rest[0]
		{"config", []string{"set", "user.name", "evil"}, true},
		{"config", []string{"unset", "user.name"}, true},
		{"config", []string{"rename-section", "user", "evil"}, true},
		{"config", []string{"remove-section", "user"}, true},
		{"config", []string{"edit"}, true},
		{"config", []string{"list"}, false},
		{"config", []string{"list", "--local", "--name-only"}, false},
		{"config", []string{"get", "user.name"}, false},
		{"config", []string{"get", "--show-origin", "--default=x", "user.name"}, false},
		{"config", []string{"get", "--all", "--regexp", "^user\\."}, false},
		{"config", []string{"get", "--value=d0748-test", "--fixed-value", "user.name"}, false},
		{"config", []string{"get", "--url=https://example.invalid", "core.bare"}, false},
		{"config", []string{"get", "--show-names", "user.name"}, false},
		{"config", []string{"get", "--no-show-names", "user.name"}, false},
		{"config", []string{"--bool", "get", "user.name"}, true},
		{"config", []string{"--local", "set", "user.name", "evil"}, true},
		{"config", []string{"--local", "edit"}, true},
		// Rule 3: mutating/editing flags always fail closed
		{"config", []string{"--unset", "user.name"}, true},
		{"config", []string{"--unset-all", "user.name"}, true},
		{"config", []string{"--replace-all", "user.name", "evil"}, true},
		{"config", []string{"--append", "user.name", "evil"}, true},
		{"config", []string{"--comment", "note", "user.name"}, true},
		{"config", []string{"--comment=note", "user.name"}, true},
		{"config", []string{"--rename-section", "user", "evil"}, true},
		{"config", []string{"--remove-section", "user"}, true},
		{"config", []string{"-e"}, true},
		{"config", []string{"--edit"}, true},
		{"config", []string{"get", "--unset", "user.name"}, true},
		{"config", []string{"list", "--unset"}, true},
		// Rule 4: legacy action flags are single and non-conflicting
		{"config", []string{"--list"}, false},
		{"config", []string{"--get-all", "user.name"}, false},
		{"config", []string{"--get-regexp", "^user\\."}, false},
		{"config", []string{"--get-urlmatch", "core.bare", "https://example.invalid"}, false},
		{"config", []string{"--get-colorbool", "color.diff", "true"}, false},
		{"config", []string{"--get-color", "color.diff.meta", "normal"}, false},
		{"config", []string{"-h"}, false},
		{"config", []string{"--help"}, false},
		{"config", []string{"--list", "--get", "user.name"}, true},
		{"config", []string{"get", "--get", "user.name"}, true},
		{"config", []string{"list", "-l"}, true},
		{"config", []string{"-h", "--list"}, true},
		// Rule 5: recognized non-mutating boolean flags
		{"config", []string{"user.email"}, false},
		{"config", []string{"--show-origin", "user.email"}, false},
		{"config", []string{"--show-scope", "user.email"}, false},
		{"config", []string{"--local", "user.email"}, false},
		{"config", []string{"--global", "--list"}, false},
		{"config", []string{"--system", "--list"}, false},
		{"config", []string{"--worktree", "--list"}, false},
		{"config", []string{"--bool", "core.bare"}, false},
		{"config", []string{"--int", "test.num"}, false},
		{"config", []string{"--bool-or-int", "test.num"}, false},
		{"config", []string{"--path", "test.path"}, false},
		{"config", []string{"--expiry-date", "test.date"}, false},
		{"config", []string{"--no-type", "core.bare"}, false},
		{"config", []string{"-z", "--local", "core.bare"}, false},
		{"config", []string{"--null", "--local", "core.bare"}, false},
		{"config", []string{"--name-only", "--list"}, false},
		{"config", []string{"--includes", "--local", "user.email"}, false},
		{"config", []string{"--no-includes", "--local", "user.email"}, false},
		// Rule 6: value-taking non-mutating flags consume their operand
		{"config", []string{"--file", "extra.ini", "core.bare"}, false},
		{"config", []string{"--file=extra.ini", "core.bare"}, false},
		{"config", []string{"-f", "extra.ini", "core.bare"}, false},
		{"config", []string{"-fextra.ini", "core.bare"}, false},
		{"config", []string{"--blob", "HEAD:sample.ini", "--list"}, false},
		{"config", []string{"--blob=HEAD:sample.ini", "--list"}, false},
		{"config", []string{"--type", "bool", "core.bare"}, false},
		{"config", []string{"--type=bool", "core.bare"}, false},
		{"config", []string{"--url", "https://example.invalid", "core.bare"}, false},
		{"config", []string{"--url=https://example.invalid", "core.bare"}, false},
		{"config", []string{"--default", "fallback", "nonexist.key"}, false},
		{"config", []string{"--default=", "nonexist.key"}, false},
		{"config", []string{"--default", "", "nonexist.key"}, false},
		{"config", []string{"--value", "d0748", "--get", "user.name"}, false},
		{"config", []string{"--value=", "--get", "user.name"}, false},
		{"config", []string{"--value", "", "--get", "user.name"}, false},
		{"config", []string{"--file", "--get", "user.name", "evil"}, true},
		{"config", []string{"-f", "--list", "user.name", "evil"}, true},
		{"config", []string{"--file"}, true},
		{"config", []string{"--file=", "--get", "user.name"}, true},
		{"config", []string{"-f"}, true},
		{"config", []string{"--type"}, true},
		{"config", []string{"--type=", "core.bare"}, true},
		{"config", []string{"--blob"}, true},
		{"config", []string{"--blob=", "core.bare"}, true},
		{"config", []string{"--url"}, true},
		{"config", []string{"--url=", "core.bare"}, true},
		{"config", []string{"--default"}, true},
		{"config", []string{"--value"}, true},
		// Rule 7: unknown flags fail closed
		{"config", []string{"--unknown-flag", "user.name"}, true},
		{"config", []string{"--no-value", "--get", "user.name"}, true},
		{"config", []string{"--unknown-flag", "--list"}, true},
		{"config", []string{"-x", "user.name"}, true},
		// Rule 8: end-of-options and positional counting
		{"config", []string{"--", "user.email"}, false},
		{"config", []string{"--", "user.name", "evil"}, true},
		{"config", []string{"user.name", ""}, true},
		{"config", []string{"--", "user.name", ""}, true},
		{"config", []string{"--", "--unset"}, false},
		// Rule 9: per-mode positional bounds
		{"config", []string{"get"}, true},
		{"config", []string{"get", "user.name", "evil"}, true},
		{"config", []string{"list", "user.name"}, true},
		{"config", []string{"--list", "user.name"}, true},
		{"config", []string{"--help", "user.name"}, true},
		{"config", []string{"-h", "extra"}, true},
		{"config", []string{"--get"}, true},
		{"config", []string{"--get", "user.name", "pattern"}, false},
		{"config", []string{"--get", "user.name", "pattern", "extra"}, true},
		{"config", []string{"--local", "unset"}, true},
		{"config", []string{"--local", "rename-section"}, true},
		{"config", []string{"--local", "remove-section"}, true},
		{"config", []string{"--", "set"}, true},
	}
	for _, tc := range cases {
		t.Run(tc.cmd+" "+strings.Join(tc.rest, " "), func(t *testing.T) {
			t.Parallel()
			if got := IsMutatingGitInvocation(tc.cmd, tc.rest); got != tc.want {
				t.Errorf("IsMutatingGitInvocation(%q, %v) = %v, want %v", tc.cmd, tc.rest, got, tc.want)
			}
			if tc.want && !DispatchGitBuiltins[tc.cmd] {
				t.Errorf("DispatchGitBuiltins missing mutating command %q", tc.cmd)
			}
		})
	}
}
