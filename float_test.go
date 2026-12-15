package fastjson

import (
	"encoding/json"
	"math"
	"math/rand"
	"strconv"
	"strings"
	"testing"
)

// TestFloatFormatting checks the float fast paths against encoding/json on
// a large number of values, with emphasis on short decimals, binade
// boundaries and the limits of the fast path.
func TestFloatFormatting(t *testing.T) {
	check := func(f float64) {
		t.Helper()
		want, werr := json.Marshal(f)
		got, gerr := appendFloat(nil, f, 64)
		if (werr == nil) != (gerr == nil) || string(got) != string(want) && werr == nil {
			t.Fatalf("float64 %b (%v): got %s (%v), want %s (%v)", f, f, got, gerr, want, werr)
		}
		f32 := float32(f)
		want, werr = json.Marshal(f32)
		got, gerr = appendFloat(nil, float64(f32), 32)
		if (werr == nil) != (gerr == nil) || string(got) != string(want) && werr == nil {
			t.Fatalf("float32 %v: got %s (%v), want %s (%v)", f32, got, gerr, want, werr)
		}
		// Round trip through our own parser.
		if werr == nil {
			var back, wback float64
			out, _ := appendFloat(nil, f, 64)
			if err := Unmarshal(out, &back); err != nil || math.Float64bits(back) != math.Float64bits(f) && !(f == 0 && back == 0) {
				json.Unmarshal(out, &wback)
				if math.Float64bits(back) != math.Float64bits(wback) {
					t.Fatalf("round trip %s: got %b, want %b (%v)", out, back, f, err)
				}
			}
		}
	}
	special := []float64{0, math.Copysign(0, -1), 1, -1, 0.1, 0.2, 0.3, 0.5, 0.25, 0.125, 1.0 / 3, 2.0 / 3, 1e-6, 9.99e-7, 1e-7, 1e21, 9.99e20,
		1e15, 1e16, 1<<50 - 0.5, 1<<50 + 0.5, 1 << 51, 1<<51 + 0.5, 1<<52 + 0.5, 1 << 53, 1<<53 + 2, 123456789.125, 0.000001234, 5e-324,
		math.MaxFloat64, math.SmallestNonzeroFloat64, math.MaxFloat32, 1.7976931348623157e308, 2.2250738585072014e-308,
		0.30000000000000004, 1.0000000000000002, 0.9999999999999999, 4.35, 4.349999999999999, 1e22, 1e23, 499.5, 12.9783692, 77.6408356,
		1125899906842624.5, 562949953421311.9, 0.1 + 0.2, 100.0 / 3, 8.41e-5, 1.005, 2.675, 1.15, 0.045, 99.99, 1e-5, 0.00001, 123456.789e3}
	for _, f := range special {
		check(f)
		check(-f)
		check(math.Nextafter(f, math.Inf(1)))
		check(math.Nextafter(f, math.Inf(-1)))
	}
	// Powers of two and their neighbours (asymmetric rounding intervals).
	for e := -40; e <= 60; e++ {
		f := math.Ldexp(1, e)
		check(f)
		check(math.Nextafter(f, 0))
		check(math.Nextafter(f, math.Inf(1)))
		check(f * 3)
		check(f * 1.5)
	}
	r := rand.New(rand.NewSource(42))
	n := 400000
	if testing.Short() {
		n = 20000
	}
	for i := 0; i < n; i++ {
		// Short decimals with 0..17 fractional digits and varying magnitude.
		digits := r.Intn(18)
		m := r.Int63n(int64(math.Pow10(1 + r.Intn(17))))
		f, _ := strconv.ParseFloat(strconv.FormatInt(m, 10)+"e-"+strconv.Itoa(digits), 64)
		check(f)
		check(-f)
		// Arbitrary bit patterns.
		check(math.Float64frombits(r.Uint64()))
		// Uniform in "everyday" ranges.
		check(r.Float64())
		check(r.Float64() * 1e6)
		check(r.NormFloat64() * math.Pow10(r.Intn(30)-10))
		// Decimal neighbours.
		check(math.Nextafter(f, math.Inf(1)))
	}
}

// TestFloatParsing compares number decoding (float64, float32, integers)
// with encoding/json, including float32 double-rounding traps.
func TestFloatParsing(t *testing.T) {
	check := func(s string) {
		t.Helper()
		var g64, w64 float64
		var g32, w32 float32
		var gi, wi int64
		var gu, wu uint32
		in := []byte(s)
		if gerr, werr := Unmarshal(in, &g64), json.Unmarshal(in, &w64); (gerr == nil) != (werr == nil) || math.Float64bits(g64) != math.Float64bits(w64) {
			t.Fatalf("float64 %s: got %v (%v), want %v (%v)", s, g64, gerr, w64, werr)
		}
		if gerr, werr := Unmarshal(in, &g32), json.Unmarshal(in, &w32); (gerr == nil) != (werr == nil) || math.Float32bits(g32) != math.Float32bits(w32) {
			t.Fatalf("float32 %s: got %v (%v), want %v (%v)", s, g32, gerr, w32, werr)
		}
		if gerr, werr := Unmarshal(in, &gi), json.Unmarshal(in, &wi); (gerr == nil) != (werr == nil) || gi != wi {
			t.Fatalf("int64 %s: got %v (%v), want %v (%v)", s, gi, gerr, wi, werr)
		}
		if gerr, werr := Unmarshal(in, &gu), json.Unmarshal(in, &wu); (gerr == nil) != (werr == nil) || gu != wu {
			t.Fatalf("uint32 %s: got %v (%v), want %v (%v)", s, gu, gerr, wu, werr)
		}
	}
	r := rand.New(rand.NewSource(3))
	n := 200000
	if testing.Short() {
		n = 10000
	}
	for i := 0; i < n; i++ {
		// Random decimal literals of assorted shapes.
		m := r.Int63n(int64(math.Pow10(1 + r.Intn(18))))
		s := strconv.FormatInt(m, 10)
		switch r.Intn(6) {
		case 0:
			s = "-" + s
		case 1:
			s += "." + strconv.Itoa(r.Intn(1e9))
		case 2:
			s = "0." + strings.Repeat("0", r.Intn(12)) + s
		case 3:
			s += "e" + strconv.Itoa(r.Intn(80)-40)
		case 4:
			s += "." + strconv.Itoa(r.Intn(1e6)) + "E+" + strconv.Itoa(r.Intn(30))
		}
		check(s)
		// float32 midpoints and their float64 neighbours, printed both
		// shortest and exactly.
		f := math.Float32frombits(r.Uint32())
		if f != f || math.IsInf(float64(f), 0) {
			continue
		}
		g := math.Nextafter32(f, float32(math.Inf(1)))
		mid := (float64(f) + float64(g)) / 2
		for _, v := range []float64{mid, math.Nextafter(mid, 0), math.Nextafter(mid, math.Inf(1)), float64(f)} {
			if math.IsInf(v, 0) {
				continue
			}
			check(strconv.FormatFloat(v, 'g', -1, 64))
			check(strconv.FormatFloat(v, 'e', 25, 64))
			if a := math.Abs(v); a > 1e-10 && a < 1e15 {
				check(strconv.FormatFloat(v, 'f', -1, 64))
			}
		}
		check(strconv.FormatFloat(float64(f), 'g', -1, 32))
	}
	for _, s := range []string{"0", "-0", "0.0", "1e-46", "1.4e-45", "7e-46", "1.1754943e-38", "1.17549e-38", "3.4028235e38", "3.4028236e38",
		"16777217", "16777216.5", "0.1", "9223372036854775807", "9223372036854775808", "-9223372036854775808", "4294967295", "4294967296",
		"922337203685477580", "9223372036854775799", "92233720368547758070", "1e19", "0e5", "1E5", "1.0", "100000000000000000000"} {
		check(s)
	}
}

func TestAppendInt(t *testing.T) {
	check := func(v int64) {
		t.Helper()
		if got, want := string(appendInt([]byte("x"), v)), "x"+strconv.FormatInt(v, 10); got != want {
			t.Fatalf("appendInt(%d) = %s, want %s", v, got, want)
		}
		if got, want := string(appendUint(make([]byte, 0, 64), uint64(v))), strconv.FormatUint(uint64(v), 10); got != want {
			t.Fatalf("appendUint(%d) = %s, want %s", uint64(v), got, want)
		}
	}
	for _, v := range []int64{0, 1, 9, 10, 11, 99, 100, 101, 999, 1000, math.MaxInt64, math.MinInt64, -1, -9, -10, -100} {
		check(v)
	}
	p := int64(1)
	for i := 0; i < 19; i++ {
		check(p - 1)
		check(p)
		check(p + 1)
		check(-p)
		p *= 10
	}
	r := rand.New(rand.NewSource(9))
	for i := 0; i < 200000; i++ {
		check(int64(r.Uint64()) >> uint(r.Intn(64)))
	}
}
