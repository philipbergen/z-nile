package host

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// GitPlace reports the outcome of LocalGitPlaces: no repository, locally resolved, or indeterminate (ask git).
type GitPlace int

const (
	// PlaceNone indicates no git repository exists above dir up to the filesystem root or active ceiling.
	PlaceNone GitPlace = iota
	// PlaceFound indicates LocalGitPlaces resolved the top-level and common git directories locally.
	PlaceFound
	// PlaceUnknown indicates an environment override, config rule, or filesystem anomaly that git must resolve.
	PlaceUnknown
)

var unknownGitEnvKeys = []string{
	"GIT_DIR",
	"GIT_WORK_TREE",
	"GIT_COMMON_DIR",
	"GIT_INDEX_FILE",
	"GIT_OBJECT_DIRECTORY",
	"GIT_DISCOVERY_ACROSS_FILESYSTEM",
	"GIT_CONFIG_PARAMETERS",
}

// LocalGitPlaces resolves a directory's repository top level and common git directory without spawning git, returning PlaceUnknown whenever any anomaly requires git to decide.
func LocalGitPlaces(dir string, env []string) (top, common string, place GitPlace) {
	ceilings, envOK := parseGitPlacesEnv(env)
	if !envOK {
		return "", "", PlaceUnknown
	}
	if dir == "" {
		return "", "", PlaceNone
	}
	real, err := resolve(dir)
	if err != nil {
		return "", "", PlaceNone
	}
	st, err := os.Stat(real)
	if err != nil || !st.IsDir() {
		return "", "", PlaceNone
	}
	if hasDotGitComponent(real) {
		return "", "", PlaceUnknown
	}

	maxCeiling := deepestStrictAncestor(real, ceilings)
	curDev, devOK := dirDevice(real)
	if !devOK {
		return "", "", PlaceUnknown
	}

	for cur := real; ; {
		dotGit := filepath.Join(cur, ".git")
		lst, lerr := os.Lstat(dotGit)
		if lerr == nil {
			if lst.Mode()&fs.ModeSymlink != 0 {
				return "", "", PlaceUnknown
			}
			if lst.IsDir() {
				if !validateGitDir(cur, dotGit, env) {
					return "", "", PlaceUnknown
				}
				return cur, dotGit, PlaceFound
			}
			if lst.Mode().IsRegular() {
				cTop, cCommon, ok := validateGitFile(cur, dotGit, env)
				if !ok {
					return "", "", PlaceUnknown
				}
				return cTop, cCommon, PlaceFound
			}
			return "", "", PlaceUnknown
		}
		if !errors.Is(lerr, fs.ErrNotExist) {
			return "", "", PlaceUnknown
		}
		if looksLikeGitDir(cur) {
			return "", "", PlaceUnknown
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return "", "", PlaceNone
		}
		if maxCeiling != "" && !isStrictDescendant(parent, maxCeiling) {
			return "", "", PlaceNone
		}
		parentDev, pOK := dirDevice(parent)
		if !pOK || parentDev != curDev {
			return "", "", PlaceUnknown
		}
		cur = parent
	}
}

func envMap(env []string) map[string]string {
	m := make(map[string]string, len(env))
	for _, kv := range env {
		if k, v, ok := strings.Cut(kv, "="); ok {
			m[k] = v
		}
	}
	return m
}

func parseGitPlacesEnv(env []string) ([]string, bool) {
	if len(env) == 0 {
		return nil, true
	}
	m := envMap(env)
	for _, k := range unknownGitEnvKeys {
		if m[k] != "" {
			return nil, false
		}
	}
	if cntStr := m["GIT_CONFIG_COUNT"]; cntStr != "" {
		n, ok := parseDecimalRange(cntStr, 0, 1000)
		if !ok {
			return nil, false
		}
		for i := 0; i < n; i++ {
			key, exists := m["GIT_CONFIG_KEY_"+strconv.Itoa(i)]
			if !exists || key == "" {
				return nil, false
			}
			lk := strings.ToLower(key)
			if lk == "core.worktree" || lk == "core.bare" || strings.HasPrefix(lk, "include") || strings.HasPrefix(lk, "extensions.") {
				return nil, false
			}
		}
	}
	var ceilings []string
	if raw := m["GIT_CEILING_DIRECTORIES"]; raw != "" {
		parts := strings.Split(raw, string(os.PathListSeparator))
		ceilings = make([]string, 0, len(parts))
		for _, part := range parts {
			if part == "" || !filepath.IsAbs(part) {
				return nil, false
			}
			resolved, err := filepath.EvalSymlinks(part)
			if err != nil {
				return nil, false
			}
			ceilings = append(ceilings, resolved)
		}
	}
	return ceilings, true
}

func parseDecimalRange(s string, minVal, maxVal int) (int, bool) {
	if s == "" {
		return 0, false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < minVal || n > maxVal {
		return 0, false
	}
	return n, true
}

func hasDotGitComponent(p string) bool {
	for cur := p; ; {
		if filepath.Base(cur) == ".git" {
			return true
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return false
		}
		cur = parent
	}
}

func looksLikeGitDir(dir string) bool {
	if !exists(filepath.Join(dir, "HEAD")) {
		return false
	}
	return exists(filepath.Join(dir, "objects")) ||
		exists(filepath.Join(dir, "refs")) ||
		exists(filepath.Join(dir, "commondir")) ||
		exists(filepath.Join(dir, "config"))
}

func isStrictDescendant(child, ancestor string) bool {
	if ancestor == "" || child == ancestor {
		return false
	}
	if ancestor == string(filepath.Separator) {
		return strings.HasPrefix(child, ancestor)
	}
	return strings.HasPrefix(child, ancestor+string(filepath.Separator))
}

func deepestStrictAncestor(dir string, ceilings []string) string {
	best := ""
	for _, c := range ceilings {
		if isStrictDescendant(dir, c) && len(c) > len(best) {
			best = c
		}
	}
	return best
}

func dirDevice(p string) (uint64, bool) {
	st, err := os.Stat(p)
	if err != nil {
		return 0, false
	}
	sys, ok := st.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, false
	}
	return uint64(sys.Dev), true
}

func ownedByEffectiveUser(p string, env []string) bool {
	st, err := os.Lstat(p)
	if err != nil {
		return false
	}
	sys, ok := st.Sys().(*syscall.Stat_t)
	if !ok {
		return false
	}
	euid := os.Geteuid()
	if int(sys.Uid) == euid {
		return true
	}
	if euid == 0 {
		sudoStr := ""
		if env != nil {
			sudoStr = envMap(env)["SUDO_UID"]
		}
		if sudoStr == "" {
			sudoStr = os.Getenv("SUDO_UID")
		}
		if sudoStr != "" {
			if n, err := strconv.ParseUint(sudoStr, 10, 32); err == nil && uint64(sys.Uid) == n {
				return true
			}
		}
	}
	return false
}

func isPlainDir(p string) bool {
	st, err := os.Lstat(p)
	return err == nil && st.Mode()&fs.ModeSymlink == 0 && st.IsDir()
}

func absentPath(p string) bool {
	_, err := os.Lstat(p)
	return errors.Is(err, fs.ErrNotExist)
}

func validateHEAD(p string) bool {
	b, ok := readRegularCapped(p, 4<<10)
	if !ok {
		return false
	}
	s := strings.TrimSpace(string(b))
	if rest, found := strings.CutPrefix(s, "ref: refs/"); found {
		if rest == "" || strings.Contains(rest, "..") {
			return false
		}
		for i := 0; i < len(rest); i++ {
			c := rest[i]
			if c < 0x20 || c == 0x7f || c == ' ' {
				return false
			}
		}
		return true
	}
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

func validateCommonDir(common string, env []string) bool {
	if !isPlainDir(filepath.Join(common, "objects")) ||
		!isPlainDir(filepath.Join(common, "refs")) {
		return false
	}
	if !absentPath(filepath.Join(common, "config.worktree")) {
		return false
	}
	if !ownedByEffectiveUser(common, env) {
		return false
	}
	_, ok := parseGitConfig(filepath.Join(common, "config"))
	return ok
}

func validateGitDir(cur, gd string, env []string) bool {
	if !ownedByEffectiveUser(cur, env) {
		return false
	}
	if !validateHEAD(filepath.Join(gd, "HEAD")) {
		return false
	}
	return validateCommonDir(gd, env)
}

func validateGitFile(cur, dotGit string, env []string) (string, string, bool) {
	if !ownedByEffectiveUser(cur, env) {
		return "", "", false
	}
	b, ok := readRegularCapped(dotGit, 4<<10)
	if !ok {
		return "", "", false
	}
	line := strings.TrimRight(string(b), "\r\n")
	if strings.ContainsAny(line, "\r\n") {
		return "", "", false
	}
	target, found := strings.CutPrefix(line, "gitdir:")
	if !found {
		return "", "", false
	}
	target = strings.TrimSpace(target)
	if target == "" {
		return "", "", false
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(cur, target)
	}
	gd, err := resolve(target)
	if err != nil || !isPlainDir(gd) || !ownedByEffectiveUser(gd, env) {
		return "", "", false
	}
	if !validateHEAD(filepath.Join(gd, "HEAD")) {
		return "", "", false
	}
	if !absentPath(filepath.Join(gd, "config.worktree")) {
		return "", "", false
	}

	common := gd
	commonPath := filepath.Join(gd, "commondir")
	cst, cerr := os.Lstat(commonPath)
	if cerr == nil {
		if cst.Mode()&fs.ModeSymlink != 0 || !cst.Mode().IsRegular() {
			return "", "", false
		}
		cb, cok := readRegularCapped(commonPath, 4<<10)
		if !cok {
			return "", "", false
		}
		cval := strings.TrimRight(string(cb), "\r\n")
		if cval == "" || strings.ContainsAny(cval, "\r\n") {
			return "", "", false
		}
		cval = strings.TrimSpace(cval)
		if cval == "" {
			return "", "", false
		}
		if !filepath.IsAbs(cval) {
			cval = filepath.Join(gd, cval)
		}
		rCommon, rerr := resolve(cval)
		if rerr != nil || !isPlainDir(rCommon) {
			return "", "", false
		}
		common = rCommon
	} else if !errors.Is(cerr, fs.ErrNotExist) {
		return "", "", false
	}

	if !validateCommonDir(common, env) {
		return "", "", false
	}
	return cur, common, true
}

// parseGitConfig parses a local git config file completely, returning (sha256, ok). Missing config returns (false, true).
// Any syntax it cannot parse (including line continuations), [include]/[includeIf], [core] worktree, true bare,
// repositoryformatversion > 1, or any [extensions] key other than objectformat returns (false, false).
func parseGitConfig(p string) (sha256 bool, ok bool) {
	st, err := os.Lstat(p)
	if errors.Is(err, fs.ErrNotExist) {
		return false, true
	}
	if err != nil || st.Mode()&fs.ModeSymlink != 0 || !st.Mode().IsRegular() {
		return false, false
	}
	b, rok := readRegularCapped(p, 1<<20)
	if !rok {
		return false, false
	}
	inSection := false
	inCore := false
	inExt := false
	for _, rawBytes := range bytes.Split(b, []byte("\n")) {
		rawLine := strings.TrimRight(string(rawBytes), "\r")
		if strings.HasSuffix(rawLine, "\\") {
			return false, false
		}
		line := strings.Trim(rawLine, " \t")
		if line == "" || line[0] == '#' || line[0] == ';' {
			continue
		}
		if line[0] == '[' {
			sec, hasSub, pok := parseConfigSectionHeader(line)
			if !pok {
				return false, false
			}
			lsec := strings.ToLower(sec)
			if lsec == "include" || lsec == "includeif" {
				return false, false
			}
			inSection = true
			inCore = lsec == "core" && !hasSub
			inExt = lsec == "extensions" && !hasSub
			continue
		}
		if !inSection {
			return false, false
		}
		key, val, hasEq, pok := parseConfigKeyLine(line)
		if !pok {
			return false, false
		}
		lkey := strings.ToLower(key)
		if inCore {
			switch lkey {
			case "worktree":
				return false, false
			case "bare":
				if !hasEq {
					return false, false
				}
				switch strings.ToLower(val) {
				case "false", "no", "off", "0":
				default:
					return false, false
				}
			case "repositoryformatversion":
				if !hasEq || (val != "0" && val != "1") {
					return false, false
				}
			}
		} else if inExt {
			if lkey != "objectformat" || !hasEq {
				return false, false
			}
			switch strings.ToLower(val) {
			case "sha256":
				sha256 = true
			case "sha1":
				sha256 = false
			default:
				return false, false
			}
		}
	}
	return sha256, true
}

func parseConfigSectionHeader(line string) (section string, hasSub bool, ok bool) {
	i := 1
	start := i
	for i < len(line) {
		c := line[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' || c == '.' {
			i++
			continue
		}
		break
	}
	if i == start || i >= len(line) {
		return "", false, false
	}
	section = line[start:i]
	if line[i] == ']' {
		return section, false, trailingConfigCommentOrEmpty(line[i+1:])
	}
	if line[i] != ' ' && line[i] != '\t' {
		return "", false, false
	}
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	if i >= len(line) || line[i] != '"' {
		return "", false, false
	}
	i++
	for i < len(line) {
		c := line[i]
		if c == '\\' {
			i += 2
			if i > len(line) {
				return "", false, false
			}
			continue
		}
		if c == '"' {
			i++
			if i >= len(line) || line[i] != ']' {
				return "", false, false
			}
			return section, true, trailingConfigCommentOrEmpty(line[i+1:])
		}
		i++
	}
	return "", false, false
}

func trailingConfigCommentOrEmpty(rest string) bool {
	rest = strings.Trim(rest, " \t")
	return rest == "" || rest[0] == '#' || rest[0] == ';'
}

func parseConfigKeyLine(line string) (key, val string, hasEq, ok bool) {
	if len(line) == 0 {
		return "", "", false, false
	}
	c0 := line[0]
	if !((c0 >= 'A' && c0 <= 'Z') || (c0 >= 'a' && c0 <= 'z')) {
		return "", "", false, false
	}
	i := 1
	for i < len(line) {
		c := line[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' {
			i++
			continue
		}
		break
	}
	key = line[:i]
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	if i == len(line) || line[i] == '#' || line[i] == ';' {
		return key, "", false, true
	}
	if line[i] != '=' {
		return "", "", false, false
	}
	i++
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	var out strings.Builder
	inQuote := false
	lastNonSpace := 0
	for i < len(line) {
		c := line[i]
		if !inQuote && (c == '#' || c == ';') {
			break
		}
		if c == '"' {
			inQuote = !inQuote
			i++
			if !inQuote {
				lastNonSpace = out.Len()
			}
			continue
		}
		if c == '\\' {
			if i+1 >= len(line) {
				return "", "", false, false
			}
			next := line[i+1]
			switch next {
			case '\\', '"':
				out.WriteByte(next)
			case 'n':
				out.WriteByte('\n')
			case 't':
				out.WriteByte('\t')
			case 'b':
				out.WriteByte('\b')
			default:
				return "", "", false, false
			}
			i += 2
			lastNonSpace = out.Len()
			continue
		}
		out.WriteByte(c)
		if inQuote || (c != ' ' && c != '\t') {
			lastNonSpace = out.Len()
		}
		i++
	}
	if inQuote {
		return "", "", false, false
	}
	return key, out.String()[:lastNonSpace], true, true
}
