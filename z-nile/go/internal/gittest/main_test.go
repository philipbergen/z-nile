package gittest

import (
	"os"
	"testing"
)

// TestMain removes the fixture templates the package's tests built (internal/modtest's TestTemplateUsersCleanUp).
func TestMain(m *testing.M) {
	code := m.Run()
	CleanTemplates()
	os.Exit(code)
}
