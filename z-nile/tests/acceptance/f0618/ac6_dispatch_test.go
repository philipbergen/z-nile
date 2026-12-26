// f0618 AC6: under ./zn dispatch, z-design, z-raft and a design zz-review run in the main checkout with the item's
// stage and no .worktree/ step checkout; the broker lands a validated prep (kind prep) or raft (kind raft) on
// origin/main with no pull request when origin/main's auto_merge allows it, so the chain goes on to z-ready; with
// auto_merge = [] the step stops at the human gate (exit 4) with the stage kept and the human's ./zn land --prep
// named, and a step that unsets the broker variables to land itself is refused; zn land refuses a staged source file
// under dispatch (the client's refusal: the broker's own refusals are pinned in internal/cmd/dispatch by
// ac6_broker_test.go, and the tripwire's accept rule in internal/trackerstate by ac6_trackerstate_test.go); vetMain
// still trips (exit 5) on a tampered ready item's check.sh and on the run's own target landed by any way but its
// broker, and passes a concurrent valid draft-to-ready prep of another item; a risky staged design is reviewed by the
// risky reviewer's model; a staged unruled open bullet ends the chain at exit 3; and a retry keeps what the stage
// holds (design-review-002 F3, F6, F9).
// SEQUESTERED: check.sh runs it inside a copy of z-nile/go, in internal/porttest, with porttest_helpers_test.go.
package porttest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// f18DesignScript is a worktree-free z-design of c0010: claim, edit the stage, record it prepared, publish it.
// c0372 override: ./zn land renamed to ./zn publish.
const f18DesignScript = `set -ex
./zn status c0010 preparing
d="$ZN_STAGE_DIR/` + portItems + `c0010"
sed -i.bak -e 's/^design: draft/design: ready/' "$d/c0010.md"; rm -f "$d/c0010.md.bak"
mkdir -p "$d/acceptance"; echo '--!strict' > "$d/acceptance/ok.spec.luau"
./zn status c0010 prepared
./zn publish --prep c0010 -m "tracker: prep c0010 First chore"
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
	f18IdeaReview(f, "c0010")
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
	f18Expect(f, strings.Contains(said, "zn publish --prep c0010"), "the gate does not name the human's ./zn publish --prep c0010")
	doc, _ := f18Show(f, "main", portItems+"c0010/c0010.md")
	f18Expect(f, strings.Contains(doc, "design: draft"), "the prep landed past auto_merge = []")
	f18Expect(f, f18Ref(f, f.main, "refs/zn/stage/c0010") != "", "the gate dropped the validated stage")
	f18StepWorktrees(f, "the gated design")
	code, _ = f18Zn(f, one("publish", "--prep", "c0010"))
	f18Expect(f, code == 0, "the human's ./zn publish --prep c0010: exit %d", code)
	doc, _ = f18Show(f, "main", portItems+"c0010/c0010.md")
	f18Expect(f, strings.Contains(doc, "design: ready"), "the human's land did not land the prep")
}

// f18AfterLand is what the step's script printed from its zn publish on.
func f18AfterLand(f *fx) string {
	f.t.Helper()
	log := f.read(f.fake + "/log")
	at := strings.Index(log, "+ ./zn publish --prep c0010")
	if at < 0 {
		at = strings.Index(log, "+ env -u ZN_PUBLISH_BROKER -u ZN_PUBLISH_TOKEN ./zn publish --prep c0010")
	}
	f18Expect(f, at >= 0, "the step's script never ran its zn publish:\n%s", log)
	return log[at:]
}

func TestF0618AC6_DispatchClientRefuses(t *testing.T) {
	f := f18Fx(t, "dispatch-refused")
	f18Designer(f, strings.Replace(f18DesignScript, "./zn publish --prep", "mkdir -p \"$ZN_STAGE_DIR/z-nile/lib\"; echo '# not a prep' > \"$ZN_STAGE_DIR/z-nile/lib/x.sh\"\n./zn publish --prep", 1))
	before := f.git(f.origin, "rev-parse", "main")
	code, _ := f18Zn(f, one("dispatch", "c0010", "--cli", "claude"))
	f18Expect(f, code != 0 && code != 5, "a staged source file: the chain ended %d (want a refusal, not success and not the tripwire)", code)
	f18Expect(f, strings.Contains(f18AfterLand(f), "z-nile/lib/x.sh"), "zn publish --prep's refusal under dispatch does not name z-nile/lib/x.sh")
	doc, _ := f18Show(f, "main", portItems+"c0010/c0010.md")
	f18Expect(f, strings.Contains(doc, "design: draft"), "the broker landed a prep that carried a source file")
	x, _ := f18Show(f, "main", "z-nile/lib/x.sh")
	f18Expect(f, x == "# x\n", "the staged source file reached origin's main")
	f18Expect(f, f.git(f.origin, "log", "-1", "--format=%s", "main") != "tracker: prep c0010 First chore", "the refused prep reached origin (main was %s)", before)
}

func TestF0618AC6_DispatchGateBypassRefused(t *testing.T) {
	f := f18Fx(t, "dispatch-bypass")
	f.seed(map[string]string{".models.toml": strings.Replace(portModels, `auto_merge = ["prep"]`, `auto_merge = []`, 1)})
	f18Designer(f, strings.Replace(f18DesignScript, "./zn publish --prep", "env -u ZN_PUBLISH_BROKER -u ZN_PUBLISH_TOKEN ./zn publish --prep", 1))
	code, _ := f18Zn(f, one("dispatch", "c0010", "--cli", "claude"))
	f18Expect(f, code != 0, "a step that unset the broker variables landed its own prep past auto_merge = []")
	f18Expect(f, strings.Contains(f18AfterLand(f), "inside a dispatched step a publish goes through the run's broker"), "the publish with no broker inside a step was not refused for that")
	doc, _ := f18Show(f, "main", portItems+"c0010/c0010.md")
	f18Expect(f, strings.Contains(doc, "design: draft"), "the prep reached origin's main past auto_merge = []")
}

func TestF0618AC6_DispatchOwnTargetTrips(t *testing.T) {
	// the step lands its own target from the second clone, past its broker: valid content, wrong way. The
	// document-only move is one today's first accept rule takes, so the own-target rule must come before the accept
	// rules (design-review-003 F3); the move with an acceptance spec is one only the fourth rule could take.
	for name, extra := range map[string]string{
		"own-target-doc":  "",
		"own-target-spec": "mkdir -p " + portItems + "c0010/acceptance; echo '--!strict' > " + portItems + "c0010/acceptance/ok.spec.luau\n",
	} {
		f := f18Fx(t, "dispatch-"+name)
		f18Designer(f, `set -ex
./zn status c0010 preparing
cd "$FAKE_DIR/../other"; git pull -q --ff-only
sed -i.bak -e 's/^design: draft/design: ready/' -e 's/^status: new-/status: prepared-/' `+portItems+`c0010/c0010.md; rm -f `+portItems+`c0010/c0010.md.bak
`+extra+`git add -A; git commit -qm "tracker: prep c0010 First chore"; git push -q origin HEAD:main
`)
		code, _ := f18Zn(f, one("dispatch", "z-design", "c0010", "--cli", "claude"))
		f18Expect(f, code == 5, "%s: the run's own target landed past its broker did not trip vetMain (exit %d)", name, code)
	}
}

func TestF0618AC6_DispatchOpenBulletStops(t *testing.T) {
	f := f18Fx(t, "dispatch-open-bullet")
	f18Designer(f, `set -ex
./zn status c0010 preparing
d="$ZN_STAGE_DIR/`+portItems+`c0010"
awk 'p && /^none$/ { print "- F1: the file is wrong. Answer: it is right. Decision: which file."; p = 0; next } { print } /^## Open to the human$/ { p = 1 }' "$d/c0010.md" > "$d/c0010.md.new"
mv "$d/c0010.md.new" "$d/c0010.md"
grep -q '^- F1: the file is wrong' "$d/c0010.md"
`)
	code, _ := f18Zn(f, one("dispatch", "z-design", "c0010", "--cli", "claude"))
	log := f.read(f.fake + "/log")
	f18Expect(f, strings.Contains(log, "script=0"), "the script could not stage the open bullet:\n%s", log)
	f18Expect(f, code == 3, "a staged unruled open bullet ended the chain %d, not 3", code)
	_, err := os.Stat(f.main + "/.cache/plumbing/c0010/" + portItems + "c0010/c0010.md")
	f18Expect(f, err == nil, "the stop dropped the stage")
	f18StepWorktrees(f, "the open bullet's stop")
}

func TestF0618AC6_DispatchTripwire(t *testing.T) {
	f := f18Fx(t, "dispatch-tripwire")
	f.seed(map[string]string{
		portItems + "c0014/c0014.md": portDoc("c0014", "Fourth chore", "fourth-chore", "new-amber-lucky-otter", "draft", "tributary: stream"),
		portItems + "c0014/check.sh": portCheck,
	})
	// another terminal lands a valid draft-to-ready prep of c0014 while the step runs: that is no tamper. It adds an
	// acceptance spec, so only the fourth accept rule (IsValidDraftToReadyPrep) can take it (design-review-003 F3).
	concurrent := `cd "$FAKE_DIR/../other"; git pull -q --ff-only
sed -i.bak -e 's/^design: draft/design: ready/' -e 's/^status: new-/status: prepared-/' ` + portItems + `c0014/c0014.md; rm -f ` + portItems + `c0014/c0014.md.bak
mkdir -p ` + portItems + `c0014/acceptance; echo '--!strict' > ` + portItems + `c0014/acceptance/ok.spec.luau
git add -A; git commit -qm "tracker: prep c0014 Fourth chore"; git push -q origin HEAD:main
cd "$FAKE_DIR/../main"
`
	f18Designer(f, concurrent+f18DesignScript)
	code, _ := f18Zn(f, one("dispatch", "z-design", "c0010", "--cli", "claude"))
	f18Expect(f, code != 5 && code != 6, "vetMain tripped on a concurrent valid draft-to-ready prep")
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
	f18Expect(g, code == 5 || code == 6, "a tampered check.sh of a ready item did not trip or pause vetMain (exit %d)", code)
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
said=$(./zn new raft chore second-raft --project z-nile c0011 c0014)
id=$(printf '%s\n' "$said" | sed -n 's|.*rafts/\(R[0-9]*\)/.*|\1|p' | head -n 1)
dir=".cache/plumbing/$id/.trackers/z-nile/rafts/$id"
doc="$dir/$id.md"
{ sed '/^## Theme/,$d' "$doc"; printf '## Theme\nOne theme.\n\n## Order & dependencies\n1. c0011\n2. c0014\n'; } > "$doc.new"; mv "$doc.new" "$doc"
g=$(sed -n 's/^grouped: //p' "$doc")
printf '# Review 001: %s (raft mode)\n\nGrouped: %s\n\nnone\n\nVerdict: approve\n' "$id" "$g" > "$dir/design-review-001.md"
./zn status "$id" prepared
./zn publish --raft "$id" -m "tracker: raft $id"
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
	// a risky design review has a model of its own, so the log tells the staged risk apart from origin's normal
	models := strings.Replace(portModels, "[activities.design-review]\nmax_tokens = 500000\nall = \"heavy\"", "[activities.design-review]\nmax_tokens = 500000\neasy = \"heavy\"\nnormal = \"heavy\"\nrisky = \"light\"", 1)
	f18Expect(f, models != portModels, "portModels has no [activities.design-review] all = \"heavy\" block to split")
	f.seed(map[string]string{".models.toml": models})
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
	f18Expect(f, strings.Contains(second, "claude-light"), "the nested review of the staged risky design did not run on the risky reviewer's model (claude-light):\n%s", second)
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
./zn publish --capture "$id" -m "tracker: new $id small thing"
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
