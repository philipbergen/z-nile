// d0587 AC3: ./zn status <id> prepared refuses a check.sh with a missing or non-home-relative path (worktree and staged)
// naming the bad path without stamping prepared, and succeeds when valid.
package d0587acc

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestD0587AC3_StatusPrepared(t *testing.T) {
	r := newD587Repo(t)
	badCmd := "test -f " + d587BadPath
	goodCmd := "test -f " + d587GoodSpec

	r.write(r.main, d587Items+"c0010/c0010.md", d587Doc("c0010", "", "new-amber-copper-falcon", ""), 0o644)
	r.write(r.main, d587Items+"c0010/check.sh", d587Check(badCmd), 0o755)
	r.write(r.main, d587Items+"c0011/c0011.md", d587Doc("c0011", "", "new-brisk-falcon-sunny", ""), 0o644)
	r.write(r.main, d587Items+"c0011/check.sh", d587Check(goodCmd), 0o755)
	r.write(r.main, d587Items+"c0012/c0012.md", d587Doc("c0012", "", "new-clear-heron-jolly", ""), 0o644)
	r.write(r.main, d587Items+"c0012/check.sh", d587Check(goodCmd), 0o755)
	r.commitPush("seed status prepared cases")

	// Worktree flow: bad path refused and document not stamped prepared.
	wt := filepath.Join(r.main, ".worktree", "prep-d0587")
	r.mustGit(r.main, "worktree", "add", "-q", "-b", "prep-d0587", wt, "origin/main")
	if out, errOut, code := r.runZN(wt, nil, "status", "c0010", "preparing"); code != 0 {
		t.Fatalf("worktree status c0010 preparing failed: code=%d out=%q err=%q", code, out, errOut)
	}
	out, errOut, code := r.runZN(wt, nil, "status", "c0010", "prepared")
	if code == 0 || !strings.Contains(out+errOut, d587BadPath) {
		t.Fatalf("worktree status c0010 prepared: want non-zero naming %q, got code=%d out=%q err=%q", d587BadPath, code, out, errOut)
	}
	docBytes, err := os.ReadFile(filepath.Join(wt, filepath.FromSlash(d587Items+"c0010/c0010.md")))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(docBytes), "status: prepared-") {
		t.Fatalf("worktree status c0010 prepared stamped document despite bad check.sh path")
	}

	// Valid worktree item succeeds.
	if out, errOut, code := r.runZN(wt, nil, "status", "c0011", "preparing"); code != 0 {
		t.Fatalf("worktree status c0011 preparing failed: code=%d out=%q err=%q", code, out, errOut)
	}
	if out, errOut, code := r.runZN(wt, nil, "status", "c0011", "prepared"); code != 0 {
		t.Fatalf("worktree status c0011 prepared: want 0, got code=%d out=%q err=%q", code, out, errOut)
	}

	// Staged flow: valid on main (c0012), bad path in real stage opened via `zn stage` -> refused and not stamped prepared.
	if out, errOut, code := r.runZN(r.main, nil, "status", "c0012", "preparing"); code != 0 {
		t.Fatalf("status c0012 preparing failed: code=%d out=%q err=%q", code, out, errOut)
	}
	if out, errOut, code := r.runZN(r.main, nil, "stage", "c0012"); code != 0 {
		t.Fatalf("stage c0012 failed: code=%d out=%q err=%q", code, out, errOut)
	}
	stage := filepath.Join(r.main, ".cache", "plumbing", "c0012")
	r.write(stage, d587Items+"c0012/check.sh", d587Check(badCmd), 0o755)
	out, errOut, code = r.runZN(r.main, nil, "status", "c0012", "prepared")
	if code == 0 || !strings.Contains(out+errOut, d587BadPath) {
		t.Fatalf("staged status c0012 prepared: want non-zero naming %q, got code=%d out=%q err=%q", d587BadPath, code, out, errOut)
	}
	stagedBytes, err := os.ReadFile(filepath.Join(stage, filepath.FromSlash(d587Items+"c0012/c0012.md")))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(stagedBytes), "status: prepared-") {
		t.Fatalf("staged status c0012 prepared stamped staged document despite bad check.sh path")
	}
}
