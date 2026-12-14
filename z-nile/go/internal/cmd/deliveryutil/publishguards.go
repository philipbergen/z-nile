package deliveryutil

import (
	"fmt"
	"regexp"
	"strings"

	"znile/internal/cmd/guardutil"
	"znile/internal/publish"
	"znile/internal/store"
)

var (
	frontLineKeyRe = regexp.MustCompile(`^([A-Za-z0-9_]+):`)
	frontLineKVRe  = regexp.MustCompile(`^([A-Za-z0-9_]+):[ ]*(.*?)[ ]*$`)
)

type rawFrontParts struct {
	keys  map[string]string
	body  string
	lines []string
}

func parseRawFrontParts(text string) (*rawFrontParts, bool) {
	if !strings.HasPrefix(text, "---\n") {
		return nil, false
	}
	rest := text[len("---\n"):]
	idx := strings.Index(rest, "\n---\n")
	if idx < 0 {
		return nil, false
	}
	block := rest[:idx]
	body := rest[idx+len("\n---\n"):]
	lines := strings.Split(block, "\n")
	keys := make(map[string]string, len(lines))
	for _, line := range lines {
		m := frontLineKeyRe.FindStringSubmatch(line)
		if m != nil {
			k := m[1]
			if _, dup := keys[k]; dup {
				return nil, false
			}
			v := ""
			if kvm := frontLineKVRe.FindStringSubmatch(line); kvm != nil {
				v = strings.TrimRight(kvm[2], " \t")
			}
			keys[k] = v
		}
	}
	return &rawFrontParts{keys: keys, body: body, lines: lines}, true
}

// LightClaimValidator returns a publish.GuardOptions.ValidateMovedDoc callback enforcing publish.luau's lightClaim rules.
func LightClaimValidator(counter string) func(publish.Change, string, []publish.Change, map[string]string, func(string) (string, bool, error)) (bool, error) {
	if counter == "" {
		counter = publish.CounterFile
	}
	count := 0
	return func(c publish.Change, old string, all []publish.Change, onOrigin map[string]string, read func(string) (string, bool, error)) (bool, error) {
		id, _, _, okPath := publish.ItemPath(c.From)
		if !okPath {
			return false, nil
		}
		beforeFront, okB := parseRawFrontParts(old)
		afterFront, okA := parseRawFrontParts(c.Content)
		if !okB || !okA {
			return false, nil
		}
		before, after := beforeFront.keys, afterFront.keys
		beforeRaft, hasBeforeRaft := before["raft"]
		afterRaft, hasAfterRaft := after["raft"]
		if !hasBeforeRaft || !hasAfterRaft || beforeRaft == afterRaft {
			return false, nil
		}
		why := fmt.Sprintf("light claim: %s", c.Path)
		if beforeRaft != "" {
			return true, fmt.Errorf("%s: %s already names %s on origin/main: a document that has a raft never changes it", why, id, beforeRaft)
		}
		raftID := afterRaft
		if !store.IsRaftID(raftID) {
			return true, fmt.Errorf("%s: raft: %s is not a raft id", why, raftID)
		}
		filterRest := func(lines []string) []string {
			kept := make([]string, 0, len(lines))
			for _, line := range lines {
				if !strings.HasPrefix(line, "status:") && !strings.HasPrefix(line, "raft:") {
					kept = append(kept, line)
				}
			}
			return kept
		}
		bRest, aRest := filterRest(beforeFront.lines), filterRest(afterFront.lines)
		maxLen := len(bRest)
		if len(aRest) > maxLen {
			maxLen = len(aRest)
		}
		for i := 0; i < maxLen; i++ {
			var bLine, aLine string
			if i < len(bRest) {
				bLine = bRest[i]
			}
			if i < len(aRest) {
				aLine = aRest[i]
			}
			if bLine != aLine {
				line := aLine
				if line == "" {
					line = bLine
				}
				key := "a line without a key"
				if m := frontLineKeyRe.FindStringSubmatch(line); m != nil {
					key = m[1]
				}
				return true, fmt.Errorf("%s: besides status: and raft:, the front matter differs in %s (%s)", why, key, line)
			}
		}
		if beforeFront.body != afterFront.body {
			return true, fmt.Errorf("%s: the body differs from origin/main: only the front-matter raft: line may be filled", why)
		}
		_, rel, root, _ := publish.ItemPath(c.Path)
		if c.Path != fmt.Sprintf("%s/issues/active/%s/%s.md", root, id, id) || rel != id+".md" {
			return true, fmt.Errorf("%s: %s must move to %s/issues/active/%s/", why, id, root, id)
		}
		raftPath := fmt.Sprintf("%s/rafts/active/%s/%s.md", root, raftID, raftID)
		checkPath := fmt.Sprintf("%s/rafts/active/%s/check.sh", root, raftID)
		var added *publish.Change
		checkAdded := false
		for i := range all {
			other := all[i]
			if other.From != "" {
				continue
			}
			if other.Path == raftPath {
				added = &all[i]
			} else if other.Path == checkPath {
				checkAdded = true
			}
		}
		if _, exists := onOrigin[raftPath]; added == nil || exists {
			return true, fmt.Errorf("%s: %s is not added by this publish at %s", why, raftID, raftPath)
		}
		rfront, okR := parseRawFrontParts(added.Content)
		if !okR {
			return true, fmt.Errorf("%s: %s has no front matter", why, raftPath)
		}
		rf := rfront.keys
		if rf["single"] != "true" {
			return true, fmt.Errorf("%s: %s is not single: true", why, raftID)
		}
		if lv, hasLight := rf["light"]; hasLight && lv != "true" {
			val := lv
			if val == "" {
				val = "empty"
			}
			return true, fmt.Errorf("%s: %s's light: is %s: a single raft ready makes says light: true or has no light: line", why, raftID, val)
		}
		if rf["issues"] != fmt.Sprintf("[%s]", id) {
			shown := rf["issues"]
			if shown == "" {
				shown = "nothing"
			}
			return true, fmt.Errorf("%s: %s must list exactly [%s] in issues:, not %s", why, raftID, id, shown)
		}
		if rs, hasRS := rf["status"]; !hasRS || rs != after["status"] {
			return true, fmt.Errorf("%s: %s must carry the same status: claim stamp as %s", why, raftID, id)
		}
		if !checkAdded {
			return true, fmt.Errorf("%s: %s's check.sh is not added with it", why, raftID)
		}
		for p := range onOrigin {
			if strings.Contains(p, "/"+raftID+"/") {
				return true, fmt.Errorf("%s: %s is not new: origin/main already has %s", why, raftID, p)
			}
		}
		if _, hasCounter := onOrigin[counter]; hasCounter {
			raised := false
			origText, origOK, _ := read(counter)
			var was guardutil.Counter
			wasOK := false
			if origOK {
				was, wasOK = guardutil.ParseCounter(origText)
			}
			raftNum, _ := guardutil.NumberOf(raftID)
			for _, other := range all {
				if other.Path == counter {
					now, nowOK := guardutil.ParseCounter(other.Content)
					if nowOK && wasOK && now.Raft > was.Raft && now.Raft > raftNum {
						raised = true
					}
				}
			}
			if !raised {
				return true, fmt.Errorf("%s: the counter raise past %s (%s) is not in this publish", why, raftID, counter)
			}
		}
		count++
		if count > 1 {
			return true, fmt.Errorf("light claim: at most one document per publish may fill its raft: line")
		}
		return true, nil
	}
}
