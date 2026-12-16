package modelstep

import (
	"os"
	"path/filepath"
)

// ReadKimiWire returns the text of a kimi session's wire file, which holds the usage its headless stream leaves out:
// <root>/<workspace>/<session_id>/agents/main/wire.jsonl, at most six folders below root.
func ReadKimiWire(root, sessionID string) (string, bool) {
	if sessionID == "" {
		return "", false
	}
	path := kimiWire(root, sessionID, 0)
	if path == "" {
		return "", false
	}
	text, err := os.ReadFile(path)
	return string(text), err == nil
}

func kimiWire(dir, id string, depth int) string {
	if depth > 6 {
		return ""
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	if name := filepath.Base(dir); name == id || name == "session_"+id {
		wire := filepath.Join(dir, "agents", "main", "wire.jsonl")
		if info, err := os.Stat(wire); err == nil && info.Mode().IsRegular() {
			return wire
		}
	}
	for _, entry := range entries {
		if found := kimiWire(filepath.Join(dir, entry.Name()), id, depth+1); found != "" {
			return found
		}
	}
	return ""
}
