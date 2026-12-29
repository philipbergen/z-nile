package dispatch

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"znile/internal/gitx"
	"znile/internal/publish"
	"znile/internal/statebus"
	"znile/internal/trackerstate"
)

// serveBroker answers every request in dir with answer. An agent's credential cannot push to main, so a step hands the
// tracker's own commits to the dispatcher that runs it: a request is a file bound to the run by its token, and the
// answer is a file beside it. Claiming one is a rename, which only one server wins. A failure is an answer, never a
// dead dispatcher; a request with another run's token, or one that does not parse, never reaches answer.
func serveBroker(dir, token string, answer func(publish.BrokerRequest) publish.BrokerResult) {
	entries, _ := os.ReadDir(dir) // no folder yet, no request yet
	for _, e := range entries {
		name, isRequest := strings.CutSuffix(e.Name(), ".req")
		stem := filepath.Join(dir, name)
		if !isRequest || os.Rename(stem+".req", stem+".taken") != nil {
			continue
		}
		res := answerRequest(stem+".taken", token, answer)
		_ = os.Remove(stem + ".taken")
		raw, err := json.Marshal(res)
		if err == nil && os.WriteFile(stem+".rtmp", raw, 0o600) == nil {
			_ = os.Rename(stem+".rtmp", stem+".res") // the client waits for this name and gives up by itself
		}
	}
}

func answerRequest(file, token string, answer func(publish.BrokerRequest) publish.BrokerResult) publish.BrokerResult {
	var request publish.BrokerRequest
	raw, err := os.ReadFile(file)
	switch {
	case err != nil || json.Unmarshal(raw, &request) != nil:
		return publish.BrokerResult{Message: "the request does not parse"}
	case token == "" || request.Token != token:
		return publish.BrokerResult{Message: "the request is not this dispatcher's (its run token differs)"}
	case !fullSHA.MatchString(request.SHA), request.Base != "" && !fullSHA.MatchString(request.Base):
		return publish.BrokerResult{Message: "the request does not parse"}
	}
	return answer(request)
}

// answerStep is how a step's broker answers: a state ref push, a staged landing (kind prep or raft, bound to target,
// the step's item) or a plain tracker-state push.
func (d *dispatcher) answerStep(target string, req publish.BrokerRequest) publish.BrokerResult {
	return d.answerStepWithIntent(target, req, nil)
}

func (d *dispatcher) answerStepWithIntent(target string, req publish.BrokerRequest, intent func(base, sha string) error) publish.BrokerResult {
	var ok bool
	var said string
	switch {
	case req.Ref != "":
		if _, allowed := statebus.ParseChannelRef(req.Ref); !allowed {
			return publish.BrokerResult{Message: fmt.Sprintf("ref %q is not an allowed refs/zn/state/* channel", req.Ref)}
		}
		ok, said = d.brokerPushRef(req.Ref, req.SHA)
	case req.Kind != "":
		return d.brokerLandWithIntent(target, req, intent)
	default:
		ok, said = d.brokerPushWithIntent(req.SHA, intent)
	}
	res := publish.BrokerResult{OK: ok, Message: said}
	if ok {
		res.SHA = req.SHA
	}
	return res
}

// brokerPushRef validates sha against statebus.ValidateCommit and pushes it to refs/zn/state/<ch> without touching main.
func (d *dispatcher) brokerPushRef(ref, sha string) (bool, string) {
	ch, allowed := statebus.ParseChannelRef(ref)
	if !allowed {
		return false, fmt.Sprintf("ref %q is not an allowed refs/zn/state/* channel", ref)
	}
	origin := d.pinOrigin()
	remoteRef, err := statebus.RemoteRef("origin", ch)
	if err != nil {
		return false, err.Error()
	}
	_, _, _ = d.gitRaw(d.main, "fetch", "--quiet", origin.fetch, "+"+ref+":"+remoteRef)
	oldSHA := ""
	if out, _, ok := d.gitRaw(d.main, "rev-parse", "--verify", "--quiet", remoteRef); ok {
		oldSHA = strings.TrimSpace(out)
	}
	if verr := statebus.ValidateCommit(context.Background(), d.main, nil, ref, oldSHA, sha); verr != nil {
		return false, "statebus validation refused commit: " + verr.Error()
	}
	lease := oldSHA
	if lease == "" {
		lease = gitx.ZeroOID
	}
	if _, said, ok := d.gitRaw(d.main, "push", "-q", "--force-with-lease="+ref+":"+lease, origin.push, sha+":"+ref); !ok {
		return false, strings.TrimRight(said, " \t\r\n")
	}
	_, _, _ = d.gitRaw(d.main, "update-ref", remoteRef, sha)
	return true, "pushed"
}

// readiedIn says which item a first-parent commit of from..to makes ready, "" for none.
func (d *dispatcher) readiedIn(from, to string) string {
	list, _ := d.git(d.main, "rev-list", "--first-parent", "--reverse", from+".."+to)
	for _, sha := range strings.Fields(list) {
		roots, ok := d.rootsAt(sha + "^")
		if !ok {
			return fmt.Sprintf("the registry of %s^ could not be read", sha)
		}
		ids, ok := trackerstate.Readied(d.inMain, sha+"^", sha, roots)
		if !ok {
			return fmt.Sprintf("could not read the change %s", sha)
		}
		if len(ids) > 0 {
			return fmt.Sprintf("%s makes %s ready", sha, strings.Join(ids, ", "))
		}
	}
	return ""
}

// brokerPush puts sha on main with the person's credential: only a fast-forward of a main fetched now, only tracker state, judged commit by
// commit as the tripwire does, and never forced.
func (d *dispatcher) brokerPush(sha string) (bool, string) {
	return d.brokerPushWithIntent(sha, nil)
}

func (d *dispatcher) brokerPushWithIntent(sha string, intent func(base, sha string) error) (bool, string) {
	origin := d.pinOrigin()
	fresh, _, err := d.fetchInto(d.main, origin.fetch, "refs/heads/main", "broker")
	if err != nil {
		return false, "the broker failed: " + err.Error()
	}
	if fresh == "" {
		return false, "the dispatcher could not fetch origin's main (after retries: the network?)"
	}
	if !d.isAncestor(fresh, sha) {
		return false, fmt.Sprintf("%s is not a fast-forward of main (%s): rebuild it on main and ask again", sha, fresh)
	}
	if why := trackerstate.CheckEach(d.inMain, fresh, sha, d.rootsAt, trackerstate.Options{Sequestered: true}, nil); why != "" {
		return false, "the dispatcher pushes only tracker state to main, commit by commit (squash it and ask again): " + why
	}
	if why := d.readiedIn(fresh, sha); why != "" {
		return false, why + ": only a staged publish makes an item ready (zn publish --prep or --raft, which asks the broker with its kind)"
	}
	if intent != nil {
		if err := intent(fresh, sha); err != nil {
			return false, "the broker could not record push intent: " + err.Error()
		}
	}
	if _, said, ok := d.gitRaw(d.main, "push", "-q", origin.push, sha+":refs/heads/main"); !ok {
		return false, strings.TrimRight(said, " \t\r\n")
	}
	return true, "pushed"
}
