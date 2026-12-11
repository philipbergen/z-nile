#!/usr/bin/env bash
# c0552 parity fixture (final-review-001 F4; built from that review's own probe): runs one command script against a
# throwaway fixture repository in one form (lua: the Luau engine; go: ZN_GO_BIN=<GOBIN>) at the SAME path, and saves
# every stdout, stderr, exit code and the files the commands wrote. Usage: parity-fixture.sh lua|go <GOBIN>.
# Everything lives under .cache/c0552-parity-diff of the checkout; the fixture has its own repositories and HOME.
# Run it through parity-diff.sh, which builds the binary, runs both forms and compares them.
set -u
FORM=$1 # lua | go
TOP=$(git -C "$(dirname "$0")" rev-parse --show-toplevel)
BASE=$TOP/.cache/c0552-parity-diff/fx
OUT=$TOP/.cache/c0552-parity-diff/fxout/$FORM
GOBIN=${2:?usage: parity-fixture.sh lua|go <GOBIN>}
rm -rf "$BASE" "$OUT"
mkdir -p "$BASE" "$OUT"
REALHOME=$HOME
# the fixture is its own set of repositories: plain git, no user or system config, no walk above the fixture
FXPATH=$(printf "%s" "$PATH" | tr ":" "\n" | grep -v "/z-nile/bin$" | paste -sd: -)
export GIT_CEILING_DIRECTORIES=$TOP/.cache/c0552-parity-diff
FXHOME=$BASE/home
mkdir -p "$FXHOME"
ln -s "$REALHOME/.rokit" "$FXHOME/.rokit"
KIMI=$BASE/kimi-sessions
mkdir -p "$KIMI"
ORIGIN=$BASE/origin.git
MAIN=$BASE/main
WT=$BASE/wt

G() { # git in a fixture dir with a fixed identity and date
  local dir=$1
  shift
  env -i PATH="$FXPATH" HOME="$FXHOME" GIT_CEILING_DIRECTORIES="$TOP/.cache/c0552-parity-diff" GIT_CONFIG_NOSYSTEM=1 GIT_AUTHOR_NAME="${AUTHOR:-Ann}" GIT_AUTHOR_EMAIL="${EMAIL:-ann@example.invalid}" \
    GIT_COMMITTER_NAME="${AUTHOR:-Ann}" GIT_COMMITTER_EMAIL="${EMAIL:-ann@example.invalid}" \
    GIT_AUTHOR_DATE="${DATE:-2026-10-01T09:00:00Z}" GIT_COMMITTER_DATE="${DATE:-2026-10-01T09:00:00Z}" \
    git -C "$dir" "$@"
}

doc() { # id type raft status size extra-front-lines
  cat <<EOF
---
id: $1
type: $2
title: Item $1
slug: item-$1
raft: $3
depends_on: []
tributary: core
risk: normal
size: $5
emergent: false
design: ready
created: 2026-10-05
status: $4
${6:-}---

# $1: Item $1

## Problem
Problem.

## Solution
Solution.
EOF
}

G "$BASE" init -q --bare -b main "$ORIGIN"
G "$BASE" init -q -b main "$MAIN"
G "$MAIN" config user.name Ann
G "$MAIN" config user.email ann@example.invalid
G "$MAIN" remote add origin "$ORIGIN"
cp "$TOP/zn" "$MAIN/zn"
mkdir -p "$MAIN/z-nile"
for sub in engine lib templates roots.luau; do cp -R "$TOP/z-nile/$sub" "$MAIN/z-nile/$sub"; done
cp "$TOP/.luaurc" "$MAIN/.luaurc"
printf '.cache/\n.worktree/\n' >"$MAIN/.gitignore"
printf 'retired = []\n\n[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n' >"$MAIN/z-nile/projects.toml"
R=$MAIN/.trackers/z-nile
mkdir -p "$R/issues/c0010/acceptance" "$R/issues/c0012" "$R/issues/c0013" "$R/issues/active/c0020" \
  "$R/issues/done/f0030/spend.d" "$R/issues/done/d0040" "$R/issues/done/c0050" "$R/rafts/R0010" "$R/rafts/done/R0030"
printf '100\n' >"$MAIN/.trackers/next"
doc c0010 chore "" prepared-a-b-c 20 >"$R/issues/c0010/c0010.md"
printf '#!/usr/bin/env bash\necho one\n' >"$R/issues/c0010/check.sh"
doc c0012 chore R0010 prepared-a-b-d 30 >"$R/issues/c0012/c0012.md"
doc c0013 feature R0010 prepared-a-b-e 30 >"$R/issues/c0013/c0013.md"
doc c0020 chore R0020 active-a-b-c 10 >"$R/issues/active/c0020/c0020.md"
doc f0030 feature R0030 done-a-b-c 40 >"$R/issues/done/f0030/f0030.md"
doc d0040 defect "" done-a-b-d 5 $'fixes: [f0030]\n' >"$R/issues/done/d0040/d0040.md"
doc c0050 chore "" done-a-b-e 5 >"$R/issues/done/c0050/c0050.md"
cat >"$R/rafts/R0010/R0010.md" <<'EOF'
---
id: R0010
type: chore
title: Raft ten
slug: raft-ten
issues: [c0012, c0013]
design: ready
created: 2026-10-05
status: prepared-a-b-f
---

# R0010: Raft ten
EOF
cat >"$R/rafts/done/R0030/R0030.md" <<'EOF'
---
id: R0030
type: feature
title: Raft thirty
slug: raft-thirty
issues: [f0030]
design: ready
created: 2026-10-01
status: done-a-b-g
---

# R0030: Raft thirty
EOF
printf '# Review 001: R0030 (design mode)\n\n### F1 [low] x\nConsequences: none\n\nVerdict: approve\n' >"$R/rafts/done/R0030/design-review-001.md"
printf 'when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured\n2026-10-05 10:00\tbuild\t30\t10\tbuild\t400\tclaude-opus-4-6\t1.500\t0.500\t2.000\t\t\n2026-10-05 11:00\todd phase\t1\t0\tzzz\t7\t\t\t\t\t\ttokens\n' >"$R/issues/done/f0030/spend.d/host-00000001.tsv"
cat >"$R/issues/done/f0030/spend.md" <<'EOF'
# Spend: f0030 Item f0030

| # | when | commit | +lines | -lines | minutes | attribution | phase | tokens | model |
|---|---|---|---|---|---|---|---|---|---|
| 1 | 2026-10-04 09:00 | capture | 0 | 0 | 2.5 | spend | capture | 100 | claude-opus-4-6 |
| 2 | 2026-10-04 10:00 | f0030: build it | 50 | 5 | 12.3 | explicit | build | 900 | claude-opus-4-6 |

**Total:** +50 / -5 lines, 14.8 agent-minutes, 1000 tokens over 2 records
<!-- totals: added=50 removed=5 minutes=14.8 records=2 tokens=1000 -->
EOF
cat >"$R/issues/done/d0040/spend.md" <<'EOF'
# Spend: d0040 Item d0040

| # | when | commit | +lines | -lines | minutes | attribution | phase | tokens |
|---|---|---|---|---|---|---|---|---|
| 1 | 2026-10-06 09:00 | d0040: fix | 5 | 1 | 3.0 | explicit | build | |
EOF
printf '# Spend: c0050\n\n| 1 | not a row |\n' >"$R/issues/done/c0050/spend.md"
G "$MAIN" add -A
G "$MAIN" commit -qm "tracker: new seed"
AUTHOR=Bob EMAIL=bob@example.invalid DATE=2026-10-07T10:00:00Z G "$MAIN" commit -q --allow-empty -m "tracker: touch

Co-Authored-By: Claude Opus <noreply@anthropic.com>"
G "$MAIN" push -q -u origin main
G "$MAIN" worktree add -q -b prep-c0010 "$WT" origin/main
# prep work on the branch: check.sh edit + a new acceptance spec, committed
printf '#!/usr/bin/env bash\necho one\necho two\necho three\n' >"$WT/.trackers/z-nile/issues/c0010/check.sh"
mkdir -p "$WT/.trackers/z-nile/issues/c0010/acceptance"
printf -- '--!strict\nreturn 1\n' >"$WT/.trackers/z-nile/issues/c0010/acceptance/a.spec.luau"
DATE=2026-10-08T10:00:00Z G "$WT" add -A
DATE=2026-10-08T10:00:00Z G "$WT" commit -qm "prep c0010"

N=0
run() { # label dir [VAR=val ...] -- args...
  local label=$1 dir=$2
  shift 2
  local extra=()
  while [[ $1 != -- ]]; do
    extra+=("$1")
    shift
  done
  shift
  N=$((N + 1))
  local tag
  tag=$(printf '%02d-%s' "$N" "$label")
  local gobin=()
  [[ $FORM == go ]] && gobin=("ZN_GO_BIN=$GOBIN")
  (cd "$dir" && env -i PATH="$FXPATH" HOME="$FXHOME" GIT_CEILING_DIRECTORIES="$TOP/.cache/c0552-parity-diff" GIT_CONFIG_NOSYSTEM=1 TMPDIR="${TMPDIR:-/tmp}" ZN_LIVE=off PICKMAN_KIMI_SESSIONS="$KIMI" \
    ${gobin[@]+"${gobin[@]}"} ${extra[@]+"${extra[@]}"} ./zn "$@" >"$OUT/$tag.out" 2>"$OUT/$tag.err")
  echo "exit=$?" >"$OUT/$tag.code"
}

# ---- record
printf 'wall=2.000 cpu=0.500\n' >"$BASE/rpt.txt"
printf 'wall=3.250\n' >"$BASE/rpt-nocpu.txt"
printf 'wall=1.000 cpu=0.250\n' >"$WT/rel-rpt.txt"
run rec-report "$WT" -- record --id c0010 --phase test --subject parity-run --report "$BASE/rpt.txt"
run rec-nocpu "$WT" -- record --id c0010 --phase test --subject nocpu --report "$BASE/rpt-nocpu.txt"
run rec-missing-report "$WT" -- record --id c0010 --phase test --subject missing --report "$BASE/none.txt"
run rec-rel-report "$WT" -- record --id c0010 --phase test --subject rel --report rel-rpt.txt
run rec-other "$WT" -- record --id c0010 --phase other --subject arun --wall 2 --cpu 1
run rec-other2 "$WT" -- record --id c0010 --phase other --subject arun2 --wall 0.5 --cpu 0.25
run rec-row "$WT" -- record --id c0010 --phase build --subject "tab	and|pipe" --wall 1.23456 --tokens 12.7 --model m-1 --ai 3 --unmeasured cpu --unmeasured test
run rec-badnum "$WT" -- record --id c0010 --phase build --subject badnum --wall abc --tokens xyz
run rec-noid "$WT" -- record --phase test --subject noid --wall 0.75
run rec-defaults "$WT" -- record
mkdir -p "$WT/sub"
run rec-subdir "$WT/sub" -- record --id c0010 --subject fromsub --wall 0.1
run rec-test-explicit "$WT" -- record --id c0010 --phase test --subject explicit --wall 4 --test 1.5

# ---- spend refusals
run sp-usage "$WT" -- spend
run sp-badid "$WT" -- spend bogus --phase prep
run sp-nophase "$WT" -- spend c0010
run sp-build "$WT" -- spend c0010 --phase build
run sp-codereview "$WT" -- spend c0010 --phase code-review
run sp-bogusphase "$WT" -- spend c0010 --phase bogus
run sp-badmodel "$WT" -- spend c0010 --phase prep --model "bad model"
run sp-twomodels "$WT" -- spend c0010 --phase prep --model a --model b
run sp-main "$MAIN" -- spend c0010 --phase prep
run sp-offline "$WT" PICKMAN_PUBLISH=0 -- spend c0010 --phase prep
run sp-notorigin "$WT" -- spend c9999 --phase capture
run sp-noraft "$WT" -- spend R0099 --phase prep
run sp-active-capture "$WT" -- spend c0020 --phase capture
run sp-active-prep "$WT" -- spend c0020 --phase prep
run sp-done "$WT" -- spend f0030 --phase deliver

# ---- spend begin + measured (prep, with a kimi and a grok session in the span)
run sp-begin "$WT" -- spend c0010 --phase prep --begin --time 5 --tokens 9
sleep 1
NOW=$(date +%s)
ENC=$(python3 -I -c 'import sys,urllib.parse; print(urllib.parse.quote(sys.argv[1], safe="-._~"))' "$WT")
mkdir -p "$FXHOME/.grok/sessions/$ENC/s1" "$KIMI/k1/agents/main"
printf '{"timestamp":%s,"totalTokens":1000}\n{"timestamp":%s,"totalTokens":1750}\n' "$NOW" "$NOW" >"$FXHOME/.grok/sessions/$ENC/s1/updates.jsonl"
printf '{"cwd":"%s"}\n' "$WT" >"$KIMI/k1/state.json"
printf '{"type":"usage.record","inputOther":40,"inputCacheCreation":2,"output":8}\n' >"$KIMI/k1/agents/main/wire.jsonl"
sleep 1
run sp-prep "$WT" -- spend c0010 --phase prep --model claude-opus-4-6
run sp-prep-again "$WT" -- spend c0010 --phase prep --model claude-opus-4-6 --note "second note"
run sp-designreview-same "$WT" -- spend c0010 --phase design-review --model claude-opus-4-6
run sp-capture-declared "$WT" ZN_CLI=grok -- spend c0010 --phase capture --model grok-9
run sp-capture-dispatch "$WT" ZN_CLI=grok ZN_DISPATCH=1 -- spend c0010 --phase capture --model grok-9
# ---- raft sharing
run sp-raft-begin "$WT" -- spend R0010 --phase design-review --begin
run rec-for-raft "$WT" -- record --id R0010 --phase other --subject raftrun --wall 1 --cpu 1
run sp-raft "$WT" -- spend R0010 --phase design-review --model claude-opus-4-6 --note design-review-001
run sp-raft-prep "$WT" -- spend R0010 --phase prep

# ---- provenance record
run pv-usage "$WT" -- provenance
run pv-bogus-sub "$WT" -- provenance bogus
run pv-noargs "$WT" -- provenance record
run pv-badid "$WT" -- provenance record bogus confirmed
run pv-approved "$WT" -- provenance record c0010 approved
run pv-main "$MAIN" -- provenance record c0010 confirmed
run pv-offline "$WT" PICKMAN_PUBLISH=0 -- provenance record c0010 confirmed
run pv-confirmed "$WT" -- provenance record c0010 confirmed --actor human:Ann --detail note=ok
run pv-confirmed-again "$WT" -- provenance record c0010 confirmed --actor human:Ann --detail note=ok
run pv-badactor "$WT" -- provenance record c0010 ranked --actor bogus
run pv-gitident "$WT" -- provenance record c0010 unblocked
run pv-agenthint "$WT" CLAUDECODE=1 CLAUDE_EFFORT=high -- provenance record c0010 ranked --detail "rank=3"
run pv-znactor "$WT" ZN_ACTOR=agent:opus-5-5 -- provenance record c0010 ranked
run pv-pipe-detail "$WT" -- provenance record c0010 ranked --actor human:Ann --detail "a|b"
run pv-active-confirmed "$WT" -- provenance record c0020 confirmed --actor human:Ann
run pv-active-unblocked "$WT" -- provenance record c0020 unblocked --actor human:Ann
run pv-done "$WT" -- provenance record f0030 confirmed --actor human:Ann
run pv-notorigin "$WT" -- provenance record c9999 confirmed --actor human:Ann
run pv-raft "$WT" -- provenance record R0010 ranked --actor human:Ann

# ---- who
run who-usage "$WT" -- who
run who-bogus "$WT" -- who bogus
run who-missing "$WT" -- who c9999
run who-c0010 "$WT" -- who c0010
run who-c0020 "$WT" -- who c0020
run who-f0030 "$WT" -- who f0030
run who-R0010 "$WT" -- who R0010
run who-R0030 "$WT" -- who R0030
run who-from-sub "$WT/sub" -- who c0010

# ---- metrics
run met "$WT" -- metrics
run met-active "$WT" -- metrics --include-active
run met-f0030 "$WT" -- metrics f0030
run met-R0010 "$WT" -- metrics R0010
run met-R0030 "$WT" -- metrics R0030
run met-missing "$WT" -- metrics c9999
run met-main "$MAIN" -- metrics f0030
run met-sub "$WT/sub" -- metrics

# ---- snapshots of what the commands wrote
snap() {
  {
    echo "## measure.tsv"
    cat "$WT/.cache/measure.tsv" 2>/dev/null
    for f in $(cd "$WT" && find .trackers -name '*.tsv' -o -name provenance.md | sort); do
      echo "## $f"
      cat "$WT/$f"
    done
    echo "## wt log"
    G "$WT" log --format='%s|%an|%b' origin/main..HEAD
    echo "## wt files per commit"
    G "$WT" log --format='-- %s' --name-status origin/main..HEAD
    echo "## origin log"
    G "$ORIGIN" log --format='%s|%an' main
    echo "## wt status"
    G "$WT" status --short
    echo "## cache files"
    (cd "$WT" && ls .cache | sort)
  } >"$OUT/zz-snapshot.txt" 2>&1
}
snap

# ---- malformed inputs (after the snapshot)
printf 'not a provenance record\n' >"$WT/.trackers/z-nile/issues/c0010/provenance.md"
run who-badrecord "$WT" -- who c0010
G "$WT" checkout -q -- .trackers/z-nile/issues/c0010/provenance.md 2>/dev/null
mkdir -p "$WT/.trackers/z-nile/issues/c0010/spend.d"
printf 'garbage\n' >"$WT/.trackers/z-nile/issues/c0010/spend.d/zzz.tsv"
run who-badspend "$WT" -- who c0010
run met-badspend-active "$WT" -- metrics --include-active
rm "$WT/.trackers/z-nile/issues/c0010/spend.d/zzz.tsv"
printf 'garbage\n' >"$WT/.trackers/z-nile/issues/done/f0030/spend.d/zzz.tsv"
run met-badspendd "$WT" -- metrics
rm "$WT/.trackers/z-nile/issues/done/f0030/spend.d/zzz.tsv"
# local ledger diverged from origin's
python3 -I - "$WT/.trackers/z-nile/issues/done/f0030/spend.md" <<'EOF'
import sys
p = sys.argv[1]
s = open(p).read().replace("| 50 | 5 | 12.3 |", "| 51 | 5 | 12.3 |")
open(p, "w").write(s)
EOF
run met-diverged "$WT" -- metrics f0030
G "$WT" checkout -q -- .trackers/z-nile/issues/done/f0030/spend.md
# symlinked .cache (design: Go refuses, Perl followed)
mv "$WT/.cache" "$BASE/realcache"
ln -s "$BASE/realcache" "$WT/.cache"
run rec-symlink-cache "$WT" -- record --id c0010 --subject symlinked --wall 1
rm "$WT/.cache"
mv "$BASE/realcache" "$WT/.cache"
# .git-less sandbox
NOGIT=$BASE/nogit
mkdir -p "$NOGIT"
cp "$MAIN/zn" "$NOGIT/zn"
cp -R "$MAIN/z-nile" "$NOGIT/z-nile"
cp "$MAIN/.luaurc" "$NOGIT/.luaurc"
cp -R "$MAIN/.trackers" "$NOGIT/.trackers"
run met-nogit "$NOGIT" -- metrics f0030
run who-nogit "$NOGIT" -- who f0030
run rec-nogit "$NOGIT" -- record --subject nogit --wall 1
echo "done $FORM: $N commands"
