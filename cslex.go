package dirview

import (
	"strings"

	"github.com/alecthomas/chroma/v2"
)

// csTokens lexes C# as chroma's C# lexer does. Its rules live in chroma's
// lexers/embedded/c#.xml, with dot_all and ensure_nl; this follows them
// state by state, quirks included: a line that starts with [ is an
// attribute up to the next ], blank lines before it included, a string
// ends at a newline, and three single quotes make a character.
func csTokens(code string) []chroma.Token {
	l := newLex(code)
	c := &l
	s := code + "\n"
	stack := []csState{csRoot}
	for i := 0; i < len(code); {
		top := stack[len(stack)-1]
		n, ok := 0, false
		switch top {
		case csRoot:
			n, ok = csRootStep(c, s, i, &stack)
		case csClass:
			stack = stack[:len(stack)-1]
			if e := csName(s, i); e > i {
				c.emit(chroma.NameClass, i, e)
				n = e - i
			}
			ok = true
		case csNamespace:
			if s[i] == '(' {
				stack = stack[:len(stack)-1]
				n, ok = 0, true
				break
			}
			e := i
			for {
				if f := csName(s, e); f > e {
					e = f
				} else if e < len(s) && s[e] == '.' {
					e++
				} else {
					break
				}
			}
			if e > i {
				c.emit(chroma.NameNamespace, i, e)
				stack = stack[:len(stack)-1]
				n, ok = e-i, true
			}
		}
		if !ok {
			if s[i] == '\n' && top != csRoot {
				stack = stack[:1]
				continue
			}
			_, n = runeAt(s, i)
			c.emit(chroma.Error, i, i+n)
		}
		i += n
	}
	c.clip(len(code))
	return c.tokens()
}

type csState uint8

const (
	csRoot csState = iota
	csClass
	csNamespace
)

var (
	csKeywords = setOf("as", "await", "base", "break", "by", "case", "catch", "checked", "continue", "default",
		"delegate", "do", "else", "event", "finally", "fixed", "for", "foreach", "goto", "if", "in", "init", "is",
		"let", "lock", "new", "on", "out", "params", "readonly", "ref", "return", "sizeof", "stackalloc",
		"switch", "this", "throw", "try", "typeof", "unchecked", "virtual", "void", "while", "get", "set",
		"yield", "add", "remove", "value", "alias", "ascending", "descending", "from", "group", "into",
		"orderby", "select", "thenby", "where", "join", "equals")
	csDeclarations = setOf("abstract", "async", "const", "enum", "explicit", "extern", "implicit", "internal",
		"operator", "override", "partial", "private", "protected", "public", "static", "sealed", "unsafe",
		"volatile")
	csTypes = setOf("bool", "byte", "char", "decimal", "double", "dynamic", "float", "int", "long", "object",
		"sbyte", "short", "string", "uint", "ulong", "ushort", "var")
	csDirectives = setOf("if", "endif", "else", "elif", "define", "undef", "line", "error", "warning", "region",
		"endregion", "pragma", "nullable")
)

// csName returns the end of @?[_a-zA-Z]\w* at i, or i.
func csName(s string, i int) int {
	k := i
	if k < len(s) && s[k] == '@' {
		k++
	}
	if e := identEnd(s, k); e > k {
		return e
	}
	return i
}

// csVerbatim matches (""|[^"])*" at i, the body and close of a verbatim
// string, or returns -1. With no lone closing quote, the engine closes
// the string at the first quote of the last "" pair.
func csVerbatim(s string, i int) int {
	pair := func(p int) int {
		if strings.HasPrefix(s[p:], `""`) {
			return p + 2
		}
		return -1
	}
	other := func(p int) int {
		if s[p] == '"' {
			return -1
		}
		_, n := runeAt(s, p)
		return p + n
	}
	close := func(p int) int {
		if s[p] == '"' {
			return p + 1
		}
		return -1
	}
	return starLoop(s, i, pair, other, close)
}

func csRootStep(c *lex, s string, i int, stack *[]csState) (int, bool) {
	emit := c.emit
	push := func(st csState) { *stack = append(*stack, st) }
	ch := s[i]
	if atLineStart(s, i) {
		if k := spaceEnd(s, i); k < len(s) && s[k] == '[' {
			if e := strings.IndexByte(s[k+1:], ']'); e >= 0 {
				emit(chroma.NameAttribute, i, k+1+e+1)
				return k + 2 + e - i, true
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
		e := i + 2
		for e < len(s) && s[e] != '\n' && s[e] != '\r' {
			e++
		}
		t := chroma.CommentSingle
		if strings.HasPrefix(s[i:], "///") {
			t = chroma.CommentSpecial
		}
		emit(t, i, e)
		return e - i, true
	}
	if strings.HasPrefix(s[i:], "/*") {
		if k := strings.Index(s[i+2:], "*/"); k >= 0 {
			emit(chroma.CommentMultiline, i, i+2+k+2)
			return k + 4, true
		}
	}
	switch {
	case ch == '\n':
		emit(chroma.Text, i, i+1)
		return 1, true
	case strings.IndexByte("~!%^&*()+=|[]:;,.<>/?-{}", ch) >= 0:
		emit(chroma.Punctuation, i, i+1)
		return 1, true
	}
	for _, p := range []string{`@"`, `$@"`, `$"`} {
		if strings.HasPrefix(s[i:], p) {
			if e := csVerbatim(s, i+len(p)); e >= 0 {
				emit(chroma.LiteralString, i, e)
				return e - i, true
			}
			if p != `$@"` {
				break
			}
		}
	}
	if ch == '"' {
		k := i + 1
		for {
			if s[k] == '\\' && k+1 < len(s) && (s[k+1] == '\\' || s[k+1] == '"') {
				k += 2
				continue
			}
			if s[k] == '"' || s[k] == '\n' {
				break
			}
			_, n := runeAt(s, k)
			k += n
		}
		emit(chroma.LiteralString, i, k+1)
		return k + 1 - i, true
	}
	if ch == '\'' && i+1 < len(s) {
		_, n := runeAt(s, i+1)
		if s[i+1] == '\\' && i+2 < len(s) {
			_, m := runeAt(s, i+2)
			if e := i + 2 + m; e < len(s) && s[e] == '\'' {
				emit(chroma.LiteralStringChar, i, e+1)
				return e + 1 - i, true
			}
		} else if e := i + 1 + n; s[i+1] != '\\' && e < len(s) && s[e] == '\'' {
			emit(chroma.LiteralStringChar, i, e+1)
			return e + 1 - i, true
		}
	}
	if e := csNumber(s, i); e >= 0 {
		emit(chroma.LiteralNumber, i, e)
		return e - i, true
	}
	if ch == '#' {
		k := i + 1
		for k < len(s) && (s[k] == ' ' || s[k] == '\t') {
			k++
		}
		if e := bWordEnd(s, k); csDirectives.has(s[k:e]) {
			emit(chroma.CommentPreproc, i, e)
			return e - i, true
		}
	}
	we := bWordEnd(s, i)
	w := s[i:we]
	if w == "extern" && !wordBefore(s, i) {
		if k := spaceEnd(s, we); k > we && strings.HasPrefix(s[k:], "alias") && !wordAt(s, k+5) {
			emit(chroma.Keyword, i, we)
			emit(chroma.Text, we, k)
			emit(chroma.Keyword, k, k+5)
			return k + 5 - i, true
		}
	}
	if csKeywords.has(w) {
		emit(chroma.Keyword, i, we)
		return we - i, true
	}
	if strings.HasPrefix(s[i:], "global::") {
		emit(chroma.Keyword, i, i+6)
		emit(chroma.Punctuation, i+6, i+8)
		return 8, true
	}
	switch {
	case csDeclarations.has(w):
		emit(chroma.KeywordDeclaration, i, we)
		return we - i, true
	case csTypes.has(w):
		e := we
		if e < len(s) && s[e] == '?' {
			e++
		}
		emit(chroma.KeywordType, i, e)
		return e - i, true
	case w == "true" || w == "false" || w == "null":
		emit(chroma.KeywordConstant, i, we)
		return we - i, true
	}
	for _, kw := range []string{"class", "struct", "record", "interface", "namespace", "using"} {
		if strings.HasPrefix(s[i:], kw) {
			if k := spaceEnd(s, i+len(kw)); k > i+len(kw) {
				emit(chroma.Keyword, i, i+len(kw))
				emit(chroma.Text, i+len(kw), k)
				if kw == "namespace" || kw == "using" {
					push(csNamespace)
				} else {
					push(csClass)
				}
				return k - i, true
			}
		}
	}
	if e := csName(s, i); e > i {
		emit(chroma.Name, i, e)
		return e - i, true
	}
	return 0, false
}

// csNumber matches 0[xX][0-9a-fA-F]+[Ll]?|\d[_\d]*(\.\d*)?([eE][+-]?\d+)?
// [flFLdD]? at i, or returns -1.
func csNumber(s string, i int) int {
	if strings.HasPrefix(s[i:], "0x") || strings.HasPrefix(s[i:], "0X") {
		if e := wordEnd(s, i+2, isHexRune); e > i+2 {
			if e < len(s) && (s[e] == 'l' || s[e] == 'L') {
				e++
			}
			return e
		}
	}
	e := digitsEnd(s, i)
	if e == i {
		return -1
	}
	e = wordEnd(s, e, func(r rune) bool { return r == '_' || isUniDigit(r) })
	if e < len(s) && s[e] == '.' {
		e = digitsEnd(s, e+1)
	}
	if e < len(s) && (s[e] == 'e' || s[e] == 'E') {
		k := e + 1
		if k < len(s) && (s[k] == '+' || s[k] == '-') {
			k++
		}
		if d := digitsEnd(s, k); d > k {
			e = d
		}
	}
	if e < len(s) && strings.IndexByte("flFLdD", s[e]) >= 0 {
		e++
	}
	return e
}
