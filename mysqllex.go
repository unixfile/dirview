package dirview

import (
	"strings"

	"github.com/alecthomas/chroma/v2"
)

// mysqlTokens lexes SQL as chroma's MySQL lexer does, which chroma picks
// for *.sql files. Its rules live in chroma's lexers/embedded/mysql.xml,
// case-insensitive; this follows them state by state, quirks included:
// an @ is always an operator, a float needs an exponent, true, false and
// null match at the start of any word, and a backslash does not escape a
// quote.
func mysqlTokens(code string) []chroma.Token {
	l := newLex(code)
	m := &l
	s := code
	// depth counts open comments; quote is the open string's quote.
	depth, quote := 0, byte(0)
	for i := 0; i < len(s); {
		e := -1
		switch {
		case quote != 0:
			t := chroma.LiteralStringSingle
			if quote == '"' {
				t = chroma.LiteralStringDouble
			}
			switch {
			case s[i] != quote:
				e = i + strings.IndexByte(s[i:]+string(quote), quote)
			case i+1 < len(s) && s[i+1] == quote:
				e = i + 2
			default:
				e = i + 1
				quote = 0
			}
			m.emit(t, i, e)
		case depth > 0:
			switch {
			case strings.HasPrefix(s[i:], "/*"):
				e = i + 2
				depth++
			case strings.HasPrefix(s[i:], "*/"):
				e = i + 2
				depth--
			case s[i] == '/' || s[i] == '*':
				e = i + 1
			default:
				e = i + 1
				for e < len(s) && s[e] != '/' && s[e] != '*' {
					e++
				}
			}
			m.emit(chroma.CommentMultiline, i, e)
		default:
			e = mysqlRootStep(m, s, i, &depth, &quote)
		}
		if e < 0 {
			_, n := runeAt(s, i)
			m.emit(chroma.Error, i, i+n)
			e = i + n
		}
		i = e
	}
	return m.tokens()
}

// mysqlLetter is [a-z] under IgnoreCase.
func mysqlLetter(r rune) bool { r = foldRune(r); return r >= 'a' && r <= 'z' }

// mysqlWordAt returns the end of the word at i and the word folded to
// lower case, or "" if a rune in it has no ASCII fold.
func mysqlWordAt(s string, i int) (int, string) {
	e := wordEnd(s, i, bWord)
	var b strings.Builder
	for k := i; k < e; {
		r, n := runeAt(s, k)
		r = foldRune(r)
		if r >= 0x80 {
			return e, ""
		}
		b.WriteByte(byte(r))
		k += n
	}
	return e, b.String()
}

func mysqlRootStep(m *lex, s string, i int, depth *int, quote *byte) int {
	if e := spaceEnd(s, i); e > i {
		m.emit(chroma.TextWhitespace, i, e)
		return e
	}
	ch := s[i]
	if ch == '#' || strings.HasPrefix(s[i:], "--") {
		e := lineEnd(s, i)
		if e < len(s) {
			e++
		}
		m.emit(chroma.CommentSingle, i, e)
		return e
	}
	if strings.HasPrefix(s[i:], "/*") {
		m.emit(chroma.CommentMultiline, i, i+2)
		*depth = 1
		return i + 2
	}
	if e := asciiDigitsEnd(s, i); e > i {
		m.emit(chroma.LiteralNumberInteger, i, e)
		return e
	}
	if ch == '.' {
		// [0-9]*\.[0-9]+(e[+-][0-9]+), at a dot since digits went above
		if f := asciiDigitsEnd(s, i+1); f > i+1 && f+1 < len(s) && foldRune(rune(s[f])) == 'e' && (s[f+1] == '+' || s[f+1] == '-') {
			if x := asciiDigitsEnd(s, f+2); x > f+2 {
				m.emit(chroma.LiteralNumberFloat, i, x)
				return x
			}
		}
	}
	// ((?:_[a-z0-9]+)?)(['"])
	k := i
	if ch == '_' {
		a := wordEnd(s, i+1, func(r rune) bool { return mysqlLetter(r) || r >= '0' && r <= '9' })
		if a > i+1 && a < len(s) && (s[a] == '\'' || s[a] == '"') {
			k = a
		}
	}
	if s[k] == '\'' || s[k] == '"' {
		m.emit(chroma.LiteralStringAffix, i, k)
		if s[k] == '\'' {
			m.emit(chroma.LiteralStringSingle, k, k+1)
		} else {
			m.emit(chroma.LiteralStringDouble, k, k+1)
		}
		*quote = s[k]
		return k + 1
	}
	if strings.IndexByte("+*/<>=~!@#%^&|`?-", ch) >= 0 {
		m.emit(chroma.Operator, i, i+1)
		return i + 1
	}
	if !wordBefore(s, i) {
		if we, w := mysqlWordAt(s, i); w != "" {
			if mysqlTypes[w] {
				g := spaceEnd(s, we)
				m.emit(chroma.KeywordType, i, we)
				m.emit(chroma.TextWhitespace, we, g)
				if g < len(s) && s[g] == '(' {
					m.emit(chroma.Punctuation, g, g+1)
					g++
				}
				return g
			}
			if mysqlKeywords[w] {
				m.emit(chroma.Keyword, i, we)
				return we
			}
			switch w {
			case "auto_increment", "engine", "charset", "tables":
				m.emit(chroma.KeywordPseudo, i, we)
				return we
			}
		}
	}
	for _, w := range []string{"true", "false", "null"} {
		if e := foldEnd(s, i, w); e >= 0 {
			m.emit(chroma.NameConstant, i, e)
			return e
		}
	}
	if r, _ := runeAt(s, i); r == '_' || mysqlLetter(r) {
		e := wordEnd(s, i, isWord)
		if g := spaceEnd(s, e); g < len(s) && s[g] == '(' {
			m.emit(chroma.NameFunction, i, e)
			m.emit(chroma.TextWhitespace, e, g)
			m.emit(chroma.Punctuation, g, g+1)
			return g + 1
		}
		m.emit(chroma.Name, i, e)
		return e
	}
	if strings.IndexByte(";:()[],.", ch) >= 0 {
		m.emit(chroma.Punctuation, i, i+1)
		return i + 1
	}
	return -1
}

// asciiDigitsEnd returns the end of [0-9]* at i.
func asciiDigitsEnd(s string, i int) int {
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	return i
}
