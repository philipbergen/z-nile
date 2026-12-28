package boundcmd

import (
	"testing"
)

func TestOwnerCommandsRefusedByHook(t *testing.T) {
	t.Parallel()
	ctx := &Context{Checkout: "/repo", Cwd: "/repo", ZN: "/repo/zn"}
	refused := []string{
		"./zn app --owner",
		"./zn app --owner --open",
		"znlive app --owner",
		"./zn approve --owner-apply c0001 --hash 0000",
		"./zn approve --owner-answer c0001 --hash 0000",
		"./zn rework c0001 --owner-apply --stage design --note x",
		"./zn idea --owner-edit c0001 --hash 0000",
		"./zn idea --owner-challenge c0001 --hash 0000",
		"znlive idea c0001 --owner-edit --hash 0000",
		"./zn run --time 60 -- ./zn idea --owner-challenge c0001 --hash 0000",
	}
	for _, cmd := range refused {
		v := Check(cmd, ctx)
		if v.OK {
			t.Errorf("expected hook to refuse %q, got OK", cmd)
		}
		if v.Rule != "approve" {
			t.Errorf("expected rule approve for %q, got %q", cmd, v.Rule)
		}
	}
	if v := Check("./zn rework c0001 --lessons", ctx); !v.OK {
		t.Errorf("expected hook to allow ./zn rework --lessons, got refused: %s", v.Say)
	}
	if v := Check("./zn idea c0001 --mature", ctx); !v.OK {
		t.Errorf("expected hook to allow ./zn idea --mature, got refused: %s", v.Say)
	}
}
