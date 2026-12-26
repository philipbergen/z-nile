# Trace: R0506

Commit: 362c8b06d415a68a47433fb2f4fb4ba9cd8c99a6

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0785:P1: Replace Bash 3.2 here-string done <<<go_sel in z-nile/check.sh:400 with process substitution so --plan works inside macOS sandbox-exec | .trackers/z-nile/issues/active/d0785/d0785.md:39 | .trackers/z-nile/issues/active/d0785/check.sh:44 | z-nile/check.sh:400 |
| d0785:AC1: `z-nile/check.sh` parses `go_sel` with pipe-backed process substitution (`< <(printf '%s\n' "$go_sel")`, verified via `test -p /dev/fd/0`), guards `${go_test_pkgs[*]-}` against empty-array `unbound variable` under `set -euo pipefail`, and preserves `--affected --plan` output under `/bin/bash`. (Promoted specs may not reference `sandbox-exec` due to `repo-fence`; verifying inside a `/tmp`-write-denying macOS jail is done manually in execution when unnested.) | .trackers/z-nile/issues/active/d0785/d0785.md:39 | .trackers/z-nile/issues/active/d0785/check.sh:44 | z-nile/check.sh:400 |
| d0785:AC2: `z-nile/check.sh` contains no Bash here-strings (`<<<`), preserves pipe-delimited `pending_cache_records` field parsing across empty and non-empty fields, and passes `/bin/bash -n`. | .trackers/z-nile/issues/active/d0785/d0785.md:62 | .trackers/z-nile/issues/active/d0785/check.sh:45 | z-nile/check.sh:767 |
| d0785:AC3: `z-nile/check.sh` passes `bash -n` and `z-nile/go/internal/proofcache` passes `go test -count=1` under `pickman_signal_jail`. | .trackers/z-nile/issues/active/d0785/d0785.md:144 | .trackers/z-nile/issues/active/d0785/check.sh:46 | z-nile/check.sh:400 |
| d0785:AC4: none | .trackers/z-nile/issues/active/d0785/d0785.md:147 | .trackers/z-nile/issues/active/d0785/check.sh:44 | z-nile/check.sh:400 |
| d0785:AC5: none | .trackers/z-nile/issues/active/d0785/d0785.md:150 | .trackers/z-nile/issues/active/d0785/check.sh:44 | z-nile/check.sh:400 |

## Source files

| file | claims |
|---|---|
| z-nile/check.sh | d0785:P1, d0785:AC1, d0785:AC2, d0785:AC3 |
