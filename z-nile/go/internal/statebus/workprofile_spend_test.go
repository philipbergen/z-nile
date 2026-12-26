package statebus

import (
	"strings"
	"testing"
)

func TestMergeSpendTSVProfiles(t *testing.T) {
	t.Parallel()
	row12 := "2026-12-25 10:00\tsub\t1\t0\tbuild\t\t\t\t\t\t\tai,cpu,tokens,wall"
	row13Empty := row12 + "\t"
	row13Fast := row12 + "\tfast"
	row13Std := row12 + "\tstandard"

	// 12 + 12 stays 12-column.
	m12, err := MergeSpendTSV(SpendHeader+"\n"+row12+"\n", SpendHeader+"\n"+row12+"\n")
	if err != nil {
		t.Fatalf("MergeSpendTSV 12+12: %v", err)
	}
	if !strings.HasPrefix(m12, SpendHeader+"\n") || strings.Contains(m12, "work_profile") {
		t.Fatalf("expected 12-col output, got:\n%s", m12)
	}

	// 12 + 13 upgrades to 13-col, dedups empty profile row12 == row13Empty, keeps fast and standard distinct.
	m13, err := MergeSpendTSV(SpendHeader+"\n"+row12+"\n", ProfileSpendHeader+"\n"+row13Empty+"\n"+row13Fast+"\n"+row13Std+"\n")
	if err != nil {
		t.Fatalf("MergeSpendTSV 12+13: %v", err)
	}
	lines := strings.Split(strings.TrimSuffix(m13, "\n"), "\n")
	if len(lines) != 4 || lines[0] != ProfileSpendHeader {
		t.Fatalf("expected 4 lines with ProfileSpendHeader, got:\n%s", m13)
	}
	// 3-way merge preserves 13-col header and drops base row removed on local.
	base := ProfileSpendHeader + "\n" + row13Empty + "\n"
	remote := ProfileSpendHeader + "\n" + row13Empty + "\n" + row13Fast + "\n"
	local := ProfileSpendHeader + "\n" + row13Std + "\n"
	m3, err := mergeSpendTSV3Way(base, remote, local)
	if err != nil {
		t.Fatalf("mergeSpendTSV3Way: %v", err)
	}
	if !strings.HasPrefix(m3, ProfileSpendHeader+"\n") || strings.Contains(m3, row13Empty+"\n") || !strings.Contains(m3, row13Fast) || !strings.Contains(m3, row13Std) {
		t.Fatalf("unexpected 3-way merge:\n%s", m3)
	}
}
