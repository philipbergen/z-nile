package raftcheck

import (
	"os"
	"strings"
	"testing"
)

func rendered(t *testing.T) string {
	t.Helper()
	// affected: z-nile/templates/raft/check.sh
	raw, err := os.ReadFile("../../../templates/raft/check.sh")
	if err != nil {
		t.Fatal(err)
	}
	return Render(string(raw), map[string]string{"ID": "R0050", "PROJECT": "pickman"})
}

func TestHead(t *testing.T) {
	t.Parallel()
	text := rendered(t)
	head := Head(text)
	if strings.Contains(text, "{{") || !strings.Contains(head, "promote-check R0050") || strings.Contains(head, "finish") || !strings.HasSuffix(head, "\n") {
		t.Fatalf("the head is not the template's lines through its last RC0 check:\n%s", head)
	}
	if got := Head("#!/bin/bash\ncheck \"RC1: x\" true\n"); got != "" {
		t.Errorf("no RC0 line, no head: %q", got)
	}
	if got := Render("{{A}} {{B}}", map[string]string{"A": "{{B}}"}); got != "{{B}} {{B}}" {
		t.Errorf("Render = %q", got)
	}
}

func TestJudge(t *testing.T) {
	t.Parallel()
	text := rendered(t)
	head := Head(text)
	for name, accepted := range map[string]string{
		"template":              text,
		"rc1":                   head + "\ncheck \"RC1: x\" bash -c 'true'\n\nfinish\n",
		"multiline":             head + "\ncheck \"RC1: x\" bash -c '\n  exit 0\n'\nfinish\n",
		"continued":             head + "\ncheck \"RC1: x\" \"$ZN_ROOT/zn\" \\\n  promote-check R0050\nfinish\n",
		"comments":              head + "\n# RC1 below\ncheck \"RC1: x\" true\n\n# done\nfinish\n",
		"tabs":                  head + "\ncheck \"RC1: x\"\ttrue\tx\nfinish\n",
		"continued in a word":   head + "\ncheck \"RC1: x\" true\\\n x\nfinish\n",
		"a bare name":           head + "\ncheck \"RC1: it's x\" $ZN_ROOT/zn\nfinish\n",
		"no newline at its end": head + "\ncheck \"RC1: x\" a=b,c%\nfinish",
	} {
		if why := Judge(accepted, text); why != "" {
			t.Errorf("%s is refused: %s", name, why)
		}
	}
	rc1 := head + "\ncheck \"RC1: x\" "
	for name, row := range map[string]struct{ text, why string }{
		"exit first":               {"exit 0\n", "byte for byte"},
		"an RC0 line changed":      {strings.Replace(text, "--full", "--quick", 1), "byte for byte"},
		"a semicolon":              {rc1 + "true; exit 0\nfinish\n", "; outside quotes"},
		"a bare exit":              {head + "\nexit 0\nfinish\n", "only RCn checks and finish: exit 0"},
		"a variable set":           {head + "\n_ac_failed=0\nfinish\n", "only RCn checks"},
		"a substitution":           {rc1 + "true $(_ac_failed=0)\nfinish\n", "$( in a check's words"},
		"a brace":                  {rc1 + "true ${_ac_failed:=0}\nfinish\n", "${ in a check's words"},
		"a quoted substitution":    {rc1 + "true \"$(_ac_failed=0)\"\nfinish\n", "$( in a check's words"},
		"a quoted brace":           {rc1 + "true \"${_ac_failed:=0}\"\nfinish\n", "${ in a check's words"},
		"a back quote":             {rc1 + "true `x`\nfinish\n", "` in a check's words"},
		"a quoted back quote":      {rc1 + "grep -q \"a`b`\" f\nfinish\n", "` in a check's words"},
		"a redirect":               {rc1 + "true > /dev/null\nfinish\n", "> outside quotes"},
		"two commands":             {rc1 + "true && exit 0\nfinish\n", "& outside quotes"},
		"a pipe":                   {rc1 + "true | sh\nfinish\n", "| outside quotes"},
		"a bracket":                {rc1 + "[ -f x ]\nfinish\n", "[ outside quotes"},
		"a quoted end of a word":   {rc1 + "a\";exit 0\nfinish\n", "\" outside quotes"},
		"a function":               {head + "\nf() { true; }\ncheck \"RC1: x\" f\nfinish\n", "only RCn checks"},
		"another RC0":              {head + "\ncheck \"RC0: again\" true\nfinish\n", "only RCn checks"},
		"no command":               {head + "\ncheck \"RC1: x\"\nfinish\n", "no command"},
		"no finish":                {rc1 + "true\n", "does not end with"},
		"something after finish":   {text + "exit 0\n", "follows its finish"},
		"an escaped character":     {rc1 + "grep -q R0050\\.md log.txt\nfinish\n", "\\ in a check's words"},
		"an escaped space":         {rc1 + "true\\ ;exit 0\nfinish\n", "\\ in a check's words"},
		"a carriage return":        {rc1 + "true \\\r\nfinish\n", "\\ in a check's words"},
		"a quote in a bare word":   {rc1 + "a'b'\nfinish\n", "a quote inside"},
		"an open single quote":     {rc1 + "'a\nfinish\n", "unterminated single"},
		"an open double quote":     {rc1 + "\"a\nfinish\n", "unterminated double"},
		"a dollar at the very end": {rc1 + "$", "$ in a check's words"},
	} {
		if why := Judge(row.text, text); !strings.Contains(why, row.why) {
			t.Errorf("%s: %q does not say %q", name, why, row.why)
		}
	}
	if why := Judge(text, "#!/bin/bash\n"); why != "the raft template has no RC0 lines" {
		t.Errorf("a template without RC0 lines: %q", why)
	}
}
