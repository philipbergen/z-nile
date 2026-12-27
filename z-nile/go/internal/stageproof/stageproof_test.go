package stageproof_test

import (
	"slices"
	"strings"
	"testing"

	"znile/internal/stageproof"
)

func TestParseAndRenderRoundTrip(t *testing.T) {
	t.Parallel()
	mainSHA := strings.Repeat("a", 40)
	treeSHA := strings.Repeat("b", 64)
	in := stageproof.Proof{
		Raft: "R0010",
		Main: mainSHA,
		Tree: treeSHA,
		Gate: stageproof.GateAffected,
		When: "2026-12-06T17:15:00Z",
	}
	rendered := stageproof.Render(in)
	want := "raft: R0010\nmain: " + mainSHA + "\ntree: " + treeSHA + "\ngate: affected\nwhen: 2026-12-06T17:15:00Z\n"
	if rendered != want {
		t.Fatalf("Render =\n%q\nwant\n%q", rendered, want)
	}
	got, err := stageproof.Parse(rendered)
	if err != nil {
		t.Fatalf("Parse valid failed: %v", err)
	}
	if *got != in {
		t.Fatalf("Parse = %+v, want %+v", *got, in)
	}
	// CRLF tolerance
	crlf := strings.ReplaceAll(rendered, "\n", "\r\n")
	gotCRLF, err := stageproof.Parse(crlf)
	if err != nil || *gotCRLF != in {
		t.Fatalf("Parse CRLF = (%+v, %v), want %+v", gotCRLF, err, in)
	}
	// promoted gate round-trip
	promo := in
	promo.Gate = stageproof.GatePromoted
	gotPromo, err := stageproof.Parse(stageproof.Render(promo))
	if err != nil || gotPromo.Gate != stageproof.GatePromoted {
		t.Fatalf("Parse promoted = (%+v, %v)", gotPromo, err)
	}
}

func TestParseRejectsAmbiguousAndInvalid(t *testing.T) {
	t.Parallel()
	mainSHA := strings.Repeat("0", 40)
	treeSHA := strings.Repeat("f", 64)
	valid := "raft: R0010\nmain: " + mainSHA + "\ntree: " + treeSHA + "\ngate: affected\nwhen: 2026-12-06T17:15:00Z\n"
	cases := []struct {
		name string
		text string
		want string
	}{
		{"empty", "", "empty"},
		{"whitespace", "\n  \n", "staged.md"},
		{"malformed line", valid + "not-a-kv\n", "staged.md"},
		{"unknown key", valid + "extra: yes\n", "extra"},
		{"duplicate key", valid + "raft: R0010\n", "duplicate"},
		{"missing key", strings.Replace(valid, "when: 2026-12-06T17:15:00Z\n", "", 1), "when"},
		{"empty value", strings.Replace(valid, "R0010", "", 1), "raft"},
		{"bad raft id", strings.Replace(valid, "R0010", "c0010", 1), "raft"},
		{"bad main short", strings.Replace(valid, mainSHA, "abc", 1), "main"},
		{"bad main upper", strings.Replace(valid, mainSHA, strings.Repeat("A", 40), 1), "main"},
		{"bad tree short", strings.Replace(valid, treeSHA, "def", 1), "tree"},
		{"bad tree upper", strings.Replace(valid, treeSHA, strings.Repeat("F", 64), 1), "tree"},
		{"bad gate", strings.Replace(valid, "affected", "bogus", 1), "gate"},
		{"bad timestamp format", strings.Replace(valid, "2026-12-06T17:15:00Z", "2026-12-06 17:15:00", 1), "when"},
		{"bad timestamp month", strings.Replace(valid, "2026-12-06T17:15:00Z", "2026-13-06T17:15:00Z", 1), "when"},
		{"blank middle line", "raft: R0010\n\nmain: " + mainSHA + "\ntree: " + treeSHA + "\ngate: affected\nwhen: 2026-12-06T17:15:00Z\n", "staged.md"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if p, err := stageproof.Parse(tc.text); err == nil {
				t.Fatalf("expected error for %s, got %+v", tc.name, p)
			} else if !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(tc.want)) {
				t.Fatalf("error %q does not contain %q", err.Error(), tc.want)
			}
		})
	}
}

func TestCandidateDocPathsAndMemberDirsFromDocs(t *testing.T) {
	t.Parallel()
	sha1 := strings.Repeat("1", 40)
	sha2 := strings.Repeat("2", 40)
	sha3 := strings.Repeat("3", 40)
	sha4 := strings.Repeat("4", 40)
	ls := strings.Join([]string{
		"100644 blob " + sha1 + "\t.trackers/z-nile/issues/active/f0512/f0512.md",
		"100644 blob " + sha2 + "\t.trackers/z-nile/issues/active/d0098/d0098.md",
		"100644 blob " + sha3 + "\t.trackers/z-nile/issues/active/c0010/other.md",
		"100644 blob " + sha4 + "\t.trackers/z-nile/issues/active/c0010/c0010.md",
		"100644 blob " + sha1 + "\t.trackers/z-nile/issues/active/f0512/f0512.md",
		"100644 blob " + sha1 + "\t.trackers/z-nile/issues/done/c0001/c0001.md",
		"100644 blob " + sha1 + "\t.trackers/pickman/issues/active/c0002/c0002.md",
		"100644 blob " + sha1 + "\t.trackers/z-nile/issues/active/R0010/R0010.md",
	}, "\x00") + "\x00"

	gotPaths := stageproof.CandidateDocPaths(ls, ".trackers/z-nile")
	wantPaths := []string{
		".trackers/z-nile/issues/active/c0010/c0010.md",
		".trackers/z-nile/issues/active/d0098/d0098.md",
		".trackers/z-nile/issues/active/f0512/f0512.md",
	}
	if !slices.Equal(gotPaths, wantPaths) {
		t.Fatalf("CandidateDocPaths = %v, want %v", gotPaths, wantPaths)
	}

	docs := map[string]string{
		".trackers/z-nile/issues/active/f0512/f0512.md": "---\nid: f0512\nraft: R0010\n---\nbody\n",
		".trackers/z-nile/issues/active/d0098/d0098.md": "---\nid: d0098\nraft: \"R0010\"\n---\n",
		".trackers/z-nile/issues/active/c0010/c0010.md": "---\nid: c0010\nraft: R0020\n---\nraft: R0010\n",
		".trackers/z-nile/issues/active/c0011/c0011.md": "no frontmatter\nraft: R0010\n",
	}
	gotDirs := stageproof.MemberDirsFromDocs(docs, ".trackers/z-nile", "R0010")
	wantDirs := []string{
		".trackers/z-nile/issues/active/d0098",
		".trackers/z-nile/issues/active/f0512",
	}
	if !slices.Equal(gotDirs, wantDirs) {
		t.Fatalf("MemberDirsFromDocs = %v, want %v", gotDirs, wantDirs)
	}
}

func TestNonApprovalTreeHashExclusionsAndFailClosed(t *testing.T) {
	t.Parallel()
	shaA := strings.Repeat("a", 40)
	shaB := strings.Repeat("b", 40)
	shaC := strings.Repeat("c", 40)
	raftDir := ".trackers/z-nile/rafts/active/R0010"
	memberDirs := []string{".trackers/z-nile/issues/active/f0512"}

	baseEntries := []string{
		"100644 blob " + shaA + "\tz-nile/demo.txt",
		"100644 blob " + shaA + "\t" + raftDir + "/R0010.md",
		"100644 blob " + shaA + "\t" + raftDir + "/trace.md",
		"100644 blob " + shaA + "\t" + raftDir + "/final-review-001.md",
		"100644 blob " + shaA + "\t.trackers/z-nile/issues/active/f0512/guesses.md",
		"100644 blob " + shaA + "\t.trackers/z-nile/issues/active/f0512/rework.md",
		"100644 blob " + shaA + "\t.trackers/z-nile/issues/active/c0999/approval.md",
		"100644 blob " + shaA + "\t.trackers/z-nile/issues/active/c0999/provenance.md",
	}
	base := strings.Join(baseEntries, "\x00") + "\x00"
	baseHash, err := stageproof.NonApprovalTreeHash(base, raftDir, memberDirs)
	if err != nil || len(baseHash) != 64 {
		t.Fatalf("base hash failed: %q %v", baseHash, err)
	}

	// Adding staged.md, member approval.md, and member provenance.md must NOT change hash
	withExcluded := strings.Join(append(slices.Clone(baseEntries),
		"100644 blob "+shaB+"\t"+raftDir+"/staged.md",
		"100644 blob "+shaB+"\t.trackers/z-nile/issues/active/f0512/approval.md",
		"100644 blob "+shaB+"\t.trackers/z-nile/issues/active/f0512/provenance.md",
	), "\x00") + "\x00"
	gotExcluded, err := stageproof.NonApprovalTreeHash(withExcluded, raftDir, memberDirs)
	if err != nil || gotExcluded != baseHash {
		t.Fatalf("excluded files changed hash: got=%s want=%s err=%v", gotExcluded, baseHash, err)
	}

	// Changing any non-excluded file MUST change hash
	for _, path := range []string{
		"z-nile/demo.txt",
		raftDir + "/R0010.md",
		raftDir + "/trace.md",
		raftDir + "/final-review-001.md",
		".trackers/z-nile/issues/active/f0512/guesses.md",
		".trackers/z-nile/issues/active/f0512/rework.md",
		".trackers/z-nile/issues/active/c0999/approval.md",
		".trackers/z-nile/issues/active/c0999/provenance.md",
	} {
		changed := strings.Replace(base, "100644 blob "+shaA+"\t"+path, "100644 blob "+shaC+"\t"+path, 1)
		h, err := stageproof.NonApprovalTreeHash(changed, raftDir, memberDirs)
		if err != nil || h == baseHash {
			t.Errorf("changing %s did not change hash (err=%v)", path, err)
		}
	}

	// Empty or malformed input fails closed
	for _, bad := range []string{"", "\x00\x00", "not a valid ls-tree line\n", "100644 blob SHORT\tfoo\n"} {
		if _, err := stageproof.NonApprovalTreeHash(bad, raftDir, memberDirs); err == nil {
			t.Errorf("expected error for %q", bad)
		}
	}
}

func TestMatches(t *testing.T) {
	t.Parallel()
	mainSHA := strings.Repeat("a", 40)
	treeSHA := strings.Repeat("b", 64)
	p := &stageproof.Proof{
		Raft: "R0010",
		Main: mainSHA,
		Tree: treeSHA,
		Gate: stageproof.GateAffected,
		When: "2026-12-06T17:15:00Z",
	}
	if !stageproof.Matches(p, "R0010", treeSHA, mainSHA, stageproof.GateAffected) {
		t.Fatal("affected should match affected")
	}
	if !stageproof.Matches(p, "R0010", treeSHA, mainSHA, stageproof.GatePromoted) {
		t.Fatal("affected should match promoted")
	}
	promo := *p
	promo.Gate = stageproof.GatePromoted
	if stageproof.Matches(&promo, "R0010", treeSHA, mainSHA, stageproof.GateAffected) {
		t.Fatal("promoted must not satisfy affected")
	}
	if !stageproof.Matches(&promo, "R0010", treeSHA, mainSHA, stageproof.GatePromoted) {
		t.Fatal("promoted should satisfy promoted")
	}
	if stageproof.Matches(nil, "R0010", treeSHA, mainSHA, stageproof.GateAffected) {
		t.Fatal("nil proof must not match")
	}
	if stageproof.Matches(p, "R0010", "", mainSHA, stageproof.GateAffected) {
		t.Fatal("empty tree must not match")
	}
	if stageproof.Matches(p, "R0010", treeSHA, "", stageproof.GateAffected) {
		t.Fatal("empty main must not match")
	}
	if stageproof.Matches(p, "R0011", treeSHA, mainSHA, stageproof.GateAffected) {
		t.Fatal("wrong raft must not match")
	}
	if stageproof.Matches(p, "R0010", strings.Repeat("c", 64), mainSHA, stageproof.GateAffected) {
		t.Fatal("wrong tree must not match")
	}
	if stageproof.Matches(p, "R0010", treeSHA, strings.Repeat("c", 40), stageproof.GateAffected) {
		t.Fatal("wrong main must not match")
	}
}

func TestDecidePrecedence(t *testing.T) {
	t.Parallel()
	allOK := stageproof.LandFact{
		Active:         true,
		RaftID:         "R0010",
		AllApproved:    true,
		HasOpenRework:  false,
		CleanTree:      true,
		OnTopLayer:     true,
		ReviewOK:       true,
		TraceOK:        true,
		LayersFinished: true,
		OnUnlanded:     false,
		DeferDone:      false,
	}
	if dec := stageproof.Decide(allOK); !dec.Land || dec.Why != "" {
		t.Fatalf("expected Land=true, got %+v", dec)
	}
	cases := []struct {
		name   string
		mutate func(*stageproof.LandFact)
		want   string
	}{
		{"not active", func(f *stageproof.LandFact) { f.Active = false }, "active"},
		{"empty raft", func(f *stageproof.LandFact) { f.RaftID = "" }, "raft"},
		{"defer done", func(f *stageproof.LandFact) { f.DeferDone = true }, "deferred"},
		{"not approved", func(f *stageproof.LandFact) { f.AllApproved = false }, "approval"},
		{"open rework", func(f *stageproof.LandFact) { f.HasOpenRework = true }, "rework"},
		{"stack held", func(f *stageproof.LandFact) { f.StackHeld = true }, "held"},
		{"dirty tree", func(f *stageproof.LandFact) { f.CleanTree = false }, "clean"},
		{"not top layer", func(f *stageproof.LandFact) { f.OnTopLayer = false }, "top layer"},
		{"review not ok", func(f *stageproof.LandFact) { f.ReviewOK = false }, "review"},
		{"trace not ok", func(f *stageproof.LandFact) { f.TraceOK = false }, "trace"},
		{"layers unfinished", func(f *stageproof.LandFact) { f.LayersFinished = false }, "finished"},
		{"on unlanded", func(f *stageproof.LandFact) { f.OnUnlanded = true }, "unlanded"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := allOK
			tc.mutate(&f)
			dec := stageproof.Decide(f)
			if dec.Land || !strings.Contains(strings.ToLower(dec.Why), tc.want) {
				t.Fatalf("Decide(%s) = %+v, want Land=false containing %q", tc.name, dec, tc.want)
			}
		})
	}
	// Precedence: !Active beats DeferDone, DeferDone beats !AllApproved, etc.
	f := stageproof.LandFact{}
	if dec := stageproof.Decide(f); dec.Land || !strings.Contains(strings.ToLower(dec.Why), "active") {
		t.Fatalf("expected !Active first, got %+v", dec)
	}
	f = allOK
	f.DeferDone = true
	f.AllApproved = false
	if dec := stageproof.Decide(f); dec.Land || !strings.Contains(strings.ToLower(dec.Why), "deferred") {
		t.Fatalf("expected DeferDone before AllApproved, got %+v", dec)
	}
}

func TestMatchesMonotonicGateStrength(t *testing.T) {
	t.Parallel()
	mainSHA := strings.Repeat("a", 40)
	treeSHA := strings.Repeat("b", 64)
	cases := []struct {
		proof stageproof.GateMode
		req   stageproof.GateMode
		want  bool
	}{
		{stageproof.GateStatic, stageproof.GateStatic, true},
		{stageproof.GateAffected, stageproof.GateStatic, true},
		{stageproof.GateFull, stageproof.GateStatic, true},
		{stageproof.GateStatic, stageproof.GateAffected, false},
		{stageproof.GateAffected, stageproof.GateAffected, true},
		{stageproof.GateFull, stageproof.GateAffected, true},
		{stageproof.GateStatic, stageproof.GateFull, false},
		{stageproof.GateAffected, stageproof.GateFull, false},
		{stageproof.GateFull, stageproof.GateFull, true},
		{stageproof.GateStatic, stageproof.GatePromoted, true},
		{stageproof.GateAffected, stageproof.GatePromoted, true},
		{stageproof.GateFull, stageproof.GatePromoted, true},
	}
	for _, tc := range cases {
		p := &stageproof.Proof{Raft: "R0010", Main: mainSHA, Tree: treeSHA, Gate: tc.proof, When: "2026-12-06T17:15:00Z"}
		if got := stageproof.Matches(p, "R0010", treeSHA, mainSHA, tc.req); got != tc.want {
			t.Errorf("Matches(proof=%s, req=%s) = %v, want %v", tc.proof, tc.req, got, tc.want)
		}
		if _, err := stageproof.Parse(stageproof.Render(*p)); err != nil {
			t.Errorf("Parse(Render(%s)) failed: %v", tc.proof, err)
		}
	}
}

func TestEvaluateStatus(t *testing.T) {
	t.Parallel()
	mainSHA := strings.Repeat("a", 40)
	treeSHA := strings.Repeat("b", 64)
	valid := stageproof.Render(stageproof.Proof{
		Raft: "R0010",
		Main: mainSHA,
		Tree: treeSHA,
		Gate: stageproof.GateAffected,
		When: "2026-12-06T17:15:00Z",
	})

	if st := stageproof.EvaluateStatus("", false, "R0010", treeSHA, mainSHA, stageproof.GateAffected, true, ""); st.State != "unstaged" || st.Ready || !strings.Contains(st.Why, "R0010") {
		t.Fatalf("unstaged = %+v", st)
	}
	if st := stageproof.EvaluateStatus("bad", true, "R0010", treeSHA, mainSHA, stageproof.GateAffected, true, ""); st.State != "invalid" || st.Ready || st.Why == "" {
		t.Fatalf("invalid = %+v", st)
	}
	if st := stageproof.EvaluateStatus(valid, true, "R0011", treeSHA, mainSHA, stageproof.GateAffected, true, ""); st.State != "stale" || st.Ready || !strings.Contains(st.Why, "raft id") {
		t.Fatalf("raft mismatch = %+v", st)
	}
	if st := stageproof.EvaluateStatus(valid, true, "R0010", treeSHA, strings.Repeat("c", 40), stageproof.GateAffected, true, ""); st.State != "stale" || st.Ready || !strings.Contains(st.Why, "origin/main") {
		t.Fatalf("main mismatch = %+v", st)
	}
	if st := stageproof.EvaluateStatus(valid, true, "R0010", strings.Repeat("d", 64), mainSHA, stageproof.GateAffected, true, ""); st.State != "stale" || st.Ready || !strings.Contains(st.Why, "tree") {
		t.Fatalf("tree mismatch = %+v", st)
	}
	if st := stageproof.EvaluateStatus(valid, true, "R0010", treeSHA, mainSHA, stageproof.GateFull, true, ""); st.State != "stale" || st.Ready || !strings.Contains(st.Why, "gate mode") {
		t.Fatalf("gate mismatch = %+v", st)
	}
	if st := stageproof.EvaluateStatus(valid, true, "R0010", treeSHA, mainSHA, stageproof.GateAffected, false, "review not resolved"); st.State != "staged" || st.Ready || st.Why != "review not resolved" {
		t.Fatalf("staged not ready = %+v", st)
	}
	if st := stageproof.EvaluateStatus(valid, true, "R0010", treeSHA, mainSHA, stageproof.GateAffected, true, ""); st.State != "staged" || !st.Ready || st.Gate != "affected" || st.Main != mainSHA || st.Tree != treeSHA {
		t.Fatalf("staged ready = %+v", st)
	}
}
