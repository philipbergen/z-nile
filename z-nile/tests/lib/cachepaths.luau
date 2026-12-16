--!strict
-- The reviewed list of .cache paths in scripts/, z-nile/ and every project home's scripts/ (c0077, c0114, c0120, c0184).
-- Unjailed writers under .cache must never
-- write through a symlink a spec swapped in there (the jail can't refuse a swap, c0077 E1), so every line in those
-- folders that names a .cache path is listed here with how it stays safe: through z-nile/lib/replace-file.pl (a
-- rename, never a write through a link), a `mkdir -p` of a plain folder the fence checks, a read, or a message. A new
-- line needs a reviewer to add it here. The list covers scripts/ and z-nile/ (its .tracker/ documents aside) only: a
-- write through a listed variable, or a write from the runner (tests/lib), is review's to catch (zz-test skill).
local fs = require("@lune/fs")
local projects = require("@znile/engine/projects")

local cachepaths = {}

-- The checkout that holds this harness: three folders above z-nile/tests/lib/cachepaths.luau. Specs run from a
-- project's home (c0120), so the scan reads the checkout from here, with root-relative paths.
cachepaths.TOP = string.match(debug.info(1, "s"), "^(.*)/[^/]+/[^/]+/[^/]+/[^/]+$") or "."
-- The folders whose .luau and .sh files the list covers, and the ones inside them it skips: tracker documents, and
-- z-nile's own specs and harness (z-nile/tests, c0120), which are specs, not writers. Every .cache is skipped too.
-- The folders are the root's scripts/, z-nile/ and the scripts/ of every other project's home, from the registry
-- (c0184): a new project's writers join the scan without an edit here. Pure over a parsed registry.
function cachepaths.rootsOf(reg: projects.Registry): { string }
	local out = { "scripts", "z-nile" }
	for _, p in reg.projects do
		if p.home ~= "." and p.home ~= "z-nile" then
			table.insert(out, `{p.home}/scripts`)
		end
	end
	return out
end
local registry = projects.load(cachepaths.TOP)
cachepaths.ROOTS = cachepaths.rootsOf(registry)
-- every project root of the registry (design review 001 F5): a new root is skipped without an edit here
cachepaths.SKIP = { ["z-nile/tests"] = true } :: { [string]: boolean }
for _, r in projects.roots(registry) do
	cachepaths.SKIP[r] = true
end

-- The text of every .luau and .sh file the list covers, keyed by its root-relative path.
function cachepaths.files(): { [string]: string }
	local out: { [string]: string } = {}
	local function walk(dir: string)
		if not fs.isDir(`{cachepaths.TOP}/{dir}`) then
			return
		end
		for _, name in fs.readDir(`{cachepaths.TOP}/{dir}`) do
			local path = `{dir}/{name}`
			if cachepaths.SKIP[path] or name == ".cache" then
				continue
			elseif fs.isDir(`{cachepaths.TOP}/{path}`) then
				walk(path)
			elseif string.match(name, "%.luau$") or string.match(name, "%.sh$") then
				out[path] = fs.readFile(`{cachepaths.TOP}/{path}`)
			end
		end
	end
	for _, dir in cachepaths.ROOTS do
		walk(dir)
	end
	return out
end

-- A comment line in Luau (`--`) or shell (`#`): skipped by the scan.
local function comment(line: string): boolean
	return string.match(line, "^%s*%-%-") ~= nil or string.match(line, "^%s*#") ~= nil
end

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

-- Every line of `files` (path -> text) that names .cache and isn't in `allowed[path]` (trimmed line -> reason), as
-- "<path>: <trimmed line>"; and every allowed line not found in its file (the file missing included), as
-- "<path>: listed but missing: <line>". Comment lines are skipped both ways. Pure: it reads no files.
function cachepaths.scan(files: { [string]: string }, allowed: { [string]: { [string]: string } }): { string }
	local out: { string } = {}
	local seen: { [string]: { [string]: boolean } } = {}
	for path, text in files do
		local lines: { [string]: boolean } = {}
		seen[path] = lines
		local listed = allowed[path] or {}
		for line in string.gmatch(text, "[^\n]+") do
			if string.find(line, ".cache", 1, true) and not comment(line) then
				local trimmed = trim(line)
				lines[trimmed] = true
				if not listed[trimmed] then
					table.insert(out, `{path}: {trimmed}`)
				end
			end
		end
	end
	for path, lines in allowed do
		for line in lines do
			if not (seen[path] and seen[path][line]) then
				table.insert(out, `{path}: listed but missing: {line}`)
			end
		end
	end
	table.sort(out)
	return out
end

local RENAMED = "written through replace-file.pl (a rename onto the path, never through a link)"

local ALLOWED: { [string]: { [string]: string } } = {
	-- c0165: the orchestrator runs unjailed and names the files a run leaves in a home's .cache
	["z-nile/specs.luau"] = {
		["local resultsFile = `{ROOT}/{prefix}.cache/spec-results-{fence.myPid()}.json`"] = "the run's results file, named for the orchestrator's pid; the runner (inside the jail) writes it, this reads and removes it, and the runner writes only a path below its own .cache (c0165)",
		["pcall(fs.writeDir, `{ROOT}/{prefix}.cache`)"] = "the folder itself (fs.writeDir of an existing folder writes nothing)",
	},
	-- c0179: the file-event meter builds its Swift helper under the checkout's .cache/bin, where ./zn builds znlive
	["z-nile/scripts/fsevents-meter.sh"] = {
		['bin="${FSEVENTS_METER_CACHE:-$checkout/.cache}/bin"'] = "the folder the Swift helper is built into on first use: the .cache/bin of the checkout the meter runs in (the current worktree's own ignored folder; ./zn builds znlive into the main checkout's, the meter does not), one executable and a module cache written by swiftc. FSEVENTS_METER_CACHE (a spec's seam to a fixture folder) is refused unless it lies inside that checkout, so the helper is never built outside it (c0179)",
	},
	-- f0526: agy's hook and title/statusLine command only run the live layer's binary, never write under .cache
	["scripts/hooks/post-steps.sh"] = {
		['znlive="${ZN_LIVE_BIN:-$dir/.cache/bin/znlive}"'] = "the live layer's binary in the session's main checkout, only run (f0526): gobuild.sh builds it",
	},
	["z-nile/scripts/agy-status.sh"] = {
		['[[ -n $znlive || -z $dir || ! -e $dir/.git ]] || znlive="$dir/.cache/bin/znlive"'] = "the same binary, only run (f0526)",
	},
	["z-nile/check.sh"] = {
		["luau-lsp analyze --base-luaurc=.luaurc --platform=standard --ignore='**/.tracker/**' --ignore='**/.trackers/**' --ignore='**/.cache/**' \"${LUNE_DIRS[@]}\""] = "an ignore pattern for the type check; writes nothing (c0120: a home's .cache holds fixtures' copies)",
		["mkdir -p .cache"] = "the folder itself: the runner and fence.sh refuse a .cache that isn't a plain folder",
		["find .cache -mindepth 1 -maxdepth 1 -type l -exec rm -f {} +"] = "unlinks top-level links, never follows one",
		["zn_stamp_no_index .cache || exit 1"] = "c0610: symlink-safe atomic .metadata_never_index + macOS backup-exclusion xattr on .cache (refuses symlinks and directories)",
		["defs=.cache/globalTypes.d.luau"] = `downloaded to the user temp folder, then {RENAMED}`,
		['c="$(prefix "${homes[$i]}").cache"'] = "a project home's .cache folder (c0120): made with mkdir -p and its top-level links unlinked, as the root's",
		['out="$(prefix "$h").cache/check.rbxl"'] = `a project's game place, built in the user temp folder by build_place, then {RENAMED}`,
		['[[ $stem == default ]] || out="$(prefix "$h").cache/check-$stem.rbxl"'] = `a project's other places, built like the game place, then {RENAMED}`,
		['go_in() { (cd z-nile/go && GOCACHE=$(go_shared_cache "$root_dir/.cache/go-build") "$@"); }'] = "Go's build cache fallback for jailed specs (f0424, c0609): go_shared_cache returns the fallback without following links when jailed or shared cache is symlinked",
		['par_start "go build (znlive)" bash z-nile/lib/gobuild.sh "$root_dir" "$root_dir/.cache/bin/znlive"'] = `the live layer's binary (f0424), built beside its name and renamed onto it by gobuild.sh (rename(2), never through a link)`,
	},
	["z-nile/lib/goenv.sh"] = {
		["local base=${XDG_CACHE_HOME:-$HOME/.cache}"] = "user cache root under HOME/.cache/zn/go-build for shared GOCACHE (c0609); checked for symlinks and probed before use, else falls back",
	},
	["z-nile/lib/staticcache.luau"] = {
		['return path == ".cache"'] = "c0614: exclusion predicate matching .cache; writes nothing",
		['or string.sub(path, 1, 7) == ".cache/"'] = "c0614: exclusion predicate matching .cache/ prefix; writes nothing",
		['or string.sub(path, -7) == "/.cache"'] = "c0614: exclusion predicate matching /.cache suffix; writes nothing",
		['or string.find(path, "/.cache/", 1, true) ~= nil'] = "c0614: exclusion predicate matching /.cache/ component; writes nothing",
		["return `{clean}/.cache/zn/static-pass`"] = "c0614: user cache dir under HOME/.cache/zn/static-pass; verified symlink-safe via dirSafe and written atomically via O_CREAT|O_EXCL|O_NOFOLLOW + rename(2)",
		["function staticcache.cacheDir(env: { [string]: string }): string?"] = "c0614: function name cacheDir after staticcache. contains substring .cache; returns user cache path",
		['local resolvedDefs = defsPath or ".cache/globalTypes.d.luau"'] = "c0614: read-only SHA-256 hash of downloaded globalTypes definitions via O_RDONLY|O_NOFOLLOW; writes nothing",
	},
	["z-nile/static-cache.luau"] = {
		["local dir = staticcache.cacheDir(envMap)"] = "c0614: reads user cache dir via staticcache.cacheDir (contains substring .cache); writes only atomic receipts via staticcache.writePass",
	},
	["z-nile/lib/proofcache.luau"] = {
		["return `{clean}/.cache/zn/proofs`"] = "c0613: user proof cache dir under HOME/.cache/zn/proofs; verified symlink-safe via dirSafe and written atomically via O_CREAT|O_EXCL|O_NOFOLLOW + rename(2)",
		['local resolvedDefs = defsPath or ".cache/globalTypes.d.luau"'] = "c0613: read-only SHA-256 hash of downloaded globalTypes definitions via O_RDONLY|O_NOFOLLOW; writes nothing",
		['if defsPath == nil or defsPath == ".cache/globalTypes.d.luau" then'] = "c0613: default globalTypes path check before linked-worktree main fallback; writes nothing",
		["local fallback = `{mainRoot}/.cache/globalTypes.d.luau`"] = "c0613: read-only linked-worktree fallback SHA-256 hash of main checkout globalTypes definitions via O_RDONLY|O_NOFOLLOW; writes nothing",
	},
	["z-nile/lib/watch.luau"] = {
		["return `{main}/.cache/watch-net`"] = "d0383: the net's files folder in the main checkout (a path the kick and the net write under; the fence guards it)",
	},
	["z-nile/lib/fence.sh"] = {
		['*":$1/.cache:"*) ;;'] = "a match on an environment variable; writes nothing (c0120: the ceiling step)",
		['*) export GIT_CEILING_DIRECTORIES="${GIT_CEILING_DIRECTORIES:+$GIT_CEILING_DIRECTORIES:}$1/.cache" ;;'] = "a path in an environment variable; writes nothing",
		['echo "fence: cannot write $home/.cache\'s sentinel; refusing. Stop and report this." >&2'] = "a message (c0120)",
		['pickman_fence_sentinel "$d" || { echo "fence: cannot write $d/.cache\'s sentinel; refusing. Stop and report this." >&2; return 1; }'] = "a message; the sentinel is the fence's rename (pickman_fence_all, c0120 code review 005 F2)",
		['echo "fence: the jail refused $home/.cache\'s sentinel; its ceiling and every other guard hold" >&2'] = "a message (c0120)",
		['$home/.cache != "$PICKMAN_TEST_FENCE"/.cache && $home/.cache != "$PICKMAN_TEST_FENCE"/.cache/* ]]; then'] = "a comparison of paths; writes nothing (c0120 review 003 F2)",
		["if [[ ! -L $here/.cache/.git && -d $here/.cache/.git ]]; then"] = "a read: refuses a sentinel that is a folder (the refusals step)",
		['echo "fence: $here/.cache/.git is a folder; refusing (remove it yourself after checking it). Stop and report this." >&2'] = "a message",
		["if [[ -L $here/.cache || ( -e $here/.cache && ! -d $here/.cache ) ]]; then"] = "a read: refuses a .cache that isn't a plain folder",
		['echo "fence: $here/.cache is not a plain folder (a symlink or a file); refusing. Stop and report this." >&2'] = "a message",
		['mkdir -p "$here/.cache" || return 1'] = "the folder itself, checked to be a plain folder just above",
		['$here == "$PICKMAN_TEST_FENCE"/.cache/* ]]; then'] = "a read: compares two paths (the jail waiver, c0114)",
		['local sentinel="$here/.cache/.git"'] = "a link there is unlinked, a folder refused; the sentinel is renamed in (rename(2), inline)",
		['fresh=$(mktemp "$here/.cache/.sentinel.XXXXXX") || return 1 # created exclusively, before any spec runs'] = "mktemp creates a fresh file exclusively, never through a link",
		['_pickman_fence_stamp_cache "$here/.cache" "$jail" || return 1'] = "c0610: inline symlink-safe atomic .metadata_never_index + macOS backup-exclusion xattr on .cache",
		['mkdir -p "$here/.cache/gh-none" || return 1'] = "an empty folder for gh's configuration; mkdir -p over a link writes nothing through it",
		['export GH_CONFIG_DIR="$here/.cache/gh-none" GIT_TERMINAL_PROMPT=0'] = "a path in an environment variable; gh reads no configuration there in a spec run",
		['local bin="$main/.cache/bin/znlive"'] = "f0616: read-only path to the live layer binary in the main checkout for pickman_signal_jail; gobuild.sh builds it atomically",
		["elif [[ -z ${ZN_LIVE_DIR:-} ]] && [[ ${PICKMAN_FENCE_SPECS:-} == 1 || -n ${PICKMAN_TEST_FENCE:-} || $checkout_root == */.cache/* || $checkout_root == */.cache ]]; then"] = "f0616: skips the shared pool under spec fence or .cache unless ZN_LIVE_DIR is explicitly set; writes nothing",
	},
	["z-nile/engine/main.luau"] = {
		["board [--out PATH] [-O]                       write the tracker as one HTML page (default .cache/board.html)"] = "usage text",
		["watch-kick [--wait S] [--start S] [--limit S]    start watch-net after a landing; returns once it has its worktree, or says why not (log: .cache/watch-net/)"] = "usage text: the net's log folder",
	},
	["z-nile/engine/recording.luau"] = {
		['recording.FOCUS_FILE = ".cache/tracker-focus"'] = `sh.writeReplacing: {RENAMED}`,
	},
	["z-nile/engine/spectrace.luau"] = {
		['local MARKER = "/.cache/spec-trace/"'] = "c0441: prefix marker validated against each ZN_SPEC_TRACE entry's physical path (never writes outside .cache/spec-trace/<leaf>; writes via sh.writeReplacing)",
		["`zn: ZN_SPEC_TRACE entry {entry} is not a .cache/spec-trace/<name> directory by its physical path`"] = "c0441: refusal message naming the required .cache/spec-trace/<name> physical path",
	},
	["z-nile/watch-trace.luau"] = {
		['local TRACE_REL = ".cache/spec-trace-out.tsv"'] = "c0441: trace output written by tests/run --trace-out via speccache.writeFileAtomic (symlink-safe O_CREAT|O_EXCL|O_NOFOLLOW rename), read and removed by watch-trace",
	},
	["z-nile/engine/stamps.luau"] = {
		["return `.cache/tracker-claim-{raftId}`"] = `the claim file, written with sh.writeReplacing: {RENAMED}`,
	},
	["z-nile/engine/cmd/board.luau"] = {
		['local out = given or ".cache/board.html"'] = `the board page, written with sh.writeReplacing: {RENAMED}`,
	},
	["z-nile/engine/cmd/doctor.luau"] = {
		['local at = string.find(cwd, "/.cache/", 1, true)'] = "a prefix compared with a CLI's real path (only a fake under .cache starts inside a check); nothing is written",
		['return if at then string.sub(cwd, 1, at + 7) else cwd .. ".cache/"'] = "the same prefix; nothing is written",
		["return `refusing to start {argv[1]}: inside a check run only a CLI under this checkout's .cache may start (found {bin})`"] = "a message",
	},
	["z-nile/engine/cmd/focus.luau"] = {
		['fs.writeDir(".cache")'] = "the folder itself (fs.writeDir of an existing folder writes nothing)",
	},
	["z-nile/engine/cmd/idea.luau"] = {
		['local at = string.find(cwd, "/.cache/", 1, true)'] = "a prefix compared with a CLI's real path (only a fake under .cache starts inside a check); nothing is written",
		['return if at then string.sub(cwd, 1, at + 7) else cwd .. ".cache/"'] = "the same prefix; nothing is written",
		["return `refusing to start {argv[1]}: inside a check run only a CLI under this checkout's .cache may start (found {bin})`"] = "a message",
		["local primaryDir = `.cache/idea-run/{id}/{phase}`"] = "the idea stage's supervisor state for the primary attempt (pid, stdin, stop, measure); gitignored under this checkout's .cache, written by the runner the same way a dispatch step's state dir is",
		["local fbDir = `.cache/idea-run/{id}/{phase}-{fb.cli}`"] = "f0612: isolated supervisor state for a quota-fallback idea attempt under this checkout's .cache",
	},
	["z-nile/engine/cmd/start.luau"] = {
		['fs.writeDir(".cache")'] = "the folder itself (fs.writeDir of an existing folder writes nothing)",
	},
	["z-nile/engine/cmd/sync.luau"] = {
		["fs.writeDir(`{mainRoot}/.cache`)"] = "the main checkout's folder itself before acquiring sync-board.lock (fs.writeDir of an existing folder writes nothing)",
		["local lockPath = `{mainRoot}/.cache/sync-board.lock`"] = "c0609: opened O_RDWR|O_CREAT|O_NOFOLLOW with non-blocking flock so concurrent --board-only refreshes coalesce safely without following symlinks",
		["fs.writeDir(`{root}/.cache`)"] = "the main checkout's folder itself (c0070's board refresh; fs.writeDir of an existing folder writes nothing)",
		["sh.writeReplacing(`{root}/.cache/board.html`, page)"] = `the main checkout's board page (c0070's board refresh): {RENAMED}`,
	},
	["z-nile/engine/watchcmd.luau"] = {
		["fs.writeDir(`{main}/.cache`)"] = "the main checkout's folder itself (fs.writeDir of an existing folder writes nothing); the kick's files go in its watch-net/ folder, which the fence guards",
	},
	["z-nile/engine/board.luau"] = {
		["local home = `{dir}/.cache/dispatch`"] = "c0118: the board reads the dispatcher's run state (state.json, questions.md) to show it on a card; nothing is written",
	},
	["z-nile/engine/dispatcher.luau"] = {
		["checking: () -> boolean, -- inside a guarded run (a spec or a check.sh): only a CLI under .cache may start"] = "a comment in a type",
		['local HOME = ".cache/dispatch"'] = `the dispatcher's run state (c0117) in the main checkout: state.json and the markers through sh.writeReplacing ({RENAMED}); the runner's pid file is a nested file the launcher creates`,
		['local at = string.find(here, "/.cache/", 1, true)'] = "a prefix compared with a CLI's real path (c0117: only a fake under .cache starts inside a check); nothing is written",
		['return if at then string.sub(here, 1, at + 7) else here .. ".cache/"'] = "the same prefix; nothing is written",
		["`refusing to start {argv[1]}: inside a check run only a CLI under this checkout's .cache may start (found {bin})`"] = "a message",
	},
	-- f0423: the approval runs, written only through approverun (a run id of the one shape names the folder)
	["z-nile/engine/livecall.luau"] = {
		["local bin = `{root}/.cache/bin/znlive`"] = "the live layer's binary (f0424), only read and run by livecall, never written: gobuild.sh builds it",
	},
	["z-nile/engine/approvewalk.luau"] = {
		["return `{root}/.cache/live`"] = "f0437: the live layer's state folder in the main checkout (ignored), where approve --queue writes approvals.json for the app's Approvals view, through a temporary file and a rename; never written when the live layer is off (livecall.off) unless an absolute ZN_LIVE_DIR names another folder",
	},
	["z-nile/engine/approverun.luau"] = {
		["return `{root}/.cache/approve`"] = `f0423: the folder of the approval runs in the main checkout (ignored): a run folder under it is named only for a run id of the one shape, its files are written with sh.writeReplacing ({RENAMED}), and old runs with no unapplied ruling are removed`,
	},
	["z-nile/engine/workread.luau"] = {
		["return `{mainCheckout}/.cache/work/carriers.tsv`"] = "f0399: who last asked work next for each item, in the main checkout; gitignored, one small file rewritten whole by work next",
		["fs.writeDir(`{mainCheckout}/.cache/work`)"] = "the folder of that file",
		["local file = `{dir}/.cache/tracker-claim-{raftId}`"] = "f0420: a read of the claim file `new raft`, `fold` and `recombine` leave in a worktree; nothing is written",
	},
	["z-nile/engine/modelcmd.luau"] = {
		["local memo = `{dir}/.cache/tracker-claim-{targetId}`"] = "f0459: a read of the claim file a dispatched z-design or z-raft step's worktree holds (`status <issue> preparing`, `new raft`, `fold`, `recombine` leave it), so the hand-off names a give-back only for a claim that worktree remembers; nothing is written",
	},
	["z-nile/engine/costrow.luau"] = {
		["local path = `{root}/.cache/measure.tsv`"] = "the checkout's measure buffer; gitignored, appended by a gate, a spec run or ./zn run, and folded into a ticket only by commit, spend, done or land",
	},
	["z-nile/engine/history.luau"] = {
		["local path = `{dir}/.cache/tracker-history.json`"] = `parsed git history for the current HEAD, read back on the next build and {RENAMED}`,
		["local path = if fs.isDir(`{dir}/.cache`) then `{dir}/.cache/tracker-doneday.json` else nil"] = `the day each item reached origin/main (f0453, read by ./zn metrics only), read back while origin/main is unmoved and {RENAMED}`,
	},
	["z-nile/engine/goreach.luau"] = {
		['if name == ".cache" or name == ".git" or name == ".worktree" then'] = "c0447: skips .cache when walking .luau files; writes nothing",
	},
	["z-nile/go-parity.luau"] = {
		['[".cache"] = true,'] = "c0447: exclusion key when staging z-nile/ into a temp folder outside the checkout; writes nothing under .cache",
	},
}

cachepaths.ALLOWED = ALLOWED

export type ExternalDir = { file: string, why: string }

-- File-anchored .cache/<dir> runtime/harness folders outside cachepaths.ALLOWED (tests/ is in cachepaths.SKIP,
-- and cachepaths.files() scans only .luau and .sh, not .go). Acceptance specs verify each backing file exists and
-- still contains its folder token.
cachepaths.EXTERNAL_DIRS = {
	sim = {
		file = "pickman/tests/lib/sim.luau",
		why = "pickman's simulation replay folder (outside cachepaths.ALLOWED, which skips tests/)",
	},
	["tests-run"] = {
		file = "z-nile/tests/lib/fence.luau",
		why = "the spec runner's per-home lock (.cache/tests-run.lock, outside cachepaths.ALLOWED because z-nile/tests is skipped)",
	},
	zn = {
		file = "z-nile/go/internal/payload/safe.go",
		why = "the Go zn payload cache ($HOME/.cache/zn, outside cachepaths.ALLOWED because cachepaths.files() scans only .luau and .sh)",
	},
} :: { [string]: ExternalDir }

-- Extensionless top-level files listed in cachepaths.ALLOWED that are mutable files, never shared runtime folders.
cachepaths.TOP_FILES = { ["tracker-focus"] = true } :: { [string]: boolean }

local CACHE_DIR_PAT = "%." .. "cache/([%w_%-]+)()"
local DIR_DELIM: { [string]: boolean } =
	{ [""] = true, ["/"] = true, ['"'] = true, ["'"] = true, ["`"] = true, [" "] = true, [")"] = true }

-- Derives the set of exempt .cache/<dir> runtime folders from an `allowed` table (pure over `allowed`) plus
-- cachepaths.EXTERNAL_DIRS. Scans only the reviewed source lines (keys of allowed[path], never reason strings) and
-- accepts a token only when followed by `/` or a closing delimiter (rejecting `.`, `{`, `$`, `%`, etc.), not ending
-- with `-` or `_`, and not listed in cachepaths.TOP_FILES.
function cachepaths.sharedDirs(allowed: { [string]: { [string]: string } }): { [string]: boolean }
	local out: { [string]: boolean } = {}
	for dir in cachepaths.EXTERNAL_DIRS do
		out[dir] = true
	end
	for _, lines in allowed do
		for line in lines do
			for dir, stop in string.gmatch(line, CACHE_DIR_PAT) do
				local idx = tonumber(stop) :: number
				local after = string.sub(line, idx, idx)
				local tail = string.sub(dir, -1)
				if DIR_DELIM[after] and tail ~= "-" and tail ~= "_" and not cachepaths.TOP_FILES[dir] then
					out[dir] = true
				end
			end
		end
	end
	return out
end

cachepaths.SHARED_BY_DESIGN = cachepaths.sharedDirs(ALLOWED)

return cachepaths
