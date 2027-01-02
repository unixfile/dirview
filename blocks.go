package dirview

import (
	"bytes"
	"fmt"
	"html/template"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"syscall"

	"github.com/yuin/goldmark/ast"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// blockAttr holds a block's number in the page; the stylesheet draws it in
// the left margin when the reader asks for numbers.
const blockAttr = "data-block"

// parseDoc parses a doc and numbers its blocks, for the page and for
// --block alike, so both count the same.
func parseDoc(src []byte) (ast.Node, []ast.Node) {
	doc := markdown.Parser().Parse(text.NewReader(src))
	markAlerts(doc, src)
	return doc, numberBlocks(doc, src)
}

// numberBlocks numbers each block a reader sees, in the page's order from
// 1: a paragraph, a list item, a code block, a table, a graph, raw HTML.
// A quote or an item shares its number with the text it starts with, and
// each later block in it has its own. A heading has a name and an anchor,
// and a rule has no content, so neither gets one. It returns the blocks.
func numberBlocks(doc ast.Node, src []byte) []ast.Node {
	var blocks []ast.Node
	// quotes and lists are how deep the block lies in each, which the
	// stylesheet takes off to reach the page's margin.
	mark := func(n, on ast.Node, quotes, lists int) {
		blocks = append(blocks, n)
		on.SetAttributeString(blockAttr, strconv.AppendInt(nil, int64(len(blocks)), 10))
		if quotes+lists > 0 {
			on.SetAttributeString("style", fmt.Appendf(nil, "--quotes:%d;--lists:%d", quotes, lists))
		}
	}
	var number func(parent ast.Node, quotes, lists int)
	number = func(parent ast.Node, quotes, lists int) {
		for n := parent.FirstChild(); n != nil; n = n.NextSibling() {
			switch n.Kind() {
			case ast.KindHeading, ast.KindThematicBreak, ast.KindLinkReferenceDefinition, kindAlertLabel:
			case ast.KindBlockquote:
				number(n, quotes+1, lists)
			case ast.KindList, east.KindDefinitionList, east.KindFootnoteList:
				number(n, quotes, lists)
			case ast.KindListItem, east.KindDefinitionDescription, east.KindFootnote:
				had := len(blocks)
				number(n, quotes, lists+1)
				if len(blocks) == had {
					mark(n, n, quotes, lists+1)
				}
			case ast.KindTextBlock:
				// A tight item's text has no element of its own, so the
				// item carries the number. Text after another block in the
				// item carries it itself; see renderTextBlock.
				if n == parent.FirstChild() {
					mark(n, parent, quotes, lists)
				} else {
					mark(n, n, quotes, lists)
				}
			case ast.KindHTMLBlock:
				if showsHTML(rawHTML(n.(*ast.HTMLBlock), src)) {
					mark(n, n, quotes, lists)
				}
			case east.KindTable:
				// A table that carries a number itself shifts by half a
				// pixel, so its first cell does.
				on := ast.Node(n)
				if head := n.FirstChild(); head != nil && head.FirstChild() != nil {
					on = head.FirstChild()
				}
				mark(n, on, quotes, lists)
			default:
				if n.Type() == ast.TypeBlock {
					mark(n, n, quotes, lists)
				}
			}
		}
	}
	number(doc, 0, 0)
	return blocks
}

// blockAttrs is n's number as attributes for a tag, or "" without one.
func blockAttrs(n ast.Node) string {
	num, ok := n.AttributeString(blockAttr)
	if !ok {
		return ""
	}
	s := " " + blockAttr + `="` + string(num.([]byte)) + `"`
	if style, ok := n.AttributeString("style"); ok {
		s += ` style="` + string(style.([]byte)) + `"`
	}
	return s
}

func rawHTML(n *ast.HTMLBlock, src []byte) []byte {
	var b bytes.Buffer
	for i := 0; i < n.Lines().Len(); i++ {
		seg := n.Lines().At(i)
		b.Write(seg.Value(src))
	}
	if n.HasClosure() {
		b.Write(n.ClosureLine.Value(src))
	}
	return b.Bytes()
}

var (
	// htmlUnseen is what a browser shows nothing for, its text included.
	htmlUnseen = regexp.MustCompile(`(?is)<!--.*?(-->|$)|<(script|style|template|title)\b.*?(</(script|style|template|title)\s*>|$)|<[!?][^>]*>`)
	htmlTag    = regexp.MustCompile(`(?s)</?[a-zA-Z](?:"[^"]*"|'[^']*'|[^'">])*>`)
	// htmlDrawn are the tags that show something with no text in them.
	htmlDrawn = regexp.MustCompile(`(?i)<(img|svg|video|audio|iframe|object|embed|canvas|input|select|textarea|button|progress|meter|math)\b`)
	// htmlHolder opens an element that can carry the number itself.
	htmlHolder = regexp.MustCompile(`(?i)^\s*<(p|div|details|ul|ol|dl|center|section|article|aside|figure|blockquote|address)((?:"[^"]*"|'[^']*'|[^'">])*)>`)
	// htmlCell opens a table, whose first cell carries its number.
	htmlCell  = regexp.MustCompile(`(?is)^\s*<table\b.*?<(t[hd])((?:"[^"]*"|'[^']*'|[^'">])*)>`)
	htmlStyle = regexp.MustCompile(`(?i)\sstyle\s*=`)
)

// showsHTML says raw HTML puts something on the page. A tag alone, eg
// <details> or </div> around Markdown, does not.
func showsHTML(raw []byte) bool {
	raw = htmlUnseen.ReplaceAll(raw, nil)
	return htmlDrawn.Match(raw) || len(bytes.TrimSpace(htmlTag.ReplaceAll(raw, nil))) > 0
}

// renderHTMLBlock writes raw HTML as it is, and its number on its first
// tag, or on an empty span before it where that tag cannot carry one.
func renderHTMLBlock(w util.BufWriter, src []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	raw := bytes.ReplaceAll(rawHTML(node.(*ast.HTMLBlock), src), []byte{0}, []byte("\ufffd"))
	if attrs := blockAttrs(node); attrs != "" {
		m := htmlHolder.FindSubmatchIndex(raw)
		if m == nil {
			m = htmlCell.FindSubmatchIndex(raw)
		}
		if m != nil && !htmlStyle.Match(raw[m[4]:m[5]]) {
			w.Write(raw[:m[3]])
			w.WriteString(attrs)
			raw = raw[m[3]:]
		} else {
			w.WriteString("<span" + attrs + "></span>")
		}
	}
	w.Write(raw)
	return ast.WalkContinue, nil
}

// renderTextBlock writes the number of text that follows another block in
// a tight item.
func renderTextBlock(w util.BufWriter, src []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
	if entering {
		if attrs := blockAttrs(n); attrs != "" {
			w.WriteString("<span" + attrs + "></span>")
		}
	} else if n.NextSibling() != nil && n.FirstChild() != nil {
		w.WriteByte('\n')
	}
	return ast.WalkContinue, nil
}

// renderCodeBlock writes an indented code block.
func renderCodeBlock(w util.BufWriter, src []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
	if entering {
		var code strings.Builder
		for i := 0; i < n.Lines().Len(); i++ {
			seg := n.Lines().At(i)
			code.Write(seg.Value(src))
		}
		writePlainCode(w, n, code.String())
	}
	return ast.WalkContinue, nil
}

// writePlainCode writes code without a lexer. The pre scrolls, which
// would cut off a number in the margin, so a div around it carries that.
func writePlainCode(w util.BufWriter, n ast.Node, code string) {
	w.WriteString("<div" + blockAttrs(n) + "><pre><code>")
	w.WriteString(template.HTMLEscapeString(code))
	w.WriteString("</code></pre></div>\n")
}

// blockSource is the whole lines of src that n spans.
func blockSource(n ast.Node, src []byte) []byte {
	from, to := len(src), 0
	span := func(a, b int) {
		if a >= 0 && a <= b && b <= len(src) {
			from, to = min(from, a), max(to, b)
		}
	}
	ast.Walk(n, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		span(n.Pos(), n.Pos())
		if n.Type() == ast.TypeInline {
			if t, ok := n.(*ast.Text); ok {
				span(t.Segment.Start, t.Segment.Stop)
			}
			return ast.WalkContinue, nil
		}
		for i := 0; i < n.Lines().Len(); i++ {
			seg := n.Lines().At(i)
			span(seg.Start, seg.Stop)
		}
		if h, ok := n.(*ast.HTMLBlock); ok && h.HasClosure() {
			span(h.ClosureLine.Start, h.ClosureLine.Stop)
		}
		return ast.WalkContinue, nil
	})
	if from > to {
		return nil
	}
	lineEnd := func(i int) int {
		if i > 0 && src[i-1] == '\n' && i > from {
			return i
		}
		if k := bytes.IndexByte(src[i:], '\n'); k >= 0 {
			return i + k + 1
		}
		return len(src)
	}
	from = bytes.LastIndexByte(src[:from], '\n') + 1
	to = lineEnd(to)
	next := src[to:lineEnd(min(to+1, len(src)))]
	switch n.Kind() {
	case ast.KindFencedCodeBlock:
		// The closing fence is no part of the node.
		if s := bytes.TrimLeft(next, " \t>"); bytes.HasPrefix(s, []byte("```")) || bytes.HasPrefix(s, []byte("~~~")) {
			to += len(next)
		}
	case east.KindTable:
		// Nor is the delimiter row, which ends a table without rows.
		if n.ChildCount() == 1 {
			to += len(next)
		}
	}
	return src[from:to]
}

// printBlock writes the Markdown of block c.block of the file c.dir, by
// the numbers its page shows.
func printBlock(w io.Writer, c config) int {
	if !isMarkdown(c.dir) {
		return failNow(syscall.EINVAL, "not a Markdown file: "+c.dir)
	}
	src, err := os.ReadFile(c.dir)
	if err != nil {
		return failNow(errnoOf(err), "cannot read "+c.dir)
	}
	_, blocks := parseDoc(src)
	if c.block > len(blocks) {
		return failNow(syscall.ENOENT, fmt.Sprintf("no block %d in %s; it has %d", c.block, c.dir, len(blocks)))
	}
	out := blockSource(blocks[c.block-1], src)
	w.Write(out)
	if !bytes.HasSuffix(out, []byte("\n")) {
		io.WriteString(w, "\n")
	}
	return 0
}
