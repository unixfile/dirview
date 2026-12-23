package dirview

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The web address's index links back to the trees on the default address.
func TestWebLinksHome(t *testing.T) {
	w := testWeb(t, defaultDisk)
	if strings.Contains(webGet(w, "/").Body.String(), "Trees:") {
		t.Errorf("a link home without a home")
	}
	w.srv.homeURL = "http://127.31.1.1:8080"
	if body := webGet(w, "/").Body.String(); !strings.Contains(body, `Trees: <a href="http://127.31.1.1:8080/">127.31.1.1:8080/</a>`) {
		t.Errorf("no link home: %s", body)
	}
}

// The web address's index holds a box for a repo and names nothing in
// the cache; what the box takes redirects to the repo, a forge's link,
// a host and a git remote alike.
func TestWebRootTakesARepo(t *testing.T) {
	w := testWeb(t, defaultDisk)
	os.MkdirAll(filepath.Join(w.root, "github.com", "acct", "secret", ".git"), 0o755)
	body := webGet(w, "/").Body.String()
	if !strings.Contains(body, `<nav><form class="go" action="/" method="get"><input type="text" name="repo" value=""`) || !strings.Contains(body, " autofocus></form>") {
		t.Errorf("no box:\n%s", body)
	}
	if strings.Contains(body, "secret") || strings.Contains(body, "holds") {
		t.Errorf("the index names the cache:\n%s", body)
	}
	for q, want := range map[string]string{
		"github.com/junegunn/fzf":    "/github.com/junegunn/fzf",
		" github.com/junegunn/fzf/ ": "/github.com/junegunn/fzf",
		"https://github.com/junegunn/fzf/blob/master/main.go?plain=1#L10-L12": "/github.com/junegunn/fzf/main.go#L10-L12",
		"github.com/junegunn/fzf/tree/master/src":                             "/github.com/junegunn/fzf/src/",
		"github.com/junegunn/fzf/README.md":                                   "/github.com/junegunn/fzf/README.md",
		"https://github.com/acct/r/blob/main/my%20file":                       "/github.com/acct/r/my%20file",
		"git@github.com:junegunn/fzf@26ff936":                                 "/github.com/junegunn/fzf@26ff936/",
		"git.example.com:8443/acct/r/README.md":                               "/git.example.com:8443/acct/r/README.md",
		"git.example.com:8443":                                                "/git.example.com:8443",
		"git@git.example.com:8443/r":                                          "/git.example.com/8443/r/",
		"git.example.com:2048":                                                "/git.example.com:2048",
		"git.example.com:2048game/r":                                          "/git.example.com/2048game/r/",
		"github.com/acct/r/C%23/Is it%3F.cs#L3":                               "/github.com/acct/r/C%23/Is%20it%3F.cs#L3",
		"github.com/acct/r/100%.md":                                           "/github.com/acct/r/100%25.md",
		"git@github.com:junegunn/fzf.git":                                     "/github.com/junegunn/fzf/",
		"ssh://git@codeberg.org/acct/r.git":                                   "/codeberg.org/acct/r/",
		"git.suckless.org":                                                    "/git.suckless.org",
		"https://git.suckless.org/dwm":                                        "/git.suckless.org/dwm",
		"github.com/a/../../etc":                                              "/etc",
	} {
		rec := webGet(w, "/?repo="+url.QueryEscape(q))
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != want {
			t.Errorf("%q: %d %s, want %s", q, rec.Code, rec.Header().Get("Location"), want)
		}
	}
	// An empty box shows the index again.
	if rec := webGet(w, "/?repo=+"); rec.Code != http.StatusOK {
		t.Errorf("empty box: %d", rec.Code)
	}
}

// Every page of the web address holds the navigation box in the crumbs'
// place, with the page's path in it; the crumbs stay as hidden links. A
// local tree's page keeps its crumbs.
func TestWebPagesHoldTheNavigationBox(t *testing.T) {
	f := newForge(t, nil)
	hash := f.repo(t, "acct/docs", map[string]string{"README.md": "# Docs\n", "guide/a.md": "Guide\n"})
	w := testWeb(t, defaultDisk)
	repo := f.host + "/acct/docs/"
	read(t, w, "/"+repo)
	// A version's page holds the version in its path, eg docs@261222.6/.
	star := f.host + "/acct/docs@" + stardatesIn(context.Background(), w.repos[f.host+"/acct/docs"].tree.dir).byHash[hash] + "/"
	for _, p := range []string{repo + "guide/a.md", repo + "guide/", repo + "README.md?log", f.host + "/acct/nope/x.md", star + "guide/a.md"} {
		path, _, _ := strings.Cut(p, "?")
		body := webGet(w, "/"+p).Body.String()
		box := `<form class="go" action="/" method="get"><input type="text" name="repo" value="` + path + `"`
		if !strings.Contains(body, box) {
			t.Errorf("%s: no %s in\n%s", p, box, body)
		}
		if strings.Contains(body, "autofocus") {
			t.Errorf("%s: the box takes the keyboard from the search box", p)
		}
		if !strings.Contains(body, `<a hidden href="/"`) {
			t.Errorf("%s: the crumbs are not kept as hidden links:\n%s", p, body)
		}
	}
	s, _ := repoTree(t)
	if body := get(s.handler(), "/").Body.String(); strings.Contains(body, `class="go"`) {
		t.Errorf("a local page holds the navigation box:\n%s", body)
	}
}

// The box takes back the path it shows, whatever characters a file's name
// holds, so Enter on an unchanged box stays on the page.
func TestWebBoxRoundTrip(t *testing.T) {
	for _, p := range []string{"/h.org/r/a.md", "/h.org/r/C#/Is it?.cs", "/h.org/r/100%.md", "/h.org/r/a%23b", "/h.org:8443/a/r/x", "/h.org/r@26ff936/x"} {
		u := &url.URL{Path: p}
		if got := repoTarget(navPath(&http.Request{URL: u})); got != u.String() {
			t.Errorf("%s: the box leads to %s, want %s", p, got, u)
		}
	}
}

// The state of a page no tree serves changes when its own repo enters or
// leaves the cache, and not when another does: a reload would clear what
// a visitor types in the front page's box, and tell of others' reads.
func TestWebPageStateIgnoresOtherRepos(t *testing.T) {
	w := testWeb(t, defaultDisk)
	state := func(p string) string {
		var b strings.Builder
		w.version(&b, p)
		return b.String()
	}
	pages := []string{"/", "/github.com/acct", "/github.com/acct/r", "/github.com/acct/r/x.md", "/github.com/acct/r@26ff936/x.md", "/github.com/acct/other"}
	before := map[string]string{}
	for _, p := range pages {
		before[p] = state(p)
	}
	w.repos["github.com/acct/r"] = &webRepo{key: "github.com/acct/r"}
	for i, p := range pages {
		if changed, want := state(p) != before[p], i >= 2 && i <= 4; changed != want {
			t.Errorf("%s: state changed %v, want %v", p, changed, want)
		}
	}
}
