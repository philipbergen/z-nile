package guardutil

import (
	"fmt"

	"znile/internal/agentenv"
	"znile/internal/cmd/cli"
)

// RefuseAgentFor enforces human-terminal guards: refuses ZN_DISPATCH, ZN_APPROVE_SESSION, agent markers, or non-TTY stdin.
func RefuseAgentFor(env Env, cmdName, what, hint string) error {
	lead := ""
	if what != "" {
		lead = what + ": "
	}
	if cli.EnvLookup(env.Environ, "ZN_DISPATCH") != "" {
		return fmt.Errorf("%s%s is refused while ZN_DISPATCH is set. Run %s yourself, in a terminal.", lead, cmdName, hint)
	}
	if session := cli.EnvLookup(env.Environ, "ZN_APPROVE_SESSION"); session != "" {
		return fmt.Errorf("%s%s is refused inside a walkthrough session (ZN_APPROVE_SESSION is set): an agent never records a %s. Write rulings with zn approve --ruling, then ask the person to run zn approve --apply %s in a terminal.", lead, cmdName, cmdName, session)
	}
	if marker := agentenv.FirstSet(func(k string) string { return cli.EnvLookup(env.Environ, k) }, agentenv.Markers); marker != "" {
		return fmt.Errorf("%s%s is refused inside an agent session (%s is set): only the person records a %s, in their own terminal. If this is your own terminal, open a new one that no agent CLI started.", lead, cmdName, marker, cmdName)
	}
	if !env.IsTTY() {
		return fmt.Errorf("%s%s is refused without a terminal on stdin. Run %s yourself, in a terminal.", lead, cmdName, hint)
	}
	return nil
}
