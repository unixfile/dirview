package dirview

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	edgeDay  = "public, max-age=86400"
	edgeFive = "public, max-age=300"
	edgeNone = "no-store"
)

// checkEdge asks for path and compares what a CDN is told.
func checkEdge(t *testing.T, h http.Handler, path string, status int, want string, hdr ...string) *httptest.ResponseRecorder {
	t.Helper()
	rec := get(h, path, hdr...)
	if got := rec.Header().Get(edgeHeader); rec.Code != status || got != want {
		t.Errorf("%s: status %d, %s %q, want %d, %q", path, rec.Code, edgeHeader, got, status, want)
	}
	return rec
}

// A public server lets a CDN hold what a commit decides for a day and the
// rest of a tree for five minutes. Errors, redirects and answers to what
// a reader typed are never held.
func TestEdgeLifetimes(t *testing.T) {
	s, dir := repoTree(t)
	s.public, s.trees[0].public = true, true
	h := s.handler()
	first := head(t, dir, "HEAD~1")
	at := "/@" + stardatesIn(t.Context(), dir).byHash[first] + "/"
	for _, c := range []struct {
		path   string
		status int
		want   string
	}{
		{"/", 200, edgeFive},
		{"/index.md", 200, edgeFive},
		{"/a/b.go", 200, edgeFive},
		{"/a/b.go?raw", 200, edgeFive},
		{"/?log", 200, edgeFive},
		{"/?log=rss", 200, edgeFive},
		{"/?timeline", 200, edgeFive},
		{"/?commit=" + first, 200, edgeDay},
		{at, 200, edgeDay},
		{at + "index.md", 200, edgeDay},
		{at + "a/b.go?raw", 200, edgeDay},
		{"/missing", 404, edgeNone},
		{at + "missing", 404, edgeNone},
		{"/?commit=0000000", 404, edgeNone},
		{"/@0000000/", 404, edgeNone},
		{"/@" + first + "/", 301, edgeNone},
		{"/a", 301, edgeNone},
		{"/?search=b", 200, edgeNone},
		{"/index.md?backlinks", 200, edgeNone},
		{"/?state", 200, edgeNone},
		{ownPath + "style.0.css", 404, edgeNone},
		{styleURL, 200, ""},
	} {
		checkEdge(t, h, c.path, c.status, c.want)
	}
	// A 304 renews the copy the CDN holds.
	tag := get(h, "/index.md").Header().Get("ETag")
	checkEdge(t, h, "/index.md", http.StatusNotModified, edgeFive, "If-None-Match", tag)
}

// Only a public server speaks to a CDN.
func TestEdgeIsPublicOnly(t *testing.T) {
	s, _ := repoTree(t)
	for _, shared := range []bool{false, true} {
		s.shared, s.trees[0].shared = shared, shared
		for _, p := range []string{"/", "/index.md", "/a/b.go?raw", "/?log", "/missing", styleURL} {
			if v, ok := get(s.handler(), p).Header()[http.CanonicalHeaderKey(edgeHeader)]; ok {
				t.Errorf("shared %v, %s: %s %q", shared, p, edgeHeader, v)
			}
		}
	}
}

// One URL answers with the confirm page, the reading page and then the
// repo. A CDN holds the repo alone, and nothing while a fetch runs.
func TestEdgeHoldsNoPassingState(t *testing.T) {
	f := newForge(t, nil)
	f.repo(t, "acct/r", map[string]string{"README.md": "x\n"})
	depths[f.host] = 3
	t.Cleanup(func() { delete(depths, f.host) })
	w := testWeb(t, defaultDisk)
	w.public, w.srv.public = true, true
	w.srv.live = newLive()
	t.Cleanup(w.srv.live.close)
	h := w.srv.handler()
	p := "/" + f.host + "/acct/r/"
	if rec := checkEdge(t, h, p, 200, edgeNone); !strings.Contains(rec.Body.String(), "A crawler starts no read here") {
		t.Errorf("no confirm page:\n%s", rec.Body)
	}
	if rec := checkEdge(t, h, p, http.StatusAccepted, edgeNone, "Sec-Fetch-Site", "none"); holdsStream(rec) == false {
		t.Error("the reading page holds no stream, so it never turns into the repo")
	}
	if rec := read(t, w, p); rec.Code != http.StatusOK {
		t.Fatalf("read: %d\n%s", rec.Code, rec.Body)
	}
	// A page from a CDN that held a stream would reload forever.
	if rec := checkEdge(t, h, p, 200, edgeFive); holdsStream(rec) {
		t.Error("a page a CDN holds has a stream")
	}
	commit := p + "?commit=" + head(t, filepath.Join(w.root, f.host, "acct", "r", ".git"), "HEAD")
	checkEdge(t, h, commit, 200, edgeDay)

	r := w.repos[f.host+"/acct/r"]
	set := func(fetching bool, failed string) {
		r.mu.Lock()
		r.fetching, r.failed, r.tried = fetching, failed, time.Now()
		r.mu.Unlock()
	}
	set(true, "")
	if rec := checkEdge(t, h, p, 200, edgeNone); !holdsStream(rec) {
		t.Error("a page shown during a fetch holds no stream, so it misses the new commit")
	}
	for _, q := range []string{"README.md", "README.md?raw", "?timeline"} {
		checkEdge(t, h, p+q, 200, edgeNone)
	}
	checkEdge(t, h, commit, 200, edgeNone)
	// The header tells of the failure, which a commit's page must not
	// keep for a day.
	set(false, "no route")
	checkEdge(t, h, p, 200, edgeFive)
	checkEdge(t, h, commit, 200, edgeFive)
	set(false, "")
	checkEdge(t, h, p+"?status", 200, edgeNone)
	checkEdge(t, h, "/", 200, edgeFive)
	checkEdge(t, h, "/robots.txt", 200, edgeNone)
	checkEdge(t, h, "/favicon.ico", 404, edgeNone)
}

func holdsStream(rec *httptest.ResponseRecorder) bool {
	return strings.Contains(rec.Body.String(), `data-live="/`)
}

// A stream passes through to the page as it is sent.
func TestEdgeStreams(t *testing.T) {
	s, _, _ := serveTree(t)
	s.public = true
	s.live = newLive()
	t.Cleanup(s.live.close)
	srv := httptest.NewServer(s.handler())
	t.Cleanup(srv.Close)
	resp, err := http.Get(srv.URL + ownPath + "live?path=/&v=old")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b := make([]byte, 64)
	n, _ := resp.Body.Read(b)
	if got := resp.Header.Get(edgeHeader); got != edgeNone || !strings.HasPrefix(string(b[:n]), "retry:") {
		t.Errorf("%s %q, stream %q", edgeHeader, got, b[:n])
	}
}

// A listing of a public tree never waits for git status, which says
// nothing of a commit and made two answers for one page.
func TestPublicListingHasOneState(t *testing.T) {
	s, dir := repoTree(t)
	s.public, s.trees[0].public = true, true
	defer func(w time.Duration) { stateWait = w }(stateWait)
	stateWait = 0
	os.WriteFile(filepath.Join(dir, "index.md"), []byte("# Changed\n"), 0o644)
	if body := get(s.handler(), "/").Body.String(); strings.Contains(body, "data-state") || !strings.Contains(body, ">current</span>") {
		t.Errorf("the listing's state:\n%s", body)
	}
}
