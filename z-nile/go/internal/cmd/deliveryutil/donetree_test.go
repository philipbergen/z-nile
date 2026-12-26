package deliveryutil

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/proofcache"
)

// The done tree's check is Go (owner ruling on R0319 final-review-001 F6, c0524 G22): it reads the five tracker formats
// itself and asks the harness's rule owners (lune run z-nile/tests/validate-done) only for the fence's, graph's and
// cachepaths' verdicts on the texts it hands them. These tests stand in for Lune; c0613/done-proof-reuse runs the
// real one end to end.

const dtRegistry = "retired = [\"tracker\"]\n\n[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"

const dtCheckOK = "source \"$(git -C \"$(dirname \"${BASH_SOURCE[0]}\")\" rev-parse --show-toplevel)/z-nile/lib/ac.sh\"\ncheck \"AC1: ok\" true\nfinish\n"

const dtSpec = "--!strict\nlocal t = require(\"@tests/lib/t\")\nreturn t.spec(\"valid\", function(it)\n\tit(\"ok\", function()\n\t\tt.expect(1).toBe(1)\n\tend)\nend)\n"

func dtIssueDoc(id, raft string, emergent bool, design string) string {
	em := "false"
	if emergent {
		em = "true"
	}
	return "---\nid: " + id + "\ntype: chore\ntitle: title " + id + "\nslug: slug-" + id + "\nraft: " + raft +
		"\ndepends_on: []\nemergent: " + em + "\ndesign: " + design + "\ncreated: 2026-12-15\nstatus: prepared\n---\n\n# " + id + "\n"
}

func dtRaftDoc(id, issue string) string {
	return "---\nid: " + id + "\ntype: chore\ntitle: raft " + id + "\nslug: raft-" + id + "\nsingle: true\nissues: [" + issue +
		"]\ndesign: ready\ncreated: 2026-12-15\nstatus: prepared\n---\n\n# " + id + "\n"
}

func dtProv(id, raft string) string {
	return "# Provenance: " + id + "\n\n| when | event | actor | detail |\n|---|---|---|---|\n| 2026-12-15 19:00 | delivered | human:test | raft=" + raft + " |\n"
}

func dtWrite(t *testing.T, root, rel, text string) {
	t.Helper()
	abs := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// dtTree is the clean done tree c0613's makeValidDoneTree builds: R0090 with its one member c0090 and its promoted spec.
func dtTree(t *testing.T) (string, proofcache.DoneValidateInput) {
	t.Helper()
	root := t.TempDir()
	dtWrite(t, root, "z-nile/projects.toml", dtRegistry)
	dtWrite(t, root, "z-nile/tests/tooling/existing.spec.luau", "--!strict\nlocal d = \".cache/existing-fixture\"\nreturn d\n")
	dtWrite(t, root, "z-nile/lib/target.luau", "--!strict\nreturn 1\n")
	dtWrite(t, root, ".trackers/z-nile/rafts/done/R0090/R0090.md", dtRaftDoc("R0090", "c0090"))
	dtWrite(t, root, ".trackers/z-nile/rafts/done/R0090/check.sh", dtCheckOK)
	dtWrite(t, root, ".trackers/z-nile/issues/done/c0090/c0090.md", dtIssueDoc("c0090", "R0090", false, "ready"))
	dtWrite(t, root, ".trackers/z-nile/issues/done/c0090/check.sh", dtCheckOK)
	dtWrite(t, root, ".trackers/z-nile/issues/done/c0090/provenance.md", dtProv("c0090", "R0090"))
	dtWrite(t, root, ".trackers/z-nile/issues/done/c0090/results.txt", ".trackers/z-nile/issues/active/c0090/acceptance/ok.spec.luau\n\tok\n")
	dtWrite(t, root, "z-nile/tests/acceptance/c0090/ok.spec.luau", dtSpec)
	dtWrite(t, root, "z-nile/tests/acceptance/c0090/watch.txt", "z-nile/lib/target.luau\n")
	return root, proofcache.DoneValidateInput{
		Root: root, Project: "z-nile", Home: "z-nile", CheckResults: true,
		Raft: proofcache.DoneRaftInfo{ID: "R0090", DoneDir: ".trackers/z-nile/rafts/done/R0090", ActiveDir: ".trackers/z-nile/rafts/active/R0090"},
		Members: []proofcache.DoneMemberInfo{{
			ID: "c0090", DoneDir: ".trackers/z-nile/issues/done/c0090", ActiveDir: ".trackers/z-nile/issues/active/c0090",
			PromotedDir: "z-nile/tests/acceptance/c0090",
		}},
	}
}

// dtLune stands in for `lune run z-nile/tests/validate-done`: it records what it was asked and answers as the rule
// owners would for the planted markers (a BANNED text, a require of "./x", a DYNAMIC require).
type dtLune struct {
	dir   string
	args  []string
	asked proofcache.DoneRuleInput
	calls int
}

func (l *dtLune) run(code int, stderr string, startErr error) proofcache.LuneRunner {
	return func(_ context.Context, dir string, _ []string, args ...string) (string, string, int, error) {
		l.calls++
		l.dir, l.args = dir, append([]string(nil), args...)
		raw, err := os.ReadFile(args[len(args)-1])
		if err != nil {
			return "", "", 1, err
		}
		if err := json.Unmarshal(raw, &l.asked); err != nil {
			return "", "", 1, err
		}
		if startErr != nil || code != 0 {
			return "", stderr, code, startErr
		}
		var b strings.Builder
		b.WriteString(`{"files":[`)
		for i, f := range l.asked.Files {
			if i > 0 {
				b.WriteString(",")
			}
			fence := "{}" // Lune writes an empty table as {}
			if f.Fence && strings.Contains(f.Text, "BANNED") {
				fence = `["` + f.Path + `: repo-fence banned token BANNED"]`
			}
			unresolved := "{}"
			if f.Requires && strings.Contains(f.Text, `require("./x")`) {
				unresolved = `["./x"]`
			}
			dynamic := f.Requires && strings.Contains(f.Text, "DYNAMIC")
			b.WriteString(`{"fence":` + fence + `,"unresolved":` + unresolved + `,"dynamic":` + map[bool]string{true: "true", false: "false"}[dynamic] + `}`)
		}
		b.WriteString(`],"sharedCacheDirs":["shared-by-design"]}`)
		return b.String(), "", 0, nil
	}
}

func dtValidate(t *testing.T, in proofcache.DoneValidateInput) (bool, string, *dtLune) {
	t.Helper()
	l := &dtLune{}
	ok, said := ValidateDoneTree(context.Background(), "/the/harness", nil, in, l.run(0, "", nil))
	return ok, said, l
}

func TestValidateDoneTreeCleanTreePasses(t *testing.T) {
	t.Parallel()
	_, in := dtTree(t)
	ok, said, l := dtValidate(t, in)
	if !ok || said != "" {
		t.Fatalf("a clean done tree failed: %q", said)
	}
	if l.calls != 1 || l.dir != "/the/harness" || strings.Join(l.args[:3], " ") != "run z-nile/tests/validate-done --json" {
		t.Errorf("the rule owners were asked %d times, %v in %q", l.calls, l.args, l.dir)
	}
	// the harness is handed texts, never asked to open the tracker's files; the roots are the registry's
	got := map[string]proofcache.DoneRuleFile{}
	for _, f := range l.asked.Files {
		got[f.Path] = f
	}
	spec := got["z-nile/tests/acceptance/c0090/ok.spec.luau"]
	if !spec.Fence || !spec.Requires || spec.Text != dtSpec {
		t.Errorf("the promoted spec was handed as %+v", spec)
	}
	for _, chk := range []string{".trackers/z-nile/rafts/done/R0090/check.sh", ".trackers/z-nile/issues/done/c0090/check.sh"} {
		if f, okF := got[chk]; !okF || !f.Fence || f.Requires || f.Text != dtCheckOK {
			t.Errorf("%s was handed as %+v (present %v)", chk, f, okF)
		}
	}
	if _, asked := got["z-nile/tests/acceptance/c0090/watch.txt"]; asked {
		t.Error("watch.txt is Go's to read, not the fence's")
	}
	if strings.Join(l.asked.Roots, ",") != ".trackers/pickman,.trackers/z-nile" || l.asked.Root != in.Root {
		t.Errorf("the rule owners were given root %q and roots %v", l.asked.Root, l.asked.Roots)
	}
}

func TestValidateDoneTreeRefusals(t *testing.T) {
	t.Parallel()
	const spec = "z-nile/tests/acceptance/c0090/ok.spec.luau"
	const issueDoc = ".trackers/z-nile/issues/done/c0090/c0090.md"
	cases := []struct {
		name  string
		plant func(t *testing.T, root string, in *proofcache.DoneValidateInput)
		want  string
	}{
		{"active raft folder left", func(t *testing.T, root string, _ *proofcache.DoneValidateInput) {
			dtWrite(t, root, ".trackers/z-nile/rafts/active/R0090/R0090.md", "x")
		}, ".trackers/z-nile/rafts/active/R0090: active raft directory still exists"},
		{"active raft dangling symlink left", func(t *testing.T, root string, _ *proofcache.DoneValidateInput) {
			p := filepath.Join(root, ".trackers/z-nile/rafts/active/R0090")
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(filepath.Join(root, "does-not-exist"), p); err != nil {
				t.Fatal(err)
			}
		}, ".trackers/z-nile/rafts/active/R0090: active raft directory still exists"},
		{"active member folder left", func(t *testing.T, root string, _ *proofcache.DoneValidateInput) {
			dtWrite(t, root, ".trackers/z-nile/issues/active/c0090/x", "x")
		}, ".trackers/z-nile/issues/active/c0090: active member directory still exists"},
		{"raft document missing", func(t *testing.T, root string, _ *proofcache.DoneValidateInput) {
			os.Remove(filepath.Join(root, ".trackers/z-nile/rafts/done/R0090/R0090.md"))
		}, ".trackers/z-nile/rafts/done/R0090/R0090.md: missing or non-regular done raft document"},
		{"raft document symlinked", func(t *testing.T, root string, _ *proofcache.DoneValidateInput) {
			p := filepath.Join(root, ".trackers/z-nile/rafts/done/R0090/R0090.md")
			os.Rename(p, p+".real")
			os.Symlink(p+".real", p)
		}, ".trackers/z-nile/rafts/done/R0090/R0090.md: missing or non-regular done raft document"},
		{"raft frontmatter missing", func(t *testing.T, root string, _ *proofcache.DoneValidateInput) {
			dtWrite(t, root, ".trackers/z-nile/rafts/done/R0090/R0090.md", "# R0090\n")
		}, ".trackers/z-nile/rafts/done/R0090/R0090.md: missing YAML frontmatter"},
		{"raft design not ready", func(t *testing.T, root string, _ *proofcache.DoneValidateInput) {
			dtWrite(t, root, ".trackers/z-nile/rafts/done/R0090/R0090.md", strings.Replace(dtRaftDoc("R0090", "c0090"), "design: ready", "design: draft", 1))
		}, "raft design must be ready (got draft)"},
		{"raft frontmatter wrong id", func(t *testing.T, root string, _ *proofcache.DoneValidateInput) {
			dtWrite(t, root, ".trackers/z-nile/rafts/done/R0090/R0090.md", dtRaftDoc("R0091", "c0090"))
		}, ".trackers/z-nile/rafts/done/R0090/R0090.md: invalid frontmatter (id/type/slug)"},
		{"raft lists an issue no member is", func(t *testing.T, root string, _ *proofcache.DoneValidateInput) {
			dtWrite(t, root, ".trackers/z-nile/rafts/done/R0090/R0090.md", strings.Replace(dtRaftDoc("R0090", "c0090"), "[c0090]", "[c0090, c0099]", 1))
		}, "issues: lists c0099, which is missing from moved non-emergent members"},
		{"raft issues contains malformed token", func(t *testing.T, root string, _ *proofcache.DoneValidateInput) {
			dtWrite(t, root, ".trackers/z-nile/rafts/done/R0090/R0090.md", strings.Replace(dtRaftDoc("R0090", "c0090"), "[c0090]", "[c0090, bogus]", 1))
		}, ".trackers/z-nile/rafts/done/R0090/R0090.md: invalid issues:"},
		{"raft issues contains over-long id", func(t *testing.T, root string, _ *proofcache.DoneValidateInput) {
			dtWrite(t, root, ".trackers/z-nile/rafts/done/R0090/R0090.md", strings.Replace(dtRaftDoc("R0090", "c0090"), "[c0090]", "[c00901]", 1))
		}, ".trackers/z-nile/rafts/done/R0090/R0090.md: invalid issues:"},
		{"raft issues unbracketed", func(t *testing.T, root string, _ *proofcache.DoneValidateInput) {
			dtWrite(t, root, ".trackers/z-nile/rafts/done/R0090/R0090.md", strings.Replace(dtRaftDoc("R0090", "c0090"), "[c0090]", "c0090", 1))
		}, ".trackers/z-nile/rafts/done/R0090/R0090.md: invalid issues:"},
		{"promoted dir is symlink", func(t *testing.T, root string, _ *proofcache.DoneValidateInput) {
			p := filepath.Join(root, "z-nile/tests/acceptance/c0090")
			if err := os.Rename(p, p+".real"); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(p+".real", p); err != nil {
				t.Fatal(err)
			}
		}, "z-nile/tests/acceptance/c0090: non-directory or symlinked promoted directory"},
		{"promoted dir is regular file", func(t *testing.T, root string, _ *proofcache.DoneValidateInput) {
			p := filepath.Join(root, "z-nile/tests/acceptance/c0090")
			if err := os.RemoveAll(p); err != nil {
				t.Fatal(err)
			}
			dtWrite(t, root, "z-nile/tests/acceptance/c0090", "not a dir\n")
		}, "z-nile/tests/acceptance/c0090: non-directory or symlinked promoted directory"},
		{"member document missing", func(t *testing.T, root string, _ *proofcache.DoneValidateInput) {
			os.Remove(filepath.Join(root, issueDoc))
		}, issueDoc + ": missing or non-regular done issue document"},
		{"non-emergent member not ready", func(t *testing.T, root string, _ *proofcache.DoneValidateInput) {
			dtWrite(t, root, issueDoc, dtIssueDoc("c0090", "R0090", false, "draft"))
		}, issueDoc + ": non-emergent member design must be ready (got draft)"},
		{"non-emergent member not listed", func(t *testing.T, root string, _ *proofcache.DoneValidateInput) {
			dtWrite(t, root, ".trackers/z-nile/rafts/done/R0090/R0090.md", strings.Replace(dtRaftDoc("R0090", "c0090"), "[c0090]", "[]", 1))
		}, issueDoc + ": non-emergent member missing from .trackers/z-nile/rafts/done/R0090/R0090.md issues:"},
		{"emergent member in another raft", func(t *testing.T, root string, _ *proofcache.DoneValidateInput) {
			dtWrite(t, root, issueDoc, dtIssueDoc("c0090", "R0077", true, "draft"))
		}, issueDoc + ": emergent member raft must be R0090 (got R0077)"},
		{"emergent member design neither", func(t *testing.T, root string, _ *proofcache.DoneValidateInput) {
			dtWrite(t, root, issueDoc, dtIssueDoc("c0090", "R0090", true, "new"))
		}, issueDoc + ": emergent member design must be ready or draft (got new)"},
		{"provenance missing", func(t *testing.T, root string, _ *proofcache.DoneValidateInput) {
			os.Remove(filepath.Join(root, ".trackers/z-nile/issues/done/c0090/provenance.md"))
		}, ".trackers/z-nile/issues/done/c0090/provenance.md: missing or non-regular provenance.md"},
		{"provenance broken", func(t *testing.T, root string, _ *proofcache.DoneValidateInput) {
			dtWrite(t, root, ".trackers/z-nile/issues/done/c0090/provenance.md", "# broken\n")
		}, ".trackers/z-nile/issues/done/c0090/provenance.md: line 1 is not `# Provenance: <id>`"},
		{"check.sh symlinked", func(t *testing.T, root string, _ *proofcache.DoneValidateInput) {
			p := filepath.Join(root, ".trackers/z-nile/issues/done/c0090/check.sh")
			os.Rename(p, p+".real")
			os.Symlink(p+".real", p)
		}, ".trackers/z-nile/issues/done/c0090/check.sh: non-regular or symlinked check.sh"},
		{"check.sh names an active path", func(t *testing.T, root string, _ *proofcache.DoneValidateInput) {
			dtWrite(t, root, ".trackers/z-nile/issues/done/c0090/check.sh", dtCheckOK+"# .trackers/z-nile/issues/active/c0090/acceptance/ok.spec.luau\n")
		}, ".trackers/z-nile/issues/done/c0090/check.sh: stale active/ path for c0090"},
		{"check.sh lint", func(t *testing.T, root string, _ *proofcache.DoneValidateInput) {
			dtWrite(t, root, ".trackers/z-nile/issues/done/c0090/check.sh", dtCheckOK+"check \"AC2: x\" test -f pickman/src/nowhere.luau\n")
		}, ".trackers/z-nile/issues/done/c0090/check.sh: .trackers/z-nile/issues/done/c0090/check.sh: non-home-relative or missing path: pickman/src/nowhere.luau"},
		{"check.sh fence", func(t *testing.T, root string, _ *proofcache.DoneValidateInput) {
			dtWrite(t, root, ".trackers/z-nile/issues/done/c0090/check.sh", dtCheckOK+"# BANNED\n")
		}, ".trackers/z-nile/issues/done/c0090/check.sh: repo-fence banned token BANNED"},
		{"promoted spec fence", func(t *testing.T, root string, _ *proofcache.DoneValidateInput) {
			dtWrite(t, root, spec, dtSpec+"-- BANNED\n")
		}, spec + ": repo-fence banned token BANNED"},
		{"promoted spec not strict", func(t *testing.T, root string, _ *proofcache.DoneValidateInput) {
			dtWrite(t, root, spec, "return true\n")
		}, spec + ": missing --!strict header"},
		{"promoted spec relative require", func(t *testing.T, root string, _ *proofcache.DoneValidateInput) {
			dtWrite(t, root, spec, "--!strict\nlocal x = require(\"./x\")\nreturn x\n")
		}, spec + ": unresolved relative require(\"./x\"): no such module in the done tree (a promoted spec's requires resolve through its home's .luaurc aliases, as @tests/lib/<helper> does)"},
		{"promoted spec dynamic require", func(t *testing.T, root string, _ *proofcache.DoneValidateInput) {
			dtWrite(t, root, spec, "--!strict\n-- DYNAMIC\nreturn 1\n")
		}, spec + ": dynamic require (not a string literal) is disallowed"},
		{"promoted file symlinked", func(t *testing.T, root string, _ *proofcache.DoneValidateInput) {
			p := filepath.Join(root, filepath.FromSlash(spec))
			os.Rename(p, p+".real")
			os.Symlink(p+".real", p)
		}, spec + ": non-regular or symlinked promoted file"},
		{"fixture folder collision", func(t *testing.T, root string, _ *proofcache.DoneValidateInput) {
			dtWrite(t, root, spec, dtSpec+"local d = \".cache/existing-fixture\"\n")
		}, spec + ": fixture dir existing-fixture collides with z-nile/tests/tooling/existing.spec.luau"},
		{"watch.txt missing", func(t *testing.T, root string, _ *proofcache.DoneValidateInput) {
			os.Remove(filepath.Join(root, "z-nile/tests/acceptance/c0090/watch.txt"))
		}, "z-nile/tests/acceptance/c0090/watch.txt: missing watch.txt for promoted specs"},
		{"watch.txt empty", func(t *testing.T, root string, _ *proofcache.DoneValidateInput) {
			dtWrite(t, root, "z-nile/tests/acceptance/c0090/watch.txt", "")
		}, "z-nile/tests/acceptance/c0090/watch.txt: empty watch.txt"},
		{"watch.txt invalid", func(t *testing.T, root string, _ *proofcache.DoneValidateInput) {
			dtWrite(t, root, "z-nile/tests/acceptance/c0090/watch.txt", "z-nile/lib/target.luau\nz-nile/lib/a.luau\n")
		}, "z-nile/tests/acceptance/c0090/watch.txt: invalid watch.txt: line 2: z-nile/lib/a.luau is out of order"},
		{"watch.txt names a missing path", func(t *testing.T, root string, _ *proofcache.DoneValidateInput) {
			dtWrite(t, root, "z-nile/tests/acceptance/c0090/watch.txt", ".trackers/z-nile/issues/active/c0090/missing.luau\n")
		}, "z-nile/tests/acceptance/c0090/watch.txt: watch.txt names missing path .trackers/z-nile/issues/active/c0090/missing.luau"},
		{"results.txt missing", func(t *testing.T, root string, _ *proofcache.DoneValidateInput) {
			os.Remove(filepath.Join(root, ".trackers/z-nile/issues/done/c0090/results.txt"))
		}, ".trackers/z-nile/issues/done/c0090/results.txt: missing or non-regular results.txt"},
		{"results.txt invalid", func(t *testing.T, root string, _ *proofcache.DoneValidateInput) {
			dtWrite(t, root, ".trackers/z-nile/issues/done/c0090/results.txt", "\tok\n")
		}, ".trackers/z-nile/issues/done/c0090/results.txt: invalid results.txt: line 1: case line without a preceding spec path"},
		{"results.txt without the spec", func(t *testing.T, root string, _ *proofcache.DoneValidateInput) {
			dtWrite(t, root, ".trackers/z-nile/issues/done/c0090/results.txt", "")
		}, ".trackers/z-nile/issues/done/c0090/results.txt: missing green results.txt entry for ok.spec.luau"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			root, in := dtTree(t)
			c.plant(t, root, &in)
			ok, said, _ := dtValidate(t, in)
			if ok || !strings.Contains(said, c.want) {
				t.Errorf("ok=%v, want a problem containing %q, said:\n%s", ok, c.want, said)
			}
		})
	}
}

func TestValidateDoneTreeAllowedShapes(t *testing.T) {
	t.Parallel()
	// an emergent member, design draft, not in the raft's issues: list, passes (c0613 A14)
	root, in := dtTree(t)
	dtWrite(t, root, ".trackers/z-nile/issues/done/c0091/c0091.md", dtIssueDoc("c0091", "R0090", true, "draft"))
	dtWrite(t, root, ".trackers/z-nile/issues/done/c0091/check.sh", dtCheckOK)
	dtWrite(t, root, ".trackers/z-nile/issues/done/c0091/provenance.md", dtProv("c0091", "R0090"))
	in.Members = append(in.Members, proofcache.DoneMemberInfo{ID: "c0091", DoneDir: ".trackers/z-nile/issues/done/c0091", ActiveDir: ".trackers/z-nile/issues/active/c0091"})
	if ok, said, _ := dtValidate(t, in); !ok {
		t.Errorf("an emergent member failed: %s", said)
	}

	// a folder the rule owners call shared is no collision; results are not read when checkResults is off
	root, in = dtTree(t)
	dtWrite(t, root, "z-nile/tests/tooling/shared.spec.luau", "--!strict\nlocal d = \".cache/shared-by-design\"\nreturn d\n")
	dtWrite(t, root, "z-nile/tests/acceptance/c0090/ok.spec.luau", dtSpec+"local d = \".cache/shared-by-design\"\n")
	os.Remove(filepath.Join(root, ".trackers/z-nile/issues/done/c0090/results.txt"))
	in.CheckResults = false
	if ok, said, _ := dtValidate(t, in); !ok {
		t.Errorf("a shared folder or unread results failed: %s", said)
	}

	// a relative root is the harness folder's (done passes "." from the done tree)
	root, in = dtTree(t)
	in.Root = "."
	l := &dtLune{}
	if ok, said := ValidateDoneTree(context.Background(), root, nil, in, l.run(0, "", nil)); !ok {
		t.Errorf("root \".\" under the done tree failed: %s", said)
	}
	if l.asked.Root != "." {
		t.Errorf("the rule owners were given root %q, want the caller's \".\"", l.asked.Root)
	}

	// an empty root defaults to "." for both Go reads and the rule owners (focused-review-001 F3)
	root, in = dtTree(t)
	in.Root = ""
	l = &dtLune{}
	if ok, said := ValidateDoneTree(context.Background(), root, nil, in, l.run(0, "", nil)); !ok {
		t.Errorf("empty root under the done tree failed: %s", said)
	}
	if l.asked.Root != "." {
		t.Errorf("empty root passed %q to rule owners, want \".\"", l.asked.Root)
	}

	// a symlink cycle under tests/ is not followed by collectSpecs (focused-review-001 F2)
	root, in = dtTree(t)
	if err := os.Symlink(filepath.Join(root, "z-nile/tests"), filepath.Join(root, "z-nile/tests/loop")); err != nil {
		t.Fatal(err)
	}
	if ok, said, _ := dtValidate(t, in); !ok {
		t.Errorf("symlink cycle in tests/ failed: %s", said)
	}

	// raft-level promoted spec with valid watch.txt passes without requiring results.txt on the raft
	root, in = dtTree(t)
	dtWrite(t, root, "z-nile/tests/acceptance/R0090/rc1.spec.luau", dtSpec)
	dtWrite(t, root, "z-nile/tests/acceptance/R0090/watch.txt", "z-nile/lib/target.luau\n")
	in.Raft.PromotedDir = "z-nile/tests/acceptance/R0090"
	if ok, said, _ := dtValidate(t, in); !ok {
		t.Errorf("raft promoted spec with watch.txt and no results.txt failed: %s", said)
	}
	// raft-level promoted spec missing watch.txt fails closed
	os.Remove(filepath.Join(root, "z-nile/tests/acceptance/R0090/watch.txt"))
	if ok, said, _ := dtValidate(t, in); ok || !strings.Contains(said, "z-nile/tests/acceptance/R0090/watch.txt: missing watch.txt for promoted specs") {
		t.Errorf("raft promoted spec missing watch.txt: ok=%v said=%q", ok, said)
	}
}

func TestValidateDoneTreeUnreadableDirsFailClosed(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root bypasses chmod 000")
	}
	t.Parallel()
	root, in := dtTree(t)
	p := filepath.Join(root, "z-nile/tests/acceptance/c0090")
	if err := os.Chmod(p, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(p, 0o755) })
	if ok, said, _ := dtValidate(t, in); ok || !strings.Contains(said, "z-nile/tests/acceptance/c0090: unreadable promoted directory") {
		t.Errorf("unreadable PromotedDir: ok=%v, said=%q", ok, said)
	}

	root2, in2 := dtTree(t)
	sub := filepath.Join(root2, "z-nile/tests/tooling/locked")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(sub, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(sub, 0o755) })
	if ok, said, _ := dtValidate(t, in2); ok || !strings.Contains(said, "z-nile/tests/tooling/locked: unreadable tests directory") {
		t.Errorf("unreadable tests subdir: ok=%v, said=%q", ok, said)
	}
}

func TestValidateDoneTreeFailsClosed(t *testing.T) {
	t.Parallel()
	_, in := dtTree(t)
	for name, run := range map[string]proofcache.LuneRunner{
		"refused":      (&dtLune{}).run(2, "validate-done: usage", nil),
		"cannot start": (&dtLune{}).run(0, "", errors.New("lune: not found")),
		"not json": func(context.Context, string, []string, ...string) (string, string, int, error) {
			return "not json", "", 0, nil
		},
		"too few verdicts": func(context.Context, string, []string, ...string) (string, string, int, error) {
			return `{"files":[],"sharedCacheDirs":[]}`, "", 0, nil
		},
	} {
		if ok, said := ValidateDoneTree(context.Background(), "/h", nil, in, run); ok || !strings.Contains(said, "validate-done") {
			t.Errorf("%s: ok=%v %q, want a failure naming validate-done", name, ok, said)
		}
	}
}
