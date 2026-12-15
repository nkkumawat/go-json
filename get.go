package fastjson

import (
	"bytes"
	"errors"
	"strconv"
)

// ErrNotFound is returned by Get, Set and Delete when the path does not
// exist in the document.
var ErrNotFound = errors.New("fastjson: path not found")

// location describes where a path resolved inside a document.
type location struct {
	start, end int // extent of the value
	mstart     int // start of the member (key quote) or element
	prevComma  int // index of the ',' before the member, or -1 for the first
	// When the last path element is a missing object key:
	missing  bool
	closeIdx int  // index of the closing '}'
	empty    bool // the object has no members
}

// findMember scans the object opening at data[i] for key. On success it
// returns the location of the member. A missing key is reported through
// loc.missing (with a nil error).
func findMember(data []byte, i int, key string) (loc location, err error) {
	loc.prevComma = -1
	i = skipWS(data, i+1)
	if i >= len(data) {
		return loc, errUnexpectedEOF(i)
	}
	if data[i] == '}' {
		loc.missing, loc.closeIdx, loc.empty = true, i, true
		return loc, nil
	}
	var scratch [64]byte
	for {
		if data[i] != '"' {
			return loc, errInvalidChar(data[i], i, "looking for beginning of object key string")
		}
		mstart := i
		end, err := skipString(data, i+1)
		if err != nil {
			return loc, err
		}
		raw := data[i+1 : end-1]
		match := false
		if bytes.IndexByte(raw, '\\') < 0 {
			match = string(raw) == key
		} else if un, ok := unescape(scratch[:0], raw); ok {
			match = string(un) == key
		}
		i = skipWS(data, end)
		if i >= len(data) {
			return loc, errUnexpectedEOF(i)
		}
		if data[i] != ':' {
			return loc, errInvalidChar(data[i], i, "after object key")
		}
		i = skipWS(data, i+1)
		if i >= len(data) {
			return loc, errUnexpectedEOF(i)
		}
		if match {
			loc.mstart, loc.start = mstart, i
			return loc, nil
		}
		if i, err = skipValue(data, i, 0); err != nil {
			return loc, err
		}
		i = skipWS(data, i)
		if i >= len(data) {
			return loc, errUnexpectedEOF(i)
		}
		switch data[i] {
		case ',':
			loc.prevComma = i
			i = skipWS(data, i+1)
			if i >= len(data) {
				return loc, errUnexpectedEOF(i)
			}
		case '}':
			loc.missing, loc.closeIdx = true, i
			return loc, nil
		default:
			return loc, errInvalidChar(data[i], i, "after object key:value pair")
		}
	}
}

// findElement scans the array opening at data[i] for element idx.
func findElement(data []byte, i int, idx int) (loc location, err error) {
	loc.prevComma = -1
	i = skipWS(data, i+1)
	if i >= len(data) {
		return loc, errUnexpectedEOF(i)
	}
	if data[i] == ']' {
		return loc, ErrNotFound
	}
	for n := 0; ; n++ {
		if n == idx {
			loc.mstart, loc.start = i, i
			return loc, nil
		}
		if i, err = skipValue(data, i, 0); err != nil {
			return loc, err
		}
		i = skipWS(data, i)
		if i >= len(data) {
			return loc, errUnexpectedEOF(i)
		}
		switch data[i] {
		case ',':
			loc.prevComma = i
			i = skipWS(data, i+1)
			if i >= len(data) {
				return loc, errUnexpectedEOF(i)
			}
		case ']':
			return loc, ErrNotFound
		default:
			return loc, errInvalidChar(data[i], i, "after array element")
		}
	}
}

// locate resolves path inside data.
func locate(data []byte, path []string) (loc location, err error) {
	i := skipWS(data, 0)
	if i >= len(data) {
		return loc, errUnexpectedEOF(i)
	}
	loc.start, loc.mstart, loc.prevComma = i, i, -1
	for n, key := range path {
		switch data[i] {
		case '{':
			if loc, err = findMember(data, i, key); err != nil {
				return loc, err
			}
			if loc.missing {
				if n == len(path)-1 {
					return loc, nil
				}
				return loc, ErrNotFound
			}
		case '[':
			idx, perr := strconv.Atoi(key)
			if perr != nil || idx < 0 {
				return loc, ErrNotFound
			}
			if loc, err = findElement(data, i, idx); err != nil {
				return loc, err
			}
		default:
			return loc, ErrNotFound
		}
		i = loc.start
	}
	if loc.end, err = skipValue(data, i, 0); err != nil {
		return loc, err
	}
	return loc, nil
}

// Get returns the raw JSON value found at path without decoding the
// document. Each path element is an object key or, for arrays, a decimal
// index. The result aliases data (no allocation). With no path it returns
// the (whitespace-trimmed) top-level value.
//
// Only the part of the document that has to be traversed is validated. If
// an object contains duplicate keys the first one wins.
func Get(data []byte, path ...string) ([]byte, error) {
	loc, err := locate(data, path)
	if err != nil {
		return nil, err
	}
	if loc.missing {
		return nil, ErrNotFound
	}
	return data[loc.start:loc.end:loc.end], nil
}

// GetString returns the string at path, unescaped.
func GetString(data []byte, path ...string) (string, error) {
	raw, err := Get(data, path...)
	if err != nil {
		return "", err
	}
	var s string
	err = Unmarshal(raw, &s)
	return s, err
}

// GetInt64 returns the integer at path.
func GetInt64(data []byte, path ...string) (int64, error) {
	raw, err := Get(data, path...)
	if err != nil {
		return 0, err
	}
	var v int64
	err = Unmarshal(raw, &v)
	return v, err
}

// GetFloat64 returns the number at path.
func GetFloat64(data []byte, path ...string) (float64, error) {
	raw, err := Get(data, path...)
	if err != nil {
		return 0, err
	}
	var v float64
	err = Unmarshal(raw, &v)
	return v, err
}

// GetBool returns the boolean at path.
func GetBool(data []byte, path ...string) (bool, error) {
	raw, err := Get(data, path...)
	if err != nil {
		return false, err
	}
	var v bool
	err = Unmarshal(raw, &v)
	return v, err
}

// Set returns a copy of data in which the value at path is replaced by the
// raw JSON value. If the last path element names a key missing from its
// object, the member is appended. data itself is not modified.
func Set(data []byte, value []byte, path ...string) ([]byte, error) {
	if err := checkValid(value); err != nil {
		return nil, err
	}
	loc, err := locate(data, path)
	if err != nil {
		return nil, err
	}
	out := make([]byte, 0, len(data)+len(value)+32)
	if loc.missing {
		key := path[len(path)-1]
		out = append(out, data[:loc.closeIdx]...)
		if !loc.empty {
			// Insert right after the last member, before any whitespace.
			j := len(out)
			for j > 0 && isSpace(out[j-1]) {
				j--
			}
			tail := append([]byte(nil), out[j:]...)
			out = append(out[:j], ',')
			out = appendString(out, key, false)
			out = append(out, ':')
			out = append(out, value...)
			out = append(out, tail...)
		} else {
			out = appendString(out, key, false)
			out = append(out, ':')
			out = append(out, value...)
		}
		return append(out, data[loc.closeIdx:]...), nil
	}
	out = append(out, data[:loc.start]...)
	out = append(out, value...)
	return append(out, data[loc.end:]...), nil
}

// Delete returns a copy of data with the object member or array element at
// path removed. data itself is not modified.
func Delete(data []byte, path ...string) ([]byte, error) {
	if len(path) == 0 {
		return nil, ErrNotFound
	}
	loc, err := locate(data, path)
	if err != nil {
		return nil, err
	}
	if loc.missing {
		return nil, ErrNotFound
	}
	from, to := loc.mstart, loc.end
	if loc.prevComma >= 0 {
		from = loc.prevComma
	} else {
		// First member: also remove the comma that follows, if any.
		j := skipWS(data, to)
		if j < len(data) && data[j] == ',' {
			to = skipWS(data, j+1)
		}
	}
	out := make([]byte, 0, len(data)-(to-from))
	out = append(out, data[:from]...)
	return append(out, data[to:]...), nil
}
