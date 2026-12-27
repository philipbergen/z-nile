package remap

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
)

const items = ".trackers/z-nile/issues/"

func issue(id, raft string) string {
	return fmt.Sprintf("---\nid: %s\ntype: chore\ntitle: One\nslug: one-%s\nraft: %s\ndepends_on: []\nemergent: false\ndesign: ready\ncreated: 2026-01-02\nidea: challenged\nrisk: normal\nsize: 40\nstatus: prepared-quiet-lucky-otter\n---\n\n# %s: One\n", id, strings.ToLower(id), raft, id)
}

func counter(n int) string {
	return fmt.Sprintf("issue %d amber-walrus-copper\nraft 5 brisk-otter-quiet\n", n)
}

// repository has the item c0010, which origin/main's compaction made c0001 after the branch was cut. Each of own is an item of the branch.
func repository(t *testing.T, own ...string) *gittest.Checkouts {
	t.Helper()
	c := gittest.NewCheckouts(t, map[string]string{
		"z-nile/projects.toml": "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n", ".trackers/next": counter(20),
		"z-nile/lib/fence.sh":    "pickman_guarded() { echo unguarded; }\n",
		items + "c0010/c0010.md": issue("c0010", ""), items + "c0010/check.sh": "true\n",
	})
	c.Git(c.Main, "rm", "-rq", items+"c0010")
	push(c, "tracker: compact ids", map[string]string{
		items + "c0001/c0001.md": issue("c0001", ""), items + "c0001/check.sh": "true\n", ".trackers/next": counter(2), guardutil.MapFile: "# map\nc0010 c0001\n",
	})
	for _, id := range own {
		c.Commit(c.Work, "own "+id, map[string]string{items + id + "/" + id + ".md": issue(id, ""), items + id + "/check.sh": "true\n"})
	}
	return c
}

func push(c *gittest.Checkouts, subject string, files map[string]string) {
	c.T.Helper()
	c.Git(c.Main, "pull", "-q", "--ff-only") // a remap may have reserved numbers
	c.Commit(c.Main, subject, files)
	c.Git(c.Main, "push", "-q")
}

func remapIn(c *gittest.Checkouts, env ...string) (code int, said string) {
	var out bytes.Buffer
	code = Run(context.Background(), guardutil.Env{RepoRoot: c.Work, Environ: append(env, c.Env...), Stdout: &out, Stderr: &out}, nil, Deps{})
	return code, out.String()
}

func refused(c *gittest.Checkouts, want string) {
	c.T.Helper()
	head := c.Git(c.Work, "rev-parse", "HEAD")
	status := c.Git(c.Work, "status", "--porcelain")
	if code, said := remapIn(c); code != 1 || !strings.Contains(said, want) {
		c.T.Errorf("exit %d, %q; want %q", code, said, want)
	}
	if c.Git(c.Work, "rev-parse", "HEAD") != head || c.Git(c.Work, "status", "--porcelain") != status {
		c.T.Errorf("the refusal %q changed the branch", want)
	}
}

// A branch is remapped once: one that has the compaction has the new ids already, and so has one that ran remap and could not merge.
func TestRefusesASecondRemap(t *testing.T) {
	t.Parallel()
	c := repository(t)
	c.Commit(c.Work, remapSubject, nil)
	refused(c, "this branch already ran remap")
	c.Git(c.Work, "reset", "-q", "--hard", "origin/main")
	refused(c, "this branch already has origin/main's compaction")
}

// What remap cannot do it refuses before it changes anything; it resets with --hard, so work that is not committed would be gone.
func TestRefusals(t *testing.T) {
	t.Parallel()
	c := repository(t, "c0015")
	c.Write(c.Work, map[string]string{"notes.txt": "not committed\n"})
	refused(c, "remap: the working tree is not clean")
	if raw, err := os.ReadFile(filepath.Join(c.Work, "notes.txt")); err != nil || string(raw) != "not committed\n" {
		t.Errorf("the work that was not committed: %q, %v", raw, err)
	}
	c.Git(c.Work, "clean", "-fdq")

	c.Commit(c.Work, "a broken item", map[string]string{items + "c0015/c0015.md": issue("c0015", "R0099")})
	refused(c, "the remapped tree fails the audit (above); nothing was committed")
	c.Git(c.Work, "reset", "-q", "--hard", "HEAD~1")

	push(c, "no counter", map[string]string{".trackers/next": "nothing\n"})
	refused(c, "origin/main has no usable")
	push(c, "a broken map", map[string]string{guardutil.MapFile: "c0010 to c0001\n"})
	refused(c, "does not parse")
	c.Git(c.Main, "rm", "-q", guardutil.MapFile)
	push(c, "no map", nil)
	refused(c, "nothing was compacted")
}

// The branch's own items take the next numbers of origin's counter, which is raised only when there are some, and not at all without a publish.
func TestOwnNumbers(t *testing.T) {
	t.Parallel()
	for name, row := range map[string]struct {
		own, env []string
		want     string
		counter  string
	}{
		"an own item":                     {[]string{"c0015"}, nil, "c0015 -> c0002", "issue 3 "},
		"none":                            {nil, nil, "c0010 -> c0001", "issue 2 "},
		"an own item, with no publishing": {[]string{"c0015"}, []string{"PICKMAN_PUBLISH=0"}, "c0015 -> c0002", "issue 2 "},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := repository(t, row.own...)
			code, said := remapIn(c, row.env...)
			if code != 0 || !strings.Contains(said, row.want) {
				t.Errorf("exit %d, %q; want %q", code, said, row.want)
			}
			if now := c.Git(c.Origin, "show", "main:.trackers/next"); !strings.HasPrefix(now, row.counter) {
				t.Errorf("origin's counter is %q, want %q", now, row.counter)
			}
		})
	}
}

// A branch with an older compaction's map is remapped again, and a merge that conflicts leaves the remap's commit and says what to do.
func TestMergeConflict(t *testing.T) {
	t.Parallel()
	c := repository(t)
	c.Commit(c.Work, "an older map", map[string]string{guardutil.MapFile: "# an older map\n"})
	code, said := remapIn(c)
	if code != 1 || !strings.Contains(said, "remap committed, but merging origin/main conflicts") {
		t.Errorf("exit %d, %q", code, said)
	}
	if subject := c.Git(c.Work, "log", "-1", "--format=%s"); subject != remapSubject {
		t.Errorf("the last commit is %q", subject)
	}
}

func TestRefusesTheMainCheckout(t *testing.T) {
	t.Parallel()
	c := *repository(t)
	c.Work = c.Main
	refused(&c, "remap must run inside a worktree")
}

// TestSettleProvenanceRecords covers stateutil.SettleRemapRecords on both a settleable two-sided provenance append across
// compaction and an unsettleable edit to an existing base row (verifying index restoration on failure).
func TestSettleProvenanceRecords(t *testing.T) {
	t.Parallel()
	const provHead = "# Provenance: %s\n\n| when | event | actor | detail |\n|---|---|---|---|\n"
	baseRow := "| 2026-01-01 00:00 | confirmed | human:Ann | - |\n"
	mainRow := "| 2026-01-02 00:00 | ranked | human:Bob | rank=1 |\n"
	workRow := "| 2026-01-03 00:00 | unblocked | human:Cy | - |\n"

	t.Run("unites two-sided appends across compaction", func(t *testing.T) {
		t.Parallel()
		c := gittest.NewCheckouts(t, map[string]string{
			".gitignore":                  ".cache/\n",
			"z-nile/projects.toml":        "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n",
			".trackers/next":              counter(20),
			"z-nile/lib/fence.sh":         "pickman_guarded() { echo unguarded; }\n",
			items + "c0010/c0010.md":      issue("c0010", ""),
			items + "c0010/check.sh":      "true\n",
			items + "c0010/provenance.md": fmt.Sprintf(provHead, "c0010") + baseRow,
		})
		c.Git(c.Main, "rm", "-rq", items+"c0010")
		push(c, "tracker: compact ids", map[string]string{
			items + "c0001/c0001.md":      issue("c0001", ""),
			items + "c0001/check.sh":      "true\n",
			items + "c0001/provenance.md": fmt.Sprintf(provHead, "c0001") + baseRow + mainRow,
			".trackers/next":              counter(2),
			guardutil.MapFile:             "# map\nc0010 c0001\n",
		})
		c.Commit(c.Work, "branch appends provenance", map[string]string{
			items + "c0010/provenance.md": fmt.Sprintf(provHead, "c0010") + baseRow + workRow,
		})
		code, said := remapIn(c)
		if code != 0 {
			t.Fatalf("remap exit %d: %s", code, said)
		}
		gotBytes, err := os.ReadFile(filepath.Join(c.Work, items+"c0001/provenance.md"))
		if err != nil {
			t.Fatal(err)
		}
		want := fmt.Sprintf(provHead, "c0001") + baseRow + mainRow + workRow
		if string(gotBytes) != want {
			t.Errorf("provenance.md =\n%s\nwant:\n%s", string(gotBytes), want)
		}
		if st := c.Git(c.Work, "status", "--porcelain"); st != "" {
			t.Errorf("dirty working tree after remap: %q", st)
		}
	})

	t.Run("fails closed on edited base row and restores index", func(t *testing.T) {
		t.Parallel()
		c := gittest.NewCheckouts(t, map[string]string{
			".gitignore":                  ".cache/\n",
			"z-nile/projects.toml":        "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n",
			".trackers/next":              counter(20),
			"z-nile/lib/fence.sh":         "pickman_guarded() { echo unguarded; }\n",
			items + "c0010/c0010.md":      issue("c0010", ""),
			items + "c0010/check.sh":      "true\n",
			items + "c0010/provenance.md": fmt.Sprintf(provHead, "c0010") + baseRow,
		})
		c.Git(c.Main, "rm", "-rq", items+"c0010")
		push(c, "tracker: compact ids", map[string]string{
			items + "c0001/c0001.md":      issue("c0001", ""),
			items + "c0001/check.sh":      "true\n",
			items + "c0001/provenance.md": fmt.Sprintf(provHead, "c0001") + baseRow + mainRow,
			".trackers/next":              counter(2),
			guardutil.MapFile:             "# map\nc0010 c0001\n",
		})
		// Rewrite the existing base row on the branch so provenance settlement must refuse.
		editedBase := "| 2026-01-01 00:00 | confirmed | human:Eve | rewritten |\n"
		c.Commit(c.Work, "branch rewrites base provenance row", map[string]string{
			items + "c0010/provenance.md": fmt.Sprintf(provHead, "c0010") + editedBase,
		})
		code, said := remapIn(c)
		if code != 1 || !strings.Contains(said, "remap committed, but merging origin/main conflicts") {
			t.Errorf("exit %d, %q; want conflict refusal", code, said)
		}
		if cached := c.Git(c.Work, "diff", "--cached", "--name-only"); cached != "" {
			t.Errorf("index leaked after failed provenance settlement: %q", cached)
		}
	})
}
