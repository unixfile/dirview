package dirview

import (
	"fmt"
	"net/http"
	"strings"
	"time"
)

// edgeHeader tells a CDN in front of a public server how long to hold an
// answer. A browser ignores it and goes by Cache-Control.
const edgeHeader = "CDN-Cache-Control"

// edgeCommit is how long a CDN may hold what one commit decides. The
// page also depends on the build, so a deploy purges the CDN. edgeNow is
// the same for a page that follows the branch; a repo is fetched no more
// often than that.
const (
	edgeCommit = 24 * time.Hour
	edgeNow    = webRefresh
)

// holdAtEdge lets a CDN hold the answer for d. Only a public server's
// handler calls it, and only for an answer that its URL alone decides.
func holdAtEdge(w http.ResponseWriter, d time.Duration) {
	w.Header().Set(edgeHeader, fmt.Sprintf("public, max-age=%d", int(d.Seconds())))
}

// dropFromEdge takes back holdAtEdge.
func dropFromEdge(w http.ResponseWriter) { w.Header().Del(edgeHeader) }

// edge forbids a CDN to hold any answer of next but those a handler gave
// to holdAtEdge. One URL can answer with the confirm page, the reading
// page or the repo, by the visitor's headers and what the server has
// read, so an answer nobody vouched for must not reach the next visitor.
func edge(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(&edgeWriter{ResponseWriter: w}, r)
	})
}

type edgeWriter struct {
	http.ResponseWriter
	wrote bool
}

func (w *edgeWriter) WriteHeader(code int) {
	if !w.wrote && code >= 200 {
		w.wrote = true
		h := w.Header()
		ok := code == http.StatusOK || code == http.StatusNotModified
		cc := h.Get("Cache-Control")
		switch {
		case ok && strings.Contains(cc, "immutable"):
			// The stylesheet and the fonts say it for every cache.
		case !ok || h.Get(edgeHeader) == "" || strings.Contains(cc, "no-store"):
			h.Set(edgeHeader, "no-store")
		}
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *edgeWriter) Write(b []byte) (int, error) {
	if !w.wrote {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(b)
}

// Flush lets a page's stream through.
func (w *edgeWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *edgeWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// holdTree lets a CDN hold an answer from t: what a commit decides for
// long, and anything else for as long as a fetch counts as fresh. While a
// fetch runs nothing is held, since the answer is about to change. render
// narrows this for a page.
func (t *tree) holdTree(w http.ResponseWriter) {
	switch {
	case !t.public:
	case t.at != nil:
		holdAtEdge(w, edgeCommit)
	case t.web == nil || t.web.status() != fetchingStatus:
		holdAtEdge(w, edgeNow)
	}
}

// holdPage is holdTree for a page, and reports whether a CDN may hold it.
// A commit's page is the same on any day, unless its header tells of a
// failed fetch.
func (t *tree) holdPage(w http.ResponseWriter, status int, p page) bool {
	if !t.public || status != http.StatusOK || p.Fetching {
		dropFromEdge(w)
		return false
	}
	if t.at != nil || p.Kind == "commit" && p.Status == "" {
		holdAtEdge(w, edgeCommit)
	} else {
		holdAtEdge(w, edgeNow)
	}
	return true
}
