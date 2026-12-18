package dispatch

import (
	"os"
	"testing"

	"znile/internal/gittest"
)

// TestMain removes the rig templates the package's tests built (f0615: internal/modtest's TestTemplateUsersCleanUp).
func TestMain(m *testing.M) {
	code := m.Run()
	gittest.CleanTemplates()
	os.Exit(code)
}
