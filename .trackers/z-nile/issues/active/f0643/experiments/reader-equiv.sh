#!/usr/bin/env bash
# E3: does one long-lived `git cat-file --batch-command` answer as `git rev-parse --verify --quiet` and `git cat-file -e`
# do, and does it see refs and objects that another process writes after it started?
set -euo pipefail
G=/Library/Developer/CommandLineTools/usr/bin/git
R="$(mktemp -d "${TMPDIR:-/tmp}/f0643-e3.XXXXXX")"
trap 'rm -rf "$R"' EXIT
mkdir -p "$R"
cd "$R"
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
$G init -q -b main
mkdir -p d/e
echo a >a.txt
echo b >d/e/b.txt
$G add -A
$G -c user.name=t -c user.email=t@example.invalid commit -qm one
$G tag -a -m t v1
$G update-ref refs/zn/state/status HEAD
$G symbolic-ref refs/heads/alias refs/heads/main
revs=(HEAD main refs/heads/main refs/heads/alias refs/zn/state/status refs/zn/missing 'main^{commit}' 'v1^{commit}' v1
	'main:a.txt' 'main:d/e/b.txt' 'main:d' 'main:nope.txt' 'refs/zn/missing:a.txt' 'HEAD~5' 'origin/main' 'main^{tree}')
mkfifo "$R/.in" "$R/.out"
$G cat-file --batch-command <"$R/.in" >"$R/.out" &
exec 3>"$R/.in" 4<"$R/.out"
ask() { # one info request, one line back
	printf 'info %s\n' "$1" >&3
	IFS= read -r line <&4
	printf '%s' "$line"
}
bad=0
for rev in "${revs[@]}"; do
	want=$($G rev-parse --verify --quiet "$rev" 2>/dev/null || echo MISSING)
	got=$(ask "$rev")
	gotoid=${got%% *}
	[[ $got == *" missing" || $got == *" ambiguous" ]] && gotoid=MISSING
	# rev-parse --verify prints the tag object for v1 and the peeled commit for v1^{commit}; cat-file does the same.
	if [[ $want != "$gotoid" ]]; then
		echo "DIFF $rev: rev-parse=$want cat-file=$got"
		bad=1
	else
		echo "same $rev: $want"
	fi
done
# freshness: another process writes a ref, a loose object, then packs and moves a ref
before=$(ask refs/zn/later)
oid=$(echo later | $G hash-object -w --stdin)
$G update-ref refs/zn/later "$(git rev-parse HEAD 2>/dev/null || $G rev-parse HEAD)"
after=$(ask refs/zn/later)
blob=$(ask "$oid")
$G pack-refs --all
$G -c user.name=t -c user.email=t@example.invalid commit -q --allow-empty -m two
$G repack -adq
packed=$(ask refs/heads/main)
echo "before write: $before"
echo "after update-ref: $after"
echo "new loose blob: $blob"
echo "after pack-refs, commit, repack: $packed (rev-parse: $($G rev-parse refs/heads/main))"
exec 3>&-
wait
[[ $before == *missing && $after != *missing && $blob != *missing && ${packed%% *} == "$($G rev-parse refs/heads/main)" ]] || bad=1
echo "result: $([[ $bad == 0 ]] && echo PASS || echo FAIL)"
