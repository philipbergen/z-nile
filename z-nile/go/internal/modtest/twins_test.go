package modtest

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// The twins of cmd/znlive's TestLiveSpecsWatchEveryGoSource and internal/web's TestNoGoSourceRecordsAnApproval, which
// walk the whole module: the originals run only when their own package is affected, so a new package elsewhere would
// meet them only in a full run. These run on every Go change (internal/modtest is always selected). The originals stay:
// promoted specs run them by name.

// goSources lists the files a live spec's watch file must name: every non-test .go file under goRoot and its go.mod, as
// repository-relative paths (prefix names goRoot's place, "z-nile/go").
func goSources(goRoot, prefix string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(goRoot, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		name := d.Name()
		if (strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go")) || name == "go.mod" {
			rel, _ := filepath.Rel(goRoot, p)
			out = append(out, prefix+"/"+filepath.ToSlash(rel))
		}
		return nil
	})
	sort.Strings(out)
	return out, err
}

// unwatched names the sources a watch file does not list, as one message ("" when it lists them all).
func unwatched(watch string, sources []string) string {
	listed := map[string]bool{}
	for _, l := range strings.Split(watch, "\n") {
		listed[strings.TrimSpace(l)] = true
	}
	var missing []string
	for _, s := range sources {
		if !listed[s] {
			missing = append(missing, s)
		}
	}
	return strings.Join(missing, ", ")
}

// TestLiveSpecsWatchEveryGoSource is cmd/znlive's test of that name over the whole module: the live spec's watch file
// names every non-test Go source and go.mod. It skips in a lone copy of the module, as the original does.
func TestLiveSpecsWatchEveryGoSource(t *testing.T) {
	t.Parallel()
	goRoot, err := filepath.Abs("../..") // affected: z-nile/tests/tooling
	if err != nil {
		t.Fatal(err)
	}
	specs := filepath.Join(goRoot, "..", "tests", "tooling")
	if _, err := os.Stat(specs); err != nil {
		t.Skipf("no specs beside the module: %v", err)
	}
	sources, err := goSources(goRoot, "z-nile/go")
	if err != nil || len(sources) < 10 {
		t.Fatalf("the Go sources: %d %v", len(sources), err)
	}
	for _, name := range []string{"live-cli"} {
		b, err := os.ReadFile(filepath.Join(specs, name+".watch.txt"))
		if err != nil {
			t.Fatal(err)
		}
		if missing := unwatched(string(b), sources); missing != "" {
			t.Errorf("%s.watch.txt does not name: %s", name, missing)
		}
	}
}

// TestNoGoSourceRecordsAnApproval is internal/web's test of that name over the whole module: no daemon package imports a
// zn command, and internal/web names nothing that records a ruling, touches tracker files, or runs a program.
func TestNoGoSourceRecordsAnApproval(t *testing.T) {
	t.Parallel()
	root := filepath.Join("..", "..") // affected: local (the module this package checks; internal/modtest is always run)
	bannedWeb := []string{`"ruling"`, `approve --apply`, `os/exec`, `os.WriteFile`, `os.Create`, `approval.md`, `rework.md`, `.trackers/`}
	bannedOther := []string{`"approve"`}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return err
		}
		slash := filepath.ToSlash(p)
		if strings.Contains(slash, "/cmd/zn/") || strings.Contains(slash, "/internal/host/") {
			return nil // the zn binary and the host layer are the person's own commands, not the daemon
		}
		b, _ := os.ReadFile(p)
		src := string(b)
		if !strings.Contains(slash, "/internal/cmd/") && strings.Contains(src, `"znile/internal/cmd/`) {
			// internal/eval is the eval harness (never imported by the daemon) and imports only the read-only models reader guardutil (f0529)
			allowEval := strings.Contains(slash, "/internal/eval/") && onlyGuardutilCmdImport(src)
			if !allowEval {
				t.Errorf("%s imports znile/internal/cmd/ (daemon packages must not import zn CLI commands)", p)
			}
		}
		if strings.HasSuffix(slash, "/internal/cmd/query/rounds.go") ||
			strings.HasSuffix(slash, "/internal/cmd/guardutil/models.go") ||
			strings.HasSuffix(slash, "/internal/cmd/dream/eval.go") ||
			strings.HasSuffix(slash, "/internal/cmd/talk/harness.go") ||
			strings.HasSuffix(slash, "/internal/escalation/escalation.go") {
			// read-only CLI query/model-table/talk parsers matching markdown "Verdict: approve" or the ".models.toml" activity name "approve", or escalation's pure resolve-decision vocabulary ("approve" decision in escalation.md, never writes approval.md)
			return nil
		}
		if strings.Contains(slash, "/internal/cmd/approve/") || strings.HasSuffix(slash, "/internal/boundcmd/boundcmd.go") {
			// c0594: `./zn approve` itself, the person's own command, which refuses an agent's session and a run with no terminal; and the hook's
			// rule that refuses an agent `./zn approve`. The daemon reaches neither: the check above keeps internal/cmd out of its packages
			return nil
		}
		if strings.HasSuffix(slash, "/internal/livecmd/engine.go") {
			// f0482: the reviewed engine bridge invokes the native Go zn binary; it must never touch tracker files or reference lunepin/.luau directly.
			for _, w := range []string{`approval.md`, `rework.md`, `questions.md`, `.trackers/`, `os.WriteFile`, `os.Create`, `lunepin`, `.luau`} {
				if strings.Contains(src, w) {
					t.Errorf("%s directly references %s", p, w)
				}
			}
			return nil
		}
		if strings.Contains(slash, "/internal/web/") {
			for _, w := range bannedWeb {
				if strings.Contains(src, w) {
					t.Errorf("%s names %s", p, w)
				}
			}
			return nil
		}
		for _, w := range bannedOther {
			if strings.Contains(src, w) {
				t.Errorf("%s names %s", p, w)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func onlyGuardutilCmdImport(src string) bool {
	rest := src
	for {
		i := strings.Index(rest, `"znile/internal/cmd/`)
		if i < 0 {
			return true
		}
		rest = rest[i:]
		if !strings.HasPrefix(rest, `"znile/internal/cmd/guardutil"`) {
			return false
		}
		rest = rest[len(`"znile/internal/cmd/guardutil"`):]
	}
}
