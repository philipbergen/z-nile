package spendutil

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/store"
)

func i64(v int64) *int64     { return &v }
func f64(v float64) *float64 { return &v }

// The expected values below are copied from the Luau specs that pin the same functions:
// z-nile/tests/acceptance/c0322/bind-subject.spec.luau (commitRows, commitTrailers) and
// z-nile/tests/tooling/commit-rows-pairing.spec.luau (the length guard).
var (
	portedWhen     = "2026-11-15 20:00"
	portedNote     = "claude unmeasured; grok unmeasured; agent unmeasured; kimi unmeasured"
	portedMeasured = &Reading{Tokens: i64(2361), AI: f64(12.5), Model: "m-9"}
	portedOne      = []Share{{ID: "f0010", Added: 3, Removed: 1, How: "raft"}}
	portedTwo      = []Share{
		{ID: "f0010", Added: 7, Removed: 2, How: "raft"},
		{ID: "f0020", Added: 1, Removed: 0, Minutes: 1.5, How: "raft", Tokens: i64(40)},
	}
)

func TestCommitRowsMatchesLuau(t *testing.T) {
	t.Parallel()
	rows := CommitRows("R0010: bind f0010, f0020", portedWhen, "deliver", portedTwo, "", portedMeasured, "wall,cpu")
	if len(rows) != 2 || rows[0].Subject != "R0010: bind f0010, f0020" || rows[1].Subject != rows[0].Subject {
		t.Fatalf("subjects: %+v", rows)
	}
	long := "R0010: bind f0010\n\nVerdict: approve\nTrace: x/trace.md\n"
	if got := CommitRows(long, portedWhen, "deliver", portedOne, "", portedMeasured, "wall,cpu")[0].Subject; got != "R0010: bind f0010" {
		t.Fatalf("only the first line is the subject: %q", got)
	}
	if got := CommitRows("R0010: bind f0010", portedWhen, "deliver", portedOne, "", &Reading{}, "wall,cpu,tokens,ai")[0].Subject; got != "R0010: bind f0010" {
		t.Fatalf("an empty reading changes no subject: %q", got)
	}

	// the reading goes on the first row only, and every other row is bare
	first, second := rows[0], rows[1]
	if first.Tokens == nil || *first.Tokens != 2361 || first.AI == nil || *first.AI != 12.5 || first.Model != "m-9" || first.Unmeasured != "wall,cpu" {
		t.Fatalf("first row: %+v", first)
	}
	if second.Tokens != nil || second.AI != nil || second.Model != "" || second.Unmeasured != "tokens,wall,cpu,ai" {
		t.Fatalf("second row: %+v", second)
	}
	if first.Added != 7 || first.Removed != 2 || second.Added != 1 || second.Removed != 0 {
		t.Fatalf("lines: %+v", rows)
	}
	for _, r := range rows {
		if r.When != portedWhen || r.Phase != "deliver" || r.Minutes != 0 || r.How != "measured" {
			t.Fatalf("cells: %+v", r)
		}
	}
	bare := CommitRows("x", portedWhen, "build", portedTwo, "", nil, "wall,cpu")
	for _, r := range bare {
		if r.Tokens != nil || r.AI != nil || r.Model != "" || r.Unmeasured != "tokens,wall,cpu,ai" {
			t.Fatalf("no reading: every row is bare: %+v", r)
		}
	}
	if n := len(CommitRows("x", portedWhen, "build", nil, "", portedMeasured, "wall,cpu")); n != 0 {
		t.Fatalf("no shares, no rows: %d", n)
	}

	// a model the caller names wins over the reading's, on every row
	named := CommitRows("x", portedWhen, "code-review", portedTwo, "named", portedMeasured, "wall,cpu")
	if named[0].Model != "named" || named[1].Model != "named" || *named[0].Tokens != 2361 {
		t.Fatalf("named model: %+v", named)
	}
}

func TestCommitTrailersMatchesLuau(t *testing.T) {
	t.Parallel()
	rows := CommitRows("R0010: bind f0010, f0020", portedWhen, "deliver", portedTwo, "", portedMeasured, "wall,cpu")
	got, err := CommitTrailers("deliver", portedTwo, rows, portedNote)
	want := []string{
		"Issue: f0010 +7/-2 0.0m deliver 2361 tokens m-9",
		"Issue: f0020 +1/-0 1.5m deliver 40 tokens",
		"Session: " + portedNote,
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("trailers:\n got %q (%v)\nwant %q", got, err, want)
	}
	plain := CommitRows("layer b", portedWhen, "build", portedTwo, "named", nil, "")
	got, err = CommitTrailers("build", portedTwo, plain, "")
	want = []string{"Issue: f0010 +7/-2 0.0m named", "Issue: f0020 +1/-0 1.5m 40 tokens named"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("plain trailers:\n got %q (%v)\nwant %q", got, err, want)
	}
	got, err = CommitTrailers("deliver", nil, nil, portedNote)
	if err != nil || !reflect.DeepEqual(got, []string{"Session: " + portedNote}) {
		t.Fatalf("note alone: %q (%v)", got, err)
	}
	// the length guard: rows that do not pair one to one with the shares are refused
	if _, err := CommitTrailers("build", portedTwo[1:], plain, ""); err == nil || !strings.Contains(err.Error(), "rows") {
		t.Fatalf("mispaired rows must be refused: %v", err)
	}
}

func TestStagedStatsLeavesOutRootsAndAcceptance(t *testing.T) {
	t.Parallel()
	env := cleanTestEnv(t)
	repo := filepath.Join(t.TempDir(), "repo")
	runGit(t, filepath.Dir(repo), env, "init", "-q", "-b", "main", repo)
	write := func(rel, text string) {
		p := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// the shape of c0120's promote-home case: two projects' promoted specs, a tracker file and one counted source
	write("pickman/tests/acceptance/f0099/x.spec.luau", "--!strict\nreturn nil\n")
	write("z-nile/tests/acceptance/c0099/y.spec.luau", "--!strict\nreturn nil\n")
	write(".trackers/z-nile/issues/c0010/c0010.md", "# c0010\n")
	write("pickman/src/counted.luau", "--!strict\nreturn 1\n")
	runGit(t, repo, env, "add", "-A")
	ctx := context.Background()
	roots := []string{".trackers/z-nile"}
	acc := []string{"pickman/tests/acceptance", "z-nile/tests/acceptance"}
	got := StagedStats(ctx, repo, env, roots, acc, true)
	want := []FileStat{{Path: "pickman/src/counted.luau", Added: 2, Removed: 0}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("staged stats: %+v", got)
	}
	if got := StagedStats(ctx, repo, env, roots, acc, false); len(got) != 3 {
		t.Fatalf("without the acceptance exclusion the two specs count: %+v", got)
	}
	if got := StagedStats(ctx, t.TempDir(), env, roots, acc, true); got != nil {
		t.Fatalf("outside a repository there are no stats: %+v", got)
	}
}

// writeRaftWant is the summary the Luau spend.writeRaft wrote for the same fixture (z-nile/engine/spend.luau:273, run
// once with `./zn run --time 60 -- lune run` on a copy under .cache; the command is in c0552's Verification log).
const writeRaftWant = `# Spend: R0010 Pair up

| issue | type | emergent | +lines | -lines | minutes | tokens |
|---|---|---|---|---|---|---|
| c0010 | chore |  | 118 | 17 | 20.0 | 13422 |
| f0011 | feature | yes | 0 | 0 | 0.0 | 500 |

**Total:** +118 / -17 lines, 20.0 agent-minutes, 13922 tokens over 5 records
<!-- totals: added=118 removed=17 minutes=20.0 records=5 tokens=13922 -->

| phase | +lines | -lines | minutes | tokens |
|---|---|---|---|---|
| prep | 12 | 3 | 0.0 | 11422 |
| build | 106 | 14 | 20.0 | 2000 |
| code-review | 0 | 0 | 0.0 | 500 |
`

func writeRaftFixture(t *testing.T) string {
	t.Helper()
	env := cleanTestEnv(t)
	root := filepath.Join(t.TempDir(), "fx")
	files := map[string]string{
		"z-nile/projects.toml":                   "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n",
		".trackers/z-nile/rafts/R0010/R0010.md":  "---\nid: R0010\ntype: chore\ntitle: Pair up\nslug: pair\nissues: [c0010, f0011]\nstatus: prepared-a-b-c\n---\n# R0010\n",
		".trackers/z-nile/issues/c0010/c0010.md": "---\nid: c0010\ntype: chore\ntitle: c\nslug: c\nraft: R0010\ndepends_on: []\nstatus: prepared-a-b-c\n---\n# c0010\n",
		".trackers/z-nile/issues/f0011/f0011.md": "---\nid: f0011\ntype: feature\ntitle: f\nslug: f\nraft: R0010\nemergent: true\ndepends_on: []\nstatus: prepared-a-b-c\n---\n# f0011\n",
		".trackers/z-nile/issues/c0010/spend.md": "# Spend: c0010 c\n\n| # | when | commit | +lines | -lines | minutes | attribution |\n|---|---|---|---|---|---|---|\n" +
			"| 1 | 2026-09-29 03:16 | c0010: old work | 66 | 9 | 20.0 | focus |\n",
		".trackers/z-nile/issues/c0010/spend.d/host-00000001.tsv": "when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured\n" +
			"2026-12-08 03:28\tprep x\t12\t3\tprep\t11422\tm-1\t\t\t\t\twall,cpu,ai\n" +
			"2026-12-08 04:00\tbuild y\t40\t5\tbuild\t2000\tm-1\t60.000\t30.000\t45.500\t\t\n",
		".trackers/z-nile/issues/f0011/spend.d/host-00000002.tsv": "when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured\n" +
			"2026-12-08 05:00\tcode-review z\t0\t0\tcode-review\t500\tm-2\t\t\t\t\twall,cpu,ai\n" +
			"2026-12-08 05:10\t1 spec\t0\t0\ttest\t\t\t5.082\t20.070\t\t5.082\ttokens,ai\n",
	}
	for rel, text := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	runGit(t, filepath.Dir(root), env, "init", "-q", root)
	return root
}

func TestWriteRaftMatchesLuau(t *testing.T) {
	t.Parallel()
	root := writeRaftFixture(t)
	tr, err := store.OpenTracker(root)
	if err != nil {
		t.Fatal(err)
	}
	raft, err := tr.Find("R0010")
	if err != nil || raft == nil {
		t.Fatalf("find R0010: %v", err)
	}
	if err := WriteRaft(root, tr, *raft); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(root, ".trackers/z-nile/rafts/R0010/spend.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != writeRaftWant {
		t.Fatalf("spend.md:\n got %q\nwant %q", string(got), writeRaftWant)
	}

	// a member ledger that does not parse is refused, naming the file
	bad := filepath.Join(root, ".trackers/z-nile/issues/c0010/spend.md")
	if err := os.WriteFile(bad, []byte("# Spend: c0010 c\n\n| # | when |\n|---|---|\n| x | broken\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := WriteRaft(root, tr, *raft); err == nil || !strings.Contains(err.Error(), "spend.md does not parse") {
		t.Fatalf("an unparsable member ledger must be refused: %v", err)
	}
}

func TestWriterNameIsHostAndDJB2(t *testing.T) {
	t.Parallel()
	// c0552's E3: /tmp/test-root hashes to 6ac43480 with (sum*33 + byte) mod 2^32, as costrow.writer does.
	got := WriterName("/tmp/test-root")
	host, err := os.Hostname()
	if err != nil || strings.TrimSpace(host) == "" {
		host = "host"
	} else {
		host = strings.Fields(host)[0]
	}
	want := hostCleanRe.ReplaceAllString(strings.ToLower(host), "-") + "-6ac43480"
	if got != want {
		t.Fatalf("WriterName(/tmp/test-root) = %q, want %q", got, want)
	}
	if !strings.HasSuffix(WriterName(""), "-00000000") {
		t.Fatalf("the empty root hashes to 0: %q", WriterName(""))
	}
}

func TestSessionWrappersForwardToGuardutil(t *testing.T) {
	t.Parallel()
	claude := `{"type":"assistant","timestamp":"2026-12-09T10:00:05.000Z","message":{"id":"m1","model":"c-1","usage":{"input_tokens":10,"cache_creation_input_tokens":2,"output_tokens":3}}}`
	grokUpdates := `{"timestamp":100,"totalTokens":50}`
	grokEvents := `{"ts":"2026-12-09T10:00:00.000Z","type":"turn_started","model_id":"g-1"}` + "\n" + `{"ts":"2026-12-09T10:00:30.000Z","type":"turn_ended"}`
	kimi := `{"type":"usage.record","inputOther":5,"inputCacheCreation":1,"output":4}`
	cursor := `{"timestamp":"2026-12-09T10:00:00Z"}`
	agy := `{"type":"PLANNER_RESPONSE","status":"DONE","model":"a-1","created_at":"2026-12-09T10:00:10Z","input_tokens":7,"output_tokens":8}`
	since, until := "2026-12-09T10:00:00.000Z", "2026-12-09T10:01:00.999Z"
	cases := []struct {
		name      string
		got, want *SessionPart
	}{
		{"ParseClaude", ParseClaude(claude, since, until), guardutil.ParseClaude(claude, since, until)},
		{"ParseGrokUpdates", ParseGrokUpdates(grokUpdates, 0, 200.9), guardutil.ParseGrokUpdates(grokUpdates, 0, 200)},
		{"ParseGrokEvents", ParseGrokEvents(grokEvents, since, until), guardutil.ParseGrokEvents(grokEvents, since, until)},
		{"ParseKimi", ParseKimi(kimi), guardutil.ParseKimi(kimi)},
		{"ParseCursor", ParseCursor(cursor), guardutil.ParseCursor(cursor)},
		{"ParseAgy", ParseAgy(agy, since, until), guardutil.ParseAgy(agy, since, until)},
	}
	for _, c := range cases {
		if c.got == nil || !reflect.DeepEqual(c.got, c.want) {
			t.Fatalf("%s: got %+v, want %+v", c.name, c.got, c.want)
		}
	}
	found := []SessionFound{{CLI: "claude", Part: cases[0].got}, {CLI: "grok"}}
	if got, want := CombineSessions(found), guardutil.CombineSessions(found); !reflect.DeepEqual(got, want) || got.Tokens != 15 {
		t.Fatalf("CombineSessions: got %+v, want %+v", got, want)
	}
	if got := DeltaISO(since, "2026-12-09T10:00:30.500Z"); got != 30.5 {
		t.Fatalf("DeltaISO: %v", got)
	}
	if got := DeltaISO("2026-12-09T10:00:30Z", since); got != 0 {
		t.Fatalf("DeltaISO of a reversed span is 0: %v", got)
	}
	if got := DeltaISO("not a time", since); got != 0 {
		t.Fatalf("DeltaISO of an unparsable time is 0: %v", got)
	}
}
