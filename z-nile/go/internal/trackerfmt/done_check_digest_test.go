package trackerfmt

import (
	"bytes"
	"strings"
	"testing"
)

func TestOverridesEffectiveAndHasPathToken(t *testing.T) {
	t.Parallel()
	makeDoc := func(ov string) string {
		return "## Problem\n- x\n\n## Regression guard\n" + ov + "\n\n## Test plan\n- y\n"
	}

	t.Run("bare and backticked tokens match while prose and prefixes do not", func(t *testing.T) {
		t.Parallel()
		ov := OverridesOf(makeDoc(
			"Prose mentions `.trackers/z-nile/issues/done/f0001/check.sh` outside.\n" +
				"Overrides: z-nile/tests/acceptance/f0630/godview.test.mjs (c0778), .trackers/z-nile/issues/done/f0630/check.sh (c0778)\n" +
				"- `.trackers/z-nile/issues/done/f0731/check.sh` (c0778)\n" +
				"- `.trackers/z-nile/issues/done/f0706/check.sh.bak` (c0778)",
		))
		if !ov.OK || ov.IsNone {
			t.Fatalf("expected valid non-none overrides, got %+v", ov)
		}
		if !ov.HasPathToken(".trackers/z-nile/issues/done/f0630/check.sh") {
			t.Fatalf("expected bare token match in Value")
		}
		if !ov.HasPathToken(".trackers/z-nile/issues/done/f0731/check.sh") {
			t.Fatalf("expected backticked token match in SubLines")
		}
		if ov.HasPathToken(".trackers/z-nile/issues/done/f0001/check.sh") {
			t.Fatalf("expected prose outside Overrides: not to match")
		}
		if ov.HasPathToken(".trackers/z-nile/issues/done/f0706/check.sh") {
			t.Fatalf("expected prefix collision check.sh.bak not to match")
		}
		if ov.HasPathToken("") {
			t.Fatalf("expected empty target not to match")
		}
	})

	t.Run("none, template, and missing section return false", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			name string
			doc  string
		}{
			{"none", makeDoc("Overrides: none")},
			{"template", makeDoc("Overrides: <promoted specs>")},
			{"missing", "## Problem\n- x\n"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				ov := OverridesOf(tc.doc)
				if ov.HasPathToken(".trackers/z-nile/issues/done/f0630/check.sh") {
					t.Fatalf("expected false for %s", tc.name)
				}
			})
		}
	})
}

func TestMaskedSHA256AndDiffDoneCheckDigests(t *testing.T) {
	t.Parallel()

	t.Run("masks tracker ids across concatenated bytes", func(t *testing.T) {
		t.Parallel()
		got := MaskedSHA256([][]byte{[]byte("f0630 c0778 "), []byte("d0123 R0496")})
		want := MaskedSHA256([][]byte{[]byte("ID ID ID ID")})
		if got != want || len(got) != 64 {
			t.Fatalf("expected masked digest %s, got %s", want, got)
		}
	})

	t.Run("accepts single or multiple digest-only edits", func(t *testing.T) {
		t.Parallel()
		oldA := strings.Repeat("1", 64)
		newA := strings.Repeat("2", 64)
		oldB := strings.Repeat("3", 64)
		newB := strings.Repeat("4", 64)
		base := "A=" + oldA + "\nB=" + oldB + "\n"
		tip := "A=" + newA + "\nB=" + newB + "\n"
		edits, why := DiffDoneCheckDigests(base, tip)
		if why != "" || len(edits) != 2 {
			t.Fatalf("expected 2 edits, got edits=%+v why=%q", edits, why)
		}
		if edits[0].Var != "A" || edits[0].OldHex != oldA || edits[0].NewHex != newA {
			t.Fatalf("unexpected edit[0]: %+v", edits[0])
		}
		if edits[1].Var != "B" || edits[1].OldHex != oldB || edits[1].NewHex != newB {
			t.Fatalf("unexpected edit[1]: %+v", edits[1])
		}
	})

	t.Run("refuses invalid diffs", func(t *testing.T) {
		t.Parallel()
		oldHex := strings.Repeat("a", 64)
		newHex := strings.Repeat("b", 64)
		cases := []struct {
			name string
			base string
			tip  string
			want string
		}{
			{"unchanged", "G=" + oldHex + "\n", "G=" + oldHex + "\n", "no digest"},
			{"line count changed", "G=" + oldHex + "\n", "G=" + newHex + "\n# x\n", "line count"},
			{"trailing newline removed", "G=" + oldHex + "\n", "G=" + newHex, "line count"},
			{"crlf edit", "G=" + oldHex + "\n", "G=" + newHex + "\r\n", "non-digest"},
			{"trailing comment like c0633", "M1=" + oldHex + " # mask_test.go\n", "M1=" + newHex + " # mask_test.go\n", "non-digest"},
			{"renamed variable", "G=" + oldHex + "\n", "H=" + newHex + "\n", "renamed"},
			{"duplicate var in base", "G=" + oldHex + "\nG=" + newHex + "\n", "G=" + newHex + "\nG=" + newHex + "\n", "duplicate"},
			{"duplicate var in tip", "G=" + oldHex + "\nC=" + oldHex + "\n", "G=" + newHex + "\nG=" + newHex + "\n", "duplicate"},
			{"uppercase hex rejected", "G=" + oldHex + "\n", "G=" + strings.Repeat("B", 64) + "\n", "non-digest"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				_, why := DiffDoneCheckDigests(tc.base, tc.tip)
				if !strings.Contains(strings.ToLower(why), tc.want) {
					t.Fatalf("expected refusal containing %q, got %q", tc.want, why)
				}
			})
		}
	})
}

func TestResolveDigestTargetsAllFormats(t *testing.T) {
	t.Parallel()
	hexA := strings.Repeat("a", 64)
	hexB := strings.Repeat("b", 64)

	t.Run("pinned calling digest (f0630)", func(t *testing.T) {
		t.Parallel()
		script := strings.Join([]string{
			`#!/usr/bin/env bash`,
			`A="$HERE/acceptance"`,
			`[[ -d $A ]] || A="$PWD/tests/acceptance/f0630"`,
			`digest() { cat "$@" | sed -E "s|[fdcR][0-9]{4}|ID|g" | shasum -a 256 | cut -d" " -f1; }`,
			`pinned() { # <sha256> <file> <ACn>`,
			`  local want=$1 file=$2 ac=$3 got`,
			`  got=$(digest "$file" "$A/page-harness.mjs" "$A/facts.mjs")`,
			`  if [[ $got != "$want" ]]; then`,
			`    echo "digest mismatch" >&2`,
			`    return 1`,
			`  fi`,
			`  ZN_APP_DIR="$PWD/app" node --test --test-name-pattern "^$ac:" "$file"`,
			`}`,
			`G=` + hexA,
			`G_EXTRA=` + hexB,
			`check "AC1: gv" \`,
			`  pinned "$G" "$A/godview.test.mjs" AC1`,
			`check "AC2: extra" \`,
			`  pinned "$G_EXTRA" "$A/other.test.mjs" AC2`,
		}, "\n") + "\n"
		targets, why := ResolveDigestTargets(script, "f0630", "z-nile", "G")
		if why != "" {
			t.Fatalf("unexpected error: %s", why)
		}
		want := []string{
			"z-nile/tests/acceptance/f0630/godview.test.mjs",
			"z-nile/tests/acceptance/f0630/page-harness.mjs",
			"z-nile/tests/acceptance/f0630/facts.mjs",
		}
		if strings.Join(targets, "\n") != strings.Join(want, "\n") {
			t.Fatalf("got targets %v, want %v", targets, want)
		}
	})

	t.Run("inline pinned (f0578/f0579/f0580)", func(t *testing.T) {
		t.Parallel()
		script := strings.Join([]string{
			`#!/usr/bin/env bash`,
			`A="$HERE/acceptance"`,
			`[[ -d $A ]] || A="$PWD/tests/acceptance/f0578"`,
			`pinned() {`,
			`  local want=$1 file=$2 ac=$3 got`,
			`  got=$(cat "$file" "$A/page-harness.mjs" "$A/facts.mjs" | sed -E "s|[fdcR][0-9]{4}|ID|g" | shasum -a 256 | cut -d" " -f1)`,
			`  if [[ $got != "$want" ]]; then`,
			`    echo "digest mismatch" >&2`,
			`    return 1`,
			`  fi`,
			`  ZN_APP_DIR="$PWD/app" node --test --test-name-pattern "^$ac:" "$file"`,
			`}`,
			`S=` + hexA,
			`check "AC1: s" \`,
			`  pinned "$S" "$A/surfaces.test.mjs" AC1`,
			`check "AC2: s" \`,
			`  pinned "$S" "$A/surfaces.test.mjs" AC2`,
		}, "\n") + "\n"
		targets, why := ResolveDigestTargets(script, "f0578", "z-nile", "S")
		if why != "" {
			t.Fatalf("unexpected error: %s", why)
		}
		want := []string{
			"z-nile/tests/acceptance/f0578/surfaces.test.mjs",
			"z-nile/tests/acceptance/f0578/page-harness.mjs",
			"z-nile/tests/acceptance/f0578/facts.mjs",
		}
		if strings.Join(targets, "\n") != strings.Join(want, "\n") {
			t.Fatalf("got targets %v, want %v", targets, want)
		}
	})

	t.Run("gotest with && tidy (f0706) and prefix neighbor T10", func(t *testing.T) {
		t.Parallel()
		script := strings.Join([]string{
			`#!/usr/bin/env bash`,
			`A="$HERE/acceptance"`,
			`[[ -d $A ]] || A="$PWD/tests/acceptance/f0706"`,
			`digest() { cat "$@" | sed -E "s|[fdcR][0-9]{4}|ID|g" | shasum -a 256 | cut -d" " -f1; }`,
			`same() { # <sha256> <files...>`,
			`  local want=$1 got`,
			`  shift`,
			`  got=$(digest "$@")`,
			`  [[ $got == "$want" ]] && return 0`,
			`  return 1`,
			`}`,
			`gotest() { # <sha256> <test file> <package dir>`,
			`  same "$1" "$A/$2" || return 1`,
			`}`,
			`T1=` + hexA,
			`T10=` + hexB,
			`check "AC1: a" \`,
			`  gotest "$T1" watch_outcomes_test.go internal/cmd/watchcmd && tidy`,
			`check "AC2: b" \`,
			`  gotest "$T10" other_test.go internal/other '^TestOther$'`,
		}, "\n") + "\n"
		targets, why := ResolveDigestTargets(script, "f0706", "z-nile", "T1")
		if why != "" {
			t.Fatalf("unexpected error: %s", why)
		}
		want := []string{"z-nile/tests/acceptance/f0706/watch_outcomes_test.go"}
		if strings.Join(targets, "\n") != strings.Join(want, "\n") {
			t.Fatalf("got targets %v, want %v", targets, want)
		}
	})

	t.Run("same with || return 1 (f0588) and same-line check prefix", func(t *testing.T) {
		t.Parallel()
		script := strings.Join([]string{
			`#!/usr/bin/env bash`,
			`A="$HERE/acceptance"`,
			`[[ -d $A ]] || A="$PWD/tests/acceptance/f0588"`,
			`digest() { cat "$@" | sed -E "s|[fdcR][0-9]{4}|ID|g" | shasum -a 256 | cut -d" " -f1; }`,
			`same() {`,
			`  local want=$1 got`,
			`  shift`,
			`  got=$(digest "$@")`,
			`  [[ $got == "$want" ]] && return 0`,
			`  return 1`,
			`}`,
			`listed() {`,
			`  same "$L" "$A/list.test.mjs" "$A/page-harness.mjs" "$A/facts.mjs" || return 1`,
			`}`,
			`L=` + hexA,
			`check "AC1: list" same "$L" "$A/list.test.mjs" "$A/page-harness.mjs" "$A/facts.mjs"`,
		}, "\n") + "\n"
		targets, why := ResolveDigestTargets(script, "f0588", "z-nile", "L")
		if why != "" {
			t.Fatalf("unexpected error: %s", why)
		}
		want := []string{
			"z-nile/tests/acceptance/f0588/list.test.mjs",
			"z-nile/tests/acceptance/f0588/page-harness.mjs",
			"z-nile/tests/acceptance/f0588/facts.mjs",
		}
		if strings.Join(targets, "\n") != strings.Join(want, "\n") {
			t.Fatalf("got targets %v, want %v", targets, want)
		}
	})

	t.Run("handles length expansion in unrelated helper", func(t *testing.T) {
		t.Parallel()
		script := strings.Join([]string{
			`#!/usr/bin/env bash`,
			`A="$HERE/acceptance"`,
			`[[ -d $A ]] || A="$PWD/tests/acceptance/f0630"`,
			`tidy() {`,
			`  local p=(a b)`,
			`  (( ${#p[@]} == 2 )) || return 1`,
			`}`,
			`digest() { cat "$@" | sed -E "s|[fdcR][0-9]{4}|ID|g" | shasum -a 256 | cut -d" " -f1; }`,
			`same() {`,
			`  local want=$1 got`,
			`  shift`,
			`  got=$(digest "$@")`,
			`  [[ $got == "$want" ]] && return 0`,
			`  return 1`,
			`}`,
			`G=` + hexA,
			`check "AC1: a" same "$G" "$A/a.mjs"`,
		}, "\n") + "\n"
		targets, why := ResolveDigestTargets(script, "f0630", "z-nile", "G")
		if why != "" {
			t.Fatalf("expected ResolveDigestTargets to succeed with ${#p[@]}, got: %s", why)
		}
		if len(targets) != 1 || targets[0] != "z-nile/tests/acceptance/f0630/a.mjs" {
			t.Fatalf("unexpected targets: %v", targets)
		}
	})

	t.Run("handles quoted command substitution in unrelated helper", func(t *testing.T) {
		t.Parallel()
		script := strings.Join([]string{
			`#!/usr/bin/env bash`,
			`A="$HERE/acceptance"`,
			`[[ -d $A ]] || A="$PWD/tests/acceptance/f0630"`,
			`tidy() {`,
			`  local x="$(printf '%s' "a}b")"`,
			`  local y="\$(not-a-subst)"`,
			`  local z="$("$ZN_ROOT/zn" find f0578)/acceptance"`,
			`  [[ -n $x && -n $y && -n $z ]]`,
			`}`,
			`digest() { cat "$@" | sed -E "s|[fdcR][0-9]{4}|ID|g" | shasum -a 256 | cut -d" " -f1; }`,
			`same() {`,
			`  local want=$1 got`,
			`  shift`,
			`  got=$(digest "$@")`,
			`  [[ $got == "$want" ]] && return 0`,
			`  return 1`,
			`}`,
			`G=` + hexA,
			`check "AC1: a" same "$G" "$A/a.mjs"`,
		}, "\n") + "\n"
		targets, why := ResolveDigestTargets(script, "f0630", "z-nile", "G")
		if why != "" {
			t.Fatalf("expected ResolveDigestTargets to succeed with \"$(...)\", got: %s", why)
		}
		if len(targets) != 1 || targets[0] != "z-nile/tests/acceptance/f0630/a.mjs" {
			t.Fatalf("unexpected targets: %v", targets)
		}
	})

	t.Run("fails closed on unclosed cmd substitution or quote in helper", func(t *testing.T) {
		t.Parallel()
		cases := []struct {
			name   string
			helper string
		}{
			{"unclosed command substitution", "tidy() {\n  local x=\"$(echo hi\"\n}\n"},
			{"unclosed inner quote inside command substitution", "tidy() {\n  local x=\"$(printf '%s' \"unclosed)\"\n}\n"},
			{"unclosed brace", "tidy() {\n  {\n  echo hi\n}\n"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				script := strings.Join([]string{
					`A="$HERE/acceptance"`,
					`[[ -d $A ]] || A="$PWD/tests/acceptance/f0630"`,
					tc.helper,
					`digest() { cat "$@" | sed -E "s|[fdcR][0-9]{4}|ID|g" | shasum -a 256 | cut -d" " -f1; }`,
					`same() {`,
					`  local want=$1 got`,
					`  shift`,
					`  got=$(digest "$@")`,
					`  [[ $got == "$want" ]] && return 0`,
					`  return 1`,
					`}`,
					`G=` + hexA,
					`check "AC1: a" same "$G" "$A/a.mjs"`,
				}, "\n") + "\n"
				if _, why := ResolveDigestTargets(script, "f0630", "z-nile", "G"); !strings.Contains(strings.ToLower(why), "unclosed") {
					t.Fatalf("expected unclosed refusal for %s, got %q", tc.name, why)
				}
			})
		}
	})

	t.Run("fails closed on ambiguity, unmasked helper, bad suffix, unused var, and missing tip file", func(t *testing.T) {
		t.Parallel()
		validHeader := strings.Join([]string{
			`A="$HERE/acceptance"`,
			`[[ -d $A ]] || A="$PWD/tests/acceptance/f0630"`,
			`digest() { cat "$@" | sed -E "s|[fdcR][0-9]{4}|ID|g" | shasum -a 256 | cut -d" " -f1; }`,
			`same() {`,
			`  local want=$1 got`,
			`  shift`,
			`  got=$(digest "$@")`,
			`  [[ $got == "$want" ]] && return 0`,
			`  return 1`,
			`}`,
			`G=` + hexA,
		}, "\n") + "\n"

		cases := []struct {
			name   string
			script string
		}{
			{"unused var", validHeader},
			{"conflicting call sites", validHeader + "same \"$G\" \"$A/a.mjs\"\nsame \"$G\" \"$A/b.mjs\"\n"},
			{"trailing comment", validHeader + "same \"$G\" \"$A/a.mjs\" # bad\n"},
			{"arbitrary command suffix", validHeader + "same \"$G\" \"$A/a.mjs\"; true\n"},
			{"unmasked digest helper", strings.Replace(validHeader, `sed -E "s|[fdcR][0-9]{4}|ID|g" | `, "", 1) + "same \"$G\" \"$A/a.mjs\"\n"},
			{"duplicate helper", validHeader + "digest() { cat \"$@\"; }\nsame \"$G\" \"$A/a.mjs\"\n"},
			{"path traversal", validHeader + "same \"$G\" \"$A/../secret.mjs\"\n"},
			{"missing A fallback", strings.Replace(validHeader, `[[ -d $A ]] || A="$PWD/tests/acceptance/f0630"`, "", 1) + "same \"$G\" \"$A/a.mjs\"\n"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				if targets, why := ResolveDigestTargets(tc.script, "f0630", "z-nile", "G"); why == "" {
					t.Fatalf("expected refusal for %s, got targets=%v", tc.name, targets)
				}
			})
		}
	})
}

func TestValidateDoneCheckDigestMissingTipFile(t *testing.T) {
	t.Parallel()
	oldHex := strings.Repeat("1", 64)
	newBytes := []byte("// new\n")
	newHex := MaskedSHA256([][]byte{newBytes})
	makeScript := func(h string) string {
		return strings.Join([]string{
			`A="$HERE/acceptance"`,
			`[[ -d $A ]] || A="$PWD/tests/acceptance/f0630"`,
			`digest() { cat "$@" | sed -E "s|[fdcR][0-9]{4}|ID|g" | shasum -a 256 | cut -d" " -f1; }`,
			`same() {`,
			`  local want=$1 got`,
			`  shift`,
			`  got=$(digest "$@")`,
			`  [[ $got == "$want" ]] && return 0`,
			`  return 1`,
			`}`,
			`G=` + h,
			`check "AC1: a" same "$G" "$A/a.mjs"`,
		}, "\n") + "\n"
	}
	ov := OverridesOf("## Regression guard\nOverrides: `z-nile/tests/acceptance/f0630/a.mjs`, `.trackers/z-nile/issues/done/f0630/check.sh`\n")
	why := ValidateDoneCheckDigest(DoneCheckDigestInput{
		IssueID:       "f0630",
		Path:          ".trackers/z-nile/issues/done/f0630/check.sh",
		Home:          "z-nile",
		BaseText:      makeScript(oldHex),
		TipText:       makeScript(newHex),
		HasBase:       true,
		HasTip:        true,
		ChangedFiles:  map[string]bool{"z-nile/tests/acceptance/f0630/a.mjs": true},
		TipFileBytes:  map[string][]byte{"z-nile/tests/acceptance/f0630/a.mjs": bytes.Clone(newBytes)},
		TipFileExists: map[string]bool{"z-nile/tests/acceptance/f0630/a.mjs": false},
	}, []Overrides{ov})
	if why == "" || !strings.Contains(strings.ToLower(why), "exist") {
		t.Fatalf("expected missing tip file refusal, got %q", why)
	}
}

func TestCheckAcceptanceAdaptationsDoneCheckStatuses(t *testing.T) {
	t.Parallel()
	const path = ".trackers/z-nile/issues/done/f0630/check.sh"
	baseOv := OverridesOf("## Regression guard\nOverrides: `z-nile/tests/acceptance/f0630/a.mjs`, `" + path + "`\n")
	cases := []struct {
		name string
		ch   AcceptanceChange
		want string
	}{
		{
			name: "Status T symlink swap reports non-regular mode",
			ch:   AcceptanceChange{IssueID: "f0630", RelPath: "check.sh", Path: path, InDone: true, Status: "T", OldMode: "100755", NewMode: "120000"},
			want: "non-regular file mode",
		},
		{
			name: "Status A with OldMode 000000 reports adding refused",
			ch:   AcceptanceChange{IssueID: "f0630", RelPath: "check.sh", Path: path, InDone: true, Status: "A", OldMode: "000000", NewMode: "100755"},
			want: "adding",
		},
		{
			name: "Status D with NewMode 000000 reports deleting refused",
			ch:   AcceptanceChange{IssueID: "f0630", RelPath: "check.sh", Path: path, InDone: true, Status: "D", OldMode: "100755", NewMode: "000000"},
			want: "deleting",
		},
		{
			name: "Status M with 120000 mode reports non-regular mode",
			ch:   AcceptanceChange{IssueID: "f0630", RelPath: "check.sh", Path: path, InDone: true, Status: "M", OldMode: "120000", NewMode: "120000"},
			want: "non-regular file mode",
		},
		{
			name: "done check.sh belonging to landing target refused",
			ch:   AcceptanceChange{IssueID: "c0778", RelPath: "check.sh", Path: ".trackers/z-nile/issues/done/c0778/check.sh", InDone: true, Status: "M", OldMode: "100755", NewMode: "100755"},
			want: "landing target",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			res := CheckAcceptanceAdaptations(AcceptanceGateInput{
				Changes:         []AcceptanceChange{tc.ch},
				AllMemberIDs:    []string{"c0778"},
				TargetIDs:       []string{"c0778"},
				BaseOverrides:   map[string]Overrides{"c0778": baseOv},
				TipOverrides:    map[string]Overrides{"c0778": baseOv},
				BaseTargetTypes: map[string]string{"c0778": "chore"},
				TipTargetTypes:  map[string]string{"c0778": "chore"},
			})
			joined := strings.ToLower(strings.Join(res.Problems, "\n"))
			if len(res.Problems) == 0 || !strings.Contains(joined, tc.want) {
				t.Fatalf("expected refusal containing %q, got %v", tc.want, res.Problems)
			}
		})
	}
}
