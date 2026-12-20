// R0340 final-review-001: the worktree-free paths' own cases, beside f0618's sequestered probes. Each drives the zn
// built from this tree in a porttest fixture, as those do.
package porttest

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// stageFx is a fresh fixture with the home's issue and raft templates, which `zn new issue` and `zn new raft` render
// (the fixture's bare ones have no slug:, which the commands after them refuse).
func stageFx(t *testing.T, name string) *fx {
	t.Helper()
	f := newFx(t, portCase{name: "stagefix/" + name}, "")
	files := map[string]string{}
	for _, rel := range []string{"templates/issue/doc.md", "templates/raft/doc.md", "templates/raft/check.sh"} {
		b, err := os.ReadFile(filepath.Join(portHome(t), filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("the home's template %s: %v", rel, err)
		}
		files["z-nile/"+rel] = string(b)
	}
	f.seed(files)
	return f
}

// stageExpect stops the case with the record so far when cond is false.
func stageExpect(f *fx, cond bool, format string, args ...any) {
	f.t.Helper()
	if !cond {
		f.t.Fatalf(format+"\n--- record\n%s", append(args, f.out.String())...)
	}
}

// TestStageRaftReviewFromMain: a dispatched z-raft step that makes a two-member raft starts its coherence review with
// ./zn dispatch zz-review <R-id> --mode raft from the main checkout, with no ZN_STAGE_DIR (the raft did not exist when
// the step began); the review finds the raft's stage, is filed into it, and the raft lands (final-review-001 F3).
func TestStageRaftReviewFromMain(t *testing.T) {
	t.Parallel()
	f := stageFx(t, "raft-review")
	f.seed(map[string]string{
		".models.toml":                              strings.Replace(portModels, `["prep"]`, `["prep", "raft"]`, 1),
		portItems + "c0014/c0014.md":                portDoc("c0014", "Fourth chore", "fourth-chore", "prepared-amber-lucky-otter", "ready", "tributary: stream"),
		portItems + "c0014/check.sh":                portCheck,
		portItems + "c0014/acceptance/ok.spec.luau": "--!strict\n",
	})
	f.approve("c0011")
	f.approve("c0014")
	f.write(f.fake+"/mode", "script")
	f.write(f.fake+"/script.sh", `set -ex
if [ -f "$FAKE_DIR/nested" ]; then cp "$FAKE_DIR/review.md" "$ZN_DISPATCH_DIR/review.md"; exit 0; fi
touch "$FAKE_DIR/nested"
said=$(./zn new raft chore second-raft --project z-nile c0011 c0014)
id=$(printf '%s\n' "$said" | sed -n 's|.*rafts/\(R[0-9]*\)/.*|\1|p' | head -n 1)
dir=".cache/plumbing/$id/.trackers/z-nile/rafts/$id"
doc="$dir/$id.md"
{ sed '/^## Theme/,$d' "$doc"; printf '## Theme\nOne theme.\n\n## Order & dependencies\n1. c0011\n2. c0014\n'; } > "$doc.new"; mv "$doc.new" "$doc"
g=$(sed -n 's/^grouped: //p' "$doc")
printf '# Review 001: %s (raft mode)\n\nGrouped: %s\n\nnone\n\nVerdict: approve\n' "$id" "$g" > "$FAKE_DIR/review.md"
unset ZN_STAGE_DIR
./zn dispatch zz-review "$id" --mode raft --cli claude > "$FAKE_DIR/second" 2>&1; echo "nested: exit $?"
./zn status "$id" prepared
./zn land --raft "$id" -m "tracker: raft $id"
echo "raft=$id"
`)
	code := f.zn(one("dispatch", "z-raft", "c0011", "--cli", "claude"))
	log := f.read(f.fake + "/log")
	second := f.read(f.fake + "/second")
	stageExpect(f, strings.Contains(log, "nested: exit 0"), "the raft's coherence review failed from the main checkout:\n%s", second)
	stageExpect(f, !strings.Contains(second, "author's worktree"), "the raft review refused the main checkout:\n%s", second)
	stageExpect(f, code == 0 && strings.Contains(log, "script=0"), "the dispatched raft step failed (exit %d):\n%s", code, log)
	id := ""
	for _, l := range strings.Split(log, "\n") {
		if v, ok := strings.CutPrefix(l, "raft="); ok {
			id = v
		}
	}
	review := f.git(f.origin, "show", "main:.trackers/z-nile/rafts/"+id+"/design-review-001.md")
	stageExpect(f, id != "" && strings.Contains(review, "Verdict: approve"), "origin's raft %q has no filed coherence review", id)
}

// stagePath is id's stage under the fixture's main checkout.
func stagePath(f *fx, id string) string { return f.main + "/.cache/plumbing/" + id }

// stageZn runs one command and returns its exit code and the record of it.
func stageZn(f *fx, args ...string) (int, string) {
	before := f.out.Len()
	code := f.zn(one(args...))
	return code, f.out.String()[before:]
}

// stageShow is a file of origin's main, and whether it is there.
func stageShow(f *fx, path string) (string, bool) {
	cmd := exec.Command(portGit(f.t), "show", "main:"+path)
	cmd.Dir, cmd.Env = f.origin, f.env(nil)
	out, err := cmd.Output()
	return string(out), err == nil
}

// stageReady seeds c0014 prepared beside c0011, and approves both: they can be rafted.
func stageReady(f *fx) {
	f.t.Helper()
	f.seed(map[string]string{
		portItems + "c0014/c0014.md":                portDoc("c0014", "Fourth chore", "fourth-chore", "prepared-amber-lucky-otter", "ready", "tributary: stream"),
		portItems + "c0014/check.sh":                portCheck,
		portItems + "c0014/acceptance/ok.spec.luau": "--!strict\n",
		portItems + "c0015/c0015.md":                portDoc("c0015", "Fifth chore", "fifth-chore", "prepared-amber-lucky-heron", "ready", "tributary: stream"),
		portItems + "c0015/check.sh":                portCheck,
		portItems + "c0015/acceptance/ok.spec.luau": "--!strict\n",
	})
	for _, id := range []string{"c0011", "c0014", "c0015"} {
		f.approve(id)
	}
}

// stageRaft makes a raft of the issues given from the main checkout and returns its id.
func stageRaft(f *fx, slug string, ids ...string) string {
	f.t.Helper()
	code, said := stageZn(f, append([]string{"new", "raft", "chore", slug, "--project", "z-nile"}, ids...)...)
	m := regexp.MustCompile(`rafts/(R\d{4})/`).FindStringSubmatch(said)
	stageExpect(f, code == 0 && m != nil, "zn new raft %s: exit %d", slug, code)
	return m[1]
}

// stageTheme writes the staged raft's Theme and Order & dependencies for the members given.
func stageTheme(f *fx, id string, members ...string) {
	f.t.Helper()
	file := stagePath(f, id) + "/.trackers/z-nile/rafts/" + id + "/" + id + ".md"
	doc := f.read(file)
	at := strings.Index(doc, "\n## Theme")
	stageExpect(f, at >= 0, "the staged raft %s has no Theme section", id)
	order := ""
	for i, m := range members {
		order += fmt.Sprintf("%d. %s\n", i+1, m)
	}
	f.write(file, doc[:at]+"\n## Theme\nOne theme.\n\n## Order & dependencies\n"+order)
}

// stageCovered writes a coherence review of raft id that quotes its staged grouped: record.
func stageCovered(f *fx, id, review string) {
	f.t.Helper()
	dir := stagePath(f, id) + "/.trackers/z-nile/rafts/" + id
	grouped := ""
	for _, line := range strings.Split(f.read(dir+"/"+id+".md"), "\n") {
		if v, ok := strings.CutPrefix(line, "grouped: "); ok {
			grouped = v
		}
	}
	f.write(dir+"/"+review, "# Review: "+id+" (raft mode)\n\nGrouped: "+grouped+"\n\nnone\n\nVerdict: approve\n")
}

// stageLanded makes and lands a prepared one-member raft of id.
func stageLanded(f *fx, slug, id string) string {
	f.t.Helper()
	r := stageRaft(f, slug, id)
	stageTheme(f, r, id)
	code, _ := stageZn(f, "status", r, "prepared")
	stageExpect(f, code == 0, "zn status %s prepared: exit %d", r, code)
	code, _ = stageZn(f, "land", "--raft", r)
	stageExpect(f, code == 0, "zn land --raft %s: exit %d", r, code)
	return r
}

// TestStageRaftKeepsItsCheckAndRecord: a raft's landing may not rewrite its check.sh beyond the template's, remove
// it, or write the raft's own record; each refusal leaves origin's main as it was (final-review-001 F1).
func TestStageRaftKeepsItsCheckAndRecord(t *testing.T) {
	t.Parallel()
	f := stageFx(t, "raft-check")
	stageReady(f)
	id := stageRaft(f, "tampered-raft", "c0011")
	stageTheme(f, id, "c0011")
	code, _ := stageZn(f, "status", id, "prepared")
	stageExpect(f, code == 0, "zn status %s prepared: exit %d", id, code)
	dir := stagePath(f, id) + "/.trackers/z-nile/rafts/" + id
	check := f.read(dir + "/check.sh")
	before := f.git(f.origin, "rev-parse", "main")
	refused := func(what, named string) {
		f.t.Helper()
		code, said := stageZn(f, "land", "--raft", id)
		stageExpect(f, code != 0, "land --raft took %s", what)
		stageExpect(f, strings.Contains(said, named), "the refusal of %s does not name %q", what, named)
		stageExpect(f, f.git(f.origin, "rev-parse", "main") == before, "a refused raft (%s) moved origin's main", what)
	}
	f.write(dir+"/check.sh", "#!/usr/bin/env bash\necho ARBITRARY\n")
	refused("a check.sh that is not the template's", "check.sh")
	if err := os.Remove(dir + "/check.sh"); err != nil {
		t.Fatal(err)
	}
	refused("a removed check.sh", "check.sh")
	f.write(dir+"/check.sh", check)
	f.write(dir+"/provenance.md", "# Provenance: "+id+"\n\n| when | event | actor | detail |\n|---|---|---|---|\n| 2026-01-01 00:00 | ranked | human:forged | rank=1 |\n")
	refused("a raft's own record", "provenance.md")
	if err := os.Remove(dir + "/provenance.md"); err != nil {
		t.Fatal(err)
	}
	code, said := stageZn(f, "land", "--raft", id)
	stageExpect(f, code == 0, "the raft with its own check.sh back did not land:\n%s", said)
}

// TestStageRaftUnfoldAndPartialRecombine: from the main checkout a partial recombine lands (the other raft keeps the
// member it was not asked for), an unfold of a raft's last member lands and empties it, and an unfold from a retired
// raft clears the member's raft: line on origin's main (final-review-001 F2).
func TestStageRaftUnfoldAndPartialRecombine(t *testing.T) {
	t.Parallel()
	f := stageFx(t, "raft-partial")
	stageReady(f)
	keeper := stageLanded(f, "keeper-raft", "c0011")
	other := stageRaft(f, "other-raft", "c0014", "c0015")
	stageTheme(f, other, "c0014", "c0015")
	stageCovered(f, other, "design-review-001.md")
	code, said := stageZn(f, "status", other, "prepared")
	stageExpect(f, code == 0, "zn status %s prepared: exit %d\n%s", other, code, said)
	code, said = stageZn(f, "land", "--raft", other)
	stageExpect(f, code == 0, "zn land --raft %s: exit %d\n%s", other, code, said)

	code, said = stageZn(f, "recombine", keeper, other, "c0014")
	stageExpect(f, code == 0, "zn recombine %s %s c0014: exit %d\n%s", keeper, other, code, said)
	stageTheme(f, keeper, "c0011", "c0014")
	stageCovered(f, keeper, "design-review-001.md")
	code, said = stageZn(f, "status", keeper, "prepared")
	stageExpect(f, code == 0, "zn status %s prepared after a partial recombine: exit %d\n%s", keeper, code, said)
	code, said = stageZn(f, "land", "--raft", keeper)
	stageExpect(f, code == 0, "a partial recombine did not land: exit %d\n%s", code, said)
	doc, _ := stageShow(f, portItems+"c0014/c0014.md")
	stageExpect(f, strings.Contains(doc, "raft: "+keeper), "c0014 did not move into %s", keeper)
	otherDoc, ok := stageShow(f, ".trackers/z-nile/rafts/"+other+"/"+other+".md")
	stageExpect(f, ok && strings.Contains(otherDoc, "\nissues: [c0015]\n"), "%s does not keep c0015 alone:\n%s", other, otherDoc)

	// the other raft's last member leaves: the landing empties it
	code, said = stageZn(f, "unfold", other, "c0015")
	stageExpect(f, code == 0, "zn unfold %s c0015: exit %d\n%s", other, code, said)
	code, said = stageZn(f, "land", "--raft", other)
	stageExpect(f, code == 0, "the unfold of %s's last member did not land: exit %d\n%s", other, code, said)
	doc, _ = stageShow(f, portItems+"c0015/c0015.md")
	stageExpect(f, !strings.Contains(doc, "raft: "+other), "c0015 is still in %s on origin's main", other)

	// a member of a retired raft leaves it from the main checkout
	f.seed(map[string]string{
		".trackers/z-nile/rafts/retired/R0090/R0090.md": portRaftDoc("R0090", "Gone raft", "gone-raft", "prepared-amber-lucky-crane", "c0016"),
		portItems + "c0016/c0016.md":                    strings.Replace(portDoc("c0016", "Sixth chore", "sixth-chore", "prepared-amber-lucky-finch", "ready", "tributary: stream"), "raft: \n", "raft: R0090\n", 1),
		portItems + "c0016/check.sh":                    portCheck,
	})
	code, said = stageZn(f, "unfold", "R0090", "c0016")
	stageExpect(f, code == 0, "zn unfold from a retired raft in the main checkout: exit %d\n%s", code, said)
	doc, _ = stageShow(f, portItems+"c0016/c0016.md")
	stageExpect(f, strings.Contains(doc, "id: c0016") && !strings.Contains(doc, "R0090"), "c0016 still names the retired R0090 on origin's main:\n%s", doc)
	_, err := os.Stat(stagePath(f, "R0090"))
	stageExpect(f, os.IsNotExist(err), "the retired raft's unfold opened a stage")
}

// stagePrepared claims id from the main checkout, stages it, makes its design ready and records it prepared; it
// returns the staged item's folder.
func stagePrepared(f *fx, id string) string {
	f.t.Helper()
	f.seed(map[string]string{portItems + id + "/idea-review-001.md": "# Idea review 001\n\n## Findings\n\nnone\n\n## Verdict\n\napprove\n"})
	for _, args := range [][]string{{"status", id, "preparing"}, {"stage", id, "--kind", "prep"}} {
		code, said := stageZn(f, args...)
		stageExpect(f, code == 0, "zn %s: exit %d\n%s", strings.Join(args, " "), code, said)
	}
	dir := stagePath(f, id) + "/" + portItems + id
	doc := strings.Replace(f.read(dir+"/"+id+".md"), "design: draft", "design: ready", 1)
	doc = strings.Replace(doc, "\n## Design\n", "\n## Steelman\nSimpler: none simpler.\n\n## Design\n", 1)
	f.write(dir+"/"+id+".md", doc)
	f.write(dir+"/acceptance/ok.spec.luau", "--!strict\n")
	code, said := stageZn(f, "status", id, "prepared")
	stageExpect(f, code == 0, "zn status %s prepared on its stage: exit %d\n%s", id, code, said)
	return dir
}

// TestStagePrepStaticChecks: a staged prep lands only when its check.sh passes the lint, its Luau passes stylua and
// selene, and its lessons pass the lessons check, as a prep pull request's branch gate required; each refusal
// leaves origin's main as it was (final-review-001 F5).
func TestStagePrepStaticChecks(t *testing.T) {
	t.Parallel()
	f := stageFx(t, "prep-static")
	dir := stagePrepared(f, "c0010")
	stage := stagePath(f, "c0010")
	before := f.git(f.origin, "rev-parse", "main")
	refused := func(what, file, text, named string) {
		f.t.Helper()
		was, had := "", false
		if raw, err := os.ReadFile(file); err == nil {
			was, had = string(raw), true
		}
		f.write(file, text)
		code, said := stageZn(f, "land", "--prep", "c0010")
		stageExpect(f, code != 0, "land --prep took %s", what)
		stageExpect(f, strings.Contains(said, named), "the refusal of %s does not name %q:\n%s", what, named, said)
		stageExpect(f, f.git(f.origin, "rev-parse", "main") == before, "a refused prep (%s) moved origin's main", what)
		if had {
			f.write(file, was)
		} else if err := os.Remove(file); err != nil {
			f.t.Fatal(err)
		}
	}
	refused("a Luau spec that does not parse", dir+"/acceptance/ok.spec.luau", "local broken === ???\n", "ok.spec.luau")
	refused("a check.sh naming a missing path", dir+"/check.sh", "#!/usr/bin/env bash\ncheck \"AC1: it holds\" lune run tests/run -- tests/nonexistent_probe.spec.luau\nfinish\n", "nonexistent_probe")
	refused("a lesson with no frontmatter", stage+"/z-nile/skills/z-design/lessons/broken-lesson.md", "no frontmatter at all\n", "broken-lesson")
	code, said := stageZn(f, "land", "--prep", "c0010")
	stageExpect(f, code == 0, "the clean prep did not land:\n%s", said)
}
