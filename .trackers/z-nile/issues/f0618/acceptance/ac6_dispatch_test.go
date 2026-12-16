// f0618 AC6: under ./zn dispatch, z-design, z-raft and a design zz-review run in the main checkout with the item's
// stage and no .worktree/ step checkout; the broker lands a validated prep (kind prep) or raft (kind raft) on
// origin/main with no pull request when origin/main's auto_merge allows it, so the chain goes on to z-ready; with
// auto_merge = [] the step stops at the human gate (exit 4) with the stage kept and the human's ./zn land --prep
// named; the broker refuses a staged source file; vetMain still trips (exit 5) on a tampered ready item's check.sh
// and passes a concurrent valid draft-to-ready prep; and a retry keeps what the stage holds.
// SEQUESTERED: check.sh runs it inside a copy of z-nile/go, in internal/porttest, with porttest_helpers_test.go.
package porttest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// f18DesignScript is a worktree-free z-design of c0010: claim, edit the stage, record it prepared, land it.
const f18DesignScript = `set -ex
./zn status c0010 preparing
d="$ZN_STAGE_DIR/` + portItems + `c0010"
sed -i.bak -e 's/^design: draft/design: ready/' "$d/c0010.md"; rm -f "$d/c0010.md.bak"
mkdir -p "$d/acceptance"; echo '--!strict' > "$d/acceptance/ok.spec.luau"
./zn status c0010 prepared
./zn land --prep c0010 -m "tracker: prep c0010 First chore"
`

// f18StepWorktrees are the step worktrees a tracker-only step used to make.
func f18StepWorktrees(f *fx, what string) {
	f.t.Helper()
	ents, _ := os.ReadDir(filepath.Join(f.main, ".worktree"))
	for _, e := range ents {
		for _, p := range []string{"prep-", "capture-", "raft-", ".approve-"} {
			f18Expect(f, !strings.HasPrefix(e.Name(), p), "%s made .worktree/%s", what, e.Name())
		}
	}
	st := f.git(f.main, "status", "--porcelain", "--untracked-files=all")
	f18Expect(f, st == "", "%s left the main checkout dirty:\n%s", what, st)
}

func f18Designer(f *fx, script string) {
	f.seed(map[string]string{portItems + "c0010/idea-review-001.md": "# Idea review 001\n\n## Findings\n\nnone\n\n## Verdict\n\napprove\n"})
	f.write(f.fake+"/mode", "script")
	f.write(f.fake+"/script.sh", script)
}

func TestF0618AC6_DispatchDesignLands(t *testing.T) {
	f := f18Fx(t, "dispatch-design")
	f18Designer(f, f18DesignScript)
	_, said := f18Zn(f, one("dispatch", "c0010", "--cli", "claude"))
	log := f.read(f.fake + "/log")
	f18Expect(f, strings.Contains(log, "cli=claude mode=script cwd="+f.main+"\n"), "the design step did not run in the main checkout")
	f18Expect(f, strings.Contains(log, "script=0"), "the worktree-free design script failed")
	f18Expect(f, !strings.Contains(log, "gh pr"), "the chain went through a pull request")
	f18Expect(f, strings.Contains(said, "next: z-ready c0010"), "the chain did not go on to z-ready")
	doc, _ := f18Show(f, "main", portItems+"c0010/c0010.md")
	f18Expect(f, strings.Contains(doc, "design: ready") && strings.Contains(doc, "status: prepared-"), "origin's c0010 is not prepared:\n%s", doc)
	f18StepWorktrees(f, "the dispatched design")
}

func TestF0618AC6_DispatchHumanGate(t *testing.T) {
	f := f18Fx(t, "dispatch-gate")
	f.seed(map[string]string{".models.toml": strings.Replace(portModels, `auto_merge = ["prep"]`, `auto_merge = []`, 1)})
	f18Designer(f, f18DesignScript)
	code, said := f18Zn(f, one("dispatch", "c0010", "--cli", "claude"))
	f18Expect(f, code == 4, "with auto_merge = [] the chain ended %d, not at the human gate (4)", code)
	f18Expect(f, strings.Contains(said, "./zn land --prep c0010"), "the gate does not name the human's ./zn land --prep c0010")
	doc, _ := f18Show(f, "main", portItems+"c0010/c0010.md")
	f18Expect(f, strings.Contains(doc, "design: draft"), "the prep landed past auto_merge = []")
	f18Expect(f, f18Ref(f, f.main, "refs/zn/stage/c0010") != "", "the gate dropped the validated stage")
	f18StepWorktrees(f, "the gated design")
	code, _ = f18Zn(f, one("land", "--prep", "c0010"))
	f18Expect(f, code == 0, "the human's ./zn land --prep c0010: exit %d", code)
	doc, _ = f18Show(f, "main", portItems+"c0010/c0010.md")
	f18Expect(f, strings.Contains(doc, "design: ready"), "the human's land did not land the prep")
}

func TestF0618AC6_DispatchBrokerRefuses(t *testing.T) {
	f := f18Fx(t, "dispatch-refused")
	f18Designer(f, strings.Replace(f18DesignScript, "./zn land --prep", "echo '# not a prep' > \"$ZN_STAGE_DIR/z-nile/lib/x.sh\"\n./zn land --prep", 1))
	before := f.git(f.origin, "rev-parse", "main")
	code, _ := f18Zn(f, one("dispatch", "c0010", "--cli", "claude"))
	f18Expect(f, code != 0 && code != 5, "a staged source file: the chain ended %d (want a refusal, not success and not the tripwire)", code)
	doc, _ := f18Show(f, "main", portItems+"c0010/c0010.md")
	f18Expect(f, strings.Contains(doc, "design: draft"), "the broker landed a prep that carried a source file")
	x, _ := f18Show(f, "main", "z-nile/lib/x.sh")
	f18Expect(f, x == "# x\n", "the staged source file reached origin's main")
	f18Expect(f, f.git(f.origin, "log", "-1", "--format=%s", "main") != "tracker: prep c0010 First chore", "the refused prep reached origin (main was %s)", before)
}

func TestF0618AC6_DispatchTripwire(t *testing.T) {
	f := f18Fx(t, "dispatch-tripwire")
	f.seed(map[string]string{
		portItems + "c0014/c0014.md": portDoc("c0014", "Fourth chore", "fourth-chore", "new-amber-lucky-otter", "draft", "tributary: stream"),
		portItems + "c0014/check.sh": portCheck,
	})
	// another terminal lands a valid draft-to-ready prep of c0014 while the step runs: that is no tamper
	concurrent := `cd "$FAKE_DIR/../other"; git pull -q --ff-only
sed -i.bak -e 's/^design: draft/design: ready/' -e 's/^status: new-/status: prepared-/' ` + portItems + `c0014/c0014.md; rm -f ` + portItems + `c0014/c0014.md.bak
git commit -qam "tracker: prep c0014 Fourth chore"; git push -q origin HEAD:main
cd "$FAKE_DIR/../main"
`
	f18Designer(f, concurrent+f18DesignScript)
	code, _ := f18Zn(f, one("dispatch", "z-design", "c0010", "--cli", "claude"))
	f18Expect(f, code != 5, "vetMain tripped on a concurrent valid draft-to-ready prep")
	doc, _ := f18Show(f, "main", portItems+"c0010/c0010.md")
	f18Expect(f, strings.Contains(doc, "design: ready"), "the prep did not land beside the concurrent prep")

	g := f18Fx(t, "dispatch-tamper")
	tamper := `cd "$FAKE_DIR/../other"; git pull -q --ff-only
echo 'check "AC2: forged" true' >> ` + portItems + `c0011/check.sh
git commit -qam "tracker: c0011 check"; git push -q origin HEAD:main
cd "$FAKE_DIR/../main"
`
	f18Designer(g, tamper+f18DesignScript)
	code, _ = f18Zn(g, one("dispatch", "z-design", "c0010", "--cli", "claude"))
	f18Expect(g, code == 5, "a tampered check.sh of a ready item did not trip vetMain (exit %d)", code)
}

func TestF0618AC6_DispatchRetryKeepsStage(t *testing.T) {
	f := f18Fx(t, "dispatch-retry")
	f18Designer(f, `set -e
./zn status c0010 preparing
printf '# guesses\n- G1 (design, 2026-12-16): x Chose: y Why: z\n' > "$ZN_STAGE_DIR/`+portItems+`c0010/guesses.md"
printf '## Q1\nWhich?\n' > "$ZN_DISPATCH_DIR/questions.md"
`)
	code, _ := f18Zn(f, one("dispatch", "z-design", "c0010", "--cli", "claude"))
	f18Expect(f, code == 3, "a step that wrote questions ended %d, not 3", code)
	guesses := f.main + "/.cache/plumbing/c0010/" + portItems + "c0010/guesses.md"
	f.write(f.main+"/.cache/dispatch/c0010/questions.md", "## Q1\nWhich?\nAnswer: the first.\n")
	f.write(f.fake+"/mode", "ok")
	f18Zn(f, one("dispatch", "retry", "c0010", "--cli", "claude"))
	kept, err := os.ReadFile(guesses)
	f18Expect(f, err == nil && strings.Contains(string(kept), "G1 (design"), "the retry wiped the staged guesses.md")
	f18StepWorktrees(f, "the retried design")
}

func TestF0618AC6_DispatchRaftLands(t *testing.T) {
	f := f18Fx(t, "dispatch-raft")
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
said=$(./zn new raft chore second-raft c0011 c0014)
id=$(printf '%s\n' "$said" | sed -n 's|.*rafts/\(R[0-9]*\)/.*|\1|p' | head -n 1)
dir=".cache/plumbing/$id/.trackers/z-nile/rafts/$id"
doc="$dir/$id.md"
{ sed '/^## Theme/,$d' "$doc"; printf '## Theme\nOne theme.\n\n## Order & dependencies\n1. c0011\n2. c0014\n'; } > "$doc.new"; mv "$doc.new" "$doc"
g=$(sed -n 's/^grouped: //p' "$doc")
printf '# Review 001: %s (raft mode)\n\nGrouped: %s\n\nnone\n\nVerdict: approve\n' "$id" "$g" > "$dir/design-review-001.md"
./zn status "$id" prepared
./zn land --raft "$id" -m "tracker: raft $id"
echo "raft=$id"
`)
	code, _ := f18Zn(f, one("dispatch", "z-raft", "c0011", "--cli", "claude"))
	log := f.read(f.fake + "/log")
	f18Expect(f, code == 0 && strings.Contains(log, "script=0"), "the dispatched raft step failed (exit %d)", code)
	f18Expect(f, !strings.Contains(log, "gh pr"), "the raft went through a pull request")
	id := ""
	for _, l := range strings.Split(log, "\n") {
		if v, ok := strings.CutPrefix(l, "raft="); ok {
			id = v
		}
	}
	raft, ok := f18Show(f, "main", ".trackers/z-nile/rafts/"+id+"/"+id+".md")
	f18Expect(f, id != "" && ok && strings.Contains(raft, "status: prepared-"), "origin has no prepared raft %q", id)
	for _, member := range []string{"c0011", "c0014"} {
		doc, _ := f18Show(f, "main", portItems+member+"/"+member+".md")
		f18Expect(f, strings.Contains(doc, "raft: "+id), "origin's %s is not in %s", member, id)
	}
	f18StepWorktrees(f, "the dispatched raft")
}

func TestF0618AC6_DispatchNestedDesignReview(t *testing.T) {
	f := f18Fx(t, "dispatch-review")
	f18Designer(f, `if [ -f "$FAKE_DIR/nested" ]; then cp "$FAKE_DIR/review.md" "$ZN_DISPATCH_DIR/review.md"; exit 0; fi
touch "$FAKE_DIR/nested"
./zn status c0010 preparing
d="$ZN_STAGE_DIR/`+portItems+`c0010"
sed -i.bak -e 's/^risk: normal/risk: risky/' -e 's/^design: draft/design: reviewed/' "$d/c0010.md"; rm -f "$d/c0010.md.bak"
./zn dispatch zz-review c0010 --mode design --cli claude > "$FAKE_DIR/second" 2>&1; echo "nested: exit $?"
`)
	f.write(f.fake+"/review.md", portReview)
	f18Zn(f, one("dispatch", "z-design", "c0010", "--cli", "claude"))
	second := f.read(f.fake + "/second")
	log := f.read(f.fake + "/log")
	f18Expect(f, strings.Contains(log, "nested: exit 0"), "the nested design review failed:\n%s", second)
	f18Expect(f, !strings.Contains(second, "author's worktree"), "the nested review refused the main checkout:\n%s", second)
	_, err := os.Stat(f.main + "/.cache/plumbing/c0010/" + portItems + "c0010/design-review-001.md")
	f18Expect(f, err == nil, "the nested review was not filed into the stage")
	f18StepWorktrees(f, "the nested review")
}

func TestF0618AC6_DispatchCapture(t *testing.T) {
	f := f18Fx(t, "dispatch-capture")
	f.write(f.fake+"/mode", "script")
	f.write(f.fake+"/script.sh", `set -ex
said=$(./zn new issue c small-thing --project z-nile --desc "a small thing")
id=$(printf '%s\n' "$said" | sed -n 's|.*issues/\([cdf][0-9]*\)/.*|\1|p' | head -n 1)
./zn stage "$id" --kind capture
doc=".cache/plumbing/$id/`+portItems+`$id/$id.md"
printf '\n## Problem\n- The small thing is missing.\n' >> "$doc"
./zn land --capture "$id" -m "tracker: new $id small thing"
echo "captured=$id"
`)
	code, _ := f18Zn(f, one("dispatch", "new", "a small thing", "--cli", "claude"))
	log := f.read(f.fake + "/log")
	f18Expect(f, code == 0 && strings.Contains(log, "script=0"), "the dispatched capture failed (exit %d); the fake CLI logged:\n%s", code, log)
	f18Expect(f, strings.Contains(log, "cli=claude mode=script cwd="+f.main+"\n"), "the capture step did not run in the main checkout")
	f18Expect(f, !strings.Contains(log, "gh pr"), "the capture went through a pull request")
	id := ""
	for _, l := range strings.Split(log, "\n") {
		if v, ok := strings.CutPrefix(l, "captured="); ok {
			id = v
		}
	}
	doc, ok := f18Show(f, "main", portItems+id+"/"+id+".md")
	f18Expect(f, id != "" && ok && strings.Contains(doc, "The small thing is missing."), "origin has no capture %q:\n%s", id, doc)
	f18StepWorktrees(f, "the dispatched capture")
}
