// Shared black-box CLI fixture helpers for d0776 acceptance tests (standard library only, zero Test* functions).
// SEQUESTERED: check.sh copies this folder into a throwaway Go module under z-nile/.cache and runs under pickman_signal_jail.
package d0776acc

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const (
	d776Root  = ".trackers/z-nile"
	d776Items = d776Root + "/issues/"
	d776Rafts = d776Root + "/rafts/"
	d776Tribs = d776Root + "/tributaries.toml"
)

type d776Repo struct {
	t      *testing.T
	root   string
	origin string
	main   string
	home   string
	tmp    string
	znBin  string
}

func newD776Repo(t *testing.T, tributariesTOML string, hasTribs bool) *d776Repo {
	t.Helper()
	bin := strings.TrimSpace(os.Getenv("D0776_ZN_BIN"))
	if bin == "" {
		t.Fatal("D0776_ZN_BIN must point to the built zn binary (or a stub binary during prep sanity checks)")
	}
	base := t.TempDir()
	r := &d776Repo{
		t:      t,
		root:   base,
		origin: filepath.Join(base, "origin.git"),
		main:   filepath.Join(base, "main"),
		home:   filepath.Join(base, "home"),
		tmp:    filepath.Join(base, "tmp"),
		znBin:  bin,
	}
	for _, d := range []string{r.home, r.tmp, r.main} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	r.mustGit(base, "init", "-q", "--bare", "-b", "main", r.origin)
	r.mustGit(r.main, "init", "-q", "-b", "main")
	r.mustGit(r.main, "remote", "add", "origin", r.origin)

	seed := map[string]string{
		"z-nile/projects.toml":             "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n",
		"z-nile/settings.toml":             "[tracker]\nmode = \"in-repo\"\n\n[gate]\npre_code_approval = \"off\"\n",
		"z-nile/templates/raft/doc.md":     "---\nid: {{ID}}\ntype: {{TYPE}}\ntitle: {{TITLE}}\nslug: {{SLUG}}\nsingle: {{SINGLE}}\nissues: [{{ISSUES}}]\ndesign: draft\ncreated: {{DATE}}\nstatus: new-a-b-c\n---\n\n# {{ID}}: {{TITLE}}\n\n## Theme\n<!-- theme -->\n\n## Order & dependencies\n<!-- order -->\n",
		"z-nile/templates/raft/check.sh":   "#!/usr/bin/env bash\ncheck \"RC0: layers pass\" true\nfinish\n",
		"z-nile/templates/prompt.md":       "# Prompt {{RAFT_ID}}\n\n{{RAFT_TITLE}}\n{{ISSUES}}\n",
		"z-nile/lib/ac.sh":                 "#!/usr/bin/env bash\ncheck() { :; }\nfinish() { exit 0; }\n",
		".trackers/next":                   "issue 200 alpha-bravo-charlie\nraft 20 delta-echo-foxtrot\n",
		".gitignore":                       ".cache/\n.worktree/\n/.trackers/*/rafts/active/*/prompt.md\n",
		".trackers/z-nile/issues/.gitkeep": "",
		".trackers/z-nile/rafts/.gitkeep":  "",
	}
	if hasTribs {
		seed[d776Tribs] = tributariesTOML
	}
	if fencePath := strings.TrimSpace(os.Getenv("D0776_FENCE_SH")); fencePath != "" {
		raw, err := os.ReadFile(fencePath)
		if err != nil {
			t.Fatalf("read D0776_FENCE_SH (%s): %v", fencePath, err)
		}
		seed["z-nile/lib/fence.sh"] = string(raw)
	}
	for rel, body := range seed {
		r.write(r.main, rel, body, 0o644)
	}
	r.mustGit(r.main, "add", "-A")
	r.mustGit(r.main, "commit", "-q", "-m", "seed")
	r.mustGit(r.main, "push", "-q", "-u", "origin", "main")
	return r
}

func d776RealGit() string {
	if g := strings.TrimSpace(os.Getenv("ZN_REAL_GIT")); g != "" {
		return g
	}
	return "git"
}

func d776CleanPath() string {
	parts := filepath.SplitList(os.Getenv("PATH"))
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if strings.HasSuffix(filepath.ToSlash(p), "/z-nile/bin") || filepath.ToSlash(p) == "z-nile/bin" {
			continue
		}
		out = append(out, p)
	}
	return strings.Join(out, string(os.PathListSeparator))
}

func (r *d776Repo) baseEnv(extra ...string) []string {
	env := []string{
		"PATH=" + d776CleanPath(),
		"HOME=" + r.home,
		"TMPDIR=" + r.tmp,
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_OPTIONAL_LOCKS=0",
		"GIT_AUTHOR_NAME=d0776",
		"GIT_AUTHOR_EMAIL=d0776@example.invalid",
		"GIT_COMMITTER_NAME=d0776",
		"GIT_COMMITTER_EMAIL=d0776@example.invalid",
		"ZN_LIVE=off",
		"ZN_MEASURED=1",
		"ZN_TRAIN=off",
		"ZN_PRE_CODE_APPROVAL=off",
	}
	return append(env, extra...)
}

func (r *d776Repo) write(dir, rel, content string, mode os.FileMode) {
	r.t.Helper()
	full := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), mode); err != nil {
		r.t.Fatal(err)
	}
}

func (r *d776Repo) mustGit(dir string, args ...string) string {
	r.t.Helper()
	cmd := exec.Command(d776RealGit(), args...)
	cmd.Dir = dir
	cmd.Env = r.baseEnv()
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %v in %s failed: %v\n%s", args, dir, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func (r *d776Repo) commitPush(msg string) string {
	r.t.Helper()
	r.mustGit(r.main, "add", "-A")
	r.mustGit(r.main, "commit", "-q", "-m", msg)
	r.mustGit(r.main, "push", "-q", "origin", "main")
	return r.mustGit(r.main, "rev-parse", "HEAD")
}

func (r *d776Repo) runZN(dir string, extraEnv []string, args ...string) (string, string, int) {
	r.t.Helper()
	cmd := exec.Command(r.znBin, args...)
	cmd.Dir = dir
	cmd.Env = r.baseEnv(extraEnv...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			r.t.Fatalf("exec %s %v failed: %v", r.znBin, args, err)
		}
	}
	return stdout.String(), stderr.String(), code
}

func d776Doc(id, status, tributary string) string {
	return "---\n" +
		"id: " + id + "\n" +
		"type: chore\n" +
		"title: Demo " + id + "\n" +
		"slug: demo-" + id + "\n" +
		"raft: \n" +
		"depends_on: []\n" +
		"tributary: " + tributary + "\n" +
		"emergent: false\n" +
		"risk: normal\n" +
		"design: ready\n" +
		"created: 2026-12-25\n" +
		"status: " + status + "\n" +
		"---\n\n" +
		"# " + id + ": Demo " + id + "\n\n" +
		"## Problem\n- Something broke.\n\n" +
		"## Solution\n- Fix it.\n\n" +
		"## Steelman\nSimpler: direct check is simpler.\n\n" +
		"## Design\nMinimal design.\n\n" +
		"## Unknowns & experiments\n- E1 (read): inspected fixture.\n\n" +
		"## Regression guard\nOverrides: none\n\n" +
		"## Test plan\n- check.sh :: AC1 -> AC1\nMutants: mutants.md\n\n" +
		"## Acceptance criteria\n\n### Checked\n- AC1: ok\n\n" +
		"## Open to the human\nnone\n"
}

func d776Check() string {
	return "#!/usr/bin/env bash\n" +
		"HERE=\"$(cd \"$(dirname \"${BASH_SOURCE[0]}\")\" && pwd -P)\"\n" +
		"source \"$(git -C \"$HERE\" rev-parse --show-toplevel)/z-nile/lib/ac.sh\"\n" +
		"check \"AC1: ok\" true\n" +
		"finish\n"
}
