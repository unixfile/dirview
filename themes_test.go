package dirview

import (
	"net/http"
	"strings"
	"testing"
)

// The themes' page offers the program's own colours first, then each
// theme on the side it is for.
func TestThemesPage(t *testing.T) {
	s, _, _ := serveTree(t)
	rec := get(s.handler(), themesURL())
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	light, dark, ok := strings.Cut(rec.Body.String(), "on dark pages")
	if !ok {
		t.Fatal("no dark column")
	}
	for _, c := range []struct{ name, where, want string }{
		{"own light", light, `<button class="swatch" data-code-light=""><span>` + progName + `&#39;s own</span>`},
		{"own dark", dark, `<button class="swatch" data-code-dark=""><span>` + progName + `&#39;s own</span>`},
		{"light theme", light, `data-code-light="gruvbox-light"`},
		{"dark theme", dark, `data-code-dark="gruvbox"`},
		{"sample", light, `<span class="fu">greet</span>`},
		{"colour menu", light, `<details class="colour">`},
		{"script", light, `<script data-live="">`},
	} {
		if !strings.Contains(c.where, c.want) && !strings.Contains(c.where, strings.ReplaceAll(c.want, "&#39;", "'")) {
			t.Errorf("%s: no %s", c.name, c.want)
		}
	}
	if strings.Contains(light, `class="swatch" data-code-dark`) || strings.Contains(dark, `class="swatch" data-code-light`) {
		t.Error("a theme stands in the other column")
	}
	if strings.Contains(rec.Body.String(), `class="kill"`) {
		t.Error("the page has a stop button")
	}
}

// A page with a search box names the themes' page, which the command list
// opens.
func TestPagesNameTheThemesPage(t *testing.T) {
	s, _, _ := serveTree(t)
	if want := `data-themes="` + themesURL() + `"`; !strings.Contains(get(s.handler(), "/a/").Body.String(), want) {
		t.Errorf("the search box lacks %s", want)
	}
}
