package main

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/alecthomas/chroma/v3"
)

func generate(t *testing.T) string {
	t.Helper()
	style, err := os.ReadFile("../style.css")
	if err != nil {
		t.Fatal(err)
	}
	css, err := stylesheet(string(style))
	if err != nil {
		t.Fatal(err)
	}
	return css
}

func TestThemesAreCurrent(t *testing.T) {
	got, err := os.ReadFile("../themes.css")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != generate(t) {
		t.Error("assets/themes.css is out of date: run make themes")
	}
}

// Every colour reads on the page its theme is for.
func TestThemeColoursAreLegible(t *testing.T) {
	pages := map[string]chroma.Colour{"light": chroma.MustParseColour("#f6f6f6"), "dark": chroma.MustParseColour("#1c1c1c")}
	all := regexp.MustCompile(`--(light|dark)-\w+: (#[0-9a-f]{6});`).FindAllStringSubmatch(generate(t), -1)
	if len(all) < 300 {
		t.Fatalf("%d colours, want over 300", len(all))
	}
	for _, m := range all {
		if c := contrast(chroma.MustParseColour(m[2]), pages[m[1]]); c < minContrast {
			t.Errorf("%s has contrast %.2f", m[0], c)
		}
	}
}

func TestThemesStandOnTheirSide(t *testing.T) {
	css := generate(t)
	for _, c := range []struct {
		rule string
		want bool
	}{
		{`[data-code-light="gruvbox-light"]`, true},
		{`[data-code-dark="gruvbox"]`, true},
		// Its background is given as a text colour.
		{`[data-code-dark="hrdark"]`, true},
		// It names no background.
		{`[data-code-light="pygments"]`, true},
		// Black and white alone.
		{`="bw"]`, false},
		// The same colours as algol.
		{`="algol_nu"]`, false},
	} {
		if strings.Contains(css, c.rule) != c.want {
			t.Errorf("%s present is not %v", c.rule, c.want)
		}
	}
}

func TestStylesheetNeedsThePageColours(t *testing.T) {
	if _, err := stylesheet(":root {}"); err == nil {
		t.Error("no error without --page")
	}
}
