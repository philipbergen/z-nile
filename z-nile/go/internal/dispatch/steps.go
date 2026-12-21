// Package dispatch holds the dispatcher's rules, over values and texts alone: which steps are scripts and which need a model, the prompt a
// model step gets, where a review is filed, and the chain: from an item's tracker state, the next step, merge or stop. It never reads a
// model's prose to decide.
package dispatch

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
)

const (
	// StepKindModel is a step a model runs.
	StepKindModel = "model"
	// StepKindScript is a step that is one ./zn command.
	StepKindScript = "script"
	// WhereMain is a script step run in the main checkout.
	WhereMain = "main"
	// WhereWorktree is a script step run in the step's worktree.
	WhereWorktree = "worktree"
)

// Step is one step of the pipeline.
type Step struct {
	Kind    string
	Lessons string   // "design" or "build": the lessons a model step reads
	Phase   string   // the spend phase of a model step's own row
	Argv    []string // a script step: the ./zn command, "{id}" being the item
	Where   string   // where a script step runs
}

// ReviewMode is what a mode of zz-review reads and records.
type ReviewMode struct {
	Lessons string
	Phase   string
}

const review = "zz-review"

// Every z-nile skill and every script the chain runs, classified. Ready, stop, recombine and recording spend need no model: nothing
// starts an agent for them.
var (
	steps = map[string]Step{
		"z-ticket":  {Kind: StepKindModel, Lessons: "design", Phase: "capture"},
		"z-design":  {Kind: StepKindModel, Lessons: "design", Phase: "prep"},
		"z-raft":    {Kind: StepKindModel, Lessons: "design", Phase: "prep"},
		"z-run":     {Kind: StepKindModel, Lessons: "build", Phase: "deliver"},
		review:      {Kind: StepKindModel, Lessons: "design", Phase: "design-review"},
		"z-ready":   {Kind: StepKindScript, Argv: []string{"ready", "{id}"}, Where: WhereMain},
		"z-stop":    {Kind: StepKindScript, Argv: []string{"stop", "{id}"}, Where: WhereMain},
		"raft-plan": {Kind: StepKindScript, Argv: []string{"raft-plan", "--apply"}, Where: WhereWorktree},
		"recombine": {Kind: StepKindScript, Argv: []string{"recombine"}, Where: WhereWorktree},
		"fold":      {Kind: StepKindScript, Argv: []string{"fold"}, Where: WhereWorktree},
		"release":   {Kind: StepKindScript, Argv: []string{"release", "{id}"}, Where: WhereWorktree},
		"spend":     {Kind: StepKindScript, Argv: []string{"spend", "{id}"}, Where: WhereWorktree},
		"zz-stats":  {Kind: StepKindScript, Argv: []string{"metrics"}, Where: WhereMain},
	}
	// skills read inside a step, never run as one; z-work is the worker a person starts by hand
	readInside  = []string{"zz-rules", "zz-arch", "zz-test", "zz-execute", "z-work"}
	reviewModes = map[string]ReviewMode{
		"design": {Lessons: "design", Phase: "design-review"},
		"raft":   {Lessons: "design", Phase: "design-review"},
		"final":  {Lessons: "build", Phase: "code-review"},
		"code":   {Lessons: "build", Phase: "code-review"},
	}
	// two steps whose skill was renamed for its stage keep their stored keys, which the dispatcher's state files name
	movedSkills = map[string]string{"z-ticket": "z-idea", "z-run": "z-code"}
	engineSkill = regexp.MustCompile(`^zz?-`)
	ownSkill    = regexp.MustCompile(`^[a-z][a-z0-9]*-`)
)

// MovedSkills returns the stored key of each step whose skill was renamed, and the skill's name now.
func MovedSkills() map[string]string { return maps.Clone(movedSkills) }

// StepKey returns the stored key of the step a typed name means: a renamed skill's name reads as its step's key.
func StepKey(name string) string {
	for key, skill := range movedSkills {
		if skill == name {
			return key
		}
	}
	return name
}

// SkillName returns the skill folder a step reads.
func SkillName(step string) string {
	if moved, ok := movedSkills[step]; ok {
		return moved
	}
	return step
}

// IsStep says whether name is a step.
func IsStep(name string) bool {
	_, ok := steps[StepKey(name)]
	return ok
}

// IsReadInside says whether name is a skill read inside a step.
func IsReadInside(name string) bool { return slices.Contains(readInside, StepKey(name)) }

// IsProjectSkill says whether name has the form of a project's own skill.
func IsProjectSkill(name string) bool {
	return !engineSkill.MatchString(name) && ownSkill.MatchString(name)
}

// LookupStep returns the step typed names, or an error that says what it is instead.
func LookupStep(typed string) (Step, error) {
	name := StepKey(typed)
	if s, ok := steps[name]; ok {
		s.Argv = slices.Clone(s.Argv)
		return s, nil
	}
	if IsReadInside(name) {
		return Step{}, fmt.Errorf("%s is not a step: it is read inside one", name)
	}
	if IsProjectSkill(name) {
		return Step{}, fmt.Errorf("%s is a project's skill, read inside a step: it is not a step", name)
	}
	return Step{}, fmt.Errorf("unknown step %s (model steps: z-ticket, z-design, z-raft, z-run, zz-review)", name)
}

// ScriptArgv returns a script step's command line, ./zn first.
func ScriptArgv(name, id string, extra []string) ([]string, error) {
	s, err := LookupStep(name)
	if err != nil {
		return nil, err
	}
	if s.Kind != StepKindScript {
		return nil, fmt.Errorf("%s is a model step", name)
	}
	out := []string{"./zn"}
	for _, arg := range s.Argv {
		out = append(out, strings.ReplaceAll(arg, "{id}", id))
	}
	return append(out, extra...), nil
}

// ReviewModeDef returns what a mode of zz-review reads and records.
func ReviewModeDef(mode string) (ReviewMode, bool) {
	m, ok := reviewModes[mode]
	return m, ok
}

func reviewMode(mode string) (ReviewMode, error) {
	if mode == "" {
		mode = "design"
	}
	m, ok := ReviewModeDef(mode)
	if !ok {
		return m, fmt.Errorf("zz-review has no mode %s (design, raft, final, code)", mode)
	}
	return m, nil
}

// LessonsOf returns the lessons a model step reads: "design" or "build".
func LessonsOf(name, mode string) (string, error) {
	if name == review {
		m, err := reviewMode(mode)
		return m.Lessons, err
	}
	s, err := LookupStep(name)
	if err != nil {
		return "", err
	}
	if s.Kind != StepKindModel {
		return "", fmt.Errorf("%s is a script step: it takes no model", name)
	}
	return s.Lessons, nil
}

// PhaseOf returns the spend phase of a step's own row.
func PhaseOf(name, mode string) (string, error) {
	if name == review {
		m, err := reviewMode(mode)
		return m.Phase, err
	}
	s, err := LookupStep(name)
	if err != nil {
		return "", err
	}
	if s.Phase == "" {
		return "build", nil
	}
	return s.Phase, nil
}
