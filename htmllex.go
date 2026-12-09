package dirview

import (
	"strings"

	"github.com/alecthomas/chroma/v2"
)

// htmlTokens lexes HTML as chroma's HTML lexer does. Its rules live in
// chroma's lexers/embedded/html.xml, case-insensitive with dot_all; this
// follows them state by state and hands the insides of script and style
// elements to the JavaScript and CSS lexers as chroma does. Quirks
// included: <scriptx opens a script element whose tag holds an attribute
// x, and a script element with no closing tag is errors to the end of
// its line.
func htmlTokens(code string) []chroma.Token {
	l := newLex(code)
	h := &htmlLex{lex: l, closeFrom: -1}
	s := code
	stack := []htmlState{htmlRoot}
	push := func(st htmlState) { stack = append(stack, st) }
	pop := func() { stack = stack[:len(stack)-1] }
	for i := 0; i < len(s); {
		top := stack[len(stack)-1]
		e := -1
		switch top {
		case htmlRoot:
			e = h.rootStep(s, i, push)
		case htmlComment:
			switch {
			case strings.HasPrefix(s[i:], "-->"):
				e = i + 3
				pop()
			case s[i] == '-':
				e = i + 1
			default:
				e = i + strings.IndexByte(s[i:]+"-", '-')
			}
			h.emit(chroma.Comment, i, e)
		case htmlTag:
			e = h.tagStep(s, i, push, pop)
		case htmlAttr:
			if s[i] == '"' || s[i] == '\'' {
				if k := strings.IndexByte(s[i+1:], s[i]); k >= 0 {
					e = i + 1 + k + 1
				}
			}
			if e < 0 {
				if k := wordEnd(s, i, func(r rune) bool { return r != '>' && !isSpace(r) }); k > i {
					e = k
				}
			}
			if e >= 0 {
				h.emit(chroma.LiteralString, i, e)
				pop()
			}
		case htmlScript, htmlStyle:
			name := "script"
			if top == htmlStyle {
				name = "style"
			}
			if g, ok := htmlClose(s, i, name); ok {
				h.closeTag(i, g)
				pop()
				e = g[6]
				break
			}
			_, n := runeAt(s, i)
			if p := h.nextClose(s, i+n, name); p >= 0 {
				var toks []chroma.Token
				if top == htmlScript {
					toks = jsNested(s[i:p])
				} else {
					toks = cssTokens(s[i:p])
				}
				k := i
				for _, t := range toks {
					h.emit(t.Type, k, k+len(t.Value))
					k += len(t.Value)
				}
				e = p
			}
		}
		if e < 0 {
			if s[i] == '\n' && top != htmlRoot {
				stack = stack[:1]
				continue
			}
			_, n := runeAt(s, i)
			h.emit(chroma.Error, i, i+n)
			e = i + n
		}
		i = e
	}
	return h.tokens()
}

type htmlState uint8

const (
	htmlRoot htmlState = iota
	htmlComment
	htmlTag
	htmlAttr
	htmlScript
	htmlStyle
)

type htmlLex struct {
	lex
	// closeFrom and closeAt cache nextClose: the first closing tag at or
	// after closeFrom is at closeAt, or there is none if closeAt is -1.
	closeFrom, closeAt int
	closeName          string
}

func isHTMLName(r rune) bool { return isWord(r) || r == ':' || r == '.' || r == '-' }
func isHTMLAttr(r rune) bool { return isWord(r) || r == ':' || r == '-' }

// htmlClose matches (<)(\s*)(/)(\s*)(name)(\s*)(>) at i, name folded,
// and returns where each group ends.
func htmlClose(s string, i int, name string) ([7]int, bool) {
	var g [7]int
	if i >= len(s) || s[i] != '<' {
		return g, false
	}
	g[0] = i + 1
	g[1] = spaceEnd(s, g[0])
	if g[1] >= len(s) || s[g[1]] != '/' {
		return g, false
	}
	g[2] = g[1] + 1
	g[3] = spaceEnd(s, g[2])
	if name == "" {
		g[4] = wordEnd(s, g[3], isHTMLName)
		if g[4] == g[3] {
			return g, false
		}
	} else if g[4] = foldEnd(s, g[3], name); g[4] < 0 {
		return g, false
	}
	g[5] = spaceEnd(s, g[4])
	if g[5] >= len(s) || s[g[5]] != '>' {
		return g, false
	}
	g[6] = g[5] + 1
	return g, true
}

// closeTag emits the groups of a closing tag that starts at i.
func (h *htmlLex) closeTag(i int, g [7]int) {
	h.emit(chroma.Punctuation, i, g[0])
	h.emit(chroma.Text, g[0], g[1])
	h.emit(chroma.Punctuation, g[1], g[2])
	h.emit(chroma.Text, g[2], g[3])
	h.emit(chroma.NameTag, g[3], g[4])
	h.emit(chroma.Text, g[4], g[5])
	h.emit(chroma.Punctuation, g[5], g[6])
}

// nextClose returns the first p at or after from where a closing tag
// for name starts, or -1.
func (h *htmlLex) nextClose(s string, from int, name string) int {
	if h.closeName == name && h.closeFrom >= 0 && h.closeFrom <= from && (h.closeAt < 0 || h.closeAt >= from) {
		return h.closeAt
	}
	h.closeName, h.closeFrom, h.closeAt = name, from, -1
	for p := from; p < len(s); {
		k := strings.IndexByte(s[p:], '<')
		if k < 0 {
			break
		}
		p += k
		if _, ok := htmlClose(s, p, name); ok {
			h.closeAt = p
			break
		}
		p++
	}
	return h.closeAt
}

func (h *htmlLex) rootStep(s string, i int, push func(htmlState)) int {
	if s[i] != '<' && s[i] != '&' {
		e := i
		for e < len(s) && s[e] != '<' && s[e] != '&' {
			e++
		}
		h.emit(chroma.Text, i, e)
		return e
	}
	if s[i] == '&' {
		// &\S*?;
		for k := i + 1; k < len(s); {
			r, n := runeAt(s, k)
			if r == ';' {
				h.emit(chroma.NameEntity, i, k+1)
				return k + 1
			}
			if isSpace(r) {
				break
			}
			k += n
		}
		return -1
	}
	if strings.HasPrefix(s[i:], "<![") {
		if k := foldEnd(s, i+3, "cdata"); k >= 0 && k < len(s) && s[k] == '[' {
			if c := strings.Index(s[k+1:], "]]>"); c >= 0 {
				e := k + 1 + c + 3
				h.emit(chroma.CommentPreproc, i, e)
				return e
			}
		}
	}
	if strings.HasPrefix(s[i:], "<!--") {
		h.emit(chroma.Comment, i, i+4)
		push(htmlComment)
		return i + 4
	}
	if strings.HasPrefix(s[i:], "<?") {
		if c := strings.Index(s[i+2:], "?>"); c >= 0 {
			e := i + 2 + c + 2
			h.emit(chroma.CommentPreproc, i, e)
			return e
		}
	}
	if strings.HasPrefix(s[i:], "<!") {
		if c := strings.IndexByte(s[i+2:], '>'); c >= 0 {
			e := i + 2 + c + 1
			h.emit(chroma.CommentPreproc, i, e)
			return e
		}
	}
	k := spaceEnd(s, i+1)
	for _, el := range []struct {
		name string
		st   htmlState
	}{{"script", htmlScript}, {"style", htmlStyle}} {
		if e := foldEnd(s, k, el.name); e >= 0 {
			g := spaceEnd(s, e)
			h.emit(chroma.Punctuation, i, i+1)
			h.emit(chroma.Text, i+1, k)
			h.emit(chroma.NameTag, k, e)
			h.emit(chroma.Text, e, g)
			push(el.st)
			push(htmlTag)
			return g
		}
	}
	if e := wordEnd(s, k, isHTMLName); e > k {
		h.emit(chroma.Punctuation, i, i+1)
		h.emit(chroma.Text, i+1, k)
		h.emit(chroma.NameTag, k, e)
		push(htmlTag)
		return e
	}
	if g, ok := htmlClose(s, i, ""); ok {
		h.closeTag(i, g)
		return g[6]
	}
	return -1
}

func (h *htmlLex) tagStep(s string, i int, push func(htmlState), pop func()) int {
	if e := spaceEnd(s, i); e > i {
		h.emit(chroma.Text, i, e)
		return e
	}
	if e := wordEnd(s, i, isHTMLAttr); e > i {
		sp := spaceEnd(s, e)
		if sp < len(s) && s[sp] == '=' {
			g := spaceEnd(s, sp+1)
			h.emit(chroma.NameAttribute, i, sp)
			h.emit(chroma.Operator, sp, sp+1)
			h.emit(chroma.Text, sp+1, g)
			push(htmlAttr)
			return g
		}
		h.emit(chroma.NameAttribute, i, e)
		return e
	}
	k := i
	if s[k] == '/' {
		k++
	}
	sp := spaceEnd(s, k)
	if sp < len(s) && s[sp] == '>' {
		h.emit(chroma.Punctuation, i, k)
		h.emit(chroma.Text, k, sp)
		h.emit(chroma.Punctuation, sp, sp+1)
		pop()
		return sp + 1
	}
	return -1
}
