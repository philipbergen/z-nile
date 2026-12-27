package trackerstate

import (
	"strings"
	"testing"
)

func TestParseBindMessage(t *testing.T) {
	t.Parallel()
	msg := strings.Join([]string{
		"R0311: bind f0612, c0613",
		"",
		"Verdict: approve",
		"Trace: .trackers/z-nile/rafts/done/R0311/trace.md",
		"",
		"Issue: f0612 +10/-2 0.1m deliver 100 tokens gemini-4-neon-medium",
		"Session: claude unmeasured; agy tokens=100 in=80 out=20",
		"Co-authored-by: Phil <phil@example.invalid>",
		"",
	}, "\n")
	parsed, ok := ParseBindMessage(msg)
	if !ok {
		t.Fatalf("expected valid bind message to parse")
	}
	if parsed.RaftID != "R0311" || len(parsed.IssueIDs) != 2 || parsed.IssueIDs[0] != "f0612" || parsed.IssueIDs[1] != "c0613" || parsed.Verdict != "approve" || parsed.TracePath != ".trackers/z-nile/rafts/done/R0311/trace.md" {
		t.Fatalf("unexpected parsed bind message: %+v", parsed)
	}

	bad := []string{
		"",
		"R0311: bind f0612, f0612\n\nVerdict: approve\nTrace: .trackers/z-nile/rafts/done/R0311/trace.md\n",
		"R0311: bind f0612\n\nVerdict: revise\nTrace: .trackers/z-nile/rafts/done/R0311/trace.md\n",
		"R0311: bind f0612\n\nVerdict: approve\n",
		"R0311: bind f0612\n\nTrace: .trackers/z-nile/rafts/done/R0311/trace.md\n",
		"R0311: bind f0612\n\nVerdict: approve\nVerdict: approve\nTrace: .trackers/z-nile/rafts/done/R0311/trace.md\n",
		"R0311: bind f0612\n\nVerdict: approve\nTrace: .trackers/z-nile/rafts/done/R0311/trace.md\nUnexpected: line\n",
		"f0612: regular finish commit\n",
	}
	for _, s := range bad {
		if got, ok := ParseBindMessage(s); ok {
			t.Errorf("ParseBindMessage(%q) = %+v, want false", s, got)
		}
	}
}

func TestIsPostFinishPath(t *testing.T) {
	t.Parallel()
	members := map[string]bool{"c0010": true, "f0020": true}
	allow := []string{
		".trackers/z-nile/rafts/active/R0010/trace.md",
		".trackers/z-nile/rafts/active/R0010/final-review-001.md",
		".trackers/z-nile/rafts/active/R0010/spend.md",
		".trackers/z-nile/rafts/active/R0010/spend.d/writer.tsv",
		".trackers/z-nile/issues/active/c0010/approval.md",
		".trackers/z-nile/issues/active/f0020/provenance.md",
		".trackers/z-nile/issues/active/c0010/c0010.md",
	}
	for _, p := range allow {
		if !IsPostFinishPath(p, "R0010", members) {
			t.Errorf("IsPostFinishPath(%q) = false, want true", p)
		}
	}
	deny := []string{
		".trackers/z-nile/rafts/active/R0010/check.sh",
		".trackers/z-nile/rafts/active/R0010/CHECK.SH",
		".trackers/z-nile/issues/active/c0010/check.sh",
		".trackers/z-nile/issues/active/c0010/acceptance/a.spec.luau",
		".trackers/z-nile/issues/active/c0010/Acceptance/a.spec.luau",
		".trackers/z-nile/issues/active/c0099/approval.md",
		".trackers/z-nile/rafts/active/R0099/trace.md",
		".trackers/z-nile/issues/active/c0010/.models.toml",
		"z-nile/engine/bindvet.luau",
	}
	for _, p := range deny {
		if IsPostFinishPath(p, "R0010", members) {
			t.Errorf("IsPostFinishPath(%q) = true, want false", p)
		}
	}
}

func TestJudgeBindDelta(t *testing.T) {
	t.Parallel()
	msg := BindMsg{
		RaftID:    "R0010",
		IssueIDs:  []string{"c0020"},
		Verdict:   "approve",
		TracePath: ".trackers/pickman/rafts/done/R0010/trace.md",
	}
	memberRoots := map[string]string{"c0020": ".trackers/pickman"}
	memberHomes := map[string]string{"c0020": "pickman"}
	blobs := map[string]string{
		"raftdoc":     "---\nid: R0010\nstatus: active-a-b-c\n---\n# R0010\n",
		"raftdocdone": "---\nid: R0010\nstatus: done-x-y-z\n---\n# R0010\n",
		"issuedoc":    "---\nid: c0020\nstatus: active-a-b-c\n---\n# c0020\n",
		"checkold":    "# .trackers/pickman/issues/active/c0020\nfinish\n",
		"checknew":    "# .trackers/pickman/issues/done/c0020\nfinish\n",
		"accblob":     "--!strict\nreturn true\n",
		"spendold":    "# Spend: R0010 demo\n\nold\n",
		"spendnew":    "# Spend: R0010 demo\n\nrewritten summary\n",
		"provnew":     "# Provenance\n\n| when | event | actor | detail |\n|---|---|---|---|\n| 2026-12-15 | delivered | human:p | raft=R0010 |\n",
		"badspend":    "# Not a spend header\n",
	}
	readBlob := func(b string) (string, bool) {
		v, ok := blobs[b]
		return v, ok
	}
	baseTree := Tree{
		".trackers/pickman/rafts/active/R0010/R0010.md":                "raftdoc",
		".trackers/pickman/rafts/active/R0010/spend.md":                "spendold",
		".trackers/pickman/issues/active/c0020/c0020.md":               "issuedoc",
		".trackers/pickman/issues/active/c0020/check.sh":               "checkold",
		".trackers/pickman/issues/active/c0020/acceptance/a.spec.luau": "accblob",
	}
	resultTree := Tree{
		".trackers/pickman/rafts/done/R0010/R0010.md":       "raftdocdone",
		".trackers/pickman/rafts/done/R0010/spend.md":       "spendnew",
		".trackers/pickman/issues/done/c0020/c0020.md":      "issuedoc",
		".trackers/pickman/issues/done/c0020/check.sh":      "checknew",
		".trackers/pickman/issues/done/c0020/provenance.md": "provnew",
		"pickman/tests/acceptance/c0020/a.spec.luau":        "accblob",
	}
	entries := []Entry{
		{OldMode: "100644", NewMode: noMode, OldBlob: "raftdoc", NewBlob: "0", Status: "D", Path: ".trackers/pickman/rafts/active/R0010/R0010.md"},
		{OldMode: "100644", NewMode: noMode, OldBlob: "spendold", NewBlob: "0", Status: "D", Path: ".trackers/pickman/rafts/active/R0010/spend.md"},
		{OldMode: "100644", NewMode: noMode, OldBlob: "issuedoc", NewBlob: "0", Status: "D", Path: ".trackers/pickman/issues/active/c0020/c0020.md"},
		{OldMode: "100755", NewMode: noMode, OldBlob: "checkold", NewBlob: "0", Status: "D", Path: ".trackers/pickman/issues/active/c0020/check.sh"},
		{OldMode: "100644", NewMode: noMode, OldBlob: "accblob", NewBlob: "0", Status: "D", Path: ".trackers/pickman/issues/active/c0020/acceptance/a.spec.luau"},
		{OldMode: noMode, NewMode: "100644", OldBlob: "0", NewBlob: "raftdocdone", Status: "A", Path: ".trackers/pickman/rafts/done/R0010/R0010.md"},
		{OldMode: noMode, NewMode: "100644", OldBlob: "0", NewBlob: "spendnew", Status: "A", Path: ".trackers/pickman/rafts/done/R0010/spend.md"},
		{OldMode: noMode, NewMode: "100644", OldBlob: "0", NewBlob: "issuedoc", Status: "A", Path: ".trackers/pickman/issues/done/c0020/c0020.md"},
		{OldMode: noMode, NewMode: "100755", OldBlob: "0", NewBlob: "checknew", Status: "A", Path: ".trackers/pickman/issues/done/c0020/check.sh"},
		{OldMode: noMode, NewMode: "100644", OldBlob: "0", NewBlob: "provnew", Status: "A", Path: ".trackers/pickman/issues/done/c0020/provenance.md"},
		{OldMode: noMode, NewMode: "100644", OldBlob: "0", NewBlob: "accblob", Status: "A", Path: "pickman/tests/acceptance/c0020/a.spec.luau"},
	}
	if why := JudgeBindDelta(entries, baseTree, resultTree, readBlob, msg, ".trackers/pickman", "pickman", memberRoots, memberHomes); why != "" {
		t.Fatalf("valid bind delta rejected: %s", why)
	}

	// Empty raftHome must fail closed.
	if why := JudgeBindDelta(entries, baseTree, resultTree, readBlob, msg, ".trackers/pickman", "", memberRoots, memberHomes); why == "" || !strings.Contains(why, "missing home for raft") {
		t.Fatalf("empty raftHome: want missing home error, got %q", why)
	}

	// Extra smuggled source file must fail closed.
	smuggled := append(append([]Entry(nil), entries...), Entry{
		OldMode: noMode, NewMode: "100644", OldBlob: "0", NewBlob: "accblob", Status: "A", Path: "pickman/src/evil.luau",
	})
	if why := JudgeBindDelta(smuggled, baseTree, resultTree, readBlob, msg, ".trackers/pickman", "pickman", memberRoots, memberHomes); why == "" {
		t.Fatal("smuggled source file was accepted")
	}

	// Tampered promoted acceptance spec blob must fail closed.
	tampered := append([]Entry(nil), entries...)
	tampered[len(tampered)-1].NewBlob = "badspend"
	if why := JudgeBindDelta(tampered, baseTree, resultTree, readBlob, msg, ".trackers/pickman", "pickman", memberRoots, memberHomes); why == "" {
		t.Fatal("tampered promoted acceptance blob was accepted")
	}

	// Raft spend.md without "# Spend: R0010" header must fail closed.
	badSpend := append([]Entry(nil), entries...)
	badSpend[6].NewBlob = "badspend"
	if why := JudgeBindDelta(badSpend, baseTree, resultTree, readBlob, msg, ".trackers/pickman", "pickman", memberRoots, memberHomes); why == "" {
		t.Fatal("malformed raft spend.md header was accepted")
	}
}

func TestIsPostFinishPathAllowsLateHarvestAndLessons(t *testing.T) {
	t.Parallel()
	members := map[string]bool{"c0316": true}
	accept := []string{
		".trackers/z-nile/rafts/active/R0490/harvest.md",
		".trackers/z-nile/issues/active/c0316/harvest.md",
		"z-nile/skills/zz-execute/lessons/late-harvest-lesson.md",
		"skills/zz-rules/lessons/wait-before-shortening-check.md",
	}
	for _, p := range accept {
		if !IsPostFinishPath(p, "R0490", members) {
			t.Errorf("IsPostFinishPath(%q, R0490) = false, want true", p)
		}
	}
	reject := []string{
		".trackers/z-nile/rafts/active/R0999/harvest.md",
		".trackers/z-nile/issues/active/c0999/harvest.md",
		".trackers/z-nile/issues/active/c0316/sub/harvest.md",
		".claude/skills/zz-execute/lessons/late-harvest-lesson.md",
		"z-nile/skills/zz-execute/SKILL.md",
		"z-nile/skills/graduated.tsv",
		"z-nile/skills/zz-execute/lessons/sub/foo.md",
		"z-nile/skills/zz-execute/lessons/foo.txt",
		"z-nile/skills/zz-execute/lessons/../foo.md",
		"z-nile/go/internal/cmd/trace/trace.go",
	}
	for _, p := range reject {
		if IsPostFinishPath(p, "R0490", members) {
			t.Errorf("IsPostFinishPath(%q, R0490) = true, want false", p)
		}
	}
}
