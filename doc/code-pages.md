# Code pages

Code pages are highlighted by the language the file name gives, in few colours: strings in one colour, a function's name where it is defined in another, types and numbers in one each, comments muted, keywords bold in the text colour, and the rest as text, calls included. The `colour` menu above the search box, beside the colour mode, sets how much is coloured: `none` is text alone, `few` leaves types and numbers as text, `more` is the default, and `full` colours keywords, calls, constants and builtins too. The command list offers each, eg `:colour few`, and the browser keeps the choice per server address. A fenced block in a document is parsed the same way but shows in the text colour, since a document is read as prose; only bold keywords remain.

## Code themes

`:themes` in the search box opens a page of code themes, 32 for light pages and 46 for dark ones. Each shows a few lines of Go in its colours. Pick one on each side, and every code page takes it in the mode it is for. drvu's own colours come first on each side, and picking them drops the theme. The browser keeps the choice per server address.

The themes are chroma's. A theme here sets the colours of strings, function names, types, numbers and keywords. The background, the text and the comments stay drvu's, so a theme looks plainer than in an editor. Keywords take their colour only with the `colour` menu at `full`. Green keeps its own colours.

A colour that reads poorly on drvu's background, under a contrast of 4.5 to 1, is darkened or lightened until it reaches that. `make themes` writes the themes to `assets/themes.css`.

## Highlighting speed

[reglex](https://github.com/unixfile/reglex), drvu's sister project, lexes the code. It turns the rules of [chroma](https://github.com/alecthomas/chroma), a highlighter for Go, into compiled lexers that give chroma's tokens at a small part of the time; its [README](https://github.com/unixfile/reglex#readme) has the figures. `make bench BENCH=CodePage` times whole code pages here.

`drvu` links [reglex-ludicrous](https://github.com/unixfile/reglex-ludicrous), which has 320 languages as machine code for Linux on amd64. That is most of the program's size. On other systems the lexers are chroma's own, with the same colours but slower.

`drvu-public` lexes files that strangers write, so it takes [reglex-go](https://github.com/unixfile/reglex-go) instead, which is Go code with Go's memory checks. It has the languages most pages are in: Go, Python, JavaScript, TypeScript, shell, C, C++, C#, JSON, Rust, Java, Kotlin, CSS, HTML, XML, YAML, TOML, Ruby, PHP, Nix, Lua, SQL, Dockerfile, Makefile and Markdown. The rest go through chroma.

A byte order mark at the start of a file is plain text, and the file lexes as if it started after the mark. Where a lexer gives up on a file, the rest of it shows as plain text.

A line over 10,000 bytes shows as plain text, and lexing starts again on the line after it. Every lexer, chroma's and reglex's, can take time in the square of a line's length on some input: 16 KB of `{` in a Makefile took chroma 18 s, and the 1 MB a code page allows would take hours. No line written by hand is that long; a minified bundle's may be, and it shows without colour.

The server keeps each coloured page by its content's hash, within 16 MB, so a later view takes a few milliseconds.

## Line links

A code page anchors lines as GitHub does, so `main.go#L42` lands on line 42 and highlights it. A range such as `main.go#L10-L20` highlights those lines.

Clicking a line's number highlights it and puts its address in the address bar. Clicking the number again clears both.

## Views

A code page's views, flat, scopes and tree, and raw sit in a row of their own above the code's top right corner. The row follows the page down as it scrolls. Each view keeps its place; the view shown is not a link and stands in reverse video, light on dark where the page is dark on light.

## Scopes

Add `?scopes` to a code page, or follow scopes, and it draws each block of code that spans lines as a sunken box behind its text. Boxes nest as deep as the code goes, and deeper boxes are fainter.

A block is a bracket pair whose ends sit on different lines, or in Python the lines indented under a line that ends with a colon. Brackets and strings within a line, around something, are smaller boxes inside it, down to the innermost, much as vim's `ci(` and `ci"` see them. A string that spans lines is a block. A box starts at its least indented line, so a raw string's lines at the margin stay inside it.

Fills alternate inward between a light shade and the page's colour, so depth shows without the page darkening. The boxes lie on a layer of their own, so no character moves and copied text is unchanged.

A box is a link to its lines. The box under the pointer is tinted. A click marks it and the boxes in it and puts its lines in the address, eg `#L482-L520`; a click on the marked box clears both.

When the file is committed and unchanged since, the address also names that commit's version, eg `@261024.22/server.go?scopes#L3-L26`. The link then keeps pointing at the same lines after the file changes. On the web address the navigation box follows, so it names the version too. Only the address moves: the page's links, eg raw and tree, still open the current file, and a live reload goes back to it.

In the same corner, flat goes back to the plain page.

## Syntax tree

Add `?tree`, or follow tree, for the syntax tree: one row per named node, with its field in its parent, its kind, its text on one line and a link to its lines. It is folded so the file's top-level declarations show first.

A helper parses it with tree-sitter: `drvu-syntax`, which the package dirview-syntax installs and `make syntax` builds beside drvu with a C compiler. It knows Go, Python, JavaScript, TypeScript, Rust, C, C++, shell, Java, C#, JSON, HTML, CSS and Ruby. Without the helper, or for another language, the page says so above the plain code.

The page carries only the folds that show. A closed fold arrives empty and fetches its rows when it opens, its own folds empty in turn. jquery.js's tree is 4.8 MB, and its page sends 413 bytes of it, since the file is one function; server.go's sends 9 KB of 266. Once the page has loaded, it fetches the whole tree and fills each fold still empty, so the browser's find reaches every row and the folds already opened stay open. A search waits for that, then filters. When the whole tree cannot be had, the search covers the rows the page has and says so. A request for a fold names the hash of the file the page showed; when the file changed since, the page reloads instead of mixing two trees.

A first view of a 1,400-line file takes about 20 ms; one of jquery.js, 10,900 lines, takes about 85 ms, most of it in the parse. drvu renders the rows as the helper prints them. The server keeps the tree, so a later view takes a few milliseconds.

## Gron

A JSON file has one more view, gron, at the left end of that row. `?gron` shows the file as one line per node, each a JavaScript assignment such as `json.tags[0] = "a";`, so every value reads and searches with its full path.

Keys keep the file's order and values show as written. A file that is not valid JSON shows the plain code under a line that names where parsing stopped.

## Formats

A JSON, YAML or keyval file links the other two formats at the left end of the row, as `as json`, `as yaml` or `as keyval`. Each link, `?json`, `?yaml` or `?keyval`, shows the same document converted to that format. The row does not name the file's own format: flat already shows the file as written, and leads back to it from a converted view. The files are those ending in `.json`, `.yaml`, `.yml` and `.kv`.

[kv](https://github.com/unixfile/kv) converts, through keyval's tree. A converted view is a reading aid, not the file: a line above the code says what changed. Keys are sorted. An empty list becomes an empty map. From YAML, comments are dropped and aliases are written out, and a stream of documents becomes a list.

keyval's first line names its spec, `# github.com/unixfile/keyval`. In a keyval view and on a `.kv` file's own page, that name links to the spec on GitHub. Only the first line is read, since keyval lets no other line begin with `#`.

Values keep their types. A string that looks like a number or `true` stays quoted, and a name with a dot converts whole.

Some files do not convert, and the page then says why above the file as written: a file that does not parse, a document that is a single value, a name with a space, or YAML whose aliases expand past a million nodes.

A converted view takes one to two seconds per MB the first time, most of it in kv and in colouring YAML, so a file over 4 MB is not converted. The server keeps the view by the file's hash, and a later view takes a few milliseconds.
