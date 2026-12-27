// Package idutil gives a tracker's items new ids: it plans the numbers, moves the folders, rewrites every reference and keeps the
// records that hash what it rewrote. `renumber`, `compact` and `remap` share it.
package idutil

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/projects"
)

// Plan numbers each space from 1 in the order of the old numbers. A number that issue prefixes share goes c, then d, then f.
func Plan(list []string) map[string]string {
	out := make(map[string]string, len(list))
	for _, space := range []string{"issue", "raft"} {
		mine := make([]string, 0, len(list))
		for _, id := range list {
			if got, ok := guardutil.SpaceOf(id); ok && got == space {
				mine = append(mine, id)
			}
		}
		sort.SliceStable(mine, func(i, j int) bool {
			if a, b := mine[i][1:], mine[j][1:]; a != b {
				return a < b // four digits each: their order as texts is their order as numbers
			}
			return mine[i][0] < mine[j][0]
		})
		for i, id := range mine {
			out[id] = fmt.Sprintf("%c%04d", id[0], i+1)
		}
	}
	return out
}

func isWord(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// Rewrite replaces every whole id that idMap names, in one pass: a chain like c0100 -> c0010 -> c0001 never runs.
func Rewrite(text string, idMap map[string]string) string {
	var b strings.Builder
	last := 0
	for i := 0; i < len(text); {
		if !isWord(text[i]) {
			i++
			continue
		}
		from := i
		for i < len(text) && isWord(text[i]) {
			i++
		}
		if i-from != 5 {
			continue
		}
		if to, ok := idMap[text[from:i]]; ok {
			b.WriteString(text[last:from])
			b.WriteString(to)
			last = i
		}
	}
	if last == 0 {
		return text
	}
	b.WriteString(text[last:])
	return b.String()
}

const acceptancePath = "tests/acceptance/"

// startsToken reports whether a path that begins at i begins there, and is not the tail of `{dir}/…`, `$PWD/…` or a longer name.
func startsToken(text string, i int) bool {
	return i == 0 || !isWord(text[i-1]) && !strings.ContainsRune("_/.}$-", rune(text[i-1]))
}

// RewritePaths rewrites the ids in tests/acceptance/<id> paths that start a token, alone or under one of homes, in one pass.
func RewritePaths(text string, idMap map[string]string, homes []string) string {
	var b strings.Builder
	last := 0
	for at := 0; ; {
		next := strings.Index(text[at:], acceptancePath)
		if next < 0 {
			break
		}
		from := at + next
		id := from + len(acceptancePath)
		at = from + 1
		if id+5 > len(text) || id+5 < len(text) && isWord(text[id+5]) {
			continue
		}
		to, ok := idMap[text[id:id+5]]
		if !ok {
			continue
		}
		starts := startsToken(text, from) || slices.ContainsFunc(homes, func(home string) bool {
			return strings.HasSuffix(text[:from], home+"/") && startsToken(text, from-len(home)-1)
		})
		if starts {
			b.WriteString(text[last:id])
			b.WriteString(to)
			last = id + 5
		}
	}
	if last == 0 {
		return text
	}
	b.WriteString(text[last:])
	return b.String()
}

// RewritesIDs reports whether every id in the file at path is rewritten: the .md and .sh files under a project root, and a project
// home's architecture.md and game-design.md. Elsewhere only acceptance paths are.
func RewritesIDs(path string, roots, homes []string) bool {
	if _, _, ok := projects.RootOf(path, roots); ok && (strings.HasSuffix(path, ".md") || strings.HasSuffix(path, ".sh")) {
		return true
	}
	return slices.ContainsFunc(homes, func(home string) bool {
		return path == home+"/architecture.md" || path == home+"/game-design.md"
	})
}

// FormatMap writes a compaction's map, its ids sorted, under a comment line.
func FormatMap(idMap map[string]string, header string) string {
	var b strings.Builder
	b.WriteString("# " + header + "\n")
	for _, old := range guardutil.SortedKeys(idMap) {
		b.WriteString(old + " " + idMap[old] + "\n")
	}
	return b.String()
}

// ResealRework is stateutil.ResealRework, for the callers of this package.
func ResealRework(text, oldContractHash, newContractHash, oldDesignHash, newDesignHash string) (string, bool) {
	return stateutil.ResealRework(text, oldContractHash, newContractHash, oldDesignHash, newDesignHash)
}
