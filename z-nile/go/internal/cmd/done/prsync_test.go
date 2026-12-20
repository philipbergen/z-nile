package done

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestPRSyncParseRepo(t *testing.T) {
	t.Parallel()
	cases := []struct {
		url   string
		owner string
		repo  string
		ok    bool
	}{
		{"https://github.com/acme/demo.git", "acme", "demo", true},
		{"https://github.com/acme/demo", "acme", "demo", true},
		{"git@github.com:org-1/repo.name.git", "org-1", "repo.name", true},
		{"/tmp/fixture/github.com/acme/demo.git", "acme", "demo", true},
		{"/tmp/fixture/github.com/fixture.git", "", "", false},
		{"/tmp/d0331-done-moved-github.com/acme/demo.git", "", "", false},
		{"/tmp/plain/origin.git", "", "", false},
	}
	for _, tc := range cases {
		owner, repo, ok := ParseRepo(tc.url)
		if ok != tc.ok || owner != tc.owner || repo != tc.repo {
			t.Fatalf("ParseRepo(%q) = (%q, %q, %v), want (%q, %q, %v)", tc.url, owner, repo, ok, tc.owner, tc.repo, tc.ok)
		}
	}
}

func TestPRSyncBuildQueryArgs(t *testing.T) {
	t.Parallel()
	args := BuildQueryArgs("acme", "demo", []string{"R0010/1/c0010", "R0010/2/c0020"})
	joined := strings.Join(args, " ")
	if !strings.HasPrefix(joined, "api graphql ") {
		t.Fatalf("expected api graphql args, got %v", args)
	}
	if strings.Contains(strings.ToLower(joined), "mutation") {
		t.Fatalf("query must never contain mutation: %s", joined)
	}
	if !strings.Contains(joined, "owner=acme") || !strings.Contains(joined, "name=demo") {
		t.Fatalf("missing owner/name variables: %v", args)
	}
	if !strings.Contains(joined, "b1=R0010/1/c0010") || !strings.Contains(joined, "b2=R0010/2/c0020") {
		t.Fatalf("missing layer branch variables: %v", args)
	}
}

func TestPRSyncParseGraphQLAndPRList(t *testing.T) {
	t.Parallel()
	raw := `{"data":{"repository":{"l1":{"nodes":[{"number":101,"baseRefName":"main"}]},"l2":{"nodes":[]},"l3":{"nodes":[{"number":103,"baseRefName":"R0010/2/c0020"}]}}}}`
	prs, err := ParseGraphQL(raw, []string{"R0010/1/c0010", "R0010/2/c0020", "R0010/3/c0030"})
	if err != nil {
		t.Fatalf("ParseGraphQL failed: %v", err)
	}
	if len(prs) != 2 || prs[0].Number != "101" || prs[0].BaseRefName != "main" || prs[1].Number != "103" {
		t.Fatalf("unexpected PRs: %+v", prs)
	}
	if _, err := ParseGraphQL(`{"errors":[{"message":"bad"}]}`, []string{"R0010/1/c0010"}); err == nil {
		t.Fatal("expected error on GraphQL errors")
	}
	if p, ok := ParsePRList(`[{"number":55,"baseRefName":"R0010/1/c0010"}]`, "R0010/2/c0020"); !ok || p.Number != "55" || p.BaseRefName != "R0010/1/c0010" {
		t.Fatalf("ParsePRList JSON failed: %+v %v", p, ok)
	}
	if p, ok := ParsePRList("1\n", "R0010/1/c0010"); !ok || p.Number != "1" || p.BaseRefName != "" {
		t.Fatalf("ParsePRList legacy stub failed: %+v %v", p, ok)
	}
	if _, ok := ParsePRList("[]", "R0010/1/c0010"); ok {
		t.Fatal("expected empty array to return false")
	}
}

func TestPRSyncReconcileConcurrentAndFallback(t *testing.T) {
	t.Parallel()
	var inFlight atomic.Int32
	var maxInFlight atomic.Int32
	var mu sync.Mutex
	var calls []string

	report := ReconcilePRs(context.Background(), "https://github.com/acme/demo.git", []string{"R0010/1/c0010", "R0010/2/c0020", "R0010/3/c0030"}, func(_ context.Context, args ...string) (string, string, int, error) {
		mu.Lock()
		calls = append(calls, strings.Join(args, " "))
		mu.Unlock()
		if len(args) >= 2 && args[0] == "api" && args[1] == "graphql" {
			return `{"data":{"repository":{"l1":{"nodes":[{"number":101,"baseRefName":"main"}]},"l2":{"nodes":[{"number":102,"baseRefName":"R0010/1/c0010"}]},"l3":{"nodes":[{"number":103,"baseRefName":"R0010/2/c0020"}]}}}}`, "", 0, nil
		}
		if len(args) >= 2 && args[0] == "pr" && args[1] == "edit" {
			cur := inFlight.Add(1)
			for {
				prev := maxInFlight.Load()
				if cur <= prev || maxInFlight.CompareAndSwap(prev, cur) {
					break
				}
			}
			time.Sleep(40 * time.Millisecond)
			inFlight.Add(-1)
			return "", "", 0, nil
		}
		return "", "", 0, nil
	})
	if !report.UsedGraphQL || len(report.Skipped) != 1 || len(report.Retargeted) != 2 || len(report.Warnings) != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
	if maxInFlight.Load() < 2 {
		t.Fatalf("expected concurrent pr edit, maxInFlight=%d", maxInFlight.Load())
	}
	for _, c := range calls {
		if strings.HasPrefix(c, "pr view") || strings.HasPrefix(c, "pr list") {
			t.Fatalf("unexpected gh call when GraphQL succeeded: %s", c)
		}
	}

	// Fallback + warning on edit failure
	fb := ReconcilePRs(context.Background(), "/tmp/github.com/fixture.git", []string{"R0010/1/c0010"}, func(_ context.Context, args ...string) (string, string, int, error) {
		if len(args) >= 2 && args[0] == "pr" && args[1] == "list" {
			return `[{"number":7,"baseRefName":"other"}]`, "", 0, nil
		}
		if len(args) >= 2 && args[0] == "pr" && args[1] == "edit" {
			return "", "edit boom", 1, nil
		}
		return "", "", 0, nil
	})
	if fb.UsedGraphQL || len(fb.Warnings) != 1 || !strings.Contains(fb.Warnings[0], "gh pr edit 7 --base main") {
		t.Fatalf("unexpected fallback report: %+v", fb)
	}
}
