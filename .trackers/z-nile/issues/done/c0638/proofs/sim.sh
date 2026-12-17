#!/usr/bin/env bash
# c0638 AC3, a one-time proof (check.sh only, never promoted: it builds three engines and runs two slow specs).
# The narrowed close-cli.spec.luau and approve-main.spec.luau pass against
#   today:  today's Go engine, unchanged (the layout with worktrees);
#   sim:    a simulated worktree-free engine of f0618's shape: a close without --carry publishes from the main
#           checkout (--carry still refuses there), and approve makes no .worktree/.approve-<id>: it records in a
#           throwaway checkout under .cache and keeps a record it could not publish in refs/zn/pending-approve/<id>;
# and they fail against
#   noref:  the simulated engine with the kept record lost (approve-main must say no record was kept).
# The sim's close from the main checkout must be seen to succeed (its call log), so the worktree-free branch of the
# narrowed close case is proven to run. Each engine is reached through ZN_GO_BIN by a shim that keeps zn's one check a
# child cannot make (approve's terminal on stdin). Everything is built and written under the checkout's .cache/c0638-sim (z-nile/.cache is the runner's).
# ac.sh runs it from z-nile/. Each source edit is anchored: an anchor that is not found exactly once stops the proof
# (the engine moved since prep; re-derive the edit, never weaken the check).
set -euo pipefail
TOP=$(git rev-parse --show-toplevel)
OUT="$TOP/.cache/c0638-sim"
CLOSE=tests/acceptance/c0278/close-cli.spec.luau
APPROVE=tests/acceptance/c0369/approve-main.spec.luau
rm -rf "$OUT"
mkdir -p "$OUT"

edit() { # <file> <old> <new>: replace the one occurrence of <old>
	F="$1" OLD="$2" NEW="$3" perl -0777 -i -pe '
		BEGIN { $o = $ENV{OLD}; $n = $ENV{NEW} }
		my $c = () = /\Q$o\E/g;
		die "c0638 sim: $ENV{F}: the anchor occurs $c times, not once (the engine moved): stop\n" unless $c == 1;
		s/\Q$o\E/$n/;
	' "$1"
}

build() { # <name> <source dir>
	(cd "$2" && go build -buildvcs=false -o "$OUT/zn-$1" ./cmd/zn)
	cat >"$OUT/shim-$1.sh" <<EOF
#!/usr/bin/env bash
if [[ \${1:-} == approve ]]; then
	reading=0
	for a in "\$@"; do case \$a in --check | --queue | --ruling | --help) reading=1 ;; esac; done
	if [[ \$reading == 0 && ! -t 0 ]]; then
		echo "\${2:-}: approve is refused without a terminal on stdin." >&2
		exit 1
	fi
fi
rc=0
"$OUT/zn-$1" "\$@" || rc=\$?
{ printf '%s\t%s\t%s\n' "\$rc" "\$PWD" "\$*" >&9; } 2>/dev/null || true
exit \$rc
EOF
	chmod +x "$OUT/shim-$1.sh"
}

run() { # <name> <spec>...: the specs against engine <name>; its shim logs each call to fd 9 (the jail and the
	# runner's cleanup leave no file a spec's child could write that outlives the run; an inherited descriptor is open)
	ZN_GO_BIN="$OUT/shim-$1.sh" ZN_LUAU_SPECS=run lune run tests/run -- "${@:2}"
}

specs=("$CLOSE")
if [[ -f $APPROVE ]]; then
	specs+=("$APPROVE")
else
	echo "c0638 sim: $APPROVE is retired (c0524): only the close spec is proven"
fi

# today: the engine as it is
cp -R "$TOP/z-nile/go" "$OUT/today"
build today "$OUT/today"

# sim: f0618's shape
cp -R "$TOP/z-nile/go" "$OUT/sim"
edit "$OUT/sim/internal/cmd/closecmd/closecmd.go" \
	'	if err := cli.RefuseInMainCheckout(ctx, e.RepoRoot, e.Environ, "close", "", ""); err != nil {' \
	'	if err := cli.RefuseInMainCheckout(ctx, e.RepoRoot, e.Environ, "close", "", ""); err != nil && carry {'
edit "$OUT/sim/internal/cmd/approve/place.go" \
	'return filepath.Join(r.mainRoot(), ".worktree", ".approve-"+id)' \
	'return filepath.Join(r.mainRoot(), ".cache", "sim-approve-"+id)'
edit "$OUT/sim/internal/cmd/approve/approve.go" \
	'var scratchRe = regexp.MustCompile(`/\.worktree/\.approve-[^/]+$`)' \
	'var scratchRe = regexp.MustCompile(`/\.cache/sim-approve-[^/]+$`)'
edit "$OUT/sim/internal/cmd/approve/approve.go" \
	'func (c *command) place(id, top string, publishOnly bool) (int, error) {
	c.fetchMain()
	r, err := newReader(c.ctx, c.env)' \
	'func (c *command) place(id, top string, publishOnly bool) (int, error) {
	c.fetchMain()
	r0, err := newReader(c.ctx, c.env)
	if err != nil {
		return 0, err
	}
	sim := r0.scratch(id)
	ref := "refs/zn/pending-approve/" + id
	if sha, ok := r0.git("rev-parse", "-q", "--verify", ref); ok && strings.TrimSpace(sha) != "" {
		if _, ok := r0.git("worktree", "add", "-q", "--detach", sim, strings.TrimSpace(sha)); ok {
			r0.git("update-ref", "-d", ref)
		}
	}
	defer func() {
		if _, err := os.Stat(sim); err != nil {
			return
		}
		subj, _ := r0.git("-C", sim, "log", "-1", "--format=%s")
		head, _ := r0.git("-C", sim, "rev-parse", "HEAD")
		head = strings.TrimSpace(head)
		if strings.TrimSpace(subj) == "tracker: approve "+id {
			if _, on := r0.git("merge-base", "--is-ancestor", head, originMain); !on {
				r0.git("update-ref", ref, head)
			}
		}
		r0.git("worktree", "remove", "--force", sim)
	}()
	r, err := newReader(c.ctx, c.env)'
build sim "$OUT/sim"

# noref: the sim that loses the record a failed publish kept
cp -R "$OUT/sim" "$OUT/noref"
edit "$OUT/noref/internal/cmd/approve/approve.go" \
	'				r0.git("update-ref", ref, head)' \
	'				_ = ref'
build noref "$OUT/noref"

run today "${specs[@]}" 9>>"$OUT/calls-today.log"
run sim "${specs[@]}" 9>>"$OUT/calls-sim.log"
if ! grep -qE $'^0\t.*/main\tclose c0660 --reason ' "$OUT/calls-sim.log"; then
	echo "c0638 sim: the simulated engine never closed c0660 from the main checkout: the worktree-free case did not run" >&2
	exit 1
fi
if [[ -f $APPROVE ]]; then
	if out=$(run noref "$APPROVE" 2>&1 9>>"$OUT/calls-noref.log"); then
		echo "c0638 sim: approve-main.spec.luau passed against an engine that loses the kept record" >&2
		exit 1
	fi
	if [[ $out != *"the failed publish kept no record"* ]]; then
		printf '%s\n' "$out" | tail -20 >&2
		echo "c0638 sim: approve-main.spec.luau failed against noref, but not for the lost record" >&2
		exit 1
	fi
fi
echo "c0638 sim: today and the worktree-free simulation pass; the lost-record engine fails"
