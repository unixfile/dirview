// Command local is the reader's executable: it serves trees of this
// machine and, on a second address, online repos.
package main

import (
	"dirview"

	lexers "github.com/unixfile/reglex-ludicrous"
)

// The lexers are reglex's as machine code, for every language. On a
// system other than Linux on amd64 they are chroma's own.
func main() {
	dirview.UseLexers(lexers.GlobalLexerRegistry)
	dirview.Local()
}
