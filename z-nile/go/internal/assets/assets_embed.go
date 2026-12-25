//go:build zn_assets

package assets

import (
	"embed"
	"io/fs"
)

// embedded is what znbuild.sh staged: embedded/app, embedded/templates, embedded/vendor and embedded/skills.
//
//go:embed all:embedded
var embedded embed.FS

// embeddedFS is the staged tree with its embedded/ folder stripped.
func embeddedFS() fs.FS {
	sub, err := fs.Sub(embedded, "embedded")
	if err != nil {
		return nil
	}
	return sub
}
