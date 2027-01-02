package livecmd

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"znile/internal/gitx"
	"znile/internal/live"
	"znile/internal/proc"
	"znile/internal/statebus"
	"znile/internal/trackerindex"
	"znile/internal/web"
)

const (
	defaultBusSync      = 5 * time.Second
	busSyncOpTimeout    = 10 * time.Second
	statsRefreshTimeout = 30 * time.Second
)

// webIndexAdapter adapts *trackerindex.Index to web.IndexProvider without coupling internal/web to trackerindex.
type webIndexAdapter struct {
	idx *trackerindex.Index
}

// NewWebIndexAdapter wraps idx as a web.IndexProvider (also implementing web.FastIndexProvider).
func NewWebIndexAdapter(idx *trackerindex.Index) web.IndexProvider {
	return webIndexAdapter{idx: idx}
}

// UnitsJSONFast returns the pre-encoded /api/units payload via lock-free SWR.
func (a webIndexAdapter) UnitsJSONFast() ([]byte, string, string, bool) {
	b, tag, st, ok := a.idx.UnitsJSONFast()
	return b, tag, string(st), ok
}

// ThemesJSONFast returns the pre-encoded /api/themes payload via lock-free SWR.
func (a webIndexAdapter) ThemesJSONFast() ([]byte, string, string, bool) {
	b, tag, st, ok := a.idx.ThemesJSONFast()
	return b, tag, string(st), ok
}

// ApprovalsJSONFast returns the pre-encoded /api/approvals payload via lock-free SWR.
func (a webIndexAdapter) ApprovalsJSONFast() ([]byte, string, string, bool) {
	b, tag, st, ok := a.idx.ApprovalsJSONFast()
	return b, tag, string(st), ok
}

// ItemJSONFast returns the pre-encoded /api/item/<id> payload via lock-free SWR.
func (a webIndexAdapter) ItemJSONFast(id string) ([]byte, string, string, bool) {
	b, tag, st, ok := a.idx.ItemJSONFast(id)
	return b, tag, string(st), ok
}

// ExplainerHTMLFast returns explainer.html bytes via lock-free SWR.
func (a webIndexAdapter) ExplainerHTMLFast(id string) ([]byte, string, string, bool) {
	b, tag, st, ok := a.idx.ExplainerHTMLFast(id)
	return b, tag, string(st), ok
}

// StatsJSONFast returns the pre-encoded StatsFacts JSON bytes via lock-free SWR.
func (a webIndexAdapter) StatsJSONFast() ([]byte, string, string, bool) {
	b, tag, st, ok := a.idx.StatsJSONFast()
	return b, tag, string(st), ok
}

// UnitsJSON returns the pre-encoded /api/units payload and weak ETag from the hot tracker index.
func (a webIndexAdapter) UnitsJSON(ctx context.Context) ([]byte, string, bool) {
	return a.idx.UnitsJSON(ctx)
}

// ThemesJSON returns the pre-encoded /api/themes payload and weak ETag from the hot tracker index.
func (a webIndexAdapter) ThemesJSON(ctx context.Context) ([]byte, string, bool) {
	return a.idx.ThemesJSON(ctx)
}

// ApprovalsJSON returns the pre-encoded /api/approvals payload and weak ETag from the hot tracker index.
func (a webIndexAdapter) ApprovalsJSON(ctx context.Context) ([]byte, string, bool) {
	return a.idx.ApprovalsJSON(ctx)
}

// ItemJSON returns the pre-encoded /api/item/<id> payload and weak ETag from the hot tracker index.
func (a webIndexAdapter) ItemJSON(ctx context.Context, id string) ([]byte, string, bool) {
	return a.idx.ItemJSON(ctx, id)
}

// ExplainerHTML returns the explainer.html bytes and weak ETag for an issue id from the hot tracker index.
func (a webIndexAdapter) ExplainerHTML(ctx context.Context, id string) ([]byte, string, bool) {
	return a.idx.ExplainerHTML(ctx, id)
}

// BusClaims returns active cross-host claims projected from the hot tracker index.
func (a webIndexAdapter) BusClaims(ctx context.Context) []web.BusClaim {
	src := a.idx.BusClaims(ctx)
	out := make([]web.BusClaim, 0, len(src))
	for _, c := range src {
		out = append(out, web.BusClaim{
			Unit:     c.Unit,
			Activity: c.Activity,
			Action:   c.Action,
			Step:     c.Step,
			Worker:   c.Worker,
			Since:    c.Since,
		})
	}
	return out
}

// BusWorkers returns active cross-host workers projected from the hot tracker index.
func (a webIndexAdapter) BusWorkers(ctx context.Context) []web.BusWorker {
	src := a.idx.BusWorkers(ctx)
	out := make([]web.BusWorker, 0, len(src))
	for _, w := range src {
		bw := web.BusWorker{
			ID:        w.ID,
			CLI:       w.CLI,
			State:     w.State,
			Mode:      w.Mode,
			Account:   w.Account,
			Started:   w.Started,
			Heard:     w.Heard,
			LostSince: w.LostSince,
			Can:       w.Can,
		}
		if w.Holds != nil {
			bw.Holds = &web.BusClaim{
				Unit:     w.Holds.Unit,
				Activity: w.Holds.Activity,
				Action:   w.Holds.Action,
				Step:     w.Holds.Step,
				Worker:   w.Holds.Worker,
				Since:    w.Holds.Since,
			}
		}
		out = append(out, bw)
	}
	return out
}

type busSyncer struct {
	core          *live.Core
	bus           *statebus.Bus
	idx           *trackerindex.Index
	host          string
	lostAfter     time.Duration
	remoteSyncOff bool
	stderr        io.Writer
	stateDir      string
	named         bool
	refreshStats  func(ctx context.Context, repoRoot string, env []string) error

	syncMu                sync.Mutex
	lastCompactionMainSHA string
	statsMu               sync.Mutex
	lastStatsRefKey       string
	mu                    sync.Mutex
	dirtyGen              map[statebus.Channel]int64
	syncedGen             map[statebus.Channel]int64
	lastPersistedHeard    map[string]float64
	lastSyncAt            float64
	syncCh                chan struct{}
}

func newBusSyncer(core *live.Core, bus *statebus.Bus, idx *trackerindex.Index, lostAfter time.Duration, stderr io.Writer) *busSyncer {
	hn, _ := os.Hostname()
	return &busSyncer{
		core:               core,
		bus:                bus,
		idx:                idx,
		host:               statebus.SanitizeHostSlug(hn),
		lostAfter:          lostAfter,
		remoteSyncOff:      os.Getenv("ZN_LIVE_BUS_SYNC") == "off",
		stderr:             stderr,
		dirtyGen:           map[statebus.Channel]int64{},
		syncedGen:          map[statebus.Channel]int64{},
		lastPersistedHeard: map[string]float64{},
		syncCh:             make(chan struct{}, 1),
	}
}

func (b *busSyncer) markDirty(chs ...statebus.Channel) {
	b.mu.Lock()
	for _, ch := range chs {
		b.dirtyGen[ch]++
	}
	b.mu.Unlock()
	select {
	case b.syncCh <- struct{}{}:
	default:
	}
}

func (b *busSyncer) dirtyChannelsLocked() []statebus.Channel {
	var out []statebus.Channel
	for ch, g := range b.dirtyGen {
		if g > b.syncedGen[ch] {
			out = append(out, ch)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func (b *busSyncer) hasDirty() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	for ch, g := range b.dirtyGen {
		if g > b.syncedGen[ch] {
			return true
		}
	}
	return false
}

func (b *busSyncer) refreshHeartbeatDirty(refreshInterval time.Duration) {
	if b.core == nil {
		return
	}
	snap := b.core.Snapshot()
	minDelta := refreshInterval.Seconds()
	if minDelta <= 0 {
		minDelta = 60
	}
	need := false
	b.mu.Lock()
	for _, w := range snap.Workers {
		if w.State == "gone" || w.Heard <= 0 {
			continue
		}
		prev, ok := b.lastPersistedHeard[w.ID]
		if !ok || w.Heard-prev >= minDelta {
			need = true
			break
		}
	}
	b.mu.Unlock()
	if need {
		b.markDirty(statebus.ChannelHeartbeats)
	}
}

func (b *busSyncer) remoteName() string {
	if b.bus != nil && b.bus.Remote != "" {
		return b.bus.Remote
	}
	return "origin"
}

func (b *busSyncer) hasRemoteOrigin(ctx context.Context) bool {
	if b.bus == nil || b.bus.RepoRoot == "" {
		return false
	}
	out, _, err := gitx.RunEnv(ctx, b.bus.RepoRoot, b.bus.Env, nil, "remote", "get-url", b.remoteName())
	return err == nil && strings.TrimSpace(out) != ""
}

func (b *busSyncer) writeLocalLiveState(ctx context.Context, writeClaims, writeHbs bool) (claimsErr, hbsErr error) {
	snap := b.core.Snapshot()
	now := float64(time.Now().UnixMilli()) / 1000.0
	if writeClaims {
		hc := statebus.HostClaims{
			Version:   1,
			Host:      b.host,
			Seq:       snap.Seq,
			UpdatedAt: now,
			Claims:    make([]statebus.ClaimEntry, 0, len(snap.Claims)),
		}
		for _, c := range snap.Claims {
			hc.Claims = append(hc.Claims, statebus.ClaimEntry{
				Unit:      c.Unit,
				Activity:  c.Activity,
				Action:    c.Action,
				Step:      c.Step,
				Worker:    c.Worker,
				Since:     c.Since,
				Raft:      c.Raft,
				Project:   c.Project,
				Tributary: c.Tributary,
				Risk:      c.Risk,
				Model:     c.Model,
			})
		}
		if _, err := b.bus.WriteLocalClaims(ctx, b.host, hc); err != nil {
			claimsErr = err
		}
	}
	if writeHbs {
		hh := statebus.HostHeartbeats{
			Version:   1,
			Host:      b.host,
			Seq:       snap.Seq,
			UpdatedAt: now,
			Workers:   make([]statebus.WorkerEntry, 0, len(snap.Workers)),
		}
		persisted := make(map[string]float64, len(snap.Workers))
		for _, w := range snap.Workers {
			can := append([]string(nil), w.Can...)
			if can == nil {
				can = []string{}
			}
			hh.Workers = append(hh.Workers, statebus.WorkerEntry{
				ID:      w.ID,
				CLI:     w.CLI,
				Model:   w.Model,
				Account: w.Account,
				Mode:    w.Mode,
				State:   w.State,
				Started: w.Started,
				Heard:   w.Heard,
				Can:     can,
			})
			if w.State != "gone" {
				persisted[w.ID] = w.Heard
			}
		}
		if _, err := b.bus.WriteLocalHeartbeats(ctx, b.host, hh); err != nil {
			hbsErr = err
		} else {
			b.mu.Lock()
			b.lastPersistedHeard = persisted
			b.mu.Unlock()
		}
	}
	return claimsErr, hbsErr
}

func (b *busSyncer) syncNow(ctx context.Context, requested string, fromLoop bool) (synced []string, errs map[string]string) {
	b.syncMu.Lock()

	sctx, cancel := context.WithTimeout(ctx, busSyncOpTimeout)
	defer cancel()

	var channels []statebus.Channel
	snapGen := map[statebus.Channel]int64{}
	if requested != "" {
		ch := statebus.Channel(requested)
		if !statebus.ValidChannel(ch) {
			b.syncMu.Unlock()
			return nil, map[string]string{requested: fmt.Sprintf("unknown statebus channel %q", requested)}
		}
		channels = []statebus.Channel{ch}
		b.mu.Lock()
		snapGen[ch] = b.dirtyGen[ch]
		b.mu.Unlock()
	} else if fromLoop {
		b.mu.Lock()
		channels = b.dirtyChannelsLocked()
		for _, ch := range channels {
			snapGen[ch] = b.dirtyGen[ch]
		}
		b.mu.Unlock()
		if len(channels) == 0 {
			b.syncMu.Unlock()
			return nil, nil
		}
	} else {
		channels = statebus.AllChannels()
		b.mu.Lock()
		for _, ch := range channels {
			snapGen[ch] = b.dirtyGen[ch]
		}
		b.mu.Unlock()
	}

	sort.Slice(channels, func(i, j int) bool { return channels[i] < channels[j] })

	needClaims, needHbs := false, false
	for _, ch := range channels {
		if ch == statebus.ChannelClaims {
			needClaims = true
		}
		if ch == statebus.ChannelHeartbeats {
			needHbs = true
		}
	}

	errs = map[string]string{}
	if needClaims || needHbs {
		claimsErr, hbsErr := b.writeLocalLiveState(sctx, needClaims, needHbs)
		if claimsErr != nil {
			errs[string(statebus.ChannelClaims)] = claimsErr.Error()
		}
		if hbsErr != nil {
			errs[string(statebus.ChannelHeartbeats)] = hbsErr.Error()
		}
	}

	canRemote := !b.remoteSyncOff && b.hasRemoteOrigin(sctx)
	remote := b.remoteName()
	gdir := ""
	if canRemote && b.bus != nil && b.bus.RepoRoot != "" {
		gdir = trackerindex.ResolveGitCommonDir(b.bus.RepoRoot)
		if len(channels) > 1 {
			_ = b.bus.FetchRemoteChannels(sctx)
		}
	}
	var succeeded []statebus.Channel
	for _, ch := range channels {
		if _, failed := errs[string(ch)]; failed {
			continue
		}
		if canRemote {
			if gdir != "" && len(channels) > 1 {
				lref, _ := statebus.LocalRef(ch)
				rref, _ := statebus.RemoteRef(remote, ch)
				lsha, _ := trackerindex.ReadRefFast(gdir, lref)
				rsha, _ := trackerindex.ReadRefFast(gdir, rref)
				if lsha == "" && rsha == "" {
					synced = append(synced, string(ch))
					succeeded = append(succeeded, ch)
					continue
				}
			}
			if _, err := b.bus.SyncChannel(sctx, ch); err != nil {
				errs[string(ch)] = err.Error()
				continue
			}
		}
		synced = append(synced, string(ch))
		succeeded = append(succeeded, ch)
	}

	b.mu.Lock()
	for _, ch := range succeeded {
		if snapGen[ch] > b.syncedGen[ch] {
			b.syncedGen[ch] = snapGen[ch]
		}
	}
	b.lastSyncAt = float64(time.Now().UnixMilli()) / 1000.0
	b.mu.Unlock()
	if b.idx != nil {
		b.idx.Invalidate()
	}
	b.applyOriginCompactionLocked(sctx)
	b.syncMu.Unlock()
	b.maybeRefreshStats(ctx)
	return synced, errs
}

func withEnvVar(env []string, key, val string) []string {
	prefix := key + "="
	out := make([]string, 0, len(env)+1)
	replaced := false
	for _, kv := range env {
		if strings.HasPrefix(kv, prefix) {
			out = append(out, prefix+val)
			replaced = true
			continue
		}
		out = append(out, kv)
	}
	if !replaced {
		out = append(out, prefix+val)
	}
	return out
}

func readHeadFast(gitDir, commonDir string) string {
	if gitDir == "" {
		return ""
	}
	raw, err := os.ReadFile(filepath.Join(gitDir, "HEAD"))
	if err != nil {
		return ""
	}
	val := strings.TrimSpace(string(raw))
	if target, ok := strings.CutPrefix(val, "ref:"); ok {
		target = strings.TrimSpace(target)
		if sha, ok := trackerindex.ReadRefFast(commonDir, target); ok {
			return sha
		}
		return ""
	}
	return val
}

func (b *busSyncer) refreshStatsViaZn(ctx context.Context, repoRoot string, env []string) error {
	znBin, ok := resolveZnBin(repoRoot, lookupEnvList(env, "PATH"), env, b.named)
	if !ok {
		return fmt.Errorf("zn binary not found for stats refresh")
	}
	cmd := exec.CommandContext(ctx, znBin, "stats", "--refresh")
	cmd.Dir = repoRoot
	cleanEnv := make([]string, 0, len(env)+2)
	for _, kv := range env {
		name, _, ok := strings.Cut(kv, "=")
		if ok && (name == "ZN_CWD" || name == "ZN_TOP" || name == "ZN_SHIM_TOP" || name == "ZN_LAUNCHER_TOP" || name == "ZN_ROOT" || name == "ZN_LIVE_ROOT") {
			continue
		}
		cleanEnv = append(cleanEnv, kv)
	}
	cmd.Env = withEnvVar(cleanEnv, "ZN_LIVE", "off")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process != nil {
			_ = proc.KillGroup(cmd.Process.Pid, 500*time.Millisecond)
		}
		return nil
	}
	cmd.WaitDelay = 500 * time.Millisecond
	if out, err := cmd.CombinedOutput(); err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return fmt.Errorf("%v: %s", err, msg)
		}
		return err
	}
	if b.core != nil {
		b.core.Do(live.Request{Op: "poke", Proto: live.Proto, Reason: "stats"})
	}
	if b.idx != nil {
		b.idx.Invalidate()
	}
	return nil
}

func (b *busSyncer) maybeRefreshStats(ctx context.Context) {
	if b.bus == nil || b.bus.RepoRoot == "" {
		return
	}
	if b.refreshStats == nil && b.stateDir == "" {
		return
	}
	gitDir, commonDir, _ := trackerindex.ResolveGitDirs(b.bus.RepoRoot, os.Getenv("GIT_CEILING_DIRECTORIES"))
	if commonDir == "" {
		return
	}
	mainSHA, ok := trackerindex.ReadRefFast(commonDir, "refs/remotes/"+b.remoteName()+"/main")
	if !ok || mainSHA == "" {
		return
	}
	headSHA := readHeadFast(gitDir, commonDir)
	refKey := mainSHA + ":" + headSHA

	b.statsMu.Lock()
	defer b.statsMu.Unlock()
	if refKey == b.lastStatsRefKey {
		return
	}
	env := b.bus.Env
	if len(env) == 0 {
		env = os.Environ()
	}
	if b.stateDir != "" {
		env = withEnvVar(env, "ZN_LIVE_DIR", b.stateDir)
	}
	rctx, cancel := context.WithTimeout(ctx, statsRefreshTimeout)
	defer cancel()
	var err error
	if b.refreshStats != nil {
		err = b.refreshStats(rctx, b.bus.RepoRoot, env)
	} else {
		err = b.refreshStatsViaZn(rctx, b.bus.RepoRoot, env)
	}
	if err != nil {
		if b.stderr != nil {
			fmt.Fprintf(b.stderr, "znlive stats refresh: %v\n", err)
		}
		return
	}
	b.lastStatsRefKey = refKey
}

func (b *busSyncer) applyOriginCompactionLocked(ctx context.Context) {
	if b.remoteSyncOff || b.bus == nil || b.bus.RepoRoot == "" {
		return
	}
	gdir := trackerindex.ResolveGitCommonDir(b.bus.RepoRoot)
	if gdir == "" {
		return
	}
	mainSHA, ok := trackerindex.ReadRefFast(gdir, "refs/remotes/"+b.remoteName()+"/main")
	if !ok || mainSHA == "" || mainSHA == b.lastCompactionMainSHA {
		return
	}
	applied, err := b.bus.ApplyOriginCompaction(ctx, true)
	if err != nil {
		return
	}
	b.lastCompactionMainSHA = mainSHA
	if applied && b.idx != nil {
		b.idx.Invalidate()
	}
}

func (b *busSyncer) fetchRemoteIdle(ctx context.Context) {
	if b.remoteSyncOff || b.bus == nil || b.bus.RepoRoot == "" {
		return
	}
	b.syncMu.Lock()
	defer b.syncMu.Unlock()

	sctx, cancel := context.WithTimeout(ctx, busSyncOpTimeout)
	defer cancel()
	if !b.hasRemoteOrigin(sctx) {
		return
	}
	remote := b.remoteName()
	gdir := trackerindex.ResolveGitCommonDir(b.bus.RepoRoot)
	channels := statebus.AllChannels()
	before := make(map[statebus.Channel]string, len(channels))
	if gdir != "" {
		for _, ch := range channels {
			if rref, err := statebus.RemoteRef(remote, ch); err == nil {
				before[ch], _ = trackerindex.ReadRefFast(gdir, rref)
			}
		}
	}
	if err := b.bus.FetchRemoteChannels(sctx); err != nil {
		return
	}
	changed := gdir == ""
	if gdir != "" {
		for _, ch := range channels {
			if rref, err := statebus.RemoteRef(remote, ch); err == nil {
				after, _ := trackerindex.ReadRefFast(gdir, rref)
				if after != before[ch] {
					changed = true
					break
				}
			}
		}
	}
	if changed && b.idx != nil {
		b.idx.Invalidate()
	}
	b.applyOriginCompactionLocked(sctx)
}

func (b *busSyncer) runLoop(ctx context.Context, syncEvery time.Duration) {
	if syncEvery <= 0 {
		syncEvery = defaultBusSync
	}
	refreshInterval := b.lostAfter / 4
	if refreshInterval <= 0 || refreshInterval > 60*time.Second {
		refreshInterval = 60 * time.Second
	}
	if syncEvery < refreshInterval && syncEvery < time.Second {
		refreshInterval = syncEvery
	}
	debounce := 25 * time.Millisecond
	if syncEvery/2 < debounce {
		debounce = syncEvery / 2
	}
	if debounce <= 0 {
		debounce = time.Millisecond
	}

	var wg sync.WaitGroup
	since := b.core.Seq()
	wg.Add(1)
	go func() { // owner: busSyncer.runLoop; ends when ctx ends, waited on before runLoop returns
		defer wg.Done()
		for {
			evs, err := b.core.Next(ctx, since, "")
			if err != nil {
				return
			}
			for _, ev := range evs {
				if ev.Seq > since {
					since = ev.Seq
				}
				switch ev.Kind {
				case "registered", "revived", "claim", "claimed", "released", "gone", "lost", "stop", "stopped":
					b.markDirty(statebus.ChannelClaims, statebus.ChannelHeartbeats)
				case "poke":
					switch {
					case ev.Reason == "bus:spend":
						b.markDirty(statebus.ChannelSpend)
					case ev.Reason == "bus:stack-hold":
						b.markDirty(statebus.ChannelStackHold)
					case ev.Reason == "bus:status" || strings.HasPrefix(ev.Reason, "tracker: "):
						b.markDirty(statebus.ChannelStatus)
					case strings.HasPrefix(ev.Reason, "bus:"):
						b.markDirty(statebus.ChannelStatus, statebus.ChannelClaims, statebus.ChannelHeartbeats, statebus.ChannelSpend, statebus.ChannelStackHold)
					}
				}
				if b.idx != nil && !(ev.Kind == "poke" && ev.Reason == "index:ready") {
					b.idx.Invalidate()
				}
			}
		}
	}()
	defer wg.Wait()

	logErrs := func(errs map[string]string) {
		for ch, msg := range errs {
			if b.stderr != nil {
				fmt.Fprintf(b.stderr, "znlive bus-sync (%s): %s\n", ch, msg)
			}
		}
	}

	tk := time.NewTicker(syncEvery)
	defer tk.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-b.syncCh:
			dt := time.NewTimer(debounce)
			select {
			case <-ctx.Done():
				dt.Stop()
				return
			case <-dt.C:
			}
			select {
			case <-b.syncCh:
			default:
			}
			if b.hasDirty() {
				_, errs := b.syncNow(ctx, "", true)
				logErrs(errs)
			}
		case <-tk.C:
			b.refreshHeartbeatDirty(refreshInterval)
			if b.hasDirty() {
				_, errs := b.syncNow(ctx, "", true)
				logErrs(errs)
			} else {
				b.fetchRemoteIdle(ctx)
				b.maybeRefreshStats(ctx)
			}
		}
	}
}

func (b *busSyncer) meta() (map[string]any, map[string]any) {
	var idxInfo map[string]any
	if b.idx != nil {
		st := b.idx.Stats()
		idxInfo = map[string]any{
			"hits":                 st.Hits,
			"misses":               st.Misses,
			"tree_skips":           st.TreeSkips,
			"incremental_rebuilds": st.IncrementalRebuilds,
			"full_rebuilds":        st.FullRebuilds,
			"stale_serves":         st.StaleServes,
			"absent_serves":        st.AbsentServes,
			"background_rebuilds":  st.BackgroundRebuilds,
			"rebuild_errors":       st.RebuildErrors,
			"item_count":           st.ItemCount,
			"main_commit":          st.MainCommitSHA,
			"tracker_tree":         st.TrackerTreeSHA,
		}
	}
	b.mu.Lock()
	lastSync := b.lastSyncAt
	dirtyChs := b.dirtyChannelsLocked()
	dirty := make([]string, 0, len(dirtyChs))
	for _, ch := range dirtyChs {
		dirty = append(dirty, string(ch))
	}
	b.mu.Unlock()
	busInfo := map[string]any{
		"last_sync_at":   lastSync,
		"dirty_channels": dirty,
	}
	return idxInfo, busInfo
}

func wireIndexList(idx *trackerindex.Index, core *live.Core) func(context.Context, live.Request) live.Reply {
	return func(ctx context.Context, r live.Request) live.Reply {
		snap, hit, err := idx.Get(ctx)
		if err != nil {
			return live.Reply{"ok": false, "refused": "unavailable", "why": err.Error(), "seq": core.Seq()}
		}
		res, err := trackerindex.QueryList(snap, trackerindex.ListQuery{
			ProjectRoot: r.Project,
			State:       r.State,
			Tributary:   r.Tributary,
			AbsPaths:    r.AbsPaths,
			RepoRoot:    r.RepoRoot,
		})
		if err != nil {
			return live.Reply{"ok": false, "refused": "usage", "why": err.Error(), "seq": core.Seq()}
		}
		return live.Reply{
			"ok":           true,
			"seq":          core.Seq(),
			"hit":          hit,
			"main_commit":  res.MainCommitSHA,
			"tracker_tree": res.TrackerTree,
			"lines":        res.Lines,
			"problems":     res.Problems,
			"warnings":     res.Warnings,
		}
	}
}

func wireIndexStatus(idx *trackerindex.Index, core *live.Core) func(context.Context, live.Request) live.Reply {
	return func(ctx context.Context, r live.Request) live.Reply {
		snap, hit, err := idx.Get(ctx)
		if err != nil {
			return live.Reply{"ok": false, "refused": "unavailable", "why": err.Error(), "seq": core.Seq()}
		}
		res, err := trackerindex.QueryStatus(snap, r.Unit)
		if err != nil {
			return live.Reply{"ok": false, "refused": "missing", "why": err.Error(), "seq": core.Seq()}
		}
		return live.Reply{
			"ok":          true,
			"seq":         core.Seq(),
			"hit":         hit,
			"main_commit": res.MainCommitSHA,
			"status_ref":  res.StatusRefSHA,
			"status":      res.Status,
			"lines":       res.Lines,
		}
	}
}

func wireIndexWork(idx *trackerindex.Index, core *live.Core) func(context.Context, live.Request) live.Reply {
	return func(ctx context.Context, r live.Request) live.Reply {
		snap, hit, err := idx.Get(ctx)
		if err != nil {
			return live.Reply{"ok": false, "refused": "unavailable", "why": err.Error(), "seq": core.Seq()}
		}
		res, err := trackerindex.QueryWorkSummary(snap, trackerindex.WorkQuery{
			Project:   r.Project,
			Tributary: r.Tributary,
			Unit:      r.Unit,
		})
		if err != nil {
			return live.Reply{"ok": false, "refused": "unavailable", "why": err.Error(), "seq": core.Seq()}
		}
		itemsVal := any(res.Items)
		if len(res.ItemsRaw) > 0 {
			itemsVal = res.ItemsRaw
		}
		raftsVal := any(res.Rafts)
		if len(res.RaftsRaw) > 0 {
			raftsVal = res.RaftsRaw
		}
		claimsVal := any(res.Claims)
		if len(res.ClaimsRaw) > 0 {
			claimsVal = res.ClaimsRaw
		}
		holdersVal := any(res.ReadyHolders)
		if len(res.ReadyHoldersRaw) > 0 {
			holdersVal = res.ReadyHoldersRaw
		}
		return live.Reply{
			"ok":                    true,
			"seq":                   core.Seq(),
			"hit":                   hit,
			"main_commit":           res.MainCommitSHA,
			"tracker_tree":          res.TrackerTreeSHA,
			"pre_code_approval_off": res.PreCodeApprovalOff,
			"done_deps":             res.DoneDeps,
			"taken_raft_slugs":      res.TakenRaftSlugs,
			"items":                 itemsVal,
			"rafts":                 raftsVal,
			"claims":                claimsVal,
			"ready_holders":         holdersVal,
		}
	}
}

func wireIndexSnapshot(idx *trackerindex.Index, core *live.Core) func(context.Context) live.Reply {
	return func(_ context.Context) live.Reply {
		return live.Reply{
			"ok":    true,
			"seq":   core.Seq(),
			"stats": idx.Stats(),
		}
	}
}

func wireBusSync(bs *busSyncer, core *live.Core) func(context.Context, string) live.Reply {
	return func(ctx context.Context, channel string) live.Reply {
		synced, errs := bs.syncNow(ctx, channel, false)
		if synced == nil {
			synced = []string{}
		}
		return live.Reply{
			"ok":     true,
			"seq":    core.Seq(),
			"synced": synced,
			"errors": errs,
		}
	}
}
