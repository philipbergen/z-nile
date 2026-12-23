package termstyle

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	reworkPctRe = regexp.MustCompile(`(\d+(?:\.\d+)?)%`)
	numericRe   = regexp.MustCompile(`^-?\+?\d[\d.,]*%?$`)
)

// StyleMetrics styles markdown pipe tables, headings, and rework percentages in `zn metrics` output.
func (p Profile) StyleMetrics(text string) string {
	if !p.Layout {
		return text
	}
	lines := strings.Split(text, "\n")
	var out strings.Builder
	for i := 0; i < len(lines); {
		line := lines[i]
		if isPipeTableRow(line) {
			var block []string
			for i < len(lines) && isPipeTableRow(lines[i]) {
				block = append(block, lines[i])
				i++
			}
			out.WriteString(p.renderMetricsTable(block))
			continue
		}
		trimmed := strings.TrimSpace(line)
		if trimmed != "" && !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "-") &&
			(strings.HasSuffix(trimmed, ".") && (strings.Contains(trimmed, "(") || strings.HasPrefix(trimmed, "Cost ") || strings.HasPrefix(trimmed, "Review ") || strings.HasPrefix(trimmed, "Design ") || strings.HasPrefix(trimmed, "Size "))) {
			out.WriteString(p.Accent(line))
			out.WriteByte('\n')
			w := VisibleWidth(line)
			if w > p.Width {
				w = p.Width
			}
			out.WriteString(p.Rule(w))
			out.WriteByte('\n')
		} else if strings.Contains(strings.ToLower(line), "rework") {
			out.WriteString(p.styleReworkLine(line))
			out.WriteByte('\n')
		} else if strings.HasPrefix(trimmed, "total:") || strings.HasPrefix(trimmed, "**Total") {
			out.WriteString(p.Bold(line))
			out.WriteByte('\n')
		} else {
			out.WriteString(line)
			if i < len(lines)-1 {
				out.WriteByte('\n')
			}
		}
		i++
	}
	return out.String()
}

func isPipeTableRow(line string) bool {
	t := strings.TrimSpace(line)
	return strings.HasPrefix(t, "|") && strings.HasSuffix(t, "|") && len(t) >= 2
}

func isPipeSeparator(cells []string) bool {
	if len(cells) == 0 {
		return false
	}
	for _, c := range cells {
		c = strings.TrimSpace(c)
		if c == "" {
			return false
		}
		trimmed := strings.Trim(c, "-: ")
		if trimmed != "" {
			return false
		}
	}
	return true
}

func parsePipeCells(line string) []string {
	t := strings.TrimSpace(line)
	t = strings.TrimPrefix(t, "|")
	t = strings.TrimSuffix(t, "|")
	parts := strings.Split(t, "|")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

func (p Profile) renderMetricsTable(block []string) string {
	if len(block) == 0 {
		return ""
	}
	header := parsePipeCells(block[0])
	cols := make([]Column, len(header))
	for i, h := range header {
		cols[i] = Column{Header: h}
	}
	var rows [][]string
	for _, raw := range block[1:] {
		cells := parsePipeCells(raw)
		if isPipeSeparator(cells) {
			continue
		}
		for i := range cells {
			if i < len(cols) && numericRe.MatchString(cells[i]) {
				cols[i].AlignRight = true
			}
			if i < len(header) && strings.EqualFold(header[i], "type") {
				cells[i] = p.TypeStyle(cells[i])
			}
		}
		rows = append(rows, cells)
	}
	return p.RenderTable(cols, rows)
}

func (p Profile) styleReworkLine(line string) string {
	m := reworkPctRe.FindStringSubmatch(line)
	if m == nil {
		return p.Bold(line)
	}
	pct, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		return p.Bold(line)
	}
	switch {
	case pct <= 20.0:
		return p.Green(line)
	case pct <= 30.0:
		return p.Amber(line)
	default:
		return p.BrightRed(line)
	}
}
