# Debugging

## Bug reports

A small, faint `report bug` button sits at the foot of every page. It reports a bug in drvu and the server, not in the tree you are reading.

A click files a numbered bug with the page attached, and the button says which, eg `bug 7 filed`. Text selected on the page goes in as the note. A field then opens beside the button for a comment: Enter adds it. Escape or clicking away closes it, and when no text was selected either, the report says nothing but the page, so it is withdrawn: its files go and the button says so. Its number is not given again.

Each report lands in `csi/bugs/` of the checkout the binary was built from, when `make build` built it there and that checkout has csi, so the bugs sit with drvu's own project. Otherwise, as for the package, it lands in `~/.local/state/drvu/bugs/`, or below `$XDG_STATE_HOME` when set:

- `7.kv`: the report as keyval: the time, the page's URL, the note, the window's size and scroll as `view`, eg `1920x1200+0`, with ` columns+3537` after it when the page was in column view, scrolled 3537 px sideways, the browser as `ua`, the build, then the server: its `pid`, its binary as `exe`, `stale yes` if a rebuild has replaced that binary, its `addr`, when it `started`, its `command` line and each tree it serves as `tree.0`, `tree.1` and on, then the tab's last steps as `step.00`, `step.01` and on, then each comment as `comment.0`, `comment.1` and on
- `7.html`: the page as it stood at the click, script changes included, with its stylesheet and no script, so it opens as you saw it
- `next`: the number the next report gets. Numbers only grow, so a bug deleted once fixed never gives its number away

The steps say what led to the report, so a vague one can be replayed. They are the tab's last 20, oldest first, each with its time in UTC: a page load, with whether it was a visit, a reload or Back and Forward; a click, with what it hit; and an address set in place, as a search or a fragment does. Key presses are not among them, but an address holds the search typed in the box. The browser keeps the steps per tab and per server address, and sends them only with a report.

Each report and comment is also one line in the log. Find them with `journalctl --user -t drvu -g '^bug '`:

```
bug 7: http://127.31.1.1/x/nowhere.md note="the coin is cut off" view=1280x800+0 ua="Mozilla/5.0 ..." build=1aa282c snapshot=/home/t/scratch/github.com/unixfile/dirview/csi/bugs/7.html
bug 7 comment: "after a restart"
```

`--no-bug` hides the button and refuses reports. A share never shows it, so no visitor writes files on your machine.

## The bug word

`drvu-public` shows no bug button, but it can hide one behind a word. Set `DRVU_BUG_WORD` where the server starts, eg `DRVU_BUG_WORD=sesame`. Type `:sesame` in a page's search box and press Enter: the page is reported, the comment field opens and that browser keeps the button on every page. Give the word again to hide it. Pick a word no command in the list matches, since a match runs first.

No page or script names the word; the server checks it. Without the variable the server takes no reports. Letters, digits, `-` and `_` are allowed, and case does not matter.

Treat the word as a nuisance guard, not a password: anyone who guesses it can file. The server stops at 100 reports or 200 MB, and answers `507` until you delete some. Reports land below `$XDG_STATE_HOME`, as above, so a service needs a state directory it can write.

## Build stamp

With `--debug`, each page says when its binary was built and how many seconds ago, the commit it was built from and how long the page took to render, eg `built 12:49, 108 s ago, from 1aa282c+modified, rendered in 3.3 ms`. It sits small and faint above the header, so a glance tells which build served the page.

`+modified` marks a build from uncommitted code. drvu's script counts the seconds up while the page is open. Shares leave the stamp out.
