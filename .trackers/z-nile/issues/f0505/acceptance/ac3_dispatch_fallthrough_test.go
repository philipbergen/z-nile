// f0505 AC3: ./zn dispatch honors [dispatch].fallthrough, [dispatch].fallbacks, and
// [activities.<act>].fallbacks on quota failure, never falls back on non-quota failures,
// and records each attempt's own ZN_ACTOR and history entry.
// SEQUESTERED: check.sh overlays this into internal/cmd/dispatch.
package dispatch

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"znile/internal/modelstep"
)

func f0505Models(dispatchExtra, designExtra string) string {
	return "[dispatch]\nauto_merge = []\nstall_seconds = 120\ntool_seconds = 240\n" + dispatchExtra + `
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
max_tokens = 5000
all = "xlight"
[activities.idea-challenge]
max_tokens = 5000
all = "light"
[activities.design]
max_tokens = 5000
all = "heavy"
` + designExtra + `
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

func f0505InstallStubs(t *testing.T, r *rig) {
	t.Helper()
	agyBin := filepath.Join(r.main, ".cache", "bin", "agy")
	r.write(agyBin, "#!/bin/sh\nif [ \"$1\" = models ]; then printf 'gemini-4-hydrogen-medium\\tH\\ngemini-4-neon-medium\\tN\\ngemini-4-neon-high\\tNH\\ngemini-4-carbon-high\\tCH\\n'; exit 0; fi\nexit 0\n")
	if err := os.Chmod(agyBin, 0o755); err != nil {
		t.Fatal(err)
	}
	agentBin := filepath.Join(r.main, ".cache", "bin", "agent")
	r.write(agentBin, "#!/bin/sh\nif [ \"$1\" = models ]; then printf 'Available models\\n\\ngrok-4.7 - Grok 4.7\\ngemini-4-neon - Gemini 4 Neon\\ngemini-4-carbon - Gemini 4 Carbon\\n'; exit 0; fi\nexit 0\n")
	if err := os.Chmod(agentBin, 0o755); err != nil {
		t.Fatal(err)
	}
}

func f0505EnvOf(env []string, key string) string {
	prefix := key + "="
	for _, kv := range env {
		if strings.HasPrefix(kv, prefix) {
			return kv[len(prefix):]
		}
	}
	return ""
}

func TestF0505AC3_DispatchFallthrough(t *testing.T) {
	t.Parallel()

	// 1) dispatch.fallthrough = false stops immediately on quota even with non-empty fallbacks.
	r1 := newRig(t, map[string]string{".models.toml": f0505Models("fallthrough = false\nfallbacks = [\"claude\"]\n", "")})
	f0505InstallStubs(t, r1)
	var tried []string
	r1.drive = func(req modelstep.RunRequest) modelstep.RunResult {
		tried = append(tried, req.Argv[0])
		return ended("quota", "rate limit", 11)
	}
	r1.expect(r1.run("z-design", "c0010", "--cli", "agy"), 1, "agy is out of quota; rerun with --cli <name> to run it on another CLI")
	if !slices.Equal(tried, []string{"agy"}) {
		t.Fatalf("fallthrough=false tried %v, want [agy]", tried)
	}
	st1 := r1.state("c0010")
	if st1.Outcome != "quota" || len(st1.History) != 1 {
		t.Fatalf("fallthrough=false state = %+v, want outcome=quota history=1", st1)
	}

	// 2) Configured activity order [agent, claude] runs in order, records per-attempt ZN_ACTOR & history.
	r2 := newRig(t, map[string]string{".models.toml": f0505Models("fallbacks = [\"claude\"]\n", "fallbacks = [\"agent\", \"claude\"]\n")})
	f0505InstallStubs(t, r2)
	tried = nil
	var actors []string
	r2.drive = func(req modelstep.RunRequest) modelstep.RunResult {
		tried = append(tried, req.Argv[0])
		actors = append(actors, f0505EnvOf(req.Env, "ZN_ACTOR"))
		if req.Argv[0] == "claude" {
			return ended("ok", "done", 77)
		}
		return ended("quota", "rate limit", 10)
	}
	r2.expect(r2.run("z-design", "c0010", "--cli", "agy"), 0, "falling back to agent", "falling back to claude")
	if !slices.Equal(tried, []string{"agy", "agent", "claude"}) {
		t.Fatalf("activity order tried %v, want [agy agent claude]", tried)
	}
	if len(actors) != 3 || !strings.Contains(actors[0], "gemini-4-neon-high") || !strings.Contains(actors[1], "gemini-4-neon") || !strings.Contains(actors[2], "claude-opus-5-5") {
		t.Fatalf("per-attempt ZN_ACTOR = %v", actors)
	}
	st2 := r2.state("c0010")
	if st2.Outcome != "ok" || st2.CLI != "claude" || len(st2.History) != 3 {
		t.Fatalf("activity order state = %+v, want ok/claude/3 attempts", st2)
	}

	// 3) activities.design.fallbacks = [] overrides global list and stops on quota.
	r3 := newRig(t, map[string]string{".models.toml": f0505Models("fallbacks = [\"claude\"]\n", "fallbacks = []\n")})
	f0505InstallStubs(t, r3)
	tried = nil
	r3.drive = func(req modelstep.RunRequest) modelstep.RunResult {
		tried = append(tried, req.Argv[0])
		return ended("quota", "rate limit", 5)
	}
	r3.expect(r3.run("z-design", "c0010", "--cli", "agy"), 1, "agy is out of quota")
	if !slices.Equal(tried, []string{"agy"}) {
		t.Fatalf("empty activity list tried %v, want [agy]", tried)
	}

	// 4) Non-quota failures never trigger fallback even when fallthrough is enabled.
	for _, nonQuota := range []modelstep.RunOutcome{"stalled", "stopped"} {
		r4 := newRig(t, map[string]string{".models.toml": f0505Models("fallthrough = true\nfallbacks = [\"claude\"]\n", "")})
		f0505InstallStubs(t, r4)
		tried = nil
		out := nonQuota
		r4.drive = func(req modelstep.RunRequest) modelstep.RunResult {
			tried = append(tried, req.Argv[0])
			return ended(out, "halt", 5)
		}
		r4.expect(r4.run("z-design", "c0010", "--cli", "agy"), 1)
		if !slices.Equal(tried, []string{"agy"}) {
			t.Fatalf("%s triggered fallback: tried=%v, want [agy]", nonQuota, tried)
		}
	}
}
