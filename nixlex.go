package dirview

import (
	"strings"

	"github.com/alecthomas/chroma/v2"
)

// nixTokens lexes Nix as chroma's Nix lexer does. Its rules live in
// chroma's lexers/embedded/nix.xml; this follows them state by state,
// quirks included: 1.5 is the integer 1 and the float .5, a - between
// names is an error unless spaces surround it, and == is two operators.
func nixTokens(code string) []chroma.Token {
	l := newLex(code)
	x := &l
	s := code
	stack := []nixState{nixRoot}
	push := func(st nixState) { stack = append(stack, st) }
	pop := func() { stack = stack[:len(stack)-1] }
	for i := 0; i < len(s); {
		top := stack[len(stack)-1]
		n, ok := 0, false
		switch top {
		case nixRoot:
			n, ok = nixRootStep(x, s, i, push)
		case nixParen, nixList, nixInterpol:
			closer := map[nixState]byte{nixParen: ')', nixList: ']', nixInterpol: '}'}[top]
			if s[i] == closer {
				t := chroma.Punctuation
				if top == nixInterpol {
					t = chroma.LiteralStringInterpol
				}
				x.emit(t, i, i+1)
				pop()
				n, ok = 1, true
			} else {
				n, ok = nixRootStep(x, s, i, push)
			}
		case nixScope:
			switch {
			case strings.HasPrefix(s[i:], "}:"):
				x.emit(chroma.Punctuation, i, i+2)
				pop()
				n, ok = 2, true
			case s[i] == '}':
				x.emit(chroma.Punctuation, i, i+1)
				pop()
				n, ok = 1, true
			case strings.HasPrefix(s[i:], "in") && !nixNameAt(s, i+2):
				x.emit(chroma.Keyword, i, i+2)
				pop()
				n, ok = 2, true
			case strings.HasPrefix(s[i:], "${"):
				x.emit(chroma.LiteralStringInterpol, i, i+2)
				push(nixInterpol)
				n, ok = 2, true
			default:
				if n, ok = nixRootStep(x, s, i, push); !ok && strings.IndexByte("=?,", s[i]) >= 0 {
					x.emit(chroma.Operator, i, i+1)
					n, ok = 1, true
				}
			}
		case nixComment:
			if strings.HasPrefix(s[i:], "*/") {
				x.emit(chroma.CommentMultiline, i, i+2)
				pop()
				n, ok = 2, true
			} else {
				_, n = runeAt(s, i)
				x.emit(chroma.CommentMultiline, i, i+n)
				ok = true
			}
		case nixQString:
			switch {
			case s[i] == '"':
				x.emit(chroma.LiteralStringDouble, i, i+1)
				pop()
				n, ok = 1, true
			case strings.HasPrefix(s[i:], "${"):
				x.emit(chroma.LiteralStringInterpol, i, i+2)
				push(nixInterpol)
				n, ok = 2, true
			case s[i] == '\\' && i+1 < len(s) && s[i+1] != '\n':
				_, m := runeAt(s, i+1)
				x.emit(chroma.LiteralStringEscape, i, i+1+m)
				n, ok = 1+m, true
			default:
				_, n = runeAt(s, i)
				x.emit(chroma.LiteralStringDouble, i, i+n)
				ok = true
			}
		case nixIString:
			switch {
			case strings.HasPrefix(s[i:], "''$"), strings.HasPrefix(s[i:], "'''"):
				x.emit(chroma.LiteralStringEscape, i, i+3)
				n, ok = 3, true
			case strings.HasPrefix(s[i:], "''\\") && i+3 < len(s) && s[i+3] != '\n':
				_, m := runeAt(s, i+3)
				x.emit(chroma.LiteralStringEscape, i, i+3+m)
				n, ok = 3+m, true
			case strings.HasPrefix(s[i:], "''"):
				x.emit(chroma.LiteralStringSingle, i, i+2)
				pop()
				n, ok = 2, true
			case strings.HasPrefix(s[i:], "${"):
				x.emit(chroma.LiteralStringInterpol, i, i+2)
				push(nixInterpol)
				n, ok = 2, true
			case s[i] == '$' && i+1 < len(s) && s[i+1] != '\n':
				_, m := runeAt(s, i+1)
				x.emit(chroma.LiteralStringSingle, i, i+1+m)
				n, ok = 1+m, true
			default:
				_, n = runeAt(s, i)
				x.emit(chroma.LiteralStringSingle, i, i+n)
				ok = true
			}
		}
		if !ok {
			if s[i] == '\n' && top != nixRoot {
				stack = stack[:1]
				continue
			}
			_, n = runeAt(s, i)
			x.emit(chroma.Error, i, i+n)
		}
		i += n
	}
	return x.tokens()
}

type nixState uint8

const (
	nixRoot nixState = iota
	nixParen
	nixList
	nixScope
	nixInterpol
	nixComment
	nixQString
	nixIString
)

var nixBuiltins = []string{"dependencyClosure", "fetchTarball", "filterSource", "currentTime", "removeAttrs",
	"baseNameOf", "derivation", "toString", "builtins", "getAttr", "hasAttr", "getEnv", "isNull", "abort", "dirOf",
	"toXML", "map"}

// nixNameAt reports whether [a-zA-Z0-9_'-] is at i: a word ending
// before i fails the rules' (?![a-zA-Z0-9_'-]).
func nixNameAt(s string, i int) bool {
	if i >= len(s) {
		return false
	}
	c := s[i]
	return isIdentStart(c) || isDigit(c) || c == '\'' || c == '-'
}

// isNixPathRune is [a-zA-Z0-9._+-].
func isNixPathRune(r rune) bool {
	return r < 0x80 && (isIdentStart(byte(r)) || isDigit(byte(r)) || strings.IndexByte(".+-", byte(r)) >= 0)
}

// nixWord returns the end of the first of words at i that no name rune
// follows, or -1.
func nixWord(s string, i int, words ...string) int {
	for _, w := range words {
		if strings.HasPrefix(s[i:], w) && !nixNameAt(s, i+len(w)) {
			return i + len(w)
		}
	}
	return -1
}

// nixSegments returns the end of (/[a-zA-Z0-9._+-]+)* at i.
func nixSegments(s string, i int) int {
	for i < len(s) && s[i] == '/' {
		e := wordEnd(s, i+1, isNixPathRune)
		if e == i+1 {
			break
		}
		i = e
	}
	return i
}

// nixLiteral matches the literals state at i.
func nixLiteral(s string, i int) (chroma.TokenType, int) {
	if e := nixWord(s, i, "false", "true", "null"); e >= 0 {
		return chroma.NameConstant, e
	}
	ch := s[i]
	// uri
	if isIdentStart(ch) && ch != '_' {
		k := i + 1
		for k < len(s) && (isIdentStart(s[k]) && s[k] != '_' || isDigit(s[k]) || strings.IndexByte("+.-", s[k]) >= 0) {
			k++
		}
		if k < len(s) && s[k] == ':' {
			e := k + 1
			for e < len(s) && (isIdentStart(s[e]) || isDigit(s[e]) || strings.IndexByte("%/?:@&=+$,.!~*'-", s[e]) >= 0) {
				e++
			}
			if e > k+1 {
				return chroma.LiteralStringDoc, e
			}
		}
	}
	// path
	if p := wordEnd(s, i, isNixPathRune); p < len(s) && s[p] == '/' {
		if e := nixSegments(s, p); e > p {
			return chroma.LiteralStringRegex, e
		}
	}
	if ch == '~' {
		if e := nixSegments(s, i+1); e > i+1 {
			if e < len(s) && s[e] == '/' {
				e++
			}
			return chroma.LiteralStringRegex, e
		}
	}
	if ch == '<' {
		if p := wordEnd(s, i+1, isNixPathRune); p > i+1 {
			if e := nixSegments(s, p); e < len(s) && s[e] == '>' {
				return chroma.LiteralStringRegex, e + 1
			}
		}
	}
	// int
	k := i
	if ch == '-' {
		k++
	}
	if e := wordEnd(s, k, isASCIIDigit); e > k && !nixNameAt(s, e) {
		return chroma.LiteralNumberInteger, e
	}
	// float
	if e := nixFloat(s, k); e >= 0 {
		return chroma.LiteralNumberFloat, e
	}
	return chroma.None, -1
}

// nixFloat matches (([1-9][0-9]*\.[0-9]*)|(0?\.[0-9]+))([Ee][+-]?[0-9]+)?
// and a following non-name at k, or returns -1. Shorter digit runs end
// before a digit, a name rune, so only the longest ends are tried.
func nixFloat(s string, k int) int {
	try := func(m int) int {
		if m < len(s) && (s[m] == 'e' || s[m] == 'E') {
			p := m + 1
			if p < len(s) && (s[p] == '+' || s[p] == '-') {
				p++
			}
			if e := wordEnd(s, p, isASCIIDigit); e > p && !nixNameAt(s, e) {
				return e
			}
		}
		if !nixNameAt(s, m) {
			return m
		}
		return -1
	}
	if k >= len(s) {
		return -1
	}
	if s[k] >= '1' && s[k] <= '9' {
		if d := wordEnd(s, k, isASCIIDigit); d < len(s) && s[d] == '.' {
			if e := try(wordEnd(s, d+1, isASCIIDigit)); e >= 0 {
				return e
			}
		}
	}
	p := k
	if s[p] == '0' {
		p++
	}
	if p < len(s) && s[p] == '.' {
		if d := wordEnd(s, p+1, isASCIIDigit); d > p+1 {
			if e := try(d); e >= 0 {
				return e
			}
		}
	}
	return -1
}

var nixOps = []string{"&&", ">=", "<=", "++", "->", "!=", "=", "||", "//", "==", "@", "!", "+", "?", "<", ".", ">", "*"}

func nixRootStep(x *lex, s string, i int, push func(nixState)) (int, bool) {
	emit := x.emit
	ch := s[i]
	if e := nixWord(s, i, "import"); e >= 0 {
		emit(chroma.KeywordNamespace, i, e)
		return e - i, true
	}
	if e := nixWord(s, i, "inherit", "assert", "with", "then", "else", "rec", "if"); e >= 0 {
		emit(chroma.Keyword, i, e)
		return e - i, true
	}
	if e := nixWord(s, i, "throw"); e >= 0 {
		emit(chroma.NameException, i, e)
		return e - i, true
	}
	if e := nixWord(s, i, nixBuiltins...); e >= 0 {
		emit(chroma.NameBuiltin, i, e)
		return e - i, true
	}
	if t, e := nixLiteral(s, i); e >= 0 {
		emit(t, i, e)
		return e - i, true
	}
	// operators
	if ch == ' ' && i+2 < len(s) && (s[i+1] == '/' || s[i+1] == '-') && s[i+2] == ' ' {
		emit(chroma.Operator, i, i+3)
		return 3, true
	}
	if strings.HasPrefix(s[i:], ".${") {
		emit(chroma.Operator, i, i+1)
		emit(chroma.LiteralStringInterpol, i+1, i+3)
		push(nixInterpol)
		return 3, true
	}
	if ch == '?' {
		if k := spaceEnd(s, i+1); strings.HasPrefix(s[k:], "${") {
			emit(chroma.Operator, i, i+1)
			emit(chroma.Text, i+1, k)
			emit(chroma.LiteralStringInterpol, k, k+2)
			push(nixInterpol)
			return k + 2 - i, true
		}
	}
	for _, op := range nixOps {
		if strings.HasPrefix(s[i:], op) {
			emit(chroma.Operator, i, i+len(op))
			return len(op), true
		}
	}
	switch {
	case ch == ';' || ch == ':':
		emit(chroma.Punctuation, i, i+1)
		return 1, true
	case ch == '#':
		e := lineEnd(s, i)
		emit(chroma.CommentSingle, i, e)
		return e - i, true
	case strings.HasPrefix(s[i:], "/*"):
		emit(chroma.CommentMultiline, i, i+2)
		push(nixComment)
		return 2, true
	case ch == '(':
		emit(chroma.Punctuation, i, i+1)
		push(nixParen)
		return 1, true
	case ch == '[':
		emit(chroma.Punctuation, i, i+1)
		push(nixList)
		return 1, true
	case ch == '"':
		emit(chroma.LiteralStringDouble, i, i+1)
		push(nixQString)
		return 1, true
	case strings.HasPrefix(s[i:], "''"):
		emit(chroma.LiteralStringSingle, i, i+2)
		push(nixIString)
		return 2, true
	case ch == '{':
		emit(chroma.Punctuation, i, i+1)
		push(nixScope)
		return 1, true
	}
	if e := nixWord(s, i, "let"); e >= 0 {
		emit(chroma.Keyword, i, e)
		push(nixScope)
		return e - i, true
	}
	if isIdentStart(ch) {
		e := i + 1
		for nixNameAt(s, e) {
			e++
		}
		emit(chroma.Name, i, e)
		return e - i, true
	}
	if e := runOf(s, i, " \t\r\n"); e > i {
		emit(chroma.Text, i, e)
		return e - i, true
	}
	return 0, false
}
