package deliveryutil

import (
	"errors"
	"slices"
	"testing"

	"znile/internal/projects"
	"znile/internal/watchmap"
)

// The proof blast radius follows the mounts both ways, and is the whole repository when they could not be read (c0648 R7).
func TestBlastPathsFollowMounts(t *testing.T) {
	t.Parallel()
	reg := projects.Registry{Projects: []projects.Project{
		{Name: "pickman", Home: "pickman", Root: ".trackers/pickman"}, {Name: "portal", Home: "portal", Root: ".trackers/portal"},
	}}
	mounts := []watchmap.Mount{{Mounter: "portal", Home: "portal", File: "games.project.json", Mounted: "pickman", Folder: "pickman/src/shared"}}
	for raft, other := range map[string]string{"pickman": "portal", "portal": "pickman"} {
		if got := BlastPaths(raft, reg, nil, mounts, true); !slices.Contains(got, other) {
			t.Errorf("%s with the mount: %v lacks %s", raft, got, other)
		}
		if got := BlastPaths(raft, reg, nil, nil, true); slices.Contains(got, other) {
			t.Errorf("%s without a mount: %v holds %s", raft, got, other)
		}
		if got, whole := BlastPaths(raft, reg, nil, nil, false), BlastPaths("z-nile", reg, nil, nil, true); !slices.Equal(got, whole) {
			t.Errorf("%s with unread mounts: %v, not the whole repository %v", raft, got, whole)
		}
	}
}

// A place that does not read makes the static run every project (c0648 R4).
func TestStaticProjectsUnreadablePlace(t *testing.T) {
	t.Parallel()
	r := watchmap.Reader{
		IsDir:   func(string) bool { return false },
		IsFile:  func(string) bool { return false },
		ReadDir: func(string) ([]string, error) { return nil, errors.New("git failed") },
	}
	reg := projects.Registry{Projects: []projects.Project{{Name: "portal", Home: "portal", Root: ".trackers/portal"}}}
	if got, all := StaticProjects(r, reg, []string{"README.md"}); !all {
		t.Fatalf("static projects %v, not all", got)
	}
}
