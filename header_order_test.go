package dirview

import (
	"strings"
	"testing"
)

// The stop button ends the header: the theme menu sits with the small
// tools before it, not after it. Bug reports 15 and 17 found the theme
// menu right of Delete lock.
func TestStopButtonEndsTheHeader(t *testing.T) {
	s, _, _ := serveTree(t)
	for _, path := range []string{"/index.md", "/a/README.md", "/a/b.go", "/a/", "/index.md?log"} {
		body := get(s.handler(), path).Body.String()
		theme := strings.Index(body, `<details class="theme">`)
		stop := strings.Index(body, `<form method="post"`)
		if theme < 0 || stop < 0 {
			t.Errorf("%s: theme menu at %d, stop form at %d; want both", path, theme, stop)
			continue
		}
		if theme > stop {
			t.Errorf("%s: theme menu after the stop form", path)
		}
	}
}
