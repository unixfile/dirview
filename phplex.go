package dirview

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v2"
)

// phpTokens lexes PHP as chroma's PHP lexer does. Its rules live in
// chroma's lexers/embedded/php.xml, case-insensitive, with dot_all and
// ensure_nl; this follows them state by state, quirks included: the
// lexer starts in PHP, so <?php is an operator and a name, ?> pops the
// root state and makes the rest of the text an error, and true, false
// and null are keywords.
func phpTokens(code string) []chroma.Token {
	p := &phpLex{lex: newLex(code)}
	p.run(code+"\n", 0, len(code))
	p.clip(len(code))
	return p.tokens()
}

type phpLex struct{ lex }

type phpState uint8

const (
	phpRoot phpState = iota
	phpClassname
	phpFunctionname
	phpString
	phpVarVar
	phpAttribute
	phpAttributeParams
)

var (
	phpKeywords = setOf("and", "e_parse", "old_function", "e_error", "or", "as", "e_warning", "parent", "eval",
		"php_os", "break", "exit", "case", "extends", "php_version", "cfunction", "false", "print", "for",
		"require", "continue", "foreach", "require_once", "declare", "return", "default", "static", "do",
		"switch", "die", "stdclass", "echo", "else", "true", "elseif", "var", "empty", "if", "xor", "enddeclare",
		"include", "virtual", "endfor", "include_once", "while", "endforeach", "global", "endif", "list",
		"endswitch", "new", "endwhile", "not", "array", "e_all", "null", "final", "php_user_filter",
		"interface", "implements", "public", "private", "protected", "abstract", "clone", "try", "catch",
		"throw", "this", "use", "namespace", "trait", "yield", "finally", "match")
	phpMagicConstants = setOf("__namespace__", "__function__", "__method__", "__class__", "__trait__",
		"__line__", "__file__", "__dir__")
	phpMagicFuncs = setOf("__callstatic", "__set_state", "__construct", "__debuginfo", "__tostring",
		"__destruct", "__invoke", "__wakeup", "__clone", "__sleep", "__isset", "__unset", "__call", "__get",
		"__set")
)

// phpIdent returns the end of (?:[_a-z]|[^\x00-\x7f])(?:\w|[^\x00-\x7f])*
// at i, or i. With ns, a backslash may start and continue it too.
func phpIdent(s string, i int, ns bool) int {
	if i >= len(s) {
		return i
	}
	c := s[i]
	if c < utf8.RuneSelf && !isIdentStart(c) && !(ns && c == '\\') {
		return i
	}
	_, n := runeAt(s, i)
	return wordEnd(s, i+n, func(r rune) bool { return r >= utf8.RuneSelf || bWord(r) || ns && r == '\\' })
}

// foldRune is r as a case-insensitive pattern letter sees it: ASCII
// letters in lower case, and the two runes the regex engine folds onto
// one, the Kelvin sign onto k and the long s onto s. Other runes stay.
func foldRune(r rune) rune {
	switch {
	case r >= 'A' && r <= 'Z':
		return r + 'a' - 'A'
	case r == 0x212A:
		return 'k'
	case r == 0x17F:
		return 's'
	}
	return r
}

// foldWord returns w with foldRune applied to each rune.
func foldWord(w string) string {
	return strings.Map(foldRune, w)
}

// foldEnd returns the end of the lower-case word w at i, ignoring case
// as the regex engine does, or -1.
func foldEnd(s string, i int, w string) int {
	k := i
	for j := 0; j < len(w); j++ {
		r, n := runeAt(s, k)
		if n == 0 || foldRune(r) != rune(w[j]) {
			return -1
		}
		k += n
	}
	return k
}

// run lexes s, which sits at base in the source, from the root state,
// starting no token at or after end. When the root state pops, the rest
// of s is one error.
func (p *phpLex) run(s string, base, end int) {
	stack := []phpState{phpRoot}
	emit := func(t chroma.TokenType, from, to int) { p.emit(t, base+from, base+to) }
	for i := 0; i < end; {
		if len(stack) == 0 {
			emit(chroma.Error, i, len(s))
			return
		}
		top := stack[len(stack)-1]
		n, ok := 0, false
		switch top {
		case phpRoot:
			n, ok = p.root(s, base, i, &stack)
		case phpClassname:
			if e := phpIdent(s, i, true); e > i {
				emit(chroma.NameClass, i, e)
				stack = stack[:len(stack)-1]
				n, ok = e-i, true
			}
		case phpFunctionname:
			w := s[i:wordEnd(s, i, bWord)]
			if w != "" && phpMagicFuncs[foldWord(w)] {
				emit(chroma.NameFunctionMagic, i, i+len(w))
				n, ok = len(w), true
			} else if e := phpIdent(s, i, true); e > i {
				emit(chroma.NameFunction, i, e)
				stack = stack[:len(stack)-1]
				n, ok = e-i, true
			} else {
				stack = stack[:len(stack)-1]
				continue
			}
		case phpString:
			n, ok = p.str(s, base, i, &stack)
		case phpVarVar:
			if s[i] == '}' {
				emit(chroma.NameVariable, i, i+1)
				stack = stack[:len(stack)-1]
				n, ok = 1, true
			} else {
				n, ok = p.root(s, base, i, &stack)
			}
		case phpAttribute:
			switch s[i] {
			case ']':
				emit(chroma.Punctuation, i, i+1)
				stack = stack[:len(stack)-1]
				n, ok = 1, true
			case '(':
				emit(chroma.Punctuation, i, i+1)
				stack = append(stack, phpAttributeParams)
				n, ok = 1, true
			default:
				if e := phpIdent(s, i, true); e > i {
					emit(chroma.NameDecorator, i, e)
					n, ok = e-i, true
				} else {
					n, ok = p.root(s, base, i, &stack)
				}
			}
		case phpAttributeParams:
			if s[i] == ')' {
				emit(chroma.Punctuation, i, i+1)
				stack = stack[:len(stack)-1]
				n, ok = 1, true
			} else {
				n, ok = p.root(s, base, i, &stack)
			}
		}
		if !ok {
			if s[i] == '\n' && top != phpRoot {
				stack = stack[:1]
				continue
			}
			_, n = runeAt(s, i)
			emit(chroma.Error, i, i+n)
		}
		i += n
	}
	if len(stack) == 0 && end < len(s) {
		emit(chroma.Error, end, len(s))
	}
}

// root is the root state, which variablevariable, attribute and
// attributeparams include.
func (p *phpLex) root(s string, base, i int, stack *[]phpState) (int, bool) {
	emit := func(t chroma.TokenType, from, to int) { p.emit(t, base+from, base+to) }
	push := func(st phpState) { *stack = append(*stack, st) }
	ch := s[i]
	if strings.HasPrefix(s[i:], "?>") {
		emit(chroma.CommentPreproc, i, i+2)
		*stack = (*stack)[:len(*stack)-1]
		return 2, true
	}
	if strings.HasPrefix(s[i:], "<<<") {
		if n, ok := p.heredoc(s, base, i); ok {
			return n, ok
		}
	}
	if e := spaceEnd(s, i); e > i {
		emit(chroma.Text, i, e)
		return e - i, true
	}
	if strings.HasPrefix(s[i:], "#[") {
		emit(chroma.Punctuation, i, i+2)
		push(phpAttribute)
		return 2, true
	}
	if ch == '#' || strings.HasPrefix(s[i:], "//") {
		if k := strings.IndexByte(s[i:], '\n'); k >= 0 {
			emit(chroma.CommentSingle, i, i+k+1)
			return k + 1, true
		}
	}
	if strings.HasPrefix(s[i:], "/*") {
		if strings.HasPrefix(s[i:], "/**/") {
			emit(chroma.CommentMultiline, i, i+4)
			return 4, true
		}
		if strings.HasPrefix(s[i:], "/**") {
			if k := strings.Index(s[i+3:], "*/"); k >= 0 {
				emit(chroma.LiteralStringDoc, i, i+3+k+2)
				return k + 5, true
			}
		}
		if k := strings.Index(s[i+2:], "*/"); k >= 0 {
			emit(chroma.CommentMultiline, i, i+2+k+2)
			return k + 4, true
		}
	}
	if strings.HasPrefix(s[i:], "->") || strings.HasPrefix(s[i:], "::") {
		k := spaceEnd(s, i+2)
		if e := phpIdent(s, k, false); e > k {
			emit(chroma.Operator, i, i+2)
			emit(chroma.Text, i+2, k)
			emit(chroma.NameAttribute, k, e)
			return e - i, true
		}
	}
	if e := runOf(s, i, "~!%^&*+=|:.<>/@-"); e > i {
		emit(chroma.Operator, i, e)
		return e - i, true
	}
	if ch == '?' {
		emit(chroma.Operator, i, i+1)
		return 1, true
	}
	if e := runOf(s, i, "[]{}();,"); e > i {
		emit(chroma.Punctuation, i, e)
		return e - i, true
	}
	if e := foldEnd(s, i, "new"); e >= 0 {
		if k := spaceEnd(s, e); k > e {
			if c := foldEnd(s, k, "class"); c >= 0 && !wordAt(s, c) {
				emit(chroma.Keyword, i, e)
				emit(chroma.Text, e, k)
				emit(chroma.Keyword, k, c)
				return c - i, true
			}
		}
	}
	if e := foldEnd(s, i, "class"); e >= 0 {
		if k := spaceEnd(s, e); k > e {
			emit(chroma.Keyword, i, e)
			emit(chroma.Text, e, k)
			push(phpClassname)
			return k - i, true
		}
	}
	if e := foldEnd(s, i, "function"); e >= 0 {
		k := spaceEnd(s, e)
		if k < len(s) && s[k] == '(' {
			emit(chroma.Keyword, i, e)
			emit(chroma.Text, e, k)
			return k - i, true
		}
		if k > e {
			a := k
			if a < len(s) && s[a] == '&' {
				a++
			}
			b := spaceEnd(s, a)
			emit(chroma.Keyword, i, e)
			emit(chroma.Text, e, k)
			emit(chroma.Operator, k, a)
			emit(chroma.Text, a, b)
			push(phpFunctionname)
			return b - i, true
		}
	}
	if e := foldEnd(s, i, "const"); e >= 0 {
		if k := spaceEnd(s, e); k > e {
			if c := phpIdent(s, k, true); c > k {
				emit(chroma.Keyword, i, e)
				emit(chroma.Text, e, k)
				emit(chroma.NameConstant, k, c)
				return c - i, true
			}
		}
	}
	if we := wordEnd(s, i, bWord); we > i {
		switch w := foldWord(s[i:we]); {
		case phpKeywords[w]:
			emit(chroma.Keyword, i, we)
			return we - i, true
		case phpMagicConstants[w]:
			emit(chroma.NameConstant, i, we)
			return we - i, true
		}
	}
	if ch == '$' {
		if i+1 < len(s) && s[i+1] == '{' {
			emit(chroma.NameVariable, i, i+2)
			push(phpVarVar)
			return 2, true
		}
		k := i + 1
		for k < len(s) && s[k] == '$' {
			k++
		}
		if e := phpIdent(s, k, true); e > k {
			emit(chroma.NameVariable, i, e)
			return e - i, true
		}
	}
	if e := phpIdent(s, i, true); e > i {
		emit(chroma.NameOther, i, e)
		return e - i, true
	}
	if t, e := phpNumber(s, i); e >= 0 {
		emit(t, i, e)
		return e - i, true
	}
	if ch == '\'' || ch == '`' {
		for k := i + 1; k < len(s); k++ {
			if s[k] == '\\' {
				if k+1 >= len(s) {
					break
				}
				_, n := runeAt(s, k+1)
				k += n
				continue
			}
			if s[k] == ch {
				t := chroma.LiteralStringSingle
				if ch == '`' {
					t = chroma.LiteralStringBacktick
				}
				emit(t, i, k+1)
				return k + 1 - i, true
			}
		}
	}
	if ch == '"' {
		emit(chroma.LiteralStringDouble, i, i+1)
		push(phpString)
		return 1, true
	}
	return 0, false
}

// phpNumber matches the number rules at i, in their order, or returns -1.
func phpNumber(s string, i int) (chroma.TokenType, int) {
	exp := func(k int) int { // e[+-]?[0-9]+, or -1
		if k >= len(s) || s[k] != 'e' && s[k] != 'E' {
			return -1
		}
		k++
		if k < len(s) && (s[k] == '+' || s[k] == '-') {
			k++
		}
		if e := wordEnd(s, k, isASCIIDigit); e > k {
			return e
		}
		return -1
	}
	d := digitsEnd(s, i)
	if d == i {
		return chroma.None, -1
	}
	if d < len(s) && s[d] == '.' {
		e := digitsEnd(s, d+1)
		if x := exp(e); x >= 0 {
			e = x
		}
		return chroma.LiteralNumberFloat, e
	}
	if x := exp(d); x >= 0 {
		return chroma.LiteralNumberFloat, x
	}
	if s[i] == '0' {
		k := i + 1
		if k < len(s) && (s[k] == 'o' || s[k] == 'O') {
			if e := runOf(s, k+1, "01234567_"); e > k+1 {
				return chroma.LiteralNumberOct, e
			}
		}
		if e := runOf(s, k, "01234567_"); e > k {
			return chroma.LiteralNumberOct, e
		}
		if k < len(s) && (s[k] == 'x' || s[k] == 'X') {
			if e := runOf(s, k+1, "0123456789abcdefABCDEF_"); e > k+1 {
				return chroma.LiteralNumberHex, e
			}
		}
	}
	return chroma.LiteralNumberInteger, wordEnd(s, i, func(r rune) bool { return r == '_' || isUniDigit(r) })
}

// heredoc matches (<<<)(['"]?)(ident)(\2\n.*?\n\s*)(\3)(;?)(\n) at i.
func (p *phpLex) heredoc(s string, base, i int) (int, bool) {
	k := i + 3
	q := ""
	if k < len(s) && (s[k] == '\'' || s[k] == '"') {
		q = s[k : k+1]
		k++
	}
	e := phpIdent(s, k, false)
	if e == k || !strings.HasPrefix(s[e:], q+"\n") {
		return 0, false
	}
	name := s[k:e]
	body := e + len(q) + 1
	for nl := body; ; {
		j := strings.IndexByte(s[nl:], '\n')
		if j < 0 {
			return 0, false
		}
		nl += j
		a := spaceEnd(s, nl+1)
		if c := foldSame(s, a, name); c >= 0 {
			t := c
			if t < len(s) && s[t] == ';' && t+1 < len(s) && s[t+1] == '\n' {
				t++
			}
			if t < len(s) && s[t] == '\n' {
				emit := func(tt chroma.TokenType, from, to int) { p.emit(tt, base+from, base+to) }
				emit(chroma.LiteralString, i, e-len(name))
				emit(chroma.LiteralStringDelimiter, k, e)
				emit(chroma.LiteralString, e, a)
				emit(chroma.LiteralStringDelimiter, a, c)
				emit(chroma.Punctuation, c, t)
				emit(chroma.Text, t, t+1)
				return t + 1 - i, true
			}
		}
		nl++
	}
}

// foldSame returns the end of the text at i that equals name rune by
// rune in lower case, as a case-insensitive backreference matches, or -1.
func foldSame(s string, i int, name string) int {
	k := i
	for _, r := range name {
		c, n := runeAt(s, k)
		if n == 0 || unicode.ToLower(c) != unicode.ToLower(r) {
			return -1
		}
		k += n
	}
	return k
}

// str is the string state, inside double quotes.
func (p *phpLex) str(s string, base, i int, stack *[]phpState) (int, bool) {
	emit := func(t chroma.TokenType, from, to int) { p.emit(t, base+from, base+to) }
	switch s[i] {
	case '"':
		emit(chroma.LiteralStringDouble, i, i+1)
		*stack = (*stack)[:len(*stack)-1]
		return 1, true
	case '\\':
		if e := phpEscape(s, i); e >= 0 {
			emit(chroma.LiteralStringEscape, i, e)
			return e - i, true
		}
	case '$':
		if e := phpIdent(s, i+1, false); e > i+1 {
			e = phpInterpTail(s, e)
			emit(chroma.LiteralStringInterpol, i, e)
			return e - i, true
		}
	case '{':
		if strings.HasPrefix(s[i:], "{${") {
			if k := strings.Index(s[i+3:], "}}"); k >= 0 {
				a, b := i+3, i+3+k
				emit(chroma.LiteralStringInterpol, i, a)
				p.run(s[a:b], base+a, b-a)
				emit(chroma.LiteralStringInterpol, b, b+2)
				return b + 2 - i, true
			}
		}
		if i+1 < len(s) && s[i+1] == '$' {
			if k := strings.IndexByte(s[i+2:], '}'); k >= 0 {
				a, b := i+1, i+2+k
				emit(chroma.LiteralStringInterpol, i, a)
				p.run(s[a:b], base+a, b-a)
				emit(chroma.LiteralStringInterpol, b, b+1)
				return b + 1 - i, true
			}
		}
	}
	if s[i] == '$' && i+1 < len(s) && s[i+1] == '{' {
		// (\$\{)(\S+)(\}): the greedy \S+ gives back to the last } of
		// the run.
		r := wordEnd(s, i+2, func(r rune) bool { return !isSpace(r) })
		if r > i+2 {
			if k := strings.LastIndexByte(s[i+3:r], '}'); k >= 0 {
				c := i + 3 + k
				emit(chroma.LiteralStringInterpol, i, i+2)
				emit(chroma.NameVariable, i+2, c)
				emit(chroma.LiteralStringInterpol, c, c+1)
				return c + 1 - i, true
			}
		}
	}
	switch s[i] {
	case '$', '{', '\\':
		emit(chroma.LiteralStringDouble, i, i+1)
		return 1, true
	}
	e := i
	for e < len(s) && strings.IndexByte("{$\"\\", s[e]) < 0 {
		e++
	}
	emit(chroma.LiteralStringDouble, i, e)
	return e - i, true
}

// phpEscape matches \\([nrt"$\\]|[0-7]{1,3}|x[0-9a-f]{1,2}) at i,
// ignoring case, or returns -1.
func phpEscape(s string, i int) int {
	r, n := runeAt(s, i+1)
	if n == 0 {
		return -1
	}
	switch l := foldRune(r); {
	case l < utf8.RuneSelf && strings.IndexByte("nrt\"$\\", byte(l)) >= 0:
		return i + 1 + n
	case r >= '0' && r <= '7':
		k := i + 2
		for k < len(s) && k < i+4 && s[k] >= '0' && s[k] <= '7' {
			k++
		}
		return k
	case l == 'x':
		k := i + 1 + n
		e := k
		for e < len(s) && e < k+2 && isHexRune(rune(s[e])) {
			e++
		}
		if e > k {
			return e
		}
	}
	return -1
}

// phpInterpTail matches (\[\S+?\]|->ident)? at e, after $ident.
func phpInterpTail(s string, e int) int {
	if e < len(s) && s[e] == '[' {
		r, n := runeAt(s, e+1)
		if n > 0 && !isSpace(r) {
			for k := e + 1 + n; k < len(s); {
				if s[k] == ']' {
					return k + 1
				}
				r, n := runeAt(s, k)
				if isSpace(r) {
					break
				}
				k += n
			}
		}
	}
	if strings.HasPrefix(s[e:], "->") {
		if c := phpIdent(s, e+2, false); c > e+2 {
			return c
		}
	}
	return e
}
