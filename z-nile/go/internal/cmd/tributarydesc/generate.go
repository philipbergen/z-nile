package tributarydesc

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"znile/internal/boundcmd"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/modelstep"
	td "znile/internal/tributarydesc"
)

const (
	genTimeout   = 120 * time.Second
	genMaxTokens = 100000
)

type resolvedModel struct {
	layers   []guardutil.ModelsLayer
	cliName  string
	spec     *guardutil.Spec
	settings guardutil.Settings
}

func resolveModel(repoRoot string, environ []string, cliFlag string) (resolvedModel, error) {
	layers, err := guardutil.WalkLayersAt(repoRoot, func(rel string) (string, bool) {
		b, rerr := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(rel)))
		if rerr != nil {
			return "", false
		}
		return string(b), true
	}, func(rel string) bool {
		_, serr := os.Stat(filepath.Join(repoRoot, filepath.FromSlash(rel)))
		return serr == nil
	})
	if err != nil {
		return resolvedModel{}, fmt.Errorf("load .models.toml: %w", err)
	}
	cliName, prob, err := guardutil.CLIFor(layers, "idea", cliFlag, cli.EnvLookup(environ, "ZN_CLI"), "tributary-describe")
	if err != nil {
		return resolvedModel{}, err
	}
	if prob != "" || cliName == "" {
		if prob == "" {
			prob = "no CLI resolved for tributary-describe"
		}
		return resolvedModel{}, fmt.Errorf("%s", prob)
	}
	spec, specProb, err := guardutil.ResolveAlias(layers, cliName, "light")
	if err != nil || spec == nil || specProb != "" {
		spec, specProb, err = guardutil.ResolveAlias(layers, cliName, "xlight")
	}
	if (err != nil || spec == nil || specProb != "") && len(layers) > 0 {
		if fb := aliasFromLayers(layers, cliName, "light"); fb != nil {
			spec, specProb, err = fb, "", nil
		} else if fb := aliasFromLayers(layers, cliName, "xlight"); fb != nil {
			spec, specProb, err = fb, "", nil
		}
	}
	if err != nil {
		return resolvedModel{}, err
	}
	if spec == nil || specProb != "" {
		if specProb == "" {
			specProb = "no light or xlight alias configured for " + cliName
		}
		return resolvedModel{}, fmt.Errorf("%s", specProb)
	}
	return resolvedModel{
		layers:   layers,
		cliName:  cliName,
		spec:     spec,
		settings: guardutil.SettingsOf(layers),
	}, nil
}

func aliasFromLayers(layers []guardutil.ModelsLayer, cliName, alias string) *guardutil.Spec {
	var found *guardutil.Spec
	for _, l := range layers {
		def, ok := l.CLIs[cliName]
		if !ok {
			continue
		}
		rawAlias, ok := def[alias]
		if !ok {
			continue
		}
		st, ok := rawAlias.(guardutil.Setting)
		if !ok || strings.TrimSpace(st.Model) == "" {
			continue
		}
		rt, _ := def["runtime"].(string)
		if rt == "" {
			if rts := guardutil.Runtimes[cliName]; len(rts) > 0 {
				rt = rts[0]
			}
		}
		maxCalls, _ := def["max_calls"].(int)
		maxMinutes, _ := def["max_minutes"].(int)
		found = &guardutil.Spec{
			CLI:        cliName,
			Model:      st.Model,
			Effort:     st.Effort,
			Runtime:    rt,
			Alias:      alias,
			MaxCalls:   maxCalls,
			MaxMinutes: maxMinutes,
		}
	}
	return found
}

func childEnv(callerEnv []string) []string {
	drop := map[string]bool{
		"SSH_AUTH_SOCK":               true,
		"OLDPWD":                      true,
		"PWD":                         true,
		"ANTIGRAVITY_CONVERSATION_ID": true,
		"GH_TOKEN":                    true,
		"GITHUB_TOKEN":                true,
		"GH_ENTERPRISE_TOKEN":         true,
		"GITHUB_ENTERPRISE_TOKEN":     true,
		"GH_CONFIG_DIR":               true,
		"ZN_BOUNDED_DEADLINE":         true,
	}
	for _, m := range boundcmd.AgentMarkers {
		drop[m] = true
	}
	for _, m := range boundcmd.AgentOwn {
		drop[m] = true
	}
	out := make([]string, 0, len(callerEnv)+1)
	for _, kv := range callerEnv {
		k, _, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		if drop[k] || strings.HasPrefix(k, "ZN_") || strings.HasPrefix(k, "GIT_") {
			continue
		}
		out = append(out, kv)
	}
	return append(out, "ZN_LIVE=off")
}

func generateDescription(
	ctx context.Context,
	e guardutil.Env,
	cacheBase string,
	in td.TributaryInput,
	cliFlag string,
	driveFn func(context.Context, modelstep.DriveRequest) modelstep.Driven,
) (description, modelName string, err error) {
	rm, err := resolveModel(e.RepoRoot, e.Environ, cliFlag)
	if err != nil {
		return "", "", err
	}
	workParent := filepath.Join(cacheBase, "work")
	if err := checkNoSymlink(cacheBase); err != nil {
		return "", "", err
	}
	if err := checkNoSymlink(workParent); err != nil {
		return "", "", err
	}
	if err := os.MkdirAll(workParent, 0o755); err != nil {
		return "", "", err
	}
	workDir, err := os.MkdirTemp(workParent, "run-*")
	if err != nil {
		return "", "", err
	}
	defer func() { _ = os.RemoveAll(workDir) }()
	stateDir := filepath.Join(workDir, "state")
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		return "", "", err
	}

	stallSec, toolSec := rm.settings.StallSeconds, rm.settings.ToolSeconds
	if stallSec <= 0 {
		stallSec = 120
	}
	if toolSec <= 0 {
		toolSec = 120
	}
	if driveFn == nil {
		driveFn = modelstep.Drive
	}

	runCtx, cancel := context.WithTimeout(ctx, genTimeout)
	defer cancel()

	spec := modelstep.ModelSpec{
		CLI:        rm.spec.CLI,
		Runtime:    rm.spec.Runtime,
		Model:      rm.spec.Model,
		Effort:     rm.spec.Effort,
		MaxTokens:  genMaxTokens,
		MaxCalls:   rm.spec.MaxCalls,
		MaxMinutes: rm.spec.MaxMinutes,
	}
	driven := driveFn(runCtx, modelstep.DriveRequest{
		Spec:     spec,
		Settings: modelstep.Settings{StallSeconds: stallSec, ToolSeconds: toolSec},
		Prompt:   td.BuildPrompt(in),
		Cwd:      workDir,
		StateDir: stateDir,
		Path:     cli.EnvLookup(e.Environ, "PATH"),
		Env:      childEnv(e.Environ),
	})
	if driven.Outcome != "ok" {
		detail := strings.TrimSpace(driven.Detail)
		if detail == "" {
			detail = driven.Outcome
		}
		return "", "", fmt.Errorf("generation failed: %s", detail)
	}
	answer := strings.TrimSpace(modelstep.FinalAnswer(driven.Prose))
	if answer == "" {
		return "", "", fmt.Errorf("generation produced an empty description")
	}
	modelID := strings.TrimSpace(driven.Model)
	if modelID == "" {
		modelID = modelstep.SpecID(spec)
	}
	return answer + "\n", modelID, nil
}
