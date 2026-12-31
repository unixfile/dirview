package dirview

import (
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"syscall"
	"testing"
	"time"
)

// stopped waits for a server started by start to end.
func stopped(t *testing.T, served chan int) {
	t.Helper()
	select {
	case <-served:
	case <-time.After(5 * time.Second):
		t.Fatal("server did not stop")
	}
}

// oldPersist writes a persistent lock as a server from before the prefix
// left it.
func oldPersist(t *testing.T, ep netip.AddrPort, dir string) string {
	t.Helper()
	p := filepath.Join(dir, oldPersistName(ep))
	if err := os.WriteFile(p, []byte("url: http://"+ep.String()+dir+"/\nroot: "+dir+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour)
	os.Chtimes(p, old, old)
	return p
}

// The first server after an upgrade serves the trees whose persistent
// locks have the old name, and renames them.
func TestOldPersistentLockIsServedAndRenamed(t *testing.T) {
	ep := testEndpoint(t)
	one, two := t.TempDir(), t.TempDir()
	os.WriteFile(filepath.Join(one, "a.txt"), []byte("one\n"), 0o644)
	old := oldPersist(t, ep, one)
	reg, err := openRegistry(ep)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := reg.add(old, ""); err != nil {
		t.Fatal(err)
	}
	reg.close()
	if got := persistedTrees(ep); len(got) != 1 || got[0].dir != one {
		t.Errorf("persisted trees: %+v", got)
	}

	_, served := start(t, config{dir: two, ep: ep})
	waitFor(t, "the old tree to come back", func() bool {
		return status(t, "http://"+ep.String()+one+"/a.txt?raw") == http.StatusOK
	})
	if _, err := os.Stat(old); err == nil {
		t.Error("the old name stayed")
	}
	if _, ok := readLive(ep, filepath.Join(one, persistName(ep))); !ok {
		t.Error("no live lock with the new name")
	}
	os.Remove(filepath.Join(one, persistName(ep)))
	os.Remove(filepath.Join(two, lockName(ep)))
	stopped(t, served)
}

// A plain start beside a persistent lock with the old name keeps the tree
// persistent, though no registry links to the lock.
func TestStartRenamesOldPersistentLock(t *testing.T) {
	ep := testEndpoint(t)
	dir := t.TempDir()
	old := oldPersist(t, ep, dir)
	_, served := start(t, config{dir: dir, ep: ep})
	if _, err := os.Stat(old); err == nil {
		t.Error("the old name stayed")
	}
	if _, err := os.Stat(filepath.Join(dir, lockName(ep))); err == nil {
		t.Error("the start wrote a plain lock")
	}
	kept := filepath.Join(dir, persistName(ep))
	if _, ok := readLive(ep, kept); !ok {
		t.Error("no live persistent lock with the new name")
	}
	os.Remove(kept)
	stopped(t, served)
}

// A plain lock with the old name that a crash left goes at the next start.
func TestStartDropsOldLeftovers(t *testing.T) {
	ep := testEndpoint(t)
	dir, linked := t.TempDir(), t.TempDir()
	var stale []string
	for _, d := range []string{dir, linked} {
		p := filepath.Join(d, oldLockName(ep))
		os.WriteFile(p, []byte("url: x\npid: 1\nboot_id: earlier\n"), 0o644)
		stale = append(stale, p)
	}
	reg, err := openRegistry(ep)
	if err != nil {
		t.Fatal(err)
	}
	reg.add(stale[1], "")
	reg.close()
	_, served := start(t, config{dir: dir, ep: ep})
	for _, p := range stale {
		if _, err := os.Stat(p); err == nil {
			t.Errorf("stale lock %s survived the start", p)
		}
	}
	os.Remove(filepath.Join(dir, lockName(ep)))
	stopped(t, served)
}

// A server from before the prefix refuses the new names, so a join asks it
// for the old ones. Its record names no prefix, which is what stands in
// for such a server here.
func TestJoinServerFromBeforePrefix(t *testing.T) {
	ep := testEndpoint(t)
	one, two := t.TempDir(), t.TempDir()
	_, served := start(t, config{dir: one, ep: ep})
	record := filepath.Join(os.Getenv("XDG_STATE_HOME"), progName, endpointName(ep), serverFile)
	b, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	cut := regexp.MustCompile(`(?m)^lock_prefix: .*\n`).ReplaceAll(b, nil)
	if len(cut) == len(b) {
		t.Fatalf("the record names no prefix: %q", b)
	}
	os.WriteFile(record, cut, 0o600)

	plain, persist := filepath.Join(two, oldLockName(ep)), filepath.Join(two, oldPersistName(ep))
	url := "url http://" + ep.String() + two + "/"
	for _, c := range []struct {
		persist bool
		lock    string
	}{{false, plain}, {false, plain}, {true, persist}, {false, persist}} {
		lines, code := start(t, config{dir: two, ep: ep, persist: c.persist})
		if <-code != 0 || lines[0] != url {
			t.Fatalf("persist %v: %q", c.persist, lines)
		}
		if _, ok := readLive(ep, c.lock); !ok {
			t.Errorf("persist %v: no live lock %s", c.persist, c.lock)
		}
	}
	if _, err := os.Stat(plain); err == nil {
		t.Error("the plain lock stayed beside the persistent one")
	}

	// Once the server names its prefix, a start still finds the old lock.
	os.WriteFile(record, b, 0o600)
	now := time.Now().Add(time.Second)
	os.Chtimes(persist, now, now)
	lines, code := start(t, config{dir: two, ep: ep})
	if <-code != 0 || lines[0] != url {
		t.Errorf("start beside a live old lock: %q", lines)
	}
	if _, err := os.Stat(persist); err != nil {
		t.Error("a start renamed the lock of a running server")
	}
	syscall.Kill(os.Getpid(), syscall.SIGHUP)
	stopped(t, served)
}

// --persist replaces a live plain lock with the old name.
func TestPersistUpgradesOldLock(t *testing.T) {
	ep := testEndpoint(t)
	one, two := t.TempDir(), t.TempDir()
	_, served := start(t, config{dir: one, ep: ep})
	// An older drvu that joins links the name it knows.
	reg, err := openRegistry(ep)
	if err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(two, oldLockName(ep))
	reg.add(old, "")
	reg.close()
	waitFor(t, "the old name to be served", func() bool { _, ok := readLive(ep, old); return ok })

	lines, code := start(t, config{dir: two, ep: ep, persist: true})
	if <-code != 0 {
		t.Fatalf("persist: %q", lines)
	}
	if _, err := os.Stat(old); err == nil {
		t.Error("the plain lock stayed")
	}
	if _, ok := readLive(ep, filepath.Join(two, persistName(ep))); !ok {
		t.Error("no live persistent lock with the new name")
	}
	os.Remove(filepath.Join(two, persistName(ep)))
	os.Remove(filepath.Join(one, lockName(ep)))
	stopped(t, served)
}

// --restart waits for a server from before the prefix to drop its locks.
func TestWaitGoneSeesOldLock(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, oldLockName(testEP))
	os.WriteFile(old, nil, 0o644)
	time.AfterFunc(200*time.Millisecond, func() { os.Remove(old) })
	if !waitGone([]string{dir}, testEP) {
		t.Fatal("waitGone gave up")
	}
	if _, err := os.Stat(old); err == nil {
		t.Error("waitGone did not wait for the old lock")
	}
}
