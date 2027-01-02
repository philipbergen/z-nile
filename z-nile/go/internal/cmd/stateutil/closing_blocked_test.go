package stateutil

import (
	"strings"
	"testing"
)

func TestCloseRefusalBlocked(t *testing.T) {
	t.Parallel()
	msg := CloseRefusal(CloseFacts{
		ID:     "c0010",
		Kind:   "issue",
		Where:  "backlog",
		Status: "blocked",
	}, "origin/main")
	if !strings.Contains(msg, "blocked") || !strings.Contains(msg, "resolve") {
		t.Errorf("CloseRefusal on blocked issue = %q, want blocked + resolve message", msg)
	}
}
