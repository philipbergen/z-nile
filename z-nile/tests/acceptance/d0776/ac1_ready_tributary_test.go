// d0776 AC1: ./zn ready <issue-id> refuses a prepared unrafted issue with an undefined tributary,
// invalid tributaries.toml, or missing tributaries.toml with a non-empty tributary without advancing
// origin/main, and readies issues with a defined or empty tributary.
package d0776acc

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestD0776AC1_ReadyTributary(t *testing.T) {
	// 1. Defined tributaries.toml: undefined refused, defined and empty accepted.
	r := newD776Repo(t, "[[tributary]]\nname = \"gate\"\npurpose = \"Gate work.\"\n", true)
	r.write(r.main, d776Items+"c0010/c0010.md", d776Doc("c0010", "prepared-amber-copper-falcon", "fixes-and-wording"), 0o644)
	r.write(r.main, d776Items+"c0010/check.sh", d776Check(), 0o755)
	r.write(r.main, d776Items+"c0011/c0011.md", d776Doc("c0011", "prepared-brisk-falcon-sunny", "gate"), 0o644)
	r.write(r.main, d776Items+"c0011/check.sh", d776Check(), 0o755)
	r.write(r.main, d776Items+"c0012/c0012.md", d776Doc("c0012", "prepared-clear-heron-jolly", ""), 0o644)
	r.write(r.main, d776Items+"c0012/check.sh", d776Check(), 0o755)
	base := r.commitPush("seed defined tributaries cases")

	out, errOut, code := r.runZN(r.main, nil, "ready", "c0010")
	combined := out + errOut
	if code == 0 || !strings.Contains(combined, "c0010") || !strings.Contains(combined, "fixes-and-wording") || !strings.Contains(combined, "tributaries.toml") {
		t.Fatalf("ready c0010 (undefined tributary): want non-zero naming c0010, fixes-and-wording, tributaries.toml; got code=%d out=%q err=%q", code, out, errOut)
	}
	if head := r.mustGit(r.origin, "rev-parse", "main"); head != base {
		t.Fatalf("ready c0010 moved origin/main from %s to %s on refusal", base, head)
	}
	if _, err := os.Stat(filepath.Join(r.main, filepath.FromSlash(d776Items+"active/c0010/c0010.md"))); err == nil {
		t.Fatalf("ready c0010 moved issue to active/ on refusal")
	}

	if out, errOut, code := r.runZN(r.main, nil, "ready", "c0011"); code != 0 {
		t.Fatalf("ready c0011 (defined tributary): want 0, got code=%d out=%q err=%q", code, out, errOut)
	}
	raftMatches, err := filepath.Glob(filepath.Join(r.main, filepath.FromSlash(d776Rafts+"active/R*/R*.md")))
	if err != nil || len(raftMatches) != 1 {
		t.Fatalf("expected 1 active raft after ready c0011, got %v err=%v", raftMatches, err)
	}
	raftText, err := os.ReadFile(raftMatches[0])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raftText), "\ntributary: gate\n") {
		t.Fatalf("expected created single raft to copy tributary: gate, got:\n%s", string(raftText))
	}

	if out, errOut, code := r.runZN(r.main, nil, "ready", "c0012"); code != 0 {
		t.Fatalf("ready c0012 (empty tributary): want 0, got code=%d out=%q err=%q", code, out, errOut)
	}

	// 2. Malformed tributaries.toml: fail closed without advancing origin/main.
	bad := newD776Repo(t, "not valid = [toml\n", true)
	bad.write(bad.main, d776Items+"c0013/c0013.md", d776Doc("c0013", "prepared-dusky-otter-mellow", "gate"), 0o644)
	bad.write(bad.main, d776Items+"c0013/check.sh", d776Check(), 0o755)
	badBase := bad.commitPush("seed invalid tributaries.toml")

	out, errOut, code = bad.runZN(bad.main, nil, "ready", "c0013")
	if code == 0 || !strings.Contains(out+errOut, "tributaries.toml") {
		t.Fatalf("ready c0013 (invalid tributaries.toml): want non-zero naming tributaries.toml, got code=%d out=%q err=%q", code, out, errOut)
	}
	if head := bad.mustGit(bad.origin, "rev-parse", "main"); head != badBase {
		t.Fatalf("ready c0013 moved origin/main from %s to %s on refusal", badBase, head)
	}

	// 3. Missing tributaries.toml: non-empty tributary refused, empty accepted.
	missing := newD776Repo(t, "", false)
	missing.write(missing.main, d776Items+"c0014/c0014.md", d776Doc("c0014", "prepared-lucky-marble-otter", "bogus"), 0o644)
	missing.write(missing.main, d776Items+"c0014/check.sh", d776Check(), 0o755)
	missing.write(missing.main, d776Items+"c0015/c0015.md", d776Doc("c0015", "prepared-quiet-silver-walrus", ""), 0o644)
	missing.write(missing.main, d776Items+"c0015/check.sh", d776Check(), 0o755)
	missingBase := missing.commitPush("seed missing tributaries.toml")

	out, errOut, code = missing.runZN(missing.main, nil, "ready", "c0014")
	combined = out + errOut
	if code == 0 || !strings.Contains(combined, "c0014") || !strings.Contains(combined, "bogus") || !strings.Contains(combined, "tributaries.toml") {
		t.Fatalf("ready c0014 (missing tributaries.toml, non-empty tributary): want non-zero naming c0014, bogus, tributaries.toml; got code=%d out=%q err=%q", code, out, errOut)
	}
	if head := missing.mustGit(missing.origin, "rev-parse", "main"); head != missingBase {
		t.Fatalf("ready c0014 moved origin/main from %s to %s on refusal", missingBase, head)
	}
	if out, errOut, code := missing.runZN(missing.main, nil, "ready", "c0015"); code != 0 {
		t.Fatalf("ready c0015 (missing tributaries.toml, empty tributary): want 0, got code=%d out=%q err=%q", code, out, errOut)
	}
}
