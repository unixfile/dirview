package dirview

import (
	"net/http"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// API where it answers, and never from the cache.
func TestWebLists(t *testing.T) {
	api := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/users/org/repos" {
			w.Write([]byte(`[{"full_name":"org/tool","description":"a tool"}]`))
			return
		}
		http.NotFound(w, r)
	})
	f := newForge(t, api)
	f.repo(t, "acct/r", map[string]string{"README.md": "x\n"})
	w := testWeb(t, defaultDisk)
	read(t, w, "/"+f.host+"/acct/r/")

	rec := read(t, w, "/"+f.host+"/org")
	if body := rec.Body.String(); rec.Code != http.StatusOK || !strings.Contains(body, `href="/`+f.host+`/org/tool/"`) ||
		!strings.Contains(body, "a tool") || !strings.Contains(body, "the Forgejo API") {
		t.Errorf("API listing: %d\n%s", rec.Code, body)
	}
	rec = read(t, w, "/"+f.host+"/acct")
	if body := rec.Body.String(); rec.Code != http.StatusNotFound || strings.Contains(body, "acct/r") ||
		strings.Contains(body, "cache") {
		t.Errorf("a listing falls back to the cache: %d\n%s", rec.Code, body)
	}
	if rec := read(t, w, "/"+f.host+"/nobody"); rec.Code != http.StatusNotFound {
		t.Errorf("nothing there: %d\n%s", rec.Code, rec.Body)
	}
	// A failed clone leaves nothing in the cache. A forge that keeps
	// repos at one depth clones without a probe.
	depths[f.host] = 3
	t.Cleanup(func() { delete(depths, f.host) })
	if rec := read(t, w, "/"+f.host+"/acct/gone"); rec.Code != http.StatusBadGateway {
		t.Errorf("no repo: %d\n%s", rec.Code, rec.Body)
	}
	if exists(filepath.Join(w.root, f.host, "acct", "gone")) {
		t.Error("a failed read left its directory")
	}
}

// No page names what the cache holds or measures it: not a host's or
// an account's listing, nor the front page, on either kind of server.
// Measuring reads every file of every repo, which took over a minute on a
// cache of some GiB.
func TestWebListsNothingOfTheCache(t *testing.T) {
	f := newForge(t, nil)
	f.repo(t, "acct/r", map[string]string{"README.md": "x\n"})
	w := testWeb(t, defaultDisk)
	read(t, w, "/"+f.host+"/acct/r/")
	// The read's own trim measures the cache; it has ended with the job.
	w.wg.Wait()
	measure := diskUse
	var measured atomic.Int32
	diskUse = func(dir string) int64 {
		measured.Add(1)
		return measure(dir)
	}
	t.Cleanup(func() {
		w.wg.Wait()
		diskUse = measure
	})
	for _, p := range []string{"/" + f.host + "/acct", "/" + f.host} {
		rec := read(t, w, p)
		if body := rec.Body.String(); rec.Code != http.StatusNotFound || strings.Contains(body, "acct/r") {
			t.Errorf("%s: %d\n%s", p, rec.Code, body)
		}
	}
	if body := webGet(w, "/").Body.String(); strings.Contains(body, "acct/r") {
		t.Errorf("the front page names the cache:\n%s", body)
	}
	w.wg.Wait()
	if n := measured.Load(); n != 0 {
		t.Errorf("listings measured %d directories", n)
	}
	w.public, w.srv.public = true, true
	if rec := webGet(w, "/"); rec.Code != http.StatusOK {
		t.Errorf("a public front page: %d", rec.Code)
	}
	if n := measured.Load(); n != 0 {
		t.Errorf("a public front page measured %d directories", n)
	}
}
