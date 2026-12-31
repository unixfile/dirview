package dirview

import (
	"os"
	"strings"
	"testing"
)

// The stop button ends the header, and the tools stand right above the
// search box, in its row: the theme menu is never right of Delete lock,
// as bug reports 15 and 17 found it, and on a page with a search box it
// is not in the header at all.
func TestToolsStandAboveTheSearchBox(t *testing.T) {
	s, _, _ := serveTree(t)
	for _, path := range []string{"/index.md", "/a/README.md", "/a/b.go", "/a/", "/index.md?log"} {
		body := get(s.handler(), path).Body.String()
		head, rest, ok := strings.Cut(body, "</header>")
		if !ok {
			t.Errorf("%s: no header", path)
			continue
		}
		if !strings.Contains(head, `<form method="post"`) {
			t.Errorf("%s: no stop form in the header", path)
		}
		if strings.Contains(head, `<span class="menus">`) {
			t.Errorf("%s: tools in the header", path)
		}
		row, _, _ := strings.Cut(rest, "<input")
		if !strings.Contains(row, `<div class="search"><span class="menus">`) || !strings.Contains(row, `<details class="theme">`) {
			t.Errorf("%s: tools not right above the search box", path)
		}
	}
}

// The tools stand in groups: the page in another form, the page
// elsewhere, more, and last its look.
func TestToolsStandInGroups(t *testing.T) {
	row := string(readLayout(t))
	row = row[strings.Index(row, `{{define "menus"}}`):]
	at := -1
	for _, tool := range []string{">raw</a>", ">pdf</summary>", ">rss</a>", ">checkout</a>", ">origin</a>", `class="forge"`, ">more</summary>",
		`class="columns"`, `class="colour"`, `class="theme"`, `class="switch"`} {
		i := strings.Index(row, tool)
		if i <= at {
			t.Errorf("%s stands at %d, not after %d", tool, i, at)
		}
		at = i
	}
}

func readLayout(t *testing.T) []byte {
	b, err := os.ReadFile("assets/layout.html")
	if err != nil {
		t.Fatal(err)
	}
	return b
}
