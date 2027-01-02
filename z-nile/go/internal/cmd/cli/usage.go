package cli

import "strings"

// valuedHelpFlags lists zn flags that consume the next separate token as their value, so WantsHelp does not
// mistake a value like `-m -h` or `--note --help` for a help request while still recognizing `-h`/`--help`
// after any command-specific boolean flag (`--fresh`, `--go`, `--solo`, `--stage`, `--forget-exchange`, ...).
var valuedHelpFlags = map[string]bool{
	"-m":             true,
	"--note":         true,
	"--desc":         true,
	"--title":        true,
	"--reason":       true,
	"--text":         true,
	"--summary":      true,
	"--answer":       true,
	"--answer-file":  true,
	"--chose":        true,
	"--why":          true,
	"--hunch":        true,
	"--step":         true,
	"--lesson":       true,
	"--ask":          true,
	"--into":         true,
	"--project":      true,
	"--tributary":    true,
	"--raft":         true,
	"--fixes":        true,
	"--approval":     true,
	"--cohort":       true,
	"--found":        true,
	"--before":       true,
	"--with":         true,
	"--phase":        true,
	"--model":        true,
	"--cli":          true,
	"--mode":         true,
	"--through":      true,
	"--prefer":       true,
	"--released":     true,
	"--gave":         true,
	"--concurrency":  true,
	"--max-waves":    true,
	"--timeout":      true,
	"--max":          true,
	"--for":          true,
	"--base":         true,
	"--touches":      true,
	"--go-dir":       true,
	"--go-prefix":    true,
	"--repo-root":    true,
	"--since":        true,
	"--kind":         true,
	"--actor":        true,
	"--match-head":   true,
	"--check-review": true,
	"--rounds":       true,
	"--capture":      true,
	"--prep":         true,
}

// WantsHelp reports whether args asks for help via a standalone -h or --help flag before "--".
func WantsHelp(args []string) bool {
	return WantsHelpFor("", args)
}

// WantsHelpFor reports whether args for cmd asks for help via a standalone -h or --help flag before "--",
// accounting for flags whose value-taking behavior depends on the subcommand (e.g. `--open` on `guess`).
func WantsHelpFor(cmd string, args []string) bool {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			return false
		}
		if a == "-h" || a == "--help" {
			return true
		}
		if strings.Contains(a, "=") {
			continue
		}
		if valuedHelpFlags[a] || (cmd == "guess" && a == "--open") {
			i++
		}
	}
	return false
}

// UsageOf extracts every two-space usage entry for name (with its continuation lines) from text.
func UsageOf(text, name string) (string, bool) {
	if name == "" {
		return "", false
	}
	lines := strings.Split(text, "\n")
	var matched []string
	capturing := false
	for _, line := range lines {
		if strings.HasPrefix(line, "  ") && !strings.HasPrefix(line, "   ") {
			fields := strings.Fields(line[2:])
			if len(fields) > 0 && fields[0] == name {
				capturing = true
				matched = append(matched, line)
			} else {
				capturing = false
			}
			continue
		}
		if capturing {
			if strings.HasPrefix(line, "   ") {
				matched = append(matched, line)
			} else {
				capturing = false
			}
		}
	}
	if len(matched) == 0 {
		return "", false
	}
	return "usage: zn " + name + " ...\n" + strings.Join(matched, "\n"), true
}
