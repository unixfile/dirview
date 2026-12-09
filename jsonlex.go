package dirview

import (
	"strings"

	"github.com/alecthomas/chroma/v2"
)

// jsonTokens lexes JSON as chroma's JSON lexer does. Its rules live in
// chroma's lexers/embedded/json.xml; this follows them, quirks included:
// a value where a key belongs is an error, a comment needs a newline to
// end it, and a number may run on in any script's digits.
func jsonTokens(code string) []chroma.Token {
	j := &jsonLex{lex: newLex(code)}
	s := code
	stack := []jsonState{jsonRoot}
	for i := 0; i < len(s); {
		top := stack[len(stack)-1]
		n, ok := 0, false
		switch top {
		case jsonRoot:
			n, ok = j.value(s, i, &stack)
		case jsonObject:
			n, ok = j.object(s, i, &stack)
		case jsonAttribute:
			if n, ok = j.value(s, i, &stack); ok {
				break
			}
			switch s[i] {
			case ':':
				j.emit(chroma.Punctuation, i, i+1)
				n, ok = 1, true
			case ',':
				j.emit(chroma.Punctuation, i, i+1)
				stack = stack[:len(stack)-1]
				n, ok = 1, true
			case '}':
				j.emit(chroma.Punctuation, i, i+1)
				stack = stack[:len(stack)-2]
				n, ok = 1, true
			}
		case jsonArray:
			if n, ok = j.value(s, i, &stack); ok {
				break
			}
			switch s[i] {
			case ',':
				j.emit(chroma.Punctuation, i, i+1)
				n, ok = 1, true
			case ']':
				j.emit(chroma.Punctuation, i, i+1)
				stack = stack[:len(stack)-1]
				n, ok = 1, true
			}
		}
		if !ok {
			if s[i] == '\n' && top != jsonRoot {
				stack = stack[:1]
				continue
			}
			_, n = runeAt(s, i)
			j.emit(chroma.Error, i, i+n)
		}
		i += n
		if len(stack) == 0 {
			j.emit(chroma.Error, i, len(s))
			break
		}
	}
	return j.tokens()
}

type jsonLex struct{ lex }

type jsonState uint8

const (
	jsonRoot jsonState = iota
	jsonObject
	jsonAttribute
	jsonArray
)

// spaceOrComment is the whitespace and comment states.
func (j *jsonLex) spaceOrComment(s string, i int) (int, bool) {
	if e := spaceEnd(s, i); e > i {
		j.emit(chroma.Text, i, e)
		return e - i, true
	}
	if strings.HasPrefix(s[i:], "//") {
		if k := strings.IndexByte(s[i+2:], '\n'); k >= 0 {
			e := i + 2 + k + 1
			j.emit(chroma.CommentSingle, i, e)
			return e - i, true
		}
	}
	return 0, false
}

// value is the value state: a simple value, or the start of an object
// or array.
func (j *jsonLex) value(s string, i int, stack *[]jsonState) (int, bool) {
	if e := spaceEnd(s, i); e > i {
		j.emit(chroma.Text, i, e)
		return e - i, true
	}
	// A constant is one of three words with a word boundary after it. It
	// is matched by prefix, not by reading the whole word first, since a
	// value that is not a constant moves on one rune at a time: reading a
	// long run of letters once per rune took quadratic time.
	if isIdentStart(s[i]) {
		for _, w := range [...]string{"true", "false", "null"} {
			e := i + len(w)
			if !strings.HasPrefix(s[i:], w) {
				continue
			}
			if r, _ := runeAt(s, e); e < len(s) && bWord(r) {
				continue
			}
			j.emit(chroma.KeywordConstant, i, e)
			return e - i, true
		}
	}
	if t, e := jsonNumber(s, i); e >= 0 {
		j.emit(t, i, e)
		return e - i, true
	}
	if s[i] == '"' {
		if e := tsString(s, i); e >= 0 {
			j.emit(chroma.LiteralStringDouble, i, e)
			return e - i, true
		}
	}
	if n, ok := j.spaceOrComment(s, i); ok {
		return n, ok
	}
	switch s[i] {
	case '{':
		j.emit(chroma.Punctuation, i, i+1)
		*stack = append(*stack, jsonObject)
		return 1, true
	case '[':
		j.emit(chroma.Punctuation, i, i+1)
		*stack = append(*stack, jsonArray)
		return 1, true
	}
	return 0, false
}

// object is the objectvalue state, where keys go.
func (j *jsonLex) object(s string, i int, stack *[]jsonState) (int, bool) {
	if n, ok := j.spaceOrComment(s, i); ok {
		return n, ok
	}
	switch s[i] {
	case '"':
		if e := tsString(s, i); e >= 0 {
			j.emit(chroma.NameTag, i, e)
			*stack = append(*stack, jsonAttribute)
			return e - i, true
		}
	case '}':
		j.emit(chroma.Punctuation, i, i+1)
		*stack = (*stack)[:len(*stack)-1]
		return 1, true
	}
	return 0, false
}

// jsonNumber matches the float rule, then the integer rule, at i:
// -?(0|[1-9]\d*) and a fraction, an exponent or both for a float.
func jsonNumber(s string, i int) (chroma.TokenType, int) {
	k := i
	if k < len(s) && s[k] == '-' {
		k++
	}
	if k >= len(s) {
		return chroma.None, -1
	}
	switch {
	case s[k] == '0':
		k++
	case s[k] >= '1' && s[k] <= '9':
		k = digitsEnd(s, k+1)
	default:
		return chroma.None, -1
	}
	exp := func(e int) int {
		if e >= len(s) || s[e] != 'e' && s[e] != 'E' {
			return -1
		}
		e++
		if e < len(s) && (s[e] == '+' || s[e] == '-') {
			e++
		}
		if d := digitsEnd(s, e); d > e {
			return d
		}
		return -1
	}
	if k < len(s) && s[k] == '.' {
		if f := digitsEnd(s, k+1); f > k+1 {
			if e := exp(f); e >= 0 {
				return chroma.LiteralNumberFloat, e
			}
			return chroma.LiteralNumberFloat, f
		}
	}
	if e := exp(k); e >= 0 {
		return chroma.LiteralNumberFloat, e
	}
	return chroma.LiteralNumberInteger, k
}
