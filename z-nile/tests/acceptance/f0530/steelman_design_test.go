package f0530_acceptance_test

// AC1: `./zn check-design` (and so `./zn status <id> prepared`, which refuses on the same lines) asks every normal or risky design for
// a "Simpler:" line under "## Steelman", and nothing of an easy one.

import (
	"strings"
	"testing"
)

func TestAC1_NormalDesignWithSteelmanIsClean(t *testing.T) {
	out, code := checkDesign(t, docSpec{id: "f0001", risk: "normal", steelman: goodSteelman}, "f0001")
	if code != 0 || strings.Contains(out, "Steelman") {
		t.Fatalf("a normal design with a Simpler line must pass check-design: exit %d\n%s", code, out)
	}
}

func TestAC1_MissingSteelmanIsRefusedForNormalAndRisky(t *testing.T) {
	for _, risk := range []string{"normal", "risky"} {
		out, code := checkDesign(t, docSpec{id: "f0001", risk: risk}, "f0001")
		want := "Steelman: a " + risk + " design " + simplerNeed
		if code != 1 || !strings.Contains(out, want) {
			t.Errorf("risk %s with no Steelman section: exit %d, want 1 and %q in:\n%s", risk, code, want, out)
		}
	}
}

func TestAC1_MissingRiskReadsAsNormal(t *testing.T) {
	out, code := checkDesign(t, docSpec{id: "f0001", steelman: "Premise: none found: nothing to check."}, "f0001")
	if code != 1 || !strings.Contains(out, "Steelman: a normal design "+simplerNeed) {
		t.Fatalf("no risk line and no Simpler line: exit %d\n%s", code, out)
	}
}

func TestAC1_EasyShortNoteNeedsNoSteelman(t *testing.T) {
	design := "### Short note\nProblem: the demo is missing.\nChange: add one line.\nFiles: `z-nile/demo.txt`\n" +
		"Test: `check.sh`\nRisk: none.\n"
	out, _ := checkDesign(t, docSpec{id: "f0001", risk: "easy", design: design}, "f0001")
	if strings.Contains(out, "Steelman") {
		t.Fatalf("an easy ticket is asked for no Steelman:\n%s", out)
	}
}

func TestAC1_SimplerMustBeReadableText(t *testing.T) {
	cases := map[string]string{
		"empty label":      "Premise: none found: nothing.\nSimpler:",
		"blank label":      "Premise: none found: nothing.\nSimpler:    ",
		"only in comment":  "Premise: none found: nothing.\n<!-- Simpler: a flag would do. -->",
		"only in a fence":  "Premise: none found: nothing.\n```\nSimpler: a flag would do.\n```",
		"as a bullet":      "Premise: none found: nothing.\n- Simpler: a flag would do.",
		"under the design": "Premise: none found: nothing.",
	}
	for name, body := range cases {
		d := docSpec{id: "f0001", risk: "normal", steelman: body}
		if name == "under the design" {
			d.extra = ""
			d.design = "The demo.\n\n### Steelman\nSimpler: a flag would do.\n\n### Touched modules\n- `z-nile/demo.txt`\n"
		}
		out, code := checkDesign(t, d, "f0001")
		if code != 1 || !strings.Contains(out, "Steelman: a normal design "+simplerNeed) {
			t.Errorf("%s: exit %d, want the Simpler refusal in:\n%s", name, code, out)
		}
	}
}

func TestAC1_AmbiguousSteelmanIsRefused(t *testing.T) {
	twice := docSpec{id: "f0001", risk: "normal", steelman: goodSteelman, extra: "## Steelman\nSimpler: another.\n\n"}
	out, code := checkDesign(t, twice, "f0001")
	if code != 1 || !strings.Contains(out, `Steelman: the document has 2 "## Steelman" sections`) {
		t.Errorf("two Steelman sections: exit %d\n%s", code, out)
	}
	repeated := docSpec{id: "f0001", risk: "normal", steelman: goodSteelman + "\nSimpler: a second answer."}
	out, code = checkDesign(t, repeated, "f0001")
	if code != 1 || !strings.Contains(out, `Steelman: "Simpler:" is given twice`) {
		t.Errorf("Simpler given twice: exit %d\n%s", code, out)
	}
}

func TestAC1_RaftCheckNamesTheMember(t *testing.T) {
	out, code := checkDesign(t, docSpec{id: "f0001", risk: "normal"}, "R0001")
	if code != 1 || !strings.Contains(out, "f0001: Steelman: a normal design "+simplerNeed) {
		t.Fatalf("check-design R0001 must name the member: exit %d\n%s", code, out)
	}
}
