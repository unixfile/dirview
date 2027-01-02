package dirview

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

// unnumbered is a page without its blocks' numbers, for tests of the rest
// of its markup.
func unnumbered[S ~string](page S) string {
	return regexp.MustCompile(` data-block="\d+"(?: style="--quotes:\d+;--lists:\d+")?`).ReplaceAllString(string(page), "")
}

const numberedDoc = `# Title

One
two

- a
  - b
- c

  ~~~
  code
  ~~~
  after

| h |
|---|

> q
>
> ` + "```go" + `
> x := 1
> ` + "```" + `

note[^1]

<div>raw</div>

<details>

in

</details>

<!-- unseen -->

<img src="x.png">

---

term
: def

> [!NOTE]
> alert

-

[^1]: foot
`

// Each block's source, in the order the page numbers them.
var numberedBlocks = []string{
	"One\ntwo\n", "- a\n", "  - b\n", "- c\n", "  ~~~\n  code\n  ~~~\n", "  after\n", "| h |\n|---|\n", "> q\n",
	"> ```go\n> x := 1\n> ```\n", "note[^1]\n", "<div>raw</div>\n", "in\n", "<img src=\"x.png\">\n", "term\n", ": def\n",
	"> [!NOTE]\n> alert\n", "-\n", "[^1]: foot\n",
}

// The page carries each number once, in reading order, and --block prints
// the same block for it.
func TestBlocksAreNumbered(t *testing.T) {
	page, err := renderMarkdown([]byte(numberedDoc), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	nums := regexp.MustCompile(`data-block="(\d+)"`).FindAllStringSubmatch(string(page), -1)
	if len(nums) != len(numberedBlocks) {
		t.Errorf("the page has %d numbers, want %d:\n%s", len(nums), len(numberedBlocks), page)
	}
	for i, m := range nums {
		if m[1] != strconv.Itoa(i+1) {
			t.Errorf("number %d on the page is %s", i+1, m[1])
		}
	}
	file := filepath.Join(t.TempDir(), "doc.md")
	if err := os.WriteFile(file, []byte(numberedDoc), 0o644); err != nil {
		t.Fatal(err)
	}
	for i, want := range numberedBlocks {
		var b strings.Builder
		if code := printBlock(&b, config{dir: file, block: i + 1}); code != 0 || b.String() != want {
			t.Errorf("block %d: exit %d, got %q, want %q", i+1, code, b.String(), want)
		}
	}
	for _, c := range []struct {
		c    config
		want syscall.Errno
	}{
		{config{dir: file, block: len(numberedBlocks) + 1}, syscall.ENOENT},
		{config{dir: file + "x.md", block: 1}, syscall.ENOENT},
		{config{dir: "main.go", block: 1}, syscall.EINVAL},
	} {
		var b strings.Builder
		if code := printBlock(&b, c.c); code != int(c.want) || b.Len() != 0 {
			t.Errorf("%v: exit %d, printed %q; want %d", c.c, code, b.String(), c.want)
		}
	}
}

// An author's style on raw HTML stays, since a second style attribute
// would be dropped.
func TestBlockNumberKeepsRawStyle(t *testing.T) {
	page, err := renderMarkdown([]byte("> <p style=\"color: red\">x</p>\n"), nil, nil)
	if err != nil || !strings.Contains(string(page), `></span><p style="color: red">x</p>`) {
		t.Errorf("%v: %s", err, page)
	}
}

// Every block of any doc has its source, and printing never fails.
func FuzzBlockSource(f *testing.F) {
	f.Add([]byte(numberedDoc))
	f.Fuzz(func(t *testing.T, src []byte) {
		_, blocks := parseDoc(src)
		for i, n := range blocks {
			if got := blockSource(n, src); !bytes.Contains(src, got) {
				t.Errorf("block %d: %q is not in the source", i+1, got)
			}
		}
	})
}
