#!/usr/bin/env bash
# Acceptance checks for f0629. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered acceptance suite (Go): here before `./zn done`, promoted to z-nile/tests/acceptance/f0629 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0629"
FENCE="$PWD/lib/fence.sh"

# Each check runs one AC's black-box Go tests (package f0629_acceptance_test) as command-line files from z-nile/go, with
# the shared helpers_test.go, inside the signal jail as the gate runs every Go test (pickman_signal_jail: on macOS no
# signal leaves the sandbox; zn eval ends its fakes' process groups), and with the tests' temporary folders (the built zn,
# the probes and every fixture) inside z-nile/.cache. Every CLI is a fake in a fixture's .cache/bin; no test starts a
# real model or touches a real skill. No Luau spec belongs to this item (owner ruling 2026-12-15: Go only).
accept() {
  local n=$1 file=$2 t rc=0
  mkdir -p "$PWD/.cache"
  t=$(mktemp -d "$PWD/.cache/f0629-gotest.XXXXXX") || return 1
  (source "$FENCE" && cd go && TMPDIR="$t" GOTELEMETRY=off pickman_signal_jail -- \
    go test -v -count=1 -timeout 30m -run "^TestF0629AC${n}_" "$A/$file" "$A/helpers_test.go") || rc=$?
  rm -rf "$t"
  return $rc
}

check "AC1: in a linked worktree, optimize measures the starting skill, gives the proposer the best SKILL.md each iteration, keeps an edit as one commit on eval-optimize/<target>-<stamp> only when the passed trials rise with no errored trial and the subject tokens stay within grader.md's optimize_cost_margin over the start's, reverts it otherwise, stops at the iteration cap or after 3 in a row with no kept edit, runs the holdout once after the last proposer call (only with a kept edit), offers a new local branch (an existing name gets -2) only when the final holdout is not below the start's (exit 0), else overfit or no edit kept (exit 1) or errored holdout trials (exit 4); a failed offer exits 6 with the diffs in the log; an errored start exits 4; its scratch commits run no git hook and its offer runs the checkout's own (a refusing one gives exit 6); its optimize folder survives its own measures however old and a killed loop's is swept; every iteration is logged in optimize-<date>.md with its diff; a dry run starts and writes nothing" \
  accept 1 ac1_loop_test.go
check "AC2: optimize exits 3 before any CLI, writing nothing, on a broken lock, a suite not of kind skill, a first instructions path that is not a skill, a missing, malformed or repeated optimize_cost_margin, the main checkout, ZN_DISPATCH, a skill, suite or instructions path differing from HEAD (also hidden by skip-worktree, assume-unchanged, an ignore rule or a clean filter), a proposer CLI that cannot confine its tools, a symlinked .cache/evals or optimize.lock, a log that cannot be opened, and while another optimize of the target holds its lock; a SKILL.md instructions path is accepted; usage errors exit 2 and bound values are accepted" \
  accept 2 ac2_refusals_test.go
check "AC3: the proposer's CLI runs with its tools limited to reading and editing files in a workspace of SKILL.md and results.md, with f0529's child environment, no repository, no git transport, no credentials, a scratch repository holding no suite object, and no gold or notes line, payload, holdout, checkout, work-root or suite path in its inputs, on the model .models.toml gives; an iteration touching any other path, a symlinked, removed or unchanged SKILL.md, or a failed proposer is discarded, logged with its diff and counted; edits to the checkout's cases, holdout, grader or lock (skip-worktree too), another file of either checkout, a hook, the config, or the scratch repository stop the run (exit 5) naming what changed; a tool call outside the workspace or of a tool not given stops it (exit 4), while edit text naming ../ or z-nile/evals/ is measured; planted attributes and a global filter change no committed byte; a reverted or errored candidate's answers never reach a later proposer; an interrupt in the proposer, a measure, the holdout or the offer returns 130 within 30 seconds; no holdout or branch follows any of them, and the checkout and origin never change" \
  accept 3 ac3_confinement_test.go
check "AC4: the cost cap counts every proposer, tuning and holdout token; an iteration starts only when spent + the largest iteration so far + the holdout estimate fit; the proposer is capped at what the cap leaves and a proposer that passes it, stopped or ended by itself, ends the run unmeasured; with no room for the holdout no branch is offered; a cap below the first iteration calls no proposer; the log and stdout state spent of the cap and any overrun" \
  accept 4 ac4_cost_test.go
check "AC5: zn eval --help, zz-rules' eval row and main-checkout sentence and zz-arch's layout name optimize, --max-cost, --max-iters, optimize_cost_margin, the log and the branch, say the proposer only reads and edits its own folder and the loop never pushes, keeping f0529's and f0628's strings; internal/eval and internal/cmd/eval are gofmt- and vet-clean, Go only, hold optimize.go, and carry a passing TestRuleO<n>_ test for each of O1-O24" \
  accept 5 ac5_wiring_test.go
check "AC6: the stable interfaces compile with the documented signatures and fields, modelstep's FilesOnly and ToolCalls included; ParseGrader reads optimize_cost_margin into basis points and refuses a malformed or repeated one; KeepEdit, PassedTrials, HoldoutEstimate, MayIterate, ProposerBudget, OptimizeBranch, OfferNames, SkillDiff, CheckWorkspace, ProposerPrompt, ResultsText with its redaction, ProposerContaminated and the log blocks follow the design; the files-only argv drops the permission bypass and only claude-cli claims it" \
  accept 6 ac6_interfaces_test.go

finish
