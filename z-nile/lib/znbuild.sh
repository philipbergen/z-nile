#!/usr/bin/env bash
# Builds the standalone zn program, with its static assets embedded (f0427, f0480, c0524): znbuild.sh --out <binary> [options]
#   --goos <os> --goarch <arch>   the target (default: this machine's, from `go env`)
#   --checkout <dir>              the checkout whose z-nile/ is built (default: this script's)
#   --ref <git-ref>               build <ref>:z-nile, archived into a temporary folder, instead of the working tree
#   --build-id <hex>              override the stamped build id (default: 12-char prefix of the z-nile commit)
#   --znile-commit <hex>          override the stamped z-nile/ commit SHA (default: latest commit touching z-nile)
# The Go module is copied into a temporary folder (removed on exit) with the assets staged under its
# internal/assets/embedded/ (app/{index.html,live.js}, templates/**, vendor/marked.umd.js, skills/**), so a build writes nothing into
# the checkout, and built with -tags zn_assets. The binary is built beside --out with mode 0755 and renamed onto it.
# Nothing is downloaded, and nothing executable is embedded.
# Exit 2: usage, or a checkout with no z-nile/app/{index.html,live.js}; 3: no usable Go; 1: the build failed.
set -euo pipefail
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
source "$here/goenv.sh"
out="" goos="" goarch="" checkout="$(cd "$here/../.." && pwd -P)"
ref="" build_id="" znile_commit=""
while [[ $# -gt 0 ]]; do
  case $1 in
  --out) out=${2:?--out needs a path}; shift 2 ;;
  --goos) goos=${2:?}; shift 2 ;;
  --goarch) goarch=${2:?}; shift 2 ;;
  --checkout) checkout=${2:?}; shift 2 ;;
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
stage_dir=$(mktemp -d "${TMPDIR:-/tmp}/znbuild-ref.XXXXXX")
cleanup() {
  chmod -R u+w "$stage_dir" 2>/dev/null || true
  rm -rf "$stage_dir"
}
trap cleanup EXIT
mkdir -p "$stage_dir/z-nile"
if [[ -n $ref ]]; then
  git -C "$checkout" rev-parse --verify "${ref}^{commit}" >/dev/null
  git -C "$checkout" archive "$ref" -- z-nile | tar -x -C "$stage_dir"
  src="$stage_dir/z-nile"
else
  [[ -d $checkout/z-nile/go ]] || { echo "znbuild.sh: no Go module at $checkout/z-nile/go" >&2; exit 2; }
  (cd "$checkout/z-nile" && tar -c -f - --exclude ./go/internal/assets/embedded ./go) | tar -x -f - -C "$stage_dir/z-nile"
  src="$checkout/z-nile"
fi
godir="$stage_dir/z-nile/go"
[[ -f $godir/go.mod ]] || { echo "znbuild.sh: no Go module in ${ref:-the working tree} of $checkout" >&2; exit 2; }
chmod -R u+w "$godir" # a read-only checkout's copy is read-only too
for f in index.html live.js; do
  [[ -f $src/app/$f ]] || { echo "znbuild.sh: z-nile/app/$f is missing in ${ref:-the working tree} of $checkout" >&2; exit 2; }
done
embedded="$godir/internal/assets/embedded"
rm -rf "$embedded"
mkdir -p "$embedded/app" "$embedded/templates" "$embedded/vendor"
cp "$src/app/index.html" "$src/app/live.js" "$embedded/app/"
if [[ -d $src/templates ]]; then
  (cd "$src/templates" && tar -c -f - .) | tar -x -f - -C "$embedded/templates"
fi
if [[ -f $src/vendor/marked.umd.js ]]; then
  cp "$src/vendor/marked.umd.js" "$embedded/vendor/"
fi
if [[ -d $src/skills ]]; then
  mkdir -p "$embedded/skills"
  for d in "$src"/skills/*/; do
    [[ -d $d && ! -L ${d%/} && -f ${d}SKILL.md ]] || continue
    name=$(basename "$d")
    (cd "$src/skills" && tar --exclude "$name/lessons" --exclude "$name/lessons/*" -c -f - "$name") | tar -x -f - -C "$embedded/skills"
  done
fi
chmod -R u+w,go-w "$embedded"
[[ -n $goos ]] || goos=$(go env GOHOSTOS)
[[ -n $goarch ]] || goarch=$(go env GOHOSTARCH)
mkdir -p "$(dirname "$out")"
tmp=$(mktemp "$out.XXXXXX")
ldflags="-s -w -X main.build=$id"
if [[ -n $znile_commit ]]; then
  ldflags="$ldflags -X main.znileCommit=$znile_commit"
fi
if ! (cd "$godir" && CGO_ENABLED=0 GOOS=$goos GOARCH=$goarch go build -buildvcs=false -tags zn_assets -trimpath -ldflags "$ldflags" -o "$tmp" ./cmd/zn); then
  rm -f "$tmp"
  exit 1
fi
chmod 755 "$tmp"
mv -f "$tmp" "$out"
echo "zn $id built for $goos/$goarch: $out"
