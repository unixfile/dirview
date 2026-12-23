package dirview

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

const (
	// maxNameHits and maxLineHits bound each level of a search, so one
	// level cannot use up the answer; maxSearchRows bounds the whole.
	maxNameHits   = 30
	maxLineHits   = 100
	maxSearchRows = 300
	// maxFileLines is how many lines of one file a search shows; the rest
	// are counted.
	maxFileLines = 3
	// rowLead is how far along a result's row, path included, a match may
	// start before the line is cut; leadBefore is how much of the line
	// stays before a match once it is.
	rowLead    = 50
	leadBefore = 16
	// maxSearchFile skips larger files for content, as a code page does.
	maxSearchFile = maxCode
	// searchBudget bounds one search, since a tree may hold many files; the
	// answer says when it stopped early.
	searchBudget = 500 * time.Millisecond
	// minContentQuery is the shortest query searched in contents; one
	// letter matches nearly every line.
	minContentQuery = 2
)

// unsearched names the hidden directories a search leaves out: stores
// that machines write, not people, which would swamp the answer. Other
// dot entries, eg .gitignore, .github or .vscode, are searched as the
// listing shows them.
var unsearched = map[string]bool{
	// version control
	".git": true, ".hg": true, ".svn": true, ".jj": true, ".bzr": true,
	// environments and caches
	".venv": true, ".tox": true, ".cache": true, ".mypy_cache": true,
	".pytest_cache": true, ".ruff_cache": true, ".gradle": true, ".next": true,
}

// hit is one search result: a name that matched, or a line that did.
type hit struct {
	Href string `json:"href"`
	Path string `json:"path"`
	Line int    `json:"line,omitempty"`
	Text string `json:"text,omitempty"`
	More int    `json:"more,omitempty"` // this file's further matching lines, on its last row

	Depth   int  `json:"depth,omitempty"`   // levels below the searched directory
	Ignored bool `json:"ignored,omitempty"` // git ignores it
}

type found struct {
	Names []hit `json:"names"`
	Lines []hit `json:"lines"`
	Files int   `json:"files"` // files searched for content
	Cut   bool  `json:"cut"`   // stopped at the time budget or the hit limits
	// Web reads the query on the web address, when it is a forge's URL.
	Web *hit `json:"web,omitempty"`
	// Wider leads to a search of a whole account, from a listing of part
	// of it; Note says what was searched, where it is no files.
	Wider *hit   `json:"wider,omitempty"`
	Note  string `json:"note,omitempty"`
}

// serveSearch answers ?search=q below name: names that hold q, and lines
// that hold it, ignoring case, nearest first. Each hit's Path is relative
// to name. It reads the tree through its
// own file system, so a share searches only what it would serve. The
// directories in unsearched are skipped.
func (t *tree) serveSearch(w http.ResponseWriter, r *http.Request, name, q string) {
	ctx, cancel := context.WithTimeout(r.Context(), searchBudget)
	defer cancel()
	res := t.search(ctx, name, q)
	res.Web = t.webHit(q)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(res)
}

// webHit reads the query on the web address when it is a link to a repo
// on a forge, or a file in one, with or without its scheme, eg
// github.com/junegunn/fzf.
func (t *tree) webHit(q string) *hit {
	base := t.webBase()
	q = strings.TrimSpace(q)
	if base == nil || strings.ContainsAny(q, " \t") {
		return nil
	}
	if !strings.Contains(q, "://") {
		q = "https://" + q
	}
	u, err := url.Parse(q)
	if err != nil {
		return nil
	}
	_, p := webPath(u)
	if p == "" {
		return nil
	}
	return &hit{Href: *base + (&url.URL{Path: p, Fragment: u.Fragment}).String(), Path: strings.TrimPrefix(p, "/")}
}

// search answers q below dir, level by level: dir's own entries, then what
// lies one directory down, and so on, so a deep tree cannot crowd out a
// shallow one. What git ignores waits until every other entry is done.
func (t *tree) search(ctx context.Context, dir, q string) found {
	lq := strings.ToLower(strings.TrimSpace(q))
	s := searcher{t: t, fsys: t.fsys, workers: runtime.GOMAXPROCS(0), ctx: ctx,
		dir: dir, lq: lq, needle: []byte(lq), contents: len(lq) >= minContentQuery,
		fold: newFolder([]byte(lq)), ignored: map[string]bool{}, res: found{Names: []hit{}, Lines: []hit{}}}
	if lq == "" {
		return s.res
	}
	if c, ok := s.fsys.(commitFS); ok {
		c.ctx = ctx
		s.fsys, s.workers = c, 1
	}
	entries, err := fs.ReadDir(s.fsys, dir)
	if err != nil {
		s.res.Cut = true
		return s.res
	}
	s.gitIgnored(dir)
	s.walk(s.listed(dir, entries))
	if !s.done() {
		first := s.deferred
		s.deferred, s.ignored, s.ignoring = nil, nil, true
		s.walk(first)
	}
	return s.res
}

// searcher holds one search's state as it walks.
type searcher struct {
	t        *tree
	fsys     fs.FS // the tree's; a version's ends its gits with ctx
	workers  int   // one per CPU, or one for a version, where each file read may start a git
	ctx      context.Context
	dir      string
	lq       string
	needle   []byte
	contents bool
	fold     *folder  // nil when the needle needs a lowered copy of the text
	bufs     [][]byte // each worker's buffer for the files it reads
	res      found
	ignored  map[string]bool // paths git ignores, by their path in the tree
	deferred []searchEntry   // ignored entries met so far
	ignoring bool            // walking the deferred entries
	depth    int
	names    int // name hits at this level
	lines    int // line hits at this level
}

type searchEntry struct {
	path string
	d    fs.DirEntry
}

// done reports whether the search must stop, and says so in its answer.
func (s *searcher) done() bool {
	if s.ctx.Err() != nil {
		s.res.Cut = true
		return true
	}
	return s.full()
}

// full reports whether the answer holds all the rows it may, and says so
// in it.
func (s *searcher) full() bool {
	if len(s.res.Names)+len(s.res.Lines) >= maxSearchRows {
		s.res.Cut = true
		return true
	}
	return false
}

// searchBatch is how many entries of a level the workers read before the
// walk takes their answers in order; a level stops early at its hit
// limits, so a smaller batch reads fewer files a search does not show.
const searchBatch = 256

// scanned is a worker's answer for one entry: a directory's listing, or a
// file's matching lines.
type scanned struct {
	ran     bool          // a worker reached it before the search stopped
	entries []fs.DirEntry // a directory's entries, nil if it cannot be read
	repo    bool          // the directory holds .git
	ignores []string      // what git ignores below a repo, relative to it
	text    bool          // a text file small enough to search
	lines   []hit         // its first maxFileLines matching lines
	total   int           // all its matching lines
}

// walk visits entries, then the entries of the directories among them,
// and so on down. An entry git ignores goes to deferred. Workers read a
// batch of entries at a time; the walk then takes their answers in the
// entries' order, so the answer is the one a walk on its own would give.
// When the time runs out, the walk still takes the batch: what the workers
// read, and the names of the rest, which need no read.
func (s *searcher) walk(level []searchEntry) {
	for s.depth = 0; len(level) > 0; s.depth++ {
		s.names, s.lines = 0, 0
		var next []searchEntry
		for len(level) > 0 {
			if s.done() {
				return
			}
			batch := level[:min(searchBatch, len(level))]
			level = level[len(batch):]
			scans := s.scan(batch)
			for i, e := range batch {
				if s.full() {
					return
				}
				if s.ignored[e.path] {
					s.deferred = append(s.deferred, e)
					continue
				}
				if !scans[i].ran {
					s.res.Cut = true
				}
				s.take(e, &scans[i])
				if e.d.IsDir() && scans[i].entries != nil {
					// A repo inside the tree has its own ignores.
					if scans[i].repo {
						s.addIgnored(e.path, scans[i].ignores)
					}
					next = append(next, s.listed(e.path, scans[i].entries)...)
				}
			}
		}
		level = next
	}
}

// scan reads batch on s.workers workers: each directory's entries, and
// each file's matching lines while the level can still show lines. A
// worker takes a run of entries that share a directory, so it opens that
// directory once for the run.
func (s *searcher) scan(batch []searchEntry) []scanned {
	out := make([]scanned, len(batch))
	files := s.contents && s.lines < maxLineHits
	var runs []int // where each run starts
	for i, e := range batch {
		if i == 0 || i-runs[len(runs)-1] == maxRun || path.Dir(e.path) != path.Dir(batch[i-1].path) {
			runs = append(runs, i)
		}
	}
	runs = append(runs, len(batch))
	var next atomic.Int64
	var wg sync.WaitGroup
	workers := min(s.workers, len(runs)-1)
	for len(s.bufs) < workers {
		s.bufs = append(s.bufs, nil)
	}
	for w := range workers {
		wg.Go(func() {
			buf := s.bufs[w]
			defer func() { s.bufs[w] = buf }()
			o := s.opener()
			defer o.close()
			for {
				r := int(next.Add(1) - 1)
				if r >= len(runs)-1 {
					return
				}
				for i := runs[r]; i < runs[r+1]; i++ {
					if s.ctx.Err() != nil {
						return
					}
					e, sc := batch[i], &out[i]
					sc.ran = true
					switch {
					case s.ignored[e.path]:
					case e.d.IsDir():
						s.scanDir(o, e.path, sc)
					case files:
						buf = s.scanFile(o, e.path, e.d, sc, buf)
					}
				}
			}
		})
	}
	wg.Wait()
	return out
}

// maxRun bounds the entries one worker takes at a time, so a large
// directory is shared among workers.
const maxRun = 32

func (s *searcher) scanDir(o *dirOpener, p string, sc *scanned) {
	f, err := o.open(p)
	if err != nil {
		return
	}
	dir, ok := f.(fs.ReadDirFile)
	if !ok {
		f.Close()
		return
	}
	entries, err := dir.ReadDir(-1)
	f.Close()
	if err != nil {
		return
	}
	slices.SortFunc(entries, func(a, b fs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	if entries == nil {
		entries = []fs.DirEntry{}
	}
	sc.entries = entries
	if !s.ignoring && slices.ContainsFunc(entries, func(d fs.DirEntry) bool { return d.Name() == ".git" }) {
		sc.repo = true
		sc.ignores = s.t.ignoredBelow(s.ctx, p)
	}
}

// dirOpener opens a tree's entries relative to their directory, opened
// once for a run of them, and not from the tree's root, which costs a
// system call or two for each directory on the path. What it cannot open
// that way, eg a link out of the directory, it opens through the tree's
// file system, as does a tree whose file system checks each name: a
// share, a public tree and a version.
type dirOpener struct {
	t    *tree
	fsys fs.FS
	fast bool
	dir  string
	root *os.Root
}

func (s *searcher) opener() *dirOpener {
	t := s.t
	_, plain := s.fsys.(treeFS)
	return &dirOpener{t: t, fsys: s.fsys, fast: plain && t.root != nil && !t.shared && !t.public}
}

func (o *dirOpener) open(p string) (fs.File, error) {
	if o.fast {
		if dir := path.Dir(p); dir != o.dir {
			o.close()
			o.dir = dir
			o.root, _ = o.t.root.OpenRoot(dir)
		}
		if o.root != nil {
			if f, err := o.root.Open(path.Base(p)); err == nil {
				return f, nil
			}
		}
	}
	return o.fsys.Open(p)
}

func (o *dirOpener) close() {
	if o.root != nil {
		o.root.Close()
		o.root = nil
	}
	o.dir = ""
}

// scanFile finds the lines of p that hold the query. It reads p into buf
// and returns buf, grown if it had to be, for the next file.
func (s *searcher) scanFile(o *dirOpener, p string, d fs.DirEntry, sc *scanned, buf []byte) []byte {
	info, err := d.Info()
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxSearchFile {
		return buf
	}
	if size := int(info.Size()) + 1; cap(buf) < size {
		buf = make([]byte, 0, max(size, 64<<10))
	}
	b, err := readInto(o, p, buf[:0])
	if cap(b) > cap(buf) {
		buf = b
	}
	if err != nil || !isText(b) {
		return buf
	}
	sc.text = true
	rel := s.rel(p)
	add := func(i int, line []byte) {
		sc.total++
		if len(sc.lines) < maxFileLines {
			text := around(strings.TrimSpace(string(line)), s.lq, len(rel))
			sc.lines = append(sc.lines, hit{Href: s.t.href(p, i+1), Path: rel, Line: i + 1, Text: text, Depth: s.depth, Ignored: s.ignoring})
		}
	}
	if s.fold != nil {
		s.fold.lines(b, add)
		return buf
	}
	// A query outside ASCII is matched in the text as Unicode lowers it.
	lower := bytes.ToLower(b)
	if !bytes.Contains(lower, s.needle) {
		return buf
	}
	for i, line := range bytes.Split(lower, []byte("\n")) {
		if bytes.Contains(line, s.needle) {
			// Lowering may change a line's length outside ASCII but
			// keeps its newlines, so the line is cut from the original
			// by number.
			add(i, []byte(lineAt(b, i)))
		}
	}
	return buf
}

// readInto reads p into buf's spare room, growing it as needed.
func readInto(o *dirOpener, p string, buf []byte) ([]byte, error) {
	f, err := o.open(p)
	if err != nil {
		return buf, err
	}
	defer f.Close()
	for {
		if len(buf) == cap(buf) {
			buf = append(buf, 0)[:len(buf)]
		}
		n, err := f.Read(buf[len(buf):cap(buf)])
		buf = buf[:len(buf)+n]
		if err == io.EOF {
			return buf, nil
		}
		if err != nil {
			return buf, err
		}
	}
}

func (s *searcher) rel(p string) string {
	if s.dir == "." {
		return p
	}
	return strings.TrimPrefix(p, s.dir+"/")
}

// listed keeps what a search covers. What a listing leaves out, search
// leaves out too: a share hides dot entries, though its file system lists
// them.
func (s *searcher) listed(dir string, entries []fs.DirEntry) []searchEntry {
	var out []searchEntry
	for _, d := range entries {
		if s.t.unlisted(dir, d.Name()) || d.IsDir() && unsearched[d.Name()] {
			continue
		}
		out = append(out, searchEntry{path.Join(dir, d.Name()), d})
	}
	return out
}

// gitIgnored adds what git ignores below dir.
func (s *searcher) gitIgnored(dir string) {
	s.addIgnored(dir, s.t.ignoredBelow(s.ctx, dir))
}

func (s *searcher) addIgnored(dir string, paths []string) {
	for _, p := range paths {
		s.ignored[path.Join(dir, p)] = true
	}
}

// ignoredBelow returns what git ignores below dir, relative to it. A
// directory that is itself ignored comes back as "./": the reader
// searching there asked for it, so nothing in it counts as ignored. A
// version has no ignored files, and a clean clone on the web address none
// worth a process, so neither asks.
func (t *tree) ignoredBelow(ctx context.Context, dir string) []string {
	if t.at != nil || t.web != nil {
		return nil
	}
	paths, ok := t.ignores.get(dir)
	if ok {
		return paths
	}
	out, err := git(ctx, filepath.Join(t.dir, filepath.FromSlash(dir)), "ls-files", "-z", "--others", "--ignored", "--exclude-standard", "--directory")
	if err != nil && ctx.Err() != nil {
		return nil
	}
	// A directory outside any repo fails too, and keeps that answer.
	if err == nil {
		for _, p := range strings.Split(string(out), "\x00") {
			if p = strings.TrimSuffix(p, "/"); p != "" && p != "." {
				paths = append(paths, p)
			}
		}
	}
	t.ignores.put(dir, paths)
	return paths
}

// ignoredTTL is how long a tree keeps git's answer for a directory. Each
// keystroke of a query searches again, and asking git each time starts a
// process for every repo the walk meets. A file git ignores that appears
// meanwhile is searched as if it were not ignored until the answer expires.
const ignoredTTL = 10 * time.Second

// ignoredCache keeps, by directory, what git ignores below it, relative to
// it.
type ignoredCache struct {
	mu   sync.Mutex
	dirs map[string]ignoredDir
}

type ignoredDir struct {
	at    time.Time
	paths []string
}

func (c *ignoredCache) get(dir string) ([]string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	d, ok := c.dirs[dir]
	if !ok || time.Since(d.at) >= ignoredTTL {
		return nil, false
	}
	return d.paths, true
}

// put keeps paths for dir and drops the answers that have expired.
func (c *ignoredCache) put(dir string, paths []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.dirs == nil {
		c.dirs = map[string]ignoredDir{}
	}
	for k, d := range c.dirs {
		if time.Since(d.at) >= ignoredTTL {
			delete(c.dirs, k)
		}
	}
	c.dirs[dir] = ignoredDir{time.Now(), paths}
}

// take adds what a worker found for e to the answer, within the limits.
func (s *searcher) take(e searchEntry, sc *scanned) {
	p, d := e.path, e.d
	rel := s.rel(p)
	if strings.Contains(strings.ToLower(d.Name()), s.lq) {
		if s.names == maxNameHits {
			s.res.Cut = true
		} else {
			s.names++
			label, full := rel, p
			if d.IsDir() {
				label += "/"
				full += "/"
			}
			s.res.Names = append(s.res.Names, hit{Href: s.t.href(full, 0), Path: label, Depth: s.depth, Ignored: s.ignoring})
		}
	}
	if d.IsDir() || !s.contents {
		return
	}
	if s.lines == maxLineHits {
		s.res.Cut = true
		return
	}
	if !sc.text {
		return
	}
	s.res.Files++
	shown := 0
	for _, h := range sc.lines {
		if s.lines == maxLineHits {
			break
		}
		shown++
		s.lines++
		s.res.Lines = append(s.res.Lines, h)
	}
	if shown > 0 {
		s.res.Lines[len(s.res.Lines)-1].More = sc.total - shown
	}
}

// href links a result: a line of a code page by its anchor, anything
// else by its page.
func (t *tree) href(p string, line int) string {
	u := (&url.URL{Path: t.prefix + p}).String()
	if line > 0 && !isMarkdown(p) {
		u += "#L" + strconv.Itoa(line)
	}
	return u
}

// lineAt returns line i of b, trimmed.
func lineAt(b []byte, i int) string {
	for ; i > 0; i-- {
		n := bytes.IndexByte(b, '\n')
		if n < 0 {
			return ""
		}
		b = b[n+1:]
	}
	if n := bytes.IndexByte(b, '\n'); n >= 0 {
		b = b[:n]
	}
	return strings.TrimSpace(string(b))
}

// around cuts a line so its match shows on a result's one row: from the
// line's start when the match falls early enough beside a path of pathLen
// bytes, or else from shortly before the match. A line whose length
// changes when lowered shows from its start, since the match's offset does
// not carry over. The result is at most 200 bytes, cut at a rune boundary.
func around(s, lq string, pathLen int) string {
	lower := strings.ToLower(s)
	at := strings.Index(lower, lq)
	if len(lower) == len(s) && at > max(rowLead-pathLen, leadBefore) {
		start := at
		for n := 0; n < leadBefore && start > 0; n++ {
			_, size := utf8.DecodeLastRuneInString(s[:start])
			start -= size
		}
		s = "…" + s[start:]
	}
	if len(s) > 200 {
		cut := 200
		for cut > 0 && !utf8.RuneStart(s[cut]) {
			cut--
		}
		s = s[:cut] + "…"
	}
	return s
}

// folder finds an ASCII query in text without lowering a copy of it. It
// looks for the query's rarest byte in both its cases, which the CPU's
// byte search does fast, and compares the query around each.
type folder struct {
	needle []byte // lower case
	k      int    // the anchor: the needle's rarest byte
	lo, up byte   // the anchor in both cases
}

// newFolder returns a folder for needle, or nil if needle holds a byte
// outside ASCII or a newline, which only a lowered copy of the text
// matches as before. Unlike a lowered copy, a folder does not match the
// two letters outside ASCII that Unicode lowers into it: the Kelvin sign
// as k, and İ as i.
func newFolder(needle []byte) *folder {
	f := &folder{needle: needle}
	best := -1
	for i, c := range needle {
		if c >= utf8.RuneSelf || c == '\n' {
			return nil
		}
		if r := rarity(c); r > best {
			best, f.k = r, i
		}
	}
	f.lo = needle[f.k]
	f.up = f.lo
	if 'a' <= f.lo && f.lo <= 'z' {
		f.up = f.lo - 'a' + 'A'
	}
	return f
}

// rarity ranks a byte by how seldom text holds it: letters by their
// frequency in English, space and code's punctuation as common.
func rarity(c byte) int {
	const letters = "etaoinsrhldcumfpgwybvkxjqz"
	switch {
	case c == ' ':
		return 0
	case 'a' <= c && c <= 'z':
		return 10 + strings.IndexByte(letters, c)
	case '0' <= c && c <= '9':
		return 20
	case strings.IndexByte("_.,()/-\"'=:;{}", c) >= 0:
		return 5
	}
	return 40
}

// anchors is where the next lo and up lie in a text, at or after the
// place last searched from: -2 before the first look, -1 when none is left.
// Kept between calls of next, they let each case be read once per text.
type anchors struct{ lo, up int }

// next returns where the needle first starts in b at or after from,
// ignoring case, or -1. a goes from one call to the next on the same b,
// with from never falling.
func (f *folder) next(b []byte, from int, a *anchors) int {
	n := len(f.needle)
	for i := from; ; {
		if a.lo != -1 && a.lo < i {
			if a.lo = bytes.IndexByte(b[i:], f.lo); a.lo >= 0 {
				a.lo += i
			}
		}
		if a.up != -1 && a.up < i {
			if a.up = bytes.IndexByte(b[i:], f.up); a.up >= 0 {
				a.up += i
			}
		}
		c := a.lo
		if c < 0 || a.up >= 0 && a.up < c {
			c = a.up
		}
		if c < 0 {
			return -1
		}
		if at := c - f.k; at >= from && at+n <= len(b) && f.equal(b[at:at+n]) {
			return at
		}
		i = c + 1
	}
}

func (f *folder) equal(b []byte) bool {
	for i, c := range b {
		if 'A' <= c && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != f.needle[i] {
			return false
		}
	}
	return true
}

// lines calls add for each line of b that holds the needle, with its
// index from 0 and its text.
func (f *folder) lines(b []byte, add func(int, []byte)) {
	line, from := 0, 0 // line is the index of the line that starts at from
	a := anchors{-2, -2}
	if f.lo == f.up {
		a.up = -1
	}
	for {
		at := f.next(b, from, &a)
		if at < 0 {
			return
		}
		start := from
		if n := bytes.Count(b[from:at], []byte{'\n'}); n > 0 {
			line += n
			start = from + bytes.LastIndexByte(b[from:at], '\n') + 1
		}
		end := bytes.IndexByte(b[at:], '\n')
		if end < 0 {
			add(line, b[start:])
			return
		}
		add(line, b[start:at+end])
		line++
		from = at + end + 1
	}
}
