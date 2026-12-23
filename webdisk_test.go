package dirview

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// When the cache outgrows its limit, the repo read longest ago goes.
func TestWebTrimsTheCache(t *testing.T) {
	f := newForge(t, nil)
	f.repo(t, "acct/a", map[string]string{"README.md": strings.Repeat("a", 1<<16)})
	f.repo(t, "acct/b", map[string]string{"README.md": strings.Repeat("b", 1<<16)})
	w := testWeb(t, defaultDisk)
	read(t, w, "/"+f.host+"/acct/a/")
	past := time.Now().Add(-time.Hour)
	os.Chtimes(filepath.Join(w.root, f.host, "acct", "a", ".used"), past, past)
	w.limit = w.onDisk()[0].size * 3 / 2
	if rec := read(t, w, "/"+f.host+"/acct/b/"); rec.Code != http.StatusOK {
		t.Fatalf("b: %d\n%s", rec.Code, rec.Body)
	}
	if exists(filepath.Join(w.root, f.host, "acct", "a")) {
		t.Error("a, read longest ago, is still cached")
	}
	if rec := webGet(w, "/"+f.host+"/acct/a/README.md"); rec.Code != http.StatusAccepted {
		t.Errorf("a after it went: %d, want a new read", rec.Code)
	}
	read(t, w, "/"+f.host+"/acct/a/README.md")
	w.limit = 1
	f.repo(t, "acct/c", map[string]string{"README.md": "c\n"})
	rec := read(t, w, "/"+f.host+"/acct/c/")
	if rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), "over the cache") {
		t.Errorf("a repo over the limit: %d\n%s", rec.Code, rec.Body)
	}
}

// The servers on every address share the cache, so a trim leaves a repo
// whose lock another server holds, eg while it fetches the repo.
func TestWebTrimLeavesALockedRepo(t *testing.T) {
	f := newForge(t, nil)
	f.repo(t, "acct/a", map[string]string{"README.md": strings.Repeat("a", 1<<16)})
	f.repo(t, "acct/b", map[string]string{"README.md": strings.Repeat("b", 1<<16)})
	w := testWeb(t, defaultDisk)
	read(t, w, "/"+f.host+"/acct/a/")
	a := filepath.Join(w.root, f.host, "acct", "a")
	past := time.Now().Add(-time.Hour)
	os.Chtimes(filepath.Join(a, ".used"), past, past)
	w.limit = w.onDisk()[0].size * 3 / 2
	// A lock of its own open file stands for another server's.
	unlock, err := flockDir(a, syscall.LOCK_EX)
	if err != nil {
		t.Fatal(err)
	}
	if rec := read(t, w, "/"+f.host+"/acct/b/"); rec.Code != http.StatusOK {
		t.Fatalf("b: %d\n%s", rec.Code, rec.Body)
	}
	if !exists(filepath.Join(a, ".git", "HEAD")) {
		t.Error("a went while another server held its lock")
	}
	unlock()
	if err := w.trim(""); err != nil {
		t.Fatal(err)
	}
	if exists(a) {
		t.Error("a stayed once its lock was free")
	}
}

// A repo nobody has requested for 30 days goes, at server start and daily
// after; one requested since, one in use and one another server holds
// stay.
func TestWebExpiresUnreadRepos(t *testing.T) {
	f := newForge(t, nil)
	keys := []string{"acct/old", "acct/recent", "acct/locked", "acct/busy"}
	for _, k := range keys {
		f.repo(t, k, map[string]string{"README.md": k + "\n"})
	}
	w := testWeb(t, defaultDisk)
	dir := map[string]string{}
	for _, k := range keys {
		read(t, w, "/"+f.host+"/"+k+"/")
		dir[k] = filepath.Join(w.root, f.host, filepath.FromSlash(k))
		age := maxUnread + time.Hour
		if k == "acct/recent" {
			age = maxUnread - time.Hour
		}
		past := time.Now().Add(-age)
		os.Chtimes(filepath.Join(dir[k], ".used"), past, past)
	}
	unlock, err := flockDir(dir["acct/locked"], syscall.LOCK_EX)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	w.mu.Lock()
	w.busy[f.host+"/acct/busy"] = true
	w.mu.Unlock()

	w.expireLoop()
	for end := time.Now().Add(10 * time.Second); exists(dir["acct/old"]) && time.Now().Before(end); {
		time.Sleep(10 * time.Millisecond)
	}
	if exists(dir["acct/old"]) {
		t.Error("old, unread for over 30 days, is still cached")
	}
	for _, k := range keys[1:] {
		if !exists(filepath.Join(dir[k], ".git", "HEAD")) {
			t.Errorf("%s went", k)
		}
	}
	if rec := webGet(w, "/"+f.host+"/acct/old/README.md"); rec.Code != http.StatusAccepted {
		t.Errorf("old after it went: %d, want a new read", rec.Code)
	}
	read(t, w, "/"+f.host+"/acct/old/README.md")

	// Once free, the locked and busy repos go on the next run.
	unlock()
	w.mu.Lock()
	delete(w.busy, f.host+"/acct/busy")
	w.mu.Unlock()
	w.expire(time.Now())
	for _, k := range []string{"acct/locked", "acct/busy"} {
		if exists(dir[k]) {
			t.Errorf("%s stayed once free", k)
		}
	}
	for _, k := range []string{"acct/old", "acct/recent"} {
		if !exists(filepath.Join(dir[k], ".git", "HEAD")) {
			t.Errorf("%s went, though read within 30 days", k)
		}
	}
	// A repo with no record of a request or a fetch, eg left by a crash,
	// counts as never read.
	os.Remove(filepath.Join(dir["acct/recent"], ".used"))
	os.Remove(filepath.Join(dir["acct/recent"], ".fetched"))
	w.expire(time.Now())
	if exists(dir["acct/recent"]) {
		t.Error("a repo with no request on record stayed")
	}
}

// A page opened while an unread repo is measured or deleted never comes
// from a repo about to go: it is served and the repo stays, or the visit
// starts a new read.
func TestWebExpiryAndAVisitAtOnce(t *testing.T) {
	f := newForge(t, nil)
	f.repo(t, "acct/old", map[string]string{"README.md": "old\n"})
	w := testWeb(t, defaultDisk)
	page := "/" + f.host + "/acct/old/README.md"
	read(t, w, page)
	dir := filepath.Join(w.root, f.host, "acct", "old")
	past := time.Now().Add(-maxUnread - time.Hour)
	os.Chtimes(filepath.Join(dir, ".used"), past, past)
	r := w.repos[f.host+"/acct/old"]
	r.mu.Lock()
	r.used = past
	r.mu.Unlock()
	measure, code := diskUse, 0
	diskUse = func(d string) int64 {
		if code == 0 {
			code = webGet(w, page).Code
		}
		return measure(d)
	}
	w.expire(time.Now())
	diskUse = measure
	if code == http.StatusOK && !exists(dir) {
		t.Error("the repo went after a visit was served from it")
	}
	if code != http.StatusOK && code != http.StatusAccepted {
		t.Errorf("a visit during the drop: %d", code)
	}
	if rec := read(t, w, page); rec.Code != http.StatusOK {
		t.Errorf("after the drop: %d\n%s", rec.Code, rec.Body)
	}
}

// A repo leaves its place whole before its files go, so a drop that stops
// midway leaves no partial copy to serve, and the next look for unread
// repos clears what is left.
func TestWebDropLeavesNoPartialRepo(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root deletes from a read-only directory")
	}
	f := newForge(t, nil)
	f.repo(t, "acct/a", map[string]string{"README.md": "a\n", "sub/x.md": "x\n"})
	w := testWeb(t, defaultDisk)
	page := "/" + f.host + "/acct/a/README.md"
	read(t, w, page)
	key := f.host + "/acct/a"
	dir := filepath.Join(w.root, filepath.FromSlash(key))
	// A directory no file can leave stops the deletion midway.
	wt := filepath.Base(w.repos[key].tree.dir)
	os.Chmod(filepath.Join(dir, wt, "sub"), 0o500)
	free := func() {
		for _, d := range []string{dir, filepath.Join(w.root, ".drop-*", "repo")} {
			left, _ := filepath.Glob(filepath.Join(d, wt, "sub"))
			for _, p := range left {
				os.Chmod(p, 0o700)
			}
		}
	}
	defer free()
	if !w.drop(key) {
		t.Fatal("the drop found the repo locked")
	}
	if exists(dir) {
		t.Error("a partial repo stays in its place")
	}
	left, _ := filepath.Glob(filepath.Join(w.root, ".drop-*"))
	if len(left) != 1 {
		t.Fatalf("left over: %q, want one", left)
	}
	if rec := webGet(w, "/"+filepath.Base(left[0])+"/repo/README.md"); rec.Code != http.StatusNotFound {
		t.Errorf("a URL names what is being deleted: %d\n%s", rec.Code, rec.Body)
	}
	if on := w.onDisk(); len(on) != 0 {
		t.Errorf("a repo being deleted counts as cached: %+v", on)
	}
	if rec := read(t, w, page); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "a") {
		t.Errorf("read again: %d\n%s", rec.Code, rec.Body)
	}
	free()
	w.expire(time.Now())
	if left, _ := filepath.Glob(filepath.Join(w.root, ".drop-*")); len(left) != 0 {
		t.Errorf("still left over: %q", left)
	}
}
