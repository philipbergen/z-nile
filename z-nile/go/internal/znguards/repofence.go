package znguards

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"znile/internal/projects"
)

var (
	fenceKeyRe  = regexp.MustCompile(`^([^/]+)/tests/acceptance/([fdcR]\d{4})/(.+)$`)
	pickmanFnRe = regexp.MustCompile(`pickman_[A-Za-z0-9_]*`)
)

// CheckRepoFence runs the static repository-fence scan over repoRoot, reading z-nile/tests/lib/fencerules.luau
// fail-closed. It scans zn, scripts/, every registered project home, and every check.sh under every root.
func CheckRepoFence(repoRoot string) []string {
	rules, err := LoadFenceRules(repoRoot)
	if err != nil {
		return []string{fmt.Sprintf("repo-fence: failed to load rules: %v", err)}
	}
	renamed, err := LoadRenamedMap(repoRoot)
	if err != nil {
		return []string{fmt.Sprintf("repo-fence: failed to load compaction map: %v", err)}
	}

	roots := []string{"tracker", ".trackers/z-nile"}
	homes := []string{"z-nile", "pickman"}
	hasRootHome := false
	projPath := filepath.Join(repoRoot, "z-nile", "projects.toml")
	if isFile(projPath) {
		reg, err := projects.Load(repoRoot)
		if err != nil {
			return []string{fmt.Sprintf("repo-fence: failed to parse z-nile/projects.toml: %v", err)}
		}
		if len(reg.Projects) == 0 {
			return []string{"repo-fence: z-nile/projects.toml named no project"}
		}
		roots = roots[:0]
		homes = homes[:0]
		for _, p := range reg.Projects {
			roots = append(roots, p.Root)
			if p.Home == "." {
				hasRootHome = true
			} else {
				homes = append(homes, p.Home)
			}
		}
	}

	exempt := ExemptSet(rules, roots, renamed)
	sources := collectFenceSources(repoRoot, roots, homes, hasRootHome)
	if len(sources) == 0 {
		return []string{"repo-fence: no source files found to scan"}
	}

	var problems []string
	for _, rel := range sources {
		raw, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(rel)))
		if err != nil {
			problems = append(problems, fmt.Sprintf("repo-fence: read %s: %v", rel, err))
			continue
		}
		problems = append(problems, ProblemsInWithRules(rel, string(raw), exempt, rules)...)
	}

	// Verify ALLOWED keys and pickman_fence_* callers in a whole checkout (when z-nile/check.sh exists).
	if isFile(filepath.Join(repoRoot, "z-nile", "check.sh")) {
		tracked, err := gitTrackedSet(repoRoot)
		if err != nil {
			problems = append(problems, fmt.Sprintf("repo-fence: git ls-files failed: %v", err))
		} else {
			problems = append(problems, checkAllowedKeys(repoRoot, rules.Allowed, roots, tracked)...)
			problems = append(problems, checkFenceCallers(repoRoot, tracked)...)
		}
	}

	sort.Strings(problems)
	return problems
}

func collectFenceSources(repoRoot string, roots, homes []string, hasRootHome bool) []string {
	var all []string
	if isFile(filepath.Join(repoRoot, "zn")) {
		all = append(all, "zn")
	}
	skip := make(map[string]bool, len(roots))
	for _, r := range roots {
		skip[r] = true
	}
	walkFenceDir(repoRoot, "scripts", skip, &all)
	for _, home := range homes {
		walkFenceDir(repoRoot, home, skip, &all)
	}
	if hasRootHome {
		walkFenceDir(repoRoot, "tests", skip, &all)
		if isFile(filepath.Join(repoRoot, "check.sh")) {
			all = append(all, "check.sh")
		}
	}
	for _, r := range roots {
		var checks []string
		walkFenceDir(repoRoot, r, nil, &checks)
		for _, p := range checks {
			if strings.HasSuffix(p, "/check.sh") {
				all = append(all, p)
			}
		}
	}
	return all
}

func walkFenceDir(repoRoot, dir string, skip map[string]bool, out *[]string) {
	abs := filepath.Join(repoRoot, filepath.FromSlash(dir))
	entries, err := os.ReadDir(abs)
	if err != nil {
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		rel := dir + "/" + name
		if (skip != nil && skip[rel]) || name == ".cache" {
			continue
		}
		if entry.IsDir() {
			walkFenceDir(repoRoot, rel, skip, out)
			continue
		}
		if strings.HasSuffix(name, ".luau") || strings.HasSuffix(name, ".sh") || !hasDotAfterFirst(name) {
			*out = append(*out, rel)
		}
	}
}

func hasDotAfterFirst(name string) bool {
	if len(name) <= 1 {
		return false
	}
	return strings.ContainsRune(name[1:], '.')
}

func gitTrackedSet(repoRoot string) (map[string]bool, error) {
	cmd := exec.Command("git", "-C", repoRoot, "ls-files", "-z")
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	set := make(map[string]bool)
	for _, part := range bytes.Split(out, []byte{0}) {
		if len(part) > 0 {
			set[string(part)] = true
		}
	}
	return set, nil
}

func homeOfRoot(root string) string {
	if root == ".trackers/__root__" {
		return "."
	}
	if rest, ok := strings.CutPrefix(root, ".trackers/"); ok && !strings.Contains(rest, "/") {
		return rest
	}
	if base, ok := strings.CutSuffix(root, "/.tracker"); ok && !strings.Contains(base, "/") {
		return base
	}
	return "."
}

func checkAllowedKeys(repoRoot string, allowed map[string]map[string]string, roots []string, tracked map[string]bool) []string {
	var stale []string
	for key := range allowed {
		if tracked[key] {
			continue
		}
		m := fenceKeyRe.FindStringSubmatch(key)
		found := false
		if m != nil {
			home, id, file := m[1], m[2], m[3]
			for _, root := range roots {
				if homeOfRoot(root) != home {
					continue
				}
				for _, kind := range []string{"issues", "issues/active", "rafts", "rafts/active"} {
					cand := filepath.Join(repoRoot, filepath.FromSlash(root+"/"+kind+"/"+id+"/acceptance/"+file))
					if isFile(cand) {
						found = true
						break
					}
				}
				if found {
					break
				}
			}
		}
		if !found {
			stale = append(stale, fmt.Sprintf("repo-fence: stale ALLOWED key %s", key))
		}
	}
	return stale
}

func checkFenceCallers(repoRoot string, tracked map[string]bool) []string {
	allowedFns := map[string]bool{
		"pickman_fence_all":   true,
		"pickman_fence_dirs":  true,
		"pickman_fence_homes": true,
		"pickman_guarded":     true,
	}
	const allowedLine = `for d in $5; do pickman_fence_ceiling "$d" || exit 1; done; IFS=$old; } && pickman_fence "$1" specs`
	var problems []string
	for path := range tracked {
		if !isFenceCallerCandidate(path) {
			continue
		}
		if path == "z-nile/lib/fence.sh" ||
			path == "z-nile/tests/lib/cachepaths.luau" ||
			strings.Contains(path, ".tracker/") ||
			strings.Contains(path, ".trackers/") ||
			strings.Contains(path, "/tests/acceptance/") ||
			strings.HasSuffix(path, ".spec.luau") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(path)))
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(raw), "\n") {
			trim := strings.TrimLeft(line, " \t")
			if strings.HasPrefix(trim, "--") || strings.HasPrefix(trim, "#") {
				continue
			}
			for _, fn := range pickmanFnRe.FindAllString(line, -1) {
				isFence := strings.Contains(fn, "fence") || fn == "pickman_guarded"
				if isFence && !allowedFns[fn] && !strings.Contains(line, allowedLine) {
					problems = append(problems, fmt.Sprintf("repo-fence: %s calls %s: %s", path, fn, trim))
				}
			}
		}
	}
	for _, must := range []string{"z-nile/check.sh", "z-nile/lib/ac.sh", "z-nile/tests/lib/fence.luau"} {
		raw, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(must)))
		if err != nil || !strings.Contains(string(raw), "pickman_fence_all") {
			problems = append(problems, fmt.Sprintf("repo-fence: %s does not call pickman_fence_all", must))
		}
	}
	return problems
}

func isFenceCallerCandidate(path string) bool {
	return path == "zn" ||
		strings.HasSuffix(path, ".sh") ||
		strings.HasSuffix(path, ".luau") ||
		strings.HasPrefix(path, "z-nile/lib/git-hooks/") ||
		strings.HasPrefix(path, ".github/workflows/")
}

// CheckFenceHooks verifies z-nile/lib/git-hooks/reference-transaction and pre-push in a temp fixture.
func CheckFenceHooks(repoRoot string) []string {
	hooks := filepath.Join(repoRoot, "z-nile", "lib", "git-hooks")
	refHook := filepath.Join(hooks, "reference-transaction")
	pushHook := filepath.Join(hooks, "pre-push")
	if !isFile(refHook) {
		return []string{"repo-fence: missing z-nile/lib/git-hooks/reference-transaction"}
	}
	if !isFile(pushHook) {
		return []string{"repo-fence: missing z-nile/lib/git-hooks/pre-push"}
	}
	tmp, err := os.MkdirTemp("", "znguards-hooks-*")
	if err != nil {
		return []string{fmt.Sprintf("repo-fence: mkdtemp: %v", err)}
	}
	defer func() { _ = os.RemoveAll(tmp) }()

	env := stripFenceEnv(os.Environ())
	commonCmd := exec.Command("git", "-C", repoRoot, "rev-parse", "--path-format=absolute", "--git-common-dir")
	commonOut, err := commonCmd.Output()
	if err != nil {
		return []string{fmt.Sprintf("repo-fence: git rev-parse --git-common-dir failed: %v", err)}
	}
	commonDir := strings.TrimSpace(string(commonOut))
	env = append(env, "ZN_LIVE=off", "ZN_TEST_POOL=off", "PICKMAN_FENCE_SPECS=1", "PICKMAN_FENCE_REAL_GIT="+commonDir)

	var problems []string
	// Real checkout ref update must be refused.
	if out, err := runHook(refHook, []string{"prepared"}, repoRoot, env); err == nil {
		problems = append(problems, fmt.Sprintf("repo-fence: reference-transaction unexpectedly allowed real checkout: %s", out))
	} else if !strings.Contains(out, "refused") {
		problems = append(problems, fmt.Sprintf("repo-fence: reference-transaction refused without saying 'refused': %s", out))
	}

	// Fixture repository ref update must be allowed.
	fx := filepath.Join(tmp, "fixture")
	if err := os.MkdirAll(fx, 0o755); err != nil {
		return []string{fmt.Sprintf("repo-fence: mkdir fixture: %v", err)}
	}
	initCmd := exec.Command("git", "init", "-q")
	initCmd.Dir = fx
	initCmd.Env = env
	if out, err := initCmd.CombinedOutput(); err != nil {
		return []string{fmt.Sprintf("repo-fence: git init fixture failed: %v\n%s", err, string(out))}
	}
	if out, err := runHook(refHook, []string{"prepared"}, fx, env); err != nil {
		problems = append(problems, fmt.Sprintf("repo-fence: reference-transaction refused fixture repo: %v\n%s", err, out))
	}

	// Remote URLs must be refused by pre-push.
	for _, url := range []string{
		"https://github.com/x/y.git",
		"github.com:x/y.git",
		"gh:x/y",
		"ssh://git@github.com/x/y",
	} {
		if out, err := runHook(pushHook, []string{"origin", url}, repoRoot, env); err == nil {
			problems = append(problems, fmt.Sprintf("repo-fence: pre-push unexpectedly allowed %s: %s", url, out))
		}
	}
	return problems
}

// RunLiveFenceProbes executes live subprocess probes against z-nile/lib/fence.sh inside a throwaway temp git fixture.
func RunLiveFenceProbes(repoRoot string) []string {
	fenceSh := filepath.Join(repoRoot, "z-nile", "lib", "fence.sh")
	if !isFile(fenceSh) {
		return []string{"repo-fence: missing z-nile/lib/fence.sh"}
	}
	tmp, err := os.MkdirTemp("", "znguards-live-fence-*")
	if err != nil {
		return []string{fmt.Sprintf("repo-fence: mkdtemp: %v", err)}
	}
	defer func() { _ = os.RemoveAll(tmp) }()

	// Resolve symlinks on tmp so comparisons match `pwd -P` inside fence.sh.
	if real, err := filepath.EvalSymlinks(tmp); err == nil {
		tmp = real
	}
	fx := filepath.Join(tmp, "repo")
	if err := os.MkdirAll(filepath.Join(fx, "z-nile", "lib"), 0o755); err != nil {
		return []string{fmt.Sprintf("repo-fence: mkdir fx: %v", err)}
	}
	fenceRaw, err := os.ReadFile(fenceSh)
	if err != nil {
		return []string{fmt.Sprintf("repo-fence: read fence.sh: %v", err)}
	}
	if err := os.WriteFile(filepath.Join(fx, "z-nile", "lib", "fence.sh"), fenceRaw, 0o644); err != nil {
		return []string{fmt.Sprintf("repo-fence: copy fence.sh: %v", err)}
	}
	hooksDst := filepath.Join(fx, "z-nile", "lib", "git-hooks")
	if err := copyDirFiles(filepath.Join(repoRoot, "z-nile", "lib", "git-hooks"), hooksDst); err != nil {
		return []string{fmt.Sprintf("repo-fence: copy git-hooks: %v", err)}
	}
	env := stripFenceEnv(os.Environ())
	env = append(env,
		"ZN_LIVE=off",
		"ZN_TEST_POOL=off",
		"GIT_DIR=/nonexistent/poisoned",
		"GH_TOKEN=poisoned-token",
		"GITHUB_TOKEN=poisoned-token",
		"SSH_AUTH_SOCK=/nonexistent/ssh.sock",
	)
	initCmd := exec.Command("git", "init", "-q", "-b", "main")
	initCmd.Dir = fx
	initCmd.Env = stripFenceEnv(os.Environ())
	if out, err := initCmd.CombinedOutput(); err != nil {
		return []string{fmt.Sprintf("repo-fence: git init fx: %v\n%s", err, string(out))}
	}

	script := `set -euo pipefail
source "$1"
pickman_fence "$2" specs
cache="$2/.cache"
sub="$cache/repo-fence-probe/sub"
mkdir -p "$sub"
# 1. Ceiling includes $here/.cache
case ":$GIT_CEILING_DIRECTORIES:" in
  *":$cache:"*) ;;
  *) echo "missing ceiling $cache in $GIT_CEILING_DIRECTORIES"; exit 1 ;;
esac
# 2. Sentinel blocks git rev-parse in .cache and below
if git -C "$cache" rev-parse --git-dir >/dev/null 2>&1; then
  echo "git rev-parse succeeded inside .cache"; exit 1
fi
if git -C "$sub" rev-parse --git-dir >/dev/null 2>&1; then
  echo "git rev-parse succeeded below .cache"; exit 1
fi
# 3. Poisoned env stripped
[[ -z "${GIT_DIR:-}" && -z "${GH_TOKEN:-}" && -z "${GITHUB_TOKEN:-}" && -z "${SSH_AUTH_SOCK:-}" ]] || { echo "poisoned env leaked"; exit 1; }
# 4. Empty GH_CONFIG_DIR
[[ "$GH_CONFIG_DIR" == "$cache/gh-none" && -d "$GH_CONFIG_DIR" ]] || { echo "bad GH_CONFIG_DIR: $GH_CONFIG_DIR"; exit 1; }
# 5. Trailing empty credential.helper
last_helper=$(git config --get-all credential.helper | tail -n 1 || true)
[[ -z "$last_helper" ]] || { echo "credential.helper not reset: $last_helper"; exit 1; }
# 6. protocol.allow=never blocks network URLs
for u in "https://example.invalid/x.git" "HTTPS://example.invalid/x.git" "http://example.invalid/x.git" "git://example.invalid/x.git" "git@example.invalid:x.git" "ssh://git@example.invalid/x.git"; do
  if out=$(git -C / ls-remote "$u" 2>&1); then
    echo "ls-remote unexpectedly succeeded for $u"; exit 1
  fi
  echo "$out" | grep -q "not allowed" || { echo "ls-remote $u did not say not allowed: $out"; exit 1; }
done
if out=$(git -C / -c url.https://example.invalid/.insteadOf=zz: ls-remote zz:x.git 2>&1); then
  echo "ls-remote insteadOf unexpectedly succeeded"; exit 1
fi
echo "$out" | grep -q "not allowed" || { echo "ls-remote insteadOf did not say not allowed: $out"; exit 1; }
rm -rf "$cache/repo-fence-probe"
`
	cmd := exec.Command("bash", "-c", script, "_", filepath.Join(fx, "z-nile", "lib", "fence.sh"), fx)
	cmd.Dir = fx
	cmd.Env = env
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	if err := cmd.Run(); err != nil {
		return []string{fmt.Sprintf("repo-fence: live fence.sh probe failed: %v\n%s", err, buf.String())}
	}
	return nil
}

func runHook(path string, args []string, cwd string, env []string) (string, error) {
	cmd := exec.Command(path, args...)
	cmd.Dir = cwd
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func copyDirFiles(src, dst string) error {
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(src, entry.Name()))
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dst, entry.Name()), raw, info.Mode().Perm()); err != nil {
			return err
		}
	}
	return nil
}

func stripFenceEnv(environ []string) []string {
	drop := map[string]bool{
		"GIT_DIR":                 true,
		"GIT_WORK_TREE":           true,
		"GIT_INDEX_FILE":          true,
		"GIT_COMMON_DIR":          true,
		"GIT_OBJECT_DIRECTORY":    true,
		"GIT_CEILING_DIRECTORIES": true,
		"PICKMAN_TEST_FENCE":      true,
		"PICKMAN_TEST_JAIL":       true,
		"PICKMAN_FENCE_SPECS":     true,
		"PICKMAN_FENCE_HOOKS":     true,
		"PICKMAN_FENCE_REAL_GIT":  true,
		"GH_TOKEN":                true,
		"GITHUB_TOKEN":            true,
		"SSH_AUTH_SOCK":           true,
		"GH_CONFIG_DIR":           true,
		"ZN_LIVE":                 true,
		"ZN_TEST_POOL":            true,
	}
	out := make([]string, 0, len(environ))
	for _, kv := range environ {
		k, _, _ := strings.Cut(kv, "=")
		if drop[k] || strings.HasPrefix(k, "GIT_CONFIG_") {
			continue
		}
		out = append(out, kv)
	}
	return out
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
