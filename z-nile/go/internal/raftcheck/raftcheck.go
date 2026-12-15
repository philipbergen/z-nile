// Package raftcheck judges a raft's check.sh as the rafting gate reads it: the rendered template's RC0 lines byte for byte, then only RCn
// checks and the template's finish. `check` runs its command in a subshell, so an appended check can neither exit the script nor change its
// counts. What could is refused, and that raft waits for a person.
package raftcheck

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var (
	placeholder = regexp.MustCompile(`\{\{([A-Za-z0-9_]+)\}\}`)
	finishLine  = regexp.MustCompile(`^finish[ \t]*(?:\n|$)`)
	checkLine   = regexp.MustCompile(`^check "RC[1-9][0-9]*: `)
	nameStart   = regexp.MustCompile(`^[A-Za-z_]`)
)

const bareBytes = "-._/=:@+,%"

// Render fills a tracker template: {{NAME}} is replaced by vars[NAME], and an unknown name stays as it is.
func Render(text string, vars map[string]string) string {
	return placeholder.ReplaceAllStringFunc(text, func(found string) string {
		if value, ok := vars[found[2:len(found)-2]]; ok {
			return value
		}
		return found
	})
}

// Head returns a rendered template's lines through its last RC0 check, "" when it has none.
func Head(rendered string) string {
	last := strings.LastIndex(rendered, "\ncheck \"RC0")
	if last < 0 {
		return ""
	}
	if end := strings.IndexByte(rendered[last+1:], '\n'); end >= 0 {
		return rendered[:last+1+end+1]
	}
	return rendered
}

func isBare(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte(bareBytes, c) >= 0
}

// word reads one word of a check line and returns what follows it: a single-quoted string, or a double-quoted string or bare word with at
// most plain $NAME expansions in it. A backslash only continues a line, which ends a word.
func word(text string) (rest string, err error) {
	if single, ok := strings.CutPrefix(text, "'"); ok {
		_, after, closed := strings.Cut(single, "'")
		if !closed {
			return "", errors.New("an unterminated single quote")
		}
		return after, nil
	}
	quoted := strings.HasPrefix(text, `"`)
	i := 0
	if quoted {
		i = 1
	}
	for ; i < len(text); i++ {
		c := text[i]
		switch {
		case quoted && c == '"':
			return text[i+1:], nil
		case !quoted && (c == ' ' || c == '\t' || c == '\n' || strings.HasPrefix(text[i:], "\\\n")):
			return text[i:], nil
		case c == '`' || c == '\\':
			return "", fmt.Errorf("%c in a check's words", c)
		case c == '$' && !nameStart.MatchString(text[i+1:]):
			next := ""
			if i+1 < len(text) {
				next = text[i+1 : i+2]
			}
			return "", fmt.Errorf("$%s in a check's words (only a plain $NAME)", next)
		case !quoted && c == '\'':
			return "", errors.New("a quote inside a bare word")
		case !quoted && c != '$' && !isBare(c):
			return "", fmt.Errorf("%c outside quotes in a check's words", c)
		}
	}
	if quoted {
		return "", errors.New("an unterminated double quote")
	}
	return "", nil
}

// checkWords reads a check's label and command up to the end of its line and returns what follows.
func checkWords(text string) (rest string, err error) {
	if rest, err = word(strings.TrimPrefix(text, "check ")); err != nil {
		return "", err
	}
	words := 0
	for rest != "" && rest[0] != '\n' {
		switch {
		case rest[0] == ' ' || rest[0] == '\t':
			rest = rest[1:]
		case strings.HasPrefix(rest, "\\\n"):
			rest = rest[2:]
		default:
			if rest, err = word(rest); err != nil {
				return "", err
			}
			words++
		}
	}
	if words == 0 {
		return "", errors.New("an RC check with no command")
	}
	return rest, nil
}

// Judge says why text is not a new raft's check.sh as the gate accepts it, "" when it is. rendered is the template filled for the raft.
func Judge(text, rendered string) string {
	head := Head(rendered)
	if head == "" {
		return "the raft template has no RC0 lines"
	}
	rest, ok := strings.CutPrefix(text, head)
	if !ok {
		return "its RC0 lines are not the raft template's, byte for byte"
	}
	finished := false
	for rest != "" {
		switch {
		case strings.IndexByte(" \t\n", rest[0]) >= 0:
			rest = rest[1:]
		case rest[0] == '#':
			_, rest, _ = strings.Cut(rest, "\n")
		case finished:
			return "something follows its finish"
		case finishLine.MatchString(rest):
			finished, rest = true, rest[len("finish"):]
		case checkLine.MatchString(rest):
			var err error
			if rest, err = checkWords(rest); err != nil {
				return err.Error()
			}
		default:
			line, _, _ := strings.Cut(rest, "\n")
			return "after the RC0 lines only RCn checks and finish: " + line
		}
	}
	if !finished {
		return "it does not end with the template's finish"
	}
	return ""
}
