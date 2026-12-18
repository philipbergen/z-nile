package guardutil

import "znile/internal/tomlx"

// ParseTOML decodes a TOML document into nested maps, slices, strings, booleans, int64s, and float64s: the one reader,
// tomlx.Parse (f0661 moved it out of internal/cmd so the daemon side may read the models file too).
func ParseTOML(src string) (map[string]any, error) {
	return tomlx.Parse(src)
}
