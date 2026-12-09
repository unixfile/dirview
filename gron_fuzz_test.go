package dirview

import (
	"encoding/json"
	"testing"
)

// gron reads JSON as encoding/json does: it accepts a document exactly
// when json.Valid does, and never panics. Run it with go test -fuzz, eg
// go test -run '^$' -fuzz '^FuzzGron$' -fuzztime 60s .
func FuzzGron(f *testing.F) {
	for _, s := range []string{`{"a": [1, -2.5e+3, "xé\n", true, false, null], "b c": {}}`, `[]`, `"\ud800"`, `1.`, `-`, `01`, `{"a":1,}`, "\"\x01\"", `"\x"`, "\"\xff\"", `[1 2]`, ` `, `{"":0}`} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		_, err := gron(b)
		if valid := json.Valid(b); valid != (err == nil) {
			t.Fatalf("%q: json.Valid %v, gron error %v", b, valid, err)
		}
	})
}
