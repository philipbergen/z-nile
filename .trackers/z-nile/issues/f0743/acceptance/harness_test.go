package f0743_test

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

var skillRootRels = []string{
	".claude/skills",
	".cursor/skills",
	".kimi-code/skills",
	".grok/skills",
	".codex/skills",
	".agents/skills",
}

func repoTop(t *testing.T) string {
	t.Helper()
	if top := os.Getenv("F0743_TOP"); top != "" {
		return physPath(t, top)
	}
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("git rev-parse --show-toplevel: %v", err)
	}
	return physPath(t, strings.TrimSpace(string(out)))
}

func physPath(t *testing.T, p string) string {
	t.Helper()
	abs, err := filepath.Abs(p)
	if err != nil {
		t.Fatalf("abs %s: %v", p, err)
	}
	if r, err := filepath.EvalSymlinks(abs); err == nil {
		return r
	}
	return abs
}

func realGit(t *testing.T) string {
	t.Helper()
	if g := os.Getenv("ZN_REAL_GIT"); g != "" && !strings.Contains(g, "z-nile/bin") {
		return g
	}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if dir == "" || strings.Contains(dir, "z-nile/bin") {
			continue
		}
		cand := filepath.Join(dir, "git")
		if st, err := os.Stat(cand); err == nil && st.Mode().IsRegular() && st.Mode()&0o111 != 0 {
			return cand
		}
	}
	t.Fatalf("could not find real git on PATH=%q", os.Getenv("PATH"))
	return ""
}

func stripWrapperBins(pathEnv string) string {
	var out []string
	for _, dir := range filepath.SplitList(pathEnv) {
		if dir == "" || strings.Contains(dir, "z-nile/bin") {
			continue
		}
		out = append(out, dir)
	}
	return strings.Join(out, string(os.PathListSeparator))
}

func cleanEnv(t *testing.T, home string, extra ...string) []string {
	t.Helper()
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatalf("mkdir home: %v", err)
	}
	globalCfg := filepath.Join(home, ".gitconfig")
	if err := os.WriteFile(globalCfg, []byte("[user]\n\tname = f0743\n\temail = f0743@example.invalid\n[gc]\n\tauto = 0\n[maintenance]\n\tauto = false\n"), 0o644); err != nil {
		t.Fatalf("write gitconfig: %v", err)
	}
	dropPrefixes := []string{
		"HOME=", "XDG_CONFIG_HOME=", "XDG_CACHE_HOME=", "XDG_DATA_HOME=",
		"ZN_", "GIT_DIR=", "GIT_WORK_TREE=", "GIT_COMMON_DIR=", "GIT_INDEX_FILE=",
		"GIT_OBJECT_DIRECTORY=", "GIT_CONFIG_GLOBAL=", "GIT_CONFIG_SYSTEM=", "GIT_CONFIG_NOSYSTEM=",
		"CLAUDE_CODE_SESSION_ID=", "GROK_SESSION_ID=", "KIMI_SESSION_ID=", "KIMI_CODE_SESSION_ID=",
		"ANTIGRAVITY_", "CURSOR_AGENT=", "CLAUDECODE=", "AI_AGENT=",
	}
	var env []string
	for _, kv := range os.Environ() {
		skip := false
		for _, p := range dropPrefixes {
			if strings.HasPrefix(kv, p) {
				skip = true
				break
			}
		}
		if !skip {
			env = append(env, kv)
		}
	}
	env = append(env,
		"HOME="+home,
		"XDG_CONFIG_HOME="+filepath.Join(home, ".config"),
		"XDG_DATA_HOME="+filepath.Join(home, ".local", "share"),
		"GIT_CONFIG_GLOBAL="+globalCfg,
		"GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=f0743",
		"GIT_AUTHOR_EMAIL=f0743@example.invalid",
		"GIT_COMMITTER_NAME=f0743",
		"GIT_COMMITTER_EMAIL=f0743@example.invalid",
		"GOTOOLCHAIN=local",
		"GOTELEMETRY=off",
		"ZN_LIVE=off",
	)
	return append(env, extra...)
}

func runCmd(t *testing.T, bin string, args []string, cwd string, env []string, stdin string) (int, string, string) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Dir = cwd
	cmd.Env = env
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("exec %s %v: %v", bin, args, err)
		}
	}
	return code, out.String(), errb.String()
}

func runGit(t *testing.T, gitBin, dir string, env []string, args ...string) string {
	t.Helper()
	code, out, errb := runCmd(t, gitBin, args, dir, env, "")
	if code != 0 {
		t.Fatalf("git %v in %s failed (%d):\n%s\n%s", args, dir, code, out, errb)
	}
	return strings.TrimSpace(out)
}

func writeFile(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func buildStandaloneZn(t *testing.T, top, checkout, outBin string, env []string) string {
	t.Helper()
	if pre := os.Getenv("F0743_ZN_BIN"); pre != "" {
		return pre
	}
	script := filepath.Join(top, "z-nile", "lib", "znbuild.sh")
	code, out, errb := runCmd(t, "bash", []string{script, "--checkout", checkout, "--out", outBin}, checkout, env, "")
	if code != 0 {
		t.Fatalf("znbuild.sh failed (%d):\n%s\n%s", code, out, errb)
	}
	return outBin
}

func expectedSkills(t *testing.T, top string) map[string]map[string][]byte {
	t.Helper()
	skillsDir := filepath.Join(top, "z-nile", "skills")
	entries, err := os.ReadDir(skillsDir)
	if err != nil {
		t.Fatalf("readdir %s: %v", skillsDir, err)
	}
	want := make(map[string]map[string][]byte)
	for _, ent := range entries {
		if !ent.IsDir() {
			continue
		}
		name := ent.Name()
		dir := filepath.Join(skillsDir, name)
		if _, err := os.Stat(filepath.Join(dir, "SKILL.md")); err != nil {
			continue
		}
		files := make(map[string][]byte)
		err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, werr error) error {
			if werr != nil {
				return werr
			}
			rel, _ := filepath.Rel(dir, p)
			relSlash := filepath.ToSlash(rel)
			if d.IsDir() {
				if relSlash == "lessons" {
					return filepath.SkipDir
				}
				return nil
			}
			if !d.Type().IsRegular() {
				return nil
			}
			b, rerr := os.ReadFile(p)
			if rerr != nil {
				return rerr
			}
			files[relSlash] = b
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", dir, err)
		}
		want[name] = files
	}
	if len(want) == 0 {
		t.Fatalf("no skills found under %s", skillsDir)
	}
	return want
}

func isHex12(s string) bool {
	if len(s) != 12 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

func copyDirFiltered(t *testing.T, src, dst string, skip func(rel string, d fs.DirEntry) bool) {
	t.Helper()
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		rel, _ := filepath.Rel(src, p)
		relSlash := filepath.ToSlash(rel)
		if rel != "." && skip != nil && skip(relSlash, d) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if d.Type()&os.ModeSymlink != 0 {
			link, lerr := os.Readlink(p)
			if lerr != nil {
				return lerr
			}
			return os.Symlink(link, target)
		}
		b, rerr := os.ReadFile(p)
		if rerr != nil {
			return rerr
		}
		info, ierr := d.Info()
		mode := fs.FileMode(0o644)
		if ierr == nil {
			mode = info.Mode().Perm()
		}
		return os.WriteFile(target, b, mode)
	})
	if err != nil {
		t.Fatalf("copy %s -> %s: %v", src, dst, err)
	}
}

func writeFakeGH(t *testing.T, dir, body string) {
	t.Helper()
	writeFile(t, filepath.Join(dir, "gh"), "#!/usr/bin/env bash\nset -euo pipefail\n"+body+"\n", 0o755)
}

func writeFakeCLI(t *testing.T, dir, name string) {
	t.Helper()
	writeFile(t, filepath.Join(dir, name), "#!/usr/bin/env bash\necho 'model-a  Model A'\n", 0o755)
}

func ownedGHBody() string {
	return `case "$*" in
  *"repos/"*) echo '{"permissions":{"push":true,"admin":true},"owner":{"login":"alice","type":"User"}}' ;;
  *" user"*) echo '{"login":"alice"}' ;;
  *) exit 0 ;;
esac`
}

func readJSONMap(t *testing.T, path string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("parse JSON %s: %v\n%s", path, err, raw)
	}
	return m
}

func containsString(list []any, want string) bool {
	for _, item := range list {
		if s, ok := item.(string); ok && s == want {
			return true
		}
	}
	return false
}

func hookCommandPresent(hooks any, matcherSubstr, cmdSubstr string) bool {
	groups, ok := hooks.([]any)
	if !ok {
		return false
	}
	for _, rg := range groups {
		g, ok := rg.(map[string]any)
		if !ok {
			continue
		}
		matcher, _ := g["matcher"].(string)
		if matcherSubstr != "" && !strings.Contains(matcher, matcherSubstr) {
			continue
		}
		hs, ok := g["hooks"].([]any)
		if !ok {
			continue
		}
		for _, rh := range hs {
			h, ok := rh.(map[string]any)
			if !ok {
				continue
			}
			cmd, _ := h["command"].(string)
			if strings.Contains(cmd, cmdSubstr) {
				return true
			}
		}
	}
	return false
}

// TestF0743AC1_InstallEmbedsAndDeploysUserSkills verifies AC1: standalone znbuild.sh embeds skills
// (excluding lessons/, graduated.tsv, legacy-lessons.txt) and non-root `zn install` installs ~/.local/bin/zn
// and all 6 user-level skill roots with .zn-skills.json without creating ~/.cache/zn.
func TestF0743AC1_InstallEmbedsAndDeploysUserSkills(t *testing.T) {
	top := repoTop(t)
	base := freshFixtureDir(t, top, "ac1")
	home := filepath.Join(base, "home")
	cacheDir := filepath.Join(base, "cache")
	buildEnv := cleanEnv(t, home,
		"ZN_CACHE="+cacheDir,
		"PATH="+filepath.Join(home, ".local", "bin")+":"+stripWrapperBins(os.Getenv("PATH")),
	)
	installEnv := cleanEnv(t, home,
		"ZN_CACHE="+cacheDir,
		"PATH="+filepath.Join(home, ".local", "bin")+":/usr/local/bin:/usr/bin:/bin",
	)
	bin := buildStandaloneZn(t, top, top, filepath.Join(base, "zn-standalone"), buildEnv)
	want := expectedSkills(t, top)

	code, out, errb := runCmd(t, bin, []string{"install"}, base, installEnv, "")
	if code != 0 {
		t.Fatalf("zn install failed (%d):\nstdout:\n%s\nstderr:\n%s", code, out, errb)
	}
	installed := filepath.Join(home, ".local", "bin", "zn")
	st, err := os.Stat(installed)
	if err != nil || st.Mode().Perm() != 0o755 {
		t.Fatalf("installed binary %s: err=%v mode=%v (want 0755)", installed, err, st)
	}
	if _, err := os.Stat(filepath.Join(home, ".cache", "zn")); err == nil {
		t.Fatalf("zn install must not create ~/.cache/zn")
	}

	for _, relRoot := range skillRootRels {
		rootDir := filepath.Join(home, filepath.FromSlash(relRoot))
		for _, forbidden := range []string{"graduated.tsv", "legacy-lessons.txt"} {
			if _, err := os.Lstat(filepath.Join(rootDir, forbidden)); err == nil {
				t.Fatalf("%s must not contain %s", rootDir, forbidden)
			}
		}
		for skillName, files := range want {
			if _, err := os.Lstat(filepath.Join(rootDir, skillName, "lessons")); err == nil {
				t.Fatalf("%s/%s must not contain lessons/", rootDir, skillName)
			}
			for relFile, wantBytes := range files {
				gotPath := filepath.Join(rootDir, skillName, filepath.FromSlash(relFile))
				gotBytes, err := os.ReadFile(gotPath)
				if err != nil {
					t.Fatalf("missing installed skill file %s: %v", gotPath, err)
				}
				if !bytes.Equal(gotBytes, wantBytes) {
					t.Fatalf("installed skill file %s differs from embedded source", gotPath)
				}
			}
		}
		manifest := readJSONMap(t, filepath.Join(rootDir, ".zn-skills.json"))
		if v, ok := manifest["version"].(float64); !ok || int(v) != 1 {
			t.Fatalf("%s/.zn-skills.json version=%v, want 1", rootDir, manifest["version"])
		}
		if id, ok := manifest["skills_id"].(string); !ok || !isHex12(id) {
			t.Fatalf("%s/.zn-skills.json skills_id=%v, want 12 lowercase hex", rootDir, manifest["skills_id"])
		}
		if commit, ok := manifest["znile_commit"].(string); !ok || strings.TrimSpace(commit) == "" {
			t.Fatalf("%s/.zn-skills.json missing znile_commit: %v", rootDir, manifest["znile_commit"])
		}
		skillsMap, ok := manifest["skills"].(map[string]any)
		if !ok {
			t.Fatalf("%s/.zn-skills.json missing skills object", rootDir)
		}
		for skillName := range want {
			h, ok := skillsMap[skillName].(string)
			if !ok || !isHex12(h) {
				t.Fatalf("%s/.zn-skills.json skill %s hash=%v, want 12 lowercase hex", rootDir, skillName, skillsMap[skillName])
			}
		}
	}
}

// TestF0743AC2_SkillInstallIdempotentNonDestructiveAndSafe verifies AC2: idempotent re-run,
// unowned custom and colliding skill preservation with warning, retired owned skill cleanup,
// mutated owned skill restore, and symlink refusal.
func TestF0743AC2_SkillInstallIdempotentNonDestructiveAndSafe(t *testing.T) {
	top := repoTop(t)
	base := freshFixtureDir(t, top, "ac2")
	home := filepath.Join(base, "home")
	buildEnv := cleanEnv(t, home,
		"ZN_CACHE="+filepath.Join(base, "cache"),
		"PATH="+filepath.Join(home, ".local", "bin")+":"+stripWrapperBins(os.Getenv("PATH")),
	)
	env := cleanEnv(t, home,
		"ZN_CACHE="+filepath.Join(base, "cache"),
		"PATH="+filepath.Join(home, ".local", "bin")+":/usr/local/bin:/usr/bin:/bin",
	)
	bin := buildStandaloneZn(t, top, top, filepath.Join(base, "zn-standalone"), buildEnv)
	want := expectedSkills(t, top)

	if code, out, errb := runCmd(t, bin, []string{"install"}, base, env, ""); code != 0 {
		t.Fatalf("initial zn install failed (%d):\n%s\n%s", code, out, errb)
	}

	// 1. Idempotency: backdate and re-run both `install` and `install --skills-only`.
	past := time.Unix(1700000000, 0)
	checkSkill := filepath.Join(home, ".claude", "skills", "z-design", "SKILL.md")
	checkManifest := filepath.Join(home, ".claude", "skills", ".zn-skills.json")
	for _, p := range []string{checkSkill, checkManifest} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("expected %s to exist after initial install: %v", p, err)
		}
		if err := os.Chtimes(p, past, past); err != nil {
			t.Fatalf("chtimes %s: %v", p, err)
		}
	}
	for _, args := range [][]string{{"install"}, {"install", "--skills-only"}} {
		if code, out, errb := runCmd(t, bin, args, base, env, ""); code != 0 {
			t.Fatalf("idempotent %v failed (%d):\n%s\n%s", args, code, out, errb)
		}
		for _, p := range []string{checkSkill, checkManifest} {
			st, err := os.Stat(p)
			if err != nil || !st.ModTime().Equal(past) {
				t.Fatalf("%v rewrote %s: mtime=%v want=%v err=%v", args, p, st.ModTime(), past, err)
			}
		}
	}

	// 2. Custom unowned skill preserved; colliding unowned skill preserved with warning;
	// retired owned skill removed; mutated owned skill restored.
	customPath := filepath.Join(home, ".claude", "skills", "my-custom", "SKILL.md")
	writeFile(t, customPath, "custom-keep\n", 0o644)

	collidingPath := filepath.Join(home, ".cursor", "skills", "z-idea", "SKILL.md")
	writeFile(t, collidingPath, "user-owned-z-idea\n", 0o644)
	cursorManifestPath := filepath.Join(home, ".cursor", "skills", ".zn-skills.json")
	cursorManifest := readJSONMap(t, cursorManifestPath)
	delete(cursorManifest["skills"].(map[string]any), "z-idea")
	cursorRaw, _ := json.MarshalIndent(cursorManifest, "", "  ")
	writeFile(t, cursorManifestPath, string(cursorRaw)+"\n", 0o644)

	retiredPath := filepath.Join(home, ".claude", "skills", "z-retired", "SKILL.md")
	writeFile(t, retiredPath, "old-retired\n", 0o644)
	claudeManifest := readJSONMap(t, checkManifest)
	claudeManifest["skills"].(map[string]any)["z-retired"] = "000000000000"
	claudeRaw, _ := json.MarshalIndent(claudeManifest, "", "  ")
	writeFile(t, checkManifest, string(claudeRaw)+"\n", 0o644)

	mutatedPath := filepath.Join(home, ".codex", "skills", "z-design", "SKILL.md")
	writeFile(t, mutatedPath, "stale-content\n", 0o644)

	code, out, errb := runCmd(t, bin, []string{"install", "--skills-only"}, base, env, "")
	if code != 0 {
		t.Fatalf("install --skills-only failed (%d):\n%s\n%s", code, out, errb)
	}
	if b, err := os.ReadFile(customPath); err != nil || string(b) != "custom-keep\n" {
		t.Fatalf("custom skill altered: err=%v body=%q", err, b)
	}
	if b, err := os.ReadFile(collidingPath); err != nil || string(b) != "user-owned-z-idea\n" {
		t.Fatalf("unowned colliding skill overwritten: err=%v body=%q", err, b)
	}
	if !strings.Contains(errb, "z-idea") {
		t.Fatalf("expected stderr warning for unowned colliding z-idea, got %q", errb)
	}
	if _, err := os.Lstat(filepath.Join(home, ".claude", "skills", "z-retired")); !os.IsNotExist(err) {
		t.Fatalf("retired owned skill z-retired was not removed: err=%v", err)
	}
	if b, err := os.ReadFile(mutatedPath); err != nil || !bytes.Equal(b, want["z-design"]["SKILL.md"]) {
		t.Fatalf("mutated owned skill not restored: err=%v", err)
	}

	// 3. Symlink root refused without modifying target.
	outside := filepath.Join(base, "outside")
	writeFile(t, filepath.Join(outside, "keep.txt"), "safe\n", 0o644)
	grokSkills := filepath.Join(home, ".grok", "skills")
	if err := os.RemoveAll(grokSkills); err != nil {
		t.Fatalf("remove grok skills: %v", err)
	}
	if err := os.Symlink(outside, grokSkills); err != nil {
		t.Fatalf("symlink grok skills: %v", err)
	}
	code, _, errb = runCmd(t, bin, []string{"install", "--skills-only"}, base, env, "")
	if code == 0 || !strings.Contains(strings.ToLower(errb), "symlink") && !strings.Contains(strings.ToLower(errb), "symbolic link") {
		t.Fatalf("expected symlink refusal, got code=%d stderr=%q", code, errb)
	}
	if ents, _ := os.ReadDir(outside); len(ents) != 1 || ents[0].Name() != "keep.txt" {
		t.Fatalf("symlink target modified: %v", ents)
	}
}

// TestF0743AC3_SyncAndDoneRefreshUserSkills verifies AC3: `sync` and `done` refresh user-level skills
// when z-nile/ changes or owned skills are missing/stale, and skip rebuild/skill writes on non-z-nile commits.
func TestF0743AC3_SyncAndDoneRefreshUserSkills(t *testing.T) {
	top := repoTop(t)
	gitBin := realGit(t)
	base := freshFixtureDir(t, top, "ac3")
	home := filepath.Join(base, "home")
	stubs := filepath.Join(base, "stubs")
	origin := filepath.Join(base, "origin.git")
	mainRepo := filepath.Join(base, "main-repo")
	other := filepath.Join(base, "other")

	userBinDir := filepath.Join(home, ".local", "bin")
	env := cleanEnv(t, home,
		"ZN_CACHE="+filepath.Join(base, "cache"),
		"PICKMAN_FENCE_SPECS=1",
		"ZN_LIVE=off",
		"PICKMAN_WATCH_NET=off",
		"PATH="+userBinDir+":"+stubs+":"+stripWrapperBins(os.Getenv("PATH")),
	)
	writeFakeGH(t, stubs, `case "${1:-}" in
  auth) exit 0 ;;
  pr)
    case "${2:-}" in
      list) echo '[{"number":1,"state":"OPEN","headRefName":"fixture-raft","baseRefName":"main","url":"https://example.invalid/pr/1","mergeStateStatus":"CLEAN","statusCheckRollup":[{"conclusion":"SUCCESS","status":"COMPLETED"}]}]' ;;
      view) echo '{"number":1,"state":"MERGED","headRefName":"fixture-raft","baseRefName":"main","url":"https://example.invalid/pr/1","mergeStateStatus":"CLEAN","statusCheckRollup":[{"conclusion":"SUCCESS","status":"COMPLETED"}]}' ;;
    esac ;;
esac
exit 0`)

	runGit(t, gitBin, base, env, "init", "--bare", "-q", "-b", "main", origin)
	runGit(t, gitBin, base, env, "clone", "-q", origin, mainRepo)
	runGit(t, gitBin, mainRepo, env, "checkout", "-B", "main")

	// Seed slim fixture repo with zn, z-nile/, pickman/ (keep z-nile/tests/lib rule files needed by Go preflight after c0720).
	copyDirFiltered(t, filepath.Join(top, "z-nile"), filepath.Join(mainRepo, "z-nile"), func(rel string, d fs.DirEntry) bool {
		return (strings.HasPrefix(rel, "tests/") && rel != "tests/lib" && !strings.HasPrefix(rel, "tests/lib/")) || rel == ".cache" || rel == "evals" || rel == "settings.toml" || rel == "go/internal/assets/embedded"
	})
	copyDirFiltered(t, filepath.Join(top, "zn"), filepath.Join(mainRepo, "zn"), nil)
	writeFile(t, filepath.Join(mainRepo, ".gitignore"), ".cache/\n.worktree/\n", 0o644)
	writeFile(t, filepath.Join(mainRepo, "z-nile", "check.sh"), "#!/usr/bin/env bash\nexit 0\n", 0o755)
	writeFile(t, filepath.Join(mainRepo, "z-nile", "projects.toml"), "[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n", 0o644)
	writeFile(t, filepath.Join(mainRepo, "pickman", "check.sh"), "#!/usr/bin/env bash\nexit 0\n", 0o755)
	writeFile(t, filepath.Join(mainRepo, "pickman", "README.md"), "# fixture\n", 0o644)
	for _, root := range []string{".trackers/pickman", ".trackers/z-nile"} {
		for _, sub := range []string{"issues/active", "issues/done", "rafts/active", "rafts/done"} {
			writeFile(t, filepath.Join(mainRepo, root, sub, ".gitkeep"), "", 0o644)
		}
	}
	runGit(t, gitBin, mainRepo, env, "add", "-A")
	runGit(t, gitBin, mainRepo, env, "commit", "-qm", "seed fixture")
	runGit(t, gitBin, mainRepo, env, "push", "-qu", "origin", "main")

	seedBin := buildStandaloneZn(t, top, mainRepo, filepath.Join(base, "zn-seed"), env)
	if code, out, errb := runCmd(t, seedBin, []string{"install"}, mainRepo, env, ""); code != 0 {
		t.Fatalf("seed install failed (%d):\n%s\n%s", code, out, errb)
	}
	installedZn := filepath.Join(userBinDir, "zn")
	claudeIdea := filepath.Join(home, ".claude", "skills", "z-idea", "SKILL.md")
	cursorIdea := filepath.Join(home, ".cursor", "skills", "z-idea", "SKILL.md")

	runGit(t, gitBin, base, env, "clone", "-q", origin, other)

	// 1. Non-z-nile commit -> sync skips rebuild and skill write.
	past := time.Unix(1700000000, 0)
	for _, p := range []string{installedZn, claudeIdea} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("expected %s to exist after seed install: %v", p, err)
		}
		if err := os.Chtimes(p, past, past); err != nil {
			t.Fatalf("chtimes %s: %v", p, err)
		}
	}
	writeFile(t, filepath.Join(other, "pickman", "README.md"), "# fixture v2\n", 0o644)
	runGit(t, gitBin, other, env, "add", "-A")
	runGit(t, gitBin, other, env, "commit", "-qm", "game doc tweak")
	runGit(t, gitBin, other, env, "push", "-q", "origin", "main")

	if code, out, errb := runCmd(t, installedZn, []string{"sync"}, mainRepo, env, ""); code != 0 {
		t.Fatalf("sync after non-z-nile commit failed (%d):\n%s\n%s", code, out, errb)
	}
	for _, p := range []string{installedZn, claudeIdea} {
		st, err := os.Stat(p)
		if err != nil || !st.ModTime().Equal(past) {
			t.Fatalf("non-z-nile sync rewrote %s: mtime=%v want=%v err=%v", p, st.ModTime(), past, err)
		}
	}

	// 2. Deleted owned skill with unchanged commit -> sync restores it.
	if err := os.Remove(claudeIdea); err != nil {
		t.Fatalf("remove %s: %v", claudeIdea, err)
	}
	if code, out, errb := runCmd(t, installedZn, []string{"sync"}, mainRepo, env, ""); code != 0 {
		t.Fatalf("sync after deleted skill failed (%d):\n%s\n%s", code, out, errb)
	}
	if _, err := os.Stat(claudeIdea); err != nil {
		t.Fatalf("sync did not restore deleted owned skill %s: %v", claudeIdea, err)
	}

	// 3. z-nile skill edit pushed to origin/main -> sync rebuilds zn and refreshes skills.
	otherIdea := filepath.Join(other, "z-nile", "skills", "z-idea", "SKILL.md")
	origBytes, err := os.ReadFile(otherIdea)
	if err != nil {
		t.Fatalf("read %s: %v", otherIdea, err)
	}
	markerSync := "f0743-sync-marker"
	writeFile(t, otherIdea, string(origBytes)+"\n"+markerSync+"\n", 0o644)
	runGit(t, gitBin, other, env, "add", "-A")
	runGit(t, gitBin, other, env, "commit", "-qm", "update z-idea skill via sync")
	runGit(t, gitBin, other, env, "push", "-q", "origin", "main")

	if code, out, errb := runCmd(t, installedZn, []string{"sync"}, mainRepo, env, ""); code != 0 {
		t.Fatalf("sync after skill change failed (%d):\n%s\n%s", code, out, errb)
	}
	for _, p := range []string{claudeIdea, cursorIdea} {
		b, err := os.ReadFile(p)
		if err != nil || !strings.Contains(string(b), markerSync) {
			t.Fatalf("sync did not refresh %s with %q (err=%v)", p, markerSync, err)
		}
	}

	// 4. z-nile skill edit delivered through `zn done R0001` -> refreshes skills too.
	runGit(t, gitBin, other, env, "pull", "-q", "origin", "main")
	issueDir := filepath.Join(other, ".trackers", "z-nile", "issues", "active", "f0001")
	raftDir := filepath.Join(other, ".trackers", "z-nile", "rafts", "active", "R0001")
	writeFile(t, filepath.Join(issueDir, "f0001.md"), "---\nid: f0001\ntype: feature\ntitle: Fixture refresh\nslug: fixture-refresh\nraft: R0001\ndepends_on: []\ndesign: ready\napproval: auto\nrisk: easy\nstatus: active-fixture-copper-lynx\n---\n\n# f0001: Fixture refresh\n\n## Problem\n- Refresh skills on done.\n\n## Solution\n- Edit skill.\n\n### Touched modules\n- z-nile/skills/z-idea/SKILL.md\n\n## Acceptance criteria\n- AC1: fixture check passes\n", 0o644)
	writeFile(t, filepath.Join(issueDir, "check.sh"), "#!/usr/bin/env bash\nsource \"$(git -C \"$(dirname \"${BASH_SOURCE[0]}\")\" rev-parse --show-toplevel)/z-nile/lib/ac.sh\"\ncheck \"AC1: fixture check passes\" true\nfinish\n", 0o755)
	writeFile(t, filepath.Join(raftDir, "R0001.md"), "---\nid: R0001\ntype: feature\ntitle: Fixture raft\nslug: fixture-raft\nissues: [f0001]\ndesign: ready\nstatus: active-fixture-copper-lynx\n---\n\n# R0001: Fixture raft\n", 0o644)
	writeFile(t, filepath.Join(raftDir, "check.sh"), "#!/usr/bin/env bash\nsource \"$(git -C \"$(dirname \"${BASH_SOURCE[0]}\")\" rev-parse --show-toplevel)/z-nile/lib/ac.sh\"\ncheck \"RC1: fixture raft passes\" true\nfinish\n", 0o755)
	runGit(t, gitBin, other, env, "add", "-A")
	runGit(t, gitBin, other, env, "commit", "-qm", "tracker: ready R0001")
	runGit(t, gitBin, other, env, "push", "-q", "origin", "main")
	if code, out, errb := runCmd(t, installedZn, []string{"sync"}, mainRepo, env, ""); code != 0 {
		t.Fatalf("sync before done failed (%d):\n%s\n%s", code, out, errb)
	}
	wt := filepath.Join(base, "wt-done")
	runGit(t, gitBin, mainRepo, env, "worktree", "add", "-q", "--detach", wt, "origin/main")
	if code, out, errb := runCmd(t, installedZn, []string{"start", "R0001"}, wt, env, ""); code != 0 {
		t.Fatalf("start R0001 failed (%d):\n%s\n%s", code, out, errb)
	}
	markerDone := "f0743-done-marker"
	wtIdea := filepath.Join(wt, "z-nile", "skills", "z-idea", "SKILL.md")
	curBytes, _ := os.ReadFile(wtIdea)
	writeFile(t, wtIdea, string(curBytes)+"\n"+markerDone+"\n", 0o644)
	runGit(t, gitBin, wt, env, "add", "-A")
	runGit(t, gitBin, wt, env, "commit", "-qm", "update skill via done")
	if code, out, errb := runCmd(t, installedZn, []string{"finish", "f0001"}, wt, env, ""); code != 0 {
		t.Fatalf("finish f0001 failed (%d):\n%s\n%s", code, out, errb)
	}
	// Generate trace.md matching `zn trace R0001` and final-review-001.md.
	tCode, tOut, tErr := runCmd(t, installedZn, []string{"trace", "R0001"}, wt, env, "")
	if tCode != 0 {
		t.Fatalf("trace R0001 failed (%d):\n%s\n%s", tCode, tOut, tErr)
	}
	var traceLines []string
	section := ""
	firstClaim := ""
	for _, line := range strings.Split(tOut, "\n") {
		switch strings.TrimSpace(line) {
		case "## Claims":
			section = "claims"
		case "## Source files":
			section = "sources"
		}
		if section == "claims" && strings.HasSuffix(line, "|  |  |  |") {
			if firstClaim == "" {
				parts := strings.Split(strings.Trim(line, "|"), "|")
				if len(parts) > 0 {
					firstClaim = strings.TrimSpace(parts[0])
					if idx := strings.IndexByte(firstClaim, ' '); idx > 0 {
						firstClaim = firstClaim[:idx]
					}
				}
			}
			line = strings.TrimSuffix(line, "|  |  |  |") + "| .trackers/z-nile/issues/active/f0001/f0001.md:1 | .trackers/z-nile/issues/active/f0001/check.sh:3 | z-nile/skills/z-idea/SKILL.md:1 |"
		} else if section == "sources" && strings.HasSuffix(line, "|  |") && firstClaim != "" {
			line = strings.TrimSuffix(line, "|  |") + "| " + firstClaim + " |"
		}
		traceLines = append(traceLines, line)
	}
	wtRaftDir := filepath.Join(wt, ".trackers", "z-nile", "rafts", "active", "R0001")
	writeFile(t, filepath.Join(wtRaftDir, "trace.md"), strings.Join(traceLines, "\n"), 0o644)
	writeFile(t, filepath.Join(wtRaftDir, "final-review-001.md"), "# Final Review 001\n\nVerdict: approve\n", 0o644)
	runGit(t, gitBin, wt, env, "add", "-A", ".trackers/z-nile/rafts/active/R0001")
	runGit(t, gitBin, wt, env, "commit", "-qm", "R0001: final-review-001")
	runGit(t, gitBin, wt, env, "push", "-q", "origin", "HEAD:R0001/1/f0001")
	if code, out, errb := runCmd(t, installedZn, []string{"done", "R0001"}, wt, env, ""); code != 0 {
		t.Fatalf("done R0001 failed (%d):\n%s\n%s", code, out, errb)
	}
	for _, p := range []string{claudeIdea, cursorIdea} {
		b, err := os.ReadFile(p)
		if err != nil || !strings.Contains(string(b), markerDone) {
			t.Fatalf("done did not refresh %s with %q (err=%v)", p, markerDone, err)
		}
	}
}

func freshFixtureDir(t *testing.T, top, label string) string {
	t.Helper()
	cacheRoot := filepath.Join(top, "z-nile", ".cache")
	if err := os.MkdirAll(cacheRoot, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", cacheRoot, err)
	}
	dir, err := os.MkdirTemp(cacheRoot, "f0743-"+label+"-*")
	if err != nil {
		t.Fatalf("mkdtemp in %s: %v", cacheRoot, err)
	}
	t.Cleanup(func() {
		if !t.Failed() {
			_ = os.RemoveAll(dir)
		}
	})
	return physPath(t, dir)
}

func makeHostRepo(t *testing.T, gitBin, base, name string, env []string) (hostDir, trackerBare string) {
	t.Helper()
	trackerBare = filepath.Join(base, name+"-tracker.git")
	hostDir = filepath.Join(base, name+"-host")
	runGit(t, gitBin, base, env, "init", "--bare", "-q", "-b", "main", trackerBare)
	runGit(t, gitBin, base, env, "init", "-q", "-b", "main", hostDir)
	runGit(t, gitBin, hostDir, env, "remote", "add", "origin", "https://github.com/alice/"+name+".git")
	writeFile(t, filepath.Join(hostDir, "README.md"), "# "+name+"\n", 0o644)
	runGit(t, gitBin, hostDir, env, "add", "README.md")
	runGit(t, gitBin, hostDir, env, "commit", "-qm", "seed host")
	return hostDir, trackerBare
}

// TestF0743AC4_InitWiresHarnessesNonDestructively verifies AC4: `zn init` merges .claude/settings.json,
// .agents/hooks.json (when agy active), and .cursor/hooks.json (when agent active) non-destructively,
// Cursor hook JSON contract works in `zn hook pre-bash`, re-runs are idempotent, and `--models` skips harness files.
func TestF0743AC4_InitWiresHarnessesNonDestructively(t *testing.T) {
	top := repoTop(t)
	gitBin := realGit(t)
	base := freshFixtureDir(t, top, "ac4")
	home := filepath.Join(base, "home")
	allCLIs := filepath.Join(base, "all-clis")
	claudeOnly := filepath.Join(base, "claude-only")
	writeFakeGH(t, allCLIs, ownedGHBody())
	writeFakeCLI(t, allCLIs, "claude")
	writeFakeCLI(t, allCLIs, "agy")
	writeFakeCLI(t, allCLIs, "agent")
	writeFakeGH(t, claudeOnly, ownedGHBody())
	writeFakeCLI(t, claudeOnly, "claude")

	buildEnv := cleanEnv(t, home, "PATH="+stripWrapperBins(os.Getenv("PATH")))
	bin := buildStandaloneZn(t, top, top, filepath.Join(base, "zn-standalone"), buildEnv)
	allEnv := cleanEnv(t, home, "PATH="+allCLIs+":"+stripWrapperBins(os.Getenv("PATH")))
	claudeEnv := cleanEnv(t, home, "PATH="+claudeOnly+":"+filepath.Dir(gitBin)+":/usr/bin:/bin")

	// Host A: all 3 harnesses active with pre-existing custom configs.
	hostA, trackerA := makeHostRepo(t, gitBin, base, "hosta", allEnv)
	writeFile(t, filepath.Join(hostA, ".claude", "settings.json"), `{"permissions":{"allow":["Bash(echo custom:*)"]},"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"echo custom-start"}]}]}}`+"\n", 0o644)
	writeFile(t, filepath.Join(hostA, ".agents", "hooks.json"), `{"custom-group":{"Stop":[{"type":"command","command":"echo custom-stop"}]}}`+"\n", 0o644)
	writeFile(t, filepath.Join(hostA, ".cursor", "hooks.json"), `{"version":1,"hooks":{"afterFileEdit":[{"command":"echo custom-edit"}]}}`+"\n", 0o644)

	if code, out, errb := runCmd(t, bin, []string{"init", trackerA}, hostA, allEnv, ""); code != 0 {
		t.Fatalf("zn init hostA failed (%d):\n%s\n%s", code, out, errb)
	}
	claudeCfg := readJSONMap(t, filepath.Join(hostA, ".claude", "settings.json"))
	perms, ok := claudeCfg["permissions"].(map[string]any)
	if !ok {
		t.Fatalf("missing .claude/settings.json permissions object: %#v", claudeCfg)
	}
	allow, ok := perms["allow"].([]any)
	if !ok {
		t.Fatalf("missing .claude/settings.json permissions.allow array: %#v", perms)
	}
	deny, ok := perms["deny"].([]any)
	if !ok {
		t.Fatalf("missing .claude/settings.json permissions.deny array: %#v", perms)
	}
	if !containsString(allow, "Bash(echo custom:*)") || !containsString(allow, "Bash(zn list:*)") || !containsString(allow, "Bash(zn find:*)") {
		t.Fatalf("unexpected .claude/settings.json allow: %v", allow)
	}
	if containsString(allow, "Bash(zn status:*)") {
		t.Fatalf(".claude/settings.json must not wildcard-allow mutating Bash(zn status:*): %v", allow)
	}
	if !containsString(deny, "Agent(fork)") {
		t.Fatalf("missing Agent(fork) deny: %v", deny)
	}
	hooks, ok := claudeCfg["hooks"].(map[string]any)
	if !ok {
		t.Fatalf("missing .claude/settings.json hooks object: %#v", claudeCfg)
	}
	if !hookCommandPresent(hooks["SessionStart"], "", "echo custom-start") ||
		!hookCommandPresent(hooks["PreToolUse"], "Bash", "zn hook pre-bash") ||
		!hookCommandPresent(hooks["PreToolUse"], "Edit", "zn hook pre-edit") ||
		!hookCommandPresent(hooks["PostToolUse"], "Edit", "zn hook post-edit") ||
		!hookCommandPresent(hooks["SessionEnd"], "", "zn hook session-end") {
		t.Fatalf("unexpected .claude/settings.json hooks: %#v", hooks)
	}

	agentsCfg := readJSONMap(t, filepath.Join(hostA, ".agents", "hooks.json"))
	if _, ok := agentsCfg["custom-group"]; !ok {
		t.Fatalf("custom-group lost from .agents/hooks.json: %#v", agentsCfg)
	}
	agentsRaw, _ := os.ReadFile(filepath.Join(hostA, ".agents", "hooks.json"))
	for _, want := range []string{"zn hook pre-bash", "zn hook pre-edit", "zn hook post-edit", "zn hook post-steps", "zn hook session-end"} {
		if !strings.Contains(string(agentsRaw), want) {
			t.Fatalf(".agents/hooks.json missing %q:\n%s", want, agentsRaw)
		}
	}

	cursorCfg := readJSONMap(t, filepath.Join(hostA, ".cursor", "hooks.json"))
	if v, _ := cursorCfg["version"].(float64); int(v) != 1 {
		t.Fatalf(".cursor/hooks.json version=%v, want 1", cursorCfg["version"])
	}
	cHooks, ok := cursorCfg["hooks"].(map[string]any)
	if !ok {
		t.Fatalf("missing .cursor/hooks.json hooks object: %#v", cursorCfg)
	}
	if _, ok := cHooks["afterFileEdit"]; !ok {
		t.Fatalf("custom afterFileEdit lost from .cursor/hooks.json")
	}
	cursorRaw, _ := os.ReadFile(filepath.Join(hostA, ".cursor", "hooks.json"))
	for _, want := range []string{"beforeShellExecution", "zn hook pre-bash", "zn hook session-end"} {
		if !strings.Contains(string(cursorRaw), want) {
			t.Fatalf(".cursor/hooks.json missing %q:\n%s", want, cursorRaw)
		}
	}

	// Idempotent re-run leaves mtimes unchanged and prints "already set up".
	past := time.Unix(1700000000, 0)
	for _, rel := range []string{".claude/settings.json", ".agents/hooks.json", ".cursor/hooks.json"} {
		if err := os.Chtimes(filepath.Join(hostA, rel), past, past); err != nil {
			t.Fatalf("chtimes %s: %v", rel, err)
		}
	}
	code, out, errb := runCmd(t, bin, []string{"init", trackerA}, hostA, allEnv, "")
	if code != 0 || !strings.Contains(out, "already set up") {
		t.Fatalf("idempotent zn init failed: code=%d out=%q err=%q", code, out, errb)
	}
	for _, rel := range []string{".claude/settings.json", ".agents/hooks.json", ".cursor/hooks.json"} {
		st, err := os.Stat(filepath.Join(hostA, rel))
		if err != nil || !st.ModTime().Equal(past) {
			t.Fatalf("second zn init rewrote %s: mtime=%v want=%v err=%v", rel, st.ModTime(), past, err)
		}
	}

	if _, err := os.Lstat(filepath.Join(hostA, ".agents", "skills.json")); !os.IsNotExist(err) {
		t.Fatalf("hostA with no local skills or existing manifest must not create .agents/skills.json (err=%v)", err)
	}

	// Host A2: existing .agents/skills.json plus local skills/<name>/SKILL.md merges non-destructively.
	hostA2, trackerA2 := makeHostRepo(t, gitBin, base, "hosta2", allEnv)
	writeFile(t, filepath.Join(hostA2, "skills", "local-skill", "SKILL.md"), "# local\n", 0o644)
	writeFile(t, filepath.Join(hostA2, ".agents", "skills.json"), `{"entries":[{"path":"custom/skills"}]}`+"\n", 0o644)
	if code, out, errb := runCmd(t, bin, []string{"init", trackerA2}, hostA2, allEnv, ""); code != 0 {
		t.Fatalf("zn init hostA2 failed (%d):\n%s\n%s", code, out, errb)
	}
	skillsManifest := readJSONMap(t, filepath.Join(hostA2, ".agents", "skills.json"))
	entries, ok := skillsManifest["entries"].([]any)
	if !ok {
		t.Fatalf(".agents/skills.json missing entries array: %#v", skillsManifest)
	}
	var gotPaths []string
	for _, e := range entries {
		if m, ok := e.(map[string]any); ok {
			if p, ok := m["path"].(string); ok {
				gotPaths = append(gotPaths, p)
			}
		}
	}
	if len(gotPaths) != 2 || !slices.Contains(gotPaths, "custom/skills") || !slices.Contains(gotPaths, "skills") {
		t.Fatalf(".agents/skills.json did not preserve custom/skills and add exact skills entry (want 2 entries): %v", gotPaths)
	}

	// Claude regression: payload carrying hook_event_name alongside tool_name/tool_input must still stay HarnessClaude (exit 2 + stderr).
	clCode, clOut, clErr := runCmd(t, bin, []string{"hook", "pre-bash"}, hostA, allEnv, `{"hook_event_name":"PreToolUse","tool_name":"Bash","tool_input":{"command":"while true; do sleep 1; done"},"cwd":"`+hostA+`"}`)
	if clCode != 2 || clOut != "" || !strings.Contains(clErr, "refused by z-nile") {
		t.Fatalf("claude hook_event_name regression: code=%d out=%q err=%q (want exit 2, empty stdout, stderr refusal)", clCode, clOut, clErr)
	}

	// Cursor hook protocol through `zn hook pre-bash`.
	allowCode, allowOut, allowErr := runCmd(t, bin, []string{"hook", "pre-bash"}, hostA, allEnv, `{"hook_event_name":"beforeShellExecution","command":"echo hi","cwd":"`+hostA+`"}`)
	if allowCode != 0 || !strings.Contains(allowOut, `"permission":"allow"`) {
		t.Fatalf("cursor allow failed: code=%d out=%q err=%q", allowCode, allowOut, allowErr)
	}
	denyCode, denyOut, denyErr := runCmd(t, bin, []string{"hook", "pre-bash"}, hostA, allEnv, `{"hook_event_name":"beforeShellExecution","command":"while true; do sleep 1; done","cwd":"`+hostA+`"}`)
	if denyCode != 0 || !strings.Contains(denyOut, `"permission":"deny"`) || !strings.Contains(denyOut, `"agent_message"`) {
		t.Fatalf("cursor deny failed: code=%d out=%q err=%q", denyCode, denyOut, denyErr)
	}

	// Host B: only claude active -> .agents/ and .cursor/ are NOT created.
	hostB, trackerB := makeHostRepo(t, gitBin, base, "hostb", claudeEnv)
	if code, out, errb := runCmd(t, bin, []string{"init", trackerB}, hostB, claudeEnv, ""); code != 0 {
		t.Fatalf("zn init hostB failed (%d):\n%s\n%s", code, out, errb)
	}
	if _, err := os.Stat(filepath.Join(hostB, ".claude", "settings.json")); err != nil {
		t.Fatalf("missing .claude/settings.json in hostB: %v", err)
	}
	for _, rel := range []string{".agents", ".cursor"} {
		if _, err := os.Lstat(filepath.Join(hostB, rel)); !os.IsNotExist(err) {
			t.Fatalf("hostB should not have created %s (err=%v)", rel, err)
		}
	}

	// Host C: `zn init --models` leaves harness files untouched (tested via PTY).
	hostC := filepath.Join(base, "hostc")
	runGit(t, gitBin, base, allEnv, "init", "-q", "-b", "main", hostC)
	ptyCode, ptyOut, ptyErr := runCmd(t, "python3", []string{"-c", `
import fcntl, os, pty, select, subprocess, sys, termios, time
m, s = pty.openpty()
def setup():
    os.setsid()
    fcntl.ioctl(s, termios.TIOCSCTTY, 0)
p = subprocess.Popen(sys.argv[1:], stdin=s, stdout=s, stderr=s, preexec_fn=setup, close_fds=True)
os.close(s)
out = bytearray()
deadline = time.monotonic() + 15.0
last = time.monotonic()
sent = 0
while time.monotonic() < deadline:
    r, _, _ = select.select([m], [], [], 0.08)
    if r:
        try:
            d = os.read(m, 4096)
            if not d: break
            out.extend(d); last = time.monotonic()
        except OSError: break
    elif p.poll() is not None: break
    elif out and time.monotonic() - last >= 0.08 and sent < 10:
        try: os.write(m, b"\n"); sent += 1; last = time.monotonic()
        except OSError: break
p.wait(timeout=3); os.close(m)
sys.stdout.buffer.write(bytes(out)); sys.exit(p.returncode or 0)
`, bin, "init", "--models"}, hostC, allEnv, "")
	if ptyCode != 0 {
		t.Fatalf("zn init --models failed (%d):\n%s\n%s", ptyCode, ptyOut, ptyErr)
	}
	for _, rel := range []string{".claude", ".agents", ".cursor"} {
		if _, err := os.Lstat(filepath.Join(hostC, rel)); !os.IsNotExist(err) {
			t.Fatalf("zn init --models must not create %s (err=%v)", rel, err)
		}
	}
}

// TestF0743AC5_InitExcludeDefaultAndTrackHarnessOptIn verifies AC5: default .git/info/exclude
// entries, HEAD unchanged, tracked files not excluded, vendored .claude/skills/* and scripts/hooks
// preserved, `--track-harness` opt-in, and symlink refusal.
func TestF0743AC5_InitExcludeDefaultAndTrackHarnessOptIn(t *testing.T) {
	top := repoTop(t)
	gitBin := realGit(t)
	base := freshFixtureDir(t, top, "ac5")
	home := filepath.Join(base, "home")
	allCLIs := filepath.Join(base, "all-clis")
	writeFakeGH(t, allCLIs, ownedGHBody())
	writeFakeCLI(t, allCLIs, "claude")
	writeFakeCLI(t, allCLIs, "agy")
	writeFakeCLI(t, allCLIs, "agent")

	buildEnv := cleanEnv(t, home, "PATH="+stripWrapperBins(os.Getenv("PATH")))
	bin := buildStandaloneZn(t, top, top, filepath.Join(base, "zn-standalone"), buildEnv)
	env := cleanEnv(t, home, "PATH="+allCLIs+":"+stripWrapperBins(os.Getenv("PATH")))

	// 1. Default: generated harness files listed in .git/info/exclude, status clean, HEAD unchanged.
	host1, tracker1 := makeHostRepo(t, gitBin, base, "host1", env)
	head1 := runGit(t, gitBin, host1, env, "rev-parse", "HEAD")
	if code, out, errb := runCmd(t, bin, []string{"init", tracker1}, host1, env, ""); code != 0 {
		t.Fatalf("zn init host1 failed (%d):\n%s\n%s", code, out, errb)
	}
	if gotHead := runGit(t, gitBin, host1, env, "rev-parse", "HEAD"); gotHead != head1 {
		t.Fatalf("zn init moved HEAD from %s to %s", head1, gotHead)
	}
	if st := runGit(t, gitBin, host1, env, "status", "--porcelain"); st != "" {
		t.Fatalf("host1 status not clean after default init:\n%s", st)
	}
	excl1, err := os.ReadFile(filepath.Join(host1, ".git", "info", "exclude"))
	if err != nil {
		t.Fatalf("read exclude: %v", err)
	}
	for _, want := range []string{".claude/settings.json", ".agents/hooks.json", ".cursor/hooks.json"} {
		if strings.Count(string(excl1), want) != 1 {
			t.Fatalf("expected %q once in .git/info/exclude, got:\n%s", want, excl1)
		}
	}

	// 2. Vendored repo: committed .claude/skills symlink and scripts/hooks/*.sh preserved; tracked settings not excluded.
	host2, tracker2 := makeHostRepo(t, gitBin, base, "host2", env)
	writeFile(t, filepath.Join(host2, "scripts", "hooks", "pre-bash.sh"), "#!/bin/sh\nexit 0\n", 0o755)
	writeFile(t, filepath.Join(host2, "z-nile", "skills", "z-idea", "SKILL.md"), "# vendored z-idea\n", 0o644)
	if err := os.MkdirAll(filepath.Join(host2, ".claude", "skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../../z-nile/skills/z-idea", filepath.Join(host2, ".claude", "skills", "z-idea")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(host2, ".claude", "settings.json"), `{"hooks":{"PreToolUse":[{"matcher":"Bash|Monitor","hooks":[{"type":"command","command":"\"$CLAUDE_PROJECT_DIR\"/scripts/hooks/pre-bash.sh","timeout":10}]}]}}`+"\n", 0o644)
	runGit(t, gitBin, host2, env, "add", "-A")
	runGit(t, gitBin, host2, env, "commit", "-qm", "seed vendored")
	if code, out, errb := runCmd(t, bin, []string{"init", tracker2}, host2, env, ""); code != 0 {
		t.Fatalf("zn init host2 failed (%d):\n%s\n%s", code, out, errb)
	}
	linkTarget, err := os.Readlink(filepath.Join(host2, ".claude", "skills", "z-idea"))
	if err != nil || linkTarget != "../../z-nile/skills/z-idea" {
		t.Fatalf("vendored .claude/skills/z-idea link altered: target=%q err=%v", linkTarget, err)
	}
	settings2, _ := os.ReadFile(filepath.Join(host2, ".claude", "settings.json"))
	if !strings.Contains(string(settings2), "scripts/hooks/pre-bash.sh") || strings.Contains(string(settings2), "zn hook pre-bash") {
		t.Fatalf("vendored scripts/hooks/pre-bash.sh not preserved or duplicated:\n%s", settings2)
	}
	excl2, _ := os.ReadFile(filepath.Join(host2, ".git", "info", "exclude"))
	if strings.Contains(string(excl2), ".claude/settings.json") {
		t.Fatalf("tracked .claude/settings.json should not be added to .git/info/exclude:\n%s", excl2)
	}

	// 3. --track-harness opt-in: files NOT excluded and HEAD unchanged.
	host3, tracker3 := makeHostRepo(t, gitBin, base, "host3", env)
	head3 := runGit(t, gitBin, host3, env, "rev-parse", "HEAD")
	if code, out, errb := runCmd(t, bin, []string{"init", "--track-harness", tracker3}, host3, env, ""); code != 0 {
		t.Fatalf("zn init --track-harness failed (%d):\n%s\n%s", code, out, errb)
	}
	if gotHead := runGit(t, gitBin, host3, env, "rev-parse", "HEAD"); gotHead != head3 {
		t.Fatalf("--track-harness moved HEAD from %s to %s", head3, gotHead)
	}
	excl3, _ := os.ReadFile(filepath.Join(host3, ".git", "info", "exclude"))
	for _, path := range []string{".claude/settings.json", ".agents/hooks.json", ".cursor/hooks.json"} {
		if strings.Contains(string(excl3), path) {
			t.Fatalf("--track-harness must not exclude %s:\n%s", path, excl3)
		}
	}
	st3 := runGit(t, gitBin, host3, env, "status", "--porcelain")
	if !strings.Contains(st3, ".claude/") {
		t.Fatalf("expected harness files untracked with --track-harness, got status:\n%s", st3)
	}

	// 4. Symlink at .claude/settings.json refused.
	host4, tracker4 := makeHostRepo(t, gitBin, base, "host4", env)
	targetFile := filepath.Join(base, "keep-settings.json")
	writeFile(t, targetFile, `{"keep":true}`+"\n", 0o644)
	if err := os.MkdirAll(filepath.Join(host4, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(targetFile, filepath.Join(host4, ".claude", "settings.json")); err != nil {
		t.Fatal(err)
	}
	code, _, errb := runCmd(t, bin, []string{"init", tracker4}, host4, env, "")
	if code == 0 || (!strings.Contains(strings.ToLower(errb), "symlink") && !strings.Contains(strings.ToLower(errb), "symbolic link")) {
		t.Fatalf("expected symlink refusal on .claude/settings.json, got code=%d stderr=%q", code, errb)
	}
	if b, _ := os.ReadFile(targetFile); string(b) != "{\"keep\":true}\n" {
		t.Fatalf("symlink target file modified: %q", b)
	}
}
