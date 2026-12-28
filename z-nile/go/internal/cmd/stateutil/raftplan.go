package stateutil

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/dispatch"
	"znile/internal/fsx"
	"znile/internal/projects"
	"znile/internal/store"
	"znile/internal/trackerfmt"
)

var (
	designReviewNameRe = regexp.MustCompile(`^design-review-\d+\.md$`)
	designRefuteNameRe = regexp.MustCompile(`^design-refute-\d+\.md$`)
)

// DesignHash computes the 12-hex SHA-256 prefix of a document with status:, raft:, tributary:, and cohort: frontmatter lines omitted.
func DesignHash(text string) string {
	return fsx.SHA256Bytes([]byte(trackerfmt.StripFrontLines(text, "status:", "raft:", "tributary:", "cohort:")))[:12]
}

// RecordPaths returns the sorted relative paths covered by a design review round.
func RecordPaths(id string, files map[string]string, specsOnly bool) []string {
	return trackerfmt.RecordPaths(id, files, specsOnly)
}

// DesignRecord computes the 12-hex design record hash for issue id over files.
func DesignRecord(id string, files map[string]string) string {
	return trackerfmt.DesignRecord(id, files)
}

// PreparedReadRefusal checks a prepared issue's origin/main design record quote and returns a refusal if stale or malformed.
func PreparedReadRefusal(ctx context.Context, dir string, env []string, id, itemDir string) error {
	files, err := OriginFolderFiles(ctx, dir, env, itemDir)
	if err != nil {
		return err
	}
	if prob := trackerfmt.PreparedReadProblem(files, DesignRecord(id, files)); prob != "" {
		return CLIFailf("%s is prepared on origin/main but %s", id, prob)
	}
	return nil
}

// IsDesignFile reports whether rel (relative to an item's folder) is part of a member's reviewed design record.
func IsDesignFile(rel, id string) bool {
	return rel == id+".md" ||
		rel == "check.sh" ||
		strings.HasPrefix(rel, "acceptance/") ||
		designReviewNameRe.MatchString(rel) ||
		designRefuteNameRe.MatchString(rel) ||
		rel == "harvest.md"
}

// RecordHash computes the 12-hex SHA-256 prefix over sorted design files of item id.
func RecordHash(id string, files map[string]string) string {
	rels := make([]string, 0, len(files))
	for rel := range files {
		if IsDesignFile(rel, id) {
			rels = append(rels, rel)
		}
	}
	sort.Strings(rels)
	parts := make([]string, 0, len(rels))
	for _, rel := range rels {
		text := files[rel]
		if rel == id+".md" {
			text = DesignHash(text)
		}
		parts = append(parts, fmt.Sprintf("%s\x00%d\x00%s", rel, len(text), text))
	}
	return fsx.SHA256Bytes([]byte(strings.Join(parts, "\x00")))[:12]
}

// ParseGrouped reads a raft's grouped: list as id -> hash, with the problem of the first bad entry ("" for none).
func ParseGrouped(value string) (map[string]string, string) {
	out, err := dispatch.ParseGrouped(value)
	if err != nil {
		return out, err.Error()
	}
	return out, ""
}

// RenderGrouped serializes a grouped id -> hash map in sorted ID order as "[id@hash, ...]".
func RenderGrouped(m map[string]string) string {
	ids := guardutil.SortedKeys(m)
	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		parts = append(parts, id+"@"+m[id])
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// ReviewCovers reports whether reviews covers every entry in m (vacuously true when m is empty).
func ReviewCovers(reviews map[string]string, m map[string]string) bool {
	return len(m) == 0 || dispatch.CoveringReview(reviews, m) != ""
}

// Regrouped returns sorted "<id> (<recorded> → <now>)" entries for every grouped member whose hash changed.
func Regrouped(m map[string]string, now map[string]string) []string {
	out := make([]string, 0)
	for id, recorded := range m {
		h, ok := now[id]
		if ok && h != "" && h != recorded {
			out = append(out, fmt.Sprintf("%s (%s → %s)", id, recorded, h))
		}
	}
	sort.Strings(out)
	return out
}

// RecordGrouped updates raftDoc's grouped: frontmatter line from origin/main's member folders, or drops ids when forget is true.
func RecordGrouped(ctx context.Context, dir string, env []string, tracker *store.Tracker, raftDoc string, ids []string, forget bool) error {
	fm, err := tracker.ReadFront(raftDoc)
	if err != nil {
		return EngineErr(err)
	}
	groupedVal, _ := fm.Get("grouped")
	m, problem := ParseGrouped(groupedVal)
	if problem != "" {
		return CLIFailf("%s: %s", raftDoc, problem)
	}
	for _, id := range ids {
		if forget {
			delete(m, id)
		} else {
			item, gerr := tracker.Get(id)
			if gerr != nil {
				return EngineErr(gerr)
			}
			files, ferr := OriginFolderFiles(ctx, dir, env, item.Dir)
			if ferr != nil {
				return ferr
			}
			m[id] = RecordHash(id, files)
		}
	}
	if err := tracker.SetFront(raftDoc, "grouped", RenderGrouped(m)); err != nil {
		return EngineErr(err)
	}
	return nil
}

// RaftingStart enforces z-raft's shared preconditions: worktree, publishing enabled, clean tree, fresh compaction map, and merged origin/main.
func RaftingStart(ctx context.Context, env guardutil.Env, what string) error {
	e := env.Normalized()
	if err := cli.RefuseInMainCheckout(ctx, e.RepoRoot, e.Environ, what, "", ""); err != nil {
		return CLIFail(err.Error())
	}
	pub := Publishing(ctx, e.RepoRoot, e.Environ, e.Stderr)
	if !pub {
		return CLIFailf("%s needs an origin remote (PICKMAN_PUBLISH=0 disables it)", what)
	}
	porcelain, stderr, code, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "status", "--porcelain")
	if err != nil || code != 0 {
		return EngineErr(fmt.Errorf("git status --porcelain: %s", strings.TrimSpace(stderr)))
	}
	if strings.TrimSpace(porcelain) != "" {
		return CLIFailf("working tree is not clean: commit first (%s merges origin/main before and after it claims)", what)
	}
	if err := RefuseStale(ctx, e.RepoRoot, e.Environ, pub); err != nil {
		return err
	}
	ok, why, aborted := MergeRef(ctx, e.RepoRoot, e.Environ, "origin/main")
	if !ok {
		tag := " (nothing was aborted)"
		if aborted {
			tag = " (merge aborted)"
		}
		return CLIFailf("%s: merging origin/main failed%s: %s", what, tag, why)
	}
	return nil
}

// RefuseUnraftable checks that issue is a prepared backlog issue with ready design matching raft's type and project root.
func RefuseUnraftable(dir string, tracker *store.Tracker, issue, raft store.Item) error {
	fm, err := tracker.ReadFront(issue.Doc)
	if err != nil {
		return EngineErr(err)
	}
	raw, rerr := os.ReadFile(filepath.Join(dir, filepath.FromSlash(issue.Doc)))
	if rerr != nil {
		return EngineErr(rerr)
	}
	st := cli.EffectiveStatus(cli.LenientFront(string(raw)), string(issue.State))
	if issue.State != store.StateBacklog {
		return CLIFailf("%s is %s in %s: a raft takes backlog issues only", issue.ID, st, issue.Dir)
	}
	if st == "closed" {
		return CLIFailf("%s is closed (won't do): nothing moves a closed issue", issue.ID)
	}
	design, _ := fm.Get("design")
	if st != "prepared" || design != "ready" {
		dLabel := design
		if dLabel == "" {
			dLabel = "none"
		}
		return CLIFailf("%s is %s (design: %s): z-raft groups prepared issues only (z-design first)", issue.ID, st, dLabel)
	}
	issueType, err := tracker.TypeOf(issue)
	if err != nil {
		return EngineErr(err)
	}
	raftType, err := tracker.TypeOf(raft)
	if err != nil {
		return EngineErr(err)
	}
	boundToRaft := false
	if withID, _ := fm.Get("with"); withID != "" {
		if parent, perr := tracker.Get(withID); perr == nil && parent != nil {
			if pfm, ferr := tracker.ReadFront(parent.Doc); ferr == nil {
				if pr, _ := pfm.Get("raft"); pr == raft.ID {
					boundToRaft = true
				}
			}
		}
	}
	if !boundToRaft {
		if rMembers, merr := tracker.Members(raft.ID); merr == nil {
			for _, rm := range rMembers {
				if rfm, ferr := tracker.ReadFront(rm.Doc); ferr == nil {
					if w, _ := rfm.Get("with"); w == issue.ID {
						boundToRaft = true
						break
					}
				}
			}
		}
	}
	if !boundToRaft && !store.CanRaftContain(raftType, issueType) {
		if raftType == "chore" {
			return CLIFailf("%s is a %s; a chore raft cannot contain it", issue.ID, issueType)
		}
		return CLIFailf("%s is a %s; a %s raft cannot contain it (only supporting chores may join a %s raft)", issue.ID, issueType, raftType, raftType)
	}
	if issue.Root != raft.Root {
		return CLIFailf("a raft holds issues of one project: %s is in %s, not %s", issue.ID, issue.Root, raft.Root)
	}
	return nil
}

// TributaryCommon returns the single tributary name shared by every entry in declared, or "" when any is empty or two differ.
func TributaryCommon(declared []string) string {
	found := ""
	for _, d := range declared {
		if d == "" {
			return ""
		}
		if found != "" && found != d {
			return ""
		}
		found = d
	}
	return found
}

// ProjectRoot resolves the project root from --project or ZN_CWD, refusing at checkout root or outside any project.
func ProjectRoot(dir string, env []string, opts map[string][]string, what string) (string, error) {
	reg, err := projects.Load(dir)
	if err != nil {
		return "", EngineErr(err)
	}
	names := make([]string, 0, len(reg.Projects))
	for _, q := range reg.Projects {
		names = append(names, q.Name)
	}
	list := strings.Join(names, ", ")
	if vals := opts["--project"]; len(vals) > 0 && vals[0] != "" {
		name := vals[0]
		p, ok := reg.Named(name)
		if !ok {
			return "", CLIFailf("--project %s: not a project in %s (%s)", name, projects.File, list)
		}
		return p.Root, nil
	}
	here := cli.HereDir(dir, env)
	if p, ok := reg.InDir(here); ok {
		return p.Root, nil
	}
	where := here
	if where == "" {
		where = "the checkout's root"
	}
	return "", CLIFailf("%s: no project holds %s: run it in a project's folder or pass --project <name> (%s)", what, where, list)
}

var sizeDigitsRe = regexp.MustCompile(`^\d+$`)

// ParseSize parses a positive integer size: frontmatter estimate matching raftplan.parseSize.
func ParseSize(value string) (int, bool) {
	if !sizeDigitsRe.MatchString(value) {
		return 0, false
	}
	n, err := strconv.Atoi(value)
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}
