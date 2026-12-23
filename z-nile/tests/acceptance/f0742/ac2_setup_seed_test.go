// f0742 AC2: enduring setup seed invariants — moves Sonnet off claude-sonnet-5-5 to a
// newer claude-sonnet-* id and gates Opus 5.5 pin check on PostureRecord.Opus56Allowed().
// SEQUESTERED: check.sh overlays this into internal/setup.
package setup

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/modelstep"
	"znile/internal/tomlx"
)

func f0742SetupRepoRoot(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("git rev-parse --show-toplevel: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func TestF0742AC2_SetupSeed(t *testing.T) {
	t.Parallel()
	root := f0742SetupRepoRoot(t)

	postureRaw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(modelstep.PostureFile)))
	if err != nil {
		t.Fatalf("read %s: %v", modelstep.PostureFile, err)
	}
	realRec, err := modelstep.ParsePostureRecord(string(postureRaw), modelstep.PostureFile)
	if err != nil {
		t.Fatalf("parse %s: %v", modelstep.PostureFile, err)
	}

	rendered := RenderPresetTOML("claude")
	if strings.Contains(rendered, "claude-sonnet-5-5") {
		t.Fatalf("RenderPresetTOML(claude) still contains claude-sonnet-5-5:\n%s", rendered)
	}
	parsed, err := tomlx.Parse(rendered)
	if err != nil {
		t.Fatalf("tomlx.Parse(RenderPresetTOML(claude)): %v", err)
	}
	clis, _ := parsed["clis"].(map[string]any)
	claude, _ := clis["claude"].(map[string]any)
	light, _ := claude["light"].(map[string]any)
	lightModel, _ := light["model"].(string)
	if !strings.HasPrefix(lightModel, "claude-sonnet-") || lightModel == "claude-sonnet-5-5" {
		t.Fatalf("RenderPresetTOML(claude) [clis.claude].light.model = %q, want non-5-5 claude-sonnet-*", lightModel)
	}
	if !realRec.Opus56Allowed() {
		heavy, _ := claude["heavy"].(map[string]any)
		if heavyModel, _ := heavy["model"].(string); heavyModel != "claude-opus-5-5" {
			t.Fatalf("RenderPresetTOML(claude) [clis.claude].heavy.model = %q, want claude-opus-5-5 while blocked", heavyModel)
		}
	}

	bindings := PresetBindings("claude")
	sonnetNew := 0
	for _, b := range bindings {
		if b.Model == "claude-sonnet-5-5" {
			t.Fatalf("PresetBindings(claude) still binds claude-sonnet-5-5: %+v", b)
		}
		if strings.HasPrefix(b.Model, "claude-sonnet-") {
			sonnetNew++
		}
	}
	if sonnetNew < 3 {
		t.Fatalf("PresetBindings(claude) has %d non-5-5 claude-sonnet-* bindings, want >= 3", sonnetNew)
	}

	foundSonnetNew := false
	for _, m := range claudeCatalog() {
		if m.Family == "claude-sonnet-5-5" {
			t.Fatalf("claudeCatalog() still contains claude-sonnet-5-5: %+v", m)
		}
		if strings.HasPrefix(m.Family, "claude-sonnet-") {
			foundSonnetNew = true
		}
	}
	if !foundSonnetNew {
		t.Fatal("claudeCatalog() missing non-5-5 claude-sonnet-* entry")
	}
}
