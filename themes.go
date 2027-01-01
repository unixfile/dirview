package dirview

import (
	_ "embed"
	"html/template"
	"net/http"
	"regexp"
	"strings"
)

// themesCSS holds the code themes, one rule each, made from chroma's
// styles by make themes.
//
//go:embed assets/themes.css
var themesCSS []byte

// themeRule finds a theme's side, light or dark, and its name.
var themeRule = regexp.MustCompile(`(?m)^\[data-code-(light|dark)="([^"]+)"\]`)

// themesURL is the page where a reader picks the code themes.
func themesURL() string { return ownPath + "themes" }

// themeSample is the code each theme shows, with every kind of token a
// theme colours.
const themeSample = `// greet says hi n times.
func greet(n int) string {
	return say("hi", n+1)
}
`

// serveThemes shows every code theme, those for light pages beside those
// for dark ones. The script keeps the reader's choice of each in the
// browser, as it keeps the colour mode, so nothing comes back here.
func (s *server) serveThemes(w http.ResponseWriter, r *http.Request) {
	var sample strings.Builder
	lexer := codeLexer("greet.go")
	defs := newDefMarker(langName(lexer))
	for i, line := range splitLines(tokenise(lexer, strings.TrimSuffix(themeSample, "\n"))) {
		if i > 0 {
			sample.WriteByte('\n')
		}
		writeLine(&sample, line, &defs)
	}
	var b strings.Builder
	for _, side := range []string{"light", "dark"} {
		b.WriteString("<section>\n<h2 class=\"own\">on " + side + " pages</h2>\n")
		swatch := func(name, label string) {
			b.WriteString(`<button class="swatch" data-code-` + side + `="` + name + `"><span>` + label + `</span><code>` + sample.String() + "</code></button>\n")
		}
		swatch("", progName+"'s own")
		for _, m := range themeRule.FindAllSubmatch(themesCSS, -1) {
			if string(m[1]) == side {
				swatch(string(m[2]), string(m[2]))
			}
		}
		b.WriteString("</section>\n")
	}
	// The page needs the script but reads nothing that changes, so it
	// holds no stream.
	render(w, r, http.StatusOK, page{Title: "code themes", Crumbs: []crumb{indexCrumb, {Label: "code themes"}}, Kind: "themes",
		Body: template.HTML(b.String()), NoStop: true, Shared: s.shared, Live: "-", Fixed: true})
}
