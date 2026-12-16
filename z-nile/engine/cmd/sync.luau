--!strict
-- Tracker CLI command `sync`, split from z-nile/engine/main.luau (c0441).
local board = require("../board")
local boardrefresh = require("../boardrefresh")
local cliLib = require("../cli")
local fs = require("@lune/fs")
local gitroot = require("../gitroot")
local originLib = require("../origin")
local process = require("@lune/process")
local reapCmd = require("./reap")
local sh = require("../../lib/sh")
local stdio = require("@lune/stdio")
local themewrite = require("../themewrite")

-- Rebuilds `root`'s .cache/board.html, never opening a browser; a failure is one warning.
-- In-process, not a second ./zn (c0070's fallback: a second Lune process per publish cost c0053's commands spec
-- about a third more). The page is built from every project root of root's registry with this tooling's template, as
-- `board -O` writes it.
local function buildBoard(root: string)
	local ok, err = pcall(function()
		local page, model = board.buildWithModel(nil, root)
		fs.writeDir(`{root}/.cache`)
		sh.writeReplacing(`{root}/.cache/board.html`, page)
		-- f0437: the app's themes facts, from the same read, in a pcall of their own: a failure there is not the board's
		local okFacts, errFacts = pcall(function()
			themewrite.refresh(root, model, sh.git({ "-C", root, "rev-parse", "--short", "HEAD" }))
		end)
		if not okFacts then
			stdio.ewrite(
				`warning: theme facts: could not refresh ({string.match(tostring(errFacts), "^[^\n]*") or ""})\n`
			)
		end
	end)
	if not ok then
		stdio.ewrite(`warning: board: could not rebuild ({string.match(tostring(err), "^[^\n]*") or ""})\n`)
	end
end

-- The reaper at the start of `sync` and of the gate (`reap --auto`, defined with the other commands below)
local function reapAuto()
	reapCmd({}, { ["--auto"] = { "true" } }, "")
end

-- Spawns a detached `zn-sync-board` child under bounded.pl --time 300 so `zn sync` returns immediately while
-- board.html and app facts refresh cleanly in the background (c0609).
local function spawnBoard(mainRoot: string)
	local znBin = if fs.isFile(`{mainRoot}/zn`) then `{mainRoot}/zn` else "./zn"
	local detach = table.concat({
		"use POSIX qw(setsid _exit);",
		"my ($root, $zn) = @ARGV;",
		"chdir($root) or _exit(1);",
		"delete $ENV{ZN_BOUNDED_DEADLINE};",
		"my $pid = fork(); die $! unless defined $pid;",
		"exit 0 if $pid > 0;",
		"setsid();",
		'open(STDIN, "<", "/dev/null"); open(STDOUT, ">", "/dev/null"); open(STDERR, ">&STDOUT");',
		"my $mid_pid = $$;",
		"my $mid = fork(); _exit(1) unless defined $mid;",
		"_exit(0) if $mid > 0;",
		"my $waited = 0;",
		"while (getppid() == $mid_pid && $waited < 50) { select(undef, undef, undef, 0.02); $waited++; }",
		"_exit(1) if getppid() == $mid_pid;",
		'exec { "bash" } "bash", "-c", \'ulimit -St "$(ulimit -Ht)" 2>/dev/null; exec -a zn-sync-board perl z-nile/lib/bounded.pl --time 300 -- "$1" sync --board-only\', "_", $zn;',
		"_exit(1);",
	}, " ")
	local r = process.exec("perl", { "-e", detach, mainRoot, znBin }, { cwd = mainRoot })
	if not r.ok then
		stdio.ewrite(`warning: board: could not start background refresh ({sh.trim(r.stderr)})\n`)
	end
end

-- Runs buildBoard under a non-blocking exclusive O_CREAT|O_NOFOLLOW flock so concurrent board refreshes coalesce.
local function runBoardLocked(mainRoot: string)
	fs.writeDir(`{mainRoot}/.cache`)
	local lockPath = `{mainRoot}/.cache/sync-board.lock`
	if process.env.ZN_BOARD_LOCKED ~= "1" then
		local locker = table.concat({
			"use strict; use warnings; use POSIX (); use Fcntl qw(O_RDWR O_CREAT O_NOFOLLOW LOCK_EX LOCK_NB);",
			"my ($lk, $root, @cmd) = @ARGV;",
			'sysopen(my $f, $lk, O_RDWR | O_CREAT | O_NOFOLLOW, 0600) or die "lock: $!\\n";',
			"flock($f, LOCK_EX | LOCK_NB) or exit 75;",
			'$ENV{ZN_BOARD_LOCKED} = "1";',
			'my $pid = fork(); die "fork: $!\\n" unless defined $pid;',
			"if ($pid == 0) { chdir($root) or POSIX::_exit(1); exec { $cmd[0] } @cmd or POSIX::_exit(1); }",
			"waitpid($pid, 0);",
			"exit($? >> 8);",
		}, " ")
		local r = process.exec("perl", {
			"-e",
			locker,
			lockPath,
			mainRoot,
			"lune",
			"run",
			"z-nile/engine/main",
			"--",
			"sync",
			"--board-only",
		}, { cwd = mainRoot })
		if r.code == 75 then
			return
		end
		if r.stdout ~= "" then
			stdio.write(r.stdout)
		end
		if r.stderr ~= "" then
			stdio.ewrite(r.stderr)
		end
		if not r.ok then
			cliLib.fail(`sync --board-only failed ({r.code})`)
		end
		return
	end
	buildBoard(mainRoot)
end

-- `sync` brings origin/main into this checkout (a merge in a worktree, a fast-forward in the main
-- checkout). `sync --fetch` only updates origin/main: reviewers and stream agents use it, because
-- a merge would add a commit and change the diff they judge.
return function(_pos: { string }, opts: cliLib.Opts, _usage: string)
	local fetchOnly = opts["--fetch"] ~= nil
	local syncBoard = opts["--sync-board"] ~= nil
	local boardOnly = opts["--board-only"] ~= nil
	if boardOnly and (fetchOnly or syncBoard) then
		cliLib.fail("--board-only cannot be combined with --fetch or --sync-board")
	end
	if fetchOnly and syncBoard then
		cliLib.fail("--fetch cannot be combined with --sync-board")
	end
	if boardOnly then
		local mainRoot = gitroot.mainRoot()
		if sh.git({ "rev-parse", "--show-toplevel" }) ~= mainRoot then
			cliLib.fail("--board-only only runs in the main checkout")
		end
		runBoardLocked(mainRoot)
		return
	end
	reapAuto()
	sh.git({ "fetch", "--quiet", "origin", "main" })
	if not fetchOnly then
		local mainRoot = gitroot.mainRoot()
		if sh.git({ "rev-parse", "--show-toplevel" }) == mainRoot then
			local before = sh.git({ "rev-parse", "HEAD" })
			sh.git({ "pull", "--quiet", "--ff-only" })
			boardrefresh.sweepStale(mainRoot, before, sh.git({ "rev-parse", "HEAD" }))
			if syncBoard then
				buildBoard(mainRoot)
			else
				spawnBoard(mainRoot)
			end
		else
			originLib.mergeOrigin()
		end
	end
	print(`synced to {sh.git({ "rev-parse", "--short", "origin/main" })}`)
end
