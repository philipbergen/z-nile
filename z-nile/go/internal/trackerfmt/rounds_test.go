package trackerfmt

import "testing"

func TestMaxDesignN(t *testing.T) {
	t.Parallel()
	if n, ok := MaxDesignN(nil); ok || n != 0 {
		t.Fatalf("nil: got (%d, %v), want (0, false)", n, ok)
	}
	entries := []ReworkEntry{
		{N: 1, Stage: "idea"},
		{N: 2, Stage: "code"},
	}
	if n, ok := MaxDesignN(entries); ok || n != 0 {
		t.Fatalf("no design entries: got (%d, %v), want (0, false)", n, ok)
	}
	entries = append(entries,
		ReworkEntry{N: 3, Stage: "design"},
		ReworkEntry{N: 4, Stage: "idea"},
		ReworkEntry{N: 5, Stage: "design"},
	)
	if n, ok := MaxDesignN(entries); !ok || n != 5 {
		t.Fatalf("multiple design entries: got (%d, %v), want (5, true)", n, ok)
	}
}

func TestReadyToDraftCommit(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		history []DocDesignCommit
		want    string
	}{
		{"empty", nil, ""},
		{"single draft", []DocDesignCommit{{SHA: "a", Design: "draft"}}, ""},
		{"single ready", []DocDesignCommit{{SHA: "a", Design: "ready"}}, ""},
		{"never ready", []DocDesignCommit{
			{SHA: "c", Design: "draft"},
			{SHA: "b", Design: "draft"},
			{SHA: "a", Design: ""},
		}, ""},
		{"currently ready", []DocDesignCommit{
			{SHA: "d", Design: "ready"},
			{SHA: "c", Design: "draft"},
			{SHA: "b", Design: "ready"},
			{SHA: "a", Design: "draft"},
		}, ""},
		{"single reopen", []DocDesignCommit{
			{SHA: "c", Design: "draft"},
			{SHA: "b", Design: "ready"},
			{SHA: "a", Design: "draft"},
		}, "c"},
		{"doc edit after reopen", []DocDesignCommit{
			{SHA: "d", Design: "draft"},
			{SHA: "c", Design: "draft"},
			{SHA: "b", Design: "ready"},
			{SHA: "a", Design: "draft"},
		}, "c"},
		{"second reopen picks newest", []DocDesignCommit{
			{SHA: "f", Design: "draft"},
			{SHA: "e", Design: "draft"},
			{SHA: "d", Design: "ready"},
			{SHA: "c", Design: "draft"},
			{SHA: "b", Design: "ready"},
			{SHA: "a", Design: "draft"},
		}, "e"},
		{"non-draft after ready ignored", []DocDesignCommit{
			{SHA: "d", Design: "draft"},
			{SHA: "c", Design: "preparing"},
			{SHA: "b", Design: "ready"},
		}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := ReadyToDraftCommit(tc.history); got != tc.want {
				t.Errorf("ReadyToDraftCommit() = %q, want %q", got, tc.want)
			}
		})
	}
}
