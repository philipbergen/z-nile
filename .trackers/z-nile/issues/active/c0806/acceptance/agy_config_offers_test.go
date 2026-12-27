package c0806_test

// c0806 (sequestered): black-box acceptance checks for allowing an optional `offers` key in
// `[clis.agy]` inside `z-nile/tests/acceptance/c0494/lineup-invariants.spec.luau` (agy-config).
// Standard library only; builds the real embedded Go driver from lineup-invariants.spec.luau with
// `go build -overlay` against `z-nile/go/cmd/c0494driver` without writing into the repository.

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

const lineupSpecRel = "z-nile/tests/acceptance/c0494/lineup-invariants.spec.luau"

func findRepoRoot(t *testing.T) string {
	t.Helper()
	if env := os.Getenv("ZN_ROOT"); env != "" {
		if _, err := os.Stat(filepath.Join(env, lineupSpecRel)); err == nil {
			return env
		}
	}
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, lineupSpecRel)); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("could not find repo root containing %s from cwd", lineupSpecRel)
		}
		dir = parent
	}
}

func extractDriverGo(t *testing.T, specPath string) string {
	t.Helper()
	raw, err := os.ReadFile(specPath)
	if err != nil {
		t.Fatalf("read %s: %v", specPath, err)
	}
	const startMarker = "local DRIVER_GO = [==[\n"
	const endMarker = "\n]==]"
	text := string(raw)
	s := strings.Index(text, startMarker)
	if s < 0 {
		t.Fatalf("%s: missing DRIVER_GO start marker", specPath)
	}
	rest := text[s+len(startMarker):]
	e := strings.Index(rest, endMarker)
	if e < 0 {
		t.Fatalf("%s: missing DRIVER_GO end marker", specPath)
	}
	return rest[:e] + "\n"
}

func buildC0494Driver(t *testing.T, root string) string {
	t.Helper()
	tmp := t.TempDir()
	driverSrc := filepath.Join(tmp, "driver.go")
	driverBin := filepath.Join(tmp, "driver")
	goDir := filepath.Join(root, "z-nile", "go")
	if err := os.WriteFile(driverSrc, []byte(extractDriverGo(t, filepath.Join(root, lineupSpecRel))), 0o600); err != nil {
		t.Fatalf("write driver.go: %v", err)
	}
	overlay := struct {
		Replace map[string]string
	}{
		Replace: map[string]string{
			filepath.Join(goDir, "cmd", "c0494driver", "main.go"): driverSrc,
		},
	}
	overlayBytes, err := json.Marshal(overlay)
	if err != nil {
		t.Fatalf("marshal overlay: %v", err)
	}
	overlayPath := filepath.Join(tmp, "overlay.json")
	if err := os.WriteFile(overlayPath, overlayBytes, 0o600); err != nil {
		t.Fatalf("write overlay.json: %v", err)
	}
	gotmp := filepath.Join(tmp, "gotmp")
	if err := os.MkdirAll(gotmp, 0o700); err != nil {
		t.Fatalf("mkdir gotmp: %v", err)
	}
	cmd := exec.Command("go", "build", "-overlay", overlayPath, "-o", driverBin, "./cmd/c0494driver")
	cmd.Dir = goDir
	env := append(os.Environ(),
		"GOTMPDIR="+gotmp,
		"GOFLAGS=-buildvcs=false",
		"GOTELEMETRY=off",
		"CGO_ENABLED=0",
	)
	if os.Getenv("GOCACHE") == "" {
		gocache := filepath.Join(root, "z-nile", ".cache", "go-build")
		if err := os.MkdirAll(gocache, 0o755); err == nil {
			env = append(env, "GOCACHE="+gocache)
		}
	}
	cmd.Env = env
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build c0494 driver: %v\n%s", err, out)
	}
	return driverBin
}

var modelQuotedRe = regexp.MustCompile(`model\s*=\s*"([^"]+)"`)

func agySectionModels(t *testing.T, modelsTOML string) []string {
	t.Helper()
	a := strings.Index(modelsTOML, "\n[clis.agy]\n")
	if a < 0 {
		t.Fatalf(".models.toml missing [clis.agy]")
	}
	b := strings.Index(modelsTOML[a+1:], "\n[activities.")
	if b < 0 {
		t.Fatalf(".models.toml missing [activities.*] after [clis.agy]")
	}
	block := modelsTOML[a : a+1+b]
	seen := make(map[string]bool)
	for _, m := range modelQuotedRe.FindAllStringSubmatch(block, -1) {
		seen[m[1]] = true
	}
	if len(seen) == 0 {
		t.Fatalf("no models found in [clis.agy] block")
	}
	out := make([]string, 0, len(seen))
	for id := range seen {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

func formatOffersLine(models []string) string {
	quoted := make([]string, len(models))
	for i, m := range models {
		quoted[i] = `"` + m + `"`
	}
	return "offers = [" + strings.Join(quoted, ", ") + "]\n"
}

func insertIntoAgy(t *testing.T, modelsTOML, extra string) string {
	t.Helper()
	const header = "\n[clis.agy]\n"
	idx := strings.Index(modelsTOML, header)
	if idx < 0 {
		t.Fatalf(".models.toml missing [clis.agy]")
	}
	pos := idx + len(header)
	return modelsTOML[:pos] + extra + modelsTOML[pos:]
}

func removeAgyUltra(t *testing.T, modelsTOML string) string {
	t.Helper()
	const start = "\n[clis.agy]\n"
	a := strings.Index(modelsTOML, start)
	if a < 0 {
		t.Fatalf(".models.toml missing [clis.agy]")
	}
	rest := modelsTOML[a+len(start):]
	end := strings.Index(rest, "\n[")
	if end < 0 {
		t.Fatalf(".models.toml missing section after [clis.agy]")
	}
	block := rest[:end]
	lines := strings.Split(block, "\n")
	filtered := make([]string, 0, len(lines))
	removed := 0
	for _, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "ultra") && strings.Contains(line, "=") {
			removed++
			continue
		}
		filtered = append(filtered, line)
	}
	if removed != 1 {
		t.Fatalf("expected to remove 1 ultra line from [clis.agy], removed %d", removed)
	}
	return modelsTOML[:a+len(start)] + strings.Join(filtered, "\n") + rest[end:]
}

func runAgyConfig(t *testing.T, driver, modelsTOML string) (string, error) {
	t.Helper()
	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, ".models.toml"), []byte(modelsTOML), 0o600); err != nil {
		t.Fatalf("write .models.toml: %v", err)
	}
	cmd := exec.Command(driver, "agy-config", repo)
	cmd.Dir = repo
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestC0806AC1_AgyConfigAcceptsOptionalOffers(t *testing.T) {
	t.Parallel()
	root := findRepoRoot(t)
	driver := buildC0494Driver(t, root)
	raw, err := os.ReadFile(filepath.Join(root, ".models.toml"))
	if err != nil {
		t.Fatalf("read .models.toml: %v", err)
	}
	base := string(raw)
	offersLine := formatOffersLine(agySectionModels(t, base))

	t.Run("with valid offers", func(t *testing.T) {
		t.Parallel()
		withOffers := insertIntoAgy(t, base, offersLine)
		out, err := runAgyConfig(t, driver, withOffers)
		if err != nil {
			t.Fatalf("agy-config failed with optional offers key: %v\n%s", err, out)
		}
	})

	t.Run("without offers", func(t *testing.T) {
		t.Parallel()
		out, err := runAgyConfig(t, driver, base)
		if err != nil {
			t.Fatalf("agy-config failed without offers key: %v\n%s", err, out)
		}
	})
}

func TestC0806AC2_AgyConfigRejectsMissingRequiredOrUnknownKey(t *testing.T) {
	t.Parallel()
	root := findRepoRoot(t)
	driver := buildC0494Driver(t, root)
	raw, err := os.ReadFile(filepath.Join(root, ".models.toml"))
	if err != nil {
		t.Fatalf("read .models.toml: %v", err)
	}
	base := string(raw)
	offersLine := formatOffersLine(agySectionModels(t, base))

	t.Run("missing ultra with offers", func(t *testing.T) {
		t.Parallel()
		missingUltra := removeAgyUltra(t, insertIntoAgy(t, base, offersLine))
		out, err := runAgyConfig(t, driver, missingUltra)
		if err == nil {
			t.Fatalf("agy-config succeeded with missing ultra key in [clis.agy]; expected failure")
		}
		if !strings.Contains(out, "ultra") && !strings.Contains(out, "does not resolve") && !strings.Contains(out, "[clis.agy]") {
			t.Fatalf("unexpected failure output for missing ultra:\n%s", out)
		}
	})

	t.Run("unknown key with offers", func(t *testing.T) {
		t.Parallel()
		unknownKey := insertIntoAgy(t, base, offersLine+"extra_unknown = \"foo\"\n")
		out, err := runAgyConfig(t, driver, unknownKey)
		if err == nil {
			t.Fatalf("agy-config succeeded with unknown key in [clis.agy]; expected failure")
		}
		if !strings.Contains(out, "extra_unknown") {
			t.Fatalf("expected failure naming extra_unknown, got:\n%s", out)
		}
	})
}
