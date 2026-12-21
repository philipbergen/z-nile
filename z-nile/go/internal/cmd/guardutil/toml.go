package guardutil

import "znile/internal/tomlx"

// ParseTOML decodes a TOML document using the shared internal/tomlx reader (f0661).
func ParseTOML(src string) (map[string]any, error) {
	return tomlx.Parse(src)
}
