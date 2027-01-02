(() => {
	let url = document.currentScript.dataset.live;
	// kind is the page's kind, the body's first class, eg doc, code or
	// dir; a page column view takes has the class cols after it.
	const kind = (doc = document) => (doc.body && doc.body.classList[0]) || "";
	// The colour mode is the system's unless the reader chose another in
	// the header's menu. The choice lives in this browser, per server
	// address, and goes on the root before the body is read, so no page
	// shows in the other mode first. The stylesheet does the rest.
	const themeKey = "theme";
	const themes = ["light", "dark", "green"];
	const theme = (t) => {
		if (themes.includes(t)) document.documentElement.dataset.theme = t;
		else delete document.documentElement.dataset.theme;
	};
	// A link to the same page on the other address, origin or checkout,
	// brings the mode in its fragment, eg #L10&theme=dark, since that
	// address keeps its own and a fragment never reaches a server. The
	// mode is kept here and leaves the address before the page is read.
	const carried = location.hash.match(/^#(?:(.*)&)?theme=([a-z]+)$/);
	if (carried && (themes.includes(carried[2]) || carried[2] === "system")) {
		try {
			if (carried[2] === "system") localStorage.removeItem(themeKey);
			else localStorage.setItem(themeKey, carried[2]);
		} catch {}
		history.replaceState(history.state, "", location.pathname + location.search + (carried[1] ? "#" + carried[1] : ""));
	}
	try {
		theme(localStorage.getItem(themeKey));
	} catch {}
	// How much of a code page is coloured is kept the same way, on the
	// root as data-colour. more, the default, sets nothing.
	const colourKey = "colour";
	const colours = ["none", "few", "full"];
	const colour = (c) => {
		if (colours.includes(c)) document.documentElement.dataset.colour = c;
		else delete document.documentElement.dataset.colour;
	};
	try {
		colour(localStorage.getItem(colourKey));
	} catch {}
	// So are the code themes, one for light pages and one for dark, on the
	// root as data-code-light and data-code-dark. The program's own
	// colours set nothing. The themes' page marks the button of each.
	const codeKeys = { "code-light": "codeLight", "code-dark": "codeDark" };
	const codeTheme = (key, name) => {
		if (name) document.documentElement.dataset[codeKeys[key]] = name;
		else delete document.documentElement.dataset[codeKeys[key]];
	};
	const markThemes = () => {
		for (const attr of Object.values(codeKeys)) {
			const all = [...document.querySelectorAll("button.swatch")].filter((b) => attr in b.dataset);
			// A theme a later build lacks leaves the program's own colours.
			const on = all.find((b) => b.dataset[attr] === document.documentElement.dataset[attr]) || all[0];
			for (const b of all) b.setAttribute("aria-pressed", b === on);
		}
	};
	try {
		for (const key in codeKeys) codeTheme(key, localStorage.getItem(key));
	} catch {}
	document.addEventListener("DOMContentLoaded", markThemes);
	document.addEventListener("click", (e) => {
		const b = e.target.closest && e.target.closest("button.swatch");
		if (!b) return;
		const key = Object.keys(codeKeys).find((k) => codeKeys[k] in b.dataset);
		const name = b.dataset[codeKeys[key]];
		codeTheme(key, name);
		markThemes();
		try {
			if (name) localStorage.setItem(key, name);
			else localStorage.removeItem(key);
		} catch {}
	});
	// Column view is kept the same way, on the root as the class columns,
	// so a doc opens in the view the reader left it in. Only a doc takes
	// it; the stylesheet does the layout and the section on column view
	// below the moves.
	const colsKey = "columns";
	try {
		document.documentElement.classList.toggle("columns", localStorage.getItem(colsKey) === "on");
	} catch {}
	// takesCols says the page is one column view can lay out, which the
	// server marks with the columns button. Such a page has the class cols
	// only while two of its columns fit the window side by side. Where one
	// fits, column view would be the page itself scrolled sideways, so it
	// reads and scrolls down as without the view. A listing always keeps
	// the class, since its columns are as narrow as its names.
	// In column view a page keeps its own type, the class own-type, unless
	// the view's smaller type gains it a column it fills: a page that
	// fills only one column at the view's type keeps its own. Any other
	// takes the view's type, so more columns fit. It is measured at the
	// view's type with the masthead in main, as the first column holds it,
	// the text let go and a strip one column wide; every caller holds the
	// text again after. A code page's column is as wide as its longest
	// line and a line's number, and its type never shrinks to fit one.
	// sizeType sets both classes and reports whether cols changed.
	const takesCols = () => !!document.querySelector("span.menus button.columns");
	const sizeType = () => {
		const b = document.body;
		if (!b || b.classList.contains("dir") || !takesCols()) return false;
		const was = b.classList.contains("cols");
		b.classList.remove("own-type");
		b.classList.add("cols");
		const m = b.querySelector(":scope > main");
		if (m && document.documentElement.classList.contains("columns")) {
			unholdText();
			mount();
			for (const v of ["--strip", "--colgap"]) b.style.removeProperty(v);
			b.style.setProperty("--strip", "calc(var(--measure) + 1px)");
			const size = () => [parseFloat(getComputedStyle(b).fontSize), parseFloat(getComputedStyle(m).columnWidth)];
			let [em, cw] = size();
			b.classList.toggle("own-type", cw <= b.clientWidth - 4 * em && m.scrollWidth <= m.clientWidth + 1);
			b.style.removeProperty("--strip");
			// Two columns and three gaps of 2em, between them and at each
			// side, as fit counts them, and a pixel for rounding.
			[em, cw] = size();
			b.classList.toggle("cols", 2 * cw + 6 * em + 1 <= b.clientWidth);
			mount();
		}
		return was !== b.classList.contains("cols");
	};
	document.addEventListener("DOMContentLoaded", sizeType);
	addEventListener("resize", () => {
		if (!document.documentElement.classList.contains("columns")) return;
		const at = columnar() ? kept : place();
		if (sizeType()) setColumns(true, at);
	});
	// Leet mode shows only the content and the box; noob, the default,
	// shows the rest. It is kept the same way, on the root as the class
	// leet. The stylesheet hides the frame; the palette still reaches it.
	const modeKey = "mode";
	const leet = () => document.documentElement.classList.contains("leet");
	const setLeet = (on) => {
		document.documentElement.classList.toggle("leet", on);
		dispatchEvent(new Event("resize"));
	};
	try {
		document.documentElement.classList.toggle("leet", localStorage.getItem(modeKey) === "leet");
	} catch {}
	// A doc's block numbers are kept the same way, on the root as the
	// class numbers. They stand in the margin, out of the flow, so a
	// switch lays nothing out again.
	const numbersKey = "numbers";
	const setNumbers = (on) => {
		document.documentElement.classList.toggle("numbers", on);
		pressNumbers();
	};
	// The button that switches them stands in the more menu, which a
	// choice closes, and the palette's command clicks it.
	const pressNumbers = () => {
		const b = document.querySelector("button.numbers");
		if (b) b.setAttribute("aria-pressed", document.documentElement.classList.contains("numbers") ? "true" : "false");
	};
	document.addEventListener("DOMContentLoaded", pressNumbers);
	try {
		setNumbers(localStorage.getItem(numbersKey) === "on");
	} catch {}
	const toggleNumbers = () => {
		const on = !document.documentElement.classList.contains("numbers");
		setNumbers(on);
		try {
			if (on) localStorage.setItem(numbersKey, "on");
			else localStorage.removeItem(numbersKey);
		} catch {}
	};
	document.addEventListener("click", (e) => {
		const b = e.target.closest && e.target.closest("button.numbers");
		if (!b) return;
		toggleNumbers();
		b.closest("details").open = false;
		hold();
	});
	// After a switch the stop button may come up under the pointer, so it
	// takes no click for a second.
	let switchTimer = null;
	const toggleMode = () => {
		const on = !leet();
		setLeet(on);
		document.documentElement.classList.add("switched");
		clearTimeout(switchTimer);
		switchTimer = setTimeout(() => document.documentElement.classList.remove("switched"), 1000);
		try {
			if (on) localStorage.setItem(modeKey, "leet");
			else localStorage.removeItem(modeKey);
		} catch {}
	};
	// Another tab of this server follows the choice.
	addEventListener("storage", (e) => {
		if (e.key === themeKey) theme(e.newValue);
		if (e.key === colourKey) colour(e.newValue);
		if (e.key === numbersKey) setNumbers(e.newValue === "on");
		if (e.key in codeKeys) {
			codeTheme(e.key, e.newValue);
			markThemes();
		}
		if (e.key === colsKey) setColumns(e.newValue === "on");
		if (e.key === modeKey) setLeet(e.newValue === "leet");
	});
	document.addEventListener("click", (e) => {
		// A click outside an open menu of the header closes it, and so
		// does a page chosen in the pdf menu.
		for (const menu of document.querySelectorAll("span.menus details:is(.theme, .colour, .pdf, .more)[open]"))
			if (!(e.target.closest && e.target.closest("span.menus details:is(.theme, .colour, .pdf, .more)") === menu) || e.target.closest("details.pdf a")) menu.open = false;
		if (e.target.closest && e.target.closest("button.switch")) return toggleMode();
		const k = e.target.closest && e.target.closest("details.colour button");
		if (k) {
			const c = k.dataset.colour;
			colour(c);
			k.closest("details.colour").open = false;
			try {
				if (colours.includes(c)) localStorage.setItem(colourKey, c);
				else localStorage.removeItem(colourKey);
			} catch {}
			return;
		}
		const b = e.target.closest && e.target.closest("details.theme button");
		if (!b) return;
		// The menu closes on a choice, and its line names the new mode.
		const t = b.dataset.theme;
		theme(t);
		b.closest("details.theme").open = false;
		try {
			if (themes.includes(t)) localStorage.setItem(themeKey, t);
			else localStorage.removeItem(themeKey);
		} catch {}
	});
	let es = null;
	// A page outlives its server. A stream lost for three seconds puts a
	// line over the page that says the server is gone and since when, and
	// the stream tries again each second. A server that answers again
	// sends reload when it is a new one, eg after make run or --restart,
	// and the page takes the new version; a line then says a new server
	// answered and fades. A restart's new server answers within a second
	// or two, before the gone line shows.
	let lost = null;
	const found = () => {
		clearTimeout(lost);
		lost = null;
	};
	const sync = () => {
		if (document.hidden) {
			if (es) es.close();
			es = null;
			found();
		} else if (!es && url) {
			es = new EventSource(url);
			es.onmessage = () => (searching() ? (pending = true) : update());
			es.onopen = () => {
				found();
				const gone = document.querySelector("p.conn:not(.fade)");
				if (gone) gone.remove();
			};
			es.onerror = () => {
				if (!lost) lost = setTimeout(() => say("server gone since " + new Date().toTimeString().slice(0, 8) + ", waiting for it", true), 3000);
				// The browser gives up on a stream that met an error page,
				// so a new one takes its place.
				if (es && es.readyState === EventSource.CLOSED) {
					es = null;
					setTimeout(sync, 1000);
				}
			};
		}
	};
	// say shows text in the line over the page, kept until a server
	// answers or fading.
	const say = (text, keep) => {
		const old = document.querySelector("p.conn");
		if (old) old.remove();
		const p = document.createElement("p");
		p.className = "own conn" + (keep ? "" : " fade");
		p.textContent = text;
		if (!keep) p.addEventListener("animationend", () => p.remove());
		document.body.append(p);
	};
	// Each server names itself in the stream's URL. A tab that last saw
	// another says so, whether a reload or a click brought it here.
	const serverKey = "server";
	const seeServer = () => {
		if (!url) return;
		const id = (new URL(url, location.href).searchParams.get("v") || "").split(".")[0];
		let last = null;
		try {
			last = sessionStorage.getItem(serverKey);
			sessionStorage.setItem(serverKey, id);
		} catch {}
		if (last && id && last !== id) say("new server", false);
	};

	// A highlight, not focus, marks the entry the keys act on, since the
	// search box keeps focus. A reload keeps the highlighted entry, and the
	// page Left goes up to highlights the page it came from, so Right
	// goes back. Entries match by path and query, without ?q=.
	const selKey = "sel";
	let sel = null;
	let pinnedFrom = null; // the current file's path, while a range pins the address
	const plain = (href) => {
		const u = new URL(href, location.href);
		const rest = u.search.slice(1).split("&").filter((s) => s && s !== "q" && !s.startsWith("q="));
		return u.pathname + (rest.length ? "?" + rest.join("&") : "");
	};
	const select = (el) => {
		if (sel) sel.classList.remove("sel");
		sel = el;
		if (!el) return;
		el.classList.add("sel");
		if (inColumns(el)) bring(el, false, true);
		else el.scrollIntoView({ block: "nearest" });
	};
	// hold gives the box the keyboard, except on a touch screen, where
	// focus would raise the on-screen keyboard.
	const hold = () => {
		const b = box();
		if (b && matchMedia("(pointer: fine)").matches) b.focus({ preventScroll: true });
	};
	const reload = () => {
		try {
			if (sel && entries().includes(sel) && sel.host === location.host) sessionStorage.setItem(selKey, plain(sel.href));
		} catch {}
		// A box's range may have pinned the address to a version; the
		// change is in the current file, so the reload goes there.
		if (pinnedFrom) location.replace(pinnedFrom + location.search + location.hash);
		else location.reload();
	};
	document.addEventListener("DOMContentLoaded", () => {
		let key = null;
		try {
			key = sessionStorage.getItem(selKey);
			sessionStorage.removeItem(selKey);
		} catch {}
		const a = key && entries().find((a) => a.host === location.host && plain(a.href) === key);
		if (a) select(a);
		hold();
	});

	// A doc takes its new version in place, and each block that differs
	// from the one shown before fills with the target colour and fades.
	// Any other page, a page from a new stylesheet, or a doc that is gone
	// reloads whole.
	const blockKey = (el) => {
		// The top line counts by what it says, not whether its menu
		// was opened.
		if (el.matches("details.latest")) return el.querySelector("summary").outerHTML;
		// Nor does its number count, which shifts when a block is added
		// above.
		const c = el.cloneNode(true);
		c.classList.remove("changed");
		if (!c.classList.length) c.removeAttribute("class");
		for (const b of [c, ...c.querySelectorAll("[data-block]")]) b.removeAttribute("data-block");
		return c.outerHTML;
	};
	const styleOf = (doc) => {
		const l = doc.querySelector('link[rel="stylesheet"]');
		return l && l.getAttribute("href");
	};
	const update = () => {
		// An address pinned to a version shows that version, so the change
		// is read where the page came from.
		if (kind() !== "doc" || pinnedFrom) return reload();
		fetch(location.href, { cache: "no-store" })
			.then((r) => (r.ok ? r.text() : Promise.reject()))
			.then((html) => {
				const next = new DOMParser().parseFromString(html, "text/html");
				const live = next.querySelector("script[data-live]");
				const main = next.querySelector("main");
				if (!live || !main || kind(next) !== "doc" || styleOf(next) !== styleOf(document)) return reload();
				unholdText();
				unmark();
				const shown = new Map();
				for (const el of document.querySelectorAll("main > *")) {
					const k = blockKey(el);
					shown.set(k, (shown.get(k) || 0) + 1);
				}
				for (const el of main.children) {
					const k = blockKey(el);
					if (shown.get(k)) shown.set(k, shown.get(k) - 1);
					else el.classList.add("changed");
				}
				const x = scrollX, y = scrollY;
				const old = document.querySelector("main");
				const left = old ? old.scrollLeft : 0;
				const held = document.activeElement === box();
				document.title = next.title;
				document.body.replaceWith(document.adoptNode(next.body));
				showBug();
				sizeType();
				mount();
				fit();
				holdText();
				scrollTo(x, y);
				// In column view the place is main's, sideways.
				if (columnar()) {
					strip().scrollLeft = left;
					lastX = left;
				}
				setAway();
				setPressed();
				pressNumbers();
				sel = null;
				if (held) hold();
				backlinks();
				fillStatus();
				measureBars();
				showRange();
				if (columnar()) kept = place();
				url = live.dataset.live;
				seeServer();
				if (es) es.close();
				es = null;
				sync();
			})
			.catch(reload);
	};
	document.addEventListener("visibilitychange", sync);
	sync();

	// The box under the header searches what is below it. A listing
	// searches its directory and the results stand in for the page: its
	// own names, then its own lines, then what lies deeper, nearest first
	// and dimmed. Any other page filters itself in place: lines
	// of code, blocks of a doc, commits of a history, rows of a syntax
	// tree, each match marked.
	// The directory's results follow, dimmed, without this file. Escape or
	// an empty box brings the page back, with any update that arrived
	// meanwhile. The query rides in the URL as ?q=, so Back from a result
	// and a reload show the results again.
	let pending = false;
	let timer = null;
	let ctl = null;
	let hidden = [];
	let opened = [];
	let matches = [];
	const box = () => document.querySelector("input.search");
	// A colon as the box's first character turns the box into the
	// palette, which lists commands and searches nothing.
	const palOn = () => {
		const b = box();
		return !!b && b.value.startsWith(":");
	};
	const searching = () => {
		const b = box();
		return !!b && b.value.trim() !== "" && !palOn();
	};
	const filters = () => ["code", "doc", "log", "commit", "tree"].includes(kind());
	const unfilter = () => {
		unholdText();
		for (const el of hidden) el.hidden = false;
		hidden = [];
		for (const d of opened) d.open = false;
		opened = [];
		matches = [];
		select(null);
		for (const el of document.querySelectorAll(".filtering, p.unfound")) {
			if (el.matches("p.unfound")) el.remove();
			else el.classList.remove("filtering");
		}
		if (window.CSS && CSS.highlights) CSS.highlights.delete("search");
	};
	const showPage = () => {
		const results = document.querySelector("div.found");
		if (results) results.remove();
		unfilter();
		const main = document.querySelector("main");
		if (main && (main.hidden || main.classList.contains("searched"))) {
			main.hidden = false;
			if (main.classList.contains("searched")) kept = left;
			main.classList.remove("searched");
			mount();
			if (columnar()) keepPlace();
		}
		if (pending) {
			pending = false;
			update();
		} else holdText();
	};
	// mark adds a range for each match of q in el's text, across the
	// spans that colour it. Text inside an element that matches skip
	// counts for nothing.
	const mark = (el, q, ranges, skip) => {
		const walk = document.createTreeWalker(el, NodeFilter.SHOW_TEXT, {
			acceptNode: (n) => (skip && n.parentElement.closest(skip) ? NodeFilter.FILTER_REJECT : NodeFilter.FILTER_ACCEPT),
		});
		const nodes = [];
		let text = "";
		for (let n; (n = walk.nextNode()); ) {
			nodes.push([n, text.length]);
			text += n.data;
		}
		const low = text.toLowerCase();
		if (low.length !== text.length) return;
		const at = (i) => {
			let k = nodes.length - 1;
			while (nodes[k][1] > i) k--;
			return [nodes[k][0], i - nodes[k][1]];
		};
		for (let i = low.indexOf(q); i >= 0; i = low.indexOf(q, i + q.length)) {
			const r = new Range();
			r.setStart(...at(i));
			r.setEnd(...at(i + q.length));
			ranges.push(r);
		}
	};
	// keep reports whether el holds q, hiding it if not, and marks it if so.
	const keep = (el, q, ranges) => {
		if (!el.textContent.toLowerCase().includes(q)) {
			el.hidden = true;
			hidden.push(el);
			return false;
		}
		matches.push(el);
		mark(el, q, ranges);
		return true;
	};
	// rowText is a syntax tree row's field, kind and text, without the
	// link to its lines, whose numbers would match a query of digits. It
	// is kept per row, since a large tree has tens of thousands.
	const rowTexts = new WeakMap();
	const rowText = (row) => {
		let t = rowTexts.get(row);
		if (t === undefined) {
			t = "";
			for (const n of row.childNodes) if (n.nodeName !== "A") t += n.textContent;
			rowTexts.set(row, (t = t.toLowerCase()));
		}
		return t;
	};
	// A syntax tree arrives with its closed folds empty, each marked with
	// its number, so a large file's page shows at once. A fold fetches its
	// rows when it first opens. Once the page has loaded, it fetches the
	// whole tree and fills each fold still empty in place, so the
	// browser's own find reaches every row and the folds a reader opened
	// stay open. A search waits for the fill. Each request names the hash
	// of the source the page showed; a file changed since gets 409, and
	// the page reloads rather than mix two trees. A tree still marked with
	// its hash has folds to come.
	const treePart = (tree, n) =>
		fetch(location.pathname + "?tree&fold=" + n + "&sum=" + tree.dataset.sum).then((r) => {
			if (r.status === 409) location.reload();
			if (!r.ok) throw new Error("fold " + n + ": " + r.status);
			return r.text();
		});
	// treeFill is the fill under way or done, and treeFailed says the last
	// one failed. A failed fill is not tried again until the page reloads.
	let treeFill = null;
	let treeFailed = false;
	const refilter = () => {
		if (searching() && filters()) filterPage(box().value.trim());
	};
	const fillTree = (tree) => {
		if (treeFill || treeFailed) return;
		treeFill = treePart(tree, "all")
			.then((h) => {
				const t = document.createElement("template");
				t.innerHTML = h;
				// The whole tree's closed folds come in the order the
				// page numbers them, and only its root is open.
				const all = t.content.querySelectorAll("details:not([open])");
				for (const d of tree.querySelectorAll("details[data-fold]")) {
					const from = all[d.dataset.fold];
					delete d.dataset.fold;
					if (!from) continue;
					const summary = from.querySelector(":scope > summary");
					for (const n of [...from.childNodes]) if (n !== summary) d.append(n);
				}
				delete tree.dataset.sum;
				refilter();
			})
			.catch(() => {
				treeFailed = true;
				refilter();
			});
	};
	document.addEventListener("DOMContentLoaded", () => {
		const tree = document.querySelector("div.syntax[data-sum]");
		if (!tree) return;
		const idle = window.requestIdleCallback || ((f) => setTimeout(f, 0));
		idle(() => fillTree(tree));
	});
	// A fold keeps its number until its rows are in, so the fill and the
	// fold's own fetch never both put them there.
	const foldLoading = new WeakSet();
	// toggle does not bubble, so the listener captures it.
	document.addEventListener(
		"toggle",
		(e) => {
			const d = e.target;
			if (!d.open || !d.matches("div.syntax details[data-fold]") || foldLoading.has(d)) return;
			const n = d.dataset.fold;
			foldLoading.add(d);
			treePart(d.closest("div.syntax"), n)
				.then((h) => {
					if (d.dataset.fold !== n) return;
					delete d.dataset.fold;
					d.insertAdjacentHTML("beforeend", h);
				})
				.catch(() => {
					if (d.dataset.fold === n) d.open = false;
				})
				.finally(() => foldLoading.delete(d));
		},
		true,
	);
	// treeNote says above a tree why a search over it is not whole.
	const treeNote = (tree, text) => {
		const p = document.createElement("p");
		p.className = "unfound";
		p.textContent = text;
		tree.before(p);
	};
	// filterTree keeps each row of a syntax tree that holds q and the folds
	// above it, opened so the row shows; unfilter closes them again. A kept
	// fold with no match below it keeps all its rows, so opening it shows
	// its subtree whole. What goes is collected in hide, only the outermost
	// of it, so a query that drops most of a large tree hides a few folds.
	// It reports whether anything in el is kept.
	const filterTree = (el, q, ranges, hide) => {
		let any = false;
		for (const c of el.children) {
			if (c.matches("summary")) continue;
			const fold = c.matches("details");
			const row = fold ? c.firstElementChild : c;
			const own = rowText(row).includes(q);
			if (own) {
				matches.push(row);
				mark(row, q, ranges, "a");
			}
			const from = hide.length;
			const below = fold && filterTree(c, q, ranges, hide);
			if (!below) hide.length = from;
			if (below && !c.open) {
				c.open = true;
				opened.push(c);
			}
			if (own || below) any = true;
			else hide.push(c);
		}
		return any;
	};
	// filter hides what in el does not hold q and reports whether anything
	// is left. Lines of code and of diffs, list items, table rows and a
	// container's children are weighed one by one; any other block stays
	// or goes whole. A file's name in a diff stays while its lines do.
	const filter = (el, q, ranges) => {
		let parts = null;
		// A tree with folds still to come shows whole until they are in.
		// If they cannot be had, the search covers the rows the page has.
		if (el.matches("div.syntax[data-sum]")) {
			if (!treeFailed) {
				fillTree(el);
				treeNote(el, "fetching the folds not yet opened");
				return true;
			}
			treeNote(el, "the folds not yet opened could not be fetched, so the search skips them");
		}
		if (el.matches("div.syntax")) {
			const hide = [];
			const any = filterTree(el, q, ranges, hide);
			for (const h of any ? hide : [el]) {
				h.hidden = true;
				hidden.push(h);
			}
			return any;
		}
		if (el.matches("div.sourceCode")) {
			const pre = el.querySelector("pre");
			pre.classList.add("filtering");
			parts = [...pre.querySelectorAll("code > span")];
			for (const a of pre.querySelectorAll("code > span[id] > a:first-child")) a.dataset.n = a.parentNode.id.slice(1);
		} else if (el.matches("pre.diff, ul, ol")) parts = [...el.children];
		else if (el.matches("table")) parts = [...el.querySelectorAll(":scope > tbody > tr")];
		else if (el.matches("main, div")) {
			let any = false;
			// In column view a search's own lines and the header sit in
			// main; they are not the page's.
			for (const c of [...el.children]) if (!c.matches("div.found, p.unfound") && !masthead.includes(c) && filter(c, q, ranges)) any = true;
			for (const p of el.querySelectorAll(":scope > p.file")) {
				const next = p.nextElementSibling;
				if (p.hidden && next && next.matches("pre.diff") && !next.hidden) p.hidden = false;
			}
			if (!any) {
				el.hidden = true;
				hidden.push(el);
			}
			return any;
		} else return keep(el, q, ranges);
		let any = false;
		for (const p of parts) if (keep(p, q, ranges)) any = true;
		if (!any) {
			el.hidden = true;
			hidden.push(el);
		}
		return any;
	};
	const filterPage = (q) => {
		unfilter();
		const main = document.querySelector("main");
		const ranges = [];
		if (!filter(main, q.toLowerCase(), ranges)) {
			main.hidden = false;
			const p = document.createElement("p");
			p.className = "unfound";
			p.textContent = "nothing on this page";
			main.after(p);
		}
		fitTables();
		placeResults();
		if (window.Highlight && CSS.highlights) CSS.highlights.set("search", new Highlight(...ranges));
	};
	// withQuery is this page's URL holding q, or none; other parameters
	// keep their spelling, so ?log stays ?log.
	const withQuery = (q) => {
		const rest = location.search.slice(1).split("&").filter((s) => s && s !== "q" && !s.startsWith("q="));
		if (q) rest.push("q=" + encodeURIComponent(q));
		return location.pathname + (rest.length ? "?" + rest.join("&") : "") + location.hash;
	};
	const runSearch = () => {
		const b = box();
		if (palOn()) {
			if (ctl) ctl.abort();
			const u = withQuery("");
			if (u !== location.pathname + location.search + location.hash) history.replaceState(history.state, "", u);
			showPage();
			return showPalette(b.value.slice(1));
		}
		hidePalette();
		const q = b.value.trim();
		const u = withQuery(q);
		if (u !== location.pathname + location.search + location.hash) history.replaceState(history.state, "", u);
		if (ctl) ctl.abort();
		if (!q) return showPage();
		const inPlace = filters();
		if (inPlace) filterPage(q);
		ctl = new AbortController();
		fetch(b.dataset.search + "?search=" + encodeURIComponent(q), { signal: ctl.signal })
			.then((r) => r.json())
			.then((res) => {
				if (!box() || box().value.trim() !== q) return;
				const own = (h) => inPlace && new URL(h.href, location.href).pathname === location.pathname;
				const list = (wider) => {
					const ul = document.createElement("ul");
					ul.className = "listing" + (wider ? " wider" : "");
					return ul;
				};
				// A listing shows its own names and then its own lines at
				// full strength, and what lies deeper dimmed below; a
				// filtered page dims all of it. What git ignores waits behind
				// one link.
				const near = inPlace ? null : list(false);
				const nearLines = inPlace ? null : list(false);
				const far = list(true);
				const ignored = list(true);
				ignored.hidden = true;
				const recents = recentMatching(q);
				const shown = new Set(recents);
				const row = (href, label) => {
					const li = document.createElement("li");
					const a = document.createElement("a");
					a.href = href;
					a.textContent = label;
					li.append(a);
					return li;
				};
				const add = (h, label, text) => {
					if (own(h) || (!h.line && shown.has(new URL(h.href, location.href).pathname))) return;
					const li = row(h.href, label);
					const to = h.ignored ? ignored : !near || h.depth ? far : text === undefined ? near : nearLines;
					to.append(li);
					if (text === undefined) return;
					li.className = "hit";
					const span = document.createElement("span");
					span.className = "line";
					span.textContent = text;
					li.append(span);
					if (!h.more) return;
					const u = new URL(h.href, location.href);
					u.hash = "";
					u.search = "?q=" + encodeURIComponent(q);
					const more = row(u.href, "+" + h.more + " more");
					more.className = "more";
					to.append(more);
				};
				// Levels from the nearest down: at each, the pages the reader
				// opened, then names, then lines. A page outside the searched
				// directory is farther than any level.
				const rows = [
					...recents.map((p) => {
						const label = recentFrom(p, b.dataset.search);
						return { depth: recentDepth(label), rank: 0, draw: () => (!near || recentDepth(label) ? far : near).append(row(p, label)) };
					}),
					...res.names.map((h) => ({ depth: h.ignored ? Infinity : h.depth || 0, rank: 1, draw: () => add(h, h.path) })),
					...res.lines.map((h) => ({ depth: h.ignored ? Infinity : h.depth || 0, rank: 2, draw: () => add(h, h.path + ":" + h.line, h.text || "") })),
				];
				rows.sort((x, y) => x.depth - y.depth || x.rank - y.rank);
				for (const r of rows) r.draw();
				const results = document.createElement("div");
				results.className = "found";
				const line = (cls, text) => {
					const p = document.createElement("p");
					p.className = cls;
					p.textContent = text;
					results.append(p);
				};
				// A forge's URL leads, read on the web address; Enter opens it.
				if (res.web) {
					const web = list(false);
					web.classList.add("web");
					const li = document.createElement("li");
					const a = document.createElement("a");
					a.href = res.web.href;
					a.textContent = res.web.path;
					li.append(a);
					web.append(li);
					const p = document.createElement("p");
					p.className = "note";
					p.textContent = "online";
					results.prepend(p, web);
				}
				const any = (res.web ? 1 : 0) + (near ? near.children.length + nearLines.children.length : 0) + far.children.length + ignored.children.length;
				if (near && near.children.length) results.append(near);
				if (near && nearLines.children.length) results.append(nearLines);
				if (near && !near.children.length && !nearLines.children.length && any) line("unfound", "nothing in this directory itself");
				if (far.children.length) results.append(far);
				if (ignored.children.length) {
					const hits = [...res.names, ...res.lines].filter((h) => h.ignored && !own(h));
					const n = hits.reduce((sum, h) => sum + 1 + (h.more || 0), 0);
					const files = new Set(hits.map((h) => h.path)).size;
					const opener = list(true);
					const li = row("#", n + (n === 1 ? " hit" : " hits") + " in " + files + (files === 1 ? " ignored file" : " ignored files"));
					li.firstChild.classList.add("reveal");
					li.firstChild.addEventListener("click", (e) => {
						e.preventDefault();
						opener.remove();
						ignored.hidden = false;
						if (listed()) measureBars();
						select(ignored.querySelector("a"));
					});
					opener.append(li);
					results.append(opener, ignored);
				}
				// An account listed in part offers a search of all of it, which
				// asks the forge only when the reader opens it.
				if (res.wider) {
					const ul = list(false);
					ul.append(row(res.wider.href, res.wider.path));
					results.append(ul);
				}
				line("note", (any ? "" : "nothing found, ") + "searched " + (res.note || res.files + " files") + (res.cut ? ", stopped early" : ""));
				const main = document.querySelector("main");
				const old = document.querySelector("div.found");
				if (old) old.replaceWith(results);
				else if (inPlace) (document.querySelector("p.unfound") || main).after(results);
				else main.before(results);
				if (!inPlace) {
					main.hidden = true;
					mount();
				}
				placeResults();
				// Typed further down a listing, the results begin above the
				// window; they come into view under the row.
				if (!inPlace && results.getBoundingClientRect().top < 0) results.scrollIntoView({ block: "start" });
			})
			.catch(() => {});
	};
	const clearSearch = () => {
		box().value = "";
		runSearch();
		settle();
	};
	// jump leaves the search for a match in the whole page: a line of code
	// by its anchor, anything else scrolled to the middle.
	// jump shows el in the full page; a match in a syntax tree, or in a
	// doc's details, has its folds opened, since clearing closes them.
	const jump = (el) => {
		clearSearch();
		for (let d = el.parentElement; d; d = d.parentElement) if (d.matches("details") && d.firstElementChild !== el) d.open = true;
		if (el.id) location.hash = el.id;
		// The same hash again fires no hashchange, so column view brings
		// the match itself.
		if (inColumns(el)) bring(el, true, false);
		else if (!el.id) el.scrollIntoView({ block: "center" });
		hold();
	};
	document.addEventListener("DOMContentLoaded", () => {
		const q = new URLSearchParams(location.search).get("q");
		if (!q || !box()) return;
		box().value = q;
		runSearch();
	});
	document.addEventListener("input", (e) => {
		if (!e.target.matches("input.search")) return;
		clearTimeout(timer);
		// The palette filters at once: it asks the server nothing.
		if (palOn()) runSearch();
		else {
			hidePalette();
			timer = setTimeout(runSearch, 120);
		}
		settle();
	});

	// The controls fade while none is needed: the box, the more menu, raw,
	// the stop button and a code page's views. They show while the page's
	// first line sits below the search row, since faded controls there
	// leave gaps in the header. They show while the query has a character,
	// while keyboard focus is on one of them or a crumb, and after the page
	// scrolls up, by wheel, finger or key. A mouse that moves does not show
	// them, so a page read with the mouse on it stays text only. Shown, they fade only 2 s after the last of these
	// ends, never at once. Focus in the empty box does not count, since the
	// box holds focus on every page.
	const chrome = "header, div.search, div.view";
	// While calmTimer runs, the controls stay shown.
	let calmTimer = null;
	// In column view the page's start is main's left end, and a scroll to
	// the left counts as a scroll up.
	const atTop = () => {
		if (columnar()) return strip().scrollLeft < 1;
		const m = document.querySelector("main");
		const row = document.querySelector("div.search");
		return !m || m.getBoundingClientRect().top >= (row ? row.getBoundingClientRect().bottom : 0);
	};
	const needed = () => {
		const f = document.activeElement;
		return atTop() || searching() || palOn() || (!!f && !!f.closest && !!f.closest(chrome) && !f.matches("input.search"));
	};
	const calm = () => {
		calmTimer = null;
		if (!needed()) document.documentElement.classList.add("calm");
	};
	const wake = () => {
		clearTimeout(calmTimer);
		document.documentElement.classList.remove("calm");
		calmTimer = setTimeout(calm, 2000);
	};
	// settle runs when the need may have changed: the scroll, the query, or
	// focus. A need that ends starts the 2 s unless they already run.
	const settle = () => {
		if (needed()) document.documentElement.classList.remove("calm");
		else if (!calmTimer && !document.documentElement.classList.contains("calm")) calmTimer = setTimeout(calm, 2000);
	};
	let lastY = scrollY;
	addEventListener("scroll", () => {
		if (scrollY < lastY) wake();
		else settle();
		lastY = scrollY;
	}, { passive: true });
	let lastX = 0;
	document.addEventListener("scroll", (e) => {
		if (!columnar() || e.target !== strip()) return;
		setAway();
		if (e.target.scrollLeft < lastX) wake();
		else settle();
		lastX = e.target.scrollLeft;
	}, { capture: true, passive: true });
	document.addEventListener("focusin", settle);
	document.addEventListener("focusout", () => setTimeout(settle));
	document.addEventListener("DOMContentLoaded", settle);

	// Below a doc, the docs that link to it. The server walks the tree for
	// them, which can take longer than the page itself, so they arrive
	// after it, and again after each update, which replaces the page.
	const backlinks = () => {
		if (kind() !== "doc") return;
		fetch(location.pathname + "?backlinks", { cache: "no-store" })
			.then((r) => (r.ok ? r.json() : Promise.reject()))
			.then((res) => {
				const main = document.querySelector("main");
				if (!main || kind() !== "doc") return;
				const old = main.querySelector(":scope > div.backlinks");
				if (old) old.remove();
				if (!res.links.length) return;
				const div = document.createElement("div");
				div.className = "backlinks own";
				const h = document.createElement("h2");
				h.className = "own";
				h.textContent = "linked from";
				const ul = document.createElement("ul");
				for (const l of res.links) {
					const li = document.createElement("li");
					const a = document.createElement("a");
					a.href = l.href;
					a.textContent = l.path;
					li.append(a);
					ul.append(li);
				}
				div.append(h, ul);
				main.append(div);
				if (searching() && filters()) filterPage(box().value.trim());
			})
			.catch(() => {});
	};

	// The pages a reader opened live in the browser's storage for this
	// origin, never on the server, so each viewer of a share sees only
	// what that viewer opened. Each entry counts its visits and keeps the
	// last; the score weighs both, as zoxide does. A reload is no visit.
	// Each entry names its tree, and a search lists only the page's own
	// tree, so one repo's reading never shows in another's. An entry
	// without a tree predates that and is dropped.
	const recentKey = "recent";
	const maxRecent = 300;
	const recentTree = () => {
		const b = box();
		return b ? b.dataset.recents : undefined;
	};
	const readRecent = () => {
		try {
			const list = JSON.parse(localStorage.getItem(recentKey));
			return Array.isArray(list) ? list.filter((e) => typeof e.r === "string") : [];
		} catch {
			return [];
		}
	};
	const score = (e, now) => {
		const age = now - e.t;
		return e.n * (age < 3600e3 ? 4 : age < 86400e3 ? 2 : age < 7 * 86400e3 ? 0.5 : 0.25);
	};
	const recentPaths = () => {
		const now = Date.now();
		const tree = recentTree();
		return readRecent()
			.filter((e) => e.r === tree)
			.sort((a, b) => score(b, now) - score(a, now))
			.map((e) => e.p);
	};
	const decoded = (p) => {
		try {
			return decodeURIComponent(p);
		} catch {
			return p;
		}
	};
	// recentFrom writes a page's path relative to a directory, both URL
	// paths: the short name below it, or ../ steps from outside it.
	const recentFrom = (p, dir) => {
		const to = decoded(p).split("/");
		const from = decoded(dir).split("/").slice(0, -1);
		let i = 0;
		while (i < from.length && i < to.length - 1 && from[i] === to[i]) i++;
		return "../".repeat(from.length - i) + to.slice(i).join("/") || "./";
	};
	// recentDepth is a relative path's level below the searched directory.
	const recentDepth = (label) => label.startsWith("../") ? Infinity : label.replace(/\/$/, "").split("/").length - 1;
	// recentMatching lists the five best pages whose path in the tree holds
	// every word of q, without this page. The path above the tree is the
	// same for every page, so it matches nothing useful.
	const recentMatching = (q) => {
		const words = q.toLowerCase().split(/\s+/).filter((w) => w);
		const tree = recentTree();
		return recentPaths()
			.filter((p) => p !== location.pathname && words.every((w) => recentFrom(p, tree).toLowerCase().includes(w)))
			.slice(0, 5);
	};
	const visit = () => {
		if (!["doc", "code", "dir"].includes(kind())) return;
		const nav = performance.getEntriesByType("navigation")[0];
		if (nav && nav.type === "reload") return;
		const tree = recentTree();
		if (tree === undefined) return;
		const now = Date.now();
		const list = readRecent();
		const e = list.find((e) => e.p === location.pathname);
		if (e) {
			e.n++;
			e.t = now;
			e.r = tree;
		} else list.push({ p: location.pathname, r: tree, n: 1, t: now });
		list.sort((a, b) => score(b, now) - score(a, now));
		try {
			localStorage.setItem(recentKey, JSON.stringify(list.slice(0, maxRecent)));
		} catch {}
	};
	document.addEventListener("DOMContentLoaded", () => {
		seeServer();
		visit();
		backlinks();
	});

	// The bug button, at each page's foot, files a numbered bug in the
	// program itself, not in the tree it shows. It sends the page's URL, the
	// selected text as the note, the window's size and scroll, in column
	// view with main's scroll sideways after it, the browser,
	// and a snapshot of the page as it stands, scripts taken out, so the
	// snapshot shows what the reader saw without running again; the server
	// adds its own state. The button then says the number, and a field
	// beside it takes a comment: Enter adds it, Escape or leaving the field
	// drops it. A report with no selected text whose field closes without
	// a comment is withdrawn, since it says nothing but the page.
	// The report also carries the tab's trail, its last 20 steps, so a
	// vague report can be replayed: each page load, each click with its
	// target, and each address set in place, a search's or a fragment's,
	// Back and Forward included. A run of address changes on one page, as
	// typing in the box makes, keeps only its last. Key presses are not in
	// it. The trail lives in sessionStorage, per tab and address, and only
	// pages that hold the button keep one, so a share's visitor has none.
	const trailKey = "trail";
	const maxTrail = 20;
	const trail = () => {
		try {
			const list = JSON.parse(sessionStorage.getItem(trailKey));
			return Array.isArray(list) ? list : [];
		} catch {
			return [];
		}
	};
	const step = (what) => {
		const list = trail();
		const last = list[list.length - 1] || "";
		if (what.startsWith("address ") && last.split(" ")[1] === "address") list.pop();
		list.push(new Date().toISOString() + " " + what);
		try {
			sessionStorage.setItem(trailKey, JSON.stringify(list.slice(-maxTrail)));
		} catch {}
	};
	// On a public server the button hides behind a word its keeper set.
	// No page names the word: the palette asks the server about a command
	// it does not know, and a browser that gave the word keeps it and
	// shows the button, until the word is given again.
	const wordKey = "bugword";
	const bugWord = () => {
		try {
			return localStorage.getItem(wordKey) || "";
		} catch {
			return "";
		}
	};
	const bugURL = () => {
		const css = document.querySelector('link[rel="stylesheet"]');
		return css && new URL("bug", css.href).pathname;
	};
	const wordHeader = (word) => (word ? { "X-Bug-Word": word } : {});
	const postBug = (b, body) => fetch(b.dataset.post, { method: "POST", headers: wordHeader(bugWord()), body });
	const showBug = () => {
		const url = bugURL();
		if (!bugWord() || !url || document.querySelector("button.bug")) return;
		const p = document.createElement("p");
		p.className = "bug";
		const b = document.createElement("button");
		b.className = "bug";
		b.dataset.post = url;
		b.title = "report a bug in this site; the page and the selected text go with it";
		b.textContent = "report bug";
		p.append(b);
		document.body.append(p);
	};
	const askWord = (word) => {
		if (!/^[\w-]+$/.test(word)) return;
		if (word === bugWord()) {
			localStorage.removeItem(wordKey);
			for (const p of document.querySelectorAll("p.bug")) p.remove();
			clearSearch();
			return;
		}
		const url = bugURL();
		if (!url || (document.querySelector("button.bug") && !bugWord())) return;
		fetch(url, { headers: wordHeader(word) }).then(
			(r) => {
				if (r.status !== 204) return;
				try {
					localStorage.setItem(wordKey, word);
				} catch {
					return;
				}
				clearSearch();
				showBug();
				document.querySelector("button.bug").click();
			},
			() => {},
		);
	};
	document.addEventListener("DOMContentLoaded", () => {
		showBug();
		if (!document.querySelector("button.bug")) return;
		const nav = performance.getEntriesByType("navigation")[0];
		step("load " + location.href + " " + (nav ? nav.type : "unknown"));
		addEventListener("pageshow", (e) => e.persisted && step("load " + location.href + " kept"));
		let at = location.href;
		const address = () => {
			if (location.href === at) return;
			at = location.href;
			step("address " + at);
		};
		const replace = history.replaceState;
		history.replaceState = function (...args) {
			replace.apply(this, args);
			address();
		};
		addEventListener("popstate", address);
		addEventListener("hashchange", address);
		// Capture sees a click before a handler can stop it or leave the page.
		document.addEventListener(
			"click",
			(e) => {
				if (!(e.target instanceof Element) || e.target.closest("p.bug")) return;
				const el = e.target.closest("a, button, summary, input, select, label") || e.target;
				const text = (el.textContent.trim() || el.getAttribute("aria-label") || el.title || el.placeholder || "").replace(/\s+/g, " ").slice(0, 60);
				step("click " + el.tagName.toLowerCase() + " " + JSON.stringify(text) + (el.href ? " " + el.href : ""));
			},
			true,
		);
	});
	const bugSaid = (b, word) => {
		b.dataset.label ??= b.textContent;
		b.textContent = word;
		setTimeout(() => (b.textContent = b.dataset.label), 3000);
	};
	const bugComment = (b, n, note) => {
		const f = document.createElement("input");
		f.placeholder = "comment on bug " + n;
		f.setAttribute("aria-label", "comment on bug " + n);
		b.before(f);
		f.focus();
		let done = false;
		const end = (commented) => {
			if (done) return;
			done = true;
			f.remove();
			if (commented || note) return;
			postBug(b, new URLSearchParams({ bug: n, withdraw: "1" })).then(
				(r) => bugSaid(b, r.ok ? "bug " + n + " withdrawn, no comment" : "withdraw failed"),
				() => bugSaid(b, "withdraw failed"),
			);
		};
		f.addEventListener("keydown", (e) => {
			if (e.key === "Escape") return end(false);
			if (e.key !== "Enter" || !f.value.trim()) return;
			const body = new URLSearchParams({ bug: n, comment: f.value.trim() });
			end(true);
			postBug(b, body).then(
				(r) => bugSaid(b, r.ok ? "comment on bug " + n + " added" : "comment failed"),
				() => bugSaid(b, "comment failed"),
			);
		});
		f.addEventListener("blur", () => end(false));
	};
	document.addEventListener("click", (e) => {
		const b = e.target.closest("button.bug");
		if (!b) return;
		const page = document.documentElement.cloneNode(true);
		for (const s of page.querySelectorAll("script")) s.remove();
		const inputs = page.querySelectorAll("input");
		document.querySelectorAll("input").forEach((el, i) => inputs[i] && inputs[i].setAttribute("value", el.value));
		const base = document.createElement("base");
		base.href = location.href;
		page.querySelector("head").prepend(base);
		const note = String(getSelection()).trim();
		const body = new URLSearchParams({
			url: location.href,
			note,
			view: innerWidth + "x" + innerHeight + "+" + Math.round(scrollY) + (columnar() ? " columns+" + Math.round(strip().scrollLeft) : ""),
			ua: navigator.userAgent,
			page: "<!doctype html>\n" + page.outerHTML,
		});
		for (const t of trail()) body.append("step", t);
		postBug(b, body)
			.then((r) => (r.ok ? r.text() : Promise.reject()))
			.then(
				(n) => {
					bugSaid(b, "bug " + n + " filed");
					bugComment(b, n, note);
				},
				() => bugSaid(b, "failed"),
			);
	});

	// The build stamp counts the seconds since the binary was built. It is
	// looked up on each tick, since a doc's update replaces it.
	setInterval(() => {
		const ago = document.querySelector("p.built[data-built] > span");
		if (ago) ago.textContent = Math.max(0, Math.floor((Date.now() - Number(ago.parentNode.dataset.built)) / 1000));
	}, 1000);

	// The palette lists the commands the page offers, when the box's
	// first character is a colon: the page's own first, a listing's views
	// and sorts or a code page's views, then those every page has. What
	// follows the colon filters the list, by the start of a command's
	// name, then anywhere in it, then by its letters in order, so -t finds
	// ls -lt, then in what it does. The palette is the page's commands;
	// menus, buttons and links are shortcuts to some of them. Most
	// commands click their shortcut, which stays in the page in leet mode,
	// hidden; a command with run needs none. A command that stops or
	// deletes something asks for a second Enter. Files stay out: search
	// finds those.
	const sortWhat = { "": "details by name", r: "details by name, reversed", S: "details, largest first", rS: "details, smallest first",
		t: "details, newest first", rt: "details, oldest first" };
	const viewWhat = { flat: "the code", scopes: "the code with its scopes", tree: "the syntax tree", raw: "the file as it is on disk",
		gron: "the JSON as one line per value", current: "this page as it is now", commit: "this version's commit",
		rss: "this history as an RSS feed" };
	const commands = () => {
		const out = [];
		const names = new Set();
		// A command clicks el, or goes to href when it has one.
		const add = (name, what, el, danger, href) => {
			if (!el || names.has(name)) return;
			names.add(name);
			out.push({ name, what, el, danger: !!danger, href });
		};
		// A command of the palette's own runs run.
		const own = (name, what, run) => {
			if (names.has(name)) return;
			names.add(name);
			out.push({ name, what, run, danger: false });
		};
		const text = (el) => el.textContent.trim();
		for (const a of document.querySelectorAll("main li.cmds a")) add(text(a), a.matches(".history") ? "history" : text(a) === "ls" ? "names" : "details", a);
		for (const a of document.querySelectorAll("main li.flags a")) {
			const f = new URL(a.href).searchParams.get("details") || "";
			add("ls -l" + f, sortWhat[f] || "details", a);
		}
		// The details view names the sorts it offers, so either view lists
		// every one, by name and each key, each also reversed, but not the
		// view on screen.
		const ls = document.querySelector("main li.cmds [data-sorts]");
		if (ls)
			for (const k of ["", ...ls.dataset.sorts])
				for (const f of [k, "r" + k]) {
					const name = "ls -l" + f;
					if (!ls.matches("a") && name === text(ls)) continue;
					add(name, sortWhat[f], ls, false, f ? "?details=" + f : "?details");
				}
		for (const a of document.querySelectorAll("div.view a, a.now")) {
			const n = text(a);
			add(n, viewWhat[n] || (n.startsWith("as ") ? "this file " + n : n), a);
		}
		for (const a of document.querySelectorAll("span.menus > a")) add(text(a), viewWhat[text(a)] || text(a), a);
		const cols = document.querySelector("span.menus button.columns");
		if (cols) add("columns", document.documentElement.classList.contains("columns") ? "back to one column" : "read in columns that scroll sideways", cols);
		add("numbers", document.documentElement.classList.contains("numbers") ? "hide the blocks' numbers" : "number each block in the left margin", document.querySelector("button.numbers"));
		const latest = document.querySelector("details.latest > summary");
		if (latest) add("versions", "this page's versions", latest);
		// The history's link is the menu's last row, or its only one until
		// the menu loads. A listing has it in its views row, added above.
		const log = document.querySelector("details.latest :is(li.log, div.versions) > a");
		if (log) add(text(log), "history", log);
		const crumbs = [...document.querySelectorAll("header nav a")];
		if (crumbs.length) add("up", "to " + text(crumbs[crumbs.length - 1]), crumbs[crumbs.length - 1]);
		if (crumbs.length && crumbs[0].getAttribute("href") === "/") add("index", "the served trees", crumbs[0]);
		for (const b of document.querySelectorAll("details.colour button")) add("colour " + b.dataset.colour, b.title, b);
		for (const b of document.querySelectorAll("details.theme button")) add(b.dataset.theme, b.title, b);
		const box = document.querySelector("input[data-themes]");
		if (box) own("themes", "choose the colours of code, for light and for dark pages", () => location.assign(box.dataset.themes));
		for (const a of document.querySelectorAll("details.pdf a")) add("pdf " + text(a), "save this page as PDF, " + a.title, a);
		if (leet()) own("noob", "show the page's frame again", toggleMode);
		else own("leet", "show only the content and the box", toggleMode);
		add("copy", "copy the page's text", document.querySelector("button.copy"));
		add("share", "copy a link to what is selected, or to the page", document.querySelector("button.share"));
		const bug = document.querySelector("button.bug");
		if (bug) add("bug", bug.title.split(";")[0], bug);
		const stop = document.querySelector("header form button");
		if (stop) {
			if (stop.matches(".kill")) add("kill server", "stop this server", stop, true);
			else add("delete lock", "stop serving this tree", stop, true);
		}
		return out;
	};
	const cmdOf = new WeakMap();
	let armed = null;
	// disarm takes back the second Enter a stopping command asked for.
	const disarm = () => {
		if (!armed) return;
		armed.classList.remove("armed");
		armed.querySelector("span.what").textContent = cmdOf.get(armed).what;
		armed = null;
	};
	const showPalette = (q) => {
		const row = document.querySelector("div.search");
		if (!row) return;
		let ul = row.querySelector("ul.palette");
		if (!ul) {
			ul = document.createElement("ul");
			ul.className = "palette";
			row.append(ul);
		}
		q = q.trim().toLowerCase();
		const rank = (c) => {
			const n = c.name.toLowerCase();
			let at = 0;
			for (const ch of n) if (at < q.length && ch === q[at]) at++;
			return n.startsWith(q) ? 0 : n.includes(q) ? 1 : at === q.length ? 2 : c.what.toLowerCase().includes(q) ? 3 : -1;
		};
		const found = commands().map((c, i) => [rank(c), i, c]).filter(([r]) => r >= 0).sort((a, b) => a[0] - b[0] || a[1] - b[1]);
		armed = null;
		const rows = found.map(([, , c]) => {
			const li = document.createElement("li");
			const name = document.createElement("span");
			name.className = "name";
			name.textContent = c.name;
			const what = document.createElement("span");
			what.className = "what";
			what.textContent = c.what;
			li.append(name, what);
			cmdOf.set(li, c);
			return li;
		});
		if (!rows.length) {
			const li = document.createElement("li");
			li.className = "none";
			li.textContent = "no command matches";
			rows.push(li);
		}
		ul.replaceChildren(...rows);
		select(cmdOf.has(rows[0]) ? rows[0] : null);
	};
	const hidePalette = () => {
		const ul = document.querySelector("ul.palette");
		if (!ul) return;
		if (sel && ul.contains(sel)) select(null);
		armed = null;
		ul.remove();
	};
	const runCommand = (li) => {
		const c = cmdOf.get(li);
		if (!c) return;
		if (c.danger && armed !== li) {
			disarm();
			armed = li;
			li.classList.add("armed");
			li.querySelector("span.what").textContent = "Enter again to " + c.what;
			return;
		}
		clearSearch();
		if (c.run) c.run();
		else if (c.href) location.href = c.href;
		else c.el.click();
	};
	// The pointer runs a row too. Pressing it keeps focus in the box.
	document.addEventListener("mousedown", (e) => {
		if (e.target.closest && e.target.closest("ul.palette")) e.preventDefault();
	});
	document.addEventListener("click", (e) => {
		const li = e.target.closest && e.target.closest("ul.palette li");
		if (!li) return;
		// The click ends here, so a menu the command opens, eg versions,
		// does not take it for a click outside and close.
		e.stopImmediatePropagation();
		select(li);
		runCommand(li);
	});

	// The box holds the keyboard, so typing searches from anywhere: a key
	// that types, or Backspace during a search, goes to the box wherever
	// focus is. Up and Down move the highlight through what can be opened,
	// a listing's entries or a search's matches and results, and Enter
	// opens it, or the first one during a search. Left and Right stay with
	// the box's caret while it holds anything, the palette's colon too. An
	// empty box's caret has nowhere to go, so there Left goes up to the
	// last linked crumb and Right opens the highlighted entry. The views
	// row, ls, ls -l and <(git log), is one line: Left and Right move along
	// it before they go up or open, and Up and Down pass it in one step. In column
	// view they move a column instead, or in a listing with an entry
	// highlighted the highlight, and Left goes up from the first column. A
	// held key never goes up, so it stops at the first column and climbs
	// one level at most. Escape closes what is open and clears the query,
	// and with neither switches leet mode. With nothing to walk, Up, Down and Space
	// scroll the page as they would outside the box; during a search Space
	// types. Shift+Tab in the box enters the header at the crumb Left
	// goes to, or on the web address at the navigation box, so Delete
	// lock is never one key from the box; Escape on any
	// other focused control comes back to the box.
	// The index has no box and no listing: its entries are the trees of
	// every server, in tables, and the link to the online repos.
	const openMenu = () => document.querySelector("details.latest[open]");
	const entries = () => [...document.querySelectorAll("main ul.listing:not(.row) li:not(.flags) a, main table.locks td:first-child > a, main p.online > a")];
	const walkable = () =>
		palOn() ? [...document.querySelectorAll("ul.palette li:not(.none)")] : openMenu() ? [...openMenu().querySelectorAll("ol.versions a")] : (searching() ? [...document.querySelectorAll("div.found ul.web a"), ...matches, ...document.querySelectorAll("div.found ul:not(.web) a")] : entries())
			.filter((el) => el.offsetParent !== null);
	const up = () => {
		const crumbs = document.querySelectorAll("header nav a");
		if (!crumbs.length) return;
		try {
			sessionStorage.setItem(selKey, plain(location.href));
		} catch {}
		location.href = crumbs[crumbs.length - 1].href;
	};
	// sideways says el, or the text last clicked, lies in something that
	// scrolls sideways, eg a long line of code, whose arrows scroll it.
	const sideways = (el) => {
		const at = getSelection().anchorNode;
		for (let n = el !== document.body ? el : at; n && n !== document.body; n = n.parentNode)
			if (n.scrollWidth > n.clientWidth + 1 && /auto|scroll/.test(getComputedStyle(n).overflowX)) return true;
		return false;
	};
	document.addEventListener("keydown", (e) => {
		if (e.altKey || e.ctrlKey || e.metaKey || e.isComposing || e.defaultPrevented) return;
		const b = box();
		const inBox = !!b && e.target === b;
		if (b && e.key === "Escape" && e.target.matches("header form.go > input")) {
			e.preventDefault();
			return b.focus({ preventScroll: true });
		}
		if (!inBox && e.target.closest && e.target.closest("input, textarea, select, [contenteditable]")) return;
		if (inBox && e.key === "Tab" && e.shiftKey) {
			const go = document.querySelector("header form.go > input");
			if (go) {
				e.preventDefault();
				return go.focus();
			}
			const crumbs = document.querySelectorAll("header nav a");
			if (!crumbs.length) return;
			e.preventDefault();
			return crumbs[crumbs.length - 1].focus();
		}
		const q = searching();
		const presses = e.target.closest && e.target.closest("button, summary");
		if (b && !inBox && ((e.key.length === 1 && (e.key !== " " || (q && !presses))) || (e.key === "Backspace" && q))) {
			b.focus({ preventScroll: true });
			b.selectionStart = b.selectionEnd = b.value.length;
			return;
		}
		const walk = walkable();
		const i = walk.indexOf(sel);
		const views = (el) => (!q && el && el.closest("li.cmds")) || null;
		// across moves a listing's highlight to the entry beside it in the
		// next column, or the column before, as a file manager's columns
		// do: the one whose top is nearest. Past the last column it goes
		// to the last entry, before the first to the first.
		const across = (walk, k) => {
			const g = grid();
			const col = colOf(g, sel) + k;
			const top = sel.getBoundingClientRect().top;
			let best = null, dist = Infinity;
			for (const el of walk) {
				if (colOf(g, el) !== col) continue;
				const d = Math.abs(el.getBoundingClientRect().top - top);
				if (d < dist) (best = el), (dist = d);
			}
			select(best || walk[k > 0 ? walk.length - 1 : 0]);
		};
		switch (e.key) {
			case "ArrowDown":
			case "ArrowUp":
				disarm();
				if (walk.length) {
					const row = views(walk[i]);
					let to = i;
					if (e.key === "ArrowDown") {
						do to++;
						while (row && views(walk[to]) === row);
					} else {
						to = i < 0 ? walk.length - 1 : Math.max(i - 1, 0);
						// The row is entered at its first link, and is
						// the top, so Up in it stays.
						if (row) to = i;
						else while (to > 0 && views(walk[to]) && views(walk[to - 1]) === views(walk[to])) to--;
					}
					select(walk[to] || walk[Math.max(i, 0)]);
					if (b) b.focus({ preventScroll: true });
				} else if (columnar()) shift(e.key === "ArrowDown" ? 1 : -1);
				else if (inBox) scrollBy(0, e.key === "ArrowDown" ? 40 : -40);
				else return;
				break;
			case "ArrowLeft":
			case "ArrowRight":
				if (e.shiftKey || (b && b.value !== "") || document.querySelector("span.menus details[open]")) return;
				if (openMenu()) {
					if (e.key === "ArrowRight" && i >= 0) location.href = sel.href;
				} else if (views(walk[i])) {
					const to = walk[i + (e.key === "ArrowRight" ? 1 : -1)];
					if (views(to) === views(sel)) select(to);
					else if (e.repeat) break;
					else if (e.key === "ArrowLeft") up();
					else location.href = sel.href;
				} else if (columnar()) {
					const entry = listed() && walk.length && i >= 0;
					if (e.key === "ArrowLeft" && (entry ? colOf(grid(), sel) : atCol()) <= 0) {
						if (!e.repeat) up();
					} else if (entry) across(walk, e.key === "ArrowRight" ? 1 : -1);
					else shift(e.key === "ArrowRight" ? 1 : -1);
				} else if (!inBox && sideways(e.target)) return;
				else if (e.key === "ArrowLeft") {
					if (!e.repeat) up();
				} else if (i >= 0) location.href = sel.href;
				break;
			case "Enter": {
				if (inBox && palOn()) {
					if (walk.length) runCommand(i >= 0 ? sel : walk[0]);
					else askWord(b.value.slice(1).trim().toLowerCase());
					break;
				}
				if (!inBox && e.target.closest && e.target.closest("a, button, summary")) return;
				const to = i >= 0 ? sel : q ? walk[0] : null;
				if (!to) return;
				if (to.matches("a.reveal")) to.click();
				else if (to.matches("a")) location.href = to.href;
				else jump(to);
				break;
			}
			case "Escape":
				if (document.querySelector("span.menus details:is(.theme, .colour, .pdf, .more)[open]")) document.querySelector("span.menus details:is(.theme, .colour, .pdf, .more)[open]").open = false;
				else if (palOn()) clearSearch();
				else if (openMenu()) openMenu().open = false;
				else if (b && !inBox && document.activeElement !== document.body) b.focus({ preventScroll: true });
				else if (q) clearSearch();
				else if (b && !e.repeat) toggleMode();
				break;
			case " ":
				if (q || (!inBox && (presses || !columnar()))) return;
				if (columnar()) shift(e.shiftKey ? -screenful() : screenful());
				else scrollBy(0, (e.shiftKey ? -0.85 : 0.85) * innerHeight);
				break;
			// The page keys move column view by a window of columns, and
			// Home and End outside the box to either end; the box keeps
			// Home and End for its caret.
			case "PageDown":
			case "PageUp":
				if (!columnar()) return;
				shift(e.key === "PageDown" ? screenful() : -screenful());
				break;
			case "Home":
			case "End":
				if (inBox || !columnar()) return;
				shift(e.key === "End" ? Infinity : -Infinity);
				break;
			default:
				return;
		}
		e.preventDefault();
	});

	// The search row sticks to the window's top, and a code page's view
	// links stick below it. The search row's height, in --search-h, keeps
	// the links below it; both heights together, through --view-h, stop a
	// jump to a line or heading below them rather than under them. A doc's
	// live update brings a new body, so this runs again after it. It comes
	// before the jump to a range below, which must find the heights set.
	const measureBars = () => {
		const row = document.querySelector("div.search");
		const view = document.querySelector("div.view");
		const root = document.documentElement.style;
		// An empty box in leet mode gives up its row's height; the row is
		// measured whole, for when a key brings it back.
		if (row) row.classList.add("measure");
		root.setProperty("--search-h", (row ? row.offsetHeight : 0) + "px");
		if (row) row.classList.remove("measure");
		root.setProperty("--view-h", (view ? view.offsetHeight : 0) + "px");
		// A column's height caps an image's in column view; the search
		// row there stands at main's left edge, under the header's foot.
		fit();
		if (columnar()) {
			const m = strip();
			const head = masthead.find((el) => el.matches("header"));
			root.setProperty("--strip-left", m.getBoundingClientRect().left + grid().pad + "px");
			if (head) root.setProperty("--head-b", head.getBoundingClientRect().bottom + "px");
			root.setProperty("--cols-h", m.clientHeight + "px");
		}
	};
	addEventListener("resize", measureBars);
	document.addEventListener("DOMContentLoaded", measureBars);
	// fit spreads column view's columns across the window evenly: as
	// many as fit with spaces of at least 2em, and the width left over
	// split into equal spaces, one between each two columns and one at
	// each side, so the sides frame the text as a page's margins do. A
	// gap grows to 8em at most; past that the rest goes to the sides.
	// The stylesheet's own strip, a whole number of columns with gaps of
	// 2em, stands in without the script. The strip is 1px wider than its
	// columns and gaps, since Firefox lays out in sixtieths of a pixel
	// and could fit a column fewer in an exact width.
	// A listing's column is as wide as its widest entry, up to the page's
	// measure. Its columns pack from the window's left margin with gaps of
	// 2em, as ls packs them, and the width left over lies at the right.
	// Its strip spans the window rather than the body, whose width is the
	// page's. Its head, the masthead, the timeline line, the views row and
	// the search row, keeps the page's width, measured into --page-w, as in
	// one column; the columns under it start below it, see headGaps. The
	// strip is then cut to the columns the entries fill, so a short listing
	// does not sit at the left of a wide empty strip, but never narrower
	// than the head.
	const fit = () => {
		const b = document.body;
		if (!b) return;
		dropGaps();
		if (!columnar()) {
			for (const v of ["--colgap", "--strip", "--measure", "--page-w"]) b.style.removeProperty(v);
			if (!b.style.length) b.removeAttribute("style");
			return;
		}
		b.style.removeProperty("--colgap");
		const listing = listed();
		let pageW = 0;
		if (listing) {
			// The body's width in one column: its measure, or the window's
			// width less its padding when that is narrower.
			const bs = getComputedStyle(b);
			const most = bs.maxWidth.endsWith("px") ? parseFloat(bs.maxWidth) : Infinity;
			pageW = Math.min(most, document.documentElement.clientWidth - parseFloat(bs.paddingLeft) - parseFloat(bs.paddingRight));
			b.style.setProperty("--page-w", pageW + "px");
			// Measured in one column, since a list in columns spans them
			// all; main's columns are off for the measure.
			// The commands row and ls -l's sort flags wrap in a column, so
			// only the entries set its width; the rows are out of the measure.
			const m = strip();
			const rows = [...listing.querySelectorAll(":scope > li.cmds, :scope > li.flags")];
			m.style.columns = "auto";
			listing.style.width = "max-content";
			for (const li of rows) li.style.display = "none";
			const widest = listing.getBoundingClientRect().width;
			for (const el of [m, listing, ...rows]) {
				el.style.removeProperty(el === m ? "columns" : el === listing ? "width" : "display");
				if (!el.style.length) el.removeAttribute("style");
			}
			// A search's lines of text would make one column of the page's
			// width, so results stop at a doc's column: the page's width at
			// the entries' type.
			const small = parseFloat(getComputedStyle(listing.querySelector("ul.listing > li:not(.cmds)") || listing).fontSize) / (0.7 * parseFloat(bs.fontSize));
			const cap = listing.matches("div.found") ? pageW * Math.min(1, small) : b.clientWidth;
			b.style.setProperty("--measure", Math.min(Math.ceil(widest) + 1, cap) + "px");
		}
		const cs = getComputedStyle(b);
		const w = listing ? document.documentElement.clientWidth : b.clientWidth;
		const em = parseFloat(cs.fontSize);
		const m = parseFloat(cs.getPropertyValue("--measure"));
		if (!w || !m) return;
		const n = Math.max(1, Math.floor(listing ? (w - 1) / (m + 2 * em) : (w - 2 * em) / (m + 2 * em)));
		const gap = listing ? 2 * em : Math.max(2 * em, Math.min(8 * em, (w - n * m) / (n + 1)));
		const span = (k) => Math.max(Math.min(w - 2 * em, k * m + (k - 1) * gap + 1), listing ? pageW + 1 : 0) + "px";
		b.style.setProperty("--colgap", gap + "px");
		b.style.setProperty("--strip", span(n));
		if (!listing) return;
		headGaps(listing);
		const last = listing.lastElementChild;
		if (last) b.style.setProperty("--strip", span(Math.min(n, colOf(grid(), last) + 1)));
	};
	// headGaps starts each column under a listing's head below it: a gap
	// as tall as the head, down to the views row's foot, or to the first
	// entry's top where it has no views row, as an account's listing on
	// the web address, leads each column whose left edge the head reaches.
	// Columns past the head start at the window's top. Each gap is placed
	// after the one before, since a gap moves the entries after it.
	const headGaps = (listing) => {
		const g = grid();
		const pageW = parseFloat(getComputedStyle(document.body).getPropertyValue("--page-w")) || 0;
		if (!pageW) return;
		const views = listing.querySelector(":scope > li.cmds");
		const all = listing.matches("ul") ? [...listing.children] : [...listing.querySelectorAll("li, p")];
		const rows = all.filter((el) => !el.matches(".cmds") && el.getClientRects().length);
		if (!views && !rows.length) return;
		const foot = views ? views.getBoundingClientRect().bottom : rows[0].getBoundingClientRect().top;
		const mr = g.m.getBoundingClientRect();
		const h = foot - mr.top - (parseFloat(getComputedStyle(g.m).paddingTop) || 0);
		let i = 0;
		for (let c = 1; c * g.step < pageW; c++) {
			while (i < rows.length && colOf(g, rows[i]) < c) i++;
			if (i >= rows.length || colOf(g, rows[i]) !== c) break;
			const gap = document.createElement(rows[i].matches("li") ? "li" : "div");
			gap.className = "head-gap";
			gap.setAttribute("aria-hidden", "true");
			gap.style.height = h + "px";
			rows[i].before(gap);
		}
	};
	const dropGaps = () => {
		for (const gap of document.querySelectorAll("main .head-gap")) gap.remove();
	};

	// Column view: a doc's main is a strip of columns one window high that
	// scrolls sideways; the stylesheet lays it out. The view rests on whole
	// columns. The wheel moves it a column per turn in the turn's direction,
	// and a column more for each column's width the turn runs on. Up and
	// Down move a column, Space, PageDown and PageUp a window of columns,
	// Home and End to either end. A jump to a heading, a match or a
	// fragment puts its column first; a highlight moved by the keys brings
	// its column into view. The reader's place survives a toggle, a resize,
	// the fonts arriving and a live update: the first block that starts in
	// view keeps its place among the columns shown.
	// A page in column view has the class cols: a listing, and any other
	// page that takes the view while two of its columns fit, see sizeType.
	const strip = () => document.querySelector("body.cols > main");
	// While a search's results stand in for main out of column view, main
	// is hidden, so the view is not columnar then.
	const columnar = () => document.documentElement.classList.contains("columns") && !!strip() && !strip().hidden;
	// listed is a listing's list of entries in column view, which sets its
	// columns by the entries' width.
	// During a search it is the results, which stand in for the entries.
	const listed = () => (columnar() && document.body.classList.contains("dir") && (strip().querySelector(":scope > div.found") || strip().querySelector("ul.listing"))) || null;
	// The masthead is the build stamp and the header. In column view they
	// head the first column, so they move into main and scroll away with
	// it; out of it, and while the page prints, they go back above the
	// search row. The stylesheet hides them until they are in place.
	// printing is set from beforeprint to afterprint, since a print gets
	// the page and not the columns.
	let masthead = [];
	let printing = false;
	// A page that lost the class cols in a resize finds main by the
	// header it still holds.
	const mount = () => {
		const m = strip() || document.querySelector("body > main:has(> header)");
		if (!m) return (masthead = []);
		if (!masthead.length || !masthead[0].isConnected)
			masthead = [...document.querySelectorAll("body > p.built, body > header")];
		if (!masthead.length) return;
		if (columnar() && !printing) m.prepend(...masthead);
		else (document.querySelector("body > div.search") || m).before(...masthead);
	};
	// away marks the strip moved from its start, where the search row
	// leaves the header's foot for the window's top.
	const setAway = () => document.documentElement.classList.toggle("away", columnar() && strip().scrollLeft >= 1);
	const inColumns = (el) => columnar() && strip().contains(el) && !el.closest("details.latest");
	// grid is the strip's geometry: n columns show, each step apart, with
	// gap between them, and the last one starts at max. The width is
	// measured without the margin main reaches over for a doc's block
	// numbers, and unrounded, since clientWidth's whole pixels would set the
	// step off by a fraction that adds up over many columns.
	const grid = () => {
		const m = strip();
		const cs = getComputedStyle(m);
		const pad = parseFloat(cs.paddingLeft) || 0;
		const w = m.getBoundingClientRect().width - pad, gap = parseFloat(cs.columnGap) || 0, cw = Math.min(parseFloat(cs.columnWidth) || w, w);
		const n = Math.max(1, Math.floor((w + gap + 1) / (cw + gap)));
		const step = (w + gap) / n;
		return { m, n, step, gap, pad, max: Math.max(0, Math.round((m.scrollWidth - pad - w) / step)) };
	};
	// colOf is the column el starts in: that of its first piece with any
	// height, since a block split across columns has a piece in each. A
	// piece's left edge is at its column's, or indented into it; half a gap
	// of slack takes up the browsers' rounding of where columns fall.
	// A piece's content starts past its padding: a code line's span hangs
	// left of its column by the width of its number, and its padding
	// brings the text back, so the padding is counted.
	const colOf = (g, el) => {
		const r = [...el.getClientRects()].find((r) => r.height >= 1) || el.getBoundingClientRect();
		const pad = parseFloat(getComputedStyle(el).paddingLeft) || 0;
		return Math.floor((r.left + pad - g.m.getBoundingClientRect().left - g.pad + g.m.scrollLeft + g.gap / 2) / g.step);
	};
	const firstCol = (g) => Math.round(g.m.scrollLeft / g.step);
	const smooth = () => !matchMedia("(prefers-reduced-motion: reduce)").matches;
	// aim is the column a move is under way to, so a second key before the
	// first move ends goes on from there.
	let aim = null;
	let aimTimer = null;
	const go = (g, col, glide) => {
		col = Math.max(0, Math.min(g.max, col));
		aim = col;
		clearTimeout(aimTimer);
		aimTimer = setTimeout(() => (aim = null), 1000);
		g.m.scrollTo({ left: col * g.step, behavior: glide && smooth() ? "smooth" : "instant" });
	};
	const screenful = () => grid().n;
	const atCol = () => (aim === null ? firstCol(grid()) : aim);
	const shift = (k) => go(grid(), atCol() + k, true);
	// bring shows el's column: first when start is set, else only as far
	// as it takes.
	const bring = (el, start, glide) => {
		const g = grid();
		const c = colOf(g, el);
		const first = aim === null ? firstCol(g) : aim;
		if (start) go(g, c, glide);
		else if (c < first) go(g, c, glide);
		else if (c >= first + g.n) go(g, c - g.n + 1, glide);
	};
	// place is the reader's place: the first block of main that starts in
	// view, or past it when one block fills the view, and how many columns
	// from the view's first it starts. One column view
	// counts a block in view once its bottom is below the search row, and
	// it goes first again.
	// A listing's blocks are its entries and a code page's its lines, so
	// the place is kept to the entry or line, not to the list or the code
	// as a whole; there the first in view is found by halving, since a
	// code page may have many thousands of lines, all in order.
	const units = (m) =>
		document.body.classList.contains("dir") ? [...m.querySelectorAll("ul.listing > li")] : document.body.classList.contains("code") ? [...m.querySelectorAll("pre code > span")] : null;
	const blocksOf = (m) =>
		(units(m) || [...m.children]).filter((el) => !el.hidden && !masthead.includes(el) && !el.matches("p.cut-tail, div.keep-gap, p.unfound, div.found") && el.getClientRects().length);
	const place = () => {
		const m = strip() || (takesCols() && document.querySelector("body > main"));
		if (!m) return null;
		const many = units(m);
		const blocks = blocksOf(m);
		if (!columnar()) {
			const row = document.querySelector("div.search");
			const top = row ? row.getBoundingClientRect().bottom : 0;
			const el = blocks.find((el) => el.getBoundingClientRect().bottom > top);
			return el ? { el, into: 0 } : null;
		}
		const g = grid();
		const first = firstCol(g);
		let el = null;
		if (many) {
			let lo = 0, hi = blocks.length;
			while (lo < hi) {
				const mid = (lo + hi) >> 1;
				if (colOf(g, blocks[mid]) >= first) hi = mid;
				else lo = mid + 1;
			}
			el = blocks[lo] || null;
		} else el = blocks.find((el) => colOf(g, el) >= first);
		return el ? { el, into: colOf(g, el) - first } : null;
	};
	const restore = (at) => {
		if (!at || !at.el.isConnected) return;
		if (!columnar()) return at.el.scrollIntoView({ block: "start" });
		const g = grid();
		go(g, colOf(g, at.el) - at.into, false);
		aim = null;
	};
	// kept is the place to keep when the layout changes under the reader.
	let kept = null;
	// The browser restores the window's scroll when the reader comes back
	// to a page, but not a strip's, so each entry of the tab's history
	// keeps its place: the block's number and the columns before it.
	// back is the place of the entry the reader came back to, or null.
	const savePlace = () => {
		if (!columnar() || searching()) return;
		const i = kept ? blocksOf(strip()).indexOf(kept.el) : -1;
		if (i < 0) return;
		try {
			history.replaceState({ ...history.state, strip: [i, kept.into] }, "");
		} catch {}
	};
	const savedPlace = (state) => (state && Array.isArray(state.strip) ? state.strip : null);
	let back = savedPlace(history.state);
	const goBack = () => {
		if (!back || !columnar()) return false;
		const el = blocksOf(strip())[back[0]];
		if (!el) return false;
		restore({ el, into: back[1] });
		kept = place();
		return true;
	};
	document.addEventListener("scrollend", (e) => {
		if (e.target !== strip()) return;
		aim = null;
		// A resize moves the strip itself; the place from before it holds.
		if (resting) return;
		kept = place();
		savePlace();
	}, true);
	// A move through the history within the page fires popstate with the
	// entry's state, then hashchange, which puts the place back; a new
	// fragment's entry has no state yet.
	addEventListener("popstate", (e) => (back = savedPlace(e.state)));
	const setPressed = () => {
		const b = document.querySelector("span.menus button.columns");
		if (b) b.setAttribute("aria-pressed", document.documentElement.classList.contains("columns") ? "true" : "false");
	};
	// setColumns turns column view on or off and keeps the reader's place.
	// at is the place to keep, taken before a resize changed the layout.
	const setColumns = (on, at = place()) => {
		document.documentElement.classList.toggle("columns", on);
		sizeType();
		mount();
		aim = null;
		lastX = 0;
		setPressed();
		measureBars();
		placeResults();
		holdText();
		restore(at);
		lastX = columnar() ? strip().scrollLeft : 0;
		setAway();
		kept = place();
		settle();
	};
	document.addEventListener("click", (e) => {
		const b = e.target.closest && e.target.closest("span.menus button.columns");
		if (!b) return;
		const on = !document.documentElement.classList.contains("columns");
		// Where one column fits, the page is the same in both views, so it
		// stays where it is.
		const flat = !columnar(), y = scrollY;
		setColumns(on);
		if (flat && !columnar()) scrollTo(scrollX, y);
		try {
			if (on) localStorage.setItem(colsKey, "on");
			else localStorage.removeItem(colsKey);
		} catch {}
		hold();
	});
	// placeResults keeps a doc's search lines where the view can show
	// them: in column view at main's end, in its columns, else after main.
	// A listing's results stand in for its entries: in column view inside
	// main, in its columns, which keeps the view on while a query is typed;
	// else before main, which is hidden, as a list that scrolls down. left
	// is the reader's place in the listing, for when the search ends.
	let left = null;
	const placeResults = () => {
		const m = strip();
		if (!m) return;
		const instead = !filters() && !!document.querySelector("div.found");
		if (instead) {
			const cols = document.documentElement.classList.contains("columns");
			if (cols && !m.classList.contains("searched")) left = kept;
			m.hidden = !cols;
			m.classList.toggle("searched", cols);
			mount();
		}
		const lines = [...document.querySelectorAll("body > p.unfound, body > div.found, main > p.unfound, main > div.found")];
		if (m.hidden) m.before(...lines);
		else if (columnar()) m.append(...lines);
		else m.after(...lines);
		if (!instead || m.hidden) return;
		m.scrollLeft = lastX = 0;
		aim = null;
		measureBars();
		setAway();
	};
	// In column view the script holds text together where a column ends,
	// and spends white space at a column's foot to do it:
	// - A paragraph up to a third of a column high is never broken; it
	//   moves whole to the next column.
	// - A heading goes with the text it heads, and a run of headings with
	//   the block after the last: it never ends a column, and if that
	//   block breaks, at least three of its lines stand with the heading.
	//   Otherwise the heading moves to the next column, and the block
	//   follows it.
	// - A longer paragraph breaks with at least two lines on either side.
	//   Brave sees to that itself; Firefox ignores the stylesheet's
	//   widows and orphans, so there the script does it. A first line
	//   alone at a column's foot moves on. A last line alone at a column's
	//   top gets company: the paragraph is cut before the last line of
	//   the column before, at a word's start so no word splits, and the
	//   cut-off two lines move on together. The first part keeps its last
	//   line justified, so it reads as one paragraph.
	// Firefox also ignores a forced column break and the stylesheet's
	// break-after on headings, so a block moves on behind an empty div,
	// a gap that fills the rest of its column; the block's top margin
	// then falls at the break, where browsers drop it. A block moves
	// whole by break-inside: avoid, which both browsers honour.
	// unholdText undoes it all, and a cut paragraph comes back from a copy
	// taken before the cut: a search, a live update and a new layout each
	// start from the doc as it came, and holdText runs again once the layout
	// has settled. A search leaves the doc as it came, since its marks
	// hold ranges in the text. So does a print, which gets the page: a
	// gap would print as blank space and a cut paragraph as two.
	const keepsWidows = !!(window.CSS && CSS.supports && CSS.supports("widows", "2"));
	const wholes = new WeakMap();
	// A table whose words do not fit its column would lie over the next
	// one, so it takes a smaller type, down to 11px, and past that breaks
	// its words. fitTables sets it and unholdText undoes it.
	const fitted = new Set();
	const fitTables = () => {
		if (!columnar() || printing || !document.body.classList.contains("doc")) return;
		const m = strip();
		for (const t of m.querySelectorAll("table")) {
			const width = () => (t.getClientRects()[0] || { width: 0 }).width;
			const p = t.parentElement, ps = getComputedStyle(p);
			const room = p === m ? parseFloat(ps.columnWidth) : (p.getClientRects()[0] || { width: 0 }).width - parseFloat(ps.paddingLeft) - parseFloat(ps.paddingRight);
			const w = width();
			if (!w || room <= 0 || w <= room + 1) continue;
			fitted.add(t);
			const px = parseFloat(getComputedStyle(t).fontSize);
			t.style.fontSize = Math.max(Math.min(px, 11), Math.floor(((px * room) / w) * 10) / 10) + "px";
			if (width() > room + 1) t.classList.add("tight");
		}
	};
	// An element put back has no class attribute left, as it came, since a live update tells blocks apart by their markup.
	function unholdText() {
		for (const t of fitted) {
			t.style.removeProperty("font-size");
			t.classList.remove("tight");
			for (const a of ["style", "class"]) if (!t.getAttribute(a)) t.removeAttribute(a);
		}
		fitted.clear();
		for (const t of document.querySelectorAll("main :is(p.cut-tail, div.keep-gap)")) t.remove();
		for (const el of document.querySelectorAll("main :is(.cut-head, .keep-whole)")) {
			if (el.matches(".cut-head")) el.replaceChildren(...wholes.get(el));
			el.classList.remove("cut-head", "keep-whole");
			if (!el.classList.length) el.removeAttribute("class");
		}
	}
	// lineStart finds where the last line of r, a paragraph's piece in one
	// column, starts: the text node and offset of that line's first word.
	// The last line is the one the piece's last character sits on, since
	// a piece reaches down to its column's foot, below its last line.
	const lineStart = (p, r, lh) => {
		const walk = document.createTreeWalker(p, NodeFilter.SHOW_TEXT);
		const nodes = [];
		for (let n; (n = walk.nextNode()); ) nodes.push(n);
		const range = document.createRange();
		let at = null, line = null;
		for (let k = nodes.length - 1; k >= 0; k--) {
			const n = nodes[k];
			for (let i = n.data.length - 1; i >= 0; i--) {
				range.setStart(n, i);
				range.setEnd(n, i + 1);
				const q = range.getClientRects()[0];
				if (!q || q.left < r.left - 1 || q.right > r.right + 1 || q.top < r.top - 1 || q.bottom > r.bottom + 1) continue;
				const y = (q.top + q.bottom) / 2;
				line ??= y;
				if (y < line - lh / 2) {
					k = -1;
					break;
				}
				at = { node: n, offset: i };
			}
		}
		if (!at) return null;
		while (at.offset > 0 && !/\s/.test(at.node.data[at.offset - 1])) at.offset--;
		return at;
	};
	const pieces = (el) => [...el.getClientRects()].filter((r) => r.height >= 1);
	// A heading is an h1 to h6, or a paragraph that is all bold, which
	// notes use as one, eg **Pending / next.** above a list.
	const heading = (el) =>
		/^H[1-6]$/.test(el.tagName) ||
		(el.tagName === "P" && el.children.length === 1 && el.firstElementChild.matches("strong, b") && el.textContent.trim() === el.firstElementChild.textContent.trim());
	const lineOf = (el) => {
		const cs = getComputedStyle(el);
		return parseFloat(cs.lineHeight) || parseFloat(cs.fontSize) * 1.2;
	};
	// push moves el to the next column: a gap before it fills the rest of
	// its column, foot being where the column's text ends. The gap stops
	// short of the foot by under a pixel, so no sliver of it reaches the
	// next column.
	const push = (el, foot) => {
		const gap = document.createElement("div");
		gap.className = "keep-gap";
		gap.setAttribute("aria-hidden", "true");
		el.before(gap);
		gap.style.height = Math.max(0, Math.floor(foot - gap.getBoundingClientRect().top)) + "px";
	};
	const cut = (p, r, lh) => {
		const at = lineStart(p, r, lh);
		if (!at || (at.node === p.firstChild && at.offset === 0)) return p.classList.add("keep-whole");
		wholes.set(p, [...p.childNodes].map((n) => n.cloneNode(true)));
		const range = document.createRange();
		range.setStart(at.node, at.offset);
		range.setEndAfter(p.lastChild);
		const tail = p.cloneNode(false);
		tail.removeAttribute("id");
		tail.removeAttribute("data-block");
		tail.classList.add("cut-tail");
		tail.append(range.extractContents());
		p.classList.add("cut-head");
		p.after(tail);
	};
	function holdText() {
		unholdText();
		fitTables();
		if (!columnar() || searching() || printing || !document.body.classList.contains("doc")) return;
		const m = strip();
		const cs = getComputedStyle(m);
		const mr = m.getBoundingClientRect();
		const head = mr.top + parseFloat(cs.borderTopWidth) + parseFloat(cs.paddingTop);
		const foot = mr.top + parseFloat(cs.borderTopWidth) + m.clientHeight - parseFloat(cs.paddingBottom);
		const third = (foot - head) / 3;
		const shown = (el) => !el.hidden && el.getClientRects().length && !el.closest("div.found, header") && !el.matches("p.unfound, p.built, p.cut-tail, div.keep-gap");
		const next = (el) => {
			let n = el.nextElementSibling;
			while (n && (!shown(n) || heading(n))) n = n.nextElementSibling;
			return n;
		};
		// Every short paragraph is held whole at once, broken or not:
		// holding one that is not broken changes nothing. Each is measured
		// unbroken, since a broken paragraph's piece can reach down to its
		// column's foot in Firefox: all are held, read in one layout, and
		// those over a third let go. What is left moves one block at a
		// time, since each move shifts what follows and the browser lays
		// the columns out again before the next is measured; that is slow
		// in Firefox, so the moves are kept few.
		const paras = [...m.querySelectorAll("p")].filter(shown);
		for (const p of paras) p.classList.add("keep-whole");
		const tall = paras.map((p) => pieces(p).reduce((a, q) => a + q.height, 0) > third);
		paras.forEach((p, i) => {
			if (!tall[i]) return;
			p.classList.remove("keep-whole");
			if (!p.classList.length) p.removeAttribute("class");
		});
		// Each move can part a heading the pass has already passed, so the
		// pass runs again until nothing moves, three times at most. A block
		// once moved stays so.
		for (let pass = 0; pass < 3; pass++) {
			let moved = false;
			const els = [...m.querySelectorAll("h1, h2, h3, h4, h5, h6, p")].filter(shown);
			for (const el of els) {
				if (!el.isConnected || !shown(el)) continue;
				if (heading(el)) {
					// Only the first of a run of headings moves; the rest follow.
					const prev = el.previousElementSibling;
					if (prev && heading(prev)) continue;
					const n = next(el);
					const r = el.getBoundingClientRect();
					if (!n || r.top <= head + 1) continue;
					const ps = pieces(n);
					if (!ps.length) continue;
					const total = ps.reduce((a, q) => a + q.height, 0);
					const lh = lineOf(n);
					const parted = Math.abs(ps[0].left - r.left) > 1;
					const few = ps.length > 1 && ps[0].height < Math.min(total, 3 * lh) - 1;
					if (parted || few) {
						push(el, foot);
						moved = true;
					}
					continue;
				}
				if (keepsWidows || el.matches(".keep-whole")) continue;
				let ps = pieces(el);
				if (ps.length < 2) continue;
				const lh = lineOf(el);
				if (ps[0].height < lh * 1.5) {
					push(el, foot);
					moved = true;
					ps = pieces(el);
					if (ps.length < 2) continue;
				}
				const last = ps[ps.length - 1];
				if (last.height < lh * 1.5) {
					cut(el, ps[ps.length - 2], lh);
					moved = true;
				}
			}
			if (!moved) break;
		}
	}
	// The wheel's vertical turn moves the strip, wherever the pointer is,
	// unless a box under it scrolls on its own, eg the palette. A turn
	// runs until the wheel rests for 250 ms. A turn under 16 px moves
	// nothing, so a resting finger on a touchpad does not. Sideways turns
	// and Shift stay the browser's, and Ctrl zooms.
	let turnFrom = null, turned = 0, turnTimer = null;
	document.addEventListener("wheel", (e) => {
		if (!columnar() || e.ctrlKey || e.shiftKey || Math.abs(e.deltaX) >= Math.abs(e.deltaY)) return;
		const g = grid();
		for (let el = e.target; el && el !== g.m && el !== document.body; el = el.parentElement)
			if (el.scrollHeight > el.clientHeight && /auto|scroll/.test(getComputedStyle(el).overflowY)) return;
		e.preventDefault();
		if (turnFrom === null) {
			turnFrom = aim === null ? firstCol(g) : aim;
			turned = 0;
		}
		turned += e.deltaY * (e.deltaMode === 1 ? 40 : e.deltaMode === 2 ? g.m.clientWidth : 1);
		const dead = 16;
		const k = Math.abs(turned) < dead ? 0 : Math.sign(turned) * (1 + Math.floor((Math.abs(turned) - dead) / g.step));
		const to = Math.max(0, Math.min(g.max, turnFrom + k));
		if (to !== aim) go(g, to, true);
		clearTimeout(turnTimer);
		turnTimer = setTimeout(() => (turnFrom = null), 250);
	}, { passive: false });
	// A fragment, on load or later, puts its target's column first.
	const toFragment = () => {
		if (goBack()) return;
		if (!columnar() || !location.hash || location.hash.startsWith("#:~:")) return;
		let el = null;
		try {
			const r = rangeOf(location.hash);
			el = blockOf(location.hash) || document.getElementById(r ? "L" + r[0] : decodeURIComponent(location.hash.slice(1)));
		} catch {}
		if (el && inColumns(el)) bring(el, true, false);
		kept = place();
	};
	addEventListener("hashchange", toFragment);
	// The layout changes under the reader when the window resizes, when
	// the fonts arrive and when a doc updates in place.
	const keepPlace = () => {
		if (!columnar()) return;
		// The fonts arriving change the text's size, so the type is weighed again.
		if (sizeType()) return setColumns(true, kept);
		measureBars();
		holdText();
		restore(kept);
		kept = place();
	};
	// While the window keeps changing size the text is let go, so a drag
	// is not held up laying it out; it is held again once the size has
	// rested for 200 ms.
	let resting = null;
	addEventListener("resize", () => {
		if (!columnar() || printing) return;
		if (!resting) unholdText();
		clearTimeout(resting);
		restore(kept);
		resting = setTimeout(() => {
			resting = null;
			keepPlace();
		}, 200);
	});
	// A print lays the page out for paper, so the text is let go and the
	// masthead goes back above the search row before it, and both return
	// after.
	addEventListener("beforeprint", () => {
		printing = true;
		unholdText();
		mount();
	});
	addEventListener("afterprint", () => {
		printing = false;
		mount();
		keepPlace();
	});
	document.addEventListener("DOMContentLoaded", () => {
		setPressed();
		if (!columnar()) return;
		mount();
		measureBars();
		holdText();
		goBack();
		// A highlight restored on load was brought into view before the
		// columns had their width; bring it again.
		if (sel && inColumns(sel)) bring(sel, false, false);
		kept = place();
		if (document.fonts) document.fonts.ready.then(() => (location.hash ? toFragment() : keepPlace()));
	});
	addEventListener("load", toFragment);

	// The origin link keeps the lines marked, eg #L10-L12, since the web
	// address numbers a file's lines as the checkout does. It and the
	// checkout link carry the colour mode, which the top of this script
	// takes over there. pointerdown comes before a middle click or a
	// browser's menu opens the link, and click covers the keys.
	const carry = (e) => {
		const a = e.target.closest && e.target.closest("span.menus > :is(a.origin, a.checkout)");
		if (!a) return;
		const lines = a.matches(".origin") && /^#L\d+(-L\d+)?$/.test(location.hash) ? location.hash + "&" : "";
		a.hash = lines + "theme=" + (document.documentElement.dataset.theme || "system");
	};
	document.addEventListener("pointerdown", carry);
	document.addEventListener("click", carry);
	// So does the link to the forge, in the forge's form; a click after
	// the mark is cleared drops them again.
	document.addEventListener("click", (e) => {
		const a = e.target.closest && e.target.closest("span.menus > a.forge");
		if (a) a.hash = a.dataset.lines && /^#L\d+(-L\d+)?$/.test(location.hash) ? forgeLines(location.hash, a.dataset.lines) : "";
	});

	// A line's number marks the line and puts it in the address, eg #L42;
	// clicking the marked line's number again clears both. An empty
	// fragment unmarks the line, since replaceState alone leaves :target
	// as it was; the scroll position is kept, and the bare # dropped.
	document.addEventListener("click", (e) => {
		const a = e.target.closest && e.target.closest("pre.numberSource code > span > a:first-child");
		if (!a || a.getAttribute("href") !== location.hash) return;
		e.preventDefault();
		const x = scrollX, y = scrollY;
		location.hash = "";
		scrollTo(x, y);
		history.replaceState(history.state, "", location.pathname + location.search);
		hold();
	});

	// A code page's boxes are links to their lines. A click on a box,
	// where no inner box lies, marks the box and the boxes in it and puts
	// its lines in the address, eg #L482-L520; a click on the marked box
	// clears both. The box under the pointer is tinted, so it shows what a
	// click marks. Boxes take no pointer events, so the hit test is by
	// geometry, measured once against the pre, which scrolls sideways.
	// A file committed and unchanged since gets its address pinned to that
	// commit's version, eg @261024.4/main.go, so the range names these
	// lines after the file changes; the timeline marks that version with
	// data-also only when the file is clean. A range in the address marks
	// lines on any numbered page, and one box when it matches one.
	const rangeOf = (hash) => {
		const m = /^#L(\d+)-L(\d+)$/.exec(hash);
		return m && +m[1] <= +m[2] ? [+m[1], +m[2]] : null;
	};
	const cssNum = (el, v) => +el.style.getPropertyValue(v);
	let boxes = null;
	const measure = (pre) => {
		if (boxes) return boxes;
		const p = pre.getBoundingClientRect();
		boxes = [...pre.querySelectorAll("i.scope")].map((el) => {
			const r = el.getBoundingClientRect();
			const first = +el.parentElement.id.slice(1);
			const leaf = el.classList.contains("leaf");
			return {
				el, leaf, first, last: leaf ? first : first + cssNum(el, "--r") - 1,
				c: cssNum(el, "--c"), w: cssNum(el, "--w"), d: cssNum(el, "--d"),
				left: r.left - p.left, right: r.right - p.left, top: r.top - p.top, bottom: r.bottom - p.top,
			};
		});
		return boxes;
	};
	addEventListener("resize", () => (boxes = null));
	const boxAt = (pre, x, y) => {
		if (pre.classList.contains("filtering")) return (boxes = null);
		const p = pre.getBoundingClientRect();
		x -= p.left;
		y -= p.top;
		let best = null;
		for (const b of measure(pre))
			if (!b.leaf && (!best || b.d > best.d) && x >= b.left && x < b.right && y >= b.top && y < b.bottom) best = b;
		return best;
	};
	let hovered = null;
	const hover = (b) => {
		if (hovered === b) return;
		if (hovered) hovered.el.classList.remove("hover");
		hovered = b;
		if (b) b.el.classList.add("hover");
	};
	let moved = null;
	document.addEventListener("pointermove", (e) => {
		const pre = e.target.closest && e.target.closest("pre.scopes");
		if (!pre) return hover(null);
		if (moved) return (moved = e);
		moved = e;
		requestAnimationFrame(() => {
			hover(boxAt(pre, moved.clientX, moved.clientY));
			moved = null;
		});
	});
	// A doc's block is marked as a line is, by its number, eg #P12, whether
	// the numbers show or not. A number on a span marks the text it is
	// for, the item around it or the raw HTML after it, and one on a cell
	// marks its table.
	const blockOf = (hash) => {
		const m = /^#P(\d+)$/.exec(hash);
		return m && kind() === "doc" ? document.querySelector('main [data-block="' + +m[1] + '"]') : null;
	};
	const unmark = () => {
		for (const el of document.querySelectorAll(".marked")) {
			el.classList.remove("marked");
			if (!el.classList.length) el.removeAttribute("class");
		}
	};
	const showRange = () => {
		unmark();
		const block = blockOf(location.hash);
		if (block) {
			const around = block.matches("span") ? block.closest("li, dd") || block.nextElementSibling : block.matches("th, td") ? block.closest("table") : block;
			return (around || block).classList.add("marked");
		}
		const r = rangeOf(location.hash);
		if (!r) return;
		const pre = document.querySelector("pre.scopes");
		const box = pre && measure(pre).find((b) => !b.leaf && b.first === r[0] && b.last === r[1]);
		if (box) {
			for (const b of boxes)
				if (b.first >= box.first && b.last <= box.last && b.c >= box.c && b.c + b.w <= box.c + box.w) b.el.classList.add("marked");
			return;
		}
		for (let n = r[0]; n <= r[1]; n++) {
			const line = document.getElementById("L" + n);
			if (line && line.matches("pre.numberSource code > span")) line.classList.add("marked");
		}
	};
	// The navigation box holds the page's path, so it follows the
	// address when a range pins it to a version, and back. It escapes the
	// marks navPath in webpage.go does.
	const followAddress = () => {
		const go = document.querySelector("header form.go > input");
		if (!go) return;
		const root = new URL(go.form.action).pathname;
		if (location.pathname.startsWith(root)) go.value = decodeURIComponent(location.pathname.slice(root.length)).replace(/[%#?]/g, (c) => encodeURIComponent(c));
	};
	const pin = (hash) => {
		const d = document.querySelector("details.latest");
		if (!d || d.dataset.here || pinnedFrom) return;
		versions(d)
			.then(() => {
				const li = d.querySelector("ol.versions li[data-also]");
				if (!li || location.hash !== hash) return;
				// The pin names the lines; it does not move the reader.
				// Relative links, eg the views' ?raw, would resolve
				// against the version, so they are made absolute first.
				for (const a of document.querySelectorAll("a[href]")) {
					const h = a.getAttribute("href");
					if (!/^([a-z][a-z0-9+.-]*:|\/|#)/i.test(h)) a.setAttribute("href", a.href);
				}
				pinnedFrom = location.pathname;
				history.replaceState(history.state, "", li.dataset.also + location.search + hash);
				followAddress();
			})
			.catch(() => {});
	};
	const markRange = (hash) => {
		const x = scrollX, y = scrollY;
		// A line marked by its number is :target, which only a new
		// fragment clears.
		if (document.querySelector(":target")) location.hash = "";
		let path = location.pathname;
		if (!hash && pinnedFrom) {
			path = pinnedFrom;
			pinnedFrom = null;
		}
		history.replaceState(history.state, "", path + location.search + hash);
		followAddress();
		scrollTo(x, y);
		showRange();
		if (hash) pin(hash);
	};
	document.addEventListener("click", (e) => {
		const pre = e.target.closest && e.target.closest("pre.scopes");
		if (!pre || e.target.closest("a") || !getSelection().isCollapsed) return;
		const b = boxAt(pre, e.clientX, e.clientY);
		if (!b) return;
		const hash = "#L" + b.first + "-L" + b.last;
		markRange(location.hash === hash ? "" : hash);
		hold();
	});
	// A click on a block's number, which its ::before draws, marks the
	// block and puts the number in the address.
	document.addEventListener("click", (e) => {
		const el = kind() === "doc" && e.target.closest && e.target.closest("main [data-block]");
		if (!el || !document.documentElement.classList.contains("numbers")) return;
		const cs = getComputedStyle(el, "::before");
		const r = el.getClientRects()[0];
		const x = r ? e.clientX - r.left - parseFloat(cs.left) : -1;
		if (cs.position !== "absolute" || !(x >= 0 && x <= parseFloat(cs.width))) return;
		e.preventDefault();
		// A quick second click selects the text beside the number.
		getSelection().removeAllRanges();
		const hash = "#P" + el.dataset.block;
		markRange(location.hash === hash ? "" : hash);
		hold();
	});
	addEventListener("hashchange", () => {
		showRange();
		const block = blockOf(location.hash);
		if (block && !columnar()) block.scrollIntoView({ block: "start" });
	});
	document.addEventListener("DOMContentLoaded", () => {
		const block = blockOf(location.hash);
		if (block) {
			showRange();
			if (!columnar()) block.scrollIntoView({ block: "start" });
			return;
		}
		const r = rangeOf(location.hash);
		if (!r) return;
		showRange();
		const line = document.getElementById("L" + r[0]);
		if (line && inColumns(line)) bring(line, true, false);
		else if (line) line.scrollIntoView({ block: "start" });
	});

	// The copy button copies the page's text: what lies under the search
	// box as the browser lays it out, without the program's own lines, the
	// view links, line numbers or what a search hides. Lines marked by a
	// range in the address copy alone, and a doc copies its Markdown, from
	// ?raw. It copies through the clipboard API where the origin is
	// secure, else through a selection, which works on any origin.
	const pageText = () => {
		const main = document.querySelector("main");
		if (!main) return "";
		document.body.classList.add("copying");
		const text = main.innerText;
		document.body.classList.remove("copying");
		return text.replace(/\s+$/, "") + "\n";
	};
	const rangeText = () => {
		const r = rangeOf(location.hash);
		if (!r) return null;
		const lines = [];
		for (let n = r[0]; n <= r[1]; n++) {
			const line = document.getElementById("L" + n);
			if (!line || !line.matches("pre.numberSource code > span")) return null;
			lines.push(line.textContent);
		}
		return lines.join("\n") + "\n";
	};
	// A doc's Markdown is fetched when the pointer or focus reaches the
	// button, so the click writes at once: a browser lets a click write
	// the clipboard only for a moment after it. A doc that changes in
	// place is fetched again on the next approach.
	let source = null;
	const docSource = () => {
		if (!source)
			source = fetch((pinnedFrom || location.pathname) + "?raw", { cache: "no-store" })
				.then((r) => (r.ok ? r.text() : Promise.reject()))
				.catch(() => {
					source = null;
					return Promise.reject();
				});
		return source;
	};
	const approach = (e) => {
		if (kind() === "doc" && e.target.closest && e.target.closest("button.copy")) {
			source = null;
			docSource().catch(() => {});
		}
	};
	document.addEventListener("pointerover", approach);
	document.addEventListener("focusin", approach);
	// clip writes text to the clipboard for the button btn. The more menu
	// that holds it closes, and the menu's line says how it went for a
	// moment, so a copy from the palette shows there too.
	let wordTimer = null;
	const clip = (btn, text) => {
		const menu = btn.closest("details.more");
		const line = menu.querySelector("summary");
		menu.open = false;
		const done = (ok) => {
			clearTimeout(wordTimer);
			line.textContent = ok ? "copied" : "failed";
			wordTimer = setTimeout(() => (line.textContent = "more"), 1500);
			hold();
		};
		const bySelection = (text) => {
			const t = document.createElement("textarea");
			t.value = text;
			t.style.position = "fixed";
			t.style.opacity = "0";
			document.body.append(t);
			t.select();
			let ok = false;
			try {
				ok = document.execCommand("copy");
			} catch {}
			t.remove();
			done(ok);
		};
		const write = (text) => {
			if (navigator.clipboard && window.isSecureContext)
				navigator.clipboard.writeText(text).then(() => done(true), () => bySelection(text));
			else bySelection(text);
		};
		if (typeof text === "string") write(text);
		else text.then(write, () => done(false));
	};
	document.addEventListener("click", (e) => {
		const btn = e.target.closest && e.target.closest("button.copy");
		if (!btn) return;
		const lines = rangeText();
		if (lines !== null) return clip(btn, lines);
		if (kind() === "doc") return clip(btn, docSource());
		clip(btn, pageText());
	});

	// The share button copies a link to what is selected: lines selected
	// or marked on a numbered page, eg #L3-L26, pinned to the commit's
	// version when the file is committed and unchanged since, as a box's
	// link is; other selected text as a text fragment, #:~:text=, which
	// browsers scroll to and highlight; else the page itself, which on a
	// commit page may be a declaration's page. The link has the address
	// the page came from, so on a share it reaches other machines and on
	// loopback only this one. The version menu that pinning reads loads as
	// the pointer reaches the button, since a click may write the
	// clipboard only at once.
	const numbered = (node) => {
		const el = node && (node.nodeType === 1 ? node : node.parentElement);
		const line = el && el.closest("pre.numberSource code > span");
		return line && /^L\d+$/.test(line.id) ? +line.id.slice(1) : null;
	};
	const selectedLines = () => {
		const sel = getSelection();
		if (!sel || sel.isCollapsed) return null;
		const a = numbered(sel.anchorNode), b = numbered(sel.focusNode);
		if (a === null || b === null) return null;
		return a === b ? "#L" + a : "#L" + Math.min(a, b) + "-L" + Math.max(a, b);
	};
	const fragmentText = () => {
		const sel = getSelection();
		const main = document.querySelector("main");
		if (!sel || sel.isCollapsed || !main || !main.contains(sel.anchorNode)) return null;
		const words = sel.toString().trim().split(/\s+/).filter(Boolean);
		if (!words.length) return null;
		// Commas and dashes are the syntax's own, so they are escaped too.
		const enc = (ws) => encodeURIComponent(ws.join(" ")).replace(/-/g, "%2D");
		if (words.length <= 8) return "#:~:text=" + enc(words);
		return "#:~:text=" + enc(words.slice(0, 4)) + "," + enc(words.slice(-4));
	};
	const pinnedPath = () => {
		if (pinnedFrom) return location.pathname;
		const d = document.querySelector("details.latest");
		const li = d && !d.dataset.here && d.querySelector("ol.versions li[data-also]");
		return li ? li.dataset.also : location.pathname;
	};
	const withoutQuery = () => {
		const rest = location.search.slice(1).split("&").filter((s) => s && s !== "q" && !s.startsWith("q="));
		return rest.length ? "?" + rest.join("&") : "";
	};
	// On the web address the link is the forge's own, at the commit the
	// page shows, which opens in any browser; lines take the forge's form.
	const forgeLines = (hash, style) => {
		const [, a, b] = /^#L(\d+)(?:-L(\d+))?$/.exec(hash);
		if (style === "gitlab") return "#L" + a + (b ? "-" + b : "");
		if (style === "bitbucket") return "#lines-" + a + (b ? ":" + b : "");
		return hash;
	};
	const shareURL = (btn) => {
		const lines = selectedLines() || (/^#L\d+(-L\d+)?$/.test(location.hash) ? location.hash : null);
		const forge = btn.dataset.forge;
		if (forge) {
			if (lines) return forge + forgeLines(lines, btn.dataset.lines);
			return forge + (fragmentText() || "");
		}
		if (lines) return location.origin + pinnedPath() + withoutQuery() + lines;
		const text = fragmentText();
		if (text) return location.origin + location.pathname + withoutQuery() + text;
		return location.href;
	};
	const nearShare = (e) => {
		const d = document.querySelector("details.latest");
		if (d && e.target.closest && e.target.closest("button.share")) versions(d).catch(() => {});
	};
	document.addEventListener("pointerover", nearShare);
	document.addEventListener("focusin", nearShare);
	// A click on the button, or on the more menu that holds it, would
	// collapse the selection before it is read, so both keep the pointer
	// from taking focus.
	document.addEventListener("mousedown", (e) => {
		if (e.target.closest && e.target.closest("button.share, details.more > summary")) e.preventDefault();
	});
	document.addEventListener("click", (e) => {
		const btn = e.target.closest && e.target.closest("button.share");
		if (btn) clip(btn, shareURL(btn));
	});

	// The top line opens the timeline, the menu of the page's versions.
	// It loads from ?timeline when the pointer first comes over the line,
	// so it is there when it opens, or on opening. The version shown is marked and
	// highlighted, so Up and Down walk from it and Enter opens one; Escape
	// or a click outside closes it.
	// versions loads the menu once and returns the load, which a pin
	// waits for; a failed load is tried again next time.
	const loads = new WeakMap();
	const versions = (d) => {
		if (!loads.has(d))
			loads.set(
				d,
				fetch(d.dataset.timeline)
					.then((r) => (r.ok ? r.text() : Promise.reject()))
					.then((html) => {
						const got = new DOMParser().parseFromString(html, "text/html").querySelector("ol.versions");
						const slot = d.querySelector("div.versions");
						if (!got || !slot) return Promise.reject();
						slot.replaceWith(document.adoptNode(got));
						markHere(d);
					})
					.catch(() => {
						loads.delete(d);
						return Promise.reject();
					}),
			);
		return loads.get(d);
	};
	const markHere = (d) => {
		const at = d.dataset.here || location.pathname;
		const here = [...d.querySelectorAll("ol.versions a")].find(
			(a) => (a.pathname === at && !a.search) || a.parentElement.dataset.also === at,
		);
		if (!here) return;
		here.parentElement.classList.add("here");
		if (d.open) {
			select(here);
			here.parentElement.scrollIntoView({ block: "nearest" });
		}
	};
	// A listing's line says … when git status took too long for the page;
	// its word, current or changed, comes from ?state once the page shows.
	const fillState = () => {
		const s = document.querySelector("details.latest span.state[data-state]");
		if (!s) return;
		fetch(s.dataset.state)
			.then((r) => (r.ok ? r.text() : Promise.reject()))
			.then((word) => {
				const sum = s.closest("summary");
				s.textContent = word;
				s.removeAttribute("data-state");
				if (sum) sum.setAttribute("aria-label", sum.getAttribute("aria-label").replace("…", word));
			})
			.catch(() => {});
	};
	document.addEventListener("DOMContentLoaded", fillState);
	// A repo's page on the web address that says fetching asks ?status,
	// which answers once the fetch has ended: with nothing, or with why
	// it failed. A fetch that brought a new commit reloads the page too.
	const fillStatus = () => {
		const s = document.querySelector("header span.age[data-status]");
		if (!s) return;
		fetch(s.dataset.status, { cache: "no-store" })
			.then((r) => (r.ok ? r.text() : Promise.reject()))
			.then((word) => {
				if (!s.isConnected) return;
				if (word === "fetching") return fillStatus();
				s.removeAttribute("data-status");
				s.textContent = word;
				if (!word) s.remove();
			})
			.catch(() => {});
	};
	document.addEventListener("DOMContentLoaded", fillStatus);
	document.addEventListener("pointerover", (e) => {
		const d = e.target.closest && e.target.closest("details.latest");
		if (d) versions(d).catch(() => {});
	});
	document.addEventListener("click", (e) => {
		const d = openMenu();
		if (d && !d.contains(e.target)) d.open = false;
	});

	// A history's fold loads its commit's diff from the commit page the
	// first time it opens. toggle does not bubble, so it is caught on the
	// way down.
	document.addEventListener("toggle", (e) => {
		const d = e.target;
		if (d.matches && d.matches("details.latest")) {
			if (!d.open) return select(null);
			versions(d).catch(() => {});
			return markHere(d);
		}
		if (!d.open || !d.dataset || !d.dataset.diff || d.dataset.loaded) return;
		d.dataset.loaded = "1";
		fetch(d.dataset.diff)
			.then((r) => r.text())
			.then((html) => {
				const got = new DOMParser().parseFromString(html, "text/html").querySelector("div.diffs");
				const slot = d.querySelector("div.diffs");
				if (got && slot) slot.replaceWith(document.adoptNode(got));
			})
			.catch(() => delete d.dataset.loaded);
	}, true);

	// A link another site sent to a repo not yet read lands on a page
	// that asks first; its read button keeps the link's fragment, eg the
	// lines it marks, which the redirect after the post carries on.
	document.addEventListener("DOMContentLoaded", () => {
		if (kind() !== "confirm" || !location.hash) return;
		const f = document.querySelector("main form");
		if (f) f.action = f.action.split("#")[0] + location.hash;
	});

	// A commit page shows its plain diff at once and asks for the semantic
	// one after: the declarations the commit changed above the diff, and
	// the changed tokens marked within it. A search on the page runs again
	// over the new diff.
	document.addEventListener("DOMContentLoaded", () => {
		const unread = document.querySelector("div.semantic[data-src]");
		if (!unread) return;
		fetch(unread.dataset.src)
			.then((r) => r.text())
			.then((html) => {
				const got = new DOMParser().parseFromString(html, "text/html");
				const sem = got.querySelector("div.semantic");
				const diffs = got.querySelector("div.diffs");
				const old = document.querySelector("main div.diffs");
				if (!sem || !diffs || !old) return;
				unread.replaceWith(document.adoptNode(sem));
				old.replaceWith(document.adoptNode(diffs));
				if (searching() && filters()) filterPage(box().value.trim());
			})
			.catch(() => unread.remove());
	});
})();
