// Package stageproof parses, renders, hashes, and validates pre-merge staged.md proofs.
package stageproof

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

// File is the canonical staged-proof filename stored directly under an active raft directory.
const File = "staged.md"

// GateMode identifies which gate level a staged proof satisfied or a caller requires.
type GateMode string

const (
	// GateStatic indicates only static checks ran on the merged done tree.
	GateStatic GateMode = "static"
	// GateAffected indicates the affected gate ran on the merged done tree.
	GateAffected GateMode = "affected"
	// GateFull indicates the full gate ran on the merged done tree.
	GateFull GateMode = "full"
	// GatePromoted indicates only promoted acceptance specs ran (inside a spec run).
	GatePromoted GateMode = "promoted"
)

// Proof represents a parsed staged.md proof file.
type Proof struct {
	Raft string
	Main string
	Tree string
	Gate GateMode
	When string
}

var (
	kvLineRe    = regexp.MustCompile(`^([a-z]+):\s*(.*)$`)
	raftIDRe    = regexp.MustCompile(`^R[0-9]{4}$`)
	issueIDRe   = regexp.MustCompile(`^[fdc][0-9]{4}$`)
	sha1HexRe   = regexp.MustCompile(`^[0-9a-f]{40}$`)
	sha256HexRe = regexp.MustCompile(`^[0-9a-f]{64}$`)
	utcStampRe  = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z$`)
	lsTreeRecRe = regexp.MustCompile(`^([0-7]+) (\S+) ([0-9a-f]{40})\t(.+)$`)
)

// Parse strictly parses a 5-line staged.md proof, refusing empty, malformed, duplicate, or invalid fields.
func Parse(text string) (*Proof, error) {
	norm := strings.ReplaceAll(text, "\r\n", "\n")
	norm = strings.TrimSuffix(norm, "\n")
	if strings.TrimSpace(norm) == "" {
		return nil, fmt.Errorf("%s is empty", File)
	}
	seen := make(map[string]string, 5)
	for i, line := range strings.Split(norm, "\n") {
		line = strings.TrimSuffix(line, "\r")
		m := kvLineRe.FindStringSubmatch(line)
		if m == nil {
			return nil, fmt.Errorf("%s line %d is malformed: %q", File, i+1, line)
		}
		key, val := m[1], strings.TrimSpace(m[2])
		switch key {
		case "raft", "main", "tree", "gate", "when":
		default:
			return nil, fmt.Errorf("%s line %d has unknown key %q", File, i+1, key)
		}
		if _, dup := seen[key]; dup {
			return nil, fmt.Errorf("%s line %d has duplicate key %q", File, i+1, key)
		}
		if val == "" {
			return nil, fmt.Errorf("%s key %q is empty", File, key)
		}
		seen[key] = val
	}
	for _, req := range []string{"raft", "main", "tree", "gate", "when"} {
		if _, ok := seen[req]; !ok {
			return nil, fmt.Errorf("%s is missing required key %q", File, req)
		}
	}
	if !raftIDRe.MatchString(seen["raft"]) {
		return nil, fmt.Errorf("%s key %q is invalid raft id: %q", File, "raft", seen["raft"])
	}
	if !sha1HexRe.MatchString(seen["main"]) {
		return nil, fmt.Errorf("%s key %q must be 40 lowercase hex chars: %q", File, "main", seen["main"])
	}
	if !sha256HexRe.MatchString(seen["tree"]) {
		return nil, fmt.Errorf("%s key %q must be 64 lowercase hex chars: %q", File, "tree", seen["tree"])
	}
	gate := GateMode(seen["gate"])
	if gate != GateStatic && gate != GateAffected && gate != GateFull && gate != GatePromoted {
		return nil, fmt.Errorf("%s key %q must be %q, %q, %q or %q: %q", File, "gate", GateStatic, GateAffected, GateFull, GatePromoted, seen["gate"])
	}
	if !utcStampRe.MatchString(seen["when"]) {
		return nil, fmt.Errorf("%s key %q must be UTC RFC3339 (YYYY-MM-DDTHH:MM:SSZ): %q", File, "when", seen["when"])
	}
	if _, err := time.Parse(time.RFC3339, seen["when"]); err != nil {
		return nil, fmt.Errorf("%s key %q is not a valid timestamp: %w", File, "when", err)
	}
	return &Proof{
		Raft: seen["raft"],
		Main: seen["main"],
		Tree: seen["tree"],
		Gate: gate,
		When: seen["when"],
	}, nil
}

// Render formats a Proof as the canonical 5-line LF-terminated staged.md file.
func Render(p Proof) string {
	var b strings.Builder
	b.WriteString("raft: ")
	b.WriteString(p.Raft)
	b.WriteString("\nmain: ")
	b.WriteString(p.Main)
	b.WriteString("\ntree: ")
	b.WriteString(p.Tree)
	b.WriteString("\ngate: ")
	b.WriteString(string(p.Gate))
	b.WriteString("\nwhen: ")
	b.WriteString(p.When)
	b.WriteByte('\n')
	return b.String()
}

func splitLsTree(lsTreeText string) []string {
	if lsTreeText == "" {
		return nil
	}
	sep := "\n"
	if strings.ContainsRune(lsTreeText, '\x00') {
		sep = "\x00"
	}
	return strings.Split(lsTreeText, sep)
}

// CandidateDocPaths returns sorted unique active issue doc paths under raftRoot from ls-tree output.
func CandidateDocPaths(lsTreeText, raftRoot string) []string {
	root := strings.TrimSuffix(raftRoot, "/")
	prefix := root + "/issues/active/"
	seen := make(map[string]bool)
	out := make([]string, 0)
	for _, rec := range splitLsTree(lsTreeText) {
		if rec == "" {
			continue
		}
		m := lsTreeRecRe.FindStringSubmatch(rec)
		if m == nil {
			continue
		}
		path := m[4]
		rest, ok := strings.CutPrefix(path, prefix)
		if !ok {
			continue
		}
		folder, file, ok := strings.Cut(rest, "/")
		if !ok || strings.Contains(file, "/") || !issueIDRe.MatchString(folder) || file != folder+".md" {
			continue
		}
		if !seen[path] {
			seen[path] = true
			out = append(out, path)
		}
	}
	slices.Sort(out)
	return out
}

func frontmatterRaft(doc string) string {
	norm := strings.ReplaceAll(doc, "\r\n", "\n")
	if !strings.HasPrefix(norm, "---\n") {
		return ""
	}
	rest := norm[4:]
	end := strings.Index(rest, "\n---")
	if end < 0 {
		return ""
	}
	header := rest[:end]
	for _, line := range strings.Split(header, "\n") {
		k, v, ok := strings.Cut(line, ":")
		if !ok || strings.TrimSpace(k) != "raft" {
			continue
		}
		val := strings.TrimSpace(v)
		val = strings.Trim(val, `"'`)
		return strings.TrimSpace(val)
	}
	return ""
}

// MemberDirsFromDocs returns sorted unique active member directories under raftRoot whose frontmatter raft equals raftID.
func MemberDirsFromDocs(docsByPath map[string]string, raftRoot, raftID string) []string {
	root := strings.TrimSuffix(raftRoot, "/")
	prefix := root + "/issues/active/"
	seen := make(map[string]bool)
	out := make([]string, 0)
	for path, doc := range docsByPath {
		rest, ok := strings.CutPrefix(path, prefix)
		if !ok {
			continue
		}
		folder, file, ok := strings.Cut(rest, "/")
		if !ok || strings.Contains(file, "/") || !issueIDRe.MatchString(folder) || file != folder+".md" {
			continue
		}
		if frontmatterRaft(doc) != raftID {
			continue
		}
		dir := prefix + folder
		if !seen[dir] {
			seen[dir] = true
			out = append(out, dir)
		}
	}
	slices.Sort(out)
	return out
}

// NonApprovalTreeHash hashes ls-tree records excluding only raftDir/staged.md and each member's approval.md and provenance.md.
func NonApprovalTreeHash(lsTreeText, raftDir string, memberDirs []string) (string, error) {
	if lsTreeText == "" {
		return "", fmt.Errorf("%s tree hash input is empty", File)
	}
	excluded := make(map[string]bool, 1+2*len(memberDirs))
	if r := strings.TrimSuffix(raftDir, "/"); r != "" {
		excluded[r+"/"+File] = true
	}
	for _, md := range memberDirs {
		if m := strings.TrimSuffix(md, "/"); m != "" {
			excluded[m+"/approval.md"] = true
			excluded[m+"/provenance.md"] = true
		}
	}
	kept := make([]string, 0)
	parsed := 0
	for _, rec := range splitLsTree(lsTreeText) {
		if rec == "" {
			continue
		}
		m := lsTreeRecRe.FindStringSubmatch(rec)
		if m == nil {
			return "", fmt.Errorf("%s tree hash saw malformed ls-tree record: %q", File, rec)
		}
		parsed++
		if !excluded[m[4]] {
			kept = append(kept, rec)
		}
	}
	if parsed == 0 {
		return "", fmt.Errorf("%s tree hash input contained no ls-tree records", File)
	}
	slices.Sort(kept)
	sum := sha256.Sum256([]byte(strings.Join(kept, "\n")))
	return hex.EncodeToString(sum[:]), nil
}

func gateRank(g GateMode) int {
	switch g {
	case GateStatic:
		return 1
	case GateAffected:
		return 2
	case GateFull:
		return 3
	default:
		return 0
	}
}

// Matches reports whether proof matches raftID, treeHash, mainSHA, and satisfies requiredGate monotonically.
func Matches(proof *Proof, raftID, treeHash, mainSHA string, requiredGate GateMode) bool {
	if proof == nil || treeHash == "" || mainSHA == "" {
		return false
	}
	if proof.Raft != raftID || proof.Tree != treeHash || proof.Main != mainSHA {
		return false
	}
	if requiredGate == GatePromoted {
		return true
	}
	pr, rr := gateRank(proof.Gate), gateRank(requiredGate)
	return pr > 0 && rr > 0 && pr >= rr
}
