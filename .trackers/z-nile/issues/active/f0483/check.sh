#!/usr/bin/env bash
# Acceptance checks for f0483. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0483 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0483"

check "AC1: zn init in a terminal offers in-repo (default when owning origin), separate repo, and local-only modes while non-interactive forms behave unchanged" lune run tests/run -- "$A/init-modes.spec.luau"
check "AC2: Re-running zn init shows previous answers as defaults, applies only changed settings, and writes nothing when unchanged" lune run tests/run -- "$A/init-rerun.spec.luau"
check "AC3: zn init and zn init --models scan installed CLIs, recommend Gemini 4 Cost-Optimal (falling back to claude), mark new models, warn on xhigh, flag same-family reviews, and write valid .models.toml" lune run tests/run -- "$A/init-models.spec.luau"
check "AC4: Setup detects the project's test command for confirmation and stores an optional https:// webhook URL in notify.toml without committing secrets" lune run tests/run -- "$A/init-test-webhook.spec.luau"
check "AC5: zn app --owner mints a 32-byte token (refusing non-TTY or agent env markers) and /api/setup enforces Host, Origin, Sec-Fetch-Site, and constant-time token auth while other routes stay GET-only" lune run tests/run -- "$A/setup-web.spec.luau"
check "AC6: z-nile/app/live.js captures #t= into memory via history.replaceState without web storage, renders and updates Setup view securely, and leaves index.html unchanged" lune run tests/run -- "$A/setup-ui.spec.luau"
check "AC7: zn work --ui opens the web app alongside the worker, issuing --owner only in a clean human terminal" lune run tests/run -- "$A/work-ui.spec.luau"
check "AC8: gofmt, go vet ./..., go test ./..., and app-live.node.js pass" lune run tests/run -- "$A/go-suite.spec.luau"

finish
