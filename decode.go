package fastjson

import (
	"encoding/binary"
	"math"
	"math/bits"
	"reflect"
	"strconv"
	"sync"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"
)

// decFunc decodes the JSON value at d.pos into the Go value stored at p.
//
// Contract: on entry d.pos is in range and d.data[d.pos] is the first
// (non-whitespace) byte of the value; on successful return d.pos is just
// past the value. Syntax errors are returned; type mismatches are recorded
// with saveTypeError and decoding continues, as in encoding/json.
type decFunc func(d *decodeState, p unsafe.Pointer) error

const (
	internBits   = 8
	internSize   = 1 << internBits
	maxInternLen = 32
)

type decodeState struct {
	data            []byte
	pos             int
	depth           int
	useNumber       bool
	disallowUnknown bool
	zeroCopy        bool
	readOnly        bool // data aliases an immutable string

	savedErr error
	typeErr  *UnmarshalTypeError // savedErr when it is a type error still open for path attribution
	errDepth int

	scratch []byte
	kvs     []strAny // scratch stack for objects decoded into map[string]any
	anys    []any    // scratch stack for arrays decoded into []any

	// intern is a small direct-mapped cache of recently decoded object
	// keys. Dynamic documents repeat the same keys many times; reusing
	// the string avoids one allocation per key. Bounded: internSize
	// entries of at most maxInternLen bytes each.
	intern [internSize]string
}

var decPool = sync.Pool{New: func() any { return &decodeState{} }}

func getDecodeState(o Options, data []byte, readOnly bool) *decodeState {
	d := decPool.Get().(*decodeState)
	d.data = data
	d.pos = 0
	d.depth = 0
	d.useNumber = o.UseNumber
	d.disallowUnknown = o.DisallowUnknownFields
	d.zeroCopy = o.ZeroCopy
	d.readOnly = readOnly
	return d
}

func putDecodeState(d *decodeState) {
	d.data = nil
	d.savedErr = nil
	d.typeErr = nil
	d.errDepth = 0
	if len(d.kvs) > 0 || len(d.anys) > 0 {
		// Only reachable after an error; drop stale references.
		clear(d.kvs[:cap(d.kvs)])
		clear(d.anys[:cap(d.anys)])
		d.kvs, d.anys = d.kvs[:0], d.anys[:0]
	}
	if cap(d.scratch) > 64<<10 {
		d.scratch = nil
	}
	if cap(d.kvs) > 4096 {
		d.kvs = nil
	}
	if cap(d.anys) > 4096 {
		d.anys = nil
	}
	decPool.Put(d)
}

// unmarshal decodes a complete document.
func (d *decodeState) unmarshal(fn decFunc, p unsafe.Pointer) error {
	i := skipWS(d.data, 0)
	if i >= len(d.data) {
		return errUnexpectedEOF(i)
	}
	d.pos = i
	if err := fn(d, p); err != nil {
		if _, ok := err.(*SyntaxError); !ok {
			// A hard error from user code (UnmarshalJSON, ...) or a tag
			// misuse. encoding/json validates the whole document before
			// decoding, so a syntax error anywhere takes precedence.
			if serr := checkValid(d.data); serr != nil {
				return serr
			}
		}
		return err
	}
	i = skipWS(d.data, d.pos)
	if i < len(d.data) {
		return errInvalidChar(d.data[i], i, "after top-level value")
	}
	return d.savedErr
}

// ---------------------------------------------------------------------------
// Errors

func (d *decodeState) saveError(err error) {
	if d.savedErr == nil {
		d.savedErr = err
	}
}

func (d *decodeState) saveTypeError(value string, t reflect.Type, off int) {
	if d.savedErr == nil {
		te := &UnmarshalTypeError{Value: value, Type: t, Offset: int64(off)}
		d.savedErr = te
		d.typeErr = te
		d.errDepth = d.depth + 1
	}
}

// typeMismatch records that the value at d.pos cannot be stored into t and
// skips over it.
func (d *decodeState) typeMismatch(t reflect.Type) error {
	start := d.pos
	c := d.data[start]
	end, err := skipValue(d.data, start, d.depth)
	if err != nil {
		return err
	}
	d.pos = end
	var val string
	switch c {
	case '"':
		val = "string"
	case '{':
		val = "object"
	case '[':
		val = "array"
	case 't', 'f':
		val = "bool"
	case 'n':
		val = "null"
	default:
		val = "number"
	}
	d.saveTypeError(val, t, start)
	return nil
}

// null consumes a null literal.
func (d *decodeState) null() (err error) {
	d.pos, err = skipLiteral(d.data, d.pos, "null")
	return err
}

func (d *decodeState) skip() (err error) {
	d.pos, err = skipValue(d.data, d.pos, d.depth)
	return err
}

// ---------------------------------------------------------------------------
// Strings

// nextSpecial returns the index of the first '"', '\\' or control byte at or
// after i, or len(data).
func nextSpecial(data []byte, i int) int {
	for i+8 <= len(data) {
		if m := strMask(binary.LittleEndian.Uint64(data[i:])); m != 0 {
			return i + bits.TrailingZeros64(m)>>3
		}
		i += 8
	}
	for i < len(data) {
		c := data[i]
		if c == '"' || c == '\\' || c < 0x20 {
			return i
		}
		i++
	}
	return i
}

// scanString scans the string literal whose opening quote is at d.pos. It
// returns the raw bytes between the quotes and whether they can be used
// verbatim (no escapes, valid UTF-8). d.pos is advanced past the closing
// quote.
func (d *decodeState) scanString() (raw []byte, clean bool, err error) {
	data := d.data
	i := d.pos + 1
	start := i
	var hi uint64
	for i+8 <= len(data) {
		x := binary.LittleEndian.Uint64(data[i:])
		if m := strMask(x); m != 0 {
			tz := uint(bits.TrailingZeros64(m)) // 8k+7 for byte k
			hi |= x & (1<<(tz-7) - 1)
			i += int(tz >> 3)
			goto special
		}
		hi |= x
		i += 8
	}
	for i < len(data) {
		c := data[i]
		if c == '"' || c == '\\' || c < 0x20 {
			goto special
		}
		hi |= uint64(c)
		i++
	}
	return nil, false, errUnexpectedEOF(len(data))

special:
	if data[i] == '"' {
		d.pos = i + 1
		raw = data[start:i]
		if hi&hi8 != 0 && !utf8.Valid(raw) {
			return raw, false, nil
		}
		return raw, true, nil
	}
	// Escapes present (or a control character): find the real end.
	for {
		if i >= len(data) {
			return nil, false, errUnexpectedEOF(len(data))
		}
		switch c := data[i]; {
		case c == '"':
			d.pos = i + 1
			return data[start:i], false, nil
		case c == '\\':
			i += 2
		default:
			return nil, false, errInvalidChar(c, i, "in string literal")
		}
		if i < len(data) {
			i = nextSpecial(data, i)
		}
	}
}

func getu4(s []byte) rune {
	var r rune
	for _, c := range s[:4] {
		switch {
		case '0' <= c && c <= '9':
			c = c - '0'
		case 'a' <= c && c <= 'f':
			c = c - 'a' + 10
		case 'A' <= c && c <= 'F':
			c = c - 'A' + 10
		default:
			return -1
		}
		r = r*16 + rune(c)
	}
	return r
}

// unescape appends the decoded form of the raw string contents s to dst,
// resolving escapes and replacing invalid UTF-8 with U+FFFD exactly like
// encoding/json. It reports false on an invalid escape sequence.
func unescape(dst, s []byte) ([]byte, bool) {
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == '\\':
			i++
			if i >= len(s) {
				return dst, false
			}
			switch s[i] {
			case '"', '\\', '/':
				dst = append(dst, s[i])
				i++
			case 'b':
				dst = append(dst, '\b')
				i++
			case 'f':
				dst = append(dst, '\f')
				i++
			case 'n':
				dst = append(dst, '\n')
				i++
			case 'r':
				dst = append(dst, '\r')
				i++
			case 't':
				dst = append(dst, '\t')
				i++
			case 'u':
				if i+5 > len(s) {
					return dst, false
				}
				r := getu4(s[i+1:])
				if r < 0 {
					return dst, false
				}
				i += 5
				if utf16.IsSurrogate(r) {
					if i+6 <= len(s) && s[i] == '\\' && s[i+1] == 'u' {
						if dec := utf16.DecodeRune(r, getu4(s[i+2:])); dec != unicode.ReplacementChar {
							i += 6
							dst = utf8.AppendRune(dst, dec)
							break
						}
					}
					r = unicode.ReplacementChar
				}
				dst = utf8.AppendRune(dst, r)
			default:
				return dst, false
			}
		case c < utf8.RuneSelf:
			j := i + 1
			for j < len(s) && s[j] != '\\' && s[j] < utf8.RuneSelf {
				j++
			}
			dst = append(dst, s[i:j]...)
			i = j
		default:
			r, size := utf8.DecodeRune(s[i:])
			if r == utf8.RuneError && size == 1 {
				dst = append(dst, "\ufffd"...)
			} else {
				dst = append(dst, s[i:i+size]...)
			}
			i += size
		}
	}
	return dst, true
}

// readStringBytes scans the string at d.pos and returns its decoded
// contents. The result aliases either the input or d.scratch and is only
// valid until the next decoding step.
func (d *decodeState) readStringBytes() ([]byte, error) {
	start := d.pos
	raw, clean, err := d.scanString()
	if err != nil || clean {
		return raw, err
	}
	buf, ok := unescape(d.scratch[:0], raw)
	d.scratch = buf
	if !ok {
		if _, err := skipString(d.data, start+1); err != nil {
			return nil, err
		}
		return nil, &SyntaxError{msg: "invalid escape sequence in string literal", Offset: int64(start)}
	}
	return buf, nil
}

// readString scans the string at d.pos and returns it as a Go string.
func (d *decodeState) readString() (string, error) {
	start := d.pos
	raw, clean, err := d.scanString()
	if err != nil {
		return "", err
	}
	if clean {
		if d.zeroCopy {
			return b2s(raw), nil
		}
		return string(raw), nil
	}
	buf, ok := unescape(d.scratch[:0], raw)
	d.scratch = buf
	if !ok {
		if _, err := skipString(d.data, start+1); err != nil {
			return "", err
		}
		return "", &SyntaxError{msg: "invalid escape sequence in string literal", Offset: int64(start)}
	}
	return string(buf), nil
}

const hashMul = 0x9E3779B97F4A7C15

// hashKey is a fast multiplicative hash for short keys. The high bits are
// the well-mixed ones.
func hashKey(b []byte) uint64 {
	h := uint64(len(b)) * hashMul
	for len(b) >= 8 {
		h = (h ^ binary.LittleEndian.Uint64(b)) * hashMul
		h ^= h >> 32
		b = b[8:]
	}
	if len(b) >= 4 {
		h = (h ^ uint64(binary.LittleEndian.Uint32(b))) * hashMul
		h ^= h >> 32
		b = b[4:]
	}
	for _, c := range b {
		h = (h ^ uint64(c)) * hashMul
	}
	return h * hashMul
}

// readKey is readString for object keys of dynamically typed maps: short
// keys are interned.
func (d *decodeState) readKey() (string, error) {
	start := d.pos
	raw, clean, err := d.scanString()
	if err != nil {
		return "", err
	}
	if clean {
		if d.zeroCopy {
			return b2s(raw), nil
		}
		if len(raw) <= maxInternLen {
			slot := &d.intern[hashKey(raw)>>(64-internBits)]
			if *slot == string(raw) {
				return *slot, nil
			}
			s := string(raw)
			*slot = s
			return s, nil
		}
		return string(raw), nil
	}
	buf, ok := unescape(d.scratch[:0], raw)
	d.scratch = buf
	if !ok {
		if _, err := skipString(d.data, start+1); err != nil {
			return "", err
		}
		return "", &SyntaxError{msg: "invalid escape sequence in string literal", Offset: int64(start)}
	}
	return string(buf), nil
}

// ---------------------------------------------------------------------------
// Numbers

var pow10 = [...]float64{
	1e0, 1e1, 1e2, 1e3, 1e4, 1e5, 1e6, 1e7, 1e8, 1e9, 1e10, 1e11,
	1e12, 1e13, 1e14, 1e15, 1e16, 1e17, 1e18, 1e19, 1e20, 1e21, 1e22,
}

// readFloat parses the number at d.pos. ok is false when the literal is
// valid JSON but not representable (a type error has been recorded).
func (d *decodeState) readFloat(t reflect.Type, bitSize int) (f float64, ok bool, err error) {
	data := d.data
	start := d.pos
	i := start
	neg := false
	if data[i] == '-' {
		neg = true
		i++
		if i >= len(data) {
			return 0, false, errUnexpectedEOF(i)
		}
	}
	var mant uint64
	nd := 0 // significant digits in mant
	exp := 0
	trunc := false
	c := data[i]
	switch {
	case c == '0':
		i++
	case '1' <= c && c <= '9':
		for i < len(data) && isDigit(data[i]) {
			if nd < 19 {
				mant = mant*10 + uint64(data[i]-'0')
				nd++
			} else {
				exp++
				trunc = true
			}
			i++
		}
	default:
		if neg {
			return 0, false, errInvalidChar(c, i, "in numeric literal")
		}
		return 0, false, errInvalidChar(c, i, "looking for beginning of value")
	}
	if i < len(data) && data[i] == '.' {
		i++
		if i >= len(data) {
			return 0, false, errUnexpectedEOF(i)
		}
		if !isDigit(data[i]) {
			return 0, false, errInvalidChar(data[i], i, "after decimal point in numeric literal")
		}
		for i < len(data) && isDigit(data[i]) {
			if nd < 19 {
				mant = mant*10 + uint64(data[i]-'0')
				if mant != 0 {
					nd++
				}
				exp--
			} else {
				trunc = true
			}
			i++
		}
	}
	if i < len(data) && (data[i]|0x20) == 'e' {
		i++
		eneg := false
		if i < len(data) && (data[i] == '+' || data[i] == '-') {
			eneg = data[i] == '-'
			i++
		}
		if i >= len(data) {
			return 0, false, errUnexpectedEOF(i)
		}
		if !isDigit(data[i]) {
			return 0, false, errInvalidChar(data[i], i, "in exponent of numeric literal")
		}
		e := 0
		for i < len(data) && isDigit(data[i]) {
			if e < 100000 {
				e = e*10 + int(data[i]-'0')
			}
			i++
		}
		if eneg {
			exp -= e
		} else {
			exp += e
		}
	}
	d.pos = i
	// Clinger's fast path: an exactly representable mantissa scaled by an
	// exactly representable power of ten needs a single correctly rounded
	// operation.
	if !trunc && mant < 1<<53 && exp >= -22 && exp <= 22 {
		f = float64(mant)
		if exp < 0 {
			f /= pow10[-exp]
		} else {
			f *= pow10[exp]
		}
		if neg {
			f = -f
		}
		if bitSize == 64 {
			return f, true, nil
		}
		// float32: f is the correctly rounded float64. Rounding it again
		// to float32 gives the correctly rounded float32 unless f sits
		// exactly half-way between two float32 values (double rounding),
		// which shows as the 29 discarded mantissa bits being 1000...0.
		// Outside the normal float32 range we defer to strconv as well.
		if a := math.Abs(f); a == 0 || (a >= 0x1p-126 && a <= math.MaxFloat32 &&
			math.Float64bits(f)&(1<<29-1) != 1<<28) {
			return f, true, nil
		}
	}
	f, perr := strconv.ParseFloat(b2s(data[start:i]), bitSize)
	if perr != nil {
		d.saveTypeError("number "+string(data[start:i]), t, start)
		return 0, false, nil
	}
	return f, true, nil
}

// notInt handles a number literal that cannot be stored in an integer type.
func (d *decodeState) notInt(t reflect.Type, start int) error {
	end, err := skipNumber(d.data, start)
	if err != nil {
		return err
	}
	d.pos = end
	d.saveTypeError("number "+string(d.data[start:end]), t, start)
	return nil
}

// readInt decodes an integer of the given bit size at d.pos, handling null
// and mismatched JSON types. ok reports whether v holds a decoded value.
func (d *decodeState) readInt(t reflect.Type, bitSize uint) (v int64, ok bool, err error) {
	data := d.data
	start := d.pos
	i := start
	c := data[i]
	neg := false
	if c == '-' {
		neg = true
		i++
		if i >= len(data) {
			return 0, false, errUnexpectedEOF(i)
		}
		c = data[i]
	}
	var u uint64
	switch {
	case c == '0':
		i++
	case c-'1' < 9:
		u = uint64(c - '0')
		i++
		for i < len(data) {
			dg := data[i] - '0'
			if dg > 9 {
				break
			}
			if u > (1<<63)/10 {
				return 0, false, d.notInt(t, start) // certainly out of range
			}
			u = u*10 + uint64(dg)
			i++
		}
	case neg:
		return 0, false, errInvalidChar(c, i, "in numeric literal")
	case c == 'n':
		return 0, false, d.null()
	default:
		return 0, false, d.typeMismatch(t)
	}
	if i < len(data) && (data[i] == '.' || data[i]|0x20 == 'e') {
		return 0, false, d.notInt(t, start)
	}
	limit := uint64(1) << (bitSize - 1)
	if neg {
		if u > limit {
			return 0, false, d.notInt(t, start)
		}
		d.pos = i
		return -int64(u), true, nil
	}
	if u > limit-1 {
		return 0, false, d.notInt(t, start)
	}
	d.pos = i
	return int64(u), true, nil
}

// readUint is readInt for unsigned types.
func (d *decodeState) readUint(t reflect.Type, bitSize uint) (v uint64, ok bool, err error) {
	data := d.data
	start := d.pos
	i := start
	c := data[i]
	var u uint64
	switch {
	case c == '0':
		i++
	case c-'1' < 9:
		u = uint64(c - '0')
		i++
		for i < len(data) {
			dg := data[i] - '0'
			if dg > 9 {
				break
			}
			if u > (1<<64-1)/10 || (u == (1<<64-1)/10 && dg > (1<<64-1)%10) {
				return 0, false, d.notInt(t, start) // overflows uint64
			}
			u = u*10 + uint64(dg)
			i++
		}
	case c == '-':
		return 0, false, d.notInt(t, start)
	case c == 'n':
		return 0, false, d.null()
	default:
		return 0, false, d.typeMismatch(t)
	}
	if i < len(data) && (data[i] == '.' || data[i]|0x20 == 'e') {
		return 0, false, d.notInt(t, start)
	}
	if bitSize < 64 && u >= 1<<bitSize {
		return 0, false, d.notInt(t, start)
	}
	d.pos = i
	return u, true, nil
}
