# Search and controls

The box under the header searches what is below it as you type, ignoring case. It holds the keyboard, so typing on any page searches, wherever focus is.

## What a search finds

On a listing it searches the directory, nearest first. The directory's own names lead, then its own lines, at full strength. Each level below follows, dimmed, with names before lines. Pages you opened rise to the top of their level, and one outside the directory comes after every level, as `../other/x.md`. Paths are relative to the directory searched.

A line result takes one row, cut so the match shows, and opens a code page at its line. A file shows its first three matching lines, then `+N more`, which opens the file filtered by the query.

What git ignores comes last, behind one link: `1 hit in 1 ignored file`. Following it shows the hits. A repo inside the tree counts its own ignores. drvu asks git what it ignores at most once every 10 seconds per directory, so a file that becomes ignored can show as ordinary for that long. A search started inside an ignored directory treats its contents as ordinary. Limits apply per level, so a deep directory full of hits cannot crowd out a shallower one.

Any other page filters itself, and each match is marked:

- a code page keeps its matching lines with their numbers
- a doc keeps its matching blocks
- a history keeps its matching commits
- a syntax tree keeps the rows whose field, kind or text holds the query, with their folds opened

Enter jumps to the first match in the whole page. Below, after a gap and dimmed, follow the directory's results without the page's own file.

The query stays in the URL as `?q=`, so Back from a result or a reload shows the results again.

Hidden files are searched too, but not the stores machines write, such as `.git`, `.venv` or `.cache`, nor files over the code page limit. A search stops after half a second and says so. In an old version git reads one file at a time, so a search there covers less in its time. A share searches only what it serves.

## Keys

While the box is empty, Left goes up, eg from a file to its directory or from a commit to its history. It highlights the page it left, so Right goes back. Right opens the highlighted entry, as Enter does. A held key climbs no further than one level.

Escape clears the query and brings the page back. With an empty box and no menu open, it switches [leet mode](#leet-mode) on or off.

Up and Down move a highlight through a listing's entries, or through a search's matches and results, and Enter opens it. A match opens at its place in the whole page. The highlight survives a reload.

A listing's views row, `ls`, `ls -l` and `<(git log)`, is one line to the keys. Up and Down pass it in one step, and Left and Right move along it. From its first link Left goes up, and on its last link Right opens it.

The index has no box, but the arrows and Enter work there too: they walk the trees of every server and then the link to the online repos. Left from a tree's root leads to the index with that tree highlighted.

While the box holds anything, a command's colon included, Left and Right move its cursor. After a click in code or a table that scrolls sideways, they scroll it. With nothing to walk, Up, Down and Space scroll the page.

In [column view](pages.md#column-view) Up, Down and Space move the page sideways, a column or a window of columns at a time, and while the box is empty Left and Right move it a column. In a listing in column view, Up and Down walk the entries down each column into the next, and with an entry highlighted Left and Right move the highlight a column. Left goes up only from the first column, and Enter opens an entry.

Shift+Tab in the box enters the header at the crumb Left goes to, and Tab goes on from there to raw on a doc and Delete lock. Escape on a focused link or button returns to the box.

On a touch screen the box takes the keyboard only when tapped, since it would raise the on-screen keyboard.

## Commands

A colon as the box's first character lists the page's commands instead of searching. The list is the page's controls; the menus, links and buttons around the page are shortcuts to some of them. It holds a listing's views and sorts, eg `ls -lt`, a code page's views and colours, a doc's raw and columns, the versions, the history as `<(git log)`, which `:log` finds, then what every page has: up, index, the colour modes, the [code themes](code-pages.md#code-themes), leet or noob, copy, share, the bug button and the stop button. Each row names the command as the page does and says what it does.

What follows the colon filters the list: by the start of a name first, then anywhere in it, then by its letters in order, so `:-t` finds `ls -lt`, and last by what a command does. Up and Down move through the list, Enter runs the highlighted command and Escape returns to the page. A click runs a row too.

Kill server and Delete lock take a second Enter. Files and directories are not commands; search finds those.

## Leet mode

`leet` above the box's right end, `:leet`, or Escape with an empty box hides everything but the page's content and the box: the crumbs, the header's status and stop button, the tools, a code page's views and the version line. Each stays in the command list. A listing's views row, `ls`, `ls -l` and `<(git log)`, stays, since it names the view on screen, and so do the sorts of `ls -l`, `-S -t -`, which head its columns. `noob` above the box's right end, `:noob`, or Escape again brings them back. The box stays at the window's top, as in noob mode. An empty box hides with noob and gives up its row, so the content starts at the top of the page; the first key you type brings both back, and Escape clears the box and hides them again. On a touch screen they stay. For a second after a switch the stop button takes no click, since it may come up under the pointer. The browser keeps the choice for every page of the server, as it keeps the colour mode. The build stamp of `--debug` and the bug button stay, since they are not part of the page. A page without a box shows in full.

## Copy buttons

In the row above the box, the `more` menu holds copy and share, the tools a reader needs least, and on a doc `numbers`, see `doc/pages.md`. A choice closes the menu. After copy or share its word says `copied` or `failed` for a moment.

Copy copies the page's text: what lies below the box, without drvu's own lines and links or line numbers. A code page copies as its file and a listing as its names. A doc copies its Markdown, and lines a range marks, eg `#L3-L26`, copy alone. What a search hides stays out.

Share copies a link to what is selected:

- selected or marked lines on a code page, pinned to the commit when the file is clean, eg `@261024.22/server.go#L10-L12`
- other selected text, as a link that scrolls to it and marks it, `#:~:text=`
- with nothing selected, the page

The link carries the page's own address, so a share's link opens on other machines and a loopback one only here. On the web address it is the forge's own link at the commit shown, eg `https://github.com/junegunn/fzf/blob/<commit>/main.go#L10-L12`, which opens in any browser.

## When controls show

The search row, the box and the tools above it alike, sticks to the top of the window as the page scrolls. They stay at hand while reading, and a jump to a line stops below the row and a code page's views.

The box, the tools above it, the stop button and a code page's views fade while nothing needs them, and keep their space. The search row then lets the text scroll through it. The crumbs, the header's status and the bug button stay.

They show while the page sits at its top, since the gaps they leave there look odd. In column view the top is the left end, and a scroll to the left counts as a scroll up. Once the first line scrolls under the search row, they show only:

- while the query holds a character
- while keyboard focus sits on one of them or a crumb
- when the page scrolls up

Once shown, they fade only 2 s after the last of these ends, never at once. Moving the mouse does not show them, so a page read with the mouse resting on it stays text only.
