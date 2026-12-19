package dispatch

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"znile/internal/fsx"
)

const (
	// AttemptsFile is the log of a run folder's attempts with their times, beside its state.json.
	AttemptsFile = "attempts.tsv"
	// SinceFile, in the dispatch home, holds the moment this machine began logging every attempt.
	SinceFile = "attempts-since"

	attemptsHeader = "step\toutcome\tstarted\tended\tquestions"
	timeLayout     = "2006-01-02T15:04:05Z"
)

// AttemptTime is one row of an attempts.tsv: an attempt's step, outcome, start and end, and whether it left questions.md.
type AttemptTime struct {
	Step      string
	Outcome   string
	Started   time.Time
	Ended     time.Time
	Questions bool
}

// ParseAttemptTimes reads the text of an attempts.tsv; a header, field, time or flag out of shape is an error naming the line.
func ParseAttemptTimes(text string) ([]AttemptTime, error) {
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	if len(lines) == 0 || lines[0] != attemptsHeader {
		return nil, errors.New("line 1 is not the header " + strings.ReplaceAll(attemptsHeader, "\t", " "))
	}
	out := make([]AttemptTime, 0, len(lines)-1)
	for i, line := range lines[1:] {
		n := i + 2
		f := strings.Split(line, "\t")
		if len(f) != 5 {
			return nil, fmt.Errorf("line %d has %d fields, not 5", n, len(f))
		}
		if f[0] == "" || f[1] == "" {
			return nil, fmt.Errorf("line %d has no step or no outcome", n)
		}
		started, err1 := time.Parse(timeLayout, f[2])
		ended, err2 := time.Parse(timeLayout, f[3])
		if err1 != nil || err2 != nil || f[2] != started.Format(timeLayout) || f[3] != ended.Format(timeLayout) {
			return nil, fmt.Errorf("line %d: started and ended must be UTC times as 2006-01-02T15:04:05Z", n)
		}
		if ended.Before(started) {
			return nil, fmt.Errorf("line %d ends before it starts", n)
		}
		if f[4] != "yes" && f[4] != "no" {
			return nil, fmt.Errorf("line %d: questions must be yes or no, not %q", n, f[4])
		}
		out = append(out, AttemptTime{Step: f[0], Outcome: f[1], Started: started, Ended: ended, Questions: f[4] == "yes"})
	}
	return out, nil
}

// ReadAttemptTimes reads dir's attempts.tsv; a folder without one has none.
func ReadAttemptTimes(dir string) ([]AttemptTime, error) {
	raw, err := os.ReadFile(filepath.Join(dir, AttemptsFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out, err := ParseAttemptTimes(string(raw))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Join(dir, AttemptsFile), err)
	}
	return out, nil
}

// LoggedSince reads home's since marker: false when this machine has not logged an attempt yet.
func LoggedSince(home string) (time.Time, bool, error) {
	path := filepath.Join(home, SinceFile)
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, err
	}
	text := strings.TrimSuffix(string(raw), "\n")
	at, perr := time.Parse(timeLayout, text)
	if perr != nil || at.Format(timeLayout) != text {
		return time.Time{}, false, fmt.Errorf("%s does not hold one UTC time as 2006-01-02T15:04:05Z", path)
	}
	return at, true, nil
}

// logAttempt appends a to dir's attempts.tsv, by rename, and writes home's since marker first when it has none.
func (d *dispatcher) logAttempt(dir string, a Attempt, started, ended time.Time) {
	if _, ok, err := LoggedSince(d.home); err == nil && !ok {
		if err := os.MkdirAll(d.home, 0o755); err != nil {
			d.warn("dispatch: the attempts-since marker could not be written: %v", err)
		} else if err := fsx.ReplaceFile(filepath.Join(d.home, SinceFile), []byte(started.UTC().Truncate(time.Second).Format(timeLayout)+"\n"), 0o644); err != nil {
			d.warn("dispatch: the attempts-since marker could not be written: %v", err)
		}
	}
	path := filepath.Join(dir, AttemptsFile)
	text := attemptsHeader + "\n"
	if raw, err := os.ReadFile(path); err == nil {
		text = string(raw)
	}
	q := "no"
	if fsxIsFile(filepath.Join(dir, questionsFile)) {
		q = "yes"
	}
	text += fmt.Sprintf("%s\t%s\t%s\t%s\t%s\n", a.Step, a.Outcome, started.UTC().Truncate(time.Second).Format(timeLayout),
		ended.UTC().Truncate(time.Second).Format(timeLayout), q)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		d.warn("dispatch: the attempt's times could not be logged: %v", err)
		return
	}
	if err := fsx.ReplaceFile(path, []byte(text), 0o644); err != nil {
		d.warn("dispatch: the attempt's times could not be logged: %v", err)
	}
}

func fsxIsFile(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.Mode().IsRegular()
}
