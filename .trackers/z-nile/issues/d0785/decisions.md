# decisions

## D1 | design | 2026-12-26 | Fix sibling here-string at line 767 and guard empty go_test_pkgs
- Trigger: choice
- Choice: Replace both <<< redirections in z-nile/check.sh (lines 400 and 767) with < <(printf '%s\n' ...) and guard line 480 with ${go_test_pkgs[*]-}
- Alternatives: Fix only line 400 and defer line 767; or rewrite the parsing in Go
- Pros: Matches existing line 336 idiom, fixes the only sibling in the same file, avoids leaving a /tmp temp-file bug behind, and keeps the diff to 3 lines
- Cons: Also touches line 767 (introduced by c0614 rather than f0615) in the same file
- Ref: none
