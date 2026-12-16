// f0618 AC6 (the broker's own refusals, design-review-002 F3): a request only the broker can refuse, because the
// client would never send it, handed to the dispatcher directly with this package's own rig (the one TestBroker uses).
// For kind prep: a prep that also changes a source file, a prep of another draft item than the request names, a
// request whose id is not the step's target, a prep that edits a ready item's check.sh, and auto_merge read from
// origin's main although the candidate commit adds the kind; for kind raft: a member changed beyond its raft: line; and
// a request with another run's token never reaches the broker; and a plain request (no kind) for a commit that moves a
// backlog issue to design: ready is refused, since only brokerLand lands a prep (design-review-003 F3). Each answers
// ok: false with its reason and leaves origin's main where it was.
// SEQUESTERED: check.sh runs it inside a copy of z-nile/go, in internal/cmd/dispatch.
package dispatch

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/publish"
)

// f18Prep is a draft-to-ready prep of id on origin's main, with extra files.
func f18Prep(r *rig, id string, extra map[string]string) string {
	r.t.Helper()
	files := map[string]string{
		items + id + "/" + id + ".md":           issueDoc(id, "prepared-amber-lucky-otter", "", "ready"),
		items + id + "/acceptance/ok.spec.luau": "--!strict\n",
	}
	maps.Copy(files, extra)
	return r.change("origin/main", files)
}

// f18Refused asks the broker to land req for a step whose target is target, and wants a refusal naming want with
// origin's main unchanged.
func f18Refused(r *rig, d *dispatcher, name, target string, req publish.BrokerRequest, want string) {
	r.t.Helper()
	r.git(r.main, "fetch", "-q", r.other, req.SHA)
	before := r.git(r.origin, "rev-parse", "main")
	got := d.brokerLand(target, req)
	if got.OK || !strings.Contains(got.Message, want) {
		r.t.Errorf("%s: %+v, want a refusal naming %q", name, got, want)
	}
	if after := r.git(r.origin, "rev-parse", "main"); after != before {
		r.t.Errorf("%s: a refused landing moved origin's main to %s", name, after)
	}
}

func TestF0618AC6_BrokerRefusesPrep(t *testing.T) {
	r := newRig(t, map[string]string{
		items + "c0014/c0014.md": issueDoc("c0014", "new-amber-lucky-otter", "", "draft"),
		items + "c0014/check.sh": checkText,
	})
	d := r.dispatcher()
	base := r.git(r.origin, "rev-parse", "main")
	req := func(id, sha string) publish.BrokerRequest {
		return publish.BrokerRequest{Token: "run", SHA: sha, Base: base, Kind: "prep", ID: id}
	}
	f18Refused(r, d, "a prep with a source file", "c0010", req("c0010", f18Prep(r, "c0010", map[string]string{"z-nile/lib/x.sh": "# changed\n"})), "z-nile/lib/x.sh")
	f18Refused(r, d, "a prep of another draft item", "c0010", req("c0010", f18Prep(r, "c0014", nil)), "c0014")
	f18Refused(r, d, "a request for another item than the step's", "c0010", req("c0014", f18Prep(r, "c0014", nil)), "c0014")
	f18Refused(r, d, "a prep that edits a ready item's check.sh", "c0010", req("c0010", f18Prep(r, "c0010", map[string]string{items + "c0011/check.sh": "true\n"})), "c0011/check.sh")
}

func TestF0618AC6_BrokerAutoMergeFromOrigin(t *testing.T) {
	gated := strings.Replace(modelsText, `auto_merge = ["prep"]`, `auto_merge = []`, 1)
	r := newRig(t, map[string]string{".models.toml": gated})
	d := r.dispatcher()
	base := r.git(r.origin, "rev-parse", "main")
	sha := f18Prep(r, "c0010", map[string]string{".models.toml": modelsText}) // the candidate itself allows prep
	f18Refused(r, d, "auto_merge without prep on origin", "c0010", publish.BrokerRequest{Token: "run", SHA: sha, Base: base, Kind: "prep", ID: "c0010"}, "auto_merge leaves prep to a human")
}

func TestF0618AC6_BrokerRefusesRaft(t *testing.T) {
	r := newRig(t, map[string]string{".models.toml": strings.Replace(modelsText, `auto_merge = ["prep"]`, `auto_merge = ["prep", "raft"]`, 1)})
	d := r.dispatcher()
	base := r.git(r.origin, "rev-parse", "main")
	member := strings.Replace(issueDoc("c0012", "prepared-jolly-indigo-mellow", "R0013", "ready"), "title: Item c0012", "title: Renamed in a raft", 1)
	sha := r.change("origin/main", map[string]string{items + "c0012/c0012.md": member})
	f18Refused(r, d, "a raft that changes a member beyond its raft: line", "R0013", publish.BrokerRequest{Token: "run", SHA: sha, Base: base, Kind: "raft", ID: "R0013"}, "c0012")
}

func TestF0618AC6_BrokerToken(t *testing.T) {
	dir := t.TempDir()
	sha := strings.Repeat("a", 40)
	write := func(name string, req publish.BrokerRequest) {
		raw, err := json.Marshal(map[string]string{"token": req.Token, "sha": req.SHA, "base": req.Base, "kind": req.Kind, "id": req.ID})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var asked []publish.BrokerRequest
	answer := func(req publish.BrokerRequest) publish.BrokerResult {
		asked = append(asked, req)
		return publish.BrokerResult{OK: true, Message: "pushed", SHA: req.SHA}
	}
	write("1.req", publish.BrokerRequest{Token: "another", SHA: sha, Base: sha, Kind: "prep", ID: "c0010"})
	serveBroker(dir, "run", answer)
	raw, err := os.ReadFile(filepath.Join(dir, "1.res"))
	if err != nil || !strings.Contains(string(raw), `"ok":false`) || !strings.Contains(string(raw), "token differs") {
		t.Fatalf("another run's prep request: %s %v", raw, err)
	}
	if len(asked) != 0 {
		t.Fatalf("another run's prep request reached the broker: %+v", asked)
	}
	write("2.req", publish.BrokerRequest{Token: "run", SHA: sha, Base: sha, Kind: "prep", ID: "c0010"})
	serveBroker(dir, "run", answer)
	if len(asked) != 1 || asked[0].Kind != "prep" || asked[0].ID != "c0010" || asked[0].Base != sha {
		t.Fatalf("this run's prep request reached the broker as %+v", asked)
	}
}

func TestF0618AC6_BrokerPlainRefusesAPrep(t *testing.T) {
	r := newRig(t, nil)
	d := r.dispatcher()
	// a document-only draft-to-ready move: tracker state by today's rule, but a prep, which only brokerLand lands
	sha := r.change("origin/main", map[string]string{items + "c0010/c0010.md": issueDoc("c0010", "prepared-amber-lucky-otter", "", "ready")})
	r.git(r.main, "fetch", "-q", r.other, sha)
	before := r.git(r.origin, "rev-parse", "main")
	ok, said := d.brokerPush(sha)
	if ok {
		t.Errorf("a plain broker request landed a draft-to-ready move of c0010: %q", said)
	}
	if !strings.Contains(said, "c0010") {
		t.Errorf("the plain request's refusal does not name c0010: %q", said)
	}
	if after := r.git(r.origin, "rev-parse", "main"); after != before {
		t.Errorf("a refused plain request moved origin's main to %s", after)
	}
}
