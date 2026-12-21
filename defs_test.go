package dirview

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// A code page gives the function class to a function's name where it is
// defined and not where it is called, in the flat and the scoped view,
// also for the lexers that mark calls. Bug report 9 found a Go file
// whose names, calls and definitions alike, all read as plain text.
func TestFunctionNamesWhereDefined(t *testing.T) {
	fu := regexp.MustCompile(`<span class="fu">([^<]*)</span>`)
	for _, c := range []struct {
		name, code string
		want       []string
	}{
		{"x.go", "package x\n\nfunc f(a int) {\n\tg(a)\n\tx.h()\n\tgo func() { k() }()\n}\n\nfunc (r *T) m() { f(1) }\n", []string{"f", "m"}},
		{"x.go", "package x\n\nvar s = \"func q(\"\n\nfunc init() { p() }\n", []string{"init"}},
		{"x.c", "int f(int a) {\n\tg(a);\n\tif (a) { h(); }\n}\n\nstatic void m(void);\n", []string{"f", "m"}},
		{"x.zig", "pub fn f(a: i32) void {\n    g(a);\n}\nconst S = struct {\n    fn m() void {}\n};\n", []string{"f", "m"}},
		{"x.py", "def f(a):\n    g(a)\n\nclass C:\n    def m(self):\n        pass\n", []string{"f", "m"}},
	} {
		for _, scoped := range []bool{false, true} {
			var b strings.Builder
			highlight(&b, codeLexer(c.name), c.code, true, scoped)
			var got []string
			for _, m := range fu.FindAllStringSubmatch(b.String(), -1) {
				got = append(got, m[1])
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("%s scoped %v: function class on %q, want %q\n%s", c.name, scoped, got, c.want, b.String())
			}
		}
	}
}
