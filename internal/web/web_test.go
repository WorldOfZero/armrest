package web

import (
	"strings"
	"testing"

	"github.com/runewake2/armrest/internal/config"
)

// TestSizeBudget keeps the page small, so it loads in milliseconds
// ([[clients#Boot in milliseconds]]).
func TestSizeBudget(t *testing.T) {
	a := Build()
	const budget = 30 << 10
	if n := len(a.PageGz); n > budget {
		t.Fatalf("the page is %d bytes compressed, more than the budget of %d", n, budget)
	}
	t.Logf("page: %d bytes, %d compressed", len(a.Page), len(a.PageGz))
}

func TestPageIsInlined(t *testing.T) {
	p := string(Build().Page)
	for _, s := range []string{"{{CSS}}", "{{JS}}", "{{VERSION}}", "<link rel=\"stylesheet\"", "<script src="} {
		if strings.Contains(p, s) {
			t.Errorf("the page has %q: everything must be inline", s)
		}
	}
}

// TestAppIcons: the web app draws every icon that the setup allows.
func TestAppIcons(t *testing.T) {
	b, err := static.ReadFile("static/app.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range config.Icons {
		js := string(b)
		if !strings.Contains(js, "    "+name+": '<") && !strings.Contains(js, "    "+name+": [") && !strings.Contains(js, "    \""+name+"\": [") {
			t.Errorf("app.js has no glyph %q", name)
		}
	}
}
