package termstyle

import "strings"

const resetSGR = "\x1b[0m"

func (p Profile) wrap(ansi16, trueColorSGR, s string) string {
	if !p.Color || s == "" {
		return s
	}
	code := ansi16
	if p.TrueColor && trueColorSGR != "" {
		code = trueColorSGR
	}
	return code + s + resetSGR
}

// Bold renders s in bold when color is enabled.
func (p Profile) Bold(s string) string {
	return p.wrap("\x1b[1m", "\x1b[1m", s)
}

// Dim renders s in muted/dim gray when color is enabled.
func (p Profile) Dim(s string) string {
	return p.wrap("\x1b[2m", "\x1b[90m", s)
}

// Accent renders s in bold gold-e heading accent when color is enabled.
func (p Profile) Accent(s string) string {
	return p.wrap("\x1b[1m", "\x1b[1;38;2;244;217;142m", s)
}

// Green renders s in gold-e green when color is enabled.
func (p Profile) Green(s string) string {
	return p.wrap("\x1b[32m", "\x1b[38;2;134;239;172m", s)
}

// Red renders s in gold-e crimson/red when color is enabled.
func (p Profile) Red(s string) string {
	return p.wrap("\x1b[31m", "\x1b[38;2;248;113;113m", s)
}

// BrightRed renders s in bright error red when color is enabled.
func (p Profile) BrightRed(s string) string {
	return p.wrap("\x1b[91m", "\x1b[38;2;251;113;133m", s)
}

// Amber renders s in gold-e amber/yellow when color is enabled.
func (p Profile) Amber(s string) string {
	return p.wrap("\x1b[33m", "\x1b[38;2;252;211;77m", s)
}

// Teal renders s in gold-e teal/cyan when color is enabled.
func (p Profile) Teal(s string) string {
	return p.wrap("\x1b[36m", "\x1b[38;2;110;231;216m", s)
}

// Cobalt renders s in gold-e sky/cobalt blue when color is enabled.
func (p Profile) Cobalt(s string) string {
	return p.wrap("\x1b[34m", "\x1b[38;2;125;211;252m", s)
}

// Lime renders s in gold-e lime when color is enabled.
func (p Profile) Lime(s string) string {
	return p.wrap("\x1b[92m", "\x1b[38;2;190;242;100m", s)
}

// Orange renders s in gold-e warm orange when color is enabled.
func (p Profile) Orange(s string) string {
	return p.wrap("\x1b[93m", "\x1b[38;2;253;186;116m", s)
}

// Gold renders s in bright gold when color is enabled.
func (p Profile) Gold(s string) string {
	return p.wrap("\x1b[33m", "\x1b[38;2;253;224;115m", s)
}

// TypeStyle colors a tracker item type (feature, chore, defect).
func (p Profile) TypeStyle(t string) string {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "feature":
		return p.Teal(t)
	case "chore":
		return p.Gold(t)
	case "defect":
		return p.Red(t)
	default:
		return p.Dim(t)
	}
}

// StateStyle colors a lifecycle state, check badge, or lesson phase.
func (p Profile) StateStyle(s string) string {
	return p.StateStyleText(s, s)
}

// StateStyleText colors text using the exact-token style of state.
func (p Profile) StateStyleText(state, text string) string {
	switch strings.ToLower(strings.TrimSpace(state)) {
	case "active", "ok", "pass":
		return p.Green(text)
	case "prepared", "wait":
		return p.Lime(text)
	case "preparing", "back", "design":
		return p.Orange(text)
	case "done", "land", "both":
		return p.Cobalt(text)
	case "build":
		return p.Teal(text)
	case "error", "fail":
		return p.BrightRed(text)
	case "warning", "warn":
		return p.Amber(text)
	case "new", "closed", "retired", "backlog":
		return p.Dim(text)
	default:
		return text
	}
}

// WaveStyle colors a workstream wave badge using a 5-color non-purple cycle.
func (p Profile) WaveStyle(wave int) string {
	if wave < 0 {
		wave = -wave
	}
	label := ""
	switch wave % 5 {
	case 1:
		return p.Teal(waveLabel(wave))
	case 2:
		return p.Cobalt(waveLabel(wave))
	case 3:
		return p.Amber(waveLabel(wave))
	case 4:
		return p.Green(waveLabel(wave))
	default:
		label = waveLabel(wave)
		return p.Orange(label)
	}
}

func waveLabel(wave int) string {
	if wave <= 0 {
		return "wave 0"
	}
	return "wave " + itoa(wave)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
