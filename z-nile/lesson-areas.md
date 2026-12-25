# Lesson areas (c0166)
# Maps lesson tags to repository-relative path prefixes or sentinels (@skill, @item).
# Core tags are always included; mode rows list skills exercised by each review mode;
# skill rows list code/test prefixes that exercise architecture and testing skills.

core: process, review, scope, sequestration

mode design: z-design, zz-review, zz-test
mode raft: z-design, z-raft, zz-review
mode final: zz-execute, zz-review, zz-test

skill zz-arch: z-nile/go, z-nile/lib, z-nile/check.sh, scripts
skill zz-test: z-nile/tests, z-nile/check.sh, z-nile/lib/ac.sh
skill pickman-arch: pickman/src
skill pickman-test: pickman/tests
skill arcade-arch: arcade/src
skill arcade-test: arcade/tests
skill portal-arch: portal/src
skill portal-test: portal/tests
skill snake-arch: snake/src
skill snake-test: snake/tests
skill invaders-arch: invaders/src
skill invaders-test: invaders/tests
skill asteroids-arch: asteroids/src
skill asteroids-test: asteroids/tests
skill artillery-arch: artillery/src
skill artillery-test: artillery/tests

acceptance: @item, z-nile/tests/acceptance
actions: @skill
actor: @skill
adapters: @skill
adoption: @skill
affected: z-nile/go/internal/cmd/affected, z-nile/go/cmd/goaffected, z-nile/check.sh
agents: @skill
api: arcade/src, arcade/tests
app: z-nile/app
approval: @item, z-nile/go/internal/cmd/approve
arcade: arcade/src, arcade/tests
assertions: @skill
atomic: @skill
audit: z-nile/go/internal/cmd/audit
authority: @skill
auto-merge: @skill
automation: @skill
background: @skill
backlog: @skill
baseline: @skill
batches: @skill
beat: @skill
beta: @skill
binding: @skill
board: z-nile/go/internal/cmd/board, z-nile/app
boundaries: @skill
bounded: scripts/hooks, z-nile/go/internal/proc
budgets: @skill
builder: @skill
cache: z-nile/go/internal/proofcache, z-nile/check.sh
caches: @skill
call-site: @skill
call-sites: @skill
capability: @skill
capture: @skill
captures: @skill
cases: @skill
catalog: @skill
check: z-nile/check.sh
check-files: @skill
check-paths: @skill
check-sh: z-nile/check.sh
checks: @skill
ci: @skill
citations: @skill
claim: @skill
claims: @skill
cli: z-nile/go/cmd/zn, z-nile/go/internal/cmd/cli
client: arcade/src, arcade/tests
coherence-review: @skill
colour: @skill
commands: @skill
compaction: @skill
concurrency: @skill
condition: @skill
config: @skill
confinement: @skill
confirmation: @skill
conflicts: @skill
consistency: @skill
consolidation: @skill
consumers: @skill
controls: pickman/src, pickman/tests
conventions: @skill
coordination: @skill
corpus: @skill
cost: @skill
counting: @skill
coverage: @skill
cpu: @skill
crash: @skill
cross-item: @skill
cross-raft: @skill
daemon: @skill
data: @skill
data-loss: @skill
datastores: pickman/src, pickman/tests
dead-code: @skill
decisions: @skill
declared-inputs: @skill
dedupe: @skill
defaults: @skill
defect: @skill
delegation: @skill
deletions: @skill
delivery: @skill
dependencies: @skill
depends-on: @skill
deploy: @skill
derive: @skill
derived-files: @skill
design: @skill
detached: @skill
detection: @skill
determinism: @skill
deviation: @skill
diff: @skill
digest: @skill
dispatch: z-nile/go/internal/cmd/dispatch, z-nile/go/internal/dispatch
dispatcher: z-nile/go/internal/cmd/dispatch, z-nile/go/internal/dispatch
docs: AGENTS.md, z-nile/skills
documents: @skill
done: @item, z-nile/go/internal/cmd/done
drift: @skill
duplication: @skill
edge-cases: @skill
edits: @skill
emergent: @skill
engine: @skill
entry-points: @skill
env: @skill
environment: @skill
environments: @skill
equivalence: @skill
escalation: @skill
escaping: @skill
evidence: @skill
examples: @skill
exceptions: @skill
exec: @skill
executability: @skill
execution-window: @skill
exemption: @skill
exemptions: @skill
exit-codes: @skill
experiments: @skill
facts: @skill
fail-closed: @skill
fail-safe: @skill
failure: @skill
failures: @skill
fallbacks: @skill
fence: z-nile/lib/fence.sh, z-nile/tests/lib/fence.luau, z-nile/go/internal/sigguard
files: @skill
filter: @skill
final-review: @skill
findings: @skill
finish: @item, z-nile/go/internal/cmd/finish
finished: @skill
fixes: @skill
fixture: z-nile/tests/lib
fixtures: z-nile/tests/lib
flags: @skill
flake: @skill
flakiness: @skill
fold: @skill
format: @skill
formats: @skill
frames: @skill
front-matter: @skill
gate: z-nile/check.sh, z-nile/lib
gate-queue: @skill
gates: z-nile/check.sh, z-nile/lib
gestures: pickman/src, pickman/tests
git: z-nile/go/internal/gitx, z-nile/lib/gitpath.sh
github: @skill
go: z-nile/go
grammar: @skill
grep: @skill
grouped: @skill
guard: z-nile/lib/fence.sh, z-nile/go/internal/sigguard, z-nile/go/internal/cmd/guardutil
guards: z-nile/lib/fence.sh, z-nile/go/internal/sigguard, z-nile/go/internal/cmd/guardutil
guesses: @item, z-nile/go/internal/cmd/guess
handlers: @skill
handshake: @skill
hangs: @skill
harvest: z-nile/go/internal/cmd/lessons, @item
hashes: @skill
headless: @skill
heartbeat: @skill
helpers: @skill
history: @skill
hooks: scripts/hooks, z-nile/lib
host: @skill
hud: pickman/src, pickman/tests
hygiene: @skill
idempotence: @skill
identity: @skill
ids: @skill
imports: @skill
in-flight: @skill
input: @skill
inputs: @skill
install: @skill
instructions: @skill
interfaces: @skill
interpolation: @skill
isolation: @skill
jail: z-nile/lib/fence.sh, z-nile/go/internal/sigguard
joint: @skill
json: @skill
kernel: @skill
land: z-nile/go/internal/cmd/land
landing: z-nile/go/internal/cmd/land, z-nile/go/internal/cmd/done
layer: @skill
layers: @skill
layout: @skill
lease: @skill
ledger: @skill
lessons: z-nile/go/internal/cmd/lessons, z-nile/lesson-areas.md
library: arcade/src, arcade/tests
lifecycle: @skill
limit: @skill
limited-view: @skill
limits: @skill
links: @skill
lint: @skill
listings: @skill
live: z-nile/go/internal/cmd/live, z-nile/go/internal/live
liveness: @skill
load: @skill
lock: @skill
locks: @skill
loops: @skill
lua-patterns: @skill
luau: pickman/src, pickman/tests, z-nile/tests
lune: @skill
machine: @skill
main: @skill
marketplace: pickman/src, pickman/tests
measurement: @skill
membership: @skill
memory: @skill
merge: @skill
merges: @skill
merging: @skill
migration: @skill
model: .models.toml, z-nile/go/internal/cmd/model
models: .models.toml, z-nile/go/internal/cmd/model
models-toml: .models.toml, z-nile/go/internal/cmd/model
modes: @skill
moves: @skill
mutants: @item, z-nile/skills/zz-execute
mutation: @skill
narrowing: @skill
nested: @skill
net: @skill
numbering: @skill
observed: @skill
open-list: @skill
open-to-the-human: @skill
order: @skill
ordering: @skill
origin: @skill
outcomes: @skill
outputs: @skill
overlap: @skill
overrides: @skill
owner: @skill
ownership: @skill
panic: @skill
parallel: @skill
parsers: @skill
parsing: @skill
partitions: @skill
path: @skill
paths: @skill
patterns: @skill
payments: arcade/src, arcade/tests
performance: @skill
perl: @skill
pins: @skill
placement: @skill
places: @skill
plan: @skill
plans: @skill
players: pickman/src, pickman/tests
playtest: @skill
polling: @skill
port: @skill
portability: @skill
precedence: @skill
probes: @skill
process: @skill
processes: @skill
producers: @skill
product-decisions: @skill
projects: z-nile/projects.toml, z-nile/go/internal/projects
promises: @skill
promote-check: z-nile/go/internal/cmd/provenance, z-nile/lib/ac.sh
promoted-copies: @skill
promoted-specs: z-nile/tests/acceptance, z-nile/lib/ac.sh
promotion: @skill
proofs: @skill
protocol: @skill
prototype: @skill
prototypes: @skill
provenance: @skill
proxies: pickman/src, pickman/tests
publish: @skill
purchases: @skill
push: @skill
questions: @skill
queue: @skill
quotes: @skill
races: @skill
raft: @item, z-nile/go/internal/cmd/raft
raft-plan: @skill
rafting: @skill
rafts: @item, z-nile/go/internal/cmd/raft
range: @skill
rc: @skill
re-prep: @skill
reader: @skill
ready: @item, z-nile/go/internal/cmd/ready
real-tree: @skill
reaper: z-nile/go/internal/proc, scripts/hooks
rebase: @skill
recombine: @skill
recommendation: @skill
record: @skill
records: @skill
recovery: @skill
redesign: @skill
refactor: @skill
refs: @skill
refusal: @skill
refusals: @skill
refute: @skill
registry: @skill
regression: @skill
regressions: @skill
regroup: @skill
remote: @skill
remotes: @skill
rename: @skill
renames: @skill
rendering: pickman/src, arcade/src, snake/src, invaders/src, asteroids/src, artillery/src
replacing-writes: @skill
replication: pickman/src, arcade/src, snake/src, invaders/src, asteroids/src, artillery/src
repo-fence: z-nile/lib/fence.sh, z-nile/tests/lib/fence.luau, z-nile/go/internal/sigguard
reporting: @skill
reports: @skill
repository-safety: @skill
reprep: @skill
restack: z-nile/go/internal/cmd/restack
restated-rules: @skill
results: @skill
retirement: @skill
retry: @skill
review: @skill
review-rounds: @skill
rework: z-nile/go/internal/cmd/rework, @item
rewrites: @skill
risk: @skill
risks: @skill
roadmap: @skill
roblox: pickman/src, arcade/src, portal/src, snake/src, invaders/src, asteroids/src, artillery/src
rojo: pickman/default.project.json, z-nile/check.sh
rollback: @skill
rules: @skill
rulings: @skill
runner: @skill
safety: @skill
sandbox: z-nile/lib/fence.sh, z-nile/tests/lib/fence.luau
sandboxes: z-nile/lib/fence.sh, z-nile/tests/lib/fence.luau
scalability: @skill
scanners: @skill
scans: @skill
scope: @skill
scratch: @skill
seams: @skill
search: @skill
secrets: @skill
security: @skill
seed: @skill
selection: @skill
selector: @skill
selene: z-nile/check.sh
sequestered: @skill
sequestration: @item, z-nile/lib/ac.sh
server: @skill
servers: @skill
sessions: @skill
sets: @skill
sha: @skill
shared-state: @skill
shell: z-nile/lib, z-nile/check.sh, scripts
signals: z-nile/go/internal/proc, z-nile/go/internal/sigguard
signing: @skill
size: @skill
skill: @skill
skills: z-nile/skills, z-nile/go/internal/cmd/skills
slots: @skill
slow: @skill
slow-tier: @skill
source-pins: @skill
specs: z-nile/tests, pickman/tests
speed: @skill
spend: z-nile/go/internal/cmd/spendutil, z-nile/go/internal/cmd/metrics
split: @skill
sql: @skill
squash: @skill
stack: @skill
stacks: @skill
stale: @skill
stale-text: @skill
stall: @skill
stand-ins: @skill
state: @skill
states: @skill
stops: @skill
strings: @skill
stub-engine: pickman/src, pickman/tests
stubs: @skill
studio: pickman/src, pickman/tests, arcade/src
stylua: z-nile/check.sh
subprocesses: @skill
supervision: @skill
symlink: @skill
symlinks: @skill
sync: z-nile/go/internal/cmd/sync
teleport: @skill
testing: z-nile/tests, pickman/tests
tests: z-nile/tests, pickman/tests
text: @skill
texts: @skill
theme: @skill
thresholds: pickman/src, pickman/tests
tickets: @skill
ticks: @skill
time: @skill
timeouts: @skill
timers: pickman/src, pickman/tests
timing: @skill
tocttou: @skill
tools: @skill
touch: pickman/src, pickman/tests
touched: @skill
trace: @item, z-nile/go/internal/cmd/trace
tracing: @skill
tracker: @item, z-nile/go/internal/store
trail: @skill
tributary: @skill
trust: @skill
type-check: @skill
types: @skill
ui: pickman/src, portal/src, z-nile/app
unknowns: @skill
untrusted-input: @skill
usability: @skill
user-decisions: @skill
vacuous: @skill
validator: @skill
verbatim: @skill
verification: @skill
verification-log: @skill
versions: @skill
wait: @skill
walk: z-nile/go/internal/cmd/work
watch: z-nile/go/internal/cmd/watchcmd, z-nile/go/internal/cmd/watchcheck
waves: @skill
who: @skill
wiring: @skill
withdrawn: @skill
work: z-nile/go/internal/cmd/work
workaround: @skill
worker: @skill
workflow: @skill
workstreams: @skill
worktree: z-nile/go/internal/cmd/worktree, z-nile/go/internal/worktree
worktrees: z-nile/go/internal/cmd/worktree, z-nile/go/internal/worktree
wrapper: @skill
