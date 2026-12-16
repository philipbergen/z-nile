package f0533_acceptance_test

// AC5 and AC6: the contradiction model step through a fake claude: the pairs, the seed, the bound, the folder it sees, the scan
// of its tool calls, and the skip line.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const pairsAnswer = "### C1\nA: AGENTS.md:9\nB: z-nile/skills/zz-demo/SKILL.md:2\nWhy: one says per raft, the other per layer.\n" +
	"```diff\n-Every reviewer runs once per layer.\n+Every reviewer runs once per raft.\n```\n\n" +
	"### C2\nA: z-nile/README.md:3\nB: z-nile/README.md:2\nWhy: the seeded pair.\n```diff\n-a\n+b\n```\n\n" +
	"### C3\nA: AGENTS.md:99\nB: z-nile/README.md:1\nWhy: BOGUS-PAIR past the end of AGENTS.md.\n```diff\n-c\n+d\n```\n"

// contradictions is the report's Contradictions subsection.
func contradictions(report string) string {
	sec := section(report, "Doc audit")
	i := strings.Index(sec, "### Contradictions\n")
	if i < 0 {
		return ""
	}
	return sec[i:]
}

func TestF0533ContradictionPairsAndSeed(t *testing.T) {
	f := newFixture(t)
	f.fakeClaude(stream(pairsAnswer))
	c := contradictions(f.mustDream(nil, "--cli", "claude"))
	for _, want := range []string{
		"Model: claude claude-sonnet-5-5 medium (light review alias), cap 1000000 tokens, used ",
		"\nSeed: found\n",
		"- `AGENTS.md:9`: Every reviewer runs once per raft.",
		"- `z-nile/skills/zz-demo/SKILL.md:2`: Every reviewer runs once per layer.",
		"Why: one says per raft, the other per layer.",
		"    +Every reviewer runs once per raft.",
	} {
		if !strings.Contains(c, want) {
			t.Errorf("Contradictions lacks %q:\n%s", want, c)
		}
	}
	for _, never := range []string{"z-nile/README.md:3", "the seeded pair", "BOGUS-PAIR", "AGENTS.md:99"} {
		if strings.Contains(c, never) {
			t.Errorf("Contradictions lists %q (the seed's pair, or a pair naming no doc line):\n%s", never, c)
		}
	}
	if strings.Count(c, "#### C") != 1 {
		t.Errorf("Contradictions holds other than the one real pair:\n%s", c)
	}
	calls := f.claudeCalls()
	if len(calls) != 1 {
		t.Fatalf("the fake claude ran %d times, want one bounded call", len(calls))
	}
	if got := strings.TrimSpace(logged(t, filepath.Join(calls[0], "model"))); got != "claude-sonnet-5-5" {
		t.Errorf("the model step ran on %q, want the light review alias's claude-sonnet-5-5", got)
	}
}

func TestF0533SeedMissed(t *testing.T) {
	f := newFixture(t)
	f.write(f.main, ".models.toml", strings.Replace(fixtureModels, "[activities.design-review]\nmax_tokens = 3000000",
		"[activities.design-review]\nmax_tokens = 800000", 1), 0o644)
	f.commitPush("a lower cap")
	f.fakeClaude(stream("NONE"))
	c := contradictions(f.mustDream(nil, "--cli", "claude"))
	for _, want := range []string{"cap 800000 tokens", "\nSeed: missed"} {
		if !strings.Contains(c, want) {
			t.Errorf("Contradictions lacks %q:\n%s", want, c)
		}
	}
	if strings.Contains(c, "#### C") {
		t.Errorf("an answer of NONE printed a pair:\n%s", c)
	}
}

func TestF0533ModelStepSeesOnlyDocCopies(t *testing.T) {
	f := newFixture(t)
	tasteSessions(f)
	f.seedItem("c0201", true, "", map[string]string{"harvest.md": "- review-001 F1 (erred zz-demo): one-off: SECRET-HARVEST cause\n"})
	f.commitPush("a done item")
	f.fakeClaude(stream(pairsAnswer))
	f.mustDream([]string{"ZN_CLI=claude"})
	calls := f.claudeCalls()
	if len(calls) != 1 {
		t.Fatalf("the fake claude ran %d times, want 1", len(calls))
	}
	d := calls[0]
	pwd := strings.TrimSpace(logged(t, filepath.Join(d, "pwd")))
	work := filepath.Join(f.home, ".cache", "zn", "dream-work") + string(os.PathSeparator)
	if !strings.HasPrefix(pwd, work) || strings.HasPrefix(pwd, f.main+string(os.PathSeparator)) {
		t.Errorf("the model step ran in %s, want a folder under %s outside the checkout", pwd, work)
	}
	files := strings.TrimSpace(logged(t, filepath.Join(d, "files")))
	want := "./docs/AGENTS.md\n./docs/z-nile/README.md\n./docs/z-nile/skills/zz-demo/SKILL.md"
	if files != want {
		t.Errorf("the model step's folder holds:\n%s\nwant only the doc copies:\n%s", files, want)
	}
	if got := logged(t, filepath.Join(d, "readme3")); !strings.Contains(got, "a clean code review") {
		t.Errorf("the README copy's line 3 is not the seed line (the pre-c0458 per-layer review line): %q", got)
	}
	prompt := logged(t, filepath.Join(d, "prompt"))
	for _, never := range []string{"SECRET-", "keep the schedule", "aaaaaaaa", ".claude/projects"} {
		if strings.Contains(prompt, never) {
			t.Errorf("the model step's prompt holds %q, which is transcript or harvest text", never)
		}
	}
	for _, want := range []string{"### C", "NONE"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("the prompt does not fix the answer form (%q)", want)
		}
	}
	left, _ := filepath.Glob(filepath.Join(f.home, ".cache", "zn", "dream-work", "run-*"))
	if len(left) != 0 {
		t.Errorf("the model step's folder was not removed: %v", left)
	}
}

func TestF0533ReadOutsideDiscardsTheAnswer(t *testing.T) {
	f := newFixture(t)
	p := f.session(f.main, "cccccccc-3333", userTurn(f.now, "hello", nil))
	// one case per rule of ScanCall, each naming docs as well, so that no other rule discards it (review 002 F3)
	discard := map[string]map[string]any{
		"an absolute path outside":     {"command": "cat " + p + " docs"},
		"a home folder by ~":           {"file_path": "~/.claude/projects/x.jsonl"},
		"a bare ~":                     {"command": "ls ~ docs"},
		"a $":                          {"command": "grep -r x $HOME docs"},
		"a backtick":                   {"command": "cat `echo docs` docs"},
		"a *":                          {"command": "cat docs/*"},
		"a ?":                          {"command": "ls docs/a?c"},
		"a [":                          {"command": "ls docs/[a-z]"},
		"a ..":                         {"command": "cat docs/../x"},
		"a cd":                         {"command": "cd docs"},
		"a relative path not in docs/": {"command": "cat src/x.go docs"},
		"a ./ path not in docs/":       {"command": "ls ./x/y docs"},
		"a call naming no path":        {"command": "ls"},
		"a relative walk up":           {"file_path": "../../.claude/projects/x.jsonl"},
		"a glob":                       {"pattern": "/Users/*/.claude/**"},
	}
	for name, in := range discard {
		f.fakeClaude(stream(pairsAnswer, map[string]any{"file_path": "docs/AGENTS.md"}, in))
		c := contradictions(f.mustDream(nil, "--cli", "claude"))
		if !strings.Contains(c, "doc audit skipped: the model step read outside its folder") {
			t.Errorf("%s: the answer was not discarded:\n%s", name, c)
		}
		if strings.Contains(c, "#### C") || strings.Contains(c, "Seed: found") || strings.Contains(c, "one says per raft") {
			t.Errorf("%s: the discarded answer's text was printed:\n%s", name, c)
		}
	}
	// the home is reached through a link, so the run folder's logical and physical spellings differ
	link := filepath.Join(f.tmp, "home-link")
	if err := os.Symlink(f.home, link); err != nil {
		t.Fatal(err)
	}
	f.home = link
	keep := map[string]map[string]any{
		"a relative read in docs/":                 {"file_path": "docs/AGENTS.md"},
		"a ./docs/ read":                           {"file_path": "./docs/AGENTS.md"},
		"an absolute read, the physical spelling":  {"file_path": "@PWD@/docs/z-nile/README.md"},
		"an absolute read, the logical spelling":   {"file_path": "@LPWD@/docs/z-nile/README.md"},
		"a search of docs":                         {"command": "grep -rn review docs"},
		"a search of docs, two values in one call": {"pattern": "review", "path": "docs"},
	}
	for name, in := range keep {
		f.fakeClaude(stream(pairsAnswer, in))
		report := f.mustDream(nil, "--cli", "claude")
		if c := contradictions(report); !strings.Contains(c, "Seed: found") || strings.Contains(c, "doc audit skipped") {
			t.Errorf("%s: a read inside the run folder discarded the answer:\n%s", name, c)
		}
		if !strings.Contains(deadRefs(report), "z-nile/gone.sh") {
			t.Errorf("%s: the model-free part is missing", name)
		}
	}
}

// A .models.toml at R that the tree's reader refuses skips the audit with the reader's words; the model never starts and the
// rest of the report prints (review 002 F1).
func TestF0533RefusedModelsSkipTheAudit(t *testing.T) {
	f := newFixture(t)
	i := strings.Index(fixtureModels, "[activities.idea]\n")
	j := strings.Index(fixtureModels, "[activities.idea-challenge]\n")
	f.write(f.main, ".models.toml", fixtureModels[:i]+fixtureModels[j:], 0o644)
	f.commitPush("drop the idea activity")
	f.fakeClaude(stream(pairsAnswer))
	report := f.mustDream(nil, "--cli", "claude")
	c := contradictions(report)
	if !strings.Contains(c, "doc audit skipped: .models.toml at ") || !strings.Contains(c, "activities.idea") {
		t.Errorf("a refused .models.toml does not skip the audit with the reader's words:\n%s", c)
	}
	if len(f.claudeCalls()) != 0 || strings.Contains(c, "Model: ") {
		t.Error("a model step ran on a refused .models.toml")
	}
	if !strings.Contains(deadRefs(report), "z-nile/gone.sh") {
		t.Error("the model-free part is missing")
	}
}

func TestF0533NoCLISkipsTheAudit(t *testing.T) {
	f := newFixture(t)
	f.fakeClaude(stream(pairsAnswer))
	report, out, errOut, code := f.dream(nil)
	if code != 0 || report == "" {
		t.Fatalf("zn dream with no CLI exited %d:\n%s\n%s", code, out, errOut)
	}
	c := contradictions(report)
	if !strings.Contains(c, "\ndoc audit skipped: ") {
		t.Errorf("with no CLI configured the audit does not say doc audit skipped: <why>:\n%s", c)
	}
	if strings.Contains(c, "Model: ") || len(f.claudeCalls()) != 0 {
		t.Error("with no CLI configured a model step ran")
	}
	for _, want := range []string{"z-nile/gone.sh", "\n## Eval cases\n", "\n## Taste candidates\n"} {
		if !strings.Contains(report, want) {
			t.Errorf("the rest of the report lacks %q", want)
		}
	}
	if !strings.Contains(errOut, "doc audit skipped: ") {
		t.Errorf("stderr does not carry the skip line:\n%s", errOut)
	}
}
