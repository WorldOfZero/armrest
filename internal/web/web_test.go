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
	a := Build()
	for name, p := range map[string]string{"page": string(a.Page), "lite page": string(a.Lite)} {
		for _, s := range []string{"{{CSS}}", "{{JS}}", "{{ICONS}}", "{{VERSION}}", "<link rel=\"stylesheet\"", "<script src="} {
			if strings.Contains(p, s) {
				t.Errorf("the %s has %q: everything must be inline", name, s)
			}
		}
		if !strings.Contains(p, "var ICON_BRANDS") {
			t.Errorf("the %s has no icons", name)
		}
	}
}

// TestLiteIsES5: Internet Explorer 11 cannot run newer JavaScript. The
// check is coarse: it finds the common newer syntax.
func TestLiteIsES5(t *testing.T) {
	for _, f := range []string{"static/lite.js", "static/icons.js"} {
		b, err := static.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range []string{"=>", "`", "const ", "let ", "?.", "??", ".closest(", ".includes(", "new Map", "new Set"} {
			if strings.Contains(string(b), s) {
				t.Errorf("%s has %q, which Internet Explorer 11 cannot run", f, s)
			}
		}
	}
}

// TestLiteRedirect: the page sends an old browser to the lite page before
// its own script runs.
func TestLiteRedirect(t *testing.T) {
	p := string(Build().Page)
	r, ws := strings.Index(p, `location.replace("/lite"`), strings.Index(p, "new WebSocket")
	if r < 0 || ws < 0 || r > ws {
		t.Error("the page does not send old browsers to /lite before it connects")
	}
}

// TestAppIcons: the web app draws every icon that the setup allows.
func TestAppIcons(t *testing.T) {
	b, err := static.ReadFile("static/icons.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range config.Icons {
		js := string(b)
		if !strings.Contains(js, "  "+name+": '<") && !strings.Contains(js, "  "+name+": [") && !strings.Contains(js, "  \""+name+"\": [") {
			t.Errorf("icons.js has no glyph %q", name)
		}
	}
}
