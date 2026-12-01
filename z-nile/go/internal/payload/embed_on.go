//go:build zn_embed

package payload

import _ "embed"

// The build (z-nile/lib/znbuild.sh, through cmd/znpack) writes these four files before it compiles with -tags zn_embed.
//
//go:embed embedded/lune
var luneBytes []byte

//go:embed embedded/engine.tar
var tarBytes []byte

//go:embed embedded/app.tar
var appTarBytes []byte

//go:embed embedded/meta
var metaText string

// Embedded returns the payload compiled into this binary, its id computed from its bytes.
func Embedded() (Payload, bool) { return NewWithApp(luneBytes, tarBytes, appTarBytes, metaText), true }
