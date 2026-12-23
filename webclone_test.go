package dirview

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

// A visit after webRefresh fetches in the background, and the page moves
// to the new commit.
func TestWebRefreshes(t *testing.T) {
	f := newForge(t, nil)
	f.repo(t, "acct/r", map[string]string{"README.md": "one\n"})
	w := testWeb(t, defaultDisk)
	path := "/" + f.host + "/acct/r/README.md"
	if rec := read(t, w, path); !strings.Contains(rec.Body.String(), "one") {
		t.Fatalf("first read: %d\n%s", rec.Code, rec.Body)
	}
	head := f.repo(t, "acct/r", map[string]string{"README.md": "two\n"})
	if body := webGet(w, path).Body.String(); !strings.Contains(body, "one") {
		t.Fatalf("a fresh fetch fetched again:\n%s", body)
	}
	r := w.repos[f.host+"/acct/r"]
	r.mu.Lock()
	r.fetched, r.tried = time.Now().Add(-time.Hour), time.Now().Add(-time.Hour)
	old := r.tree.dir
	r.mu.Unlock()
	webGet(w, path)
	var body string
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if body = webGet(w, path).Body.String(); strings.Contains(body, "two") {
			break
		}
	}
	r.mu.Lock()
	dir := r.tree.dir
	r.mu.Unlock()
	if !strings.Contains(body, "two") || !strings.Contains(body, "timeline, current, "+stardatesIn(context.Background(), dir).byHash[head]+" ·") {
		t.Fatalf("not refreshed:\n%s", body)
	}
	if exists(old) {
		t.Errorf("the old worktree %s is still there", old)
	}
}

// A page rendered during a fetch says fetching and carries ?status, which
// answers once the fetch ends, with nothing when it worked and brought no
// new commit, and with why when it failed.
func TestWebStatusAnswersWhenTheFetchEnds(t *testing.T) {
	f := newForge(t, nil)
	f.repo(t, "acct/r", map[string]string{"README.md": "one\n"})
	w := testWeb(t, defaultDisk)
	path := "/" + f.host + "/acct/r/README.md"
	read(t, w, path)
	r := w.repos[f.host+"/acct/r"]
	end := make(chan struct{})
	r.mu.Lock()
	r.fetching, r.fetchEnd, r.fetched = true, end, time.Now()
	r.mu.Unlock()
	if body := webGet(w, path).Body.String(); !strings.Contains(body, `<span class="age" data-status="?status">fetching</span>`) {
		t.Fatalf("the page does not say fetching:\n%s", body)
	}
	got := make(chan string)
	go func() { got <- webGet(w, path+"?status").Body.String() }()
	select {
	case s := <-got:
		t.Fatalf("?status answered %q while the fetch ran", s)
	case <-time.After(100 * time.Millisecond):
	}
	r.mu.Lock()
	r.fetching, r.fetchEnd = false, nil
	r.mu.Unlock()
	close(end)
	if s := <-got; s != "" {
		t.Errorf("after a fetch that worked, ?status says %q", s)
	}
	r.mu.Lock()
	r.failed, r.tried = "no route", time.Now()
	r.mu.Unlock()
	if s := webGet(w, path+"?status").Body.String(); !strings.HasPrefix(s, "fetched ") || !strings.HasSuffix(s, " failed") {
		t.Errorf("after a fetch that failed, ?status says %q", s)
	}
	if body := webGet(w, path).Body.String(); strings.Contains(body, "data-status") {
		t.Errorf("a page without a fetch asks ?status:\n%s", body)
	}
}

// A clone waits for a slot, and says so on its page.
func TestWebCloneWaitsForASlot(t *testing.T) {
	f := newForge(t, nil)
	f.repo(t, "acct/r", map[string]string{"README.md": "x\n"})
	w := testWeb(t, defaultDisk)
	w.slots = make(chan struct{}, 1)
	w.slots <- struct{}{}
	path := "/" + f.host + "/acct/r/"
	rec := webGet(w, path)
	for end := time.Now().Add(10 * time.Second); !strings.Contains(rec.Body.String(), "waiting: 1 clones run at once") && time.Now().Before(end); {
		time.Sleep(20 * time.Millisecond)
		rec = webGet(w, path)
	}
	if rec.Code != http.StatusAccepted || !strings.Contains(rec.Body.String(), "waiting") {
		t.Fatalf("clone without a slot: %d\n%s", rec.Code, rec.Body)
	}
	<-w.slots
	if rec := read(t, w, path); rec.Code != http.StatusOK {
		t.Errorf("clone after a slot frees: %d\n%s", rec.Code, rec.Body)
	}
}

// A feed request on a copy over webRefresh old waits for the fetch it
// starts and answers with the new commit, since a feed reader does not
// reload. A page answers at once from the old copy.
func TestWebFeedWaitsForFetch(t *testing.T) {
	f := newForge(t, nil)
	f.repo(t, "acct/r", map[string]string{"README.md": "one\n"})
	w := testWeb(t, defaultDisk)
	page, feed := "/"+f.host+"/acct/r/README.md", "/"+f.host+"/acct/r/?log=rss"
	read(t, w, page)
	f.repo(t, "acct/r", map[string]string{"README.md": "two\n"})
	r := w.repos[f.host+"/acct/r"]
	age := func() {
		r.mu.Lock()
		r.fetched, r.tried = time.Now().Add(-time.Hour), time.Now().Add(-time.Hour)
		r.mu.Unlock()
	}
	age()
	if body := webGet(w, page).Body.String(); !strings.Contains(body, "one") {
		t.Fatalf("a page waited for the fetch:\n%s", body)
	}
	w.wg.Wait()
	f.repo(t, "acct/r", map[string]string{"README.md": "three\n"})
	age()
	rec := webGet(w, feed)
	if rec.Code != http.StatusOK || strings.Count(rec.Body.String(), "<item>") != 3 {
		t.Fatalf("the feed did not wait for the fetch: %d\n%s", rec.Code, rec.Body)
	}
}
