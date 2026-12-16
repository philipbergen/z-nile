package main

import "testing"

var (
	waveD2Guarded = [][]string{{"dispatch"}, {"dispatch", "status", "c0001"}}
	waveD2Free    = [][]string{{"local-limit", "--nope"}, {"watch-trace", "--nope"}}
)

func TestWaveD2(t *testing.T) {
	t.Parallel()
	checkNative(t, setupWaveCRepo(t), []portedCall{
		{[]string{"dispatch"}, 1, "usage: ./zn dispatch <id>"},
		{[]string{"dispatch", "vet"}, 1, "dispatch vet is gone"},
		{[]string{"local-limit", "--nope"}, 2, "unknown argument: --nope"},
		{[]string{"watch-trace", "--nope"}, 2, "unknown argument: --nope"},
	})
}

func TestWaveD2GuardRepoRoot(t *testing.T) {
	t.Parallel()
	checkRepoGuard(t, waveD2Guarded, false)
	checkRepoGuard(t, waveD2Free, true)
}

func TestWaveD2HostRefusal(t *testing.T) {
	t.Parallel()
	checkHostRefusal(t, []string{"dispatch", "local-limit", "watch-trace"})
}

func TestWaveD2PureGoNoPayloadExtract(t *testing.T) {
	t.Parallel()
	repo := setupWaveCRepo(t)
	checkExtracts(t, repo, append([][]string{{"local-limit", "--nope"}}, waveD2Guarded...), false)
	checkExtracts(t, repo, [][]string{{"watch-trace", "--nope"}}, true)
}
