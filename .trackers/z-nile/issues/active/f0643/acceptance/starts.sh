#!/usr/bin/env bash
# f0643 AC2 (and prep's E1, E4, E5): count every process the uncached Go suite starts.
#
# usage: starts.sh <z-nile/go dir> <fresh output dir>
#
# It builds a go-build overlay of the standard library's os/exec: a copy of exec.go that, after each successful
# os.StartProcess, appends one line to <out>/starts.log ("S", the starter's pid, the child's pid, the program's path,
# its arguments, its caller frames), and a new file whose init appends one line per Go process ("P", pid, parent pid,
# folder, argv[0]). GOFLAGS carries the overlay, so the test binaries and every binary a test builds with go build log
# too. It waits up to 120 s for the 1-minute load to fall below half the CPUs (as gobudget does), runs
# `go test -count=1 -json ./...` in the module inside the signal jail, and prints:
#   load before the run: <load> on <n> CPUs
#   starts: <n> git of <m> processes
#   packages: <p> passed, <f> failed
#   test binaries: <k>
# It exits 0 when every package passed, 1 when one failed, the run could not start, or the overlay logged fewer test
# binaries than packages passed or no git start (it did not apply), 2 on bad arguments. It writes only
# under <out> (which must not exist yet: it is created here) and in the Go build cache.
set -uo pipefail
if (($# != 2)); then
	echo "usage: starts.sh <z-nile/go dir> <fresh output dir>" >&2
	exit 2
fi
mod=$(cd "$1" && pwd -P) || exit 2
out=$2
if [[ -e $out || -L $out ]]; then
	echo "starts.sh: $out exists; give a fresh folder" >&2
	exit 2
fi
mkdir -p "$out" || exit 1
out=$(cd "$out" && pwd -P)
fence="$mod/../lib/fence.sh"
[[ -f $fence ]] || {
	echo "starts.sh: no $fence" >&2
	exit 1
}
goroot=$(cd "$mod" && GOTOOLCHAIN=local go env GOROOT) || exit 1
src="$goroot/src/os/exec/exec.go"
anchor=$'\tstarted = true\n'
if [[ $(grep -c $'^\tstarted = true$' "$src") != 1 ]]; then
	echo "starts.sh: $src no longer has exactly one 'started = true' line; update the overlay's anchor" >&2
	exit 1
fi
perl -0pe 's/\n\tstarted = true\n/\n\tstarted = true\n\tprofStart(c, lp)\n/' "$src" >"$out/exec.go" || exit 1
grep -q 'profStart(c, lp)' "$out/exec.go" || exit 1
cat >"$out/zz_prof.go" <<EOF
package exec

import (
	"os"
	"runtime"
	"strconv"
	"strings"
)

const profPath = "$out/starts.log"

func profWrite(line string) {
	f, err := os.OpenFile(profPath, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)
	if err != nil {
		return
	}
	f.Write([]byte(line))
	f.Close()
}

func profClean(s string) string { return strings.NewReplacer("\t", " ", "\n", " ").Replace(s) }

func init() {
	wd, _ := os.Getwd()
	argv0 := ""
	if len(os.Args) > 0 {
		argv0 = os.Args[0]
	}
	profWrite("P\t" + strconv.Itoa(os.Getpid()) + "\t" + strconv.Itoa(os.Getppid()) + "\t" + profClean(wd) + "\t" + profClean(argv0) + "\n")
}

func profStart(c *Cmd, lp string) {
	pcs := make([]uintptr, 24)
	n := runtime.Callers(3, pcs)
	frames := runtime.CallersFrames(pcs[:n])
	var fs []string
	for {
		fr, more := frames.Next()
		if fr.Function != "" {
			fs = append(fs, fr.Function)
		}
		if !more || len(fs) >= 14 {
			break
		}
	}
	args := ""
	if len(c.Args) > 1 {
		args = strings.Join(c.Args[1:], " ")
	}
	if len(args) > 300 {
		args = args[:300]
	}
	profWrite("S\t" + strconv.Itoa(os.Getpid()) + "\t" + strconv.Itoa(c.Process.Pid) + "\t" + profClean(lp) + "\t" + profClean(args) + "\t" + profClean(strings.Join(fs, ";")) + "\n")
}
EOF
printf '{"Replace": {"%s": "%s", "%s": "%s"}}\n' "$src" "$out/exec.go" "$goroot/src/os/exec/zz_prof.go" "$out/zz_prof.go" >"$out/overlay.json"
: >"$out/starts.log"
# Wait, as gobudget does, up to 120 s for the 1-minute load to fall below half the CPUs: two tests hold a 2 s product
# bound (stateutil's TestFactsPokeHasNoMemory, TestSnapshot) that a loaded machine under the profiler can miss (E9).
cpus=$(getconf _NPROCESSORS_ONLN 2>/dev/null || echo 2)
load1() {
	if [[ -r /proc/loadavg ]]; then
		cut -d' ' -f1 /proc/loadavg
	else
		sysctl -n vm.loadavg 2>/dev/null | tr -d '{}' | awk '{print $1}'
	fi
}
for _ in $(seq 1 60); do
	l=$(load1)
	[[ -z $l ]] && break
	awk -v l="$l" -v c="$cpus" 'BEGIN { exit !(l < c / 2) }' && break
	sleep 2
done
echo "load before the run: $(load1) on $cpus CPUs"
(
	# shellcheck source=/dev/null
	source "$fence" && cd "$mod" &&
		GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS="-overlay=$out/overlay.json" \
			pickman_signal_jail -- go test -count=1 -json ./... >"$out/test.json" 2>"$out/test.err"
)
rc=$?
total=$(awk -F'\t' '$1 == "S"' "$out/starts.log" | wc -l | tr -d ' ')
git=$(awk -F'\t' '$1 == "S" && $4 ~ /(^|\/)git$/' "$out/starts.log" | wc -l | tr -d ' ')
binaries=$(awk -F'\t' '$1 == "P" && $5 ~ /\.test$/' "$out/starts.log" | wc -l | tr -d ' ')
passed=$(grep -v '"Test":' "$out/test.json" | grep -c '"Action":"pass"')
failed=$(grep -v '"Test":' "$out/test.json" | grep -c '"Action":"fail"')
echo "starts: $git git of $total processes"
echo "packages: $passed passed, $failed failed"
echo "test binaries: $binaries"
if ((binaries < passed || git == 0)); then
	echo "starts.sh: the overlay logged $binaries test binaries and $git git starts for $passed passing packages: it did not apply" >&2
	exit 1
fi
if ((rc != 0 || failed != 0 || passed == 0)); then
	grep -v '"Test":' "$out/test.json" | grep '"Action":"fail"' | sed 's/.*"Package":"\([^"]*\)".*/FAIL \1/' | head -20
	tail -n 5 "$out/test.err"
	exit 1
fi
exit 0
