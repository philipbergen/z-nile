package f0643

import "testing"

// TestF0643AC1_TheReaderAnswersAsGitDoes runs inject_gitx_reader.go.txt inside internal/gitx of a copy of the module: the
// reader, the memo and the session against fresh per-call git commands on fixture repositories (design sections 1 to 3,
// R1 to R18).
func TestF0643AC1_TheReaderAnswersAsGitDoes(t *testing.T) {
	module := copyModule(t)
	inject(t, module, "inject_gitx_reader.go.txt", "internal/gitx/zz_f0643_reader_test.go")
	runInjected(t, module, "inject_gitx_reader.go.txt", "./internal/gitx")
}
