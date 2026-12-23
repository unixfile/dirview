package dirview

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// listing is the repos a host or account holds, and what told.
type listing struct {
	at     time.Time
	source string   // what answered, eg "the GitHub API"
	asked  string   // the URL asked
	failed []string // the sources that failed before it, and why
	repos  []listed
	order  string // the order the source listed in, eg "most recently pushed", or ""
	total  int    // the repos the account holds, when more than repos, or 0
	find   string // the words a search of the account asked for, or ""
	short  string // why the count failed for a listing cut at the source's pages, or ""
}

type listed struct{ key, desc string }

func (l *listing) fresh() time.Duration {
	if len(l.repos) == 0 {
		return missFresh
	}
	return listFresh
}

// list lists the path key, by the first source that answers: the forge's
// API, then a web frontend's index. No listing comes from the cache,
// which would show what was read here.
func (w *web) list(j *webJob, key string, probed bool) {
	segs := strings.Split(key, "/")
	l := &listing{at: time.Now()}
	for _, src := range listSources(segs) {
		w.step(j, "GET "+src.url+", "+src.name)
		repos, err := w.ask(src)
		if err == nil && len(repos) > 0 {
			l.source, l.asked, l.repos, l.order = src.name, src.url, repos, src.order
			if src.count != "" && len(repos) >= src.max()*100 {
				w.step(j, "GET "+src.count+", the account's count")
				if n, err := w.count(src.count); err != nil {
					l.short = err.Error()
					w.step(j, "the account's count: "+l.short)
				} else if n > len(repos) {
					l.total = n
				}
			}
			break
		}
		if err == nil {
			err = errors.New("no repos")
		}
		l.failed = append(l.failed, src.name+": "+err.Error())
		w.step(j, src.name+": "+err.Error())
	}
	if len(l.repos) == 0 && probed && len(l.failed) == 0 {
		l.failed = append(l.failed, "no source lists "+key)
	}
	logInfo("listed %d repos at %s by %s", len(l.repos), key, l.source)
	w.mu.Lock()
	w.lists[key] = l
	w.mu.Unlock()
	w.end(j, nil)
}

// listSource is one place that may list a path's repos.
type listSource struct {
	name, url string
	parse     func(body []byte, next *string) ([]listed, error)
	pages     int    // the pages to read at most, or 0 for 10
	order     string // the order the pages list in, eg "most recently pushed"
	count     string // a URL whose public_repos counts the account's repos, or ""
}

func (s listSource) max() int {
	if s.pages > 0 {
		return s.pages
	}
	return 10
}

// githubAPI is GitHub's API; a test points it at its own server.
var githubAPI = "https://api.github.com"

var (
	cgitRepo   = regexp.MustCompile(`<td class='(?:top|sub)level-repo'><a (?:title='[^']*' )?href='([^']+)'`)
	stagitRepo = regexp.MustCompile(`<td><a href="([^"/]+)/log\.html">`)
)

// listSources are the sources for the path segs, in the order to ask them.
func listSources(segs []string) []listSource {
	host, rest := segs[0], strings.Join(segs[1:], "/")
	var out []listSource
	jsonList := func(field string) func([]byte, *string) ([]listed, error) {
		return func(b []byte, _ *string) ([]listed, error) {
			var v []map[string]any
			if err := json.Unmarshal(b, &v); err != nil {
				return nil, errors.New("not a list of repos")
			}
			var out []listed
			for _, m := range v {
				name, _ := m[field].(string)
				desc, _ := m["description"].(string)
				if name != "" {
					out = append(out, listed{key: host + "/" + name, desc: desc})
				}
			}
			return out, nil
		}
	}
	switch {
	case host == "github.com" && len(segs) == 2:
		// An account may hold thousands, eg microsoft 8543 in December
		// 2026, more than an hour's 60 unauthenticated requests could
		// list: three pages show the repos in use, and the count says
		// how many there are.
		out = append(out, listSource{name: "the GitHub API", url: githubAPI + "/users/" + rest + "/repos?per_page=100&sort=pushed", parse: jsonList("full_name"),
			pages: 3, order: "most recently pushed", count: githubAPI + "/users/" + rest})
	case host == "gitlab.com" && len(segs) >= 2:
		if len(segs) == 2 {
			out = append(out, listSource{name: "the GitLab API", url: "https://gitlab.com/api/v4/users/" + rest + "/projects?per_page=100", parse: jsonList("path_with_namespace")})
		}
		out = append(out, listSource{name: "the GitLab API", url: "https://gitlab.com/api/v4/groups/" + url.PathEscape(rest) + "/projects?per_page=100&include_subgroups=true", parse: jsonList("path_with_namespace")})
	case host == "bitbucket.org" && len(segs) == 2:
		out = append(out, listSource{name: "the Bitbucket API", url: "https://api.bitbucket.org/2.0/repositories/" + rest + "?pagelen=100",
			parse: func(b []byte, next *string) ([]listed, error) {
				var v struct {
					Values []struct{ Full_name, Description string }
					Next   string
				}
				if err := json.Unmarshal(b, &v); err != nil {
					return nil, errors.New("not a list of repos")
				}
				*next = v.Next
				var out []listed
				for _, r := range v.Values {
					out = append(out, listed{key: host + "/" + r.Full_name, desc: r.Description})
				}
				return out, nil
			}})
	case len(segs) == 2 && !slices.Contains([]string{"github.com", "gitlab.com", "bitbucket.org"}, host):
		out = append(out, listSource{name: "the Forgejo API", url: webScheme + "://" + host + "/api/v1/users/" + rest + "/repos?limit=50", parse: jsonList("full_name")})
	}
	if _, forge := depths[host]; forge || host == "gitlab.com" {
		return out
	}
	base := webScheme + "://" + strings.Join(segs, "/") + "/"
	out = append(out, listSource{name: "gitweb's project index", url: base + "?a=project_index", parse: func(b []byte, _ *string) ([]listed, error) {
		var out []listed
		sc := bufio.NewScanner(strings.NewReader(string(b)))
		for sc.Scan() {
			f := strings.Fields(sc.Text())
			if len(f) == 0 || strings.ContainsAny(f[0], "<>\"") {
				return nil, errors.New("not a project index")
			}
			name, err := url.QueryUnescape(f[0])
			if err != nil {
				return nil, errors.New("not a project index")
			}
			out = append(out, listed{key: strings.Join(segs, "/") + "/" + strings.TrimSuffix(name, ".git")})
		}
		return out, nil
	}})
	out = append(out, listSource{name: "the frontend's front page", url: base, parse: func(b []byte, _ *string) ([]listed, error) {
		var out []listed
		for _, m := range cgitRepo.FindAllSubmatch(b, -1) {
			p := strings.Trim(string(m[1]), "/")
			out = append(out, listed{key: host + "/" + strings.TrimSuffix(p, ".git")})
		}
		for _, m := range stagitRepo.FindAllSubmatch(b, -1) {
			out = append(out, listed{key: strings.Join(segs, "/") + "/" + string(m[1])})
		}
		return out, nil
	}})
	return out
}

var webClient = &http.Client{Timeout: 20 * time.Second}

// get reads the URL u, up to 8 MiB.
func (w *web) get(u string) ([]byte, error) {
	req, err := http.NewRequestWithContext(w.ctx, "GET", u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", progName)
	client := webClient
	if w.public {
		client = publicClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	resp.Body.Close()
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New(resp.Status)
	}
	return b, nil
}

// count reads the account's repo count from u, an API's account object.
func (w *web) count(u string) (int, error) {
	b, err := w.get(u)
	if err != nil {
		return 0, err
	}
	var v struct {
		Public_repos *int
	}
	if json.Unmarshal(b, &v) != nil || v.Public_repos == nil {
		return 0, errors.New("no public_repos")
	}
	return *v.Public_repos, nil
}

// ask reads src, following the forge's pages up to src's most.
func (w *web) ask(src listSource) ([]listed, error) {
	var out []listed
	u := src.url
	for page := 1; page <= src.max() && u != ""; page++ {
		b, err := w.get(u)
		if err != nil {
			return nil, err
		}
		next := ""
		got, err := src.parse(b, &next)
		if err != nil {
			return nil, err
		}
		out = append(out, got...)
		switch {
		case next != "":
			u = next
		case strings.Contains(src.url, "api") && len(got) >= 50 && !strings.Contains(src.url, "bitbucket"):
			u = src.url + "&page=" + strconv.Itoa(page+1)
		default:
			u = ""
		}
	}
	return out, nil
}

// serveListSearch answers ?search=q on an account's listing: the listed
// repos whose names hold q. Where the listing holds part of a GitHub
// account, the answer also links ?find, which asks GitHub. Nothing typed
// leaves the machine before the reader opens that link. A public server
// offers no such search, since its visitors would share one quota.
func (w *web) serveListSearch(rw http.ResponseWriter, l *listing, key, q string) {
	if l == nil {
		http.Error(rw, "nothing is listed at "+key, http.StatusNotFound)
		return
	}
	res := found{Names: []hit{}, Lines: []hit{}, Note: strconv.Itoa(len(l.repos)) + " repos"}
	lq := strings.ToLower(strings.TrimSpace(q))
	for _, e := range l.repos {
		if name := strings.TrimPrefix(e.key, key+"/"); lq != "" && strings.Contains(strings.ToLower(name), lq) {
			res.Names = append(res.Names, hit{Href: (&url.URL{Path: rooted("/" + e.key + "/")}).String(), Path: name + "/"})
		}
	}
	if words := findWords(q); words != "" && w.findable(key) && (l.total > len(l.repos) || l.short != "") {
		u := url.URL{Path: rooted("/" + key), RawQuery: url.Values{"find": {words}}.Encode()}
		res.Wider = &hit{Href: u.String(), Path: "search all of " + strings.TrimPrefix(key, "github.com/") + " on GitHub"}
	}
	rw.Header().Set("Content-Type", "application/json")
	rw.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(rw).Encode(res)
}

// findable reports whether ?find may search the account at key.
func (w *web) findable(key string) bool {
	return !w.public && strings.HasPrefix(key, "github.com/") && strings.Count(key, "/") == 1
}

// findWords reduces a query to the words a repo's name can hold, in lower
// case, so none of it reads as GitHub's search syntax, eg user:x, -x or OR.
func findWords(q string) string {
	words := strings.FieldsFunc(strings.ToLower(q), func(c rune) bool {
		return !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || strings.ContainsRune("._-", c))
	})
	var out []string
	for _, word := range words {
		if word = strings.TrimLeft(word, "-"); word != "" {
			out = append(out, word)
		}
	}
	return strings.Join(out, " ")
}

// serveFind answers ?find=q on a GitHub account: its repos with q in the
// name, by GitHub's search, forks included. GitHub allows 10 such searches a minute
// without a token, so an answer is kept as long as a listing is, and
// another site's link asks nothing.
func (w *web) serveFind(rw http.ResponseWriter, r *http.Request, key, q string) {
	words := findWords(q)
	if words == "" || !w.findable(key) {
		http.Redirect(rw, r, (&url.URL{Path: rooted("/" + key)}).String(), http.StatusSeeOther)
		return
	}
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" && !w.fromHome(r) {
		w.fail(rw, r, http.StatusForbidden, "Another site cannot start a search here")
		return
	}
	id := key + " " + words
	w.mu.Lock()
	for k, l := range w.finds {
		if time.Since(l.at) > listFresh {
			delete(w.finds, k)
		}
	}
	l := w.finds[id]
	w.mu.Unlock()
	if l == nil {
		l = &listing{at: time.Now(), source: "GitHub's search", find: words}
		query := url.Values{"q": {"user:" + strings.TrimPrefix(key, "github.com/") + " " + words + " in:name fork:true"}, "per_page": {"100"}}
		l.asked = githubAPI + "/search/repositories?" + query.Encode()
		var err error
		l.repos, err = w.ask(listSource{name: l.source, url: l.asked, pages: 1, parse: func(b []byte, _ *string) ([]listed, error) {
			var v struct {
				Total_count int
				Items       []struct{ Full_name, Description string }
			}
			if err := json.Unmarshal(b, &v); err != nil {
				return nil, errors.New("not a list of repos")
			}
			l.total = v.Total_count
			var out []listed
			for _, m := range v.Items {
				out = append(out, listed{key: "github.com/" + m.Full_name, desc: m.Description})
			}
			return out, nil
		}})
		if err != nil {
			logErr("search of %s by GitHub failed: %v", key, err)
			w.fail(rw, r, http.StatusBadGateway, "GitHub's search failed: "+err.Error()+". It allows 10 searches a minute")
			return
		}
		logInfo("found %d repos at %s by %s", len(l.repos), key, l.source)
		w.mu.Lock()
		w.finds[id] = l
		w.mu.Unlock()
	}
	w.serveListing(rw, r, l)
}
