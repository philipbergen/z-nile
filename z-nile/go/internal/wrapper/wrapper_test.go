package wrapper

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"znile/internal/trackerstate"
)

// roots is the c0117 spec's registry: one project, z-nile.
var roots = []string{".trackers/z-nile"}

// push decides updates against the shared tracker-state judge, fed the paths src would change; nil paths is a main
// that could not be fetched.
func push(updates []Update, paths []string) Decision {
	return DecidePush(PushFacts{
		Updates: updates,
		Check: func(string) string {
			if paths == nil {
				return "could not fetch a fresh copy of main"
			}
			entries := make([]trackerstate.Entry, 0, len(paths))
			for _, p := range paths {
				entries = append(entries, trackerstate.Entry{OldMode: "100644", NewMode: "100644", OldBlob: "a", NewBlob: "b", Status: "M", Path: p})
			}
			return trackerstate.Judge(entries, roots, trackerstate.Options{Sequestered: true})
		},
	})
}

func gh(args []string, aliases map[string][]string) bool {
	if aliases == nil {
		aliases = map[string][]string{}
	}
	return DecideGH(args, aliases).OK
}

// c0117 wrapper.spec: reads git's own dry run: every ref it would update.
func TestParsePorcelainReadsEveryRefTheDryRunWouldUpdate(t *testing.T) {
	t.Parallel()
	text := "To ../origin.git\n=\trefs/heads/x:refs/heads/x\t[up to date]\n" +
		"*\trefs/heads/feat:refs/heads/main\t[new branch]\n-\t:refs/heads/old\t[deleted]\nDone\n"
	want := []Update{
		{Flag: "=", Src: "refs/heads/x", Dst: "refs/heads/x"},
		{Flag: "*", Src: "refs/heads/feat", Dst: "refs/heads/main"},
		{Flag: "-", Src: "", Dst: "refs/heads/old"},
	}
	if got := ParsePorcelain(text); !reflect.DeepEqual(got, want) {
		t.Fatalf("ParsePorcelain = %#v, want %#v", got, want)
	}
	if got := ParsePorcelain("Done\n"); len(got) != 0 {
		t.Fatalf("ParsePorcelain(Done) = %#v, want none", got)
	}
}

// c0117 wrapper.spec: a push to main passes with tracker state only; code, a deletion or an unknown base is refused.
func TestDecidePushTrackerStateOnlyReachesMain(t *testing.T) {
	t.Parallel()
	toMain := []Update{{Flag: " ", Src: "abc", Dst: "refs/heads/main"}}
	if d := push(toMain, []string{".trackers/z-nile/issues/c0010/c0010.md", ".trackers/next"}); !d.OK {
		t.Fatalf("tracker state to main refused: %q", d.Why)
	}
	d := push(toMain, []string{"z-nile/engine/x.luau"})
	if d.OK || !strings.Contains(d.Why, "z-nile/engine/x.luau is not tracker state") {
		t.Fatalf("code to main = %#v", d)
	}
	if !strings.HasPrefix(d.Why, "git push to main refused: ") || !strings.HasSuffix(d.Why, " (open a pull request; only ./zn publishes to main)") {
		t.Fatalf("refusal wording = %q", d.Why)
	}
	if push(toMain, []string{"z-nile/.tracker-x/a.md"}).OK {
		t.Fatal("a path beside the root passed")
	}
	if push(toMain, nil).OK {
		t.Fatal("an unknown base passed")
	}
	del := push([]Update{{Flag: "-", Src: "", Dst: "refs/heads/main"}}, []string{})
	if del.OK || del.Why != "git push would delete main" {
		t.Fatalf("deletion of main = %#v", del)
	}
	if d := push([]Update{{Flag: " ", Src: "(delete)", Dst: "refs/heads/main"}}, []string{}); d.OK || d.Why != "git push would delete main" {
		t.Fatalf("(delete) source = %#v", d)
	}
	// another branch is never main's business
	if !push([]Update{{Flag: "*", Src: "abc", Dst: "refs/heads/R0010-x"}}, []string{"src/a.luau"}).OK {
		t.Fatal("a push to another branch was refused")
	}
}

// c0117 wrapper-guards.spec: decidePush refuses a forced update of main on its own, whatever the check says (code
// review 002 F4).
func TestDecidePushRefusesAForcedUpdateOfMainWhateverTheCheckSays(t *testing.T) {
	t.Parallel()
	called := false
	d := DecidePush(PushFacts{
		Updates: []Update{{Flag: "+", Src: "refs/heads/feat", Dst: "refs/heads/main"}},
		Check:   func(string) string { called = true; return "" },
	})
	if d.OK || !strings.Contains(d.Why, "a forced update") {
		t.Fatalf("forced update = %#v", d)
	}
	if d.Why != "git push would rewrite main (a forced update): main only moves forward" {
		t.Fatalf("wording = %q", d.Why)
	}
	if called {
		t.Fatal("the check ran for a forced update")
	}
}

// c0117 wrapper.spec: splits git's own options from its command, values included.
func TestSplitGitSeparatesGlobalsCommandAndRest(t *testing.T) {
	t.Parallel()
	g, c, r := SplitGit([]string{"--git-dir", ".git", "-c", "a=b", "push", "origin"})
	if !reflect.DeepEqual(g, []string{"--git-dir", ".git", "-c", "a=b"}) || c != "push" || !reflect.DeepEqual(r, []string{"origin"}) {
		t.Fatalf("SplitGit = %q %q %q", g, c, r)
	}
	if !Plumbing["send-pack"] || !Plumbing["http-push"] || !Plumbing["receive-pack"] || len(Plumbing) != 3 {
		t.Fatalf("Plumbing = %v", Plumbing)
	}
	// an attached value takes no next word; --exec-path takes none either
	g, c, r = SplitGit([]string{"--git-dir=.git", "--exec-path", "--config-env=alias.p=ZN_P", "p", "origin", "HEAD:main"})
	if !reflect.DeepEqual(g, []string{"--git-dir=.git", "--exec-path", "--config-env=alias.p=ZN_P"}) || c != "p" || !reflect.DeepEqual(r, []string{"origin", "HEAD:main"}) {
		t.Fatalf("SplitGit attached = %q %q %q", g, c, r)
	}
	// a value option at the end takes an empty value; no command at all
	g, c, r = SplitGit([]string{"-C"})
	if !reflect.DeepEqual(g, []string{"-C", ""}) || c != "" || len(r) != 0 {
		t.Fatalf("SplitGit trailing = %q %q %q", g, c, r)
	}
}

// c0117 wrapper.spec: gh allows the skills' own commands and refuses a merge however it is spelled or aliased.
func TestDecideGHRefusesAMergeHoweverSpelledOrAliased(t *testing.T) {
	t.Parallel()
	cases := []struct {
		args    []string
		aliases map[string][]string
		ok      bool
	}{
		{[]string{"pr", "create", "--draft"}, nil, true},
		{[]string{"pr", "comment", "5", "--body", "x"}, nil, true},
		{[]string{"pr", "merge", "5"}, nil, false},
		// gh's global options are skipped and aliases expand: an allowed command stays allowed
		{[]string{"-R", "o/r", "pr", "create"}, nil, true},
		{[]string{"c", "--draft"}, map[string][]string{"c": {"pr", "create"}}, true},
		{[]string{"-R", "o/r", "pr", "merge", "5"}, nil, false},
		{[]string{"--repo=o/r", "pr", "merge", "5"}, nil, false},
		{[]string{"m", "5"}, map[string][]string{"m": {"pr", "merge"}}, false},
		{[]string{"x"}, map[string][]string{"x": {"!"}}, false},
		{[]string{"alias", "set", "m", "pr merge"}, nil, false},
		{[]string{"repo", "edit", "--default-branch", "feat"}, nil, false},
	}
	for _, c := range cases {
		if got := gh(c.args, c.aliases); got != c.ok {
			t.Errorf("gh %q (aliases %v) ok = %v, want %v", c.args, c.aliases, got, c.ok)
		}
	}
	d := DecideGH([]string{"pr", "merge", "1"}, map[string][]string{})
	if d.Why != "gh pr merge is not a dispatched agent's (the dispatcher merges; zz-rules, Dispatch)" {
		t.Fatalf("merge wording = %q", d.Why)
	}
	if d := DecideGH([]string{"pr"}, nil); d.OK || d.Why != "gh pr  is not a dispatched agent's (the dispatcher merges; zz-rules, Dispatch)" {
		t.Fatalf("pr with no subcommand = %#v", d)
	}
	if d := DecideGH([]string{"alias", "set"}, nil); d.Why != "gh alias is not a dispatched agent's (the dispatcher merges; zz-rules, Dispatch)" {
		t.Fatalf("alias wording = %q", d.Why)
	}
	for _, args := range [][]string{{}, {"--help"}, {"--version"}, {"help"}, {"-R", "o/r"}, {"--hostname=h", "-Ro/r"}} {
		if !gh(args, nil) {
			t.Errorf("gh %q refused", args)
		}
	}
	if gh([]string{""}, nil) {
		t.Error("an empty command passed")
	}
}

// The exact c0117 allow-list.
func TestGHAllowedIsTheC0117List(t *testing.T) {
	t.Parallel()
	want := map[string][]string{
		"pr":       {"create", "view", "comment", "ready", "edit", "list", "checks", "diff", "status", "close"},
		"issue":    {"view", "list", "comment"},
		"run":      {"view", "list", "watch", "rerun", "download"},
		"workflow": {"run", "view", "list"},
		"release":  {"download", "view", "list"},
		"repo":     {"view"},
		"auth":     {"status"},
		"api":      {},
	}
	if len(GHAllowed) != len(want) {
		t.Fatalf("GHAllowed has %d commands, want %d", len(GHAllowed), len(want))
	}
	for cmd, subs := range want {
		got, ok := GHAllowed[cmd]
		if !ok || len(got) != len(subs) {
			t.Fatalf("GHAllowed[%s] = %v, want %v", cmd, got, subs)
		}
		for _, s := range subs {
			if !got[s] {
				t.Fatalf("GHAllowed[%s] lacks %s", cmd, s)
			}
		}
	}
}

// c0117 wrapper.spec: gh api reads and comments pass; every other write, GraphQL mutations included, is refused.
func TestDecideGHAPIReadsAndCommentsOnly(t *testing.T) {
	t.Parallel()
	cases := []struct {
		args []string
		ok   bool
	}{
		{[]string{"api", "repos/o/r/pulls/5"}, true},
		{[]string{"api", "repos/o/r/issues/5/comments", "-f", "body=x"}, true},
		{[]string{"api", "graphql", "-f", "query={viewer{login}}"}, true},
		{[]string{"api", "graphql", "-f", "query=mutation{mergePullRequest(input:{})}"}, false},
		{[]string{"api", "-X", "PATCH", "repos/o/r/git/refs/heads/main", "-f", "sha=1"}, false},
		{[]string{"api", "-X", "PUT", "repos/o/r/contents/src/x.lua"}, false},
		{[]string{"api", "-XPUT", "repos/o/r/pulls/5/merge"}, false},
		{[]string{"api", "-X", "PATCH", "repos/o/r", "-f", "default_branch=feat"}, false},
		{[]string{"api", "--method=DELETE", "repos/o/r/issues/5/comments"}, false},
		{[]string{"api", "repos/o/r/pulls/5/comments", "-X", "post", "-f", "body=x"}, true},
		{[]string{"api", "-X", "GET", "repos/o/r/pulls/5", "-f", "per_page=1"}, true},
	}
	for _, c := range cases {
		if got := gh(c.args, nil); got != c.ok {
			t.Errorf("gh %q ok = %v, want %v", c.args, got, c.ok)
		}
	}
	if d := DecideGH([]string{"api", "graphql", "-f", "query=Mutation{x}"}, nil); d.Why != "gh api graphql mutations are refused under the dispatcher" {
		t.Fatalf("mutation wording = %q", d.Why)
	}
	if d := DecideGH([]string{"api", "-XPUT", "repos/o/r/pulls/5/merge"}, nil); d.Why != "gh api write to repos/o/r/pulls/5/merge refused: only PR and issue comments are an agent's to write" {
		t.Fatalf("write wording = %q", d.Why)
	}
}

// c0117 wrapper-guards.spec (F4 and code reviews 002 F2, 003 F3): gh api never takes an option's value for its
// endpoint, refuses an option it doesn't know, a body gh reads itself for GraphQL and a query riding in a segment.
func TestDecideGHAPIReadsItsOptions(t *testing.T) {
	t.Parallel()
	refused := []struct {
		args []string
		why  string
	}{
		// the reviewer's two forms: a merge of a branch into main behind a comment endpoint
		{[]string{"api", "--jq", "repos/o/r/issues/1/comments", "-X", "POST", "repos/o/r/merges", "-f", "base=main", "-f", "head=feat"},
			"gh api write to repos/o/r/merges refused: only PR and issue comments are an agent's to write"},
		{[]string{"api", "-H", "repos/o/r/issues/1/comments", "--method", "POST", "repos/o/r/merges"},
			"gh api write to repos/o/r/merges refused: only PR and issue comments are an agent's to write"},
		{[]string{"api", "--jq=.x", "-XPOST", "repos/o/r/merges", "-f", "base=main"},
			"gh api write to repos/o/r/merges refused: only PR and issue comments are an agent's to write"},
		{[]string{"api", "--frobnicate", "repos/o/r/issues/1/comments", "-f", "body=x"},
			"gh api option --frobnicate is not one the wrapper knows: refused (fail closed)"},
		{[]string{"api", "repos/o/r?/issues/1/comments", "-f", "body=x"},
			"gh api write to repos/o/r?/issues/1/comments refused: only PR and issue comments are an agent's to write"},
		{[]string{"api", "repos/o#/r/pulls/1/comments", "-f", "body=x"},
			"gh api write to repos/o#/r/pulls/1/comments refused: only PR and issue comments are an agent's to write"},
		{[]string{"api", "graphql", "-F", "query=@q.graphql"},
			"gh api graphql with a body gh reads itself (-F query=@q.graphql) is refused under the dispatcher: pass the query inline"},
		{[]string{"api", "graphql", "--input", "body.json"},
			"gh api graphql with a body gh reads itself (--input body.json) is refused under the dispatcher: pass the query inline"},
		{[]string{"api", "graphql", "-f", "query={viewer{login}}", "-F", "owner=@-"},
			"gh api graphql with a body gh reads itself (-F owner=@-) is refused under the dispatcher: pass the query inline"},
		{[]string{"api", "repos/o/r/pulls/1", "repos/o/r/merges"},
			"gh api with two endpoints (repos/o/r/pulls/1, repos/o/r/merges) refused"},
		{[]string{"api", "--paginate=x", "repos/o/r/pulls/1"},
			"gh api option --paginate=x is not one the wrapper knows: refused (fail closed)"},
		{[]string{"api", "-ix", "repos/o/r/pulls/1"},
			"gh api option -ix is not one the wrapper knows: refused (fail closed)"},
	}
	for _, c := range refused {
		d := DecideGH(c.args, nil)
		if d.OK || d.Why != c.why {
			t.Errorf("gh %q = %#v, want refused %q", c.args, d, c.why)
		}
	}
	passed := [][]string{
		// a read with a jq filter, and a comment, still pass
		{"api", "--jq", ".title", "repos/o/r/pulls/1"},
		{"api", "-X", "POST", "repos/o/r/issues/1/comments", "-f", "body=x"},
		// gh's own placeholders still name a comment endpoint
		{"api", "repos/{owner}/{repo}/issues/1/comments", "-f", "body=x"},
		// an inline GraphQL read still passes
		{"api", "graphql", "-f", "query={viewer{login}}"},
		{"api", "--paginate", "-i", "--silent", "repos/o/r/pulls"},
		{"api", "-", "--cache=1h"},
	}
	for _, args := range passed {
		if d := DecideGH(args, nil); !d.OK {
			t.Errorf("gh %q refused: %q", args, d.Why)
		}
	}
}

// c0117 wrapper.spec: every gh command the skills name is allowed, but the merges, which are the dispatcher's and a
// human's.
func TestDecideGHAllowsEveryCommandTheSkillsName(t *testing.T) {
	t.Parallel()
	// affected: z-nile/skills, pickman/skills
	top, err := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile("`gh ([a-z]+) ([a-z-]+)")
	seen := 0
	for _, root := range []string{"z-nile/skills", "pickman/skills"} {
		names, err := os.ReadDir(filepath.Join(top, root))
		if os.IsNotExist(err) && root == "z-nile/skills" {
			t.Skipf("no %s above the module (a copy of z-nile/go alone): the skills are read in the checkout", root)
		}
		if err != nil {
			t.Fatal(err)
		}
		for _, n := range names {
			if !n.IsDir() {
				continue
			}
			text, err := os.ReadFile(filepath.Join(top, root, n.Name(), "SKILL.md"))
			if os.IsNotExist(err) {
				continue
			}
			if err != nil {
				t.Fatal(err)
			}
			for _, m := range re.FindAllStringSubmatch(string(text), -1) {
				seen++
				if m[1] == "pr" && m[2] == "merge" {
					continue
				}
				if !gh([]string{m[1], m[2]}, nil) {
					t.Errorf("%s/%s names gh %s %s, which the wrapper refuses", root, n.Name(), m[1], m[2])
				}
			}
		}
	}
	if seen <= 5 {
		t.Fatalf("only %d gh commands found in the skills", seen)
	}
}

func TestParseGHAliases(t *testing.T) {
	t.Parallel()
	text := "co: pr checkout\n  m:  'pr merge'  \nsh: !gh pr list | head\r\nbad line\nx:\n"
	got := ParseGHAliases(text)
	want := map[string][]string{
		"co": {"pr", "checkout"},
		"m":  {"pr", "merge"},
		"sh": {"!"},
		"x":  {""},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseGHAliases = %#v, want %#v", got, want)
	}
	if gh([]string{"m", "5"}, got) || gh([]string{"sh"}, got) || gh([]string{"x"}, got) {
		t.Fatal("an alias to a merge, a shell or nothing passed")
	}
	if len(ParseGHAliases("")) != 0 {
		t.Fatal("no aliases parsed from nothing")
	}
}

func TestSplitGHSkipsGlobalsAndExpandsAnAlias(t *testing.T) {
	t.Parallel()
	words := SplitGH([]string{"--repo", "o/r", "-Ro/r", "--hostname=h", "c", "--draft"}, map[string][]string{"c": {"pr", "create"}})
	if !reflect.DeepEqual(words, []string{"pr", "create", "--draft"}) {
		t.Fatalf("SplitGH = %q", words)
	}
	aliases := map[string][]string{"c": {"pr", "create"}}
	SplitGH([]string{"c", "x"}, aliases)
	if !reflect.DeepEqual(aliases["c"], []string{"pr", "create"}) {
		t.Fatal("SplitGH changed the alias table")
	}
	if words := SplitGH([]string{"-R"}, nil); len(words) != 0 {
		t.Fatalf("SplitGH(-R) = %q", words)
	}
}
