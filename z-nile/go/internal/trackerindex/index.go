package trackerindex

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"znile/internal/added"
	"znile/internal/completion"
	"znile/internal/decisions"
	"znile/internal/explainer"
	"znile/internal/frontmatter"
	"znile/internal/gitx"
	"znile/internal/ideawork"
	"znile/internal/live"
	"znile/internal/projects"
	"znile/internal/questions"
	"znile/internal/stageproof"
	"znile/internal/statebus"
	"znile/internal/store"
	"znile/internal/trackerfmt"
	"znile/internal/workprofile"
)

var (
	treeItemRe     = regexp.MustCompile(`^(.*)/(issues|rafts)/(active/|done/|retired/)?([fdcR][0-9]{4})/(.+)$`)
	deletedDocPath = []string{
		":(glob).trackers/*/issues/**",
		":(glob).trackers/*/rafts/**",
		":(glob)**/.tracker/issues/**",
		":(glob)**/.tracker/rafts/**",
		":(glob)tracker/issues/**",
		":(glob)tracker/rafts/**",
	}
	doneDocPath = []string{
		":(glob).trackers/*/issues/done/**",
		":(glob).trackers/*/rafts/done/**",
		":(glob)**/.tracker/issues/done/**",
		":(glob)**/.tracker/rafts/done/**",
		":(glob)tracker/issues/done/**",
		":(glob)tracker/rafts/done/**",
	}
	doneRowDayRe         = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}`)
	doneRowTimeRe        = regexp.MustCompile(`^[ T]([0-9]{2}:[0-9]{2})`)
	statsReviewFileRe    = regexp.MustCompile(`^(design-review|review|final-review)-(\d{3})\.md$`)
	statsFindingHeadRe   = regexp.MustCompile(`(?m)^###\s+F\d+\b`)
	statsGuessLineRe     = regexp.MustCompile(`(?m)^-\s+G\d+\b`)
	statsReworkLineRe    = regexp.MustCompile(`(?m)^-\s+W\d+\b`)
	statsReworkGuessRe   = regexp.MustCompile(`guess:\s*(G\d+)`)
	withdrawnScanTimeout = 60 * time.Second
	defaultRebuildTime   = 30 * time.Second
)

// New creates a hot in-memory tracker Index configured by cfg.
func New(cfg Config) *Index {
	if cfg.LostAfter <= 0 {
		cfg.LostAfter = DefaultLostAfter
	}
	if cfg.LostRemoveAfter <= 0 {
		cfg.LostRemoveAfter = DefaultLostRemoveAfter
	}
	if cfg.RebuildTimeout <= 0 {
		cfg.RebuildTimeout = defaultRebuildTime
	}
	if cfg.Clock == nil {
		cfg.Clock = time.Now
	}
	gitDir := cfg.GitCommonDir
	if gitDir == "" && cfg.RepoRoot != "" {
		gitDir = ResolveGitCommonDir(cfg.RepoRoot)
	}
	rctx, rcancel := context.WithCancel(context.Background())
	idx := &Index{
		cfg:           cfg,
		gitDir:        gitDir,
		commitTree:    make(map[string]string),
		rebuildCtx:    rctx,
		rebuildCancel: rcancel,
	}
	if cfg.AsyncWithdrawn {
		idx.withdrawnCtx, idx.withdrawnCancel = context.WithCancel(context.Background())
	}
	if cfg.SnapshotPath != "" {
		snap, discarded, err := LoadDiskSnapshot(cfg.SnapshotPath, cfg.RepoRoot)
		if err == nil && snap != nil {
			idx.hydratedSnap = snap
			idx.snapPtr.Store(snap)
			idx.invalidated.Store(true)
			idx.diskHydrations.Add(1)
		} else if discarded {
			idx.diskDiscards.Add(1)
		}
	}
	return idx
}

func (idx *Index) gitCommonDir() string {
	if idx.gitDir != "" {
		return idx.gitDir
	}
	if idx.cfg.RepoRoot != "" {
		return ResolveGitCommonDir(idx.cfg.RepoRoot)
	}
	return ""
}

// Close cancels any in-flight background SWR rebuild and withdrawn scan and waits for their goroutines to exit.
func (idx *Index) Close() {
	idx.rebuildMu.Lock()
	idx.rebuildClosed = true
	rcancel := idx.rebuildCancel
	idx.rebuildMu.Unlock()
	if rcancel != nil {
		rcancel()
	}
	idx.rebuildWg.Wait()

	idx.withdrawnMu.Lock()
	idx.withdrawnClosed = true
	cancel := idx.withdrawnCancel
	idx.withdrawnMu.Unlock()
	if cancel != nil {
		cancel()
	}
	idx.withdrawnWg.Wait()
	idx.persistSnapshot(idx.snapPtr.Load())
}

// Invalidate marks the cached snapshot stale without acquiring idx.mu so the next Get re-verifies refs and state.
func (idx *Index) Invalidate() {
	idx.invalidated.Store(true)
	idx.withdrawnMu.Lock()
	idx.withdrawnFailedSHA = ""
	idx.withdrawnMu.Unlock()
}

// Stats returns cache hit, miss, tree-skip, and rebuild counters for idx without acquiring idx.mu.
func (idx *Index) Stats() Stats {
	st := Stats{
		Hits:                idx.hits.Load(),
		Misses:              idx.misses.Load(),
		TreeSkips:           idx.treeSkips.Load(),
		IncrementalRebuilds: idx.incrementalRebuild.Load(),
		FullRebuilds:        idx.fullRebuild.Load(),
		StaleServes:         idx.staleServes.Load(),
		AbsentServes:        idx.absentServes.Load(),
		BackgroundRebuilds:  idx.backgroundRebuilds.Load(),
		RebuildErrors:       idx.rebuildErrors.Load(),
		DiskHydrations:      idx.diskHydrations.Load(),
		DiskWrites:          idx.diskWrites.Load(),
		DiskDiscards:        idx.diskDiscards.Load(),
		DiskWriteErrors:     idx.diskWriteErrors.Load(),
	}
	if snap := idx.snapPtr.Load(); snap != nil {
		st.MainCommitSHA = snap.Key.MainCommitSHA
		st.TrackerTreeSHA = snap.Key.TrackerTreeSHA
		st.ItemCount = len(snap.Items)
	}
	return st
}

func (idx *Index) remoteName() string {
	if idx.cfg.Bus != nil && idx.cfg.Bus.Remote != "" {
		return idx.cfg.Bus.Remote
	}
	return "origin"
}

func (idx *Index) readMainCommitFast() string {
	gdir := idx.gitCommonDir()
	if sha, ok := ReadTargetMainFast(gdir, idx.remoteName()); ok {
		return sha
	}
	if sha, ok := ReadRefFast(gdir, "HEAD"); ok {
		return sha
	}
	return ""
}

func (idx *Index) readBusRefPairFast(ch statebus.Channel) string {
	gdir := idx.gitCommonDir()
	localRef, err := statebus.LocalRef(ch)
	if err != nil {
		return ""
	}
	remoteRef, err := statebus.RemoteRef(idx.remoteName(), ch)
	if err != nil {
		return ""
	}
	lsha, _ := ReadRefFast(gdir, localRef)
	rsha, _ := ReadRefFast(gdir, remoteRef)
	if lsha == "" && rsha == "" {
		return ""
	}
	return lsha + "|" + rsha
}

func (idx *Index) currentFastKey(snap *Snapshot) IndexKey {
	now := idx.cfg.Clock()
	var liveSeq int64
	if idx.cfg.LiveCore != nil {
		liveSeq = idx.cfg.LiveCore.DataSeq()
	}
	gdir := idx.gitCommonDir()
	var projs []projects.Project
	if snap != nil {
		projs = snap.Projects
	}
	claimsRef := idx.readBusRefPairFast(statebus.ChannelClaims)
	hbRef := idx.readBusRefPairFast(statebus.ChannelHeartbeats)
	var remoteBucket int64
	if claimsRef != "" || hbRef != "" {
		remoteBucket = now.Unix() / 30
	}
	return IndexKey{
		MainCommitSHA:    idx.readMainCommitFast(),
		StatusRefSHA:     idx.readBusRefPairFast(statebus.ChannelStatus),
		ClaimsRefSHA:     claimsRef,
		HeartbeatsRefSHA: hbRef,
		SpendRefSHA:      idx.readBusRefPairFast(statebus.ChannelSpend),
		RefsSig:          ComputeRefsSig(gdir),
		WorktreesSig:     computeWorktreesSigTargeted(idx.cfg.RepoRoot, projs, snap),
		LiveSeq:          liveSeq,
		RemoteBucket:     remoteBucket,
	}
}

func (idx *Index) fastKeyCoalesced(snap *Snapshot) IndexKey {
	idx.fastKeyMu.Lock()
	if idx.fastKeyInFlight != nil && idx.fastKeySnap == snap {
		call := idx.fastKeyInFlight
		idx.fastKeyMu.Unlock()
		<-call.done
		return call.key
	}
	call := &fastKeyCall{done: make(chan struct{})}
	idx.fastKeySnap = snap
	idx.fastKeyInFlight = call
	idx.fastKeyMu.Unlock()

	key := idx.currentFastKey(snap)
	call.key = key
	close(call.done)

	idx.fastKeyMu.Lock()
	if idx.fastKeyInFlight == call {
		idx.fastKeyInFlight = nil
		idx.fastKeySnap = nil
	}
	idx.fastKeyMu.Unlock()
	return key
}

// SnapshotFast returns the latest published Snapshot without acquiring idx.mu or spawning git subprocesses,
// classifying it as fresh, stale, or absent and triggering a single-flight background rebuild when needed.
func (idx *Index) SnapshotFast() (*Snapshot, IndexState) {
	snap := idx.snapPtr.Load()
	if snap == nil {
		idx.absentServes.Add(1)
		idx.triggerRebuildAsync()
		return nil, IndexAbsent
	}
	if idx.invalidated.Load() || idx.rebuildInFlight.Load() {
		idx.staleServes.Add(1)
		idx.triggerRebuildAsync()
		return snap, IndexStale
	}
	if fastKeysMatch(snap.Key, idx.fastKeyCoalesced(snap)) {
		idx.hits.Add(1)
		return snap, IndexFresh
	}
	idx.staleServes.Add(1)
	idx.triggerRebuildAsync()
	return snap, IndexStale
}

// TriggerWarmRefresh schedules one coalesced background rebuild without blocking the caller.
func (idx *Index) TriggerWarmRefresh() {
	idx.triggerRebuildAsync()
}

func (idx *Index) persistSnapshot(snap *Snapshot) {
	if idx.cfg.SnapshotPath == "" || snap == nil || snap == idx.hydratedSnap {
		return
	}
	idx.diskWriteMu.Lock()
	defer idx.diskWriteMu.Unlock()
	cur := idx.snapPtr.Load()
	if cur == nil || cur == idx.hydratedSnap || cur == idx.lastPersistedSnap {
		return
	}
	if err := WriteDiskSnapshot(idx.cfg.SnapshotPath, idx.cfg.RepoRoot, cur); err != nil {
		idx.diskWriteErrors.Add(1)
		return
	}
	idx.lastPersistedSnap = cur
	idx.diskWrites.Add(1)
}

func (idx *Index) triggerRebuildAsync() {
	idx.rebuildMu.Lock()
	if idx.rebuildClosed {
		idx.rebuildMu.Unlock()
		return
	}
	if idx.rebuildRunning {
		idx.rebuildPending = true
		idx.rebuildMu.Unlock()
		return
	}
	idx.rebuildRunning = true
	idx.rebuildPending = false
	idx.rebuildWg.Add(1)
	idx.rebuildMu.Unlock()
	go idx.runBackgroundRebuild() // owner: Index; ends when Close cancels rebuildCtx or no pending rebuild remains
}

func (idx *Index) runBackgroundRebuild() {
	defer idx.rebuildWg.Done()
	for {
		idx.rebuildMu.Lock()
		if idx.rebuildClosed || idx.rebuildCtx == nil || idx.rebuildCtx.Err() != nil {
			idx.rebuildRunning = false
			idx.rebuildPending = false
			idx.rebuildMu.Unlock()
			return
		}
		parentCtx := idx.rebuildCtx
		idx.rebuildPending = false
		idx.rebuildMu.Unlock()

		idx.backgroundRebuilds.Add(1)
		rctx, cancel := context.WithTimeout(parentCtx, idx.cfg.RebuildTimeout)
		snap, _, err := idx.Get(rctx)
		cancel()

		if err != nil {
			if parentCtx.Err() == nil {
				idx.rebuildErrors.Add(1)
			}
			idx.rebuildMu.Lock()
			idx.rebuildRunning = false
			idx.rebuildPending = false
			idx.rebuildMu.Unlock()
			return
		}

		if snap != nil && idx.cfg.LiveCore != nil && parentCtx.Err() == nil {
			idx.cfg.LiveCore.Do(live.Request{Op: "poke", Proto: live.Proto, Reason: "index:ready"})
		}
		if snap != nil {
			idx.persistSnapshot(snap)
		}

		idx.rebuildMu.Lock()
		if idx.rebuildClosed || !idx.rebuildPending {
			idx.rebuildRunning = false
			idx.rebuildPending = false
			idx.rebuildMu.Unlock()
			return
		}
		// Consume pending before the unlocked currentFastKey probe so any
		// concurrent triggerRebuildAsync() arriving during the probe sets
		// rebuildPending=true again and is never overwritten.
		idx.rebuildPending = false
		idx.rebuildMu.Unlock()

		// Coalesce burst if the newly published snapshot is already fresh.
		if snap != nil && !idx.invalidated.Load() && fastKeysMatch(snap.Key, idx.currentFastKey(snap)) {
			if idx.onPostRebuildProbe != nil {
				idx.onPostRebuildProbe()
			}
			idx.rebuildMu.Lock()
			if idx.rebuildClosed {
				idx.rebuildPending = false
				idx.rebuildRunning = false
				idx.rebuildMu.Unlock()
				return
			}
			if !idx.rebuildPending && !idx.invalidated.Load() {
				idx.rebuildRunning = false
				idx.rebuildMu.Unlock()
				return
			}
			idx.rebuildMu.Unlock()
		}
	}
}

func fastKeysMatch(a, b IndexKey) bool {
	return a.MainCommitSHA == b.MainCommitSHA &&
		a.StatusRefSHA == b.StatusRefSHA &&
		a.ClaimsRefSHA == b.ClaimsRefSHA &&
		a.HeartbeatsRefSHA == b.HeartbeatsRefSHA &&
		a.SpendRefSHA == b.SpendRefSHA &&
		a.RefsSig == b.RefsSig &&
		a.WorktreesSig == b.WorktreesSig &&
		a.LiveSeq == b.LiveSeq &&
		a.RemoteBucket == b.RemoteBucket
}

func (idx *Index) fastBusSnapshot(ctx context.Context) *Snapshot {
	snap := idx.snapPtr.Load()
	inv := idx.invalidated.Load()

	if snap != nil && !inv {
		claimsRef := idx.readBusRefPairFast(statebus.ChannelClaims)
		hbRef := idx.readBusRefPairFast(statebus.ChannelHeartbeats)
		statusRef := idx.readBusRefPairFast(statebus.ChannelStatus)
		var liveSeq int64
		if idx.cfg.LiveCore != nil {
			liveSeq = idx.cfg.LiveCore.DataSeq()
		}
		var remoteBucket int64
		if claimsRef != "" || hbRef != "" {
			remoteBucket = idx.cfg.Clock().Unix() / 30
		}
		if snap.Key.ClaimsRefSHA == claimsRef &&
			snap.Key.HeartbeatsRefSHA == hbRef &&
			snap.Key.StatusRefSHA == statusRef &&
			snap.Key.LiveSeq == liveSeq &&
			snap.Key.RemoteBucket == remoteBucket {
			return snap
		}
	}
	snap, _, err := idx.Get(ctx)
	if err != nil {
		return nil
	}
	return snap
}

// Get returns the current immutable Snapshot, reporting whether it was served from warm cache with zero git/disk rebuilds.
func (idx *Index) Get(ctx context.Context) (retSnap *Snapshot, retHit bool, retErr error) {
	// Fast path under read lock: 0 git subprocesses, 0 .trackers/ reads.
	idx.mu.RLock()
	snap := idx.snap
	inv := idx.invalidated.Load()
	idx.mu.RUnlock()

	if snap != nil && !inv {
		fast := idx.currentFastKey(snap)
		if fastKeysMatch(snap.Key, fast) {
			idx.hits.Add(1)
			return snap, true, nil
		}
	}

	idx.mu.Lock()
	defer idx.mu.Unlock()

	wasInvalidated := idx.invalidated.Swap(false)
	if wasInvalidated {
		idx.layerActiveSig = ""
	}
	defer func() {
		if wasInvalidated && retErr != nil {
			idx.invalidated.Store(true)
		}
	}()

	fast := idx.currentFastKey(idx.snap)

	// Re-check under write lock in case another goroutine just rebuilt.
	if idx.snap != nil && !wasInvalidated && !idx.invalidated.Load() && fastKeysMatch(idx.snap.Key, fast) {
		idx.hits.Add(1)
		return idx.snap, true, nil
	}

	idx.rebuildInFlight.Store(true)
	defer idx.rebuildInFlight.Store(false)

	if idx.cfg.Loader.OnRebuildStart != nil {
		idx.cfg.Loader.OnRebuildStart(ctx)
	}

	idx.misses.Add(1)

	// Case 2: MainCommitSHA unchanged -> live/bus/worktree delta only (0 git tree reads).
	if idx.snap != nil && idx.snap.Key.MainCommitSHA == fast.MainCommitSHA && fast.MainCommitSHA != "" {
		if idx.cfg.AsyncWithdrawn {
			idx.maybeScheduleWithdrawnLocked(fast.MainCommitSHA)
		}
		next, err := idx.applyOverlaysLocked(ctx, idx.snap, fast)
		if err != nil {
			return nil, false, err
		}
		idx.snap = next
		idx.snapPtr.Store(next)
		return next, false, nil
	}

	// Case 3: MainCommitSHA changed -> check TrackerTreeSHA via lightweight ls-tree.
	if idx.snap != nil && fast.MainCommitSHA != "" {
		prevMainSHA := idx.snap.Key.MainCommitSHA
		treeSHA, mainTreeSHA, err := idx.computeTrackerTreeSHA(ctx, fast.MainCommitSHA, idx.snap.Projects)
		if err == nil && treeSHA != "" && treeSHA == idx.snap.Key.TrackerTreeSHA {
			idx.syncWithdrawnOnNonDeletionLocked(prevMainSHA, fast.MainCommitSHA)
			idx.treeSkips.Add(1)
			fast.MainTreeSHA = mainTreeSHA
			fast.TrackerTreeSHA = treeSHA
			next, err := idx.applyOverlaysLocked(ctx, idx.snap, fast)
			if err != nil {
				return nil, false, err
			}
			idx.snap = next
			idx.snapPtr.Store(next)
			return next, false, nil
		}
		// Case 4: TrackerTreeSHA changed -> incremental diff rebuild if projects.toml did not change.
		if err == nil && prevMainSHA != "" {
			next, ok, incErr := idx.tryIncrementalRebuildLocked(ctx, idx.snap, fast, mainTreeSHA, treeSHA)
			if incErr != nil {
				return nil, false, incErr
			}
			if ok {
				idx.syncWithdrawnOnNonDeletionLocked(prevMainSHA, fast.MainCommitSHA)
				idx.incrementalRebuild.Add(1)
				idx.snap = next
				idx.snapPtr.Store(next)
				return next, false, nil
			}
		}
	}

	// Case 5: Cold full rebuild.
	next, err := idx.fullRebuildLocked(ctx, fast)
	if err != nil {
		return nil, false, err
	}
	idx.fullRebuild.Add(1)
	idx.snap = next
	idx.snapPtr.Store(next)
	return next, false, nil
}

// readOnlyGitEnv returns a copy of env (or os.Environ when nil) with GIT_OPTIONAL_LOCKS=0 appended when unset.
func readOnlyGitEnv(env []string) []string {
	base := env
	if base == nil {
		base = os.Environ()
	}
	out := make([]string, len(base), len(base)+1)
	copy(out, base)
	for _, kv := range out {
		if strings.HasPrefix(kv, "GIT_OPTIONAL_LOCKS=") {
			return out
		}
	}
	return append(out, "GIT_OPTIONAL_LOCKS=0")
}

func (idx *Index) gitEnv() []string {
	return readOnlyGitEnv(idx.cfg.Env)
}

func (idx *Index) runGit(ctx context.Context, args ...string) (string, error) {
	if idx.cfg.Loader.OnGitExec != nil {
		idx.cfg.Loader.OnGitExec(args)
	}
	out, stderr, err := gitx.RunEnv(ctx, idx.cfg.RepoRoot, idx.gitEnv(), nil, args...)
	if err != nil {
		return "", fmt.Errorf("git %s: %s (%w)", strings.Join(args, " "), strings.TrimSpace(stderr), err)
	}
	return out, nil
}

func (idx *Index) batchCatFile(ctx context.Context, specs []string) (map[string]string, error) {
	out := make(map[string]string, len(specs))
	if len(specs) == 0 {
		return out, nil
	}
	if idx.cfg.Loader.OnGitExec != nil {
		idx.cfg.Loader.OnGitExec([]string{"cat-file", "--batch"})
	}
	gitEnv := idx.gitEnv()
	gitPath, err := gitx.LookGitInEnv(idx.cfg.RepoRoot, gitEnv)
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, gitPath, "cat-file", "--batch")
	if len(cmd.Args) > 0 {
		cmd.Args[0] = "git"
	}
	cmd.Dir = idx.cfg.RepoRoot
	cmd.Env = gitEnv
	var inBuf bytes.Buffer
	for _, s := range specs {
		inBuf.WriteString(s)
		inBuf.WriteByte('\n')
	}
	cmd.Stdin = &inBuf
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	var stderrBuf bytes.Buffer
	cmd.Stderr = &stderrBuf
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	br := bufio.NewReaderSize(stdoutPipe, 64*1024)
	for _, spec := range specs {
		header, rerr := br.ReadString('\n')
		if rerr != nil {
			_ = cmd.Wait()
			return nil, fmt.Errorf("cat-file --batch header for %s: %w", spec, rerr)
		}
		header = strings.TrimRight(header, "\r\n")
		if strings.HasSuffix(header, " missing") {
			continue
		}
		fields := strings.Fields(header)
		if len(fields) < 3 {
			_ = cmd.Wait()
			return nil, fmt.Errorf("cat-file --batch malformed header %q", header)
		}
		size, perr := strconv.Atoi(fields[2])
		if perr != nil || size < 0 {
			_ = cmd.Wait()
			return nil, fmt.Errorf("cat-file --batch invalid size %q", fields[2])
		}
		body := make([]byte, size)
		if _, rerr := io.ReadFull(br, body); rerr != nil {
			_ = cmd.Wait()
			return nil, fmt.Errorf("cat-file --batch body for %s: %w", spec, rerr)
		}
		_, _ = br.ReadByte() // trailing LF
		out[spec] = string(body)
	}
	if err := cmd.Wait(); err != nil {
		return nil, fmt.Errorf("git cat-file --batch: %s (%w)", strings.TrimSpace(stderrBuf.String()), err)
	}
	return out, nil
}

func (idx *Index) computeTrackerTreeSHA(ctx context.Context, commitSHA string, projs []projects.Project) (trackerTreeSHA string, mainTreeSHA string, err error) {
	if commitSHA == "" {
		return "", "", nil
	}
	if cached, ok := idx.commitTree[commitSHA]; ok {
		mainTreeSHA = cached
	} else {
		if raw, rerr := idx.runGit(ctx, "rev-parse", commitSHA+"^{tree}"); rerr == nil {
			mainTreeSHA = strings.TrimSpace(raw)
			if len(idx.commitTree) >= 256 {
				idx.commitTree = make(map[string]string)
			}
			idx.commitTree[commitSHA] = mainTreeSHA
		}
	}
	args := []string{"ls-tree", commitSHA, "--", projects.File, "z-nile/settings.toml"}
	for _, p := range projs {
		args = append(args, p.Root)
	}
	out, gerr := idx.runGit(ctx, args...)
	if gerr != nil {
		return "", mainTreeSHA, gerr
	}
	lines := make([]string, 0)
	for _, l := range strings.Split(out, "\n") {
		l = strings.TrimSpace(l)
		if l != "" {
			lines = append(lines, l)
		}
	}
	sort.Strings(lines)
	h := sha256.New()
	for _, l := range lines {
		_, _ = h.Write([]byte(l))
		_, _ = h.Write([]byte{'\n'})
	}
	return hex.EncodeToString(h.Sum(nil)), mainTreeSHA, nil
}

type treeBlobEntry struct {
	oid  string
	path string
}

func parseLSTreeOutput(out string) []treeBlobEntry {
	var entries []treeBlobEntry
	for _, line := range strings.Split(out, "\n") {
		if line == "" {
			continue
		}
		meta, path, ok := strings.Cut(line, "\t")
		if !ok || path == "" {
			continue
		}
		fields := strings.Fields(meta)
		if len(fields) < 3 || fields[1] != "blob" {
			continue
		}
		entries = append(entries, treeBlobEntry{oid: fields[2], path: path})
	}
	return entries
}

func shouldReadItemFile(where, id, rel string) bool {
	if rel == id+".md" {
		return true
	}
	if where == "done" {
		switch rel {
		case "approval.md", "decisions.md", "provenance.md", "spend.md", "explainer.html", "guesses.md", "rework.md":
			return true
		}
		if statsReviewFileRe.MatchString(rel) {
			return true
		}
		return strings.HasPrefix(rel, "spend.d/") && (strings.HasSuffix(rel, ".tsv") || strings.HasSuffix(rel, ".md"))
	}
	if where == "retired" {
		return rel == "approval.md" || rel == "decisions.md"
	}
	switch rel {
	case "check.sh", "guesses.md", "approval.md", "decisions.md", "provenance.md", "rework.md", "idea-review-001.md", "idea-refute-001.md", "questions.md", "trace.md", "spend.md", "explainer.html":
		return true
	}
	if strings.HasPrefix(rel, "spend.d/") && (strings.HasSuffix(rel, ".tsv") || strings.HasSuffix(rel, ".md")) {
		return true
	}
	if name, ok := strings.CutPrefix(rel, "acceptance/"); ok && isDisplaySpec(name) {
		return true
	}
	if reviewFileRe.MatchString(rel) || refuteFileRe.MatchString(rel) {
		return true
	}
	return false
}

func (idx *Index) loadReadyHoldersLocked(ctx context.Context, mainSHA string) map[string]ReadyHolder {
	if mainSHA == "" {
		return map[string]ReadyHolder{}
	}
	if idx.holdersSHA == mainSHA && idx.holders != nil {
		return idx.holders
	}
	out := make(map[string]ReadyHolder)
	logOut, err := idx.runGit(ctx, "log", mainSHA, "--format=%x1e%s%x09%an <%ae>%x09%cI%x0a%b", "--grep=^tracker: ready")
	if err == nil {
		for _, rec := range strings.Split(logOut, "\x1e") {
			head, body, _ := strings.Cut(rec, "\n")
			parts := strings.SplitN(head, "\t", 3)
			if len(parts) != 3 {
				continue
			}
			idRest, ok := strings.CutPrefix(parts[0], "tracker: ready ")
			if !ok || len(idRest) < 5 || !isRaftID(idRest[:5]) {
				continue
			}
			rid := idRest[:5]
			if _, exists := out[rid]; exists {
				continue
			}
			h := ReadyHolder{Who: parts[1], When: parts[2]}
			tr := trackerfmt.ParseReadyTrailers(body)
			h.Lands = tr.Lands
			h.Optimistic = tr.Optimistic
			h.Ons = tr.Ons
			if len(tr.Ons) > 0 {
				h.On = tr.Ons[0]
			}
			h.Host = tr.Host
			out[rid] = h
		}
	}
	idx.holdersSHA = mainSHA
	idx.holders = out
	return out
}

func parseDoneRowInstant(when string) (float64, bool) {
	day := doneRowDayRe.FindString(when)
	if day == "" {
		return 0, false
	}
	clock := "00:00"
	if m := doneRowTimeRe.FindStringSubmatch(when[len(day):]); m != nil {
		clock = m[1]
	}
	ts, err := time.Parse(time.RFC3339, day+"T"+clock+":00Z")
	if err != nil {
		return 0, false
	}
	return float64(ts.Unix()), true
}

func (idx *Index) loadDoneAtLocked(ctx context.Context, mainSHA string, items map[string]*IndexedItem) map[string]float64 {
	if mainSHA == "" {
		return map[string]float64{}
	}
	if idx.doneAtSHA == mainSHA && idx.doneAt != nil {
		return idx.doneAt
	}
	out := make(map[string]float64)
	args := append([]string{"log", mainSHA, "-m", "--first-parent", "--reverse", "--name-status", "--no-renames", "--format=%x1e%cI", "--"}, doneDocPath...)
	if logOut, err := idx.runGit(ctx, args...); err == nil {
		for _, rec := range strings.Split(logOut, "\x1e") {
			rec = strings.TrimSpace(rec)
			if rec == "" {
				continue
			}
			head, body, _ := strings.Cut(rec, "\n")
			ts, err := time.Parse(time.RFC3339, strings.TrimSpace(head))
			if err != nil {
				continue
			}
			sec := float64(ts.Unix())
			added := make(map[string]bool)
			deleted := make(map[string]bool)
			for _, line := range strings.Split(body, "\n") {
				statusCode, path, ok := strings.Cut(strings.TrimSpace(line), "\t")
				if !ok || path == "" {
					continue
				}
				m := treeItemRe.FindStringSubmatch(path)
				if m == nil || m[3] != "done/" || m[5] != m[4]+".md" {
					continue
				}
				id := m[4]
				switch {
				case strings.HasPrefix(statusCode, "D"):
					deleted[id] = true
				case strings.HasPrefix(statusCode, "A"):
					added[id] = true
				}
			}
			for id := range deleted {
				if !added[id] {
					delete(out, id)
				}
			}
			for id := range added {
				if _, exists := out[id]; !exists {
					out[id] = sec
				}
			}
		}
	}
	// Fallback for legacy done issues/rafts lacking a git done/ arrival commit: match board/collect.go dateDone() using committed spend files.
	missingDirs := make([]string, 0)
	missingIssues := make(map[string]*IndexedItem)
	missingRafts := make([]*IndexedItem, 0)
	for _, it := range items {
		if it.Where != "done" {
			continue
		}
		if _, ok := out[it.ID]; ok {
			continue
		}
		if it.Kind == "issue" {
			missingIssues[it.ID] = it
			missingDirs = append(missingDirs, it.Dir)
		} else if it.Kind == "raft" {
			missingRafts = append(missingRafts, it)
		}
	}
	// Also inspect committed spend for member issues of undated done rafts.
	for _, r := range missingRafts {
		for _, mid := range r.Issues {
			if _, ok := missingIssues[mid]; ok {
				continue
			}
			if mi := items[mid]; mi != nil && mi.Kind == "issue" {
				missingIssues[mid] = mi
				missingDirs = append(missingDirs, mi.Dir)
			}
		}
	}
	if len(missingDirs) > 0 {
		sort.Strings(missingDirs)
		lsArgs := append([]string{"ls-tree", "-r", mainSHA, "--"}, missingDirs...)
		if lsOut, err := idx.runGit(ctx, lsArgs...); err == nil {
			type spendRef struct {
				id  string
				rel string
				oid string
			}
			refs := make([]spendRef, 0)
			oidSet := make(map[string]bool)
			oids := make([]string, 0)
			for _, e := range parseLSTreeOutput(lsOut) {
				m := treeItemRe.FindStringSubmatch(e.path)
				if m == nil {
					continue
				}
				rel := m[5]
				if rel != "spend.md" && !(strings.HasPrefix(rel, "spend.d/") && (strings.HasSuffix(rel, ".tsv") || strings.HasSuffix(rel, ".md"))) {
					continue
				}
				refs = append(refs, spendRef{id: m[4], rel: rel, oid: e.oid})
				if !oidSet[e.oid] {
					oidSet[e.oid] = true
					oids = append(oids, e.oid)
				}
			}
			if len(oids) > 0 {
				if blobs, berr := idx.batchCatFile(ctx, oids); berr == nil {
					byItem := make(map[string]map[string]string)
					for _, ref := range refs {
						if byItem[ref.id] == nil {
							byItem[ref.id] = make(map[string]string)
						}
						byItem[ref.id][ref.rel] = blobs[ref.oid]
					}
					newest := make(map[string]float64, len(byItem))
					for id, files := range byItem {
						for _, row := range parseCommittedSpend(files) {
							if at, ok := parseDoneRowInstant(row.When); ok && at > newest[id] {
								newest[id] = at
							}
						}
					}
					for id, it := range missingIssues {
						if it.Where == "done" {
							if _, exists := out[id]; !exists {
								if at := newest[id]; at > 0 {
									out[id] = at
								}
							}
						}
					}
					for _, r := range missingRafts {
						latest := 0.0
						for _, mid := range r.Issues {
							if at := newest[mid]; at > latest {
								latest = at
							}
						}
						if latest > 0 {
							out[r.ID] = latest
						}
					}
				}
			}
		}
	}
	idx.doneAtSHA = mainSHA
	idx.doneAt = out
	return out
}

func parseDirItems(reg projects.Registry, rootToProj map[string]string, entries []treeBlobEntry, blobs map[string]string, templates map[string]bool, promoted map[string]map[string]string, preCodeOff bool) ([]IndexedItem, map[string]*IndexedItem) {
	type dirBucket struct {
		root      string
		project   string
		kind      string
		where     string
		id        string
		dir       string
		files     map[string]string
		blobSHAs  map[string]string
		legacyDoc string
	}
	buckets := make(map[string]*dirBucket)
	for _, e := range entries {
		m := treeItemRe.FindStringSubmatch(e.path)
		if m == nil {
			continue
		}
		root, kindDir, stateDir, id, rel := m[1], m[2], m[3], m[4], m[5]
		proj, knownRoot := rootToProj[root]
		if !knownRoot {
			continue
		}
		kind := "issue"
		if kindDir == "rafts" {
			kind = "raft"
		}
		if (kind == "issue" && !isIssueID(id)) || (kind == "raft" && !isRaftID(id)) {
			continue
		}
		where := strings.TrimSuffix(stateDir, "/")
		if where == "" {
			where = "backlog"
		}
		dir := root + "/" + kindDir + "/" + stateDir + id
		b := buckets[dir]
		if b == nil {
			b = &dirBucket{
				root:     root,
				project:  proj,
				kind:     kind,
				where:    where,
				id:       id,
				dir:      dir,
				files:    make(map[string]string),
				blobSHAs: make(map[string]string),
			}
			buckets[dir] = b
		}
		b.blobSHAs[rel] = e.oid
		if text, ok := blobs[e.oid]; ok {
			b.files[rel] = text
		}
		if strings.HasPrefix(rel, id+"-") && strings.HasSuffix(rel, ".md") && !strings.Contains(rel, "/") {
			b.legacyDoc = rel
		}
	}

	dirs := make([]string, 0, len(buckets))
	for d := range buckets {
		dirs = append(dirs, d)
	}
	sort.Strings(dirs)

	allDirs := make([]IndexedItem, 0, len(dirs))
	byID := make(map[string]*IndexedItem, len(dirs))
	for _, d := range dirs {
		b := buckets[d]
		var promSpecs map[string]string
		if promoted != nil && b.kind == "issue" {
			promSpecs = promoted[reg.PromotedDir(b.root, b.id)]
		}
		item := buildIndexedItem(b.root, b.project, b.kind, b.where, b.id, b.dir, b.files, b.blobSHAs, b.legacyDoc, templates, promSpecs, preCodeOff)
		allDirs = append(allDirs, item)
		cp := item
		byID[item.ID] = &cp
	}
	return allDirs, byID
}

func parseCommittedSpend(files map[string]string) []trackerfmt.SpendRow {
	var rows []trackerfmt.SpendRow
	if md, ok := files["spend.md"]; ok && md != "" {
		if parsed, err := trackerfmt.ParseSpendLedgerRows(md); err == nil {
			rows = append(rows, parsed...)
		}
	}
	keys := make([]string, 0)
	for rel := range files {
		if strings.HasPrefix(rel, "spend.d/") {
			keys = append(keys, rel)
		}
	}
	sort.Strings(keys)
	for _, rel := range keys {
		text := files[rel]
		if text == "" {
			continue
		}
		if strings.HasSuffix(rel, ".tsv") {
			if parsed, err := trackerfmt.ParseSpendTSV(text); err == nil {
				rows = append(rows, parsed...)
			}
		} else if strings.HasSuffix(rel, ".md") {
			if parsed, err := trackerfmt.ParseSpendLedgerRows(text); err == nil {
				rows = append(rows, parsed...)
			}
		}
	}
	return rows
}

func workedByOf(provenanceText string, spend []trackerfmt.SpendRow, busTSVs map[string]string, lifeCut, claimWorker string) []string {
	var raw []string
	if cw := strings.TrimSpace(claimWorker); cw != "" {
		raw = append(raw, cw)
	}
	allSpend := make([]trackerfmt.SpendRow, 0, len(spend)+len(busTSVs)*4)
	seenSpend := make(map[string]bool, len(spend)+len(busTSVs)*4)
	for _, r := range spend {
		allSpend = append(allSpend, r)
		seenSpend[trackerfmt.RenderSpendTSVRow(r)] = true
	}
	if len(busTSVs) > 0 {
		keys := make([]string, 0, len(busTSVs))
		for k := range busTSVs {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			parsed, err := trackerfmt.ParseSpendTSV(busTSVs[k])
			if err != nil {
				continue
			}
			for _, r := range parsed {
				if lifeCut != "" && len(r.When) >= len(lifeCut) && r.When[:len(lifeCut)] < lifeCut {
					continue
				}
				key := trackerfmt.RenderSpendTSVRow(r)
				if seenSpend[key] {
					continue
				}
				seenSpend[key] = true
				allSpend = append(allSpend, r)
			}
		}
	}
	for _, phase := range []string{"deliver", "build"} {
		var best *trackerfmt.SpendRow
		for i := range allSpend {
			r := allSpend[i]
			if r.Phase == phase && r.Model != "" {
				if best == nil || r.When >= best.When {
					rc := r
					best = &rc
				}
			}
		}
		if best != nil {
			raw = append(raw, best.Model)
			break
		}
	}
	if provenanceText != "" {
		if rows, err := trackerfmt.ParseProvenance(provenanceText); err == nil {
			for _, row := range rows {
				switch row.Event {
				case "delivered", "unblocked", "rafted", "confirmed", "ranked":
				default:
					continue
				}
				actor := strings.TrimSuffix(row.Actor, " (from git, first add)")
				actor = strings.TrimSuffix(actor, " (from git)")
				actor = strings.TrimSpace(actor)
				if actor == "" || actor == "unknown" {
					continue
				}
				raw = append(raw, actor)
			}
		}
	}
	kept, _ := trackerfmt.SanitizeAssignees(raw)
	if len(kept) == 0 {
		return nil
	}
	sort.Strings(kept)
	return kept
}

func buildIndexedItem(root, project, kind, where, id, dir string, files, blobSHAs map[string]string, legacyDoc string, templates map[string]bool, promotedSpecs map[string]string, preCodeOff bool) IndexedItem {
	docRel := id + ".md"
	docText, docExists := files[docRel]
	if !docExists && blobSHAs[docRel] != "" {
		docExists = true
	}
	fm := trackerfmt.LenientFront(docText)
	mainStatus := effectiveMainStatus(fm, where)
	closed := mainStatus == "closed"
	if kind == "issue" && where == "backlog" {
		if base, ok := parseStatusBase(fm["status"]); ok && base == "closed" {
			closed = true
			mainStatus = "closed"
		}
	}
	item := IndexedItem{
		ID:              id,
		Kind:            kind,
		Where:           where,
		Dir:             dir,
		Doc:             dir + "/" + docRel,
		Root:            root,
		Project:         project,
		Type:            fm["type"],
		Title:           fm["title"],
		Slug:            fm["slug"],
		Raft:            fm["raft"],
		Design:          fm["design"],
		Risk:            fm["risk"],
		Tributary:       fm["tributary"],
		Cohort:          fm["cohort"],
		Touched:         trackerfmt.TouchedModules(docText),
		Created:         fm["created"],
		WontDo:          fm["wont_do"],
		Idea:            fm["idea"],
		DocBlobSHA:      blobSHAs[docRel],
		MainStatus:      mainStatus,
		MainStatusRaw:   fm["status"],
		EffectiveStatus: mainStatus,
		StatusStamp:     fm["status"],
		CloseReason:     strings.TrimSpace(fm["wont_do"]),
		Issues:          frontmatter.IDList(fm["issues"]),
		DependsOn:       frontmatter.IDList(fm["depends_on"]),
		Grouped:         parseGroupedMap(fm["grouped"]),
		Solo:            fm["solo"] == "true",
		Single:          fm["single"] == "true",
		Light:           fm["light"] == "true",
		Emergent:        fm["emergent"] == "true",
		Closed:          closed,
		DocExists:       docExists,
		LegacyDoc:       legacyDoc,
		DocText:         docText,
		ApprovalState:   "none",
	}
	if item.Type == "" && kind == "issue" {
		if t, ok := store.TypeForPrefix(id[:1]); ok {
			item.Type = t
		}
	}
	if kind == "issue" && fm["assignees"] != "" {
		if parsed, err := trackerfmt.ParseAssignees(fm["assignees"]); err == nil {
			item.Assignees = parsed
		}
	}
	if sz, err := strconv.Atoi(strings.TrimSpace(fm["size"])); err == nil {
		item.Size = sz
	}
	if kind == "issue" && fm["fixes"] != "" {
		rawFixes := frontmatter.IDList(fm["fixes"])
		var cleanFixes []string
		for _, f := range rawFixes {
			if f != "" && !strings.HasPrefix(f, "R") {
				cleanFixes = append(cleanFixes, f)
			}
		}
		sort.Strings(cleanFixes)
		item.Fixes = cleanFixes
	}
	if kind == "issue" {
		for rel, body := range files {
			if m := statsReviewFileRe.FindStringSubmatch(rel); m != nil {
				item.ReviewRounds++
				n := len(statsFindingHeadRe.FindAllString(body, -1))
				item.FindingsTotal += n
				if m[2] == "001" {
					item.FindingsRound1 += n
				}
			}
		}
		if gText, ok := files["guesses.md"]; ok {
			item.GuessesTotal = len(statsGuessLineRe.FindAllString(gText, -1))
		}
		changedGuesses := make(map[string]bool)
		if rText, ok := files["rework.md"]; ok {
			item.SendBacks = len(statsReworkLineRe.FindAllString(rText, -1))
			for _, m := range statsReworkGuessRe.FindAllStringSubmatch(rText, -1) {
				changedGuesses[m[1]] = true
			}
		}
		if item.GuessesTotal > 0 {
			u := item.GuessesTotal - len(changedGuesses)
			if u < 0 {
				u = 0
			}
			item.GuessesUnchanged = u
		}
	}

	if checkSh, ok := files["check.sh"]; ok || blobSHAs["check.sh"] != "" {
		item.HasCheckSh = true
		item.CheckShText = checkSh
		item.HasExecCheck = trackerfmt.CheckShHasExecutableCheck(checkSh)
	}
	if _, ok := fm["waits"]; ok {
		item.HasWaits = true
	}
	if qText, ok := files["questions.md"]; ok {
		item.HasQuestionsFile = true
		item.QuestionsText = qText
		item.HasQuestions = questions.IsUnanswered(qText)
	} else if _, ok := blobSHAs["questions.md"]; ok {
		item.HasQuestionsFile = true
		item.HasQuestions = true
	}
	if _, ok := blobSHAs["trace.md"]; ok {
		item.HasTrace = true
	}
	if kind == "raft" && docText != "" {
		item.OrderSection = trackerfmt.OrderSection(docText)
	}
	guessesErr := ""
	if gText, ok := files["guesses.md"]; ok {
		item.HasGuesses = true
		if where != "done" {
			item.GuessesText = gText
			if gs, gerr := trackerfmt.ParseGuesses(gText); gerr == nil {
				active := trackerfmt.ActiveGuesses(gs)
				facts := make([]GuessFact, 0, len(active))
				for _, g := range active {
					facts = append(facts, GuessFact{
						ID: g.ID, Step: g.Step, When: g.When, Open: g.Open, Chose: g.Chose, Why: g.Why,
					})
				}
				item.Guesses = facts
				item.GuessesCount = len(facts)
			} else {
				guessesErr = gerr.Error()
			}
		}
	}
	if aText, ok := files["approval.md"]; ok {
		item.HasApproval = true
		item.ApprovalText = aText
	}
	if rText, ok := files["rework.md"]; ok {
		item.HasRework = true
		if where != "done" {
			item.ReworkText = rText
			if rwEntries, rerr := trackerfmt.ParseRework(rText); rerr == nil {
				item.ReworkEntries = rwEntries
			}
		}
	}
	irText, hasIR := files["idea-review-001.md"]
	if hasIR {
		item.HasIdeaReview = true
		item.IdeaReviewText = irText
		item.IdeaApproved = trackerfmt.VerdictPasses(trackerfmt.VerdictOf(irText))
	}
	if kind == "issue" {
		if sha := blobSHAs[explainer.File]; sha != "" {
			item.HasExplainer = true
			item.ExplainerBlobSHA = sha
		}
		if expHTML, ok := files[explainer.File]; ok {
			item.HasExplainer = true
			item.ExplainerHTML = expHTML
		}
		item.ProvenanceText = files["provenance.md"]
		item.CommittedSpend = parseCommittedSpend(files)
		if dText, ok := files["decisions.md"]; ok {
			item.DecisionsText = dText
			doc, derrs := decisions.Parse(dText)
			if len(derrs) == 0 {
				item.Decisions = &doc
			} else {
				item.DecisionsErrs = derrs
			}
		}
		lifeCut := ""
		if len(item.Created) >= 10 {
			lifeCut = item.Created[:10]
		}
		item.WorkedBy = workedByOf(item.ProvenanceText, item.CommittedSpend, nil, lifeCut, "")
	}
	if where != "done" && where != "retired" && docText != "" {
		openPending := trackerfmt.OpenPending(docText)
		item.HasOpenHuman = len(openPending) > 0
		if len(openPending) > 0 {
			item.OpenHuman = openPending
		}
		item.IdeaRefusal = trackerfmt.IdeaDesignRefusal(docText, irText, hasIR, id)

		sec := trackerfmt.Sections(docText, templates)
		item.Problem = sec.Problem
		item.Solution = sec.Solution
		item.Comments = sec.Comments
		item.Fenced = make([]FencedPart, 0, len(sec.Fenced))
		for _, f := range sec.Fenced {
			item.Fenced = append(item.Fenced, FencedPart{Heading: f.Heading, Lines: f.Lines})
		}
		item.DesignParts = make([]SectionPart, 0, len(sec.Design))
		for _, dp := range sec.Design {
			item.DesignParts = append(item.DesignParts, SectionPart{Heading: dp.Heading, Text: dp.Text, Size: len(dp.Text)})
		}
		if sec.Acceptance != "" {
			item.ExtraParts = append(item.ExtraParts, SectionPart{Heading: "Acceptance criteria", Text: sec.Acceptance, Size: len(sec.Acceptance)})
		}
		if sec.TestPlan != "" {
			item.ExtraParts = append(item.ExtraParts, SectionPart{Heading: "Test plan", Text: sec.TestPlan, Size: len(sec.TestPlan)})
		}
		prev := trackerfmt.PreviewOf(sec)
		item.Preview = prev
		item.ProblemSize = prev.ProblemSize
		item.SolutionSize = prev.SolutionSize
		item.Clipped = prev.Clipped

		specs := map[string]string{}
		displaySpecs := map[string]string{}
		reviews := make([]ReviewFact, 0)
		reviewFiles := map[string]string{}
		for rel, body := range files {
			if name, ok := strings.CutPrefix(rel, "acceptance/"); ok {
				if strings.HasSuffix(name, ".spec.luau") && name != ".spec.luau" {
					specs[name] = body
					displaySpecs[name] = body
				} else if isDisplaySpec(name) {
					displaySpecs[name] = body
				}
			}
			if m := reviewFileRe.FindStringSubmatch(rel); m != nil {
				reviewFiles[rel] = body
				reviews = append(reviews, ReviewFact{Name: m[1], Verdict: trackerfmt.VerdictOf(body)})
			} else if refuteFileRe.MatchString(rel) {
				reviewFiles[rel] = body
			}
		}
		if len(specs) == 0 && len(promotedSpecs) > 0 {
			for name, body := range promotedSpecs {
				if strings.HasSuffix(name, ".spec.luau") {
					specs[name] = body
				}
			}
		}
		if len(displaySpecs) == 0 && len(promotedSpecs) > 0 {
			for name, body := range promotedSpecs {
				if isDisplaySpec(name) {
					displaySpecs[name] = body
				}
			}
		}
		sort.Slice(reviews, func(i, j int) bool { return reviews[i].Name < reviews[j].Name })
		item.AcceptanceSpecs = specs
		item.DisplaySpecs = displaySpecs
		item.Reviews = reviews
		item.ReviewFiles = reviewFiles

		if kind == "issue" {
			if docText != "" {
				sum := sha256.Sum256([]byte(docText))
				item.DocHash = hex.EncodeToString(sum[:])
			}
			hasAnyIdeaRev := item.HasIdeaReview
			if !hasAnyIdeaRev {
				for k := range reviewFiles {
					if strings.HasPrefix(k, "idea-review-") && strings.HasSuffix(k, ".md") {
						hasAnyIdeaRev = true
						break
					}
				}
			}
			item.Captured = ideawork.IsCaptured(item.Idea, hasAnyIdeaRev)
			if where == "backlog" {
				item.IdeaStage = string(ideawork.ClassifyIdeaState(item.EffectiveStatus, item.Design, item.Idea, len(item.OpenHuman)))
			}
			item.ApprovalMode = fm["approval"]
			if guessesErr != "" {
				item.ApprovalContractErr = guessesErr
				item.ApprovalState = "bad"
			} else {
				parts, cerr := trackerfmt.BuildContract(docText, item.CheckShText, specs, item.GuessesText)
				if cerr != nil {
					item.ApprovalContractErr = cerr.Error()
					item.ApprovalState = "bad"
				} else {
					item.ApprovalHash = trackerfmt.HashContract(parts)
					page := explainer.PagePath(item.Dir)
					if expHTML, ok := files[explainer.File]; ok {
						v := explainer.Extract(page, expHTML, item.ApprovalHash, item.Touched)
						item.Explainer = &v
					} else {
						v := explainer.View{Valid: false, Problems: []string{explainer.MissingProblem(page, item.ApprovalHash)}}
						item.Explainer = &v
					}
					if dParts, derr := trackerfmt.BuildDesignReworkContract(docText, item.CheckShText, specs, item.GuessesText); derr == nil {
						item.DesignReworkHash = trackerfmt.HashContract(dParts)
					}
					item.HasPostCodeApproval = trackerfmt.HasPostCodeApproval(item.ProvenanceText, item.ApprovalHash)
					verdict := trackerfmt.EvalApproval(item.ApprovalText, item.HasApproval, parts)
					item.ApprovalState = verdict.State
					item.ApprovalChanged = verdict.Changed
					if verdict.Row != nil {
						item.LastApprovalWhen = verdict.Row.When
					}
					item.ApprovalValid = verdict.State == "holds"
				}
			}
			if len(item.ReworkEntries) > 0 {
				layerState := "backlog"
				if where == "active" {
					layerState = "unfinished"
				}
				rwSt := trackerfmt.EvalReworkState(item.ReworkEntries, item.Design == "ready", item.ApprovalHash, item.ApprovalHash != "", item.DesignReworkHash, item.DesignReworkHash != "", layerState, "", item.LastApprovalWhen)
				item.ReworkOpen = rwSt.Open
				if rwSt.OpenEntry != nil {
					item.ReworkStage = rwSt.OpenEntry.Stage
				} else if rwSt.Latest != nil {
					item.ReworkStage = rwSt.Latest.Stage
				} else {
					item.ReworkStage = item.ReworkEntries[len(item.ReworkEntries)-1].Stage
				}
				if rwSt.HasSince {
					n := rwSt.Since
					item.ReworkSince = &n
				}
			}
			_, item.ApprovalWhy = waitingReason(&item, preCodeOff, false)
		}
	}
	return item
}

func finalizeGraphAndAudit(snap *Snapshot) {
	ids := make([]string, 0, len(snap.Items))
	for id := range snap.Items {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	snap.ItemIDs = ids

	deps := make(map[string][]string, len(ids))
	revDeps := make(map[string][]string, len(ids))
	members := make(map[string][]string)

	for _, id := range ids {
		it := snap.Items[id]
		if len(it.DependsOn) > 0 {
			dCopy := append([]string(nil), it.DependsOn...)
			deps[id] = dCopy
			for _, dep := range dCopy {
				revDeps[dep] = append(revDeps[dep], id)
			}
		}
		if it.Kind == "raft" && len(it.Issues) > 0 {
			members[id] = append([]string(nil), it.Issues...)
		}
	}
	for k := range revDeps {
		sort.Strings(revDeps[k])
	}
	snap.Deps = deps
	snap.ReverseDeps = revDeps
	snap.Members = members

	// Collapse approval modes per raft (folding in final-review Approval: raises) and refresh ApprovalWhy.
	for _, id := range ids {
		it := snap.Items[id]
		if it == nil || it.Kind != "raft" || it.Where == "done" || it.Where == "retired" {
			continue
		}
		memberModes := make(map[string]string, len(it.Issues))
		for _, mid := range it.Issues {
			m := snap.Items[mid]
			if m == nil {
				continue
			}
			if mode, err := trackerfmt.ResolveApprovalMode(m.ApprovalMode, m.Risk, m.Type, snap.PreCodeApprovalOff); err == nil {
				memberModes[mid] = mode
			}
		}
		if len(memberModes) == 0 {
			continue
		}
		var finals []string
		for name, body := range it.ReviewFiles {
			if strings.HasPrefix(name, "final-review-") && strings.HasSuffix(name, ".md") {
				finals = append(finals, body)
			}
		}
		if len(finals) > 0 {
			if raises, prob := trackerfmt.ApprovalRaisedBy(finals, memberModes); prob == "" {
				for mid, raised := range raises {
					memberModes[mid] = trackerfmt.EffectiveApprovalFloor(memberModes[mid], raised)
				}
			}
		}
		modeList := make([]string, 0, len(memberModes))
		for _, mode := range memberModes {
			modeList = append(modeList, mode)
		}
		unitMode := trackerfmt.StrictestApproval(modeList)
		lands := false
		if rh, ok := snap.ReadyHolders[id]; ok {
			lands = rh.Lands
		}
		for _, mid := range it.Issues {
			if m := snap.Items[mid]; m != nil {
				m.UnitMode = unitMode
				_, m.ApprovalWhy = waitingReason(m, snap.PreCodeApprovalOff, lands)
			}
		}
	}
	for _, id := range ids {
		it := snap.Items[id]
		if it == nil || it.Kind != "issue" || it.UnitMode != "" {
			continue
		}
		if mode, err := trackerfmt.ResolveApprovalMode(it.ApprovalMode, it.Risk, it.Type, snap.PreCodeApprovalOff); err == nil {
			it.UnitMode = mode
		}
		lands := false
		if it.Raft != "" {
			if rh, ok := snap.ReadyHolders[it.Raft]; ok {
				lands = rh.Lands
			}
		}
		_, it.ApprovalWhy = waitingReason(it, snap.PreCodeApprovalOff, lands)
	}

	// Compute Themes, raft Risk, and active raft Since on each item.
	for _, id := range ids {
		it := snap.Items[id]
		own := definedTributaryOf(snap, it.Root, it.Tributary, it.Where == "done")
		if it.Kind == "raft" {
			mLines := make([]string, 0, len(it.Issues))
			mRisks := make([]string, 0, len(it.Issues))
			missingMembers := 0
			for _, mid := range it.Issues {
				mi := snap.Items[mid]
				if mi == nil || !mi.DocExists {
					missingMembers++
					continue
				}
				mLines = append(mLines, mi.Tributary)
				mRisks = append(mRisks, mi.Risk)
			}
			it.Themes = tributaryThemesOf(own, mLines)
			if lvl, err := trackerfmt.LevelForMembers(mRisks, missingMembers); err == nil {
				it.Risk = lvl
			} else {
				it.Risk = ""
			}
			if it.Where == "active" {
				if rh, ok := snap.ReadyHolders[id]; ok && rh.When != "" {
					if ts, err := time.Parse(time.RFC3339, rh.When); err == nil {
						sec := float64(ts.Unix())
						it.Since = &sec
					}
				}
			} else if it.Where == "done" {
				if ts, ok := snap.DoneAt[id]; ok {
					sec := ts
					it.Since = &sec
				} else {
					it.Since = nil
				}
			}
		} else {
			it.Themes = []string{own}
			if it.Where == "done" {
				if ts, ok := snap.DoneAt[id]; ok {
					sec := ts
					it.Since = &sec
				} else {
					it.Since = nil
				}
			}
		}
	}

	// Compute ItemProblems & SharedNumbers matching query/list.go.
	probs := make([]ItemProblem, 0)
	byKindID := make(map[string][]string, len(snap.AllDirs))
	byKindOrder := make([]string, 0, len(snap.AllDirs))
	for i := range snap.AllDirs {
		d := &snap.AllDirs[i]
		key := d.Kind + ":" + d.ID
		if _, exists := byKindID[key]; !exists {
			byKindOrder = append(byKindOrder, key)
		}
		byKindID[key] = append(byKindID[key], d.Dir)
		if d.DocExists {
			if d.Slug == "" {
				probs = append(probs, ItemProblem{
					Level:   "error",
					Code:    "no-slug",
					Path:    d.Dir,
					Message: fmt.Sprintf("%s.md has no slug:", d.ID),
				})
			}
		} else if d.LegacyDoc != "" {
			probs = append(probs, ItemProblem{
				Level:   "error",
				Code:    "legacy-name",
				Path:    d.Dir,
				Message: fmt.Sprintf("%s uses the legacy name; run tracker.sh migrate", d.LegacyDoc),
			})
		} else {
			probs = append(probs, ItemProblem{
				Level:   "error",
				Code:    "no-document",
				Path:    d.Dir,
				Message: fmt.Sprintf("no %s.md", d.ID),
			})
		}
	}
	for _, key := range byKindOrder {
		paths := byKindID[key]
		if len(paths) > 1 {
			for _, p := range paths {
				others := make([]string, 0, len(paths)-1)
				for _, q := range paths {
					if q != p {
						others = append(others, q)
					}
				}
				probs = append(probs, ItemProblem{
					Level:   "error",
					Code:    "duplicate",
					Path:    p,
					Message: "the same id is also at " + strings.Join(others, ", "),
				})
			}
		}
	}
	sort.Slice(probs, func(i, j int) bool {
		if probs[i].Path != probs[j].Path {
			return probs[i].Path < probs[j].Path
		}
		return probs[i].Code < probs[j].Code
	})
	snap.Problems = probs

	seenIssue := make(map[string]bool)
	issueIDs := make([]string, 0)
	for i := range snap.AllDirs {
		d := &snap.AllDirs[i]
		if d.Kind != "issue" || !isIssueID(d.ID) || d.Where == "retired" || !d.DocExists || seenIssue[d.ID] {
			continue
		}
		seenIssue[d.ID] = true
		issueIDs = append(issueIDs, d.ID)
	}
	sort.Strings(issueIDs)
	byNum := make(map[string][]string)
	for _, id := range issueIDs {
		byNum[id[1:]] = append(byNum[id[1:]], id)
	}
	shared := make(map[string][]string)
	for num, list := range byNum {
		if len(list) > 1 {
			shared[num] = list
		}
	}
	snap.SharedNumbers = shared
}

func extractPromotedSpecs(reg projects.Registry, entries []treeBlobEntry, blobs map[string]string) map[string]map[string]string {
	accRoots := reg.AcceptanceRoots()
	if len(accRoots) == 0 {
		return nil
	}
	out := make(map[string]map[string]string)
	for _, e := range entries {
		if !isDisplaySpec(e.path) {
			continue
		}
		for _, ar := range accRoots {
			prefix := ar + "/"
			rest, ok := strings.CutPrefix(e.path, prefix)
			if !ok {
				continue
			}
			id, rel, hasSlash := strings.Cut(rest, "/")
			if !hasSlash || !isIssueID(id) || rel == "" {
				continue
			}
			text, has := blobs[e.oid]
			if !has {
				continue
			}
			dir := ar + "/" + id
			if out[dir] == nil {
				out[dir] = make(map[string]string)
			}
			out[dir][rel] = text
			break
		}
	}
	return out
}

func applyWithdrawnFilter(raw []trackerfmt.Withdrawn, exists map[string]bool, compactionMap map[string]string) ([]WithdrawnStub, int) {
	if len(raw) == 0 {
		return []WithdrawnStub{}, 0
	}
	filtered := make([]trackerfmt.Withdrawn, 0, len(raw))
	for _, w := range raw {
		if exists[w.ID] {
			continue
		}
		item := w
		if to, ok := compactionMap[w.ID]; ok {
			item.Fate = "renumbered"
			item.To = to
		}
		filtered = append(filtered, item)
	}
	kept := min(len(filtered), trackerfmt.WithdrawnMax)
	stubs := make([]WithdrawnStub, 0, kept)
	for _, w := range filtered[:kept] {
		kind := "ticket"
		if strings.HasPrefix(w.ID, "R") {
			kind = "raft"
		}
		stubs = append(stubs, WithdrawnStub{
			ID:      w.ID,
			Kind:    kind,
			When:    w.When,
			Subject: w.Subject,
			Fate:    w.Fate,
			To:      w.To,
		})
	}
	return stubs, len(filtered) - kept
}

func cloneSnapshotWithWithdrawn(cur *Snapshot, stubs []WithdrawnStub, cut int) *Snapshot {
	return &Snapshot{
		Key:                cur.Key,
		BuiltAt:            cur.BuiltAt,
		Projects:           cur.Projects,
		Tributaries:        cur.Tributaries,
		Items:              cur.Items,
		ItemIDs:            cur.ItemIDs,
		AllDirs:            cur.AllDirs,
		Withdrawn:          stubs,
		WithdrawnCut:       cut,
		WorktreeApprovals:  cur.WorktreeApprovals,
		Deps:               cur.Deps,
		ReverseDeps:        cur.ReverseDeps,
		Members:            cur.Members,
		Claims:             cur.Claims,
		Workers:            cur.Workers,
		Problems:           cur.Problems,
		SharedNumbers:      cur.SharedNumbers,
		ReadyHolders:       cur.ReadyHolders,
		DoneAt:             cur.DoneAt,
		Templates:          cur.Templates,
		PreCodeApprovalOff: cur.PreCodeApprovalOff,
	}
}

func (idx *Index) runWithdrawnLog(ctx context.Context, mainSHA string) ([]trackerfmt.Withdrawn, error) {
	args := append([]string{"log", mainSHA, "--no-renames", "--diff-filter=D", "--format=@@%x09%cs%x09%s", "--name-only", "--"}, deletedDocPath...)
	logOut, err := idx.runGit(ctx, args...)
	if err != nil {
		return nil, err
	}
	return trackerfmt.ParseWithdrawn(logOut, nil, nil), nil
}

func (idx *Index) isWithdrawnClosed() bool {
	idx.withdrawnMu.Lock()
	closed := idx.withdrawnClosed
	idx.withdrawnMu.Unlock()
	return closed
}

func (idx *Index) scheduleWithdrawnUnderLock(mainSHA string) {
	if idx.withdrawnClosed || idx.withdrawnSHA == mainSHA || idx.withdrawnFailedSHA == mainSHA {
		return
	}
	idx.withdrawnTarget = mainSHA
	if idx.withdrawnRunning {
		return
	}
	idx.withdrawnRunning = true
	idx.withdrawnWg.Add(1)
	go idx.runWithdrawnWorker(mainSHA) // owner: Index; ends when Close cancels withdrawnCtx or no newer target remains
}

func (idx *Index) maybeScheduleWithdrawnLocked(mainSHA string) {
	if mainSHA == "" || !idx.cfg.AsyncWithdrawn {
		return
	}
	idx.withdrawnMu.Lock()
	idx.scheduleWithdrawnUnderLock(mainSHA)
	idx.withdrawnMu.Unlock()
}

func (idx *Index) syncWithdrawnOnNonDeletionLocked(prevMainSHA, newMainSHA string) {
	if newMainSHA == "" {
		return
	}
	idx.withdrawnMu.Lock()
	if prevMainSHA != "" && idx.withdrawnSHA == prevMainSHA {
		idx.withdrawnSHA = newMainSHA
		idx.withdrawnMu.Unlock()
		return
	}
	if idx.cfg.AsyncWithdrawn {
		idx.scheduleWithdrawnUnderLock(newMainSHA)
	}
	idx.withdrawnMu.Unlock()
}

func (idx *Index) runWithdrawnWorker(initialSHA string) {
	defer idx.withdrawnWg.Done()
	targetSHA := initialSHA
	for targetSHA != "" {
		idx.withdrawnMu.Lock()
		parentCtx := idx.withdrawnCtx
		closed := idx.withdrawnClosed
		idx.withdrawnMu.Unlock()
		if closed || parentCtx == nil || parentCtx.Err() != nil {
			idx.withdrawnMu.Lock()
			idx.withdrawnRunning = false
			idx.withdrawnMu.Unlock()
			return
		}

		scanCtx, cancel := context.WithTimeout(parentCtx, withdrawnScanTimeout)
		raw, err := idx.runWithdrawnLog(scanCtx, targetSHA)
		scanErr := scanCtx.Err()
		cancel()

		if scanErr != nil && parentCtx.Err() != nil {
			idx.withdrawnMu.Lock()
			idx.withdrawnRunning = false
			idx.withdrawnMu.Unlock()
			return
		}

		if err != nil {
			idx.withdrawnMu.Lock()
			if idx.withdrawnClosed {
				idx.withdrawnRunning = false
				idx.withdrawnMu.Unlock()
				return
			}
			idx.withdrawnFailedSHA = targetSHA
			if idx.withdrawnTarget != "" && idx.withdrawnTarget != targetSHA {
				targetSHA = idx.withdrawnTarget
				idx.withdrawnMu.Unlock()
				continue
			}
			idx.withdrawnRunning = false
			idx.withdrawnMu.Unlock()
			return
		}

		idx.withdrawnMu.Lock()
		if idx.withdrawnClosed {
			idx.withdrawnRunning = false
			idx.withdrawnMu.Unlock()
			return
		}
		idx.withdrawnRaw = raw
		idx.withdrawnSHA = targetSHA
		idx.withdrawnFailedSHA = ""
		idx.withdrawnMu.Unlock()

		// Strict lock order: acquire idx.mu without holding withdrawnMu.
		withdrawnChanged := false
		var updated *Snapshot
		idx.mu.Lock()
		if idx.snap != nil && !idx.isWithdrawnClosed() {
			exists := make(map[string]bool, len(idx.snap.Items))
			for id := range idx.snap.Items {
				exists[id] = true
			}
			stubs, cut := applyWithdrawnFilter(raw, exists, idx.compactionMap)
			if cut != idx.snap.WithdrawnCut || !slices.Equal(idx.snap.Withdrawn, stubs) {
				withdrawnChanged = true
			}
			updated = cloneSnapshotWithWithdrawn(idx.snap, stubs, cut)
			idx.snap = updated
			idx.snapPtr.Store(updated)
		}
		idx.mu.Unlock()
		if withdrawnChanged && idx.cfg.LiveCore != nil {
			idx.cfg.LiveCore.Do(live.Request{Op: "poke", Proto: live.Proto, Reason: "index:ready"})
		}
		if withdrawnChanged && updated != nil && !idx.isWithdrawnClosed() {
			idx.persistSnapshot(updated)
		}

		idx.withdrawnMu.Lock()
		if idx.withdrawnClosed || idx.withdrawnTarget == "" || idx.withdrawnTarget == targetSHA {
			idx.withdrawnRunning = false
			idx.withdrawnMu.Unlock()
			return
		}
		targetSHA = idx.withdrawnTarget
		idx.withdrawnMu.Unlock()
	}
}

func (idx *Index) requestWithdrawnLocked(ctx context.Context, mainSHA string, byID map[string]*IndexedItem, compactionMap map[string]string) ([]WithdrawnStub, int) {
	if mainSHA == "" {
		return []WithdrawnStub{}, 0
	}
	exists := make(map[string]bool, len(byID))
	for id := range byID {
		exists[id] = true
	}
	if idx.cfg.AsyncWithdrawn {
		idx.withdrawnMu.Lock()
		cachedRaw := idx.withdrawnRaw
		idx.scheduleWithdrawnUnderLock(mainSHA)
		idx.withdrawnMu.Unlock()
		return applyWithdrawnFilter(cachedRaw, exists, compactionMap)
	}

	idx.withdrawnMu.Lock()
	cachedSHA := idx.withdrawnSHA
	cachedRaw := idx.withdrawnRaw
	idx.withdrawnMu.Unlock()
	if cachedSHA == mainSHA && cachedRaw != nil {
		return applyWithdrawnFilter(cachedRaw, exists, compactionMap)
	}
	raw, err := idx.runWithdrawnLog(ctx, mainSHA)
	if err != nil {
		return []WithdrawnStub{}, 0
	}
	idx.withdrawnMu.Lock()
	idx.withdrawnSHA = mainSHA
	idx.withdrawnRaw = raw
	idx.withdrawnMu.Unlock()
	return applyWithdrawnFilter(raw, exists, compactionMap)
}

func (idx *Index) fullRebuildLocked(ctx context.Context, fast IndexKey) (*Snapshot, error) {
	var reg projects.Registry
	var err error
	if fast.MainCommitSHA != "" {
		reg, err = projects.AtEnv(ctx, idx.cfg.RepoRoot, idx.gitEnv(), fast.MainCommitSHA)
	}
	if err != nil || fast.MainCommitSHA == "" {
		reg, err = projects.Load(idx.cfg.RepoRoot)
		if err != nil {
			return nil, err
		}
	}

	var trackerTreeSHA, mainTreeSHA string
	if fast.MainCommitSHA != "" {
		trackerTreeSHA, mainTreeSHA, err = idx.computeTrackerTreeSHA(ctx, fast.MainCommitSHA, reg.Projects)
		if err != nil {
			return nil, err
		}
	}
	fast.MainTreeSHA = mainTreeSHA
	fast.TrackerTreeSHA = trackerTreeSHA
	fast.WorktreesSig = ComputeWorktreesSig(idx.cfg.RepoRoot, reg.Projects)

	rootToProj := make(map[string]string, len(reg.Projects))
	lsArgs := []string{"ls-tree", "-r", fast.MainCommitSHA, "--", "z-nile/settings.toml", "z-nile/templates/issue/doc.md", "z-nile/templates/raft/doc.md", ".trackers/compaction.txt", "z-nile/compaction.txt"}
	for _, p := range reg.Projects {
		rootToProj[p.Root] = p.Name
		lsArgs = append(lsArgs, p.Root)
	}
	accRoots := reg.AcceptanceRoots()
	lsArgs = append(lsArgs, accRoots...)

	var entries []treeBlobEntry
	if fast.MainCommitSHA != "" {
		out, gerr := idx.runGit(ctx, lsArgs...)
		if gerr != nil {
			return nil, gerr
		}
		entries = parseLSTreeOutput(out)
	}

	// Collect unique blob OIDs to read in one batch.
	wantOIDs := make(map[string]bool)
	oidList := make([]string, 0, len(entries))
	addOID := func(oid string) {
		if oid != "" && !wantOIDs[oid] {
			wantOIDs[oid] = true
			oidList = append(oidList, oid)
		}
	}
	settingsOID := ""
	issueTmplOID := ""
	raftTmplOID := ""
	compactOID := ""
	legacyCompactOID := ""
	tribOIDs := make(map[string]string)
	for _, e := range entries {
		switch e.path {
		case "z-nile/settings.toml":
			settingsOID = e.oid
			addOID(e.oid)
			continue
		case "z-nile/templates/issue/doc.md":
			issueTmplOID = e.oid
			addOID(e.oid)
			continue
		case "z-nile/templates/raft/doc.md":
			raftTmplOID = e.oid
			addOID(e.oid)
			continue
		case ".trackers/compaction.txt":
			compactOID = e.oid
			addOID(e.oid)
			continue
		case "z-nile/compaction.txt":
			legacyCompactOID = e.oid
			addOID(e.oid)
			continue
		}
		if root, rest, ok := projects.RootOf(e.path, reg.Roots()); ok && rest == "tributaries.toml" {
			tribOIDs[root] = e.oid
			addOID(e.oid)
			continue
		}
		if isDisplaySpec(e.path) {
			matchedAcc := false
			for _, ar := range accRoots {
				if strings.HasPrefix(e.path, ar+"/") {
					addOID(e.oid)
					matchedAcc = true
					break
				}
			}
			if matchedAcc {
				continue
			}
		}
		m := treeItemRe.FindStringSubmatch(e.path)
		if m == nil {
			continue
		}
		where := strings.TrimSuffix(m[3], "/")
		if where == "" {
			where = "backlog"
		}
		if shouldReadItemFile(where, m[4], m[5]) {
			addOID(e.oid)
		}
	}

	blobs, err := idx.batchCatFile(ctx, oidList)
	if err != nil {
		return nil, err
	}

	preCodeOff := false
	if settingsOID != "" {
		preCodeOff = parsePreCodeApprovalOff(blobs[settingsOID])
	}
	var tmplTexts []string
	if issueTmplOID != "" {
		tmplTexts = append(tmplTexts, blobs[issueTmplOID])
	}
	if raftTmplOID != "" {
		tmplTexts = append(tmplTexts, blobs[raftTmplOID])
	}
	templates := trackerfmt.TemplateComments(tmplTexts)
	idx.templatesSHA = fast.MainCommitSHA
	idx.templates = templates

	var compactionMap map[string]string
	mapText := ""
	if compactOID != "" {
		mapText = blobs[compactOID]
	} else if legacyCompactOID != "" {
		mapText = blobs[legacyCompactOID]
	}
	if mapText != "" {
		if m, ok := trackerfmt.ParseCompactionMap(mapText); ok {
			compactionMap = m
		}
	}

	tribs := make(map[string][]TributaryDef, len(reg.Projects))
	for _, p := range reg.Projects {
		if oid := tribOIDs[p.Root]; oid != "" {
			tribs[p.Root] = parseTributariesTOML(blobs[oid])
		} else {
			tribs[p.Root] = []TributaryDef{}
		}
	}

	promotedSpecs := extractPromotedSpecs(reg, entries, blobs)
	allDirs, byID := parseDirItems(reg, rootToProj, entries, blobs, templates, promotedSpecs, preCodeOff)
	idx.compactionMap = compactionMap
	withdrawn, withdrawnCut := idx.requestWithdrawnLocked(ctx, fast.MainCommitSHA, byID, compactionMap)

	base := &Snapshot{
		Key:                fast,
		BuiltAt:            float64(idx.cfg.Clock().UnixMilli()) / 1000.0,
		Projects:           append([]projects.Project(nil), reg.Projects...),
		Tributaries:        tribs,
		Items:              byID,
		AllDirs:            allDirs,
		Withdrawn:          withdrawn,
		WithdrawnCut:       withdrawnCut,
		ReadyHolders:       idx.loadReadyHoldersLocked(ctx, fast.MainCommitSHA),
		DoneAt:             idx.loadDoneAtLocked(ctx, fast.MainCommitSHA, byID),
		Templates:          templates,
		PreCodeApprovalOff: preCodeOff,
	}
	finalizeGraphAndAudit(base)
	return idx.applyOverlaysLocked(ctx, base, fast)
}

func (idx *Index) tryIncrementalRebuildLocked(ctx context.Context, prev *Snapshot, fast IndexKey, mainTreeSHA, trackerTreeSHA string) (*Snapshot, bool, error) {
	args := []string{"diff-tree", "-r", "--no-renames", "--name-status", prev.Key.MainCommitSHA, fast.MainCommitSHA, "--", projects.File, "z-nile/settings.toml"}
	for _, p := range prev.Projects {
		args = append(args, p.Root)
	}
	diffOut, err := idx.runGit(ctx, args...)
	if err != nil {
		return nil, false, nil
	}
	rootToProj := make(map[string]string, len(prev.Projects))
	roots := make([]string, 0, len(prev.Projects))
	for _, p := range prev.Projects {
		rootToProj[p.Root] = p.Name
		roots = append(roots, p.Root)
	}

	affectedDirs := make(map[string]bool)
	affectedTribs := make(map[string]bool)
	settingsChanged := false
	doneChanged := false
	for _, line := range strings.Split(diffOut, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		statusCode, path, ok := strings.Cut(line, "\t")
		if !ok || path == "" {
			continue
		}
		if path == projects.File || path == "z-nile/templates/issue/doc.md" || path == "z-nile/templates/raft/doc.md" || path == ".trackers/compaction.txt" || path == "z-nile/compaction.txt" || strings.HasPrefix(statusCode, "D") {
			return nil, false, nil // registry, templates, compaction map, or deletions changed -> full rebuild
		}
		if path == "z-nile/settings.toml" {
			settingsChanged = true
			continue
		}
		if root, rest, ok := projects.RootOf(path, roots); ok && rest == "tributaries.toml" {
			affectedTribs[root] = true
			continue
		}
		if m := treeItemRe.FindStringSubmatch(path); m != nil {
			dir := m[1] + "/" + m[2] + "/" + m[3] + m[4]
			affectedDirs[dir] = true
			if m[3] == "done/" || strings.HasPrefix(m[5], "spend") {
				doneChanged = true
			}
		}
	}

	if settingsChanged {
		return nil, false, nil // preCodeOff change affects waiting evaluations globally -> full rebuild
	}

	fast.MainTreeSHA = mainTreeSHA
	fast.TrackerTreeSHA = trackerTreeSHA
	fast.WorktreesSig = ComputeWorktreesSig(idx.cfg.RepoRoot, prev.Projects)

	// Query current blobs for affected dirs and tributaries.
	lsPaths := make([]string, 0, len(affectedDirs)+len(affectedTribs))
	for d := range affectedDirs {
		lsPaths = append(lsPaths, d)
	}
	for r := range affectedTribs {
		lsPaths = append(lsPaths, r+"/tributaries.toml")
	}
	sort.Strings(lsPaths)

	var entries []treeBlobEntry
	if len(lsPaths) > 0 {
		lsArgs := append([]string{"ls-tree", "-r", fast.MainCommitSHA, "--"}, lsPaths...)
		out, gerr := idx.runGit(ctx, lsArgs...)
		if gerr != nil {
			return nil, false, gerr
		}
		entries = parseLSTreeOutput(out)
	}

	wantOIDs := make(map[string]bool)
	oidList := make([]string, 0, len(entries))
	addOID := func(oid string) {
		if oid != "" && !wantOIDs[oid] {
			wantOIDs[oid] = true
			oidList = append(oidList, oid)
		}
	}
	tribOIDs := make(map[string]string)
	for _, e := range entries {
		if root, rest, ok := projects.RootOf(e.path, roots); ok && rest == "tributaries.toml" {
			tribOIDs[root] = e.oid
			addOID(e.oid)
			continue
		}
		if m := treeItemRe.FindStringSubmatch(e.path); m != nil {
			where := strings.TrimSuffix(m[3], "/")
			if where == "" {
				where = "backlog"
			}
			if shouldReadItemFile(where, m[4], m[5]) {
				addOID(e.oid)
			}
		}
	}

	blobs, err := idx.batchCatFile(ctx, oidList)
	if err != nil {
		return nil, false, err
	}

	tribs := make(map[string][]TributaryDef, len(prev.Tributaries))
	for k, v := range prev.Tributaries {
		tribs[k] = v
	}
	for r := range affectedTribs {
		if oid := tribOIDs[r]; oid != "" {
			tribs[r] = parseTributariesTOML(blobs[oid])
		} else {
			tribs[r] = []TributaryDef{}
		}
	}

	reg := projects.Registry{Projects: prev.Projects}
	newDirs, _ := parseDirItems(reg, rootToProj, entries, blobs, idx.templates, nil, prev.PreCodeApprovalOff)

	mergedDirs := make([]IndexedItem, 0, len(prev.AllDirs)+len(newDirs))
	for _, d := range prev.AllDirs {
		if !affectedDirs[d.Dir] {
			mergedDirs = append(mergedDirs, d)
		}
	}
	mergedDirs = append(mergedDirs, newDirs...)
	sort.Slice(mergedDirs, func(i, j int) bool { return mergedDirs[i].Dir < mergedDirs[j].Dir })

	byID := make(map[string]*IndexedItem, len(mergedDirs))
	for i := range mergedDirs {
		cp := mergedDirs[i]
		byID[cp.ID] = &cp
	}

	doneAt := prev.DoneAt
	if doneChanged || doneAt == nil {
		doneAt = idx.loadDoneAtLocked(ctx, fast.MainCommitSHA, byID)
	} else {
		idx.doneAtSHA = fast.MainCommitSHA
		idx.doneAt = doneAt
	}

	nextBase := &Snapshot{
		Key:                fast,
		BuiltAt:            float64(idx.cfg.Clock().UnixMilli()) / 1000.0,
		Projects:           prev.Projects,
		Tributaries:        tribs,
		Items:              byID,
		AllDirs:            mergedDirs,
		Withdrawn:          prev.Withdrawn,
		WithdrawnCut:       prev.WithdrawnCut,
		ReadyHolders:       idx.loadReadyHoldersLocked(ctx, fast.MainCommitSHA),
		DoneAt:             doneAt,
		Templates:          prev.Templates,
		PreCodeApprovalOff: prev.PreCodeApprovalOff,
	}
	finalizeGraphAndAudit(nextBase)
	applied, err := idx.applyOverlaysLocked(ctx, nextBase, fast)
	if err != nil {
		return nil, false, err
	}
	return applied, true, nil
}

func (idx *Index) refreshBusCacheLocked(ctx context.Context, fast IndexKey) error {
	if idx.cfg.Bus == nil {
		idx.busStatus = nil
		idx.busClaims = nil
		idx.busHbs = nil
		idx.busSpend = nil
		idx.busStatusSHA = ""
		idx.busClaimsSHA = ""
		idx.busHbsSHA = ""
		idx.busSpendSHA = ""
		return nil
	}
	if fast.StatusRefSHA != idx.busStatusSHA {
		if fast.StatusRefSHA == "" {
			idx.busStatus = map[string]statebus.StatusRecord{}
		} else {
			m, _, err := idx.cfg.Bus.ReadStatusAll(ctx)
			if err != nil {
				return err
			}
			idx.busStatus = m
		}
		idx.busStatusSHA = fast.StatusRefSHA
	}
	if fast.ClaimsRefSHA != idx.busClaimsSHA {
		if fast.ClaimsRefSHA == "" {
			idx.busClaims = map[string]statebus.HostClaims{}
		} else {
			m, _, err := idx.cfg.Bus.ReadClaimsAll(ctx)
			if err != nil {
				return err
			}
			idx.busClaims = m
		}
		idx.busClaimsSHA = fast.ClaimsRefSHA
	}
	if fast.HeartbeatsRefSHA != idx.busHbsSHA {
		if fast.HeartbeatsRefSHA == "" {
			idx.busHbs = map[string]statebus.HostHeartbeats{}
		} else {
			m, _, err := idx.cfg.Bus.ReadHeartbeatsAll(ctx)
			if err != nil {
				return err
			}
			idx.busHbs = m
		}
		idx.busHbsSHA = fast.HeartbeatsRefSHA
	}
	if fast.SpendRefSHA != idx.busSpendSHA {
		if fast.SpendRefSHA == "" {
			idx.busSpend = map[string]map[string]string{}
		} else {
			m, _, err := idx.cfg.Bus.ReadSpendAll(ctx)
			if err != nil {
				return err
			}
			idx.busSpend = m
		}
		idx.busSpendSHA = fast.SpendRefSHA
	}
	return nil
}

func activeRaftIDsOf(items map[string]*IndexedItem) (map[string]bool, string) {
	var ids []string
	for id, it := range items {
		if it != nil && it.Kind == "raft" && it.Where == "active" {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil, ""
	}
	sort.Strings(ids)
	set := make(map[string]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	return set, strings.Join(ids, ",")
}

func (idx *Index) refreshLayerStateLocked(ctx context.Context, gdir string, base *Snapshot, fast IndexKey) error {
	refsChanged := false
	if fast.RefsSig != idx.layerRefsSig || idx.layerBranches == nil || idx.layerBranchRefs == nil {
		byBranch, byID, byRaftIssue := collectLayerBranchRefsFast(gdir)
		idx.layerBranchRefs = byBranch
		idx.layerBranchByRaftIssue = byRaftIssue
		idx.layerBranches = make(map[string]string, len(byID))
		for id, ref := range byID {
			idx.layerBranches[id] = ref.Branch
		}
		refsChanged = true
	}
	var items map[string]*IndexedItem
	if base != nil {
		items = base.Items
	}
	activeRafts, activeSig := activeRaftIDsOf(items)
	if !refsChanged && idx.layerBuilt != nil && activeSig == idx.layerActiveSig {
		return nil
	}
	layerBuilt := make(map[string]bool)
	hadErr := false
	if len(activeRafts) > 0 {
		type layerEntry struct {
			id   string
			sha  string
			raft string
			pos  int
		}
		byRaft := make(map[string][]layerEntry)
		for _, ref := range idx.layerBranchRefs {
			if ref.Branch == "" {
				continue
			}
			parts := strings.Split(ref.Branch, "/")
			if len(parts) != 3 {
				continue
			}
			if !activeRafts[parts[0]] {
				continue
			}
			pos, perr := strconv.Atoi(parts[1])
			if perr != nil {
				continue
			}
			byRaft[parts[0]] = append(byRaft[parts[0]], layerEntry{
				id:   parts[2],
				sha:  ref.SHA,
				raft: parts[0],
				pos:  pos,
			})
		}
		originMainSHA, _ := ReadRefFast(gdir, "refs/remotes/origin/main")
		for _, entries := range byRaft {
			slices.SortFunc(entries, func(a, b layerEntry) int {
				if a.pos != b.pos {
					return cmp.Compare(a.pos, b.pos)
				}
				return cmp.Compare(a.id, b.id)
			})
			prevSHA := originMainSHA
			for _, ent := range entries {
				if prevSHA == "" || ent.sha == "" {
					prevSHA = ent.sha
					continue
				}
				key := layerBuiltKey{prevSHA: prevSHA, brSHA: ent.sha}
				if cached, ok := idx.layerBuiltCache[key]; ok {
					layerBuilt[ent.id] = cached
					prevSHA = ent.sha
					continue
				}
				out, err := idx.runGit(ctx, "log", "--format=%s", prevSHA+".."+ent.sha)
				if err != nil {
					if ctx.Err() != nil {
						return ctx.Err()
					}
					hadErr = true
					prevSHA = ent.sha
					continue
				}
				var subjects []string
				for _, line := range strings.Split(out, "\n") {
					if line = strings.TrimSpace(line); line != "" {
						subjects = append(subjects, line)
					}
				}
				onlyStart := len(subjects) > 0 && !slices.ContainsFunc(subjects, func(s string) bool {
					return !strings.HasPrefix(s, "tracker: start") && !strings.HasPrefix(s, "tracker: approve")
				})
				built := trackerfmt.IsBuiltLayer(onlyStart, len(subjects))
				if idx.layerBuiltCache == nil || len(idx.layerBuiltCache) >= maxLayerBuiltCache {
					idx.layerBuiltCache = make(map[layerBuiltKey]bool)
				}
				idx.layerBuiltCache[key] = built
				layerBuilt[ent.id] = built
				prevSHA = ent.sha
			}
		}
	}
	idx.layerBuilt = layerBuilt
	idx.layerRefsSig = fast.RefsSig
	if hadErr {
		idx.layerActiveSig = ""
	} else {
		idx.layerActiveSig = activeSig
	}
	return nil
}

func (idx *Index) applyOverlaysLocked(ctx context.Context, base *Snapshot, fast IndexKey) (*Snapshot, error) {
	if err := idx.refreshBusCacheLocked(ctx, fast); err != nil {
		return nil, err
	}
	nowSec := float64(idx.cfg.Clock().UnixMilli()) / 1000.0
	lostAfterSec := idx.cfg.LostAfter.Seconds()
	evictAfterSec := (idx.cfg.LostAfter + idx.cfg.LostRemoveAfter).Seconds()

	// Refresh layer branch mapping from local/origin refs when RefsSig changes (0 subprocesses).
	// Compute layerBuilt in ascending layer position per active raft (prior layer tip for pos > 1, origin/main for pos 1)
	// before scanWorktreeWaiting so worktree waiting sees accurate Built state.
	gdir := idx.gitCommonDir()
	if err := idx.refreshLayerStateLocked(ctx, gdir, base, fast); err != nil {
		return nil, err
	}

	// Refresh worktree waiting designs whenever WorktreesSig, MainCommitSHA, or RefsSig changed.
	if fast.WorktreesSig != idx.wtSig || fast.MainCommitSHA != idx.wtMainSHA || fast.RefsSig != idx.wtRefsSig {
		idx.wtWaiting = idx.scanWorktreeWaiting(base)
		idx.wtSig = fast.WorktreesSig
		idx.wtMainSHA = fast.MainCommitSHA
		idx.wtRefsSig = fast.RefsSig
	}

	// Build merged Workers and Claims from local live.Core + aged/evicted remote bus entries.
	workersByID := make(map[string]IndexedWorker)
	claims := make([]IndexedClaim, 0)
	claimSeen := make(map[string]bool)
	claimKey := func(u, a, w string) string { return u + "\x00" + a + "\x00" + w }

	if idx.cfg.LiveCore != nil {
		lsnap := idx.cfg.LiveCore.Snapshot()
		for _, w := range lsnap.Workers {
			can := append([]string(nil), w.Can...)
			if can == nil {
				can = []string{}
			}
			workersByID[w.ID] = IndexedWorker{
				ID:        w.ID,
				CLI:       w.CLI,
				Model:     w.Model,
				Account:   w.Account,
				Mode:      w.Mode,
				State:     w.State,
				Host:      w.Host,
				Started:   w.Started,
				Heard:     w.Heard,
				LostSince: w.LostSince,
				Can:       can,
			}
		}
		for _, c := range lsnap.Claims {
			k := claimKey(c.Unit, c.Activity, c.Worker)
			if claimSeen[k] {
				continue
			}
			claimSeen[k] = true
			claims = append(claims, IndexedClaim{
				Unit:      c.Unit,
				Activity:  c.Activity,
				Action:    c.Action,
				Step:      c.Step,
				Worker:    c.Worker,
				Source:    "live",
				Since:     c.Since,
				Raft:      c.Raft,
				Project:   c.Project,
				Tributary: c.Tributary,
				Risk:      c.Risk,
				Model:     c.Model,
			})
		}
	}

	// Track last heard timestamp per remote worker for claim eviction.
	remoteWorkerHeard := make(map[string]float64)
	remoteWorkerEvicted := make(map[string]bool)
	for host, hb := range idx.busHbs {
		for _, w := range hb.Workers {
			heard := w.Heard
			if heard <= 0 {
				heard = hb.UpdatedAt
			}
			remoteWorkerHeard[w.ID] = heard
			age := nowSec - heard
			if age > evictAfterSec {
				remoteWorkerEvicted[w.ID] = true
				continue
			}
			if _, exists := workersByID[w.ID]; exists {
				continue
			}
			st := w.State
			var lostSince float64
			if age > lostAfterSec {
				st = "lost"
				lostSince = heard + lostAfterSec
			}
			can := append([]string(nil), w.Can...)
			if can == nil {
				can = []string{}
			}
			workersByID[w.ID] = IndexedWorker{
				ID:        w.ID,
				CLI:       w.CLI,
				Model:     w.Model,
				Account:   w.Account,
				Mode:      w.Mode,
				State:     st,
				Host:      host,
				Started:   w.Started,
				Heard:     heard,
				LostSince: lostSince,
				Can:       can,
			}
		}
	}

	for host, hc := range idx.busClaims {
		for _, c := range hc.Claims {
			if remoteWorkerEvicted[c.Worker] {
				continue
			}
			refTime := hc.UpdatedAt
			if h, ok := remoteWorkerHeard[c.Worker]; ok && h > 0 {
				refTime = h
			} else if refTime <= 0 {
				refTime = c.Since
			}
			if refTime > 0 && nowSec-refTime > evictAfterSec {
				continue
			}
			k := claimKey(c.Unit, c.Activity, c.Worker)
			if claimSeen[k] {
				continue
			}
			claimSeen[k] = true
			claims = append(claims, IndexedClaim{
				Unit:      c.Unit,
				Activity:  c.Activity,
				Action:    c.Action,
				Step:      c.Step,
				Worker:    c.Worker,
				Host:      host,
				Source:    "bus-claims",
				Since:     c.Since,
				Raft:      c.Raft,
				Project:   c.Project,
				Tributary: c.Tributary,
				Risk:      c.Risk,
				Model:     c.Model,
			})
		}
	}

	sort.Slice(claims, func(i, j int) bool {
		if claims[i].Unit != claims[j].Unit {
			return claims[i].Unit < claims[j].Unit
		}
		if claims[i].Activity != claims[j].Activity {
			return claims[i].Activity < claims[j].Activity
		}
		return claims[i].Worker < claims[j].Worker
	})

	claimByWorker := make(map[string]*IndexedClaim, len(claims))
	claimByUnit := make(map[string]*IndexedClaim, len(claims))
	for i := range claims {
		cp := claims[i]
		if _, exists := claimByWorker[cp.Worker]; !exists {
			claimByWorker[cp.Worker] = &cp
		}
		if _, exists := claimByUnit[cp.Unit]; !exists {
			claimByUnit[cp.Unit] = &cp
		}
	}

	workerIDs := make([]string, 0, len(workersByID))
	for id := range workersByID {
		workerIDs = append(workerIDs, id)
	}
	sort.Strings(workerIDs)
	workers := make([]IndexedWorker, 0, len(workerIDs))
	for _, id := range workerIDs {
		w := workersByID[id]
		w.Holds = claimByWorker[id]
		workers = append(workers, w)
	}

	// Layer branch mapping was already refreshed above before scanWorktreeWaiting.

	// Copy Items map and apply refs/zn/state/{status,spend} overlays, claim pointers, Since, Cost, and Links cleanly.
	items := make(map[string]*IndexedItem, len(base.Items))
	for id, orig := range base.Items {
		var recPtr *statebus.StatusRecord
		if r, ok := idx.busStatus[id]; ok {
			rr := r
			recPtr = &rr
		}
		eff, stamp, applied := statebus.EffectiveStatusOverlay(recPtr, orig.DocBlobSHA, orig.Where, orig.MainStatus, orig.Closed)
		if !applied {
			stamp = orig.MainStatusRaw
		}
		cl := claimByUnit[id]
		since := orig.Since
		if since == nil && orig.Where != "done" {
			if applied && eff == "preparing" && recPtr != nil && recPtr.UpdatedAt > 0 {
				ts := recPtr.UpdatedAt
				since = &ts
			} else if cl != nil && cl.Since > 0 {
				ts := cl.Since
				since = &ts
			}
		}
		var cost *CostFact
		var busSpend []trackerfmt.SpendRow
		if orig.Kind == "issue" && orig.Where != "done" && orig.Where != "retired" && !orig.Closed {
			busTSVs := idx.busSpend[id]
			if len(orig.CommittedSpend) > 0 || len(busTSVs) > 0 {
				lifeCut := ""
				if len(orig.Created) >= 10 {
					lifeCut = orig.Created[:10]
				}
				if len(busTSVs) > 0 {
					busSpend = trackerfmt.UnionSpendRows(orig.CommittedSpend, busTSVs, lifeCut)
				}
				tot := trackerfmt.UnionAndSumSpend(orig.CommittedSpend, busTSVs, lifeCut)
				if tot.Tokens > 0 || tot.Minutes > 0 {
					cost = &CostFact{Tokens: float64(tot.Tokens), Minutes: tot.Minutes}
				}
			}
		}
		links := orig.Links
		br := ""
		if orig.Raft != "" {
			br = idx.layerBranchByRaftIssue[[2]string{orig.Raft, id}]
		}
		if br == "" {
			br = idx.layerBranches[id]
		}
		if br != "" {
			links.Branch = br
		}
		nextWorkedBy := orig.WorkedBy
		if orig.Kind == "issue" && ((cl != nil && cl.Worker != "") || len(idx.busSpend[id]) > 0) {
			lifeCut := ""
			if len(orig.Created) >= 10 {
				lifeCut = orig.Created[:10]
			}
			claimWorker := ""
			if cl != nil {
				claimWorker = cl.Worker
			}
			nextWorkedBy = workedByOf(orig.ProvenanceText, orig.CommittedSpend, idx.busSpend[id], lifeCut, claimWorker)
		}
		builtFlag := orig.Built || idx.layerBuilt[id]
		if orig.EffectiveStatus == eff && orig.StatusStamp == stamp && orig.Claim == cl && orig.Since == since && orig.Cost == nil && cost == nil && len(orig.BusSpend) == 0 && len(busSpend) == 0 && orig.Links == links && orig.Built == builtFlag && slices.Equal(orig.WorkedBy, nextWorkedBy) {
			items[id] = orig
			continue
		}
		cp := *orig
		cp.EffectiveStatus = eff
		cp.StatusStamp = stamp
		cp.Built = builtFlag
		cp.WorkedBy = nextWorkedBy
		if cp.Built != orig.Built && cp.Kind == "issue" {
			lands := false
			if cp.Raft != "" {
				if rh, ok := base.ReadyHolders[cp.Raft]; ok {
					lands = rh.Lands
				}
			}
			_, cp.ApprovalWhy = waitingReason(&cp, base.PreCodeApprovalOff, lands)
		}
		cp.Claim = cl
		cp.Since = since
		cp.Cost = cost
		cp.BusSpend = busSpend
		cp.Links = links
		items[id] = &cp
	}

	key := fast
	key.MainTreeSHA = base.Key.MainTreeSHA
	key.TrackerTreeSHA = base.Key.TrackerTreeSHA

	out := &Snapshot{
		Key:                key,
		BuiltAt:            nowSec,
		Projects:           base.Projects,
		Tributaries:        base.Tributaries,
		Items:              items,
		ItemIDs:            base.ItemIDs,
		AllDirs:            base.AllDirs,
		Withdrawn:          base.Withdrawn,
		WithdrawnCut:       base.WithdrawnCut,
		WorktreeApprovals:  append([]WorktreeWaiting(nil), idx.wtWaiting...),
		Deps:               base.Deps,
		ReverseDeps:        base.ReverseDeps,
		Members:            base.Members,
		Claims:             claims,
		Workers:            workers,
		Problems:           base.Problems,
		SharedNumbers:      base.SharedNumbers,
		ReadyHolders:       base.ReadyHolders,
		DoneAt:             base.DoneAt,
		Templates:          base.Templates,
		PreCodeApprovalOff: base.PreCodeApprovalOff,
	}
	out.Key.WorktreesSig = computeWorktreesSigTargeted(idx.cfg.RepoRoot, out.Projects, out)
	idx.wtSig = out.Key.WorktreesSig
	return out, nil
}

func (idx *Index) scanWorktreeWaiting(base *Snapshot) []WorktreeWaiting {
	if idx.cfg.RepoRoot == "" {
		return nil
	}
	wtBase := filepath.Join(idx.cfg.RepoRoot, ".worktree")
	wtEntries, err := os.ReadDir(wtBase)
	if err != nil || len(wtEntries) == 0 {
		return nil
	}
	var out []WorktreeWaiting
	seenID := make(map[string]bool)

	wtNames := make([]string, 0, len(wtEntries))
	for _, e := range wtEntries {
		if e.IsDir() && (strings.HasPrefix(e.Name(), "prep-") || isRaftID(e.Name())) {
			wtNames = append(wtNames, e.Name())
		}
	}
	sort.Strings(wtNames)

	for _, wtName := range wtNames {
		wtPath := filepath.Join(wtBase, wtName)
		for _, proj := range base.Projects {
			for _, sub := range []string{"issues", "issues/active"} {
				where := "backlog"
				if sub == "issues/active" {
					where = "active"
				}
				dir := filepath.Join(wtPath, filepath.FromSlash(proj.Root), filepath.FromSlash(sub))
				entries, rerr := os.ReadDir(dir)
				if rerr != nil {
					continue
				}
				for _, e := range entries {
					id := e.Name()
					if !isIssueID(id) || !e.IsDir() || seenID[id] {
						continue
					}
					itemDir := filepath.Join(dir, id)
					docBytes, derr := os.ReadFile(filepath.Join(itemDir, id+".md"))
					if derr != nil {
						continue
					}
					docText := string(docBytes)
					checkBytes, _ := os.ReadFile(filepath.Join(itemDir, "check.sh"))
					guessBytes, _ := os.ReadFile(filepath.Join(itemDir, "guesses.md"))
					appBytes, appErr := os.ReadFile(filepath.Join(itemDir, "approval.md"))
					provBytes, provErr := os.ReadFile(filepath.Join(itemDir, "provenance.md"))
					expBytes, expErr := os.ReadFile(filepath.Join(itemDir, explainer.File))
					rwBytes, rwErr := os.ReadFile(filepath.Join(itemDir, "rework.md"))
					wtBuilt := idx.layerBuilt[id]
					var wtFinals []string
					if mainIt := base.Items[id]; mainIt != nil && mainIt.Raft != "" && where == "active" {
						raftDir := filepath.Join(wtPath, filepath.FromSlash(proj.Root), "rafts", "active", mainIt.Raft)
						if rEnts, rerr := os.ReadDir(raftDir); rerr == nil {
							for _, re := range rEnts {
								if !re.IsDir() && strings.HasPrefix(re.Name(), "final-review-") && strings.HasSuffix(re.Name(), ".md") {
									if fb, ferr := os.ReadFile(filepath.Join(raftDir, re.Name())); ferr == nil {
										wtFinals = append(wtFinals, string(fb))
									}
								}
							}
						}
					}

					wtSpecs := map[string]string{}
					if accEntries, aerr := os.ReadDir(filepath.Join(itemDir, "acceptance")); aerr == nil {
						for _, ae := range accEntries {
							if !ae.IsDir() && strings.HasSuffix(ae.Name(), ".spec.luau") {
								if sb, serr := os.ReadFile(filepath.Join(itemDir, "acceptance", ae.Name())); serr == nil {
									wtSpecs[ae.Name()] = string(sb)
								}
							}
						}
					}
					wtReviews := map[string]string{}
					if dirEntries, lerr := os.ReadDir(itemDir); lerr == nil {
						for _, de := range dirEntries {
							if !de.IsDir() && (reviewFileRe.MatchString(de.Name()) || refuteFileRe.MatchString(de.Name())) {
								if rb, rerr := os.ReadFile(filepath.Join(itemDir, de.Name())); rerr == nil {
									wtReviews[de.Name()] = string(rb)
								}
							}
						}
					}

					// Skip if every relevant file is identical to the origin/main copy.
					if mainIt := base.Items[id]; mainIt != nil {
						sameSpecs := len(wtSpecs) == len(mainIt.AcceptanceSpecs)
						if sameSpecs {
							for k, v := range wtSpecs {
								if mainIt.AcceptanceSpecs[k] != v {
									sameSpecs = false
									break
								}
							}
						}
						sameReviews := len(wtReviews) == len(mainIt.ReviewFiles)
						if sameReviews {
							for k, v := range wtReviews {
								if mainIt.ReviewFiles[k] != v {
									sameReviews = false
									break
								}
							}
						}
						if mainIt.DocText == docText &&
							mainIt.CheckShText == string(checkBytes) &&
							mainIt.GuessesText == string(guessBytes) &&
							mainIt.ApprovalText == string(appBytes) &&
							mainIt.ProvenanceText == string(provBytes) &&
							mainIt.ReworkText == string(rwBytes) &&
							wtBuilt == mainIt.Built &&
							len(wtFinals) == 0 &&
							sameSpecs && sameReviews {
							continue
						}
					}

					files := map[string]string{
						id + ".md": docText,
					}
					blobSHAs := map[string]string{
						id + ".md": "wt",
					}
					if len(checkBytes) > 0 {
						files["check.sh"] = string(checkBytes)
						blobSHAs["check.sh"] = "wt"
					}
					if len(guessBytes) > 0 {
						files["guesses.md"] = string(guessBytes)
					}
					if appErr == nil {
						files["approval.md"] = string(appBytes)
					}
					if provErr == nil {
						files["provenance.md"] = string(provBytes)
					}
					if expErr == nil {
						files[explainer.File] = string(expBytes)
					}
					if rwErr == nil {
						files["rework.md"] = string(rwBytes)
					}
					for k, v := range wtSpecs {
						files["acceptance/"+k] = v
					}
					for k, v := range wtReviews {
						files[k] = v
					}

					built := buildIndexedItem(proj.Root, proj.Name, "issue", where, id, proj.Root+"/"+sub+"/"+id, files, blobSHAs, "", idx.templates, nil, base.PreCodeApprovalOff)
					built.Built = wtBuilt
					if mainIt := base.Items[id]; mainIt != nil {
						om, omErr := trackerfmt.ResolveApprovalMode(mainIt.ApprovalMode, mainIt.Risk, mainIt.Type, base.PreCodeApprovalOff)
						lm, lmErr := trackerfmt.ResolveApprovalMode(built.ApprovalMode, built.Risk, built.Type, base.PreCodeApprovalOff)
						if omErr != nil {
							built.UnitMode = mainIt.ApprovalMode
						} else if lmErr != nil {
							built.UnitMode = built.ApprovalMode
						} else {
							built.UnitMode = trackerfmt.EffectiveApprovalFloor(om, lm)
							if mainIt.UnitMode != "" {
								built.UnitMode = trackerfmt.EffectiveApprovalFloor(mainIt.UnitMode, built.UnitMode)
							}
						}
					}
					if len(wtFinals) > 0 && built.UnitMode != "" && trackerfmt.ApprovalRank(built.UnitMode) >= 0 {
						modes := map[string]string{id: built.UnitMode}
						if mainIt := base.Items[id]; mainIt != nil && mainIt.Raft != "" {
							if rItem := base.Items[mainIt.Raft]; rItem != nil && len(rItem.Issues) > 0 {
								modes = make(map[string]string, len(rItem.Issues))
								for _, mid := range rItem.Issues {
									mMode := built.UnitMode
									if mi := base.Items[mid]; mi != nil && mi.UnitMode != "" {
										mMode = mi.UnitMode
									}
									modes[mid] = mMode
								}
							}
						}
						if raises, prob := trackerfmt.ApprovalRaisedBy(wtFinals, modes); prob == "" {
							for mid, raised := range raises {
								modes[mid] = trackerfmt.EffectiveApprovalFloor(modes[mid], raised)
							}
							modeList := make([]string, 0, len(modes))
							for _, m := range modes {
								modeList = append(modeList, m)
							}
							built.UnitMode = trackerfmt.EffectiveApprovalFloor(built.UnitMode, trackerfmt.StrictestApproval(modeList))
						}
					}
					if built.Cost == nil {
						committed := built.CommittedSpend
						if len(committed) == 0 {
							if mainIt := base.Items[id]; mainIt != nil {
								committed = mainIt.CommittedSpend
							}
						}
						busTSVs := idx.busSpend[id]
						if len(committed) > 0 || len(busTSVs) > 0 {
							lifeCut := ""
							if len(built.Created) >= 10 {
								lifeCut = built.Created[:10]
							}
							tot := trackerfmt.UnionAndSumSpend(committed, busTSVs, lifeCut)
							if tot.Tokens > 0 || tot.Minutes > 0 {
								built.Cost = &CostFact{Tokens: float64(tot.Tokens), Minutes: tot.Minutes}
							}
						}
					}
					lands := false
					if built.Raft != "" {
						if rh, ok := base.ReadyHolders[built.Raft]; ok {
							lands = rh.Lands
						}
					}
					waits, why := waitingReason(&built, base.PreCodeApprovalOff, lands)
					if !waits {
						continue
					}
					seenID[id] = true
					own := tributaryNameOf(built.Tributary, false)
					raftID := built.Raft
					raftTitle := built.Title
					single := true
					if raftID != "" {
						single = false
						if rItem := base.Items[raftID]; rItem != nil {
							raftTitle = rItem.Title
							single = rItem.Single
						}
					} else {
						raftID = built.ID
					}
					var wtStaged *stageproof.StagedStatus
					if built.Where == "active" && built.Raft != "" {
						raftDir := store.DirFor(store.KindRaft, store.StateActive, built.Raft, proj.Root)
						st := idx.evalWorktreeStaged(wtPath, raftDir, proj.Root, built.Raft, base.Key.MainCommitSHA)
						wtStaged = &st
					}
					out = append(out, WorktreeWaiting{
						ID:            built.ID,
						Title:         built.Title,
						Project:       proj.Name,
						Root:          proj.Root,
						Raft:          raftID,
						RaftTitle:     raftTitle,
						Single:        single,
						Tributary:     own,
						Themes:        []string{own},
						Hash:          built.ApprovalHash,
						Why:           why,
						Place:         "worktree " + wtName,
						Branch:        wtName,
						Problem:       built.Problem,
						Solution:      built.Solution,
						Design:        built.DesignParts,
						Extra:         built.ExtraParts,
						Comments:      built.Comments,
						Fenced:        built.Fenced,
						Guesses:       built.Guesses,
						Reviews:       built.Reviews,
						Cost:          built.Cost,
						Links:         LinksFact{Branch: wtName},
						Explainer:     built.Explainer,
						ExplainerHTML: built.ExplainerHTML,
						Staged:        wtStaged,
					})
				}
			}
		}
	}
	return out
}

func envValue(env []string, key string) string {
	prefix := key + "="
	val := ""
	for _, kv := range env {
		if strings.HasPrefix(kv, prefix) {
			val = kv[len(prefix):]
		}
	}
	return val
}

func latestFinalReview(dir string) (name string, text string, ok bool) {
	name, text, _, ok = latestFinalReviewNum(dir)
	return name, text, ok
}

func latestFinalReviewNum(dir string) (name string, text string, num int, ok bool) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return "", "", 0, false
	}
	bestNum := -1
	for _, ent := range ents {
		if ent.IsDir() {
			continue
		}
		n := ent.Name()
		if !strings.HasPrefix(n, "final-review-") || !strings.HasSuffix(n, ".md") {
			continue
		}
		numStr := strings.TrimSuffix(strings.TrimPrefix(n, "final-review-"), ".md")
		parsed, pErr := strconv.Atoi(numStr)
		if pErr != nil {
			continue
		}
		if parsed > bestNum {
			bestNum = parsed
			name = n
		}
	}
	if name == "" {
		return "", "", 0, false
	}
	raw, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return "", "", 0, false
	}
	return name, string(raw), bestNum, true
}

func reviewApproved(raftAbsDir string) bool {
	name, text, ok := latestFinalReview(raftAbsDir)
	if !ok {
		return false
	}
	v := trackerfmt.VerdictOf(text)
	if v == "" {
		return false
	}
	if trackerfmt.VerdictPasses(v) {
		return true
	}
	// A non-passing verdict is only resolved when a matching refute file exists.
	refuteName := strings.Replace(name, "final-review-", "final-refute-", 1)
	raw, err := os.ReadFile(filepath.Join(raftAbsDir, refuteName))
	return err == nil && strings.TrimSpace(string(raw)) != ""
}

func memberHasOpenRework(wtPath string, memberDirs []string) bool {
	for _, md := range memberDirs {
		absDir := filepath.Join(wtPath, filepath.FromSlash(md))
		rwRaw, err := os.ReadFile(filepath.Join(absDir, "rework.md"))
		if err != nil {
			continue
		}
		rwText := string(rwRaw)
		if strings.TrimSpace(rwText) == "" {
			continue
		}
		entries, pErr := trackerfmt.ParseRework(rwText)
		if pErr != nil {
			return true
		}
		lastWhen := ""
		if appRaw, aErr := os.ReadFile(filepath.Join(absDir, "approval.md")); aErr == nil {
			lastWhen = trackerfmt.LastApprovalWhen(string(appRaw))
		}
		st := trackerfmt.EvalReworkState(entries, true, "", false, "", false, "", "", lastWhen)
		if st.Open {
			return true
		}
	}
	return false
}

func raftLandingLayerState(ctx context.Context, wtPath string, env []string, raftDir, projRoot, raftID, mainSHA string) (onTop bool, frontBlocked bool) {
	curBr, _, bErr := gitx.RunEnv(ctx, wtPath, env, nil, "branch", "--show-current")
	if bErr != nil {
		return false, false
	}
	curBr = strings.TrimSpace(curBr)
	if curBr == "" {
		return false, false
	}
	refsOut, _, rErr := gitx.RunEnv(ctx, wtPath, env, nil, "for-each-ref", "--format=%(refname:short)", "refs/heads/"+raftID+"/", "refs/remotes/origin/"+raftID+"/")
	if rErr != nil {
		return true, false
	}
	maxPos := -1
	maxBranch := ""
	branchByIssue := make(map[string]string)
	posByIssue := make(map[string]int)
	prefix := raftID + "/"
	for _, line := range strings.Split(refsOut, "\n") {
		ref := strings.TrimPrefix(strings.TrimSpace(line), "origin/")
		if !strings.HasPrefix(ref, prefix) {
			continue
		}
		parts := strings.Split(strings.TrimPrefix(ref, prefix), "/")
		if len(parts) < 2 {
			continue
		}
		pos, pErr := strconv.Atoi(parts[0])
		if pErr != nil {
			continue
		}
		issueID := parts[1]
		if prevPos, exists := posByIssue[issueID]; !exists || pos > prevPos {
			posByIssue[issueID] = pos
			branchByIssue[issueID] = ref
		}
		if pos > maxPos {
			maxPos = pos
			maxBranch = ref
		}
	}
	if maxPos < 0 {
		return true, false
	}

	var reader *gitx.Reader
	if mainSHA != "" {
		reader = gitx.ReaderFor(ctx, gitx.ReaderOptions{Dir: wtPath, Env: env})
	}
	raftDocRel := raftDir + "/" + raftID + ".md"
	raftDoc := ""
	haveRaftDoc := false
	useMain := false
	if reader != nil {
		if obj, ok, err := reader.Read(mainSHA + ":" + raftDocRel); err == nil && ok {
			raftDoc = string(obj.Data)
			haveRaftDoc = true
			useMain = true
		}
	}
	if !haveRaftDoc {
		if raw, err := os.ReadFile(filepath.Join(wtPath, filepath.FromSlash(raftDocRel))); err == nil {
			raftDoc = string(raw)
			haveRaftDoc = true
		}
	}
	if !haveRaftDoc {
		return curBr == maxBranch, false
	}
	raftFM := trackerfmt.LenientFront(raftDoc)
	originIssues := make(map[string]bool)
	idSet := make(map[string]bool)
	for id := range branchByIssue {
		idSet[id] = true
	}
	for _, id := range frontmatter.IDList(raftFM["issues"]) {
		idSet[id] = true
		originIssues[id] = true
	}
	facts := make([]added.Fact, 0, len(idSet))
	landed := make(map[string]bool, len(idSet))
	baseSet := make(map[string]bool, len(idSet))
	specs := make([]trackerfmt.OrderMember, 0, len(idSet))
	for id := range idSet {
		doc := ""
		docDir := ""
		isLanded := false
		fromMain := false
		if useMain {
			for _, st := range []store.State{store.StateDone, store.StateActive, store.StateBacklog} {
				candDir := store.DirFor(store.KindIssue, st, id, projRoot)
				candDoc := candDir + "/" + id + ".md"
				if obj, ok, err := reader.Read(mainSHA + ":" + candDoc); err == nil && ok {
					doc = string(obj.Data)
					docDir = candDir
					isLanded = st == store.StateDone
					fromMain = true
					break
				}
			}
		}
		if docDir == "" {
			for _, st := range []store.State{store.StateDone, store.StateActive, store.StateBacklog} {
				candDir := store.DirFor(store.KindIssue, st, id, projRoot)
				candDoc := filepath.Join(wtPath, filepath.FromSlash(candDir), id+".md")
				if raw, err := os.ReadFile(candDoc); err == nil {
					doc = string(raw)
					docDir = candDir
					isLanded = st == store.StateDone
					break
				}
			}
		}
		fm := trackerfmt.LenientFront(doc)
		// Mirror query.OrderedRaftMembers: waiting added issues are always published to main;
		// skip stale local-only waiting issues absent from main and its issues: list while
		// keeping branch-only non-waits: must-fix emergent issues.
		if useMain && !fromMain && !originIssues[id] && fm["waits"] != "" {
			continue
		}
		if isLanded {
			landed[id] = true
		}
		waits := fm["waits"]
		approved := false
		if waits != "" && docDir != "" {
			if useMain {
				if _, _, _, ok, err := reader.Info(mainSHA + ":" + docDir + "/approval.md"); err == nil && ok {
					approved = true
				}
			} else if _, serr := os.Stat(filepath.Join(wtPath, filepath.FromSlash(docDir), "approval.md")); serr == nil {
				approved = true
			}
		}
		facts = append(facts, added.Fact{
			ID:       id,
			Landed:   isLanded,
			Waits:    waits,
			Before:   fm["before"],
			Approved: approved,
		})
		if waits == "" {
			baseSet[id] = true
			specs = append(specs, trackerfmt.OrderMember{
				ID:        id,
				DependsOn: frontmatter.IDList(fm["depends_on"]),
			})
		}
	}
	orderSec := trackerfmt.OrderSection(raftDoc)
	var baseIDs []string
	if orderedBase, oerr := trackerfmt.OrderMembers(raftID, orderSec, specs); oerr == nil && len(orderedBase) > 0 {
		baseIDs = orderedBase
	} else {
		baseIDs = make([]string, 0, len(baseSet))
		seenBase := make(map[string]bool, len(baseSet))
		for _, id := range frontmatter.IDList(orderSec) {
			if baseSet[id] && !seenBase[id] {
				seenBase[id] = true
				baseIDs = append(baseIDs, id)
			}
		}
		var rest []string
		for id := range baseSet {
			if !seenBase[id] {
				rest = append(rest, id)
			}
		}
		sort.Strings(rest)
		baseIDs = append(baseIDs, rest...)
	}
	orderedIDs := added.Place(baseIDs, facts)
	waitID, waitBelow := added.Blocker(orderedIDs, facts)
	if waitID != "" && waitBelow == "" {
		return false, true
	}
	if bindIDs, bErr := completion.BindMembers(orderedIDs, landed, waitBelow); bErr == nil {
		for i := len(bindIDs) - 1; i >= 0; i-- {
			if br, ok := branchByIssue[bindIDs[i]]; ok {
				return curBr == br, false
			}
		}
	}
	for i := len(orderedIDs) - 1; i >= 0; i-- {
		if br, ok := branchByIssue[orderedIDs[i]]; ok {
			return curBr == br, false
		}
	}
	return curBr == maxBranch, false
}

func hasLandingTrace(raftAbsDir string) (bool, string) {
	if raw, err := os.ReadFile(filepath.Join(raftAbsDir, "trace.md")); err == nil && strings.TrimSpace(string(raw)) != "" {
		return true, ""
	}
	if _, _, num, ok := latestFinalReviewNum(raftAbsDir); ok && num > 0 {
		name := fmt.Sprintf("trace-%03d.md", num)
		if raw, err := os.ReadFile(filepath.Join(raftAbsDir, name)); err == nil && strings.TrimSpace(string(raw)) != "" {
			return true, ""
		}
		return false, name + " is missing or empty"
	}
	return false, "trace.md is missing or empty"
}

func (idx *Index) evalWorktreeStaged(wtPath, raftDir, projRoot, raftID, mainSHA string) stageproof.StagedStatus {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	requiredGate := stageproof.GateAffected
	if envValue(idx.cfg.Env, "PICKMAN_FENCE_SPECS") == "1" && envValue(idx.cfg.Env, "PICKMAN_DONE_GATE") != "1" {
		requiredGate = stageproof.GatePromoted
	} else if prof, pErr := workprofile.FromEnv(ctx, wtPath, idx.cfg.Env); pErr == nil && prof != nil && prof.Gate.Done != "" {
		requiredGate = stageproof.GateMode(prof.Gate.Done)
	}
	rawBytes, err := os.ReadFile(filepath.Join(wtPath, filepath.FromSlash(raftDir), stageproof.File))
	if err != nil {
		return stageproof.EvaluateStatus("", false, raftID, "", mainSHA, requiredGate, false, "")
	}
	gitEnv := idx.gitEnv()
	curTree := ""
	var memberDirs []string
	if lsOut, _, gErr := gitx.RunEnv(ctx, wtPath, gitEnv, nil, "ls-tree", "-r", "-z", "--full-tree", "HEAD"); gErr == nil && lsOut != "" {
		cands := stageproof.CandidateDocPaths(lsOut, projRoot)
		docsByPath := make(map[string]string, len(cands))
		for _, p := range cands {
			if raw, rErr := os.ReadFile(filepath.Join(wtPath, filepath.FromSlash(p))); rErr == nil {
				docsByPath[p] = string(raw)
			}
		}
		memberDirs = stageproof.MemberDirsFromDocs(docsByPath, projRoot, raftID)
		if h, hErr := stageproof.NonApprovalTreeHash(lsOut, raftDir, memberDirs); hErr == nil {
			curTree = h
		}
	}
	cleanOut, _, cErr := gitx.RunEnv(ctx, wtPath, gitEnv, nil, "--no-optional-locks", "status", "--porcelain")
	clean := cErr == nil && cleanOut == ""
	raftAbsDir := filepath.Join(wtPath, filepath.FromSlash(raftDir))
	onTop, frontBlocked := raftLandingLayerState(ctx, wtPath, gitEnv, raftDir, projRoot, raftID, mainSHA)
	traceOK, traceWhy := hasLandingTrace(raftAbsDir)
	nonApprovalReady := true
	notReadyWhy := ""
	switch {
	case !clean:
		nonApprovalReady, notReadyWhy = false, "worktree is not clean"
	case frontBlocked:
		nonApprovalReady, notReadyWhy = false, "waiting member blocks the front of the raft"
	case !onTop:
		nonApprovalReady, notReadyWhy = false, "worktree is not on the top layer"
	case memberHasOpenRework(wtPath, memberDirs):
		nonApprovalReady, notReadyWhy = false, "member has open rework"
	case !reviewApproved(raftAbsDir):
		nonApprovalReady, notReadyWhy = false, "final review is not resolved"
	case !traceOK:
		nonApprovalReady, notReadyWhy = false, traceWhy
	}
	return stageproof.EvaluateStatus(string(rawBytes), true, raftID, curTree, mainSHA, requiredGate, nonApprovalReady, notReadyWhy)
}
