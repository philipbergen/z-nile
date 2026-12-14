package audit

import "znile/internal/cmd/spendutil"

// FixesOf returns the ordered issue and raft IDs listed in a defect's fixes: frontmatter field.
func FixesOf(front map[string]string) []string {
	return spendutil.FixesOf(front)
}

// IsRuled reports whether fm has shipped: no honoured by an unfenced owner Ruled line in text.
func IsRuled(fm map[string]string, text string) bool {
	return spendutil.IsRuled(fm, text)
}

// KeyIgnored reports whether fm carries a shipped: key not honoured by IsRuled.
func KeyIgnored(fm map[string]string, text string) bool {
	return spendutil.KeyIgnored(fm, text)
}
