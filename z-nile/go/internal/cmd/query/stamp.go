package query

import (
	"context"
	"fmt"

	"znile/internal/cmd/cli"
)

// RunStamp generates and prints a fresh cryptographically random three-word status stamp.
func RunStamp(_ context.Context, pos []string, opts Options) error {
	opts = opts.normalized()
	if len(pos) == 0 {
		return cliFail("usage: stamp <new|preparing|prepared|active|done>")
	}
	if _, ok := cli.ParseStatus(pos[0]); !ok {
		return cliFail("usage: stamp <new|preparing|prepared|active|done>")
	}
	stamp, err := cli.CryptoStamp(pos[0])
	if err != nil {
		return engineErr(err)
	}
	fmt.Fprintln(opts.Stdout, stamp)
	return nil
}
