package dirview

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// A public server takes reports only with the word, names it on no page
// and, without one set, has no bug form at all.
func TestBugWord(t *testing.T) {
	useJournal(t, "")
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	dir := filepath.Join(state, progName, "bugs")
	w := testWeb(t, defaultDisk)
	w.public, w.srv.public, w.srv.bugForm = true, true, nil
	old := bugOff
	bugOff = true
	t.Cleanup(func() { bugOff = old })
	ask := func(method, word string, form url.Values) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, ownPath+"bug", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		if word != "" {
			req.Header.Set(bugWordHeader, word)
		}
		rec := httptest.NewRecorder()
		w.srv.handler().ServeHTTP(rec, req)
		return rec
	}
	report := url.Values{"url": {"http://x/"}, "note": {"broken"}, "page": {"<html></html>"}}
	if rec := ask("POST", "sesame", report); rec.Code < 400 {
		t.Errorf("a report with no word set: status %d", rec.Code)
	}
	w.srv.takeBugs("sesame")
	for word, want := range map[string]int{"sesame": http.StatusNoContent, "SESAME": http.StatusNoContent, "sesam": http.StatusForbidden, "": http.StatusForbidden} {
		if rec := ask("GET", word, nil); rec.Code != want {
			t.Errorf("asked about %q: status %d, want %d", word, rec.Code, want)
		}
	}
	if rec := ask("POST", "", report); rec.Code != http.StatusForbidden {
		t.Errorf("a report without the word: status %d", rec.Code)
	}
	if rec := ask("POST", "sesame", report); rec.Code != http.StatusOK || rec.Body.String() != "1" {
		t.Fatalf("a report with the word: %d %q", rec.Code, rec.Body)
	}
	if kv, _ := os.ReadFile(filepath.Join(dir, "1.kv")); !strings.Contains(string(kv), "note broken\n") || strings.Contains(string(kv), "sesame") || strings.Contains(string(kv), "tree.0") {
		t.Errorf("1.kv:\n%s", kv)
	}
	if body := webGet(w, "/").Body.String(); strings.Contains(body, "sesame") || strings.Contains(body, `<button class="bug"`) {
		t.Errorf("a page shows the word or the button:\n%s", body)
	}
	for i := 2; i <= maxBugs; i++ {
		os.WriteFile(filepath.Join(dir, strconv.Itoa(i)+".kv"), nil, 0o600)
	}
	if rec := ask("POST", "sesame", report); rec.Code != http.StatusInsufficientStorage {
		t.Errorf("a report past the cap: status %d", rec.Code)
	}
}

// The reports' size on disk counts as well as their number.
func TestBugsFull(t *testing.T) {
	dir := t.TempDir()
	if bugsFull(dir) {
		t.Error("an empty directory is full")
	}
	p := filepath.Join(dir, "1.html")
	os.WriteFile(p, nil, 0o600)
	if err := os.Truncate(p, maxBugBytes); err != nil {
		t.Fatal(err)
	}
	if !bugsFull(dir) {
		t.Error("200 MB of reports leave room")
	}
}

func TestBugWordFromEnvironment(t *testing.T) {
	for v, want := range map[string]string{"": "", "Sesame": "sesame", "a-b_1": "a-b_1"} {
		t.Setenv(bugWordEnv, v)
		if got, err := bugWord(); got != want || err != nil {
			t.Errorf("%q: %q, %v", v, got, err)
		}
	}
	t.Setenv(bugWordEnv, "two words")
	if _, err := bugWord(); err == nil || strings.Contains(err.Error(), "two words") {
		t.Errorf("a bad word: %v", err)
	}
}
