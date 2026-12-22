package c0485_acceptance_test

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	if top := strings.TrimSpace(os.Getenv("C0485_TOP")); top != "" {
		return top
	}
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func readFile(t *testing.T, root, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(data)
}

var (
	dotZnTokenRe = regexp.MustCompile(`(?:^|[^A-Za-z0-9_./-])\./zn(?:$|[^A-Za-z0-9_/-])`)
	worktreeNote = regexp.MustCompile(`(?is)\./zn.{0,120}(?:feature worktree|unmerged).{0,120}(?:unmerged|tested|edits)`)
	allowProseRe = regexp.MustCompile(
		`(?i)` +
			`Bash\(\./zn [^\)]*\)|` +
			`root ` + "`?" + `\./zn` + "`?" + ` (?:script|shim|launcher)|` +
			`typing ` + "`?" + `\./zn` + "`?" + ` inside a z-nile feature worktree|` +
			`falling back to the ` + "`?" + `\./zn` + "`?" + ` (?:script|shim|launcher)|` +
			`fallback to ` + "`?" + `\./zn` + "`?" + ` (?:script|shim|launcher)|` +
			`(?:migrated from|instead of) (?:` + "`" + `\./zn` + "`" + `|\./zn(?:\s+to\b|[.,;)]|$))`,
	)
	tomlProjectNameRe = regexp.MustCompile(`^\s*name\s*=\s*"([^"]+)"\s*$`)
	coreAllowSubs     = []string{
		"list",
		"find",
		"members",
		"check",
		"metrics",
		"worktree",
		"worktree-prune",
		"run",
	}
)

// TestC0485AC1_SettingsAndRootShim verifies that .claude/settings.json retains
// all 8 core Bash(./zn <sub>:*) entries, pairs a bare Bash(zn <sub>:*) twin
// with every Bash(./zn <sub>:*) entry, and keeps the root ./zn script executable.
func TestC0485AC1_SettingsAndRootShim(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)

	info, err := os.Stat(filepath.Join(root, "zn"))
	if err != nil {
		t.Fatalf("root ./zn missing: %v", err)
	}
	if info.Mode()&0o111 == 0 {
		t.Fatalf("root ./zn is not executable (mode %v)", info.Mode())
	}

	var cfg struct {
		Permissions struct {
			Allow []string `json:"allow"`
		} `json:"permissions"`
	}
	raw := readFile(t, root, ".claude/settings.json")
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		t.Fatalf("parse .claude/settings.json: %v", err)
	}
	allowed := make(map[string]bool, len(cfg.Permissions.Allow))
	for _, entry := range cfg.Permissions.Allow {
		allowed[entry] = true
	}

	for _, sub := range coreAllowSubs {
		dotEntry := "Bash(./zn " + sub + ":*)"
		bareEntry := "Bash(zn " + sub + ":*)"
		if !allowed[dotEntry] {
			t.Errorf(".claude/settings.json dropped core entry %q", dotEntry)
		}
		if !allowed[bareEntry] {
			t.Errorf(".claude/settings.json is missing bare twin %q", bareEntry)
		}
	}

	for _, entry := range cfg.Permissions.Allow {
		if !strings.HasPrefix(entry, "Bash(./zn ") {
			continue
		}
		twin := "Bash(zn " + strings.TrimPrefix(entry, "Bash(./zn ")
		if !allowed[twin] {
			t.Errorf(".claude/settings.json has %q without matching bare twin %q", entry, twin)
		}
	}
}

func loadProjectHomes(t *testing.T, root string) []string {
	t.Helper()
	text := readFile(t, root, "z-nile/projects.toml")
	var homes []string
	inProject := false
	for _, rawLine := range strings.Split(text, "\n") {
		line := strings.TrimSpace(rawLine)
		if strings.HasPrefix(line, "#") || line == "" {
			continue
		}
		if line == "[[project]]" {
			inProject = true
			continue
		}
		if strings.HasPrefix(line, "[") {
			inProject = false
			continue
		}
		if inProject {
			if m := tomlProjectNameRe.FindStringSubmatch(line); m != nil {
				if m[1] != "z-nile" {
					homes = append(homes, m[1])
				}
				inProject = false
			}
		}
	}
	if len(homes) == 0 {
		t.Fatalf("z-nile/projects.toml listed no non-z-nile projects")
	}
	sort.Strings(homes)
	return homes
}

func collectLiveFiles(t *testing.T, root string) []string {
	t.Helper()
	files := []string{"AGENTS.md"}
	seen := map[string]bool{"AGENTS.md": true}
	add := func(rel string) {
		rel = filepath.ToSlash(rel)
		if !seen[rel] {
			seen[rel] = true
			files = append(files, rel)
		}
	}
	addGlob := func(pattern string) {
		matches, err := filepath.Glob(filepath.Join(root, filepath.FromSlash(pattern)))
		if err != nil {
			t.Fatalf("glob %s: %v", pattern, err)
		}
		for _, m := range matches {
			rel, err := filepath.Rel(root, m)
			if err != nil {
				t.Fatalf("rel %s: %v", m, err)
			}
			add(rel)
		}
	}

	templatesRoot := filepath.Join(root, "z-nile", "templates")
	if err := filepath.WalkDir(templatesRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		add(rel)
		return nil
	}); err != nil {
		t.Fatalf("walk z-nile/templates: %v", err)
	}

	addGlob("z-nile/skills/*/SKILL.md")
	addGlob("z-nile/skills/z-design/checklists/*.md")
	for _, home := range loadProjectHomes(t, root) {
		addGlob(home + "/skills/*/SKILL.md")
	}
	sort.Strings(files)
	return files
}

// TestC0485AC2_BareZnInvocationsAndMirror verifies that AGENTS.md, live skills
// (z-nile plus every project registered in z-nile/projects.toml), and every file
// under z-nile/templates/ invoke bare zn instead of ./zn (masking only explicit
// prose occurrences about the root ./zn shim, legacy Bash(./zn ...) entries, or
// feature-worktree testing), and that the embedded z-work.md copy matches
// z-nile/skills/z-work/SKILL.md.
func TestC0485AC2_BareZnInvocationsAndMirror(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)

	for _, rel := range collectLiveFiles(t, root) {
		content := readFile(t, root, rel)
		for i, line := range strings.Split(content, "\n") {
			if !dotZnTokenRe.MatchString(line) {
				continue
			}
			stripped := allowProseRe.ReplaceAllString(line, " ")
			if !dotZnTokenRe.MatchString(stripped) {
				continue
			}
			t.Errorf("%s:%d still invokes ./zn: %s", rel, i+1, strings.TrimSpace(line))
		}
	}

	liveWork, err := os.ReadFile(filepath.Join(root, "z-nile/skills/z-work/SKILL.md"))
	if err != nil {
		t.Fatalf("read z-work SKILL.md: %v", err)
	}
	mirrorWork, err := os.ReadFile(filepath.Join(root, "z-nile/go/internal/cmd/work/z-work.md"))
	if err != nil {
		t.Fatalf("read z-work.md mirror: %v", err)
	}
	if !bytes.Equal(liveWork, mirrorWork) {
		t.Errorf("z-nile/go/internal/cmd/work/z-work.md differs from z-nile/skills/z-work/SKILL.md")
	}
}

// TestC0485AC3_WorktreeUnmergedNote verifies that AGENTS.md and z-nile's core
// workflow skills explain that typing ./zn inside a z-nile feature worktree
// runs that worktree's unmerged edits for testing.
func TestC0485AC3_WorktreeUnmergedNote(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)

	targets := []string{
		"AGENTS.md",
		"z-nile/skills/zz-rules/SKILL.md",
		"z-nile/skills/zz-execute/SKILL.md",
		"z-nile/skills/zz-test/SKILL.md",
	}
	for _, rel := range targets {
		text := readFile(t, root, rel)
		if !worktreeNote.MatchString(text) {
			t.Errorf("%s is missing the note stating that ./zn inside a z-nile feature worktree runs that worktree's unmerged edits", rel)
		}
	}
}

// TestC0485AC4_HookFallbacksAndLessonsBoundary verifies the Q2 Option C
// boundary: scripts/hooks/*.sh retain internal $top/zn or $proj/zn fallback
// paths, and historical lessons/ and graduated.tsv remain in place.
func TestC0485AC4_HookFallbacksAndLessonsBoundary(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)

	topHooks := []string{
		"scripts/hooks/post-edit.sh",
		"scripts/hooks/post-steps.sh",
		"scripts/hooks/pre-bash.sh",
		"scripts/hooks/session-end.sh",
	}
	for _, rel := range topHooks {
		text := readFile(t, root, rel)
		if !strings.Contains(text, `zn="$top/zn"`) {
			t.Errorf("%s lost its internal zn=\"$top/zn\" fallback", rel)
		}
	}
	tmpHook := readFile(t, root, "scripts/hooks/session-tmp.sh")
	if !strings.Contains(tmpHook, `zn="$proj/zn"`) {
		t.Errorf("scripts/hooks/session-tmp.sh lost its internal zn=\"$proj/zn\" path")
	}

	graduated := readFile(t, root, "z-nile/skills/graduated.tsv")
	if strings.TrimSpace(graduated) == "" {
		t.Errorf("z-nile/skills/graduated.tsv is empty")
	}
	lessons, err := filepath.Glob(filepath.Join(root, "z-nile/skills/*/lessons/*.md"))
	if err != nil {
		t.Fatalf("glob lessons: %v", err)
	}
	if len(lessons) == 0 {
		t.Errorf("no historical lesson files found under z-nile/skills/*/lessons/")
	}
}
