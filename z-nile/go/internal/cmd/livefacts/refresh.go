package livefacts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/fsx"
)

// writeFacts replaces dir/name whole, through a temporary file and a rename, and makes dir when it is missing.
func writeFacts(dir, name string, content []byte) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return fsx.ReplaceFile(filepath.Join(dir, name), content, 0o644)
}

// WriteApprovals replaces dir/approvals.json with f.
func WriteApprovals(dir string, f ApprovalFacts) error {
	content, err := EncodeApprovals(f)
	if err != nil {
		return err
	}
	return writeFacts(dir, FactsFile, content)
}

// WriteThemes writes dir/themes.json from the model and the approval facts beside it, when they read.
func WriteThemes(dir string, m TrackerModel, commit string) error {
	var waiting *Waiting
	units := map[string]bool{}
	if raw, err := os.ReadFile(filepath.Join(dir, FactsFile)); err == nil {
		// facts of another version or shape read as none: the overview says that no approval facts were read
		if got, err := WaitingFromJSON(raw); err == nil {
			waiting, units = &got, got.Units
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	content, err := EncodeThemeFacts(BuildThemeFacts(ThemeInput{
		At:      time.Now().Unix(),
		Themes:  m.Themes,
		Units:   ThemeUnits(m, units),
		Waiting: waiting,
		Live:    m.Live,
		Commit:  commit,
	}))
	if err != nil {
		return err
	}
	return writeFacts(dir, ThemesFile, content)
}

// RefreshThemes writes the themes facts where the live layer reads them and wakes its listeners. An error leaves the file that is
// there alone: it is an older, complete write whose own time and commit say how old. It does nothing when the live layer is off.
func RefreshThemes(ctx context.Context, env guardutil.Env, root string, m TrackerModel, commit string) error {
	dir := LiveDir(root, env.Environ)
	if dir == "" {
		return nil
	}
	if err := WriteThemes(dir, m, commit); err != nil {
		return err
	}
	stateutil.LiveFactsPoke(ctx, env, "themes")
	return nil
}

// PriorOf returns the signatures of the units index at path: sig of its content, pre of its inputs. ok is false unless it is a
// regular file of its own, small enough and valid, so that anything else is replaced.
func PriorOf(path string) (sig, pre string, ok bool) {
	raw, err := readPrior(path)
	if err != nil {
		return "", "", false
	}
	var doc struct {
		Sig   *string         `json:"sig"`
		Pre   json.RawMessage `json:"pre"`
		Units json.RawMessage `json:"units"`
	}
	if json.Unmarshal(raw, &doc) != nil || doc.Sig == nil || len(doc.Units) == 0 || string(doc.Units) == "null" {
		return "", "", false
	}
	if _, err := UnmarshalArrayOrEmptyObject[json.RawMessage](doc.Units); err != nil {
		return "", "", false
	}
	if json.Unmarshal(doc.Pre, &pre) != nil {
		pre = "" // an index without its inputs' signature is built again
	}
	return *doc.Sig, pre, true
}

// WriteUnits writes dir/units.json unless it says the same already, and returns whether it wrote.
func WriteUnits(dir string, in UnitsInput) (bool, error) {
	facts, err := BuildUnits(in)
	if err != nil {
		return false, err
	}
	if sig, pre, ok := PriorOf(filepath.Join(dir, UnitsFile)); ok && sig == facts.Sig && pre == facts.Pre {
		return false, nil
	}
	content, err := EncodeUnits(facts)
	if err != nil {
		return false, err
	}
	return true, writeFacts(dir, UnitsFile, content)
}

// deletedDocs are the tracker folders whose deleted documents make a stub: a test fixture's issues/ folder is no tracker.
var deletedDocs = []string{
	":(glob).trackers/*/issues/**",
	":(glob).trackers/*/rafts/**",
	":(glob)**/.tracker/issues/**",
	":(glob)**/.tracker/rafts/**",
	":(glob)tracker/issues/**",
	":(glob)tracker/rafts/**",
}

// deletionLog runs git log over the commits that deleted a document; renames are not detected, so a move is a delete and an add.
func deletionLog(ctx context.Context, env guardutil.Env, root, format, extra string) (string, error) {
	args := append([]string{"log", "--no-renames", "--diff-filter=D", "--format=" + format, extra, "--"}, deletedDocs...)
	out, stderr, code, err := cli.GitRun(ctx, root, env.Environ, args...)
	if err != nil {
		return "", err
	}
	if code != 0 {
		return "", fmt.Errorf("git log of deleted documents failed (%d): %s", code, strings.TrimSpace(stderr))
	}
	return out, nil
}

// readFirst returns the text of the first of rels that is a file under root, "" when none is.
func readFirst(root string, rels []string) (string, error) {
	for _, rel := range rels {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err == nil {
			return string(raw), nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
	}
	return "", nil
}

// RefreshUnits writes the units index where the live layer reads it and wakes its listeners, only when it changed. It runs in the
// main checkout only (a branch's tracker is not the app's), and an error leaves the file that is there alone.
func RefreshUnits(ctx context.Context, env guardutil.Env, root string, m TrackerModel, commit string) error {
	dir := LiveDir(root, env.Environ)
	if dir == "" {
		return nil
	}
	if main, err := cli.InMainCheckout(ctx, root, env.Environ); err != nil || !main {
		return nil // anything git cannot say is no
	}
	var templates []string
	for _, rel := range []string{"z-nile/templates/issue/doc.md", "z-nile/templates/raft/doc.md"} {
		text, err := readFirst(root, []string{rel})
		if err != nil {
			return err
		}
		if text != "" {
			templates = append(templates, text)
		}
	}
	mapText, err := readFirst(root, guardutil.MapFiles)
	if err != nil {
		return err
	}
	head, err := deletionLog(ctx, env, root, "%H", "-1")
	if err != nil {
		head = "" // the full log below reports what is wrong with git
	}
	pre := InputsSig(m, strings.TrimSpace(head), strings.Join(templates, "\x00"), mapText)
	if _, prior, ok := PriorOf(filepath.Join(dir, UnitsFile)); ok && prior == pre {
		return nil // nothing it is made from changed
	}
	log, err := deletionLog(ctx, env, root, "@@%x09%cs%x09%s", "--name-only")
	if err != nil {
		return err
	}
	renamed, ok := guardutil.ParseMap(mapText)
	if !ok {
		renamed = nil // a map that does not parse names no new ids; the audit reports it
	}
	wrote, err := WriteUnits(dir, UnitsInput{
		At:        time.Now().Unix(),
		Commit:    commit,
		Pre:       pre,
		Model:     m,
		Templates: TemplateComments(templates),
		Withdrawn: ParseWithdrawn(log, m.existing(), renamed),
	})
	if err != nil {
		return err
	}
	if wrote {
		stateutil.LiveFactsPoke(ctx, env, "units")
	}
	return nil
}
