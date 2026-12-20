package deliveryutil

import (
	"context"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/projects"
	"znile/internal/store"
)

// BoundOnMain is f0619's D1 test on main as ref has it (zn done reads origin/main after its fetch, the dispatcher its own fetched
// main): the first-parent commit whose subject starts `<id>: bind ` while the raft's document is under done/ there, and the
// tracker root it is in; "" when the raft is not bound. zn done and the dispatcher's run gate share it, so there is one test.
func BoundOnMain(ctx context.Context, dir string, environ []string, id, ref string) (sha, root string) {
	if !store.IsRaftID(id) {
		return "", ""
	}
	reg, err := projects.AtEnv(ctx, dir, environ, ref)
	if err != nil {
		return "", ""
	}
	for _, p := range reg.Projects {
		doc := store.DirFor(store.KindRaft, store.StateDone, id, p.Root) + "/" + id + ".md"
		if _, _, code, cerr := cli.GitRun(ctx, dir, environ, "cat-file", "-e", ref+":"+doc); cerr == nil && code == 0 {
			root = p.Root
			break
		}
	}
	if root == "" {
		return "", ""
	}
	out, _, code, lerr := cli.GitRun(ctx, dir, environ, "log", "--first-parent", "--format=%H %s", ref)
	if lerr != nil || code != 0 {
		return "", ""
	}
	for _, line := range strings.Split(out, "\n") {
		h, subj, _ := strings.Cut(strings.TrimSpace(line), " ")
		if strings.HasPrefix(subj, id+": bind ") {
			return h, root
		}
	}
	return "", ""
}
