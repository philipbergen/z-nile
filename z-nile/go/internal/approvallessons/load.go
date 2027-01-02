package approvallessons

import (
	"context"
	"sort"
	"strings"

	"znile/internal/gitx"
	"znile/internal/projects"
)

const originMainRef = "origin/main"

// isIssueID reports whether s matches the canonical issue ID format ([fdc]NNNN).
func isIssueID(s string) bool {
	if len(s) != 5 {
		return false
	}
	if s[0] != 'f' && s[0] != 'd' && s[0] != 'c' {
		return false
	}
	for i := 1; i < 5; i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// parseIssueFile splits a path relative to <root>/issues/ into its issue ID and leaf filename.
func parseIssueFile(rel string) (id, file string, ok bool) {
	parts := strings.Split(rel, "/")
	switch len(parts) {
	case 2:
		if isIssueID(parts[0]) {
			return parts[0], parts[1], true
		}
	case 3:
		if (parts[0] == "active" || parts[0] == "done") && isIssueID(parts[1]) {
			return parts[1], parts[2], true
		}
	}
	return "", "", false
}

// LoadFromOrigin reads human approval and rejection history strictly from origin/main across all registered project roots.
func LoadFromOrigin(ctx context.Context, dir string, env []string, reg projects.Registry) ([]TicketHistory, []string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	reader := gitx.SessionReader(ctx, gitx.ReaderOptions{
		Dir:   dir,
		Env:   env,
		Files: true,
	})
	if reader == nil {
		reader = gitx.NewReader(ctx, gitx.ReaderOptions{
			Dir:   dir,
			Env:   env,
			Files: true,
		})
		defer reader.Close()
	}
	if _, ok, err := reader.Resolve(originMainRef); err != nil {
		return nil, nil, err
	} else if !ok {
		return nil, nil, nil
	}

	type rawTicket struct {
		id          string
		docOID      string
		approvalOID string
		provOID     string
		reworkOID   string
	}
	byID := make(map[string]*rawTicket)

	for _, root := range reg.Roots() {
		entries, ok, err := reader.Walk(originMainRef + ":" + root + "/issues")
		if err != nil {
			return nil, nil, err
		}
		if !ok {
			continue
		}
		for _, e := range entries {
			if e.Type != "blob" {
				continue
			}
			id, file, ok := parseIssueFile(e.Path)
			if !ok {
				continue
			}
			var slot *string
			t := byID[id]
			switch file {
			case id + ".md":
				if t == nil {
					t = &rawTicket{id: id}
					byID[id] = t
				}
				slot = &t.docOID
			case "approval.md":
				if t == nil {
					t = &rawTicket{id: id}
					byID[id] = t
				}
				slot = &t.approvalOID
			case "provenance.md":
				if t == nil {
					t = &rawTicket{id: id}
					byID[id] = t
				}
				slot = &t.provOID
			case "rework.md":
				if t == nil {
					t = &rawTicket{id: id}
					byID[id] = t
				}
				slot = &t.reworkOID
			default:
				continue
			}
			if *slot == "" {
				*slot = e.OID
			}
		}
	}

	ids := make([]string, 0, len(byID))
	for id, t := range byID {
		if t.approvalOID == "" && t.provOID == "" && t.reworkOID == "" {
			continue
		}
		ids = append(ids, id)
	}
	sort.Strings(ids)

	readBlob := func(oid string) (string, error) {
		if oid == "" {
			return "", nil
		}
		obj, ok, err := reader.Read(oid)
		if err != nil || !ok {
			return "", err
		}
		return string(obj.Data), nil
	}

	records := make([]TicketHistory, 0, len(ids))
	var warnings []string
	for _, id := range ids {
		t := byID[id]
		doc, err := readBlob(t.docOID)
		if err != nil {
			return nil, warnings, err
		}
		appText, err := readBlob(t.approvalOID)
		if err != nil {
			return nil, warnings, err
		}
		provText, err := readBlob(t.provOID)
		if err != nil {
			return nil, warnings, err
		}
		reworkText, err := readBlob(t.reworkOID)
		if err != nil {
			return nil, warnings, err
		}
		rec, ws := RecordFromTexts(id, doc, appText, provText, reworkText)
		warnings = append(warnings, ws...)
		if rec.Approved || len(rec.Rejections) > 0 {
			records = append(records, rec)
		}
	}
	return records, warnings, nil
}
