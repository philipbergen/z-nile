// f0615 AC2: z-nile/check.sh narrows the Go test stage in --affected and --static to what cmd/goaffected selects (shown
// by --plan, and end to end: an unaffected failing package is skipped, an affected one fails the gate), runs it for a
// change to only a watched file, runs none for an unrelated change, keeps ./... in --full, and keeps the old rule
// (./... exactly when the change touches z-nile/go) when the selector fails or is absent. The fixture is a clone of the
// checkout under test, with its working tree's z-nile/ laid over it and three fixture packages added to the real module,
// so no list of the selector's own dependencies is kept here.
package f0615

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const fix = "z-nile/go/internal/f0615fix"

// gateRepo makes origin.git and its clone main under a temporary folder, seeded with the checkout's HEAD, its working
// tree's z-nile/ and zn, and the fixture packages; it returns main.
func gateRepo(t *testing.T) string {
	t.Helper()
	tmp := t.TempDir()
	origin, main := filepath.Join(tmp, "origin.git"), filepath.Join(tmp, "main")
	head := strings.TrimSpace(must(t, top(t), nil, gitBin(), "rev-parse", "HEAD"))
	must(t, tmp, nil, gitBin(), "clone", "-q", "--bare", "--shared", top(t), origin)
	must(t, origin, nil, gitBin(), "branch", "-f", "main", head)
	must(t, origin, nil, gitBin(), "symbolic-ref", "HEAD", "refs/heads/main")
	must(t, tmp, nil, gitBin(), "clone", "-q", "-b", "main", origin, main)
	// the working tree under test, committed or not
	must(t, tmp, nil, "rsync", "-a", "--delete", "--exclude", "/.cache/", filepath.Join(top(t), "z-nile")+"/", filepath.Join(main, "z-nile")+"/")
	must(t, tmp, nil, "cp", filepath.Join(top(t), "zn"), filepath.Join(main, "zn"))
	// stages this test does not look at, as the gate fixtures of d0603 and f0424 drop them
	for _, rel := range []string{"z-nile/skills", ".agents", "z-nile/app", "z-nile/lib/repo-hooks/reference-transaction"} {
		if err := os.RemoveAll(filepath.Join(main, rel)); err != nil {
			t.Fatal(err)
		}
	}
	shared := "// Package shared is upstream of dep.\npackage shared\n\n// Val is one.\nfunc Val() int { return 1 }\n"
	write(t, filepath.Join(main, fix, "shared", "shared.go"), shared)
	write(t, filepath.Join(main, fix, "dep", "dep.go"), "// Package dep imports shared.\npackage dep\n\nimport \"znile/internal/f0615fix/shared\"\n\n// Sum is shared.Val.\nfunc Sum() int { return shared.Val() }\n")
	write(t, filepath.Join(main, fix, "dep", "dep_test.go"), "package dep\n\nimport \"testing\"\n\nfunc TestDepFails(t *testing.T) {\n\tt.Parallel()\n\tt.Fatal(\"intentional failure in dep\")\n}\n")
	write(t, filepath.Join(main, fix, "leaf", "leaf.go"), "// Package leaf is disjoint.\npackage leaf\n\n// Ok is true.\nfunc Ok() bool { return true }\n")
	write(t, filepath.Join(main, fix, "leaf", "leaf_test.go"), "package leaf\n\nimport \"testing\"\n\nfunc TestLeafPasses(t *testing.T) {\n\tt.Parallel()\n\tif !Ok() {\n\t\tt.Fatal(\"bad\")\n\t}\n}\n")
	// the live specs' watch files name every non-test Go source, as a real change that adds packages must
	for _, name := range []string{"live-cli", "live-autostart", "livecall"} {
		w := filepath.Join(main, "z-nile", "tests", "tooling", name+".watch.txt")
		if b, err := os.ReadFile(w); err == nil {
			add := fix + "/shared/shared.go\n" + fix + "/dep/dep.go\n" + fix + "/leaf/leaf.go\n"
			write(t, w, strings.TrimRight(string(b), "\n")+"\n"+add)
		}
	}
	must(t, main, gitEnv, gitBin(), "add", "-A")
	must(t, main, gitEnv, gitBin(), "commit", "-q", "-m", "f0615 fixture: the tree under test and the fixture packages")
	must(t, main, gitEnv, gitBin(), "push", "-q", "origin", "main")
	return main
}

// gate runs z-nile/check.sh --project z-nile with args in main.
func gate(t *testing.T, main string, args ...string) result {
	t.Helper()
	argv := append([]string{"z-nile/check.sh", "--project", "z-nile"}, args...)
	return run(t, main, []string{"ZN_PROOF_CACHE=off", "ZN_LIVE=off", "PICKMAN_WATCH_NET=off"}, "bash", argv...)
}

// goTestLine is the plan's `go test:` line, or "".
func goTestLine(out string) string {
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, "go test:") {
			return strings.TrimSpace(l)
		}
	}
	return ""
}

func edit(t *testing.T, path, suffix string) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	write(t, path, string(b)+suffix)
}

// stage adds every change, so the change is visible whichever way the gate lists changed files.
func stage(t *testing.T, main string) {
	t.Helper()
	must(t, main, nil, gitBin(), "add", "-A")
}

func restore(t *testing.T, main string) {
	t.Helper()
	must(t, main, nil, gitBin(), "reset", "-q", "--hard", "HEAD")
	must(t, main, nil, gitBin(), "clean", "-q", "-fd", "--", "z-nile")
}

func TestF0615AC2_TheGateNarrowsGoTests(t *testing.T) {
	if _, err := os.Stat(filepath.Join(goDir(t), "cmd", "goaffected")); err != nil {
		t.Fatalf("z-nile/go/cmd/goaffected does not exist yet: %v", err)
	}
	main := gateRepo(t)
	want := func(name string, r result, line string) {
		t.Helper()
		if got := goTestLine(r.all()); got != line {
			t.Errorf("%s: the plan's go test line is %q, want %q\n%s", name, got, line, r.all())
		}
	}

	// 1. only the leaf changed: the plan names it and the always-run package, and the gate passes without running dep
	edit(t, filepath.Join(main, fix, "leaf", "leaf.go"), "\n// edited\n")
	stage(t, main)
	want("a leaf edit", gate(t, main, "--affected", "--plan"),
		"go test: pickman_signal_jail -- go test ./internal/f0615fix/leaf ./internal/modtest in z-nile/go")
	if r := gate(t, main, "--static"); r.code != 0 {
		t.Errorf("a leaf edit: --static must pass, skipping the unaffected failing package, got exit %d:\n%s", r.code, r.all())
	}
	restore(t, main)

	// 2. the upstream package changed: its importer runs and fails the gate
	edit(t, filepath.Join(main, fix, "shared", "shared.go"), "\n// edited\n")
	stage(t, main)
	want("an upstream edit", gate(t, main, "--affected", "--plan"),
		"go test: pickman_signal_jail -- go test ./internal/f0615fix/dep ./internal/f0615fix/shared ./internal/modtest in z-nile/go")
	if r := gate(t, main, "--static"); r.code == 0 || !strings.Contains(r.all(), "intentional failure in dep") {
		t.Errorf("an upstream edit: --static must run and fail on the affected importer, got exit %d:\n%s", r.code, r.all())
	}
	restore(t, main)

	// 3. only a watched file outside z-nile/go changed: the Go tests run, narrowed to its row
	edit(t, filepath.Join(main, "z-nile", "lib", "fence.sh"), "\n# edited\n")
	stage(t, main)
	line := goTestLine(gate(t, main, "--affected", "--plan").all())
	if !strings.Contains(line+" ", " ./internal/proc ") || strings.Contains(line, "./...") {
		t.Errorf("a change to only z-nile/lib/fence.sh must run go test narrowed to its row (./internal/proc among them), got %q", line)
	}
	restore(t, main)

	// 4. a change nothing in z-nile/go depends on: no Go test stage
	write(t, filepath.Join(main, "z-nile", "f0615-notes.md"), "unrelated\n")
	stage(t, main)
	want("an unrelated change", gate(t, main, "--affected", "--plan"), "")
	restore(t, main)

	// 5. --full never narrows
	edit(t, filepath.Join(main, fix, "leaf", "leaf.go"), "\n// edited\n")
	stage(t, main)
	want("--full", gate(t, main, "--full", "--plan"), "go test: pickman_signal_jail -- go test ./... in z-nile/go")
	restore(t, main)

	// 6. a selector that fails (go list -deps exits 1) keeps the old rule: ./... for a change under z-nile/go, and says so
	write(t, filepath.Join(main, fix, "broken", "broken.go"), "this is not Go: go list cannot read its package clause\n")
	stage(t, main)
	r := gate(t, main, "--affected", "--plan")
	want("a failing selector", r, "go test: pickman_signal_jail -- go test ./... in z-nile/go")
	if n := strings.Count(r.stderr, "check.sh: goaffected failed ("); n != 1 ||
		!strings.Contains(r.stderr, "go list -deps") || !strings.Contains(r.stderr, "): testing ./... when z-nile/go changed") {
		t.Errorf("a failing selector: stderr must say once that goaffected failed, with its first error line (naming go list -deps), got:\n%s", r.stderr)
	}
	restore(t, main)

	// 7. no selector: the old rule, both ways
	znBin := filepath.Join(t.TempDir(), "zn")
	must(t, main, nil, "cp", filepath.Join(main, ".cache", "bin", "zn"), znBin)
	gateNoMod := func(args ...string) result {
		argv := append([]string{"z-nile/check.sh", "--project", "z-nile"}, args...)
		return run(t, main, []string{"ZN_PROOF_CACHE=off", "ZN_LIVE=off", "PICKMAN_WATCH_NET=off", "ZN_GO_BIN=" + znBin}, "bash", argv...)
	}
	if err := os.Remove(filepath.Join(main, "z-nile", "go", "go.mod")); err != nil {
		t.Fatal(err)
	}
	must(t, main, gitEnv, gitBin(), "commit", "-q", "-am", "f0615 fixture: no selector")
	must(t, main, gitEnv, gitBin(), "push", "-q", "origin", "main")
	edit(t, filepath.Join(main, fix, "leaf", "leaf.go"), "\n// edited\n")
	stage(t, main)
	r = gateNoMod("--affected", "--plan")
	want("no selector, a change under z-nile/go", r, "go test: pickman_signal_jail -- go test ./... in z-nile/go")
	if strings.Contains(r.all(), "goaffected failed") {
		t.Errorf("an absent selector is not a failure and prints nothing about it, got:\n%s", r.all())
	}
	restore(t, main)
	write(t, filepath.Join(main, "z-nile", "f0615-notes.md"), "unrelated\n")
	stage(t, main)
	want("no selector, a change elsewhere in z-nile", gateNoMod("--affected", "--plan"), "")
}
