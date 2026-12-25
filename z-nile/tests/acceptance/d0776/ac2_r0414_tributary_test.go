// d0776 AC2: .trackers/z-nile/rafts/done/R0414/R0414.md and .trackers/z-nile/issues/done/d0587/d0587.md
// carry tributary: gate and ./zn audit reports no tributaries error for R0414.
package d0776acc

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestD0776AC2_R0414Tributary(t *testing.T) {
	bin := strings.TrimSpace(os.Getenv("D0776_ZN_BIN"))
	if bin == "" {
		t.Fatal("D0776_ZN_BIN must point to the built zn binary (or a stub binary during prep sanity checks)")
	}
	repoRoot := strings.TrimSpace(os.Getenv("D0776_REPO_ROOT"))
	if repoRoot == "" {
		t.Fatal("D0776_REPO_ROOT must point to the checkout root")
	}

	for _, rel := range []string{
		".trackers/z-nile/rafts/done/R0414/R0414.md",
		".trackers/z-nile/issues/done/d0587/d0587.md",
	} {
		raw, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		parts := strings.SplitN(string(raw), "\n---\n", 2)
		if len(parts) < 2 {
			t.Fatalf("%s: missing YAML frontmatter delimiter", rel)
		}
		fm := "\n" + parts[0] + "\n"
		if !strings.Contains(fm, "\ntributary: gate\n") {
			t.Fatalf("%s: expected frontmatter tributary: gate, got:\n%s", rel, parts[0])
		}
	}

	cmd := exec.Command(bin, "audit")
	cmd.Dir = repoRoot
	cmd.Env = []string{
		"PATH=" + d776CleanPath(),
		"HOME=" + t.TempDir(),
		"TMPDIR=" + t.TempDir(),
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_OPTIONAL_LOCKS=0",
		"ZN_LIVE=off",
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	_ = cmd.Run() // unrelated pre-existing audit errors (e.g. R0371) are outside d0776 scope
	for _, line := range strings.Split(stdout.String()+"\n"+stderr.String(), "\n") {
		if strings.Contains(line, "tributaries") && strings.Contains(line, "R0414") {
			t.Fatalf("zn audit still reports a tributaries error for R0414: %s", line)
		}
	}
}
