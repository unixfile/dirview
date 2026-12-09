package dirview

import (
	"strings"

	"github.com/alecthomas/chroma/v2"
)

// luaTokens lexes Lua as chroma's Lua lexer does. Its rules live in
// chroma's lexers/embedded/lua.xml; this follows them state by state,
// quirks included: a.b is one name, a digit may start a function's
// name, and the class names of function a.b:c are found by a lookahead
// that reads a --[[ comment as a line comment.
func luaTokens(code string) []chroma.Token {
	l := newLex(code)
	x := &l
	s := code
	stack := []luaState{luaRoot}
	push := func(st luaState) { stack = append(stack, st) }
	pop := func() { stack = stack[:len(stack)-1] }
	for i := 0; i < len(s); {
		top := stack[len(stack)-1]
		n, ok := 0, false
		switch top {
		case luaRoot:
			if strings.HasPrefix(s[i:], "#!") {
				e := lineEnd(s, i)
				x.emit(chroma.CommentPreproc, i, e)
				n, ok = e-i, true
			} else {
				push(luaBase)
				continue
			}
		case luaBase:
			n, ok = luaBaseStep(x, s, i, push)
		case luaFuncname:
			if n, ok = luaWS(x, s, i); ok {
				break
			}
			switch {
			case s[i] == '.' || s[i] == ':':
				x.emit(chroma.Punctuation, i, i+1)
				n, ok = 1, true
			case s[i] == '(':
				x.emit(chroma.Punctuation, i, i+1)
				pop()
				n, ok = 1, true
			default:
				if e := wordEnd(s, i, bWord); e > i {
					if luaDotAhead(s, e) {
						x.emit(chroma.NameClass, i, e)
					} else {
						x.emit(chroma.NameFunction, i, e)
						pop()
					}
					n, ok = e-i, true
				}
			}
		case luaLabel, luaGoto:
			if n, ok = luaWS(x, s, i); ok {
				break
			}
			if top == luaLabel && strings.HasPrefix(s[i:], "::") {
				x.emit(chroma.Punctuation, i, i+2)
				pop()
				n, ok = 2, true
			} else if e := wordEnd(s, i, bWord); e > i {
				x.emit(chroma.NameLabel, i, e)
				if top == luaGoto {
					pop()
				}
				n, ok = e-i, true
			}
		case luaSQS, luaDQS:
			q, t := byte('\''), chroma.LiteralStringSingle
			if top == luaDQS {
				q, t = '"', chroma.LiteralStringDouble
			}
			if e := luaEscape(s, i); e >= 0 {
				x.emit(chroma.LiteralStringEscape, i, e)
				n, ok = e-i, true
			} else if s[i] == q {
				x.emit(t, i, i+1)
				pop()
				n, ok = 1, true
			} else if s[i] != '\\' {
				e := i
				for e < len(s) && s[e] != '\\' && s[e] != q {
					e++
				}
				x.emit(t, i, e)
				n, ok = e-i, true
			}
		}
		if !ok {
			if s[i] == '\n' && top != luaRoot {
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

type luaState uint8

const (
	luaRoot luaState = iota
	luaBase
	luaFuncname
	luaLabel
	luaGoto
	luaSQS
	luaDQS
)

// luaLong matches [(=*)[ ... ](\1)] at i, a long bracket, and returns
// its end, or -1.
func luaLong(s string, i int) int {
	if i >= len(s) || s[i] != '[' {
		return -1
	}
	k := i + 1
	for k < len(s) && s[k] == '=' {
		k++
	}
	if k >= len(s) || s[k] != '[' {
		return -1
	}
	closer := "]" + strings.Repeat("=", k-i-1) + "]"
	if c := strings.Index(s[k+1:], closer); c >= 0 {
		return k + 1 + c + len(closer)
	}
	return -1
}

// luaWS is the ws state.
func luaWS(x *lex, s string, i int) (int, bool) {
	if strings.HasPrefix(s[i:], "--") {
		if e := luaLong(s, i+2); e >= 0 {
			x.emit(chroma.CommentMultiline, i, e)
			return e - i, true
		}
		e := lineEnd(s, i)
		x.emit(chroma.CommentSingle, i, e)
		return e - i, true
	}
	if e := spaceEnd(s, i); e > i {
		x.emit(chroma.Text, i, e)
		return e - i, true
	}
	return 0, false
}

// luaDotAhead is funcname's lookahead: after spaces and comments that
// run to the end of their line, a . or a : follows.
func luaDotAhead(s string, k int) bool {
	for {
		if e := spaceEnd(s, k); e > k {
			k = e
			continue
		}
		if strings.HasPrefix(s[k:], "--") {
			k = lineEnd(s, k)
			continue
		}
		return k < len(s) && (s[k] == '.' || s[k] == ':')
	}
}

// luaEscape matches the stringescape state's rule at i, or returns -1.
func luaEscape(s string, i int) int {
	if s[i] != '\\' || i+1 >= len(s) {
		return -1
	}
	k := i + 1
	c := s[k]
	switch {
	case strings.IndexByte("abfnrtv\\\"'", c) >= 0:
		return k + 1
	case c == '\r' || c == '\n':
		if k+1 < len(s) && (s[k+1] == '\r' || s[k+1] == '\n') {
			return k + 2
		}
		return k + 1
	case c == 'z':
		return spaceEnd(s, k+1)
	case c == 'x':
		if k+2 < len(s) && isHexRune(rune(s[k+1])) && isHexRune(rune(s[k+2])) {
			return k + 3
		}
	case c == 'u':
		if k+1 < len(s) && s[k+1] == '{' {
			e := k + 2
			for e < len(s) && isHexRune(rune(s[e])) {
				e++
			}
			if e > k+2 && e < len(s) && s[e] == '}' {
				return e + 1
			}
		}
	}
	if r, _ := runeAt(s, k); isUniDigit(r) {
		e := k
		for n := 0; n < 3; n++ {
			r, w := runeAt(s, e)
			if w == 0 || !isUniDigit(r) {
				break
			}
			e += w
		}
		return e
	}
	return -1
}

func luaBaseStep(x *lex, s string, i int, push func(luaState)) (int, bool) {
	if n, ok := luaWS(x, s, i); ok {
		return n, ok
	}
	emit := x.emit
	ch := s[i]
	if t, e := luaNumber(s, i); e >= 0 {
		emit(t, i, e)
		return e - i, true
	}
	if e := luaLong(s, i); e >= 0 {
		emit(chroma.LiteralString, i, e)
		return e - i, true
	}
	switch {
	case strings.HasPrefix(s[i:], "::"):
		emit(chroma.Punctuation, i, i+2)
		push(luaLabel)
		return 2, true
	case strings.HasPrefix(s[i:], "..."):
		emit(chroma.Punctuation, i, i+3)
		return 3, true
	}
	if e := runOf(s, i, "=<>|~&+-*/%#^"); e > i {
		emit(chroma.Operator, i, e)
		return e - i, true
	}
	if strings.HasPrefix(s[i:], "..") {
		emit(chroma.Operator, i, i+2)
		return 2, true
	}
	if strings.IndexByte("[]{}().,:;", ch) >= 0 {
		emit(chroma.Punctuation, i, i+1)
		return 1, true
	}
	we := wordEnd(s, i, bWord)
	switch w := s[i:we]; w {
	case "and", "or", "not":
		emit(chroma.OperatorWord, i, we)
		return we - i, true
	case "break", "do", "else", "elseif", "end", "for", "if", "in", "repeat", "return", "then", "until", "while":
		emit(chroma.KeywordReserved, i, we)
		return we - i, true
	case "goto":
		emit(chroma.KeywordReserved, i, we)
		push(luaGoto)
		return we - i, true
	case "local":
		emit(chroma.KeywordDeclaration, i, we)
		return we - i, true
	case "true", "false", "nil":
		emit(chroma.KeywordConstant, i, we)
		return we - i, true
	case "function":
		emit(chroma.KeywordReserved, i, we)
		push(luaFuncname)
		return we - i, true
	}
	if isIdentStart(ch) {
		e := wordEnd(s, i+1, bWord)
		if e+1 < len(s) && s[e] == '.' && isIdentStart(s[e+1]) {
			e = wordEnd(s, e+2, bWord)
		}
		emit(chroma.Name, i, e)
		return e - i, true
	}
	switch ch {
	case '\'':
		emit(chroma.LiteralStringSingle, i, i+1)
		push(luaSQS)
		return 1, true
	case '"':
		emit(chroma.LiteralStringDouble, i, i+1)
		push(luaDQS)
		return 1, true
	}
	return 0, false
}

// luaNumber matches the hex, float and integer rules at i, in their
// order, or returns -1.
func luaNumber(s string, i int) (chroma.TokenType, int) {
	exp := func(k int, marks string) int { // [marks][+-]?\d+, or -1
		if k >= len(s) || strings.IndexByte(marks, s[k]) < 0 {
			return -1
		}
		k++
		if k < len(s) && (s[k] == '+' || s[k] == '-') {
			k++
		}
		if e := digitsEnd(s, k); e > k {
			return e
		}
		return -1
	}
	if s[i] == '0' && i+1 < len(s) && (s[i+1] == 'x' || s[i+1] == 'X') {
		hex := func(r rune) bool { return isUniDigit(r) || r < 0x80 && isHexRune(r) }
		e := wordEnd(s, i+2, hex)
		if e < len(s) && s[e] == '.' {
			e = wordEnd(s, e+1, hex)
		}
		if x := exp(e, "pP"); x >= 0 {
			e = x
		}
		return chroma.LiteralNumberHex, e
	}
	d := digitsEnd(s, i)
	if d < len(s) && s[d] == '.' {
		f := digitsEnd(s, d+1)
		if f > d+1 || d > i {
			if x := exp(f, "eE"); x >= 0 {
				f = x
			}
			return chroma.LiteralNumberFloat, f
		}
	}
	if d > i {
		if x := exp(d, "eE"); x >= 0 {
			return chroma.LiteralNumberFloat, x
		}
		return chroma.LiteralNumberInteger, d
	}
	return chroma.None, -1
}
