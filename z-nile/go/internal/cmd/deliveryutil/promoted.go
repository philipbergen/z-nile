package deliveryutil

import (
	"context"
	"path/filepath"
	"strings"

	"znile/internal/cmd/guardutil"
	"znile/internal/projects"
	"znile/internal/store"
)

// HomeOf returns the project home for item from reg ("." for the repository root).
func HomeOf(reg projects.Registry, item store.Item) string {
	return reg.HomeOf(item.Dir)
}

// InHome joins rel under home, returning rel directly when home is ".".
func InHome(home, rel string) string {
	if home == "." || home == "" {
		return rel
	}
	return home + "/" + rel
}

// PromotedDir returns the repo-relative tests/acceptance/<id> folder where item's acceptance specs promote.
func PromotedDir(reg projects.Registry, item store.Item) string {
	return reg.PromotedDir(item.Root, item.ID)
}

// PromotedItems returns item itself for an issue, or its member issues for a raft.
func PromotedItems(tracker *store.Tracker, item store.Item) ([]store.Item, error) {
	if item.Kind == store.KindIssue {
		return []store.Item{item}, nil
	}
	return tracker.Members(item.ID)
}

// PromotedChecks runs luau-lsp analyze, architecture.spec.luau, spec-isolation.spec.luau, and optional promoted specs for home.
func PromotedChecks(ctx context.Context, env guardutil.Env, home string, specs []string, runSpecs bool) (bool, int) {
	e := env.Normalized()
	specIsolation := "tests/" + "acceptance/c0049/spec-isolation.spec.luau"
	testsDir := InHome(home, "tests")
	prefix := ""
	if home != "." && home != "" {
		prefix = home + "/"
	}
	homeSpecs := make([]string, 0)
	if runSpecs {
		for _, p := range specs {
			if strings.HasPrefix(p, prefix) {
				homeSpecs = append(homeSpecs, p[len(prefix):])
			}
		}
	}
	testsAbs := filepath.Join(e.RepoRoot, filepath.FromSlash(testsDir))
	if !guardutil.IsDir(testsAbs) && len(specs) == 0 {
		return true, 0
	}
	ok := true
	exitCode := 0
	if guardutil.IsDir(testsAbs) {
		lspOK, lspCode := StreamCommand(ctx, e.RepoRoot, e.Environ, e.Stdout, e.Stderr, "luau-lsp",
			"analyze",
			"--base-luaurc=.luaurc",
			"--platform=standard",
			"--ignore=**/.tracker/**",
			"--ignore=**/.trackers/**",
			testsDir,
		)
		if !lspOK {
			ok = false
			if lspCode == ExitNotStarted {
				return false, ExitNotStarted
			}
			exitCode = lspCode
		}
	}
	runner := "tests/run"
	if (home == "." || home == "") && !guardutil.IsFile(filepath.Join(e.RepoRoot, "tests", "run.luau")) {
		runner = "z-nile/tests/run"
	}
	toRun := make([]string, 0)
	seen := make(map[string]bool)
	addRun := func(s string) {
		if !seen[s] {
			seen[s] = true
			toRun = append(toRun, s)
		}
	}
	archSpec := "tests/meta/architecture.spec.luau"
	if (home != "." && home != "") || guardutil.IsFile(filepath.Join(e.RepoRoot, filepath.FromSlash(InHome(home, archSpec)))) {
		addRun(archSpec)
	}
	if home == "z-nile" {
		addRun(specIsolation)
	}
	for _, s := range homeSpecs {
		addRun(s)
	}
	ran := true
	if len(toRun) > 0 {
		workDir := e.RepoRoot
		if home != "." && home != "" {
			workDir = filepath.Join(e.RepoRoot, filepath.FromSlash(home))
		}
		args := append([]string{"run", runner, "--"}, toRun...)
		var rCode int
		ran, rCode = StreamCommand(ctx, workDir, e.Environ, e.Stdout, e.Stderr, "lune", args...)
		if !ran {
			if rCode == ExitNotStarted {
				return false, ExitNotStarted
			}
			if exitCode == 0 {
				exitCode = rCode
			}
		}
	}
	iso := true
	if home != "z-nile" {
		znDir := filepath.Join(e.RepoRoot, "z-nile")
		var isoCode int
		iso, isoCode = StreamCommand(ctx, znDir, e.Environ, e.Stdout, e.Stderr, "lune", "run", "tests/run", "--", specIsolation)
		if !iso {
			if isoCode == ExitNotStarted {
				return false, ExitNotStarted
			}
			if exitCode == 0 {
				exitCode = isoCode
			}
		}
	}
	if ran && iso && ok {
		return true, 0
	}
	if exitCode == 0 {
		exitCode = 1
	}
	return false, exitCode
}

// PromotedChecksAll runs PromotedChecks once per unique project home among item's promoted items.
func PromotedChecksAll(ctx context.Context, env guardutil.Env, tracker *store.Tracker, item store.Item, specs []string, runSpecs bool) (bool, int, error) {
	e := env.Normalized()
	reg, err := projects.Load(e.RepoRoot)
	if err != nil {
		return false, 1, err
	}
	items, err := PromotedItems(tracker, item)
	if err != nil {
		return false, 1, err
	}
	seen := make(map[string]bool)
	ok := true
	exitCode := 0
	for _, m := range items {
		home := HomeOf(reg, m)
		if !seen[home] {
			seen[home] = true
			resOK, resCode := PromotedChecks(ctx, e, home, specs, runSpecs)
			if !resOK {
				ok = false
				if resCode == ExitNotStarted {
					return false, ExitNotStarted, nil
				}
				if exitCode == 0 {
					exitCode = resCode
				}
			}
		}
	}
	if len(seen) == 0 {
		resOK, resCode := PromotedChecks(ctx, e, HomeOf(reg, item), specs, runSpecs)
		if !resOK {
			return false, resCode, nil
		}
	}
	if ok {
		return true, 0, nil
	}
	if exitCode == 0 {
		exitCode = 1
	}
	return false, exitCode, nil
}
