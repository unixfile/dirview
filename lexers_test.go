package dirview

import (
	"iter"
	"strings"
	"testing"
	"time"

	"github.com/alecthomas/chroma/v3"
	"github.com/alecthomas/chroma/v3/lexers"
	ludicrous "github.com/unixfile/reglex-ludicrous"
)

// The tests run with the lexers of the reader's executable.
func init() { UseLexers(ludicrous.GlobalLexerRegistry) }

func joined(toks []chroma.Token) string {
	var b strings.Builder
	for _, t := range toks {
		b.WriteString(t.Value)
	}
	return b.String()
}

// The spans and the tokens of a code page tell the same, for a lexer of
// reglex's and for one of chroma's, which gives tokens alone.
func TestSpansAndTokensAgree(t *testing.T) {
	src := "package a\r\n\nfunc f() int { return 1 } // end"
	want := "package a\n\nfunc f() int { return 1 } // end"
	own := codeLexer("a.go")
	text, spans, ok := lexSpans(own, src)
	if !ok || text != want {
		t.Fatalf("spans: ok %v, source %q", ok, text)
	}
	toks := lexTokens(own, src)
	if joined(toks) != want || len(toks) != len(spans) {
		t.Fatalf("%d tokens of %q, %d spans", len(toks), joined(toks), len(spans))
	}
	for i, s := range spans {
		if chroma.TokenType(s.Type) != toks[i].Type || text[s.Start:s.End] != toks[i].Value {
			t.Errorf("span %d is %v %q, token %v", i, chroma.TokenType(s.Type), text[s.Start:s.End], toks[i])
		}
	}
	theirs := lexers.Get("go")
	if _, _, ok := lexSpans(theirs, src); ok {
		t.Error("chroma's own lexer gives spans")
	}
	if got := joined(lexTokens(theirs, src)); got != want {
		t.Errorf("chroma's own lexer: %q", got)
	}
}

// A byte order mark at the start is plain text, and the file after it
// lexes as without the mark: a script's first line stays a comment.
func TestAByteOrderMarkIsText(t *testing.T) {
	src := "#!/bin/sh\necho hi\n"
	plain, marked := lexTokens(codeLexer("a.sh"), src), lexTokens(codeLexer("a.sh"), byteOrderMark+src)
	if len(marked) != len(plain)+1 || marked[0].Type != chroma.Text || marked[0].Value != byteOrderMark || marked[1] != plain[0] {
		t.Errorf("with a mark %v, without %v", marked, plain)
	}
	var b strings.Builder
	highlight(&b, codeLexer("a.sh"), byteOrderMark+src, true, false)
	if !strings.Contains(b.String(), `<span class="pp">#!/bin/sh`) && !strings.Contains(b.String(), `<span class="co">#!/bin/sh`) {
		t.Errorf("the first line is no comment: %s", b.String())
	}
}

// failing is a lexer that panics after its first token, as chroma does
// where a rule runs for too long.
type failing struct{ chroma.Lexer }

func (failing) Tokenise(string, ...chroma.TokeniseOption) (iter.Seq[chroma.Token], error) {
	return func(yield func(chroma.Token) bool) {
		if yield(chroma.Token{Type: chroma.Keyword, Value: "é"}) {
			panic(errTimeout{})
		}
	}, nil
}

type errTimeout struct{}

func (errTimeout) Error() string { return "match timeout" }

// A lexer that gives up keeps the tokens it gave, and the rest of the file
// is plain text.
func TestALexerThatPanicsLeavesText(t *testing.T) {
	toks := lexTokens(failing{lexers.Fallback}, "é rest\n")
	if len(toks) != 2 || toks[0].Type != chroma.Keyword || toks[1] != (chroma.Token{Type: chroma.Text, Value: " rest\n"}) {
		t.Errorf("got %v", toks)
	}
	// Rust's rule for constants takes over two seconds in chroma on this.
	start := time.Now()
	src := strings.Repeat("A", 1126) + "a\n"
	if got := joined(lexTokens(lexers.Get("rust"), src)); got != src {
		t.Errorf("%d bytes back of %d", len(got), len(src))
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("took %v", d)
	}
}
