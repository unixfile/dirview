package dirview

import (
	"strings"

	"github.com/alecthomas/chroma/v2"
)

// tsTokens lexes TypeScript as chroma's TypeScript lexer does. Its rules
// live in chroma's lexers/embedded/typescript.xml; this follows them
// state by state, quirks included: a < before a word opens a JSX tag, so
// a generic such as Array<string> is a tag, the middle of a ternary
// x ? a : b types b, and an escape in a template string other than \\
// and \` is an error.
func tsTokens(code string) []chroma.Token {
	src := code
	if !strings.HasSuffix(src, "\n") {
		src += "\n"
	}
	t := &tsLex{lex: newLex(src)}
	t.run(src, len(code))
	t.clip(len(code))
	return t.tokens()
}

type tsLex struct{ lex }

type tsState uint8

const (
	tsRoot tsState = iota
	tsExpression
	tsTag
	tsComment
	tsBadRegex
	tsInterp
	tsAttr
	tsInterpInside
	tsSlashRegex
)

var (
	tsKeywords = setOf("for", "in", "of", "while", "do", "break", "return", "yield", "continue", "switch", "case",
		"default", "if", "else", "throw", "try", "catch", "finally", "new", "delete", "typeof", "instanceof", "keyof",
		"asserts", "is", "infer", "await", "void", "this")
	tsDeclarations = setOf("var", "let", "with", "function")
	tsReserved     = setOf("abstract", "async", "boolean", "class", "const", "debugger", "enum", "export", "extends",
		"from", "get", "global", "goto", "implements", "import", "interface", "namespace", "package", "private",
		"protected", "public", "readonly", "require", "set", "static", "super", "type", "using")
	tsConstants = setOf("true", "false", "null", "NaN", "Infinity", "undefined")
	tsBuiltins  = setOf("Array", "Boolean", "Date", "Error", "Function", "Math", "Number", "Object", "Packages",
		"RegExp", "String", "decodeURI", "decodeURIComponent", "encodeURI", "encodeURIComponent", "eval", "isFinite",
		"isNaN", "parseFloat", "parseInt", "document", "this", "window")
	tsTypes     = setOf("string", "bool", "number", "any", "never", "object", "symbol", "unique", "unknown", "bigint")
	tsReserved2 = setOf("constructor", "declare", "interface", "as")
)

// run lexes s from the root state; tokens start only before end.
func (t *tsLex) run(s string, end int) {
	stack := []tsState{tsRoot}
	for i := 0; i < end; {
		top := stack[len(stack)-1]
		n, ok := 0, false
		switch top {
		case tsRoot:
			n, ok = t.root(s, i, &stack)
		case tsExpression:
			switch s[i] {
			case '{':
				t.emit(chroma.Punctuation, i, i+1)
				stack = append(stack, tsExpression)
				n, ok = 1, true
			case '}':
				t.emit(chroma.Punctuation, i, i+1)
				stack = stack[:len(stack)-1]
				n, ok = 1, true
			default:
				n, ok = t.root(s, i, &stack)
			}
		case tsInterpInside:
			if s[i] == '}' {
				t.emit(chroma.LiteralStringInterpol, i, i+1)
				stack = stack[:len(stack)-1]
				n, ok = 1, true
			} else {
				n, ok = t.root(s, i, &stack)
			}
		case tsTag:
			n, ok = t.tag(s, i, &stack)
		case tsComment:
			n, ok = t.comment(s, i, &stack)
		case tsBadRegex:
			if s[i] == '\n' {
				t.emit(chroma.Text, i, i+1)
				stack = stack[:len(stack)-1]
				n, ok = 1, true
			}
		case tsInterp:
			n, ok = t.interp(s, i, &stack)
		case tsAttr:
			n, ok = t.attr(s, i, &stack)
		case tsSlashRegex:
			n, ok = t.slashRegex(s, i, &stack)
		}
		if !ok {
			if s[i] == '\n' && top != tsRoot {
				stack = stack[:1]
				continue
			}
			_, n = runeAt(s, i)
			t.emit(chroma.Error, i, i+n)
		}
		i += n
	}
}

func isTagRune(r rune) bool      { return bWord(r) || r == '.' }
func isTSNameRune(r rune) bool   { return bWord(r) || r == '?' || r == '.' || r == '$' }
func isAttrNameRune(r rune) bool { return bWord(r) || r == '-' }
func isModuleRune(r rune) bool   { return bWord(r) || r == '.' || r == '/' || r == '@' }

// jsx is the state that root and tag include: an opening tag, a closing
// tag and a fragment.
func (t *tsLex) jsx(s string, i int, stack *[]tsState) (int, bool) {
	if s[i] != '<' {
		return 0, false
	}
	if strings.HasPrefix(s[i+1:], ">") {
		t.emit(chroma.Punctuation, i, i+2)
		return 2, true
	}
	if strings.HasPrefix(s[i+1:], "/>") {
		t.emit(chroma.Punctuation, i, i+3)
		return 3, true
	}
	if e := wordEnd(s, i+1, isTagRune); e > i+1 {
		t.emit(chroma.Punctuation, i, i+1)
		t.emit(chroma.NameTag, i+1, e)
		*stack = append(*stack, tsTag)
		return e - i, true
	}
	if i+1 < len(s) && s[i+1] == '/' {
		if e := wordEnd(s, i+2, isTagRune); e < len(s) && s[e] == '>' {
			t.emit(chroma.Punctuation, i, i+2)
			t.emit(chroma.NameTag, i+2, e)
			t.emit(chroma.Punctuation, e, e+1)
			return e + 1 - i, true
		}
	}
	return 0, false
}

// commentsAndSpace is the commentsandwhitespace state.
func (t *tsLex) commentsAndSpace(s string, i int, stack *[]tsState) (int, bool) {
	if e := spaceEnd(s, i); e > i {
		t.emit(chroma.Text, i, e)
		return e - i, true
	}
	if strings.HasPrefix(s[i:], "<!--") {
		t.emit(chroma.Comment, i, i+4)
		*stack = append(*stack, tsComment)
		return 4, true
	}
	if strings.HasPrefix(s[i:], "//") {
		if k := strings.IndexByte(s[i+2:], '\n'); k >= 0 {
			e := i + 2 + k + 1
			t.emit(chroma.CommentSingle, i, e)
			return e - i, true
		}
	}
	if strings.HasPrefix(s[i:], "/*") {
		if k := strings.Index(s[i+2:], "*/"); k >= 0 {
			e := i + 2 + k + 2
			t.emit(chroma.CommentMultiline, i, e)
			return e - i, true
		}
	}
	return 0, false
}

// tsString matches "(\\\\|\\"|[^"])*" or its single-quoted twin at i. The
// loop stops at the first quote no backslash escapes; without one, the
// regex backtracks to the last quote in the text, which an escape had
// swallowed.
func tsString(s string, i int) int {
	q := s[i]
	for k := i + 1; k < len(s); k++ {
		switch s[k] {
		case '\\':
			if k+1 < len(s) && (s[k+1] == '\\' || s[k+1] == q) {
				k++
			}
		case q:
			return k + 1
		}
	}
	if k := strings.LastIndexByte(s[i+1:], q); k >= 0 {
		return i + 1 + k + 1
	}
	return -1
}

// operator matches the root's operator rule at i, or returns -1.
func tsOperator(s string, i int) int {
	at := func(k int) byte {
		if k < len(s) {
			return s[k]
		}
		return 0
	}
	c, d := s[i], at(i+1)
	switch {
	case c == '+' && d == '+', c == '-' && d == '-', c == '&' && d == '&', c == '|' && d == '|':
		return i + 2
	case c == '~', c == '?', c == ':':
		return i + 1
	case c == '\\':
		if d == '\n' {
			return i + 1
		}
		return -1
	}
	e := -1
	switch {
	case c == '<' && d == '<':
		e = i + 2
	case c == '>' && d == '>':
		e = i + 2
		if at(e) == '>' {
			e++
		}
	case c == '=' || c == '!':
		e = i + 1
		if d == '=' {
			e++
		}
	case strings.IndexByte("-<>+*%&|^/", c) >= 0:
		e = i + 1
	default:
		return -1
	}
	if at(e) == '=' {
		e++
	}
	return e
}

// root is the root state, which expression and interp-inside include.
func (t *tsLex) root(s string, i int, stack *[]tsState) (int, bool) {
	ch := s[i]
	if n, ok := t.jsx(s, i, stack); ok {
		return n, ok
	}
	if atLineStart(s, i) {
		if r, _ := runeAt(s, i); isSpace(r) || ch == '/' || strings.HasPrefix(s[i:], "<!--") {
			*stack = append(*stack, tsSlashRegex)
			return 0, true
		}
	}
	if n, ok := t.commentsAndSpace(s, i, stack); ok {
		return n, ok
	}
	if e := tsOperator(s, i); e >= 0 {
		t.emit(chroma.Operator, i, e)
		*stack = append(*stack, tsSlashRegex)
		return e - i, true
	}
	switch ch {
	case '{', '(', '[', ';', ',':
		t.emit(chroma.Punctuation, i, i+1)
		*stack = append(*stack, tsSlashRegex)
		return 1, true
	case '}', ')', ']', '.':
		t.emit(chroma.Punctuation, i, i+1)
		return 1, true
	}
	if isIdentStart(ch) {
		e := bWordEnd(s, i+1)
		w := s[i:e]
		var typ chroma.TokenType
		push := false
		switch {
		case tsKeywords.has(w):
			typ, push = chroma.Keyword, true
		case tsDeclarations.has(w):
			typ, push = chroma.KeywordDeclaration, true
		case tsReserved.has(w):
			typ = chroma.KeywordReserved
		case tsConstants.has(w):
			typ = chroma.KeywordConstant
		case tsBuiltins.has(w):
			typ = chroma.NameBuiltin
		}
		if typ != 0 {
			t.emit(typ, i, e)
			if push {
				*stack = append(*stack, tsSlashRegex)
			}
			return e - i, true
		}
		if !wordBefore(s, i) {
			if n, ok := t.module(s, i, stack); ok {
				return n, ok
			}
			if tsTypes.has(w) {
				t.emit(chroma.KeywordType, i, e)
				return e - i, true
			}
			if tsReserved2.has(w) {
				t.emit(chroma.KeywordReserved, i, e)
				return e - i, true
			}
		}
	}
	if isIdentStart(ch) || ch == '$' {
		if e := wordEnd(s, i+1, isTSNameRune); strings.HasPrefix(s[e:], "() {") {
			t.emit(chroma.NameOther, i, e+4)
			*stack = append(*stack, tsSlashRegex)
			return e + 4 - i, true
		}
	}
	if r, _ := runeAt(s, i); isTSNameRune(r) {
		g1 := wordEnd(s, i, isTSNameRune)
		if k := spaceEnd(s, g1); k < len(s) && s[k] == ':' {
			m := spaceEnd(s, k+1)
			if g3 := wordEnd(s, m, isTSNameRune); g3 > m {
				t.emit(chroma.NameOther, i, g1)
				t.emit(chroma.Text, g1, m)
				t.emit(chroma.KeywordType, m, g3)
				return g3 - i, true
			}
		}
	}
	if isIdentStart(ch) || ch == '$' {
		e := bWordEnd(s, i+1)
		t.emit(chroma.NameOther, i, e)
		return e - i, true
	}
	if isDigit(ch) {
		d := wordEnd(s, i, isASCIIDigit)
		if d < len(s) && s[d] == '.' {
			if f := wordEnd(s, d+1, isASCIIDigit); f > d+1 {
				if f+1 < len(s) && (s[f] == 'e' || s[f] == 'E') && isDigit(s[f+1]) {
					f = wordEnd(s, f+1, isASCIIDigit)
				}
				if f < len(s) && (s[f] == 'f' || s[f] == 'd') {
					f++
				}
				t.emit(chroma.LiteralNumberFloat, i, f)
				return f - i, true
			}
		}
		if ch == '0' && d == i+1 && i+2 < len(s) && s[i+1] == 'x' {
			if h := wordEnd(s, i+2, isHexRune); h > i+2 {
				t.emit(chroma.LiteralNumberHex, i, h)
				return h - i, true
			}
		}
		t.emit(chroma.LiteralNumberInteger, i, d)
		return d - i, true
	}
	switch ch {
	case '"', '\'':
		if e := tsString(s, i); e >= 0 {
			typ := chroma.LiteralStringDouble
			if ch == '\'' {
				typ = chroma.LiteralStringSingle
			}
			t.emit(typ, i, e)
			return e - i, true
		}
	case '`':
		t.emit(chroma.LiteralStringBacktick, i, i+1)
		*stack = append(*stack, tsInterp)
		return 1, true
	case '@':
		if e := bWordEnd(s, i+1); e > i+1 {
			t.emit(chroma.KeywordDeclaration, i, e)
			return e - i, true
		}
	}
	return 0, false
}

// module is \b(module)(\s+)("[\w\./@]+")(\s+); the caller checked \b.
func (t *tsLex) module(s string, i int, stack *[]tsState) (int, bool) {
	if !strings.HasPrefix(s[i:], "module") {
		return 0, false
	}
	k := spaceEnd(s, i+6)
	if k == i+6 || k >= len(s) || s[k] != '"' {
		return 0, false
	}
	m := wordEnd(s, k+1, isModuleRune)
	if m == k+1 || m >= len(s) || s[m] != '"' {
		return 0, false
	}
	p := spaceEnd(s, m+1)
	if p == m+1 {
		return 0, false
	}
	t.emit(chroma.KeywordReserved, i, i+6)
	t.emit(chroma.Text, i+6, k)
	t.emit(chroma.NameOther, k, m+1)
	t.emit(chroma.Text, m+1, p)
	*stack = append(*stack, tsSlashRegex)
	return p - i, true
}

// tag is the state inside a JSX tag, after its name.
func (t *tsLex) tag(s string, i int, stack *[]tsState) (int, bool) {
	if n, ok := t.jsx(s, i, stack); ok {
		return n, ok
	}
	switch ch := s[i]; ch {
	case ',':
		t.emit(chroma.Punctuation, i, i+1)
		return 1, true
	case '"', '\'':
		if e := tsString(s, i); e >= 0 {
			typ := chroma.LiteralStringDouble
			if ch == '\'' {
				typ = chroma.LiteralStringSingle
			}
			t.emit(typ, i, e)
			return e - i, true
		}
	case '`':
		t.emit(chroma.LiteralStringBacktick, i, i+1)
		*stack = append(*stack, tsInterp)
		return 1, true
	}
	if n, ok := t.commentsAndSpace(s, i, stack); ok {
		return n, ok
	}
	if r, _ := runeAt(s, i); isAttrNameRune(r) {
		e := wordEnd(s, i, isAttrNameRune)
		if k := spaceEnd(s, e); k < len(s) && s[k] == '=' {
			m := spaceEnd(s, k+1)
			t.emit(chroma.NameAttribute, i, k)
			t.emit(chroma.Operator, k, k+1)
			t.emit(chroma.Text, k+1, m)
			*stack = append(*stack, tsAttr)
			return m - i, true
		}
	}
	if s[i] == '{' || s[i] == '}' {
		e := i
		for e < len(s) && (s[e] == '{' || s[e] == '}') {
			e++
		}
		t.emit(chroma.Punctuation, i, e)
		return e - i, true
	}
	if e := wordEnd(s, i, isTagRune); e > i {
		t.emit(chroma.NameAttribute, i, e)
		return e - i, true
	}
	k := i
	if s[k] == '/' {
		k++
	}
	if m := spaceEnd(s, k); m < len(s) && s[m] == '>' {
		t.emit(chroma.Punctuation, i, k)
		t.emit(chroma.Text, k, m)
		t.emit(chroma.Punctuation, m, m+1)
		*stack = (*stack)[:len(*stack)-1]
		return m + 1 - i, true
	}
	return 0, false
}

// comment is the state inside <!-- -->.
func (t *tsLex) comment(s string, i int, stack *[]tsState) (int, bool) {
	if s[i] != '-' {
		e := i
		for e < len(s) && s[e] != '-' {
			e++
		}
		t.emit(chroma.Comment, i, e)
		return e - i, true
	}
	if strings.HasPrefix(s[i:], "-->") {
		t.emit(chroma.Comment, i, i+3)
		*stack = (*stack)[:len(*stack)-1]
		return 3, true
	}
	t.emit(chroma.Comment, i, i+1)
	return 1, true
}

// interp is the state inside a template string.
func (t *tsLex) interp(s string, i int, stack *[]tsState) (int, bool) {
	switch s[i] {
	case '`':
		t.emit(chroma.LiteralStringBacktick, i, i+1)
		*stack = (*stack)[:len(*stack)-1]
		return 1, true
	case '\\':
		if i+1 < len(s) && (s[i+1] == '\\' || s[i+1] == '`') {
			t.emit(chroma.LiteralStringBacktick, i, i+2)
			return 2, true
		}
		return 0, false
	case '$':
		if strings.HasPrefix(s[i:], "${") {
			t.emit(chroma.LiteralStringInterpol, i, i+2)
			*stack = append(*stack, tsInterpInside)
			return 2, true
		}
		t.emit(chroma.LiteralStringBacktick, i, i+1)
		return 1, true
	}
	e := i
	for e < len(s) && s[e] != '`' && s[e] != '\\' && s[e] != '$' {
		e++
	}
	t.emit(chroma.LiteralStringBacktick, i, e)
	return e - i, true
}

// attr is the state after a JSX attribute's =.
func (t *tsLex) attr(s string, i int, stack *[]tsState) (int, bool) {
	pop := func() { *stack = (*stack)[:len(*stack)-1] }
	switch s[i] {
	case '{':
		t.emit(chroma.Punctuation, i, i+1)
		*stack = append(*stack, tsExpression)
		return 1, true
	case '"', '\'':
		if k := strings.IndexByte(s[i+1:], s[i]); k >= 0 {
			e := i + 1 + k + 1
			t.emit(chroma.LiteralString, i, e)
			pop()
			return e - i, true
		}
	}
	pop()
	return 0, true
}

// slashRegex is the slashstartsregex state, where a / opens a regex.
func (t *tsLex) slashRegex(s string, i int, stack *[]tsState) (int, bool) {
	if n, ok := t.commentsAndSpace(s, i, stack); ok {
		return n, ok
	}
	if s[i] == '/' {
		if e := tsRegex(s, i); e >= 0 {
			t.emit(chroma.LiteralStringRegex, i, e)
			*stack = (*stack)[:len(*stack)-1]
			return e - i, true
		}
		*stack = append(*stack, tsBadRegex)
		return 0, true
	}
	*stack = (*stack)[:len(*stack)-1]
	return 0, true
}

// tsRegex matches /(\\.|[^[/\\\n]|\[(\\.|[^\]\\\n])*])+/([gim]+\b|\B) at
// i, where . takes a newline too, or returns -1.
func tsRegex(s string, i int) int {
	k := i + 1
	body := k
	for k < len(s) {
		c := s[k]
		if c == '\\' {
			if k+1 >= len(s) {
				return -1
			}
			_, n := runeAt(s, k+1)
			k += 1 + n
			continue
		}
		if c == '[' {
			m := k + 1
			for m < len(s) && s[m] != ']' && s[m] != '\n' {
				if s[m] == '\\' {
					if m+1 >= len(s) {
						return -1
					}
					_, n := runeAt(s, m+1)
					m += 1 + n
					continue
				}
				m++
			}
			if m >= len(s) || s[m] != ']' {
				break
			}
			k = m + 1
			continue
		}
		if c == '/' || c == '\n' {
			break
		}
		k++
	}
	if k == body || k >= len(s) || s[k] != '/' {
		return -1
	}
	k++
	f := k
	for f < len(s) && (s[f] == 'g' || s[f] == 'i' || s[f] == 'm') {
		f++
	}
	if f > k && !wordAt(s, f) {
		return f
	}
	if !wordAt(s, k) {
		return k
	}
	return -1
}
