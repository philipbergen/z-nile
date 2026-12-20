package stateutil

import (
	"strings"
	"testing"

	"znile/internal/cmd/cli"
)

func TestC0250StatusBlockedAndEdges(t *testing.T) {
	t.Parallel()
	base, ok := cli.ParseStatus("blocked")
	if !ok || base != "blocked" {
		t.Fatalf("ParseStatus(blocked) = (%q, %v), want (blocked, true)", base, ok)
	}
	stamp, err := cli.CryptoStamp("blocked")
	if err != nil {
		t.Fatalf("CryptoStamp(blocked): %v", err)
	}
	if !strings.HasPrefix(stamp, "blocked-") {
		t.Fatalf("CryptoStamp(blocked) = %q, want blocked-...", stamp)
	}
	if parsed, ok := cli.ParseStatus(stamp); !ok || parsed != "blocked" {
		t.Fatalf("ParseStatus(%q) = (%q, %v), want (blocked, true)", stamp, parsed, ok)
	}

	allowed := [][2]string{
		{"preparing", "blocked"},
		{"active", "blocked"},
		{"blocked", "new"},
		{"blocked", "prepared"},
	}
	for _, edge := range allowed {
		if !CanMoveStatus(edge[0], edge[1]) {
			t.Errorf("CanMoveStatus(%q, %q) = false, want true", edge[0], edge[1])
		}
	}
	disallowed := [][2]string{
		{"new", "blocked"},
		{"prepared", "blocked"},
		{"done", "blocked"},
		{"closed", "blocked"},
		{"blocked", "active"},
		{"blocked", "preparing"},
		{"blocked", "done"},
		{"blocked", "closed"},
		{"blocked", "blocked"},
	}
	for _, edge := range disallowed {
		if CanMoveStatus(edge[0], edge[1]) {
			t.Errorf("CanMoveStatus(%q, %q) = true, want false", edge[0], edge[1])
		}
	}
}
