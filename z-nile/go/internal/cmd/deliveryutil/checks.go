package deliveryutil

import (
	"context"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/proofcache"
	"znile/internal/store"
	"znile/internal/termstyle"
)

var checkSummaryRe = regexp.MustCompile(`^---- (\d+)/(\d+) criteria passed$`)

// StyleCheckLine applies semantic ANSI colors to one line emitted by a check.sh run.
func StyleCheckLine(p termstyle.Profile, line string) string {
	switch {
	case strings.HasPrefix(line, "PASS  "):
		return p.Green("PASS") + "  " + strings.TrimPrefix(line, "PASS  ")
	case strings.HasPrefix(line, "FAIL  "):
		return p.BrightRed("FAIL") + "  " + strings.TrimPrefix(line, "FAIL  ")
	case strings.HasPrefix(line, "LIST  "):
		return p.Teal("LIST") + "  " + strings.TrimPrefix(line, "LIST  ")
	case strings.HasPrefix(line, "proof-cache: hit"):
		return p.Dim(p.Teal(line))
	case strings.HasPrefix(line, "=== "):
		return p.Accent(line)
	}
	if m := checkSummaryRe.FindStringSubmatch(line); m != nil {
		passed, _ := strconv.Atoi(m[1])
		total, _ := strconv.Atoi(m[2])
		colored := p.Green(line)
		if passed < total {
			colored = p.BrightRed(line)
		}
		return colored + "  " + p.Bar(passed, total, 10)
	}
	return line
}

// RefuseListMode returns a CLI refusal when AC_LIST is set and non-empty.
func RefuseListMode(env []string) error {
	if v := cli.EnvLookup(env, "AC_LIST"); v != "" {
		return stateutil.CLIFail("AC_LIST is set: checks would only be listed, not run; unset it")
	}
	return nil
}

// RunCheck validates list mode, lints check.sh paths/sequestration, and streams bash <item.Dir>/check.sh: true only when it exits 0.
func RunCheck(ctx context.Context, env guardutil.Env, item store.Item, members []store.Item) (bool, error) {
	e := env.Normalized()
	if err := RefuseListMode(e.Environ); err != nil {
		return false, err
	}
	var lintMembers []CheckLintTarget
	if item.Kind == store.KindRaft {
		lintMembers = make([]CheckLintTarget, 0, len(members))
		for _, m := range members {
			lintMembers = append(lintMembers, CheckLintTarget{Dir: m.Dir, ID: m.ID, Kind: m.Kind, State: m.State})
		}
	}
	problems, err := LintCheckItem(e.RepoRoot, CheckLintTarget{Dir: item.Dir, ID: item.ID, Kind: item.Kind, State: item.State}, lintMembers)
	if err != nil {
		return false, err
	}
	if len(problems) > 0 {
		for _, p := range problems {
			fmt.Fprintf(e.Stderr, "check.sh lint: %s\n", p)
		}
		return false, nil
	}

	pDir := proofcache.ProofDir(e.Environ)
	hasPDir := pDir != ""
	canCache := hasPDir && (DoneGate(e.Environ) != "promoted" || cli.EnvLookup(e.Environ, "ZN_PROOF_CACHE_DIR") != "")
	recKey := ""
	recHead := ""
	recBlast := ""
	if canCache && proofcache.IsCleanTree(ctx, e.RepoRoot, e.Environ) {
		var mDirs, mIDs []string
		if item.Kind == store.KindRaft {
			mDirs = make([]string, 0, len(members))
			mIDs = make([]string, 0, len(members))
			for _, m := range members {
				mDirs = append(mDirs, m.Dir)
				mIDs = append(mIDs, m.ID)
			}
		}
		if inp, okIn := proofcache.ComputeItemInput(ctx, e.RepoRoot, e.Environ, item.ID, string(item.Kind), item.Dir, mDirs, mIDs); okIn {
			if key, okK := proofcache.ItemCheckKey(inp); okK {
				res, acqErr := proofcache.AcquireOrWait(ctx, pDir, key, proofcache.KindItemCheck, proofcache.LeaseOptions{
					OnWait: func(owner proofcache.LeaseRecord) {
						msg := fmt.Sprintf("proof-cache: waiting on in-flight item-check %s (%s, pid %d)", item.ID, key[:12], owner.PID)
						if tp := e.TermProfile(); tp.Layout {
							fmt.Fprintln(e.Stdout, tp.Dim(tp.Teal(msg)))
						} else {
							fmt.Fprintln(e.Stdout, msg)
						}
					},
				})
				if acqErr == nil {
					if res.Hit {
						msg := fmt.Sprintf("proof-cache: hit item-check %s (%s)", item.ID, key[:12])
						if tp := e.TermProfile(); tp.Layout {
							fmt.Fprintln(e.Stdout, tp.Dim(tp.Teal(msg)))
						} else {
							fmt.Fprintln(e.Stdout, msg)
						}
						return true, nil
					}
					if res.Lease != nil {
						defer res.Lease.Release()
					}
					if hOut, _, hCode, hErr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "rev-parse", "--verify", "-q", "HEAD"); hErr == nil && hCode == 0 {
						recKey = key
						recHead = strings.TrimSpace(hOut)
						recBlast = inp.BlastDigest
					}
				} else if ctx.Err() != nil {
					return false, ctx.Err()
				}
			}
		}
	}

	tp := e.TermProfile()
	var outW io.Writer = e.Stdout
	var closer io.Closer
	if tp.Layout {
		fmt.Fprintf(e.Stdout, "\n%s\n%s\n", tp.Accent("=== "+item.ID+" check.sh"), tp.Rule(tp.Width))
		lw := termstyle.NewLineWriter(e.Stdout, func(line string) string { return StyleCheckLine(tp, line) })
		outW = lw
		closer = lw
	} else {
		fmt.Fprintf(e.Stdout, "\n=== %s check.sh\n", item.ID)
	}
	ok, _ := StreamCommand(ctx, e.RepoRoot, e.Environ, outW, e.Stderr, "bash", item.Dir+"/check.sh")
	if closer != nil {
		_ = closer.Close()
	}
	if ok {
		if recKey != "" && recHead != "" && recBlast != "" && hasPDir && proofcache.IsCleanTree(ctx, e.RepoRoot, e.Environ) {
			if hOut, _, hCode, hErr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "rev-parse", "--verify", "-q", "HEAD"); hErr == nil && hCode == 0 && strings.TrimSpace(hOut) == recHead {
				proofcache.WriteReceipt(pDir, proofcache.Receipt{
					Version:  proofcache.Version,
					Key:      recKey,
					Kind:     proofcache.KindItemCheck,
					OK:       true,
					Head:     recHead,
					BlastSHA: recBlast,
				})
			}
		}
		return true, nil
	}
	return false, nil
}
