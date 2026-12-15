package fastjson

import "bytes"

// appendCompact validates src as a JSON document and appends it to dst with
// insignificant whitespace removed. With escapeHTML it also escapes <, >, &,
// U+2028 and U+2029 inside strings, like encoding/json does for the output
// of Marshalers.
func appendCompact(dst, src []byte, escapeHTML bool) ([]byte, error) {
	if err := checkValid(src); err != nil {
		return dst, err
	}
	return appendCompactValid(dst, src, escapeHTML), nil
}

func appendCompactValid(dst, src []byte, escapeHTML bool) []byte {
	start := 0
	inStr := false
	for i := 0; i < len(src); i++ {
		c := src[i]
		if inStr {
			switch {
			case c == '\\':
				i++
			case c == '"':
				inStr = false
			case escapeHTML && (c == '<' || c == '>' || c == '&'):
				dst = append(dst, src[start:i]...)
				dst = append(dst, '\\', 'u', '0', '0', hexDigits[c>>4], hexDigits[c&0xF])
				start = i + 1
			case escapeHTML && c == 0xE2 && i+2 < len(src) && src[i+1] == 0x80 && src[i+2]&^1 == 0xA8:
				dst = append(dst, src[start:i]...)
				dst = append(dst, '\\', 'u', '2', '0', '2', hexDigits[src[i+2]&0xF])
				start = i + 3
				i += 2
			}
			continue
		}
		if c == '"' {
			inStr = true
		} else if c <= ' ' && isSpace(c) {
			dst = append(dst, src[start:i]...)
			start = i + 1
		}
	}
	return append(dst, src[start:]...)
}

// Compact appends to dst the JSON-encoded src with insignificant space
// characters elided.
func Compact(dst *bytes.Buffer, src []byte) error {
	if err := checkValid(src); err != nil {
		return err
	}
	dst.Grow(len(src))
	b := appendCompactValid(dst.AvailableBuffer(), src, false)
	dst.Write(b)
	return nil
}

// AppendCompact is the allocation-free form of Compact.
func AppendCompact(dst, src []byte) ([]byte, error) {
	return appendCompact(dst, src, false)
}

// Indent appends to dst an indented form of the JSON-encoded src, using the
// same layout as encoding/json.Indent.
func Indent(dst *bytes.Buffer, src []byte, prefix, indent string) error {
	b, err := AppendIndent(dst.AvailableBuffer(), src, prefix, indent)
	if err != nil {
		return err
	}
	dst.Write(b)
	return nil
}

// AppendIndent appends an indented form of src to dst.
func AppendIndent(dst, src []byte, prefix, indent string) ([]byte, error) {
	if err := checkValid(src); err != nil {
		return dst, err
	}
	// Trailing whitespace of src is preserved by encoding/json; mirror it.
	end := len(src)
	for end > 0 && isSpace(src[end-1]) {
		end--
	}
	trail := src[end:]
	src = src[:end]

	newline := func(b []byte, depth int) []byte {
		b = append(b, '\n')
		b = append(b, prefix...)
		for i := 0; i < depth; i++ {
			b = append(b, indent...)
		}
		return b
	}
	depth := 0
	needIndent := false
	for i := 0; i < len(src); i++ {
		c := src[i]
		if c <= ' ' && isSpace(c) {
			continue
		}
		if needIndent && c != ']' && c != '}' {
			needIndent = false
			depth++
			dst = newline(dst, depth)
		}
		switch c {
		case '"':
			j := i + 1
			for src[j] != '"' {
				if src[j] == '\\' {
					j++
				}
				j++
			}
			dst = append(dst, src[i:j+1]...)
			i = j
		case '{', '[':
			// delay indent so that empty object and array are formatted as {} and [].
			needIndent = true
			dst = append(dst, c)
		case ',':
			dst = append(dst, c)
			dst = newline(dst, depth)
		case ':':
			dst = append(dst, c, ' ')
		case '}', ']':
			if needIndent {
				// suppress indent in empty object/array
				needIndent = false
			} else {
				depth--
				dst = newline(dst, depth)
			}
			dst = append(dst, c)
		default:
			dst = append(dst, c)
		}
	}
	return append(dst, trail...), nil
}
