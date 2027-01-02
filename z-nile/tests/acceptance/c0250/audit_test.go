package audit

import (
	"strings"
	"testing"
)

func c0250AuditTree(files map[string]string) Tree {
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

func c0250ValidEscalation(item string) string {
	return "# Escalation: " + item + "\nItem: " + item + "\nReason: design-gap\nFrom: preparing\nStage: design\nAvoidable: not-avoidable\nAvoidable reason: surfaced during design\nActor: human:Ada\nWhen: 2026-12-20 03:00\n\n## Question\nPick one.\n\n## What was tried\nTried A.\n\n## Open findings or error\nError.\n\n## Options\n- retry: retry (recommended)\n\n## Resume\n./zn resolve " + item + " retry --answer \"<your answer>\"\n"
}

func TestC0250AuditBlockedInvariants(t *testing.T) {
	t.Parallel()
	base := func() map[string]string {
		return map[string]string{
			"z-nile/projects.toml": "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n",
			".trackers/next":       "issue 20 a-b\nraft 20 c-d\n",
		}
	}
	// Clean blocked item.
	clean := base()
	clean[".trackers/z-nile/issues/c0010/c0010.md"] = "---\nid: c0010\ntype: chore\nslug: a\nstatus: blocked-a-b-c\nblocked: design-gap\n---\n"
	clean[".trackers/z-nile/issues/c0010/escalation.md"] = c0250ValidEscalation("c0010")
	for _, p := range RunAuditTree(c0250AuditTree(clean)) {
		if p.Level == "error" {
			t.Errorf("clean blocked item had error: %+v", p)
		}
	}

	// Missing blocked: names ./zn block.
	noKey := base()
	noKey[".trackers/z-nile/issues/c0010/c0010.md"] = "---\nid: c0010\ntype: chore\nslug: a\nstatus: blocked-a-b-c\n---\n"
	noKey[".trackers/z-nile/issues/c0010/escalation.md"] = c0250ValidEscalation("c0010")
	if !c0250HasErr(RunAuditTree(c0250AuditTree(noKey)), "./zn block") {
		t.Error("expected error naming ./zn block for blocked item without blocked:")
	}

	// Missing note names ./zn block.
	noNote := base()
	noNote[".trackers/z-nile/issues/c0010/c0010.md"] = "---\nid: c0010\ntype: chore\nslug: a\nstatus: blocked-a-b-c\nblocked: design-gap\n---\n"
	if !c0250HasErr(RunAuditTree(c0250AuditTree(noNote)), "./zn block") {
		t.Error("expected error naming ./zn block for blocked item without escalation.md")
	}

	// Already-resolved note on a blocked item names ./zn block.
	resolved := base()
	resolved[".trackers/z-nile/issues/c0010/c0010.md"] = "---\nid: c0010\ntype: chore\nslug: a\nstatus: blocked-a-b-c\nblocked: design-gap\n---\n"
	resolved[".trackers/z-nile/issues/c0010/escalation.md"] = c0250ValidEscalation("c0010") + "\n## Resolution\nDecision: retry\nAnswer: none\nBy: human:Ada\nWhen: 2026-12-20 04:00\n"
	if !c0250HasErr(RunAuditTree(c0250AuditTree(resolved)), "./zn block") {
		t.Error("expected error naming ./zn block for blocked item with resolved note")
	}

	// blocked: on non-blocked item names ./zn resolve.
	stale := base()
	stale[".trackers/z-nile/issues/c0010/c0010.md"] = "---\nid: c0010\ntype: chore\nslug: a\nstatus: new-a-b-c\nblocked: design-gap\n---\n"
	if !c0250HasErr(RunAuditTree(c0250AuditTree(stale)), "./zn resolve") {
		t.Error("expected error naming ./zn resolve for blocked: on non-blocked item")
	}

	// Reason outside closed list names ./zn resolve.
	badReason := base()
	badReason[".trackers/z-nile/issues/c0010/c0010.md"] = "---\nid: c0010\ntype: chore\nslug: a\nstatus: blocked-a-b-c\nblocked: bogus\n---\n"
	badReason[".trackers/z-nile/issues/c0010/escalation.md"] = c0250ValidEscalation("c0010")
	if !c0250HasErr(RunAuditTree(c0250AuditTree(badReason)), "./zn resolve") {
		t.Error("expected error naming ./zn resolve for unknown blocked: reason")
	}
}

func c0250HasErr(probs []Problem, substr string) bool {
	for _, p := range probs {
		if p.Level == "error" && strings.Contains(p.Message, substr) {
			return true
		}
	}
	return false
}
