// themes writes the code themes' stylesheet, assets/themes.css, from
// chroma's styles. make themes runs it in the repo's root.
package main

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/alecthomas/chroma/v3"
	"github.com/alecthomas/chroma/v3/styles"
)

// roles are the syntax colours a theme sets and the token each comes from.
var roles = []struct {
	name  string
	token chroma.TokenType
}{
	{"string", chroma.LiteralString},
	{"function", chroma.NameFunction},
	{"type", chroma.KeywordType},
	{"number", chroma.LiteralNumber},
	{"keyword", chroma.Keyword},
}

// minContrast is WCAG's least contrast for text of this size.
const minContrast = 4.5

func main() {
	style, err := os.ReadFile("assets/style.css")
	if err == nil {
		var css string
		if css, err = stylesheet(string(style)); err == nil {
			err = os.WriteFile("assets/themes.css", []byte(css), 0o644)
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "themes:", err)
		os.Exit(1)
	}
}

var pageColours = regexp.MustCompile(`--page: light-dark\((#[0-9a-f]{6}), (#[0-9a-f]{6})\);`)

// stylesheet is one rule per theme that colours code, those for light
// pages first. Each colour is moved towards black or white until it reads
// on the page's colour, which style, the program's stylesheet, holds.
func stylesheet(style string) (string, error) {
	m := pageColours.FindStringSubmatch(style)
	if m == nil {
		return "", fmt.Errorf("assets/style.css has no --page: light-dark(...)")
	}
	names := styles.Names()
	slices.Sort(names)
	var b strings.Builder
	b.WriteString("/* Written by make themes from chroma's styles. Do not edit. */\n")
	seen := map[string]bool{}
	for i, side := range []string{"light", "dark"} {
		page := chroma.MustParseColour(m[i+1])
		for _, name := range names {
			s := styles.Get(name)
			if isDark(s) != (side == "dark") {
				continue
			}
			// Of styles with the same colours the first by name stays.
			if rule, ok := declarations(s, side, page); ok && !seen[rule] {
				seen[rule] = true
				fmt.Fprintf(&b, "[data-code-%s=%q] {%s }\n", side, name, rule)
			}
		}
	}
	return b.String(), nil
}

// ground is the background a style was made for, white where it names none.
// A style whose Background entry has only a text colour means it as the
// background, as hrdark does.
func ground(s *chroma.Style) chroma.Colour {
	e := s.Get(chroma.Background)
	switch {
	case e.Background.IsSet():
		return e.Background
	case e.Colour.IsSet():
		return e.Colour
	}
	return chroma.MustParseColour("#ffffff")
}

func isDark(s *chroma.Style) bool {
	g := ground(s)
	return contrast(g, chroma.MustParseColour("#ffffff")) > contrast(g, chroma.MustParseColour("#000000"))
}

// declarations sets the theme's colours, and reports whether it has any. A
// token the style leaves in its text colour takes the page's.
func declarations(s *chroma.Style, side string, page chroma.Colour) (string, bool) {
	text := s.Get(chroma.Text).Colour
	var b strings.Builder
	coloured := false
	for _, r := range roles {
		c, v := s.Get(r.token).Colour, "var(--text)"
		if c.IsSet() && c != text && c != ground(s) {
			v, coloured = legible(c, page).String(), true
		}
		fmt.Fprintf(&b, " --%s-%s: %s;", side, r.name, v)
	}
	return b.String(), coloured
}

// legible is c, or the nearest mix of it with black, on a light page, or
// white, on a dark one, that has minContrast on page.
func legible(c, page chroma.Colour) chroma.Colour {
	end := 0
	if luminance(page) < 0.5 {
		end = 255
	}
	for i := 0; ; i++ {
		mix := func(v uint8) uint8 { return uint8(int(v) + (end-int(v))*i/100) }
		if d := chroma.NewColour(mix(c.Red()), mix(c.Green()), mix(c.Blue())); i == 100 || contrast(d, page) >= minContrast {
			return d
		}
	}
}
