package fastjson

import (
	"encoding/binary"
	"math/bits"
)

const (
	lo8 = 0x0101010101010101
	hi8 = 0x8080808080808080
)

// strMask returns a word whose byte-wise high bits flag the bytes of x that
// terminate a plain string run: '"', '\\' or a control character (< 0x20).
// Only the lowest flagged byte is guaranteed to be exact, which is all the
// callers use (SWAR: "SIMD within a register").
func strMask(x uint64) uint64 {
	q := x ^ (lo8 * '"')
	b := x ^ (lo8 * '\\')
	// For an ASCII byte each term has its high bit set exactly on a match;
	// the final &^x discards the (meaningless) results for bytes >= 0x80.
	return ((q - lo8) | (b - lo8) | (x - lo8*0x20)) &^ x & hi8
}

func isSpace(c byte) bool {
	return c == ' ' || c == '\n' || c == '\t' || c == '\r'
}

func skipWS(data []byte, i int) int {
	for i < len(data) && data[i] <= ' ' && isSpace(data[i]) {
		i++
	}
	return i
}

func isHex(c byte) bool {
	return '0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F'
}

// skipString validates the remainder of a string literal. i is the index of
// the first byte after the opening quote. It returns the index just past the
// closing quote.
func skipString(data []byte, i int) (int, error) {
	for {
		for i+8 <= len(data) {
			m := strMask(binary.LittleEndian.Uint64(data[i:]))
			if m != 0 {
				i += bits.TrailingZeros64(m) >> 3
				break
			}
			i += 8
		}
		if i >= len(data) {
			return i, errUnexpectedEOF(i)
		}
		c := data[i]
		switch {
		case c == '"':
			return i + 1, nil
		case c == '\\':
			i++
			if i >= len(data) {
				return i, errUnexpectedEOF(i)
			}
			switch data[i] {
			case '"', '\\', '/', 'b', 'f', 'n', 'r', 't':
				i++
			case 'u':
				for k := 1; k <= 4; k++ {
					if i+k >= len(data) {
						return len(data), errUnexpectedEOF(len(data))
					}
					if !isHex(data[i+k]) {
						return i + k, errInvalidChar(data[i+k], i+k, "in \\u hexadecimal character escape")
					}
				}
				i += 5
			default:
				return i, errInvalidChar(data[i], i, "in string escape code")
			}
		case c < 0x20:
			return i, errInvalidChar(c, i, "in string literal")
		default:
			i++
		}
	}
}

func isDigit(c byte) bool { return c-'0' <= 9 }

// skipNumber validates a number literal starting at i and returns the index
// just past it.
func skipNumber(data []byte, i int) (int, error) {
	if data[i] == '-' {
		i++
		if i >= len(data) {
			return i, errUnexpectedEOF(i)
		}
	}
	c := data[i]
	switch {
	case c == '0':
		i++
	case '1' <= c && c <= '9':
		i++
		for i < len(data) && isDigit(data[i]) {
			i++
		}
	default:
		return i, errInvalidChar(c, i, "in numeric literal")
	}
	if i < len(data) && data[i] == '.' {
		i++
		if i >= len(data) {
			return i, errUnexpectedEOF(i)
		}
		if !isDigit(data[i]) {
			return i, errInvalidChar(data[i], i, "after decimal point in numeric literal")
		}
		for i < len(data) && isDigit(data[i]) {
			i++
		}
	}
	if i < len(data) && (data[i]|0x20) == 'e' {
		i++
		if i < len(data) && (data[i] == '+' || data[i] == '-') {
			i++
		}
		if i >= len(data) {
			return i, errUnexpectedEOF(i)
		}
		if !isDigit(data[i]) {
			return i, errInvalidChar(data[i], i, "in exponent of numeric literal")
		}
		for i < len(data) && isDigit(data[i]) {
			i++
		}
	}
	return i, nil
}

// skipLiteral validates one of the literals true, false, null.
func skipLiteral(data []byte, i int, lit string) (int, error) {
	if i+len(lit) <= len(data) && string(data[i:i+len(lit)]) == lit {
		return i + len(lit), nil
	}
	for k := 0; k < len(lit); k++ {
		if i+k >= len(data) {
			return len(data), errUnexpectedEOF(len(data))
		}
		if data[i+k] != lit[k] {
			return i + k, errInvalidChar(data[i+k], i+k, "in literal "+lit+" (expecting '"+lit[k:k+1]+"')")
		}
	}
	return i + len(lit), nil
}

// skipValue validates the JSON value starting at data[i] (which must not be
// whitespace and must be in range) and returns the index just past it.
func skipValue(data []byte, i int, depth int) (int, error) {
	switch c := data[i]; c {
	case '"':
		return skipString(data, i+1)
	case '{':
		return skipObject(data, i+1, depth+1)
	case '[':
		return skipArray(data, i+1, depth+1)
	case 't':
		return skipLiteral(data, i, "true")
	case 'f':
		return skipLiteral(data, i, "false")
	case 'n':
		return skipLiteral(data, i, "null")
	default:
		if c == '-' || isDigit(c) {
			return skipNumber(data, i)
		}
		return i, errInvalidChar(c, i, "looking for beginning of value")
	}
}

func skipObject(data []byte, i int, depth int) (int, error) {
	if depth > maxDepth {
		return i, errDepth(i)
	}
	i = skipWS(data, i)
	if i >= len(data) {
		return i, errUnexpectedEOF(i)
	}
	if data[i] == '}' {
		return i + 1, nil
	}
	var err error
	for {
		if data[i] != '"' {
			return i, errInvalidChar(data[i], i, "looking for beginning of object key string")
		}
		if i, err = skipString(data, i+1); err != nil {
			return i, err
		}
		i = skipWS(data, i)
		if i >= len(data) {
			return i, errUnexpectedEOF(i)
		}
		if data[i] != ':' {
			return i, errInvalidChar(data[i], i, "after object key")
		}
		i = skipWS(data, i+1)
		if i >= len(data) {
			return i, errUnexpectedEOF(i)
		}
		if i, err = skipValue(data, i, depth); err != nil {
			return i, err
		}
		i = skipWS(data, i)
		if i >= len(data) {
			return i, errUnexpectedEOF(i)
		}
		switch data[i] {
		case ',':
			i = skipWS(data, i+1)
			if i >= len(data) {
				return i, errUnexpectedEOF(i)
			}
		case '}':
			return i + 1, nil
		default:
			return i, errInvalidChar(data[i], i, "after object key:value pair")
		}
	}
}

func skipArray(data []byte, i int, depth int) (int, error) {
	if depth > maxDepth {
		return i, errDepth(i)
	}
	i = skipWS(data, i)
	if i >= len(data) {
		return i, errUnexpectedEOF(i)
	}
	if data[i] == ']' {
		return i + 1, nil
	}
	var err error
	for {
		if i, err = skipValue(data, i, depth); err != nil {
			return i, err
		}
		i = skipWS(data, i)
		if i >= len(data) {
			return i, errUnexpectedEOF(i)
		}
		switch data[i] {
		case ',':
			i = skipWS(data, i+1)
			if i >= len(data) {
				return i, errUnexpectedEOF(i)
			}
		case ']':
			return i + 1, nil
		default:
			return i, errInvalidChar(data[i], i, "after array element")
		}
	}
}

// Valid reports whether data is a valid JSON encoding. It performs a single
// allocation-free pass over the input.
func Valid(data []byte) bool {
	i := skipWS(data, 0)
	if i >= len(data) {
		return false
	}
	i, err := skipValue(data, i, 0)
	if err != nil {
		return false
	}
	return skipWS(data, i) == len(data)
}

// ValidString is like Valid but takes a string, avoiding a copy.
func ValidString(s string) bool { return Valid(s2b(s)) }

// checkValid validates data as a complete JSON document.
func checkValid(data []byte) error {
	i := skipWS(data, 0)
	if i >= len(data) {
		return errUnexpectedEOF(i)
	}
	i, err := skipValue(data, i, 0)
	if err != nil {
		return err
	}
	if i = skipWS(data, i); i != len(data) {
		return errInvalidChar(data[i], i, "after top-level value")
	}
	return nil
}
