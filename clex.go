package dirview

import (
	"strings"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v2"
)

// cTokens lexes C as chroma's C lexer does. Its rules live in chroma's
// lexers/embedded/c.xml; this follows them state by state, quirks
// included: a ternary's middle operand is a label, an indented directive
// after a line with trailing blanks is an error, and the groups of a
// function's head are lexed again on their own, so a rule that looks
// around sees only the group.
func cTokens(code string) []chroma.Token {
	src := code
	if !strings.HasSuffix(src, "\n") {
		// The lexer sets ensure_nl: rules see a final newline that
		// the loop never starts a token on.
		src += "\n"
	}
	c := &cLex{lex: newLex(src)}
	c.run(src, 0, len(code))
	c.clip(len(code))
	return c.tokens()
}

// cLex lexes C, or C++ where cpp is set: chroma's two lexers share
// their states for whitespace, functions, strings and directives.
type cLex struct {
	lex
	cpp bool
}

type cState uint8

const (
	cRoot cState = iota
	cStatement
	cFunction
	cString
	cMacro
	cIf0
	cClassname
)

// clip drops what lies past n, the newline that ensure_nl added.
func (l *lex) clip(n int) {
	for len(l.spans) > 0 {
		sp := &l.spans[len(l.spans)-1]
		if sp.from >= n {
			l.spans = l.spans[:len(l.spans)-1]
			continue
		}
		if sp.to > n {
			sp.to = n
		}
		break
	}
}

// run lexes s, which sits at base in the source, from the root state, as
// chroma's lexer does a text or a usingself group: lookarounds, ^ and \b
// see s alone. Tokens start only before end.
func (c *cLex) run(s string, base, end int) {
	stack := []cState{cRoot}
	for i := 0; i < end; {
		top := stack[len(stack)-1]
		n, ok := 0, false
		switch top {
		case cRoot:
			if n, ok = c.whitespace(s, base, i, &stack); ok {
				break
			}
			if n, ok = c.funcHead(s, base, i, &stack); ok {
				break
			}
			stack = append(stack, cStatement)
			continue
		case cStatement, cFunction:
			if n, ok = c.whitespace(s, base, i, &stack); ok {
				break
			}
			if c.cpp {
				n, ok = c.cppStatements(s, base, i, &stack)
			} else {
				n, ok = c.statements(s, base, i, &stack)
			}
			if ok {
				break
			}
			ch := s[i]
			if ch != '{' && ch != '}' && ch != ';' {
				break
			}
			c.emit(chroma.Punctuation, base+i, base+i+1)
			n, ok = 1, true
			switch {
			case top == cFunction && ch == '{':
				stack = append(stack, cFunction)
			case top == cFunction && ch == '}':
				stack = stack[:len(stack)-1]
			case top == cStatement && ch == ';', c.cpp && top == cStatement && ch == '}':
				stack = stack[:len(stack)-1]
			case c.cpp && top == cStatement && ch == '{':
				stack = append(stack, cRoot)
			}
		case cString:
			n, ok = c.str(s, base, i, &stack)
		case cMacro:
			n, ok = c.macro(s, base, i, &stack)
		case cIf0:
			n, ok = c.if0(s, base, i, &stack)
		case cClassname:
			n, ok = c.classname(s, base, i, &stack)
		}
		if !ok {
			if s[i] == '\n' && top != cRoot {
				stack = stack[:1]
				continue
			}
			_, n = runeAt(s, i)
			c.emit(chroma.Error, base+i, base+i+n)
		}
		i += n
		if len(stack) == 0 {
			c.emit(chroma.Error, base+i, base+len(s))
			return
		}
	}
}

func atLineStart(s string, i int) bool { return i == 0 || s[i-1] == '\n' }

// spaceEnd returns the end of the run of \s from i.
func spaceEnd(s string, i int) int { return wordEnd(s, i, isSpace) }

// bWord is a word character as \b reads it: \w and the zero-width joiners.
func bWord(r rune) bool { return isWord(r) || r == '\u200c' || r == '\u200d' }

// wordBefore reports whether the rune before i is a word character for \b.
func wordBefore(s string, i int) bool {
	if i == 0 {
		return false
	}
	r, _ := utf8.DecodeLastRuneInString(s[:i])
	return bWord(r)
}

// wordAt reports whether the rune at i is a word character for \b.
func wordAt(s string, i int) bool {
	if i >= len(s) {
		return false
	}
	r, _ := runeAt(s, i)
	return bWord(r)
}

func isIdentStart(c byte) bool { return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

// lineComment ends the C rule //(\n|[\w\W]*?[^\\]\n): at the first
// newline not escaped by a backslash, which a newline right after the
// slashes never is. It returns -1 without one.
func lineComment(s string, i int) int {
	if i+2 < len(s) && s[i+2] == '\n' {
		return i + 3
	}
	for j := i + 3; j < len(s); j++ {
		if s[j] == '\n' && s[j-1] != '\\' {
			return j + 1
		}
	}
	return -1
}

// blockComment ends /(\\\n)?[*][\w\W]*?[*](\\\n)?/ at i, or returns -1;
// open reports whether its opening matched at all.
func blockComment(s string, i int) (end int, open bool) {
	b := i + 1
	if strings.HasPrefix(s[b:], "\\\n") {
		b += 2
	}
	if b >= len(s) || s[b] != '*' {
		return -1, false
	}
	for k := b + 1; k < len(s); k++ {
		if s[k] != '*' {
			continue
		}
		if strings.HasPrefix(s[k+1:], "\\\n/") {
			return k + 4, true
		}
		if k+1 < len(s) && s[k+1] == '/' {
			return k + 2, true
		}
	}
	return -1, true
}

// inlineComments lists the ends of /[*].*?[*]/ at i, shortest first: the
// lazy match and each longer one backtracking reaches, all on one line.
func inlineComments(s string, i int) []int {
	if !strings.HasPrefix(s[i:], "/*") {
		return nil
	}
	var ends []int
	for k := i + 2; k+1 < len(s) && s[k] != '\n'; k++ {
		if s[k] == '*' && s[k+1] == '/' {
			ends = append(ends, k+2)
		}
	}
	return ends
}

// directivePrefix matches ^(\s*(?:/[*].*?[*]/\s*)?) followed by what
// tail accepts at the prefix's end, as the regex backtracks. It returns
// the prefix's end and tail's.
func directivePrefix(s string, i int, tail func(int) int) (int, int) {
	j := spaceEnd(s, i)
	for _, e := range inlineComments(s, j) {
		k := spaceEnd(s, e)
		if t := tail(k); t >= 0 {
			return k, t
		}
	}
	if t := tail(j); t >= 0 {
		return j, t
	}
	return -1, -1
}

// ifZero matches #if\s+0 at k.
func ifZero(s string, k int) int {
	if !strings.HasPrefix(s[k:], "#if") {
		return -1
	}
	j := spaceEnd(s, k+3)
	if j > k+3 && j < len(s) && s[j] == '0' {
		return j + 1
	}
	return -1
}

// whitespace is the C lexer's whitespace state, which the others include.
func (c *cLex) whitespace(s string, base, i int, stack *[]cState) (int, bool) {
	ch := s[i]
	if atLineStart(s, i) {
		if e := ifZero(s, i); e >= 0 {
			c.emit(chroma.CommentPreproc, base+i, base+e)
			*stack = append(*stack, cIf0)
			return e - i, true
		}
		if ch == '#' {
			c.emit(chroma.CommentPreproc, base+i, base+i+1)
			*stack = append(*stack, cMacro)
			return 1, true
		}
		if k, e := directivePrefix(s, i, func(k int) int { return ifZero(s, k) }); k >= 0 {
			c.run(s[i:k], base+i, k-i)
			c.emit(chroma.CommentPreproc, base+k, base+e)
			*stack = append(*stack, cIf0)
			return e - i, true
		}
		hash := func(k int) int {
			if k < len(s) && s[k] == '#' {
				return k + 1
			}
			return -1
		}
		if k, e := directivePrefix(s, i, hash); k >= 0 {
			c.run(s[i:k], base+i, k-i)
			c.emit(chroma.CommentPreproc, base+k, base+e)
			*stack = append(*stack, cMacro)
			return e - i, true
		}
	}
	switch {
	case ch == '\n':
		c.emit(chroma.Text, base+i, base+i+1)
		return 1, true
	case ch == '\\' && i+1 < len(s) && s[i+1] == '\n':
		// \s+ comes first but cannot start on a backslash.
		c.emit(chroma.Text, base+i, base+i+2)
		return 2, true
	case ch == '/':
		if i+1 < len(s) && s[i+1] == '/' {
			if e := lineComment(s, i); e >= 0 {
				c.emit(chroma.CommentSingle, base+i, base+e)
				return e - i, true
			}
		}
		if e, open := blockComment(s, i); e >= 0 {
			c.emit(chroma.CommentMultiline, base+i, base+e)
			return e - i, true
		} else if open {
			c.emit(chroma.CommentMultiline, base+i, base+len(s))
			return len(s) - i, true
		}
		return 0, false
	}
	if e := spaceEnd(s, i); e > i {
		c.emit(chroma.Text, base+i, base+e)
		return e - i, true
	}
	return 0, false
}

var (
	cKeywords = setOf("restricted", "volatile", "continue", "register", "default", "typedef", "struct", "extern",
		"switch", "sizeof", "static", "return", "union", "while", "const", "break", "goto", "enum", "else", "case",
		"auto", "for", "asm", "if", "do")
	cTypes = setOf("bool", "int", "long", "float", "short", "double", "char", "char8_t", "char16_t", "char32_t",
		"unsigned", "signed", "void",
		"int8_t", "int16_t", "int32_t", "int64_t", "uint8_t", "uint16_t", "uint32_t", "uint64_t",
		"int_fast8_t", "int_fast16_t", "int_fast32_t", "int_fast64_t",
		"uint_fast8_t", "uint_fast16_t", "uint_fast32_t", "uint_fast64_t",
		"int_least8_t", "int_least16_t", "int_least32_t", "int_least64_t",
		"uint_least8_t", "uint_least16_t", "uint_least32_t", "uint_least64_t")
	cReserved = setOf("typename", "__inline", "restrict", "_inline", "thread", "inline", "naked",
		"__m128i", "__m128d", "__m128", "__m64",
		"__forceinline", "__identifier", "__unaligned", "__declspec", "__fastcall", "__finally", "__stdcall",
		"__wchar_t", "__assume", "__except", "__int32", "__cdecl", "__int16", "__leave", "__based", "__raise",
		"__int64", "__noop", "__int8", "__w64", "__try", "__asm")
	cBuiltins = setOf("true", "false", "NULL")
)

// digitsEnd returns the end of the run of \d from i.
func digitsEnd(s string, i int) int {
	for i < len(s) {
		if c := s[i]; c < utf8.RuneSelf {
			if !isDigit(c) {
				break
			}
			i++
			continue
		}
		r, n := runeAt(s, i)
		if !isUniDigit(r) {
			break
		}
		i += n
	}
	return i
}

// suffixEnd returns the end of [LlUu]* from i.
func suffixEnd(s string, i int) int {
	for i < len(s) && strings.IndexByte("LlUu", s[i]) >= 0 {
		i++
	}
	return i
}

// cExponent matches [eE][+-]?\d+[LlUu]* at i, or returns -1.
func cExponent(s string, i int) int {
	if i >= len(s) || s[i] != 'e' && s[i] != 'E' {
		return -1
	}
	i++
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		i++
	}
	if e := digitsEnd(s, i); e > i {
		return suffixEnd(s, e)
	}
	return -1
}

// cFloat matches the two float rules shared by C and C++ at i, or
// returns -1.
func cFloat(s string, i int) int {
	d := digitsEnd(s, i)
	if d == i {
		if s[i] != '.' {
			return -1
		}
		f := digitsEnd(s, i+1)
		if f == i+1 {
			return -1
		}
		if e := cExponent(s, f); e >= 0 {
			return e
		}
		return optF(s, f)
	}
	if d < len(s) && s[d] == '.' {
		if e := cExponent(s, digitsEnd(s, d+1)); e >= 0 {
			return e
		}
	}
	if e := cExponent(s, d); e >= 0 {
		return e
	}
	if d < len(s) && s[d] == '.' {
		return optF(s, digitsEnd(s, d+1))
	}
	if d < len(s) && (s[d] == 'f' || s[d] == 'F') {
		return optF(s, d+1)
	}
	return -1
}

// cNumber matches the C lexer's number rules at i in their order.
func cNumber(s string, i int) (chroma.TokenType, int) {
	if e := cFloat(s, i); e >= 0 {
		return chroma.LiteralNumberFloat, e
	}
	d := digitsEnd(s, i)
	if d == i {
		return chroma.None, -1
	}
	if s[i] == '0' && i+1 < len(s) && s[i+1] == 'x' {
		if h := wordEnd(s, i+2, isHexRune); h > i+2 {
			return chroma.LiteralNumberHex, suffixEnd(s, h)
		}
	}
	if s[i] == '0' {
		if o := wordEnd(s, i+1, isOctRune); o > i+1 {
			return chroma.LiteralNumberOct, suffixEnd(s, o)
		}
	}
	return chroma.LiteralNumberInteger, suffixEnd(s, d)
}

func optF(s string, i int) int {
	if i < len(s) && (s[i] == 'f' || s[i] == 'F') {
		return i + 1
	}
	return i
}

func isHexRune(r rune) bool {
	return r >= '0' && r <= '9' || r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F'
}
func isOctRune(r rune) bool { return r >= '0' && r <= '7' }

// cChar matches a character literal after its opening quote at q, or
// returns -1, trying the rule's alternatives in order.
func cChar(s string, q int) int {
	closes := func(k int) bool { return k < len(s) && s[k] == '\'' }
	if q >= len(s) {
		return -1
	}
	if s[q] == '\\' {
		if q+1 < len(s) && s[q+1] != '\n' {
			if _, n := runeAt(s, q+1); closes(q + 1 + n) {
				return q + 2 + n
			}
		}
		o := q + 1
		for o < len(s) && o < q+4 && isOctRune(rune(s[o])) {
			o++
		}
		for ; o > q+1; o-- {
			if closes(o) {
				return o + 1
			}
		}
		if q+1 < len(s) && s[q+1] == 'x' {
			h := q + 2
			for h < len(s) && h < q+4 && isHexRune(rune(s[h])) {
				h++
			}
			for ; h > q+2; h-- {
				if closes(h) {
					return h + 1
				}
			}
		}
		return -1
	}
	if s[q] == '\'' || s[q] == '\n' {
		return -1
	}
	if _, n := runeAt(s, q); closes(q + n) {
		return q + n + 1
	}
	return -1
}

// statements is the C lexer's statements state.
func (c *cLex) statements(s string, base, i int, stack *[]cState) (int, bool) {
	ch := s[i]
	if ch == 'L' && i+1 < len(s) && (s[i+1] == '"' || s[i+1] == '\'') {
		if s[i+1] == '"' {
			c.emit(chroma.LiteralStringAffix, base+i, base+i+1)
			c.emit(chroma.LiteralString, base+i+1, base+i+2)
			*stack = append(*stack, cString)
			return 2, true
		}
		if e := cChar(s, i+2); e >= 0 {
			c.emit(chroma.LiteralStringAffix, base+i, base+i+1)
			c.emit(chroma.LiteralStringChar, base+i+1, base+e)
			return e - i, true
		}
	}
	switch ch {
	case '"':
		c.emit(chroma.LiteralString, base+i, base+i+1)
		*stack = append(*stack, cString)
		return 1, true
	case '\'':
		if e := cChar(s, i+1); e >= 0 {
			c.emit(chroma.LiteralStringChar, base+i, base+e)
			return e - i, true
		}
	}
	if t, e := cNumber(s, i); e >= 0 {
		c.emit(t, base+i, base+e)
		return e - i, true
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
	e := wordEnd(s, i+1, bWord)
	w := s[i:e]
	free := !wordAt(s, e) // \b after a word that ends the \w run
	switch {
	case free && cKeywords[w]:
		c.emit(chroma.Keyword, base+i, base+e)
		return e - i, true
	case free && cTypes[w], free && !wordBefore(s, i) && ch >= 'a' && ch <= 'z' && len(w) >= 3 && strings.HasSuffix(w, "_t"):
		c.emit(chroma.KeywordType, base+i, base+e)
		return e - i, true
	case free && cReserved[w]:
		c.emit(chroma.KeywordReserved, base+i, base+e)
		return e - i, true
	case free && cBuiltins[w]:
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
	if k < len(s) && s[k] == '(' && !wordBefore(s, i) {
		c.emit(chroma.NameFunction, base+i, base+e)
		return e - i, true
	}
	c.emit(chroma.Name, base+i, base+e)
	return e - i, true
}

// funcHead is the root state's two rules for a function's head, the
// definition ending in { and the declaration ending in ;:
//
//	((?:[\w*\s])+?(?:\s|[*]))([a-zA-Z_]\w*)(\s*\([^;]*?\))([^;{]*)(\{)
//	((?:[\w*\s])+?(?:\s|[*]))([a-zA-Z_]\w*)(\s*\([^;]*?\))([^;]*)(;)
//
// The first group is lazy, so each rule tries the shortest prefix first.
// Within one prefix only the first ) after the ( can succeed: a later one
// meets the same ; or { first. The definition is tried at every prefix
// before the declaration.
func (c *cLex) funcHead(s string, base, i int, stack *[]cState) (int, bool) {
	type head struct{ name, paren, close, end int }
	var decl *head
	runes := 0
	for j := i; j < len(s); {
		r, n := runeAt(s, j)
		if !bWord(r) && !isSpace(r) && r != '*' {
			break
		}
		j += n
		runes++
		if runes < 2 || !isSpace(r) && r != '*' || j >= len(s) || !isIdentStart(s[j]) {
			continue
		}
		ne := wordEnd(s, j+1, bWord)
		q := spaceEnd(s, ne)
		if q >= len(s) || s[q] != '(' {
			continue
		}
		cl := -1
		for k := q + 1; k < len(s) && s[k] != ';'; k++ {
			if s[k] == ')' {
				cl = k
				break
			}
		}
		if cl < 0 {
			continue
		}
		f := cl + 1
		for f < len(s) && s[f] != ';' && s[f] != '{' {
			f++
		}
		if f == len(s) {
			continue
		}
		if s[f] == '{' {
			c.headGroups(s, base, i, j, ne, cl, f)
			*stack = append(*stack, cFunction)
			return f + 1 - i, true
		}
		if decl == nil {
			decl = &head{j, ne, cl, f}
		}
	}
	if decl == nil {
		return 0, false
	}
	semi := decl.end
	c.headGroups(s, base, i, decl.name, decl.paren, decl.close, semi)
	return semi + 1 - i, true
}

// headGroups emits a function head's groups: the prefix, parameters and
// what follows them are lexed on their own, the name is a function and
// the closing character punctuation.
func (c *cLex) headGroups(s string, base, i, name, paren, close, end int) {
	c.run(s[i:name], base+i, name-i)
	ne := wordEnd(s, name+1, bWord)
	c.emit(chroma.NameFunction, base+name, base+ne)
	c.run(s[ne:close+1], base+ne, close+1-ne)
	c.run(s[close+1:end], base+close+1, end-close-1)
	c.emit(chroma.Punctuation, base+end, base+end+1)
}

// str is the C lexer's string state.
func (c *cLex) str(s string, base, i int, stack *[]cState) (int, bool) {
	switch s[i] {
	case '"':
		c.emit(chroma.LiteralString, base+i, base+i+1)
		*stack = (*stack)[:len(*stack)-1]
		return 1, true
	case '\n':
		return 0, false
	case '\\':
		if e := cEscape(s, i); e > 0 {
			c.emit(chroma.LiteralStringEscape, base+i, base+e)
			return e - i, true
		}
		if i+1 < len(s) && s[i+1] == '\n' {
			c.emit(chroma.LiteralString, base+i, base+i+2)
			return 2, true
		}
		c.emit(chroma.LiteralString, base+i, base+i+1)
		return 1, true
	}
	e := i
	for e < len(s) && s[e] != '\\' && s[e] != '"' && s[e] != '\n' {
		e++
	}
	c.emit(chroma.LiteralString, base+i, base+e)
	return e - i, true
}

// cEscape matches \\([\\abfnrtv"\']|x[a-fA-F0-9]{2,4}|u[a-fA-F0-9]{4}|
// U[a-fA-F0-9]{8}|[0-7]{1,3}) at i, or returns -1.
func cEscape(s string, i int) int {
	if i+1 >= len(s) {
		return -1
	}
	hexRun := func(from, max int) int {
		h := from
		for h < len(s) && h < from+max && isHexRune(rune(s[h])) {
			h++
		}
		return h - from
	}
	switch c := s[i+1]; {
	case strings.IndexByte("\\abfnrtv\"'", c) >= 0:
		return i + 2
	case c == 'x':
		if n := hexRun(i+2, 4); n >= 2 {
			return i + 2 + n
		}
	case c == 'u':
		if hexRun(i+2, 4) == 4 {
			return i + 6
		}
	case c == 'U':
		if hexRun(i+2, 8) == 8 {
			return i + 10
		}
	case isOctRune(rune(c)):
		o := i + 1
		for o < len(s) && o < i+4 && isOctRune(rune(s[o])) {
			o++
		}
		return o
	}
	return -1
}

// macro is the C lexer's macro state, the rest of a directive.
func (c *cLex) macro(s string, base, i int, stack *[]cState) (int, bool) {
	pop := func() { *stack = (*stack)[:len(*stack)-1] }
	if c.cpp && strings.HasPrefix(s[i:], "include") {
		if g2, g3 := cppIncludeTail(s, i+7); g2 >= 0 {
			c.emit(chroma.CommentPreproc, base+i, base+i+7)
			c.emit(chroma.Text, base+i+7, base+g2)
			c.emit(chroma.CommentPreprocFile, base+g2, base+g3)
			return g3 - i, true
		}
	} else if strings.HasPrefix(s[i:], "include") {
		if g2, g3 := includeTail(s, i+7); g2 >= 0 {
			c.emit(chroma.CommentPreproc, base+i, base+i+7)
			c.emit(chroma.Text, base+i+7, base+g2)
			c.emit(chroma.CommentPreprocFile, base+g2, base+g3)
			return g3 - i, true
		}
	}
	switch s[i] {
	case '/':
		if strings.HasPrefix(s[i:], "/*") {
			if k := strings.Index(s[i+2:], "*/"); k >= 0 {
				e := i + 2 + k + 2
				c.emit(chroma.CommentMultiline, base+i, base+e)
				return e - i, true
			}
		}
		if strings.HasPrefix(s[i:], "//") {
			if k := strings.IndexByte(s[i:], '\n'); k >= 0 {
				c.emit(chroma.CommentSingle, base+i, base+i+k+1)
				pop()
				return k + 1, true
			}
		}
		c.emit(chroma.CommentPreproc, base+i, base+i+1)
		return 1, true
	case '\n':
		c.emit(chroma.CommentPreproc, base+i, base+i+1)
		if i == 0 || s[i-1] != '\\' {
			pop()
		}
		return 1, true
	}
	e := i
	for e < len(s) && s[e] != '/' && s[e] != '\n' {
		e++
	}
	c.emit(chroma.CommentPreproc, base+i, base+e)
	return e - i, true
}

// includeTail matches (\s*(?:/[*].*?[*]/\s*)?)([^\n]+) at j, as the
// regex backtracks, and returns the ends of both groups, or -1.
func includeTail(s string, j int) (int, int) {
	file := func(k int) int {
		if k < len(s) && s[k] != '\n' {
			return lineEnd(s, k)
		}
		return -1
	}
	// \s* gives back one rune at a time, from the longest run.
	var starts []int
	for k := j; ; {
		starts = append(starts, k)
		if k >= len(s) {
			break
		}
		r, n := runeAt(s, k)
		if !isSpace(r) {
			break
		}
		k += n
	}
	for x := len(starts) - 1; x >= 0; x-- {
		k := starts[x]
		for _, e := range inlineComments(s, k) {
			var after []int
			for m := e; ; {
				after = append(after, m)
				if m >= len(s) {
					break
				}
				r, n := runeAt(s, m)
				if !isSpace(r) {
					break
				}
				m += n
			}
			for y := len(after) - 1; y >= 0; y-- {
				if f := file(after[y]); f >= 0 {
					return after[y], f
				}
			}
		}
		if f := file(k); f >= 0 {
			return k, f
		}
	}
	return -1, -1
}

// if0 is the C lexer's state inside #if 0, which counts nested #ifs.
func (c *cLex) if0(s string, base, i int, stack *[]cState) (int, bool) {
	nl := strings.IndexByte(s[i:], '\n')
	if atLineStart(s, i) {
		j := spaceEnd(s, i)
		directive := func(word string, plain bool) int {
			if !strings.HasPrefix(s[j:], word) {
				return -1
			}
			k := strings.IndexByte(s[j:], '\n')
			if k < 0 {
				return -1
			}
			k += j
			if !plain && s[k-1] == '\\' {
				return -1
			}
			return k + 1
		}
		if e := directive("#if", false); e >= 0 {
			c.emit(chroma.CommentPreproc, base+i, base+e)
			*stack = append(*stack, cIf0)
			return e - i, true
		}
		e := directive("#else", true)
		if e < 0 {
			e = directive("#elif", true)
		}
		if e < 0 {
			e = directive("#endif", false)
		}
		if e >= 0 {
			c.emit(chroma.CommentPreproc, base+i, base+e)
			*stack = (*stack)[:len(*stack)-1]
			return e - i, true
		}
	}
	if nl < 0 {
		return 0, false
	}
	c.emit(chroma.Comment, base+i, base+i+nl+1)
	return nl + 1, true
}
