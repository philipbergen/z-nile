package audit

import (
	"regexp"
	"strings"
)

var ruledShippedNoRe = regexp.MustCompile(`^[-*]? ?Ruled \(user, \d{4}-\d{2}-\d{2}\), shipped: no: ".+"`)

// IsRuled reports whether fm has shipped: no honoured by an unfenced owner Ruled line in text.
func IsRuled(fm map[string]string, text string) bool {
	if fm["shipped"] != "no" {
		return false
	}
	fence := ""
	inComment := false
	for _, line := range strings.Split(text, "\n") {
		if line == "" {
			continue
		}
		indent := 0
		for indent < len(line) && line[indent] == ' ' {
			indent++
		}
		body := line[indent:]
		marker := ""
		if strings.HasPrefix(body, "```") {
			marker = "```"
		} else if strings.HasPrefix(body, "~~~") {
			marker = "~~~"
		}
		if inComment {
			if strings.Contains(line, "-->") {
				inComment = false
			}
		} else if fence != "" {
			if marker == fence {
				fence = ""
			}
		} else if marker != "" && indent <= 3 {
			fence = marker
		} else if strings.HasPrefix(line, "\t") || indent > 3 {
			continue
		} else if strings.Contains(body, "<!--") && !strings.Contains(body, "-->") {
			inComment = true
		} else if ruledShippedNoRe.MatchString(body) {
			return true
		}
	}
	return false
}
