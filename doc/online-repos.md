# Online repos

The server on your default address also listens on the address after it, 127.31.N.2, on the same port. That server stays up with no tree, and `drvu --restart`, which the login unit runs, starts it, so the web address answers at all times. There a URL names a repo on a forge by its host and path, eg `http://127.31.1.2/github.com/junegunn/fzf/README.md`. The first visit fetches the repo into a cache. From then on drvu serves it as it serves a checkout: docs, code, listings, search and history.

Home and the web never collide, since each has an address of its own.

The index at `/` on the default address links the web address. Every page on the web address holds a box where other pages show their crumbs. It holds the page's path, eg `github.com/junegunn/fzf/README.md`: edit it, or type a repo, paste a forge's link to a file in one, or a git remote, eg `git@codeberg.org:owner/repo`, and Enter opens it. A host or an account lists its repos. A marked line in a pasted link goes along. A `%`, `#` or `?` in a file's name shows as `%25`, `%23` or `%3F`. Escape and the palette's `up` still lead one level up, and Shift+Tab in the search box enters the box. Escape in it returns to the search box. The web address's own `/` gives the box the keyboard. It names nothing in the cache, and it links back to the trees on the default address.

## Ways in

The index at `/` names the web address, but a reader seldom sees the index, so two ways in lie where a reader already is.

A link in a doc to a repo on GitHub, GitLab, Codeberg or Bitbucket, or to a file or directory in one, opens the same repo or file on the web address, and says so on hover. This holds in your own docs and on the web address alike. On a share links go where they say, since its readers cannot reach your web address.

The first click on a repo waits while drvu fetches it. A link on another site asks before it fetches; a click in your own docs does not.

A link to a forge page that is not a file, eg an issue or an account, goes to the forge. A link to a file's bare bytes counts as a link to the file, eg on raw.githubusercontent.com. A link pinned to a commit by its hash opens that version, eg `fzf@26ff936`. A branch or tag drops, since the web address serves the commit it fetched.

A forge URL typed or pasted into the search box, with or without `https://`, adds a result above the others, under "online". Enter opens it, since it comes first.

A URL to any other host, eg `https://git.suckless.org/dwm`, gets no result there; paste it after the web address instead, scheme and all, eg `http://127.31.1.2/https://git.suckless.org/dwm`. The web address drops the scheme, and turns a forge's view of a file, eg `/blob/master/README.md`, into the file.

Both appear wherever a server serves the web address: on its default address and on the web address itself. A share offers neither.

## The first visit

A repo not yet cached opens a page that says "reading". It names each step as drvu takes it: the git command, the URL and where the files go, with git's progress below and its time. When the repo is ready the page turns into it on its own. For most repos that takes one to three seconds; git's own repo takes about 20.

A visit to another path in a repo being read, eg its README in a second tab, joins that read. Its page shows the same steps and turns into the page asked for when the read ends. It starts nothing, so it counts against no limit. A link to a version of a repo not yet cached, eg `fzf@26ff936`, reads the repo and then shows the version.

drvu first finds where the repo ends in the path. It asks `git ls-remote` on every prefix at once, with and without `.git`, and takes the longest that answers; the rest of the path lies inside the repo. GitHub, Bitbucket and Codeberg keep every repo at owner/name, so there it asks nothing and clones at once.

A URL that ends in `.git` redirects to the one without, so a repo has one URL.

When another website links to a repo not yet cached, the browser marks the request as cross-site, and drvu asks before fetching anything. The page's read button keeps the link's fragment, eg the lines `#L10-L12` marks, and the page never reloads on its own, so nothing is fetched until you press it. A URL typed, bookmarked or followed from a drvu page fetches at once. So no site can make your browser fill the disk.

## The cache

The cache lives in `~/.cache/drvu/`, or `$XDG_CACHE_HOME/drvu/`, one directory per repo named by its host and path. Each holds a bare clone without file contents, in `.git`, and one worktree of the commit served, such as `.wt-b412a450538e`, which the link `.tree` names. The `fonts` directory beside them holds font copies for PDFs; see doc/pages.md.

The worktree's checkout fetches every file of that commit in one request. Older file versions arrive when a page needs them: a commit's diff fetches the blobs it shows, which takes about half a second on GitHub. A version fetches a directory's files in one request, the first time its listing or one of its files opens, so its first page takes about the same.

`--disk=SIZE` sets the cache's limit, 16G by default. When a fetch takes it over, drvu deletes the repos read longest ago until it fits. A repo larger than the limit on its own goes too, and its page says so.

A repo nobody has requested for 30 days goes too, whatever the cache's size. drvu looks for such repos when a server starts and once a day after. A repo being fetched stays, and so does one another server holds. A repo leaves its place whole before its files go, so no page shows one half deleted. The log names each repo deleted, its size and its last request.

Delete the directory any time; drvu fetches what it needs again.

## Staying current

A visit to a repo fetched over five minutes ago serves the cached commit at once and fetches in the background. A feed request is the exception: it waits for the fetch, see `doc/history.md`. When the branch moved, drvu builds the new commit's worktree beside the old one and swaps the link, so no page sees a half-updated tree. Open pages reload onto the new commit. On `drvu-public` only a page that says `fetching` does; see [Behind a CDN](#behind-a-cdn).

The timeline names the commit shown. The header gives no fetch time while fetches work, since a visit fetches any copy over five minutes old. It says `fetching` while a fetch runs, and an open page drops the word when the fetch ends. When a fetch fails, the page keeps the commit it has and the header says when the copy was fetched and when the fetch failed, eg `fetched 09:12 · fetch at 17:17 failed`.

A fetch takes the branches and tags. It leaves out GitHub's pull request refs, which would fill a large repo's cache with commits nobody asked for.

## Versions and links

A repo here has versions as a local tree has: `@` and a commit below the repo's address, eg `/github.com/junegunn/fzf@b412a45/main.go`, shows the repo as it was then, and its pages, history and share button link them. The clone holds every commit and tree, so a version's listings come at once; its files are fetched from the forge as a page first needs them.

The share button here copies the forge's own link at the commit the page shows, eg `https://github.com/junegunn/fzf/blob/<commit>/main.go#L10-L12`, since a link to this address opens only on this machine. Lines take the forge's form: `#L10-L12` on GitHub and Codeberg, `#L10-12` on GitLab and `#lines-10:12` on Bitbucket. A host drvu knows no link form for gets the page's own address.

The header links the forge by name, eg `github`: the same file, directory or commit there, at the commit the page shows, with the lines you marked. The repo's root, and a page the forge has no like of, eg a search, lead to the repo's front page, where its issues and releases are. A repo on a host other than GitHub, GitLab, Codeberg and Bitbucket has no such link.

When you have a checkout of the repo, the header links `checkout`: the same page in your checkout, on the default address, with its uncommitted changes and branches. A file the checkout lacks leads to the checkout's root. A file you have not pushed is a 404 here, and its link opens it in the checkout. drvu finds the checkout by the origin URL in its git config, in https, ssh or scp form; a URL from an include or `insteadOf` goes unseen. It looks inside the trees the default address serves, at most three levels below a tree's root, eg `github.com/owner/repo` below `~/scratch`. It looks nowhere else, so a checkout no tree holds gets no link. A scan runs beside the pages and again a minute after the last, so a new clone or a tree just served gets its link on a later page. `drvu-public` has no link.

The other way, a page of a checkout on the default address links `origin`: the same page on the web address, as origin has it, in a new tab. drvu reads origin's URL from the repo the page lies in, in the forms above; a repo without origin, or with origin on this machine, has no link. Lines you marked go along, eg `#L10-L12`. A file you have not pushed is a 404 there. A tree on another address, or a share, has no link, since only the default address's server knows the web address.

## Listings

A path that names no repo lists the repos below it, eg `/github.com/junegunn` or `/git.suckless.org`. git cannot list an account, so here alone drvu asks something else, in this order:

- the forge's API: GitHub, GitLab, Bitbucket, and Forgejo or Gitea on any other host, such as Codeberg
- a web frontend's index: gitweb's project index, or the front page of cgit or stagit

A listing that neither gives is a 404, never the cache, so no page shows what was read here. The listing names its source and the sources that failed first, so a partial listing does not pass for a whole one. It is kept for an hour, since GitHub allows 60 calls an hour without a token.

A GitHub account lists its 300 most recently pushed repos. One with more says how many it holds, eg "300 most recently pushed of 8543 repos" for microsoft; any other repo opens by its name in the box. Listing all 8543 would take 86 calls, more than the hour allows, and four calls take about 3 s. In column view the listing sets names only, as `ls` does, and each repo's description shows when the pointer rests on its name.

The search box on a listing filters the repos it lists, by name, and asks nobody. Where a GitHub account holds more than it lists, the results end with a link, eg `search all of microsoft on GitHub`. Opening it sends your words to GitHub and lists the account's repos with them in the name, 100 at most, forks included. GitHub allows 10 such searches a minute without a login, so an answer is kept for an hour. `drvu-public` offers no such link, since its visitors would share those 10.

## On the open web

`drvu-public --disk=SIZE -a ADDR` serves online repos to anyone who reaches the address, eg through Caddy in front of it. It serves no tree from the machine and no other address, and it runs in the foreground for a service manager. `--share=HOST` binds a public address directly instead. `--base=/drvu` puts every URL below `/drvu`, for a proxy that gives drvu only that part of a domain; the proxy passes the path on whole. On start it prints its root URL, base included, and on stderr a repo's URL below it, eg `http://127.0.0.1:8080/github.com/junegunn/fzf/`. `drvu-public --help` ends with examples for a proxy, a proxy with a base and no proxy.

`drvu-public` is an executable of its own, built from the code `drvu` uses for online repos. It does not contain the stop buttons, the index of servers, the browser launch, `--restart`, `-l`, `--kill`, `-p` or locks, so no flag or request can reach them. `make test` reads the binary's symbols and fails if one of them is there. `drvu --public` is gone and says where it went.

A visitor learns nothing of the machine or of what others read. Its pages hold the same box, and `/` says how to read a repo. Pages write the cache's paths from `cache/`, git's errors included. 

No page has a stop button, and the bug button hides until a reader gives the [bug word](debugging.md#the-bug-word). Nothing opens a browser, and any Host header is answered, since nothing local is there to protect.

`--disk` is required, since any visitor can make drvu clone. A clone, fetch or checkout stops once the repo outgrows it or after 10 minutes, so a forge that sends without end cannot fill the disk or hold a clone's place. A stop kills every git process the fetch started. git in the cache runs no automatic gc or maintenance, since a full repack of a large repo can hold the server at its memory limit for hours.

A visitor can name any host, so drvu fetches only from hosts whose every address is on the open internet: never loopback, a private or link-local range, or carrier-grade NAT. git connects only to the addresses checked and follows no redirect, and listings check each address they connect to. A repo's `.git` is hidden, and a link out of a repo is refused without saying where it leads, whatever marker lies there.

Crawlers start no reads. `/robots.txt` asks every crawler to read nothing. A path whose host ends in a label that is no top-level domain, eg `/sitemap.xml` or `/apple-touch-icon.png`, gets a 404 at once, before a lookup and before it counts against the visitor; the list of top-level domains is IANA's, built in. A request without `Sec-Fetch-Site`, which browsers send and crawlers, curl and scripts do not, gets the page another site's link gets, which fetches nothing until its read button is pressed. The button posts, so it works where a browser sends no `Sec-Fetch-Site`, eg over plain http to a public address; a crawler submits no form, and a post from another site is refused. A repo already in the cache opens for any client. Behind `--base`, the proxy's own `/robots.txt` is the one crawlers read.

The limits aim at a bot that makes drvu clone without end, not at a reader. A repo already in the cache opens at any time. A visit to an uncached path starts a read: a probe, a clone or a listing.

One address runs one read at a time and starts at most 20 within an hour. A second read waits on its reading page, which names the read ahead of it, and starts when that ends; reads run in the order asked. A waiting read counts from the moment it is asked. Over 20 an address gets a 429 with `Retry-After`, and the log names the address. An IPv6 address counts by its /64. Behind a proxy on loopback, eg Caddy, the visitor is the last address in `X-Forwarded-For`.
 Behind a CDN that address is the CDN's; see below.

At most four clones run at once, and a fifth waits on its reading page.

One leak remains: a repo already in the cache opens at once, and one that is not shows the reading page first.

## Behind a CDN

`drvu-public` tells a CDN in front of it, eg Cloudflare, how long to hold each answer, in the header `CDN-Cache-Control`. Browsers ignore that header and ask each time, as before.

| Answer | Held for |
|---|---|
| a version's pages and raw files, a commit's page | one day |
| other pages of a repo, raw files, feeds, the timeline, listings of a host or account, `/` | five minutes |
| the page that asks first, the reading page, errors, redirects, searches, and any page while a fetch runs | never |

The stylesheet and fonts carry a hash in their names and are held for a year by browsers and CDN alike.

A page the CDN may hold has no live reload. Its stream would say that the copy is out of date, and the reload would bring the same copy again. So a repo's page can lag its forge by about ten minutes: five for the CDN's copy and five for drvu's own.

At Cloudflare three things need setting up:

- A Cache Rule for the hostname, with cache eligibility `Eligible for cache` and edge TTL `Use cache-control header if present, bypass cache if not`. Without it Cloudflare caches no HTML
- `--visitor-header=CF-Connecting-IP`, when another proxy, eg Caddy, stands between Cloudflare and drvu. That proxy then names Cloudflare as the visitor, so all would share one read limit. Use the option only when the proxy accepts connections from Cloudflare alone: anyone who reaches it directly can write the header and escape the limit. It needs `-a`, since drvu reads the header only from a proxy on loopback. A request without the header counts by `X-Forwarded-For`
- A purge of the hostname after each deploy, since pages also depend on the build. Purge once the new server answers, or the CDN fills with the old build's pages again

The purge takes an API token with the permission `Cache Purge`, limited to the zone. With the zone's ID in `CF_ZONE` and the token in `CF_TOKEN`:

```
printf 'Authorization: Bearer %s\n' "$CF_TOKEN" |
curl -fsS -H @- --json '{"hosts":["drvu.example.com"]}' \
    "https://api.cloudflare.com/client/v4/zones/$CF_ZONE/purge_cache"
```

It leaves the zone's other hostnames alone. The token goes to curl on stdin, so it does not show in `ps`.

drvu counts a repo as read when a request reaches it. A repo whose pages all come from the CDN looks unread for that time, which matters only when the disk is full.

## What git may do

Every git call against a forge runs without your git config and without prompts or hooks, and only over HTTPS. A public repo is fetched without credentials.

When github.com asks for a login, `drvu` asks `gh auth token` for gh's login and reads the repo again with it, into `~/.cache/drvu-private/`, or `$XDG_CACHE_HOME/drvu-private/`. git gets the login through its environment, never its arguments, and sends it to github.com alone. It opens every repo the gh account can read. Without gh, or with gh logged out, the reading page says which. A share and `drvu-public` never read private repos, and `drvu-public` contains none of this code.

Loopback is open to every account on the machine, so the web address, like the default address, answers only the account that runs its server. The kernel names each connection's owner in `/proc/net/tcp`; another account, or a connection whose owner cannot be told, gets 403. [Safety](safety.md#other-users) says which addresses stay open.

Elsewhere git still may not fetch at all. git 2.44 and later honour `GIT_NO_LAZY_FETCH`; before it, `protocol.allow=never` alone holds that line.

A share never serves the web address.
