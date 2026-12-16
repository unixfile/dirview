package dirview

import (
	"strings"

	"github.com/alecthomas/chroma/v2"
)

// javaTokens lexes Java as chroma's Java lexer does. Its rules live in
// chroma's lexers/embedded/java.xml; this follows them state by state,
// quirks included: a word before a parenthesis is a method only when a
// word and a space come before it, and the words before a method's name
// are lexed again on their own. Chroma's regex engine reads [^\W\d] as
// \w, so a digit starts a name: 0 and 1.5 are names, and the number rules
// never match.
func javaTokens(code string) []chroma.Token {
	j := &javaLex{lex: newLex(code)}
	j.run(code, 0, len(code))
	return j.tokens()
}

type javaLex struct{ lex }

type javaState uint8

const (
	jvRoot javaState = iota
	jvClass
	jvVar
	jvImport
	jvMultiline
	jvString
)

var (
	jvKeywords = setOf("assert", "break", "case", "catch", "continue", "default", "do", "else", "finally", "for",
		"if", "goto", "instanceof", "new", "return", "switch", "this", "throw", "try", "while")
	jvDeclarations = setOf("abstract", "const", "enum", "exports", "extends", "final", "implements", "native",
		"open", "opens", "permits", "private", "protected", "provides", "public", "requires", "sealed", "static",
		"strictfp", "super", "synchronized", "throws", "to", "transient", "transitive", "uses", "volatile", "with",
		"yield")
	jvTypes     = setOf("boolean", "byte", "char", "double", "float", "int", "long", "short", "void")
	jvModifiers = []string{"public", "private", "protected", "static", "strictfp"}
)

// isJavaStart is (?:[^\W\d]|\$), which chroma's regex engine reads as
// [\w$]: a digit is no exception.
func isJavaStart(r rune) bool { return r == '$' || bWord(r) }

// isJavaIdent is [\w$].
func isJavaIdent(r rune) bool { return r == '$' || bWord(r) }

// isJavaHeadRune is [\w.\[\]$<>?], the rest of a word before a method.
func isJavaHeadRune(r rune) bool { return bWord(r) || strings.ContainsRune(".[]$<>?", r) }

// javaIdent returns the end of ([^\W\d]|\$)[\w$]* at i, or i.
func javaIdent(s string, i int) int {
	if r, n := runeAt(s, i); n > 0 && isJavaStart(r) {
		return wordEnd(s, i+n, isJavaIdent)
	}
	return i
}

// run lexes s, which sits at base in the source, from the root state, as
// chroma does a text or a usingself group: ^ sees s alone.
func (j *javaLex) run(s string, base, end int) {
	stack := []javaState{jvRoot}
	for i := 0; i < end; {
		top := stack[len(stack)-1]
		n, ok := 0, false
		switch top {
		case jvRoot:
			n, ok = j.root(s, base, i, &stack)
		case jvClass:
			if e := spaceEnd(s, i); e > i {
				j.emit(chroma.Text, base+i, base+e)
				n, ok = e-i, true
			} else if e := javaIdent(s, i); e > i {
				j.emit(chroma.NameClass, base+i, base+e)
				stack = stack[:len(stack)-1]
				n, ok = e-i, true
			}
		case jvVar:
			if e := javaIdent(s, i); e > i {
				j.emit(chroma.Name, base+i, base+e)
				stack = stack[:len(stack)-1]
				n, ok = e-i, true
			}
		case jvImport:
			if e := wordEnd(s, i, func(r rune) bool { return bWord(r) || r == '.' }); e > i {
				if e < len(s) && s[e] == '*' {
					e++
				}
				j.emit(chroma.NameNamespace, base+i, base+e)
				stack = stack[:len(stack)-1]
				n, ok = e-i, true
			}
		case jvMultiline, jvString:
			if top == jvMultiline && strings.HasPrefix(s[i:], `"""`) {
				j.emit(chroma.LiteralString, base+i, base+i+3)
				stack = stack[:len(stack)-1]
				n, ok = 3, true
				break
			}
			switch s[i] {
			case '"':
				j.emit(chroma.LiteralString, base+i, base+i+1)
				if top == jvString {
					stack = stack[:len(stack)-1]
				}
				n = 1
			case '\\':
				n = 1
				if i+1 < len(s) && (s[i+1] == '\\' || s[i+1] == '"') {
					n = 2
				}
				j.emit(chroma.LiteralString, base+i, base+i+n)
			default:
				e := i
				for e < len(s) && s[e] != '\\' && s[e] != '"' {
					e++
				}
				j.emit(chroma.LiteralString, base+i, base+e)
				n = e - i
			}
			ok = true
		}
		if !ok {
			if s[i] == '\n' && top != jvRoot {
				stack = stack[:1]
				continue
			}
			_, n = runeAt(s, i)
			j.emit(chroma.Error, base+i, base+i+n)
		}
		i += n
	}
}

// record matches (^\s*)((?:(?:public|private|protected|static|strictfp)
// (?:\s+))*)(record)\b at i, and returns the ends of the first two
// groups and of the match, or -1.
func javaRecord(s string, i int) (int, int, int) {
	if !atLineStart(s, i) {
		return -1, -1, -1
	}
	a := spaceEnd(s, i)
	p := a
	for again := true; again; {
		again = false
		for _, m := range jvModifiers {
			if strings.HasPrefix(s[p:], m) {
				if w := spaceEnd(s, p+len(m)); w > p+len(m) {
					p, again = w, true
				}
				break
			}
		}
	}
	if strings.HasPrefix(s[p:], "record") && !wordAt(s, p+6) {
		return a, p, p + 6
	}
	return -1, -1, -1
}

// javaMethodHead matches ((?:(?:[^\W\d]|\$)[\w.\[\]$<>?]*\s+)+?)
// ((?:[^\W\d]|\$)[\w$]*)(\s*)(\() at i. Each repetition of the first
// group is a word and the space after it, with no choice in where it
// ends, so the lazy group tries one word more each time. It returns the
// name's start and end and the parenthesis, or -1.
func javaMethodHead(s string, i int) (int, int, int) {
	p := i
	for {
		if p > i {
			if e := javaIdent(s, p); e > p {
				if k := spaceEnd(s, e); k < len(s) && s[k] == '(' {
					return p, e, k
				}
			}
		}
		r, n := runeAt(s, p)
		if n == 0 || !isJavaStart(r) {
			return -1, -1, -1
		}
		t := wordEnd(s, p+n, isJavaHeadRune)
		w := spaceEnd(s, t)
		if w == t {
			return -1, -1, -1
		}
		p = w
	}
}

// root is the Java lexer's root state.
func (j *javaLex) root(s string, base, i int, stack *[]javaState) (int, bool) {
	emit := func(t chroma.TokenType, from, to int) { j.emit(t, base+from, base+to) }
	push := func(st javaState) { *stack = append(*stack, st) }
	ch := s[i]
	if a, p, e := javaRecord(s, i); e >= 0 {
		emit(chroma.TextWhitespace, i, a)
		j.run(s[a:p], base+a, p-a)
		emit(chroma.KeywordDeclaration, p, e)
		push(jvClass)
		return e - i, true
	}
	if e := wordEnd(s, i, func(r rune) bool { return r != '\n' && isSpace(r) }); e > i {
		emit(chroma.TextWhitespace, i, e)
		return e - i, true
	}
	if strings.HasPrefix(s[i:], "//") {
		if k := strings.IndexByte(s[i:], '\n'); k >= 0 {
			emit(chroma.CommentSingle, i, i+k)
			emit(chroma.TextWhitespace, i+k, i+k+1)
			return k + 1, true
		}
	}
	if strings.HasPrefix(s[i:], "/*") {
		if k := strings.Index(s[i+2:], "*/"); k >= 0 {
			emit(chroma.CommentMultiline, i, i+2+k+2)
			return k + 4, true
		}
	}
	var w string
	we := i
	if isIdentStart(ch) {
		we = bWordEnd(s, i+1)
		w = s[i:we]
	}
	if jvKeywords.has(w) {
		emit(chroma.Keyword, i, we)
		return we - i, true
	}
	if p, e, k := javaMethodHead(s, i); p >= 0 {
		j.run(s[i:p], base+i, p-i)
		emit(chroma.NameFunction, p, e)
		emit(chroma.TextWhitespace, e, k)
		emit(chroma.Punctuation, k, k+1)
		return k + 1 - i, true
	}
	if ch == '@' {
		if r, n := runeAt(s, i+1); n > 0 && isJavaStart(r) && r != '$' {
			e := wordEnd(s, i+1+n, func(r rune) bool { return bWord(r) || r == '.' })
			emit(chroma.NameDecorator, i, e)
			return e - i, true
		}
	}
	if strings.HasPrefix(s[i:], "non-sealed") && !wordAt(s, i+10) {
		emit(chroma.KeywordDeclaration, i, i+10)
		return 10, true
	}
	switch {
	case jvDeclarations.has(w):
		emit(chroma.KeywordDeclaration, i, we)
		return we - i, true
	case jvTypes.has(w):
		emit(chroma.KeywordType, i, we)
		return we - i, true
	}
	if strings.HasPrefix(s[i:], "package") {
		if k := spaceEnd(s, i+7); k > i+7 {
			emit(chroma.KeywordNamespace, i, i+7)
			emit(chroma.TextWhitespace, i+7, k)
			push(jvImport)
			return k - i, true
		}
	}
	switch w {
	case "true", "false", "null":
		emit(chroma.KeywordConstant, i, we)
		return we - i, true
	case "class", "interface", "module":
		emit(chroma.KeywordDeclaration, i, we)
		push(jvClass)
		return we - i, true
	}
	if strings.HasPrefix(s[i:], "var") {
		if k := spaceEnd(s, i+3); k > i+3 {
			emit(chroma.KeywordDeclaration, i, i+3)
			emit(chroma.TextWhitespace, i+3, k)
			push(jvVar)
			return k - i, true
		}
	}
	if strings.HasPrefix(s[i:], "import") {
		g := i + 6
		if k := spaceEnd(s, g); k > g {
			for _, m := range []string{"static", "module"} {
				if strings.HasPrefix(s[k:], m) && spaceEnd(s, k+len(m)) > k+len(m) {
					g = k + len(m)
					break
				}
			}
			k = spaceEnd(s, g)
			emit(chroma.KeywordNamespace, i, g)
			emit(chroma.TextWhitespace, g, k)
			push(jvImport)
			return k - i, true
		}
	}
	if strings.HasPrefix(s[i:], "\"\"\"\n") {
		emit(chroma.LiteralString, i, i+4)
		push(jvMultiline)
		return 4, true
	}
	if ch == '"' {
		emit(chroma.LiteralString, i, i+1)
		push(jvString)
		return 1, true
	}
	if ch == '\'' {
		if e := javaChar(s, i); e >= 0 {
			emit(chroma.LiteralStringChar, i, e)
			return e - i, true
		}
	}
	if ch == '.' {
		if e := javaIdent(s, i+1); e > i+1 {
			emit(chroma.Punctuation, i, i+1)
			emit(chroma.NameAttribute, i+1, e)
			return e - i, true
		}
	}
	if atLineStart(s, i) {
		a := spaceEnd(s, i)
		if strings.HasPrefix(s[a:], "default:") {
			emit(chroma.TextWhitespace, i, a)
			emit(chroma.Keyword, a, a+7)
			emit(chroma.Punctuation, a+7, a+8)
			return a + 8 - i, true
		}
		if e := javaIdent(s, a); e > a && e < len(s) && s[e] == ':' {
			emit(chroma.TextWhitespace, i, a)
			emit(chroma.NameLabel, a, e)
			emit(chroma.Punctuation, e, e+1)
			return e + 1 - i, true
		}
	}
	if e := javaIdent(s, i); e > i {
		emit(chroma.Name, i, e)
		return e - i, true
	}
	switch {
	case strings.IndexByte("~^*!%&[]<>|+=/?-", ch) >= 0:
		emit(chroma.Operator, i, i+1)
		return 1, true
	case strings.IndexByte("{}();:.,", ch) >= 0:
		emit(chroma.Punctuation, i, i+1)
		return 1, true
	case ch == '\n':
		emit(chroma.TextWhitespace, i, i+1)
		return 1, true
	}
	return 0, false
}

// javaChar matches '\\.'|'[^\\]'|'\\u[0-9a-fA-F]{4}' at i, where . takes
// any rune, or returns -1.
func javaChar(s string, i int) int {
	closes := func(k int) int {
		if k < len(s) && s[k] == '\'' {
			return k + 1
		}
		return -1
	}
	if i+1 >= len(s) {
		return -1
	}
	if s[i+1] == '\\' {
		if _, n := runeAt(s, i+2); n > 0 {
			if e := closes(i + 2 + n); e >= 0 {
				return e
			}
		}
		if s[i+2:] != "" && s[i+2] == 'u' && i+7 <= len(s) {
			for k := i + 3; k < i+7; k++ {
				if !isHexRune(rune(s[k])) {
					return -1
				}
			}
			return closes(i + 7)
		}
		return -1
	}
	_, n := runeAt(s, i+1)
	return closes(i + 1 + n)
}
