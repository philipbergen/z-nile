// Package harness installs embedded z-nile pipeline skills into user-level harness directories
// and merges repo-local harness configuration non-destructively (f0743).
package harness

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// ManifestFileName is the ownership manifest written inside each user-level skill root.
const ManifestFileName = ".zn-skills.json"

// ManifestVersion is the schema version of SkillManifest.
const ManifestVersion = 1

// SkillRoot names one supported harness and its user-level skills directory.
type SkillRoot struct {
	Name string
	Dir  string
}

// UserSkillRoots returns the six canonical user-level skill directories for home in deterministic order.
func UserSkillRoots(home string) []SkillRoot {
	return []SkillRoot{
		{Name: "claude", Dir: filepath.Join(home, ".claude", "skills")},
		{Name: "cursor", Dir: filepath.Join(home, ".cursor", "skills")},
		{Name: "kimi", Dir: filepath.Join(home, ".kimi-code", "skills")},
		{Name: "grok", Dir: filepath.Join(home, ".grok", "skills")},
		{Name: "codex", Dir: filepath.Join(home, ".codex", "skills")},
		{Name: "agents", Dir: filepath.Join(home, ".agents", "skills")},
	}
}

// SkillManifest records which skill folders in a root are owned by z-nile and their content hashes.
type SkillManifest struct {
	Version     int               `json:"version"`
	SkillsID    string            `json:"skills_id"`
	ZnileCommit string            `json:"znile_commit"`
	Skills      map[string]string `json:"skills"`
}

// SkillSet holds the validated embedded skill files grouped by skill folder with deterministic hashes.
type SkillSet struct {
	ID      string
	BySkill map[string]map[string][]byte
	Hashes  map[string]string
}

// SkillPlan is the pure reconciliation plan for one user-level skill root.
type SkillPlan struct {
	Install       []string
	Remove        []string
	SkipOwned     []string
	WarnUnowned   []string
	WriteManifest bool
	Manifest      SkillManifest
}

// validSkillFolderName reports whether name is a safe single-segment skill folder name inside a skill root.
func validSkillFolderName(name string) bool {
	if name == "" || name == "." || name == ".." || name == ManifestFileName {
		return false
	}
	if strings.ContainsRune(name, '/') || strings.ContainsRune(name, '\\') || strings.ContainsRune(name, 0) {
		return false
	}
	if isTempSwapName(name) {
		return false
	}
	return name == path.Clean(name)
}

func isTempSwapName(name string) bool {
	return strings.HasPrefix(name, ".zn-tmp-") || strings.HasPrefix(name, ".zn-old-")
}

// BuildSkillSet validates a map of "<skill>/<rel>" -> file bytes and computes per-skill and overall 12-hex SHA-256 IDs.
func BuildSkillSet(files map[string][]byte) (SkillSet, error) {
	if len(files) == 0 {
		return SkillSet{}, fmt.Errorf("skill set is empty")
	}
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	sort.Strings(paths)

	bySkill := make(map[string]map[string][]byte)
	overall := sha256.New()
	for _, raw := range paths {
		if raw == "" || strings.HasPrefix(raw, "/") || strings.ContainsRune(raw, '\\') {
			return SkillSet{}, fmt.Errorf("invalid skill path %q", raw)
		}
		clean := path.Clean(raw)
		if clean != raw || clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
			return SkillSet{}, fmt.Errorf("invalid skill path %q", raw)
		}
		if clean == "graduated.tsv" || clean == "legacy-lessons.txt" {
			return SkillSet{}, fmt.Errorf("forbidden history file %q in skill set", clean)
		}
		slash := strings.IndexByte(clean, '/')
		if slash <= 0 || slash == len(clean)-1 {
			return SkillSet{}, fmt.Errorf("skill file %q must live inside a skill folder", clean)
		}
		skillName := clean[:slash]
		rel := clean[slash+1:]
		if !validSkillFolderName(skillName) {
			return SkillSet{}, fmt.Errorf("invalid skill folder name %q", skillName)
		}
		for _, seg := range strings.Split(rel, "/") {
			if seg == "lessons" {
				return SkillSet{}, fmt.Errorf("forbidden lessons path %q in skill set", clean)
			}
		}
		b := files[raw]
		cp := make([]byte, len(b))
		copy(cp, b)
		if bySkill[skillName] == nil {
			bySkill[skillName] = make(map[string][]byte)
		}
		bySkill[skillName][rel] = cp

		sum := sha256.Sum256(cp)
		overall.Write([]byte(clean))
		overall.Write([]byte{0})
		overall.Write([]byte(hex.EncodeToString(sum[:])))
		overall.Write([]byte{0})
	}

	skillNames := make([]string, 0, len(bySkill))
	for name := range bySkill {
		skillNames = append(skillNames, name)
	}
	sort.Strings(skillNames)

	hashes := make(map[string]string, len(skillNames))
	for _, name := range skillNames {
		sfiles := bySkill[name]
		if _, ok := sfiles["SKILL.md"]; !ok {
			return SkillSet{}, fmt.Errorf("skill folder %q is missing SKILL.md", name)
		}
		rels := make([]string, 0, len(sfiles))
		for r := range sfiles {
			rels = append(rels, r)
		}
		sort.Strings(rels)
		h := sha256.New()
		for _, r := range rels {
			sum := sha256.Sum256(sfiles[r])
			h.Write([]byte(r))
			h.Write([]byte{0})
			h.Write([]byte(hex.EncodeToString(sum[:])))
			h.Write([]byte{0})
		}
		hashes[name] = hex.EncodeToString(h.Sum(nil))[:12]
	}

	return SkillSet{
		ID:      hex.EncodeToString(overall.Sum(nil))[:12],
		BySkill: bySkill,
		Hashes:  hashes,
	}, nil
}

// PlanSkillSync computes the minimal non-destructive changes needed to sync want into one skill root.
func PlanSkillSync(existing *SkillManifest, onDisk map[string]map[string][]byte, presentDirs map[string]bool, want SkillSet, znileCommit string) SkillPlan {
	prevOwned := map[string]string{}
	if existing != nil && existing.Version == ManifestVersion && existing.Skills != nil {
		for k, v := range existing.Skills {
			if validSkillFolderName(k) {
				prevOwned[k] = v
			}
		}
	}

	var plan SkillPlan
	nextOwned := make(map[string]string, len(want.BySkill))

	wantNames := make([]string, 0, len(want.BySkill))
	for name := range want.BySkill {
		wantNames = append(wantNames, name)
	}
	sort.Strings(wantNames)

	for _, name := range wantNames {
		prevHash, owned := prevOwned[name]
		present := presentDirs[name]
		if present && !owned {
			plan.WarnUnowned = append(plan.WarnUnowned, name)
			continue
		}
		if owned && present && prevHash == want.Hashes[name] && fileMapsEqual(onDisk[name], want.BySkill[name]) {
			plan.SkipOwned = append(plan.SkipOwned, name)
			nextOwned[name] = want.Hashes[name]
			continue
		}
		plan.Install = append(plan.Install, name)
		nextOwned[name] = want.Hashes[name]
	}

	prevNames := make([]string, 0, len(prevOwned))
	for name := range prevOwned {
		prevNames = append(prevNames, name)
	}
	sort.Strings(prevNames)
	for _, name := range prevNames {
		if _, ok := want.BySkill[name]; !ok {
			plan.Remove = append(plan.Remove, name)
		}
	}

	plan.Manifest = SkillManifest{
		Version:     ManifestVersion,
		SkillsID:    want.ID,
		ZnileCommit: znileCommit,
		Skills:      nextOwned,
	}
	plan.WriteManifest = existing == nil ||
		existing.Version != ManifestVersion ||
		existing.SkillsID != want.ID ||
		existing.ZnileCommit != znileCommit ||
		len(plan.Install) > 0 ||
		len(plan.Remove) > 0 ||
		!stringMapsEqual(prevOwned, nextOwned)
	return plan
}

func fileMapsEqual(a, b map[string][]byte) bool {
	if len(a) != len(b) {
		return false
	}
	for k, vb := range b {
		va, ok := a[k]
		if !ok || !bytes.Equal(va, vb) {
			return false
		}
	}
	return true
}

func stringMapsEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, vb := range b {
		va, ok := a[k]
		if !ok || va != vb {
			return false
		}
	}
	return true
}

func commitMatches(have, want string) bool {
	h := strings.TrimSpace(have)
	w := strings.TrimSpace(want)
	if h == "" || w == "" {
		return false
	}
	if h == w {
		return true
	}
	if len(h) >= 12 && strings.HasPrefix(w, h) {
		return true
	}
	if len(w) >= 12 && strings.HasPrefix(h, w) {
		return true
	}
	return false
}
