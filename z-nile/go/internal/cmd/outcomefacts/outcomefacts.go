// Package outcomefacts collects qualifying merged changes, review findings, approvals, and outcomes.md ledgers from git and tracker files.
package outcomefacts

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/query"
	"znile/internal/fsx"
	"znile/internal/host"
	"znile/internal/outcomes"
	"znile/internal/store"
	"znile/internal/trackerfmt"
)

var (
	bindSubjectRe  = regexp.MustCompile(`^(R\d{4}): bind `)
	raftIDRe       = regexp.MustCompile(`\bR\d{4}\b`)
	issueIDRe      = regexp.MustCompile(`\b[fdc]\d{4}\b`)
	issueReviewRe  = regexp.MustCompile(`^(?:design-review|review)-\d{3}\.md$`)
	raftReviewRe   = regexp.MustCompile(`^(?:final-review|review)-\d{3}\.md$`)
	hexCommitSHARe = regexp.MustCompile(`^[0-9a-fA-F]{7,64}$`)
)

type parsedCommit struct {
	sha     string
	parents string
	at      int64
	subject string
	body    string
	paths   []string
}

type itemMeta struct {
	item      *store.Item
	risk      string
	issueType string
	explicit  string
	raft      string
	approved  bool
}

type metaCache struct {
	tr      *store.Tracker
	issues  map[string]itemMeta
	rafts   map[string]*store.Item
	members map[string][]string
}

func newMetaCache(tr *store.Tracker) *metaCache {
	return &metaCache{
		tr:      tr,
		issues:  make(map[string]itemMeta),
		rafts:   make(map[string]*store.Item),
		members: make(map[string][]string),
	}
}

func (c *metaCache) findPreferringDone(id string, kind store.Kind) (*store.Item, error) {
	for _, st := range []store.State{store.StateDone, store.StateActive, store.StateBacklog} {
		for _, root := range c.tr.Roots() {
			relDir := store.DirFor(kind, st, id, root)
			absDir := filepath.Join(c.tr.BaseDir, filepath.FromSlash(relDir))
			if info, err := os.Stat(absDir); err != nil || !info.IsDir() {
				continue
			}
			relDoc := relDir + "/" + id + ".md"
			if info, err := os.Stat(filepath.Join(c.tr.BaseDir, filepath.FromSlash(relDoc))); err != nil || info.IsDir() {
				continue
			}
			slug := ""
			if fm, ferr := c.tr.ReadFront(relDoc); ferr == nil && fm != nil {
				slug, _ = fm.Get("slug")
			}
			return &store.Item{
				ID:    id,
				Kind:  kind,
				State: st,
				Dir:   relDir,
				Doc:   relDoc,
				Slug:  slug,
				Root:  root,
			}, nil
		}
	}
	return c.tr.Find(id)
}

func (c *metaCache) issue(id string) (itemMeta, bool) {
	if m, ok := c.issues[id]; ok {
		return m, m.item != nil
	}
	it, err := c.findPreferringDone(id, store.KindIssue)
	if err != nil || it == nil || it.Kind != store.KindIssue {
		c.issues[id] = itemMeta{}
		return itemMeta{}, false
	}
	m := itemMeta{item: it}
	if fm, ferr := c.tr.ReadFront(it.Doc); ferr == nil && fm != nil {
		m.risk, _ = fm.Get("risk")
		m.issueType, _ = fm.Get("type")
		m.explicit, _ = fm.Get("approval")
		m.raft, _ = fm.Get("raft")
	}
	if m.issueType == "" {
		if t, ok := store.TypeForPrefix(id[:1]); ok {
			m.issueType = t
		}
	}
	if raw, rerr := os.ReadFile(filepath.Join(c.tr.BaseDir, filepath.FromSlash(it.Dir), "approval.md")); rerr == nil {
		if rows, perr := query.ParseApproval(string(raw)); perr == nil && len(rows) > 0 {
			m.approved = true
		}
	}
	c.issues[id] = m
	return m, true
}

func (c *metaCache) raft(id string) (*store.Item, bool) {
	if it, ok := c.rafts[id]; ok {
		return it, it != nil
	}
	it, err := c.findPreferringDone(id, store.KindRaft)
	if err != nil || it == nil || it.Kind != store.KindRaft {
		c.rafts[id] = nil
		return nil, false
	}
	c.rafts[id] = it
	return it, true
}

func (c *metaCache) raftMembers(rid string) []string {
	if ids, ok := c.members[rid]; ok {
		return ids
	}
	items, err := c.tr.Members(rid)
	if err != nil {
		c.members[rid] = nil
		return nil
	}
	ids := make([]string, 0, len(items))
	for _, it := range items {
		ids = append(ids, it.ID)
	}
	slices.Sort(ids)
	c.members[rid] = slices.Compact(ids)
	return c.members[rid]
}

func projectHomes(tr *store.Tracker) []string {
	homes := make([]string, 0, len(tr.Registry.Projects))
	for _, p := range tr.Registry.Projects {
		if p.Home != "" {
			homes = append(homes, p.Home)
		}
	}
	return homes
}

func qualifyingPathspecs(homes []string) []string {
	var specs []string
	for _, h := range homes {
		if h == "." {
			specs = append(specs, "src", "tests")
			continue
		}
		specs = append(specs, h+"/src", h+"/tests")
		if h == "z-nile" {
			specs = append(specs, "z-nile/go")
		}
	}
	return specs
}

func rootForHome(tr *store.Tracker, home string) string {
	for _, p := range tr.Registry.Projects {
		if p.Home == home {
			return p.Root
		}
	}
	return ""
}

func targetRef(ctx context.Context, root string, env []string, explicit string) (string, bool) {
	if explicit != "" {
		out, _, code, err := cli.GitRun(ctx, root, env, "rev-parse", "--verify", "--quiet", explicit)
		if err == nil && code == 0 && strings.TrimSpace(out) != "" {
			return explicit, true
		}
		return "", false
	}
	for _, cand := range []string{"origin/main", "HEAD"} {
		out, _, code, err := cli.GitRun(ctx, root, env, "rev-parse", "--verify", "--quiet", cand)
		if err == nil && code == 0 && strings.TrimSpace(out) != "" {
			return cand, true
		}
	}
	return "", false
}

func parseGitLogZ(raw string) ([]parsedCommit, error) {
	idx := strings.IndexByte(raw, '\x1e')
	if idx < 0 {
		return nil, nil
	}
	chunks := strings.Split(raw[idx+1:], "\x1e")
	out := make([]parsedCommit, 0, len(chunks))
	for _, ch := range chunks {
		if ch == "" {
			continue
		}
		fields := strings.Split(ch, "\x00")
		if len(fields) < 4 {
			continue
		}
		sha := strings.ToLower(strings.TrimSpace(fields[0]))
		parents := strings.TrimSpace(fields[1])
		ci := strings.TrimSpace(fields[2])
		body := strings.ReplaceAll(fields[3], "\r\n", "\n")
		t, err := time.Parse(time.RFC3339, ci)
		if err != nil {
			return nil, fmt.Errorf("commit %s has unreadable committer date %q: %w", sha, ci, err)
		}
		subject := body
		if nl := strings.IndexByte(body, '\n'); nl >= 0 {
			subject = body[:nl]
		}
		subject = strings.TrimSpace(subject)
		var paths []string
		for _, p := range fields[4:] {
			p = strings.Trim(p, "\r\n")
			if p != "" {
				paths = append(paths, p)
			}
		}
		out = append(out, parsedCommit{
			sha:     sha,
			parents: parents,
			at:      t.UTC().Unix(),
			subject: subject,
			body:    body,
			paths:   paths,
		})
	}
	return out, nil
}

func excludedSubject(subject string) bool {
	return strings.HasPrefix(subject, "watch-net:") || strings.HasPrefix(subject, "tracker: compact")
}

func uniqueSorted(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := slices.Clone(in)
	slices.Sort(out)
	return slices.Compact(out)
}

func linkIDs(mc *metaCache, commit parsedCommit) (issueIDs, raftIDs []string) {
	if m := bindSubjectRe.FindStringSubmatch(commit.subject); m != nil {
		rid := m[1]
		raftIDs = append(raftIDs, rid)
		if ids := issueIDRe.FindAllString(commit.subject, -1); len(ids) > 0 {
			issueIDs = append(issueIDs, ids...)
		} else if ids := issueIDRe.FindAllString(commit.body, -1); len(ids) > 0 {
			issueIDs = append(issueIDs, ids...)
		} else {
			issueIDs = append(issueIDs, mc.raftMembers(rid)...)
		}
		return uniqueSorted(issueIDs), uniqueSorted(raftIDs)
	}
	rids := raftIDRe.FindAllString(commit.body, -1)
	raftIDs = append(raftIDs, rids...)
	if ids := issueIDRe.FindAllString(commit.body, -1); len(ids) > 0 {
		issueIDs = append(issueIDs, ids...)
	} else {
		for _, rid := range rids {
			issueIDs = append(issueIDs, mc.raftMembers(rid)...)
		}
	}
	return uniqueSorted(issueIDs), uniqueSorted(raftIDs)
}

func buildChange(mc *metaCache, preCodeOff bool, commit parsedCommit) (outcomes.MergedChange, []string, []string) {
	issueIDs, raftIDs := linkIDs(mc, commit)
	var metas []itemMeta
	for _, id := range issueIDs {
		if m, ok := mc.issue(id); ok {
			metas = append(metas, m)
			if m.raft != "" && raftIDRe.MatchString(m.raft) {
				raftIDs = append(raftIDs, m.raft)
			}
		}
	}
	raftIDs = uniqueSorted(raftIDs)
	if len(metas) == 0 {
		return outcomes.MergedChange{
			SHA:       commit.sha,
			MergedAt:  commit.at,
			Risk:      "unknown",
			Approval:  "unknown:unapproved",
			HasTicket: false,
		}, issueIDs, raftIDs
	}
	risks := make([]string, 0, len(metas))
	modes := make([]string, 0, len(metas))
	invalidApproval := false
	approved := false
	for _, m := range metas {
		risks = append(risks, m.risk)
		mode, err := trackerfmt.ResolveApprovalMode(m.explicit, m.risk, m.issueType, preCodeOff)
		if err != nil {
			invalidApproval = true
		} else {
			modes = append(modes, mode)
		}
		if m.approved {
			approved = true
		}
	}
	riskTier := outcomes.HighestRisk(risks)
	strictMode := "unknown"
	if !invalidApproval && len(modes) > 0 {
		strictMode = trackerfmt.StrictestApproval(modes)
	}
	return outcomes.MergedChange{
		SHA:       commit.sha,
		MergedAt:  commit.at,
		Risk:      riskTier,
		Approval:  outcomes.FormatApproval(strictMode, approved),
		HasTicket: true,
	}, issueIDs, raftIDs
}

func readItemFindings(baseDir, itemID, relDir string, pat *regexp.Regexp) ([]string, error) {
	absDir := filepath.Join(baseDir, filepath.FromSlash(relDir))
	entries, err := os.ReadDir(absDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	names := make([]string, 0)
	for _, e := range entries {
		if e.IsDir() || !pat.MatchString(e.Name()) {
			continue
		}
		names = append(names, e.Name())
	}
	slices.Sort(names)
	var out []string
	for _, name := range names {
		raw, err := os.ReadFile(filepath.Join(absDir, name))
		if err != nil {
			return nil, err
		}
		stem := strings.TrimSuffix(name, ".md")
		for _, f := range trackerfmt.ParseFindings(string(raw)) {
			out = append(out, fmt.Sprintf("%s/%s:%s[%s]", itemID, stem, f.ID, f.Severity))
		}
	}
	return out, nil
}

func collectFindings(mc *metaCache, issueIDs, raftIDs []string) ([]string, error) {
	var all []string
	for _, rid := range raftIDs {
		it, ok := mc.raft(rid)
		if !ok {
			continue
		}
		fs, err := readItemFindings(mc.tr.BaseDir, rid, it.Dir, raftReviewRe)
		if err != nil {
			return nil, err
		}
		all = append(all, fs...)
	}
	for _, id := range issueIDs {
		m, ok := mc.issue(id)
		if !ok {
			continue
		}
		fs, err := readItemFindings(mc.tr.BaseDir, id, m.item.Dir, issueReviewRe)
		if err != nil {
			return nil, err
		}
		all = append(all, fs...)
	}
	return uniqueSorted(all), nil
}

// CollectChanges scans first-parent commits of ref (default origin/main, falling back to HEAD) for qualifying code changes.
func CollectChanges(ctx context.Context, root string, env []string, tr *store.Tracker, ref string) ([]outcomes.MergedChange, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	target, ok := targetRef(ctx, root, env, ref)
	if !ok {
		return nil, nil
	}
	homes := projectHomes(tr)
	specs := qualifyingPathspecs(homes)
	if len(specs) == 0 {
		return nil, nil
	}
	args := []string{"log", "--first-parent", "-m", "--no-renames", "-z", "--format=%x1e%H%x00%P%x00%cI%x00%B%x00", "--name-only", target, "--"}
	args = append(args, specs...)
	stdout, stderr, code, err := cli.GitRun(ctx, root, env, args...)
	if err != nil || code != 0 {
		msg := strings.TrimSpace(stderr)
		if msg == "" && err != nil {
			msg = err.Error()
		}
		return nil, fmt.Errorf("git log %s: %s", target, msg)
	}
	commits, err := parseGitLogZ(stdout)
	if err != nil {
		return nil, err
	}
	settings, _ := host.ReadOriginSettings(ctx, root, env)
	preCodeOff := settings.PreCodeApproval == host.SwitchOff
	mc := newMetaCache(tr)
	seen := make(map[string]bool, len(commits))
	out := make([]outcomes.MergedChange, 0, len(commits))
	for _, c := range commits {
		if seen[c.sha] || c.parents == "" || excludedSubject(c.subject) {
			continue
		}
		qual := false
		for _, p := range c.paths {
			if _, ok := outcomes.QualifyingPath(p, homes); ok {
				qual = true
				break
			}
		}
		if !qual {
			continue
		}
		seen[c.sha] = true
		ch, _, _ := buildChange(mc, preCodeOff, c)
		out = append(out, ch)
	}
	return out, nil
}

// ResolveChange resolves one qualifying commit reachable from origin/main (falling back to HEAD) along with its findings and project root.
func ResolveChange(ctx context.Context, root string, env []string, tr *store.Tracker, sha string) (outcomes.MergedChange, []string, string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	sha = strings.TrimSpace(sha)
	if !hexCommitSHARe.MatchString(sha) {
		return outcomes.MergedChange{}, nil, "", fmt.Errorf("invalid commit sha %q: must be 7 to 64 hex characters", sha)
	}
	target, ok := targetRef(ctx, root, env, "")
	if !ok {
		return outcomes.MergedChange{}, nil, "", fmt.Errorf("no origin/main or HEAD ref available to resolve %s", sha)
	}
	fullOut, _, code, err := cli.GitRun(ctx, root, env, "rev-parse", "--verify", "--quiet", sha+"^{commit}")
	fullSHA := strings.ToLower(strings.TrimSpace(fullOut))
	if err != nil || code != 0 || fullSHA == "" {
		return outcomes.MergedChange{}, nil, "", fmt.Errorf("commit %s not found in repository", sha)
	}
	if _, _, aCode, aErr := cli.GitRun(ctx, root, env, "merge-base", "--is-ancestor", fullSHA, target); aErr != nil || aCode != 0 {
		return outcomes.MergedChange{}, nil, "", fmt.Errorf("commit %s is not reachable from %s", fullSHA, target)
	}
	targetOut, _, tCode, tErr := cli.GitRun(ctx, root, env, "rev-parse", "--verify", "--quiet", target+"^{commit}")
	targetSHA := strings.ToLower(strings.TrimSpace(targetOut))
	if tErr != nil || tCode != 0 || targetSHA == "" {
		return outcomes.MergedChange{}, nil, "", fmt.Errorf("could not resolve target ref %s", target)
	}
	if fullSHA != targetSHA {
		pOut, _, pCode, pErr := cli.GitRun(ctx, root, env, "rev-parse", "--verify", "--quiet", fullSHA+"^1")
		parentSHA := strings.ToLower(strings.TrimSpace(pOut))
		if pErr != nil || pCode != 0 || parentSHA == "" {
			return outcomes.MergedChange{}, nil, "", fmt.Errorf("commit %s does not qualify: root commit has no parent", fullSHA)
		}
		fpOut, _, fpCode, fpErr := cli.GitRun(ctx, root, env, "rev-list", "--first-parent", parentSHA+".."+targetSHA)
		if fpErr != nil || fpCode != 0 {
			return outcomes.MergedChange{}, nil, "", fmt.Errorf("could not check first-parent membership of %s on %s", fullSHA, target)
		}
		if !slices.Contains(strings.Fields(fpOut), fullSHA) {
			return outcomes.MergedChange{}, nil, "", fmt.Errorf("commit %s is not on the first-parent line of %s: record the merge commit on %s instead", fullSHA, target, target)
		}
	}
	stdout, stderr, lCode, lErr := cli.GitRun(ctx, root, env, "log", "-1", "--first-parent", "-m", "--no-renames", "-z", "--format=%x1e%H%x00%P%x00%cI%x00%B%x00", "--name-only", fullSHA)
	if lErr != nil || lCode != 0 {
		return outcomes.MergedChange{}, nil, "", fmt.Errorf("could not inspect commit %s: %s", fullSHA, strings.TrimSpace(stderr))
	}
	commits, err := parseGitLogZ(stdout)
	if err != nil {
		return outcomes.MergedChange{}, nil, "", err
	}
	if len(commits) == 0 {
		return outcomes.MergedChange{}, nil, "", fmt.Errorf("commit %s produced no log entry", fullSHA)
	}
	commit := commits[0]
	if commit.parents == "" {
		return outcomes.MergedChange{}, nil, "", fmt.Errorf("commit %s does not qualify: root commit has no parent", fullSHA)
	}
	if excludedSubject(commit.subject) {
		return outcomes.MergedChange{}, nil, "", fmt.Errorf("commit %s does not qualify: subject %q is excluded", fullSHA, commit.subject)
	}
	homes := projectHomes(tr)
	projHome := ""
	for _, p := range commit.paths {
		if h, ok := outcomes.QualifyingPath(p, homes); ok {
			projHome = h
			break
		}
	}
	if projHome == "" {
		return outcomes.MergedChange{}, nil, "", fmt.Errorf("commit %s does not qualify: no changed file under src/, tests/, or z-nile/go/", fullSHA)
	}
	projRoot := rootForHome(tr, projHome)
	if projRoot == "" {
		return outcomes.MergedChange{}, nil, "", fmt.Errorf("no project root registered for home %q", projHome)
	}
	settings, _ := host.ReadOriginSettings(ctx, root, env)
	preCodeOff := settings.PreCodeApproval == host.SwitchOff
	mc := newMetaCache(tr)
	ch, issueIDs, raftIDs := buildChange(mc, preCodeOff, commit)
	findings, err := collectFindings(mc, issueIDs, raftIDs)
	if err != nil {
		return outcomes.MergedChange{}, nil, "", err
	}
	return ch, findings, projRoot, nil
}

// LoadAll reads and strictly parses every existing <root>/outcomes.md across registered project roots.
func LoadAll(root string, tr *store.Tracker) ([]outcomes.Record, []string, error) {
	var records []outcomes.Record
	var roots []string
	for _, projRoot := range tr.Roots() {
		rel := projRoot + "/" + outcomes.FileName
		abs := filepath.Join(root, filepath.FromSlash(rel))
		raw, err := os.ReadFile(abs)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return nil, nil, fmt.Errorf("%s: %w", rel, err)
		}
		recs, err := outcomes.Parse(string(raw))
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", rel, err)
		}
		records = append(records, recs...)
		roots = append(roots, projRoot)
	}
	return records, roots, nil
}

// RecordToFile validates and atomically appends rec to <projRoot>/outcomes.md under root, returning the repo-relative path written.
func RecordToFile(root, projRoot string, rec outcomes.Record) (string, error) {
	rel := projRoot + "/" + outcomes.FileName
	abs := filepath.Join(root, filepath.FromSlash(rel))
	existing := ""
	hasExisting := false
	raw, err := os.ReadFile(abs)
	if err == nil {
		existing = string(raw)
		hasExisting = true
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("%s: %w", rel, err)
	}
	next, err := outcomes.Append(existing, hasExisting, rec)
	if err != nil {
		return "", fmt.Errorf("%s: %w", rel, err)
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return "", fmt.Errorf("%s: %w", rel, err)
	}
	if err := fsx.ReplaceFile(abs, []byte(next), 0o644); err != nil {
		return "", fmt.Errorf("%s: %w", rel, err)
	}
	return rel, nil
}
