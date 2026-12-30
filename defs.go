package dirview

import "strings"

// A code page colours a function's name where the function is defined,
// not where it is called. Most lexers give the function class to
// definitions alone; Go's, Zig's and C's give it to calls too. For those
// a defMarker gives every name that is not a definition the class of a
// call, ca, which shows only when the colour menu says full: in Go and
// Zig the first name after func or fn, before any { or line end, is a
// definition, and in C a name outside every brace.
type defMarker struct {
	rule  byte // 0 keeps every name, 'k' the name after a keyword, 'd' a name at depth 0
	armed bool // 'k': a keyword came and no name yet
	depth int  // 'd': braces open
}

func newDefMarker(lang string) defMarker {
	switch lang {
	case "go", "zig":
		return defMarker{rule: 'k'}
	case "c":
		return defMarker{rule: 'd'}
	}
	return defMarker{}
}

// class is the class of a token of class c and text v: c, or ca for a
// function's name that is not its definition.
func (d *defMarker) class(c, v string) string {
	switch d.rule {
	case 'k':
		switch {
		case c == "fu":
			if !d.armed {
				return "ca"
			}
			d.armed = false
		case c == "kw" && (v == "func" || v == "fn"):
			d.armed = true
		case strings.ContainsAny(v, "{\n") && c != "st" && c != "co":
			d.armed = false
		}
	case 'd':
		switch {
		case c == "op":
			d.depth = max(0, d.depth+strings.Count(v, "{")-strings.Count(v, "}"))
		case c == "fu" && d.depth > 0:
			return "ca"
		}
	}
	return c
}
