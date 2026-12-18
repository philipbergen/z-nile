package wrapper

import "testing"

func TestWrapperPathAndMarkerPredicates(t *testing.T) {
	t.Parallel()
	dirYes := []string{
		"z-nile/bin",
		"./z-nile/bin/",
		"/repo/z-nile/bin",
		"/repo/z-nile/bin/",
		"/repo/Z-Nile/Bin",
		"/repo/a/../z-nile/bin",
		`C:\repo\z-nile\bin`,
	}
	for _, p := range dirYes {
		if !IsWrapperDirPath(p) {
			t.Errorf("IsWrapperDirPath(%q) = false, want true", p)
		}
	}
	dirNo := []string{
		"",
		"/usr/bin",
		"/repo/z-nile/bin/extra",
		"/repo/my-z-nile/bin",
		"/repo/z-nile/bin2",
	}
	for _, p := range dirNo {
		if IsWrapperDirPath(p) {
			t.Errorf("IsWrapperDirPath(%q) = true, want false", p)
		}
	}

	toolYes := []string{
		"z-nile/bin/git",
		"z-nile/bin/gh",
		"./z-nile/bin/git",
		"/repo/z-nile/bin/git",
		"/repo/z-nile/bin/gh",
		"/repo/Z-Nile/Bin/GIT",
		"/repo/Z-Nile/Bin/GH",
		"/repo/a/../z-nile/bin/git",
	}
	for _, p := range toolYes {
		if !IsWrapperToolPath(p) {
			t.Errorf("IsWrapperToolPath(%q) = false, want true", p)
		}
	}
	toolNo := []string{
		"",
		"/usr/bin/git",
		"/repo/z-nile/bin/other",
		"/repo/my-z-nile/bin/git",
		"/repo/z-nile/bin/git/sub",
	}
	for _, p := range toolNo {
		if IsWrapperToolPath(p) {
			t.Errorf("IsWrapperToolPath(%q) = true, want false", p)
		}
	}

	if !IsBareCommand("git") || !IsBareCommand("gh") {
		t.Error("IsBareCommand must return true for bare command names")
	}
	for _, p := range []string{"", "./git", "/usr/bin/git", `a\git`} {
		if IsBareCommand(p) {
			t.Errorf("IsBareCommand(%q) = true, want false", p)
		}
	}

	if !HasWrapperMarker([]byte("#!/usr/bin/env bash\necho 'git (z-nile wrapper): bad'\n")) {
		t.Error("HasWrapperMarker must detect #! script with wrapper marker")
	}
	if HasWrapperMarker([]byte("#!/bin/sh\nexec /usr/bin/git \"$@\"\n")) {
		t.Error("HasWrapperMarker must not match plain script")
	}
	if HasWrapperMarker([]byte("\xcf\xfa\xed\xfe(z-nile wrapper)")) {
		t.Error("HasWrapperMarker must ignore non-shebang binary bytes")
	}
}
