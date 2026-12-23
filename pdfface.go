package dirview

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"unicode/utf16"
)

// pdfMono is the family cut out of its collection. Its release is one
// file of some 480 MB, which typst reads whole for each PDF.
const pdfMono = "Iosevka"

// pdfStyles are the faces a PDF uses, as a font's name table calls them.
var pdfStyles = []string{"Regular", "Bold", "Italic", "Bold Italic"}

// pdfFaceDir is where the faces cut out of collections are kept, in a
// directory per collection. Every server on the machine uses them. Tests
// replace it.
var pdfFaceDir = func() (string, error) {
	d, err := cacheDir()
	return filepath.Join(d, "fonts"), err
}

// errNoFaces says that a font file is no collection, or lacks one of
// pdfStyles, so typst reads it as it is.
var errNoFaces = errors.New("no collection with the four faces")

// cutFaces gives a file for each of pdfStyles, cut out of the collection
// file. A collection is known by its size and modification time, so a
// font install costs one copy, and later servers find it.
func cutFaces(file string) ([]string, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	magic := make([]byte, 4)
	if _, err := f.ReadAt(magic, 0); err != nil || string(magic) != "ttcf" {
		return nil, errNoFaces
	}
	root, err := pdfFaceDir()
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(root, fmt.Sprintf("%d-%d", info.Size(), info.ModTime().UnixNano()))
	var out []string
	for _, style := range pdfStyles {
		out = append(out, filepath.Join(dir, pdfMono+" "+style+".otf"))
	}
	if allFiles(out) {
		return out, nil
	}
	c := collection{f, info.Size()}
	faces, err := c.faces(pdfMono)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, err
	}
	// The faces appear under their name all at once and whole, so another
	// server never links half a file.
	tmp, err := os.MkdirTemp(root, ".new-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	for i, style := range pdfStyles {
		if err := c.cut(faces[style], filepath.Join(tmp, filepath.Base(out[i]))); err != nil {
			return nil, err
		}
	}
	// A crash after the rename must not lose a face's name either.
	if err := syncDir(tmp); err != nil {
		return nil, err
	}
	// The rename fails where another server came first; its copy serves. A
	// copy that lacks a face, eg after a cleaner's run, makes way.
	if err := os.Rename(tmp, dir); err != nil && !allFiles(out) {
		old, err := os.MkdirTemp(root, ".old-")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(old)
		if err := os.Rename(dir, filepath.Join(old, "faces")); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		if err := os.Rename(tmp, dir); err != nil && !allFiles(out) {
			return nil, err
		}
	}
	logInfo("cut the four faces a PDF uses out of %s into %s", file, dir)
	return out, nil
}

// syncDir writes the names in dir to the disk.
func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}

// allFiles reports whether every path leads to a regular file.
func allFiles(paths []string) bool {
	for _, p := range paths {
		if info, err := os.Stat(p); err != nil || !info.Mode().IsRegular() {
			return false
		}
	}
	return true
}

// collection is an OpenType collection: several fonts in one file, which
// share tables. Only the parts asked for are read.
type collection struct {
	r    io.ReaderAt
	size int64
}

// face is one font of a collection: its 12-byte header and its tables.
type face struct {
	head   []byte
	tables []fontTable
}

// fontTable is one entry of a font's table directory.
type fontTable struct {
	tag              string
	sum, off, length uint32
}

// read is n bytes of the file at off, which its own fields give, so both
// are checked against the file's size.
func (c collection) read(off, n int64) ([]byte, error) {
	if off < 0 || n < 0 || off+n > c.size {
		return nil, fmt.Errorf("font collection: %d bytes at %d lie outside the file", n, off)
	}
	b := make([]byte, n)
	_, err := io.ReadFull(io.NewSectionReader(c.r, off, n), b)
	return b, err
}

// faces finds the face of family for each of pdfStyles. A collection may
// hold one twice; the first counts.
func (c collection) faces(family string) (map[string]face, error) {
	h, err := c.read(0, 12)
	if err != nil {
		return nil, err
	}
	offs, err := c.read(12, 4*int64(binary.BigEndian.Uint32(h[8:])))
	if err != nil {
		return nil, err
	}
	found := map[string]face{}
	for ; len(offs) > 0; offs = offs[4:] {
		f, err := c.face(int64(binary.BigEndian.Uint32(offs)))
		if err != nil {
			return nil, err
		}
		fam, style, err := c.names(f)
		if err != nil {
			return nil, err
		}
		if _, ok := found[style]; fam == family && !ok {
			found[style] = f
		}
	}
	for _, style := range pdfStyles {
		if _, ok := found[style]; !ok {
			return nil, errNoFaces
		}
	}
	return found, nil
}

// face reads the header and table directory at off.
func (c collection) face(off int64) (face, error) {
	head, err := c.read(off, 12)
	if err != nil {
		return face{}, err
	}
	dir, err := c.read(off+12, 16*int64(binary.BigEndian.Uint16(head[4:])))
	if err != nil {
		return face{}, err
	}
	f := face{head: head}
	for ; len(dir) > 0; dir = dir[16:] {
		f.tables = append(f.tables, fontTable{string(dir[:4]),
			binary.BigEndian.Uint32(dir[4:]), binary.BigEndian.Uint32(dir[8:]), binary.BigEndian.Uint32(dir[12:])})
	}
	return f, nil
}

// names is a face's family and style, names 1 and 2 of its name table in
// Windows' English. There a family has at most the four styles of
// pdfStyles; a face of another weight or width has a family of its own,
// eg "Iosevka Thin".
func (c collection) names(f face) (family, style string, err error) {
	for _, t := range f.tables {
		if t.tag != "name" {
			continue
		}
		b, err := c.read(int64(t.off), int64(t.length))
		if err != nil {
			return "", "", err
		}
		if len(b) < 6 {
			break
		}
		count, text := int(binary.BigEndian.Uint16(b[2:])), int(binary.BigEndian.Uint16(b[4:]))
		for i := 0; i < count && 18+12*i <= len(b); i++ {
			var v [6]int // platform, encoding, language, name, length, offset
			for k := range v {
				v[k] = int(binary.BigEndian.Uint16(b[6+12*i+2*k:]))
			}
			from, to := text+v[5], text+v[5]+v[4]
			if v[0] != 3 || v[1] != 1 || v[2] != 0x409 || to > len(b) {
				continue
			}
			switch v[3] {
			case 1:
				family = utf16Text(b[from:to])
			case 2:
				style = utf16Text(b[from:to])
			}
		}
	}
	return family, style, nil
}

// utf16Text reads big-endian UTF-16.
func utf16Text(b []byte) string {
	var u []uint16
	for ; len(b) >= 2; b = b[2:] {
		u = append(u, binary.BigEndian.Uint16(b))
	}
	return string(utf16.Decode(u))
}

// cut writes f as a font file of its own: its header, its table directory
// with the new offsets, and its tables, each on a multiple of four bytes.
// The head table holds a checksum over the file, so it is set anew.
func (c collection) cut(f face, file string) error {
	dir := append([]byte(nil), f.head...)
	off := uint32(12 + 16*len(f.tables))
	for _, t := range f.tables {
		dir = append(dir, t.tag...)
		dir = binary.BigEndian.AppendUint32(dir, t.sum)
		dir = binary.BigEndian.AppendUint32(dir, off)
		dir = binary.BigEndian.AppendUint32(dir, t.length)
		off += (t.length + 3) &^ 3
	}
	out, err := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer out.Close()
	if _, err := out.Write(dir); err != nil {
		return err
	}
	sum, at, adjust := fontSum(dir), int64(len(dir)), int64(-1)
	for _, t := range f.tables {
		b, err := c.read(int64(t.off), int64(t.length))
		if err != nil {
			return err
		}
		if t.tag == "head" && len(b) >= 12 {
			adjust = at + 8
			clear(b[8:12])
		}
		for len(b)%4 != 0 {
			b = append(b, 0)
		}
		if _, err := out.Write(b); err != nil {
			return err
		}
		sum += fontSum(b)
		at += int64(len(b))
	}
	if adjust >= 0 {
		if _, err := out.WriteAt(binary.BigEndian.AppendUint32(nil, 0xB1B0AFBA-sum), adjust); err != nil {
			return err
		}
	}
	// A crash after the rename must not leave an empty face in the cache.
	if err := out.Sync(); err != nil {
		return err
	}
	return out.Close()
}

// fontSum adds b up as big-endian 32-bit numbers, OpenType's checksum.
func fontSum(b []byte) uint32 {
	var sum uint32
	for ; len(b) >= 4; b = b[4:] {
		sum += binary.BigEndian.Uint32(b)
	}
	return sum
}
