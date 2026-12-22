// f0505 AC4: ./zn idea shares [dispatch].fallthrough, [dispatch].fallbacks, and
// [activities.<act>].fallbacks via guardutil.FallbackSpecsAt.
// SEQUESTERED: check.sh overlays this into internal/cmd/idea.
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
)

func f0505IdeaModels(dispatchExtra, ideaExtra string) string {
	return "[dispatch]\nstall_seconds = 120\ntool_seconds = 240\n" + dispatchExtra + `
[rounds]
idea = 1
[clis.claude]
xlight = { model = "claude-haiku-5-5", effort = "low" }
light = { model = "claude-sonnet-5-5", effort = "medium" }
heavy = { model = "claude-opus-5-5", effort = "high" }
ultra = { model = "claude-fable-5-2", effort = "high" }
[clis.agent]
xlight = { model = "grok-4.7" }
light = { model = "gemini-4-neon" }
heavy = { model = "gemini-4-neon" }
ultra = { model = "gemini-4-carbon" }
max_calls = 200
max_minutes = 240
[clis.agy]
xlight = { model = "gemini-4-hydrogen-medium" }
light = { model = "gemini-4-neon-medium" }
heavy = { model = "gemini-4-neon-high" }
ultra = { model = "gemini-4-carbon-high" }
[activities.idea]
max_tokens = 500000
all = "xlight"
` + ideaExtra + `
[activities.idea-challenge]
max_tokens = 500000
all = "light"
[activities.design]
max_tokens = 5000
all = "heavy"
[activities.design-review]
max_tokens = 5000
all = "heavy"
[activities.raft]
max_tokens = 5000
all = "heavy"
[activities.raft-review]
max_tokens = 5000
all = "heavy"
[activities.code]
max_tokens = 5000
all = "light"
[activities.final-review]
max_tokens = 5000
all = "heavy"
[activities.approve]
max_tokens = 5000
all = "heavy"
`
}

func f0505RunIdea(t *testing.T, modelsText string) (int, string, string) {
	t.Helper()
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
	writeFile(".models.toml", modelsText)
	writeFile(".trackers/demo/issues/c0010/c0010.md", "---\nid: c0010\ntype: chore\ntitle: Idea fb\nslug: idea-fb\nidea: unchallenged\nstatus: new-a-b-c\n---\n\n# c0010: Idea fb\n\n## Problem\n- Old.\n\n## Solution\n- Old.\n\n## Non-goals\nnone\n\n## Open to the human\nnone\n")
	gittest.Run(t, main, env, "add", "-A")
	gittest.Run(t, main, env, "commit", "-q", "-m", "seed")
	gittest.Run(t, main, env, "push", "-q", "-u", "origin", "main")
	gittest.Run(t, main, env, "worktree", "add", "-q", "-b", "capture-idea", wt, "origin/main")

	bin := filepath.Join(wt, ".cache", "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	callsFile := filepath.Join(wt, ".cache", "calls.log")
	writeStub := func(name, body string) {
		p := filepath.Join(bin, name)
		if err := os.WriteFile(p, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeStub("agy", "#!/bin/sh\nif [ \"$1\" = models ]; then printf 'gemini-4-hydrogen-medium\\tH\\ngemini-4-neon-medium\\tN\\ngemini-4-neon-high\\tNH\\ngemini-4-carbon-high\\tCH\\n'; exit 0; fi\necho agy >> \"$CALLS\"\necho 'Error: rate limit exceeded' >&2\nexit 1\n")
	writeStub("agent", "#!/bin/sh\nif [ \"$1\" = models ]; then printf 'Available models\\n\\ngrok-4.7 - Grok 4.7\\ngemini-4-neon - Gemini 4 Neon\\ngemini-4-carbon - Gemini 4 Carbon\\n'; exit 0; fi\necho agent >> \"$CALLS\"\necho 'Error: rate limit exceeded' >&2\nexit 1\n")
	writeStub("claude", "#!/bin/sh\necho claude >> \"$CALLS\"\ncase \"$*\" in\n*\"Challenge this idea\"*)\n  printf '{\"type\":\"result\",\"subtype\":\"success\",\"result\":\"## Findings\\\\nnone\\\\n\\\\n## Verdict\\\\napprove\",\"usage\":{\"input_tokens\":10,\"output_tokens\":4}}\\n' ;;\n*)\n  printf '{\"type\":\"result\",\"subtype\":\"success\",\"result\":\"## Problem\\\\n- Slow step.\\\\n\\\\n## Solution\\\\n- Speed up step.\\\\n\\\\n## Non-goals\\\\n- Rewrite all.\",\"usage\":{\"input_tokens\":10,\"output_tokens\":4}}\\n' ;;\nesac\n")

	var out, errBuf bytes.Buffer
	runEnv := modelstep.WithEnv(env, map[string]string{
		"PATH":  bin + ":/usr/bin:/bin",
		"CALLS": callsFile,
	})
	code := Run(context.Background(), guardutil.Env{RepoRoot: wt, Environ: runEnv, Stdout: &out, Stderr: &errBuf}, []string{"c0010", "--text", "speed up step", "--cli", "agy"})
	rawCalls, _ := os.ReadFile(callsFile)
	return code, string(rawCalls), errBuf.String()
}

func TestF0505AC4_IdeaFallthrough(t *testing.T) {
	t.Parallel()

	// 1) dispatch.fallthrough = false stops idea on quota without falling back.
	code, calls, errText := f0505RunIdea(t, f0505IdeaModels("fallthrough = false\nfallbacks = [\"claude\"]\n", ""))
	if code == 0 {
		t.Fatalf("fallthrough=false exited 0, calls=%q", calls)
	}
	if strings.TrimSpace(calls) != "agy" {
		t.Fatalf("fallthrough=false calls=%q, want only agy (stderr=%s)", calls, errText)
	}

	// 2) activities.idea.fallbacks = ["claude"] overrides global ["agent", "claude"] for draft,
	// while idea-challenge inherits global ["agent", "claude"] and hits agent before claude.
	code, calls, errText = f0505RunIdea(t, f0505IdeaModels("fallbacks = [\"agent\", \"claude\"]\n", "fallbacks = [\"claude\"]\n"))
	if code != 0 {
		t.Fatalf("activity list exited %d, calls=%q stderr=%s", code, calls, errText)
	}
	wantCalls := "agy\nclaude\nagy\nagent\nclaude"
	if strings.TrimSpace(calls) != wantCalls {
		t.Fatalf("activity+global calls=%q, want %q", strings.TrimSpace(calls), wantCalls)
	}
}
