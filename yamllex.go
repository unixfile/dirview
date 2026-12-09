package dirview

import (
	"strings"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v2"
)

// yamlTokens lexes YAML as chroma's YAML lexer does. Its rules live in
// chroma's lexers/embedded/yaml.xml, one state of them; this follows
// them in order, quirks included: a quoted string with no closer on its
// line runs on to the next quote in the file, a number needs a word
// boundary before it, so the minus of -5 is text, and a plain value takes
// the rest of its line unless " #" comes later in it.
func yamlTokens(code string) []chroma.Token {
	l := newLex(code)
	y := &l
	s := code
	for i := 0; i < len(s); {
		e, t := yamlStep(y, s, i)
		if e > i && t != chroma.None {
			y.emit(t, i, e)
		}
		i = e
	}
	return y.tokens()
}

var yamlConstants = []string{"false", "False", "FALSE", "true", "True", "TRUE", "null", "Off", "off", "yes", "Yes",
	"YES", "OFF", "On", "ON", "no", "No", "on", "NO", "n", "N", "Y", "y"}

// yamlStep matches the root state's rules at i. It returns the end of
// the match and its token type, or chroma.None when it emitted the
// match's groups itself.
func yamlStep(y *lex, s string, i int) (int, chroma.TokenType) {
	if e := spaceEnd(s, i); e > i {
		return e, chroma.TextWhitespace
	}
	if atLineStart(s, i) && (strings.HasPrefix(s[i:], "---") || strings.HasPrefix(s[i:], "...")) {
		return i + 3, chroma.NameNamespace
	}
	// [\n?]?\s*- ; s[i] is no space here.
	if s[i] == '?' {
		if k := spaceEnd(s, i+1); strings.HasPrefix(s[k:], "- ") {
			return k + 2, chroma.Text
		}
	}
	if strings.HasPrefix(s[i:], "- ") {
		return i + 2, chroma.Text
	}
	if s[i] == '#' || strings.HasPrefix(s[i:], "//") {
		return lineEnd(s, i), chroma.Comment
	}
	nonSpace := func(k int) int { return wordEnd(s, k, func(r rune) bool { return !isSpace(r) }) }
	switch {
	case strings.HasPrefix(s[i:], "!!"):
		if e := nonSpace(i + 2); e > i+2 {
			return e, chroma.CommentPreproc
		}
	case s[i] == '&' || s[i] == '*':
		if e := nonSpace(i + 1); e > i+1 {
			return e, chroma.CommentPreproc
		}
	case s[i] == '%' && atLineStart(s, i) && strings.HasPrefix(s[i:], "%include"):
		if e := yamlInclude(s, i+8); e >= 0 {
			return e, chroma.CommentPreproc
		}
	}
	if e := yamlQuotedKey(s, i); e >= 0 {
		return e, chroma.NameTag
	}
	if k := yamlKey(s, i); k >= 0 {
		y.emit(chroma.NameTag, i, k)
		y.emit(chroma.Punctuation, k, k+1)
		y.emit(chroma.TextWhitespace, k+1, k+2)
		return k + 2, chroma.None
	}
	if e := yamlValue(y, s, i); e >= 0 {
		return e, chroma.None
	}
	if strings.IndexByte("?:,[]", s[i]) >= 0 {
		return i + 1, chroma.Punctuation
	}
	_, n := runeAt(s, i)
	return i + n, chroma.Text
}

// yamlInclude matches \s+[^\n\r]+ at i, or returns -1.
func yamlInclude(s string, i int) int {
	k := spaceEnd(s, i)
	if k == i {
		return -1
	}
	notNL := func(r rune) bool { return r != '\n' && r != '\r' }
	if k < len(s) {
		return wordEnd(s, k, notNL)
	}
	// The spaces run to the end: \s+ gives back its last rune that is
	// neither \n nor \r, and [^\n\r]+ takes that rune alone.
	_, first := runeAt(s, i)
	for j := len(s); j > i+first; {
		r, n := utf8.DecodeLastRuneInString(s[:j])
		j -= n
		if j >= i+first && notNL(r) {
			return j + n
		}
	}
	return -1
}

// yamlQuotedKey matches "[^"\n#].*": at i, or returns -1. The greedy .*
// takes the last ": of the line.
func yamlQuotedKey(s string, i int) int {
	if s[i] != '"' || i+1 >= len(s) {
		return -1
	}
	r, n := runeAt(s, i+1)
	if r == '"' || r == '\n' || r == '#' {
		return -1
	}
	a := i + 1 + n
	if k := strings.LastIndex(s[a:lineEnd(s, a)], "\": "); k >= 0 {
		return a + k + 3
	}
	return -1
}

// yamlKey matches ((?:(?!//)[^"\n{#])*?)(:)( ) and then the same with
// (\n) at i, and returns the colon's position or -1. The lazy group
// stops at the first colon a space or newline follows.
func yamlKey(s string, i int) int {
	for k := i; k < len(s); {
		c := s[k]
		if c == ':' && k+1 < len(s) && (s[k+1] == ' ' || s[k+1] == '\n') {
			return k
		}
		if c == '"' || c == '\n' || c == '{' || c == '#' || c == '/' && k+1 < len(s) && s[k+1] == '/' {
			return -1
		}
		_, n := runeAt(s, k)
		k += n
	}
	return -1
}

// yamlValue matches the value state's rules at i, emits the match and
// returns its end, or returns -1.
func yamlValue(y *lex, s string, i int) int {
	if e := yamlBlock(s, i); e >= 0 {
		p := i + 1
		if s[p] == '+' || s[p] == '-' {
			p++
		}
		y.emit(chroma.Punctuation, i, p)
		y.emit(chroma.LiteralStringDoc, p, e)
		return e
	}
	tail := func(e int) bool { return !wordAt(s, e) }
	for _, w := range yamlConstants {
		if strings.HasPrefix(s[i:], w) && tail(i+len(w)) {
			y.emit(chroma.KeywordConstant, i, i+len(w))
			return i + len(w)
		}
	}
	if s[i] == '"' || s[i] == '\'' {
		if e := yamlQuoted(s, i); e >= 0 {
			t := chroma.LiteralStringDouble
			if s[i] == '\'' {
				t = chroma.LiteralStringSingle
			}
			y.emit(t, i, e)
			return e
		}
	}
	if e := yamlDate(s, i); e >= 0 {
		y.emit(chroma.LiteralDate, i, e)
		return e
	}
	if e := yamlNumber(s, i); e >= 0 {
		y.emit(chroma.LiteralNumber, i, e)
		return e
	}
	r, n := runeAt(s, i)
	if r < utf8.RuneSelf && strings.IndexByte("{}[]?,:!-*&@", byte(r)) >= 0 {
		return -1
	}
	// ([^...].*)( )+(#.*), then the same with //, then [^...].*: the
	// greedy .* takes the last " #" or " //" of the line.
	le := lineEnd(s, i)
	a := i + n
	for _, mark := range []string{"#", "//"} {
		if h := strings.LastIndex(s[a:le], " "+mark); h >= 0 {
			h += a
			y.emit(chroma.Literal, i, h)
			y.emit(chroma.TextWhitespace, h, h+1)
			y.emit(chroma.Comment, h+1, le)
			return le
		}
	}
	y.emit(chroma.Literal, i, le)
	return le
}

// yamlBlock matches ([>|](?:[+-])?)(\n(^ {1,})(?:(?:.*\n*(?:^\3 *).*)+|.*))
// at i and returns its end, or -1. The block runs on over every line
// that starts with the first line's spaces, blank lines between them
// included.
func yamlBlock(s string, i int) int {
	if s[i] != '>' && s[i] != '|' {
		return -1
	}
	p := i + 1
	if p < len(s) && (s[p] == '+' || s[p] == '-') {
		p++
	}
	if p >= len(s) || s[p] != '\n' {
		return -1
	}
	q := p + 1
	k := q
	for k < len(s) && s[k] == ' ' {
		k++
	}
	ind := k - q
	if ind == 0 {
		return -1
	}
	e := lineEnd(s, k)
	for {
		k := e
		for k < len(s) && s[k] == '\n' {
			k++
		}
		if k == e || len(s)-k < ind || strings.Count(s[k:k+ind], " ") != ind {
			return e
		}
		e = lineEnd(s, k+ind)
	}
}

// yamlQuoted matches q(?:\\.|[^q])*q at i, where q is s[i] and . is any
// rune but \n, and returns the end of the match the regex engine finds
// first, or -1. Where the greedy walk finds no closing quote, the engine
// backtracks: an escape may instead be a backslash alone, which frees
// the rune after it.
func yamlQuoted(s string, i int) int {
	q := s[i]
	pos := i + 1
	for pos < len(s) {
		c := s[pos]
		if c == '\\' && pos+1 < len(s) && s[pos+1] != '\n' {
			_, n := runeAt(s, pos+1)
			pos += 1 + n
			continue
		}
		if c == q {
			return pos + 1
		}
		_, n := runeAt(s, pos)
		pos += n
	}
	// Search again in the engine's order, remembering the positions from
	// which every path has failed.
	type choice struct{ at, seen int }
	var stack []choice
	var seen []int
	failed := map[int]bool{}
	pos = i + 1
	for {
		for pos < len(s) && !failed[pos] {
			seen = append(seen, pos)
			c := s[pos]
			if c == '\\' && pos+1 < len(s) && s[pos+1] != '\n' {
				stack = append(stack, choice{pos, len(seen)})
				_, n := runeAt(s, pos+1)
				pos += 1 + n
				continue
			}
			if c == q {
				return pos + 1
			}
			_, n := runeAt(s, pos)
			pos += n
		}
		if len(stack) == 0 {
			return -1
		}
		top := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, p := range seen[top.seen:] {
			failed[p] = true
		}
		seen = seen[:top.seen]
		pos = top.at + 1
	}
}

// yamlDate matches \d\d\d\d-\d\d-\d\d([T ]\d\d:\d\d:\d\d(\.\d+)?
// (Z|\s+[-+]\d+)?)? at i, or returns -1.
func yamlDate(s string, i int) int {
	digits := func(k, n int) int { // n runes of \d at k, or -1
		for ; n > 0; n-- {
			r, w := runeAt(s, k)
			if w == 0 || !isUniDigit(r) {
				return -1
			}
			k += w
		}
		return k
	}
	lit := func(k int, c byte) int {
		if k >= 0 && k < len(s) && s[k] == c {
			return k + 1
		}
		return -1
	}
	k := digits(i, 4)
	if k < 0 {
		return -1
	}
	if k = lit(k, '-'); k >= 0 {
		k = digits(k, 2)
	}
	if k >= 0 {
		k = lit(k, '-')
	}
	if k >= 0 {
		k = digits(k, 2)
	}
	if k < 0 {
		return -1
	}
	if k >= len(s) || s[k] != 'T' && s[k] != ' ' {
		return k
	}
	t := digits(k+1, 2)
	for _, c := range []byte{':', ':'} {
		if t = lit(t, c); t >= 0 {
			t = digits(t, 2)
		}
	}
	if t < 0 {
		return k
	}
	if f := lit(t, '.'); f >= 0 {
		if d := digitsEnd(s, f); d > f {
			t = d
		}
	}
	if t < len(s) && s[t] == 'Z' {
		return t + 1
	}
	if w := spaceEnd(s, t); w > t && w < len(s) && (s[w] == '-' || s[w] == '+') {
		if d := digitsEnd(s, w+1); d > w+1 {
			return d
		}
	}
	return t
}

// yamlNumber matches \b[+\-]?(0x[\da-f]+|0o[0-7]+|(\d+\.?\d*|\.?\d+)
// (e[\+\-]?\d+)?|\.inf|\.nan)\b at i, or returns -1. A shorter run of
// digits never ends at a boundary, so only the ends of runs are tried,
// in the engine's order.
func yamlNumber(s string, i int) int {
	bnd := func(k int) bool { return wordBefore(s, k) != wordAt(s, k) }
	if !bnd(i) {
		return -1
	}
	p := i
	if s[p] == '+' || s[p] == '-' {
		p++
	}
	if p >= len(s) {
		return -1
	}
	runOf := func(k int, ok func(rune) bool) int { return wordEnd(s, k, ok) }
	if strings.HasPrefix(s[p:], "0x") {
		if e := runOf(p+2, func(r rune) bool { return isUniDigit(r) || r >= 'a' && r <= 'f' }); e > p+2 && bnd(e) {
			return e
		}
	}
	if strings.HasPrefix(s[p:], "0o") {
		if e := runOf(p+2, isOctRune); e > p+2 && bnd(e) {
			return e
		}
	}
	exp := func(k int) int { // e[\+\-]?\d+ at k, or -1
		if k >= len(s) || s[k] != 'e' {
			return -1
		}
		k++
		if k < len(s) && (s[k] == '+' || s[k] == '-') {
			k++
		}
		if d := digitsEnd(s, k); d > k {
			return d
		}
		return -1
	}
	tryEnd := func(k int) int { // (exp)?\b after k
		if e := exp(k); e >= 0 && bnd(e) {
			return e
		}
		if bnd(k) {
			return k
		}
		return -1
	}
	if d := digitsEnd(s, p); d > p {
		if d < len(s) && s[d] == '.' {
			f := digitsEnd(s, d+1)
			if e := tryEnd(f); e >= 0 {
				return e
			}
			if f > d+1 {
				return d + 1
			}
			return d
		}
		if e := tryEnd(d); e >= 0 {
			return e
		}
	} else if s[p] == '.' {
		if f := digitsEnd(s, p+1); f > p+1 {
			if e := tryEnd(f); e >= 0 {
				return e
			}
		}
	}
	for _, w := range []string{".inf", ".nan"} {
		if strings.HasPrefix(s[p:], w) && bnd(p+4) {
			return p + 4
		}
	}
	return -1
}
