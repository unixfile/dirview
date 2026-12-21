package dirview

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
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

// A GitHub account lists its 300 most recently pushed repos, and says
// how many it holds when that is more, or that the count failed; a small
// account costs no count.
// The page lays out in columns, each description in its link's title.
func TestWebListsALargeAccount(t *testing.T) {
	var asked []string
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked = append(asked, r.URL.RequestURI())
		mu.Unlock()
		switch r.URL.Path {
		case "/api/users/big":
			w.Write([]byte(`{"login":"big","public_repos":8543}`))
		case "/api/users/big/repos", "/api/users/hidden/repos":
			if r.URL.Query().Get("sort") != "pushed" {
				t.Errorf("unsorted: %s", r.URL)
			}
			page, _ := strconv.Atoi(r.URL.Query().Get("page"))
			page = max(page, 1)
			var b strings.Builder
			b.WriteString("[")
			for i := range 100 {
				if i > 0 {
					b.WriteString(",")
				}
				fmt.Fprintf(&b, `{"full_name":"%s/r%d","description":"repo %d"}`, strings.Split(r.URL.Path, "/")[3], (page-1)*100+i, (page-1)*100+i)
			}
			b.WriteString("]")
			w.Write([]byte(b.String()))
		case "/api/users/small/repos":
			w.Write([]byte(`[{"full_name":"small/one","description":"just one"}]`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	old := githubAPI
	githubAPI = srv.URL + "/api"
	t.Cleanup(func() { githubAPI = old })
	w := testWeb(t, defaultDisk)

	rec := read(t, w, "/github.com/big")
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, "300 most recently pushed of 8543 repos") ||
		!strings.Contains(body, `href="/github.com/big/r299/"`) || strings.Contains(body, "big/r300/") {
		t.Errorf("large account: %d\n%s", rec.Code, body)
	}
	if !strings.Contains(body, `<body class="dir cols"`) || !strings.Contains(body, `title="repo 7">r7/</a>`) {
		t.Errorf("no column view or no title:\n%s", body)
	}
	mu.Lock()
	n := len(asked)
	mu.Unlock()
	if n != 4 {
		t.Errorf("asked %d times, want three pages and a count: %v", n, asked)
	}

	rec = read(t, w, "/github.com/hidden")
	if body := rec.Body.String(); rec.Code != http.StatusOK || !strings.Contains(body, "300 most recently pushed repos, of a count that failed: 404 Not Found") {
		t.Errorf("a failed count: %d\n%s", rec.Code, body)
	}
	mu.Lock()
	n = len(asked)
	mu.Unlock()

	rec = read(t, w, "/github.com/small")
	if body := rec.Body.String(); rec.Code != http.StatusOK || !strings.Contains(body, "1 repos, listed by") {
		t.Errorf("small account: %d\n%s", rec.Code, body)
	}
	mu.Lock()
	defer mu.Unlock()
	for _, u := range asked[n:] {
		if u == "/api/users/small" {
			t.Errorf("a small account asked for its count: %v", asked[n:])
		}
	}
}
