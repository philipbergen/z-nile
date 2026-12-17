// f0618 AC2: zn close (without --carry) and zn rework run from the main checkout through the batched plumbing AC1
// pins (no worktree, the main checkout brought up to what they publish), --carry still refuses there, and the
// human-terminal guard of rework holds.
// SEQUESTERED: check.sh runs it inside a copy of z-nile/go, in internal/porttest, with porttest_helpers_test.go.
package porttest

import (
	"strings"
	"testing"
)

func TestF0618AC2_CloseFromMain(t *testing.T) {
	f := f18Fx(t, "close")
	code, _ := f18Zn(f, one("close", "c0010", "--reason", "not wanted any more"))
	f18Expect(f, code == 0, "zn close in the main checkout: exit %d", code)
	doc, ok := f18Show(f, "main", portItems+"c0010/c0010.md")
	f18Expect(f, ok && strings.Contains(doc, "status: closed-") && strings.Contains(doc, "not wanted any more"), "origin's c0010 is not closed:\n%s", doc)
	f18NoWorktree(f, "zn close")
	f18Current(f, "zn close")

	before := f.git(f.origin, "rev-parse", "main")
	code, _ = f18Zn(f, one("close", "c0011", "--reason", "x", "--carry"))
	f18Expect(f, code != 0, "zn close --carry ran in the main checkout")
	f18Expect(f, f.git(f.origin, "rev-parse", "main") == before, "a refused close --carry moved origin's main")
	code, _ = f18Zn(f, one("close", "f0005", "--reason", "done already"))
	f18Expect(f, code != 0, "zn close took a done item")
	f18Expect(f, f.git(f.origin, "rev-parse", "main") == before, "a refused close moved origin's main")
	f18NoWorktree(f, "the refused closes")
}

func TestF0618AC2_ReworkFromMain(t *testing.T) {
	f := f18Fx(t, "rework")
	before := f.git(f.origin, "rev-parse", "main")
	code, _ := f18Zn(f, step{env: []string{"ZN_DISPATCH=1"}, args: []string{"rework", "c0011", "--stage", "design", "--note", "use another file"}})
	f18Expect(f, code != 0, "an agent's rework was taken")
	f18Expect(f, f.git(f.origin, "rev-parse", "main") == before, "a refused rework moved origin's main")

	code, _ = f18Zn(f, step{tty: true, args: []string{"rework", "c0011", "--stage", "design", "--note", "use another file"}})
	f18Expect(f, code == 0, "zn rework at a terminal in the main checkout: exit %d", code)
	rework, ok := f18Show(f, "main", portItems+"c0011/rework.md")
	f18Expect(f, ok && strings.Contains(rework, "use another file"), "origin has no rework of c0011:\n%s", rework)
	f18NoWorktree(f, "zn rework")
	f18Current(f, "zn rework")
}
