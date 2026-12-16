#!/usr/bin/env bash
# Acceptance checks for f0616. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0616 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0616"

ac5_real_macos_e2e() {
  if [[ $(uname -s) != Darwin ]]; then
    echo "AC5 skipped on non-macOS ($(uname -s)); non-macOS keeps unjailed path"
    return 0
  fi
  local tmp
  tmp=$(mktemp -d "${TMPDIR:-/tmp}/f0616-e2e.XXXXXX") || return 1
  tmp=$(cd "$tmp" && pwd -P)
  trap '
    [[ -n ${srv_pid:-} ]] && "$znlive_bin" shutdown --dir "$state_dir" >/dev/null 2>&1 || true
    [[ -n ${kill_srv_pid:-} ]] && kill -9 "$kill_srv_pid" >/dev/null 2>&1 || true
    rm -rf "$tmp"
  ' RETURN

  local znlive_bin="$tmp/znlive"
  local state_dir="$tmp/state"
  local scratch_dir="$tmp/scratch"
  local repo="$tmp/repo"
  mkdir -p "$state_dir" "$scratch_dir" "$repo/pickman/tests/unit" "$repo/z-nile/go/pkg"

  (cd "$ZN_ROOT/z-nile/go" && go build -o "$znlive_bin" ./cmd/znlive) || return 1

  # Minimal throwaway git checkout outside the real repository
  git -C "$repo" init -q -b main || return 1
  cp "$ZN_ROOT/.luaurc" "$repo/.luaurc" || return 1
  mkdir -p "$repo/z-nile/lib" "$repo/z-nile/tests/lib" "$repo/z-nile/engine" "$repo/pickman/tests/lib"
  cp "$ZN_ROOT/z-nile/projects.toml" "$repo/z-nile/projects.toml" || return 1
  cp "$ZN_ROOT/z-nile/roots.luau" "$repo/z-nile/roots.luau" || return 1
  cp "$ZN_ROOT/z-nile/engine/projects.luau" "$repo/z-nile/engine/projects.luau" || return 1
  cp -R "$ZN_ROOT/z-nile/lib/." "$repo/z-nile/lib/" || return 1
  cp "$ZN_ROOT/z-nile/tests/run.luau" "$repo/z-nile/tests/run.luau" || return 1
  cp -R "$ZN_ROOT/z-nile/tests/lib/." "$repo/z-nile/tests/lib/" || return 1
  cp "$ZN_ROOT/z-nile/tests/vacuous-exempt.txt" "$repo/z-nile/tests/vacuous-exempt.txt" || return 1
  cp "$ZN_ROOT/pickman/.luaurc" "$repo/pickman/.luaurc" || return 1
  cp "$ZN_ROOT/pickman/tests/run.luau" "$repo/pickman/tests/run.luau" || return 1
  cp "$ZN_ROOT/pickman/tests/lib/t.luau" "$repo/pickman/tests/lib/t.luau" || return 1
  printf 'module e2e\n\ngo 1.24\n' >"$repo/z-nile/go/go.mod"
  cat >"$repo/z-nile/go/pkg/ok_test.go" <<'EOF'
package pkg
import (
	"os"
	"strings"
	"testing"
)
func TestSignalPoolMarker(t *testing.T) {
	v := os.Getenv("PICKMAN_SIGNAL_JAIL")
	if v != "sandbox-pool" && !strings.HasPrefix(v, "sandbox-") {
		t.Fatalf("unexpected PICKMAN_SIGNAL_JAIL=%q", v)
	}
}
EOF
  printf 'return "V1"\n' >"$repo/pickman/tests/unit/val.luau"
  cat >"$repo/pickman/tests/unit/pool_e2e.spec.luau" <<'EOF'
--!strict
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local val = require("./val")

return t.spec("f0616 real e2e", function(it)
	it("verifies fresh module, pickman-run leaf, write/network/socket/symlink denial, signal confinement, and detached child", function()
		local want = process.env.F0616_EXPECT_VAL or "V1"
		t.expect(val).toBe(want)
		local tmpDir = process.env.TMPDIR or ""
		local leaf = string.match(tmpDir, "([^/]+)/*$") or ""
		t.expect(string.match(leaf, "^pickman%-run%.r%d+$") ~= nil).toBe(true)
		local home = process.env.HOME or ""
		t.expect(home ~= "").toBe(true)
		-- Repository, HOME, and /private/tmp writes must be denied
		t.expect((pcall(fs.writeFile, process.cwd .. ".f0616-write-probe", "x"))).toBe(false)
		t.expect((pcall(fs.writeFile, home .. "/.f0616-home-probe", "x"))).toBe(false)
		t.expect((pcall(fs.writeFile, "/private/tmp/f0616-tmp-probe", "x"))).toBe(false)
		-- Top-level .cache symlink denied
		local linkRes = process.exec("ln", { "-s", "/nonexistent", process.cwd .. ".cache/f0616-link-probe" })
		t.expect(linkRes.ok).toBe(false)
		-- Outbound IP network denied (Operation not permitted)
		local net = process.exec("perl", {
			"-MIO::Socket::INET",
			"-e",
			'my $s = IO::Socket::INET->new(PeerAddr => "192.0.2.1", PeerPort => 9, Timeout => 2); print $s ? "connected" : "$!"',
		})
		t.expect(net.stdout).toBe("Operation not permitted")
		-- Connecting to znlive Unix socket outside jail must be denied (Operation not permitted)
		local zsock = process.env.F0616_ZNLIVE_SOCK or ""
		t.expect(zsock ~= "").toBe(true)
		local sockProbe = process.exec("perl", {
			"-MIO::Socket::UNIX",
			"-e",
			'my $s = IO::Socket::UNIX->new(Peer => $ARGV[0]); print $s ? "connected" : "$!"',
			zsock,
		})
		t.expect(sockProbe.stdout).toBe("Operation not permitted")
		-- Signal to znlive PID outside sandbox must return Operation not permitted
		local zpid = process.env.F0616_ZNLIVE_PID or ""
		t.expect(zpid ~= "").toBe(true)
		local k = process.exec("kill", { "-0", zpid })
		t.expect(k.ok).toBe(false)
		t.expect(string.find(k.stderr, "Operation not permitted", 1, true) ~= nil).toBe(true)
		-- Spawn a detached background child so the worker sweeper must reap it
		local dpidFile = process.cwd .. ".cache/f0616-detached.pid"
		local sp = process.exec("perl", {
			"-e",
			'exit if fork; setpgrp(0, 0); exit if fork; open my $f, ">", $ARGV[0] or die; print $f $$; close $f; close STDIN; close STDOUT; close STDERR; select(undef, undef, undef, 30)',
			dpidFile,
		})
		t.expect(sp.ok).toBe(true)
	end)
end)
EOF
  cat >"$repo/pickman/tests/unit/cache_hit.spec.luau" <<'EOF'
--!strict
local t = require("@tests/lib/t")
return t.spec("f0616 cached", function(it)
	it("passes", function()
		t.expect(1 + 1).toBe(2)
	end)
end)
EOF
  cat >"$repo/pickman/tests/unit/sigkill_hold.spec.luau" <<'EOF'
--!strict
local process = require("@lune/process")
local t = require("@tests/lib/t")
return t.spec("f0616 sigkill hold", function(it)
	it("spawns detached child and holds", function()
		local dpidFile = process.cwd .. ".cache/f0616-sigkill-detached.pid"
		local sp = process.exec("perl", {
			"-e",
			'exit if fork; setpgrp(0, 0); exit if fork; open my $f, ">", $ARGV[0] or die; print $f $$; close $f; close STDIN; close STDOUT; close STDERR; select(undef, undef, undef, 30)',
			dpidFile,
		})
		t.expect(sp.ok).toBe(true)
		process.exec("sleep", { "20" })
	end)
end)
EOF
  git -C "$repo" add -A && git -C "$repo" -c user.name=f0616-e2e -c user.email=f0616-e2e@example.invalid commit -q -m "seed" || return 1

  # Start throwaway znlive daemon
  "$znlive_bin" serve --dir "$state_dir" --idle-exit 60s --pool-max 4 --pool-per-key 2 --pool-idle 30s --pool-scratch "$scratch_dir" >/dev/null 2>"$tmp/daemon.log" &
  local srv_pid=$!
  local ready=0
  for _ in $(seq 1 100); do
    if "$znlive_bin" pool-status --dir "$state_dir" >/dev/null 2>&1; then
      ready=1
      break
    fi
    sleep 0.05
  done
  if (( ready == 0 )); then
    echo "znlive serve did not become ready" >&2
    cat "$tmp/daemon.log" >&2
    return 1
  fi
  local zsock
  zsock=$(tr -d '\r\n' <"$state_dir/socket")

  # Run 3 consecutive tests/run invocations (with live module edit before run 2)
  local e2e_spec="$repo/pickman/tests/unit/pool_e2e.spec.luau"
  local hit_spec="$repo/pickman/tests/unit/cache_hit.spec.luau"
  local run_env=(
    "ZN_LIVE=" "ZN_LIVE_BIN=$znlive_bin" "ZN_LIVE_DIR=$state_dir"
    "ZN_TEST_POOL=on" "ZN_SPEC_CACHE=off" "F0616_ZNLIVE_PID=$srv_pid" "F0616_ZNLIVE_SOCK=$zsock"
  )
  (cd "$repo/pickman" && env "${run_env[@]}" F0616_EXPECT_VAL=V1 lune run tests/run -- "$e2e_spec") || return 1
  if [[ -f "$repo/pickman/.cache/f0616-detached.pid" ]]; then
    local dpid
    dpid=$(cat "$repo/pickman/.cache/f0616-detached.pid")
    if [[ -n $dpid ]] && kill -0 "$dpid" 2>/dev/null; then
      echo "detached child $dpid survived spec worker sweep" >&2
      return 1
    fi
  fi
  printf 'return "V2"\n' >"$repo/pickman/tests/unit/val.luau"
  (cd "$repo/pickman" && env "${run_env[@]}" F0616_EXPECT_VAL=V2 lune run tests/run -- "$e2e_spec") || return 1
  # Run via pickman_signal_jail --require -- lune run tests/run (mutant hot path)
  (cd "$repo/pickman" && env "${run_env[@]}" F0616_EXPECT_VAL=V2 bash -c 'source "$1" && pickman_signal_jail --require -- lune run tests/run -- "$2"' _ "$repo/z-nile/lib/fence.sh" "$e2e_spec") || return 1

  # Run consecutive ZN_SPEC_CACHE-enabled invocations (cold populate, 100% warm hit, partial hit) without spawning extra workers
  mkdir -p "$tmp/cache-home"
  local cache_env=(
    "HOME=$tmp/cache-home" "ROKIT_ROOT=${ROKIT_ROOT:-$HOME/.rokit}"
    "ZN_LIVE=" "ZN_LIVE_BIN=$znlive_bin" "ZN_LIVE_DIR=$state_dir"
    "ZN_TEST_POOL=on" "F0616_ZNLIVE_PID=$srv_pid" "F0616_ZNLIVE_SOCK=$zsock"
  )
  (cd "$repo/pickman" && env "${cache_env[@]}" lune run tests/run -- "$hit_spec") || return 1
  (cd "$repo/pickman" && env "${cache_env[@]}" lune run tests/run -- "$hit_spec") || return 1
  printf 'return "V3"\n' >"$repo/pickman/tests/unit/val.luau"
  (cd "$repo/pickman" && env "${cache_env[@]}" F0616_EXPECT_VAL=V3 lune run tests/run -- "$hit_spec" "$e2e_spec") || return 1

  # Run 2 consecutive pickman_signal_jail -- go test invocations
  (cd "$repo/z-nile/go" && env "${run_env[@]}" bash -c 'source "$1" && pickman_signal_jail --require -- go test -count=1 ./pkg' _ "$repo/z-nile/lib/fence.sh") || return 1
  local sig_sf="$tmp/sig-status.json"
  "$znlive_bin" pool-exec --dir "$state_dir" --kind signal --checkout "$repo" --cwd "$repo/z-nile/go" --status-file "$sig_sf" -- go test -count=1 ./pkg || return 1
  python3 -c '
import json, sys
d = json.load(open(sys.argv[1]))
assert d.get("ran") is True and d.get("exit_code") == 0, d
assert d.get("sandbox_reused") is True, d
assert d.get("scratch_mode") == "clone", d
assert d.get("scratch_removed") is True, d
' "$sig_sf" || return 1

  # Verify pool metrics: exactly 2 total spawns (1 spec + 1 signal), >= 5 reuses, 0 active pickman-run.* dirs
  local st
  st=$("$znlive_bin" pool-status --dir "$state_dir") || return 1
  python3 -c '
import json, sys
st = json.loads(sys.argv[1])
assert st.get("ok") is True, st
assert st.get("can_sandbox") is True, st
assert st.get("total_spawns") == 2, f"expected total_spawns==2 (1 spec + 1 signal), got {st}"
assert st.get("total_reuses", 0) >= 5, f"expected total_reuses>=5, got {st}"
assert st.get("total_requests", 0) >= 7, f"expected total_requests>=7, got {st}"
' "$st" || return 1

  if find "$scratch_dir" -name 'pickman-run.*' | grep -q .; then
    echo "stray pickman-run.* scratch directory left behind under $scratch_dir" >&2
    return 1
  fi

  "$znlive_bin" shutdown --dir "$state_dir" >/dev/null || return 1
  wait "$srv_pid" || true
  srv_pid=""
  if [[ -d "$scratch_dir" ]] && find "$scratch_dir" -mindepth 1 | grep -q .; then
    echo "scratch directory not cleaned on znlive shutdown" >&2
    return 1
  fi

  # Verify SIGKILL of znlive mid-request causes test-worker to sweep its detached child via SelectEPERMAnchor and exit
  local kstate="$tmp/kstate"
  local kscratch="$tmp/kscratch"
  mkdir -p "$kstate" "$kscratch"
  "$znlive_bin" serve --dir "$kstate" --idle-exit 60s --pool-max 2 --pool-per-key 1 --pool-idle 30s --pool-scratch "$kscratch" >/dev/null 2>"$tmp/kdaemon.log" &
  local kill_srv_pid=$!
  local kready=0
  for _ in $(seq 1 100); do
    if "$znlive_bin" pool-status --dir "$kstate" >/dev/null 2>&1; then
      kready=1
      break
    fi
    sleep 0.05
  done
  (( kready == 1 )) || return 1
  local hold_spec="$repo/pickman/tests/unit/sigkill_hold.spec.luau"
  local kdpid_file="$repo/pickman/.cache/f0616-sigkill-detached.pid"
  rm -f "$kdpid_file"
  (cd "$repo/pickman" && env ZN_SPEC_CACHE=off "$znlive_bin" pool-exec --dir "$kstate" --kind spec --checkout "$repo" --home pickman --cwd "$repo/pickman" --ceiling "$repo" --ceiling "$repo/pickman" -- lune run tests/run -- "$hold_spec") >/dev/null 2>&1 &
  local hold_client=$!
  local kdpid=""
  for _ in $(seq 1 100); do
    if [[ -s "$kdpid_file" ]]; then
      kdpid=$(cat "$kdpid_file")
      [[ -n $kdpid ]] && break
    fi
    sleep 0.05
  done
  if [[ -z $kdpid ]]; then
    echo "sigkill_hold spec did not write detached pid" >&2
    kill -9 "$hold_client" 2>/dev/null || true
    return 1
  fi
  kill -9 "$kill_srv_pid" 2>/dev/null || true
  wait "$kill_srv_pid" 2>/dev/null || true
  kill_srv_pid=""
  wait "$hold_client" 2>/dev/null || true
  local swept_ok=0
  for _ in $(seq 1 60); do
    if ! kill -0 "$kdpid" 2>/dev/null; then
      swept_ok=1
      break
    fi
    sleep 0.05
  done
  if (( swept_ok == 0 )); then
    kill -9 "$kdpid" 2>/dev/null || true
    echo "detached child $kdpid survived SIGKILL of znlive" >&2
    return 1
  fi
}

check "AC1: bounded pre-jailed worker pool lifecycle, key isolation, reuse, and wire contract" \
  lune run tests/run -- "$A/pool-lifecycle.spec.luau"
check "AC2: APFS clonefileat CoW scratch, fresh module/env state, and deterministic teardown" \
  lune run tests/run -- "$A/cow-scratch-isolation.spec.luau"
check "AC3: worker recycling on tool-pin/idle/abnormal-exit/sweep-failure and security invariants" \
  lune run tests/run -- "$A/recycling-and-invariants.spec.luau"
check "AC4: tests/run (testpool.luau/fence.luau/ac.sh) and pickman_signal_jail integration and fallbacks" \
  lune run tests/run -- "$A/runner-and-signal-jail.spec.luau"
check "AC5: real macOS pre-jailed worker pool end-to-end reuse, CoW scratch, confinement, and shutdown" \
  ac5_real_macos_e2e
check "AC6: docs, usage, light-path protection, cachepaths, repo-fence, sigguard, and Go tests" \
  bash -c '
    set -euo pipefail
    lune run tests/run -- "$1/docs-and-guards.spec.luau"
    ZN_LUAU_SPECS=run lune run tests/run -- tests/acceptance/c0077/cache-paths.spec.luau tests/tooling/repo-fence.spec.luau
    (cd "$ZN_ROOT/z-nile/go" && go vet ./... && go run ./cmd/sigguard .)
    (cd "$ZN_ROOT/z-nile/go" && source "$ZN_ROOT/z-nile/lib/fence.sh" && pickman_signal_jail -- go test -count=1 ./internal/testpool ./internal/livecmd ./internal/wire ./internal/live)
  ' _ "$A"

finish
