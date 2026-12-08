package dirview

import (
	"strings"
	"testing"
)

// A doc reads in columns on request: a doc's header carries the columns
// button, and no other page does, since only a doc takes column view.
func TestDocReadsInColumnsOnRequest(t *testing.T) {
	s, _, _ := serveTree(t)
	const button = `<button class="columns" title="read this doc in columns that scroll sideways, or in one column again" aria-pressed="false">columns</button>`
	for _, c := range []struct {
		path string
		want bool
	}{
		{"/index.md", true},
		{"/a/README.md", true},
		{"/a/b.go", false},
		{"/a/", false},
		{"/index.md?log", false},
	} {
		body := get(s.handler(), c.path).Body.String()
		if got := strings.Contains(body, button); got != c.want {
			t.Errorf("%s: columns button %v, want %v", c.path, got, c.want)
		}
	}
}
