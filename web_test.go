package dirview

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// forge serves the bare repos below its root over git's smart HTTP, as a
// forge does, with partial clone allowed. api answers other paths, or nil
// for 404.
type forge struct {
	root string
	host string // host:port, as a URL on the web address names it
	work map[string]string
	// packs counts git's requests for objects
	packs atomic.Int32
	// Repos below the account private ask for the login auth, an
	// Authorization header, as a forge asks for a private repo's.
	private, auth string
}

func newForge(t *testing.T, api http.Handler) *forge {
	t.Helper()
	needGit(t)
	gitPath, _ := exec.LookPath("git")
	f := &forge{root: t.TempDir(), work: map[string]string{}}
	backend := &cgi.Handler{Path: gitPath, Args: []string{"http-backend"},
		Env: []string{"GIT_PROJECT_ROOT=" + f.root, "GIT_HTTP_EXPORT_ALL=1"}, Stderr: io.Discard}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/info/refs") || strings.HasSuffix(r.URL.Path, "/git-upload-pack") {
			if f.private != "" && strings.HasPrefix(r.URL.Path, "/"+f.private+"/") && r.Header.Get("Authorization") != f.auth {
				http.Error(w, "login", http.StatusUnauthorized)
				return
			}
			if strings.HasSuffix(r.URL.Path, "/git-upload-pack") {
				f.packs.Add(1)
			}
			backend.ServeHTTP(w, r)
			return
		}
		if api != nil {
			api.ServeHTTP(w, r)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)
	f.host = strings.TrimPrefix(srv.URL, "http://")
	old := webScheme
	webScheme = "http"
	t.Cleanup(func() { webScheme = old })
	return f
}

// repo makes the bare repo name with files committed, and returns its
// commit.
func (f *forge) repo(t *testing.T, name string, files map[string]string) string {
	t.Helper()
	work, ok := f.work[name]
	if !ok {
		work = t.TempDir()
		f.work[name] = work
		bare := filepath.Join(f.root, filepath.FromSlash(name))
		for _, args := range [][]string{
			{"init", "-q", "--bare", "-b", "main", bare},
			{"-C", bare, "config", "uploadpack.allowFilter", "true"},
			{"-C", bare, "config", "uploadpack.allowAnySHA1InWant", "true"},
			{"init", "-q", "-b", "main", work},
			{"-C", work, "remote", "add", "origin", bare},
		} {
			if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
				t.Fatalf("git %v: %v\n%s", args, err, out)
			}
		}
	}
	for p, body := range files {
		os.MkdirAll(filepath.Dir(filepath.Join(work, p)), 0o755)
		os.WriteFile(filepath.Join(work, p), []byte(body), 0o644)
	}
	commitAll(t, work, "change "+name)
	if out, err := exec.Command("git", "-C", work, "push", "-q", "origin", "main").CombinedOutput(); err != nil {
		t.Fatalf("git push: %v\n%s", err, out)
	}
	out, _ := exec.Command("git", "-C", work, "rev-parse", "HEAD").Output()
	return strings.TrimSpace(string(out))
}

func testWeb(t *testing.T, limit int64) *web {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	old := cacheRoot
	w, err := newWeb(ctx, t.TempDir(), limit)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cancel()
		w.wg.Wait()
		cacheRoot = old
	})
	return w
}

// webGet asks the web address for path.
// webGet asks as a browser does for a URL typed in, with Sec-Fetch-Site
// none; hdr can set it to another value, or to "" for a client that sends
// none.
func webGet(w *web, path string, hdr ...string) *httptest.ResponseRecorder {
	return get(w.srv.handler(), path, append([]string{"Host", "127.31.1.2", "Sec-Fetch-Site", "none"}, hdr...)...)
}

// read visits path, which starts reading its repo, and waits for the page.
func read(t *testing.T, w *web, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := webGet(w, path)
	for end := time.Now().Add(20 * time.Second); rec.Code == http.StatusAccepted && time.Now().Before(end); {
		time.Sleep(20 * time.Millisecond)
		rec = webGet(w, path)
	}
	return rec
}

func TestWebReadsARepoOnTheVisit(t *testing.T) {
	f := newForge(t, nil)
	first := f.repo(t, "acct/docs", map[string]string{"README.md": "# Old\n", "guide/a.md": "Guide text\n"})
	f.repo(t, "acct/docs", map[string]string{"README.md": "# New\n"})
	w := testWeb(t, defaultDisk)
	path := "/" + f.host + "/acct/docs/guide/a.md"

	rec := webGet(w, path)
	if rec.Code != http.StatusAccepted || !strings.Contains(rec.Body.String(), "reading") {
		t.Fatalf("first visit: %d\n%s", rec.Code, rec.Body)
	}
	// A second page of the repo starts a job of its own, and the two
	// serve one tree.
	webGet(w, "/"+f.host+"/acct/docs/README.md")
	read(t, w, "/"+f.host+"/acct/docs/README.md")
	rec = read(t, w, path)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Guide text") {
		t.Fatalf("after reading: %d\n%s", rec.Code, rec.Body)
	}
	if n := len(w.srv.list()); n != 1 {
		t.Errorf("%d trees serve one repo", n)
	}
	// The header names no commit, since the timeline does, and says
	// nothing of the fetch until one fails.
	r := w.repos[f.host+"/acct/docs"]
	if body := rec.Body.String(); strings.Contains(body, `class="age"`) {
		t.Errorf("the header says something while fetches work:\n%s", body)
	}
	r.mu.Lock()
	fetched := r.fetched
	r.fetched, r.tried, r.failed = time.Now(), time.Now(), "no route"
	r.mu.Unlock()
	if body := webGet(w, path).Body.String(); !strings.Contains(body, `<span class="age">fetched `+clock(time.Now())+" · fetch at ") {
		t.Errorf("a failed fetch hides when the copy was fetched:\n%s", body)
	}
	r.mu.Lock()
	r.fetched, r.failed = fetched, ""
	r.mu.Unlock()
	if strings.Contains(rec.Body.String(), "Delete lock") {
		t.Error("a repo on the web address has a Delete lock button")
	}
	// The worktree lacks the first commit's blobs; its diff fetches them.
	rec = webGet(w, "/"+f.host+"/acct/docs/README.md?commit="+first)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "# Old") {
		t.Errorf("first commit's diff: %d\n%s", rec.Code, rec.Body)
	}
	// A version shows the repo as it was, fetching the old file; a hash
	// redirects to the commit's stardate, and the old address, @ below the
	// repo, to the version on its name.
	rec = webGet(w, "/"+f.host+"/acct/docs/@"+first[:7]+"/README.md")
	for i := 0; i < 3 && rec.Code == http.StatusMovedPermanently; i++ {
		rec = webGet(w, rec.Header().Get("Location"))
	}
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Old</h1>") {
		t.Errorf("first commit's version: %d\n%s", rec.Code, rec.Body)
	}
	if rec := webGet(w, "/"+f.host+"/acct/docs.git"); rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != "/"+f.host+"/acct/docs" {
		t.Errorf(".git: %d %s", rec.Code, rec.Header().Get("Location"))
	}
	if rec := webGet(w, "/"+f.host+"/acct/docs"); rec.Code != http.StatusFound || rec.Header().Get("Location") != "/"+f.host+"/acct/docs/" {
		t.Errorf("repo without slash: %d %s", rec.Code, rec.Header().Get("Location"))
	}
	// A cache deleted under the server is read again.
	os.RemoveAll(filepath.Join(w.root, f.host))
	if rec := webGet(w, path); rec.Code != http.StatusAccepted {
		t.Errorf("after the cache went: %d", rec.Code)
	}
	if rec := read(t, w, path); rec.Code != http.StatusOK {
		t.Errorf("read again: %d\n%s", rec.Code, rec.Body)
	}
}

// A version's listing fetches the files its partial clone lacks in one
// request, where ls-tree -l would fetch them one by one for their sizes.
func TestWebVersionFetchesADirectoryAtOnce(t *testing.T) {
	f := newForge(t, nil)
	files := map[string]string{}
	for _, n := range []string{"a", "b", "c", "d", "e"} {
		files["src/"+n+".go"] = "package " + n + "\n"
	}
	first := f.repo(t, "acct/code", files)
	for p := range files {
		files[p] += "// changed\n"
	}
	f.repo(t, "acct/code", files)
	w := testWeb(t, defaultDisk)
	if rec := read(t, w, "/"+f.host+"/acct/code/"); rec.Code != http.StatusOK {
		t.Fatalf("head: %d\n%s", rec.Code, rec.Body)
	}
	before := f.packs.Load()
	rec := webGet(w, "/"+f.host+"/acct/code@"+first[:12]+"/src/")
	for i := 0; i < 3 && rec.Code == http.StatusMovedPermanently; i++ {
		rec = webGet(w, rec.Header().Get("Location"))
	}
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "e.go") {
		t.Fatalf("first commit's src/: %d\n%s", rec.Code, rec.Body)
	}
	if n := f.packs.Load() - before; n != 1 {
		t.Errorf("the listing took %d requests, want 1", n)
	}
}

// A link pinned to a commit, eg in a doc on the web address, opens that
// version of a repo not yet read: the visit reads the repo, not a repo
// named fzf@26ff936. A repo on disk but not yet served loads without a
// read.
func TestWebVersionOfARepoNotYetRead(t *testing.T) {
	f := newForge(t, nil)
	first := f.repo(t, "acct/r", map[string]string{"README.md": "# Old\n"})
	f.repo(t, "acct/r", map[string]string{"README.md": "# New\n"})
	depths[f.host] = 3
	t.Cleanup(func() { delete(depths, f.host) })
	w := testWeb(t, defaultDisk)
	path := "/" + f.host + "/acct/r@" + first[:7] + "/README.md"
	rec := read(t, w, path)
	for i := 0; i < 3 && rec.Code == http.StatusMovedPermanently; i++ {
		rec = webGet(w, rec.Header().Get("Location"))
	}
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Old") {
		t.Fatalf("first commit's README.md: %d\n%s", rec.Code, rec.Body)
	}
	w.forget(w.repos[f.host+"/acct/r"])
	before := f.packs.Load()
	rec = webGet(w, path)
	for i := 0; i < 3 && rec.Code == http.StatusMovedPermanently; i++ {
		rec = webGet(w, rec.Header().Get("Location"))
	}
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Old") {
		t.Errorf("a version of a repo on disk: %d\n%s", rec.Code, rec.Body)
	}
	if n := f.packs.Load() - before; n != 0 || len(w.jobs) != 0 {
		t.Errorf("a version of a repo on disk took %d requests and %d jobs, want 0", n, len(w.jobs))
	}
}

func TestUnversioned(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"github.com/a/fzf@26ff936/BUILD.md", "github.com/a/fzf/BUILD.md"},
		{"github.com/a/fzf@261024.4", "github.com/a/fzf"},
		{"git.suckless.org/dwm@26ff936", "git.suckless.org/dwm"},
		{"github.com/a/fzf/BUILD.md", "github.com/a/fzf/BUILD.md"},
		{"github.com/a/fzf@main/BUILD.md", "github.com/a/fzf@main/BUILD.md"},
		{"github.com/a/@26ff936", "github.com/a/@26ff936"},
	} {
		if got := strings.Join(unversioned(strings.Split(c.in, "/")), "/"); got != c.want {
			t.Errorf("%s: %s, want %s", c.in, got, c.want)
		}
	}
}

// A click on a link in the user's own docs starts a first read, though the
// default address is another site to the browser. A load without a click,
// another site's click and a public server still ask.
func TestWebReadsOnAClickFromHome(t *testing.T) {
	f := newForge(t, nil)
	f.repo(t, "acct/r", map[string]string{"README.md": "x\n"})
	w := testWeb(t, defaultDisk)
	w.srv.homeURL = "http://127.31.1.1:8080" + basePath
	visit := func(referer, user string) int {
		return webGet(w, "/"+f.host+"/acct/r/", "Sec-Fetch-Site", "cross-site", "Referer", referer, "Sec-Fetch-User", user).Code
	}
	for _, c := range [][2]string{{"http://127.31.1.1:8080/", ""}, {"https://example.com/", "?1"}, {"", "?1"}, {"http://127.31.1.1:80800/", "?1"}} {
		if code := visit(c[0], c[1]); code != http.StatusOK || len(w.jobs) != 0 {
			t.Errorf("referer %q, user %q: %d, %d jobs", c[0], c[1], code, len(w.jobs))
		}
	}
	w.public = true
	if code := visit("http://127.31.1.1:8080/", "?1"); code != http.StatusOK || len(w.jobs) != 0 {
		t.Errorf("public: %d, %d jobs", code, len(w.jobs))
	}
	w.public = false
	if code := visit("http://127.31.1.1:8080/", "?1"); code != http.StatusAccepted {
		t.Errorf("a click from home: %d", code)
	}
}

// Another site cannot make the browser download a repo.
func TestWebAsksWhenAnotherSiteSends(t *testing.T) {
	f := newForge(t, nil)
	f.repo(t, "acct/r", map[string]string{"README.md": "x\n"})
	w := testWeb(t, defaultDisk)
	rec := webGet(w, "/"+f.host+"/acct/r/", "Sec-Fetch-Site", "cross-site")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Another site sent you here") {
		t.Fatalf("cross-site: %d\n%s", rec.Code, rec.Body)
	}
	if len(w.jobs) != 0 {
		t.Error("a cross-site visit started a job")
	}
	// The page runs the script, which keeps the link's fragment, but
	// holds no stream that could reload it into a fetch.
	if body := rec.Body.String(); !strings.Contains(body, `<script data-live="">`) {
		t.Errorf("confirm page script: %s", body)
	}
	if rec := do(w.srv.handler(), "POST", "/"+f.host+"/acct/r", "Host", "127.31.1.2", "Sec-Fetch-Site", "cross-site"); rec.Code != http.StatusForbidden || len(w.jobs) != 0 {
		t.Errorf("another site's post: %d, %d jobs", rec.Code, len(w.jobs))
	}
	if rec := webGet(w, "/"+f.host+"/acct/r/", "Sec-Fetch-Site", "same-origin"); rec.Code != http.StatusAccepted {
		t.Errorf("same-origin: %d", rec.Code)
	}
}

// A path that names no repo lists the account's repos: from the forge's
// A public server shows a stranger nothing of the machine and nothing of
// what others read: no cache at / or in a listing, no path of the machine,
// no bug button, and it answers to any name.
func TestWebPublic(t *testing.T) {
	f := newForge(t, nil)
	f.repo(t, "acct/r", map[string]string{"README.md": "x\n"})
	w := testWeb(t, defaultDisk)
	w.public, w.srv.public = true, true
	// The forge listens on loopback, which a public server's listings
	// refuse; here it stands for the open internet.
	open := reachable
	reachable = func(netip.Addr) bool { return true }
	t.Cleanup(func() { reachable = open })
	get := func(path string) *httptest.ResponseRecorder {
		return get(w.srv.handler(), path, "Host", "visitor.example.org", "Sec-Fetch-Site", "none")
	}
	rec := get("/" + f.host + "/acct/r/")
	if rec.Code != http.StatusAccepted || strings.Contains(rec.Body.String(), w.root) ||
		strings.Contains(rec.Body.String(), tildePath(w.root)) {
		t.Errorf("reading page on any host: %d\n%s", rec.Code, rec.Body)
	}
	read(t, w, "/"+f.host+"/acct/r/")
	if body := get("/").Body.String(); strings.Contains(body, "acct/r") || strings.Contains(body, "The cache") {
		t.Errorf("the root shows the cache:\n%s", body)
	}
	if rec := read(t, w, "/"+f.host+"/acct"); rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), "acct/r") {
		t.Errorf("a listing falls back to the cache: %d\n%s", rec.Code, rec.Body)
	}
	// With no source that answered, the page names none and counts nothing.
	if body := read(t, w, "/"+f.host+"/acct").Body.String(); strings.Contains(body, "listed by") ||
		strings.Contains(body, "0 repos") || !strings.Contains(body, "Asked at ") || !strings.Contains(body, "Failed: ") {
		t.Errorf("a path no source lists:\n%s", body)
	}
	if rec := get("/" + f.host + "/acct/r/README.md"); rec.Code != http.StatusOK {
		t.Errorf("a cached repo: %d\n%s", rec.Code, rec.Body)
	}
	if got := w.where(filepath.Join(w.root, "h", "a", "r", ".git")); got != "cache/h/a/r/.git" {
		t.Errorf("a cache path reads %s", got)
	}
	// git's error names the path it was given.
	depths[f.host] = 3
	t.Cleanup(func() { delete(depths, f.host) })
	if rec := read(t, w, "/"+f.host+"/acct/gone"); rec.Code != http.StatusBadGateway || strings.Contains(rec.Body.String(), w.root) {
		t.Errorf("a failed clone: %d\n%s", rec.Code, rec.Body)
	}
	old := bugOff
	bugOff = true
	t.Cleanup(func() { bugOff = old })
	if rec := do(w.srv.handler(), "POST", ownPath+"bug", "Host", "visitor.example.org"); rec.Code == http.StatusOK {
		t.Errorf("bug report: %d", rec.Code)
	}
}

func TestWebEndpoint(t *testing.T) {
	ep, _ := endpointFor("", 1001)
	if w, ok := webEndpoint(ep, 1001); !ok || w.String() != "127.31.1.2:"+ep.String()[len("127.31.1.1:"):] {
		t.Errorf("default: %v %v", w, ok)
	}
	other, _ := endpointFor("127.31.1.5", 1001)
	if _, ok := webEndpoint(other, 1001); ok {
		t.Error("a server on another address serves the web")
	}
}

// A public server counts a visitor by address, or, behind a proxy on
// loopback, by the address the proxy appended; IPv6 by its /64. With
// --visitor-header, the address in that header comes first, from a proxy
// on loopback alone.
func TestVisitor(t *testing.T) {
	const cf = "CF-Connecting-IP"
	for _, c := range []struct{ header, remote, xff, cf, want string }{
		{"", "198.51.100.7:4000", "", "", "198.51.100.7/32"},
		{"", "198.51.100.7:4000", "203.0.113.9", "", "198.51.100.7/32"},
		{"", "127.0.0.1:4000", "203.0.113.9", "", "203.0.113.9/32"},
		{"", "127.0.0.1:4000", "10.0.0.1, 203.0.113.9", "", "203.0.113.9/32"},
		{"", "127.0.0.1:4000", "", "", "127.0.0.1/32"},
		{"", "[::1]:4000", "2001:db8:1:2:3:4:5:6", "", "2001:db8:1:2::/64"},
		{"", "[2001:db8:1:2:3:4:5:6]:4000", "", "", "2001:db8:1:2::/64"},
		{"", "[::ffff:198.51.100.7]:4000", "", "", "198.51.100.7/32"},
		// Without the option anyone may send the header, so it counts
		// for nothing.
		{"", "127.0.0.1:4000", "203.0.113.9", "192.0.2.1", "203.0.113.9/32"},
		{cf, "127.0.0.1:4000", "192.0.2.1, 203.0.113.9", "192.0.2.1", "192.0.2.1/32"},
		{cf, "127.0.0.1:4000", "", "192.0.2.1", "192.0.2.1/32"},
		{cf, "[::1]:4000", "203.0.113.9", "2001:db8:1:2:3:4:5:6", "2001:db8:1:2::/64"},
		{cf, "198.51.100.7:4000", "", "192.0.2.1", "198.51.100.7/32"},
		{cf, "127.0.0.1:4000", "203.0.113.9", "", "203.0.113.9/32"},
		{cf, "127.0.0.1:4000", "203.0.113.9", "no address", "203.0.113.9/32"},
		{cf, "127.0.0.1:4000", "", "no address", "127.0.0.1/32"},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = c.remote
		if c.xff != "" {
			r.Header.Set("X-Forwarded-For", c.xff)
		}
		if c.cf != "" {
			r.Header.Set(cf, c.cf)
		}
		w := &web{visitorHeader: c.header}
		if got := w.visitor(r).String(); got != c.want {
			t.Errorf("%+v: %s", c, got)
		}
	}
}

// A public server lets one address start visitorJobs reads an hour;
// another address and a cached repo are not limited.
func TestWebPublicLimits(t *testing.T) {
	f := newForge(t, nil)
	f.repo(t, "acct/r", map[string]string{"README.md": "x\n"})
	depths[f.host] = 3
	t.Cleanup(func() { delete(depths, f.host) })
	w := testWeb(t, defaultDisk)
	w.public, w.srv.public = true, true
	from := func(addr, path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", path, nil)
		req.RemoteAddr = addr
		req.Header.Set("Sec-Fetch-Site", "none")
		rec := httptest.NewRecorder()
		w.srv.handler().ServeHTTP(rec, req)
		return rec
	}
	if rec := read(t, w, "/"+f.host+"/acct/r/"); rec.Code != http.StatusOK {
		t.Fatalf("first read: %d\n%s", rec.Code, rec.Body)
	}
	for i := 1; i < visitorJobs; i++ {
		if rec := read(t, w, fmt.Sprintf("/%s/acct/gone%d", f.host, i)); rec.Code != http.StatusBadGateway {
			t.Fatalf("read %d: %d\n%s", i, rec.Code, rec.Body)
		}
	}
	rec := webGet(w, "/"+f.host+"/acct/one-more")
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" || !strings.Contains(rec.Body.String(), "20 reads") {
		t.Errorf("read over the limit: %d, Retry-After %q\n%s", rec.Code, rec.Header().Get("Retry-After"), rec.Body)
	}
	if rec := webGet(w, "/"+f.host+"/acct/r/README.md"); rec.Code != http.StatusOK {
		t.Errorf("a cached repo over the limit: %d", rec.Code)
	}
	if rec := from("198.51.100.7:4000", "/"+f.host+"/acct/one-more"); rec.Code != http.StatusAccepted {
		t.Errorf("another address: %d\n%s", rec.Code, rec.Body)
	}
}

// A visit to a path in a repo being read joins the read and counts for
// nothing; under --public an address's second read waits for its first,
// where it was refused before. The test holds the clones on a full slot.
func TestWebSecondReadWaitsAndAVisitJoins(t *testing.T) {
	f := newForge(t, nil)
	f.repo(t, "acct/a", map[string]string{"README.md": "# A\n"})
	f.repo(t, "acct/b", map[string]string{"README.md": "# B\n"})
	depths[f.host] = 3
	t.Cleanup(func() { delete(depths, f.host) })
	w := testWeb(t, defaultDisk)
	w.public, w.srv.public = true, true
	w.slots = make(chan struct{}, 1)
	w.slots <- struct{}{}
	from := func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", path, nil)
		req.RemoteAddr = "203.0.113.9:4000"
		req.Host = "127.31.1.2"
		req.Header.Set("Sec-Fetch-Site", "none")
		rec := httptest.NewRecorder()
		w.srv.handler().ServeHTTP(rec, req)
		return rec
	}
	a, b := "/"+f.host+"/acct/a/", "/"+f.host+"/acct/b/"
	if rec := from(a); rec.Code != http.StatusAccepted {
		t.Fatalf("first read: %d\n%s", rec.Code, rec.Body)
	}
	rec := from(a + "README.md")
	if rec.Code != http.StatusAccepted || !strings.Contains(rec.Body.String(), "This page waits for the read") ||
		!strings.Contains(rec.Body.String(), "<title>reading "+f.host+"/acct/a/README.md</title>") {
		t.Errorf("a path in the repo being read: %d\n%s", rec.Code, rec.Body)
	}
	// A version of the repo joins too.
	if rec := from("/" + f.host + "/acct/a@1234567/README.md"); rec.Code != http.StatusAccepted || !strings.Contains(rec.Body.String(), "This page waits for the read") {
		t.Errorf("a version of the repo being read: %d\n%s", rec.Code, rec.Body)
	}
	if rec := from(b); rec.Code != http.StatusAccepted {
		t.Fatalf("a second read at once: %d\n%s", rec.Code, rec.Body)
	}
	busy, _ := netip.MustParseAddr("203.0.113.9").Prefix(32)
	w.mu.Lock()
	jobs, counted := len(w.jobs), len(w.visitors[busy])
	w.mu.Unlock()
	if jobs != 2 || counted != 2 {
		t.Errorf("%d jobs, %d counted, want 2 and 2: a joined visit starts and counts nothing", jobs, counted)
	}
	waiting := func() bool {
		body := from(b).Body.String()
		return strings.Contains(body, "waiting: one read at a time from one address, and /"+f.host+"/acct/a goes first")
	}
	for end := time.Now().Add(5 * time.Second); !waiting() && time.Now().Before(end); {
		time.Sleep(10 * time.Millisecond)
	}
	if !waiting() {
		t.Errorf("the second read's page does not say it waits:\n%s", from(b).Body)
	}
	packs := f.packs.Load()
	time.Sleep(50 * time.Millisecond)
	if f.packs.Load() != packs {
		t.Error("the second read fetched while the first ran")
	}
	<-w.slots
	for _, p := range []string{a + "README.md", b + "README.md"} {
		rec := from(p)
		for end := time.Now().Add(20 * time.Second); rec.Code == http.StatusAccepted && time.Now().Before(end); {
			time.Sleep(20 * time.Millisecond)
			rec = from(p)
		}
		if rec.Code != http.StatusOK {
			t.Errorf("%s after the reads: %d\n%s", p, rec.Code, rec.Body)
		}
	}
}

// A public server reaches no address of the machine or its network, by
// an address or by a name, and holds git to the addresses it checked.
func TestWebPublicReach(t *testing.T) {
	f := newForge(t, nil)
	f.repo(t, "acct/r", map[string]string{"README.md": "x\n"})
	w := testWeb(t, defaultDisk)
	w.public, w.srv.public = true, true
	publicNet.Store(true)
	t.Cleanup(func() { publicNet.Store(false) })
	clear(reachCache)
	// localhost stands for a forge's name here, so it passes as a
	// top-level domain, which it is not.
	tlds()["localhost"] = true
	t.Cleanup(func() { delete(tlds(), "localhost") })
	_, port, _ := net.SplitHostPort(f.host)
	for _, p := range []string{"/" + f.host + "/acct/r/", "/localhost:" + port + "/acct/r/", "/169.254.169.254/latest/meta-data", "/[::1]:" + port + "/acct/r/"} {
		if rec := read(t, w, p); rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), "not on the open internet") {
			t.Errorf("%s: %d\n%s", p, rec.Code, rec.Body)
		}
	}
	if _, err := publicClient.Get("http://" + f.host + "/"); err == nil || !strings.Contains(err.Error(), "not on the open internet") {
		t.Errorf("listing client reached loopback: %v", err)
	}
	// Where loopback counts as the open internet, git reaches the forge
	// by its name at the address checked.
	old := reachable
	reachable = func(netip.Addr) bool { return true }
	t.Cleanup(func() { reachable = old })
	clear(reachCache)
	w2 := testWeb(t, defaultDisk)
	w2.public, w2.srv.public = true, true
	depths["localhost:"+port] = 3
	t.Cleanup(func() { delete(depths, "localhost:"+port) })
	if rec := read(t, w2, "/localhost:"+port+"/acct/r/README.md"); rec.Code != http.StatusOK {
		t.Errorf("a forge by name: %d\n%s", rec.Code, rec.Body)
	}
	if args, _ := reach(context.Background(), "localhost:"+port); !slices.Contains(args, "http.followRedirects=false") ||
		!slices.ContainsFunc(args, func(a string) bool { return strings.HasPrefix(a, "http.curloptResolve=localhost:"+port+":") }) {
		t.Errorf("git's options: %q", args)
	}
}

// A public repo shows nothing of the machine: not its .git, which names
// the cache, nor where a link out leads, which it never follows.
func TestWebPublicHidesTheMachine(t *testing.T) {
	f := newForge(t, nil)
	f.repo(t, "acct/r", map[string]string{"README.md": "x\n"})
	work := f.work["acct/r"]
	for name, to := range map[string]string{"up": "../../../../../..", "etc": "/etc", "g": ".git", "gc": ".git/../.git"} {
		if err := os.Symlink(to, filepath.Join(work, name)); err != nil {
			t.Fatal(err)
		}
	}
	commitAll(t, work, "links")
	if out, err := exec.Command("git", "-C", work, "push", "-q", "origin", "main").CombinedOutput(); err != nil {
		t.Fatalf("git push: %v\n%s", err, out)
	}
	w := testWeb(t, defaultDisk)
	w.public, w.srv.public = true, true
	// A marker above the cache would open a link out on a reader's
	// server, but not on a public one.
	touch(filepath.Join(filepath.Dir(w.root), followMarker))
	read(t, w, "/"+f.host+"/acct/r/")
	for _, p := range []string{"", ".git", "g", "gc", "up/", "etc/", "etc/passwd", "up/?log"} {
		rec := get(w.srv.handler(), "/"+f.host+"/acct/r/"+p, "Host", "visitor.example.org")
		body := rec.Body.String()
		if strings.Contains(body, filepath.Dir(w.root)) || strings.Contains(body, "gitdir") || strings.Contains(body, "root:") {
			t.Errorf("%s shows the machine: %d\n%s", p, rec.Code, body)
		}
		if p == "" && strings.Contains(body, ">.git<") {
			t.Errorf("the listing shows .git:\n%s", body)
		}
	}
}

// A missing path in a public repo gets the 404 coin, not a word about
// the cache.
func TestWebPublicMissingPathShowsTheCoin(t *testing.T) {
	f := newForge(t, nil)
	f.repo(t, "acct/r", map[string]string{"README.md": "x\n"})
	w := testWeb(t, defaultDisk)
	w.public, w.srv.public = true, true
	read(t, w, "/"+f.host+"/acct/r/")
	for _, p := range []string{"nope.md", "dir/nope.go", "nope/", "nope.md?log", "nope.md?raw", "nope.md?diff", "nope.md?tree", "README.md/nope"} {
		rec := get(w.srv.handler(), "/"+f.host+"/acct/r/"+p, "Host", "visitor.example.org")
		body := rec.Body.String()
		if rec.Code != http.StatusNotFound || !strings.Contains(body, `class="coin"`) || strings.Contains(strings.ToLower(body), "cache") {
			t.Errorf("%s: %d, want the 404 coin and no cache\n%s", p, rec.Code, body)
		}
	}
}

// A browser asks every site for /favicon.ico by itself. On the web
// address that is no forge's host: it answers 404 at once, looks up no
// host and starts no read, so it never counts against a public visitor's
// reads.
func TestWebFaviconStartsNoRead(t *testing.T) {
	for _, public := range []bool{false, true} {
		w := testWeb(t, defaultDisk)
		w.public, w.srv.public = public, public
		rec := webGet(w, "/favicon.ico", "Sec-Fetch-Dest", "image")
		w.mu.Lock()
		jobs, visitors := len(w.jobs), len(w.visitors)
		w.mu.Unlock()
		if rec.Code != http.StatusNotFound || jobs != 0 || visitors != 0 {
			t.Errorf("public %v: %d, %d jobs, %d visitors\n%s", public, rec.Code, jobs, visitors, rec.Body)
		}
	}
}

// A public server answers at once a path whose first segment no forge host
// can have, since its last label is no top-level domain: no lookup, no
// read, nothing counted against the visitor. A cached repo still opens.
func TestWebPublicTurnsAwayHostsWithoutATLD(t *testing.T) {
	w := testWeb(t, defaultDisk)
	w.public, w.srv.public = true, true
	for _, p := range []string{"/sitemap.xml", "/apple-touch-icon.png", "/.well-known/security.txt", "/wp-login.php",
		"/localhost:8080/acct/r", "/forge.invalid/acct/r"} {
		rec := webGet(w, p)
		w.mu.Lock()
		jobs, visitors := len(w.jobs), len(w.visitors)
		w.mu.Unlock()
		if rec.Code != http.StatusNotFound || jobs != 0 || visitors != 0 {
			t.Errorf("%s: %d, %d jobs, %d visitors\n%s", p, rec.Code, jobs, visitors, rec.Body)
		}
	}
}

func TestForgeHost(t *testing.T) {
	for host, want := range map[string]bool{
		"github.com": true, "codeberg.org": true, "git.example.co.uk": true, "x.zip": true, "github.com.": true,
		"github.com:443": true, "127.0.0.1:8080": true, "93.184.215.14": true, "[2001:db8::1]:443": true, "[2001:db8::1]": true,
		"xn--p1ai": true, "git.xn--p1ai": true,
		"robots.txt": false, "sitemap.xml": false, "favicon.png": false, ".well-known": false, "forge.invalid": false,
		"git.home.lan": false, "localhost:8080": false, "a.": false, "": false,
	} {
		if got := forgeHost(host); got != want {
			t.Errorf("%q: %v, want %v", host, got, want)
		}
	}
}

// A public server serves robots.txt that asks every crawler to read
// nothing; a reader's server has none.
func TestWebPublicRobots(t *testing.T) {
	w := testWeb(t, defaultDisk)
	w.public, w.srv.public = true, true
	rec := webGet(w, "/robots.txt", "Sec-Fetch-Site", "")
	if rec.Code != http.StatusOK || rec.Body.String() != "User-agent: *\nDisallow: /\n" || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/plain") {
		t.Errorf("public: %d %q %q", rec.Code, rec.Header().Get("Content-Type"), rec.Body)
	}
	w2 := testWeb(t, defaultDisk)
	if rec := webGet(w2, "/robots.txt", "Sec-Fetch-Site", "cross-site"); strings.Contains(rec.Body.String(), "Disallow") {
		t.Errorf("a reader's server serves robots.txt: %d %s", rec.Code, rec.Body)
	}
}

// A crawler, curl or a script sends no Sec-Fetch-Site, and neither does a
// browser over plain http to a public address. On a public server such a
// visit gets the confirm page and starts no read. The page's button posts,
// which starts the read and sends the browser to the reading page; a post
// from another site starts nothing. A reader's server reads at once for
// any client.
func TestWebPublicAsksAClientThatIsNoBrowser(t *testing.T) {
	f := newForge(t, nil)
	f.repo(t, "acct/r", map[string]string{"README.md": "x\n"})
	w := testWeb(t, defaultDisk)
	w.public, w.srv.public = true, true
	jobs := func(w *web) (int, int) {
		w.mu.Lock()
		defer w.mu.Unlock()
		return len(w.jobs), len(w.visitors)
	}
	rec := webGet(w, "/"+f.host+"/acct/r/", "Sec-Fetch-Site", "")
	if n, v := jobs(w); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "A crawler starts no read here") || n != 0 || v != 0 {
		t.Fatalf("no Sec-Fetch-Site: %d, %d jobs, %d visitors\n%s", rec.Code, n, v, rec.Body)
	}
	if !strings.Contains(rec.Body.String(), `<form method="post" action="/`+f.host+`/acct/r">`) {
		t.Errorf("confirm page lacks the read button:\n%s", rec.Body)
	}
	post := func(origin string) *httptest.ResponseRecorder {
		return do(w.srv.handler(), "POST", "/"+f.host+"/acct/r", "Host", "127.31.1.2", "Origin", origin)
	}
	if rec := post("http://elsewhere.example"); rec.Code != http.StatusForbidden {
		t.Errorf("another site's post: %d", rec.Code)
	}
	if n, _ := jobs(w); n != 0 {
		t.Error("another site's post started a read")
	}
	rec = post("http://127.31.1.2")
	if n, _ := jobs(w); rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/"+f.host+"/acct/r" || n != 1 {
		t.Fatalf("the button's post: %d to %q, %d jobs", rec.Code, rec.Header().Get("Location"), n)
	}
	if rec := read(t, w, "/"+f.host+"/acct/r/README.md"); rec.Code != http.StatusOK {
		t.Errorf("the repo after the post: %d\n%s", rec.Code, rec.Body)
	}
	// A second press, eg from a tab left open, goes to the cached repo.
	if rec := post("http://127.31.1.2"); rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/"+f.host+"/acct/r" {
		t.Errorf("a post to a cached repo: %d to %q", rec.Code, rec.Header().Get("Location"))
	}
	f.repo(t, "acct/s", map[string]string{"README.md": "x\n"})
	w2 := testWeb(t, defaultDisk)
	if rec := webGet(w2, "/"+f.host+"/acct/s/", "Sec-Fetch-Site", ""); rec.Code != http.StatusAccepted {
		t.Errorf("a reader's server, no Sec-Fetch-Site: %d\n%s", rec.Code, rec.Body)
	}
}
