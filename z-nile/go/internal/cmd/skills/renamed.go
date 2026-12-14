package skills

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// moveMark is skills.MOVE_MARK from the same rename block. Busy freezes on it.
var moveMark string

func init() {
	block, ok := renameBlock()
	if !ok {
		return
	}
	RenamedSkills = renameMap(block)
	moveMark = moveMarkLine(block)
}

// MoveMark returns the freeze path recorded in the rename block. Empty when that file cannot be read.
func MoveMark() string {
	return moveMark
}

func renameBlock() (string, bool) {
	path, ok := findSkillsLuau()
	if !ok {
		return "", false
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	text := string(b)
	begin := strings.Index(text, "\n-- c0115 rename map: begin")
	if begin < 0 {
		return "", false
	}
	rest := text[begin:]
	end := strings.Index(rest, "\n-- c0115 rename map: end\n")
	if end < 0 {
		return "", false
	}
	return rest[:end], true
}

func findSkillsLuau() (string, bool) {
	var starts []string
	if wd, err := os.Getwd(); err == nil {
		starts = append(starts, wd)
	}
	if _, file, _, ok := runtime.Caller(0); ok {
		starts = append(starts, filepath.Dir(file))
	}
	for _, start := range starts {
		dir := start
		for i := 0; i < 16; i++ {
			cand := filepath.Join(dir, "z-nile", "engine", "skills.luau")
			if st, err := os.Stat(cand); err == nil && !st.IsDir() {
				return cand, true
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	return "", false
}

// renameMap reads assignments whose value is a skill name (no slash). Path assignments in the same block are skipped.
func renameMap(block string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(block, "\n") {
		key, val, ok := assign(line)
		if ok {
			out[key] = val
		}
	}
	return out
}

func moveMarkLine(block string) string {
	const prefix = "skills.MOVE_MARK"
	for _, line := range strings.Split(block, "\n") {
		s := strings.TrimSpace(line)
		if !strings.HasPrefix(s, prefix) {
			continue
		}
		q1 := strings.Index(s, `"`)
		q2 := strings.LastIndex(s, `"`)
		if q1 >= 0 && q2 > q1 {
			return s[q1+1 : q2]
		}
	}
	return ""
}

func assign(line string) (string, string, bool) {
	s := strings.TrimSpace(line)
	if s == "" || strings.HasPrefix(s, "--") {
		return "", "", false
	}
	if i := strings.Index(s, "--"); i >= 0 {
		s = strings.TrimSpace(s[:i])
	}
	eq := strings.Index(s, "=")
	if eq < 0 {
		return "", "", false
	}
	key := unquote(strings.TrimSpace(s[:eq]))
	right := strings.TrimSpace(s[eq+1:])
	right = strings.TrimSuffix(right, ",")
	val := unquote(right)
	if key == "" || val == "" || strings.Contains(val, "/") || strings.Contains(key, ".") {
		return "", "", false
	}
	return key, val, true
}

func unquote(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
		s = strings.TrimSpace(s[1 : len(s)-1])
	}
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		return s[1 : len(s)-1]
	}
	for _, c := range s {
		if (c < 'a' || c > 'z') && c != '-' && (c < '0' || c > '9') {
			return ""
		}
	}
	return s
}
