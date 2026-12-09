package dirview

import (
	"strings"

	"github.com/alecthomas/chroma/v2"
)

// cssTokens lexes CSS as chroma's CSS lexer does. Its rules live in
// chroma's lexers/embedded/css.xml; this follows them state by state,
// quirks included: a word list ending in \b takes its first entry that
// fits, so no-repeat may split at its hyphen, an @ inside a rule is an
// error unless it starts a line, and a unit stays open after it, so 10px
// is a number and a unit.
func cssTokens(code string) []chroma.Token {
	c := &cssLex{lex: newLex(code)}
	s := code
	stack := []cssState{cssRoot}
	for i := 0; i < len(s); {
		top := stack[len(stack)-1]
		n, ok := 0, false
		push := func(st cssState) { stack = append(stack, st) }
		pop := func(k int) { stack = stack[:len(stack)-k] }
		switch top {
		case cssRoot:
			n, ok = c.basics(s, i, push)
		case cssAtRule:
			switch s[i] {
			case '{':
				c.emit(chroma.Punctuation, i, i+1)
				push(cssAtContent)
				n, ok = 1, true
			case ';':
				c.emit(chroma.Punctuation, i, i+1)
				pop(1)
				n, ok = 1, true
			default:
				n, ok = c.basics(s, i, push)
			}
		case cssAtContent:
			if n, ok = c.basics(s, i, push); !ok && s[i] == '}' {
				c.emit(chroma.Punctuation, i, i+1)
				pop(2)
				n, ok = 1, true
			}
		case cssContent:
			n, ok = c.content(s, i, push, pop)
		case cssValue:
			n, ok = c.value(s, i, push, pop)
		case cssFunction:
			n, ok = c.function(s, i, push, pop)
		case cssNumericEnd:
			if e := cssUnitsIdx.match(s, i, cssB(s)); e >= 0 {
				c.emit(chroma.KeywordType, i, e)
				n, ok = e-i, true
			} else if s[i] == '%' {
				c.emit(chroma.KeywordType, i, i+1)
				n, ok = 1, true
			} else {
				pop(1)
				continue
			}
		}
		if !ok {
			if s[i] == '\n' && top != cssRoot {
				stack = stack[:1]
				continue
			}
			_, n = runeAt(s, i)
			c.emit(chroma.Error, i, i+n)
		}
		i += n
	}
	return c.tokens()
}

type cssLex struct{ lex }

type cssState uint8

const (
	cssRoot cssState = iota
	cssAtRule
	cssAtContent
	cssContent
	cssValue
	cssFunction
	cssNumericEnd
)

// orderedWords finds the first word of a regex alternation, in its
// order, that the text has at a position and that a tail test accepts.
type orderedWords struct{ byFirst [256][]string }

func indexWords(list []string) *orderedWords {
	o := &orderedWords{}
	for _, w := range list {
		o.byFirst[w[0]] = append(o.byFirst[w[0]], w)
	}
	return o
}

// match returns the end of the first word at i that tail accepts, or -1.
func (o *orderedWords) match(s string, i int, tail func(int) bool) int {
	for _, w := range o.byFirst[s[i]] {
		if strings.HasPrefix(s[i:], w) && (tail == nil || tail(i+len(w))) {
			return i + len(w)
		}
	}
	return -1
}

var (
	cssVendorsIdx       = indexWords(cssVendors)
	cssFunctionsIdx     = indexWords(cssFunctions)
	cssConstants1Idx    = indexWords(cssConstants1)
	cssConstants2Idx    = indexWords(cssConstants2)
	cssColorsIdx        = indexWords(cssColors)
	cssPropertiesIdx    = indexWords(cssProperties)
	cssValueKeywordsIdx = indexWords(cssValueKeywords)
	cssUnitsIdx         = indexWords(cssUnits)
)

// cssB is \b after a word that ends in a word character.
func cssB(s string) func(int) bool { return func(e int) bool { return !wordAt(s, e) } }

func isCSSNameRune(r rune) bool { return bWord(r) || r == '-' }

// comment matches /\*(?:.|\n)*?\*/ at i, or returns -1.
func cssComment(s string, i int) int {
	if strings.HasPrefix(s[i:], "/*") {
		if k := strings.Index(s[i+2:], "*/"); k >= 0 {
			return i + 2 + k + 2
		}
	}
	return -1
}

// str matches a quoted string at i as the rules do, or returns -1.
func (c *cssLex) str(s string, i int) (int, bool) {
	if s[i] != '"' && s[i] != '\'' {
		return 0, false
	}
	e := tsString(s, i)
	if e < 0 {
		return 0, false
	}
	t := chroma.LiteralStringDouble
	if s[i] == '\'' {
		t = chroma.LiteralStringSingle
	}
	c.emit(t, i, e)
	return e - i, true
}

// basics is the basics state, which root, atrule and atcontent include.
func (c *cssLex) basics(s string, i int, push func(cssState)) (int, bool) {
	if e := spaceEnd(s, i); e > i {
		c.emit(chroma.Text, i, e)
		return e - i, true
	}
	if e := cssComment(s, i); e >= 0 {
		c.emit(chroma.Comment, i, e)
		return e - i, true
	}
	ch := s[i]
	if ch == '{' {
		c.emit(chroma.Punctuation, i, i+1)
		push(cssContent)
		return 1, true
	}
	mark := func(n int, t chroma.TokenType) (int, bool) {
		if e := wordEnd(s, i+n, isCSSNameRune); e > i+n {
			c.emit(chroma.Punctuation, i, i+n)
			c.emit(t, i+n, e)
			return e - i, true
		}
		return 0, false
	}
	switch ch {
	case ':':
		if i+1 < len(s) && s[i+1] == ':' {
			if n, ok := mark(2, chroma.NameDecorator); ok {
				return n, ok
			}
		}
		if n, ok := mark(1, chroma.NameDecorator); ok {
			return n, ok
		}
	case '.':
		if n, ok := mark(1, chroma.NameClass); ok {
			return n, ok
		}
	case '#':
		if n, ok := mark(1, chroma.NameNamespace); ok {
			return n, ok
		}
	case '@':
		if n, ok := mark(1, chroma.Keyword); ok {
			push(cssAtRule)
			return n, ok
		}
	}
	if e := wordEnd(s, i, isCSSNameRune); e > i {
		c.emit(chroma.NameTag, i, e)
		return e - i, true
	}
	if strings.IndexByte("~^*!%&$[]()<>|+=@:;,./?-", ch) >= 0 {
		c.emit(chroma.Operator, i, i+1)
		return 1, true
	}
	return c.str(s, i)
}

// content is the state inside a rule's braces, where properties go.
func (c *cssLex) content(s string, i int, push func(cssState), pop func(int)) (int, bool) {
	if e := spaceEnd(s, i); e > i {
		c.emit(chroma.Text, i, e)
		return e - i, true
	}
	switch s[i] {
	case '}':
		c.emit(chroma.Punctuation, i, i+1)
		pop(1)
		return 1, true
	case ';':
		c.emit(chroma.Punctuation, i, i+1)
		return 1, true
	case '@':
		if atLineStart(s, i) {
			e := lineEnd(s, i)
			c.emit(chroma.CommentPreproc, i, e)
			return e - i, true
		}
	}
	if e := cssVendorsIdx.match(s, i, nil); e >= 0 {
		c.emit(chroma.KeywordPseudo, i, e)
		return e - i, true
	}
	colon := func(e int) bool {
		k := spaceEnd(s, e)
		return k < len(s) && s[k] == ':'
	}
	property := func(t chroma.TokenType, e int) (int, bool) {
		k := spaceEnd(s, e)
		c.emit(t, i, e)
		c.emit(chroma.Text, e, k)
		c.emit(chroma.Punctuation, k, k+1)
		push(cssValue)
		return k + 1 - i, true
	}
	if e := cssPropertiesIdx.match(s, i, colon); e >= 0 {
		return property(chroma.Keyword, e)
	}
	if strings.HasPrefix(s[i:], "--") && i+2 < len(s) && isIdentStart(s[i+2]) {
		if e := wordEnd(s, i+3, isCSSNameRune); colon(e) {
			return property(chroma.NameVariable, e)
		}
	}
	if isIdentStart(s[i]) {
		if e := wordEnd(s, i+1, isCSSNameRune); colon(e) {
			return property(chroma.Name, e)
		}
	}
	if e := cssComment(s, i); e >= 0 {
		c.emit(chroma.Comment, i, e)
		return e - i, true
	}
	return 0, false
}

// commonValues is the common-values state, which value-start,
// function-start and atparenthesis include.
func (c *cssLex) commonValues(s string, i int, push func(cssState)) (int, bool) {
	if e := spaceEnd(s, i); e > i {
		c.emit(chroma.Text, i, e)
		return e - i, true
	}
	if e := cssVendorsIdx.match(s, i, nil); e >= 0 {
		c.emit(chroma.KeywordPseudo, i, e)
		return e - i, true
	}
	if n, ok := c.url(s, i); ok {
		return n, ok
	}
	paren := func(e int) bool { return e < len(s) && s[e] == '(' }
	call := func(t chroma.TokenType, e int) (int, bool) {
		c.emit(t, i, e)
		c.emit(chroma.Punctuation, e, e+1)
		push(cssFunction)
		return e + 1 - i, true
	}
	if e := cssFunctionsIdx.match(s, i, paren); e >= 0 {
		return call(chroma.NameBuiltin, e)
	}
	if isIdentStart(s[i]) {
		if e := wordEnd(s, i+1, isCSSNameRune); e > i+1 && paren(e) {
			return call(chroma.NameFunction, e)
		}
	}
	for _, list := range []*orderedWords{cssConstants1Idx, cssConstants2Idx, cssColorsIdx} {
		if e := list.match(s, i, cssB(s)); e >= 0 {
			c.emit(chroma.KeywordConstant, i, e)
			return e - i, true
		}
	}
	return 0, false
}

// url is the urls state: url("..."), url('...') and url(...).
func (c *cssLex) url(s string, i int) (int, bool) {
	if !strings.HasPrefix(s[i:], "url(") {
		return 0, false
	}
	a := i + 4
	end := lineEnd(s, a)
	emit := func(t chroma.TokenType, close int) (int, bool) {
		c.emit(chroma.NameBuiltin, i, i+3)
		c.emit(chroma.Punctuation, i+3, a)
		c.emit(t, a, close)
		c.emit(chroma.Punctuation, close, close+1)
		return close + 1 - i, true
	}
	for _, q := range []byte{'"', '\''} {
		if a < end && s[a] == q {
			for k := a + 1; k < end; k++ {
				if s[k] == q && k+1 < len(s) && s[k+1] == ')' {
					t := chroma.LiteralStringDouble
					if q == '\'' {
						t = chroma.LiteralStringSingle
					}
					return emit(t, k+1)
				}
			}
		}
	}
	if k := strings.IndexByte(s[a:end], ')'); k >= 0 {
		return emit(chroma.LiteralStringOther, a+k)
	}
	return 0, false
}

// numeric is the numeric-values state.
func (c *cssLex) numeric(s string, i int, push func(cssState)) (int, bool) {
	if s[i] == '#' {
		e := i + 1
		for e < len(s) && e < i+7 && (isDigit(s[e]) || s[e] >= 'a' && s[e] <= 'z' || s[e] >= 'A' && s[e] <= 'Z') {
			e++
		}
		if e > i+1 {
			c.emit(chroma.LiteralNumberHex, i, e)
			return e - i, true
		}
		return 0, false
	}
	k := i
	if s[k] == '+' || s[k] == '-' {
		k++
	}
	d := wordEnd(s, k, isASCIIDigit)
	if d < len(s) && s[d] == '.' {
		if f := wordEnd(s, d+1, isASCIIDigit); f > d+1 {
			c.emit(chroma.LiteralNumberFloat, i, f)
			push(cssNumericEnd)
			return f - i, true
		}
	}
	if d > k {
		c.emit(chroma.LiteralNumberInteger, i, d)
		push(cssNumericEnd)
		return d - i, true
	}
	return 0, false
}

// value is the value-start state, after a property's colon.
func (c *cssLex) value(s string, i int, push func(cssState), pop func(int)) (int, bool) {
	if n, ok := c.commonValues(s, i, push); ok {
		return n, ok
	}
	if e := cssValueKeywordsIdx.match(s, i, cssB(s)); e >= 0 {
		c.emit(chroma.Keyword, i, e)
		return e - i, true
	}
	if strings.HasPrefix(s[i:], "!important") {
		c.emit(chroma.CommentPreproc, i, i+10)
		return 10, true
	}
	if e := cssComment(s, i); e >= 0 {
		c.emit(chroma.Comment, i, e)
		return e - i, true
	}
	if n, ok := c.numeric(s, i, push); ok {
		return n, ok
	}
	if e := runOf(s, i, "~^*!%&<>|+=@:./?-"); e > i {
		c.emit(chroma.Operator, i, e)
		return e - i, true
	}
	if e := runOf(s, i, "[](),"); e > i {
		c.emit(chroma.Punctuation, i, e)
		return e - i, true
	}
	if n, ok := c.str(s, i); ok {
		return n, ok
	}
	if isIdentStart(s[i]) {
		e := wordEnd(s, i+1, isCSSNameRune)
		c.emit(chroma.Name, i, e)
		return e - i, true
	}
	switch s[i] {
	case ';':
		c.emit(chroma.Punctuation, i, i+1)
		pop(1)
		return 1, true
	case '}':
		c.emit(chroma.Punctuation, i, i+1)
		pop(2)
		return 1, true
	}
	return 0, false
}

// runOf returns the end of the run of bytes from set at i.
func runOf(s string, i int, set string) int {
	for i < len(s) && strings.IndexByte(set, s[i]) >= 0 {
		i++
	}
	return i
}

// function is the function-start state, and atparenthesis, which has the
// same rules.
func (c *cssLex) function(s string, i int, push func(cssState), pop func(int)) (int, bool) {
	if n, ok := c.commonValues(s, i, push); ok {
		return n, ok
	}
	if e := cssComment(s, i); e >= 0 {
		c.emit(chroma.Comment, i, e)
		return e - i, true
	}
	if n, ok := c.numeric(s, i, push); ok {
		return n, ok
	}
	switch ch := s[i]; {
	case strings.IndexByte("*+/-", ch) >= 0:
		c.emit(chroma.Operator, i, i+1)
		return 1, true
	case ch == ',':
		c.emit(chroma.Punctuation, i, i+1)
		return 1, true
	}
	if n, ok := c.str(s, i); ok {
		return n, ok
	}
	if isIdentStart(s[i]) || s[i] == '-' {
		e := wordEnd(s, i+1, bWord)
		c.emit(chroma.Name, i, e)
		return e - i, true
	}
	switch s[i] {
	case '(':
		c.emit(chroma.Punctuation, i, i+1)
		push(cssFunction)
		return 1, true
	case ')':
		c.emit(chroma.Punctuation, i, i+1)
		pop(1)
		return 1, true
	}
	return 0, false
}
