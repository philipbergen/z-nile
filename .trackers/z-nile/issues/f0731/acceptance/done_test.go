package done_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/deliverytest"
	"znile/internal/cmd/done"
	"znile/internal/cmd/finish"
	"znile/internal/cmd/guardutil"
)

func TestF0731Done(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	r := deliverytest.New(t, deliverytest.Options{})

	// Add a file the layer will delete and an open backlog ticket that targets it.
	victimPath := "pickman/src/legacy.luau"
	r.Write(victimPath, "--!strict\nreturn {}\n")
	backlogDoc := "---\nid: c0099\ntype: chore\ntitle: Update legacy module\nslug: update-legacy\nraft:\ndepends_on: []\nstatus: new-amber-otter-lynx\n---\n\n# c0099\n\n### Touched modules\n- `" + victimPath + "`\n\n## Acceptance criteria\n"
	backlogRel := ".trackers/pickman/issues/c0099/c0099.md"
	r.Write(backlogRel, backlogDoc)
	r.Commit("seed victim and backlog ticket")
	r.Git(r.Main, "push", "-q", "origin", "main")

	// Start layer, delete victim, finish, review, trace, and push.
	r.StartLayer()
	if err := os.Remove(filepath.Join(r.Main, filepath.FromSlash(victimPath))); err != nil {
		t.Fatal(err)
	}
	r.Commit(deliverytest.Issue + ": remove legacy module")
	var out, errBuf bytes.Buffer
	if code := finish.Run(ctx, guardutil.Env{RepoRoot: r.Main, Environ: r.Env, Stdout: &out, Stderr: &errBuf}, []string{deliverytest.Issue}); code != 0 {
		t.Fatalf("finish failed: code=%d out=%s err=%s", code, out.String(), errBuf.String())
	}
	r.Write(deliverytest.RaftDir+"/final-review-001.md", "# Review 001\n\nVerdict: approve\n")
	sha := r.Git(r.Main, "rev-parse", "HEAD")
	doc, chk := deliverytest.IssueDir+"/"+deliverytest.Issue+".md", deliverytest.IssueDir+"/check.sh"
	r.Write(deliverytest.RaftDir+"/trace.md", "# Trace: R0001\n\nCommit: "+sha+"\n\n## Claims\n\n| claim | design | test | code |\n|---|---|---|---|\n"+
		"| c0001:P1 | "+doc+":14 | "+chk+":2 | work.txt:1 |\n"+
		"| c0001:S1 | "+doc+":17 | "+chk+":2 | work.txt:1 |\n"+
		"| c0001:AC1 | "+doc+":22 | "+chk+":2 | work.txt:1 |\n"+
		"\n## Source files\n\n| file | claims |\n|---|---|\n| work.txt | c0001:P1, c0001:S1, c0001:AC1 |\n| "+victimPath+" | c0001:P1 |\n")
	r.Commit("R0001: final review and trace")
	r.Git(r.Main, "push", "-q", "origin", deliverytest.Layer)

	// Point origin at a github.com-shaped bare remote and install a recording gh stub.
	base := filepath.Dir(r.Origin)
	ghOrigin := filepath.Join(base, "github.com", "acme", "demo.git")
	if err := os.MkdirAll(filepath.Dir(ghOrigin), 0o755); err != nil {
		t.Fatal(err)
	}
	r.Git(base, "clone", "-q", "--bare", r.Origin, ghOrigin)
	r.Git(r.Main, "remote", "set-url", "origin", ghOrigin)
	r.Git(r.Main, "fetch", "-q", "origin")

	binDir := filepath.Join(base, "bin")
	ghLog := filepath.Join(base, "gh.log")
	ghBody := filepath.Join(base, "gh-body.txt")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	ghStub := "#!/usr/bin/env bash\n" +
		"subj=$(git --git-dir=\"" + ghOrigin + "\" log -1 --format=%s refs/heads/main 2>/dev/null || echo none)\n" +
		"printf \"%s||%s\\n\" \"$subj\" \"$*\" >> \"" + ghLog + "\"\n" +
		"case \"$1 $2\" in\n" +
		"  \"api graphql\") printf '%s\\n' '{\"data\":{\"repository\":{\"l1\":{\"nodes\":[]}}}}'; exit 0 ;;\n" +
		"  \"pr list\") echo 77; exit 0 ;;\n" +
		"  \"pr view\") printf '%s\\n' 'Existing PR description.'; exit 0 ;;\n" +
		"  \"pr edit\") cat > \"" + ghBody + "\"; exit 0 ;;\n" +
		"esac\n" +
		"exit 0\n"
	if err := os.WriteFile(filepath.Join(binDir, "gh"), []byte(ghStub), 0o755); err != nil {
		t.Fatal(err)
	}

	env := make([]string, 0, len(r.Env)+1)
	for _, kv := range r.Env {
		if strings.HasPrefix(kv, "PATH=") {
			env = append(env, "PATH="+binDir+":"+strings.TrimPrefix(kv, "PATH="))
		} else {
			env = append(env, kv)
		}
	}
	env = append(env, "ZN_LIVE=off", "ZN_TRAIN=off")

	out.Reset()
	errBuf.Reset()
	code := done.Run(ctx, guardutil.Env{RepoRoot: r.Main, Environ: env, Stdout: &out, Stderr: &errBuf}, []string{deliverytest.Raft})
	if code != 0 {
		t.Fatalf("done failed: code=%d\nstdout=%s\nstderr=%s", code, out.String(), errBuf.String())
	}
	stdout := out.String()
	for _, want := range []string{"landed R0001", "obsolescence-sweep:", "c0099", "target-deleted", victimPath} {
		if !strings.Contains(stdout, want) {
			t.Errorf("done stdout missing %q:\n%s", want, stdout)
		}
	}

	// Verify backlog ticket remained untouched on main.
	gotDoc := r.Git(ghOrigin, "show", "main:"+backlogRel)
	if strings.TrimSpace(gotDoc) != strings.TrimSpace(backlogDoc) {
		t.Fatalf("backlog ticket c0099 changed on main:\ngot:\n%s\nwant:\n%s", gotDoc, backlogDoc)
	}

	// Verify PR update ran strictly post-push and preserved existing PR text.
	logRaw, _ := os.ReadFile(ghLog)
	for _, line := range strings.Split(strings.TrimSpace(string(logRaw)), "\n") {
		if line != "" && !strings.HasPrefix(line, "R0001: bind ") {
			t.Errorf("gh ran before binding commit pushed to main: %s", line)
		}
	}
	bodyRaw, _ := os.ReadFile(ghBody)
	bodyText := string(bodyRaw)
	if !strings.Contains(bodyText, "Existing PR description.") || !strings.Contains(bodyText, "## Obsolescence sweep") || !strings.Contains(bodyText, "c0099") {
		t.Errorf("updated PR body missing expected content:\n%s", bodyText)
	}
}
