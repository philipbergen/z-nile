package testpool

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"znile/internal/where"
)

func checkProfilePath(label, p string) error {
	if p == "" {
		return fmt.Errorf("testpool: empty %s path for Seatbelt profile", label)
	}
	if strings.ContainsAny(p, "\"\n\r\x00") {
		return fmt.Errorf("testpool: invalid character in %s path %q", label, p)
	}
	return nil
}

func escapeSeatbeltRegex(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 8)
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case '.', '[', ']', '*', '^', '$', '(', ')', '+', '?', '{', '}', '|', '\\':
			b.WriteByte('\\')
		}
		b.WriteByte(c)
	}
	return b.String()
}

func pathWithResolved(p string) []string {
	clean := stripTrailingSlash(p)
	out := []string{clean}
	if r, err := filepath.EvalSymlinks(clean); err == nil {
		rc := stripTrailingSlash(r)
		if rc != clean {
			out = append(out, rc)
		}
	} else if r, err := where.RealPath(clean); err == nil {
		rc := stripTrailingSlash(r)
		if rc != clean {
			out = append(out, rc)
		}
	}
	return out
}

// BuildSpecProfile returns the macOS Seatbelt profile for a spec worker matching fence.luau plus znlive socket denial.
func BuildSpecProfile(cache, workerScratch, sockPath string) (string, error) {
	if err := checkProfilePath("cache", cache); err != nil {
		return "", err
	}
	if err := checkProfilePath("workerScratch", workerScratch); err != nil {
		return "", err
	}
	if sockPath != "" {
		if err := checkProfilePath("sockPath", sockPath); err != nil {
			return "", err
		}
	}
	cacheDirs := pathWithResolved(cache)
	scratchDirs := pathWithResolved(workerScratch)

	rules := []string{
		"(version 1)",
		"(allow default)",
		"(deny network-outbound (remote ip))",
		`(allow network-outbound (remote ip "localhost:*"))`,
		`(deny file-write* (subpath "/"))`,
		`(allow file-write* (subpath "/dev"))`,
	}
	for _, d := range cacheDirs {
		if err := checkProfilePath("resolved cache", d); err != nil {
			return "", err
		}
		rules = append(rules, fmt.Sprintf(`(allow file-write* (subpath "%s"))`, d))
	}
	for _, d := range cacheDirs {
		rules = append(rules, fmt.Sprintf(`(deny file-write* (subpath "%s/.tmp"))`, d))
	}
	for _, d := range scratchDirs {
		if err := checkProfilePath("resolved workerScratch", d); err != nil {
			return "", err
		}
		rules = append(rules, fmt.Sprintf(`(allow file-write* (subpath "%s"))`, d))
	}
	for _, d := range cacheDirs {
		rules = append(rules, fmt.Sprintf(`(deny file-write* (literal "%s"))`, d))
		pat := escapeSeatbeltRegex(d)
		rules = append(rules, fmt.Sprintf(`(deny file-write-create (require-all (vnode-type SYMLINK) (regex #"^%s/[^/]+$")))`, pat))
	}
	for _, d := range scratchDirs {
		rules = append(rules, fmt.Sprintf(`(deny file-write* (literal "%s"))`, d))
	}
	if sockPath != "" {
		for _, sp := range pathWithResolved(sockPath) {
			if err := checkProfilePath("resolved sockPath", sp); err != nil {
				return "", err
			}
			rules = append(rules, fmt.Sprintf(`(deny network-outbound (literal "%s"))`, sp))
		}
	}
	rules = append(rules,
		"(deny signal (with no-log))",
		"(allow signal (target same-sandbox))",
	)
	if len(rules) == 0 {
		return "", errors.New("testpool: empty Seatbelt profile")
	}
	return strings.Join(rules, ""), nil
}

// BuildSignalProfile returns the macOS Seatbelt profile for a signal-jail worker matching pickman_signal_jail.
func BuildSignalProfile() string {
	return "(version 1)(allow default)(allow file-write-setugid)(deny signal (with no-log))(allow signal (target same-sandbox))"
}
