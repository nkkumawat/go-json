package fastjson

import (
	"bytes"
	"encoding/json"
	"io"
	"math"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"
)

type fuzzTarget struct {
	A   int               `json:"a"`
	B   string            `json:"b"`
	C   float64           `json:"c"`
	D   bool              `json:"d"`
	E   []int             `json:"e"`
	F   map[string]string `json:"f"`
	G   *fuzzTarget       `json:"g"`
	H   any               `json:"h"`
	I   []string          `json:"i"`
	J   [2]uint8          `json:"j"`
	K   json.Number       `json:"k"`
	L   json.RawMessage   `json:"l"`
	M   map[int]float32   `json:"m"`
	N   int8              `json:"n,string"`
	O   []byte            `json:"o"`
	P   *string           `json:"p"`
	Q   []fuzzTarget      `json:"q"`
	R   uint64            `json:"r"`
	S   map[string]any    `json:"s"`
	T   []any             `json:"t"`
	Mix int               `json:"MiX"`
}

func fuzzSeeds(f *testing.F) {
	for _, d := range decodeDocs {
		f.Add([]byte(d))
	}
	f.Add([]byte(`{"a":1,"b":"x","c":1.5,"d":true,"e":[1,2],"f":{"k":"v"},"g":{"a":2},"h":[null,{"z":1}],"i":["s"],"j":[1,2,3],"k":12,"l":{"raw":[1]},"m":{"1":1.5},"n":"5","o":"aGk=","p":"s","q":[{"a":1}],"r":18446744073709551615,"s":{"x":[]},"t":[1,"a"],"mix":3}`))
}

// FuzzUnmarshal checks the decoder, validator, compactor and stream decoder
// against encoding/json on arbitrary input.
func FuzzUnmarshal(f *testing.F) {
	fuzzSeeds(f)
	f.Fuzz(func(t *testing.T, data []byte) {
		wantValid := json.Valid(data)
		if got := Valid(data); got != wantValid {
			t.Fatalf("Valid = %v, std %v", got, wantValid)
		}

		targets := []func() any{
			func() any { return new(any) },
			func() any { return new(fuzzTarget) },
			func() any { return new(map[string]any) },
			func() any { return new([]fuzzTarget) },
			func() any { return new(map[string]fuzzTarget) },
		}
		for _, mk := range targets {
			want, got := mk(), mk()
			werr := json.Unmarshal(data, want)
			gerr := Unmarshal(bytes.Clone(data), got)
			if (werr == nil) != (gerr == nil) {
				t.Fatalf("%T: err = %v, std err = %v", want, gerr, werr)
			}
			_, wSyn := werr.(*json.SyntaxError)
			_, gSyn := gerr.(*SyntaxError)
			if wSyn != gSyn {
				t.Fatalf("%T: err = %v (%T), std err = %v (%T)", want, gerr, gerr, werr, werr)
			}
			if wSyn {
				continue
			}
			if _, ok := werr.(*json.UnmarshalTypeError); werr != nil && !ok {
				continue // hard error mid-way: partial results are unspecified
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("%T: value mismatch\n got: %#v\nwant: %#v", want, got, want)
			}
			// String input and zero-copy mode must agree.
			got2 := mk()
			if err := UnmarshalFromString(string(data), got2); (err == nil) != (gerr == nil) || !reflect.DeepEqual(got2, got) {
				t.Fatalf("%T: UnmarshalFromString disagrees: %v", want, err)
			}
			got3 := mk()
			if err := (Options{ZeroCopy: true}).Unmarshal(bytes.Clone(data), got3); (err == nil) != (gerr == nil) || !reflect.DeepEqual(got3, got) {
				t.Fatalf("%T: ZeroCopy disagrees: %v", want, err)
			}
		}
		if !wantValid {
			return
		}

		// Compact / Indent.
		var wc, gc, wi, gi bytes.Buffer
		json.Compact(&wc, data)
		if err := Compact(&gc, data); err != nil || !bytes.Equal(gc.Bytes(), wc.Bytes()) {
			t.Fatalf("Compact mismatch (%v)\n got %q\nwant %q", err, gc.Bytes(), wc.Bytes())
		}
		json.Indent(&wi, data, "p", " ")
		if err := Indent(&gi, data, "p", " "); err != nil || !bytes.Equal(gi.Bytes(), wi.Bytes()) {
			t.Fatalf("Indent mismatch (%v)\n got %q\nwant %q", err, gi.Bytes(), wi.Bytes())
		}

		// Round trip through the dynamic representation.
		var x any
		if err := Unmarshal(data, &x); err == nil {
			wj, werr := json.Marshal(x)
			gj, gerr := Marshal(x)
			if (werr == nil) != (gerr == nil) || !bytes.Equal(gj, wj) {
				t.Fatalf("re-marshal mismatch (%v / %v)\n got %s\nwant %s", gerr, werr, gj, wj)
			}
			// Stream decoder sees the same single value.
			var y any
			dec := NewDecoder(strings.NewReader(string(data)))
			if err := dec.Decode(&y); err != nil || !reflect.DeepEqual(x, y) {
				t.Fatalf("Decoder mismatch: %v", err)
			}
			if err := dec.Decode(&y); err != io.EOF {
				t.Fatalf("Decoder: want EOF after single value, got %v", err)
			}
			// RawMessage round trip (exercises the marshaler compaction path).
			type wrap struct {
				R json.RawMessage
				P *json.RawMessage
			}
			raw := json.RawMessage(data)
			w1, e1 := json.Marshal(wrap{raw, &raw})
			g1, e2 := Marshal(wrap{raw, &raw})
			if (e1 == nil) != (e2 == nil) || !bytes.Equal(g1, w1) {
				t.Fatalf("RawMessage mismatch (%v / %v)\n got %s\nwant %s", e2, e1, g1, w1)
			}
		}

		// Get must never panic and whatever it returns must be valid JSON.
		for _, p := range [][]string{{"a"}, {"0"}, {"g", "a"}, {"q", "0", "b"}, {"h", "1", "z"}} {
			if v, err := Get(data, p...); err == nil && !json.Valid(v) {
				t.Fatalf("Get(%v) returned invalid JSON %q", p, v)
			}
		}
	})
}

// FuzzMarshal checks encoding of scalars inside structs, maps and
// interfaces against encoding/json.
func FuzzMarshal(f *testing.F) {
	f.Add("hello", int64(1), uint64(2), 1.5, float32(2.5), true, []byte("x"))
	f.Add("<a href=\"x\">& \xff</a>\n\t\x00", int64(math.MinInt64), uint64(math.MaxUint64), 1e21, float32(1e-7), false, []byte{0, 255})
	f.Add("日本語😀é", int64(-1), uint64(0), math.Copysign(0, -1), float32(16777216), true, []byte(nil))
	f.Add(strings.Repeat("a", 100)+"\"", int64(100), uint64(100), 123456789.125, float32(1e10), true, []byte("abc"))
	f.Fuzz(func(t *testing.T, s string, i int64, u uint64, fl float64, f32 float32, b bool, bs []byte) {
		type inner struct {
			S   string  `json:"s"`
			SO  string  `json:"so,omitempty"`
			SQ  string  `json:"sq,string"`
			I   int64   `json:"i"`
			IQ  int64   `json:"iq,string"`
			I32 int32   `json:"i32"`
			I16 int16   `json:"i16"`
			I8  int8    `json:"i8"`
			U   uint64  `json:"u"`
			U32 uint32  `json:"u32"`
			U8  uint8   `json:"u8"`
			F   float64 `json:"f"`
			FQ  float64 `json:"fq,string"`
			F32 float32 `json:"f32"`
			B   bool    `json:"b"`
			BS  []byte  `json:"bs"`
			P   *string `json:"p"`
			N   json.Number
		}
		in := inner{s, s, s, i, i, int32(i), int16(i), int8(i), u, uint32(u), uint8(u), fl, fl, f32, b, bs, &s, json.Number("12")}
		vals := []any{
			in, &in, s, i, u, fl, f32, b, bs,
			map[string]any{s: s, "i": i, "f": fl, "n": nil, "sl": []any{s, fl, b}},
			map[string]string{s: s, "k": s},
			map[string]float64{s: fl},
			map[int64]string{i: s},
			map[uint64]bool{u: b},
			[]string{s, s},
			[]float64{fl},
			[]float32{f32},
			[]inner{in},
			map[string]inner{s: in},
			[2]any{s, fl},
		}
		for _, v := range vals {
			for _, o := range []struct {
				opts Options
				std  func(any) ([]byte, error)
			}{
				{Std, json.Marshal},
				{Options{NoEscapeHTML: true}, func(v any) ([]byte, error) {
					var buf bytes.Buffer
					e := json.NewEncoder(&buf)
					e.SetEscapeHTML(false)
					err := e.Encode(v)
					return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), err
				}},
			} {
				want, werr := o.std(v)
				got, gerr := o.opts.Marshal(v)
				if (werr == nil) != (gerr == nil) {
					t.Fatalf("%T: err = %v, std err = %v", v, gerr, werr)
				}
				if werr == nil && !bytes.Equal(got, want) {
					t.Fatalf("%T: mismatch\n got %s\nwant %s", v, got, want)
				}
			}
		}
		// Whatever we produce must decode back to the same thing.
		out, err := Marshal(in)
		if err != nil {
			return
		}
		var back, wback inner
		gerr := Unmarshal(out, &back)
		werr := json.Unmarshal(out, &wback)
		if (gerr == nil) != (werr == nil) || !reflect.DeepEqual(back, wback) {
			t.Fatalf("round trip mismatch (%v / %v)\n got %+v\nwant %+v", gerr, werr, back, wback)
		}
	})
}

// FuzzGetSet checks the path helpers: they must never panic, must only
// return valid JSON for valid documents, and Set followed by Get must
// return the value that was set.
func FuzzGetSet(f *testing.F) {
	f.Add([]byte(`{"a":{"b":[1,2,{"c":"d"}]},"e":null}`), "a", "b", []byte(`"v"`))
	f.Add([]byte(`[1,[2,3],{"x":{}}]`), "2", "x", []byte(`[true]`))
	f.Add([]byte(` { "k" : 1 } `), "new", "", []byte(`{"z":1}`))
	f.Fuzz(func(t *testing.T, data []byte, k1, k2 string, val []byte) {
		if !utf8.ValidString(k1) || !utf8.ValidString(k2) {
			return // keys are matched byte-exactly after unescaping
		}
		paths := [][]string{{k1}, {k1, k2}, {}}
		valid := json.Valid(data)
		for _, p := range paths {
			if v, err := Get(data, p...); err == nil && valid && !json.Valid(v) {
				t.Fatalf("Get(%q) on valid doc returned invalid %q", p, v)
			}
			if !valid || !json.Valid(val) {
				Set(data, val, p...)
				if len(p) > 0 {
					Delete(data, p...)
				}
				continue
			}
			if out, err := Set(data, val, p...); err == nil {
				if !json.Valid(out) {
					t.Fatalf("Set(%q) produced invalid JSON\n in  %q\n out %q", p, data, out)
				}
				got, err := Get(out, p...)
				if err != nil {
					t.Fatalf("Get after Set(%q): %v\n out %q", p, err, out)
				}
				var a, b any
				json.Unmarshal(got, &a)
				json.Unmarshal(val, &b)
				if !reflect.DeepEqual(a, b) {
					t.Fatalf("Get after Set(%q) = %q, want %q", p, got, val)
				}
			}
			if len(p) > 0 {
				if out, err := Delete(data, p...); err == nil && !json.Valid(out) {
					t.Fatalf("Delete(%q) produced invalid JSON\n in  %q\n out %q", p, data, out)
				}
			}
		}
	})
}
