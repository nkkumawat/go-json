package fastjson

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"strings"
	"sync"
	"testing"
	"testing/iotest"
	"time"
)

func TestInvalidUnmarshalTarget(t *testing.T) {
	var ite *InvalidUnmarshalError
	if err := Unmarshal([]byte(`1`), nil); !errors.As(err, &ite) {
		t.Fatalf("nil target: %v", err)
	}
	if err := Unmarshal([]byte(`1`), 5); !errors.As(err, &ite) {
		t.Fatalf("non-pointer target: %v", err)
	}
	if err := Unmarshal([]byte(`1`), (*int)(nil)); !errors.As(err, &ite) {
		t.Fatalf("nil pointer target: %v", err)
	}
	// encoding/json error values keep working with errors.As.
	var ute *json.UnmarshalTypeError
	var n int
	if err := Unmarshal([]byte(`"x"`), &n); !errors.As(err, &ute) {
		t.Fatalf("type error: %v", err)
	}
}

func TestOptions(t *testing.T) {
	v := map[string]any{"b": "<x>", "a": 1.0}
	got, err := Options{NoEscapeHTML: true}.Marshal(v)
	if err != nil || string(got) != `{"a":1,"b":"<x>"}` {
		t.Fatalf("NoEscapeHTML: %s %v", got, err)
	}
	got, _ = Fast.Marshal(v)
	if s := string(got); s != `{"a":1,"b":"<x>"}` && s != `{"b":"<x>","a":1}` {
		t.Fatalf("Fast: %s", got)
	}

	var x any
	if err := (Options{UseNumber: true}).Unmarshal([]byte(`{"n":12345678901234567890}`), &x); err != nil {
		t.Fatal(err)
	}
	if n := x.(map[string]any)["n"]; n != Number("12345678901234567890") {
		t.Fatalf("UseNumber: %#v", n)
	}

	var s small
	err = Options{DisallowUnknownFields: true}.Unmarshal([]byte(`{"x":1,"zzz":2}`), &s)
	if err == nil || !strings.Contains(err.Error(), `unknown field "zzz"`) {
		t.Fatalf("DisallowUnknownFields: %v", err)
	}
	werr := func() error {
		d := json.NewDecoder(strings.NewReader(`{"x":1,"zzz":2}`))
		d.DisallowUnknownFields()
		return d.Decode(&small{})
	}()
	if werr.Error() != err.Error() {
		t.Fatalf("error text: %q vs std %q", err, werr)
	}
}

func TestZeroCopy(t *testing.T) {
	buf := []byte(`{"y":"hello","x":1}`)
	var s small
	if err := (Options{ZeroCopy: true}).Unmarshal(buf, &s); err != nil {
		t.Fatal(err)
	}
	if s.Y != "hello" {
		t.Fatal(s.Y)
	}
	// The string aliases the buffer: mutating the buffer is visible.
	buf[bytes.Index(buf, []byte("hello"))] = 'J'
	if s.Y != "Jello" {
		t.Fatalf("expected aliasing, got %q", s.Y)
	}
	// Default mode copies.
	buf2 := []byte(`{"y":"hello"}`)
	var s2 small
	Unmarshal(buf2, &s2)
	buf2[6] = 'J'
	if s2.Y != "hello" {
		t.Fatalf("default mode must copy, got %q", s2.Y)
	}
	// Escaped strings are always copied.
	var s3 small
	buf3 := []byte(`{"y":"a\nb"}`)
	(Options{ZeroCopy: true}).Unmarshal(buf3, &s3)
	for i := range buf3 {
		buf3[i] = 'x'
	}
	if s3.Y != "a\nb" {
		t.Fatalf("escaped string corrupted: %q", s3.Y)
	}
}

// mutatingUnmarshaler scribbles over its input, which would fault or corrupt
// string-backed input if it were passed through without a copy.
type mutatingUnmarshaler struct{ S string }

func (m *mutatingUnmarshaler) UnmarshalJSON(b []byte) error {
	m.S = string(b)
	for i := range b {
		b[i] = 'X'
	}
	return nil
}

func TestStringInputIsNeverWritten(t *testing.T) {
	in := strings.Repeat(" ", 1) + `{"A":{"k":[1,2,3]},"B":"tail"}`
	keep := strings.Clone(in)
	var v struct {
		A mutatingUnmarshaler
		B string
	}
	if err := UnmarshalFromString(in, &v); err != nil {
		t.Fatal(err)
	}
	if in != keep || v.A.S != `{"k":[1,2,3]}` || v.B != "tail" {
		t.Fatalf("input modified or wrong result: %q %+v", in, v)
	}
}

func TestDeepNesting(t *testing.T) {
	for _, depth := range []int{100, 9999, 10000, 10001, 200000} {
		arr := strings.Repeat("[", depth) + strings.Repeat("]", depth)
		obj := strings.Repeat(`{"a":`, depth) + "1" + strings.Repeat("}", depth)
		for _, doc := range []string{arr, obj} {
			var a, b any
			werr := json.Unmarshal([]byte(doc), &b)
			gerr := Unmarshal([]byte(doc), &a)
			if (gerr == nil) != (werr == nil) {
				t.Fatalf("depth %d: got %v, std %v", depth, gerr, werr)
			}
			if Valid([]byte(doc)) != json.Valid([]byte(doc)) {
				t.Fatalf("depth %d: Valid mismatch", depth)
			}
			// Typed recursive targets must not overflow the stack either.
			var n node
			var sl [][][]any
			type rec struct{ A *rec }
			var r rec
			_ = Unmarshal([]byte(doc), &n)
			_ = Unmarshal([]byte(doc), &sl)
			if err := Unmarshal([]byte(doc), &r); depth > maxDepth && doc == obj && err == nil {
				t.Fatalf("depth %d: expected depth error for recursive struct", depth)
			}
		}
	}
}

func TestCycleDetection(t *testing.T) {
	type cyc struct {
		Next *cyc
		M    map[string]any
		S    []any
	}
	c := &cyc{}
	c.Next = c
	if _, err := Marshal(c); err == nil {
		t.Fatal("pointer cycle not detected")
	}
	m := map[string]any{}
	m["self"] = m
	if _, err := Marshal(m); err == nil {
		t.Fatal("map cycle not detected")
	}
	s := make([]any, 1)
	s[0] = s
	if _, err := Marshal(s); err == nil {
		t.Fatal("slice cycle not detected")
	}
	// The encoder state must be reusable after a cycle error.
	if b, err := Marshal(map[string]any{"a": []any{1}}); err != nil || string(b) != `{"a":[1]}` {
		t.Fatalf("after cycle: %s %v", b, err)
	}
	// Deep but acyclic structures are fine.
	var head *cyc
	for i := 0; i < 5000; i++ {
		head = &cyc{Next: head}
	}
	want, _ := json.Marshal(head)
	got, err := Marshal(head)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("deep list: %v", err)
	}
}

func TestLargePayload(t *testing.T) {
	type rec struct {
		ID    int               `json:"id"`
		Name  string            `json:"name"`
		Tags  []string          `json:"tags"`
		Attrs map[string]string `json:"attrs"`
		Score float64           `json:"score"`
	}
	recs := make([]rec, 20000)
	for i := range recs {
		recs[i] = rec{ID: i, Name: strings.Repeat("n", i%50), Tags: []string{"a", "b<c>"}, Attrs: map[string]string{"k": "v", "i": strings.Repeat("x", i%7)}, Score: float64(i) / 3}
	}
	want, _ := json.Marshal(recs)
	got, err := Marshal(recs)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("large marshal mismatch: %v", err)
	}
	if len(got) < 1<<20 {
		t.Fatalf("payload too small: %d", len(got))
	}
	var a, b []rec
	if err := Unmarshal(got, &a); err != nil {
		t.Fatal(err)
	}
	json.Unmarshal(got, &b)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("large unmarshal mismatch")
	}
	var x, y any
	Unmarshal(got, &x)
	json.Unmarshal(got, &y)
	if !reflect.DeepEqual(x, y) {
		t.Fatal("large unmarshal(any) mismatch")
	}
	var ib, wb bytes.Buffer
	if err := Indent(&ib, got, "", "\t"); err != nil {
		t.Fatal(err)
	}
	json.Indent(&wb, got, "", "\t")
	if !bytes.Equal(ib.Bytes(), wb.Bytes()) {
		t.Fatal("Indent mismatch")
	}
	var cb, wcb bytes.Buffer
	Compact(&cb, ib.Bytes())
	json.Compact(&wcb, ib.Bytes())
	if !bytes.Equal(cb.Bytes(), wcb.Bytes()) || !bytes.Equal(cb.Bytes(), got) {
		t.Fatal("Compact mismatch")
	}
}

func TestSliceReuseSemantics(t *testing.T) {
	// Existing backing arrays are reused, existing map entries are kept,
	// struct fields missing from the input keep their values.
	a := []small{{X: 1, Y: "keep"}, {X: 2, Y: "keep2"}, {X: 3}}
	b := []small{{X: 1, Y: "keep"}, {X: 2, Y: "keep2"}, {X: 3}}
	doc := []byte(`[{"x":10},{"x":20}]`)
	Unmarshal(doc, &a)
	json.Unmarshal(doc, &b)
	if !reflect.DeepEqual(a, b) || cap(a) != cap(b) {
		t.Fatalf("got %+v cap %d, want %+v cap %d", a, cap(a), b, cap(b))
	}
	var e1, e2 []int
	Unmarshal([]byte(`[]`), &e1)
	json.Unmarshal([]byte(`[]`), &e2)
	if e1 == nil || len(e1) != 0 || !reflect.DeepEqual(e1, e2) {
		t.Fatalf("empty array should give empty non-nil slice: %#v", e1)
	}
}

func TestConcurrent(t *testing.T) {
	type payload struct {
		ID   int
		Name string
		Tags []string
		M    map[string]any
		N    *node
		T    time.Time
	}
	var wg sync.WaitGroup
	for g := 0; g < 16; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 300; i++ {
				p := payload{ID: g*1000 + i, Name: strings.Repeat("x", i%40), Tags: []string{"a", "b"},
					M: map[string]any{"k": float64(i), "s": []any{"x", nil}, "z": map[string]any{"q": true}},
					N: &node{Val: i, Children: []node{{Val: 1}}}, T: time.Unix(int64(i), 0).UTC()}
				want, _ := json.Marshal(p)
				got, err := Marshal(p)
				if err != nil || !bytes.Equal(got, want) {
					t.Errorf("marshal mismatch: %v", err)
					return
				}
				var a, b payload
				if err := Unmarshal(got, &a); err != nil {
					t.Error(err)
					return
				}
				json.Unmarshal(got, &b)
				if !reflect.DeepEqual(a, b) {
					t.Error("unmarshal mismatch")
					return
				}
				// Distinct, freshly created types exercise concurrent cache fills.
				switch i % 4 {
				case 0:
					Marshal(struct{ A, B int }{i, g})
				case 1:
					Marshal(map[string][]small{"a": {{X: i}}})
				case 2:
					var v struct{ Q []map[string]*small }
					Unmarshal([]byte(`{"Q":[{"a":{"x":1}}]}`), &v)
				case 3:
					var v any
					Unmarshal(got, &v)
					Marshal(v)
				}
			}
		}(g)
	}
	wg.Wait()
}

func TestEncoderDecoderStream(t *testing.T) {
	var buf, wbuf bytes.Buffer
	enc, wenc := NewEncoder(&buf), json.NewEncoder(&wbuf)
	vals := []any{small{X: 1, Y: "<a>"}, map[string]int{"b": 1, "a": 2}, []int{1, 2, 3}, "str", 1.5, nil, true}
	for _, v := range vals {
		if err := enc.Encode(v); err != nil {
			t.Fatal(err)
		}
		wenc.Encode(v)
	}
	if !bytes.Equal(buf.Bytes(), wbuf.Bytes()) {
		t.Fatalf("stream encode mismatch\n got %q\nwant %q", buf.Bytes(), wbuf.Bytes())
	}
	stream := buf.String()

	readers := map[string]func() io.Reader{
		"plain":   func() io.Reader { return strings.NewReader(stream) },
		"onebyte": func() io.Reader { return iotest.OneByteReader(strings.NewReader(stream)) },
		"half":    func() io.Reader { return iotest.HalfReader(strings.NewReader(stream)) },
		"dataerr": func() io.Reader { return iotest.DataErrReader(strings.NewReader(stream)) },
	}
	for name, mk := range readers {
		dec, wdec := NewDecoder(mk()), json.NewDecoder(strings.NewReader(stream))
		for i := 0; ; i++ {
			var a, b any
			gerr, werr := dec.Decode(&a), wdec.Decode(&b)
			if gerr != werr && (gerr == nil || werr == nil) {
				t.Fatalf("%s #%d: err %v, std %v", name, i, gerr, werr)
			}
			if werr == io.EOF {
				if gerr != io.EOF {
					t.Fatalf("%s: want io.EOF, got %v", name, gerr)
				}
				break
			}
			if !reflect.DeepEqual(a, b) {
				t.Fatalf("%s #%d: %v vs %v", name, i, a, b)
			}
		}
	}

	// Indented output, no HTML escaping.
	buf.Reset()
	wbuf.Reset()
	enc, wenc = NewEncoder(&buf), json.NewEncoder(&wbuf)
	enc.SetIndent(">", "  ")
	wenc.SetIndent(">", "  ")
	enc.SetEscapeHTML(false)
	wenc.SetEscapeHTML(false)
	enc.Encode(vals)
	wenc.Encode(vals)
	if !bytes.Equal(buf.Bytes(), wbuf.Bytes()) {
		t.Fatalf("indented stream mismatch\n got %q\nwant %q", buf.Bytes(), wbuf.Bytes())
	}

	// Concatenated values without separators, values larger than the read buffer, truncated tail.
	big := `{"k":"` + strings.Repeat("v\\\"", 5000) + `"}`
	dec := NewDecoder(iotest.OneByteReader(strings.NewReader(`{"a":1}[2]"s"3 true` + big + `null{"x":`)))
	dec.UseNumber()
	var got []any
	var err error
	for {
		var v any
		if err = dec.Decode(&v); err != nil {
			break
		}
		got = append(got, v)
	}
	if err != io.ErrUnexpectedEOF || len(got) != 7 || got[3] != Number("3") {
		t.Fatalf("got %d values, err %v", len(got), err)
	}
	// Syntax errors are sticky.
	dec = NewDecoder(strings.NewReader(`{"a":1} {"a" 1} {"a":2}`))
	var v any
	if err := dec.Decode(&v); err != nil {
		t.Fatal(err)
	}
	err1 := dec.Decode(&v)
	if _, ok := err1.(*SyntaxError); !ok || dec.Decode(&v) != err1 {
		t.Fatalf("expected sticky syntax error, got %v", err1)
	}
	// Buffered returns what was read but not consumed.
	dec = NewDecoder(strings.NewReader(`{"a":1} rest`))
	dec.Decode(&v)
	rest, _ := io.ReadAll(dec.Buffered())
	if string(rest) != " rest" || dec.InputOffset() != 7 {
		t.Fatalf("Buffered = %q, offset %d", rest, dec.InputOffset())
	}
}

func TestGetSetDelete(t *testing.T) {
	doc := []byte(` { "a" : { "b" : [ 10 , {"c":"h\u00e9llo"} , null ] , "e\"sc" : true } , "n" : -1.5e2 , "s" : "x" , "a" : "dup" } `)
	cases := []struct {
		path []string
		want string
	}{
		{nil, strings.TrimSpace(string(doc))},
		{[]string{"a", "b", "0"}, `10`},
		{[]string{"a", "b", "1", "c"}, `"h\u00e9llo"`},
		{[]string{"a", "b", "2"}, `null`},
		{[]string{"a", `e"sc`}, `true`},
		{[]string{"n"}, `-1.5e2`},
		{[]string{"a", "b"}, `[ 10 , {"c":"h\u00e9llo"} , null ]`},
	}
	for _, c := range cases {
		got, err := Get(doc, c.path...)
		if err != nil || string(got) != c.want {
			t.Errorf("Get(%v) = %q, %v; want %q", c.path, got, err, c.want)
		}
	}
	for _, p := range [][]string{{"zz"}, {"a", "b", "3"}, {"a", "b", "x"}, {"a", "b", "-1"}, {"n", "x"}, {"a", "zz", "y"}} {
		if _, err := Get(doc, p...); err != ErrNotFound {
			t.Errorf("Get(%v): want ErrNotFound, got %v", p, err)
		}
	}
	if _, err := Get([]byte(`{"a":[1,}`), "a", "1"); err == nil {
		t.Error("expected syntax error")
	}
	if s, err := GetString(doc, "a", "b", "1", "c"); err != nil || s != "héllo" {
		t.Errorf("GetString = %q, %v", s, err)
	}
	if f, err := GetFloat64(doc, "n"); err != nil || f != -150 {
		t.Errorf("GetFloat64 = %v, %v", f, err)
	}
	if n, err := GetInt64(doc, "a", "b", "0"); err != nil || n != 10 {
		t.Errorf("GetInt64 = %v, %v", n, err)
	}
	if b, err := GetBool(doc, "a", `e"sc`); err != nil || !b {
		t.Errorf("GetBool = %v, %v", b, err)
	}

	check := func(name string, got []byte, err error, want string) {
		t.Helper()
		if err != nil {
			t.Errorf("%s: %v", name, err)
			return
		}
		if !json.Valid(got) {
			t.Errorf("%s: invalid JSON %s", name, got)
			return
		}
		var cg, cw bytes.Buffer
		json.Compact(&cg, got)
		json.Compact(&cw, []byte(want))
		if cg.String() != cw.String() {
			t.Errorf("%s:\n got %s\nwant %s", name, cg.String(), cw.String())
		}
	}
	src := []byte(`{"a":1,"b":[1,2,3],"c":{"d":"x"}}`)
	orig := string(src)
	out, err := Set(src, []byte(`"new"`), "a")
	check("replace", out, err, `{"a":"new","b":[1,2,3],"c":{"d":"x"}}`)
	out, err = Set(src, []byte(`{"z":1}`), "b", "1")
	check("replace elem", out, err, `{"a":1,"b":[1,{"z":1},3],"c":{"d":"x"}}`)
	out, err = Set(src, []byte(`true`), "c", "e<f")
	check("append member", out, err, `{"a":1,"b":[1,2,3],"c":{"d":"x","e<f":true}}`)
	out, err = Set([]byte(` { } `), []byte(`1`), "k")
	check("append to empty", out, err, `{"k":1}`)
	out, err = Set([]byte("{\n  \"a\": 1\n}\n"), []byte(`2`), "b")
	check("append pretty", out, err, `{"a":1,"b":2}`)
	out, err = Set(src, []byte(`[]`))
	check("replace root", out, err, `[]`)
	if _, err = Set(src, []byte(`{bad`), "a"); err == nil {
		t.Error("Set must reject invalid values")
	}
	if _, err = Set(src, []byte(`1`), "x", "y"); err != ErrNotFound {
		t.Errorf("Set missing intermediate: %v", err)
	}
	out, err = Delete(src, "a")
	check("delete first", out, err, `{"b":[1,2,3],"c":{"d":"x"}}`)
	out, err = Delete(src, "b")
	check("delete middle", out, err, `{"a":1,"c":{"d":"x"}}`)
	out, err = Delete(src, "c")
	check("delete last", out, err, `{"a":1,"b":[1,2,3]}`)
	out, err = Delete(src, "c", "d")
	check("delete only", out, err, `{"a":1,"b":[1,2,3],"c":{}}`)
	out, err = Delete(src, "b", "0")
	check("delete elem first", out, err, `{"a":1,"b":[2,3],"c":{"d":"x"}}`)
	out, err = Delete(src, "b", "2")
	check("delete elem last", out, err, `{"a":1,"b":[1,2],"c":{"d":"x"}}`)
	out, err = Delete([]byte(` { "a" : 1 , "b" : 2 } `), "a")
	check("delete spaced", out, err, `{"b":2}`)
	if _, err = Delete(src, "zz"); err != ErrNotFound {
		t.Errorf("Delete missing: %v", err)
	}
	if string(src) != orig {
		t.Error("Set/Delete modified their input")
	}
}

func TestAllocations(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	type rec struct {
		ID    int64    `json:"id"`
		Name  string   `json:"name"`
		Score float64  `json:"score"`
		OK    bool     `json:"ok"`
		Tags  []string `json:"tags"`
	}
	v := &rec{ID: 1, Name: "name", Score: 1.5, OK: true, Tags: []string{"a", "b"}}
	buf := make([]byte, 0, 256)
	Marshal(v) // warm caches
	if n := testing.AllocsPerRun(200, func() { buf, _ = AppendMarshal(buf[:0], v) }); n != 0 {
		t.Errorf("AppendMarshal allocs = %v, want 0", n)
	}
	if n := testing.AllocsPerRun(200, func() { Marshal(v) }); n > 1 {
		t.Errorf("Marshal allocs = %v, want <= 1", n)
	}
	doc := []byte(`{"id":1,"name":"name","score":1.5,"ok":true,"tags":["a","b"]}`)
	var out rec
	Unmarshal(doc, &out)
	// Reusing the destination: only the two strings + name need memory.
	if n := testing.AllocsPerRun(200, func() { Unmarshal(doc, &out) }); n > 3 {
		t.Errorf("Unmarshal allocs = %v, want <= 3", n)
	}
	if n := testing.AllocsPerRun(200, func() { (Options{ZeroCopy: true}).Unmarshal(doc, &out) }); n != 0 {
		t.Errorf("ZeroCopy Unmarshal allocs = %v, want 0", n)
	}
	if n := testing.AllocsPerRun(200, func() { Valid(doc) }); n != 0 {
		t.Errorf("Valid allocs = %v", n)
	}
	if n := testing.AllocsPerRun(200, func() { Get(doc, "tags", "1") }); n != 0 {
		t.Errorf("Get allocs = %v", n)
	}
}
