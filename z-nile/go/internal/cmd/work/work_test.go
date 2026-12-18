package work

import (
	"bufio"
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// recorded is one call of the Luau original's work.decide, as its specs made it, with what it answered.
type recorded struct {
	Input    Input
	Keeper   map[string]string
	Claim    map[string]*ClaimFact
	CLI      string
	Lacks    map[string]string // "<activity>/<level>" -> the need
	Decision Decision
	Activity [3]string
	Report   string
	Queue    []string
	Status   []string
}

func (c *recorded) input() Input {
	in := c.Input
	in.KeeperProblem = func(r RaftFact) string { return c.Keeper[r.ID] }
	if c.Claim != nil {
		in.ClaimOf = func(r RaftFact) *ClaimFact { return c.Claim[r.ID] }
	}
	if c.CLI != "" {
		in.Capable = &Capability{CLI: c.CLI, Lacks: func(activity, level string, _ int) string { return c.Lacks[activity+"/"+level] }}
	}
	return in
}

// TestRecordedDecisions replays what the Luau original decided for every state its specs describe.
func TestRecordedDecisions(t *testing.T) {
	t.Parallel()
	file, err := os.Open("testdata/decisions.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	lines := bufio.NewScanner(file)
	lines.Buffer(nil, 1<<20)
	count, actions := 0, map[string]bool{}
	for lines.Scan() {
		count++
		var c recorded
		if err := json.Unmarshal(lines.Bytes(), &c); err != nil {
			t.Fatalf("line %d: %v", count, err)
		}
		in := c.input()
		d := Decide(in)
		actions[d.Action] = true
		same := d
		if len(d.Owed) == 0 {
			same.Owed = nil // the recording leaves an empty list out
		}
		if !reflect.DeepEqual(same, c.Decision) {
			t.Errorf("line %d: decided\n%+v, want\n%+v", count, d, c.Decision)
			continue
		}
		activity, unit, level := ActivityOf(in, d)
		if got := [3]string{activity, unit, level}; got != c.Activity {
			t.Errorf("line %d: activity %v, want %v", count, got, c.Activity)
		}
		if got := Report(in, d, nil); got != c.Report {
			t.Errorf("line %d: reports\n%s\nwant\n%s", count, got, c.Report)
		}
		if got := Queue(in); !slices.Equal(got, c.Queue) {
			t.Errorf("line %d: queue\n%s\nwant\n%s", count, strings.Join(got, "\n"), strings.Join(c.Queue, "\n"))
		}
		if got := Status(in.Rafts); !slices.Equal(got, c.Status) {
			t.Errorf("line %d: status\n%s\nwant\n%s", count, strings.Join(got, "\n"), strings.Join(c.Status, "\n"))
		}
	}
	if err := lines.Err(); err != nil || count < 300 || len(actions) < 15 {
		t.Errorf("%d decisions with %d actions (%v): the recording is cut short", count, len(actions), err)
	}
}
