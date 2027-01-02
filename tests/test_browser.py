"""Pages in a real browser, asserting layout and never pixels."""

import os
import re
import shutil
import urllib.parse

import pytest

import harness
from playwright.sync_api import Error, sync_playwright

PAGE = "/forge.invalid/acct/r/long.go"

# A bar's bottom and the line's top may differ by the scroll's rounding.
ROUNDING = 1


@pytest.fixture(scope="module")
def browser():
    """Playwright's Chromium where installed, else the machine's Brave."""
    kept = shutil.which("brave-browser")
    tries = [{}, {"executable_path": kept}] if kept else [{}]
    with sync_playwright() as p:
        for options in tries:
            try:
                # basic: Brave otherwise asks the desktop's wallet for a password.
                b = p.chromium.launch(args=["--password-store=basic", "--use-mock-keychain"], **options)
            except Error as err:
                failure = str(err).splitlines()[0]
                continue
            yield b
            b.close()
            return
    # CI sets REQUIRE_TOOLS, so a missing browser fails there; see TOOLS.
    if os.environ.get("REQUIRE_TOOLS"):
        pytest.fail(f"no browser starts: {failure}")
    pytest.skip(f"no browser starts: {failure}")


@pytest.fixture
def origin(servers):
    """Where the code page answers, past any reading page a first request gets."""
    server = servers("public")
    server.get(PAGE)
    return server.origin


@pytest.fixture
def page(browser):
    page = browser.new_page(viewport={"width": 1280, "height": 800})
    yield page
    page.close()


def assert_below_bars(page, line):
    got = page.evaluate(
        """(line) => ({
            line: document.getElementById(line).getBoundingClientRect().top,
            search: document.querySelector("div.search").getBoundingClientRect().bottom,
            view: document.querySelector("div.view").getBoundingClientRect().bottom,
            y: scrollY,
        })""",
        line,
    )
    assert got["y"] > 0, got
    assert got["line"] >= max(got["search"], got["view"]) - ROUNDING, got
    assert got["line"] < max(got["search"], got["view"]) + 40, got


# Code lines anchor as #L42. A marked line lands below the search row and
# the view links.
@pytest.mark.parametrize("query", ["", "?scopes"])
@pytest.mark.parametrize("fragment", ["#L100", "#L100-L110"])
def test_load_marks_a_line_below_the_bars(origin, page, query, fragment):
    page.goto(origin + PAGE + query + fragment, wait_until="load")
    assert_below_bars(page, "L100")


def test_click_marks_a_line_below_the_bars(origin, page):
    page.goto(origin + PAGE, wait_until="load")
    page.evaluate("""scrollTo(0, document.getElementById("L200").getBoundingClientRect().top + scrollY - 300)""")
    # The number is the link's ::before, so the link itself has no size to click.
    page.locator("#L200 > a").first.dispatch_event("click")
    page.wait_for_function("""location.hash === "#L200" """)
    assert_below_bars(page, "L200")


# The details view leads each row with size and age. Sizes of different
# widths, here 4 and 3.0K, still leave the names in one column.
def test_details_names_line_up(origin, page):
    page.goto(origin + "/forge.invalid/acct/r/?details", wait_until="load")
    lefts = page.evaluate(
        """[...document.querySelectorAll("ul.listing li:not(.cmds) > a")]
            .map((a) => a.getBoundingClientRect().left)"""
    )
    assert len(lefts) == 2, lefts
    assert max(lefts) - min(lefts) < ROUNDING, lefts



# A listing opens as a code page does: the timeline line, whose menu ends
# with the history, then the views, the history last, in the listing's type, at the row's
# left end with the first view's text in line with the names. A public server offers no history for a seeded repo,
# since its forge does not resolve, so this reads a repo in the default
# server's tree.
def test_a_listing_opens_as_a_code_page_does(servers, page):
    server = servers("default")
    repo = server.home / "tree" / "hist"
    repo.mkdir()
    harness.git(repo, "init", "-q")
    (repo / "a.go").write_text("package a\n")
    harness.git(repo, "add", ".")
    harness.git(repo, "commit", "-q", "-m", "first")
    origin = server.origin.replace(".2:", ".1:")
    page.goto(origin + "/tree/hist/", wait_until="load")
    got = page.evaluate(
        """(() => {
            const line = document.querySelector("main > details.latest"), row = document.querySelector("ul.listing li.cmds");
            const first = row.firstElementChild, name = document.querySelector("ul.listing li:not(.cmds) a");
            const pad = parseFloat(getComputedStyle(first).paddingLeft);
            return { before: !!line && line.getBoundingClientRect().bottom <= row.getBoundingClientRect().top,
                start: first.getBoundingClientRect().left + pad - name.getBoundingClientRect().left,
                size: getComputedStyle(row).fontSize, names: getComputedStyle(name).fontSize, history: !!row.querySelector("a.history") };
        })()"""
    )
    assert got["before"] and got["history"] and got["size"] == got["names"], got
    assert abs(got["start"]) <= ROUNDING, got
    page.click("details.latest > summary")
    page.wait_for_selector("details.latest ol.versions li.log a")
    assert page.inner_text("details.latest ol.versions li:last-child") == "<(git log)"


def overflow(page, selector):
    """How far each scroll box's content runs past its width, in px."""
    return page.evaluate(
        """(selector) => [...document.querySelectorAll(selector)].map((e) => e.scrollWidth - e.clientWidth)""",
        selector,
    )


# A code block in a document holds 99 columns in the measure: a line of 99
# does not scroll and a line of 100 does.
def test_a_document_s_code_fits_99_columns(servers, page):
    server = servers("public")
    server.get("/forge.invalid/acct/cols/cols.md")
    page.goto(server.origin + "/forge.invalid/acct/cols/cols.md", wait_until="load")
    page.evaluate("document.fonts.ready")
    fits, over = overflow(page, "main pre")
    assert fits == 0, (fits, over)
    assert over > 0, (fits, over)


# Code in a document keeps the text colour; a code page mutes its
# comments. Named after "Code in docs carries no syntax colour".
def test_code_in_docs_carries_no_syntax_colour(servers, page):
    server = servers("public")
    colours = """(() => [getComputedStyle(document.querySelector("code span.co")).color,
        getComputedStyle(document.body).color])()"""
    server.get("/forge.invalid/acct/cols/code.md")
    page.goto(server.origin + "/forge.invalid/acct/cols/code.md", wait_until="load")
    comment, text = page.evaluate(colours)
    assert comment == text, (comment, text)
    server.get(PAGE)
    page.goto(server.origin + PAGE, wait_until="load")
    comment, text = page.evaluate(colours)
    assert comment != text, (comment, text)


# Code has no italics, since Firefox drew the installed Iosevka's italic
# with letters missing. Named after "Fonts never come from the network",
# whose commentary holds the evidence.
def test_code_has_no_italics(origin, page):
    page.goto(origin + PAGE, wait_until="load")
    styles = page.evaluate("""[...new Set([...document.querySelectorAll("code span[class]")].map((s) => getComputedStyle(s).fontStyle))]""")
    assert styles == ["normal"], styles


# A code page colours strings, and a function's name where it is defined
# in a colour of its own, and mutes comments; keywords are bold in the
# text colour, and so is everything else, a call included. Bug report 9
# found code with few strings and comments nearly all in the text colour.
# Named after "Code pages colour strings and comments".
def test_code_pages_colour_strings_and_comments(servers, page):
    server = servers("public")
    server.get("/forge.invalid/acct/cols/str.go")
    page.goto(server.origin + "/forge.invalid/acct/cols/str.go", wait_until="load")
    got = page.evaluate(
        """(() => {
            const c = (sel) => getComputedStyle(document.querySelector(sel)).color;
            const k = document.querySelector("code span.kw");
            return { text: getComputedStyle(document.body).color, kw: c("code span.kw"), bold: getComputedStyle(k).fontWeight,
                fu: c("code span.fu"), st: c("code span.st"), co: c("code span.co"),
                names: [...document.querySelectorAll("code span.fu")].map((s) => s.textContent) };
        })()"""
    )
    assert got["kw"] == got["text"], got
    assert int(got["bold"]) >= 700, got
    assert len({got["text"], got["fu"], got["st"], got["co"]}) == 4, got
    assert got["names"] == ["f"], got


# The colour menu of a code page sets how much of the code is coloured:
# nothing, then strings, comments and definitions, then types and numbers
# too, the default, then keywords, calls, constants and builtins too. The
# choice holds across a reload, and the command list offers each entry.
def test_the_colour_menu_sets_how_much_is_coloured(servers, page):
    server = servers("public")
    server.get("/forge.invalid/acct/cols/colour.go")
    url = server.origin + "/forge.invalid/acct/cols/colour.go"
    page.goto(url, wait_until="load")
    coloured = """(() => {
        const text = getComputedStyle(document.body).color;
        return ["st", "co", "fu", "dt", "dv", "kw", "ca", "cn", "bu"]
            .filter((c) => getComputedStyle(document.querySelector("code span." + c)).color !== text);
    })()"""
    bold = """getComputedStyle(document.querySelector("code span.kw")).fontWeight"""
    line = """document.querySelector("details.colour > summary").innerText.trim()"""
    few = ["st", "co", "fu"]
    more = few + ["dt", "dv"]
    want = {"none": [], "few": few, "more": more, "full": more + ["kw", "ca", "cn", "bu"]}
    assert page.evaluate(coloured) == more
    assert page.evaluate(line) == "colour more"
    for name in ["none", "few", "full", "more"]:
        page.click("details.colour > summary")
        page.click(f"details.colour button[data-colour={name}]")
        assert page.evaluate("""document.querySelector("details.colour").open""") is False
        assert page.evaluate(coloured) == want[name], name
        assert page.evaluate(line) == "colour " + name
        assert (int(page.evaluate(bold)) >= 700) is (name != "none"), name
        page.reload(wait_until="load")
        assert page.evaluate(coloured) == want[name], name
    page.click("input.search")
    page.keyboard.type(":colour f")
    assert [n for n, _ in palette(page)["rows"]][:2] == ["colour few", "colour full"], palette(page)
    page.keyboard.press("Enter")
    assert page.evaluate(coloured) == few
    # A doc has no code page's colours to set.
    page.goto(server.origin + "/forge.invalid/acct/cols/code.md", wait_until="load")
    assert page.query_selector("details.colour") is None


# The command list opens the themes' page. A theme picked there colours
# code in the mode it is for alone, holds across pages, and goes when the
# program's own colours are picked again. Green keeps its own colours.
def test_a_code_theme_colours_the_mode_it_is_for(servers, page):
    server = servers("public")
    server.get("/forge.invalid/acct/cols/colour.go")
    url = server.origin + "/forge.invalid/acct/cols/colour.go"
    mode = """(m) => { document.documentElement.dataset.theme = m; return getComputedStyle(document.querySelector("code span.st")).color; }"""
    page.goto(url, wait_until="load")
    own = {m: page.evaluate(mode, m) for m in ["light", "dark", "green"]}
    page.click("input.search")
    page.keyboard.type(":themes")
    page.keyboard.press("Enter")
    page.wait_for_selector("button.swatch")
    pressed = """[...document.querySelectorAll("button.swatch[aria-pressed=true]")]
        .map((b) => [b.dataset.codeLight ?? null, b.dataset.codeDark ?? null])"""
    assert page.evaluate(pressed) == [["", None], [None, ""]]
    page.click("button.swatch[data-code-dark=gruvbox]")
    assert page.evaluate(pressed) == [["", None], [None, "gruvbox"]]
    shown = """(s) => getComputedStyle(document.querySelector(`button.swatch${s} span.st`)).color"""
    gruvbox = page.evaluate(shown, "[data-code-dark=gruvbox]")
    # Each button shows its own colours, whatever is in force.
    assert page.evaluate(shown, "[data-code-dark='']") == own["dark"]
    assert page.evaluate(shown, "[data-code-light='']") == own["light"]
    assert gruvbox not in own.values()
    page.goto(url, wait_until="load")
    assert {m: page.evaluate(mode, m) for m in own} == own | {"dark": gruvbox}
    page.goto(server.origin + page.get_attribute("input.search", "data-themes"), wait_until="load")
    assert page.evaluate(pressed) == [["", None], [None, "gruvbox"]]
    page.click("button.swatch[data-code-dark='']")
    page.goto(url, wait_until="load")
    assert {m: page.evaluate(mode, m) for m in own} == own


# The lines below a 404 read at a listing's size. Named after "Error text
# reads at listing size".
def test_error_text_reads_at_listing_size(servers, page):
    server = servers("public")
    server.get("/forge.invalid/acct/r/")
    page.goto(server.origin + "/forge.invalid/acct/r/", wait_until="load")
    listing = page.evaluate("""getComputedStyle(document.querySelector("ul.listing")).fontSize""")
    page.goto(server.origin + "/forge.invalid/acct/r/nope.md", wait_until="load")
    gone = page.evaluate("""getComputedStyle(document.querySelector("table.gone")).fontSize""")
    assert gone == listing, (gone, listing)


# A code page holds 104 columns: 99 of code after a gutter of five cells,
# which a four-digit line number and a space fill.
def test_a_code_page_fits_99_columns_and_four_digits(servers, page):
    server = servers("public")
    server.get("/forge.invalid/acct/cols/fits.go")
    page.goto(server.origin + "/forge.invalid/acct/cols/fits.go", wait_until="load")
    page.evaluate("document.fonts.ready")
    assert overflow(page, "div.code > div.sourceCode") == [0]
    got = page.evaluate(
        """(() => {
            const line = document.getElementById("L1000");
            const text = document.createRange();
            text.selectNodeContents(line);
            const box = text.getBoundingClientRect();
            return {
                gutter: box.left - document.querySelector("div.code > div.sourceCode").getBoundingClientRect().left,
                cell: box.width / line.textContent.length,
                columns: line.textContent.length,
            };
        })()"""
    )
    assert got["columns"] == 99, got
    assert abs(got["gutter"] - 5 * got["cell"]) < ROUNDING, got
    page.goto(server.origin + "/forge.invalid/acct/cols/over.go", wait_until="load")
    page.evaluate("document.fonts.ready")
    assert overflow(page, "div.code > div.sourceCode")[0] > 0


# A diff holds 99 columns, its sign included: an added line of 98 does not
# scroll and one of 99 does. A commit page gives each file its own diff.
def test_a_diff_fits_99_columns(servers, page):
    server = servers("default")
    repo = server.home / "tree" / "diffcols"
    repo.mkdir()
    harness.git(repo, "init", "-q")
    (repo / "a-fits.txt").write_text("x" * 98 + "\n")
    (repo / "b-over.txt").write_text("x" * 99 + "\n")
    harness.git(repo, "add", ".")
    harness.git(repo, "commit", "-q", "-m", "first")
    head = harness.git(repo, "rev-parse", "HEAD")
    page.goto(server.origin.replace(".2:", ".1:") + "/tree/diffcols/?commit=" + head, wait_until="load")
    page.evaluate("document.fonts.ready")
    fits, over = overflow(page, "pre.diff")
    assert fits == 0, (fits, over)
    assert over > 0, (fits, over)


# The colour mode's line names the mode in force, and each mode in its
# menu wears its own colours: light, dark and green their own, system
# the system's. The system here is dark.
def test_colour_modes_wear_their_colours(origin, browser):
    page = browser.new_page(viewport={"width": 1280, "height": 800}, color_scheme="dark")
    try:
        page.goto(origin + PAGE, wait_until="load")
        shown = """document.querySelector("details.theme > summary").innerText"""
        assert page.evaluate(shown) == "system"
        page.click("details.theme > summary")
        got = page.evaluate(
            """Object.fromEntries([...document.querySelectorAll("details.theme button")]
                .map((b) => [b.dataset.theme, getComputedStyle(b).backgroundColor]))"""
        )
        assert got == {
            "light": "rgb(246, 246, 246)",
            "system": "rgb(28, 28, 28)",
            "dark": "rgb(28, 28, 28)",
            "green": "rgb(11, 15, 11)",
        }, got
        page.click("details.theme button[data-theme=light]")
        assert page.evaluate(shown) == "light"
        assert page.evaluate("""document.querySelector("details.theme").open""") is False
        assert page.evaluate("""getComputedStyle(document.body).backgroundColor""") == "rgb(246, 246, 246)"
        # green is a palette of its own, and the other buttons keep theirs
        # while it is in force.
        page.click("details.theme > summary")
        page.click("details.theme button[data-theme=green]")
        assert page.evaluate(shown) == "green"
        assert page.evaluate("""getComputedStyle(document.body).backgroundColor""") == "rgb(11, 15, 11)"
        page.click("details.theme > summary")
        got = page.evaluate(
            """Object.fromEntries([...document.querySelectorAll("details.theme button")]
                .map((b) => [b.dataset.theme, getComputedStyle(b).backgroundColor]))"""
        )
        assert got["light"] == "rgb(246, 246, 246)" and got["dark"] == "rgb(28, 28, 28)", got
    finally:
        page.close()


def palette(page):
    """The palette's rows as [name, what], and the highlighted row's name."""
    return page.evaluate(
        """({
            rows: [...document.querySelectorAll("ul.palette li:not(.none)")]
                .map((li) => [li.querySelector(".name").textContent, li.querySelector(".what").textContent]),
            sel: (document.querySelector("ul.palette li.sel .name") || {}).textContent,
        })"""
    )


def hist_repo(server, name):
    """A repo in the default server's tree, and its listing's URL."""
    repo = server.home / "tree" / name
    repo.mkdir()
    harness.git(repo, "init", "-q")
    (repo / "a.md").write_text("a\n")
    harness.git(repo, "add", ".")
    harness.git(repo, "commit", "-q", "-m", "first")
    return server.origin.replace(".2:", ".1:") + "/tree/" + name + "/"


# A colon in the box lists the page's commands, its own first, and the
# first row is highlighted. What follows the colon filters, and Enter
# runs the highlighted command.
def test_a_colon_lists_the_page_s_commands(origin, page):
    page.goto(origin + PAGE, wait_until="load")
    page.click("input.search")
    page.keyboard.type(":")
    got = palette(page)
    names = [n for n, _ in got["rows"]]
    for want in ["scopes", "tree", "raw", "up", "light", "system", "dark", "green", "copy", "share"]:
        assert want in names, got
    assert names.index("raw") < names.index("up") < names.index("light"), names
    assert got["sel"] == names[0], got
    assert "?q=" not in page.url
    page.keyboard.type("tre")
    assert palette(page)["sel"] == "tree"
    with page.expect_navigation():
        page.keyboard.press("Enter")
    assert page.url.endswith(PAGE + "?tree"), page.url


# Escape clears the box and the palette with it.
def test_escape_closes_the_palette(origin, page):
    page.goto(origin + PAGE, wait_until="load")
    page.click("input.search")
    page.keyboard.type(":ra")
    assert palette(page)["sel"] == "raw"
    page.keyboard.press("Escape")
    assert page.evaluate("""[!!document.querySelector("ul.palette"), document.querySelector("input.search").value]""") == [False, ""]


# Shift+Tab in the search box enters the navigation box, which keeps what
# is typed; Escape there returns to the search box and stays on the page.
def test_escape_leaves_the_navigation_box(origin, page):
    page.goto(origin + PAGE, wait_until="load")
    page.click("input.search")
    page.keyboard.press("Shift+Tab")
    page.keyboard.press("End")
    page.keyboard.type("x")
    assert page.input_value("header form.go > input") == PAGE[1:] + "x"
    page.keyboard.press("Escape")
    assert page.evaluate("""document.activeElement.matches("input.search")""")
    assert page.url == origin + PAGE


# The names view offers the details view's sorts, and a command's letters
# in order find it: -t finds ls -lt.
def test_the_palette_sorts_from_the_names_view(servers, page):
    url = hist_repo(servers("default"), "sorts")
    page.goto(url, wait_until="load")
    page.click("input.search")
    page.keyboard.type(":-t")
    assert palette(page)["sel"] == "ls -lt", palette(page)
    with page.expect_navigation():
        page.keyboard.press("Enter")
    assert page.url == url + "?details=t", page.url


# Either view of a listing offers every sort, each also reversed, but not
# the view on screen.
def test_the_palette_offers_every_sort_from_either_view(servers, page):
    url = hist_repo(servers("default"), "every-sort")
    sorts = ["ls -lS", "ls -lrS", "ls -lt", "ls -lrt", "ls -lr"]
    for query, want in [("", ["ls -l", *sorts]), ("?details", ["ls", *sorts]), ("?details=t", ["ls", "ls -l", "ls -lS", "ls -lrS", "ls -lrt", "ls -lr"])]:
        page.goto(url + query, wait_until="load")
        page.click("input.search")
        page.keyboard.type(":")
        names = [n for n, _ in palette(page)["rows"] if n.startswith("ls")]
        assert sorted(names) == sorted(want), (query, names)
        page.keyboard.press("Escape")


# A colour mode runs in place, and a command that stops something asks
# for a second Enter first.
def test_the_palette_sets_colours_and_asks_before_stopping(servers, page):
    url = hist_repo(servers("default"), "colours")
    page.goto(url, wait_until="load")
    page.click("input.search")
    page.keyboard.type(":dark")
    page.keyboard.press("Enter")
    assert page.evaluate("""[document.documentElement.dataset.theme, document.querySelector("input.search").value]""") == ["dark", ""]
    page.keyboard.type(":delete")
    assert palette(page)["sel"] == "delete lock", palette(page)
    page.keyboard.press("Enter")
    got = page.evaluate("""[location.href, document.querySelector("ul.palette li.armed .what").textContent]""")
    assert got == [url, "Enter again to stop serving this tree"], got


# :log opens the history of a doc, before its menu of versions loads, and
# of a listing in leet mode too.
@pytest.mark.parametrize("name", ["", "a.md"])
@pytest.mark.parametrize("mode", ["noob", "leet"])
def test_the_palette_opens_the_history(servers, page, name, mode):
    url = hist_repo(servers("default"), "log-" + mode + "-" + (name or "dir")) + name
    page.goto(url, wait_until="load")
    page.evaluate("(m) => localStorage.setItem('mode', m)", mode)
    page.reload(wait_until="load")
    page.keyboard.type(":log")
    got = palette(page)
    assert got["sel"] == "<(git log)" and [n for n, _ in got["rows"]].count("<(git log)") == 1, got
    with page.expect_navigation():
        page.keyboard.press("Enter")
    assert page.url == url + "?log"


# With the box empty, Left goes up and highlights the page it left, and
# Right opens the highlighted entry. A held key climbs one level at most.
def test_left_and_right_walk_the_hierarchy(servers, page):
    url = hist_repo(servers("default"), "walk")
    page.goto(url + "a.md", wait_until="load")
    page.keyboard.press("ArrowRight")
    page.wait_for_timeout(200)
    assert page.url == url + "a.md"
    with page.expect_navigation():
        page.keyboard.press("ArrowLeft")
    assert page.url == url
    page.wait_for_selector("ul.listing a.sel")
    assert page.inner_text("ul.listing a.sel") == "a.md"
    with page.expect_navigation():
        page.keyboard.press("ArrowRight")
    assert page.url == url + "a.md"
    # A repeat, as a held key sends, does not go up.
    page.evaluate("""document.body.dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowLeft", repeat: true, bubbles: true, cancelable: true }))""")
    page.wait_for_timeout(200)
    assert page.url == url + "a.md"


# The views row, ls, ls -l and <(git log), is one line to the keys: Left
# and Right move along it, Up and Down pass it in one step. At its ends
# Left goes up and Right opens, and a held key does neither.
@pytest.mark.parametrize("columns", [False, True])
def test_the_keys_move_along_the_views_row(servers, page, columns):
    url = hist_repo(servers("default"), "views-row" + ("-cols" if columns else ""))
    page.goto(url, wait_until="load")
    if columns:
        page.click("span.menus button.columns")
        page.click("input.search")
    at = lambda: page.inner_text("ul.listing a.sel")
    hold = lambda key: page.evaluate("""(key) => document.body.dispatchEvent(new KeyboardEvent("keydown", { key, repeat: true, bubbles: true, cancelable: true }))""", key)
    for key, want in (("Down", "ls -l"), ("Right", "<(git log)"), ("Left", "ls -l"), ("Right", "<(git log)"), ("Up", "<(git log)"), ("Down", "../"), ("Up", "ls -l"), ("Down", "../"), ("Down", ".git/")):
        page.keyboard.press("Arrow" + key)
        assert (key, at()) == (key, want)
        # The ring stands on the link in the row, and on a whole entry.
        ring = page.evaluate("""(() => { const a = document.querySelector("a.sel"); return [a, a.parentNode].map((el) => getComputedStyle(el).outlineStyle); })()""")
        assert ring == (["solid", "none"] if want in ("ls -l", "<(git log)") else ["none", "solid"]), (want, ring)
    page.keyboard.press("ArrowUp")
    page.keyboard.press("ArrowUp")
    hold("ArrowLeft")
    page.wait_for_timeout(200)
    assert page.url == url and at() == "ls -l"
    page.keyboard.press("ArrowRight")
    hold("ArrowRight")
    page.wait_for_timeout(200)
    assert page.url == url and at() == "<(git log)"
    with page.expect_navigation():
        page.keyboard.press("ArrowRight")
    assert page.url == url + "?log"
    # Left from the history comes back to its link, and from the row's
    # first link goes up.
    with page.expect_navigation():
        page.keyboard.press("ArrowLeft")
    page.wait_for_selector("ul.listing a.sel")
    assert page.url == url and at() == "<(git log)"
    page.keyboard.press("ArrowLeft")
    with page.expect_navigation():
        page.keyboard.press("ArrowLeft")
    assert page.url == url.rsplit("/", 2)[0] + "/"


# The index has no box and no listing, yet the keys carry over: Left from
# a tree's root goes there with the tree highlighted, Right and Enter open
# it, and Down goes on to the online repos.
def test_the_keys_walk_the_index(servers, page):
    server = servers("default")
    hist_repo(server, "index-walk")
    home = server.origin.replace(".2:", ".1:")
    page.goto(home + "/tree/", wait_until="load")
    with page.expect_navigation():
        page.keyboard.press("ArrowLeft")
    assert page.url == home + "/"
    page.wait_for_selector("table.locks a.sel")
    assert page.evaluate("document.querySelector('a.sel').pathname") == "/tree/"
    with page.expect_navigation():
        page.keyboard.press("ArrowRight")
    assert page.url == home + "/tree/"
    page.goto(home + "/", wait_until="load")
    page.keyboard.press("ArrowDown")
    assert page.evaluate("document.querySelector('a.sel').pathname") == "/tree/"
    with page.expect_navigation():
        page.keyboard.press("Enter")
    assert page.url == home + "/tree/"
    page.goto(home + "/", wait_until="load")
    for _ in range(page.locator("table.locks td:first-child > a").count() + 1):
        page.keyboard.press("ArrowDown")
    with page.expect_navigation():
        page.keyboard.press("ArrowRight")
    assert page.url == server.origin + "/"


# While the box holds anything, the command list's colon too, Left and
# Right move its caret and the page stays.
@pytest.mark.parametrize("text", [":dark", "zzz"])
def test_left_and_right_move_the_caret_in_a_filled_box(servers, page, text):
    url = hist_repo(servers("default"), "caret-" + text.strip(":"))
    page.goto(url, wait_until="load")
    page.keyboard.type(text)
    caret = """document.querySelector("input.search").selectionStart"""
    page.keyboard.press("ArrowLeft")
    page.keyboard.press("ArrowLeft")
    assert page.evaluate(caret) == len(text) - 2
    page.keyboard.press("ArrowRight")
    assert page.evaluate(caret) == len(text) - 1
    page.wait_for_timeout(200)
    assert page.url.split("?")[0] == url
    if text[0] == ":":
        assert palette(page)["sel"] == "dark"


# Escape with nothing left to close switches leet mode and back, and
# stays on the page. It clears the box first.
def test_escape_switches_leet_mode(servers, page):
    url = hist_repo(servers("default"), "escape-leet")
    page.goto(url + "a.md", wait_until="load")
    leet = """[document.documentElement.classList.contains("leet"), localStorage.getItem("mode")]"""
    page.keyboard.type(":ra")
    page.keyboard.press("Escape")
    assert page.evaluate(leet) == [False, None]
    page.keyboard.press("Escape")
    assert page.evaluate(leet) == [True, "leet"]
    page.keyboard.press("Escape")
    assert page.evaluate(leet) == [False, None]
    assert page.url == url + "a.md"


# A line of code scrolls sideways with the arrows once it is clicked, so
# Left does not leave the page then.
def test_left_scrolls_a_long_line_of_code(servers, page):
    server = servers("default")
    url = hist_repo(server, "sideways")
    (server.home / "tree" / "sideways" / "long.go").write_text("package a\n\n// " + "x" * 400 + "\n")
    page.goto(url + "long.go", wait_until="load")
    page.click("#L3", position={"x": 200, "y": 5})
    page.evaluate("document.activeElement.blur()")
    page.keyboard.press("ArrowLeft")
    page.wait_for_timeout(300)
    assert page.url.split("#")[0] == url + "long.go"


def checkout(server, name):
    """A checkout of the seeded repo in the default server's tree, and its URL."""
    repo = server.home / "tree" / name
    repo.mkdir()
    harness.git(repo, "init", "-q")
    (repo / "long.go").write_text("package r\n" + "// line\n" * 300)
    harness.git(repo, "add", ".")
    harness.git(repo, "commit", "-q", "-m", "first")
    harness.git(repo, "remote", "add", "origin", "https://forge.invalid/acct/r.git")
    server.get(PAGE)
    return server.origin.replace(".2:", ".1:") + "/tree/" + name + "/"


# origin opens in a new tab, with the lines marked and the colour mode,
# which the web address keeps from then on. The mode leaves the address.
# system carries over too, and clears a mode chosen there before.
def test_origin_opens_a_tab_in_the_same_colours(servers, page):
    server = servers("default")
    url = checkout(server, "co") + "long.go"
    theme = """[document.documentElement.dataset.theme || "", localStorage.getItem("theme") || ""]"""
    for mode, fragment in [("dark", "#L10-L12"), ("green", ""), ("system", "#L10")]:
        page.goto(url + fragment, wait_until="load")
        page.evaluate("(m) => m === 'system' ? localStorage.removeItem('theme') : localStorage.setItem('theme', m)", mode)
        page.reload(wait_until="load")
        with page.expect_popup() as opened:
            page.click("span.menus > a.origin")
        tab = opened.value
        tab.wait_for_load_state("load")
        assert tab.url == server.origin + PAGE + fragment
        want = "" if mode == "system" else mode
        assert tab.evaluate(theme) == [want, want], mode
        if fragment:
            assert_below_bars(tab, "L10") if tab.evaluate("scrollY > 0") else None
            assert tab.locator(".marked, :target").count() >= 1
        tab.close()
        assert page.url == url + fragment


# The checkout link carries the mode the other way, in the same tab. A
# server scans for checkouts beside its pages and at most once a minute,
# so this one starts its own and asks until the link is there.
def test_checkout_keeps_the_colours(page, tmp_path):
    try:
        server = harness.start("default", tmp_path)
    except OSError as err:
        pytest.skip(str(err))
    try:
        url = checkout(server, "back") + "long.go"
        for _ in range(50):
            if ">checkout</a>" in server.get(PAGE).text:
                break
            page.wait_for_timeout(100)
        page.goto(server.origin + PAGE, wait_until="load")
        page.evaluate("localStorage.setItem('theme', 'green')")
        page.reload(wait_until="load")
        with page.expect_navigation():
            page.click("span.menus > a.checkout", timeout=5000)
        assert page.url == url
        assert page.evaluate("[document.documentElement.dataset.theme, localStorage.getItem('theme')]") == ["green", "green"]
    finally:
        server.stop()


# versions opens the menu of versions, which then takes the arrows.
def test_the_palette_opens_the_versions(servers, page):
    url = hist_repo(servers("default"), "versions")
    page.goto(url + "a.md", wait_until="load")
    page.click("input.search")
    page.keyboard.type(":ver")
    assert palette(page)["sel"] == "versions", palette(page)
    page.keyboard.press("Enter")
    # A selector, not a function: the page's CSP refuses eval.
    page.wait_for_selector("details.latest[open] ol.versions")
    assert page.evaluate("""[document.querySelector("details.latest").open, !!document.querySelector("ul.palette")]""") == [True, False]


LEET_SHOWN = """[...document.querySelectorAll(
    "header, details.theme, details.more, button.switch, details.latest, input.search, main")]
    .map((el) => [el.matches("main, input.search, header") ? el.localName : el.className, el.offsetParent !== null || el.localName === "main"])"""


# Leet mode keeps the content and the box, with noob above its right end;
# the rest of the frame hides and stays in the palette. The mode holds
# across a reload, and noob brings the frame back.
def test_leet_mode_shows_only_the_palette(servers, page):
    url = hist_repo(servers("default"), "leet")
    page.goto(url + "a.md", wait_until="load")
    assert dict(page.evaluate(LEET_SHOWN))["header"] is True
    page.click("input.search")
    page.keyboard.type(":leet")
    assert palette(page)["sel"] == "leet", palette(page)
    page.keyboard.press("Enter")
    page.reload(wait_until="load")
    got = dict(page.evaluate(LEET_SHOWN))
    assert got == {"header": False, "theme": False, "more": False, "switch": True,
        "own latest": False, "input": True, "main": True}, got
    assert page.inner_text("button.switch") == "noob"
    # An empty box is hidden in leet mode; the keys reach it anyway.
    page.keyboard.type(":")
    names = [n for n, _ in palette(page)["rows"]]
    for want in ["noob", "up", "versions", "dark", "copy", "share", "delete lock"]:
        assert want in names, names
    assert "leet" not in names, names
    page.keyboard.type("ver")
    page.keyboard.press("Enter")
    page.wait_for_selector("details.latest[open] ol.versions")
    assert page.evaluate("""document.querySelector("details.latest").offsetParent !== null""")
    page.keyboard.press("Escape")
    page.keyboard.type(":noob")
    page.keyboard.press("Enter")
    assert dict(page.evaluate(LEET_SHOWN))["header"] is True
    assert page.inner_text("button.switch") == "leet"


# Leet mode keeps a listing's views row, ls and ls -l, since it names the
# view on screen, and the sorts of ls -l, which head its columns.
def test_leet_mode_keeps_a_listing_s_views(servers, page):
    url = hist_repo(servers("default"), "leet-views")
    page.goto(url + "?details", wait_until="load")
    page.evaluate("""localStorage.setItem("mode", "leet")""")
    page.reload(wait_until="load")
    got = page.evaluate(
        """["li.cmds", "li.flags"].map((s) => document.querySelector("ul.listing " + s).offsetParent !== null)"""
    )
    assert got == [True, True], got


# In leet mode the box stands at the window's top, as in noob mode, with
# noob above its right end, and the palette drops under it with the best
# match first.
def test_leet_mode_keeps_the_box_at_the_top(servers, page):
    url = hist_repo(servers("default"), "top")
    page.goto(url + "a.md", wait_until="load")
    page.evaluate("""localStorage.setItem("mode", "leet")""")
    page.reload(wait_until="load")
    page.keyboard.type(":")
    got = page.evaluate(
        """(() => {
            const box = document.querySelector("input.search").getBoundingClientRect();
            const noob = document.querySelector("button.switch").getBoundingClientRect();
            const main = document.querySelector("main").getBoundingClientRect();
            const rows = [...document.querySelectorAll("ul.palette li")];
            return { over: box.bottom <= main.top, above: noob.bottom <= box.top, sel: rows[0].classList.contains("sel"),
                gap: rows[0].getBoundingClientRect().top - box.bottom };
        })()"""
    )
    assert got["over"] and got["above"] and got["sel"] and 0 <= got["gap"] < 30, got


LEET_BOX = """(() => {
    const box = document.querySelector("input.search"), row = document.querySelector("div.search");
    const noob = document.querySelector("button.switch");
    return { box: getComputedStyle(box).opacity, boxPointer: getComputedStyle(box).pointerEvents,
        row: getComputedStyle(row).backgroundColor, rowPointer: getComputedStyle(row).pointerEvents,
        noob: getComputedStyle(noob).opacity, noobPointer: getComputedStyle(noob).pointerEvents, value: box.value };
})()"""


# In leet mode an empty box hides with noob, and its row lets the text
# and the pointer through. A key brings both back with what it typed,
# and Escape, which empties the box, hides them again. Noob mode shows
# the empty box.
def test_leet_mode_hides_an_empty_box(servers, wide):
    url = hist_repo(servers("default"), "leet-empty")
    wide.goto(url + "a.md", wait_until="load")
    wide.evaluate("""localStorage.setItem("mode", "leet")""")
    wide.reload(wait_until="load")
    got = wide.evaluate(LEET_BOX)
    assert got["box"] == "0" and got["boxPointer"] == "none" and got["row"] == "rgba(0, 0, 0, 0)" and got["rowPointer"] == "none", got
    assert got["noob"] == "0" and got["noobPointer"] == "none", got
    wide.keyboard.type("x")
    got = wide.evaluate(LEET_BOX)
    assert got["box"] == "1" and got["value"] == "x" and got["row"] != "rgba(0, 0, 0, 0)", got
    assert got["noob"] == "1" and got["noobPointer"] != "none", got
    wide.keyboard.press("Escape")
    got = wide.evaluate(LEET_BOX)
    assert got["box"] == "0" and got["noob"] == "0" and got["value"] == "", got
    wide.keyboard.type("x")
    wide.click("button.switch")
    assert wide.evaluate(LEET_BOX)["box"] == "1"


# In leet mode an empty box's row also gives up its height, so the page
# leaves no room for a frame it does not show, as bug 24 found it did.
# A key brings the row back above the content, and the row's height
# still keeps a jump below it.
def test_leet_mode_leaves_no_room_for_an_empty_box(servers, wide):
    url = hist_repo(servers("default"), "leet-room")
    wide.goto(url + "a.md", wait_until="load")
    shown = wide.evaluate("""document.querySelector("main").getBoundingClientRect().top""")
    wide.evaluate("""localStorage.setItem("mode", "leet")""")
    wide.reload(wait_until="load")
    room = """(() => ({ main: document.querySelector("main").getBoundingClientRect().top,
        box: document.querySelector("input.search").getBoundingClientRect().bottom,
        bar: parseFloat(getComputedStyle(document.documentElement).getPropertyValue("--search-h")) }))()"""
    got = wide.evaluate(room)
    assert got["main"] < shown - 80 and got["bar"] > 40, (shown, got)
    wide.keyboard.type("x")
    got = wide.evaluate(room)
    assert got["box"] <= got["main"], got


# A touch screen has no keys to bring a hidden box back, so in leet mode
# it keeps the empty box and noob shown.
def test_leet_mode_keeps_the_box_on_a_touch_screen(servers, browser):
    page = browser.new_page(viewport={"width": 420, "height": 800}, has_touch=True, is_mobile=True, reduced_motion="reduce")
    try:
        url = hist_repo(servers("default"), "leet-touch")
        page.goto(url + "a.md", wait_until="load")
        if not page.evaluate("""matchMedia("(pointer: coarse)").matches"""):
            pytest.skip("this browser does not emulate a coarse pointer")
        page.evaluate("""localStorage.setItem("mode", "leet")""")
        page.reload(wait_until="load")
        got = page.evaluate(LEET_BOX)
        assert got["box"] == "1" and got["noob"] == "1", got
    finally:
        page.close()


# After a switch of mode the stop button may come up under the pointer,
# so it takes no click for a second.
def test_a_switch_disarms_the_stop_button_for_a_second(servers, page):
    url = hist_repo(servers("default"), "disarm")
    page.goto(url + "a.md", wait_until="load")
    page.evaluate("""localStorage.setItem("mode", "leet")""")
    page.reload(wait_until="load")
    # noob hides with the empty box; a key brings it back.
    page.keyboard.type("x")
    page.click("button.switch")
    take = """getComputedStyle(document.querySelector("header form")).pointerEvents"""
    assert page.evaluate(take) == "none"
    page.wait_for_timeout(1200)
    assert page.evaluate(take) != "none"


# Buttons outside the palette are drawn as the menus are: mono text at
# the menus' size, with no border. The box keeps its border.
def test_buttons_are_drawn_like_the_menus(servers, page):
    url = hist_repo(servers("default"), "buttons")
    page.goto(url, wait_until="load")
    got = page.evaluate(
        """(() => {
            const st = (sel) => getComputedStyle(document.querySelector(sel));
            const menu = st("details.theme > summary");
            return ["details.more > summary", "button.switch", "header form button"].map((sel) => {
                const b = st(sel);
                return [sel, b.fontSize === menu.fontSize, b.fontFamily.includes("Iosevka"), b.borderTopStyle];
            }).concat([["input.search", st("input.search").borderTopStyle]]);
        })()"""
    )
    assert got == [[sel, True, True, "none"] for sel in ["details.more > summary", "button.switch", "header form button"]] + [["input.search", "solid"]], got


# Copy and share are tools a reader needs least, so they stand in the
# more menu, and the line above the box does not name them. Opening the
# menu keeps the selection share reads. A choice closes the menu, whose
# line says how it went, and a second choice soon after leaves no word
# behind.
def test_copy_and_share_stand_in_the_more_menu(servers, page):
    url = hist_repo(servers("default"), "more")
    page.goto(url + "a.md", wait_until="load")
    line = page.locator("details.more > summary")
    copy, share = page.locator("details.more button.copy"), page.locator("details.more button.share")
    assert not copy.is_visible() and not share.is_visible()
    page.evaluate("""(() => {
        window.wrote = [];
        Object.defineProperty(navigator, "clipboard", { value: { writeText: (t) => (window.wrote.push(t), Promise.resolve()) } });
        Object.defineProperty(window, "isSecureContext", { value: true });
        getSelection().selectAllChildren(document.querySelector("main p, main h1"));
    })()""")
    want = page.evaluate("getSelection().toString()")
    assert want
    line.click()
    assert copy.is_visible() and share.is_visible()
    assert page.evaluate("getSelection().toString()") == want
    share.click()
    assert not share.is_visible()
    assert line.inner_text() == "copied"
    assert "#:~:text=" in page.evaluate("wrote[0]")
    line.click()
    copy.click()
    # The line may still say copied from the share, so the copy itself
    # is waited for.
    for _ in range(100):
        if page.evaluate("wrote.length") == 2:
            break
        page.wait_for_timeout(20)
    assert page.evaluate("wrote.length") == 2
    page.wait_for_selector("details.more > summary:text-is('copied')")
    page.wait_for_selector("details.more > summary:text-is('more')")
    line.click()
    page.keyboard.press("Escape")
    assert not copy.is_visible()


# The menu of versions drops over a code page's view links: each row is
# what a click on it reaches, the second included, which the sticky row
# of links once covered.
def test_the_versions_drop_over_the_view_links(servers, page):
    server = servers("default")
    url = hist_repo(server, "over")
    repo = server.home / "tree" / "over"
    for n in range(3):
        (repo / "a.go").write_text("package a\n" + f"// {n}\n" * 40)
        harness.git(repo, "add", ".")
        harness.git(repo, "commit", "-q", "-m", f"change {n}")
    page.goto(url + "a.go", wait_until="load")
    page.click("details.latest > summary")
    page.wait_for_selector("ol.versions > li:nth-child(4)")
    got = page.evaluate(
        """[...document.querySelectorAll("ol.versions > li")].map((li) => {
            const r = li.getBoundingClientRect();
            const at = document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2);
            return !!at && !!at.closest("ol.versions");
        })"""
    )
    assert got == [True, True, True, True], got


TREE = "/forge.invalid/acct/cols/tree.go?tree"
TREE_STATE = """(() => {
    const t = document.querySelector("div.syntax");
    const fns = [...t.querySelectorAll("details")].filter((d) => d.querySelector(":scope > summary b").textContent === "function_declaration");
    return { lazy: "sum" in t.dataset, empty: t.querySelectorAll("details[data-fold]").length,
        deep: t.textContent.includes("deepName"), open: fns.map((d) => d.open),
        note: [...document.querySelectorAll("p.unfound")].map((p) => p.textContent) };
})()"""


# A tree page arrives with its closed folds empty, then fills them in
# place once it has loaded, so the browser's own find reaches every row.
# A fold the reader opened stays open through a search and its end.
def test_tree_fills_its_folds(servers, page):
    server = servers("public")
    server.get(TREE)
    page.goto(server.origin + TREE, wait_until="load")
    page.wait_for_selector("div.syntax:not([data-sum])", state="attached")
    got = page.evaluate(TREE_STATE)
    assert got["empty"] == 0 and got["deep"], got
    assert got["open"] == [False, False], got
    page.click("div.syntax details:has(> summary > b:text-is('function_declaration')) > summary > b")
    page.click("input.search")
    page.keyboard.type("deepName")
    page.wait_for_selector("div.syntax [hidden]", state="attached")
    page.keyboard.press("Escape")
    got = page.evaluate(TREE_STATE)
    assert got["open"] == [True, False], got


# When the whole tree cannot be had, a search covers the rows the page
# has and says so, rather than show the tree as if all of it matched.
def test_tree_search_without_its_folds(servers, page):
    server = servers("public")
    server.get(TREE)
    page.route(re.compile(r"fold=all"), lambda route: route.abort())
    page.goto(server.origin + TREE, wait_until="load")
    page.click("input.search")
    page.keyboard.type("other")
    page.wait_for_selector("p.unfound:has-text('could not')")
    got = page.evaluate(TREE_STATE)
    # A page closed with a route still in place hangs Playwright.
    page.unroute_all(behavior="ignoreErrors")
    assert got["lazy"] and got["note"] == ["the folds not yet opened could not be fetched, so the search skips them"], got



def long_doc(server, name):
    """A doc of 12 sections, long enough for several columns, and its URL."""
    tree = server.home / "tree" / name
    tree.mkdir()
    words = "the reader walks a tree of docs and code while git keeps its history beside the files".split()
    parts = ["# Long", ""]
    for n in range(1, 13):
        parts += [f"## Section {n}", ""]
        for p in range(4):
            parts += [" ".join(words[(n + p + i) % len(words)] for i in range(90)) + ".", ""]
    (tree / "README.md").write_text("\n".join(parts))
    (tree / "main.go").write_text("package main\n")
    (tree / "wide.go").write_text("package main\n\nvar s = \"" + "x" * 90 + "\"\n")
    return server.origin.replace(".2:", ".1:") + "/tree/" + name + "/"


@pytest.fixture
def wide(browser):
    """A window two columns wide that moves without animation."""
    page = browser.new_page(viewport={"width": 1920, "height": 1200}, reduced_motion="reduce")
    yield page
    page.close()


COLUMNS = """(() => {
    const m = document.querySelector("main");
    const cs = getComputedStyle(m);
    const step = parseFloat(cs.columnWidth) + parseFloat(cs.columnGap);
    const h = document.querySelector("header").getBoundingClientRect();
    return {
        on: document.documentElement.classList.contains("columns"),
        pressed: (document.querySelector("span.menus button.columns") || {}).ariaPressed,
        shown: Math.round((m.clientWidth + parseFloat(cs.columnGap)) / step),
        col: m.scrollLeft / step,
        more: m.scrollWidth > m.clientWidth,
        pageScrolls: document.scrollingElement.scrollHeight > innerHeight,
        header: [h.left, h.width],
        column: [m.getBoundingClientRect().left, parseFloat(cs.columnWidth)],
    };
})()"""


# A doc reads in columns on request: the header's columns button turns
# column view on, two columns fill a window 1920 px wide, the rest of the
# doc lies to the right, and the page itself no longer scrolls down. The
# header stands over the leftmost column, at its left edge and width. The
# choice outlives a reload, and a code page with a line over 99 columns
# has the button too.
def test_a_doc_reads_in_columns_on_request(servers, wide):
    url = long_doc(servers("default"), "cols-on")
    wide.goto(url + "README.md", wait_until="load")
    before = wide.evaluate(COLUMNS)
    assert not before["on"] and before["pressed"] == "false" and before["pageScrolls"], before
    # The test servers run without the bug button, so the page gets one
    # where the layout puts it, after main.
    wide.evaluate("""document.querySelector("main").insertAdjacentHTML("afterend", '<p class="bug"><button class="bug">bug</button></p>')""")
    wide.click("span.menus button.columns")
    got = wide.evaluate(COLUMNS)
    assert got["on"] and got["pressed"] == "true", got
    assert got["shown"] == 2 and got["more"] and not got["pageScrolls"], got
    assert got["header"] == pytest.approx(got["column"], abs=ROUNDING), got
    # The columns spread evenly: each side as wide as the gap between
    # them. The bug button stands at the bottom right, under the last
    # column shown.
    spread = wide.evaluate("""(() => {
        const m = document.querySelector("main").getBoundingClientRect();
        const b = document.querySelector("button.bug").getBoundingClientRect();
        return { left: m.left, right: innerWidth - m.right, gap: parseFloat(getComputedStyle(document.querySelector("main")).columnGap),
            bugRight: m.right - b.right, bugBottom: innerHeight - b.bottom };
    })()""")
    assert spread["left"] == pytest.approx(spread["right"], abs=2), spread
    assert spread["left"] == pytest.approx(spread["gap"], abs=2), spread
    assert abs(spread["bugRight"]) <= 2 and 0 <= spread["bugBottom"] < 40, spread
    wide.reload(wait_until="load")
    assert wide.evaluate(COLUMNS)["on"]
    wide.goto(url + "wide.go", wait_until="load")
    assert wide.evaluate("""!!document.querySelector("span.menus button.columns")""")


HEAD_WIDTH = """document.querySelector("header").getBoundingClientRect().width"""

# COLUMN_TOPS is each column's left edge and its first entry's top, with
# the head's right edge and foot, the views row's.
COLUMN_TOPS = """(() => {
    const R = (e) => e.getBoundingClientRect();
    const firsts = new Map();
    for (const li of document.querySelectorAll("ul.listing > li:not(.cmds):not(.head-gap)")) {
        const l = Math.round(R(li).left);
        if (!firsts.has(l)) firsts.set(l, R(li).top);
    }
    const head = R(document.querySelector("ul.listing > li.cmds"));
    return { cols: [...firsts].sort((a, b) => a[0] - b[0]), headRight: R(document.querySelector("header")).right, headBottom: head.bottom,
        mainTop: R(document.querySelector("main")).top + parseFloat(getComputedStyle(document.querySelector("main")).paddingTop) };
})()"""


# A listing reads in columns as ls sets them: each as wide as its widest
# entry, its header and search row heading the first column, as a doc's
# do, at the width they have in one column, and the strip across the
# window. A column under the head starts below it; one past it starts at
# the top. Down walks the entries down a
# column into the next; Right and Left move the highlight to the entry
# beside it in the next column or the one before.
def test_a_listing_reads_in_columns_as_ls_sets_them(servers, wide):
    server = servers("default")
    tree = server.home / "tree" / "cols-ls"
    tree.mkdir()
    for n in range(200):
        (tree / f"file-{n:03}.txt").write_text("x\n")
    (tree / "a-rather-longer-name-than-the-rest.txt").write_text("x\n")
    url = server.origin.replace(".2:", ".1:") + "/tree/cols-ls/"
    wide.goto(url, wait_until="load")
    one = wide.evaluate(HEAD_WIDTH)
    wide.click("span.menus button.columns")
    tops = wide.evaluate(COLUMN_TOPS)
    assert len(tops["cols"]) >= 3 and any(l < tops["headRight"] for l, _ in tops["cols"][1:]) and any(l >= tops["headRight"] for l, _ in tops["cols"][1:]), tops
    for left, top in tops["cols"][1:]:
        if left < tops["headRight"]:
            assert top >= tops["headBottom"] - ROUNDING, tops
        else:
            assert top == pytest.approx(tops["mainTop"], abs=4), tops
    # The gaps let the pointer through to the head's links over them.
    hits = wide.evaluate("""[...document.querySelectorAll("header a, header form button, li.cmds > *")].map((a) => {
        const r = a.getBoundingClientRect();
        return [a.textContent, a.contains(document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2))];
    })""")
    assert hits and all(hit for _, hit in hits), hits
    got = wide.evaluate("""(() => {
        const m = document.querySelector("main");
        const cs = getComputedStyle(m);
        const h = document.querySelector("header").getBoundingClientRect();
        const names = [...document.querySelectorAll("ul.listing li:not(.cmds) a")].map((a) => a.getBoundingClientRect().width);
        return { inMain: !!document.querySelector("main > header"), headerBottom: h.bottom, mainTop: m.getBoundingClientRect().top,
            headerLeft: h.left, searchLeft: document.querySelector("div.search").getBoundingClientRect().left, mainLeft: m.getBoundingClientRect().left,
            headerWidth: h.width, searchWidth: document.querySelector("div.search").getBoundingClientRect().width,
            width: parseFloat(cs.columnWidth), widest: Math.max(...names), strip: m.clientWidth, window: innerWidth,
            pageScrolls: document.scrollingElement.scrollHeight > innerHeight };
    })()""")
    assert got["inMain"], got
    assert got["headerLeft"] == pytest.approx(got["mainLeft"], abs=ROUNDING) and got["searchLeft"] == pytest.approx(got["mainLeft"], abs=ROUNDING), got
    assert got["widest"] <= got["width"] < got["widest"] + 40, got
    assert got["headerWidth"] == pytest.approx(one, abs=ROUNDING) and got["searchWidth"] == pytest.approx(one, abs=ROUNDING), (got, one)
    assert got["strip"] > got["window"] / 2 and not got["pageScrolls"], got
    # The columns pack from the window's left margin, 2em apart, as ls
    # packs them.
    packed = wide.evaluate("""(() => {
        const em = parseFloat(getComputedStyle(document.body).fontSize);
        return { em, gap: parseFloat(getComputedStyle(document.querySelector("main")).columnGap) };
    })()""")
    assert got["mainLeft"] == pytest.approx(packed["em"], abs=ROUNDING) and packed["gap"] == pytest.approx(2 * packed["em"], abs=ROUNDING), (got, packed)
    wide.click("input.search")
    at = lambda: wide.evaluate("""(() => { const r = document.querySelector("a.sel").getBoundingClientRect(); return [r.left, r.top, document.querySelector("a.sel").textContent]; })()""")
    for _ in range(4):
        wide.keyboard.press("ArrowDown")
    left, top, name = at()
    wide.keyboard.press("ArrowRight")
    left2, top2, name2 = at()
    # The header heads the first column, so its rows do not line up with
    # the next column's: the entry beside is the one whose top is
    # nearest, within half a row.
    row = wide.evaluate("""document.querySelector("a.sel").closest("li").getBoundingClientRect().height""")
    assert left2 > left + got["width"] - ROUNDING and top2 == pytest.approx(top, abs=row / 2 + ROUNDING) and name2 != name
    wide.keyboard.press("ArrowLeft")
    assert at()[2] == name
    # From the first column Left goes up, and Right came back to it above.
    with wide.expect_navigation():
        wide.keyboard.press("ArrowLeft")
    assert wide.url == url.removesuffix("cols-ls/"), wide.url
    wide.goto(url, wait_until="load")
    wide.click("input.search")
    # A search's results take the entries' place in the columns, so typing
    # does not turn the view off, as bug report 29 asked: the header stays,
    # the results fill more than one column under and beside it, and each
    # column under the head starts below it. A resize meanwhile lays the
    # columns out again once Escape brings the entries back, as wide as
    # before.
    wide.set_viewport_size({"width": 1920, "height": 700})
    wide.wait_for_timeout(400)
    wide.keyboard.type("file-1")
    wide.wait_for_selector("main > div.found")
    found = wide.evaluate("""(() => {
        const m = document.querySelector("main"), h = document.querySelector("main > header").getBoundingClientRect();
        const rows = [...m.querySelectorAll("div.found li:not(.head-gap)")].map((li) => li.getBoundingClientRect());
        const row = document.querySelector("div.search").getBoundingClientRect();
        return { rows: rows.length, lefts: [...new Set(rows.map((r) => Math.round(r.left)))], head: h.width,
            clear: rows.every((r) => r.left >= h.right || r.top >= row.bottom - 1), listing: m.querySelector(":scope > ul.listing").offsetParent === null,
            pageScrolls: document.scrollingElement.scrollHeight > innerHeight };
    })()""")
    assert found["rows"] >= 30 and len(found["lefts"]) >= 2 and found["clear"] and found["listing"] and not found["pageScrolls"], found
    assert found["head"] == pytest.approx(one, abs=ROUNDING), found
    wide.click("span.menus button.columns")
    assert wide.evaluate("""document.querySelector("main").hidden && !!document.querySelector("body > div.found") && !!document.querySelector("body > header")""")
    wide.click("span.menus button.columns")
    assert wide.evaluate("""!document.querySelector("main").hidden && !!document.querySelector("main > div.found") && !!document.querySelector("main > header")""")
    wide.set_viewport_size({"width": 1800, "height": 1200})
    wide.wait_for_timeout(400)
    wide.set_viewport_size({"width": 1920, "height": 1200})
    wide.wait_for_timeout(400)
    wide.keyboard.press("Escape")
    wide.wait_for_timeout(100)
    assert wide.evaluate("""parseFloat(getComputedStyle(document.querySelector("main")).columnWidth)""") == pytest.approx(got["width"], abs=1)
    assert wide.evaluate("""!document.querySelector("div.found") && !document.querySelector("main.searched") && document.querySelector("main > ul.listing").offsetParent !== null""")
    # The entries keep one type however wide the window is, as bug report
    # 44 asked, and the views row keeps the page's.
    for width, views in ((1100, 0.7 * 33), (1657, 0.7 * 38), (1920, 0.7 * 38), (3840, 0.7 * 38)):
        wide.set_viewport_size({"width": width, "height": 1200})
        wide.wait_for_timeout(400)
        sizes = wide.evaluate("""["li:not(.cmds) a", "li.cmds a"].map((q) => parseFloat(getComputedStyle(document.querySelector("ul.listing " + q)).fontSize))""")
        assert sizes == [pytest.approx(20, abs=0.1), pytest.approx(views, abs=0.1)], (width, sizes)


# A listing of short names takes columns as narrow as its names; the
# views row does not set the width. Its header and tools keep the width
# they have in one column.
def test_a_listing_s_columns_fit_its_names(servers, wide):
    server = servers("default")
    tree = server.home / "tree" / "cols-short"
    tree.mkdir()
    for n in range(200):
        (tree / f"f{n:03}").write_text("x\n")
    wide.goto(server.origin.replace(".2:", ".1:") + "/tree/cols-short/", wait_until="load")
    one = wide.evaluate(HEAD_WIDTH)
    wide.click("span.menus button.columns")
    got = wide.evaluate("""(() => {
        const names = [...document.querySelectorAll("ul.listing li:not(.cmds) a")].map((a) => a.getBoundingClientRect().width);
        const row = document.querySelector("div.search"), tools = row.querySelector("span.menus");
        return { width: parseFloat(getComputedStyle(document.querySelector("main")).columnWidth), widest: Math.max(...names),
            header: document.querySelector("header").getBoundingClientRect().width, search: row.getBoundingClientRect().width,
            em: parseFloat(getComputedStyle(row).fontSize), headerLeft: document.querySelector("header").getBoundingClientRect().left,
            mainLeft: document.querySelector("main").getBoundingClientRect().left, toolsFit: tools.scrollWidth <= tools.clientWidth };
    })()""")
    assert got["widest"] <= got["width"] < got["widest"] + 4, got
    assert got["header"] == pytest.approx(one, abs=ROUNDING) and got["search"] == pytest.approx(one, abs=ROUNDING), (got, one)
    assert got["headerLeft"] == pytest.approx(got["mainLeft"], abs=ROUNDING) and got["toolsFit"], got


# An account's listing opens with the note on its source, which has the
# head's width in column view, however short the repos' names. A case has
# no network to list an account, so a tree's listing takes the note.
def test_an_account_s_note_keeps_the_page_s_width_in_columns(servers, wide):
    server = servers("default")
    tree = server.home / "tree" / "cols-note"
    tree.mkdir()
    for name in ("Gns3", "el_maco"):
        (tree / name).write_text("x\n")
    note = '<p class="own source">2 repos, listed by the GitHub API, https://api.github.com/users/acct/repos?per_page=100 at 12:00.</p>'

    def serve(route):
        answer = route.fetch()
        route.fulfill(response=answer, body=answer.text().replace('<ul class="listing">', note + '\n<ul class="listing">', 1))

    wide.route("**/cols-note/", serve)
    wide.goto(server.origin.replace(".2:", ".1:") + "/tree/cols-note/", wait_until="load")
    wide.click("span.menus button.columns")
    got = wide.evaluate("""(() => {
        const R = (e) => e.getBoundingClientRect();
        const notes = [...document.querySelectorAll("main > p.source")].map(R);
        return { widths: notes.map((r) => r.width), foot: Math.max(...notes.map((r) => r.bottom)), top: Math.min(...notes.map((r) => r.top)),
            search: R(document.querySelector("div.search")).bottom, header: R(document.querySelector("header")).width,
            entry: R(document.querySelector("ul.listing li")).top };
    })()""")
    assert got["widths"] and all(w == pytest.approx(got["header"], abs=ROUNDING) for w in got["widths"]), got
    assert got["search"] <= got["top"] and got["foot"] <= got["entry"], got


# A code page whose lines all fit 99 columns reads in columns as a doc
# does: the header heads the first column, two columns fill a window 1920
# px wide, and a line's address puts its column first.
def test_a_code_page_that_fits_reads_in_columns(servers, wide):
    server = servers("default")
    tree = server.home / "tree" / "cols-code"
    tree.mkdir()
    (tree / "long.go").write_text("package main\n\n" + "".join(f"// line {n} of a file long enough for several columns\n" for n in range(600)))
    url = server.origin.replace(".2:", ".1:") + "/tree/cols-code/"
    wide.goto(url + "long.go", wait_until="load")
    wide.click("span.menus button.columns")
    got = wide.evaluate(COLUMNS)
    assert got["on"] and got["shown"] == 2 and got["more"] and not got["pageScrolls"], got
    assert wide.evaluate("""!!document.querySelector("main > header")""")
    # A line's number hangs left of its column, and its padding brings
    # the text back to the column's edge. At 1280 px the hang is wider
    # than half the gap, so a line counted by its box lands a column off.
    for width in (1920, 1280):
        wide.set_viewport_size({"width": width, "height": 1200})
        # From another page, so the address loads and the view is not
        # merely resized.
        wide.goto("about:blank")
        wide.goto(url + "long.go#L400", wait_until="load")
        wide.wait_for_timeout(300)
        col = wide.evaluate("""(() => {
            const m = document.querySelector("main"), l = document.getElementById("L400");
            const step = parseFloat(getComputedStyle(m).columnWidth) + parseFloat(getComputedStyle(m).columnGap);
            const text = l.getBoundingClientRect().left + parseFloat(getComputedStyle(l).paddingLeft);
            return [Math.floor((text - m.getBoundingClientRect().left + 1) / step), m.scrollLeft,
                parseFloat(getComputedStyle(l).paddingLeft) > parseFloat(getComputedStyle(m).columnGap) / 2];
        })()""")
        assert col[0] == 0 and col[1] > 0, (width, col)
        assert col[2] or width != 1280, col
    # A resize keeps the line first in view in the first column, though
    # the columns then hold more lines.
    column = """((id) => {
        const m = document.querySelector("main"), step = parseFloat(getComputedStyle(m).columnWidth) + parseFloat(getComputedStyle(m).columnGap);
        const of = (l) => Math.floor((l.getBoundingClientRect().left + parseFloat(getComputedStyle(l).paddingLeft) - m.getBoundingClientRect().left + 1) / step);
        const l = id ? document.getElementById(id) : [...m.querySelectorAll("pre code > span")].find((l) => of(l) >= 0);
        return [l.id, of(l)];
    })"""
    wide.set_viewport_size({"width": 1920, "height": 1200})
    wide.goto("about:blank")
    wide.goto(url + "long.go#L400", wait_until="load")
    wide.wait_for_timeout(300)
    line, at = wide.evaluate(column, "")
    assert at == 0, (line, at)
    wide.set_viewport_size({"width": 1280, "height": 1200})
    wide.wait_for_timeout(500)
    assert wide.evaluate(column, line) == [line, 0]


# A tree page reads in columns too, as bug report 12 asked: the columns
# button is there, the tree flows into a second column, and opening a
# fold leaves its summary where it stood, its rows flowing on below it.
def test_a_tree_page_reads_in_columns(servers, wide):
    server = servers("default")
    tree = server.home / "tree" / "cols-tree"
    tree.mkdir()
    (tree / "many.go").write_text("package main\n\n" + "".join(f"func f{n}() {{\n\treturn\n}}\n\n" for n in range(120)))
    wide.goto(server.origin.replace(".2:", ".1:") + "/tree/cols-tree/many.go?tree", wait_until="load")
    wide.click("span.menus button.columns")
    got = wide.evaluate(COLUMNS)
    assert got["on"] and got["shown"] == 2 and got["more"] and not got["pageScrolls"], got
    summary = """(() => {
        const s = [...document.querySelectorAll("div.syntax summary")].find((s) => s.textContent.includes("func f5()"));
        const r = s.getBoundingClientRect();
        return { at: [Math.round(r.left), Math.round(r.top)], open: s.parentNode.open };
    })()"""
    before = wide.evaluate(summary)
    wide.evaluate("""[...document.querySelectorAll("div.syntax summary")].find((s) => s.textContent.includes("func f5()")).click()""")
    wide.wait_for_timeout(300)
    after = wide.evaluate(summary)
    assert not before["open"] and after["open"] and after["at"] == before["at"], (before, after)


# A code page's line of 99 columns stays on one row in column view, also
# where the code's type stops shrinking, eg in a window 1280 px wide.
def test_a_code_line_that_fits_does_not_wrap_in_columns(servers, wide):
    server = servers("default")
    tree = server.home / "tree" / "cols-wrap"
    tree.mkdir()
    (tree / "long.go").write_text("".join(f"// {n:04} " + "x" * 91 + "\n" for n in range(600)))
    wide.set_viewport_size({"width": 1280, "height": 900})
    wide.goto(server.origin.replace(".2:", ".1:") + "/tree/cols-wrap/long.go", wait_until="load")
    wide.click("span.menus button.columns")
    rows = wide.evaluate("""(() => {
        const l = document.getElementById("L1");
        return l.getClientRects().length > 1 ? 2 : Math.round(l.getBoundingClientRect().height / parseFloat(getComputedStyle(l).lineHeight));
    })()""")
    assert rows == 1, rows


# A code page with longer lines reads in columns as wide as its longest
# line, at the type a page whose lines fit 99 columns takes, never
# smaller. In a window too narrow for two such columns it keeps one
# column, as without the view, and takes two again once the window is
# wide enough. Its head keeps the width a page whose lines fit 99 columns
# gives it. Bug 13 found a file of 144 cells set at 13.6px in a window
# 2160 px wide, where a file of 104 cells takes 17.9px. A short file that
# fills one column at the view's type reads as without the view, at its
# own size, which bugs 23 and 7 found it did not.
def test_a_code_page_s_columns_are_as_wide_as_its_longest_line(servers, wide):
    server = servers("default")
    tree = server.home / "tree" / "cols-longest"
    tree.mkdir()
    (tree / "mid.go").write_text("".join(f"// {n:04} " + "x" * 93 + "\n" for n in range(600)))
    (tree / "long.go").write_text("".join(f"// {n:04} " + "x" * 131 + "\n" for n in range(600)))
    (tree / "fit.go").write_text("".join(f"// {n:04} " + "x" * 91 + "\n" for n in range(600)))
    (tree / "short.go").write_text("".join(f"// {n:04} " + "x" * 191 + "\n" for n in range(29)))
    url = server.origin.replace(".2:", ".1:") + "/tree/cols-longest/"
    state = """(() => {
        const l = document.getElementById("L1"), pre = document.querySelector("div.code pre");
        return { cols: document.body.classList.contains("cols"), shown: document.querySelector("main > header") !== null,
            rows: l.getClientRects().length, size: parseFloat(getComputedStyle(pre).fontSize) };
    })()"""
    wide.goto(url + "long.go", wait_until="load")
    own = wide.evaluate(state)["size"]
    wide.click("span.menus button.columns")
    wide.goto(url + "fit.go", wait_until="load")
    got = wide.evaluate(COLUMNS)
    assert got["on"] and got["shown"] == 2, got
    view = wide.evaluate(state)["size"]
    head = """["header", "div.search", "div.view", "details.latest"].map((q) => document.querySelector(q)).filter(Boolean).map((e) => e.getBoundingClientRect().width)"""
    fit_head = wide.evaluate(head)
    wide.goto(url + "mid.go", wait_until="load")
    got = wide.evaluate(COLUMNS)
    assert got["on"] and got["shown"] == 2, got
    got = wide.evaluate(state)
    assert got["cols"] and got["shown"] and got["rows"] == 1 and got["size"] == pytest.approx(view, abs=0.01), (view, got)
    assert wide.evaluate(head) == pytest.approx(fit_head, abs=ROUNDING), fit_head
    assert wide.evaluate("""parseFloat(getComputedStyle(document.querySelector("main")).columnWidth)""") > fit_head[0] + 10, fit_head
    wide.goto(url + "long.go", wait_until="load")
    got = wide.evaluate(state)
    assert not got["cols"] and not got["shown"] and got["size"] == pytest.approx(own, abs=0.01), (own, got)
    wide.goto(url + "short.go", wait_until="load")
    got = wide.evaluate(state)
    assert not got["cols"] and got["size"] > view + 1, (view, got)
    wide.goto(url + "mid.go", wait_until="load")
    wide.set_viewport_size({"width": 1280, "height": 1200})
    wide.wait_for_timeout(300)
    got = wide.evaluate(state)
    assert not got["cols"] and not got["shown"], got
    wide.set_viewport_size({"width": 1920, "height": 1200})
    wide.wait_for_timeout(300)
    got = wide.evaluate(state)
    assert got["cols"] and got["shown"] and got["rows"] == 1, got


# A doc or code page that shows whole in one column at the page's own
# type keeps that type in column view; one that needs more columns takes
# the view's smaller type, also once a resize leaves it too little room.
# Bug 25 found a code file of 57 lines and 121 cells set at 13px in a
# window 1584 px wide, where it shows whole at its own 21px. Since bug 13
# a file of 121 cells never takes the view's type in that window, so the
# test's file holds 104 cells.
def test_a_page_whole_in_one_column_keeps_its_type(servers, wide):
    server = servers("default")
    url = long_doc(server, "cols-own")
    tree = server.home / "tree" / "cols-own"
    (tree / "short.go").write_text("".join(f"// {n:04} " + "x" * 91 + "\n" for n in range(57)))
    (tree / "SHORT.md").write_text("# Short\n\nA doc of one paragraph.\n")
    size = """(() => parseFloat(getComputedStyle(document.querySelector("div.code pre") || document.body).fontSize))()"""
    wide.set_viewport_size({"width": 1584, "height": 2000})
    own = {}
    for name in ("short.go", "SHORT.md", "README.md"):
        wide.goto(url + name, wait_until="load")
        own[name] = wide.evaluate(size)
    wide.click("span.menus button.columns")
    assert wide.evaluate(COLUMNS)["on"]
    got = {}
    for name in ("short.go", "SHORT.md", "README.md"):
        wide.goto(url + name, wait_until="load")
        got[name] = wide.evaluate(size)
    assert got["short.go"] == pytest.approx(own["short.go"], abs=0.01), (own, got)
    assert got["SHORT.md"] == pytest.approx(own["SHORT.md"], abs=0.01), (own, got)
    assert got["README.md"] < own["README.md"] - 1, (own, got)
    wide.goto(url + "short.go", wait_until="load")
    wide.set_viewport_size({"width": 1584, "height": 800})
    wide.wait_for_timeout(300)
    assert wide.evaluate(size) < own["short.go"] - 1
    wide.set_viewport_size({"width": 1584, "height": 2000})
    wide.wait_for_timeout(300)
    assert wide.evaluate(size) == pytest.approx(own["short.go"], abs=0.01)


# In column view a page that fills only one column at the view's smaller
# type keeps its own type, so a wider window never sets it smaller. Bug 7
# found a code file of 32 lines and 140 cells at 11px in a window 1040 px
# wide, 12.6px at 1528 px and its own 21px from 1680 px, where without
# the view it reads at 17px to 21px.
def test_a_page_that_fills_one_column_never_shrinks_as_the_window_widens(servers, wide):
    server = servers("default")
    tree = server.home / "tree" / "cols-grow"
    tree.mkdir()
    (tree / "short.go").write_text("".join(f"// {n:04} " + "x" * 132 + "\n" for n in range(32)))
    url = server.origin.replace(".2:", ".1:") + "/tree/cols-grow/short.go"
    size = """parseFloat(getComputedStyle(document.querySelector("div.code pre")).fontSize)"""
    widths = range(1000, 2001, 100)
    wide.goto(url, wait_until="load")
    own = {}
    for w in widths:
        wide.set_viewport_size({"width": w, "height": 1200})
        wide.wait_for_timeout(200)
        own[w] = wide.evaluate(size)
    wide.click("span.menus button.columns")
    assert wide.evaluate(COLUMNS)["on"]
    got = {}
    for w in widths:
        wide.set_viewport_size({"width": w, "height": 1200})
        wide.wait_for_timeout(200)
        got[w] = wide.evaluate(size)
    assert all(got[w] == pytest.approx(own[w], abs=0.01) for w in widths), (own, got)


# Column view moves by whole columns: Down a column, Space a window of
# them, Shift+Space and PageUp back, a turn of the wheel a column, End to
# the last.
def test_column_view_moves_by_whole_columns(servers, wide):
    url = long_doc(servers("default"), "cols-keys")
    wide.goto(url + "README.md", wait_until="load")
    wide.click("span.menus button.columns")
    wide.click("input.search")
    col = lambda: wide.evaluate(COLUMNS)["col"]
    wide.keyboard.press("ArrowDown")
    assert col() == pytest.approx(1, abs=0.01)
    wide.keyboard.press("Space")
    assert col() == pytest.approx(3, abs=0.01)
    wide.keyboard.press("Shift+Space")
    assert col() == pytest.approx(1, abs=0.01)
    wide.keyboard.press("PageDown")
    assert col() == pytest.approx(3, abs=0.01)
    wide.keyboard.press("PageUp")
    assert col() == pytest.approx(1, abs=0.01)
    # Left and Right move a column while the box is empty, and the caret
    # once it holds a query.
    wide.keyboard.press("ArrowRight")
    assert col() == pytest.approx(2, abs=0.01)
    wide.keyboard.press("ArrowLeft")
    assert col() == pytest.approx(1, abs=0.01)
    wide.keyboard.type("ab")
    wide.keyboard.press("ArrowLeft")
    assert wide.evaluate("document.querySelector('input.search').selectionStart") == 1
    wide.keyboard.press("Escape")
    wide.mouse.move(900, 600)
    wide.mouse.wheel(0, 100)
    wide.wait_for_timeout(300)
    assert col() == pytest.approx(2, abs=0.01)
    wide.mouse.wheel(0, -100)
    wide.wait_for_timeout(300)
    assert col() == pytest.approx(1, abs=0.01)
    # End stays with the box's caret; outside the box it goes to the last.
    wide.keyboard.press("End")
    assert col() == pytest.approx(1, abs=0.01)
    wide.evaluate("document.activeElement.blur()")
    wide.keyboard.press("End")
    left = wide.evaluate("""(() => { const m = document.querySelector("main"); return m.scrollWidth - m.clientWidth - m.scrollLeft; })()""")
    assert abs(left) <= ROUNDING, left


# A link to a heading puts the heading's column first, on load and later.
def test_a_jump_puts_its_column_first(servers, wide):
    url = long_doc(servers("default"), "cols-jump")
    wide.goto(url + "README.md", wait_until="load")
    wide.click("span.menus button.columns")
    at = """((id) => document.getElementById(id).getBoundingClientRect().left - document.querySelector("main").getBoundingClientRect().left)"""
    wide.goto(url + "README.md#section-9", wait_until="load")
    wide.wait_for_timeout(300)
    assert abs(wide.evaluate(at, "section-9")) <= ROUNDING
    assert wide.evaluate(COLUMNS)["col"] > 1
    wide.evaluate("""location.hash = "section-4" """)
    wide.wait_for_timeout(300)
    assert abs(wide.evaluate(at, "section-4")) <= ROUNDING


# Going back to a page read in columns puts the reader's place back, from
# another page and from a jump within the page, and so does a reload. The
# browser itself keeps only the window's scroll, as bug report 38 found.
def test_back_returns_to_the_place_in_columns(servers, wide):
    url = long_doc(servers("default"), "cols-back")
    wide.goto(url + "README.md", wait_until="load")
    wide.click("span.menus button.columns")
    col = lambda: round(wide.evaluate(COLUMNS)["col"], 2)
    wide.click("input.search")
    wide.keyboard.press("Space")
    wide.wait_for_timeout(300)
    at = col()
    assert at >= 2, at
    wide.goto(url + "main.go", wait_until="load")
    wide.go_back(wait_until="load")
    wide.wait_for_timeout(300)
    assert col() == at
    wide.reload(wait_until="load")
    wide.wait_for_timeout(300)
    assert col() == at
    wide.evaluate("""location.hash = "section-9" """)
    wide.wait_for_timeout(300)
    there = col()
    assert there > at, (there, at)
    wide.go_back()
    wide.wait_for_timeout(300)
    assert col() == at
    wide.go_forward()
    wide.wait_for_timeout(300)
    assert col() == there
    # A fresh visit starts at the first column.
    wide.goto(url + "README.md", wait_until="load")
    wide.wait_for_timeout(300)
    assert col() == 0


# Where one column alone fits the window, column view is the page itself:
# it scrolls down at the page's own type, and the button still says the
# view is on. Bug report 39 found a doc that filled one column at the
# view's type kept its own, too wide for two columns, and scrolled
# sideways one column at a time.
def test_one_column_scrolls_as_without_the_view(servers, wide):
    url = long_doc(servers("default"), "cols-one")
    state = """(() => {
        const m = document.querySelector("main"), b = document.body;
        return { sideways: m.scrollWidth > m.clientWidth + 1, down: document.scrollingElement.scrollHeight > innerHeight,
            size: getComputedStyle(b).fontSize, head: !!document.querySelector("main > header"), h: Math.round(m.getBoundingClientRect().height) };
    })()"""
    pressed = """document.querySelector("span.menus button.columns").ariaPressed"""
    # 1920 by 2443 is the report's window; six paragraphs of the doc
    # fill less than one column of it at the view's type. A narrow window fits one
    # column whatever the type.
    tree = servers("default").home / "tree" / "cols-one"
    short = (tree / "README.md").read_text().split("## Section 3")[0].rsplit("\n\n", 3)[0] + "\n"
    (tree / "two.md").write_text(short)
    for name, width, height in (("two.md", 1920, 2443), ("README.md", 900, 1000)):
        wide.set_viewport_size({"width": width, "height": height})
        wide.goto(url + name, wait_until="load")
        plain = wide.evaluate(state)
        assert plain["down"], (name, plain)
        wide.click("span.menus button.columns")
        assert wide.evaluate(pressed) == "true"
        assert wide.evaluate(state) == plain, name
        wide.reload(wait_until="load")
        assert wide.evaluate(state) == plain, name
        wide.click("span.menus button.columns")
        assert wide.evaluate(pressed) == "false"
    # A window that gains room for two columns takes the view, and one
    # that loses it goes back to the page, at the reader's place.
    wide.click("span.menus button.columns")
    wide.evaluate("""document.getElementById("section-6").scrollIntoView()""")
    wide.set_viewport_size({"width": 1920, "height": 1000})
    wide.wait_for_timeout(400)
    got = wide.evaluate(COLUMNS)
    assert got["shown"] == 2 and got["col"] > 1 and not got["pageScrolls"], got
    wide.set_viewport_size({"width": 900, "height": 1000})
    wide.wait_for_timeout(400)
    got = wide.evaluate(state)
    assert got["down"] and not got["sideways"] and not got["head"], got
    assert wide.evaluate("scrollY") > 1000


# Turning column view on or off keeps the reader's place. Off, the block
# first in view in the columns is first in view on the page; on, the
# block first in view on the page is in the first column. The header does not follow the page down,
# so from the middle of a page the palette turns the view on; a click
# would scroll the page to the header first.
def test_column_view_keeps_the_place(servers, wide):
    url = long_doc(servers("default"), "cols-place")
    wide.goto(url + "README.md", wait_until="load")
    wide.click("span.menus button.columns")
    wide.click("input.search")
    wide.keyboard.press("Space")
    wide.keyboard.press("Space")
    # The first of the doc's blocks in view: the header and stamp, which
    # head the first column, are not the doc's.
    first = """(() => {
        const m = document.querySelector("main");
        const left = m.getBoundingClientRect().left;
        const row = document.querySelector("div.search").getBoundingClientRect().bottom;
        const on = document.documentElement.classList.contains("columns");
        const blocks = [...m.children].filter((el) => !el.matches("header, p.built"));
        return blocks.findIndex((el) => on ? el.getBoundingClientRect().left >= left - 1 : el.getBoundingClientRect().bottom > row);
    })()"""
    shown = wide.evaluate(first)
    assert shown > 10, shown
    # The header has scrolled away with the first column, so the view is
    # turned off and on through the command list. Opening it can scroll
    # the page, so the place is taken after.
    wide.keyboard.type(":columns")
    wide.keyboard.press("Enter")
    assert not wide.evaluate(COLUMNS)["on"]
    assert wide.evaluate(first) == shown
    wide.keyboard.type(":columns")
    shown = wide.evaluate(first)
    wide.keyboard.press("Enter")
    assert wide.evaluate(COLUMNS)["on"]
    into = wide.evaluate(
        """((i) => {
            const m = document.querySelector("main");
            const cs = getComputedStyle(m);
            const el = [...m.children].filter((el) => !el.matches("header, p.built"))[i];
            return (el.getBoundingClientRect().left - m.getBoundingClientRect().left) / (parseFloat(cs.columnWidth) + parseFloat(cs.columnGap));
        })""",
        shown,
    )
    assert -0.01 < into < 1, into


# In column view the text holds together where a column ends: a
# paragraph up to a third of a column high is never broken, a heading
# stands with the start of the text it heads, at least three lines of it
# when it breaks, and a longer paragraph keeps two lines on either side
# of a break. HELD counts each fault. Chromium keeps widows and orphans
# itself, and Firefox 153 does not, so a test can turn them off and hide
# that from the script, which then does it.
PARAS = """[...document.querySelectorAll("main p")].filter((p) => !p.closest("header, div.found") && !p.matches("p.built, p.unfound"))"""
HELD = f"""(() => {{
    const m = document.querySelector("main");
    const third = m.clientHeight / 3;
    const pieces = (el) => [...el.getClientRects()].filter((r) => r.height >= 1);
    const lh = (el) => parseFloat(getComputedStyle(el).lineHeight) || parseFloat(getComputedStyle(el).fontSize) * 1.2;
    const total = (ps) => ps.reduce((a, r) => a + r.height, 0);
    const out = {{ short: [], parted: [], lone: [] }};
    const paras = {PARAS};
    // A cut paragraph counts as one: its head and tail together.
    for (const p of paras) {{
        if (p.matches(".cut-tail")) continue;
        const ps = p.matches(".cut-head") ? [...pieces(p), ...pieces(p.nextElementSibling)] : pieces(p);
        if (ps.length < 2) continue;
        if (total(ps) <= third) out.short.push(p.textContent.slice(0, 20));
        const cols = [...new Set(ps.map((r) => Math.round(r.left)))];
        const inCol = (x) => ps.filter((r) => Math.round(r.left) === x).reduce((a, r) => a + r.height, 0);
        if (inCol(cols[0]) < lh(p) * 1.5 || inCol(cols[cols.length - 1]) < lh(p) * 1.5) out.lone.push(p.textContent.slice(0, 20));
    }}
    // A heading is an h1 to h6 or a paragraph that is all bold.
    const heading = (el) => /^H[1-6]$/.test(el.tagName) || (el.tagName === "P" && el.children.length === 1
        && el.firstElementChild.matches("strong, b") && el.textContent.trim() === el.firstElementChild.textContent.trim());
    for (const h of [...m.children].filter(heading)) {{
        let n = h.nextElementSibling;
        while (n && n.matches("div.keep-gap")) n = n.nextElementSibling;
        if (!n || heading(n)) continue;
        const ps = pieces(n), r = h.getBoundingClientRect();
        if (!ps.length) continue;
        const parted = Math.abs(ps[0].left - r.left) > 1;
        const few = ps.length > 1 && ps[0].height < Math.min(total(ps), 3 * lh(n)) - 1;
        if (parted || few) out.parted.push(h.textContent);
    }}
    return out;
}})()"""
TEXT = f"""{PARAS}.map((p) => p.textContent).join("").replace(/\\s+/g, "")"""
NONE_HELD = {"short": [], "parted": [], "lone": []}


def mixed_doc(server, name):
    """A doc of 12 sections whose paragraphs run from two lines to two
    columns, and its URL."""
    tree = server.home / "tree" / name
    tree.mkdir()
    words = "the reader walks a tree of docs and code while git keeps its history beside the files".split()
    parts = ["# Mixed", ""]
    for n in range(1, 13):
        parts += [f"## Section {n}", ""]
        for p, size in enumerate((20 + 7 * n, 90, 400 + 13 * n, 40)):
            parts += [" ".join(words[(n + p + i) % len(words)] for i in range(size)) + ".", ""]
        # A note's bold paragraph standing as a heading over a list.
        parts += ["**Pending / next.**"] + [f"- {' '.join(words[(n + i) % len(words)] for i in range(12 + n))}" for _ in range(1 + n % 4)] + [""]
    (tree / "README.md").write_text("\n".join(parts))
    return server.origin.replace(".2:", ".1:") + "/tree/" + name + "/"


def held_through_heights(page, whole):
    """Lays the columns out at 11 window heights, each of which runs the
    script again, and checks the text holds at each; returns how many
    blocks the script moved or cut."""
    fixed = 0
    for height in range(700, 1201, 50):
        page.set_viewport_size({"width": 1920, "height": height})
        # The text is held again once the size has rested for 200 ms.
        page.wait_for_timeout(300)
        assert page.evaluate(HELD) == NONE_HELD, height
        assert page.evaluate(TEXT) == whole, height
        fixed += page.evaluate("""document.querySelectorAll("main :is(.cut-tail, .keep-whole, .keep-gap)").length""")
    return fixed


def test_column_view_holds_text_together(servers, wide):
    url = mixed_doc(servers("default"), "cols-held")
    wide.goto(url + "README.md", wait_until="load")
    whole = wide.evaluate(TEXT)
    wide.click("span.menus button.columns")
    assert held_through_heights(wide, whole) > 0


def test_column_view_holds_text_together_without_the_browsers_widows(servers, wide):
    url = mixed_doc(servers("default"), "cols-widows")
    wide.add_init_script("""(() => {
        const supports = CSS.supports.bind(CSS);
        CSS.supports = (...a) => a[0] !== "widows" && supports(...a);
    })()""")
    wide.goto(url + "README.md", wait_until="load")
    wide.add_style_tag(content="main :is(p, h1, h2, h3) { widows: 1 !important; orphans: 1 !important; break-after: auto !important; }")
    whole = wide.evaluate(TEXT)
    count = wide.evaluate(f"{PARAS}.length")
    wide.click("span.menus button.columns")
    assert held_through_heights(wide, whole) > 0
    assert wide.evaluate("""document.querySelectorAll("main p.cut-tail").length""") >= 0
    wide.click("span.menus button.columns")
    assert wide.evaluate("""document.querySelectorAll("main :is(.cut-tail, .cut-head, .keep-whole, .keep-gap), main [class='']").length""") == 0
    assert wide.evaluate(f"{PARAS}.length") == count
    assert wide.evaluate(TEXT) == whole


# A print from column view gets the page: the header above the search
# row, and the doc as it came, with no gap the script set to fill a
# column's foot and no paragraph cut in two. Back on screen the header
# heads the first column again and the text is held again.
def test_a_print_from_column_view_gets_the_page(servers, wide):
    url = mixed_doc(servers("default"), "cols-print")
    wide.add_init_script("""(() => {
        const supports = CSS.supports.bind(CSS);
        CSS.supports = (...a) => a[0] !== "widows" && supports(...a);
    })()""")
    wide.goto(url + "README.md", wait_until="load")
    wide.add_style_tag(content="main :is(p, h1, h2, h3) { widows: 1 !important; orphans: 1 !important; break-after: auto !important; }")
    count = wide.evaluate(f"{PARAS}.length")
    wide.click("span.menus button.columns")
    wide.wait_for_timeout(300)
    held = """document.querySelectorAll("main :is(.cut-tail, .cut-head, .keep-whole, .keep-gap)").length"""
    order = """(() => {
        const h = document.querySelector("header"), s = document.querySelector("div.search");
        return { inMain: !!h.closest("main"), aboveSearch: h.getBoundingClientRect().bottom <= s.getBoundingClientRect().top };
    })()"""
    assert wide.evaluate(held) > 0
    wide.evaluate("""dispatchEvent(new Event("beforeprint"))""")
    wide.emulate_media(media="print")
    assert wide.evaluate(held) == 0
    assert wide.evaluate(f"{PARAS}.length") == count
    assert wide.evaluate(order) == {"inMain": False, "aboveSearch": True}
    wide.emulate_media(media="screen")
    wide.evaluate("""dispatchEvent(new Event("afterprint"))""")
    assert wide.evaluate(order)["inMain"]
    assert wide.evaluate(held) > 0
    assert wide.evaluate(HELD) == NONE_HELD


# A search in column view keeps its results in the columns, so the page
# still does not scroll down, and Escape brings the doc back.
def test_a_search_in_column_view_stays_in_the_columns(servers, wide):
    url = long_doc(servers("default"), "cols-search")
    wide.goto(url + "README.md", wait_until="load")
    wide.click("span.menus button.columns")
    wide.click("input.search")
    wide.keyboard.type("history")
    wide.wait_for_selector("main div.found", state="attached")
    assert not wide.evaluate(COLUMNS)["pageScrolls"]
    wide.keyboard.press("Escape")
    assert wide.evaluate("""!document.querySelector("div.found") && !document.querySelector("main [hidden]")""")


# The palette offers columns on a doc, and Enter turns the view on.
def test_the_palette_turns_columns_on(servers, wide):
    url = long_doc(servers("default"), "cols-palette")
    wide.goto(url + "README.md", wait_until="load")
    wide.click("input.search")
    wide.keyboard.type(":col")
    assert palette(wide)["sel"] == "columns", palette(wide)
    wide.keyboard.press("Enter")
    assert wide.evaluate(COLUMNS)["on"]


# Column view moves the header into main; leet mode hides it there too,
# crumbs and Delete lock with it. The build stamp of --debug and the bug
# button stay.
def test_leet_mode_hides_the_header_in_column_view(servers, wide):
    url = long_doc(servers("default"), "cols-leet")
    wide.goto(url + "README.md", wait_until="load")
    wide.evaluate("""localStorage.setItem("columns", "on"); localStorage.setItem("mode", "leet")""")
    wide.reload(wait_until="load")
    assert wide.evaluate(COLUMNS)["on"]
    got = wide.evaluate(
        """[...document.querySelectorAll("header, header nav a, header form button")]
            .map((el) => [el.localName, !!el.closest("main"), el.offsetParent !== null])"""
    )
    assert got and all(not shown for _, _, shown in got), got
    assert any(inside for _, inside, _ in got), got
    # The test servers run without --debug, so the stamp is put in place
    # as column view would place it.
    shown = wide.evaluate(
        """(() => {
            const p = document.createElement("p");
            p.className = "built";
            p.textContent = "built";
            document.querySelector("main").prepend(p);
            return p.offsetParent !== null;
        })()"""
    )
    assert shown
    # They run with --no-bug too, so the bug button is put in place.
    assert wide.evaluate(
        """(() => {
            const p = document.createElement("p");
            p.className = "bug";
            p.innerHTML = '<button class="bug">bug</button>';
            document.body.append(p);
            return p.firstChild.offsetParent !== null;
        })()"""
    )


# A version's top line stays one line beside its commit link, and no
# link leads to current outside the menu, however long the subject and narrow the window: not justified,
# and the subject cut with an ellipsis, so no gap opens after the marker.
def test_a_version_s_top_line_stays_one_line(browser, tmp_path):
    server = harness.start("default", tmp_path)
    try:
        repo = tmp_path / "tree"
        harness.git(repo, "init", "-q")
        (repo / "a.md").write_text("# A\n\none\n")
        harness.git(repo, "add", ".")
        harness.git(repo, "commit", "-q", "-m", "A subject long enough to need more than the width a phone gives the line")
        first = harness.git(repo, "rev-parse", "--short", "HEAD")
        (repo / "a.md").write_text("# A\n\ntwo\n")
        harness.git(repo, "commit", "-qam", "Second")
        page = browser.new_page(viewport={"width": 420, "height": 600})
        page.goto(server.origin.replace(".2:", ".1:") + f"/tree@{first}/a.md", wait_until="load")
        got = page.evaluate("""(() => {
            const s = document.querySelector("details.latest > summary");
            const links = [...document.querySelectorAll("a.now")].map((a) => a.getBoundingClientRect());
            const words = [...document.querySelectorAll("a.now")].map((a) => a.textContent);
            const r = s.getBoundingClientRect();
            return { align: getComputedStyle(s).textAlign, height: r.height, line: parseFloat(getComputedStyle(s).lineHeight) || r.height,
                right: r.right, linksLeft: Math.min(...links.map((l) => l.left)), linksTop: Math.min(...links.map((l) => l.top)), top: r.top,
                cut: s.scrollWidth > s.clientWidth, words };
        })()""")
        page.close()
    finally:
        server.stop()
    assert got["align"] == "left" and got["cut"] and got["words"] == ["commit"], got
    assert got["height"] < 2 * got["line"], got
    assert got["right"] <= got["linksLeft"] + ROUNDING and abs(got["linksTop"] - got["top"]) < got["height"], got


# A bug report carries the tab's last steps, oldest first: loads, clicks
# and addresses set in place. The test servers run with --no-bug, so the
# button is put in each page and the report is caught before it is sent.
def test_a_bug_report_carries_the_tab_s_steps(servers, page):
    root = long_doc(servers("default"), "trail")
    button = '<p class="bug"><button class="bug" data-post="/bug-caught">report bug</button></p></body>'
    sent = []

    def serve(route):
        if route.request.url.endswith("/bug-caught"):
            sent.append(urllib.parse.parse_qs(route.request.post_data))
            return route.fulfill(status=200, body="7")
        if route.request.resource_type != "document":
            return route.continue_()
        answer = route.fetch()
        return route.fulfill(response=answer, body=answer.text().replace("</body>", button))

    page.route("**/*", serve)
    page.goto(root, wait_until="load")
    page.evaluate("""for (const q of ["a", "ab", "abc"]) history.replaceState(null, "", "?q=" + q)""")
    page.evaluate("""history.replaceState(null, "", location.pathname)""")
    page.click("main a[href$='README.md']")
    page.wait_for_url("**/README.md")
    page.wait_for_load_state("load")
    page.go_back(wait_until="load")
    page.click("button.bug")
    page.wait_for_selector("p.bug input")
    steps = [s.split(" ", 1)[1] for s in sent[0]["step"]]
    assert steps[0] == f"load {root} navigate", steps
    # Four address changes in a row leave one, and the bug button's own
    # click is no step.
    assert steps[1] == f"address {root}", steps
    assert steps[2].startswith("click a ") and steps[2].endswith("README.md"), steps
    assert steps[3] == f"load {root}README.md navigate", steps
    assert steps[4] in (f"load {root} back_forward", f"load {root} kept"), steps
    assert len(steps) == 5, steps
    # The trail keeps 20 steps at most.
    page.evaluate("for (let i = 0; i < 25; i++) document.querySelector('main').click()")
    with page.expect_request(lambda r: r.url.endswith("/bug-caught") and "step=" in r.post_data):
        page.click("button.bug")
    page.wait_for_selector("p.bug input")
    assert [len(form["step"]) for form in sent if "step" in form] == [5, 20], sent


# In column view a table stays in its column, as bug report 32 asked: one
# too wide for it takes a smaller type, and one too wide at 11px breaks
# its words. Out of column view both come back as they were.
def test_a_wide_table_stays_in_its_column(servers, wide):
    server = servers("default")
    url = long_doc(server, "cols-table")
    row = lambda cells: "| " + " | ".join(cells) + " |\n"
    table = lambda cells: row(cells) + row(["---"] * len(cells)) + row(cells) * 3
    doc = server.home / "tree" / "cols-table" / "README.md"
    doc.write_text("# Tables\n\n" + table(["one", "two"]) + "\n" + table(["fourteen-chars"] * 9) + "\n" + table(["x" * 60] * 6) + "\n" + doc.read_text())
    measure = """[...document.querySelectorAll("main table")].map((t) => [(t.getClientRects()[0] || { width: 0 }).width, parseFloat(getComputedStyle(document.querySelector("main")).columnWidth), parseFloat(getComputedStyle(t).fontSize), t.outerHTML.split(">")[0]])"""
    wide.goto(url + "README.md", wait_until="load")
    before = wide.evaluate(measure)
    wide.click("span.menus button.columns")
    got = wide.evaluate(measure)
    assert all(w <= col + ROUNDING for w, col, _, _ in got), got
    assert got[0][3] == "<table" and 11 < got[1][2] < got[0][2] and got[2][2] == 11, got
    wide.keyboard.type("fourteen")
    wide.wait_for_selector("main > div.found", state="attached")
    assert all(w <= col + ROUNDING for w, col, _, _ in wide.evaluate(measure) if w), wide.evaluate(measure)
    wide.keyboard.press("Escape")
    wide.click("span.menus button.columns")
    assert [[w, px, tag] for w, _, px, tag in wide.evaluate(measure)] == [[w, px, tag] for w, _, px, tag in before]


# The navigation box is as wide as the search box under it, as bug report
# 31 asked: a header with no status keeps no gap for one.
def test_the_navigation_box_is_as_wide_as_the_search_box(origin, page):
    page.goto(origin + "/forge.invalid/acct/r/", wait_until="load")
    page.wait_for_function("!document.querySelector('header span.age[data-status]')")
    got = page.evaluate("""["header form.go > input", "input.search"].map((q) => { const r = document.querySelector(q).getBoundingClientRect(); return [r.left, r.right]; })""")
    assert got[0] == pytest.approx(got[1], abs=ROUNDING), got


# A page that says fetching stops saying so when the fetch ends, as bug
# report 30 asked, though no new commit came to reload it.
def test_a_page_stops_saying_fetching(origin, page):
    answers = ["fetching", ""]
    page.route("**/*status", lambda route: route.fulfill(status=200, content_type="text/plain", body=answers.pop(0)))

    def serve(route):
        answer = route.fetch()
        body = re.sub(r"(</nav>\s*<span>)", r'\1<span class="age" data-status="?status">fetching</span>', answer.text(), count=1)
        route.fulfill(response=answer, body=body)

    page.route("**/acct/r/", serve)
    page.goto(origin + "/forge.invalid/acct/r/", wait_until="load")
    page.wait_for_function("!document.querySelector('header span.age')")
    assert not answers


# Where an account is listed in part, the box's results end with a link
# that searches all of it, and Enter opens the link when nothing listed
# matches. The page asks nothing beyond its own server before that.
def test_a_listing_in_part_links_the_wider_search(servers, page):
    root = long_doc(servers("default"), "wider")
    answer = {"names": [], "lines": [], "files": 0, "cut": False, "note": "300 repos", "wider": {"href": root + "main.go", "path": "search all of big on GitHub"}}
    page.route("**/*search=*", lambda route: route.fulfill(json=answer))
    page.goto(root, wait_until="load")
    page.focus("input.search")
    page.keyboard.type("zz")
    page.wait_for_selector("div.found")
    got = page.evaluate("""[...document.querySelectorAll("div.found li, div.found p")].map((el) => el.textContent)""")
    assert got == ["search all of big on GitHub", "nothing found, searched 300 repos"], got
    page.keyboard.press("Enter")
    page.wait_for_url("**/main.go")


# A public server's bug button hides behind a word. A wrong word does
# nothing; the right one files a report and keeps the button in that
# browser, on other pages too, until it is given again.
def test_a_word_in_the_palette_shows_the_public_bug_button(servers, page):
    server = servers("public-bugs")
    url = server.origin + "/forge.invalid/acct/r/"
    page.goto(url, wait_until="load")

    def give(word):
        page.fill("input.search", ":" + word)
        page.keyboard.press("Enter")

    assert page.locator("button.bug").count() == 0
    with page.expect_response("**/bug") as asked:
        give("wrongword")
    assert asked.value.status == 403
    assert page.locator("button.bug").count() == 0 and page.input_value("input.search") == ":wrongword"
    give("sesame")
    page.wait_for_selector("button.bug:text-is('bug 1 filed')")
    page.keyboard.type("the tree is crooked")
    with page.expect_response("**/bug") as sent:
        page.keyboard.press("Enter")
    assert sent.value.status == 204
    kv = next(server.home.glob("state/*/bugs/1.kv")).read_text()
    assert "comment.0 the tree is crooked" in kv and "sesame" not in kv
    assert "sesame" not in next(server.home.glob("state/*/bugs/1.html")).read_text()
    page.goto(url + "README.md", wait_until="load")
    assert page.locator("button.bug").inner_text() == "report bug"
    give("sesame")
    page.wait_for_selector("button.bug", state="detached")
    page.reload(wait_until="load")
    assert page.locator("button.bug").count() == 0


NUMBERED = """# Title

One paragraph, long enough to wrap in every window here, so that a number that took any room in the text would move a line of it and show in the check below.

- an item
  - nested
- an item with code

  ```
  plain code
  ```

| a | b |
|---|---|
| 1 | 2 |

> a quote
>
> ```go
> x := 1
> ```

A note.[^1]

<div>raw</div>

<table><tr><td>raw cell</td></tr></table>

<details open>

inside

</details>

<img src="x.png" alt="x">

    indented

[^1]: The foot.
"""

# Each number with its place: how far its right edge lies from the text
# column's left, and the box of every element in main.
NUMBERS = """(() => {
    const main = document.querySelector("main"), cs = getComputedStyle(main);
    const left = main.getBoundingClientRect().left + parseFloat(cs.paddingLeft) - main.scrollLeft;
    const step = parseFloat(cs.columnWidth) + parseFloat(cs.columnGap) || Infinity;
    return {
        boxes: [...main.querySelectorAll("*")].map((el) => [el.tagName, ...[...el.getClientRects()].map((r) => [r.x, r.y, r.width, r.height].map((v) => Math.round(v * 10) / 10))]),
        numbers: [...main.querySelectorAll("[data-block]")].map((el) => {
            const b = getComputedStyle(el, "::before"), r = el.getClientRects()[0];
            const right = r.left + parseFloat(b.left) + parseFloat(b.width) - left;
            return { n: el.dataset.block, shown: b.content !== "none" && b.position === "absolute", right: step === Infinity ? right : right - Math.round(right / step) * step };
        }),
    };
})()"""


def numbered(servers, name):
    server = servers("default")
    repo = server.home / "tree" / name
    repo.mkdir()
    (repo / "README.md").write_text(NUMBERED)
    harness.git(repo, "init", "-q")
    harness.git(repo, "add", ".")
    harness.git(repo, "commit", "-q", "-m", "first")
    return repo, server.origin.replace(".2:", ".1:") + f"/tree/{name}/README.md"


# The command numbers shows each block's number in the left margin and
# moves nothing, in one column and in column view. All stand in one line
# left of the text. A window without the margin shows none.
@pytest.mark.parametrize("width, columns, shown", [(1920, False, True), (1920, True, True), (800, False, True), (600, False, False)])
def test_numbers_move_nothing(servers, browser, width, columns, shown):
    _, url = numbered(servers, f"numbers-{width}-{columns}")
    page = browser.new_page(viewport={"width": width, "height": 700}, reduced_motion="reduce")
    page.goto(url, wait_until="load")
    if columns:
        page.evaluate("localStorage.setItem('columns', 'on')")
        page.reload(wait_until="load")
        assert page.evaluate("getComputedStyle(document.querySelector('main')).columnWidth") != "auto"
    page.evaluate("document.fonts.ready.then(() => null)")
    page.wait_for_timeout(300)
    off = page.evaluate(NUMBERS)
    assert not any(n["shown"] for n in off["numbers"])
    page.click("input.search")
    page.keyboard.type(":numbers")
    page.keyboard.press("Enter")
    page.wait_for_timeout(300)
    on = page.evaluate(NUMBERS)
    assert [(a, b) for a, b in zip(off["boxes"], on["boxes"], strict=True) if a != b] == []
    assert [n["n"] for n in on["numbers"]] == [str(i + 1) for i in range(len(on["numbers"]))]
    assert all(n["shown"] == shown for n in on["numbers"]), on["numbers"]
    if shown:
        rights = [n["right"] for n in on["numbers"]]
        assert max(rights) - min(rights) < ROUNDING, rights
        assert max(rights) < 0, rights
    page.reload(wait_until="load")
    assert page.evaluate("document.documentElement.classList.contains('numbers')")
    page.close()


# The more menu of a doc holds numbers too, in reverse video while they
# show. It switches them, closes the menu and follows a live update. A
# narrow window, which shows no numbers, and a code page lack it.
def test_the_more_menu_switches_numbers(servers, page):
    repo, url = numbered(servers, "numbers-menu")
    (repo / "a.go").write_text("package a\n")
    page.goto(url, wait_until="load")
    button, menu = page.locator("details.more button.numbers"), page.locator("details.more > summary")
    shown = "document.documentElement.classList.contains('numbers')"
    for on in (True, False, True):
        menu.click()
        button.click()
        assert page.evaluate(shown) is on
        assert not button.is_visible()
        assert button.get_attribute("aria-pressed") == ("true" if on else "false")
    page.reload(wait_until="load")
    assert button.get_attribute("aria-pressed") == "true"
    (repo / "README.md").write_text("# Title\n\nOther.\n")
    page.wait_for_function("() => document.querySelector('[data-block=\"1\"]').textContent === 'Other.'", timeout=5000)
    assert button.get_attribute("aria-pressed") == "true"
    page.set_viewport_size({"width": 600, "height": 800})
    menu.click()
    assert page.locator("details.more button.copy").is_visible() and not button.is_visible()
    page.goto(url.replace("README.md", "a.go"), wait_until="load")
    assert button.count() == 0


# A click on a number marks its block and puts the number in the address,
# pinned to the version when the file is clean; a second click clears both.
def test_a_number_marks_its_block(browser, tmp_path):
    server = harness.start("default", tmp_path)
    page = browser.new_page(viewport={"width": 1280, "height": 800})
    try:
        repo = tmp_path / "tree"
        (repo / "README.md").write_text(NUMBERED)
        harness.git(repo, "init", "-q")
        harness.git(repo, "add", ".")
        harness.git(repo, "commit", "-q", "-m", "first")
        url = server.origin.replace(".2:", ".1:") + "/tree/README.md"
        page.goto(url, wait_until="load")
        page.evaluate("document.documentElement.classList.add('numbers')")
        page.evaluate("document.fonts.ready.then(() => null)")
        page.wait_for_timeout(300)
        at = page.evaluate("""(() => {
            const el = document.querySelector('[data-block="1"]'), b = getComputedStyle(el, "::before"), r = el.getBoundingClientRect();
            return [r.left + parseFloat(b.left) + parseFloat(b.width) - 3, r.top + 8];
        })()""")
        page.mouse.click(*at)
        page.wait_for_function("() => location.hash === '#P1' && location.pathname.includes('@')", timeout=5000)
        assert page.evaluate("document.querySelector('.marked').dataset.block") == "1"
        page.mouse.click(*at)
        page.wait_for_function("() => location.hash === '' && !location.pathname.includes('@')", timeout=5000)
        assert page.locator(".marked").count() == 0
        # Two quick clicks select no text, and the second still clears.
        page.mouse.dblclick(*at)
        page.wait_for_function("() => location.hash === ''", timeout=5000)
        assert page.evaluate("String(getSelection())") == ""
        # A table is marked whole, though its first cell holds the number.
        page.goto(url + "#P6", wait_until="load")
        assert page.evaluate("document.querySelector('.marked').tagName") == "TABLE"
    finally:
        page.close()
        server.stop()


# A block added above shifts every number after it, and only the new block
# lights up as changed.
def test_a_shifted_number_is_no_change(servers, page):
    repo, url = numbered(servers, "numbers-live")
    page.goto(url, wait_until="load")
    page.wait_for_timeout(500)
    (repo / "README.md").write_text(NUMBERED.replace("# Title\n", "# Title\n\nA new first block.\n"))
    page.wait_for_function("() => document.querySelector('[data-block=\"1\"]').textContent === 'A new first block.'")
    assert page.evaluate("[...document.querySelectorAll('main > .changed:not(details.latest)')].map((el) => el.textContent)") == ["A new first block."]
