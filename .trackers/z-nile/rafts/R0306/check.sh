#!/usr/bin/env bash
# Exit criteria for R0306. SEQUESTERED: never edit during execution.
# Runs the raft's project gate, every member issue's check.sh, then raft-level end-to-end checks.
# ac.sh runs this from the raft's project home (pickman/, z-nile/); $ZN_ROOT is the repository root. The project's gate
# proves that project alone; a game pull request's merger runs `z-nile/check.sh --full`, which covers the others (c0120).
source "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/z-nile/lib/ac.sh"

check "RC0: project gate passes (affected)" "$ZN_ROOT/z-nile/check.sh" --project z-nile --affected
# every issue naming this raft, including emergent ones
for dir in $("$ZN_ROOT/zn" members R0306); do
  check "RC0: $(basename "$dir") acceptance checks pass" bash "$dir/check.sh"
done

check "RC0: acceptance specs will survive promotion into tests/" "$ZN_ROOT/zn" promote-check R0306

Z="$ZN_ROOT/z-nile"
check "RC1: the embedded z-work copy equals the skill" cmp "$Z/skills/z-work/SKILL.md" "$Z/go/internal/cmd/work/z-work.md"
check "RC2: codeChecks lists Avoid list then Taste" bash -c "grep -A1 '\"Avoid list\",' '$Z/go/internal/dispatch/prompt.go' | grep -q '\"Taste\",'"
D="$Z/go/internal/cmd/work/testdata/decisions.jsonl"
check "RC2: the 15 records holding the brief twice (why and report) end all 30 copies with Avoid list, Taste" bash -c "! grep -q 'Overrides, Mutants)' '$D' && [ \"\$(grep -c 'Overrides, Mutants, Avoid list, Taste)' '$D')\" = 15 ] && [ \"\$(grep -o 'Overrides, Mutants, Avoid list, Taste)' '$D' | wc -l | tr -d ' ')\" = 30 ]"
check "RC3: zz-review Design mode has 13 Avoid list then 14 Taste" bash -c "awk '/^## Design mode/{f=1;next} /^## /{f=0} f&&/^13\. \*\*Avoid list\*\*/{a=NR} f&&/^14\. \*\*Taste\*\*/{t=NR} END{exit !(a&&t&&a<t)}' '$Z/skills/zz-review/SKILL.md'"
check "RC3: zz-review Code mode has 17 Avoid list then 18 Taste" bash -c "awk '/^## Code mode/{f=1;next} /^## /{f=0} f&&/^17\. \*\*Avoid list\*\*/{a=NR} f&&/^18\. \*\*Taste\*\*/{t=NR} END{exit !(a&&t&&a<t)}' '$Z/skills/zz-review/SKILL.md'"
check "RC4: z-work has Handoff before Guess mode" bash -c "awk '/^## Handoff \(f0627\)/{h=NR} /^## Guess mode/{g=NR} END{exit !(h && g && h<g)}' '$Z/skills/z-work/SKILL.md'"
check "RC4: zz-rules has Choice prompts before Progress display" bash -c "awk '/^## Choice prompts/{c=NR} /^## Progress display/{p=NR} END{exit !(c && p && c<p)}' '$Z/skills/zz-rules/SKILL.md'"
check "RC5: zz-arch rule 5 names internal/briefs, then internal/taste" bash -c "awk '/^5\. /{f=1} f&&/^6\. /{exit} f' '$Z/skills/zz-arch/SKILL.md' | tr '\n' ' ' | grep -q 'internal/briefs.*internal/taste'"
check "RC6: z-design step 2 has Avoid lists before Taste" bash -c "awk '/^## 2\. /{f=1;next} /^## /{f=0} f&&/^\*\*Avoid lists\*\*/{a=NR} f&&/^\*\*Taste\*\*/{t=NR} END{exit !(a&&t&&a<t)}' '$Z/skills/z-design/SKILL.md'"
check "RC6: the README has Design checklists, Steelman and Avoid, then Owner taste" bash -c "awk '/^## Design checklists\$/{d=NR} /^## Steelman and Avoid\$/{s=NR} /^## Owner taste\$/{t=NR} END{exit !(d&&s&&t&&d<s&&s<t)}' '$Z/README.md'"

# check "RCn: <end-to-end statement>" <command>

finish
