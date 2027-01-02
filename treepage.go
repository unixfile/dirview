package dirview

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"math"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// maxCode caps the size of a file shown as a code page; larger files go raw.
const maxCode = 1 << 20

// name is the file below the tree that urlPath names, or "." for its root.
func (t *tree) name(urlPath string) string {
	rest := strings.TrimPrefix(urlPath, t.prefix)
	name := strings.TrimPrefix(path.Clean("/"+rest), "/")
	if name == "" {
		return "."
	}
	return name
}

func (t *tree) serve(w http.ResponseWriter, r *http.Request) {
	if first, rest, ok := t.versionIn(r.URL.Path); ok {
		t.serveVersion(w, r, first, rest)
		return
	}
	t.holdTree(w)
	name := t.name(r.URL.Path)
	// A first segment such as @5430ac3 named a version before versions
	// moved beside the tree's name, unless the tree holds an entry by that
	// name. It moves there for good, so old links still lead to it.
	if first, rest, _ := strings.Cut(name, "/"); t.hasVersions() && atSegment.MatchString(first) {
		if _, err := fs.Stat(t.fsys, first); err != nil {
			if t.prefix == rooted("/") {
				t.serveVersion(w, r, first, rest)
				return
			}
			u := (&url.URL{Path: versionPrefix(t.prefix, first) + rest}).String()
			if strings.HasSuffix(r.URL.Path, "/") && rest != "" {
				u += "/"
			}
			if r.URL.RawQuery != "" {
				u += "?" + r.URL.RawQuery
			}
			http.Redirect(w, r, u, http.StatusMovedPermanently)
			return
		}
	}
	info, err := fs.Stat(t.fsys, name)
	if ref := (*refusal)(nil); errors.As(err, &ref) {
		t.fail(w, r, name, http.StatusForbidden, t.why(ref))
		return
	}
	if err != nil {
		t.notFound(w, r, name)
		return
	}
	if info.IsDir() && !strings.HasSuffix(r.URL.Path, "/") {
		// Without the slash, relative links in the listing resolve one level up.
		u := r.URL.EscapedPath() + "/"
		if r.URL.RawQuery != "" {
			u += "?" + r.URL.RawQuery
		}
		http.Redirect(w, r, u, http.StatusMovedPermanently)
		return
	}
	if q, ok := r.URL.Query()["search"]; ok && info.IsDir() {
		t.serveSearch(w, r, name, q[0])
		return
	}
	if _, ok := r.URL.Query()["backlinks"]; ok && !info.IsDir() {
		t.serveBacklinks(w, r, name)
		return
	}
	if _, ok := r.URL.Query()["log"]; ok {
		if isFeed(r) {
			t.serveFeed(w, r, name, info.IsDir())
			return
		}
		t.serveLog(w, r, name, info.IsDir())
		return
	}
	if _, ok := r.URL.Query()["state"]; ok {
		t.serveState(w, r, name)
		return
	}
	if _, ok := r.URL.Query()["status"]; ok && t.web != nil {
		t.web.serveStatus(w, r)
		return
	}
	if _, ok := r.URL.Query()["timeline"]; ok {
		t.serveTimeline(w, r, name, info.IsDir())
		return
	}
	if hash, ok := r.URL.Query()["commit"]; ok {
		if q := r.URL.Query(); q.Has("decl") {
			t.serveDecl(w, r, name, info.IsDir(), hash[0], q.Get("file"), q.Get("decl"))
			return
		}
		t.serveCommit(w, r, name, info.IsDir(), hash[0])
		return
	}
	if info.IsDir() {
		t.serveDir(w, r, name)
		return
	}
	if _, ok := r.URL.Query()[pdfQuery]; ok && isMarkdown(name) && t.srv != nil && t.srv.pdf != nil {
		t.srv.pdf(w, r, t, name)
		return
	}
	if _, raw := r.URL.Query()["raw"]; raw {
		t.serveRaw(w, r, name, info)
		return
	}
	switch {
	case isMarkdown(name):
		t.serveMarkdown(w, r, name)
	case info.Size() <= maxCode:
		t.serveCode(w, r, name, info)
	default:
		t.serveRaw(w, r, name, info)
	}
}

func isMarkdown(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".md", ".markdown":
		return true
	}
	return false
}

func isText(b []byte) bool {
	return utf8.Valid(b) && bytes.IndexByte(b, 0) < 0
}

func (t *tree) serveMarkdown(w http.ResponseWriter, r *http.Request, name string) {
	b, err := fs.ReadFile(t.fsys, name)
	if err != nil {
		t.fail(w, r, name, http.StatusInternalServerError, err.Error())
		return
	}
	body, err := renderMarkdown(b, t.missing(name), t.webBase())
	if err != nil {
		t.fail(w, r, name, http.StatusInternalServerError, err.Error())
		return
	}
	body = template.HTML(t.logLine(r.Context(), name, b)) + body
	t.render(w, r, http.StatusOK, page{Title: name, Crumbs: t.crumbs(name), Kind: "doc", Columns: true, Body: body, Raw: true, PDF: t.pdfOffered()})
}

// webBase is where t's docs send a link to a forge: the web address, the
// base path alone on the web address itself, or nil where no server here serves it, eg on
// a share.
func (t *tree) webBase() *string {
	if t.base != nil {
		return t.base.webBase()
	}
	switch s := t.srv; {
	case s == nil:
		return nil
	case s.web != nil:
		return &basePath
	case s.webURL != "":
		return &s.webURL
	}
	return nil
}

// missing reports, for the doc name, whether a relative link names
// nothing the reader could open. A link that climbs out of the tree may
// land in another tree, so it counts as found.
func (t *tree) missing(name string) func(string) bool {
	dir := path.Dir(name)
	return func(dest string) bool {
		target := path.Join(dir, dest)
		if target == ".." || strings.HasPrefix(target, "../") {
			return false
		}
		_, err := fs.Stat(t.fsys, target)
		return errors.Is(err, fs.ErrNotExist)
	}
}

// serveCode shows a text file as a highlighted code page with numbered,
// linkable lines; ?scopes draws each block of code as a box, ?tree
// shows the syntax tree, ?gron shows a JSON file as one line per node, and
// ?json, ?yaml and ?keyval show a file in one of those formats in another.
// Binary files go raw.
func (t *tree) serveCode(w http.ResponseWriter, r *http.Request, name string, info fs.FileInfo) {
	b, err := fs.ReadFile(t.fsys, name)
	if err != nil {
		t.fail(w, r, name, http.StatusInternalServerError, err.Error())
		return
	}
	q := r.URL.Query()
	if q.Has("tree") && q.Has("fold") {
		serveFold(w, r, name, b, q.Get("fold"), q.Get("sum"))
		return
	}
	if !isText(b) {
		t.serveRaw(w, r, name, info)
		return
	}
	var body strings.Builder
	body.WriteString(t.logLine(r.Context(), name, b))
	// The links to the other views and to the raw file float over the
	// code's top right corner; div.code bounds how far they follow the
	// page down. A tree that cannot be had says why above the flat code.
	_, scoped := q["scopes"]
	if _, ok := q["gron"]; ok && isJSON(name) {
		out, err := gron(b)
		if err == nil {
			body.WriteString(`<div class="code">` + codeViews(name, "gron") + highlightPage(gronLexer(), out, false) + `</div>`)
			t.render(w, r, http.StatusOK, page{Title: name, Crumbs: t.crumbs(name), Kind: "code", Body: template.HTML(body.String())})
			return
		}
		body.WriteString("<p class=\"own warn\">No gron view, since this is not valid JSON: " + template.HTMLEscapeString(err.Error()) + "</p>\n")
	}
	if from := formatOf(name); from != nil {
		if to := formatView(from, q); to != nil {
			code, err := formatPage(b, from, to)
			if err == nil {
				body.WriteString(formatNote(name, from, to))
				body.WriteString(`<div class="code">` + codeViews(name, to.name) + code + `</div>`)
				t.render(w, r, http.StatusOK, page{Title: name, Crumbs: t.crumbs(name), Kind: "code", Body: template.HTML(body.String())})
				return
			}
			body.WriteString(formatFail(from, to, err))
		}
	}
	if _, ok := q["tree"]; ok {
		tree, err := syntaxPage(r.Context(), name, pageHref(r.URL.Path), b)
		if err == nil {
			rows := tree.page()
			body.Grow(len(rows) + 1024)
			body.WriteString(`<div class="code">` + codeViews(name, "tree"))
			body.WriteString(rows)
			body.WriteString(`</div>`)
			t.render(w, r, http.StatusOK, page{Title: name, Crumbs: t.crumbs(name), Kind: "tree", Columns: true, Body: template.HTML(body.String())})
			return
		}
		logErr("no syntax tree for %s: %v", name, err)
		body.WriteString(treeNote(name, err))
	}
	view := "flat"
	if scoped {
		view = "scopes"
	}
	body.WriteString(`<div class="code">` + codeViews(name, view))
	code := highlightPage(codeLexer(name), b, scoped)
	if f := formatOf(name); f != nil && f.name == "keyval" {
		code = linkSpec(code)
	}
	body.WriteString(code)
	body.WriteString(`</div>`)
	p := page{Title: name, Crumbs: t.crumbs(name), Kind: "code", Body: template.HTML(body.String())}
	if width, ok := codeWidth(b); ok && !scoped {
		p.Columns, p.Cells = true, max(width, codeColumn)+numberCells
	}
	t.render(w, r, http.StatusOK, p)
}

// codeLines is one more than the most lines whose numbers fit the four
// digits a code page leaves them. numberCells is the cells a line's
// number takes, those digits and a space. codeColumn is the narrowest
// column of code in column view, in cells, which the page's head needs.
const (
	codeLines   = 10000
	numberCells = 5
	codeColumn  = 99
)

// codeWidth is how many cells src's longest line takes, a tab reaching
// the next multiple of eight as the browser sets it, and whether the file
// has fewer than codeLines lines. Column view sets a code page's column
// to that width and the number's, so no line wraps, since a line that
// scrolls cannot break across columns and one that wraps reads badly as
// code. A file with more lines takes no columns: a fifth digit of a line
// number would hang past the strip's edge and be cut off.
func codeWidth(src []byte) (int, bool) {
	lines := bytes.Count(src, []byte("\n"))
	if len(src) > 0 && src[len(src)-1] != '\n' {
		lines++
	}
	if lines >= codeLines {
		return 0, false
	}
	cell, widest := 0, 0
	for _, r := range string(src) {
		switch r {
		case '\n':
			cell = 0
			continue
		case '\r':
			continue
		case '\t':
			cell += 8 - cell%8
		default:
			cell += cells(r)
		}
		widest = max(widest, cell)
	}
	return widest, true
}

// cells is how many cells r takes in a monospace font: none for a
// combining mark, two for a wide East Asian character or an emoji, else
// one. The ranges are the common wide blocks, not the whole of Unicode's
// East Asian Width table.
func cells(r rune) int {
	switch {
	case unicode.In(r, unicode.Mn, unicode.Me):
		return 0
	case r >= 0x1100 && r <= 0x115f, r >= 0x2e80 && r <= 0x303e, r >= 0x3041 && r <= 0xa4cf,
		r >= 0xac00 && r <= 0xd7a3, r >= 0xf900 && r <= 0xfaff, r >= 0xfe30 && r <= 0xfe4f,
		r >= 0xff00 && r <= 0xff60, r >= 0xffe0 && r <= 0xffe6, r >= 0x1f300 && r <= 0x1faff,
		r >= 0x20000 && r <= 0x3fffd:
		return 2
	}
	return 1
}

// serveFold sends the rows of the syntax tree of src's fold n, which a
// tree page asks for when the fold first opens, or the whole tree for n
// "all", which the page asks for once it has loaded. sum names the source
// the page showed; a file changed since gets 409, and the page reloads.
// It answers before the rest of a code page's work, since the page that
// asks has that already, and compares the hash before it parses, so a
// stale request costs no parse. A tree that cannot be had gets 500, and
// the page closes the fold again.
func serveFold(w http.ResponseWriter, r *http.Request, name string, src []byte, n, sum string) {
	if sum != syntaxSum(src) {
		http.Error(w, "the file changed since the page was shown", http.StatusConflict)
		return
	}
	tree, err := syntaxPage(r.Context(), name, pageHref(r.URL.Path), src)
	if err != nil {
		logErr("no syntax tree for %s: %v", name, err)
		http.Error(w, "no syntax tree: "+err.Error(), http.StatusInternalServerError)
		return
	}
	rows := tree.html
	if n != "all" {
		i, err := strconv.Atoi(n)
		var ok bool
		if rows, ok = tree.fold(i); err != nil || !ok {
			http.Error(w, "no fold "+n, http.StatusNotFound)
			return
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	io.WriteString(w, rows)
}

// serveRaw sends the file itself. Text goes as plain text, so a stray .html
// or .ts file shows as source instead of rendering or downloading.
func (t *tree) serveRaw(w http.ResponseWriter, r *http.Request, name string, info fs.FileInfo) {
	f, err := t.fsys.Open(name)
	if err != nil {
		t.notFound(w, r, name)
		return
	}
	defer f.Close()
	rs, ok := f.(io.ReadSeeker)
	if !ok {
		t.fail(w, r, name, http.StatusInternalServerError, "file is not seekable")
		return
	}
	if strings.ToLower(path.Ext(name)) != ".svg" {
		head := make([]byte, 512)
		n, _ := io.ReadFull(rs, head)
		if isText(head[:n]) {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		}
		rs.Seek(0, io.SeekStart)
	}
	http.ServeContent(w, r, name, info.ModTime(), rs)
}

func (t *tree) serveDir(w http.ResponseWriter, r *http.Request, name string) {
	entries, err := fs.ReadDir(t.fsys, name)
	if err != nil {
		t.fail(w, r, name, http.StatusInternalServerError, err.Error())
		return
	}
	type item struct {
		name string
		dir  bool
		ref  *refusal
		info fs.FileInfo // nil when unknown or refused
	}
	details := r.URL.Query().Has("details")
	sortKey, sortRev := detailSort(r.URL.Query().Get("details"), t.noAges())
	// Entries reached through a link out of the tree are checked one by
	// one, since each may be refused. So is every entry of a shared tree.
	// A version holds only what git stored, so nothing leads out of it.
	outside := false
	if t.at == nil {
		_, err = t.root.Stat(name)
		outside = err != nil || t.shared
	}
	var items []item
	for _, e := range entries {
		n := e.Name()
		if t.unlisted(name, n) {
			continue
		}
		dir := e.IsDir()
		var ref *refusal
		var info fs.FileInfo
		if e.Type()&fs.ModeSymlink != 0 || outside {
			ref = t.refused(path.Join(name, n))
			if ref != nil {
				if ref.link == path.Join(name, n) {
					dir = ref.dir
				}
			} else if i, err := fs.Stat(t.fsys, path.Join(name, n)); err == nil {
				dir, info = i.IsDir(), i
			}
		} else if details {
			info, _ = e.Info()
		}
		items = append(items, item{n, dir, ref, info})
	}
	slices.SortStableFunc(items, func(a, b item) int {
		if a.dir != b.dir {
			if a.dir {
				return -1
			}
			return 1
		}
		return strings.Compare(a.name, b.name)
	})
	// A sorted details view orders by size or time as ls does, largest or
	// newest first. An entry without the value goes last and keeps its
	// name order: a directory under -S, a refused entry under either.
	if sortKey != "" {
		val := func(it item) int64 {
			switch {
			case it.info == nil, sortKey == "S" && it.dir:
				return math.MinInt64
			case sortKey == "S":
				return it.info.Size()
			}
			return it.info.ModTime().UnixNano()
		}
		slices.SortStableFunc(items, func(a, b item) int { return cmp.Compare(val(b), val(a)) })
	}
	// -r reverses the whole order, name order included.
	if details && sortRev {
		slices.Reverse(items)
	}

	var body strings.Builder
	line := t.dirLine(r.Context(), name)
	body.WriteString(line)
	body.WriteString("<ul class=\"listing\">\n")
	// The first row names the commands behind the directory's views: its
	// names and its details, drawn as a code page's views. The view on
	// screen shows as text, the others as links. A directory with commits
	// has its history as the row's last view, as the history's own page
	// does; on a version it is the directory's history as it is now, as in
	// the timeline's menu. The details view stays on
	// while the reader moves between directories, as a file manager's does.
	view, lead := "", ""
	flags := sortFlags(sortKey, sortRev)
	if details {
		view = detailsQuery(flags)
		lead = detailFields(nil, true, true, time.Time{})
	}
	cmd := func(label, href string, here bool) string {
		if here {
			return "<span>" + template.HTMLEscapeString(label) + "</span>"
		}
		return "<a href=\"" + href + "\">" + template.HTMLEscapeString(label) + "</a>"
	}
	// The details view names the sorts it offers, so the palette lists
	// every one from either view: -S and -t, or -S alone on a version,
	// which has no ages.
	sorts := " data-sorts=\"" + sortsOffered(t.noAges()) + "\""
	detailsLink := "<span" + sorts + ">" + template.HTMLEscapeString(detailsCmd(flags, details)) + "</span>"
	if !details {
		detailsLink = "<a href=\"?details\"" + sorts + ">" + template.HTMLEscapeString(detailsLabel) + "</a>"
	}
	history := ""
	if line != "" {
		history = " <a class=\"history\" href=\"" + template.HTMLEscapeString(t.historyURL(name)) + "\">" + template.HTMLEscapeString(logLabel) + "</a>"
	}
	body.WriteString("<li class=\"cmds\">" + cmd(namesLabel, "./", !details) + " " + detailsLink + history + "</li>\n")
	if details {
		body.WriteString(detailHeader(sortKey, sortRev, t.noAges()))
	}
	if name != "." {
		body.WriteString("<li>" + lead + "<a href=\"../" + view + "\">../</a></li>\n")
	}
	now := time.Now()
	for _, it := range items {
		label := it.name
		if it.dir {
			label += "/"
		}
		href := (&url.URL{Path: label}).String()
		if it.dir {
			href += view
		}
		if details {
			lead = detailFields(it.info, it.dir, t.noAges(), now)
		}
		if it.ref != nil && (t.shared || t.public) {
			fmt.Fprintf(&body, "<li class=\"refused\">%s%s <span class=\"own\">refused</span></li>\n", lead, template.HTMLEscapeString(label))
			continue
		}
		if it.ref != nil {
			fmt.Fprintf(&body, "<li class=\"refused\">%s<a href=\"%s\" title=\"%s\">%s</a> <span class=\"own\">refused</span></li>\n",
				lead, template.HTMLEscapeString(href), template.HTMLEscapeString(it.ref.Error()), template.HTMLEscapeString(label))
			continue
		}
		fmt.Fprintf(&body, "<li>%s<a href=\"%s\">%s</a></li>\n",
			lead, template.HTMLEscapeString(href), template.HTMLEscapeString(label))
	}
	body.WriteString("</ul>\n")
	t.render(w, r, http.StatusOK, page{
		Title:   t.title(name),
		Crumbs:  t.crumbs(name),
		Kind:    "dir",
		Columns: true,
		Body:    template.HTML(body.String()),
	})
}
