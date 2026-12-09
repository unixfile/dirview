package dirview

import (
	"strings"
	"testing"

	"github.com/alecthomas/chroma/v2"
)

// The program's own lexers keep every byte of the source, in order, and
// never panic, whatever the source. Run each with go test -fuzz, eg
// go test -run '^$' -fuzz '^FuzzShTokens$' -fuzztime 60s .
func fuzzLexer(f *testing.F, lex func(string) []chroma.Token, seeds ...string) {
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, src string) {
		code := ensureLF(src)
		var text strings.Builder
		for _, tok := range lex(code) {
			if tok.Value == "" {
				t.Fatalf("an empty token of type %v", tok.Type)
			}
			text.WriteString(tok.Value)
		}
		if text.String() != code {
			t.Fatalf("text not preserved:\n got %q\nwant %q", text.String(), code)
		}
	})
}

func FuzzGoTokens(f *testing.F) {
	fuzzLexer(f, goTokens, "package main\n\nfunc main() {\n\tx := `raw\nstring` + \"s\\\"\" // c\n\t/* b */ _ = 'r' + 0x1p-2i\n}\n", "`", "/*", "'\\", "\"\\", "0x_", "\xff\xfe", "x := []int{1, 2}[0:1:2]")
}

func FuzzPyTokens(f *testing.F) {
	fuzzLexer(f, pyTokens, "def f(x: int = 1) -> str:\n    '''doc'''\n    return f\"{x!r:>{w}}\" + r'\\d' # c\n", "f'{", "'''", "\"\"\"", "rb'", "@dec\nclass A(B):\n\tpass\n", "x = 1_000.5e-3j", "lambda: (yield)", "\\\n", "f'{x:{y:{z}}}'", "\xff")
}

func FuzzShTokens(f *testing.F) {
	fuzzLexer(f, shTokens, "#!/bin/sh\nset -eu\nx=${1:-$(pwd)}\ncat <<'EOF' >\"$x\"\nbody $y\nEOF\ncase $x in a|b) echo \"$((1+2))\" ;; esac\n", "$(", "${", "<<", "<<-EOF\n\tx\n\tEOF\n", "'", "\"$(\"", "$'\\x'", "`", "\\", "a=(1 2)", "\xff")
}

func FuzzJsTokens(f *testing.F) {
	fuzzLexer(f, jsTokens, "const f = (a, b) => a / b / 2; // c\nlet r = /a[/]b/gi.test(`x ${y + `z${w}`} q`);\n/* c */ class A extends B { #p = 1n; }\n", "`${", "/", "/[", "'\\", "0x", "a?.b ?? c", "x\n/re/", "\xff")
}
