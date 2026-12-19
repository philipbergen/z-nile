package gitx_test

import (
	"os"
	"testing"

	"znile/internal/gittest"
)

// TestMain removes the fixture templates the package's tests built (f0615: internal/modtest's TestTemplateUsersCleanUp).
func TestMain(m *testing.M) {
	code := m.Run()
	gittest.CleanTemplates()
	os.Exit(code)
}
