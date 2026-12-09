package dirview

import (
	"strings"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v2"
)

// dockerTokens lexes a Dockerfile as chroma's Docker lexer does. Its
// rules live in chroma's lexers/embedded/docker.xml, one state of them,
// case-insensitive; this follows them in order and hands arguments to
// the shell and JSON lexers as chroma hands them to its Bash and JSON
// lexers. Quirks included: no rule takes a newline, so each one is an
// error, and ENV, ARG and LABEL match at the start of any longer word.
func dockerTokens(code string) []chroma.Token {
	l := newLex(code)
	d := &l
	s := code
	for i := 0; i < len(s); {
		e := dockerStep(d, s, i)
		if e < 0 {
			_, n := runeAt(s, i)
			d.emit(chroma.Error, i, i+n)
			e = i + n
		}
		i = e
	}
	return d.tokens()
}

// shell lexes s, which sits at base in the source, with the shell lexer.
func (m *lex) shell(s string, base int) {
	k := base
	for _, t := range shTokens(s) {
		m.emit(t.Type, k, k+len(t.Value))
		k += len(t.Value)
	}
}

// json lexes s, which sits at base in the source, with the JSON lexer.
func (m *lex) json(s string, base int) {
	k := base
	for _, t := range jsonTokens(s) {
		m.emit(t.Type, k, k+len(t.Value))
		k += len(t.Value)
	}
}

// dockerGap returns the end of (?:\s*\\?\s*) at i.
func dockerGap(s string, i int) int {
	k := spaceEnd(s, i)
	if k < len(s) && s[k] == '\\' {
		k = spaceEnd(s, k+1)
	}
	return k
}

// dockerPairs returns the end of ((?:(?:\s*\\?\s*)P\w+=\w+(?:\s*\\?\s*))*)
// at i, where P is prefix.
func dockerPairs(s string, i int, prefix string) int {
	for {
		k := dockerGap(s, i)
		if !strings.HasPrefix(s[k:], prefix) {
			return i
		}
		k += len(prefix)
		a := wordEnd(s, k, bWord)
		if a == k || a >= len(s) || s[a] != '=' {
			return i
		}
		b := wordEnd(s, a+1, bWord)
		if b == a+1 {
			return i
		}
		i = dockerGap(s, b)
	}
}

// dockerStep matches the rules at i, emits the match and returns its end,
// or returns -1.
func dockerStep(d *lex, s string, i int) int {
	if s[i] == '#' {
		e := lineEnd(s, i)
		d.emit(chroma.Comment, i, e)
		return e
	}
	keyword := func(words ...string) int {
		for _, w := range words {
			if e := foldEnd(s, i, w); e >= 0 {
				return e
			}
		}
		return -1
	}
	if e := keyword("onbuild"); e >= 0 {
		g := dockerGap(s, e)
		d.emit(chroma.Keyword, i, e)
		d.shell(s[e:g], e)
		return g
	}
	if e := keyword("healthcheck"); e >= 0 {
		g := dockerPairs(s, e, "--")
		d.emit(chroma.Keyword, i, e)
		d.shell(s[e:g], e)
		return g
	}
	if e := keyword("volume", "entrypoint", "cmd", "shell"); e >= 0 {
		g := dockerGap(s, e)
		if g < len(s) && s[g] == '[' {
			if k := strings.IndexByte(s[g:lineEnd(s, g)], ']'); k >= 0 {
				d.emit(chroma.Keyword, i, e)
				d.shell(s[e:g], e)
				d.json(s[g:g+k+1], g)
				return g + k + 1
			}
		}
	}
	if e := keyword("label", "env", "arg"); e >= 0 {
		g := dockerPairs(s, e, "")
		d.emit(chroma.Keyword, i, e)
		d.shell(s[e:g], e)
		return g
	}
	if e := keyword("from", "maintainer", "expose", "workdir", "user", "stopsignal", "volume"); e >= 0 {
		if m, ok := dockerArgs(s, e); ok {
			d.emit(chroma.Keyword, i, e)
			d.emit(chroma.TextWhitespace, e, m.p)
			d.emit(chroma.LiteralString, m.p, m.e1)
			if m.as >= 0 {
				d.emit(chroma.TextWhitespace, m.e1, m.as)
				d.emit(chroma.Keyword, m.as, m.b)
				d.emit(chroma.TextWhitespace, m.b, m.q)
				d.emit(chroma.LiteralString, m.q, m.e2)
			}
			return m.end
		}
	}
	if e := keyword("run", "cmd", "entrypoint", "env", "arg", "label", "add", "copy"); e >= 0 {
		d.emit(chroma.Keyword, i, e)
		return e
	}
	// (.*\\\n)*.+
	var starts []int
	k := i
	for {
		le := lineEnd(s, k)
		if le == len(s) || le == k || s[le-1] != '\\' {
			break
		}
		starts = append(starts, k)
		k = le + 1
	}
	if k >= len(s) || s[k] == '\n' {
		if len(starts) == 0 {
			return -1
		}
		k = starts[len(starts)-1]
	}
	e := lineEnd(s, k)
	d.shell(s[i:e], i)
	return e
}

// dockerMatch holds where the groups of the FROM rule end.
type dockerMatch struct{ p, e1, as, b, q, e2, end int }

// dockerArgs matches \b(\s)([\S]*)\b(?:(\s)(AS)\b(\s)([\S]*))?\b at e,
// after a keyword, and returns where its groups end, or false.
func dockerArgs(s string, e int) (dockerMatch, bool) {
	bnd := func(k int) bool { return wordBefore(s, k) != wordAt(s, k) }
	space := func(k int) int { // one \s rune at k, or -1
		if r, n := runeAt(s, k); n > 0 && isSpace(r) {
			return k + n
		}
		return -1
	}
	// lastBnd returns the largest rune start k in [a, b] with a boundary
	// at k, or -1: the greedy [\S]* giving back to a boundary.
	lastBnd := func(a, b int) int {
		for k := b; k >= a; {
			if bnd(k) {
				return k
			}
			if k == a {
				break
			}
			_, n := utf8.DecodeLastRuneInString(s[:k])
			k -= n
		}
		return -1
	}
	notSpace := func(r rune) bool { return !isSpace(r) }
	m := dockerMatch{as: -1}
	if !bnd(e) {
		return m, false
	}
	if m.p = space(e); m.p < 0 {
		return m, false
	}
	if m.e1 = lastBnd(m.p, wordEnd(s, m.p, notSpace)); m.e1 < 0 {
		return m, false
	}
	m.end = m.e1
	if a := space(m.e1); a >= 0 {
		if b := foldEnd(s, a, "as"); b >= 0 && bnd(b) {
			if q := space(b); q >= 0 {
				if e2 := lastBnd(q, wordEnd(s, q, notSpace)); e2 >= 0 {
					m.as, m.b, m.q, m.e2, m.end = a, b, q, e2, e2
				}
			}
		}
	}
	return m, true
}
