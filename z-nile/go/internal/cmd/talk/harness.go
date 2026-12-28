package talk

import (
	"fmt"
	"slices"
	"strings"

	"znile/internal/cmd/guardutil"
)

// SupportedCLIs lists the fixed AI CLIs supported by `zn talk`.
var SupportedCLIs = []string{"claude", "grok", "agent", "kimi", "agy"}

// HarnessSpec is the resolved CLI, model, effort, and terminal app for a `zn talk` session.
type HarnessSpec struct {
	CLI      string
	Model    string
	Effort   string
	Terminal string
}

var aliasPreference = []string{"heavy", "light", "ultra", "xlight"}

// ResolveHarness resolves the CLI, model, effort, and terminal app from cfg and an optional --cli flag.
func ResolveHarness(cfg guardutil.ModelsConfig, cliFlag string) (HarnessSpec, error) {
	terminal := cfg.Talk.Terminal
	if terminal == "" {
		terminal = "Terminal"
	}
	if terminal != "Terminal" && terminal != "iTerm" {
		return HarnessSpec{}, fmt.Errorf("unsupported [talk] terminal %q: allowed terminals are Terminal, iTerm", terminal)
	}

	cliName := cliFlag
	if cliName != "" {
		if !slices.Contains(SupportedCLIs, cliName) {
			return HarnessSpec{}, fmt.Errorf("unsupported --cli %q: supported CLIs are %s (configured in z-nile/go/internal/cmd/talk/harness.go)", cliName, strings.Join(SupportedCLIs, ", "))
		}
	} else if cfg.Talk.CLI != "" {
		cliName = cfg.Talk.CLI
	} else if len(cfg.Layers) > 0 {
		for _, layer := range cfg.Layers {
			if role, ok := layer.Roles["approve"]; ok {
				if c, ok := role["cli"].(string); ok && c != "" {
					cliName = c
				}
			}
		}
	}

	if cliName == "" {
		for _, cand := range SupportedCLIs {
			if _, ok := cfg.CLIs[cand]; ok {
				cliName = cand
				break
			}
		}
	}
	if cliName == "" {
		return HarnessSpec{}, fmt.Errorf("no supported CLI configured in .models.toml (supported: %s)", strings.Join(SupportedCLIs, ", "))
	}

	def, hasDef := cfg.CLIs[cliName]
	if !hasDef && !cfg.Legacy {
		return HarnessSpec{}, fmt.Errorf("CLI %q is not configured under [clis.%s] in .models.toml", cliName, cliName)
	}

	model, effort := pickModelAndEffort(cfg, def, cliName)
	if model == "" {
		return HarnessSpec{}, fmt.Errorf("no model configured for CLI %q in .models.toml", cliName)
	}
	return HarnessSpec{
		CLI:      cliName,
		Model:    model,
		Effort:   effort,
		Terminal: terminal,
	}, nil
}

func pickModelAndEffort(cfg guardutil.ModelsConfig, def guardutil.CliDef, cliName string) (model, effort string) {
	if act, ok := cfg.Activities["talk"]; ok {
		if m, e := resolveFromSetting(def, act.Settings, "normal"); m != "" {
			return m, e
		}
	}
	if cfg.Talk.Alias != "" {
		if s, ok := def.Aliases[cfg.Talk.Alias]; ok && s.Model != "" {
			return s.Model, s.Effort
		}
	}
	if act, ok := cfg.Activities["approve"]; ok {
		if m, e := resolveFromSetting(def, act.Settings, "all"); m != "" {
			return m, e
		}
	}
	for _, layer := range cfg.Layers {
		if role, ok := layer.Roles["approve"]; ok {
			rc, _ := role["cli"].(string)
			if rc == cliName {
				m, _ := role["model"].(string)
				e, _ := role["effort"].(string)
				if m != "" {
					return m, e
				}
			}
		}
	}
	for _, alias := range aliasPreference {
		if s, ok := def.Aliases[alias]; ok && s.Model != "" {
			return s.Model, s.Effort
		}
	}
	if len(def.Models) > 0 {
		return def.Models[0], ""
	}
	return "", ""
}

func resolveFromSetting(def guardutil.CliDef, settings map[string]guardutil.Setting, key string) (model, effort string) {
	s, ok := settings[key]
	if !ok {
		s, ok = settings["all"]
	}
	if !ok {
		return "", ""
	}
	if s.Model != "" {
		return s.Model, s.Effort
	}
	if s.Alias != "" {
		if entry, ok := def.Aliases[s.Alias]; ok && entry.Model != "" {
			return entry.Model, entry.Effort
		}
	}
	return "", ""
}

// BuildCLIArgv builds the fixed, shell-free argv slice for spec, never including bypass or force flags.
func BuildCLIArgv(spec HarnessSpec, repoRoot, prompt string) ([]string, error) {
	switch spec.CLI {
	case "claude":
		argv := []string{"claude", "--model", spec.Model, "--permission-mode", "plan"}
		if spec.Effort != "" {
			argv = append(argv, "--effort", spec.Effort)
		}
		return append(argv, prompt), nil
	case "grok":
		argv := []string{"grok", "-m", spec.Model}
		if spec.Effort != "" {
			argv = append(argv, "--reasoning-effort", spec.Effort)
		}
		return append(argv, "--cwd", repoRoot, prompt), nil
	case "agy":
		argv := []string{"agy", "--model", spec.Model}
		if spec.Effort != "" {
			argv = append(argv, "--effort", spec.Effort)
		}
		return append(argv, prompt), nil
	case "kimi":
		model := strings.TrimPrefix(spec.Model, "kimi-code-")
		return []string{"kimi", "-m", model, prompt}, nil
	case "agent":
		model := spec.Model
		if spec.Effort != "" {
			model = model + "[effort=" + spec.Effort + "]"
		}
		return []string{"agent", "--model", model, "--workspace", repoRoot, prompt}, nil
	default:
		return nil, fmt.Errorf("unsupported CLI %q: supported CLIs are %s (configured in z-nile/go/internal/cmd/talk/harness.go)", spec.CLI, strings.Join(SupportedCLIs, ", "))
	}
}
