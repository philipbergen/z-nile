// Package newcmd implements the tracker CLI `new` command (new issue and new raft).
package newcmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"znile/internal/agentenv"
	"znile/internal/cmd/board"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/model"
	"znile/internal/cmd/query"
	"znile/internal/cmd/stateutil"
	"znile/internal/fsx"
	"znile/internal/gitx"
	"znile/internal/projects"
	"znile/internal/publish"
	"znile/internal/statebus"
	"znile/internal/store"
	"znile/internal/trackerfmt"
)

var slugRe = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

type ownerExitError struct {
	code int
	msg  string
}

func (e ownerExitError) Error() string { return e.msg }

func ownerErr(code int, format string, args ...any) error {
	return ownerExitError{code: code, msg: fmt.Sprintf(format, args...)}
}

func hasBadSingleLineControl(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] == 0x7f {
			return true
		}
	}
	return false
}

func hasBadMultilineControl(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == 0 || c == 0x7f || (c < 0x20 && c != '\n' && c != '\r' && c != '\t') {
			return true
		}
	}
	return false
}

func demoteMarkdownDesc(desc string) string {
	norm := strings.ReplaceAll(strings.ReplaceAll(desc, "\r\n", "\n"), "\r", "\n")
	lines := strings.Split(norm, "\n")
	for i, line := range lines {
		trimmed := strings.TrimLeft(line, " \t")
		if strings.HasPrefix(trimmed, "## ") || trimmed == "---" || strings.HasPrefix(trimmed, "--- ") {
			lines[i] = "  " + line
		}
	}
	return strings.Join(lines, "\n")
}

func refuseOwnerAgent(env guardutil.Env) error {
	if cli.EnvLookup(env.Environ, "ZN_DISPATCH") != "" {
		return ownerErr(3, "new issue --owner-idea is refused while ZN_DISPATCH is set")
	}
	if session := cli.EnvLookup(env.Environ, "ZN_APPROVE_SESSION"); session != "" {
		return ownerErr(3, "new issue --owner-idea is refused inside a walkthrough session (ZN_APPROVE_SESSION is set)")
	}
	if marker := agentenv.FirstSet(func(k string) string { return cli.EnvLookup(env.Environ, k) }, agentenv.Markers); marker != "" {
		return ownerErr(3, "new issue --owner-idea is refused inside an agent session (%s is set)", marker)
	}
	return nil
}

// ValidSlug reports whether slug matches the lowercase hyphenated tracker slug grammar.
func ValidSlug(slug string) bool {
	return slugRe.MatchString(slug)
}

type slugTakenError struct {
	msg string
}

func (e slugTakenError) Error() string { return e.msg }

type badInputError struct {
	msg string
}

func (e badInputError) Error() string { return e.msg }

func validateTributaryText(tributary, tribText string, hasTrib bool, root string) error {
	if !hasTrib {
		return badInputError{msg: fmt.Sprintf("unknown tributary %q: %s/%s not found", tributary, root, query.TributariesFile)}
	}
	defs, err := query.ParseTributaries(tribText)
	if err != nil {
		return badInputError{msg: err.Error()}
	}
	for _, td := range defs {
		if td.Name == tributary {
			return nil
		}
	}
	return badInputError{msg: fmt.Sprintf("unknown tributary %q in %s/%s", tributary, root, query.TributariesFile)}
}

func slugTakenHere(repoRoot string, reg projects.Registry, kind, slug string) error {
	if slug == "" {
		return nil
	}
	found := query.ScanItems(repoRoot, reg)
	items := make([]trackerfmt.Slugged, 0, len(found))
	for _, it := range found {
		if it.Kind != kind {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(it.Path+"/"+it.ID+".md")))
		if err != nil {
			continue
		}
		fm := cli.LenientFront(string(raw))
		if fm["slug"] == "" {
			continue
		}
		items = append(items, trackerfmt.Slugged{
			Kind: it.Kind,
			Slug: fm["slug"],
			ID:   it.ID,
			Path: it.Path,
		})
	}
	if owner := trackerfmt.SlugOwner(items, kind, slug); owner != nil {
		return slugTakenError{msg: fmt.Sprintf("slug %s is already used by %s (%s)", slug, owner.ID, owner.Path)}
	}
	return nil
}

func slugTakenOnOrigin(ctx context.Context, e guardutil.Env, snap publish.Snapshot, kind, slug string) error {
	if slug == "" || len(snap.Roots) == 0 {
		return nil
	}
	if snap.Base == "" {
		return fmt.Errorf("origin slug lookup failed: snapshot base commit is empty")
	}
	dir := "issues"
	if kind == "raft" {
		dir = "rafts"
	}
	pathspecs := make([]string, 0, len(snap.Roots))
	for _, r := range snap.Roots {
		pathspecs = append(pathspecs, r+"/"+dir+"/")
	}
	pattern := "^slug:[[:space:]]*" + regexp.QuoteMeta(slug) + "[[:space:]]*$"
	args := append([]string{"grep", "-l", "-E", pattern, snap.Base, "--"}, pathspecs...)
	out, errOut, code, gerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, args...)
	if code != 0 && code != 1 {
		msg := strings.TrimSpace(errOut)
		if msg == "" && gerr != nil {
			msg = gerr.Error()
		}
		return fmt.Errorf("origin slug lookup failed (git grep exit %d): %s", code, msg)
	}
	if code == 1 || strings.TrimSpace(out) == "" {
		return nil
	}
	isID := store.IsIssueID
	if kind == "raft" {
		isID = store.IsRaftID
	}
	items := make([]trackerfmt.Slugged, 0)
	for _, line := range strings.Split(out, "\n") {
		if line == "" {
			continue
		}
		rel, ok := strings.CutPrefix(line, snap.Base+":")
		if !ok {
			continue
		}
		id, itemDir, ok := stateutil.ItemDocPath(rel, snap.Roots, dir, isID)
		if !ok {
			continue
		}
		text, exists, rerr := snap.Read(rel)
		if rerr != nil {
			return rerr
		}
		if !exists {
			continue
		}
		fm := cli.LenientFront(text)
		if fm["slug"] == "" {
			continue
		}
		items = append(items, trackerfmt.Slugged{
			Kind: kind,
			Slug: fm["slug"],
			ID:   id,
			Path: itemDir,
		})
	}
	if owner := trackerfmt.SlugOwner(items, kind, slug); owner != nil {
		return slugTakenError{msg: fmt.Sprintf("slug %s is already used by %s (%s)", slug, owner.ID, owner.Path)}
	}
	return nil
}

func slugRefusal(ctx context.Context, e guardutil.Env, reg projects.Registry, snap publish.Snapshot, kind, slug string) error {
	if err := slugTakenHere(e.RepoRoot, reg, kind, slug); err != nil {
		return err
	}
	return slugTakenOnOrigin(ctx, e, snap, kind, slug)
}

func formatOutputPath(e guardutil.Env, rel string) string {
	if e.AbsPaths || cli.EnvLookup(e.Environ, "ZN_ABSOLUTE_PATHS") == "1" {
		base := e.RepoRoot
		if abs, err := filepath.Abs(base); err == nil {
			base = abs
		}
		return strings.TrimRight(base, "/") + "/" + rel
	}
	return rel
}

func localNumber(dir string, reg projects.Registry, space string, legacy func() (int, error)) (int, error) {
	if c, ok := stateutil.LocalCounters(dir); ok {
		return stateutil.NextFreeID(space, c, stateutil.LocalIDs(dir, reg, space)), nil
	}
	return legacy()
}

// Run executes `zn new ...` in env and returns the process exit code.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	e := env.Normalized()
	pos, opts := cli.ParseFlags(args, map[string]bool{
		"--owner-idea": false,
		"--desc-stdin": false,
		"--title":      true,
		"--project":    true,
		"--tributary":  true,
		"--raft":       true,
		"--desc":       true,
		"--fixes":      true,
		"--approval":   true,
		"--cohort":     true,
		"--wait":       false,
		"--found":      true,
		"--before":     true,
		"--with":       true,
		"--single":     false,
		"--solo":       false,
		"--help":       false,
	})
	if err := run(ctx, e, pos, opts); err != nil {
		var oe ownerExitError
		if errors.As(err, &oe) {
			if oe.msg != "" {
				fmt.Fprintln(e.Stderr, oe.msg)
			}
			return oe.code
		}
		return stateutil.WriteErr(e.Stderr, "new", err)
	}
	return 0
}

func run(ctx context.Context, e guardutil.Env, pos []string, opts map[string][]string) error {
	what := ""
	if len(pos) > 0 {
		what = pos[0]
	}
	// f0618: a backlog issue and a raft are published to origin/main from the main checkout (a raft's edits then go
	// to its stage); an emergent issue, or one made with publishing off, is still written in a worktree.
	ownerIdea := len(opts["--owner-idea"]) > 0
	fromMain := (what == "raft" || (what == "issue" && (len(opts["--raft"]) == 0 || len(opts["--wait"]) > 0))) &&
		stateutil.Publishing(ctx, e.RepoRoot, e.Environ, io.Discard)
	if !fromMain && !ownerIdea {
		if err := cli.RefuseInMainCheckout(ctx, e.RepoRoot, e.Environ, "new", "", ""); err != nil {
			return stateutil.CLIFail(err.Error())
		}
	}
	switch what {
	case "issue":
		return runNewIssue(ctx, e, pos, opts)
	case "raft":
		return runNewRaft(ctx, e, pos, opts)
	default:
		return stateutil.CLIFail(stateutil.UsageText)
	}
}

func runNewIssue(ctx context.Context, e guardutil.Env, pos []string, opts map[string][]string) error {
	prefix := ""
	slug := ""
	if len(pos) > 1 {
		prefix = pos[1]
	}
	if len(pos) > 2 {
		slug = pos[2]
	}
	issueType, okPrefix := store.TypeForPrefix(prefix)
	ownerIdea := len(opts["--owner-idea"]) > 0
	descStdin := len(opts["--desc-stdin"]) > 0
	customTitle := ""
	if vals := opts["--title"]; len(vals) > 0 {
		customTitle = strings.TrimSpace(vals[0])
	}
	if ownerIdea {
		if err := refuseOwnerAgent(e); err != nil {
			return err
		}
		if len(customTitle) > 120 || hasBadSingleLineControl(customTitle) {
			return ownerErr(2, "invalid --title: must be single-line printable text within 120 bytes")
		}
	}
	tributary := ""
	if vals := opts["--tributary"]; len(vals) > 0 {
		tributary = strings.TrimSpace(vals[0])
		if tributary != "" && (hasBadSingleLineControl(tributary) || len(tributary) > 64) {
			if ownerIdea {
				return ownerErr(2, "invalid --tributary: %q", tributary)
			}
			return stateutil.CLIFailf("invalid --tributary: %q", tributary)
		}
	}
	if descStdin {
		raw, rerr := io.ReadAll(io.LimitReader(e.Stdin, 64<<10))
		if rerr != nil {
			if ownerIdea {
				return ownerErr(2, "cannot read --desc-stdin: %s", rerr)
			}
			return stateutil.CLIFailf("cannot read --desc-stdin: %s", rerr)
		}
		desc := strings.TrimSpace(string(raw))
		if desc == "" || len(desc) > 4000 || hasBadMultilineControl(desc) {
			if ownerIdea {
				return ownerErr(2, "invalid description on stdin: must be printable text within 4000 bytes")
			}
			return stateutil.CLIFail("invalid description on stdin")
		}
		opts["--desc"] = []string{demoteMarkdownDesc(desc)}
	}
	if !okPrefix || slug == "" {
		if ownerIdea {
			return ownerErr(2, "usage: new issue <f|d|c> <slug> [--owner-idea] [--desc-stdin] [--title <title>] [--project <name>]")
		}
		return stateutil.CLIFail("usage: new issue <f|d|c> <slug> [--raft R0010] [--project <name>] [--approval <auto|post-code|pre-code|both>] [--cohort <slug>]")
	}
	if !ValidSlug(slug) {
		if ownerIdea {
			return ownerErr(2, "invalid slug: %s (lowercase words joined by hyphens)", slug)
		}
		return stateutil.CLIFailf("invalid slug: %s (lowercase words joined by hyphens)", slug)
	}
	approvalMode := ""
	if vals := opts["--approval"]; len(vals) > 0 {
		if vals[0] == "" {
			return stateutil.CLIFail("approval is : auto, post-code, pre-code or both")
		}
		parsed, aerr := trackerfmt.ParseApprovalMode(vals[0])
		if aerr != nil {
			return stateutil.CLIFail(aerr.Error())
		}
		approvalMode = parsed
	}
	cohort := ""
	if vals := opts["--cohort"]; len(vals) > 0 {
		if vals[0] == "" || !query.ValidCohort(vals[0]) {
			return stateutil.CLIFailf("invalid cohort: %s (lowercase words joined by hyphens)", vals[0])
		}
		cohort = vals[0]
	}
	pub := stateutil.Publishing(ctx, e.RepoRoot, e.Environ, e.Stderr)
	if err := stateutil.RefuseStale(ctx, e.RepoRoot, e.Environ, pub); err != nil {
		if ownerIdea {
			return ownerErr(3, "%s", err.Error())
		}
		return err
	}
	if err := stateutil.RefuseInWindow(ctx, e.RepoRoot, e.Environ, "new issue", pub); err != nil {
		if ownerIdea {
			return ownerErr(3, "%s", err.Error())
		}
		return err
	}

	raftID := ""
	if vals := opts["--raft"]; len(vals) > 0 {
		raftID = vals[0]
	}
	waitFlag := len(opts["--wait"]) > 0
	foundVal := ""
	if vals := opts["--found"]; len(vals) > 0 {
		foundVal = strings.TrimSpace(vals[len(vals)-1])
	}
	beforeVal := ""
	if vals := opts["--before"]; len(vals) > 0 {
		beforeVal = strings.TrimSpace(vals[len(vals)-1])
	}
	withVal := ""
	if vals := opts["--with"]; len(vals) > 0 {
		withVal = strings.TrimSpace(vals[len(vals)-1])
	}
	if waitFlag && withVal != "" {
		return stateutil.CLIFail("new issue: --wait and --with cannot be combined")
	}
	if waitFlag {
		if raftID == "" {
			return stateutil.CLIFail("new issue --wait requires --raft <R-id>")
		}
		if foundVal == "" {
			return stateutil.CLIFail("new issue --wait requires --found \"<where>\"")
		}
	}
	if withVal != "" && foundVal == "" {
		return stateutil.CLIFail("new issue --with requires --found \"<where>\"")
	}
	if ownerIdea && raftID != "" {
		return ownerErr(2, "new issue --owner-idea cannot be used with --raft")
	}
	if ownerIdea && !pub {
		return ownerErr(3, "new issue --owner-idea needs publishing: an origin, and PICKMAN_PUBLISH not 0")
	}
	hasProjectFlag := len(opts["--project"]) > 0
	root := ""
	if (raftID == "" && withVal == "") || hasProjectFlag {
		var err error
		if ownerIdea && !hasProjectFlag {
			if reg, lerr := projects.Load(e.RepoRoot); lerr == nil && len(reg.Projects) == 1 {
				root = reg.Projects[0].Root
			} else {
				return ownerErr(2, "new issue --owner-idea requires --project <name> in a multi-project repository")
			}
		} else {
			root, err = stateutil.ProjectRoot(e.RepoRoot, e.Environ, opts, "new issue")
			if err != nil {
				if ownerIdea {
					return ownerErr(2, "%s", err.Error())
				}
				return err
			}
		}
	}

	tracker, err := store.OpenTracker(e.RepoRoot)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	if withVal != "" {
		parent, gerr := tracker.Find(withVal)
		if gerr != nil {
			return stateutil.EngineErr(gerr)
		}
		if parent == nil || parent.Kind != store.KindIssue {
			return stateutil.CLIFailf("--with %s: not an issue", withVal)
		}
		if hasProjectFlag && root != parent.Root {
			return stateutil.CLIFailf("--with %s: --project must match the issue's project (%s)", withVal, parent.Root)
		}
		root = parent.Root
		if pub {
			originFiles, _ := stateutil.OriginTree(ctx, e.RepoRoot, e.Environ)
			pp := stateutil.DocPath(originFiles, withVal)
			if pp == "" {
				return stateutil.CLIFailf("--with %s: not on origin/main", withVal)
			}
			pt, _, _, _ := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show", "origin/main:"+pp)
			curBus, _ := stateutil.ReadStatusOverlay(ctx, e.RepoRoot, e.Environ, false, false)
			blob := ""
			if bOut, _, bCode, bErr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "rev-parse", "origin/main:"+pp); bErr == nil && bCode == 0 {
				blob = strings.TrimSpace(bOut)
			}
			st, _, _ := stateutil.EffectiveStatusOverlayFor(cli.LenientFront(pt), string(stateutil.StateOfPath(pp)), blob, curBus, withVal)
			if st != "preparing" {
				return stateutil.CLIFailf("--with %s: parent issue must be preparing on origin/main (is %s)", withVal, st)
			}
		}
	}
	if raftID != "" {
		raft, gerr := tracker.Get(raftID)
		if gerr != nil {
			return stateutil.EngineErr(gerr)
		}
		if hasProjectFlag && root != raft.Root {
			return stateutil.CLIFailf("--raft %s is in %s: an emergent issue is made in its raft's project", raftID, raft.Root)
		}
		root = raft.Root
		if waitFlag {
			if raft.State != store.StateActive {
				return stateutil.CLIFailf("--raft %s --wait requires an active raft (is %s)", raftID, raft.State)
			}
			if beforeVal != "" {
				members, merr := tracker.Members(raftID)
				if merr != nil {
					return stateutil.EngineErr(merr)
				}
				okMember := false
				for _, m := range members {
					if m.ID == beforeVal && !guardutil.Landed(ctx, e.RepoRoot, e.Environ, tracker, m.ID) {
						okMember = true
						break
					}
				}
				if !okMember && pub {
					originFiles, _ := stateutil.OriginTree(ctx, e.RepoRoot, e.Environ)
					bp := stateutil.DocPath(originFiles, beforeVal)
					if bp != "" && stateutil.StateOfPath(bp) == store.StateActive {
						bt, _, _, _ := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show", "origin/main:"+bp)
						if cli.LenientFront(bt)["raft"] == raftID {
							okMember = true
						}
					}
				}
				if !okMember {
					return stateutil.CLIFailf("--before %s is not an unlanded member of %s", beforeVal, raftID)
				}
			}
			if pub {
				return publishAddedInRaft(ctx, e, tracker, *raft, prefix, issueType, slug, customTitle, foundVal, beforeVal, approvalMode, cohort, opts)
			}
		} else {
			curRaft, cerr := stateutil.CurrentRaft(ctx, e.RepoRoot, e.Environ, tracker)
			if cerr != nil {
				return cerr
			}
			if curRaft == nil || curRaft.ID != raftID {
				return stateutil.CLIFailf("--raft %s: an emergent issue is made on the raft's own branch, in its worktree (zn worktree %s)", raftID, raftID)
			}
		}
	}

	state := store.StateBacklog
	if raftID != "" {
		state = store.StateActive
	}

	var actor, via string
	if raftID != "" {
		var werr error
		actor, via, werr = stateutil.Who(ctx, e.RepoRoot, e.Environ, opts)
		if werr != nil {
			return werr
		}
	}

	if state == store.StateBacklog && pub {
		chosen := ""
		if err := stateutil.RefuseStale(ctx, e.RepoRoot, e.Environ, pub); err != nil {
			if ownerIdea {
				return ownerErr(3, "%s", err.Error())
			}
			return err
		}
		build := func(snap publish.Snapshot) ([]publish.Change, error) {
			if !slices.Contains(snap.Roots, root) {
				return nil, fmt.Errorf("%s is not a project root in origin/main's %s", root, projects.File)
			}
			if serr := slugRefusal(ctx, e, tracker.Registry, snap, "issue", slug); serr != nil {
				return nil, serr
			}
			if tributary != "" {
				tribText, hasTrib, terr := snap.Read(root + "/" + query.TributariesFile)
				if terr != nil {
					return nil, terr
				}
				if verr := validateTributaryText(tributary, tribText, hasTrib, root); verr != nil {
					return nil, verr
				}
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
				"RAFT":     "",
				"EMERGENT": "false",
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
			stamp, serr := cli.CryptoStamp("new")
			if serr != nil {
				return nil, serr
			}
			if withVal != "" {
				doc, derr = stateutil.WithFront(doc, "with", withVal)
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
			} else {
				ideaState := "unchallenged"
				if ownerIdea {
					ideaState = "queued"
				}
				doc, derr = stateutil.WithFront(doc, "idea", ideaState)
				if derr != nil {
					return nil, derr
				}
			}
			if tributary != "" {
				doc, derr = stateutil.WithFront(doc, "tributary", tributary)
				if derr != nil {
					return nil, derr
				}
			}
			doc, derr = stateutil.WithFront(doc, "status", stamp)
			if derr != nil {
				return nil, derr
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
			checkText, cerr := stateutil.RenderTemplateFile(e.RepoRoot, stateutil.TemplatesDir+"/issue/check.sh", vars)
			if cerr != nil {
				return nil, cerr
			}
			changes := []publish.Change{
				{
					Path:    fmt.Sprintf("%s/issues/%s/%s.md", root, chosen, chosen),
					Content: doc,
				},
				{
					Path:    fmt.Sprintf("%s/issues/%s/check.sh", root, chosen),
					Content: checkText,
					Mode:    "100755",
				},
			}
			if raise != nil {
				changes = append(changes, *raise)
			}
			return changes, nil
		}
		_, perr := stateutil.PublishCommit(ctx, e, build, func() string {
			return fmt.Sprintf("tracker: new %s %s", chosen, slug)
		}, publish.Options{
			Guard: stateutil.GuardOptions(nil),
			Env:   e.Environ,
		})
		if perr != nil {
			var se slugTakenError
			if errors.As(perr, &se) {
				if ownerIdea {
					return ownerErr(1, "new: %s", se.msg)
				}
				return stateutil.CLIFail("new: " + se.msg)
			}
			var bi badInputError
			if errors.As(perr, &bi) {
				if ownerIdea {
					return ownerErr(2, "new: %s", bi.msg)
				}
				return stateutil.CLIFail("new: " + bi.msg)
			}
			if ownerIdea {
				return ownerErr(3, "new: could not publish to origin/main: %s", perr.Error())
			}
			var ce stateutil.CLIFailError
			if errors.As(perr, &ce) {
				return perr
			}
			reason := perr.Error()
			if strings.Contains(reason, "has no "+projects.File) || cli.EnvLookup(e.Environ, "ZN_FRONT_DOOR") == "1" {
				return stateutil.CLIFailf("new: could not publish to origin/main: %s", reason)
			}
			return stateutil.CLIFailf("new: could not publish to origin/main: %s\n(PICKMAN_PUBLISH=0 creates it locally instead)", reason)
		}
		if stateutil.InMain(ctx, e) {
			if _, pullErr := stateutil.PullMain(ctx, e); pullErr != nil {
				fmt.Fprintf(e.Stderr, "warning: main checkout not fast-forwarded (%s)\n", pullErr)
			}
		} else if curRaft, _ := stateutil.CurrentRaft(ctx, e.RepoRoot, e.Environ, tracker); curRaft == nil {
			if merr := stateutil.MergeOrigin(ctx, e.RepoRoot, e.Environ); merr != nil {
				return merr
			}
		}
		model.AutospendMark(ctx, e, chosen)
		rel := fmt.Sprintf("%s/issues/%s/%s.md", root, chosen, chosen)
		if ownerIdea {
			if err := board.RefreshThemesAndUnits(ctx, e, e.RepoRoot); err != nil {
				fmt.Fprintf(e.Stderr, "warning: theme facts not refreshed (%s)\n", err)
			}
			stateutil.LiveFactsPoke(ctx, e, "themes")
			fmt.Fprintf(e.Stdout, "%s\t%s\n", chosen, formatOutputPath(e, rel))
			return nil
		}
		fmt.Fprintln(e.Stdout, formatOutputPath(e, rel))
		return nil
	}

	if err := slugTakenHere(e.RepoRoot, tracker.Registry, "issue", slug); err != nil {
		return stateutil.CLIFail("new: " + err.Error())
	}
	var n int
	hasReserved := false
	if pub {
		var rerr error
		n, hasReserved, rerr = stateutil.ReserveIDOnOriginCheck(ctx, e, "issue", stateutil.LocalIDs(e.RepoRoot, tracker.Registry, "issue"), func(snap publish.Snapshot) error {
			if serr := slugTakenOnOrigin(ctx, e, snap, "issue", slug); serr != nil {
				var se slugTakenError
				if errors.As(serr, &se) {
					return stateutil.CLIFail("new: " + se.msg)
				}
				return serr
			}
			return nil
		})
		if rerr != nil {
			return rerr
		}
	}
	if !hasReserved {
		var lerr error
		n, lerr = localNumber(e.RepoRoot, tracker.Registry, "issue", func() (int, error) {
			return tracker.NextNumber(store.KindIssue, stateutil.OriginIDs(ctx, e.RepoRoot, e.Environ, store.KindIssue, pub))
		})
		if lerr != nil {
			return stateutil.EngineErr(lerr)
		}
	}
	id := store.FormatID(prefix, n)
	dir := store.DirFor(store.KindIssue, state, id, root)
	absDir := filepath.Join(e.RepoRoot, filepath.FromSlash(dir))
	if err := os.MkdirAll(absDir, 0o755); err != nil {
		return stateutil.EngineErr(err)
	}
	emergent := "false"
	if state == store.StateActive {
		emergent = "true"
	}
	vars := map[string]string{
		"ID":       id,
		"TYPE":     issueType,
		"TITLE":    stateutil.SlugToTitle(slug),
		"SLUG":     slug,
		"RAFT":     raftID,
		"EMERGENT": emergent,
		"DATE":     stateutil.TodayLocal(),
	}
	docTmpl, err := stateutil.RenderTemplateFile(e.RepoRoot, stateutil.TemplatesDir+"/issue/doc.md", vars)
	if err != nil {
		return err
	}
	doc, err := stateutil.WithDescAndFixes(docTmpl, opts)
	if err != nil {
		return err
	}
	if waitFlag || withVal != "" {
		if withVal != "" {
			doc, err = stateutil.WithFront(doc, "with", withVal)
			if err != nil {
				return err
			}
		}
		doc, err = stateutil.WithFront(doc, "waits", "approval")
		if err != nil {
			return err
		}
		doc, err = stateutil.WithFront(doc, "found", foundVal)
		if err != nil {
			return err
		}
		doc, err = stateutil.WithFront(doc, "idea", "finding")
		if err != nil {
			return err
		}
		if beforeVal != "" {
			doc, err = stateutil.WithFront(doc, "before", beforeVal)
			if err != nil {
				return err
			}
		}
	} else {
		doc, err = stateutil.WithFront(doc, "idea", "unchallenged")
		if err != nil {
			return err
		}
	}
	if tributary != "" {
		tribBytes, rerr := os.ReadFile(filepath.Join(e.RepoRoot, filepath.FromSlash(root), query.TributariesFile))
		if rerr != nil && !os.IsNotExist(rerr) {
			return stateutil.EngineErr(rerr)
		}
		if verr := validateTributaryText(tributary, string(tribBytes), rerr == nil, root); verr != nil {
			return stateutil.CLIFail("new: " + verr.Error())
		}
		doc, err = stateutil.WithFront(doc, "tributary", tributary)
		if err != nil {
			return err
		}
	}
	if approvalMode != "" {
		doc, err = stateutil.WithFront(doc, "approval", approvalMode)
		if err != nil {
			return err
		}
	}
	if cohort != "" {
		doc, err = stateutil.WithFront(doc, "cohort", cohort)
		if err != nil {
			return err
		}
	}
	if err := fsx.ReplaceFile(filepath.Join(absDir, id+".md"), []byte(doc), 0o644); err != nil {
		return stateutil.EngineErr(err)
	}
	checkText, err := stateutil.RenderTemplateFile(e.RepoRoot, stateutil.TemplatesDir+"/issue/check.sh", vars)
	if err != nil {
		return err
	}
	if err := fsx.ReplaceFile(filepath.Join(absDir, "check.sh"), []byte(checkText), 0o755); err != nil {
		return stateutil.EngineErr(err)
	}
	if raftID != "" && actor != "" {
		if err := stateutil.AppendAndStage(ctx, e.RepoRoot, e.Environ, dir, id, "rafted", actor, stateutil.RaftDetail(raftID, via)); err != nil {
			return err
		}
	}
	model.AutospendMark(ctx, e, id)
	rel := fmt.Sprintf("%s/%s.md", dir, id)
	fmt.Fprintln(e.Stdout, formatOutputPath(e, rel))
	return nil
}

func runNewRaft(ctx context.Context, e guardutil.Env, pos []string, opts map[string][]string) error {
	rtype := ""
	slug := ""
	if len(pos) > 1 {
		rtype = pos[1]
	}
	if len(pos) > 2 {
		slug = pos[2]
	}
	if _, okType := store.PrefixForType(rtype); !okType || slug == "" {
		return stateutil.CLIFail("usage: new raft <feature|defect|chore> <slug> <issue>... [--single] [--project <name>]")
	}
	wanted, err := stateutil.ProjectRoot(e.RepoRoot, e.Environ, opts, "new raft")
	if err != nil {
		return err
	}
	pub := stateutil.Publishing(ctx, e.RepoRoot, e.Environ, e.Stderr)
	if err := stateutil.RefuseStale(ctx, e.RepoRoot, e.Environ, pub); err != nil {
		return err
	}
	if err := stateutil.RefuseInWindow(ctx, e.RepoRoot, e.Environ, "new raft", pub); err != nil {
		return err
	}
	if !ValidSlug(slug) {
		return stateutil.CLIFailf("invalid slug: %s (lowercase words joined by hyphens)", slug)
	}
	actor, via, err := stateutil.Who(ctx, e.RepoRoot, e.Environ, opts)
	if err != nil {
		return err
	}
	tracker, err := store.OpenTracker(e.RepoRoot)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	for i := 3; i < len(pos); i++ {
		member, ferr := tracker.Find(pos[i])
		if ferr != nil {
			return stateutil.EngineErr(ferr)
		}
		if member != nil {
			if cerr := stateutil.CheckRecord(e.RepoRoot, member.Dir); cerr != nil {
				return cerr
			}
		}
	}

	singleStr := "false"
	if len(opts["--single"]) > 0 {
		singleStr = "true"
	}

	if pub {
		porcelain, stderr, code, gerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "status", "--porcelain")
		if gerr != nil || code != 0 {
			return stateutil.EngineErr(fmt.Errorf("git status --porcelain: %s", strings.TrimSpace(stderr)))
		}
		if strings.TrimSpace(porcelain) != "" {
			return stateutil.CLIFail("working tree is not clean: commit or stash first (new raft merges origin/main right after it claims)")
		}
		ids := make([]string, 0)
		for i := 3; i < len(pos); i++ {
			ids = append(ids, pos[i])
		}
		if len(ids) == 0 {
			return stateutil.CLIFail("a raft needs at least one issue")
		}
		claim, serr := stateutil.FreshStamp(ctx, e.RepoRoot, e.Environ, "preparing")
		if serr != nil {
			return serr
		}
		if err := stateutil.RefuseStale(ctx, e.RepoRoot, e.Environ, pub); err != nil {
			return err
		}
		chosen := ""
		root := ""
		var claimedNewMembers map[string]string
		build := func(snap publish.Snapshot) ([]publish.Change, error) {
			claimedNewMembers = nil
			root = ""
			for _, id := range ids {
				p := stateutil.DocPath(snap.Paths, id)
				if p != "" {
					_, _, at, ok := publish.ItemPath(p)
					if ok && at != "" {
						if root != "" && at != root {
							return nil, fmt.Errorf("a raft holds issues of one project: %s is in %s, not %s", id, at, root)
						}
						if at != wanted {
							return nil, fmt.Errorf("the raft is made in %s: %s is in %s", wanted, id, at)
						}
						root = at
					}
				}
			}
			if root != "" && !slices.Contains(snap.Roots, root) {
				return nil, fmt.Errorf("%s is not a project root in origin/main's %s", root, projects.File)
			}
			if serr := slugRefusal(ctx, e, tracker.Registry, snap, "raft", slug); serr != nil {
				return nil, serr
			}
			known := stateutil.IDsOf(snap.Paths, store.KindRaft)
			localRafts, lerr := tracker.All(store.KindRaft)
			if lerr != nil {
				return nil, lerr
			}
			for _, r := range localRafts {
				known = append(known, r.ID)
			}
			n, hasCounter, raise, rerr := stateutil.ReserveID("raft", known, snap.Read, snap.Counter)
			if rerr != nil {
				return nil, rerr
			}
			if !hasCounter {
				n = stateutil.NextLegacyNumber(known)
			}
			var newMemberPaths map[string]string
			busRecs, _ := stateutil.ReadStatusOverlay(ctx, e.RepoRoot, e.Environ, true, false)
			chosen = store.FormatID("R", n)
			changes := make([]publish.Change, 0)
			kinds := make(map[string]bool)
			solo := ""
			idSet := make(map[string]bool, len(ids))
			for _, id := range ids {
				idSet[id] = true
			}
			withOf := make(map[string]string, len(ids))
			hasWithChild := make(map[string]bool, len(ids))
			parsedDocs := make(map[string]map[string]string, len(ids))
			parsedPaths := make(map[string]string, len(ids))
			for _, id := range ids {
				p := stateutil.DocPath(snap.Paths, id)
				if p == "" {
					return nil, fmt.Errorf("%s is not on origin/main", id)
				}
				text, exists, rerr := snap.Read(p)
				if rerr != nil || !exists {
					return nil, fmt.Errorf("%s is not on origin/main", id)
				}
				fm := cli.LenientFront(text)
				parsedDocs[id] = fm
				parsedPaths[id] = p
				if w := fm["with"]; w != "" {
					withOf[id] = w
					if idSet[w] {
						hasWithChild[w] = true
					}
				}
			}
			tribLines := make([]string, 0, len(ids))
			for _, id := range ids {
				p := parsedPaths[id]
				fm := parsedDocs[id]
				tribLines = append(tribLines, fm["tributary"])
				if owner := fm["raft"]; owner != "" {
					return nil, fmt.Errorf("%s already belongs to %s", id, owner)
				}
				where := stateutil.StateOfPath(p)
				blob := stateutil.OriginBlobSHA(ctx, e.RepoRoot, e.Environ, p)
				st, _, _ := stateutil.EffectiveStatusOverlayFor(fm, string(where), blob, busRecs, id)
				if where != store.StateBacklog {
					return nil, fmt.Errorf("%s is %s on origin/main: a raft takes backlog issues only", id, st)
				}
				if st == "prepared" && fm["design"] != "ready" {
					return nil, fmt.Errorf("%s is prepared on origin/main without design: ready", id)
				}
				if st == "prepared" {
					mDir := p[:len(p)-len(id)-4]
					mFiles := stateutil.TreeFolderFiles(snap.Paths, snap.Read, mDir)
					if prob := trackerfmt.PreparedReadProblem(mFiles, stateutil.DesignRecord(id, mFiles)); prob != "" {
						return nil, fmt.Errorf("%s is prepared on origin/main but %s", id, prob)
					}
				}
				if st != "new" && st != "prepared" {
					return nil, fmt.Errorf("%s is %s on origin/main, not new or prepared", id, st)
				}
				kinds[st] = true
				if fm["solo"] == "true" {
					solo = id
				}
				tName, _ := store.TypeForPrefix(id[:1])
				isBoundInRaft := (withOf[id] != "" && idSet[withOf[id]]) || hasWithChild[id]
				if !isBoundInRaft && !store.CanRaftContain(rtype, tName) {
					if rtype == "chore" {
						return nil, fmt.Errorf("%s is a %s; a chore raft cannot contain it", id, tName)
					}
					return nil, fmt.Errorf("%s is a %s; a %s raft cannot contain it (only supporting chores may join a %s raft)", id, tName, rtype, rtype)
				}
				if st == "new" {
					if newMemberPaths == nil {
						newMemberPaths = make(map[string]string)
					}
					newMemberPaths[id] = p
				}
			}
			if kinds["new"] && kinds["prepared"] {
				return nil, fmt.Errorf("a raft is made of new issues (claimed with it) or of prepared ones (z-raft), not both")
			}
			if solo != "" && len(ids) > 1 {
				allBoundToSolo := true
				for _, id := range ids {
					if id == solo {
						continue
					}
					cur := id
					seen := map[string]bool{}
					ok := false
					for cur != "" && !seen[cur] {
						seen[cur] = true
						p := withOf[cur]
						if p == solo {
							ok = true
							break
						}
						cur = p
					}
					if !ok {
						allBoundToSolo = false
						break
					}
				}
				if !allBoundToSolo {
					return nil, fmt.Errorf("%s is solo: true (a recorded user decision): it is rafted alone", solo)
				}
			}
			projName, perr := stateutil.ProjectNameOf(e.RepoRoot, root)
			if perr != nil {
				return nil, perr
			}
			vars := map[string]string{
				"ID":      chosen,
				"TYPE":    rtype,
				"TITLE":   stateutil.SlugToTitle(slug),
				"SLUG":    slug,
				"SINGLE":  singleStr,
				"ISSUES":  strings.Join(ids, ", "),
				"DATE":    stateutil.TodayLocal(),
				"PROJECT": projName,
			}
			raftText, terr := stateutil.RenderTemplateFile(e.RepoRoot, stateutil.TemplatesDir+"/raft/doc.md", vars)
			if terr != nil {
				return nil, terr
			}
			raftText, terr = stateutil.WithFront(raftText, "status", claim)
			if terr != nil {
				return nil, terr
			}
			if common := stateutil.TributaryCommon(tribLines); common != "" {
				raftText, terr = stateutil.WithFront(raftText, "tributary", common)
				if terr != nil {
					return nil, terr
				}
			}
			checkText, cerr := stateutil.RenderTemplateFile(e.RepoRoot, stateutil.TemplatesDir+"/raft/check.sh", vars)
			if cerr != nil {
				return nil, cerr
			}
			changes = append(changes,
				publish.Change{Path: fmt.Sprintf("%s/rafts/%s/%s.md", root, chosen, chosen), Content: raftText},
				publish.Change{Path: fmt.Sprintf("%s/rafts/%s/check.sh", root, chosen), Content: checkText, Mode: "100755"},
			)
			if raise != nil {
				changes = append(changes, *raise)
			}
			claimedNewMembers = newMemberPaths
			return changes, nil
		}
		_, perr := stateutil.PublishCommit(ctx, e, build, func() string {
			return fmt.Sprintf("tracker: new raft %s %s", chosen, slug)
		}, publish.Options{
			Guard: stateutil.GuardOptions(nil),
			Env:   e.Environ,
		})
		if perr != nil {
			return stateutil.CLIFailf("new raft: %s", perr.Error())
		}
		if len(claimedNewMembers) > 0 {
			bus := stateutil.NewBus(e)
			_, berr := bus.MutateStatusCAS(ctx, true, func(cur map[string]statebus.StatusRecord) (map[string]statebus.StatusRecord, string, error) {
				next := make(map[string]statebus.StatusRecord, len(cur)+len(claimedNewMembers))
				for k, v := range cur {
					next[k] = v
				}
				nowSec := float64(time.Now().UnixMilli()) / 1000.0
				for mid, mp := range claimedNewMembers {
					blob := stateutil.OriginBlobSHA(ctx, e.RepoRoot, e.Environ, mp)
					next[mid] = statebus.StatusRecord{
						Version:     1,
						ID:          mid,
						State:       "preparing",
						Stamp:       claim,
						BaseDocBlob: blob,
						UpdatedAt:   nowSec,
						Actor:       actor,
						Via:         "new-raft",
						Unblocked:   cur[mid].Unblocked,
					}
				}
				return next, fmt.Sprintf("tracker: new raft %s members preparing", chosen), nil
			})
			if berr != nil {
				return stateutil.CLIFailf("new raft: %s", berr.Error())
			}
		}
		if err := stateutil.RememberClaim(e.RepoRoot, e.Environ, chosen, claim); err != nil {
			return err
		}
		// f0618: from the main checkout the claim's edits go to the raft's stage; a worktree merges and commits them
		space := &stateutil.RaftSpace{Dir: e.RepoRoot, Tracker: tracker}
		if stateutil.InMain(ctx, e) {
			if words, _ := stateutil.PullMain(ctx, e); words != "" {
				fmt.Fprintf(e.Stderr, "new raft: the main checkout was not brought up to origin/main: %s\n", words)
			}
			opened, oerr := stateutil.OpenRaftSpace(ctx, e, "new raft", chosen, ids...)
			if oerr != nil {
				return oerr
			}
			space = opened
		} else if err := stateutil.MergeOrigin(ctx, e.RepoRoot, e.Environ); err != nil {
			return err
		}
		defer space.Close()
		tracker := space.Tracker
		grouped := make([]string, 0)
		for _, id := range ids {
			item, gerr := tracker.Get(id)
			if gerr != nil {
				return stateutil.EngineErr(gerr)
			}
			if serr := tracker.SetFront(item.Doc, "raft", chosen); serr != nil {
				return stateutil.EngineErr(serr)
			}
			if aerr := space.Add(ctx, e, item.Doc); aerr != nil {
				return aerr
			}
			if aerr := space.Record(ctx, e, item.Dir, id, "rafted", actor, stateutil.RaftDetail(chosen, via)); aerr != nil {
				return aerr
			}
			rawDoc, rerr := os.ReadFile(filepath.Join(space.Dir, filepath.FromSlash(item.Doc)))
			if rerr != nil {
				return stateutil.EngineErr(rerr)
			}
			if cli.EffectiveStatus(cli.LenientFront(string(rawDoc)), string(item.State)) == "prepared" {
				grouped = append(grouped, id)
			}
		}
		if len(grouped) > 0 {
			raftItem, gerr := tracker.Get(chosen)
			if gerr != nil {
				return stateutil.EngineErr(gerr)
			}
			if rerr := stateutil.RecordGrouped(ctx, e.RepoRoot, e.Environ, tracker, raftItem.Doc, grouped, false); rerr != nil {
				return rerr
			}
			if aerr := space.Add(ctx, e, raftItem.Doc); aerr != nil {
				return aerr
			}
		}
		if cerr := space.Commit(ctx, e, fmt.Sprintf("tracker: %s members", chosen)); cerr != nil {
			return cerr
		}
		model.AutospendMark(ctx, e, chosen)
		if space.Stage != nil {
			// the raft's document to edit is the staged one
			fmt.Fprintln(e.Stdout, filepath.Join(space.Stage.Dir, filepath.FromSlash(fmt.Sprintf("%s/rafts/%s/%s.md", root, chosen, chosen))))
			return nil
		}
		fmt.Fprintf(e.Stdout, "%s/rafts/%s/%s.md\n", root, chosen, chosen)
		return nil
	}

	if err := slugTakenHere(e.RepoRoot, tracker.Registry, "raft", slug); err != nil {
		return stateutil.CLIFail("new raft: " + err.Error())
	}
	localIDSet := make(map[string]bool, len(pos))
	for i := 3; i < len(pos); i++ {
		localIDSet[pos[i]] = true
	}
	localHasWithChild := make(map[string]bool, len(pos))
	localIssues := make([]*store.Item, 0, len(pos))
	localFronts := make(map[string]map[string]string, len(pos))
	for i := 3; i < len(pos); i++ {
		issue, gerr := tracker.Get(pos[i])
		if gerr != nil {
			return stateutil.EngineErr(gerr)
		}
		fm, ferr := tracker.ReadFront(issue.Doc)
		if ferr != nil {
			return stateutil.EngineErr(ferr)
		}
		fmMap := make(map[string]string, 2)
		if w, _ := fm.Get("with"); w != "" {
			fmMap["with"] = w
			if localIDSet[w] {
				localHasWithChild[w] = true
			}
		}
		if cur, _ := fm.Get("raft"); cur != "" {
			fmMap["raft"] = cur
		}
		localIssues = append(localIssues, issue)
		localFronts[issue.ID] = fmMap
	}
	members := make([]store.Item, 0)
	for _, issue := range localIssues {
		itType, terr := tracker.TypeOf(*issue)
		if terr != nil {
			return stateutil.EngineErr(terr)
		}
		fmMap := localFronts[issue.ID]
		withID := fmMap["with"]
		isBoundInRaft := (withID != "" && localIDSet[withID]) || localHasWithChild[issue.ID]
		if !isBoundInRaft && !store.CanRaftContain(rtype, itType) {
			if rtype == "chore" {
				return stateutil.CLIFailf("%s is a %s; a chore raft cannot contain it", issue.ID, itType)
			}
			return stateutil.CLIFailf("%s is a %s; a %s raft cannot contain it (only supporting chores may join a %s raft)", issue.ID, itType, rtype, rtype)
		}
		if cur := fmMap["raft"]; cur != "" {
			return stateutil.CLIFailf("%s already belongs to %s", issue.ID, cur)
		}
		members = append(members, *issue)
	}
	if len(members) == 0 {
		return stateutil.CLIFail("a raft needs at least one issue")
	}
	root := members[0].Root
	for _, m := range members {
		if m.Root != root {
			return stateutil.CLIFailf("a raft holds issues of one project: %s is in %s, not %s", m.ID, m.Root, root)
		}
	}
	if root != wanted {
		return stateutil.CLIFailf("the raft is made in %s: %s is in %s", wanted, members[0].ID, root)
	}
	n, err := localNumber(e.RepoRoot, tracker.Registry, "raft", func() (int, error) {
		return tracker.NextNumber(store.KindRaft, stateutil.OriginIDs(ctx, e.RepoRoot, e.Environ, store.KindRaft, pub))
	})
	if err != nil {
		return stateutil.EngineErr(err)
	}
	id := store.FormatID("R", n)
	dir := store.DirFor(store.KindRaft, store.StateBacklog, id, root)
	absDir := filepath.Join(e.RepoRoot, filepath.FromSlash(dir))
	if err := os.MkdirAll(absDir, 0o755); err != nil {
		return stateutil.EngineErr(err)
	}
	ids := make([]string, 0, len(members))
	tribLines := make([]string, 0, len(members))
	for _, m := range members {
		ids = append(ids, m.ID)
		if serr := tracker.SetFront(m.Doc, "raft", id); serr != nil {
			return stateutil.EngineErr(serr)
		}
		if aerr := stateutil.AppendAndStage(ctx, e.RepoRoot, e.Environ, m.Dir, m.ID, "rafted", actor, stateutil.RaftDetail(id, via)); aerr != nil {
			return aerr
		}
		fm, _ := tracker.ReadFront(m.Doc)
		trib, _ := fm.Get("tributary")
		tribLines = append(tribLines, trib)
	}
	projName, err := stateutil.ProjectNameOf(e.RepoRoot, root)
	if err != nil {
		return err
	}
	vars := map[string]string{
		"ID":      id,
		"TYPE":    rtype,
		"TITLE":   stateutil.SlugToTitle(slug),
		"SLUG":    slug,
		"SINGLE":  singleStr,
		"ISSUES":  strings.Join(ids, ", "),
		"DATE":    stateutil.TodayLocal(),
		"PROJECT": projName,
	}
	localText, err := stateutil.RenderTemplateFile(e.RepoRoot, stateutil.TemplatesDir+"/raft/doc.md", vars)
	if err != nil {
		return err
	}
	if common := stateutil.TributaryCommon(tribLines); common != "" {
		localText, err = stateutil.WithFront(localText, "tributary", common)
		if err != nil {
			return err
		}
	}
	if err := fsx.ReplaceFile(filepath.Join(absDir, id+".md"), []byte(localText), 0o644); err != nil {
		return stateutil.EngineErr(err)
	}
	checkText, err := stateutil.RenderTemplateFile(e.RepoRoot, stateutil.TemplatesDir+"/raft/check.sh", vars)
	if err != nil {
		return err
	}
	if err := fsx.ReplaceFile(filepath.Join(absDir, "check.sh"), []byte(checkText), 0o755); err != nil {
		return stateutil.EngineErr(err)
	}
	fmt.Fprintf(e.Stdout, "%s/%s.md\n", dir, id)
	return nil
}
