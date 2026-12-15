package fastjson

import (
	"encoding/binary"
	"math"
	"math/bits"
	"reflect"
	"strconv"
	"unicode/utf8"
)

const hexDigits = "0123456789abcdef"

// escapeTable[c] is true when byte c cannot be copied verbatim into a JSON
// string. escapeTableHTML additionally flags '<', '>' and '&'.
var escapeTable, escapeTableHTML [256]bool

func init() {
	for c := 0; c < 256; c++ {
		esc := c < 0x20 || c == '"' || c == '\\' || c >= utf8.RuneSelf
		escapeTable[c] = esc
		escapeTableHTML[c] = esc || c == '<' || c == '>' || c == '&'
	}
}

// escMask flags (in the byte-wise high bits) bytes of x that need attention
// when encoding: control characters, '"', '\\' and non-ASCII bytes.
//
// Non-ASCII bytes are flagged by the final |x, so the per-character terms
// only have to be exact for ASCII bytes, where "(v ^ c) - 1" has its high
// bit set exactly when v == c. As with strMask only the lowest flag is
// guaranteed exact.
func escMask(x uint64) uint64 {
	q := x ^ (lo8 * '"')
	b := x ^ (lo8 * '\\')
	return ((q - lo8) | (b - lo8) | (x - lo8*0x20) | x) & hi8
}

// escMaskHTML is escMask plus '<', '>' and '&'.
// '"' (0x22) and '&' (0x26) differ only in bit 2; '<' (0x3c) and '>' (0x3e)
// differ only in bit 1, so each pair is detected with a single comparison.
func escMaskHTML(x uint64) uint64 {
	q := (x | lo8*0x04) ^ (lo8 * 0x26)
	a := (x | lo8*0x02) ^ (lo8 * 0x3e)
	b := x ^ (lo8 * '\\')
	return ((q - lo8) | (a - lo8) | (b - lo8) | (x - lo8*0x20) | x) & hi8
}

// appendString appends s to b as a JSON string literal, escaping exactly as
// encoding/json does.
func appendString(b []byte, s string, escapeHTML bool) []byte {
	return appendStringBytes(b, s2b(s), escapeHTML)
}

// firstSpecial returns the index of the first byte of s that cannot be
// copied verbatim into a JSON string, or len(s).
func firstSpecial(s []byte, escapeHTML bool) int {
	n := len(s)
	if n < 8 {
		table := &escapeTable
		if escapeHTML {
			table = &escapeTableHTML
		}
		for i := 0; i < n; i++ {
			if table[s[i]] {
				return i
			}
		}
		return n
	}
	i := 0
	if escapeHTML {
		// Two words per iteration: a single well-predicted branch per 16
		// bytes of clean text.
		for ; i+16 <= n; i += 16 {
			m1 := escMaskHTML(binary.LittleEndian.Uint64(s[i:]))
			m2 := escMaskHTML(binary.LittleEndian.Uint64(s[i+8:]))
			if m1|m2 != 0 {
				if m1 != 0 {
					return i + bits.TrailingZeros64(m1)>>3
				}
				return i + 8 + bits.TrailingZeros64(m2)>>3
			}
		}
		for ; i+8 <= n; i += 8 {
			if m := escMaskHTML(binary.LittleEndian.Uint64(s[i:])); m != 0 {
				return i + bits.TrailingZeros64(m)>>3
			}
		}
		if i < n {
			// Final partial word: reload the last 8 bytes. The bytes that
			// overlap were already found clean, so the first flag (if any)
			// is in the new part.
			if m := escMaskHTML(binary.LittleEndian.Uint64(s[n-8:])); m != 0 {
				return n - 8 + bits.TrailingZeros64(m)>>3
			}
		}
		return n
	}
	for ; i+16 <= n; i += 16 {
		m1 := escMask(binary.LittleEndian.Uint64(s[i:]))
		m2 := escMask(binary.LittleEndian.Uint64(s[i+8:]))
		if m1|m2 != 0 {
			if m1 != 0 {
				return i + bits.TrailingZeros64(m1)>>3
			}
			return i + 8 + bits.TrailingZeros64(m2)>>3
		}
	}
	for ; i+8 <= n; i += 8 {
		if m := escMask(binary.LittleEndian.Uint64(s[i:])); m != 0 {
			return i + bits.TrailingZeros64(m)>>3
		}
	}
	if i < n {
		if m := escMask(binary.LittleEndian.Uint64(s[n-8:])); m != 0 {
			return n - 8 + bits.TrailingZeros64(m)>>3
		}
	}
	return n
}

func appendStringBytes(b []byte, s []byte, escapeHTML bool) []byte {
	b = append(b, '"')
	i := firstSpecial(s, escapeHTML)
	if i == len(s) {
		// Nothing to escape (the overwhelmingly common case): one copy.
		b = append(b, s...)
		return append(b, '"')
	}
	return appendEscaped(b, s, i, escapeHTML)
}

// appendEscaped is the slow path of appendStringBytes: s[:i] is clean and
// s[i] needs attention. The opening quote has already been written.
func appendEscaped(b []byte, s []byte, i int, escapeHTML bool) []byte {
	table := &escapeTable
	if escapeHTML {
		table = &escapeTableHTML
	}
	start := 0
	for {
		// Find the next byte needing attention.
		if escapeHTML {
			for i+8 <= len(s) {
				if m := escMaskHTML(binary.LittleEndian.Uint64(s[i:])); m != 0 {
					i += bits.TrailingZeros64(m) >> 3
					break
				}
				i += 8
			}
		} else {
			for i+8 <= len(s) {
				if m := escMask(binary.LittleEndian.Uint64(s[i:])); m != 0 {
					i += bits.TrailingZeros64(m) >> 3
					break
				}
				i += 8
			}
		}
		for i < len(s) && !table[s[i]] {
			i++
		}
		if i >= len(s) {
			break
		}
		c := s[i]
		if c < utf8.RuneSelf {
			b = append(b, s[start:i]...)
			switch c {
			case '\\', '"':
				b = append(b, '\\', c)
			case '\b':
				b = append(b, '\\', 'b')
			case '\f':
				b = append(b, '\\', 'f')
			case '\n':
				b = append(b, '\\', 'n')
			case '\r':
				b = append(b, '\\', 'r')
			case '\t':
				b = append(b, '\\', 't')
			default:
				// Control characters and (when enabled) <, >, &.
				b = append(b, '\\', 'u', '0', '0', hexDigits[c>>4], hexDigits[c&0xF])
			}
			i++
			start = i
			continue
		}
		// Non-ASCII: consume a run of multi-byte sequences.
		for i < len(s) && s[i] >= utf8.RuneSelf {
			r, size := utf8.DecodeRune(s[i:])
			if r == utf8.RuneError && size == 1 {
				b = append(b, s[start:i]...)
				b = append(b, `\ufffd`...)
				i += size
				start = i
				continue
			}
			// U+2028 and U+2029 are valid JSON but break JSONP; escape
			// them unconditionally like encoding/json.
			if r == '\u2028' || r == '\u2029' {
				b = append(b, s[start:i]...)
				b = append(b, '\\', 'u', '2', '0', '2', hexDigits[r&0xF])
				i += size
				start = i
				continue
			}
			i += size
		}
	}
	b = append(b, s[start:]...)
	return append(b, '"')
}

// appendFloat appends f formatted exactly as encoding/json formats it.
func appendFloat(b []byte, f float64, bitSize int) ([]byte, error) {
	abs := math.Abs(f)
	// Fast path: integral values that are exactly representable print as
	// plain integers (identical to the shortest 'f' formatting).
	limit := float64(1 << 53)
	if bitSize == 32 {
		limit = 1 << 24
	}
	if abs < limit {
		if i := int64(f); float64(i) == f {
			if i == 0 && math.Signbit(f) {
				return append(b, '-', '0'), nil
			}
			return appendInt(b, i), nil
		}
	} else if math.IsInf(f, 0) || math.IsNaN(f) {
		return b, &UnsupportedValueError{Value: reflect.ValueOf(f), Str: strconv.FormatFloat(f, 'g', -1, bitSize)}
	}
	if bitSize == 64 && abs >= 1e-6 && abs < 1<<50 {
		if out, ok := appendShortDecimal(b, f, abs); ok {
			return out, nil
		}
	}
	format := byte('f')
	if abs != 0 {
		if bitSize == 64 && (abs < 1e-6 || abs >= 1e21) || bitSize == 32 && (float32(abs) < 1e-6 || float32(abs) >= 1e21) {
			format = 'e'
		}
	}
	b = strconv.AppendFloat(b, f, format, -1, bitSize)
	if format == 'e' {
		// clean up e-09 to e-9
		n := len(b)
		if n >= 4 && b[n-4] == 'e' && b[n-3] == '-' && b[n-2] == '0' {
			b[n-2] = b[n-1]
			b = b[:n-1]
		}
	}
	return b, nil
}

var uintPow10 = [...]uint64{
	1, 1e1, 1e2, 1e3, 1e4, 1e5, 1e6, 1e7, 1e8, 1e9, 1e10, 1e11,
	1e12, 1e13, 1e14, 1e15, 1e16, 1e17, 1e18, 1e19,
}

// appendShortDecimal is a fast path for float64 values that are short
// decimals (prices, coordinates, ratios, ...), i.e. most floats found in
// real JSON. abs must be in [1e-6, 2^50) and not integral.
//
// Let k be the largest scale for which m = abs*10^k stays below 2^51. If the
// decimal m*10^-k converts back to exactly abs, then (after dropping
// trailing zeros) it is the shortest decimal that round-trips, and it is
// byte-for-byte what strconv's shortest 'f' formatting prints:
//
//   - float64(m) and 10^k (k <= 22) are exact, so the division below is a
//     single correctly rounded operation: it yields exactly the float64
//     nearest to the decimal m*10^-k, i.e. what parsing that decimal gives.
//   - m < 2^51 bounds the error of the product abs*10^k below 1/2, so if any
//     decimal with at most k fractional digits round-trips, rounding the
//     product finds it.
//   - m < 2^51 also means decimals with k fractional digits are spaced
//     further apart than neighbouring float64 values, so there is at most
//     one candidate per digit count: no closer or shorter alternative can
//     exist that strconv would have preferred.
//
// Values that are not short decimals fail the round-trip test after a
// handful of arithmetic operations and take the general strconv path.
func appendShortDecimal(b []byte, f, abs float64) ([]byte, bool) {
	// Binary exponent e with 2^e <= abs < 2^(e+1); need 10^k * 2^(e+1) <= 2^51.
	e := int(math.Float64bits(abs)>>52) - 1023
	k := (50 - e) * 30103 / 100000 // floor((50-e) * log10(2)), 50-e > 0
	if k > 19 {
		k = 19
	}
	if k <= 0 {
		return b, false
	}
	scaled := abs * pow10[k]
	m := uint64(scaled + 0.5)
	if m >= 1<<51 || float64(m)/pow10[k] != abs {
		return b, false
	}
	for k > 0 && m%10 == 0 {
		m /= 10
		k--
	}
	if f < 0 {
		b = append(b, '-')
	}
	ip, fp := m/uintPow10[k], m%uintPow10[k]
	b = appendUint(b, ip)
	if k == 0 {
		return b, true
	}
	b = append(b, '.')
	// Fractional part, zero-padded to k digits.
	var buf [20]byte
	i := len(buf)
	for n := 0; n < k; n++ {
		i--
		buf[i] = byte('0' + fp%10)
		fp /= 10
	}
	return append(b, buf[i:]...), true
}

const digitPairs = "00010203040506070809" +
	"10111213141516171819" +
	"20212223242526272829" +
	"30313233343536373839" +
	"40414243444546474849" +
	"50515253545556575859" +
	"60616263646566676869" +
	"70717273747576777879" +
	"80818283848586878889" +
	"90919293949596979899"

// appendUint appends the decimal form of u. Unlike strconv.AppendUint it
// writes the digits straight into the destination (no temporary buffer and
// no extra copy).
func appendUint(b []byte, u uint64) []byte {
	if u < 10 {
		return append(b, byte('0'+u))
	}
	// Number of decimal digits: floor(log10(u)) + 1.
	n := (bits.Len64(u) * 1233) >> 12
	if u >= uintPow10[n] {
		n++
	}
	l := len(b)
	if cap(b)-l < n {
		b = append(b, "00000000000000000000"[:n]...)
	} else {
		b = b[:l+n]
	}
	i := l + n
	for u >= 100 {
		q := u / 100
		r := (u - q*100) * 2
		i -= 2
		b[i+1] = digitPairs[r+1]
		b[i] = digitPairs[r]
		u = q
	}
	if u >= 10 {
		r := u * 2
		b[i-1] = digitPairs[r+1]
		b[i-2] = digitPairs[r]
	} else {
		b[i-1] = byte('0' + u)
	}
	return b
}

// appendInt appends the decimal form of v.
func appendInt(b []byte, v int64) []byte {
	if v < 0 {
		b = append(b, '-')
		return appendUint(b, uint64(-v))
	}
	return appendUint(b, uint64(v))
}
