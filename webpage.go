package dirview

import (
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
)

// crumbs link the root and each segment of a path that no tree serves.
func webCrumbs(key string) []crumb {
	out := []crumb{indexCrumb}
	segs := strings.Split(key, "/")
	for i, s := range segs {
		c := crumb{Label: s}
		if i < len(segs)-1 {
			c.Href = (&url.URL{Path: rooted("/" + strings.Join(segs[:i+1], "/") + "/")}).String()
		}
		out = append(out, c)
	}
	return out
}

func (w *web) render(rw http.ResponseWriter, r *http.Request, status int, title string, crumbs []crumb, kind string, body string) {
	render(rw, r, status, page{Title: title, Crumbs: crumbs, Kind: kind, Body: template.HTML(body), NoStop: true, Nav: true, NavPath: navPath(r), Keep: w.public})
}

// hold lets a CDN hold a page of a public server that lists repos or says
// how to read one. Such a page is Fixed, see tree.render.
func (w *web) hold(rw http.ResponseWriter) {
	if w.public {
		holdAtEdge(rw, edgeNow)
	}
}

// navPath is the page's path as the navigation box holds it, without the
// base or the leading slash, eg github.com/junegunn/fzf/README.md. What
// repoTarget would read as a URL's marks is escaped, eg C%23 for C#.
func navPath(r *http.Request) string {
	p, ok := unrooted(r.URL.Path)
	if !ok {
		return ""
	}
	return boxEscaper.Replace(strings.TrimPrefix(p, "/"))
}

var boxEscaper = strings.NewReplacer("%", "%25", "#", "%23", "?", "%3F")

func (w *web) fail(rw http.ResponseWriter, r *http.Request, status int, msg string) {
	w.render(rw, r, status, "not found", []crumb{indexCrumb, {Label: "not found"}}, "error",
		"<pre class=\"error\">"+template.HTMLEscapeString(msg)+"</pre>")
}

// serveRoot says how to read a repo, in the navigation box, which has
// the keyboard here; on a reader's server it links back to the trees. It
// names nothing in the cache. The box asks /?repo=, which redirects to
// the repo.
func (w *web) serveRoot(rw http.ResponseWriter, r *http.Request) {
	if q := strings.TrimSpace(r.URL.Query().Get("repo")); q != "" {
		http.Redirect(rw, r, repoTarget(q), http.StatusSeeOther)
		return
	}
	esc := template.HTMLEscapeString
	var body strings.Builder
	fmt.Fprintf(&body, "<p class=\"own\">Type in the box above a repo, eg github.com/junegunn/fzf, a forge's link to a file in one, or a git remote, eg git@codeberg.org:owner/repo. A host or an account lists its repos, eg git.suckless.org. A path after this address does the same, eg <a href=\"%[1]s/github.com/junegunn/fzf/\">%[1]s/github.com/junegunn/fzf</a>.</p>\n", basePath)
	if u := w.srv.homeURL; u != "" && !w.public {
		fmt.Fprintf(&body, "<p class=\"own\">Trees: <a href=\"%s/\">%s/</a></p>\n", esc(u), esc(strings.TrimPrefix(u, "http://")))
	}
	w.hold(rw)
	render(rw, r, http.StatusOK, page{Title: "web", Crumbs: []crumb{{Label: "index"}}, Kind: "index", Body: template.HTML(body.String()), NoStop: true, Nav: true, NavFocus: true, Keep: w.public, Fixed: w.public})
}

// portFirst matches a host's port, and not scp's path, after the colon in
// eg git.example.com:8443/owner/repo.
var portFirst = regexp.MustCompile(`^[^@/:]+:[0-9]{1,5}(/|$)`)

// repoTarget is the URL on the web address for what the box took: a path,
// with or without https://, or a git remote in ssh or scp form, eg
// git@github.com:junegunn/fzf.git. A forge's view of a file becomes the
// file here, since a repo in the cache takes the path as its own. A marked
// line, eg #L10, goes along.
func repoTarget(q string) string {
	web := strings.HasPrefix(q, "https://") || strings.HasPrefix(q, "http://")
	colon, slash := strings.Index(q, ":"), strings.Index(q, "/")
	if remote := strings.Contains(q, "://") || colon >= 0 && (slash < 0 || colon < slash) && !portFirst.MatchString(q); remote && !web {
		if key := repoKey(q); key != "" {
			return (&url.URL{Path: rooted("/" + key + "/")}).String()
		}
	}
	q = strings.TrimPrefix(strings.TrimPrefix(q, "https://"), "http://")
	p, frag, _ := strings.Cut(q, "#")
	p, _, _ = strings.Cut(p, "?")
	// A name typed with a bare %, eg 100%.md, is no escape and stays.
	if plain, err := url.PathUnescape(p); err == nil {
		p = plain
	}
	p = path.Clean("/" + p)
	host, rest, _ := strings.Cut(p[1:], "/")
	if _, wp := webPath(&url.URL{Scheme: "https", Host: host, Path: "/" + rest}); wp != "" && wp != p+"/" {
		p = wp
	}
	return (&url.URL{Path: rooted(p), Fragment: frag}).String()
}

// serveJob shows what a visit set going: the reading page.
func (w *web) serveJob(rw http.ResponseWriter, r *http.Request, j *webJob, key string) {
	esc := template.HTMLEscapeString
	w.mu.Lock()
	steps, line, failed, started := slices.Clone(j.steps), j.line, j.err, j.started
	w.mu.Unlock()
	var body strings.Builder
	status := http.StatusAccepted
	if read := strings.TrimPrefix(j.urlPath, "/"); read != key {
		u := (&url.URL{Path: rooted(j.urlPath)}).String()
		fmt.Fprintf(&body, "<p class=\"own\">This page waits for the read that <a href=\"%s\">%s</a> set going, which reads its repo.</p>\n", esc(u), esc(read))
	}
	if failed != "" {
		status = http.StatusBadGateway
		body.WriteString("<pre class=\"error\">" + esc(failed) + "</pre>\n")
	} else {
		body.WriteString("<p class=\"own reading\">reading</p>\n")
	}
	body.WriteString("<pre class=\"own steps\">")
	for _, s := range steps {
		body.WriteString(esc(s) + "\n")
	}
	if line != "" {
		body.WriteString(esc(line) + "\n")
	}
	body.WriteString("</pre>\n")
	fmt.Fprintf(&body, "<p class=\"own\">Started %s, %d s ago.", clock(started), int(time.Since(started).Seconds()))
	if failed != "" {
		body.WriteString(" Reload after 30 s to try again.")
	} else {
		body.WriteString(" The page turns into what was asked for when it is read.")
	}
	body.WriteString("</p>\n")
	w.render(rw, r, status, "reading "+key, webCrumbs(key), "reading", body.String())
}

// serveConfirm asks before a download that another site or a crawler set
// going, and says why. Its button posts to the page's path, which starts
// the read.
func (w *web) serveConfirm(rw http.ResponseWriter, r *http.Request, key, why string) {
	esc := template.HTMLEscapeString
	u := (&url.URL{Path: rooted("/" + key)}).String()
	body := fmt.Sprintf("<form method=\"post\" action=\"%s\"><p class=\"own\">%s, so nothing is fetched yet. <button class=\"read\">Read %s</button> fetches it from %s into the cache.</p></form>\n",
		esc(u), esc(why), esc(key), esc(webScheme+"://"+key))
	// The page runs the script, which carries the link's fragment, eg
	// #L10-L12, onto the form's action, but holds no stream: a reload must
	// not fetch what the user has not asked for.
	render(rw, r, http.StatusOK, page{Title: key, Crumbs: webCrumbs(key), Kind: "confirm", Body: template.HTML(body), NoStop: true, Live: "-", Fixed: true, Nav: true, NavPath: navPath(r), Keep: w.public})
}

// serveListing lists a host's or account's repos under a note on their
// source. The note leads, since column view gives the head the page's
// width and what follows the entries a column one name wide.
func (w *web) serveListing(rw http.ResponseWriter, r *http.Request, l *listing) {
	esc := template.HTMLEscapeString
	p, _ := unrooted(path.Clean(r.URL.Path))
	key := strings.Trim(p, "/")
	var body, note strings.Builder
	status := http.StatusOK
	if len(l.repos) == 0 && l.find != "" {
		fmt.Fprintf(&body, "<p class=\"own\">No repo of %s has %s in its name.</p>\n", esc(strings.TrimPrefix(key, "github.com/")), esc(l.find))
	} else if len(l.repos) == 0 {
		status = http.StatusNotFound
		fmt.Fprintf(&body, "<pre class=\"error\">No repo answers at %s, and nothing lists one there.</pre>\n", esc(webScheme+"://"+key))
	} else {
		body.WriteString("<ul class=\"listing\">\n")
		for _, e := range l.repos {
			name := strings.TrimPrefix(e.key, key+"/")
			// Column view sets names only, so the link carries the
			// description too.
			title := ""
			if e.desc != "" {
				title = " title=\"" + esc(e.desc) + "\""
			}
			fmt.Fprintf(&body, "<li><a href=\"%s\"%s>%s/</a>", esc((&url.URL{Path: rooted("/" + e.key + "/")}).String()), title, esc(name))
			if e.desc != "" {
				fmt.Fprintf(&body, " <span class=\"own desc\">%s</span>", esc(e.desc))
			}
			body.WriteString("</li>\n")
		}
		body.WriteString("</ul>\n")
	}
	failed := "Failed first: "
	if l.source == "" {
		// Nothing may have answered, since the cache lists nothing: the
		// page says when it asked, and names no source.
		failed = "Failed: "
		fmt.Fprintf(&note, "<p class=\"own source\">Asked at %s.</p>\n", clock(l.at))
	} else {
		src := l.source
		if l.asked != "" {
			src += ", " + l.asked
		}
		count := fmt.Sprintf("%d repos", len(l.repos))
		switch {
		case l.find != "" && l.total > len(l.repos):
			count = fmt.Sprintf("%d of %d repos with %s in the name", len(l.repos), l.total, l.find)
		case l.find != "":
			count = fmt.Sprintf("%d repos with %s in the name", len(l.repos), l.find)
		case l.total > len(l.repos):
			count = fmt.Sprintf("%d %s of %d repos", len(l.repos), l.order, l.total)
		case l.short != "":
			count = fmt.Sprintf("%d %s repos, of a count that failed: %s", len(l.repos), l.order, l.short)
		}
		fmt.Fprintf(&note, "<p class=\"own source\">%s, listed by %s at %s.", esc(count), esc(src), clock(l.at))
		note.WriteString("</p>\n")
	}
	if len(l.failed) > 0 {
		note.WriteString("<p class=\"own source\">" + failed + esc(strings.Join(l.failed, "; ")) + ".</p>\n")
	}
	if len(l.repos) == 0 && l.find == "" {
		w.render(rw, r, status, key, webCrumbs(key), "index", body.String()+note.String())
		return
	}
	w.hold(rw)
	// A listing lays out in columns as a tree's directory does.
	render(rw, r, status, page{Title: key, Crumbs: webCrumbs(key), Kind: "dir", Columns: true, Search: rooted("/" + key + "/"), Body: template.HTML(note.String() + body.String()), NoStop: true, Nav: true, NavPath: navPath(r), Keep: w.public, Fixed: w.public})
}
