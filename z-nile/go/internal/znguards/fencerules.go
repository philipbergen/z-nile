package znguards

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// FenceRules holds the parsed rules from z-nile/tests/lib/fencerules.luau.
type FenceRules struct {
	Names      []string
	Allowed    map[string]map[string]string
	Exempt     map[string]bool
	ExemptDirs []string
}

// DefaultNames is the baseline banned token list used only when ProblemsIn is called without a loaded FenceRules.
var DefaultNames = []string{
	"GIT_CEILING_DIRECTORIES",
	"PICKMAN_TEST_FENCE",
	"PICKMAN_FENCE_",
	"GIT_DIR",
	"GIT_WORK_TREE",
	"GIT_INDEX_FILE",
	"GIT_COMMON_DIR",
	"GIT_OBJECT_DIRECTORY",
	"GIT_ALTERNATE_OBJECT_DIRECTORIES",
	"GIT_CONFIG_",
	"hooksPath",
	"--no-verify",
	"env -i",
	"sandbox-exec",
	"GH_CONFIG_DIR",
	"osascript",
	"launchctl",
	"protocol.allow",
	"protocol.http",
	"protocol.ssh",
	"protocol.git",
	"credential.",
	"extraheader",
	"GIT_SSH_COMMAND",
	"GIT_ASKPASS",
	"SSH_ASKPASS",
	"GIT_ALLOW_PROTOCOL",
	"_proxy",
	"http.proxy",
	"gitproxy",
}

// DefaultExemptDirs lists directories whose files implement the fence guards themselves.
var DefaultExemptDirs = []string{"z-nile/lib/git-hooks/"}

var (
	identityEmailRe  = regexp.MustCompile(`email[^@\n]*?([a-z0-9.\-_]+@[a-z0-9.\-]+)`)
	identityAuthorRe = regexp.MustCompile(`--author[^@\n]*?([a-z0-9.\-_]+@[a-z0-9.\-]+)`)
)

// LoadFenceRules reads and parses z-nile/tests/lib/fencerules.luau from repoRoot, resolving renamed.id via compaction.txt.
func LoadFenceRules(repoRoot string) (FenceRules, error) {
	renamed, err := LoadRenamedMap(repoRoot)
	if err != nil {
		return FenceRules{}, err
	}
	const rel = "z-nile/tests/lib/fencerules.luau"
	raw, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(rel)))
	if err != nil {
		return FenceRules{}, fmt.Errorf("%s: %w", rel, err)
	}
	rules, err := ParseFenceRules(rel, string(raw), renamed)
	if err != nil {
		return FenceRules{}, err
	}
	if len(rules.ExemptDirs) == 0 {
		rules.ExemptDirs = append([]string(nil), DefaultExemptDirs...)
	}
	return rules, nil
}

// BannedIn returns every name in names that appears in text (case-insensitive) and is not permitted by allowed.
func BannedIn(text string, names []string, allowed map[string]string) []string {
	lower := strings.ToLower(text)
	var out []string
	for _, name := range names {
		if allowed != nil {
			if _, ok := allowed[name]; ok {
				continue
			}
		}
		if strings.Contains(lower, strings.ToLower(name)) {
			out = append(out, name)
		}
	}
	return out
}

// IdentitiesIn returns every commit identity email found in text (lowercased), matching fencerules.identitiesIn.
func IdentitiesIn(text string) []string {
	lower := strings.ToLower(text)
	var out []string
	for _, re := range []*regexp.Regexp{identityEmailRe, identityAuthorRe} {
		for _, m := range re.FindAllStringSubmatch(lower, -1) {
			out = append(out, m[1])
		}
	}
	return out
}

// ExemptSet builds the exempt file set for roots from rules.Exempt plus c0640's lifecycle paths.
func ExemptSet(rules FenceRules, roots []string, renamed map[string]string) map[string]bool {
	out := make(map[string]bool, len(rules.Exempt)+16)
	for k, v := range rules.Exempt {
		if v {
			out[k] = true
		}
	}
	c0640 := "c0640"
	if renamed != nil {
		if mapped, ok := renamed["c0640"]; ok {
			c0640 = mapped
		}
	}
	dirs := []string{"z-nile/tests/acceptance/" + c0640}
	for _, root := range roots {
		for _, state := range []string{"", "active/", "done/"} {
			dirs = append(dirs, fmt.Sprintf("%s/issues/%s%s/acceptance", root, state, c0640))
		}
	}
	for _, dir := range dirs {
		out[dir+"/fence.spec.luau"] = true
		out[dir+"/lock.spec.luau"] = true
		out[strings.TrimSuffix(dir, "/acceptance")+"/check.sh"] = true
	}
	return out
}

// Exempt reports whether repo-relative path is exempt from the fence scan.
func Exempt(path string, set map[string]bool, exemptDirs []string) bool {
	dirs := exemptDirs
	if len(dirs) == 0 {
		dirs = DefaultExemptDirs
	}
	for _, dir := range dirs {
		if strings.HasPrefix(path, dir) {
			return true
		}
	}
	return set[path]
}

// ProblemsIn checks one file's text using DefaultNames and DefaultExemptDirs.
func ProblemsIn(path, text string, set map[string]bool) []string {
	rules := FenceRules{
		Names:      DefaultNames,
		Allowed:    map[string]map[string]string{},
		Exempt:     set,
		ExemptDirs: DefaultExemptDirs,
	}
	return ProblemsInWithRules(path, text, set, rules)
}

// ProblemsInWithRules checks one file's text using rules loaded from fencerules.luau.
func ProblemsInWithRules(path, text string, set map[string]bool, rules FenceRules) []string {
	if Exempt(path, set, rules.ExemptDirs) {
		return nil
	}
	var out []string
	var allowed map[string]string
	if rules.Allowed != nil {
		allowed = rules.Allowed[path]
	}
	for _, name := range BannedIn(text, rules.Names, allowed) {
		out = append(out, fmt.Sprintf("%s: repo-fence banned token %s", path, name))
	}
	for _, email := range IdentitiesIn(text) {
		if !strings.HasSuffix(email, "@example.invalid") {
			out = append(out, fmt.Sprintf("%s: fixture identity %s must end in @example.invalid", path, email))
		}
	}
	return out
}

// PlantedOverrideSamples returns the 8 planted override lines verified by fencerules_test.go and TestRepoFence.
func PlantedOverrideSamples() []string {
	return []string{
		"git -c protocol." + "allow=always push",
		"git -c protocol." + "https.allow=always push",
		"git -c credential." + "helper=osxkeychain push",
		"git -c http." + "extraheader=x push",
		"GIT_SSH_" + "COMMAND=ssh git push",
		"GIT_ALLOW_" + "PROTOCOL=https git push",
		"HTTPS_" + "PROXY=http://127.0.0.1:3128 git push",
		"git -c http." + "proxy=http://127.0.0.1:3128 push",
	}
}
