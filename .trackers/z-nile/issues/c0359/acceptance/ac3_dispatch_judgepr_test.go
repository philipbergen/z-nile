// c0359 AC3: (*dispatcher).judgePR refuses both GatePrep and GateRaft PRs whose changed .luau files fail
// stylua --check or selene --quiet (including warning-only), allows clean and deleted .luau files, fails closed
// when diff-tree or stylua/selene fails, and still reaches d.backstop / stagegate.Audit.
// SEQUESTERED: check.sh runs it in a throwaway copy of z-nile/go under internal/cmd/dispatch.
package dispatch

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/dispatch"
	"znile/internal/gittest"
	"znile/internal/modelstep"
)

func TestC0359AC3_JudgePRStaticChecks(t *testing.T) {
	t.Parallel()
	folder := strings.TrimSuffix(items, "/") + "/c0010"
	doc := folder + "/c0010.md"
	ready := issueDoc("c0010", "prepared-amber-walrus-copper", "", "ready")
	seed := map[string]string{
		folder + "/acceptance/del.spec.luau": "--!strict\nlocal _ = 1\n",
	}
	r := newRig(t, seed)

	n := 100
	cases := []struct {
		name  string
		gate  string
		id    string
		dir   string
		files map[string]string
		want  string
	}{
		{
			name:  "prep clean and deleted luau",
			gate:  dispatch.GatePrep,
			id:    "c0010",
			dir:   folder,
			files: map[string]string{doc: ready, folder + "/acceptance/ok.spec.luau": "--!strict\nlocal _ = 1\n", folder + "/acceptance/del.spec.luau": "-"},
			want:  "",
		},
		{
			name:  "prep unformatted luau",
			gate:  dispatch.GatePrep,
			id:    "c0010",
			dir:   folder,
			files: map[string]string{doc: ready, folder + "/acceptance/bad.spec.luau": "local _=1\n"},
			want:  "stylua",
		},
		{
			name:  "prep selene warning only",
			gate:  dispatch.GatePrep,
			id:    "c0010",
			dir:   folder,
			files: map[string]string{doc: ready, folder + "/acceptance/warn.spec.luau": "--!strict\nlocal a = 1\nlocal function f()\n\tlocal a = 2\n\treturn a\nend\nreturn f, a\n"},
			want:  "selene",
		},
		{
			name:  "raft unformatted luau in raft folder",
			gate:  dispatch.GateRaft,
			id:    "c0010",
			dir:   folder,
			files: map[string]string{rafts + "R0013/experiments/bad.luau": "local _=1\n"},
			want:  "stylua",
		},
		{
			name:  "raft selene warning only in raft folder",
			gate:  dispatch.GateRaft,
			id:    "c0010",
			dir:   folder,
			files: map[string]string{rafts + "R0013/experiments/warn.luau": "--!strict\nlocal a = 1\nlocal function f()\n\tlocal a = 2\n\treturn a\nend\nreturn f, a\n"},
			want:  "selene",
		},
		{
			name:  "clean luau still reaches backstop audit",
			gate:  dispatch.GatePrep,
			id:    "c0010",
			dir:   folder,
			files: map[string]string{doc: "no frontmatter\n", folder + "/acceptance/ok3.spec.luau": "--!strict\nlocal _ = 1\n"},
			want:  "its merge would add an audit error",
		},
	}
	for _, tc := range cases {
		n++
		why, _ := r.judge(tc.gate, tc.id, tc.dir, "origin/main", n, tc.files)
		if tc.want == "" {
			if why != "" {
				t.Errorf("%s: got %q, want empty", tc.name, why)
			}
		} else if !strings.Contains(why, tc.want) {
			t.Errorf("%s: got %q, want substring %q", tc.name, why, tc.want)
		}
	}

	realGit := gittest.RealGit(t)

	// Missing tool fails closed for a PR adding a .luau file.
	n++
	head := r.change("origin/main", map[string]string{doc: ready, folder + "/acceptance/ok2.spec.luau": "--!strict\nlocal _ = 1\n"})
	r.git(r.other, "push", "-q", "origin", fmt.Sprintf("%s:refs/pull/%d/head", head, n))
	emptyBin := filepath.Join(t.TempDir(), "empty-bin")
	if err := os.MkdirAll(emptyBin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realGit, filepath.Join(emptyBin, "git")); err != nil {
		t.Fatal(err)
	}
	rNoTools := newRig(t, seed)
	rNoTools.git(rNoTools.other, "fetch", "-q", r.origin, fmt.Sprintf("refs/pull/%d/head", n))
	rNoTools.git(rNoTools.other, "push", "-q", "origin", fmt.Sprintf("FETCH_HEAD:refs/pull/%d/head", n))
	rNoTools.environ = modelstep.WithEnv(rNoTools.environ, map[string]string{"PATH": emptyBin, "HOME": emptyBin, "ROKIT_ROOT": ""})
	d := rNoTools.dispatcher()
	pr := &dispatch.PR{Number: n, Head: head}
	why, err := d.judgePR(dispatch.GatePrep, "c0010", pr, folder)
	d.end()
	if err != nil || !strings.Contains(why, "stylua") {
		t.Fatalf("missing tool in judgePR: why=%q err=%v, want fail-closed stylua refusal", why, err)
	}

	// Failing second diff-tree (after trackerstate.Check's first diff-tree succeeds) fails closed in judgePR.
	n++
	dtHead := r.change("origin/main", map[string]string{doc: ready, folder + "/acceptance/dt.spec.luau": "--!strict\nlocal _ = 1\n"})
	r.git(r.other, "push", "-q", "origin", fmt.Sprintf("%s:refs/pull/%d/head", dtHead, n))
	shimDir := filepath.Join(t.TempDir(), "shim-git")
	if err := os.MkdirAll(shimDir, 0o755); err != nil {
		t.Fatal(err)
	}
	countFile := filepath.Join(shimDir, "diff-tree-count")
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }
	shim := "#!/usr/bin/env bash\n" +
		"i=1\n" +
		"while [ $i -le $# ]; do\n" +
		"  arg=\"${!i}\"\n" +
		"  case \"$arg\" in\n" +
		"    -C|-c|--git-dir|--work-tree) i=$((i+2)) ;;\n" +
		"    -*) i=$((i+1)) ;;\n" +
		"    diff-tree)\n" +
		"      c=0; [ -f " + quote(countFile) + " ] && c=$(cat " + quote(countFile) + ")\n" +
		"      c=$((c+1)); echo \"$c\" > " + quote(countFile) + "\n" +
		"      if [ \"$c\" -ge 2 ]; then echo 'simulated diff-tree failure' >&2; exit 1; fi\n" +
		"      break ;;\n" +
		"    *) break ;;\n" +
		"  esac\n" +
		"done\n" +
		"exec " + quote(realGit) + " \"$@\"\n"
	if err := os.WriteFile(filepath.Join(shimDir, "git"), []byte(shim), 0o755); err != nil {
		t.Fatal(err)
	}
	rShim := newRig(t, seed)
	rShim.git(rShim.other, "fetch", "-q", r.origin, fmt.Sprintf("refs/pull/%d/head", n))
	rShim.git(rShim.other, "push", "-q", "origin", fmt.Sprintf("FETCH_HEAD:refs/pull/%d/head", n))
	curPath := ""
	for _, kv := range rShim.environ {
		if v, ok := strings.CutPrefix(kv, "PATH="); ok {
			curPath = v
		}
	}
	rShim.environ = modelstep.WithEnv(rShim.environ, map[string]string{"PATH": shimDir + string(os.PathListSeparator) + curPath})
	dShim := rShim.dispatcher()
	dtPR := &dispatch.PR{Number: n, Head: dtHead}
	why, err = dShim.judgePR(dispatch.GatePrep, "c0010", dtPR, folder)
	dShim.end()
	if err != nil || !strings.Contains(why, "could not be read for the static stages") {
		t.Fatalf("second diff-tree failure: why=%q err=%v, want fail-closed static-stages refusal", why, err)
	}
}
