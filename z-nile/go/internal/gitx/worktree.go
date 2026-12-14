package gitx

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// Worktree describes one entry from git worktree list --porcelain.
type Worktree struct {
	Path     string
	Head     string
	Branch   string
	Detached bool
	Bare     bool
	Prunable bool
}

// WorktreeAddOptions configures git worktree add.
type WorktreeAddOptions struct {
	Path         string
	Branch       string
	CreateBranch bool
	StartPoint   string
	Detach       bool
}

// ParseWorktreeList parses the output of git worktree list --porcelain into Worktree entries.
func ParseWorktreeList(porcelain string) []Worktree {
	out := make([]Worktree, 0)
	var cur *Worktree
	flush := func() {
		if cur != nil {
			out = append(out, *cur)
			cur = nil
		}
	}
	for _, rawLine := range strings.Split(porcelain, "\n") {
		line := strings.TrimRight(rawLine, "\r")
		if line == "" {
			flush()
			continue
		}
		switch {
		case strings.HasPrefix(line, "worktree "):
			flush()
			cur = &Worktree{Path: strings.TrimPrefix(line, "worktree ")}
		case cur == nil:
			continue
		case strings.HasPrefix(line, "HEAD "):
			cur.Head = strings.TrimPrefix(line, "HEAD ")
		case strings.HasPrefix(line, "branch "):
			ref := strings.TrimPrefix(line, "branch ")
			cur.Branch = strings.TrimPrefix(ref, "refs/heads/")
		case line == "detached":
			cur.Detached = true
		case line == "bare":
			cur.Bare = true
		case line == "prunable" || strings.HasPrefix(line, "prunable "):
			cur.Prunable = true
		}
	}
	flush()
	return out
}

// WorktreeList lists all git worktrees registered in dir.
func WorktreeList(ctx context.Context, dir string) ([]Worktree, error) {
	stdout, stderr, err := Run(ctx, dir, nil, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, fmt.Errorf("git worktree list: %s (%w)", strings.TrimSpace(stderr), err)
	}
	return ParseWorktreeList(stdout), nil
}

// WorktreeAdd creates a linked worktree according to opts.
func WorktreeAdd(ctx context.Context, dir string, opts WorktreeAddOptions) error {
	if opts.Path == "" {
		return errors.New("git worktree add: path is empty")
	}
	args := []string{"worktree", "add"}
	switch {
	case opts.Detach:
		args = append(args, "--detach", opts.Path)
		if opts.StartPoint != "" {
			args = append(args, opts.StartPoint)
		}
	case opts.CreateBranch:
		if opts.Branch == "" {
			return errors.New("git worktree add: CreateBranch requires a non-empty Branch")
		}
		args = append(args, "--no-track", "-b", opts.Branch, opts.Path)
		if opts.StartPoint != "" {
			args = append(args, opts.StartPoint)
		}
	default:
		args = append(args, opts.Path)
		if opts.Branch != "" {
			args = append(args, opts.Branch)
		} else if opts.StartPoint != "" {
			args = append(args, opts.StartPoint)
		}
	}
	_, stderr, err := Run(ctx, dir, nil, args...)
	if err != nil {
		return fmt.Errorf("git worktree add %s: %s (%w)", opts.Path, strings.TrimSpace(stderr), err)
	}
	return nil
}

// WorktreeRemove removes the linked worktree at path, passing --force when force is true.
func WorktreeRemove(ctx context.Context, dir, path string, force bool) error {
	if path == "" {
		return errors.New("git worktree remove: path is empty")
	}
	args := []string{"worktree", "remove"}
	if force {
		args = append(args, "--force")
	}
	args = append(args, path)
	_, stderr, err := Run(ctx, dir, nil, args...)
	if err != nil {
		return fmt.Errorf("git worktree remove %s: %s (%w)", path, strings.TrimSpace(stderr), err)
	}
	return nil
}

// WorktreePrune prunes administrative files for missing linked worktrees.
func WorktreePrune(ctx context.Context, dir string) error {
	_, stderr, err := Run(ctx, dir, nil, "worktree", "prune")
	if err != nil {
		return fmt.Errorf("git worktree prune: %s (%w)", strings.TrimSpace(stderr), err)
	}
	return nil
}
