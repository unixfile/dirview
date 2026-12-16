package dirview

import (
	"strings"

	"github.com/alecthomas/chroma/v2"
)

// cppTokens lexes C++ as chroma's C++ lexer does. Its rules live in
// chroma's lexers/embedded/c++.xml and share most states with C's; this
// follows them, quirks included: a { in a statement starts a new root, a
// name after class or struct is a class even in a template's brackets,
// and a raw string is lexed as an ordinary one, since the rule's {,16}
// reads as literal text in chroma's regex engine.
func cppTokens(code string) []chroma.Token {
	src := code
	if !strings.HasSuffix(src, "\n") {
		src += "\n"
	}
	c := &cLex{lex: newLex(src), cpp: true}
	c.run(src, 0, len(code))
	c.clip(len(code))
	return c.tokens()
}

var (
	cppKeywords = setOf("reinterpret_cast", "static_assert", "thread_local", "dynamic_cast", "static_cast",
		"const_cast", "co_return", "protected", "namespace", "consteval", "constexpr", "typename", "co_await",
		"co_yield", "operator", "restrict", "explicit", "template", "override", "noexcept", "requires", "decltype",
		"alignof", "private", "alignas", "virtual", "mutable", "nullptr", "concept", "export", "friend", "typeid",
		"throws", "public", "delete", "final", "throw", "catch", "using", "this", "new", "try")
	cppClassWords = setOf("class", "struct", "enum", "union")
	cppTypes      = setOf("bool", "int", "long", "float", "short", "double", "char", "char8_t", "char16_t",
		"char32_t", "wchar_t", "unsigned", "signed", "void",
		"int8_t", "int16_t", "int32_t", "int64_t", "uint8_t", "uint16_t", "uint32_t", "uint64_t",
		"int_fast8_t", "int_fast16_t", "int_fast32_t", "int_fast64_t",
		"uint_fast8_t", "uint_fast16_t", "uint_fast32_t", "uint_fast64_t",
		"int_least8_t", "int_least16_t", "int_least32_t", "int_least64_t",
		"uint_least8_t", "uint_least16_t", "uint_least32_t", "uint_least64_t")
	cppReserved = setOf("typename", "__inline", "restrict", "_inline", "thread", "inline", "naked",
		"__m128i", "__m128d", "__m128", "__m64",
		"__forceinline", "__identifier", "__unaligned", "__declspec", "__fastcall", "__stdcall", "__finally",
		"__except", "__assume", "__int32", "__cdecl", "__int64", "__based", "__leave", "__int16", "__raise",
		"__noop", "__int8", "__w64", "__try", "__asm")
)

// cppStatements is the C++ lexer's statements state.
func (c *cLex) cppStatements(s string, base, i int, stack *[]cState) (int, bool) {
	ch := s[i]
	var w string
	free := false
	e := i
	if isIdentStart(ch) {
		e = bWordEnd(s, i+1)
		w = s[i:e]
		free = !wordAt(s, e)
	}
	switch {
	case free && cppKeywords.has(w):
		c.emit(chroma.Keyword, base+i, base+e)
		return e - i, true
	case free && w == "enum":
		k := spaceEnd(s, e)
		if k > e && strings.HasPrefix(s[k:], "class") && !wordAt(s, k+5) {
			m := spaceEnd(s, k+5)
			c.emit(chroma.Keyword, base+i, base+e)
			c.emit(chroma.Text, base+e, base+k)
			c.emit(chroma.Keyword, base+k, base+k+5)
			c.emit(chroma.Text, base+k+5, base+m)
			*stack = append(*stack, cClassname)
			return m - i, true
		}
		fallthrough
	case free && cppClassWords.has(w):
		m := spaceEnd(s, e)
		c.emit(chroma.Keyword, base+i, base+e)
		c.emit(chroma.Text, base+e, base+m)
		*stack = append(*stack, cClassname)
		return m - i, true
	}
	if strings.HasPrefix(s[i:], "[[") {
		if m := attributeEnd(s, i); m >= 0 {
			c.emit(chroma.NameAttribute, base+i, base+m)
			return m - i, true
		}
	}
	if ch == 'R' && strings.HasPrefix(s[i+1:], "\"") {
		if n, ok := c.rawString(s, base, i); ok {
			return n, true
		}
	}
	affix := 0
	switch {
	case strings.HasPrefix(s[i:], "u8\""):
		affix = 2
	case (ch == 'u' || ch == 'U' || ch == 'L') && i+1 < len(s) && s[i+1] == '"':
		affix = 1
	case ch == '"':
		affix = 0
	default:
		affix = -1
	}
	if affix >= 0 {
		c.emit(chroma.LiteralStringAffix, base+i, base+i+affix)
		c.emit(chroma.LiteralString, base+i+affix, base+i+affix+1)
		*stack = append(*stack, cString)
		return affix + 1, true
	}
	if ch == 'L' && i+1 < len(s) && s[i+1] == '\'' {
		if q := cChar(s, i+2); q >= 0 {
			c.emit(chroma.LiteralStringAffix, base+i, base+i+1)
			c.emit(chroma.LiteralStringChar, base+i+1, base+q)
			return q - i, true
		}
	}
	if ch == '\'' {
		if q := cChar(s, i+1); q >= 0 {
			c.emit(chroma.LiteralStringChar, base+i, base+q)
			return q - i, true
		}
	}
	if t, n := cppNumber(s, i); n >= 0 {
		c.emit(t, base+i, base+n)
		return n - i, true
	}
	if ch == '*' && i+1 < len(s) && s[i+1] == '/' {
		c.emit(chroma.Error, base+i, base+i+2)
		return 2, true
	}
	if strings.IndexByte("~!%^&*+=|?:<>/-", ch) >= 0 {
		c.emit(chroma.Operator, base+i, base+i+1)
		return 1, true
	}
	if strings.IndexByte("()[],.", ch) >= 0 {
		c.emit(chroma.Punctuation, base+i, base+i+1)
		return 1, true
	}
	if !isIdentStart(ch) {
		return 0, false
	}
	switch {
	case free && cKeywords.has(w):
		c.emit(chroma.Keyword, base+i, base+e)
		return e - i, true
	case free && cppTypes.has(w):
		c.emit(chroma.KeywordType, base+i, base+e)
		return e - i, true
	case free && cppReserved.has(w):
		c.emit(chroma.KeywordReserved, base+i, base+e)
		return e - i, true
	case free && cBuiltins.has(w):
		c.emit(chroma.NameBuiltin, base+i, base+e)
		return e - i, true
	}
	k := spaceEnd(s, e)
	if k < len(s) && s[k] == ':' && (k+1 == len(s) || s[k+1] != ':') {
		c.emit(chroma.NameLabel, base+i, base+e)
		c.emit(chroma.Text, base+e, base+k)
		c.emit(chroma.Punctuation, base+k, base+k+1)
		return k + 1 - i, true
	}
	c.emit(chroma.Name, base+i, base+e)
	return e - i, true
}

// attributeEnd matches \[\[.+\]\] at i: the last ]] on the line that
// leaves at least one character between the brackets. It returns -1
// without one.
func attributeEnd(s string, i int) int {
	end := lineEnd(s, i)
	if m := strings.LastIndex(s[i+2:end], "]]"); m >= 1 {
		return i + 2 + m + 2
	}
	return -1
}

// rawString is the rule (R)(")([^\\()\s]{,16})(\()((?:.|\n)*?)(\)\3)(").
// Chroma's regex engine reads {,16} as the literal text "{,16}", so the
// delimiter is one character and that text, and R"(x)" is no match.
func (c *cLex) rawString(s string, base, i int) (int, bool) {
	j := i + 2
	r, n := runeAt(s, j)
	if n == 0 || r == '\\' || r == '(' || r == ')' || isSpace(r) {
		return 0, false
	}
	delim := s[j:j+n] + "{,16}"
	if !strings.HasPrefix(s[j:], delim+"(") {
		return 0, false
	}
	body := j + len(delim) + 1
	k := strings.Index(s[body:], ")"+delim+"\"")
	if k < 0 {
		return 0, false
	}
	k += body
	end := k + 1 + len(delim) + 1
	c.emit(chroma.LiteralStringAffix, base+i, base+i+1)
	c.emit(chroma.LiteralString, base+i+1, base+j)
	c.emit(chroma.LiteralStringDelimiter, base+j, base+body)
	c.emit(chroma.LiteralString, base+body, base+k)
	c.emit(chroma.LiteralStringDelimiter, base+k, base+end-1)
	c.emit(chroma.LiteralString, base+end-1, base+end)
	return end - i, true
}

// quotedDigits matches d('?d+)* from i for a digit class: digits, each
// later run optionally after one quote. It returns i if no digit starts.
func quotedDigits(s string, i int, digit func(rune) bool) int {
	if i >= len(s) || !digit(rune(s[i])) {
		return i
	}
	for {
		i = wordEnd(s, i, digit)
		if i+1 < len(s) && s[i] == '\'' && digit(rune(s[i+1])) {
			i++
			continue
		}
		return i
	}
}

func isBinRune(r rune) bool    { return r == '0' || r == '1' }
func isASCIIDigit(r rune) bool { return r >= '0' && r <= '9' }

// cppNumber matches the C++ lexer's number rules at i in their order.
func cppNumber(s string, i int) (chroma.TokenType, int) {
	if e := cFloat(s, i); e >= 0 {
		return chroma.LiteralNumberFloat, e
	}
	if i >= len(s) || !isDigit(s[i]) {
		return chroma.None, -1
	}
	if s[i] == '0' && i+1 < len(s) {
		switch s[i+1] {
		case 'x', 'X':
			if h := quotedDigits(s, i+2, isHexRune); h > i+2 {
				return chroma.LiteralNumberHex, suffixEnd(s, h)
			}
		}
		o := i + 1
		if s[o] == '\'' {
			o++
		}
		if q := quotedDigits(s, o, isOctRune); q > o {
			return chroma.LiteralNumberOct, suffixEnd(s, q)
		}
		switch s[i+1] {
		case 'b', 'B':
			if b := quotedDigits(s, i+2, isBinRune); b > i+2 {
				return chroma.LiteralNumberBin, suffixEnd(s, b)
			}
		}
	}
	return chroma.LiteralNumberInteger, suffixEnd(s, quotedDigits(s, i, isASCIIDigit))
}

// classname is the C++ lexer's state after class, struct, enum or union.
func (c *cLex) classname(s string, base, i int, stack *[]cState) (int, bool) {
	pop := func() { *stack = (*stack)[:len(*stack)-1] }
	if strings.HasPrefix(s[i:], "[[") {
		if m := attributeEnd(s, i); m >= 0 {
			k := spaceEnd(s, m)
			c.emit(chroma.NameAttribute, base+i, base+m)
			c.emit(chroma.Text, base+m, base+k)
			return k - i, true
		}
	}
	if isIdentStart(s[i]) {
		e := bWordEnd(s, i+1)
		c.emit(chroma.NameClass, base+i, base+e)
		pop()
		return e - i, true
	}
	if k := spaceEnd(s, i); k < len(s) && (s[k] == '>' || s[k] == '{') {
		c.emit(chroma.Text, base+i, base+k)
		pop()
		return k - i, true
	}
	return 0, false
}

// cppIncludeTail matches (\s+)("[^"]+?"|<[^>]+?>) at j and returns the
// ends of both groups, or -1.
func cppIncludeTail(s string, j int) (int, int) {
	k := spaceEnd(s, j)
	if k == j || k >= len(s) {
		return -1, -1
	}
	var closer byte
	switch s[k] {
	case '"':
		closer = '"'
	case '<':
		closer = '>'
	default:
		return -1, -1
	}
	if m := strings.IndexByte(s[k+1:], closer); m >= 1 {
		return k, k + 1 + m + 1
	}
	return -1, -1
}
