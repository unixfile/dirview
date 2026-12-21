package dirview

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Column view lays out every page that takes it: a doc, a listing in
// either view, and a flat code page, whose column is as wide as its
// longest line. Such a page's header carries the columns button and its
// body the class cols; a code page's scopes view and a history keep one
// column.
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
		{"/wide.go", true},
		{"/tabs.go", true},
		{"/a/b.go?scopes", false},
		{"/index.md?log", false},
	} {
		body := get(s.handler(), c.path).Body.String()
		if got := strings.Contains(body, button); got != c.want {
			t.Errorf("%s: columns button %v, want %v", c.path, got, c.want)
		}
		if got := strings.Contains(body, ` cols"`); got != c.want {
			t.Errorf("%s: body class cols %v, want %v", c.path, got, c.want)
		}
	}
}

// A code page's body carries its column's width in cells, its longest
// line, at least 99 cells, and a line's number, for the stylesheet and
// the script.
func TestCodePageCarriesItsCells(t *testing.T) {
	s, _, dir := serveTree(t)
	for name, body := range map[string]string{
		"wide.go":  "package a\n\nvar s = \"" + strings.Repeat("x", 150) + "\"\n",
		"tabs.go":  "package a\n\n" + strings.Repeat("\t", 12) + "// three\n",
		"short.go": "package a\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for path, want := range map[string]string{
		"/wide.go":  `<body class="code cols" data-cells="165" style="--cells: 165">`,
		"/tabs.go":  `<body class="code cols" data-cells="109" style="--cells: 109">`,
		"/short.go": `<body class="code cols" data-cells="104" style="--cells: 104">`,
		"/index.md": `<body class="doc cols">`,
	} {
		if body := get(s.handler(), path).Body.String(); !strings.Contains(body, want) {
			t.Errorf("%s: no %s", path, want)
		}
	}
}

func TestCodeWidth(t *testing.T) {
	for _, c := range []struct {
		src   string
		width int
		ok    bool
	}{
		{"", 0, true},
		{strings.Repeat("a", 99), 99, true},
		{strings.Repeat("a", 150) + "\nb", 150, true},
		{"\t" + strings.Repeat("a", 91), 99, true},
		{"abc\t" + strings.Repeat("a", 92), 100, true},
		{strings.Repeat("a", 99) + "\r\n" + strings.Repeat("b", 99), 99, true},
		{strings.Repeat("é", 100), 100, true},
		{"// " + strings.Repeat("漢", 49), 101, true},
		{strings.Repeat("e\u0301", 99), 99, true},
		{strings.Repeat("x\n", 9999), 1, true},
		{strings.Repeat("x\n", 9999) + "x", 0, false},
		{strings.Repeat("x\n", 10000), 0, false},
	} {
		if width, ok := codeWidth([]byte(c.src)); width != c.width || ok != c.ok {
			t.Errorf("codeWidth(%.40q) = %d, %v, want %d, %v", c.src, width, ok, c.width, c.ok)
		}
	}
}

// A tree page takes column view too, as bug report 12 asked: its header
// carries the columns button and its body the class cols.
func TestColumnViewTakesTreePages(t *testing.T) {
	fakeSyntax(t)
	s, _, dir := serveTree(t)
	os.WriteFile(filepath.Join(dir, "f.go"), []byte("func f() {\n\treturn\n}\n"), 0o644)
	body := get(s.handler(), "/f.go?tree").Body.String()
	if !strings.Contains(body, `<div class="syntax"`) || !strings.Contains(body, `<body class="tree cols"`) || !strings.Contains(body, `<button class="columns"`) {
		t.Errorf("tree page without column view:\n%s", body)
	}
}
