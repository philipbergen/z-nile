package setup

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var makeTestTarget = regexp.MustCompile(`(?m)^test\s*:`)

// InspectTestCommand infers the repository's default test command from marker files and manifests.
func InspectTestCommand(files map[string]bool, pkgJSON, makefile, goMod, cargoToml string) string {
	switch {
	case files["z-nile/check.sh"]:
		return "z-nile/check.sh"
	case files["check.sh"]:
		return "./check.sh"
	case files["test/all"]:
		return "./test/all"
	case files["package.json"]:
		if hasPkgTestScript(pkgJSON) {
			switch {
			case files["pnpm-lock.yaml"]:
				return "pnpm test"
			case files["yarn.lock"]:
				return "yarn test"
			case files["bun.lockb"] || files["bun.lock"]:
				return "bun test"
			default:
				return "npm test"
			}
		}
	}
	if files["go.mod"] || strings.TrimSpace(goMod) != "" {
		return "go test ./..."
	}
	if files["Cargo.toml"] || strings.TrimSpace(cargoToml) != "" {
		return "cargo test"
	}
	if files["pyproject.toml"] || files["pytest.ini"] || files["setup.py"] {
		return "pytest"
	}
	if files["Makefile"] && makeTestTarget.MatchString(makefile) {
		return "make test"
	}
	return ""
}

func hasPkgTestScript(pkgJSON string) bool {
	if strings.TrimSpace(pkgJSON) == "" {
		return false
	}
	var doc struct {
		Scripts map[string]string `json:"scripts"`
	}
	if err := json.Unmarshal([]byte(pkgJSON), &doc); err != nil {
		return false
	}
	return strings.TrimSpace(doc.Scripts["test"]) != ""
}

// DetectTestCommand inspects files under root and returns the inferred test command or "".
func DetectTestCommand(root string) string {
	if root == "" {
		return ""
	}
	markers := []string{
		"z-nile/check.sh", "check.sh", "test/all",
		"package.json", "pnpm-lock.yaml", "yarn.lock", "bun.lockb", "bun.lock",
		"go.mod", "Cargo.toml", "pyproject.toml", "pytest.ini", "setup.py", "Makefile",
	}
	files := make(map[string]bool, len(markers))
	for _, m := range markers {
		p := filepath.Join(root, filepath.FromSlash(m))
		if st, err := os.Lstat(p); err == nil && st.Mode()&os.ModeSymlink == 0 && st.Mode().IsRegular() {
			files[m] = true
		}
	}
	readStr := func(rel string) string {
		if !files[rel] {
			return ""
		}
		b, ok, err := readRegularCapped(filepath.Join(root, rel), 256<<10)
		if err != nil || !ok {
			return ""
		}
		return string(b)
	}
	return InspectTestCommand(files, readStr("package.json"), readStr("Makefile"), readStr("go.mod"), readStr("Cargo.toml"))
}
