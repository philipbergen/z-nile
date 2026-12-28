package newcmd

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/frontmatter"
	"znile/internal/projects"
	"znile/internal/publish"
	"znile/internal/store"
)

func publishAddedInRaft(
	ctx context.Context,
	e guardutil.Env,
	tracker *store.Tracker,
	raft store.Item,
	prefix, issueType, slug, customTitle, foundVal, beforeVal, approvalMode, cohort string,
	opts map[string][]string,
) error {
	root := raft.Root
	raftID := raft.ID
	chosen := ""
	place := "last"
	if beforeVal != "" {
		place = "before " + beforeVal
	}
	build := func(snap publish.Snapshot) ([]publish.Change, error) {
		if !slices.Contains(snap.Roots, root) {
			return nil, fmt.Errorf("%s is not a project root in origin/main's %s", root, projects.File)
		}
		raftDoc, hasRaft, rerr := snap.Read(raft.Doc)
		if rerr != nil {
			return nil, rerr
		}
		if !hasRaft {
			return nil, fmt.Errorf("%s is not active on origin/main", raftID)
		}
		ids := stateutil.IDsOf(snap.Paths, store.KindIssue)
		ids = append(ids, stateutil.LocalIDs(e.RepoRoot, tracker.Registry, "issue")...)
		n, hasCounter, raise, rerr := stateutil.ReserveID("issue", ids, snap.Read, snap.Counter)
		if rerr != nil {
			return nil, rerr
		}
		if !hasCounter {
			n = stateutil.NextLegacyNumber(ids)
		}
		chosen = store.FormatID(prefix, n)
		title := stateutil.SlugToTitle(slug)
		if customTitle != "" {
			title = customTitle
		}
		vars := map[string]string{
			"ID":       chosen,
			"TYPE":     issueType,
			"TITLE":    title,
			"SLUG":     slug,
			"RAFT":     raftID,
			"EMERGENT": "true",
			"DATE":     stateutil.TodayLocal(),
		}
		docTmpl, terr := stateutil.RenderTemplateFile(e.RepoRoot, stateutil.TemplatesDir+"/issue/doc.md", vars)
		if terr != nil {
			return nil, terr
		}
		doc, derr := stateutil.WithDescAndFixes(docTmpl, opts)
		if derr != nil {
			return nil, derr
		}
		rParsed, perr := frontmatter.Parse(raftDoc)
		if perr != nil {
			return nil, fmt.Errorf("%s: invalid frontmatter: %w", raftID, perr)
		}
		raftStatus, _ := rParsed.Get("status")
		if !strings.HasPrefix(raftStatus, "active-") {
			var serr error
			raftStatus, serr = cli.CryptoStamp("active")
			if serr != nil {
				return nil, serr
			}
		}
		doc, derr = stateutil.WithFront(doc, "status", raftStatus)
		if derr != nil {
			return nil, derr
		}
		doc, derr = stateutil.WithFront(doc, "waits", "approval")
		if derr != nil {
			return nil, derr
		}
		doc, derr = stateutil.WithFront(doc, "found", foundVal)
		if derr != nil {
			return nil, derr
		}
		doc, derr = stateutil.WithFront(doc, "idea", "finding")
		if derr != nil {
			return nil, derr
		}
		if beforeVal != "" {
			doc, derr = stateutil.WithFront(doc, "before", beforeVal)
			if derr != nil {
				return nil, derr
			}
		}
		if approvalMode != "" {
			doc, derr = stateutil.WithFront(doc, "approval", approvalMode)
			if derr != nil {
				return nil, derr
			}
		}
		if cohort != "" {
			doc, derr = stateutil.WithFront(doc, "cohort", cohort)
			if derr != nil {
				return nil, derr
			}
		}
		oldIssuesRaw, _ := rParsed.Get("issues")
		oldList := frontmatter.IDList(oldIssuesRaw)
		newList := append(append([]string(nil), oldList...), chosen)
		if err := rParsed.Set("issues", "["+strings.Join(newList, ", ")+"]"); err != nil {
			return nil, err
		}
		checkText, cerr := stateutil.RenderTemplateFile(e.RepoRoot, stateutil.TemplatesDir+"/issue/check.sh", vars)
		if cerr != nil {
			return nil, cerr
		}
		changes := []publish.Change{
			{
				Path:    fmt.Sprintf("%s/issues/active/%s/%s.md", root, chosen, chosen),
				Content: doc,
			},
			{
				Path:    fmt.Sprintf("%s/issues/active/%s/check.sh", root, chosen),
				Content: checkText,
				Mode:    "100755",
			},
			{
				Path:    raft.Doc,
				Content: string(rParsed.Bytes()),
			},
		}
		if raise != nil {
			changes = append(changes, *raise)
		}
		return changes, nil
	}

	guardOpts := stateutil.GuardOptions(nil)
	guardOpts.ValidateDocEdit = func(_, id, existing, content string) (bool, error) {
		if id != raftID {
			return false, nil
		}
		was, err := frontmatter.Parse(existing)
		if err != nil {
			return true, err
		}
		now, err := frontmatter.Parse(content)
		if err != nil {
			return true, err
		}
		oldRaw, _ := was.Get("issues")
		newRaw, _ := now.Get("issues")
		oldList := frontmatter.IDList(oldRaw)
		newList := frontmatter.IDList(newRaw)
		if len(newList) != len(oldList)+1 || newList[len(newList)-1] != chosen {
			return true, fmt.Errorf("adding a waiting issue appends only %s to %s issues:", chosen, raftID)
		}
		for i := range oldList {
			if newList[i] != oldList[i] {
				return true, fmt.Errorf("adding a waiting issue preserves %s issues: order", raftID)
			}
		}
		if err := was.Set("issues", newRaw); err != nil {
			return true, err
		}
		if string(was.Bytes()) != content {
			return true, fmt.Errorf("adding a waiting issue changes only the issues: line of %s", raftID)
		}
		return true, nil
	}
	_, perr := stateutil.PublishCommit(ctx, e, build, func() string {
		return fmt.Sprintf("tracker: add %s to %s (%s)", chosen, raftID, place)
	}, publish.Options{
		Guard: guardOpts,
		Env:   e.Environ,
	})
	if perr != nil {
		return stateutil.CLIFailf("new: could not publish %s to %s on origin/main: %s", chosen, raftID, perr.Error())
	}
	fmt.Fprintf(e.Stdout, "%s waits for approval in %s, %s: tell the user\n", chosen, raftID, place)
	return nil
}
