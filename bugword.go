package dirview

import (
	"crypto/subtle"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// bugWordEnv names the variable that holds the public server's bug word.
var bugWordEnv = envPrefix + "BUG_WORD"

// bugWordHeader carries the word a reader typed. A header, so the word
// reaches no URL and no log.
const bugWordHeader = "X-Bug-Word"

// A public server stops taking reports at maxBugs of them or maxBugBytes
// on disk, since anyone who learns the word can file.
const (
	maxBugs     = 100
	maxBugBytes = 200 << 20
)

// bugWord returns the word that opens the bug button on a public server,
// or "" when the variable is unset and no report is taken. The palette
// compares in lower case, so the word is kept so. A bad word's error
// names the variable but not its value.
func bugWord() (string, error) {
	v := os.Getenv(bugWordEnv)
	if v != "" && !validToken(v) {
		return "", &errno{syscall.EINVAL, bugWordEnv + " holds a bad word: want letters, digits, - and _"}
	}
	return strings.ToLower(v), nil
}

// takeBugs gives a public server the bug form, behind word. No page shows
// the button or names the word: the palette asks ownPath's bug about
// a command it does not know.
func (s *server) takeBugs(word string) {
	s.bugWord = word
}

// hasBugWord reports whether r carries the word, and answers 403 if not.
func (s *server) hasBugWord(w http.ResponseWriter, r *http.Request) bool {
	if subtle.ConstantTimeCompare([]byte(strings.ToLower(r.Header.Get(bugWordHeader))), []byte(s.bugWord)) == 1 {
		return true
	}
	http.Error(w, "no such command", http.StatusForbidden)
	return false
}

// askBugWord answers 204 to the word and 403 to any other.
func (s *server) askBugWord(w http.ResponseWriter, r *http.Request) {
	if s.hasBugWord(w, r) {
		w.WriteHeader(http.StatusNoContent)
	}
}

// guardedBug takes a report or a comment that carries the word, while
// the reports on disk leave room.
func (s *server) guardedBug(w http.ResponseWriter, r *http.Request) {
	if !s.hasBugWord(w, r) {
		return
	}
	dir, err := bugDir()
	if err != nil {
		http.Error(w, "the report cannot be stored", http.StatusInternalServerError)
		logErr("bug report not filed: %s", err)
		return
	}
	if bugsFull(dir) {
		http.Error(w, "no room for more reports", http.StatusInsufficientStorage)
		logErr("bug report refused: %s holds %d reports or %s, the most a public server takes", dir, maxBugs, sizeText(maxBugBytes))
		return
	}
	s.handleBug(w, r)
}

// bugsFull reports whether dir holds as many reports, or as many bytes,
// as a public server takes.
func bugsFull(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return true
	}
	n, size := 0, int64(0)
	for _, e := range entries {
		if filepath.Ext(e.Name()) == ".kv" {
			n++
		}
		if info, err := e.Info(); err == nil {
			size += info.Size()
		}
	}
	return n >= maxBugs || size >= maxBugBytes
}
