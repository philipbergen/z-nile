#!/usr/bin/env bash
# Bootstrap a new host for pickman. Idempotent; safe to re-run. See SETUP.md.
# Usage: z-nile/setup.sh [--tools | --doctor]
#   --tools:  install the toolchain only, skip doctor and the gate
#   --doctor: run fast read-only host and repository parity diagnostics without installing anything
set -euo pipefail
cd "$(dirname "$0")/.."

if (( $# > 1 )); then
  printf 'SETUP FAILED: unknown argument %s (only --tools or --doctor)\n' "$2" >&2
  exit 2
fi
case "${1:-}" in
  "" | --tools | --doctor) ;;
  *) printf 'SETUP FAILED: unknown argument %s (only --tools or --doctor)\n' "$1" >&2; exit 2 ;;
esac

if [[ ${1:-} == --doctor ]]; then
  export PATH="$HOME/.rokit/bin:$PATH"
  if [[ -x ./zn ]] && command -v lune >/dev/null 2>&1; then
    exec ./zn doctor
  fi
  for tool in git gh rokit lune; do
    if p=$(command -v "$tool" 2>/dev/null); then
      printf 'OK   prereq:%s: %s\n' "$tool" "$p"
    else
      printf 'FAIL prereq:%s: not found on PATH\n' "$tool"
    fi
  done
  if [[ -x ./zn ]]; then
    printf 'OK   repo:zn: ./zn executable\n'
  else
    printf 'FAIL repo:zn: ./zn missing or not executable\n'
  fi
  printf 'doctor: failed (fallback: install lune and ./zn for full diagnostics)\n'
  exit 1
fi

ROKIT_VERSION=v1.2.0
say() { printf '\n== %s\n' "$1"; }
die() { printf 'SETUP FAILED: %s\n' "$1" >&2; exit 1; }

say "platform"
os=$(uname -s); arch=$(uname -m)
case "$os-$arch" in
  Darwin-arm64) asset=macos-aarch64 ;;
  Darwin-x86_64) asset=macos-x86_64 ;;
  Linux-x86_64) asset=linux-x86_64 ;;
  Linux-aarch64) asset=linux-aarch64 ;;
  *) die "unsupported platform $os-$arch" ;;
esac
echo "$os $arch"

say "prerequisites"
if [[ $os == Darwin ]]; then
  xcode-select -p >/dev/null 2>&1 || die "run: xcode-select --install"
  git --version >/dev/null 2>&1 || die "git unusable; if the Xcode license is not accepted run: sudo xcodebuild -license accept"
fi
for tool in git gh curl unzip; do command -v "$tool" >/dev/null || die "missing $tool"; done
if [[ -n ${CI:-} ]]; then
  # an Actions installation token can be rejected by `gh auth status` (it calls /user)
  gh api rate_limit >/dev/null 2>&1 || die "CI: GH_TOKEN missing or invalid"
else
  gh auth status >/dev/null 2>&1 || die "run: gh auth login"
fi
echo "git, gh (authenticated), curl, unzip ok"

say "rokit $ROKIT_VERSION"
if ! command -v rokit >/dev/null && [[ ! -x $HOME/.rokit/bin/rokit ]]; then
  mkdir -p .cache/.tmp
  tmp=$(mktemp -d .cache/.tmp/rokit.XXXXXX)
  gh release download "$ROKIT_VERSION" -R rojo-rbx/rokit -p "rokit-${ROKIT_VERSION#v}-$asset.zip" -D "$tmp"
  unzip -q "$tmp"/*.zip -d "$tmp"
  "$tmp/rokit" self-install
  rm -rf "$tmp"
fi
export PATH="$HOME/.rokit/bin:$PATH" # self-install edits shell profiles, which CI never sources
if [[ -n ${GITHUB_PATH:-} ]]; then
  echo "$HOME/.rokit/bin" >>"$GITHUB_PATH" # later workflow steps find lune and rojo
fi
rokit --version

say "pinned tools (rokit.toml)"
if [[ -n ${CI:-} && -n ${GH_TOKEN:-} ]]; then
  # avoid anonymous GitHub API rate limits; Actions tokens (ghs_) fail rokit's parser, so skip it
  rokit authenticate github --token "$GH_TOKEN" --skip-parse --skip-verify
fi
rokit install --no-trust-check
for t in rojo selene stylua luau-lsp lune; do printf '%-9s %s\n' "$t" "$($t --version 2>&1 | head -1)"; done

say "lune type definitions"
lune setup >/dev/null
git checkout -- .luaurc 2>/dev/null || true # lune setup may reorder .luaurc; keep the committed one

if [[ ${1:-} == --tools ]]; then
  echo "tools only: gate skipped (--tools)"
  exit 0
fi

install_rc=0
doctor_rc=0
if [[ -x ./zn ]]; then
  say "install zn"
  ./zn install || install_rc=$?
  say "doctor"
  ./zn doctor || doctor_rc=$?
  say "repository hook"
  ./zn hooks || install_rc=$?
fi

say "gate"
z-nile/check.sh --full

if (( install_rc != 0 )); then
  die "zn install failed (see output above)"
fi
if (( doctor_rc != 0 )); then
  die "doctor failed (see checks above)"
fi

cat <<'EOF'

SETUP OK.
Optional, for playtesting: install Roblox Studio and the Rojo plugin (Studio > Plugins, or `rojo plugin install`),
then `rojo serve` and click Connect in Studio.
EOF
