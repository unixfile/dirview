package dirview

import (
	"strings"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v2"
)

// makeTokens lexes a Makefile as chroma's Makefile lexer does. Its rules
// live in chroma's lexers/embedded/makefile.xml, with ensure_nl; this
// follows them state by state and hands recipes and assigned values to
// the shell lexer, as chroma hands them to its Bash lexer. Quirks
// included: a line that is neither a rule nor an assignment is an error
// rune by rune, and only the backslashed lines of a value go to the
// shell lexer.
func makeTokens(code string) []chroma.Token {
	l := newLex(code)
	m := &l
	s := code + "\n"
	stack := []mkState{mkRoot}
	push := func(st mkState) { stack = append(stack, st) }
	pop := func() { stack = stack[:len(stack)-1] }
	for i := 0; i < len(code); {
		top := stack[len(stack)-1]
		n, ok := 0, false
		switch top {
		case mkRoot:
			n, ok = mkRootStep(m, s, i, push)
		case mkExpansion:
			switch c := s[i]; {
			case c == '$':
				m.emit(chroma.Keyword, i, i+1)
				n, ok = 1, true
			case c == '(':
				m.emit(chroma.Keyword, i, i+1)
				push(mkExpansion)
				n, ok = 1, true
			case c == ')':
				m.emit(chroma.Keyword, i, i+1)
				pop()
				n, ok = 1, true
			case isIdentStart(c):
				e := wordEnd(s, i, func(r rune) bool { return r < utf8.RuneSelf && isIdentStart(byte(r)) })
				m.emit(chroma.NameVariable, i, e)
				n, ok = e-i, true
			default:
				e := i
				for e < len(s) && !isIdentStart(s[e]) && strings.IndexByte("$()", s[e]) < 0 {
					e++
				}
				m.emit(chroma.Text, i, e)
				n, ok = e-i, true
			}
		case mkExport:
			if e := wordEnd(s, i, isMakeExportRune); e > i {
				m.emit(chroma.NameVariable, i, e)
				n, ok = e-i, true
			} else if s[i] == '\n' {
				m.emit(chroma.Text, i, i+1)
				pop()
				n, ok = 1, true
			} else if e := spaceEnd(s, i); e > i {
				m.emit(chroma.Text, i, e)
				n, ok = e-i, true
			}
		case mkBlockHeader:
			switch c := s[i]; {
			case c == ',' || c == '|':
				m.emit(chroma.Punctuation, i, i+1)
				n, ok = 1, true
			case c == '#':
				if k := strings.IndexByte(s[i:], '\n'); k >= 0 {
					m.emit(chroma.Comment, i, i+k+1)
					pop()
					n, ok = k+1, true
				}
			case strings.HasPrefix(s[i:], "\\\n"):
				m.emit(chroma.Text, i, i+2)
				n, ok = 2, true
			case strings.HasPrefix(s[i:], "$("):
				m.emit(chroma.Keyword, i, i+2)
				push(mkExpansion)
				n, ok = 2, true
			case isIdentStart(c):
				e := wordEnd(s, i, func(r rune) bool { return r < utf8.RuneSelf && isIdentStart(byte(r)) })
				m.emit(chroma.Name, i, e)
				n, ok = e-i, true
			case c == '\n':
				m.emit(chroma.Text, i, i+1)
				pop()
				n, ok = 1, true
			}
			if !ok && s[i] != '\n' {
				_, n = runeAt(s, i)
				m.emit(chroma.Text, i, i+n)
				ok = true
			}
		}
		if !ok {
			if s[i] == '\n' && top != mkRoot {
				stack = stack[:1]
				continue
			}
			_, n = runeAt(s, i)
			m.emit(chroma.Error, i, i+n)
		}
		i += n
	}
	m.clip(len(code))
	return m.tokens()
}

type mkState uint8

const (
	mkRoot mkState = iota
	mkExpansion
	mkExport
	mkBlockHeader
)

// isMakeExportRune is [\w${}-].
func isMakeExportRune(r rune) bool { return bWord(r) || r == '$' || r == '{' || r == '}' || r == '-' }

func mkRootStep(m *lex, s string, i int, push func(mkState)) (int, bool) {
	ch := s[i]
	if atLineStart(s, i) {
		// ^(?:[\t ]+.*\n|\n)+
		k := i
		for k < len(s) {
			if s[k] == '\n' {
				k++
				continue
			}
			if s[k] != ' ' && s[k] != '\t' {
				break
			}
			le := lineEnd(s, k)
			if le == len(s) {
				break
			}
			k = le + 1
		}
		if k > i {
			m.shell(s[i:k], i)
			return k - i, true
		}
	}
	if ch == '$' && i+1 < len(s) && strings.IndexByte("<@$+%?|*", s[i+1]) >= 0 {
		m.emit(chroma.Keyword, i, i+2)
		return 2, true
	}
	if e := spaceEnd(s, i); e > i {
		m.emit(chroma.Text, i, e)
		return e - i, true
	}
	if ch == '#' {
		if k := strings.IndexByte(s[i:], '\n'); k >= 0 {
			m.emit(chroma.Comment, i, i+k+1)
			return k + 1, true
		}
	}
	if strings.HasPrefix(s[i:], "export") {
		if w := spaceEnd(s, i+6); w > i+6 {
			// (export)(\s+)(?=[\w${}\t -]+\n): \s+ gives back runes until
			// the lookahead holds.
			for p := w; p > i+6; {
				q := wordEnd(s, p, func(r rune) bool { return isMakeExportRune(r) || r == '\t' || r == ' ' })
				if q > p && q < len(s) && s[q] == '\n' {
					m.emit(chroma.Keyword, i, i+6)
					m.emit(chroma.Text, i+6, p)
					push(mkExport)
					return p - i, true
				}
				_, n := utf8.DecodeLastRuneInString(s[:p])
				p -= n
			}
			m.emit(chroma.Keyword, i, w)
			return w - i, true
		}
	}
	if e := wordEnd(s, i, func(r rune) bool { return bWord(r) || strings.ContainsRune("${}().-", r) }); e > i {
		k := spaceEnd(s, e)
		op := k
		if op < len(s) && strings.IndexByte("!?:+", s[op]) >= 0 && op+1 < len(s) && s[op+1] == '=' {
			op += 2
		} else if op < len(s) && s[op] == '=' {
			op++
		}
		if op > k {
			v := op
			for v < len(s) && (s[v] == ' ' || s[v] == '\t') {
				v++
			}
			// ((?:.*\\\n)+|.*\n): the backslashed lines, or one line.
			end := v
			for {
				le := lineEnd(s, end)
				if le == len(s) || le == end || s[le-1] != '\\' {
					break
				}
				end = le + 1
			}
			if end == v {
				end = lineEnd(s, v) + 1
			}
			m.emit(chroma.NameVariable, i, e)
			m.emit(chroma.Text, e, k)
			m.emit(chroma.Operator, k, op)
			m.emit(chroma.Text, op, v)
			m.shell(s[v:end], v)
			return end - i, true
		}
	}
	if ch == '"' || ch == '\'' {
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
				t := chroma.LiteralStringDouble
				if ch == '\'' {
					t = chroma.LiteralStringSingle
				}
				m.emit(t, i, k+1)
				return k + 1 - i, true
			}
		}
	}
	if ch != '\n' && ch != ':' {
		e := i
		for e < len(s) && s[e] != '\n' && s[e] != ':' {
			e++
		}
		if e < len(s) && s[e] == ':' {
			c := e
			for c < len(s) && s[c] == ':' {
				c++
			}
			t := c
			for t < len(s) && (s[t] == ' ' || s[t] == '\t') {
				t++
			}
			m.emit(chroma.NameFunction, i, e)
			m.emit(chroma.Operator, e, c)
			m.emit(chroma.Text, c, t)
			push(mkBlockHeader)
			return t - i, true
		}
	}
	if strings.HasPrefix(s[i:], "$(") {
		m.emit(chroma.Keyword, i, i+2)
		push(mkExpansion)
		return 2, true
	}
	return 0, false
}
