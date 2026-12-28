package deliveryutil

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/completion"
	"znile/internal/store"
	"znile/internal/workprofile"
)

// RefreshPRBodies updates every open layer PR body for raft with Theme, Order, and Stack table.
// Failed gh calls only warn to stderr and never fail the caller.
func RefreshPRBodies(ctx context.Context, env guardutil.Env, tracker *store.Tracker, raft store.Item) {
	e := env.Normalized()
	if !cli.HasOrigin(ctx, e.RepoRoot, e.Environ) || !OnGitHub(ctx, e.RepoRoot, e.Environ) {
		return
	}
	issues, err := OrderedMembers(e.RepoRoot, tracker, raft)
	if err != nil || len(issues) == 0 {
		return
	}
	allLayers := guardutil.LayersOf(ctx, e.RepoRoot, e.Environ, raft.ID)
	byIssue := guardutil.LayersByIssue(allLayers)
	if len(byIssue) == 0 {
		return
	}
	mainSHA, _ := guardutil.MainTip(ctx, e.RepoRoot, e.Environ)
	raftRaw, _ := os.ReadFile(filepath.Join(e.RepoRoot, filepath.FromSlash(raft.Doc)))
	raftDoc := string(raftRaw)
	raftFM := cli.LenientFront(raftDoc)
	title := raftFM["title"]
	if title == "" {
		title = raft.Slug
	}
	theme := completion.FirstParagraph(guardutil.ExtractSection(raftDoc, "Theme"))
	order := strings.TrimSpace(guardutil.ExtractSection(raftDoc, "Order & dependencies"))

	rows := make([]completion.StackRow, 0, len(issues))
	prNums := make(map[int]string, len(issues))
	prBodies := make(map[int]string, len(issues))
	activeProfile, _ := workprofile.RawFromEnv(e.Environ)
	for i, iss := range issues {
		pos := i + 1
		branch := guardutil.Branch(raft.ID, pos, iss.ID)
		state := "missing"
		prLabel := "-"
		if guardutil.Landed(ctx, e.RepoRoot, e.Environ, tracker, iss.ID) {
			state = "landed"
		} else if layer, ok := byIssue[iss.ID]; ok {
			branch = layer.Name
			out, _, code, gerr := CaptureCommand(ctx, e.RepoRoot, e.Environ,
				"gh", "pr", "list", "--head", layer.Name, "--state", "open", "--json", "number,body")
			if raw := strings.TrimSpace(out); gerr == nil && code == 0 && raw != "" && raw != "null" {
				var prs []struct {
					Number int    `json:"number"`
					Body   string `json:"body"`
				}
				if jerr := json.Unmarshal([]byte(raw), &prs); jerr == nil && len(prs) > 0 && prs[0].Number > 0 {
					num := strconv.Itoa(prs[0].Number)
					prNums[pos] = num
					prLabel = "#" + num
					prBodies[pos] = prs[0].Body
				} else if n, nerr := strconv.Atoi(raw); nerr == nil && n > 0 {
					prNums[pos] = raw
					prLabel = "#" + raw
				}
			}
			tip, _ := guardutil.LocalOrOriginTip(ctx, e.RepoRoot, e.Environ, layer)
			base, _, berr := guardutil.LayerBelow(ctx, e.RepoRoot, e.Environ, tracker, raft.ID, issues, allLayers, iss.ID, mainSHA)
			if berr == nil && base != "" && tip != "" {
				if guardutil.CompleteReason(ctx, e.RepoRoot, e.Environ, tracker, raft, iss, layer, base, tip) == "" {
					state = "complete"
				} else if guardutil.LayerFinished(ctx, e.RepoRoot, e.Environ, tracker, layer, base) {
					state = "finished"
				} else {
					state = "claimed"
				}
			} else {
				state = "claimed"
			}
		}
		rows = append(rows, completion.StackRow{
			Position: pos,
			Issue:    iss.ID,
			Branch:   branch,
			PR:       prLabel,
			State:    state,
		})
	}
	for i := range issues {
		pos := i + 1
		num := prNums[pos]
		if num == "" {
			continue
		}
		body := completion.PRBody(completion.PRBodyInput{
			RaftID: raft.ID,
			Title:  title,
			Theme:  theme,
			Order:  order,
			Rows:   rows,
			Here:   pos,
		})
		body = workprofile.PreservePRProfiles(prBodies[pos], body, activeProfile)
		cmd, cerr := stateutilCommandWithStdin(ctx, e, "gh", []string{"pr", "edit", num, "--body-file", "-"}, body)
		if cerr != nil {
			fmt.Fprintf(e.Stderr, "warning: could not update PR #%s body: %v\n", num, cerr)
			continue
		}
		if out, err := cmd.CombinedOutput(); err != nil {
			fmt.Fprintf(e.Stderr, "warning: could not update PR #%s body: %s\n", num, strings.TrimSpace(string(out)))
		}
	}
}

func stateutilCommandWithStdin(ctx context.Context, e guardutil.Env, name string, args []string, stdin string) (cmdWithOutput, error) {
	cmd, err := CommandInEnv(ctx, e.RepoRoot, e.Environ, name, args...)
	if err != nil {
		return nil, err
	}
	cmd.Stdin = strings.NewReader(stdin)
	return cmd, nil
}

type cmdWithOutput interface {
	CombinedOutput() ([]byte, error)
}
