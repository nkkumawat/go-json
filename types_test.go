package fastjson

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/rand"
	"reflect"
	"strconv"
	"strings"
	"time"
)

// ---- custom marshalers used across the tests --------------------------------

type valMarshaler struct{ N int }

func (v valMarshaler) MarshalJSON() ([]byte, error) {
	return []byte(fmt.Sprintf(`{ "val" : %d, "html": "<&>" }`, v.N)), nil
}
func (v *valMarshaler) UnmarshalJSON(b []byte) error {
	var x struct{ Val int }
	if err := json.Unmarshal(b, &x); err != nil {
		return err
	}
	v.N = x.Val
	return nil
}

type ptrMarshaler struct{ N int }

func (v *ptrMarshaler) MarshalJSON() ([]byte, error) {
	return []byte(`"ptr` + strconv.Itoa(v.N) + `"`), nil
}
func (v *ptrMarshaler) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if s == "null" {
		return nil
	}
	n, err := strconv.Atoi(strings.TrimPrefix(s, "ptr"))
	v.N = n
	return err
}

type textVal struct{ A, B int }

func (v textVal) MarshalText() ([]byte, error) { return []byte(fmt.Sprintf("%d<>%d", v.A, v.B)), nil }
func (v *textVal) UnmarshalText(b []byte) error {
	_, err := fmt.Sscanf(string(b), "%d<>%d", &v.A, &v.B)
	return err
}

type textPtr struct{ S string }

func (v *textPtr) MarshalText() ([]byte, error) { return []byte("tp:" + v.S), nil }
func (v *textPtr) UnmarshalText(b []byte) error {
	v.S = strings.TrimPrefix(string(b), "tp:")
	return nil
}

type errMarshaler struct{}

func (errMarshaler) MarshalJSON() ([]byte, error) { return nil, errors.New("boom") }

type badMarshaler struct{}

func (badMarshaler) MarshalJSON() ([]byte, error) { return []byte(`{"a":`), nil }

type namedString string
type namedInt int
type namedMap map[string]any
type namedSlice []int

// single-pointer-field struct: stored directly in an interface word.
type directStruct struct{ P *int }
type directMap struct{ M map[string]int }
type directArr [1]*int

type small struct {
	X int    `json:"x"`
	Y string `json:"y,omitempty"`
}

type Embedded struct {
	EA int
	EB string `json:"eb"`
	X  int    // shadowed by All.X? (All has no X) promoted
}

type embPriv struct {
	PA int
	PB string `json:"pb,omitempty"`
}

type EmbPtr struct {
	QA float64
	QB []int
}

type node struct {
	Val      int              `json:"val"`
	Children []node           `json:"children,omitempty"`
	Next     *node            `json:"next,omitempty"`
	Meta     map[string]*node `json:"meta,omitempty"`
}

type all struct {
	Bool    bool
	Int     int
	Int8    int8
	Int16   int16
	Int32   int32
	Int64   int64
	Uint    uint
	Uint8   uint8
	Uint16  uint16
	Uint32  uint32
	Uint64  uint64
	Uintptr uintptr
	Float32 float32
	Float64 float64
	String  string
	NS      namedString
	NI      namedInt

	PBool   *bool
	PInt    *int
	PString *string
	PStruct *small
	PP      **int

	Slice  []int
	SliceS []string
	SliceP []*small
	SliceA []any
	SliceF []float64
	Bytes  []byte
	NSl    namedSlice
	Array  [3]int
	ArrayS [2]small
	Array0 [0]int

	Map    map[string]int
	MapSS  map[string]string
	MapS   map[string]small
	MapI   map[int]string
	MapU   map[uint8]bool
	MapAny map[string]any
	MapNS  map[namedString]float64
	MapF   map[string]float64
	MapT   map[textVal]int
	NMap   namedMap

	Any   any
	Any2  any
	Iface fmt.Stringer

	Time  time.Time
	PTime *time.Time
	Dur   time.Duration
	Raw   json.RawMessage
	PRaw  *json.RawMessage
	Num   json.Number

	Embedded
	embPriv
	*EmbPtr

	Omit       int            `json:"omit,omitempty"`
	OmitS      string         `json:",omitempty"`
	OmitP      *int           `json:"omitp,omitempty"`
	OmitM      map[string]int `json:",omitempty"`
	OmitSl     []int          `json:",omitempty"`
	OmitStruct small          `json:",omitempty"`
	OmitF      float64        `json:",omitempty"`
	OmitB      bool           `json:",omitempty"`
	OmitA      any            `json:",omitempty"`
	OmitArr    [0]int         `json:",omitempty"`
	OmitT      time.Time      `json:",omitzero"`
	OmitZ      int            `json:",omitzero"`
	OmitZS     small          `json:",omitzero"`
	OmitEZ     []int          `json:",omitempty,omitzero"`

	Str  int     `json:",string"`
	StrF float64 `json:",string"`
	StrB bool    `json:",string"`
	StrS string  `json:",string"`
	StrP *int    `json:",string"`
	StrU uint16  `json:"stru,string,omitempty"`
	StrX []int   `json:",string"` // option ignored

	Skip   int `json:"-"`
	Dash   int `json:"-,"`
	Space  int `json:"with space"`
	Uni    int `json:"é"`
	HTML   int `json:"<a&b>"`
	BadTag int `json:"bad\"tag"`
	unexp  int

	ValM   valMarshaler
	PValM  *valMarshaler
	PtrM   ptrMarshaler
	PPtrM  *ptrMarshaler
	SPtrM  []ptrMarshaler
	MPtrM  map[string]ptrMarshaler
	TextV  textVal
	TextP  textPtr
	PTextP *textPtr

	DS directStruct
	DM directMap
	DA directArr

	Tree *node
}

func (a all) clearUnexported() all { a.unexp = 0; return a }

// ---- random value generation ---------------------------------------------

var stringAlphabet = []string{
	"a", "b", "z", "0", " ", "\"", "\\", "/", "\n", "\t", "\r", "\b", "\f", "\x00", "\x1f", "\x7f",
	"<", ">", "&", "é", "ü", "日", "本", "😀", "\u2028", "\u2029", "\xff", "\xc3", "\xed\xa0\x80", "\ufffd",
	"abcdefgh", "0123456789abcdef", "{", "}", "[", "]", ":", ",", "'",
}

func randString(r *rand.Rand) string {
	n := r.Intn(12)
	if r.Intn(8) == 0 {
		n = r.Intn(80)
	}
	var sb strings.Builder
	for i := 0; i < n; i++ {
		if r.Intn(4) == 0 {
			sb.WriteString(stringAlphabet[r.Intn(len(stringAlphabet))])
		} else {
			sb.WriteByte(byte('a' + r.Intn(26)))
		}
	}
	return sb.String()
}

func randFloat(r *rand.Rand) float64 {
	switch r.Intn(12) {
	case 0:
		return 0
	case 1:
		return math.Copysign(0, -1)
	case 2:
		return float64(r.Intn(1000))
	case 3:
		return math.Float64frombits(r.Uint64()) // anything, incl. occasionally NaN/Inf
	case 4:
		return r.NormFloat64() * 1e-9
	case 5:
		return r.NormFloat64() * 1e25
	case 6:
		return float64(r.Int63()) // large integral
	case 7:
		return float64(r.Intn(1e6)) / 100
	}
	return r.NormFloat64() * 1000
}

func randAny(r *rand.Rand, depth int) any {
	k := r.Intn(9)
	if depth <= 0 && k >= 6 {
		k = r.Intn(6)
	}
	switch k {
	case 0:
		return nil
	case 1:
		return r.Intn(2) == 0
	case 2:
		f := randFloat(r)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			f = 1
		}
		return f
	case 3, 4:
		return randString(r)
	case 5:
		return float64(r.Intn(100))
	case 6, 7:
		n := r.Intn(5)
		m := make(map[string]any, n)
		for i := 0; i < n; i++ {
			m[randString(r)] = randAny(r, depth-1)
		}
		return m
	default:
		n := r.Intn(5)
		s := make([]any, n)
		for i := range s {
			s[i] = randAny(r, depth-1)
		}
		return s
	}
}

var (
	stringerType = reflect.TypeFor[fmt.Stringer]()
)

// fillRandom populates v (settable) with random data.
func fillRandom(r *rand.Rand, v reflect.Value, depth int) {
	t := v.Type()
	switch t {
	case timeType:
		if r.Intn(4) > 0 {
			tm := time.Unix(r.Int63n(4e9)-1e9, r.Int63n(1e9))
			switch r.Intn(3) {
			case 0:
				tm = tm.UTC()
			case 1:
				tm = tm.In(time.FixedZone("", (r.Intn(28)-14)*1800))
			}
			v.Set(reflect.ValueOf(tm))
		}
		return
	case rawMessageType:
		if r.Intn(4) > 0 {
			b, _ := json.Marshal(randAny(r, 2))
			if r.Intn(2) == 0 {
				b = []byte(" " + strings.ReplaceAll(string(b), ",", " ,\n") + "\t")
			}
			v.SetBytes(b)
		}
		return
	case numberType:
		switch r.Intn(4) {
		case 0:
			v.SetString("")
		case 1:
			v.SetString(strconv.Itoa(r.Intn(1e9)))
		case 2:
			v.SetString("-1.5e+300")
		default:
			v.SetString(strconv.FormatFloat(r.NormFloat64(), 'g', -1, 64))
		}
		return
	case anyType:
		if r.Intn(5) > 0 {
			if a := randAny(r, 3); a != nil {
				v.Set(reflect.ValueOf(a))
			}
		}
		return
	case stringerType:
		if r.Intn(2) == 0 {
			v.Set(reflect.ValueOf(time.Duration(r.Intn(1000))))
		}
		return
	}
	switch t.Kind() {
	case reflect.Bool:
		v.SetBool(r.Intn(2) == 0)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		var n int64
		switch r.Intn(5) {
		case 0:
			n = 0
		case 1:
			n = int64(r.Intn(200)) - 100
		case 2:
			n = math.MinInt64
		case 3:
			n = math.MaxInt64
		default:
			n = int64(r.Uint64())
		}
		v.SetInt(n) // truncates to the kind's width
		if r.Intn(2) == 0 {
			v.SetInt(n >> uint(64-t.Bits()))
		}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		n := r.Uint64()
		if r.Intn(3) == 0 {
			n = uint64(r.Intn(100))
		}
		v.SetUint(n >> uint(64-t.Bits()))
	case reflect.Float32:
		v.SetFloat(float64(float32(randFloat(r))))
	case reflect.Float64:
		v.SetFloat(randFloat(r))
	case reflect.String:
		v.SetString(randString(r))
	case reflect.Pointer:
		if depth > 0 && r.Intn(3) > 0 {
			p := reflect.New(t.Elem())
			fillRandom(r, p.Elem(), depth-1)
			v.Set(p)
		}
	case reflect.Slice:
		if r.Intn(5) == 0 {
			return // nil
		}
		n := 0
		if depth > 0 {
			n = r.Intn(5)
		}
		s := reflect.MakeSlice(t, n, n)
		for i := 0; i < n; i++ {
			fillRandom(r, s.Index(i), depth-1)
		}
		v.Set(s)
	case reflect.Array:
		for i := 0; i < t.Len(); i++ {
			fillRandom(r, v.Index(i), depth-1)
		}
	case reflect.Map:
		if r.Intn(5) == 0 {
			return
		}
		n := 0
		if depth > 0 {
			n = r.Intn(5)
		}
		m := reflect.MakeMapWithSize(t, n)
		for i := 0; i < n; i++ {
			k := reflect.New(t.Key()).Elem()
			fillRandom(r, k, 0)
			e := reflect.New(t.Elem()).Elem()
			fillRandom(r, e, depth-1)
			m.SetMapIndex(k, e)
		}
		v.Set(m)
	case reflect.Struct:
		for i := 0; i < t.NumField(); i++ {
			f := v.Field(i)
			if !f.CanSet() {
				continue
			}
			fillRandom(r, f, depth-1)
		}
	}
}

func hasBadFloat(b []byte) bool { return false }
