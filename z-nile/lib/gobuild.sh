#!/usr/bin/env bash
# Builds one of the module's programs: gobuild.sh <checkout> <out> [--auto] [--cmd <znlive|zn>] (the flags in any order;
# --cmd defaults to znlive, the live layer's binary; zn is the launcher's, c0524). The sources are <checkout>/z-nile/go.
# The build id (the first 12 hex of the sha256 of the program's name, the non-test Go sources, go.mod and the Go version)
# is kept beside the binary, in <out>.id, and an unchanged id skips the build and the rename: a replaced binary restarts a
# running daemon. A build goes to a temporary file beside <out> and is renamed into place. Go's build cache is the shared
# one (go_shared_cache), else <out>'s .cache/go-build. Prints one line. Exit 3 when Go is absent or older than 1.24, or
# there are no sources; exit 2 for an unknown flag or another --cmd.
# --auto is `./zn live <op>`'s rebuild. A failed build writes its source id to <out>.failed and, in --auto, the
# compiler's output is not printed; while the sources' id equals the recorded one an --auto call does not try again (exit
# 4, silent). A plain call (`./zn live build`, the gate, the launcher) always builds and prints the compiler's output.
# Exit 1: the build failed; 4: skipped for a failure already recorded.
set -euo pipefail
_gobuild_lib="$(dirname "${BASH_SOURCE[0]}")"
source "$_gobuild_lib/goenv.sh"
_gb_raw_scratch=
if [[ -f "$_gobuild_lib/scratch.sh" ]]; then
  source "$_gobuild_lib/scratch.sh"
  _gb_raw_scratch="$(zn_resolve_scratch_dir)" || exit 2
elif [[ -n ${ZN_SCRATCH_DIR:-} ]]; then
  echo "gobuild.sh: ZN_SCRATCH_DIR is set but scratch.sh is missing; refusing" >&2
  exit 2
fi
if [[ -n $_gb_raw_scratch ]]; then
  _gb_here="$(cd "$1" 2>/dev/null && pwd -P || printf '%s' "$1")"
  _gb_common="$(git -C "$1" rev-parse --path-format=absolute --git-common-dir 2>/dev/null || true)"
  _gb_main="${_gb_common%/.git}"
  _gb_scratch="$(zn_validate_scratch_dir "$_gb_raw_scratch" "$_gb_here" ${_gb_common:+"$_gb_common"} ${_gb_main:+"$_gb_main"})" || exit 2
  mkdir -p "$_gb_scratch/tmp" "$_gb_scratch/go-build"
  zn_stamp_no_index "$_gb_scratch/tmp" || exit 1
  zn_stamp_no_index "$_gb_scratch/go-build" || exit 1
  export GOCACHE="$_gb_scratch/go-build"
  export GOTMPDIR="$_gb_scratch/tmp"
  export TMPDIR="$_gb_scratch/tmp"
fi
src="$1/z-nile/go"
out="$2"
auto="" cmd_name=znlive
shift 2
while [[ $# -gt 0 ]]; do
  case $1 in
  --auto) auto=1; shift ;;
  --cmd)
    case ${2:-} in
    znlive | zn) cmd_name=$2; shift 2 ;;
    *) echo "gobuild.sh: --cmd takes znlive or zn" >&2; exit 2 ;;
    esac
    ;;
  *) echo "gobuild.sh: unknown argument $1 (gobuild.sh <checkout> <out> [--auto] [--cmd <znlive|zn>])" >&2; exit 2 ;;
  esac
done
what="live layer"
[[ $cmd_name == zn ]] && what="zn"
case $(go_status || true) in
absent)
  echo "$what unavailable: no Go toolchain and no built $cmd_name (install Go: SETUP.md)" >&2
  exit 3
  ;;
old)
  echo "$what unavailable: Go 1.24 or newer is needed (SETUP.md)" >&2
  exit 3
  ;;
esac
if [[ ! -f $src/go.mod ]]; then
  echo "$what unavailable: no Go sources at $src" >&2
  exit 3
fi
sha() { if command -v sha256sum >/dev/null 2>&1; then sha256sum; else shasum -a 256; fi; }
id=$({
  printf 'cmd %s\n' "$cmd_name"
  go env GOVERSION
  cd "$src" && find . \( -name '*.go' -o -name go.mod \) -type f ! -name '*_test.go' | LC_ALL=C sort | while IFS= read -r f; do
    printf '%s\n' "$f"
    cat "$f"
  done
} | sha | cut -c1-12)
if [[ -f $out && -f $out.id && "$(cat "$out.id")" == "$id" ]]; then
  touch "$out.id" # the id file's time says "checked now" (zn live rebuilds when a source is newer); the binary stays as it is
  echo "$cmd_name $id up to date: $out"
  exit 0
fi
if [[ -n $auto && -f $out.failed && "$(head -n1 "$out.failed")" == "$id" ]]; then
  exit 4
fi
mkdir -p "$(dirname "$out")"
cache="$(go_shared_cache "$(cd "$(dirname "$out")/.." && pwd -P)/go-build")"
tmp=$(mktemp "$out.XXXXXX")
if ! built=$(cd "$src" && CGO_ENABLED=0 GOCACHE="$cache" go build -buildvcs=false -ldflags "-X main.build=$id" -o "$tmp" "./cmd/$cmd_name" 2>&1); then
  rm -f "$tmp"
  { echo "$id"; echo "$built"; } >"$out.failed"
  [[ -n $auto ]] || echo "$built" >&2
  exit 1
fi
rm -f "$out.failed"
chmod 755 "$tmp"
mv -f "$tmp" "$out"
idtmp=$(mktemp "$out.id.XXXXXX")
echo "$id" >"$idtmp"
mv -f "$idtmp" "$out.id"
echo "$cmd_name $id built: $out"
