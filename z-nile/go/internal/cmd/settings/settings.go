// Package settings is `zn settings --gate <key>`: it prints one owner-controlled [gate] switch as origin/main's
// z-nile/settings.toml sets it (c0609). It ports z-nile/settings.luau over the one Go reader, host.ReadOriginSettings.
package settings

import (
	"context"
	"fmt"
	"os"

	"znile/internal/cmd/guardutil"
	"znile/internal/gitx"
	"znile/internal/host"
)

const usage = "usage: zn settings --gate <key>"

// guarded is each [gate] switch's value when origin/main does not set it: the reader leaves the field empty.
var guarded = map[string]string{
	"luau_specs":        "on",
	"go_test_cache":     "off",
	"mutants":           "on",
	"lessons_harvest":   "on",
	"pre_code_approval": "on",
}

// Run parses `[--] --gate <key>` exactly as the Luau form did and prints the switch's origin/main value and a newline;
// a reader warning (a malformed origin file) goes to stderr and the guarded default is printed. Usage problems exit 2.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	e := env.Normalized()
	fail := func(msg string) int {
		fmt.Fprintf(e.Stderr, "settings: %s\n%s\n", msg, usage)
		return 2
	}
	key, haveKey := "", false
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--" && i == 0:
		case a == "--gate":
			i++
			if i >= len(args) || args[i] == "" {
				return fail("--gate needs a switch name")
			}
			if haveKey {
				return fail("only one --gate flag may be passed")
			}
			key, haveKey = args[i], true
		default:
			return fail("unknown argument: " + a)
		}
	}
	if !haveKey {
		return fail("unknown [gate] switch: <missing>")
	}
	if _, ok := guarded[key]; !ok {
		return fail("unknown [gate] switch: " + key)
	}
	environ := e.Environ
	if environ == nil {
		// the reader finds git only on the PATH it is given: none given means the process's, as the Luau form ran
		environ = os.Environ()
	}
	sf, warn := host.ReadOriginSettings(ctx, e.RepoRoot, environ)
	if warn != "" {
		fmt.Fprintln(e.Stderr, warn)
	}
	fmt.Fprintln(e.Stdout, value(sf, key))
	return 0
}

// value is key's switch in sf, or its guarded default when sf leaves it unset.
func value(sf host.SettingsFile, key string) string {
	v := ""
	switch key {
	case "luau_specs":
		v = sf.LuauSpecs
	case "go_test_cache":
		v = sf.GoTestCache
	case "mutants":
		v = sf.Mutants
	case "lessons_harvest":
		v = sf.LessonsHarvest
	case "pre_code_approval":
		v = sf.PreCodeApproval
	}
	if v == "" {
		return guarded[key]
	}
	return v
}
