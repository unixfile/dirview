package main

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/unixfile/reglex/rt"
)

// The public executable's common languages get reglex's lexers, and the
// others chroma's.
func TestCommonLanguagesAreCompiled(t *testing.T) {
	reg := goLexers()
	for _, name := range []string{"a.go", "a.py", "a.js", "a.ts", "a.sh", "a.c", "a.cpp", "a.cs", "a.json", "a.rs", "a.java",
		"a.css", "a.yaml", "a.rb", "a.php", "a.kt", "a.nix", "a.toml", "Makefile", "Dockerfile", "a.lua", "a.html", "a.md", "a.xml", "a.sql"} {
		l := reg.Match(name)
		if _, ok := l.(*rt.Lexer); !ok {
			t.Errorf("%s: lexer %T, want reglex's", name, l)
		}
	}
	if l := reg.Match("a.pl"); l == nil {
		t.Error("a.pl has no lexer")
	} else if _, ok := l.(*rt.Lexer); ok {
		t.Error("a.pl has a compiled lexer, so it stands for no other language")
	}
}

// The public executable links no machine code for its lexers.
func TestNoMachineCodeLexers(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", ".").CombinedOutput()
	if err != nil {
		t.Skipf("go list: %v\n%s", err, out)
	}
	if strings.Contains(string(out), "reglex-ludicrous") {
		t.Error("the public executable links reglex-ludicrous")
	}
}
