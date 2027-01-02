package escalation

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"znile/internal/cmd/board"
	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/work"
)

func TestC0250WorkAndReadycheckBlocked(t *testing.T) {
	t.Parallel()
	r := work.RaftFact{
		ID:          "R0010",
		Where:       "backlog",
		Status:      "blocked",
		Blocked:     "red-gate",
		DesignReady: true,
		DepsMet:     true,
		Questions:   false,
	}
	if work.Claimable(r) {
		t.Fatal("work.Claimable accepted a blocked raft")
	}
	d := work.ForRaft(r, nil)
	if d.Action != "end" || !strings.Contains(d.Why, "blocked") {
		t.Fatalf("work.ForRaft(blocked) = %+v, want end mentioning blocked", d)
	}
	// RaftFact.Questions stays functional beside Blocked.
	qr := work.RaftFact{ID: "R0020", Where: "backlog", Status: "prepared", DesignReady: true, DepsMet: true, Questions: true}
	if work.Claimable(qr) {
		t.Fatal("work.Claimable accepted a raft with questions.md")
	}
	why, _ := deliveryutil.ReadyCheckReason(deliveryutil.ReadyRaft{
		ID:        "R0010",
		Where:     "backlog",
		Status:    "blocked",
		Dir:       ".trackers/z-nile/rafts/R0010",
		Questions: true,
	})
	if !strings.Contains(why, "is blocked: ./zn resolve R0010") {
		t.Fatalf("ReadyCheckReason(blocked) = %q, want blocked refusal first", why)
	}
}

func TestC0250BoardColumnAndQuotaCapHours(t *testing.T) {
	t.Parallel()
	col, err := board.ColumnOf("blocked", false)
	if err != nil || col != "blocked" {
		t.Fatalf("board.ColumnOf(blocked, false) = (%q, %v), want (blocked, nil)", col, err)
	}
	if !slices.Equal(board.Columns(), []string{"blocked", "ticket", "design", "raft", "ready", "run", "done"}) {
		t.Fatalf("board.Columns() = %v, want blocked first", board.Columns())
	}
	if root := os.Getenv("ZN_ROOT"); root != "" {
		raw, err := os.ReadFile(filepath.Join(root, "z-nile", "templates", "board.html"))
		if err != nil {
			t.Fatalf("read z-nile/templates/board.html: %v", err)
		}
		html := string(raw)
		for _, want := range []string{
			`var COLUMNS = ["blocked", "ticket", "design", "raft", "ready", "run", "done"];`,
			`blocked: "Blocked"`,
			`repeat(7,`,
			`blockedQuestion`,
			`i.blocked`,
		} {
			if !strings.Contains(html, want) {
				t.Errorf("z-nile/templates/board.html missing %q", want)
			}
		}
	}

	// quota_cap_hours: unset -> 0, positive int accepted, 0/negative/float/string refused.
	if s := guardutil.SettingsOf(nil); s.QuotaCapHours != 0 {
		t.Fatalf("default QuotaCapHours = %d, want 0", s.QuotaCapHours)
	}
	goodLayer, err := guardutil.Parse("[dispatch]\nquota_cap_hours = 24\n", ".models.toml")
	if err != nil {
		t.Fatalf("Parse valid quota_cap_hours: %v", err)
	}
	if got := guardutil.SettingsOf([]guardutil.ModelsLayer{goodLayer}).QuotaCapHours; got != 24 {
		t.Fatalf("QuotaCapHours = %d, want 24", got)
	}
	for _, bad := range []string{"0", "-5", "1.5", `"24"`} {
		if _, err := guardutil.Parse("[dispatch]\nquota_cap_hours = "+bad+"\n", ".models.toml"); err == nil || !strings.Contains(err.Error(), "quota_cap_hours") {
			t.Errorf("quota_cap_hours = %s: err = %v, want error naming quota_cap_hours", bad, err)
		}
	}
}
