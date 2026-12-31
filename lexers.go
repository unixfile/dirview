package dirview

import (
	"strings"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v3"
	"github.com/alecthomas/chroma/v3/lexers"
	"github.com/unixfile/reglex/rt"
)

// lexerSet is where code pages and fenced blocks find their lexers.
// Each executable gives its own through UseLexers: the reader's has
// reglex's lexers as machine code, the public one as Go. Without either
// it is chroma's own, with the same tokens at a small part of the speed.
var lexerSet = lexers.GlobalLexerRegistry

// UseLexers sets the lexers, before anything is served.
func UseLexers(r *chroma.LexerRegistry) { lexerSet = r }

// byteOrderMark may start a file. No lexer has a rule for it, and most
// make it an error or miss a rule for the file's start after it.
const byteOrderMark = "\ufeff"

// lexSpans lexes code with a lexer of reglex's and returns the source it
// lexed, code with line ends as \n, and the spans that cover it in order.
// It makes no strings, which were most of what the garbage collector
// scanned on a code page. ok is false for a lexer that gives no spans and
// where the lexer gave up; lexTokens is the way then.
func lexSpans(lexer chroma.Lexer, code string) (src string, spans []rt.Span, ok bool) {
	if strings.HasPrefix(code, byteOrderMark) {
		return "", nil, false
	}
	// reglex panics where chroma does, eg on a rule that takes too long.
	defer func() {
		if r := recover(); r != nil {
			if _, isErr := r.(error); !isErr {
				panic(r)
			}
			src, spans, ok = "", nil, false
		}
	}()
	switch l := lexer.(type) {
	case interface {
		SpansAppend([]rt.Span, string) (string, []rt.Span, error)
	}:
		var err error
		src, spans, err = l.SpansAppend(nil, code)
		return src, spans, err == nil
	case interface {
		SpansAppend([]rt.Span, string) (string, []rt.Span)
	}:
		src, spans = l.SpansAppend(nil, code)
		return src, spans, true
	}
	return "", nil, false
}

// lexTokens lexes code to tokens. A mark at the start is plain text, and
// the lexer reads the file as if it started after it. chroma panics where
// a rule runs for over two seconds: the tokens it gave are kept, and the
// rest of the code is plain text.
func lexTokens(lexer chroma.Lexer, code string) (out []chroma.Token) {
	if rest, ok := strings.CutPrefix(code, byteOrderMark); ok {
		out = append(out, chroma.Token{Type: chroma.Text, Value: byteOrderMark})
		return append(out, lexTokens(lexer, rest)...)
	}
	code = strings.ReplaceAll(strings.ReplaceAll(code, "\r\n", "\n"), "\r", "\n")
	// chroma lexes runes, so a token's runes are the text it took.
	taken := 0
	rest := func() {
		if runes := []rune(code); taken < len(runes) {
			out = append(out, chroma.Token{Type: chroma.Text, Value: string(runes[taken:])})
		}
	}
	defer func() {
		if r := recover(); r != nil {
			if _, isErr := r.(error); !isErr {
				panic(r)
			}
			rest()
		}
	}()
	tokens, err := lexer.Tokenise(code)
	if err != nil {
		rest()
		return out
	}
	for t := range tokens {
		out = append(out, t)
		taken += utf8.RuneCountInString(t.Value)
	}
	return out
}
