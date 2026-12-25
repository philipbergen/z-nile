# decisions

## D1 | design | 2026-12-25 | Dynamic contractHeads lookup without production changes
- Trigger: choice
- Choice: Read contractHeads directly from z-nile/go/internal/trackerfmt/contract.go with a fail-closed regex parser in the Go acceptance files, and export sealcore.contractHash/approvalRecord for the 10 Luau specs
- Alternatives: Add a new zn contract-hash CLI subcommand or public non-internal Go helper package; rewrite promoted check.sh files to run inside z-nile/go
- Pros: Zero production code or CLI changes (honors Non-goals strictly), works identically on 5-section main and 3-section f0704, fast in-process read
- Cons: Tiny regex parser over the single contractHeads declaration in contract.go duplicated across the standalone Go test files
- Ref: none

## D2 | design | 2026-12-25 | Mask 12-hex contract digest in c0594 and porttest goldens
- Trigger: choice
- Choice: Add fail-closed portContractDigest masker in both byte-identical port_golden_test.go twins (preserving c0716 anchors) and replace only the digest token in both 8-file golden sets
- Alternatives: Re-capture goldens during f0704 (would break main before f0704 or require a legacy fallback); drop the contract digest line from approve output
- Pros: Follows the existing portQuestions and portIdeaHint masking pattern, keeps both 5-section main and 3-section f0704 green, and preserves c0716 twin equality
- Cons: Updates 16 golden files (8 c0594 + 8 porttest) while leaving 4 pre-existing unrelated dispatch diffs alone
- Ref: none

## D3 | implementation | 2026-12-25 | Accept complete or finished in c0283/active-layer.spec.luau
- Trigger: assumption
- Choice: Accept complete or finished from zn stack
- Alternatives: Block on a separate chore ticket; revert stack.go
- Pros: Unblocks AC3 without changing production code; complete strictly implies finished on layers: reviewed rafts
- Cons: Accepts both the pre-c0248 and post-c0248 stack state labels
- Ref: none
