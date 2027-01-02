package dispatch

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	disp "znile/internal/dispatch"
	"znile/internal/fsx"
)

const (
	// AttemptsFile is the log of a run folder's attempts with their times, beside its state.json.
	AttemptsFile = disp.AttemptsFile
	// SinceFile, in the dispatch home, holds the moment this machine began logging every attempt.
	SinceFile = disp.SinceFile

	attemptsHeader = "step\toutcome\tstarted\tended\tquestions"
	timeLayout     = "2006-01-02T15:04:05Z"
)

// AttemptTime is one row of an attempts.tsv: an attempt's step, outcome, start and end, and whether it left questions.md.
type AttemptTime = disp.AttemptTime

// ParseAttemptTimes reads the text of an attempts.tsv; a header, field, time or flag out of shape is an error naming the line.
func ParseAttemptTimes(text string) ([]AttemptTime, error) {
	return disp.ParseAttemptTimes(text)
}

// ReadAttemptTimes reads dir's attempts.tsv; a folder without one has none.
func ReadAttemptTimes(dir string) ([]AttemptTime, error) {
	return disp.ReadAttemptTimes(dir)
}

// LoggedSince reads home's since marker: false when this machine has not logged an attempt yet.
func LoggedSince(home string) (time.Time, bool, error) {
	return disp.LoggedSince(home)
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
