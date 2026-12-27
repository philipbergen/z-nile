package dispatch

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"znile/internal/cmd/stateutil"
	"znile/internal/dispatch"
)

const newRaftRow = "| 2026-01-05 10:00 | rafted | agent:claude-heavy effort high | raft=R0020 |\n"

func record(id string, rows ...string) string {
	return stateutil.RenderProvenance(id, nil) + strings.Join(rows, "")
}

// judge puts a change of from as pull request n and judges it.
func (r *rig) judge(gate, id, folder, from string, n int, files map[string]string) (string, *dispatch.PR) {
	r.t.Helper()
	head := r.change(from, files)
	r.git(r.other, "push", "-q", "origin", fmt.Sprintf("%s:refs/pull/%d/head", head, n))
	pr := &dispatch.PR{Number: n, Head: head}
	d := r.dispatcher()
	why := need[string](r.t, "judgePR")(d.judgePR(gate, id, pr, folder))
	d.end()
	return why, pr
}

func expectWhy(t *testing.T, name, got, want string) {
	t.Helper()
	if want == "" && got != "" || !strings.Contains(got, want) {
		t.Errorf("%s: %q, want %q", name, got, want)
	}
}

func TestParsePR(t *testing.T) {
	t.Parallel()
	view := func(checks string) string {
		return `{"number":7,"state":"OPEN","isDraft":false,"mergeable":"MERGEABLE","headRefOid":"abc","statusCheckRollup":` + checks + `}`
	}
	for text, green := range map[string]bool{
		view(`[{"conclusion":"SUCCESS"},{"state":"SUCCESS"},{"conclusion":"SKIPPED"},{"conclusion":"NEUTRAL"}]`): true,
		view(`[{"conclusion":"SUCCESS"},{"conclusion":"FAILURE"}]`):                                              false,
		view(`[{"conclusion":"","state":"SUCCESS"}]`):                                                            false,
		view(`[{"name":"still running"}]`):                                                                       false,
		view(`[]`):                                                                                               false,
		view(`null`):                                                                                             false,
	} {
		if pr := parsePR(text); pr == nil || pr.Green != green || pr.Number != 7 || !pr.Mergeable || pr.Head != "abc" {
			t.Errorf("%s: %+v, want green %v", text, pr, green)
		}
	}
	for _, text := range []string{"", "[]", "{}", "no pull requests"} {
		if pr := parsePR(text); pr != nil {
			t.Errorf("%q is a pull request: %+v", text, pr)
		}
	}
}

func TestFrontValue(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{"---\nid: c0010\nraft:\tR0020 \n---\nraft: R0021\n": "R0020", "---\nraft:\n---\n": ""} {
		if got, ok := frontValue(text, "raft"); !ok || got != want {
			t.Errorf("frontValue(%q) = %q %v, want %q", text, got, ok, want)
		}
	}
	for _, text := range []string{"", "raft: R0020\n", "---\nraft: R0020\n", "---\nid: c0010\n---\nraft: R0020\n"} {
		if got, ok := frontValue(text, "raft"); ok || got != "" {
			t.Errorf("frontValue(%q) = %q %v: no frontmatter has that line", text, got, ok)
		}
	}
}

func TestJudgePr(t *testing.T) {
	t.Parallel()
	folder := strings.TrimSuffix(items, "/") + "/c0010"
	doc := folder + "/c0010.md"
	ready := issueDoc("c0010", "prepared-amber-walrus-copper", "", "ready")
	for name, c := range map[string]struct {
		files map[string]string
		want  string
	}{
		"its own folder, checks included, and a lesson": {map[string]string{doc: ready, folder + "/check.sh": checkText + "# more\n", folder + "/acceptance/a.spec.luau": "--!strict\n", "z-nile/skills/z-design/lessons/a.md": "# a\n"}, ""},
		"code beside it":                     {map[string]string{doc: ready, "z-nile/lib/x.sh": "# y\n"}, "z-nile/lib/x.sh"},
		"another issue":                      {map[string]string{items + "c0011/notes.md": "note\n"}, "outside the issue's own folder and the skill lessons"},
		"another issue's check":              {map[string]string{items + "c0011/check.sh": "true\n"}, "c0011/check.sh"},
		"a raft that does not list the item": {map[string]string{doc: issueDoc("c0010", "prepared-amber-walrus-copper", "R0013", "ready")}, "its merge would"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := newRig(t, nil)
			why, pr := r.judge(dispatch.GatePrep, "c0010", folder, "origin/main", 1, c.files)
			expectWhy(t, name, why, c.want)
			if pr.JudgedMain == "" || len(pr.ItemIDs) != 1 || pr.ItemIDs[0] != "c0010" {
				t.Errorf("%s: judged against %q for %v", name, pr.JudgedMain, pr.ItemIDs)
			}
		})
	}

	t.Run("refusals and missing refs", func(t *testing.T) {
		t.Parallel()
		r := newRig(t, nil)
		head := r.change("origin/main", map[string]string{doc: ready})
		r.git(r.other, "push", "-q", "origin", head+":refs/pull/1/head")
		d := r.dispatcher()
		judge := need[string](t, "judgePR")
		expectWhy(t, "no head", judge(d.judgePR(dispatch.GatePrep, "c0010", &dispatch.PR{Number: 1}, folder)), "its head commit is unknown")
		expectWhy(t, "another head than GitHub reports", judge(d.judgePR(dispatch.GatePrep, "c0010", &dispatch.PR{Number: 1, Head: strings.Repeat("a", 40)}, folder)), "is not the head GitHub reports")
		expectWhy(t, "no such pull request", judge(d.judgePR(dispatch.GatePrep, "c0010", &dispatch.PR{Number: 99, Head: strings.Repeat("a", 40)}, folder)), "its head could not be fetched")
	})

	t.Run("no folder on main", func(t *testing.T) {
		t.Parallel()
		r := newRig(t, nil)
		lesson := map[string]string{"z-nile/skills/z-design/lessons/b.md": "# b\n"}
		why, pr := r.judge(dispatch.GatePrep, "c0010", "", "origin/main", 50, lesson)
		expectWhy(t, "no folder, a lesson", why, "")
		if len(pr.ItemIDs) != 0 {
			t.Errorf("it carries %v", pr.ItemIDs)
		}
		why, _ = r.judge(dispatch.GatePrep, "c0010", "", "origin/main", 51, map[string]string{doc: ready})
		expectWhy(t, "no folder, another file", why, "outside the issue's own folder")
	})

	t.Run("orphan head and broken origin", func(t *testing.T) {
		t.Parallel()
		r := newRig(t, nil)
		d := r.dispatcher()
		judge := need[string](t, "judgePR")
		r.git(r.other, "checkout", "-q", "--orphan", "apart")
		r.git(r.other, "rm", "-rqf", ".")
		r.write(r.other+"/"+doc, ready)
		r.git(r.other, "add", "-A")
		r.git(r.other, "commit", "-qm", "apart")
		r.git(r.other, "push", "-q", "origin", "HEAD:refs/pull/60/head")
		apart := dispatch.PR{Number: 60, Head: r.git(r.other, "rev-parse", "HEAD")}
		expectWhy(t, "a rafting pull request with no shared history", judge(d.judgePR(dispatch.GateRaft, "c0010", &apart, folder)), "it shares no history with origin's main")
		expectWhy(t, "a prep with no shared history", judge(d.judgePR(dispatch.GatePrep, "c0010", &apart, folder)), "its merge with origin's main conflicts or could not be made")

		r.push(map[string]string{"z-nile/projects.toml": "not a registry\n"})
		expectWhy(t, "a main whose registry cannot be read", judge(d.judgePR(dispatch.GateRaft, "c0010", &apart, folder)), "the registry could not be read")
		r.git(r.main, "remote", "set-url", "origin", r.base+"/nowhere.git")
		expectWhy(t, "no origin", judge(r.dispatcher().judgePR(dispatch.GatePrep, "c0010", &apart, folder)), "origin's main could not be fetched")
	})
}

func TestJudgeRaftingPr(t *testing.T) {
	t.Parallel()
	seed := map[string]string{
		items + "active/c0014/c0014.md": issueDoc("c0014", "active-quiet-lucky-otter", "R0015", "ready"), items + "active/c0014/check.sh": checkText,
		rafts + "active/R0015/R0015.md": raftDoc("R0015", "active-sunny-heron-crimson", "c0014"), rafts + "active/R0015/check.sh": checkText,
		items + "c0016/c0016.md": strings.Replace(issueDoc("c0016", "prepared-opal-lucky-otter", "", "ready"), "raft: \n", "", 1), items + "c0016/check.sh": checkText,
		items + "c0011/provenance.md": record("c0011", "| 2026-01-04 10:00 | approved | human:A Person | design=0123456789ab |\n"),
	}
	doc := items + "c0011/c0011.md"
	rafted := issueDoc("c0011", "prepared-quiet-lucky-otter", "R0020", "ready")
	old := seed[items+"c0011/provenance.md"]
	good := map[string]string{doc: rafted, rafts + "R0020/R0020.md": raftDoc("R0020", "prepared-brisk-otter-quiet", "c0011"), rafts + "R0020/check.sh": raftCheckR20,
		items + "c0011/provenance.md": old + newRaftRow}
	with := func(more map[string]string) map[string]string {
		files := maps.Clone(good)
		maps.Copy(files, more)
		for path, text := range more {
			if text == "" {
				delete(files, path)
			}
		}
		return files
	}
	cases := map[string]struct {
		files map[string]string
		want  string
	}{
		"a new raft of one issue":            {good, ""},
		"a raft check with more RCn":         {with(map[string]string{rafts + "R0020/check.sh": strings.Replace(raftCheckR20, "finish\n", "check \"RC1: more\" true\nfinish\n", 1)}), ""},
		"the counter":                        {with(map[string]string{".trackers/next": "issue 31 a-b-c\nraft 31 a-b-c\n"}), "a rafting PR never carries the id counter"},
		"a raft check that is not its own":   {with(map[string]string{rafts + "R0020/check.sh": "exit 0\n"}), rafts + "R0020/check.sh: "},
		"a counter at an old place":          {with(map[string]string{"z-nile/next": "issue 31 a-b-c\n"}), "z-nile/next is not tracker state"},
		"a backlog raft's reviewed check":    {with(map[string]string{rafts + "R0013/check.sh": "exit 0\n"}), rafts + "R0013/check.sh"},
		"a raft: line where there was none":  {with(map[string]string{items + "c0016/c0016.md": issueDoc("c0016", "prepared-opal-lucky-otter", "", "ready")}), "no raft: line to judge"},
		"a second row for the raft it is in": {map[string]string{items + "c0012/provenance.md": record("c0012", strings.Replace(newRaftRow, "R0020", "R0013", 1))}, "a rafted row rides the PR that rafts the issue"},
		"a raft in active/": {map[string]string{rafts + "active/R0020/R0020.md": raftDoc("R0020", "active-brisk-otter-quiet", "c0011")},
			"outside the backlog folder"},
		"a raft with no document":         {with(map[string]string{rafts + "R0020/R0020.md": ""}), "without a valid"},
		"a raft under another id":         {with(map[string]string{rafts + "R0020/R0020.md": raftDoc("R0021", "prepared-brisk-otter-quiet", "c0011")}), "with id: R0020"},
		"a raft in two roots":             {with(map[string]string{".trackers/demo/rafts/R0020/R0020.md": raftDoc("R0020", "prepared-brisk-otter-quiet", "")}), "in two roots"},
		"another root's raft":             {map[string]string{".trackers/demo/rafts/R0013/R0013.md": raftDoc("R0013", "prepared-brisk-otter-quiet", "")}, "belongs to .trackers/z-nile"},
		"an active raft":                  {with(map[string]string{rafts + "active/R0015/notes.md": "x\n"}), "it changes an active, done or retired raft"},
		"a raft's record":                 {with(map[string]string{rafts + "R0020/provenance.md": record("R0020")}), "does not write a raft's record"},
		"a backlog raft moved to retired": {map[string]string{rafts + "R0013/R0013.md": "-", rafts + "retired/R0013/R0013.md": raftDoc("R0013", "retired-a-b-c", "c0012")}, "out of the backlog folder"},
		"a backlog raft's own text":       {map[string]string{rafts + "R0013/R0013.md": raftDoc("R0013", "prepared-sunny-heron-crimson", "c0012") + "\nMore.\n"}, ""},
		"a new issue":                     {with(map[string]string{items + "c0019/c0019.md": issueDoc("c0019", "new-a-b-c", "", "draft")}), "a rafting PR adds no issue"},
		"an active issue":                 {with(map[string]string{items + "active/c0014/c0014.md": issueDoc("c0014", "active-quiet-lucky-otter", "R0020", "ready")}), "an issue in active/"},
		"more than the raft: line":        {with(map[string]string{doc: rafted + "\nMore.\n"}), "beyond its raft: line"},
		"no raft: line":                   {with(map[string]string{doc: strings.Replace(rafted, "raft: R0020\n", "", 1)}), "no raft: line to judge"},
		"an issue's other file":           {with(map[string]string{items + "c0011/notes.md": "x\n"}), "changes only a backlog issue's raft: line"},
		"an issue's reviewed check":       {with(map[string]string{items + "c0011/check.sh": "true\n"}), "c0011/check.sh"},
		"a raft it does not carry": {with(map[string]string{doc: issueDoc("c0011", "prepared-quiet-lucky-otter", "R0013", "ready"), items + "c0011/provenance.md": ""}),
			"raft: line from empty to R0013: only between empty and a raft this PR carries"},
		"a record with no raft: line moved":  {map[string]string{items + "c0011/provenance.md": old + newRaftRow}, "a rafted row rides the PR that rafts the issue"},
		"a record with another event":        {with(map[string]string{items + "c0011/provenance.md": old + strings.Replace(newRaftRow, "rafted", "approved", 1)}), "a approved row is not published here"},
		"a record that names another raft":   {with(map[string]string{items + "c0011/provenance.md": old + strings.Replace(newRaftRow, "R0020", "R0013", 1)}), "a rafted row's detail is not raft=R0020"},
		"a record that changes an old row":   {with(map[string]string{items + "c0011/provenance.md": strings.Replace(old, "A Person", "B Person", 1) + newRaftRow}), "rows are only appended"},
		"a record that is gone":              {with(map[string]string{items + "c0011/provenance.md": "-"}), "only appends rafted rows"},
		"code":                               {with(map[string]string{"z-nile/lib/x.sh": "# y\n"}), "z-nile/lib/x.sh"},
		"a raft whose list misses its issue": {with(map[string]string{rafts + "R0020/R0020.md": raftDoc("R0020", "prepared-brisk-otter-quiet", "c0010")}), "its merge would"},
	}
	names := slices.Sorted(maps.Keys(cases))
	const rigs = 4 // one repository takes one case at a time
	for k := range rigs {
		t.Run(fmt.Sprint("cases ", k), func(t *testing.T) {
			t.Parallel()
			r := newRig(t, seed)
			for i := k; i < len(names); i += rigs {
				c := cases[names[i]]
				why, _ := r.judge(dispatch.GateRaft, "c0011", items+"c0011", "origin/main", i+1, c.files)
				expectWhy(t, names[i], why, c.want)
			}
		})
	}

	// main moved over the item since the pull request was cut (including a filename with leading space)
	r := newRig(t, seed)
	cut := r.git(r.main, "rev-parse", "origin/main")
	r.push(map[string]string{items + "c0011/notes.md": "someone else's\n"})
	why, pr := r.judge(dispatch.GateRaft, "c0011", items+"c0011", cut, 90, good)
	expectWhy(t, "a moved item", why, "since this PR was cut: run zn sync in its worktree")
	if strings.Join(pr.ItemIDs, " ") != "R0020 c0011" && strings.Join(pr.ItemIDs, " ") != "c0011 R0020" {
		t.Errorf("it carries %v", pr.ItemIDs)
	}

	rSp := newRig(t, seed)
	cutSp := rSp.git(rSp.main, "rev-parse", "origin/main")
	spaced := items + "c0011/ note.md"
	rSp.push(map[string]string{spaced: "leading space\n"})
	whySp, _ := rSp.judge(dispatch.GateRaft, "c0011", items+"c0011", cutSp, 91, good)
	expectWhy(t, "a moved item with leading space", whySp, spaced)
}

func TestBackstop(t *testing.T) {
	t.Parallel()
	r := newRig(t, nil)
	d := r.dispatcher()
	main := need[string](t, "freshMain")(d.freshMain())
	judge := func(name, want, doc string, rafts []string, files map[string]string) {
		t.Helper()
		head := r.change("origin/main", files)
		r.git(r.main, "fetch", "-q", r.other, head)
		expectWhy(t, name, need[string](t, "backstop")(d.backstop(1, main, head, []string{".trackers/z-nile", ".trackers/demo"}, rafts, doc)), want)
	}
	raft := rafts + "R0013/R0013.md"
	judge("an edit that keeps the tracker whole", "", "", []string{"R0013"}, map[string]string{items + "c0010/notes.md": "x\n"})
	judge("an audit error main does not have", "its merge would add an audit error: ", "", nil, map[string]string{items + "c0010/c0010.md": "no frontmatter\n"})
	judge("a carried raft that lists another", "its merge would leave a carried raft inconsistent: ", "", []string{"R0013"}, map[string]string{raft: raftDoc("R0013", "prepared-sunny-heron-crimson", "c0011")})
	judge("a prep whose raft does not list it", "its merge would", items+"c0010/c0010.md", nil, map[string]string{items + "c0010/c0010.md": issueDoc("c0010", "prepared-amber-walrus-copper", "R0013", "ready")})

	cut := r.git(r.other, "rev-parse", "origin/main")
	r.push(map[string]string{items + "c0010/notes.md": "theirs\n"})
	moved := need[string](t, "freshMain")(d.freshMain())
	head := r.change(cut, map[string]string{items + "c0010/notes.md": "ours\n"})
	r.git(r.main, "fetch", "-q", r.other, head)
	expectWhy(t, "a conflict", need[string](t, "backstop")(d.backstop(1, moved, head, []string{".trackers/z-nile"}, nil, "")), "conflicts or could not be made")
	if left := strings.TrimSpace(r.git(r.main, "ls-files", "--others", "--", ".cache/dispatch")); strings.Contains(left, "judge-") {
		t.Errorf("a scratch tree was left: %s", left)
	}
}

func TestAfterMerge(t *testing.T) {
	t.Parallel()
	r := newRig(t, nil)
	r.onGitHub()
	judged := r.git(r.main, "rev-parse", "origin/main")
	pr := dispatch.PR{Number: 7, JudgedMain: judged, ItemIDs: []string{"c0010"}}
	after := func(name, want string) {
		t.Helper()
		expectWhy(t, name, need[string](t, "afterMerge")(r.dispatcher().afterMerge(pr, "c0010")), want)
	}
	merged := func(sha string) { r.write(r.gh+"/view", fmt.Sprintf(`{"mergeCommit":{"oid":"%s"}}`, sha)) }

	after("gh fails", "GitHub names no merge commit for it")
	r.write(r.gh+"/view", `{"mergeCommit":null}`)
	after("a merge queue", "GitHub names no merge commit for it")
	merged(strings.Repeat("b", 40))
	after("a commit nobody has", "which could not be fetched from origin")
	merged(r.push(map[string]string{items + "c0010/notes.md": "merged\n"}))
	after("onto the main that was judged", "")
	merged(r.push(map[string]string{items + "c0011/notes.md": "merged\n"}))
	after("onto a main that touched a carried item", "main changed "+items+"c0010/notes.md, an item the PR carries")
	// Leading-space filename modified on main between judged and merge parent must not be split by strings.Fields.
	spacedPath := items + "c0011/ note.md"
	prSpaced := dispatch.PR{Number: 8, JudgedMain: judged, ItemIDs: []string{"c0011"}}
	r.push(map[string]string{spacedPath: "leading space\n"})
	merged(r.push(map[string]string{items + "c0012/notes.md": "merged\n"}))
	expectWhy(t, "onto a main that touched a carried item with leading space", need[string](t, "afterMerge")(r.dispatcher().afterMerge(prSpaced, "c0011")), "main changed "+spacedPath+", an item the PR carries")
	pr.ItemIDs = []string{"c0012"}
	after("onto a main that touched others", "")
	pr.JudgedMain = ""
	after("never judged", "")
}

func TestJudgePRStaticLuauChecks(t *testing.T) {
	t.Parallel()
	folder := strings.TrimSuffix(items, "/") + "/c0010"
	doc := folder + "/c0010.md"
	ready := issueDoc("c0010", "prepared-amber-walrus-copper", "", "ready")
	r := newRig(t, map[string]string{
		folder + "/acceptance/del.spec.luau": "--!strict\nlocal _ = 1\n",
	})
	for i, tc := range []struct {
		name  string
		gate  string
		files map[string]string
		want  string
	}{
		{"prep clean and deleted", dispatch.GatePrep, map[string]string{doc: ready, folder + "/acceptance/ok.spec.luau": "--!strict\nlocal _ = 1\n", folder + "/acceptance/del.spec.luau": "-"}, ""},
		{"prep unformatted", dispatch.GatePrep, map[string]string{doc: ready, folder + "/acceptance/bad.spec.luau": "local _=1\n"}, "stylua"},
		{"prep selene warning", dispatch.GatePrep, map[string]string{doc: ready, folder + "/acceptance/warn.spec.luau": "--!strict\nlocal a = 1\nlocal function f()\n\tlocal a = 2\n\treturn a\nend\nreturn f, a\n"}, "selene"},
		{"raft unformatted", dispatch.GateRaft, map[string]string{rafts + "R0013/experiments/bad.luau": "local _=1\n"}, "stylua"},
		{"raft selene warning", dispatch.GateRaft, map[string]string{rafts + "R0013/experiments/warn.luau": "--!strict\nlocal a = 1\nlocal function f()\n\tlocal a = 2\n\treturn a\nend\nreturn f, a\n"}, "selene"},
		{"clean still hits backstop", dispatch.GatePrep, map[string]string{doc: "no frontmatter\n", folder + "/acceptance/ok2.spec.luau": "--!strict\nlocal _ = 1\n"}, "its merge would add an audit error"},
	} {
		why, _ := r.judge(tc.gate, "c0010", folder, "origin/main", 200+i, tc.files)
		expectWhy(t, tc.name, why, tc.want)
	}
}
