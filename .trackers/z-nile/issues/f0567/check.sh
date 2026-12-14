#!/usr/bin/env bash
# Acceptance checks for f0567. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered acceptance suite: here before `./zn done`, promoted to z-nile/tests/acceptance/f0567 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0567"

check "AC1: Go hygiene, pure internal/webauthn, read-only daemon invariant, signer/boundcmd/web/livecmd hooks, and Go unit suites" \
  bash -c '
    got=$(sed -E "s|[fdcR][0-9]{4}|ID|g" "$1" | shasum -a 256 | cut -d" " -f1)
    if [[ "$got" != "cd5ba9db0aec7e399d4ab299b3d43fac53033b00efe46f3132cc3bbc9a671534" ]]; then
      echo "digest mismatch for $1: got $got" >&2
      exit 1
    fi
    cd go && go test -v -count=1 "$1"
  ' _ "$A/webauthn_hygiene_test.go"
check "AC2: End-to-end WebAuthn CBOR/COSE ES256 verification, ./zn signer CLI ceremony and guards, signed-only POST /api/approve, and fail-closed security suite" \
  bash -c '
    got=$(sed -E "s|[fdcR][0-9]{4}|ID|g" "$1" | shasum -a 256 | cut -d" " -f1)
    if [[ "$got" != "d54525ef4b202d3f461d0bf7d764301e57228c3997fd87d884f585cf370f4a78" ]]; then
      echo "digest mismatch for $1: got $got" >&2
      exit 1
    fi
    cd go && go test -v -count=1 "$1"
  ' _ "$A/webauthn_e2e_test.go"
check "AC3: Browser SPA live approvals.passkey surface, b64u helpers, WebAuthn approval flow, cancel/403/401/read-only, WCAG AA, and UI regressions" \
  bash -c '
    got=$(sed -E "s|[fdcR][0-9]{4}|ID|g" "$1" | shasum -a 256 | cut -d" " -f1)
    if [[ "$got" != "b2f40851dbe71c424c48d12d741c2183b8bec8c8f94e157eef20917b16d2035f" ]]; then
      echo "digest mismatch for $1: got $got" >&2
      exit 1
    fi
    ZN_APP_DIR="$PWD/app" node --test "$1"
  ' _ "$A/app-passkey-approvals.test.mjs"
check "AC4: zz-rules docs for ./zn signer, owner-keys.toml, and WebAuthn routes, zero .luau files in acceptance/, and Go watch coverage" \
  bash -c '
    grep -qF "./zn signer" skills/zz-rules/SKILL.md &&
    grep -qF "owner-keys.toml" skills/zz-rules/SKILL.md &&
    grep -qF "/api/webauthn/status" skills/zz-rules/SKILL.md &&
    grep -qF "/api/webauthn/challenge" skills/zz-rules/SKILL.md &&
    ! find "$1" \( -name "*.spec.luau" -o -name "*.luau" \) | grep -q . &&
    (cd go && go test -count=1 -run ^TestLiveSpecsWatchEveryGoSource$ ./cmd/znlive)
  ' _ "$A"

finish
