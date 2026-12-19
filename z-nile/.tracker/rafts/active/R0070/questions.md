# R0070 questions

## Q1: c0194's approved files cannot land on today's gate

The restack of `R0070/1/c0194` onto current `main` stops before any conflict can be kept. c0194's approved contract puts the temp-tree maker in `z-nile/lib/tmp.luau` and `z-nile/lib/tmpcli.luau`, and its sequestered `callers.spec` copies `z-nile/lib/replace-file.pl`. Current `main` retired every Luau and Perl file under `z-nile/lib`: `./zn reach-check` refuses them, and `c0524/cutover-tree.spec` requires both lists to be empty. The sequestered specs cannot be edited during execution, and keeping those files fails the gate every later landing runs. The restack was aborted; no layer was pushed.

- **A. Rework c0194 onto current main (recommended).** Keep the captured outcome: temporary trees under `.cache/.tmp/`, `./zn tmp`, the SessionStart hook, and the jail. Move the implementation to Go so the cutover gate stays green, and rewrite the sequestered specs in that rework so they no longer require the retired Luau and Perl files. Cost: a design rework, a new approval, and the old layer is not reused as it stands.
- **B. Keep the approved Luau and Perl files, and exempt them from the cutover gate.** Change `reach-check` and `c0524/cutover-tree.spec` so `tmp.luau`, `tmpcli.luau`, and `replace-file.pl` may exist. Cost: this reverses the Go-only rule for those files, and it brings lib Perl back after the cutover removed it.
- **C. Land the old layer and leave the gate red.** Cost: R0070 cannot finish, and every later raft fails `reach-check`.

Recommendation: A. The owner already ruled that z-nile tooling is Go, and the sequestered specs can only change in a rework.
