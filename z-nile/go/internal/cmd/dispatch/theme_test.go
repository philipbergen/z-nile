package dispatch

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
)

const dispatchTestModels = `
[clis.claude]
xlight = { model = "claude-haiku-4-5" }
light = { model = "claude-sonnet-4-5" }
heavy = { model = "claude-opus-4-6" }
ultra = { model = "claude-opus-4-6" }

[clis.kimi]
heavy = { model = "kimi-code-k3.1-pro" }

[activities.idea]
max_tokens = 500000
all = "xlight"
[activities.idea-challenge]
max_tokens = 500000
all = "light"
[activities.design]
max_tokens = 3000000
easy = "xlight"
normal = "heavy"
risky = "heavy"
[activities.design-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.raft]
max_tokens = 3000000
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.raft-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.code]
max_tokens = 12000000
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.final-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.approve]
max_tokens = 3000000
all = "heavy"
`

func TestDispatchThemeDryRunAndValidation(t *testing.T) {
	t.Parallel()
	issue := func(id, risk, trib string) string {
		return "---\nid: " + id + "\ntype: feature\ntitle: " + id + "\nslug: " + id + "\ntributary: " + trib + "\nrisk: " + risk + "\nidea: challenged\ndesign: draft\ncreated: 2026-12-20\nstatus: new-a-b-c\n---\n"
	}
	c := gittest.NewCheckouts(t, map[string]string{
		".models.toml":                                     dispatchTestModels,
		"z-nile/projects.toml":                             "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n",
		".trackers/z-nile/tributaries.toml":                "[[tributary]]\nname = \"alpha-work\"\npurpose = \"Alpha.\"\n",
		".trackers/z-nile/issues/f0010/f0010.md":           issue("f0010", "easy", "alpha-work"),
		".trackers/z-nile/issues/f0010/idea-review-001.md": "# Idea review\n## Verdict\napprove\n",
		".trackers/z-nile/issues/f0020/f0020.md":           issue("f0020", "risky", "alpha-work"),
		".trackers/z-nile/issues/f0020/idea-review-001.md": "# Idea review\n## Verdict\napprove\n",
		".trackers/z-nile/plans/alpha-work.toml":           "order = [\"f0010\", \"f0020\"]\n",
	})
	runD := func(args ...string) (int, string, string) {
		var out, errOut bytes.Buffer
		code := Run(context.Background(), guardutil.Env{
			RepoRoot: c.Work, Environ: c.Env, Stdout: &out, Stderr: &errOut,
		}, args, Deps{})
		return code, out.String(), errOut.String()
	}

	code, out, errOut := runD("alpha-work", "--dry-run", "--cli", "claude")
	if code != 0 || !strings.Contains(out, "f0010") {
		t.Fatalf("claude dry-run: exit %d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runD("alpha-work", "--dry-run", "--cli", "kimi")
	if code != 0 || !strings.Contains(out, "f0020") {
		t.Fatalf("kimi dry-run: exit %d out=%q err=%q", code, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(c.Work, ".cache", "dispatch", "alpha-work")); !os.IsNotExist(err) {
		t.Fatal("dry-run created dispatch state dir")
	}
	code, _, errOut = runD("alpha-work", "--dry-run", "--cli", "bogus")
	if code == 0 || !strings.Contains(errOut, "not a supported CLI") {
		t.Fatalf("bad --cli: exit %d err=%q", code, errOut)
	}
	code, _, errOut = runD("alpha-work", "--dry-run", "--project", "nope")
	if code == 0 || !strings.Contains(errOut, "unknown project") {
		t.Fatalf("bad --project: exit %d err=%q", code, errOut)
	}
	// Unknown hyphenated non-tributary still hits stepShape.
	code, _, errOut = runD("z-nope", "c0010")
	if code == 0 || !strings.Contains(errOut, "unknown step") {
		t.Fatalf("unknown hyphenated step: exit %d err=%q", code, errOut)
	}
	// Extra positional arg with tributary name is rejected.
	code, _, errOut = runD("alpha-work", "unexpected-arg", "--dry-run")
	if code == 0 || !strings.Contains(errOut, "usage:") {
		t.Fatalf("extra arg: exit %d err=%q", code, errOut)
	}
}

func TestDispatchThemeFailsClosedOnModelsAndSession(t *testing.T) {
	t.Parallel()
	issue := func(id, risk, trib string) string {
		return "---\nid: " + id + "\ntype: feature\ntitle: " + id + "\nslug: " + id + "\ntributary: " + trib + "\nrisk: " + risk + "\nidea: challenged\ndesign: draft\ncreated: 2026-12-20\nstatus: new-a-b-c\n---\n"
	}
	agyModels := dispatchTestModels + `
[clis.agy]
heavy = { model = "gemini-helium-high" }
ultra = { model = "gemini-4-neon-high" }
`
	c := gittest.NewCheckouts(t, map[string]string{
		".models.toml":                                     agyModels,
		"z-nile/projects.toml":                             "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n",
		".trackers/z-nile/tributaries.toml":                "[[tributary]]\nname = \"alpha-work\"\npurpose = \"Alpha.\"\n",
		".trackers/z-nile/issues/f0010/f0010.md":           issue("f0010", "risky", "alpha-work"),
		".trackers/z-nile/issues/f0010/idea-review-001.md": "# Idea review\n## Verdict\napprove\n",
		".trackers/z-nile/plans/alpha-work.toml":           "order = [\"f0010\"]\n",
	})
	runD := func(args ...string) (int, string, string) {
		var out, errOut bytes.Buffer
		code := Run(context.Background(), guardutil.Env{
			RepoRoot: c.Work, Environ: c.Env, Stdout: &out, Stderr: &errOut,
		}, args, Deps{})
		return code, out.String(), errOut.String()
	}

	// --cli agy with no ANTIGRAVITY_CONVERSATION_ID must NOT bypass capability filter.
	code, out, errOut := runD("alpha-work", "--dry-run", "--cli", "agy")
	if code != 0 || !strings.Contains(out, "nothing eligible in tributary alpha-work") {
		t.Fatalf("agy without session transcript: exit %d out=%q err=%q (want nothing eligible)", code, out, errOut)
	}

	// Malformed .models.toml on origin/main must fail instead of dropping filter.
	c.Commit(c.Main, "bad models", map[string]string{".models.toml": "[clis.claude\nbroken"})
	c.Git(c.Main, "push", "origin", "main")
	c.Git(c.Work, "fetch", "origin", "main")
	code, out, errOut = runD("alpha-work", "--dry-run", "--cli", "claude")
	if code == 0 {
		t.Fatalf("malformed .models.toml succeeded: out=%q err=%q", out, errOut)
	}
}
