package approve

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"znile/internal/approvalrules"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/stateutil"
	"znile/internal/projects"
	"znile/internal/publish"
	"znile/internal/store"
	"znile/internal/trackerfmt"
)

func loadRulesFromOrigin(ctx context.Context, env guardutil.Env, root string) (approvalrules.RulesFile, bool, error) {
	empty := approvalrules.RulesFile{Version: approvalrules.SchemaVersion}
	if root == "" {
		return empty, false, nil
	}
	if _, _, code, err := cli.GitRun(ctx, env.RepoRoot, env.Environ, "rev-parse", "--verify", "--quiet", originMain); err != nil || code != 0 {
		return empty, false, nil
	}
	r, err := newReader(ctx, env)
	if err != nil {
		return empty, false, err
	}
	text, ok, err := r.text(originMain, root+"/"+approvalrules.FileName)
	if err != nil {
		return empty, true, err
	}
	if !ok {
		return empty, false, nil
	}
	rf, perr := approvalrules.Parse(text)
	if perr != nil {
		return empty, true, perr
	}
	return rf, true, nil
}

func collectRuleHistory(ctx context.Context, env guardutil.Env, root string) ([]approvalrules.HistoryTicket, error) {
	r, err := newReader(ctx, env)
	if err != nil {
		return nil, err
	}
	t := r.at(originMain)
	if t == nil {
		return nil, nil
	}
	type issueRef struct {
		id, dir, doc string
	}
	var refs []issueRef
	var paths []string
	prefix := root + "/issues/"
	for _, p := range t.under(root + "/issues") {
		rel, ok := strings.CutPrefix(p, prefix)
		if !ok {
			continue
		}
		for _, statePrefix := range []string{"active/", "done/", ""} {
			rest := strings.TrimPrefix(rel, statePrefix)
			if statePrefix != "" && rest == rel {
				continue
			}
			id, file, hasSlash := strings.Cut(rest, "/")
			if !hasSlash || strings.Contains(file, "/") || !store.IsIssueID(id) || file != id+".md" {
				continue
			}
			dir := strings.TrimSuffix(p, "/"+file)
			refs = append(refs, issueRef{id: id, dir: dir, doc: p})
			paths = append(paths, p, dir+"/"+query.ApprovalFile, dir+"/"+provenanceFile, dir+"/"+stateutil.ReworkFile)
			break
		}
	}
	if len(refs) == 0 {
		return nil, nil
	}
	var existingPaths []string
	for _, p := range paths {
		if _, found := slices.BinarySearch(t.paths, p); found {
			existingPaths = append(existingPaths, p)
		}
	}
	if err := r.fetch(originMain, existingPaths); err != nil {
		return nil, err
	}
	blobs := r.copyBlobs(originMain, existingPaths)

	out := make([]approvalrules.HistoryTicket, 0, len(refs))
	for _, ref := range refs {
		doc := blobs[ref.doc]
		front := cli.LenientFront(doc)
		typ := front["type"]
		risk := front["risk"]
		trib := front["tributary"]
		mode, merr := trackerfmt.ResolveApprovalMode(front["approval"], risk, typ, r.preCodeOff)
		if merr != nil {
			mode = front["approval"]
		}
		humanApproved := false
		if appText, ok := blobs[ref.dir+"/"+query.ApprovalFile]; ok {
			if rows, aerr := query.ParseApproval(appText); aerr == nil {
				for _, row := range rows {
					who := strings.TrimSpace(row.Who)
					if who != "" && !strings.HasPrefix(who, "agent:") && !strings.HasPrefix(who, "dispatch:") {
						humanApproved = true
						break
					}
				}
			}
		}
		if !humanApproved {
			if provText, ok := blobs[ref.dir+"/"+provenanceFile]; ok {
				if rows, perr := stateutil.ParseProvenance(provText); perr == nil {
					for _, row := range rows {
						if row.Event == "approved" && strings.HasPrefix(row.Actor, "human:") {
							humanApproved = true
							break
						}
					}
				}
			}
		}
		humanApprovals := 0
		if humanApproved {
			humanApprovals = 1
		}
		humanRejects := 0
		if rwText, ok := blobs[ref.dir+"/"+stateutil.ReworkFile]; ok {
			entries, rerr := stateutil.ParseRework(rwText)
			if rerr != nil {
				humanRejects = 1
			} else {
				humanRejects = len(entries)
			}
		}
		out = append(out, approvalrules.HistoryTicket{
			ID:             ref.id,
			Type:           typ,
			Risk:           risk,
			Tributary:      trib,
			ApprovalMode:   mode,
			HumanApprovals: humanApprovals,
			HumanRejects:   humanRejects,
		})
	}
	return out, nil
}

func (c *command) ruleRoots(project string) ([]string, error) {
	reg, err := projects.Load(c.env.RepoRoot)
	if err != nil {
		return nil, err
	}
	if project != "" {
		p, ok := reg.Named(project)
		if !ok {
			return nil, stateutil.CLIFailf("approve: unknown project %q", project)
		}
		return []string{p.Root}, nil
	}
	root, err := c.projectRoot()
	if err != nil {
		return nil, err
	}
	if root != "" {
		return []string{root}, nil
	}
	return reg.Roots(), nil
}

func statusRank(status string) int {
	switch status {
	case approvalrules.StatusApproved:
		return 0
	case approvalrules.StatusProposed:
		return 1
	case approvalrules.StatusRejected:
		return 2
	case approvalrules.StatusRevoked:
		return 3
	default:
		return 4
	}
}

func formatRuleLine(r approvalrules.Rule) string {
	parts := []string{fmt.Sprintf("%-8s  %s", r.Status, r.ID)}
	if len(r.Types) > 0 {
		parts = append(parts, "type="+strings.Join(r.Types, ","))
	}
	if len(r.Risks) > 0 {
		parts = append(parts, "risk="+strings.Join(r.Risks, ","))
	}
	if len(r.Tributaries) > 0 {
		parts = append(parts, "tributary="+strings.Join(r.Tributaries, ","))
	}
	if len(r.ApprovalModes) > 0 {
		parts = append(parts, "approval_mode="+strings.Join(r.ApprovalModes, ","))
	}
	if r.MaxSize > 0 {
		parts = append(parts, fmt.Sprintf("max_size=%d", r.MaxSize))
	}
	if len(r.PathPrefixes) > 0 {
		parts = append(parts, "path_prefixes="+strings.Join(r.PathPrefixes, ","))
	}
	parts = append(parts, fmt.Sprintf("evidence=%d", r.EvidenceCount))
	if r.Summary != "" {
		parts = append(parts, r.Summary)
	}
	return strings.Join(parts, "  ")
}

func (c *command) showRules(project string) (int, error) {
	roots, err := c.ruleRoots(project)
	if err != nil {
		return 0, err
	}
	if cli.HasOrigin(c.ctx, c.env.RepoRoot, c.env.Environ) {
		c.fetchMain()
	}
	hadErr := false
	for _, root := range roots {
		if len(roots) > 1 {
			c.say("[%s]", root)
		}
		rf, _, lerr := loadRulesFromOrigin(c.ctx, c.env, root)
		if lerr != nil {
			c.warn("%s/%s: %v (failing closed to high-risk)", root, approvalrules.FileName, lerr)
			hadErr = true
			continue
		}
		history, herr := collectRuleHistory(c.ctx, c.env, root)
		if herr != nil {
			return 0, herr
		}
		proposals := approvalrules.Propose(history, rf, approvalrules.ProposeConfig{})
		combined := make([]approvalrules.Rule, 0, len(rf.Rules)+len(proposals))
		combined = append(combined, rf.Rules...)
		combined = append(combined, proposals...)
		slices.SortFunc(combined, func(a, b approvalrules.Rule) int {
			if statusRank(a.Status) != statusRank(b.Status) {
				if statusRank(a.Status) < statusRank(b.Status) {
					return -1
				}
				return 1
			}
			return strings.Compare(a.ID, b.ID)
		})
		if len(combined) == 0 {
			c.say("no approval rules or proposals")
			continue
		}
		for _, r := range combined {
			c.say("%s", formatRuleLine(r))
		}
	}
	if hadErr {
		return 1, nil
	}
	return 0, nil
}

func (c *command) humanRuleActor() (string, error) {
	name, _, _ := stateutil.TryGit(c.ctx, c.env, "config", "--get", "user.name")
	who := strings.TrimSpace(strings.NewReplacer("\t", " ", "\r", " ", "\n", " ").Replace(name))
	if who == "" {
		return "", stateutil.CLIFail("approve needs a git identity (git config user.name)")
	}
	return stateutil.ProvenanceHuman(who), nil
}

func (c *command) decideRule(action, ruleID, project string) (int, error) {
	if err := c.refuseAgent(ruleID, fmt.Sprintf("zn approve --rule-%s %s", action, ruleID)); err != nil {
		return 0, err
	}
	if action != "approve" && action != "reject" && action != "revoke" {
		return 0, stateutil.CLIFailf("approve: unknown rule action %q", action)
	}
	if !approvalrules.ValidRuleID(ruleID) {
		return 0, stateutil.CLIFailf("approve: invalid rule id %q (must match ^[a-z][a-z0-9-]{0,39}$)", ruleID)
	}
	if !cli.HasOrigin(c.ctx, c.env.RepoRoot, c.env.Environ) {
		return 0, stateutil.CLIFail("approve: publishing approval rules requires an origin remote")
	}
	if !stateutil.Publishing(c.ctx, c.env.RepoRoot, c.env.Environ, c.env.Stderr) {
		return 0, stateutil.CLIFail("approve: publishing is disabled; cannot update approval-rules.toml")
	}
	roots, err := c.ruleRoots(project)
	if err != nil {
		return 0, err
	}
	if len(roots) != 1 {
		return 0, stateutil.CLIFail("approve: specify --project <name> when running rule commands outside a project folder")
	}
	root := roots[0]

	c.fetchMain()
	rf, _, lerr := loadRulesFromOrigin(c.ctx, c.env, root)
	if lerr != nil {
		return 0, stateutil.CLIFailf("%s/%s: %v (fix it by pull request first)", root, approvalrules.FileName, lerr)
	}

	idx := slices.IndexFunc(rf.Rules, func(r approvalrules.Rule) bool { return r.ID == ruleID })
	wasStored := idx >= 0
	var origRule approvalrules.Rule
	var target approvalrules.Rule
	found := false
	if idx >= 0 {
		origRule = rf.Rules[idx]
		target = rf.Rules[idx]
		found = true
	} else if action == "approve" || action == "reject" {
		history, herr := collectRuleHistory(c.ctx, c.env, root)
		if herr != nil {
			return 0, herr
		}
		for _, p := range approvalrules.Propose(history, rf, approvalrules.ProposeConfig{}) {
			if p.ID == ruleID {
				target = p
				found = true
				break
			}
		}
	}
	if !found {
		return 0, stateutil.CLIFailf("approve: rule %s not found on origin/main or in live proposals", ruleID)
	}

	prevStatus := target.Status
	switch action {
	case "approve":
		if prevStatus == approvalrules.StatusApproved {
			return 0, stateutil.CLIFailf("approve: rule %s is already approved", ruleID)
		}
		target.Status = approvalrules.StatusApproved
	case "reject":
		if prevStatus == approvalrules.StatusApproved {
			return 0, stateutil.CLIFailf("approve: rule %s is approved; use zn approve --rule-revoke %s", ruleID, ruleID)
		}
		if prevStatus != approvalrules.StatusProposed {
			return 0, stateutil.CLIFailf("approve: rule %s is %s, not proposed", ruleID, prevStatus)
		}
		target.Status = approvalrules.StatusRejected
	case "revoke":
		if prevStatus != approvalrules.StatusApproved {
			return 0, stateutil.CLIFailf("approve: rule %s is %s, not approved", ruleID, prevStatus)
		}
		target.Status = approvalrules.StatusRevoked
	}

	actor, err := c.humanRuleActor()
	if err != nil {
		return 0, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if action == "approve" {
		target.ApprovedBy = actor
		target.ApprovedAt = now
	} else {
		target.DecidedBy = actor
		target.DecidedAt = now
	}
	if err := approvalrules.ValidateRule(target); err != nil {
		return 0, stateutil.CLIFailf("approve: %v", err)
	}

	c.say("rule %s: %s -> %s", ruleID, prevStatus, target.Status)
	c.say("  %s", formatRuleLine(target))
	if len(target.EvidenceIDs) > 0 {
		c.say("  evidence ids: %s", strings.Join(target.EvidenceIDs, ", "))
	}
	if !c.confirm("Publish rule %s (%s)?", ruleID, action) {
		c.say("rule %s unchanged", ruleID)
		return 0, nil
	}

	rulesPath := root + "/" + approvalrules.FileName
	wantStatus := target.Status
	checkSnapshot := func(oldRF approvalrules.RulesFile) error {
		at := slices.IndexFunc(oldRF.Rules, func(r approvalrules.Rule) bool { return r.ID == ruleID })
		if wasStored {
			if at < 0 {
				return fmt.Errorf("rule %s was removed concurrently on origin/main; re-run zn approve --rules", ruleID)
			}
			if !approvalrules.RulesEqual(oldRF.Rules[at], origRule) {
				return fmt.Errorf("rule %s changed concurrently on origin/main; re-run zn approve --rules", ruleID)
			}
			return nil
		}
		if at >= 0 {
			return fmt.Errorf("rule %s was added concurrently on origin/main (status %s); re-run zn approve --rules", ruleID, oldRF.Rules[at].Status)
		}
		return nil
	}
	build := func(snap publish.Snapshot) ([]publish.Change, error) {
		next := approvalrules.RulesFile{Version: approvalrules.SchemaVersion}
		if raw, has, rerr := snap.Read(rulesPath); rerr != nil {
			return nil, rerr
		} else if has {
			parsed, perr := approvalrules.Parse(raw)
			if perr != nil {
				return nil, perr
			}
			next = parsed
		}
		if err := checkSnapshot(next); err != nil {
			return nil, err
		}
		if at := slices.IndexFunc(next.Rules, func(r approvalrules.Rule) bool { return r.ID == ruleID }); at >= 0 {
			next.Rules[at] = target
		} else {
			next.Rules = append(next.Rules, target)
		}
		rendered, rerr := approvalrules.Render(next)
		if rerr != nil {
			return nil, rerr
		}
		return []publish.Change{{Path: rulesPath, Content: rendered, Mode: "100644"}}, nil
	}
	guard := publish.GuardOptions{
		ValidateApprovalRules: func(path, root, existing string, hasExisting bool, content string) error {
			oldRF := approvalrules.RulesFile{Version: approvalrules.SchemaVersion}
			if hasExisting {
				parsedOld, perr := approvalrules.Parse(existing)
				if perr != nil {
					return perr
				}
				oldRF = parsedOld
			}
			if err := checkSnapshot(oldRF); err != nil {
				return err
			}
			newRF, perr := approvalrules.Parse(content)
			if perr != nil {
				return perr
			}
			return approvalrules.ValidateSingleRuleDelta(oldRF, newRF, ruleID, wantStatus)
		},
	}
	msg := func() string { return fmt.Sprintf("tracker: approve-rule %s %s", ruleID, action) }
	if _, err := stateutil.PublishCommit(c.ctx, c.env, build, msg, publish.Options{Guard: guard, Env: c.env.Environ}); err != nil {
		return 0, stateutil.CLIFailf("approve: publishing %s failed: %v", rulesPath, err)
	}
	c.afterPublish(ruleID)
	c.say("published rule %s: %s (%s)", ruleID, target.Status, rulesPath)
	return 0, nil
}
