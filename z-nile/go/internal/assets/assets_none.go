//go:build !zn_assets

package assets

import "io/fs"

// embeddedFS is nil without -tags zn_assets: the binary reads its assets from the checkout it runs in.
func embeddedFS() fs.FS { return nil }
