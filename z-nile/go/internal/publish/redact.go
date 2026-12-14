package publish

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"znile/internal/gitx"
)

var (
	urlSchemeRe  = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9+.-]*://)(.*)$`)
	urlNoUserRe  = regexp.MustCompile(`^[^/@]*@(.*)$`)
	scpRemoteRe  = regexp.MustCompile(`^[^/@:]*@?([^/@:]+):(.*)$`)
	loginPhrases = []string{
		"permission denied",
		"host key verification failed",
		"terminal prompts disabled",
		"could not read username",
		"could not read password",
		"authentication failed",
		"passphrase",
		"askpass",
	}
)

const loginHintSuffix = " (if the tracker's remote needs a login, it could not be asked for here (zn has no terminal): run the command from a terminal, or load the key into an ssh agent (ssh-add), or use a stored credential (a git credential helper))"

func envLookup(env []string, key string) string {
	if env == nil {
		return os.Getenv(key)
	}
	prefix := key + "="
	for _, kv := range env {
		if strings.HasPrefix(kv, prefix) {
			return kv[len(prefix):]
		}
	}
	return ""
}

// Redact replaces every configured origin fetch/push URL form with "<the tracker's address>" when ZN_FRONT_DOOR=1.
func Redact(ctx context.Context, cwd string, env []string, text string) string {
	if envLookup(env, "ZN_FRONT_DOOR") != "1" {
		return text
	}
	forms := make([]string, 0)
	addForm := func(s string) {
		if s != "" {
			forms = append(forms, s)
		}
	}
	urlQueries := [][]string{
		{"remote", "get-url", "--all", "origin"},
		{"remote", "get-url", "--push", "--all", "origin"},
	}
	for _, args := range urlQueries {
		out, _, err := gitx.RunEnv(ctx, cwd, env, nil, args...)
		if err != nil {
			continue
		}
		for _, raw := range strings.Split(strings.TrimSpace(out), "\n") {
			u := strings.TrimSpace(raw)
			if u == "" {
				continue
			}
			variants := []string{u}
			if m := urlSchemeRe.FindStringSubmatch(u); m != nil {
				scheme, rest := m[1], m[2]
				if nu := urlNoUserRe.FindStringSubmatch(rest); nu != nil {
					variants = append(variants, scheme+nu[1])
				}
				if strings.ToLower(scheme) == "file://" {
					variants = append(variants, rest)
				}
			} else if m := scpRemoteRe.FindStringSubmatch(u); m != nil {
				host, path := m[1], m[2]
				variants = append(variants, host+":"+path)
				variants = append(variants, "ssh://"+host+"/"+strings.TrimLeft(path, "/"))
			}
			expanded := make([]string, 0, len(variants)*2)
			for _, v := range variants {
				expanded = append(expanded, v)
				if filepath.IsAbs(v) {
					if phys, perr := filepath.EvalSymlinks(v); perr == nil && phys != "" && phys != v {
						expanded = append(expanded, phys)
					}
				}
			}
			for _, v := range expanded {
				addForm(v)
				trimmed := strings.TrimRight(v, "/")
				addForm(trimmed)
				addForm(strings.TrimSuffix(trimmed, ".git"))
			}
		}
	}
	sort.Slice(forms, func(i, j int) bool {
		return len(forms[i]) > len(forms[j])
	})
	for _, f := range forms {
		text = strings.ReplaceAll(text, f, "<the tracker's address>")
	}
	return text
}

// RemoteWords redacts origin URLs under ZN_FRONT_DOOR=1 and appends a login hint when ZN_NO_TERMINAL=1 and auth failed.
func RemoteWords(ctx context.Context, cwd string, env []string, text string) string {
	text = Redact(ctx, cwd, env, text)
	if envLookup(env, "ZN_FRONT_DOOR") != "1" || envLookup(env, "ZN_NO_TERMINAL") != "1" {
		return text
	}
	lower := strings.ToLower(text)
	for _, phrase := range loginPhrases {
		if strings.Contains(lower, phrase) {
			return text + loginHintSuffix
		}
	}
	return text
}
