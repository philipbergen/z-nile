package guardutil_test

// f0421 (sequestered): black-box acceptance test verifying the checked-in root .models.toml
// carries a minimal [catalog] seed and per-CLI offers derived from the explicit lineup
// with zero routing changes. Standard library only.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	g "znile/internal/cmd/guardutil"
)

func findModelsRoot(t *testing.T) string {
	t.Helper()
	if env := os.Getenv("ZN_ROOT"); env != "" {
		if _, err := os.Stat(filepath.Join(env, ".models.toml")); err == nil {
			return env
		}
	}
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, ".models.toml")); err == nil {
			if _, err2 := os.Stat(filepath.Join(dir, "z-nile", "projects.toml")); err2 == nil {
				return dir
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("could not locate repository root .models.toml")
		}
		dir = parent
	}
}

func stripCatalogAndOffers(t *testing.T, raw string) string {
	t.Helper()
	lines := strings.Split(raw, "\n")
	var out []string
	inCatalog := false
	offersDepth := 0
	for _, line := range lines {
		trim := strings.TrimSpace(line)
		if offersDepth > 0 {
			offersDepth += strings.Count(line, "[") - strings.Count(line, "]")
			if offersDepth < 0 {
				offersDepth = 0
			}
			continue
		}
		if strings.HasPrefix(trim, "[") {
			inCatalog = trim == "[catalog]" || strings.HasPrefix(trim, "[catalog ") || strings.HasPrefix(trim, "[catalog.")
			if inCatalog {
				continue
			}
		} else if inCatalog {
			continue
		} else if strings.HasPrefix(trim, "offers") && strings.Contains(trim, "=") {
			d := strings.Count(line, "[") - strings.Count(line, "]")
			if d > 0 {
				offersDepth = d
			}
			continue
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

func TestF0421AC4_RootCatalogSeedPreservesRouting(t *testing.T) {
	t.Parallel()
	root := findModelsRoot(t)
	rawBytes, err := os.ReadFile(filepath.Join(root, ".models.toml"))
	if err != nil {
		t.Fatalf("read .models.toml: %v", err)
	}
	raw := string(rawBytes)

	layer, err := g.Parse(raw, ".models.toml")
	if err != nil {
		t.Fatalf("Parse root .models.toml: %v", err)
	}
	cfg, err := g.Config([]g.ModelsLayer{layer})
	if err != nil {
		t.Fatalf("Config root .models.toml: %v", err)
	}
	if cfg.Legacy {
		t.Fatalf("root .models.toml resolved as legacy")
	}
	if len(cfg.Catalog) != 4 {
		t.Fatalf("root [catalog] has %d levels, want 4", len(cfg.Catalog))
	}

	// Every CLI declares non-empty offers.
	for _, cliName := range g.CLIs {
		def, ok := cfg.CLIs[cliName]
		if !ok || len(def.Offers) == 0 {
			t.Fatalf("[clis.%s] missing non-empty offers", cliName)
		}
	}

	// Context window on claude-fable-5-2-high is preserved in [catalog].ultra.
	foundFableCtx := false
	for _, e := range cfg.Catalog["ultra"] {
		if e.Model == "claude-fable-5-2-high" && e.Context == 1000000 {
			foundFableCtx = true
		}
	}
	if !foundFableCtx {
		t.Fatalf("root [catalog].ultra missing claude-fable-5-2-high with context = 1000000")
	}

	// Every (cli, activity, level) resolution matches the same file with [catalog] and offers stripped.
	strippedRaw := stripCatalogAndOffers(t, raw)
	strippedLayer, err := g.Parse(strippedRaw, ".models.toml")
	if err != nil {
		t.Fatalf("Parse stripped .models.toml: %v", err)
	}
	if _, err := g.Config([]g.ModelsLayer{strippedLayer}); err != nil {
		t.Fatalf("Config stripped .models.toml: %v", err)
	}
	seededLayers := []g.ModelsLayer{layer}
	strippedLayers := []g.ModelsLayer{strippedLayer}
	for _, cliName := range g.CLIs {
		for _, act := range g.Activities {
			for _, lvl := range []string{"easy", "normal", "risky"} {
				s1, w1, e1 := g.ResolveActivityAt(seededLayers, cliName, act, lvl, "", "", 0)
				s2, w2, e2 := g.ResolveActivityAt(strippedLayers, cliName, act, lvl, "", "", 0)
				if e1 != nil || e2 != nil {
					t.Fatalf("%s %s/%s errs: seeded=%v stripped=%v", cliName, act, lvl, e1, e2)
				}
				if (s1 == nil) != (s2 == nil) {
					t.Fatalf("%s %s/%s nil mismatch: seeded=%+v (%q) stripped=%+v (%q)", cliName, act, lvl, s1, w1, s2, w2)
				}
				if s1 != nil && (s1.Model != s2.Model || s1.Effort != s2.Effort || s1.Context != s2.Context || s1.Rank != s2.Rank) {
					t.Fatalf("%s %s/%s changed: seeded=%+v stripped=%+v", cliName, act, lvl, s1, s2)
				}
			}
		}
	}
}
