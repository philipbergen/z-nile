// Package statebus implements the refs/zn/state/* operational state bus off refs/heads/main.
package statebus

import (
	"fmt"
	"strings"
)

// RefPrefix is the local git ref namespace for operational state bus channels.
const RefPrefix = "refs/zn/state/"

// RemoteRefPrefix is the local remote-tracking namespace for fetched state bus channels.
const RemoteRefPrefix = "refs/zn/remote/"

// SpendHeader is the canonical 12-column header line for spend channel TSV blobs.
const SpendHeader = "when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured"

// ProfileSpendHeader is the 13-column header line used when any row carries work_profile.
const ProfileSpendHeader = SpendHeader + "\twork_profile"

// BudgetHeader is the canonical 10-column header line for budget channel TSV blobs.
const BudgetHeader = "when\ttributary\tperiod\trun_id\titem_id\tphase\tmodel\tcost_usd\ttokens\toutcome"

// Channel identifies one operational state bus channel under refs/zn/state/.
type Channel string

const (
	// ChannelStatus stores operational status stamps and unblocked events per item.
	ChannelStatus Channel = "status"
	// ChannelClaims stores per-host active worker claims.
	ChannelClaims Channel = "claims"
	// ChannelHeartbeats stores per-host active worker heartbeats.
	ChannelHeartbeats Channel = "heartbeats"
	// ChannelSpend stores append-only per-item per-writer spend TSV blobs.
	ChannelSpend Channel = "spend"
	// ChannelBudget stores append-only per-tributary per-writer metered USD spend TSV blobs.
	ChannelBudget Channel = "budget"
	// ChannelStackHold stores operational optimistic stack-hold records per raft.
	ChannelStackHold Channel = "stack-hold"
)

// AllChannels returns all operational state bus channels in canonical order.
func AllChannels() []Channel {
	return []Channel{ChannelStatus, ChannelClaims, ChannelHeartbeats, ChannelSpend, ChannelBudget, ChannelStackHold}
}

// ValidChannel reports whether ch is one of the operational state bus channels.
func ValidChannel(ch Channel) bool {
	switch ch {
	case ChannelStatus, ChannelClaims, ChannelHeartbeats, ChannelSpend, ChannelBudget, ChannelStackHold:
		return true
	default:
		return false
	}
}

// LocalRef returns the full local ref name (refs/zn/state/<channel>) for ch.
func LocalRef(ch Channel) (string, error) {
	if !ValidChannel(ch) {
		return "", fmt.Errorf("unknown statebus channel %q", ch)
	}
	return RefPrefix + string(ch), nil
}

// RemoteRef returns the full remote-tracking ref name (refs/zn/remote/<remote>/state/<channel>) for remote and ch.
func RemoteRef(remote string, ch Channel) (string, error) {
	if !ValidChannel(ch) {
		return "", fmt.Errorf("unknown statebus channel %q", ch)
	}
	if remote == "" {
		remote = "origin"
	}
	if strings.ContainsAny(remote, "/ \t\r\n") || remote == "." || remote == ".." {
		return "", fmt.Errorf("invalid remote name %q", remote)
	}
	return RemoteRefPrefix + remote + "/state/" + string(ch), nil
}

// ParseChannelRef extracts the Channel from a full local state bus ref name.
func ParseChannelRef(ref string) (Channel, bool) {
	name, ok := strings.CutPrefix(ref, RefPrefix)
	if !ok {
		return "", false
	}
	ch := Channel(name)
	if !ValidChannel(ch) {
		return "", false
	}
	return ch, true
}

// UnblockedEvent records one give-back ("status <id> new") event for provenance reporting.
type UnblockedEvent struct {
	When  string `json:"when"`
	Actor string `json:"actor"`
}

// StatusRecord represents one item's operational status overlay on refs/zn/state/status.
type StatusRecord struct {
	Version     int              `json:"version"`
	ID          string           `json:"id"`
	State       string           `json:"state"`
	Stamp       string           `json:"stamp"`
	BaseDocBlob string           `json:"base_doc_blob"`
	UpdatedAt   float64          `json:"updated_at"`
	Actor       string           `json:"actor"`
	Via         string           `json:"via"`
	Unblocked   []UnblockedEvent `json:"unblocked,omitempty"`
}

// ClaimEntry represents one active claim published by a host on refs/zn/state/claims.
type ClaimEntry struct {
	Unit      string  `json:"unit"`
	Activity  string  `json:"activity"`
	Action    string  `json:"action,omitempty"`
	Step      string  `json:"step,omitempty"`
	Worker    string  `json:"worker"`
	Since     float64 `json:"since"`
	Raft      string  `json:"raft,omitempty"`
	Project   string  `json:"project,omitempty"`
	Tributary string  `json:"tributary,omitempty"`
	Risk      string  `json:"risk,omitempty"`
	Model     string  `json:"model,omitempty"`
}

// HostClaims represents all active claims published by one host on refs/zn/state/claims.
type HostClaims struct {
	Version   int          `json:"version"`
	Host      string       `json:"host"`
	Seq       int64        `json:"seq"`
	UpdatedAt float64      `json:"updated_at"`
	Claims    []ClaimEntry `json:"claims"`
}

// WorkerEntry represents one worker heartbeat published by a host on refs/zn/state/heartbeats.
type WorkerEntry struct {
	ID      string   `json:"id"`
	CLI     string   `json:"cli"`
	Model   string   `json:"model,omitempty"`
	Account string   `json:"account,omitempty"`
	Mode    string   `json:"mode,omitempty"`
	State   string   `json:"state"`
	Started float64  `json:"started"`
	Heard   float64  `json:"heard"`
	Can     []string `json:"can"`
}

// HostHeartbeats represents all worker heartbeats published by one host on refs/zn/state/heartbeats.
type HostHeartbeats struct {
	Version   int           `json:"version"`
	Host      string        `json:"host"`
	Seq       int64         `json:"seq"`
	UpdatedAt float64       `json:"updated_at"`
	Workers   []WorkerEntry `json:"workers"`
}

// StackHoldRecord represents one raft's operational stack-hold overlay on refs/zn/state/stack-hold.
type StackHoldRecord struct {
	Version   int    `json:"version"`
	Raft      string `json:"raft"`
	RootRaft  string `json:"root_raft"`
	Cause     string `json:"cause"`
	Detail    string `json:"detail"`
	BaseSHA   string `json:"base_sha,omitempty"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
	Actor     string `json:"actor,omitempty"`
}

// SyncResult describes the outcome of synchronizing one state bus channel with a remote.
type SyncResult struct {
	Channel      Channel
	LocalBefore  string
	LocalAfter   string
	RemoteBefore string
	RemoteAfter  string
	Pushed       bool
	Changed      bool
}

// Bus reads, mutates, and synchronizes refs/zn/state/* channels in a git repository without touching working files or main.
type Bus struct {
	RepoRoot    string
	Remote      string
	Env         []string
	BrokerDir   string
	BrokerToken string
	AuthorName  string
	AuthorEmail string
}
