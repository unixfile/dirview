package dirview

import (
	"strings"
	"testing"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
)

// A $ before a double quote, bash's translated string, stays on the page
// and colours as chroma colours it, whether the string holds a $ or is
// left open at the end of the file.
func TestShTranslatedString(t *testing.T) {
	for _, src := range []string{
		"echo $\"Hello $USER\" x\n",
		"echo $\"a\\\"$b\" c\n",
		"echo $\"plain\" x\n",
		"x=$\"\n",
		"$\"",
	} {
		var text strings.Builder
		mine := shTokens(src)
		for _, tok := range mine {
			text.WriteString(tok.Value)
		}
		if text.String() != src {
			t.Errorf("%q: text not preserved, got %q", src, text.String())
			continue
		}
		it, err := chroma.Coalesce(lexers.Get("bash")).Tokenise(nil, src)
		if err != nil {
			t.Fatal(err)
		}
		if want, got := classesOf(it.Tokens(), len(src)), classesOf(mine, len(src)); strings.Join(got, " ") != strings.Join(want, " ") {
			t.Errorf("%q: classes\n got %v\nwant %v", src, got, want)
		}
	}
}

// A heredoc's marker at the very end of a file, with nothing after its
// word, is no heredoc, and lexing it does not panic.
func TestShHeredocAtTheEnd(t *testing.T) {
	for _, src := range []string{"<<0", "cat <<EOF", "cat <<-'EOF'", "cat <<EOF\n"} {
		var text strings.Builder
		for _, tok := range shTokens(src) {
			text.WriteString(tok.Value)
		}
		if text.String() != src {
			t.Errorf("%q: text not preserved, got %q", src, text.String())
		}
	}
}
