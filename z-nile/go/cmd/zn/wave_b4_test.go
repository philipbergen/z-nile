package main

import "testing"

var (
	waveB4Guarded = [][]string{{"renumber"}, {"compact"}, {"remap"}, {"migrate", "extra"}}
	waveB4Board   = []string{"board", "--open", "-O"}
)

func TestWaveB4(t *testing.T) {
	t.Parallel()
	checkNative(t, setupWaveCRepo(t), []portedCall{
		{[]string{"renumber"}, 1, "usage: renumber <old>"},
		{[]string{"migrate"}, 0, ""},
		{waveB4Board, 1, "contradict"},
	})
	checkNative(t, waveB3Remote(t), []portedCall{
		{[]string{"compact"}, 1, "compact must run inside a worktree"},
		{[]string{"remap"}, 1, "remap must run inside a worktree"},
	})
}

func TestWaveB4GuardRepoRoot(t *testing.T) {
	t.Parallel()
	checkRepoGuard(t, waveB4Guarded, false)
	checkRepoGuard(t, [][]string{waveB4Board}, true)
}

func TestWaveB4HostRefusal(t *testing.T) {
	t.Parallel()
	checkHostRefusal(t, []string{"renumber", "compact", "remap", "migrate", "board"})
}

func TestWaveB4PureGoNoPayloadExtract(t *testing.T) {
	t.Parallel()
	checkExtracts(t, setupWaveCRepo(t), append([][]string{waveB4Board}, waveB4Guarded...), false)
}
