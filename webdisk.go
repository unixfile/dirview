package dirview

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

// cachedRepo is a repo found on disk in the cache.
type cachedRepo struct {
	key  string
	size int64
	used time.Time
}

// eachRepo calls fn for every repo in the cache and the private cache,
// with its key and its directory. It reads directory names alone, never a
// repo's files.
func (w *web) eachRepo(fn func(key, dir string)) {
	for _, root := range []string{w.root, w.private} {
		if root == "" {
			continue
		}
		filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || !d.IsDir() {
				return nil
			}
			name := d.Name()
			if p != root && (strings.HasPrefix(name, ".wt-") || strings.HasPrefix(name, dropPrefix) || name == ".git" || name == ".git.tmp") {
				return fs.SkipDir
			}
			if !exists(filepath.Join(p, ".git", "HEAD")) {
				return nil
			}
			key, _ := filepath.Rel(root, p)
			fn(filepath.ToSlash(key), p)
			return nil
		})
	}
}

// onDisk is every repo in the cache with its disk use and its last
// request. Measuring reads every file of every repo, which takes a minute
// on a full cache of some GiB, so only a caller that shows or acts on
// sizes asks for it.
func (w *web) onDisk() []cachedRepo {
	var out []cachedRepo
	w.eachRepo(func(key, p string) {
		c := cachedRepo{key: key, size: diskUse(filepath.Join(p, ".git"))}
		if wt, err := os.Readlink(filepath.Join(p, ".tree")); err == nil {
			c.size += diskUse(filepath.Join(p, wt))
		}
		c.used = lastUsed(p)
		out = append(out, c)
	})
	return out
}

// diskUse is the disk space below dir. It is a variable so a test can
// tell when a page measures the cache.
var diskUse = func(dir string) int64 {
	var n int64
	filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if info, err := d.Info(); err == nil {
			if st, ok := info.Sys().(*syscall.Stat_t); ok {
				n += st.Blocks * 512
			}
		}
		return nil
	})
	return n
}

// trim drops the repos requested longest ago until the cache fits its
// limit. A repo in use, fetched here or locked by another server, stays.
// keep, just fetched, goes last, and only when it alone is over the limit;
// trim then says so.
func (w *web) trim(keep string) error {
	repos := w.onDisk()
	var total int64
	for _, c := range repos {
		total += c.size
	}
	slices.SortFunc(repos, func(a, b cachedRepo) int {
		if (a.key == keep) != (b.key == keep) {
			if a.key == keep {
				return 1
			}
			return -1
		}
		return a.used.Compare(b.used)
	})
	for _, c := range repos {
		if total <= w.limit {
			return nil
		}
		w.mu.Lock()
		busy := w.busy[c.key] && c.key != keep
		w.mu.Unlock()
		if busy {
			continue
		}
		if c.key == keep && c.size <= w.limit {
			// Repos in use kept the cache over its limit; a later trim
			// drops them.
			logInfo("the cache stays over %s while repos in use fill it", sizeText(w.limit))
			return nil
		}
		if c.key == keep {
			// The caller holds keep's lock.
			w.remove(c.key)
			return &errno{syscall.EFBIG, fmt.Sprintf("%s takes %s, over the cache's limit of %s, so it was dropped; --disk sets the limit",
				c.key, sizeText(c.size), sizeText(w.limit))}
		}
		if !w.drop(c.key) {
			logInfo("keeps %s, %s, though the cache is over %s, since another server is fetching it", c.key, sizeText(c.size), sizeText(w.limit))
			continue
		}
		logInfo("dropped %s, %s, last requested %s, since the cache is over %s", c.key, sizeText(c.size), c.used.Format(time.DateTime), sizeText(w.limit))
		total -= c.size
	}
	return nil
}

// maxUnread is how long a cached repo stays without a request, and
// expireEvery how often a server looks for such repos.
const (
	maxUnread   = 30 * 24 * time.Hour
	expireEvery = 24 * time.Hour
)

// lastUsed is when the repo in dir was last requested, or fetched where
// no request is on record; zero where neither is.
func lastUsed(dir string) time.Time {
	for _, f := range []string{".used", ".fetched"} {
		if info, err := os.Stat(filepath.Join(dir, f)); err == nil {
			return info.ModTime()
		}
	}
	return time.Time{}
}

// expireLoop drops unread repos now and once every expireEvery, until the
// server ends.
func (w *web) expireLoop() {
	w.wg.Go(func() {
		tick := time.NewTicker(expireEvery)
		defer tick.Stop()
		for {
			w.expire(time.Now())
			select {
			case <-tick.C:
			case <-w.ctx.Done():
				return
			}
		}
	})
}

// expire deletes each cached repo nobody has requested for maxUnread
// before now. A repo in use, fetched here or locked by another server,
// stays. What an earlier drop left behind goes first.
func (w *web) expire(now time.Time) {
	for _, root := range []string{w.root, w.private} {
		if root == "" {
			continue
		}
		entries, _ := os.ReadDir(root)
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), dropPrefix) {
				os.RemoveAll(filepath.Join(root, e.Name()))
			}
		}
	}
	var old []string
	w.eachRepo(func(key, dir string) {
		if now.Sub(lastUsed(dir)) > maxUnread {
			old = append(old, key)
		}
	})
	for _, key := range old {
		w.expireRepo(key, now)
	}
}

// expireRepo deletes the repo key unless it is in use or was requested
// since the walk that found it.
func (w *web) expireRepo(key string, now time.Time) {
	dir := w.dirOf(key)
	unlock, err := flockDir(dir, syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return
	}
	if err == nil {
		defer unlock()
	}
	var used time.Time
	trash, gone := w.unlink(key, func() bool {
		w.mu.Lock()
		busy := w.busy[key]
		w.mu.Unlock()
		used = lastUsed(dir)
		return !busy && now.Sub(used) > maxUnread
	})
	if !gone {
		return
	}
	size := diskUse(trash)
	os.RemoveAll(trash)
	last := "never"
	if !used.IsZero() {
		last = used.Format(time.DateTime)
	}
	logInfo("dropped %s, %s, last requested %s, since nobody read it for %d days", key, sizeText(size), last, maxUnread/(24*time.Hour))
}

// drop stops serving the repo key and deletes it from the cache, unless
// another server holds its lock, and reports whether it did. The servers
// on every address share the cache, and each knows only its own busy
// repos.
func (w *web) drop(key string) bool {
	dir := w.dirOf(key)
	unlock, err := flockDir(dir, syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return false
	}
	if err == nil {
		defer unlock()
	}
	w.remove(key)
	return true
}

// remove stops serving the repo key and deletes it from the cache. The
// caller holds its lock.
func (w *web) remove(key string) {
	trash, _ := w.unlink(key, func() bool { return true })
	os.RemoveAll(trash)
}

// unlink stops serving the repo key and takes it out of its place in the
// cache, unless still, asked while no visit can note itself and no repo
// can load, says it stays. It returns the directory that holds the files,
// for the caller to delete, and whether the repo went.
func (w *web) unlink(key string, still func() bool) (trash string, gone bool) {
	w.loadMu.Lock()
	defer w.loadMu.Unlock()
	w.mu.Lock()
	r := w.repos[key]
	w.mu.Unlock()
	if r != nil {
		r.mu.Lock()
	}
	if gone = still(); gone {
		root := w.root
		if inPrivate(w.dirOf(key)) {
			root = w.private
		}
		trash = moveOut(root, key)
	}
	if r != nil {
		r.mu.Unlock()
	}
	if gone {
		w.forget(r)
	}
	return trash, gone
}

// dropPrefix starts the name of a directory at the cache's root that holds
// a repo being deleted. No host's name starts with a dot.
const dropPrefix = ".drop-"

// removeDir deletes the directory of key in the cache at root, and the
// parents it leaves empty.
func (w *web) removeDir(root, key string) {
	os.RemoveAll(moveOut(root, key))
}

// moveOut moves the directory of key out of the cache at root in one step,
// so nothing serves a half-deleted repo, and removes the parents it leaves
// empty. It returns the directory the files are in now, "" if none are.
func moveOut(root, key string) string {
	dir := filepath.Join(root, filepath.FromSlash(key))
	trash, err := os.MkdirTemp(root, dropPrefix)
	if err == nil {
		if err = os.Rename(dir, filepath.Join(trash, "repo")); err != nil {
			os.Remove(trash)
			trash = ""
		}
	}
	// A full disk may refuse the new directory, and then the files go
	// where they are.
	if err != nil {
		os.RemoveAll(dir)
	}
	for d := filepath.Dir(dir); d != root && strings.HasPrefix(d, root); d = filepath.Dir(d) {
		if os.Remove(d) != nil {
			break
		}
	}
	return trash
}

// forget stops serving r and leaves the disk as it is.
func (w *web) forget(r *webRepo) {
	if r == nil {
		return
	}
	w.mu.Lock()
	if w.repos[r.key] == r {
		delete(w.repos, r.key)
	}
	w.mu.Unlock()
	r.mu.Lock()
	t := r.tree
	r.mu.Unlock()
	w.srv.remove(t)
	t.root.Close()
}
