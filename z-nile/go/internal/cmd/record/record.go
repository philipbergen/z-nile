// Package record implements the native Go handler for `./zn record`.
package record

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/spendutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/gitx"
	"znile/internal/workprofile"
)

func optStr(opts map[string][]string, name string) string {
	if vals := opts[name]; len(vals) > 0 && vals[0] != "" {
		return vals[0]
	}
	return ""
}

func optFloat(opts map[string][]string, name string) *float64 {
	raw := optStr(opts, name)
	if raw == "" {
		return nil
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return nil
	}
	return &v
}

func optInt64(opts map[string][]string, name string) *int64 {
	raw := optStr(opts, name)
	if raw == "" {
		return nil
	}
	if v, err := strconv.ParseInt(raw, 10, 64); err == nil {
		return &v
	}
	if f, err := strconv.ParseFloat(raw, 64); err == nil {
		v := int64(math.Floor(f))
		return &v
	}
	return nil
}

// Run executes `./zn record` and returns its CLI exit code.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	e := env.Normalized()
	if err := run(ctx, e, args); err != nil {
		return stateutil.WriteErr(e.Stderr, "record", err)
	}
	return 0
}

func run(ctx context.Context, e guardutil.Env, args []string) error {
	_, opts := cli.ParseFlags(args, map[string]bool{"--flush": true})
	root := cli.EnvLookup(e.Environ, "ZN_TOP")
	if root == "" {
		root = e.RepoRoot
	}
	phase := optStr(opts, "--phase")
	if phase == "" {
		phase = "test"
	}
	wall := optFloat(opts, "--wall")
	cpu := optFloat(opts, "--cpu")
	report := optStr(opts, "--report")
	if report != "" {
		reportPath := report
		if !filepath.IsAbs(reportPath) {
			reportPath = filepath.Join(e.RepoRoot, filepath.FromSlash(reportPath))
		}
		if guardutil.IsFile(reportPath) {
			if raw, err := os.ReadFile(reportPath); err == nil {
				w, c := spendutil.ParseReport(string(raw))
				if wall == nil {
					wall = w
				}
				if cpu == nil {
					cpu = c
				}
			}
		}
	}
	missing := make([]string, 0)
	for _, name := range opts["--unmeasured"] {
		if name != "" {
			missing = append(missing, name)
		}
	}
	if report != "" && wall == nil {
		missing = append(missing, "wall")
	}
	if report != "" && cpu == nil {
		missing = append(missing, "cpu")
	}
	testSec := optFloat(opts, "--test")
	if phase == "test" && testSec == nil {
		testSec = wall
	}
	branch, head := spendutil.BranchOf(ctx, root, e.Environ)
	kind := "row"
	if phase == "test" {
		kind = "test"
	} else if phase == "other" {
		kind = "run"
	}
	subject := optStr(opts, "--subject")
	if subject == "" {
		subject = "measured"
	}
	profile, _ := workprofile.RawFromEnv(e.Environ)
	if explicit := optStr(opts, "--work-profile"); explicit != "" {
		profile = explicit
	}
	reworkKind := optStr(opts, "--rework-kind")
	if !spendutil.IsValidReworkKind(reworkKind) {
		return stateutil.CLIFailf("record: unknown --rework-kind %q (use first-pass, review-finding, send-back, or defect)", reworkKind)
	}
	listUSD := optFloat(opts, "--list-usd")
	if listUSD != nil && *listUSD < 0 {
		return stateutil.CLIFail("record: --list-usd must not be negative")
	}
	tokensIn := optInt64(opts, "--tokens-in")
	if tokensIn != nil && *tokensIn < 0 {
		return stateutil.CLIFail("record: --tokens-in must not be negative")
	}
	tokensOut := optInt64(opts, "--tokens-out")
	if tokensOut != nil && *tokensOut < 0 {
		return stateutil.CLIFail("record: --tokens-out must not be negative")
	}
	tokensCached := optInt64(opts, "--tokens-cached")
	if tokensCached != nil && *tokensCached < 0 {
		return stateutil.CLIFail("record: --tokens-cached must not be negative")
	}
	skillsSHA := optStr(opts, "--skills-sha")
	if skillsSHA == "" && (tokensIn != nil || tokensOut != nil || tokensCached != nil || listUSD != nil || reworkKind != "") {
		skillsSHA = spendutil.SkillsSHA(ctx, root, e.Environ)
	}
	line := spendutil.BufferLine{
		MS:           0,
		Kind:         kind,
		Phase:        phase,
		Subject:      subject,
		Wall:         wall,
		CPU:          cpu,
		AI:           optFloat(opts, "--ai"),
		Test:         testSec,
		Tokens:       optInt64(opts, "--tokens"),
		Model:        optStr(opts, "--model"),
		Unmeasured:   strings.Join(missing, ","),
		ID:           optStr(opts, "--id"),
		Branch:       branch,
		Head:         head,
		WorkProfile:  profile,
		TokensIn:     tokensIn,
		TokensOut:    tokensOut,
		TokensCached: tokensCached,
		ListUSD:      listUSD,
		ReworkKind:   reworkKind,
		SkillsSHA:    skillsSHA,
		CLI:          optStr(opts, "--cli"),
		Worker:       optStr(opts, "--worker"),
		Alias:        optStr(opts, "--alias"),
	}
	if err := spendutil.AppendBufferLine(root, line); err != nil {
		return stateutil.CLIFail("record: could not append the measurement")
	}
	if _, flush := opts["--flush"]; flush {
		id := optStr(opts, "--id")
		if id == "" {
			return stateutil.CLIFail("record: --flush requires --id <id>")
		}
		planned, perr := spendutil.PlanFold(ctx, root, e.Environ, map[string]string{id: id}, nil, false)
		if perr != nil {
			return stateutil.CLIFail("record: could not plan spend flush: " + perr.Error())
		}
		sha, werr := spendutil.WriteBusSpend(ctx, root, e.Environ, planned.AllRows, fmt.Sprintf("tracker: record flush %s", id))
		if werr != nil {
			return stateutil.CLIFail("record: could not write refs/zn/state/spend: " + werr.Error())
		}
		if berr := spendutil.WritePlannedBuffer(root, planned); berr != nil {
			fmt.Fprintf(e.Stderr, "record: flushed to refs/zn/state/spend, but the measure buffer was not updated: %v\n", berr)
		}
		stateutil.DefaultEmitter().Poke(ctx, e, "bus:spend", "")
		if sha != "" {
			fmt.Fprintln(e.Stdout, sha)
			return nil
		}
	}
	fmt.Fprintln(e.Stdout, filepath.ToSlash(spendutil.BufferFile(root)))
	return nil
}
