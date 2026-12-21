package dirview

import (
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
	if !strings.Contains(body, `<form class="repo" action="/" method="get"><input type="text" name="repo"`) {
		t.Errorf("no box:\n%s", body)
	}
	if strings.Contains(body, "secret") || strings.Contains(body, "holds") {
		t.Errorf("the index names the cache:\n%s", body)
	}
	for q, want := range map[string]string{
		"github.com/junegunn/fzf":    "/github.com/junegunn/fzf",
		" github.com/junegunn/fzf/ ": "/github.com/junegunn/fzf",
		"https://github.com/junegunn/fzf/blob/master/main.go?plain=1#L10-L12": "/github.com/junegunn/fzf/blob/master/main.go#L10-L12",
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
