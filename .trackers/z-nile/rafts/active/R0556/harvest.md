# Harvest — R0556

- escape stop 1 (erred z-design): `f0819/check.sh` ran `go test -count=1 -v ./...` inside `acceptance/` with no `go.mod`; Go acceptance checks must pass explicit test file paths (`"$A/<name>_test.go"`) so they work both before and after promotion.
