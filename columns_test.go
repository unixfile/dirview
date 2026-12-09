package dirview

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Column view lays out every page that takes it: a doc, a listing in
// either view, and a flat code page whose lines all fit a column. Such a
// page's header carries the columns button and its body the class cols;
// a code page with a longer line, a code page's other views and a
// history keep one column.
func TestColumnViewTakesDocsListingsAndFittingCode(t *testing.T) {
	s, _, dir := serveTree(t)
	for name, body := range map[string]string{
		"wide.go":  "package a\n\nvar s = \"" + strings.Repeat("x", 90) + "\"\n",
		"tabs.go":  "package a\n\n" + strings.Repeat("\t", 12) + "// three tabs too many\n",
		"fit99.go": strings.Repeat("y", 99) + "\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const button = `<button class="columns" title="read in columns that scroll sideways, or in one column again" aria-pressed="false">columns</button>`
	for _, c := range []struct {
		path string
		want bool
	}{
		{"/index.md", true},
		{"/a/README.md", true},
		{"/a/", true},
		{"/a/?details", true},
		{"/a/b.go", true},
		{"/fit99.go", true},
		{"/wide.go", false},
		{"/tabs.go", false},
		{"/a/b.go?scopes", false},
		{"/index.md?log", false},
	} {
		body := get(s.handler(), c.path).Body.String()
		if got := strings.Contains(body, button); got != c.want {
			t.Errorf("%s: columns button %v, want %v", c.path, got, c.want)
		}
		if got := strings.Contains(body, ` cols">`); got != c.want {
			t.Errorf("%s: body class cols %v, want %v", c.path, got, c.want)
		}
	}
}

func TestFitsColumn(t *testing.T) {
	for _, c := range []struct {
		src  string
		want bool
	}{
		{"", true},
		{strings.Repeat("a", 99), true},
		{strings.Repeat("a", 100), false},
		{"\t" + strings.Repeat("a", 91), true},
		{"\t" + strings.Repeat("a", 92), false},
		{"abc\t" + strings.Repeat("a", 91), true},
		{strings.Repeat("a", 99) + "\r\n" + strings.Repeat("b", 99), true},
		{strings.Repeat("é", 99), true},
		{strings.Repeat("é", 100), false},
		{"// " + strings.Repeat("漢", 48), true},
		{"// " + strings.Repeat("漢", 49), false},
		{strings.Repeat("e\u0301", 99), true},
		{strings.Repeat("x\n", 9999), true},
		{strings.Repeat("x\n", 9999) + "x", false},
		{strings.Repeat("x\n", 10000), false},
	} {
		if got := fitsColumn([]byte(c.src)); got != c.want {
			t.Errorf("fitsColumn(%.40q) = %v, want %v", c.src, got, c.want)
		}
	}
}
