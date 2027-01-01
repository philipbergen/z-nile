package proofcache

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"znile/internal/projects"
)

// GateInputOpts overrides what the gate key otherwise derives from the tree: whether the Go checks and the app page
// run (`proof-cache check-gate --go-checks/--app-page`); nil derives it.
type GateInputOpts struct {
	GoChecks      *bool
	AppPageWanted *bool
}

// ComputeGateInputWhy builds GateKeyInput for HEAD as ComputeGateInput does, with opts' overrides, and names why it
// could not (the Luau computeGateInput's reasons, which check-gate prints); why is "" when it could.
func ComputeGateInputWhy(ctx context.Context, root string, environ []string, picked []string, baseRef, defsPath string, opts GateInputOpts) (GateKeyInput, string) {
	if _, _, code, err := gitRun(ctx, root, environ, "rev-parse", "--verify", "-q", "HEAD"); err != nil || code != 0 {
		return GateKeyInput{}, "no HEAD commit"
	}
	files := changedFilesSince(ctx, root, environ, baseRef)
	return computeGateInputAtRevWhy(ctx, root, environ, "HEAD", files, picked, baseRef, defsPath, opts)
}

// computeGateInputAtRevWhy is the one builder of the gate key's input: ComputeGateInputAtRev and ComputeGateInputWhy
// both run it.
func computeGateInputAtRevWhy(ctx context.Context, root string, environ []string, rev string, changedFiles, picked []string, baseRef, defsPath string, opts GateInputOpts) (GateKeyInput, string) {
	reg, err := projects.Load(root)
	if err != nil {
		return GateKeyInput{}, "could not load projects.toml"
	}
	pickedUniq := sortedUnique(picked)
	if len(pickedUniq) == 0 {
		return GateKeyInput{}, "no picked projects"
	}
	selectedSpecs, ok := selectSpecsFor(ctx, root, environ, reg, changedFiles, reg.Projects, false, true)
	if !ok {
		return GateKeyInput{}, "could not select affected specs"
	}
	blastProjs := append([]string(nil), pickedUniq...)
	for _, tag := range selectedSpecs {
		if idx := strings.IndexByte(tag, ':'); idx > 0 {
			blastProjs = append(blastProjs, tag[:idx])
		}
	}
	blastDigest, trackerRoots, ok := computeBlastDigest(ctx, root, environ, rev, reg, blastProjs, changedFiles)
	if !ok {
		return GateKeyInput{}, "could not compute blast-radius digest"
	}
	trackerLuauSHA, ok := computeTrackerLuauSHA(ctx, root, environ, rev, trackerRoots)
	if !ok {
		return GateKeyInput{}, "could not compute tracker .luau digest"
	}
	luauScopeSHA, ok := computeLuauScopeSHA(ctx, root, environ, rev, changedFiles, pickedUniq, reg, baseRef)
	if !ok {
		return GateKeyInput{}, "could not compute luau scope digest"
	}
	baseEngineSHA, ok := computeBaseEngineSHA(ctx, root, environ, rev, pickedUniq, baseRef)
	if !ok {
		return GateKeyInput{}, "could not compute base engine digest"
	}
	zGo := false
	for _, p := range pickedUniq {
		if p == "z-nile" {
			st, err := os.Stat(filepath.Join(root, "z-nile", "go"))
			zGo = err == nil && st.IsDir()
			break
		}
	}
	goChecks, goInputs := goSelection(zGo, changedFiles, opts.GoChecks)
	appWanted := false
	if opts.AppPageWanted != nil {
		appWanted = *opts.AppPageWanted
	} else {
		appWanted = appPageWantedAt(root, pickedUniq, changedFiles)
	}
	appVisualWanted := appVisualWantedAt(root, pickedUniq, changedFiles)
	needRoblox := hasRobloxSrc(root, reg, pickedUniq)
	tp, ok := readToolPins(ctx, root, environ, rev, needRoblox, goChecks, appWanted || appVisualWanted, defsPath)
	if !ok {
		return GateKeyInput{}, "could not read tool version pins or globalTypes"
	}
	gs, ok := readGateState(ctx, root, environ)
	if !ok {
		return GateKeyInput{}, "could not read origin/main settings.toml"
	}
	return GateKeyInput{
		PickedProjects:  pickedUniq,
		BlastDigest:     blastDigest,
		TrackerLuauSHA:  trackerLuauSHA,
		LuauScopeSHA:    luauScopeSHA,
		BaseEngineSHA:   baseEngineSHA,
		ToolPins:        tp,
		GateState:       gs,
		SelectedSpecs:   selectedSpecs,
		GoChecks:        goChecks,
		AppPageWanted:   appWanted,
		AppVisualWanted: appVisualWanted,
		GoInputs:        goInputs,
	}, ""
}
