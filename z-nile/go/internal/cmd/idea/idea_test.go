package idea

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
	"znile/internal/modelstep"
	"znile/internal/store"
)

const draft = "## Problem\n- The gate is slow.\n\n## Solution\n- Make the gate fast.\n\n## Non-goals\n- A new gate.\n"

func TestParse(t *testing.T) {
	t.Parallel()
	if d, why := ParseDraft("Sure!\n```md\n" + draft + "```\n"); d == nil || len(d.NonGoals) != 1 {
		t.Fatalf("a fenced draft: %v %q", d, why)
	}
	for text, want := range map[string]string{
		"## Solution\n- Do it now.\n":                                     "the draft has no checkable ## Problem sentence",
		"## Problem\n- It is bad.\n":                                      "the draft has no checkable ## Solution sentence",
		"## Problem\n- It is bad.\n- bad\n## Solution\n- Make it good.\n": "a line is not one checkable sentence: - bad",
		"## Problem\n- It is bad.\n\n## Solution\n- Fine.\n":              "the draft has no checkable ## Solution sentence",
	} {
		if d, why := ParseDraft(text); d != nil || why != want {
			t.Errorf("ParseDraft(%q) = %v, %q", text, d, why)
		}
	}
	for text, want := range map[string]string{
		"## Findings\nnone\n\n## Verdict\n\nApprove\n": "approve",
		"## Findings\n- no id\n\n## Verdict\nrevise\n": "",
		"## Findings\n- F1: x\n\n## Verdict\nmaybe\n":  "",
	} {
		if _, verdict := ParseReview(text); verdict != want {
			t.Errorf("ParseReview(%q) says %q, want %q", text, verdict, want)
		}
	}
	found := []Finding{{"F1", "one"}, {"F2", "two"}, {"F3", "three"}}
	open := OpenLines(found, map[string]string{"F1": "revised", "F2": "disputed: no."}, "idea-review-002")
	if want := "- idea-review-002 F2: two Answer: disputed: no.|- idea-review-002 F3: three"; strings.Join(open, "|") != want {
		t.Fatalf("open lines %q", open)
	}
	doc := Apply("---\nidea: unchallenged\n---\n\n# T\n\n## Problem\nold\n\n## Design\nkept\n", Draft{Problem: []string{"P one."}, Solution: []string{"S one."}}, open)
	for _, want := range []string{"## Problem\n- P one.\n\n## Design\nkept\n", "\n## Solution\n- S one.\n", "\n## Non-goals\nnone\n", "\n## Open to the human\n- idea-review-002 F2"} {
		if !strings.Contains(doc, want) {
			t.Errorf("the ticket lacks %q:\n%s", want, doc)
		}
	}
	if FrontKey(doc) != "unchallenged" || DesignRefusal(doc, "", "c0001") == "" || DesignRefusal("---\nid: c1\n---\n", "", "c0001") != "" {
		t.Error("design may start only when the idea was challenged")
	}
}

// challenger answers as the author or the challenger by its prompt; each call appends a line to $CALLS.
const challenger = `#!/bin/sh
[ "$1" = models ] && { echo "claude-light"; exit 0; }
say() { printf '{"type":"result","subtype":"success","result":"%s","usage":{"input_tokens":5,"output_tokens":2}}\n' "$1"; }
echo "$*" >> "$CALLS.said"
case "$*" in
*"Challenge this idea"*)
  echo challenge >> "$CALLS"; n=$(grep -c challenge "$CALLS")
  [ "$n$MIXED" = 1approve ] && { say '## Findings\n- F1: Too wide.\n\n## Verdict\napprove'; exit 0; }
  [ "$n$MIXED" = 1revise ] && { say '## Findings\nnone\n\n## Verdict\nrevise'; exit 0; }
  [ "$n" = "$BREAKS" ] && exit 1
  if [ "$n" -lt "$APPROVES" ]; then say '## Findings\n- F1: Too wide.\n- F2: Vague.\n\n## Verdict\nrevise'; else say '## Findings\nnone\n\n## Verdict\napprove'; fi ;;
*) echo author >> "$CALLS"
  say '## Problem\n- The gate is slow.\n\n## Solution\n- Make the gate fast.\n\n## Non-goals\nnone\n\n## Answers\n- F1: revised\n- F2: disputed: It is clear.' ;;
esac
`

const models = `[dispatch]
stall_seconds = 60
tool_seconds = 60
[rounds]
idea = 3
[clis.claude]
light = { model = "claude-light", effort = "low" }
[activities.idea]
max_tokens = 1000
all = "light"
[activities.idea-challenge]
max_tokens = 1000
all = "light"
[activities.design]
max_tokens = 1000
all = "light"
[activities.design-review]
max_tokens = 1000
all = "light"
[activities.raft]
max_tokens = 1000
all = "light"
[activities.raft-review]
max_tokens = 1000
all = "light"
[activities.code]
max_tokens = 1000
all = "light"
[activities.final-review]
max_tokens = 1000
all = "light"
[activities.approve]
max_tokens = 1000
all = "light"
`

func fixture(t *testing.T) (guardutil.Env, *bytes.Buffer, func(...string) int) {
	t.Helper()
	top := t.TempDir()
	write := func(rel, text string, mode os.FileMode) {
		path := filepath.Join(top, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), mode); err != nil {
			t.Fatal(err)
		}
	}
	write("z-nile/projects.toml", "[[project]]\nname = \"tool\"\nroot = \".trackers/tool\"\n", 0o644)
	write("z-nile/lib/fence.sh", "pickman_checking() { echo checking; }\n", 0o644)
	write(".models.toml", models, 0o644)
	write(".trackers/tool/issues/c0001/c0001.md", "---\nid: c0001\ntype: chore\nslug: t\nidea: unchallenged\nstatus: new-a-b-c\n---\n\n# c0001: T\n\n## Problem\nrough\n", 0o644)
	write(".trackers/tool/issues/c0001/idea-review-009.md", "old\n", 0o644)
	write(".trackers/tool/issues/c0001/idea-refute-001.md", "old\n", 0o644)
	write(".cache/bin/claude", challenger, 0o755)
	environ := gittest.Env(t, "ZN_CLI=claude", "ZN_LIVE=off", "CALLS="+filepath.Join(top, "calls"), "APPROVES=2", "BREAKS=0")
	for i, kv := range environ {
		if path, ok := strings.CutPrefix(kv, "PATH="); ok {
			environ[i] = "PATH=" + filepath.Join(top, ".cache", "bin") + ":" + path
		}
	}
	gittest.Run(t, top, environ, "init", "-q", "-b", "main")
	var out bytes.Buffer
	env := guardutil.Env{RepoRoot: top, Environ: environ, Stdout: &out, Stderr: &out}
	return env, &out, func(extra ...string) int {
		e, set := env, map[string]string{}
		for _, kv := range extra {
			name, value, _ := strings.Cut(kv, "=")
			set[name] = value
		}
		e.Environ = modelstep.WithEnv(environ, set)
		return Run(context.Background(), e, []string{"c0001"})
	}
}

func read(t *testing.T, env guardutil.Env, name string) string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(env.RepoRoot, ".trackers/tool/issues/c0001", name))
	if err != nil {
		return ""
	}
	return string(text)
}

func TestRounds(t *testing.T) {
	t.Parallel()
	env, out, run := fixture(t)
	if code := run(); code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	doc := read(t, env, "c0001.md")
	if !strings.Contains(doc, "\nidea: challenged\n") || !strings.Contains(doc, "- idea-review-001 F2: Vague. Answer: disputed: It is clear.") {
		t.Fatalf("the ticket:\n%s", doc)
	}
	if strings.Contains(doc, "F1: Too wide") {
		t.Fatal("a finding answered revised stays open")
	}
	if read(t, env, "idea-review-002.md") == "" || read(t, env, "idea-review-009.md") != "" || !strings.Contains(read(t, env, "idea-refute-001.md"), "F1: revised") {
		t.Fatal("the review files are not this run's")
	}
	if !strings.Contains(out.String(), "idea: calls 4\n") || !strings.Contains(out.String(), "idea: verdict approve;") {
		t.Fatalf("printed:\n%s", out)
	}
}

func TestNothingIsWrittenWhenARoundFails(t *testing.T) {
	t.Parallel()
	env, out, run := fixture(t)
	before := read(t, env, "c0001.md")
	if code := run("BREAKS=2", "APPROVES=9"); code != 1 {
		t.Fatalf("exit %d: %s", code, out)
	}
	if read(t, env, "c0001.md") != before || read(t, env, "idea-review-001.md") != "" || read(t, env, "idea-review-009.md") == "" {
		t.Fatal("a round that failed left files behind")
	}
}

func TestAClosedTicketStartsNothing(t *testing.T) {
	t.Parallel()
	env, out, run := fixture(t)
	item, err := store.OpenTracker(env.RepoRoot)
	if err != nil {
		t.Fatal(err)
	}
	found, err := item.Find("c0001")
	if err != nil || found == nil {
		t.Fatalf("no c0001: %v", err)
	}
	if err := item.SetFront(found.Doc, "status", "closed"); err != nil {
		t.Fatal(err)
	}
	if code := run(); code != 1 || !strings.Contains(out.String(), "c0001 is closed (won't do): nothing to write") {
		t.Fatalf("exit %d: %s", code, out)
	}
	if _, err := os.Stat(filepath.Join(env.RepoRoot, "calls")); err == nil {
		t.Fatal("the CLI was started")
	}
}

func TestOnlyACLIUnderTheCacheStartsInsideACheck(t *testing.T) {
	t.Parallel()
	env, out, run := fixture(t)
	real := filepath.Join(env.RepoRoot, "elsewhere")
	if strings.Contains(real, "/.cache/") {
		t.Skip("the temporary folder is itself under a .cache, where a CLI may start")
	}
	if err := os.Rename(filepath.Join(env.RepoRoot, ".cache", "bin"), real); err != nil {
		t.Fatal(err)
	}
	if code := run("PATH=" + real + ":/usr/bin:/bin"); code != 1 || !strings.Contains(out.String(), "inside a check run only a CLI under this checkout's .cache may start") {
		t.Fatalf("exit %d: %s", code, out)
	}
	if _, err := os.Stat(filepath.Join(env.RepoRoot, "calls")); err == nil {
		t.Fatal("the CLI was started")
	}
}

// What cannot run is refused before the CLI spends a token.
func TestRefusedBeforeACall(t *testing.T) {
	t.Parallel()
	edit := func(env guardutil.Env, old, new string) {
		path := filepath.Join(env.RepoRoot, ".models.toml")
		if err := os.WriteFile(path, []byte(strings.Replace(models, old, new, 1)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for name, c := range map[string]struct {
		id   string
		set  []string
		make func(guardutil.Env)
		want string
	}{
		"an id that is none": {id: "R0001", want: "usage: idea <id>"},
		"a missing issue":    {id: "c0099", want: "idea: c0099 is not an issue in this checkout"},
		"no CLI named":       {set: []string{"ZN_CLI="}, want: "which CLI runs idea? pass --cli <name>"},
		"a CLI without a model to challenge on": {make: func(e guardutil.Env) {
			edit(e, "[activities.idea-challenge]\nmax_tokens = 1000\nall = \"light\"", "[activities.idea-challenge]\nmax_tokens = 1000\nall = \"heavy\"")
		}, want: "idea-challenge"},
		"a CLI that no longer has the model": {set: []string{"ZN_CLI=grok"}, make: func(e guardutil.Env) {
			edit(e, "[clis.claude]", "[clis.grok]\nlight = { model = \"grok-light\", effort = \"low\" }\n[clis.claude]")
			stub := "#!/bin/sh\n[ \"$1\" = models ] && { echo '  - grok-other'; exit 0; }\necho call >> \"$CALLS\"\n"
			if err := os.WriteFile(filepath.Join(e.RepoRoot, ".cache/bin/grok"), []byte(stub), 0o755); err != nil {
				t.Fatal(err)
			}
		}, want: "idea: live model preflight failed for grok"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			env, out, run := fixture(t)
			if c.make != nil {
				c.make(env)
			}
			code := 0
			if c.id != "" {
				code = Run(context.Background(), env, []string{c.id})
			} else {
				code = run(c.set...)
			}
			if code != 1 || !strings.Contains(out.String(), c.want) {
				t.Errorf("exit %d: %s", code, out)
			}
			if _, err := os.Stat(filepath.Join(env.RepoRoot, "calls")); err == nil {
				t.Error("the CLI was started")
			}
		})
	}
}

// f0618: in the main checkout zn idea works in the ticket's stage, which is cut from origin/main: a ticket origin/main
// does not have is refused there, and no stage is left behind.
func TestMainCheckoutStagesFromOrigin(t *testing.T) {
	t.Parallel()
	c := gittest.NewCheckouts(t, map[string]string{
		"z-nile/projects.toml": "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n",
	})
	var out bytes.Buffer
	code := Run(context.Background(), guardutil.Env{RepoRoot: c.Main, Environ: c.Env, Stdout: &out, Stderr: &out}, []string{"c0010"})
	if code != 1 || !strings.Contains(out.String(), "c0010 is not in the backlog on origin/main") {
		t.Errorf("in the main checkout: exit %d, %q", code, out.String())
	}
	if _, err := os.Stat(filepath.Join(c.Main, ".cache", "plumbing", "c0010")); !os.IsNotExist(err) {
		t.Errorf("a refused stage was left behind: %v", err)
	}
}

// An approval that comes with findings, and a "revise" that comes with none, are both answered; with nothing serious open the review then ends.
func TestEveryRoundThatIsNoCleanApprovalIsAnswered(t *testing.T) {
	t.Parallel()
	const want = "author challenge author"
	for _, mixed := range []string{"approve", "revise"} {
		env, out, run := fixture(t)
		if code := run("MIXED="+mixed, "APPROVES=1"); code != 0 {
			t.Fatalf("exit %d: %s", code, out)
		}
		if calls, err := os.ReadFile(filepath.Join(env.RepoRoot, "calls")); err != nil || strings.Join(strings.Fields(string(calls)), " ") != want {
			t.Errorf("%s: the calls %q, %v; want %q", mixed, calls, err, want)
		}
	}
}

// A first round that approves leaves no answer of an earlier run behind, and --text is what the author is given.
func TestAnApprovalAtOnce(t *testing.T) {
	t.Parallel()
	env, out, _ := fixture(t)
	env.Environ = modelstep.WithEnv(env.Environ, map[string]string{"APPROVES": "1"})
	if code := Run(context.Background(), env, []string{"c0001", "--text", "only this thought"}); code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	if read(t, env, "idea-review-001.md") == "" || read(t, env, "idea-refute-001.md") != "" {
		t.Error("the files are not this run's")
	}
	if said, err := os.ReadFile(filepath.Join(env.RepoRoot, "calls.said")); err != nil || !strings.Contains(string(said), "only this thought") {
		t.Errorf("the author was told %q, %v", said, err)
	}
}

// Outside a check run a CLI may lie anywhere. A challenge by the model that wrote the text is marked so in its spend row, and no other row is.
func TestSpendRows(t *testing.T) {
	t.Parallel()
	for _, same := range []bool{true, false} {
		env, out, run := fixture(t)
		write := func(rel, text string) {
			if err := os.WriteFile(filepath.Join(env.RepoRoot, rel), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if !same {
			other := strings.Replace(models, "[activities.idea-challenge]\nmax_tokens = 1000\nall = \"light\"", "[activities.idea-challenge]\nmax_tokens = 1000\nall = \"heavy\"", 1)
			write(".models.toml", strings.Replace(other, "[clis.claude]\n", "[clis.claude]\nheavy = { model = \"claude-heavy\", effort = \"high\" }\n", 1))
		}
		write("z-nile/lib/fence.sh", "pickman_checking() { echo free; }\n")
		elsewhere := filepath.Join(env.RepoRoot, "elsewhere")
		if err := os.Rename(filepath.Join(env.RepoRoot, ".cache", "bin"), elsewhere); err != nil {
			t.Fatal(err)
		}
		if code := run("APPROVES=1", "PATH="+elsewhere+":/usr/bin:/bin"); code != 0 {
			t.Fatalf("exit %d: %s", code, out)
		}
		raw, err := os.ReadFile(filepath.Join(env.RepoRoot, ".cache", "measure.tsv"))
		if err != nil {
			t.Fatal(err)
		}
		rows := strings.Split(strings.TrimSpace(string(raw)), "\n")
		if len(rows) != 2 || strings.Contains(rows[0], "same-model") || strings.Contains(rows[1], "c0001 ok (same-model: reviewed on claude-light") != same {
			t.Errorf("the same model %v, the rows:\n%s", same, raw)
		}
	}
}

func TestIdeaQuotaFallback(t *testing.T) {
	t.Parallel()
	env, out, _ := fixture(t)
	const multi = `[dispatch]
stall_seconds = 60
tool_seconds = 60
[rounds]
idea = 1
[clis.claude]
xlight = { model = "claude-haiku-5-5", effort = "low" }
light = { model = "claude-sonnet-5-5", effort = "medium" }
[clis.agy]
xlight = { model = "gemini-4-hydrogen-medium" }
light = { model = "gemini-4-neon-medium" }
[activities.idea]
max_tokens = 1000
all = "xlight"
[activities.idea-challenge]
max_tokens = 1000
all = "light"
[activities.design]
max_tokens = 1000
all = "light"
[activities.design-review]
max_tokens = 1000
all = "light"
[activities.raft]
max_tokens = 1000
all = "light"
[activities.raft-review]
max_tokens = 1000
all = "light"
[activities.code]
max_tokens = 1000
all = "light"
[activities.final-review]
max_tokens = 1000
all = "light"
[activities.approve]
max_tokens = 1000
all = "light"
`
	if err := os.WriteFile(filepath.Join(env.RepoRoot, ".models.toml"), []byte(multi), 0o644); err != nil {
		t.Fatal(err)
	}
	agyStub := "#!/bin/sh\nif [ \"$1\" = models ]; then printf 'gemini-4-hydrogen-medium\\tH\\ngemini-4-neon-medium\\tN\\n'; exit 0; fi\necho agy >> \"$CALLS\"\necho 'Error: rate limit exceeded' >&2\nexit 1\n"
	if err := os.WriteFile(filepath.Join(env.RepoRoot, ".cache/bin/agy"), []byte(agyStub), 0o755); err != nil {
		t.Fatal(err)
	}
	env.Environ = modelstep.WithEnv(env.Environ, map[string]string{"ZN_CLI": "agy", "APPROVES": "1"})
	if code := Run(context.Background(), env, []string{"c0001"}); code != 0 {
		t.Fatalf("idea quota fallback exited %d: %s", code, out.String())
	}
	calls, err := os.ReadFile(filepath.Join(env.RepoRoot, "calls"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(calls), "agy") || !strings.Contains(string(calls), "author") {
		t.Fatalf("expected agy then claude author fallback, got:\n%s", string(calls))
	}
}

func TestIdeaQuotaFallbackSubstitutionGuess(t *testing.T) {
	t.Parallel()
	const subModels = `[dispatch]
stall_seconds = 60
tool_seconds = 60
[rounds]
idea = 1
[clis.claude]
xlight = { model = "claude-haiku-5-5", effort = "low" }
light = { model = "claude-sonnet-5-5", effort = "medium" }
heavy = { model = "claude-opus-5-5", effort = "high" }
[clis.grok]
xlight = { model = "grok-4.7" }
light = { model = "grok-4.7", effort = "high" }
[activities.idea]
max_tokens = 1000
all = "heavy"
[activities.idea-challenge]
max_tokens = 1000
all = "light"
[activities.design]
max_tokens = 1000
all = "light"
[activities.design-review]
max_tokens = 1000
all = "light"
[activities.raft]
max_tokens = 1000
all = "light"
[activities.raft-review]
max_tokens = 1000
all = "light"
[activities.code]
max_tokens = 1000
all = "light"
[activities.final-review]
max_tokens = 1000
all = "light"
[activities.approve]
max_tokens = 1000
all = "light"
`
	consent := "# model consent\nwhen\twho\tcli\tkind\tneeded\tstand-in\tanswer\n2026-12-27T09:00:00Z\tT\tgrok\twriting\theavy\tgrok-4.7-high\tyes\n"

	// 1. Substituted grok hits quota and falls back to unsubstituted claude: spend row keeps substitution note, guesses.md is NOT written.
	env1, out1, _ := fixture(t)
	if err := os.WriteFile(filepath.Join(env1.RepoRoot, ".models.toml"), []byte(subModels), 0o644); err != nil {
		t.Fatal(err)
	}
	consentPath1 := filepath.Join(env1.RepoRoot, guardutil.ConsentFile)
	if err := os.MkdirAll(filepath.Dir(consentPath1), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(consentPath1, []byte(consent), 0o644); err != nil {
		t.Fatal(err)
	}
	gitEnv1 := gittest.Env(t, "GIT_AUTHOR_NAME=T", "GIT_AUTHOR_EMAIL=t@example.invalid", "GIT_COMMITTER_NAME=T", "GIT_COMMITTER_EMAIL=t@example.invalid")
	gittest.Run(t, env1.RepoRoot, gitEnv1, "add", "-A")
	gittest.Run(t, env1.RepoRoot, gitEnv1, "commit", "-q", "-m", "add consent")
	gittest.Run(t, env1.RepoRoot, gitEnv1, "update-ref", "refs/remotes/origin/main", "HEAD")
	grokQuota := "#!/bin/sh\nif [ \"$1\" = models ]; then printf '  - grok-4.7\\n'; exit 0; fi\necho 'Error: rate limit exceeded' >&2\nexit 1\n"
	if err := os.WriteFile(filepath.Join(env1.RepoRoot, ".cache/bin/grok"), []byte(grokQuota), 0o755); err != nil {
		t.Fatal(err)
	}
	env1.Environ = modelstep.WithEnv(env1.Environ, map[string]string{"ZN_CLI": "grok", "APPROVES": "1"})
	if code := Run(context.Background(), env1, []string{"c0001"}); code != 0 {
		t.Fatalf("substituted quota fallback exited %d: %s", code, out1.String())
	}
	gPath1 := filepath.Join(env1.RepoRoot, ".trackers/tool/issues/c0001/guesses.md")
	if raw, err := os.ReadFile(gPath1); err == nil && strings.Contains(string(raw), "substituted heavy") {
		t.Fatalf("failed quota attempt must not write substitution guess, got:\n%s", string(raw))
	}
	bufRaw, err := os.ReadFile(filepath.Join(env1.RepoRoot, ".cache", "measure.tsv"))
	if err != nil || !strings.Contains(string(bufRaw), "(substituted: grok-4.7-high for heavy via light)") {
		t.Fatalf("expected substitution note on failed spend buffer row, err=%v buf=%q", err, string(bufRaw))
	}

	// 2. Succeeding substituted grok writes the substitution guess to guesses.md.
	env2, out2, _ := fixture(t)
	if err := os.WriteFile(filepath.Join(env2.RepoRoot, ".models.toml"), []byte(subModels), 0o644); err != nil {
		t.Fatal(err)
	}
	consentPath2 := filepath.Join(env2.RepoRoot, guardutil.ConsentFile)
	if err := os.MkdirAll(filepath.Dir(consentPath2), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(consentPath2, []byte(consent), 0o644); err != nil {
		t.Fatal(err)
	}
	gitEnv2 := gittest.Env(t, "GIT_AUTHOR_NAME=T", "GIT_AUTHOR_EMAIL=t@example.invalid", "GIT_COMMITTER_NAME=T", "GIT_COMMITTER_EMAIL=t@example.invalid")
	gittest.Run(t, env2.RepoRoot, gitEnv2, "add", "-A")
	gittest.Run(t, env2.RepoRoot, gitEnv2, "commit", "-q", "-m", "add consent")
	gittest.Run(t, env2.RepoRoot, gitEnv2, "update-ref", "refs/remotes/origin/main", "HEAD")
	grokOK := "#!/bin/sh\nif [ \"$1\" = models ]; then printf '  - grok-4.7\\n'; exit 0; fi\ncase \"$*\" in\n*\"Challenge this idea\"*) printf '## Findings\\nnone\\n\\n## Verdict\\napprove\\n{\"type\":\"end\",\"usage\":{\"input_tokens\":5,\"output_tokens\":2}}\\n' ;;\n*) printf '## Problem\\n- The gate is slow.\\n\\n## Solution\\n- Make the gate fast.\\n\\n## Non-goals\\nnone\\n{\"type\":\"end\",\"usage\":{\"input_tokens\":5,\"output_tokens\":2}}\\n' ;;\nesac\n"
	if err := os.WriteFile(filepath.Join(env2.RepoRoot, ".cache/bin/grok"), []byte(grokOK), 0o755); err != nil {
		t.Fatal(err)
	}
	env2.Environ = modelstep.WithEnv(env2.Environ, map[string]string{"ZN_CLI": "grok", "APPROVES": "1"})
	if code := Run(context.Background(), env2, []string{"c0001"}); code != 0 {
		t.Fatalf("substituted success exited %d: %s", code, out2.String())
	}
	gRaw2, err := os.ReadFile(filepath.Join(env2.RepoRoot, ".trackers/tool/issues/c0001/guesses.md"))
	if err != nil || !strings.Contains(string(gRaw2), "substituted heavy via light (grok-4.7-high)") {
		t.Fatalf("expected substitution guess on success, err=%v got=%q out=%q", err, string(gRaw2), out2.String())
	}
}

func TestIdeaChallengeFallbackPrefersNonSameModel(t *testing.T) {
	t.Parallel()
	env, out, _ := fixture(t)
	// agy drafts on claude-sonnet-5-5-medium; on challenge quota, siblings in CLIS order are
	// claude (claude-sonnet-5-5, SAME family as author) and grok (grok-4.7, DIFFERENT family).
	// Rule 1.2 must pick grok before claude.
	const multi = `[dispatch]
stall_seconds = 60
tool_seconds = 60
[rounds]
idea = 1
[clis.claude]
xlight = { model = "claude-haiku-5-5", effort = "low" }
light = { model = "claude-sonnet-5-5", effort = "medium" }
[clis.grok]
light = { model = "grok-4.7", effort = "high" }
[clis.agy]
xlight = { model = "claude-sonnet-5-5-medium" }
light = { model = "gemini-4-neon-medium" }
[activities.idea]
max_tokens = 1000
all = "xlight"
[activities.idea-challenge]
max_tokens = 1000
all = "light"
[activities.design]
max_tokens = 1000
all = "light"
[activities.design-review]
max_tokens = 1000
all = "light"
[activities.raft]
max_tokens = 1000
all = "light"
[activities.raft-review]
max_tokens = 1000
all = "light"
[activities.code]
max_tokens = 1000
all = "light"
[activities.final-review]
max_tokens = 1000
all = "light"
[activities.approve]
max_tokens = 1000
all = "light"
`
	if err := os.WriteFile(filepath.Join(env.RepoRoot, ".models.toml"), []byte(multi), 0o644); err != nil {
		t.Fatal(err)
	}
	agyStub := `#!/bin/sh
if [ "$1" = models ]; then printf 'claude-sonnet-5-5-medium\tS\ngemini-4-neon-medium\tN\n'; exit 0; fi
case "$*" in
*"Challenge this idea"*)
  echo agy-challenge >> "$CALLS"
  echo 'Error: rate limit exceeded' >&2
  exit 1 ;;
*)
  echo agy-draft >> "$CALLS"
  printf '{"event":"result","result":{"status":"SUCCESS","response":"## Problem\\n- The gate is slow.\\n\\n## Solution\\n- Make the gate fast.\\n\\n## Non-goals\\n- A new gate.","usage":{"input_tokens":10,"output_tokens":4,"total_tokens":14}}}\n' ;;
esac
`
	grokStub := `#!/bin/sh
if [ "$1" = models ]; then printf 'Available models:\n  - grok-4.7\n'; exit 0; fi
echo grok-challenge >> "$CALLS"
printf '## Findings\nnone\n\n## Verdict\napprove\n'
printf '{"type":"result","subtype":"success","is_error":false,"usage":{"inputTokens":8,"outputTokens":3}}\n'
`
	if err := os.WriteFile(filepath.Join(env.RepoRoot, ".cache/bin/agy"), []byte(agyStub), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(env.RepoRoot, ".cache/bin/grok"), []byte(grokStub), 0o755); err != nil {
		t.Fatal(err)
	}
	env.Environ = modelstep.WithEnv(env.Environ, map[string]string{"ZN_CLI": "agy", "APPROVES": "1"})
	if code := Run(context.Background(), env, []string{"c0001"}); code != 0 {
		t.Fatalf("idea challenge non-same-model fallback exited %d: %s", code, out.String())
	}
	calls, err := os.ReadFile(filepath.Join(env.RepoRoot, "calls"))
	if err != nil {
		t.Fatal(err)
	}
	got := string(calls)
	if !strings.Contains(got, "agy-draft") || !strings.Contains(got, "agy-challenge") || !strings.Contains(got, "grok-challenge") {
		t.Fatalf("expected agy-draft -> agy-challenge -> grok-challenge, got:\n%s", got)
	}
	for _, line := range strings.Split(strings.TrimSpace(got), "\n") {
		if line == "challenge" || line == "author" {
			t.Fatalf("same-model claude was called before non-same-model grok:\n%s", got)
		}
	}
}

func TestIdeaPrintsTributarySiblingHint(t *testing.T) {
	t.Parallel()
	// Worktree mode: target c0001 and sibling f0002 share tributary: velocity; done f0003 is excluded.
	env, out, _ := fixture(t)
	origin := filepath.Join(t.TempDir(), "origin.git")
	gittest.Run(t, env.RepoRoot, env.Environ, "init", "-q", "--bare", "-b", "main", origin)
	gittest.Run(t, env.RepoRoot, env.Environ, "init", "-q", "-b", "main")
	gittest.Run(t, env.RepoRoot, env.Environ, "remote", "add", "origin", origin)
	write := func(rel, body string) {
		t.Helper()
		p := filepath.Join(env.RepoRoot, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	target := "---\nid: c0001\ntype: chore\ntitle: Target\nslug: target\ntributary: velocity\n---\n\n# c0001\n\n## Problem\n- Slow.\n"
	write(".trackers/tool/issues/c0001/c0001.md", target)
	write(".trackers/tool/issues/f0002/f0002.md", "---\nid: f0002\ntype: feature\ntitle: Sibling\nslug: sibling\ntributary: velocity\nstatus: new-quiet-copper-falcon\n---\n\n# f0002\n")
	write(".trackers/tool/issues/done/f0003/f0003.md", "---\nid: f0003\ntype: feature\ntitle: Done\nslug: done\ntributary: velocity\nstatus: done\n---\n\n# f0003\n")
	gittest.Run(t, env.RepoRoot, env.Environ, "add", "-A")
	gittest.Run(t, env.RepoRoot, env.Environ, "commit", "-qm", "seed tributary siblings")
	gittest.Run(t, env.RepoRoot, env.Environ, "push", "-q", "-u", "origin", "main")

	// Worktree run prints sibling f0002 and omits done f0003.
	if code := Run(context.Background(), env, []string{"c0001"}); code != 0 {
		t.Fatalf("worktree idea exited %d: %s", code, out.String())
	}
	gotWT := out.String()
	if !strings.Contains(gotWT, "open backlog siblings in tributary velocity: f0002") || strings.Contains(gotWT, "f0003") {
		t.Fatalf("worktree idea unexpected hint:\n%s", gotWT)
	}

	// Staged run (--stage) also reads full RepoRoot (not just the single-item stage) and prints f0002.
	out.Reset()
	if code := Run(context.Background(), env, []string{"c0001", "--stage"}); code != 0 {
		t.Fatalf("staged idea exited %d: %s", code, out.String())
	}
	gotStaged := out.String()
	if !strings.Contains(gotStaged, "open backlog siblings in tributary velocity: f0002") || strings.Contains(gotStaged, "f0003") {
		t.Fatalf("staged idea unexpected hint:\n%s", gotStaged)
	}
}

func TestPreservedProblemLines(t *testing.T) {
	t.Parallel()
	doc := strings.Join([]string{
		"---",
		"id: c0001",
		"---",
		"",
		"## Problem",
		"- Normal bullet.",
		`Decided with the user (2026-11-08): "Commands refuse".`,
		`- **Decided:** Keep it plain`,
		`Scope decision (user, 2026-11-10): "Keep the CLI name"`,
		`* Carried from c0261 (Model tiers), retired on 2026-11-12.`,
		`carried-from c0100`,
		`Decided with the user (2026-11-08): "Commands refuse".`,
		"```md",
		`Decided with the user (2020-01-01): "Ignore fenced backticks".`,
		"```",
		"~~~",
		`Scope decision (user, 2020-01-02): "Ignore fenced tildes"`,
		"~~~",
		"## Solution",
		`Decided with the user (2026-11-09): "Outside Problem".`,
		"",
	}, "\n")
	got := PreservedProblemLines(doc)
	want := []string{
		`Decided with the user (2026-11-08): "Commands refuse".`,
		`- **Decided:** Keep it plain`,
		`Scope decision (user, 2026-11-10): "Keep the CLI name"`,
		`* Carried from c0261 (Model tiers), retired on 2026-11-12.`,
		`carried-from c0100`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("PreservedProblemLines:\ngot:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestMissingPreservedLines(t *testing.T) {
	t.Parallel()
	req := []string{
		`Decided with the user (2026-11-08): "Commands refuse".`,
		`Scope decision (user, 2026-11-10): "Keep the CLI name"`,
		`Carried from c0261.`,
	}
	problemBody := strings.Join([]string{
		"- Rewritten.",
		`Decided with the user (2026-11-08): "Commands refuse".`,
		"```md",
		`Carried from c0261.`,
		"```",
	}, "\n")
	got := MissingPreservedLines(req, problemBody)
	want := []string{
		`Scope decision (user, 2026-11-10): "Keep the CLI name"`,
		`Carried from c0261.`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("MissingPreservedLines:\ngot:  %v\nwant: %v", got, want)
	}
}

func TestParseDraftPreservingAndPrompts(t *testing.T) {
	t.Parallel()
	if got := AuthorPromptWithPreserved("rough", nil); got != AuthorPrompt("rough") {
		t.Errorf("AuthorPromptWithPreserved(empty) changed prompt")
	}
	findings := []Finding{{"F1", "Clarify."}}
	if got := AnswerPromptWithPreserved("rough", findings, nil); got != AnswerPrompt("rough", findings) {
		t.Errorf("AnswerPromptWithPreserved(empty) changed prompt")
	}
	scope := `Scope decision (user, 2026-11-10): "Keep the CLI name"`
	decided := `Decided with the user (2026-11-08): "Commands refuse".`
	preserved := []string{decided, scope}

	for name, got := range map[string]string{
		"author": AuthorPromptWithPreserved("rough", preserved),
		"answer": AnswerPromptWithPreserved("rough", findings, preserved),
	} {
		for _, want := range preserved {
			if !strings.Contains(got, want) {
				t.Errorf("%s prompt missing %q:\n%s", name, want, got)
			}
		}
	}

	okText := strings.Join([]string{
		"## Problem",
		"- The gate is slow.",
		decided,
		scope,
		"",
		"## Solution",
		"- Make the gate fast.",
		"",
		"## Non-goals",
		"- A new gate.",
	}, "\n")
	d, why := ParseDraftPreserving(okText, preserved)
	if d == nil || why != "" {
		t.Fatalf("ParseDraftPreserving failed: %q", why)
	}
	applied := Apply("---\nidea: unchallenged\n---\n\n## Problem\nold\n\n## Solution\nold\n", *d, nil)
	for _, want := range []string{"\n- The gate is slow.\n", "\n" + decided + "\n", "\n" + scope + "\n"} {
		if !strings.Contains(applied, want) {
			t.Errorf("Apply missing %q:\n%s", want, applied)
		}
	}

	movedText := strings.Join([]string{
		"## Problem",
		"- The gate is slow.",
		scope,
		"",
		"## Solution",
		"- Make the gate fast.",
		decided,
		"",
		"## Non-goals",
		"none",
	}, "\n")
	if d2, why2 := ParseDraftPreserving(movedText, preserved); d2 != nil || !strings.Contains(why2, decided) || !strings.Contains(why2, "## Problem") {
		t.Fatalf("expected dropped-line refusal naming %q and ## Problem, got d=%v why=%q", decided, d2, why2)
	}
}

func TestIdeaPreservesProblemLinesEndToEnd(t *testing.T) {
	t.Parallel()
	const (
		decided = `Decided with the user (2026-11-08): "Commands refuse".`
		scope   = `Scope decision (user, 2026-11-10): "Keep the CLI name"`
		carried = `Carried from c0261 (Model tiers), retired on 2026-11-12.`
	)
	setup := func(t *testing.T, script string) (guardutil.Env, *bytes.Buffer, func(...string) int) {
		t.Helper()
		env, out, run := fixture(t)
		doc := strings.Join([]string{
			"---",
			"id: c0001",
			"type: chore",
			"slug: t",
			"idea: unchallenged",
			"status: new-a-b-c",
			"---",
			"",
			"# c0001: T",
			"",
			"## Problem",
			"- Rough bullet.",
			decided,
			scope,
			carried,
			"```md",
			`Decided with the user (2020-01-01): "Ignore fenced".`,
			"```",
			"",
			"## Solution",
			"- Old.",
			"",
			"## Non-goals",
			"none",
			"",
		}, "\n")
		if err := os.WriteFile(filepath.Join(env.RepoRoot, ".trackers/tool/issues/c0001/c0001.md"), []byte(doc), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(env.RepoRoot, ".cache/bin/claude"), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		return env, out, run
	}

	t.Run("with_text_keeps_lines", func(t *testing.T) {
		t.Parallel()
		script := `#!/bin/sh
[ "$1" = models ] && { echo "claude-light"; exit 0; }
say() { printf '{"type":"result","subtype":"success","result":"%s","usage":{"input_tokens":5,"output_tokens":2}}\n' "$1"; }
echo "$*" >> "$CALLS.said"
case "$*" in
*"Challenge this idea"*) say '## Findings\nnone\n\n## Verdict\napprove' ;;
*) say '## Problem\n- The gate is slow.\nDecided with the user (2026-11-08): \"Commands refuse\".\nScope decision (user, 2026-11-10): \"Keep the CLI name\"\nCarried from c0261 (Model tiers), retired on 2026-11-12.\n\n## Solution\n- Make it fast.\n\n## Non-goals\nnone' ;;
esac
`
		env, out, _ := setup(t, script)
		if code := Run(context.Background(), env, []string{"c0001", "--text", "short rough text"}); code != 0 {
			t.Fatalf("exit %d: %s", code, out.String())
		}
		doc := read(t, env, "c0001.md")
		prob, _ := section(led(doc), "Problem")
		for _, want := range []string{decided, scope, carried} {
			if !strings.Contains("\n"+prob, "\n"+want+"\n") {
				t.Errorf("## Problem missing %q:\n%s", want, prob)
			}
		}
		if strings.Contains(prob, "Ignore fenced") {
			t.Errorf("## Problem kept fenced line:\n%s", prob)
		}
	})

	t.Run("dropped_in_solution_fails_without_writing", func(t *testing.T) {
		t.Parallel()
		script := `#!/bin/sh
[ "$1" = models ] && { echo "claude-light"; exit 0; }
printf '{"type":"result","subtype":"success","result":"%s","usage":{"input_tokens":5,"output_tokens":2}}\n' '## Problem\n- The gate is slow.\nScope decision (user, 2026-11-10): \"Keep the CLI name\"\nCarried from c0261 (Model tiers), retired on 2026-11-12.\n\n## Solution\n- Make it fast.\nDecided with the user (2026-11-08): \"Commands refuse\".\n\n## Non-goals\nnone'
`
		env, out, run := setup(t, script)
		before := read(t, env, "c0001.md")
		if code := run(); code != 1 || !strings.Contains(out.String(), decided) || !strings.Contains(out.String(), "Problem") {
			t.Fatalf("exit %d: %s", code, out.String())
		}
		if read(t, env, "c0001.md") != before {
			t.Fatal("document changed on failure")
		}
	})

	t.Run("dropped_in_revision_fails_without_writing", func(t *testing.T) {
		t.Parallel()
		script := `#!/bin/sh
[ "$1" = models ] && { echo "claude-light"; exit 0; }
say() { printf '{"type":"result","subtype":"success","result":"%s","usage":{"input_tokens":5,"output_tokens":2}}\n' "$1"; }
case "$*" in
*"Challenge this idea"*) say '## Findings\n- F1: Clarify.\n\n## Verdict\nrevise' ;;
*"Revise the idea"*) say '## Problem\n- Revised problem sentence.\nDecided with the user (2026-11-08): \"Commands refuse\".\nScope decision (user, 2026-11-10): \"Keep the CLI name\"\n\n## Solution\n- Make it fast.\n\n## Non-goals\nnone\n\n## Answers\n- F1: revised' ;;
*) say '## Problem\n- The gate is slow.\nDecided with the user (2026-11-08): \"Commands refuse\".\nScope decision (user, 2026-11-10): \"Keep the CLI name\"\nCarried from c0261 (Model tiers), retired on 2026-11-12.\n\n## Solution\n- Make it fast.\n\n## Non-goals\nnone' ;;
esac
`
		env, out, run := setup(t, script)
		before := read(t, env, "c0001.md")
		if code := run(); code != 1 || !strings.Contains(out.String(), carried) || !strings.Contains(out.String(), "Problem") {
			t.Fatalf("exit %d: %s", code, out.String())
		}
		if read(t, env, "c0001.md") != before {
			t.Fatal("document changed on failed revision")
		}
	})
}

func TestIdeaRefusalAndSchemaFailureNoFallback(t *testing.T) {
	t.Parallel()
	const multi = `[dispatch]
stall_seconds = 60
tool_seconds = 60
[rounds]
idea = 1
[clis.claude]
xlight = { model = "claude-haiku-5-5", effort = "low" }
light = { model = "claude-sonnet-5-6", effort = "medium" }
[clis.agy]
xlight = { model = "gemini-4-hydrogen-medium" }
light = { model = "gemini-4-neon-medium" }
[activities.idea]
max_tokens = 1000
all = "xlight"
[activities.idea-challenge]
max_tokens = 1000
all = "light"
[activities.design]
max_tokens = 1000
all = "light"
[activities.design-review]
max_tokens = 1000
all = "light"
[activities.raft]
max_tokens = 1000
all = "light"
[activities.raft-review]
max_tokens = 1000
all = "light"
[activities.code]
max_tokens = 1000
all = "light"
[activities.final-review]
max_tokens = 1000
all = "light"
[activities.approve]
max_tokens = 1000
all = "light"
`
	for _, tc := range []struct {
		name       string
		script     string
		wantCode   int
		wantClaude int
		wantOut    string
	}{
		{
			name:       "refusal",
			script:     "#!/bin/sh\n[ \"$1\" = models ] && { echo \"claude-haiku-5-5\"; exit 0; }\necho claude >> \"$CALLS\"\nprintf '{\"type\":\"result\",\"subtype\":\"success\",\"is_error\":false,\"stop_reason\":\"refusal\",\"result\":\"stopped\"}\\n'\n",
			wantCode:   1,
			wantClaude: 1,
			wantOut:    "refusal",
		},
		{
			name:       "persistent schema_enforcement_failed",
			script:     "#!/bin/sh\n[ \"$1\" = models ] && { echo \"claude-haiku-5-5\"; exit 0; }\necho claude >> \"$CALLS\"\nprintf '{\"type\":\"result\",\"subtype\":\"success\",\"is_error\":false,\"stop_reason\":\"schema_enforcement_failed\",\"result\":\"bad\"}\\n'\n",
			wantCode:   1,
			wantClaude: 2,
			wantOut:    "schema_enforcement_failed",
		},
		{
			name: "schema_enforcement_failed then ok",
			script: `#!/bin/sh
[ "$1" = models ] && { echo "claude-haiku-5-5"; exit 0; }
echo claude >> "$CALLS"
n=$(grep -c '^claude$' "$CALLS")
case "$*" in
*"Challenge this idea"*)
  printf '{"type":"result","subtype":"success","result":"## Findings\\nnone\\n\\n## Verdict\\napprove","usage":{"input_tokens":5,"output_tokens":2}}\n' ;;
*)
  if [ "$n" = "1" ]; then
    printf '{"type":"result","subtype":"success","is_error":false,"stop_reason":"schema_enforcement_failed","result":"bad"}\n'
  else
    printf '{"type":"result","subtype":"success","result":"## Problem\\n- The gate is slow.\\n\\n## Solution\\n- Make the gate fast.\\n\\n## Non-goals\\nnone","usage":{"input_tokens":5,"output_tokens":2}}\n'
  fi ;;
esac
`,
			wantCode:   0,
			wantClaude: 3, // 1 failed author + 1 ok author + 1 approve challenge
			wantOut:    "verdict approve",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			env, out, run := fixture(t)
			if err := os.WriteFile(filepath.Join(env.RepoRoot, ".models.toml"), []byte(multi), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(env.RepoRoot, ".cache/bin/claude"), []byte(tc.script), 0o755); err != nil {
				t.Fatal(err)
			}
			agyStub := "#!/bin/sh\nif [ \"$1\" = models ]; then printf 'gemini-4-hydrogen-medium\\tH\\ngemini-4-neon-medium\\tN\\n'; exit 0; fi\necho agy >> \"$CALLS\"\nprintf '{\"type\":\"event\"}\\n'\n"
			if err := os.WriteFile(filepath.Join(env.RepoRoot, ".cache/bin/agy"), []byte(agyStub), 0o755); err != nil {
				t.Fatal(err)
			}
			if code := run("APPROVES=1"); code != tc.wantCode {
				t.Fatalf("idea(%s) exit %d, want %d:\n%s", tc.name, code, tc.wantCode, out.String())
			}
			raw, err := os.ReadFile(filepath.Join(env.RepoRoot, "calls"))
			if err != nil {
				t.Fatal(err)
			}
			var claudeCalls, agyCalls int
			for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
				switch line {
				case "claude":
					claudeCalls++
				case "agy":
					agyCalls++
				}
			}
			if agyCalls != 0 {
				t.Fatalf("idea(%s) fell back to agy (%d calls); calls:\n%s", tc.name, agyCalls, string(raw))
			}
			if claudeCalls != tc.wantClaude {
				t.Fatalf("idea(%s) claude calls = %d, want %d", tc.name, claudeCalls, tc.wantClaude)
			}
			if !strings.Contains(out.String(), tc.wantOut) {
				t.Fatalf("idea(%s) output missing %q:\n%s", tc.name, tc.wantOut, out.String())
			}
		})
	}
}

func TestIdeaFallthroughEmptyGlobal(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	env := gittest.Env(t)
	origin := filepath.Join(base, "origin.git")
	main := filepath.Join(base, "main")
	wt := filepath.Join(base, "wt")
	gittest.Run(t, base, env, "init", "-q", "--bare", "-b", "main", origin)
	gittest.Run(t, base, env, "init", "-q", "-b", "main", main)
	gittest.Run(t, main, env, "remote", "add", "origin", origin)
	writeFile := func(rel, body string) {
		p := filepath.Join(main, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeFile("z-nile/projects.toml", "[[project]]\nname = \"demo\"\nroot = \".trackers/demo\"\n")
	writeFile(".models.toml", strings.Replace(models, "[dispatch]\n", "[dispatch]\nfallbacks = []\n", 1)+"[clis.agy]\nlight = { model = \"gemini-4-neon-medium\" }\n")
	writeFile(".trackers/demo/issues/c0010/c0010.md", "---\nid: c0010\ntype: chore\ntitle: Idea empty\nslug: idea-empty\nidea: unchallenged\nstatus: new-a-b-c\n---\n\n# c0010\n\n## Problem\n- Old.\n\n## Solution\n- Old.\n\n## Non-goals\nnone\n\n## Open to the human\nnone\n")
	gittest.Run(t, main, env, "add", "-A")
	gittest.Run(t, main, env, "commit", "-q", "-m", "seed")
	gittest.Run(t, main, env, "push", "-q", "-u", "origin", "main")
	gittest.Run(t, main, env, "worktree", "add", "-q", "-b", "capture-idea", wt, "origin/main")

	bin := filepath.Join(wt, ".cache", "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	callsFile := filepath.Join(wt, ".cache", "calls.log")
	if err := os.WriteFile(filepath.Join(bin, "agy"), []byte("#!/bin/sh\nif [ \"$1\" = models ]; then printf 'gemini-4-neon-medium\\tN\\n'; exit 0; fi\necho agy >> \"$CALLS\"\necho 'Error: rate limit exceeded' >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\necho claude >> \"$CALLS\"\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	var out, errBuf bytes.Buffer
	runEnv := modelstep.WithEnv(env, map[string]string{"PATH": bin + ":/usr/bin:/bin", "CALLS": callsFile})
	code := Run(context.Background(), guardutil.Env{RepoRoot: wt, Environ: runEnv, Stdout: &out, Stderr: &errBuf}, []string{"c0010", "--text", "speed up", "--cli", "agy"})
	rawCalls, _ := os.ReadFile(callsFile)
	if code == 0 || strings.TrimSpace(string(rawCalls)) != "agy" {
		t.Fatalf("empty global fallbacks: code=%d calls=%q stderr=%s", code, string(rawCalls), errBuf.String())
	}
}
