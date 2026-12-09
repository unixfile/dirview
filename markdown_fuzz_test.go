package dirview

import (
	"net/url"
	"testing"
)

// A doc of any bytes renders as a page, as typst markup and as a list of
// link targets, without a panic. Run it with go test -fuzz, eg
// go test -run '^$' -fuzz '^FuzzMarkdown$' -fuzztime 60s .
func FuzzMarkdown(f *testing.F) {
	for _, s := range []string{
		"# T\n\nText [a](b.md) [[c]] [[c|d]] [[c#e]] ![i](i.png) https://github.com/a/b\n\n> [!NOTE]\n> n\n\n- [ ] t\n\n| a | b |\n|---|:-:|\n| 1 | 2 |\n\n```go\nx\n```\n\nx[^1]\n\n[^1]: f\n\nTerm\n: def\n",
		"[[", "[[]]", "[[|]]", "[[#]]", "> [!", "> [!WARNING]", "[^", "[x]: <>", "<a href=x>", "```dot\ndigraph{}\n```\n", "*_`~", "\\", "# \xff\n",
	} {
		f.Add([]byte(s))
	}
	web := "http://127.31.1.2"
	page, _ := url.Parse("http://127.31.1.1/tree/doc.md")
	missing := func(string) bool { return true }
	image := func(string) string { return "" }
	f.Fuzz(func(t *testing.T, src []byte) {
		if _, err := renderMarkdown(src, missing, &web); err != nil {
			t.Fatalf("render: %v", err)
		}
		typstDoc(src, "doc.md", pdfPages[0], page, missing, image)
		linkTargets("tree/doc.md", src)
	})
}
