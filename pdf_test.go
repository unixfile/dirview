package dirview

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/png"
	"math"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// useTypst makes typst report prog as installed, or missing when prog is
// "".
func useTypst(t *testing.T, prog string) {
	t.Helper()
	old := typst
	typst = func() (string, error) {
		if prog == "" {
			return "", errors.New("not found")
		}
		return prog, nil
	}
	t.Cleanup(func() { typst = old })
}

// A Markdown page offers its PDF beside raw only while typst is
// installed, in a menu of the pages it comes on. Without typst, ?pdf says
// what is missing and where to get it. A code page has no PDF.
func TestPDFLinkFollowsTypst(t *testing.T) {
	s, _, _ := serveTree(t)
	h := s.handler()
	link := `<details class="pdf"><summary title="save this page as PDF, typeset by typst">pdf</summary><span>` +
		`<a href="?pdf=a4" title="A4, for print">a4</a><a href="?pdf=screen" title="133 mm wide, for reading on a screen">screen</a></span></details>`

	useTypst(t, "/usr/bin/typst")
	if body := get(h, "/index.md").Body.String(); !strings.Contains(body, `<a href="?raw">raw</a>`+link) {
		t.Errorf("no pdf link beside raw:\n%s", body)
	}
	if body := get(h, "/a/b.go").Body.String(); strings.Contains(body, link) {
		t.Errorf("a code page links a PDF:\n%s", body)
	}

	useTypst(t, "")
	if body := get(h, "/index.md").Body.String(); strings.Contains(body, link) {
		t.Errorf("pdf link without typst:\n%s", body)
	}
	rec := get(h, "/index.md?pdf")
	if rec.Code != http.StatusNotImplemented || !strings.Contains(rec.Body.String(), "typst is not installed; install it from https://github.com/typst/typst/releases to save a page as PDF") {
		t.Errorf("?pdf without typst: %d\n%s", rec.Code, rec.Body)
	}
	// ?pdf on a code page is the code page.
	if rec := get(h, "/a/b.go?pdf"); rec.Code != http.StatusOK || rec.Header().Get("Content-Type") == "application/pdf" {
		t.Errorf("?pdf on code: %d %s", rec.Code, rec.Header().Get("Content-Type"))
	}
}

// A share offers no PDF, since each visitor would start typst.
func TestSharedPageOffersNoPDF(t *testing.T) {
	s, tr, _ := serveTree(t)
	s.shared, tr.shared = true, true
	useTypst(t, "/usr/bin/typst")
	h := s.handler()
	if body := get(h, "/index.md").Body.String(); strings.Contains(body, `href="?pdf`) {
		t.Errorf("a share links a PDF:\n%s", body)
	}
	if rec := get(h, "/index.md?pdf"); rec.Code != http.StatusForbidden {
		t.Errorf("?pdf on a share: %d", rec.Code)
	}
}

// onePixel is a PNG of one pixel.
var onePixel = func() []byte {
	var b bytes.Buffer
	png.Encode(&b, image.NewGray(image.Rect(0, 0, 1, 1)))
	return b.Bytes()
}()

// needTypst skips a test where typst is not installed.
func needTypst(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("typst"); err != nil {
		t.Skip("typst is not installed")
	}
}

// pdfOf asks h for path as PDF and fails unless a PDF comes back.
func pdfOf(t *testing.T, h http.Handler, path string) []byte {
	t.Helper()
	rec := get(h, path+"?pdf")
	b := rec.Body.Bytes()
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/pdf" || !bytes.HasPrefix(b, []byte("%PDF-")) {
		t.Fatalf("%s?pdf: %d %s\n%.400s", path, rec.Code, rec.Header().Get("Content-Type"), b)
	}
	return b
}

// pdfTool runs a poppler tool on pdf, named in args by "{}", or skips
// where the tool is missing.
func pdfTool(t *testing.T, pdf []byte, tool string, args ...string) string {
	t.Helper()
	if _, err := exec.LookPath(tool); err != nil {
		t.Skipf("%s is not installed", tool)
	}
	f := filepath.Join(t.TempDir(), "doc.pdf")
	os.WriteFile(f, pdf, 0o644)
	args = slices.Clone(args)
	args[slices.Index(args, "{}")] = f
	out, err := exec.Command(tool, args...).CombinedOutput()
	if err != nil {
		t.Fatalf("%s: %v\n%s", tool, err, out)
	}
	return string(out)
}

// Code and tables keep the text column, as on the page: a code line of
// 99 columns fills the column exactly, on A4 and on the screen page, and
// starts at its left edge, as a short block and the prose do. A table's
// text takes the code's size, the column's width over 49.5.
func TestPDFBlocksKeepTheColumn(t *testing.T) {
	needTypst(t)
	s, _, dir := serveTree(t)
	useTypst(t, mustLook(t, "typst"))
	long := strings.Repeat("x", 99)
	doc := "Prose words.\n\n```\n" + long + "\n```\n\n```\nshort\n```\n\n| tablecell | b |\n|---|---|\n| c | d |\n"
	if err := os.WriteFile(filepath.Join(dir, "wide.md"), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	h := s.handler()
	word := regexp.MustCompile(`<word xMin="([0-9.]+)" yMin="([0-9.]+)" xMax="([0-9.]+)" yMax="([0-9.]+)">([^<]*)</word>`)
	for _, c := range []struct {
		query        string
		left, column float64 // the text column's left edge and width, in points
	}{
		{"pdf=a4", 47 * pdfMM, 116 * pdfMM},
		{"pdf=screen", 8 * pdfMM, 117 * pdfMM},
	} {
		rec := get(h, "/wide.md?"+c.query)
		if rec.Code != http.StatusOK {
			t.Fatalf("?%s: %d\n%.400s", c.query, rec.Code, rec.Body)
		}
		boxes := map[string][4]float64{}
		for _, m := range word.FindAllStringSubmatch(pdfTool(t, rec.Body.Bytes(), "pdftotext", "-bbox", "{}", "-"), -1) {
			var b [4]float64
			for i := range b {
				b[i], _ = strconv.ParseFloat(m[i+1], 64)
			}
			boxes[m[5]] = b
		}
		near := func(a, b float64) bool { return math.Abs(a-b) < 0.5 }
		for _, w := range []string{"Prose", "short", long, "tablecell"} {
			if b := boxes[w]; !near(b[0], c.left) && !(w == "tablecell" && b[0] > c.left && b[0] < c.left+8) {
				t.Errorf("?%s: %.10s starts at %v, want the column's %v", c.query, w, b[0], c.left)
			}
		}
		if b := boxes[long]; !near(b[2]-b[0], c.column) {
			t.Errorf("?%s: the 99-column line is %v wide, want the column's %v", c.query, b[2]-b[0], c.column)
		}
		// A word's box is as high as its font size in STIX, so the table's
		// serif shows the code size against the prose's 12 pt.
		if cell := boxes["tablecell"]; !near(cell[3]-cell[1], c.column/49.5) {
			t.Errorf("?%s: a table's text is %v high, want the code size %v", c.query, cell[3]-cell[1], c.column/49.5)
		}
	}
}

// Every doc in testdata/typst typesets, and the PDF reads as the doc: each
// mark typst would take as markup arrives as text.
func TestPDFTypesets(t *testing.T) {
	needTypst(t)
	s, _, dir := serveTree(t)
	os.MkdirAll(filepath.Join(dir, "notes"), 0o755)
	docs, _ := filepath.Glob(filepath.Join("testdata", "typst", "*.md"))
	for _, doc := range docs {
		b, _ := os.ReadFile(doc)
		os.WriteFile(filepath.Join(dir, "notes", filepath.Base(doc)), b, 0o644)
	}
	os.WriteFile(filepath.Join(dir, "notes", "dot.png"), onePixel, 0o644)
	h := s.handler()
	for _, doc := range docs {
		pdfOf(t, h, "/notes/"+filepath.Base(doc))
	}
	if got := get(h, "/notes/text.md?pdf").Header().Get("Content-Disposition"); got != "attachment; filename*=UTF-8''text.pdf" {
		t.Errorf("Content-Disposition %q", got)
	}
	words := strings.Join(strings.Fields(pdfTool(t, pdfOf(t, h, "/notes/text.md"), "pdftotext", "{}", "-")), " ")
	for _, want := range []string{
		`! " # $ % & ’ ( ) * + , - . / : ; < = > ? @ [ \ ] ^ _ ` + "`" + ` { | } ~ and *escaped*.`,
		"“Quotes” and ‘single’, a – dash, a — rule and dots…",
		"© & A B \uFFFD &nosuch; AT&T",
		"= not a heading, - not a list, + not one, / not a term 1. starts a line",
		"A #hash, $math$, @ref, <label>, // comment and https://example.org/ in text.",
	} {
		if !strings.Contains(words, want) {
			t.Errorf("the PDF lacks %q:\n%s", want, words)
		}
	}
}

// The PDF takes images from the tree alone, each once however often the
// doc shows it. An image typst cannot read leaves the PDF without images
// rather than without a PDF.
func TestPDFImagesComeFromTheTree(t *testing.T) {
	needTypst(t)
	s, _, dir := serveTree(t)
	os.MkdirAll(filepath.Join(dir, "notes"), 0o755)
	os.WriteFile(filepath.Join(dir, "notes", "dot.png"), onePixel, 0o644)
	os.WriteFile(filepath.Join(dir, "notes", "bad.png"), []byte("\x89PNG\r\n\x1a\nnot a png"), 0o644)
	os.WriteFile(filepath.Join(dir, "notes", "fake.png"), []byte("plain text"), 0o644)
	os.WriteFile(filepath.Join(dir, "notes", "two.md"), []byte("![a](dot.png) ![b](dot.png) ![fake](fake.png) ![rooted](/etc/x.png) ![outside](../../x.png)\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "notes", "bad.md"), []byte("![a](dot.png) and ![broken](bad.png)\n"), 0o644)
	h := s.handler()

	pdf := pdfOf(t, h, "/notes/two.md")
	if shown, stored := pdfImages(t, pdf); shown != 2 || stored != 1 {
		t.Errorf("%d images shown from %d stored, want 2 from 1", shown, stored)
	}
	if words := strings.Fields(pdfTool(t, pdf, "pdftotext", "{}", "-")); strings.Join(words, " ") != "fake rooted outside" {
		t.Errorf("the descriptions of images left out: %q", words)
	}
	pdf = pdfOf(t, h, "/notes/bad.md")
	if shown, _ := pdfImages(t, pdf); shown != 0 {
		t.Errorf("%d images in a PDF whose image is broken", shown)
	}
	if words := strings.Fields(pdfTool(t, pdf, "pdftotext", "{}", "-")); strings.Join(words, " ") != "a and broken" {
		t.Errorf("the descriptions: %q", words)
	}
}

// pdfImages counts the images a PDF shows, and the image objects it
// stores, as pdfimages lists them.
func pdfImages(t *testing.T, pdf []byte) (shown, stored int) {
	t.Helper()
	lines := strings.Split(strings.TrimSpace(pdfTool(t, pdf, "pdfimages", "-list", "{}")), "\n")
	objects := map[string]bool{}
	for _, line := range lines[2:] {
		// page num type width height color comp bpc enc interp object ID ...
		if f := strings.Fields(line); len(f) > 11 {
			objects[f[10]+" "+f[11]] = true
		}
	}
	return len(lines) - 2, len(objects)
}

// imageFormat reads an image's format from its bytes, and SVG from its
// name and text.
func TestImageFormat(t *testing.T) {
	for _, c := range []struct {
		name string
		b    []byte
		want string
	}{
		{"a.png", onePixel, "png"},
		{"a.jpeg", []byte("\xff\xd8\xff\xe0rest"), "jpg"},
		{"a", []byte("GIF89a..."), "gif"},
		{"a.gif", []byte("GIF87a..."), "gif"},
		{"a.webp", []byte("RIFF\x00\x00\x00\x00WEBPVP8 "), "webp"},
		{"a.svg", []byte(`<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg"/>`), "svg"},
		{"A.SVG", []byte(`<svg/>`), "svg"},
		{"a.txt", []byte(`<svg/>`), ""},
		{"a.svg", []byte("<svg\x00"), ""},
		{"a.png", []byte("plain"), ""},
		{"a.bmp", []byte("BM...."), ""},
	} {
		if got := imageFormat(c.name, c.b); got != c.want {
			t.Errorf("%s %q: %q, want %q", c.name, c.b, got, c.want)
		}
	}
}

// pdfKeysOf reads the custom keys of a PDF's document info, as pdfinfo
// lists them.
func pdfKeysOf(t *testing.T, pdf []byte) map[string]string {
	t.Helper()
	keys := map[string]string{}
	for _, line := range strings.Split(pdfTool(t, pdf, "pdfinfo", "-custom", "{}"), "\n") {
		if k, v, ok := strings.Cut(line, ":"); ok {
			keys[k] = strings.TrimSpace(v)
		}
	}
	return keys
}

// A saved PDF embeds one file, the doc's source byte for byte under its
// own name as Markdown, and names where the source lies in git, its
// SHA-256, when drvu typeset it and which build did. origin's password
// stays out.
func TestPDFCarriesItsSource(t *testing.T) {
	needTypst(t)
	s, dir := repoTree(t)
	name := "Ärende \"q\" (1).md"
	src := []byte("# Ärende\r\n\r\nA line with CRLF and a tab\there.\n")
	os.WriteFile(filepath.Join(dir, "a", name), src, 0o644)
	commitAll(t, dir, "Add the case")
	if out, err := exec.Command("git", "-C", dir, "remote", "add", "origin", "https://u:secret@example.org/r.git").CombinedOutput(); err != nil {
		t.Fatalf("git remote: %v\n%s", err, out)
	}
	h := s.handler()
	pdf := pdfOf(t, h, "/a/"+url.PathEscape(name))

	if got := pdfTool(t, pdf, "pdfdetach", "-list", "{}"); got != "1 embedded files\n1: "+name+"\n" {
		t.Errorf("attachments:\n%s", got)
	}
	out := t.TempDir()
	pdfTool(t, pdf, "pdfdetach", "-saveall", "-o", out, "{}")
	if got, err := os.ReadFile(filepath.Join(out, name)); err != nil || !bytes.Equal(got, src) {
		t.Errorf("the embedded file: %q, %v, want %q", got, err, src)
	}
	if !bytes.Contains(pdf, []byte("/Subtype /text#2Fmarkdown")) {
		t.Errorf("the embedded file is not text/markdown")
	}
	pdfTool(t, pdf, "qpdf", "--check", "{}")
	// The header names the repo, the path and the commit, and stays out of
	// the text.
	line := "example.org/r/a/" + name + "@" + head(t, dir, "HEAD")[:7]
	if !bytes.Contains(pdf, []byte(pdfLiteral(winAnsi(line))+" Tj")) {
		t.Errorf("no header %q", line)
	}
	if text := pdfTool(t, pdf, "pdftotext", "{}", "-"); strings.Contains(text, "@"+head(t, dir, "HEAD")[:7]) {
		t.Errorf("the header is in the text:\n%s", text)
	}

	sum := sha256.Sum256(src)
	keys := pdfKeysOf(t, pdf)
	for k, want := range map[string]string{
		"GitURL":           "https://example.org/r.git",
		"GitCommit":        head(t, dir, "HEAD"),
		"GitPath":          "a/" + name,
		"GitDirty":         "false",
		"SourceSHA256":     hex.EncodeToString(sum[:]),
		"GeneratorVersion": progName + " " + buildCommit,
		"Title":            "a/" + name,
		"Creator":          keys["Creator"],
	} {
		if keys[k] != want || want == "" {
			t.Errorf("%s: %q, want %q", k, keys[k], want)
		}
	}
	if _, err := time.Parse(time.RFC3339, keys["Generated"]); err != nil {
		t.Errorf("Generated: %v", err)
	}
	if bytes.Contains(pdf, []byte("secret")) {
		t.Errorf("origin's password is in the PDF")
	}

	os.WriteFile(filepath.Join(dir, "index.md"), []byte("# Changed\n"), 0o644)
	if keys := pdfKeysOf(t, pdfOf(t, h, "/index.md")); keys["GitDirty"] != "true" || keys["GitPath"] != "index.md" {
		t.Errorf("a changed doc: %v", keys)
	}
}

// Outside a repo the PDF names no git, but still its source's sum.
func TestPDFOutsideARepo(t *testing.T) {
	needTypst(t)
	s, _, _ := serveTree(t)
	keys := pdfKeysOf(t, pdfOf(t, s.handler(), "/index.md"))
	for _, k := range []string{"GitURL", "GitCommit", "GitPath", "GitDirty"} {
		if v, ok := keys[k]; ok {
			t.Errorf("%s: %q outside a repo", k, v)
		}
	}
	if len(keys["SourceSHA256"]) != 64 {
		t.Errorf("SourceSHA256: %q", keys["SourceSHA256"])
	}
}

// An empty doc saves as a PDF. typst 0.14.2 panics on an empty
// attachment, so the PDF carries no attachment, and its sum names the
// empty source.
func TestPDFOfAnEmptyDoc(t *testing.T) {
	needTypst(t)
	s, _, dir := serveTree(t)
	os.WriteFile(filepath.Join(dir, "empty.md"), nil, 0o644)
	pdf := pdfOf(t, s.handler(), "/empty.md")
	if got := pdfTool(t, pdf, "pdfdetach", "-list", "{}"); got != "0 embedded files\n" {
		t.Errorf("attachments:\n%s", got)
	}
	sum := sha256.Sum256(nil)
	if keys := pdfKeysOf(t, pdf); keys["SourceSHA256"] != hex.EncodeToString(sum[:]) {
		t.Errorf("SourceSHA256: %q", keys["SourceSHA256"])
	}
}

// A typst that crashes says why: its last line on stderr, not only its
// exit status.
func TestRunTypstNamesACrash(t *testing.T) {
	prog := filepath.Join(t.TempDir(), "typst")
	os.WriteFile(prog, []byte("#!/bin/sh\necho \"thread 'main' panicked at x.rs:1:2:\" >&2\necho 'attempt to divide by zero' >&2\nexit 101\n"), 0o755)
	_, err := runTypst(context.Background(), prog, t.TempDir(), []byte("x"))
	if err == nil || !strings.Contains(err.Error(), "panicked at x.rs:1:2: attempt to divide by zero") {
		t.Errorf("got %v", err)
	}
}

// rawPDF writes a PDF of objs, numbered from 1, with a classic table and
// a trailer that holds the size and the keys in trailer.
func rawPDF(trailer string, objs ...string) []byte {
	var b bytes.Buffer
	b.WriteString("%PDF-1.7\n")
	var offs []int
	for i, o := range objs {
		offs = append(offs, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	x := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for _, o := range offs {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d %s >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, trailer, x)
	return b.Bytes()
}

// testPDF is a PDF of three pages: one without annotations, which takes
// its media box from the page tree, one with an array of them in its
// dictionary, and one whose array is an object of its own.
var testPDF = rawPDF("/Root 1 0 R /Info 6 0 R /ID [<01> <01>]",
	"<< /Type /Catalog /Pages 2 0 R >>",
	"<< /Type /Pages /Kids [3 0 R 4 0 R 5 0 R] /Count 3 /MediaBox [0 0 595 842] >>",
	"<< /Type /Page /Parent 2 0 R >>",
	"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 400] /Annots [8 0 R] >>",
	"<< /Type /Page /Parent 2 0 R /Annots 7 0 R >>",
	"<< /Title (a (b) >> c) /N [1 2] >>",
	"[8 0 R]",
	"<< /Type /Annot /Subtype /Link /Rect [0 0 1 1] >>")

// stampPDF adds the keys to the info and a header annotation to each
// page, which shows and prints, in one update after the bytes it was given, and writes text that
// is not plain ASCII as UTF-16. A second update chains to the first.
func TestStampPDF(t *testing.T) {
	out, err := stampPDF(testPDF, "doc.md", pdfPages[0], []pdfKey{{"K", "Ä (x)"}, {"L", `a\(b`}})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(out, testPDF) {
		t.Fatal("the update changed the bytes before it")
	}
	f, err := readPDF(out)
	if err != nil {
		t.Fatal(err)
	}
	// Nine objects, then a font, an appearance for each of the two page
	// widths and an annotation on each of three pages.
	prev := strconv.Itoa(bytes.LastIndex(testPDF, []byte("\nxref\n")) + 1)
	if got := string(f.trailer.bytes()); got != "<<\n  /Size 15\n  /Root 1 0 R\n  /Info 6 0 R\n  /ID [<01> <01>]\n  /Prev "+prev+"\n>>" {
		t.Errorf("the trailer:\n%s", got)
	}
	_, _, info, err := f.dict("6 0 R")
	if err != nil || info.get("/Title") != "(a (b) >> c)" || info.get("/N") != "[1 2]" || info.get("/K") != "<FEFF00C40020002800780029>" || info.get("/L") != `(a\\\(b)` {
		t.Errorf("the info: %v %q", err, info.bytes())
	}
	for _, c := range []struct {
		page  string
		first string // the annotation before the header's, if any
		width string // the header's width: the page's less two side margins
		// Where the line starts, flush right: the width less 2.7 pt, a
		// Courier character at 4.5 pt, for each of the 6 in doc.md.
		x string
	}{
		{"3 0 R", "", "328.543", "312.343"},
		{"4 0 R", "8 0 R", "243.307", "227.107"}, // too narrow for 47 mm sides, so 10 mm
		{"5 0 R", "8 0 R", "328.543", "312.343"},
	} {
		_, _, page, err := f.dict(c.page)
		if err != nil {
			t.Fatal(err)
		}
		annots := page.get("/Annots")
		if !strings.HasPrefix(annots, "[") {
			_, _, annots, _ = f.object(annots)
		}
		refs, _ := pdfRefs(annots)
		if c.first != "" {
			if len(refs) == 0 || refs[0] != c.first {
				t.Errorf("page %s lost its annotation: %v", c.page, refs)
				continue
			}
			refs = refs[1:]
		}
		if len(refs) != 1 {
			t.Fatalf("page %s: annotations %v", c.page, refs)
		}
		_, _, a, err := f.dict(refs[0])
		if err != nil || a.get("/Subtype") != "/Watermark" || a.get("/F") != "132" || a.get("/P") != c.page {
			t.Errorf("page %s: %v %s", c.page, err, a.bytes())
			continue
		}
		num, gen, _ := pdfRef(strings.TrimSuffix(strings.TrimPrefix(a.get("/AP"), "<< /N "), " >>"))
		off, _ := pdfObject(out, f.xref, num, gen)
		form := string(out[off:])
		form = form[:strings.Index(form, "endstream")]
		if !strings.Contains(form, "/BBox [0 0 "+c.width+" 8]") || !strings.Contains(form, " q 0.6 g BT /F 4.5 Tf "+c.x+" 2 Td (doc.md) Tj") {
			t.Errorf("page %s draws:\n%s", c.page, form)
		}
	}
	pdfTool(t, out, "qpdf", "--check", "{}")
	again, err := stampPDF(out, "doc.md", pdfPages[0], []pdfKey{{"M", "m"}})
	if err != nil {
		t.Fatal(err)
	}
	if f, err := readPDF(again); err != nil {
		t.Error(err)
	} else if _, _, info, _ := f.dict("6 0 R"); info.get("/K") == "" || info.get("/M") != "(m)" {
		t.Errorf("a second update lost the first: %s", info.bytes())
	}
}

// stampPDF refuses a PDF it cannot read rather than write a broken one.
func TestStampPDFRefuses(t *testing.T) {
	good := string(testPDF)
	for _, c := range []struct{ name, pdf string }{
		{"no startxref", "%PDF-1.7\n"},
		{"an xref stream", "%PDF-1.7\n1 0 obj\n<< /Type /XRef >>\nstream\nendstream\nendobj\nstartxref\n9\n%%EOF\n"},
		{"no info", strings.Replace(good, "/Info 6 0 R", "", 1)},
		{"a free info", strings.Replace(good, fmt.Sprintf("%010d 00000 n", strings.Index(good, "6 0 obj")), fmt.Sprintf("%010d 00000 f", strings.Index(good, "6 0 obj")), 1)},
		{"a lying table", strings.Replace(good, fmt.Sprintf("%010d", strings.Index(good, "6 0 obj")), "0000000003", 1)},
		{"a page without a box", strings.Replace(good, " /MediaBox [0 0 595 842]", "", 1)},
		{"a page tree that loops", strings.Replace(good, "/Kids [3 0 R 4 0 R 5 0 R]", "/Kids [2 0 R]", 1)},
	} {
		if _, err := stampPDF([]byte(c.pdf), "doc.md", pdfPages[0], nil); !errors.Is(err, errPDFForm) {
			t.Errorf("%s: %v", c.name, err)
		}
	}
}

// The source line names the repo's host and path without user, port or .git, the
// file's path and git's short hash, marked -dirty where the file differs;
// outside a repo it is the file's name.
func TestPDFSourceLine(t *testing.T) {
	git := func(url, dirty string) []pdfKey {
		keys := []pdfKey{{"GitCommit", "a1b2c3d4e5f6"}, {"GitPath", "doc/page.md"}, {"GitDirty", dirty}}
		if url != "" {
			keys = append(keys, pdfKey{"GitURL", url})
		}
		return keys
	}
	for _, c := range []struct {
		keys []pdfKey
		want string
	}{
		{git("https://github.com/u/r.git", "false"), "github.com/u/r/doc/page.md@a1b2c3d"},
		{git("https://u:secret@github.com/u/r", "true"), "github.com/u/r/doc/page.md@a1b2c3d-dirty"},
		{git("git@github.com:u/r.git", "false"), "github.com/u/r/doc/page.md@a1b2c3d"},
		{git("ssh://git@host.example:22/srv/r.git/", "false"), "host.example/srv/r/doc/page.md@a1b2c3d"},
		{git("/srv/git/r.git", "false"), "/srv/git/r/doc/page.md@a1b2c3d"},
		{git("", "false"), "doc/page.md@a1b2c3d"},
		{[]pdfKey{{"SourceSHA256", "00"}}, "page.md"},
	} {
		if got := pdfSourceLine("notes/page.md", c.keys); got != c.want {
			t.Errorf("%v: %q, want %q", c.keys, got, c.want)
		}
	}
	if got := winAnsi("Ärende → ö"); got != "\xc4rende ? \xf6" {
		t.Errorf("winAnsi: %q", got)
	}
}

// ?pdf=screen gives md2pdf-screen's page, 133 mm wide, with the header
// 8 mm from the right edge and 5 mm down, in the top margin; ?pdf and
// ?pdf=a4 give A4 with the header 47 mm in and 10 mm down. The file's
// name tells the two apart. A page of another name is refused.
func TestPDFPages(t *testing.T) {
	s, _, _ := serveTree(t)
	h := s.handler()
	useTypst(t, "/usr/bin/typst")
	if rec := get(h, "/index.md?pdf=letter"); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `No PDF page is called &#34;letter&#34;; ?pdf= takes a4 or screen`) {
		t.Errorf("?pdf=letter: %d\n%s", rec.Code, rec.Body)
	}
	needTypst(t)
	useTypst(t, mustLook(t, "typst"))
	for _, c := range []struct {
		query, file string
		width       float64 // the page's, in points
		side, top   float64 // the header's distance from the right and top edges, in mm
	}{
		{"pdf", "index.pdf", 595.276, 47, 10},
		{"pdf=a4", "index.pdf", 595.276, 47, 10},
		{"pdf=screen", "index-screen.pdf", 377.008, 8, 5},
	} {
		rec := get(h, "/index.md?"+c.query)
		if rec.Code != http.StatusOK {
			t.Fatalf("?%s: %d\n%.400s", c.query, rec.Code, rec.Body)
		}
		if got := rec.Header().Get("Content-Disposition"); got != "attachment; filename*=UTF-8''"+c.file {
			t.Errorf("?%s: Content-Disposition %q", c.query, got)
		}
		f, err := readPDF(rec.Body.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		_, _, root, _ := f.dict(f.trailer.get("/Root"))
		_, _, pages, _ := f.dict(root.get("/Pages"))
		kids, _ := pdfRefs(pages.get("/Kids"))
		_, _, page, _ := f.dict(kids[0])
		box := page.get("/MediaBox")
		if box == "" {
			box = pages.get("/MediaBox")
		}
		_, _, x1, y1, ok := pdfBox(box)
		if !ok || math.Abs(x1-c.width) > 0.01 {
			t.Errorf("?%s: media box %s, want %v wide", c.query, box, c.width)
		}
		annots, _ := pdfRefs(page.get("/Annots"))
		var rect string
		for _, a := range annots {
			if _, _, d, err := f.dict(a); err == nil && d.get("/Subtype") == "/Watermark" {
				rect = d.get("/Rect")
			}
		}
		_, y0, right, _, ok := pdfBox(rect)
		if !ok || math.Abs(x1-right-c.side*pdfMM) > 0.01 || math.Abs(y1-(y0+2)-c.top*pdfMM) > 0.01 {
			t.Errorf("?%s: the header's rect %s, want %v mm from the right and its baseline %v mm down", c.query, rect, c.side, c.top)
		}
	}
}

// mustLook is the path of prog, which the test needs.
func mustLook(t *testing.T, prog string) string {
	t.Helper()
	p, err := exec.LookPath(prog)
	if err != nil {
		t.Skipf("%s is not installed", prog)
	}
	return p
}
