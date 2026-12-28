package web

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"syscall"
)

const maxQueueBytes = 4 << 20

// QueueNextPick is one ranked next action served by GET /api/queue.
type QueueNextPick struct {
	Rank     int    `json:"rank"`
	Unit     string `json:"unit"`
	Ticket   string `json:"ticket,omitempty"`
	Activity string `json:"activity"`
	Why      string `json:"why"`
}

// QueueSkip is one skipped open raft or backlog issue served by GET /api/queue.
type QueueSkip struct {
	Unit     string `json:"unit"`
	Category string `json:"category"`
	Why      string `json:"why"`
}

// QueueClaimRecord is one live, active, or preparing claim served by GET /api/queue.
type QueueClaimRecord struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	State      string `json:"state"`
	Releasable bool   `json:"releasable"`
	Worker     string `json:"worker"`
	AgeSec     int64  `json:"age_sec"`
	Why        string `json:"why"`
}

// QueueFacts is the validated version-1 snapshot served by GET /api/queue.
type QueueFacts struct {
	Version   int                    `json:"version"`
	At        int64                  `json:"at"`
	Commit    string                 `json:"commit"`
	NextPicks list[QueueNextPick]    `json:"next_picks"`
	Skipped   list[QueueSkip]        `json:"skipped"`
	Claims    list[QueueClaimRecord] `json:"claims"`
}

// QueueView is the JSON envelope returned by GET /api/queue without exposing filesystem paths.
type QueueView struct {
	State string      `json:"state"` // ok, absent or unreadable
	Why   string      `json:"why,omitempty"`
	Facts *QueueFacts `json:"facts"`
}

const absentQueueWhy = "No queue facts have been written yet. Run zn board -O in a terminal; this page updates by itself."

func unreadableQueue(why string) QueueView {
	return QueueView{State: "unreadable", Why: why}
}

func (h *Handler) readQueue() (QueueView, string) {
	if h.QueuePath == "" {
		return QueueView{State: "absent", Why: absentQueueWhy}, ""
	}
	if _, err := os.Lstat(h.QueuePath); os.IsNotExist(err) {
		return QueueView{State: "absent", Why: absentQueueWhy}, ""
	}
	f, err := os.OpenFile(h.QueuePath, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return unreadableQueue("the queue facts file cannot be opened (a link or no permission); run zn board -O again"), ""
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return unreadableQueue("the queue facts are not a regular file; run zn board -O again"), ""
	}
	if st.Size() > maxQueueBytes {
		return unreadableQueue(fmt.Sprintf("the queue facts exceed %d MiB; run zn board -O again", maxQueueBytes>>20)), ""
	}
	b, err := io.ReadAll(io.LimitReader(f, maxQueueBytes+1))
	if err != nil || len(b) > maxQueueBytes {
		return unreadableQueue("the queue facts cannot be read; run zn board -O again"), ""
	}
	var fs QueueFacts
	dec := json.NewDecoder(io.NopCloser(bytesReader(b)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&fs); err != nil {
		return unreadableQueue("the queue facts are not valid JSON or have unexpected fields; run zn board -O again"), ""
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return unreadableQueue("the queue facts contain trailing data; run zn board -O again"), ""
	}
	if fs.Version != 1 {
		return unreadableQueue(fmt.Sprintf("the queue facts are version %d and this daemon reads version 1", fs.Version)), ""
	}
	if fs.NextPicks == nil {
		fs.NextPicks = list[QueueNextPick]{}
	}
	if fs.Skipped == nil {
		fs.Skipped = list[QueueSkip]{}
	}
	if fs.Claims == nil {
		fs.Claims = list[QueueClaimRecord]{}
	}
	return QueueView{State: "ok", Facts: &fs}, tagOf(b)
}

// queue answers GET /api/queue with ETag/304 support and zero filesystem path leaks.
func (h *Handler) queue(w http.ResponseWriter, r *http.Request) {
	view, tag := h.readQueue()
	serveFacts(w, r, view, tag)
}
