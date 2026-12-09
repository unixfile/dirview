package dirview

import (
	"strings"
	"unicode"

	"github.com/alecthomas/chroma/v2"
)

// ktTokens lexes Kotlin as chroma's Kotlin lexer does. Its rules live in
// chroma's lexers/embedded/kotlin.xml, with dot_all; this follows them
// state by state, quirks included: a name runs over letters and digits
// but not underscores, a line that starts with [ is an attribute up to
// the next ], and in a type parameter list "int" is the keyword "in" and
// the class "t".
func ktTokens(code string) []chroma.Token {
	l := newLex(code)
	k := &l
	s := code
	stack := []ktState{ktRoot}
	for i := 0; i < len(s); {
		top := stack[len(stack)-1]
		push := func(st ktState) { stack = append(stack, st) }
		pop := func() { stack = stack[:len(stack)-1] }
		n, ok := 0, false
		switch top {
		case ktRoot:
			n, ok = ktRootStep(k, s, i, push)
		case ktClass, ktProperty, ktFunction:
			t := map[ktState]chroma.TokenType{ktClass: chroma.NameClass, ktProperty: chroma.NameProperty,
				ktFunction: chroma.NameFunction}[top]
			if top == ktFunction && s[i] == '<' {
				k.emit(chroma.Punctuation, i, i+1)
				push(ktGenerics)
				n, ok = 1, true
			} else if e := ktTicked(s, i); e >= 0 {
				k.emit(t, i, e)
				pop()
				n, ok = e-i, true
			} else if e := ktName(s, i); e > i {
				k.emit(t, i, e)
				pop()
				n, ok = e-i, true
			} else if top == ktFunction {
				if e := spaceEnd(s, i); e > i {
					k.emit(chroma.Text, i, e)
					n, ok = e-i, true
				}
			}
		case ktPackage:
			if e := wordEnd(s, i, func(r rune) bool { return !isSpace(r) }); e > i {
				k.emit(chroma.NameNamespace, i, e)
				pop()
				n, ok = e-i, true
			}
		case ktGenerics:
			switch c := s[i]; {
			case c == '<':
				k.emit(chroma.Punctuation, i, i+1)
				push(ktGenerics)
				n, ok = 1, true
			case c == '>':
				k.emit(chroma.Punctuation, i, i+1)
				pop()
				n, ok = 1, true
			case strings.IndexByte(",:*?", c) >= 0:
				k.emit(chroma.Punctuation, i, i+1)
				n, ok = 1, true
			default:
				for _, w := range []string{"in", "out", "reified"} {
					if strings.HasPrefix(s[i:], w) {
						k.emit(chroma.Keyword, i, i+len(w))
						n, ok = len(w), true
						break
					}
				}
				if ok {
					break
				}
				if e := ktTicked(s, i); e >= 0 {
					k.emit(chroma.NameClass, i, e)
					n, ok = e-i, true
				} else if e := ktName(s, i); e > i {
					k.emit(chroma.NameClass, i, e)
					n, ok = e-i, true
				} else if e := spaceEnd(s, i); e > i {
					k.emit(chroma.Text, i, e)
					n, ok = e-i, true
				}
			}
		case ktString:
			n, ok = ktStringStep(k, s, i, pop)
		case ktRawString:
			n, ok = ktRawStep(k, s, i, pop)
		}
		if !ok {
			if s[i] == '\n' && top != ktRoot {
				stack = stack[:1]
				continue
			}
			_, n = runeAt(s, i)
			k.emit(chroma.Error, i, i+n)
		}
		i += n
	}
	return k.tokens()
}

type ktState uint8

const (
	ktRoot ktState = iota
	ktClass
	ktProperty
	ktFunction
	ktPackage
	ktGenerics
	ktString
	ktRawString
)

var ktKeywords = setOf("abstract", "actual", "annotation", "as", "break", "by", "catch", "class", "companion",
	"const", "constructor", "continue", "crossinline", "data", "delegate", "do", "dynamic", "else", "enum",
	"expect", "external", "false", "field", "file", "final", "finally", "for", "fun", "get", "if", "import", "in",
	"infix", "init", "inline", "inner", "interface", "internal", "is", "it", "lateinit", "noinline", "null",
	"object", "open", "operator", "out", "override", "package", "param", "private", "property", "protected",
	"public", "receiver", "reified", "return", "sealed", "set", "setparam", "super", "suspend", "tailrec",
	"this", "throw", "true", "try", "typealias", "typeof", "val", "value", "var", "vararg", "when", "where",
	"while")

func isKtStart(r rune) bool { return r == '_' || unicode.IsLetter(r) }
func isKtRest(r rune) bool  { return unicode.IsLetter(r) || unicode.IsNumber(r) }

// ktName returns the end of (?:[_\p{L}][\p{L}\p{N}]*|`@?[_\p{L}]
// [\p{L}\p{N}]+`) at i, or i.
func ktName(s string, i int) int {
	if r, n := runeAt(s, i); n > 0 && isKtStart(r) {
		return wordEnd(s, i+n, isKtRest)
	}
	if i < len(s) && s[i] == '`' {
		k := i + 1
		if k < len(s) && s[k] == '@' {
			k++
		}
		if r, n := runeAt(s, k); n > 0 && isKtStart(r) {
			if e := wordEnd(s, k+n, isKtRest); e > k+n && e < len(s) && s[e] == '`' {
				return e + 1
			}
		}
	}
	return i
}

// ktTicked matches \x60[^\x60]+?\x60 at i, or returns -1.
func ktTicked(s string, i int) int {
	if i+1 < len(s) && s[i] == '`' && s[i+1] != '`' {
		if k := strings.IndexByte(s[i+2:], '`'); k >= 0 {
			return i + 2 + k + 1
		}
	}
	return -1
}

func ktRootStep(k *lex, s string, i int, push func(ktState)) (int, bool) {
	emit := k.emit
	ch := s[i]
	if atLineStart(s, i) {
		if a := spaceEnd(s, i); a < len(s) && s[a] == '[' {
			if e := strings.IndexByte(s[a+1:], ']'); e >= 0 {
				emit(chroma.NameAttribute, i, a+e+2)
				return a + e + 2 - i, true
			}
		}
	}
	if e := wordEnd(s, i, func(r rune) bool { return r != '\n' && isSpace(r) }); e > i {
		emit(chroma.Text, i, e)
		return e - i, true
	}
	if strings.HasPrefix(s[i:], "\\\n") {
		emit(chroma.Text, i, i+2)
		return 2, true
	}
	if strings.HasPrefix(s[i:], "//") {
		e := lineEnd(s, i)
		if e < len(s) {
			e++
		}
		emit(chroma.CommentSingle, i, e)
		return e - i, true
	}
	if strings.HasPrefix(s[i:], "/*") {
		if c := strings.Index(s[i+2:], "*/"); c >= 0 {
			emit(chroma.CommentMultiline, i, i+2+c+2)
			return c + 4, true
		}
	}
	if ch == '\n' {
		emit(chroma.Text, i, i+1)
		return 1, true
	}
	for _, op := range []string{"!==", "!in", "!is", "===", "%=", "&&", "*=", "++", "+=", "--", "-=", "->", "..",
		"/=", "::", "<=", "==", ">=", "!!", "!=", "||", "?:", "?."} {
		if strings.HasPrefix(s[i:], op) {
			emit(chroma.Operator, i, i+len(op))
			return len(op), true
		}
	}
	switch {
	case ch == '{' || ch == '}':
		emit(chroma.Punctuation, i, i+1)
		return 1, true
	case strings.HasPrefix(s[i:], `"""`):
		emit(chroma.LiteralString, i, i+3)
		push(ktRawString)
		return 3, true
	case ch == '"':
		emit(chroma.LiteralStringDouble, i, i+1)
		push(ktString)
		return 1, true
	case ch == '\'':
		if strings.HasPrefix(s[i:], `'\u`) && i+8 <= len(s) && s[i+7] == '\'' && allHex(s[i+3:i+7]) {
			emit(chroma.LiteralStringChar, i, i+1)
			emit(chroma.LiteralStringEscape, i+1, i+7)
			emit(chroma.LiteralStringChar, i+7, i+8)
			return 8, true
		}
		if i+1 < len(s) {
			p := i + 1
			if s[p] == '\\' {
				p++
			}
			if _, n := runeAt(s, p); n > 0 && p+n < len(s) && s[p+n] == '\'' {
				emit(chroma.LiteralStringChar, i, p+n+1)
				return p + n + 1 - i, true
			}
		}
	}
	if t, e := ktNumber(s, i); e >= 0 {
		emit(t, i, e)
		return e - i, true
	}
	if strings.IndexByte("~!%^&*()+=|[]:;,.<>/?-", ch) >= 0 {
		emit(chroma.Punctuation, i, i+1)
		return 1, true
	}
	if strings.HasPrefix(s[i:], "companion") {
		if a := spaceEnd(s, i+9); a > i+9 && strings.HasPrefix(s[a:], "object") {
			emit(chroma.Keyword, i, i+9)
			emit(chroma.Text, i+9, a)
			emit(chroma.Keyword, a, a+6)
			return a + 6 - i, true
		}
	}
	for _, d := range []struct {
		w  string
		st ktState
	}{{"class", ktClass}, {"interface", ktClass}, {"object", ktClass}, {"package", ktPackage},
		{"import", ktPackage}, {"val", ktProperty}, {"var", ktProperty}, {"fun", ktFunction}} {
		if strings.HasPrefix(s[i:], d.w) {
			if a := spaceEnd(s, i+len(d.w)); a > i+len(d.w) {
				emit(chroma.Keyword, i, i+len(d.w))
				emit(chroma.Text, i+len(d.w), a)
				push(d.st)
				return a - i, true
			}
		}
	}
	if we := wordEnd(s, i, bWord); ktKeywords[s[i:we]] {
		emit(chroma.Keyword, i, we)
		return we - i, true
	}
	if ch == '@' {
		if e := ktName(s, i+1); e > i+1 {
			emit(chroma.NameDecorator, i, e)
			return e - i, true
		}
	}
	if r, n := runeAt(s, i); unicode.Is(unicode.Lu, r) {
		if e := wordEnd(s, i+n, isKtStart); e < len(s) && s[e] == '.' {
			emit(chroma.NameClass, i, e)
			return e - i, true
		}
	}
	if e := ktName(s, i); e > i {
		emit(chroma.Name, i, e)
		return e - i, true
	}
	return 0, false
}

func allHex(s string) bool {
	for i := 0; i < len(s); i++ {
		if !isHexRune(rune(s[i])) {
			return false
		}
	}
	return true
}

// ktNumber matches the hex, binary, float and integer rules at i, in
// their order, or returns -1.
func ktNumber(s string, i int) (chroma.TokenType, int) {
	// digs returns the end of x+(_+x+)* at k, or k.
	digs := func(k int, ok func(rune) bool) int {
		e := wordEnd(s, k, ok)
		if e == k {
			return k
		}
		for {
			u := e
			for u < len(s) && s[u] == '_' {
				u++
			}
			if u == e {
				return e
			}
			f := wordEnd(s, u, ok)
			if f == u {
				return e
			}
			e = f
		}
	}
	dec := func(k int) int { return digs(k, isASCIIDigit) }
	intTail := func(e int) int { // [uU]?L?
		if e < len(s) && (s[e] == 'u' || s[e] == 'U') {
			e++
		}
		if e < len(s) && s[e] == 'L' {
			e++
		}
		return e
	}
	if s[i] == '0' && i+1 < len(s) {
		switch s[i+1] {
		case 'x', 'X':
			if e := digs(i+2, isHexRune); e > i+2 {
				return chroma.LiteralNumberHex, intTail(e)
			}
		case 'b', 'B':
			if e := digs(i+2, isBinRune); e > i+2 {
				return chroma.LiteralNumberBin, intTail(e)
			}
		}
	}
	exp := func(k int) int { // [eE][+-]?[0-9]+(_+[0-9]+)*, or -1
		if k >= len(s) || s[k] != 'e' && s[k] != 'E' {
			return -1
		}
		k++
		if k < len(s) && (s[k] == '+' || s[k] == '-') {
			k++
		}
		if e := dec(k); e > k {
			return e
		}
		return -1
	}
	f := func(k int) int { // [fF]?
		if k < len(s) && (s[k] == 'f' || s[k] == 'F') {
			return k + 1
		}
		return k
	}
	d := dec(i)
	if d > i && d < len(s) && s[d] == '.' {
		if e := dec(d + 1); e > d+1 {
			if x := exp(e); x >= 0 {
				e = x
			}
			return chroma.LiteralNumberFloat, f(e)
		}
	}
	if s[i] == '.' {
		if e := dec(i + 1); e > i+1 {
			if x := exp(e); x >= 0 {
				e = x
			}
			return chroma.LiteralNumberFloat, f(e)
		}
	}
	if d > i {
		if x := exp(d); x >= 0 {
			return chroma.LiteralNumberFloat, f(x)
		}
		if e := f(d); e > d {
			return chroma.LiteralNumberFloat, e
		}
		return chroma.LiteralNumberInteger, intTail(d)
	}
	return chroma.None, -1
}

// ktInterp is the string-interpol state.
func ktInterp(k *lex, s string, i int) (int, bool) {
	if s[i] != '$' {
		return 0, false
	}
	if e := ktName(s, i+1); e > i+1 {
		k.emit(chroma.LiteralStringInterpol, i, e)
		return e - i, true
	}
	if i+1 < len(s) && s[i+1] == '{' {
		for e := i + 2; e < len(s) && s[e] != '\n'; e++ {
			if s[e] == '}' {
				k.emit(chroma.LiteralStringInterpol, i, e+1)
				return e + 1 - i, true
			}
		}
	}
	return 0, false
}

func ktStringStep(k *lex, s string, i int, pop func()) (int, bool) {
	switch s[i] {
	case '\\':
		if i+1 < len(s) && strings.IndexByte(`tbnr'"\$`, s[i+1]) >= 0 {
			k.emit(chroma.LiteralStringEscape, i, i+2)
			return 2, true
		}
		if strings.HasPrefix(s[i:], `\u`) && i+6 <= len(s) && allHex(s[i+2:i+6]) {
			k.emit(chroma.LiteralStringEscape, i, i+6)
			return 6, true
		}
		return 0, false
	case '"':
		k.emit(chroma.LiteralStringDouble, i, i+1)
		pop()
		return 1, true
	case '$':
		if n, ok := ktInterp(k, s, i); ok {
			return n, ok
		}
		k.emit(chroma.LiteralStringDouble, i, i+1)
		return 1, true
	case '\n':
		return 0, false
	}
	e := i
	for e < len(s) && strings.IndexByte("\n\\\"$", s[e]) < 0 {
		e++
	}
	k.emit(chroma.LiteralStringDouble, i, e)
	return e - i, true
}

func ktRawStep(k *lex, s string, i int, pop func()) (int, bool) {
	if strings.HasPrefix(s[i:], `"""`) {
		k.emit(chroma.LiteralString, i, i+3)
		pop()
		return 3, true
	}
	// (?:[^$"]+|"{1,2}[^"])+
	e := i
	for e < len(s) {
		if s[e] != '$' && s[e] != '"' {
			for e < len(s) && s[e] != '$' && s[e] != '"' {
				e++
			}
			continue
		}
		if s[e] == '"' {
			q := e + 1
			if q < len(s) && s[q] == '"' {
				q++
			}
			if q < len(s) && s[q] != '"' {
				_, n := runeAt(s, q)
				e = q + n
				continue
			}
		}
		break
	}
	if e > i {
		k.emit(chroma.LiteralString, i, e)
		return e - i, true
	}
	if n, ok := ktInterp(k, s, i); ok {
		return n, ok
	}
	if s[i] == '$' {
		k.emit(chroma.LiteralString, i, i+1)
		return 1, true
	}
	return 0, false
}
