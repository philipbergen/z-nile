#!/usr/bin/env bash
# Acceptance checks for f0507. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
set -euo pipefail
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0507 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0507"

make_tmp_outside_repo() {
  local prefix=$1 base="${TMPDIR:-/tmp}" phys_base made phys_made
  base="${base%/}"
  [[ -n $base && -d $base ]] || base="/tmp"
  phys_base="$(cd "$base" && pwd -P)"
  if [[ $phys_base == "$ZN_ROOT" || $phys_base == "$ZN_ROOT/"* ]]; then
    base="/tmp"
  fi
  made="$(mktemp -d "$base/${prefix}.XXXXXX")"
  phys_made="$(cd "$made" && pwd -P)"
  if [[ $phys_made == "$ZN_ROOT" || $phys_made == "$ZN_ROOT/"* ]]; then
    rm -rf "$made"
    echo "refusing temp dir inside repository: $phys_made" >&2
    return 1
  fi
  printf '%s\n' "$phys_made"
}

CACHE_DIR=
if [[ -z ${AC_LIST:-} ]]; then
  CACHE_DIR="$(make_tmp_outside_repo "f0507-check")"
  trap '[[ -n ${CACHE_DIR:-} ]] && rm -rf "$CACHE_DIR"' EXIT
fi

run_spec_once() {
  local key=$1
  local spec=$2
  local outFile="$CACHE_DIR/${key}.out"
  local rcFile="$CACHE_DIR/${key}.rc"
  [[ -f $rcFile ]] && return 0
  local rc=0
  lune run tests/run -- --jobs 1 "$spec" >"$outFile" 2>&1 || rc=$?
  printf '%s\n' "$rc" >"$rcFile"
  if [[ "$rc" -eq 75 ]]; then
    cat "$outFile" >&2
    exit 75
  fi
}

check_case() {
  local key=$1
  local spec=$2
  local tag=$3
  grep -qF "$tag" "$spec" || { echo "spec $spec has no case tagged $tag" >&2; return 1; }
  run_spec_once "$key" "$spec"
  local outFile="$CACHE_DIR/${key}.out"
  local rcFile="$CACHE_DIR/${key}.rc"
  local rc last
  rc="$(cat "$rcFile")"
  if [[ "$rc" -ne 0 ]]; then
    cat "$outFile"
    return 1
  fi
  if grep -qE "^FAIL |could not load spec|worker exited|REPOSITORY CHANGED" "$outFile"; then
    cat "$outFile"
    return 1
  fi
  last="$(awk 'NF { line = $0 } END { print line }' "$outFile")"
  if ! printf '%s\n' "$last" | grep -qE "^[1-9][0-9]* passed, 0 failed, 1 spec files$"; then
    cat "$outFile"
    return 1
  fi
}

check_jail_isolation() {
  local d repo fakehome counter out1 out2 rc probe_name probe_rel top_check measure_file m_lines
  d="$(make_tmp_outside_repo "f0507-jail")"
  repo="$d/repo"
  fakehome="$d/home"
  counter="$repo/z-nile/.cache/jail-counter"
  probe_name="jail-probe.spec.luau"
  probe_rel="tests/${probe_name}"
  measure_file="$repo/.cache/measure.tsv"
  mkdir -p "$repo/z-nile/tests" "$repo/z-nile/engine" "$repo/z-nile/.cache" "$repo/.trackers/z-nile" "$fakehome"
  if [[ -d "$HOME/.rokit" ]]; then
    ln -s "$HOME/.rokit" "$fakehome/.rokit"
  fi
  cp tests/run.luau "$repo/z-nile/tests/run.luau"
  cp -R tests/lib "$repo/z-nile/tests/lib"
  cp tests/vacuous-exempt.txt "$repo/z-nile/tests/vacuous-exempt.txt"
  cp -R lib "$repo/z-nile/lib"
  cp projects.toml "$repo/z-nile/projects.toml"
  cp roots.luau "$repo/z-nile/roots.luau"
  cp engine/projects.luau "$repo/z-nile/engine/projects.luau"
  cp .luaurc "$repo/z-nile/.luaurc"
  cp "$ZN_ROOT/.luaurc" "$repo/.luaurc"
  cp "$ZN_ROOT/rokit.toml" "$repo/rokit.toml"
  cp "$ZN_ROOT/.gitignore" "$repo/.gitignore"
  cat >"$repo/z-nile/${probe_rel}" <<EOF
--!strict
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")
return t.spec("f0507 jail isolation probe", function(it)
	it("denies jailed spec writes and symlinks into HOME cache", function()
		local c = if fs.isFile("${counter}") then (tonumber(fs.readFile("${counter}")) or 0) else 0
		fs.writeFile("${counter}", tostring(c + 1))
		local cacheDir = (process.env.HOME or "") .. "/.cache/zn/spec-pass"
		if process.os == "macos" then
			local wOk = pcall(fs.writeFile, cacheDir .. "/poison.json", "poison")
			t.expect(wOk).toBe(false)
			t.expect(fs.isFile(cacheDir .. "/poison.json")).toBe(false)
			local lRes = process.exec("ln", { "-s", "/nonexistent", cacheDir .. "/link.json" })
			t.expect(lRes.ok).toBe(false)
		else
			t.expect(true).toBe(true)
		end
	end)
end)
EOF
  git -C "$repo" init -q -b main
  top_check="$(git -C "$repo" rev-parse --show-toplevel)"
  if [[ "$top_check" != "$(cd "$repo" && pwd -P)" ]]; then
    echo "unexpected git toplevel: $top_check" >&2
    rm -rf "$d"
    return 1
  fi
  git -C "$repo" add -A
  git -C "$repo" -c user.name=f0507 -c user.email=f0507@example.invalid commit -qm seed
  # Run without ZN_MEASURED so the real outer gatequeue/bounded/measure.tsv/-u ZN_VACUOUS_PARENT wrapper executes.
  rc=0
  out1="$(cd "$repo/z-nile" && env -u ZN_MEASURED ZN_SPEC_CACHE="" ZN_VACUOUS_PARENT="c9999" HOME="$fakehome" lune run tests/run -- "$probe_rel" 2>&1)" || rc=$?
  if [[ $rc -ne 0 ]] || ! printf '%s\n' "$out1" | grep -q "spec-cache: 0 cached, 1 executed" || printf '%s\n' "$out1" | grep -q "started by exempt"; then
    printf '%s\n' "$out1"
    rm -rf "$d"
    return 1
  fi
  if [[ "$(cat "$counter" 2>/dev/null || echo 0)" != "1" ]]; then
    echo "expected counter=1 after cold jailed run"
    rm -rf "$d"
    return 1
  fi
  rc=0
  out2="$(cd "$repo/z-nile" && env -u ZN_MEASURED ZN_SPEC_CACHE="" ZN_VACUOUS_PARENT="c9999" HOME="$fakehome" lune run tests/run -- "$probe_rel" 2>&1)" || rc=$?
  if [[ $rc -ne 0 ]] || ! printf '%s\n' "$out2" | grep -q "spec-cache: 1 cached, 0 executed" || printf '%s\n' "$out2" | grep -q "started by exempt"; then
    printf '%s\n' "$out2"
    rm -rf "$d"
    return 1
  fi
  if [[ "$(cat "$counter" 2>/dev/null || echo 0)" != "1" ]]; then
    echo "expected counter=1 after warm hit"
    rm -rf "$d"
    return 1
  fi
  m_lines="$(wc -l < "$measure_file" 2>/dev/null | tr -d ' ' || echo 0)"
  if [[ "${m_lines:-0}" -lt 2 ]]; then
    echo "expected at least 2 measure.tsv lines from outer ZN_MEASURED wrapper, got ${m_lines:-0}"
    rm -rf "$d"
    return 1
  fi
  rm -rf "$d"
}

check_ac1() {
  check_case "unit" "$A/unit.spec.luau" "AC1:" && check_case "runner" "$A/runner.spec.luau" "AC1:"
}

check_ac3() {
  check_case "runner" "$A/runner.spec.luau" "AC3:" && check_jail_isolation
}

check_ac4() {
  check_case "unit" "$A/unit.spec.luau" "AC4:" && check_case "runner" "$A/runner.spec.luau" "AC4:"
}

check_ac7() {
  check_case "runner" "$A/runner.spec.luau" "AC7:" \
    && lune run tests/run -- tests/meta/architecture.spec.luau tests/tooling/repo-fence.spec.luau tests/acceptance/c0049/spec-isolation.spec.luau tests/acceptance/c0193/tree.spec.luau tests/acceptance/c0193/scanners.spec.luau
}

check "AC1: deterministic SHA-256 fingerprinting, index transitions, and blast-radius/watch/inputs scoping" check_ac1
check "AC2: cache hits replay PASS, PICKMAN_RESULTS, multi-file spec-durations.tsv, nested isolation, partial/duplicate runs, and spec-cache summary" check_case "runner" "$A/runner.spec.luau" "AC2:"
check "AC3: atomic cross-worktree cache under ~/.cache/zn/spec-pass/ passes outer ZN_MEASURED wrapper and stays isolated from the spec jail" check_ac3
check "AC4: corrupt, mismatched, non-dense, symlinked, oversized entries, symlinked cache dirs, and warm preflight guards fail closed" check_ac4
check "AC5: failing, unloaded, crashed (including single-miss crash isolation), and .cache fixture specs never cache while passing siblings do" check_case "runner" "$A/runner.spec.luau" "AC5:"
check "AC6: ZN_SPEC_CACHE=off bypasses reads/writes and propagates through nested gate runs" check_case "runner" "$A/runner.spec.luau" "AC6:"
check "AC7: check.sh, specs.luau, zz-test/SKILL.md, light.PROTECTED, scanners.luau, fence.enter line, and structural/guard/loop checks pass" check_ac7

finish
