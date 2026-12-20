// Package plumbing is the worktree-free stage of a tracker item (f0618): a gitignored folder under
// <main>/.cache/plumbing/<id>/ that holds only the item's own files, paired with the local ref refs/zn/stage/<id>, and
// the pure gates that say what a staged capture, prep or raft may land. It never imports internal/cmd/*.
package plumbing

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	// StageDirRel is where every stage lies, relative to the main checkout.
	StageDirRel = ".cache/plumbing"
	// StageMetaFile is a stage's own record, at the top of its folder.
	StageMetaFile = ".zn-stage.json"
	// StageRefPrefix names the local ref a stage's commits go to: refs/zn/stage/<id>.
	StageRefPrefix = "refs/zn/stage/"
	// PendingApproveRefPrefix names the local ref of an approval recorded on origin/main's design that could not be
	// published yet: refs/zn/pending-approve/<id>.
	PendingApproveRefPrefix = "refs/zn/pending-approve/"
	// CheckStagedFile is the transient copy of a staged check.sh zn check runs, beside it; never packed.
	CheckStagedFile = ".check-staged.sh"
	// StageDirEnv names the stage a dispatched step works in.
	StageDirEnv = "ZN_STAGE_DIR"
	// StageRootEnv names the main checkout a staged check.sh sources z-nile/lib/ac.sh from.
	StageRootEnv = "ZN_STAGE_ROOT"
)

// Kind is what a stage is for.
type Kind string

// The kinds of stage: a capture (an idea), a prep (a design) and a raft (a bundle).
const (
	KindCapture Kind = "capture"
	KindPrep    Kind = "prep"
	KindRaft    Kind = "raft"
)

// StageMeta is a stage's record (.zn-stage.json).
type StageMeta struct {
	Version   int    `json:"version"`
	Kind      Kind   `json:"kind"`
	ID        string `json:"id"`
	BaseSHA   string `json:"base_sha"`
	Root      string `json:"root"`
	ItemDir   string `json:"item_dir"`
	StageRef  string `json:"stage_ref"`
	CreatedAt string `json:"created_at"`
}

var (
	idRe  = regexp.MustCompile(`^(?:[fdc][0-9]{4}|R[0-9]{4})$`)
	hexRe = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)
)

// ValidID says whether id is an issue or raft id.
func ValidID(id string) bool { return idRe.MatchString(id) }

// ValidKind says whether k is one of the three kinds.
func ValidKind(k Kind) bool { return k == KindCapture || k == KindPrep || k == KindRaft }

// ItemDirOf is the backlog folder of id under root: <root>/issues/<id> or <root>/rafts/<R-id>.
func ItemDirOf(root, id string) string {
	if strings.HasPrefix(id, "R") {
		return root + "/rafts/" + id
	}
	return root + "/issues/" + id
}

// ParseStageMeta reads a stage's record and refuses any record this version does not write.
func ParseStageMeta(raw []byte) (StageMeta, error) {
	var m StageMeta
	if err := json.Unmarshal(raw, &m); err != nil {
		return StageMeta{}, fmt.Errorf("%s: %w", StageMetaFile, err)
	}
	return m, m.validate()
}

func (m StageMeta) validate() error {
	switch {
	case m.Version != 1:
		return fmt.Errorf("%s: version %d is not 1", StageMetaFile, m.Version)
	case !ValidKind(m.Kind):
		return fmt.Errorf("%s: kind %q is not capture, prep or raft", StageMetaFile, m.Kind)
	case !ValidID(m.ID):
		return fmt.Errorf("%s: id %q is not an issue or raft id", StageMetaFile, m.ID)
	case !hexRe.MatchString(m.BaseSHA):
		return fmt.Errorf("%s: base_sha %q is not a commit id", StageMetaFile, m.BaseSHA)
	case m.Root == "" || strings.HasPrefix(m.Root, "/") || strings.Contains("/"+m.Root+"/", "/../") || strings.Contains("/"+m.Root+"/", "/./"):
		return fmt.Errorf("%s: root %q is not a project root", StageMetaFile, m.Root)
	case m.ItemDir != ItemDirOf(m.Root, m.ID):
		return fmt.Errorf("%s: item_dir %q is not %s", StageMetaFile, m.ItemDir, ItemDirOf(m.Root, m.ID))
	case m.StageRef != StageRefPrefix+m.ID:
		return fmt.Errorf("%s: stage_ref %q is not %s%s", StageMetaFile, m.StageRef, StageRefPrefix, m.ID)
	}
	return nil
}

// EncodeStageMeta writes a stage's record: UTF-8 JSON, newline-terminated.
func EncodeStageMeta(m StageMeta) ([]byte, error) {
	if err := m.validate(); err != nil {
		return nil, err
	}
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(raw, '\n'), nil
}

// StageDirOf is the folder of id's stage under the main checkout.
func StageDirOf(mainRoot, id string) string {
	return filepath.Join(mainRoot, filepath.FromSlash(StageDirRel), id)
}

// ResolveStagePath is the file rel names in stageDir, refusing a path that leaves the stage by "..", an absolute path,
// a .git component or a link on the way (fail closed).
func ResolveStagePath(stageDir, rel string) (string, error) {
	if rel == "" || filepath.IsAbs(rel) || strings.HasPrefix(rel, "/") {
		return "", fmt.Errorf("%q is not a path inside the stage", rel)
	}
	for _, part := range strings.Split(filepath.ToSlash(rel), "/") {
		if part == "" || part == "." || part == ".." || strings.EqualFold(part, ".git") {
			return "", fmt.Errorf("%q leaves the stage or names %q", rel, part)
		}
	}
	full := filepath.Join(stageDir, filepath.FromSlash(rel))
	// every folder on the way that exists must be a real folder, not a link
	walk := stageDir
	parts := strings.Split(filepath.ToSlash(rel), "/")
	for i, part := range parts {
		walk = filepath.Join(walk, part)
		info, err := os.Lstat(walk)
		if err != nil {
			if os.IsNotExist(err) {
				break
			}
			return "", err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("%s is a link: a stage holds plain files", strings.Join(parts[:i+1], "/"))
		}
	}
	return full, nil
}

// LoadStage reads the record of the stage in stageDir.
func LoadStage(stageDir string) (StageMeta, error) {
	raw, err := os.ReadFile(filepath.Join(stageDir, StageMetaFile))
	if err != nil {
		return StageMeta{}, err
	}
	return ParseStageMeta(raw)
}

// FindStage finds id's stage under the main checkout: found is false when there is none.
func FindStage(mainRoot, id string) (StageMeta, string, bool, error) {
	dir := StageDirOf(mainRoot, id)
	if _, err := os.Stat(filepath.Join(dir, StageMetaFile)); err != nil {
		if os.IsNotExist(err) {
			return StageMeta{}, "", false, nil
		}
		return StageMeta{}, "", false, err
	}
	m, err := LoadStage(dir)
	if err != nil {
		return StageMeta{}, "", false, fmt.Errorf("%s: %w", dir, err)
	}
	if m.ID != id {
		return StageMeta{}, "", false, fmt.Errorf("%s holds %s's stage, not %s's", dir, m.ID, id)
	}
	return m, dir, true, nil
}

// StageOf reads the stage a stage variable names (a folder with a record), refusing one whose id is not id:
// `ZN_STAGE_DIR is <other>'s stage, not <id>'s`.
func StageOf(dir, id string) (StageMeta, error) {
	m, err := LoadStage(dir)
	if err != nil {
		return StageMeta{}, fmt.Errorf("%s=%s is no stage: %w", StageDirEnv, dir, err)
	}
	if id != "" && m.ID != id {
		return StageMeta{}, fmt.Errorf("%s is %s's stage, not %s's", StageDirEnv, m.ID, id)
	}
	return m, nil
}
