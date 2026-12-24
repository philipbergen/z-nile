// Package doctor implements the native Go handler for `./zn doctor [--parity] [--models]`.
package doctor

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/skills"
	"znile/internal/gitx"
	"znile/internal/proc"
	"znile/internal/release"
)

// GoMinMinor is the minimum Go 1.x minor version required for the optional live layer.
const GoMinMinor = 24

// GitMinMajor and GitMinMinor are the oldest git the worktree-free tracker transitions run on (git merge-tree
// --write-tree, f0618).
const (
	GitMinMajor = 2
	GitMinMinor = 38
)

var gitVerRe = regexp.MustCompile(`^\s*git version (\d+)\.(\d+)`)

// ParseGitVersion reads the major and minor of a `git --version` line (`git version 2.50.1 (Apple Git-155)`,
// `git version 2.38.0.windows.1`); ok is false when the text is no such line.
func ParseGitVersion(version string) (int, int, bool) {
	m := gitVerRe.FindStringSubmatch(version)
	if m == nil {
		return 0, 0, false
	}
	major, err1 := strconv.Atoi(m[1])
	minor, err2 := strconv.Atoi(m[2])
	if err1 != nil || err2 != nil {
		return 0, 0, false
	}
	return major, minor, true
}

// gitCheck is doctor's prereq:git: git on PATH and, when its version was read, at least GitMinMajor.GitMinMinor.
func gitCheck(gitBin, version string) CheckResult {
	if gitBin == "" {
		return CheckResult{Name: "prereq:git", Status: "fail", Detail: "git not found on PATH"}
	}
	if version == "" {
		return CheckResult{Name: "prereq:git", Status: "ok", Detail: gitBin}
	}
	major, minor, ok := ParseGitVersion(version)
	if !ok {
		return CheckResult{Name: "prereq:git", Status: "ok", Detail: gitBin + " (version not read: " + strings.TrimSpace(version) + ")"}
	}
	if major < GitMinMajor || major == GitMinMajor && minor < GitMinMinor {
		text := strings.TrimSpace(strings.SplitN(strings.TrimSpace(version), " (", 2)[0])
		return CheckResult{Name: "prereq:git", Status: "fail", Detail: fmt.Sprintf("%s is older than %d.%d, which worktree-free tracker transitions need (git merge-tree --merge-base): see SETUP.md", text, GitMinMajor, GitMinMinor)}
	}
	return CheckResult{Name: "prereq:git", Status: "ok", Detail: gitBin}
}

// shortSHA returns up to the first 12 characters of sha.
func shortSHA(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}

// znCheck is doctor's prereq:zn: zn on PATH and, when origin/main is available, matching its z-nile/ commit.
func znCheck(znBin, znVersion, originZnileCommit string) CheckResult {
	if znBin == "" {
		return CheckResult{Name: "prereq:zn", Status: "fail", Detail: "zn not found on PATH: run ./zn install (see SETUP.md)"}
	}
	if originZnileCommit == "" {
		return CheckResult{Name: "prereq:zn", Status: "ok", Detail: znBin + " (origin/main unavailable; freshness not checked)"}
	}
	have := release.ParseVersionCommit(znVersion)
	if have == "" {
		return CheckResult{Name: "prereq:zn", Status: "fail", Detail: fmt.Sprintf("%s has no z-nile commit stamp (origin/main is %s): run ./zn install (see SETUP.md)", znBin, shortSHA(originZnileCommit))}
	}
	if !release.CommitMatches(have, originZnileCommit) {
		return CheckResult{Name: "prereq:zn", Status: "fail", Detail: fmt.Sprintf("%s is out of date (%s < origin/main %s): run ./zn install (see SETUP.md)", znBin, shortSHA(have), shortSHA(originZnileCommit))}
	}
	return CheckResult{Name: "prereq:zn", Status: "ok", Detail: fmt.Sprintf("%s (%s)", znBin, shortSHA(have))}
}

// AllowedVerifierTools lists the read-only and command tools permitted in .agents/agents/verifier.md.
var AllowedVerifierTools = map[string]bool{
	"read_file":    true,
	"view_file":    true,
	"list_dir":     true,
	"find_by_name": true,
	"grep_search":  true,
	"run_command":  true,
}

// AllowedVerifierKeys lists the permitted YAML frontmatter keys in .agents/agents/verifier.md.
var AllowedVerifierKeys = map[string]bool{
	"name":                   true,
	"description":            true,
	"subagent":               true,
	"mainAgent":              true,
	"model":                  true,
	"commandExecutionPolicy": true,
	"tools":                  true,
}

// RequiredHookScripts lists the executable hook scripts verified by doctor parity checks.
var RequiredHookScripts = []string{
	"scripts/hooks/pre-bash.sh",
	"scripts/hooks/post-edit.sh",
	"scripts/hooks/session-end.sh",
}

// CheckResult holds the name, status ("ok", "warn", or "fail"), and detail of one doctor check.
type CheckResult struct {
	Name   string
	Status string
	Detail string
}

// Report aggregates doctor check results and failure/warning counts.
type Report struct {
	OK       bool
	Checks   []CheckResult
	Failures int
	Warnings int
}

// ParityInput holds the collected inputs for the three repository parity checks.
type ParityInput struct {
	ProjectsTomlErr      string
	SkillsProblems       []string
	SkillCount           int
	ClaudeSettings       string
	HasClaudeSettings    bool
	AgentsHooks          string
	HasAgentsHooks       bool
	HookScriptsPresent   map[string]bool
	HookLinkProblems     []string
	VerifierDoc          string
	HasVerifierDoc       bool
	VerifierLinkProblems []string
}

// Input holds all collected facts for the 9 default doctor checks.
type Input struct {
	ParityInput
	Bins              map[string]string
	GoVersion         string
	GitVersion        string
	ZnVersion         string
	OriginZnileCommit string
	RokitToml         string
	HasRokitToml      bool
	ModelsLayers      []guardutil.ModelsLayer
	ModelsErr         string
}

var (
	goVerRe     = regexp.MustCompile(`go(\d+)\.(\d+)`)
	verListRe   = regexp.MustCompile(`^[ \t]+-\s+(.*?)\s*$`)
	verKeyValRe = regexp.MustCompile(`^([A-Za-z0-9_-]+):\s*(.*?)\s*$`)
	claudeEnvRe = regexp.MustCompile(`^"\$CLAUDE_PROJECT_DIR"`)
)

// ParseGoMinor extracts major and minor version numbers from a Go version string like "go1.24.2".
func ParseGoMinor(version string) (int, int, bool) {
	m := goVerRe.FindStringSubmatch(version)
	if m == nil {
		return 0, 0, false
	}
	maj, err1 := strconv.Atoi(m[1])
	min, err2 := strconv.Atoi(m[2])
	if err1 != nil || err2 != nil {
		return 0, 0, false
	}
	return maj, min, true
}

func extractDocFront(text string) (string, bool) {
	norm := strings.ReplaceAll(text, "\r\n", "\n")
	if !strings.HasPrefix(norm, "---\n") {
		return "", false
	}
	rest := norm[len("---\n"):]
	search := rest
	offset := 0
	for {
		idx := strings.Index(search, "\n---")
		if idx < 0 {
			return "", false
		}
		after := idx + len("\n---")
		if after == len(search) || search[after] == '\n' {
			return rest[:offset+idx], true
		}
		offset += idx + 1
		search = rest[offset:]
	}
}

// CheckVerifier validates .agents/agents/verifier.md YAML frontmatter fail-closed.
func CheckVerifier(text string, exists bool) []string {
	const path = ".agents/agents/verifier.md"
	if !exists {
		return []string{path + ": missing"}
	}
	front, ok := extractDocFront(text)
	if !ok {
		return []string{path + ": missing YAML frontmatter"}
	}
	problems := make([]string, 0)
	fields := make(map[string]string)
	seenKeys := make(map[string]bool)
	tools := make([]string, 0)
	inTools := false
	toolsInlineBad := false
	for _, line := range strings.Split(front, "\n") {
		stripped := strings.TrimSpace(line)
		if stripped == "" || strings.HasPrefix(stripped, "#") {
			continue
		}
		if len(line) > 0 && (line[0] == ' ' || line[0] == '\t') {
			if inTools {
				if m := verListRe.FindStringSubmatch(line); m != nil && m[1] != "" {
					tools = append(tools, m[1])
				} else {
					problems = append(problems, fmt.Sprintf("%s: invalid tools list entry: %s", path, stripped))
				}
			} else {
				problems = append(problems, fmt.Sprintf("%s: unexpected indented frontmatter line: %s", path, stripped))
			}
			continue
		}
		inTools = false
		m := verKeyValRe.FindStringSubmatch(line)
		if m == nil {
			problems = append(problems, fmt.Sprintf("%s: unreadable frontmatter line: %s", path, stripped))
			continue
		}
		k, v := m[1], m[2]
		if seenKeys[k] {
			problems = append(problems, fmt.Sprintf("%s: duplicate frontmatter key %s", path, k))
		}
		seenKeys[k] = true
		if !AllowedVerifierKeys[k] {
			problems = append(problems, fmt.Sprintf("%s: unexpected frontmatter key %s", path, k))
			continue
		}
		if k == "tools" {
			if v != "" {
				toolsInlineBad = true
				problems = append(problems, fmt.Sprintf(`%s: tools: must be a YAML block list (one "  - <tool>" entry per line)`, path))
			} else {
				inTools = true
			}
		} else {
			fields[k] = v
		}
	}
	if fields["name"] != "verifier" {
		problems = append(problems, path+": name must be verifier")
	}
	if fields["description"] == "" {
		problems = append(problems, path+": description is required")
	}
	if fields["subagent"] != "true" {
		problems = append(problems, path+": subagent must be true")
	}
	if fields["mainAgent"] != "false" {
		problems = append(problems, path+": mainAgent must be false")
	}
	if fields["commandExecutionPolicy"] != "sandbox" {
		problems = append(problems, path+": commandExecutionPolicy must be sandbox")
	}
	if !seenKeys["tools"] {
		problems = append(problems, path+": tools: is required (YAML block list)")
	} else if !toolsInlineBad {
		seenTools := make(map[string]bool)
		hasRun := false
		hasInspect := false
		for _, tool := range tools {
			if !AllowedVerifierTools[tool] {
				problems = append(problems, fmt.Sprintf("%s: forbidden or unknown tool %s", path, tool))
			} else {
				if seenTools[tool] {
					problems = append(problems, fmt.Sprintf("%s: duplicate tool %s", path, tool))
				}
				seenTools[tool] = true
				if tool == "run_command" {
					hasRun = true
				} else {
					hasInspect = true
				}
			}
		}
		if !hasRun {
			problems = append(problems, path+": tools must include run_command")
		}
		if !hasInspect {
			problems = append(problems, path+": tools must include at least one read-only inspection tool")
		}
	}
	return problems
}

func normClaudeCmd(cmd string) string {
	s := strings.TrimSpace(cmd)
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		s = s[1 : len(s)-1]
	}
	return claudeEnvRe.ReplaceAllLiteralString(s, "$CLAUDE_PROJECT_DIR")
}

func matcherTokens(matcher any) map[string]bool {
	out := make(map[string]bool)
	s, ok := matcher.(string)
	if !ok {
		return out
	}
	for _, part := range strings.Split(s, "|") {
		tok := strings.TrimSpace(part)
		if tok != "" {
			out[tok] = true
		}
	}
	return out
}

func hasAllTokens(tokens map[string]bool, required []string) bool {
	for _, req := range required {
		if !tokens[req] {
			return false
		}
	}
	return true
}

func claudeGroupHasCommand(groups any, requiredMatcher []string, expectedCmd string) bool {
	arr, ok := groups.([]any)
	if !ok {
		return false
	}
	for _, rawGroup := range arr {
		group, ok := rawGroup.(map[string]any)
		if !ok {
			continue
		}
		if requiredMatcher != nil && !hasAllTokens(matcherTokens(group["matcher"]), requiredMatcher) {
			continue
		}
		hooksArr, ok := group["hooks"].([]any)
		if !ok {
			continue
		}
		for _, rawH := range hooksArr {
			h, ok := rawH.(map[string]any)
			if !ok {
				continue
			}
			if cmd, ok := h["command"].(string); ok && normClaudeCmd(cmd) == expectedCmd {
				return true
			}
		}
	}
	return false
}

// CheckHooksParity validates .claude/settings.json, .agents/hooks.json, and hook script executability.
func CheckHooksParity(claudeSettings string, hasClaude bool, agentsHooks string, hasAgents bool, scriptsPresent map[string]bool) []string {
	problems := make([]string, 0)
	for _, script := range RequiredHookScripts {
		if !scriptsPresent[script] {
			problems = append(problems, script+": missing or not executable")
		}
	}
	if !hasClaude {
		problems = append(problems, ".claude/settings.json: missing")
	} else {
		var decoded any
		err := json.Unmarshal([]byte(claudeSettings), &decoded)
		obj, okObj := decoded.(map[string]any)
		var hooks map[string]any
		var okHooks bool
		if err == nil && okObj {
			hooks, okHooks = obj["hooks"].(map[string]any)
		}
		if err != nil || !okObj || !okHooks {
			problems = append(problems, ".claude/settings.json: invalid JSON or missing hooks")
		} else {
			if !claudeGroupHasCommand(hooks["PreToolUse"], []string{"Bash", "Monitor"}, "$CLAUDE_PROJECT_DIR/scripts/hooks/pre-bash.sh") {
				problems = append(problems, ".claude/settings.json: missing PreToolUse hook for Bash|Monitor -> $CLAUDE_PROJECT_DIR/scripts/hooks/pre-bash.sh")
			}
			if !claudeGroupHasCommand(hooks["PostToolUse"], []string{"Edit", "Write", "MultiEdit"}, "$CLAUDE_PROJECT_DIR/scripts/hooks/post-edit.sh") {
				problems = append(problems, ".claude/settings.json: missing PostToolUse hook for Edit|Write|MultiEdit -> $CLAUDE_PROJECT_DIR/scripts/hooks/post-edit.sh")
			}
			if !claudeGroupHasCommand(hooks["SessionEnd"], nil, "$CLAUDE_PROJECT_DIR/scripts/hooks/session-end.sh") {
				problems = append(problems, ".claude/settings.json: missing SessionEnd hook -> $CLAUDE_PROJECT_DIR/scripts/hooks/session-end.sh")
			}
		}
	}

	if !hasAgents {
		problems = append(problems, ".agents/hooks.json: missing")
	} else {
		var decoded any
		err := json.Unmarshal([]byte(agentsHooks), &decoded)
		obj, okObj := decoded.(map[string]any)
		if err != nil || !okObj {
			problems = append(problems, ".agents/hooks.json: invalid JSON")
		} else {
			foundPre, foundPost, foundPreInv, foundStop := false, false, false, false
			for _, name := range guardutil.SortedKeys(obj) {
				spec, ok := obj[name].(map[string]any)
				if !ok {
					continue
				}
				if enabled, hasEnabled := spec["enabled"].(bool); hasEnabled && !enabled {
					continue
				}
				if preArr, ok := spec["PreToolUse"].([]any); ok {
					for _, rg := range preArr {
						group, ok := rg.(map[string]any)
						if !ok || !hasAllTokens(matcherTokens(group["matcher"]), []string{"run_command"}) {
							continue
						}
						if hooksArr, ok := group["hooks"].([]any); ok {
							for _, rh := range hooksArr {
								if h, ok := rh.(map[string]any); ok {
									if cmd, ok := h["command"].(string); ok && strings.TrimSpace(cmd) == "../scripts/hooks/pre-bash.sh" {
										foundPre = true
									}
								}
							}
						}
					}
				}
				if postArr, ok := spec["PostToolUse"].([]any); ok {
					for _, rg := range postArr {
						group, ok := rg.(map[string]any)
						if !ok || !hasAllTokens(matcherTokens(group["matcher"]), []string{
							"write_to_file", "replace_file_content", "multi_replace_file_content", "edit_file", "write_file",
						}) {
							continue
						}
						if hooksArr, ok := group["hooks"].([]any); ok {
							for _, rh := range hooksArr {
								if h, ok := rh.(map[string]any); ok {
									if cmd, ok := h["command"].(string); ok && strings.TrimSpace(cmd) == "../scripts/hooks/post-edit.sh" {
										foundPost = true
									}
								}
							}
						}
					}
				}
				if preInvArr, ok := spec["PreInvocation"].([]any); ok {
					for _, rh := range preInvArr {
						if h, ok := rh.(map[string]any); ok {
							if h["matcher"] != nil || h["hooks"] != nil {
								problems = append(problems, fmt.Sprintf(".agents/hooks.json: %s.PreInvocation must be a flat handler array (no matcher/hooks wrapper)", name))
							} else if cmd, ok := h["command"].(string); ok && strings.TrimSpace(cmd) == "../scripts/hooks/post-edit.sh" {
								foundPreInv = true
							}
						}
					}
				}
				if stopArr, ok := spec["Stop"].([]any); ok {
					for _, rh := range stopArr {
						if h, ok := rh.(map[string]any); ok {
							if h["matcher"] != nil || h["hooks"] != nil {
								problems = append(problems, fmt.Sprintf(".agents/hooks.json: %s.Stop must be a flat handler array (no matcher/hooks wrapper)", name))
							} else if cmd, ok := h["command"].(string); ok && strings.TrimSpace(cmd) == "../scripts/hooks/session-end.sh" {
								foundStop = true
							}
						}
					}
				}
			}
			if !foundPre {
				problems = append(problems, ".agents/hooks.json: missing PreToolUse hook for run_command -> ../scripts/hooks/pre-bash.sh")
			}
			if !foundPost {
				problems = append(problems, ".agents/hooks.json: missing PostToolUse hook for edit/write tools -> ../scripts/hooks/post-edit.sh")
			}
			if !foundPreInv {
				problems = append(problems, ".agents/hooks.json: missing flat PreInvocation hook -> ../scripts/hooks/post-edit.sh")
			}
			if !foundStop {
				problems = append(problems, ".agents/hooks.json: missing flat Stop hook -> ../scripts/hooks/session-end.sh")
			}
		}
	}
	return problems
}

func makeReport(checks []CheckResult) Report {
	failures, warnings := 0, 0
	for _, c := range checks {
		switch c.Status {
		case "fail":
			failures++
		case "warn":
			warnings++
		}
	}
	return Report{
		OK:       failures == 0,
		Checks:   checks,
		Failures: failures,
		Warnings: warnings,
	}
}

func parityChecksOf(input ParityInput) []CheckResult {
	checks := make([]CheckResult, 0, 3)

	if input.ProjectsTomlErr != "" {
		checks = append(checks, CheckResult{Name: "parity:skills", Status: "fail", Detail: input.ProjectsTomlErr})
	} else if len(input.SkillsProblems) > 0 {
		checks = append(checks, CheckResult{Name: "parity:skills", Status: "fail", Detail: strings.Join(input.SkillsProblems, "; ")})
	} else {
		checks = append(checks, CheckResult{
			Name:   "parity:skills",
			Status: "ok",
			Detail: fmt.Sprintf("%d skills, .claude/skills/* and .agents/skills.json ok", input.SkillCount),
		})
	}

	if len(input.HookLinkProblems) > 0 {
		checks = append(checks, CheckResult{Name: "parity:hooks", Status: "fail", Detail: strings.Join(input.HookLinkProblems, "; ")})
	} else {
		hookProbs := CheckHooksParity(input.ClaudeSettings, input.HasClaudeSettings, input.AgentsHooks, input.HasAgentsHooks, input.HookScriptsPresent)
		if len(hookProbs) > 0 {
			checks = append(checks, CheckResult{Name: "parity:hooks", Status: "fail", Detail: strings.Join(hookProbs, "; ")})
		} else {
			checks = append(checks, CheckResult{
				Name:   "parity:hooks",
				Status: "ok",
				Detail: ".claude/settings.json, .agents/hooks.json, and hook scripts in parity",
			})
		}
	}

	if len(input.VerifierLinkProblems) > 0 {
		checks = append(checks, CheckResult{Name: "parity:verifier", Status: "fail", Detail: strings.Join(input.VerifierLinkProblems, "; ")})
	} else {
		verProbs := CheckVerifier(input.VerifierDoc, input.HasVerifierDoc)
		if len(verProbs) > 0 {
			checks = append(checks, CheckResult{Name: "parity:verifier", Status: "fail", Detail: strings.Join(verProbs, "; ")})
		} else {
			checks = append(checks, CheckResult{
				Name:   "parity:verifier",
				Status: "ok",
				Detail: ".agents/agents/verifier.md read-only and sandboxed",
			})
		}
	}

	return checks
}

// EvaluateParity evaluates only the three repository parity checks.
func EvaluateParity(input ParityInput) Report {
	return makeReport(parityChecksOf(input))
}

// Evaluate evaluates all 9 default host and repository doctor checks.
func Evaluate(input Input) Report {
	checks := make([]CheckResult, 0, 9)

	checks = append(checks, gitCheck(input.Bins["git"], input.GitVersion))

	if ghBin := input.Bins["gh"]; ghBin != "" {
		checks = append(checks, CheckResult{Name: "prereq:gh", Status: "ok", Detail: ghBin})
	} else {
		checks = append(checks, CheckResult{Name: "prereq:gh", Status: "fail", Detail: "gh not found on PATH"})
	}

	checks = append(checks, znCheck(input.Bins["zn"], input.ZnVersion, input.OriginZnileCommit))

	if !input.HasRokitToml {
		checks = append(checks, CheckResult{Name: "rokit:tools", Status: "fail", Detail: "rokit.toml: missing"})
	} else {
		decoded, err := guardutil.ParseTOML(input.RokitToml)
		var toolsTbl map[string]any
		var okTools bool
		if err == nil {
			toolsTbl, okTools = decoded["tools"].(map[string]any)
		}
		if err != nil || !okTools {
			checks = append(checks, CheckResult{Name: "rokit:tools", Status: "fail", Detail: "rokit.toml: invalid TOML or missing [tools]"})
		} else {
			names := guardutil.SortedKeys(toolsTbl)
			missing := make([]string, 0)
			if input.Bins["rokit"] == "" {
				missing = append(missing, "rokit")
			}
			for _, name := range names {
				if input.Bins[name] == "" {
					missing = append(missing, name)
				}
			}
			if len(missing) > 0 {
				checks = append(checks, CheckResult{Name: "rokit:tools", Status: "fail", Detail: "missing on PATH: " + strings.Join(missing, ", ")})
			} else {
				checks = append(checks, CheckResult{Name: "rokit:tools", Status: "ok", Detail: fmt.Sprintf("rokit and %d pinned tools on PATH", len(names))})
			}
		}
	}

	if goBin := input.Bins["go"]; goBin == "" {
		checks = append(checks, CheckResult{
			Name:   "optional:go",
			Status: "warn",
			Detail: fmt.Sprintf("go not found (optional; install Go 1.%d+ for live layer)", GoMinMinor),
		})
	} else {
		maj, min, ok := ParseGoMinor(input.GoVersion)
		if !ok {
			checks = append(checks, CheckResult{
				Name:   "optional:go",
				Status: "warn",
				Detail: fmt.Sprintf("could not read Go version (optional; need Go 1.%d+)", GoMinMinor),
			})
		} else if maj < 1 || (maj == 1 && min < GoMinMinor) {
			checks = append(checks, CheckResult{
				Name:   "optional:go",
				Status: "warn",
				Detail: fmt.Sprintf("%s is older than Go 1.%d (optional; upgrade for live layer)", input.GoVersion, GoMinMinor),
			})
		} else {
			checks = append(checks, CheckResult{Name: "optional:go", Status: "ok", Detail: fmt.Sprintf("%s (%s)", input.GoVersion, goBin)})
		}
	}

	checks = append(checks, parityChecksOf(input.ParityInput)...)

	if input.ModelsErr != "" {
		checks = append(checks, CheckResult{Name: "models:aliases", Status: "fail", Detail: input.ModelsErr})
	} else if len(input.ModelsLayers) == 0 {
		checks = append(checks, CheckResult{Name: "models:aliases", Status: "fail", Detail: "no .models.toml layer found"})
	} else if _, err := guardutil.Config(input.ModelsLayers); err != nil {
		checks = append(checks, CheckResult{Name: "models:aliases", Status: "fail", Detail: err.Error()})
	} else {
		uncovered := make([]string, 0)
		deliverErr := ""
		total := 0
		for _, act := range guardutil.Activities {
			for _, lvl := range guardutil.LevelsOf(act) {
				total++
				deliverLevel := lvl
				if deliverLevel == "all" {
					deliverLevel = ""
				}
				clis, err := guardutil.Deliverers(input.ModelsLayers, act, deliverLevel)
				if err != nil {
					deliverErr = err.Error()
					break
				}
				covered := false
				for _, c := range clis {
					if input.Bins[c] != "" {
						covered = true
						break
					}
				}
				if !covered {
					label := act
					if lvl != "all" {
						label = act + "/" + lvl
					}
					need := "none"
					if len(clis) > 0 {
						need = strings.Join(clis, "|")
					}
					uncovered = append(uncovered, fmt.Sprintf("%s (missing %s)", label, need))
				}
			}
			if deliverErr != "" {
				break
			}
		}
		if deliverErr != "" {
			checks = append(checks, CheckResult{Name: "models:aliases", Status: "fail", Detail: deliverErr})
		} else if len(uncovered) > 0 {
			checks = append(checks, CheckResult{Name: "models:aliases", Status: "fail", Detail: "uncovered activities: " + strings.Join(uncovered, ", ")})
		} else {
			checks = append(checks, CheckResult{Name: "models:aliases", Status: "ok", Detail: fmt.Sprintf("all %d activity levels covered by locally installed CLIs", total)})
		}
	}

	return makeReport(checks)
}

// EvaluateModels evaluates configured CLI models against live catalog probe results.
func EvaluateModels(layers []guardutil.ModelsLayer, modelsErr string, bins map[string]string, probes map[string]guardutil.ProbeResult) Report {
	if modelsErr != "" {
		return makeReport([]CheckResult{{Name: "models:live", Status: "fail", Detail: modelsErr}})
	}
	if len(layers) == 0 {
		return makeReport([]CheckResult{{Name: "models:live", Status: "fail", Detail: "no .models.toml layer found"}})
	}
	allEntries, err := guardutil.ConfiguredEntries(layers, "")
	if err != nil {
		return makeReport([]CheckResult{{Name: "models:live", Status: "fail", Detail: err.Error()}})
	}
	byCLI := make(map[string][]guardutil.ConfiguredEntry)
	for _, e := range allEntries {
		byCLI[e.CLI] = append(byCLI[e.CLI], e)
	}
	configuredCLIs := make([]string, 0)
	anyInstalled := false
	for _, c := range guardutil.CLIs {
		if len(byCLI[c]) > 0 {
			configuredCLIs = append(configuredCLIs, c)
			if bins[c] != "" {
				anyInstalled = true
			}
		}
	}
	if len(configuredCLIs) == 0 {
		return makeReport([]CheckResult{{Name: "models:live", Status: "fail", Detail: "no CLI models configured in .models.toml"}})
	}
	if !anyInstalled {
		return makeReport([]CheckResult{{Name: "models:live", Status: "fail", Detail: "no configured CLI installed on PATH"}})
	}
	checks := make([]CheckResult, 0, len(configuredCLIs))
	for _, c := range configuredCLIs {
		installed := bins[c] != ""
		var probe *guardutil.ProbeResult
		if p, ok := probes[c]; ok {
			pCopy := p
			probe = &pCopy
		}
		res := guardutil.EvaluateCLI(c, byCLI[c], installed, probe)
		checks = append(checks, CheckResult{
			Name:   "models:live:" + c,
			Status: res.Status,
			Detail: res.Detail,
		})
	}
	return makeReport(checks)
}

// Format renders a doctor Report into its standard line-oriented summary.
func Format(report Report) string {
	lines := make([]string, 0, len(report.Checks)+1)
	for _, c := range report.Checks {
		tag := "FAIL"
		switch c.Status {
		case "ok":
			tag = "OK  "
		case "warn":
			tag = "WARN"
		}
		lines = append(lines, fmt.Sprintf("%s %s: %s", tag, c.Name, c.Detail))
	}
	if report.OK {
		lines = append(lines, fmt.Sprintf("doctor: ok (%d checks, %d warnings)", len(report.Checks), report.Warnings))
	} else {
		lines = append(lines, fmt.Sprintf("doctor: failed (%d failures, %d warnings)", report.Failures, report.Warnings))
	}
	return strings.Join(lines, "\n") + "\n"
}

func isExecutableFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir() && info.Mode()&0o111 != 0
}

func lookBinInPath(name, pathEnv, dir string) string {
	if pathEnv == "" {
		return ""
	}
	for _, seg := range filepath.SplitList(pathEnv) {
		base := seg
		if base == "" {
			base = "."
		}
		if !filepath.IsAbs(base) && dir != "" {
			base = filepath.Join(dir, base)
		}
		cand := filepath.Join(base, name)
		if isExecutableFile(cand) {
			return cand
		}
	}
	return ""
}

func collectParityWithScripts(ctx context.Context, root string, env []string, hookScriptsPresent map[string]bool) ParityInput {
	projectsTomlErr := ""
	skillsProblems := make([]string, 0)
	skillCount := 0
	count, planProbs, parityProbs, err := skills.CheckRoot(ctx, root, env)
	if err != nil {
		projectsTomlErr = err.Error()
	} else {
		skillCount = count
		skillsProblems = append(skillsProblems, planProbs...)
		skillsProblems = append(skillsProblems, parityProbs...)
	}

	linkRels := []string{
		".claude",
		".claude/settings.json",
		".agents",
		".agents/hooks.json",
		".agents/agents",
		".agents/agents/verifier.md",
	}
	isLinked := make(map[string]string)
	for _, rel := range linkRels {
		if tgt, ok := skills.ReadlinkPath(filepath.Join(root, filepath.FromSlash(rel))); ok {
			isLinked[rel] = tgt
		}
	}

	hookLinkProblems := make([]string, 0)
	for _, rel := range []string{".claude", ".claude/settings.json", ".agents", ".agents/hooks.json"} {
		if tgt, ok := isLinked[rel]; ok {
			hookLinkProblems = append(hookLinkProblems, fmt.Sprintf("%s: a link (to %s), not a regular repository path", rel, tgt))
		}
	}
	verifierLinkProblems := make([]string, 0)
	for _, rel := range []string{".agents", ".agents/agents", ".agents/agents/verifier.md"} {
		if tgt, ok := isLinked[rel]; ok {
			verifierLinkProblems = append(verifierLinkProblems, fmt.Sprintf("%s: a link (to %s), not a regular repository path", rel, tgt))
		}
	}

	claudeSettings, hasClaude := "", false
	if isLinked[".claude"] == "" && isLinked[".claude/settings.json"] == "" {
		p := filepath.Join(root, ".claude", "settings.json")
		if guardutil.IsFile(p) {
			if raw, rerr := os.ReadFile(p); rerr == nil {
				claudeSettings, hasClaude = string(raw), true
			}
		}
	}
	agentsHooks, hasAgents := "", false
	if isLinked[".agents"] == "" && isLinked[".agents/hooks.json"] == "" {
		p := filepath.Join(root, ".agents", "hooks.json")
		if guardutil.IsFile(p) {
			if raw, rerr := os.ReadFile(p); rerr == nil {
				agentsHooks, hasAgents = string(raw), true
			}
		}
	}
	verifierDoc, hasVerifier := "", false
	if isLinked[".agents"] == "" && isLinked[".agents/agents"] == "" && isLinked[".agents/agents/verifier.md"] == "" {
		p := filepath.Join(root, ".agents", "agents", "verifier.md")
		if guardutil.IsFile(p) {
			if raw, rerr := os.ReadFile(p); rerr == nil {
				verifierDoc, hasVerifier = string(raw), true
			}
		}
	}

	return ParityInput{
		ProjectsTomlErr:      projectsTomlErr,
		SkillsProblems:       skillsProblems,
		SkillCount:           skillCount,
		ClaudeSettings:       claudeSettings,
		HasClaudeSettings:    hasClaude,
		AgentsHooks:          agentsHooks,
		HasAgentsHooks:       hasAgents,
		HookScriptsPresent:   hookScriptsPresent,
		HookLinkProblems:     hookLinkProblems,
		VerifierDoc:          verifierDoc,
		HasVerifierDoc:       hasVerifier,
		VerifierLinkProblems: verifierLinkProblems,
	}
}

func collectParity(ctx context.Context, root string, env []string) ParityInput {
	hookScriptsPresent := make(map[string]bool, len(RequiredHookScripts))
	for _, rel := range RequiredHookScripts {
		hookScriptsPresent[rel] = isExecutableFile(filepath.Join(root, filepath.FromSlash(rel)))
	}
	return collectParityWithScripts(ctx, root, env, hookScriptsPresent)
}

func envWithOverride(env []string, key, val string) []string {
	base := env
	if base == nil {
		base = os.Environ()
	}
	out := make([]string, 0, len(base)+1)
	prefix := key + "="
	replaced := false
	for _, kv := range base {
		if strings.HasPrefix(kv, prefix) {
			out = append(out, prefix+val)
			replaced = true
		} else {
			out = append(out, kv)
		}
	}
	if !replaced {
		out = append(out, prefix+val)
	}
	return out
}

func envPath(env []string) string {
	if env == nil {
		if p, ok := os.LookupEnv("PATH"); ok {
			return p
		}
		return "/usr/bin:/bin"
	}
	if p, ok := guardutil.EnvHasKey(env, "PATH"); ok {
		return p
	}
	return "/usr/bin:/bin"
}

func collect(ctx context.Context, root string, env []string) Input {
	rokitPath := filepath.Join(root, "rokit.toml")
	rokitToml, hasRokit := "", false
	if guardutil.IsFile(rokitPath) {
		if raw, err := os.ReadFile(rokitPath); err == nil {
			rokitToml, hasRokit = string(raw), true
		}
	}

	binList := make([]string, 0)
	binSeen := make(map[string]bool)
	addBin := func(name string) {
		if !binSeen[name] {
			binSeen[name] = true
			binList = append(binList, name)
		}
	}
	for _, name := range []string{"git", "gh", "zn", "rokit", "go"} {
		addBin(name)
	}
	if hasRokit {
		if decoded, err := guardutil.ParseTOML(rokitToml); err == nil {
			if toolsTbl, ok := decoded["tools"].(map[string]any); ok {
				for _, k := range guardutil.SortedKeys(toolsTbl) {
					addBin(k)
				}
			}
		}
	}
	for _, c := range guardutil.CLIs {
		addBin(c)
	}

	pathEnv := envPath(env)
	bins := make(map[string]string)
	for _, name := range binList {
		if p := lookBinInPath(name, pathEnv, root); p != "" {
			bins[name] = p
		}
	}
	hookScriptsPresent := make(map[string]bool, len(RequiredHookScripts))
	for _, rel := range RequiredHookScripts {
		hookScriptsPresent[rel] = isExecutableFile(filepath.Join(root, filepath.FromSlash(rel)))
	}

	goVersion := ""
	if goBin := bins["go"]; goBin != "" {
		var outBuf bytes.Buffer
		res, err := proc.RunBounded(ctx, goBin, []string{"env", "GOVERSION"}, proc.RunOptions{
			Dir:     root,
			Env:     envWithOverride(env, "GOTOOLCHAIN", "local"),
			Stdout:  &outBuf,
			Timeout: 15 * time.Second,
		})
		if err == nil && res.ExitCode == 0 {
			goVersion = strings.TrimSpace(outBuf.String())
		}
	}

	gitVersion := ""
	if gitBin := bins["git"]; gitBin != "" {
		var outBuf bytes.Buffer
		res, err := proc.RunBounded(ctx, gitBin, []string{"--version"}, proc.RunOptions{
			Dir:     root,
			Env:     env,
			Stdout:  &outBuf,
			Timeout: 15 * time.Second,
		})
		if err == nil && res.ExitCode == 0 {
			gitVersion = strings.TrimSpace(outBuf.String())
		}
	}

	znVersion := ""
	if znBin := bins["zn"]; znBin != "" {
		znCtx, znCancel := context.WithTimeout(ctx, 10*time.Second)
		cmd := exec.CommandContext(znCtx, znBin, "version")
		cmd.Dir = root
		cmd.Env = env
		if out, err := cmd.Output(); err == nil {
			znVersion = strings.TrimSpace(string(out))
		}
		znCancel()
	}

	originZnileCommit := ""
	if gitBin := bins["git"]; gitBin != "" {
		if _, statErr := os.Stat(filepath.Join(root, ".git")); statErr == nil {
			gitCtx, gitCancel := context.WithTimeout(ctx, 10*time.Second)
			cmd := exec.CommandContext(gitCtx, gitBin, "log", "-1", "--format=%H", "origin/main", "--", "z-nile")
			cmd.Dir = root
			cmd.Env = env
			if out, err := cmd.Output(); err == nil {
				originZnileCommit = strings.TrimSpace(string(out))
			}
			gitCancel()
		}
	}

	parity := collectParityWithScripts(ctx, root, env, hookScriptsPresent)
	layers, modelsErrObj := guardutil.WalkLayers(root, ".")
	modelsErr := ""
	if modelsErrObj != nil {
		modelsErr = modelsErrObj.Error()
		layers = nil
	}

	return Input{
		ParityInput:       parity,
		Bins:              bins,
		GoVersion:         goVersion,
		GitVersion:        gitVersion,
		ZnVersion:         znVersion,
		OriginZnileCommit: originZnileCommit,
		RokitToml:         rokitToml,
		HasRokitToml:      hasRokit,
		ModelsLayers:      layers,
		ModelsErr:         modelsErr,
	}
}

// Checking queries z-nile/lib/fence.sh to report whether the process runs inside a guarded check run.
func Checking(ctx context.Context, root string, env []string) bool {
	bashBin := lookBinInPath("bash", envPath(env), root)
	if bashBin == "" {
		return true
	}
	var outBuf bytes.Buffer
	res, err := proc.RunBounded(ctx, bashBin, []string{"-c", "[ -f z-nile/lib/fence.sh ] || exit 3; source z-nile/lib/fence.sh && pickman_checking"}, proc.RunOptions{
		Dir:     root,
		Env:     env,
		Stdout:  &outBuf,
		Timeout: 15 * time.Second,
	})
	return !(err == nil && res.ExitCode == 0 && strings.TrimSpace(outBuf.String()) == "free")
}

// PhysicalCache is the real path of the .cache folder a CLI started inside a check run must lie in: the outermost one root is
// in (a fixture is a checkout under the real one's .cache, beside the fakes), else root's own.
func PhysicalCache(root string) string {
	phys, err := cli.PhysicalDir(root)
	if err != nil {
		phys = root
	}
	cwd := strings.TrimRight(phys, "/") + "/"
	if idx := strings.Index(cwd, "/.cache/"); idx >= 0 {
		return cwd[:idx+len("/.cache/")]
	}
	return cwd + ".cache/"
}

// OutsideCache says why the CLI shown as name may not start inside a check run, or "" when its file lies in root's .cache.
func OutsideCache(root, name, bin string) string {
	if strings.HasPrefix(bin, PhysicalCache(root)) {
		return ""
	}
	return fmt.Sprintf("refusing to start %s: inside a check run only a CLI under this checkout's .cache may start (found %s)", name, bin)
}

func collectModels(ctx context.Context, root string, env []string, guard func(string) string) Report {
	layers, err := guardutil.WalkLayers(root, ".")
	modelsErr := ""
	if err != nil {
		modelsErr = err.Error()
		layers = nil
	}
	pathEnv := envPath(env)
	bins := make(map[string]string)
	probes := make(map[string]guardutil.ProbeResult)
	if modelsErr == "" && len(layers) > 0 {
		if entries, eerr := guardutil.ConfiguredEntries(layers, ""); eerr == nil {
			seen := make(map[string]bool)
			for _, e := range entries {
				seen[e.CLI] = true
			}
			for _, c := range guardutil.CLIs {
				if !seen[c] {
					continue
				}
				bin := guardutil.ResolveBinInDir(root, c, pathEnv)
				if bin != "" {
					bins[c] = bin
					if _, hasCat := guardutil.CatalogCommands[c]; hasCat {
						probes[c] = guardutil.ProbeCLI(ctx, c, bin, env, guard)
					}
				}
			}
		}
	}
	return EvaluateModels(layers, modelsErr, bins, probes)
}

// Run executes `./zn doctor [--parity] [--models]` and returns its exit code.
func Run(ctx context.Context, pos []string, flagOpts map[string][]string, opts query.Options) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	dir := opts.Dir
	if dir == "" {
		dir = "."
	}
	stdout := opts.Stdout
	if stdout == nil {
		stdout = os.Stdout
	}
	stderr := opts.Stderr
	if stderr == nil {
		stderr = os.Stderr
	}
	for _, k := range guardutil.SortedKeys(flagOpts) {
		if k != "--parity" && k != "--models" {
			fmt.Fprintln(stderr, "usage: ./zn doctor [--parity] [--models]")
			return 1
		}
	}
	hasParity := len(flagOpts["--parity"]) > 0
	hasModels := len(flagOpts["--models"]) > 0
	if len(pos) > 0 || (hasParity && hasModels) {
		fmt.Fprintln(stderr, "usage: ./zn doctor [--parity] [--models]")
		return 1
	}

	var report Report
	if hasParity {
		report = EvaluateParity(collectParity(ctx, dir, opts.Env))
	} else if hasModels {
		guardFn := func(bin string) string {
			if !Checking(ctx, dir, opts.Env) {
				return ""
			}
			return OutsideCache(dir, bin, bin)
		}
		report = collectModels(ctx, dir, opts.Env, guardFn)
	} else {
		report = Evaluate(collect(ctx, dir, opts.Env))
	}

	fmt.Fprint(stdout, Format(report))
	if !report.OK {
		return 1
	}
	return 0
}
