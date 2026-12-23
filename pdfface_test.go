package dirview

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

// testFace is a face of a collection a test makes.
type testFace struct{ family, style string }

// iosevkaFaces are the four faces a PDF uses, among others, with one of
// them twice.
var iosevkaFaces = []testFace{
	{"Iosevka Thin", "Regular"}, {"Iosevka", "Regular"}, {"Iosevka", "Italic"}, {"Iosevka Term", "Bold"},
	{"Iosevka", "Bold"}, {"Iosevka", "Regular"}, {"Iosevka", "Bold Italic"},
}

// testCollection is an OpenType collection of faces. Each has a glyf
// table of its own, whose text names the face's place, a head and a name
// table.
func testCollection(faces []testFace) []byte {
	be := binary.BigEndian
	out := be.AppendUint32([]byte("ttcf\x00\x01\x00\x00"), uint32(len(faces)))
	offs := len(out)
	out = append(out, make([]byte, 4*len(faces))...)
	for i, f := range faces {
		var records, text []byte
		for id, s := range []string{f.family, f.style} {
			from := len(text)
			for _, u := range utf16.Encode([]rune(s)) {
				text = be.AppendUint16(text, u)
			}
			for _, v := range []int{3, 1, 0x409, id + 1, len(text) - from, from} {
				records = be.AppendUint16(records, uint16(v))
			}
		}
		name := append([]byte{0, 0, 0, 2, 0, 30}, append(records, text...)...)
		tables := []struct {
			tag  string
			data []byte
		}{{"glyf", []byte("outlines " + string(rune('0'+i)))}, {"head", bytes.Repeat([]byte{7}, 54)}, {"name", name}}
		be.PutUint32(out[offs+4*i:], uint32(len(out)))
		out = append(out, 0, 1, 0, 0, 0, 3, 0, 32, 0, 1, 0, 16)
		dir := len(out)
		out = append(out, make([]byte, 16*len(tables))...)
		for k, t := range tables {
			e := out[dir+16*k:]
			copy(e, t.tag)
			be.PutUint32(e[4:], 99)
			be.PutUint32(e[8:], uint32(len(out)))
			be.PutUint32(e[12:], uint32(len(t.data)))
			out = append(out, t.data...)
			for len(out)%4 != 0 {
				out = append(out, 0)
			}
		}
	}
	return out
}

// useFaceDir keeps the cut faces in a directory of the test's own.
func useFaceDir(t *testing.T) string {
	t.Helper()
	old, dir := pdfFaceDir, filepath.Join(t.TempDir(), "fonts")
	pdfFaceDir = func() (string, error) { return dir, nil }
	t.Cleanup(func() { pdfFaceDir = old })
	return dir
}

// The four faces come out of a collection as fonts of their own: the
// first of each style in the family Iosevka, its tables unchanged and its
// checksum right.
func TestCutFaces(t *testing.T) {
	useFaceDir(t)
	src := filepath.Join(t.TempDir(), "Iosevka.ttc")
	os.WriteFile(src, testCollection(iosevkaFaces), 0o644)
	files, err := cutFaces(src)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []struct{ file, glyf string }{
		{"Iosevka Regular.otf", "outlines 1"}, {"Iosevka Bold.otf", "outlines 4"},
		{"Iosevka Italic.otf", "outlines 2"}, {"Iosevka Bold Italic.otf", "outlines 6"},
	} {
		if got := filepath.Base(files[i]); got != want.file {
			t.Errorf("file %d is %s, want %s", i, got, want.file)
		}
		b, err := os.ReadFile(files[i])
		if err != nil {
			t.Fatal(err)
		}
		if got := fontSum(b); len(b)%4 != 0 || got != 0xB1B0AFBA {
			t.Errorf("%s: %d bytes with checksum %x", want.file, len(b), got)
		}
		c := collection{bytes.NewReader(b), int64(len(b))}
		f, err := c.face(0)
		if err != nil {
			t.Fatal(err)
		}
		family, style, err := c.names(f)
		if err != nil || family != "Iosevka" || style+".otf" != strings.TrimPrefix(want.file, "Iosevka ") {
			t.Errorf("%s: names %q %q, %v", want.file, family, style, err)
		}
		for _, table := range f.tables {
			data, err := c.read(int64(table.off), int64(table.length))
			if err != nil || table.off%4 != 0 || table.sum != 99 {
				t.Errorf("%s: table %+v: %v", want.file, table, err)
			}
			if table.tag == "glyf" && string(data) != want.glyf {
				t.Errorf("%s: glyf %q, want %q", want.file, data, want.glyf)
			}
		}
	}
}

// The copies are made once for a collection, and again after an install
// changes its modification time. Nothing half made stays behind.
func TestCutFacesOnce(t *testing.T) {
	dir := useFaceDir(t)
	src := filepath.Join(t.TempDir(), "Iosevka.ttc")
	os.WriteFile(src, testCollection(iosevkaFaces), 0o644)
	first, err := cutFaces(src)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(first[0], []byte("kept"), 0o600)
	if again, err := cutFaces(src); err != nil || again[0] != first[0] {
		t.Fatalf("again %q, %v; want %q", again, err, first)
	}
	if b, _ := os.ReadFile(first[0]); string(b) != "kept" {
		t.Error("a second call cut the faces again")
	}
	os.Chtimes(src, time.Time{}, time.Unix(1700000000, 0))
	if later, err := cutFaces(src); err != nil || later[0] == first[0] {
		t.Errorf("after an install %q, %v", later, err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 2 {
		t.Errorf("the cache holds %v, want one directory per collection", entries)
	}
}

// A font that is no collection, or lacks one of the four, is left as it
// is; a damaged collection is an error, never a crash.
func TestCutFacesRefuses(t *testing.T) {
	useFaceDir(t)
	whole := testCollection(iosevkaFaces)
	huge := bytes.Clone(whole)
	binary.BigEndian.PutUint32(huge[8:], 1<<32-1)
	for name, c := range map[string]struct {
		data    []byte
		noFaces bool
	}{
		"empty":           {nil, true},
		"one font":        {[]byte("\x00\x01\x00\x00 and its tables"), true},
		"no bold italic":  {testCollection(iosevkaFaces[:6]), true},
		"header alone":    {whole[:8], false},
		"cut short":       {whole[:len(whole)/2], false},
		"faces past 2^31": {huge, false},
	} {
		src := filepath.Join(t.TempDir(), "font.ttc")
		os.WriteFile(src, c.data, 0o644)
		if files, err := cutFaces(src); err == nil || errors.Is(err, errNoFaces) != c.noFaces {
			t.Errorf("%s: %q, %v", name, files, err)
		}
	}
}

// The font set links the cut faces in the collection's place, finds them
// again after the cache is deleted, and links the collection itself where
// the cache cannot be written.
func TestPDFFontsLinkTheCutFaces(t *testing.T) {
	dir := useFaceDir(t)
	src := t.TempDir()
	stix, iosevka := filepath.Join(src, "STIXTwoText-Regular.otf"), filepath.Join(src, "Iosevka.ttc")
	os.WriteFile(stix, []byte("stix"), 0o644)
	os.WriteFile(iosevka, testCollection(iosevkaFaces), 0o644)
	old := fcList
	t.Cleanup(func() { fcList = old; dropPDFFonts() })
	fcList = fakeFcList(map[string]string{"STIX Two Text": stix + "\t20-7e\n", "Iosevka": iosevka + "\t20-7e\n"})
	links := func() string {
		var out []string
		entries, _ := os.ReadDir(pdfFontSetNow().dir)
		for _, e := range entries {
			out = append(out, e.Name())
		}
		return strings.Join(out, ", ")
	}
	const cut = "0-STIXTwoText-Regular.otf, 1-Iosevka Regular.otf, 2-Iosevka Bold.otf, 3-Iosevka Italic.otf, 4-Iosevka Bold Italic.otf"
	dropPDFFonts()
	if got := links(); got != cut {
		t.Errorf("links %s", got)
	}
	before := pdfFontSetNow()
	os.RemoveAll(dir)
	if got := links(); got != cut {
		t.Errorf("after the cache was deleted, links %s", got)
	}
	if !allFiles(pdfFontSetNow().files) {
		t.Error("the links lead nowhere")
	}
	if _, err := os.Stat(before.dir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the old links stay: %v", err)
	}
	dropPDFFonts()
	os.RemoveAll(dir)
	os.WriteFile(dir, nil, 0o600) // a file where the cache should be
	if got, want := links(), "0-STIXTwoText-Regular.otf, 1-Iosevka.ttc"; got != want {
		t.Errorf("without a cache, links %s, want %s", got, want)
	}
}

// A cache that lost a face, eg to a cleaner, is cut again in place.
func TestCutFacesMendsAGap(t *testing.T) {
	dir := useFaceDir(t)
	src := filepath.Join(t.TempDir(), "Iosevka.ttc")
	os.WriteFile(src, testCollection(iosevkaFaces), 0o644)
	first, err := cutFaces(src)
	if err != nil {
		t.Fatal(err)
	}
	os.Remove(first[3])
	again, err := cutFaces(src)
	if err != nil {
		t.Fatal(err)
	}
	if !allFiles(again) {
		t.Errorf("faces still missing: %q", again)
	}
	if left, _ := os.ReadDir(dir); len(left) != 1 {
		t.Errorf("left beside the faces: %v", left)
	}
}
