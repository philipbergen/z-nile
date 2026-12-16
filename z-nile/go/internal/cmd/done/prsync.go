package done

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// PRInfo identifies an open layer pull request and its current base branch.
type PRInfo struct {
	Layer       string
	Number      string
	BaseRefName string
}

// SyncReport summarizes post-push PR base reconciliation results and non-fatal warnings.
type SyncReport struct {
	Retargeted  []PRInfo
	Skipped     []PRInfo
	Warnings    []string
	UsedGraphQL bool
}

var (
	ghRepoRe      = regexp.MustCompile(`(?:^|[/\s@])github\.com[:/]([^/\s?#]+)/([^/\s?#]+)$`)
	positiveIntRe = regexp.MustCompile(`^[1-9][0-9]*$`)
)

// ParseRepo extracts the GitHub owner and repository name from a remote URL or GitHub-shaped path.
func ParseRepo(url string) (owner, repo string, ok bool) {
	clean := strings.TrimRight(strings.TrimSpace(url), "/")
	if clean == "" {
		return "", "", false
	}
	m := ghRepoRe.FindStringSubmatch(clean)
	if m == nil {
		return "", "", false
	}
	owner = m[1]
	repo = strings.TrimSuffix(m[2], ".git")
	if owner == "" || repo == "" || strings.Contains(owner, ":") || strings.Contains(repo, ":") {
		return "", "", false
	}
	return owner, repo, true
}

// BuildQueryArgs builds a single inline variable-bound GraphQL read query for all layer branches.
func BuildQueryArgs(owner, repo string, layers []string) []string {
	varDecls := make([]string, 0, 2+len(layers))
	varDecls = append(varDecls, "$owner:String!", "$name:String!")
	fields := make([]string, 0, len(layers))
	varArgs := make([]string, 0, 4+2*len(layers))
	varArgs = append(varArgs, "-f", "owner="+owner, "-f", "name="+repo)
	for i, layer := range layers {
		idx := i + 1
		varDecls = append(varDecls, fmt.Sprintf("$b%d:String!", idx))
		fields = append(fields, fmt.Sprintf("l%d:pullRequests(headRefName:$b%d,states:[OPEN],first:1){nodes{number baseRefName}}", idx, idx))
		varArgs = append(varArgs, "-f", fmt.Sprintf("b%d=%s", idx, layer))
	}
	query := fmt.Sprintf("query(%s){repository(owner:$owner,name:$name){%s}}", strings.Join(varDecls, ","), strings.Join(fields, " "))
	args := make([]string, 0, 4+len(varArgs))
	args = append(args, "api", "graphql", "-f", "query="+query)
	args = append(args, varArgs...)
	return args
}

func numberString(raw any) (string, bool) {
	switch v := raw.(type) {
	case float64:
		if v > 0 && v == float64(int64(v)) {
			return strconv.FormatInt(int64(v), 10), true
		}
	case json.Number:
		if n, err := v.Int64(); err == nil && n > 0 {
			return strconv.FormatInt(n, 10), true
		}
	case string:
		if positiveIntRe.MatchString(v) {
			return v, true
		}
	}
	return "", false
}

// ParseGraphQL parses a batched GraphQL repository pullRequests response for the given layers.
func ParseGraphQL(stdout string, layers []string) ([]PRInfo, error) {
	var doc map[string]any
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		return nil, err
	}
	if errs, hasErr := doc["errors"]; hasErr && errs != nil {
		return nil, errors.New("graphql returned errors")
	}
	data, ok := doc["data"].(map[string]any)
	if !ok {
		return nil, errors.New("missing data in graphql response")
	}
	repo, ok := data["repository"].(map[string]any)
	if !ok {
		return nil, errors.New("missing data.repository in graphql response")
	}
	prs := make([]PRInfo, 0, len(layers))
	for i, layer := range layers {
		alias := fmt.Sprintf("l%d", i+1)
		field, ok := repo[alias].(map[string]any)
		if !ok {
			return nil, fmt.Errorf("missing %s in graphql response", alias)
		}
		nodes, ok := field["nodes"].([]any)
		if !ok {
			return nil, fmt.Errorf("missing %s.nodes in graphql response", alias)
		}
		if len(nodes) == 0 {
			continue
		}
		node, ok := nodes[0].(map[string]any)
		if !ok {
			return nil, fmt.Errorf("invalid node in %s", alias)
		}
		num, okNum := numberString(node["number"])
		baseRef, okBase := node["baseRefName"].(string)
		if !okNum || !okBase {
			return nil, fmt.Errorf("invalid PR fields in %s", alias)
		}
		prs = append(prs, PRInfo{Layer: layer, Number: num, BaseRefName: baseRef})
	}
	return prs, nil
}

// ParsePRList parses `gh pr list --json number,baseRefName` output or a legacy bare integer stub.
func ParsePRList(stdout, layer string) (PRInfo, bool) {
	trimmed := strings.TrimSpace(stdout)
	if trimmed == "" || trimmed == "null" || trimmed == "[]" {
		return PRInfo{}, false
	}
	if strings.HasPrefix(trimmed, "[") {
		var arr []map[string]any
		if err := json.Unmarshal([]byte(trimmed), &arr); err != nil || len(arr) == 0 {
			return PRInfo{}, false
		}
		num, ok := numberString(arr[0]["number"])
		if !ok {
			return PRInfo{}, false
		}
		baseRef, _ := arr[0]["baseRefName"].(string)
		return PRInfo{Layer: layer, Number: num, BaseRefName: baseRef}, true
	}
	if positiveIntRe.MatchString(trimmed) {
		return PRInfo{Layer: layer, Number: trimmed, BaseRefName: ""}, true
	}
	return PRInfo{}, false
}

// NeedsRetarget partitions pull requests into those needing `--base main` and those already targeting `main`.
func NeedsRetarget(prs []PRInfo) (toEdit, skipped []PRInfo) {
	for _, pr := range prs {
		if pr.BaseRefName == "main" {
			skipped = append(skipped, pr)
		} else {
			toEdit = append(toEdit, pr)
		}
	}
	return toEdit, skipped
}

const prSyncCallTimeout = 30 * time.Second
const prSyncMaxWorkers = 8

// ReconcilePRs queries open layer PRs via one batched GraphQL read (falling back to concurrent pr list)
// and concurrently retargets non-main PRs to main, returning non-fatal warnings on any gh failure.
func ReconcilePRs(ctx context.Context, remoteURL string, layers []string, runGh func(context.Context, ...string) (string, string, int, error)) SyncReport {
	report := SyncReport{}
	if len(layers) == 0 {
		return report
	}

	var prs []PRInfo
	havePRs := false
	if owner, repo, ok := ParseRepo(remoteURL); ok {
		callCtx, cancel := context.WithTimeout(ctx, prSyncCallTimeout)
		out, _, code, err := runGh(callCtx, BuildQueryArgs(owner, repo, layers)...)
		cancel()
		if err == nil && code == 0 {
			if parsed, perr := ParseGraphQL(out, layers); perr == nil {
				prs = parsed
				havePRs = true
				report.UsedGraphQL = true
			}
		}
	}

	if !havePRs {
		type listRes struct {
			out  string
			code int
			err  error
		}
		results := make([]listRes, len(layers))
		sem := make(chan struct{}, prSyncMaxWorkers)
		var wg sync.WaitGroup
		for i, layer := range layers {
			wg.Add(1)
			go func(idx int, br string) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				callCtx, cancel := context.WithTimeout(ctx, prSyncCallTimeout)
				out, _, code, err := runGh(callCtx, "pr", "list", "--head", br, "--state", "open", "--json", "number,baseRefName")
				cancel()
				results[idx] = listRes{out: out, code: code, err: err}
			}(i, layer)
		}
		wg.Wait()
		for i, layer := range layers {
			r := results[i]
			if r.err != nil || r.code != 0 {
				report.Warnings = append(report.Warnings, fmt.Sprintf("warning: could not reconcile pull request for %s after push to main: gh pr list --head %s --state open --json number,baseRefName", layer, layer))
				continue
			}
			if pr, ok := ParsePRList(r.out, layer); ok {
				prs = append(prs, pr)
			}
		}
	}

	toEdit, skipped := NeedsRetarget(prs)
	report.Skipped = skipped
	if len(toEdit) == 0 {
		return report
	}

	editOK := make([]bool, len(toEdit))
	sem := make(chan struct{}, prSyncMaxWorkers)
	var wg sync.WaitGroup
	for i, pr := range toEdit {
		wg.Add(1)
		go func(idx int, p PRInfo) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			callCtx, cancel := context.WithTimeout(ctx, prSyncCallTimeout)
			_, _, code, err := runGh(callCtx, "pr", "edit", p.Number, "--base", "main")
			cancel()
			editOK[idx] = err == nil && code == 0
		}(i, pr)
	}
	wg.Wait()

	for i, pr := range toEdit {
		if editOK[i] {
			report.Retargeted = append(report.Retargeted, pr)
		} else {
			report.Warnings = append(report.Warnings, fmt.Sprintf("warning: could not reconcile pull request for %s after push to main: gh pr edit %s --base main", pr.Layer, pr.Number))
		}
	}
	return report
}
