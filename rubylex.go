package dirview

import (
	"strings"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v2"
)

// rubyTokens lexes Ruby as chroma's Ruby lexer does. Its rules live in
// chroma's lexers/embedded/ruby.xml, with dot_all; this follows them
// state by state, quirks included: __END__ makes the rest of the text a
// comment, x %= y runs as a string to the next =, a heredoc colours its first line alone, a slash after a space
// starts a regex unless a space follows it, and x <= y lexes as < and =.
// One divergence: chroma emits the closing delimiter of % a b again, as
// a token of type None; this lexer keeps the text as it is.
func rubyTokens(code string) []chroma.Token {
	r := &rubyLex{lex: newLex(code), s: code}
	r.stack = []rbFrame{{kind: rbRoot}}
	for i := 0; i < len(code); {
		top := r.stack[len(r.stack)-1]
		n, ok := r.step(top, i)
		if !ok {
			if code[i] == '\n' && len(r.stack) > 1 {
				r.stack = r.stack[:1]
				continue
			}
			_, n = runeAt(code, i)
			r.emit(chroma.Error, i, i+n)
		}
		i += n
	}
	return r.tokens()
}

type rubyLex struct {
	lex
	s     string
	stack []rbFrame
}

type rbKind uint8

const (
	rbRoot rbKind = iota
	rbDefexpr
	rbInIntp
	rbFuncname
	rbClassname
	rbEndPart
	rbMultilineRegex
	rbSimple  // simple-string, simple-sym and simple-backtick
	rbBracket // the cb-, sb-, pa- and ab- string and regex states
)

// rbFrame is a state on the stack. A simple state ends at close and
// colours with t; a bracket state nests open and close, interpolates if
// intp, and is a regex if t is LiteralStringRegex.
type rbFrame struct {
	kind        rbKind
	open, close byte
	intp        bool
	t           chroma.TokenType
}

func (r *rubyLex) push(f rbFrame) { r.stack = append(r.stack, f) }
func (r *rubyLex) pop()           { r.stack = r.stack[:len(r.stack)-1] }

func (r *rubyLex) step(f rbFrame, i int) (int, bool) {
	s := r.s
	switch f.kind {
	case rbRoot:
		return r.root(i)
	case rbDefexpr:
		if s[i] == ')' {
			e := i + 1
			if strings.HasPrefix(s[e:], ".") {
				e++
			} else if strings.HasPrefix(s[e:], "::") {
				e += 2
			}
			r.emit(chroma.Punctuation, i, i+1)
			r.emit(chroma.Operator, i+1, e)
			r.pop()
			return e - i, true
		}
		if s[i] == '(' {
			r.emit(chroma.Operator, i, i+1)
			r.push(rbFrame{kind: rbDefexpr})
			return 1, true
		}
		return r.root(i)
	case rbInIntp:
		switch s[i] {
		case '{':
			r.emit(chroma.LiteralStringInterpol, i, i+1)
			r.push(rbFrame{kind: rbInIntp})
			return 1, true
		case '}':
			r.emit(chroma.LiteralStringInterpol, i, i+1)
			r.pop()
			return 1, true
		}
		return r.root(i)
	case rbFuncname:
		return r.funcname(i), true
	case rbClassname:
		switch {
		case s[i] == '(':
			r.emit(chroma.Punctuation, i, i+1)
			r.push(rbFrame{kind: rbDefexpr})
			return 1, true
		case strings.HasPrefix(s[i:], "<<"):
			r.emit(chroma.Operator, i, i+2)
			r.pop()
			return 2, true
		case s[i] == '_' || s[i] >= 'A' && s[i] <= 'Z':
			e := wordEnd(s, i+1, bWord)
			r.emit(chroma.NameClass, i, e)
			r.pop()
			return e - i, true
		}
		r.pop()
		return 0, true
	case rbEndPart:
		// .+ with dot_all takes the rest of the text.
		r.emit(chroma.CommentPreproc, i, len(s))
		r.pop()
		return len(s) - i, true
	case rbMultilineRegex:
		if n, ok := r.intp(i); ok {
			return n, ok
		}
		t := chroma.LiteralStringRegex
		switch {
		case strings.HasPrefix(s[i:], `\\`), strings.HasPrefix(s[i:], `\/`):
			r.emit(t, i, i+2)
			return 2, true
		case s[i] == '\\' || s[i] == '#':
			r.emit(t, i, i+1)
			return 1, true
		case s[i] == '/':
			e := flagsEnd(s, i+1)
			r.emit(t, i, e)
			r.pop()
			return e - i, true
		}
		e := i
		for e < len(s) && s[e] != '\\' && s[e] != '/' && s[e] != '#' {
			e++
		}
		r.emit(t, i, e)
		return e - i, true
	case rbSimple:
		if n, ok := r.intpEscaped(i); ok {
			return n, ok
		}
		switch s[i] {
		case '\\', '#':
			r.emit(f.t, i, i+1)
			return 1, true
		case f.close:
			r.emit(f.t, i, i+1)
			r.pop()
			return 1, true
		}
		e := i
		for e < len(s) && s[e] != '\\' && s[e] != '#' && s[e] != f.close {
			e++
		}
		r.emit(f.t, i, e)
		return e - i, true
	case rbBracket:
		regex := f.t == chroma.LiteralStringRegex
		if s[i] == '\\' && i+1 < len(s) && (s[i+1] == '\\' || s[i+1] == f.open || s[i+1] == f.close) {
			r.emit(f.t, i, i+2)
			return 2, true
		}
		switch s[i] {
		case f.open:
			r.emit(f.t, i, i+1)
			r.push(f)
			return 1, true
		case f.close:
			e := i + 1
			if regex {
				e = flagsEnd(s, e)
			}
			r.emit(f.t, i, e)
			r.pop()
			return e - i, true
		}
		if regex {
			if n, ok := r.intp(i); ok {
				return n, ok
			}
		} else if f.intp {
			if n, ok := r.intpEscaped(i); ok {
				return n, ok
			}
		}
		if s[i] == '\\' || s[i] == '#' {
			r.emit(f.t, i, i+1)
			return 1, true
		}
		e := i
		for e < len(s) && s[e] != '\\' && s[e] != '#' && s[e] != f.open && s[e] != f.close {
			e++
		}
		r.emit(f.t, i, e)
		return e - i, true
	}
	return 0, false
}

// flagsEnd returns the end of [mixounse]* at i.
func flagsEnd(s string, i int) int {
	for i < len(s) && strings.IndexByte("mixounse", s[i]) >= 0 {
		i++
	}
	return i
}

// identEnd returns the end of [a-zA-Z_]\w* at i, or i.
func identEnd(s string, i int) int {
	if i < len(s) && isIdentStart(s[i]) {
		return wordEnd(s, i+1, bWord)
	}
	return i
}

// intp is the string-intp state.
func (r *rubyLex) intp(i int) (int, bool) {
	s := r.s
	if s[i] != '#' || i+1 >= len(s) {
		return 0, false
	}
	switch s[i+1] {
	case '{':
		r.emit(chroma.LiteralStringInterpol, i, i+2)
		r.push(rbFrame{kind: rbInIntp})
		return 2, true
	case '@':
		k := i + 2
		if k < len(s) && s[k] == '@' && identEnd(s, k+1) > k+1 {
			k++
		}
		if e := identEnd(s, k); e > k {
			r.emit(chroma.LiteralStringInterpol, i, e)
			return e - i, true
		}
	case '$':
		if e := identEnd(s, i+2); e > i+2 {
			r.emit(chroma.LiteralStringInterpol, i, e)
			return e - i, true
		}
	}
	return 0, false
}

// intpEscaped is the string-intp-escaped state.
func (r *rubyLex) intpEscaped(i int) (int, bool) {
	if n, ok := r.intp(i); ok {
		return n, ok
	}
	if e := rbEscape(r.s, i); e >= 0 {
		r.emit(chroma.LiteralStringEscape, i, e)
		return e - i, true
	}
	return 0, false
}

// rbEscape matches \\([\\abefnrstv#"\']|x[a-fA-F0-9]{1,2}|[0-7]{1,3}) at
// i, or returns -1.
func rbEscape(s string, i int) int {
	if s[i] != '\\' || i+1 >= len(s) {
		return -1
	}
	c := s[i+1]
	switch {
	case strings.IndexByte(`\abefnrstv#"'`, c) >= 0:
		return i + 2
	case c == 'x':
		k := i + 2
		for k < len(s) && k < i+4 && isHexRune(rune(s[k])) {
			k++
		}
		if k > i+2 {
			return k
		}
	case c >= '0' && c <= '7':
		k := i + 2
		for k < len(s) && k < i+4 && s[k] >= '0' && s[k] <= '7' {
			k++
		}
		return k
	}
	return -1
}

// funcname is the funcname state; it always matches.
func (r *rubyLex) funcname(i int) int {
	s := r.s
	if s[i] == '(' {
		r.emit(chroma.Punctuation, i, i+1)
		r.push(rbFrame{kind: rbDefexpr})
		return 1
	}
	r.pop()
	if c := identEnd(s, i); c > i && c < len(s) && s[c] == '.' {
		if e := rbMethodName(s, c+1); e >= 0 {
			r.emit(chroma.NameClass, i, c)
			r.emit(chroma.Operator, c, c+1)
			r.emit(chroma.NameFunction, c+1, e)
			return e - i
		}
	}
	if e := rbMethodName(s, i); e >= 0 {
		r.emit(chroma.NameFunction, i, e)
		return e - i
	}
	return 0
}

// rbMethodName matches funcname's last group at i, or returns -1.
func rbMethodName(s string, i int) int {
	if e := identEnd(s, i); e > i {
		if e < len(s) && (s[e] == '!' || s[e] == '?') {
			e++
		}
		return e
	}
	if i >= len(s) {
		return -1
	}
	at := func(k int, c byte) bool { return k < len(s) && s[k] == c }
	switch c := s[i]; c {
	case '*':
		if at(i+1, '*') {
			return i + 2
		}
		return i + 1
	case '-', '+':
		if at(i+1, '@') {
			return i + 2
		}
		return i + 1
	case '/', '%', '&', '|', '^', '`', '~':
		return i + 1
	case '[':
		if at(i+1, ']') {
			if at(i+2, '=') {
				return i + 3
			}
			return i + 2
		}
	case '<':
		if at(i+1, '<') {
			return i + 2
		}
		if at(i+1, '=') && at(i+2, '>') {
			return i + 3
		}
		if at(i+1, '>') {
			return i + 2
		}
	case '>':
		if at(i+1, '>') || at(i+1, '=') {
			return i + 2
		}
		return i + 1
	case '=':
		if at(i+1, '=') {
			if at(i+2, '=') {
				return i + 3
			}
			return i + 2
		}
	}
	return -1
}

// rbOps is the symbol and method operator alternation, in its order.
var rbOps = []string{"===", "[]=", "<=>", "**", "==", ">=", "+@", "<>", ">>", "<<", "-@", "[]", "~", "`", "^", "|",
	"&", "<", "%", "/", ">", "+", "-", "*"}

func rbOpAt(s string, i int) int {
	for _, o := range rbOps {
		if strings.HasPrefix(s[i:], o) {
			return i + len(o)
		}
	}
	return -1
}

// rbRegexAfter is the lookbehind of the rule that starts a regex after
// a line start, an operator or a word such as when or if.
func rbRegexAfter(s string, i int) bool {
	if atLineStart(s, i) || i > 0 && strings.IndexByte("=<>~!:", s[i-1]) >= 0 {
		return true
	}
	r, n := utf8.DecodeLastRuneInString(s[:i])
	if n == 0 || !isSpace(r) {
		return false
	}
	j := i - n
	for _, w := range []string{"when", "or", "and", "if", "elsif"} {
		if k := j - len(w); k > 0 && strings.HasSuffix(s[:j], w) {
			if s[k-1] == ';' {
				return true
			}
			if p, _ := utf8.DecodeLastRuneInString(s[:k]); isSpace(p) {
				return true
			}
		}
	}
	for _, w := range []string{".index", ".scan", ".sub", ".sub!", ".gsub", ".gsub!", ".match"} {
		if strings.HasSuffix(s[:j], w) {
			return true
		}
	}
	for _, w := range []string{"when", "index", "scan", "sub", "gsub", "sub!", "gsub!", "match", "if", "elsif"} {
		if strings.HasSuffix(s[:j], w) && atLineStart(s, j-len(w)) {
			return true
		}
	}
	return false
}

// rbDelimited matches ((?:\\D|(?!D).)*)D at i, where D is d, and returns
// the end of the closing D, or -1. The lexer has dot_all, so . takes a
// newline too. It finds the match the regex engine finds first: where the
// greedy walk meets no closing D, an escaped D may close it instead.
func rbDelimited(s string, i int, d string) int {
	esc := func(p int) int {
		if s[p] == '\\' && strings.HasPrefix(s[p+1:], d) {
			return p + 1 + len(d)
		}
		return -1
	}
	any := func(p int) int {
		if strings.HasPrefix(s[p:], d) {
			return -1
		}
		_, n := runeAt(s, p)
		return p + n
	}
	end := func(p int) int {
		if strings.HasPrefix(s[p:], d) {
			return p + len(d)
		}
		return -1
	}
	return starLoop(s, i, esc, any, end)
}

// starLoop finds the first match, in the regex engine's order, of a
// greedy loop (?:A|B)* followed by C at i, where a, b and c return the
// end of their match at a position or -1, and returns its end or -1.
func starLoop(s string, i int, a, b, c func(int) int) int {
	type frame struct{ p, next int }
	stack := []frame{{i, 0}}
	var failed map[int]bool
	for len(stack) > 0 {
		f := &stack[len(stack)-1]
		p := f.p
		if f.next == 0 && failed[p] {
			stack = stack[:len(stack)-1]
			continue
		}
		e := -1
		switch f.next {
		case 0:
			f.next = 1
			if p < len(s) {
				e = a(p)
			}
		case 1:
			f.next = 2
			if p < len(s) {
				e = b(p)
			}
		case 2:
			f.next = 3
			if p < len(s) {
				if e = c(p); e >= 0 {
					return e
				}
			}
			continue
		default:
			if failed == nil {
				failed = map[int]bool{}
			}
			failed[p] = true
			stack = stack[:len(stack)-1]
			continue
		}
		if e >= 0 {
			stack = append(stack, frame{e, 0})
		}
	}
	return -1
}

// root is the root state, which defexpr and in-intp include.
func (r *rubyLex) root(i int) (int, bool) {
	s := r.s
	emit := r.emit
	ch := s[i]
	if i == 0 && strings.HasPrefix(s, "#!") && len(s) > 2 {
		// \A#!.+?$ with dot_all: one rune at least, then the first $.
		_, n := runeAt(s, 2)
		e := lineEnd(s, 2+n)
		emit(chroma.CommentHashbang, 0, e)
		return e, true
	}
	if ch == '#' {
		e := lineEnd(s, i)
		emit(chroma.CommentSingle, i, e)
		return e - i, true
	}
	if strings.HasPrefix(s[i:], "=begin") {
		if sp, n := runeAt(s, i+6); n > 0 && isSpace(sp) {
			if k := strings.Index(s[i+6+n:], "\n=end"); k >= 0 {
				e := lineEnd(s, i+6+n+k+5)
				emit(chroma.CommentMultiline, i, e)
				return e - i, true
			}
		}
	}
	we := identEnd(s, i)
	w := s[i:we]
	bAfter := func(e int) bool { return wordBefore(s, e) != wordAt(s, e) }
	if strings.HasPrefix(s[i:], "defined?") && bAfter(i+8) {
		emit(chroma.Keyword, i, i+8)
		return 8, true
	}
	if rbKeywords[w] {
		emit(chroma.Keyword, i, we)
		return we - i, true
	}
	if strings.HasPrefix(s[i:], "module") {
		if k := spaceEnd(s, i+6); k > i+6 {
			if e := identEnd(s, k); e > k {
				for strings.HasPrefix(s[e:], "::") {
					f := identEnd(s, e+2)
					if f == e+2 {
						break
					}
					e = f
				}
				emit(chroma.Keyword, i, i+6)
				emit(chroma.Text, i+6, k)
				emit(chroma.NameNamespace, k, e)
				return e - i, true
			}
		}
	}
	if strings.HasPrefix(s[i:], "def") {
		if k := spaceEnd(s, i+3); k > i+3 {
			emit(chroma.Keyword, i, i+3)
			emit(chroma.Text, i+3, k)
			r.push(rbFrame{kind: rbFuncname})
			return k - i, true
		}
		if i+3 < len(s) && strings.IndexByte("*%&^`~+,-./[<>=", s[i+3]) >= 0 {
			emit(chroma.Keyword, i, i+3)
			r.push(rbFrame{kind: rbFuncname})
			return 3, true
		}
	}
	if strings.HasPrefix(s[i:], "class") {
		if k := spaceEnd(s, i+5); k > i+5 {
			emit(chroma.Keyword, i, i+5)
			emit(chroma.Text, i+5, k)
			r.push(rbFrame{kind: rbClassname})
			return k - i, true
		}
	}
	switch {
	case rbPseudo[w]:
		emit(chroma.KeywordPseudo, i, we)
		return we - i, true
	case w == "not" || w == "and" || w == "or":
		emit(chroma.OperatorWord, i, we)
		return we - i, true
	}
	if we > i && we < len(s) {
		// (...)\? and (...)!: a mark can follow only the whole word.
		if s[we] == '?' && rbBuiltinsQ[w] {
			emit(chroma.NameBuiltin, i, we+1)
			return we + 1 - i, true
		}
		if s[we] == '!' {
			switch w {
			case "chomp", "chop", "exit", "gsub", "sub":
				emit(chroma.NameBuiltin, i, we+1)
				return we + 1 - i, true
			}
		}
	}
	if i == 0 || s[i-1] != '.' {
		if strings.HasPrefix(s[i:], "const_defined?") && bAfter(i+14) {
			emit(chroma.NameBuiltin, i, i+14)
			return 14, true
		}
		if rbBuiltins[w] {
			emit(chroma.NameBuiltin, i, we)
			return we - i, true
		}
	}
	if w == "__FILE__" || w == "__LINE__" {
		emit(chroma.NameBuiltinPseudo, i, we)
		return we - i, true
	}
	if ch == '<' {
		if e := rbHeredoc(s, i); e >= 0 {
			emit(chroma.LiteralString, i, e)
			return e - i, true
		}
	}
	if strings.HasPrefix(s[i:], "__END__") {
		emit(chroma.CommentPreproc, i, i+7)
		r.push(rbFrame{kind: rbEndPart})
		return 7, true
	}
	regex := func(k int) (int, bool) {
		emit(chroma.Text, i, k)
		emit(chroma.LiteralStringRegex, k, k+1)
		r.push(rbFrame{kind: rbMultilineRegex})
		return k + 1 - i, true
	}
	if rbRegexAfter(s, i) {
		if k := spaceEnd(s, i); k < len(s) && s[k] == '/' {
			return regex(k)
		}
	}
	if ch == '/' && i > 0 && strings.IndexByte("(,[", s[i-1]) >= 0 {
		return regex(i)
	}
	if k := spaceEnd(s, i); k > i && k < len(s) && s[k] == '/' {
		if nr, n := runeAt(s, k+1); n == 0 || !isSpace(nr) && nr != '=' {
			return regex(k)
		}
	}
	if t, e := rbNumber(s, i); e >= 0 {
		emit(t, i, e)
		k := spaceEnd(s, e)
		emit(chroma.Text, e, k)
		if k < len(s) && (s[k] == '/' || s[k] == '?') {
			emit(chroma.Operator, k, k+1)
			k++
		}
		return k - i, true
	}
	switch ch {
	case '@':
		k := i + 1
		t := chroma.NameVariableInstance
		if k < len(s) && s[k] == '@' {
			k++
			t = chroma.NameVariableClass
		}
		if e := identEnd(s, k); e > k {
			emit(t, i, e)
			return e - i, true
		}
		if t == chroma.NameVariableClass {
			// @@ with no name: try @ alone, which needs a name too.
			break
		}
	case '$':
		if e := wordEnd(s, i+1, bWord); e > i+1 {
			emit(chroma.NameVariableGlobal, i, e)
			return e - i, true
		}
		if i+1 < len(s) && strings.IndexByte("!@&`'+~=/\\,;.<>_*$?:\"^-", s[i+1]) >= 0 {
			emit(chroma.NameVariableGlobal, i, i+2)
			return 2, true
		}
	case ':':
		if strings.HasPrefix(s[i:], "::") {
			emit(chroma.Operator, i, i+2)
			return 2, true
		}
	}
	if n, ok := r.strings(i); ok {
		return n, ok
	}
	if ch == '?' {
		if e := rbChar(s, i); e >= 0 {
			emit(chroma.LiteralStringChar, i, e)
			return e - i, true
		}
	}
	if ch >= 'A' && ch <= 'Z' {
		if e := wordEnd(s, i+1, bWord); e > i+1 {
			emit(chroma.NameConstant, i, e)
			return e - i, true
		}
	}
	if ch == '.' || strings.HasPrefix(s[i:], "::") {
		k := i + 1
		if ch == ':' {
			k = i + 2
		}
		if e := rbOpAt(s, k); e >= 0 {
			emit(chroma.Operator, i, k)
			emit(chroma.NameOperator, k, e)
			return e - i, true
		}
		e := identEnd(s, k)
		if e > k {
			if e < len(s) && (s[e] == '!' || s[e] == '?') {
				e++
			}
		} else if k < len(s) && strings.IndexByte("*%&^`~+-/[<>=", s[k]) >= 0 {
			e = k + 1
		}
		if e > k {
			emit(chroma.Operator, i, k)
			emit(chroma.Name, k, e)
			return e - i, true
		}
	}
	if we > i {
		e := we
		if e < len(s) && (s[e] == '!' || s[e] == '?') {
			e++
		}
		emit(chroma.Name, i, e)
		return e - i, true
	}
	if e := rbOperator(s, i); e > i {
		emit(chroma.Operator, i, e)
		return e - i, true
	}
	if strings.IndexByte("-+/*%=<>&!^|~", ch) >= 0 {
		e := i + 1
		if e < len(s) && s[e] == '=' {
			e++
		}
		emit(chroma.Operator, i, e)
		return e - i, true
	}
	if strings.IndexByte("(){};,/?:\\", ch) >= 0 {
		emit(chroma.Punctuation, i, i+1)
		return 1, true
	}
	if e := spaceEnd(s, i); e > i {
		emit(chroma.Text, i, e)
		return e - i, true
	}
	return 0, false
}

// rbOperator matches (\[|\]|\*\*|<<?|>>?|>=|<=|<=>|=~|={3}|!~|&&?|\|\||
// \.{1,3}) at i, taking the first alternative that fits, or returns i.
func rbOperator(s string, i int) int {
	two := func(c byte) int {
		if i+1 < len(s) && s[i+1] == c {
			return i + 2
		}
		return i + 1
	}
	switch s[i] {
	case '[', ']':
		return i + 1
	case '*':
		if strings.HasPrefix(s[i:], "**") {
			return i + 2
		}
	case '<':
		return two('<')
	case '>':
		return two('>')
	case '=':
		if strings.HasPrefix(s[i:], "=~") {
			return i + 2
		}
		if strings.HasPrefix(s[i:], "===") {
			return i + 3
		}
	case '!':
		if strings.HasPrefix(s[i:], "!~") {
			return i + 2
		}
	case '&':
		return two('&')
	case '|':
		if strings.HasPrefix(s[i:], "||") {
			return i + 2
		}
	case '.':
		e := i + 1
		for e < len(s) && e < i+3 && s[e] == '.' {
			e++
		}
		return e
	}
	return i
}

// rbHeredoc matches the two heredoc rules at i, the start of <<, or
// returns -1.
func rbHeredoc(s string, i int) int {
	if !strings.HasPrefix(s[i:], "<<") {
		return -1
	}
	k := i + 2
	if k < len(s) && s[k] == '-' {
		k++
	}
	toEOL := func(p int) int {
		if n := strings.IndexByte(s[p:], '\n'); n >= 0 {
			return p + n + 1
		}
		return -1
	}
	if !wordBefore(s, i) {
		q := byte(0)
		p := k
		if p < len(s) && (s[p] == '"' || s[p] == '`' || s[p] == '\'') {
			q = s[p]
			p++
		}
		if e := identEnd(s, p); e > p {
			if q == 0 {
				return toEOL(e)
			}
			if e < len(s) && s[e] == q {
				return toEOL(e + 1)
			}
		}
	}
	if k+1 < len(s) && (s[k] == '"' || s[k] == '\'') && s[k+1] == s[k] {
		return toEOL(k + 2)
	}
	return -1
}

// rbNumber matches the four number rules' first group at i, or returns -1.
func rbNumber(s string, i int) (chroma.TokenType, int) {
	runs := func(k int, ok func(rune) bool) int { // x+(?:_x+)*, or k
		e := wordEnd(s, k, ok)
		if e == k {
			return k
		}
		for e+1 < len(s) && s[e] == '_' {
			f := wordEnd(s, e+1, ok)
			if f == e+1 {
				break
			}
			e = f
		}
		return e
	}
	if s[i] == '0' && i+1 < len(s) {
		k := i + 1
		if s[k] == '_' {
			k++
		}
		if e := runs(k, isOctRune); e > k {
			return chroma.LiteralNumberOct, e
		}
		switch s[i+1] {
		case 'x':
			if e := runs(i+2, isHexRune); e > i+2 {
				return chroma.LiteralNumberHex, e
			}
		case 'b':
			if e := runs(i+2, isBinRune); e > i+2 {
				return chroma.LiteralNumberBin, e
			}
		}
	}
	e := digitsEnd(s, i)
	if e == i {
		return chroma.None, -1
	}
	for e+1 < len(s) && (s[e] == '_' || s[e] == 'e') {
		f := digitsEnd(s, e+1)
		if f == e+1 {
			break
		}
		e = f
	}
	return chroma.LiteralNumberInteger, e
}

// rbChar matches \?(\\[MC]-)*(\\(...)|\S)(?!\w) at i, or returns -1.
func rbChar(s string, i int) int {
	var starts []int
	p := i + 1
	starts = append(starts, p)
	for p+2 < len(s) && s[p] == '\\' && (s[p+1] == 'M' || s[p+1] == 'C') && s[p+2] == '-' {
		p += 3
		starts = append(starts, p)
	}
	for k := len(starts) - 1; k >= 0; k-- {
		p := starts[k]
		if p >= len(s) {
			continue
		}
		var ends []int
		if s[p] == '\\' && p+1 < len(s) {
			c := s[p+1]
			switch {
			case strings.IndexByte(`\abefnrstv#"'`, c) >= 0:
				ends = append(ends, p+2)
			case c == 'x':
				if p+3 < len(s) && isHexRune(rune(s[p+2])) && isHexRune(rune(s[p+3])) {
					ends = append(ends, p+4)
				}
				if p+2 < len(s) && isHexRune(rune(s[p+2])) {
					ends = append(ends, p+3)
				}
			case c >= '0' && c <= '7':
				n := 1
				for n < 3 && p+1+n < len(s) && s[p+1+n] >= '0' && s[p+1+n] <= '7' {
					n++
				}
				for ; n >= 1; n-- {
					ends = append(ends, p+1+n)
				}
			}
		}
		if r, n := runeAt(s, p); !isSpace(r) {
			ends = append(ends, p+n)
		}
		for _, e := range ends {
			if !wordAt(s, e) {
				return e
			}
		}
	}
	return -1
}

// strings is the strings state, which root includes.
func (r *rubyLex) strings(i int) (int, bool) {
	s := r.s
	emit := r.emit
	ch := s[i]
	at := func(k int, c byte) bool { return k < len(s) && s[k] == c }
	if ch == ':' {
		k := i + 1
		for n := 0; n < 2 && at(k, '@'); n++ {
			k++
		}
		if e := identEnd(s, k); e > k {
			if e < len(s) && (s[e] == '!' || s[e] == '?') {
				e++
			}
			emit(chroma.LiteralStringSymbol, i, e)
			return e - i, true
		}
		k = i + 1
		for n := 0; n < 2 && at(k, '@'); n++ {
			k++
		}
		if e := rbOpAt(s, k); e >= 0 {
			emit(chroma.LiteralStringSymbol, i, e)
			return e - i, true
		}
		if at(i+1, '\'') {
			if e := tsString(s, i+1); e >= 0 {
				emit(chroma.LiteralStringSymbol, i, e)
				return e - i, true
			}
		}
	}
	if ch == '\'' {
		if e := tsString(s, i); e >= 0 {
			emit(chroma.LiteralStringSingle, i, e)
			return e - i, true
		}
	}
	if ch == ':' && at(i+1, '"') {
		emit(chroma.LiteralStringSymbol, i, i+2)
		r.push(rbFrame{kind: rbSimple, close: '"', t: chroma.LiteralStringSymbol})
		return 2, true
	}
	if e := identEnd(s, i); e > i && at(e, ':') && !at(e+1, ':') {
		emit(chroma.LiteralStringSymbol, i, e)
		emit(chroma.Punctuation, e, e+1)
		return e + 1 - i, true
	}
	switch {
	case ch == '"':
		emit(chroma.LiteralStringDouble, i, i+1)
		r.push(rbFrame{kind: rbSimple, close: '"', t: chroma.LiteralStringDouble})
		return 1, true
	case ch == '`' && (i == 0 || s[i-1] != '.'):
		emit(chroma.LiteralStringBacktick, i, i+1)
		r.push(rbFrame{kind: rbSimple, close: '`', t: chroma.LiteralStringBacktick})
		return 1, true
	case ch != '%':
		return r.spacePercent(i)
	}
	// %[QWx]?, %[qsw] and %r with a bracket.
	k := i + 1
	mode := byte(0)
	if k < len(s) && strings.IndexByte("QWxqswr", s[k]) >= 0 {
		mode = s[k]
		k++
	}
	if k < len(s) {
		var open, close byte
		switch s[k] {
		case '{':
			open, close = '{', '}'
		case '[':
			open, close = '[', ']'
		case '(':
			open, close = '(', ')'
		case '<':
			open, close = '<', '>'
		}
		if open != 0 {
			f := rbFrame{kind: rbBracket, open: open, close: close, t: chroma.LiteralStringOther}
			switch mode {
			case 0, 'Q', 'W', 'x':
				f.intp = true
			case 'r':
				f.t = chroma.LiteralStringRegex
			}
			emit(f.t, i, k+1)
			r.push(f)
			return k + 1 - i, true
		}
	}
	// %r, %[qsw] and %[QWx] with any other delimiter, [\W_].
	if mode != 0 && k < len(s) {
		d, n := runeAt(s, k)
		if d == '_' || !bWord(d) {
			if e := rbDelimited(s, k+n, s[k:k+n]); e >= 0 {
				t := chroma.LiteralString
				switch mode {
				case 'r':
					e = flagsEnd(s, e)
				case 'q', 's', 'w':
					t = chroma.LiteralStringOther
				}
				emit(t, i, e)
				return e - i, true
			}
		}
	}
	if n, ok := r.spacePercent(i); ok {
		return n, ok
	}
	if d, n := runeAt(s, i+1); n > 0 && !isSpace(d) && !(d < utf8.RuneSelf && (isIdentStart(byte(d)) && d != '_' || isDigit(byte(d)))) {
		if e := rbDelimited(s, i+1+n, s[i+1:i+1+n]); e >= 0 {
			emit(chroma.LiteralString, i, e)
			return e - i, true
		}
	}
	return 0, false
}

// spacePercent matches the two rules for % with a space or tab as its
// delimiter: after an operator, or at the start of a line.
func (r *rubyLex) spacePercent(i int) (int, bool) {
	s := r.s
	if !(i > 0 && strings.IndexByte("-+/*%=<>&!^|~,(", s[i-1]) >= 0) && !atLineStart(s, i) {
		return 0, false
	}
	k := spaceEnd(s, i)
	if k+1 >= len(s) || s[k] != '%' || s[k+1] != ' ' && s[k+1] != '\t' {
		return 0, false
	}
	e := rbDelimited(s, k+2, s[k+1:k+2])
	if e < 0 {
		return 0, false
	}
	r.emit(chroma.Text, i, k)
	r.emit(chroma.LiteralStringOther, k, e)
	return e - i, true
}
