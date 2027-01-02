--!strict
-- The reviewed list of .cache paths in the root's ./zn, scripts/, z-nile/ (its Go included, c0524) and every project
-- home's scripts/ (c0077, c0114, c0120, c0184). Unjailed writers under .cache must never
-- write through a symlink a spec swapped in there (the jail can't refuse a swap, c0077 E1), so every line in those
-- folders that names a .cache path is listed here with how it stays safe: through `./zn replace-file` or Go's
-- fsx.ReplaceFile* (a rename, never a write through a link), a `mkdir -p` of a plain folder the fence checks, a read,
-- or a message. A new line needs a reviewer to add it here. The list covers ./zn, scripts/ and z-nile/ (its .tracker/
-- documents aside) only: a write through a listed variable, or a write from the runner (tests/lib), is review's to
-- catch (zz-test skill).
local fs = require("@lune/fs")
local projects = require("./testprojects")

local cachepaths = {}

-- The checkout that holds this harness: three folders above z-nile/tests/lib/cachepaths.luau. Specs run from a
-- project's home (c0120), so the scan reads the checkout from here, with root-relative paths.
cachepaths.TOP = string.match(debug.info(1, "s"), "^(.*)/[^/]+/[^/]+/[^/]+/[^/]+$") or "."
-- The folders whose .luau and .sh files (and z-nile/go's non-test .go files, c0524) the list covers, and the ones inside
-- them it skips: tracker documents, and z-nile's own specs and harness (z-nile/tests, c0120), which are specs, not
-- writers, and the Go assets build's generated copy (z-nile/go/internal/assets/embedded). Every .cache is skipped too.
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
cachepaths.SKIP = {
	["z-nile/tests"] = true,
	["z-nile/go/internal/assets/embedded"] = true,
} :: { [string]: boolean }
for _, r in projects.roots(registry) do
	cachepaths.SKIP[r] = true
end

-- Whether a file `name` at root-relative `path` is one the list covers: a .luau or .sh file, or a non-test Go file
-- (`%.go$`, not `_test.go`, not under a testdata folder) under z-nile/go (c0524). Pure.
function cachepaths.covers(path: string, name: string): boolean
	if string.match(name, "%.luau$") or string.match(name, "%.sh$") then
		return true
	end
	return string.match(name, "%.go$") ~= nil
		and string.match(name, "_test%.go$") == nil
		and string.sub(path, 1, 10) == "z-nile/go/"
		and string.find(path, "/testdata/", 1, true) == nil
end

-- The text of every file the list covers (cachepaths.covers, and the root's ./zn), keyed by its root-relative path.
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
			elseif cachepaths.covers(path, name) then
				out[path] = fs.readFile(`{cachepaths.TOP}/{path}`)
			end
		end
	end
	for _, dir in cachepaths.ROOTS do
		walk(dir)
	end
	-- the root's ./zn launcher (c0524): it builds and runs <top>/.cache/bin/zn
	if fs.isFile(`{cachepaths.TOP}/zn`) then
		out["zn"] = fs.readFile(`{cachepaths.TOP}/zn`)
	end
	return out
end

-- A comment line in Luau (`--`), shell (`#`) or Go (`//`): skipped by the scan.
local function comment(line: string): boolean
	return string.match(line, "^%s*%-%-") ~= nil
		or string.match(line, "^%s*#") ~= nil
		or string.match(line, "^%s*//") ~= nil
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

local RENAMED =
	"written through ./zn replace-file or Go's fsx.ReplaceFile* (a rename onto the path, never through a link)"

local ALLOWED: { [string]: { [string]: string } } = {
	-- c0179: the file-event meter builds its Swift helper under the checkout's .cache/bin, where ./zn builds znlive
	["z-nile/scripts/fsevents-meter.sh"] = {
		['bin="${FSEVENTS_METER_CACHE:-$checkout/.cache}/bin"'] = "the folder the Swift helper is built into on first use: the .cache/bin of the checkout the meter runs in (the current worktree's own ignored folder; ./zn builds znlive into the main checkout's, the meter does not), one executable and a module cache written by swiftc. FSEVENTS_METER_CACHE (a spec's seam to a fixture folder) is refused unless it lies inside that checkout, so the helper is never built outside it (c0179)",
	},
	-- c0611: agent hook wrappers prefer the built zn in .cache/bin/zn (only run, never rebuilt or written by hooks)
	["scripts/hooks/pre-bash.sh"] = {
		['zn="$top/.cache/bin/zn"'] = "the checkout's compiled Go zn (c0611), checked with ! -L / -f / -x and only run; gobuild.sh builds it",
	},
	["scripts/hooks/pre-edit.sh"] = {
		['zn="$top/.cache/bin/zn"'] = "the checkout's compiled Go zn (d0738), checked with ! -L / -f / -x and only run; gobuild.sh builds it",
	},
	["scripts/hooks/post-edit.sh"] = {
		['zn="$top/.cache/bin/zn"'] = "the checkout's compiled Go zn (c0611), checked with ! -L / -f / -x and only run; gobuild.sh builds it",
	},
	["scripts/hooks/post-steps.sh"] = {
		['zn="$top/.cache/bin/zn"'] = "the checkout's compiled Go zn (c0611), checked with ! -L / -f / -x and only run; gobuild.sh builds it",
	},
	["scripts/hooks/session-end.sh"] = {
		['zn="$top/.cache/bin/zn"'] = "the checkout's compiled Go zn (c0611), checked with ! -L / -f / -x and only run; gobuild.sh builds it",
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
		['par_start "go build (zn)" bash z-nile/lib/gobuild.sh "$root_dir" "$root_dir/.cache/bin/zn" --cmd zn'] = "the Go zn (c0524), built beside its name and renamed onto it by gobuild.sh (rename(2), never through a link)",
		['for f in "$1/.cache/bin/zn" "${ZN_GO_BIN:-}" "${ZN_PREBUILT_ZN:-}"; do'] = "a read: whether a built ./zn binary is there (c0524); writes nothing",
		['local r=$1 need_zn= need_cache= bin="$1/.cache/bin/zn"'] = "d0724: read-only freshness check for --plan isolation; writes nothing",
		['echo "check.sh: ./zn needs Go 1.24 or newer to build (SETUP.md), or a built .cache/bin/zn" >&2'] = "a message",
	},
	["z-nile/lib/ac.sh"] = {
		["[[ $_ac_rel == .cache/plumbing/*/* ]] && _ac_rel=${_ac_rel#.cache/plumbing/*/} # f0618: a staged check.sh resolves its home as the tracked one"] = "f0618: a staged check.sh under .cache/plumbing/<id>/ takes the tracked one's project home; a string match on a path, writes nothing",
	},
	["z-nile/lib/goenv.sh"] = {
		["local base=${XDG_CACHE_HOME:-$HOME/.cache}"] = "user cache root under HOME/.cache/zn/go-build for shared GOCACHE (c0609); checked for symlinks and probed before use, else falls back",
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
		['pool_dir_args=(--dir "$pool_main/.cache/live")'] = "d0762: explicit --dir pointing at the resolved main checkout's live state dir when ZN_LIVE_DIR is unset; writes nothing",
	},
	-- c0524: the Go zn (non-test z-nile/go/**/*.go) and the root's ./zn launcher, reviewed line by line
	["zn"] = {
		['bin="$top/.cache/bin/zn"'] = "the checkout's Go zn (c0524), built by gobuild.sh beside its name and renamed onto it (rename(2), never through a link); the launcher only runs it",
	},
	["z-nile/go/cmd/zn/init.go"] = {
		['liveDir = filepath.Join(cwd, ".cache", "live")'] = "the live layer's state folder of the checkout init runs in, passed to the live layer; init writes nothing there itself",
		["to the address you typed (the one thing it sends anywhere). It keeps .trackers, .worktree and .cache out of the host"] = "usage text naming the folders zn keeps out of the host; writes nothing",
	},
	["z-nile/go/cmd/zn/install.go"] = {
		['cachePrefix := filepath.Join(rFence, ".cache") + string(filepath.Separator)'] = "a prefix compared with the install target's real path, to refuse installing under a spec fence's .cache; writes nothing",
	},
	["z-nile/go/cmd/zn/live_launcher.go"] = {
		['liveBin := filepath.Join(liveRoot, ".cache", "bin", "znlive")'] = "the live layer's binary in the main checkout, only run; gobuild.sh builds it beside its name and renames it in",
		['set["ZN_LIVE_DIR"] = filepath.Join(liveRoot, ".cache", "live")'] = "the live layer's state folder, a path in the daemon's environment; the launcher writes nothing there",
	},
	["z-nile/go/cmd/zn/main.go"] = {
		["board [--out PATH] [-O]                       write the tracker as one HTML page (default .cache/board.html)"] = "usage text",
		["print its URL; --open also opens the browser; --board serves .cache/board.html at /board"] = "f0432: usage text; writes nothing",
		["tmp <new|root|verify|sweep|jail|rm|leftovers> manage temporary trees under .cache/.tmp"] = "c0194: usage text; writes nothing",
		["watch-kick [--wait S] [--start S] [--limit S]    start watch-net after a merge or landing; returns once it has its worktree, or says why not (log: .cache/watch-net/)"] = "usage text: the net's log folder",
	},
	["z-nile/go/cmd/zn/workui.go"] = {
		['if dir := filepath.Dir(bin); filepath.Base(dir) == "bin" && filepath.Base(filepath.Dir(dir)) == ".cache" {'] = "a comparison of path names (is the binary <checkout>/.cache/bin/zn); writes nothing",
	},
	["z-nile/go/internal/assets/extract.go"] = {
		['return filepath.Join(h, ".cache"), nil'] = "the user's cache root ($HOME/.cache) a standalone zn extracts its app into, under private 0700 folders it checks for links and owners (G1)",
	},
	["z-nile/go/internal/boundcmd/mainfence.go"] = {
		['cacheDir := strings.TrimRight(m, "/") + "/.cache"'] = "d0738: path comparison allowing writes under mainRoot/.cache; pure helper, writes nothing",
		['return false, fmt.Sprintf("write to %s is inside the main checkout (%s) outside .cache/. Write inside your worktree%s, %s/.cache/, or $ZN_STAGE_DIR.", t, m, wtNote, m)'] = "d0738: refusal message naming allowed .cache/ root; writes nothing",
	},
	["z-nile/go/internal/cmd/approve/owner.go"] = {
		['dir := filepath.Join(r.mainRoot(), ".cache", "approve", runID)'] = "f0482: checks whether the named approval run folder exists before calling AddApplied (which writes safely via BaseDir); nothing is written here",
	},
	["z-nile/go/internal/cmd/approve/run.go"] = {
		['func BaseDir(root string) string { return filepath.Join(root, ".cache", "approve") }'] = `f0423: the folder of the approval runs in the main checkout (ignored): a run folder under it is named only for a run id of the one shape, its files are {RENAMED}`,
	},
	["z-nile/go/internal/cmd/board/board.go"] = {
		['cache := filepath.Join(mainRoot, ".cache")'] = "the main checkout's folder itself, made with os.MkdirAll before the page is renamed in",
		['pagePath = ".cache/board.html"'] = `the board page in the main checkout, {RENAMED}`,
	},
	["z-nile/go/internal/cmd/board/facts.go"] = {
		['home := filepath.Join(dir, ".cache", "dispatch")'] = "c0118: the board reads the dispatcher's run state (state.json, questions.md) to show it on a card; nothing is written",
	},
	["z-nile/go/internal/cmd/check/staged.go"] = {
		['scratch := filepath.Join(repo, ".cache", "zn-lune-setup")'] = "f0618: an ignored folder inside promote-check's throwaway clone (under TMPDIR), where lune setup runs and writes its .luaurc; removed with the clone, never in a checkout",
	},
	["z-nile/go/internal/cmd/cli/env.go"] = {
		['badErr := fmt.Errorf("zn: ZN_SPEC_TRACE entry %s is not a .cache/spec-trace/<name> directory by its physical path", entry)'] = "c0441: refusal message naming the required .cache/spec-trace/<name> physical path",
		['specTraceMarker   = "/.cache/spec-trace/"'] = "c0441: prefix marker validated against each ZN_SPEC_TRACE entry's physical path (a trace is written only under .cache/spec-trace/<leaf>)",
	},
	["z-nile/go/internal/cmd/deliveryutil/donetree.go"] = {
		["var cacheDirRe = regexp.MustCompile(`\\.cache/([A-Za-z0-9_-]+)`)"] = "c0613/R0319 F6: regex matching .cache/<dir> in spec texts to detect fixture-folder collisions; writes nothing",
	},
	["z-nile/go/internal/cmd/deliveryutil/recording.go"] = {
		['bufPath := filepath.Join(top, ".cache", "measure.tsv")'] = "the checkout's measure buffer, read and folded into a ticket's spend; appended with O_APPEND|O_NOFOLLOW (spendutil)",
		['const FocusFile = ".cache/tracker-focus"'] = `the focus file, {RENAMED}`,
	},
	["z-nile/go/internal/cmd/doctor/doctor.go"] = {
		['if idx := strings.Index(cwd, "/.cache/"); idx >= 0 {'] = "a prefix compared with a CLI's real path (only a fake under .cache starts inside a check); nothing is written",
		['return cwd + ".cache/"'] = "the same prefix; nothing is written",
		['return cwd[:idx+len("/.cache/")]'] = "the same prefix; nothing is written",
		['return fmt.Sprintf("refusing to start %s: inside a check run only a CLI under this checkout\'s .cache may start (found %s)", name, bin)'] = "a message",
	},
	["z-nile/go/internal/cmd/done/train.go"] = {
		['bin = filepath.Join(mainRoot, ".cache", "bin", "znlive")'] = "f0619: the live layer's binary in the main checkout, only run (zn done's train calls): gobuild.sh builds it",
	},
	["z-nile/go/internal/cmd/dream/dream.go"] = {
		['fmt.Fprintf(e.Stdout, "dream: wrote .cache/dream/%s.md and committed dream-log:%s (%d lesson, %d taste, %d dead, %d pairs, %d eval%s)\\n",'] = "f0533, f0725: stdout message naming the dream report under .cache/dream/ and dream-log commit; writes nothing",
		['p := filepath.Join(r.root, ".cache", "dream", date+".md")'] = "f0533: dream's dated report under .cache/dream/, replaced atomically via fsx.ReplaceFile",
		['return skip("the work folder " + phys + " is outside this checkout\'s .cache in a check run")'] = "f0533: check-run skip message; writes nothing",
		['work := filepath.Join(home, ".cache", "zn", "dream-work")'] = "f0533: external work folder for dream's bounded doc-audit model step; temp subdirs removed on return",
	},
	["z-nile/go/internal/cmd/dream/schedule.go"] = {
		['func (s Schedule) logPath() string { return filepath.Join(s.Main, ".cache", "dream", "schedule.log") }'] = "f0533: schedule log path written into the launchd plist or cron line; writes nothing directly",
		['return "", "", 0, fmt.Errorf("refusing to run %s inside a check run: only one under this checkout\'s .cache may start (found %s)", name, phys)'] = "f0533: check-run refusal message; writes nothing",
	},
	["z-nile/go/internal/cmd/eval/eval.go"] = {
		["ZN_EVAL_WORK_ROOT  override the trial work root (default: $HOME/.cache/zn/eval-work/)"] = "f0529: usage text naming the default external eval work root; writes nothing",
		["optimize logs to .cache/evals/<target>/optimize-<date>.md and offers branch eval-optimize/<target>-<stamp> (never pushes)."] = "f0629: usage text naming the optimize log path under .cache/evals/; writes nothing (OpenOptimizeFiles enforces O_NOFOLLOW)",
		['workRoot = filepath.Join(home, ".cache", "zn", "eval-work")'] = "f0529: default external eval work root under $HOME/.cache/zn/eval-work; RunCases refuses non-empty unmarked roots and manages per-run locked folders",
	},
	["z-nile/go/internal/cmd/focus/focus.go"] = {
		['cacheDir := filepath.Join(e.RepoRoot, ".cache")'] = `the folder itself (os.MkdirAll of an existing folder writes nothing); the focus file in it is {RENAMED}`,
	},
	["z-nile/go/internal/cmd/guardutil/mainfence.go"] = {
		['if strings.HasSuffix(clean, "/.cache/dispatch") {'] = "d0738: suffix match deriving main checkout root from ZN_DISPATCH_HOME; writes nothing",
		['return ResolveExistingPrefix(strings.TrimSuffix(clean, "/.cache/dispatch"))'] = "d0738: strips /.cache/dispatch suffix to resolve main checkout root; writes nothing",
		['if idx := strings.Index(dd, "/.cache/dispatch/"); idx >= 0 {'] = "d0738: prefix match deriving main checkout root from ZN_DISPATCH_DIR; writes nothing",
	},
	["z-nile/go/internal/cmd/gostatus/load.go"] = {
		['if name == ".cache" || name == ".git" || name == ".worktree" {'] = "skips .cache when walking the tree; writes nothing",
	},
	["z-nile/go/internal/cmd/hook/poststeps.go"] = {
		['znlive = filepath.Join(mainDir, ".cache", "bin", "znlive")'] = "the live layer's binary in the session's main checkout, only run (f0526, c0611): gobuild.sh builds it",
	},
	["z-nile/go/internal/cmd/idea/cmd.go"] = {
		['driven, err := driveAndRecord(spec, filepath.Join(s.env.RepoRoot, ".cache", "idea-run", s.id, phase))'] = "the idea stage's supervisor state for the primary attempt (pid, stdin, stop, measure); gitignored under this checkout's .cache, written by the runner the same way a dispatch step's state dir is",
		['fbDriven, derr := driveAndRecord(fb, filepath.Join(s.env.RepoRoot, ".cache", "idea-run", s.id, phase+"-"+fb.CLI))'] = "f0612: isolated supervisor state for a quota-fallback idea attempt under this checkout's .cache",
	},
	["z-nile/go/internal/cmd/idutil/apply.go"] = {
		['if _, _, code, err := cli.GitRun(ctx, root, env, "check-ignore", "--quiet", "--", ".cache"); err == nil && code == 0 {'] = "asks git whether .cache is ignored; writes nothing",
		['var ownWork = []string{"--", ".", ":(exclude).cache"}'] = "a git pathspec leaving .cache out; writes nothing",
	},
	["z-nile/go/internal/cmd/livefacts/jsoncompat.go"] = {
		['return filepath.Join(root, ".cache", "live")'] = "the live layer's state folder, read for its facts; nothing is written",
	},
	["z-nile/go/internal/cmd/metrics/metrics.go"] = {
		["m.cachedRows[issue.ID] = rows"] = "a field name (cachedRows), not a path",
		["rows, ok := m.cachedRows[issue.ID]"] = "a field name (cachedRows), not a path",
	},
	["z-nile/go/internal/cmd/model/autospend.go"] = {
		['logPath := filepath.Join(mainDir, ".cache", "dispatch", id, "filed.log")'] = `a dispatched step's filed log in the main checkout's dispatcher state, {RENAMED}`,
	},
	["z-nile/go/internal/cmd/model/model.go"] = {
		['memo := wtDir + "/.cache/tracker-claim-" + targetID'] = "f0459: a read of the claim file a dispatched z-design or z-raft step's worktree holds; nothing is written",
	},
	["z-nile/go/internal/cmd/model/modelguard.go"] = {
		['bufPath := filepath.Join(env.RepoRoot, ".cache", "measure.tsv")'] = "the checkout's measure buffer, only read",
	},
	["z-nile/go/internal/cmd/query/frontcache.go"] = {
		['znDir = filepath.Join(dir, ".cache", "zn")'] = "c0611: stat-validated list frontmatter cache (.cache/zn/list-front.v1); verifies .cache and .cache/zn are plain directories, never follows links, and writes atomically via O_CREAT|O_EXCL|O_NOFOLLOW + rename(2)",
	},
	["z-nile/go/internal/cmd/run/measure.go"] = {
		['cacheDir := filepath.Join(root, ".cache")'] = "the folder itself, made with os.Mkdir (never through a link) before the buffer line is appended with O_APPEND|O_NOFOLLOW",
		['data, err := os.ReadFile(filepath.Join(root, ".cache", "tracker-focus"))'] = "a read of the focus file; nothing is written",
	},
	["z-nile/go/internal/cmd/specs/specs.go"] = {
		['results := filepath.Join(home, ".cache", fmt.Sprintf("spec-results-%d.json", os.Getpid()))'] = "the run's results file, named for the orchestrator's pid; the runner (inside the jail) writes it, this reads and removes it (c0165)",
		['cacheDir := filepath.Join(filepath.Clean(home), ".cache")'] = "checks whether --out sits under a cache subdirectory so swept sibling result files can be restored after a passing run",
	},
	["z-nile/go/internal/cmd/spend/spend.go"] = {
		['fmt.Fprintf(e.Stderr, "spend: the row is committed, but .cache/measure.tsv was not updated: %v\\n", berr)'] = "a message",
	},
	["z-nile/go/internal/cmd/spendutil/costrow.go"] = {
		['cacheDir := filepath.Join(root, ".cache")'] = "the folder itself, made with os.MkdirAll before the buffer is appended with O_APPEND|O_NOFOLLOW",
		['return filepath.Join(root, ".cache", "measure.tsv")'] = "the checkout's measure buffer; gitignored, appended with O_APPEND|O_NOFOLLOW by a gate, a spec run or ./zn run, and folded into a ticket only by commit, spend, done or land",
	},
	["z-nile/go/internal/cmd/spendutil/dispatchpending.go"] = {
		['return filepath.Join(mainRoot, ".cache", "dispatch")'] = "the dispatcher's run state in the main checkout (c0117), read for the pending spend; nothing is written",
	},
	["z-nile/go/internal/cmd/spendutil/history.go"] = {
		['cachePath = filepath.Join(dir, ".cache", "tracker-doneday.json")'] = `the day each item reached origin/main (f0453), read back while origin/main is unmoved and {RENAMED}`,
		['cachePath = filepath.Join(dir, ".cache", "tracker-history.json")'] = `parsed git history for the current HEAD, read back on the next build and {RENAMED}`,
		['if guardutil.IsDir(filepath.Join(dir, ".cache")) {'] = "a read: whether the folder exists; nothing is made",
	},
	["z-nile/go/internal/cmd/start/start.go"] = {
		['cacheDir := filepath.Join(e.RepoRoot, ".cache")'] = `the folder itself (os.MkdirAll of an existing folder writes nothing); the claim file in it is {RENAMED}`,
	},
	["z-nile/go/internal/cmd/stateutil/claims.go"] = {
		['return ".cache/tracker-claim-" + id'] = `the claim file, {RENAMED}`,
	},
	["z-nile/go/internal/cmd/stateutil/render.go"] = {
		["board [--out PATH] [-O]                       write the tracker as one HTML page (default .cache/board.html)"] = "usage text",
		["watch-kick [--wait S] [--start S] [--limit S]    start watch-net after a merge or landing; returns once it has its worktree, or says why not (log: .cache/watch-net/)"] = "usage text: the net's log folder",
		["publish an item's stage (.cache/plumbing/<id>/) on origin/main: merge-tree"] = "f0618: usage text naming the stage folder",
		["stage <id> [--kind capture|prep|raft]         open (or reuse) an item's worktree-free stage, .cache/plumbing/<id>/"] = "f0618: usage text naming the stage folder",
	},
	["z-nile/go/internal/cmd/stateutil/stophelper.go"] = {
		['cacheDir := filepath.Join(mainRoot, ".cache")'] = "d0740: the main checkout's folder itself before main-sync.lock is opened via proc.AcquireLock (checkLockParentDir refuses symlinks, O_NOFOLLOW exclusive flock)",
	},
	["z-nile/go/internal/cmd/staticcache/staticcache.go"] = {
		['resolved = ".cache/globalTypes.d.luau"'] = "c0614: read-only SHA-256 hash of the downloaded globalTypes definitions; writes nothing",
	},
	["z-nile/go/internal/cmd/sync/sync.go"] = {
		['cacheDir := filepath.Join(mainRoot, ".cache")'] = "c0609: the main checkout's folder itself before sync-board.lock is opened O_RDWR|O_CREAT|O_NOFOLLOW with a non-blocking flock",
	},
	["z-nile/go/internal/cmd/watchtrace/watchtrace.go"] = {
		['traceRel = ".cache/spec-trace-out.tsv" // from z-nile/'] = "c0441: trace output written by tests/run --trace-out via speccache.writeFileAtomic (symlink-safe rename), read and removed by watch-trace",
	},
	["z-nile/go/internal/cmd/work/carriers.go"] = {
		['return filepath.Join(mainRoot, ".cache", "work", "carriers.tsv")'] = `f0399: who last asked work next for each item, in the main checkout; gitignored, {RENAMED}`,
	},
	["z-nile/go/internal/cmd/work/livecall.go"] = {
		['bin = filepath.Join(root, ".cache", "bin", "znlive")'] = "the live layer's binary (f0424), only run, never written: gobuild.sh builds it",
	},
	["z-nile/go/internal/cmd/work/workrun.go"] = {
		['stateDir := filepath.Join(c.env.RepoRoot, ".cache", "work-run", workerID)'] = "f0420: per-worker runtime state folder passed to modelstep.Drive after symlink check",
	},
	["z-nile/go/internal/dispatch/prompt.go"] = {
		[ [=[stage := "the stage its command opens under `.cache/plumbing/<id>/` (`zn idea <id>` or `zn stage <id>` for an issue, `zn new raft` prints a raft's)"]=] ] = "f0618: prompt text naming where a staged step works; writes nothing",
	},
	["z-nile/go/internal/dispatch/writejail.go"] = {
		['cacheDirName = ".cache"'] = "d0739: directory-name constant used to build SBPL rules and check forbidden main paths; writes nothing",
	},
	["z-nile/go/internal/cmd/dispatch/step.go"] = {
		['znliveBin := filepath.Join(r.main, ".cache", "bin", "znlive")'] = "d0739: read-only path to the live layer binary in the main checkout for pool pre-warming; gobuild.sh builds it atomically",
	},
	["z-nile/go/internal/eval/report.go"] = {
		['cacheDir := filepath.Join(repoRoot, ".cache")'] = `f0529: report folder checked with checkNoSymlink on .cache, .cache/evals, .cache/evals/<target> and .cache/evals/<target>/runs; run folder created with os.Mkdir and report files {RENAMED}`,
	},
	["z-nile/go/internal/handoff/handoff.go"] = {
		['var NoteMarkers = [3]string{"escalation.md", "-discarded-", ".cache/discarded"}'] = "f0627: AST string-literal markers checked by WriterProblems; pure package, writes nothing",
	},
	["z-nile/go/internal/host/front.go"] = {
		['func (t *Tracker) HooksDir() string { return filepath.Join(t.Dir, ".cache", "nohooks") }'] = "f0428: an empty folder the host's git calls use for hooks, made by plainFolders after a link check",
		['if err := plainFolders(t.Dir, ReasonWorktree, "Remove the link (zn makes the folder itself), then run the command again.", ".worktree", ".worktree/"+standingName, ".cache", ".cache/nohooks"); err != nil {'] = "f0428: plainFolders refuses a link or a file at each folder, then makes the plain folder",
		['if err := plainFolders(t.Work, ReasonWorktree, "Remove the link (the engine makes the folder itself), then run the command again.", ".cache"); err != nil {'] = "f0428: plainFolders refuses a link or a file at .cache, then makes the plain folder",
		['var ownedNames = []string{"zn", ".luaurc", ".config.luau", ".lune", "lune", ".models.toml", "scripts", ".cache", ".worktree"}'] = "names zn owns in a host checkout; writes nothing",
		['var znFoldersOnDisk = map[string]bool{".cache": true, ".worktree": true}'] = "names zn keeps on disk in a host checkout; writes nothing",
		['w, err := Open(tr.root, abs, filepath.Join(tr.root, ".cache", "nohooks"))'] = "f0428: the host's empty hooks folder, passed to Open, which refuses one outside the host's .cache",
		['w, err := Open(tr.root, t.Work, filepath.Join(tr.root, ".cache", "nohooks"))'] = "f0428: the host's empty hooks folder, passed to Open, which refuses one outside the host's .cache",
	},
	["z-nile/go/internal/host/host.go"] = {
		['cache, err := resolve(filepath.Join(r.root, ".cache"))'] = "f0428: resolves the host's .cache to check the hooks folder lies inside it; writes nothing",
		['return nil, fmt.Errorf("host: hooks folder %q is not inside %q (the host\'s ignored .cache folder)", hooksDir, filepath.Join(r.root, ".cache"))'] = "a message",
	},
	["z-nile/go/internal/host/init.go"] = {
		["Gitignore bool      // hide .tracker, .worktree and .cache in the host's tracked .gitignore instead of its info/exclude"] = "a field's comment",
		['hostRepo, err := Open(root, root, filepath.Join(root, ".cache", "nohooks"))'] = "f0428: the host's empty hooks folder, passed to Open, which refuses one outside the host's .cache",
		['hostRepo, err := openWithEnv(root, root, filepath.Join(root, ".cache", "nohooks"), o.Env)'] = "f0428/f0670: the host's empty hooks folder, passed to openWithEnv, which refuses one outside the host's .cache",
		['return openWithEnv(dir, dir, filepath.Join(dir, ".cache", "nohooks"), env)'] = "f0428/f0670: the host's empty hooks folder, passed to openWithEnv, which refuses one outside the host's .cache",
		['var znFolders = []string{".trackers/", ".worktree/", ".cache/"}'] = "ignore lines zn writes for a host; names, not paths it writes under",
		['{".gitignore", "# machine-local state zn keeps in this checkout\\n.cache/\\nprompt.md\\n.worktree/\\n"},'] = "the text of a new host's .gitignore; names, not a path written under .cache",
	},
	["z-nile/go/internal/host/unusual.go"] = {
		['ReasonTracked     Reason = "tracked-zn-folder" // the host already tracks a path under .tracker, .worktree or .cache'] = "a constant's comment",
		['for _, zn := range []string{".trackers", ".worktree", ".cache"} {'] = "names zn checks a base does not track; writes nothing",
		['out, err = r.git("ls-files", "-z", "--", spec+".trackers", spec+".worktree", spec+".cache")'] = "a git ls-files pathspec; writes nothing",
		['return unusual(ReasonTracked, "the base %q tracks %q: zn keeps .trackers, .worktree and .cache out of the host, so no branch can start from it", rev, name)'] = "a message",
		['return unusual(ReasonTracked, "the host already tracks %q: zn keeps .trackers, .worktree and .cache out of the host, so it cannot work here", p)'] = "a message",
	},
	["z-nile/go/internal/livecmd/appd.go"] = {
		['h.BoardPath = filepath.Join(repo, ".cache", "board.html")'] = "f0432: path for GET /board, read only with O_NOFOLLOW + regular file + nlink == 1 + size cap; writes nothing",
		['dispatchDir = filepath.Join(repo, ".cache", "dispatch")'] = "f0566: wires read-only dispatch trail.log directory into web.Handler for GET /api/trail/<id>; writes nothing",
	},
	["z-nile/go/internal/livecmd/opts.go"] = {
		['fs.BoolVar(&o.board, "board", false, "app: return the /board URL serving .cache/board.html")'] = "f0432: flag help text; writes nothing",
	},
	["z-nile/go/internal/cmd/talk/context.go"] = {
		['return filepath.Join(repoRoot, ".cache", "live")'] = "f0432: default live state dir fallback for zn talk; ensures 0700 non-symlink talk subdir before writing 0600 context pack",
	},
	["z-nile/go/internal/web/web.go"] = {
		["BoardPath      string        // local board HTML path (<canonicalRepo>/.cache/board.html) for GET /board"] = "f0432: struct field doc comment; writes nothing",
	},
	["z-nile/go/internal/livecmd/serve.go"] = {
		["root = filepath.Dir(filepath.Dir(real)) // the default state folder is <root>/.cache/live"] = "a comment after code; the line computes a root from a real path and writes nothing",
	},
	["z-nile/go/internal/cmd/guardutil/modelpreflight_cache.go"] = {
		['return filepath.Join(strings.TrimRight(home, "/"), ".cache", "zn", "model-preflight")'] = "c0754: user model-preflight cache dir under HOME/.cache/zn/model-preflight; verified symlink-safe and written atomically via fsx.ReplaceFile",
	},
	["z-nile/go/internal/gocache/gocache.go"] = {
		['return filepath.Join(filepath.Clean(v), ".cache", "zn", "go-build"), nil'] = "d0760: user cache dir under HOME/.cache/zn/go-build matching z-nile/lib/goenv.sh; Prune validates non-symlinked dir and entries with Lstat and O_NOFOLLOW",
	},
	["z-nile/go/internal/gocache/testcache.go"] = {
		['return filepath.Join(filepath.Clean(v), ".cache", "zn", "go-test-pass"), true'] = "d0887: user per-package Go test pass cache dir under HOME/.cache/zn/go-test-pass; CheckSafeCacheDir/ReadTestReceipt/WriteTestReceipt refuse symlinks via Lstat and O_NOFOLLOW and write atomically via O_CREATE|O_EXCL|O_NOFOLLOW + rename(2)",
		['if d.IsDir() && (name == ".git" || name == ".cache" || name == ".worktree") {'] = "d0887: skips .cache when walking watched repository folders; read-only, writes nothing",
	},
	["z-nile/go/internal/plumbing/meta.go"] = {
		['StageDirRel = ".cache/plumbing"'] = "f0618: the stages' folder under the main checkout's .cache, kept by the sweep (plumbing is a preserved name); EnsureStage writes an item's own files there, never a fixture",
	},
	["z-nile/go/internal/proofcache/proofcache.go"] = {
		['fb := filepath.Join(mainRoot, ".cache", "globalTypes.d.luau")'] = "c0613: read-only linked-worktree fallback SHA-256 hash of the main checkout's globalTypes definitions; writes nothing",
		['if defsPath == "" || defsPath == ".cache/globalTypes.d.luau" {'] = "c0613: default globalTypes path check before the linked-worktree main fallback; writes nothing",
		['if f == ".cache" || strings.HasPrefix(f, ".cache/") || strings.Contains(f, "/.cache/") ||'] = "c0613: exclusion predicate matching .cache paths; writes nothing",
		['resolved = ".cache/globalTypes.d.luau"'] = "c0613: read-only SHA-256 hash of the downloaded globalTypes definitions; writes nothing",
		['return home + "/.cache/zn/proofs"'] = "c0613: user proof cache dir under HOME/.cache/zn/proofs; verified symlink-safe and written atomically via O_CREAT|O_EXCL|O_NOFOLLOW + rename(2)",
	},
	["z-nile/go/internal/setup/setup.go"] = {
		['p := filepath.Join(root, ".cache", "zn", "seen-models.json")'] = "the models a setup has seen, in the checkout's .cache/zn; written to a temporary file beside it and renamed in",
		['r, err := host.Open(root, root, filepath.Join(root, ".cache", "nohooks"))'] = "f0428: the host's empty hooks folder, passed to Open, which refuses one outside the host's .cache",
		['r, err := host.Open(trDir, trDir, filepath.Join(trDir, ".cache", "nohooks"))'] = "f0428: the tracker checkout's empty hooks folder, passed to Open, which refuses one outside its .cache",
		['var inRepoIgnoreLines = []string{".worktree/", ".cache/", "/.trackers/*/rafts/active/*/prompt.md"}'] = "ignore lines setup writes; names, not paths it writes under",
	},
	["z-nile/go/internal/questions/files.go"] = {
		['dispDir := filepath.Join(root, ".cache", "dispatch")'] = "f0482: discovers top-level and one-level-nested dispatch questions.md files under the main checkout's dispatcher state; read-only discovery, writes nothing",
	},
	["z-nile/go/internal/staticcache/staticcache.go"] = {
		['return clean + "/.cache/zn/static-pass"'] = "c0614: user cache dir under HOME/.cache/zn/static-pass; verified symlink-safe and written atomically via O_CREAT|O_EXCL|O_NOFOLLOW + rename(2)",
		['return path == ".cache" || strings.HasPrefix(path, ".cache/") || strings.HasSuffix(path, "/.cache") ||'] = "c0614: exclusion predicate matching .cache paths; writes nothing",
		['strings.Contains(path, "/.cache/") || path == ".worktree" || strings.HasPrefix(path, ".worktree/")'] = "c0614: exclusion predicate matching a /.cache/ component; writes nothing",
	},
	["z-nile/go/internal/dream/audit.go"] = {
		['if s == ".cache" {'] = "f0533: skips .cache paths in dead-ref audit; writes nothing",
	},
	["z-nile/go/internal/taste/taste.go"] = {
		['return filepath.Join(mainRoot, ".cache", CandidatesFile)'] = "f0531: taste-candidates.md under main checkout .cache; CheckCandidatesPath uses Lstat and AppendCandidate uses O_CREATE|O_EXCL / O_APPEND",
	},
	["z-nile/go/internal/testpool/pool.go"] = {
		['cacheDir := filepath.Join(cwd, ".cache")'] = "f0616: the jailed pool worker's own .cache, whose top-level links it unlinks and whose gh-none folder it makes; nothing is written through a link",
		['directTmp = filepath.Join(cwd, ".cache", ".tmp", "pickman-run.XXXXXX")'] = "c0194: socket-room comparison path for the direct runner folder; writes nothing",
	},
	["z-nile/go/internal/tmp/jail.go"] = {
		['cache := filepath.Join(dir, ".cache")'] = "c0194: plain-dir checked before ensuring a clone's .cache directory; refuses symlinks",
		['c := filepath.Join(ownerDir, ".cache")'] = "c0194: path collected for JailProfile after ensureCacheDir verifies plain directory; writes nothing",
		['return JailPlan{}, fmt.Errorf("%s is not a direct child of a .cache/.tmp folder", tree)'] = "c0194: refusal message; writes nothing",
	},
	["z-nile/go/internal/tmp/rules.go"] = {
		['Rel = ".cache/.tmp"'] = "c0194: constant naming the temp root; writes nothing",
		['if filepath.Base(parent) != ".tmp" || filepath.Base(filepath.Dir(parent)) != ".cache" {'] = "c0194: pure direct-child check; writes nothing",
	},
	["z-nile/go/internal/tmp/tmp.go"] = {
		['cache := filepath.Join(base, ".cache")'] = "c0194: plain-dir checked via ensurePlainDir or Lstat before creating/sweeping .tmp; refuses symlinks",
		['if parts[i] == ".tmp" && parts[i-1] == ".cache" {'] = "c0194: pure ancestor lookup; writes nothing",
		['return "", fmt.Errorf("%s is not a direct child of a .cache/.tmp folder", tree)'] = "c0194: refusal message; writes nothing",
		['return fmt.Errorf("%s is not a direct child of a .cache/.tmp folder", tree)'] = "c0194: refusal message; writes nothing",
	},
	["z-nile/go/internal/cmd/tmp/tmp.go"] = {
		["new <kind> [--owner <pid>] [--dir <dir>]         create a fresh tree under .cache/.tmp"] = "c0194: usage text; writes nothing",
		["root [--dir <dir>]                               ensure .cache/.tmp and print its path"] = "c0194: usage text; writes nothing",
		['if parts[i] == ".tmp" && parts[i-1] == ".cache" {'] = "c0194: pure ancestor lookup; writes nothing",
	},
	["z-nile/go/internal/cmd/tributarydesc/tributarydesc.go"] = {
		["Cached:        r.cached,"] = "f0750: a field name (r.cached), not a path",
		["fmt.Fprint(e.Stdout, td.FormatText(r.entry, r.cached))"] = "f0750: a field name (r.cached), not a path",
	},
	["z-nile/go/internal/tributarydesc/tributarydesc.go"] = {
		['const CacheDirRel = ".cache/tributary-descriptions"'] = "f0750: constant naming the local tributary description cache folder; internal/cmd/tributarydesc refuses symlinks via Lstat and writes atomically via fsx.ReplaceFile",
	},
	["z-nile/lib/tmp.sh"] = {
		["*/.cache/.tmp | */.cache/.tmp/*)"] = "c0194: pattern matching TMPDIR inside .cache/.tmp; writes nothing",
		["*/.cache/.tmp)"] = "c0194: pattern matching TMPDIR equal to .cache/.tmp; writes nothing",
		['base="${cand%%/.cache/.tmp/*}/.cache/.tmp"'] = "c0194: extracts .cache/.tmp prefix before checking every segment for symlinks; writes nothing",
		['cache="$top/.cache"'] = "c0194: checked with _pickman_tmp_refuse_link before mkdir; refuses symlinks",
	},
	["z-nile/setup.sh"] = {
		["mkdir -p .cache/.tmp"] = "c0194: bootstrap creates .cache/.tmp before Go/zn exists",
		["tmp=$(mktemp -d .cache/.tmp/rokit.XXXXXX)"] = "c0194: temporary rokit download folder under .cache/.tmp, removed right after install",
	},
	["scripts/hooks/session-tmp.sh"] = {
		['expected="$proj/.cache/.tmp"'] = "c0194: validates zn tmp root output; writes nothing",
		['if [ -z "$phys_proj" ] || [ "$tmp_root" != "$phys_proj/.cache/.tmp" ]; then'] = "c0194: validates zn tmp root output against physical path; writes nothing",
	},
	["z-nile/go/internal/testpool/types.go"] = {
		['"GH_CONFIG_DIR="+filepath.Join(here, ".cache", "gh-none"),'] = "f0616: a path in the jailed worker's environment (fence.sh's empty gh configuration); writes nothing",
		['ceilingCaches = append(ceilingCaches, stripTrailingSlash(d)+"/.cache")'] = "f0616: a path in GIT_CEILING_DIRECTORIES; writes nothing",
		['ceilingCaches = append(ceilingCaches, stripTrailingSlash(opts.Here)+"/.cache")'] = "f0616: a path in GIT_CEILING_DIRECTORIES; writes nothing",
	},
	["z-nile/go/internal/watchmap/vacuous.go"] = {
		['if seg == ".cache" {'] = "skips .cache when walking specs; writes nothing",
	},
	["z-nile/go/internal/watchmap/watch.go"] = {
		['func FilesDir(main string) string { return main + "/.cache/watch-net" }'] = "d0383: the net's files folder in the main checkout (a path the kick and the net write under; the fence guards it)",
	},
	["z-nile/go/internal/where/where.go"] = {
		['b, err2 := RealPath(filepath.Join(root, ".cache", "live"))'] = "the live layer's state folder, resolved to compare; nothing is written",
		['return filepath.Join(main, ".cache", "live"), nil'] = "the live layer's state folder in the main checkout; the live daemon writes its files there",
	},
	["z-nile/go/internal/znguards/architecture.go"] = {
		['if name == ".tracker" || name == ".trackers" || name == ".cache" {'] = "c0720: skips .cache when walking Luau files for --!strict; writes nothing",
	},
	["z-nile/go/internal/znguards/cachepaths.go"] = {
		['if !strings.Contains(line, ".cache") {'] = "c0720: verifies every ALLOWED entry names .cache; writes nothing",
		['if skip[rel] || name == ".cache" {'] = "c0720: skips .cache when walking files to scan; writes nothing",
		['if strings.Contains(line, ".cache") && !isCacheCommentLine(line) {'] = "c0720: matches non-comment lines naming .cache; writes nothing",
		['problems = append(problems, fmt.Sprintf("%s: ALLOWED entry does not name .cache: %s", path, line))'] = "c0720: refusal message; writes nothing",
	},
	["z-nile/go/internal/znguards/repofence.go"] = {
		['cache="$2/.cache"'] = "c0720: inside a throwaway TMPDIR git fixture script probing fence.sh; never touches a checkout",
		['echo "git rev-parse succeeded below .cache"; exit 1'] = "c0720: failure message inside live fence.sh probe script; writes nothing",
		['echo "git rev-parse succeeded inside .cache"; exit 1'] = "c0720: failure message inside live fence.sh probe script; writes nothing",
		['if (skip != nil && skip[rel]) || name == ".cache" {'] = "c0720: skips .cache when walking files for repo-fence; writes nothing",
	},
	["z-nile/go/internal/znguards/scanningloops.go"] = {
		['if skip[rel] || name == ".cache" {'] = "c0720: skips .cache when walking Luau files for scanning-loops; writes nothing",
	},
}

cachepaths.ALLOWED = ALLOWED

export type ExternalDir = { file: string, why: string }

-- File-anchored .cache/<dir> runtime/harness folders outside cachepaths.ALLOWED (tests/ is in cachepaths.SKIP, and a
-- folder a Go file names only through a variable has no reviewed line of its own). Acceptance specs verify each
-- backing file exists and still contains its folder token.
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
		file = "z-nile/go/internal/assets/extract.go",
		why = "the standalone Go zn's per-user asset cache ($HOME/.cache/zn/<asset-id>, joined from a variable in extract.go, so no reviewed line names it)",
	},
} :: { [string]: ExternalDir }

-- Extensionless top-level files listed in cachepaths.ALLOWED that are mutable files, never shared runtime folders.
cachepaths.TOP_FILES = { ["tracker-focus"] = true } :: { [string]: boolean }

local CACHE_DIR_PAT = "%." .. "cache/([%w_%-]+)()"
-- Go's form of the same path (c0524): filepath.Join(..., ".cache", "<dir>"), the folder as its own quoted argument
local GO_CACHE_DIR_PAT = '"%.' .. 'cache",%s*"([%w_%-]+)"()'
-- what may follow a Go folder argument: the next argument or the call's end
local GO_DELIM: { [string]: boolean } = { [","] = true, [")"] = true }
local DIR_DELIM: { [string]: boolean } =
	{ [""] = true, ["/"] = true, ['"'] = true, ["'"] = true, ["`"] = true, [" "] = true, [")"] = true }

-- Derives the set of exempt .cache/<dir> runtime folders from an `allowed` table (pure over `allowed`) plus
-- cachepaths.EXTERNAL_DIRS. Scans only the reviewed source lines (keys of allowed[path], never reason strings) and
-- accepts a token only when followed by `/` or a closing delimiter (rejecting `.`, `{`, `$`, `%`, etc.), not ending
-- with `-` or `_`, and not listed in cachepaths.TOP_FILES. A Go line's `filepath.Join(..., ".cache", "<dir>")`
-- (GO_CACHE_DIR_PAT) names <dir> as a whole argument: it counts when the next argument or the call's end follows.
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
			for dir, stop in string.gmatch(line, GO_CACHE_DIR_PAT) do
				local idx = tonumber(stop) :: number
				local after = string.match(string.sub(line, idx), "^%s*(.)") or ""
				local tail = string.sub(dir, -1)
				if GO_DELIM[after] and tail ~= "-" and tail ~= "_" and not cachepaths.TOP_FILES[dir] then
					out[dir] = true
				end
			end
		end
	end
	return out
end

cachepaths.SHARED_BY_DESIGN = cachepaths.sharedDirs(ALLOWED)

return cachepaths
