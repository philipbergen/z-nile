package publish

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"znile/internal/gitx"
	"znile/internal/projects"
)

// BrokerNoAnswer is the prefix returned when the dispatcher's publish broker does not answer before its timeout.
const BrokerNoAnswer = "no answer from the dispatcher's publish broker"

// Options configures origin/main CAS publishing and optional broker routing.
type Options struct {
	Remote        string
	Branch        string
	MaxTries      int
	RetryDelay    time.Duration
	AuthorName    string
	AuthorEmail   string
	Guard         GuardOptions
	BrokerDir     string
	BrokerToken   string
	BrokerTimeout time.Duration
	BeforePush    func(attempt int, baseSHA, candidateSHA string)
	Env           []string
}

// Result reports the committed SHA, subject line, and attempt count of a Commit call.
type Result struct {
	SHA      string
	Subject  string
	Attempts int
}

// BrokerRequest is one request to the dispatcher's publish broker: put SHA (built on Base) on main, or on Ref (an
// operational state ref). Kind "prep" or "raft" asks it to land item ID's stage (f0618), which it judges, re-merges
// onto a main that moved and pushes itself; "" is a plain tracker-state push.
type BrokerRequest struct {
	Token string `json:"token"`
	SHA   string `json:"sha"`
	Base  string `json:"base"`
	Kind  string `json:"kind,omitempty"`
	ID    string `json:"id,omitempty"`
	Ref   string `json:"ref,omitempty"`
}

// BrokerResult is the broker's answer: whether it pushed, its words, and the commit that landed (which differs from
// the request's when it re-merged onto a main that moved).
type BrokerResult struct {
	OK      bool   `json:"ok"`
	Message string `json:"message"`
	SHA     string `json:"sha,omitempty"`
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func randomHex16() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

// BrokerPush asks the dispatcher that serves dir to put sha on main, and waits for its answer: whether it did, and its words. token
// names the run; base is the main the commit was built on, "" when the caller does not say. A timeout of 0 is DefaultBrokerTimeout.
func BrokerPush(ctx context.Context, dir, token, sha, base string, timeout time.Duration) (bool, string, error) {
	if timeout <= 0 {
		timeout = DefaultBrokerTimeout
	}
	return brokerPush(ctx, dir, token, sha, base, "", timeout)
}

func isAllowedStateRef(ref string) bool {
	switch ref {
	case "refs/zn/state/status", "refs/zn/state/claims", "refs/zn/state/heartbeats", "refs/zn/state/spend":
		return true
	default:
		return false
	}
}

func isValidHexSHA(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

// BrokerPushRef asks the dispatcher serving dir to validate and push sha onto an operational state ref (refs/zn/state/{status,claims,heartbeats,spend}).
func BrokerPushRef(ctx context.Context, dir, token, ref, sha string) error {
	if !isAllowedStateRef(ref) {
		return fmt.Errorf("broker push ref %q refused: only refs/zn/state/{status,claims,heartbeats,spend} are allowed", ref)
	}
	if !isValidHexSHA(sha) {
		return fmt.Errorf("broker push ref %q refused: invalid commit sha %q", ref, sha)
	}
	ok, msg, err := brokerPush(ctx, dir, token, sha, "", ref, DefaultBrokerTimeout)
	if err != nil {
		return err
	}
	if !ok {
		if msg == "" {
			msg = "rejected"
		}
		return fmt.Errorf("broker push %s failed: %s", ref, msg)
	}
	return nil
}

func brokerPush(ctx context.Context, dir, token, sha, base, ref string, timeout time.Duration) (bool, string, error) {
	res, err := BrokerPushRequest(ctx, dir, BrokerRequest{Token: token, SHA: sha, Base: base, Ref: ref}, timeout)
	return res.OK, res.Message, err
}

// BrokerPushRequest hands req to the dispatcher that serves dir and waits for its answer. A timeout of 0 is
// DefaultBrokerTimeout; a broker that does not answer in time is a refusal that says so.
func BrokerPushRequest(ctx context.Context, dir string, req BrokerRequest, timeout time.Duration) (BrokerResult, error) {
	if timeout <= 0 {
		timeout = DefaultBrokerTimeout
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return BrokerResult{}, fmt.Errorf("create broker dir %s: %w", dir, err)
	}
	id, err := randomHex16()
	if err != nil {
		return BrokerResult{}, fmt.Errorf("generate broker request id: %w", err)
	}
	stem := filepath.Join(dir, id)
	payload, err := json.Marshal(req)
	if err != nil {
		return BrokerResult{}, fmt.Errorf("marshal broker request: %w", err)
	}
	if err := os.WriteFile(stem+".tmp", payload, 0o600); err != nil {
		return BrokerResult{}, fmt.Errorf("write broker request: %w", err)
	}
	if err := os.Rename(stem+".tmp", stem+".req"); err != nil {
		_ = os.Remove(stem + ".tmp")
		return BrokerResult{}, fmt.Errorf("publish broker request: %w", err)
	}

	resPath := stem + ".res"
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	ticker := time.NewTicker(25 * time.Millisecond)
	defer ticker.Stop()

	for {
		if data, rerr := os.ReadFile(resPath); rerr == nil {
			_ = os.Remove(resPath)
			var resp BrokerResult
			if jerr := json.Unmarshal(data, &resp); jerr != nil {
				return BrokerResult{Message: "the broker's answer does not parse"}, nil
			}
			return resp, nil
		}
		select {
		case <-ctx.Done():
			return BrokerResult{}, ctx.Err()
		case <-deadline.C:
			return BrokerResult{Message: fmt.Sprintf("%s in %v", BrokerNoAnswer, timeout)}, nil
		case <-ticker.C:
		}
	}
}

func parseModeAndPath(rec string) (mode, path string, ok bool) {
	tab := strings.IndexByte(rec, '\t')
	if tab <= 0 || tab == len(rec)-1 {
		return "", "", false
	}
	meta := rec[:tab]
	sp := strings.IndexByte(meta, ' ')
	if sp <= 0 {
		return "", "", false
	}
	return meta[:sp], rec[tab+1:], true
}

func firstLine(s string) string {
	if nl := strings.IndexByte(s, '\n'); nl >= 0 {
		return s[:nl]
	}
	return s
}

// batchedReader is publish.Commit's lazy read of base (f0618 §3): the first read of a file in an item folder reads every
// file base holds in that folder through one git cat-file --batch (gitx.BatchReadEnv) and keeps them, so a build's reads
// cost one git process per folder whatever the files in it; any other path is read alone, once. A path under a root
// or the counter that onOrigin does not list is absent with no git at all.
func batchedReader(ctx context.Context, cwd string, env []string, base string, roots []string, onOrigin map[string]string) func(string) (string, bool, error) {
	var mu sync.Mutex
	var folders map[string][]string // item folder (with its trailing slash) -> the blobs base holds in it
	asked := make(map[string]bool)
	got := make(map[string][]byte)
	folderOf := func(p string) string {
		if _, rel, _, ok := ItemPath(p); ok {
			return p[:len(p)-len(rel)]
		}
		return ""
	}
	return func(p string) (string, bool, error) {
		mu.Lock()
		defer mu.Unlock()
		_, listed := onOrigin[p]
		if !listed {
			if p == CounterFile {
				return "", false, nil
			}
			for _, r := range roots {
				if strings.HasPrefix(p, r+"/") {
					return "", false, nil
				}
			}
		}
		if !asked[p] {
			batch := []string{p}
			if dir := folderOf(p); listed && dir != "" {
				if folders == nil {
					folders = make(map[string][]string)
					for q, mode := range onOrigin {
						if mode == "160000" { // a submodule's commit is no blob to read
							continue
						}
						if d := folderOf(q); d != "" {
							folders[d] = append(folders[d], q)
						}
					}
				}
				for _, q := range folders[dir] {
					if q != p && !asked[q] {
						batch = append(batch, q)
					}
				}
			}
			blobs, err := gitx.BatchReadEnv(ctx, cwd, env, base, batch)
			if err != nil {
				return "", false, fmt.Errorf("git cat-file --batch %s:%s: %w", base, p, err)
			}
			for _, q := range batch {
				asked[q] = true
				if b, ok := blobs[q]; ok {
					got[q] = b
				}
			}
		}
		b, ok := got[p]
		if !ok {
			if listed {
				return "", false, fmt.Errorf("git cat-file --batch %s:%s: listed by git ls-tree but not readable", base, p)
			}
			return "", false, nil
		}
		return string(b), true, nil
	}
}

// legacyCounter returns, for a base with no .trackers/next, the first legacy counter on it that parses and its text (c0489): this publish
// moves the counter. It returns "" when the base has the live counter, or no legacy counter that parses.
func legacyCounter(ctx context.Context, cwd string, env []string, base string, onOrigin map[string]string) (file, text string, err error) {
	if _, live := onOrigin[CounterFile]; live {
		return "", "", nil
	}
	for _, legacy := range LegacyCounters() {
		if _, _, cerr := gitx.RunEnv(ctx, cwd, env, nil, "cat-file", "-e", base+":"+legacy); cerr != nil {
			continue
		}
		out, stderr, rerr := gitx.RunEnv(ctx, cwd, env, nil, "show", base+":"+legacy)
		if rerr != nil {
			return "", "", fmt.Errorf("git show %s:%s: %s (%w)", base, legacy, strings.TrimSpace(stderr), rerr)
		}
		if _, ok := parseCounters(out); ok {
			return legacy, out, nil
		}
	}
	return "", "", nil
}

// MoveCounter adds the counter's move to a publish's changes when oldFile (a legacy counter holding oldText) is set: .trackers/next takes
// the legacy counter's values unless the publish raised them already, and oldFile becomes the Tombstone, in the one commit and lease push.
func MoveCounter(changes []Change, oldFile, oldText string) []Change {
	if oldFile == "" {
		return changes
	}
	raised := false
	for _, c := range changes {
		raised = raised || c.Path == CounterFile
	}
	out := append([]Change(nil), changes...)
	if !raised {
		out = append(out, Change{Path: CounterFile, Content: oldText})
	}
	return append(out, Change{Path: oldFile, Content: Tombstone})
}

// Commit runs the origin/main CAS fetch-build-validate-mktree-push loop for tracker-only commits.
func Commit(ctx context.Context, cwd string, build BuildFunc, message func() string, opts Options) (Result, error) {
	if build == nil {
		return Result{}, errors.New("publish: build callback is nil")
	}
	remote := opts.Remote
	if remote == "" {
		remote = DefaultRemote
	}
	branch := opts.Branch
	if branch == "" {
		branch = DefaultBranch
	}
	maxTries := opts.MaxTries
	if maxTries <= 0 {
		maxTries = DefaultMaxTries
	}
	retryDelay := opts.RetryDelay
	if retryDelay <= 0 {
		retryDelay = 50 * time.Millisecond
	}
	brokerDir := opts.BrokerDir
	brokerToken := opts.BrokerToken
	if brokerDir == "" {
		brokerDir = envLookup(opts.Env, "ZN_PUBLISH_BROKER")
		if brokerToken == "" {
			brokerToken = envLookup(opts.Env, "ZN_PUBLISH_TOKEN")
		}
	}
	brokerTimeout := opts.BrokerTimeout
	if brokerTimeout <= 0 {
		brokerTimeout = DefaultBrokerTimeout
	}

	remoteRef := fmt.Sprintf("refs/remotes/%s/%s", remote, branch)
	fetchSpec := fmt.Sprintf("+refs/heads/%s:%s", branch, remoteRef)
	lastErr := ""

	for attempt := 1; attempt <= maxTries; attempt++ {
		if err := ctx.Err(); err != nil {
			return Result{Attempts: attempt - 1}, err
		}

		_, fetchErr, err := gitx.RunEnv(ctx, cwd, opts.Env, nil, "fetch", "-q", remote, fetchSpec)
		if err != nil {
			lastErr = "fetch failed: " + RemoteWords(ctx, cwd, opts.Env, strings.TrimSpace(fetchErr))
			if attempt < maxTries {
				if serr := sleepCtx(ctx, retryDelay*time.Duration(attempt)); serr != nil {
					return Result{Attempts: attempt}, serr
				}
			}
			continue
		}

		revOut, revErr, err := gitx.RunEnv(ctx, cwd, opts.Env, nil, "rev-parse", "--verify", remoteRef+"^{commit}")
		if err != nil {
			return Result{Attempts: attempt}, fmt.Errorf("cannot resolve %s: %s (%w)", remoteRef, strings.TrimSpace(revErr), err)
		}
		base := strings.TrimSpace(revOut)

		reg, err := projects.AtEnv(ctx, cwd, opts.Env, base)
		if err != nil {
			return Result{Attempts: attempt}, fmt.Errorf("origin/%s registry: %w", branch, err)
		}
		roots := reg.Roots()

		listArgs := make([]string, 0, len(roots)+7)
		listArgs = append(listArgs, "ls-tree", "-r", "-z", "--full-tree", base, "--")
		for _, r := range roots {
			listArgs = append(listArgs, r+"/")
		}
		listArgs = append(listArgs, CounterFile)
		listOut, listErr, err := gitx.RunEnv(ctx, cwd, opts.Env, nil, listArgs...)
		if err != nil {
			return Result{Attempts: attempt}, fmt.Errorf("cannot list %s: %s (%w)", remoteRef, strings.TrimSpace(listErr), err)
		}

		onOrigin := make(map[string]string)
		paths := make([]string, 0)
		for _, rec := range strings.Split(listOut, "\x00") {
			if rec == "" {
				continue
			}
			mode, p, ok := parseModeAndPath(rec)
			if !ok {
				continue
			}
			onOrigin[p] = mode
			_, _, root, itemOK := ItemPath(p)
			if Allowed(p, roots, CounterFile) || (itemOK && containsStr(roots, root)) {
				paths = append(paths, p)
			}
		}

		read := batchedReader(ctx, cwd, opts.Env, base, roots, onOrigin)

		oldFile, oldText, err := legacyCounter(ctx, cwd, opts.Env, base, onOrigin)
		if err != nil {
			return Result{Attempts: attempt}, err
		}
		buildRead := read
		if oldFile != "" { // while it moves the counter, this publish reads the legacy counter as .trackers/next
			buildRead = func(p string) (string, bool, error) {
				if p == CounterFile {
					return oldText, true, nil
				}
				return read(p)
			}
		}

		changes, err := build(Snapshot{
			Base:    base,
			Roots:   roots,
			Counter: CounterFile,
			Paths:   paths,
			Read:    buildRead,
		})
		if err != nil {
			return Result{Attempts: attempt}, err
		}
		if err := ValidateChanges(changes, onOrigin, read, roots, CounterFile, opts.Guard); err != nil {
			return Result{Attempts: attempt}, err
		}
		changes = MoveCounter(changes, oldFile, oldText)
		if len(changes) == 0 {
			return Result{SHA: "", Attempts: attempt}, nil
		}

		treeOut, treeErr, err := gitx.RunEnv(ctx, cwd, opts.Env, nil, "rev-parse", "--verify", base+"^{tree}")
		if err != nil {
			return Result{Attempts: attempt}, fmt.Errorf("cannot resolve %s tree: %s (%w)", base, strings.TrimSpace(treeErr), err)
		}
		baseTree := strings.TrimSpace(treeOut)

		treeChanges := make([]gitx.TreeChange, 0, len(changes)*2)
		for _, c := range changes {
			if c.Delete {
				treeChanges = append(treeChanges, gitx.TreeChange{
					Path:   c.Path,
					Delete: true,
				})
				continue
			}
			mode := c.Mode
			if c.From != "" {
				if mode == "" {
					mode = onOrigin[c.From]
				}
				treeChanges = append(treeChanges, gitx.TreeChange{
					Path:   c.From,
					Delete: true,
				})
			} else if mode == "" {
				mode = "100644"
			}
			treeChanges = append(treeChanges, gitx.TreeChange{
				Path:    c.Path,
				Content: []byte(c.Content),
				Mode:    mode,
			})
		}

		newTree, err := gitx.BuildTreeEnv(ctx, cwd, opts.Env, baseTree, treeChanges)
		if err != nil {
			return Result{Attempts: attempt}, err
		}
		if newTree == baseTree {
			return Result{SHA: "", Attempts: attempt}, nil
		}

		msg := ""
		if message != nil {
			msg = message()
		}
		subject := firstLine(msg)

		candidate, err := gitx.CommitTreeEnv(ctx, cwd, opts.Env, newTree, base, msg, opts.AuthorName, opts.AuthorEmail)
		if err != nil {
			return Result{Attempts: attempt}, err
		}
		if opts.BeforePush != nil {
			opts.BeforePush(attempt, base, candidate)
		}

		var pushedOK bool
		var pushMsg string
		if brokerDir != "" {
			var berr error
			pushedOK, pushMsg, berr = brokerPush(ctx, brokerDir, brokerToken, candidate, base, "", brokerTimeout)
			if berr != nil {
				return Result{Attempts: attempt}, berr
			}
		} else {
			lease := fmt.Sprintf("--force-with-lease=refs/heads/%s:%s", branch, base)
			refspec := fmt.Sprintf("%s:refs/heads/%s", candidate, branch)
			_, pushStderr, perr := gitx.RunEnv(ctx, cwd, opts.Env, nil, "push", "-q", lease, remote, refspec)
			pushedOK = perr == nil
			pushMsg = RemoteWords(ctx, cwd, opts.Env, strings.TrimSpace(pushStderr))
		}

		if pushedOK {
			return Result{SHA: candidate, Subject: subject, Attempts: attempt}, nil
		}
		lastErr = pushMsg
		if attempt < maxTries {
			if serr := sleepCtx(ctx, retryDelay*time.Duration(attempt)); serr != nil {
				return Result{Attempts: attempt}, serr
			}
		}
	}

	return Result{Attempts: maxTries}, fmt.Errorf("push rejected after %d tries: %s", maxTries, lastErr)
}
