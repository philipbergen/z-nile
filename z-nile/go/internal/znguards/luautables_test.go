package znguards_test

import (
	"strings"
	"testing"

	"znile/internal/znguards"
)

func TestParseRenamedMap(t *testing.T) {
	t.Parallel()
	m, err := znguards.ParseRenamedMap("compaction.txt", "# comment\nc0010 c0100\nf0001 f0002\n")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if m["c0010"] != "c0100" || m["f0001"] != "f0002" {
		t.Fatalf("unexpected map: %v", m)
	}
	for _, bad := range []string{
		"bad line",
		"c0010 f0010",
		"c0010 c0020\nc0010 c0030",
		"c0010 c0030\nc0020 c0030",
	} {
		if _, err := znguards.ParseRenamedMap("compaction.txt", bad); err == nil {
			t.Errorf("expected error for malformed compaction map %q", bad)
		}
	}
}

func TestParseFenceRulesAndFailClosed(t *testing.T) {
	t.Parallel()
	src := `--!strict
local renamed = require("./renamed")
local fencerules = {}
local NAMES: { string } = { "GIT_DIR", "TOKEN_X" }
fencerules.NAMES = NAMES
local ALLOWED: { [string]: { [string]: string } } = {
	["scripts/a.sh"] = { GIT_DIR = "reason a" },
}
local C0127 = renamed.id("c0127")
local EXEMPT: { [string]: boolean } = {
	["z-nile/lib/fence.sh"] = true,
}
for _, dir in { "z-nile/tests/acceptance/" .. C0127 } do
	ALLOWED[` + "`{dir}/reuse.spec.luau`" + `] = { TOKEN_X = "loop reason" }
end
fencerules.ALLOWED = ALLOWED
return fencerules
`
	rules, err := znguards.ParseFenceRules("fencerules.luau", src, map[string]string{"c0127": "c0999"})
	if err != nil {
		t.Fatalf("ParseFenceRules failed: %v", err)
	}
	if len(rules.Names) != 2 || rules.Names[0] != "GIT_DIR" {
		t.Fatalf("unexpected Names: %v", rules.Names)
	}
	if got := rules.Allowed["z-nile/tests/acceptance/c0999/reuse.spec.luau"]["TOKEN_X"]; got != "loop reason" {
		t.Fatalf("expected renamed loop key, got %q (allowed=%v)", got, rules.Allowed)
	}
	if !rules.Exempt["z-nile/lib/fence.sh"] {
		t.Fatalf("expected exempt z-nile/lib/fence.sh")
	}

	// Malformed inputs must fail closed with file name and line number.
	badCases := map[string]string{
		"unclosed string":  `local f = {} f.NAMES = { "abc } f.ALLOWED = {}`,
		"unclosed bracket": `local f = {} f.NAMES = { [[abc } f.ALLOWED = {}`,
		"duplicate key":    `local f = {} f.NAMES = {} f.ALLOWED = { ["a"] = {}, ["a"] = {} }`,
		"unknown expr":     `local f = {} f.NAMES = { unknownVar } f.ALLOWED = {}`,
		"missing NAMES":    `local f = {} f.ALLOWED = {}`,
		"unexpected top":   `local f = {} bogus_stmt f.NAMES = {} f.ALLOWED = {}`,
	}
	for name, bad := range badCases {
		if _, err := znguards.ParseFenceRules("bad.luau", bad, nil); err == nil {
			t.Errorf("%s: expected fail-closed error, got nil", name)
		} else if !strings.Contains(err.Error(), "bad.luau") {
			t.Errorf("%s: error %q does not name file", name, err.Error())
		}
	}
}

func TestParseFenceRulesCloneFilterLoop(t *testing.T) {
	t.Parallel()
	src := `--!strict
local fencerules = {}
local NAMES = { "GIT_DIR" }
fencerules.NAMES = NAMES
local ALLOWED = {
	["keep.sh"] = { GIT_DIR = "ok" },
	["drop.sh"] = { GIT_DIR = "ok" },
}
fencerules.ALLOWED = ALLOWED
for k in table.clone(ALLOWED) do
	if k ~= 'keep.sh' then
		ALLOWED[k] = nil
	end
end
return fencerules
`
	rules, err := znguards.ParseFenceRules("fencerules.luau", src, nil)
	if err != nil {
		t.Fatalf("ParseFenceRules clone filter failed: %v", err)
	}
	if _, ok := rules.Allowed["keep.sh"]; !ok {
		t.Errorf("expected keep.sh to remain")
	}
	if _, ok := rules.Allowed["drop.sh"]; ok {
		t.Errorf("expected drop.sh to be removed")
	}
}

func TestParseCachePathsRulesLongBracket(t *testing.T) {
	t.Parallel()
	src := `--!strict
local cachepaths = {}
local RENAMED = "renamed safely"
local ALLOWED = {
	["z-nile/go/foo.go"] = {
		[ [=[stage := ".cache/plumbing/<id>"]=] ] = ` + "`desc {RENAMED}`" + `,
	},
}
cachepaths.ALLOWED = ALLOWED
cachepaths.EXTERNAL_DIRS = {
	sim = { file = "pickman/tests/lib/sim.luau", why = "replay" },
}
cachepaths.TOP_FILES = { ["tracker-focus"] = true }
return cachepaths
`
	rules, err := znguards.ParseCachePathsRules("cachepaths.luau", src)
	if err != nil {
		t.Fatalf("ParseCachePathsRules failed: %v", err)
	}
	why := rules.Allowed["z-nile/go/foo.go"][`stage := ".cache/plumbing/<id>"`]
	if why != "desc renamed safely" {
		t.Fatalf("unexpected reason: %q", why)
	}
	if !rules.SharedByDesign["sim"] || !rules.SharedByDesign["plumbing"] {
		t.Fatalf("expected sim and plumbing in SharedByDesign: %v", rules.SharedByDesign)
	}
	if rules.SharedByDesign["tracker-focus"] {
		t.Fatalf("did not expect tracker-focus in SharedByDesign")
	}
}

func TestParseLoopsAndScannersRules(t *testing.T) {
	t.Parallel()
	loopsSrc := `--!strict
local loops = {}
loops.ALLOWED = {
	["z-nile/tests/lib/x.luau"] = {
		{ loop = "while true do", why = "returns on nil input", sweep = false },
		{ loop = "while i < n do", why = "advances in helper", sweep = "x.scan" },
	},
} :: { [string]: { any } }
return loops
`
	lr, err := znguards.ParseLoopsRules("loops.luau", loopsSrc)
	if err != nil {
		t.Fatalf("ParseLoopsRules failed: %v", err)
	}
	if len(lr.Allowed["z-nile/tests/lib/x.luau"]) != 2 {
		t.Fatalf("expected 2 entries, got %v", lr.Allowed)
	}
	scannersSrc := `--!strict
local scanners = {}
scanners.CASES = {
	{
		name = "x.scan",
		module = "@tests/lib/x",
		call = "m.scan(text)",
		witness = { text = "a", result = "1" },
	},
} :: { any }
local ALIASES = { ["@tests/"] = "z-nile/tests/" }
return scanners
`
	sr, err := znguards.ParseScannersRules("scanners.luau", scannersSrc)
	if err != nil {
		t.Fatalf("ParseScannersRules failed: %v", err)
	}
	if sr["x.scan"] != "z-nile/tests/lib/x.luau" {
		t.Fatalf("unexpected scanner map: %v", sr)
	}
}

func TestParseFenceRulesUnrecognizedForLoopFailsClosed(t *testing.T) {
	t.Parallel()
	src := `--!strict
local fencerules = {}
local NAMES = { "GIT_DIR" }
local ALLOWED = {}
local DIRS = { "z-nile/tests/acceptance/c0123" }
for _, dir in DIRS do
	ALLOWED[dir .. "/x.spec.luau"] = { GIT_DIR = "ok" }
end
fencerules.NAMES = NAMES
fencerules.ALLOWED = ALLOWED
return fencerules
`
	if _, err := znguards.ParseFenceRules("loopbad.luau", src, nil); err == nil {
		t.Fatalf("expected fail-closed error for unrecognized for loop touching ALLOWED")
	} else if !strings.Contains(err.Error(), "loopbad.luau") || !strings.Contains(err.Error(), "ALLOWED") {
		t.Fatalf("expected error naming file and ALLOWED, got: %v", err)
	}
}
