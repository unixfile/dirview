package dirview

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// fakeFcList answers fc-list's query for each family from lines, as
// fc-list prints them.
func fakeFcList(lines map[string]string) func(string) ([]byte, error) {
	return func(family string) ([]byte, error) { return []byte(lines[family]), nil }
}

// The server finds the PDF's two families once, links each of their
// files into a directory of its own and points typst there alone, while
// the doc holds no character the families do not draw. A collection that
// fc-list lists once for each face is linked once. The directory goes
// when the server stops.
func TestPDFFontsLinkTheFamilies(t *testing.T) {
	src := t.TempDir()
	stix, stixBold, iosevka := filepath.Join(src, "STIXTwoText-Regular.otf"), filepath.Join(src, "STIXTwoText-Bold.otf"), filepath.Join(src, "Iosevka.ttc")
	for _, f := range []string{stix, stixBold, iosevka} {
		os.WriteFile(f, []byte(filepath.Base(f)), 0o644)
	}
	old := fcList
	t.Cleanup(func() { fcList = old; dropPDFFonts() })
	fcList = fakeFcList(map[string]string{
		"STIX Two Text": stix + "\t20-7e a0-ff 2013-2014\n" + stixBold + "\t20-7e a0-ff 2013-2014\n",
		"Iosevka":       iosevka + "\t20-7e 100-17f 2500-257f\n" + iosevka + "\t20-7e 100-17f 2500-257f\n",
	})
	dropPDFFonts()
	set := pdfFontSetNow()
	if set.dir == "" {
		t.Fatal("no font directory")
	}
	entries, _ := os.ReadDir(set.dir)
	var links []string
	for _, e := range entries {
		to, err := os.Readlink(filepath.Join(set.dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		links = append(links, e.Name()+" -> "+to)
	}
	slices.Sort(links)
	if want := []string{"0-STIXTwoText-Regular.otf -> " + stix, "1-STIXTwoText-Bold.otf -> " + stixBold, "2-Iosevka.ttc -> " + iosevka}; !reflect.DeepEqual(links, want) {
		t.Errorf("links\n%q, want\n%q", links, want)
	}
	if want := []runeSpan{{0x20, 0x7e}, {0xa0, 0x17f}, {0x2013, 0x2014}, {0x2500, 0x257f}}; !reflect.DeepEqual(set.draws, want) {
		t.Errorf("draws %x, want %x", set.draws, want)
	}
	if again := pdfFontSetNow(); again.dir != set.dir {
		t.Errorf("a second PDF found the fonts again, in %s", again.dir)
	}
	for markup, want := range map[string][]string{
		"plain ASCII\n":            {"--ignore-system-fonts", "--font-path", set.dir},
		"Ünïcode – Āb ─ end":       {"--ignore-system-fonts", "--font-path", set.dir},
		"a CJK character 漢":        nil,
		"an emoji \U0001F600":      nil,
		"just past Latin-1 \u0180": nil,
	} {
		if got := set.typstFontArgs([]byte(markup)); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: args %q, want %q", markup, got, want)
		}
	}
	dropPDFFonts()
	if _, err := os.Stat(set.dir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the font directory outlives the server: %v", err)
	}
}

// Where fc-list finds no file of a family, or does not run, typst reads
// every font as before, so a machine without the families still gets a
// PDF.
func TestPDFFontsFallBack(t *testing.T) {
	stix := filepath.Join(t.TempDir(), "STIXTwoText-Regular.otf")
	os.WriteFile(stix, nil, 0o644)
	for name, list := range map[string]func(string) ([]byte, error){
		"no Iosevka":     fakeFcList(map[string]string{"STIX Two Text": stix + "\t20-7e\n"}),
		"nothing at all": fakeFcList(nil),
		"no fc-list": func(string) ([]byte, error) {
			return nil, errors.New(`exec: "fc-list": executable file not found in $PATH`)
		},
	} {
		set := findPDFFonts(list)
		if set.dir != "" {
			os.RemoveAll(set.dir)
			t.Errorf("%s: fonts in %s", name, set.dir)
		}
		if args := set.typstFontArgs([]byte("text")); args != nil {
			t.Errorf("%s: args %q", name, args)
		}
	}
}

// fc-list's charset reads as spans of code points; what is not hex is
// skipped.
func TestParseCharset(t *testing.T) {
	got := parseCharset("20-7e a0 1f600-1f64f zz 7f-20 \n")
	if want := []runeSpan{{0x20, 0x7e}, {0xa0, 0xa0}, {0x1f600, 0x1f64f}}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %x, want %x", got, want)
	}
}

// On a machine with both families, typst finds them through the links:
// the PDF embeds STIX Two Text and Iosevka.
func TestPDFTakesTheLinkedFonts(t *testing.T) {
	needTypst(t)
	needTool(t, "fc-list")
	needTool(t, "STIX-Two-Text")
	needTool(t, "Iosevka")
	if pdfFontSetNow().dir == "" {
		t.Skip("fc-list finds no STIX Two Text or no Iosevka")
	}
	s, _, dir := serveTree(t)
	useTypst(t, mustLook(t, "typst"))
	os.WriteFile(filepath.Join(dir, "fonts.md"), []byte("Prose and `code`.\n"), 0o644)
	fonts := pdfTool(t, pdfOf(t, s.handler(), "/fonts.md"), "pdffonts", "{}")
	for _, want := range []string{"STIXTwoText", "Iosevka"} {
		if !strings.Contains(fonts, want) {
			t.Errorf("the PDF lacks %s:\n%s", want, fonts)
		}
	}
}
