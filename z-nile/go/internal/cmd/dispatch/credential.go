package dispatch

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/stateutil"
)

const (
	keychainItem = "zn-dispatch-agent"
	// git asks this for a password. The token is in the variable it reads, never in git's configuration.
	credentialHelper = `!f() { test "$1" = get && echo username=x-access-token && echo "password=$ZN_AGENT_GH_TOKEN"; }; f`
)

// agentToken returns the agent's own GitHub token, which can push branches and open pull requests and cannot merge, bypass main's protection
// or change it. The file ZN_AGENT_TOKEN_FILE names is the only place looked at; else ~/.config/zn/agent-token, else the keychain. The error
// says where it was looked for, and never holds the token.
func (d *dispatcher) agentToken() (string, error) {
	if file := cli.EnvLookup(d.env.Environ, "ZN_AGENT_TOKEN_FILE"); file != "" {
		if token := tokenIn(file); token != "" {
			return token, nil
		}
		return "", fmt.Errorf("no agent credential in %s (ZN_AGENT_TOKEN_FILE): store the agent's token first (zz-rules, Dispatch, the agent credential)", file)
	}
	if home := cli.EnvLookup(d.env.Environ, "HOME"); home != "" {
		if token := tokenIn(filepath.Join(home, ".config", "zn", "agent-token")); token != "" {
			return token, nil
		}
	}
	ctx, cancel := context.WithTimeout(d.ctx, 30*time.Second)
	defer cancel()
	if cmd, err := stateutil.CommandInEnv(ctx, d.root, d.env.Environ, "security", "find-generic-password", "-s", keychainItem, "-w"); err == nil {
		if out, err := cmd.Output(); err == nil {
			if token := withoutSpace(string(out)); token != "" {
				return token, nil
			}
		}
	}
	return "", errors.New("no agent credential: store the agent's token (zz-rules, Dispatch, the agent credential) first")
}

func tokenIn(file string) string {
	raw, _ := os.ReadFile(file) // a file that cannot be read holds no token
	return withoutSpace(string(raw))
}

func withoutSpace(s string) string { return strings.Join(strings.Fields(s), "") }

// agentEnv is what keeps the person's own credentials out of a step: the agent's token for gh and git, a gh configuration folder of its own,
// no ssh agent and no prompt. git's entries go after the ones the environment already carries, which in a check are the repository's guards.
func agentEnv(environ []string, token, configDir string) (map[string]string, error) {
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		return nil, err
	}
	n, _ := strconv.Atoi(cli.EnvLookup(environ, "GIT_CONFIG_COUNT")) // absent, there are none
	first, second := strconv.Itoa(n), strconv.Itoa(n+1)
	return map[string]string{
		"GH_TOKEN":                   token,
		"GITHUB_TOKEN":               token,
		"ZN_AGENT_GH_TOKEN":          token,
		"GH_CONFIG_DIR":              configDir,
		"GH_PROMPT_DISABLED":         "1",
		"GIT_TERMINAL_PROMPT":        "0",
		"SSH_AUTH_SOCK":              "",
		"GIT_CONFIG_COUNT":           strconv.Itoa(n + 2),
		"GIT_CONFIG_KEY_" + first:    "credential.helper",
		"GIT_CONFIG_VALUE_" + first:  "", // an empty entry drops every helper before it
		"GIT_CONFIG_KEY_" + second:   "credential.helper",
		"GIT_CONFIG_VALUE_" + second: credentialHelper,
	}, nil
}
