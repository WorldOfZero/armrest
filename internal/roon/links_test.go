package roon

import "testing"

func TestPlainLinks(t *testing.T) {
	for in, want := range map[string]string{
		"[[16702046|Sistek]] / [[11581022|Tudor]] / [[16702302|Amy J Pryce]]": "Sistek / Tudor / Amy J Pryce",
		"[[16191866|KPop Demon Hunters Cast]] & [[5467514|HUNTR/X]]":          "KPop Demon Hunters Cast & HUNTR/X",
		"Leprous":        "Leprous",
		"14 Albums":      "14 Albums",
		"[[not a link]]": "[[not a link]]",
	} {
		if got := plainLinks(in); got != want {
			t.Errorf("plainLinks(%q) = %q, want %q", in, got, want)
		}
	}
}
