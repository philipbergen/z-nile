package metrics

// f0626 AC5 (sequestered): `./zn metrics` prints the trust streaks after f0532's lead-time section: for each category the current
// and longest streak of owner approvals with no change ruling, the date of the last reset and the ready mark at 10 in a row, then
// what it read and what it could not count, from a git fixture's committed approval.md, guesses.md and rework.md files; it changes
// nothing in the checkout, and a rework.md that does not parse ends the command naming the section and the file. check.sh runs this
// file from a copy of z-nile/go under the home's .cache, placed in internal/cmd/metrics beside the package's own tests.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
)

const f0626H = "abababababababababababababababababababababababababababababababab"

func f0626Put(t *testing.T, repo, rel, text string) {
	t.Helper()
	p := filepath.Join(repo, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func f0626Doc(id, risk string) string {
	r := ""
	if risk != "" {
		r = "risk: " + risk + "\n"
	}
	return "---\nid: " + id + "\ntype: chore\ntitle: T\nslug: t\nraft: \n" + r + "status: new-a-b-c\n---\n\n# " + id + ": T\n\n## Open to the human\nnone\n"
}

// f0626Guesses is a guesses.md of the given lines, and the guesses part hash of each of its versions (index k: its first k guesses).
func f0626Guesses(lines ...string) (string, []string) {
	var hashes []string
	for k := 0; k <= len(lines); k++ {
		text := "# guesses\n" + strings.Join(lines[:k], "\n")
		if k > 0 {
			text += "\n"
		}
		sum := sha256.Sum256([]byte(text))
		hashes = append(hashes, hex.EncodeToString(sum[:]))
	}
	return "# guesses\n" + strings.Join(lines, "\n") + "\n", hashes
}

func f0626Approvals(rows ...string) string {
	return "# approval\nwhen\twho\thash\tparts\n" + strings.Join(rows, "")
}

func f0626Row(when, guesses string) string {
	parts := "design=" + f0626H
	if guesses != "" {
		parts += ";guesses=" + guesses
	}
	return when + "\tAnn\t" + f0626H + "\t" + parts + "\n"
}

func f0626Rework(entries ...string) string { return "# rework\n" + strings.Join(entries, "") }

func f0626Entry(n int, stage, when, guess string) string {
	rejected := f0626H
	if stage == "code" {
		rejected = "patch 0123456789abcdef0123456789abcdef01234567"
	}
	return fmt.Sprintf("\n## W%d (%s, %s)\n- guess: %s\n- rejected: %s\n- owner: o\n", n, stage, when, guess, rejected)
}

func f0626Run(t *testing.T, repo string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := Run(context.Background(), guardutil.Env{RepoRoot: repo, Environ: gittest.Env(t, "ZN_LIVE=off"), Stdout: &out, Stderr: &errOut, SkipBeat: true}, nil)
	return code, out.String(), errOut.String()
}

// f0626Section is the trust section of a metrics report: its heading line through the line before the next blank line.
func f0626Section(t *testing.T, s string) []string {
	t.Helper()
	i := strings.Index(s, "\nTrust streaks (")
	if i < 0 {
		t.Fatalf("no trust section:\n%s", s)
	}
	body := s[i+1:]
	if j := strings.Index(body, "\n\n"); j >= 0 {
		body = body[:j]
	}
	return strings.Split(strings.TrimSuffix(body, "\n"), "\n")
}

func TestF0626MetricsTrustStreaks(t *testing.T) {
	repo := t.TempDir()
	gittest.Run(t, repo, gittest.Env(t), "init", "-q", "-b", "main")
	f0626Put(t, repo, ".gitignore", ".cache/\n")
	f0626Put(t, repo, "z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n\n"+
		"[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n")
	zn, pm := ".trackers/z-nile/issues/", ".trackers/pickman/issues/"

	// c0101 (easy, done): risk G1 and design G2 approved 12-01, G2 changed 12-02, build G3 approved 12-03.
	g, h := f0626Guesses("- G1 (design, 2026-12-01): risk of c0101 Chose: easy Why: w",
		"- G2 (design, 2026-12-01): where Chose: here Why: w", "- G3 (build, 2026-12-02): layout Chose: one Why: w")
	d := zn + "done/c0101/"
	f0626Put(t, repo, d+"c0101.md", f0626Doc("c0101", "easy"))
	f0626Put(t, repo, d+"guesses.md", g)
	f0626Put(t, repo, d+"approval.md", f0626Approvals(f0626Row("2026-12-03T10:00:00Z", h[3]), f0626Row("2026-12-01T10:00:00Z", h[2])))
	f0626Put(t, repo, d+"rework.md", f0626Rework(f0626Entry(1, "design", "2026-12-02T09:00:00Z", "G2")))
	// c0201 (pickman, no risk line: normal): raft G1 approved 12-01, the whole ticket reworked 12-04.
	g, h = f0626Guesses("- G1 (raft, 2026-12-01): order Chose: a Why: w")
	f0626Put(t, repo, pm+"c0201/c0201.md", f0626Doc("c0201", ""))
	f0626Put(t, repo, pm+"c0201/guesses.md", g)
	f0626Put(t, repo, pm+"c0201/approval.md", f0626Approvals(f0626Row("2026-12-01T10:00:00Z", h[1])))
	f0626Put(t, repo, pm+"c0201/rework.md", f0626Rework(f0626Entry(1, "code", "2026-12-04T08:00:00Z", "none")))
	// c0102 (risky): a guesses.md that does not parse
	f0626Put(t, repo, zn+"c0102/c0102.md", f0626Doc("c0102", "risky"))
	f0626Put(t, repo, zn+"c0102/guesses.md", "# guesses\n\nnot a guess\n")
	f0626Put(t, repo, zn+"c0102/approval.md", f0626Approvals(f0626Row("2026-12-02T00:00:00Z", f0626H)))
	// c0103 (normal): an approval whose guesses hash matches no version
	g, _ = f0626Guesses("- G1 (design, 2026-12-01): a Chose: b Why: w")
	f0626Put(t, repo, zn+"c0103/c0103.md", f0626Doc("c0103", "normal"))
	f0626Put(t, repo, zn+"c0103/guesses.md", g)
	f0626Put(t, repo, zn+"c0103/approval.md", f0626Approvals(f0626Row("2026-12-05T10:00:00Z", f0626H)))
	// c0104: guesses and no ruling, counted nowhere
	f0626Put(t, repo, zn+"c0104/c0104.md", f0626Doc("c0104", "easy"))
	f0626Put(t, repo, zn+"c0104/guesses.md", g)
	// c0105: a risk that is no category
	f0626Put(t, repo, zn+"c0105/c0105.md", f0626Doc("c0105", "high"))
	f0626Put(t, repo, zn+"c0105/approval.md", f0626Approvals(f0626Row("2026-12-05T11:00:00Z", "")))
	// c0106 (easy): a change naming a guess it does not hold, read as a rework of the whole ticket
	f0626Put(t, repo, zn+"c0106/c0106.md", f0626Doc("c0106", "easy"))
	f0626Put(t, repo, zn+"c0106/rework.md", f0626Rework(f0626Entry(1, "design", "2026-12-05T12:00:00Z", "G7")))
	// c0108 (normal): eleven approvals, 12-06 to 12-16
	var rows []string
	for day := 6; day <= 16; day++ {
		rows = append(rows, f0626Row(fmt.Sprintf("2026-12-%02dT10:00:00Z", day), ""))
	}
	f0626Put(t, repo, zn+"c0108/c0108.md", f0626Doc("c0108", "normal"))
	f0626Put(t, repo, zn+"c0108/approval.md", f0626Approvals(rows...))
	env := gittest.Env(t, "GIT_COMMITTER_DATE=2026-12-17T00:00:00Z", "GIT_AUTHOR_DATE=2026-12-17T00:00:00Z")
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-q", "-m", "fixture")

	before := gittest.Run(t, repo, gittest.Env(t), "status", "--porcelain")
	code, s, errOut := f0626Run(t, repo)
	if code != 0 {
		t.Fatalf("metrics: exit %d\n%s", code, errOut)
	}
	want := []string{
		"Trust streaks (owner rulings in time order: a streak counts approvals with no change ruling since the category's last reset; 10 in a row marks it ready for lighter-touch review; no trust setting is changed).",
		"| category | current streak | longest streak | last reset | lighter-touch review |",
		"|---|---|---|---|---|",
		"| risk proposals | 1 | 1 | never | - |",
		"| design guesses | 0 | 0 | 2026-12-02 | - |",
		"| raft guesses | 0 | 1 | 2026-12-04 | - |",
		"| build guesses | 1 | 1 | never | - |",
		"| easy tickets | 0 | 1 | 2026-12-05 | - |",
		"| normal tickets | 12 | 12 | 2026-12-04 | ready |",
		"| risky tickets | 1 | 1 | never | - |",
		"Rulings read: 17 approvals and 3 reworks (2 naming a guess) on 7 tickets.",
		"Not counted: 1 tickets whose guesses.md does not parse (their guesses); 1 approvals whose guesses hash matches no version of guesses.md (the guesses they approved); 1 tickets whose risk is not easy, normal or risky (their whole-ticket streak).",
		"Read as reworks of the whole ticket: 1 changes naming a guess its guesses.md does not hold.",
	}
	if got := f0626Section(t, s); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("the section:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if i, j := strings.Index(s, "\nTrust streaks ("), strings.Index(s, "\nLead time by bucket ("); j < 0 || i < j {
		t.Errorf("the trust section must follow the lead-time section:\n%s", s)
	}
	if after := gittest.Run(t, repo, gittest.Env(t), "status", "--porcelain"); after != before {
		t.Errorf("metrics changed the checkout:\n%s\nwas:\n%s", after, before)
	}

	// a rework.md that does not parse ends the command, naming the section and the file
	f0626Put(t, repo, zn+"c0106/rework.md", "# rework\n\n## W1 (design)\n")
	code, _, errOut = f0626Run(t, repo)
	if code == 0 || !strings.Contains(errOut, "trust streaks") || !strings.Contains(errOut, "rework.md") || !strings.Contains(errOut, "c0106") {
		t.Errorf("a bad rework.md: exit %d, stderr %q", code, errOut)
	}
}

func TestF0626MetricsTrustStreaksWithNoRulings(t *testing.T) {
	repo := t.TempDir()
	gittest.Run(t, repo, gittest.Env(t), "init", "-q", "-b", "main")
	f0626Put(t, repo, ".gitignore", ".cache/\n")
	f0626Put(t, repo, "z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	f0626Put(t, repo, ".trackers/z-nile/issues/c0101/c0101.md", f0626Doc("c0101", "easy"))
	gittest.Run(t, repo, gittest.Env(t), "add", "-A")
	gittest.Run(t, repo, gittest.Env(t), "commit", "-q", "-m", "fixture")
	code, s, errOut := f0626Run(t, repo)
	if code != 0 {
		t.Fatalf("metrics: exit %d\n%s", code, errOut)
	}
	got := strings.Join(f0626Section(t, s), "\n")
	for _, line := range []string{"| risk proposals | 0 | 0 | never | - |", "| risky tickets | 0 | 0 | never | - |",
		"Rulings read: 0 approvals and 0 reworks (0 naming a guess) on 0 tickets."} {
		if !strings.Contains(got, line) {
			t.Errorf("missing %q in\n%s", line, got)
		}
	}
	if strings.Contains(got, "Not counted") || strings.Contains(got, "Read as reworks") {
		t.Errorf("nothing to report as not counted:\n%s", got)
	}
}
