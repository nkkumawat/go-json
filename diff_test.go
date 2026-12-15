package fastjson

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/rand"
	"reflect"
	"testing"
	"time"
)

func sameErrClass(t *testing.T, ctx string, got, want error) bool {
	t.Helper()
	if (got == nil) != (want == nil) {
		t.Errorf("%s: error mismatch\n got: %v\nwant: %v", ctx, got, want)
		return false
	}
	if want == nil {
		return true
	}
	wt, gt := reflect.TypeOf(want), reflect.TypeOf(got)
	if wt == reflect.TypeFor[*json.SyntaxError]() {
		if gt != reflect.TypeFor[*SyntaxError]() {
			t.Errorf("%s: want syntax error, got %T: %v (std: %v)", ctx, got, got, want)
			return false
		}
		return true
	}
	if wt != gt {
		// Errors produced with fmt.Errorf / errors.New compare by class only.
		t.Errorf("%s: error type mismatch\n got: %T %v\nwant: %T %v", ctx, got, got, want, want)
		return false
	}
	if w, ok := want.(*json.UnmarshalTypeError); ok {
		g := got.(*UnmarshalTypeError)
		// encoding/json reports the pointer type for top-level TextUnmarshaler
		// mismatches; accept one level of pointer difference.
		sameType := g.Type == w.Type || (w.Type.Kind() == reflect.Pointer && w.Type.Elem() == g.Type)
		if g.Value != w.Value || !sameType || g.Field != w.Field || g.Struct != w.Struct {
			t.Errorf("%s: type error mismatch\n got: %+v\nwant: %+v", ctx, *g, *w)
			return false
		}
	}
	return true
}

func isSyntaxErr(err error) bool {
	_, ok := err.(*json.SyntaxError)
	return ok
}

// TestDifferentialRandom marshals random values of a wide struct with both
// encoders, then decodes the result with both decoders.
func TestDifferentialRandom(t *testing.T) {
	iters := 3000
	if testing.Short() {
		iters = 300
	}
	r := rand.New(rand.NewSource(1))
	for i := 0; i < iters; i++ {
		var v all
		fillRandom(r, reflect.ValueOf(&v).Elem(), 4)

		want, werr := json.Marshal(v)
		got, gerr := Marshal(v)
		if !sameErrClass(t, "marshal value", gerr, werr) {
			t.Fatalf("iter %d", i)
		}
		wantP, werrP := json.Marshal(&v)
		gotP, gerrP := Marshal(&v)
		if !sameErrClass(t, "marshal pointer", gerrP, werrP) {
			t.Fatalf("iter %d", i)
		}
		if werr != nil || werrP != nil {
			continue
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("iter %d: marshal(value) mismatch\n got: %s\nwant: %s", i, firstDiff(got, want), firstDiff(want, got))
		}
		if !bytes.Equal(gotP, wantP) {
			t.Fatalf("iter %d: marshal(pointer) mismatch\n got: %s\nwant: %s", i, firstDiff(gotP, wantP), firstDiff(wantP, gotP))
		}

		// Options variants must stay valid JSON and decode identically.
		fast, err := Fast.Marshal(&v)
		if err != nil || !json.Valid(fast) {
			t.Fatalf("iter %d: Fast.Marshal invalid: %v\n%s", i, err, fast)
		}

		for _, doc := range [][]byte{wantP, fast} {
			var a, b all
			werr := json.Unmarshal(doc, &b)
			gerr := Unmarshal(doc, &a)
			if !sameErrClass(t, "unmarshal", gerr, werr) {
				t.Fatalf("iter %d\n%s", i, doc)
			}
			if !reflect.DeepEqual(a, b) {
				ja, _ := json.Marshal(a)
				jb, _ := json.Marshal(b)
				t.Fatalf("iter %d: unmarshal mismatch\n got: %s\nwant: %s", i, firstDiff(ja, jb), firstDiff(jb, ja))
			}
			var c all
			if err := UnmarshalFromString(string(doc), &c); (err == nil) != (werr == nil) || !reflect.DeepEqual(c, b) {
				t.Fatalf("iter %d: UnmarshalFromString mismatch: %v", i, err)
			}
			var z all
			if err := (Options{ZeroCopy: true}).Unmarshal(bytes.Clone(doc), &z); (err == nil) != (werr == nil) || !reflect.DeepEqual(z, b) {
				t.Fatalf("iter %d: ZeroCopy mismatch: %v", i, err)
			}

			var x, y any
			werr = json.Unmarshal(doc, &y)
			gerr = Unmarshal(doc, &x)
			if !sameErrClass(t, "unmarshal any", gerr, werr) || !reflect.DeepEqual(x, y) {
				t.Fatalf("iter %d: unmarshal any mismatch", i)
			}
			// Re-encode the dynamic value.
			wj, _ := json.Marshal(y)
			gj, err := Marshal(x)
			if err != nil || !bytes.Equal(gj, wj) {
				t.Fatalf("iter %d: marshal any mismatch (%v)\n got: %s\nwant: %s", i, err, firstDiff(gj, wj), firstDiff(wj, gj))
			}
		}
	}
}

func firstDiff(a, b []byte) string {
	i := 0
	for i < len(a) && i < len(b) && a[i] == b[i] {
		i++
	}
	lo, hi := i-60, i+60
	if lo < 0 {
		lo = 0
	}
	if hi > len(a) {
		hi = len(a)
	}
	return "…" + string(a[lo:hi]) + "…"
}

// decodeTargets lists the destination types every hand-written document is
// decoded into.
func decodeTargets() []func() any {
	return []func() any{
		func() any { return new(any) },
		func() any { return new(bool) },
		func() any { return new(int) },
		func() any { return new(int8) },
		func() any { return new(uint8) },
		func() any { return new(uint64) },
		func() any { return new(int64) },
		func() any { return new(float32) },
		func() any { return new(float64) },
		func() any { return new(string) },
		func() any { return new(*int) },
		func() any { return new([]int) },
		func() any { return new([]string) },
		func() any { return new([]any) },
		func() any { return new([]byte) },
		func() any { return new([2]int) },
		func() any { return new(map[string]int) },
		func() any { return new(map[string]string) },
		func() any { return new(map[string]any) },
		func() any { return new(map[int]string) },
		func() any { return new(map[textVal]int) },
		func() any { return new(map[float64]int) },
		func() any { return new(small) },
		func() any { return new(*small) },
		func() any { return new(node) },
		func() any { return new(json.Number) },
		func() any { return new(json.RawMessage) },
		func() any { return new(valMarshaler) },
		func() any { return new(ptrMarshaler) },
		func() any { return new(textVal) },
		func() any {
			return new(struct {
				A, B int
				C    string
				D    []int
				E    map[string]int
				F    *small
				G    any
				a    int
			})
		},
		func() any {
			return new(struct {
				S int     `json:",string"`
				T string  `json:",string"`
				P *bool   `json:",string"`
				F float32 `json:",string"`
			})
		},
		func() any { return new(chan int) },
		func() any { return new(func()) },
		func() any { v := any(&small{X: 7}); return &v },
		func() any { v := []int{9, 9, 9, 9}; return &v },
		func() any { v := map[string]int{"keep": 1}; return &v },
		func() any { v := map[string]any{"keep": 1}; return &v },
		func() any { v := small{X: 1, Y: "keep"}; return &v },
		func() any { x := 5; v := &x; return &v },
	}
}

var decodeDocs = []string{
	// literals and scalars
	`null`, `true`, `false`, `0`, `-0`, `1`, `-1`, `127`, `128`, `-128`, `-129`, `255`, `256`, `65536`,
	`9223372036854775807`, `9223372036854775808`, `-9223372036854775808`, `-9223372036854775809`,
	`18446744073709551615`, `18446744073709551616`, `123456789012345678901234567890`,
	`1.5`, `-1.5`, `1.0`, `1e2`, `1E2`, `1e+2`, `1e-2`, `0.1`, `0.000001`, `1e400`, `-1e400`, `1e-400`,
	`3.4028235e38`, `3.5e38`, `1.7976931348623157e308`, `1.8e308`, `4.9e-324`, `2.2250738585072014e-308`,
	`0.30000000000000004`, `9007199254740993`, `1.00000000000000011102230246251565404236316680908203125`,
	`123456789.123456789e-5`, `0e0`, `0E+0`, `0.0`, `1e22`, `1e23`, `8.5e-23`, `12345678901234567890.5`,
	`""`, `"a"`, `"hello world, this is a longer string with more than eight bytes"`,
	`"\""`, `"\\"`, `"\/"`, `"\b\f\n\r\t"`, `"\u0041"`, `"\u00e9"`, `"\ud83d\ude00"`, `"\ud83d"`, `"\ud83dx"`,
	`"\ud83d\u0041"`, `"\ude00"`, `"\uD83D\uDE00"`, `"é日本😀"`, "\"\xff\"", "\"a\xc3\"", "\"\xed\xa0\x80\"",
	`"12"`, `"1.5"`, `"true"`, `"null"`, `"aGVsbG8="`, `"aGVsbG8"`, `"!!!"`, `"1<>2"`, `"x<>y"`, `"ptr5"`, `" 12"`,
	`"\u0000"`, `"\u2028"`, `"<>&"`,
	// arrays
	`[]`, `[ ]`, `[1]`, `[1,2]`, `[1,2,3]`, `[1, 2, 3, 4, 5]`, `["a","b"]`, `[1,"a",null,true,{}]`, `[null]`,
	`[[]]`, `[[1],[2,3]]`, `[{"x":1},{"x":2,"y":"z"}]`, `[1.5]`, `[300]`, `[-1]`, `["a"]`, `[true]`,
	// objects
	`{}`, `{ }`, `{"a":1}`, `{"a":1,"b":2}`, `{"x":1,"y":"s"}`, `{"X":2,"Y":"upper"}`, `{"x":null,"y":null}`,
	`{"x":"str"}`, `{"x":1.5}`, `{"x":[1]}`, `{"x":{}}`, `{"y":5}`, `{"x":1,"x":2}`, `{"unknown":{"deep":[1,2,{"a":null}]},"x":3}`,
	`{"1":"a","2":"b"}`, `{"-1":"a"}`, `{"1.5":"a"}`, `{"a":"b"}`, `{"a":null}`, `{"a":{"b":{"c":1}}}`,
	`{"1<>2":3}`, `{"bad":3}`, `{"val":5}`, `{"val":"x"}`, `{"\u0078":4}`, `{"x\u0000":4}`, `{"é":1,"É":2}`,
	`{"A":1,"B":2,"C":"c","D":[1,2],"E":{"k":1},"F":{"x":1},"G":[1,"2"],"a":9}`,
	`{"a":1,"b":2,"c":"c","d":[1,2],"e":{"k":1},"f":null,"g":null}`,
	`{"A":"x","B":true,"C":1,"D":{},"E":[],"F":1,"G":{"a":[]}}`,
	`{"S":"12","T":"\"q\"","P":"true","F":"1.5"}`, `{"S":12,"T":"q","P":true,"F":1.5}`,
	`{"S":"x","T":"q","P":"maybe","F":"1e999"}`, `{"S":null,"T":null,"P":null,"F":null}`, `{"S":"","P":"null"}`,
	`{"val":1,"children":[{"val":2,"children":[{"val":3}]}],"next":{"val":4},"meta":{"k":{"val":5},"n":null}}`,
	`{"val":1,"children":null,"next":null,"meta":null}`,
	`{"keep":2,"new":3}`, `{"x":8}`,
	// whitespace
	" \t\r\n{ \"x\" : 1 , \"y\" : \"s\" } \n", " [ 1 , 2 ] ", " null ", "\n1\n",
	// malformed
	``, ` `, `nul`, `nulll`, `tru`, `truee`, `fals`, `falsee`, `n`, `t`, `f`, `-`, `+1`, `01`, `1.`, `.5`, `1e`, `1e+`, `--1`, `1.5.5`, `1ee2`,
	`0x10`, `NaN`, `Infinity`, `-Infinity`, `1 2`, `1,`, `"`, `"abc`, `"abc\`, `"\x"`, `"\u12"`, `"\u12g4"`, "\"\n\"", "\"\x01\"", `'a'`,
	`[`, `]`, `[1`, `[1,`, `[1,]`, `[,1]`, `[1 2]`, `[1,,2]`, `[1}`, `{`, `}`, `{"a"`, `{"a":`, `{"a":1`, `{"a":1,`, `{"a":1,}`,
	`{,}`, `{a:1}`, `{"a" 1}`, `{"a":1 "b":2}`, `{"a":1]`, `{1:2}`, `{"a":}`, `{"a"::1}`, `[1]]`, `{}{}`, `{"a":1}x`, `nullx`, `"a""b"`,
	`{"x":1,"y":}`, `{"x":tru}`, `[1,2,nul]`, `{"x":"abc}`, `{"a":{"b":[1,2,{"c":}]}}`, `[1e]`, `{"x":-}`, "\xef\xbb\xbf{}", `/* c */ 1`,
	`{"x":1}}`, `[[[[[[[[[[`, `{"a":[{"b":`, "{\"a\"\x00:1}", `{"x": 01}`, `{"x": 1.}`, `[-]`, `[1.e2]`, `["\ud83d\ud83d"]`,
}

func TestDifferentialDecode(t *testing.T) {
	for _, doc := range decodeDocs {
		for ti, mk := range decodeTargets() {
			want, got := mk(), mk()
			werr := json.Unmarshal([]byte(doc), want)
			gerr := Unmarshal([]byte(doc), got)
			ctx := "doc " + doc + " into " + reflect.TypeOf(want).String()
			if !sameErrClass(t, ctx, gerr, werr) {
				continue
			}
			if isSyntaxErr(werr) {
				continue // std leaves the target untouched; we may have filled it partially
			}
			if reflect.TypeOf(want).Elem().Kind() == reflect.Func || reflect.TypeOf(want).Elem().Kind() == reflect.Chan {
				continue
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("%s (target #%d): value mismatch\n got: %#v\nwant: %#v", ctx, ti, reflect.ValueOf(got).Elem().Interface(), reflect.ValueOf(want).Elem().Interface())
			}
			// String input must behave identically.
			got2 := mk()
			gerr2 := UnmarshalFromString(doc, got2)
			if (gerr2 == nil) != (gerr == nil) || !reflect.DeepEqual(got2, got) {
				t.Errorf("%s: UnmarshalFromString differs from Unmarshal: %v vs %v", ctx, gerr2, gerr)
			}
		}
		if got, want := Valid([]byte(doc)), json.Valid([]byte(doc)); got != want {
			t.Errorf("Valid(%q) = %v, want %v", doc, got, want)
		}
	}
}

func TestDifferentialEncodeEdge(t *testing.T) {
	one := 1
	var nilPtr *small
	var nilMap map[string]int
	var nilSlice []int
	var nilIface any
	pm := ptrMarshaler{N: 3}
	vals := []any{
		nil, true, false, 0, -1, int8(-128), uint64(1<<64 - 1), 1.5, float32(0.1), 1e21, 1e-7, 1e20, 123456789.0, float32(16777216), float32(1e10),
		"", "plain", "<script>&amp;</script>", "  ", "\x00\x1f\x7f", "\xff\xfe", "日本語😀", "a\"b\\c/d",
		[]byte(nil), []byte{}, []byte("hello"), [3]byte{1, 2, 3}, []int(nil), []int{}, []int{1, 2}, [0]int{}, []string{"a", "<"},
		nilPtr, nilMap, nilSlice, nilIface, &one, &nilPtr,
		map[string]int{}, map[string]int{"b": 1, "a": 2, "<": 3}, map[int]string{2: "b", 1: "a", -5: "n"}, map[uint8]int{9: 1, 10: 2},
		map[string]any{"z": nil, "a": []any{1, "x"}, "m": map[string]any{"k": 1.5}},
		map[namedString]int{"b": 1, "a": 2}, map[textVal]string{{1, 2}: "x", {0, 5}: "y"},
		map[string]small{"k": {X: 1}}, map[string]*small{"k": {X: 1}, "n": nil}, map[string][]int{"a": {1}}, map[bool]int{true: 1},
		map[string]string{"k": "<v>", "a": "b"}, map[string]float64{"k": 1.5, "a": 2}, map[string]bool{"k": true, "a": false},
		map[string]int64{"k": 5, "a": 2}, namedMap{"x": 1},
		small{}, small{X: 1, Y: "y"}, &small{X: 2}, []small{{X: 1}}, []*small{nil, {X: 1}},
		struct{}{}, struct{ a int }{1}, struct{ A int }{1}, struct{ A any }{}, struct{ A any }{small{X: 1}},
		valMarshaler{N: 1}, &valMarshaler{N: 2}, []valMarshaler{{3}}, map[string]valMarshaler{"a": {4}},
		pm, &pm, []ptrMarshaler{{5}}, map[string]ptrMarshaler{"a": {6}}, struct{ P ptrMarshaler }{pm}, &struct{ P ptrMarshaler }{pm},
		[1]ptrMarshaler{{7}}, &[1]ptrMarshaler{{7}}, struct{ P *ptrMarshaler }{}, struct{ P *ptrMarshaler }{&pm},
		textVal{1, 2}, &textVal{3, 4}, textPtr{"x"}, &textPtr{"y"}, []textPtr{{"z"}}, struct{ T textPtr }{textPtr{"w"}},
		errMarshaler{}, badMarshaler{}, []any{errMarshaler{}}, map[string]any{"a": badMarshaler{}},
		json.Number("1.50"), json.Number(""), json.Number("abc"), json.RawMessage(nil), json.RawMessage(`{ "a" : [1, 2] }`), json.RawMessage(`{`),
		struct{ R json.RawMessage }{}, struct{ R *json.RawMessage }{},
		make(chan int), func() {}, complex(1, 2), struct{ C chan int }{}, struct {
			C chan int `json:",omitempty"`
		}{}, map[string]chan int{"a": nil},
		[]any{make(chan int)}, map[float64]int{1: 1}, map[struct{ A int }]int{{1}: 1},
		directStruct{}, directStruct{P: &one}, directMap{M: map[string]int{"a": 1}}, directArr{&one}, &directStruct{P: &one},
		[]any{directStruct{P: &one}, directMap{}, directArr{}, &one, nilPtr},
		namedString("ns"), namedInt(5), namedSlice{1}, namedSlice(nil),
		struct{ time.Duration }{5}, struct{ S fmt.Stringer }{}, struct{ S fmt.Stringer }{time.Duration(3)},
		struct{ E error }{}, struct{ E error }{errors.New("x")},
		struct {
			A int `json:"a,omitempty"`
			B int `json:"b,omitempty"`
		}{},
		struct {
			*small
			Z int
		}{},
		struct {
			*small
			Z int
		}{small: &small{X: 4}},
		struct {
			small
			X string // shadows small.X
		}{small{X: 1, Y: "y"}, "outer"},
		struct {
			small
			Embedded // X is ambiguous between small.X ("x") and Embedded.X: different names, both kept
		}{},
		struct {
			F1 float64     `json:",string"`
			I1 *int        `json:",string"`
			I2 *int        `json:",string"`
			S  string      `json:",string"`
			N  json.Number `json:",string"`
			B  bool        `json:",string"`
		}{F1: 1.5, I2: &one, S: `a"<b`, N: "7", B: true},
		math.Inf(1), math.NaN(), float32(math.Inf(-1)), []float64{math.NaN()}, map[string]float64{"a": math.Inf(1)}, struct{ F float64 }{math.NaN()},
		time.Time{}, time.Date(2024, 2, 29, 23, 59, 59, 999999999, time.UTC), time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC),
		&[]*[]int{{1}, nil}, [][]string{{"a"}, nil, {}}, [2][2]int{{1, 2}, {3, 4}},
		any(any(any(5))), []any{nil, any(nil), (*int)(nil)},
	}
	for i, v := range vals {
		want, werr := json.Marshal(v)
		got, gerr := Marshal(v)
		ctx := fmt.Sprintf("#%d %T", i, v)
		if !sameErrClass(t, ctx, gerr, werr) {
			continue
		}
		if werr != nil {
			if gerr.Error() != werr.Error() {
				t.Logf("%s: error text differs: %q vs std %q", ctx, gerr, werr)
			}
			continue
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s: mismatch\n got: %s\nwant: %s", ctx, got, want)
		}
		// AppendMarshal and MarshalToString agree with Marshal.
		ap, err := AppendMarshal([]byte("prefix"), v)
		if err != nil || string(ap) != "prefix"+string(want) {
			t.Errorf("%s: AppendMarshal = %s, %v", ctx, ap, err)
		}
		if s, err := MarshalToString(v); err != nil || s != string(want) {
			t.Errorf("%s: MarshalToString = %s, %v", ctx, s, err)
		}
		wi, _ := json.MarshalIndent(v, ">", "  ")
		gi, err := MarshalIndent(v, ">", "  ")
		if err != nil || !bytes.Equal(gi, wi) {
			t.Errorf("%s: MarshalIndent mismatch (%v)\n got: %s\nwant: %s", ctx, err, gi, wi)
		}
	}
}
