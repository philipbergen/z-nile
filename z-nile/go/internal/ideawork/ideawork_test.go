package ideawork

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
)

func TestPureImports(t *testing.T) {
	t.Parallel()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "ideawork.go", nil, parser.ParseComments)
	if err != nil {
		t.Fatalf("parse ideawork.go: %v", err)
	}
	for _, imp := range f.Imports {
		p := strings.Trim(imp.Path.Value, `"`)
		if p == "os" || p == "os/exec" || strings.Contains(p, "internal/cmd") {
			t.Fatalf("forbidden import %q in ideawork.go", p)
		}
	}
	for _, decl := range f.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Name.IsExported() && fn.Doc == nil {
			t.Fatalf("exported func %s missing doc comment", fn.Name.Name)
		}
	}
	raw, err := os.ReadFile("ideawork.go")
	if err != nil {
		t.Fatalf("read ideawork.go: %v", err)
	}
	if strings.Contains(string(raw), "OpenLinesMature") {
		t.Fatalf("OpenLinesMature must not exist in ideawork.go")
	}
}

func TestClassifyIdeaState(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name           string
		status, design string
		ideaKey        string
		pending        int
		want           IdeaState
	}{
		{"queued", "new-a-b-c", "draft", "queued", 0, StateQueued},
		{"requeued overrides pending", "new-a-b-c", "draft", "queued", 2, StateQueued},
		{"unchallenged", "new-a-b-c", "draft", "unchallenged", 0, StateUnchallenged},
		{"needs ruling", "new-a-b-c", "draft", "challenged", 1, StateNeedsRuling},
		{"challenged", "new-a-b-c", "draft", "challenged", 0, StateChallenged},
		{"in design ready", "prepared-a-b-c", "ready", "challenged", 0, StateInDesign},
		{"in design reviewed", "new-a-b-c", "reviewed", "challenged", 0, StateInDesign},
		{"closed empty", "closed-a-b-c", "draft", "challenged", 0, ""},
		{"legacy draft no idea key", "new-a-b-c", "draft", "", 0, ""},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := ClassifyIdeaState(tc.status, tc.design, tc.ideaKey, tc.pending); got != tc.want {
				t.Fatalf("ClassifyIdeaState(%q,%q,%q,%d) = %q, want %q", tc.status, tc.design, tc.ideaKey, tc.pending, got, tc.want)
			}
		})
	}
}

func TestIsCaptured(t *testing.T) {
	t.Parallel()
	if !IsCaptured("challenged", false) {
		t.Fatal("challenged must be captured")
	}
	if !IsCaptured("", false) {
		t.Fatal("legacy empty idea key must be captured")
	}
	if !IsCaptured("queued", true) {
		t.Fatal("queued with existing review must be captured")
	}
	if IsCaptured("queued", false) {
		t.Fatal("fresh queued without review must not be captured")
	}
	if IsCaptured("unchallenged", false) {
		t.Fatal("unchallenged without review must not be captured")
	}
}

func TestBasisDigestAndReviewBasis(t *testing.T) {
	t.Parallel()
	d1 := BasisDigest("ticket f0001 and c0002 and d0003 and R0004")
	d2 := BasisDigest("ticket f9999 and c8888 and d7777 and R6666")
	if len(d1) != 64 || d1 != d2 {
		t.Fatalf("BasisDigest must be 64-hex and mask IDs: %q vs %q", d1, d2)
	}
	review := "# Idea review 001\nBasis: " + d1 + "\n\n## Findings\n\nnone\n\n## Verdict\n\napprove\n"
	if got := ReviewBasis(review); got != d1 {
		t.Fatalf("ReviewBasis = %q, want %q", got, d1)
	}
	if got := ReviewBasis("# Idea review 001\n\n## Findings\nBasis: " + d1 + "\n"); got != "" {
		t.Fatalf("ReviewBasis must ignore Basis inside Findings: %q", got)
	}
}

func TestSanitizeMarkdownLines(t *testing.T) {
	t.Parallel()
	got, err := SanitizeMarkdownLines("line 1\r\n## heading\r---\n--- rest\n")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "line 1\n  ## heading\n  ---\n  --- rest\n"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if _, err := SanitizeMarkdownLines("bad\x00byte"); err == nil {
		t.Fatal("expected error for NUL byte")
	}
	if _, err := SanitizeMarkdownLines("bad\x07bell"); err == nil {
		t.Fatal("expected error for control byte")
	}
}

const sampleDoc = `---
id: c0005
type: chore
title: Legacy ticket
slug: legacy-ticket
raft: 
depends_on: []
tributary: ui
emergent: false
design: draft
risk: normal
created: 2026-12-01
status: new-alpha-beta-gamma
---

# c0005: Legacy ticket

## Problem
- Old problem.

## Non-goals
- Keep simple.

## Solution
- Old solution.

## Open to the human
none
`

func TestApplyIdeaEditAndValidatePublish(t *testing.T) {
	t.Parallel()
	// Captured scope change without ScopeDecision must fail naming scope decision.
	_, err := ApplyIdeaEdit(sampleDoc, true, EditInput{Problem: "Changed.", HasProblem: true, Today: "2026-12-26"})
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "scope decision") {
		t.Fatalf("expected scope decision error, got %v", err)
	}
	// Captured scope change with ScopeDecision succeeds and appends Scope decision line.
	res, err := ApplyIdeaEdit(sampleDoc, true, EditInput{
		Title:         "Updated title",
		HasTitle:      true,
		Tributary:     "pipeline",
		HasTributary:  true,
		Problem:       "Changed problem.",
		HasProblem:    true,
		ScopeDecision: `Owner narrowed "scope"`,
		Today:         "2026-12-26",
	})
	if err != nil {
		t.Fatalf("ApplyIdeaEdit: %v", err)
	}
	if !res.ScopeChanged || !strings.Contains(res.Content, `Scope decision (user, 2026-12-26):`) {
		t.Fatalf("missing scope decision in result:\n%s", res.Content)
	}
	if !strings.Contains(res.Content, "title: Updated title") || !strings.Contains(res.Content, "# c0005: Updated title") {
		t.Fatalf("title not updated:\n%s", res.Content)
	}
	if !strings.Contains(res.Content, "tributary: pipeline") {
		t.Fatalf("tributary not updated:\n%s", res.Content)
	}
	if err := ValidatePublishIdeaDoc(sampleDoc, res.Content); err != nil {
		t.Fatalf("ValidatePublishIdeaDoc rejected valid edit: %v", err)
	}
	// Dropping a recorded Scope decision must fail ValidatePublishIdeaDoc.
	dropped := strings.Replace(res.Content, res.ScopeLine+"\n", "", 1)
	if err := ValidatePublishIdeaDoc(res.Content, dropped); err == nil {
		t.Fatal("ValidatePublishIdeaDoc must reject dropping an existing Scope decision")
	}
	// Changing non-idea frontmatter must fail ValidatePublishIdeaDoc.
	badFront := strings.Replace(res.Content, "risk: normal", "risk: easy", 1)
	if err := ValidatePublishIdeaDoc(sampleDoc, badFront); err == nil {
		t.Fatal("ValidatePublishIdeaDoc must reject changing risk:")
	}
	// Changing ## Open to the human must fail ValidatePublishIdeaDoc.
	badSec := strings.Replace(res.Content, "## Open to the human\nnone", "## Open to the human\n- F1: removed", 1)
	if err := ValidatePublishIdeaDoc(sampleDoc, badSec); err == nil {
		t.Fatal("ValidatePublishIdeaDoc must reject editing ## Open to the human")
	}
	// Boundary: title > MaxTitleBytes refused; == MaxTitleBytes accepted.
	okTitle := strings.Repeat("a", MaxTitleBytes)
	if _, err := ApplyIdeaEdit(sampleDoc, false, EditInput{Title: okTitle, HasTitle: true}); err != nil {
		t.Fatalf("expected MaxTitleBytes title to pass: %v", err)
	}
	if _, err := ApplyIdeaEdit(sampleDoc, false, EditInput{Title: okTitle + "a", HasTitle: true}); err == nil {
		t.Fatal("expected MaxTitleBytes+1 title to fail")
	}
}

func TestApplyIdeaChallengeAndPreserveScopeDecisions(t *testing.T) {
	t.Parallel()
	out, err := ApplyIdeaChallenge(sampleDoc)
	if err != nil {
		t.Fatalf("ApplyIdeaChallenge: %v", err)
	}
	if !strings.Contains(out, "\nidea: queued\n") {
		t.Fatalf("expected idea: queued in:\n%s", out)
	}
	if err := ValidatePublishIdeaDoc(sampleDoc, out); err != nil {
		t.Fatalf("ValidatePublishIdeaDoc rejected challenge: %v", err)
	}
	// Already having idea: challenged -> replaced with idea: queued without touching other lines.
	chalDoc := strings.Replace(sampleDoc, "status: new-alpha-beta-gamma\n", "idea: challenged\nstatus: new-alpha-beta-gamma\n", 1)
	out2, err := ApplyIdeaChallenge(chalDoc)
	if err != nil {
		t.Fatalf("ApplyIdeaChallenge challenged: %v", err)
	}
	if out2 != strings.Replace(chalDoc, "idea: challenged", "idea: queued", 1) {
		t.Fatalf("ApplyIdeaChallenge modified unexpected lines:\n%s", out2)
	}
	// Non-draft document refused.
	readyDoc := strings.Replace(chalDoc, "design: draft", "design: ready", 1)
	if _, err := ApplyIdeaChallenge(readyDoc); err == nil {
		t.Fatal("ApplyIdeaChallenge must refuse design: ready")
	}
	// PreserveScopeDecisions re-appends missing lines.
	withScope := strings.Replace(chalDoc, "- Old problem.\n", "- Old problem.\n\nScope decision (user, 2026-12-09): \"Keep invariant\"\nDecided with the user (2026-12-10): \"Stay simple\"\n", 1)
	preserved := PreserveScopeDecisions(withScope, chalDoc)
	if !strings.Contains(preserved, `Scope decision (user, 2026-12-09): "Keep invariant"`) ||
		!strings.Contains(preserved, `Decided with the user (2026-12-10): "Stay simple"`) {
		t.Fatalf("PreserveScopeDecisions dropped lines:\n%s", preserved)
	}
}

func TestErrStateConflictAndGuardHardening(t *testing.T) {
	t.Parallel()
	base := "---\nid: f0050\ntype: feature\ntitle: Guard test\nslug: guard-test\ndesign: draft\nidea: challenged\nstatus: new-a-b-c\n---\n\n# f0050: Guard test\n\n## Problem\n- old problem\n\n## Solution\n- old solution\n\n## Non-goals\n- none\n\n## Design\n\n## Open to the human\nnone\n"
	closed := strings.Replace(base, "status: new-a-b-c", "status: closed-a-b-c", 1)
	ready := strings.Replace(base, "design: draft", "design: ready", 1)
	active := strings.Replace(base, "status: new-a-b-c", "status: active-a-b-c", 1)

	for name, doc := range map[string]string{"closed": closed, "ready": ready, "active": active} {
		if _, err := ApplyIdeaEdit(doc, true, EditInput{Title: "New", HasTitle: true, ScopeDecision: "s", Today: "2026-12-27"}); !errors.Is(err, ErrStateConflict) {
			t.Fatalf("ApplyIdeaEdit(%s) err = %v, want ErrStateConflict", name, err)
		}
		if _, err := ApplyIdeaChallenge(doc); !errors.Is(err, ErrStateConflict) {
			t.Fatalf("ApplyIdeaChallenge(%s) err = %v, want ErrStateConflict", name, err)
		}
	}
	// Deleting empty non-idea section must fail.
	delEmpty := strings.Replace(base, "## Design\n\n", "", 1)
	if err := ValidatePublishIdeaDoc(base, delEmpty); err == nil {
		t.Fatal("ValidatePublishIdeaDoc must refuse deleting empty ## Design section")
	}
	// Adding empty unknown section must fail.
	addEmpty := base + "\n## Extra\n"
	if err := ValidatePublishIdeaDoc(base, addEmpty); err == nil {
		t.Fatal("ValidatePublishIdeaDoc must refuse adding empty ## Extra section")
	}
	// Duplicate non-idea heading injection must fail.
	dupHead := strings.Replace(base, "## Open to the human\nnone\n", "## Open to the human\n- spoof\n## Open to the human\nnone\n", 1)
	if err := ValidatePublishIdeaDoc(base, dupHead); err == nil {
		t.Fatal("ValidatePublishIdeaDoc must refuse duplicate ## Open to the human heading")
	}
	// Fenced ## heading inside Solution must not split sections.
	fencedBase := strings.Replace(base, "- old solution\n", "- old solution\n```md\n## Open to the human\nexample\n```\n", 1)
	fencedAfter := strings.Replace(fencedBase, "- old solution\n", "- new solution\n", 1)
	if err := ValidatePublishIdeaDoc(fencedBase, fencedAfter); err != nil {
		t.Fatalf("ValidatePublishIdeaDoc must ignore fenced ## headings: %v", err)
	}
}

func TestApplyIdeaEditUnchangedTitlePreservesH1(t *testing.T) {
	t.Parallel()
	// Frontmatter title differs from H1 line, as on real backlog tickets edited with --title.
	doc := "---\nid: f0567\ntype: feature\ntitle: Optional WebAuthn passkey hardware-touch signing for approvals\nslug: webauthn-passkey-approvals\ndesign: draft\nidea: challenged\nstatus: new-a-b-c\n---\n\n# f0567: Webauthn passkey approvals\n\n## Problem\n- Old problem.\n\n## Solution\n- Old solution.\n\n## Non-goals\n- none\n"
	res, err := ApplyIdeaEdit(doc, true, EditInput{
		HasTitle:      true,
		Title:         "Optional WebAuthn passkey hardware-touch signing for approvals",
		HasProblem:    true,
		Problem:       "- Updated problem.",
		HasTributary:  true,
		Tributary:     "security",
		ScopeDecision: "Clarified problem statement",
		Today:         "2026-12-27",
	})
	if err != nil {
		t.Fatalf("ApplyIdeaEdit unchanged title: %v", err)
	}
	if !strings.Contains(res.Content, "# f0567: Webauthn passkey approvals\n") {
		t.Fatalf("unchanged title must preserve original H1 line:\n%s", res.Content)
	}
	if err := ValidatePublishIdeaDoc(doc, res.Content); err != nil {
		t.Fatalf("ValidatePublishIdeaDoc rejected non-title edit with divergent H1: %v", err)
	}
	// Changing title updates both frontmatter and H1 and still passes ValidatePublishIdeaDoc.
	res2, err := ApplyIdeaEdit(doc, true, EditInput{
		HasTitle:      true,
		Title:         "Passkey hardware approvals",
		ScopeDecision: "Shortened title",
		Today:         "2026-12-27",
	})
	if err != nil {
		t.Fatalf("ApplyIdeaEdit changed title: %v", err)
	}
	if !strings.Contains(res2.Content, "title: Passkey hardware approvals\n") || !strings.Contains(res2.Content, "# f0567: Passkey hardware approvals\n") {
		t.Fatalf("changed title must update frontmatter and H1:\n%s", res2.Content)
	}
	if err := ValidatePublishIdeaDoc(doc, res2.Content); err != nil {
		t.Fatalf("ValidatePublishIdeaDoc rejected changed title: %v", err)
	}
}

func TestApplyIdeaEditFenceAwareSections(t *testing.T) {
	t.Parallel()
	doc := "---\nid: f0060\ntype: feature\ntitle: Fenced sections\nslug: fenced-sections\ndesign: draft\nidea: challenged\nstatus: new-a-b-c\n---\n\n# f0060: Fenced sections\n\n## Problem\n- old problem\n```md\n## Solution\nfake fenced solution\n```\n\n## Solution\n- old solution\n~~~md\n## Open to the human\nexample\n~~~\n\n## Non-goals\n- none\n\n## Open to the human\nnone\n"
	res, err := ApplyIdeaEdit(doc, true, EditInput{
		HasSolution:   true,
		Solution:      "- updated solution\n```md\n## Open to the human\nstill fenced\n```",
		ScopeDecision: "Updated solution with fenced heading",
		Today:         "2026-12-27",
	})
	if err != nil {
		t.Fatalf("ApplyIdeaEdit fenced: %v", err)
	}
	if !strings.Contains(res.Content, "fake fenced solution") {
		t.Fatalf("edit corrupted fenced block inside ## Problem:\n%s", res.Content)
	}
	if strings.Contains(res.Content, "example\n~~~") {
		t.Fatalf("old fenced block inside ## Solution was left orphaned:\n%s", res.Content)
	}
	if err := ValidatePublishIdeaDoc(doc, res.Content); err != nil {
		t.Fatalf("ValidatePublishIdeaDoc rejected fence-aware edit: %v", err)
	}
	// Editing ## Problem preserves real ## Solution verbatim.
	res2, err := ApplyIdeaEdit(doc, true, EditInput{
		HasProblem:    true,
		Problem:       "- new problem",
		ScopeDecision: "Replaced problem",
		Today:         "2026-12-27",
	})
	if err != nil {
		t.Fatalf("ApplyIdeaEdit fenced problem: %v", err)
	}
	if !strings.Contains(res2.Content, "## Solution\n- old solution\n~~~md\n## Open to the human\nexample\n~~~\n") {
		t.Fatalf("editing ## Problem altered real ## Solution:\n%s", res2.Content)
	}
	if err := ValidatePublishIdeaDoc(doc, res2.Content); err != nil {
		t.Fatalf("ValidatePublishIdeaDoc rejected problem edit on fenced doc: %v", err)
	}
}
