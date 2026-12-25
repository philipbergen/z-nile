package harness

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"znile/internal/gitx"
)

func sampleSkills() map[string][]byte {
	return map[string][]byte{
		"z-design/SKILL.md":              []byte("# z-design\n"),
		"z-design/checklists/feature.md": []byte("- check\n"),
		"z-idea/SKILL.md":                []byte("# z-idea\n"),
	}
}

func TestBuildSkillSetValidAndRejects(t *testing.T) {
	t.Parallel()
	set, err := BuildSkillSet(sampleSkills())
	if err != nil {
		t.Fatalf("BuildSkillSet: %v", err)
	}
	if len(set.ID) != 12 || strings.Trim(set.ID, "0123456789abcdef") != "" {
		t.Fatalf("ID=%q, want 12 lowercase hex", set.ID)
	}
	if len(set.BySkill) != 2 || len(set.Hashes) != 2 {
		t.Fatalf("unexpected skill count: %d / %d", len(set.BySkill), len(set.Hashes))
	}
	badSets := map[string]map[string][]byte{
		"empty":          {},
		"abs":            {"/z-idea/SKILL.md": []byte("x")},
		"dotdot":         {"../z-idea/SKILL.md": []byte("x")},
		"backslash":      {`z-idea\SKILL.md`: []byte("x")},
		"top-level":      {"SKILL.md": []byte("x")},
		"graduated":      {"graduated.tsv": []byte("x")},
		"legacy-lessons": {"legacy-lessons.txt": []byte("x")},
		"lessons-dir":    {"z-idea/SKILL.md": []byte("x"), "z-idea/lessons/foo.md": []byte("y")},
		"missing-skill":  {"z-idea/notes.md": []byte("x")},
		"temp-prefix":    {".zn-tmp-1/SKILL.md": []byte("x")},
	}
	for name, files := range badSets {
		if _, err := BuildSkillSet(files); err == nil {
			t.Errorf("%s: expected error, got nil", name)
		}
	}
}

func TestPlanSkillSync(t *testing.T) {
	t.Parallel()
	want, err := BuildSkillSet(sampleSkills())
	if err != nil {
		t.Fatal(err)
	}
	// Initial install into empty root.
	p1 := PlanSkillSync(nil, nil, nil, want, "abc123456789")
	if !slices.Equal(p1.Install, []string{"z-design", "z-idea"}) || !p1.WriteManifest || len(p1.WarnUnowned) != 0 {
		t.Fatalf("initial plan: %+v", p1)
	}
	// Identical on-disk state and manifest -> zero writes.
	onDisk := map[string]map[string][]byte{
		"z-design": want.BySkill["z-design"],
		"z-idea":   want.BySkill["z-idea"],
	}
	present := map[string]bool{"z-design": true, "z-idea": true}
	p2 := PlanSkillSync(&p1.Manifest, onDisk, present, want, "abc123456789")
	if len(p2.Install) != 0 || len(p2.Remove) != 0 || p2.WriteManifest || len(p2.SkipOwned) != 2 {
		t.Fatalf("idempotent plan: %+v", p2)
	}
	// Commit change alone updates manifest without rewriting skills.
	p3 := PlanSkillSync(&p1.Manifest, onDisk, present, want, "def987654321")
	if len(p3.Install) != 0 || !p3.WriteManifest {
		t.Fatalf("commit-only plan: %+v", p3)
	}
	// Colliding unowned skill warned, retired owned skill removed, mutated owned skill reinstalled.
	existing := &SkillManifest{
		Version:     ManifestVersion,
		SkillsID:    "000000000000",
		ZnileCommit: "abc123456789",
		Skills: map[string]string{
			"z-design":  want.Hashes["z-design"],
			"z-retired": "111111111111",
		},
	}
	mutatedDisk := map[string]map[string][]byte{
		"z-design":  {"SKILL.md": []byte("stale")},
		"z-idea":    {"SKILL.md": []byte("user")},
		"z-retired": {"SKILL.md": []byte("old")},
	}
	presentMut := map[string]bool{"z-design": true, "z-idea": true, "z-retired": true}
	p4 := PlanSkillSync(existing, mutatedDisk, presentMut, want, "abc123456789")
	if !slices.Equal(p4.Install, []string{"z-design"}) ||
		!slices.Equal(p4.WarnUnowned, []string{"z-idea"}) ||
		!slices.Equal(p4.Remove, []string{"z-retired"}) ||
		!p4.WriteManifest {
		t.Fatalf("reconcile plan: %+v", p4)
	}
	if _, ok := p4.Manifest.Skills["z-idea"]; ok {
		t.Fatalf("unowned colliding z-idea must not be claimed in manifest")
	}
}

func TestApplyUserSkillsPreflightAndCleanup(t *testing.T) {
	t.Parallel()
	// 1. All-or-nothing refusal when a later root's parent dir is a symlink.
	base := t.TempDir()
	home := filepath.Join(base, "home")
	outside := filepath.Join(base, "outside")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(home, ".grok")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ApplyUserSkills(home, sampleSkills(), "111111111111", nil); err == nil || !strings.Contains(strings.ToLower(err.Error()), "symbolic link") {
		t.Fatalf("expected parent symlink refusal, got %v", err)
	}
	if _, err := os.Lstat(filepath.Join(home, ".claude", "skills")); !os.IsNotExist(err) {
		t.Fatalf("preflight failed on .grok, yet .claude/skills was created (err=%v)", err)
	}

	// 2. Fence callback refusal writes nothing.
	home2 := filepath.Join(base, "home2")
	if _, _, err := ApplyUserSkills(home2, sampleSkills(), "111111111111", func(string) bool { return false }); err == nil || !strings.Contains(err.Error(), "fence") {
		t.Fatalf("expected fence refusal, got %v", err)
	}
	if _, err := os.Lstat(filepath.Join(home2, ".claude")); !os.IsNotExist(err) {
		t.Fatalf("fence refusal wrote .claude: err=%v", err)
	}

	// 3. Stale .zn-tmp-* and .zn-old-* dirs are ignored during scan and cleaned up during apply.
	staleTmp := filepath.Join(home2, ".claude", "skills", ".zn-tmp-leftover")
	staleOld := filepath.Join(home2, ".claude", "skills", ".zn-old-leftover")
	for _, d := range []string{staleTmp, staleOld} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	commit := "0123456789abcdef0123456789abcdef01234567"
	if _, _, err := ApplyUserSkills(home2, sampleSkills(), commit, nil); err != nil {
		t.Fatalf("ApplyUserSkills: %v", err)
	}
	for _, d := range []string{staleTmp, staleOld} {
		if _, err := os.Lstat(d); !os.IsNotExist(err) {
			t.Fatalf("stale dir %s was not cleaned up (err=%v)", d, err)
		}
	}
	if !UserSkillsCurrent(home2, commit) {
		t.Fatal("UserSkillsCurrent = false right after install")
	}
	if !UserSkillsCurrent(home2, commit[:12]) {
		t.Fatal("UserSkillsCurrent = false for matching 12-hex prefix")
	}
	if UserSkillsCurrent(home2, "ffffffffffff") {
		t.Fatal("UserSkillsCurrent = true for mismatched commit")
	}

	// 4. Deleting a skill SKILL.md makes UserSkillsCurrent return false.
	if err := os.Remove(filepath.Join(home2, ".codex", "skills", "z-idea", "SKILL.md")); err != nil {
		t.Fatal(err)
	}
	if UserSkillsCurrent(home2, commit) {
		t.Fatal("UserSkillsCurrent = true after SKILL.md deletion")
	}

	// 5. Corrupt manifest refuses naming the path.
	home3 := filepath.Join(base, "home3")
	corruptPath := filepath.Join(home3, ".claude", "skills", ManifestFileName)
	if err := os.MkdirAll(filepath.Dir(corruptPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(corruptPath, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ApplyUserSkills(home3, sampleSkills(), commit, nil); err == nil || !strings.Contains(err.Error(), corruptPath) {
		t.Fatalf("expected corrupt manifest refusal naming path, got %v", err)
	}
}

func TestSkillManifestValidationAndTraversalRefusal(t *testing.T) {
	t.Parallel()
	commit := "0123456789abcdef0123456789abcdef01234567"
	badKeys := []string{"..", ".", "", "a/b", "../../outside", ManifestFileName, ".zn-tmp-x", ".zn-old-y"}
	for _, key := range badKeys {
		base := t.TempDir()
		home := filepath.Join(base, "home")
		victim := filepath.Join(base, "outside")
		if err := os.MkdirAll(victim, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(victim, "keep.txt"), []byte("keep"), 0o644); err != nil {
			t.Fatal(err)
		}
		mPath := filepath.Join(home, ".grok", "skills", ManifestFileName)
		if err := os.MkdirAll(filepath.Dir(mPath), 0o755); err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(SkillManifest{
			Version:     ManifestVersion,
			SkillsID:    "000000000000",
			ZnileCommit: commit,
			Skills:      map[string]string{key: "000000000000"},
		})
		if err := os.WriteFile(mPath, raw, 0o644); err != nil {
			t.Fatal(err)
		}
		if _, _, err := ApplyUserSkills(home, sampleSkills(), commit, nil); err == nil || !strings.Contains(err.Error(), mPath) {
			t.Fatalf("key %q: expected manifest refusal naming %s, got %v", key, mPath, err)
		}
		if _, err := os.Lstat(filepath.Join(home, ".claude", "skills")); !os.IsNotExist(err) {
			t.Fatalf("key %q: preflight failed on .grok yet .claude/skills was created", key)
		}
		if _, err := os.Stat(filepath.Join(victim, "keep.txt")); err != nil {
			t.Fatalf("key %q: victim file was affected: %v", key, err)
		}
		if UserSkillsCurrent(home, commit) {
			t.Fatalf("key %q: UserSkillsCurrent returned true for invalid manifest key", key)
		}
	}

	// Unsupported version and missing skills map refuse without overwriting manifest.
	for _, tc := range []struct {
		name string
		body string
	}{
		{"version-0", `{"skills":{"z-idea":"111111111111"}}`},
		{"version-2", `{"version":2,"skills_id":"000000000000","znile_commit":"` + commit + `","skills":{"z-idea":"111111111111"}}`},
		{"missing-skills", `{"version":1,"skills_id":"000000000000","znile_commit":"` + commit + `"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			home := filepath.Join(t.TempDir(), "home")
			mPath := filepath.Join(home, ".claude", "skills", ManifestFileName)
			if err := os.MkdirAll(filepath.Dir(mPath), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(mPath, []byte(tc.body), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, _, err := ApplyUserSkills(home, sampleSkills(), commit, nil); err == nil || !strings.Contains(err.Error(), mPath) {
				t.Fatalf("%s: expected refusal naming %s, got %v", tc.name, mPath, err)
			}
			got, _ := os.ReadFile(mPath)
			if string(got) != tc.body {
				t.Fatalf("%s: manifest was overwritten: got %q", tc.name, got)
			}
			if UserSkillsCurrent(home, commit) {
				t.Fatalf("%s: UserSkillsCurrent returned true", tc.name)
			}
		})
	}
}

func TestApplyUserSkillsAllowsUnownedSymlinksButRefusesManagedSymlinks(t *testing.T) {
	t.Parallel()
	commit := "0123456789abcdef0123456789abcdef01234567"

	// Unrelated symlinked skill and unowned skill containing an internal symlink do not block ApplyUserSkills.
	base := t.TempDir()
	home := filepath.Join(base, "home")
	target := filepath.Join(base, "dotfiles-my-skill")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "SKILL.md"), []byte("# mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	claudeSkills := filepath.Join(home, ".claude", "skills")
	if err := os.MkdirAll(claudeSkills, 0o755); err != nil {
		t.Fatal(err)
	}
	myLink := filepath.Join(claudeSkills, "my-custom")
	if err := os.Symlink(target, myLink); err != nil {
		t.Fatal(err)
	}
	unownedDir := filepath.Join(claudeSkills, "third-party")
	if err := os.MkdirAll(unownedDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(target, "SKILL.md"), filepath.Join(unownedDir, "helper.md")); err != nil {
		t.Fatal(err)
	}
	if _, warnings, err := ApplyUserSkills(home, sampleSkills(), commit, nil); err != nil || len(warnings) != 0 {
		t.Fatalf("unrelated unowned symlinks should be untouched: warnings=%v err=%v", warnings, err)
	}
	if fi, err := os.Lstat(myLink); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("my-custom symlink was altered: fi=%v err=%v", fi, err)
	}

	// Colliding z-nile skill name as a symlink is refused before any root is written.
	home2 := filepath.Join(base, "home2")
	grokSkills := filepath.Join(home2, ".grok", "skills")
	if err := os.MkdirAll(grokSkills, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(grokSkills, "z-idea")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ApplyUserSkills(home2, sampleSkills(), commit, nil); err == nil || !strings.Contains(strings.ToLower(err.Error()), "symbolic link") {
		t.Fatalf("expected colliding symlink refusal, got %v", err)
	}
	if _, err := os.Lstat(filepath.Join(home2, ".claude", "skills")); !os.IsNotExist(err) {
		t.Fatalf("preflight failed on colliding symlink in .grok yet .claude/skills was created")
	}

	// Symlink inside an owned z-nile skill directory is refused before any root is written.
	home3 := filepath.Join(base, "home3")
	if _, _, err := ApplyUserSkills(home3, sampleSkills(), commit, nil); err != nil {
		t.Fatalf("seed ApplyUserSkills: %v", err)
	}
	ownedIdeaDir := filepath.Join(home3, ".grok", "skills", "z-idea")
	if err := os.Symlink(filepath.Join(target, "SKILL.md"), filepath.Join(ownedIdeaDir, "extra.md")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ApplyUserSkills(home3, sampleSkills(), "ffffffffffff", nil); err == nil || !strings.Contains(strings.ToLower(err.Error()), "symbolic link") {
		t.Fatalf("expected internal owned symlink refusal, got %v", err)
	}
	claudeManifest, _ := os.ReadFile(filepath.Join(home3, ".claude", "skills", ManifestFileName))
	if strings.Contains(string(claudeManifest), "ffffffffffff") {
		t.Fatalf("owned symlink refusal in .grok still updated .claude manifest")
	}
}

func TestMergeClaudeSettings(t *testing.T) {
	t.Parallel()
	// Non-vendored fresh config.
	merged, changed, err := MergeClaudeSettings("", false)
	if err != nil || !changed {
		t.Fatalf("fresh merge: changed=%v err=%v", changed, err)
	}
	if !strings.Contains(merged, `"Bash(zn status)"`) || strings.Contains(merged, `"Bash(zn status:*)"`) {
		t.Fatalf("status allowlist rule violated:\n%s", merged)
	}
	if !strings.Contains(merged, `"Agent(fork)"`) || !strings.Contains(merged, "zn hook pre-bash") || !strings.Contains(merged, "zn hook pre-edit") || !strings.Contains(merged, "zn hook post-edit") || !strings.Contains(merged, "zn hook session-end") {
		t.Fatalf("missing expected entries:\n%s", merged)
	}
	// Idempotent re-merge.
	again, changed2, err := MergeClaudeSettings(merged, false)
	if err != nil || changed2 || again != merged {
		t.Fatalf("expected idempotent no-op: changed=%v err=%v", changed2, err)
	}
	// Vendored missing-hook parity uses $CLAUDE_PROJECT_DIR/scripts/hooks/*.sh when present, else zn hook.
	vendoredIn := `{"hooks":{"PreToolUse":[{"matcher":"Bash|Monitor","hooks":[{"type":"command","command":"\"$CLAUDE_PROJECT_DIR\"/scripts/hooks/pre-bash.sh","timeout":10}]}]}}`
	scripts := map[string]bool{
		"scripts/hooks/pre-bash.sh":    true,
		"scripts/hooks/post-edit.sh":   true,
		"scripts/hooks/session-end.sh": true,
	}
	vOut, vChanged, err := MergeClaudeSettingsWithScripts(vendoredIn, true, scripts)
	if err != nil || !vChanged {
		t.Fatalf("vendored merge: changed=%v err=%v", vChanged, err)
	}
	if strings.Contains(vOut, "zn hook pre-bash") || !strings.Contains(vOut, `scripts/hooks/post-edit.sh`) || !strings.Contains(vOut, "zn hook pre-edit") {
		t.Fatalf("unexpected vendored merge output:\n%s", vOut)
	}
	// Invalid JSON refused.
	if _, _, err := MergeClaudeSettings("{bad", false); err == nil || !strings.Contains(err.Error(), ".claude/settings.json") {
		t.Fatalf("expected invalid JSON refusal, got %v", err)
	}
}

func TestMergeAgentsAndCursor(t *testing.T) {
	t.Parallel()
	// Agents hooks non-vendored.
	aOut, aCh, err := MergeAgentsHooks(`{"custom":{"Stop":[{"type":"command","command":"echo hi"}]}}`, false)
	if err != nil || !aCh {
		t.Fatalf("MergeAgentsHooks: changed=%v err=%v", aCh, err)
	}
	for _, want := range []string{"custom", "guard-bash", "guard-edit", "post-edit-lint", "PreInvocation", "progress-sync", "session-reap", "zn hook pre-bash", "zn hook post-steps"} {
		if !strings.Contains(aOut, want) {
			t.Fatalf("agents hooks missing %q:\n%s", want, aOut)
		}
	}
	if _, aCh2, err := MergeAgentsHooks(aOut, false); err != nil || aCh2 {
		t.Fatalf("agents hooks not idempotent: changed=%v err=%v", aCh2, err)
	}
	if _, _, err := MergeAgentsHooks("[]", false); err == nil {
		t.Fatal("expected non-object .agents/hooks.json refusal")
	}
	// Partial vendored scripts fallback to zn hook for missing scripts.
	pvOut, pvCh, err := MergeAgentsHooksWithScripts("", true, map[string]bool{
		"scripts/hooks/pre-bash.sh": true,
	})
	if err != nil || !pvCh {
		t.Fatalf("MergeAgentsHooksWithScripts partial: changed=%v err=%v", pvCh, err)
	}
	if !strings.Contains(pvOut, "../scripts/hooks/pre-bash.sh") ||
		strings.Contains(pvOut, "../scripts/hooks/pre-edit.sh") ||
		!strings.Contains(pvOut, "zn hook pre-edit") ||
		!strings.Contains(pvOut, "zn hook post-edit") ||
		!strings.Contains(pvOut, "zn hook post-steps") ||
		!strings.Contains(pvOut, "zn hook session-end") {
		t.Fatalf("unexpected partial vendored agents hooks:\n%s", pvOut)
	}
	// Malformed non-array event field refused naming .agents/hooks.json and group/event.
	if _, _, err := MergeAgentsHooks(`{"guard-bash":{"PreToolUse":"bad"}}`, false); err == nil || !strings.Contains(err.Error(), ".agents/hooks.json") || !strings.Contains(err.Error(), "guard-bash.PreToolUse") {
		t.Fatalf("expected non-array PreToolUse refusal, got %v", err)
	}
	if _, _, err := MergeAgentsHooks(`{"session-reap":{"Stop":123}}`, false); err == nil || !strings.Contains(err.Error(), ".agents/hooks.json") || !strings.Contains(err.Error(), "session-reap.Stop") {
		t.Fatalf("expected non-array Stop refusal, got %v", err)
	}
	// Agents skills merge.
	sOut, sCh, err := MergeAgentsSkills(`{"entries":[{"path":"custom/skills"}]}`, []string{"custom/skills", "skills"})
	if err != nil || !sCh {
		t.Fatalf("MergeAgentsSkills: changed=%v err=%v", sCh, err)
	}
	var sm map[string]any
	if err := json.Unmarshal([]byte(sOut), &sm); err != nil {
		t.Fatal(err)
	}
	if len(sm["entries"].([]any)) != 2 {
		t.Fatalf("expected 2 entries, got %#v", sm["entries"])
	}
	if _, sCh2, err := MergeAgentsSkills(sOut, []string{"skills"}); err != nil || sCh2 {
		t.Fatalf("MergeAgentsSkills not idempotent: changed=%v err=%v", sCh2, err)
	}
	// Cursor hooks.
	cOut, cCh, err := MergeCursorHooks(`{"hooks":{"afterFileEdit":[{"command":"echo x"}]}}`)
	if err != nil || !cCh {
		t.Fatalf("MergeCursorHooks: changed=%v err=%v", cCh, err)
	}
	for _, want := range []string{`"version": 1`, "afterFileEdit", "beforeShellExecution", "zn hook pre-bash", "zn hook session-end"} {
		if !strings.Contains(cOut, want) {
			t.Fatalf("cursor hooks missing %q:\n%s", want, cOut)
		}
	}
	if _, cCh2, err := MergeCursorHooks(cOut); err != nil || cCh2 {
		t.Fatalf("cursor hooks not idempotent: changed=%v err=%v", cCh2, err)
	}
	if _, _, err := MergeCursorHooks("{bad"); err == nil || !strings.Contains(err.Error(), ".cursor/hooks.json") {
		t.Fatalf("expected invalid JSON refusal, got %v", err)
	}
}

func TestDetectHarnessesAndExcludeAndRepoWiring(t *testing.T) {
	t.Parallel()
	h := DetectHarnesses("", nil, "[clis.agy]\nmodels = []\n")
	if !h.Claude || !h.Agy || h.Cursor {
		t.Fatalf("unexpected DetectHarnesses: %+v", h)
	}
	if missing := MissingExcludeLines("# comment\n.claude/settings.json\n", []string{".claude/settings.json", ".agents/hooks.json"}); !slices.Equal(missing, []string{".agents/hooks.json"}) {
		t.Fatalf("MissingExcludeLines=%v", missing)
	}

	// Non-git root skips info/exclude and never creates .git/.
	nonGit := t.TempDir()
	plan, err := PlanRepoWiringFromDisk(RepoWiringOptions{
		Root:         nonGit,
		Harnesses:    ActiveHarnesses{Claude: true},
		HasHarnesses: true,
	})
	if err != nil {
		t.Fatalf("PlanRepoWiringFromDisk non-git: %v", err)
	}
	if len(plan.ExcludeLines) != 0 || len(plan.Writes) != 1 || plan.Writes[0].RelPath != ".claude/settings.json" {
		t.Fatalf("unexpected non-git plan: %+v", plan)
	}
	if _, err := os.Lstat(filepath.Join(nonGit, ".git")); !os.IsNotExist(err) {
		t.Fatalf("non-git root must not create .git")
	}

	// Linked worktree .git file resolves real gitdir info/exclude.
	wtBase := t.TempDir()
	realGitDir := filepath.Join(wtBase, "real-gitdir")
	wtRoot := filepath.Join(wtBase, "wt")
	if err := os.MkdirAll(realGitDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(wtRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wtRoot, ".git"), []byte("gitdir: "+realGitDir+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ApplyRepoWiring(RepoWiringOptions{
		Root:         wtRoot,
		Harnesses:    ActiveHarnesses{Claude: true},
		HasHarnesses: true,
		GitTracked:   func(string) bool { return false },
	}); err != nil {
		t.Fatalf("ApplyRepoWiring linked wt: %v", err)
	}
	excl, err := os.ReadFile(filepath.Join(realGitDir, "info", "exclude"))
	if err != nil || !strings.Contains(string(excl), ".claude/settings.json") {
		t.Fatalf("expected exclude in linked gitdir, got %q err=%v", excl, err)
	}

	// DiscoverLocalSkillDirs with z-nile/projects.toml.
	projRoot := t.TempDir()
	if err := os.MkdirAll(filepath.Join(projRoot, "z-nile", "skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(projRoot, "pickman", "skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projRoot, "z-nile", "projects.toml"), []byte("[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := DiscoverLocalSkillDirs(projRoot); !slices.Equal(got, []string{"z-nile/skills", "pickman/skills"}) {
		t.Fatalf("DiscoverLocalSkillDirs(projects.toml) = %v", got)
	}

	// Symlinked .git/info refused.
	symRoot := t.TempDir()
	if err := os.MkdirAll(filepath.Join(symRoot, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(symRoot, ".git", "info")); err != nil {
		t.Fatal(err)
	}
	if _, err := PlanRepoWiringFromDisk(RepoWiringOptions{
		Root:         symRoot,
		Harnesses:    ActiveHarnesses{Claude: true},
		HasHarnesses: true,
	}); err == nil || !strings.Contains(strings.ToLower(err.Error()), "symbolic link") {
		t.Fatalf("expected symlinked .git/info refusal, got %v", err)
	}
}

// serial: sets GIT_DIR
func TestPlanRepoWiringIgnoresInheritedGitDir(t *testing.T) {
	base := t.TempDir()
	other := filepath.Join(base, "other")
	root := filepath.Join(base, "root")
	ctx := t.Context()
	env := append(cleanGitEnv(os.Environ()), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
	runGit := func(dir string, args ...string) {
		t.Helper()
		if _, stderr, err := gitx.RunEnv(ctx, dir, env, nil, args...); err != nil {
			t.Fatalf("git %v in %s: %v (%s)", args, dir, err, stderr)
		}
	}
	for _, d := range []string{other, root} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		runGit(d, "init", "-q", "-b", "main")
		runGit(d, "config", "user.email", "test@example.invalid")
		runGit(d, "config", "user.name", "Test")
	}
	// Track .claude/settings.json only in other, NOT in root.
	if err := os.MkdirAll(filepath.Join(other, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(other, ".claude", "settings.json"), []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(other, "add", ".claude/settings.json")
	runGit(other, "commit", "-q", "-m", "track in other")

	t.Setenv("GIT_DIR", filepath.Join(other, ".git"))
	t.Setenv("GIT_WORK_TREE", other)
	plan, err := PlanRepoWiringFromDisk(RepoWiringOptions{
		Root:         root,
		Harnesses:    ActiveHarnesses{Claude: true},
		HasHarnesses: true,
	})
	if err != nil {
		t.Fatalf("PlanRepoWiringFromDisk: %v", err)
	}
	if !slices.Equal(plan.ExcludeLines, []string{".claude/settings.json"}) {
		t.Fatalf("expected .claude/settings.json excluded for root despite GIT_DIR pointing to other, got %v", plan.ExcludeLines)
	}
}
