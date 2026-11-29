# Apply experiments/prototype.patch to a scratch worktree, copy the acceptance folder in, then run this from its z-nile/:
# f0459 prep's mutation check: each row's mutant applied to the prototype, its spec run, the named case must fail on an
# assertion (not a load or syntax error). Restores every file after each run. Run from the prototype's z-nile/.
import subprocess, sys, json

A = '.tracker/issues/f0459/acceptance/'
E = 'engine/'
MUTANTS = [
    ('M1 agyModel takes the first model step', E + 'sessions.luau', 'for i = #lines, 1, -1 do', 'for i = 1, #lines do',
     'agy-session', 'the model of a session is the model of the last finished model step'),
    ('M2 cache reads counted', E + 'sessions.luau', 'then step.output_tokens else 0',
     'then step.output_tokens + (step.cache_read_tokens or 0) else 0', 'agy-session', 'tokens are input + output'),
    ('M3 span edges compared as text', E + 'sessions.luau', 'at >= math.floor(since) and at <= upto',
     'step.created_at >= sinceIso and step.created_at <= untilIso', 'agy-session', "whole-second stamp"),
    ('M4 conversation id joined unchecked', E + 'sessionread.luau', ' or string.match(id, "^[%w%-]+$") == nil', '',
     'agy-session', 'transcript path is built'),
    ('M5 a model outside the table accepted', E + 'modelcmd.luau', 'if not table.find(held, named) then', 'if false then',
     'agy-session', 'sessionModel reads the transcript'),
    ('M6 agy not a CLI whose session is read', E + 'models.luau', 'grok = true, agy = true }', 'grok = true }',
     'agy-session', 'registration carries the transcript'),
    ('M7 the folder variable also names agy', E + 'modelcmd.luau', '{ "ANTIGRAVITY_CONVERSATION_ID", "agy" },',
     '{ "ANTIGRAVITY_CONVERSATION_ID", "agy" },\n\t{ "ANTIGRAVITY_APP_DATA_DIR", "agy" },', 'agy-session', 'alone names agy'),
    ('M8 running reads agy for any session', E + 'sessionread.luau', '\tif agy then', '\tif true then',
     'agy-session', 'running session'),
    ('M9 a dispatched step counts as an agy session', E + 'modelcmd.luau', 'and (env.ZN_DISPATCH or "") == ""', '',
     'agy-session', 'only an interactive agy session'),
    ('M10 every activity handed on', E + 'models.luau', 'and models.DISPATCH_STEP[named] ~= nil', '',
     'model-delegation', 'no dispatch step delivers'),
    ('M11 the one-model filter kept for agy', E + 'models.luau',
     'and not models.hasSubagents(cli)\n\t\tand not models.delegated(cli, activity)\n\t\tand spec.model ~= session',
     'and not models.hasSubagents(cli)\n\t\tand spec.model ~= session', 'model-delegation', 'for every activity a dispatch step delivers'),
    ('M12 waiting still names agy running a model', E + 'models.luau',
     '\t\t\tand not models.delegated(cli, activity)\n\t\t\tand #modelsIn', '\t\t\tand #modelsIn',
     'model-delegation', "capability for an agy session"),
    ('M13 no hand-off field', E + 'modelcmd.luau', 'local handOff = session ~= nil', 'local handOff = false and session ~= nil',
     'model-delegation', 'for every activity a dispatch step delivers'),
    ('M14 hand-off inside a dispatched step', E + 'modelcmd.luau', '\t\t\tand modelcmd.agySession(envNow())\n', '\n',
     'model-delegation', 'dispatched agy step on another model'),
    ('M15 a clash runs unguarded', E + 'modelguard.luau', 'return if f.clash then `{label}: {f.clash}` else nil', 'return nil',
     'modelguard', "agy's variable beside another's refuses"),
    ('M16 an unreadable transcript lets the command run', E + 'modelguard.luau',
     'if f.session == nil then\n\t\treturn `', 'if f.session == nil then\n\t\treturn nil and `', 'modelguard', 'cannot be read refuses'),
    ('M17 a dispatched step is guarded', E + 'modelguard.luau', 'if f.dispatched then\n\t\treturn nil', 'if false then\n\t\treturn nil',
     'modelguard', 'a dispatched step and a terminal run as before'),
    ('M18 the answer is judged as the review', E + 'modelguard.luau', '["commit-code-review"] = "final-answer"',
     '["commit-code-review"] = "final-review"', 'modelguard', 'each guarded command records one activity'),
    ('M19 a review file passes with no record', E + 'modelguard.luau', 'if review and f.recorded ~= nil and f.flag == f.recorded then',
     'if review and f.flag ~= nil then', 'modelguard', 'model the dispatcher recorded for it on any CLI'),
    ('M20 a review file passes on the record alone', E + 'modelguard.luau', 'if review and f.recorded ~= nil and f.flag == f.recorded then',
     'if review and f.recorded ~= nil then', 'modelguard', 'model the dispatcher recorded for it on any CLI'),
    ('M21 a modified review file counts as added', E + 'modelguard.luau', '(state == "??" or state == "A " or state == "AM")', 'true',
     'modelguard', 'review file a commit adds'),
    ('M22 a longer stem matches', E + 'modelguard.luau', 'string.sub(subject, 1, #stem + 1) == `{stem} `', 'string.sub(subject, 1, #stem) == stem',
     'modelguard', 'review file a commit adds'),
    ('M23 a code step dispatched for the issue', E + 'modelguard.luau', 'if step ~= nil and step.raft and raft', 'if step ~= nil and false and raft',
     'modelguard', 'dispatch line takes the raft'),
    ('M24 the final review dispatched in design mode', E + 'models.luau', '["final-review"] = { step = "zz-review", mode = "final"',
     '["final-review"] = { step = "zz-review", mode = "design"', 'modelguard', 'dispatch line takes the raft'),
    ('M25 the preparing refusal hides the way out', E + 'modelguard.luau', 'nothing is claimed; run {line}', 'run {line}',
     'modelguard', 'what becomes of the work'),
    ('M26 the worktree models file is judged', E + 'modelcmd.luau', 'sh.run("git", { "show", `origin/main:{rel}` })',
     'sh.run("cat", { rel })', 'guard-commands', "worktree's own .models.toml"),
    ('M27 status not guarded', E + 'main.luau', '\t\trequire("./modelcmd").guard(if store.isRaftId(id)', '\t\tlocal _ = (function(...) end)(if store.isRaftId(id)',
     'guard-commands', 'status preparing from an agy session'),
    ('M28 commit not guarded', E + 'main.luau', 'require("./modelcmd").guard(\n\t\t\tkey,', 'local _ = (function(...) end)(\n\t\t\tkey,',
     'guard-commands', "layer's commit on another model"),
    ('M29 a layer commit judged for the raft', E + 'main.luau', '\t\t\tlayerIssue or raft.id,', '\t\t\traft.id,',
     'guard-commands', "layer's commit on another model"),
    ('M30 finish not guarded', E + 'main.luau', 'require("./modelcmd").guard("finish", id)', 'local _ = (function(...) end)("finish", id)',
     'guard-commands', 'finish on another model'),
    ('M31 done not guarded', E + 'main.luau', 'require("./modelcmd").guard("done", raft.id)', 'local _ = (function(...) end)("done", raft.id)',
     'guard-commands', 'finish on another model'),
    ('M32 the step keeps the parent session', E + 'dispatcher.luau', 'env[pair[1]] = ""', 'env[pair[1]] = nil',
     'fake-agy', 'no session variable of the shell'),
    ('M33 a repeated DONE step counted twice', E + 'adapters.luau', 'acc.byMessage[key] = agyUsage(u.usage)',
     'acc.byMessage[key .. tostring(os.clock())] = agyUsage(u.usage)', 'agy-adapter', 'counts input + output'),
    ('M34 agy quota words left out', E + 'adapters.luau', '\t"exhausted your capacity",\n', '',
     'agy-adapter', 'quota'),
    ('M35 hydrogen and neon swapped', '../.models.toml', 'light = { model = "gemini-4-hydrogen-high" }\nheavy = { model = "gemini-4-hydrogen-xhigh" }\nultra',
     'light = { model = "gemini-4-neon-high" }\nheavy = { model = "gemini-4-hydrogen-xhigh" }\nultra', 'lineup', "four aliases"),
    ('M36 idea moved to light', '../.models.toml', '[activities.idea]\nmax_tokens = 300000\nall = "heavy"',
     '[activities.idea]\nmax_tokens = 300000\nall = "light"', 'lineup', 'idea stays heavy'),
    ('M37 another CLI alias moved', '../.models.toml', '[clis.kimi]\nheavy = { model = "kimi-code-k3.1-pro" }',
     '[clis.kimi]\nheavy = { model = "kimi-code-k3.1-pro" }\nlight = { model = "kimi-code-k3.1-pro" }', 'lineup', "no other CLI"),
    ('M38 the variable left in the runner', 'tests/lib/fence.luau', '\t"ANTIGRAVITY_CONVERSATION_ID",\n\t"ANTIGRAVITY_APP_DATA_DIR",\n',
     '\t"ANTIGRAVITY_CONVERSATION_ID",\n\t"ANTIGRAVITY_APP_DATA_DIR",\n\t"ZN_' + 'MODEL",\n', 'no-session-model-var', 'runner clears'),
    ('M39 the old z-work sentence kept', 'skills/z-work/SKILL.md', 'or the model is not yours and the line does not end `run=dispatch`,',
     'or the model is not yours,', 'delegation-docs', "z-work's step 3"),
    ('M40 the daemon still names a variable', 'go/internal/live/ops.go', 'switch the session back to "+prev.Model+', 'ask the person to set a variable "+prev.Model+',
     'delegation-docs', 'daemon'),
    ('M41 trace not mapped to its writer', E + 'models.luau', 'return WRITER_OF[activity] or activity',
     'return if activity == "trace" then activity else (WRITER_OF[activity] or activity)', 'model-delegation', 'for every activity a dispatch step delivers'),
    ('M42 no hand-off for code and raft-review', E + 'modelcmd.luau', '\t\t\tand models.delegated(cli, activity)\n',
     '\t\t\tand models.delegated(cli, activity)\n\t\t\tand activity ~= "code"\n\t\t\tand activity ~= "raft-review"\n', 'model-delegation', 'for every activity a dispatch step delivers'),
    ('M43 status prepared not guarded', E + 'main.luau', 'if to == "preparing" or to == "prepared" then -- f0459',
     'if to == "preparing" then -- f0459', 'guard-commands', 'status prepared on another model'),
    ('M44 a raft\'s status keyed as an issue\'s', E + 'main.luau', 'guard(if store.isRaftId(id) then `status-raft-{to}` else `status-{to}`, id)',
     'guard(`status-{to}`, id)', 'guard-commands', "a raft's status preparing"),
    ('M45 a deliver commit not guarded', E + 'modelcmd.luau', '\tlocal env = envNow()\n\tlocal dispatched',
     '\tlocal env = envNow()\n\tif command == "commit-deliver" then\n\t\treturn\n\tend\n\tlocal dispatched', 'guard-commands', "layer's commit on another model"),
    ('M46 a layer judged at the raft\'s level only', E + 'modelcmd.luau', 'facts.also = if raftSpec then raftSpec.model else nil',
     'facts.expected = if raftSpec then raftSpec.model else nil', 'guard-commands', 'below its raft'),
    ('M47 a layer judged at its issue\'s level only', E + 'modelcmd.luau', 'facts.also = if raftSpec then raftSpec.model else nil',
     'facts.also = nil', 'guard-commands', 'below its raft'),
    ('M48 a review record judged against agy\'s table', E + 'modelguard.luau', 'if review and f.recorded ~= nil and f.flag == f.recorded then',
     'if review and f.recorded ~= nil and f.flag == f.recorded and f.recorded == f.expected then', 'guard-commands', "final review's file passes"),
    ('M49 a review file under another phase passes', E + 'modelguard.luau', 'if review and f.phase ~= "code-review" then', 'if false then',
     'guard-commands', "final review's file passes"),
    ('M50 the claim to give back is never named', E + 'modelcmd.luau', 'return `{commit}give the claim back with {back}, then `, nil, name',
     'return nil, nil, name', 'model-delegation', 'uncommitted draft'),
    ('M51 the claim named though nothing is claimed', E + 'modelcmd.luau', '\tif stamp == nil then\n\t\treturn nil, nil, name',
     '\tif false then\n\t\treturn nil, nil, name', 'model-delegation', 'another terminal claimed'),
    ('M52 a review file judged for the layer issue', E + 'main.luau', 'local layerIssue = if onLayer and reviewFile == nil then',
     'local layerIssue = if onLayer then', 'guard-commands', "final review's file passes"),
    ('M53 the give-back named whoever holds the claim', E + 'modelcmd.luau', '\tif held ~= stamp then', '\tif false then',
     'model-delegation', 'another terminal claimed'),
    ('M54 a prepared item read as claimed', E + 'modelcmd.luau', '"\\nstatus:%s*(preparing%-[%w%-]+)"', '"\\nstatus:%s*(prepar[%w%-]+)"',
     'model-delegation', 'another terminal claimed'),
    ('M55 the draft commit not named', E + 'modelcmd.luau', '\tlocal commit = if dirty', '\tlocal commit = if false',
     'model-delegation', 'uncommitted draft'),
    ('M56 a blocked hand-off still prints run=dispatch', E + 'modelcmd.luau', '\t\t\t\tdie(1, `model: {blocked}`)', '\t\t\t\tlocal _ = blocked',
     'model-delegation', 'another terminal claimed'),
    ('M57 a status-preparing raft claim named as release', E + 'modelcmd.luau', 'give it back with ./zn status {targetId} new and ask again',
     'give it back with ./zn release {targetId} and ask again', 'model-delegation', 'a raft: claimed elsewhere'),
    ('M58 another phase with no record hides the removal', E + 'modelguard.luau', '\t\tif f.recorded == nil then', '\t\tif false then',
     'modelguard', 'on the model the dispatcher recorded for it on any CLI'),
]

only = sys.argv[1:] if len(sys.argv) > 1 else None
results = []
for name, path, old, new, spec, case in MUTANTS:
    tag = name.split(' ')[0]
    if only and tag not in only:
        continue
    text = open(path).read()
    if text.count(old) != 1:
        results.append((name, 'NOT APPLIED (%d matches)' % text.count(old)))
        continue
    open(path, 'w').write(text.replace(old, new, 1))
    try:
        r = subprocess.run(['lune', 'run', 'tests/run', '--', A + spec + '.spec.luau'], capture_output=True, text=True, timeout=900)
        out = r.stdout + r.stderr
    finally:
        open(path, 'w').write(text)
    lines = out.split('\n')
    verdict = 'SURVIVED'
    for i, l in enumerate(lines):
        if l.startswith('FAIL ') and ' :: ' in l and case in l:
            nxt = lines[i + 1] if i + 1 < len(lines) else ''
            loadish = 'could not load' in l or 'error requiring' in nxt or 'syntax' in nxt.lower()
            verdict = ('KILLED (load error!)' if loadish else 'KILLED') + ': ' + nxt.strip()[-140:]
            break
    if verdict == 'SURVIVED' and 'could not load' in out:
        verdict = 'LOAD ERROR'
    results.append((name, verdict))
    print(name, '=>', verdict, flush=True)
json.dump(results, open('.cache/f0459-mutants.json', 'w'), indent=1)
