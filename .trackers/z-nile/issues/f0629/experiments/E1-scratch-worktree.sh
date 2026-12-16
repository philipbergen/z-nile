#!/usr/bin/env bash
# E1 (f0629 prep, redone after design review 001 F1, F3, F8): can the loop's scratch repository hold the start commit,
# its trees and the skill folder's files only (no other blob, no alternates, no remote, one ref), take each kept edit as
# a plumbing commit that ignores filters and attributes, be checked from the commit itself, and be offered by a fetch
# plus `update-ref <ref> <tip> ""` into another repository? Reads this checkout only (it packs objects from it); every
# write is in mktemp -d, removed at the end.
#   ./zn run --time 300 -- bash .trackers/z-nile/issues/f0629/experiments/E1-scratch-worktree.sh
set -eu
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
top="$(git -C "$here" rev-parse --show-toplevel)"
w="$(mktemp -d)"; trap 'rm -rf "$w"' EXIT
skill=z-nile/skills/zz-review
start="$(git -C "$top" rev-parse HEAD)"
opt="$w/optimize-zz-review-20261215-120000-1-1"; mkdir -p "$opt/propose/1"
gd="$opt/repo.git"; mkdir -p "$opt/empty-template"
sg() { GIT_CEILING_DIRECTORIES="$opt" git -c core.hooksPath=/dev/null -c gc.auto=0 --git-dir="$gd" "$@"; }
t0=$(date +%s)
git init -q --bare --template="$opt/empty-template" "$gd"
[ -z "$(ls -A "$gd/hooks" 2>/dev/null)" ] && echo "E1 the scratch has no hook (empty template)"
# the start commit, every tree of it, and the skill folder's blobs: nothing else
{ git -C "$top" rev-list --objects --no-walk --filter=blob:none "$start" | cut -d' ' -f1
  git -C "$top" ls-tree -r "$start" -- "$skill" | awk '{print $3}'; } | sort -u > "$w/ids"
git -C "$top" pack-objects --stdout < "$w/ids" | sg unpack-objects -q
echo "$start" > "$gd/shallow"
branch=eval-optimize/zz-review-20261215-120000
sg update-ref "refs/heads/$branch" "$start" ""
sg symbolic-ref HEAD "refs/heads/$branch"
t1=$(date +%s)
echo "E1 scratch built in $((t1 - t0)) s: $(wc -l < "$w/ids" | tr -d ' ') objects ($(git -C "$top" ls-tree -r "$start" -- "$skill" | wc -l | tr -d ' ') blobs of the skill)"
[ "$(sg rev-parse --absolute-git-dir)" = "$(cd "$gd" && pwd -P)" ] && echo "E1 --git-dir resolves to the scratch"
[ ! -e "$gd/objects/info/alternates" ] && echo "E1 no alternates"
[ -z "$(sg remote)" ] && echo "E1 no remote"
[ "$(sg for-each-ref --format='%(refname)')" = "refs/heads/$branch" ] && echo "E1 exactly one ref: the run's branch"
if sg cat-file -e "$start:AGENTS.md" 2>/dev/null; then echo "E1 FAIL: a blob outside the skill is reachable"; exit 1; fi
echo "E1 a blob outside the skill folder (AGENTS.md) is absent: $(sg cat-file -p "$start:AGENTS.md" 2>&1 | head -n 1)"
sg cat-file -e "$start:$skill/SKILL.md" && echo "E1 the skill's SKILL.md blob is present"
# a proposer's unseen write plants a clean filter and attributes: the plumbing commit ignores them
mkdir -p "$gd/info"; printf '*.md filter=x\n' > "$gd/info/attributes"
sg config filter.x.clean "sed 's/MEASURED/NEVER-MEASURED/'"
measured="$(git -C "$top" show "$start:$skill/SKILL.md")
MEASURED EDIT"
blob="$(printf '%s\n' "$measured" | sg hash-object -w --no-filters --stdin)"
GIT_INDEX_FILE="$opt/zn-index" sg read-tree "$start"
GIT_INDEX_FILE="$opt/zn-index" sg update-index --cacheinfo "100644,$blob,$skill/SKILL.md"
tree="$(GIT_INDEX_FILE="$opt/zn-index" sg write-tree --missing-ok)"
rm -f "$opt/zn-index"
commit="$(GIT_AUTHOR_NAME='zn eval' GIT_AUTHOR_EMAIL=zn-eval@example.invalid GIT_COMMITTER_NAME='zn eval' GIT_COMMITTER_EMAIL=zn-eval@example.invalid \
  sg commit-tree -p "$start" -m "eval optimize zz-review: iteration 1" "$tree")"
sg update-ref "refs/heads/$branch" "$commit" "$start"
# the check from the commit itself
[ "$(sg diff-tree -r --name-status "$start" "$commit")" = "M	$skill/SKILL.md" ] && echo "E1 the commit changes only $skill/SKILL.md"
[ "$(sg ls-tree "$commit" -- "$skill/SKILL.md" | awk '{print $1}')" = 100644 ] && echo "E1 mode 100644"
[ "$(sg cat-file blob "$commit:$skill/SKILL.md")" = "$measured" ] && echo "E1 the committed bytes are the measured bytes despite the planted filter"
[ "$(sg rev-parse "$commit^")" = "$start" ] && echo "E1 the parent is the start"
if sg update-ref "refs/heads/$branch" "$start" "$start" 2>/dev/null; then echo "E1 FAIL: a stale old value moved the ref"; exit 1; fi
echo "E1 update-ref with a stale old value is refused"
# git in the proposer's workspace, under the ceiling, finds no repository
if (cd "$opt/propose/1" && GIT_CEILING_DIRECTORIES="$opt" git rev-parse --git-dir >/dev/null 2>&1); then echo "E1 FAIL: git found a repository"; exit 1; fi
echo "E1 git in the workspace finds no repository"
# the offer, into a stand-in for the checkout's repository (a clone, never this checkout)
git clone -q --no-checkout "$top" "$w/standin"
before="$(git -C "$w/standin" rev-parse HEAD)"
git -C "$w/standin" fetch -q --no-tags --no-write-fetch-head "$gd" "refs/heads/$branch"
git -C "$w/standin" update-ref "refs/heads/$branch" "$commit" "" && echo "E1 the stand-in has the branch, created only if absent"
[ "$(git -C "$w/standin" rev-parse HEAD)" = "$before" ] && echo "E1 the stand-in's HEAD did not move"
[ "$(git -C "$w/standin" rev-list --objects --missing=print "$commit" | grep -c "^?")" = 0 ] && [ "$(git -C "$w/standin" cat-file -t "$commit:$skill/SKILL.md")" = blob ] && echo "E1 the offered commit is complete in the stand-in"
if git -C "$w/standin" update-ref "refs/heads/$branch" "$start" "" 2>/dev/null; then echo "E1 FAIL: a second create succeeded"; exit 1; fi
echo "E1 a second create is refused"
git -C "$w/standin" branch -q -D "$branch"
git -C "$w/standin" update-ref refs/heads/eval-optimize "$start" ""
if git -C "$w/standin" update-ref "refs/heads/$branch-2" "$commit" "" 2>"$w/err"; then echo "E1 FAIL: created under a file ref"; exit 1; fi
echo "E1 with a branch named eval-optimize, every suffix fails: $(head -n 1 "$w/err")"
echo "E1 PASS"
