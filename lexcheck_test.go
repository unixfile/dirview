package dirview

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/alecthomas/chroma/v2"
)

// TestOwnLexersMatchChroma compares the program's own lexers with
// chroma's, byte by byte, by the class each byte gets on a page.
// DRVU_LEXCHECK names the files and directories to compare, eg
// DRVU_LEXCHECK=/usr/lib/python3.11; without it the test is skipped. It
// reports the share of bytes that differ per language, the files with the
// most of them and the first lines that differ in each language.
func TestOwnLexersMatchChroma(t *testing.T) {
	roots := strings.Fields(os.Getenv(envPrefix + "LEXCHECK"))
	if len(roots) == 0 {
		t.Skip("set " + envPrefix + "LEXCHECK to files or directories to compare")
	}
	type file struct {
		path  string
		wrong int
	}
	type tally struct {
		files, bytes, wrong, shown int
		worst                      []file
	}
	tallies := map[string]*tally{}
	for _, root := range roots {
		filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			lexer := codeLexer(p)
			own := ownLexers[lexer]
			if own == nil {
				return nil
			}
			b, err := os.ReadFile(p)
			if err != nil || len(b) > maxCode || !isText(b) {
				return nil
			}
			it, err := chroma.Coalesce(lexer).Tokenise(nil, string(b))
			code := ensureLF(string(b))
			if err != nil {
				return nil
			}
			mine := tokensOf(own)(code)
			var text strings.Builder
			for _, tok := range mine {
				text.WriteString(tok.Value)
			}
			if text.String() != code {
				t.Errorf("%s: text not preserved", p)
				return nil
			}
			want, got := classesOf(it.Tokens(), len(code)), classesOf(mine, len(code))
			name := langName(lexer)
			tl := tallies[name]
			if tl == nil {
				tl = &tally{}
				tallies[name] = tl
			}
			tl.files++
			tl.bytes += len(code)
			lines := strings.SplitAfter(code, "\n")
			off, wrong := 0, 0
			for n, line := range lines {
				bad := 0
				for k := off; k < off+len(line); k++ {
					if want[k] != got[k] && code[k] != '\n' {
						bad++
					}
				}
				wrong += bad
				if bad > 0 && tl.shown < 5 {
					tl.shown++
					t.Logf("%s:%d\n  %s\n  want %s\n  got  %s", p, n+1, strings.TrimRight(line, "\n"),
						classLine(want[off:off+len(line)]), classLine(got[off:off+len(line)]))
				}
				off += len(line)
			}
			tl.wrong += wrong
			if wrong > 0 {
				tl.worst = append(tl.worst, file{p, wrong})
			}
			return nil
		})
	}
	names := make([]string, 0, len(tallies))
	for n := range tallies {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		tl := tallies[n]
		t.Logf("%s: %d files, %d bytes, %d differ (%.4f%%), in %d files", n, tl.files, tl.bytes, tl.wrong,
			100*float64(tl.wrong)/float64(max(tl.bytes, 1)), len(tl.worst))
		sort.Slice(tl.worst, func(i, j int) bool { return tl.worst[i].wrong > tl.worst[j].wrong })
		for _, f := range tl.worst[:min(len(tl.worst), 5)] {
			t.Logf("  %d %s", f.wrong, f.path)
		}
	}
}

// classesOf gives each byte of the source the class its token gets.
func classesOf(toks []chroma.Token, n int) []string {
	out := make([]string, 0, n)
	for _, tok := range toks {
		if tok.Type == chroma.None {
			// chroma's Ruby lexer emits the delimiter of % a b twice,
			// the second time as None; the own lexer keeps the text.
			continue
		}
		c := pandocClass(tok.Type)
		for range len(tok.Value) {
			out = append(out, c)
		}
	}
	for len(out) < n {
		out = append(out, "")
	}
	return out[:n]
}

// classLine shows a line's classes, one letter a byte, . for none.
func classLine(cs []string) string {
	var b strings.Builder
	for _, c := range cs {
		l, ok := classLetters[c]
		if !ok {
			l = "?"
		}
		b.WriteString(l)
	}
	return b.String()
}

var classLetters = map[string]string{"": ".", "kw": "k", "cn": "C", "op": "o", "co": "c", "pp": "p", "st": "s",
	"sc": "e", "ch": "h", "do": "d", "dv": "n", "fl": "f", "bn": "b", "bu": "B", "fu": "F", "va": "v", "dt": "t",
	"at": "a", "er": "E"}

// The own lexers give every byte of these samples the class chroma gives
// it; TestOwnLexersMatchChroma checks whole trees when asked.
func TestOwnLexersSamples(t *testing.T) {
	for _, c := range []struct{ name, src string }{
		{"a.py", "#!/usr/bin/env python3\nfrom . import x as y, z\nimport os.path\n\n@dataclass\nclass A(B):\n" +
			"    \"\"\"Doc.\"\"\"\n    def __init__(self, n=0x1F, f=1_0.5e3j):\n        yield from range(n)\n" +
			"        return f\"a{n!r:>3}b{{c}}\" % self.match + rb'\\d' + '\\x41\\q'  # c\n"},
		{"a.js", "#!/usr/bin/env node\nconst re = /a[/]b/g, n = 0x1F + 1.5e3;\nlet s = `t${a + `n${b}`}u` + \"q\\\"\" + 'x';\n" +
			"if (a) { y = a / 2 } // c\n/* m\n */ function f$_x(a) { return typeof a === 'undefined' ? NaN : this }\n"},
		{"a.sh", "#!/bin/sh\nfor f in *.md; do echo \"$f ${x:-y} $(ls -l) $((1 + 2#10))\"; done\nX+=1 cat <<EOF\nhi $USER\nEOF\n" +
			"if [ -n \"$1\" ]; then exit 2; fi # c\nlocal v=$'a\\n' w='b' `pwd`\n"},
		{"b.js", "x = [\n\t/a/v,\n\n\t/b/,\n];\n"},
		{"a.ts", "import { a } from 'b';\nexport function f<T>(x: T): Array<string> {\n  const r = /a[/]b/g, n = 0x1F + 1.5e3;\n" +
			"  return `t${x}\\n` + \"q\\\"\" ? a : b;\n}\n<div className=\"x\" onClick={() => f()}>hi</div>\n"},
		{"a.json", "{\"a\": [1, -2.5e3, true, null, \"x\\\"y\"], // c\n \"b\": {}}\n"},
		{"a.c", "#include <stdio.h>\n  /* c */ #define X(a) \\\n  (a) // c\n#if 0\nskip\n#endif\nstatic int\nf(int a) {\n" +
			"\tchar *s = L\"x\\n\\x41\\q\" \"y\";\n\treturn a ? b : 0x1FUL + 07 + 1.5e3f + .5 + 'c' + '\\012';\n}\n" +
			"size_t g(void);\nint h(a)\nint a;\n{ out: goto out; }\n"},
	} {
		l := codeLexer(c.name)
		it, err := chroma.Coalesce(l).Tokenise(nil, c.src)
		if err != nil {
			t.Fatal(err)
		}
		want, got := classLine(classesOf(it.Tokens(), len(c.src))), classLine(classesOf(tokensOf(ownLexers[l])(c.src), len(c.src)))
		if want != got {
			t.Errorf("%s:\nwant %s\ngot  %s", c.name, want, got)
		}
	}
}

// The JSON lexer reads a long run of letters outside a string in linear
// time. It once read the rest of the run again at each letter, so 64 KB
// of "0x" took 9.6 s and the 1 MB a code page allows would take most of
// an hour; fixed, 1 MB takes about 0.1 s. The bound leaves room for a
// slow machine and the race detector.
func TestJSONLexesALongWordInLinearTime(t *testing.T) {
	src := strings.Repeat("0x", maxCode/2)
	start := time.Now()
	jsonTokens(src)
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("1 MB of 0x took %v", d)
	}
}

// A line too long to lex comes out as plain text, quickly, and the lines
// around it keep their colours. 16 KB of { in a Makefile took chroma 18 s.
func TestALongLineLexesAsText(t *testing.T) {
	long := strings.Repeat("{", 16000) + "\n"
	src := "# before\n" + long + "# after\n"
	start := time.Now()
	toks := tokenise(codeLexer("Makefile"), src)
	if d := time.Since(start); d > time.Second {
		t.Errorf("16 KB of { took %v", d)
	}
	var text, comments int
	for _, tok := range toks {
		switch {
		case tok.Value == long && tok.Type == chroma.Text:
			text++
		case tok.Type.InCategory(chroma.Comment):
			comments++
		}
	}
	if text != 1 || comments != 2 {
		t.Errorf("got %d plain long lines and %d comments, want 1 and 2: %v", text, comments, toks[:min(len(toks), 6)])
	}
	var b strings.Builder
	for _, tok := range toks {
		b.WriteString(tok.Value)
	}
	if b.String() != src {
		t.Errorf("tokens do not give back the source")
	}
}
