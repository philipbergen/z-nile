--!strict
-- The repository fence's rules (tests/tooling/repo-fence.spec.luau, zz-test "Specs never touch the real repository"):
-- the banned names, the reviewed allow list, the exempt files and the two scanners. One reader, evaluated, never
-- parsed: the fence spec requires it, and so does `lune run z-nile/proof-cache -- validate-done`, the static check
-- `./zn done` runs when a proof receipt lets it skip the gate (c0613, R0310 final-review-001 F3, F5). A change
-- to a rule here is reviewed as a change to the fence (zz-review skill, Repository safety).
-- Self-contained with renamed.luau: c0640's fence spec copies tests/lib without scripts/.
local renamed = require("./renamed")

local fencerules = {}

-- What turns a guard off or sends git to another repository; also what overrides the guard's own config.
local NAMES: { string } = {
	"GIT_CEILING_DIRECTORIES",
	"PICKMAN_TEST_FENCE",
	"PICKMAN_FENCE_",
	"GIT_DIR",
	"GIT_WORK_TREE",
	"GIT_INDEX_FILE",
	"GIT_COMMON_DIR",
	"GIT_OBJECT_DIRECTORY",
	"GIT_ALTERNATE_OBJECT_DIRECTORIES",
	"GIT_CONFIG_",
	"hooksPath",
	"--no-verify",
	"env -i",
	"sandbox-exec",
	"GH_CONFIG_DIR",
	"osascript",
	"launchctl",
	-- settings a command line (`-c`) or an environment could use to undo the fence's no-network and no-credential
	-- config where there is no jail (Linux, review 001 F1)
	"protocol.allow",
	"protocol.http",
	"protocol.ssh",
	"protocol.git",
	"credential.",
	"extraheader",
	"GIT_SSH_COMMAND",
	"GIT_ASKPASS",
	"SSH_ASKPASS",
	-- git's own protocol allowlist overrides protocol.allow, and a proxy would reach the network through the
	-- jail's open loopback (review 002 F2, F5)
	"GIT_ALLOW_PROTOCOL",
	"_proxy",
	"http.proxy",
	"gitproxy",
}
fencerules.NAMES = NAMES

-- The banned names `text` contains, except those `allowed` lists (case-insensitive: git config keys are).
function fencerules.bannedIn(text: string, allowed: { [string]: string }): { string }
	local lower = string.lower(text)
	local out: { string } = {}
	for _, name in NAMES do
		if not allowed[name] and string.find(lower, string.lower(name), 1, true) then
			table.insert(out, name)
		end
	end
	return out
end

-- Every commit identity `text` sets, in any case (config keys and many environments are case-insensitive):
-- `user.email` (config or `-c`), the author, committer or EMAIL variables, and `--author`.
function fencerules.identitiesIn(text: string): { string }
	local out: { string } = {}
	local lower = string.lower(text)
	for _, pattern in { "email[^@\n]-([%w%.%-_]+@[%w%.%-]+)", "%-%-author[^@\n]-([%w%.%-_]+@[%w%.%-]+)" } do
		for email in string.gmatch(lower, pattern) do
			table.insert(out, email)
		end
	end
	return out
end
-- The guards themselves and their own specs, which must name them, wherever they are in their lifecycle.
-- Names a file may use for a stated reason, each reviewed (zz-review skill, Repository safety). Nothing else in
-- the file may name them.
local ALLOWED: { [string]: { [string]: string } } = {
	-- c0660: the fixture helper names these to refuse them, and its spec proves it
	["z-nile/tests/lib/fixture.luau"] = {
		GIT_CONFIG_ = "refused (config in env)",
		GIT_DIR = "refused",
		GIT_WORK_TREE = "refused",
		GIT_INDEX_FILE = "refused",
		GIT_COMMON_DIR = "refused",
		GIT_OBJECT_DIRECTORY = "refused",
	},
	["z-nile/tests/acceptance/c0060/fixture.spec.luau"] = {
		GIT_DIR = "proves the helper refuses it",
		GIT_WORK_TREE = "proves the helper refuses it",
	},
	-- review 005 F2: clears the marker so a copied runner acts as a top-level run
	["z-nile/tests/tooling/fence-leftovers.spec.luau"] = {
		PICKMAN_TEST_FENCE = "runs a copied runner as a top-level run",
	},
	-- R0047 review 001 F1, F2: clears the marker so a copied runner acts as a top-level run
	["z-nile/tests/tooling/lock-start-ids.spec.luau"] = {
		PICKMAN_TEST_FENCE = "runs a copied runner as a top-level run",
	},
	-- review 004 F1: its runner case clears the marker so a copied runner acts as a top-level run
	["z-nile/tests/tooling/fence-cache-entry.spec.luau"] = {
		PICKMAN_TEST_FENCE = "runs a copied runner as a top-level run",
	},
	-- c0191: the reaper lists the jail's launcher as a tool process that owns the processes below it
	["z-nile/engine/reap.luau"] = {
		["sandbox-exec"] = "a name in the list of tool processes the reaper treats as ownerless; it never runs it",
	},
	-- R0079 review 001 F3: the hook refuses `launchctl submit` as a detacher; it only reads the word
	["z-nile/engine/boundcmd.luau"] = {
		launchctl = "a name the hook refuses in its submit, bootstrap and load forms; it never runs it",
	},
	["z-nile/tests/tooling/bounded-review.spec.luau"] = {
		launchctl = "a command line the hook's case feeds to the scanner as text; never run",
	},
	-- c0191: the proof script (run by check.sh before done only) clears the marker so a copied runner acts as a top-level run
	["z-nile/tests/acceptance/c0191/proof-limits.luau"] = {
		PICKMAN_TEST_FENCE = "runs a copied runner as a top-level run",
	},
	-- c0191: clears the marker so a copied runner acts as a top-level run
	["z-nile/tests/acceptance/c0191/runner-cpu.spec.luau"] = {
		PICKMAN_TEST_FENCE = "runs a copied runner as a top-level run",
	},
	-- c0650: its spec proves the scan refuses these names
	["z-nile/tests/acceptance/c0059/adapt.spec.luau"] = {
		GIT_CEILING_DIRECTORIES = "asserts c0510 names none",
		GIT_CONFIG_ = "planted to prove the scan flags it",
		PICKMAN_TEST_FENCE = "runs the copied gate as a top-level run",
	},
	-- c0510 (R0200): its fixture hooks unset what git exports to a hook, so that their own git calls reach the right
	-- repository
	["z-nile/tests/acceptance/c0053/commands-new.spec.luau"] = {
		GIT_DIR = "fixture hook",
		GIT_INDEX_FILE = "fixture hook",
		GIT_WORK_TREE = "fixture hook",
	},
	-- f0420: the light path's table of protected files names the credential module's path; neither file calls it or sets a git setting
	["z-nile/engine/light.luau"] = {
		["credential."] = "names z-nile/engine/credential.luau in light.PROTECTED, a list of paths; it requires and calls nothing",
	},
	["z-nile/tests/tooling/light-path.spec.luau"] = {
		["credential."] = "names the same path to check light.PROTECTED; it calls nothing",
	},
	-- c0117: the agent's credential replaces the user's in a dispatched step's environment (appended git config, an
	-- empty gh configuration, a credential helper that answers with the agent's token)
	["z-nile/engine/credential.luau"] = {
		GIT_CONFIG_ = "appends the agent's credential helper after the guards' own entries",
		GH_CONFIG_DIR = "an empty gh configuration folder of the step's own",
		["credential."] = "resets git's credential helpers to the agent's token only",
	},
	-- d0298: the spec that proves a spec run carries none of a dispatched step's environment reads the gh configuration
	-- folder a spec run gets, and lists the step's variables from the agent's credential module; it sets neither
	["z-nile/tests/acceptance/d0298/stepenv.spec.luau"] = {
		GH_CONFIG_DIR = "reads a spec run's gh configuration folder to prove it is fence.sh's empty one",
		["credential."] = "calls and reads credential.agentEnv to list a dispatched step's variables",
	},
	-- c0117: the fake CLIs log the step's gh configuration folder, to prove the agent's credential replaced the user's
	["z-nile/tests/lib/fakecli.luau"] = {
		GH_CONFIG_DIR = "logged by a fake CLI to prove the step's own, empty gh configuration",
	},
	-- c0117: its refusal case sets the spec-run marker explicitly (review 001 F15), never to switch a guard
	["z-nile/tests/acceptance/c0117/dispatch-cli.spec.luau"] = {
		PICKMAN_FENCE_ = "sets the spec-run marker the dispatcher's check reads",
	},
	-- c0077: the reviewed list of .cache lines quotes fence.sh lines that name these
	["z-nile/tests/lib/cachepaths.luau"] = {
		GIT_CEILING_DIRECTORIES = "quotes a fence.sh line in the reviewed .cache list",
		GH_CONFIG_DIR = "quotes a fence.sh line in the reviewed .cache list",
		PICKMAN_TEST_FENCE = "quotes a fence.sh line in the reviewed .cache list (the jail waiver, c0114)",
		PICKMAN_FENCE_ = "quotes pickman_fence_all's sentinel line in the reviewed .cache list (c0120 code review 005 F2)",
	},
	["z-nile/tests/acceptance/c0053/publish.spec.luau"] = {
		GIT_DIR = "fixture hook",
		GIT_INDEX_FILE = "fixture hook",
		GIT_WORK_TREE = "fixture hook",
	},
	-- c0074: doneGate reads PICKMAN_FENCE_SPECS to skip done's gate inside a spec run, never to switch a guard; its
	-- spec names it only as a table key passed to that pure function, never in a process's environment
	["z-nile/engine/gate.luau"] = {
		PICKMAN_FENCE_ = "doneGate reads PICKMAN_FENCE_SPECS to skip done's gate inside a spec run, never to switch a guard (c0074)",
	},
	-- c0120: its fixture check.sh files print the git guards they see, and one fence call in a fixture gets an empty
	-- hook folder and no jail marker, to prove a refused home fence leaves the inherited guards whole; its fixture
	-- check.sh runs get the jail's three markers set explicitly, so they test the same path on every host
	["z-nile/tests/acceptance/c0120/homes.spec.luau"] = {
		GIT_CEILING_DIRECTORIES = "a fixture check.sh prints the ceiling it sees",
		GIT_CONFIG_ = "a fixture check.sh and a fence call compare the guard config they see",
		PICKMAN_FENCE_ = "points PICKMAN_FENCE_HOOKS at an empty folder for one fence call in a fixture, and sets PICKMAN_FENCE_SPECS for a fixture check.sh",
		PICKMAN_TEST_FENCE = "a fixture check.sh gets the jail's markers set explicitly, naming the fixture (review 003 F1)",
		GIT_DIR = "a fixture shell inherits GIT_DIR (relative, or another fixture repository) to prove the fence strips it before it reads the repository it protects (code review 001 F1)",
		["sandbox-exec"] = "a fixture check.sh gets the jail's markers set explicitly, with chmod 555 standing in for the jail",
	},
	-- c0120: a nested top-level run from a fixture's home clears the inherited fence marker and asserts the ceiling it
	-- gets (design review 005 F2, code review 004 F3)
	["z-nile/tests/acceptance/c0120/runner-home.spec.luau"] = {
		GIT_CEILING_DIRECTORIES = "a probe in a fixture run asserts the ceiling names every home's and the checkout's .cache",
		PICKMAN_TEST_FENCE = "a nested fixture run is started as a top-level run (the marker cleared)",
	},
	-- c0120 code review 002: fixture shells inherit a ceiling at a fixture checkout's root and a GIT_COMMON_DIR at
	-- another fixture repository, to prove the guards read what they protect in a clean environment; a nested run
	-- from the fixture's pickman/ is a top-level run with that ceiling; the shells print what the fence recorded
	-- c0120 code review 005 F2: fixture check.sh runs get the jail's three markers set explicitly, both ways
	["z-nile/tests/tooling/fence-every-home.spec.luau"] = {
		PICKMAN_TEST_FENCE = "a fixture check.sh gets the jail's markers set explicitly, naming this run's home",
		PICKMAN_FENCE_ = "sets PICKMAN_FENCE_SPECS for a fixture check.sh, as the runner does",
		["sandbox-exec"] = "a fixture check.sh runs with the jail's marker set to sandbox-exec, then to none",
	},
	["z-nile/tests/tooling/fence-inherited-env.spec.luau"] = {
		GIT_CEILING_DIRECTORIES = "a fixture shell and a nested fixture run inherit a ceiling at the fixture checkout's root",
		GIT_COMMON_DIR = "a fixture shell inherits GIT_COMMON_DIR at another fixture repository",
		GIT_DIR = "a fixture shell sets GIT_DIR to the fixture checkout's repository, to prove pickman_guarded answers for the caller's own git too (code review 003 F1)",
		PICKMAN_FENCE_ = "prints PICKMAN_FENCE_REAL_GIT, what the fence recorded, in a fixture shell",
		PICKMAN_TEST_FENCE = "runs the fixture's runner as a top-level run",
		GIT_CONFIG_ = "reads GIT_CONFIG_COUNT after a refused fence in a fixture shell",
	},
	-- c0120 (design review 005 F2): the gate gives the root's .cache, no project's home, the fence's refusals and sentinel
	["z-nile/lib/ac.sh"] = {
		PICKMAN_FENCE_ = "calls pickman_fence_all for the root's and every home's .cache, never switching a guard (code review 005 F2)",
	},
	["z-nile/check.sh"] = {
		PICKMAN_FENCE_ = "calls pickman_fence_all for the root's and every home's .cache, never switching a guard",
	},
	["z-nile/tests/acceptance/c0074/done-gate.spec.luau"] = {
		PICKMAN_FENCE_ = "names PICKMAN_FENCE_SPECS only as a table key passed to the pure doneGate, never in a process's environment (c0074)",
	},
	-- c0076, c0078: the jail's own specs read the run's lock (through the marker, to find the top process outside the
	-- jail) and test whether they run jailed (PICKMAN_TEST_JAIL == "sandbox-exec"); neither sets either
	["z-nile/tests/acceptance/c0076/sweeper.spec.luau"] = {
		PICKMAN_TEST_FENCE = "reads the run's lock to find the top process, outside the jail",
		["sandbox-exec"] = "tests whether it runs jailed",
	},
	["z-nile/tests/tooling/sweeper-interlock.spec.luau"] = {
		PICKMAN_TEST_FENCE = "reads the run's lock to find the top process, outside the jail",
		["sandbox-exec"] = "tests whether it runs jailed, and clears that for one sweeper",
	},
	-- c0114: its nested gate run clears the marker so the copied runner acts as a top-level run
	["z-nile/tests/acceptance/c0114/gate-cover.spec.luau"] = {
		PICKMAN_TEST_FENCE = "runs the copied gate as a top-level run",
	},
	-- c0184: its fence-scan case runs a copied runner with the marker cleared, so the copy acts as a top-level run
	["z-nile/tests/acceptance/c0184/generic.spec.luau"] = {
		PICKMAN_TEST_FENCE = "runs the copied runner as a top-level run",
	},
	-- c0114: one fence call in a fixture gets the hook folder cleared and the jail marker unset or set, to prove the
	-- fence refuses a checkout with no hooks outside the jail; this run's own environment is never changed
	["z-nile/tests/acceptance/c0114/guards.spec.luau"] = {
		PICKMAN_TEST_FENCE = "runs the copied runner as a top-level run",
		PICKMAN_FENCE_ = "clears PICKMAN_FENCE_HOOKS for one fence call in a fixture",
		["sandbox-exec"] = "sets the jail marker for one fence call in a fixture",
	},
	["z-nile/tests/acceptance/c0078/jail-signals.spec.luau"] = {
		PICKMAN_TEST_FENCE = "reads the run's lock to find the top process, outside the jail",
		["sandbox-exec"] = "tests whether it runs jailed",
	},
}
-- c0640, by the id it has now (c0870: the user's compaction renumbers it); no literal path, so compaction's path
-- rewrite never maps it a second time
local C0640 = renamed.id("c0640")
local C0127 = renamed.id("c0127") -- its reuse.spec clears the marker so a copied runner acts as a top-level run
local EXEMPT: { [string]: boolean } = {
	["z-nile/tests/lib/fence.luau"] = true,
	["z-nile/lib/fence.sh"] = true,
	["z-nile/tests/tooling/repo-fence.spec.luau"] = true,
	["z-nile/tests/lib/fencerules.luau"] = true,
}
for _, dir in
	{
		-- c0120: done promoted them to z-nile's home; every key names a file (code review 004 F2)
		"z-nile/tests/acceptance/" .. C0127,
	}
do
	ALLOWED[`{dir}/reuse.spec.luau`] = { PICKMAN_TEST_FENCE = "runs a copied runner as a top-level run" }
end
-- c0131's specs run the ref guard hook directly in a .cache fixture: they set PICKMAN_FENCE_REAL_GIT to the
-- fixture's own git directory and PICKMAN_FENCE_SPECS for that one hook process, never for git or a run
local C0131 = renamed.id("c0131")
for _, dir in
	{
		-- c0120: done promoted them to z-nile's home; every key names a file (code review 004 F2)
		"z-nile/tests/acceptance/" .. C0131,
	}
do
	for _, name in { "accept.spec.luau", "refuse.spec.luau" } do
		ALLOWED[`{dir}/{name}`] = {
			PICKMAN_FENCE_ = "drives the ref guard hook in a .cache fixture, naming only that fixture as protected",
		}
	end
end
-- c0122's specs fence a fixture checkout under .cache the way ac.sh and the runner do (one bash process, with
-- PICKMAN_FENCE_SPECS unset, empty or 1 for that process only) and run real git in it, never in the run's own environment
local C0122 = renamed.id("c0122")
for _, name in { "fetch.spec.luau", "refuse.spec.luau" } do
	ALLOWED[`z-nile/tests/acceptance/{C0122}/{name}`] = {
		PICKMAN_FENCE_ = "fences a .cache fixture in one bash process and sets or clears PICKMAN_FENCE_SPECS for that process only (c0122)",
	}
end
-- R0068 review-001 F1: the ref guard's --affected selector fences a .cache fixture the same way, in one bash process
ALLOWED["z-nile/tests/tooling/ref-guard-fetch.spec.luau"] = {
	PICKMAN_FENCE_ = "fences a .cache fixture in one bash process and sets or clears PICKMAN_FENCE_SPECS for that process only (R0068 review-001 F1)",
}
-- c0172: merge.spec quotes the fence variable as a needle in the Merging skill text. It never sets it.
local C0172 = renamed.id("c0172")
for _, dir in { "z-nile/tests/acceptance/" .. C0172 } do
	ALLOWED[`{dir}/merge.spec.luau`] = {
		PICKMAN_FENCE_ = "quotes the fence variable as a needle in the Merging skill text, and never sets it (c0172)",
	}
end
-- f0490: its AC4 top-level runner case clears the marker so the copied runner acts as a top-level run
local F0490 = renamed.id("f0490")
ALLOWED[`z-nile/tests/acceptance/{F0490}/root-project.spec.luau`] = {
	PICKMAN_TEST_FENCE = "runs the copied runner as a top-level run",
}
-- c0463: sequestration.spec quotes a check.sh write-redirection fixture line naming GIT_CEILING_DIRECTORIES as text input; it never sets or reads it.
ALLOWED["z-nile/tests/acceptance/" .. renamed.id("c0463") .. "/sequestration.spec.luau"] = {
	GIT_CEILING_DIRECTORIES = "quotes a check.sh write-redirection fixture line for sequestrationProblems, never setting or reading it (c0463)",
}
-- c0462: its fixture spec clears PICKMAN_TEST_FENCE so the copied runner acts as a top-level run
local C0462 = renamed.id("c0462")
ALLOWED[`z-nile/tests/acceptance/{C0462}/fixture.spec.luau`] = {
	PICKMAN_TEST_FENCE = "runs the copied runner as a top-level run",
}
-- f0526: agy's update_steps hook reads the markers to stand down in a check, never to switch a guard; its spec clears
-- them for that one hook process, to drive the path that reaches a fixture's fake znlive
ALLOWED["scripts/hooks/post-steps.sh"] = {
	PICKMAN_TEST_FENCE = "reads the marker to do nothing inside a check, never to switch a guard off (f0526)",
	PICKMAN_FENCE_ = "reads PICKMAN_FENCE_SPECS to do nothing inside a check, never to switch a guard off (f0526)",
}
ALLOWED["z-nile/tests/tooling/agy-progress.spec.luau"] = {
	PICKMAN_TEST_FENCE = "clears the marker for one hook or status process against a fixture, never for git or a run (f0526)",
	PICKMAN_FENCE_ = "clears PICKMAN_FENCE_SPECS for one hook or status process against a fixture, never for git or a run (f0526)",
}
ALLOWED["z-nile/tests/acceptance/f0526/skills-and-hooks.spec.luau"] = {
	PICKMAN_TEST_FENCE = "clears the marker for one hook or status process against a fixture, never for git or a run (f0526)",
	PICKMAN_FENCE_ = "clears PICKMAN_FENCE_SPECS for one hook or status process against a fixture, never for git or a run (f0526)",
}
-- d0605: its acceptance spec drives repo-fence.spec.luau in a throwaway .cache fixture child process
local D0605 = renamed.id("d0605")
ALLOWED[`z-nile/tests/acceptance/{D0605}/repo-fence-hooks.spec.luau`] = {
	GIT_CONFIG_ = "copies outer fence GIT_CONFIG_* (filtering core.hooksPath) for a .cache fixture child process only (d0605)",
	PICKMAN_FENCE_ = "appends the throwaway .cache fixture .git dir to PICKMAN_FENCE_REAL_GIT for that child process only (d0605)",
	hooksPath = "sets or tests core.hooksPath inside the throwaway .cache fixture checkout only (d0605)",
	["sandbox-exec"] = "sets PICKMAN_TEST_JAIL for the throwaway .cache fixture child process only (d0605)",
}
-- d0603: its acceptance spec passes PICKMAN_TEST_FENCE as a peeled arg in a .cache fixture to prove pickman_signal_jail refuses it
local D0603 = renamed.id("d0603")
ALLOWED[`z-nile/tests/acceptance/{D0603}/signal-jail.spec.luau`] = {
	PICKMAN_TEST_FENCE = "passes PICKMAN_TEST_FENCE as a peeled arg in a .cache fixture to prove pickman_signal_jail refuses it (d0603)",
}
-- c0610: its acceptance spec clears PICKMAN_TEST_FENCE so a copied runner acts as a top-level run
local C0610 = renamed.id("c0610")
ALLOWED[`z-nile/tests/acceptance/{C0610}/cleanup-and-scratch.spec.luau`] = {
	PICKMAN_TEST_FENCE = "runs a copied runner as a top-level run",
}
fencerules.ALLOWED = ALLOWED

-- The exempt files for a registry whose project roots are `roots`: the guards' own files, and c0640's fence specs and
-- check.sh wherever they are in their lifecycle (c0640 lives in z-nile's tracker root since c0114; every root and state
-- is listed so a move never unexempts it).
function fencerules.exemptSet(roots: { string }): { [string]: boolean }
	local out = table.clone(EXEMPT)
	local dirs = { "z-nile/tests/acceptance/" .. C0640 }
	for _, root in roots do
		for _, state in { "", "active/", "done/" } do
			table.insert(dirs, `{root}/issues/{state}{C0640}/acceptance`)
		end
	end
	for _, dir in dirs do
		out[`{dir}/fence.spec.luau`] = true
		out[`{dir}/lock.spec.luau`] = true
		out[(string.gsub(dir, "/acceptance$", "")) .. "/check.sh"] = true -- the fence's own checks
	end
	return out
end

-- The guard's own hooks (and their helper .repo.sh) name what they guard.
local EXEMPT_DIRS = { "z-nile/lib/git-hooks/" }

-- Whether `path` (root-relative) is exempt from the scan, given exemptSet's table.
function fencerules.exempt(path: string, set: { [string]: boolean }): boolean
	for _, dir in EXEMPT_DIRS do
		if string.sub(path, 1, #dir) == dir then
			return true
		end
	end
	return set[path] == true
end

-- The problems the fence finds in one file's text (root-relative `path`): each banned name the allow list does not
-- give it, and each commit identity outside @example.invalid. An exempt file has none.
function fencerules.problemsIn(path: string, text: string, set: { [string]: boolean }): { string }
	local out: { string } = {}
	if fencerules.exempt(path, set) then
		return out
	end
	for _, name in fencerules.bannedIn(text, ALLOWED[path] or {}) do
		table.insert(out, `{path}: repo-fence banned token {name}`)
	end
	for _, email in fencerules.identitiesIn(text) do
		if not string.match(email, "@example%.invalid$") then
			table.insert(out, `{path}: fixture identity {email} must end in @example.invalid`)
		end
	end
	return out
end

return fencerules
