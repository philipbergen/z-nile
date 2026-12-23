package modelstep

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestRunSandboxProfile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	phys, err := filepath.EvalSymlinks(dir)
	if err != nil {
		phys = dir
	}
	blocked := filepath.Join(phys, "blocked.txt")
	allowed := filepath.Join(phys, "allowed.txt")

	// Empty profile leaves WriteJailed=false.
	resEmpty := Run(context.Background(), RunRequest{
		Argv:         []string{"/bin/sh", "-c", "echo ok > " + allowed},
		Cwd:          phys,
		Env:          []string{"PATH=/usr/bin:/bin"},
		Adapter:      Adapter{Runtime: "claude-cli"},
		Cap:          1000,
		StallSeconds: 5,
		ToolSeconds:  5,
		StateDir:     filepath.Join(phys, "state-empty"),
	})
	if resEmpty.WriteJailed {
		t.Errorf("empty SandboxProfile set WriteJailed=true")
	}

	if runtime.GOOS != "darwin" {
		// Non-macOS executes unwrapped with WriteJailed=false.
		res := Run(context.Background(), RunRequest{
			Argv:           []string{"/bin/sh", "-c", "true"},
			Cwd:            phys,
			Env:            []string{"PATH=/usr/bin:/bin"},
			Adapter:        Adapter{Runtime: "claude-cli"},
			Cap:            1000,
			StallSeconds:   5,
			ToolSeconds:    5,
			StateDir:       filepath.Join(phys, "state-nonmac"),
			SandboxProfile: "(version 1)(allow default)",
		})
		if res.WriteJailed {
			t.Errorf("non-darwin set WriteJailed=true")
		}
		return
	}

	// macOS: when sandbox-exec can apply a profile (not already nested inside an outer sandbox),
	// verify WriteJailed=true and blocked write; when nested, verify graceful fallback.
	if !canApplySandbox(context.Background(), "/usr/bin/sandbox-exec", "(version 1)(allow default)") {
		resNested := Run(context.Background(), RunRequest{
			Argv:           []string{"/bin/sh", "-c", "exit 0"},
			Cwd:            phys,
			Env:            []string{"PATH=/usr/bin:/bin"},
			Adapter:        Adapter{Runtime: "claude-cli"},
			Cap:            1000,
			StallSeconds:   5,
			ToolSeconds:    5,
			StateDir:       filepath.Join(phys, "state-nested"),
			SandboxProfile: `(version 1)(allow default)(deny file-write* (literal "` + blocked + `"))`,
		})
		if resNested.WriteJailed {
			t.Errorf("nested sandbox set WriteJailed=true")
		}
		if resNested.Outcome == "failed" {
			t.Errorf("nested sandbox aborted startup: %+v", resNested)
		}
		return
	}
	prof := `(version 1)(allow default)(deny file-write* (literal "` + blocked + `"))`
	resJailed := Run(context.Background(), RunRequest{
		Argv:           []string{"/bin/sh", "-c", "echo bad > " + blocked + " 2>/dev/null; exit 0"},
		Cwd:            phys,
		Env:            []string{"PATH=/usr/bin:/bin"},
		Adapter:        Adapter{Runtime: "claude-cli"},
		Cap:            1000,
		StallSeconds:   5,
		ToolSeconds:    5,
		StateDir:       filepath.Join(phys, "state-jailed"),
		SandboxProfile: prof,
	})
	if !resJailed.WriteJailed {
		t.Errorf("macOS valid profile left WriteJailed=false (outcome=%s detail=%s)", resJailed.Outcome, resJailed.Detail)
	}
	if _, err := os.Stat(blocked); !os.IsNotExist(err) {
		t.Errorf("sandboxed write succeeded: %v", err)
	}

	// Invalid SBPL probe fails gracefully and runs unwrapped with WriteJailed=false.
	resFallback := Run(context.Background(), RunRequest{
		Argv:           []string{"/bin/sh", "-c", "exit 0"},
		Cwd:            phys,
		Env:            []string{"PATH=/usr/bin:/bin"},
		Adapter:        Adapter{Runtime: "claude-cli"},
		Cap:            1000,
		StallSeconds:   5,
		ToolSeconds:    5,
		StateDir:       filepath.Join(phys, "state-fallback"),
		SandboxProfile: "(invalid sbpl syntax",
	})
	if resFallback.WriteJailed {
		t.Errorf("unapplicable SandboxProfile set WriteJailed=true")
	}
	if resFallback.Outcome == "failed" {
		t.Errorf("unapplicable SandboxProfile aborted startup: %+v", resFallback)
	}
}
