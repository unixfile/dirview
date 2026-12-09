package dirview

import (
	"strings"

	"github.com/alecthomas/chroma/v2"
)

// rustTokens lexes Rust as chroma's Rust lexer does. Its rules live in
// chroma's lexers/embedded/rust.xml; this follows them state by state,
// quirks included: the word after a colon or an arrow is a class, mut
// among them, a number's suffix is a keyword, and 1.2.3 is the float 1.2
// and then the float 3.
func rustTokens(code string) []chroma.Token {
	src := code
	if !strings.HasSuffix(src, "\n") {
		src += "\n"
	}
	r := &rustLex{lex: newLex(src)}
	r.run(src, len(code))
	r.clip(len(code))
	return r.tokens()
}

type rustLex struct{ lex }

type rustState uint8

const (
	rsRoot rustState = iota
	rsBase
	rsModname
	rsLifetime
	rsNumberLit
	rsByteString
	rsComment
	rsDocComment
	rsFuncname
	rsFormatted
	rsString
	rsAttribute
	rsTypename
)

var (
	rsKeywords = setOf("unsafe", "static", "extern", "return", "const", "crate", "where", "while", "await", "trait",
		"super", "async", "match", "impl", "else", "move", "loop", "pub", "ref", "mut", "for", "dyn", "use", "box",
		"in", "if", "as")
	rsReserved = setOf("abstract", "override", "unsized", "virtual", "become", "typeof", "final", "macro", "yield",
		"priv", "try", "do")
	rsTypes = setOf("isize", "usize", "bool", "char", "u128", "i128", "i64", "i32", "i16", "str", "u64", "u32",
		"f32", "f64", "u16", "i8", "u8")
	rsBuiltins = setOf("DoubleEndedIterator", "ExactSizeIterator", "IntoIterator", "PartialOrd", "PartialEq",
		"ToString", "Iterator", "ToOwned", "Default", "Result", "String", "FnOnce", "Extend", "Option", "FnMut",
		"Unpin", "Sized", "AsRef", "AsMut", "Clone", "None", "From", "Into", "Sync", "drop", "Send", "Drop", "Copy",
		"Some", "Ord", "Err", "Box", "Vec", "Eq", "Ok", "Fn")
	rsFormatMacros = setOf("print!", "println!", "eprint!", "eprintln!", "format!", "format_args!", "panic!",
		"todo!", "unreachable!", "unimplemented!")
)

func (r *rustLex) run(s string, end int) {
	stack := []rustState{rsRoot}
	push := func(st rustState) { stack = append(stack, st) }
	pop := func() { stack = stack[:len(stack)-1] }
	for i := 0; i < end; {
		top := stack[len(stack)-1]
		n, ok := 0, false
		switch top {
		case rsRoot:
			if strings.HasPrefix(s[i:], "#!") && i+2 < len(s) && s[i+2] != '[' && s[i+2] != '\r' && s[i+2] != '\n' {
				e := lineEnd(s, i)
				r.emit(chroma.CommentPreproc, i, e)
				n, ok = e-i, true
			} else {
				push(rsBase)
				continue
			}
		case rsBase:
			n, ok = r.base(s, i, push)
		case rsModname, rsFuncname:
			if e := spaceEnd(s, i); e > i {
				r.emit(chroma.Text, i, e)
				n, ok = e-i, true
			} else if isIdentStart(s[i]) {
				e := wordEnd(s, i+1, bWord)
				t := chroma.NameNamespace
				if top == rsFuncname {
					t = chroma.NameFunction
				}
				r.emit(t, i, e)
				pop()
				n, ok = e-i, true
			} else {
				pop()
				continue
			}
		case rsLifetime:
			if isIdentStart(s[i]) {
				e := wordEnd(s, i+1, bWord)
				r.emit(chroma.NameAttribute, i, e)
				n, ok = e-i, true
			} else {
				pop()
				continue
			}
		case rsNumberLit:
			e := -1
			switch s[i] {
			case 'u', 'i':
				for _, w := range []string{"8", "16", "32", "64", "size"} {
					if strings.HasPrefix(s[i+1:], w) {
						e = i + 1 + len(w)
						break
					}
				}
			case 'f':
				if strings.HasPrefix(s[i+1:], "32") || strings.HasPrefix(s[i+1:], "64") {
					e = i + 3
				}
			}
			pop()
			if e < 0 {
				continue
			}
			r.emit(chroma.Keyword, i, e)
			n, ok = e-i, true
		case rsString, rsByteString:
			if top == rsByteString && strings.HasPrefix(s[i:], "\\x") && i+3 < len(s) &&
				strings.IndexByte("89abcdefABCDEF", s[i+2]) >= 0 && isHexRune(rune(s[i+3])) {
				r.emit(chroma.LiteralStringEscape, i, i+4)
				n, ok = 4, true
				break
			}
			n, ok = r.str(s, i, false, pop)
		case rsFormatted:
			n, ok = r.str(s, i, true, pop)
		case rsComment, rsDocComment:
			t := chroma.CommentMultiline
			if top == rsDocComment {
				t = chroma.LiteralStringDoc
			}
			switch {
			case strings.HasPrefix(s[i:], "/*"):
				r.emit(t, i, i+2)
				push(top)
				n = 2
			case strings.HasPrefix(s[i:], "*/"):
				r.emit(t, i, i+2)
				pop()
				n = 2
			case s[i] == '*' || s[i] == '/':
				r.emit(t, i, i+1)
				n = 1
			default:
				e := i
				for e < len(s) && s[e] != '*' && s[e] != '/' {
					e++
				}
				r.emit(t, i, e)
				n = e - i
			}
			ok = true
		case rsAttribute:
			switch s[i] {
			case '"':
				r.emit(chroma.LiteralString, i, i+1)
				push(rsString)
			case '[':
				r.emit(chroma.CommentPreproc, i, i+1)
				push(rsAttribute)
			case ']':
				r.emit(chroma.CommentPreproc, i, i+1)
				pop()
			default:
				e := i
				for e < len(s) && s[e] != '"' && s[e] != '[' && s[e] != ']' {
					e++
				}
				r.emit(chroma.CommentPreproc, i, e)
				n, ok = e-i, true
			}
			if !ok {
				n, ok = 1, true
			}
		case rsTypename:
			n, ok = r.typename(s, i, push, pop)
			if ok && n == 0 {
				continue
			}
		}
		if !ok {
			if s[i] == '\n' && top != rsRoot {
				stack = stack[:1]
				continue
			}
			_, n = runeAt(s, i)
			r.emit(chroma.Error, i, i+n)
		}
		i += n
	}
}

// str is the string state, or formatted_string where format is set.
func (r *rustLex) str(s string, i int, format bool, pop func()) (int, bool) {
	switch s[i] {
	case '"':
		r.emit(chroma.LiteralString, i, i+1)
		pop()
		return 1, true
	case '\\':
		if e := rustEscape(s, i, true); e > i {
			r.emit(chroma.LiteralStringEscape, i, e)
			return e - i, true
		}
		r.emit(chroma.LiteralString, i, i+1)
		return 1, true
	}
	if format {
		switch {
		case strings.HasPrefix(s[i:], "{{"), strings.HasPrefix(s[i:], "}}"):
			r.emit(chroma.LiteralStringEscape, i, i+2)
			return 2, true
		case s[i] == '{':
			if k := strings.IndexByte(s[i+1:], '}'); k >= 0 {
				r.emit(chroma.LiteralStringInterpol, i, i+1+k+1)
				return k + 2, true
			}
			return 0, false
		case s[i] == '}':
			return 0, false
		}
	}
	e := i
	for e < len(s) && s[e] != '\\' && s[e] != '"' && !(format && (s[e] == '{' || s[e] == '}')) {
		e++
	}
	r.emit(chroma.LiteralString, i, e)
	return e - i, true
}

// rustEscape matches the string escape rule at i, or the char rule's
// escapes where str is unset: \\['"\\nrt], \\(?=\n) in strings, \\x[0-7]
// hex, \\0 and \\u{hex}. It returns i on no match.
func rustEscape(s string, i int, str bool) int {
	if i+1 >= len(s) || s[i] != '\\' {
		return i
	}
	switch c := s[i+1]; {
	case strings.IndexByte("'\"\\nrt", c) >= 0:
		return i + 2
	case c == '\n' && str:
		return i + 1
	case c == 'x':
		if i+3 < len(s) && s[i+2] >= '0' && s[i+2] <= '7' && isHexRune(rune(s[i+3])) {
			return i + 4
		}
	case c == '0':
		return i + 2
	case c == 'u':
		if i+2 < len(s) && s[i+2] == '{' {
			h := i + 3
			for h < len(s) && h < i+9 && isHexRune(rune(s[h])) {
				h++
			}
			if h > i+3 && h < len(s) && s[h] == '}' {
				return h + 1
			}
		}
	}
	return i
}

// rustChar matches '(\\['"\\nrt]|\\x[0-7][0-9a-fA-F]|\\0|\\u\{hex\}|.)'
// at the quote q, or with byte set the byte form, whose \x takes any two
// hex digits and which has no \u. It tries each alternative in order and
// returns the end, or -1.
func rustChar(s string, q int, byte bool) int {
	closes := func(k int) int {
		if k > q+1 && k < len(s) && s[k] == '\'' {
			return k + 1
		}
		return -1
	}
	i := q + 1
	if i >= len(s) {
		return -1
	}
	if s[i] == '\\' && i+1 < len(s) {
		c := s[i+1]
		if strings.IndexByte("'\"\\nrt", c) >= 0 {
			if e := closes(i + 2); e >= 0 {
				return e
			}
		}
		if c == 'x' && i+3 < len(s) && isHexRune(rune(s[i+3])) && (byte && isHexRune(rune(s[i+2])) || !byte && s[i+2] >= '0' && s[i+2] <= '7') {
			if e := closes(i + 4); e >= 0 {
				return e
			}
		}
		if c == '0' {
			if e := closes(i + 2); e >= 0 {
				return e
			}
		}
		if c == 'u' && !byte {
			if e := rustEscape(s, i, false); e > i {
				if e := closes(e); e >= 0 {
					return e
				}
			}
		}
	}
	if s[i] == '\n' {
		return -1
	}
	_, n := runeAt(s, i)
	return closes(i + n)
}

// rustFloat matches [0-9][0-9_]*(\.[0-9_]+[eE][+\-]?[0-9_]+|\.[0-9_]*(?!\.)|
// [eE][+\-]?[0-9_]+) at i, or returns -1.
func rustFloat(s string, i int) int {
	digit := func(r rune) bool { return r >= '0' && r <= '9' || r == '_' }
	d := wordEnd(s, i+1, digit)
	exp := func(k int) int {
		if k >= len(s) || s[k] != 'e' && s[k] != 'E' {
			return -1
		}
		k++
		if k < len(s) && (s[k] == '+' || s[k] == '-') {
			k++
		}
		if e := wordEnd(s, k, digit); e > k {
			return e
		}
		return -1
	}
	if d < len(s) && s[d] == '.' {
		m := wordEnd(s, d+1, digit)
		if m > d+1 {
			if e := exp(m); e >= 0 {
				return e
			}
		}
		if m >= len(s) || s[m] != '.' {
			return m
		}
		if m > d+1 {
			// (?!\.) fails after the longest run; one digit less
			// leaves a digit next.
			return m - 1
		}
	}
	return exp(d)
}

// base is the Rust lexer's base state.
func (r *rustLex) base(s string, i int, push func(rustState)) (int, bool) {
	ch := s[i]
	if ch == '\n' {
		r.emit(chroma.TextWhitespace, i, i+1)
		return 1, true
	}
	if e := spaceEnd(s, i); e > i {
		r.emit(chroma.TextWhitespace, i, e)
		return e - i, true
	}
	if ch == '/' {
		switch {
		case strings.HasPrefix(s[i:], "//!"):
			if k := strings.IndexByte(s[i:], '\n'); k >= 0 {
				r.emit(chroma.LiteralStringDoc, i, i+k+1)
				return k + 1, true
			}
		case strings.HasPrefix(s[i:], "///") && i+3 < len(s) && s[i+3] != '/':
			if k := strings.IndexByte(s[i+3:], '\n'); k >= 0 {
				if s[i+3] == '\n' {
					k = 0
				} else if k == 0 {
					// [^/] takes the newline, so .*? runs to the next.
					k2 := strings.IndexByte(s[i+4:], '\n')
					if k2 < 0 {
						break
					}
					k = 1 + k2
				}
				r.emit(chroma.LiteralStringDoc, i, i+3+k+1)
				return 3 + k + 1, true
			}
		}
		if strings.HasPrefix(s[i:], "//") {
			if k := strings.IndexByte(s[i:], '\n'); k >= 0 {
				r.emit(chroma.CommentSingle, i, i+k+1)
				return k + 1, true
			}
		}
		if strings.HasPrefix(s[i:], "/**") && i+3 < len(s) && s[i+3] != '/' && s[i+3] != '*' {
			_, n := runeAt(s, i+3)
			r.emit(chroma.LiteralStringDoc, i, i+3+n)
			push(rsDocComment)
			return 3 + n, true
		}
		if strings.HasPrefix(s[i:], "/*!") {
			r.emit(chroma.LiteralStringDoc, i, i+3)
			push(rsDocComment)
			return 3, true
		}
		if strings.HasPrefix(s[i:], "/*") {
			r.emit(chroma.CommentMultiline, i, i+2)
			push(rsComment)
			return 2, true
		}
	}
	switch ch {
	case '"':
		r.emit(chroma.LiteralString, i, i+1)
		push(rsString)
		return 1, true
	case '$':
		e := i + 1
		switch {
		case e < len(s) && isIdentStart(s[e]):
			e = wordEnd(s, e+1, bWord)
		case e < len(s) && (s[e] == '(' || s[e] == ')'):
			e++
			if e < len(s) && s[e] == ',' {
				e++
			}
		case e < len(s) && s[e] == ',':
			e++
		}
		r.emit(chroma.CommentPreproc, i, e)
		return e - i, true
	}
	var w string
	we := i
	if isIdentStart(ch) {
		we = wordEnd(s, i+1, bWord)
		w = s[i:we]
	}
	word := func(t chroma.TokenType) (int, bool) {
		r.emit(t, i, we)
		return we - i, true
	}
	switch {
	case w == "":
	case rsKeywords[w]:
		return word(chroma.Keyword)
	case rsReserved[w]:
		return word(chroma.KeywordReserved)
	case w == "true" || w == "false":
		return word(chroma.KeywordConstant)
	case w == "self":
		return word(chroma.NameBuiltinPseudo)
	case w == "mod":
		push(rsModname)
		return word(chroma.Keyword)
	case w == "let":
		return word(chroma.KeywordDeclaration)
	case w == "fn":
		push(rsFuncname)
		return word(chroma.Keyword)
	case w == "struct" || w == "enum" || w == "type" || w == "union":
		push(rsTypename)
		return word(chroma.Keyword)
	}
	if strings.HasPrefix(s[i:], "default") {
		if k := spaceEnd(s, i+7); k > i+7 {
			for _, kw := range []string{"type", "fn"} {
				if strings.HasPrefix(s[k:], kw) && !wordAt(s, k+len(kw)) {
					r.emit(chroma.Keyword, i, i+7)
					r.emit(chroma.Text, i+7, k)
					r.emit(chroma.Keyword, k, k+len(kw))
					return k + len(kw) - i, true
				}
			}
		}
	}
	switch {
	case w == "":
	case rsTypes[w]:
		return word(chroma.KeywordType)
	case w == "Self":
		return word(chroma.NameBuiltinPseudo)
	case rsBuiltins[w]:
		return word(chroma.NameBuiltin)
	}
	if ch == ':' && strings.HasPrefix(s[i:], "::") && wordAt(s, i+2) {
		r.emit(chroma.Text, i, i+2)
		return 2, true
	}
	if ch == ':' || strings.HasPrefix(s[i:], "->") {
		n := 1
		if ch == '-' {
			n = 2
		}
		r.emit(chroma.Text, i, i+n)
		push(rsTypename)
		return n, true
	}
	if w == "break" || w == "continue" {
		k := spaceEnd(s, we)
		e := k
		if k+1 < len(s) && s[k] == '\'' && isIdentStart(s[k+1]) {
			e = wordEnd(s, k+2, bWord)
		}
		r.emit(chroma.Keyword, i, we)
		r.emit(chroma.TextWhitespace, we, k)
		r.emit(chroma.NameLabel, k, e)
		return e - i, true
	}
	if ch == '\'' {
		if e := rustChar(s, i, false); e >= 0 {
			r.emit(chroma.LiteralStringChar, i, e)
			return e - i, true
		}
	}
	if ch == 'b' && i+1 < len(s) && s[i+1] == '\'' {
		if e := rustChar(s, i+1, true); e >= 0 {
			r.emit(chroma.LiteralStringAffix, i, i+1)
			r.emit(chroma.LiteralStringChar, i+1, e)
			return e - i, true
		}
	}
	if isDigit(ch) {
		if t, e := rustRadix(s, i); e >= 0 {
			r.emit(t, i, e)
			push(rsNumberLit)
			return e - i, true
		}
		if e := rustFloat(s, i); e >= 0 {
			r.emit(chroma.LiteralNumberFloat, i, e)
			push(rsNumberLit)
			return e - i, true
		}
		e := wordEnd(s, i+1, func(r rune) bool { return r >= '0' && r <= '9' || r == '_' })
		r.emit(chroma.LiteralNumberInteger, i, e)
		push(rsNumberLit)
		return e - i, true
	}
	if ch == 'b' && i+1 < len(s) && s[i+1] == '"' {
		r.emit(chroma.LiteralStringAffix, i, i+1)
		r.emit(chroma.LiteralString, i+1, i+2)
		push(rsByteString)
		return 2, true
	}
	if ch == 'r' || ch == 'b' && strings.HasPrefix(s[i+1:], "r") {
		if n, ok := r.rawString(s, i); ok {
			return n, true
		}
	}
	if ch == '\'' {
		if e := wordEnd(s, i+1, func(r rune) bool { return r == '_' }); strings.HasPrefix(s[i+1:], "static") {
			r.emit(chroma.NameBuiltin, i, i+7)
			return 7, true
		} else if e > i+1 {
			r.emit(chroma.NameBuiltin, i, i+2)
			return 2, true
		}
		r.emit(chroma.NameAttribute, i, i+1)
		push(rsLifetime)
		return 1, true
	}
	if strings.HasPrefix(s[i:], "..") {
		e := i + 2
		if e < len(s) && s[e] == '=' {
			e++
		}
		r.emit(chroma.Operator, i, e)
		return e - i, true
	}
	if strings.IndexByte("{}()[],.;", ch) >= 0 {
		r.emit(chroma.Punctuation, i, i+1)
		return 1, true
	}
	if strings.IndexByte("+-*/%&|<>^!~@=:?", ch) >= 0 {
		r.emit(chroma.Operator, i, i+1)
		return 1, true
	}
	if e := rustConstant(s, i); e >= 0 {
		r.emit(chroma.NameConstant, i, e)
		return e - i, true
	}
	if isIdentStart(ch) && we < len(s) && s[we] == '!' {
		k := spaceEnd(s, we+1)
		if rsFormatMacros[s[i:we+1]] && k < len(s) && s[k] == '(' {
			if m := spaceEnd(s, k+1); m < len(s) && s[m] == '"' {
				r.emit(chroma.NameFunctionMagic, i, we+1)
				r.emit(chroma.TextWhitespace, we+1, k)
				r.emit(chroma.Punctuation, k, k+1)
				r.emit(chroma.TextWhitespace, k+1, m)
				r.emit(chroma.LiteralString, m, m+1)
				push(rsFormatted)
				return m + 1 - i, true
			}
		}
		if k < len(s) && (s[k] == '(' || s[k] == '[' || s[k] == '{') {
			r.emit(chroma.NameFunctionMagic, i, we+1)
			r.emit(chroma.TextWhitespace, we+1, k)
			r.emit(chroma.Punctuation, k, k+1)
			return k + 1 - i, true
		}
	}
	if strings.HasPrefix(s[i:], "r#") && i+2 < len(s) && isIdentStart(s[i+2]) {
		e := wordEnd(s, i+3, bWord)
		r.emit(chroma.Name, i, e)
		return e - i, true
	}
	if isIdentStart(ch) {
		return word(chroma.Name)
	}
	if ch == '#' {
		if strings.HasPrefix(s[i:], "#[") || strings.HasPrefix(s[i:], "#![") {
			e := strings.IndexByte(s[i:], '[') + i + 1
			r.emit(chroma.CommentPreproc, i, e)
			push(rsAttribute)
			return e - i, true
		}
		r.emit(chroma.Text, i, i+1)
		return 1, true
	}
	return 0, false
}

// rustRadix matches the binary, octal and hex rules at i, or returns -1.
func rustRadix(s string, i int) (chroma.TokenType, int) {
	if s[i] != '0' || i+2 >= len(s) {
		return chroma.None, -1
	}
	var t chroma.TokenType
	var ok func(rune) bool
	switch s[i+1] {
	case 'b':
		t, ok = chroma.LiteralNumberBin, func(r rune) bool { return r == '0' || r == '1' || r == '_' }
	case 'o':
		t, ok = chroma.LiteralNumberOct, func(r rune) bool { return r >= '0' && r <= '7' || r == '_' }
	case 'x', 'X':
		t, ok = chroma.LiteralNumberHex, func(r rune) bool { return isHexRune(r) || r == '_' }
	default:
		return chroma.None, -1
	}
	if e := wordEnd(s, i+2, ok); e > i+2 {
		return t, e
	}
	return chroma.None, -1
}

// rawString matches (?s)(b?r)(#*)(".*?"\2) at i.
func (r *rustLex) rawString(s string, i int) (int, bool) {
	j := i + 1
	if s[i] == 'b' {
		j++
	}
	h := j
	for h < len(s) && s[h] == '#' {
		h++
	}
	if h >= len(s) || s[h] != '"' {
		return 0, false
	}
	hashes := s[j:h]
	k := strings.Index(s[h+1:], "\""+hashes)
	if k < 0 {
		return 0, false
	}
	e := h + 1 + k + 1 + len(hashes)
	r.emit(chroma.LiteralStringAffix, i, j)
	r.emit(chroma.LiteralString, j, e)
	return e - i, true
}

// rustConstant matches \b(r#)?_?([A-Z][A-Z0-9_]*){2,}\b at i: a run of
// capitals, digits and underscores with two capitals at least, that a
// non-word character ends. It returns -1 without one.
func rustConstant(s string, i int) int {
	if wordBefore(s, i) {
		return -1
	}
	j := i
	if strings.HasPrefix(s[j:], "r#") {
		j += 2
	}
	if j < len(s) && s[j] == '_' {
		j++
	}
	if j >= len(s) || s[j] < 'A' || s[j] > 'Z' {
		return -1
	}
	caps := 0
	e := j
	for e < len(s) && (s[e] >= 'A' && s[e] <= 'Z' || isDigit(s[e]) || s[e] == '_') {
		if s[e] >= 'A' && s[e] <= 'Z' {
			caps++
		}
		e++
	}
	if caps < 2 || wordAt(s, e) {
		return -1
	}
	return e
}

// typename is the state after a colon, an arrow or a type keyword.
func (r *rustLex) typename(s string, i int, push func(rustState), pop func()) (int, bool) {
	if e := spaceEnd(s, i); e > i {
		r.emit(chroma.Text, i, e)
		return e - i, true
	}
	switch s[i] {
	case '&':
		r.emit(chroma.KeywordPseudo, i, i+1)
		return 1, true
	case '\'':
		if strings.HasPrefix(s[i+1:], "static") {
			r.emit(chroma.NameBuiltin, i, i+7)
			return 7, true
		}
		if strings.HasPrefix(s[i+1:], "_") {
			r.emit(chroma.NameBuiltin, i, i+2)
			return 2, true
		}
		r.emit(chroma.NameAttribute, i, i+1)
		push(rsLifetime)
		return 1, true
	}
	if isIdentStart(s[i]) {
		e := wordEnd(s, i+1, bWord)
		w := s[i:e]
		switch {
		case rsBuiltins[w]:
			r.emit(chroma.NameBuiltin, i, e)
		case rsTypes[w]:
			r.emit(chroma.KeywordType, i, e)
		default:
			r.emit(chroma.NameClass, i, e)
			pop()
		}
		return e - i, true
	}
	pop()
	return 0, true
}
