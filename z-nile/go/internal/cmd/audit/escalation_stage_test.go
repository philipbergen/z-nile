package audit

import (
	"strings"
	"testing"
)

func testEscalationAuditTree(files map[string]string) Tree {
	return Tree{
		Root: ".",
		ReadFile: func(rel string) ([]byte, bool) {
			s, ok := files[rel]
			return []byte(s), ok
		},
		ReadDir: func(rel string) ([]DirEntry, bool) {
			prefix := strings.TrimSuffix(rel, "/") + "/"
			seen := map[string]bool{}
			var out []DirEntry
			for p := range files {
				if !strings.HasPrefix(p, prefix) {
					continue
				}
				rest := strings.TrimPrefix(p, prefix)
				name, _, isDir := strings.Cut(rest, "/")
				if seen[name] {
					continue
				}
				seen[name] = true
				out = append(out, DirEntry{Name: name, IsDir: isDir})
			}
			return out, len(out) > 0
		},
		IsFile: func(rel string) bool { _, ok := files[rel]; return ok },
		IsDir: func(rel string) bool {
			prefix := strings.TrimSuffix(rel, "/") + "/"
			for p := range files {
				if strings.HasPrefix(p, prefix) {
					return true
				}
			}
			return false
		},
		FilesUnder: func(dir string) []string { return nil },
	}
}

func TestAuditChecksBlockedEscalationStageFields(t *testing.T) {
	t.Parallel()
	base := func(doc, note string) Tree {
		files := map[string]string{
			"z-nile/projects.toml":                   "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n",
			".trackers/next":                         "issue 20 a-b\nraft 20 c-d\n",
			".trackers/z-nile/issues/c0010/c0010.md": doc,
		}
		if note != "" {
			files[".trackers/z-nile/issues/c0010/escalation.md"] = note
		}
		return testEscalationAuditTree(files)
	}
	blockedDoc := "---\nid: c0010\ntype: chore\nslug: a\nstatus: blocked-a-b-c\nblocked: design-gap\n---\n"
	body := "\n## Question\nPick one.\n\n## What was tried\nTried A.\n\n## Open findings or error\nError.\n\n## Options\n- retry: retry (recommended)\n"
	hasBadNote := func(probs []Problem) bool {
		for _, p := range probs {
			if p.Level == "error" && p.Code == "blocked-bad-note" {
				return true
			}
		}
		return false
	}

	// Blocked item missing Stage:, design missing Avoidable:/reason, or non-design with Avoidable: fail audit.
	badNotes := map[string]string{
		"missing stage":            "Item: c0010\nReason: design-gap\nFrom: preparing\n" + body,
		"design missing avoidable": "Item: c0010\nReason: design-gap\nFrom: preparing\nStage: design\nAvoidable reason: why\n" + body,
		"design missing reason":    "Item: c0010\nReason: design-gap\nFrom: preparing\nStage: design\nAvoidable: not-avoidable\n" + body,
		"impl with avoidable":      "Item: c0010\nReason: red-gate\nFrom: preparing\nStage: implementation\nAvoidable: avoidable\n" + body,
	}
	for name, note := range badNotes {
		if !hasBadNote(RunAuditTree(base(blockedDoc, note))) {
			t.Errorf("case %q: expected blocked-bad-note error", name)
		}
	}

	// Valid blocked design note passes audit.
	goodNote := "Item: c0010\nReason: design-gap\nFrom: preparing\nStage: design\nAvoidable: not-avoidable\nAvoidable reason: api\n" + body
	for _, p := range RunAuditTree(base(blockedDoc, goodNote)) {
		if p.Level == "error" {
			t.Errorf("valid blocked note got error: %+v", p)
		}
	}

	// Non-blocked item carrying a pre-c0321 resolved note without Stage: still passes audit.
	unblockedDoc := "---\nid: c0010\ntype: chore\nslug: a\nstatus: new-a-b-c\n---\n"
	legacyResolved := "Item: c0010\nReason: design-gap\nFrom: preparing\n" + body + "\n## Resolution\nDecision: retry\nAnswer: ok\nBy: human:Ada\nWhen: 2026-12-20 04:00\n"
	for _, p := range RunAuditTree(base(unblockedDoc, legacyResolved)) {
		if p.Level == "error" {
			t.Errorf("non-blocked legacy resolved note got error: %+v", p)
		}
	}
}
