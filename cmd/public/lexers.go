package main

import (
	"github.com/alecthomas/chroma/v3"
	"github.com/alecthomas/chroma/v3/lexers"
	"github.com/unixfile/reglex/rt"

	_ "github.com/unixfile/reglex-go/bash"
	_ "github.com/unixfile/reglex-go/c"
	_ "github.com/unixfile/reglex-go/c_"
	_ "github.com/unixfile/reglex-go/c__"
	_ "github.com/unixfile/reglex-go/css"
	_ "github.com/unixfile/reglex-go/docker"
	_ "github.com/unixfile/reglex-go/go"
	_ "github.com/unixfile/reglex-go/go_template"
	_ "github.com/unixfile/reglex-go/html"
	_ "github.com/unixfile/reglex-go/java"
	_ "github.com/unixfile/reglex-go/javascript"
	_ "github.com/unixfile/reglex-go/json"
	_ "github.com/unixfile/reglex-go/kotlin"
	_ "github.com/unixfile/reglex-go/lua"
	_ "github.com/unixfile/reglex-go/makefile"
	_ "github.com/unixfile/reglex-go/markdown"
	_ "github.com/unixfile/reglex-go/mysql"
	_ "github.com/unixfile/reglex-go/nix"
	_ "github.com/unixfile/reglex-go/php"
	_ "github.com/unixfile/reglex-go/python"
	_ "github.com/unixfile/reglex-go/ruby"
	_ "github.com/unixfile/reglex-go/rust"
	_ "github.com/unixfile/reglex-go/toml"
	_ "github.com/unixfile/reglex-go/typescript"
	_ "github.com/unixfile/reglex-go/xml"
	_ "github.com/unixfile/reglex-go/yaml"
)

// goLexers are reglex's lexers as Go code for the languages imported
// above, and chroma's own for the rest. A public server lexes files that
// strangers write, so it runs no machine code that lacks Go's memory
// checks, which the reader's lexers are.
func goLexers() *chroma.LexerRegistry {
	reg := chroma.NewLexerRegistry()
	for _, c := range lexers.GlobalLexerRegistry.All() {
		l := rt.Registered(c.Config().Name)
		if l == nil {
			reg.Register(c)
			continue
		}
		// The generated config lacks what lexing does not need, eg MIME types.
		l.Conf = c.Config()
		l.SetAnalyser(c.AnalyseText)
		reg.Register(l)
	}
	return reg
}
