// Package escalation implements the zn block, zn resolve, and zn rulings CLI commands (c0250).
package escalation

import (
	"fmt"
	"path"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/stateutil"
	"znile/internal/escalation"
	"znile/internal/frontmatter"
	"znile/internal/publish"
	"znile/internal/store"
)

// Edits is the result of a pure escalation publish builder.
type Edits struct {
	Changes []publish.Change
	NewID   string
	Emptied string // "", "done", or "retired"
}

// BlockArgs supplies the inputs to BlockEdits.
type BlockArgs struct {
	ID              string
	Reason          string
	Stage           string
	Avoidable       string
	AvoidableReason string
	CheckCost       bool
	CheckCostSet    bool
	StatusStamp     string
	StampedNote     string
	Refile          bool
	ActiveMembers   []string
}

// ResolveArgs supplies the inputs to ResolveEdits.
type ResolveArgs struct {
	ID          string
	Decision    string
	Plan        escalation.Plan
	Note        escalation.Note
	ResolvedTxt string
	StatusStamp string
	NewStamp    string
	Actor       string
	Detail      string
	NowUTC      string
	Today       string
	Answer      string
	Said        string
	SplitTitle  string
	SplitSlug   string
}

func deleteFrontKey(text, key string) (string, error) {
	fm, err := frontmatter.Parse(text)
	if err != nil {
		return "", err
	}
	fm.Delete(key)
	return fm.Format(), nil
}

func setFrontKey(text, key, val string) (string, error) {
	return frontmatter.SetField(text, key, val)
}

func existingNamesInDir(paths []string, dir string) []string {
	prefix := dir + "/"
	var names []string
	for _, p := range paths {
		if strings.HasPrefix(p, prefix) {
			rest := strings.TrimPrefix(p, prefix)
			if !strings.Contains(rest, "/") {
				names = append(names, rest)
			}
		}
	}
	return names
}

// BlockEdits builds the pure publish changes for blocking an item or re-filing its note.
func BlockEdits(snap publish.Snapshot, a BlockArgs) (Edits, error) {
	docPath := stateutil.DocPath(snap.Paths, a.ID)
	if docPath == "" {
		return Edits{}, fmt.Errorf("%s is not on origin/main", a.ID)
	}
	_, _, root, _ := publish.ItemPath(docPath)
	srcDir := path.Dir(docPath)
	isRaft := store.IsRaftID(a.ID)
	isActive := stateutil.StateOfPath(docPath) == store.StateActive

	if a.Refile {
		var changes []publish.Change
		notePath := srcDir + "/" + escalation.FileName
		if origNote, ok, _ := snap.Read(notePath); ok {
			if parsed, perr := escalation.Parse(origNote); perr == nil && parsed.Resolution != nil {
				arch := escalation.NextArchive(existingNamesInDir(snap.Paths, srcDir))
				changes = append(changes, publish.Change{Path: srcDir + "/" + arch, Content: origNote})
			}
		}
		changes = append(changes, publish.Change{Path: notePath, Content: a.StampedNote})
		return Edits{Changes: changes}, nil
	}

	var changes []publish.Change

	if isRaft && isActive {
		moveIDs := append([]string{a.ID}, a.ActiveMembers...)
		dirs := make(map[string]string, len(moveIDs))
		sources := make(map[string]string, len(moveIDs))
		for _, mid := range moveIDs {
			mp := stateutil.DocPath(snap.Paths, mid)
			if mp == "" {
				return Edits{}, fmt.Errorf("%s is not on origin/main", mid)
			}
			sources[mid] = path.Dir(mp)
			_, _, mroot, _ := publish.ItemPath(mp)
			kind := store.KindIssue
			if store.IsRaftID(mid) {
				kind = store.KindRaft
			}
			dirs[mid] = store.DirFor(kind, store.StateBacklog, mid, mroot)
		}
		var priorNote string
		hasPriorNote := false
		for _, p := range snap.Paths {
			fid, rel, _, ok := publish.ItemPath(p)
			if !ok || sources[fid] != path.Dir(p) {
				continue
			}
			text, exists, err := snap.Read(p)
			if err != nil || !exists {
				return Edits{}, fmt.Errorf("cannot read %s on origin/main", p)
			}
			if fid == a.ID && rel == escalation.FileName {
				priorNote = text
				hasPriorNote = true
				continue
			}
			switch rel {
			case fid + ".md":
				text, err = setFrontKey(text, "status", a.StatusStamp)
				if err != nil {
					return Edits{}, err
				}
				text, err = setFrontKey(text, "blocked", a.Reason)
				if err != nil {
					return Edits{}, err
				}
			case "check.sh":
				text = publish.RewriteCheckPaths(text, dirs)
			}
			changes = append(changes, publish.Change{
				Path:    dirs[fid] + "/" + rel,
				From:    p,
				Content: text,
			})
		}
		dstRaftDir := dirs[a.ID]
		if hasPriorNote {
			arch := escalation.NextArchive(existingNamesInDir(snap.Paths, srcDir))
			changes = append(changes, publish.Change{
				Path:    dstRaftDir + "/" + arch,
				From:    srcDir + "/" + escalation.FileName,
				Content: priorNote,
			})
		}
		changes = append(changes, publish.Change{
			Path:    dstRaftDir + "/" + escalation.FileName,
			Content: a.StampedNote,
		})
		return Edits{Changes: changes}, nil
	}

	// Backlog item (preparing issue or draft raft).
	origDoc, ok, err := snap.Read(docPath)
	if err != nil || !ok {
		return Edits{}, fmt.Errorf("cannot read %s on origin/main", docPath)
	}
	nextDoc, err := setFrontKey(origDoc, "status", a.StatusStamp)
	if err != nil {
		return Edits{}, err
	}
	nextDoc, err = setFrontKey(nextDoc, "blocked", a.Reason)
	if err != nil {
		return Edits{}, err
	}
	changes = append(changes, publish.Change{Path: docPath, Content: nextDoc})

	notePath := srcDir + "/" + escalation.FileName
	if origNote, hasOrig, _ := snap.Read(notePath); hasOrig {
		arch := escalation.NextArchive(existingNamesInDir(snap.Paths, srcDir))
		changes = append(changes, publish.Change{Path: srcDir + "/" + arch, Content: origNote})
	}
	changes = append(changes, publish.Change{Path: notePath, Content: a.StampedNote})
	_ = root
	return Edits{Changes: changes}, nil
}

// ResolveEdits builds the pure publish changes for resolving a blocked item.
func ResolveEdits(snap publish.Snapshot, a ResolveArgs) (Edits, error) {
	docPath := stateutil.DocPath(snap.Paths, a.ID)
	if docPath == "" {
		return Edits{}, fmt.Errorf("%s is not on origin/main", a.ID)
	}
	_, _, root, _ := publish.ItemPath(docPath)
	srcDir := path.Dir(docPath)
	isRaft := store.IsRaftID(a.ID)

	origDoc, ok, err := snap.Read(docPath)
	if err != nil || !ok {
		return Edits{}, fmt.Errorf("cannot read %s on origin/main", docPath)
	}
	origFM := cli.LenientFront(origDoc)

	var changes []publish.Change
	var newID string
	var emptied string

	// Handle split issue creation first if needed.
	if a.Plan.WriteScope {
		used := collectAllIDs(snap.Paths)
		n, _, counterChange, rerr := stateutil.ReserveID("issue", used, snap.Read, snap.Counter)
		if rerr != nil {
			return Edits{}, rerr
		}
		if counterChange != nil {
			changes = append(changes, *counterChange)
		}
		targetType := origFM["type"]
		if isRaft && a.Note.Header.Layer != "" {
			if lp := stateutil.DocPath(snap.Paths, a.Note.Header.Layer); lp != "" {
				if ldoc, lok, _ := snap.Read(lp); lok {
					if lt := cli.LenientFront(ldoc)["type"]; lt != "" {
						targetType = lt
					}
				}
			}
		}
		prefix := "c"
		switch targetType {
		case "feature":
			prefix = "f"
		case "defect":
			prefix = "d"
		default:
			targetType = "chore"
		}
		if strings.TrimSpace(a.SplitTitle) == "" {
			return Edits{}, fmt.Errorf("split requires a non-empty --title")
		}
		if strings.ContainsAny(a.SplitTitle, "\r\n") {
			return Edits{}, fmt.Errorf("split --title must be a single line")
		}
		newID = fmt.Sprintf("%s%04d", prefix, n)
		slug := a.SplitSlug
		if slug == "" {
			slug = uniqueSlug(snap, slugify(a.SplitTitle))
		}
		newDir := store.DirFor(store.KindIssue, store.StateBacklog, newID, root)
		newDoc := fmt.Sprintf("---\nid: %s\ntype: %s\ntitle: %s\nslug: %s\nraft:\ndepends_on: []\nemergent: false\nidea: unchallenged\nstatus: %s\ndesign: draft\ncreated: %s\n---\n\n# %s: %s\n\n## Problem\nSplit from %s.\n\n## Solution\nTBD.\n",
			newID, targetType, a.SplitTitle, slug, a.NewStamp, a.Today, newID, a.SplitTitle, a.ID)
		newCheck := "#!/usr/bin/env bash\nset -euo pipefail\nHERE=\"$(cd \"$(dirname \"${BASH_SOURCE[0]}\")\" && pwd -P)\"\nsource \"$(git -C \"$HERE\" rev-parse --show-toplevel)/z-nile/lib/ac.sh\"\nfinish\n"
		changes = append(changes,
			publish.Change{Path: newDir + "/" + newID + ".md", Content: newDoc},
			publish.Change{Path: newDir + "/check.sh", Content: newCheck, Mode: "100755"},
		)
	}

	// Build updated provenance for the resolved item.
	provPath := srcDir + "/provenance.md"
	origProv, hasProv, _ := snap.Read(provPath)
	nextProv, err := stateutil.RecordProvenance(origProv, hasProv, a.ID, "unblocked", a.Actor, a.Detail, a.NowUTC)
	if err != nil {
		return Edits{}, err
	}

	if !isRaft {
		nextDoc, err := setFrontKey(origDoc, "status", a.StatusStamp)
		if err != nil {
			return Edits{}, err
		}
		nextDoc, err = deleteFrontKey(nextDoc, "blocked")
		if err != nil {
			return Edits{}, err
		}
		if a.Plan.SetDesignDraft {
			nextDoc, err = setFrontKey(nextDoc, "design", "draft")
			if err != nil {
				return Edits{}, err
			}
		}
		if a.Plan.WriteDecided {
			line := escalation.DecidedLine(a.Today, a.Answer, a.Said)
			nextDoc, err = escalation.InsertIntoProblem(nextDoc, line)
			if err != nil {
				return Edits{}, err
			}
		}
		if a.Plan.WriteScope {
			words := a.Said
			if words == "" {
				words = a.Answer
			}
			if words == "" {
				words = a.SplitTitle
			}
			line := escalation.ScopeLine(a.Today, words, newID)
			nextDoc, err = escalation.InsertIntoProblem(nextDoc, line)
			if err != nil {
				return Edits{}, err
			}
		}
		changes = append(changes,
			publish.Change{Path: docPath, Content: nextDoc},
			publish.Change{Path: srcDir + "/" + escalation.FileName, Content: a.ResolvedTxt},
			publish.Change{Path: provPath, Content: nextProv},
		)
		return Edits{Changes: changes, NewID: newID}, nil
	}

	// Raft resolve.
	nextRaftDoc, err := setFrontKey(origDoc, "status", a.StatusStamp)
	if err != nil {
		return Edits{}, err
	}
	nextRaftDoc, err = deleteFrontKey(nextRaftDoc, "blocked")
	if err != nil {
		return Edits{}, err
	}

	members := frontmatter.IDList(origFM["issues"])
	layerID := a.Note.Header.Layer
	reviewUpdates := make(map[string]string)

	var remainingMembers []string
	hasDoneMember := false
	hasBacklogMember := false

	if a.Note.Header.From == "active" {
		for _, mid := range members {
			mp := stateutil.DocPath(snap.Paths, mid)
			if mp == "" {
				continue
			}
			mState := stateutil.StateOfPath(mp)
			if mState == store.StateDone {
				hasDoneMember = true
				remainingMembers = append(remainingMembers, mid)
				continue
			}
			mDoc, mOK, merr := snap.Read(mp)
			if merr != nil || !mOK {
				return Edits{}, fmt.Errorf("cannot read %s on origin/main", mp)
			}
			if a.Plan.Unfold && mid == layerID {
				nextM, err := setFrontKey(mDoc, "status", a.NewStamp)
				if err != nil {
					return Edits{}, err
				}
				nextM, err = deleteFrontKey(nextM, "blocked")
				if err != nil {
					return Edits{}, err
				}
				nextM, err = setFrontKey(nextM, "raft", "")
				if err != nil {
					return Edits{}, err
				}
				if a.Plan.SetDesignDraft {
					nextM, err = setFrontKey(nextM, "design", "draft")
					if err != nil {
						return Edits{}, err
					}
				}
				if a.Plan.WriteScope {
					words := a.Said
					if words == "" {
						words = a.Answer
					}
					if words == "" {
						words = a.SplitTitle
					}
					line := escalation.ScopeLine(a.Today, words, newID)
					nextM, err = escalation.InsertIntoProblem(nextM, line)
					if err != nil {
						return Edits{}, err
					}
				}
				mDir := path.Dir(mp)
				mNotePath := mDir + "/" + escalation.FileName
				if prevMNote, hasPrev, _ := snap.Read(mNotePath); hasPrev {
					archName := escalation.NextArchive(existingNamesInDir(snap.Paths, mDir))
					changes = append(changes, publish.Change{Path: mDir + "/" + archName, Content: prevMNote})
				}
				changes = append(changes,
					publish.Change{Path: mp, Content: nextM},
					publish.Change{Path: mNotePath, Content: a.ResolvedTxt},
				)
				continue
			}

			hasBacklogMember = true
			remainingMembers = append(remainingMembers, mid)
			nextM, err := setFrontKey(mDoc, "status", a.StatusStamp)
			if err != nil {
				return Edits{}, err
			}
			nextM, err = deleteFrontKey(nextM, "blocked")
			if err != nil {
				return Edits{}, err
			}
			if a.Plan.WriteDecided && mid == layerID {
				line := escalation.DecidedLine(a.Today, a.Answer, a.Said)
				nextM, err = escalation.InsertIntoProblem(nextM, line)
				if err != nil {
					return Edits{}, err
				}
				if a.Plan.Regroup {
					gmap, _ := stateutil.ParseGrouped(origFM["grouped"])
					if oldHash := gmap[mid]; oldHash != "" {
						mDir := path.Dir(mp)
						mFiles := stateutil.TreeFolderFiles(snap.Paths, snap.Read, mDir)
						mFiles[mid+".md"] = nextM
						newHash := stateutil.RecordHash(mid, mFiles)
						nextRaftDoc = escalation.RerecordGrouped(nextRaftDoc, mid, oldHash, newHash)
						// Update design-review-NNN.md files in raft folder.
						for _, rp := range snap.Paths {
							fid, rel, _, ok := publish.ItemPath(rp)
							if !ok || fid != a.ID || !strings.HasPrefix(rel, "design-review-") || !strings.HasSuffix(rel, ".md") {
								continue
							}
							rtxt, rok, _ := snap.Read(rp)
							if !rok {
								continue
							}
							updated := escalation.RerecordGrouped(rtxt, mid, oldHash, newHash)
							if updated != rtxt {
								reviewUpdates[rp] = updated
							}
						}
					}
				}
			}
			changes = append(changes, publish.Change{Path: mp, Content: nextM})
		}
		if a.Plan.Unfold {
			nextRaftDoc, err = setFrontKey(nextRaftDoc, "issues", "["+strings.Join(remainingMembers, ", ")+"]")
			if err != nil {
				return Edits{}, err
			}
		}
	}

	// If raft was emptied by Unfold, move it to done/ (if any member landed) or retired/ (retired: emptied).
	if a.Note.Header.From == "active" && a.Plan.Unfold && !hasBacklogMember {
		var dstDir string
		if hasDoneMember {
			dstDir = store.DirFor(store.KindRaft, store.StateDone, a.ID, root)
			emptied = "done"
		} else {
			dstDir = root + "/rafts/retired/" + a.ID
			emptied = "retired"
			nextRaftDoc, err = setFrontKey(nextRaftDoc, "retired", "emptied")
			if err != nil {
				return Edits{}, err
			}
		}
		dirs := map[string]string{a.ID: dstDir}
		for _, p := range snap.Paths {
			fid, rel, _, ok := publish.ItemPath(p)
			if !ok || fid != a.ID || path.Dir(p) != srcDir {
				continue
			}
			text, exists, rerr := snap.Read(p)
			if rerr != nil || !exists {
				return Edits{}, fmt.Errorf("cannot read %s on origin/main", p)
			}
			switch rel {
			case a.ID + ".md":
				text = nextRaftDoc
			case escalation.FileName:
				text = a.ResolvedTxt
			case "check.sh":
				text = publish.RewriteCheckPaths(text, dirs)
			case "provenance.md":
				text = nextProv
			}
			changes = append(changes, publish.Change{
				Path:    dstDir + "/" + rel,
				From:    p,
				Content: text,
			})
		}
		if !hasProv {
			changes = append(changes, publish.Change{
				Path:    dstDir + "/provenance.md",
				Content: nextProv,
			})
		}
		return Edits{Changes: changes, NewID: newID, Emptied: emptied}, nil
	}

	changes = append(changes,
		publish.Change{Path: docPath, Content: nextRaftDoc},
		publish.Change{Path: srcDir + "/" + escalation.FileName, Content: a.ResolvedTxt},
		publish.Change{Path: provPath, Content: nextProv},
	)
	for rp, rtxt := range reviewUpdates {
		changes = append(changes, publish.Change{Path: rp, Content: rtxt})
	}
	return Edits{Changes: changes, NewID: newID}, nil
}

func collectAllIDs(paths []string) []string {
	seen := make(map[string]bool)
	var out []string
	for _, p := range paths {
		if id, _, _, ok := publish.ItemPath(p); ok && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

func slugify(title string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(title) {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			prevDash = false
		default:
			if b.Len() > 0 && !prevDash {
				b.WriteByte('-')
				prevDash = true
			}
		}
	}
	s := strings.Trim(b.String(), "-")
	if s == "" {
		return "split-issue"
	}
	return s
}

func uniqueSlug(snap publish.Snapshot, base string) string {
	used := make(map[string]bool)
	for _, p := range snap.Paths {
		id, rel, _, ok := publish.ItemPath(p)
		if !ok || rel != id+".md" {
			continue
		}
		if text, rok, _ := snap.Read(p); rok {
			if sl := strings.TrimSpace(cli.LenientFront(text)["slug"]); sl != "" {
				used[sl] = true
			}
		}
	}
	if !used[base] {
		return base
	}
	for i := 2; ; i++ {
		cand := fmt.Sprintf("%s-%d", base, i)
		if !used[cand] {
			return cand
		}
	}
}
