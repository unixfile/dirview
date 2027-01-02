# Pages

URLs start with the served directory's path relative to home, eg `http://127.31.1.1:8080/scratch/github.com/unixfile/webstack/index.md`, so a URL names its tree. A directory outside home uses its absolute path.

Below the prefix, URLs mirror the file tree, so relative links in the docs work unchanged. A tree inside another served tree answers for its own paths.

A `.md` file renders as a page, a directory as a listing of its names, a text file as a highlighted code page with linkable lines, and anything else raw. Add `?raw` to any URL for the file itself.

A listing in a repo opens with the line a doc or code page opens with, current or changed, whose menu holds the versions and the history; see `doc/history.md`. Under it a row names the listing's views as commands, drawn as a code page's views but in the listing's type and at the row's left end, over the names it switches: `ls` for names and `ls -l` for details. The view on screen is not a link and stands in reverse video. A directory's history page keeps the row, with `<(git log)` as the view on screen, written as a process substitution since it is a page made from a command's output. `ls -l` opens `?details`. Each row there leads with the size and how long ago the file changed, eg `3d` or `5w`; hover shows the exact time. Directories show no size. A version shows no age, since git keeps no modification times, and neither does a repo on the web address, whose files all carry the time they were checked out. The view stays on through the directories it links, and `ls` returns to names.

A row over the details names the orders that sort them: `-S` over the sizes, `-t` over the ages and `-` over the names. A click sorts as `ls` does, largest or newest first. A second click on the same flag adds `r` before it, as in `-rt`, and reverses the order, and a third returns to name order. `-` returns to name order in one click; `ls` has no flag for that order, so the header is a dash with no flag after it. A click on it in name order reverses the names and it reads `-r`. The order in force stands in reverse video, and the view's command reads as typed, eg `ls -lrt`. Under `-S` directories come after the files, since they show no size. A version or a repo on the web address has no ages and so no `-t`. The sort stays on through the directories the view links. Up and Down pass over the sort row; the pointer or Tab reaches it.

## Missing pages

An absolute link such as `/x.md` points outside the prefix and gives 404. Its page names the trees nearest it, or every tree when none is near.

A path the tree lacks gives 404 and names the whole URL; the digits turn like a coin before they stop, with "Not Found" on the line below them. Below that, the page says where git saw the path go: the commit that deleted or moved it, with a link to its last version. It also names the files with names close to it in the nearest directory that exists.

## Links

Bare URLs in a doc become links.

A relative link in a doc whose target is missing gets a dotted red underline and names the missing path on hover. A link that climbs out of the tree is not checked, since another tree may answer there.

## Docs

Docs follow CommonMark with GitHub's extensions, rendered by goldmark: tables, strikethrough, task lists, bare URLs as links, footnotes and definition lists.

Lines join into a paragraph, and a blank line starts the next. A line that starts with a dash begins a list even right after text. Straight quotes and dashes turn typographic.

Text is hyphenated by the rules of its language, which the browser picks from a block's `lang`. drvu tells each block's language from its commonest words, eg `och`, `att` and `inte` for Swedish, and marks every block that is not English. It knows English, Swedish, Danish, Norwegian, German, Dutch, French, Spanish, Italian and Portuguese.

A block is a paragraph, heading, list, quote or table at the doc's top level. One too short to tell, such as a heading, takes the language of the doc as a whole. A doc in a language drvu does not know counts as English. Code and raw HTML are neither read nor marked.

A quote whose first line is only `[!NOTE]`, `[!TIP]`, `[!IMPORTANT]`, `[!WARNING]` or `[!CAUTION]` becomes an alert. The marker gives way to a small mono label that names its kind, and the alert keeps full strength where a plain quote fades. A marker with text after it on the same line stays a plain quote.

Wiki links work as relative links do. `[[name]]` opens `name.md` in the doc's directory and `[[sub/name]]` opens `sub/name.md`. A name with an extension, eg `[[main.go]]`, keeps it. `[[name|label]]` shows the label and `[[name#heading]]` opens at the heading.

A fenced block marked `dot` or `graphviz` becomes a diagram, drawn by Graphviz's `dot` when it is installed and kept by the hash of its source. Without `dot`, or when `dot` rejects the graph, the block shows as code under a line that says why. `dot` may not read image files the graph names.

Every gap between blocks is the same, whether the block is a paragraph, list, table or code. Headings sit close to their text.

## Column view

`columns` above the search box of a doc, a listing or a code page turns column view on and off, and the command list offers it as `columns`. The text then flows down columns one window high, from each column into the next, and the page scrolls sideways, as a newspaper reads. The header heads the first column, at its width and type, and scrolls away with it; every later column starts at the top of the window. The search row shows only when needed, as on the page: at the left end, while you search, and for a moment after a scroll to the left. Away from the left end it sits at the top of the window, over the leftmost column. The browser keeps the choice per server address, as it keeps the colour mode, so each page that takes it opens in the view last chosen. Histories, commits, a code page's scopes view and its converted views, eg gron or as yaml, keep one column. A code page's tree view takes columns of a doc's width; opening a fold leaves its summary in place, and the rows after it flow on into the next columns. So does a code page of 10,000 lines or more, whose fifth digit of a line number would be cut off at the strip's edge. These pages have no button. Where the window has room for one column alone, a doc or a code page reads and scrolls down as without the view, and takes the columns once two fit. Going back to a page in columns, or reloading it, returns to the column you left.

A code page's column is as wide as its longest line and a line's number, and never narrower than 99 columns of code, so no line wraps. Its header, search row, timeline line and view links keep a doc's column width, whatever the code's column. A file with longer lines keeps the type a file of 99 columns takes, never smaller, so its columns are wider and fewer fit. In a window too narrow for two of them, eg a file with lines of 140 columns in a window 2160 px wide, the page keeps one column as without the view, and takes columns again when the window widens. A short file that would fill only one column reads as without the view.

Each column is 58ch wide, the doc's measure. The type scales with half the window's width, so two columns fit where the page fits one. It stops growing at 38px, and a wider window then shows more columns. A window under 1028 px, too narrow for two, keeps the page's type and shows one. So does a doc or code page that would fill only one column at the smaller type, eg a short code file, since smaller type would gain it no column. A wider window never sets such a page smaller; it takes the smaller type once that fills two columns or more. The view only ever shows whole columns. They spread evenly across the window: the width left over splits into equal spaces between the columns and at either side, so the sides frame the text as a page's margins do. A space between columns grows to 8em at most, and the sides take the rest.

A turn of the wheel moves the view a column in the turn's direction, wherever the pointer is, and a longer turn moves it further. Left and Right move a column while the search box is empty, and Up and Down always do. Space, Shift+Space, PageDown and PageUp move a window of columns, and Home and End, outside the search box, go to either end. A link to a heading puts the heading's column first, and so does Enter on a search match. Turning the view on or off keeps your place, and so do a resize and a live update.

The text holds together where a column ends, at the cost of white space at a column's foot. A paragraph up to a third of a column high never breaks; it moves whole to the next column. A heading, or a paragraph all in bold that stands as one, eg **Pending / next.** over a list, stays with the text it heads: it never ends a column, and when that text breaks, at least three of its lines stand with the heading. A longer paragraph breaks with at least two lines on either side. Firefox does none of this itself, so the page's script does it there, and holds the text again once a resized window rests. A table too wide for its column takes a smaller type, down to 11px, and past that breaks its words. A long code line wraps at the column's edge instead of scrolling, since a block that scrolls cannot break across columns. An image or graph is at most a column high. A search's results follow the doc's matches in the columns. The bug button stands at the bottom right, under the last column shown. A print and the PDF keep the page's one column.

A code page whose lines all fit 99 columns takes the view as a doc does. Each column holds 104 cells, a line's number and 99 cells of code, at the type a doc's columns take, so two columns fit 1920 px. Below about 1316 px the code stays at its 11 px floor and the column widens to hold the 104 cells, so a window of 1280 px shows one column. The header and the view links head the first column. A line's address, eg `#L400`, or a range, eg `#L400-L420`, puts the line's column first.

A listing's columns are as wide as its widest entry, as `ls` sets them, up to the page's measure. Its type is 20px whatever the window's width, so a wider window shows more columns, not larger names. Only a window under about 950 px sets it smaller, at the page's own type. The head, the header, the search row, the line and the views row, heads the first column, as a doc's does, at the width and type it has without the view, so it looks the same in both. It spans the tops of the columns under it, which start below it; every column past it starts at the top of the window. The columns start at the window's left margin, 2em apart, as `ls` packs them, and the space left over lies at the right. They span the window, and only as many as the entries fill, but never narrower than the head: a short listing stands as one column at the head's left edge. Up and Down walk the entries down a column and into the next. With an entry highlighted and the search box empty, Left and Right move the highlight to the entry beside it in the column before or after; with none highlighted they move the view a column. `ls -l` takes the view too. So does a host's or account's listing on the web address, whose head is the box alone. A search in a listing shows its results in the entries' place, in columns at most a doc's column wide.

## Block numbers

`numbers` in the `more` menu above the search box, or as a command in the command list, shows a small faint number in the left margin beside each block of a doc, as a code page numbers its lines. The browser remembers the choice, and a second choice hides them again. They stand outside the text, so nothing moves.

Each paragraph, list item, code block, table, graph and piece of raw HTML counts, in reading order. A quote or an item shares its number with the text it starts with, and each later block in it has its own. Headings have none, since they have names, nor do horizontal rules or raw HTML that shows nothing by itself, eg `<details>`.

An address takes a number, eg `README.md#P12`, and marks that block, whether the numbers show or not. A click on a number puts it there, and a second click takes it away. Where the file is committed and clean, the address becomes the commit's version, since a number shifts when a block is added above it.

`drvu --block=12 README.md` prints the Markdown of block 12 by the same count, as whole lines of the file.

Copied text leaves the numbers out, and so do print and PDF. A window 768 px wide or less has no margin for them and shows none, nor does a touch screen, and there the menu leaves `numbers` out.

## PDF

pdf above a doc's search box, beside raw, opens a menu of the pages a PDF comes on. a4 saves the doc for print, eg `README.pdf`. screen saves it on a page 133 mm wide for reading on a screen, eg `README-screen.pdf`. `?pdf=a4` and `?pdf=screen` ask for them directly, and `?pdf` alone gives A4. The command list offers them as `pdf a4` and `pdf screen`. typst typesets it from drvu's own reading of the doc, so wiki links, alerts, broken-link marks and each block's language carry over.

The look follows the md2pdf scripts: STIX Two Text at 12 pt in justified paragraphs. A4 has 47 mm side margins and 15 mm at top and bottom, as md2pdf-a4 sets them. The screen page has 8 mm margins all round, as md2pdf-screen sets them. Everything else follows the page, in the same column. Headings stand at 1.3 and 1.1 times the body, and the third level is italic and not bold. Code is Iosevka, 0.85em in a sentence. A code block and a table take the page's ratio to the body: 99 columns of code fill the text column, so they are about 6.6 pt on both pages, and nothing leaves the column. A table stands at the column's left edge with a thin light line under each row and no grid, its header row bold, its cells aligned left unless the Markdown says otherwise, not justified and centred in their row's height. List items are not justified, since a path in a narrow item cannot be hyphenated and would stretch its spaces. Links look like the words around them, and a link to a missing file keeps its dotted underline. A relative link leads to the page on the server that made the PDF.

Footnotes stand at the foot of the page that cites them. A Graphviz graph draws as on the page. Code carries no syntax colour. Raw HTML stays out, since typst cannot draw it, but the text between its tags stays.

Images come from the tree alone. drvu copies each into a directory of its own, and typst runs there and reads nothing else. An image on another host, outside the tree or in a format typst cannot read shows its description instead. If typst rejects an image, the PDF comes without images.

The PDF carries its source. It embeds one file, the doc itself, byte for byte under its own name as `text/markdown`, so `pdfdetach -saveall doc.pdf` gives the Markdown back. An empty doc embeds nothing, since typst 0.14.2 crashes on an empty file; its `SourceSHA256` still names the empty source. Its document info adds these keys, which `pdfinfo -custom doc.pdf` lists:

- `GitURL`: the forge's address for a repo on the web address, else origin's URL without user or password; absent without origin
- `GitCommit`: the commit HEAD names
- `GitPath`: the doc's path in the repo
- `GitDirty`: `true` when the doc differs from that commit
- `SourceSHA256`: the SHA-256 of the embedded file
- `Generated`: when drvu typeset the PDF, in RFC 3339
- `GeneratorVersion`: the program and the commit it was built from

The git keys name where the source came from and nothing more; outside a repo, or in one without a commit, they are absent. The embedded file is the truth, and its SHA-256 checks it. drvu appends the keys after typst runs, as an incremental update, so the bytes typst wrote stay as they are. If that step fails, drvu logs why and the PDF goes out without the keys.

Each page carries a header in 4.5 pt gray Courier, flush right with the text. On A4 its baseline is 10 mm below the top edge, since printers cannot print the outer 4 to 6 mm. On the screen page it is 5 mm down, in the top margin, clear of the text. It names the source, eg `github.com/u/r/doc/page.md@a1b2c3d`: the repo's host and path, as origin names them, the doc's path and the commit's short hash, with `-dirty` where the doc differs from that commit, or the file's name outside a repo. The same line shows on screen and prints. An annotation carries it, outside the page's text, so the layout stays as typst set it and `pdftotext` and copy and paste skip it. Characters outside Latin-1 print as question marks.

typst finds STIX Two Text and Iosevka among the fonts installed on the machine. Reading every font on the machine takes typst about 300 ms, so drvu points it at those two alone. The first PDF a server saves asks `fc-list` for the families' files and links each into a directory under `$TMPDIR`, or `/tmp` without it. The server keeps the directory until it stops, and typst runs with `--ignore-system-fonts --font-path` on it. A save of README.md takes about 50 ms.

Iosevka often comes as one collection, eg an `Iosevka.ttc` of 482 MB with 324 faces, which typst would read whole for each PDF, at about 460 ms a save. A PDF uses four of them: regular, bold, italic and bold italic. drvu cuts these out into `~/.cache/drvu/fonts/`, or `$XDG_CACHE_HOME/drvu/fonts/`, and links the copies in the collection's place. That adds about 200 ms to the first save and takes 48 MB. Every later server uses the same copies. The directory is named by the collection's size and modification time, so a new Iosevka gets new copies. The old ones stay until you delete them, which is safe at any time: the next save makes what it needs. Where the cache cannot be written, typst reads the collection and the log says why.

A doc with a character neither family draws, eg a CJK character or an emoji, makes typst read every font, so it can take that character from another font as before. Where `fc-list` finds no file of one family, or is not installed, typst reads every font for every PDF. Where a family is missing from the machine, typst falls back to a font of its own and drvu logs the warning. The log also says which way the server went. A server looks for the fonts once, and again when one of their files is gone, so it sees a font installed later only after a restart.

The menu shows only where typst is on the server's PATH; otherwise `?pdf` says where to get it. A server started from a shell has that shell's PATH. One that the systemd unit starts has the user manager's, which `systemctl --user show-environment` shows. No Debian suite packages typst, so the package does not depend on it. A share offers no PDF, since each visitor would start typst.

## Linked from

Below a doc, linked from names each doc in the tree that links to it, by any relative spelling.

The list arrives after the page, since the server walks the tree for it: a few milliseconds in a repo, about 250 ms across all of `~/scratch`, 77,000 files. The server keeps each doc's links and reads a doc again only when its size or time changes. It reads a new tree's links in the background when the tree joins.

## Recent pages

The browser remembers the pages you open; the server keeps no such list. A search ranks the best five that match its words above other hits at their level. They come from the tree you are in, so one repo's reading never shows in another's. A version counts as its tree.

Each visit counts and recent visits weigh more, as in zoxide. A reload is no visit.

Each address is an origin of its own, so each visitor to a share sees only the pages that visitor opened. Online repos keep a list apart from the trees.

## Live reload

Open pages reload when what they show changes.

A doc takes its new version in place, without a reload. Each block that changed fills with the highlight colour and fades over three seconds, so the eye finds the change after a save.

A code page reloads when its file is written, a listing when a name in it changes, any page in a repo when its HEAD moves, and the index when a tree joins or leaves. A page whose file or tree is gone waits two seconds for it to return, then reloads to say so.

A page outlives its server. After three seconds without it, a line over the page says the server is gone and since when, and the page keeps trying each second. When a new server answers, eg after `make run` or `--restart`, the page takes its version from it and a line says new server, fading over three seconds. A restart takes about 60 ms, so its new server answers before the gone line shows.

Each page holds a server-sent events stream while its tab is visible. A hidden tab lets go, since a browser opens at most six connections to one host, and checks again when shown.

The server watches the directory of each open page and its repo's git directory through inotify, since editors save by renaming a new file over the old one. It polls every second where inotify fails, and while an open page is on a network mount, where inotify misses changes made on another host.

## Look

The stylesheet is drvu's own. It began as md2html-default's, whose light palette it keeps, and the page colours sit as variables on `:root`.

A page turns dark when the OS asks for it, with a grey palette. The dark palette is a first draft.

The page's tools stand on a line of their own right above the search box, at its right end: first the page in another form, raw, pdf and rss, then the page elsewhere, checkout, origin and its forge, then `more`, and last its look: columns, a code page's `colour` menu, the colour mode and leet. They belong to the search row, so they follow the page down with it and fade with it. A page with no search box keeps them in its header. Delete lock or Kill server ends the header. The colour mode names the mode in force, eg `▸ system`, and opens like the menu of versions. The menu sets the mode by hand: `light`, `system`, `dark` and `green`. Green is green text on near black, and only the menu or `:green` turns it on. Diffs and the kill button keep their red and green in it, since those colours carry meaning. Each mode shows in its own colours: light as a light page, dark as a dark one, green as a green one, system as the OS has it now. The one in force has a border. A choice, a click outside the menu or Escape closes it. `system` follows the OS again. The browser keeps the choice per server address, so a server on another address starts with the system's mode, and nothing goes to the server. The `origin` and `checkout` links carry the mode to the other address, which keeps it. The light, dark and system modes write each colour as `light-dark(light, dark)`, which browsers know since 2024; an older one shows pages without drvu's colours. Green sets plain colours.

The browser loads the stylesheet once. Its URL names a hash of its content, eg `/_drvu/style.7b94a08e7731.css`, so it is kept for a year, and a changed stylesheet comes under a new URL.

The header names a tree by its base name and shows the full path on hover. Every tree page's breadcrumbs start at `index`, which links `/`.

The header, listings and drvu's own messages are mono; documents keep the serif. Mono text shows no ligatures, so `<=` stays two characters in any font.

Every page keeps one width, 58ch of the body font, and keeps space for a scrollbar, so the header holds still from page to page. Code is smaller than the body text and never under 11px. A code block in a document fits 99 columns in that width, and so does a diff, its leading sign included. A code page fits 104: a line number of up to four digits, a space and 99 columns of code. Longer lines scroll. A table in a document takes the size of its code blocks, so a row of 99 characters fits.

The tab's icon is a stethoscope, 🩺, for Dr. Vu. The system's emoji font draws it, so it looks different from machine to machine. Each page carries it, so it takes no request.

## Fonts

Pages load no fonts from the network. STIX Two Text, the serif, and Iosevka, the mono, come from the machine when installed. Otherwise they come from subsets built into drvu, which the browser caches for a year.

Each face has a core file for Latin text and drvu's own signs, about 25 KB for the serif and 15 KB for the mono, so a plain page fetches about 40 KB of font. A second file per face holds Greek, Cyrillic and symbols, and the browser fetches it only for a page that uses them.

Text shows at once in a fallback font and switches when the file arrives.
