package dirview

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
)

// ownLexers lexes the languages whose chroma lexers are too slow for the
// page budget, with hand-written lexers that type tokens as chroma's do,
// so the colours stay the same. Chroma lexes them at 2 to 66 µs a line,
// the own lexers at 0.1 to 2.5, as doc/code-pages.md lists.
var ownLexers = map[chroma.Lexer]func(string) lex{
	lexers.Get("python"):     pySpans,
	lexers.Get("javascript"): jsSpans,
	lexers.Get("bash"):       shSpans,
	lexers.Get("c"):          cSpans,
	lexers.Get("cpp"):        cppSpans,
	lexers.Get("typescript"): tsSpans,
	lexers.Get("json"):       jsonSpans,
	lexers.Get("rust"):       rustSpans,
	lexers.Get("java"):       javaSpans,
	lexers.Get("css"):        cssSpans,
	lexers.Get("yaml"):       yamlSpans,
	lexers.Get("ruby"):       rubySpans,
	lexers.Get("php"):        phpSpans,
	lexers.Get("csharp"):     csSpans,
	lexers.Get("kotlin"):     ktSpans,
	lexers.Get("nix"):        nixSpans,
	lexers.Get("makefile"):   makeSpans,
	lexers.Get("toml"):       tomlSpans,
	lexers.Get("docker"):     dockerSpans,
	lexers.Get("lua"):        luaSpans,
	lexers.Get("html"):       htmlSpans,
	lexers.Get("mysql"):      mysqlSpans,
}

// ensureLF turns \r\n and a lone \r into \n, as chroma does to every
// source before it lexes.
func ensureLF(s string) string {
	if !strings.Contains(s, "\r") {
		return s
	}
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}

// lex collects the tokens of one source as spans of it, merging
// neighbours of one type; tokens slices the source once at the end.
type lex struct {
	src   string
	spans []span
}

type span struct {
	t        chroma.TokenType
	from, to int
}

// newLex makes room for the spans up front: JavaScript runs about one
// span to four bytes, Python and shell one to six or seven.
func newLex(code string) lex {
	return lex{src: code, spans: make([]span, 0, len(code)/4+16)}
}

func (l *lex) emit(t chroma.TokenType, from, to int) {
	if to <= from {
		return
	}
	if n := len(l.spans); n > 0 && l.spans[n-1].t == t && l.spans[n-1].to == from {
		l.spans[n-1].to = to
		return
	}
	l.spans = append(l.spans, span{t, from, to})
}

func (l *lex) tokens() []chroma.Token {
	out := make([]chroma.Token, len(l.spans))
	for i, sp := range l.spans {
		out[i] = chroma.Token{Type: sp.t, Value: l.src[sp.from:sp.to]}
	}
	return out
}

// runeAt decodes the rune at i and its size.
func runeAt(s string, i int) (rune, int) {
	if i >= len(s) {
		return utf8.RuneError, 0
	}
	if c := s[i]; c < utf8.RuneSelf {
		return rune(c), 1
	}
	return utf8.DecodeRuneInString(s[i:])
}

// wordEnd returns the end of the run of runes from i that ok accepts.
func wordEnd(s string, i int, ok func(rune) bool) int {
	for i < len(s) {
		r, n := runeAt(s, i)
		if !ok(r) {
			break
		}
		i += n
	}
	return i
}

// spaceEnd is wordEnd with isSpace, and bWordEnd and isWordEnd the same
// with bWord and isWord. They test ASCII bytes in a table and call
// nothing, since these runs take most of the lexers' scanning.
func spaceEnd(s string, i int) int { return classEnd(s, i, asciiSpace, isSpace) }

func bWordEnd(s string, i int) int { return classEnd(s, i, asciiWord, bWord) }

func isWordEnd(s string, i int) int { return classEnd(s, i, asciiWord, isWord) }

func classEnd(s string, i int, class uint8, ok func(rune) bool) int {
	for i < len(s) {
		if c := s[i]; c < utf8.RuneSelf {
			if asciiClass[c]&class == 0 {
				return i
			}
			i++
			continue
		}
		r, n := utf8.DecodeRuneInString(s[i:])
		if !ok(r) {
			return i
		}
		i += n
	}
	return i
}

// asciiClass holds isWord and isSpace for each ASCII byte.
var asciiClass = func() (t [utf8.RuneSelf]uint8) {
	for c := range t {
		if slowWord(rune(c)) {
			t[c] |= asciiWord
		}
		if unicode.IsSpace(rune(c)) {
			t[c] |= asciiSpace
		}
	}
	return t
}()

const (
	asciiWord = 1 << iota
	asciiSpace
)

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// isUniDigit is \d as .NET reads it: any decimal digit.
func isUniDigit(r rune) bool { return unicode.IsDigit(r) }

// isSpace is \s: space, tab, newline, return, form feed and vertical tab,
// and Unicode spaces.
func isSpace(r rune) bool {
	if r < utf8.RuneSelf {
		return r >= 0 && asciiClass[r]&asciiSpace != 0
	}
	return unicode.IsSpace(r)
}

// isWord is \w as .NET reads it: letters, digits, marks and connectors.
func isWord(r rune) bool {
	if r < utf8.RuneSelf {
		return r >= 0 && asciiClass[r]&asciiWord != 0
	}
	return slowWord(r)
}

func slowWord(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Pc, r)
}

// lineEnd returns the index of the next newline at or after i, or the end.
func lineEnd(s string, i int) int {
	for i < len(s) && s[i] != '\n' {
		i++
	}
	return i
}

// wordSet is a set of words for the lexers' keyword lists. Most lookups
// miss, and a miss is mostly settled by the word's length and first byte;
// a hit takes one hash of four bytes and one comparison. Go's map hashes
// the whole word and took a sixth of the lexers' time.
type wordSet struct {
	lens  uint64    // bit n for a word of n bytes, bit 63 for 63 and over
	first [4]uint64 // bit c for a word that starts with byte c
	shift uint8
	slots []string
}

func setOf(words ...string) *wordSet {
	w := &wordSet{shift: 32}
	for 1<<(32-w.shift) < 4*len(words) {
		w.shift--
	}
	w.slots = make([]string, 1<<(32-w.shift))
	mask := uint32(len(w.slots) - 1)
	for _, word := range words {
		if w.has(word) {
			continue
		}
		w.lens |= 1 << min(len(word), 63)
		w.first[word[0]>>6] |= 1 << (word[0] & 63)
		h := w.hash(word)
		for w.slots[h] != "" {
			h = (h + 1) & mask
		}
		w.slots[h] = word
	}
	return w
}

func (w *wordSet) has(s string) bool {
	n := len(s)
	if n == 0 || w.lens&(1<<min(n, 63)) == 0 || w.first[s[0]>>6]&(1<<(s[0]&63)) == 0 {
		return false
	}
	mask := uint32(len(w.slots) - 1)
	for h := w.hash(s); ; h = (h + 1) & mask {
		switch w.slots[h] {
		case s:
			return true
		case "":
			return false
		}
	}
}

func (w *wordSet) hash(s string) uint32 {
	n := len(s)
	k := uint32(n) | uint32(s[0])<<8 | uint32(s[n/2])<<16 | uint32(s[n-1])<<24
	return k * 0x9e3779b1 >> w.shift
}

// The lexers' token forms, for lexers that nest others and for tests.
var (
	cTokens      = tokensOf(cSpans)
	cppTokens    = tokensOf(cppSpans)
	csTokens     = tokensOf(csSpans)
	cssTokens    = tokensOf(cssSpans)
	dockerTokens = tokensOf(dockerSpans)
	htmlTokens   = tokensOf(htmlSpans)
	javaTokens   = tokensOf(javaSpans)
	jsTokens     = tokensOf(jsSpans)
	jsonTokens   = tokensOf(jsonSpans)
	ktTokens     = tokensOf(ktSpans)
	luaTokens    = tokensOf(luaSpans)
	makeTokens   = tokensOf(makeSpans)
	mysqlTokens  = tokensOf(mysqlSpans)
	nixTokens    = tokensOf(nixSpans)
	phpTokens    = tokensOf(phpSpans)
	pyTokens     = tokensOf(pySpans)
	rubyTokens   = tokensOf(rubySpans)
	rustTokens   = tokensOf(rustSpans)
	shTokens     = tokensOf(shSpans)
	tomlTokens   = tokensOf(tomlSpans)
	tsTokens     = tokensOf(tsSpans)
	yamlTokens   = tokensOf(yamlSpans)
)

// tokensOf turns a lexer's spans into chroma's tokens.
func tokensOf(spans func(string) lex) func(string) []chroma.Token {
	return func(code string) []chroma.Token {
		l := spans(code)
		return l.tokens()
	}
}
