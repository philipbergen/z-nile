package c0807_test

// c0807 (sequestered): black-box acceptance checks verifying that swapAgyBlock in
// c0494/lineup-invariants.spec.luau, c0500/promoted-specs.spec.luau, and
// c0500/tooling-specs.spec.luau strips [catalog] sections and [clis.<cli>].offers
// lines before splicing a synthetic [clis.agy] block, while preserving guards and
// leaving f0661/narrowed.spec.luau unmodified.
// Standard library only; executes the real extracted Luau swapAgyBlock functions
// via `lune run` and validates output TOML with real guardutil.Parse/Config (and
// c0494's embedded Go driver) built via `go build -overlay`.

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

var targetSpecs = []struct {
	name string
	rel  string
}{
	{name: "c0494-lineup-invariants", rel: "z-nile/tests/acceptance/c0494/lineup-invariants.spec.luau"},
	{name: "c0500-promoted-specs", rel: "z-nile/tests/acceptance/c0500/promoted-specs.spec.luau"},
	{name: "c0500-tooling-specs", rel: "z-nile/tests/acceptance/c0500/tooling-specs.spec.luau"},
}

const (
	c0494SpecRel = "z-nile/tests/acceptance/c0494/lineup-invariants.spec.luau"
	f0661SpecRel = "z-nile/tests/acceptance/f0661/narrowed.spec.luau"
)

const swappedBlock = `[clis.agy]
xlight = { model = "gemini-4-hydrogen-low" }
light = { model = "gemini-4-hydrogen-medium" }
heavy = { model = "gemini-4-neon-low" }
ultra = { model = "gemini-4-carbon-low" }
[clis.agy.review]
light = { model = "gemini-4-neon-medium" }
heavy = { model = "gemini-4-carbon-high" }
`

const sameFamilyBlock = `[clis.agy]
xlight = { model = "gemini-4-hydrogen-medium" }
light = { model = "gemini-4-hydrogen-high" }
heavy = { model = "gemini-4-neon-high" }
ultra = { model = "gemini-4-carbon-high" }
[clis.agy.review]
light = { model = "gemini-4-hydrogen-low" }
heavy = { model = "gemini-4-carbon-medium" }
`

const missingUltraBlock = `[clis.agy]
xlight = { model = "gemini-4-hydrogen-medium" }
light = { model = "gemini-4-hydrogen-high" }
heavy = { model = "gemini-4-neon-high" }
[clis.agy.review]
light = { model = "gemini-4-neon-medium" }
heavy = { model = "gemini-4-carbon-medium" }
`

const minimalCatalogSection = `
[catalog]
xlight = ["gemini-helium-low", "claude-haiku-5-5-low", "grok-4.7"]
light = ["gemini-helium-medium", "claude-sonnet-5-6-medium", "grok-4.7-high", "gemini-helium", "gemini-4-neon-low"]
heavy = ["gemini-helium-high", "claude-opus-5-5-high", "gemini-4-neon", "gemini-4-neon-medium", "kimi-code-k3.1-pro"]
ultra = ["gemini-helium-xhigh", "claude-fable-5-2-high", "gemini-4-carbon", "gemini-4-neon-high"]
`

const configCheckerGo = `package main

import (
	"fmt"
	"os"

	g "znile/internal/cmd/guardutil"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: checker <models.toml>")
		os.Exit(2)
	}
	raw, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Fprintf(os.Stderr, "read: %v\n", err)
		os.Exit(1)
	}
	layer, err := g.Parse(string(raw), ".models.toml")
	if err != nil {
		fmt.Fprintf(os.Stderr, "parse: %v\n", err)
		os.Exit(1)
	}
	if _, err := g.Config([]g.ModelsLayer{layer}); err != nil {
		fmt.Fprintf(os.Stderr, "config: %v\n", err)
		os.Exit(1)
	}
}
`

func findRepoRoot(t *testing.T) string {
	t.Helper()
	if env := os.Getenv("ZN_ROOT"); env != "" {
		if _, err := os.Stat(filepath.Join(env, c0494SpecRel)); err == nil {
			return env
		}
	}
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, c0494SpecRel)); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("could not find repo root containing %s from cwd", c0494SpecRel)
		}
		dir = parent
	}
}

func extractSwapAgyBlock(t *testing.T, specPath string) string {
	t.Helper()
	raw, err := os.ReadFile(specPath)
	if err != nil {
		t.Fatalf("read %s: %v", specPath, err)
	}
	text := string(raw)
	const startMarker = "local function swapAgyBlock("
	idx := strings.Index(text, "\n"+startMarker)
	if idx < 0 {
		t.Fatalf("%s: missing %s", specPath, startMarker)
	}
	body := text[idx+1:]
	endIdx := strings.Index(body, "\nend\n")
	if endIdx < 0 {
		t.Fatalf("%s: missing closing end for swapAgyBlock", specPath)
	}
	return body[:endIdx+len("\nend\n")]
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

func buildOverlaidBinary(t *testing.T, root, srcText, outName string) string {
	t.Helper()
	goDir := filepath.Join(root, "z-nile", "go")
	if realGoDir, err := filepath.EvalSymlinks(goDir); err == nil {
		goDir = realGoDir
	}
	tmp := t.TempDir()
	srcPath := filepath.Join(tmp, outName+".go")
	binPath := filepath.Join(tmp, outName)
	if err := os.WriteFile(srcPath, []byte(srcText), 0o600); err != nil {
		t.Fatalf("write %s: %v", srcPath, err)
	}
	overlay := struct {
		Replace map[string]string
	}{
		Replace: map[string]string{
			filepath.Join(goDir, "cmd", "c0494driver", "main.go"): srcPath,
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
	cmd := exec.Command("go", "build", "-overlay", overlayPath, "-o", binPath, "./cmd/c0494driver")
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
		t.Fatalf("go build %s: %v\n%s", outName, err, out)
	}
	return binPath
}

func runSwapAgyBlock(t *testing.T, fnSrc, rawToml, block string) (string, string, error) {
	t.Helper()
	tmp := t.TempDir()
	rawPath := filepath.Join(tmp, "raw.toml")
	blockPath := filepath.Join(tmp, "block.toml")
	outPath := filepath.Join(tmp, "out.toml")
	scriptPath := filepath.Join(tmp, "run.luau")
	if err := os.WriteFile(rawPath, []byte(rawToml), 0o600); err != nil {
		t.Fatalf("write raw.toml: %v", err)
	}
	if err := os.WriteFile(blockPath, []byte(block), 0o600); err != nil {
		t.Fatalf("write block.toml: %v", err)
	}
	script := `--!strict
local fs = require("@lune/fs")
local process = require("@lune/process")
` + fnSrc + `
local idx = if process.args[1] == "--" then 2 else 1
local out = swapAgyBlock(fs.readFile(process.args[idx]), fs.readFile(process.args[idx + 1]))
fs.writeFile(process.args[idx + 2], out)
`
	if err := os.WriteFile(scriptPath, []byte(script), 0o600); err != nil {
		t.Fatalf("write run.luau: %v", err)
	}
	cmd := exec.Command("lune", "run", scriptPath, rawPath, blockPath, outPath)
	cmd.Dir = tmp
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err != nil {
		return "", stderr.String(), err
	}
	out, readErr := os.ReadFile(outPath)
	if readErr != nil {
		t.Fatalf("read out.toml: %v", readErr)
	}
	return string(out), stderr.String(), nil
}

func checkConfig(t *testing.T, checkerBin, tomlText string) (string, error) {
	t.Helper()
	tmp := t.TempDir()
	p := filepath.Join(tmp, ".models.toml")
	if err := os.WriteFile(p, []byte(tomlText), 0o600); err != nil {
		t.Fatalf("write .models.toml: %v", err)
	}
	cmd := exec.Command(checkerBin, p)
	cmd.Dir = tmp
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func runC0494Check(t *testing.T, driverBin, check, tomlText string) (string, error) {
	t.Helper()
	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, ".models.toml"), []byte(tomlText), 0o600); err != nil {
		t.Fatalf("write .models.toml: %v", err)
	}
	cmd := exec.Command(driverBin, check, repo)
	cmd.Dir = repo
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func withMinimalCatalogAndOffers(t *testing.T, realModels string) string {
	t.Helper()
	s := realModels
	replacements := [][2]string{
		{"\n[clis.claude]\n", "\n[clis.claude]\noffers = [\"claude-\"]\n"},
		{"\n[clis.grok]\n", "\n[clis.grok]\noffers = [\"grok-4.7\"]\n"},
		{"\n[clis.agent]\n", "\n[clis.agent]\noffers = [\"grok-4.7\", \"gemini-\"]\n"},
		{"\n[clis.kimi]\n", "\n[clis.kimi]\noffers = [\"kimi-code-\"]\n"},
		{"\n[clis.agy]\n", "\n[clis.agy]\noffers = [\"gemini-helium-\", \"gemini-4-neon-\"]\n"},
	}
	for _, r := range replacements {
		if !strings.Contains(s, r[0]) {
			t.Fatalf(".models.toml missing %q", r[0])
		}
		s = strings.Replace(s, r[0], r[1], 1)
	}
	return s + minimalCatalogSection
}

func TestC0807AC1_SwapAgyBlockHandlesCatalogAndOffers(t *testing.T) {
	t.Parallel()
	root := findRepoRoot(t)
	rawBytes, err := os.ReadFile(filepath.Join(root, ".models.toml"))
	if err != nil {
		t.Fatalf("read .models.toml: %v", err)
	}
	realModels := string(rawBytes)
	catalogModels := withMinimalCatalogAndOffers(t, realModels)
	checkerBin := buildOverlaidBinary(t, root, configCheckerGo, "c0807checker")
	driverBin := buildOverlaidBinary(t, root, extractDriverGo(t, filepath.Join(root, c0494SpecRel)), "c0807c0494")

	// Sanity check: the fixture itself is valid before swapAgyBlock runs.
	if out, err := checkConfig(t, checkerBin, catalogModels); err != nil {
		t.Fatalf("minimal catalog+offers fixture failed guardutil.Config before swap: %v\n%s", err, out)
	}

	for _, spec := range targetSpecs {
		t.Run(spec.name, func(t *testing.T) {
			t.Parallel()
			fnSrc := extractSwapAgyBlock(t, filepath.Join(root, spec.rel))

			// 1. Minimal [catalog] + per-CLI offers fixture.
			swappedCat, stderr, err := runSwapAgyBlock(t, fnSrc, catalogModels, swappedBlock)
			if err != nil {
				t.Fatalf("%s swapAgyBlock failed on catalog+offers fixture: %v\n%s", spec.name, err, stderr)
			}
			if spec.rel == c0494SpecRel {
				swappedCat = strings.Replace(swappedCat, `model = "grok-4.7"`, `model = "grok-4.6"`, 1)
			}
			if out, err := checkConfig(t, checkerBin, swappedCat); err != nil {
				t.Fatalf("%s swapped catalog+offers output failed guardutil.Config: %v\n%s", spec.name, err, out)
			}
			if spec.rel == c0494SpecRel {
				for _, chk := range []string{"agy-lineup", "lineup", "modelguard", "agy-config"} {
					if out, err := runC0494Check(t, driverBin, chk, swappedCat); err != nil {
						t.Fatalf("c0494 %s failed on swapped catalog+offers output: %v\n%s", chk, err, out)
					}
				}
			}

			// 2. Real .models.toml (no [catalog] or offers).
			swappedReal, stderr, err := runSwapAgyBlock(t, fnSrc, realModels, swappedBlock)
			if err != nil {
				t.Fatalf("%s swapAgyBlock failed on real .models.toml: %v\n%s", spec.name, err, stderr)
			}
			if out, err := checkConfig(t, checkerBin, swappedReal); err != nil {
				t.Fatalf("%s swapped real .models.toml failed guardutil.Config: %v\n%s", spec.name, err, out)
			}

			// 3. [catalog] at line 1 (multi-line) immediately followed by [clis.agy] with multi-line offers containing quoted [1m] and a comment bracket.
			multilineFixture := "[catalog] # seed\n" +
				"xlight = [\n  \"gemini-helium-low\",\n]\n" +
				"light = [\"gemini-helium-medium\"]\n" +
				"heavy = [\"gemini-helium-high\", \"gemini-4-neon-medium\"]\n" +
				"ultra = [\"gemini-helium-xhigh\", \"gemini-4-neon-high\"]\n" +
				"[clis.agy]\n" +
				"offers = [\n  \"gemini-helium-low[1m]\", # ignore [ inside comment\n  \"gemini-4-neon-\",\n]\n" +
				"xlight = { model = \"gemini-helium-low\" }\n" +
				"light = { model = \"gemini-helium-medium\" }\n" +
				"heavy = { model = \"gemini-helium-high\" }\n" +
				"ultra = { model = \"gemini-helium-xhigh\" }\n" +
				"[clis.agy.review]\n" +
				"light = { model = \"gemini-4-neon-low\" }\n" +
				"heavy = { model = \"gemini-4-neon-medium\" }\n" +
				"ultra = { model = \"gemini-4-neon-high\" }\n" +
				"[activities." + strings.SplitN(realModels, "\n[activities.", 2)[1]
			swappedMulti, stderr, err := runSwapAgyBlock(t, fnSrc, multilineFixture, swappedBlock)
			if err != nil {
				t.Fatalf("%s swapAgyBlock failed on multiline catalog+offers at line 1: %v\n%s", spec.name, err, stderr)
			}
			if strings.Contains(swappedMulti, "[catalog]") || strings.Contains(swappedMulti, "gemini-helium-low[1m]") {
				t.Fatalf("%s swapAgyBlock left catalog or multiline offers text behind:\n%s", spec.name, swappedMulti)
			}
			if out, err := checkConfig(t, checkerBin, swappedMulti); err != nil {
				t.Fatalf("%s swapped multiline output failed guardutil.Config: %v\n%s", spec.name, err, out)
			}

			// 4. Negative fixtures fail for their real invariant reasons, not catalog/offers errors.
			sameFam, stderr, err := runSwapAgyBlock(t, fnSrc, catalogModels, sameFamilyBlock)
			if err != nil {
				t.Fatalf("%s swapAgyBlock failed on sameFamily: %v\n%s", spec.name, err, stderr)
			}
			if out, err := runC0494Check(t, driverBin, "agy-lineup", sameFam); err == nil {
				t.Fatalf("%s sameFamily unexpectedly passed agy-lineup", spec.name)
			} else if strings.Contains(out, "not placed") || strings.Contains(out, "offers") || !strings.Contains(out, "share a family") {
				t.Fatalf("%s sameFamily failed for wrong reason:\n%s", spec.name, out)
			}

			missUltra, stderr, err := runSwapAgyBlock(t, fnSrc, catalogModels, missingUltraBlock)
			if err != nil {
				t.Fatalf("%s swapAgyBlock failed on missingUltra: %v\n%s", spec.name, err, stderr)
			}
			if out, err := runC0494Check(t, driverBin, "agy-config", missUltra); err == nil {
				t.Fatalf("%s missingUltra unexpectedly passed agy-config", spec.name)
			} else if strings.Contains(out, "not placed") || strings.Contains(out, "offers") || !strings.Contains(out, "ultra") {
				t.Fatalf("%s missingUltra failed for wrong reason:\n%s", spec.name, out)
			}
		})
	}
}

func normalisePinText(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		l = strings.TrimSpace(l)
		fields := strings.Fields(l)
		lines[i] = strings.Join(fields, " ")
	}
	return strings.Join(lines, "\n")
}

func extractNewBlocks(t *testing.T, narrowedText, specPath string) []string {
	t.Helper()
	marker := `path = "` + specPath + `"`
	idx := strings.Index(narrowedText, marker)
	if idx < 0 {
		t.Fatalf("f0661/narrowed.spec.luau missing entry for %s", specPath)
	}
	rest := narrowedText[idx:]
	// Bound to the end of this table entry (`\t},\n`).
	endEntry := strings.Index(rest, "\n\t},")
	if endEntry > 0 {
		rest = rest[:endEntry]
	}
	var blocks []string
	for {
		pos := strings.Index(rest, "new = [=[")
		if pos < 0 {
			break
		}
		rest = rest[pos+len("new = [=["):]
		end := strings.Index(rest, "]=]")
		if end < 0 {
			t.Fatalf("%s: unterminated new = [=[ block", specPath)
		}
		blocks = append(blocks, rest[:end])
		rest = rest[end+len("]=]"):]
	}
	if len(blocks) == 0 {
		t.Fatalf("no new = [=[ blocks extracted for %s", specPath)
	}
	return blocks
}

func TestC0807AC2_SwapAgyBlockPreservesGuardsAndNarrowedPins(t *testing.T) {
	t.Parallel()
	root := findRepoRoot(t)
	rawBytes, err := os.ReadFile(filepath.Join(root, ".models.toml"))
	if err != nil {
		t.Fatalf("read .models.toml: %v", err)
	}
	realModels := string(rawBytes)
	checkerBin := buildOverlaidBinary(t, root, configCheckerGo, "c0807checker2")

	// Reference plain splice for real .models.toml (no [catalog] or offers).
	a := strings.Index(realModels, "\n[clis.agy]\n")
	b := strings.Index(realModels[a+1:], "\n[activities.")
	if a < 0 || b < 0 {
		t.Fatalf("real .models.toml missing expected [clis.agy]/[activities.*] markers")
	}
	wantPlain := realModels[:a+1] + swappedBlock + realModels[a+1+b:]

	for _, spec := range targetSpecs {
		t.Run(spec.name, func(t *testing.T) {
			t.Parallel()
			fnSrc := extractSwapAgyBlock(t, filepath.Join(root, spec.rel))

			// 1. Plain real .models.toml output is byte-for-byte identical to the original splice.
			gotPlain, stderr, err := runSwapAgyBlock(t, fnSrc, realModels, swappedBlock)
			if err != nil {
				t.Fatalf("%s swapAgyBlock failed on real .models.toml: %v\n%s", spec.name, err, stderr)
			}
			if gotPlain != wantPlain {
				t.Fatalf("%s swapAgyBlock altered real .models.toml outside [clis.agy]", spec.name)
			}

			// 2. Missing [clis.agy] or [activities.*] still fails cleanly.
			if _, stderr, err := runSwapAgyBlock(t, fnSrc, "[dispatch]\nstall_seconds = 1\n", swappedBlock); err == nil {
				t.Fatalf("%s swapAgyBlock succeeded without [clis.agy]", spec.name)
			} else if !strings.Contains(stderr, "missing [clis.agy]") {
				t.Fatalf("%s unexpected error without [clis.agy]: %s", spec.name, stderr)
			}
			if _, stderr, err := runSwapAgyBlock(t, fnSrc, "\n[clis.agy]\nlight = { model = \"gemini-helium-low\" }\n", swappedBlock); err == nil {
				t.Fatalf("%s swapAgyBlock succeeded without [activities.*]", spec.name)
			} else if !strings.Contains(stderr, "missing [activities.*]") {
				t.Fatalf("%s unexpected error without [activities.*]: %s", spec.name, stderr)
			}

			// 3. A stray offers line inside [clis.claude.review] (not [clis.<cli>]) is NOT stripped, so guardutil still fails closed.
			badReview := strings.Replace(realModels, "\n[clis.grok]\n", "\n[clis.claude.review]\noffers = [\"claude-\"]\n\n[clis.grok]\n", 1)
			gotBad, stderr, err := runSwapAgyBlock(t, fnSrc, badReview, swappedBlock)
			if err != nil {
				t.Fatalf("%s swapAgyBlock errored on stray review offers: %v\n%s", spec.name, err, stderr)
			}
			if out, err := checkConfig(t, checkerBin, gotBad); err == nil {
				t.Fatalf("%s stripped invalid offers inside [clis.claude.review]; expected guardutil failure", spec.name)
			} else if !strings.Contains(out, "offers") {
				t.Fatalf("%s unexpected failure for invalid review offers:\n%s", spec.name, out)
			}
		})
	}

	t.Run("f0661 narrowed substrings stay intact", func(t *testing.T) {
		t.Parallel()
		narrowedBytes, err := os.ReadFile(filepath.Join(root, f0661SpecRel))
		if err != nil {
			t.Fatalf("read %s: %v", f0661SpecRel, err)
		}
		narrowedText := string(narrowedBytes)
		for _, specRel := range []string{
			"z-nile/tests/acceptance/c0494/lineup-invariants.spec.luau",
			"z-nile/tests/acceptance/c0500/promoted-specs.spec.luau",
		} {
			specBytes, err := os.ReadFile(filepath.Join(root, specRel))
			if err != nil {
				t.Fatalf("read %s: %v", specRel, err)
			}
			normSpec := normalisePinText(string(specBytes))
			for i, blk := range extractNewBlocks(t, narrowedText, specRel) {
				if !strings.Contains(normSpec, normalisePinText(blk)) {
					t.Fatalf("%s: f0661 narrowing %d missing", specRel, i+1)
				}
			}
		}
	})
}
