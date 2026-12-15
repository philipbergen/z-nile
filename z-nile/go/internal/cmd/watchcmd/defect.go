package watchcmd

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/fsx"
	"znile/internal/projects"
	"znile/internal/store"
)

const (
	slowRed  = "slow-tier-red"
	suiteRed = "suite-red"
	// ranWith tells a defect's reader why the command it names carries the override.
	ranWith = "The net ran it with ZN_LUAU_SPECS=run: without it the gate reports z-nile's unchanged suite specs " +
		"SKIP while they are suspended (origin/main:z-nile/settings.toml)."
)

var (
	itemIDRe       = regexp.MustCompile(`/([fdcR]\d{4})/`)
	notSlugRe      = regexp.MustCompile(`[^a-z0-9]+`)
	counterPhrase  = regexp.MustCompile(`^issue \d+ (\S+)`)
	defaultCounter = "issue 1 watch-net\nraft 1 watch-net\n"
)

// defect is what the net writes of a failure it found.
type defect struct {
	slug, title, problem, nonGoals, solution, design, touched, criterion, plan string
	checkName                                                                  string // of check.sh's one check, after "AC1: "
}

// missDefect is a spec whose watch file did not name the sources that broke it.
func missDefect(spec, commit string, sources []string) defect {
	slug := strings.Trim(notSlugRe.ReplaceAllString(strings.ToLower(spec), "-"), "-")
	if len(slug) > 48 {
		slug = strings.TrimRight(slug[:48], "-")
	}
	return defect{
		slug:  "watch-miss-" + slug,
		title: "Watch map missed " + spec,
		problem: fmt.Sprintf("%s failed on %s and its watch file did not name that change's source files (%s).\n"+
			"The watch-net run added those files to the watch file.", spec, commit, strings.Join(sources, ", ")),
		nonGoals:  "Rewriting the selector.",
		solution:  "The watch file now names the source files of the change that broke the test.",
		design:    "No code change beyond the watch file this run already wrote.",
		touched:   spec,
		criterion: fmt.Sprintf("%s's watch file names the source files of %s.", spec, commit),
		plan:      "The failing spec, re-run after the watch file lists the change.",
		checkName: "the watch file names the missed source files",
	}
}

// redDefect is a run of command that failed.
func redDefect(d defect, command string) defect {
	d.design = "No code change in this capture."
	d.criterion = command + " passes."
	d.plan = "`" + command + "`."
	d.checkName = command + " passes"
	return d
}

func slowDefect(specs []string, commit string) defect {
	listed := "the run named no spec"
	if len(specs) > 0 {
		listed = strings.Join(specs, ", ")
	}
	return redDefect(defect{
		slug:  slowRed,
		title: "Slow tier failed",
		problem: fmt.Sprintf("z-nile/check.sh --slow failed on %s. The failing specs: %s.\n"+
			"The fast suite had already passed. This defect is the slow tier's owner.\n%s", commit, listed, ranWith),
		nonGoals: "Running the slow tier on the landing path.",
		solution: "Each named spec is rewritten to the behaviour that replaced what it pinned, or deleted with a line saying what it pinned.",
		touched:  "z-nile/tests/slow.tsv",
	}, "ZN_LUAU_SPECS=run z-nile/check.sh --slow")
}

func suiteDefect(specs []string, commit string) defect {
	return redDefect(defect{
		slug:  suiteRed,
		title: "Suite failed after landing",
		problem: fmt.Sprintf("z-nile/check.sh --full failed on %s. The failing specs: %s.\n"+
			"Their watch files already covered what landed, so the map is not what missed them: the change broke them.\n%s",
			commit, strings.Join(specs, ", "), ranWith),
		nonGoals: "Rewriting the selector.",
		solution: "Each named spec passes again: the change that broke it is fixed, or the spec is rewritten to the behaviour that replaced what it pinned.",
		touched:  "z-nile/check.sh",
	}, "ZN_LUAU_SPECS=run z-nile/check.sh --full")
}

func (d defect) doc(id, today string) string {
	return strings.Join([]string{
		"---", "id: " + id, "type: defect", "title: " + d.title, "slug: " + d.slug, "raft: ", "depends_on: []", "emergent: false",
		"design: draft", "created: " + today, "status: backlog", "---", "",
		"# " + id + ": " + d.title, "",
		"## Problem", d.problem, "",
		"## Non-goals", d.nonGoals, "",
		"## Solution", d.solution, "",
		"## Design", d.design, "",
		"### Touched modules", "- `" + d.touched + "`", "",
		"## Acceptance criteria", "",
		"### Checked", "AC1: " + d.criterion, "",
		"### Judged", "",
		"### Observed", "",
		"## Test plan", d.plan, "",
	}, "\n")
}

func (d defect) check() string {
	return "#!/usr/bin/env bash\nHERE=\"$(cd \"$(dirname \"${BASH_SOURCE[0]}\")\" && pwd -P)\"\n" +
		"source \"$(git -C \"$HERE\" rev-parse --show-toplevel)/z-nile/lib/ac.sh\"\n" +
		"check \"AC1: " + d.checkName + "\" true\nfinish\n"
}

// IsOpenDefect reports whether the defect document at path is open: neither done or retired, nor closed as won't do.
func IsOpenDefect(path, text string) bool {
	return !strings.Contains(path, "/done/") && !strings.Contains(path, "/retired/") && !stateutil.ClosedDoc(text)
}

// docsNaming gives the documents that carry the line `slug: <slug>` somewhere.
func docsNaming(ctx context.Context, r repo, slug string) []string {
	out, _, ok := r.try(ctx, "grep", "-l", "-F", "slug: "+slug, "--", "*.md")
	if !ok {
		return nil
	}
	return linesOf(out)
}

// openDefect reports whether a defect with this slug is open. A document that only quotes the slug, in a design or a review, is none.
func openDefect(ctx context.Context, r repo, slug string) bool {
	for _, rel := range docsNaming(ctx, r, slug) {
		raw, err := os.ReadFile(filepath.Join(r.dir, filepath.FromSlash(rel)))
		if err != nil {
			continue
		}
		front := cli.LenientFront(string(raw))
		if front["type"] == "defect" && front["slug"] == slug && IsOpenDefect(rel, string(raw)) {
			return true
		}
	}
	return false
}

// write adds the defect to z-nile's tracker in the worktree, under the next free number, and raises the counter.
func (n *net) write(ctx context.Context, d defect) error {
	dir := n.wt.dir
	text, from := defaultCounter, guardutil.CounterFile
	for _, rel := range []string{guardutil.CounterFile, guardutil.OldCounterFile} {
		raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err == nil {
			text, from = string(raw), rel
			break
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	counter, ok := guardutil.ParseCounter(text)
	if !ok {
		return stateutil.CLIFailf("watch-net: %s does not parse", from)
	}
	phrase := "watch-net"
	if m := counterPhrase.FindStringSubmatch(text); m != nil {
		phrase = m[1]
	}
	reg, err := projects.Load(dir)
	if err != nil {
		return err
	}
	var used []string
	if tracked, _, ok := n.wt.try(ctx, append([]string{"ls-files", "--"}, reg.Roots()...)...); ok {
		for _, rel := range linesOf(tracked) {
			if m := itemIDRe.FindStringSubmatch(rel); m != nil {
				used = append(used, m[1])
			}
		}
	}
	number := stateutil.NextFreeID("issue", counter, used)
	id := store.FormatID("d", number)
	root := ".trackers/z-nile"
	if p, ok := reg.Named("z-nile"); ok {
		root = p.Root
	}
	folder := root + "/issues/" + id
	abs := filepath.Join(dir, filepath.FromSlash(folder))
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return err
	}
	if err := fsx.ReplaceFile(filepath.Join(abs, id+".md"), []byte(d.doc(id, stateutil.TodayLocal())), 0o644); err != nil {
		return err
	}
	if err := fsx.ReplaceFile(filepath.Join(abs, "check.sh"), []byte(d.check()), 0o755); err != nil {
		return err
	}
	counter.Issue = number + 1
	next := filepath.Join(dir, filepath.FromSlash(guardutil.CounterFile))
	if err := os.MkdirAll(filepath.Dir(next), 0o755); err != nil {
		return err
	}
	if err := fsx.ReplaceFile(next, []byte(stateutil.FormatCounter(counter, phrase)), 0o644); err != nil {
		return err
	}
	if from == guardutil.OldCounterFile {
		if err := fsx.ReplaceFile(filepath.Join(dir, filepath.FromSlash(from)), []byte(guardutil.Tombstone), 0o644); err != nil {
			return err
		}
	}
	fmt.Fprintf(n.out, "watch-net: captured %s/%s.md (%s)\n", folder, id, d.slug)
	return nil
}
