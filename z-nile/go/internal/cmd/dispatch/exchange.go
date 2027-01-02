package dispatch

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"znile/internal/cmd/stateutil"
	"znile/internal/dispatch"
	"znile/internal/escalation"
	"znile/internal/fsx"
	"znile/internal/store"
)

const exchangeDirName = "exchange"

var createdIssueRe = regexp.MustCompile(`^[^/]+(?:/[^/]+)*/issues/([fdc][0-9]{4})/([fdc][0-9]{4})\.md$`)

func sha256String(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func isLink(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode()&os.ModeSymlink != 0
}

func isRegularFile(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode().IsRegular()
}

func pathExists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func exchangeDir(dir string) string {
	return filepath.Join(dir, exchangeDirName)
}

func forgetHint(id string) string {
	if id == "" {
		id = "new"
	}
	return fmt.Sprintf("zn dispatch retry %s --forget-exchange", id)
}

func freeName(dir, stem, ext string) string {
	for n := 1; ; n++ {
		name := fmt.Sprintf("%s-%d%s", stem, n, ext)
		_, err := os.Lstat(filepath.Join(dir, name))
		if errors.Is(err, os.ErrNotExist) {
			return filepath.Join(dir, name)
		}
	}
}

func freeDir(parent, prefix string) string {
	cand := filepath.Join(parent, prefix)
	if _, err := os.Lstat(cand); errors.Is(err, os.ErrNotExist) {
		return cand
	}
	for n := 2; ; n++ {
		cand = filepath.Join(parent, fmt.Sprintf("%s-%d", prefix, n))
		if _, err := os.Lstat(cand); errors.Is(err, os.ErrNotExist) {
			return cand
		}
	}
}

func (d *dispatcher) exchangeRead(st *State) ([]dispatch.ExchangeEntry, map[string]string, error) {
	exDir := exchangeDir(st.Dir)
	hint := forgetHint(st.ID)
	info, err := os.Lstat(exDir)
	if errors.Is(err, os.ErrNotExist) {
		if len(st.Sealed) > 0 {
			diff := dispatch.ExchangeDiff(st.Sealed, map[string]string{})
			return nil, nil, fmt.Errorf("exchange %s is tampered (%s); run %s", exDir, diff, hint)
		}
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("cannot stat exchange %s: %w; run %s", exDir, err, hint)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, nil, fmt.Errorf("exchange %s is a symlink (refused); run %s", exDir, hint)
	}
	if !info.IsDir() {
		return nil, nil, fmt.Errorf("exchange %s is not a directory (refused); run %s", exDir, hint)
	}
	dirEntries, err := os.ReadDir(exDir)
	if err != nil {
		return nil, nil, fmt.Errorf("cannot read exchange %s: %w; run %s", exDir, err, hint)
	}
	names := make([]string, 0, len(dirEntries))
	texts := make(map[string]string, len(dirEntries))
	for _, e := range dirEntries {
		name := e.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		full := filepath.Join(exDir, name)
		if !isRegularFile(full) {
			return nil, nil, fmt.Errorf("exchange file %s is not a regular file (symlink or special file refused); run %s", name, hint)
		}
		raw, rerr := os.ReadFile(full)
		if rerr != nil {
			return nil, nil, fmt.Errorf("cannot read exchange file %s: %w; run %s", name, rerr, hint)
		}
		names = append(names, name)
		texts[name] = string(raw)
	}
	ordered, err := dispatch.OrderExchangeNames(names)
	if err != nil {
		return nil, nil, fmt.Errorf("%s; run %s", err, hint)
	}
	if len(st.Sealed) > 0 || len(texts) > 0 {
		sealedFiltered := make(map[string]string, len(st.Sealed))
		for k, v := range st.Sealed {
			if !strings.HasPrefix(k, ".") {
				sealedFiltered[k] = v
			}
		}
		if diff := dispatch.ExchangeDiff(sealedFiltered, texts); diff != "" {
			return nil, nil, fmt.Errorf("exchange %s failed seal check (%s); run %s", exDir, diff, hint)
		}
	}
	entries := make([]dispatch.ExchangeEntry, 0, len(ordered))
	for _, name := range ordered {
		ent, perr := dispatch.ParseExchangeEntry(name, texts[name])
		if perr != nil {
			return nil, nil, fmt.Errorf("%s; run %s", perr, hint)
		}
		entries = append(entries, ent)
	}
	return entries, texts, nil
}

func (d *dispatcher) exchangeReadParent(parentDir string) (*dispatch.ExchangeInfo, error) {
	if parentDir == "" {
		return nil, nil
	}
	pst := loadAt("", parentDir)
	entries, _, err := d.exchangeRead(pst)
	if err != nil {
		return nil, err
	}
	if len(entries) == 0 {
		return nil, nil
	}
	files := make([]string, 0, len(entries))
	for _, e := range entries {
		name, _ := dispatch.ExchangeName(e.N, e.Kind)
		files = append(files, name)
	}
	return &dispatch.ExchangeInfo{Dir: exchangeDir(parentDir), Files: files}, nil
}

func exchangeInfoFrom(st *State, entries []dispatch.ExchangeEntry, currentStep string) *dispatch.ExchangeInfo {
	if len(entries) == 0 {
		return nil
	}
	files := make([]string, 0, len(entries))
	lastStep := ""
	for _, e := range entries {
		name, _ := dispatch.ExchangeName(e.N, e.Kind)
		files = append(files, name)
		if e.Kind == "question" {
			lastStep = e.Step
		}
	}
	replyKind := ""
	if last := entries[len(entries)-1]; last.Kind == "answer" {
		switch last.Body {
		case dispatch.ExchangeNoReply:
			replyKind = "no-reply"
		case dispatch.ExchangeWithdrawn:
			replyKind = "withdrawn"
		case dispatch.ExchangeUnknownReply:
			replyKind = "unknown-reply"
		}
	}
	return &dispatch.ExchangeInfo{
		Dir:       exchangeDir(st.Dir),
		Files:     files,
		AskStep:   currentStep,
		LastStep:  lastStep,
		ReplyKind: replyKind,
	}
}

func (d *dispatcher) exchangeAddWith(st *State, kind, body, step, answering string) (string, error) {
	entries, texts, err := d.exchangeRead(st)
	if err != nil {
		return "", err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		n, _ := dispatch.ExchangeName(e.N, e.Kind)
		names = append(names, n)
	}
	next, err := dispatch.NextExchangeNumber(names, kind)
	if err != nil {
		return "", err
	}
	name, err := dispatch.ExchangeName(next, kind)
	if err != nil {
		return "", err
	}
	rendered, err := dispatch.RenderExchange(kind, d.stamp(), step, body)
	if err != nil {
		return "", err
	}
	exDir := exchangeDir(st.Dir)
	if err := os.MkdirAll(exDir, 0o755); err != nil {
		return "", err
	}
	if err := fsx.ReplaceFile(filepath.Join(exDir, name), []byte(rendered), 0o644); err != nil {
		return "", err
	}
	if texts == nil {
		texts = map[string]string{}
	}
	texts[name] = rendered
	st.Sealed = dispatch.SealExchange(texts)
	if answering != "" {
		st.Answering = answering
	}
	if err := save(st); err != nil {
		return "", err
	}
	return name, nil
}

func (d *dispatcher) exchangeAdd(st *State, kind, body, step string) (string, error) {
	return d.exchangeAddWith(st, kind, body, step, "")
}

func setAsideQuestions(dir, stem string) (string, error) {
	qPath := filepath.Join(dir, questionsFile)
	dst := freeName(dir, stem, ".md")
	if err := os.Rename(qPath, dst); err != nil {
		return "", err
	}
	return dst, nil
}

func (d *dispatcher) setAsideExchange(st *State, prefix string) (string, error) {
	exDir := exchangeDir(st.Dir)
	dst := ""
	if pathExists(exDir) {
		dst = freeDir(st.Dir, prefix)
		if err := os.Rename(exDir, dst); err != nil {
			return "", err
		}
	}
	st.Sealed = nil
	if err := save(st); err != nil {
		return "", err
	}
	return dst, nil
}

func (d *dispatcher) issuesAddedBy(pushes []PushIntent) ([]string, string) {
	if len(pushes) == 0 {
		return nil, ""
	}
	fresh, err := d.freshMain()
	if err != nil || fresh == "" {
		return nil, "could not fetch origin/main to check pushed issues"
	}
	seen := map[string]bool{}
	var ids []string
	for _, p := range pushes {
		if !fullSHA.MatchString(p.Base) || !fullSHA.MatchString(p.SHA) {
			return nil, fmt.Sprintf("invalid push intent %s..%s", p.Base, p.SHA)
		}
		if _, _, ok := d.gitRaw(d.main, "merge-base", "--is-ancestor", p.SHA, fresh); !ok {
			continue
		}
		out, stderr, ok := d.gitRaw(d.main, "diff", "--no-renames", "--diff-filter=A", "--name-only", p.Base+".."+p.SHA)
		if !ok {
			return nil, fmt.Sprintf("could not diff push %s..%s: %s", p.Base, p.SHA, strings.TrimSpace(stderr))
		}
		for _, line := range strings.Split(out, "\n") {
			line = strings.TrimSpace(line)
			m := createdIssueRe.FindStringSubmatch(line)
			if m != nil && m[1] == m[2] && !seen[m[1]] {
				seen[m[1]] = true
				ids = append(ids, m[1])
			}
		}
	}
	slices.Sort(ids)
	return ids, ""
}

func (d *dispatcher) joinAndMoveExchange(slotSt *State, newID, newDir string) error {
	slotEntries, slotTexts, err := d.exchangeRead(slotSt)
	if err != nil {
		return err
	}
	targetSt := loadAt(newID, newDir)
	targetEntries, targetTexts, err := d.exchangeRead(targetSt)
	if err != nil {
		return err
	}
	if len(slotEntries) == 0 {
		return nil
	}
	if len(targetEntries) == 0 {
		if pathExists(exchangeDir(slotSt.Dir)) {
			if err := os.MkdirAll(newDir, 0o755); err != nil {
				return err
			}
			if err := os.Rename(exchangeDir(slotSt.Dir), exchangeDir(newDir)); err != nil {
				return err
			}
		}
		targetSt.Sealed = dispatch.SealExchange(slotTexts)
		return save(targetSt)
	}
	// Build joined exchange in a temporary sibling folder before swapping.
	joinedDir := freeDir(newDir, "exchange-joined")
	if err := os.MkdirAll(joinedDir, 0o755); err != nil {
		return err
	}
	joinedTexts := make(map[string]string, len(slotEntries)+len(targetEntries))
	orderedNames := make([]string, 0, len(slotEntries)+len(targetEntries))
	n := 1
	writeJoined := func(e dispatch.ExchangeEntry) error {
		if n > dispatch.ExchangeMaxMessages {
			return fmt.Errorf("joined exchange exceeds %d messages", dispatch.ExchangeMaxMessages)
		}
		name, err := dispatch.ExchangeName(n, e.Kind)
		if err != nil {
			return err
		}
		raw, err := dispatch.RenderExchange(e.Kind, e.Date, e.Step, e.Body)
		if err != nil {
			return err
		}
		if err := fsx.ReplaceFile(filepath.Join(joinedDir, name), []byte(raw), 0o644); err != nil {
			return err
		}
		joinedTexts[name] = raw
		orderedNames = append(orderedNames, name)
		n++
		return nil
	}
	for _, e := range slotEntries {
		if err := writeJoined(e); err != nil {
			_ = os.RemoveAll(joinedDir)
			return err
		}
	}
	for _, e := range targetEntries {
		if err := writeJoined(e); err != nil {
			_ = os.RemoveAll(joinedDir)
			return err
		}
	}
	if _, err := dispatch.OrderExchangeNames(orderedNames); err != nil {
		_ = os.RemoveAll(joinedDir)
		return err
	}
	_ = targetTexts
	beforeDir := freeDir(newDir, "exchange-before-adoption")
	if err := os.Rename(exchangeDir(newDir), beforeDir); err != nil {
		_ = os.RemoveAll(joinedDir)
		return err
	}
	if err := os.Rename(joinedDir, exchangeDir(newDir)); err != nil {
		_ = os.Rename(beforeDir, exchangeDir(newDir))
		return err
	}
	targetSt.Sealed = dispatch.SealExchange(joinedTexts)
	if err := save(targetSt); err != nil {
		return err
	}
	intoDir := freeDir(slotSt.Dir, "exchange-joined-into-"+newID)
	if err := os.Rename(exchangeDir(slotSt.Dir), intoDir); err != nil {
		return err
	}
	return nil
}

func (d *dispatcher) finishCapture(slotSt *State, newID string, opts options) (int, error) {
	newDir := filepath.Join(d.home, newID)
	if refusal := d.lock(newDir); refusal != "" {
		return 0, fmt.Errorf("%s is being dispatched by another live zn dispatch (run zn dispatch retry new again when it ends)", newID)
	}
	defer d.unlock(newDir)
	if err := d.joinAndMoveExchange(slotSt, newID, newDir); err != nil {
		return 0, err
	}
	if pathExists(filepath.Join(slotSt.Dir, questionsFile)) {
		if _, err := setAsideQuestions(slotSt.Dir, "questions-refused"); err != nil {
			return 0, err
		}
	}
	slotSt.Outcome = dispatch.OutcomeOK
	slotSt.Detail = "captured as " + newID
	slotSt.Sealed = nil
	slotSt.Pushes = nil
	slotSt.Run = nil
	if err := save(slotSt); err != nil {
		return 0, err
	}
	if opts.answerSet {
		d.say("dispatch: note: ignoring --answer/--answer-file because %s was already captured", newID)
	}
	d.say("dispatch: captured as %s; run zn dispatch %s", newID, newID)
	return dispatch.ExitDone, nil
}

// handleStepQuestions validates, checks against z-ticket pushes, and records questions.md into the exchange.
// When handled is true, the caller must return code immediately.
func (d *dispatcher) handleStepQuestions(st *State, step, displayID string, pushesBefore int, nested bool) (int, bool, error) {
	qPath := filepath.Join(st.Dir, questionsFile)
	if !pathExists(qPath) {
		return 0, false, nil
	}
	if nested {
		if step != "z-ticket" {
			d.say("stop: nested step wrote %s; record those questions in %s and run zn block (do not retry the nested folder)", qPath, escalation.FileName)
		} else {
			d.say("stop: nested step wrote %s; copy those questions into your own $ZN_DISPATCH_DIR/questions.md (do not retry the nested folder)", qPath)
		}
		return dispatch.ExitUser, true, nil
	}
	if displayID == "" {
		displayID = "new"
	}
	failQuestion := func(why string) (int, bool, error) {
		_, _ = setAsideQuestions(st.Dir, "questions-refused")
		st.Outcome, st.Detail = outcomeFailed, why
		if serr := save(st); serr != nil {
			return 0, false, serr
		}
		d.say("dispatch: %s", why)
		return dispatch.ExitFailure, true, nil
	}
	if step != "z-ticket" {
		return failQuestion(fmt.Sprintf("%s left questions.md without blocking; record questions in %s and run zn block", step, escalation.FileName))
	}
	if isLink(qPath) {
		return failQuestion("questions.md is a symlink (refused)")
	}
	rawQ, rerr := os.ReadFile(qPath)
	if rerr != nil {
		return failQuestion(fmt.Sprintf("could not read questions.md: %v", rerr))
	}
	qText := string(rawQ)
	if why := dispatch.QuestionRefusal(qText); why != "" {
		return failQuestion(why)
	}
	if step == "z-ticket" {
		ids, why := d.issuesAddedBy(st.Pushes[pushesBefore:])
		if why != "" {
			d.say("stop: cannot tell whether z-idea pushed an issue (%s); leaving questions.md waiting", why)
			return dispatch.ExitUser, true, nil
		}
		if len(ids) > 0 {
			return failQuestion(fmt.Sprintf("z-idea pushed %s and also left questions.md; continue with zn dispatch retry new, zn dispatch %s, or zn dispatch retry new --forget-exchange", strings.Join(ids, ", "), ids[0]))
		}
	}
	if _, err := d.exchangeAdd(st, "question", qText, step); err != nil {
		return failQuestion(err.Error())
	}
	d.say("stop: needs the user: answer %s/questions.md, then zn dispatch retry %s", st.Dir, displayID)
	return dispatch.ExitUser, true, nil
}

func (d *dispatcher) readOriginEscalation(id string) (string, escalation.Note, bool) {
	o := d.itemOnMain(id)
	if o == nil {
		return "", escalation.Note{}, false
	}
	notePath := path.Dir(o.path) + "/" + escalation.FileName
	raw, _, ok := d.gitRaw(d.root, "show", "origin/main:"+notePath)
	if !ok {
		return "", escalation.Note{}, false
	}
	note, err := escalation.Parse(raw)
	if err != nil || note.Resolution == nil {
		return "", escalation.Note{}, false
	}
	return raw, note, true
}

func (d *dispatcher) hasUncarriedResolution(st *State, id string) bool {
	raw, note, ok := d.readOriginEscalation(id)
	if !ok || note.Resolution.Decision == "abort" {
		return false
	}
	return st.Carried != sha256String(raw)
}

func (d *dispatcher) resolvedDecision(id string) string {
	_, note, ok := d.readOriginEscalation(id)
	if !ok || note.Resolution == nil {
		return ""
	}
	return note.Resolution.Decision
}

func (d *dispatcher) filterRuledOpen(id string, open []string) []string {
	if len(open) == 0 || id == "" {
		return open
	}
	_, note, ok := d.readOriginEscalation(id)
	if !ok || note.Resolution == nil || note.Resolution.Decision == "abort" {
		return open
	}
	ruled := escalation.Rulings(note)
	if len(ruled) == 0 {
		return open
	}
	out := make([]string, 0, len(open))
	for _, oid := range open {
		if _, has := ruled[oid]; has {
			continue
		}
		out = append(out, oid)
	}
	return out
}

func (d *dispatcher) cleanupAfterBlock(st *State, id string, o *onMain) string {
	if store.IsRaftID(id) && o != nil {
		// Remove stale prompt.md and claim file in mainRoot outside the step's write-jail.
		dir := path.Dir(o.path)
		activeDir := dir
		if !strings.Contains(dir, "/rafts/active/") {
			activeDir = strings.Replace(dir, "/rafts/", "/rafts/active/", 1)
		}
		_ = os.Remove(filepath.Join(d.main, filepath.FromSlash(activeDir), "prompt.md"))
		stateutil.RemoveClaim(d.main, id)
	}
	d.zn(d.main, "sync")
	if pathExists(filepath.Join(st.Dir, questionsFile)) {
		if dst, err := setAsideQuestions(st.Dir, "questions-refused"); err == nil && dst != "" {
			return filepath.Base(dst)
		}
	}
	return ""
}

func (d *dispatcher) carryResolution(st *State, id string) error {
	if o := d.itemOnMain(id); o != nil && o.status == "blocked" {
		return nil
	}
	raw, note, ok := d.readOriginEscalation(id)
	if !ok || note.Resolution.Decision == "abort" {
		return nil
	}
	digest := sha256String(raw)
	if st.Carried == digest {
		return nil
	}
	if pathExists(filepath.Join(st.Dir, questionsFile)) {
		if _, err := setAsideQuestions(st.Dir, "questions-superseded"); err != nil {
			return err
		}
		entries, _, rerr := d.exchangeRead(st)
		if rerr == nil && len(entries) > 0 && entries[len(entries)-1].Kind == "question" {
			if _, err := d.exchangeAdd(st, "answer", escalation.Superseded, ""); err != nil {
				return err
			}
		}
	}
	q := escalation.Question(note)
	if q == "" {
		q = "Escalation resolved (" + note.Resolution.Decision + ")"
	}
	ans := escalation.AnswerText(*note.Resolution)
	if ans == "" {
		ans = "Decision: " + note.Resolution.Decision
	} else {
		ans = fmt.Sprintf("Decision: %s\n%s", note.Resolution.Decision, ans)
	}
	stepName := st.Step
	if stepName == "" {
		stepName = "resolve"
	}
	if _, err := d.exchangeAdd(st, "question", q, stepName); err != nil {
		return err
	}
	if _, err := d.exchangeAdd(st, "answer", ans, ""); err != nil {
		return err
	}
	if st.Outcome == dispatch.OutcomeOK {
		st.Outcome = ""
	}
	st.Carried = digest
	return save(st)
}
