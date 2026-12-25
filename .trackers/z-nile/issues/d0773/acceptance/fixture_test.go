// Shared black-box CLI fixture helpers for d0773 acceptance tests (standard library only, zero Test* functions).
// SEQUESTERED: check.sh copies this folder into a throwaway Go module under z-nile/.cache and runs under pickman_signal_jail.
package d0773acc

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const (
	d773Items       = ".trackers/pickman/issues/"
	d773Rafts       = ".trackers/pickman/rafts/"
	d773Prepared    = "prepared-quiet-copper-falcon"
	d773BaseFile    = "src/base.luau"
	d773EarlyFile   = "src/early.luau"
	d773MissingFile = "src/missing-everywhere.luau"
	d773BaseBadFile = "src/only-in-base-checksh.luau"
	d773CheckHead   = "source \"$(git -C \"$(dirname \"${BASH_SOURCE[0]}\")\" rev-parse --show-toplevel)/z-nile/lib/ac.sh\"\n"
)

const d773GHStub = `#!/bin/sh
num() { echo "$1" | sed -n 's|^R00\(.\)0/\(.\)/.*|\1\2|p'; }
after() { want="$1"; shift; prev=""; for a in "$@"; do if [ "$prev" = "$want" ]; then echo "$a"; return; fi; prev="$a"; done; }
case "$1 $2" in
  "pr list") case "$*" in *number*) n=$(num "$(after --head "$@")"); [ -n "$n" ] && echo "$n" ;; esac; exit 0 ;;
  "pr create") n=$(num "$(after --head "$@")"); after --base "$@" > "@STATE@/base-$n"; echo "https://github.com/x/y/pull/$n"; exit 0 ;;
  "pr view") cat "@STATE@/base-$3" 2>/dev/null || echo main; exit 0 ;;
  "pr edit") n="$3"
    case "$*" in
      *--body-file*) cat > "@STATE@/body-$n.md" ;;
      *--base*) after --base "$@" > "@STATE@/base-$n" ;;
    esac
    exit 0 ;;
esac
exit 0
`

type d773Repo struct {
	t      *testing.T
	root   string
	origin string
	main   string
	home   string
	tmp    string
	bin    string
	znBin  string
}

func newD773Repo(t *testing.T) *d773Repo {
	t.Helper()
	bin := strings.TrimSpace(os.Getenv("D0773_ZN_BIN"))
	if bin == "" {
		t.Fatal("D0773_ZN_BIN must point to the built zn binary")
	}
	base := t.TempDir()
	r := &d773Repo{
		t:      t,
		root:   base,
		origin: filepath.Join(base, "origin.git"),
		main:   filepath.Join(base, "main"),
		home:   filepath.Join(base, "home"),
		tmp:    filepath.Join(base, "tmp"),
		bin:    filepath.Join(base, "bin"),
		znBin:  bin,
	}
	state := filepath.Join(base, "state")
	for _, d := range []string{r.home, r.tmp, r.main, r.bin, state} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	ghPath := filepath.Join(r.bin, "gh")
	if err := os.WriteFile(ghPath, []byte(strings.ReplaceAll(d773GHStub, "@STATE@", state)), 0o755); err != nil {
		t.Fatal(err)
	}
	r.mustGit(base, "init", "-q", "--bare", "-b", "main", r.origin)
	r.mustGit(r.main, "init", "-q", "-b", "main")
	r.mustGit(r.main, "remote", "add", "origin", r.origin)

	seed := map[string]string{
		"z-nile/projects.toml":              "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n\n[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n",
		"z-nile/settings.toml":              "[tracker]\nmode = \"in-repo\"\n\n[gate]\npre_code_approval = \"off\"\n",
		"z-nile/templates/raft/doc.md":      "---\nid: {{ID}}\ntype: {{TYPE}}\ntitle: {{TITLE}}\nslug: {{SLUG}}\nsingle: {{SINGLE}}\nissues: [{{ISSUES}}]\ndesign: draft\ncreated: {{DATE}}\nstatus: new-a-b-c\n---\n\n# {{ID}}: {{TITLE}}\n\n## Theme\n<!-- theme -->\n\n## Order & dependencies\n<!-- order -->\n",
		"z-nile/templates/raft/check.sh":    "#!/usr/bin/env bash\ncheck \"RC0: layers pass\" true\nfinish\n",
		"z-nile/templates/prompt.md":        "# Prompt {{RAFT_ID}}\n\n{{RAFT_TITLE}}\n{{ISSUES}}\n",
		"z-nile/lib/ac.sh":                  "#!/usr/bin/env bash\ncheck() { :; }\nfinish() { exit 0; }\n",
		"pickman/architecture.md":           "# Pickman architecture\n",
		".trackers/next":                    "issue 200 alpha-bravo-charlie\nraft 30 delta-echo-foxtrot\n",
		".gitignore":                        ".cache/\n.worktree/\n/.trackers/*/rafts/active/*/prompt.md\n",
		".trackers/pickman/issues/.gitkeep": "",
		".trackers/pickman/rafts/.gitkeep":  "",
	}
	if fencePath := strings.TrimSpace(os.Getenv("D0773_FENCE_SH")); fencePath != "" {
		raw, err := os.ReadFile(fencePath)
		if err != nil {
			t.Fatalf("read D0773_FENCE_SH (%s): %v", fencePath, err)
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

func d773RealGit() string {
	if g := strings.TrimSpace(os.Getenv("ZN_REAL_GIT")); g != "" {
		return g
	}
	return "git"
}

func (r *d773Repo) cleanPath() string {
	parts := filepath.SplitList(os.Getenv("PATH"))
	out := make([]string, 0, len(parts)+1)
	out = append(out, r.bin)
	for _, p := range parts {
		if strings.HasSuffix(filepath.ToSlash(p), "/z-nile/bin") || filepath.ToSlash(p) == "z-nile/bin" {
			continue
		}
		out = append(out, p)
	}
	return strings.Join(out, string(os.PathListSeparator))
}

func (r *d773Repo) baseEnv(extra ...string) []string {
	env := []string{
		"PATH=" + r.cleanPath(),
		"HOME=" + r.home,
		"TMPDIR=" + r.tmp,
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_OPTIONAL_LOCKS=0",
		"GIT_AUTHOR_NAME=d0773",
		"GIT_AUTHOR_EMAIL=d0773@example.invalid",
		"GIT_COMMITTER_NAME=d0773",
		"GIT_COMMITTER_EMAIL=d0773@example.invalid",
		"ZN_LIVE=off",
		"ZN_MEASURED=1",
		"ZN_TRAIN=off",
		"ZN_PROOF_CACHE=off",
		"ZN_STATIC_CACHE=off",
		"ZN_SPEC_CACHE=off",
		"ZN_PRE_CODE_APPROVAL=off",
	}
	return append(env, extra...)
}

func (r *d773Repo) write(dir, rel, body string, mode os.FileMode) {
	r.t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), mode); err != nil {
		r.t.Fatal(err)
	}
}

func (r *d773Repo) execCmd(dir string, extra []string, name string, args ...string) (string, string, int) {
	r.t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = r.baseEnv(extra...)
	var out, errOut bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			r.t.Fatalf("exec %s %v failed: %v", name, args, err)
		}
	}
	return out.String(), errOut.String(), code
}

func (r *d773Repo) mustGit(dir string, args ...string) string {
	r.t.Helper()
	out, errOut, code := r.execCmd(dir, nil, d773RealGit(), args...)
	if code != 0 {
		r.t.Fatalf("git %v in %s failed (%d):\nstdout=%s\nstderr=%s", args, dir, code, out, errOut)
	}
	return strings.TrimSpace(out)
}

func (r *d773Repo) runZN(dir string, extra []string, args ...string) (string, string, int) {
	r.t.Helper()
	return r.execCmd(dir, extra, r.znBin, args...)
}

func (r *d773Repo) mustZN(dir string, args ...string) string {
	r.t.Helper()
	out, errOut, code := r.runZN(dir, nil, args...)
	if code != 0 {
		r.t.Fatalf("zn %v in %s failed (%d):\nstdout=%s\nstderr=%s", args, dir, code, out, errOut)
	}
	return strings.TrimSpace(out)
}

func (r *d773Repo) commitPush(msg string) string {
	r.t.Helper()
	r.mustGit(r.main, "add", "-A")
	r.mustGit(r.main, "commit", "-q", "-m", msg)
	r.mustGit(r.main, "push", "-q", "origin", "main")
	return r.mustGit(r.origin, "rev-parse", "main")
}

func (r *d773Repo) pushElsewhere(rel, body, msg string) string {
	r.t.Helper()
	other := filepath.Join(r.root, "other")
	if _, err := os.Stat(other); os.IsNotExist(err) {
		r.mustGit(r.root, "clone", "-q", r.origin, other)
	} else {
		r.mustGit(other, "pull", "-q", "--ff-only", "origin", "main")
	}
	r.write(other, rel, body, 0o644)
	r.mustGit(other, "add", "-A")
	r.mustGit(other, "commit", "-q", "-m", msg)
	r.mustGit(other, "push", "-q", "origin", "main")
	return r.mustGit(r.origin, "rev-parse", "main")
}

func d773IssueDoc(id, kind, raft, deps string) string {
	return "---\nid: " + id + "\ntype: " + kind + "\ntitle: " + id + " title\nslug: " + id + "\nraft: " + raft + "\ndepends_on: [" + deps + "]\nemergent: false\nrisk: normal\ndesign: ready\ncreated: 2026-12-24\nstatus: " + d773Prepared + "\n---\n\n# " + id + ": " + id + " title\n\n## Problem\nMissing marker.\n\n## Solution\nStore marker.\n\n## Design\nStore it cleanly.\n\n## Acceptance criteria\n- AC1: marker is stored\n"
}

func d773RaftDoc(id, kind, issues string) string {
	return "---\nid: " + id + "\ntype: " + kind + "\ntitle: " + id + " raft\nslug: " + id + "\nsingle: false\nissues: [" + issues + "]\ndesign: ready\ncreated: 2026-12-24\nstatus: " + d773Prepared + "\n---\n\n# " + id + ": " + id + " raft\n\n## Theme\nDemo.\n\n## Order & dependencies\n" + issues + "\n"
}

func d773Check(cmd string) string {
	return "#!/usr/bin/env bash\n" + d773CheckHead + "check \"AC1: ok\" " + cmd + "\nfinish\n"
}

// buildBaseRaft creates and finishes R0010 (issue c0020) introducing pickman/src/base.luau,
// and optionally writes extra files on R0010's finished layer branch.
func (r *d773Repo) buildBaseRaft(extraLayerFiles map[string]string) string {
	r.t.Helper()
	r.mustZN(r.main, "ready", "R0010")
	wt := r.mustZN(r.main, "worktree", "R0010")
	r.mustZN(wt, "start", "R0010")
	r.write(wt, d773Rafts+"active/R0010/final-review-001.md", "# Final Review 001\n\nVerdict: approve\n", 0o644)
	r.write(wt, "pickman/"+d773BaseFile, "return \"base\"\n", 0o644)
	for rel, body := range extraLayerFiles {
		r.write(wt, rel, body, 0o644)
	}
	r.mustGit(wt, "add", "-A")
	r.mustGit(wt, "commit", "-q", "-m", "c0020 work")
	if out, errOut, code := r.runZN(wt, []string{"PICKMAN_FENCE_SPECS=1"}, "finish", "c0020"); code != 0 {
		r.t.Fatalf("zn [finish c0020] in %s failed (%d):\nstdout=%s\nstderr=%s", wt, code, out, errOut)
	}
	r.mustGit(wt, "push", "-q", "origin", "R0010/1/c0020")
	return wt
}
