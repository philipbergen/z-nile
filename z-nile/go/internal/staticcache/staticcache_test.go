package staticcache

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// The cases of z-nile/tests/tooling/static-cache.spec.luau, one Go test for each `it`, named after it. Its last case
// (dirSafe, readHit and writePass on disk) is the adapter's, in internal/cmd/staticcache; the receipt validation half of
// it is here.

func basePlanInput() LuauPlanInput {
	return LuauPlanInput{
		Mode:         "affected",
		GitOK:        true,
		ChangedFiles: []string{"pickman/src/a.luau", "pickman/src/b.luau", "pickman/readme.md"},
		LuauDirs:     []string{"pickman/src", "pickman/tests", ".trackers/pickman"},
		ExistingFiles: map[string]bool{
			"pickman/src/a.luau": true,
			"pickman/src/b.luau": true,
			"pickman/readme.md":  true,
		},
		BaseBlobs:    map[string]string{"pickman/src/a.luau": "aaa", "pickman/src/b.luau": "bbb"},
		WorkBlobs:    map[string]string{"pickman/src/a.luau": "aaa2", "pickman/src/b.luau": "bbb"},
		SymlinkFiles: map[string]bool{},
	}
}

func baseHomeKeyInput(kind, home string) HomeKeyInput {
	in := HomeKeyInput{
		Kind: kind,
		Home: home,
		TreeEntries: []TreeEntry{
			{Mode: "100644", Kind: "blob", SHA: "111", Name: ".luaurc"},
			{Mode: "100644", Kind: "blob", SHA: "222", Name: "rokit.toml"},
			{Mode: "100644", Kind: "blob", SHA: "333", Name: home + "/src/main.luau"},
			{Mode: "100644", Kind: "blob", SHA: "444", Name: "arcade/src/init.luau"},
			{Mode: "100644", Kind: "blob", SHA: "555", Name: "z-nile/lib/sh.luau"},
			{Mode: "100644", Kind: "blob", SHA: "666", Name: "z-nile/go/main.go"},
		},
		DirtyRead:    true,
		DirtyEntries: []DirtyEntry{},
		ToolVersions: map[string]string{
			"rojo":      "Rojo 7.7.1",
			"luau_lsp":  "1.70.1",
			"lune":      "0.10.5",
			"rokit_sha": strings.Repeat("b", 64),
		},
	}
	if kind == "build" {
		in.ProjectFile = home + "/default.project.json"
	}
	if kind == "roblox" {
		in.GlobalTypesSHA = strings.Repeat("a", 64)
	}
	return in
}

func homeKey(t *testing.T, in HomeKeyInput) string {
	t.Helper()
	k, ok := HomeKey(in)
	if !ok {
		return ""
	}
	if len(k) != 64 {
		t.Fatalf("HomeKey gave %q, want 64 hex", k)
	}
	return k
}

func TestIsDisabledAndCacheDirHonorZnStaticCacheZnStaticCacheDirPickmanTestJailXdgCacheHomeAndHome(t *testing.T) {
	t.Parallel()
	if !IsDisabled("off") || IsDisabled("on") || IsDisabled("") {
		t.Errorf("IsDisabled: off %v on %v empty %v", IsDisabled("off"), IsDisabled("on"), IsDisabled(""))
	}
	cases := []struct {
		env  map[string]string
		want string
	}{
		{map[string]string{"ZN_STATIC_CACHE": "off", "HOME": "/u/a"}, ""},
		{map[string]string{"ZN_STATIC_CACHE_DIR": "/tmp/custom-cache///", "PICKMAN_TEST_JAIL": "1", "HOME": "/u/a"}, "/tmp/custom-cache"},
		{map[string]string{"PICKMAN_TEST_JAIL": "1", "HOME": "/u/a"}, ""},
		{map[string]string{"XDG_CACHE_HOME": "/xdg///", "HOME": "/u/a"}, "/xdg/zn/static-pass"},
		{map[string]string{"HOME": "/u/a///"}, "/u/a/.cache/zn/static-pass"},
		{map[string]string{}, ""},
		// an explicit directory of only slashes names no directory: the cache is off, never the fallback (as the Luau's)
		{map[string]string{"ZN_STATIC_CACHE_DIR": "///", "HOME": "/u/a"}, ""},
		// an XDG_CACHE_HOME of only slashes falls through to HOME
		{map[string]string{"XDG_CACHE_HOME": "//", "HOME": "/u/a"}, "/u/a/.cache/zn/static-pass"},
		{map[string]string{"HOME": "/"}, ""},
	}
	for _, c := range cases {
		if got := CacheDir(c.env); got != c.want {
			t.Errorf("CacheDir(%v) = %q, want %q", c.env, got, c.want)
		}
	}
}

func TestPlanLuauScopesStyluaAndSeleneToChangedBlobLuauFilesKeepsSymlinksAndFallsBackOnConfigsFullCap(t *testing.T) {
	t.Parallel()
	only := []string{"pickman/src/a.luau"}
	plan := PlanLuau(basePlanInput())
	if plan.Stylua.Full || !slices.Equal(plan.Stylua.Targets, only) || plan.Selene.Full || !slices.Equal(plan.Selene.Targets, only) {
		t.Errorf("base plan: %+v", plan)
	}

	// Symlink with identical blob SHA is still kept (fail closed)
	symIn := basePlanInput()
	symIn.SymlinkFiles = map[string]bool{"pickman/src/b.luau": true}
	if got := PlanLuau(symIn).Stylua.Targets; !slices.Equal(got, []string{"pickman/src/a.luau", "pickman/src/b.luau"}) {
		t.Errorf("symlink plan: %v", got)
	}

	// stylua.toml falls back stylua only; selene stays incremental
	styCfg := basePlanInput()
	styCfg.ChangedFiles = append(styCfg.ChangedFiles, "pickman/stylua.toml")
	sty := PlanLuau(styCfg)
	if !sty.Stylua.Full || !slices.Equal(sty.Stylua.Targets, styCfg.LuauDirs) || sty.Selene.Full || !slices.Equal(sty.Selene.Targets, only) {
		t.Errorf("stylua.toml plan: %+v", sty)
	}

	// selene.toml falls back selene only; stylua stays incremental
	selCfg := basePlanInput()
	selCfg.ChangedFiles = append(selCfg.ChangedFiles, "selene.toml")
	sel := PlanLuau(selCfg)
	if sel.Stylua.Full || !slices.Equal(sel.Stylua.Targets, only) || !sel.Selene.Full || !slices.Equal(sel.Selene.Targets, selCfg.LuauDirs) {
		t.Errorf("selene.toml plan: %+v", sel)
	}

	// mode == full or not gitOk falls back both
	fullIn := basePlanInput()
	fullIn.Mode = "full"
	if p := PlanLuau(fullIn); !p.Stylua.Full || !p.Selene.Full {
		t.Errorf("full mode plan: %+v", p)
	}
	noGit := basePlanInput()
	noGit.GitOK = false
	if p := PlanLuau(noGit); !p.Stylua.Full || !p.Selene.Full {
		t.Errorf("no git plan: %+v", p)
	}

	// Over MaxIncrementalFiles fails closed to full
	many := basePlanInput()
	many.ChangedFiles = nil
	many.ExistingFiles = map[string]bool{}
	many.BaseBlobs, many.WorkBlobs = nil, nil
	for i := 1; i <= MaxIncrementalFiles+1; i++ {
		p := fmt.Sprintf("pickman/src/f%04d.luau", i)
		many.ChangedFiles = append(many.ChangedFiles, p)
		many.ExistingFiles[p] = true
	}
	if p := PlanLuau(many); !p.Stylua.Full || !p.Selene.Full {
		t.Errorf("over the cap: stylua full %v selene full %v", p.Stylua.Full, p.Selene.Full)
	}

	// A full plan's targets are a copy: changing them leaves the input's dirs alone.
	p := PlanLuau(fullIn)
	p.Stylua.Targets[0] = "changed"
	if fullIn.LuauDirs[0] != "pickman/src" {
		t.Errorf("plan aliases its input's dirs")
	}
}

func TestHomeKeyIsDeterministicIgnoresExcludedPathsFoldsDirtyOverlaysAndFailsClosedOnNilDirtySubmodulesOther(t *testing.T) {
	t.Parallel()
	k1 := homeKey(t, baseHomeKeyInput("roblox", "pickman"))
	k2 := homeKey(t, baseHomeKeyInput("roblox", "pickman"))
	if k1 == "" || k1 != k2 {
		t.Fatalf("expected one 64-hex key, got %q and %q", k1, k2)
	}

	// Changing excluded sourcemap.json does not alter key
	withSm := baseHomeKeyInput("roblox", "pickman")
	withSm.TreeEntries = append(withSm.TreeEntries, TreeEntry{Mode: "100644", Kind: "blob", SHA: "999", Name: "pickman/sourcemap.json"})
	if got := homeKey(t, withSm); got != k1 {
		t.Errorf("sourcemap.json changed the key")
	}

	// Dirty overlay changes key (file edit, symlink, deletion)
	dirtyFile := baseHomeKeyInput("roblox", "pickman")
	dirtyFile.DirtyEntries = []DirtyEntry{{Path: "pickman/src/main.luau", Kind: "file", Mode: "100644", Hash: "deadbeef"}}
	if got := homeKey(t, dirtyFile); got == "" || got == k1 {
		t.Errorf("a dirty file left the key %q", got)
	}
	dirtyDel := baseHomeKeyInput("roblox", "pickman")
	dirtyDel.DirtyEntries = []DirtyEntry{{Path: "pickman/src/main.luau", Kind: "missing"}}
	if got := homeKey(t, dirtyDel); got == "" || got == k1 {
		t.Errorf("a deleted file left the key %q", got)
	}

	// z-nile lune excludes z-nile/go/main.go unless dirty .luau/.luaurc appears there
	znLune1 := homeKey(t, baseHomeKeyInput("lune", "z-nile"))
	znGoEdit := baseHomeKeyInput("lune", "z-nile")
	znGoEdit.DirtyEntries = []DirtyEntry{{Path: "z-nile/go/main.go", Kind: "file", Mode: "100644", Hash: "abc"}}
	if got := homeKey(t, znGoEdit); got != znLune1 {
		t.Errorf("a z-nile/go edit changed the z-nile lune key")
	}
	znGoLuau := baseHomeKeyInput("lune", "z-nile")
	znGoLuau.DirtyEntries = []DirtyEntry{{Path: "z-nile/go/stray.luau", Kind: "file", Mode: "100644", Hash: "abc"}}
	if got := homeKey(t, znGoLuau); got == "" || got == znLune1 {
		t.Errorf("a dirty .luau under z-nile/go left the key")
	}

	// Fail closed on nil dirtyEntries, gitlink 160000, or kind == "other"
	nilDirty := baseHomeKeyInput("build", "pickman")
	nilDirty.DirtyRead, nilDirty.DirtyEntries = false, nil
	if _, ok := HomeKey(nilDirty); ok {
		t.Errorf("an unread dirty overlay gave a key")
	}
	submod := baseHomeKeyInput("build", "pickman")
	submod.TreeEntries = append(submod.TreeEntries, TreeEntry{Mode: "160000", Kind: "commit", SHA: "123", Name: "pickman/sub"})
	if _, ok := HomeKey(submod); ok {
		t.Errorf("a submodule gave a key")
	}
	otherDirty := baseHomeKeyInput("build", "pickman")
	otherDirty.DirtyEntries = []DirtyEntry{{Path: "pickman/fifo", Kind: "other"}}
	if _, ok := HomeKey(otherDirty); ok {
		t.Errorf("a dirty entry of kind other gave a key")
	}

	// A roblox key needs the defs' digest.
	noDefs := baseHomeKeyInput("roblox", "pickman")
	noDefs.GlobalTypesSHA = ""
	if _, ok := HomeKey(noDefs); ok {
		t.Errorf("a roblox key without the defs digest")
	}
}

func TestNonZnileLuneKeysIncludeSharedZnileLuauInputsWhileExcludingGoSkillsAppTemplatesAndHomeDotIsolatesSiblingHomes(t *testing.T) {
	t.Parallel()
	if paths := InputPaths("lune", "pickman", true, nil); !slices.Contains(paths, "z-nile") {
		t.Errorf("pickman lune inputs %v lack z-nile", paths)
	}

	pLune1 := homeKey(t, baseHomeKeyInput("lune", "pickman"))
	if pLune1 == "" {
		t.Fatal("expected pickman lune key")
	}
	pFence := baseHomeKeyInput("lune", "pickman")
	pFence.TreeEntries = append(pFence.TreeEntries, TreeEntry{Mode: "100644", Kind: "blob", SHA: "f01", Name: "z-nile/tests/tooling/repo-fence.spec.luau"})
	if got := homeKey(t, pFence); got == pLune1 {
		t.Errorf("a z-nile spec left the pickman lune key")
	}
	pRunner := baseHomeKeyInput("lune", "pickman")
	pRunner.TreeEntries = append(pRunner.TreeEntries, TreeEntry{Mode: "100644", Kind: "blob", SHA: "f02", Name: "z-nile/tests/run.luau"})
	if got := homeKey(t, pRunner); got == pLune1 {
		t.Errorf("the runner left the pickman lune key")
	}
	pGoAndSkill := baseHomeKeyInput("lune", "pickman")
	pGoAndSkill.DirtyEntries = []DirtyEntry{
		{Path: "z-nile/go/main.go", Kind: "file", Mode: "100644", Hash: "g01"},
		{Path: "z-nile/skills/zz-test/SKILL.md", Kind: "file", Mode: "100644", Hash: "s01"},
	}
	if got := homeKey(t, pGoAndSkill); got != pLune1 {
		t.Errorf("a Go or skill edit changed the pickman lune key")
	}

	// home == "." fails closed without registeredHomes and isolates sibling homes with registeredHomes
	if _, ok := HomeKey(baseHomeKeyInput("lune", ".")); ok {
		t.Errorf("home . without the registry gave a key")
	}
	homes := []string{".", "pickman", "arcade", "z-nile"}
	dotBase := baseHomeKeyInput("lune", ".")
	dotBase.HomesRead, dotBase.RegisteredHomes = true, homes
	kDot1 := homeKey(t, dotBase)
	if kDot1 == "" {
		t.Fatal("expected root catch-all key")
	}
	dotPickman := baseHomeKeyInput("lune", ".")
	dotPickman.HomesRead, dotPickman.RegisteredHomes = true, homes
	dotPickman.DirtyEntries = []DirtyEntry{{Path: "pickman/tests/x.spec.luau", Kind: "file", Mode: "100644", Hash: "p01"}}
	if got := homeKey(t, dotPickman); got != kDot1 {
		t.Errorf("a sibling home's edit changed the root key")
	}
	dotScripts := baseHomeKeyInput("lune", ".")
	dotScripts.HomesRead, dotScripts.RegisteredHomes = true, homes
	dotScripts.DirtyEntries = []DirtyEntry{{Path: "scripts/root.luau", Kind: "file", Mode: "100644", Hash: "r01"}}
	if got := homeKey(t, dotScripts); got == "" || got == kDot1 {
		t.Errorf("a root scripts edit left the root key")
	}
}

// The Luau key's text, pinned: the same parts in the same order hash to the same key, so a receipt the Luau form wrote
// is a hit for the Go form.
func TestHomeKeyTextMatchesTheLuauForm(t *testing.T) {
	t.Parallel()
	in := baseHomeKeyInput("build", "pickman")
	in.TreeEntries = in.TreeEntries[:3]
	want := strings.Join([]string{
		"zn-static-pass-v1",
		"kind=build",
		"home=pickman",
		"projectFile=pickman/default.project.json",
		"rokit=" + strings.Repeat("b", 64),
		"rojo=Rojo 7.7.1",
		".luaurc\x00100644\x00111",
		"pickman/src/main.luau\x00100644\x00333",
		"rokit.toml\x00100644\x00222",
	}, "\n")
	if got, ok := HomeKey(in); !ok || got != sha256Hex(want) {
		t.Errorf("HomeKey = %q %v, want sha256 of %q", got, ok, want)
	}
}

func TestInputPathsPerKind(t *testing.T) {
	t.Parallel()
	cases := []struct {
		kind, home string
		arcade     bool
		want       []string
	}{
		{"roblox", "pickman", true, []string{"pickman", "arcade/src", "arcade/.luaurc", "arcade/default.project.json", ".luaurc", "rokit.toml"}},
		{"build", "arcade", true, []string{"arcade", ".luaurc", "rokit.toml"}},
		{"build", "pickman", false, []string{"pickman", ".luaurc", "rokit.toml"}},
		{"lune", "z-nile", true, []string{"z-nile", "scripts", ".luaurc", "rokit.toml"}},
		{"lune", "pickman", true, []string{"pickman", "arcade", "z-nile", ".luaurc", "rokit.toml"}},
		{"lune", ".", true, []string{".", ".luaurc", "rokit.toml"}},
	}
	for _, c := range cases {
		if got := InputPaths(c.kind, c.home, c.arcade, nil); !reflect.DeepEqual(got, c.want) {
			t.Errorf("InputPaths(%s, %s, %v, nil) = %v, want %v", c.kind, c.home, c.arcade, got, c.want)
		}
	}
}

// The receipt half of "validateReceipt, dirSafe, readHit, and writePass enforce schema and refuse symlinks", plus the
// ambiguity the parser refuses (zz-arch Rule 6): a repeated key, an unknown key, a key in another case, trailing data.
func TestValidateReceiptEnforcesSchemaAndRefusesAmbiguity(t *testing.T) {
	t.Parallel()
	key := strings.Repeat("a", 64)
	pf := "pickman/default.project.json"
	valid := string(EncodeReceipt(key, "build", "pickman", pf))
	if _, ok := ValidateReceipt([]byte(valid), key, "build", "pickman", pf); !ok {
		t.Fatalf("expected valid receipt: %s", valid)
	}
	if _, ok := ValidateReceipt([]byte("{bad"), key, "build", "pickman", pf); ok {
		t.Errorf("accepted {bad")
	}
	if _, ok := ValidateReceipt([]byte(valid), key, "lune", "pickman", pf); ok {
		t.Errorf("accepted another kind")
	}
	refused := map[string]string{
		"repeated key":   `{"version":1,"key":"` + key + `","kind":"build","kind":"build","home":"pickman","projectFile":"` + pf + `","ok":true}`,
		"unknown key":    `{"version":1,"key":"` + key + `","kind":"build","home":"pickman","projectFile":"` + pf + `","ok":true,"extra":1}`,
		"key in caps":    `{"Version":1,"key":"` + key + `","kind":"build","home":"pickman","projectFile":"` + pf + `","ok":true}`,
		"trailing data":  valid + `{}`,
		"missing ok":     `{"version":1,"key":"` + key + `","kind":"build","home":"pickman","projectFile":"` + pf + `"}`,
		"ok false":       `{"version":1,"key":"` + key + `","kind":"build","home":"pickman","projectFile":"` + pf + `","ok":false}`,
		"version 2":      `{"version":2,"key":"` + key + `","kind":"build","home":"pickman","projectFile":"` + pf + `","ok":true}`,
		"version string": `{"version":"1","key":"` + key + `","kind":"build","home":"pickman","projectFile":"` + pf + `","ok":true}`,
		"other home":     `{"version":1,"key":"` + key + `","kind":"build","home":"arcade","projectFile":"` + pf + `","ok":true}`,
		"other file":     `{"version":1,"key":"` + key + `","kind":"build","home":"pickman","projectFile":"","ok":true}`,
		"an array":       `[]`,
		"empty":          ``,
		"over the cap":   `{"version":1,"pad":"` + strings.Repeat("x", MaxReceiptBytes) + `"}`,
		"ok as a string": `{"version":1,"key":"` + key + `","kind":"build","home":"pickman","projectFile":"` + pf + `","ok":"true"}`,
		"key not hex64":  valid,
	}
	for name, raw := range refused {
		want := key
		if name == "key not hex64" {
			want = strings.Repeat("A", 64)
		}
		if _, ok := ValidateReceipt([]byte(raw), want, "build", "pickman", pf); ok {
			t.Errorf("%s: accepted %.80s", name, raw)
		}
	}
	// a null is not the empty project file
	nullFile := `{"version":1,"key":"` + key + `","kind":"lune","home":"pickman","projectFile":null,"ok":true}`
	if _, ok := ValidateReceipt([]byte(nullFile), key, "lune", "pickman", ""); ok {
		t.Errorf("accepted a null project file")
	}
	if _, ok := ValidateReceipt(EncodeReceipt(key, "lune", "pickman", ""), key, "lune", "pickman", ""); !ok {
		t.Errorf("refused an empty project file")
	}
	// version 1.0 is the number one, as the Luau form read it
	v10 := strings.Replace(valid, `"version":1`, `"version":1.0`, 1)
	if _, ok := ValidateReceipt([]byte(v10), key, "build", "pickman", pf); !ok {
		t.Errorf("refused version 1.0: %s", v10)
	}
}

func TestParseLsTreeAndStatus(t *testing.T) {
	t.Parallel()
	got, ok := ParseLsTree("100644 blob abc123\tpickman/src/a.luau\x00160000 commit def456\tsub\x00")
	want := []TreeEntry{{Mode: "100644", Kind: "blob", SHA: "abc123", Name: "pickman/src/a.luau"}, {Mode: "160000", Kind: "commit", SHA: "def456", Name: "sub"}}
	if !ok || !reflect.DeepEqual(got, want) {
		t.Errorf("ParseLsTree = %v %v", got, ok)
	}
	if _, ok := ParseLsTree("garbage\x00"); ok {
		t.Errorf("ParseLsTree accepted garbage")
	}
	if got, ok := ParseLsTree(""); !ok || len(got) != 0 {
		t.Errorf("ParseLsTree(empty) = %v %v", got, ok)
	}

	st := ParseStatus("R  new.luau\x00old.luau\x00 M a.luau\x00?? b c.luau\x00x\x00")
	wantSt := []StatusEntry{{XY: "R ", Path: "new.luau", OrigPath: "old.luau"}, {XY: " M", Path: "a.luau"}, {XY: "??", Path: "b c.luau"}}
	if !reflect.DeepEqual(st, wantSt) {
		t.Errorf("ParseStatus = %#v", st)
	}
	if !Conflicted(ParseStatus("UU a\x00")) || !Conflicted(ParseStatus("AA a\x00")) || !Conflicted(ParseStatus("DD a\x00")) || Conflicted(wantSt) {
		t.Errorf("Conflicted is wrong")
	}
}

func TestDirtyOverlayPaths(t *testing.T) {
	t.Parallel()
	moved, paths := DirtyOverlay([]StatusEntry{
		{XY: "R ", Path: "pickman/new.luau", OrigPath: "pickman/old.luau"},
		{XY: "R ", Path: "pickman/x.luau", OrigPath: ".cache/x.luau"},
		{XY: " M", Path: "pickman/a.luau"},
		{XY: "??", Path: ".cache/tmp"},
		{XY: "MM", Path: "pickman/a.luau"},
	})
	if !reflect.DeepEqual(moved, []DirtyEntry{{Path: "pickman/old.luau", Kind: "missing"}}) {
		t.Errorf("moved = %v", moved)
	}
	if !reflect.DeepEqual(paths, []string{"pickman/new.luau", "pickman/x.luau", "pickman/a.luau"}) {
		t.Errorf("paths = %v", paths)
	}
}

func TestLuauCandidates(t *testing.T) {
	t.Parallel()
	got := LuauCandidates([]string{"pickman/src/a.luau", ".cache/x.luau", "pickman/src/a.luau", "pickman/src/b.md", "other/c.luau", "pickman/tests/d.luau"}, []string{"pickman/src", "pickman/tests"})
	if !reflect.DeepEqual(got, []string{"pickman/src/a.luau", "pickman/tests/d.luau"}) {
		t.Errorf("LuauCandidates = %v", got)
	}
}

func TestGitBlobSHA1(t *testing.T) {
	t.Parallel()
	// `printf 'hello\n' | git hash-object --stdin`
	if got := GitBlobSHA1([]byte("hello\n")); got != "ce013625030ba8dba906f756967f9e9ca394464a" {
		t.Errorf("GitBlobSHA1 = %s", got)
	}
}
