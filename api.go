package fastjson

import (
	"unsafe"
)

// Options selects non-default behaviour. The zero value is compatible with
// encoding/json and is what the package-level functions use.
//
// Options is a small value type; its methods are safe for concurrent use.
type Options struct {
	// NoEscapeHTML disables escaping of <, > and & in strings
	// (encoding/json escapes them by default).
	NoEscapeHTML bool
	// UnsortedMapKeys skips sorting of map keys when encoding. Output
	// order then follows Go's randomized map iteration order.
	UnsortedMapKeys bool

	// UseNumber decodes numbers into interface values as Number instead
	// of float64.
	UseNumber bool
	// DisallowUnknownFields makes decoding fail when an object key does
	// not match any field of the destination struct.
	DisallowUnknownFields bool
	// ZeroCopy lets decoded strings alias the input instead of being
	// copied. With []byte input the caller must not modify the buffer
	// while any decoded value is in use. With string input this is always
	// memory-safe, but decoded strings keep the whole input alive.
	ZeroCopy bool
}

var (
	// Std is the default, encoding/json-compatible configuration.
	Std = Options{}
	// Fast trades two compatibility behaviours for speed: map keys are
	// not sorted and HTML characters are not escaped.
	Fast = Options{NoEscapeHTML: true, UnsortedMapKeys: true}
)

// Marshal returns the JSON encoding of v. It is a drop-in replacement for
// encoding/json.Marshal.
func Marshal(v any) ([]byte, error) { return Std.Marshal(v) }

// MarshalToString is like Marshal but returns a string without an extra copy.
func MarshalToString(v any) (string, error) { return Std.MarshalToString(v) }

// AppendMarshal appends the JSON encoding of v to dst and returns the
// extended buffer. With a reused dst it does not allocate.
func AppendMarshal(dst []byte, v any) ([]byte, error) { return Std.AppendMarshal(dst, v) }

// MarshalIndent is like Marshal but applies Indent to format the output.
func MarshalIndent(v any, prefix, indent string) ([]byte, error) {
	e := getEncodeState(Std)
	b, err := e.encodeAny(e.buf[:0], v)
	if err != nil {
		putEncodeState(e)
		return nil, err
	}
	e.buf = b
	out, err := AppendIndent(make([]byte, 0, len(b)+len(b)/2), b, prefix, indent)
	putEncodeState(e)
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Unmarshal parses the JSON-encoded data and stores the result in the value
// pointed to by v. It is a drop-in replacement for encoding/json.Unmarshal.
func Unmarshal(data []byte, v any) error { return Std.Unmarshal(data, v) }

// UnmarshalFromString is like Unmarshal but reads from a string without
// converting it to a byte slice first.
func UnmarshalFromString(data string, v any) error { return Std.UnmarshalFromString(data, v) }

// Marshal returns the JSON encoding of v using o.
func (o Options) Marshal(v any) ([]byte, error) {
	e := getEncodeState(o)
	b, err := e.encodeAny(e.buf[:0], v)
	if err != nil {
		putEncodeState(e)
		return nil, err
	}
	out := make([]byte, len(b))
	copy(out, b)
	e.buf = b
	putEncodeState(e)
	return out, nil
}

// MarshalToString returns the JSON encoding of v as a string using o.
func (o Options) MarshalToString(v any) (string, error) {
	e := getEncodeState(o)
	b, err := e.encodeAny(e.buf[:0], v)
	if err != nil {
		putEncodeState(e)
		return "", err
	}
	s := string(b)
	e.buf = b
	putEncodeState(e)
	return s, nil
}

// AppendMarshal appends the JSON encoding of v to dst using o.
func (o Options) AppendMarshal(dst []byte, v any) ([]byte, error) {
	e := getEncodeState(o)
	b, err := e.encodeAny(dst, v)
	putEncodeState(e)
	if err != nil {
		return dst, err
	}
	return b, nil
}

// Unmarshal decodes data into v using o.
func (o Options) Unmarshal(data []byte, v any) error {
	return o.unmarshal(data, v, false)
}

// UnmarshalFromString decodes s into v using o.
func (o Options) UnmarshalFromString(s string, v any) error {
	return o.unmarshal(s2b(s), v, true)
}

func (o Options) unmarshal(data []byte, v any, readOnly bool) error {
	ef := (*eface)(unsafe.Pointer(&v))
	td, err := lookupTopDecoder(ef.typ, v)
	if err != nil {
		return err
	}
	if ef.data == nil {
		return &InvalidUnmarshalError{Type: td.typ}
	}
	d := getDecodeState(o, data, readOnly)
	err = d.unmarshal(td.fn, ef.data)
	putDecodeState(d)
	return err
}
