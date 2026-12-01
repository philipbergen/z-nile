#!/usr/bin/env bash
# Builds the zn program with its Lune, engine and web app embedded (f0427, f0480): znbuild.sh --out <binary> [options]
#   --goos <os> --goarch <arch>   the target (default: this machine's, from `go env`)
#   --lune <file>                 a Lune binary, for a target whose cmd/zn/lune.sum entry is a bin (darwin-aarch64:
#                                 default is the one rokit installed, ~/.rokit/tool-storage/lune-org/lune/0.10.5/lune)
#   --lune-zip <file>             the Lune release zip, for a target whose entry is a zip (linux-x86_64)
#   --checkout <dir>              the checkout whose z-nile/ engine is packed (default: this script's)
#   --ref <git-ref>               archive <ref>:z-nile into a temp staging dir instead of packing working-tree edits
#   --build-id <hex>              override the stamped build id (default: 12-char rev-parse of --ref or HEAD)
#   --znile-commit <hex>          override the stamped z-nile/ commit SHA (default: latest commit touching z-nile)
#   --go-dir <dir>                the Go module to build in (default: <staged-or-checkout>/z-nile/go); the embedded files
#                                 are written under its internal/payload/embedded, which git ignores
#   --sum <file>                  lune.sum (default: <go-dir>/cmd/zn/lune.sum)
# The Lune is checked against lune.sum before it is embedded; a target with no Lune supplied, or one that does not match,
# fails with one message and builds nothing. The binary is built beside --out with mode 0755 and renamed onto it. Nothing is downloaded.
# Exit 2: usage, no Lune supplied or a Lune that does not match; 3: no usable Go; 1: the build failed.
set -euo pipefail
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
source "$here/goenv.sh"
out="" goos="" goarch="" lune="" zip="" checkout="$(cd "$here/../.." && pwd -P)" godir="" sum=""
ref="" build_id="" znile_commit=""
while [[ $# -gt 0 ]]; do
  case $1 in
  --out) out=${2:?--out needs a path}; shift 2 ;;
  --goos) goos=${2:?}; shift 2 ;;
  --goarch) goarch=${2:?}; shift 2 ;;
  --lune) lune=${2:?}; shift 2 ;;
  --lune-zip) zip=${2:?}; shift 2 ;;
  --checkout) checkout=${2:?}; shift 2 ;;
  --go-dir) godir=${2:?}; shift 2 ;;
  --sum) sum=${2:?}; shift 2 ;;
  --ref) ref=${2:?}; shift 2 ;;
  --build-id) build_id=${2:?}; shift 2 ;;
  --znile-commit) znile_commit=${2:?}; shift 2 ;;
  *) echo "znbuild.sh: unknown argument $1 (see the header of z-nile/lib/znbuild.sh)" >&2; exit 2 ;;
  esac
done
[[ -n $out ]] || { echo "znbuild.sh: --out <binary> is required" >&2; exit 2; }
case $(go_status || true) in
absent) echo "znbuild.sh: no Go toolchain (SETUP.md)" >&2; exit 3 ;;
old) echo "znbuild.sh: Go 1.24 or newer is needed (SETUP.md)" >&2; exit 3 ;;
esac
if [[ -z $znile_commit ]]; then
  znile_commit=$(git -C "$checkout" log -1 --format=%H "${ref:-HEAD}" -- z-nile 2>/dev/null || true)
fi
if [[ -n $build_id ]]; then
  id=$build_id
elif [[ -n $znile_commit ]]; then
  id=${znile_commit:0:12}
else
  id=$(git -C "$checkout" rev-parse --short=12 "${ref:-HEAD}" 2>/dev/null || echo dev)
fi
stage_dir=""
cleanup() {
  [[ -z $stage_dir ]] || rm -rf "$stage_dir"
}
trap cleanup EXIT
pack_root=$checkout
if [[ -n $ref ]]; then
  git -C "$checkout" rev-parse --verify "${ref}^{commit}" >/dev/null
  stage_dir=$(mktemp -d "${TMPDIR:-/tmp}/znbuild-ref.XXXXXX")
  git -C "$checkout" archive "$ref" -- z-nile | tar -x -C "$stage_dir"
  git -C "$stage_dir" init -q -b main
  git -C "$stage_dir" add -A
  git -C "$stage_dir" -c user.name=znbuild -c user.email=znbuild@example.invalid commit -qm "archive"
  pack_root=$stage_dir
  if [[ -z $godir && -d $stage_dir/z-nile/go ]]; then
    godir="$stage_dir/z-nile/go"
  fi
fi
[[ -n $godir ]] || godir="$checkout/z-nile/go"
[[ -n $sum ]] || sum="$godir/cmd/zn/lune.sum"
[[ -n $goos ]] || goos=$(go env GOHOSTOS)
[[ -n $goarch ]] || goarch=$(go env GOHOSTARCH)
rokit_lune="$HOME/.rokit/tool-storage/lune-org/lune/0.10.5/lune"
if [[ $goos == darwin && $goarch == arm64 && -z $lune ]]; then
  if [[ -f $rokit_lune ]]; then
    lune=$rokit_lune
  elif [[ $goos == $(go env GOHOSTOS) && $goarch == $(go env GOHOSTARCH) ]]; then
    path_lune=$(command -v lune 2>/dev/null || true)
    if [[ -n $path_lune && -f $path_lune ]]; then
      lune=$path_lune
    fi
  fi
fi
embedded="$godir/internal/payload/embedded"
rm -rf "$embedded"
packargs=(-root "$pack_root" -sum "$sum" -goos "$goos" -goarch "$goarch" -out "$embedded")
[[ -z $lune ]] || packargs+=(-lune "$lune")
[[ -z $zip ]] || packargs+=(-zip "$zip")
# the host's own toolchain runs the packer, whatever the target is
if ! (cd "$godir" && env -u GOOS -u GOARCH -u CGO_ENABLED go run -buildvcs=false ./cmd/znpack "${packargs[@]}"); then
  rm -rf "$embedded"
  exit 2
fi
mkdir -p "$(dirname "$out")"
tmp=$(mktemp "$out.XXXXXX")
ldflags="-s -w -X main.build=$id"
if [[ -n $znile_commit ]]; then
  ldflags="$ldflags -X main.znileCommit=$znile_commit"
fi
if ! (cd "$godir" && CGO_ENABLED=0 GOOS=$goos GOARCH=$goarch go build -buildvcs=false -tags zn_embed -trimpath -ldflags "$ldflags" -o "$tmp" ./cmd/zn); then
  rm -f "$tmp"
  exit 1
fi
chmod 755 "$tmp"
mv -f "$tmp" "$out"
echo "zn $id built for $goos/$goarch: $out"
