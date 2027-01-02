package work

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/restack"
	"znile/internal/cmd/stateutil"
	"znile/internal/live"
	"znile/internal/projects"
	"znile/internal/questions"
	"znile/internal/store"
	"znile/internal/trackerindex"
	"znile/internal/workprofile"
)

// readGitUserConfigFast reads user.name and user.email from local/global git config files
// without spawning git, falling back to one `git config --get-regexp` call if not found.
func readGitUserConfigFast(ctx context.Context, repoRoot, commonDir string, env []string) string {
	var name, email string
	parseFile := func(p string) {
		if p == "" {
			return
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return
		}
		inUser := false
		for _, line := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, ";") {
				continue
			}
			if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
				sec := strings.ToLower(strings.TrimSpace(trimmed[1 : len(trimmed)-1]))
				inUser = sec == "user"
				continue
			}
			if !inUser {
				continue
			}
			k, v, ok := strings.Cut(trimmed, "=")
			if !ok {
				continue
			}
			k = strings.ToLower(strings.TrimSpace(k))
			v = strings.TrimSpace(v)
			if len(v) >= 2 && v[0] == '"' && v[len(v)-1] == '"' {
				v = v[1 : len(v)-1]
			}
			switch k {
			case "name":
				if v != "" {
					name = v
				}
			case "email":
				if v != "" {
					email = v
				}
			}
		}
	}
	// Global config first, then repo-local config overrides it.
	if gcfg := cli.EnvLookup(env, "GIT_CONFIG_GLOBAL"); gcfg != "" {
		parseFile(gcfg)
	} else if home := cli.EnvLookup(env, "HOME"); home != "" {
		parseFile(filepath.Join(home, ".gitconfig"))
	}
	if commonDir != "" {
		parseFile(filepath.Join(commonDir, "config"))
	}
	if name != "" && email != "" {
		return name + " <" + email + ">"
	}
	// Fallback to a single git config invocation (handles GIT_CONFIG_PARAMETERS / includeIf).
	out, _, code, err := cli.GitRun(ctx, repoRoot, env, "config", "--get-regexp", `^user\.(name|email)$`)
	if err == nil && code == 0 {
		for _, line := range strings.Split(out, "\n") {
			k, v, ok := strings.Cut(strings.TrimSpace(line), " ")
			if !ok {
				continue
			}
			switch strings.ToLower(k) {
			case "user.name":
				name = strings.TrimSpace(v)
			case "user.email":
				email = strings.TrimSpace(v)
			}
		}
	}
	if name == "" || email == "" {
		return ""
	}
	return name + " <" + email + ">"
}

// CollectHot populates work.Input from znlive's hot `index-work` RPC without git fetch,
// full-repo ls-tree, git log --grep, or statebus reads. Active rafts, prepared rafts,
// prepared unrafted issues, backlog rework issues, and explicitly named done rafts are
// evaluated directly via targeted local-tree reads sharing workread's canonical readiness
// and layer rules. Returns (Input{}, false) only when znlive is unavailable or ZN_LIVE=off.
func CollectHot(ctx context.Context, env guardutil.Env, asked string) (Input, bool) {
	rep, ok := stateutil.CallLiveIndex(ctx, env.RepoRoot, env.Environ, live.Request{
		Op:   "index-work",
		Unit: asked,
	})
	if !ok || !rep.OK() {
		return Input{}, false
	}
	raw, err := json.Marshal(rep)
	if err != nil {
		return Input{}, false
	}
	var sum trackerindex.WorkSummary
	if err := json.Unmarshal(raw, &sum); err != nil {
		return Input{}, false
	}

	preCodeOff := sum.PreCodeApprovalOff
	if off, set := deliveryutil.PreCodeEnvOverride(env.Environ); set {
		preCodeOff = off
	}

	gitDir, commonDir, wtRoot := trackerindex.ResolveGitDirs(env.RepoRoot, cli.EnvLookup(env.Environ, "GIT_CEILING_DIRECTORIES"))
	mainRoot := ""
	if commonDir != "" && filepath.Base(commonDir) == ".git" {
		mainRoot = filepath.Dir(commonDir)
	} else if wtRoot != "" {
		mainRoot = wtRoot
	} else {
		mainRoot, _ = cli.MainRoot(ctx, env.RepoRoot, env.Environ)
	}
	branch := trackerindex.ReadWorktreeBranchFast(gitDir)
	held := ""
	if layer, ok := guardutil.ParseLayer(branch); ok {
		held = layer.Raft
	} else if m := raftTreeRe.FindStringSubmatch(filepath.ToSlash(env.RepoRoot)); m != nil {
		held = m[1]
	}

	author := readGitUserConfigFast(ctx, env.RepoRoot, commonDir, env.Environ)

	// Build a lightweight reader seeded from sum (0 git fetch, 0 full-repo ls-tree, 0 git log --grep, 0 statebus reads).
	tracker, _ := store.OpenTracker(env.RepoRoot)
	reg, _ := projects.Load(env.RepoRoot)
	r := &reader{
		ctx:        ctx,
		env:        env,
		tracker:    tracker,
		reg:        reg,
		main:       sum.MainCommitSHA,
		mainRoot:   mainRoot,
		inTree:     make(map[string]bool),
		byID:       make(map[string]at, len(sum.Items)+len(sum.Rafts)+len(sum.DoneDeps)),
		docBlobs:   make(map[string]string),
		docs:       make(map[string]string),
		tips:       make(map[string]map[int]tip),
		onLayers:   make(map[string]map[string]string),
		promoted:   make(map[string]map[string]string),
		holders:    make(map[string]holder, len(sum.ReadyHolders)),
		hotStatus:  make(map[string][2]string, len(sum.Items)+len(sum.Rafts)),
		hotBranch:  branch,
		hotBranchS: true,
		preCodeOff: preCodeOff,
		harvestOn:  deliveryutil.HarvestOn(ctx, env.RepoRoot, env.Environ),
	}
	for rid, rh := range sum.ReadyHolders {
		ons := rh.Ons
		if len(ons) == 0 && rh.On != "" {
			ons = []string{rh.On}
		}
		r.holders[rid] = holder{who: rh.Who, when: rh.When, lands: rh.Lands, on: rh.On, ons: ons, optimistic: rh.Optimistic, host: rh.Host}
	}
	for _, depID := range sum.DoneDeps {
		r.byID[depID] = at{state: "done"}
	}
	itemByID := make(map[string]trackerindex.WorkItemSummary, len(sum.Items))
	for _, it := range sum.Items {
		itemByID[it.ID] = it
		where := cmp.Or(it.Where, "backlog")
		dir := it.Dir
		if dir == "" && it.Doc != "" {
			dir = strings.TrimSuffix(it.Doc, "/"+it.ID+".md")
		}
		r.byID[it.ID] = at{path: it.Doc, state: where, dir: dir}
		r.hotStatus[it.ID] = [2]string{it.Status, it.Stamp}
	}
	raftByID := make(map[string]trackerindex.WorkRaftSummary, len(sum.Rafts))
	for _, rf := range sum.Rafts {
		raftByID[rf.ID] = rf
		where := cmp.Or(rf.Where, "backlog")
		dir := rf.Dir
		if dir == "" && rf.Doc != "" {
			dir = strings.TrimSuffix(rf.Doc, "/"+rf.ID+".md")
		}
		r.byID[rf.ID] = at{path: rf.Doc, state: where, dir: dir}
		r.hotStatus[rf.ID] = [2]string{rf.Status, rf.Stamp}
	}

	// Identify only the small subset of items needing targeted tree/layer reads (zero full-repo scan).
	deepRafts := make(map[string]bool)
	deepIssues := make(map[string]bool)
	hasActive := false
	hasRework := false
	targetDirSet := make(map[string]bool)
	addDir := func(d string) {
		if d != "" {
			targetDirSet[d] = true
		}
	}
	for _, rf := range sum.Rafts {
		if rf.Where == "active" || rf.Where == "done" || (rf.Where == "backlog" && rf.Status == "prepared") || rf.HasQuestions {
			deepRafts[rf.ID] = true
			if rf.Where == "active" {
				hasActive = true
			}
			addDir(r.byID[rf.ID].dir)
			for _, mid := range rf.Issues {
				ma, ok := r.byID[mid]
				if (rf.Where == "done" || (rf.Where == "active" && ma.state == "done")) && ma.path == "" && rf.Root != "" {
					mdir := rf.Root + "/issues/done/" + mid
					ma = at{path: mdir + "/" + mid + ".md", state: "done", dir: mdir}
					r.byID[mid] = ma
					ok = true
				}
				if ok {
					addDir(ma.dir)
				}
			}
			// Also include any member with raft: rf.ID even if unlisted.
			for _, it := range sum.Items {
				if it.Raft == rf.ID {
					addDir(r.byID[it.ID].dir)
				}
			}
		}
	}
	for _, it := range sum.Items {
		where := cmp.Or(it.Where, "backlog")
		needSingle := it.Raft == "" && it.Status == "prepared" && it.Design == "ready"
		needRework := where == "backlog" && it.HasRework
		if needSingle || needRework || it.HasQuestions {
			deepIssues[it.ID] = true
			addDir(r.byID[it.ID].dir)
		}
		if it.HasRework {
			hasRework = true
		}
	}

	// Populate local/origin branch refs in pure Go when active rafts or reworks exist (0 git subprocesses).
	if hasActive || hasRework {
		for _, re := range trackerindex.ReadAllRefsFast(commonDir) {
			r.refs = append(r.refs, refRow{sha: re.SHA, name: re.Name})
		}
	}

	// Perform ONE targeted ls-tree + batch blob read ONLY for deep items (0 subprocesses when targetDirSet is empty).
	if len(targetDirSet) > 0 && r.main != "" {
		lsPaths := make([]string, 0, len(targetDirSet)+4)
		for d := range targetDirSet {
			lsPaths = append(lsPaths, d)
		}
		// Include promoted spec dirs for targeted issues.
		for id := range deepIssues {
			a := r.byID[id]
			if dest := r.reg.PromotedDir(a.root(), id); dest != "" {
				lsPaths = append(lsPaths, dest)
			}
		}
		for rid := range deepRafts {
			for _, mid := range raftByID[rid].Issues {
				if ma, ok := r.byID[mid]; ok {
					if dest := r.reg.PromotedDir(ma.root(), mid); dest != "" {
						lsPaths = append(lsPaths, dest)
					}
				}
			}
			if raftByID[rid].Where == "active" {
				for _, folder := range guardutil.ModelFolders(r.byID[rid].dir) {
					lsPaths = append(lsPaths, strings.TrimPrefix(folder+"/"+guardutil.ModelsFile, "./"))
				}
			}
		}
		slices.Sort(lsPaths)
		lsPaths = slices.Compact(lsPaths)
		lsArgs := append([]string{"ls-tree", "-r", originMain, "--"}, lsPaths...)
		if listed, ok := r.git(lsArgs...); ok {
			for _, line := range restack.Lines(listed) {
				meta, p, hasTab := strings.Cut(line, "\t")
				if !hasTab || p == "" {
					continue
				}
				fields := strings.Fields(meta)
				if len(fields) >= 3 && fields[1] == "blob" {
					r.docBlobs[p] = fields[2]
				}
				r.names = append(r.names, p)
				r.inTree[p] = true
			}
			slices.Sort(r.names)
		}
		// Ensure all targeted paths + active layer side files are loaded in one batch.
		var want []string
		for _, p := range r.names {
			want = append(want, p)
		}
		for rid := range deepRafts {
			a := r.byID[rid]
			if a.state == "active" {
				_ = r.loadLayers(rid, a)
			}
		}
		if err := r.fetch(want); err != nil {
			return Input{}, false
		}
		// Populate promoted specs map for any loaded promoted paths.
		for id, a := range r.byID {
			if !store.IsIssueID(id) || a.dir == "" {
				continue
			}
			dest := r.reg.PromotedDir(a.root(), id)
			if dest == "" {
				continue
			}
			for _, p := range r.under(dest) {
				if strings.HasSuffix(p, ".spec.luau") && r.docs[p] != "" {
					if r.promoted[a.dir] == nil {
						r.promoted[a.dir] = make(map[string]string)
					}
					r.promoted[a.dir][p[len(dest)+1:]] = r.docs[p]
				}
			}
		}
		// Seed r.names with all open item/raft doc paths + done dependency doc paths so CheckSingleReady sees exact dep states.
		for _, it := range sum.Items {
			if it.Doc != "" && !r.inTree[it.Doc] {
				r.names = append(r.names, it.Doc)
			}
		}
		for _, rf := range sum.Rafts {
			if rf.Doc != "" && !r.inTree[rf.Doc] {
				r.names = append(r.names, rf.Doc)
			}
		}
		for _, depID := range sum.DoneDeps {
			fakePath := ".trackers/z-nile/issues/done/" + depID + "/" + depID + ".md"
			if !r.inTree[fakePath] {
				r.names = append(r.names, fakePath)
			}
		}
		slices.Sort(r.names)
		r.names = slices.Compact(r.names)
	}

	prof, perr := workprofile.FromEnv(ctx, env.RepoRoot, env.Environ)
	if perr != nil {
		return Input{}, false
	}
	r.profile = prof
	in := Input{
		Asked:          asked,
		Held:           held,
		Author:         author,
		Session:        guardutil.SessionID(env.RepoRoot, guardutil.EnvMap(env.Environ)),
		Issues:         make([]IssueFact, 0, len(sum.Items)),
		Rafts:          make([]RaftFact, 0, len(sum.Rafts)),
		TakenRaftSlugs: make(map[string]bool, len(sum.TakenRaftSlugs)),
	}
	for _, slug := range sum.TakenRaftSlugs {
		if slug != "" {
			in.TakenRaftSlugs[slug] = true
		}
	}
	if r.profile != nil {
		req := r.profile.RaftRequired
		in.RaftRequired = &req
	}
	if carriers, cerr := Carriers(mainRoot); cerr == nil {
		in.Carriers = carriers
	}

	// Build RaftFacts (canonical raftFact for deep rafts, zero-git summary for non-prepared backlog rafts).
	for _, rf := range sum.Rafts {
		if deepRafts[rf.ID] && r.docs[r.byID[rf.ID].path] != "" {
			fact, rerr := r.raftFact(rf.ID)
			if rerr != nil {
				return Input{}, false
			}
			if !r.deadSingle(fact) {
				in.Rafts = append(in.Rafts, fact)
			}
			continue
		}
		// Fast path for non-prepared backlog rafts (new / preparing): exact parity with workread.raftFact.
		light := false
		lightWhy := ""
		if rf.Light {
			lightWhy = "it is not active"
		}
		block := fmt.Sprintf("%s is %s in %s on origin/main: only a prepared raft is readied", rf.ID, rf.Status, r.byID[rf.ID].dir)
		rh := sum.ReadyHolders[rf.ID]
		ons := rh.Ons
		if len(ons) == 0 && rh.On != "" {
			ons = []string{rh.On}
		}
		var unlanded []string
		for _, onID := range ons {
			if !r.landed(onID) {
				unlanded = append(unlanded, onID)
			}
		}
		onFirst := rh.On
		onLanded := len(unlanded) == 0 && len(ons) > 0
		if len(unlanded) > 0 {
			onFirst = unlanded[0]
		}
		fact := RaftFact{
			ID:            rf.ID,
			Slug:          cmp.Or(rf.Slug, cli.LenientFront(r.docs[r.byID[rf.ID].path])["slug"]),
			Title:         cmp.Or(rf.Title, rf.ID),
			Where:         rf.Where,
			Status:        rf.Status,
			Root:          rf.Root,
			DocPath:       r.byID[rf.ID].path,
			Stamp:         rf.Stamp,
			Kind:          rf.Type,
			Tributary:     rf.Tributary,
			Single:        rf.Single,
			DesignReady:   rf.DesignReady,
			DepsMet:       rf.DepsMet,
			Issues:        rf.Issues,
			Outside:       rf.DependsOn,
			Level:         cmp.Or(rf.Level, "normal"),
			RoundsProblem: rf.RoundsProblem,
			Trace:         rf.HasTrace,
			Holder:        rh.Who,
			Since:         rh.When,
			Lands:         rh.Lands,
			On:            onFirst,
			Ons:           slices.Clone(ons),
			UnlandedOn:    unlanded,
			Optimistic:    rh.Optimistic,
			Host:          rh.Host,
			LocalHost:     guardutil.HostName(env.Environ),
			OnLanded:      onLanded,
			Light:         &light,
			LightWhy:      lightWhy,
			Block:         &block,
		}
		if rf.Where != "done" && mainRoot != "" {
			if qPath := firstUnansweredDispatchQuestion(mainRoot, rf.ID); qPath != "" {
				fact.Questions = true
				fact.QuestionsPath = qPath
			}
		}
		if rf.Where == "backlog" && (rf.Light || rf.Single) && len(rf.Issues) == 0 && block == rf.ID+" has no member issues" {
			continue
		}
		in.Rafts = append(in.Rafts, fact)
	}

	// Build IssueFacts (exact Mine via .worktree/prep-<slug>, canonical CheckSingleReady & reworkOpen when needed).
	for _, it := range sum.Items {
		level, _ := query.ParseRiskLevel(it.Risk)
		deps := it.DependsOn
		if deps == nil {
			deps = []string{}
		}
		a := r.byID[it.ID]
		fact := IssueFact{
			ID:          it.ID,
			Root:        it.Root,
			DocPath:     a.path,
			Status:      it.Status,
			Raft:        it.Raft,
			DesignReady: it.Design == "ready",
			Sized:       it.Size > 0,
			Deps:        deps,
			Added:       it.Added,
			Level:       level,
			Tributary:   it.Tributary,
			Type:        it.Type,
			Project:     it.Project,
			Cohort:      it.Cohort,
			Touched:     it.Touched,
			Solo:        it.Solo,
			IdeaState:   it.Idea,
			LightWhy:    "it is in a raft",
		}
		// Exact ownership check matching workread.go:952: ONLY .worktree/prep-<this-issue's-slug>.
		fact.Mine = fact.Status == "preparing" && mainRoot != "" && it.Slug != "" &&
			guardutil.IsDir(filepath.Join(mainRoot, ".worktree", "prep-"+it.Slug))

		if fact.Raft == "" {
			if fact.Status == "new" && (r.profile == nil || r.profile.ReviewRounds != 0) {
				fact.DraftBlock = it.DraftBlock
			}
			if fact.Status == "prepared" && fact.DesignReady {
				v := deliveryutil.CheckSingleReady(ctx, env.RepoRoot, env.Environ, it.ID, r.names, r.read, deliveryutil.SingleReadyOpts{
					OnMembers:       fact.Deps,
					PreCodeKnown:    true,
					PreCodeOff:      preCodeOff,
					EffectiveStatus: fact.Status,
					GroupedByKnown:  true,
					GroupedBy:       it.GroupedBy,
				})
				fact.ReadyWhy, fact.GroupedBy, fact.DesignReviewed = v.Why, v.GroupedBy, v.Reviewed
				fact.Light = v.Why == "" && v.Light
				fact.LightWhy = cmp.Or(v.LightWhy, v.Why)
			} else {
				fact.LightWhy = fmt.Sprintf("its risk is %s, or it is not prepared and designed", cmp.Or(level, "bad"))
			}
		}
		if a.state == "backlog" && it.HasRework {
			fact.ReworkOpen = r.reworkOpen(it.ID, a, r.docs[a.path], fact)
		}
		if it.HasQuestions {
			qText, _, _ := r.read(a.dir + "/questions.md")
			if questions.IsUnanswered(qText) {
				fact.Questions = true
				fact.QuestionsPath = a.dir + "/questions.md"
			}
		}
		if !fact.Questions && a.state != "done" && mainRoot != "" {
			if qPath := firstUnansweredDispatchQuestion(mainRoot, it.ID); qPath != "" {
				fact.Questions = true
				fact.QuestionsPath = qPath
			}
		}
		in.Issues = append(in.Issues, fact)
	}

	// Compute BlockOn for prepared backlog rafts with unmet deps and activeApprovals for active rafts.
	for i := range in.Rafts {
		fact := &in.Rafts[i]
		if fact.Where == "backlog" && fact.Status == "prepared" && !fact.DepsMet && deepRafts[fact.ID] {
			if bases, _ := basesFor(*fact, in.Rafts, in.Issues); len(bases) > 0 {
				var union []string
				for _, bID := range bases {
					if b := find(in.Rafts, bID); b != nil {
						union = append(union, b.Issues...)
					}
				}
				why := r.blockFor(fact.ID, union)
				fact.BlockOn = &why
			}
		}
		if fact.Where == "active" {
			r.activeApprovals(fact)
		}
	}

	in.ClaimOf = r.rememberedRaft
	in.KeeperProblem = r.keeperProblem
	if hasActive {
		if err := applyStackHolds(ctx, env, &in); err != nil {
			return Input{}, false
		}
	}
	applyBudgetBlocks(ctx, env, &in)
	loadPlans(ctx, env, r.reg, &in)
	return in, true
}
