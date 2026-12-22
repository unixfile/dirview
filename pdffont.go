package dirview

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// pdfFamilies are the font families the PDF's markup names.
var pdfFamilies = []string{"STIX Two Text", "Iosevka"}

// fcTimeout bounds the one fc-list run that finds a family's files.
const fcTimeout = 10 * time.Second

// fcList lists the files of a font family, one line each: the file's
// path, a tab and the characters it draws, as fc-list prints its charset.
// Tests replace it.
var fcList = func(family string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), fcTimeout)
	defer cancel()
	return exec.CommandContext(ctx, "fc-list", "-f", "%{file}\t%{charset}\n", ":family="+family).Output()
}

// runeSpan is a span of code points, both ends included.
type runeSpan struct{ lo, hi rune }

// pdfFontSet is where typst finds the PDF's fonts. typst reads every font
// on the machine when it starts, which takes about 400 ms; reading only
// the two families takes a tenth of that.
type pdfFontSet struct {
	dir   string     // a link to each of the families' files, or "" to read every font
	files []string   // the files the links lead to
	draws []runeSpan // what the families draw together, in order and apart
}

// pdfFonts holds the server's font set, found when a PDF first asks for
// it and removed when the server stops.
var pdfFonts struct {
	sync.Mutex
	found bool
	set   pdfFontSet
}

// pdfFontSetNow is the server's font set, found on the first call, and
// again when a file it links to is gone, eg after the user deleted the
// cache or a font.
func pdfFontSetNow() pdfFontSet {
	pdfFonts.Lock()
	defer pdfFonts.Unlock()
	if pdfFonts.found && !allFiles(pdfFonts.set.files) {
		os.RemoveAll(pdfFonts.set.dir)
		pdfFonts.found = false
	}
	if !pdfFonts.found {
		pdfFonts.set, pdfFonts.found = findPDFFonts(fcList), true
	}
	return pdfFonts.set
}

// dropPDFFonts removes the font set's directory; the next PDF finds the
// fonts again.
func dropPDFFonts() {
	pdfFonts.Lock()
	defer pdfFonts.Unlock()
	if pdfFonts.set.dir != "" {
		os.RemoveAll(pdfFonts.set.dir)
	}
	pdfFonts.set, pdfFonts.found = pdfFontSet{}, false
}

// findPDFFonts finds the files of pdfFamilies through list and links each
// into a directory of its own, Iosevka's collection as the four faces cut
// out of it. Where a family has no file, or the
// directory cannot be made, the set has no directory, and typst reads
// every font as before, so a machine without the families still gets a
// PDF.
func findPDFFonts(list func(family string) ([]byte, error)) pdfFontSet {
	var files []string
	var draws []runeSpan
	for _, family := range pdfFamilies {
		out, err := list(family)
		if err != nil {
			logInfo("typst reads every font for a PDF, since fc-list cannot find %s: %v", family, err)
			return pdfFontSet{}
		}
		n := 0
		for _, line := range strings.Split(string(out), "\n") {
			file, charset, _ := strings.Cut(line, "\t")
			if !filepath.IsAbs(file) {
				continue
			}
			n++
			if !slices.Contains(files, file) {
				files = append(files, file)
			}
			draws = append(draws, parseCharset(charset)...)
		}
		if n == 0 {
			logInfo("typst reads every font for a PDF, since fc-list finds no %s", family)
			return pdfFontSet{}
		}
	}
	files = withCutFaces(files)
	dir, err := os.MkdirTemp("", progName+"-fonts-")
	if err != nil {
		logErr("E%d: typst reads every font for a PDF, since it cannot link the fonts: %v", errnoOf(err), err)
		return pdfFontSet{}
	}
	// Two families may hold files of one name, so each link starts with
	// its number. typst knows a font by its extension, so the link keeps
	// it.
	for i, file := range files {
		if err := os.Symlink(file, filepath.Join(dir, strconv.Itoa(i)+"-"+filepath.Base(file))); err != nil {
			os.RemoveAll(dir)
			logErr("E%d: typst reads every font for a PDF, since it cannot link the fonts: %v", errnoOf(err), err)
			return pdfFontSet{}
		}
	}
	logInfo("typst reads %d font files for a PDF, of %s", len(files), strings.Join(pdfFamilies, " and "))
	return pdfFontSet{dir: dir, files: files, draws: mergeSpans(draws)}
}

// withCutFaces puts the four faces of pdfMono in the place of the
// collection they come in. Where they cannot be cut or kept, the
// collection stays, and a PDF only takes longer.
func withCutFaces(files []string) []string {
	for i, file := range files {
		faces, err := cutFaces(file)
		if err == nil {
			return slices.Concat(files[:i], faces, files[i+1:])
		}
		if !errors.Is(err, errNoFaces) {
			logErr("E%d: typst reads all of %s for a PDF, since its faces cannot be cut out: %v", errnoOf(err), file, err)
		}
	}
	return files
}

// parseCharset reads fc-list's charset, hex code points and spans of
// them apart by spaces, eg "20-7e a0 2010-2027". It skips what it cannot
// read.
func parseCharset(s string) []runeSpan {
	var out []runeSpan
	for _, f := range strings.Fields(s) {
		a, b, ok := strings.Cut(f, "-")
		if !ok {
			b = a
		}
		lo, err1 := strconv.ParseUint(a, 16, 32)
		hi, err2 := strconv.ParseUint(b, 16, 32)
		if err1 == nil && err2 == nil && lo <= hi {
			out = append(out, runeSpan{rune(lo), rune(hi)})
		}
	}
	return out
}

// mergeSpans sorts spans and joins those that touch or overlap.
func mergeSpans(spans []runeSpan) []runeSpan {
	slices.SortFunc(spans, func(a, b runeSpan) int { return int(a.lo - b.lo) })
	var out []runeSpan
	for _, s := range spans {
		if n := len(out); n > 0 && s.lo <= out[n-1].hi+1 {
			out[n-1].hi = max(out[n-1].hi, s.hi)
			continue
		}
		out = append(out, s)
	}
	return out
}

// lacks is the first character of markup outside ASCII that the set's
// fonts do not draw, or -1 when they draw it all.
func (f pdfFontSet) lacks(markup []byte) rune {
	for i := 0; i < len(markup); {
		if markup[i] < utf8.RuneSelf {
			i++
			continue
		}
		r, n := utf8.DecodeRune(markup[i:])
		i += n
		if _, ok := slices.BinarySearchFunc(f.draws, r, func(s runeSpan, r rune) int {
			switch {
			case s.hi < r:
				return -1
			case s.lo > r:
				return 1
			}
			return 0
		}); !ok {
			return r
		}
	}
	return -1
}

// typstFontArgs are the arguments that point typst at the set's fonts
// alone, or none, so typst reads every font: where the set has no
// directory, or where markup holds a character its fonts do not draw,
// eg a CJK character or an emoji, which typst takes from another font on
// the machine.
func (f pdfFontSet) typstFontArgs(markup []byte) []string {
	if f.dir == "" {
		return nil
	}
	if r := f.lacks(markup); r >= 0 {
		logInfo("typst reads every font for this PDF, since %s draw no U+%04X", strings.Join(pdfFamilies, " and "), r)
		return nil
	}
	return []string{"--ignore-system-fonts", "--font-path", f.dir}
}
